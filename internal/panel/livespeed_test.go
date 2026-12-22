package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
	"meridian/internal/seal"
)

// TestLiveSpeedWatch: looking at the Monitor's live tab (live=1) or, as the supervisor, at the
// status page's dashboard asks the servers' agents for a report every second, for a while; a plain
// look, a visitor of a public status page, an older agent or a panel already that fast ask nothing.
//
// An agent with a channel for live speeds (1.7.5) keeps its reports as they are and is asked for that
// instead: twice a second for the Monitor, once a second for the dashboard.
func TestLiveSpeedWatch(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	newer := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.21"}, 201)["server"].(map[string]any)["id"])
	older := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.22"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, newer, "203.0.113.21", proto.Caps{Systemd: true, Rates: true, LiveSpeed: true})
	stream := id(b.must("POST", "/api/servers", map[string]any{"name": "Kyoto", "address": "203.0.113.23"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, stream, "203.0.113.23", proto.Caps{Systemd: true, Rates: true, LiveSpeed: true, LiveStream: true})
	helloCaps(t, h, older, "203.0.113.22", proto.Caps{Systemd: true, Rates: true})
	ask := func(sid int64, at time.Time) (int, int) {
		srv, err := h.p.serverByID(context.Background(), sid)
		if err != nil {
			t.Fatal(err)
		}
		return h.p.liveAck(srv, at)
	}
	pace := func(sid int64) int { live, _ := ask(sid, time.Now()); return live }
	channel := func() string { return fmt.Sprint(ask(stream, time.Now())) }

	if v := b.must("GET", "/api/live/speed", nil, 200); v["live_ms"] != nil || pace(newer) != 0 {
		t.Fatalf("a plain look made reports fast: %v", v)
	}
	if v := b.must("GET", "/api/live/speed?live=1", nil, 200); fmt.Sprint(v["live_ms"]) != "500" {
		t.Errorf("the live tab: %v", v)
	}
	if pace(newer) != 1000 || pace(older) != 0 {
		t.Errorf("paces: newer %d, older %d", pace(newer), pace(older))
	}
	if got := channel(); got != "0 500" {
		t.Errorf("the channel for the Monitor: %s", got)
	}
	if live, _ := ask(newer, time.Now().Add(liveWatchFor+time.Second)); live != 0 {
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
	if got := channel(); got != "0 1000" {
		t.Errorf("the channel for the dashboard: %s", got)
	}
	b.must("GET", "/api/live/speed?live=1", nil, 200)
	b.must("GET", "/api/status/live", nil, 200)
	if got := channel(); got != "0 500" { // both open: the faster one sets the pace
		t.Errorf("the channel for both: %s", got)
	}

	// reports already every second: nothing to ask
	set["report_interval"] = 1
	b.must("PUT", "/api/settings", set, 200)
	if v := b.must("GET", "/api/live/speed?live=1", nil, 200); fmt.Sprint(v["live_ms"]) != "500" || pace(newer) != 0 || channel() != "0 500" {
		t.Errorf("only the channel is faster: %v, pace %d", v, pace(newer))
	}
	set["report_interval"] = 0.5
	b.must("PUT", "/api/settings", set, 200)
	if v := b.must("GET", "/api/live/speed?live=1", nil, 200); v["live_ms"] != nil || pace(newer) != 0 || channel() != "0 0" {
		t.Errorf("already fast: %v, pace %d", v, pace(newer))
	}
}

// sendSealed sends one signed and sealed agent request and opens the answer.
func sendSealed(t *testing.T, h *harness, sid int64, path string, in, out any) int {
	t.Helper()
	srv, err := h.p.serverByID(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := seal.Derive(srv.Secret)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := json.Marshal(in)
	body := keys.Seal(path, plain)
	req, _ := http.NewRequest(http.MethodPost, h.srv.URL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", seal.ContentType)
	signed(req, sid, keys, body)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode
	}
	if b, err = keys.Open(seal.ReplyContext(path, req.Header.Get(seal.HeaderNonce)), b); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode
}

// TestSpeedChannel: what comes on the live speeds' own channel is what the Monitor shows, and it
// changes nothing else - no batch, no traffic, no sequence. Without a watcher the answer ends it; an
// unsigned message is refused.
func TestSpeedChannel(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Kyoto", "address": "203.0.113.23"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.23", proto.Caps{Systemd: true, Rates: true, LiveSpeed: true, LiveStream: true})
	b.must("POST", "/api/users", map[string]any{"name": "Dana"}, 201)
	var dana int64
	h.p.db.QueryRow(`SELECT id FROM subs WHERE name = 'Dana'`).Scan(&dana)
	h.p.live.put(sid, proto.Live{TS: now(), NodeRates: []proto.NodeRate{{Sub: dana, Node: 7, Up: 1, Down: 2}}})

	msg := proto.SpeedNow{NodeRates: []proto.NodeRate{{Sub: dana, Node: 7, Up: 3_000, Down: 900_000}}, RX: 10, TX: 20}
	var ack proto.SpeedAck
	if code := sendSealed(t, h, sid, proto.SpeedPath, msg, &ack); code != 200 || ack.MS != 0 {
		t.Fatalf("nobody watches: %d, %+v", code, ack)
	}
	v := b.must("GET", "/api/live/speed?live=1", nil, 200)
	if u := v["users"].([]any); len(u) != 1 || id(u[0].(map[string]any)["down"]) != 900_000 {
		t.Fatalf("the Monitor shows %v", v["users"])
	}
	if sendSealed(t, h, sid, proto.SpeedPath, msg, &ack); ack.MS != streamMS {
		t.Errorf("someone watches: %+v", ack)
	}
	srv, _ := h.p.serverByID(context.Background(), sid)
	var rows int
	h.p.db.QueryRow(`SELECT COUNT(*) FROM traffic_hourly`).Scan(&rows)
	if srv.LastSeq != 0 || rows != 0 {
		t.Errorf("the channel was counted: sequence %d, %d traffic rows", srv.LastSeq, rows)
	}
	if ls := h.p.live.get(sid); len(ls.Rates) == 0 || ls.Rates[len(ls.Rates)-1].TX != 20 {
		t.Errorf("throughput points: %+v", ls.Rates)
	}
	resp, err := http.Post(h.srv.URL+proto.SpeedPath, "application/json", strings.NewReader(`{"rx":1}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("an unsigned message: %d", resp.StatusCode)
	}
}

// TestLiveCost says what one message costs the panel, both ways, and what a look at the Monitor does.
// Off unless MERIDIAN_LIVE_COST=1.
func TestLiveCost(t *testing.T) {
	if os.Getenv("MERIDIAN_LIVE_COST") != "1" {
		t.Skip("MERIDIAN_LIVE_COST=1 runs it")
	}
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Kyoto", "address": "203.0.113.23"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.23", proto.Caps{Systemd: true, Rates: true, LiveSpeed: true, LiveStream: true})
	for i := range 500 {
		h.p.db.Exec1(`INSERT INTO subs (account_id, name, note, token, uuid, secret, scope, created_at, updated_at, cycle_start)
			VALUES (1, ?, '', ?, ?, ?, '{"all":true}', ?, ?, ?)`, fmt.Sprintf("u%d", i), fmt.Sprintf("tok%d", i), fmt.Sprintf("uuid%d", i), "s", now(), now(), now())
	}
	live := proto.Live{TS: now(), Cores: map[string]proto.CoreStatus{"xray": {Running: true, Version: "26.10.31"}}}
	var msg proto.SpeedNow
	for u := range int64(50) {
		ip := fmt.Sprintf("198.51.100.%d", u+1)
		live.Online = append(live.Online, proto.OnlineUser{Sub: u + 1, Node: 1, IPs: []proto.OnlineIP{{IP: ip, Since: now(), Last: now()}}})
		msg.NodeRates = append(msg.NodeRates, proto.NodeRate{Sub: u + 1, Node: 1, Up: 1000 * u, Down: 90_000 * u})
		msg.IPRates = append(msg.IPRates, proto.IPRate{IP: ip, Up: 1000 * u, Down: 90_000 * u})
	}
	live.NodeRates, live.IPRates = msg.NodeRates, msg.IPRates
	shared, checks := sharedMax, limitCoalesce
	t.Cleanup(func() { sharedMax, limitCoalesce = shared, checks })
	perfOn()
	each := func(what string, fn func()) {
		const n = 400
		fn()
		c := cpuNow()
		for range n {
			fn()
		}
		t.Logf("%-28s %6.2f ms of processor time each", what, float64((cpuNow()-c).Microseconds())/1000/n)
	}
	var ack proto.ReportAck
	var sack proto.SpeedAck
	each("a whole report", func() { sendSealed(t, h, sid, "/agent/v1/report", proto.Report{Instance: "i", Live: &live}, &ack) })
	each("the speeds alone", func() { sendSealed(t, h, sid, proto.SpeedPath, msg, &sack) })
	n := 0
	each("a look at the Monitor", func() { n++; b.must("GET", fmt.Sprintf("/api/live/speed?live=1&n=%d", n), nil, 200) })
}
