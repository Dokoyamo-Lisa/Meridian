package panel

import (
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"meridian/internal/proto"
)

// The block page: web pages of the protocols' and users' blocked sites (blocksites.go) go to a page
// that says why, once the supervisor turns it on. The panel routes a blocked site's TCP port 80 and
// 443 to two outbounds of their own, sent as blackholes; on its own server the agent turns them into
// redirects to its block-page service (internal/agent/blockpage), which answers every request with a
// redirect here - over HTTPS with a certificate of its own that names no site, so the browser warns
// first and only a person who goes on sees the page. Declining, an app that checks certificates, a
// site the browser knows must be secure (HSTS), QUIC, a guest's protocol or an agent older than 1.7.0:
// the site is blocked as before. Off by default.

// blockCategory is a kind of site the page knows a reason for.
type blockCategory struct {
	ID      string   `json:"id" doc:"speedtest"`
	Name    string   `json:"name" doc:"Its name"`
	Domains []string `json:"domains" doc:"Its sites, each with its subdomains: add them to a protocol's or user's blocked sites"`
	Reason  string   `json:"reason" doc:"What the page says by default for these sites"`
}

// blockOther is the reason key for blocked sites of no category.
const blockOther = "other"

const blockOtherReason = "This site is blocked on this service."

func blockCategories() []blockCategory {
	return []blockCategory{{ID: "speedtest", Name: "Speed tests",
		Domains: []string{"speedtest.net", "ookla.com", "speedtestcustom.com", "fast.com", "speed.cloudflare.com", "nperf.com",
			"testmy.net", "speedof.me", "openspeedtest.com", "librespeed.org", "measurementlab.net", "speedsmart.net",
			"speedtest.cn", "speedtest.googlefiber.net", "bandwidthplace.com"},
		Reason: "Speed tests are not allowed on this service: a test uses up, in a few seconds, bandwidth everyone shares - which goes against fair use."}}
}

// BlockPageSettings: the block page, as the supervisor set it (Settings.BlockPage).
type BlockPageSettings struct {
	On      bool              `json:"on" doc:"Blocked sites' web pages go to the page (after the browser's certificate warning)"`
	URL     string            `json:"url" doc:"Your own page (https); empty: the panel's built-in page at /blocked"`
	Reasons map[string]string `json:"reasons,omitempty" doc:"What the built-in page says, by category (speedtest) and for every other blocked site (other); empty: the built-in words"`
	At      int64             `json:"at,omitempty" doc:"When it was last changed"`
	By      string            `json:"by,omitempty" doc:"Who changed it"`
}

// blockPageURL is where the agents send people: the supervisor's page, or the built-in one at the
// panel's address ("" with no https address to use).
func blockPageURL(set Settings) string {
	if set.BlockPage.URL != "" {
		return set.BlockPage.URL
	}
	if strings.HasPrefix(set.PublicURL, "https://") {
		return set.PublicURL + "/blocked"
	}
	return ""
}

// blockPageFor is the server's block page (nil: blocked sites are only blocked): when it is on, the
// server is the supervisor's own and its agent can do it.
func (p *Panel) blockPageFor(srv *Server) *proto.BlockPage {
	set := p.settings()
	u := blockPageURL(set)
	if !set.BlockPage.On || u == "" || srv.Guest || !srv.caps().BlockPage {
		return nil
	}
	cats := map[string][]string{}
	for _, c := range blockCategories() {
		cats[c.ID] = c.Domains
	}
	return &proto.BlockPage{URL: u, Categories: cats}
}

// withBlockPage turns a blocked-sites rule into three: its web pages (TCP 80 and 443) to the
// block-page outbounds, everything else to the blackhole as before.
func withBlockPage(rule map[string]any) []map[string]any {
	web := func(port, out string) map[string]any {
		r := make(map[string]any, len(rule)+2)
		for k, v := range rule {
			r[k] = v
		}
		r["ruleTag"] = fmt.Sprint(rule["ruleTag"]) + "-" + port
		r["network"], r["port"], r["outboundTag"] = "tcp", port, out
		return r
	}
	return []map[string]any{web("80", proto.BlockPageHTTPTag), web("443", proto.BlockPageTLSTag), rule}
}

// blockPageOutbounds are the two outbounds the rules above use: blackholes, which the agent alone
// turns into its service's.
func blockPageOutbounds() []map[string]any {
	return []map[string]any{{"tag": proto.BlockPageHTTPTag, "protocol": "blackhole"}, {"tag": proto.BlockPageTLSTag, "protocol": "blackhole"}}
}

