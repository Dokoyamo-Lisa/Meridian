package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"time"

	"meridian/internal/proto"
	"meridian/internal/reach"
)

// What listens on the servers, and who can reach it (Security > Listening). Three things are kept apart,
// because one says little about the next: what a program listens on (its agent's inventory), what the host's
// own firewall lets through (the agent reads the rules), and what can really be reached from outside. The
// last needs a look from outside: the panel tries the TCP ports itself, or has the agent of another server
// try them. Until somebody looked it says so. UDP cannot be seen this way.
//
// The panel looks by itself once a day and soon after the ports that listen change - unless the server's
// health check does not tell of ports, or the panel runs on that very server. A management port that could
// not be reached at two looks in a row and can be now becomes a risk (reachFindings) like any other the health
// check finds: told once, decided by the supervisor, and gone when the port is closed again.

const (
	reachEvery = 24 * 3600     // seconds between the panel's own looks at a server
	reachFresh = 2 * 24 * 3600 // how long a result says what is so now
	reachTurn  = 5             // servers looked at in one turn of the job
)

type reachSeen struct {
	From     int64  `json:"from" doc:"Where it was tried from: a server's id, 0 = the panel"`
	FromName string `json:"from_name" doc:"That server's name (empty: the panel)"`
	Addr     string `json:"addr" doc:"The server's address that was tried"`
	Port     int    `json:"port" doc:"The port tried (another number where the provider forwards one)"`
	State    string `json:"state" doc:"open (it answered), refused, silent (no answer) or unknown (the check could not be made from there)"`
	MS       int64  `json:"ms" doc:"open: how long the connection took"`
	At       int64  `json:"at" doc:"When"`
	base     string
}

type listenPort struct {
	proto.InvPort
	Manage  bool        `json:"manage" doc:"It runs the server or holds its data (SSH, databases, remote desktops ...)"`
	Reach   []reachSeen `json:"reach" doc:"What was seen from outside, TCP only"`
	Outside string      `json:"outside" doc:"The same at a glance: open, closed (at every address it listens on), partly (closed where it was tried, but an address could not be), unverified (nobody looked, or not lately), local (it listens on this server only), limited (it answered whom the turtle shell or the IP allowlist lets in; nobody else gets in) or udp (cannot be checked)"`
}

type listeningView struct {
	Supported bool         `json:"supported" doc:"The agent says who listens and what the host's firewall lets through (1.7.5 and later)"`
	At        int64        `json:"at" doc:"When the agent last looked (0: never)"`
	Stale     bool         `json:"stale" doc:"That is old: the server is offline or has not reported lately"`
	Partial   string       `json:"partial" doc:"What the agent could not see, and why"`
	RulesAt   int64        `json:"rules_at" doc:"When the host's firewall rules were last read (0: they could not be)"`
	Ports     []listenPort `json:"ports"`
	PanelHere bool         `json:"panel_here" doc:"The panel runs on this server: from there it cannot see what outsiders see - try from another server"`
	NAT       bool         `json:"nat" doc:"The server sits behind its provider's address translation: what answers at its public address may be another machine, unless the ports it forwards are written down"`
	CheckedAt int64        `json:"checked_at" doc:"When its ports were last tried from outside (0: never)"`
	Checking  bool         `json:"checking" doc:"They are being tried now"`
}

type listeningSummary struct {
	ServerID   int64  `json:"server_id"`
	Server     string `json:"server"`
	At         int64  `json:"at"`
	Stale      bool   `json:"stale"`
	Supported  bool   `json:"supported"`
	Ports      int    `json:"ports" doc:"Ports that more than the server itself could reach by the address they listen on"`
	Open       int    `json:"open" doc:"...that were reached from outside"`
	ManageOpen []int  `json:"manage_open" doc:"The management ports among those"`
	Unverified int    `json:"unverified" doc:"TCP ports nobody tried from outside lately"`
	Unknown    int    `json:"unknown" doc:"Ports whose program could not be found"`
	Partial    string `json:"partial" doc:"What the agent could not see, and why"`
}

type listeningCheck struct {
	From int64 `json:"from" doc:"Where to try from: another server's id, 0 = the panel"`
}

type listeningChecking struct {
	Ports int `json:"ports" doc:"How many TCP ports are being tried; the results are on the server's listening page within a minute"`
}

