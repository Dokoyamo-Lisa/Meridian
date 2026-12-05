package panel

// Recordings and imported PCAP files (the network monitor, netmon.go). A recording is asked of one
// server (ActionNetCapture): its agent writes the headers of the packets that match to a PCAP file
// and uploads it in pieces to /agent/v1/capture; the panel keeps it under DataDir/netmon/captures for
// the supervisor to download or open here. Imported files are the supervisor's own captures, read the
// same way. Neither holds more than packet headers when recorded here; an imported file holds what its
// maker put in it, so both are the supervisor's alone (never a read-only token's to download).

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
	"meridian/internal/seal"
)

var monID = regexp.MustCompile(`^[0-9a-f]{32}$`)

const (
	netImportMax     = 256 << 20 // the largest PCAP file the panel takes
	netImportPackets = 5_000_000 // packets read of one file
	netKeepFiles     = 50        // recordings and imports kept per account
)

func newMonID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (p *Panel) monDir(kind string) (string, error) {
	d := filepath.Join(p.cfg.DataDir, "netmon", kind)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	return d, nil
}

func (p *Panel) monFile(kind, id string) (string, error) {
	if !monID.MatchString(id) {
		return "", errNotFound
	}
	d, err := p.monDir(kind)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, id+".pcap"), nil
}

// ---------------------------------------------------------------- recordings

type netCapture struct {
	ID        string          `json:"id"`
	ServerID  int64           `json:"server_id"`
	Server    string          `json:"server"`
	CreatedAt int64           `json:"created_at"`
	Seconds   int             `json:"seconds" doc:"How long it records at most"`
	MaxBytes  int64           `json:"max_bytes" doc:"How large the file may grow"`
	Snap      int             `json:"snap" doc:"Bytes kept of each packet: the headers"`
	Filter    proto.NetFilter `json:"filter"`
	Note      string          `json:"note"`
	State     string          `json:"state" doc:"asked (the server has not started yet) | recording | uploading | done | failed"`
	Packets   int64           `json:"packets"`
	Bytes     int64           `json:"bytes" doc:"The file's size on the server"`
	Received  int64           `json:"received" doc:"How much of it the panel has"`
	Error     string          `json:"error"`
	EndedAt   int64           `json:"ended_at"`
}

type netCaptureInput struct {
	ServerID int64           `json:"server_id" doc:"The server to record on"`
	Seconds  int             `json:"seconds" doc:"How long to record (1-600, default 60)"`
	MaxMB    int             `json:"max_mb" doc:"The largest file, in MB (1-256, default 32)"`
	Snap     int             `json:"snap" doc:"Bytes kept of each packet (64-256, default 128): the headers, never the content"`
	Filter   proto.NetFilter `json:"filter" doc:"What to record (as a server's monitor filter); empty = everything"`
	Note     string          `json:"note" doc:"Why it was made"`
}

const captureCols = `c.id, c.server_id, COALESCE(s.name, ''), c.created_at, c.seconds, c.max_bytes, c.snap, c.filter, c.note, c.state,
	c.packets, c.bytes, c.received, c.error, c.ended_at`

func scanCapture(sc interface{ Scan(...any) error }) (*netCapture, error) {
	c := &netCapture{}
	var filter string
	if err := sc.Scan(&c.ID, &c.ServerID, &c.Server, &c.CreatedAt, &c.Seconds, &c.MaxBytes, &c.Snap, &filter, &c.Note, &c.State,
		&c.Packets, &c.Bytes, &c.Received, &c.Error, &c.EndedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(filter), &c.Filter)
	return c, nil
}

