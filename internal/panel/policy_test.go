package panel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
)

// report sends an entry's report as its app would: from ip, over HTTPS (the test server is a trusted
// proxy: loopback), with the credential in the Authorization header.
func (h *harness) report(credential, ip string, t int64, https bool) (int, map[string]any) {
	h.t.Helper()
	b, _ := json.Marshal(map[string]any{"t": t, "client": "loon"})
	req, _ := http.NewRequest("POST", h.srv.URL+policyReportPath, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", ip)
	if https {
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

// inventory is what an agent reports listening: SSH on sshPort, Xray on 443 and Hysteria2 on 8443/udp.
func inventory(sshPort int) *proto.Inventory {
	return &proto.Inventory{At: now(), Ports: []proto.InvPort{
		{Proto: "tcp", Port: sshPort, Bind: "::", Family: "both", Service: "ssh", Program: "sshd", Unit: "ssh.service", UID: 0, Active: true},
		{Proto: "tcp", Port: 443, Bind: "::", Family: "both", Service: "proxy", Program: "xray", Unit: "meridian-xray.service", UID: 0, Active: true},
		{Proto: "udp", Port: 8443, Bind: "::", Family: "both", Service: "proxy", Program: "hysteria", Unit: "meridian-hy2@1.service", UID: 0, Active: true},
		{Proto: "tcp", Port: 3306, Bind: "0.0.0.0", Family: "ipv4", Service: "other", Program: "mysqld", Unit: "mysql.service", UID: 112, Active: true},
	}}
}

func portRow(v map[string]any, key string) map[string]any {
	for _, p := range v["ports"].([]any) {
		if m := p.(map[string]any); m["key"] == key {
			return m
		}
	}
	return nil
}

// TestPortPolicy: two servers with different SSH ports, each with its own inventory, approvals and
// entries. Discovery lets nobody in; approving a port names the program serving it; every change is a
// browser's; turning it on is a trial; an entry's credential (shown once, in the Authorization header
// only) reports its address - replacing the one of its kind, idempotent, never older; the panel says
// Applied only once the agent reported that revision, and shows the agent's errors; revoking the
// credential takes the addresses away; the users' registered addresses stay apart from the entries.
func TestPortPolicy(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	set := h.p.settings()
	set.PublicURL = "https://panel.example.com"
	if err := h.p.saveSettings(set); err != nil {
		t.Fatal(err)
	}
	caps := proto.Caps{Systemd: true, Nftables: true, PortPolicy: true}
	tokyo := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.20", "protocols": []any{"vless"}}, 201)["server"].(map[string]any)["id"])
	osaka := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.21"}, 201)["server"].(map[string]any)["id"])
	old := id(b.must("POST", "/api/servers", map[string]any{"name": "Old", "address": "203.0.113.22"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, tokyo, "203.0.113.20", caps)
	helloCaps(t, h, osaka, "203.0.113.21", caps)
	helloCaps(t, h, old, "203.0.113.22", proto.Caps{Systemd: true, Nftables: true})
	h.p.live.put(tokyo, proto.Live{Inventory: inventory(22)})
	h.p.live.put(osaka, proto.Live{Inventory: inventory(2222)})
	path := func(sid int64, rest string) string { return fmt.Sprintf("/api/servers/%d/policy%s", sid, rest) }

	// discovery alone: candidates, nothing in the state
	v := b.must("GET", path(tokyo, ""), nil, 200)
	if v["supported"] != true || v["on"] != false || portRow(v, "tcp/22")["state"] != "candidate" || portRow(v, "tcp/3306")["program"] != "mysqld" {
		t.Fatalf("the inventory: %v", v)
	}
	if st := stateOf(t, h, tokyo); st.Policy != nil {
		t.Fatalf("a policy before it was turned on: %+v", st.Policy)
	}
	if v := b.must("GET", path(old, ""), nil, 200); v["supported"] != false || !strings.Contains(fmt.Sprint(v["why"]), "1.6.0") {
		t.Errorf("an old agent: %v", v)
	}
	b.must("PUT", path(old, ""), map[string]any{"on": true, "confirm": true}, 409)

	// approvals: browser only, for what is served now
	full := h.bearer(b.must("POST", "/api/tokens", map[string]any{"name": "t", "scope": "full"}, 201)["token"].(string))
	if code, _, _ := full.do("PUT", path(tokyo, "/ports"), map[string]any{"proto": "tcp", "port": 22, "access": "entries"}); code != 403 {
		t.Errorf("a token approved a port: %d", code)
	}
	if code, _, _ := full.do("GET", path(tokyo, ""), nil); code != 200 {
		t.Errorf("a token cannot read the policy: %d", code)
	}
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "tcp", "port": 9999, "access": "open"}, 409) // nothing serves it
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "tcp", "port": 22, "access": "everyone"}, 400)
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "tcp", "port": 22, "access": "entries"}, 200)
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "tcp", "port": 443, "access": "users"}, 200)
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "udp", "port": 8443, "access": "open"}, 200)
	b.must("PUT", path(osaka, "/ports"), map[string]any{"proto": "tcp", "port": 2222, "access": "entries"}, 200)
	if v := b.must("GET", path(tokyo, ""), nil, 200); portRow(v, "tcp/22")["state"] != "approved" || portRow(v, "tcp/3306")["state"] != "candidate" {
		t.Errorf("after approving: %v", v["ports"])
	}

	// turning it on: confirmed, browser only, a trial
	b.must("PUT", path(tokyo, ""), map[string]any{"on": true}, 400)
	if code, _, _ := full.do("PUT", path(tokyo, ""), map[string]any{"on": true, "confirm": true}); code != 403 {
		t.Errorf("a token turned it on: %d", code)
	}
	on := b.must("PUT", path(tokyo, ""), map[string]any{"on": true, "confirm": true}, 200)
	if p := on["policy"].(map[string]any); p["on"] != true || p["until"].(float64) <= float64(now()) || p["applied"] != false {
		t.Fatalf("on: %v", p)
	}
	st := stateOf(t, h, tokyo)
	if st.Policy == nil || len(st.Policy.Ports) != 3 || st.Policy.Until == 0 || st.Policy.Rev == "" {
		t.Fatalf("the state: %+v", st.Policy)
	}
	if ssh := st.Policy.Ports[0]; ssh.Port != 22 || ssh.Program != "sshd" || ssh.Unit != "ssh.service" || ssh.Access != proto.PolicyEntries {
		t.Errorf("the SSH approval: %+v", ssh)
	}
	if stateOf(t, h, osaka).Policy != nil {
		t.Error("Osaka's policy is on without being turned on")
	}

	// an entry and its credential, shown once
	made := b.must("POST", path(tokyo, "/entries"), map[string]any{"name": "management-ssh", "ports": []any{"tcp/22"}}, 200)
	cred := made["credential"].(string)
	eid := id(made["entry"].(map[string]any)["id"])
	if !strings.HasPrefix(cred, "rlp_") || made["entry"].(map[string]any)["status"] != "no-address" {
		t.Fatalf("the entry: %v", made)
	}
	b.must("POST", path(tokyo, "/entries"), map[string]any{"name": "management-ssh"}, 409)
	b.must("POST", path(tokyo, "/entries"), map[string]any{"name": "bad name"}, 400)
	b.must("POST", path(tokyo, "/entries"), map[string]any{"name": "x", "ports": []any{"tcp/2222"}}, 400) // Osaka's port, not Tokyo's
	if _, _, raw := b.do("GET", path(tokyo, ""), nil); bytes.Contains(raw, []byte(cred)) {
		t.Error("the credential is shown again")
	}
	osakaCred := b.must("POST", path(osaka, "/entries"), map[string]any{"name": "management-ssh", "ports": []any{"tcp/2222"}}, 200)["credential"].(string)

	// reports: HTTPS only, the address replaces the one of its kind, the same again changes nothing,
	// an older one is refused
	t0 := time.Now().UnixMilli()
	if code, _ := h.report(cred, "198.51.100.7", t0, false); code != 403 {
		t.Errorf("a report over plain HTTP: %d", code)
	}
	if code, _ := h.report("", "198.51.100.7", t0, true); code != 401 {
		t.Errorf("without a credential: %d", code)
	}
	if code, m := h.report(cred, "198.51.100.7", t0, true); code != 200 || m["changed"] != true || m["addr"] != "198.51.100.7" {
		t.Fatalf("the first report: %d %v", code, m)
	}
	rev1 := stateOf(t, h, tokyo).Policy.Rev
	if e := stateOf(t, h, tokyo).Policy.Entries; len(e) != 1 || fmt.Sprint(e[0].Addrs) != "[198.51.100.7]" || fmt.Sprint(e[0].Ports) != "[tcp/22]" {
		t.Fatalf("the entry in the state: %+v", e)
	}
	if code, m := h.report(cred, "198.51.100.7", t0, true); code != 200 || m["changed"] != false {
		t.Errorf("the same report again: %d %v", code, m)
	}
	if code, m := h.report(cred, "198.51.100.7", t0+1000, true); code != 200 || m["changed"] != false || stateOf(t, h, tokyo).Policy.Rev != rev1 {
		t.Errorf("the same address, later: %d %v", code, m)
	}
	if code, m := h.report(cred, "198.51.100.8", t0+2000, true); code != 200 || m["changed"] != true {
		t.Fatalf("a new address: %d %v", code, m)
	}
	if code, _ := h.report(cred, "198.51.100.7", t0+1500, true); code != 409 {
		t.Errorf("a late report of the old address: %d", code)
	}
	if code, _ := h.report(cred, "2001:db8:5:6:a::1", t0+3000, true); code != 200 {
		t.Errorf("an IPv6 report: %d", code)
	}
	if code, _ := h.report(cred, "10.1.2.3", t0+4000, true); code != 400 {
		t.Errorf("a private address: %d", code)
	}
	if code, _ := h.report(cred, "203.0.113.21", t0+5000, true); code != 400 {
		t.Errorf("one of the servers (through a proxy): %d", code)
	}
	if code, _ := h.report(cred, "198.51.100.9", time.Now().Add(time.Hour).UnixMilli(), true); code != 400 {
		t.Errorf("a clock an hour ahead: %d", code)
	}
	st = stateOf(t, h, tokyo)
	if e := st.Policy.Entries[0]; fmt.Sprint(e.Addrs) != "[198.51.100.8 2001:db8:5:6::/64]" {
		t.Errorf("the IPv4 address replaced, the IPv6 /64 beside it: %v", e.Addrs)
	}
	h.p.limiter.reset("polfail:198.51.100.10")
	if code, m := h.report(osakaCred, "198.51.100.10", t0, true); code != 200 || m["changed"] != true {
		t.Errorf("Osaka's entry: %d %v", code, m)
	}
	if e := stateOf(t, h, tokyo).Policy.Entries; len(e) != 1 || slices.Contains(e[0].Addrs, "198.51.100.10") {
		t.Errorf("Osaka's entry reached Tokyo: %+v", e)
	}

	// the agent's acknowledgement: Applied only for this very revision
	rev := st.Policy.Rev
	v = b.must("GET", path(tokyo, ""), nil, 200)
	if v["applied"] != false || v["rev"] != rev {
		t.Errorf("applied before the agent said so: %v", v)
	}
	h.p.live.put(tokyo, proto.Live{Inventory: inventory(22), Policy: &proto.PolicyStatus{Rev: rev, At: now(),
		Ports:   []proto.PolicyPortStatus{{Key: "tcp/22", Allowed: true}, {Key: "tcp/443", Allowed: false, Why: "now served by nginx (nginx.service)"}},
		Entries: []proto.PolicyEntryStatus{{ID: eid, Addrs: []string{"198.51.100.8", "2001:db8:5:6::/64"}}}}})
	v = b.must("GET", path(tokyo, ""), nil, 200)
	e0 := v["entries"].([]any)[0].(map[string]any)
	if v["applied"] != true || e0["status"] != "applied" || fmt.Sprint(e0["active"]) != "[198.51.100.8 2001:db8:5:6::/64]" {
		t.Errorf("after the agent applied it: %v %v", v["applied"], e0)
	}
	if r := portRow(v, "tcp/443"); r["allowed"] != false || !strings.Contains(fmt.Sprint(r["why"]), "nginx") {
		t.Errorf("a port another program took: %v", r)
	}
	h.p.live.put(tokyo, proto.Live{Inventory: inventory(22), Policy: &proto.PolicyStatus{Rev: "0123456789abcdef", Want: rev, At: now(),
		Error: "the firewall refused the new rules - the ones in force before stay: nft: syntax error"}})
	v = b.must("GET", path(tokyo, ""), nil, 200)
	if v["applied"] != false || !strings.Contains(fmt.Sprint(v["error"]), "refused") || v["entries"].([]any)[0].(map[string]any)["status"] != "error" {
		t.Errorf("an agent that could not apply it: %v", v)
	}

	// the users' registered addresses: for the ports open to users, apart from the entries
	alice := mkUser(t, b, "alice")
	if _, err := h.p.db.Exec(`INSERT INTO user_ips (sub_id, addr, created_at, seen_at, via) VALUES (?, '192.0.2.50', ?, ?, 'page')`, alice, now(), now()); err != nil {
		t.Fatal(err)
	}
	st = stateOf(t, h, tokyo)
	if fmt.Sprint(st.Policy.Users) != "[192.0.2.50]" {
		t.Errorf("the users' addresses: %v", st.Policy.Users)
	}
	for _, u := range st.Policy.Users {
		if slices.Contains(st.Policy.Entries[0].Addrs, u) {
			t.Errorf("an entry's address among the users': %s", u)
		}
	}

	// revoking the credential: it stops working and its addresses go; a new one works
	b.must("DELETE", path(tokyo, fmt.Sprintf("/entries/%d/credential", eid)), nil, 200)
	if code, _ := h.report(cred, "198.51.100.8", t0+9000, true); code != 401 {
		t.Errorf("a revoked credential: %d", code)
	}
	if e := stateOf(t, h, tokyo).Policy.Entries[0]; len(e.Addrs) != 0 {
		t.Errorf("a revoked entry's addresses stay: %v", e.Addrs)
	}
	cred2 := b.must("POST", path(tokyo, fmt.Sprintf("/entries/%d/credential", eid)), nil, 200)["credential"].(string)
	h.p.limiter.reset("polfail:198.51.100.11")
	if code, _ := h.report(cred2, "198.51.100.11", time.Now().UnixMilli(), true); code != 200 {
		t.Errorf("the new credential: %d", code)
	}

	// keeping it, and a trial that was not kept ends
	b.must("POST", path(tokyo, "/keep"), map[string]any{"confirm": true}, 200)
	if stateOf(t, h, tokyo).Policy.Until != 0 {
		t.Error("kept, but still a trial")
	}
	b.must("PUT", path(osaka, ""), map[string]any{"on": true, "confirm": true}, 200)
	over := *mustServer(t, h, osaka).Policy // the trial's time is up
	over.Until = 1
	raw, _ := json.Marshal(over)
	if _, err := h.p.db.Exec1(`UPDATE servers SET port_policy = ? WHERE id = ?`, string(raw), osaka); err != nil {
		t.Fatal(err)
	}
	h.p.policyJob(t.Context())
	if v := b.must("GET", path(osaka, ""), nil, 200); v["on"] != false {
		t.Errorf("a trial that was not kept is still on: %v", v["on"])
	}

	// approving needs a fresh inventory; taking an approval away
	h.p.live.put(tokyo, proto.Live{Inventory: &proto.Inventory{At: now() - 3600, Ports: inventory(22).Ports}})
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "tcp", "port": 3306, "access": "entries"}, 409)
	b.must("PUT", path(tokyo, "/ports"), map[string]any{"proto": "udp", "port": 8443, "access": "closed"}, 200)
	if len(stateOf(t, h, tokyo).Policy.Ports) != 2 {
		t.Error("the approval was not taken away")
	}

	// the apps' files: the panel's address, DIRECT, and no credential
	for file, want := range map[string][]string{
		"loon.plugin":      {"[Argument]", "token = input", "DOMAIN,panel.example.com,DIRECT", "network-changed then script(", "{${token}}"},
		"surge.sgmodule":   {"#!arguments=token:", "event-name=network-changed", "{{{token}}}", "DOMAIN,panel.example.com,DIRECT"},
		"stash.stoverride": {"arguments-version: 1", "event: network-changed", "${args.token|json}"},
		"egern.yaml":       {"env_schema:", "- network:", "policy: DIRECT"},
		"report.js":        {"https://panel.example.com/allow/v1/report", `node: "DIRECT"`, `policy: "DIRECT"`, "Authorization"},
		"quantumult-x.js":  {`opts: { policy: "direct" }`, `const TOKEN = "";`},
		"report.sh":        {"--noproxy", "-H @-"},
		"report.ps1":       {"-NoProxy"},
	} {
		req, _ := http.NewRequest("GET", h.srv.URL+"/allow/v1/client/"+file, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		for _, w := range want {
			if resp.StatusCode != 200 || !strings.Contains(string(raw), w) {
				t.Errorf("%s: %d, missing %q", file, resp.StatusCode, w)
			}
		}
		if strings.Contains(string(raw), cred2) || strings.Contains(string(raw), "rlp_a") {
			t.Errorf("%s carries a credential", file)
		}
	}

	// removing the entry
	b.must("DELETE", path(tokyo, fmt.Sprintf("/entries/%d", eid)), nil, 200)
	if code, _ := h.report(cred2, "198.51.100.11", time.Now().UnixMilli()+1, true); code != 401 {
		t.Errorf("a removed entry's credential: %d", code)
	}
}

