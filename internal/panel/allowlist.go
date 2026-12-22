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
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"meridian/internal/proto"
)

// The IP allowlist: new connections to a server's own ports - SSH and whatever else runs on it
// besides Rosélune - come only from the addresses listed, so to everyone else those ports look
// closed. It is turned on server by server (each server's page). It never touches the proxies
// (protocols, WireGuard, forwards, relays), Let's Encrypt's check, the agents' link to the panel, or
// the panel's own ports on the server it runs on.
//
//   - One shared list of addresses (Security › IP allowlist) applies to every server that uses the
//     allowlist; each adds entries of its own and can keep ports open to everyone.
//   - Each server lets in at most the supervisor's limit (5 by default, up to 30). When a machine
//     registers an address in a full list, the entry seen longest ago makes way - as po0's firewall
//     does - unless it is pinned.
//   - Turning it on for a server starts a 10-minute trial: the agent drops it by itself when it
//     ends, even without the panel, unless the supervisor keeps it (after checking they can still
//     sign in). The panel refuses lists that leave out the address the supervisor is using.
//   - Turning it on and off, choosing addresses and the limit need a signed-in browser and a
//     confirmation - never an API token, an assistant or the bot. An API token with full access may
//     register an address (its caller's, for a cron job on a machine whose address changes), and
//     nothing more.
//
// The agents (1.5.5 and later) apply it in their nftables table (agent/nft/allow.go). The panel's own
// addresses are always allowed.

const (
	allowMaxList  = 30 // entries any one list takes (Allowlist.Max is the supervisor's own limit)
	allowMinMax   = 5  // the smallest and the default limit of addresses per server
	allowMaxPorts = 32 // ports a server keeps open to everyone, of each kind
)

var allowNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// AllowEntry is one address or network the allowlist lets in.
type AllowEntry struct {
	Name    string `json:"name" doc:"Its name: lower-case letters, digits, - and _ (up to 32). An API token can move it to a new address by this name"`
	Addr    string `json:"addr" doc:"An IP address, or a network (CIDR: at least /8 for IPv4, /16 for IPv6)"`
	Note    string `json:"note" doc:"What it is, for you (up to 200 characters)"`
	Updated int64  `json:"updated" doc:"When its address last changed (set by the panel)"`
	By      string `json:"by" doc:"Who changed it: a username, or \"API token\" (set by the panel)"`
	Pinned  bool   `json:"pinned" doc:"Never removed to make room when the list is full (your own addresses)"`
}

// Allowlist is the shared list and the limit (stored as settings key "allowlist").
type Allowlist struct {
	Entries []AllowEntry `json:"entries" doc:"The addresses every server that uses the allowlist lets in"`
	Max     int          `json:"max" doc:"The most addresses a server lets in - the shared list and its own together, the panel's own not counted: 5 (the default) to 30"`
	At      int64        `json:"at" doc:"When it last changed"`
	By      string       `json:"by" doc:"Who did"`
}

// ServerAllow is whether one server uses the allowlist, and what it adds (servers.allowlist).
type ServerAllow struct {
	On      bool         `json:"on" doc:"This server uses the allowlist; false = its ports stay as they are"`
	Users   bool         `json:"users" doc:"Its protocols, WireGuard and forwards let in only the addresses users registered (with the allowlist's and the panel's) - po0's way; users register from their page or their proxy app"`
	Until   int64        `json:"until" doc:"While this server is on trial: when it leaves the allowlist by itself unless kept (Unix seconds; 0 = kept)"`
	Entries []AllowEntry `json:"entries" doc:"Addresses this server lets in besides the shared list"`
	TCP     []int        `json:"tcp" doc:"TCP ports open to everyone on this server besides Rosélune's own (a website, the panel on its own server)"`
	UDP     []int        `json:"udp" doc:"UDP ports open to everyone besides Rosélune's own"`
	// Shell: only the supervisor's other servers (and the panel) reach its own ports, whatever the list says
	// (shell.go)
	Shell      bool  `json:"shell,omitempty" doc:"The turtle shell: its own ports let in only your other servers and the panel; the allowlist waits meanwhile"`
	ShellUntil int64 `json:"shell_until,omitempty" doc:"While the shell is on trial: when it ends by itself unless kept (Unix seconds; 0 = kept)"`
}

// limit is the most addresses a server lets in (the default when none was chosen).
func (l Allowlist) limit() int {
	if l.Max < allowMinMax || l.Max > allowMaxList {
		return allowMinMax
	}
	return l.Max
}

