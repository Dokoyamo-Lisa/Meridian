// Package sniff is the agent's network monitor: it reads the headers of the packets that cross the
// server's interfaces (AF_PACKET with a memory-mapped ring, never the payload), counts them per
// connection (internal/netmon), finds the program that owns each connection and the name of the other
// side, and records PCAP files on request. Reading packets never touches traffic: when the server is
// too busy the capture loses packets (reported as drops), not the traffic.
package sniff

import (
	"context"
	"fmt"
	"log"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
)

// Upload sends one piece of a recording to the panel; end marks the last piece.
type Upload func(ctx context.Context, id string, off int64, data []byte, end bool) error

// Monitor runs the capture. Make it with New, then Apply settings from each state.
type Monitor struct {
	dir    string // where recordings wait to go up
	upload Upload

	table *netmon.Table
	progs *programs
	names *names

	mu       sync.Mutex
	conf     proto.NetMonSettings
	matcher  atomic.Pointer[netmon.Matcher] // read by every packet
	caps     map[string]*capture            // by interface
	ifaces   []proto.NetIface
	err      string
	since    time.Time
	lastIf   time.Time
	lastLive int64     // the last second handed out in Live
	ifSent   string    // the interfaces the last report carried
	ifSentAt time.Time // and when
	flowsOut bool      // the last report listed connections
	agg      aggregator

	recs     atomic.Pointer[[]*recording] // read by every packet; changed under mu
	recState map[string]*proto.NetCapture

	on      atomic.Bool // counting into the table (a recording alone captures without counting)
	packets atomic.Uint64
	drops   atomic.Uint64
	ctx     context.Context
	stop    context.CancelFunc
}

// New makes a stopped monitor; dir holds recordings until they are uploaded.
func New(dir string, upload Upload) *Monitor {
	ctx, stop := context.WithCancel(context.Background())
	m := &Monitor{dir: dir, upload: upload, table: netmon.NewTable(), progs: newPrograms(), names: newNames(),
		caps: map[string]*capture{}, recState: map[string]*proto.NetCapture{}, ctx: ctx, stop: stop}
	m.recs.Store(&[]*recording{})
	m.agg.reset()
	return m
}

// Close stops every capture and recording.
func (m *Monitor) Close() {
	m.stop()
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, c := range m.caps {
		c.close()
		delete(m.caps, name)
	}
}

// Apply follows the monitor's settings: starts, stops or moves the capture. Called with every state.
func (m *Monitor) Apply(conf proto.NetMonSettings) {
	m.mu.Lock()
	defer m.mu.Unlock()
	changedFilter := !filterEqual(conf.Filter, m.conf.Filter)
	m.conf = conf
	m.on.Store(conf.On)
	if changedFilter || m.matcher.Load() == nil {
		mt, err := toFilter(conf.Filter).Compile()
		if err != nil { // the panel checked it: an older or newer panel's filter is ignored, not obeyed half
			log.Printf("netmon: filter ignored: %v", err)
			mt, _ = netmon.Filter{}.Compile()
		}
		m.matcher.Store(mt)
	}
	m.names.enabled.Store(conf.Names)
	m.progs.enabled.Store(conf.Programs)
	m.retarget(true)
}

