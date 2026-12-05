package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"meridian/internal/proto"
)

// compileNow runs one round of the compile loop (tests have none).
func compileNow(t *testing.T, h *harness) {
	t.Helper()
	for _, id := range h.p.hub.takeRound() {
		if err := h.p.recompile(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	h.p.hub.roundDone()
}

// TestChangeLog: changes are logged with who made them and how, secrets redacted, failures too, reads
// not; each change leads to the revision that carried it and what the agent said; a token cannot turn
// the log off.
func TestChangeLog(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	sid := newServer(t, b, "Tokyo")
	connectAgent(t, h, sid, "203.0.113.5", false)
	compileNow(t, h)

	var made []map[string]any
	_, _, raw := b.do("POST", "/api/users", map[string]any{"name": "dora", "username": "dora", "password": "dora-secret-pass-1"})
	if err := json.Unmarshal(raw, &made); err != nil || len(made) != 1 {
		t.Fatalf("user: %s", raw)
	}
	b.must("POST", fmt.Sprintf("/api/servers/%d/forwards", sid), map[string]any{"listen_port": 30001, "target": "198.51.100.9:443"}, 201)
	b.must("POST", fmt.Sprintf("/api/servers/%d/forwards", sid), map[string]any{"listen_port": 70000, "target": "198.51.100.9:443"}, 409)
	tok := b.must("POST", "/api/tokens", map[string]any{"name": "ci", "scope": "full"}, 201)["token"].(string)
	full := h.bearer(tok)
	full.must("PATCH", fmt.Sprintf("/api/servers/%d", sid), map[string]any{"note": "rack 4"}, 200)
	b.must("GET", "/api/servers", nil, 200)
	compileNow(t, h)

	list := b.must("GET", "/api/audit/changes?limit=50", nil, 200)
	_ = list
	var changes []changeView
	_, _, raw = b.do("GET", "/api/audit/changes?limit=50", nil)
	if err := json.Unmarshal(raw, &changes); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "dora-secret-pass-1") || strings.Contains(string(raw), tok) {
		t.Fatal("a secret is in the change log")
	}
	byRoute := map[string][]changeView{}
	for _, c := range changes {
		byRoute[c.Method+" "+c.Route] = append(byRoute[c.Method+" "+c.Route], c)
	}
	for _, c := range changes {
		if c.Method == "GET" {
			t.Fatalf("a read was logged: %+v", c)
		}
	}
	u := byRoute["POST /api/users"]
	if len(u) != 1 || u[0].Channel != "browser" || !strings.Contains(string(u[0].Body), `"[redacted]"`) || !strings.Contains(string(u[0].Body), "dora") {
		t.Fatalf("user change: %+v", u)
	}
	fw := byRoute["POST /api/servers/{id}/forwards"]
	if len(fw) != 2 {
		t.Fatalf("forward changes: %+v", fw)
	}
	var ok, failed *changeView
	for i := range fw {
		if fw[i].Status >= 400 {
			failed = &fw[i]
		} else {
			ok = &fw[i]
		}
	}
	if failed == nil || failed.Error == "" || ok == nil || ok.Resources["server"] != fmt.Sprint(sid) {
		t.Fatalf("forward changes: %+v", fw)
	}
	if len(ok.Servers) != 1 || ok.Servers[0].ServerID != sid || ok.Servers[0].Rev == nil || ok.Servers[0].Outcome != "sent" {
		t.Fatalf("the forward's server outcome: %+v", ok.Servers)
	}
	tc := byRoute["PATCH /api/servers/{id}"]
	if len(tc) != 1 || tc[0].Channel != "token" || tc[0].Actor != "token ci" {
		t.Fatalf("token change: %+v", tc)
	}

	// the agent applies the revision: the change says so
	rev := ok.Servers[0].Rev.Rev
	srv, _ := h.p.serverByID(ctx, sid)
	if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Applied: &proto.Applied{Rev: stateOf(t, h, sid).Rev, OK: true, Pending: []string{"xray settings"}}}); err != nil {
		t.Fatal(err)
	}
	var one changeView
	_, _, raw = b.do("GET", fmt.Sprintf("/api/audit/changes/%d", tc[0].ID), nil)
	_ = json.Unmarshal(raw, &one)
	if len(one.Servers) != 1 || one.Servers[0].Outcome != "pending" {
		t.Fatalf("after the report: %s", raw)
	}
	var revs []revRow
	_, _, raw = b.do("GET", fmt.Sprintf("/api/servers/%d/revisions", sid), nil)
	_ = json.Unmarshal(raw, &revs)
	if len(revs) < 2 || revs[len(revs)-1].Outcome != "superseded" && revs[len(revs)-1].Rev != rev {
		t.Fatalf("revisions: %s", raw)
	}
	carried := false
	for _, v := range revs {
		for _, c := range v.Changes {
			carried = carried || c == tc[0].ID
		}
	}
	if !carried {
		t.Fatalf("no revision lists the token's change: %s", raw)
	}
	// searching
	var found []changeView
	_, _, raw = b.do("GET", "/api/audit/changes?channel=token", nil)
	_ = json.Unmarshal(raw, &found)
	if len(found) != 1 {
		t.Fatalf("by channel: %s", raw)
	}
	_, _, raw = b.do("GET", "/api/audit/changes?outcome=failed", nil)
	_ = json.Unmarshal(raw, &found)
	if len(found) != 1 || found[0].Status != 409 {
		t.Fatalf("by outcome: %s", raw)
	}

	// only a browser turns the log off; the change that does is logged
	full.must("PUT", "/api/settings", map[string]any{"audit_changes": false}, 403)
	b.must("PUT", "/api/settings", map[string]any{"audit_changes": false}, 200)
	var n int
	h.p.db.QueryRow(`SELECT COUNT(*) FROM audit_changes WHERE route = '/api/settings'`).Scan(&n)
	if n != 2 {
		t.Fatalf("settings changes logged: %d", n)
	}
	b.must("PATCH", fmt.Sprintf("/api/servers/%d", sid), map[string]any{"note": "off"}, 200)
	h.p.db.QueryRow(`SELECT COUNT(*) FROM audit_changes WHERE path LIKE '/api/servers/%' AND method = 'PATCH'`).Scan(&n)
	if n != 1 {
		t.Fatalf("logged while off: %d", n)
	}
}

