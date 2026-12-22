package panel

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"meridian/internal/proto"
)

// outside are the operations left out of TestNoInternalErrors: they ask other services, or end what
// the test runs on.
var outside = regexp.MustCompile(`^(POST /api/(login.*|logout|portal/logout|update/.*|backups.*|external-sources.*|external-nodes/\{id\}/check|` +
	`servers/\{id\}/listening/check|settings/notify/.*|settings/cloudflare/test)|PUT /api/settings/(ip-database|cloudflare)|\w+ /mcp)$`)

// oddBody makes a request body for a type: every field set, with a word, a number and a switch of the
// caller's choosing.
func oddBody(t reflect.Type, word string, num int64, on bool, depth int) any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == reflect.TypeOf(json.RawMessage{}) || depth > 4 {
		return map[string]any{}
	}
	switch t.Kind() {
	case reflect.String:
		return word
	case reflect.Bool:
		return on
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return num
	case reflect.Slice, reflect.Array:
		return []any{oddBody(t.Elem(), word, num, on, depth+1)}
	case reflect.Map:
		key := word
		if t.Key().Kind() != reflect.String {
			key = strconv.FormatInt(num, 10)
		}
		return map[string]any{key: oddBody(t.Elem(), word, num, on, depth+1)}
	case reflect.Struct:
		out := map[string]any{}
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.Anonymous && name == "" {
				if m, ok := oddBody(f.Type, word, num, on, depth).(map[string]any); ok {
					for k, v := range m {
						out[k] = v
					}
				}
				continue
			}
			if name == "" || name == "-" || !f.IsExported() {
				continue
			}
			out[name] = oddBody(f.Type, word, num, on, depth+1)
		}
		out["confirm"] = true
		return out
	}
	return nil
}

// logBuffer is the panel's log during a test.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.b.String()
	l.b.Reset()
	return s
}

func captureLog(t *testing.T) *logBuffer {
	l, old := &logBuffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(l, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return l
}

// refused finds statements PostgreSQL did not take for how they are written or for a value's type
// (error classes 42 and 22), also where the caller went on without them. They are logged with
// MERIDIAN_DB_DEBUG=1.
var refused = regexp.MustCompile(`postgres (statement|query) failed.*SQLSTATE (42|22)\w{3}`)

// someOfEverything is a panel with two servers, users and one of most things, the supervisor's
// browser and the browser of the user "alice".
func someOfEverything(t *testing.T) (h *harness, b, alice *client) {
	t.Helper()
	h = newHarness(t)
	b = h.browser()
	b.login("owner", "owner-password-1")
	made := func(path string, body any) {
		t.Helper()
		if code, _, raw := b.do("POST", path, body); code >= 300 {
			t.Fatalf("POST %s: %d %s", path, code, raw)
		}
	}
	made("/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.1", "protocols": []string{"vless", "shadowsocks", "hysteria2", "wireguard"}})
	made("/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.2", "protocols": []string{"vless"}})
	caps := proto.Caps{Systemd: true, Nftables: true, UserForwards: true, NetMon: true, HostAllow: true, Tune: true, Solo: true, Certs: true}
	helloCaps(t, h, 1, "203.0.113.1", caps)
	helloCaps(t, h, 2, "203.0.113.2", caps)
	made("/api/users", map[string]any{"name": "Alice", "username": "alice", "password": "alice-password-1", "quota": 1 << 30})
	made("/api/users", map[string]any{"name": "Bob"})
	made("/api/plans", map[string]any{"name": "Basic"})
	made("/api/blocks", map[string]any{"ip": "198.51.100.0/24"})
	made("/api/tokens", map[string]any{"name": "script", "scope": "read"})
	made("/api/servers/1/forwards", map[string]any{"target": "198.51.100.9:443", "name": "one"})
	made("/api/forward-grants", map[string]any{"user_id": 1, "server_id": 1})
	made("/api/ping-monitors", map[string]any{"name": "DNS", "kind": "icmp", "target": "198.51.100.8"})
	healthReport(t, h, 1, &proto.Health{ID: "b1", BaselineAt: now() - 600, ScannedAt: now(), Findings: []proto.Finding{
		{Seq: 1, Key: "miner:/tmp/x", Kind: "miner", Severity: "critical", Title: "A miner", At: now(), Lasting: true},
		{Seq: 2, Key: "port:tcp:4444", Kind: "port", Severity: "warning", Title: "A port", At: now()}},
		Active: []string{"miner:/tmp/x"}})
	netReport(t, h, 1, 1, &proto.NetLive{On: true}, nil)

	alice = h.browser()
	alice.login("alice", "alice-password-1")
	return h, b, alice
}

