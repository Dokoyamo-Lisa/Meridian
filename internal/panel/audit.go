package panel

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"meridian/internal/proto"
)

// The change log (audit_changes). Every request that may change something - anything but GET and
// HEAD, and the POSTs that only check - is recorded once it has been answered, whether it worked or
// not:
//
//   - who: the supervisor's account; the channel - a browser session, an API token (its id and name,
//     never the token), a plugin (its id), the assistant over MCP (with the token it came with), or a
//     user on their own page; and the address the request came from;
//   - what: the route as the API names it, the path, the resources the path names (user, server,
//     protocol, forward ...), and - when Settings.AuditBodies - the request itself with every value
//     whose name says it is secret replaced by "[redacted]";
//   - the answer: its status, the error it gave, how long it took;
//   - the servers it marked for an update, each with its mark, which leads to the revision that
//     carried the change and what the agent said about it (audit_revs.go).
//
// What the log does not hold: the values as they were before the change (the request says what it
// asked for, not what it replaced), and changes made other than through the API - the Telegram bot,
// the panel's own jobs (cycle resets, end dates, automatic relays) - which are in the timeline
// (events). The log is on by default; turning it off takes a signed-in browser.

type viaKeyT struct{}

// viaKey marks requests the panel makes to itself on someone's behalf: "mcp" for the assistant.
var viaKey = viaKeyT{}

// changeWriter remembers the status and the start of an error answer.
type changeWriter struct {
	http.ResponseWriter
	status int
	errBuf bytes.Buffer
}

func (w *changeWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *changeWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.status >= 400 && w.errBuf.Len() < 600 {
		w.errBuf.Write(b[:min(len(b), 600-w.errBuf.Len())])
	}
	return w.ResponseWriter.Write(b)
}

func (w *changeWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *changeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// changeActor is who makes a change.
type changeActor struct {
	account int64
	channel string // browser | token | plugin | mcp | user
	name    string
	token   int64
	sub     int64
}

// maxAuditBody is the most of a request the log keeps.
const maxAuditBody = 64 << 10

// audited runs h for a request that may change something and records it in the change log.
func (p *Panel) audited(w http.ResponseWriter, r *http.Request, who changeActor, h func(w http.ResponseWriter, r *http.Request)) {
	set := p.settings()
	if readOnlyMethod(r.Method) || (r.Method == http.MethodPost && readOnlyPost[r.URL.Path]) || !set.AuditChanges {
		h(w, r)
		return
	}
	var body []byte
	if r.Body != nil && set.AuditBodies {
		// a copy of at most maxAuditBody+1 bytes for the log; the handler reads the whole body as sent
		head, _ := io.ReadAll(io.LimitReader(r.Body, maxAuditBody+1))
		body = head
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(head), r.Body), r.Body}
	}
	start, mark := time.Now(), p.hub.markNow()
	cw := &changeWriter{ResponseWriter: w}
	h(cw, r)
	if cw.status == 0 {
		cw.status = http.StatusOK
	}
	marks := p.hub.marksSince(mark)
	errText := ""
	if cw.status >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(cw.errBuf.Bytes(), &e) == nil {
			errText = e.Error
		}
	}
	res, _ := json.Marshal(pathResources(r))
	kept := ""
	if set.AuditBodies {
		kept = redactBody(body)
	}
	route := r.Pattern
	if _, after, ok := strings.Cut(route, " "); ok {
		route = after
	}
	ctx := context.WithoutCancel(r.Context())
	err := p.db.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO audit_changes (ts, account_id, channel, actor, token_id, sub_id, ip, method, route, path,
			resources, body, status, error, ms, boot) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			start.Unix(), who.account, who.channel, truncate(who.name, 120), who.token, who.sub, p.clientIP(r), r.Method,
			truncate(route, 200), truncate(r.URL.Path, 300), string(res), kept, cw.status, truncate(errText, 500),
			time.Since(start).Milliseconds(), p.hub.boot)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		for sid, m := range marks {
			if _, err := tx.Exec(`INSERT INTO audit_change_servers (change_id, server_id, mark) VALUES (?, ?, ?)`, id, sid, m); err != nil {
				return err
			}
		}
		return nil
	})
	logErr("change log", err)
}

// actorOf says who makes a request of the supervisor's API.
func (p *Panel) actorOf(r *http.Request, a *Account, ai authInfo) changeActor {
	who := changeActor{account: a.ID, channel: "browser", name: a.Username}
	switch {
	case ai.Plugin != "":
		who.channel, who.name = "plugin", "plugin "+ai.Plugin
	case ai.Token:
		who.channel, who.token = "token", ai.TokenID
		var name string
		if p.db.QueryRow(`SELECT name FROM api_tokens WHERE id = ?`, ai.TokenID).Scan(&name) == nil {
			who.name = "token " + name
		}
	}
	if via, _ := r.Context().Value(viaKey).(string); via == "mcp" {
		who.channel = "mcp"
		if who.name == a.Username {
			who.name = "assistant (" + a.Username + ")"
		} else {
			who.name = "assistant (" + who.name + ")"
		}
	}
	return who
}

var wildcardRE = regexp.MustCompile(`\{([a-z_]+)\}`)

