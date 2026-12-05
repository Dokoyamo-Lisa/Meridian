package nft

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"

	"meridian/internal/proto"
)

// Users' port forwarding rules (proto.Forward with a Group). They are kernel forwards like the
// supervisor's, with four things more:
//   - where they lead is checked here again, on the addresses a name resolves to now (every pass,
//     names at most five minutes old): never this host, loopback, private, carrier-grade NAT,
//     link-local (cloud metadata) or multicast networks, unless the supervisor allowed that network
//     (Forward.Allow; "self" for this host). A rule left with no address does not run, and says why.
//   - all the rules of one authorization share its speed limit, each way (State.FwdGroups): named
//     limits fwdg<id>_up and fwdg<id>_dn, checked before the counters, so dropped bytes are not counted.
//   - Sources: only these addresses may connect (checked in the guard chain, so connections already
//     open from an address taken off stop too).
//   - a packet of a user's rule that would be delivered to this host (a target that became one of
//     its addresses) is dropped in the input hook.
// When a forward goes away or leads elsewhere, the connections it had open are forgotten by conntrack
// (flushForwards): without that, the kernel would keep forwarding them by their NAT mapping.

const (
	maxSources = 64
	maxAllow   = 32
)

// userNoReach are the networks users' rules never lead to unless the supervisor allowed them.
var userNoReach = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range append(append([]string{}, noReach4...), append(noReach6, "::1/128", "::ffff:0:0/96", "64:ff9b:1::/48", "2001:db8::/32")...) {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// localAddrs lists this host's own addresses (tests replace it).
var localAddrs = func() []netip.Addr {
	ifs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, a := range ifs {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr().Unmap())
		}
	}
	return out
}

// cleanNets keeps the valid networks and addresses of a list ("self" too when self is true), at most n.
func cleanNets(list []string, n int, self bool) (nets []netip.Prefix, hasSelf bool) {
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s == proto.AllowSelf {
			hasSelf = hasSelf || self
			continue
		}
		if p, err := netip.ParsePrefix(s); err == nil {
			nets = append(nets, p.Masked())
		} else if a, err := netip.ParseAddr(s); err == nil {
			a = a.Unmap()
			nets = append(nets, netip.PrefixFrom(a, a.BitLen()))
		}
		if len(nets) >= n {
			break
		}
	}
	return nets, hasSelf
}

// userTargetOK says why addr may not be the target of a user's rule, or "".
func userTargetOK(addr netip.Addr, allow []netip.Prefix, self bool, local []netip.Addr) string {
	addr = addr.Unmap()
	allowed := func() bool {
		for _, p := range allow {
			if p.Contains(addr) {
				return true
			}
		}
		return false
	}
	if slices.Contains(local, addr) || addr.IsLoopback() || addr.IsUnspecified() {
		if self && !addr.IsUnspecified() {
			return ""
		}
		return fmt.Sprintf("%s is this server itself", addr)
	}
	if addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		if allowed() {
			return ""
		}
		return fmt.Sprintf("%s is a link-local address (the cloud's metadata service lives there)", addr)
	}
	if addr.IsMulticast() {
		return fmt.Sprintf("%s is a multicast address", addr)
	}
	for _, p := range userNoReach {
		if p.Contains(addr) {
			if allowed() {
				return ""
			}
			return fmt.Sprintf("%s is in a private or reserved network (%s)", addr, p)
		}
	}
	return ""
}

// fwdAddrs are the addresses a forward's kernel rules lead to now: for a user's rule, those it may
// lead to, with the reason when none is left. Caller holds e.mu.
func (e *Engine) fwdAddrs(f proto.Forward) ([]netip.Addr, string) {
	host, _, err := net.SplitHostPort(f.Target)
	if err != nil {
		return nil, "its target cannot be read"
	}
	addrs := e.resolve(host)
	if f.Group <= 0 {
		return addrs, ""
	}
	if len(addrs) == 0 {
		return nil, "the target's name does not resolve to an address right now"
	}
	allow, self := cleanNets(f.Allow, maxAllow, true)
	local := e.local()
	var ok []netip.Addr
	why := ""
	for _, a := range addrs {
		if r := userTargetOK(a, allow, self, local); r != "" {
			why = r
			continue
		}
		ok = append(ok, a)
	}
	if len(ok) == 0 {
		return nil, "its target is not allowed: " + why
	}
	return ok, ""
}

// local caches the host's addresses with the names (five minutes). Caller holds e.mu.
func (e *Engine) local() []netip.Addr {
	if e.localAt.IsZero() || time.Since(e.localAt) > 5*time.Minute {
		e.localList, e.localAt = localAddrs(), time.Now()
	}
	return e.localList
}

