package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"meridian/internal/proto"
)

// Users' port forwarding. The supervisor gives a user an authorization on a server (fwd_grants): the
// networks (TCP, UDP) and entry ports they may use, how many rules, a data allowance (upload plus
// download, shared by all the rules and counted on the authorization, so removing a rule or
// restarting anything never gives it back), a shared speed limit, an end date, and - only when the
// supervisor wants it - networks the rules may lead to that are refused otherwise. On their own page
// the user makes rules from one of the server's ports to a host and port of their choosing.
//
// It stands apart from the user's proxy access (their scope) and their plan's data: a user can have
// either, both or neither. A rule runs only while its authorization is on, not ended, has data left,
// the user is not paused, the rule is within the authorization's networks and ports, and the user
// (or the supervisor) has not turned it off. Each of those that stops is applied live: the server's
// rules go, and the connections still open through them with them (agent/nft/userfwd.go). By the
// owner's decision an authorization's end date and data stop its rules by themselves - as a user's
// own data does (outofdata.go) - and they run again by themselves once there is data again (next
// reset, a higher allowance, usage reset) or a later end date. A rule a person turned off stays off.
//
// Where a rule may lead is checked here (the address, or the name) and again on the server, on the
// addresses a name resolves to now: never the server itself, loopback, private, carrier-grade NAT,
// link-local (cloud metadata), reserved or multicast networks, except those in the authorization's
// allow list. Users reach only /api/portal/forwards*, and only their own authorizations and rules.

// FwdGrant is one user's authorization to forward ports on one server.
type FwdGrant struct {
	ID         int64    `json:"id"`
	AccountID  int64    `json:"-"`
	SubID      int64    `json:"user_id"`
	ServerID   int64    `json:"server_id"`
	Network    string   `json:"network" doc:"What the user's rules may forward: tcp, udp or tcp+udp"`
	PortFrom   int      `json:"port_from" doc:"First entry port the user may use; 0 with port_to 0 = any free port from 1024 up"`
	PortTo     int      `json:"port_to" doc:"Last entry port the user may use"`
	MaxRules   int      `json:"max_rules" doc:"The most rules the user may have on this server"`
	Quota      int64    `json:"quota" doc:"Bytes (upload plus download) all the rules may use per cycle; 0 = unlimited"`
	Used       int64    `json:"used" doc:"Bytes used this cycle"`
	UsedTotal  int64    `json:"used_total" doc:"Bytes used since the authorization was given"`
	ResetDay   int      `json:"reset_day" doc:"Day of the month the usage starts over (1-31); 0 = never"`
	CycleStart int64    `json:"cycle_start" doc:"When this cycle began (Unix seconds)"`
	Mbps       int      `json:"mbps" doc:"Speed all the rules share, each way, in Mbit/s; 0 = unlimited"`
	ExpiresAt  int64    `json:"expires_at" doc:"When the rules stop (Unix seconds); 0 = never"`
	Enabled    bool     `json:"enabled" doc:"Off: every rule stops, and the open connections through them end"`
	Allow      []string `json:"allow_targets" doc:"Networks the rules may lead to that are refused otherwise (private networks, link-local): addresses or CIDRs, and 'self' for the server itself"`
	Note       string   `json:"note"`
	Alerted    int      `json:"-"`
	CreatedAt  int64    `json:"created_at"`
	UpdatedAt  int64    `json:"updated_at"`
}

const fwdGrantCols = `id, account_id, sub_id, server_id, network, port_from, port_to, max_rules, quota, used, used_total,
reset_day, cycle_start, mbps, expires_at, enabled, allow_targets, note, alerted, created_at, updated_at`

func scanFwdGrant(r interface{ Scan(...any) error }) (*FwdGrant, error) {
	g := &FwdGrant{}
	var allow string
	err := r.Scan(&g.ID, &g.AccountID, &g.SubID, &g.ServerID, &g.Network, &g.PortFrom, &g.PortTo, &g.MaxRules, &g.Quota,
		&g.Used, &g.UsedTotal, &g.ResetDay, &g.CycleStart, &g.Mbps, &g.ExpiresAt, &g.Enabled, &allow, &g.Note, &g.Alerted,
		&g.CreatedAt, &g.UpdatedAt)
	g.Allow = []string{}
	_ = json.Unmarshal([]byte(allow), &g.Allow)
	return g, err
}

