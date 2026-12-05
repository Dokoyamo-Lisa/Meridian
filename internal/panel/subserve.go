package panel

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"meridian/internal/subgen"

	"rsc.io/qr"
)

func uriOf(e subgen.Endpoint) string      { return subgen.URI(e) }
func wgConfFile(e subgen.Endpoint) string { return subgen.WGConf(e) }
func clientLinks(link, name string) []subgen.Client {
	return subgen.Clients(link, name)
}

func (p *Panel) subInfo(s *Sub) subgen.Info {
	up, down := infoUsage(s)
	return subgen.Info{Title: s.Name, Upload: up, Download: down, Total: s.Quota, Expire: s.ExpiresAt,
		UpdateHrs: 12, Zone: p.loc()}
}

// infoUsage is the upload and download apps are told: they add the two up and compare them with the
// quota, so what does not count (the user's count mode) is left out.
func infoUsage(s *Sub) (up, down int64) {
	switch s.CountMode {
	case "down":
		return 0, s.CycleDown
	case "up":
		return s.CycleUp, 0
	case "max":
		if s.CycleUp > s.CycleDown {
			return s.CycleUp, 0
		}
		return 0, s.CycleDown
	}
	return s.CycleUp, s.CycleDown
}

// renderSub builds the body a client receives. client is a format name; empty means detect.
func (p *Panel) renderSub(r *http.Request, s *Sub, client string) ([]byte, string, []string, error) {
	eps, err := p.endpointsFor(r.Context(), s)
	if err != nil {
		return nil, "", nil, err
	}
	format := subgen.Normalize(client)
	if format == "" || format == subgen.FormatHTML {
		format = subgen.Detect(r.UserAgent())
		if format == subgen.FormatHTML {
			format = subgen.FormatClash
		}
	}
	link := p.subBase(r) + "/s/" + s.Token + "?client=" + format
	info := p.subInfo(s)
	info.SingBox = subgen.SingBoxOf(r.UserAgent()) // what an older sing-box app would refuse stays out
	body, ctype, skipped := subgen.Render(format, eps, info, link)
	body = p.plugins.filterSubscription(r.Context(), format, s.ID, ctype, body) // plugins with filter:subscription
	return body, ctype, skipped, nil
}

// subOf is the user a subscription URL's token belongs to, for every route under /s/{token}: the
// same rate limit, the same refusal of short or unknown tokens and of a user whose account is
// disabled. It has answered the request when it returns nil.
func (p *Panel) subOf(w http.ResponseWriter, r *http.Request) *Sub {
	ip := p.clientIP(r)
	if !p.limiter.allow("sub:"+ip, 120, time.Minute) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return nil
	}
	token := r.PathValue("token")
	s, err := p.subByToken(r.Context(), token)
	if err != nil || len(token) < 16 {
		p.limiter.allow("subfail:"+ip, 1000, time.Hour)
		http.NotFound(w, r)
		return nil
	}
	acct, err := p.accountByID(r.Context(), s.AccountID)
	if err != nil || !acct.Enabled {
		http.Error(w, "This subscription is not available.", http.StatusForbidden)
		return nil
	}
	return s
}

// handleSub serves /s/{token}: the right format for the asking app, or a page for browsers.
func (p *Panel) handleSub(w http.ResponseWriter, r *http.Request) {
	s := p.subOf(w, r)
	if s == nil {
		return
	}
	ip := p.clientIP(r)
	client := r.URL.Query().Get("client")
	if client == "" {
		client = r.URL.Query().Get("target")
	}
	format := subgen.Normalize(client)
	if format == "" {
		format = subgen.Detect(r.UserAgent())
	}
	go func() {
		_, _ = p.db.Exec1(`UPDATE subs SET last_fetch_at = ?, last_fetch_ip = ?, last_fetch_ua = ? WHERE id = ?`,
			now(), ip, truncate(r.UserAgent(), 200), s.ID)
	}()
	if format == subgen.FormatHTML {
		p.subPage(w, r, s)
		return
	}
	if s.Paused {
		http.Error(w, "This subscription is paused.", http.StatusForbidden)
		return
	}
	body, ctype, _, err := p.renderSub(r, s, format)
	if err != nil {
		writeErr(w, err)
		return
	}
	info := p.subInfo(s)
	ui := fmt.Sprintf("upload=%d; download=%d", info.Upload, info.Download)
	if info.Total > 0 {
		ui += fmt.Sprintf("; total=%d", info.Total)
	}
	if info.Expire > 0 {
		ui += fmt.Sprintf("; expire=%d", info.Expire)
	}
	title := p.settings().SiteTitle + " · " + s.Name
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Subscription-Userinfo", ui)
	h.Set("Profile-Update-Interval", strconv.Itoa(info.UpdateHrs))
	h.Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(title)))
	h.Set("Profile-Web-Page-Url", p.subBase(r)+"/s/"+s.Token+"?client=html")
	h.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(title))
	h.Set("Cache-Control", "no-store")
	w.Write(body)
}

