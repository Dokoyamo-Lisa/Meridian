package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"meridian/internal/proto"
)

// The parts of a live report that change seldom - the ports in use, the port inventory and policy,
// certificates, ports other panels take, shares (proto.LiveSlow) - go to the home panel only when they
// changed, once that panel says it keeps them (ReportAck.Same), and all of them every sameFullEvery
// anyway. A report that is not delivered changes nothing: the next one is compared with what the panel
// last had. A panel that starts again answers with a new value, and gets everything with the next.
//
// A panel that also answers ReportAck.Lean (1.6.6) takes more: the parts in proto.LiveSlowLean and
// what the agent applied go the same way; each user's speed only where it is not the sum of their
// speeds per protocol (proto.LeanRates); and the network monitor's connections only while the panel
// asks for them (ReportAck.NetFlows). An older panel gets what it always got.

const sameFullEvery = 5 * time.Minute

type sameState struct {
	mu       sync.Mutex
	token    string            // the panel's answer to the last delivered report
	sent     map[string]string // part -> digest of what it last had
	full     time.Time         // when it last had everything
	lean     int               // what else it takes (ReportAck.Lean)
	netFlows bool              // it wants the network monitor's connections (ReportAck.NetFlows)
}

func digestJSON(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// sameApplied names Report.Applied among the digests.
const sameApplied = "applied"

// leave takes out of rep what the panel has already, and returns the digests of the parts and
// whether this report goes whole.
func (s *sameState) leave(rep *proto.Report) (map[string]string, bool) {
	s.mu.Lock()
	token, sent, at, lean := s.token, s.sent, s.full, s.lean
	s.mu.Unlock()
	full := token == "" || time.Since(at) >= sameFullEvery
	if full {
		sent = nil
	}
	lv := rep.Live
	if lv == nil {
		lv = &proto.Live{}
	}
	if lean < proto.LeanReports {
		return lv.LeaveSame(sent, digestJSON, proto.LiveSlow), full
	}
	now := lv.LeaveSame(sent, digestJSON, proto.LiveSlow, proto.LiveSlowLean)
	d := digestJSON(rep.Applied)
	now[sameApplied] = d
	if sent != nil && sent[sameApplied] == d {
		rep.Applied = nil // the panel has it in its database: a report without it changes nothing
	}
	lv.PackSame() // the names as bits
	// the panel adds up each user's speeds per protocol itself
	lv.Rates = proto.LeanRates(lv.Rates, lv.NodeRates)
	return now, full
}

// flows says whether the network monitor's connections go with the next report: always to an older
// panel, to a newer one while it asks for them.
func (s *sameState) flows() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lean < proto.LeanReports || s.netFlows
}

// delivered notes the panel's answer to a report that reached it.
func (s *sameState) delivered(ack proto.ReportAck, now map[string]string, full bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lean, s.netFlows = ack.Lean, ack.NetFlows
	if ack.Same == "" || ack.Same != s.token {
		// an older panel, one that started again, or one that had no copy: everything next time
		s.token, s.sent, s.full = ack.Same, nil, time.Time{}
		return
	}
	s.sent = now
	if full {
		s.full = time.Now()
	}
}