// alerted bits: what the timeline was told this cycle
const (
	fwdAlertNear    = 1 // 80% of the data used
	fwdAlertUsed    = 2 // all of it
	fwdAlertExpired = 4 // the end date passed
)

func (p *Panel) fwdGrantsWhere(ctx context.Context, where string, args ...any) ([]*FwdGrant, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+fwdGrantCols+` FROM fwd_grants WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FwdGrant
	for rows.Next() {
		g, err := scanFwdGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (p *Panel) fwdGrantByID(ctx context.Context, id int64) (*FwdGrant, error) {
	return scanFwdGrant(p.db.QueryRowContext(ctx, `SELECT `+fwdGrantCols+` FROM fwd_grants WHERE id = ?`, id))
}

// Authorization states, as the API names them.
const (
	fwdActive    = "active"
	fwdOff       = "disabled"    // the supervisor turned the authorization off
	fwdExpired   = "expired"     // its end date passed
	fwdOutOfData = "out_of_data" // its data is used up this cycle
	fwdPaused    = "user_paused" // the user is paused
	fwdGone      = "server_gone" // the server was removed
	fwdNoAgent   = "unsupported" // the server cannot run users' rules (agent too old, or no nftables)
)

func (g *FwdGrant) outOfData() bool { return g.Quota > 0 && g.Used >= g.Quota }

// state says whether the authorization's rules may run, and if not, why.
func (g *FwdGrant) state(s *Sub, srv *Server, t int64) string {
	switch {
	case srv == nil || srv.DeletedAt > 0:
		return fwdGone
	case !g.Enabled:
		return fwdOff
	case g.ExpiresAt > 0 && t >= g.ExpiresAt:
		return fwdExpired
	case g.outOfData():
		return fwdOutOfData
	case s == nil || s.Paused:
		return fwdPaused
	}
	return fwdActive
}

// stateMessage says in plain words what a state means for the user.
func stateMessage(state string) string {
	switch state {
	case fwdOff:
		return "Port forwarding on this server is turned off for you. Ask your administrator."
	case fwdExpired:
		return "Your port forwarding on this server has ended. Ask your administrator to extend it."
	case fwdOutOfData:
		return "All of this cycle's forwarding data is used. Your rules run again when it starts over or the allowance is raised."
	case fwdPaused:
		return "Your account is paused, so your rules don't run."
	case fwdGone:
		return "This server was removed."
	case fwdNoAgent:
		return "This server can't run forwarding rules yet. Your administrator needs to upgrade it."
	}
	return ""
}

// userForwardsOK says whether a server can run users' rules: an agent new enough, with nftables.
func userForwardsOK(srv *Server) bool {
	c := srv.caps()
	return c.UserForwards && c.Nftables && !srv.Guest
}

// within says whether a rule fits its authorization: its networks and its entry port.
func (g *FwdGrant) within(f *Forward) bool {
	t, u := fwdNets(f.Network)
	gt, gu := fwdNets(g.Network)
	if (t && !gt) || (u && !gu) {
		return false
	}
	return g.portOK(f.ListenPort)
}

func (g *FwdGrant) portOK(port int) bool {
	if g.PortFrom == 0 && g.PortTo == 0 {
		return port >= 1024 && port <= 65535
	}
	return port >= g.PortFrom && port <= g.PortTo
}

func (g *FwdGrant) rangeText() string {
	if g.PortFrom == 0 && g.PortTo == 0 {
		return "1024-65535"
	}
	if g.PortFrom == g.PortTo {
		return strconv.Itoa(g.PortFrom)
	}
	return fmt.Sprintf("%d-%d", g.PortFrom, g.PortTo)
}

// ---------------------------------------------------------------- the server's state (compile.go)

// userForwardsFor decides which of a server's users' rules run, and the speed limits they share.
func (p *Panel) userForwardsFor(ctx context.Context, srv *Server, enabled bool) (run func(*Forward) (*FwdGrant, bool), groups []proto.FwdGroup) {
	byID := map[int64]*FwdGrant{}
	run = func(f *Forward) (*FwdGrant, bool) {
		g := byID[f.GrantID]
		return g, g != nil && f.Enabled && !f.Locked && g.within(f)
	}
	grants, _ := p.fwdGrantsWhere(ctx, `server_id = ?`, srv.ID)
	if !enabled || len(grants) == 0 { // a disabled account's users are served nowhere
		return run, nil
	}
	subOf := map[int64]*Sub{}
	if subs, err := p.subsOf(ctx, srv.AccountID); err == nil {
		for _, s := range subs {
			subOf[s.ID] = s
		}
	}
	t := now()
	ok := userForwardsOK(srv)
	for _, g := range grants {
		if ok && g.state(subOf[g.SubID], srv, t) == fwdActive {
			byID[g.ID] = g
			if g.Mbps > 0 {
				groups = append(groups, proto.FwdGroup{ID: g.ID, Mbps: g.Mbps})
			}
		}
	}
	return run, groups
}

// policyUserForwards approves the ports of the users' rules that run in a server's port policy: an
// authorization is the supervisor's approval of those ports (who may connect is the rule's sources).
// They are kernel forwards, as the agent reports them (program "kernel", no unit, uid -1).
func policyUserForwards(st *proto.State) {
	if st.Policy == nil {
		return
	}
	have := map[string]bool{}
	for _, pp := range st.Policy.Ports {
		have[proto.PortKey(pp.Proto, pp.Port)] = true
	}
	added := false
	for _, f := range st.Forwards {
		if f.Group <= 0 {
			continue
		}
		for _, n := range []string{"tcp", "udp"} {
			if !strings.Contains(f.Network, n) || have[proto.PortKey(n, f.ListenPort)] || len(st.Policy.Ports) >= proto.PolicyMaxPorts {
				continue
			}
			have[proto.PortKey(n, f.ListenPort)] = true
			st.Policy.Ports = append(st.Policy.Ports, proto.PolicyPort{Proto: n, Port: f.ListenPort, Service: "forward", Program: "kernel",
				UID: -1, Access: proto.PolicyOpen})
			added = true
		}
	}
	if added {
		slices.SortFunc(st.Policy.Ports, func(a, b proto.PolicyPort) int {
			if a.Port != b.Port {
				return a.Port - b.Port
			}
			return strings.Compare(a.Proto, b.Proto)
		})
		st.Policy.Rev = policyRev(st.Policy)
	}
}

// ---------------------------------------------------------------- where rules may lead

// fwdNoReach are the networks users' rules never lead to unless the supervisor allowed them (the
// agent holds the same list, agent/nft/userfwd.go).
var fwdNoReach = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3", "::/127", "::1/128", "::ffff:0:0/96",
		"64:ff9b:1::/48", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// cleanAllow checks the supervisor's allow list: addresses, CIDRs and "self".
func cleanAllow(list []string) ([]string, error) {
	out := []string{}
	for _, s := range list {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if s == proto.AllowSelf {
			out = append(out, s)
			continue
		}
		n, err := cleanNet(s)
		if err != nil {
			return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("allowed target %q is not an address or a network such as 10.0.0.0/8 (or 'self' for the server itself)", s))
		}
		if n.Bits() == 0 {
			return nil, errStatus(http.StatusBadRequest, "an allowed target can't be every address - list the networks the user needs")
		}
		out = append(out, n.String())
	}
	if len(out) > 32 {
		return nil, errStatus(http.StatusBadRequest, "allow at most 32 targets")
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// cleanSources checks the addresses a user lets connect to a rule.
func cleanSources(list []string) ([]string, error) {
	out := []string{}
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		n, err := cleanNet(s)
		if err != nil {
			return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("%q is not an address or a network such as 203.0.113.0/24", s))
		}
		out = append(out, n.String())
	}
	if len(out) > 64 {
		return nil, errStatus(http.StatusBadRequest, "list at most 64 addresses or networks")
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func cleanNet(s string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		if p.Addr().Is4In6() {
			return netip.Prefix{}, errors.New("mapped")
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return netip.Prefix{}, errors.New("bad")
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// userTargetWhy says why a user's rule may not lead to addr, or "".
func userTargetWhy(addr netip.Addr, srv *Server, allow []string) string {
	addr = addr.Unmap()
	self := slices.Contains(allow, proto.AllowSelf)
	allowed := func() bool {
		for _, s := range allow {
			if p, err := netip.ParsePrefix(s); err == nil && p.Contains(addr) {
				return true
			}
		}
		return false
	}
	own := addr.IsLoopback() || addr.IsUnspecified()
	for _, raw := range append([]string{srv.IPv4, srv.IPv6, srv.Address}, srv.Addrs...) {
		if a, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil && a.Unmap() == addr {
			own = true
		}
	}
	if own {
		if self && !addr.IsUnspecified() {
			return ""
		}
		return "forwarding to the server itself is not allowed"
	}
	if addr.IsMulticast() {
		return "forwarding to a multicast address is not possible"
	}
	if addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		if allowed() {
			return ""
		}
		return "forwarding to link-local addresses (where the cloud's metadata service lives) is not allowed"
	}
	for _, p := range fwdNoReach {
		if p.Contains(addr) {
			if allowed() {
				return ""
			}
			return "forwarding to private or reserved networks is not allowed - ask your administrator if you need " + addr.String()
		}
	}
	return ""
}

// userTarget checks where a user's rule leads: host:port, a public address or a public name.
func userTarget(raw string, srv *Server, allow []string) (string, error) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(raw))
	if err != nil || host == "" {
		return "", errStatus(http.StatusBadRequest, "the destination must be host:port, e.g. 203.0.113.7:443, example.com:443 or [2001:db8::1]:443")
	}
	pn, err := strconv.Atoi(port)
	if err != nil || pn < 1 || pn > 65535 {
		return "", errStatus(http.StatusBadRequest, "the destination port must be between 1 and 65535")
	}
	h, err := normHost(host)
	if err != nil || h == "" {
		return "", errStatus(http.StatusBadRequest, "the destination must be host:port, e.g. 203.0.113.7:443")
	}
	if a, err := netip.ParseAddr(h); err == nil {
		if why := userTargetWhy(a, srv, allow); why != "" {
			return "", errStatus(http.StatusBadRequest, why)
		}
	} else if !publicName(h) || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".arpa") {
		return "", errStatus(http.StatusBadRequest, "the destination must be a public name such as example.com, or an IP address")
	} else {
		for _, suffix := range []string{".internal", ".local", ".localdomain", ".lan", ".intranet", ".home", ".corp"} {
			if strings.HasSuffix(h, suffix) {
				return "", errStatus(http.StatusBadRequest, h+" is a name inside a local or the provider's network - use a public name or address")
			}
		}
	}
	return net.JoinHostPort(h, strconv.Itoa(pn)), nil
}

// ---------------------------------------------------------------- ids

// nextForwardID gives a new forward an id above every one any forward ever had (a server's report
// of a removed one must never count for a new one), whose low 16 bits - the kernel's connection
// mark - no other forward on the server has.
func nextForwardID(tx *sql.Tx, serverID int64) (int64, error) {
	var id int64
	if err := tx.QueryRow(`SELECT MAX(v) + 1 FROM (SELECT COALESCE(MAX(id), 0) AS v FROM forwards UNION ALL
		SELECT COALESCE(MAX(last), 0) FROM id_floor WHERE name = 'forwards' UNION ALL
		SELECT COALESCE(MAX(forward_id), 0) FROM fwd_gone) floor_ids`).Scan(&id); err != nil {
		return 0, err
	}
	taken := map[int64]bool{}
	rows, err := tx.Query(`SELECT id FROM forwards WHERE server_id = ?`, serverID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var x int64
		if rows.Scan(&x) == nil {
			taken[x&0xffff] = true
		}
	}
	rows.Close()
	for taken[id&0xffff] || id&0xffff == 0 {
		id++
	}
	return id, nil
}

// forgetForward removes a forward, keeping its id from being handed out again and - for a user's
// rule - what the server still reports for it counting against its authorization.
func forgetForward(tx *sql.Tx, f *Forward) error {
	if _, err := tx.Exec(`DELETE FROM forwards WHERE id = ?`, f.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO id_floor (name, last) VALUES ('forwards', ?)
		ON CONFLICT(name) DO UPDATE SET last = MAX(last, excluded.last)`, f.ID); err != nil {
		return err
	}
	if f.GrantID > 0 {
		// what the rule was stays with its id: its traffic history keeps its owner and target (audit)
		if _, err := tx.Exec(`INSERT INTO fwd_gone (forward_id, grant_id, server_id, at, sub_id, name, listen_port, target)
			VALUES (?, ?, ?, ?, (SELECT sub_id FROM fwd_grants WHERE id = ?), ?, ?, ?)
			ON CONFLICT(forward_id) DO NOTHING`, f.ID, f.GrantID, f.ServerID, now(), f.GrantID, f.Name, f.ListenPort, f.Target); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- usage (ingest.go)

// fwdNotice is an authorization a report took past 80% or all of its data.
type fwdNotice struct {
	grant int64
	used  bool // all of it: the server's rules must stop
}

// countFwdUsage adds a batch's forward traffic to the users' authorizations, inside the batch's
// transaction. Traffic from before an authorization's cycle began counts all time only.
func countFwdUsage(tx *sql.Tx, srv *Server, fwds []proto.FwdTraffic, ts int64) ([]fwdNotice, error) {
	grantOf := map[int64]int64{}
	rows, err := tx.Query(`SELECT id, grant_id FROM forwards WHERE server_id = ? AND grant_id > 0
		UNION ALL SELECT forward_id, grant_id FROM fwd_gone WHERE server_id = ?`, srv.ID, srv.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, g int64
		if rows.Scan(&id, &g) == nil {
			grantOf[id] = g
		}
	}
	rows.Close()
	if len(grantOf) == 0 {
		return nil, nil
	}
	added := map[int64]int64{}
	for _, f := range fwds {
		if g := grantOf[f.ID]; g > 0 && f.Up >= 0 && f.Down >= 0 {
			added[g] += f.Up + f.Down
		}
	}
	var out []fwdNotice
	for g, n := range added {
		if n == 0 {
			continue
		}
		var quota, used, start int64
		var alerted int
		err := tx.QueryRow(`SELECT quota, used, cycle_start, alerted FROM fwd_grants WHERE id = ? AND server_id = ?`, g, srv.ID).
			Scan(&quota, &used, &start, &alerted)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, err
		}
		cycle := n
		if ts < start {
			cycle = 0
		}
		if _, err := tx.Exec(`UPDATE fwd_grants SET used = used + ?, used_total = used_total + ? WHERE id = ?`, cycle, n, g); err != nil {
			return nil, err
		}
		after := used + cycle
		switch {
		case quota > 0 && after >= quota && alerted&fwdAlertUsed == 0:
			out = append(out, fwdNotice{grant: g, used: true})
		case quota > 0 && after*5 >= quota*4 && alerted&fwdAlertNear == 0:
			out = append(out, fwdNotice{grant: g})
		}
	}
	return out, nil
}

