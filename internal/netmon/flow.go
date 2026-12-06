package netmon

import (
	"cmp"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// Dir is which way a packet went, seen from the host.
type Dir uint8

const (
	In  Dir = iota // to the host
	Out            // from the host
)

// Key is one connection: transport protocol, the host's side and the other side. ICMP and other
// protocols without ports have port 0; ARP keys the two addresses.
type Key struct {
	Proto  uint8
	Local  netip.AddrPort
	Remote netip.AddrPort
}

// KeyOf files a packet under its connection.
func KeyOf(p Packet, d Dir) Key {
	sp, dp := p.SPort, p.DPort
	if !HasPorts(p.Proto) {
		sp, dp = 0, 0
	}
	src, dst := netip.AddrPortFrom(p.Src, sp), netip.AddrPortFrom(p.Dst, dp)
	if d == Out {
		return Key{Proto: p.Proto, Local: src, Remote: dst}
	}
	return Key{Proto: p.Proto, Local: dst, Remote: src}
}

// Counts is traffic in both directions.
type Counts struct {
	BytesIn, BytesOut uint64
	PktsIn, PktsOut   uint64
}

func (c *Counts) add(d Dir, n int) {
	if d == Out {
		c.BytesOut += uint64(n)
		c.PktsOut++
	} else {
		c.BytesIn += uint64(n)
		c.PktsIn++
	}
}

// Plus adds o to c.
func (c *Counts) Plus(o Counts) {
	c.BytesIn += o.BytesIn
	c.BytesOut += o.BytesOut
	c.PktsIn += o.PktsIn
	c.PktsOut += o.PktsOut
}

// Bytes is both directions together.
func (c Counts) Bytes() uint64 { return c.BytesIn + c.BytesOut }

// Started says who opened a connection, when its first packets tell.
type Started uint8

const (
	StartedUnknown Started = iota
	StartedHere            // the host opened it (it sent the first SYN, or the first packet)
	StartedThere           // the other side did
)

// Flow is one connection and everything counted for it.
type Flow struct {
	Key
	Total   Counts
	Delta   Counts // since the last Take
	First   int64  // Unix milliseconds
	Last    int64
	Flags   uint8 // TCP flags seen
	Started Started
	ICMP    uint8  // the last ICMP type seen
	Program string // the program on the host that owns the socket (set by whoever takes)
	Name    string // the other side's name (set by whoever takes)
	// what of Program and Name a report last carried, and when (Unix milliseconds; set by whoever
	// takes): they go again only when they change, and now and then, not with every report
	LabelSent string
	LabelAt   int64
	dirty     bool
}

// Closed says whether a TCP connection ended (FIN or RST seen).
func (f *Flow) Closed() bool { return f.Proto == ProtoTCP && f.Flags&(FlagFIN|FlagRST) != 0 }

// Point is one second of traffic.
type Point struct {
	T int64 // Unix seconds
	Counts
}

// Table keeps the connections a capture sees. It is safe for concurrent use: one goroutine adds
// packets while another takes reports.
type Table struct {
	Max  int           // most connections kept (default 50 000); more are counted in Untracked
	Idle time.Duration // a connection nothing crossed for this long is forgotten (default 2 min)

	mu        sync.Mutex
	flows     map[Key]*Flow
	untracked Counts // packets of connections over Max, since the last Take
	series    []Point
	total     Counts
	packets   uint64
}

// SeriesSeconds is how much per-second history a Table keeps.
const SeriesSeconds = 600

// NewTable makes an empty Table.
func NewTable() *Table { return &Table{flows: map[Key]*Flow{}} }

func (t *Table) max() int {
	if t.Max > 0 {
		return t.Max
	}
	return 50000
}

func (t *Table) idle() int64 {
	if t.Idle > 0 {
		return t.Idle.Milliseconds()
	}
	return 120_000
}

// Add counts one packet that went the given way at now.
func (t *Table) Add(p Packet, d Dir, now time.Time) {
	ms := now.UnixMilli()
	k := KeyOf(p, d)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.packets++
	t.total.add(d, p.Len)
	t.point(now.Unix()).add(d, p.Len)
	f := t.flows[k]
	if f == nil {
		if len(t.flows) >= t.max() {
			t.untracked.add(d, p.Len)
			return
		}
		f = &Flow{Key: k, First: ms}
		f.Started = StartedThere
		if d == Out {
			f.Started = StartedHere
		}
		if p.Proto == ProtoTCP && p.Flags&FlagSYN == 0 { // joined a connection already open
			f.Started = StartedUnknown
		} else if p.Proto == ProtoTCP && p.Flags&FlagACK != 0 { // SYN-ACK: the other one opened it
			if d == Out {
				f.Started = StartedThere
			} else {
				f.Started = StartedHere
			}
		}
		t.flows[k] = f
	}
	f.Last = ms
	f.Flags |= p.Flags
	if p.Proto == ProtoICMP || p.Proto == ProtoICMPv6 || p.Proto == ProtoARP {
		f.ICMP = p.ICMPType
	}
	f.Total.add(d, p.Len)
	f.Delta.add(d, p.Len)
	f.dirty = true
}

func (t *Table) point(sec int64) *Counts {
	n := len(t.series)
	if n > 0 && t.series[n-1].T == sec { // nearly always: the current second
		return &t.series[n-1].Counts
	}
	if n == 0 || t.series[n-1].T < sec {
		if n >= SeriesSeconds {
			t.series = slices.Delete(t.series, 0, n-SeriesSeconds+1)
		}
		t.series = append(t.series, Point{T: sec})
		return &t.series[len(t.series)-1].Counts
	}
	// a packet from a second already passed (timestamps out of order, or the clock went back)
	i, found := slices.BinarySearchFunc(t.series, sec, func(p Point, s int64) int { return cmp.Compare(p.T, s) })
	if found {
		return &t.series[i].Counts
	}
	if i == 0 && n >= SeriesSeconds { // older than everything kept
		return &t.series[0].Counts
	}
	t.series = slices.Insert(t.series, i, Point{T: sec})
	if len(t.series) > SeriesSeconds {
		t.series = t.series[1:]
		i--
	}
	return &t.series[i].Counts
}

// Series returns the seconds after since (Unix seconds), oldest first; seconds nothing crossed are
// left out.
func (t *Table) Series(since int64) []Point {
	t.mu.Lock()
	defer t.mu.Unlock()
	i, _ := slices.BinarySearchFunc(t.series, since+1, func(p Point, s int64) int { return cmp.Compare(p.T, s) })
	return slices.Clone(t.series[i:])
}

// Stats is what the table counted since it was made.
type Stats struct {
	Packets uint64
	Total   Counts
	Flows   int
}

// Stats says how much the table has seen.
func (t *Table) Stats() Stats {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Stats{Packets: t.packets, Total: t.total, Flows: len(t.flows)}
}

// Take hands out the connections that carried something since the last Take, the busiest first,
// at most max of them (0: all); what the rest carried comes back as rest, with what crossed
// connections the table had no room for. label, when given, is called for each connection handed
// out, under the table's lock - it must be quick (look things up in a cache). Connections idle for
// longer than Idle, and ended TCP connections idle for 10 seconds, are forgotten.
func (t *Table) Take(max int, now time.Time, label func(*Flow)) (out []Flow, rest Counts) {
	ms := now.UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	var dirty []*Flow
	for k, f := range t.flows {
		if f.dirty {
			dirty = append(dirty, f)
		}
		if idle := ms - f.Last; idle > t.idle() || (f.Closed() && idle > 10_000) {
			if !f.dirty {
				delete(t.flows, k)
			}
		}
	}
	slices.SortFunc(dirty, func(a, b *Flow) int {
		if c := cmp.Compare(b.Delta.Bytes(), a.Delta.Bytes()); c != 0 {
			return c
		}
		return cmp.Compare(a.First, b.First)
	})
	rest = t.untracked
	t.untracked = Counts{}
	for i, f := range dirty {
		if max > 0 && i >= max {
			rest.Plus(f.Delta)
		} else {
			if label != nil {
				label(f)
			}
			out = append(out, *f)
		}
		f.Delta, f.dirty = Counts{}, false
	}
	return out, rest
}

// Open hands out copies of the open connections that carried nothing since the last Take and that
// skip does not name, the busiest over their life first, at most max of them - a view of what is
// open, for a report that lists connections again after leaving them out. It changes nothing Take
// counts. label, when given, is called for each one handed out, under the table's lock (as in Take).
func (t *Table) Open(max int, now time.Time, skip func(Key) bool, label func(*Flow)) []Flow {
	if max <= 0 {
		return nil
	}
	ms := now.UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	var idle []*Flow
	for k, f := range t.flows {
		if f.dirty || (skip != nil && skip(k)) {
			continue
		}
		if gone := ms - f.Last; gone > t.idle() || (f.Closed() && gone > 10_000) {
			continue // Take forgets it
		}
		idle = append(idle, f)
	}
	slices.SortFunc(idle, func(a, b *Flow) int {
		if c := cmp.Compare(b.Total.Bytes(), a.Total.Bytes()); c != 0 {
			return c
		}
		return cmp.Compare(a.First, b.First)
	})
	if len(idle) > max {
		idle = idle[:max]
	}
	out := make([]Flow, 0, len(idle))
	for _, f := range idle {
		if label != nil {
			label(f)
		}
		c := *f
		c.Delta = Counts{}
		out = append(out, c)
	}
	return out
}

// Forget empties the table (a new capture of other interfaces starts).
func (t *Table) Forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.flows, t.untracked, t.series = map[Key]*Flow{}, Counts{}, nil
}
