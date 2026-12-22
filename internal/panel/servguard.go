package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"meridian/internal/proto"
)

// A server's security mode: what its agent does by itself to keep the server safe, once the
// supervisor turned it on - in a signed-in browser, after a confirmation that says what it does,
// never from an API token, an assistant or the bot - and until they turn it off:
//
//   - ssh_ban: addresses that keep failing to sign in over SSH are blocked from SSH for a while (as
//     fail2ban does) - never a private address, one that signed in lately, or a trusted one;
//   - keys_only: SSH takes keys only, once an account that may sign in has a key;
//   - stop_miners: a known crypto-miner the health check sees at work (it uses the processor, or is
//     connected to a mining pool) is stopped - never one the supervisor marked expected;
//   - harden: the kernel's settings stay on the safe side;
//   - updates: the system installs its security updates by itself.
//
// Beside it stands what the server's health check tells of (watch_off: what it does not) - every watch of
// proto.Watches unless the supervisor turned one off.
//
// A server added to the panel starts with what the supervisor chose for new servers (newGuard) - every part
// but stop_miners, and every watch, unless they chose otherwise, by the owner's decision - in force once its agent connects. Turned off
// on a server, a part stays off there.
//
// The agent says what it does (guard_now on the server) and puts each block and each stop in the
// timeline. The panel's own addresses and the one the supervisor turned it on from are trusted.

const needGuard = "the security mode needs agent 1.4 or later on this server - upgrade its agent first (nobody is disconnected by that)"

const needGuardMore = "that needs agent 1.7.5 or later on this server - upgrade its agent first (nobody is disconnected by that)"

// guardFor is the security mode for a server's state: nil while it is off, for a server shared with
// this panel (its host is its owner's), or for an agent too old for it.
func (p *Panel) guardFor(ctx context.Context, srv *Server) *proto.Guard {
	g := srv.Guard
	caps := srv.caps()
	if g == nil || srv.Guest || !caps.Guard {
		return nil
	}
	parts := g.parts()
	if !caps.GuardMore { // an agent before 1.7.5 knows the first three
		parts.Harden, parts.Updates = false, false
	}
	if parts == (guardParts{}) {
		return nil
	}
	out := &proto.Guard{SSHBan: parts.SSHBan, KeysOnly: parts.KeysOnly, StopMiners: parts.StopMiners,
		Harden: parts.Harden, Updates: parts.Updates}
	if parts.StopMiners {
		out.Expected = p.expectedMiners(ctx, srv)
	}
	trusted := append([]string{}, g.Trusted...)
	pa := p.panelAddr(ctx, false)
	trusted = append(append(trusted, pa.IPv4...), pa.IPv6...)
	for _, t := range trusted {
		if a, err := netip.ParseAddr(t); err == nil && !slices.Contains(out.Trusted, a.Unmap().String()) {
			out.Trusted = append(out.Trusted, a.Unmap().String())
		}
	}
	return out
}

// guardParts are the parts of the security mode, as the API takes them.
type guardParts struct {
	SSHBan     bool `json:"ssh_ban" doc:"Block addresses that keep failing to sign in over SSH, for a while (as fail2ban does)"`
	KeysOnly   bool `json:"keys_only" doc:"SSH takes keys only, once an account that may sign in has a key and a key was used to sign in lately (the agent checks both first)"`
	StopMiners bool `json:"stop_miners" doc:"Stop a known crypto-miner once the health check sees it at work (using the processor, or connected to a mining pool); never one marked expected"`
	Harden     bool `json:"harden" doc:"Keep the kernel's settings on the safe side, live; what they were comes back when this is turned off (agent 1.7.5)"`
	Updates    bool `json:"updates" doc:"Have Debian's or Ubuntu's unattended-upgrades install security updates every day (it is installed where it is missing); the server is never restarted by it (agent 1.7.5)"`
}

func (g *GuardSettings) parts() guardParts {
	if g == nil {
		return guardParts{}
	}
	return guardParts{g.SSHBan, g.KeysOnly, g.StopMiners, g.Harden, g.Updates}
}

func (x guardParts) settings() *GuardSettings {
	return &GuardSettings{SSHBan: x.SSHBan, KeysOnly: x.KeysOnly, StopMiners: x.StopMiners,
		Harden: x.Harden, Updates: x.Updates, At: now(), Trusted: []string{}}
}