// fwdNotices tells the timeline about authorizations a report took past 80% or all of their data;
// the latter stop their rules (the server is recompiled).
func (p *Panel) fwdNotices(ctx context.Context, srv *Server, list []fwdNotice) {
	for _, n := range list {
		g, err := p.fwdGrantByID(ctx, n.grant)
		if err != nil {
			continue
		}
		name := p.subName(ctx, g.SubID)
		bit, cond, level, kind, msg := fwdAlertNear, fwdAlertNear, "info", "fwd_quota_near",
			fmt.Sprintf("%s used 80%% of their port forwarding data on %s (%s of %s)", name, srv.Name, fmtBytes(g.Used), fmtBytes(g.Quota))
		if n.used {
			bit, cond, level, kind = fwdAlertUsed|fwdAlertNear, fwdAlertUsed, "warn", "fwd_quota_reached"
			msg = fmt.Sprintf("%s used all of their port forwarding data on %s (%s): their rules stopped until it starts over or you raise it",
				name, srv.Name, fmtBytes(g.Quota))
		}
		res, err := p.db.ExecContext(ctx, `UPDATE fwd_grants SET alerted = alerted | ? WHERE id = ? AND alerted & ? = 0`, bit, g.ID, cond)
		if err != nil {
			continue
		}
		if k, _ := res.RowsAffected(); k > 0 {
			p.event(g.AccountID, level, kind, srv.ID, g.SubID, 0, msg, nil)
		}
		if n.used {
			p.touchServers(srv.ID)
		}
	}
}

