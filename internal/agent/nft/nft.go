// Package nft owns the agent's nftables table ("inet meridian"): kernel port forwarding with exact
// per-rule byte counters, NAT for WireGuard clients, traffic counters for realm forwards, and
// manual IP blocks. The whole table is replaced in one atomic nft transaction; established
// connections keep flowing because conntrack keeps their NAT mappings.
package nft

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"meridian/internal/proto"
)

const (
	Table    = "meridian"
	markBase = 0x4d520000 // forward marks: base + forward id
)

// WGNat describes one WireGuard interface whose clients are NATed to the internet: from SNAT when
// set (the protocol's own address), else from the outgoing interface's address. A Subnet6 routes
// IPv6 too.
type WGNat struct {
	NodeID  int64
	Iface   string
	Subnet4 string
	Subnet6 string
	SNAT    string
}

// WGMark marks connections from WireGuard clients so the agent can read just those from conntrack.
const WGMark = 0x4d570000

// DirectMark marks the sockets of the outbounds users reach the internet through (Xray's "freedom"
// outbounds). The kernel refuses such connections to this host itself and to anything that is not the
// public internet - loopback (the Xray API), private and link-local networks, cloud metadata - whether
// the user asked for an address or for a name that resolves there.
const DirectMark = 0x4d580000

// BlockPageMark marks the two Xray outbounds that carry blocked web pages to the agent's block-page
// service (internal/agent/blockpage). Such a connection reaches the service's loopback ports
// (Spec.BlockPage) and nothing else - not even while the service is not running.
const BlockPageMark = 0x4d590000

// noReach4 and noReach6 are what users may never reach through the server (with the host's own
// addresses, which are refused by interface: they go out through "lo").
var (
	noReach4 = []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3"}
	noReach6 = []string{"::/127", "fc00::/7", "fe80::/10", "ff00::/8"}
)

// Spec is everything the table should contain.
type Spec struct {
	Forwards []proto.Forward
	WG       []WGNat
	Blocked  []string
	// ports the host serves (proxies, WireGuard, forwards) - blocked IPs are dropped only there,
	// so a mistaken block can never lock anyone out of SSH
	TCPPorts []int
	UDPPorts []int
	// LocalOnly are loopback TCP ports of control endpoints that only root may connect to
	LocalOnly []int
	// BlockPage are the block-page service's loopback ports, the only ones BlockPageMark reaches
	BlockPage []int
	// Geo is the country rule; nil = none
	Geo *GeoSpec
	// Hysteria are the Hysteria2 nodes: their port hopping ranges are redirected to their ports
	// (hop.go); hops are those ranges once checked
	Hysteria []proto.HyNode
	hops     []Hop
	// Speed are users' speed limits (speed.go): their devices' addresses come with SetSpeedIPs.
	// XrayTCP/XrayUDP are Xray's ports, the only ones address-based limits apply to; WGSpeed the
	// limited users' WireGuard tunnel addresses
	Speed            []proto.SpeedLimit
	XrayTCP, XrayUDP []int
	WGSpeed          []WGSpeed
	// Solo are the ports of mieru, Snell and AnyTLS users (solo.go): counted per port, and refusing new
	// connections while the user is in grace
	Solo []SoloPort
	// SoloUID is the account those users' servers run as (0 = none here): its new connections to
	// this host and to private networks are refused like DirectMark's - except DNS to Resolvers, the
	// name servers the host uses (often on loopback or the provider's private network)
	SoloUID   int
	Resolvers []string
	// SSHBlocked are addresses refused on the SSH server's ports (SSHPorts; 22 when there are none):
	// those that kept guessing passwords, blocked on the supervisor's request (agent/protect)
	SSHBlocked []string
	SSHPorts   []int
	// Allow is the IP allowlist for the host's own ports (allow.go); nil = none
	Allow *AllowSpec
	// Users: the services take new connections only from users' registered addresses (allow.go); nil = off
	Users *UsersSpec
	// Policy is the port policy (policy.go); nil = off
	Policy *PolicySpec
	// FwdGroups are the speed limits users' forwarding rules share (userfwd.go)
	FwdGroups []proto.FwdGroup
}

// GeoSpec limits who may reach the services, by address list: Allow = only these networks,
// otherwise these networks are refused. Except always gets in (private networks are added here).
type GeoSpec struct {
	Allow  bool
	V4, V6 []string // "a.b.c.d", "a.b.c.d/n" or "a.b.c.d-e.f.g.h" (and the IPv6 forms)
	Except []string // addresses or networks
}

// privateNets are never subject to the country rule: local networks, loopback, tunnels.
var privateNets = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "127.0.0.0/8",
	"169.254.0.0/16", "fc00::/7", "fe80::/10", "::1/128"}

