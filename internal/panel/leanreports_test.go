package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
)

// wholeLive is a live report with every part, as agents before 1.6.6 send it.
func wholeLive(dana, eli int64) *proto.Live {
	return &proto.Live{
		Sys:    proto.Sys{CPU: 12, MemTotal: 1 << 30, MemUsed: 1 << 29, Uptime: 3600},
		Online: []proto.OnlineUser{{Sub: dana, Node: 1, IPs: []proto.OnlineIP{{IP: "198.51.100.7", Since: now() - 60, Last: now()}}}},
		Ports:  []int{22, 443}, Taken: [][2]int{{8000, 8010}},
		Cores:     map[string]proto.CoreStatus{"xray": {Running: true, Version: "25.10.15", PID: 7, Since: now() - 600}},
		Prepare:   &proto.Prepare{Started: 1, Finished: 2, Steps: []proto.PrepStep{{Key: "xray", Title: "Xray 25.10.15", State: proto.PrepDone}}},
		Guard:     &proto.GuardStatus{KeysOnly: "on", Banned: []proto.Ban{{IP: "192.0.2.9", Until: now() + 600, Fails: 5}}},
		Setup:     &proto.SetupResult{Version: 1, Started: 1, Finished: 2, Output: "done"},
		Usage:     []proto.ProcUsage{{Name: "agent", CPU: 0.4, RSS: 30 << 20, Procs: 1}},
		Outbox:    &proto.OutboxStats{Writes: 9, Bytes: 9000},
		PanelPath: "direct", PanelConn: "websocket",
		// Dana: a little over 1000 B/s down on two protocols - the sum truncates; Eli: on one
		Rates:     []proto.UserRate{{Sub: dana, Up: 20, Down: 1001}, {Sub: eli, Up: 5, Down: 70}},
		NodeRates: []proto.NodeRate{{Sub: dana, Node: 1, Up: 10, Down: 500}, {Sub: dana, Node: 2, Up: 10, Down: 500}, {Sub: eli, Node: 1, Up: 5, Down: 70}},
		IPRates:   []proto.IPRate{{IP: "198.51.100.7", Up: 20, Down: 1001}},
	}
}

