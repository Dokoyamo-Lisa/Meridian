package agent

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"meridian/internal/proto"
)

// TestLiveSame: the slow parts go when they change, once the panel keeps them, and the panel puts
// back what was left out; a panel that started again, or had no copy, gets everything next time.
func TestLiveSame(t *testing.T) {
	var s sameState
	report := func(ports []int, token string) *proto.Live {
		rep := &proto.Report{Live: &proto.Live{Ports: ports, Taken: [][2]int{{80, 80}}}}
		now, full := s.leave(rep)
		s.delivered(proto.ReportAck{Same: token}, now, full)
		return rep.Live
	}
	if lv := report([]int{22}, "A"); len(lv.Same) != 0 {
		t.Fatalf("first report left out %v", lv.Same)
	}
	if lv := report([]int{22}, "A"); len(lv.Same) != 0 {
		t.Fatalf("the report after the panel answered first left out %v", lv.Same)
	}
	lv := report([]int{22}, "A")
	if lv.Ports != nil || lv.Taken != nil || len(lv.Same) != len(proto.LiveSlow) {
		t.Fatalf("unchanged parts sent: %+v", lv)
	}
	prev := &proto.Live{Ports: []int{22}, Taken: [][2]int{{80, 80}}}
	if !lv.KeepSame(prev) || len(lv.Ports) != 1 || len(lv.Taken) != 1 || lv.Same != nil {
		t.Fatalf("the panel did not put them back: %+v", lv)
	}
	lv = report([]int{22, 443}, "A")
	if len(lv.Ports) != 2 || lv.Taken != nil {
		t.Fatalf("a changed part: %+v", lv)
	}
	report([]int{22, 443}, "B") // the panel started again
	if lv := report([]int{22, 443}, "B"); len(lv.Same) != 0 {
		t.Fatalf("after a panel restart: left out %v", lv.Same)
	}
	report([]int{22, 443}, "B")
	report([]int{22, 443}, "") // the panel had no copy
	if lv := report([]int{22, 443}, "B"); len(lv.Same) != 0 {
		t.Fatalf("after a miss: left out %v", lv.Same)
	}
	if (&proto.Live{Same: []string{"ports"}}).KeepSame(nil) {
		t.Fatal("kept with no copy")
	}
}

// leanReport is a report with every part a lean panel may be spared.
func leanReport() *proto.Report {
	return &proto.Report{
		Applied: &proto.Applied{Rev: "r1", OK: true, At: 100},
		Live: &proto.Live{
			Sys: proto.Sys{CPU: 3}, Ports: []int{22, 443}, Taken: [][2]int{{80, 80}},
			Online:    []proto.OnlineUser{{Sub: 1, Node: 1, IPs: []proto.OnlineIP{{IP: "198.51.100.1", Since: 10, Last: 20}}}},
			Cores:     map[string]proto.CoreStatus{"xray": {Running: true, Version: "25.10.15", PID: 7, Since: 50}},
			Fwds:      []proto.FwdState{{ID: 3, Addrs: []string{"192.0.2.1"}}},
			Prepare:   &proto.Prepare{Started: 1, Finished: 2, Steps: []proto.PrepStep{{Key: "xray", Title: "Xray", State: proto.PrepDone}}},
			Guard:     &proto.GuardStatus{KeysOnly: "on", Banned: []proto.Ban{{IP: "192.0.2.9", Until: 999, Fails: 5}}},
			Setup:     &proto.SetupResult{Version: 2, Started: 1, Finished: 2, Output: "a long output"},
			Usage:     []proto.ProcUsage{{Name: "agent", CPU: 0.5, RSS: 20 << 20, Procs: 1}},
			Outbox:    &proto.OutboxStats{Writes: 4, Bytes: 4000},
			PanelPath: "direct", PanelConn: "websocket", RelayConns: 2,
			// user 1: 1000 B/s on two protocols, each a little under; user 2: on one
			Rates:     []proto.UserRate{{Sub: 1, Up: 10, Down: 1001}, {Sub: 2, Up: 5, Down: 50}},
			NodeRates: []proto.NodeRate{{Sub: 1, Node: 1, Up: 5, Down: 500}, {Sub: 1, Node: 2, Up: 5, Down: 500}, {Sub: 2, Node: 1, Up: 5, Down: 50}},
		},
	}
}

