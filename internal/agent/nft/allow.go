package nft

import (
	"net/netip"
	"strconv"
	"strings"

	"meridian/internal/proto"
)

// The IP allowlist (State.Allow): new connections to this host's own ports - SSH and whatever else it
// runs besides Rosélune - come only from the listed addresses. What Rosélune serves stays open to
// everyone: the protocols, WireGuard and forwards (svc_tcp / svc_udp), the relay port for the servers
// it relays, Let's Encrypt's check while the server keeps certificates, and the supervisor's own
// exceptions. Loopback, replies to this host's own connections (the agent's link to the panel among
// them), WireGuard clients (whom the input chain keeps to DNS), and the ICMP that IPv4 and IPv6 need
// to work are never refused. Connections already open stay open.

// AllowSpec is the allowlist as the table applies it.
type AllowSpec struct {
	Addrs    []string // IP addresses and networks
	TCP, UDP []int    // open to everyone besides the services
	// Relay is the port this server relays other servers' agents on, open to RelayFrom only
	Relay     int
	RelayFrom []string
	// ACME is the port Let's Encrypt's check arrives on (0 = none open: no certificates kept here)
	ACME int
}

// AllowFrom turns the state's allowlist into the table's: nil when there is none, its trial is over
// (at now, Unix seconds), or none of its addresses is usable - an allowlist that lets nobody in is
// never applied.
func AllowFrom(h *proto.HostAllow, now int64) *AllowSpec {
	if h == nil || (h.Until > 0 && now >= h.Until) {
		return nil
	}
	a := &AllowSpec{TCP: validPorts(h.TCP), UDP: validPorts(h.UDP)}
	for _, s := range h.Addrs {
		if len(a.Addrs) == proto.HostAllowMax {
			break
		}
		if n, ok := allowElem(s); ok {
			a.Addrs = append(a.Addrs, n)
		}
	}
	if len(a.Addrs) == 0 {
		return nil
	}
	return a
}

// allowElem is one allowlist entry as an nft set element: an address, or a network written by its
// first address. Zones, unspecified and multicast addresses are refused.
func allowElem(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if p, err := netip.ParsePrefix(s); err == nil {
		p = p.Masked()
		if p.Addr().Zone() != "" || p.Addr().IsMulticast() || p.Bits() == 0 {
			return "", false
		}
		if p.Addr().Is4In6() {
			if p.Bits() < 96 {
				return "", false
			}
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		if p.IsSingleIP() {
			return p.Addr().String(), true
		}
		return p.String(), true
	}
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" || a.IsUnspecified() || a.IsMulticast() {
		return "", false
	}
	return a.Unmap().String(), true
}

// validPorts keeps the real ports, each once, in order.
func validPorts(in []int) []int {
	var out []int
	for _, p := range in {
		if p > 0 && p < 65536 {
			out = append(out, p)
		}
	}
	return uniqPorts(out)
}