// TestLeanReports: a panel takes reports from agents of every age - whole (before 1.6.5), with the
// slow parts named in Same (1.6.5) and lean (1.6.6: more parts as bits in SameMask, Applied only when
// it changed, speeds the panel adds up itself) - and shows the same server and the same speeds
// from each. A lean report the panel has no copy for (it started again) is answered so that the
// next one is whole.
func TestLeanReports(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := newServer(t, b, "Tokyo")
	var subs []int64
	for _, name := range []string{"Dana", "Eli"} {
		b.must("POST", "/api/users", map[string]any{"name": name}, 201)
		var id int64
		h.p.db.QueryRow(`SELECT id FROM subs WHERE name = ?`, name).Scan(&id)
		subs = append(subs, id)
	}
	dana, eli := subs[0], subs[1]
	ctx := context.Background()
	ingest := func(rep *proto.Report) {
		t.Helper()
		srv, err := h.p.serverByID(ctx, sid)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.p.ingest(ctx, srv, rep); err != nil {
			t.Fatal(err)
		}
	}
	rev := stateOf(t, h, sid).Rev
	ingest(&proto.Report{Instance: "i", Hello: &proto.Hello{Version: proto.Version, AgentVersion: Version, IPv4: "203.0.113.50",
		Caps: proto.Caps{Nftables: true, Rates: true, Prepare: true, Guard: true, Setup: true}},
		Live: wholeLive(dana, eli), Applied: &proto.Applied{Rev: rev, OK: true, At: now()}})

	view := func() string {
		v := serverJSON(b, sid)
		var keep []string
		for _, k := range []string{"cores", "ports", "taken", "prepare", "guard_now", "setup_now", "usage", "outbox", "panel_path",
			"panel_conn", "applied_rev", "online_subs", "online_ips"} {
			x, _ := json.Marshal(v[k])
			keep = append(keep, k+"="+string(x))
		}
		return strings.Join(keep, " ")
	}
	speeds := func() string {
		v := b.must("GET", "/api/live/speed", nil, 200)
		var out []string
		for _, u := range v["users"].([]any) {
			m := u.(map[string]any)
			out = append(out, fmt.Sprintf("%s %v/%v", m["user"], m["up"], m["down"]))
		}
		return fmt.Sprint(out, v["up"], v["down"])
	}
	wantView, wantSpeeds := view(), speeds()
	if !strings.Contains(wantView, `"25.10.15"`) || !strings.Contains(wantView, `applied_rev="`+rev+`"`) || !strings.Contains(wantView, `"done"`) {
		t.Fatalf("the whole report: %s", wantView)
	}
	if wantSpeeds != "[Dana 20/1001 Eli 5/70] 25 1071" {
		t.Fatalf("speeds from a whole report: %s", wantSpeeds)
	}

	// 1.6.5: the slow parts by name
	lv := wholeLive(dana, eli)
	lv.Ports, lv.Taken, lv.Same = nil, nil, []string{"ports", "taken", "certs", "shares", "inventory", "policy"}
	ingest(&proto.Report{Instance: "i", Live: lv, Applied: &proto.Applied{Rev: rev, OK: true, At: now()}})
	if got := view(); got != wantView {
		t.Fatalf("a 1.6.5 report:\n%s\nwant\n%s", got, wantView)
	}

	// 1.6.6, lean: everything slow as bits, no Applied, Rates only where the sum is not the speed
	lean := wholeLive(dana, eli)
	lean.LeaveSame(lean.LeaveSame(nil, digest, proto.LiveSlow, proto.LiveSlowLean), digest, proto.LiveSlow, proto.LiveSlowLean)
	lean.PackSame()
	lean.Rates = proto.LeanRates(lean.Rates, lean.NodeRates)
	if lean.Cores != nil || lean.Setup != nil || lean.PanelPath != "" || len(lean.Rates) != 1 || lean.SameMask == 0 {
		t.Fatalf("not a lean report: %+v", lean)
	}
	ingest(&proto.Report{Instance: "i", Live: lean})
	if got, s := view(), speeds(); got != wantView || s != wantSpeeds {
		t.Fatalf("a lean report:\n%s %s\nwant\n%s %s", got, s, wantView, wantSpeeds)
	}
	if tok := h.p.sameToken(sid); tok == "" {
		t.Fatal("the panel had a copy, yet asks for everything")
	}

	// the panel started again: no copy - nothing shown wrong for long, and the answer asks for all
	h.p.live.drop(sid)
	lean = wholeLive(dana, eli)
	lean.Cores, lean.SameMask = nil, 1<<6 // cores
	ingest(&proto.Report{Instance: "i", Live: lean})
	if tok := h.p.sameToken(sid); tok != "" {
		t.Fatalf("a report with parts the panel has no copy of: answered %q", tok)
	}
	ingest(&proto.Report{Instance: "i", Live: wholeLive(dana, eli)})
	if got := view(); got != wantView {
		t.Fatalf("whole again:\n%s\nwant\n%s", got, wantView)
	}
}

func digest(v any) string { b, _ := json.Marshal(v); return string(b) }

