package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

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
	if !strings.Contains(body, "Speed tests are not allowed") || !strings.Contains(body, "Category: Speed tests") || !strings.Contains(body, "Demo") {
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
