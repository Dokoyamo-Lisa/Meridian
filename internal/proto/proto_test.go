package proto

import (
	"encoding/json"
	"testing"
)

func TestEmailRoundTrip(t *testing.T) {
	sub, node, ok := ParseEmail(Email(12, 34))
	if !ok || sub != 12 || node != 34 {
		t.Fatalf("got %d %d %v", sub, node, ok)
	}
	for _, bad := range []string{"", "p5", "reserved", "s1", "s1.nx", "sx.n1", "s-1.n2"} {
		if _, _, ok := ParseEmail(bad); ok {
			t.Errorf("parsed %q", bad)
		}
	}
	if id, ok := ParseInboundTag(InboundTag(7)); !ok || id != 7 {
		t.Fatal("inbound tag")
	}
}

// TestSumRates: each user's speed is the same whether an agent sends Rates whole (older agents) or
// only where they differ from the sum of NodeRates (LeanRates) - and agents before NodeRates count.
func TestSumRates(t *testing.T) {
	rates := []UserRate{{Sub: 1, Up: 10, Down: 1001}, {Sub: 2, Up: 5, Down: 50}, {Sub: 3, Up: 1, Down: 1}}
	nodes := []NodeRate{{Sub: 1, Node: 1, Up: 5, Down: 500}, {Sub: 1, Node: 2, Up: 5, Down: 500}, {Sub: 2, Node: 1, Up: 5, Down: 50}}
	whole := SumRates(rates, nodes)
	lean := LeanRates(rates, nodes)
	if len(lean) != 2 || lean[0].Sub != 1 || lean[1].Sub != 3 {
		t.Fatalf("lean: %v", lean)
	}
	got := SumRates(lean, nodes)
	if len(got) != 3 || len(whole) != 3 {
		t.Fatalf("%v %v", got, whole)
	}
	for sub, v := range whole {
		if got[sub] != v || v != [2]int64{rates[sub-1].Up, rates[sub-1].Down} {
			t.Fatalf("user %d: %v, whole %v", sub, got[sub], v)
		}
	}
	if old := SumRates(rates, nil); len(old) != 3 || old[2] != [2]int64{5, 50} {
		t.Fatalf("an agent without NodeRates: %v", old)
	}
	if bad := SumRates([]UserRate{{Sub: 4, Up: -1}}, []NodeRate{{Sub: 5, Down: -3}}); len(bad) != 0 {
		t.Fatalf("negative speeds kept: %v", bad)
	}
}

// TestSameMask: every slow part goes out and comes back whether named (LiveSlow, older panels) or as
// bits (newer ones), and new parts only ever go at the end of SlowParts.
func TestSameMask(t *testing.T) {
	all := SlowParts()
	if len(all) > 64 || len(all) != len(LiveSlow)+len(LiveSlowLean) || all[len(LiveSlow)] != LiveSlowLean[0] {
		t.Fatalf("slow parts: %v", all)
	}
	full := func() *Live {
		return &Live{Ports: []int{22}, Certs: []CertState{{ID: 1}}, Taken: [][2]int{{80, 81}}, Shares: []ShareStatus{{Panel: "https://p"}},
			Inventory: &Inventory{At: 1}, Policy: &PolicyStatus{Rev: "x"}, Cores: map[string]CoreStatus{"xray": {Running: true}},
			Fwds: []FwdState{{ID: 2}}, Prepare: &Prepare{Started: 1}, Guard: &GuardStatus{Stopped: 1}, Setup: &SetupResult{Version: 1},
			Usage: []ProcUsage{{Name: "agent"}}, Outbox: &OutboxStats{Writes: 1}, PanelPath: "relay", RelayError: "e", RelayConns: 3,
			PanelConn: "http", ConnError: "c"}
	}
	enc := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	sent := full().LeaveSame(nil, enc, LiveSlow, LiveSlowLean)
	for _, pack := range []bool{false, true} {
		l := full()
		l.LeaveSame(sent, enc, LiveSlow, LiveSlowLean)
		if len(l.Same) != len(all) || enc(l) == enc(full()) {
			t.Fatalf("not left out: %v", l.Same)
		}
		if pack {
			l.PackSame()
			if l.Same != nil || l.SameMask != 1<<len(all)-1 {
				t.Fatalf("mask %b", l.SameMask)
			}
		}
		b, _ := json.Marshal(l)
		var got Live
		_ = json.Unmarshal(b, &got)
		if !got.KeepSame(full()) || enc(&got) != enc(full()) {
			t.Fatalf("put back (bits %v): %s", pack, enc(&got))
		}
	}
	if (&Live{SameMask: 1}).KeepSame(nil) {
		t.Fatal("kept with no copy")
	}
}
