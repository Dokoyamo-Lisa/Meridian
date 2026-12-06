package agent

import (
	"testing"

	"meridian/internal/proto"
)

// TestPresenceThin: a device that stays online goes to the connection log when new, once a minute
// after, and once more with its last time when it leaves; new connections always go - so the panel,
// keeping the earliest first and the latest last, ends with what it had before.
func TestPresenceThin(t *testing.T) {
	var p presenceLog
	on := func(at int64) proto.IPSeen {
		return proto.IPSeen{Sub: 1, Node: 2, IP: "198.51.100.1", First: 1000, Last: at}
	}
	other := func(at int64) proto.IPSeen {
		return proto.IPSeen{Sub: 3, Node: 2, IP: "198.51.100.3", First: 1000, Last: at}
	}
	if got := p.thin([]proto.IPSeen{on(1000), other(1000)}, 1000); len(got) != 2 {
		t.Fatalf("new devices: %v", got)
	}
	for at := int64(1005); at < 1060; at += 5 {
		if got := p.thin([]proto.IPSeen{on(at), other(at)}, at); len(got) != 0 {
			t.Fatalf("at %d, still online: %v", at, got)
		}
	}
	got := p.thin([]proto.IPSeen{on(1060), other(1060)}, 1060)
	if len(got) != 2 || got[0].Last != 1060 || got[0].First != 1000 {
		t.Fatalf("a minute on: %v", got)
	}
	// a new connection goes at once, with what was held
	p.thin([]proto.IPSeen{on(1065), other(1065)}, 1065)
	conn := proto.IPSeen{Sub: 1, Node: 2, IP: "198.51.100.1", First: 1068, Last: 1068, Conns: 2}
	got = p.thin([]proto.IPSeen{on(1070), conn, other(1070)}, 1070)
	if len(got) != 1 || got[0].Conns != 2 || got[0].Last != 1070 || got[0].First != 1000 {
		t.Fatalf("a new connection: %v", got)
	}
	// it leaves: its last time goes; the other one stays quiet
	p.thin([]proto.IPSeen{on(1075), other(1075)}, 1075)
	got = p.thin([]proto.IPSeen{other(1080)}, 1080)
	if len(got) != 1 || got[0].IP != "198.51.100.1" || got[0].Last != 1075 || got[0].First != 1000 {
		t.Fatalf("left: %v", got)
	}
	got = p.thin(nil, 1085)
	if len(got) != 1 || got[0].IP != "198.51.100.3" || got[0].Last != 1080 {
		t.Fatalf("the other left: %v", got)
	}
	if got = p.thin(nil, 1090); len(got) != 0 || len(p.m) != 0 {
		t.Fatalf("nothing online: %v %v", got, p.m)
	}

	// what the panel ends with: the same first, last and connections as with every report sent
	var q presenceLog
	type row struct{ first, last, conns int64 }
	all, thin := row{first: 1 << 62}, row{first: 1 << 62}
	add := func(r *row, xs []proto.IPSeen) {
		for _, x := range xs {
			r.first, r.last, r.conns = min(r.first, x.First), max(r.last, x.Last), r.conns+x.Conns
		}
	}
	for at := int64(2000); at <= 2300; at += 5 {
		xs := []proto.IPSeen{{Sub: 9, Node: 1, IP: "203.0.113.9", First: 2000, Last: at}}
		if at%45 == 0 {
			xs = append(xs, proto.IPSeen{Sub: 9, Node: 1, IP: "203.0.113.9", First: at - 1, Last: at - 1, Conns: 1})
		}
		add(&all, xs)
		add(&thin, q.thin(xs, at))
	}
	add(&thin, q.thin(nil, 2305))
	if all != thin {
		t.Fatalf("the log differs: every report %+v, thinned %+v", all, thin)
	}
}