// near says whether others than the server itself could reach a port, by the addresses it listens on.
func near(p proto.InvPort) bool {
	binds := p.Binds
	if len(binds) == 0 {
		binds = []string{p.Bind}
	}
	return slices.ContainsFunc(binds, func(b string) bool {
		a, err := netip.ParseAddr(b)
		return err != nil || !a.Unmap().IsLoopback()
	})
}

// reachPorts are a server's TCP ports worth trying, by the number the world sees, and the server's own.
func reachPorts(srv *Server, inv *proto.Inventory) (public []int, local map[int]int) {
	local = map[int]int{}
	if inv == nil {
		return nil, local
	}
	for _, p := range slices.Concat(inv.Ports, inv.Published) {
		if p.Proto != "tcp" || !p.Active || !near(p) {
			continue
		}
		pub, ok := srv.ports.public(p.Port, true, false)
		if !ok || len(public) == proto.PortCheckMax/2 {
			continue
		}
		if _, had := local[pub]; !had {
			local[pub] = p.Port
			public = append(public, pub)
		}
	}
	sort.Ints(public)
	return public, local
}

// behindNAT: none of the server's own interfaces has the address the world reaches it at.
func behindNAT(srv *Server) bool {
	if srv.ports != nil {
		return false // the provider's forwards are written down
	}
	for _, a := range srv.Addrs {
		if ip, err := netip.ParseAddr(a); err == nil && publicAddr(ip) {
			return false
		}
	}
	return len(srv.Addrs) > 0
}

// reachAddrs are the addresses to try: one of each family.
func reachAddrs(srv *Server) []netip.Addr {
	var out []netip.Addr
	var four, six bool
	for _, s := range publicAddrsOf(srv, nil) {
		a, err := netip.ParseAddr(s)
		if err != nil || a.Is4() && four || a.Is6() && six {
			continue
		}
		four, six = four || a.Is4(), six || a.Is6()
		out = append(out, a)
	}
	return out
}

func (p *Panel) inventoryOf(srv *Server) *proto.Inventory {
	if ls := p.live.get(srv.ID); ls != nil && !srv.Guest {
		return ls.Live.Inventory
	}
	return nil
}

