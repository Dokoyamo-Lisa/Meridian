package nft

import (
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

// The port policy (State.Policy): a new connection to this host - IPv4 or IPv6, any port - is dropped
// without an answer unless the policy lets it in. It runs on prerouting before everything else in the
// table (priority -160: before the guard chain and before kernel forwards' DNAT), in a base chain of
// its own: no other chain can let in what it drops - the IP allowlist, users' registered addresses
// and the country rule can only refuse more.
//
// Never refused: connections already open and replies to this host's own (the agent's link to the
// panel among them), loopback, WireGuard clients inside their tunnel (the input chain keeps them to
// DNS), packets not addressed to this host (routed traffic), and the ICMP and DHCP that IPv4 and IPv6
// need to work. The relay port takes the servers this one relays; Let's Encrypt's check port opens
// only while a certificate is being issued (PolicyACME).

// PolicySpec is the port policy as the table applies it: the agent built it from the state and from
// what listens on the host now, so a port is in it only while its approved program serves it.
type PolicySpec struct {
	Rev string
	// Local are this host's own addresses: only connections to them are checked
	Local []string
	// ports open to everyone, to users' registered addresses (Users) and to entries; a port is "22" or
	// a range "20000-30000" (Hysteria2's port hopping)
	OpenTCP, OpenUDP   []string
	UsersTCP, UsersUDP []string
	Users              []string
	Entries            []PolicyEntrySpec
	// Relay is the port other servers' agents reach the panel through here, for RelayFrom only
	Relay     int
	RelayFrom []string
	// ACME are the TCP ports open to everyone now because Let's Encrypt is checking a certificate
	ACME []int
}

// PolicyEntrySpec is one entry: its addresses and the ports they may reach.
type PolicyEntrySpec struct {
	ID       int64
	Addrs    []string
	TCP, UDP []string
}

// PolicyPorts keeps the real ports and ranges ("22", "20000-30000"), each once, in order.
func PolicyPorts(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		lo, hi, ok := portRange(s)
		if !ok {
			continue
		}
		v := strconv.Itoa(lo)
		if hi > lo {
			v += "-" + strconv.Itoa(hi)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _, _ := portRange(out[i])
		b, _, _ := portRange(out[j])
		return a < b || (a == b && out[i] < out[j])
	})
	return out
}

func portRange(s string) (int, int, bool) {
	a, b, isRange := strings.Cut(strings.TrimSpace(s), "-")
	lo, err := strconv.Atoi(a)
	if err != nil || lo < 1 || lo > 65535 {
		return 0, 0, false
	}
	hi := lo
	if isRange {
		if hi, err = strconv.Atoi(b); err != nil || hi < lo || hi > 65535 {
			return 0, 0, false
		}
	}
	return lo, hi, true
}

// splitElems sorts addresses and networks (allowElem) into IPv4 and IPv6.
func splitElems(list []string) (v4, v6 []string) {
	seen := map[string]bool{}
	for _, s := range list {
		e, ok := allowElem(s)
		if !ok || seen[e] {
			continue
		}
		seen[e] = true
		if strings.Contains(e, ":") {
			v6 = append(v6, e)
		} else {
			v4 = append(v4, e)
		}
	}
	return v4, v6
}

func portElems(list []string) string {
	list = PolicyPorts(list)
	if len(list) == 0 {
		return ""
	}
	return " elements = { " + strings.Join(list, ", ") + " };"
}

// essentialICMP is what IPv4 and IPv6 need to work: errors, path MTU, IPv6 neighbor and router
// discovery (and DHCP's answers, below).
func essentialICMP(w func(string, ...any)) {
	w("    icmp type { destination-unreachable, time-exceeded, parameter-problem } accept")
	w("    icmpv6 type { destination-unreachable, packet-too-big, time-exceeded, parameter-problem, " +
		"nd-router-solicit, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert } accept")
	w("    ip6 saddr fe80::/10 udp dport 546 accept")
	w("    udp sport 67 udp dport 68 accept")
}