// retarget starts captures on the interfaces to watch and stops the others; with force it looks at
// the interfaces again even if it did a moment ago.
func (m *Monitor) retarget(force bool) {
	if !force && time.Since(m.lastIf) < 30*time.Second {
		return
	}
	m.lastIf = time.Now()
	all, err := listIfaces()
	if err != nil {
		m.err = "cannot list the network interfaces: " + err.Error()
	}
	want := map[string]bool{}
	if m.conf.On || m.recording() {
		chosen := m.conf.Ifaces
		if len(chosen) > proto.NetMaxIfaces {
			chosen = chosen[:proto.NetMaxIfaces]
		}
		for _, n := range chosen {
			want[n] = true
		}
		if len(want) == 0 {
			for _, i := range all {
				if i.Uplink {
					want[i.Name] = true
				}
			}
		}
	}
	for name, c := range m.caps {
		if !want[name] || c.dead() {
			c.close()
			delete(m.caps, name)
		}
	}
	var errs []string
	for i := range all {
		name := all[i].Name
		if !want[name] || !all[i].Up {
			continue
		}
		if _, ok := m.caps[name]; !ok {
			c, err := openCapture(m.ctx, all[i].Index, name, m.packet, &m.drops)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", name, err))
				continue
			}
			m.caps[name] = c
		}
		all[i].Watched = true
	}
	for n := range want {
		if !slices.ContainsFunc(all, func(i ifaceInfo) bool { return i.Name == n }) {
			errs = append(errs, n+": no such interface on this server")
		}
	}
	m.ifaces = m.ifaces[:0]
	var local []netip.Addr
	for _, i := range all {
		m.ifaces = append(m.ifaces, i.NetIface)
		for _, a := range i.Addrs {
			if p, err := netip.ParsePrefix(a); err == nil {
				local = append(local, p.Addr())
			}
		}
	}
	m.progs.setLocal(local)
	switch {
	case !m.conf.On:
		m.err = ""
		m.since = time.Time{}
	case len(m.caps) == 0 && len(errs) == 0:
		m.err = "no network interface to watch - none has a route to the Internet; choose one"
	case len(errs) > 0:
		m.err = strings.Join(errs, "; ")
	default:
		m.err = ""
	}
	if m.conf.On && m.since.IsZero() && len(m.caps) > 0 {
		m.since = time.Now()
	}
	if len(m.caps) == 0 && !m.recording() {
		m.table.Forget()
	}
}

// packet is called by the captures for every packet, from their goroutines.
func (m *Monitor) packet(ts time.Time, pkttype uint8, ethertype uint16, data []byte, wire int) {
	m.packets.Add(1)
	p, ok := netmon.ParseL3(ethertype, data, wire)
	if !ok {
		return
	}
	d := netmon.In
	if pkttype == pktOutgoing {
		d = netmon.Out
	}
	if recs := *m.recs.Load(); len(recs) > 0 {
		for _, r := range recs {
			r.add(ts, p, data, wire)
		}
	}
	if !m.on.Load() {
		return
	}
	if mt := m.matcher.Load(); mt != nil && !mt.Match(p) {
		return
	}
	m.table.Add(p, d, ts)
}

