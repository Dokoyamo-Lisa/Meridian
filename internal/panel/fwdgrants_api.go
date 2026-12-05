package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The API of users' port forwarding (fwdgrants.go): the supervisor's authorizations under
// /api/forward-grants, the user's own rules under /api/portal/forwards.

var fwdNetworks = []string{"tcp", "udp", "tcp+udp"}

// fwdGrantInput sets an authorization; on create user_id and server_id are required.
type fwdGrantInput struct {
	SubID     *int64    `json:"user_id" doc:"On create: the user"`
	ServerID  *int64    `json:"server_id" doc:"On create: the server"`
	Network   *string   `json:"network" doc:"tcp, udp or tcp+udp (default)"`
	PortFrom  *int      `json:"port_from" doc:"First entry port the user may use (with port_to); both 0 = any free port from 1024 up"`
	PortTo    *int      `json:"port_to" doc:"Last entry port the user may use"`
	MaxRules  *int      `json:"max_rules" doc:"The most rules (1-1000; default 5)"`
	Quota     *int64    `json:"quota" doc:"Bytes per cycle, upload plus download, for all the rules together; 0 = unlimited"`
	Mbps      *int      `json:"mbps" doc:"Speed all the rules share, each way, in Mbit/s; 0 = unlimited"`
	ExpiresAt *int64    `json:"expires_at" doc:"When the rules stop (Unix seconds); 0 = never"`
	ResetDay  *int      `json:"reset_day" doc:"Day of the month the usage starts over (1-31); 0 = never"`
	Enabled   *bool     `json:"enabled" doc:"Off stops every rule and ends the connections open through them"`
	Allow     *[]string `json:"allow_targets" doc:"Networks the rules may lead to that are refused otherwise: addresses, CIDRs, 'self' for the server itself"`
	Note      *string   `json:"note"`
}

// apply checks the input onto g.
func (in fwdGrantInput) apply(g *FwdGrant) error {
	if in.Network != nil {
		if !slices.Contains(fwdNetworks, *in.Network) {
			return errStatus(http.StatusBadRequest, "network must be tcp, udp or tcp+udp")
		}
		g.Network = *in.Network
	}
	if in.PortFrom != nil {
		g.PortFrom = *in.PortFrom
	}
	if in.PortTo != nil {
		g.PortTo = *in.PortTo
	}
	if g.PortFrom == 0 && g.PortTo != 0 || g.PortFrom != 0 && g.PortTo == 0 {
		return errStatus(http.StatusBadRequest, "give both port_from and port_to, or neither for any free port")
	}
	if g.PortFrom != 0 && (g.PortFrom < 1 || g.PortTo > 65535 || g.PortFrom > g.PortTo) {
		return errStatus(http.StatusBadRequest, "the port range must be within 1-65535, the first port not after the last")
	}
	if in.MaxRules != nil {
		g.MaxRules = *in.MaxRules
	}
	if g.MaxRules < 1 || g.MaxRules > 1000 {
		return errStatus(http.StatusBadRequest, "max_rules must be between 1 and 1000")
	}
	if in.Quota != nil {
		if *in.Quota < 0 {
			return errStatus(http.StatusBadRequest, "quota can't be negative (0 = unlimited)")
		}
		g.Quota = *in.Quota
	}
	if in.Mbps != nil {
		if *in.Mbps < 0 || *in.Mbps > 100_000 {
			return errStatus(http.StatusBadRequest, "mbps must be between 0 (unlimited) and 100000")
		}
		g.Mbps = *in.Mbps
	}
	if in.ExpiresAt != nil {
		if *in.ExpiresAt < 0 {
			return errStatus(http.StatusBadRequest, "expires_at can't be negative (0 = never)")
		}
		g.ExpiresAt = *in.ExpiresAt
	}
	if in.ResetDay != nil {
		if *in.ResetDay < 0 || *in.ResetDay > 31 {
			return errStatus(http.StatusBadRequest, "reset_day must be between 1 and 31, or 0 for never")
		}
		g.ResetDay = *in.ResetDay
	}
	if in.Enabled != nil {
		g.Enabled = *in.Enabled
	}
	if in.Allow != nil {
		allow, err := cleanAllow(*in.Allow)
		if err != nil {
			return err
		}
		g.Allow = allow
	}
	if in.Note != nil {
		g.Note = cleanNote(*in.Note, 500)
	}
	return nil
}

