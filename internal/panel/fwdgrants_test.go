package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// fwdSetup makes a server whose agent runs users' rules, and two users who can sign in.
func fwdSetup(t *testing.T) (h *harness, owner *client, sid, alice, bob int64) {
	t.Helper()
	h = newHarness(t)
	owner = h.browser()
	owner.login("owner", "owner-password-1")
	sid = id(owner.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.1"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.1", proto.Caps{Systemd: true, Nftables: true, UserForwards: true})
	mk := func(name string) int64 {
		var made []map[string]any
		_, _, raw := owner.do("POST", "/api/users", map[string]any{"name": name, "username": name, "password": name + "-password-1"})
		if err := json.Unmarshal(raw, &made); err != nil || len(made) != 1 {
			t.Fatalf("user %s: %s", name, raw)
		}
		return id(made[0]["id"])
	}
	return h, owner, sid, mk("alice"), mk("bob")
}

func userForwards(st *proto.State) []proto.Forward {
	var out []proto.Forward
	for _, f := range st.Forwards {
		if f.Group > 0 {
			out = append(out, f)
		}
	}
	return out
}

func fwdReport(t *testing.T, h *harness, sid, seq int64, fwds ...proto.FwdTraffic) {
	t.Helper()
	srv, _ := h.p.serverByID(context.Background(), sid)
	if _, err := h.p.ingest(context.Background(), srv, &proto.Report{Instance: "i", Batch: &proto.Batch{Seq: seq, To: now(), Forwards: fwds}}); err != nil {
		t.Fatal(err)
	}
}