// reachOf loads what was seen of the ports from outside: of one server, or of every one (0).
func (p *Panel) reachOf(ctx context.Context, server int64) (map[int64][]reachSeen, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT r.server_id, r.from_id, COALESCE(s.name, ''), r.addr, r.port, r.state, r.base, r.ms, r.at
		FROM port_reach r LEFT JOIN servers s ON s.id = r.from_id AND s.deleted_at = 0
		WHERE (? = 0 OR r.server_id = ?) AND (r.from_id = 0 OR s.id IS NOT NULL) ORDER BY r.from_id, r.addr DESC`, server, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]reachSeen{}
	for rows.Next() {
		var id int64
		var x reachSeen
		if err := rows.Scan(&id, &x.From, &x.FromName, &x.Addr, &x.Port, &x.State, &x.base, &x.MS, &x.At); err != nil {
			return nil, err
		}
		out[id] = append(out[id], x)
	}
	return out, rows.Err()
}

// listenPorts puts what the agent found and what was seen from outside together.
func listenPorts(srv *Server, inv *proto.Inventory, seen []reachSeen) []listenPort {
	out := []listenPort{}
	if inv == nil {
		return out
	}
	addrs := reachAddrs(srv)
	for _, ip := range slices.Concat(inv.Ports, inv.Published) {
		if !ip.Active {
			continue
		}
		x := listenPort{InvPort: ip, Manage: ip.Proto == "tcp" && proto.ManagePort(ip.Port, ip.Program), Reach: []reachSeen{}, Outside: "unverified"}
		if pub, ok := srv.ports.public(ip.Port, true, false); ok && ip.Proto == "tcp" {
			for _, s := range seen {
				if s.Port == pub && slices.ContainsFunc(addrs, func(a netip.Addr) bool { return a.String() == s.Addr }) {
					x.Reach = append(x.Reach, s)
				}
			}
		}
		closed, limited, looked := false, false, map[string]bool{}
		for _, s := range x.Reach {
			if now()-s.At > reachFresh {
				continue
			}
			if s.State == proto.ReachOpen && ownPort(srv.Allowlist, ip) && srv.Allowlist.lets(s.From) {
				limited = true // it answers those let in: that says nothing of anyone else
				continue
			}
			switch s.State {
			case proto.ReachOpen:
				x.Outside = "open"
			case proto.ReachRefused, proto.ReachSilent:
				closed, looked[s.Addr] = true, true
			}
		}
		switch {
		case !near(ip):
			x.Outside = "local"
		case ip.Proto != "tcp":
			x.Outside = "udp"
		case x.Outside != "open" && limited:
			x.Outside = "limited"
		case x.Outside != "open" && closed:
			x.Outside = "closed"
			// closed says nothing of an address nobody could try: a panel without IPv6, say
			for _, a := range addrs {
				if !looked[a.String()] && !(a.Is4() && ip.Family == "ipv6") && !(a.Is6() && ip.Family == "ipv4") {
					x.Outside = "partly"
				}
			}
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Proto < out[j].Proto
	})
	return out
}

func (p *Panel) staleInventory(srv *Server, inv *proto.Inventory) bool {
	return !srv.Online || inv == nil || now()-inv.At > policyStale
}

func (p *Panel) apiListening(w http.ResponseWriter, r *http.Request, a *Account) error {
	servers, err := p.serversOf(r.Context(), scopeAccount(r, a))
	if err != nil {
		return err
	}
	seen, err := p.reachOf(r.Context(), 0)
	if err != nil {
		return err
	}
	out := []listeningSummary{}
	for _, s := range servers {
		if s.Guest || s.FirstSeenAt == 0 {
			continue
		}
		inv := p.inventoryOf(s)
		v := listeningSummary{ServerID: s.ID, Server: s.Name, Stale: p.staleInventory(s, inv), Supported: s.caps().GuardMore, ManageOpen: []int{}}
		if inv != nil {
			v.At, v.Partial = inv.At, inv.Partial
		}
		for _, x := range listenPorts(s, inv, seen[s.ID]) {
			if x.Outside == "local" {
				continue
			}
			v.Ports++
			if x.Program == "unknown" && x.UID != -1 {
				v.Unknown++
			}
			switch x.Outside {
			case "open":
				v.Open++
				if x.Manage && !slices.Contains(v.ManageOpen, x.Port) {
					v.ManageOpen = append(v.ManageOpen, x.Port)
				}
			case "unverified", "partly":
				v.Unverified++
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (p *Panel) apiServerListening(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	if s.Guest {
		return ownerOnly(s, "what listens on it")
	}
	seen, err := p.reachOf(r.Context(), s.ID)
	if err != nil {
		return err
	}
	inv := p.inventoryOf(s)
	v := listeningView{Supported: s.caps().GuardMore, Stale: p.staleInventory(s, inv), Ports: listenPorts(s, inv, seen[s.ID]),
		PanelHere: p.hostsPanel(r.Context(), s), NAT: behindNAT(s)}
	if inv != nil {
		v.At, v.Partial, v.RulesAt = inv.At, inv.Partial, inv.RulesAt
	}
	for _, x := range seen[s.ID] {
		v.CheckedAt = max(v.CheckedAt, x.At)
	}
	if at, ok := p.reaching.Load(s.ID); ok && now()-at.(int64) < 180 {
		v.Checking = true
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// apiCheckListening tries a server's TCP ports from outside: from the panel, or from another server.
func (p *Panel) apiCheckListening(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in listeningCheck
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if s.Guest {
		return ownerOnly(s, "what listens on it")
	}
	inv := p.inventoryOf(s)
	ports, _ := reachPorts(s, inv)
	addrs := reachAddrs(s)
	switch {
	case p.staleInventory(s, inv):
		return errStatus(http.StatusConflict, s.Name+" has not said lately what listens on it: is it online?")
	case len(ports) == 0:
		return errStatus(http.StatusConflict, "nothing on "+s.Name+" listens on a TCP port that others could reach")
	case len(addrs) == 0:
		return errStatus(http.StatusConflict, "no public address of "+s.Name+" is known")
	}
	if at, ok := p.reaching.Load(s.ID); ok && now()-at.(int64) < 60 {
		return errStatus(http.StatusConflict, "its ports are being tried already: look again in a minute")
	}
	if in.From == 0 {
		if p.hostsPanel(r.Context(), s) {
			return errStatus(http.StatusConflict, "the panel runs on this very server, so it cannot see what outsiders see: try from another server")
		}
		p.reaching.Store(s.ID, now())
		go p.reachFromPanel(context.WithoutCancel(r.Context()), s.ID, addrs, ports)
		writeJSON(w, http.StatusAccepted, listeningChecking{Ports: len(ports)})
		return nil
	}
	from, err := p.ownServer(r.Context(), a, in.From)
	switch {
	case err != nil:
		return err
	case from.ID == s.ID:
		return errStatus(http.StatusBadRequest, "choose another server to try from: a server sees itself from inside")
	case from.Guest:
		return ownerOnly(from, "trying ports from it")
	case !from.caps().GuardMore:
		return errStatus(http.StatusConflict, from.Name+" needs agent 1.7.5 or later for this - upgrade its agent first (nobody is disconnected by that)")
	case !from.Online:
		return errStatus(http.StatusConflict, from.Name+" is offline: try from another server")
	}
	req := proto.PortCheck{For: s.ID, Ports: ports}
	for _, x := range addrs {
		req.Addrs = append(req.Addrs, x.String())
	}
	args, _ := json.Marshal(req)
	if _, err := p.db.Exec1(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, ?, ?, ?)`,
		from.ID, proto.ActionCheckPorts, string(args), now(), a.ID); err != nil {
		return err
	}
	p.reaching.Store(s.ID, now())
	p.touchServers(from.ID)
	writeJSON(w, http.StatusAccepted, listeningChecking{Ports: len(ports)})
	return nil
}