// ownGrant loads an authorization the account may manage.
func (p *Panel) ownGrant(ctx context.Context, a *Account, id int64) (*FwdGrant, error) {
	g, err := p.fwdGrantByID(ctx, id)
	if err != nil {
		return nil, errNotFound
	}
	if !a.IsOwner() && g.AccountID != a.ID {
		return nil, errNotFound
	}
	return g, nil
}

// grantFull is grantView with the user and the server loaded.
func (p *Panel) grantFull(ctx context.Context, g *FwdGrant, withDays bool) fwdGrantView {
	s, _ := p.subByID(ctx, g.SubID)
	srv, _ := p.serverByID(ctx, g.ServerID)
	v := p.grantView(ctx, g, s, srv, withDays)
	return v
}

func (p *Panel) apiFwdGrants(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	where, args := "1 = 1", []any{}
	if !a.IsOwner() {
		where, args = "account_id = ?", append(args, a.ID)
	}
	for _, k := range []struct{ param, col string }{{"user_id", "sub_id"}, {"server_id", "server_id"}} {
		if v := r.URL.Query().Get(k.param); v != "" {
			id, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return errStatus(http.StatusBadRequest, k.param+" must be a number")
			}
			where += " AND " + k.col + " = ?"
			args = append(args, id)
		}
	}
	grants, err := p.fwdGrantsWhere(ctx, where, args...)
	if err != nil {
		return err
	}
	out := []fwdGrantView{}
	for _, g := range grants {
		out = append(out, p.grantFull(ctx, g, false))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (p *Panel) apiFwdGrant(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	g, err := p.ownGrant(r.Context(), a, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p.grantFull(r.Context(), g, true))
	return nil
}

func (p *Panel) apiCreateFwdGrant(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	var in fwdGrantInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.SubID == nil || in.ServerID == nil {
		return errStatus(http.StatusBadRequest, "user_id and server_id are required")
	}
	s, err := p.ownSub(ctx, a, *in.SubID)
	if err != nil {
		return err
	}
	srv, err := p.ownServer(ctx, a, *in.ServerID)
	if err != nil {
		return err
	}
	if srv.Guest {
		return errStatus(http.StatusBadRequest, "port forwarding for users needs one of your own servers - this one is shared with you")
	}
	if s.AccountID != srv.AccountID {
		return errStatus(http.StatusBadRequest, "the user and the server belong to different accounts")
	}
	if noNftables(srv) {
		return errStatus(http.StatusBadRequest, "users' port forwarding needs nftables on the server: "+nftMissing)
	}
	g := &FwdGrant{AccountID: srv.AccountID, SubID: s.ID, ServerID: srv.ID, Network: "tcp+udp", MaxRules: 5, Enabled: true, Allow: []string{}}
	if err := in.apply(g); err != nil {
		return err
	}
	allow, _ := json.Marshal(g.Allow)
	t := now()
	res, err := p.db.Exec1(`INSERT INTO fwd_grants (account_id, sub_id, server_id, network, port_from, port_to, max_rules, quota,
		reset_day, cycle_start, mbps, expires_at, enabled, allow_targets, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, g.AccountID, g.SubID, g.ServerID, g.Network, g.PortFrom, g.PortTo,
		g.MaxRules, g.Quota, g.ResetDay, t, g.Mbps, g.ExpiresAt, g.Enabled, string(allow), g.Note, t, t)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return errStatus(http.StatusConflict, s.Name+" already has port forwarding on "+srv.Name+" - change that one")
		}
		return err
	}
	g.ID, _ = res.LastInsertId()
	p.event(srv.AccountID, "info", "fwd_grant_added", srv.ID, s.ID, a.ID, fmt.Sprintf("%s may forward ports on %s", s.Name, srv.Name), nil)
	g, err = p.fwdGrantByID(ctx, g.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, p.grantFull(ctx, g, false))
	return nil
}

func (p *Panel) apiUpdateFwdGrant(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	g, err := p.ownGrant(ctx, a, id)
	if err != nil {
		return err
	}
	var in fwdGrantInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.SubID != nil && *in.SubID != g.SubID || in.ServerID != nil && *in.ServerID != g.ServerID {
		return errStatus(http.StatusBadRequest, "the user and the server of an authorization can't change - give a new one")
	}
	if err := in.apply(g); err != nil {
		return err
	}
	if g.Quota == 0 || g.Used < g.Quota { // data again: the alerts may come again this cycle
		g.Alerted &^= fwdAlertUsed
		if g.Quota == 0 || g.Used*5 < g.Quota*4 {
			g.Alerted &^= fwdAlertNear
		}
	}
	allow, _ := json.Marshal(g.Allow)
	g.UpdatedAt = now()
	if _, err := p.db.Exec1(`UPDATE fwd_grants SET network = ?, port_from = ?, port_to = ?, max_rules = ?, quota = ?, mbps = ?,
		expires_at = ?, reset_day = ?, enabled = ?, allow_targets = ?, note = ?, alerted = ?, updated_at = ? WHERE id = ?`,
		g.Network, g.PortFrom, g.PortTo, g.MaxRules, g.Quota, g.Mbps, g.ExpiresAt, g.ResetDay, g.Enabled, string(allow), g.Note,
		g.Alerted, g.UpdatedAt, g.ID); err != nil {
		return err
	}
	srv, _ := p.serverByID(ctx, g.ServerID)
	name := p.subName(ctx, g.SubID)
	if srv != nil {
		p.event(g.AccountID, "info", "fwd_grant_changed", srv.ID, g.SubID, a.ID, fmt.Sprintf("%s's port forwarding on %s changed", name, srv.Name), nil)
	}
	p.touchServers(g.ServerID)
	writeJSON(w, http.StatusOK, p.grantFull(ctx, g, false))
	return nil
}

// apiDeleteFwdGrant revokes an authorization: its rules are removed and their connections end.
func (p *Panel) apiDeleteFwdGrant(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	g, err := p.ownGrant(ctx, a, id)
	if err != nil {
		return err
	}
	n, err := p.revokeGrants(ctx, `id = ?`, g.ID)
	if err != nil {
		return err
	}
	srv, _ := p.serverByID(ctx, g.ServerID)
	if srv != nil {
		p.event(g.AccountID, "warn", "fwd_grant_revoked", srv.ID, g.SubID, a.ID,
			fmt.Sprintf("%s may no longer forward ports on %s (%d rules removed)", p.subName(ctx, g.SubID), srv.Name, n), nil)
	}
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

// revokeGrants removes authorizations and their rules, and recompiles their servers. It says how
// many rules went.
func (p *Panel) revokeGrants(ctx context.Context, where string, args ...any) (int, error) {
	grants, err := p.fwdGrantsWhere(ctx, where, args...)
	if err != nil || len(grants) == 0 {
		return 0, err
	}
	removed := 0
	var servers []int64
	err = p.db.Write(ctx, func(tx *sql.Tx) error {
		for _, g := range grants {
			rows, err := tx.Query(`SELECT `+forwardCols+` FROM forwards WHERE grant_id = ?`, g.ID)
			if err != nil {
				return err
			}
			var fwds []*Forward
			for rows.Next() {
				if f, err := scanForward(rows); err == nil {
					fwds = append(fwds, f)
				}
			}
			rows.Close()
			for _, f := range fwds {
				f.GrantID = 0 // the authorization goes too: nothing to count against
				if err := forgetForward(tx, f); err != nil {
					return err
				}
				removed++
			}
			if _, err := tx.Exec(`DELETE FROM fwd_gone WHERE grant_id = ?`, g.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM fwd_grants WHERE id = ?`, g.ID); err != nil {
				return err
			}
			servers = append(servers, g.ServerID)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	p.touchServers(servers...)
	return removed, nil
}

func (p *Panel) apiResetFwdGrant(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	g, err := p.ownGrant(ctx, a, id)
	if err != nil {
		return err
	}
	if _, err := p.db.Exec1(`UPDATE fwd_grants SET used = 0, cycle_start = ?, alerted = alerted & ?, updated_at = ? WHERE id = ?`,
		now(), fwdAlertExpired, now(), g.ID); err != nil {
		return err
	}
	if srv, _ := p.serverByID(ctx, g.ServerID); srv != nil {
		p.event(g.AccountID, "info", "fwd_usage_reset", srv.ID, g.SubID, a.ID,
			fmt.Sprintf("%s's port forwarding usage on %s was reset", p.subName(ctx, g.SubID), srv.Name), nil)
	}
	p.touchServers(g.ServerID)
	g, err = p.fwdGrantByID(ctx, g.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p.grantFull(ctx, g, false))
	return nil
}

// ---------------------------------------------------------------- the user's own page

// portalForwards is what the user's page shows: their authorizations with their rules.
type portalForwards struct {
	Grants []fwdGrantView `json:"grants" doc:"One per server the user may forward ports on"`
}

// fwdRuleInput is a rule the user adds or changes.
type fwdRuleInput struct {
	GrantID    *int64    `json:"grant_id" doc:"On create: the authorization (one per server)"`
	Name       *string   `json:"name" doc:"A label, up to 64 characters"`
	ListenPort *int      `json:"listen_port" doc:"The server's entry port; 0 or missing = pick a free one in the allowed range"`
	Network    *string   `json:"network" doc:"tcp, udp or tcp+udp (default: what the authorization allows)"`
	Target     *string   `json:"target" doc:"host:port to forward to (a public address or name)"`
	Sources    *[]string `json:"sources" doc:"Only these addresses or networks may connect; empty = everyone"`
	Enabled    *bool     `json:"enabled" doc:"Off stops the rule (and its open connections) until the user turns it on again"`
}

func (p *Panel) apiPortalForwards(w http.ResponseWriter, r *http.Request, s *Sub) error {
	ctx := r.Context()
	grants, err := p.fwdGrantsWhere(ctx, `sub_id = ?`, s.ID)
	if err != nil {
		return err
	}
	out := portalForwards{Grants: []fwdGrantView{}}
	for _, g := range grants {
		srv, err := p.serverByID(ctx, g.ServerID)
		if err != nil || srv.DeletedAt > 0 {
			continue
		}
		v := p.grantView(ctx, g, s, srv, true)
		v.Allow, v.Note = nil, "" // the supervisor's own
		out.Grants = append(out.Grants, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// userGrant loads one of the user's own authorizations, with its server.
func (p *Panel) userGrant(ctx context.Context, s *Sub, id int64) (*FwdGrant, *Server, error) {
	g, err := p.fwdGrantByID(ctx, id)
	if err != nil || g.SubID != s.ID {
		return nil, nil, errNotFound
	}
	srv, err := p.serverByID(ctx, g.ServerID)
	if err != nil || srv.DeletedAt > 0 {
		return nil, nil, errNotFound
	}
	return g, srv, nil
}

// userRule loads one of the user's own rules, with its authorization and server.
func (p *Panel) userRule(ctx context.Context, s *Sub, id int64) (*Forward, *FwdGrant, *Server, error) {
	f, err := p.forwardByID(ctx, id)
	if err != nil || f.GrantID == 0 {
		return nil, nil, nil, errNotFound
	}
	g, srv, err := p.userGrant(ctx, s, f.GrantID)
	if err != nil || f.ServerID != srv.ID {
		return nil, nil, nil, errNotFound
	}
	return f, g, srv, nil
}

// mayAdd says why the user may not add or turn on a rule under g now, or nil.
func mayAdd(g *FwdGrant, s *Sub, srv *Server) error {
	switch st := g.state(s, srv, now()); {
	case st == fwdActive, st == fwdOutOfData:
	default:
		return errStatus(http.StatusForbidden, stateMessage(st))
	}
	if !userForwardsOK(srv) && srv.FirstSeenAt > 0 {
		return errStatus(http.StatusForbidden, stateMessage(fwdNoAgent))
	}
	return nil
}

func (p *Panel) apiPortalCreateForward(w http.ResponseWriter, r *http.Request, s *Sub) error {
	ctx := r.Context()
	var in fwdRuleInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.GrantID == nil || in.Target == nil {
		return errStatus(http.StatusBadRequest, "choose a server and a destination")
	}
	g, srv, err := p.userGrant(ctx, s, *in.GrantID)
	if err != nil {
		return err
	}
	if err := mayAdd(g, s, srv); err != nil {
		return err
	}
	network := g.Network
	if in.Network != nil {
		network = *in.Network
	}
	if err := fwdNetworkOK(g, network); err != nil {
		return err
	}
	target, err := userTarget(*in.Target, srv, g.Allow)
	if err != nil {
		return err
	}
	sources := []string{}
	if in.Sources != nil {
		if sources, err = cleanSources(*in.Sources); err != nil {
			return err
		}
	}
	name := ""
	if in.Name != nil {
		name = cleanName(*in.Name, 64)
	}
	var id int64
	var have int
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM forwards WHERE grant_id = ?`, g.ID).Scan(&have); err != nil {
		return err
	}
	if have >= g.MaxRules {
		return errStatus(http.StatusForbidden, fmt.Sprintf("you have all %d rules you may have on this server - remove one first", g.MaxRules))
	}
	port, err := p.fwdPort(ctx, g, srv, deref(in.ListenPort, 0), network, 0, 0)
	if err != nil {
		return err
	}
	src, _ := json.Marshal(sources)
	err = p.db.Write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM forwards WHERE grant_id = ?`, g.ID).Scan(&n); err != nil {
			return err
		}
		if n >= g.MaxRules { // another request took the last one meanwhile
			return errStatus(http.StatusForbidden, fmt.Sprintf("you have all %d rules you may have on this server - remove one first", g.MaxRules))
		}
		var taken int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM forwards WHERE server_id = ? AND listen_port = ?`, srv.ID, port).Scan(&taken); err != nil {
			return err
		}
		if taken > 0 {
			return errStatus(http.StatusConflict, fmt.Sprintf("port %d was just taken - try again", port))
		}
		if id, err = nextForwardID(tx, srv.ID); err != nil {
			return err
		}
		t := now()
		_, err := tx.Exec(`INSERT INTO forwards (id, server_id, name, listen_port, network, target, engine, proxy_protocol, enabled,
			created_at, updated_at, grant_id, sources) VALUES (?, ?, ?, ?, ?, ?, 'nft', 0, 1, ?, ?, ?, ?)`,
			id, srv.ID, name, port, network, target, t, t, g.ID, string(src))
		return err
	})
	if err != nil {
		return err
	}
	p.event(g.AccountID, "info", "fwd_rule_added", srv.ID, s.ID, 0, fmt.Sprintf("%s added a forward :%d → %s on %s", s.Name, port, target, srv.Name), nil)
	p.touchServers(srv.ID)
	return p.writeRule(w, r, s, id, http.StatusCreated)
}

func fwdNetworkOK(g *FwdGrant, network string) error {
	if !slices.Contains(fwdNetworks, network) {
		return errStatus(http.StatusBadRequest, "network must be tcp, udp or tcp+udp")
	}
	t, u := fwdNets(network)
	gt, gu := fwdNets(g.Network)
	if (t && !gt) || (u && !gu) {
		return errStatus(http.StatusBadRequest, "you may forward "+strings.ToUpper(strings.ReplaceAll(g.Network, "+", " and "))+" only on this server")
	}
	return nil
}

// writeRule answers with one of the user's rules as their page shows it.
func (p *Panel) writeRule(w http.ResponseWriter, r *http.Request, s *Sub, id int64, status int) error {
	ctx := r.Context()
	f, g, srv, err := p.userRule(ctx, s, id)
	if err != nil {
		return err
	}
	v := p.grantView(ctx, g, s, srv, false)
	for _, rv := range v.Rules {
		if rv.ID == f.ID {
			writeJSON(w, status, rv)
			return nil
		}
	}
	return errNotFound
}

func (p *Panel) apiPortalUpdateForward(w http.ResponseWriter, r *http.Request, s *Sub) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	f, g, srv, err := p.userRule(ctx, s, id)
	if err != nil {
		return err
	}
	var in fwdRuleInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.GrantID != nil && *in.GrantID != g.ID {
		return errStatus(http.StatusBadRequest, "a rule can't move to another server - add a new one there")
	}
	if in.Name != nil {
		f.Name = cleanName(*in.Name, 64)
	}
	if in.Target != nil {
		if f.Target, err = userTarget(*in.Target, srv, g.Allow); err != nil {
			return err
		}
	}
	oldPort, oldNet := f.ListenPort, f.Network
	if in.Network != nil {
		if err := fwdNetworkOK(g, *in.Network); err != nil {
			return err
		}
		f.Network = *in.Network
	}
	if in.ListenPort != nil && *in.ListenPort != f.ListenPort || f.Network != oldNet {
		want := f.ListenPort
		if in.ListenPort != nil {
			want = *in.ListenPort
		}
		own := 0
		if want == oldPort && f.Enabled {
			own = oldPort // it listens there itself
		}
		if f.ListenPort, err = p.fwdPort(ctx, g, srv, want, f.Network, f.ID, own); err != nil {
			return err
		}
	}
	if in.Sources != nil {
		if f.Sources, err = cleanSources(*in.Sources); err != nil {
			return err
		}
	}
	if in.Enabled != nil {
		if *in.Enabled && f.Locked {
			return errStatus(http.StatusForbidden, "your administrator turned this rule off - ask them to turn it on")
		}
		if *in.Enabled && !f.Enabled {
			if err := mayAdd(g, s, srv); err != nil {
				return err
			}
		}
		f.Enabled = *in.Enabled
	}
	src, _ := json.Marshal(f.Sources)
	if _, err := p.db.Exec1(`UPDATE forwards SET name = ?, listen_port = ?, network = ?, target = ?, sources = ?, enabled = ?,
		updated_at = ? WHERE id = ? AND grant_id = ?`, f.Name, f.ListenPort, f.Network, f.Target, string(src), f.Enabled, now(), f.ID, g.ID); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return errStatus(http.StatusConflict, "that port was just taken - try another")
		}
		return err
	}
	p.touchServers(srv.ID)
	return p.writeRule(w, r, s, f.ID, http.StatusOK)
}

func (p *Panel) apiPortalDeleteForward(w http.ResponseWriter, r *http.Request, s *Sub) error {
	ctx := r.Context()
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	f, g, srv, err := p.userRule(ctx, s, id)
	if err != nil {
		return err
	}
	if err := p.db.Write(ctx, func(tx *sql.Tx) error { return forgetForward(tx, f) }); err != nil {
		return err
	}
	p.event(g.AccountID, "info", "fwd_rule_removed", srv.ID, s.ID, 0, fmt.Sprintf("%s removed the forward :%d on %s", s.Name, f.ListenPort, srv.Name), nil)
	p.touchServers(srv.ID)
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}