// fwdGroupsOK keeps the speed limits worth enforcing: a group once, a rate the kernel can hold.
func fwdGroupsOK(list []proto.FwdGroup) []proto.FwdGroup {
	var out []proto.FwdGroup
	seen := map[int64]bool{}
	for _, g := range list {
		if g.ID <= 0 || g.Mbps <= 0 || g.Mbps > maxMbps || seen[g.ID] {
			continue
		}
		seen[g.ID] = true
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func fwdMark(id int64) uint32 { return markBase + uint32(id&0xffff) }

// renderUserFwdObjects writes the named limits of the groups and the source sets of the rules.
func renderUserFwdObjects(w func(string, ...any), spec Spec) {
	for _, g := range fwdGroupsOK(spec.FwdGroups) {
		rate, burst := speedRate(g.Mbps)
		w("  limit fwdg%d_up { rate over %d bytes/second burst %d bytes; }", g.ID, rate, burst)
		w("  limit fwdg%d_dn { rate over %d bytes/second burst %d bytes; }", g.ID, rate, burst)
	}
	for _, f := range spec.Forwards {
		if f.Group <= 0 || len(f.Sources) == 0 {
			continue
		}
		nets, _ := cleanNets(f.Sources, maxSources, false)
		var v4, v6 []string
		for _, p := range nets {
			if p.Addr().Is4() {
				v4 = append(v4, p.String())
			} else {
				v6 = append(v6, p.String())
			}
		}
		w("  set fsrc%d_4 { type ipv4_addr; flags interval; auto-merge;%s }", f.ID, elems(v4))
		w("  set fsrc%d_6 { type ipv6_addr; flags interval; auto-merge;%s }", f.ID, elems(v6))
	}
}

// userFwdGuard are the guard chain's rules: what comes to a user's rule from an address it does not
// take is dropped (before NAT, so on the rule's own port).
func userFwdGuard(w func(string, ...any), spec Spec) {
	for _, f := range spec.Forwards {
		if f.Group <= 0 || len(f.Sources) == 0 {
			continue
		}
		for _, p := range []string{"tcp", "udp"} {
			if !strings.Contains(f.Network, p) {
				continue
			}
			w("    meta nfproto ipv4 %s dport %d ip saddr != @fsrc%d_4 counter drop comment %q", p, f.ListenPort, f.ID, comment(f.ID, "src"))
			w("    meta nfproto ipv6 %s dport %d ip6 saddr != @fsrc%d_6 counter drop comment %q", p, f.ListenPort, f.ID, comment(f.ID, "src"))
		}
	}
}

// userFwdLimits are the forward chain's rules ahead of a user's rule's counters: its group's limit.
func userFwdLimits(w func(string, ...any), f proto.Forward, groups map[int64]bool) {
	if f.Group <= 0 || !groups[f.Group] {
		return
	}
	mark := fwdMark(f.ID)
	w("    ct mark 0x%08x ct direction original limit name \"fwdg%d_up\" drop", mark, f.Group)
	w("    ct mark 0x%08x ct direction reply limit name \"fwdg%d_dn\" drop", mark, f.Group)
}

// userFwdInput drops what a user's rule would deliver to this host itself.
func userFwdInput(w func(string, ...any), spec Spec) {
	for _, f := range spec.Forwards {
		if f.Group <= 0 || f.Engine == "realm" {
			continue
		}
		if _, self := cleanNets(f.Allow, maxAllow, true); self {
			continue
		}
		w("    ct mark 0x%08x counter drop comment %q", fwdMark(f.ID), comment(f.ID, "self"))
	}
}

// FwdStates says how the users' rules run: the addresses they lead to, or why they cannot run.
func (e *Engine) FwdStates() []proto.FwdState {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]proto.FwdState, 0, len(e.fwdState))
	for _, s := range e.fwdState {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// fwdSig is what a kernel forward's open connections depend on: when it changes, they go.
func fwdSig(f proto.Forward, addrs []netip.Addr) string {
	s := make([]string, len(addrs))
	for i, a := range addrs {
		s[i] = a.String()
	}
	_, port, _ := net.SplitHostPort(f.Target)
	return fmt.Sprintf("%d|%s|%s|%s|%s", f.ListenPort, f.Network, port, strings.Join(s, ","), strings.Join(f.Sources, ","))
}

// cutStale forgets the connections of kernel forwards that are gone or now lead elsewhere. Caller
// holds e.mu; sigs are the forwards in the table just applied.
func (e *Engine) cutStale(sigs map[int64]string) {
	keep := map[uint32]bool{}
	drop := map[uint32]bool{}
	for id, sig := range sigs {
		m := fwdMark(id)
		if old, ok := e.fwdSigs[id]; ok && old != sig {
			drop[m] = true
		} else {
			keep[m] = true
		}
	}
	e.fwdSigs = sigs
	flush(keep, drop)
}

// flush forgets conntrack entries of forwards (tests replace it).
var flush = flushForwards
