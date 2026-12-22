package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"meridian/internal/agent/hostfw"
	"meridian/internal/agent/listen"
	"meridian/internal/agent/nft"
	"meridian/internal/agent/sshd"
	"meridian/internal/proto"
)

// The port policy (State.Policy). The agent keeps it against the host as it is now:
//
//   - It looks at what listens every few seconds (listen/) and reports it (Live.Inventory): the ports
//     the supervisor may approve. Finding a port lets nobody in.
//   - An approved port is open only while the program it was approved for - same name, same unit
//     (same user when there is no unit) - serves it. A new port, a port another program took and an
//     SSH server that moved to another port stay closed until the supervisor approves them; a port
//     whose program stopped closes. Each change of what listens applies the policy again at once.
//   - The policy is checked here again before it reaches nftables. One that is not valid is refused
//     and the last one that worked stays in force; nftables applies a table whole or not at all, so a
//     table it refuses leaves the one in force as it was. Live.Policy says what is in force.
//   - While the policy is on, the host holds every new connection from outside at boot, before its
//     network comes up (a oneshot service loads nft.HoldScript), until the agent has looked at what
//     listens and applied the policy again.

// policyEvery is how often the agent looks at what listens while the policy is on, and idleEvery while it
// is off: then nothing waits for the answer but the panel's list.
const (
	policyEvery = 5 * time.Second
	idleEvery   = time.Minute
)

// policyRun is the agent's part of the port policy (under its own lock).
type policyRun struct {
	mu        sync.Mutex
	scanner   listen.Scanner
	print     string // what the last look found (listen.Fingerprint and the host's addresses)
	listeners []listen.Listener
	local     []string // the host's own addresses
	scanned   time.Time
	owners    map[uint64]listen.Owner // who holds each socket, from the last look
	partial   string                  // what the last look could not see
	rules     *hostfw.View            // the host's own firewall rules (hostRules)
	rulesAt   time.Time
	rulesNow  sync.Mutex // one reading of them at a time
	inv       *proto.Inventory
	good      *proto.PortPolicy // the last policy that applied
	pending   *pendingPolicy    // the one being applied
	status    *proto.PolicyStatus
	acme      map[int]bool // TCP ports open now for Let's Encrypt's check
	ssh       []int
	sshAt     time.Time
	held      bool // the boot hold was released since the agent started
	holdSet   bool // the boot hold is set up on the host (this run of the agent)

	// tests replace these
	addrs   func() []netip.Addr
	sshRead func() []int
	hold    holdHost
}

type pendingPolicy struct {
	pol     *proto.PortPolicy
	err     string // why the received policy was refused (the last good one is applied instead)
	want    string
	ports   []proto.PolicyPortStatus
	entries []proto.PolicyEntryStatus
}

// ---------------------------------------------------------------- what listens

func hostAddrs() []netip.Addr {
	var out []netip.Addr
	ifs, _ := net.InterfaceAddrs()
	for _, a := range ifs {
		if n, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok {
				out = append(out, ip.Unmap())
			}
		}
	}
	return out
}

// lookAround reads what listens; it reports whether that changed since the last look.
func (r *policyRun) lookAround() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	socks, whole := r.scanner.Look()
	addrs := r.addrs
	if addrs == nil {
		addrs = hostAddrs
	}
	local := nft.LocalAddrs(addrs())
	sort.Strings(local)
	fp := listen.Fingerprint(socks) + "\n|" + strings.Join(local, ",")
	r.scanned = time.Now()
	if fp == r.print && r.listeners != nil {
		return false
	}
	inodes := make([]uint64, 0, len(socks))
	for _, k := range socks {
		inodes = append(inodes, k.Inode)
	}
	owners, all := r.scanner.OwnersSince(r.owners, inodes)
	r.owners, r.partial = owners, ""
	switch {
	case !whole:
		r.partial = "not every listening socket could be read"
	case !all:
		r.partial = "some programs could not be looked into: who holds a port may be unknown"
	}
	ls := make([]listen.Listener, 0, len(socks))
	for _, k := range socks {
		ls = append(ls, listen.Listener{Socket: k, Owner: owners[k.Inode]})
	}
	r.print, r.listeners, r.local = fp, ls, local
	return true
}