func (p *Panel) captureOf(ctx context.Context, a *Account, id string) (*netCapture, error) {
	if !monID.MatchString(id) {
		return nil, errNotFound
	}
	q, args := `SELECT `+captureCols+` FROM net_captures c LEFT JOIN servers s ON s.id = c.server_id WHERE c.id = ?`, []any{id}
	if !a.IsOwner() {
		q, args = q+` AND c.account_id = ?`, append(args, a.ID)
	}
	c, err := scanCapture(p.db.QueryRowContext(ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return c, err
}

func (p *Panel) apiNetCaptures(w http.ResponseWriter, r *http.Request, a *Account) error {
	acct := scopeAccount(r, a)
	where, args := "1 = 1", []any{}
	if acct > 0 {
		where, args = "c.account_id = ?", append(args, acct)
	}
	rows, err := p.db.QueryContext(r.Context(), `SELECT `+captureCols+` FROM net_captures c LEFT JOIN servers s ON s.id = c.server_id
		WHERE `+where+` ORDER BY c.created_at DESC LIMIT 200`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []*netCapture{}
	for rows.Next() {
		c, err := scanCapture(rows)
		if err != nil {
			return err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (p *Panel) apiStartNetCapture(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in netCaptureInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	srv, err := p.ownServer(r.Context(), a, in.ServerID)
	if err != nil {
		return err
	}
	if !srv.caps().NetMon {
		return errStatus(http.StatusConflict, srv.Name+" runs an agent without the network monitor - upgrade its agent first")
	}
	if !srv.Online {
		return errStatus(http.StatusConflict, srv.Name+" is offline - a recording starts when the server can be reached")
	}
	if in.Seconds == 0 {
		in.Seconds = 60
	}
	if in.MaxMB == 0 {
		in.MaxMB = 32
	}
	if in.Snap == 0 {
		in.Snap = 128
	}
	switch {
	case in.Seconds < 1 || in.Seconds > proto.NetCaptureSecs:
		return errStatus(400, fmt.Sprintf("a recording lasts 1 to %d seconds", proto.NetCaptureSecs))
	case in.MaxMB < 1 || int64(in.MaxMB)<<20 > proto.NetCaptureBytes:
		return errStatus(400, fmt.Sprintf("a recording holds 1 to %d MB", proto.NetCaptureBytes>>20))
	case in.Snap < proto.NetCaptureMinSnap || in.Snap > proto.NetCaptureSnap:
		return errStatus(400, fmt.Sprintf("keep %d to %d bytes of each packet", proto.NetCaptureMinSnap, proto.NetCaptureSnap))
	}
	conf := netServerConf{Filter: in.Filter}
	if err := conf.check(); err != nil {
		return err
	}
	in.Note = cleanNote(in.Note, 200)
	var running int
	_ = p.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM net_captures WHERE server_id = ? AND state IN ('asked', 'recording')`, srv.ID).Scan(&running)
	if running >= 2 {
		return errStatus(http.StatusConflict, "two recordings run on "+srv.Name+" already - wait for one to end")
	}
	c := &netCapture{ID: newMonID(), ServerID: srv.ID, Server: srv.Name, CreatedAt: now(), Seconds: in.Seconds,
		MaxBytes: int64(in.MaxMB) << 20, Snap: in.Snap, Filter: conf.Filter, Note: in.Note, State: "asked"}
	fj, _ := json.Marshal(c.Filter)
	args, _ := json.Marshal(proto.NetCaptureArgs{ID: c.ID, Seconds: c.Seconds, MaxBytes: c.MaxBytes, Snap: c.Snap, Filter: c.Filter})
	err = p.db.Write(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO net_captures (id, account_id, server_id, created_at, seconds, max_bytes, snap, filter, note, state)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'asked')`, c.ID, srv.AccountID, srv.ID, c.CreatedAt, c.Seconds, c.MaxBytes, c.Snap, string(fj), c.Note); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, ?, ?, ?)`,
			srv.ID, proto.ActionNetCapture, string(args), now(), a.ID)
		return err
	})
	if err != nil {
		return err
	}
	p.touchServers(srv.ID)
	p.event(srv.AccountID, "info", "net_capture", srv.ID, 0, a.ID,
		fmt.Sprintf("%s started a %d-second recording of packet headers on %s", a.Username, c.Seconds, srv.Name), nil)
	p.pruneMonFiles(r.Context(), srv.AccountID)
	writeJSON(w, http.StatusCreated, c)
	return nil
}

func (p *Panel) apiStopNetCapture(w http.ResponseWriter, r *http.Request, a *Account) error {
	c, err := p.captureOf(r.Context(), a, r.PathValue("id"))
	if err != nil {
		return err
	}
	if c.State == "asked" || c.State == "recording" {
		args, _ := json.Marshal(proto.NetCaptureArgs{ID: c.ID})
		if _, err := p.db.Exec1(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, ?, ?, ?)`,
			c.ServerID, proto.ActionNetCaptureStop, string(args), now(), a.ID); err != nil {
			return err
		}
		p.touchServers(c.ServerID)
	}
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

func (p *Panel) apiDeleteNetCapture(w http.ResponseWriter, r *http.Request, a *Account) error {
	c, err := p.captureOf(r.Context(), a, r.PathValue("id"))
	if err != nil {
		return err
	}
	if path, err := p.monFile("captures", c.ID); err == nil {
		os.Remove(path)
	}
	if _, err := p.db.Exec1(`DELETE FROM net_captures WHERE id = ?`, c.ID); err != nil {
		return err
	}
	p.analyses.forget("captures/" + c.ID)
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

// apiNetCaptureFile hands out the PCAP file (browser sessions and full tokens only: it holds addresses).
func (p *Panel) apiNetCaptureFile(w http.ResponseWriter, r *http.Request, a *Account) error {
	if !canWrite(r) {
		return errForbidden
	}
	c, err := p.captureOf(r.Context(), a, r.PathValue("id"))
	if err != nil {
		return err
	}
	if c.State != "done" {
		return errStatus(http.StatusConflict, "the recording is not on the panel yet")
	}
	return p.serveMonFile(w, r, "captures", c.ID, fmt.Sprintf("%s-%s.pcap", safeFileName(c.Server), time.Unix(c.CreatedAt, 0).UTC().Format("20060102-150405")))
}

func (p *Panel) serveMonFile(w http.ResponseWriter, r *http.Request, kind, id, name string) error {
	path, err := p.monFile(kind, id)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return errNotFound
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", "application/vnd.tcpdump.pcap")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, fi.ModTime(), f)
	return nil
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeFileName(s string) string {
	s = unsafeFileChars.ReplaceAllString(s, "-")
	if s == "" || s == "-" {
		return "server"
	}
	return truncate(s, 40)
}

func (p *Panel) apiNetCaptureAnalysis(w http.ResponseWriter, r *http.Request, a *Account) error {
	c, err := p.captureOf(r.Context(), a, r.PathValue("id"))
	if err != nil {
		return err
	}
	if c.State != "done" {
		return errStatus(http.StatusConflict, "the recording is not on the panel yet")
	}
	var local []netip.Addr // the server's own addresses tell which way packets went
	if l := p.mon.liveOf(c.ServerID); l != nil {
		for _, i := range l.Ifaces {
			for _, s := range i.Addrs {
				if pf, err := netip.ParsePrefix(s); err == nil {
					local = append(local, pf.Addr())
				}
			}
		}
	}
	an, err := p.analyze(r.Context(), a.ID, "captures", c.ID, local)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, an)
	return nil
}

// noteCaptures takes how a server's recordings go from its live report.
func (m *monStore) noteCaptures(ctx context.Context, p *Panel, srv *Server, caps []proto.NetCapture) {
	for _, c := range caps {
		if !monID.MatchString(c.ID) {
			continue
		}
		state := c.State
		if state == "done" { // the agent sent it all: the panel says done once it has it (handleAgentCapture)
			state = "uploading"
		}
		if _, err := p.db.ExecContext(ctx, `UPDATE net_captures SET state = ?, packets = ?, bytes = ?, error = ?,
			ended_at = CASE WHEN ? > 0 THEN ? ELSE ended_at END
			WHERE id = ? AND server_id = ? AND state NOT IN ('done', 'failed')`,
			state, max(c.Packets, 0), max(c.Bytes, 0), c.Error, c.Ended, c.Ended, c.ID, srv.ID); err != nil {
			slog.Error("net capture", "err", err)
		}
	}
}

// handleAgentCapture takes one piece of a recording from the server that made it.
func (p *Panel) handleAgentCapture(w http.ResponseWriter, r *http.Request) {
	if _, _, _, _, err := p.agentHead(r); err != nil {
		agentDeny(w, err)
		return
	}
	body, err := p.reports.read(w, r, p.clientIP(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	srv, keys, err := p.agentAuth(r, body)
	if err != nil {
		agentDeny(w, err)
		return
	}
	data, err := keys.Open(r.URL.RequestURI(), body)
	if err != nil {
		http.Error(w, "cannot open body", http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	id := q.Get("id")
	off, err := strconv.ParseInt(q.Get("off"), 10, 64)
	if !monID.MatchString(id) || err != nil || off < 0 || len(data) > proto.NetCaptureChunk {
		http.Error(w, "bad piece", http.StatusBadRequest)
		return
	}
	end := q.Get("end") == "1"
	if err := p.captureSave(r.Context(), srv, id, off, data, end); err != nil {
		writeErr(w, err)
		return
	}
	writeSealed(w, keys, seal.ReplyContext(r.URL.RequestURI(), r.Header.Get(seal.HeaderNonce)), okResult{OK: true})
}

var captureMu sync.Mutex // one piece written at a time

func (p *Panel) captureSave(ctx context.Context, srv *Server, id string, off int64, data []byte, end bool) error {
	captureMu.Lock()
	defer captureMu.Unlock()
	var state string
	var maxBytes, received int64
	err := p.db.QueryRowContext(ctx, `SELECT state, max_bytes, received FROM net_captures WHERE id = ? AND server_id = ?`, id, srv.ID).
		Scan(&state, &maxBytes, &received)
	if errors.Is(err, sql.ErrNoRows) {
		return errStatus(http.StatusGone, "no such recording - it was deleted") // the agent stops sending it
	}
	if err != nil {
		return err
	}
	if state == "done" {
		return nil // a piece sent again after the last one was taken
	}
	path, err := p.monFile("captures", id)
	if err != nil {
		return err
	}
	switch {
	case off+int64(len(data)) <= received: // a piece the panel has: its answer was lost
	case off != received:
		return errStatus(http.StatusConflict, fmt.Sprintf("the panel has %d bytes - send from there", received))
	case received+int64(len(data)) > maxBytes+proto.NetCaptureChunk:
		return errStatus(http.StatusRequestEntityTooLarge, "the recording is larger than it was allowed to be")
	default:
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		if _, err := f.WriteAt(data, off); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		received = off + int64(len(data))
	}
	if end {
		// the file must be a PCAP file before anyone downloads or opens it
		f, err := os.Open(path)
		if err == nil {
			_, err = netmon.NewPcapReader(f)
			f.Close()
		}
		if err != nil {
			os.Remove(path)
			_, _ = p.db.ExecContext(ctx, `UPDATE net_captures SET state = 'failed', error = ? WHERE id = ?`, "the server sent a damaged file", id)
			return nil
		}
		_, err = p.db.ExecContext(ctx, `UPDATE net_captures SET state = 'done', received = ?, bytes = ?, ended_at = CASE WHEN ended_at = 0 THEN ? ELSE ended_at END
			WHERE id = ?`, received, received, now(), id)
		return err
	}
	_, err = p.db.ExecContext(ctx, `UPDATE net_captures SET received = ?, state = 'uploading' WHERE id = ?`, received, id)
	return err
}

// pruneMonFiles keeps the newest recordings and imports of an account.
func (p *Panel) pruneMonFiles(ctx context.Context, accountID int64) {
	for _, kind := range []string{"captures", "imports"} {
		table := "net_" + kind
		rows, err := p.db.QueryContext(ctx, `SELECT id FROM `+table+` WHERE account_id = ? ORDER BY created_at DESC LIMIT 100000 OFFSET ?`, accountID, netKeepFiles)
		if err != nil {
			continue
		}
		var old []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				old = append(old, id)
			}
		}
		rows.Close()
		for _, id := range old {
			if path, err := p.monFile(kind, id); err == nil {
				os.Remove(path)
			}
			_, _ = p.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
			p.analyses.forget(kind + "/" + id)
		}
	}
}

// ---------------------------------------------------------------- imported files

type netImport struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	Size      int64  `json:"size"`
	Packets   int64  `json:"packets"`
	Flows     int64  `json:"flows"`
}

func (p *Panel) apiNetImports(w http.ResponseWriter, r *http.Request, a *Account) error {
	rows, err := p.db.QueryContext(r.Context(), `SELECT id, name, created_at, size, packets, flows FROM net_imports
		WHERE account_id = ? ORDER BY created_at DESC LIMIT 200`, a.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []netImport{}
	for rows.Next() {
		var x netImport
		if err := rows.Scan(&x.ID, &x.Name, &x.CreatedAt, &x.Size, &x.Packets, &x.Flows); err != nil {
			return err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// apiImportNet takes a PCAP file (the raw body) and reads it at once.
func (p *Panel) apiImportNet(w http.ResponseWriter, r *http.Request, a *Account) error {
	name := cleanName(r.URL.Query().Get("name"), 100)
	if name == "" {
		name = "capture.pcap"
	}
	if r.ContentLength > netImportMax {
		return errStatus(http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than %d MB", netImportMax>>20))
	}
	id := newMonID()
	path, err := p.monFile("imports", id)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, netImportMax))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return errStatus(http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than %d MB", netImportMax>>20))
		}
		return errStatus(400, "the file could not be read")
	}
	an, err := p.analyzeFile(path, nil)
	if err != nil {
		os.Remove(path)
		return errStatus(400, err.Error())
	}
	x := netImport{ID: id, Name: name, CreatedAt: now(), Size: n, Packets: int64(an.Packets), Flows: int64(an.FlowCount)}
	if _, err := p.db.Exec1(`INSERT INTO net_imports (id, account_id, name, created_at, size, packets, flows) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		x.ID, a.ID, x.Name, x.CreatedAt, x.Size, x.Packets, x.Flows); err != nil {
		os.Remove(path)
		return err
	}
	p.analyses.put("imports/"+id, an)
	p.pruneMonFiles(r.Context(), a.ID)
	writeJSON(w, http.StatusCreated, x)
	return nil
}

func (p *Panel) importOf(ctx context.Context, a *Account, id string) error {
	if !monID.MatchString(id) {
		return errNotFound
	}
	var n int
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM net_imports WHERE id = ? AND account_id = ?`, id, a.ID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return errNotFound
	}
	return nil
}

func (p *Panel) apiNetImport(w http.ResponseWriter, r *http.Request, a *Account) error {
	id := r.PathValue("id")
	if err := p.importOf(r.Context(), a, id); err != nil {
		return err
	}
	an, err := p.analyze(r.Context(), a.ID, "imports", id, nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, an)
	return nil
}

func (p *Panel) apiDeleteNetImport(w http.ResponseWriter, r *http.Request, a *Account) error {
	id := r.PathValue("id")
	if err := p.importOf(r.Context(), a, id); err != nil {
		return err
	}
	if path, err := p.monFile("imports", id); err == nil {
		os.Remove(path)
	}
	if _, err := p.db.Exec1(`DELETE FROM net_imports WHERE id = ?`, id); err != nil {
		return err
	}
	p.analyses.forget("imports/" + id)
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

// ---------------------------------------------------------------- reading a file

type netUseView struct {
	Key     string `json:"key" doc:"The address, service (tcp/443), program, protocol, country code or network number"`
	Label   string `json:"label" doc:"What to call it: a name, a service's name, a country's or a network owner's"`
	Conns   int64  `json:"conns" doc:"Connections that started"`
	In      int64  `json:"in"`
	Out     int64  `json:"out"`
	PktIn   int64  `json:"pkt_in"`
	PktOut  int64  `json:"pkt_out"`
	Country string `json:"country,omitempty"`
	Flag    string `json:"flag,omitempty" doc:"blocklist name, or favorite"`
}

// netAnalysis is what a PCAP file holds, read with the monitor's own eyes.
type netAnalysis struct {
	Packets   int              `json:"packets"`
	Skipped   int              `json:"skipped" doc:"Packets of kinds the monitor does not read"`
	Cut       bool             `json:"cut" doc:"Only the first packets were read"`
	From      int64            `json:"from" doc:"The first packet (Unix milliseconds)"`
	To        int64            `json:"to"`
	Total     proto.NetCounts  `json:"total"`
	FlowCount int              `json:"flow_count"`
	Series    []proto.NetPoint `json:"series" doc:"Traffic per step of step seconds"`
	Step      int64            `json:"step"`
	Flows     []netFlowView    `json:"flows" doc:"The busiest 2000 connections"`
	Hosts     []netUseView     `json:"hosts"`
	Services  []netUseView     `json:"services"`
	Protos    []netUseView     `json:"protos"`
	Countries []netUseView     `json:"countries"`
}

// analysisCache keeps the last files read, for a while.
type analysisCache struct {
	mu   sync.Mutex
	list map[string]*cachedAnalysis
}

type cachedAnalysis struct {
	at time.Time
	an *netAnalysis
}

func (c *analysisCache) get(k string) *netAnalysis {
	c.mu.Lock()
	defer c.mu.Unlock()
	if x, ok := c.list[k]; ok && time.Since(x.at) < 30*time.Minute {
		return x.an
	}
	return nil
}

func (c *analysisCache) put(k string, an *netAnalysis) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.list == nil {
		c.list = map[string]*cachedAnalysis{}
	}
	if len(c.list) >= 8 {
		var oldest string
		for k2, x := range c.list {
			if oldest == "" || x.at.Before(c.list[oldest].at) {
				oldest = k2
			}
		}
		delete(c.list, oldest)
	}
	c.list[k] = &cachedAnalysis{at: time.Now(), an: an}
}

func (c *analysisCache) forget(k string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.list, k)
}

var analyzeSem = make(chan struct{}, 2) // files read at once

func (p *Panel) analyze(ctx context.Context, accountID int64, kind, id string, local []netip.Addr) (*netAnalysis, error) {
	key := kind + "/" + id
	if an := p.analyses.get(key); an != nil {
		return p.nameAnalysis(ctx, accountID, an), nil
	}
	path, err := p.monFile(kind, id)
	if err != nil {
		return nil, err
	}
	select {
	case analyzeSem <- struct{}{}:
		defer func() { <-analyzeSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	an, err := p.analyzeFile(path, local)
	if err != nil {
		return nil, errStatus(http.StatusUnprocessableEntity, err.Error())
	}
	p.analyses.put(key, an)
	return p.nameAnalysis(ctx, accountID, an), nil
}

// analyzeFile reads a PCAP file into an analysis without names (blocklists, favourites: nameAnalysis).
func (p *Panel) analyzeFile(path string, local []netip.Addr) (*netAnalysis, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errNotFound
	}
	defer f.Close()
	var set *netmon.Set
	if len(local) > 0 {
		set = netmon.LocalSet(local)
	}
	res, err := netmon.Import(f, set, netImportPackets)
	if err != nil {
		return nil, err
	}
	an := &netAnalysis{Packets: res.Packets, Skipped: res.Skipped, Cut: res.Cut}
	if !res.From.IsZero() {
		an.From, an.To = res.From.UnixMilli(), res.To.UnixMilli()
	}
	flows, _ := res.Table.Take(0, res.To, nil)
	an.FlowCount = len(flows)
	// the series: whole seconds, in at most 600 steps
	span := res.To.Unix() - res.From.Unix() + 1
	an.Step = max(1, (span+599)/600)
	steps := map[int64]*proto.NetCounts{}
	for _, pt := range res.Table.Series(res.From.Unix() - 1) {
		t := pt.T - (pt.T-res.From.Unix())%an.Step
		c := steps[t]
		if c == nil {
			c = &proto.NetCounts{}
			steps[t] = c
		}
		c.Add(proto.NetCounts{BI: int64(pt.BytesIn), BO: int64(pt.BytesOut), PI: int64(pt.PktsIn), PO: int64(pt.PktsOut)})
	}
	for t, c := range steps {
		an.Series = append(an.Series, proto.NetPoint{T: t, NetCounts: *c})
	}
	slices.SortFunc(an.Series, func(a, b proto.NetPoint) int { return cmp.Compare(a.T, b.T) })
	// the series kept at most SeriesSeconds: the totals come from the connections
	hosts, services, protos := map[string]*netUseView{}, map[string]*netUseView{}, map[string]*netUseView{}
	add := func(m map[string]*netUseView, k string, f *netmon.Flow) {
		u := m[k]
		if u == nil {
			u = &netUseView{Key: k}
			m[k] = u
		}
		u.Conns++
		u.In += int64(f.Total.BytesIn)
		u.Out += int64(f.Total.BytesOut)
		u.PktIn += int64(f.Total.PktsIn)
		u.PktOut += int64(f.Total.PktsOut)
	}
	slices.SortFunc(flows, func(a, b netmon.Flow) int { return cmp.Compare(b.Total.Bytes(), a.Total.Bytes()) })
	for i := range flows {
		f := &flows[i]
		an.Total.Add(proto.NetCounts{BI: int64(f.Total.BytesIn), BO: int64(f.Total.BytesOut), PI: int64(f.Total.PktsIn), PO: int64(f.Total.PktsOut)})
		add(hosts, f.Remote.Addr().String(), f)
		svc := netmon.ProtoName(f.Proto)
		if _, port, _ := netmon.Service(f.Key, f.Started); port != 0 {
			svc += "/" + strconv.Itoa(int(port))
		}
		add(services, svc, f)
		add(protos, netmon.ProtoName(f.Proto), f)
		if i < 2000 {
			an.Flows = append(an.Flows, netFlowView{Proto: netmon.ProtoName(f.Proto), Local: endpointOf(f.Proto, f.Local), Remote: endpointOf(f.Proto, f.Remote),
				In: int64(f.Total.BytesIn), Out: int64(f.Total.BytesOut), PktIn: int64(f.Total.PktsIn), PktOut: int64(f.Total.PktsOut),
				First: f.First, Last: f.Last, Flags: tcpFlags(f.Flags), ICMP: int(f.ICMP), OpenedBy: openedBy(f.Started)})
		}
	}
	an.Hosts, an.Services, an.Protos = topUses(hosts, 1000), topUses(services, 500), topUses(protos, 32)
	return an, nil
}

func endpointOf(pr uint8, a netip.AddrPort) string {
	if !netmon.HasPorts(pr) {
		return a.Addr().String()
	}
	return a.String()
}

func openedBy(s netmon.Started) string {
	switch s {
	case netmon.StartedHere:
		return "server"
	case netmon.StartedThere:
		return "remote"
	}
	return ""
}

func topUses(m map[string]*netUseView, max int) []netUseView {
	out := make([]netUseView, 0, len(m))
	for _, u := range m {
		out = append(out, *u)
	}
	slices.SortFunc(out, func(a, b netUseView) int {
		if c := cmp.Compare(b.In+b.Out, a.In+a.Out); c != 0 {
			return c
		}
		return cmp.Compare(a.Key, b.Key)
	})
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// nameAnalysis adds what depends on the reader: services' names, places, blocklists, favourites.
func (p *Panel) nameAnalysis(ctx context.Context, accountID int64, raw *netAnalysis) *netAnalysis {
	an := *raw
	namer := p.netNamer(ctx, accountID, accountID)
	an.Flows = make([]netFlowView, len(raw.Flows))
	for i, v := range raw.Flows {
		st := &netFlowState{NetFlow: proto.NetFlow{P: v.Proto, L: v.Local, R: v.Remote, First: v.First, Last: v.Last,
			Total: proto.NetCounts{BI: v.In, BO: v.Out, PI: v.PktIn, PO: v.PktOut}}}
		switch v.OpenedBy {
		case "server":
			st.By = uint8(netmon.StartedHere)
		case "remote":
			st.By = uint8(netmon.StartedThere)
		}
		nv := namer.view(0, st)
		nv.Flags, nv.ICMP = v.Flags, v.ICMP
		an.Flows[i] = nv
	}
	an.Hosts = make([]netUseView, len(raw.Hosts))
	countries := map[string]*netUseView{}
	for i, h := range raw.Hosts {
		h.Label = ""
		if a, err := netip.ParseAddr(h.Key); err == nil {
			pl := namer.place(a)
			h.Country, h.Label = pl.country, pl.org
			if pl.blocklist != "" {
				h.Flag = pl.blocklist
			} else if namer.favs.host.Contains(a) {
				h.Flag = "favorite"
			}
			cc := nz(pl.country, "--")
			c := countries[cc]
			if c == nil {
				c = &netUseView{Key: cc, Country: pl.country}
				countries[cc] = c
			}
			c.Conns += h.Conns
			c.In += h.In
			c.Out += h.Out
			c.PktIn += h.PktIn
			c.PktOut += h.PktOut
		}
		an.Hosts[i] = h
	}
	an.Countries = topUses(countries, 300)
	an.Services = make([]netUseView, len(raw.Services))
	for i, s := range raw.Services {
		s.Label = serviceLabel(s.Key)
		an.Services[i] = s
	}
	return &an
}

// serviceLabel names a service key ("tcp/443" -> "https").
func serviceLabel(k string) string {
	pr, port, ok := strings.Cut(k, "/")
	if !ok {
		return k
	}
	pn, known := netmon.ProtoNumber(pr)
	n, err := strconv.Atoi(port)
	if !known || err != nil {
		return ""
	}
	return netmon.ServiceByPort(pn, uint16(n))
}
