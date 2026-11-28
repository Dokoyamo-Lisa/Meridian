package panel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// from sends a request as if it came from ip (the test server is a trusted proxy: loopback).
func (c *client) from(ip, method, path string, body any) (int, map[string]any, string) {
	c.h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.h.srv.URL+path, rd)
	req.Header.Set("X-Forwarded-For", ip)
	req.Header.Set("X-Meridian", "1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, string(raw)
}

// TestUsersRegisterAddresses: on a server that lets in registered addresses only, its state carries
// the addresses its users registered - from their page or their app's personal key. Each user's are
// their own: up to their reg_ips, the one seen longest ago making way, one new a minute; an IPv6
// address counts as its /64; an address of one of the servers (a request through a proxy) is refused.
func TestUsersRegisterAddresses(t *testing.T) {
	h := newHarness(t)
	owner := h.browser()
	owner.login("owner", "owner-password-1")
	sid := id(owner.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.1", "protocols": []any{"vless"}}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.1", proto.Caps{Systemd: true, Nftables: true, HostAllow: true, UserAllow: true})
	mk := func(name string, extra map[string]any) int64 {
		body := map[string]any{"name": name, "username": name, "password": name + "-password-1"}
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
	alice := mk("alice", map[string]any{"reg_ips": 2})
	bob := mk("bob", nil)
	owner.must("POST", "/api/users", map[string]any{"name": "x", "reg_ips": 31}, 400)

	// off: nothing in the state; on (browser, confirmed): an empty list - nobody registered yet
	if st := stateOf(t, h, sid); st.UserAllow != nil {
		t.Fatalf("off: %+v", st.UserAllow)
	}
	path := fmt.Sprintf("/api/servers/%d/allowlist", sid)
	full := h.bearer(owner.must("POST", "/api/tokens", map[string]any{"name": "t", "scope": "full"}, 201)["token"].(string))
	if code, _, _ := full.do("PUT", path, map[string]any{"users": true, "confirm": true}); code != 403 {
		t.Errorf("a token turned it on: %d", code)
	}
	owner.must("PUT", path, map[string]any{"users": true, "confirm": true}, 200)
	if st := stateOf(t, h, sid); st.UserAllow == nil || len(st.UserAllow.Addrs) != 0 || st.Allow != nil {
		t.Fatalf("on: %+v (the SSH allowlist stays off: %+v)", st.UserAllow, st.Allow)
	}

	a := h.browser()
	a.login("alice", "alice-password-1")
	b := h.browser()
	b.login("bob", "bob-password-1")
	reg := func(c *client, ip string, want int) map[string]any {
		t.Helper()
		code, m, raw := c.from(ip, "POST", "/api/portal/ips", nil)
		if code != want {
			t.Fatalf("registering %s: %d %s", ip, code, raw)
		}
		return m
	}
	if m := reg(a, "198.51.100.10", 200); m["added"] != true || m["addr"] != "198.51.100.10" {
		t.Errorf("the first: %v", m)
	}
	reg(a, "198.51.100.11", 429) // one new a minute
	if m := reg(a, "198.51.100.10", 200); m["added"] != false {
		t.Errorf("confirming is not limited and adds nothing: %v", m)
	}
	reg(a, "203.0.113.1", 400) // one of the servers: through a proxy
	reg(a, "10.0.0.5", 400)

	// the oldest makes way
	h.p.limiter.reset(fmt.Sprintf("regip:%d", alice))
	if _, err := h.p.db.Exec(`UPDATE user_ips SET seen_at = seen_at - 100 WHERE sub_id = ?`, alice); err != nil {
		t.Fatal(err)
	}
	reg(a, "2001:db8:1:2:aaaa::1", 200) // its /64
	h.p.limiter.reset(fmt.Sprintf("regip:%d", alice))
	m := reg(a, "198.51.100.12", 200)
	if m["removed"] != "198.51.100.10" {
		t.Errorf("the one seen longest ago should make way: %v", m)
	}
	ips, _ := h.p.userIPs(t.Context(), alice)
	var addrs []string
	for _, r := range ips {
		addrs = append(addrs, r.Addr)
	}
	slices.Sort(addrs)
	if fmt.Sprint(addrs) != "[198.51.100.12 2001:db8:1:2::/64]" {
		t.Errorf("alice's: %v", addrs)
	}

	// bob's are his own
	reg(b, "192.0.2.20", 200)
	if ips, _ := h.p.userIPs(t.Context(), alice); len(ips) != 2 {
		t.Errorf("bob's registration touched alice's: %+v", ips)
	}
	st := stateOf(t, h, sid)
	for _, want := range []string{"198.51.100.12", "2001:db8:1:2::/64", "192.0.2.20"} {
		if !slices.Contains(st.UserAllow.Addrs, want) {
			t.Errorf("%s not in the state: %v", want, st.UserAllow.Addrs)
		}
	}

	// the app: personal key, plugin, module, script
	var v userIPsView
	_, _, raw := a.do("GET", "/api/portal/ips", nil)
	if err := json.Unmarshal(raw, &v); err != nil || v.Key == "" || v.Limit != 2 || fmt.Sprint(v.Servers) != "[Tokyo]" {
		t.Fatalf("her page: %s", raw)
	}
	app := h.browser()
	app.csrf = false
	h.p.limiter.reset(fmt.Sprintf("regip:%d", alice))
	if code, _, text := app.from("198.51.100.30", "POST", "/u/"+v.Key+"/register", nil); code != 200 || !strings.Contains(text, "198.51.100.30 registered") {
		t.Errorf("the app: %d %s", code, text)
	}
	if code, _, _ := app.from("198.51.100.31", "POST", "/u/"+strings.Repeat("x", 32)+"/register", nil); code != 401 {
		t.Errorf("a wrong key: %d", code)
	}
	for file, want := range map[string][]string{
		"loon.plugin":    {"network-changed script-path=", "/register.js", ",DIRECT", "[Rule]"},
		"surge.sgmodule": {"event-name=network-changed", "/register.js", ",DIRECT"},
		"register.js":    {`node: "DIRECT"`, `policy: "DIRECT"`, "/u/" + v.Key + "/register", "$done()"},
	} {
		code, _, text := app.from("198.51.100.30", "GET", "/u/"+v.Key+"/"+file, nil)
		for _, w := range want {
			if code != 200 || !strings.Contains(text, w) {
				t.Errorf("%s: %d, missing %q in:\n%s", file, code, w, text)
			}
		}
	}
	// a new key: the old one stops working
	a.must("POST", "/api/portal/ips/key", nil, 200)
	if code, _, _ := app.from("198.51.100.30", "POST", "/u/"+v.Key+"/register", nil); code != 401 {
		t.Errorf("the old key still works: %d", code)
	}

	// the supervisor: the list, and a lower limit keeps the newest
	l := owner.must("GET", fmt.Sprintf("/api/users/%d/registered", alice), nil, 200)
	if len(l["ips"].([]any)) != 2 {
		t.Errorf("the supervisor's view: %v", l)
	}
	owner.must("PATCH", fmt.Sprintf("/api/users/%d", alice), map[string]any{"reg_ips": 1}, 200)
	if ips, _ := h.p.userIPs(t.Context(), alice); len(ips) != 1 || ips[0].Addr != "198.51.100.30" {
		t.Errorf("after lowering to 1: %+v", ips)
	}
	a.must("POST", "/api/portal/ips/remove", map[string]any{"addr": "198.51.100.30"}, 200)
	a.must("POST", "/api/portal/ips/remove", map[string]any{"addr": "192.0.2.20"}, 404) // bob's is not hers
	if ips, _ := h.p.userIPs(t.Context(), bob); len(ips) != 1 {
		t.Errorf("bob's address went: %+v", ips)
	}
}