// geoElem checks one list element and says its family.
func geoElem(s string) (string, bool) {
	if from, to, ok := strings.Cut(s, "-"); ok {
		a, err1 := netip.ParseAddr(from)
		b, err2 := netip.ParseAddr(to)
		if err1 != nil || err2 != nil || a.Zone() != "" || b.Zone() != "" || a.Is4() != b.Is4() || b.Less(a) {
			return "", false
		}
		return map[bool]string{true: "4", false: "6"}[a.Is4()], true
	}
	if p, err := netip.ParsePrefix(s); err == nil {
		return map[bool]string{true: "4", false: "6"}[p.Addr().Is4()], true
	}
	if a, err := netip.ParseAddr(s); err == nil && a.Zone() == "" {
		return map[bool]string{true: "4", false: "6"}[a.Unmap().Is4()], true
	}
	return "", false
}

// GeoCounts says how many list entries are usable (the rest are dropped as malformed).
func (g *GeoSpec) clean() (v4, v6, ex4, ex6 []string) {
	for _, list := range [][]string{g.V4, g.V6} {
		for _, e := range list {
			switch fam, ok := geoElem(e); {
			case ok && fam == "4":
				v4 = append(v4, e)
			case ok:
				v6 = append(v6, e)
			}
		}
	}
	for _, e := range append(append([]string{}, privateNets...), g.Except...) {
		fam, ok := geoElem(e)
		if !ok {
			continue
		}
		if a, err := netip.ParseAddr(e); err == nil {
			e = a.Unmap().String()
		}
		if fam == "4" {
			ex4 = append(ex4, e)
		} else {
			ex6 = append(ex6, e)
		}
	}
	return
}

type Counter struct {
	Up, Down, Conns int64
}

type Engine struct {
	mu         sync.Mutex
	applied    string
	hopFailed  string // a table with port hopping the host refused, and why (it applies without them)
	hopErr     error
	last       map[string][2]uint64 // comment -> bytes, packets at last read
	pending    map[int64]*Counter   // deltas not yet collected
	resolved   map[string][]netip.Addr
	resolvedAt time.Time
	geoDrops   int64                 // packets the country rule dropped, not yet collected
	adopt      bool                  // no saved baselines: counters met at the first read were counted already
	speed      []proto.SpeedLimit    // the limits in the table now
	speedWant  map[string][]string   // speed set -> the addresses it should hold
	speedHave  map[string][]string   // ... and holds (nil: not known, filled again)
	soloDelta  map[[2]int64][2]int64 // mieru/Snell user (node, sub) -> bytes up, down not yet collected
	// users' forwarding rules (userfwd.go): the host's addresses, how each rule runs, and what each
	// kernel forward's connections depend on - for the table rendered last, and the one applied
	localList []netip.Addr
	localAt   time.Time
	nextState map[int64]proto.FwdState
	nextSigs  map[int64]string
	fwdState  map[int64]proto.FwdState
	fwdSigs   map[int64]string
}

// Baseline is where each counter stood at the last read.
func (e *Engine) Baseline() map[string][2]uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string][2]uint64, len(e.last))
	for k, v := range e.last {
		out[k] = v
	}
	return out
}

// Restore goes on from saved baselines. Without any (nil), the counters at the first read count as
// already reported: the table runs across agent restarts.
func (e *Engine) Restore(last map[string][2]uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if last == nil {
		e.adopt = true
		return
	}
	for k, v := range last {
		e.last[k] = v
	}
}

func New() *Engine {
	return &Engine{last: map[string][2]uint64{}, pending: map[int64]*Counter{}, resolved: map[string][]netip.Addr{}}
}

// Available reports whether nft is installed.
func Available() bool {
	_, err := exec.LookPath("nft")
	return err == nil
}

// Apply installs spec. Unchanged specs cost nothing.
func (e *Engine) Apply(spec Spec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	hops, bad := Hops(spec.Hysteria)
	spec.hops, bad = cleanHops(spec, hops, bad)
	err := e.apply(spec)
	if len(bad) > 0 {
		err = errors.Join(err, errors.New(strings.Join(bad, "; ")))
	}
	return err
}

// apply installs a spec whose hopping ranges were checked. A host that refuses the table with port
// hopping in it (a kernel without the fib expression) gets everything else, and the reason.
func (e *Engine) apply(spec Spec) error {
	if len(spec.hops) > 0 {
		with := e.render(spec)
		if with == e.hopFailed {
			spec.hops = nil
			return errors.Join(e.applyOnce(spec), e.hopErr)
		}
		err := e.applyOnce(spec)
		if err == nil || !Available() {
			return err
		}
		spec.hops = nil
		if err := e.applyOnce(spec); err != nil {
			return err // nftables itself fails, not port hopping
		}
		e.hopFailed, e.hopErr = with, fmt.Errorf("port hopping does not work on this server: %w", err)
		return e.hopErr
	}
	return e.applyOnce(spec)
}