func (p *Panel) subName(ctx context.Context, id int64) string {
	var name string
	if p.db.QueryRowContext(ctx, `SELECT name FROM subs WHERE id = ?`, id).Scan(&name) != nil {
		return "A removed user"
	}
	return name
}

// ---------------------------------------------------------------- the minute job (jobs.go)

// fwdGrantJob starts authorizations' new cycles (their rules run again by themselves when the data
// had run out) and stops the rules of those whose end date passed - each live, with an event.
func (p *Panel) fwdGrantJob(ctx context.Context) {
	grants, err := p.fwdGrantsWhere(ctx, `reset_day > 0 OR (expires_at > 0 AND alerted & ? = 0) OR (expires_at > ? AND alerted & ? != 0)`,
		fwdAlertExpired, now(), fwdAlertExpired)
	if err != nil {
		return
	}
	t := p.localNow()
	for _, g := range grants {
		srv, err := p.serverByID(ctx, g.ServerID)
		if err != nil {
			continue
		}
		name := p.subName(ctx, g.SubID)
		if g.ResetDay > 0 {
			if cs := cycleStart(g.ResetDay, t).Unix(); g.CycleStart < cs && !shifted(g.CycleStart, cs) {
				res, err := p.db.ExecContext(ctx, `UPDATE fwd_grants SET used = 0, cycle_start = ?, alerted = alerted & ? WHERE id = ? AND cycle_start = ?`,
					cs, fwdAlertExpired, g.ID, g.CycleStart)
				if k, _ := res.RowsAffected(); err == nil && k > 0 {
					if g.outOfData() {
						p.event(g.AccountID, "info", "fwd_cycle", srv.ID, g.SubID, 0,
							fmt.Sprintf("%s's port forwarding data on %s started over: their rules run again", name, srv.Name), nil)
						p.touchServers(srv.ID)
					}
				}
			} else if g.CycleStart < cs { // the boundary only moved with the time zone
				_, _ = p.db.ExecContext(ctx, `UPDATE fwd_grants SET cycle_start = ? WHERE id = ?`, cs, g.ID)
			}
		}
		switch {
		case g.ExpiresAt > 0 && now() >= g.ExpiresAt && g.Alerted&fwdAlertExpired == 0:
			res, err := p.db.ExecContext(ctx, `UPDATE fwd_grants SET alerted = alerted | ? WHERE id = ?`, fwdAlertExpired, g.ID)
			if k, _ := res.RowsAffected(); err == nil && k > 0 {
				p.event(g.AccountID, "warn", "fwd_expired", srv.ID, g.SubID, 0,
					fmt.Sprintf("%s's port forwarding on %s ended: their rules stopped", name, srv.Name), nil)
				p.touchServers(srv.ID)
			}
		case g.Alerted&fwdAlertExpired != 0 && (g.ExpiresAt == 0 || now() < g.ExpiresAt):
			_, _ = p.db.ExecContext(ctx, `UPDATE fwd_grants SET alerted = alerted & ? WHERE id = ?`, ^fwdAlertExpired, g.ID)
		}
	}
}