// sshPorts are the SSH server's ports (sshd -T), read at most once a minute.
func (r *policyRun) sshPorts() []int {
	if time.Since(r.sshAt) < time.Minute && r.ssh != nil {
		return r.ssh
	}
	r.sshAt = time.Now()
	if r.sshRead != nil {
		r.ssh = r.sshRead()
		return r.ssh
	}
	r.ssh = []int{}
	if s, err := sshd.Read(context.Background()); err == nil {
		r.ssh = s.Ports()
	}
	return r.ssh
}

// expected is what the state has this host serve, by port.
type expected struct {
	proxyTCP, proxyUDP []int
	hops               map[int]string // Hysteria2's port: its hopping range
	wg                 map[int]string // WireGuard's port: its interface
	fwdTCP, fwdUDP     map[int]bool   // kernel forwards
	realmTCP, realmUDP []int
	relay              int
}

func expectedOf(st *proto.State, spec nft.Spec) expected {
	e := expected{hops: map[int]string{}, wg: map[int]string{}, fwdTCP: map[int]bool{}, fwdUDP: map[int]bool{}}
	e.proxyTCP = slices.Clone(spec.TCPPorts)
	e.proxyUDP = slices.Clone(spec.UDPPorts)
	for _, w := range st.WireGuard {
		e.wg[w.ListenPort] = w.Name
	}
	e.proxyUDP = slices.DeleteFunc(e.proxyUDP, func(p int) bool { _, ok := e.wg[p]; return ok })
	for _, n := range st.Hysteria {
		if n.HopPorts != "" {
			e.hops[n.Port] = n.HopPorts
		}
	}
	for _, f := range st.Forwards {
		for _, pr := range []string{"tcp", "udp"} {
			if !strings.Contains(f.Network, pr) {
				continue
			}
			switch {
			case f.Engine == "realm" && pr == "tcp":
				e.realmTCP = append(e.realmTCP, f.ListenPort)
			case f.Engine == "realm":
				e.realmUDP = append(e.realmUDP, f.ListenPort)
			case pr == "tcp":
				e.fwdTCP[f.ListenPort] = true
			default:
				e.fwdUDP[f.ListenPort] = true
			}
		}
	}
	if st.Relay != nil {
		e.relay = st.Relay.Port
	}
	return e
}

// service says what a port is, in the panel's words.
func (e expected) service(protocol string, port int, program string, ssh []int) string {
	tcp := protocol == "tcp"
	switch {
	case program == "sshd" || (tcp && slices.Contains(ssh, port)):
		return "ssh"
	case tcp && port == e.relay && e.relay > 0:
		return "relay"
	case !tcp && e.wg[port] != "":
		return "wireguard"
	case tcp && (e.fwdTCP[port] || slices.Contains(e.realmTCP, port)), !tcp && (e.fwdUDP[port] || slices.Contains(e.realmUDP, port)):
		return "forward"
	case tcp && slices.Contains(e.proxyTCP, port), !tcp && slices.Contains(e.proxyUDP, port):
		return "proxy"
	case program == "meridian":
		return "panel"
	}
	return "other"
}