func (e *Engine) applyOnce(spec Spec) error {
	spec.Speed = speedOK(spec.Speed)
	essential := len(spec.Forwards) > 0 || len(spec.WG) > 0 || len(spec.Blocked) > 0 || spec.Geo != nil || len(spec.hops) > 0 ||
		len(spec.Speed) > 0 || len(spec.SSHBlocked) > 0 || spec.Allow != nil || spec.Users != nil || spec.Policy != nil
	if !essential && !Available() {
		return nil // the loopback guard alone is a hardening extra, not worth an error without nft
	}
	empty := !essential && len(uniqPorts(spec.LocalOnly)) == 0
	if empty {
		if e.applied != "" || tableExists() {
			e.readCounters()
			run("delete table inet " + Table + "\n")
			e.applied, e.speed = "", nil
			e.last, e.adopt = map[string][2]uint64{}, false // the next table counts from zero
		}
		e.fwdState = nil
		if len(e.fwdSigs) > 0 {
			e.cutStale(map[int64]string{}) // the forwards' connections end with them
		}
		return nil
	}
	if !Available() {
		return fmt.Errorf("nftables (nft) is not installed - install the nftables package")
	}
	text := e.render(spec)
	if text == e.applied && tableExists() {
		e.fwdState = e.nextState
		return e.syncSpeed()
	}
	if needsForwarding(spec) {
		enableForwarding(needsForwarding6(spec))
	}
	e.readCounters() // keep the counts gathered under the old rules
	script := "add table inet " + Table + "\ndelete table inet " + Table + "\n" + text
	if err := run(script); err != nil {
		return err
	}
	e.applied = text
	e.last, e.adopt = map[string][2]uint64{}, false // a new table counts from zero
	e.fwdState = e.nextState
	e.cutStale(e.nextSigs) // connections of forwards gone or now leading elsewhere end (userfwd.go)
	ensureForwardAccept(spec)
	// a new table starts with empty speed sets: the devices known now go back in
	e.speed, e.speedHave = spec.Speed, nil
	keep := map[string][]string{}
	for _, l := range spec.Speed {
		for _, v6 := range []bool{false, true} {
			keep[speedSet(l.Sub, v6)] = e.speedWant[speedSet(l.Sub, v6)]
		}
	}
	e.speedWant = keep
	return e.syncSpeed()
}

func needsForwarding(spec Spec) bool {
	for _, f := range spec.Forwards {
		if f.Engine != "realm" {
			return true
		}
	}
	return len(spec.WG) > 0
}

// needsForwarding6 says whether a WireGuard interface routes IPv6.
func needsForwarding6(spec Spec) bool {
	for _, g := range spec.WG {
		if g.Subnet6 != "" {
			return true
		}
	}
	return false
}

// Remove deletes the table (decommission).
func (e *Engine) Remove() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if tableExists() {
		run("delete table inet " + Table + "\n")
	}
	e.applied = ""
}

func (e *Engine) resolve(host string) []netip.Addr {
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return []netip.Addr{a.Unmap()}
	}
	if time.Since(e.resolvedAt) > 5*time.Minute {
		e.resolved = map[string][]netip.Addr{}
		e.resolvedAt = time.Now()
	}
	if v, ok := e.resolved[host]; ok {
		return v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	var out []netip.Addr
	have4, have6 := false, false
	for _, ip := range ips {
		ip = ip.Unmap()
		if ip.Is4() && !have4 {
			out, have4 = append(out, ip), true
		}
		if ip.Is6() && !have6 {
			out, have6 = append(out, ip), true
		}
	}
	e.resolved[host] = out
	return out
}

// Refresh re-resolves domain targets; it reports whether any address changed.
func (e *Engine) Refresh(spec Spec) error {
	e.mu.Lock()
	e.resolvedAt = time.Time{}
	e.mu.Unlock()
	return e.Apply(spec)
}

func comment(id int64, what string) string { return fmt.Sprintf("f%d:%s", id, what) }

