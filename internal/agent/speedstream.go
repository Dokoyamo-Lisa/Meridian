package agent

import (
	"context"
	"log/slog"
	"sync"
	"syscall"
	"time"

	"meridian/internal/agent/nft"
	"meridian/internal/agent/sys"
	"meridian/internal/proto"
)

// The live speeds' own channel (proto.SpeedPath). While someone watches the speeds, the panel's answer
// to a report says how often it wants them (ReportAck.StreamMS), and this loop sends them - only them:
// it reads the byte counters, works out the speeds and sends a small message. It takes nothing from
// the counters and writes nothing to disk, so the reports - their pace, what they count, how they are
// kept - are exactly what they are with nobody watching. When the panel says nobody watches any more, or
// has not answered for streamFor, it stops.
//
// What this costs the server is measured, and the pace gives way: the channel may take streamShare of
// one processor core at most, whatever the pace the panel asks for.

const (
	streamFor   = 15 * time.Second
	streamMin   = 250 * time.Millisecond
	streamMax   = 5 * time.Second
	streamShare = 0.05
)

type speedStream struct {
	mu     sync.Mutex
	every  time.Duration
	until  time.Time
	online []proto.OnlineUser // the home panel's users as the last report had them: whose addresses count
	wake   chan struct{}
}

// ask takes what the panel's answer says of the channel: how often, 0 = nobody watches.
func (s *speedStream) ask(ms int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ms <= 0 {
		s.every, s.until = 0, time.Time{}
		return
	}
	s.every = min(max(time.Duration(ms)*time.Millisecond, streamMin), streamMax)
	s.until = time.Now().Add(streamFor)
	select {
	case s.waker() <- struct{}{}:
	default:
	}
}

// waker is the channel that wakes the loop (under mu).
func (s *speedStream) waker() chan struct{} {
	if s.wake == nil {
		s.wake = make(chan struct{}, 1)
	}
	return s.wake
}

// pace is how often the speeds go now; 0: not at all.
func (s *speedStream) pace() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().After(s.until) {
		return 0
	}
	return s.every
}

func (s *speedStream) setOnline(list []proto.OnlineUser) {
	s.mu.Lock()
	s.online = list
	s.mu.Unlock()
}

func (s *speedStream) onlineNow() []proto.OnlineUser {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.online
}

// streamLoop sends the speeds while they are wanted.
func (a *Agent) streamLoop(ctx context.Context) {
	a.stream.mu.Lock()
	wake := a.stream.waker()
	a.stream.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		}
		if a.stream.pace() > 0 {
			a.streamSpeeds(ctx)
		}
	}
}

// streamSpeeds runs one live view: from the first watcher to the last.
func (a *Agent) streamSpeeds(ctx context.Context) {
	var m speedMeter
	var cost time.Duration
	host := &sys.Sampler{}
	host.Net()
	warned := false
	for {
		every := a.stream.pace()
		if every == 0 {
			return
		}
		was, at := cpuTime(), time.Now()
		totals, ips := a.speedTotals(ctx)
		if now := m.add(at, totals, ips, a.stream.onlineNow()); now != nil {
			now.RX, now.TX = host.Net()
			sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			ack, err := a.client.Speeds(sctx, now)
			cancel()
			switch {
			case err == nil:
				a.stream.ask(ack.MS)
			case !warned && ctx.Err() == nil:
				warned = true // once a view: the reports say it when the panel cannot be reached
				slog.Warn("live speeds not delivered", "err", err)
			}
		}
		cost = averageCost(cost, cpuTime()-was)
		t := time.NewTimer(max(streamPace(every, cost)-time.Since(at), 50*time.Millisecond))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func averageCost(avg, d time.Duration) time.Duration {
	if avg == 0 {
		return d
	}
	return avg + (d-avg)/8
}

// streamPace is the time between two messages: what was asked for, or longer where that would cost
// the server more than streamShare.
func streamPace(asked, cost time.Duration) time.Duration {
	return min(max(asked, time.Duration(float64(cost)/streamShare)), streamMax)
}

// cpuTime is the processor time of this process and the programs it ran. What else the agent does
// in the meantime counts too: the measure errs on the side of going slower.
func cpuTime() time.Duration {
	var sum time.Duration
	for _, who := range []int{syscall.RUSAGE_SELF, syscall.RUSAGE_CHILDREN} {
		var u syscall.Rusage
		if syscall.Getrusage(who, &u) == nil {
			sum += time.Duration(u.Utime.Nano() + u.Stime.Nano())
		}
	}
	return sum
}

// speedTotals reads what the home panel's users (sub, node) and their addresses have carried so far.
func (a *Agent) speedTotals(ctx context.Context) (map[[2]int64][2]int64, map[string][2]int64) {
	out := map[[2]int64][2]int64{}
	add := func(sub, node int64, v [2]int64) {
		if slot, _ := slotOf(sub); slot > 0 || sub <= 0 {
			return // another panel's user, or a proxy pass
		}
		had := out[[2]int64{sub, node}]
		out[[2]int64{sub, node}] = [2]int64{had[0] + v[0], had[1] + v[1]}
	}
	if !runtimeOK() {
		return out, nil
	}
	xctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	xt, ok := a.xray.Totals(xctx)
	if !ok {
		return nil, nil // Xray is busy: a reading without it would look like everyone stopping
	}
	for k, v := range xt {
		add(k[0], k[1], v)
	}
	for k, v := range a.hy.Totals() {
		add(k[0], k[1], v)
	}
	for k, v := range a.wg.Totals() {
		add(k[0], k[1], v)
	}
	for k, v := range a.nft.SoloTotals() {
		add(k[1], k[0], v)
	}
	return out, nft.IPTotals()
}

// speedMeter turns readings of the counters into speeds, over the same window as the reports'
// (rateWindow): what was carried between readings, five seconds of it.
type speedMeter struct {
	at     time.Time
	totals map[[2]int64][2]int64
	ips    map[string][2]int64
	win    rateWindow
}

// grown is how much a counter grew; one that is smaller than before started over and says nothing.
func grown(now, was [2]int64) [2]int64 {
	if now[0] < was[0] || now[1] < was[1] {
		return [2]int64{}
	}
	return [2]int64{now[0] - was[0], now[1] - was[1]}
}

// add takes a reading and returns the speeds now; nil while there is nothing to compare it with.
func (m *speedMeter) add(at time.Time, totals map[[2]int64][2]int64, ips map[string][2]int64, online []proto.OnlineUser) *proto.SpeedNow {
	if totals == nil {
		return nil
	}
	first := m.at.IsZero()
	secs := at.Sub(m.at).Seconds()
	var traffic []proto.UserTraffic
	bytes := map[string][2]int64{}
	if !first {
		for k, v := range totals {
			if d := grown(v, m.totals[k]); d != [2]int64{} {
				traffic = append(traffic, proto.UserTraffic{Sub: k[0], Node: k[1], Up: d[0], Down: d[1]})
			}
		}
		for ip, v := range ips {
			if d := grown(v, m.ips[ip]); d != [2]int64{} {
				bytes[ip] = d
			}
		}
	}
	m.at, m.totals, m.ips = at, totals, ips
	if first {
		return nil
	}
	t, b, span := m.win.add(secs, traffic, bytes)
	nodes := nodeRates(t, span)
	return &proto.SpeedNow{NodeRates: nodes, IPRates: ipRates(b, online, span)}
}
