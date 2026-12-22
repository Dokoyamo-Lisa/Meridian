package panel

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"meridian/internal/proto"
)

// The port policy - po0's way, for any server whose agent is 1.6.0 or later. While it is on, a server
// drops every new inbound connection, IPv4 and IPv6, without an answer, except:
//
//   - to the ports the supervisor approved from what the agent reported listening there (the
//     inventory). Finding a port lets nobody in; an approval names the program (and its unit, or its
//     user) that serves the port, and the agent keeps the port closed while anything else does - a new
//     port, a port another program took, an SSH server that moved, a service that stopped;
//   - from whom each approved port takes: everyone, the users' registered addresses (userips.go), or
//     only the entries bound to it.
//
// Entries ("management-ssh") are the supervisor's own, server by server: each may reach the ports it is
// bound to, from the address its credential last reported. A credential belongs to one entry on one
// server; the panel keeps only its hash, shows it once, and takes it only in the Authorization header
// of POST /allow/v1/report - never in a URL, a downloaded file or a log. The proxy apps and scripts
// (policyclients.go) report by themselves when the network changes, every 30 minutes, and on demand,
// directly to the panel over HTTPS. A report replaces the entry's address of its kind (IPv4: the
// address; IPv6: its /64); the same address again changes nothing, and a report older than the one in
// force (by the client's own clock) is refused - a late one never brings an old address back.
//
// The panel shows what the agent applied: "Applied" only once the agent reported the revision the panel
// compiled. Turning it on starts a 10-minute trial that the agent ends by itself unless the supervisor
// keeps it from a browser; nothing here runs from a token, MCP or the bot.

const (
	policyTrial      = 10 * 60 // seconds a policy runs before it ends by itself, unless kept
	policyStale      = 3 * 60  // an inventory older than this (seconds) is stale
	policyMaxEntries = proto.PolicyMaxEntries
	policyAhead      = 5 * 60 * 1000  // a report's time may be ahead of the panel's by this much (ms)
	policyLate       = 10 * 60 * 1000 // ...and behind it by this much at most (ms)
	policyTokenTag   = "rlp_"         // a credential starts with this
	policyReportPath = "/allow/v1/report"
)

// ServerPolicy is a server's port policy as stored.
type ServerPolicy struct {
	On    bool             `json:"on" doc:"The policy is on"`
	Until int64            `json:"until" doc:"A trial: it ends by itself at this time unless kept (0 = kept)"`
	Ports []PolicyApproval `json:"ports" doc:"The approved ports"`
	At    int64            `json:"at" doc:"When it was last changed"`
	By    string           `json:"by" doc:"Who did"`
}

// PolicyApproval is an approved port: who may connect to it, and the program it was approved for.
type PolicyApproval struct {
	Proto   string `json:"proto" doc:"tcp or udp"`
	Port    int    `json:"port" doc:"The port"`
	Access  string `json:"access" doc:"open (everyone), users (the users' registered addresses and the entries bound to it) or entries (only the entries bound to it)"`
	Service string `json:"service" doc:"What the agent reported it as: ssh, proxy, wireguard, forward, relay, panel or other"`
	Program string `json:"program" doc:"The program it was approved for"`
	Unit    string `json:"unit" doc:"...in this systemd unit or OpenRC service (empty: none known - then as uid)"`
	UID     int    `json:"uid" doc:"The user the program runs as (-1: the kernel)"`
	At      int64  `json:"at" doc:"When it was approved"`
	By      string `json:"by" doc:"Who approved it"`
}

func (a PolicyApproval) key() string { return proto.PortKey(a.Proto, a.Port) }

// policyEntry is an entry as stored.
type policyEntry struct {
	ID, ServerID int64
	Name         string
	Ports        []string
	tokenHash    string
	TokenHint    string
	TokenAt      int64
	Addr4, Addr6 string
	T4, T6       int64
	ReportedAt   int64
	Via          string
	CreatedAt    int64
	Fixed        []string // addresses and networks written in by the supervisor (allowAddr's form)
}

const policyEntryCols = `id, server_id, name, ports, token_hash, token_hint, token_at, addr4, t4, addr6, t6, reported_at, via, created_at, fixed`

func scanPolicyEntry(r interface{ Scan(...any) error }) (*policyEntry, error) {
	e := &policyEntry{}
	var ports, fixed string
	if err := r.Scan(&e.ID, &e.ServerID, &e.Name, &ports, &e.tokenHash, &e.TokenHint, &e.TokenAt, &e.Addr4, &e.T4,
		&e.Addr6, &e.T6, &e.ReportedAt, &e.Via, &e.CreatedAt, &fixed); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(ports), &e.Ports)
	if e.Ports == nil {
		e.Ports = []string{}
	}
	_ = json.Unmarshal([]byte(fixed), &e.Fixed)
	if e.Fixed == nil {
		e.Fixed = []string{}
	}
	return e, nil
}

