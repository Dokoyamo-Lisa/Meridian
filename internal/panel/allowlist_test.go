package panel

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestAllowlist: the IP allowlist is turned on, changed and off from a signed-in browser only, with a
// confirmation; it starts as a trial that ends by itself unless kept; servers whose agent runs it get
// the shared list, their own entries and ports and the panel's addresses in their state, the others
// nothing; an API token with full access can only move a named entry, never add one or turn it off.
func TestAllowlist(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	newer := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	older := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.11"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, newer, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	helloCaps(t, h, older, "203.0.113.11", proto.Caps{Systemd: true, Nftables: true})

	home := map[string]any{"name": "home", "addr": "198.51.100.7", "note": "my router"}
	on := map[string]any{"on": true, "entries": []any{home}, "confirm": true}

	// browser only, confirmed, and never empty
	full := b.must("POST", "/api/tokens", map[string]any{"name": "cron", "scope": "full"}, 201)["token"].(string)
	read := b.must("POST", "/api/tokens", map[string]any{"name": "ro", "scope": "read"}, 201)["token"].(string)
	if code, _, _ := h.bearer(full).do("PUT", "/api/allowlist", on); code != 403 {
		t.Errorf("an API token turned the allowlist on: %d", code)
	}
	if m := b.must("PUT", "/api/allowlist", map[string]any{"on": true, "entries": []any{home}}, 400); !strings.Contains(fmt.Sprint(m["error"]), "confirm") {
		t.Errorf("without a confirmation: %v", m["error"])
	}
	if m := b.must("PUT", "/api/allowlist", map[string]any{"on": true, "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "at least one") {
		t.Errorf("an empty allowlist: %v", m["error"])
	}
	for _, bad := range []map[string]any{
		{"name": "Home Router", "addr": "198.51.100.7"},
		{"name": "x", "addr": "0.0.0.0/0"},
		{"name": "x", "addr": "10.0.0.0/4"},
		{"name": "x", "addr": "127.0.0.1"},
		{"name": "x", "addr": "not-an-ip"},
	} {
		b.must("PUT", "/api/allowlist", map[string]any{"on": true, "entries": []any{bad}, "confirm": true}, 400)
	}
	b.must("PUT", "/api/allowlist", map[string]any{"on": true, "entries": []any{home, home}, "confirm": true}, 400)

	// on: a trial first, which reaches the newer agent only
	v := b.must("PUT", "/api/allowlist", on, 200)
	l := v["allowlist"].(map[string]any)
	if l["on"] != true || id(l["until"]) <= now() || id(v["servers"]) != 1 || fmt.Sprint(v["waiting"]) != "[Osaka]" {
		t.Fatalf("turned on: %v", v)
	}
	st := stateOf(t, h, newer)
	if st.Allow == nil || !slices.Contains(st.Allow.Addrs, "198.51.100.7") || st.Allow.Until == 0 {
		t.Fatalf("the state: %+v", st.Allow)
	}
	if st := stateOf(t, h, older); st.Allow != nil {
		t.Errorf("an agent before 1.5.4 got the allowlist: %+v", st.Allow)
	}

	// kept: no end any more
	if code, _, _ := h.bearer(full).do("POST", "/api/allowlist/keep", map[string]any{"confirm": true}); code != 403 {
		t.Errorf("an API token kept the allowlist: %d", code)
	}
	b.must("POST", "/api/allowlist/keep", map[string]any{"confirm": true}, 200)
	if st = stateOf(t, h, newer); st.Allow == nil || st.Allow.Until != 0 {
		t.Fatalf("kept: %+v", st.Allow)
	}

	// a server's own entries and ports, or left out - browser only
	path := fmt.Sprintf("/api/servers/%d/allowlist", newer)
	own := map[string]any{"entries": []any{map[string]any{"name": "office", "addr": "192.0.2.0/24"}}, "tcp": []any{8443, 8443}, "udp": []any{9000}, "confirm": true}
	if code, _, _ := h.bearer(full).do("PUT", path, own); code != 403 {
		t.Errorf("an API token changed a server's allowlist: %d", code)
	}
	b.must("PUT", path, map[string]any{"tcp": []any{70000}, "confirm": true}, 400)
	b.must("PUT", path, own, 200)
	st = stateOf(t, h, newer)
	if !slices.Contains(st.Allow.Addrs, "192.0.2.0/24") || fmt.Sprint(st.Allow.TCP) != "[8443]" || fmt.Sprint(st.Allow.UDP) != "[9000]" {
		t.Errorf("the server's own: %+v", st.Allow)
	}

	// a token moves a named entry - and only that
	move := map[string]any{"ip": "203.0.113.99"}
	if code, _, _ := h.bearer(read).do("PUT", "/api/allowlist/entries/home", move); code != 403 {
		t.Errorf("a read-only token moved an entry: %d", code)
	}
	if code, _, _ := h.bearer(full).do("PUT", "/api/allowlist/entries/nobody", move); code != 404 {
		t.Errorf("a token added an entry: %d", code)
	}
	if code, _, _ := h.bearer(full).do("PUT", "/api/allowlist/entries/home", map[string]any{"ip": "10.0.0.5"}); code != 400 {
		t.Errorf("a private address was taken: %d", code)
	}
	// "auto" is the caller's address; this test's requests come from loopback, which is refused
	if code, _, _ := h.bearer(full).do("PUT", "/api/allowlist/entries/home", map[string]any{}); code != 400 {
		t.Errorf("a loopback caller's address was taken: %d", code)
	}
	code, body, _ := h.bearer(full).do("PUT", "/api/allowlist/entries/home", move)
	if code != 200 || body["changed"] != true {
		t.Fatalf("moving an entry: %d %s", code, body)
	}
	st = stateOf(t, h, newer)
	if slices.Contains(st.Allow.Addrs, "198.51.100.7") || !slices.Contains(st.Allow.Addrs, "203.0.113.99") {
		t.Errorf("after the move: %+v", st.Allow)
	}
	srvMove := map[string]any{"ip": "203.0.113.98", "server_id": newer}
	if code, _, _ := h.bearer(full).do("PUT", "/api/allowlist/entries/office", srvMove); code != 200 {
		t.Errorf("moving a server's own entry: %d", code)
	}
	if st = stateOf(t, h, newer); !slices.Contains(st.Allow.Addrs, "203.0.113.98") {
		t.Errorf("the server's moved entry: %+v", st.Allow)
	}
	lst := b.must("GET", "/api/allowlist", nil, 200)["allowlist"].(map[string]any)
	e := lst["entries"].([]any)[0].(map[string]any)
	if e["addr"] != "203.0.113.99" || e["by"] != "API token" || lst["on"] != true {
		t.Errorf("the list after the move: %v", lst)
	}

	// left out: nothing on that server
	b.must("PUT", path, map[string]any{"skip": true, "confirm": true}, 200)
	if st = stateOf(t, h, newer); st.Allow != nil {
		t.Errorf("a server left out got the allowlist: %+v", st.Allow)
	}
	b.must("PUT", path, map[string]any{"confirm": true}, 200)

	// off
	b.must("PUT", "/api/allowlist", map[string]any{"on": false, "entries": []any{home}, "confirm": true}, 200)
	if st = stateOf(t, h, newer); st.Allow != nil {
		t.Errorf("the state while off: %+v", st.Allow)
	}

	// a trial that was not kept ends by itself
	b.must("PUT", "/api/allowlist", on, 200)
	l2, _ := h.p.loadAllowlist(t.Context())
	l2.Until = now() - 1
	if err := h.p.saveAllowlist(l2); err != nil {
		t.Fatal(err)
	}
	if st = stateOf(t, h, newer); st.Allow != nil {
		t.Errorf("a trial that ended still in the state: %+v", st.Allow)
	}
	h.p.allowlistJob(t.Context())
	if l3, _ := h.p.loadAllowlist(t.Context()); l3.On || l3.Until != 0 {
		t.Errorf("the job left an ended trial on: %+v", l3)
	}
}

// TestAllowlistKeepsYouIn: a shared list that leaves out the public address the supervisor is using is
// refused; a private one is not checked.
func TestAllowlistKeepsYouIn(t *testing.T) {
	h := newHarness(t)
	entries := []AllowEntry{{Name: "home", Addr: "198.51.100.0/24"}}
	for addr, ok := range map[string]bool{
		"198.51.100.20:5000": true,  // in the network
		"203.0.113.50:5000":  false, // left out
		"10.1.2.3:5000":      true,  // private: not checked
		"[2001:db8::1]:5000": false, // public IPv6, left out
	} {
		r := httptest.NewRequest("PUT", "/api/allowlist", nil)
		r.RemoteAddr = addr
		if err := h.p.keepsYouIn(r, entries); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

// TestAllowlistLimit: each server lets in at most the supervisor's limit - 5 by default, 5 to 30 -
// the shared list and its own entries together; a list, an entry or a lower limit that would give
// any server more is refused, and a server left out is not counted.
func TestAllowlistLimit(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	list := func(n int) []any {
		var out []any
		for i := 1; i <= n; i++ {
			out = append(out, map[string]any{"name": fmt.Sprintf("e%d", i), "addr": fmt.Sprintf("198.51.100.%d", i)})
		}
		return out
	}
	if l := b.must("GET", "/api/allowlist", nil, 200)["allowlist"].(map[string]any); id(l["max"]) != 5 {
		t.Fatalf("the default limit: %v", l["max"])
	}
	if m := b.must("PUT", "/api/allowlist", map[string]any{"entries": list(6), "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "limit is 5") {
		t.Errorf("six with the default limit: %v", m["error"])
	}
	for _, bad := range []int{4, 31, -1} {
		b.must("PUT", "/api/allowlist", map[string]any{"entries": list(1), "max": bad, "confirm": true}, 400)
	}
	b.must("PUT", "/api/allowlist", map[string]any{"entries": list(6), "max": 8, "confirm": true}, 200)
	if l := b.must("GET", "/api/allowlist", nil, 200)["allowlist"].(map[string]any); id(l["max"]) != 8 {
		t.Errorf("the limit kept: %v", l["max"])
	}
	// max 0 keeps the limit
	b.must("PUT", "/api/allowlist", map[string]any{"entries": list(6), "confirm": true}, 200)

	// the server's own: 2 fit with the 6 shared, 3 do not - unless it is left out
	path := fmt.Sprintf("/api/servers/%d/allowlist", sid)
	own := func(n int) []any {
		var out []any
		for i := 1; i <= n; i++ {
			out = append(out, map[string]any{"name": fmt.Sprintf("own%d", i), "addr": fmt.Sprintf("192.0.2.%d", i)})
		}
		return out
	}
	if m := b.must("PUT", path, map[string]any{"entries": own(3), "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "limit is 8") {
		t.Errorf("three of its own over the limit: %v", m["error"])
	}
	b.must("PUT", path, map[string]any{"entries": own(3), "skip": true, "confirm": true}, 200)
	b.must("PUT", path, map[string]any{"entries": own(2), "confirm": true}, 200)

	// lowering the limit, or growing the shared list, past what the server has is refused
	if m := b.must("PUT", "/api/allowlist", map[string]any{"entries": list(6), "max": 7, "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "Tokyo") {
		t.Errorf("a lower limit than Tokyo needs: %v", m["error"])
	}
	b.must("PUT", "/api/allowlist", map[string]any{"entries": list(7), "confirm": true}, 400)
	b.must("PUT", "/api/allowlist", map[string]any{"entries": list(6), "max": 30, "confirm": true}, 200)
	b.must("PUT", "/api/allowlist", map[string]any{"on": true, "entries": list(6), "confirm": true}, 200)
	if st := stateOf(t, h, sid); st.Allow == nil || len(st.Allow.Addrs) < 8 {
		t.Errorf("the state: %+v", st.Allow)
	}
}