// ---------------------------------------------------------------- views

// fwdRuleView is one rule with how it runs, for the supervisor and the user.
type fwdRuleView struct {
	ID         int64    `json:"id"`
	GrantID    int64    `json:"grant_id"`
	ServerID   int64    `json:"server_id"`
	Name       string   `json:"name"`
	ListenPort int      `json:"listen_port" doc:"The server's port the rule takes connections on"`
	PublicPort int      `json:"public_port,omitempty" doc:"The port devices connect to, when the server's provider forwards the listen port under another number"`
	Address    string   `json:"address" doc:"Where devices connect: the server's address and port"`
	Network    string   `json:"network" doc:"tcp, udp or tcp+udp"`
	Target     string   `json:"target" doc:"Where connections are forwarded: host:port"`
	Sources    []string `json:"sources" doc:"Addresses and networks that may connect ([] = everyone)"`
	Enabled    bool     `json:"enabled"`
	Locked     bool     `json:"locked" doc:"Turned off by the administrator: only they can turn it on again"`
	Status     string   `json:"status" doc:"running | starting | error | offline | off | stopped"`
	Message    string   `json:"message" doc:"What the status means and what to do"`
	Resolved   []string `json:"resolved" doc:"The addresses the destination leads to now, as the server found them"`
	Up         int64    `json:"up" doc:"Bytes sent to the destination, all time"`
	Down       int64    `json:"down" doc:"Bytes received from the destination, all time"`
	Today      int64    `json:"today" doc:"Bytes today (up plus down)"`
	ConnsToday int64    `json:"conns_today" doc:"Connections opened today"`
	CreatedAt  int64    `json:"created_at"`
}

