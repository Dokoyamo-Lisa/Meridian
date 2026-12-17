package panel

import (
	"crypto/hmac"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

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

// blockCategories are the kinds of sites the page knows: the agents tell them apart by domain (each
// with its subdomains; at most 500 in all, blockpage.maxDomains), and the blocked-site lists take a
// kind in one click. Names and reasons in Chinese are in blockedWords and the UI's catalogs.
func blockCategories() []blockCategory {
	return []blockCategory{
		{ID: "speedtest", Name: "Speed tests",
			Domains: []string{"speedtest.net", "ookla.com", "speedtestcustom.com", "fast.com", "speed.cloudflare.com", "nperf.com",
				"testmy.net", "speedof.me", "openspeedtest.com", "librespeed.org", "measurementlab.net", "speedsmart.net",
				"speedtest.cn", "speedtest.googlefiber.net", "bandwidthplace.com"},
			Reason: "Speed tests are not allowed on this service: a test uses up, in a few seconds, bandwidth everyone shares - which goes against fair use."},
		{ID: "torrent", Name: "Torrent sites",
			Domains: []string{"thepiratebay.org", "1337x.to", "nyaa.si", "yts.mx", "eztvx.to", "torrentgalaxy.to", "rutracker.org",
				"limetorrents.lol", "torlock.com", "magnetdl.com", "bitsearch.to", "btdig.com", "torrentdownloads.pro",
				"opentrackr.org", "openbittorrent.com", "demonoid.is", "fitgirl-repacks.site"},
			Reason: "Torrent sites are blocked on this service: file sharing takes a large share of the bandwidth everyone shares, and copyright complaints can get the server shut down."},
		{ID: "gambling", Name: "Gambling",
			Domains: []string{"bet365.com", "williamhill.com", "paddypower.com", "betfair.com", "skybet.com", "ladbrokes.com",
				"betway.com", "unibet.com", "888.com", "888casino.com", "pokerstars.com", "ggpoker.com", "stake.com", "1xbet.com",
				"draftkings.com", "fanduel.com", "bwin.com", "betmgm.com", "bovada.lv", "roobet.com", "pinnacle.com", "mostbet.com"},
			Reason: "Gambling sites are not allowed on this service."},
		{ID: "adult", Name: "Adult sites",
			Domains: []string{"pornhub.com", "xvideos.com", "xnxx.com", "xhamster.com", "redtube.com", "youporn.com", "tube8.com",
				"spankbang.com", "chaturbate.com", "stripchat.com", "bongacams.com", "livejasmin.com", "onlyfans.com",
				"brazzers.com", "eporner.com", "beeg.com", "porn.com"},
			Reason: "Adult sites are not allowed on this service."},
	}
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
	bp := &proto.BlockPage{URL: u, Categories: cats}
	if set.BlockPage.URL == "" && srv.Secret != "" { // the panel's own page: links may name the visitor
		bp.Server, bp.Key = srv.ID, blockKey(srv)
	}
	return bp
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

// The built-in page: plain HTML, no script, in the site's look and the visitor's language (English,
// Simplified or Traditional Chinese), a sibling of the users' page (pageFrame). It says why, what to
// do, and warns not to go past such a certificate warning elsewhere. A visit whose link the agent
// signed (proto.BlockWho: the one user online from the visitor's address) also shows that user their
// own name, usage and end date - nothing else, and nothing about anyone else.

var blockedWords = map[string]map[string]string{
	"en": {
		"title":     "This site is blocked",
		"blocked":   "Blocked",
		"speedtest": "Speed tests",
		"you":       "Your account",
		"used":      "used",
		"usedOf":    "used of %s",
		"until":     "valid until",
		"why":       "Shown because your device is the only one connected from its address. This link works for 10 minutes.",
		"do":        "What you can do",
		"do1":       "Everything else works as usual: close this tab and carry on.",
		"do2":       "If you need this site, ask the person who runs this service.",
		"note":      "If your browser warned that the connection was not private: that warning came from this service's block page, not from the site. Never go past such a warning anywhere else.",
		"lang":      "Language",
	},
	"zh-Hans": {
		"title":            "此网站已被拦截",
		"blocked":          "已拦截",
		"speedtest":        "测速",
		"you":              "你的账号",
		"used":             "已用",
		"usedOf":           "已用 / %s",
		"until":            "有效期至",
		"why":              "因为你的设备是这个网络地址上唯一在线的设备，所以显示了你的账号。此链接 10 分钟内有效。",
		"do":               "你可以",
		"do1":              "其他网站照常可用，关掉这个页面即可。",
		"do2":              "如果确实需要这个网站，请联系本服务的管理员。",
		"note":             "如果浏览器刚才提示连接不是私密连接：那个警告来自本服务的拦截页，不是该网站。在其他任何地方都不要忽略这样的警告。",
		"lang":             "语言",
		"reason:speedtest": "本服务不允许测速：一次测速会在几秒内占满大家共享的带宽，违反公平使用原则。",
		"reason:other":     "此网站在本服务中已被拦截。",
		"torrent":          "种子网站",
		"gambling":         "博彩",
		"adult":            "成人网站",
		"reason:torrent":   "本服务拦截种子网站：文件共享会占用大家共享的大量带宽，版权投诉还可能导致服务器被关停。",
		"reason:gambling":  "本服务不允许访问博彩网站。",
		"reason:adult":     "本服务不允许访问成人网站。",
	},
	"zh-Hant": {
		"title":            "此網站已被攔截",
		"blocked":          "已攔截",
		"speedtest":        "測速",
		"you":              "你的帳號",
		"used":             "已用",
		"usedOf":           "已用 / %s",
		"until":            "有效期至",
		"why":              "因為你的裝置是這個網路位址上唯一在線的裝置，所以顯示了你的帳號。此連結 10 分鐘內有效。",
		"do":               "你可以",
		"do1":              "其他網站照常可用，關掉這個頁面即可。",
		"do2":              "如果確實需要這個網站，請聯絡本服務的管理員。",
		"note":             "如果瀏覽器剛才提示連線不是私人連線：那個警告來自本服務的攔截頁，不是該網站。在其他任何地方都不要忽略這樣的警告。",
		"lang":             "語言",
		"reason:speedtest": "本服務不允許測速：一次測速會在幾秒內佔滿大家共用的頻寬，違反公平使用原則。",
		"reason:other":     "此網站在本服務中已被攔截。",
		"torrent":          "種子網站",
		"gambling":         "博彩",
		"adult":            "成人網站",
		"reason:torrent":   "本服務攔截種子網站：檔案共享會佔用大家共用的大量頻寬，版權投訴還可能導致伺服器被關停。",
		"reason:gambling":  "本服務不允許存取博彩網站。",
		"reason:adult":     "本服務不允許存取成人網站。",
	},
}

var blockedLangs = []struct{ ID, Name string }{{"en", "English"}, {"zh-Hans", "简体中文"}, {"zh-Hant", "繁體中文"}}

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

// blockKey is what a server's agent signs block-page links with (proto.BlockWho).
func blockKey(srv *Server) string { return derive(srv.Secret, "block-page") }

// blockVisitor is the user a block-page link names: signed for that category by the server's agent,
// not ended, the server and the user the same supervisor's (nil: none, or a link that does not check
// out - the page then names nobody).
func (p *Panel) blockVisitor(r *http.Request, who, category string) *Sub {
	f := strings.Split(who, ".")
	if who == "" || len(who) > 100 || len(f) != 4 {
		return nil
	}
	var n [3]int64
	for i := range n {
		v, err := strconv.ParseInt(f[i], 10, 64)
		if err != nil || v <= 0 {
			return nil
		}
		n[i] = v
	}
	if t := now(); n[2] < t || n[2] > t+2*proto.BlockWhoTTL { // a little room for the agent's clock
		return nil
	}
	srv, err := p.serverByID(r.Context(), n[0])
	if err != nil || srv.DeletedAt != 0 || srv.Guest || srv.Secret == "" {
		return nil
	}
	if !hmac.Equal([]byte(f[3]), []byte(proto.BlockWhoMAC(blockKey(srv), n[0], n[1], n[2], category))) {
		return nil
	}
	s, err := p.subByID(r.Context(), n[1])
	if err != nil || s.AccountID != srv.AccountID {
		return nil
	}
	return s
}

// blockedYou is what the page shows a user it knows: their own figures, as on their page.
type blockedYou struct {
	Name, Used, UsedLabel, Until, Pct string
	Unlimited                         bool
}

var blockedTmpl = template.Must(template.New("blocked").Parse(`<!doctype html>
<html lang="{{.Lang}}" class="look-{{.Tone}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><meta name="theme-color" content="{{.ThemeColor}}"><link rel="icon" href="/brand/icon">
<title>{{.W.title}} · {{.Site}}</title>
<style>
{{.Look}}
{{.Frame}}
main{max-width:600px;margin:0 auto;padding:clamp(32px,8vh,88px) 22px 56px}
.top-bar{margin-bottom:clamp(36px,9vh,80px)}
.tag{display:inline-flex;align-items:center;gap:7px;padding:3px 10px 3px 9px;border-radius:999px;font-size:11.5px;letter-spacing:.04em;color:var(--warn);background:color-mix(in srgb,var(--warn) 11%,transparent);border:1px solid color-mix(in srgb,var(--warn) 26%,transparent)}
.tag::before{content:"";width:6px;height:6px;border-radius:50%;background:currentColor;flex:none}
h1{margin-top:14px}
.reason{margin:12px 0 0;max-width:34em;font-size:16px;line-height:1.65;color:var(--ink2)}
.who{margin:-4px 0 14px;font-size:15px;color:var(--ink)}
.why{margin:12px 0 0;font-size:12px;color:var(--ink3)}
.do{margin:0;padding:0;list-style:none;display:grid;gap:8px;color:var(--ink2)}
.do li{position:relative;padding-left:20px}
.do li::before{content:"";position:absolute;left:3px;top:.8em;width:8px;height:1px;background:var(--ink3)}
main>*{animation:blk-rise .55s cubic-bezier(.16,1,.3,1) both}
main>:nth-child(2){animation-delay:50ms}main>:nth-child(3){animation-delay:90ms}main>:nth-child(4){animation-delay:130ms}main>:nth-child(n+5){animation-delay:170ms}
@keyframes blk-rise{from{opacity:0;transform:translateY(6px)}}
@media (prefers-reduced-motion:reduce){main>*{animation:none}}
.look-umbrella .tag{border-radius:3px;letter-spacing:.14em;text-transform:uppercase;font-size:10.5px}
.look-postmodern .tag{border:2px solid #17151a;border-radius:0;background:#ffd23f;color:#17151a;font-weight:700;box-shadow:2px 2px 0 #17151a}
.look-postmodern .do li::before{height:2px;background:#17151a}
.look-time .tag{border-radius:0;background:none;border-color:var(--line2);color:var(--ink2);letter-spacing:.16em;text-transform:uppercase;font-size:10.5px}
.look-minecraft .tag{border:0;border-radius:0;background:rgba(0,0,0,.55);box-shadow:0 0 0 2px #000;color:#ffd23f;text-shadow:2px 2px 0 rgba(0,0,0,.75)}
.look-minecraft .do li::before{width:6px;height:6px;top:.55em;background:#7fe08a}
.look-stranding .tag{border-radius:2px;letter-spacing:.14em;text-transform:uppercase;font-size:10.5px}
html:is(:lang(zh-Hans),:lang(zh-Hant)) :is(.reason,.do,.why){line-height:1.8}
@media (max-width:520px){.reason{font-size:15px}.look-time h1{font-size:40px}}
</style></head><body><main>
<div class="top-bar"><div class="brand">{{if .Logo}}<img class="mark" src="{{.Logo}}" alt="">{{else}}{{.Mark}}{{end}}{{.Site}}</div><nav class="lang-pick" aria-label="{{.W.lang}}">{{range .Langs}}<a href="{{.Href}}" hreflang="{{.ID}}"{{if .On}} aria-current="page"{{end}}>{{.Name}}</a>{{end}}</nav></div>
<span class="tag">{{.Tag}}</span>
<h1>{{.W.title}}</h1>
<p class="reason">{{.Reason}}</p>
{{with .You}}<section><h2>{{$.W.you}}</h2>
<p class="who">{{.Name}}</p>
<div class="figs"><div class="fig"><b>{{.Used}}</b><span>{{.UsedLabel}}</span></div>{{if .Until}}<div class="fig"><b>{{.Until}}</b><span>{{$.W.until}}</span></div>{{end}}</div>
{{if not .Unlimited}}<div class="bar"><i style="width:{{.Pct}}%"></i></div>{{end}}
<p class="why">{{$.W.why}}</p>
</section>{{end}}
<section><h2>{{.W.do}}</h2>
<ul class="do"><li>{{.W.do1}}</li><li>{{.W.do2}}</li></ul>
</section>
<p class="note">{{.W.note}}</p>
</main></body></html>`))

// handleBlocked is the built-in block page (GET /blocked?c=speedtest): public, as anyone sent from a
// blocked site arrives without signing in. It shows the panel's name, look and logo and the reason;
// who is asking only through a link their server's agent signed (blockVisitor), and never which
// address they wanted.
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
	tag := words["blocked"]
	if known != nil {
		if tag = words[known.ID]; tag == "" {
			tag = known.Name
		}
	}
	// the language links keep only what checked out: a known category, a link that names someone
	keep := url.Values{}
	if known != nil {
		keep.Set("c", known.ID)
	}
	var you *blockedYou
	if u := r.URL.Query().Get("u"); u != "" {
		if s := p.blockVisitor(r, u, cat); s != nil {
			keep.Set("u", u)
			you = &blockedYou{Name: s.Name, Used: fmtBytes(s.Used()), UsedLabel: words["used"], Unlimited: s.Quota == 0}
			if s.Quota > 0 {
				you.UsedLabel = fmt.Sprintf(words["usedOf"], fmtSize(s.Quota))
				you.Pct = fmt.Sprintf("%.1f", min(100, float64(s.Used())*100/float64(s.Quota)))
			}
			if s.ExpiresAt > 0 {
				t := time.Unix(s.ExpiresAt, 0).In(p.loc())
				if you.Until = t.Format("2 January 2006"); lang != "en" {
					you.Until = fmt.Sprintf("%d 年 %d 月 %d 日", t.Year(), int(t.Month()), t.Day())
				}
			}
		}
	}
	type langLink struct {
		ID, Name, Href string
		On             bool
	}
	var langs []langLink
	for _, l := range blockedLangs {
		q := url.Values{}
		for k, v := range keep {
			q[k] = v
		}
		q.Set("lang", l.ID)
		langs = append(langs, langLink{l.ID, l.Name, "?" + q.Encode(), l.ID == lang})
	}
	data := map[string]any{
		"Lang": lang, "W": words, "Site": set.SiteTitle, "Tag": tag, "Reason": reason, "You": you, "Langs": langs,
		"Logo": template.URL(p.logoDataURI()), // a data: URI of a checked image, or empty
		"Mark": template.HTML(markStill(markIn(set.LogoMark, set.DefaultTone))), "Look": lookCSS(set.DefaultTone), "Frame": pageFrame,
		"Tone": set.DefaultTone, "ThemeColor": lookColor(set.DefaultTone),
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_ = blockedTmpl.Execute(w, data)
}
