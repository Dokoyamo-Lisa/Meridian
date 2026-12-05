package agent

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"
	"time"

	"meridian/internal/agent/sys"
	"meridian/internal/proto"
)

// outbox makes accounting exact across network failures and restarts. Data accumulates in Accum;
// when nothing is in flight it becomes Pending with the next sequence number and is resent as-is
// until the panel acknowledges that number. The panel applies each number once. Both live in a
// file, so an agent restart neither loses nor repeats a batch. Losing the file starts a new
// instance id, which tells the panel to start counting afresh.
//
// Writing: the file is written whenever something worth keeping changed - new counts, a new batch in
// flight, the baselines the counts came from - before the report leaves, so a stop never loses or
// repeats anything. Nothing else forces a write: an idle server's reports write nothing but a
// minute's worth of interface counters, and an acknowledged batch is not written away (a restart sends
// it once more; the panel knows its number and only acknowledges it).
type outbox struct {
	mu       sync.Mutex
	path     string
	dirty    bool      // something worth keeping changed since the last write
	minor    bool      // only interface counters and times changed
	savedAt  time.Time // the last write
	material bool      // Accum holds more than interface counters
	stats    proto.OutboxStats
	Instance string       `json:"instance"`
	Seq      int64        `json:"seq"`
	Pending  *proto.Batch `json:"pending,omitempty"`
	Accum    *proto.Batch `json:"accum,omitempty"`
	// Baselines are where the counters and logs stood when the data above was taken from them
	Baselines *Baselines `json:"baselines,omitempty"`
}

// Baselines are where the kernel's counters and the cores' logs stood when the data in the outbox was
// taken from them. They are saved together with that data, so a restarted agent goes on from there:
// it neither counts again what the kernel still holds (WireGuard peers and nftables rules outlive the
// agent) nor loses what came since its last report.
type Baselines struct {
	Boot string               `json:"boot"` // counters from another boot started over
	WG   map[string][2]int64  `json:"wg,omitempty"`
	NFT  map[string][2]uint64 `json:"nft,omitempty"`
	Xray sys.LogPos           `json:"xray"`
	Hy   map[int64]sys.LogPos `json:"hy,omitempty"`
}

func loadOutbox(path string) *outbox {
	o := &outbox{path: path}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, o) == nil && o.Instance != "" {
		o.path = path
		return o
	}
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return &outbox{path: path, Instance: hex.EncodeToString(buf)}
}

// minorEvery is how long only interface counters may go unwritten.
const minorEvery = time.Minute

// save writes the outbox when something worth keeping changed (see outbox).
func (o *outbox) save() { o.write(false) }

// flush writes it whatever changed (the agent stops).
func (o *outbox) flush() { o.write(true) }

func (o *outbox) write(force bool) {
	o.mu.Lock()
	if !force && !o.dirty && (!o.minor || time.Since(o.savedAt) < minorEvery) {
		o.stats.Skipped++
		o.mu.Unlock()
		return
	}
	b, err := json.Marshal(o)
	if err == nil {
		o.dirty, o.minor, o.savedAt = false, false, time.Now()
		o.stats.Writes++
		o.stats.Bytes += int64(len(b))
	}
	o.mu.Unlock()
	if err != nil {
		return
	}
	tmp := o.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, o.path)
	}
}

// statsNow says what keeping the outbox cost so far, and the size of the batch in flight.
func (o *outbox) statsNow() *proto.OutboxStats {
	o.mu.Lock()
	defer o.mu.Unlock()
	st := o.stats
	if o.Pending != nil {
		st.Pending = int64(len(o.Pending.Traffic) + len(o.Pending.Forwards) + len(o.Pending.IPs) + len(o.Pending.Dests))
	}
	return &st
}

func (b *Baselines) same(c *Baselines) bool {
	if b == nil || c == nil {
		return b == c
	}
	x, _ := json.Marshal(b)
	y, _ := json.Marshal(c)
	return string(x) == string(y)
}