func mkUser(t *testing.T, b *client, name string) int64 {
	t.Helper()
	_, _, raw := b.do("POST", "/api/users", map[string]any{"name": name, "username": name, "password": name + "-password-1"})
	var made []map[string]any
	if err := json.Unmarshal(raw, &made); err != nil || len(made) != 1 {
		t.Fatalf("user %s: %s", name, raw)
	}
	return id(made[0]["id"])
}

// TestPortPolicyConvenience: the usual ports approved in one go (SSH for entries, protocols for
// everyone, the rest left); approvals copied to another server - SSH to its own SSH port, other ports
// only where the same program serves them; one entry on several servers with a credential each; the
// servers' access summary; alerts and events when the policy cannot do what it was set to.
func TestPortPolicyConvenience(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	caps := proto.Caps{Systemd: true, Nftables: true, PortPolicy: true}
	tokyo := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.30"}, 201)["server"].(map[string]any)["id"])
	osaka := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.31"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, tokyo, "203.0.113.30", caps)
	helloCaps(t, h, osaka, "203.0.113.31", caps)
	h.p.live.put(tokyo, proto.Live{Inventory: inventory(22)})
	inv := inventory(2222)
	inv.Ports[1].Program, inv.Ports[1].Unit = "nginx", "nginx.service" // 443 is a web server on Osaka
	h.p.live.put(osaka, proto.Live{Inventory: inv})
	path := func(sid int64, rest string) string { return fmt.Sprintf("/api/servers/%d/policy%s", sid, rest) }

	b.must("POST", path(tokyo, "/recommended"), map[string]any{}, 400)
	rec := b.must("POST", path(tokyo, "/recommended"), map[string]any{"confirm": true}, 200)
	if fmt.Sprint(rec["approved"]) != "[tcp/22: its entries only tcp/443: everyone udp/8443: everyone]" || !strings.Contains(fmt.Sprint(rec["left"]), "tcp/3306 (mysqld)") {
		t.Errorf("the usual ports: %v / %v", rec["approved"], rec["left"])
	}

	// copied: SSH to Osaka's 2222, 8443 (the same program), not 443 (nginx there)
	full := h.bearer(b.must("POST", "/api/tokens", map[string]any{"name": "t", "scope": "full"}, 201)["token"].(string))
	if code, _, _ := full.do("POST", "/api/policy/copy", map[string]any{"from": tokyo, "to": []any{osaka}, "confirm": true}); code != 403 {
		t.Errorf("a token copied approvals: %d", code)
	}
	_, _, raw := b.do("POST", "/api/policy/copy", map[string]any{"from": tokyo, "to": []any{osaka}, "confirm": true})
	var copied []policyCopyResult
	if err := json.Unmarshal(raw, &copied); err != nil || len(copied) != 1 {
		t.Fatalf("copy: %s", raw)
	}
	if c := copied[0]; fmt.Sprint(c.Copied) != "[tcp/2222: its entries only udp/8443: everyone]" || !strings.Contains(fmt.Sprint(c.Skipped), "tcp/443: served by nginx") {
		t.Errorf("copied to Osaka: %+v", c)
	}

	// one entry, both servers, each its own SSH port and credential
	_, _, raw = b.do("POST", "/api/policy/entries", map[string]any{"name": "management-ssh", "servers": []any{tokyo, osaka}, "ports": []any{"ssh"}})
	var made []policyEntriesResult
	if err := json.Unmarshal(raw, &made); err != nil || len(made) != 2 {
		t.Fatalf("entries: %s", raw)
	}
	ports := map[int64]string{}
	for _, m := range made {
		if m.Error != "" || !strings.HasPrefix(m.Credential, "rlp_") {
			t.Errorf("entry on %s: %+v", m.Server, m)
		}
		ports[m.ServerID] = fmt.Sprint(m.Ports)
	}
	if ports[tokyo] != "[tcp/22]" || ports[osaka] != "[tcp/2222]" || made[0].Credential == made[1].Credential {
		t.Errorf("each server's SSH port, each its own credential: %v", made)
	}
	_, _, raw = b.do("POST", "/api/policy/entries", map[string]any{"name": "management-ssh", "servers": []any{tokyo}, "ports": []any{"ssh"}})
	if !strings.Contains(string(raw), "already has") {
		t.Errorf("the same name again: %s", raw)
	}

	// the summary, and what goes wrong
	b.must("PUT", path(tokyo, ""), map[string]any{"on": true, "confirm": true}, 200)
	srv := b.must("GET", fmt.Sprintf("/api/servers/%d", tokyo), nil, 200)["server"].(map[string]any)
	if acc := srv["access"].(map[string]any); acc["policy"] != "trial" || acc["applied"] != false || acc["allowlist"] != "off" {
		t.Errorf("the summary: %v", acc)
	}
	rev := stateOf(t, h, tokyo).Policy.Rev
	before := &proto.PolicyStatus{Rev: rev, At: now(), Ports: []proto.PolicyPortStatus{{Key: "tcp/22", Allowed: true}}}
	after := &proto.PolicyStatus{Rev: rev, At: now(), Ports: []proto.PolicyPortStatus{{Key: "tcp/22", Allowed: false, Why: "now served by dropbear (dropbear.service)"}}}
	h.p.live.put(tokyo, proto.Live{Inventory: inventory(22), Policy: after})
	s, _ := h.p.serverByID(t.Context(), tokyo)
	h.p.policyEvents(s, before, after)
	if al := h.p.policyAlerts(s); len(al) != 1 || al[0].Kind != "port_closed" || !strings.Contains(al[0].Message, "dropbear") {
		t.Errorf("the alert: %+v", al)
	}
	var n int
	h.p.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'port_closed' AND server_id = ?`, tokyo).Scan(&n)
	if n != 1 {
		t.Errorf("port_closed events: %d", n)
	}
	if err := h.p.compileAll(t.Context()); err != nil { // the state the agent is sent
		t.Fatal(err)
	}
	h.p.policyEvents(s, after, after) // nothing new
	h.p.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'port_closed' AND server_id = ?`, tokyo).Scan(&n)
	if n != 1 {
		t.Errorf("the same state again made an event: %d", n)
	}
	if acc := b.must("GET", fmt.Sprintf("/api/servers/%d", tokyo), nil, 200)["server"].(map[string]any)["access"].(map[string]any); acc["applied"] != true || !strings.Contains(fmt.Sprint(acc["problem"]), "dropbear") {
		t.Errorf("the summary with a problem: %v", acc)
	}
}