// pathResources are the resources a request's path names: {"id": "12", "entry": "3"} - with the kind
// the route puts before them ("servers/{id}" -> "server": "12").
func pathResources(r *http.Request) map[string]string {
	out := map[string]string{}
	pattern := r.Pattern
	if _, after, ok := strings.Cut(pattern, " "); ok {
		pattern = after
	}
	parts := strings.Split(strings.Trim(pattern, "/"), "/")
	for i, part := range parts {
		m := wildcardRE.FindStringSubmatch(part)
		if m == nil {
			continue
		}
		v := r.PathValue(m[1])
		if v == "" {
			continue
		}
		name := m[1]
		if name == "id" && i > 0 {
			name = strings.TrimSuffix(strings.TrimSuffix(parts[i-1], "s"), "e") // servers -> server, nodes -> node
			if parts[i-1] == "users" {
				name = "user"
			}
		}
		out[name] = truncate(v, 80)
	}
	return out
}

// secretName says whether a field's name says its value is secret.
var secretName = regexp.MustCompile(`(?i)pass|secret|token|private|psk|credential|cookie|otp|totp|seed|signature|webhook|cert|key$|_key|^key|auth|code$|^code`)

// redactBody keeps a request for the log: JSON with every secret value replaced, anything else only
// its size.
func redactBody(b []byte) string {
	if len(bytes.TrimSpace(b)) == 0 {
		return ""
	}
	if len(b) > maxAuditBody {
		return fmt.Sprintf("[%d bytes, too long to keep]", len(b))
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Sprintf("[%d bytes, not JSON]", len(b))
	}
	out, _ := json.Marshal(redact(v, ""))
	return string(out)
}

func redact(v any, key string) any {
	if key != "" && secretName.MatchString(key) {
		switch v.(type) {
		case nil, bool: // a switch tells nothing secret ("totp": false)
			return v
		}
		return "[redacted]"
	}
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = redact(e, k)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = redact(e, key)
		}
		return x
	case string:
		// configuration code and scripts may carry secrets of their own: kept as their size only
		if len(x) > 2000 || strings.Contains(x, "-----BEGIN") {
			return fmt.Sprintf("[%d characters]", len(x))
		}
	}
	return v
}

// ---------------------------------------------------------------- collection gaps

// batchSubs reads the users a batch names - and only those - with when their cycle began.
func batchSubs(tx *sql.Tx, account int64, b *proto.Batch, ok map[int64]bool, start map[int64]int64) error {
	ids := map[int64]bool{}
	for _, t := range b.Traffic {
		ids[t.Sub] = true
	}
	for _, x := range b.IPs {
		ids[x.Sub] = true
	}
	for _, x := range b.Dests {
		ids[x.Sub] = true
	}
	list := make([]any, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	for len(list) > 0 {
		n := min(len(list), 400)
		chunk := list[:n]
		list = list[n:]
		q := `SELECT id, cycle_start FROM subs WHERE account_id = ? AND id IN (?` + strings.Repeat(", ?", len(chunk)-1) + `)`
		rows, err := tx.Query(q, append([]any{account}, chunk...)...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, s int64
			if rows.Scan(&id, &s) == nil {
				ok[id], start[id] = true, s
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

// gapReasons say why a kind of record has a gap.
var gapReasons = map[string]string{
	proto.DropIPs:    "the agent's limit of client addresses for one report was reached: these were left out (traffic was counted in full)",
	proto.DropDests:  "the agent's limit of destinations for one report was reached: these were left out (traffic was counted in full)",
	proto.DropEvents: "more agent events came than one report keeps: the oldest were left out",
	proto.DropPings:  "more ping rounds came than the agent keeps while the panel is away: the oldest were left out",
}

// recordDrops keeps what a batch says the agent could not keep, as gaps.
func recordDrops(tx *sql.Tx, srv *Server, b *proto.Batch, ts int64) error {
	for kind, n := range b.Dropped {
		why, ok := gapReasons[kind]
		if !ok || n <= 0 {
			continue
		}
		from := b.From
		if from <= 0 || from > ts {
			from = ts
		}
		if _, err := tx.Exec(`INSERT INTO collection_gaps (server_id, kind, reason, from_ts, to_ts, lost, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			srv.ID, kind, why, from, ts, n, now()); err != nil {
			return err
		}
	}
	return nil
}

// seqGap keeps batches the panel never got: an agent's numbers jumped (its outbox was lost or cut).
func seqGap(tx *sql.Tx, srv *Server, last int64, b *proto.Batch, ts int64) error {
	if last <= 0 || b.Seq <= last+1 {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO collection_gaps (server_id, kind, reason, from_ts, to_ts, lost, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		srv.ID, "batches", fmt.Sprintf("reports %d to %d never reached the panel: what they counted is not known", last+1, b.Seq-1),
		srv.LastSeenAt, ts, b.Seq-last-1, now())
	return err
}

// auditRetention keeps the audit records for Settings.AuditRetention days - and each server's last
// 20 revisions whatever their age.
func auditRetention(tx *sql.Tx, set Settings) error {
	cut := now() - int64(set.AuditRetention)*86400
	for _, q := range []string{
		`DELETE FROM audit_change_servers WHERE change_id IN (SELECT id FROM audit_changes WHERE ts < ?)`,
		`DELETE FROM audit_changes WHERE ts < ?`,
		`DELETE FROM collection_gaps WHERE to_ts < ?`,
		`DELETE FROM risk_events WHERE ts < ?`,
	} {
		if _, err := tx.Exec(q, cut); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DELETE FROM server_revs WHERE compiled_at < ? AND id NOT IN
		(SELECT id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY server_id ORDER BY id DESC) AS n FROM server_revs) ranked WHERE n <= 20)`, cut)
	return err
}
