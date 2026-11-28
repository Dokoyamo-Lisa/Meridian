package panel

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

func allowEntries(prefix, net string, n int) []any {
	var out []any
	for i := 1; i <= n; i++ {
		out = append(out, map[string]any{"name": fmt.Sprintf("%s%d", prefix, i), "addr": fmt.Sprintf("%s.%d", net, i)})
	}
	return out
}

// TestAllowlist: the shared list is set from a signed-in browser only, with a confirmation; the
// allowlist is turned on server by server - browser only, never without an address - as a 10-minute
// trial that ends by itself unless kept; a server whose agent runs it gets the shared list, its own
// entries and ports and the panel's addresses in its state, the others nothing.
func TestAllowlist(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	newer := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	older := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.11"}, 201)["server"].(map[string]any)["id"])
	other := id(b.must("POST", "/api/servers", map[string]any{"name": "Seoul", "address": "203.0.113.12"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, newer, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	helloCaps(t, h, older, "203.0.113.11", proto.Caps{Systemd: true, Nftables: true})
	helloCaps(t, h, other, "203.0.113.12", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	full := b.must("POST", "/api/tokens", map[string]any{"name": "cron", "scope": "full"}, 201)["token"].(string)

	home := map[string]any{"name": "home", "addr": "198.51.100.7", "note": "my router", "pinned": true}
	shared := map[string]any{"entries": []any{home}, "confirm": true}

	// the shared list: browser only, confirmed, entries checked
	if code, _, _ := h.bearer(full).do("PUT", "/api/allowlist", shared); code != 403 {
		t.Errorf("an API token changed the shared list: %d", code)
	}
	if m := b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{home}}, 400); !strings.Contains(fmt.Sprint(m["error"]), "confirm") {
		t.Errorf("without a confirmation: %v", m["error"])
	}
	for _, bad := range []map[string]any{
		{"name": "Home Router", "addr": "198.51.100.7"},
		{"name": "x", "addr": "0.0.0.0/0"},
		{"name": "x", "addr": "10.0.0.0/4"},
		{"name": "x", "addr": "127.0.0.1"},
		{"name": "x", "addr": "not-an-ip"},
	} {
		b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{bad}, "confirm": true}, 400)
	}
	b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{home, home}, "confirm": true}, 400)
	l := b.must("PUT", "/api/allowlist", shared, 200)["allowlist"].(map[string]any)
	if e := l["entries"].([]any)[0].(map[string]any); e["pinned"] != true {
		t.Errorf("pinned lost: %v", e)
	}
	for _, sid := range []int64{newer, older, other} {
		if st := stateOf(t, h, sid); st.Allow != nil {
			t.Fatalf("a server that did not turn it on got the allowlist: %+v", st.Allow)
		}
	}

	// turned on for one server: browser only, confirmed, a trial
	path := fmt.Sprintf("/api/servers/%d/allowlist", newer)
	on := map[string]any{"on": true, "confirm": true}
	if code, _, _ := h.bearer(full).do("PUT", path, on); code != 403 {
		t.Errorf("an API token turned it on for a server: %d", code)
	}
	b.must("PUT", path, map[string]any{"on": true}, 400)
	sa := b.must("PUT", path, on, 200)["allowlist"].(map[string]any)
	if sa["on"] != true || id(sa["until"]) <= now() {
		t.Fatalf("turned on: %v", sa)
	}
	st := stateOf(t, h, newer)
	if st.Allow == nil || !slices.Contains(st.Allow.Addrs, "198.51.100.7") || st.Allow.Until == 0 {
		t.Fatalf("the state: %+v", st.Allow)
	}
	if st := stateOf(t, h, other); st.Allow != nil {
		t.Errorf("another server got it: %+v", st.Allow)
	}
	// an agent before 1.5.5: turned on, waiting, nothing in its state
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", older), on, 200)
	if st := stateOf(t, h, older); st.Allow != nil {
		t.Errorf("an agent before 1.5.5 got the allowlist: %+v", st.Allow)
	}
	v := b.must("GET", "/api/allowlist", nil, 200)
	if id(v["servers"]) != 1 || fmt.Sprint(v["waiting"]) != "[Osaka]" || len(v["list"].([]any)) != 3 {
		t.Errorf("the overview: %v", v)
	}

	// kept: no end any more
	if code, _, _ := h.bearer(full).do("POST", path+"/keep", map[string]any{"confirm": true}); code != 403 {
		t.Errorf("an API token kept the trial: %d", code)
	}
	b.must("POST", path+"/keep", map[string]any{"confirm": true}, 200)
	if st = stateOf(t, h, newer); st.Allow == nil || st.Allow.Until != 0 {
		t.Fatalf("kept: %+v", st.Allow)
	}

	// its own entries and ports
	own := map[string]any{"on": true, "entries": []any{map[string]any{"name": "office", "addr": "192.0.2.0/24"}}, "tcp": []any{8443, 8443}, "udp": []any{9000}, "confirm": true}
	b.must("PUT", path, map[string]any{"on": true, "tcp": []any{70000}, "confirm": true}, 400)
	b.must("PUT", path, own, 200)
	st = stateOf(t, h, newer)
	if !slices.Contains(st.Allow.Addrs, "192.0.2.0/24") || fmt.Sprint(st.Allow.TCP) != "[8443]" || fmt.Sprint(st.Allow.UDP) != "[9000]" || st.Allow.Until != 0 {
		t.Errorf("its own (still kept): %+v", st.Allow)
	}

	// off; on again without any address: refused
	b.must("PUT", path, map[string]any{"on": false, "confirm": true}, 200)
	if st = stateOf(t, h, newer); st.Allow != nil {
		t.Errorf("the state while off: %+v", st.Allow)
	}
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", older), map[string]any{"on": false, "confirm": true}, 200)
	b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{}, "confirm": true}, 200)
	if m := b.must("PUT", path, on, 400); !strings.Contains(fmt.Sprint(m["error"]), "at least one address") {
		t.Errorf("on without an address: %v", m["error"])
	}

	// a trial that was not kept ends by itself
	b.must("PUT", "/api/allowlist", shared, 200)
	b.must("PUT", path, on, 200)
	srv, _ := h.p.serverByID(t.Context(), newer)
	srv.Allowlist.Until = now() - 1
	raw, _ := json.Marshal(srv.Allowlist)
	if _, err := h.p.db.Exec1(`UPDATE servers SET allowlist = ? WHERE id = ?`, string(raw), newer); err != nil {
		t.Fatal(err)
	}
	if st = stateOf(t, h, newer); st.Allow != nil {
		t.Errorf("a trial that ended still in the state: %+v", st.Allow)
	}
	h.p.allowlistJob(t.Context())
	if srv, _ = h.p.serverByID(t.Context(), newer); srv.Allowlist.On || srv.Allowlist.Until != 0 {
		t.Errorf("the job left an ended trial on: %+v", srv.Allowlist)
	}
}