// TestPortPolicyFixedAddresses: an entry can let in addresses and networks written in (for machines
// whose address does not change, as the older IP allowlist did) besides what its credential reports;
// they reach the agent with the entry, are checked where they enter, and count as letting the entry in.
func TestPortPolicyFixedAddresses(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	tokyo := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.20"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, tokyo, "203.0.113.20", proto.Caps{Systemd: true, Nftables: true, PortPolicy: true})
	h.p.live.put(tokyo, proto.Live{Inventory: inventory(22)})
	path := func(rest string) string { return fmt.Sprintf("/api/servers/%d/policy%s", tokyo, rest) }
	b.must("PUT", path("/ports"), map[string]any{"proto": "tcp", "port": 22, "access": "entries"}, 200)

	// bad input is refused where it enters
	b.must("POST", path("/entries"), map[string]any{"name": "office", "ports": []any{"tcp/22"}, "fixed": []any{"not-an-address"}}, 400)
	b.must("POST", path("/entries"), map[string]any{"name": "office", "ports": []any{"tcp/22"}, "fixed": []any{"10.0.0.0/4"}}, 400)
	b.must("POST", path("/entries"), map[string]any{"name": "office", "ports": []any{"tcp/22"},
		"fixed": []any{"203.0.113.1", "203.0.113.2", "203.0.113.3", "203.0.113.4", "203.0.113.5", "203.0.113.6", "203.0.113.7"}}, 400)

	made := b.must("POST", path("/entries"), map[string]any{"name": "office", "ports": []any{"tcp/22"}, "fixed": []any{"198.51.100.7", " 198.51.100.0/24 ", "198.51.100.7"}}, 200)
	e := made["entry"].(map[string]any)
	if fmt.Sprint(e["fixed"]) != "[198.51.100.7 198.51.100.0/24]" || len(e["reported"].([]any)) != 0 {
		t.Fatalf("the new entry: %v", e)
	}
	b.must("PUT", path(""), map[string]any{"on": true, "confirm": true}, 200)
	v := b.must("GET", path(""), nil, 200)
	if st := v["entries"].([]any)[0].(map[string]any)["status"]; st == "no-address" {
		t.Errorf("an entry with fixed addresses has no address: %v", st)
	}
	st := stateOf(t, h, tokyo)
	if st.Policy == nil || len(st.Policy.Entries) != 1 || fmt.Sprint(st.Policy.Entries[0].Addrs) != "[198.51.100.7 198.51.100.0/24]" {
		t.Fatalf("what the agent gets: %+v", st.Policy)
	}

	// a report adds to the fixed ones; editing them keeps what was reported
	eid := int64(e["id"].(float64))
	if code, m := h.report(made["credential"].(string), "192.0.2.50", time.Now().UnixMilli(), true); code != 200 {
		t.Fatalf("report: %d %v", code, m)
	}
	b.must("PUT", path(fmt.Sprintf("/entries/%d", eid)), map[string]any{"fixed": []any{"2001:db8::/32"}}, 200)
	st = stateOf(t, h, tokyo)
	if got := fmt.Sprint(st.Policy.Entries[0].Addrs); got != "[2001:db8::/32 192.0.2.50]" {
		t.Errorf("after editing the fixed addresses: %s", got)
	}
	b.must("PUT", path(fmt.Sprintf("/entries/%d", eid)), map[string]any{"fixed": []any{}}, 200)
	if got := fmt.Sprint(stateOf(t, h, tokyo).Policy.Entries[0].Addrs); got != "[192.0.2.50]" {
		t.Errorf("without fixed addresses: %s", got)
	}
}