// TestReportAnswer: the answer to a report says what the panel takes (Lean), no longer carries the
// panel's clock, and asks for the network monitor's connections only while someone looks at them,
// or an alert rule does.
func TestReportAnswer(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := newServer(t, b, "Tokyo")
	srv, _ := h.p.serverByID(context.Background(), sid)
	a, _, err := openAgentWS(t, h, sid, srv.Secret, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.conn.Close()
	sent := map[uint32]proto.WSRequest{}
	report := func(seq int64) (proto.ReportAck, string) {
		t.Helper()
		rep, _ := json.Marshal(proto.Report{Instance: "ack-test", Batch: &proto.Batch{Seq: seq, From: now(), To: now()},
			Live: &proto.Live{Net: &proto.NetLive{On: true}}})
		r := a.send("POST", "/agent/v1/report", rep, nil)
		sent[r.ID] = r
		ans, plain := a.answer(sent)
		var ack proto.ReportAck
		if ans.Status != 200 || json.Unmarshal(plain, &ack) != nil {
			t.Fatalf("report: %d %s", ans.Status, plain)
		}
		return ack, string(plain)
	}
	ack, raw := report(1)
	if ack.Ack != 1 || ack.Lean != proto.LeanReports || ack.Same == "" || ack.NetFlows || strings.Contains(raw, "server_time") {
		t.Fatalf("answer: %s", raw)
	}
	// someone opens the network monitor
	b.must("GET", fmt.Sprintf("/api/net/overview?server=%d", sid), nil, 200)
	if ack, raw = report(2); !ack.NetFlows {
		t.Fatalf("connections not asked for while watched: %s", raw)
	}
	h.p.mon.watch([]int64{sid}, time.Now().Add(-netWatchFor)) // and left it a while ago
	if ack, raw = report(3); ack.NetFlows {
		t.Fatalf("connections asked for after the view closed: %s", raw)
	}
	b.must("GET", "/api/net/flows", nil, 200) // all servers' connections
	if ack, _ = report(4); !ack.NetFlows {
		t.Fatal("connections not asked for while the list of all is open")
	}
	h.p.mon.watch([]int64{sid}, time.Now().Add(-netWatchFor))
	// an alert rule that looks at connections wants them with every report; one that does not, not
	b.must("POST", "/api/net/rules", map[string]any{"name": "Busy", "kind": "rate", "threshold": 1_000_000, "dir": "in", "seconds": 5}, 201)
	report(5)
	if ack, _ = report(6); ack.NetFlows {
		t.Fatal("connections asked for by a rule on traffic")
	}
	rule := b.must("POST", "/api/net/rules", map[string]any{"name": "Odd port", "kind": "suspicious"}, 201)
	report(7)
	if ack, _ = report(8); !ack.NetFlows {
		t.Fatal("connections not asked for with a rule that looks at them")
	}
	b.must("DELETE", fmt.Sprintf("/api/net/rules/%d", id(rule["id"])), nil, 200)
	report(9)
	if ack, _ = report(10); ack.NetFlows {
		t.Fatal("connections still asked for after the rule went")
	}
}

// TestNetLiveWithoutFlows: a report without connections keeps what the view had, the seconds go on,
// and the connections' speeds drop to nothing (they carried nothing the panel knows of).
func TestNetLiveWithoutFlows(t *testing.T) {
	m := newMonStore()
	ms := time.Now().UnixMilli()
	t0 := time.Now().Add(-10 * time.Second)
	m.put(1, &proto.NetLive{On: true, Series: []proto.NetPoint{{T: t0.Unix(), NetCounts: proto.NetCounts{BI: 10}}},
		Flows: []proto.NetFlow{{P: "tcp", L: "203.0.113.5:443", R: "198.51.100.7:5000", NetCounts: proto.NetCounts{BI: 500}, First: ms, Last: ms, Name: "a.example"}}}, t0)
	m.put(1, &proto.NetLive{On: true, Series: []proto.NetPoint{{T: t0.Unix() + 5, NetCounts: proto.NetCounts{BI: 20}}}}, t0.Add(5*time.Second))
	_, _, series, flows := m.snapshot([]int64{1})
	if len(series) != 2 || len(flows[1]) != 1 || flows[1][0].Name != "a.example" || flows[1][0].rateIn != 0 {
		t.Fatalf("series %v flows %+v", series, flows[1])
	}
}