// reachCheck does the panel's own look (tests replace it).
var reachCheck = func(ctx context.Context, addrs []netip.Addr, ports []int) []proto.PortSeen {
	return reach.Check(ctx, addrs, ports, func(a netip.Addr) bool { return !publicAddr(a) })
}

func (p *Panel) reachFromPanel(ctx context.Context, server int64, addrs []netip.Addr, ports []int) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	defer p.reaching.Delete(server)
	seen := reachCheck(ctx, addrs, ports)
	logErr("ports seen from outside", p.db.Write(ctx, func(tx *sql.Tx) error { return storeReach(tx, server, 0, seen) }))
}

// storeReach keeps what one look saw, and what later ones are compared with (base): a port counts as closed
// once two looks in a row found it so - one may have met a network in trouble. A check that could not be
// made never takes the place of one that was.
func storeReach(tx *sql.Tx, server, from int64, seen []proto.PortSeen) error {
	for _, x := range seen {
		var base string
		var shut int
		err := tx.QueryRow(`SELECT base, shut FROM port_reach WHERE server_id = ? AND addr = ? AND port = ? AND from_id = ?`,
			server, x.Addr, x.Port, from).Scan(&base, &shut)
		had := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		switch x.State {
		case proto.ReachOpen:
			shut = 0
			if base == "" {
				base = reachWasOpen
			}
		case proto.ReachRefused, proto.ReachSilent:
			if shut++; shut >= 2 {
				base = reachWasShut
			}
		default:
			if had {
				continue
			}
			x.State = proto.ReachUnknown
		}
		if _, err := tx.Exec(`INSERT INTO port_reach (server_id, addr, port, from_id, state, base, shut, ms, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(server_id, addr, port, from_id) DO UPDATE SET state = excluded.state, base = excluded.base, shut = excluded.shut,
			ms = excluded.ms, at = excluded.at`, server, x.Addr, x.Port, from, x.State, base, shut, max(x.MS, 0), now()); err != nil {
			return err
		}
	}
	return nil
}

const reachWasOpen, reachWasShut = "open", "closed"

// finishPortCheck takes what another server's agent saw - only of what it was asked to try - and returns a
// line for the timeline.
func (p *Panel) finishPortCheck(tx *sql.Tx, from *Server, ar proto.ActionResult) string {
	var raw string
	var req proto.PortCheck
	var res proto.PortCheckResult
	_ = tx.QueryRow(`SELECT args FROM actions WHERE id = ? AND server_id = ?`, ar.ID, from.ID).Scan(&raw)
	if json.Unmarshal([]byte(raw), &req) != nil {
		return "the ports could not be tried"
	}
	p.reaching.Delete(req.For)
	if !ar.OK || json.Unmarshal([]byte(ar.Output), &res) != nil {
		return "the ports could not be tried: " + cleanNote(firstLine(ar.Output), 200)
	}
	var name string
	var account int64
	if tx.QueryRow(`SELECT name, account_id FROM servers WHERE id = ? AND deleted_at = 0`, req.For).Scan(&name, &account) != nil || account != from.AccountID {
		return "the server whose ports were tried is gone"
	}
	open := 0
	var kept []proto.PortSeen
	for _, x := range res.Seen {
		if slices.Contains(req.Addrs, x.Addr) && slices.Contains(req.Ports, x.Port) && len(kept) < proto.PortCheckMax {
			kept = append(kept, x)
			if x.State == proto.ReachOpen {
				open++
			}
		}
	}
	logErr("ports seen from outside", storeReach(tx, req.For, from.ID, kept))
	return fmt.Sprintf("tried %d TCP port(s) of %s from here: %d answered", len(req.Ports), name, open)
}

