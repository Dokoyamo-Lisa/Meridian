package panel

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// TestBulkUsers: several users' limits change at once, each keeping what was left out; a request with
// anything wrong changes nobody.
func TestBulkUsers(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.9"}, 201)["server"].(map[string]any)["id"])
	node := func(kind string) int64 {
		return id(b.must("POST", fmt.Sprintf("/api/servers/%d/nodes", sid), map[string]any{"kind": kind}, 201)["id"])
	}
	vless, ss := node("vless"), node("shadowsocks")
	node("hysteria2")
	if code, _, raw := b.do("POST", "/api/users", map[string]any{"name": "u", "count": 3}); code != 201 {
		t.Fatalf("%d %s", code, raw)
	}
	var ids []int64
	rows, err := h.p.db.Query(`SELECT id FROM subs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, n)
	}
	rows.Close()
	if len(ids) != 3 {
		t.Fatalf("users: %v", ids)
	}
	sub := func(i int) *Sub {
		t.Helper()
		s, err := h.p.subByID(t.Context(), ids[i])
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	const path = "/api/users/limits"
	past, later := now()-40*86400, now()+10*86400
	b.must("PATCH", fmt.Sprintf("/api/users/%d", ids[0]), map[string]any{"quota": 5 << 30, "expires_at": later,
		"site_block": map[string]any{"sites": []string{"google.com"}, "protocols": []int64{ss}}}, 200)
	b.must("PATCH", fmt.Sprintf("/api/users/%d", ids[1]), map[string]any{"expires_at": past}, 200)

	for name, body := range map[string]map[string]any{
		"nobody":        {"ids": []int64{}, "ip_limit": 2},
		"nothing":       {"ids": ids},
		"a bad site":    {"ids": ids, "ip_limit": 2, "sites": map[string]any{"mode": "add", "sites": []string{"not a site"}}},
		"a bad mode":    {"ids": ids, "device_mode": "kick"},
		"two end dates": {"ids": ids, "expires_at": later, "extend_days": 3},
	} {
		if code, _, raw := b.do("PATCH", path, body); code != 400 {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	if code, _, _ := b.do("PATCH", path, map[string]any{"ids": append(slices.Clone(ids), 99999), "ip_limit": 2}); code != 404 {
		t.Errorf("an unknown user: %d", code)
	}
	if sub(0).IPLimit != 0 {
		t.Error("a refused request changed a user")
	}

	r := b.must("PATCH", path, map[string]any{"ids": ids, "ip_limit": 3, "device_mode": "refuse", "speed_limit": 200, "extend_days": 30,
		"sites": map[string]any{"mode": "add", "sites": []string{"https://Anthropic.com/x"}}}, 200)
	if r["changed"].(float64) != 3 || len(r["failed"].([]any)) != 0 {
		t.Fatalf("%v", r)
	}
	for i := range ids {
		if s := sub(i); s.IPLimit != 3 || s.DeviceMode != "refuse" || s.SpeedLimit != 200 {
			t.Errorf("user %d: %d %q %d", i, s.IPLimit, s.DeviceMode, s.SpeedLimit)
		}
	}
	if s := sub(0); s.Quota != 5<<30 || !slices.Equal(s.SiteBlock.Sites, []string{"google.com", "anthropic.com"}) || !slices.Equal(s.SiteBlock.Protocols, []int64{ss}) {
		t.Errorf("their own were not kept: %d %+v", s.Quota, s.SiteBlock)
	}
	if s := sub(1); !slices.Equal(s.SiteBlock.Sites, []string{"anthropic.com"}) || !slices.Equal(s.SiteBlock.Protocols, []int64{vless, ss}) {
		t.Errorf("every protocol that can: %+v", s.SiteBlock)
	}
	loc := h.p.loc()
	if got, want := sub(0).ExpiresAt, time.Unix(later, 0).In(loc).AddDate(0, 0, 30).Unix(); got != want {
		t.Errorf("extended to %d, want %d", got, want)
	}
	if got := sub(1).ExpiresAt; got < now()+29*86400 || got > now()+32*86400 {
		t.Errorf("a passed date counts from today: %d", got)
	}
	if got := sub(2).ExpiresAt; got != 0 {
		t.Errorf("no end date stays none: %d", got)
	}

	b.must("PATCH", path, map[string]any{"ids": ids[:2], "servers": []int64{}, "protocols": []int64{ss}}, 200)
	if !slices.Equal(sub(1).Scope.Nodes, []int64{ss}) || len(sub(2).Scope.Nodes) != 0 {
		t.Errorf("access: %+v %+v", sub(1).Scope, sub(2).Scope)
	}
	b.must("PATCH", path, map[string]any{"ids": ids, "sites": map[string]any{"mode": "remove", "sites": []string{"anthropic.com"}}}, 200)
	if !slices.Equal(sub(0).SiteBlock.Sites, []string{"google.com"}) || len(sub(1).SiteBlock.Sites) != 0 {
		t.Errorf("removed: %+v %+v", sub(0).SiteBlock, sub(1).SiteBlock)
	}
	b.must("PATCH", path, map[string]any{"ids": ids[:1], "sites": map[string]any{"mode": "replace", "sites": []string{"x.com"}, "everywhere": true}}, 200)
	if s := sub(0).SiteBlock; !slices.Equal(s.Sites, []string{"x.com"}) || !slices.Equal(s.Protocols, []int64{vless, ss}) {
		t.Errorf("everywhere: %+v", s)
	}
	b.must("PATCH", path, map[string]any{"ids": ids, "sites": map[string]any{"mode": "replace"}}, 200)
	if len(sub(0).SiteBlock.Sites) != 0 {
		t.Errorf("none any more: %+v", sub(0).SiteBlock)
	}
}
