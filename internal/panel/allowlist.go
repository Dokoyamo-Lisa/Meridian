package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"meridian/internal/proto"
)

// The IP allowlist: new connections to the servers' own ports - SSH and whatever else runs on them
// besides Rosélune - come only from the addresses listed, so to everyone else those ports look
// closed. What Rosélune serves (protocols, WireGuard, forwards, relays, Let's Encrypt's check) stays
// open to users everywhere, and each server can keep more ports open to everyone besides.
//
//   - One list applies to every server (Settings › Security); each server adds entries of its own, can
//     keep ports open, or can be left out (its page).
//   - Turning it on, changing what it allows and turning it off need a signed-in browser and a
//     confirmation - never an API token, an assistant or the bot - and the panel refuses a list
//     that leaves out the address the supervisor is using.
//   - Turning it on starts a 10-minute trial: the agents drop it by themselves when it ends, even
//     without the panel, unless the supervisor keeps it (after checking they can still sign in).
//   - Each entry has a name. An API token with full access may move a named entry to a new address -
//     its caller's, for a cron job on a machine whose address changes - but never add, remove or turn
//     anything on or off.
//
// The agents (1.5.4 and later) apply it in their nftables table (agent/nft/allow.go). The panel's own
// addresses are always allowed.

const (
	needAllow     = "the IP allowlist needs agent 1.5.4 or later on this server - upgrade its agent first (nobody is disconnected by that)"
	allowTrial    = 10 * 60 // seconds a new allowlist runs before it ends by itself, unless kept
	allowMaxList  = 30      // entries any one list takes (Allowlist.Max is the supervisor's own limit)
	allowMinMax   = 5       // the smallest and the default limit of addresses per server
	allowMaxPorts = 32      // ports a server keeps open to everyone, of each kind
)

var allowNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// AllowEntry is one address or network the allowlist lets in.
type AllowEntry struct {
	Name    string `json:"name" doc:"Its name: lower-case letters, digits, - and _ (up to 32). An API token can move it to a new address by this name"`
	Addr    string `json:"addr" doc:"An IP address, or a network (CIDR: at least /8 for IPv4, /16 for IPv6)"`
	Note    string `json:"note" doc:"What it is, for you (up to 200 characters)"`
	Updated int64  `json:"updated" doc:"When its address last changed (set by the panel)"`
	By      string `json:"by" doc:"Who changed it: a username, or \"API token\" (set by the panel)"`
}

// Allowlist is the shared list and whether the allowlist is on (stored as settings key "allowlist").
type Allowlist struct {
	On      bool         `json:"on" doc:"The allowlist is on"`
	Until   int64        `json:"until" doc:"While on trial: when it ends by itself unless kept (Unix seconds; 0 = kept)"`
	Entries []AllowEntry `json:"entries" doc:"The addresses every server lets in"`
	Max     int          `json:"max" doc:"The most addresses a server lets in - the shared list and its own together, the panel's own not counted: 5 (the default) to 30"`
	At      int64        `json:"at" doc:"When it was turned on or last changed"`
	By      string       `json:"by" doc:"Who did"`
}

