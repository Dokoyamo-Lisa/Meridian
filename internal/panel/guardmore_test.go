package panel

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestWatchesAndParts: what a server's health check tells of is chosen per server and for new ones, in a
// browser, and travels to an agent that can; so do the parts of the security mode agents learned later.
func TestWatchesAndParts(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	add := func(name, ip string) int64 {
		return id(b.must("POST", "/api/servers", map[string]any{"name": name, "address": ip}, 201)["server"].(map[string]any)["id"])
	}
	sid := add("Tokyo", "203.0.113.10")
	path := fmt.Sprintf("/api/servers/%d/guard", sid)
	caps := proto.Caps{Systemd: true, Nftables: true, Protect: true, Guard: true}
	helloCaps(t, h, sid, "203.0.113.10", caps)
	b.must("PUT", path, map[string]any{"confirm": true}, 200)
	for _, body := range []map[string]any{{"harden": true}, {"updates": true}, {"watch_off": []string{"load"}}} {
		body["confirm"] = true
		if m := b.must("PUT", path, body, 400); !strings.Contains(fmt.Sprint(m["error"]), "1.7.5") {
			t.Errorf("%v on an older agent: %v", body, m["error"])
		}
	}
	caps.GuardMore = true
	helloCaps(t, h, sid, "203.0.113.10", caps)
	if st := stateOf(t, h, sid); st.Guard != nil || st.WatchOff != nil {
		t.Errorf("nothing chosen: %+v %v", st.Guard, st.WatchOff)
	}
	b.must("PUT", path, map[string]any{"watch_off": []string{"everything"}, "confirm": true}, 400)
	v := b.must("PUT", path, map[string]any{"harden": true, "watch_off": []string{"load", "ssh_logins", "load"}, "confirm": true}, 200)
	if fmt.Sprint(v["watch_off"]) != "[ssh_logins load]" {
		t.Errorf("the answer: %v", v)
	}
	st := stateOf(t, h, sid)
	if st.Guard == nil || !st.Guard.Harden || st.Guard.Updates || st.Guard.SSHBan || !slices.Equal(st.WatchOff, []string{"ssh_logins", "load"}) {
		t.Errorf("the state: %+v %v", st.Guard, st.WatchOff)
	}
	b.must("PUT", path, map[string]any{"confirm": true}, 200) // the security mode off, the watches as they are
	if st = stateOf(t, h, sid); st.Guard != nil || len(st.WatchOff) != 2 {
		t.Errorf("off: %+v %v", st.Guard, st.WatchOff)
	}

	const def = "/api/security/new-servers"
	b.must("PUT", def, map[string]any{"ssh_ban": true, "watch_off": []string{"traffic"}, "confirm": true}, 200)
	b.must("PUT", def, map[string]any{"updates": true, "confirm": true}, 200)
	osaka := add("Osaka", "203.0.113.11")
	if s, _ := h.p.serverByID(context.Background(), osaka); s.Guard == nil || s.Guard.SSHBan || !s.Guard.Updates || !slices.Equal(s.WatchOff, []string{"traffic"}) {
		t.Errorf("a new server: %+v %v", s.Guard, s.WatchOff)
	}
}

// TestExpectedStops: a miner marked expected travels to the agent only while stopping miners is on - and
// nothing else that is found is ever in that list: no other program is stopped by itself.
func TestExpectedStops(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, Protect: true, Guard: true, GuardMore: true})
	srv, _ := h.p.serverByID(context.Background(), sid)
	h.p.ingestHealth(context.Background(), srv, &proto.Health{ID: "a", BaselineAt: now() - 600, ScannedAt: now(), Findings: []proto.Finding{
		{Seq: 1, At: now(), Key: "shell:bash:8.8.4.4", Kind: proto.FindProcess, Severity: proto.SevCritical, Title: "A shell"},
		{Seq: 2, At: now(), Key: "miner:xmrig", Kind: proto.FindMiner, Severity: proto.SevCritical, Title: "A miner"},
		{Seq: 3, At: now(), Key: "logs:/var/log/wtmp", Kind: proto.FindLogs, Severity: proto.SevHigh, Title: "A log"},
		{Seq: 4, At: now(), Key: "disk:/", Kind: proto.FindDisk, Severity: proto.SevWarning, Title: "A disk"}}})
	watch := map[string]bool{}
	list, err := h.p.risks(context.Background(), riskFilter{server: sid, limit: 100})
	if err != nil || len(list) != 4 {
		t.Fatalf("risks: %v %v", list, err)
	}
	for _, v := range list {
		watch[v.Watch] = true
		if v.Severity == proto.SevCritical {
			b.must("POST", fmt.Sprintf("/api/risks/%d/decide", v.ID), map[string]any{"decision": "expected"}, 200)
		}
	}
	for _, w := range []string{"shells", "miners", "logs", "disk"} {
		if !watch[w] {
			t.Errorf("no risk says it is of %s: %v", w, watch)
		}
	}
	path := fmt.Sprintf("/api/servers/%d/guard", sid)
	for _, c := range []struct {
		body map[string]any
		want string
	}{{map[string]any{"stop_miners": true}, "[miner:xmrig]"}, {map[string]any{"harden": true}, "[]"}} {
		c.body["confirm"] = true
		b.must("PUT", path, c.body, 200)
		if g := stateOf(t, h, sid).Guard; g == nil || fmt.Sprint(g.Expected) != c.want {
			t.Errorf("%v: %+v, want %s", c.body, g, c.want)
		}
	}
}

// TestSilentHealthCheck: a server that is online but whose scans stopped coming is told of once, and is
// fine again as soon as one comes.
func TestSilentHealthCheck(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Protect: true})
	ctx := context.Background()
	told := func() (n int) {
		_ = h.p.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'risk_silent'`).Scan(&n)
		return n
	}
	scan := func() {
		srv, _ := h.p.serverByID(ctx, sid)
		h.p.ingestHealth(ctx, srv, &proto.Health{ID: "a", BaselineAt: now() - 600, ScannedAt: now()})
	}
	scan()
	h.p.startedAt = now() - 3*silentAfter
	if _, err := h.p.db.Exec1(`UPDATE servers SET online = 1, status_changed_at = ? WHERE id = ?`, now()-2*silentAfter, sid); err != nil {
		t.Fatal(err)
	}
	h.p.staleScans(ctx)
	if told() != 0 {
		t.Error("told while its scans come")
	}
	h.p.scans.Store(sid, now()-silentAfter-60)
	h.p.staleScans(ctx)
	h.p.staleScans(ctx)
	srv, _ := h.p.serverByID(ctx, sid)
	var kinds []string
	for _, a := range h.p.alerts(ctx, srv.AccountID, []*Server{srv}, nil, nil) {
		kinds = append(kinds, a.Kind)
	}
	if told() != 1 || !slices.Contains(kinds, "health_silent") {
		t.Errorf("told %d times, alerts %v", told(), kinds)
	}
	scan()
	h.p.staleScans(ctx)
	h.p.scans.Store(sid, now()-silentAfter-60)
	h.p.staleScans(ctx)
	if told() != 2 {
		t.Errorf("silent again: told %d times", told())
	}
}