// TestNoInternalErrors calls every documented operation on a panel with some of everything, with
// what a page sends and with nonsense. Whatever comes, the answer says what is wrong: an "internal
// error" is a bug - often a statement one of the two databases does not take (run it with
// MERIDIAN_TEST_PG too).
func TestNoInternalErrors(t *testing.T) {
	log := captureLog(t)
	h, b, alice := someOfEverything(t)

	// signIn lets one of them in again whatever the calls did to their password
	signIn := func(who *client) {
		t.Helper()
		h.p.limiter.mu.Lock()
		clear(h.p.limiter.m)
		h.p.limiter.mu.Unlock()
		name, set := "owner", `UPDATE accounts SET password_hash = ?, totp_secret = '' WHERE id = 1`
		if who == alice {
			name, set = "alice", `UPDATE subs SET password_hash = ?, login = 'alice', paused = 0, expires_at = 0 WHERE id = 1`
		}
		hash, err := hashPassword(name + "-password-1")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.p.db.Exec1(set, hash); err != nil {
			t.Fatal(err)
		}
		who.login(name, name+"-password-1")
	}

	seen := map[string]bool{}
	call := func(op opDoc, query string, body any) {
		who := b
		if op.Scope == "user" {
			who = alice
		}
		path := regexp.MustCompile(`\{(\w+)\}`).ReplaceAllStringFunc(op.Path, func(m string) string {
			if m == "{id}" || m == "{entry}" {
				return "1"
			}
			return "x"
		})
		log.take()
		code, answer := request(t, who, op.Method, path+query, body)
		if code == http.StatusUnauthorized { // the call before it signed everybody out
			signIn(who)
			log.take()
			code, answer = request(t, who, op.Method, path+query, body)
		}
		said := log.take()
		if k := op.Method + " " + op.Path; (code == http.StatusInternalServerError || refused.MatchString(said)) && !seen[k] {
			seen[k] = true
			sent, _ := json.Marshal(body)
			t.Errorf("%s%s %.300s: %d %s\n%.1500s", k, query, sent, code, answer, said)
		}
	}
	each := func(f func(op opDoc), methods ...string) {
		for _, op := range apiOps {
			for _, m := range methods {
				if op.Method == m && !outside.MatchString(m+" "+op.Path) {
					f(op)
				}
			}
		}
	}
	reads := func() {
		each(func(op opDoc) {
			call(op, "", nil)
			for _, q := range op.Query {
				values := []string{"1", "a%00%27%25_b%ff", "-5"}
				values = append(values, q.Enum...)
				for _, v := range values {
					call(op, "?"+q.Name+"="+v, nil)
				}
			}
		}, "GET")
	}
	reads()
	each(func(op opDoc) {
		call(op, "", nil)
		call(op, "", map[string]any{})
		if op.Body != nil {
			bt := reflect.TypeOf(op.Body)
			for _, v := range []struct {
				word string
				num  int64
				on   bool
			}{{"x", 1, true}, {"a\x00'%_é", -1, false}, {"", 0, false}, {strings.Repeat("长", 3000), 1 << 62, true}, {"203.0.113.7", 2, true}} {
				call(op, "", oddBody(bt, v.word, v.num, v.on, 0))
			}
		}
	}, "PUT", "PATCH", "POST")
	reads() // what the calls above left behind is still readable
	each(func(op opDoc) {
		if op.Path != "/api/users/{id}" {
			call(op, "", nil)
		}
	}, "DELETE")
	b.must("DELETE", "/api/users/1", nil, 200)
}