// TestAllowlistKeepsYouIn: a list that leaves out the public address the supervisor is using is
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
// the shared list and its own entries together; a list, an entry or a lower limit that would give a
// server that uses the allowlist more is refused, and one that does not is not counted.
func TestAllowlistLimit(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	if l := b.must("GET", "/api/allowlist", nil, 200)["allowlist"].(map[string]any); id(l["max"]) != 5 {
		t.Fatalf("the default limit: %v", l["max"])
	}
	if m := b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 6), "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "limit is 5") {
		t.Errorf("six with the default limit: %v", m["error"])
	}
	for _, bad := range []int{4, 31, -1} {
		b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 1), "max": bad, "confirm": true}, 400)
	}
	b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 6), "max": 8, "confirm": true}, 200)
	b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 6), "confirm": true}, 200) // max 0 keeps 8

	path := fmt.Sprintf("/api/servers/%d/allowlist", sid)
	if m := b.must("PUT", path, map[string]any{"on": true, "entries": allowEntries("own", "192.0.2", 3), "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "limit is 8") {
		t.Errorf("three of its own over the limit: %v", m["error"])
	}
	b.must("PUT", path, map[string]any{"on": false, "entries": allowEntries("own", "192.0.2", 3), "confirm": true}, 200) // off: not counted
	b.must("PUT", path, map[string]any{"on": true, "entries": allowEntries("own", "192.0.2", 2), "confirm": true}, 200)
	if m := b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 6), "max": 7, "confirm": true}, 400); !strings.Contains(fmt.Sprint(m["error"]), "Tokyo") {
		t.Errorf("a lower limit than Tokyo needs: %v", m["error"])
	}
	b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 7), "confirm": true}, 400)
	b.must("PUT", "/api/allowlist", map[string]any{"entries": allowEntries("e", "198.51.100", 6), "max": 30, "confirm": true}, 200)
	if st := stateOf(t, h, sid); st.Allow == nil || len(st.Allow.Addrs) < 8 {
		t.Errorf("the state: %+v", st.Allow)
	}
}

