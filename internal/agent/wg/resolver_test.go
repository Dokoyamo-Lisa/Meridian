package wg

import (
	"net/netip"
	"testing"
	"time"
)

// TestNamesAtStart: a connection is named by the answers valid when it started - never by an expired
// one, never by a later lookup - and an address several valid names share is not named.
func TestNamesAtStart(t *testing.T) {
	c, ip := netip.MustParseAddr("10.66.0.2"), netip.MustParseAddr("203.0.113.9")
	t0 := time.Now().Add(-time.Hour)
	r := &resolver{answers: map[netip.Addr]map[netip.Addr][]nameEntry{c: {ip: {
		{name: "a.example", at: t0, valid: t0.Add(60 * time.Second)},
		{name: "b.example", at: t0.Add(10 * time.Minute), valid: t0.Add(11 * time.Minute)},
		{name: "c.example", at: t0.Add(10*time.Minute + 30*time.Second), valid: t0.Add(12 * time.Minute)},
	}}}}
	check := func(at time.Time, want ...string) {
		t.Helper()
		got := r.namesFor(c, ip, at)
		if len(got) != len(want) || (len(want) > 0 && got[0] != want[0]) || (len(want) > 1 && got[1] != want[1]) {
			t.Errorf("at +%s: %v, want %v", at.Sub(t0), got, want)
		}
	}
	check(t0.Add(10*time.Second), "a.example")                             // within a's TTL; later answers don't relabel it
	check(t0.Add(5 * time.Minute))                                         // a expired, b not yet asked: no name
	check(t0.Add(10*time.Minute+5*time.Second), "b.example")               // b alone
	check(t0.Add(10*time.Minute+45*time.Second), "b.example", "c.example") // shared: both valid
}