// TestUserForwarding: the supervisor lets a user forward ports on a server; the user makes rules on
// their own page within what they may use; the rules reach the server with their limits; others
// can't see or touch them; and usage, quota, end dates and switches stop and start them as they should.
func TestUserForwarding(t *testing.T) {
	h, owner, sid, alice, bob := fwdSetup(t)
	ctx := context.Background()

	// the supervisor's API only: users and read-only tokens can't give themselves access
	a := h.browser()
	a.login("alice", "alice-password-1")
	b := h.browser()
	b.login("bob", "bob-password-1")
	grantBody := map[string]any{"user_id": alice, "server_id": sid, "network": "tcp", "port_from": 20000, "port_to": 20009,
		"max_rules": 2, "quota": 10_000, "mbps": 50}
	if code, _, _ := a.do("POST", "/api/forward-grants", grantBody); code != 401 {
		t.Fatalf("a user created an authorization: %d", code)
	}
	ro := h.bearer(owner.must("POST", "/api/tokens", map[string]any{"name": "ro", "scope": "read"}, 201)["token"].(string))
	if code, _, _ := ro.do("POST", "/api/forward-grants", grantBody); code != 403 {
		t.Fatalf("a read-only token created an authorization: %d", code)
	}
	owner.must("POST", "/api/forward-grants", map[string]any{"user_id": alice, "server_id": sid, "port_from": 30, "port_to": 20}, 400)
	owner.must("POST", "/api/forward-grants", map[string]any{"user_id": alice, "server_id": sid, "allow_targets": []string{"0.0.0.0/0"}}, 400)
	g := id(owner.must("POST", "/api/forward-grants", grantBody, 201)["id"])
	owner.must("POST", "/api/forward-grants", grantBody, 409) // one per user and server

	// bob has none: an empty page, and nothing of alice's
	if m := b.must("GET", "/api/portal/forwards", nil, 200); len(m["grants"].([]any)) != 0 {
		t.Fatalf("bob sees authorizations: %v", m)
	}
	page := a.must("GET", "/api/portal/forwards", nil, 200)["grants"].([]any)
	if len(page) != 1 || page[0].(map[string]any)["state"] != "active" || page[0].(map[string]any)["allow_targets"] != nil {
		t.Fatalf("alice's page: %v", page)
	}

	// where rules may lead: never the server, private networks, metadata, local names
	rule := func(c *client, body map[string]any, want int) map[string]any {
		t.Helper()
		body["grant_id"] = g
		return c.must("POST", "/api/portal/forwards", body, want)
	}
	for _, bad := range []string{"203.0.113.1:22", "127.0.0.1:80", "10.0.0.5:80", "169.254.169.254:80", "[fd00::1]:80",
		"metadata.google.internal:80", "localhost:80", "printer.local:631", "example.com", "198.51.100.7:0"} {
		if m := rule(a, map[string]any{"target": bad}, 400); m["error"] == "" {
			t.Errorf("%s was accepted", bad)
		}
	}
	rule(a, map[string]any{"target": "198.51.100.7:443", "network": "udp"}, 400)                      // TCP only
	rule(a, map[string]any{"target": "198.51.100.7:443", "listen_port": 30000}, 400)                  // outside the range
	rule(b, map[string]any{"target": "198.51.100.7:443"}, 404)                                        // not bob's
	rule(a, map[string]any{"target": "198.51.100.7:443", "sources": []string{"not-an-address"}}, 400) // sources checked
	r1 := rule(a, map[string]any{"target": "198.51.100.7:443", "listen_port": 20005, "sources": []string{"192.0.2.0/24"}}, 201)
	rule(a, map[string]any{"target": "198.51.100.7:443", "listen_port": 20005}, 409) // taken
	r2 := rule(a, map[string]any{"target": "example.com:8443", "name": "web"}, 201)  // a port picked in the range
	if p := int(id(r2["listen_port"])); p < 20000 || p > 20009 || r1["address"] != "203.0.113.1:20005" {
		t.Fatalf("picked %d, address %v", p, r1["address"])
	}
	rule(a, map[string]any{"target": "198.51.100.8:443"}, 403) // max_rules
	// the supervisor's own forwards can't take a user's port either
	owner.must("POST", fmt.Sprintf("/api/servers/%d/forwards", sid), map[string]any{"listen_port": 20005, "target": "198.51.100.9:1"}, 409)

	// the server gets both, as kernel forwards in alice's group, with its limit
	st := stateOf(t, h, sid)
	uf := userForwards(st)
	if len(uf) != 2 || uf[0].Group != g || uf[0].Engine != "nft" || len(st.FwdGroups) != 1 || st.FwdGroups[0].Mbps != 50 {
		t.Fatalf("state: %+v %+v", uf, st.FwdGroups)
	}
	if uf[0].ListenPort == 20005 && (len(uf[0].Sources) != 1 || uf[0].Sources[0] != "192.0.2.0/24") {
		t.Fatalf("sources: %+v", uf[0])
	}

	// bob can't change or remove alice's rule; alice can
	r1p := fmt.Sprintf("/api/portal/forwards/%d", id(r1["id"]))
	b.must("PATCH", r1p, map[string]any{"enabled": false}, 404)
	b.must("DELETE", r1p, nil, 404)
	a.must("PATCH", r1p, map[string]any{"target": "10.1.1.1:80"}, 400)
	a.must("PATCH", r1p, map[string]any{"enabled": false}, 200)
	if len(userForwards(stateOf(t, h, sid))) != 1 {
		t.Fatal("a rule the user turned off still runs")
	}

	// usage: upload plus download, shared; 80% and all of it - then every rule stops
	fwdReport(t, h, sid, 1, proto.FwdTraffic{ID: id(r2["id"]), Up: 3000, Down: 5000})
	gr, _ := h.p.fwdGrantByID(ctx, g)
	if gr.Used != 8000 || gr.UsedTotal != 8000 {
		t.Fatalf("used %d / %d", gr.Used, gr.UsedTotal)
	}
	// removing a rule gives nothing back, and what the server still reports for it counts
	a.must("DELETE", fmt.Sprintf("/api/portal/forwards/%d", id(r2["id"])), nil, 200)
	fwdReport(t, h, sid, 2, proto.FwdTraffic{ID: id(r2["id"]), Up: 1000, Down: 1500})
	gr, _ = h.p.fwdGrantByID(ctx, g)
	if gr.Used != 10_500 {
		t.Fatalf("after removing: used %d", gr.Used)
	}
	a.must("PATCH", r1p, map[string]any{"enabled": true}, 200) // allowed (it just won't run)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatalf("out of data, %d rules still run", n)
	}
	var kinds []string
	rows, _ := h.p.db.Query(`SELECT kind FROM events WHERE kind LIKE 'fwd_%' ORDER BY id`)
	for rows.Next() {
		var k string
		rows.Scan(&k)
		kinds = append(kinds, k)
	}
	rows.Close()
	if !strings.Contains(strings.Join(kinds, ","), "fwd_quota_near") || !strings.Contains(strings.Join(kinds, ","), "fwd_quota_reached") {
		t.Fatalf("events: %v", kinds)
	}
	// more data: back by itself
	gp := fmt.Sprintf("/api/forward-grants/%d", g)
	owner.must("PATCH", gp, map[string]any{"quota": 100_000}, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 1 {
		t.Fatalf("with data again, %d rules run", n)
	}

	// the supervisor turns the rule off: the user can't turn it on, and their own switch stays theirs
	owner.must("PATCH", fmt.Sprintf("/api/forwards/%d", id(r1["id"])), map[string]any{"enabled": false}, 200)
	a.must("PATCH", r1p, map[string]any{"enabled": true}, 403)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("a rule the supervisor turned off runs")
	}
	owner.must("PATCH", fmt.Sprintf("/api/forwards/%d", id(r1["id"])), map[string]any{"enabled": true}, 200)
	owner.must("PATCH", fmt.Sprintf("/api/forwards/%d", id(r1["id"])), map[string]any{"engine": "realm"}, 400)

	// an end date stops the rules, a later one brings them back
	owner.must("PATCH", gp, map[string]any{"expires_at": now() - 1}, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("an ended authorization runs")
	}
	if m := a.must("GET", "/api/portal/forwards", nil, 200)["grants"].([]any)[0].(map[string]any); m["state"] != "expired" {
		t.Fatalf("state %v", m["state"])
	}
	a.must("POST", "/api/portal/forwards", map[string]any{"grant_id": g, "target": "198.51.100.7:80"}, 403)
	owner.must("PATCH", gp, map[string]any{"expires_at": 0}, 200)
	// off, or the user paused: stopped; narrowing the ports stops a rule outside them
	owner.must("PATCH", gp, map[string]any{"enabled": false}, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("a disabled authorization runs")
	}
	owner.must("PATCH", gp, map[string]any{"enabled": true, "port_from": 20000, "port_to": 20001}, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("a rule outside the ports runs")
	}
	owner.must("PATCH", gp, map[string]any{"port_from": 20000, "port_to": 20009}, 200)
	owner.must("POST", fmt.Sprintf("/api/users/%d/pause", alice), nil, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("a paused user's rule runs")
	}
	owner.must("POST", fmt.Sprintf("/api/users/%d/resume", alice), nil, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 1 {
		t.Fatal("the rule did not come back")
	}

	// reset usage; the supervisor allows a private network; revoking removes everything
	owner.must("POST", gp+"/reset-usage", nil, 200)
	gr, _ = h.p.fwdGrantByID(ctx, g)
	if gr.Used != 0 || gr.UsedTotal != 10_500 {
		t.Fatalf("after reset: %d / %d", gr.Used, gr.UsedTotal)
	}
	owner.must("PATCH", gp, map[string]any{"allow_targets": []string{"10.1.0.0/16"}}, 200)
	a.must("PATCH", r1p, map[string]any{"target": "10.1.1.1:80"}, 200)
	if uf := userForwards(stateOf(t, h, sid)); len(uf) != 1 || len(uf[0].Allow) != 1 || uf[0].Allow[0] != "10.1.0.0/16" {
		t.Fatalf("allowed: %+v", uf)
	}
	if list := owner.must("GET", fmt.Sprintf("/api/forward-grants/%d", g), nil, 200); len(list["rules"].([]any)) != 1 {
		t.Fatalf("supervisor's view: %v", list)
	}
	owner.must("DELETE", gp, nil, 200)
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("a revoked authorization's rule runs")
	}
	a.must("PATCH", r1p, map[string]any{"enabled": false}, 404)
	_ = bob
}

