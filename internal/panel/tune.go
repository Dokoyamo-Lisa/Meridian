package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"meridian/internal/proto"
)

// The one-click setup: BBR with fq, blocking addresses that guess SSH passwords (what fail2ban does), SSH
// on a high port and by keys only - the steps the supervisor ticked, for a server or many, with whatever is
// so already skipped. Only from a signed-in browser, after a confirmation that says what will happen.
//
// The two protections are parts of the security mode (servguard.go), which keeps them on; the rest is done
// once by the agent (proto.Tune, internal/agent/tune), which goes back by itself when a step fails.
//
// SSH moves in two steps, so that nobody is locked out: it answers on the new port and the old ones until
// the new one was seen to work from outside. The panel looks by itself (tuneJob) and then has the old ports
// closed; where it cannot - it runs on that very server, or a firewall at the provider keeps the port
// closed - both stay open until the supervisor signed in on the new one and says so, or goes back.
//
// For a server that has not connected yet everything waits for its agent.

const needTune = "that needs agent 1.7.5 or later on this server - upgrade its agent first (nobody is disconnected by that)"

type tuneInput struct {
	BBR      bool   `json:"bbr" doc:"Turn on BBR with the fq queue, now and after every restart"`
	Fail2ban bool   `json:"fail2ban" doc:"Block addresses that keep failing to sign in over SSH (ssh_ban of the security mode)"`
	SSHPort  int    `json:"ssh_port" doc:"Move SSH to this port, 1024 to 65535 (0: leave it); the old port is closed only once the new one was seen to work from outside"`
	KeysOnly bool   `json:"keys_only" doc:"SSH takes keys only, once a key has signed in (keys_only of the security mode)"`
	Key      string `json:"ssh_key" doc:"Optional: an SSH public key that may sign in as root from now on"`
	Confirm  bool   `json:"confirm" doc:"Must be true: the supervisor saw what will be done"`
}

type tuneStep struct {
	Key    string `json:"key" doc:"bbr, fail2ban, ssh_port, keys_only or ssh_key"`
	State  string `json:"state" doc:"skipped (it was so already), done, waiting (what for is in detail), queued (its agent does it now, or as soon as it connects: poll the action) or failed"`
	Detail string `json:"detail" doc:"More about it"`
}

type tuneOutput struct {
	Steps  []tuneStep `json:"steps" doc:"What became of each step asked for, in order"`
	Action int64      `json:"action" doc:"Poll GET /api/actions/{id} for the steps that are queued: its output has {steps: [{key, state, detail}]} (0: none)"`
}

type tunePortInput struct {
	Finish  bool `json:"finish" doc:"true: close the old SSH ports - you signed in on the new one; false: go back to the old ones"`
	Confirm bool `json:"confirm" doc:"Must be true"`
}

// sshMove is SSH on its way to another port, for the server's page.
type sshMove struct {
	Port  int    `json:"port" doc:"The new port"`
	Old   []int  `json:"old" doc:"The ports still open beside it"`
	State string `json:"state" doc:"checking (the panel is trying the new port from outside), closed (it does not answer there: a firewall at the provider, most likely) yourself (the panel cannot try it from outside: sign in on it, then finish) or kept (it answers, but the server could not close the old one: tried again once a day)"`
	Since int64  `json:"since" doc:"Since when"`
}

// moveOf says how SSH's move stands (nil: it is not moving).
func (p *Panel) moveOf(srv *Server) *sshMove {
	h := p.hostNow(srv)
	if h == nil || h.SSHNew == 0 {
		return nil
	}
	m := &sshMove{Port: h.SSHNew, Old: []int{}, State: "checking", Since: h.SSHSince}
	for _, x := range h.SSHPorts {
		if x != h.SSHNew {
			m.Old = append(m.Old, x)
		}
	}
	if v, ok := p.moving.Load(srv.ID); ok && v.(portTry).port == h.SSHNew { //nolint:forcetypeassert // stored here only
		m.State = v.(portTry).state //nolint:forcetypeassert // as above
	}
	return m
}

func (p *Panel) hostNow(srv *Server) *proto.HostSetup {
	if ls := p.live.get(srv.ID); ls != nil && !srv.Guest {
		return ls.Live.Host
	}
	return nil
}