// dropped counts records left out of a batch over a limit (proto.Batch.Dropped): the panel shows
// them as a gap in what was collected.
func dropped(a *proto.Batch, kind string, n int) {
	if n <= 0 {
		return
	}
	if a.Dropped == nil {
		a.Dropped = map[string]int64{}
	}
	a.Dropped[kind] += int64(n)
}

const (
	maxIPs   = 20000
	maxDests = 50000
)

// add merges new data into the accumulating batch.
func (o *outbox) add(traffic []proto.UserTraffic, fwds []proto.FwdTraffic, ips []proto.IPSeen, dests []proto.DestSeen,
	nic proto.NICDelta, events []proto.AgentEvent, geoDrops int64, base *Baselines) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(traffic)+len(fwds)+len(ips)+len(dests)+len(events) > 0 || geoDrops != 0 || !base.same(o.Baselines) {
		o.dirty, o.material = true, true
	} else {
		o.minor = true
	}
	o.Baselines = base
	a := o.Accum
	if a == nil {
		a = &proto.Batch{From: time.Now().Unix()}
		o.Accum = a
	}
	a.To = time.Now().Unix()

	tIdx := map[[2]int64]int{}
	for i, t := range a.Traffic {
		tIdx[[2]int64{t.Sub, t.Node}] = i
	}
	for _, t := range traffic {
		if i, ok := tIdx[[2]int64{t.Sub, t.Node}]; ok {
			a.Traffic[i].Up += t.Up
			a.Traffic[i].Down += t.Down
		} else {
			tIdx[[2]int64{t.Sub, t.Node}] = len(a.Traffic)
			a.Traffic = append(a.Traffic, t)
		}
	}

	fIdx := map[int64]int{}
	for i, f := range a.Forwards {
		fIdx[f.ID] = i
	}
	for _, f := range fwds {
		if i, ok := fIdx[f.ID]; ok {
			a.Forwards[i].Up += f.Up
			a.Forwards[i].Down += f.Down
			a.Forwards[i].Conns += f.Conns
		} else {
			fIdx[f.ID] = len(a.Forwards)
			a.Forwards = append(a.Forwards, f)
		}
	}

	type ik struct {
		s, n int64
		ip   string
	}
	iIdx := map[ik]int{}
	for i, x := range a.IPs {
		iIdx[ik{x.Sub, x.Node, x.IP}] = i
	}
	for _, x := range ips {
		k := ik{x.Sub, x.Node, x.IP}
		if i, ok := iIdx[k]; ok {
			y := &a.IPs[i]
			y.First = min(y.First, x.First)
			y.Last = max(y.Last, x.Last)
			y.Conns += x.Conns
		} else if len(a.IPs) < maxIPs {
			iIdx[k] = len(a.IPs)
			a.IPs = append(a.IPs, x)
		} else {
			dropped(a, proto.DropIPs, 1)
		}
	}

	type dk struct {
		s, n int64
		h    string
		p    int
		nw   string
	}
	dIdx := map[dk]int{}
	for i, x := range a.Dests {
		dIdx[dk{x.Sub, x.Node, x.Host, x.Port, x.Net}] = i
	}
	for _, x := range dests {
		k := dk{x.Sub, x.Node, x.Host, x.Port, x.Net}
		if i, ok := dIdx[k]; ok {
			y := &a.Dests[i]
			y.Conns += x.Conns
			y.Bytes += x.Bytes
			y.Last = max(y.Last, x.Last)
		} else if len(a.Dests) < maxDests {
			dIdx[k] = len(a.Dests)
			a.Dests = append(a.Dests, x)
		} else {
			dropped(a, proto.DropDests, 1)
		}
	}

	a.NIC.RX += nic.RX
	a.NIC.TX += nic.TX
	a.GeoDrops += geoDrops
	a.Events = append(a.Events, events...)
	if len(a.Events) > 500 {
		dropped(a, proto.DropEvents, len(a.Events)-500)
		a.Events = a.Events[len(a.Events)-500:]
	}
}