// words says which parts are on.
func (x guardParts) words() string {
	var parts []string
	for _, w := range []struct {
		on   bool
		what string
	}{{x.SSHBan, "blocking addresses that keep guessing SSH passwords"}, {x.KeysOnly, "SSH by keys only"}, {x.StopMiners, "stopping crypto-miners"},
		{x.Harden, "safe kernel settings"}, {x.Updates, "installing security updates"}} {
		if w.on {
			parts = append(parts, w.what)
		}
	}
	return strings.Join(parts, ", ")
}

// cleanWatches keeps the names of real watches, once each and in their usual order.
func cleanWatches(names []string) []string {
	out := []string{}
	for _, w := range proto.Watches {
		if slices.Contains(names, w) {
			out = append(out, w)
		}
	}
	return out
}

// checkWatches refuses a name that is none: a watch the supervisor thinks is off would go on telling.
func checkWatches(names []string) ([]string, error) {
	for _, n := range names {
		if !slices.Contains(proto.Watches, n) {
			return nil, errStatus(http.StatusBadRequest, "watch_off takes "+strings.Join(proto.Watches, ", "))
		}
	}
	return cleanWatches(names), nil
}

// watchOffFor is what a server's health check is told to keep to itself.
func watchOffFor(srv *Server) []string {
	if srv.Guest || !srv.caps().GuardMore || len(srv.WatchOff) == 0 {
		return nil
	}
	return srv.WatchOff
}

// newGuardKey is the setting that keeps what new servers start with (Security > Protection).
const newGuardKey = "guard_new"

// NewGuard is what a server added to the panel starts with, once its agent connects. Stopping programs is
// left for the supervisor to choose: everything else is on unless they turned it off.
type NewGuard struct {
	guardParts
	WatchOff []string `json:"watch_off" doc:"What new servers' health checks do not tell of (empty: they tell of everything)"`
	At       int64    `json:"at" doc:"When it was last changed (0: never)"`
	By       string   `json:"by" doc:"Who did"`
}

type newGuardInput struct {
	guardParts
	WatchOff *[]string `json:"watch_off" doc:"What new servers' health checks do not tell of; left out = as it is"`
	Confirm  bool      `json:"confirm" doc:"Must be true: the supervisor saw what new servers will do by themselves"`
}

func (p *Panel) newGuard() NewGuard {
	g := NewGuard{guardParts: guardParts{SSHBan: true, KeysOnly: true, Harden: true, Updates: true}}
	if raw, ok := p.getSetting(newGuardKey); ok {
		var kept NewGuard
		if json.Unmarshal([]byte(raw), &kept) == nil {
			g = kept
		}
	}
	g.WatchOff = cleanWatches(g.WatchOff)
	return g
}

func (p *Panel) apiNewGuard(w http.ResponseWriter, _ *http.Request, _ *Account) error {
	writeJSON(w, http.StatusOK, p.newGuard())
	return nil
}

// apiPutNewGuard chooses what new servers start with - from a signed-in browser only (sessionOnly),
// after a confirmation. Servers already here are left as they are.
func (p *Panel) apiPutNewGuard(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in newGuardInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm what new servers do by themselves first (confirm: true)")
	}
	g := NewGuard{guardParts: in.guardParts, WatchOff: p.newGuard().WatchOff, At: now(), By: a.Username}
	if in.WatchOff != nil {
		off, err := checkWatches(*in.WatchOff)
		if err != nil {
			return err
		}
		g.WatchOff = off
	}
	b, _ := json.Marshal(g)
	if _, err := p.db.Exec1(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		newGuardKey, string(b)); err != nil {
		return err
	}
	p.event(a.ID, "warn", "guard", 0, 0, a.ID, fmt.Sprintf("%s chose what new servers start with: %s%s", a.Username,
		nz(in.words(), "no security mode"), offWords(g.WatchOff)), nil)
	writeJSON(w, http.StatusOK, g)
	return nil
}

// offWords says what a health check does not tell of, for the timeline.
func offWords(off []string) string {
	if len(off) == 0 {
		return ""
	}
	return "; not told of: " + strings.ReplaceAll(strings.Join(off, ", "), "_", " ")
}

// firstGuard is the security mode a new server starts with, as stored ("": none), and what its health
// check does not tell of: what the supervisor chose for new servers. The address a browser adds it from is
// trusted, as when it is turned on by hand.
func (p *Panel) firstGuard(r *http.Request) (guard, watchOff string) {
	d := p.newGuard()
	watchOff = strings.Join(d.WatchOff, ",")
	if d.guardParts == (guardParts{}) {
		return "", watchOff
	}
	g := d.settings()
	if ip, err := netip.ParseAddr(p.clientIP(r)); err == nil && publicAddr(ip) && !authOf(r).Token {
		g.Trusted = append(g.Trusted, ip.Unmap().String())
	}
	b, _ := json.Marshal(g)
	return string(b), watchOff
}