// TestAllowlistRegister: a token with full access registers addresses as po0's firewall does - an
// address already there is confirmed, a new one added, and a full list removes the entry confirmed
// longest ago that is not pinned; when all are pinned it refuses. A read-only token cannot.
func TestAllowlistRegister(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	full := h.bearer(b.must("POST", "/api/tokens", map[string]any{"name": "cron", "scope": "full"}, 201)["token"].(string))
	read := h.bearer(b.must("POST", "/api/tokens", map[string]any{"name": "ro", "scope": "read"}, 201)["token"].(string))

	// home is pinned; four registered addresses fill the default limit of 5
	b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{map[string]any{"name": "home", "addr": "198.51.100.1", "pinned": true}}, "confirm": true}, 200)
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", sid), map[string]any{"on": true, "confirm": true}, 200)
	reg := func(ip string) map[string]any {
		t.Helper()
		code, body, _ := full.do("POST", "/api/allowlist/entries", map[string]any{"ip": ip})
		if code != 200 {
			t.Fatalf("registering %s: %d %v", ip, code, body)
		}
		return body
	}
	if code, _, _ := read.do("POST", "/api/allowlist/entries", map[string]any{"ip": "203.0.113.50"}); code != 403 {
		t.Errorf("a read-only token registered an address: %d", code)
	}
	if code, _, _ := full.do("POST", "/api/allowlist/entries", map[string]any{"ip": "10.0.0.5"}); code != 400 {
		t.Errorf("a private address was taken: %d", code)
	}
	if code, _, _ := full.do("POST", "/api/allowlist/entries", map[string]any{}); code != 400 { // "auto": loopback here
		t.Errorf("a loopback caller's address was taken: %d", code)
	}
	for i := 1; i <= 4; i++ {
		if r := reg(fmt.Sprintf("203.0.113.%d", 50+i)); r["added"] != true || r["removed"] != "" {
			t.Fatalf("filling the list: %v", r)
		}
		h.p.allowMu.Lock() // each older than the next
		l, _ := h.p.loadAllowlist(t.Context())
		l.Entries[len(l.Entries)-1].Updated -= int64(10 - i)
		_ = h.p.saveAllowlist(l)
		h.p.allowMu.Unlock()
	}
	// the first one confirmed again becomes the newest; full, so the next new one removes .52 - not
	// home (pinned) or .51
	if r := reg("203.0.113.51"); r["added"] != false || r["changed"] != false {
		t.Errorf("confirming an address: %v", r)
	}
	r := reg("203.0.113.60")
	if r["added"] != true || !strings.Contains(fmt.Sprint(r["removed"]), "203.0.113.52") {
		t.Fatalf("a full list: %v", r)
	}
	st := stateOf(t, h, sid)
	for ip, want := range map[string]bool{"198.51.100.1": true, "203.0.113.51": true, "203.0.113.52": false, "203.0.113.60": true} {
		if slices.Contains(st.Allow.Addrs, ip) != want {
			t.Errorf("%s in the state: want %v: %v", ip, want, st.Allow.Addrs)
		}
	}
	l := b.must("GET", "/api/allowlist", nil, 200)["allowlist"].(map[string]any)
	if n := len(l["entries"].([]any)); n != 5 {
		t.Errorf("%d entries, want the limit of 5", n)
	}

	// a name moves its entry
	code, body, _ := full.do("PUT", "/api/allowlist/entries/home", map[string]any{"ip": "198.51.100.99"})
	if code != 200 || body["changed"] != true || body["added"] != false {
		t.Errorf("moving home: %d %v", code, body)
	}

	// all pinned: refused
	var pinned []any
	for i := 1; i <= 5; i++ {
		pinned = append(pinned, map[string]any{"name": fmt.Sprintf("p%d", i), "addr": fmt.Sprintf("198.51.100.%d", i), "pinned": true})
	}
	b.must("PUT", "/api/allowlist", map[string]any{"entries": pinned, "confirm": true}, 200)
	if code, _, _ := full.do("POST", "/api/allowlist/entries", map[string]any{"ip": "203.0.113.70"}); code != 409 {
		t.Errorf("a full list of pinned entries took a new one: %d", code)
	}

	// a server's own list
	b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{}, "confirm": true}, 200)
	if code, body, _ := full.do("POST", "/api/allowlist/entries", map[string]any{"ip": "203.0.113.80", "server_id": sid, "name": "laptop"}); code != 200 || body["name"] != "laptop" {
		t.Errorf("a server's own entry: %d %v", code, body)
	}
	srv, _ := h.p.serverByID(t.Context(), sid)
	if srv.Allowlist == nil || len(srv.Allowlist.Entries) != 1 || srv.Allowlist.Entries[0].Addr != "203.0.113.80" || !srv.Allowlist.On {
		t.Errorf("its own list: %+v", srv.Allowlist)
	}
}