// apiTune does the one-click setup on a server (sessionOnly).
func (p *Panel) apiTune(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in tuneInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the setup first (confirm: true)")
	}
	if err := ownerOnly(s, "the one-click setup"); err != nil {
		return err
	}
	in.Key = strings.TrimSpace(in.Key)
	if in.Key != "" {
		if in.Key, err = proto.CleanSSHKey(in.Key); err != nil {
			return errStatus(http.StatusBadRequest, err.Error())
		}
	}
	if in.SSHPort != 0 && (in.SSHPort < 1024 || in.SSHPort > 65535) {
		return errStatus(http.StatusBadRequest, "choose an SSH port from 1024 to 65535")
	}
	if !in.BBR && !in.Fail2ban && !in.KeysOnly && in.SSHPort == 0 && in.Key == "" {
		return errStatus(http.StatusBadRequest, "choose at least one step")
	}
	p.tuneMu.Lock()
	defer p.tuneMu.Unlock()
	fresh := s.FirstSeenAt == 0 // its agent has not connected yet: it does everything then, and skips what is so
	var busy int
	if err := p.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM actions WHERE server_id = ? AND kind = ? AND status = 'pending'`,
		s.ID, proto.ActionTune).Scan(&busy); err != nil {
		return err
	}
	if busy > 0 && s.Online {
		return errStatus(http.StatusConflict, "a setup is running on "+s.Name+" already - wait until it is done")
	}

	host, caps := p.hostNow(s), s.caps()
	out := tuneOutput{Steps: []tuneStep{}}
	add := func(key, state, detail string) { out.Steps = append(out.Steps, tuneStep{key, state, detail}) }
	later := ""
	switch {
	case fresh:
		later = "as soon as its agent connects"
	case !s.Online:
		later = "as soon as the server is online again"
	}
	var t proto.Tune
	can := fresh || caps.Tune
	if in.BBR {
		switch {
		case !can:
			add("bbr", proto.TuneFailed, needTune)
		case host.Fast():
			add("bbr", proto.TuneSkipped, "BBR and fq are on already")
		default:
			t.BBR = true
			add("bbr", "queued", later)
		}
	}
	// a key first: it is what "keys only" waits for
	if in.Key != "" {
		if !can {
			add("ssh_key", proto.TuneFailed, needTune)
		} else {
			t.Key = in.Key
			add("ssh_key", "queued", later)
		}
	}
	if in.SSHPort != 0 {
		state, detail, err := p.tunePort(r.Context(), s, a, host, can, in.SSHPort)
		if err != nil {
			return err
		}
		if state == "queued" {
			t.SSHPort, detail = in.SSHPort, later
		}
		add("ssh_port", state, detail)
	}

	// the protections, kept on by the security mode
	parts := s.Guard.parts()
	want := parts
	if in.Fail2ban {
		switch {
		case parts.SSHBan:
			add("fail2ban", proto.TuneSkipped, "it is on already")
		case host != nil && host.Fail2ban && t.SSHPort == 0:
			add("fail2ban", proto.TuneSkipped, "the server's own fail2ban watches SSH already")
		case !fresh && !caps.Guard:
			add("fail2ban", proto.TuneFailed, needGuard)
		default:
			want.SSHBan = true
			add("fail2ban", proto.TuneDone, later)
		}
	}
	if in.KeysOnly {
		var now *proto.GuardStatus
		if ls := p.live.get(s.ID); ls != nil {
			now = ls.Live.Guard
		}
		switch {
		case parts.KeysOnly && now != nil && now.KeysOnly == "on", host != nil && host.SSH && host.Key && !host.Passwords:
			add("keys_only", proto.TuneSkipped, "SSH takes keys only already")
		case !fresh && !caps.Guard:
			add("keys_only", proto.TuneFailed, needGuard)
		default:
			want.KeysOnly = true
			why := "passwords go once a key has signed in"
			if parts.KeysOnly && now != nil && now.KeysOnly != "" {
				why = now.KeysOnly // what the agent said it waits for
			}
			add("keys_only", proto.TuneWaiting, why)
		}
	}

	if want != parts {
		g := p.guardOf(r, a, s, want)
		b, _ := json.Marshal(g)
		if _, err := p.db.Exec1(`UPDATE servers SET guard = ? WHERE id = ?`, string(b), s.ID); err != nil {
			return err
		}
	}
	if t != (proto.Tune{}) {
		if out.Action, err = p.queueTune(r.Context(), s, a, t); err != nil {
			return err
		}
	}
	if t != (proto.Tune{}) || want != parts {
		var did []string
		for _, x := range out.Steps {
			if x.State != proto.TuneSkipped && x.State != proto.TuneFailed {
				did = append(did, tuneWord(x.Key, in.SSHPort))
			}
		}
		p.event(s.AccountID, "warn", "tune", s.ID, 0, a.ID, fmt.Sprintf("%s set %s up: %s", a.Username, s.Name, strings.Join(did, ", ")), nil)
		p.touchServers(s.ID)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func tuneWord(key string, port int) string {
	switch key {
	case "bbr":
		return "BBR with fq"
	case "ssh_key":
		return "an SSH key for root"
	case "ssh_port":
		if port == 0 {
			return "the SSH port"
		}
		return fmt.Sprintf("SSH on port %d", port)
	case "fail2ban":
		return "blocking addresses that guess SSH passwords"
	}
	return "SSH by keys only"
}

// tunePort looks at whether SSH can move to a port, and has the port policy let the new port in as it does
// the old one.
func (p *Panel) tunePort(ctx context.Context, s *Server, a *Account, host *proto.HostSetup, can bool, port int) (state, detail string, err error) {
	switch {
	case !can:
		return proto.TuneFailed, needTune, nil
	case host != nil && host.SSHNew != 0:
		return proto.TuneWaiting, fmt.Sprintf("SSH is on its way to port %d already - finish that or go back first", host.SSHNew), nil
	case host != nil && !host.SSH:
		return proto.TuneFailed, "no SSH server whose settings can be read was found there", nil
	case host != nil && len(host.SSHPorts) > 0 && !slices.ContainsFunc(host.SSHPorts, func(x int) bool { return x < 1024 }):
		return proto.TuneSkipped, "SSH is on a high port already (" + numbers(host.SSHPorts) + ")", nil
	}
	nodes, err := p.nodesOf(ctx, s.ID)
	if err != nil {
		return "", "", err
	}
	fwds, err := p.forwardsOf(ctx, s.ID)
	if err != nil {
		return "", "", err
	}
	if msg := portConflict(port, true, false, nodes, fwds, 0, 0, p.hostPorts(s.ID)); msg != "" {
		return proto.TuneFailed, msg + " - choose another", nil
	}
	if p.hostsPanel(ctx, s) && slices.Contains(p.panelPorts(), port) {
		return proto.TuneFailed, fmt.Sprintf("port %d is the panel's own on this server - choose another", port), nil
	}
	if _, ok := s.ports.public(port, true, false); !ok {
		return proto.TuneFailed, fmt.Sprintf("the provider does not forward port %d to this server - choose one it forwards: %s", port, s.ports.short()), nil
	}
	if s.policyOn() && host != nil {
		if err := p.policyFollows(ctx, s, a, host.SSHPorts, port); err != nil {
			return "", "", err
		}
	}
	return "queued", "", nil
}

// policyFollows gives SSH's new port the port policy's approval of the old one, and the entries bound to it.
func (p *Panel) policyFollows(ctx context.Context, s *Server, a *Account, old []int, port int) error {
	sp := *s.Policy
	i := slices.IndexFunc(sp.Ports, func(x PolicyApproval) bool { return x.Proto == "tcp" && slices.Contains(old, x.Port) })
	if i < 0 {
		return nil // SSH is closed by the policy: the new port is too
	}
	from, to := sp.Ports[i], sp.Ports[i]
	to.Port, to.At, to.By = port, now(), a.Username
	sp.Ports = append(slices.DeleteFunc(slices.Clone(sp.Ports), func(x PolicyApproval) bool { return x.key() == to.key() }), to)
	entries, err := p.policyEntries(ctx, s.ID)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !slices.Contains(e.Ports, from.key()) || slices.Contains(e.Ports, to.key()) {
			continue
		}
		b, _ := json.Marshal(append(slices.Clone(e.Ports), to.key()))
		if _, err := p.db.Exec1(`UPDATE policy_entries SET ports = ? WHERE id = ?`, string(b), e.ID); err != nil {
			return err
		}
	}
	return p.savePolicy(s, &sp)
}

// queueTune has the agent do t; one still waiting for a server that is not there is replaced.
func (p *Panel) queueTune(ctx context.Context, s *Server, a *Account, t proto.Tune) (int64, error) {
	var by int64
	if a != nil {
		by = a.ID
	}
	b, _ := json.Marshal(t)
	var id int64
	err := p.db.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE actions SET status = 'failed', output = 'replaced by a later setup', done_at = ?
			WHERE server_id = ? AND kind = ? AND status = 'pending'`, now(), s.ID, proto.ActionTune); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, ?, ?, ?)`,
			s.ID, proto.ActionTune, string(b), now(), by)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	return id, err
}

// apiTunePort finishes SSH's move to its new port, or goes back (sessionOnly).
func (p *Panel) apiTunePort(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in tunePortInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm the change first (confirm: true)")
	}
	if err := ownerOnly(s, "its SSH port"); err != nil {
		return err
	}
	p.tuneMu.Lock()
	defer p.tuneMu.Unlock()
	h := p.hostNow(s)
	if h == nil || h.SSHNew == 0 {
		return errStatus(http.StatusConflict, "SSH on "+s.Name+" is not on its way to another port")
	}
	if !s.Online {
		return errStatus(http.StatusConflict, s.Name+" is offline - try again once it is back")
	}
	id, err := p.queueTune(r.Context(), s, a, proto.Tune{Finish: in.Finish, Cancel: !in.Finish})
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("%s had SSH on %s go back to its old port", a.Username, s.Name)
	if in.Finish {
		msg = fmt.Sprintf("%s had SSH's old port on %s closed: it answers on port %d only", a.Username, s.Name, h.SSHNew)
	}
	p.event(s.AccountID, "warn", "tune", s.ID, 0, a.ID, msg, nil)
	p.touchServers(s.ID)
	writeJSON(w, http.StatusAccepted, actionRef{ID: id})
	return nil
}

// ---------------------------------------------------------------- SSH's new port, seen from outside

// portTry is what the panel found trying a server's new SSH port.
type portTry struct {
	port  int
	state string // checking | closed | yourself | kept
	tries int
	asked int // times the agent was told to close the old ports
	next  int64
}

// sshAnswers says whether an SSH server answers at addr (tests replace it). Like the look at the ports from
// outside, it never tries an address that is not public.
var sshAnswers = func(ctx context.Context, addr string) bool {
	if a, err := netip.ParseAddrPort(addr); err != nil || !publicAddr(a.Addr()) {
		return false
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	b := make([]byte, 4)
	_, err = io.ReadFull(c, b)
	return err == nil && string(b) == "SSH-"
}

const (
	closeTries = 3       // how often the agent is told to close the old ports, a minute apart; then once a day
	dayOfTries = 4 + 288 // tries from outside, five minutes apart; then once a day
	tryNextDay = 24 * 3600
)

// tuneJob tries the new port of every server whose SSH is on its way to one: four times within a minute,
// then every five minutes for a day - somebody may be opening it at the provider - and once a day after that.
// Once it answers, the agent closes the old ports, as the supervisor confirmed; where it cannot, it is told
// again a day later.
func (p *Panel) tuneJob(ctx context.Context) {
	servers, err := p.serversOf(ctx, 0)
	if err != nil {
		return
	}
	for _, s := range servers {
		h := p.hostNow(s)
		if h == nil || h.SSHNew == 0 || !s.Online {
			if h != nil {
				p.moving.Delete(s.ID)
			}
			continue
		}
		try := portTry{port: h.SSHNew, state: "checking"}
		if v, ok := p.moving.Load(s.ID); ok && v.(portTry).port == h.SSHNew { //nolint:forcetypeassert // stored here only
			try = v.(portTry) //nolint:forcetypeassert // as above
		}
		if now() < try.next {
			continue
		}
		addrs := reachAddrs(s)
		port, ok := s.ports.public(h.SSHNew, true, false)
		if len(addrs) == 0 || !ok || p.hostsPanel(ctx, s) {
			// from the server itself, the port answers whatever stands before it
			try.state, try.next = "yourself", now()+300
			p.moving.Store(s.ID, try)
			continue
		}
		if p.tryPort(ctx, addrs, port) {
			if try.asked == closeTries && try.state != "kept" { // each time has SSH read its settings again
				p.event(s.AccountID, "warn", "tune", s.ID, 0, 0, fmt.Sprintf("SSH on %s answers on port %d from outside, but its old port could not be closed: Audit › Events says why. "+
					"It is tried again once a day; you can also finish the move or go back on the server's page", s.Name, h.SSHNew), nil)
				try.state, try.next = "kept", now()+tryNextDay
				p.moving.Store(s.ID, try)
				continue
			}
			if p.finishMove(ctx, s, h.SSHNew) {
				try.asked++
			}
			try.next = now() + 60
			if try.state == "kept" {
				try.next = now() + tryNextDay
			}
			p.moving.Store(s.ID, try)
			continue
		}
		try.tries++
		if try.tries >= 4 {
			if try.tries == 4 {
				p.event(s.AccountID, "warn", "tune", s.ID, 0, 0, fmt.Sprintf("SSH on %s answers on port %d on the server, but not from outside: open it in the provider's firewall. "+
					"Until then the old port (%s) stays open too", s.Name, h.SSHNew, numbers(slices.DeleteFunc(slices.Clone(h.SSHPorts), func(x int) bool { return x == h.SSHNew }))), nil)
			}
			try.state, try.next = "closed", now()+300
			if try.tries >= dayOfTries {
				try.next = now() + tryNextDay
			}
		}
		p.moving.Store(s.ID, try)
	}
}

func (p *Panel) tryPort(ctx context.Context, addrs []netip.Addr, port int) bool {
	for _, a := range addrs {
		if sshAnswers(ctx, net.JoinHostPort(a.String(), strconv.Itoa(port))) {
			return true
		}
	}
	return false
}

// finishMove tells the agent to close the old ports; false: it was not told (it is at work, or done).
func (p *Panel) finishMove(ctx context.Context, s *Server, port int) bool {
	p.tuneMu.Lock()
	defer p.tuneMu.Unlock()
	if h := p.hostNow(s); h == nil || h.SSHNew != port {
		return false // finished, or gone back, meanwhile
	}
	var busy int
	if p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM actions WHERE server_id = ? AND kind = ? AND status = 'pending'`,
		s.ID, proto.ActionTune).Scan(&busy) != nil || busy > 0 {
		return false
	}
	if _, err := p.queueTune(ctx, s, nil, proto.Tune{Finish: true}); err != nil {
		logErr("closing the old SSH port", err)
		return false
	}
	p.touchServers(s.ID)
	return true
}

