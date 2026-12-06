package panel

import (
	"encoding/json"
	"strings"
	"testing"
)

// The servers list's light view: what the list draws, and nothing it does not (settings, keys, code).
func TestServerBriefs(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.4", "protocols": []string{"vless", "shadowsocks"}}, 201)
	b.must("PATCH", "/api/servers/1", map[string]any{"xray_code": `{"dns": {"servers": ["1.1.1.1"]}}`}, 200)

	code, _, raw := b.do("GET", "/api/servers?view=brief", nil)
	if code != 200 {
		t.Fatalf("brief: %d %s", code, raw)
	}
	var list []serverBrief
	if err := json.Unmarshal(raw, &list); err != nil || len(list) != 1 {
		t.Fatalf("brief: %v %s", err, raw)
	}
	s := list[0]
	if s.Name != "Tokyo" || s.Status != "pending" || len(s.Nodes) != 2 || s.Nodes[0].Label == "" || s.Nodes[0].Port == 0 {
		t.Fatalf("brief row: %+v", s)
	}
	for _, leak := range []string{"settings", "xray_code", "setup_script", "\"apps\"", "1.1.1.1", "private"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("brief carries %s: %s", leak, raw)
		}
	}
	// the full view is unchanged and still the default
	_, _, full := b.do("GET", "/api/servers", nil)
	if !strings.Contains(string(full), "\"apps\"") || len(full) <= len(raw) {
		t.Fatalf("full view: %d bytes vs brief %d", len(full), len(raw))
	}
	// a user session never reaches it
	if code, _, _ := h.browser().do("GET", "/api/servers?view=brief", nil); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}
