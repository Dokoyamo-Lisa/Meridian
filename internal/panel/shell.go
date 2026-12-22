package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"meridian/internal/proto"
)

// Turtle shell: a server's own ports - SSH and whatever else runs on it besides Rosélune - take new
// connections only from the supervisor's other servers (and the panel). To everyone else, the supervisor's
// own computer included, they look closed: signing in goes over another server, or through the panel's
// console, which the agent opens from inside. What the server does for users - its protocols, WireGuard,
// forwards, relays - is never touched, and nor is Let's Encrypt's check.
//
// It is the IP allowlist (allowlist.go) with the servers' addresses in place of a list somebody keeps: the
// agent applies it the same way (1.5.5 and later), and while it is on, the list and the server's own entries
// wait. Ports the supervisor keeps open to everyone there stay open. The addresses follow the servers
// (shellJob). Turning it on starts a 10-minute trial, and at least one connected server stays outside, so
// that there is always a way in. Only from a signed-in browser, after a confirmation.

// shellOn: the server is in its shell now.
func (sa *ServerAllow) shellOn() bool { return sa != nil && sa.Shell && !trialOver(sa.ShellUntil) }

// allowOn: the server's own ports let in only some addresses now, by the shell or the IP allowlist.
func (sa *ServerAllow) allowOn() bool {
	return sa.shellOn() || sa != nil && sa.On && !trialOver(sa.Until)
}

// linked: a server of the supervisor's own that its agent has connected - one the shell lets in.
func linked(s *Server) bool { return !s.Guest && s.FirstSeenAt > 0 && len(publicAddrsOf(s, nil)) > 0 }

// shellAddrs are the addresses the shell of a server lets in besides the panel's: every other server's, those
// outside a shell first (a way in for the supervisor), then those online.
func (p *Panel) shellAddrs(ctx context.Context, srv *Server) []string {
	servers, err := p.serversOf(ctx, srv.AccountID)
	if err != nil {
		return nil
	}
	rank := func(s *Server) int {
		n := 0
		if s.Allowlist.shellOn() {
			n += 2
		}
		if !s.Online {
			n++
		}
		return n
	}
	slices.SortStableFunc(servers, func(a, b *Server) int { return rank(a) - rank(b) })
	var out []string
	for _, s := range servers {
		if s.ID == srv.ID || !linked(s) {
			continue
		}
		for _, x := range publicAddrsOf(s, nil) {
			if !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	return out
}

type shellInput struct {
	On      bool `json:"on" doc:"Put the server in its shell - a 10-minute trial first (POST /api/servers/{id}/shell/keep keeps it); false takes it out"`
	Confirm bool `json:"confirm" doc:"Must be true: the supervisor saw what changes"`
}

type shellOutput struct {
	Shell bool     `json:"shell" doc:"The server is in its shell"`
	Until int64    `json:"until" doc:"While on trial: when it leaves the shell by itself unless kept (Unix seconds; 0 = kept, or off)"`
	Ways  []string `json:"ways" doc:"The servers outside a shell, which the supervisor can sign in over"`
}

// waysIn are the names of the servers one can get to a shelled server from: connected, and in no shell.
func waysIn(servers []*Server, but int64) []string {
	out := []string{}
	for _, s := range servers {
		if s.ID != but && linked(s) && s.Online && !s.Allowlist.shellOn() {
			out = append(out, s.Name)
		}
	}
	return out
}

func (p *Panel) saveAllow(s *Server, sa ServerAllow) error {
	raw := ""
	if sa.On || sa.Users || sa.Shell || len(sa.Entries)+len(sa.TCP)+len(sa.UDP) > 0 {
		b, _ := json.Marshal(sa)
		raw = string(b)
	}
	_, err := p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, raw, s.ID)
	return err
}

// apiPutShell puts a server in its shell or takes it out (sessionOnly).
func (p *Panel) apiPutShell(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in shellInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the change first (confirm: true)")
	}
	if err := ownerOnly(s, "its turtle shell"); err != nil {
		return err
	}
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	if s, err = p.serverByID(r.Context(), s.ID); err != nil { // as it is now that nobody else changes it
		return err
	}
	servers, err := p.serversOf(r.Context(), s.AccountID)
	if err != nil {
		return err
	}
	ways := waysIn(servers, s.ID)
	next := ServerAllow{Entries: []AllowEntry{}, TCP: []int{}, UDP: []int{}}
	if s.Allowlist != nil {
		next = *s.Allowlist
	}
	was := next.shellOn()
	if in.On {
		if !s.caps().HostAllow {
			return errStatus(http.StatusBadRequest, "the turtle shell needs agent 1.5.5 or later on this server - upgrade its agent first (nobody is disconnected by that)")
		}
		if len(ways) == 0 {
			return errStatus(http.StatusBadRequest, "keep at least one of your other servers online and outside the shell - it is your way in to the ones inside")
		}
		if s.policyOn() {
			if inv := p.inventoryOf(s); inv != nil {
				for _, x := range inv.Ports {
					if x.Service != "ssh" || !x.Active {
						continue
					}
					if i := slices.IndexFunc(s.Policy.Ports, func(y PolicyApproval) bool { return y.key() == proto.PortKey(x.Proto, x.Port) }); i < 0 || s.Policy.Ports[i].Access != proto.PolicyOpen {
						return errStatus(http.StatusBadRequest, fmt.Sprintf("the port policy on %s keeps SSH (port %d) from your other servers too - open that port to everyone there first, the shell then closes it to all but your servers", s.Name, x.Port))
					}
				}
			}
		}
		next.ShellUntil = trialUntil(next.Shell, next.ShellUntil)
	} else {
		next.ShellUntil = 0
	}
	next.Shell = in.On
	if err := p.saveAllow(s, next); err != nil {
		return err
	}
	if in.On != was {
		msg := fmt.Sprintf("%s took %s out of its turtle shell: its own ports are as they were before", a.Username, s.Name)
		if in.On {
			msg = fmt.Sprintf("%s put %s in its turtle shell, for a 10-minute trial: its own ports (SSH and the like) let in only your other servers and the panel", a.Username, s.Name)
		}
		p.event(s.AccountID, "warn", "shell", s.ID, 0, a.ID, msg, nil)
	}
	p.touchServers(s.ID)
	writeJSON(w, http.StatusOK, shellOutput{Shell: next.Shell, Until: next.ShellUntil, Ways: ways})
	return nil
}

