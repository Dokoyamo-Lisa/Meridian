package panel

import (
	"encoding/json"
	"slices"

	"meridian/internal/proto"
)

// Whether a server's protections are in force: what the supervisor asked for, beside what the agent last
// saw on the host and when. An answer that is old, or that nobody gave, is never shown as if it were so.

type protection struct {
	Part  string `json:"part" doc:"ssh_ban, keys_only, stop_miners, harden, updates or port_policy"`
	State string `json:"state" doc:"on (in force when the agent last looked), off (asked for, not in force), waiting (not yet, for a good reason), stale (the last look is too old: the server is offline or its agent silent) or unknown (the agent does not say)"`
	Was   string `json:"was,omitempty" doc:"stale: what the last look found"`
	Why   string `json:"why" doc:"Why it is not on"`
	At    int64  `json:"at" doc:"When the agent last looked (0: never)"`
	Next  int64  `json:"next,omitempty" doc:"off: when the agent tries again to set it up, a day after it could not"`
}

// staleAfter is how old a look may be, by how often the agent takes one.
func staleAfter(part string) int64 {
	switch part {
	case "ssh_ban", "port_policy":
		return 10 * 60
	case "stop_miners":
		return 3 * scanEvery
	}
	return 40 * 60
}

// protections says how each protection asked for stands.
func (p *Panel) protections(s *Server) []protection {
	out := []protection{}
	if s.Guest {
		return out
	}
	want := s.Guard.parts()
	asked := map[string]bool{"ssh_ban": want.SSHBan, "keys_only": want.KeysOnly, "stop_miners": want.StopMiners, "harden": want.Harden,
		"updates": want.Updates, "port_policy": s.policyOn()}
	seen := map[string]proto.GuardCheck{}
	ls := p.live.get(s.ID)
	if ls != nil && ls.Live.Guard != nil {
		for _, c := range ls.Live.Guard.Checks {
			seen[c.Part] = c
		}
	}
	t := now()
	for _, part := range proto.GuardParts {
		if !asked[part] {
			continue
		}
		x := protection{Part: part, State: "unknown"}
		c, ok := seen[part]
		switch {
		case s.FirstSeenAt == 0:
			x.State, x.Why = "waiting", "the server's agent has not connected yet"
		case !s.caps().GuardMore:
			x.Why = "the agent does not check this: upgrade it to 1.7.5 or later"
		case !ok && !s.Online:
			x.Why = "the server is offline, and has not said since the panel started"
		case !ok:
			x.State, x.Why = "waiting", "the agent has not looked yet"
		default:
			x.State, x.Why, x.At = c.State, c.Why, c.At
			if c.State == "off" {
				x.Next = c.Next
			}
			if !s.Online || t-max(c.At, c.Next) > staleAfter(part) { // what rests until Next is not looked at before
				x.Next = 0
				x.Was, x.State = c.State, "stale"
				if x.Why == "" {
					x.Why = "the agent has not looked lately"
					if !s.Online {
						x.Why = "the server is offline"
					}
				}
			}
		}
		out = append(out, x)
	}
	return out
}

// sanitizeGuardLive bounds what an agent says about its protections.
func sanitizeGuardLive(lv *proto.Live) {
	g := lv.Guard
	if g == nil {
		return
	}
	g.KeysOnly, g.Harden, g.Updates = cleanNote(g.KeysOnly, 500), cleanNote(g.Harden, 500), cleanNote(g.Updates, 500)
	if len(g.Banned) > 50 {
		g.Banned = g.Banned[:50]
	}
	for i := range g.Banned {
		g.Banned[i].IP = truncate(g.Banned[i].IP, 64)
	}
	t := now()
	var checks []proto.GuardCheck
	for _, c := range g.Checks {
		if !slices.Contains(proto.GuardParts, c.Part) || len(checks) == len(proto.GuardParts) {
			continue
		}
		switch c.State {
		case "on", "off", "waiting":
		default:
			continue
		}
		c.Why = cleanNote(c.Why, 500)
		if c.At < 0 || c.At > t {
			c.At = t // the server's clock is ahead
		}
		if c.State == "on" || c.Next < 0 || c.Next > t+25*3600 { // a day, and a clock a little ahead
			c.Next = 0
		}
		checks = append(checks, c)
	}
	g.Checks = checks
}

// ---------------------------------------------------------------- how much a scan could see

// cleanCoverage bounds what an agent says its last scan covered.
func cleanCoverage(in []proto.Coverage, t int64) string {
	out := []proto.Coverage{}
	for _, c := range in {
		if c.Part = cleanName(c.Part, 24); c.Part == "" || len(out) == 16 {
			continue
		}
		c.Problem = cleanNote(c.Problem, 300)
		if c.At < 0 || c.At > t+300 {
			c.At = 0
		}
		out = append(out, c)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func readCoverage(raw string) []proto.Coverage {
	out := []proto.Coverage{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

// cleanEvidence bounds what an agent says about a process it found.
func cleanEvidence(e *proto.Evidence, t int64) {
	if e.At <= 0 || e.At > t+300 {
		e.At = t
	}
	if e.StartedAt < 0 || e.StartedAt > t+300 {
		e.StartedAt = 0
	}
	if e.EUID < -1 {
		e.EUID = -1
	}
	e.Exe, e.Unit, e.Box, e.Partial = cleanNote(e.Exe, 300), cleanName(e.Unit, 120), cleanName(e.Box, 64), cleanNote(e.Partial, 200)
	switch e.Origin {
	case "service", "container", "session":
	default:
		e.Origin = ""
	}
	if q := e.Parent; q != nil {
		q.Exe, q.Unit, q.Box = cleanNote(q.Exe, 300), cleanName(q.Unit, 120), cleanName(q.Box, 64)
	}
	bound := func(in []string, n int) []string {
		if len(in) > n {
			in = in[:n]
		}
		for i := range in {
			in[i] = cleanNote(in[i], 160)
		}
		return in
	}
	e.Listens, e.Signals = bound(e.Listens, 21), bound(e.Signals, 10)
}

func evidenceJSON(e *proto.Evidence) string {
	if e == nil {
		return ""
	}
	b, _ := json.Marshal(e)
	return string(b)
}

func readEvidence(raw string) *proto.Evidence {
	if raw == "" {
		return nil
	}
	e := &proto.Evidence{}
	if json.Unmarshal([]byte(raw), e) != nil {
		return nil
	}
	return e
}

// sameProcess: two looks at one process.
func sameProcess(a, b *proto.Evidence) bool {
	return a != nil && b != nil && a.PID == b.PID && a.Start == b.Start && a.Exe == b.Exe
}