// reachFindings are the management ports that could not be reached from outside before, and can be now. They go the way of the health check's own findings (health.go).
func (p *Panel) reachFindings(ctx context.Context, srv *Server) []proto.Finding {
	inv := p.inventoryOf(srv)
	if inv == nil || slices.Contains(srv.WatchOff, "ports") {
		return nil
	}
	seen, err := p.reachOf(ctx, srv.ID)
	if err != nil || len(seen[srv.ID]) == 0 {
		return nil
	}
	var out []proto.Finding
	told := map[string]bool{}
	for _, x := range listenPorts(srv, inv, seen[srv.ID]) {
		if !x.Manage || x.Outside == "local" || x.Outside == "limited" {
			continue
		}
		for _, s := range x.Reach {
			key := fmt.Sprintf("port-reach:tcp:%d", x.InvPort.Port)
			if s.State != proto.ReachOpen || s.base != reachWasShut || told[key] {
				continue
			}
			told[key] = true
			from := "the panel"
			if s.From != 0 {
				from = s.FromName
			}
			out = append(out, proto.Finding{Key: key, Kind: proto.FindPort, Severity: proto.SevHigh, Lasting: true,
				Title: fmt.Sprintf("The management port %d/tcp can be reached from outside now", x.InvPort.Port),
				Detail: fmt.Sprintf("%s holds it. It answered at %s when %s tried it; it did not before. "+
					"Let in only the addresses that need it (Security › IP allowlist), or mark this expected if you opened it.",
					nz(x.Program, "A program that is not known"), netip.AddrPortFrom(netip.MustParseAddr(s.Addr), uint16(s.Port)), from)}) //nolint:gosec // a port
		}
	}
	return out
}

// reachJob has the panel look at the servers whose turn it is.
func (p *Panel) reachJob(ctx context.Context) {
	if !p.reachBusy.TryLock() {
		return
	}
	defer p.reachBusy.Unlock()
	ids := map[int64]int64{}
	rows, err := p.db.QueryContext(ctx, `SELECT s.id, COALESCE((SELECT MAX(at) FROM port_reach r WHERE r.server_id = s.id AND r.from_id = 0), 0)
		FROM servers s WHERE s.deleted_at = 0 AND s.guest = 0 AND s.online = 1`)
	if err != nil {
		logErr("ports seen from outside", err)
		return
	}
	for rows.Next() {
		var id, at int64
		if rows.Scan(&id, &at) == nil {
			ids[id] = at
		}
	}
	rows.Close()
	done := 0
	for id, at := range ids {
		ls := p.live.get(id)
		if ls == nil || ls.Live.Inventory == nil {
			continue
		}
		srv, err := p.serverByID(ctx, id)
		if err != nil || slices.Contains(srv.WatchOff, "ports") {
			continue
		}
		inv := ls.Live.Inventory
		ports, _ := reachPorts(srv, inv)
		addrs := reachAddrs(srv)
		sig := fmt.Sprint(addrs, ports)
		was, known := p.reachSig.Swap(id, sig)
		tried, _ := p.reachAt.Load(id)
		if t, ok := tried.(int64); ok {
			at = max(at, t) // a look that saw nothing at all counts too
		}
		if len(ports) == 0 || len(addrs) == 0 || p.staleInventory(srv, inv) || now()-at < reachEvery && (!known || was == sig) {
			continue
		}
		if p.hostsPanel(ctx, srv) || ctx.Err() != nil {
			continue
		}
		p.reachAt.Store(id, now())
		p.reaching.Store(id, now())
		p.reachFromPanel(ctx, id, addrs, ports)
		if done++; done == reachTurn {
			return
		}
	}
}