// fwdGrantView is an authorization with its usage and rules.
type fwdGrantView struct {
	*FwdGrant
	User      string        `json:"user"`
	Server    string        `json:"server"`
	Country   string        `json:"country"`
	City      string        `json:"city"`
	Online    bool          `json:"online" doc:"The server is up"`
	Host      string        `json:"host" doc:"The server's address devices connect to"`
	State     string        `json:"state" doc:"active | disabled | expired | out_of_data | user_paused | server_gone | unsupported"`
	Message   string        `json:"message" doc:"What the state means, in plain words"`
	Left      int64         `json:"left" doc:"Bytes left this cycle; -1 = unlimited"`
	NextReset int64         `json:"next_reset" doc:"When the usage starts over (Unix seconds); 0 = never"`
	Rules     []fwdRuleView `json:"rules"`
	RulesLeft int           `json:"rules_left" doc:"How many more rules may be added"`
	Ports     string        `json:"ports" doc:"The entry ports rules may use, e.g. 20000-20099"`
	Days      []fwdDay      `json:"days" doc:"The last 30 days' traffic of all the rules, removed ones included"`
	CanAdd    bool          `json:"can_add" doc:"A new rule may be added now"`
}

type fwdDay struct {
	Day   string `json:"day"`
	Bytes int64  `json:"bytes"`
	Conns int64  `json:"conns"`
}

