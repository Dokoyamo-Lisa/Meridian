package panel

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestCheckLine: every hop of the main way and the backups is asked of the server it starts at, a hop
// two ways share once; what cannot be checked says why, and a protocol without a line is refused.
func TestCheckLine(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	mk := func(name, addr string) int64 {
		sid := id(b.must("POST", "/api/servers", map[string]any{"name": name, "address": addr, "protocols": []string{}}, 201)["server"].(map[string]any)["id"])
		return sid
	}
	node := func(srv int64, body map[string]any) int64 {
		return id(b.must("POST", fmt.Sprintf("/api/servers/%d/nodes", srv), body, 201)["id"])
	}
	sa, sm, sx, sk := mk("A", "203.0.113.91"), mk("Middle", "198.51.100.91"), mk("Exit", "198.51.100.92"), mk("Backup", "198.51.100.93")
	reported(t, h, sa, []string{"203.0.113.91"}, `{"nftables":true,"certs":true}`)
	exit := node(sx, map[string]any{"kind": "vless", "port": 8443})
	mid := node(sm, map[string]any{"kind": "vless", "pass_node": exit})
	hy := node(sk, map[string]any{"kind": "hysteria2"})
	entry := node(sa, map[string]any{"kind": "vless", "pass_node": mid, "pass_backups": []int64{exit, hy, -1}})

	path := func(n int64) string { return fmt.Sprintf("/api/nodes/%d/check-line", n) }
	raw, _ := json.Marshal(b.must("POST", path(entry), nil, 202))
	var got lineCheck
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Ways) != 3 || len(got.Ways[0].Hops) != 2 || len(got.Ways[1].Hops) != 1 || len(got.Ways[2].Hops) != 1 {
		t.Fatalf("ways: %s", raw)
	}
	if h0 := got.Ways[0].Hops[0]; h0.From != "A" || h0.To != "Middle" || h0.Action == 0 {
		t.Errorf("first hop: %+v", h0)
	}
	if h1 := got.Ways[0].Hops[1]; h1.Action != 0 || !strings.Contains(h1.Why, "not connected yet") {
		t.Errorf("a hop from a server that never connected: %+v", h1)
	}
	if hb := got.Ways[2].Hops[0]; hb.Action != 0 || !strings.Contains(hb.Why, "UDP") {
		t.Errorf("Hysteria2: %+v", hb)
	}
	var args string
	var srv int64
	h.p.db.QueryRow(`SELECT args, server_id FROM actions WHERE id = ?`, got.Ways[1].Hops[0].Action).Scan(&args, &srv)
	var c proto.ExitCheck
	_ = json.Unmarshal([]byte(args), &c)
	if srv != sa || c != (proto.ExitCheck{Host: "198.51.100.92", Port: 8443}) {
		t.Errorf("the backup's check: server %d, %s", srv, args)
	}

	if code, m, _ := b.do("POST", path(exit), nil); code != 400 || !strings.Contains(fmt.Sprint(m["error"]), "no line") {
		t.Errorf("no line: %d %v", code, m)
	}
	b.must("PATCH", fmt.Sprintf("/api/nodes/%d", exit), map[string]any{"enabled": false}, 200)
	if raw, _ := json.Marshal(b.must("POST", path(entry), nil, 202)); !strings.Contains(string(raw), "turned off") {
		t.Errorf("an exit turned off: %s", raw)
	}
	tok := b.must("POST", "/api/tokens", map[string]any{"name": "ro", "scope": "read"}, 201)["token"].(string)
	if code, _, _ := h.bearer(tok).do("POST", path(entry), nil); code != 403 {
		t.Errorf("a read-only token: %d", code)
	}
}