func (p *Panel) policyEntries(ctx context.Context, serverID int64) ([]*policyEntry, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+policyEntryCols+` FROM policy_entries WHERE server_id = ? ORDER BY id`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*policyEntry
	for rows.Next() {
		e, err := scanPolicyEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// reported are the addresses the entry's credential reported (an IPv4 address, an IPv6 /64).
func (e *policyEntry) reported() []string {
	var out []string
	for _, a := range []string{e.Addr4, e.Addr6} {
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

// addrs are what the entry lets in: its fixed addresses, then what its credential reported - at most
// proto.PolicyMaxAddrs, the most an agent takes (policyFixedMax keeps room for the two reported).
func (e *policyEntry) addrs() []string {
	out := append(append([]string{}, e.Fixed...), e.reported()...)
	if len(out) > proto.PolicyMaxAddrs {
		out = out[:proto.PolicyMaxAddrs]
	}
	return out
}

// policyFixedMax is the most fixed addresses an entry takes: an agent takes proto.PolicyMaxAddrs per
// entry, and two stay for what its credential reports (IPv4 and IPv6).
const policyFixedMax = proto.PolicyMaxAddrs - 2

// cleanFixed checks an entry's fixed addresses as the supervisor wrote them: addresses or networks
// (allowAddr), each once, at most policyFixedMax.
func cleanFixed(in []string) ([]string, error) {
	out := []string{}
	for _, s := range in {
		if strings.TrimSpace(s) == "" {
			continue
		}
		a, err := allowAddr(s)
		if err != nil {
			return nil, errStatus(http.StatusBadRequest, err.Error())
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	if len(out) > policyFixedMax {
		return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("an entry takes up to %d fixed addresses - put the others in another entry", policyFixedMax))
	}
	return out, nil
}

// policyOn: the server's policy is on now (and its trial, if any, not over).
func (s *Server) policyOn() bool {
	sp := s.Policy
	return sp != nil && sp.On && !trialOver(sp.Until)
}

// ---------------------------------------------------------------- the state

// policyFor is the server's port policy for its agent (nil = off).
func (p *Panel) policyFor(ctx context.Context, srv *Server, subs []*Sub) *proto.PortPolicy {
	if srv.Guest || !srv.policyOn() || !srv.caps().PortPolicy {
		return nil
	}
	sp := srv.Policy
	pol := &proto.PortPolicy{Ports: []proto.PolicyPort{}, Until: sp.Until}
	users := false
	for _, a := range sp.Ports {
		pol.Ports = append(pol.Ports, proto.PolicyPort{Proto: a.Proto, Port: a.Port, Service: a.Service, Program: a.Program,
			Unit: a.Unit, UID: a.UID, Access: a.Access})
		users = users || a.Access == proto.PolicyUsers
	}
	sort.Slice(pol.Ports, func(i, j int) bool {
		if pol.Ports[i].Port != pol.Ports[j].Port {
			return pol.Ports[i].Port < pol.Ports[j].Port
		}
		return pol.Ports[i].Proto < pol.Ports[j].Proto
	})
	entries, _ := p.policyEntries(ctx, srv.ID)
	for _, e := range entries {
		pol.Entries = append(pol.Entries, proto.PolicyEntry{ID: e.ID, Addrs: append([]string{}, e.addrs()...), Ports: e.Ports})
	}
	if users { // the users' registered addresses - the supervisor's entries stay apart
		pol.Users = p.registeredAddrs(ctx, subs)
	}
	pol.Rev = policyRev(pol)
	return pol
}

// policyRev is a policy's revision: it changes exactly when what the agent should apply does.
func policyRev(pol *proto.PortPolicy) string {
	cp := *pol
	cp.Rev = ""
	b, _ := json.Marshal(cp)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// registeredAddrs are the addresses these users registered, sorted (userips.go).
func (p *Panel) registeredAddrs(ctx context.Context, subs []*Sub) []string {
	ids := make([]int64, 0, len(subs))
	for _, s := range subs {
		ids = append(ids, s.ID)
	}
	slices.Sort(ids)
	seen := map[string]bool{}
	out := []string{}
	rows, err := p.db.QueryContext(ctx, `SELECT sub_id, addr FROM user_ips`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var addr string
		if rows.Scan(&id, &addr) != nil {
			continue
		}
		if _, ok := slices.BinarySearch(ids, id); ok && !seen[addr] && len(out) < proto.UserAllowMax {
			seen[addr] = true
			out = append(out, addr)
		}
	}
	sort.Strings(out)
	return out
}

// policyJob turns the policy off on servers whose trial was not kept (their agents drop it by
// themselves at the same time).
func (p *Panel) policyJob(ctx context.Context) {
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	servers, err := p.serversOf(ctx, 0)
	if err != nil {
		return
	}
	for _, s := range servers {
		sp := s.Policy
		if sp == nil || !sp.On || !trialOver(sp.Until) {
			continue
		}
		next := *sp
		next.On, next.Until = false, 0
		if p.savePolicy(s, &next) != nil {
			continue
		}
		p.event(s.AccountID, "warn", "port_policy", s.ID, 0, 0, fmt.Sprintf("The port policy's 10-minute trial on %s ended without being kept: it is off there, every port as before", s.Name), nil)
		p.touchServers(s.ID)
	}
}

func (p *Panel) savePolicy(s *Server, sp *ServerPolicy) error {
	raw := ""
	if sp != nil && (sp.On || len(sp.Ports) > 0) {
		b, _ := json.Marshal(sp)
		raw = string(b)
	}
	_, err := p.db.Exec1(`UPDATE servers SET port_policy = ? WHERE id = ?`, raw, s.ID)
	return err
}

// ---------------------------------------------------------------- the view

type policyView struct {
	Supported bool   `json:"supported" doc:"The server's agent can run the port policy (1.6.0 and later, with nftables)"`
	Why       string `json:"why" doc:"Why it cannot, when it cannot"`
	On        bool   `json:"on" doc:"The policy is on"`
	Until     int64  `json:"until" doc:"A trial: it ends by itself at this time unless kept (0 = kept)"`
	Rev       string `json:"rev" doc:"The revision the panel wants in force (empty while off)"`
	Applied   bool   `json:"applied" doc:"The agent reported this very revision in force"`
	InForce   string `json:"in_force" doc:"The revision the agent reported in force (empty: none)"`
	Error     string `json:"error" doc:"What the agent could not apply, and what it kept instead"`
	AppliedAt int64  `json:"applied_at" doc:"When the agent last applied it"`
	Hold      bool   `json:"hold" doc:"The server holds every new connection: it booted and the agent has not applied the policy yet"`

	InventoryAt int64             `json:"inventory_at" doc:"When the agent last looked at what listens (0: never)"`
	Stale       bool              `json:"stale" doc:"The inventory is old: the server is offline or has not reported lately"`
	Ports       []policyPortView  `json:"ports" doc:"What listens on the server, and the approved ports"`
	Entries     []policyEntryView `json:"entries" doc:"The supervisor's entries"`
	Automatic   []string          `json:"automatic" doc:"What the policy lets in by itself, besides the approved ports"`
	ReportURL   string            `json:"report_url" doc:"Where the entries' apps and scripts report (POST, the credential in the Authorization header)"`
	Clients     []policyClient    `json:"clients" doc:"The proxy apps and scripts that report an entry's address"`
}

type policyPortView struct {
	Key     string `json:"key" doc:"tcp/22"`
	Proto   string `json:"proto"`
	Port    int    `json:"port"`
	Bind    string `json:"bind" doc:"The address it listens on"`
	Family  string `json:"family" doc:"ipv4, ipv6 or both"`
	Service string `json:"service" doc:"ssh, proxy, wireguard, forward, relay, panel or other"`
	Program string `json:"program" doc:"The program serving it now (or the one it was approved for, when nothing does)"`
	Unit    string `json:"unit" doc:"Its systemd unit or OpenRC service"`
	UID     int    `json:"uid" doc:"The user it runs as (-1: the kernel)"`
	Active  bool   `json:"active" doc:"Something serves it now"`
	// the approval
	Access   string          `json:"access" doc:"Who may connect: open, users, entries - or empty: not approved (closed while the policy is on)"`
	Approval *PolicyApproval `json:"approval" doc:"The approval, when it is approved"`
	State    string          `json:"state" doc:"candidate (found, not approved), approved, changed (another program serves it now: closed until approved again) or stopped (approved, nothing serves it: closed)"`
	Allowed  bool            `json:"allowed" doc:"The agent lets connections in now"`
	Why      string          `json:"why" doc:"Why the agent keeps it closed"`
	Entries  []string        `json:"entries" doc:"The entries bound to it"`
}

type policyEntryView struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Ports        []string `json:"ports" doc:"The ports it may reach (tcp/22)"`
	Reported     []string `json:"reported" doc:"The addresses its credential reported: an IPv4 address, the /64 of an IPv6 one"`
	ReportedAt   int64    `json:"reported_at" doc:"When it last reported"`
	Via          string   `json:"via" doc:"What reported: loon, surge, stash, egern, quantumult-x, shell, powershell, shortcuts ..."`
	Active       []string `json:"active" doc:"The addresses the agent reported in force for it"`
	Status       string   `json:"status" doc:"applied, waiting (for the agent), error, no-address (nothing reported yet) or off (the policy is off)"`
	Credential   bool     `json:"credential" doc:"It has a credential"`
	CredentialAt int64    `json:"credential_at" doc:"When the credential was issued"`
	Hint         string   `json:"hint" doc:"The credential's last four characters"`
	Fixed        []string `json:"fixed" doc:"Addresses or networks written in, let in besides what the credential reports"`
}

func (p *Panel) policyView(ctx context.Context, r *http.Request, s *Server) (*policyView, error) {
	v := &policyView{Supported: s.caps().PortPolicy && !s.Guest && !noNftables(s), Ports: []policyPortView{}, Entries: []policyEntryView{},
		ReportURL: p.baseURL(r) + policyReportPath}
	switch {
	case s.Guest:
		v.Why = "the server is shared with this panel: its own panel keeps its firewall"
	case noNftables(s):
		v.Why = "the server has no nftables - install the nftables package"
	case !s.caps().PortPolicy:
		v.Why = "the server's agent is older than 1.6.0 - upgrade it on this page"
	}
	sp := s.Policy
	if s.policyOn() {
		v.On, v.Until = true, sp.Until
	}
	var inv *proto.Inventory
	var ps *proto.PolicyStatus
	ls := p.live.get(s.ID)
	if ls != nil {
		inv, ps = ls.Live.Inventory, ls.Live.Policy
	}
	if inv != nil {
		v.InventoryAt = inv.At
	}
	v.Stale = !s.Online || inv == nil || now()-inv.At > policyStale
	if v.On { // the revision the panel sends now
		if st, err := p.compileServer(ctx, s.ID); err == nil && st.Policy != nil {
			v.Rev = st.Policy.Rev
		}
	}
	if ps != nil {
		v.InForce, v.Error, v.AppliedAt, v.Hold = ps.Rev, ps.Error, ps.At, ps.Hold
		v.Applied = v.Rev != "" && ps.Rev == v.Rev && (ps.Want == "" || ps.Want == v.Rev) && ps.Error == ""
	}
	entries, err := p.policyEntries(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	bound := map[string][]string{}
	for _, e := range entries {
		for _, k := range e.Ports {
			bound[k] = append(bound[k], e.Name)
		}
	}
	status := map[string]proto.PolicyPortStatus{}
	active := map[int64][]string{}
	if ps != nil && v.On {
		for _, x := range ps.Ports {
			status[x.Key] = x
		}
		for _, x := range ps.Entries {
			active[x.ID] = x.Addrs
		}
	}
	approved := map[string]*PolicyApproval{}
	if sp != nil {
		for i := range sp.Ports {
			approved[sp.Ports[i].key()] = &sp.Ports[i]
		}
	}
	shown := map[string]bool{}
	if inv != nil {
		for _, ip := range inv.Ports {
			k := proto.PortKey(ip.Proto, ip.Port)
			pv := policyPortView{Key: k, Proto: ip.Proto, Port: ip.Port, Bind: ip.Bind, Family: ip.Family, Service: ip.Service,
				Program: ip.Program, Unit: ip.Unit, UID: ip.UID, Active: ip.Active, Entries: bound[k]}
			if shown[k] { // a second program on the same port: shown, never approvable on its own
				pv.State = "changed"
				v.Ports = append(v.Ports, pv)
				continue
			}
			shown[k] = true
			v.Ports = append(v.Ports, p.portState(pv, approved[k], status, ip))
		}
	}
	for k, a := range approved {
		if shown[k] {
			continue
		}
		pv := policyPortView{Key: k, Proto: a.Proto, Port: a.Port, Family: "both", Service: a.Service, Program: a.Program,
			Unit: a.Unit, UID: a.UID, Entries: bound[k]}
		v.Ports = append(v.Ports, p.portState(pv, a, status, proto.InvPort{}))
	}
	sort.SliceStable(v.Ports, func(i, j int) bool {
		if v.Ports[i].Port != v.Ports[j].Port {
			return v.Ports[i].Port < v.Ports[j].Port
		}
		return v.Ports[i].Proto < v.Ports[j].Proto
	})
	for _, e := range entries {
		ev := policyEntryView{ID: e.ID, Name: e.Name, Ports: e.Ports, Reported: e.reported(), ReportedAt: e.ReportedAt, Via: e.Via,
			Active: active[e.ID], Credential: e.tokenHash != "", CredentialAt: e.TokenAt, Hint: e.TokenHint, Fixed: e.Fixed}
		if ev.Reported == nil {
			ev.Reported = []string{}
		}
		if ev.Active == nil {
			ev.Active = []string{}
		}
		switch {
		case !v.On:
			ev.Status = "off"
		case len(ev.Reported)+len(ev.Fixed) == 0:
			ev.Status = "no-address"
		case v.Applied:
			ev.Status = "applied"
		case ps != nil && ps.Error != "" && (ps.Want == v.Rev || ps.Want == ""):
			ev.Status = "error"
		default:
			ev.Status = "waiting"
		}
		v.Entries = append(v.Entries, ev)
	}
	v.Automatic = []string{
		"Connections already open, and replies to the server's own connections (its agent's link to this panel among them)",
		"Loopback, and WireGuard clients inside their tunnel",
		"The ICMP and DHCP that IPv4 and IPv6 need to work (errors, path MTU, neighbor discovery)",
	}
	if s.RelayPort > 0 {
		v.Automatic = append(v.Automatic, fmt.Sprintf("TCP port %d for the servers this one relays to the panel - from their addresses only", s.RelayPort))
	}
	v.Automatic = append(v.Automatic, "Let's Encrypt's check (TCP port 80, or the port set for it) - only while a certificate is being issued")
	v.Clients = p.policyClients(r)
	return v, nil
}

func (p *Panel) portState(pv policyPortView, a *PolicyApproval, status map[string]proto.PolicyPortStatus, ip proto.InvPort) policyPortView {
	if a == nil {
		pv.State = "candidate"
		return pv
	}
	pv.Approval, pv.Access = a, a.Access
	switch {
	case !pv.Active:
		pv.State = "stopped"
	case ip.Proto != "" && !ip.Same(proto.PolicyPort{Proto: a.Proto, Port: a.Port, Program: a.Program, Unit: a.Unit, UID: a.UID}):
		pv.State = "changed"
	default:
		pv.State = "approved"
	}
	if st, ok := status[pv.Key]; ok {
		pv.Allowed, pv.Why = st.Allowed, st.Why
	}
	return pv
}

// ---------------------------------------------------------------- handlers

// apiGetServerPolicy: GET /api/servers/{id}/policy
func (p *Panel) apiGetServerPolicy(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	v, err := p.policyView(r.Context(), r, s)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

type policyOnInput struct {
	On      bool `json:"on" doc:"Turn the policy on (a 10-minute trial first) or off"`
	Confirm bool `json:"confirm" doc:"Must be true: turning it on drops every new connection the approved ports do not take"`
}

type policyOutput struct {
	Policy   *policyView `json:"policy"`
	Warnings []string    `json:"warnings" doc:"What to check before keeping it on"`
}

// apiPutServerPolicy turns the policy on (a trial first) or off - browser only.
func (p *Panel) apiPutServerPolicy(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in policyOnInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the change first (confirm: true)")
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	next := ServerPolicy{Ports: []PolicyApproval{}}
	if s.Policy != nil {
		next = *s.Policy
	}
	was := s.policyOn()
	var warnings []string
	if in.On {
		if !s.caps().PortPolicy || noNftables(s) {
			return errStatus(http.StatusConflict, fmt.Sprintf("%s cannot run the port policy yet: its agent needs 1.6.0 or later with nftables - upgrade the agent first", s.Name))
		}
		if err := p.policyKeepsYouIn(r, s, next.Ports); err != nil {
			return err
		}
		warnings = p.policyWarnings(r, s, next.Ports)
		next.Until, next.On = trialUntil(was, next.Until), true
	} else {
		next.On, next.Until = false, 0
	}
	next.At, next.By = now(), a.Username
	if err := p.savePolicy(s, &next); err != nil {
		return err
	}
	switch {
	case in.On && !was:
		p.event(s.AccountID, "warn", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s turned the port policy on for %s, for a 10-minute trial: only the %d approved ports take new connections", a.Username, s.Name, len(next.Ports)), nil)
	case !in.On && was:
		p.event(s.AccountID, "warn", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s turned the port policy off for %s: every port takes connections as before", a.Username, s.Name), nil)
	}
	p.touchServers(s.ID)
	return p.writePolicy(w, r, s.ID, warnings)
}

func (p *Panel) writePolicy(w http.ResponseWriter, r *http.Request, id int64, warnings []string) error {
	s, err := p.serverByID(r.Context(), id)
	if err != nil {
		return err
	}
	v, err := p.policyView(r.Context(), r, s)
	if err != nil {
		return err
	}
	if warnings == nil {
		warnings = []string{}
	}
	writeJSON(w, http.StatusOK, policyOutput{Policy: v, Warnings: warnings})
	return nil
}

// policyKeepsYouIn refuses a policy that would shut the supervisor out of the panel itself: on the
// server the panel runs on, its ports must take the address they are using now.
func (p *Panel) policyKeepsYouIn(r *http.Request, s *Server, ports []PolicyApproval) error {
	if !p.hostsPanel(r.Context(), s) {
		return nil
	}
	ip, err := netip.ParseAddr(p.clientIP(r))
	if err != nil || ip.IsLoopback() {
		return nil
	}
	entries, _ := p.policyEntries(r.Context(), s.ID)
	for _, port := range p.panelPorts() {
		k := proto.PortKey("tcp", port)
		var a *PolicyApproval
		for i := range ports {
			if ports[i].key() == k {
				a = &ports[i]
			}
		}
		if a != nil && a.Access == proto.PolicyOpen {
			return nil
		}
		if a == nil {
			continue
		}
		for _, e := range entries {
			if !slices.Contains(e.Ports, k) {
				continue
			}
			for _, ad := range e.addrs() {
				if pf, err := netip.ParsePrefix(ad); err == nil && pf.Contains(ip) {
					return nil
				}
				if x, err := netip.ParseAddr(ad); err == nil && x == ip {
					return nil
				}
			}
		}
	}
	return errStatus(http.StatusConflict, fmt.Sprintf("this panel runs on %s: approve its port (%s) for everyone, or bind an entry that reported %s to it, before turning the policy on - otherwise you would be locked out of the panel",
		s.Name, joinPorts(p.panelPorts()), ip))
}

func joinPorts(ps []int) string {
	out := make([]string, len(ps))
	for i, n := range ps {
		out[i] = "TCP " + strconv.Itoa(n)
	}
	return strings.Join(out, " or ")
}

// policyWarnings: what would surprise the supervisor once the policy is on.
func (p *Panel) policyWarnings(r *http.Request, s *Server, ports []PolicyApproval) []string {
	var out []string
	ssh := false
	for _, a := range ports {
		ssh = ssh || a.Service == "ssh"
	}
	if !ssh {
		out = append(out, "No SSH port is approved: nobody can open a new SSH session to "+s.Name+" while the policy is on (sessions already open stay)")
	}
	if len(ports) == 0 {
		out = append(out, "No port is approved: "+s.Name+" takes no new connection at all - its users cannot connect")
	}
	ls := p.live.get(s.ID)
	if ls != nil && ls.Live.Inventory != nil {
		for _, ip := range ls.Live.Inventory.Ports {
			if ip.Active && ip.Service == "proxy" {
				found := false
				for _, a := range ports {
					found = found || a.key() == proto.PortKey(ip.Proto, ip.Port)
				}
				if !found {
					out = append(out, fmt.Sprintf("%s (a protocol) is not approved: users cannot connect to it", proto.PortKey(ip.Proto, ip.Port)))
				}
			}
		}
	}
	return out
}

type policyKeepInput struct {
	Confirm bool `json:"confirm" doc:"Must be true: you checked you can still reach the server"`
}

// apiKeepServerPolicy ends the trial: the policy stays on (browser only).
func (p *Panel) apiKeepServerPolicy(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in policyKeepInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm first that you can still reach the server (confirm: true)")
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	if !s.policyOn() {
		return errStatus(http.StatusConflict, fmt.Sprintf("the port policy is off on %s - turn it on again first", s.Name))
	}
	if s.Policy.Until > 0 {
		next := *s.Policy
		next.Until, next.At, next.By = 0, now(), a.Username
		if err := p.savePolicy(s, &next); err != nil {
			return err
		}
		p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s kept the port policy on for %s after its trial", a.Username, s.Name), nil)
		p.touchServers(s.ID)
	}
	return p.writePolicy(w, r, s.ID, nil)
}

type policyPortInput struct {
	Proto  string `json:"proto" doc:"tcp or udp"`
	Port   int    `json:"port" doc:"A port the agent reported"`
	Access string `json:"access" doc:"open, users or entries - or closed: take the approval away"`
}

// apiPutServerPolicyPort approves a reported port, changes who may connect to it, or takes the
// approval away (browser only). The approval is for the program serving the port now.
func (p *Panel) apiPutServerPolicyPort(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in policyPortInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	if (in.Proto != "tcp" && in.Proto != "udp") || in.Port < 1 || in.Port > 65535 {
		return errStatus(http.StatusBadRequest, "name a TCP or UDP port the server reported (1 to 65535)")
	}
	k := proto.PortKey(in.Proto, in.Port)
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	next := policyOf(s)
	i := slices.IndexFunc(next.Ports, func(x PolicyApproval) bool { return x.key() == k })
	msg := ""
	switch in.Access {
	case "closed", "":
		if i < 0 {
			return errStatus(http.StatusNotFound, k+" is not approved")
		}
		next.Ports = slices.Delete(next.Ports, i, i+1)
		msg = fmt.Sprintf("%s took the approval of %s away on %s: it is closed while the port policy is on", a.Username, k, s.Name)
	case proto.PolicyOpen, proto.PolicyUsers, proto.PolicyEntries:
		inv, err := p.freshInventory(s)
		if err != nil {
			return err
		}
		ip, why := servedBy(inv, in.Proto, in.Port)
		if why != "" {
			return errStatus(http.StatusConflict, why+" on "+s.Name)
		}
		ap := approvalOf(ip, in.Access, a.Username)
		if i >= 0 && next.Ports[i].Access == in.Access && next.Ports[i].Program == ap.Program && next.Ports[i].Unit == ap.Unit && next.Ports[i].UID == ap.UID {
			return p.writePolicy(w, r, s.ID, nil)
		}
		if err := setApproval(&next, ap); err != nil {
			return err
		}
		msg = fmt.Sprintf("%s approved %s (%s) on %s for %s", a.Username, k, ap.Program, s.Name, accessWords(in.Access))
	default:
		return errStatus(http.StatusBadRequest, "access is open, users, entries or closed")
	}
	if s.policyOn() {
		if err := p.policyKeepsYouIn(r, s, next.Ports); err != nil {
			return err
		}
	}
	next.At, next.By = now(), a.Username
	if err := p.savePolicy(s, &next); err != nil {
		return err
	}
	p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, msg, nil)
	p.touchServers(s.ID)
	return p.writePolicy(w, r, s.ID, nil)
}

func accessWords(access string) string {
	switch access {
	case proto.PolicyOpen:
		return "everyone"
	case proto.PolicyUsers:
		return "users' registered addresses and its entries"
	}
	return "its entries only"
}

// ---------------------------------------------------------------- entries

type policyEntryInput struct {
	Name  *string   `json:"name" doc:"A name: letters, digits, dots, dashes and underscores (management-ssh)"`
	Ports *[]string `json:"ports" doc:"The ports it may reach, as the server reported them (tcp/22)"`
	Fixed *[]string `json:"fixed" doc:"Addresses or networks it lets in besides what its credential reports (203.0.113.10, 198.51.100.0/24), at most 6 - for machines whose address does not change. [] = none"`
}

type policyEntryOutput struct {
	Entry      policyEntryView `json:"entry"`
	Credential string          `json:"credential" doc:"The entry's new credential - shown this once: put it in the app's or script's settings"`
	Policy     *policyView     `json:"policy"`
}

func cleanEntryName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 40 {
		return "", errStatus(http.StatusBadRequest, "give the entry a name of up to 40 characters (like management-ssh)")
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return "", errStatus(http.StatusBadRequest, "an entry's name takes letters, digits, dots, dashes and underscores only (like management-ssh)")
		}
	}
	return s, nil
}

// entryPorts checks ports for an entry: each one the server reported, or approved.
func (p *Panel) entryPorts(s *Server, in []string) ([]string, error) {
	known := map[string]bool{}
	if ls := p.live.get(s.ID); ls != nil && ls.Live.Inventory != nil {
		for _, ip := range ls.Live.Inventory.Ports {
			known[proto.PortKey(ip.Proto, ip.Port)] = true
		}
	}
	if s.Policy != nil {
		for _, a := range s.Policy.Ports {
			known[a.key()] = true
		}
	}
	out := []string{}
	for _, k := range in {
		k = strings.ToLower(strings.TrimSpace(k))
		if !known[k] {
			return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("%q is not a port %s reported - pick one from its list (like tcp/22)", k, s.Name))
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	if len(out) > proto.PolicyMaxPorts {
		return nil, errStatus(http.StatusBadRequest, "too many ports")
	}
	sort.Strings(out)
	return out, nil
}

func newPolicyCredential() (token, hash, hint string) {
	token = policyTokenTag + strings.ToLower(randToken(30))
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), token[len(token)-4:]
}

func (p *Panel) policyEntry(r *http.Request, s *Server) (*policyEntry, error) {
	eid, err := pathID(r, "entry")
	if err != nil {
		return nil, err
	}
	e, err := scanPolicyEntry(p.db.QueryRowContext(r.Context(), `SELECT `+policyEntryCols+` FROM policy_entries WHERE id = ? AND server_id = ?`, eid, s.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return e, err
}

func (p *Panel) entryOutput(w http.ResponseWriter, r *http.Request, s *Server, id int64, credential string) error {
	fresh, err := p.serverByID(r.Context(), s.ID)
	if err != nil {
		return err
	}
	v, err := p.policyView(r.Context(), r, fresh)
	if err != nil {
		return err
	}
	out := policyEntryOutput{Credential: credential, Policy: v}
	for _, e := range v.Entries {
		if e.ID == id {
			out.Entry = e
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// apiAddPolicyEntry creates an entry and its credential (browser only).
func (p *Panel) apiAddPolicyEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	var in policyEntryInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.Name == nil {
		return errStatus(http.StatusBadRequest, "give the entry a name (like management-ssh)")
	}
	name, err := cleanEntryName(*in.Name)
	if err != nil {
		return err
	}
	var ports []string
	if in.Ports != nil {
		if ports, err = p.entryPorts(s, *in.Ports); err != nil {
			return err
		}
	}
	fixed := []string{}
	if in.Fixed != nil {
		if fixed, err = cleanFixed(*in.Fixed); err != nil {
			return err
		}
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	id, token, err := p.createEntry(r.Context(), s, name, ports)
	if err != nil {
		return err
	}
	if len(fixed) > 0 {
		b, _ := json.Marshal(fixed)
		if _, err := p.db.Exec1(`UPDATE policy_entries SET fixed = ? WHERE id = ?`, string(b), id); err != nil {
			return err
		}
	}
	p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s added the entry %s to %s (%s%s)", a.Username, name, s.Name, portsWords(ports), fixedWords(fixed)), nil)
	p.touchServers(s.ID)
	return p.entryOutput(w, r, s, id, token)
}

// fixedWords says an entry's fixed addresses for the timeline ("" = none).
func fixedWords(fixed []string) string {
	if len(fixed) == 0 {
		return ""
	}
	return "; fixed " + strings.Join(fixed, ", ")
}

func portsWords(ports []string) string {
	if len(ports) == 0 {
		return "no port yet"
	}
	return strings.Join(ports, ", ")
}

// apiPutPolicyEntry renames an entry or changes its ports (browser only).
func (p *Panel) apiPutPolicyEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	var in policyEntryInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	e, err := p.policyEntry(r, s)
	if err != nil {
		return err
	}
	name, ports, fixed := e.Name, e.Ports, e.Fixed
	if in.Name != nil {
		if name, err = cleanEntryName(*in.Name); err != nil {
			return err
		}
	}
	if in.Ports != nil {
		if ports, err = p.entryPorts(s, *in.Ports); err != nil {
			return err
		}
	}
	if in.Fixed != nil {
		if fixed, err = cleanFixed(*in.Fixed); err != nil {
			return err
		}
	}
	b, _ := json.Marshal(ports)
	fb, _ := json.Marshal(fixed)
	if _, err := p.db.Exec1(`UPDATE policy_entries SET name = ?, ports = ?, fixed = ? WHERE id = ?`, name, string(b), string(fb), e.ID); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return errStatus(http.StatusConflict, fmt.Sprintf("%s already has an entry %s", s.Name, name))
		}
		return err
	}
	p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s changed the entry %s on %s: %s%s", a.Username, name, s.Name, portsWords(ports), fixedWords(fixed)), nil)
	p.touchServers(s.ID)
	return p.entryOutput(w, r, s, e.ID, "")
}

// apiDelPolicyEntry removes an entry: its addresses lose what it let in (browser only).
func (p *Panel) apiDelPolicyEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	e, err := p.policyEntry(r, s)
	if err != nil {
		return err
	}
	if _, err := p.db.Exec1(`DELETE FROM policy_entries WHERE id = ?`, e.ID); err != nil {
		return err
	}
	p.event(s.AccountID, "warn", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s removed the entry %s from %s", a.Username, e.Name, s.Name), nil)
	p.touchServers(s.ID)
	return p.writePolicy(w, r, s.ID, nil)
}

// apiNewPolicyCredential gives an entry a new credential; the old one stops working at once (browser only).
func (p *Panel) apiNewPolicyCredential(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	e, err := p.policyEntry(r, s)
	if err != nil {
		return err
	}
	token, hash, hint := newPolicyCredential()
	if _, err := p.db.Exec1(`UPDATE policy_entries SET token_hash = ?, token_hint = ?, token_at = ? WHERE id = ?`, hash, hint, now(), e.ID); err != nil {
		return err
	}
	p.event(s.AccountID, "warn", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s gave the entry %s on %s a new credential: the old one no longer works", a.Username, e.Name, s.Name), nil)
	return p.entryOutput(w, r, s, e.ID, token)
}

// apiRevokePolicyCredential takes an entry's credential away and the addresses it reported: nothing
// reaches the server through the entry until a new credential reports again (browser only).
func (p *Panel) apiRevokePolicyCredential(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	e, err := p.policyEntry(r, s)
	if err != nil {
		return err
	}
	if _, err := p.db.Exec1(`UPDATE policy_entries SET token_hash = '', token_hint = '', token_at = 0, addr4 = '', t4 = 0, addr6 = '', t6 = 0 WHERE id = ?`, e.ID); err != nil {
		return err
	}
	p.event(s.AccountID, "warn", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s revoked the credential of the entry %s on %s: its addresses no longer get in", a.Username, e.Name, s.Name), nil)
	p.touchServers(s.ID)
	return p.entryOutput(w, r, s, e.ID, "")
}

// ---------------------------------------------------------------- reports

type policyReportInput struct {
	T      int64  `json:"t" doc:"When the client made the report, by its own clock: Unix milliseconds (seconds are taken too)"`
	Client string `json:"client" doc:"What reports: loon, surge, stash, egern, quantumult-x, shadowrocket, shell, powershell, shortcuts"`
}

type policyReportOutput struct {
	Addr    string `json:"addr" doc:"The address the panel saw: an IPv4 address, or the /64 of an IPv6 one"`
	Changed bool   `json:"changed" doc:"It replaced the entry's address of its kind (false: it was the one in force already)"`
	Applied bool   `json:"applied" doc:"The server already applied it"`
	Message string `json:"message" doc:"A short sentence for the app's notification"`
}

// handlePolicyReport: POST /allow/v1/report - an entry's app or script reports the address it calls
// from, with the entry's credential in the Authorization header.
func (p *Panel) handlePolicyReport(w http.ResponseWriter, r *http.Request) {
	reply := func(code int, out policyReportOutput) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, code, out)
	}
	fail := func(code int, msg string) { reply(code, policyReportOutput{Message: msg}) }
	ip := p.clientIP(r)
	if p.limiter.exceeded("polfail:"+ip, 20, 15*time.Minute) {
		fail(http.StatusTooManyRequests, "Too many tries - wait a few minutes")
		return
	}
	if !p.isHTTPS(r) {
		fail(http.StatusForbidden, "Reports go to the panel over HTTPS only - use the panel's https:// address")
		return
	}
	auth := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(auth, "Bearer ")
	token = strings.TrimSpace(token)
	if !ok || !strings.HasPrefix(token, policyTokenTag) || len(token) > 100 {
		p.limiter.allow("polfail:"+ip, 20, 15*time.Minute)
		fail(http.StatusUnauthorized, "No credential: put the entry's credential in the app's settings")
		return
	}
	sum := sha256.Sum256([]byte(token))
	e, err := scanPolicyEntry(p.db.QueryRowContext(r.Context(), `SELECT `+policyEntryCols+` FROM policy_entries WHERE token_hash = ?`, hex.EncodeToString(sum[:])))
	var srv *Server
	if err == nil {
		srv, err = p.serverByID(r.Context(), e.ServerID)
	}
	if err != nil || srv.DeletedAt != 0 {
		p.limiter.allow("polfail:"+ip, 20, 15*time.Minute)
		fail(http.StatusUnauthorized, "This credential does not work any more - get a new one from the server's page")
		return
	}
	if !p.limiter.allow(fmt.Sprintf("polrep:%d", e.ID), 12, time.Minute) {
		fail(http.StatusTooManyRequests, "Too many reports for this entry - wait a minute")
		return
	}
	var in policyReportInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		fail(http.StatusBadRequest, "The report is not JSON like {\"t\": <Unix milliseconds>}")
		return
	}
	t := in.T
	if t > 0 && t < 100000000000 { // seconds
		t *= 1000
	}
	nowMS := time.Now().UnixMilli()
	switch {
	case t <= 0:
		fail(http.StatusBadRequest, "The report needs its time (t: Unix milliseconds) - update the app's script")
		return
	case t > nowMS+policyAhead:
		fail(http.StatusBadRequest, "This device's clock is ahead - set it to the right time and try again")
		return
	case t < nowMS-policyLate:
		fail(http.StatusConflict, "This report is too old - it was ignored")
		return
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		fail(http.StatusBadRequest, "The panel cannot tell your address")
		return
	}
	addr = addr.Unmap()
	if !publicAddr(addr) {
		fail(http.StatusBadRequest, fmt.Sprintf("%s is not a public address - report from the network you reach the server from", addr))
		return
	}
	if p.viaServer(r.Context(), srv.AccountID, addr) {
		fail(http.StatusBadRequest, "This came through one of your servers, not from your own network - let the app reach the panel directly (the files set that up), or turn the proxy off for a moment")
		return
	}
	reg := regAddr(addr) // IPv4: the address; IPv6: its /64
	via := cleanName(strings.ToLower(in.Client), 20)
	col, tcol := "addr4", "t4"
	if addr.Is6() {
		col, tcol = "addr6", "t6"
	}
	changed, stale, dup := false, false, false
	err = p.db.Write(r.Context(), func(tx *sql.Tx) error {
		var cur string
		var curT int64
		if err := tx.QueryRow(`SELECT `+col+`, `+tcol+` FROM policy_entries WHERE id = ?`, e.ID).Scan(&cur, &curT); err != nil {
			return err
		}
		switch {
		case t == curT && cur == reg:
			dup = true // the same report again
			return nil
		case t <= curT:
			stale = true // made before the one in force: never brings an older address back
			return nil
		}
		changed = cur != reg
		_, err := tx.Exec(`UPDATE policy_entries SET `+col+` = ?, `+tcol+` = ?, reported_at = ?, via = ? WHERE id = ?`, reg, t, now(), via, e.ID)
		return err
	})
	if err != nil {
		fail(http.StatusInternalServerError, "The panel had a problem - try again in a moment")
		return
	}
	if stale {
		fail(http.StatusConflict, "A newer report is in force already - this one was ignored")
		return
	}
	out := policyReportOutput{Addr: reg, Changed: changed}
	if changed {
		p.event(srv.AccountID, "info", "port_policy_addr", srv.ID, 0, 0, fmt.Sprintf("The entry %s on %s reported %s (%s)", e.Name, srv.Name, reg, nz(via, "a client")), nil)
		p.touchServers(srv.ID)
		out.Message = fmt.Sprintf("%s now reaches %s", reg, srv.Name)
	} else {
		if st, err := p.compileServer(r.Context(), srv.ID); err == nil && st.Policy != nil {
			if ls := p.live.get(srv.ID); ls != nil && ls.Live.Policy != nil && ls.Live.Policy.Rev == st.Policy.Rev {
				out.Applied = true
			}
		}
		out.Message = fmt.Sprintf("%s is the address in force", reg)
		if dup {
			out.Message = fmt.Sprintf("%s was reported already", reg)
		}
	}
	reply(http.StatusOK, out)
}

// sanitizePolicyLive keeps what an agent says about its ports and its policy to sizes and words the
// panel shows.
func sanitizePolicyLive(lv *proto.Live) {
	if inv := lv.Inventory; inv != nil {
		if len(inv.Ports) > proto.InventoryMax {
			inv.Ports = inv.Ports[:proto.InventoryMax]
		}
		inv.Ports = cleanInvPorts(inv.Ports)
		if len(inv.Published) > proto.InventoryMax {
			inv.Published = inv.Published[:proto.InventoryMax]
		}
		inv.Published = cleanInvPorts(inv.Published)
		inv.Partial = cleanNote(inv.Partial, 300)
	}
	if ps := lv.Policy; ps != nil {
		ps.Rev, ps.Want = truncate(ps.Rev, 64), truncate(ps.Want, 64)
		ps.Error = cleanNote(ps.Error, 500)
		if len(ps.Ports) > proto.PolicyMaxPorts {
			ps.Ports = ps.Ports[:proto.PolicyMaxPorts]
		}
		for i := range ps.Ports {
			ps.Ports[i].Key, ps.Ports[i].Why = truncate(ps.Ports[i].Key, 16), cleanName(ps.Ports[i].Why, 120)
		}
		if len(ps.Entries) > proto.PolicyMaxEntries {
			ps.Entries = ps.Entries[:proto.PolicyMaxEntries]
		}
		for i := range ps.Entries {
			if len(ps.Entries[i].Addrs) > proto.PolicyMaxAddrs {
				ps.Entries[i].Addrs = ps.Entries[i].Addrs[:proto.PolicyMaxAddrs]
			}
			for j, a := range ps.Entries[i].Addrs {
				ps.Entries[i].Addrs[j] = truncate(a, 64)
			}
		}
	}
}

// cleanInvPorts drops what is no port and keeps the words about the others to what the panel shows.
func cleanInvPorts(in []proto.InvPort) []proto.InvPort {
	ports := in[:0]
	for _, ip := range in {
		if (ip.Proto != "tcp" && ip.Proto != "udp") || ip.Port < 1 || ip.Port > 65535 {
			continue
		}
		ip.Bind, ip.To = truncate(ip.Bind, 64), truncate(ip.To, 64)
		switch ip.Family {
		case "ipv4", "ipv6", "both":
		default:
			ip.Family = "both"
		}
		switch ip.Service {
		case "ssh", "proxy", "wireguard", "forward", "relay", "panel", "other":
		default:
			ip.Service = "other"
		}
		switch ip.Origin {
		case "service", "container", "session":
		default:
			ip.Origin = ""
		}
		switch ip.Rules {
		case "open", "some", "closed":
		default:
			ip.Rules = "unknown"
		}
		ip.Program, ip.Unit = cleanName(ip.Program, 64), cleanName(ip.Unit, 64)
		ip.Path, ip.Box = cleanNote(ip.Path, 300), cleanName(ip.Box, 64)
		if len(ip.Binds) > 16 {
			ip.Binds = ip.Binds[:16]
		}
		for i := range ip.Binds {
			ip.Binds[i] = truncate(ip.Binds[i], 64)
		}
		if len(ip.From) > 16 {
			ip.From = ip.From[:16]
		}
		for i := range ip.From {
			ip.From[i] = cleanName(ip.From[i], 64)
		}
		ports = append(ports, ip)
	}
	return ports
}