// grantView builds what an authorization looks like now. withDays adds its 30 days of traffic.
func (p *Panel) grantView(ctx context.Context, g *FwdGrant, s *Sub, srv *Server, withDays bool) fwdGrantView {
	v := fwdGrantView{FwdGrant: g, Rules: []fwdRuleView{}, Days: []fwdDay{}, Ports: g.rangeText(), Left: -1}
	if s != nil {
		v.User = s.Name
	}
	t := now()
	v.State = g.state(s, srv, t)
	if srv != nil {
		v.Server, v.Country, v.City, v.Online, v.Host = srv.ShownName(), srv.Country, srv.City, srv.Online, srv.Host()
		if v.State == fwdActive && !userForwardsOK(srv) {
			v.State = fwdNoAgent
		}
	}
	v.Message = stateMessage(v.State)
	if g.Quota > 0 {
		v.Left = max(g.Quota-g.Used, 0)
	}
	if g.ResetDay > 0 {
		v.NextReset = nextReset(g.ResetDay, p.localNow()).Unix()
	}
	today := p.dayKey(time.Now())
	if srv != nil && srv.DeletedAt == 0 {
		fwds, _ := p.forwardsOf(ctx, srv.ID)
		var lv *proto.Live
		if ls := p.live.get(srv.ID); ls != nil {
			lv = &ls.Live
		}
		applied := false
		if c := p.hub.get(srv.ID); c != nil {
			applied = srv.AppliedRev == c.state.Rev
		}
		for _, f := range fwds {
			if f.GrantID != g.ID {
				continue
			}
			v.Rules = append(v.Rules, p.ruleView(ctx, g, v.State, srv, f, lv, applied, today))
		}
	}
	v.RulesLeft = max(g.MaxRules-len(v.Rules), 0)
	v.CanAdd = v.RulesLeft > 0 && (v.State == fwdActive || v.State == fwdOutOfData)
	if withDays {
		v.Days = p.fwdDays(ctx, g.ID)
	}
	return v
}