func (e *Engine) render(spec Spec) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...); b.WriteByte('\n') }
	var blk4, blk6 []string
	for _, s := range spec.Blocked {
		if p, err := netip.ParsePrefix(s); err == nil {
			if p.Addr().Is4() {
				blk4 = append(blk4, p.Masked().String())
			} else {
				blk6 = append(blk6, p.Masked().String())
			}
		} else if a, err := netip.ParseAddr(s); err == nil {
			if a.Unmap().Is4() {
				blk4 = append(blk4, a.Unmap().String())
			} else {
				blk6 = append(blk6, a.String())
			}
		}
	}
	tcp, udp := uniqPorts(spec.TCPPorts), uniqPorts(spec.UDPPorts)
	var fwds []proto.Forward
	for _, f := range spec.Forwards {
		if f.ListenPort > 0 && f.ListenPort < 65536 {
			fwds = append(fwds, f)
		}
	}
	spec.Forwards = fwds
	var wgs []WGNat
	for _, g := range spec.WG {
		if ifaceRE.MatchString(g.Iface) {
			if p, err := netip.ParsePrefix(g.Subnet4); err != nil || !p.Addr().Is4() {
				g.Subnet4 = ""
			}
			if p, err := netip.ParsePrefix(g.Subnet6); err != nil || !p.Addr().Is6() {
				g.Subnet6 = ""
			}
			if a, err := netip.ParseAddr(g.SNAT); err != nil || !a.IsGlobalUnicast() {
				g.SNAT = ""
			}
			wgs = append(wgs, g)
		}
	}
	spec.WG = wgs
	// ownTCP/ownUDP are the ports a program here listens on. A kernel forward's port has no socket, so
	// the kernel may give it to one of this host's own connections as its source port: it is a service
	// port only for what comes in (its replies take the forward path, guard_fwd).
	ownTCP, ownUDP := slices.Clone(tcp), slices.Clone(udp)
	for _, f := range spec.Forwards {
		realm := f.Engine == "realm"
		if strings.Contains(f.Network, "tcp") {
			tcp = uniqPorts(append(tcp, f.ListenPort))
			if realm {
				ownTCP = uniqPorts(append(ownTCP, f.ListenPort))
			}
		}
		if strings.Contains(f.Network, "udp") {
			udp = uniqPorts(append(udp, f.ListenPort))
			if realm {
				ownUDP = uniqPorts(append(ownUDP, f.ListenPort))
			}
		}
	}

	w("table inet %s {", Table)
	// every item in a set ends with ";": nft before 1.1 refuses "{ type inet_service }"
	w("  set block4 { type ipv4_addr; flags interval; auto-merge;%s }", elems(blk4))
	w("  set block6 { type ipv6_addr; flags interval; auto-merge;%s }", elems(blk6))
	w("  set svc_tcp { type inet_service;%s }", elemsInt(tcp))
	if len(spec.hops) > 0 { // ranges: an interval set, a range may hold the protocol's own port
		w("  set svc_udp { type inet_service; flags interval; auto-merge;%s }", udpElems(udp, spec.hops))
	} else {
		w("  set svc_udp { type inet_service;%s }", elemsInt(udp))
	}
	w("  set own_tcp { type inet_service;%s }", elemsInt(ownTCP))
	w("  set own_udp { type inet_service;%s }", elemsInt(ownUDP))
	w("  set noreach4 { type ipv4_addr; flags interval;%s }", elems(append([]string{}, noReach4...)))
	w("  set noreach6 { type ipv6_addr; flags interval;%s }", elems(append([]string{}, noReach6...)))
	ssh4, ssh6 := splitAddrs(spec.SSHBlocked)
	sshPorts := uniqPorts(spec.SSHPorts)
	if len(sshPorts) == 0 {
		sshPorts = []int{22}
	}
	if len(ssh4)+len(ssh6) > 0 {
		w("  set sshblock4 { type ipv4_addr;%s }", elems(ssh4))
		w("  set sshblock6 { type ipv6_addr;%s }", elems(ssh6))
		w("  set ssh_ports { type inet_service;%s }", elemsInt(sshPorts))
	}
	if spec.Users != nil {
		renderUsersSets(w, spec.Users)
		var ifaces []string
		for _, g := range spec.WG {
			ifaces = append(ifaces, g.Iface)
		}
		renderUsersChain(w, ifaces)
	}
	speed := speedOK(spec.Speed)
	renderSpeed(w, speed, spec.XrayTCP, spec.XrayUDP)
	renderUserFwdObjects(w, spec) // users' forwarding rules: shared limits, who may connect (userfwd.go)
	if spec.Geo != nil {
		v4, v6, ex4, ex6 := spec.Geo.clean()
		w("  set geo4 { type ipv4_addr; flags interval; auto-merge;%s }", bigElems(v4))
		w("  set geo6 { type ipv6_addr; flags interval; auto-merge;%s }", bigElems(v6))
		w("  set geoex4 { type ipv4_addr; flags interval; auto-merge;%s }", elems(ex4))
		w("  set geoex6 { type ipv6_addr; flags interval; auto-merge;%s }", elems(ex6))
		// the country rule: exceptions first, then refuse what the rule says
		in, out := "!= ", "!= "
		if !spec.Geo.Allow {
			in, out = "", ""
		}
		w("  chain geo_in {")
		w("    ip saddr @geoex4 return")
		w("    ip6 saddr @geoex6 return")
		w("    meta nfproto ipv4 ip saddr %s@geo4 counter drop comment \"geo:in\"", in)
		w("    meta nfproto ipv6 ip6 saddr %s@geo6 counter drop comment \"geo:in\"", in)
		w("  }")
		// nothing flows back either, so connections already open when the rule changed stop at once
		w("  chain geo_out {")
		w("    ip daddr @geoex4 return")
		w("    ip6 daddr @geoex6 return")
		w("    meta nfproto ipv4 ip daddr %s@geo4 counter drop", out)
		w("    meta nfproto ipv6 ip6 daddr %s@geo6 counter drop", out)
		w("  }")
	}

	// blocked IPs never reach any of our services or forwards
	w("  chain guard {")
	w("    type filter hook prerouting priority -150; policy accept;")
	// replies to this host's own connections are not visitors, whatever port they come back to (a
	// forward's, which the kernel may hand out as a source port, or one a forward's masquerade chose).
	// A connection a service starts itself is checked on its way out, where it is refused before
	// it exists.
	w("    ct direction reply return")
	if spec.Users != nil { // services for users' registered addresses only (allow.go)
		w("    ct state new jump users_in")
	}
	if len(ssh4)+len(ssh6) > 0 { // addresses that kept guessing SSH passwords, blocked on request
		w("    ip saddr @sshblock4 tcp dport @ssh_ports counter drop comment \"ssh-block\"")
		w("    ip6 saddr @sshblock6 tcp dport @ssh_ports counter drop comment \"ssh-block\"")
	}
	w("    ip saddr @block4 tcp dport @svc_tcp counter drop")
	w("    ip saddr @block4 udp dport @svc_udp counter drop")
	w("    ip6 saddr @block6 tcp dport @svc_tcp counter drop")
	w("    ip6 saddr @block6 udp dport @svc_udp counter drop")
	userFwdGuard(w, spec) // users' rules take only the addresses they chose (userfwd.go)
	if spec.Geo != nil {
		w("    tcp dport @svc_tcp jump geo_in")
		w("    udp dport @svc_udp jump geo_in")
	}
	speedRulesIn(w, speed, spec.Solo) // users' speed limits, what their devices send (speed.go)
	soloRulesIn(w, spec.Solo)         // mieru and Snell users' ports: counted, and closed to new connections in grace (solo.go)
	w("  }")
	// ...and nothing flows back to them either, so open sessions (QUIC especially, whose large
	// windows would let a server keep sending until its idle timeout) stop at once
	w("  chain guard_out {")
	w("    type filter hook output priority -150; policy accept;")
	w("    ip daddr @block4 tcp sport @own_tcp counter drop")
	w("    ip daddr @block4 udp sport @own_udp counter drop")
	w("    ip6 daddr @block6 tcp sport @own_tcp counter drop")
	w("    ip6 daddr @block6 udp sport @own_udp counter drop")
	if spec.Geo != nil {
		w("    tcp sport @own_tcp jump geo_out")
		w("    udp sport @own_udp jump geo_out")
	}
	speedRulesOut(w, speed, spec.Solo) // ...and what they receive
	soloRulesOut(w, spec.Solo)
	w("  }")
	w("  chain guard_fwd {")
	w("    type filter hook forward priority -150; policy accept;")
	w("    ip daddr @block4 ct mark and 0xffff0000 == 0x%08x counter drop", markBase)
	w("    ip6 daddr @block6 ct mark and 0xffff0000 == 0x%08x counter drop", markBase)
	if spec.Geo != nil {
		w("    ct mark and 0xffff0000 == 0x%08x ct direction reply jump geo_out", markBase)
	}
	speedRulesFwd(w, speed, spec.WGSpeed) // WireGuard users' speed limits, by their tunnel addresses
	w("  }")

	w("  chain prerouting {")
	w("    type nat hook prerouting priority dstnat; policy accept;")
	e.nextState, e.nextSigs = map[int64]proto.FwdState{}, map[int64]string{}
	for _, f := range spec.Forwards {
		if f.Engine == "realm" {
			continue
		}
		_, ps, err := net.SplitHostPort(f.Target)
		if err != nil {
			continue
		}
		pn, err := strconv.Atoi(ps)
		if err != nil || pn < 1 || pn > 65535 {
			continue
		}
		port := strconv.Itoa(pn)
		mark := fmt.Sprintf("0x%08x", markBase+uint32(f.ID&0xffff))
		addrs, why := e.fwdAddrs(f) // a user's rule: only where it may lead (userfwd.go)
		e.nextSigs[f.ID] = fwdSig(f, addrs)
		if f.Group > 0 {
			st := proto.FwdState{ID: f.ID, Error: why}
			for _, a := range addrs {
				st.Addrs = append(st.Addrs, a.String())
			}
			e.nextState[f.ID] = st
		}
		for _, ip := range addrs {
			fam, l3 := "ipv4", "ip"
			to := ip.String() + ":" + port
			if ip.Is6() {
				fam, l3, to = "ipv6", "ip6", "["+ip.String()+"]:"+port
			}
			for _, proto := range []string{"tcp", "udp"} {
				if !strings.Contains(f.Network, proto) {
					continue
				}
				w("    meta nfproto %s %s dport %d counter ct mark set %s dnat %s to %s comment %q", fam, proto,
					f.ListenPort, mark, l3, to, comment(f.ID, "conn"))
			}
		}
	}
	for _, h := range spec.hops {
		w("    %s", hopRule(h))
	}
	w("  }")

	w("  chain postrouting {")
	w("    type nat hook postrouting priority srcnat; policy accept;")
	for _, f := range spec.Forwards {
		if f.Engine == "realm" {
			continue
		}
		w("    ct mark 0x%08x masquerade", markBase+uint32(f.ID&0xffff))
	}
	for _, g := range spec.WG {
		snat, _ := netip.ParseAddr(g.SNAT)
		if g.Subnet4 != "" {
			if snat.Is4() {
				w("    ip saddr %s oifname != %q snat ip to %s", g.Subnet4, g.Iface, snat)
			} else {
				w("    ip saddr %s oifname != %q masquerade", g.Subnet4, g.Iface)
			}
		}
		if g.Subnet6 != "" {
			if snat.Is6() {
				w("    ip6 saddr %s oifname != %q snat ip6 to %s", g.Subnet6, g.Iface, snat)
			} else {
				w("    ip6 saddr %s oifname != %q masquerade", g.Subnet6, g.Iface)
			}
		}
	}
	w("  }")

	w("  chain forward {")
	w("    type filter hook forward priority filter - 5; policy accept;")
	limited := map[int64]bool{}
	for _, g := range fwdGroupsOK(spec.FwdGroups) {
		limited[g.ID] = true
	}
	for _, f := range spec.Forwards {
		if f.Engine == "realm" {
			continue
		}
		userFwdLimits(w, f, limited) // a user's rules share their authorization's speed (userfwd.go)
		mark := markBase + uint32(f.ID&0xffff)
		w("    ct mark 0x%08x ct direction original counter comment %q", mark, comment(f.ID, "up"))
		w("    ct mark 0x%08x ct direction reply counter comment %q", mark, comment(f.ID, "down"))
		w("    ct mark 0x%08x accept", mark)
	}
	for _, g := range spec.WG {
		// WireGuard clients reach the internet, never the provider's network, metadata or each other
		w("    iifname %q ip daddr @noreach4 counter reject", g.Iface)
		w("    iifname %q ip6 daddr @noreach6 counter reject", g.Iface)
		w("    iifname %q ct state new ct mark set 0x%08x", g.Iface, WGMark+uint32(g.NodeID&0xffff))
		w("    iifname %q accept", g.Iface)
		w("    oifname %q ct state established,related accept", g.Iface)
	}
	w("  }")

	// realm listens itself: count what passes its port in and out
	w("  chain input {")
	w("    type filter hook input priority filter - 5; policy accept;")
	userFwdInput(w, spec) // a user's rule never reaches this host itself (userfwd.go)
	for _, g := range spec.WG {
		if g.Subnet4 != "" { // the logging DNS resolver answers WireGuard clients only
			w("    ip daddr %s meta l4proto { tcp, udp } th dport 53 iifname != %q drop", g.Subnet4, g.Iface)
		}
		// ...and is all of this host they may use: none of its other services
		w("    iifname %q meta l4proto { tcp, udp } th dport != 53 counter reject", g.Iface)
	}
	for _, f := range spec.Forwards {
		if f.Engine != "realm" {
			continue
		}
		for _, proto := range []string{"tcp", "udp"} {
			if strings.Contains(f.Network, proto) {
				w("    %s dport %d ct state new counter comment %q", proto, f.ListenPort, comment(f.ID, "conn"))
				w("    %s dport %d counter comment %q", proto, f.ListenPort, comment(f.ID, "up"))
			}
		}
	}
	w("  }")
	if spec.Allow != nil { // the IP allowlist for the host's own ports (allow.go)
		var ifaces []string
		for _, g := range spec.WG {
			ifaces = append(ifaces, g.Iface)
		}
		renderAllow(w, spec.Allow, ifaces)
	}
	if spec.Policy != nil { // the port policy: nothing new comes in but what it lets in (policy.go)
		var ifaces []string
		for _, g := range spec.WG {
			ifaces = append(ifaces, g.Iface)
		}
		renderPolicy(w, spec.Policy, ifaces)
	}
	soloOutChain(w, spec)
	w("  chain output {")
	w("    type filter hook output priority filter - 5; policy accept;")
	if local := uniqPorts(spec.LocalOnly); len(local) > 0 {
		w("    oifname \"lo\" tcp dport { %s } meta skuid != 0 counter reject with tcp reset", joinInts(local))
	}
	// blocked web pages reach the block-page service and nothing else (see BlockPageMark)
	if bp := uniqPorts(spec.BlockPage); len(bp) > 0 {
		w("    meta mark 0x%08x oifname \"lo\" ip daddr 127.0.0.1 tcp dport { %s } accept", BlockPageMark, joinInts(bp))
	}
	w("    meta mark 0x%08x counter reject", BlockPageMark)
	// what users ask the proxies for never reaches this host or a private network (see DirectMark)
	w("    meta mark 0x%08x oifname \"lo\" counter reject", DirectMark)
	w("    meta mark 0x%08x ip daddr @noreach4 counter reject", DirectMark)
	w("    meta mark 0x%08x ip6 daddr @noreach6 counter reject", DirectMark)
	if spec.SoloUID > 0 { // the users' own servers, the same (solo.go); what they answer is not new
		w("    meta skuid %d ct state new jump solo_out", spec.SoloUID)
	}
	for _, f := range spec.Forwards {
		if f.Engine != "realm" {
			continue
		}
		for _, proto := range []string{"tcp", "udp"} {
			if strings.Contains(f.Network, proto) {
				w("    %s sport %d counter comment %q", proto, f.ListenPort, comment(f.ID, "down"))
			}
		}
	}
	w("  }")
	w("}")
	return b.String()
}

