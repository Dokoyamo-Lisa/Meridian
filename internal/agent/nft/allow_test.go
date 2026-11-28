package nft

import (
	"strings"
	"testing"

	"meridian/internal/proto"
)

func TestAllowFrom(t *testing.T) {
	if AllowFrom(nil, 100) != nil {
		t.Fatal("no allowlist in the state must give none")
	}
	// a trial that is over is dropped by the agent itself, even while the panel cannot be reached
	if AllowFrom(&proto.HostAllow{Addrs: []string{"203.0.113.10"}, Until: 100}, 100) != nil {
		t.Fatal("a trial that ended must give no allowlist")
	}
	if AllowFrom(&proto.HostAllow{Addrs: []string{"203.0.113.10"}, Until: 101}, 100) == nil {
		t.Fatal("a running trial must apply")
	}
	// nothing usable: an allowlist that lets nobody in is never applied
	if a := AllowFrom(&proto.HostAllow{Addrs: []string{"nope", "0.0.0.0", "ff02::1", "fe80::1%eth0", "0.0.0.0/0"}}, 0); a != nil {
		t.Fatalf("only unusable entries must give no allowlist, got %+v", a)
	}
	a := AllowFrom(&proto.HostAllow{
		Addrs: []string{" 203.0.113.10 ", "198.51.100.7/24", "::ffff:192.0.2.9", "2001:db8::1/128", "1.2.3.4; flush ruleset"},
		TCP:   []int{22, 0, 70000, 8443, 22},
		UDP:   []int{-1, 9000},
	}, 0)
	want := []string{"203.0.113.10", "198.51.100.0/24", "192.0.2.9", "2001:db8::1"}
	if strings.Join(a.Addrs, ",") != strings.Join(want, ",") {
		t.Errorf("addresses = %v, want %v", a.Addrs, want)
	}
	if len(a.TCP) != 2 || a.TCP[0] != 22 || a.TCP[1] != 8443 || len(a.UDP) != 1 || a.UDP[0] != 9000 {
		t.Errorf("ports = %v %v", a.TCP, a.UDP)
	}
	many := &proto.HostAllow{}
	for i := 0; i < proto.HostAllowMax+10; i++ {
		many.Addrs = append(many.Addrs, "10.0.0."+strings.Repeat("1", 1+i%2))
	}
	if got := len(AllowFrom(many, 0).Addrs); got != proto.HostAllowMax {
		t.Errorf("kept %d addresses, want at most %d", got, proto.HostAllowMax)
	}
}

func TestRenderAllow(t *testing.T) {
	spec := Spec{
		TCPPorts: []int{443},
		UDPPorts: []int{443, 51820},
		Forwards: []proto.Forward{{ID: 1, ListenPort: 30000, Network: "tcp", Target: "203.0.113.7:443", Engine: "nft"}},
		WG:       []WGNat{{NodeID: 1, Iface: "uwg1", Subnet4: "10.66.0.0/20"}, {NodeID: 2, Iface: `evil" ; drop`}},
		Allow:    AllowFrom(&proto.HostAllow{Addrs: []string{"203.0.113.10", "2001:db8::/32"}, TCP: []int{8443}}, 0),
	}
	spec.Allow.Relay, spec.Allow.RelayFrom, spec.Allow.ACME = 20443, []string{"192.0.2.44", "bad"}, 80
	out := New().render(spec)
	if strings.Contains(out, "evil") || strings.Contains(out, "bad") {
		t.Fatalf("hostile input reached the ruleset:\n%s", out)
	}
	for _, want := range []string{
		"type filter hook input priority filter - 10; policy accept;",
		"ct state established,related accept",
		`iif "lo" accept`,
		`iifname "uwg1" accept`,
		"set allow4 { type ipv4_addr; flags interval; auto-merge; elements = { 203.0.113.10 }; }",
		"set allow6 { type ipv6_addr; flags interval; auto-merge; elements = { 2001:db8::/32 }; }",
		"set allow_tcp { type inet_service; elements = { 80, 8443 }; }",
		"set svc_tcp { type inet_service; elements = { 443, 30000 }; }",
		"tcp dport @svc_tcp accept",
		"udp dport @svc_udp accept",
		"ip saddr @relay4 tcp dport 20443 accept",
		"nd-neighbor-solicit",
		`counter drop comment "allowlist"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// the drop is the chain's last rule: everything that must stay open comes before it
	chain := out[strings.Index(out, "chain allow_in {"):]
	chain = chain[:strings.Index(chain, "\n  }")]
	if !strings.HasSuffix(chain, `counter drop comment "allowlist"`) {
		t.Errorf("the drop is not last:\n%s", chain)
	}
	// without an allowlist there is no such chain
	spec.Allow = nil
	if strings.Contains(New().render(spec), "allow_in") {
		t.Error("allow_in rendered without an allowlist")
	}
}

func TestRenderUsers(t *testing.T) {
	if UsersFrom(nil) != nil {
		t.Fatal("no list in the state must give none")
	}
	// an empty list is applied: nobody registered, nobody gets in
	if u := UsersFrom(&proto.UserAllow{}); u == nil || len(u.Addrs) != 0 {
		t.Fatalf("an empty list: %+v", u)
	}
	spec := Spec{
		TCPPorts: []int{443},
		UDPPorts: []int{443},
		WG:       []WGNat{{NodeID: 1, Iface: "uwg1", Subnet4: "10.66.0.0/20"}, {NodeID: 2, Iface: `bad" ; drop`}},
		Users:    UsersFrom(&proto.UserAllow{Addrs: []string{"198.51.100.7", "2001:db8:1:2::/64", "x; flush ruleset"}}),
	}
	out := New().render(spec)
	if strings.Contains(out, "flush") || strings.Contains(out, "bad") {
		t.Fatalf("hostile input reached the ruleset:\n%s", out)
	}
	for _, want := range []string{
		"set users4 { type ipv4_addr; flags interval; auto-merge;",
		"198.51.100.7",
		"2001:db8:1:2::/64",
		"ct state new jump users_in",
		`iifname "uwg1" return`,
		`ip saddr != @users4 tcp dport @svc_tcp counter drop comment "users"`,
		`ip6 saddr != @users6 udp dport @svc_udp counter drop comment "users"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	spec.Users = nil
	if strings.Contains(New().render(spec), "users_in") {
		t.Error("users_in rendered while off")
	}
}