func (p *Panel) ruleView(ctx context.Context, g *FwdGrant, state string, srv *Server, f *Forward, lv *proto.Live, applied bool, today string) fwdRuleView {
	rv := fwdRuleView{ID: f.ID, GrantID: g.ID, ServerID: srv.ID, Name: f.Name, ListenPort: f.ListenPort, PublicPort: publicPortOf(srv, f),
		Network: f.Network, Target: f.Target, Sources: f.Sources, Enabled: f.Enabled && !f.Locked, Locked: f.Locked,
		Up: f.UpTotal, Down: f.DownTotal, CreatedAt: f.CreatedAt, Resolved: []string{}}
	port := f.ListenPort
	if rv.PublicPort > 0 {
		port = rv.PublicPort
	}
	if h := srv.Host(); h != "" {
		rv.Address = net.JoinHostPort(h, strconv.Itoa(port))
	}
	var up, down int64
	_ = p.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(up), 0), COALESCE(SUM(down), 0), COALESCE(SUM(conns), 0) FROM forward_daily
		WHERE forward_id = ? AND day = ?`, f.ID, today).Scan(&up, &down, &rv.ConnsToday)
	rv.Today = up + down
	switch {
	case f.Locked:
		rv.Status, rv.Message = "off", "Turned off by your administrator."
	case !f.Enabled:
		rv.Status, rv.Message = "off", "Turned off. Turn it on to use it again."
	case state != fwdActive:
		rv.Status, rv.Message = "stopped", stateMessage(state)
	case !g.within(f):
		rv.Status = "stopped"
		rv.Message = fmt.Sprintf("Outside what you may use now (%s, ports %s): change its port or network.", strings.ToUpper(g.Network), g.rangeText())
	case !srv.Online:
		rv.Status, rv.Message = "offline", "The server is not reachable right now. The rule runs again when it is back."
	default:
		rv.Status, rv.Message = "starting", "The server is applying the rule."
		if lv != nil && applied {
			for _, st := range lv.Fwds {
				if st.ID != f.ID {
					continue
				}
				if st.Error != "" {
					rv.Status, rv.Message = "error", "The rule can't run: "+st.Error+". Change its destination."
				} else {
					rv.Status, rv.Message, rv.Resolved = "running", "Running.", st.Addrs
				}
			}
		}
	}
	if rv.Sources == nil {
		rv.Sources = []string{}
	}
	return rv
}

// fwdDays are an authorization's last 30 days, its removed rules included.
func (p *Panel) fwdDays(ctx context.Context, grant int64) []fwdDay {
	since := p.dayKey(time.Now().AddDate(0, 0, -29))
	got := map[string]fwdDay{}
	rows, err := p.db.QueryContext(ctx, `SELECT day, SUM(up + down), SUM(conns) FROM forward_daily WHERE day >= ? AND forward_id IN
		(SELECT id FROM forwards WHERE grant_id = ? UNION SELECT forward_id FROM fwd_gone WHERE grant_id = ?) GROUP BY day`, since, grant, grant)
	if err == nil {
		for rows.Next() {
			var d fwdDay
			if rows.Scan(&d.Day, &d.Bytes, &d.Conns) == nil {
				got[d.Day] = d
			}
		}
		rows.Close()
	}
	out := make([]fwdDay, 0, 30)
	for i := 29; i >= 0; i-- {
		k := p.dayKey(time.Now().AddDate(0, 0, -i))
		d := got[k]
		d.Day = k
		out = append(out, d)
	}
	return out
}

// ---------------------------------------------------------------- picking ports

// fwdPort checks or picks an entry port for a user's rule: within the authorization's range, free on
// the server, and reachable through the provider's port mapping.
func (p *Panel) fwdPort(ctx context.Context, g *FwdGrant, srv *Server, want int, network string, skip int64, ownPort int) (int, error) {
	nodes, _ := p.nodesOf(ctx, srv.ID)
	fwds, _ := p.forwardsOf(ctx, srv.ID)
	tcp, udp := fwdNets(network)
	hp := p.hostPorts(srv.ID)
	if ownPort > 0 {
		hp = p.hostPortsBut(srv.ID, ownPort)
	}
	if want > 0 {
		if !g.portOK(want) {
			return 0, errStatus(http.StatusBadRequest, fmt.Sprintf("choose a port in %s", g.rangeText()))
		}
		if msg := portConflict(want, tcp, udp, nodes, fwds, 0, skip, hp); msg != "" {
			return 0, errStatus(http.StatusConflict, fmt.Sprintf("port %d is taken - choose another, or leave it empty to get a free one", want))
		}
		if msg := srv.ports.unreachable(want, tcp, udp); msg != "" {
			return 0, errStatus(http.StatusBadRequest, fmt.Sprintf("port %d can't be reached on this server - choose another, or leave it empty", want))
		}
		return want, nil
	}
	from, to := g.PortFrom, g.PortTo
	if from == 0 && to == 0 {
		from, to = 20000, 65535
	}
	free := func(port int) bool {
		return portConflict(port, tcp, udp, nodes, fwds, 0, skip, hp) == "" && srv.ports.unreachable(port, tcp, udp) == ""
	}
	span := to - from + 1
	start := int(randUint32() % uint32(span))
	for i := 0; i < span && i < 70000; i++ {
		if port := from + (start+i)%span; free(port) {
			return port, nil
		}
	}
	return 0, errStatus(http.StatusConflict, fmt.Sprintf("no free port is left in %s - remove a rule or ask your administrator for more ports", g.rangeText()))
}