// inventory is what listens, as the panel shows it, with what the state expects and the policy
// approved but nothing serves now (inactive).
func (r *policyRun) inventory(st *proto.State, e expected, kernelFwd bool) *proto.Inventory {
	ssh := r.sshPorts()
	type key struct {
		proto, program, unit string
		port, uid            int
	}
	type group struct {
		v4, v6, any6 bool
		binds        []netip.Addr
		owner        listen.Owner
	}
	groups := map[key]*group{}
	var order []key
	for _, l := range r.listeners {
		k := key{proto: l.Proto, port: l.Port, program: l.Program, unit: l.Unit, uid: l.UID}
		if l.Inode == 0 || l.PID == 0 {
			k.program, k.unit, k.uid = "kernel", "", -1 // WireGuard, or a socket without a process
			if l.Inode != 0 {
				k.program = "unknown"
			}
		}
		g := groups[k]
		if g == nil {
			g = &group{owner: l.Owner}
			groups[k] = g
			order = append(order, k)
		}
		if l.Addr.Is4() {
			g.v4 = true
		} else {
			g.v6 = true
			if l.Addr.IsUnspecified() && !l.V6Only {
				g.any6 = true
			}
		}
		if !slices.Contains(g.binds, l.Addr) {
			g.binds = append(g.binds, l.Addr)
		}
	}
	inv := &proto.Inventory{At: time.Now().Unix(), Ports: []proto.InvPort{}, Partial: r.partial}
	if r.rules != nil && r.rules.Rules != nil && r.rules.Known {
		inv.RulesAt = r.rulesAt.Unix()
		inv.Published = r.published()
	}
	served := map[string]bool{}
	for _, k := range order {
		g := groups[k]
		fam := "ipv4"
		switch {
		case g.v4 && g.v6, g.any6:
			fam = "both"
		case g.v6:
			fam = "ipv6"
		}
		bind := g.binds[0]
		for _, b := range g.binds {
			if b.IsUnspecified() && (!bind.IsUnspecified() || b.Is6()) {
				bind = b
			}
		}
		ip := proto.InvPort{Proto: k.proto, Port: k.port, Bind: bind.String(), Family: fam,
			Service: e.service(k.proto, k.port, k.program, ssh), Program: k.program, Unit: k.unit, UID: k.uid, Active: true}
		r.detail(&ip, g.owner, g.v4 || g.any6, g.v6)
		for _, b := range g.binds {
			if len(ip.Binds) < 16 {
				ip.Binds = append(ip.Binds, b.String())
			}
		}
		sort.Strings(ip.Binds)
		inv.Ports = append(inv.Ports, ip)
		served[proto.PortKey(k.proto, k.port)] = true
	}
	add := func(p proto.InvPort) {
		if !served[proto.PortKey(p.Proto, p.Port)] && len(inv.Ports) < proto.InventoryMax {
			served[proto.PortKey(p.Proto, p.Port)] = true
			inv.Ports = append(inv.Ports, p)
		}
	}
	// what serves without a socket of its own: kernel forwards (while the table is in force) and
	// WireGuard (while its interface is up)
	for port := range e.fwdTCP {
		add(proto.InvPort{Proto: "tcp", Port: port, Bind: "0.0.0.0", Family: "both", Service: "forward", Program: "kernel", UID: -1, Active: kernelFwd})
	}
	for port := range e.fwdUDP {
		add(proto.InvPort{Proto: "udp", Port: port, Bind: "0.0.0.0", Family: "both", Service: "forward", Program: "kernel", UID: -1, Active: kernelFwd})
	}
	for port, iface := range e.wg {
		up := pathExists(filepath.Join(nzs(r.scanner.Root, "/"), "sys/class/net", iface))
		add(proto.InvPort{Proto: "udp", Port: port, Bind: "0.0.0.0", Family: "both", Service: "wireguard", Program: "kernel", UID: -1, Active: up})
	}
	// what the state has this host serve but nothing does now
	for _, p := range e.proxyTCP {
		add(proto.InvPort{Proto: "tcp", Port: p, Family: "both", Service: "proxy", Program: "", UID: 0})
	}
	for _, p := range e.proxyUDP {
		add(proto.InvPort{Proto: "udp", Port: p, Family: "both", Service: "proxy", Program: "", UID: 0})
	}
	if st != nil && st.Policy != nil {
		for _, a := range st.Policy.Ports {
			add(proto.InvPort{Proto: a.Proto, Port: a.Port, Family: "both", Service: a.Service, Program: a.Program, Unit: a.Unit, UID: a.UID})
		}
	}
	sort.SliceStable(inv.Ports, func(i, j int) bool {
		a, b := inv.Ports[i], inv.Ports[j]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		return a.Proto < b.Proto
	})
	if len(inv.Ports) > proto.InventoryMax {
		inv.Ports = inv.Ports[:proto.InventoryMax]
	}
	return inv
}

// detail adds what is known of a port's program, and what the host's own rules make of the port. The
// caller holds r.mu.
func (r *policyRun) detail(p *proto.InvPort, o listen.Owner, v4, v6 bool) {
	p.Path, p.Box, p.Origin = o.Exe, o.Box, o.Origin()
	if o.Start > 0 {
		p.Started = bootTime() + int64(o.Start/100) //nolint:gosec // seconds since boot
	}
	if r.rules != nil {
		a := r.rules.Port(p.Proto, p.Port, v4, v6)
		p.Rules, p.From = a.State, a.From
	}
}