// TestAllowlistPanelServer: on the server the panel runs on, the panel's ports stay open, so the
// agents and users keep reaching it.
func TestAllowlistPanelServer(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	b.must("PUT", "/api/allowlist", map[string]any{"entries": []any{map[string]any{"name": "home", "addr": "198.51.100.7"}}, "confirm": true}, 200)
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", sid), map[string]any{"on": true, "confirm": true}, 200)
	if st := stateOf(t, h, sid); st.Allow == nil || slices.Contains(st.Allow.TCP, 443) {
		t.Fatalf("not the panel's server: %+v", st.Allow)
	}
	old := localAddrs
	defer func() { localAddrs = old }()
	localAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("203.0.113.10")} }
	if st := stateOf(t, h, sid); st.Allow == nil || !slices.Contains(st.Allow.TCP, 443) || !slices.Contains(st.Allow.TCP, 80) {
		t.Errorf("the panel's own server keeps its ports closed: %+v", st.Allow)
	}
}

// TestAllowlistServerRoutes: a specific address on a specific server, by API token: added to that
// server's own list only, moved by name, and removed - except a pinned entry, which only a browser
// removes.
func TestAllowlistServerRoutes(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	tokyo := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	osaka := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.11"}, 201)["server"].(map[string]any)["id"])
	for _, sid := range []int64{tokyo, osaka} {
		helloCaps(t, h, sid, "203.0.113.1", proto.Caps{Systemd: true, Nftables: true, HostAllow: true})
	}
	full := h.bearer(b.must("POST", "/api/tokens", map[string]any{"name": "api", "scope": "full"}, 201)["token"].(string))
	path := fmt.Sprintf("/api/servers/%d/allowlist", tokyo)
	b.must("PUT", path, map[string]any{"on": true, "entries": []any{map[string]any{"name": "me", "addr": "198.51.100.1", "pinned": true}}, "confirm": true}, 200)
	b.must("PUT", fmt.Sprintf("/api/servers/%d/allowlist", osaka), map[string]any{"on": true, "entries": []any{map[string]any{"name": "me", "addr": "198.51.100.1"}}, "confirm": true}, 200)

	code, body, _ := full.do("POST", path+"/entries", map[string]any{"ip": "203.0.113.77", "name": "office"})
	if code != 200 || body["added"] != true {
		t.Fatalf("adding an address to Tokyo: %d %v", code, body)
	}
	if st := stateOf(t, h, tokyo); !slices.Contains(st.Allow.Addrs, "203.0.113.77") {
		t.Errorf("Tokyo: %+v", st.Allow)
	}
	if st := stateOf(t, h, osaka); slices.Contains(st.Allow.Addrs, "203.0.113.77") {
		t.Errorf("Osaka got Tokyo's address: %+v", st.Allow)
	}
	if code, body, _ := full.do("PUT", path+"/entries/office", map[string]any{"ip": "203.0.113.78"}); code != 200 || body["changed"] != true {
		t.Errorf("moving it: %d %v", code, body)
	}
	if code, _, _ := full.do("DELETE", path+"/entries/me", nil); code != 403 {
		t.Errorf("a token removed a pinned entry: %d", code)
	}
	if code, _, _ := full.do("DELETE", path+"/entries/office", nil); code != 200 {
		t.Errorf("removing it: %d", code)
	}
	if code, _, _ := full.do("DELETE", path+"/entries/office", nil); code != 404 {
		t.Errorf("removing it twice: %d", code)
	}
	if st := stateOf(t, h, tokyo); slices.Contains(st.Allow.Addrs, "203.0.113.78") || !slices.Contains(st.Allow.Addrs, "198.51.100.1") {
		t.Errorf("Tokyo after removing: %+v", st.Allow)
	}
	b.must("DELETE", path+"/entries/me", nil, 200) // a browser may
}