// ServerAllow is what one server adds to the allowlist (servers.allowlist).
type ServerAllow struct {
	Skip    bool         `json:"skip" doc:"Leave this server out: its ports stay as they are"`
	Entries []AllowEntry `json:"entries" doc:"Addresses this server lets in besides the shared list"`
	TCP     []int        `json:"tcp" doc:"TCP ports open to everyone on this server besides Rosélune's own (a website, the panel on its own server)"`
	UDP     []int        `json:"udp" doc:"UDP ports open to everyone besides Rosélune's own"`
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

// allowFor is the allowlist for a server's state: nil while it is off or its trial is over, for a
// server left out, shared with this panel (its host is its owner's), or whose agent is too old.
func (p *Panel) allowFor(ctx context.Context, srv *Server) *proto.HostAllow {
	if srv.Guest || !srv.caps().HostAllow || (srv.Allowlist != nil && srv.Allowlist.Skip) {
		return nil
	}
	l, err := p.loadAllowlist(ctx)
	if err != nil || !l.On || (l.Until > 0 && now() >= l.Until) {
		return nil
	}
	out := &proto.HostAllow{Until: l.Until}
	add := func(s string) {
		if !slices.Contains(out.Addrs, s) && len(out.Addrs) < proto.HostAllowMax {
			out.Addrs = append(out.Addrs, s)
		}
	}
	pa := p.panelAddr(ctx, false) // the panel's own addresses are always let in
	for _, s := range append(append([]string{}, pa.IPv4...), pa.IPv6...) {
		if a, err := netip.ParseAddr(s); err == nil {
			add(a.Unmap().String())
		}
	}
	for _, e := range l.Entries {
		add(e.Addr)
	}
	if sa := srv.Allowlist; sa != nil {
		for _, e := range sa.Entries {
			add(e.Addr)
		}
		out.TCP, out.UDP = slices.Clone(sa.TCP), slices.Clone(sa.UDP)
	}
	if len(out.Addrs) == 0 {
		return nil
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
		ne := AllowEntry{Name: name, Addr: addr, Note: cleanNote(e.Note, 200), Updated: now(), By: by}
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
// limit with its own entries - the shared list alone first, then each server that is not left out.
func (p *Panel) allowFits(ctx context.Context, a *Account, shared []AllowEntry, max int) error {
	if len(shared) > max {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("the shared list has %d addresses and the limit is %d per server - remove some, or raise the limit (up to %d)", len(shared), max, allowMaxList))
	}
	servers, err := p.serversOf(ctx, a.ID)
	if err != nil {
		return err
	}
	for _, s := range servers {
		if s.Allowlist == nil || s.Allowlist.Skip {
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

type allowlistOutput struct {
	Allowlist Allowlist `json:"allowlist" doc:"The shared allowlist and whether it is on"`
	You       string    `json:"you" doc:"The address this request came from, as the panel sees it"`
	Servers   int       `json:"servers" doc:"How many servers apply it while it is on (agent 1.5.4 or later, not left out, not shared with you)"`
	Waiting   []string  `json:"waiting" doc:"Servers it does not reach because their agent is older than 1.5.4"`
}

func (p *Panel) allowlistOut(ctx context.Context, r *http.Request, a *Account, l Allowlist) (allowlistOutput, error) {
	out := allowlistOutput{Allowlist: l, You: p.clientIP(r), Waiting: []string{}}
	servers, err := p.serversOf(ctx, a.ID)
	if err != nil {
		return out, err
	}
	for _, s := range servers {
		if s.Guest || (s.Allowlist != nil && s.Allowlist.Skip) {
			continue
		}
		if s.caps().HostAllow {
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
	On      bool         `json:"on" doc:"Turn it on (a 10-minute trial first, see POST /api/allowlist/keep) or keep it on; false turns it off"`
	Entries []AllowEntry `json:"entries" doc:"The addresses every server lets in (name, addr, note)"`
	Max     int          `json:"max" doc:"The most addresses a server lets in, the shared list and its own together: 5 to 30 (0 = keep the current limit, 5 at first)"`
	Confirm bool         `json:"confirm" doc:"Must be true: the supervisor saw what the allowlist does"`
}

// apiPutAllowlist turns the allowlist on, changes its shared list or turns it off - from a signed-in
// browser only (routes.go: sessionOnly), after a confirmation.
func (p *Panel) apiPutAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in allowlistInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the allowlist first (confirm: true)")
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
	if in.On {
		if len(entries) == 0 {
			return errStatus(http.StatusBadRequest, "add at least one address before turning the allowlist on - the one you are using now, for a start")
		}
		if err := p.keepsYouIn(r, entries); err != nil {
			return err
		}
	}
	next := Allowlist{On: in.On, Entries: entries, Max: max, At: now(), By: a.Username}
	switch {
	case in.On && !l.On:
		next.Until = now() + allowTrial // a new allowlist is a trial first
	case in.On:
		next.Until = l.Until
	}
	if next.Until > 0 && now() >= next.Until {
		next.Until = now() + allowTrial
	}
	if err := p.saveAllowlist(next); err != nil {
		return err
	}
	var msg string
	switch {
	case in.On && !l.On:
		msg = fmt.Sprintf("%s turned the IP allowlist on for a 10-minute trial: the servers' own ports (SSH and the like) let in only %s", a.Username, allowSummary(entries))
	case in.On:
		msg = fmt.Sprintf("%s changed the IP allowlist: %s", a.Username, allowSummary(entries))
	case l.On:
		msg = fmt.Sprintf("%s turned the IP allowlist off: the servers' own ports are open again", a.Username)
	default:
		msg = fmt.Sprintf("%s changed the IP allowlist (off): %s", a.Username, allowSummary(entries))
	}
	if max != l.limit() {
		msg += fmt.Sprintf(" - each server lets in at most %d addresses now (was %d)", max, l.limit())
	}
	p.event(a.ID, "warn", "allowlist", 0, 0, a.ID, msg, nil)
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

// apiKeepAllowlist ends the trial: the allowlist stays on until it is turned off (browser only).
func (p *Panel) apiKeepAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in allowKeepInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm first that you can still reach your servers (confirm: true)")
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	l, err := p.loadAllowlist(r.Context())
	if err != nil {
		return err
	}
	if !l.On || (l.Until > 0 && now() >= l.Until) {
		return errStatus(http.StatusConflict, "the allowlist is off - turn it on again first")
	}
	if l.Until > 0 {
		l.Until, l.At, l.By = 0, now(), a.Username
		if err := p.saveAllowlist(l); err != nil {
			return err
		}
		p.event(a.ID, "info", "allowlist", 0, 0, a.ID, a.Username+" kept the IP allowlist on after its trial", nil)
		p.touchAll()
	}
	out, err := p.allowlistOut(r.Context(), r, a, l)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type serverAllowInput struct {
	Skip    bool         `json:"skip" doc:"Leave this server out"`
	Entries []AllowEntry `json:"entries" doc:"Addresses this server lets in besides the shared list (name, addr, note)"`
	TCP     []int        `json:"tcp" doc:"TCP ports open to everyone besides Rosélune's own"`
	UDP     []int        `json:"udp" doc:"UDP ports open to everyone besides Rosélune's own"`
	Confirm bool         `json:"confirm" doc:"Must be true: the supervisor saw what changes"`
}

type serverAllowOutput struct {
	Allowlist *ServerAllow `json:"allowlist" doc:"What this server adds to the allowlist (null: nothing)"`
}

// apiPutServerAllowlist sets what one server adds to the allowlist (browser only).
func (p *Panel) apiPutServerAllowlist(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	s, err := p.ownServer(r.Context(), a, id)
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
	if s.Allowlist != nil {
		old = s.Allowlist.Entries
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
	var next *ServerAllow
	raw := ""
	if in.Skip || len(entries) > 0 || len(tcp) > 0 || len(udp) > 0 {
		next = &ServerAllow{Skip: in.Skip, Entries: entries, TCP: tcp, UDP: udp}
		b, _ := json.Marshal(next)
		raw = string(b)
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	shared, err := p.loadAllowlist(r.Context())
	if err != nil {
		return err
	}
	if n, max := len(shared.Entries)+len(entries), shared.limit(); !in.Skip && n > max {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("%s would let in %d addresses with the shared list's %d - the limit is %d per server: remove some, or raise the limit in Settings › Security (up to %d)",
			s.Name, n, len(shared.Entries), max, allowMaxList))
	}
	if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, raw, s.ID); err != nil {
		return err
	}
	msg := fmt.Sprintf("%s changed what %s adds to the IP allowlist", a.Username, s.Name)
	switch {
	case in.Skip:
		msg = fmt.Sprintf("%s left %s out of the IP allowlist: its ports stay as they are", a.Username, s.Name)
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

type allowSlotInput struct {
	IP       string `json:"ip" doc:"The new address: an IP address, or \"auto\" (the default) for the one this request comes from"`
	ServerID int64  `json:"server_id" doc:"The server whose own entry this is; 0 (the default) = the shared list"`
}

type allowSlotOutput struct {
	Name    string `json:"name" doc:"The entry"`
	Addr    string `json:"addr" doc:"Its address now"`
	Changed bool   `json:"changed" doc:"The address was different before"`
}

// apiPutAllowSlot moves one named entry to a new address - for a cron job on a machine whose address
// changes, with an API token of full access. It never adds or removes entries, and never turns the
// allowlist on or off.
func (p *Panel) apiPutAllowSlot(w http.ResponseWriter, r *http.Request, a *Account) error {
	name := strings.ToLower(r.PathValue("name"))
	if !allowNameRE.MatchString(name) {
		return errStatus(http.StatusBadRequest, "that is not an entry's name")
	}
	var in allowSlotInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	raw := strings.TrimSpace(in.IP)
	if raw == "" || strings.EqualFold(raw, "auto") {
		raw = p.clientIP(r)
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil || !publicAddr(ip) {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("%s is not a public IP address - an entry moves to the public address of the machine that connects", raw))
	}
	addr := ip.Unmap().String()
	by := a.Username
	if authOf(r).Token {
		by = "API token"
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	var old string
	if in.ServerID == 0 {
		l, err := p.loadAllowlist(r.Context())
		if err != nil {
			return err
		}
		i := slices.IndexFunc(l.Entries, func(e AllowEntry) bool { return e.Name == name })
		if i < 0 {
			return errStatus(http.StatusNotFound, fmt.Sprintf("the shared allowlist has no entry called %s - add it in Settings › Security first", name))
		}
		old = l.Entries[i].Addr
		if old != addr {
			l.Entries[i].Addr, l.Entries[i].Updated, l.Entries[i].By = addr, now(), by
			if err := p.saveAllowlist(l); err != nil {
				return err
			}
			p.event(a.ID, "info", "allowlist", 0, 0, a.ID, fmt.Sprintf("The IP allowlist's entry %s moved from %s to %s (%s)", name, old, addr, by), nil)
			p.touchAll()
		}
	} else {
		s, err := p.ownServer(r.Context(), a, in.ServerID)
		if err != nil {
			return err
		}
		if s.Allowlist == nil || !slices.ContainsFunc(s.Allowlist.Entries, func(e AllowEntry) bool { return e.Name == name }) {
			return errStatus(http.StatusNotFound, fmt.Sprintf("%s has no allowlist entry called %s - add it on its page first", s.Name, name))
		}
		sa := *s.Allowlist
		sa.Entries = slices.Clone(sa.Entries)
		i := slices.IndexFunc(sa.Entries, func(e AllowEntry) bool { return e.Name == name })
		old = sa.Entries[i].Addr
		if old != addr {
			sa.Entries[i].Addr, sa.Entries[i].Updated, sa.Entries[i].By = addr, now(), by
			b, _ := json.Marshal(sa)
			if _, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, string(b), s.ID); err != nil {
				return err
			}
			p.event(s.AccountID, "info", "allowlist", s.ID, 0, a.ID, fmt.Sprintf("The IP allowlist's entry %s on %s moved from %s to %s (%s)", name, s.Name, old, addr, by), nil)
			p.touchServers(s.ID)
		}
	}
	writeJSON(w, http.StatusOK, allowSlotOutput{Name: name, Addr: addr, Changed: old != addr})
	return nil
}

// allowlistJob ends a trial that was not kept (the agents end it on their own too, at the same time).
func (p *Panel) allowlistJob(ctx context.Context) {
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	l, err := p.loadAllowlist(ctx)
	if err != nil || !l.On || l.Until == 0 || now() < l.Until {
		return
	}
	l.On, l.Until, l.At, l.By = false, 0, now(), "trial ended"
	if err := p.saveAllowlist(l); err != nil {
		return
	}
	p.event(0, "warn", "allowlist", 0, 0, 0, "The IP allowlist's 10-minute trial ended without being kept: it is off, and the servers' own ports are open again", nil)
	p.touchAll()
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