// renderAllow writes the allowlist's sets and its chain (render calls it while the table is open).
func renderAllow(w func(string, ...any), a *AllowSpec, wgIfaces []string) {
	var v4, v6 []string
	for _, s := range a.Addrs {
		if strings.Contains(s, ":") {
			v6 = append(v6, s)
		} else {
			v4 = append(v4, s)
		}
	}
	w("  set allow4 { type ipv4_addr; flags interval; auto-merge;%s }", elems(v4))
	w("  set allow6 { type ipv6_addr; flags interval; auto-merge;%s }", elems(v6))
	tcp := append([]int{}, a.TCP...)
	if a.ACME > 0 && a.ACME < 65536 {
		tcp = append(tcp, a.ACME)
	}
	w("  set allow_tcp { type inet_service;%s }", elemsInt(uniqPorts(tcp)))
	w("  set allow_udp { type inet_service;%s }", elemsInt(validPorts(a.UDP)))
	r4, r6 := splitAddrs(a.RelayFrom)
	relay := a.Relay > 0 && a.Relay < 65536 && len(r4)+len(r6) > 0
	if relay {
		w("  set relay4 { type ipv4_addr;%s }", elems(r4))
		w("  set relay6 { type ipv6_addr;%s }", elems(r6))
	}
	w("  chain allow_in {")
	w("    type filter hook input priority filter - 10; policy accept;")
	w("    ct state established,related accept")
	w("    iif \"lo\" accept")
	for _, i := range wgIfaces { // WireGuard clients: the input chain keeps them to DNS
		if ifaceRE.MatchString(i) {
			w("    iifname %q accept", i)
		}
	}
	w("    ip saddr @allow4 accept")
	w("    ip6 saddr @allow6 accept")
	// what IPv4 and IPv6 themselves need: errors, path MTU, IPv6 neighbor and router discovery
	w("    icmp type { destination-unreachable, time-exceeded, parameter-problem } accept")
	w("    icmpv6 type { destination-unreachable, packet-too-big, time-exceeded, parameter-problem, " +
		"nd-router-solicit, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert } accept")
	w("    ip6 saddr fe80::/10 udp dport 546 accept") // DHCPv6 answers
	w("    udp sport 67 udp dport 68 accept")         // DHCP answers
	w("    tcp dport @svc_tcp accept")
	w("    udp dport @svc_udp accept")
	w("    tcp dport @allow_tcp accept")
	w("    udp dport @allow_udp accept")
	if relay {
		port := strconv.Itoa(a.Relay)
		w("    ip saddr @relay4 tcp dport " + port + " accept")
		w("    ip6 saddr @relay6 tcp dport " + port + " accept")
	}
	w("    counter drop comment \"allowlist\"")
	w("  }")
}

// UsersSpec: the services (svc_tcp / svc_udp: protocols, WireGuard, forwards) take new connections
// only from these addresses - the users registered them (State.UserAllow). WireGuard clients' own
// traffic through the server is not filtered.
type UsersSpec struct {
	Addrs []string
}

// UsersFrom turns the state's list into the table's (nil = off). Unlike the allowlist, an empty list
// is applied: nobody registered, nobody gets in - what the supervisor turned on.
func UsersFrom(u *proto.UserAllow) *UsersSpec {
	if u == nil {
		return nil
	}
	out := &UsersSpec{Addrs: []string{}}
	for _, s := range u.Addrs {
		if len(out.Addrs) == proto.UserAllowMax {
			break
		}
		if n, ok := allowElem(s); ok {
			out.Addrs = append(out.Addrs, n)
		}
	}
	return out
}

// renderUsersSets writes the registered addresses' sets (render calls it while the table is open).
func renderUsersSets(w func(string, ...any), u *UsersSpec) {
	var v4, v6 []string
	for _, s := range u.Addrs {
		if strings.Contains(s, ":") {
			v6 = append(v6, s)
		} else {
			v4 = append(v4, s)
		}
	}
	w("  set users4 { type ipv4_addr; flags interval; auto-merge;%s }", bigElems(v4))
	w("  set users6 { type ipv6_addr; flags interval; auto-merge;%s }", bigElems(v6))
}

// renderUsersChain writes the chain the guard chain (prerouting, before forwards' DNAT) jumps to: a new
// connection to a service from an address no user registered is dropped. WireGuard clients' own
// traffic through the server leaves it at once.
func renderUsersChain(w func(string, ...any), wgIfaces []string) {
	w("  chain users_in {")
	for _, i := range wgIfaces {
		if ifaceRE.MatchString(i) {
			w("    iifname %q return", i)
		}
	}
	w("    ip saddr != @users4 tcp dport @svc_tcp counter drop comment \"users\"")
	w("    ip saddr != @users4 udp dport @svc_udp counter drop comment \"users\"")
	w("    ip6 saddr != @users6 tcp dport @svc_tcp counter drop comment \"users\"")
	w("    ip6 saddr != @users6 udp dport @svc_udp counter drop comment \"users\"")
	w("  }")
}
