package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The audit records, for the supervisor (read-only tokens may read them): the change log and what
// became of each change on each server, a server's revisions, gaps in what was collected, a health
// finding's history, users' forwarding usage by rule and authorization, and where destinations came
// from. Every list is searchable by time and by what it is about, and links to the related records.

// changeView is one change in the log.
type changeView struct {
	ID        int64             `json:"id"`
	TS        int64             `json:"ts"`
	Channel   string            `json:"channel" doc:"browser | token | plugin | mcp | user"`
	Actor     string            `json:"actor" doc:"Who: the account, 'token <name>', 'plugin <id>', 'assistant (...)', or the user's name"`
	TokenID   int64             `json:"token_id,omitempty"`
	UserID    int64             `json:"user_id,omitempty" doc:"A user changing something on their own page"`
	IP        string            `json:"ip"`
	Method    string            `json:"method"`
	Route     string            `json:"route" doc:"The API route, e.g. /api/servers/{id}/nodes"`
	Path      string            `json:"path"`
	Resources map[string]string `json:"resources" doc:"What the path names: server, node, user, forward ..."`
	Body      json.RawMessage   `json:"body,omitempty" doc:"What it asked for, with secret values redacted (when the log keeps requests)"`
	Note      string            `json:"note,omitempty" doc:"Why the request is not kept: too long, not JSON"`
	Status    int               `json:"status"`
	Error     string            `json:"error,omitempty"`
	MS        int64             `json:"ms"`
	Servers   []changeServer    `json:"servers" doc:"The servers it marked for an update, and what became of it there"`
}

// changeServer is what became of a change on one server.
type changeServer struct {
	ServerID int64   `json:"server_id"`
	Server   string  `json:"server"`
	Rev      *revRow `json:"revision,omitempty" doc:"The revision that carried it; missing: not known (the panel restarted before it was compiled, or not compiled yet)"`
	Outcome  string  `json:"outcome" doc:"sent | applied | partial | pending | superseded | unchanged (the server's configuration was already so) | unknown"`
}

// revRow is one configuration revision of a server.
type revRow struct {
	ID         int64   `json:"id"`
	ServerID   int64   `json:"server_id"`
	Rev        string  `json:"rev"`
	CompiledAt int64   `json:"compiled_at"`
	Outcome    string  `json:"outcome" doc:"sent (nothing heard yet) | applied | partial (applied with errors) | pending (waits for a confirmed restart) | superseded (a newer one came before it was reported)"`
	AppliedAt  int64   `json:"applied_at" doc:"When the agent first reported it; 0 = not reported"`
	Errors     string  `json:"errors,omitempty"`
	Pending    string  `json:"pending,omitempty"`
	EndedAt    int64   `json:"ended_at" doc:"When a newer revision replaced it; 0 = in force or offered now"`
	Changes    []int64 `json:"changes,omitempty" doc:"The changes it carried (ids in the change log)"`
	mark       int64
	boot       string
}

func qInt(r *http.Request, k string) int64 {
	v, _ := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
	return v
}

// timeRange reads from/to (Unix seconds); to defaults to now, from to days before it.
func timeRange(r *http.Request, days int) (int64, int64) {
	to := qInt(r, "to")
	if to <= 0 {
		to = now() + 60
	}
	from := qInt(r, "from")
	if from <= 0 {
		from = to - int64(days)*86400
	}
	return from, to
}

