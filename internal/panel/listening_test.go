package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestListening: what listens, what the host lets through and what was seen from outside stay apart; a
// management port that opens to the world is told once, decided once, and gone when it closes.
func TestListening(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	add := func(name, ip string) int64 {
		return id(b.must("POST", "/api/servers", map[string]any{"name": name, "address": ip}, 201)["server"].(map[string]any)["id"])
	}
	sid, other := add("Tokyo", "198.51.100.10"), add("Osaka", "198.51.100.11")
	caps := proto.Caps{Systemd: true, Nftables: true, Guard: true, GuardMore: true, PortPolicy: true}
	helloCaps(t, h, sid, "198.51.100.10", caps)
	helloCaps(t, h, other, "198.51.100.11", proto.Caps{Systemd: true, Guard: true})
	report := func(server int64, rep *proto.Report) {
		t.Helper()
		srv, _ := h.p.serverByID(ctx, server)
		rep.Instance = "i"
		if _, err := h.p.ingest(ctx, srv, rep); err != nil {
			t.Fatal(err)
		}
	}
	inv := &proto.Inventory{At: now(), RulesAt: now(), Ports: []proto.InvPort{
		{Proto: "tcp", Port: 22, Bind: "0.0.0.0", Binds: []string{"0.0.0.0", "::"}, Program: "sshd", Path: "/usr/sbin/sshd", Unit: "ssh.service", Origin: "service", Rules: "open", Active: true},
		{Proto: "tcp", Port: 443, Bind: "0.0.0.0", Program: "xray", Rules: "open", Active: true},
		{Proto: "tcp", Port: 5432, Bind: "127.0.0.1", Binds: []string{"127.0.0.1"}, Program: "postgres", Rules: "everything", Active: true},
		{Proto: "udp", Port: 443, Bind: "0.0.0.0", Program: "hysteria", Active: true}},
		Published: []proto.InvPort{{Proto: "tcp", Port: 8088, Bind: "0.0.0.0", To: "172.17.0.2:80", Program: "httpd", Box: "3f2a9c0de1b2", Origin: "container", Active: true}}}
	live := func() *proto.Live { x := *inv; x.At = now(); return &proto.Live{Inventory: &x} }
	report(sid, &proto.Report{Live: live()})
	path := fmt.Sprintf("/api/servers/%d/listening", sid)
	outside := func() map[string]string {
		out := map[string]string{}
		for _, x := range b.must("GET", path, nil, 200)["ports"].([]any) {
			m := x.(map[string]any)
			out[fmt.Sprintf("%v:%v", m["proto"], m["port"])] = m["outside"].(string)
		}
		return out
	}
	if got := fmt.Sprint(outside()); got != "map[tcp:22:unverified tcp:443:unverified tcp:5432:local tcp:8088:unverified udp:443:udp]" {
		t.Errorf("before anybody looked: %s", got)
	}

	// the panel looks: only public addresses and TCP ports others could reach
	state := map[int]string{22: proto.ReachSilent, 443: proto.ReachOpen, 8088: proto.ReachRefused}
	looks := make(chan string, 4)
	was := reachCheck
	defer func() { reachCheck = was }()
	reachCheck = func(_ context.Context, addrs []netip.Addr, ports []int) (out []proto.PortSeen) {
		looks <- fmt.Sprint(addrs, ports)
		for _, p := range ports {
			out = append(out, proto.PortSeen{Addr: addrs[0].String(), Port: p, State: state[p], MS: 9})
		}
		return out
	}
	look := func() {
		t.Helper()
		h.p.reachAt.Delete(sid)
		if _, err := h.p.db.Exec1(`UPDATE port_reach SET at = at - ?`, reachEvery+1); err != nil {
			t.Fatal(err)
		}
		h.p.reachJob(ctx)
		select {
		case got := <-looks:
			if got != "[198.51.100.10] [22 443 8088]" {
				t.Errorf("tried %s", got)
			}
		default:
			t.Error("the panel did not look")
		}
	}
	if _, err := h.p.db.Exec1(`UPDATE servers SET online = 1 WHERE id IN (?, ?)`, sid, other); err != nil {
		t.Fatal(err)
	}
	look()
	if got := outside(); got["tcp:22"] != "closed" || got["tcp:443"] != "open" || got["tcp:8088"] != "closed" {
		t.Errorf("seen from outside: %v", got)
	}
	h.p.reachJob(ctx)
	if len(looks) != 0 {
		t.Error("looked again at once, with nothing changed")
	}

	risks := func() map[string]*riskView {
		srv, _ := h.p.serverByID(ctx, sid)
		h.p.ingestHealth(ctx, srv, &proto.Health{ID: "a", BaselineAt: now() - 600, ScannedAt: now()})
		list, err := h.p.risks(ctx, riskFilter{server: sid, limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]*riskView{}
		for _, v := range list {
			out[v.Key] = v
		}
		return out
	}
	told := func() (n int) {
		_ = h.p.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'risk_high'`).Scan(&n)
		return n
	}
	state[22] = proto.ReachOpen // open once after one closed look: that look may have met a network in trouble
	look()
	if r := risks(); len(r) != 0 {
		t.Errorf("told after one closed look: %v", r)
	}
	state[22] = proto.ReachSilent
	look()
	look()
	state[22], state[8088] = proto.ReachOpen, proto.ReachOpen // 8088 manages nothing
	look()
	r := risks()
	if v := r["port-reach:tcp:22"]; len(r) != 1 || v == nil || !v.Active || v.Severity != proto.SevHigh || v.Watch != "ports" {
		t.Fatalf("SSH opened to the world: %v", r)
	}
	risks()
	if told() != 1 {
		t.Errorf("told %d times", told())
	}
	b.must("POST", fmt.Sprintf("/api/risks/%d/decide", r["port-reach:tcp:22"].ID), map[string]any{"decision": "expected"}, 200)
	state[22] = proto.ReachUnknown // a look that could not be made changes nothing
	look()
	if v := risks()["port-reach:tcp:22"]; !v.Active || v.Status != "expected" {
		t.Errorf("after a look that failed: %+v", v)
	}
	state[22] = proto.ReachSilent
	look()
	if v := risks()["port-reach:tcp:22"]; v.Active {
		t.Error("closed again, still held against it")
	}

	// from another server: an old agent cannot, a new one can, and only what was asked is taken
	check := func(from int64, want int) string {
		return fmt.Sprint(b.must("POST", path+"/check", map[string]any{"from": from}, want)["error"])
	}
	h.p.reaching.Delete(sid)
	if e := check(other, 409); !strings.Contains(e, "1.7.5") {
		t.Errorf("an older agent: %s", e)
	}
	check(sid, 400)
	helloCaps(t, h, other, "198.51.100.11", caps)
	check(other, 202)
	check(other, 409) // already at it
	var aid int64
	var raw string
	if err := h.p.db.QueryRow(`SELECT id, args FROM actions WHERE server_id = ? AND kind = ?`, other, proto.ActionCheckPorts).Scan(&aid, &raw); err != nil {
		t.Fatal(err)
	}
	var req proto.PortCheck
	if json.Unmarshal([]byte(raw), &req) != nil || fmt.Sprint(req.Addrs, req.Ports) != "[198.51.100.10] [22 443 8088]" || req.For != sid {
		t.Errorf("asked: %s", raw)
	}
	out, _ := json.Marshal(proto.PortCheckResult{Seen: []proto.PortSeen{{Addr: "198.51.100.10", Port: 22, State: "open", MS: 3},
		{Addr: "198.51.100.10", Port: 25, State: "open"}, {Addr: "192.0.2.1", Port: 22, State: "open"}, {Addr: "198.51.100.10", Port: 443, State: "nonsense"}}})
	report(other, &proto.Report{ActionResults: []proto.ActionResult{{ID: aid, OK: true, Output: string(out)}}})
	var n int
	_ = h.p.db.QueryRow(`SELECT COUNT(*) FROM port_reach WHERE from_id = ?`, other).Scan(&n)
	if n != 2 || outside()["tcp:22"] != "open" {
		t.Errorf("%d results kept, %v", n, outside())
	}
	sum := h.p.reachSummary(t, b, sid)
	if fmt.Sprint(sum["ports"], sum["open"], sum["manage_open"], sum["unverified"]) != "4 3 [22] 0" {
		t.Errorf("the summary: %v", sum)
	}
	// old results say nothing of now
	if _, err := h.p.db.Exec1(`UPDATE port_reach SET at = ?`, now()-reachFresh-10); err != nil {
		t.Fatal(err)
	}
	if got := outside(); got["tcp:22"] != "unverified" || got["tcp:443"] != "unverified" {
		t.Errorf("old results: %v", got)
	}
	// the panel on this very server cannot tell
	mine := localAddrs
	defer func() { localAddrs = mine }()
	localAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("198.51.100.10")} }
	h.p.reaching.Delete(sid)
	if e := check(0, 409); !strings.Contains(e, "another server") {
		t.Errorf("from itself: %s", e)
	}
}

func (p *Panel) reachSummary(t *testing.T, b *client, sid int64) map[string]any {
	t.Helper()
	_, _, raw := b.do("GET", "/api/security/listening", nil)
	var list []map[string]any
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	i := slices.IndexFunc(list, func(m map[string]any) bool { return id(m["server_id"]) == sid })
	return list[i]
}

// TestReachProviderPorts: behind a provider's port forwarding only the forwarded ports are tried, by their public
// numbers: the others at that address are somebody else's.
func TestReachProviderPorts(t *testing.T) {
	pm, err := parsePortMap("10022:22, 20000-20001")
	if err != nil {
		t.Fatal(err)
	}
	inv := &proto.Inventory{Ports: []proto.InvPort{{Proto: "tcp", Port: 22, Bind: "0.0.0.0", Active: true}, {Proto: "tcp", Port: 3306, Bind: "0.0.0.0", Active: true},
		{Proto: "tcp", Port: 20001, Bind: "10.0.0.2", Active: true}}}
	ports, local := reachPorts(&Server{ports: pm}, inv)
	if fmt.Sprint(ports, local) != "[10022 20001] map[10022:22 20001:20001]" {
		t.Errorf("%v %v", ports, local)
	}
}

// TestProtectionStates: asked for is not in force: what the agent saw decides, and an old look or none at
// all is said to be that.
func TestProtectionStates(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "198.51.100.10"}, 201)["server"].(map[string]any)["id"])
	states := func() string {
		srv, _ := h.p.serverByID(ctx, sid)
		var out []string
		for _, x := range h.p.protections(srv) {
			out = append(out, x.Part+":"+x.State)
			if x.State != "on" && x.Why == "" {
				t.Errorf("%s is %s and does not say why", x.Part, x.State)
			}
		}
		return strings.Join(out, " ")
	}
	want := func(what, w string) {
		t.Helper()
		if got := states(); got != w {
			t.Errorf("%s: %s", what, got)
		}
	}
	want("before the agent", "ssh_ban:waiting keys_only:waiting harden:waiting updates:waiting")
	helloCaps(t, h, sid, "198.51.100.10", proto.Caps{Systemd: true, Nftables: true, Guard: true})
	want("an older agent", "ssh_ban:unknown keys_only:unknown harden:unknown updates:unknown")
	helloCaps(t, h, sid, "198.51.100.10", proto.Caps{Systemd: true, Nftables: true, Guard: true, GuardMore: true})
	say := func(at int64) {
		t.Helper()
		srv, _ := h.p.serverByID(ctx, sid)
		if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Live: &proto.Live{Guard: &proto.GuardStatus{Checks: []proto.GuardCheck{
			{Part: "ssh_ban", State: "on", At: at}, {Part: "keys_only", State: "off", Why: "another file lets passwords in", At: at},
			{Part: "harden", State: "excellent", At: at}, {Part: "stop_miners", State: "on", At: at}}}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := h.p.db.Exec1(`UPDATE servers SET online = 1 WHERE id = ?`, sid); err != nil {
			t.Fatal(err)
		}
	}
	say(now())
	want("as the agent says", "ssh_ban:on keys_only:off harden:waiting updates:waiting")
	say(now() - 1200)
	want("twenty minutes old", "ssh_ban:stale keys_only:off harden:waiting updates:waiting")
	next := now() + 3600
	failed := func(at, next int64) {
		t.Helper()
		srv, _ := h.p.serverByID(ctx, sid)
		if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Live: &proto.Live{Guard: &proto.GuardStatus{Checks: []proto.GuardCheck{
			{Part: "updates", State: "off", Why: "locked", At: at, Next: next}, {Part: "ssh_ban", State: "on", At: now(), Next: next}}}}}); err != nil {
			t.Fatal(err)
		}
	}
	failed(now()-23*3600, next) // tried once a day: its look is not too old before the next one is due
	want("waiting for its next try", "ssh_ban:on keys_only:waiting harden:waiting updates:off")
	if srv, _ := h.p.serverByID(ctx, sid); h.p.protections(srv)[3].Next != next || h.p.protections(srv)[0].Next != 0 {
		t.Errorf("when it is tried again: %+v", h.p.protections(srv))
	}
	failed(now()-30*3600, now()-3600)
	want("the next try never came", "ssh_ban:on keys_only:waiting harden:waiting updates:stale")
	failed(now(), now()+90*24*3600)
	if srv, _ := h.p.serverByID(ctx, sid); h.p.protections(srv)[3].Next != 0 {
		t.Error("a next try in three months is believed")
	}
	say(now() - 1200)
	if _, err := h.p.db.Exec1(`UPDATE servers SET online = 0 WHERE id = ?`, sid); err != nil {
		t.Fatal(err)
	}
	want("offline", "ssh_ban:stale keys_only:stale harden:unknown updates:unknown")
}

// TestEvidenceKept: the first look at a process stays, the last one of another process stands beside it, and
// both outlive the process; reports of older agents work as before.
func TestEvidenceKept(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "198.51.100.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "198.51.100.10", proto.Caps{Systemd: true})
	seq := int64(0)
	send := func(id string, cover []proto.Coverage, active bool, ev *proto.Evidence) *serverHealth {
		t.Helper()
		srv, _ := h.p.serverByID(ctx, sid)
		he := &proto.Health{ID: id, BaselineAt: now() - 600, ScannedAt: now(), Coverage: cover}
		if active {
			seq++
			he.Active = []string{"tmp:/tmp/kit"}
			he.Findings = []proto.Finding{{Seq: seq, At: now(), Key: "tmp:/tmp/kit", Kind: proto.FindProcess, Severity: proto.SevHigh, Title: "A program", Lasting: true, Evidence: ev}}
		}
		h.p.ingestHealth(ctx, srv, he)
		var sh serverHealth
		_, _, raw := b.do("GET", fmt.Sprintf("/api/servers/%d/health", sid), nil)
		if err := json.Unmarshal([]byte(raw), &sh); err != nil {
			t.Fatal(err)
		}
		return &sh
	}
	sh := send("a", nil, true, nil) // an agent before 1.7.5
	if len(sh.Coverage) != 0 || sh.Risks[0].Evidence != nil {
		t.Errorf("an older agent: %+v", sh)
	}
	one := &proto.Evidence{At: now(), PID: 601, Start: 10, EUID: 0, Exe: "/tmp/kit", Listens: slices.Repeat([]string{"tcp 0.0.0.0:1"}, 90), Origin: "magic"}
	sh = send("a", []proto.Coverage{{Part: "programs", At: now()}, {Part: "firewall", Problem: "not readable"}}, true, one)
	if e := sh.Risks[0].Evidence; e == nil || e.PID != 601 || len(e.Listens) != 21 || e.Origin != "" || len(sh.Coverage) != 2 || sh.Coverage[1].Problem == "" {
		t.Errorf("kept: %+v %+v", e, sh.Coverage)
	}
	two := &proto.Evidence{At: now(), PID: 777, Start: 99, Exe: "/tmp/kit"}
	send("a", nil, true, one)
	send("a", nil, true, two)
	sh = send("a", nil, false, nil) // both are gone
	r := sh.Risks[0]
	if r.Active || r.Evidence == nil || r.Evidence.PID != 601 || r.EvidenceLast == nil || r.EvidenceLast.PID != 777 {
		t.Errorf("after they ended: %+v %+v", r.Evidence, r.EvidenceLast)
	}
	var hist int
	_ = h.p.db.QueryRow(`SELECT COUNT(*) FROM risk_events WHERE evidence LIKE '%"pid":777%'`).Scan(&hist)
	if hist != 1 {
		t.Errorf("the history has the second process %d times", hist)
	}
}

// TestPartlyVerified: closed over IPv4 says nothing of IPv6 when nobody could try that.
func TestPartlyVerified(t *testing.T) {
	srv := &Server{IPv4: "198.51.100.10", IPv6: "2001:db8:10::10"}
	inv := &proto.Inventory{Ports: []proto.InvPort{
		{Proto: "tcp", Port: 22, Bind: "0.0.0.0", Binds: []string{"0.0.0.0", "::"}, Family: "both", Program: "sshd", Active: true},
		{Proto: "tcp", Port: 80, Bind: "0.0.0.0", Binds: []string{"0.0.0.0"}, Family: "ipv4", Program: "nginx", Active: true},
		{Proto: "tcp", Port: 443, Bind: "::", Binds: []string{"::"}, Family: "ipv6", Program: "nginx", Active: true}}}
	var seen []reachSeen
	for _, port := range []int{22, 80, 443} {
		seen = append(seen, reachSeen{Addr: srv.IPv4, Port: port, State: proto.ReachRefused, At: now()},
			reachSeen{Addr: srv.IPv6, Port: port, State: proto.ReachUnknown, At: now()})
	}
	got := map[int]string{}
	for _, x := range listenPorts(srv, inv, seen) {
		got[x.Port] = x.Outside
	}
	if got[22] != "partly" || got[80] != "closed" || got[443] != "partly" {
		t.Errorf("with IPv6 not tried: %v", got)
	}
	seen[1].State = proto.ReachSilent
	if x := listenPorts(srv, inv, seen); x[0].Outside != "closed" {
		t.Errorf("tried at both addresses: %s", x[0].Outside)
	}
}