// published lists the ports the host passes on to containers. The caller holds r.mu.
func (r *policyRun) published() []proto.InvPort {
	var out []proto.InvPort
	for _, x := range r.rules.Published() {
		p := proto.InvPort{Proto: x.Proto, Port: x.Port, Bind: "0.0.0.0", Family: "ipv4", Service: "other", Program: "unknown", UID: -1, Active: true, To: x.To.String()}
		if x.V6 {
			p.Bind, p.Family = "::", "ipv6"
		}
		if o, ok := r.scanner.Inside(x.Proto, x.To); ok {
			p.Program, p.Path, p.Box, p.Origin = o.Program, o.Exe, o.Box, o.Origin()
			if o.Start > 0 {
				p.Started = bootTime() + int64(o.Start/100) //nolint:gosec // seconds since boot
			}
		}
		a := r.rules.Pass(x)
		p.Rules, p.From = a.State, a.From
		out = append(out, p)
	}
	return out
}

// bootTime is when the host booted (Unix seconds).
var bootTime = sync.OnceValue(func() int64 {
	b, _ := os.ReadFile("/proc/stat")
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "btime "); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return n
		}
	}
	return 0
})

// hostRules reads the host's own firewall rules, unless that was done less than age ago.
func (a *Agent) hostRules(age time.Duration) *hostfw.View {
	r := &a.pol
	r.rulesNow.Lock()
	defer r.rulesNow.Unlock()
	r.mu.Lock()
	v, at := r.rules, r.rulesAt
	r.mu.Unlock()
	if v != nil && time.Since(at) < age {
		return v
	}
	if !runtimeOK() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	v = hostfw.NewView(hostfw.Read(ctx, nil), "/")
	r.mu.Lock()
	r.rules, r.rulesAt = v, time.Now()
	r.mu.Unlock()
	return v
}

// ---------------------------------------------------------------- the policy

// checkPolicy refuses a policy that is not what a panel sends: what it lets in must be exactly what
// the supervisor approved.
func checkPolicy(p *proto.PortPolicy) error {
	if len(p.Rev) == 0 || len(p.Rev) > 64 {
		return errors.New("it has no revision")
	}
	seen := map[string]bool{}
	for i, pp := range p.Ports {
		if i == proto.PolicyMaxPorts {
			break
		}
		if pp.Proto != "tcp" && pp.Proto != "udp" {
			return fmt.Errorf("a port of protocol %q", pp.Proto)
		}
		if pp.Port < 1 || pp.Port > 65535 {
			return fmt.Errorf("port %d", pp.Port)
		}
		switch pp.Access {
		case proto.PolicyOpen, proto.PolicyUsers, proto.PolicyEntries:
		default:
			return fmt.Errorf("access %q on %s", pp.Access, proto.PortKey(pp.Proto, pp.Port))
		}
		if pp.Program == "" || len(pp.Program) > 64 || len(pp.Unit) > 64 {
			return fmt.Errorf("no program for %s", proto.PortKey(pp.Proto, pp.Port))
		}
		k := proto.PortKey(pp.Proto, pp.Port)
		if seen[k] {
			return fmt.Errorf("%s twice", k)
		}
		seen[k] = true
	}
	for i, e := range p.Entries {
		if i == proto.PolicyMaxEntries {
			break
		}
		if e.ID <= 0 {
			return errors.New("an entry without an id")
		}
		for _, a := range e.Addrs {
			if _, ok := policyAddr(a); !ok {
				return fmt.Errorf("the address %q", a)
			}
		}
		for _, k := range e.Ports {
			if _, _, ok := parsePortKey(k); !ok {
				return fmt.Errorf("the port %q", k)
			}
		}
	}
	return nil
}

// policyAddr is an entry's address as nftables takes it: a public address or network.
func policyAddr(s string) (string, bool) {
	p, err := netip.ParsePrefix(strings.TrimSpace(s))
	if err != nil {
		a, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil {
			return "", false
		}
		p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
	}
	p = p.Masked()
	a := p.Addr().Unmap()
	if a.Zone() != "" || a.IsUnspecified() || a.IsMulticast() || a.IsLoopback() || (a.Is4() && p.Bits() < 8) || (a.Is6() && p.Bits() < 32) {
		return "", false
	}
	if p.IsSingleIP() {
		return a.String(), true
	}
	return netip.PrefixFrom(a, p.Bits()).String(), true
}

func parsePortKey(k string) (string, int, bool) {
	pr, ps, ok := strings.Cut(k, "/")
	n, err := strconv.Atoi(ps)
	if !ok || (pr != "tcp" && pr != "udp") || err != nil || n < 1 || n > 65535 {
		return "", 0, false
	}
	return pr, n, true
}