func (p *Panel) apiAuditChanges(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	from, to := timeRange(r, 30)
	where, args := `c.ts >= ? AND c.ts <= ?`, []any{from, to}
	if !a.IsOwner() {
		where += ` AND c.account_id = ?`
		args = append(args, a.ID)
	}
	q := r.URL.Query()
	if v := q.Get("channel"); v != "" {
		where += ` AND c.channel = ?`
		args = append(args, v)
	}
	if v := qInt(r, "server_id"); v > 0 {
		where += ` AND (c.id IN (SELECT change_id FROM audit_change_servers WHERE server_id = ?) OR c.resources LIKE ?)`
		args = append(args, v, `%"server":"`+strconv.FormatInt(v, 10)+`"%`)
	}
	if v := qInt(r, "user_id"); v > 0 {
		where += ` AND (c.sub_id = ? OR c.resources LIKE ?)`
		args = append(args, v, `%"user":"`+strconv.FormatInt(v, 10)+`"%`)
	}
	for _, k := range []string{"node", "forward"} {
		if v := qInt(r, k+"_id"); v > 0 {
			where += ` AND c.resources LIKE ?`
			args = append(args, `%"`+k+`":"`+strconv.FormatInt(v, 10)+`"%`)
		}
	}
	switch q.Get("outcome") {
	case "ok":
		where += ` AND c.status < 400`
	case "failed":
		where += ` AND c.status >= 400`
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		where += ` AND (c.path LIKE ? OR c.actor LIKE ? OR c.body LIKE ? OR c.error LIKE ?)`
		like := "%" + v + "%"
		args = append(args, like, like, like, like)
	}
	if v := q.Get("rev"); v != "" { // the changes a revision carried
		where += ` AND c.id IN (SELECT s.change_id FROM audit_change_servers s JOIN server_revs v ON v.server_id = s.server_id
			WHERE v.rev = ? AND v.boot = c.boot AND s.mark <= v.mark)`
		args = append(args, v)
	}
	if v := qInt(r, "before"); v > 0 {
		where += ` AND c.id < ?`
		args = append(args, v)
	}
	limit := min(max(int(qInt(r, "limit")), 1), 500)
	if qInt(r, "limit") == 0 {
		limit = 100
	}
	list, err := p.changes(ctx, where, args, limit)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (p *Panel) apiAuditChange(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	where, args := `c.id = ?`, []any{id}
	if !a.IsOwner() {
		where += ` AND c.account_id = ?`
		args = append(args, a.ID)
	}
	list, err := p.changes(r.Context(), where, args, 1)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return errNotFound
	}
	writeJSON(w, http.StatusOK, list[0])
	return nil
}

