package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"meridian/internal/proto"
)

func tuneStates(m map[string]any) map[string]string {
	out := map[string]string{}
	for _, x := range m["steps"].([]any) {
		s := x.(map[string]any)
		out[s["key"].(string)] = s["state"].(string)
	}
	return out
}

// TestTune: the one-click setup skips what is so already, server by server and step by step; SSH's old
// port is closed only once the new one was seen to work from outside, or the supervisor says so.
func TestTune(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	b.must("PUT", "/api/security/new-servers", map[string]any{"confirm": true}, 200) // new servers start with nothing here
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true, Guard: true, GuardMore: true, Tune: true})
	report := func(host *proto.HostSetup, res ...proto.ActionResult) {
		t.Helper()
		srv, err := h.p.serverByID(ctx, sid)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Live: &proto.Live{Host: host}, ActionResults: res}); err != nil {
			t.Fatal(err)
		}
	}
	report(&proto.HostSetup{CC: "cubic", Qdisc: "fq_codel", SSH: true, SSHPorts: []int{22}, Passwords: true})
	path := fmt.Sprintf("/api/servers/%d/tune", sid)
	all := map[string]any{"bbr": true, "fail2ban": true, "ssh_port": 23456, "keys_only": true, "confirm": true}

	// a browser, a confirmation, sound settings
	full := b.must("POST", "/api/tokens", map[string]any{"name": "cron", "scope": "full"}, 201)["token"].(string)
	if code, _, _ := h.bearer(full).do("POST", path, all); code != 403 {
		t.Errorf("an API token set a server up: %d", code)
	}
	b.must("POST", path, map[string]any{"bbr": true}, 400)
	b.must("POST", path, map[string]any{"confirm": true}, 400)
	b.must("POST", path, map[string]any{"ssh_port": 22, "confirm": true}, 400)
	b.must("POST", path, map[string]any{"ssh_key": "-----BEGIN OPENSSH PRIVATE KEY-----", "confirm": true}, 400)

	out := b.must("POST", path, all, 200)
	if got := tuneStates(out); got["bbr"] != "queued" || got["ssh_port"] != "queued" || got["fail2ban"] != "done" || got["keys_only"] != "waiting" {
		t.Fatalf("the first setup: %v", out)
	}
	st := stateOf(t, h, sid)
	if st.Guard == nil || !st.Guard.SSHBan || !st.Guard.KeysOnly || st.Guard.StopMiners || st.Guard.Harden {
		t.Errorf("the protections: %+v", st.Guard)
	}
	var tune proto.Tune
	if len(st.Actions) != 1 || st.Actions[0].Kind != proto.ActionTune || json.Unmarshal(st.Actions[0].Args, &tune) != nil ||
		tune != (proto.Tune{BBR: true, SSHPort: 23456}) {
		t.Fatalf("the agent gets %+v (%+v)", st.Actions, tune)
	}
	b.must("POST", path, all, 409) // it is running

	// done, with SSH on both ports; the panel cannot reach the new one: the old one stays open
	answers := false
	var tried []string
	was := sshAnswers
	sshAnswers = func(_ context.Context, addr string) bool { tried = append(tried, addr); return answers }
	t.Cleanup(func() { sshAnswers = was })
	res, _ := json.Marshal(proto.TuneResult{Steps: []proto.TuneStep{{Key: "bbr", State: "done"}, {Key: "ssh_port", State: "waiting", Detail: "SSH answers on port 23456 and still on port 22"}}})
	moving := &proto.HostSetup{CC: "bbr", Qdisc: "fq", SSH: true, SSHPorts: []int{22, 23456}, SSHNew: 23456, SSHSince: now()}
	report(moving, proto.ActionResult{ID: st.Actions[0].ID, OK: true, Output: string(res)})
	for range 4 {
		h.p.tuneJob(ctx)
	}
	if len(tried) != 4 || tried[0] != "203.0.113.10:23456" {
		t.Errorf("tried %v", tried)
	}
	v := serverJSON(b, sid)
	if m := v["ssh_move"].(map[string]any); m["state"] != "closed" || id(m["port"]) != 23456 || len(m["old"].([]any)) != 1 {
		t.Errorf("the move: %v", m)
	}
	if st := stateOf(t, h, sid); len(st.Actions) != 0 {
		t.Fatalf("the old port was closed without proof: %+v", st.Actions)
	}
	h.p.tuneJob(ctx)
	if len(tried) != 4 {
		t.Error("it tried again at once")
	}

	// again: everything is so, or on its way
	out = b.must("POST", path, all, 200)
	if got := tuneStates(out); got["bbr"] != "skipped" || got["fail2ban"] != "skipped" || got["ssh_port"] != "waiting" || id(out["action"]) != 0 {
		t.Errorf("the second setup: %v", out)
	}

	// it answers from outside now: the old port is closed
	answers = true
	h.p.moving.Delete(sid)
	h.p.tuneJob(ctx)
	st = stateOf(t, h, sid)
	if len(st.Actions) != 1 || json.Unmarshal(st.Actions[0].Args, &tune) != nil || !tune.Finish {
		t.Fatalf("the proof did not finish the move: %+v", st.Actions)
	}
	report(&proto.HostSetup{CC: "bbr", Qdisc: "fq", SSH: true, SSHPorts: []int{23456}, Key: true},
		proto.ActionResult{ID: st.Actions[0].ID, OK: true, Output: `{"steps":[{"key":"ssh_port","state":"done","detail":"SSH listens on port 23456 only"}]}`})
	out = b.must("POST", path, all, 200)
	for k, s := range tuneStates(out) {
		if s != "skipped" {
			t.Errorf("all is done, but %s is %s", k, s)
		}
	}
	if serverJSON(b, sid)["ssh_move"] != nil {
		t.Error("the move is over")
	}
	b.must("POST", path+"/port", map[string]any{"finish": true, "confirm": true}, 409)

	// going back by hand
	report(moving)
	b.must("POST", path+"/port", map[string]any{"finish": false}, 400)
	b.must("POST", path+"/port", map[string]any{"finish": false, "confirm": true}, 202)
	tune = proto.Tune{}
	if st = stateOf(t, h, sid); len(st.Actions) != 1 || json.Unmarshal(st.Actions[0].Args, &tune) != nil || !tune.Cancel || tune.Finish {
		t.Errorf("going back: %+v", st.Actions)
	}
}