// bigElems writes a long element list across lines.
func bigElems(list []string) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(" elements = {")
	for i, e := range list {
		if i%48 == 0 {
			b.WriteString("\n    ")
		}
		b.WriteString(e)
		if i < len(list)-1 {
			b.WriteString(", ")
		}
	}
	b.WriteString("\n  };")
	return b.String()
}

func elems(list []string) string {
	if len(list) == 0 {
		return ""
	}
	sort.Strings(list)
	return " elements = { " + strings.Join(list, ", ") + " };"
}

var ifaceRE = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

func joinInts(list []int) string {
	s := make([]string, len(list))
	for i, p := range list {
		s[i] = strconv.Itoa(p)
	}
	return strings.Join(s, ", ")
}

func elemsInt(list []int) string {
	if len(list) == 0 {
		return ""
	}
	s := make([]string, len(list))
	for i, p := range list {
		s[i] = strconv.Itoa(p)
	}
	return " elements = { " + strings.Join(s, ", ") + " };"
}

func uniqPorts(in []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, p := range in {
		if p > 0 && p < 65536 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Ints(out)
	return out
}

// ---------------------------------------------------------------- counters

// ruleCounters reads the table's rule counters, summed by comment: from the kernel (kernel_linux.go),
// or from nft's listing where that does not work.
var ruleCounters = func() (map[string][2]uint64, bool) {
	if sums, err := kernelRules(Table); err == nil {
		return sums, true
	}
	out, err := exec.Command("nft", "-j", "list", "table", "inet", Table).Output()
	if err != nil {
		return nil, false
	}
	return parseRules(out)
}

// parseRules reads the counters of a table as `nft -j` lists it.
func parseRules(out []byte) (map[string][2]uint64, bool) {
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return nil, false
	}
	sums := map[string][2]uint64{}
	for _, item := range doc.Nftables {
		raw, ok := item["rule"]
		if !ok {
			continue
		}
		var rule struct {
			Comment string           `json:"comment"`
			Expr    []map[string]any `json:"expr"`
		}
		if json.Unmarshal(raw, &rule) != nil || rule.Comment == "" {
			continue
		}
		for _, ex := range rule.Expr {
			if c, ok := ex["counter"].(map[string]any); ok {
				by, _ := c["bytes"].(float64)
				pk, _ := c["packets"].(float64)
				s := sums[rule.Comment]
				s[0] += uint64(by)
				s[1] += uint64(pk)
				sums[rule.Comment] = s
			}
		}
	}
	return sums, true
}