func (p *Panel) changes(ctx context.Context, where string, args []any, limit int) ([]changeView, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT c.id, c.ts, c.channel, c.actor, c.token_id, c.sub_id, c.ip, c.method, c.route,
		c.path, c.resources, c.body, c.status, c.error, c.ms FROM audit_changes c WHERE `+where+` ORDER BY c.id DESC LIMIT ?`,
		append(args, limit)...)
	if err != nil {
		return nil, err
	}
	out := []changeView{}
	for rows.Next() {
		var c changeView
		var res, body string
		if err := rows.Scan(&c.ID, &c.TS, &c.Channel, &c.Actor, &c.TokenID, &c.UserID, &c.IP, &c.Method, &c.Route, &c.Path,
			&res, &body, &c.Status, &c.Error, &c.MS); err != nil {
			rows.Close()
			return nil, err
		}
		c.Resources = map[string]string{}
		_ = json.Unmarshal([]byte(res), &c.Resources)
		switch {
		case strings.HasPrefix(body, "["):
			c.Note = body
		case body != "":
			c.Body = json.RawMessage(body)
		}
		c.Servers = []changeServer{}
		out = append(out, c)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Servers = p.changeServers(ctx, out[i].ID, out[i].TS)
	}
	return out, nil
}

// changeBoot is the panel run a change was made in.
func (p *Panel) changeBoot(ctx context.Context, change int64) string {
	var b string
	_ = p.db.QueryRowContext(ctx, `SELECT boot FROM audit_changes WHERE id = ?`, change).Scan(&b)
	return b
}

// changeServers follows a change to the revision of each server it marked.
func (p *Panel) changeServers(ctx context.Context, change, ts int64) []changeServer {
	rows, err := p.db.QueryContext(ctx, `SELECT s.server_id, COALESCE(v.name, 'Removed server'), s.mark FROM audit_change_servers s
		LEFT JOIN servers v ON v.id = s.server_id WHERE s.change_id = ? ORDER BY s.server_id`, change)
	if err != nil {
		return []changeServer{}
	}
	type m struct {
		id   int64
		name string
		mark int64
	}
	var marks []m
	for rows.Next() {
		var x m
		if rows.Scan(&x.id, &x.name, &x.mark) == nil {
			marks = append(marks, x)
		}
	}
	rows.Close()
	out := []changeServer{}
	boot := p.changeBoot(ctx, change)
	for _, x := range marks {
		cs := changeServer{ServerID: x.id, Server: x.name, Outcome: "unknown"}
		// the first revision of the panel run the change was made in whose mark covers it
		row := p.db.QueryRowContext(ctx, `SELECT id, server_id, rev, compiled_at, outcome, applied_at, errors, pending, ended_at, mark, boot
			FROM server_revs WHERE server_id = ? AND boot = ? AND mark >= ? ORDER BY id LIMIT 1`, x.id, boot, x.mark)
		var v revRow
		if row.Scan(&v.ID, &v.ServerID, &v.Rev, &v.CompiledAt, &v.Outcome, &v.AppliedAt, &v.Errors, &v.Pending, &v.EndedAt, &v.mark, &v.boot) == nil {
			cs.Rev, cs.Outcome = &v, v.Outcome
			if v.CompiledAt < ts {
				cs.Outcome = "unchanged" // the server's configuration was already so
			}
		}
		out = append(out, cs)
	}
	return out
}

func (p *Panel) apiServerRevisions(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := p.ownServer(ctx, a, id); err != nil {
		return err
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id, server_id, rev, compiled_at, outcome, applied_at, errors, pending, ended_at, mark, boot
		FROM server_revs WHERE server_id = ? ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		return err
	}
	out := []revRow{}
	for rows.Next() {
		var v revRow
		if err := rows.Scan(&v.ID, &v.ServerID, &v.Rev, &v.CompiledAt, &v.Outcome, &v.AppliedAt, &v.Errors, &v.Pending, &v.EndedAt, &v.mark, &v.boot); err != nil {
			rows.Close()
			return err
		}
		out = append(out, v)
	}
	rows.Close()
	// each revision carried the changes marked after the one before it, in the same run
	for i := range out {
		lo := int64(0)
		if i+1 < len(out) && out[i+1].boot == out[i].boot {
			lo = out[i+1].mark
		}
		crow, err := p.db.QueryContext(ctx, `SELECT DISTINCT s.change_id FROM audit_change_servers s JOIN audit_changes c ON c.id = s.change_id
			WHERE s.server_id = ? AND c.boot = ? AND s.mark > ? AND s.mark <= ? ORDER BY s.change_id LIMIT 50`,
			id, out[i].boot, lo, out[i].mark)
		if err != nil {
			continue
		}
		for crow.Next() {
			var c int64
			if crow.Scan(&c) == nil {
				out[i].Changes = append(out[i].Changes, c)
			}
		}
		crow.Close()
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// ---------------------------------------------------------------- gaps

type gapRow struct {
	ID       int64  `json:"id"`
	ServerID int64  `json:"server_id"`
	Server   string `json:"server"`
	Kind     string `json:"kind" doc:"ips | dests | events | pings (records the agent left out) | batches (reports that never came) | health (scans that did not come)"`
	Reason   string `json:"reason"`
	From     int64  `json:"from"`
	To       int64  `json:"to"`
	Lost     int64  `json:"lost" doc:"How many records or reports; 0 = not known"`
}

type gapsView struct {
	Gaps []gapRow `json:"gaps"`
	// Off: what is not collected at all now, by the supervisor's choice - not a gap, but no data
	Off []string `json:"off" doc:"Data not collected now by your settings: no record exists for it, which is not the same as none happening"`
}

func (p *Panel) apiAuditGaps(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	from, to := timeRange(r, 30)
	where, args := `g.to_ts >= ? AND g.from_ts <= ?`, []any{from, to}
	if v := qInt(r, "server_id"); v > 0 {
		where += ` AND g.server_id = ?`
		args = append(args, v)
	}
	if v := r.URL.Query().Get("kind"); v != "" {
		where += ` AND g.kind = ?`
		args = append(args, v)
	}
	if !a.IsOwner() {
		where += ` AND s.account_id = ?`
		args = append(args, a.ID)
	}
	rows, err := p.db.QueryContext(ctx, `SELECT g.id, g.server_id, COALESCE(s.name, 'Removed server'), g.kind, g.reason, g.from_ts, g.to_ts, g.lost
		FROM collection_gaps g LEFT JOIN servers s ON s.id = g.server_id WHERE `+where+` ORDER BY g.to_ts DESC LIMIT 500`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	v := gapsView{Gaps: []gapRow{}, Off: []string{}}
	for rows.Next() {
		var g gapRow
		if err := rows.Scan(&g.ID, &g.ServerID, &g.Server, &g.Kind, &g.Reason, &g.From, &g.To, &g.Lost); err != nil {
			return err
		}
		v.Gaps = append(v.Gaps, g)
	}
	set := p.settings()
	if !set.ConnLog {
		v.Off = append(v.Off, "Connecting addresses (Settings › Connection log is off)")
	}
	if !set.DestLog {
		v.Off = append(v.Off, "Destinations (Settings › Destination log is off)")
	}
	if !set.AuditChanges {
		v.Off = append(v.Off, "The change log (Settings › Audit)")
	}
	writeJSON(w, http.StatusOK, v)
	return rows.Err()
}

// ---------------------------------------------------------------- health history

type riskEventRow struct {
	ID       int64           `json:"id"`
	ServerID int64           `json:"server_id"`
	RiskID   int64           `json:"risk_id" doc:"0 = about the server's health checks, not one finding"`
	TS       int64           `json:"ts"`
	Kind     string          `json:"kind" doc:"found | holds | gone | decided | protect_asked | protect_done | protect_failed | resolved | still_holds | undo_asked | undone | undo_failed | baseline | scan_gap | dropped"`
	Actor    string          `json:"actor,omitempty"`
	Detail   string          `json:"detail"`
	Evidence json.RawMessage `json:"evidence,omitempty" doc:"What the agent reported, as it reported it"`
	StepID   int64           `json:"step_id,omitempty" doc:"The protective step it is about"`
}

func (p *Panel) apiHealthHistory(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := p.ownServer(ctx, a, id); err != nil {
		return err
	}
	from, to := timeRange(r, 90)
	where, args := `server_id = ? AND ts >= ? AND ts <= ?`, []any{id, from, to}
	if v := r.URL.Query().Get("risk_id"); v != "" {
		rid, _ := strconv.ParseInt(v, 10, 64)
		where += ` AND risk_id = ?`
		args = append(args, rid)
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id, server_id, risk_id, ts, kind, actor, detail, evidence, ref_id FROM risk_events
		WHERE `+where+` ORDER BY ts DESC, id DESC LIMIT 1000`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []riskEventRow{}
	for rows.Next() {
		var e riskEventRow
		var ev string
		if err := rows.Scan(&e.ID, &e.ServerID, &e.RiskID, &e.TS, &e.Kind, &e.Actor, &e.Detail, &ev, &e.StepID); err != nil {
			return err
		}
		if ev != "" && json.Valid([]byte(ev)) {
			e.Evidence = json.RawMessage(ev)
		}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, out)
	return rows.Err()
}

