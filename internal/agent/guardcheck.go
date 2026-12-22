package agent

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"meridian/internal/agent/health"
	"meridian/internal/agent/nft"
	"meridian/internal/proto"
)

// Whether the protections are in force. What the panel asked for and what the agent did about it say
// nothing about the host an hour later: another program may have flushed the firewall, or changed SSH's
// settings. So the agent looks at the host itself and reports what it saw, and when.

// guardSeen is what the last looks at the host found.
type guardSeen struct {
	table   bool   // Rosélune's firewall table is in the kernel
	keys    string // "on", or why SSH does not take keys only ("": not looked at yet)
	keysAt  time.Time
	keyUsed bool // someone signed in with a key lately: until then SSH by keys only waits, and nothing is wrong
	harden  string
	hardAt  time.Time
	updates string
	updAt   time.Time
	again   map[string]time.Time // parts that could not be set up, and when each is tried again
	readAt  time.Time            // when the SSH server's messages were last read...
	readErr string               // ...and why they could not be
	scanAt  time.Time            // when the health check last looked at the programs...
	scanGap string               // ...and what kept it from seeing them all
	policy  bool                 // the port policy is on
	status  *proto.PolicyStatus
}

const tableGone = "Rosélune's firewall table is not there: another program removed it, or nftables is missing. The agent puts it back within a minute where it can"

// guardJudge says of each protection asked for whether it is in force.
func guardJudge(g *proto.Guard, s guardSeen, now time.Time) []proto.GuardCheck {
	var out []proto.GuardCheck
	add := func(part, state, why string, at time.Time) {
		c := proto.GuardCheck{Part: part, State: state, Why: why}
		if !at.IsZero() {
			c.At = at.Unix()
		}
		if next, failed := s.again[part]; failed && state != "on" {
			c.Next = next.Unix()
		}
		out = append(out, c)
	}
	said := func(part, msg string, at time.Time) {
		switch msg {
		case "on":
			add(part, "on", "", at)
		case "":
			add(part, "waiting", "it is being set up", at)
		default:
			add(part, "off", msg, at)
		}
	}
	if g == nil {
		g = &proto.Guard{}
	}
	if g.SSHBan {
		switch {
		case !s.table:
			add("ssh_ban", "off", tableGone, now)
		case s.readErr != "":
			add("ssh_ban", "off", s.readErr, now)
		case s.readAt.IsZero():
			add("ssh_ban", "waiting", "it is being set up", now)
		default:
			add("ssh_ban", "on", "", s.readAt)
		}
	}
	if g.KeysOnly {
		if s.keys != "on" && s.keys != "" && !s.keyUsed {
			add("keys_only", "waiting", s.keys, s.keysAt)
		} else {
			said("keys_only", s.keys, s.keysAt)
		}
	}
	if g.StopMiners {
		switch {
		case s.scanAt.IsZero():
			add("stop_miners", "waiting", "the first health scan has not run yet", now)
		case now.Sub(s.scanAt) > 3*health.ScanEvery:
			add("stop_miners", "off", "the health check has not run lately", s.scanAt)
		case s.scanGap != "":
			add("stop_miners", "off", s.scanGap, s.scanAt)
		default:
			add("stop_miners", "on", "", s.scanAt)
		}
	}
	if g.Harden {
		said("harden", s.harden, s.hardAt)
	}
	if g.Updates {
		said("updates", s.updates, s.updAt)
	}
	if s.policy {
		switch {
		case s.status == nil:
			add("port_policy", "waiting", "it is being set up", now)
		case !s.table:
			add("port_policy", "off", tableGone, now)
		case s.status.Error != "":
			add("port_policy", "off", s.status.Error, now)
		default:
			add("port_policy", "on", "", now)
		}
	}
	return out
}

// guardVerify looks at each protection asked for, once a minute.
func (a *Agent) guardVerify(now time.Time) {
	checks := a.guardLook(now)
	a.guard.mu.Lock()
	a.guard.checks = steady(a.guard.checks, checks)
	a.guard.mu.Unlock()
}

func (a *Agent) guardLook(now time.Time) []proto.GuardCheck {
	g := a.guard.on()
	a.mu.Lock()
	full := a.full
	a.mu.Unlock()
	var s guardSeen
	if full != nil && full.Policy != nil && (full.Policy.Until == 0 || now.Unix() < full.Policy.Until) {
		s.policy = true
		_, s.status = a.policyLive()
	}
	if g != nil && g.SSHBan || s.policy {
		s.table = nft.Present()
	}
	s.scanAt, s.scanGap = a.health.Looked()
	a.guard.mu.Lock()
	before := a.guard.before
	s.keys, s.keysAt, s.again = a.guard.keys, a.guard.keysAt, maps.Clone(a.guard.again)
	s.harden, s.hardAt, s.updates, s.updAt = a.guard.harden, a.guard.hardAt, a.guard.updates, a.guard.updAt
	s.readAt, s.readErr = a.guard.readAt, a.guard.readErr
	a.guard.mu.Unlock()
	s.keyUsed = a.health.KeyWorked(before)
	return guardJudge(g, s, now)
}

// lookTold is how old the time of a look may be before the panel hears of a newer one that found the same:
// a new minute alone is no reason to send all of it again.
const lookTold = 5 * 60

// steady keeps the time of the look before where nothing else changed.
func steady(was, is []proto.GuardCheck) []proto.GuardCheck {
	for i, c := range is {
		for _, w := range was {
			if w.Part == c.Part && w.State == c.State && w.Why == c.Why && w.Next == c.Next && c.At >= w.At && c.At-w.At < lookTold {
				is[i].At = w.At
			}
		}
	}
	return is
}

// checkNow looks at everything at once, on the supervisor's request: what could not be set up is tried again
// without waiting for its day, and the health check runs. It says what is in force.
func (a *Agent) checkNow(ctx context.Context) string {
	a.guard.mu.Lock()
	a.guard.again, a.guard.failed = nil, nil
	a.guard.mu.Unlock()
	a.guardKeys(ctx, a.guard.on(), time.Now(), true)
	a.guardMore(ctx)
	a.guardVerify(time.Now()) // the health check tells of what is not in force
	a.health.ScanNow(ctx)
	checks := a.guardLook(time.Now())
	a.guard.mu.Lock()
	a.guard.checks = checks
	a.guard.mu.Unlock()
	return checkedNow(checks)
}

// checkedNow words what a check found.
func checkedNow(checks []proto.GuardCheck) string {
	if len(checks) == 0 {
		return "checked now: the health check ran; no protections are turned on"
	}
	good := 0
	var not []string
	for _, c := range checks {
		if c.State == "on" {
			good++
			continue
		}
		not = append(not, strings.ReplaceAll(c.Part, "_", " ")+" ("+c.Why+")")
	}
	msg := fmt.Sprintf("checked now: %d of %d protections in force", good, len(checks))
	if len(not) > 0 {
		msg += "; not yet: " + strings.Join(not, ", ")
	}
	return msg
}

// guardChecks is what the last look found, for the health check: it tells of what is not in force.
func (a *Agent) guardChecks() []proto.GuardCheck {
	a.guard.mu.Lock()
	defer a.guard.mu.Unlock()
	return a.guard.checks
}