// readCounters folds the current counter values into pending deltas. Caller holds e.mu.
func (e *Engine) readCounters() {
	sums, ok := ruleCounters()
	if !ok {
		return
	}
	adopt := e.adopt
	e.adopt = false
	for key, cur := range sums {
		prev, known := e.last[key]
		if !known && adopt {
			e.last[key] = cur
			continue
		}
		if cur[0] < prev[0] || cur[1] < prev[1] {
			prev = [2]uint64{} // counters were reset
		}
		if key == "geo:in" {
			e.geoDrops += int64(cur[1] - prev[1])
			e.last[key] = cur
			continue
		}
		if strings.HasPrefix(key, "u") { // a mieru or Snell user's port (solo.go)
			e.soloCount(key, cur[0]-prev[0], cur[1]-prev[1])
			e.last[key] = cur
			continue
		}
		var id int64
		var what string
		if _, err := fmt.Sscanf(strings.Replace(key, ":", " ", 1), "f%d %s", &id, &what); err != nil {
			continue
		}
		c := e.pending[id]
		if c == nil {
			c = &Counter{}
			e.pending[id] = c
		}
		switch what {
		case "up":
			c.Up += int64(cur[0] - prev[0])
		case "down":
			c.Down += int64(cur[0] - prev[0])
		case "conn":
			c.Conns += int64(cur[1] - prev[1])
		}
		e.last[key] = cur
	}
}