// TestLiveSameLean: a panel that answers Lean is spared the lean parts too, Applied when it did not
// change, the speeds it can add up itself and the connections it does not want; an older panel, and
// a panel that started again, get what they got before - and the panel puts the parts back as they were.
func TestLiveSameLean(t *testing.T) {
	var s sameState
	send := func(ack proto.ReportAck) *proto.Report {
		rep := leanReport()
		now, full := s.leave(rep)
		s.delivered(ack, now, full)
		return rep
	}
	old := proto.ReportAck{Same: "A"} // a 1.6.5 panel
	send(old)
	send(old)
	rep := send(old)
	if !slices.Equal(rep.Live.Same, proto.LiveSlow) || rep.Applied == nil || rep.Live.Cores == nil || len(rep.Live.Rates) != 2 {
		t.Fatalf("an older panel was spared more than LiveSlow: same %v applied %v rates %v", rep.Live.Same, rep.Applied, rep.Live.Rates)
	}
	if !s.flows() {
		t.Fatal("an older panel must get the connections")
	}

	lean := proto.ReportAck{Same: "A", Lean: proto.LeanReports}
	rep = send(lean) // the first answer that says Lean: everything still went
	if len(rep.Live.Same) != len(proto.LiveSlow) || rep.Applied == nil {
		t.Fatalf("lean parts left out before the panel said Lean: %v", rep.Live.Same)
	}
	if s.flows() {
		t.Fatal("connections wanted although the panel did not ask")
	}
	if rep = send(lean); !slices.Equal(rep.Live.SameParts(), proto.LiveSlow) || rep.Applied == nil || rep.Live.Cores == nil {
		t.Fatalf("lean parts left out before the panel had them: %v", rep.Live.Same)
	}
	rep = send(lean)
	if len(rep.Live.SameParts()) != len(proto.SlowParts()) || rep.Live.Same != nil || rep.Applied != nil || rep.Live.Cores != nil ||
		rep.Live.Setup != nil || rep.Live.PanelPath != "" || rep.Live.RelayConns != 0 {
		t.Fatalf("lean parts sent: same %v applied %v", rep.Live.Same, rep.Applied)
	}
	if len(rep.Live.Rates) != 1 || rep.Live.Rates[0].Sub != 1 {
		t.Fatalf("speeds the panel can add up were sent: %v", rep.Live.Rates)
	}
	// on the wire and back: the panel puts back what it had, and adds up the speeds as before
	b, _ := json.Marshal(rep.Live)
	var got proto.Live
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	whole := leanReport().Live
	if !got.KeepSame(whole) {
		t.Fatal("not kept")
	}
	got.Rates, whole.Rates = nil, nil
	whole.NodeRates = got.NodeRates
	if a, b := digestJSON(&got), digestJSON(whole); a != b {
		x, _ := json.Marshal(&got)
		y, _ := json.Marshal(whole)
		t.Fatalf("put back differently:\n%s\n%s", x, y)
	}
	speeds := proto.SumRates(rep.Live.Rates, rep.Live.NodeRates)
	if speeds[1] != [2]int64{10, 1001} || speeds[2] != [2]int64{5, 50} {
		t.Fatalf("speeds: %v", speeds)
	}
	if b, w := mustJSON(rep), mustJSON(leanReport()); len(b) > len(w)/2 {
		t.Errorf("a lean report of nothing new is %d bytes, a whole one %d: %s", len(b), len(w), b)
	}

	// a change goes, and Applied again when it changes
	rep = leanReport()
	rep.Live.Cores["xray"] = proto.CoreStatus{Running: false, Error: "exited"}
	rep.Applied.Rev = "r2"
	now, full := s.leave(rep)
	s.delivered(lean, now, full)
	if rep.Live.Cores == nil || rep.Applied == nil || slices.Contains(rep.Live.SameParts(), "cores") {
		t.Fatalf("a change was left out: %+v", rep)
	}

	// the panel asks for the connections
	s.delivered(proto.ReportAck{Same: "A", Lean: proto.LeanReports, NetFlows: true}, now, false)
	if !s.flows() {
		t.Fatal("connections not sent when asked for")
	}

	// the panel started again (or is an older one now): everything, once
	rep = send(proto.ReportAck{Same: "B", Lean: proto.LeanReports})
	if len(rep.Live.SameParts()) == 0 {
		t.Fatal("expected parts left out for the old run")
	}
	rep = send(proto.ReportAck{Same: "B", Lean: proto.LeanReports})
	if len(rep.Live.SameParts()) != 0 || rep.Applied == nil {
		t.Fatalf("after the panel started again: left out %v", rep.Live.SameParts())
	}
	// and whole every sameFullEvery anyway
	send(proto.ReportAck{Same: "B", Lean: proto.LeanReports})
	s.full = time.Now().Add(-sameFullEvery)
	if rep = send(proto.ReportAck{Same: "B", Lean: proto.LeanReports}); len(rep.Live.SameParts()) != 0 || rep.Applied == nil {
		t.Fatalf("not whole after %v: %v", sameFullEvery, rep.Live.SameParts())
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
