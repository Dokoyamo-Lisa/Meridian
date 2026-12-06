package sniff

import (
	"net/netip"
	"testing"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
)

// TestLiveFlowsOnRequest: without the connections a report still carries the seconds and feeds the
// history; the first report with them again adds the open connections that carried nothing since,
// and their names go when they go on the wire, not while they are left out.
func TestLiveFlowsOnRequest(t *testing.T) {
	m := New(t.TempDir(), nil)
	defer m.Close()
	m.conf = proto.NetMonSettings{On: true}
	m.on.Store(true)
	m.lastIf = time.Now() // no interfaces looked at: the test feeds the table itself
	local := netip.MustParseAddr("203.0.113.5")
	pkt := func(port uint16, n int, at time.Time) {
		m.table.Add(netmon.Packet{Len: n, Proto: netmon.ProtoTCP, Src: netip.MustParseAddr("198.51.100.7"), Dst: local,
			SPort: port, DPort: 443, Flags: netmon.FlagACK}, netmon.In, at)
	}
	t0 := time.Now().Add(-3 * time.Second)
	pkt(50001, 1000, t0)
	pkt(50002, 5000, t0)
	l := m.Live(false)
	if len(l.Flows) != 0 || l.Open != 2 || len(l.Series) == 0 {
		t.Fatalf("without connections: %+v", l)
	}
	pkt(50001, 700, time.Now().Add(-time.Second))
	if l = m.Live(false); len(l.Flows) != 0 {
		t.Fatalf("connections sent when not wanted: %+v", l.Flows)
	}
	if b := m.TakeBatch(); b == nil || len(b.Hosts) != 1 || b.Hosts[0].BI != 6700 || b.Hosts[0].Conns != 2 {
		t.Fatalf("the history without connections on the wire: %+v", b)
	}
	// wanted again: the busy one, and the idle one that is still open
	pkt(50001, 300, time.Now())
	l = m.Live(true)
	if len(l.Flows) != 2 || l.Flows[0].BI != 300 || l.Flows[1].BI != 0 || l.Flows[1].Total.BI != 5000 {
		t.Fatalf("the first report with connections again: %+v", l.Flows)
	}
	// then only what carried something
	pkt(50002, 100, time.Now())
	if l = m.Live(true); len(l.Flows) != 1 || l.Flows[0].BI != 100 {
		t.Fatalf("the next: %+v", l.Flows)
	}
	if l = m.Live(true); len(l.Flows) != 0 {
		t.Fatalf("nothing carried: %+v", l.Flows)
	}
}