// addNet adds what the network monitor counted to the accumulating batch: minutes and the hosts,
// services, programs and protocols, each summed (the most hosts a batch carries is proto.NetMaxHosts,
// the rest summed too).
func (o *outbox) addNet(b *proto.NetBatch) {
	if b == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.dirty, o.material = true, true
	a := o.Accum
	if a == nil {
		a = &proto.Batch{From: time.Now().Unix()}
		o.Accum = a
	}
	if a.Net == nil {
		a.Net = &proto.NetBatch{}
	}
	mergeNet(a.Net, b)
}

func mergeNet(a, b *proto.NetBatch) {
	mi := map[int64]int{}
	for i, m := range a.Minutes {
		mi[m.T] = i
	}
	for _, m := range b.Minutes {
		if i, ok := mi[m.T]; ok {
			a.Minutes[i].Add(m.NetCounts)
		} else if len(a.Minutes) < 24*60 {
			mi[m.T] = len(a.Minutes)
			a.Minutes = append(a.Minutes, m)
		}
	}
	a.Rest.Add(b.Rest)
	hi := map[string]int{}
	for i, h := range a.Hosts {
		hi[h.IP] = i
	}
	for _, h := range b.Hosts {
		if i, ok := hi[h.IP]; ok {
			a.Hosts[i].Add(h.NetCounts)
			a.Hosts[i].Conns += h.Conns
			if a.Hosts[i].Name == "" {
				a.Hosts[i].Name = h.Name
			}
		} else if len(a.Hosts) < proto.NetMaxHosts {
			hi[h.IP] = len(a.Hosts)
			a.Hosts = append(a.Hosts, h)
		} else {
			a.Rest.Add(h.NetCounts)
		}
	}
	merge := func(dst []proto.NetUse, src []proto.NetUse, max int) []proto.NetUse {
		idx := map[string]int{}
		for i, u := range dst {
			idx[u.Key] = i
		}
		for _, u := range src {
			if i, ok := idx[u.Key]; ok {
				dst[i].Add(u.NetCounts)
				dst[i].Conns += u.Conns
			} else if len(dst) < max {
				idx[u.Key] = len(dst)
				dst = append(dst, u)
			}
		}
		return dst
	}
	a.Services = merge(a.Services, b.Services, 2000)
	a.Programs = merge(a.Programs, b.Programs, 500)
	a.Protos = merge(a.Protos, b.Protos, 32)
}

// addPings adds rounds of the ping monitors to the accumulating batch.
func (o *outbox) addPings(rs []proto.PingResult) {
	if len(rs) == 0 {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.dirty, o.material = true, true
	a := o.Accum
	if a == nil {
		a = &proto.Batch{From: time.Now().Unix()}
		o.Accum = a
	}
	a.Pings = append(a.Pings, rs...)
	if len(a.Pings) > pingMaxQueue {
		dropped(a, proto.DropPings, len(a.Pings)-pingMaxQueue)
		a.Pings = a.Pings[len(a.Pings)-pingMaxQueue:]
	}
}

// next returns the batch to send: the one in flight, or a new one made from what accumulated. Interface
// counters alone make a batch at most once a minute: a batch's number must be on disk before it is
// sent, and an idle server would otherwise write its outbox with every report.
func (o *outbox) next() *proto.Batch {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.Pending == nil && o.Accum != nil && !o.material && time.Since(time.Unix(o.Accum.From, 0)) < minorEvery {
		return nil
	}
	if o.Pending == nil && o.Accum != nil {
		o.material = false
		o.Seq++
		o.Accum.Seq = o.Seq
		o.Pending, o.Accum = o.Accum, nil
		o.dirty = true
	}
	return o.Pending
}

// pending is the batch in flight, if one is: it goes again with every report until the panel has it.
func (o *outbox) pending() *proto.Batch {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.Pending
}

// ack drops the in-flight batch once the panel has it.
func (o *outbox) ack(seq int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.Pending != nil && o.Pending.Seq == seq {
		o.Pending = nil
	}
}
