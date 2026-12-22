package agent

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
)

// TestGuardBans: an address that fails guardFails times within guardWindow is blocked for guardBan -
// for a day after guardStrikes blocks - each connection counted once; private and trusted addresses
// never; nothing at all while the security mode's SSH watch is off; blocks end when they are over.
func TestGuardBans(t *testing.T) {
	var g guardian
	t0 := time.Unix(1_800_000_000, 0)
	attacker, friend := netip.MustParseAddr("198.51.100.66"), netip.MustParseAddr("203.0.113.9")
	spared := func(a netip.Addr) bool { return a == friend || a.IsPrivate() }
	fails := func(a netip.Addr, n, from int, at time.Time) []guardFail {
		var out []guardFail
		for i := 0; i < n; i++ {
			out = append(out, guardFail{addr: a, conn: a.String() + ":" + string(rune('a'+from+i)), at: at})
		}
		return out
	}
	if got := g.count(fails(attacker, 9, 0, t0), t0, spared); got != nil {
		t.Fatalf("blocked %v while the security mode is off", got)
	}
	g.set(&proto.Guard{SSHBan: true})
	if got := g.count(fails(attacker, guardFails-1, 0, t0), t0, spared); len(got) != 0 {
		t.Fatalf("blocked after %d failures: %v", guardFails-1, got)
	}
	// the same connections again (a failure takes up to three lines) count nothing
	if got := g.count(fails(attacker, guardFails-1, 0, t0), t0, spared); len(got) != 0 {
		t.Fatalf("connections counted twice: %v", got)
	}
	if got := g.count(fails(attacker, 1, 10, t0.Add(time.Minute)), t0.Add(time.Minute), spared); len(got) != 1 || got[0] != attacker.String() {
		t.Fatalf("not blocked after %d failures: %v", guardFails, got)
	}
	if b := g.status().Banned; len(b) != 1 || b[0].Until != t0.Add(time.Minute+guardBan).Unix() {
		t.Errorf("block: %+v", b)
	}
	for _, a := range []netip.Addr{friend, netip.MustParseAddr("10.0.0.7")} {
		if got := g.count(fails(a, 20, 30, t0), t0, spared); len(got) != 0 {
			t.Errorf("blocked %s: %v", a, got)
		}
	}
	// failures spread wider than the window do not add up
	slow := netip.MustParseAddr("192.0.2.77")
	for i := 0; i < guardFails+2; i++ {
		at := t0.Add(time.Duration(i) * (guardWindow / 2))
		if got := g.count(fails(slow, 1, 40+i, at), at, spared); len(got) != 0 {
			t.Fatalf("blocked failures %s apart: %v", guardWindow/2, got)
		}
	}
	// the block ends; after guardStrikes blocks in a day, the next is for a day
	if gone := g.expire(t0.Add(time.Minute + guardBan)); len(gone) != 1 {
		t.Fatalf("the block did not end: %v", gone)
	}
	at := t0.Add(2 * guardBan)
	for k := 1; k < guardStrikes-1; k++ { // the first block was one of them
		g.count(fails(attacker, guardFails, 100+k*10, at), at, spared)
		at = at.Add(guardBan + time.Minute)
		g.expire(at)
	}
	b := g.status().Banned
	if len(b) != 0 {
		t.Fatalf("still blocked: %+v", b)
	}
	g.count(fails(attacker, guardFails, 200, at), at, spared)
	if b = g.status().Banned; len(b) != 1 || time.Unix(b[0].Until, 0).Sub(at) != guardLong {
		t.Errorf("after %d blocks in a day: %+v", guardStrikes, b)
	}
	// off: no blocks are kept
	g.set(&proto.Guard{KeysOnly: true})
	if len(g.banned()) != 0 {
		t.Errorf("blocks kept with the SSH watch off: %v", g.banned())
	}
	if g.status().KeysOnly != "" || g.status() == nil {
		t.Errorf("status: %+v", g.status())
	}
	g.set(nil)
	if g.status() != nil {
		t.Error("a status while the security mode is off")
	}
}

