package panel

import (
	"fmt"
	"testing"
	"time"

	"meridian/internal/proto"
)

// TestLiveSpeedWatch: looking at the Monitor's live tab (live=1) or, as the supervisor, at the
// status page's dashboard asks the servers' agents for a report every second, for a while; a plain
// look, a visitor of a public status page, an older agent or a panel already that fast ask nothing.
func TestLiveSpeedWatch(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	newer := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.21"}, 201)["server"].(map[string]any)["id"])
	older := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.22"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, newer, "203.0.113.21", proto.Caps{Systemd: true, Rates: true, LiveSpeed: true})
	helloCaps(t, h, older, "203.0.113.22", proto.Caps{Systemd: true, Rates: true})
	pace := func(sid int64) int { return h.p.liveAck(sid, time.Now()) }

	if v := b.must("GET", "/api/live/speed", nil, 200); v["live_ms"] != nil || pace(newer) != 0 {
		t.Fatalf("a plain look made reports fast: %v", v)
	}
	if v := b.must("GET", "/api/live/speed?live=1", nil, 200); fmt.Sprint(v["live_ms"]) != "1000" {
		t.Errorf("the live tab: %v", v)
	}
	if pace(newer) != 1000 || pace(older) != 0 {
		t.Errorf("paces: newer %d, older %d", pace(newer), pace(older))
	}
	if h.p.liveAck(newer, time.Now().Add(liveWatchFor+time.Second)) != 0 {
		t.Error("still fast after the page closed")
	}

	// a visitor of a public status page changes nothing; the supervisor's dashboard does
	h.p.mon = newMonStore()
	set := b.must("GET", "/api/settings", nil, 200)
	set["status_public"] = true
	set["status_page"] = "page"
	b.must("PUT", "/api/settings", set, 200)
	anon := h.browser()
	if code, v, _ := anon.do("GET", "/api/status/live", nil); code != 200 || v["live_ms"] != nil || pace(newer) != 0 {
		t.Errorf("a visitor: %d %v, pace %d", code, v, pace(newer))
	}
	if v := b.must("GET", "/api/status/live", nil, 200); fmt.Sprint(v["live_ms"]) != "1000" || pace(newer) != 1000 {
		t.Errorf("the supervisor's dashboard: %v, pace %d", v, pace(newer))
	}

	// reports already every second: nothing to ask
	set["report_interval"] = 1
	b.must("PUT", "/api/settings", set, 200)
	if v := b.must("GET", "/api/live/speed?live=1", nil, 200); v["live_ms"] != nil || pace(newer) != 0 {
		t.Errorf("already fast: %v, pace %d", v, pace(newer))
	}
}
