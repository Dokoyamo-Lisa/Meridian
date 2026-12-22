package agent

import (
	"testing"
	"time"

	"meridian/internal/proto"
)

// The meter reads counters that only grow and says speeds; one that starts over is not a burst.
func TestSpeedMeter(t *testing.T) {
	var m speedMeter
	t0 := time.Unix(1_800_000_000, 0)
	on := []proto.OnlineUser{{Sub: 7, Node: 1, IPs: []proto.OnlineIP{{IP: "198.51.100.7"}}}}
	k := [2]int64{7, 1}
	step := func(i int, down int64) *proto.SpeedNow {
		return m.add(t0.Add(time.Duration(i)*500*time.Millisecond), map[[2]int64][2]int64{k: {0, down}},
			map[string][2]int64{"198.51.100.7": {0, down}, "203.0.113.9": {0, down}}, on)
	}
	if step(0, 5_000_000_000) != nil {
		t.Fatal("a first reading says a speed")
	}
	var now *proto.SpeedNow
	for i := 1; i <= 12; i++ {
		now = step(i, 5_000_000_000+int64(i)*500_000)
	}
	if len(now.NodeRates) != 1 || now.NodeRates[0].Down != 1_000_000 {
		t.Fatalf("speed: %+v, want 1,000,000 B/s", now.NodeRates)
	}
	if len(now.IPRates) != 1 || now.IPRates[0].Down != 1_000_000 {
		t.Fatalf("addresses: %+v, want the user's alone", now.IPRates)
	}
	if now = step(13, 1000); now.NodeRates[0].Down > 1_000_000 { // the core started again
		t.Fatalf("a counter that started over reads as a burst: %+v", now.NodeRates)
	}
	if m.add(t0.Add(time.Hour), nil, nil, on) != nil {
		t.Fatal("no reading, but a speed")
	}
}

func TestStreamPace(t *testing.T) {
	for _, c := range []struct{ asked, cost, want time.Duration }{
		{500 * time.Millisecond, 5 * time.Millisecond, 500 * time.Millisecond},
		{500 * time.Millisecond, 50 * time.Millisecond, time.Second}, // 5 % of a core at most
		{time.Second, 10 * time.Second, streamMax},
	} {
		if got := streamPace(c.asked, c.cost); got != c.want {
			t.Errorf("asked %v at %v each: %v, want %v", c.asked, c.cost, got, c.want)
		}
	}
	var s speedStream
	if s.pace() != 0 {
		t.Error("sends with nobody watching")
	}
	s.ask(500)
	if s.pace() != 500*time.Millisecond {
		t.Errorf("pace %v", s.pace())
	}
	s.ask(0)
	if s.pace() != 0 {
		t.Error("goes on after the last watcher left")
	}
}