// apiKeepShell ends a shell's trial: it stays on (sessionOnly).
func (p *Panel) apiKeepShell(w http.ResponseWriter, r *http.Request, a *Account) error {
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
	if s, err = p.serverByID(r.Context(), s.ID); err != nil {
		return err
	}
	if !s.Allowlist.shellOn() {
		return errStatus(http.StatusConflict, fmt.Sprintf("%s is not in its shell any more - put it in again first", s.Name))
	}
	if s.Allowlist.ShellUntil > 0 {
		next := *s.Allowlist
		next.ShellUntil = 0
		if err := p.saveAllow(s, next); err != nil {
			return err
		}
		p.event(s.AccountID, "info", "shell", s.ID, 0, a.ID, fmt.Sprintf("%s kept %s in its turtle shell after the trial", a.Username, s.Name), nil)
		p.touchServers(s.ID)
	}
	servers, err := p.serversOf(r.Context(), s.AccountID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, shellOutput{Shell: true, Ways: waysIn(servers, s.ID)})
	return nil
}

// shellJob ends trials nobody kept, and has shelled servers follow the others' addresses.
func (p *Panel) shellJob(ctx context.Context) {
	p.allowMu.Lock()
	defer p.allowMu.Unlock()
	servers, err := p.serversOf(ctx, 0)
	if err != nil {
		return
	}
	var ids []int64
	var sig strings.Builder
	for _, s := range servers {
		if linked(s) {
			fmt.Fprintln(&sig, s.ID, publicAddrsOf(s, nil))
		}
		sa := s.Allowlist
		if sa == nil || !sa.Shell {
			continue
		}
		if !trialOver(sa.ShellUntil) {
			ids = append(ids, s.ID)
			continue
		}
		next := *sa
		next.Shell, next.ShellUntil = false, 0
		if p.saveAllow(s, next) != nil {
			continue
		}
		p.event(s.AccountID, "warn", "shell", s.ID, 0, 0, fmt.Sprintf("The turtle shell's 10-minute trial on %s ended without being kept: its own ports are as they were before", s.Name), nil)
		p.touchServers(s.ID)
	}
	if now := sig.String(); now != p.shellSig {
		if p.shellSig != "" {
			p.touchServers(ids...)
		}
		p.shellSig = now
	}
}

// lets says whether a server's shell or allowlist lets in who looked at its ports from outside: the panel
// always, another server while it is in its shell. What they saw says nothing about strangers then.
func (sa *ServerAllow) lets(from int64) bool {
	return sa.allowOn() && (from == 0 || sa.shellOn())
}

// ownPort: a port the allowlist and the shell close - one of the server's own, not kept open to everyone.
func ownPort(sa *ServerAllow, x proto.InvPort) bool {
	if sa == nil || x.Service != "ssh" && x.Service != "other" {
		return false
	}
	if x.Proto == "udp" {
		return !slices.Contains(sa.UDP, x.Port)
	}
	return !slices.Contains(sa.TCP, x.Port)
}