// policySpec is the table's part of the policy for st (nil = off), built from what listens now. It
// remembers what it built for policyDone.
func (a *Agent) policySpec(st *proto.State, spec nft.Spec) *nft.PolicySpec {
	r := &a.pol
	e := expectedOf(st, spec)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listeners == nil || time.Since(r.scanned) > policyEvery {
		r.mu.Unlock()
		r.lookAround()
		r.mu.Lock()
	}
	r.inv = r.inventory(st, e, a.nft != nil && a.nft.Active())
	r.pending = nil
	pol := st.Policy
	if pol == nil || (pol.Until > 0 && time.Now().Unix() >= pol.Until) {
		return nil // off, or its trial is over
	}
	pend := &pendingPolicy{pol: pol, want: pol.Rev}
	if err := checkPolicy(pol); err != nil {
		pend.err = "the port policy was refused (" + err.Error() + ")"
		if r.good == nil || (r.good.Until > 0 && time.Now().Unix() >= r.good.Until) {
			// none worked before: the host stays as it was, without one
			pend.err += " - the server stays without one"
			pend.pol = nil
			r.pending = pend
			return nil
		}
		pend.pol = r.good
		pend.err += " - the one that worked last stays in force"
	}
	pol = pend.pol
	ps := &nft.PolicySpec{Rev: pol.Rev, Local: r.local}
	allowed := map[string]bool{}
	ports := pol.Ports
	if len(ports) > proto.PolicyMaxPorts {
		ports = ports[:proto.PolicyMaxPorts]
	}
	for _, pp := range ports {
		k := proto.PortKey(pp.Proto, pp.Port)
		ps2 := proto.PolicyPortStatus{Key: k}
		var rows []proto.InvPort
		for _, p := range r.inv.Ports {
			if p.Proto == pp.Proto && p.Port == pp.Port && p.Active {
				rows = append(rows, p)
			}
		}
		ps2.Allowed = len(rows) > 0
		if !ps2.Allowed {
			ps2.Why = "not served now"
		}
		for _, p := range rows {
			if !p.Same(pp) {
				ps2.Allowed = false
				ps2.Why = "now served by " + describe(p)
				break
			}
		}
		pend.ports = append(pend.ports, ps2)
		if !ps2.Allowed {
			continue
		}
		allowed[k] = true
		vals := []string{strconv.Itoa(pp.Port)}
		if pp.Proto == "udp" && e.hops[pp.Port] != "" { // Hysteria2's port hopping comes in on its range
			vals = append(vals, e.hops[pp.Port])
		}
		switch {
		case pp.Access == proto.PolicyOpen && pp.Proto == "tcp":
			ps.OpenTCP = append(ps.OpenTCP, vals...)
		case pp.Access == proto.PolicyOpen:
			ps.OpenUDP = append(ps.OpenUDP, vals...)
		case pp.Access == proto.PolicyUsers && pp.Proto == "tcp":
			ps.UsersTCP = append(ps.UsersTCP, vals...)
		case pp.Access == proto.PolicyUsers:
			ps.UsersUDP = append(ps.UsersUDP, vals...)
		}
	}
	if len(ps.UsersTCP)+len(ps.UsersUDP) > 0 {
		for i, u := range pol.Users {
			if i == proto.UserAllowMax {
				break
			}
			if s, ok := policyAddr(u); ok {
				ps.Users = append(ps.Users, s)
			}
		}
	}
	entries := pol.Entries
	if len(entries) > proto.PolicyMaxEntries {
		entries = entries[:proto.PolicyMaxEntries]
	}
	hopOf := map[string]string{}
	for p, h := range e.hops {
		hopOf[proto.PortKey("udp", p)] = h
	}
	for _, en := range entries {
		es := nft.PolicyEntrySpec{ID: en.ID}
		for i, ad := range en.Addrs {
			if i == proto.PolicyMaxAddrs {
				break
			}
			if s, ok := policyAddr(ad); ok {
				es.Addrs = append(es.Addrs, s)
			}
		}
		for _, k := range en.Ports {
			if !allowed[k] {
				continue
			}
			pr, n, _ := parsePortKey(k)
			if pr == "tcp" {
				es.TCP = append(es.TCP, strconv.Itoa(n))
			} else {
				es.UDP = append(es.UDP, strconv.Itoa(n))
				if h := hopOf[k]; h != "" {
					es.UDP = append(es.UDP, h)
				}
			}
		}
		ps.Entries = append(ps.Entries, es)
		in := []string{}
		if len(es.TCP)+len(es.UDP) > 0 {
			in = es.Addrs
		}
		pend.entries = append(pend.entries, proto.PolicyEntryStatus{ID: en.ID, Addrs: in})
	}
	// automatic: the servers relayed here reach the panel; Let's Encrypt's check while it runs
	if st.Relay != nil {
		ps.Relay, ps.RelayFrom = st.Relay.Port, st.Relay.Allow
	}
	for p := range r.acme {
		ps.ACME = append(ps.ACME, p)
	}
	r.pending = pend
	return ps
}