// TestRedact: values named as secrets go, switches and everything else stay.
func TestRedact(t *testing.T) {
	out := redactBody([]byte(`{"name":"a","password":"x","nested":{"private_key":"k","port":1},"tokens":["a","b"],"totp":false,
		"script":"` + strings.Repeat("x", 3000) + `","cert_pem":"-----BEGIN"}`))
	for _, gone := range []string{`"x"`, `"k"`, `"a","b"`, "xxxx", "BEGIN"} {
		if strings.Contains(out, gone) {
			t.Errorf("%s kept: %s", gone, out)
		}
	}
	for _, kept := range []string{`"name":"a"`, `"port":1`, `"totp":false`, "3000 characters"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%s lost: %s", kept, out)
		}
	}
	if redactBody([]byte("not json")) != "[8 bytes, not JSON]" {
		t.Error("not JSON")
	}
}

// TestCollectionGaps: records an agent left out and reports that never came are gaps, apart from
// measured zeros; traffic is counted in full all the same.
func TestCollectionGaps(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	sid := newServer(t, b, "Tokyo")
	connectAgent(t, h, sid, "203.0.113.5", false)
	srv, _ := h.p.serverByID(ctx, sid)
	rep := func(seq int64, dropped map[string]int64) {
		srv, _ = h.p.serverByID(ctx, sid)
		if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Batch: &proto.Batch{Seq: seq, From: now() - 10, To: now(), Dropped: dropped}}); err != nil {
			t.Fatal(err)
		}
	}
	rep(1, nil)
	rep(2, map[string]int64{proto.DropDests: 12, "nonsense": 3})
	rep(5, nil) // 3 and 4 never came
	rep(5, nil) // a resend: no new gap
	var v gapsView
	_, _, raw := b.do("GET", fmt.Sprintf("/api/audit/gaps?server_id=%d", sid), nil)
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int64{}
	for _, g := range v.Gaps {
		kinds[g.Kind] = g.Lost
	}
	if len(v.Gaps) != 2 || kinds[proto.DropDests] != 12 || kinds["batches"] != 2 {
		t.Fatalf("gaps: %s", raw)
	}
	b.must("PUT", "/api/settings", map[string]any{"dest_log": false}, 200)
	_, _, raw = b.do("GET", "/api/audit/gaps", nil)
	_ = json.Unmarshal(raw, &v)
	if len(v.Off) != 1 || !strings.Contains(v.Off[0], "Destinations") {
		t.Fatalf("off: %s", raw)
	}
	_ = srv
}