// TestGuardLines: the SSH server's failed sign-ins, whatever their wording, each with its address and
// connection.
func TestGuardLines(t *testing.T) {
	lines := []string{
		"1791800000.000000 host sshd[123]: Failed password for root from 198.51.100.66 port 51234 ssh2",
		"1791800000.000000 host sshd[123]: Failed password for invalid user admin from 198.51.100.66 port 51235 ssh2",
		"1791800000.000000 host sshd[124]: Invalid user test from 2001:db8::66 port 40000",
		"1791800000.000000 host sshd[125]: Connection closed by authenticating user root 203.0.113.5 port 2222 [preauth]",
		"1791800000.000000 host sshd[126]: Accepted publickey for root from 203.0.113.9 port 50000 ssh2: ED25519 SHA256:x",
	}
	got := guardFails2(lines, time.Unix(1_800_000_000, 0))
	want := []string{"198.51.100.66:51234", "198.51.100.66:51235", "2001:db8::66:40000", "203.0.113.5:2222"}
	if len(got) != len(want) {
		t.Fatalf("found %d failures: %+v", len(got), got)
	}
	for i, f := range got {
		if f.conn != want[i] {
			t.Errorf("failure %d: %s, want %s", i, f.conn, want[i])
		}
	}
}

// TestGuardStopsMiners: only a miner with a process to stop, only while that part of the security mode
// is on, and never one the supervisor marked expected; a failure is told once.
func TestGuardStopsMiners(t *testing.T) {
	var g guardian
	fix := &proto.Fix{Kind: proto.FixStopProcess, PID: 500, Start: 9, Path: "/opt/x/xmrig"}
	miner := proto.Finding{Key: "miner:xmrig", Kind: proto.FindMiner, Fix: fix}
	if g.stops(miner) {
		t.Error("stopped while the security mode is off")
	}
	g.set(&proto.Guard{SSHBan: true})
	if g.stops(miner) {
		t.Error("stopped while that part is off")
	}
	g.set(&proto.Guard{StopMiners: true, Expected: []string{"miner:other"}})
	if !g.stops(miner) {
		t.Error("a miner is not stopped")
	}
	for _, f := range []proto.Finding{{Key: "pool:mytool", Kind: proto.FindMiner, Fix: fix}, {Key: "cpu:ffmpeg", Kind: proto.FindCPU, Fix: fix},
		{Key: "miner:xmrig", Kind: proto.FindMiner}} {
		if g.stops(f) {
			t.Errorf("stopped: %+v", f)
		}
	}
	for _, k := range []string{"miner:xmrig", "pool:xmrig"} {
		if !g.set(&proto.Guard{StopMiners: true, Expected: []string{k}}) {
			t.Error("a changed list of expected miners is no change")
		}
		if g.stops(miner) {
			t.Errorf("stopped although %s is expected", k)
		}
	}
	at := time.Unix(1_800_000_000, 0)
	if g.failedLately(miner, at) || !g.failedFor(miner, "busy", at) || g.failedFor(miner, "busy", at) || !g.failedFor(miner, "other", at) {
		t.Error("a failure is told once, and again when the reason changes")
	}
	anew := miner
	anew.Fix = &proto.Fix{Kind: proto.FixStopProcess, PID: fix.PID + 1, Start: fix.Start}
	if !g.failedLately(miner, at.Add(23*time.Hour)) || g.failedLately(miner, at.Add(24*time.Hour)) || g.failedLately(anew, at) {
		t.Error("what could not be stopped is tried again a day later, another process at once")
	}
}

// TestGuardJudge: a protection is in force when the host shows it, and not because it was asked for.
func TestGuardJudge(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	all := &proto.Guard{SSHBan: true, KeysOnly: true, StopMiners: true, Harden: true, Updates: true}
	good := guardSeen{table: true, keys: "on", keysAt: ago(time.Minute), keyUsed: true, harden: "on", hardAt: ago(time.Minute), updates: "on", updAt: ago(time.Minute),
		readAt: now, scanAt: ago(time.Minute), policy: true, status: &proto.PolicyStatus{}}
	for name, c := range map[string]struct {
		change func(*guardSeen)
		want   string // the parts that are not "on"
	}{
		"all in force":              {func(*guardSeen) {}, ""},
		"nothing looked at yet":     {func(s *guardSeen) { *s = guardSeen{table: true, policy: true} }, "ssh_ban:waiting keys_only:waiting stop_miners:waiting harden:waiting updates:waiting port_policy:waiting"},
		"the table was flushed":     {func(s *guardSeen) { s.table = false }, "ssh_ban:off port_policy:off"},
		"SSH's messages unreadable": {func(s *guardSeen) { s.readErr = "no log" }, "ssh_ban:off"},
		"nobody used a key yet":     {func(s *guardSeen) { s.keys, s.keyUsed = "sign in with a key first", false }, "keys_only:waiting"},
		"SSH changed behind us":     {func(s *guardSeen) { s.keys = "another file allows passwords" }, "keys_only:off"},
		"no scan for an hour":       {func(s *guardSeen) { s.scanAt = ago(time.Hour) }, "stop_miners:off"},
		"programs hidden from us":   {func(s *guardSeen) { s.scanGap = "may not look into 3 programs" }, "stop_miners:off"},
		"the kernel refused":        {func(s *guardSeen) { s.harden = "the kernel did not take net/ipv4/x" }, "harden:off"},
		"the policy failed":         {func(s *guardSeen) { s.status = &proto.PolicyStatus{Error: "nft said no"} }, "port_policy:off"},
	} {
		s := good
		c.change(&s)
		var got []string
		checks := guardJudge(all, s, now)
		for _, x := range checks {
			if x.State != "on" {
				got = append(got, x.Part+":"+x.State)
				if x.Why == "" {
					t.Errorf("%s: %s does not say why", name, x.Part)
				}
			}
		}
		if len(checks) != len(proto.GuardParts) || strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %q", name, got, c.want)
		}
	}
	if c := guardJudge(nil, guardSeen{}, now); len(c) != 0 {
		t.Errorf("nothing asked for, yet judged: %+v", c)
	}
}