// TestSSHMoveGivesUp: an old SSH port that cannot be closed is not tried for ever - every try has SSH read
// its settings again. After three the supervisor is told, once, and it is tried once a day.
func TestSSHMoveGivesUp(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	was := sshAnswers
	sshAnswers = func(context.Context, string) bool { return true }
	t.Cleanup(func() { sshAnswers = was })
	helloCaps(t, h, sid, "203.0.113.10", proto.Caps{Systemd: true, Guard: true, Tune: true})
	srv, err := h.p.serverByID(t.Context(), sid)
	if err != nil {
		t.Fatal(err)
	}
	asked, next := 0, int64(0)
	for range 8 {
		rep := &proto.Report{Instance: "i", Live: &proto.Live{TS: now(), Host: &proto.HostSetup{SSH: true, SSHPorts: []int{22, 23456}, SSHNew: 23456, SSHSince: now()}}}
		for _, x := range stateOf(t, h, sid).Actions {
			asked++
			rep.ActionResults = append(rep.ActionResults, proto.ActionResult{ID: x.ID, OK: true, Output: `{"steps":[{"key":"ssh_port","state":"failed","detail":"no"}]}`})
		}
		if _, err := h.p.ingest(t.Context(), srv, rep); err != nil {
			t.Fatal(err)
		}
		if v, ok := h.p.moving.Load(sid); ok { // a minute later
			try := v.(portTry)
			try.next = 0
			h.p.moving.Store(sid, try)
		}
		h.p.tuneJob(t.Context())
		if v, ok := h.p.moving.Load(sid); ok {
			next = v.(portTry).next
		}
	}
	// this test turns each wait into a minute: three tries, the news, and then one try per round - a day apart
	if asked < closeTries+1 {
		t.Errorf("the agent was told %d times to close the old port: never again after the first %d", asked, closeTries)
	}
	if next < now()+tryNextDay-60 {
		t.Errorf("tried again in %d seconds, want a day", next-now())
	}
	if m, _ := serverJSON(b, sid)["ssh_move"].(map[string]any); m["state"] != "kept" {
		t.Errorf("the move: %v", m)
	}
	var told int
	if err := h.p.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'tune' AND message LIKE '%could not be closed%'`).Scan(&told); err != nil || told != 1 {
		t.Errorf("told %d times (%v)", told, err)
	}
}

// TestTunePort: a port something of Rosélune's uses, or that the provider does not forward, is refused with
// the reason; an agent too old does the protections alone; a port policy lets the new port in as the old one.
func TestTunePort(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	b.must("PUT", "/api/security/new-servers", map[string]any{"confirm": true}, 200)
	caps := proto.Caps{Systemd: true, Nftables: true, Guard: true, GuardMore: true, Tune: true, PortPolicy: true}
	add := func(in map[string]any, ip string, c proto.Caps) int64 {
		sid := id(b.must("POST", "/api/servers", in, 201)["server"].(map[string]any)["id"])
		if ip != "" {
			helloCaps(t, h, sid, ip, c)
			srv, _ := h.p.serverByID(ctx, sid)
			if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Live: &proto.Live{Host: &proto.HostSetup{CC: "cubic", SSH: true, SSHPorts: []int{22}, Passwords: true}}}); err != nil {
				t.Fatal(err)
			}
		}
		return sid
	}
	step := func(sid int64, in map[string]any) map[string]any {
		t.Helper()
		in["confirm"] = true
		return b.must("POST", fmt.Sprintf("/api/servers/%d/tune", sid), in, 200)
	}

	a := add(map[string]any{"name": "A"}, "203.0.113.10", caps)
	b.must("POST", fmt.Sprintf("/api/servers/%d/nodes", a), map[string]any{"kind": "trojan", "port": 24443}, 201)
	if out := step(a, map[string]any{"ssh_port": 24443}); tuneStates(out)["ssh_port"] != "failed" || !strings.Contains(fmt.Sprint(out), "already used by") {
		t.Errorf("a protocol's port: %v", out)
	}

	nat := add(map[string]any{"name": "NAT", "public_ports": "20000-20019"}, "203.0.113.11", caps)
	if out := step(nat, map[string]any{"ssh_port": 23456}); tuneStates(out)["ssh_port"] != "failed" || !strings.Contains(fmt.Sprint(out), "20000-20019") {
		t.Errorf("a port the provider does not forward: %v", out)
	}
	if out := step(nat, map[string]any{"ssh_port": 20007}); tuneStates(out)["ssh_port"] != "queued" {
		t.Errorf("a forwarded port: %v", out)
	}

	old := add(map[string]any{"name": "Old"}, "203.0.113.12", proto.Caps{Systemd: true, Nftables: true, Guard: true})
	if got := tuneStates(step(old, map[string]any{"bbr": true, "fail2ban": true})); got["bbr"] != "failed" || got["fail2ban"] != "done" {
		t.Errorf("an agent before 1.7.5: %v", got)
	}

	// not connected yet: all of it waits for the agent
	fresh := add(map[string]any{"name": "Fresh"}, "", caps)
	if got := tuneStates(step(fresh, map[string]any{"bbr": true, "fail2ban": true, "ssh_port": 23456, "keys_only": true})); got["bbr"] != "queued" || got["ssh_port"] != "queued" || got["fail2ban"] != "done" {
		t.Errorf("a new server: %v", got)
	}
	step(fresh, map[string]any{"bbr": true}) // changed one's mind before it connected: the later one counts
	if st := stateOf(t, h, fresh); len(st.Actions) != 1 || strings.Contains(string(st.Actions[0].Args), "23456") {
		t.Errorf("a new server's actions: %+v", st.Actions)
	}

	// the port policy
	srv, _ := h.p.serverByID(ctx, a)
	if err := h.p.savePolicy(srv, &ServerPolicy{On: true, Ports: []PolicyApproval{{Proto: "tcp", Port: 22, Access: proto.PolicyEntries, Service: "ssh", Program: "sshd"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.db.Exec1(`INSERT INTO policy_entries (server_id, name, ports, created_at) VALUES (?, 'home', '["tcp/22"]', ?)`, a, now()); err != nil {
		t.Fatal(err)
	}
	step(a, map[string]any{"ssh_port": 23456})
	srv, _ = h.p.serverByID(ctx, a)
	if !slices.ContainsFunc(srv.Policy.Ports, func(x PolicyApproval) bool {
		return x.Port == 23456 && x.Program == "sshd" && x.Access == proto.PolicyEntries
	}) || len(srv.Policy.Ports) != 2 {
		t.Errorf("the policy does not let the new port in: %+v", srv.Policy.Ports)
	}
	if es, err := h.p.policyEntries(ctx, a); err != nil || len(es) != 1 || !slices.Contains(es[0].Ports, "tcp/23456") {
		t.Errorf("the entry does not reach the new port: %+v %v", es, err)
	}
}
