package panel

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestShell: a server in its shell lets in the supervisor's other servers and the panel - not the
// allowlist's addresses, not a server shared with them; it is turned on in a browser only, on trial first,
// never without a server left outside, and follows the servers' addresses.
func TestShell(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	add := func(name, ip string, caps proto.Caps, more map[string]any) int64 {
		in := map[string]any{"name": name}
		for k, v := range more {
			in[k] = v
		}
		sid := id(b.must("POST", "/api/servers", in, 201)["server"].(map[string]any)["id"])
		if ip != "" {
			helloCaps(t, h, sid, ip, caps)
		}
		return sid
	}
	caps := proto.Caps{Systemd: true, Nftables: true, HostAllow: true}
	tokyo := add("Tokyo", "203.0.113.10", caps, nil)
	path := fmt.Sprintf("/api/servers/%d/shell", tokyo)
	on := map[string]any{"on": true, "confirm": true}
	if m := b.must("PUT", path, on, 400); !strings.Contains(fmt.Sprint(m["error"]), "way in") {
		t.Errorf("the only server went into its shell: %v", m["error"])
	}
	osaka := add("Osaka", "203.0.113.11", caps, nil)
	old := add("Old", "203.0.113.12", proto.Caps{Systemd: true, Nftables: true}, nil)
	add("Waiting", "", caps, nil)
	b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{map[string]any{"name": "home", "addr": "198.51.100.7"}}, "confirm": true}, 200)
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", tokyo), map[string]any{"on": true, "tcp": []int{8080}, "confirm": true}, 200)

	full := b.must("POST", "/api/tokens", map[string]any{"name": "cron", "scope": "full"}, 201)["token"].(string)
	if code, _, _ := h.bearer(full).do("PUT", path, on); code != 403 {
		t.Errorf("an API token turned the shell on: %d", code)
	}
	b.must("PUT", path, map[string]any{"on": true}, 400)
	b.must("PUT", fmt.Sprintf("/api/servers/%d/shell", old), on, 400)

	out := b.must("PUT", path, on, 200)
	if out["shell"] != true || id(out["until"]) <= now() {
		t.Fatalf("turned on: %v", out)
	}
	st := stateOf(t, h, tokyo)
	if st.Allow == nil || st.Allow.Until == 0 || !slices.Equal(st.Allow.TCP, []int{8080}) {
		t.Fatalf("the state: %+v", st.Allow)
	}
	for _, x := range []string{"203.0.113.11", "203.0.113.12"} {
		if !slices.Contains(st.Allow.Addrs, x) {
			t.Errorf("%s is not let in: %v", x, st.Allow.Addrs)
		}
	}
	for _, x := range []string{"198.51.100.7", "203.0.113.10"} {
		if slices.Contains(st.Allow.Addrs, x) {
			t.Errorf("%s is let in: %v", x, st.Allow.Addrs)
		}
	}
	if st := stateOf(t, h, osaka); st.Allow != nil {
		t.Errorf("another server got a shell: %+v", st.Allow)
	}
	// setting the allowlist leaves the shell alone
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", tokyo), map[string]any{"on": false, "tcp": []int{8080}, "confirm": true}, 200)
	if st := stateOf(t, h, tokyo); st.Allow == nil || slices.Contains(st.Allow.Addrs, "198.51.100.7") {
		t.Errorf("the allowlist's change took the shell off: %+v", st.Allow)
	}

	// kept: no end; the way in stays: the last servers outside cannot all go in
	b.must("POST", path+"/keep", map[string]any{}, 400)
	b.must("POST", path+"/keep", map[string]any{"confirm": true}, 200)
	if st := stateOf(t, h, tokyo); st.Allow == nil || st.Allow.Until != 0 {
		t.Errorf("kept: %+v", st.Allow)
	}
	ctx := context.Background()
	_, _ = h.p.db.Exec1(`UPDATE servers SET online = 0 WHERE id = ?`, old)
	b.must("PUT", fmt.Sprintf("/api/servers/%d/shell", osaka), on, 400)

	// the others' addresses change: the shell follows
	h.p.shellJob(ctx)
	helloCaps(t, h, osaka, "203.0.113.77", caps)
	h.p.shellJob(ctx)
	if st := stateOf(t, h, tokyo); !slices.Contains(st.Allow.Addrs, "203.0.113.77") || slices.Contains(st.Allow.Addrs, "203.0.113.11") {
		t.Errorf("the new address: %v", st.Allow.Addrs)
	}

	// what those let in see from outside says nothing about anyone else
	srv, err := h.p.serverByID(ctx, tokyo)
	if err != nil {
		t.Fatal(err)
	}
	inv := &proto.Inventory{At: now(), Ports: []proto.InvPort{
		{Proto: "tcp", Port: 22, Family: "ipv4", Bind: "0.0.0.0", Active: true, Service: "ssh", Program: "sshd"},
		{Proto: "tcp", Port: 8080, Family: "ipv4", Bind: "0.0.0.0", Active: true, Service: "other", Program: "nginx"}}}
	seen := []reachSeen{{From: osaka, Addr: "203.0.113.10", Port: 22, State: proto.ReachOpen, At: now()},
		{From: osaka, Addr: "203.0.113.10", Port: 8080, State: proto.ReachOpen, At: now()}}
	got := listenPorts(srv, inv, seen)
	if len(got) != 2 || got[0].Outside != "limited" || got[1].Outside != "open" {
		t.Errorf("seen from inside: %+v", got)
	}

	// a trial nobody keeps ends
	b.must("PUT", path, map[string]any{"on": false, "confirm": true}, 200)
	if st := stateOf(t, h, tokyo); st.Allow != nil {
		t.Errorf("taken out: %+v", st.Allow)
	}
	b.must("PUT", path, on, 200)
	srv, _ = h.p.serverByID(ctx, tokyo)
	sa := *srv.Allowlist
	sa.ShellUntil = now() - 1
	if err := h.p.saveAllow(srv, sa); err != nil {
		t.Fatal(err)
	}
	h.p.shellJob(ctx)
	srv, _ = h.p.serverByID(ctx, tokyo)
	if sa := srv.Allowlist; sa != nil && sa.Shell {
		t.Errorf("the trial did not end: %+v", srv.Allowlist)
	}
}