// TestGuardAgain: what could not be set up is left alone for a day - unless its part is turned on anew, or a
// key signed in where only that was missing - and the panel hears when it is tried again.
func TestGuardAgain(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	g := &guardian{}
	on := func(trusted ...string) *proto.Guard {
		return &proto.Guard{SSHBan: true, KeysOnly: true, Harden: true, Updates: true, Trusted: trusted}
	}
	g.set(on())
	if !g.keysDue(true, true, false, now) || !g.takes("updates", true, now) {
		t.Fatal("not tried at first")
	}
	g.mu.Lock()
	g.tried("keys_only", "sign in with a key first", now)
	g.tried("updates", "the package system is locked", now)
	g.tried("harden", "on", now)
	g.mu.Unlock()
	hour := now.Add(time.Hour)
	if g.keysDue(true, false, false, hour) || g.takes("updates", true, hour) {
		t.Error("tried again within a day")
	}
	if !g.takes("harden", true, hour) {
		t.Error("what is in force is no longer looked at")
	}
	g.set(on("203.0.113.9")) // the trusted addresses changed: nothing about what failed
	if g.keysDue(true, true, false, hour) || g.takes("updates", true, hour) {
		t.Error("tried again because something else changed")
	}
	checks := guardJudge(on(), guardSeen{table: true, readAt: now, keys: "sign in with a key first", keysAt: now, harden: "on", hardAt: hour,
		updates: "the package system is locked", updAt: now, again: g.again}, hour)
	for _, c := range checks {
		if want := map[string]int64{"updates": now.Add(24 * time.Hour).Unix(), "keys_only": now.Add(24 * time.Hour).Unix()}[c.Part]; c.Next != want {
			t.Errorf("%s: next %d, want %d", c.Part, c.Next, want)
		}
	}
	if !g.keysDue(true, false, true, hour) {
		t.Error("a key signed in, and SSH still waits")
	}
	if g.keysDue(true, false, true, hour.Add(time.Minute)) {
		t.Error("tried over and over once a key had signed in")
	}
	off := on()
	off.Updates = false
	g.set(off)
	g.set(on())
	if !g.takes("updates", true, hour) {
		t.Error("turned on anew, and not tried")
	}
	if day := now.Add(24 * time.Hour); !g.keysDue(true, false, true, day) {
		t.Error("not tried again after a day")
	}
}

// TestSteady: a look that found the same is not news by its time alone; one that found something else is.
func TestSteady(t *testing.T) {
	was := []proto.GuardCheck{{Part: "ssh_ban", State: "on", At: 1000}}
	for _, c := range []struct {
		is   proto.GuardCheck
		want int64
	}{{proto.GuardCheck{Part: "ssh_ban", State: "on", At: 1060}, 1000}, {proto.GuardCheck{Part: "ssh_ban", State: "on", At: 1300}, 1300},
		{proto.GuardCheck{Part: "ssh_ban", State: "off", Why: "gone", At: 1060}, 1060}, {proto.GuardCheck{Part: "harden", State: "on", At: 1060}, 1060}} {
		if got := steady(was, []proto.GuardCheck{c.is}); got[0].At != c.want {
			t.Errorf("%+v: at %d, want %d", c.is, got[0].At, c.want)
		}
	}
	if got := checkedNow([]proto.GuardCheck{{Part: "ssh_ban", State: "on"}, {Part: "updates", State: "off", Why: "locked"}}); got != "checked now: 1 of 2 protections in force; not yet: updates (locked)" {
		t.Errorf("in words: %q", got)
	}
}