// ---------------------------------------------------------------- what the agent says

// tuneSummary words a setup's result for the timeline.
func tuneSummary(output string) string {
	var res proto.TuneResult
	if json.Unmarshal([]byte(output), &res) != nil {
		return firstLine(output)
	}
	var parts []string
	for _, x := range res.Steps {
		w := tuneWord(cleanName(x.Key, 20), 0)
		switch x.State {
		case proto.TuneSkipped:
			w += " (it was so already)"
		case proto.TuneFailed:
			w += " failed: " + x.Detail
		case proto.TuneWaiting:
			w += ": " + x.Detail
		default:
			if x.Detail != "" {
				w += ": " + x.Detail
			}
		}
		parts = append(parts, w)
	}
	return truncate("setup - "+strings.Join(parts, "; "), 600)
}

func sanitizeHostSetup(lv *proto.Live) {
	h := lv.Host
	if h == nil {
		return
	}
	h.CC, h.Qdisc = cleanName(h.CC, 32), cleanName(h.Qdisc, 32)
	real := func(x int) bool { return x > 0 && x < 65536 }
	h.SSHPorts = slices.DeleteFunc(h.SSHPorts, func(x int) bool { return !real(x) })
	if len(h.SSHPorts) > 16 {
		h.SSHPorts = h.SSHPorts[:16]
	}
	if !real(h.SSHNew) {
		h.SSHNew = 0
	}
}

func numbers(ports []int) string {
	var s []string
	for _, x := range ports {
		s = append(s, strconv.Itoa(x))
	}
	return strings.Join(s, ", ")
}