// Take returns per-forward byte and connection deltas since the last call.
func (e *Engine) Take() map[int64]Counter { return e.TakeAll().Forwards }

// Counts is everything the table counted since the last call.
type Counts struct {
	Forwards map[int64]Counter
	Solo     map[[2]int64][2]int64 // node, user -> up, down
	GeoDrops int64
}

// TakeAll is Take, TakeSolo and TakeGeoDrops with one reading of the counters: what a report needs.
func (e *Engine) TakeAll() Counts {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.applied != "" {
		e.readCounters()
	}
	c := Counts{Forwards: map[int64]Counter{}, Solo: e.soloDelta, GeoDrops: e.geoDrops}
	for id, f := range e.pending {
		if f.Up != 0 || f.Down != 0 || f.Conns != 0 {
			c.Forwards[id] = *f
		}
	}
	e.pending, e.soloDelta, e.geoDrops = map[int64]*Counter{}, nil, 0
	return c
}

// Active says whether Rosélune's table is in force on this host: applied by this engine, or left by
// the agent that ran before a restart (a table outlives the agent, not the host's reboot).
func (e *Engine) Active() bool {
	return e.applied != "" || tableExists()
}

// ---------------------------------------------------------------- host plumbing

// Present says whether the kernel holds Rosélune's table now (Active trusts what the agent applied).
func Present() bool { return Available() && tableExists() }

