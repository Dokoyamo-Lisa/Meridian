package agent

import "meridian/internal/proto"

// The connection log (Batch.IPs) keeps, per user, address and day, when a device was first and last
// seen and how many connections it opened; the panel keeps the earliest first and the latest last of
// what it is sent. A device that stays online is in every report's list of who is online (Live.Online,
// which the panel's pages show) - the log needs it far less often: an address that opened no new
// connection (Conns 0: it is only online) goes when it is new and at most once a presenceEvery after,
// and once more with the last time it was seen when it is no longer online. So the log says what it
// said before - first seen and connections exactly, last seen exactly once the device left and to
// the minute while it stays - and the panel writes each such address once a minute, not with every
// report.

const presenceEvery = 60 // seconds

type presenceKey struct {
	sub, node int64
	ip        string
}

type presenceSeen struct {
	sentAt  int64 // when it last went (Unix seconds)
	sentTo  int64 // the last time that said
	first   int64 // the earliest first seen since (0: none)
	last    int64 // the latest last seen since
	present bool  // online in this round
}

type presenceLog struct {
	m map[presenceKey]*presenceSeen
}

// thin takes a report's connection log entries and gives back what goes: entries with connections
// as they are, an address only online when it is new, due again or gone.
func (p *presenceLog) thin(ips []proto.IPSeen, now int64) []proto.IPSeen {
	if p.m == nil {
		p.m = map[presenceKey]*presenceSeen{}
	}
	for _, s := range p.m {
		s.present = false
	}
	out := ips[:0:0]
	for _, x := range ips {
		k := presenceKey{x.Sub, x.Node, x.IP}
		s := p.m[k]
		if s == nil {
			s = &presenceSeen{}
			p.m[k] = s
		}
		s.present = true
		if x.Conns > 0 || s.sentAt == 0 || now-s.sentAt >= presenceEvery {
			if s.first > 0 {
				x.First = min(x.First, s.first)
			}
			x.Last = max(x.Last, s.last)
			s.sentAt, s.sentTo, s.first, s.last = now, max(x.Last, s.sentTo), 0, 0
			out = append(out, x)
			continue
		}
		if s.first == 0 || (x.First > 0 && x.First < s.first) {
			s.first = x.First
		}
		s.last = max(s.last, x.Last)
	}
	// addresses no longer online: what was seen of them since they last went
	for k, s := range p.m {
		if s.present {
			continue
		}
		if s.last > s.sentTo {
			first := s.first
			if first == 0 {
				first = s.last
			}
			out = append(out, proto.IPSeen{Sub: k.sub, Node: k.node, IP: k.ip, First: first, Last: s.last})
		}
		delete(p.m, k)
	}
	return out
}
