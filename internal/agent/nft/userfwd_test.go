package nft

import (
	"net/netip"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestUserForwards: users' rules lead only where they may - never to this host or a private,
// link-local or reserved network unless allowed - share their group's speed limit, take only their
// sources, and say why one cannot run.
func TestUserForwards(t *testing.T) {
	old := localAddrs
	localAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.0.2.10")} }
	defer func() { localAddrs = old }()
	e := New()
	spec := Spec{
		FwdGroups: []proto.FwdGroup{{ID: 7, Mbps: 8}, {ID: 7, Mbps: 9}, {ID: 8, Mbps: 0}},
		Forwards: []proto.Forward{
			{ID: 11, ListenPort: 20001, Network: "tcp+udp", Target: "198.51.100.7:443", Engine: "nft", Group: 7,
				Sources: []string{"203.0.113.0/24", "2001:db8:5::/48", "nonsense; flush ruleset"}},
			{ID: 12, ListenPort: 20002, Network: "tcp", Target: "10.0.0.5:80", Engine: "nft", Group: 7},        // private
			{ID: 13, ListenPort: 20003, Network: "tcp", Target: "192.0.2.10:22", Engine: "nft", Group: 7},      // this host
			{ID: 14, ListenPort: 20004, Network: "tcp", Target: "169.254.169.254:80", Engine: "nft", Group: 8}, // metadata
			{ID: 15, ListenPort: 20005, Network: "tcp", Target: "10.0.0.6:80", Engine: "nft", Group: 8, Allow: []string{"10.0.0.0/24"}},
			{ID: 16, ListenPort: 20006, Network: "tcp", Target: "192.0.2.10:8080", Engine: "nft", Group: 8, Allow: []string{"self"}},
			{ID: 17, ListenPort: 20007, Network: "tcp", Target: "10.0.0.5:80", Engine: "nft"}, // the supervisor's: may
		},
	}
	out := e.render(spec)
	for _, want := range []string{
		"limit fwdg7_up { rate over 1000000 bytes/second",
		"dnat ip to 198.51.100.7:443",
		`ct mark 0x4d52000b ct direction original limit name "fwdg7_up" drop`,
		`ct mark 0x4d52000b ct direction reply limit name "fwdg7_dn" drop`,
		"set fsrc11_4 { type ipv4_addr; flags interval; auto-merge; elements = { 203.0.113.0/24 }; }",
		"set fsrc11_6 { type ipv6_addr; flags interval; auto-merge; elements = { 2001:db8:5::/48 }; }",
		"meta nfproto ipv4 udp dport 20001 ip saddr != @fsrc11_4 counter drop",
		"dnat ip to 10.0.0.6:80",
		"dnat ip to 192.0.2.10:8080",
		"dnat ip to 10.0.0.5:80", // the supervisor's forward
		`ct mark 0x4d52000b counter drop comment "f11:self"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, bad := range []string{"flush ruleset", "fwdg8_up", "rate over 1125000", "192.0.2.10:22", "169.254.169.254:80",
		`0x4d520010 counter drop comment "f16:self"`} {
		if strings.Contains(out, bad) {
			t.Errorf("%q in:\n%s", bad, out)
		}
	}
	if strings.Count(out, "dnat ip to 10.0.0.5:80") != 1 {
		t.Errorf("a user's rule leads to a private address:\n%s", out)
	}
	states := map[int64]proto.FwdState{}
	for id, s := range e.nextState {
		states[id] = s
	}
	if len(states) != 6 || states[11].Error != "" || len(states[11].Addrs) != 1 || states[17].ID != 0 {
		t.Fatalf("states: %+v", states)
	}
	for _, id := range []int64{12, 13, 14} {
		if !strings.Contains(states[id].Error, "not allowed") {
			t.Errorf("rule %d: %+v", id, states[id])
		}
	}
}

// TestCutStale: connections of forwards removed or now leading elsewhere are forgotten; the others
// keep flowing.
func TestCutStale(t *testing.T) {
	var gotKeep, gotDrop map[uint32]bool
	old := flush
	flush = func(keep, drop map[uint32]bool) int { gotKeep, gotDrop = keep, drop; return 0 }
	defer func() { flush = old }()
	e := New()
	e.cutStale(map[int64]string{1: "a", 2: "b", 3: "c"})
	e.cutStale(map[int64]string{1: "a", 2: "B"}) // 2 changed, 3 gone
	if !gotKeep[fwdMark(1)] || gotKeep[fwdMark(2)] || !gotDrop[fwdMark(2)] || gotKeep[fwdMark(3)] {
		t.Fatalf("keep %v drop %v", gotKeep, gotDrop)
	}
}