// checkBlockPageURL validates the supervisor's own page.
func checkBlockPageURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	u, err := url.Parse(v)
	if err != nil || len(v) > 2000 || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(v, " \t\r\n<>\"") {
		return "", errStatus(http.StatusBadRequest, "the block page must be an https address without a user name or password, such as https://example.com/blocked")
	}
	if h := u.Hostname(); net.ParseIP(h) == nil && normHostOK(h) != nil {
		return "", errStatus(http.StatusBadRequest, "the block page's host is not a valid name")
	}
	return u.String(), nil
}

func normHostOK(h string) error {
	_, err := normHost(h)
	return err
}

type blockPageInput struct {
	On      *bool             `json:"on" doc:"Turn it on or off; leave out to keep"`
	URL     *string           `json:"url" doc:"Your own page (https); empty: the built-in one; leave out to keep"`
	Reasons map[string]string `json:"reasons" doc:"What the built-in page says, by category (speedtest, other), up to 300 characters each; an empty value goes back to the built-in words; leave out to keep"`
	Confirm bool              `json:"confirm" doc:"Required to turn it on: users then see their browser's certificate warning before the page"`
}

type blockPageOutput struct {
	Settings   BlockPageSettings `json:"settings" doc:"As set"`
	PageURL    string            `json:"page_url" doc:"Where blocked web pages go (empty: the panel has no https address; set your own page)"`
	Categories []blockCategory   `json:"categories" doc:"The kinds of sites the page knows a reason for"`
	Ready      int               `json:"ready" doc:"Servers whose agent can do it"`
	Waiting    []string          `json:"waiting" doc:"The supervisor's servers whose agent is older than 1.7.0: there blocked sites are only blocked"`
}

func (p *Panel) blockPageOut(r *http.Request, a *Account) (blockPageOutput, error) {
	set := p.settings()
	out := blockPageOutput{Settings: set.BlockPage, PageURL: blockPageURL(set), Categories: blockCategories(), Waiting: []string{}}
	if out.Settings.Reasons == nil {
		out.Settings.Reasons = map[string]string{}
	}
	servers, err := p.serversOf(r.Context(), a.ID)
	if err != nil {
		return out, err
	}
	for _, s := range servers {
		if s.Guest {
			continue
		}
		if s.caps().BlockPage {
			out.Ready++
		} else if s.FirstSeenAt > 0 {
			out.Waiting = append(out.Waiting, s.Name)
		}
	}
	return out, nil
}