func describe(p proto.InvPort) string {
	s := p.Program
	if s == "" {
		s = "nothing known"
	}
	if p.Unit != "" {
		s += " (" + p.Unit + ")"
	} else if p.UID >= 0 {
		s += " (user " + strconv.Itoa(p.UID) + ")"
	}
	return s
}

// policyDone records how applying the table went: the policy built by policySpec is in force when
// err is nil; otherwise the one in force before stays.
func (a *Agent) policyDone(on bool, err error) {
	r := &a.pol
	r.mu.Lock()
	pend := r.pending
	r.pending = nil
	old := r.status
	now := time.Now().Unix()
	var st *proto.PolicyStatus
	switch {
	case !on && err == nil && pend != nil && pend.err != "":
		st = &proto.PolicyStatus{At: now, Want: pend.want, Error: pend.err}
	case !on && err == nil:
		r.good = nil
		st = nil
	case !on:
		st = old // the table could not change: what was in force is
		if st != nil {
			cp := *st
			cp.Want, cp.Error, cp.At = "", "the port policy could not be turned off: "+err.Error(), now
			st = &cp
		}
	case err != nil:
		st = &proto.PolicyStatus{At: now, Error: "the firewall refused the new rules - the ones in force before stay: " + err.Error()}
		if old != nil {
			st.Rev, st.Ports, st.Entries = old.Rev, old.Ports, old.Entries
		}
		if pend != nil {
			st.Want = pend.want
		}
	default:
		st = &proto.PolicyStatus{At: now}
		if pend != nil {
			st.Ports, st.Entries = pend.ports, pend.entries
			if pend.pol != nil {
				st.Rev = pend.pol.Rev
				if pend.err == "" {
					cp := *pend.pol
					r.good = &cp
				}
			}
			if pend.err != "" {
				st.Want, st.Error = pend.want, pend.err
			}
		}
	}
	r.status = st
	hold := r.hold
	held, holdSet := r.held, r.holdSet
	r.mu.Unlock()
	if hold == nil {
		hold = systemHold{}
	}
	switch {
	case on && err == nil:
		if !holdSet { // once per run of the agent: the file and the unit change only with the agent
			if herr := hold.install(); herr != nil {
				slog.Warn("port policy: the hold at boot could not be set up", "err", herr)
			} else {
				r.mu.Lock()
				r.holdSet = true
				r.mu.Unlock()
			}
		}
		if !held || nft.HoldActive() { // the policy is in force: what was held at boot may come in
			if herr := nft.ReleaseHold(); herr == nil {
				r.mu.Lock()
				r.held = true
				r.mu.Unlock()
			}
		}
	case !on && err == nil && (holdSet || old != nil || !held):
		hold.remove()
		_ = nft.ReleaseHold()
		r.mu.Lock()
		r.holdSet, r.held = false, true
		r.mu.Unlock()
	}
	if !samePolicyStatus(old, st) {
		select {
		case a.kick <- struct{}{}: // the panel hears at once
		default:
		}
	}
}

func samePolicyStatus(a, b *proto.PolicyStatus) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.At, y.At = 0, 0
	bx, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return string(bx) == string(by)
}

// policyLive is what the report says about the port policy.
func (a *Agent) policyLive() (*proto.Inventory, *proto.PolicyStatus) {
	r := &a.pol
	r.mu.Lock()
	defer r.mu.Unlock()
	var st *proto.PolicyStatus
	if r.status != nil {
		cp := *r.status
		cp.Hold = nft.Available() && nft.HoldActive()
		st = &cp
	}
	return r.inv, st
}