// Live hands out what happened since the last call, for a live report - with the connections when
// flows says so (the panel wants them; the first report that lists them again after reports without
// adds the open connections that carried nothing since the last one, so the panel's view of what is
// open is whole at once). It also feeds what the next Batch carries, connections or not.
func (m *Monitor) Live(flows bool) *proto.NetLive {
	m.mu.Lock()
	m.retarget(false)
	on, conf, err := m.conf.On, m.conf, m.err
	ifaces := slices.Clone(m.ifaces)
	since := m.since
	last := m.lastLive
	resume := flows && !m.flowsOut
	m.flowsOut = flows
	m.mu.Unlock()
	caps := m.captureStates()
	if !on && len(caps) == 0 {
		return &proto.NetLive{On: false, Ifaces: ifaces}
	}
	now := time.Now()
	max := conf.Flows
	if max <= 0 {
		max = proto.NetDefaultFlows
	}
	if max > proto.NetMaxFlows {
		max = proto.NetMaxFlows
	}
	m.progs.refresh()
	ms := now.UnixMilli()
	// the program and the name of each connection: for the history (the batch) always, and on the wire
	// when they are new and every few minutes - the panel keeps them in between
	label := func(f *netmon.Flow, sent bool) {
		if f.Program == "" {
			f.Program = m.progs.of(f.Key)
		}
		if f.Name == "" {
			f.Name = m.names.of(f.Remote.Addr())
		}
		if l := f.Name + "\x00" + f.Program; sent && (l != f.LabelSent || ms-f.LabelAt >= labelEvery.Milliseconds()) {
			f.LabelSent, f.LabelAt = l, ms
		}
	}
	n := 0 // flows are labelled in the order the report keeps them: past max they do not go
	taken, untracked := m.table.Take(0, now, func(f *netmon.Flow) {
		n++
		label(f, flows && n <= max)
	})
	var idle []netmon.Flow
	if resume && len(taken) < max {
		in := make(map[netmon.Key]bool, len(taken))
		for _, f := range taken {
			in[f.Key] = true
		}
		idle = m.table.Open(max-len(taken), now, func(k netmon.Key) bool { return in[k] }, func(f *netmon.Flow) { label(f, true) })
	}
	series := m.table.Series(last)
	m.mu.Lock()
	if len(series) > 0 {
		// the current second is not over yet: hand it out next time
		if series[len(series)-1].T >= now.Unix() {
			series = series[:len(series)-1]
		}
		if len(series) > 0 {
			m.lastLive = series[len(series)-1].T
		}
	}
	m.agg.add(taken, untracked, series, now)
	m.mu.Unlock()
	st := m.table.Stats()
	out := &proto.NetLive{On: on, Error: err, Open: st.Flows, Packets: m.packets.Load(),
		Drops: m.drops.Load(), Memory: int64(st.Flows) * 320, Captures: caps}
	// the interfaces go when they change and once a minute - the panel keeps the last ones
	if sig := fmt.Sprint(ifaces); sig != m.ifSent || now.Sub(m.ifSentAt) >= time.Minute {
		out.Ifaces = ifaces
		m.mu.Lock()
		m.ifSent, m.ifSentAt = sig, now
		m.mu.Unlock()
	}
	if !since.IsZero() {
		out.Since = since.Unix()
	}
	for _, p := range series {
		out.Series = append(out.Series, proto.NetPoint{T: p.T, NetCounts: counts(p.Counts)})
	}
	if !flows {
		return out
	}
	for i, f := range append(taken[:min(len(taken), max):min(len(taken), max)], idle...) {
		if i >= max {
			break
		}
		wf := wireFlow(f)
		if f.LabelAt != ms { // the panel has these already
			wf.Prog, wf.Name = "", ""
		}
		out.Flows = append(out.Flows, wf)
	}
	return out
}

// TakeBatch hands out what the panel keeps, counted once; nil when there is nothing.
func (m *Monitor) TakeBatch() *proto.NetBatch {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.agg.take()
	if b.Empty() && b.Rest == (proto.NetCounts{}) {
		return nil
	}
	return b
}

func counts(c netmon.Counts) proto.NetCounts {
	return proto.NetCounts{BI: int64(c.BytesIn), BO: int64(c.BytesOut), PI: int64(c.PktsIn), PO: int64(c.PktsOut)}
}

func endpoint(proto uint8, a netip.AddrPort) string {
	if !netmon.HasPorts(proto) {
		return a.Addr().String()
	}
	return a.String()
}

func wireFlow(f netmon.Flow) proto.NetFlow {
	return proto.NetFlow{P: netmon.ProtoName(f.Proto), L: endpoint(f.Proto, f.Local), R: endpoint(f.Proto, f.Remote),
		NetCounts: counts(f.Delta), Total: counts(f.Total), First: f.First, Last: f.Last, Flags: f.Flags,
		By: uint8(f.Started), ICMP: f.ICMP, Prog: f.Program, Name: f.Name}
}

func toFilter(f proto.NetFilter) netmon.Filter {
	return netmon.Filter{IP: f.IP, Protos: f.Protos, Ports: f.Ports, Hosts: f.Hosts, Not: f.Not}
}

func filterEqual(a, b proto.NetFilter) bool {
	return a.IP == b.IP && a.Not == b.Not && slices.Equal(a.Protos, b.Protos) && slices.Equal(a.Ports, b.Ports) && slices.Equal(a.Hosts, b.Hosts)
}

// ---------------------------------------------------------------- what the panel keeps

type aggregator struct {
	minutes  map[int64]*proto.NetCounts
	hosts    map[netip.Addr]*proto.NetHost
	services map[string]*proto.NetUse
	programs map[string]*proto.NetUse
	protos   map[string]*proto.NetUse
	rest     proto.NetCounts
	lastTake int64
}

