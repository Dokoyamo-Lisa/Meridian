package panel

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// TestUserOwnDeviceLimit: a user limits how many devices use their account at once, on their own
// page - never above the supervisor's limit - and devices beyond it are turned away for that user
// alone: another user behind the same address, or with more devices, is not affected.
func TestUserOwnDeviceLimit(t *testing.T) {
	h := newHarness(t)
	owner := h.browser()
	owner.login("owner", "owner-password-1")
	sid := id(owner.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.1", "protocols": []any{"vless"}}, 201)["server"].(map[string]any)["id"])
	mk := func(name, pass string, extra map[string]any) int64 {
		body := map[string]any{"name": name, "username": name, "password": pass}
		for k, v := range extra {
			body[k] = v
		}
		var made []map[string]any
		_, _, raw := owner.do("POST", "/api/users", body)
		if err := json.Unmarshal(raw, &made); err != nil || len(made) != 1 {
			t.Fatalf("user %s: %s", name, raw)
		}
		return id(made[0]["id"])
	}
	alice := mk("alice", "alice-password-1", nil)
	bob := mk("bob", "bob-password-1", map[string]any{"ip_limit": 3}) // the supervisor's limit, an alert only

	a := h.browser()
	a.login("alice", "alice-password-1")
	b := h.browser()
	b.login("bob", "bob-password-1")

	// the choice: 1 to the supervisor's limit (30 without one); 0 removes it; only the user's own session
	for _, bad := range []int{-1, 31} {
		a.must("POST", "/api/portal/ip-limit", map[string]any{"limit": bad}, 400)
	}
	b.must("POST", "/api/portal/ip-limit", map[string]any{"limit": 4}, 400) // above bob's 3
	if code, _, _ := owner.do("POST", "/api/portal/ip-limit", map[string]any{"limit": 1}); code != 401 {
		t.Errorf("the supervisor's session set a user's own limit: %d", code)
	}
	if v := a.must("POST", "/api/portal/ip-limit", map[string]any{"limit": 1}, 200); id(v["self_ip_limit"]) != 1 || id(v["self_ip_max"]) != 30 {
		t.Errorf("alice's limit: %v", v)
	}
	b.must("POST", "/api/portal/ip-limit", map[string]any{"limit": 2}, 200)

	// alice and bob share the phone's address (198.51.100.7); alice's laptop came later
	subs, err := h.p.subsOf(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	h.p.countDevices(1, subs, map[int64][]onlineIP{
		alice: {{IP: "198.51.100.7", Since: 100}, {IP: "203.0.113.50", Since: 200}},
		bob:   {{IP: "198.51.100.7", Since: 150}, {IP: "192.0.2.9", Since: 300}},
	})
	if got := h.p.devices.awayOf(alice); fmt.Sprint(got) != "[203.0.113.50]" {
		t.Errorf("alice's devices turned away: %v, want her laptop", got)
	}
	if got := h.p.devices.awayOf(bob); len(got) != 0 {
		t.Errorf("bob is affected by alice's limit: %v", got)
	}
	// on an Xray protocol they are turned away by a routing rule for that user alone
	raw, _ := json.Marshal(stateOf(t, h, sid))
	state := string(raw)
	if !strings.Contains(state, fmt.Sprintf(`"ruleTag":"dev-s%d"`, alice)) || !strings.Contains(state, `"source":["203.0.113.50"]`) {
		t.Errorf("alice's laptop is not turned away on the server: %s", state)
	}
	if strings.Contains(state, fmt.Sprintf(`"dev-s%d"`, bob)) || strings.Contains(state, `"source":["198.51.100.7"`) {
		t.Errorf("a rule that reaches others: %s", state)
	}

	// her page says so; removing it lets the laptop back at the next count
	var me portalMe
	_, _, raw = a.do("GET", "/api/portal/me", nil)
	if err := json.Unmarshal(raw, &me); err != nil || me.SelfLimit != 1 || fmt.Sprint(me.Away) != "[203.0.113.50]" {
		t.Errorf("her page: %s", raw)
	}
	a.must("POST", "/api/portal/ip-limit", map[string]any{"limit": 0}, 200)
	subs, _ = h.p.subsOf(t.Context(), 1)
	h.p.countDevices(1, subs, map[int64][]onlineIP{alice: {{IP: "198.51.100.7", Since: 100}, {IP: "203.0.113.50", Since: 200}}})
	if got := h.p.devices.awayOf(alice); len(got) != 0 {
		t.Errorf("still turned away after removing her limit: %v", got)
	}
}
