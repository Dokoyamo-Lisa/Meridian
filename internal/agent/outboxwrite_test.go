package agent

import (
	"path/filepath"
	"testing"

	"meridian/internal/proto"
)

// TestOutboxWrites: the outbox is written when something worth keeping changed - counts, a batch in
// flight, new baselines - and not for an idle report or an acknowledgement; a restart after an
// unwritten acknowledgement sends the batch once more under its number. Records over the limits are
// counted as dropped, traffic never.
func TestOutboxWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outbox.json")
	o := loadOutbox(path)
	base := &Baselines{Boot: "b", NFT: map[string][2]uint64{"f1:up": {10, 1}}}
	idle := func() { o.add(nil, nil, nil, nil, proto.NICDelta{RX: 5}, nil, 0, base) }

	o.add([]proto.UserTraffic{{Sub: 1, Node: 2, Up: 100}}, nil, nil, nil, proto.NICDelta{}, nil, 0, base)
	o.save()
	if o.stats.Writes != 1 {
		t.Fatalf("counts not written: %+v", o.stats)
	}
	for i := 0; i < 5; i++ { // idle reports: nothing worth a write
		idle()
		o.save()
	}
	if o.stats.Writes != 1 || o.stats.Skipped != 5 {
		t.Fatalf("idle reports wrote: %+v", o.stats)
	}
	b := o.next()
	o.save()
	if o.stats.Writes != 2 || b == nil || b.Seq != 1 {
		t.Fatalf("a batch in flight was not written: %+v", o.stats)
	}
	o.ack(1)
	o.save()
	if o.stats.Writes != 2 {
		t.Fatalf("an acknowledgement was written: %+v", o.stats)
	}
	again := loadOutbox(path) // a restart now: the acknowledged batch goes once more, under its number
	if again.Pending == nil || again.Pending.Seq != 1 || again.Seq != 1 {
		t.Fatalf("after a restart: %+v", again)
	}
	moved := &Baselines{Boot: "b", NFT: map[string][2]uint64{"f1:up": {20, 2}}}
	o.add(nil, nil, nil, nil, proto.NICDelta{}, nil, 0, moved) // new baselines must go with the data
	o.save()
	if o.stats.Writes != 3 {
		t.Fatalf("new baselines not written: %+v", o.stats)
	}
	o.flush()
	if o.stats.Writes != 4 {
		t.Fatalf("flush did not write: %+v", o.stats)
	}

	ips := make([]proto.IPSeen, maxIPs+7)
	for i := range ips {
		ips[i] = proto.IPSeen{Sub: 1, Node: 1, IP: "198.51.100.1", First: int64(i)}
		ips[i].Sub = int64(i)
	}
	o.add([]proto.UserTraffic{{Sub: 9, Node: 9, Up: 1}}, nil, ips, nil, proto.NICDelta{}, nil, 0, moved)
	if o.Accum.Dropped[proto.DropIPs] != 7 || len(o.Accum.Traffic) != 1 {
		t.Fatalf("dropped: %v", o.Accum.Dropped)
	}
}
