package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
)

// TestBlockPage: the block page is off by default and turning it on asks to confirm; it needs an
// https page (the panel's or the supervisor's own); the general settings never change it. Once on,
// a server whose agent can do it gets the page and its categories, its protocols' blocked sites
// send their web pages (TCP 80, 443) to the two block-page outbounds - blackholes as sent - and
// everything else to the blackhole; an older agent's server gets none of it.
func TestBlockPage(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	newer := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.9"}, 201)["server"].(map[string]any)["id"])
	older := id(b.must("POST", "/api/servers", map[string]any{"name": "Osaka", "address": "203.0.113.10"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, newer, "203.0.113.9", proto.Caps{Systemd: true, Nftables: true, BlockPage: true})
	helloCaps(t, h, older, "203.0.113.10", proto.Caps{Systemd: true, Nftables: true})
	node := id(b.must("POST", fmt.Sprintf("/api/servers/%d/nodes", newer), map[string]any{"kind": "vless", "blocked_sites": []string{"speedtest.net", "example.org"}}, 201)["id"])
	b.must("POST", fmt.Sprintf("/api/servers/%d/nodes", older), map[string]any{"kind": "vless", "blocked_sites": []string{"speedtest.net"}}, 201)

	v := b.must("GET", "/api/block-page", nil, 200)
	if v["settings"].(map[string]any)["on"] != false || v["ready"].(float64) != 1 || fmt.Sprint(v["waiting"]) != "[Osaka]" {
		t.Fatalf("at first: %v", v)
	}
	if c := v["categories"].([]any)[0].(map[string]any); c["id"] != "speedtest" || !strings.Contains(fmt.Sprint(c["domains"]), "speedtest.net") {
		t.Errorf("the category: %v", c)
	}

	// no https address yet; no confirmation; bad pages
	b.must("PUT", "/api/block-page", map[string]any{"on": true, "confirm": true}, 400)
	set := h.p.settings()
	set.PublicURL = "https://panel.example.com"
	if err := h.p.saveSettings(set); err != nil {
		t.Fatal(err)
	}
	b.must("PUT", "/api/block-page", map[string]any{"on": true}, 400)
	for _, bad := range []string{"http://example.com/b", "https://u:p@example.com/", "javascript:alert(1)", "https://exa mple.com/", "https://example.com/\"><script>"} {
		b.must("PUT", "/api/block-page", map[string]any{"url": bad}, 400)
	}
	b.must("PUT", "/api/block-page", map[string]any{"reasons": map[string]any{"nope": "x"}}, 400)
	ro := h.bearer(b.must("POST", "/api/tokens", map[string]any{"name": "r", "scope": "read"}, 201)["token"].(string))
	if code, _, _ := ro.do("PUT", "/api/block-page", map[string]any{"on": true, "confirm": true}); code != 403 {
		t.Errorf("a read-only token changed it: %d", code)
	}
	// the general settings never turn it on
	all := b.must("GET", "/api/settings", nil, 200)
	all["block_page"] = map[string]any{"on": true, "url": "https://evil.example/"}
	b.must("PUT", "/api/settings", all, 200)
	if h.p.settings().BlockPage.On {
		t.Fatal("the general settings turned the block page on")
	}

	v = b.must("PUT", "/api/block-page", map[string]any{"on": true, "confirm": true, "reasons": map[string]any{"speedtest": " No speed tests here. "}}, 200)
	if v["page_url"] != "https://panel.example.com/blocked" || v["settings"].(map[string]any)["reasons"].(map[string]any)["speedtest"] != "No speed tests here." {
		t.Errorf("on: %v", v)
	}

	st, err := h.p.compileServer(t.Context(), newer)
	if err != nil {
		t.Fatal(err)
	}
	if st.BlockPage == nil || st.BlockPage.URL != "https://panel.example.com/blocked" || len(st.BlockPage.Categories["speedtest"]) == 0 {
		t.Fatalf("the state: %+v", st.BlockPage)
	}
	var base struct {
		Outbounds []map[string]any `json:"outbounds"`
		Routing   struct {
			Rules []map[string]any `json:"rules"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(st.Xray.Base, &base); err != nil {
		t.Fatal(err)
	}
	outs := map[string]string{}
	for _, o := range base.Outbounds {
		outs[fmt.Sprint(o["tag"])] = fmt.Sprint(o["protocol"])
	}
	if outs[proto.BlockPageHTTPTag] != "blackhole" || outs[proto.BlockPageTLSTag] != "blackhole" {
		t.Errorf("outbounds: %v", outs)
	}
	got := map[string]string{}
	for _, r := range base.Routing.Rules {
		if tag := fmt.Sprint(r["ruleTag"]); strings.HasPrefix(tag, fmt.Sprintf("sites-n%d", node)) {
			got[tag] = fmt.Sprintf("%v %v %v", r["network"], r["port"], r["outboundTag"])
		}
	}
	want := map[string]string{
		fmt.Sprintf("sites-n%d-80", node):  "tcp 80 " + proto.BlockPageHTTPTag,
		fmt.Sprintf("sites-n%d-443", node): "tcp 443 " + proto.BlockPageTLSTag,
		fmt.Sprintf("sites-n%d", node):     "<nil> <nil> block",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("rules: %v", got)
	}

	// an older agent: only blocked
	st, err = h.p.compileServer(t.Context(), older)
	if err != nil {
		t.Fatal(err)
	}
	if st.BlockPage != nil || strings.Contains(string(st.Xray.Base), "block-page") {
		t.Errorf("an older agent got the block page: %s", st.Xray.Base)
	}

	// off again: only blocked everywhere
	b.must("PUT", "/api/block-page", map[string]any{"on": false}, 200)
	if st, _ = h.p.compileServer(t.Context(), newer); st.BlockPage != nil || strings.Contains(string(st.Xray.Base), "block-page") {
		t.Error("still on after turning it off")
	}
}

// TestBlockedPage: the built-in page says why, in the visitor's language, in the supervisor's words
// when there are some (escaped), with no script allowed and nothing about who asks.
func TestBlockedPage(t *testing.T) {
	h := newHarness(t)
	set := h.p.settings()
	set.SiteTitle = "Demo"
	set.BlockPage.Reasons = map[string]string{"other": "<script>alert(1)</script> Not here."}
	if err := h.p.saveSettings(set); err != nil {
		t.Fatal(err)
	}
	get := func(q, lang string) (string, http.Header) {
		req, _ := http.NewRequest("GET", h.srv.URL+"/blocked"+q, nil)
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", q, resp.StatusCode)
		}
		return string(raw), resp.Header
	}
	body, hd := get("?c=speedtest", "en-US,en;q=0.9")
	if !strings.Contains(body, "Speed tests are not allowed") || !strings.Contains(body, `<span class="tag">Speed tests</span>`) || !strings.Contains(body, "Demo") {
		t.Errorf("english:\n%s", body)
	}
	if !strings.Contains(hd.Get("Content-Security-Policy"), "default-src 'none'") || hd.Get("Cache-Control") != "no-store" {
		t.Errorf("headers: %v", hd)
	}
	if body, _ = get("?c=speedtest", "zh-CN,zh;q=0.9"); !strings.Contains(body, "本服务不允许测速") {
		t.Errorf("simplified:\n%s", body)
	}
	if body, _ = get("?c=speedtest&lang=zh-Hant", ""); !strings.Contains(body, "本服務不允許測速") {
		t.Errorf("traditional:\n%s", body)
	}
	body, _ = get("?c=<b>x</b>", "")
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") || strings.Contains(body, "<b>x") {
		t.Errorf("not escaped:\n%s", body)
	}
}

// TestBlockedPageLook: the page is in the site's look and logo, shares the users' page's frame, has
// language links that keep only a known category, and no script.
func TestBlockedPageLook(t *testing.T) {
	h := newHarness(t)
	owner := h.browser()
	owner.login("owner", "owner-password-1")
	get := func(q string) (string, http.Header) {
		t.Helper()
		resp, err := http.Get(h.srv.URL + "/blocked" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", q, resp.StatusCode)
		}
		if strings.Contains(strings.ToLower(string(raw)), "<script") || strings.Contains(string(raw), "<no value>") {
			t.Errorf("%s: a script or a hole:\n%s", q, raw)
		}
		return string(raw), resp.Header
	}
	body, hd := get("?c=speedtest")
	if csp := hd.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("csp: %q", csp)
	}
	if !strings.Contains(body, `class="look-romance"`) || !strings.Contains(body, `--page:#fbf0f2`) || !strings.Contains(body, string(pageFrame)) ||
		!strings.Contains(body, markStill("rose")) || !strings.Contains(body, `href="?c=speedtest&amp;lang=zh-Hans"`) || !strings.Contains(body, `aria-current="page">English`) {
		t.Errorf("romance:\n%s", body)
	}
	// a category the page does not know is never echoed into the links
	if body, _ = get(`?c=%3Cb%3Ex%3C/b%3E&lang=en`); !strings.Contains(body, `href="?lang=zh-Hans"`) || strings.Contains(body, "<b>x") {
		t.Errorf("unknown category:\n%s", body)
	}
	owner.must("PUT", "/api/settings", map[string]any{"default_tone": "umbrella", "logo_mark": "umbrella"}, 200)
	if body, _ = get("?c=speedtest"); !strings.Contains(body, `class="look-umbrella"`) || !strings.Contains(body, `--page:#0a0a0b`) || !strings.Contains(body, markStill("umbrella")) {
		t.Errorf("umbrella:\n%s", body)
	}
	owner.must("PUT", "/api/settings", map[string]any{"default_tone": "auto"}, 200)
	if body, _ = get(""); !strings.Contains(body, `class="look-auto"`) || !strings.Contains(body, `@media (prefers-color-scheme:light)`) {
		t.Errorf("auto:\n%s", body)
	}
	req, _ := http.NewRequest("PUT", h.srv.URL+"/api/settings/logo", strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8"/></svg>`))
	req.Header.Set("Content-Type", "image/svg+xml")
	req.Header.Set("X-Meridian", "1")
	resp, err := owner.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("logo upload: %d", resp.StatusCode)
	}
	if body, _ = get("?c=speedtest"); !strings.Contains(body, `<img class="mark" src="data:image/svg`) {
		t.Errorf("uploaded logo:\n%s", body)
	}
}

// TestBlockedPageVisitor: the server gets a key for the panel's own page only; a link its agent
// signed shows that user their own name and figures, in every language and kept by the language
// links; a link with another signature, category, server or end, a deleted server, a guest's or
// another supervisor's user, or a bad shape shows nobody - and is not kept in the links.
func TestBlockedPageVisitor(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	srvID := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.9"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, srvID, "203.0.113.9", proto.Caps{Systemd: true, Nftables: true, BlockPage: true})
	var made []map[string]any
	_, _, raw := b.do("POST", "/api/users", map[string]any{"name": "Alice Example", "quota": 10 << 30})
	if err := json.Unmarshal(raw, &made); err != nil || len(made) != 1 {
		t.Fatalf("user: %s", raw)
	}
	sub := id(made[0]["id"])
	set := h.p.settings()
	set.PublicURL = "https://panel.example.com"
	if err := h.p.saveSettings(set); err != nil {
		t.Fatal(err)
	}
	b.must("PUT", "/api/block-page", map[string]any{"on": true, "confirm": true}, 200)
	st, err := h.p.compileServer(t.Context(), srvID)
	if err != nil {
		t.Fatal(err)
	}
	bp := st.BlockPage
	if bp == nil || bp.Server != srvID || len(bp.Key) < 16 {
		t.Fatalf("the state: %+v", bp)
	}

	get := func(q string) string {
		t.Helper()
		resp, err := http.Get(h.srv.URL + "/blocked" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}
	end := time.Now().Unix() + proto.BlockWhoTTL
	good := proto.BlockWho(bp.Key, srvID, sub, end, "speedtest")
	body := get("?c=speedtest&u=" + good)
	if !strings.Contains(body, "Alice Example") || !strings.Contains(body, "used of 10") || !strings.Contains(body, "Your account") ||
		!strings.Contains(body, "lang=zh-Hant&amp;u="+good+`"`) {
		t.Errorf("signed:\n%s", body)
	}
	if body = get("?c=speedtest&lang=zh-Hans&u=" + good); !strings.Contains(body, "你的账号") || !strings.Contains(body, "Alice Example") {
		t.Errorf("simplified:\n%s", body)
	}
	for name, u := range map[string]string{
		"other category": proto.BlockWho(bp.Key, srvID, sub, end, ""),
		"other key":      proto.BlockWho("another-key-0123456789", srvID, sub, end, "speedtest"),
		"other user":     proto.BlockWho(bp.Key, srvID, sub+1, end, "speedtest"),
		"other server":   proto.BlockWho(bp.Key, srvID+1, sub, end, "speedtest"),
		"ended":          proto.BlockWho(bp.Key, srvID, sub, time.Now().Unix()-1, "speedtest"),
		"too far":        proto.BlockWho(bp.Key, srvID, sub, time.Now().Unix()+3*proto.BlockWhoTTL, "speedtest"),
		"shape":          good + ".1",
		"negative":       strings.Replace(good, fmt.Sprint(sub), "-1", 1),
	} {
		if body := get("?c=speedtest&u=" + url.QueryEscape(u)); strings.Contains(body, "Alice") || strings.Contains(body, "Your account") || strings.Contains(body, "u=") {
			t.Errorf("%s: shown or kept", name)
		}
	}
	// another supervisor's user, signed by this server's key: nobody
	if _, err := h.p.db.Exec(`INSERT INTO accounts (username, display_name, role, password_hash, created_at) VALUES ('other', 'Other', 'owner', 'x', 1)`); err != nil {
		t.Fatal(err)
	}
	var other int64
	if err := h.p.db.QueryRow(`SELECT id FROM accounts WHERE username = 'other'`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	var mine int64
	if err := h.p.db.QueryRow(`SELECT account_id FROM subs WHERE id = ?`, sub).Scan(&mine); err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.db.Exec(`UPDATE subs SET account_id = ? WHERE id = ?`, other, sub); err != nil {
		t.Fatal(err)
	}
	if body = get("?c=speedtest&u=" + good); strings.Contains(body, "Alice") {
		t.Error("another supervisor's user shown")
	}
	if _, err := h.p.db.Exec(`UPDATE subs SET account_id = ? WHERE id = ?`, mine, sub); err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.db.Exec(`UPDATE servers SET deleted_at = 1 WHERE id = ?`, srvID); err != nil {
		t.Fatal(err)
	}
	if body = get("?c=speedtest&u=" + good); strings.Contains(body, "Alice") {
		t.Error("a deleted server's link shown")
	}
	if _, err := h.p.db.Exec(`UPDATE servers SET deleted_at = 0 WHERE id = ?`, srvID); err != nil {
		t.Fatal(err)
	}
	// the supervisor's own page: no key, as the link would leave the panel
	b.must("PUT", "/api/block-page", map[string]any{"url": "https://own.example.com/blocked"}, 200)
	if st, _ = h.p.compileServer(t.Context(), srvID); st.BlockPage == nil || st.BlockPage.Key != "" || st.BlockPage.Server != 0 {
		t.Errorf("own page got a key: %+v", st.BlockPage)
	}
}

// TestBlockCategories: every kind has a name and reason in both Chinese catalogs, domains the agent
// accepts, no domain in two kinds, at most the agent's 500 in all, and the page shows each by name.
func TestBlockCategories(t *testing.T) {
	domainRE := regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	seen, n := map[string]string{}, 0
	for _, c := range blockCategories() {
		for _, lang := range []string{"zh-Hans", "zh-Hant"} {
			if blockedWords[lang][c.ID] == "" || blockedWords[lang]["reason:"+c.ID] == "" {
				t.Errorf("%s: no %s words", c.ID, lang)
			}
		}
		if c.Name == "" || c.Reason == "" || len(c.Domains) == 0 {
			t.Errorf("%s: incomplete", c.ID)
		}
		for _, d := range c.Domains {
			if !domainRE.MatchString(d) {
				t.Errorf("%s: %q is not a domain", c.ID, d)
			}
			if o, dup := seen[d]; dup {
				t.Errorf("%s in %s and %s", d, o, c.ID)
			}
			seen[d] = c.ID
			n++
		}
	}
	if n > 500 {
		t.Errorf("%d domains: the agent takes 500", n)
	}
	h := newHarness(t)
	for _, c := range blockCategories() {
		resp, err := http.Get(h.srv.URL + "/blocked?lang=zh-Hans&c=" + c.ID)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(raw), `<span class="tag">`+blockedWords["zh-Hans"][c.ID]+`</span>`) || !strings.Contains(string(raw), blockedWords["zh-Hans"]["reason:"+c.ID]) {
			t.Errorf("%s: not shown", c.ID)
		}
	}
}

// TestBlockKinds: the supervisor turns a built-in kind of site off, gives one more sites or fewer, and
// adds kinds of their own; the servers get them as set, the page names an own kind by its name with
// its reason (escaped), and bad kinds are refused with what to do.
func TestBlockKinds(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	srv := id(b.must("POST", "/api/servers", map[string]any{"name": "Tokyo", "address": "203.0.113.9"}, 201)["server"].(map[string]any)["id"])
	helloCaps(t, h, srv, "203.0.113.9", proto.Caps{Systemd: true, Nftables: true, BlockPage: true})
	set := h.p.settings()
	set.PublicURL = "https://panel.example.com"
	set.SiteTitle = "Demo"
	if err := h.p.saveSettings(set); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []any{
		[]any{map[string]any{"id": "Bad Name", "name": "x", "add": []string{"a.example"}}},
		[]any{map[string]any{"id": "other", "name": "x", "add": []string{"a.example"}}},
		[]any{map[string]any{"id": "streaming", "add": []string{"a.example"}}},                    // no name
		[]any{map[string]any{"id": "streaming", "name": "Streaming"}},                             // no site
		[]any{map[string]any{"id": "streaming", "name": "Streaming", "add": []string{"1.2.3.4"}}}, // an address
		[]any{map[string]any{"id": "torrent", "off": true}, map[string]any{"id": "torrent"}},      // twice
	} {
		b.must("PUT", "/api/block-page", map[string]any{"kinds": bad}, 400)
	}
	many := []string{}
	for i := range 199 {
		many = append(many, fmt.Sprintf("s%d.example", i))
	}
	tooMany := []any{}
	for i := range 3 {
		tooMany = append(tooMany, map[string]any{"id": fmt.Sprintf("k%d", i), "name": "K", "add": many})
	}
	b.must("PUT", "/api/block-page", map[string]any{"kinds": tooMany}, 400) // more sites than an agent takes

	v := b.must("PUT", "/api/block-page", map[string]any{
		"on": true, "confirm": true,
		"kinds": []any{
			map[string]any{"id": "gambling", "off": true},
			map[string]any{"id": "speedtest", "add": []string{"https://Speed.Example/test", "speed.example"}, "drop": []string{"fast.com", "not-there.example"}},
			map[string]any{"id": "adult"}, // as built: not kept
			map[string]any{"id": "streaming", "name": " Streaming ", "add": []string{"video.example"}},
		},
		"reasons": map[string]any{"streaming": "<b>Video</b> takes too much."},
	}, 200)
	kinds := v["settings"].(map[string]any)["kinds"].([]any)
	if len(kinds) != 3 {
		t.Fatalf("kinds kept: %v", kinds)
	}
	byID := map[string]map[string]any{}
	for _, c := range v["categories"].([]any) {
		byID[c.(map[string]any)["id"].(string)] = c.(map[string]any)
	}
	if byID["gambling"]["off"] != true || byID["streaming"]["name"] != "Streaming" || byID["streaming"]["builtin"] != false {
		t.Errorf("categories: %v", byID)
	}
	ds := fmt.Sprint(byID["speedtest"]["domains"])
	if !strings.Contains(ds, "speed.example") || strings.Contains(ds, "fast.com") || strings.Count(ds, "speed.example") != 1 {
		t.Errorf("speed tests: %s", ds)
	}

	st, err := h.p.compileServer(t.Context(), srv)
	if err != nil {
		t.Fatal(err)
	}
	if st.BlockPage == nil || st.BlockPage.Categories["gambling"] != nil || fmt.Sprint(st.BlockPage.Categories["streaming"]) != "[video.example]" {
		t.Fatalf("the state: %+v", st.BlockPage)
	}

	get := func(q string) string {
		resp, err := http.Get(h.srv.URL + "/blocked" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}
	body := get("?c=streaming&lang=en")
	if !strings.Contains(body, `<span class="tag">Streaming</span>`) || !strings.Contains(body, "&lt;b&gt;Video&lt;/b&gt; takes too much.") ||
		!strings.Contains(body, "Demo has blocked your visit to this page") || !strings.Contains(body, "Why?") || !strings.Contains(body, "Hello!") {
		t.Errorf("own kind's page: %s", body)
	}
	// a kind turned off is any other blocked site
	if body = get("?c=gambling&lang=zh-Hans"); !strings.Contains(body, `<span class="tag">已拦截</span>`) || !strings.Contains(body, "Demo 阻断了您对此网页的访问") || !strings.Contains(body, "为什么？") {
		t.Errorf("a kind turned off: %s", body)
	}

	// a kind taken away takes its words with it
	v = b.must("PUT", "/api/block-page", map[string]any{"kinds": []any{}}, 200)
	if rs, _ := v["settings"].(map[string]any)["reasons"].(map[string]any); rs["streaming"] != nil {
		t.Errorf("the words of a kind that is gone: %v", v["settings"])
	}
}