func (p *Panel) apiGetBlockPage(w http.ResponseWriter, r *http.Request, a *Account) error {
	out, err := p.blockPageOut(r, a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

var blockReasonKey = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func (p *Panel) apiPutBlockPage(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in blockPageInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	set := p.settings()
	bp := set.BlockPage
	was := bp
	if in.URL != nil {
		u, err := checkBlockPageURL(*in.URL)
		if err != nil {
			return err
		}
		bp.URL = u
	}
	if in.Reasons != nil {
		known := map[string]bool{blockOther: true}
		for _, c := range blockCategories() {
			known[c.ID] = true
		}
		next := map[string]string{}
		for k, v := range bp.Reasons {
			next[k] = v
		}
		for k, v := range in.Reasons {
			if !blockReasonKey.MatchString(k) || !known[k] {
				return errStatus(http.StatusBadRequest, fmt.Sprintf("%q is not a category the page knows (speedtest, other)", truncate(k, 40)))
			}
			if v = cleanNote(v, 300); v == "" {
				delete(next, k)
			} else {
				next[k] = v
			}
		}
		bp.Reasons = next
	}
	if in.On != nil {
		if *in.On && !was.On && !in.Confirm {
			return errStatus(http.StatusBadRequest, "turning the block page on needs confirm: true - users then see their browser's certificate warning before the page")
		}
		bp.On = *in.On
	}
	set.BlockPage = bp
	if bp.On && blockPageURL(set) == "" {
		return errStatus(http.StatusBadRequest, "the block page needs an https address: set the panel's public address to https (Settings) or give your own page")
	}
	bp.At, bp.By = now(), a.Username
	set.BlockPage = bp
	if err := p.saveSettings(set); err != nil {
		return err
	}
	switch {
	case bp.On && !was.On:
		p.event(a.ID, "warn", "settings", 0, 0, a.ID, a.Username+" turned the block page on: blocked sites' web pages go to "+blockPageURL(set)+" after the browser's certificate warning", nil)
	case !bp.On && was.On:
		p.event(a.ID, "info", "settings", 0, 0, a.ID, a.Username+" turned the block page off: blocked sites are only blocked", nil)
	default:
		p.event(a.ID, "info", "settings", 0, 0, a.ID, a.Username+" changed the block page", nil)
	}
	_ = p.compileAll(r.Context())
	out, err := p.blockPageOut(r, a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// The built-in page: plain HTML, no script, in the visitor's language (English, Simplified or
// Traditional Chinese). It says why and warns not to go past such a certificate warning elsewhere.

var blockedWords = map[string]map[string]string{
	"en": {"title": "This site is blocked", "category": "Category: ", "speedtest": "Speed tests",
		"note": "Your browser warned that the connection was not private: that warning came from this service's block page, not from the site. Never go past such a warning anywhere else."},
	"zh-Hans": {"title": "此网站已被拦截", "category": "分类：", "speedtest": "测速",
		"note":             "刚才浏览器提示连接不是私密连接：那个警告来自本服务的拦截页，不是该网站。在其他任何地方都不要忽略这样的警告。",
		"reason:speedtest": "本服务不允许测速：一次测速会在几秒内占满大家共享的带宽，违反公平使用原则。",
		"reason:other":     "此网站在本服务中已被拦截。"},
	"zh-Hant": {"title": "此網站已被攔截", "category": "分類：", "speedtest": "測速",
		"note":             "剛才瀏覽器提示連線不是私人連線：那個警告來自本服務的攔截頁，不是該網站。在其他任何地方都不要忽略這樣的警告。",
		"reason:speedtest": "本服務不允許測速：一次測速會在幾秒內佔滿大家共用的頻寬，違反公平使用原則。",
		"reason:other":     "此網站在本服務中已被攔截。"},
}

func blockedLang(r *http.Request) string {
	l := strings.ToLower(r.URL.Query().Get("lang") + "," + r.Header.Get("Accept-Language"))
	for _, part := range strings.Split(l, ",") {
		part = strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		switch {
		case part == "zh-hant" || strings.HasPrefix(part, "zh-tw") || strings.HasPrefix(part, "zh-hk") || strings.HasPrefix(part, "zh-mo") || strings.HasPrefix(part, "zh-hant"):
			return "zh-Hant"
		case strings.HasPrefix(part, "zh"):
			return "zh-Hans"
		case strings.HasPrefix(part, "en"):
			return "en"
		}
	}
	return "en"
}

var blockedTmpl = template.Must(template.New("blocked").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex"><title>{{.Title}} · {{.Site}}</title>
<style>
:root{color-scheme:light dark}
body{margin:0;min-height:100vh;display:grid;place-items:center;font:16px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI",system-ui,sans-serif;background:#faf6f6;color:#2b2326}
@media (prefers-color-scheme:dark){body{background:#17131a;color:#ece4ea}.note{border-color:#3a3038}.cat{color:#b9a7b2}}
main{max-width:540px;padding:40px 24px}
h1{font-weight:500;font-size:26px;margin:0 0 6px}
.site{font-size:13px;letter-spacing:.2em;text-transform:uppercase;opacity:.6;margin-bottom:28px}
.cat{font-size:13px;color:#7b6a72;margin:0 0 6px}
.reason{font-size:18px;margin:0 0 28px}
.note{font-size:13px;opacity:.75;border-top:1px solid #e6dadf;padding-top:16px;margin:0}
</style></head><body><main>
<div class="site">{{.Site}}</div>
<h1>{{.Title}}</h1>
{{if .Category}}<p class="cat">{{.CategoryLabel}}{{.Category}}</p>{{end}}
<p class="reason">{{.Reason}}</p>
<p class="note">{{.Note}}</p>
</main></body></html>`))

// handleBlocked is the built-in block page (GET /blocked?c=speedtest): public, as anyone sent from a
// blocked site arrives without signing in. It shows the panel's name and the reason - nothing about
// who is asking or which address they wanted.
func (p *Panel) handleBlocked(w http.ResponseWriter, r *http.Request) {
	set := p.settings()
	lang := blockedLang(r)
	words := blockedWords[lang]
	cat := r.URL.Query().Get("c")
	var known *blockCategory
	for _, c := range blockCategories() {
		if c.ID == cat {
			known = &c
		}
	}
	key := blockOther
	if known != nil {
		key = known.ID
	}
	reason := set.BlockPage.Reasons[key] // the supervisor's words, as written
	if reason == "" {
		if reason = words["reason:"+key]; reason == "" {
			if known != nil {
				reason = known.Reason
			} else {
				reason = blockOtherReason
			}
		}
	}
	data := map[string]string{"Lang": lang, "Title": words["title"], "Site": set.SiteTitle, "Reason": reason, "Note": words["note"],
		"CategoryLabel": words["category"]}
	if known != nil {
		if data["Category"] = words[known.ID]; data["Category"] == "" {
			data["Category"] = known.Name
		}
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_ = blockedTmpl.Execute(w, data)
}
