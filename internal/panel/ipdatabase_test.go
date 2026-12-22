package panel

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestIPDatabase: the IP2Location token is saved from the browser, never shown again, kept over a
// restart, and removed on request; anything else is refused.
func TestIPDatabase(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	const path = "/api/settings/ip-database"
	if v := b.must("GET", path, nil, 200); v["token_set"] != false || v["source"] != "dbip" {
		t.Fatalf("at first: %v", v)
	}
	b.must("PUT", path, map[string]any{"token": "short"}, 400)
	b.must("PUT", path, map[string]any{}, 400)
	token := strings.Repeat("Ab1", 20)
	v := b.must("PUT", path, map[string]any{"token": token}, 200)
	if v["token_set"] != true || v["source"] != "dbip" { // DB-IP until it is downloaded
		t.Fatalf("saved: %v", v)
	}
	for _, p := range []string{path, "/api/settings", "/api/events", "/api/audit/changes"} {
		_, got, _ := b.do("GET", p, nil)
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), token) {
			t.Errorf("%s shows the token", p)
		}
	}
	b.must("PUT", path, map[string]any{"city_code": "../x"}, 400)
	if v := b.must("PUT", path, map[string]any{"city_code": "db11litemmdbipv6"}, 200); v["city_code"] != "DB11LITEMMDBIPV6" || v["asn_code"] != "DBASNLITEMMDB" || v["token_set"] != true {
		t.Errorf("codes: %v", v)
	}
	if h.p.savedIPSetup().Token != token {
		t.Error("not kept")
	}
	if v := b.must("PUT", path, map[string]any{"token": ""}, 200); v["token_set"] != false || h.p.savedIPSetup().Token != "" {
		t.Errorf("removed: %v", v)
	}
}