// ---------------------------------------------------------------- forwarding usage

type fwdUsageRow struct {
	Day        string `json:"day"`
	ForwardID  int64  `json:"forward_id"`
	Rule       string `json:"rule" doc:"The rule as it is - or was, when removed"`
	ListenPort int    `json:"listen_port"`
	Target     string `json:"target"`
	Removed    bool   `json:"removed"`
	UserID     int64  `json:"user_id" doc:"The user the rule belonged to on that day"`
	GrantID    int64  `json:"grant_id" doc:"The authorization it counted against on that day"`
	Up         int64  `json:"up"`
	Down       int64  `json:"down"`
	Conns      int64  `json:"conns" doc:"Connections opened (TCP) or flows started (UDP) through it"`
}

type fwdUsageView struct {
	Rows []fwdUsageRow `json:"rows" doc:"Per day and rule; days follow the panel's time zone"`
	// Grants: each authorization's own count this cycle, to set against the rows - they can differ by the
	// part of the day before a cycle began, which the days cannot split
	Grants []fwdUsageGrant `json:"grants"`
	Note   string          `json:"note"`
}

type fwdUsageGrant struct {
	ID         int64 `json:"id"`
	UserID     int64 `json:"user_id"`
	ServerID   int64 `json:"server_id"`
	CycleStart int64 `json:"cycle_start"`
	Used       int64 `json:"used" doc:"Billable this cycle: upload plus download, as the quota counts it"`
	UsedTotal  int64 `json:"used_total"`
}