// expectedMiners are the keys of the findings marked expected, on this server or on every one, that the
// security mode would otherwise stop.
func (p *Panel) expectedMiners(ctx context.Context, srv *Server) []string {
	rows, err := p.db.QueryContext(ctx, `SELECT key FROM risks WHERE server_id = ? AND status = 'expected' AND kind = ?
		UNION SELECT key FROM risk_rules WHERE account_id = ? AND (key LIKE 'miner:%' OR key LIKE 'pool:%')
		ORDER BY key LIMIT 500`, srv.ID, proto.FindMiner, srv.AccountID)
	if err != nil {
		logErr("expected programs", err)
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil {
			out = append(out, k)
		}
	}
	logErr("expected programs", rows.Err())
	return out
}

type guardInput struct {
	guardParts
	WatchOff *[]string `json:"watch_off" doc:"What the server's health check does not tell of (empty: everything is told); left out = as it is (agent 1.7.5)"`
	Confirm  bool      `json:"confirm" doc:"Must be true: the supervisor saw what the security mode does"`
}

type guardOutput struct {
	Guard    *GuardSettings `json:"guard" doc:"The security mode now (null: off)"`
	WatchOff []string       `json:"watch_off" doc:"What the health check does not tell of"`
}

// guardOf is the security mode with these parts for a server, turned on by the request's supervisor, whose
// address is trusted from now on.
func (p *Panel) guardOf(r *http.Request, a *Account, s *Server, parts guardParts) *GuardSettings {
	next := parts.settings()
	next.By = a.Username
	if s.Guard != nil {
		next.Trusted = append(next.Trusted, s.Guard.Trusted...)
	}
	if ip, err := netip.ParseAddr(p.clientIP(r)); err == nil && publicAddr(ip) && !slices.Contains(next.Trusted, ip.Unmap().String()) {
		next.Trusted = append(next.Trusted, ip.Unmap().String())
		if len(next.Trusted) > 8 {
			next.Trusted = next.Trusted[len(next.Trusted)-8:]
		}
	}
	return next
}

// apiPutGuard turns a server's security mode on, changes it or turns it off (every part false), and
// chooses what its health check tells of - from a signed-in browser only (routes.go: sessionOnly), after a
// confirmation.
func (p *Panel) apiPutGuard(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in guardInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the security mode first (confirm: true)")
	}
	if s.Guest {
		return ownerOnly(s, "the security mode")
	}
	on := in.guardParts != guardParts{}
	if on && !s.caps().Guard {
		return errStatus(http.StatusBadRequest, needGuard)
	}
	off := s.WatchOff
	if in.WatchOff != nil {
		if off, err = checkWatches(*in.WatchOff); err != nil {
			return err
		}
	}
	// what an older agent cannot do is not taken as if it did
	was := s.Guard.parts()
	if x := in.guardParts; !s.caps().GuardMore && (x.Harden && !was.Harden || x.Updates && !was.Updates ||
		!slices.Equal(off, s.WatchOff)) {
		return errStatus(http.StatusBadRequest, needGuardMore)
	}
	var next *GuardSettings
	raw := ""
	if on {
		next = p.guardOf(r, a, s, in.guardParts)
		b, _ := json.Marshal(next)
		raw = string(b)
	}
	if _, err := p.db.Exec1(`UPDATE servers SET guard = ?, watch_off = ? WHERE id = ?`, raw, strings.Join(off, ","), s.ID); err != nil {
		return err
	}
	msg := fmt.Sprintf("%s turned the security mode off on %s", a.Username, s.Name)
	switch {
	case on:
		msg = fmt.Sprintf("%s turned the security mode on for %s: %s", a.Username, s.Name, in.words())
	case was == guardParts{}:
		msg = fmt.Sprintf("%s chose what the health check on %s tells of", a.Username, s.Name)
	}
	msg += offWords(off)
	p.event(s.AccountID, "warn", "guard", s.ID, 0, a.ID, msg, nil)
	p.touchServers(s.ID)
	writeJSON(w, http.StatusOK, guardOutput{Guard: next, WatchOff: off})
	return nil
}