// TestUserForwardingNeedsAgent: an agent that can't run users' rules gets none, and a deleted user's
// authorizations and rules go with them.
func TestUserForwardingNeedsAgent(t *testing.T) {
	h, owner, sid, alice, _ := fwdSetup(t)
	g := id(owner.must("POST", "/api/forward-grants", map[string]any{"user_id": alice, "server_id": sid}, 201)["id"])
	a := h.browser()
	a.login("alice", "alice-password-1")
	a.must("POST", "/api/portal/forwards", map[string]any{"grant_id": g, "target": "198.51.100.7:443"}, 201)
	helloCaps(t, h, sid, "203.0.113.1", proto.Caps{Systemd: true, Nftables: true}) // an older agent
	if n := len(userForwards(stateOf(t, h, sid))); n != 0 {
		t.Fatal("an agent without UserForwards got a user's rule")
	}
	if m := a.must("GET", "/api/portal/forwards", nil, 200)["grants"].([]any)[0].(map[string]any); m["state"] != "unsupported" {
		t.Fatalf("state %v", m["state"])
	}
	owner.must("DELETE", fmt.Sprintf("/api/users/%d", alice), nil, 200)
	var n int
	h.p.db.QueryRow(`SELECT COUNT(*) FROM forwards WHERE grant_id > 0`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rules of a deleted user are left", n)
	}
}