// renderPolicy writes the policy's sets and chain (render calls it while the table is open).
func renderPolicy(w func(string, ...any), p *PolicySpec, wgIfaces []string) {
	l4, l6 := splitElems(p.Local)
	w("  set pol_local4 { type ipv4_addr; flags interval; auto-merge;%s }", elems(l4))
	w("  set pol_local6 { type ipv6_addr; flags interval; auto-merge;%s }", elems(l6))
	w("  set pol_open_tcp { type inet_service; flags interval; auto-merge;%s }", portElems(p.OpenTCP))
	w("  set pol_open_udp { type inet_service; flags interval; auto-merge;%s }", portElems(p.OpenUDP))
	users := len(PolicyPorts(p.UsersTCP))+len(PolicyPorts(p.UsersUDP)) > 0
	if users {
		u4, u6 := splitElems(p.Users)
		w("  set pol_users4 { type ipv4_addr; flags interval; auto-merge;%s }", bigElems(u4))
		w("  set pol_users6 { type ipv6_addr; flags interval; auto-merge;%s }", bigElems(u6))
		w("  set pol_users_tcp { type inet_service; flags interval; auto-merge;%s }", portElems(p.UsersTCP))
		w("  set pol_users_udp { type inet_service; flags interval; auto-merge;%s }", portElems(p.UsersUDP))
	}
	var entries []PolicyEntrySpec
	for _, e := range p.Entries {
		v4, v6 := splitElems(e.Addrs)
		if e.ID <= 0 || len(v4)+len(v6) == 0 || len(PolicyPorts(e.TCP))+len(PolicyPorts(e.UDP)) == 0 {
			continue // nothing it could let in
		}
		n := fmt.Sprintf("pol_e%d", e.ID)
		w("  set %s_4 { type ipv4_addr; flags interval; auto-merge;%s }", n, elems(v4))
		w("  set %s_6 { type ipv6_addr; flags interval; auto-merge;%s }", n, elems(v6))
		w("  set %s_tcp { type inet_service; flags interval; auto-merge;%s }", n, portElems(e.TCP))
		w("  set %s_udp { type inet_service; flags interval; auto-merge;%s }", n, portElems(e.UDP))
		entries = append(entries, e)
	}
	r4, r6 := splitAddrs(p.RelayFrom)
	relay := p.Relay > 0 && p.Relay < 65536 && len(r4)+len(r6) > 0
	if relay {
		w("  set pol_relay4 { type ipv4_addr;%s }", elems(r4))
		w("  set pol_relay6 { type ipv6_addr;%s }", elems(r6))
	}
	w("  set pol_acme { type inet_service;%s }", elemsInt(uniqPorts(p.ACME)))
	w("  chain policy_in {")
	w("    type filter hook prerouting priority -160; policy accept;")
	w("    ct state established,related accept")
	w("    iif \"lo\" accept")
	for _, i := range wgIfaces {
		if ifaceRE.MatchString(i) {
			w("    iifname %q accept", i)
		}
	}
	// only what comes to this host: routed traffic (containers' and WireGuard clients' way out, and its
	// replies) is not a visitor
	w("    meta nfproto ipv4 ip daddr != @pol_local4 accept")
	w("    meta nfproto ipv6 ip6 daddr != @pol_local6 accept")
	essentialICMP(w)
	w("    tcp dport @pol_open_tcp accept")
	w("    udp dport @pol_open_udp accept")
	if users {
		w("    ip saddr @pol_users4 tcp dport @pol_users_tcp accept")
		w("    ip saddr @pol_users4 udp dport @pol_users_udp accept")
		w("    ip6 saddr @pol_users6 tcp dport @pol_users_tcp accept")
		w("    ip6 saddr @pol_users6 udp dport @pol_users_udp accept")
	}
	for _, e := range entries {
		n := fmt.Sprintf("pol_e%d", e.ID)
		w("    ip saddr @%s_4 tcp dport @%s_tcp accept", n, n)
		w("    ip saddr @%s_4 udp dport @%s_udp accept", n, n)
		w("    ip6 saddr @%s_6 tcp dport @%s_tcp accept", n, n)
		w("    ip6 saddr @%s_6 udp dport @%s_udp accept", n, n)
	}
	if relay {
		port := strconv.Itoa(p.Relay)
		w("    ip saddr @pol_relay4 tcp dport " + port + " accept")
		w("    ip6 saddr @pol_relay6 tcp dport " + port + " accept")
	}
	w("    tcp dport @pol_acme accept")
	w("    counter drop comment \"policy\"")
	w("  }")
}

// HoldTable is the table the host loads at boot, before its network comes up, while the port policy
// is on: every new connection from outside is dropped until the agent has checked what listens and
// applied the policy again (then it deletes this table).
const HoldTable = "meridian_hold"

// HoldScript is that table, for nft -f.
func HoldScript() string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...); b.WriteByte('\n') }
	w("# written by meridian-agent: the port policy's hold at boot - the agent deletes it once it has")
	w("# applied the policy. To let everything in by hand: nft delete table inet %s", HoldTable)
	w("add table inet %s", HoldTable)
	w("delete table inet %s", HoldTable)
	w("table inet %s {", HoldTable)
	w("  chain hold {")
	w("    type filter hook prerouting priority -170; policy accept;")
	w("    ct state established,related accept")
	w("    iif \"lo\" accept")
	essentialICMP(w)
	w("    counter drop comment \"policy-hold\"")
	w("  }")
	w("}")
	return b.String()
}

// HoldActive says whether the boot hold is in force.
func HoldActive() bool { return holdExists() }

var holdExists = func() bool { return tableNamed(HoldTable) }

// ReleaseHold deletes the boot hold table.
func ReleaseHold() error {
	if !holdExists() {
		return nil
	}
	return run("delete table inet " + HoldTable + "\n")
}

// PolicyACME opens (or closes) a TCP port to everyone in the policy now, without a new table: Let's
// Encrypt checks right after the agent starts listening.
func PolicyACME(port int, open bool) error {
	if port <= 0 || port > 65535 || !Available() {
		return nil
	}
	op := "add"
	if !open {
		op = "delete"
	}
	return run(fmt.Sprintf("%s element inet %s pol_acme { %d }\n", op, Table, port))
}

// LocalAddrs lists addresses for PolicySpec.Local, dropping what is not an address.
func LocalAddrs(in []netip.Addr) []string {
	var out []string
	for _, a := range in {
		if a.IsValid() && !a.IsLoopback() {
			out = append(out, a.Unmap().WithZone("").String())
		}
	}
	return out
}