// loadAllowlist reads the shared allowlist (off and empty when none was ever saved).
func (p *Panel) loadAllowlist(ctx context.Context) (Allowlist, error) {
	var raw string
	l := Allowlist{Entries: []AllowEntry{}, Max: allowMinMax}
	err := p.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'allowlist'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal([]byte(raw), &l); err != nil {
		return Allowlist{Entries: []AllowEntry{}}, err
	}
	if l.Entries == nil {
		l.Entries = []AllowEntry{}
	}
	l.Max = l.limit()
	return l, nil
}

func (p *Panel) saveAllowlist(l Allowlist) error {
	b, _ := json.Marshal(l)
	_, err := p.db.Exec1(`INSERT INTO settings (key, value) VALUES ('allowlist', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(b))
	return err
}

// allowFor is the allowlist for a server's state: nil while the server does not use it or its trial is
// over, for a server shared with this panel (its host is its owner's), or one whose agent is too old.
func (p *Panel) allowFor(ctx context.Context, srv *Server) *proto.HostAllow {
	sa := srv.Allowlist
	if srv.Guest || !srv.caps().HostAllow || !sa.allowOn() {
		return nil
	}
	shell := sa.shellOn()
	l, err := p.loadAllowlist(ctx)
	if err != nil {
		return nil
	}
	out := &proto.HostAllow{Until: sa.Until}
	most := proto.HostAllowMax
	if !srv.caps().Tune { // agents before 1.7.5 use the first ones only
		most = proto.HostAllowOld
	}
	add := func(s string) {
		if !slices.Contains(out.Addrs, s) && len(out.Addrs) < most {
			out.Addrs = append(out.Addrs, s)
		}
	}
	pa := p.panelAddr(ctx, false) // the panel's own addresses are always let in
	for _, s := range append(append([]string{}, pa.IPv4...), pa.IPv6...) {
		if a, err := netip.ParseAddr(s); err == nil {
			add(a.Unmap().String())
		}
	}
	if shell {
		out.Until = sa.ShellUntil
		for _, s := range p.shellAddrs(ctx, srv) {
			add(s)
		}
	} else {
		for _, e := range l.Entries {
			add(e.Addr)
		}
		for _, e := range sa.Entries {
			add(e.Addr)
		}
	}
	out.TCP, out.UDP = slices.Clone(sa.TCP), slices.Clone(sa.UDP)
	// the panel itself on this server: its ports stay open, so agents, users' links and the status
	// page keep reaching it - the allowlist is for the server's own ports, never the panel's
	if p.hostsPanel(ctx, srv) {
		for _, port := range p.panelPorts() {
			if !slices.Contains(out.TCP, port) {
				out.TCP = append(out.TCP, port)
			}
		}
	}
	if len(out.Addrs) == 0 {
		return nil
	}
	return out
}

// localAddrs are the addresses of the panel's own machine (tests replace it).
var localAddrs = func() []netip.Addr {
	var out []netip.Addr
	ifs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, ia := range ifs {
		if pfx, err := netip.ParsePrefix(ia.String()); err == nil {
			out = append(out, pfx.Addr().Unmap())
		}
	}
	return out
}

// hostsPanel: the panel runs on this server - one of the panel machine's own addresses, or one its
// public URL resolves to, is the server's (behind a CDN the URL resolves elsewhere; the machine's own
// addresses still tell).
func (p *Panel) hostsPanel(ctx context.Context, srv *Server) bool {
	mine := map[netip.Addr]bool{}
	for _, a := range localAddrs() {
		if !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsUnspecified() {
			mine[a.Unmap()] = true
		}
	}
	pa := p.panelAddr(ctx, false)
	for _, s := range append(append([]string{}, pa.IPv4...), pa.IPv6...) {
		if a, err := netip.ParseAddr(s); err == nil {
			mine[a.Unmap()] = true
		}
	}
	ips := append([]string{srv.IPv4, srv.IPv6, srv.Address}, srv.Addrs...)
	for priv, pub := range srv.AddrPublic {
		ips = append(ips, priv, pub)
	}
	for _, s := range ips {
		if a, err := netip.ParseAddr(strings.TrimSpace(s)); err == nil && mine[a.Unmap()] {
			return true
		}
	}
	return false
}

// panelPorts are the TCP ports the panel is reached on: 80 and 443, and the ports its public URL and
// subscription URL name.
func (p *Panel) panelPorts() []int {
	out := []int{80, 443}
	set := p.settings()
	for _, raw := range []string{set.PublicURL, set.SubURL} {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Port() == "" {
			continue
		}
		if n, err := strconv.Atoi(u.Port()); err == nil && n > 0 && n < 65536 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// allowAddr checks an entry's address: one IP address, or a network no wider than /8 (IPv4) or /16
// (IPv6). It returns it in canonical form.
func allowAddr(s string) (string, error) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap()
		if a.Zone() != "" || a.IsUnspecified() || a.IsMulticast() || a.IsLoopback() {
			return "", fmt.Errorf("%s cannot be let in: use the address of the machine you connect from", s)
		}
		return a.String(), nil
	}
	pfx, err := netip.ParsePrefix(s)
	if err != nil {
		return "", fmt.Errorf("%q is not an IP address or a network (like 203.0.113.10 or 198.51.100.0/24)", s)
	}
	pfx = pfx.Masked()
	if pfx.Addr().Is4In6() {
		return "", fmt.Errorf("write %s as an IPv4 network", s)
	}
	if pfx.Addr().Zone() != "" || pfx.Addr().IsMulticast() {
		return "", fmt.Errorf("%s cannot be let in", s)
	}
	if (pfx.Addr().Is4() && pfx.Bits() < 8) || (pfx.Addr().Is6() && pfx.Bits() < 16) {
		return "", fmt.Errorf("%s is too wide - the allowlist takes networks of at least /8 (IPv4) or /16 (IPv6)", s)
	}
	if pfx.IsSingleIP() {
		return pfx.Addr().String(), nil
	}
	return pfx.String(), nil
}

// cleanAllowEntries checks a list as the supervisor sent it. Entries whose address did not change keep
// when and by whom it was set; the others are stamped now, by "by".
func cleanAllowEntries(in, old []AllowEntry, by string) ([]AllowEntry, error) {
	if len(in) > allowMaxList {
		return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("an allowlist takes up to %d entries", allowMaxList))
	}
	out := []AllowEntry{}
	seen := map[string]bool{}
	for _, e := range in {
		name := strings.ToLower(strings.TrimSpace(e.Name))
		if !allowNameRE.MatchString(name) {
			return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("%q is not a usable name - use lower-case letters, digits, - and _ (up to 32), like home or laptop", e.Name))
		}
		if seen[name] {
			return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("the name %s is there twice - give each entry its own", name))
		}
		seen[name] = true
		addr, err := allowAddr(e.Addr)
		if err != nil {
			return nil, errStatus(http.StatusBadRequest, name+": "+err.Error())
		}
		ne := AllowEntry{Name: name, Addr: addr, Note: cleanNote(e.Note, 200), Updated: now(), By: by, Pinned: e.Pinned}
		for _, o := range old {
			if o.Name == name && o.Addr == addr {
				ne.Updated, ne.By = o.Updated, o.By
			}
		}
		out = append(out, ne)
	}
	return out, nil
}

// allowFits refuses a shared list, or a limit, that would give a server more addresses than the
// limit with its own entries - the shared list alone first, then each server that uses it.
func (p *Panel) allowFits(ctx context.Context, a *Account, shared []AllowEntry, max int) error {
	if len(shared) > max {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("the shared list has %d addresses and the limit is %d per server - remove some, or raise the limit (up to %d)", len(shared), max, allowMaxList))
	}
	servers, err := p.serversOf(ctx, a.ID)
	if err != nil {
		return err
	}
	for _, s := range servers {
		if s.Allowlist == nil || !s.Allowlist.On {
			continue
		}
		if n := len(shared) + len(s.Allowlist.Entries); n > max {
			return errStatus(http.StatusBadRequest, fmt.Sprintf("%s would let in %d addresses (%d shared and %d of its own) and the limit is %d per server - remove some there or here, or raise the limit (up to %d)",
				s.Name, n, len(shared), len(s.Allowlist.Entries), max, allowMaxList))
		}
	}
	return nil
}

// allowCovers: one of the entries lets the address in.
func allowCovers(entries []AllowEntry, ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, e := range entries {
		if a, err := netip.ParseAddr(e.Addr); err == nil && a == ip {
			return true
		}
		if pfx, err := netip.ParsePrefix(e.Addr); err == nil && pfx.Contains(ip) {
			return true
		}
	}
	return false
}

// keepsYouIn refuses a shared list that would leave out the public address the supervisor is using
// now - their SSH most likely comes from it too. A private address (a VPN, the same network) is not
// checked: the panel cannot tell what the servers see.
func (p *Panel) keepsYouIn(r *http.Request, entries []AllowEntry) error {
	ip, err := netip.ParseAddr(p.clientIP(r))
	if err != nil || !publicAddr(ip) || allowCovers(entries, ip) {
		return nil
	}
	return errStatus(http.StatusBadRequest, fmt.Sprintf("the list leaves out %s, the address you are using now - add it first, so you can still reach your servers", ip.Unmap()))
}

// ---------------------------------------------------------------- API

type allowServerRow struct {
	ID    int64  `json:"id" doc:"The server"`
	Name  string `json:"name" doc:"Its name"`
	On    bool   `json:"on" doc:"It uses the allowlist (turned on on its page)"`
	Until int64  `json:"until" doc:"While on its own trial: when it leaves by itself unless kept (0 = kept)"`
	Ready bool   `json:"ready" doc:"Its agent can apply the allowlist (1.5.5 or later)"`
	Own   int    `json:"own" doc:"Addresses of its own besides the shared list"`
}

type allowlistOutput struct {
	Allowlist Allowlist        `json:"allowlist" doc:"The shared list and the limit"`
	You       string           `json:"you" doc:"The address this request came from, as the panel sees it"`
	Servers   int              `json:"servers" doc:"How many servers apply it now (turned on, agent 1.5.5 or later)"`
	Waiting   []string         `json:"waiting" doc:"Servers it is turned on for whose agent is older than 1.5.5"`
	List      []allowServerRow `json:"list" doc:"Every server it can be turned on for (servers shared with you are not)"`
}

func (p *Panel) allowlistOut(ctx context.Context, r *http.Request, a *Account, l Allowlist) (allowlistOutput, error) {
	out := allowlistOutput{Allowlist: l, You: p.clientIP(r), Waiting: []string{}, List: []allowServerRow{}}
	servers, err := p.serversOf(ctx, a.ID)
	if err != nil {
		return out, err
	}
	for _, s := range servers {
		if s.Guest {
			continue
		}
		row := allowServerRow{ID: s.ID, Name: s.Name, Ready: s.caps().HostAllow}
		if sa := s.Allowlist; sa != nil {
			row.On, row.Until, row.Own = sa.On, sa.Until, len(sa.Entries)
		}
		out.List = append(out.List, row)
		if !row.On {
			continue
		}
		if row.Ready {
			out.Servers++
		} else if s.FirstSeenAt > 0 { // an agent that never came is not waiting for an upgrade
			out.Waiting = append(out.Waiting, s.Name)
		}
	}
	return out, nil
}

// apiGetAllowlist shows the shared allowlist.
func (p *Panel) apiGetAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	l, err := p.loadAllowlist(r.Context())
	if err != nil {
		return err
	}
	out, err := p.allowlistOut(r.Context(), r, a, l)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type allowlistInput struct {
	Entries []AllowEntry `json:"entries" doc:"The addresses every server that uses the allowlist lets in (name, addr, note, pinned)"`
	Max     int          `json:"max" doc:"The most addresses a server lets in, the shared list and its own together: 5 to 30 (0 = keep the current limit, 5 at first)"`
	Confirm bool         `json:"confirm" doc:"Must be true: the supervisor saw what changes"`
}

// apiPutAllowlist sets the shared list and the limit - from a signed-in browser only (routes.go:
// sessionOnly), after a confirmation.
func (p *Panel) apiPutAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in allowlistInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the change first (confirm: true)")
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	l, err := p.loadAllowlist(r.Context())
	if err != nil {
		return err
	}
	entries, err := cleanAllowEntries(in.Entries, l.Entries, a.Username)
	if err != nil {
		return err
	}
	max := l.limit()
	if in.Max != 0 {
		if in.Max < allowMinMax || in.Max > allowMaxList {
			return errStatus(http.StatusBadRequest, fmt.Sprintf("choose a limit from %d to %d addresses per server", allowMinMax, allowMaxList))
		}
		max = in.Max
	}
	if err := p.allowFits(r.Context(), a, entries, max); err != nil {
		return err
	}
	// every server that uses it must still let in the address the supervisor is using
	servers, err := p.serversOf(r.Context(), a.ID)
	if err != nil {
		return err
	}
	used := 0
	for _, s := range servers {
		if s.Allowlist == nil || !s.Allowlist.On {
			continue
		}
		used++
		if err := p.keepsYouIn(r, append(slices.Clone(entries), s.Allowlist.Entries...)); err != nil {
			return errStatus(http.StatusBadRequest, s.Name+": "+err.Error())
		}
	}
	next := Allowlist{Entries: entries, Max: max, At: now(), By: a.Username}
	if err := p.saveAllowlist(next); err != nil {
		return err
	}
	msg := fmt.Sprintf("%s changed the IP allowlist's shared list: %s", a.Username, allowSummary(entries))
	if max != l.limit() {
		msg += fmt.Sprintf(" - each server lets in at most %d addresses now (was %d)", max, l.limit())
	}
	level := "info"
	if used > 0 {
		level = "warn"
	}
	p.event(a.ID, level, "allowlist", 0, 0, a.ID, msg, nil)
	p.touchAll()
	out, err := p.allowlistOut(r.Context(), r, a, next)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type allowKeepInput struct {
	Confirm bool `json:"confirm" doc:"Must be true: the supervisor checked they can still reach their servers"`
}

type serverAllowInput struct {
	Users   bool         `json:"users" doc:"Let only addresses users registered reach its protocols, WireGuard and forwards (users who registered none are cut off there)"`
	On      bool         `json:"on" doc:"Turn the allowlist on for this server - a 10-minute trial first (POST /api/servers/{id}/allowlist/keep keeps it); false turns it off, its ports as they were"`
	Entries []AllowEntry `json:"entries" doc:"Addresses this server lets in besides the shared list (name, addr, note)"`
	TCP     []int        `json:"tcp" doc:"TCP ports open to everyone besides Rosélune's own"`
	UDP     []int        `json:"udp" doc:"UDP ports open to everyone besides Rosélune's own"`
	Confirm bool         `json:"confirm" doc:"Must be true: the supervisor saw what changes"`
}

type serverAllowOutput struct {
	Allowlist *ServerAllow `json:"allowlist" doc:"Whether this server uses the allowlist and what it adds (null: off, nothing added)"`
}

// apiPutServerAllowlist turns the allowlist on or off for one server and sets what it adds (browser
// only). Turning it on starts a trial for that server.
func (p *Panel) apiPutServerAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in serverAllowInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the change first (confirm: true)")
	}
	if err := ownerOnly(s, "its IP allowlist"); err != nil {
		return err
	}
	var old []AllowEntry
	wasOn, until := false, int64(0)
	if s.Allowlist != nil {
		old, wasOn, until = s.Allowlist.Entries, s.Allowlist.On, s.Allowlist.Until
	}
	entries, err := cleanAllowEntries(in.Entries, old, a.Username)
	if err != nil {
		return err
	}
	tcp, err := allowPorts(in.TCP, "TCP")
	if err != nil {
		return err
	}
	udp, err := allowPorts(in.UDP, "UDP")
	if err != nil {
		return err
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	shared, err := p.loadAllowlist(r.Context())
	if err != nil {
		return err
	}
	if !in.On {
		until = 0
	} else {
		until = trialUntil(wasOn, until) // turned on now: a trial first
	}
	if in.On {
		all := append(slices.Clone(shared.Entries), entries...)
		if len(all) == 0 {
			return errStatus(http.StatusBadRequest, "add at least one address first - here or in the shared list (Security › IP allowlist) - the one you are using now, for a start")
		}
		if err := p.keepsYouIn(r, all); err != nil {
			return err
		}
	}
	var next *ServerAllow
	raw := ""
	shell, shellUntil := false, int64(0)
	if s.Allowlist != nil { // the shell stays as it is
		shell, shellUntil = s.Allowlist.Shell, s.Allowlist.ShellUntil
	}
	if in.On || in.Users || shell || len(entries) > 0 || len(tcp) > 0 || len(udp) > 0 {
		next = &ServerAllow{On: in.On, Users: in.Users, Until: until, Entries: entries, TCP: tcp, UDP: udp, Shell: shell, ShellUntil: shellUntil}
		b, _ := json.Marshal(next)
		raw = string(b)
	}
	if n, max := len(shared.Entries)+len(entries), shared.limit(); in.On && n > max {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("%s would let in %d addresses with the shared list's %d - the limit is %d per server: remove some, or raise the limit in Security › IP allowlist (up to %d)",
			s.Name, n, len(shared.Entries), max, allowMaxList))
	}
	if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, raw, s.ID); err != nil {
		return err
	}
	wasUsers := s.Allowlist != nil && s.Allowlist.Users
	if in.Users != wasUsers {
		um := fmt.Sprintf("%s let only addresses users registered reach the protocols of %s", a.Username, s.Name)
		if !in.Users {
			um = fmt.Sprintf("%s let every address reach the protocols of %s again", a.Username, s.Name)
		}
		p.event(s.AccountID, "warn", "user_allow", s.ID, 0, a.ID, um, nil)
	}
	msg := fmt.Sprintf("%s changed what %s adds to the IP allowlist", a.Username, s.Name)
	switch {
	case in.On && !wasOn:
		msg = fmt.Sprintf("%s turned the IP allowlist on for %s, for a 10-minute trial: its own ports (SSH and the like) let in only %s", a.Username, s.Name, allowSummary(append(slices.Clone(shared.Entries), entries...)))
	case !in.On && wasOn:
		msg = fmt.Sprintf("%s turned the IP allowlist off for %s: its own ports are open again", a.Username, s.Name)
	case next != nil:
		var parts []string
		if len(entries) > 0 {
			parts = append(parts, "lets in "+allowSummary(entries))
		}
		if len(tcp)+len(udp) > 0 {
			parts = append(parts, "keeps open to everyone "+portSummary(tcp, udp))
		}
		msg = fmt.Sprintf("%s changed the IP allowlist of %s: it %s", a.Username, s.Name, strings.Join(parts, " and "))
	}
	p.event(s.AccountID, "warn", "allowlist", s.ID, 0, a.ID, msg, nil)
	p.touchServers(s.ID)
	writeJSON(w, http.StatusOK, serverAllowOutput{Allowlist: next})
	return nil
}

// apiKeepServerAllowlist ends a server's own trial: it stays on the allowlist (browser only).
func (p *Panel) apiKeepServerAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in allowKeepInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm first that you can still reach the server (confirm: true)")
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	sa := s.Allowlist
	if sa == nil || !sa.On || (sa.Until > 0 && now() >= sa.Until) {
		return errStatus(http.StatusConflict, fmt.Sprintf("the allowlist is off on %s - turn it on again first", s.Name))
	}
	if sa.Until > 0 {
		next := *sa
		next.Until = 0
		b, _ := json.Marshal(next)
		if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, string(b), s.ID); err != nil {
			return err
		}
		sa = &next
		p.event(s.AccountID, "info", "allowlist", s.ID, 0, a.ID, fmt.Sprintf("%s kept the IP allowlist on for %s after its trial", a.Username, s.Name), nil)
		p.touchServers(s.ID)
	}
	writeJSON(w, http.StatusOK, serverAllowOutput{Allowlist: sa})
	return nil
}

type allowSlotInput struct {
	IP       string `json:"ip" doc:"The address: an IP address, or \"auto\" (the default) for the one this request comes from"`
	Name     string `json:"name" doc:"The entry's name (POST only; in PUT it is in the path). Empty: an entry that already has the address is confirmed, otherwise a new one is named after it"`
	ServerID int64  `json:"server_id" doc:"A server's own list; 0 (the default) = the shared list"`
}

type allowSlotOutput struct {
	Name    string `json:"name" doc:"The entry"`
	Addr    string `json:"addr" doc:"Its address now"`
	Changed bool   `json:"changed" doc:"The list changed: the entry is new, or its address is"`
	Added   bool   `json:"added" doc:"The entry is new"`
	Removed string `json:"removed" doc:"The oldest entry removed to make room, as name (address); empty when none was"`
}

// registerEntry puts an address in a list the way a machine that comes and goes needs, as po0's
// firewall does: an entry with this name moves to it; an entry that already has it is confirmed (it
// becomes the newest); otherwise a new entry is added, and when the list is full (room) the entry
// confirmed longest ago that is not pinned makes way. It refuses when every entry is pinned.
func registerEntry(list []AllowEntry, room int, name, addr, by string) (out []AllowEntry, e AllowEntry, added bool, removed *AllowEntry, err error) {
	out = slices.Clone(list)
	t := now()
	if i := slices.IndexFunc(out, func(x AllowEntry) bool { return name != "" && x.Name == name }); i >= 0 {
		out[i].Addr, out[i].Updated, out[i].By = addr, t, by
		return out, out[i], false, nil, nil
	}
	if i := slices.IndexFunc(out, func(x AllowEntry) bool { return x.Addr == addr }); i >= 0 && name == "" {
		out[i].Updated, out[i].By = t, by
		return out, out[i], false, nil, nil
	}
	if name == "" {
		base := "ip-" + strings.NewReplacer(".", "-", ":", "-").Replace(addr)
		if len(base) > 32 {
			base = base[:32]
		}
		name = strings.TrimRight(base, "-")
		for n := 2; slices.ContainsFunc(out, func(x AllowEntry) bool { return x.Name == name }); n++ {
			name = fmt.Sprintf("ip-%d", n)
		}
	}
	for len(out) >= room && len(out) > 0 {
		oldest := -1
		for i, x := range out {
			if !x.Pinned && (oldest < 0 || x.Updated < out[oldest].Updated) {
				oldest = i
			}
		}
		if oldest < 0 {
			return nil, AllowEntry{}, false, nil, errStatus(http.StatusConflict, fmt.Sprintf("the list is full and all %d entries are pinned - unpin one, or raise the limit in Security › IP allowlist", len(out)))
		}
		r := out[oldest]
		removed = &r
		out = slices.Delete(out, oldest, oldest+1)
	}
	if room <= 0 {
		return nil, AllowEntry{}, false, nil, errStatus(http.StatusConflict, "the shared list already uses every address a server lets in - raise the limit in Security › IP allowlist")
	}
	e = AllowEntry{Name: name, Addr: addr, Note: "added by " + by, Updated: t, By: by}
	return append(out, e), e, true, removed, nil
}

// apiPutAllowSlot and apiAddAllowEntry register an address in the shared list or a server's own -
// for a cron job on a machine whose address changes, with an API token of full access (or the
// browser). A full list makes way by removing its oldest entry that is not pinned (registerEntry).
// They never turn the allowlist on or off, nor choose servers.
func (p *Panel) apiPutAllowSlot(w http.ResponseWriter, r *http.Request, a *Account) error {
	return p.allowRegister(w, r, a, strings.ToLower(r.PathValue("name")), true, 0)
}

func (p *Panel) apiAddAllowEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	return p.allowRegister(w, r, a, "", false, 0)
}

// apiAddServerAllowEntry and apiPutServerAllowSlot do the same for one server's own list, named in
// the path: a specific address on a specific server.
func (p *Panel) apiAddServerAllowEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	sid, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return p.allowRegister(w, r, a, "", false, sid)
}

func (p *Panel) apiPutServerAllowSlot(w http.ResponseWriter, r *http.Request, a *Account) error {
	sid, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return p.allowRegister(w, r, a, strings.ToLower(r.PathValue("name")), true, sid)
}

type allowRemoveOutput struct {
	Name    string `json:"name" doc:"The entry"`
	Removed bool   `json:"removed" doc:"It was removed"`
}

// apiDelAllowEntry and apiDelServerAllowEntry remove one entry by name, from the shared list or a
// server's own. An API token cannot remove a pinned entry (the supervisor's own addresses); a browser
// can.
func (p *Panel) apiDelAllowEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	return p.allowRemove(w, r, a, 0)
}

func (p *Panel) apiDelServerAllowEntry(w http.ResponseWriter, r *http.Request, a *Account) error {
	sid, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return p.allowRemove(w, r, a, sid)
}

func (p *Panel) allowRemove(w http.ResponseWriter, r *http.Request, a *Account, sid int64) error {
	name := strings.ToLower(r.PathValue("name"))
	if !allowNameRE.MatchString(name) {
		return errStatus(http.StatusBadRequest, "that is not an entry's name")
	}
	token := authOf(r).Token
	take := func(list []AllowEntry, where string) ([]AllowEntry, *AllowEntry, error) {
		i := slices.IndexFunc(list, func(e AllowEntry) bool { return e.Name == name })
		if i < 0 {
			return nil, nil, errStatus(http.StatusNotFound, fmt.Sprintf("%s has no allowlist entry called %s", where, name))
		}
		if list[i].Pinned && token {
			return nil, nil, errStatus(http.StatusForbidden, fmt.Sprintf("%s is pinned - unpin or remove it in a signed-in browser", name))
		}
		e := list[i]
		return slices.Delete(slices.Clone(list), i, i+1), &e, nil
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	var gone *AllowEntry
	if sid == 0 {
		l, err := p.loadAllowlist(r.Context())
		if err != nil {
			return err
		}
		if l.Entries, gone, err = take(l.Entries, "the shared list"); err != nil {
			return err
		}
		if err := p.saveAllowlist(l); err != nil {
			return err
		}
		p.event(a.ID, "warn", "allowlist", 0, 0, a.ID, fmt.Sprintf("%s (%s) was removed from the IP allowlist's shared list", gone.Name, gone.Addr), nil)
		p.touchAll()
	} else {
		s, err := p.ownServer(r.Context(), a, sid)
		if err != nil {
			return err
		}
		if err := ownerOnly(s, "its IP allowlist"); err != nil {
			return err
		}
		if s.Allowlist == nil {
			return errStatus(http.StatusNotFound, fmt.Sprintf("%s has no allowlist entry called %s", s.Name, name))
		}
		sa := *s.Allowlist
		if sa.Entries, gone, err = take(sa.Entries, s.Name); err != nil {
			return err
		}
		b, _ := json.Marshal(sa)
		if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, string(b), s.ID); err != nil {
			return err
		}
		p.event(s.AccountID, "warn", "allowlist", s.ID, 0, a.ID, fmt.Sprintf("%s (%s) was removed from %s's own IP allowlist", gone.Name, gone.Addr, s.Name), nil)
		p.touchServers(s.ID)
	}
	writeJSON(w, http.StatusOK, allowRemoveOutput{Name: name, Removed: true})
	return nil
}

func (p *Panel) allowRegister(w http.ResponseWriter, r *http.Request, a *Account, name string, named bool, pathServer int64) error {
	var in allowSlotInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if pathServer > 0 {
		in.ServerID = pathServer
	}
	if !named {
		name = strings.ToLower(strings.TrimSpace(in.Name))
	}
	if (named || name != "") && !allowNameRE.MatchString(name) {
		return errStatus(http.StatusBadRequest, "that is not a usable name - lower-case letters, digits, - and _ (up to 32)")
	}
	raw := strings.TrimSpace(in.IP)
	if raw == "" || strings.EqualFold(raw, "auto") {
		raw = p.clientIP(r)
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil || !publicAddr(ip) {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("%s is not a public IP address - an entry takes the public address of the machine that connects", raw))
	}
	addr := ip.Unmap().String()
	by := a.Username
	if authOf(r).Token {
		by = "API token"
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	shared, err := p.loadAllowlist(r.Context())
	if err != nil {
		return err
	}
	var (
		e       AllowEntry
		added   bool
		removed *AllowEntry
		old     = map[string]string{}
		where   = "the shared list"
		sid     int64
		account = a.ID
	)
	if in.ServerID == 0 {
		// room: what the chosen server with the most entries of its own leaves the shared list
		own := 0
		if servers, err := p.serversOf(r.Context(), a.ID); err == nil {
			for _, s := range servers {
				if s.Allowlist != nil && s.Allowlist.On && len(s.Allowlist.Entries) > own {
					own = len(s.Allowlist.Entries)
				}
			}
		}
		for _, x := range shared.Entries {
			old[x.Name] = x.Addr
		}
		var list []AllowEntry
		if list, e, added, removed, err = registerEntry(shared.Entries, shared.limit()-own, name, addr, by); err != nil {
			return err
		}
		shared.Entries = list
		if err := p.saveAllowlist(shared); err != nil {
			return err
		}
	} else {
		s, err := p.ownServer(r.Context(), a, in.ServerID)
		if err != nil {
			return err
		}
		if err := ownerOnly(s, "its IP allowlist"); err != nil {
			return err
		}
		sa := ServerAllow{Entries: []AllowEntry{}, TCP: []int{}, UDP: []int{}}
		if s.Allowlist != nil {
			sa = *s.Allowlist
		}
		for _, x := range sa.Entries {
			old[x.Name] = x.Addr
		}
		if sa.Entries, e, added, removed, err = registerEntry(sa.Entries, shared.limit()-len(shared.Entries), name, addr, by); err != nil {
			return err
		}
		b, _ := json.Marshal(sa)
		if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, string(b), s.ID); err != nil {
			return err
		}
		where, sid, account = s.Name+"'s own list", s.ID, s.AccountID
	}
	changed := added || old[e.Name] != e.Addr
	if changed {
		msg := fmt.Sprintf("The IP allowlist's entry %s moved from %s to %s in %s (%s)", e.Name, old[e.Name], e.Addr, where, by)
		if added {
			msg = fmt.Sprintf("%s was added to %s of the IP allowlist as %s (%s)", e.Addr, where, e.Name, by)
		}
		if removed != nil {
			msg += fmt.Sprintf(" - the list was full, so its oldest entry, %s (%s), was removed", removed.Name, removed.Addr)
		}
		p.event(account, "info", "allowlist", sid, 0, a.ID, msg, nil)
		if sid == 0 {
			p.touchAll()
		} else {
			p.touchServers(sid)
		}
	}
	out := allowSlotOutput{Name: e.Name, Addr: e.Addr, Changed: changed, Added: added}
	if removed != nil {
		out.Removed = removed.Name + " (" + removed.Addr + ")"
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// allowlistJob turns the allowlist off on servers whose trial was not kept (the agents drop it on their
// own too, at the same time).
func (p *Panel) allowlistJob(ctx context.Context) {
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	servers, err := p.serversOf(ctx, 0)
	if err != nil {
		return
	}
	for _, s := range servers {
		sa := s.Allowlist
		if sa == nil || !sa.On || sa.Until == 0 || now() < sa.Until {
			continue
		}
		next := *sa
		next.On, next.Until = false, 0
		b, _ := json.Marshal(next)
		if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, string(b), s.ID); err != nil {
			continue
		}
		p.event(s.AccountID, "warn", "allowlist", s.ID, 0, 0, fmt.Sprintf("The IP allowlist's 10-minute trial on %s ended without being kept: it is off there, its own ports open again", s.Name), nil)
		p.touchServers(s.ID)
	}
}

func allowPorts(in []int, what string) ([]int, error) {
	if len(in) > allowMaxPorts {
		return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("keep up to %d %s ports open", allowMaxPorts, what))
	}
	out := []int{}
	for _, p := range in {
		if p < 1 || p > 65535 {
			return nil, errStatus(http.StatusBadRequest, fmt.Sprintf("%d is not a %s port (1 to 65535)", p, what))
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

func allowSummary(entries []AllowEntry) string {
	if len(entries) == 0 {
		return "nothing of its own"
	}
	var parts []string
	for _, e := range entries {
		parts = append(parts, e.Name+" ("+e.Addr+")")
	}
	return strings.Join(parts, ", ")
}

func portSummary(tcp, udp []int) string {
	var parts []string
	for _, p := range tcp {
		parts = append(parts, fmt.Sprintf("TCP %d", p))
	}
	for _, p := range udp {
		parts = append(parts, fmt.Sprintf("UDP %d", p))
	}
	return strings.Join(parts, ", ")
}