// request is client.do without its fixed ideas about the body and the answer.
func request(t *testing.T, c *client, method, path string, body any) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.h.srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Meridian", "1")
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	return resp.StatusCode, string(raw)
}

// TestJobsRun: what the panel does by itself - on an old panel, where there is something to clean up,
// to end and to start over - goes through on both databases. Nobody sees these fail but the log.
func TestJobsRun(t *testing.T) {
	h, _, _ := someOfEverything(t)
	p, ctx, db := h.p, t.Context(), h.p.db
	long := now() - 400*86400
	for _, q := range []string{
		`UPDATE subs SET reset_day = 1, cycle_start = 1, cycle_up = 5, quota = 4, expires_at = 5`,
		`UPDATE servers SET cycle_start = 1, last_seen_at = 5, online = 1`,
		`UPDATE ip_blocks SET expires_at = 5`,
		`UPDATE fwd_grants SET expires_at = 5`,
		`UPDATE events SET ts = 5`,
		`UPDATE user_sessions SET expires_at = 5`,
	} {
		if _, err := db.Exec1(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	p.startedAt = long
	log := captureLog(t)
	var last time.Time
	for _, j := range []struct {
		name string
		run  func()
	}{
		{"markOffline", func() { p.markOffline(ctx) }},
		{"expireBlocks", func() { p.expireBlocks(ctx) }},
		{"allowlistJob", func() { p.allowlistJob(ctx) }},
		{"shellJob", func() { p.shellJob(ctx) }},
		{"policyJob", func() { p.policyJob(ctx) }},
		{"updateResult", func() { p.updateResult(ctx) }},
		{"limitEvents", func() { p.limitEvents(ctx) }},
		{"staleScans", func() { p.staleScans(ctx) }},
		{"sourcesJob", func() { p.sourcesJob(ctx) }},
		{"notifyTick", func() { p.notifyTick(ctx) }},
		{"pingJob", func() { p.pingJob(ctx, &last) }},
		{"sampleUptime", func() { p.sampleUptime(ctx) }},
		{"resetCycles", func() { p.resetCycles(ctx) }},
		{"fwdGrantJob", func() { p.fwdGrantJob(ctx) }},
		{"relayJob", func() { p.relayJob(ctx) }},
		{"retention", func() { p.retention(ctx) }},
		{"pruneMirror", func() { p.pruneMirror(ctx) }},
		{"backfillSites", func() { p.backfillSites(ctx) }},
		{"compileAll", func() { _ = p.compileAll(ctx) }},
	} {
		j.run()
		if said := log.take(); strings.Contains(said, "level=ERROR") || refused.MatchString(said) {
			t.Errorf("%s: %.1500s", j.name, said)
		}
	}
	count := func(q string) (n int) {
		if err := db.QueryRow(q).Scan(&n); err != nil {
			t.Errorf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT COUNT(*) FROM events WHERE ts = 5`); n != 0 {
		t.Errorf("%d old events are still there", n)
	}
	if n := count(`SELECT COUNT(*) FROM ip_blocks`); n != 0 {
		t.Errorf("%d blocks outlived their time", n)
	}
	if n := count(`SELECT COUNT(*) FROM user_sessions`); n != 0 {
		t.Errorf("%d ended sessions are still there", n)
	}
	if n := count(`SELECT COUNT(*) FROM subs WHERE cycle_up > 0`); n != 0 {
		t.Errorf("%d users' data did not start over", n)
	}
}

// takeDirty lists the servers waiting to be compiled, and forgets them.
func (h *hub) takeDirty() []int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make([]int64, 0, len(h.dirty))
	for id := range h.dirty {
		ids = append(ids, id)
	}
	h.dirty = map[int64]bool{}
	return ids
}
