package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"meridian/internal/proto"
)

// The parts of a live report that change seldom - the ports in use, the port inventory and policy,
// certificates, ports other panels take, shares (proto.LiveSlow) - go to the home panel only when they
// changed, once that panel says it keeps them (ReportAck.Same), and all of them every sameFullEvery
// anyway. A report that is not delivered changes nothing: the next one is compared with what the panel
// last had. A panel that starts again answers with a new value, and gets everything with the next.

const sameFullEvery = 5 * time.Minute

type sameState struct {
	token string            // the panel's answer to the last delivered report
	sent  map[string]string // part -> digest of what it last had
	full  time.Time         // when it last had everything
}

func digestJSON(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// leave takes out of live what the panel has already, and returns the digests of the parts and
// whether this report goes whole.
func (s *sameState) leave(live *proto.Live) (map[string]string, bool) {
	full := s.token == "" || time.Since(s.full) >= sameFullEvery
	sent := s.sent
	if full {
		sent = nil
	}
	return live.LeaveSame(sent, digestJSON), full
}

// delivered notes the panel's answer to a report that reached it.
func (s *sameState) delivered(token string, now map[string]string, full bool) {
	if token == "" || token != s.token {
		// an older panel, one that started again, or one that had no copy: everything next time
		s.token, s.sent, s.full = token, nil, time.Time{}
		return
	}
	s.sent = now
	if full {
		s.full = time.Now()
	}
}