func tableExists() bool { return tableNamed(Table) }

func tableNamed(name string) bool {
	if there, err := kernelTable(name); err == nil {
		return there
	}
	return exec.Command("nft", "list", "table", "inet", name).Run() == nil
}

// run hands nft a script (tests replace it).
var run = runNft

func runNft(script string) error {
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("nft: %s", strings.TrimSpace(stderr.String()))
	}
	return nil
}

// enableForwarding turns on IPv4 forwarding now and on boot, and IPv6 forwarding when a WireGuard
// interface routes IPv6. A router ignores router advertisements - and a host that learns its IPv6
// route from them would lose it - so every interface that takes them is told to keep taking them
// (accept_ra 2) first. Once on, IPv6 forwarding stays on.
func enableForwarding(v6 bool) {
	_ = os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1\n"), 0o644)
	_ = os.WriteFile("/proc/sys/net/netfilter/nf_conntrack_acct", []byte("1\n"), 0o644)
	conf := "# written by meridian-agent\nnet.ipv4.ip_forward = 1\nnet.netfilter.nf_conntrack_acct = 1\n"
	old, _ := os.ReadFile("/etc/sysctl.d/99-meridian.conf")
	if v6 || strings.Contains(string(old), "net.ipv6.conf.all.forwarding") {
		if fileExists("/proc/sys/net/ipv6/conf/all/forwarding") {
			dirs, _ := filepath.Glob("/proc/sys/net/ipv6/conf/*")
			for _, d := range dirs {
				name := filepath.Base(d)
				if name == "all" || name == "lo" || strings.HasPrefix(name, "uwg") || !ifaceRE.MatchString(name) {
					continue
				}
				if b, err := os.ReadFile(d + "/accept_ra"); err == nil && strings.TrimSpace(string(b)) != "0" {
					_ = os.WriteFile(d+"/accept_ra", []byte("2\n"), 0o644)
					conf += "net.ipv6.conf." + name + ".accept_ra = 2\n"
				}
			}
			_ = os.WriteFile("/proc/sys/net/ipv6/conf/all/forwarding", []byte("1\n"), 0o644)
			conf += "net.ipv6.conf.all.forwarding = 1\n"
		}
	}
	if string(old) != conf {
		_ = os.WriteFile("/etc/sysctl.d/99-meridian.conf", []byte(conf), 0o644)
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ensureForwardAccept handles hosts whose iptables FORWARD policy is DROP (Docker sets that): our
// own accept cannot override a drop in another table, so we add explicit accepts there.
func ensureForwardAccept(spec Spec) {
	ensureForwardAcceptWith("iptables", spec)
	if needsForwarding6(spec) {
		ensureForwardAcceptWith("ip6tables", Spec{WG: spec.WG})
	}
}

func ensureForwardAcceptWith(tool string, spec Spec) {
	if _, err := exec.LookPath(tool); err != nil {
		return
	}
	out, err := exec.Command(tool, "-S", "FORWARD").Output()
	if err != nil || !strings.Contains(string(out), "-P FORWARD DROP") {
		return
	}
	add := func(args ...string) {
		check := append([]string{"-C", "FORWARD"}, args...)
		if exec.Command(tool, check...).Run() == nil {
			return
		}
		_ = exec.Command(tool, append([]string{"-I", "FORWARD", "1"}, args...)...).Run()
	}
	for _, f := range spec.Forwards {
		if f.Engine == "realm" {
			continue
		}
		add("-m", "connmark", "--mark", fmt.Sprintf("0x%08x", markBase+uint32(f.ID&0xffff)), "-m", "comment",
			"--comment", "meridian", "-j", "ACCEPT")
	}
	for _, g := range spec.WG {
		add("-i", g.Iface, "-m", "comment", "--comment", "meridian", "-j", "ACCEPT")
		add("-o", g.Iface, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-m", "comment", "--comment",
			"meridian", "-j", "ACCEPT")
	}
}