func (p *Panel) apiForwardUsage(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	from := r.URL.Query().Get("from_day")
	if from == "" {
		from = p.dayKey(time.Now().AddDate(0, 0, -29))
	}
	to := r.URL.Query().Get("to_day")
	if to == "" {
		to = p.dayKey(time.Now())
	}
	where, args := `d.day >= ? AND d.day <= ? AND d.grant_id > 0`, []any{from, to}
	gwhere, gargs := `1 = 1`, []any{}
	for _, k := range []struct{ param, col, gcol string }{{"user_id", "d.sub_id", "sub_id"}, {"grant_id", "d.grant_id", "id"}} {
		if v := qInt(r, k.param); v > 0 {
			where += " AND " + k.col + " = ?"
			args = append(args, v)
			gwhere += " AND " + k.gcol + " = ?"
			gargs = append(gargs, v)
		}
	}
	if !a.IsOwner() {
		gwhere += " AND account_id = ?"
		gargs = append(gargs, a.ID)
		where += " AND d.grant_id IN (SELECT id FROM fwd_grants WHERE account_id = ?) "
		args = append(args, a.ID)
	}
	rows, err := p.db.QueryContext(ctx, `SELECT d.day, d.forward_id, COALESCE(f.name, g.name, ''), COALESCE(f.listen_port, g.listen_port, 0),
		COALESCE(f.target, g.target, ''), f.id IS NULL, d.sub_id, d.grant_id, d.up, d.down, d.conns
		FROM forward_daily d LEFT JOIN forwards f ON f.id = d.forward_id LEFT JOIN fwd_gone g ON g.forward_id = d.forward_id
		WHERE `+where+` ORDER BY d.day DESC, d.forward_id LIMIT 5000`, args...)
	if err != nil {
		return err
	}
	v := fwdUsageView{Rows: []fwdUsageRow{}, Grants: []fwdUsageGrant{},
		Note: "Rows count per day what the server measured on each rule (upload plus download is billable). Traffic of a day a cycle began in counts in that day's row, while the authorization counts only what came after the cycle began."}
	for rows.Next() {
		var x fwdUsageRow
		if err := rows.Scan(&x.Day, &x.ForwardID, &x.Rule, &x.ListenPort, &x.Target, &x.Removed, &x.UserID, &x.GrantID, &x.Up, &x.Down, &x.Conns); err != nil {
			rows.Close()
			return err
		}
		v.Rows = append(v.Rows, x)
	}
	rows.Close()
	grows, err := p.db.QueryContext(ctx, `SELECT id, sub_id, server_id, cycle_start, used, used_total FROM fwd_grants WHERE `+gwhere+` ORDER BY id`, gargs...)
	if err != nil {
		return err
	}
	defer grows.Close()
	for grows.Next() {
		var g fwdUsageGrant
		if grows.Scan(&g.ID, &g.UserID, &g.ServerID, &g.CycleStart, &g.Used, &g.UsedTotal) == nil {
			v.Grants = append(v.Grants, g)
		}
	}
	writeJSON(w, http.StatusOK, v)
	return grows.Err()
}

// ---------------------------------------------------------------- destinations

// destEvidence says where each destination record comes from, by the protocols it was seen through:
// WireGuard's are connections the kernel saw, the proxies' are what the device asked for.
func (p *Panel) destEvidence(ctx context.Context, list []destRow) {
	kinds := map[int64]string{}
	for i := range list {
		ev := ""
		for _, n := range list[i].nodes {
			if n == 0 {
				continue
			}
			k, ok := kinds[n]
			if !ok {
				_ = p.db.QueryRowContext(ctx, `SELECT kind FROM nodes WHERE id = ?`, n).Scan(&k)
				kinds[n] = k
			}
			e := "proxy_request"
			if k == "wireguard" {
				e = "observed_connection"
			} else if k == "" {
				continue
			}
			if ev != "" && ev != e {
				ev = "mixed"
			} else if ev == "" {
				ev = e
			}
		}
		if ev == "" {
			ev = "unknown"
		}
		list[i].Evidence = ev
	}
}
