package netmon

import (
	"errors"
	"io"
	"net/netip"
	"time"
)

// ImportResult is what a PCAP file held.
type ImportResult struct {
	Table   *Table
	Packets int // packets read
	Skipped int // packets of kinds the monitor does not read (not IP or ARP)
	From    time.Time
	To      time.Time
	Cut     bool // the file had more packets than were read
}

// Import reads a PCAP file into a new Table, at most maxPackets packets (0: no limit). local holds
// the addresses of the machine the capture was made on; without them a packet's direction is guessed:
// a private address going to a public one goes out, and otherwise the side with the higher port is the
// one that connected.
func Import(r io.Reader, local *Set, maxPackets int) (*ImportResult, error) {
	pr, err := NewPcapReader(r)
	if err != nil {
		return nil, err
	}
	t := NewTable()
	t.Max = 200_000
	t.Idle = 100 * 365 * 24 * time.Hour // a file's connections are all kept
	res := &ImportResult{Table: t}
	for {
		ts, data, wire, err := pr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if maxPackets > 0 && res.Packets >= maxPackets {
			res.Cut = true
			break
		}
		res.Packets++
		p, ok := pr.Parse(data, wire)
		if !ok {
			res.Skipped++
			continue
		}
		d, known := pr.SLLDir(data)
		if !known {
			d = GuessDir(p, local)
		}
		if res.From.IsZero() || ts.Before(res.From) {
			res.From = ts
		}
		if ts.After(res.To) {
			res.To = ts
		}
		t.Add(p, d, ts)
	}
	return res, nil
}

// GuessDir decides which way a packet went when nothing recorded it.
func GuessDir(p Packet, local *Set) Dir {
	if local != nil {
		switch {
		case local.Contains(p.Src):
			return Out
		case local.Contains(p.Dst):
			return In
		}
	}
	ss, ds := ScopeOf(p.Src), ScopeOf(p.Dst)
	switch {
	case ss == ScopeLocal && ds == ScopePublic:
		return Out
	case ss == ScopePublic && ds == ScopeLocal:
		return In
	case ds == ScopeMulticast:
		return Out
	}
	if HasPorts(p.Proto) && p.SPort != p.DPort {
		if p.SPort > p.DPort { // the client's port is usually the higher one
			return Out
		}
		return In
	}
	if p.Src.Less(p.Dst) {
		return Out
	}
	return In
}

// LocalSet makes a Set of single addresses (a host's own).
func LocalSet(addrs []netip.Addr) *Set {
	ps := make([]netip.Prefix, 0, len(addrs))
	for _, a := range addrs {
		a = a.Unmap()
		ps = append(ps, netip.PrefixFrom(a, a.BitLen()))
	}
	return NewSet(ps)
}