// watchPorts looks at what listens every few seconds; a change applies the policy again at once (a
// port whose program stopped closes, one another program took stays closed) and is reported.
func (a *Agent) watchPorts(ctx context.Context) {
	wait := policyEvery
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		a.mu.Lock()
		full := a.full
		a.mu.Unlock()
		on := full != nil && full.Policy != nil
		wait = idleEvery
		if on {
			wait = policyEvery
		}
		if !runtimeOK() || !a.pol.lookAround() {
			continue
		}
		a.hostRules(time.Minute)
		if st := a.current(); st != nil && on {
			a.apply(ctx, st, false) // the policy follows what listens now
		}
		select {
		case a.kick <- struct{}{}:
		default:
		}
	}
}

// acmeListens opens Let's Encrypt's check port in the policy while the agent listens there.
func (a *Agent) acmeListens(port int, open bool) {
	a.pol.mu.Lock()
	if a.pol.acme == nil {
		a.pol.acme = map[int]bool{}
	}
	if open {
		a.pol.acme[port] = true
	} else {
		delete(a.pol.acme, port)
	}
	a.pol.mu.Unlock()
	_ = nft.PolicyACME(port, open) // no policy table: nothing to open
}

// ---------------------------------------------------------------- the hold at boot

// holdHost sets the hold at boot up on the host, and takes it away.
type holdHost interface {
	install() error
	remove()
}

var (
	holdUnitDir   = "/etc/systemd/system"
	holdOpenRCDir = "/etc/init.d"
)

const holdName = "meridian-policy-hold"

func holdPath() string { return filepath.Join(DataDir, "policy-hold.nft") }

type systemHold struct{}

func (systemHold) install() error {
	nftBin, err := exec.LookPath("nft")
	if err != nil {
		return err
	}
	if _, err := writeHoldFile(holdPath(), nft.HoldScript(), 0o600); err != nil {
		return err
	}
	switch initSystem() {
	case "systemd":
		unit := fmt.Sprintf(`[Unit]
Description=Rosélune: hold new connections at boot until the agent applies the port policy
DefaultDependencies=no
Before=network-pre.target
Wants=network-pre.target
After=local-fs.target
ConditionPathExists=%s

[Service]
Type=oneshot
ExecStart=%s -f %s

[Install]
WantedBy=sysinit.target
`, holdPath(), nftBin, holdPath())
		changed, err := writeHoldFile(filepath.Join(holdUnitDir, holdName+".service"), unit, 0o644)
		if err != nil {
			return err
		}
		if changed {
			_ = exec.Command("systemctl", "daemon-reload").Run()
		}
		return exec.Command("systemctl", "enable", holdName+".service").Run()
	case "openrc":
		script := fmt.Sprintf(`#!/sbin/openrc-run
# written by meridian-agent: hold new connections at boot until the agent applies the port policy
description="Rosélune port policy hold"
depend() {
	before net
	after localmount
}
start() {
	[ -f %s ] || return 0
	%s -f %s
}
`, holdPath(), nftBin, holdPath())
		if _, err := writeHoldFile(filepath.Join(holdOpenRCDir, holdName), script, 0o755); err != nil {
			return err
		}
		return exec.Command("rc-update", "add", holdName, "boot").Run()
	}
	return errors.New("no init system the hold could run at boot")
}

func (systemHold) remove() {
	os.Remove(holdPath())
	switch initSystem() {
	case "systemd":
		p := filepath.Join(holdUnitDir, holdName+".service")
		if isFile(p) {
			_ = exec.Command("systemctl", "disable", holdName+".service").Run()
			os.Remove(p)
			_ = exec.Command("systemctl", "daemon-reload").Run()
		}
	case "openrc":
		p := filepath.Join(holdOpenRCDir, holdName)
		if isFile(p) {
			_ = exec.Command("rc-update", "del", holdName, "boot").Run()
			os.Remove(p)
		}
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func initSystem() string {
	if pathExists("/run/systemd/system") {
		return "systemd"
	}
	if pathExists("/run/openrc") && pathExists("/sbin/openrc-run") {
		return "openrc"
	}
	return ""
}

// writeHoldFile replaces path with content atomically; it reports whether anything changed.
func writeHoldFile(path, content string, mode os.FileMode) (bool, error) {
	if old, err := os.ReadFile(path); err == nil && string(old) == content {
		return false, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}