// TestHealthHistory: a finding's reports, its condition stopping, a decision; a new baseline and
// scans that did not come.
func TestHealthHistory(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	ctx := context.Background()
	sid := newServer(t, b, "Tokyo")
	connectAgent(t, h, sid, "203.0.113.5", false)
	srv, _ := h.p.serverByID(ctx, sid)
	t0 := now() - 3600
	f := proto.Finding{Seq: 1, Key: "port:tcp/4444", Kind: "port", Severity: proto.SevHigh, Title: "A new port listens: 4444", At: t0, Lasting: true,
		Fix: &proto.Fix{Kind: proto.FixStopProcess, PID: 42, Start: 99, Path: "/tmp/x"}}
	h.p.ingestHealth(ctx, srv, &proto.Health{ID: "base1", BaselineAt: t0 - 60, ScannedAt: t0, Findings: []proto.Finding{f}, Active: []string{f.Key}})
	h.p.ingestHealth(ctx, srv, &proto.Health{ID: "base1", BaselineAt: t0 - 60, ScannedAt: t0 + 300, Active: []string{}})       // gone
	h.p.ingestHealth(ctx, srv, &proto.Health{ID: "base1", BaselineAt: t0 - 60, ScannedAt: t0 + 3000, Active: []string{f.Key}}) // a gap; holds again
	var rid int64
	h.p.db.QueryRow(`SELECT id FROM risks WHERE server_id = ?`, sid).Scan(&rid)
	b.must("POST", fmt.Sprintf("/api/risks/%d/decide", rid), map[string]any{"decision": "acknowledged"}, 200)
	h.p.ingestHealth(ctx, srv, &proto.Health{ID: "base2", BaselineAt: t0 + 3100, ScannedAt: t0 + 3100, Active: []string{}}) // a new baseline

	var evs []riskEventRow
	_, _, raw := b.do("GET", fmt.Sprintf("/api/servers/%d/health/history", sid), nil)
	if err := json.Unmarshal(raw, &evs); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range evs {
		got[e.Kind]++
		if e.Kind == "found" && !strings.Contains(string(e.Evidence), `"pid":42`) {
			t.Errorf("evidence: %s", e.Evidence)
		}
	}
	for k, n := range map[string]int{"found": 1, "gone": 2, "holds": 1, "decided": 1, "baseline": 2, "scan_gap": 1} {
		if got[k] != n {
			t.Errorf("%s: %d, want %d (%v)", k, got[k], n, got)
		}
	}
	var v gapsView
	_, _, raw = b.do("GET", "/api/audit/gaps?kind=health", nil)
	_ = json.Unmarshal(raw, &v)
	if len(v.Gaps) != 1 {
		t.Fatalf("health gap: %s", raw)
	}
}

// TestSharedAnswers: viewers asking at once share one computation; after the moment passes, the
// next viewer gets a fresh one.
func TestSharedAnswers(t *testing.T) {
	h := newHarness(t)
	old := sharedMax
	sharedMax = 300 * time.Millisecond
	defer func() { sharedMax = old }()
	var calls atomic.Int32
	slow := h.p.sharedGET(func(w http.ResponseWriter, r *http.Request, a *Account) error {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond)
		writeJSON(w, http.StatusOK, map[string]int32{"n": calls.Load()})
		return nil
	})
	acct := &Account{ID: 1, Role: "owner"}
	get := func() string {
		rec := &recorder{header: http.Header{}, status: http.StatusOK}
		r, _ := http.NewRequest("GET", "/api/overview", nil)
		if err := slow(rec, r, acct); err != nil {
			t.Error(err)
		}
		return rec.buf.String()
	}
	var wg sync.WaitGroup
	answers := make([]string, 8)
	for i := range answers {
		wg.Add(1)
		go func(i int) { defer wg.Done(); answers[i] = get() }(i)
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("8 viewers at once computed %d times", calls.Load())
	}
	for _, a := range answers {
		if a != answers[0] {
			t.Fatalf("different answers: %v", answers)
		}
	}
	time.Sleep(time.Second)
	get()
	if calls.Load() != 2 {
		t.Fatalf("a stale answer was served: %d", calls.Load())
	}
}

// TestForwardAttribution: a user's rule's traffic keeps its user, authorization and what the rule
// was after the rule is removed.
func TestForwardAttribution(t *testing.T) {
	h, owner, sid, alice, _ := fwdSetup(t)
	g := id(owner.must("POST", "/api/forward-grants", map[string]any{"user_id": alice, "server_id": sid}, 201)["id"])
	a := h.browser()
	a.login("alice", "alice-password-1")
	r := a.must("POST", "/api/portal/forwards", map[string]any{"grant_id": g, "target": "198.51.100.7:443", "name": "web"}, 201)
	fwdReport(t, h, sid, 1, proto.FwdTraffic{ID: id(r["id"]), Up: 10, Down: 20, Conns: 1})
	a.must("DELETE", fmt.Sprintf("/api/portal/forwards/%d", id(r["id"])), nil, 200)
	fwdReport(t, h, sid, 2, proto.FwdTraffic{ID: id(r["id"]), Up: 1, Down: 2})
	var v fwdUsageView
	_, _, raw := owner.do("GET", fmt.Sprintf("/api/forward-usage?user_id=%d", alice), nil)
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Rows) != 1 || v.Rows[0].Rule != "web" || !v.Rows[0].Removed || v.Rows[0].GrantID != g || v.Rows[0].UserID != alice ||
		v.Rows[0].Up+v.Rows[0].Down != 33 || len(v.Grants) != 1 || v.Grants[0].Used != 33 {
		t.Fatalf("usage: %s", raw)
	}
}