// handleSubWG serves one WireGuard configuration file of a subscription - its private key, so only
// while the user is not paused and their account is enabled (subOf).
func (p *Panel) handleSubWG(w http.ResponseWriter, r *http.Request) {
	s := p.subOf(w, r)
	if s == nil {
		return
	}
	if s.Paused {
		http.NotFound(w, r)
		return
	}
	nodeID, _ := strconv.ParseInt(strings.TrimSuffix(r.PathValue("node"), ".conf"), 10, 64)
	eps, err := p.endpointsFor(r.Context(), s)
	if err != nil {
		writeErr(w, err)
		return
	}
	n, err := p.nodeByID(r.Context(), nodeID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	srv, err := p.serverByID(r.Context(), n.ServerID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	for _, e := range eps {
		if e.NodeID == n.ID && e.WG != nil {
			name := fmt.Sprintf("%s-%s.conf", safeFile(srv.ShownName()), safeFile(s.Name))
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
			w.Header().Set("Cache-Control", "no-store")
			w.Write([]byte(subgen.WGConf(e)))
			return
		}
	}
	http.NotFound(w, r)
}

func safeFile(s string) string {
	var b strings.Builder
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteRune(c)
		} else if c == ' ' || c == '.' {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "meridian"
	}
	return b.String()
}

// qrSVG renders text as an inline SVG QR code.
func qrSVG(text string) template.HTML {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	var b strings.Builder
	n := code.Size
	fmt.Fprintf(&b, `<svg class="qr" viewBox="-2 -2 %d %d" xmlns="http://www.w3.org/2000/svg" shape-rendering="crispEdges"><rect x="-2" y="-2" width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n+4, n+4, n+4, n+4)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String())
}

type wgItem struct {
	Name string
	URL  string
	QR   template.HTML
}

// subPage is what a person sees opening the link in a browser: usage, one-tap import buttons,
// QR codes and WireGuard files. A paused user sees the notice and no WireGuard keys: their files are
// refused (handleSubWG), and the page must not hand out the same private keys as QR codes.
func (p *Panel) subPage(w http.ResponseWriter, r *http.Request, s *Sub) {
	link := p.subBase(r) + "/s/" + s.Token
	eps, _ := p.endpointsFor(r.Context(), s)
	var wgs []wgItem // each holds a private key, in the file link and in its QR code
	if !s.Paused {
		for _, e := range eps {
			if e.WG != nil {
				wgs = append(wgs, wgItem{Name: e.Name, URL: fmt.Sprintf("%s/wg/%d.conf", link, e.NodeID), QR: qrSVG(subgen.WGConf(e))})
			}
		}
	}
	servers := map[string]bool{}
	for _, e := range eps {
		servers[e.Server] = true
	}
	summary := "Nothing to connect to yet - your administrator adds servers here"
	if len(eps) > 0 { // each app entry is a way to connect; several can share one server
		summary = fmt.Sprintf("%s, %s", countOf(len(servers), "server", "servers"), countOf(len(eps), "way to connect", "ways to connect"))
	}
	used := s.Used()
	pct := 0.0
	if s.Quota > 0 {
		pct = min(100, float64(used)*100/float64(s.Quota))
	}
	expires := ""
	expiresZH := ""
	if s.ExpiresAt > 0 {
		tExp := time.Unix(s.ExpiresAt, 0).In(p.loc())
		expires = tExp.Format("2 January 2006") // the day the panel shows
		expiresZH = fmt.Sprintf("%d 年 %d 月 %d 日", tExp.Year(), int(tExp.Month()), tExp.Day())
	}
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	n := base64.StdEncoding.EncodeToString(nonce)
	set := p.settings()
	lang := pickRequestLang(r, set.DefaultLang)
	explicitLang := r.URL.Query().Get("lang")
	if explicitLang != "en" && explicitLang != "zh-Hans" && explicitLang != "zh-Hant" {
		explicitLang = ""
	}
	outEN, outZH, outZHT := "", "", ""
	if s.outOfData() { // suspended until the data starts over (outofdata.go)
		outEN = p.outText(s)
		if back := nextPeriod(s, p.localNow()); back > 0 {
			tb := time.Unix(back, 0).In(p.loc())
			dZH := fmt.Sprintf("%d 年 %d 月 %d 日", tb.Year(), int(tb.Month()), tb.Day())
			outZH = fmt.Sprintf("您的流量已用尽，将于 %s重置后恢复连接。", dZH)
			outZHT = fmt.Sprintf("您的流量已用盡，將於 %s重置後恢復連線。", dZH)
		} else {
			outZH = "您的流量已用尽，请联系管理员增加配额。"
			outZHT = "您的流量已用盡，請聯絡管理員增加配額。"
		}
	}
	data := map[string]any{
		"Site": set.SiteTitle, "Name": s.Name, "Paused": s.Paused, "Out": outEN, "OutZH": outZH, "OutZHT": outZHT,
		"Link": link, "QR": qrSVG(link),
		"Used": fmtBytes(used), "Quota": fmtSize(s.Quota), "Unlimited": s.Quota == 0, "Pct": fmt.Sprintf("%.1f", pct),
		"Expires": expires, "ExpiresZH": expiresZH, "Clients": subgen.Clients(link, s.Name), "WG": wgs, "Nonce": n,
		"Summary": summary, "ServerCount": len(servers), "EndpointCount": len(eps),
		"Lang": lang, "ExplicitLang": explicitLang,
		"Logo": template.URL(p.logoDataURI()), // a data: URI of a checked image, or empty
		"Mark": template.HTML(markStill(set.LogoMark)), "Look": lookCSS(set.DefaultTone), "Tone": set.DefaultTone, "ThemeColor": lookColor(set.DefaultTone),
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; script-src 'nonce-"+n+"'; base-uri 'none'; form-action 'none'")
	if err := subPageTmpl.Execute(w, data); err != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

var subPageTmpl = template.Must(template.New("sub").Funcs(template.FuncMap{
	"safeURL": func(s string) template.URL { return template.URL(s) },
}).Parse(`<!doctype html>
<html lang="{{.Lang}}" class="look-{{.Tone}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><meta name="theme-color" content="{{.ThemeColor}}"><title>{{.Name}} · {{.Site}}</title>
<style>
{{.Look}}
*{box-sizing:border-box}body{margin:0;min-height:100vh;background:var(--page) fixed;background-image:var(--glow);color:var(--ink);font:14px/1.55 -apple-system,BlinkMacSystemFont,"SF Pro Text",system-ui,sans-serif;font-feature-settings:"tnum" 1;-webkit-font-smoothing:antialiased}
::selection{background:color-mix(in srgb,var(--accent) 22%,transparent)}
main{max-width:720px;margin:0 auto;padding:40px 20px 60px}
.top-bar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.brand{display:flex;align-items:center;gap:10px;font-size:11px;letter-spacing:.44em;text-transform:uppercase;color:var(--ink3)}.brand .mark{width:18px;height:18px;flex:none;object-fit:contain}
.lang-pick{display:inline-flex;gap:2px;padding:2px;border:1px solid var(--line);border-radius:999px;background:var(--surface)}
.lang-pick button{border:0;background:none;color:var(--ink3);font:inherit;font-size:11px;padding:4px 9px;border-radius:999px;cursor:pointer;transition:color .2s,background .2s}
.lang-pick button:hover{color:var(--ink)}
.lang-pick button[aria-pressed="true"]{background:color-mix(in srgb,var(--accent) 16%,transparent);color:var(--ink)}
h1{font:var(--display-style) 400 30px/1.15 var(--display);margin:10px 0 4px;letter-spacing:-.01em}
.sub{color:var(--ink3);font-size:13px}
section{border-top:1px solid var(--line);margin-top:28px;padding-top:16px}
h2{font-size:12px;font-weight:600;letter-spacing:.08em;margin:0 0 14px;color:var(--ink)}
.bar{height:3px;border-radius:3px;background:var(--line2);overflow:hidden;margin-top:10px}.bar i{display:block;height:100%;background:var(--accent)}
.figs{display:flex;gap:36px;flex-wrap:wrap}.fig b{display:block;font:var(--display-style) var(--display-weight) 26px/1.1 var(--display);letter-spacing:-.01em}.fig span{font-size:11px;color:var(--ink3)}
.apps{display:grid;grid-template-columns:repeat(auto-fill,minmax(200px,1fr));gap:8px}
.app{display:flex;flex-direction:column;gap:2px;padding:12px 14px;border:1px solid var(--line);border-radius:10px;color:inherit;text-decoration:none;transition:border-color .2s,background .2s}
.app:hover{border-color:var(--line2);background:color-mix(in srgb,var(--accent) 7%,transparent)}.app b{font-weight:500}.app span{font-size:11px;color:var(--ink3)}
.app.copy{cursor:pointer;background:none;font:inherit;text-align:left}
.link{display:flex;gap:8px;margin-top:4px}.link input{flex:1;min-width:0;padding:9px 12px;border-radius:8px;border:1px solid var(--line2);background:var(--surface);color:var(--ink);font:12px ui-monospace,Menlo,monospace}
button.btn{padding:9px 14px;border-radius:8px;border:1px solid var(--line2);background:var(--surface);color:var(--ink);font:inherit;cursor:pointer}
.qrrow{display:flex;gap:24px;align-items:flex-start;flex-wrap:wrap}.qr{width:180px;height:180px;border-radius:8px;background:#fff;padding:0}
.wg{display:flex;gap:20px;align-items:flex-start;flex-wrap:wrap;padding:12px 0;border-bottom:1px solid var(--line)}.wg .qr{width:150px;height:150px}
.paused{color:var(--warn)}.note{font-size:12px;color:var(--ink3);margin-top:28px}
a.dl{color:var(--accent)}
.look-romance .brand{font:italic 400 15px/1 var(--display);letter-spacing:.02em;text-transform:none;color:var(--ink2)}.look-romance .brand .mark{width:22px;height:22px}
.look-romance h2{font:500 16px/1.3 var(--display);letter-spacing:.01em}
.look-romance section{border-top-color:transparent;background:linear-gradient(90deg,var(--line2),rgba(193,58,102,.35) 35%,transparent) top/100% 1px no-repeat}
.look-romance .app{border-radius:16px;background:color-mix(in srgb,#fff 70%,transparent);box-shadow:0 14px 30px -26px rgba(122,30,64,.4)}
.look-romance .link input{border-radius:12px}.look-romance button.btn{border-radius:999px;padding:9px 16px}.look-romance .qr{border-radius:14px}
.look-umbrella .brand{letter-spacing:.42em;font-weight:600}.look-umbrella h1{text-transform:uppercase;letter-spacing:.08em;font-weight:500;font-size:26px}
.look-umbrella h2{text-transform:uppercase;letter-spacing:.16em;font-size:11px}.look-umbrella .app,.look-umbrella .link input,.look-umbrella button.btn{border-radius:3px}
.look-postmodern body{background-image:radial-gradient(rgba(23,21,26,.15) 1.2px,transparent 1.6px);background-size:22px 22px}
.look-postmodern .brand{color:#17151a;font-weight:700}.look-postmodern h1{width:fit-content;letter-spacing:-.025em;background:linear-gradient(transparent 58%,#ffd23f 58% 92%,transparent 92%)}
.look-postmodern section{border-top:3px solid #17151a}.look-postmodern h2{display:inline-block;padding:5px 9px 4px;background:#6fdcb9;border:2px solid #17151a;box-shadow:2px 2px 0 #17151a;text-transform:uppercase;letter-spacing:.06em;font-family:var(--display);font-weight:700}
.look-postmodern .app,.look-postmodern .link input,.look-postmodern .qr{border:2px solid #17151a;border-radius:0;background:#fff;box-shadow:4px 4px 0 #17151a}
.look-postmodern .app:hover{background:#ffd23f}.look-postmodern button.btn{border:2px solid #17151a;border-radius:999px;background:#fff;box-shadow:2px 2px 0 #17151a;font-weight:600}
.look-postmodern .bar{height:10px;border:1.5px solid #17151a;border-radius:0;background:#fff}.look-postmodern .bar i{background:repeating-linear-gradient(-45deg,#2346d8 0 5px,#4a68ec 5px 10px)}
.look-postmodern .lang-pick{border:2px solid #17151a;background:#fff;box-shadow:2px 2px 0 #17151a}
.look-time .brand{font:400 20px/1 var(--display);letter-spacing:0;text-transform:none;color:var(--ink)}
.look-time h1{font-size:56px;letter-spacing:-.01em}
.look-time section{border-top:1px solid var(--line2)}.look-time h2{font:400 24px/1.15 var(--display);letter-spacing:0;text-transform:none;color:var(--ink)}
.look-time .app{border-radius:0;border-color:var(--line2);background:none}.look-time .app:hover{background:rgba(242,244,248,.06);box-shadow:none}
.look-time .link input{border-radius:0;background:none}.look-time button.btn{border:1px solid #f2f4f8;border-radius:0;background:#f2f4f8;color:#020305}
.look-time .qr{border-radius:0}.look-time .bar{height:1px;border-radius:0;background:var(--line2);overflow:visible}.look-time .bar i{height:3px;margin-top:-1px;border-radius:0;background:#f2f4f8}
.look-time .lang-pick,.look-time .lang-pick button{border-radius:0}
.look-minecraft body{background:linear-gradient(rgba(0,0,0,.1),rgba(0,0,0,.45)) fixed,url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='64' height='64' viewBox='0 0 16 16' shape-rendering='crispEdges'%3E%3Crect width='16' height='16' fill='%23241a12'/%3E%3Cpath fill='%2333261b' d='M1 0h1v1h-1zM3 0h1v1h-1zM6 0h1v1h-1zM8 0h1v1h-1zM10 0h1v1h-1zM11 0h1v1h-1zM14 0h1v1h-1zM5 1h1v1h-1zM8 1h1v1h-1zM9 1h1v1h-1zM1 2h1v1h-1zM2 2h1v1h-1zM3 3h1v1h-1zM6 3h1v1h-1zM8 3h1v1h-1zM6 4h1v1h-1zM14 4h1v1h-1zM1 5h1v1h-1zM2 5h1v1h-1zM4 5h1v1h-1zM8 5h1v1h-1zM3 6h1v1h-1zM10 6h1v1h-1zM3 7h1v1h-1zM10 7h1v1h-1zM12 7h1v1h-1zM13 7h1v1h-1zM1 8h1v1h-1zM2 8h1v1h-1zM3 8h1v1h-1zM4 8h1v1h-1zM6 8h1v1h-1zM9 8h1v1h-1zM13 8h1v1h-1zM2 9h1v1h-1zM3 9h1v1h-1zM8 9h1v1h-1zM11 9h1v1h-1zM13 9h1v1h-1zM3 11h1v1h-1zM4 11h1v1h-1zM8 12h1v1h-1zM8 13h1v1h-1zM9 13h1v1h-1zM12 13h1v1h-1zM2 14h1v1h-1zM3 14h1v1h-1zM2 15h1v1h-1zM13 15h1v1h-1z'/%3E%3Cpath fill='%2318110b' d='M15 0h1v1h-1zM12 1h1v1h-1zM3 2h1v1h-1zM12 2h1v1h-1zM0 5h1v1h-1zM5 5h1v1h-1zM4 6h1v1h-1zM5 6h1v1h-1zM6 6h1v1h-1zM14 7h1v1h-1zM15 7h1v1h-1zM10 8h1v1h-1zM7 9h1v1h-1zM4 10h1v1h-1zM9 10h1v1h-1zM0 11h1v1h-1zM6 11h1v1h-1zM14 11h1v1h-1zM15 11h1v1h-1zM0 12h1v1h-1zM1 12h1v1h-1zM14 12h1v1h-1zM7 13h1v1h-1zM11 14h1v1h-1zM12 14h1v1h-1zM14 14h1v1h-1zM0 15h1v1h-1zM15 15h1v1h-1z'/%3E%3Cpath fill='%233d2e21' d='M7 1h1v1h-1zM9 2h1v1h-1zM1 3h1v1h-1zM11 4h1v1h-1zM14 5h1v1h-1zM9 6h1v1h-1zM5 9h1v1h-1zM2 10h1v1h-1zM5 11h1v1h-1zM13 14h1v1h-1z'/%3E%3C/svg%3E") 0 0/64px 64px;image-rendering:pixelated;border-top:4px solid #6cb33d}
.look-minecraft main::before{content:"";position:fixed;left:0;right:0;top:4px;height:12px;background:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='64' height='16' viewBox='0 0 16 4' shape-rendering='crispEdges'%3E%3Crect x='0' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='1' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='2' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='3' y='0' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='4' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='4' y='1' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='5' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='5' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='5' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='6' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='7' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='7' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='7' y='2' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='8' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='9' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='9' y='1' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='10' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='10' y='1' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='10' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='11' y='0' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='11' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='11' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='12' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='12' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='12' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='13' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='13' y='1' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='14' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='15' y='0' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='15' y='1' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='15' y='2' width='1' height='1' fill='%235d9e34'/%3E%3C/svg%3E") 0 0/64px 16px repeat-x;pointer-events:none}
.look-minecraft :is(h1,h2,.brand){text-shadow:2px 2px 0 rgba(0,0,0,.75)}.look-minecraft h1{letter-spacing:0}.look-minecraft h2{color:#ffff55}
.look-minecraft .app,.look-minecraft .qr{border:0;border-radius:0;background:#2c2c2c;box-shadow:0 0 0 2px #000,inset 2px 2px 0 #474747,inset -2px -2px 0 #1a1a1a}.look-minecraft .qr{background:#fff}
.look-minecraft .app:hover{background:#363636}.look-minecraft .app:hover b{color:#ffff55}
.look-minecraft .link input{border-radius:0;border:2px solid #a0a0a0;background:#000;color:#fff}
.look-minecraft button.btn{border:0;border-radius:0;background:#6b6b6b;color:#fff;text-shadow:2px 2px 0 rgba(0,0,0,.75);box-shadow:0 0 0 2px #000,inset 2px 2px 0 #9a9a9a,inset -2px -3px 0 #3c3c3c;font-family:var(--display)}
.look-minecraft button.btn:hover{background:#3f4f9a;color:#ffff55;box-shadow:0 0 0 2px #fff,inset 2px 2px 0 #6b7bc8,inset -2px -3px 0 #26306b}
.look-minecraft .bar{height:6px;border-radius:0;background:#111;box-shadow:0 0 0 1px #000}.look-minecraft .bar i{border-radius:0;background:repeating-linear-gradient(90deg,#80ff20 0 9px,#3d8a10 9px 10px)}
.look-minecraft .lang-pick,.look-minecraft .lang-pick button{border-radius:0}
html:lang(zh-Hans) body{font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei","Noto Sans CJK SC",system-ui,sans-serif;line-height:1.7;line-break:strict}
html:lang(zh-Hant) body{font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang TC","PingFang HK","Microsoft JhengHei","Noto Sans CJK TC",system-ui,sans-serif;line-height:1.7;line-break:strict}
html:lang(zh-Hans).look-romance{--display:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,楷体,楷体_gb2312,"Kaiti SC",STKaiti,KaiTi,"Songti SC",serif}
html:lang(zh-Hant).look-romance{--display:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,"Kaiti TC",STKaiti,"AR PL UKai TW","Songti TC",DFKai-SB,serif}
html:lang(zh-Hans).look-ink,html:lang(zh-Hans).look-time{--display:"New York","Charter",Georgia,"Songti SC","Noto Serif CJK SC","Source Han Serif SC",SimSun,serif}
html:lang(zh-Hant).look-ink,html:lang(zh-Hant).look-time{--display:"New York","Charter",Georgia,"Songti TC","Noto Serif CJK TC","Source Han Serif TC",PMingLiU,serif}
html:is(:lang(zh-Hans),:lang(zh-Hant)).look-romance :is(h1,h2,.brand){font-style:normal;letter-spacing:.02em}
html:is(:lang(zh-Hans),:lang(zh-Hant)).look-umbrella :is(.brand,h1,h2){letter-spacing:.06em}
html:is(:lang(zh-Hans),:lang(zh-Hant)) .sub,html:is(:lang(zh-Hans),:lang(zh-Hant)) .note{line-height:1.75}
</style></head><body><main>
<div class="top-bar"><div class="brand">{{if .Logo}}<img class="mark" src="{{.Logo}}" alt="">{{else}}{{.Mark}}{{end}}{{.Site}}</div><div class="lang-pick" role="group" aria-label="Language"><button type="button" data-set-lang="en">English</button><button type="button" data-set-lang="zh-Hans">简体中文</button><button type="button" data-set-lang="zh-Hant">繁體中文</button></div></div>
<h1>{{.Name}}</h1>
<div class="sub">{{if .Paused}}<span class="paused" data-i18n="paused">Paused by your administrator.</span>{{else if .Out}}<span class="paused" id="outText">{{.Out}}</span>{{else}}<span id="summaryText">{{.Summary}}</span>{{end}}</div>

<section><h2 data-i18n="usage">Usage</h2>
<div class="figs"><div class="fig"><b>{{.Used}}</b><span id="usedLabel">{{if .Unlimited}}used{{else}}used of {{.Quota}}{{end}}</span></div>
{{if .Expires}}<div class="fig"><b id="expiresVal">{{.Expires}}</b><span data-i18n="validUntil">valid until</span></div>{{end}}</div>
{{if not .Unlimited}}<div class="bar"><i style="width:{{.Pct}}%"></i></div>{{end}}
</section>

<section><h2 data-i18n="addApp">Add to your app</h2>
<div class="apps">{{range .Clients}}{{if .Import}}<a class="app" href="{{safeURL .Import}}"><b>{{.Name}}</b><span>{{.Platform}}</span></a>{{else}}<button class="app copy" data-copy="{{.Link}}" data-platform="{{.Platform}}"><b>{{.Name}}</b><span>{{.Platform}} · tap to copy link</span></button>{{end}}{{end}}</div>
</section>

<section><h2 data-i18n="subLink">Subscription link</h2>
<div class="qrrow">{{.QR}}<div style="flex:1;min-width:240px"><div class="sub" data-i18n="scanOrCopy">Scan with your phone, or copy the link into any app. It picks the right format by itself.</div>
<div class="link"><input id="link" value="{{.Link}}" readonly><button class="btn" data-copy="{{.Link}}" data-i18n="copy">Copy</button></div></div></div>
</section>

{{if .WG}}<section><h2>WireGuard</h2><div class="sub" data-i18n="wgDesc">For the official WireGuard app: scan the code or download the file.</div>
{{range .WG}}<div class="wg">{{.QR}}<div><b>{{.Name}}</b><br><a class="dl" href="{{.URL}}" data-i18n="wgDl">Download configuration</a></div></div>{{end}}
</section>{{end}}

<p class="note" data-i18n="note">Keep this page private. Anyone with this link can use your subscription.</p>
</main>
<script nonce="{{.Nonce}}">
(function(){
 var L={
  en:{paused:'Paused by your administrator.',usage:'Usage',used:'used',usedOf:'used of {q}',validUntil:'valid until',addApp:'Add to your app',tapCopy:'{p} · tap to copy link',subLink:'Subscription link',scanOrCopy:'Scan with your phone, or copy the link into any app. It picks the right format by itself.',copy:'Copy',copied:'Copied',{{if .WG}}wgDesc:'For the official WireGuard app: scan the code or download the file.',wgDl:'Download configuration',{{end}}note:'Keep this page private. Anyone with this link can use your subscription.',emptySummary:'Nothing to connect to yet - your administrator adds servers here',summary:function(s,w){return s+' '+(s===1?'server':'servers')+', '+w+' '+(w===1?'way to connect':'ways to connect');}},
  'zh-Hans':{paused:'已被管理员暂停。',usage:'用量',used:'已用',usedOf:'已用 / {q}',validUntil:'有效期至',addApp:'导入客户端',tapCopy:'{p} · 点击复制链接',subLink:'订阅链接',scanOrCopy:'使用手机扫码，或复制链接至任意支持的客户端，系统会自动识别格式。',copy:'复制',copied:'已复制',{{if .WG}}wgDesc:'供 WireGuard 官方客户端使用：扫描二维码或下载配置文件。',wgDl:'下载配置文件',{{end}}note:'请妥善保管此页面，任何拥有该链接的人都可使用您的订阅。',emptySummary:'暂无可用节点，管理员添加服务器后会显示在此处。',summary:function(s,w){return s+' 台服务器，'+w+' 个连接方式';}},
  'zh-Hant':{paused:'已被管理員暫停。',usage:'用量',used:'已用',usedOf:'已用 / {q}',validUntil:'有效期至',addApp:'匯入用戶端',tapCopy:'{p} · 點擊複製連結',subLink:'訂閱連結',scanOrCopy:'使用手機掃碼，或複製連結至任意支援的用戶端，系統會自動識別格式。',copy:'複製',copied:'已複製',{{if .WG}}wgDesc:'供 WireGuard 官方用戶端使用：掃描 QR Code 或下載設定檔。',wgDl:'下載設定檔',{{end}}note:'請妥善保管此頁面，任何擁有該連結的人都可使用您的訂閱。',emptySummary:'暫無可用節點，管理員新增伺服器後會顯示於此處。',summary:function(s,w){return s+' 台伺服器，'+w+' 個連線方式';}}
 };
 var meta={sc:{{.ServerCount}},ec:{{.EndpointCount}},quota:{{.Quota}},unlim:{{.Unlimited}},expEn:{{.Expires}},expZh:{{.ExpiresZH}},outEn:{{.Out}},outZh:{{.OutZH}},outZht:{{.OutZHT}},explicit:{{.ExplicitLang}}};
 var cur={{.Lang}};
 function apply(lang){
  if(!L[lang])lang='en';
  cur=lang;
  document.documentElement.lang=lang;
  var d=L[lang];
  document.querySelectorAll('[data-i18n]').forEach(function(el){var k=el.getAttribute('data-i18n');if(d[k])el.textContent=d[k];});
  document.querySelectorAll('[data-set-lang]').forEach(function(b){b.setAttribute('aria-pressed',String(b.getAttribute('data-set-lang')===lang));});
  var ul=document.getElementById('usedLabel');
  if(ul)ul.textContent=meta.unlim?d.used:d.usedOf.replace('{q}',meta.quota);
  var ev=document.getElementById('expiresVal');
  if(ev)ev.textContent=lang==='en'?meta.expEn:meta.expZh;
  var ot=document.getElementById('outText');
  if(ot)ot.textContent=lang==='zh-Hans'?meta.outZh:lang==='zh-Hant'?meta.outZht:meta.outEn;
  var st=document.getElementById('summaryText');
  if(st)st.textContent=meta.ec>0?d.summary(meta.sc,meta.ec):d.emptySummary;
  document.querySelectorAll('.app.copy[data-platform]').forEach(function(b){
   var sp=b.querySelector('span');
   if(sp)sp.textContent=d.tapCopy.replace('{p}',b.getAttribute('data-platform')||'');
  });
 }
 var saved=null;
 try{saved=localStorage.getItem('meridian.lang');}catch(e){}
 apply(meta.explicit||(L[saved]?saved:cur));
 document.querySelectorAll('[data-set-lang]').forEach(function(b){
  b.addEventListener('click',function(){
   var l=b.getAttribute('data-set-lang');
   try{localStorage.setItem('meridian.lang',l);}catch(e){}
   apply(l);
  });
 });
 document.querySelectorAll('[data-copy]').forEach(function(b){b.addEventListener('click',function(){
  var t=b.getAttribute('data-copy');(navigator.clipboard?navigator.clipboard.writeText(t):Promise.reject()).then(function(){
   var o=b.innerHTML;b.innerHTML='<b>'+L[cur].copied+'</b>';setTimeout(function(){b.innerHTML=o;},1400)}).catch(function(){var i=document.getElementById('link');i.value=t;i.select();});
 });});
})();
</script></body></html>`))

// ---------------------------------------------------------------- IP blocks (manual, anti-abuse)

type ipBlock struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"-"`
	IP        string `json:"ip"`
	Reason    string `json:"reason"`
	CreatedAt int64  `json:"created_at"`
	CreatedBy int64  `json:"created_by"`
	ExpiresAt int64  `json:"expires_at"`
}

func (p *Panel) apiBlocks(w http.ResponseWriter, r *http.Request, a *Account) error {
	acct := scopeAccount(r, a)
	// blocks whose time is up are lifted by the jobs within seconds: never shown as current
	q := `SELECT id, account_id, ip, reason, created_at, created_by, expires_at FROM ip_blocks WHERE (expires_at = 0 OR expires_at > ?)`
	args := []any{now()}
	if acct > 0 {
		q += ` AND account_id = ?`
		args = append(args, acct)
	}
	rows, err := p.db.QueryContext(r.Context(), q+` ORDER BY id DESC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []ipBlock{}
	for rows.Next() {
		var b ipBlock
		if err := rows.Scan(&b.ID, &b.AccountID, &b.IP, &b.Reason, &b.CreatedAt, &b.CreatedBy, &b.ExpiresAt); err != nil {
			return err
		}
		out = append(out, b)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type blockInput struct {
	IP     string `json:"ip" doc:"An IP address or CIDR range (IPv4 /8 or narrower, IPv6 /32 or narrower)"`
	Reason string `json:"reason"`
	Hours  int    `json:"hours" doc:"How long; 0 = until removed"`
}

// normalizeBlock validates a block target. Ranges wide enough to lock out large parts of the
// internet (or everyone) are refused, as are loopback and unspecified addresses.
func normalizeBlock(s string) (string, error) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap()
		if a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() {
			return "", errStatus(http.StatusBadRequest, "that address cannot be blocked")
		}
		return a.String(), nil
	}
	pf, err := netip.ParsePrefix(s)
	if err != nil {
		return "", errStatus(http.StatusBadRequest, "enter an IP address or a CIDR range")
	}
	pf = pf.Masked()
	if (pf.Addr().Is4() && pf.Bits() < 8) || (pf.Addr().Is6() && pf.Bits() < 32) {
		return "", errStatus(http.StatusBadRequest, "that range is too wide")
	}
	if pf.Addr().IsLoopback() || pf.Addr().IsUnspecified() {
		return "", errStatus(http.StatusBadRequest, "that range cannot be blocked")
	}
	return pf.String(), nil
}

func (p *Panel) apiCreateBlock(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in blockInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	ip, err := normalizeBlock(in.IP)
	if err != nil {
		return err
	}
	if in.Hours < 0 || in.Hours > 24*3650 {
		return errStatus(http.StatusBadRequest, "hours must be between 0 (until removed) and 87600")
	}
	acct := a.ID
	exp := int64(0)
	if in.Hours > 0 {
		exp = now() + int64(in.Hours)*3600
	}
	var n int
	_ = p.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM ip_blocks WHERE account_id = ? AND (expires_at = 0 OR expires_at > ?)`,
		acct, now()).Scan(&n)
	if n >= 5000 {
		return errStatus(http.StatusForbidden, "at most 5000 blocked addresses - use ranges")
	}
	_, err = p.db.Exec1(`INSERT INTO ip_blocks (account_id, ip, reason, created_at, created_by, expires_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, ip) DO UPDATE SET reason = excluded.reason, expires_at = excluded.expires_at`,
		acct, ip, cleanName(in.Reason, 200), now(), a.ID, exp)
	if err != nil {
		return err
	}
	p.event(acct, "warn", "ip_blocked", 0, 0, a.ID, fmt.Sprintf("%s blocked %s on all servers%s", a.Username, ip,
		map[bool]string{true: fmt.Sprintf(" for %dh", in.Hours), false: ""}[in.Hours > 0]), nil)
	p.touchAccount(acct)
	return p.apiBlocks(w, r, a)
}

func (p *Panel) apiDeleteBlock(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var acct int64
	var ip string
	if err := p.db.QueryRowContext(r.Context(), `SELECT account_id, ip FROM ip_blocks WHERE id = ?`, id).Scan(&acct, &ip); err != nil {
		return errNotFound
	}
	if !a.IsOwner() && acct != a.ID {
		return errNotFound
	}
	if _, err := p.db.Exec1(`DELETE FROM ip_blocks WHERE id = ?`, id); err != nil {
		return err
	}
	p.event(acct, "info", "ip_unblocked", 0, 0, a.ID, fmt.Sprintf("%s unblocked %s", a.Username, ip), nil)
	p.touchAccount(acct)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	return nil
}

// countOf writes n with the right form of a noun: "1 server", "2 servers".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
