package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"meridian/internal/agent/sys"
	"meridian/internal/proto"
)

// TestOutboxWriteVolume measures what keeping the outbox costs over an hour of reports every 10 seconds
// (360 reports, a batch at least every 5 seconds), idle and busy - written as before 1.6.1 (every save
// call writes: before the send and after the acknowledgement) and now. Run with -v to see the figures.
func TestOutboxWriteVolume(t *testing.T) {
	for _, busy := range []bool{false, true} {
		var oldW, oldB int64
		var newStats proto.OutboxStats
		for _, before := range []bool{true, false} {
			o := loadOutbox(filepath.Join(t.TempDir(), "o.json"))
			if before {
				o.material = true // as before: every report's data made a batch
			}
			base := &Baselines{Boot: "b", NFT: map[string][2]uint64{}}
			writes, bytes := int64(0), int64(0)
			save := func() {
				if before {
					o.flush()
					st, _ := os.Stat(o.path)
					writes, bytes = writes+1, bytes+st.Size()
				} else {
					o.save()
				}
			}
			for i := 0; i < 360; i++ {
				var tr []proto.UserTraffic
				var dests []proto.DestSeen
				if busy {
					base = &Baselines{Boot: "b", NFT: map[string][2]uint64{"f1:up": {uint64(i), 1}}}
					for u := 0; u < 50; u++ {
						tr = append(tr, proto.UserTraffic{Sub: int64(u), Node: 1, Up: 1000, Down: 9000})
						dests = append(dests, proto.DestSeen{Sub: int64(u), Node: 1, Host: fmt.Sprintf("site%d.example", i%40), Port: 443, Net: "tcp", Conns: 1})
					}
				}
				o.add(tr, nil, nil, dests, proto.NICDelta{RX: 1500, TX: 900}, nil, 0, base)
				if before {
					o.material = true
				}
				if !before && !busy && o.Accum != nil { // an hour of reports, 10 seconds apart
					o.Accum.From -= 10
				}
				b := o.next()
				if before && b == nil { // before 1.6.1 every report took a batch
					t.Fatal("no batch")
				}
				save() // before the send
				if b != nil {
					o.ack(b.Seq)
				}
				save() // after the acknowledgement
			}
			if before {
				oldW, oldB = writes, bytes
			} else {
				newStats = *o.statsNow()
			}
		}
		kind := "idle"
		if busy {
			kind = "busy (50 users)"
		}
		t.Logf("outbox, one hour %s: before 1.6.1 %d writes, %d KB; now %d writes, %d KB (%d left out)",
			kind, oldW, oldB/1024, newStats.Writes, newStats.Bytes/1024, newStats.Skipped)
		if newStats.Writes > oldW || (!busy && newStats.Writes*4 > oldW) {
			t.Errorf("%s: %d writes now, %d before", kind, newStats.Writes, oldW)
		}
	}
}

// BenchmarkListeningPorts: reading the host's listening ports from /proc (done with every report before
// 1.6.1, every 10 seconds now).
func BenchmarkListeningPorts(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sys.ListeningPorts()
	}
}
