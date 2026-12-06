package agent

import (
	"testing"

	"meridian/internal/proto"
)

// TestLiveSame: the slow parts go when they change, once the panel keeps them, and the panel puts
// back what was left out; a panel that started again, or had no copy, gets everything next time.
func TestLiveSame(t *testing.T) {
	var s sameState
	report := func(ports []int, token string) *proto.Live {
		lv := &proto.Live{Ports: ports, Taken: [][2]int{{80, 80}}}
		now, full := s.leave(lv)
		s.delivered(token, now, full)
		return lv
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