func TestUserTargetChecks(t *testing.T) {
	srv := &Server{IPv4: "203.0.113.1", IPv6: "2001:db8:1::1", Addrs: []string{"192.0.2.10"}}
	for target, allow := range map[string][]string{
		"192.0.2.10:80":       {"self"},
		"10.0.0.1:80":         {"10.0.0.0/8"},
		"169.254.169.254:80":  {"169.254.169.254/32"},
		"[2001:db8:1::1]:443": {"self"},
		"198.51.100.1:443":    nil,
		"example.com:443":     nil,
	} {
		if _, err := userTarget(target, srv, allow); err != nil {
			t.Errorf("%s with %v: %v", target, allow, err)
		}
	}
	for _, target := range []string{"192.0.2.10:80", "[::1]:80", "[::ffff:10.0.0.1]:80", "100.64.0.1:80", "224.0.0.1:80", "a.internal:1"} {
		if _, err := userTarget(target, srv, []string{"10.0.0.0/8"}); err == nil && target != "[::ffff:10.0.0.1]:80" {
			t.Errorf("%s was accepted", target)
		}
	}
}

// TestUserForwardsInPortPolicy: a server's port policy lets users' running rules in.
func TestUserForwardsInPortPolicy(t *testing.T) {
	st := &proto.State{Policy: &proto.PortPolicy{Ports: []proto.PolicyPort{{Proto: "tcp", Port: 22, Program: "sshd", Access: proto.PolicyEntries}}},
		Forwards: []proto.Forward{{ID: 1, ListenPort: 20001, Network: "tcp+udp", Group: 3}, {ID: 2, ListenPort: 30000, Network: "tcp"}}}
	before := policyRev(st.Policy)
	st.Policy.Rev = before
	policyUserForwards(st)
	if len(st.Policy.Ports) != 3 || st.Policy.Ports[1].Port != 20001 || st.Policy.Ports[1].Program != "kernel" || st.Policy.Rev == before {
		t.Fatalf("%+v", st.Policy)
	}
}