func (g *aggregator) reset() {
	g.minutes = map[int64]*proto.NetCounts{}
	g.hosts = map[netip.Addr]*proto.NetHost{}
	g.services = map[string]*proto.NetUse{}
	g.programs = map[string]*proto.NetUse{}
	g.protos = map[string]*proto.NetUse{}
	g.rest = proto.NetCounts{}
}

// the most entries the aggregator keeps between batches; more fold into rest
const aggMax = 20000

// labelEvery: how often a connection's program and name go again although they did not change, so a
// panel that started since has them soon
const labelEvery = 5 * time.Minute

func use(m map[string]*proto.NetUse, k string, c proto.NetCounts, started bool) {
	u := m[k]
	if u == nil {
		if len(m) >= aggMax {
			return
		}
		u = &proto.NetUse{Key: k}
		m[k] = u
	}
	u.Add(c)
	if started {
		u.Conns++
	}
}

func (g *aggregator) add(flows []netmon.Flow, rest netmon.Counts, series []netmon.Point, now time.Time) {
	for _, p := range series {
		min := p.T - p.T%60
		c := g.minutes[min]
		if c == nil {
			c = &proto.NetCounts{}
			g.minutes[min] = c
		}
		c.Add(counts(p.Counts))
	}
	g.rest.Add(counts(rest))
	for _, f := range flows {
		c := counts(f.Delta)
		started := f.First > g.lastTake
		a := f.Remote.Addr()
		h := g.hosts[a]
		if h == nil {
			if len(g.hosts) >= aggMax {
				g.rest.Add(c)
			} else {
				h = &proto.NetHost{IP: a.String()}
				g.hosts[a] = h
			}
		}
		if h != nil {
			h.Add(c)
			if started {
				h.Conns++
			}
			if h.Name == "" {
				h.Name = f.Name
			}
		}
		svc := netmon.ProtoName(f.Proto)
		if _, port, _ := netmon.Service(f.Key, f.Started); port != 0 {
			svc += "/" + strconv.Itoa(int(port))
		} else if netmon.HasPorts(f.Proto) {
			svc += "/other"
		}
		use(g.services, svc, c, started)
		if f.Program != "" {
			use(g.programs, f.Program, c, started)
		}
		use(g.protos, netmon.ProtoName(f.Proto), c, started)
	}
	g.lastTake = now.UnixMilli()
}

func (g *aggregator) take() *proto.NetBatch {
	b := &proto.NetBatch{Rest: g.rest}
	for t, c := range g.minutes {
		b.Minutes = append(b.Minutes, proto.NetPoint{T: t, NetCounts: *c})
	}
	slices.SortFunc(b.Minutes, func(x, y proto.NetPoint) int { return int(x.T - y.T) })
	for _, h := range g.hosts {
		b.Hosts = append(b.Hosts, *h)
	}
	slices.SortFunc(b.Hosts, func(x, y proto.NetHost) int { return cmpBytes(y.NetCounts, x.NetCounts) })
	if len(b.Hosts) > proto.NetMaxHosts {
		for _, h := range b.Hosts[proto.NetMaxHosts:] {
			b.Rest.Add(h.NetCounts)
		}
		b.Hosts = b.Hosts[:proto.NetMaxHosts]
	}
	list := func(m map[string]*proto.NetUse, max int) []proto.NetUse {
		var out []proto.NetUse
		for _, u := range m {
			out = append(out, *u)
		}
		slices.SortFunc(out, func(x, y proto.NetUse) int { return cmpBytes(y.NetCounts, x.NetCounts) })
		if len(out) > max {
			out = out[:max]
		}
		return out
	}
	b.Services, b.Programs, b.Protos = list(g.services, 2000), list(g.programs, 500), list(g.protos, 32)
	lt := g.lastTake
	g.reset()
	g.lastTake = lt
	return b
}

func cmpBytes(a, b proto.NetCounts) int {
	x, y := a.BI+a.BO, b.BI+b.BO
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}
