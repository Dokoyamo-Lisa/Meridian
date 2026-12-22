package panel

import (
	"fmt"
	"html/template"
)

// The pages the panel writes by itself - subscription pages, the region notice - open in the site's
// look as well, with the colours below (the app's are in web/src/app.css and themes.css; these are
// the few such a page needs). "auto" follows the device: Ice, or Paper on one set to light.

type pageTone struct {
	scheme                               string // light | dark
	page, surface, line, line2           string
	ink, ink2, ink3, accent, good, warn  string
	display, displayStyle, displayWeight string // headings and figures: font, style, the figures' weight
	glow                                 string // the page's background light
}

const (
	sansDisplay  = `-apple-system,"SF Pro Display",system-ui,sans-serif`
	serifDisplay = `"Iowan Old Style","Palatino Linotype",Palatino,"Book Antiqua",Georgia,serif`
)

var pageTones = map[string]pageTone{
	"romance": {"light", "#fbf0f2", "#fffafb", "rgba(122,30,64,.1)", "rgba(122,30,64,.19)", "#3e1d2b", "#6c4253", "#876071", "#c13a66", "#3d7a4b", "#96600e",
		serifDisplay, "italic", "400",
		"radial-gradient(48vw 34vw at 6% -6%,rgba(255,196,212,.8),transparent 70%),radial-gradient(40vw 30vw at 102% 4%,rgba(226,210,255,.5),transparent 70%),radial-gradient(52vw 40vw at 96% 108%,rgba(255,214,190,.55),transparent 70%)"},
	"umbrella": {"dark", "#0a0a0b", "#111113", "rgba(255,255,255,.085)", "rgba(255,255,255,.17)", "#f3f1ee", "#bcb8b3", "#86827d", "#ff5b63", "#5cc48a", "#e7b544",
		`"Helvetica Neue","Arial Narrow","Roboto Condensed",Arial,sans-serif`, "normal", "300",
		"radial-gradient(70vw 34vw at 50% -12%,rgba(212,42,51,.13),transparent 70%)"},
	"ice": {"dark", "#07090d", "#0c1017", "rgba(205,220,240,.075)", "rgba(205,220,240,.15)", "#e6ebf1", "#a6b1be", "#6f7a89", "#8cc0ff", "#4cc38a", "#e3b341",
		sansDisplay, "normal", "300", "radial-gradient(60vw 40vw at 50% -10%,rgba(90,140,210,.06),transparent 70%)"},
	"celadon": {"dark", "#111413", "#171b1a", "rgba(220,236,230,.07)", "rgba(220,236,230,.14)", "#e7ecea", "#a9b1ae", "#78817e", "#98c6bc", "#8fc589", "#dfb97c",
		sansDisplay, "normal", "300", "none"},
	"ink": {"dark", "#13110f", "#1a1714", "rgba(236,229,216,.09)", "rgba(236,229,216,.2)", "#ece5d8", "#c4bcad", "#958d7f", "#93bde3", "#8dbd84", "#dcaa55",
		`"New York","Charter",Georgia,serif`, "normal", "400", "none"},
	"paper": {"light", "#f3efe6", "#fbf8f2", "rgba(29,27,23,.09)", "rgba(29,27,23,.17)", "#1d1b17", "#4b463e", "#7b746a", "#2c6aa3", "#3b7a44", "#a2690f",
		sansDisplay, "normal", "300", "none"},
	"mist": {"light", "#eef2f1", "#fafcfb", "rgba(24,32,30,.09)", "rgba(24,32,30,.17)", "#18201e", "#43504c", "#74807c", "#487d73", "#448247", "#a8762c",
		sansDisplay, "normal", "300", "none"},
	// Postmodernism's dot grid and outlines come from the page's .look-postmodern rules (subserve.go)
	"postmodern": {"light", "#f4eee2", "#fffbf2", "rgba(23,21,26,.16)", "rgba(23,21,26,.36)", "#17151a", "#3b3640", "#5c5562", "#2346d8", "#17744a", "#8a5200",
		`Futura,"Futura PT","Avenir Next","Century Gothic","Trebuchet MS",sans-serif`, "normal", "800", "none"},
	// Time: the rules and double rules come from the page's .look-time rules (subserve.go); the dial needs
	// the pages' script, which this page does not have
	"time": {"dark", "#020305", "#090b10", "rgba(242,244,248,.14)", "rgba(242,244,248,.34)", "#f2f4f8", "#dfe3ea", "#c0c6d0", "#c8a96e", "#a9d6a3", "#e6c074",
		`Didot,"Bodoni 72","Bodoni MT","Playfair Display","Big Caslon","Palatino Linotype",Georgia,serif`, "normal", "700",
		"none"},
	// Minecraft: the earth, the grass edge and the stone slabs come from the page's .look-minecraft rules (subserve.go)
	"minecraft": {"dark", "#1d1610", "#2c2c2c", "rgba(255,255,255,.1)", "rgba(255,255,255,.22)", "#f4f4f4", "#cfcfcf", "#a8a8a8", "#7fe08a", "#6fdc6a", "#ffd23f",
		`ui-monospace,"SF Mono","Cascadia Mono",Menlo,Consolas,"Courier New",monospace`, "normal", "700", "none"},
	// Stranding: dark glass and one deep blue; the pictures behind it need the pages' script
	"stranding": {"dark", "#0b0d0e", "#0d1524", "rgba(150,185,240,.15)", "rgba(150,185,240,.32)", "#eef3fb", "#c6d2e4", "#9aaac0", "#8fb8ff", "#7fd1a8", "#f3c48d",
		sansDisplay, "normal", "200", "radial-gradient(60vw 40vw at 50% -10%,rgba(58,116,220,.12),transparent 70%)"},
	// Farewell Letter: by day Prussian blue on paper (farewellNight below is its face by night, as the
	// device is set); crimson is the pages' .look-farewell rules' own
	"farewell": {"light", "#f4f1ea", "#faf8f3", "rgba(23,58,120,.14)", "rgba(23,58,120,.28)", "#1b2a4a", "#3c4a68", "#56627c", "#173a78", "#1f5c9e", "#8f5d0e",
		serifDisplay, "italic", "400", "radial-gradient(70vw 30vw at 50% -8%,rgba(23,58,120,.08),transparent 70%)"},
	// Silent Night: a village under snow - by day its pale morning, by night the blue hour (silentNight)
	"silentnight": {"light", "#e6f0fc", "#f6faff", "rgba(30,72,140,.13)", "rgba(30,72,140,.26)", "#10264f", "#34507f", "#4f6890", "#1f5bb8", "#1b6d9e", "#8a5708",
		sansDisplay, "normal", "200", "linear-gradient(#bcd8f8,#e6f0fc 60vh)"},
}

// farewellNight is the Farewell Letter look by night: the city's dark blue, lamplight blue for the ink.
var farewellNight = pageTone{"dark", "#060a14", "#0c1322", "rgba(169,200,255,.13)", "rgba(169,200,255,.26)", "#e3e9f5", "#b9c6de", "#93a1bc", "#a9c8ff", "#8fc0ff", "#f0c27a",
	serifDisplay, "italic", "400", "radial-gradient(70vw 34vw at 50% -10%,rgba(169,200,255,.08),transparent 70%)"}

// silentNight is the Silent Night look by night (pageTones has its morning): the blue hour, with the
// warm light of a window kept for what needs a look.
var silentNight = pageTone{"dark", "#071230", "#0e1d47", "rgba(170,203,255,.14)", "rgba(170,203,255,.28)", "#edf4ff", "#c0d2f2", "#93abd6", "#9cc6ff", "#8fdcff", "#ffc987",
	sansDisplay, "normal", "200", "radial-gradient(70vw 40vw at 50% -10%,rgba(90,140,255,.22),transparent 70%)"}

// nightFaces are the looks with a face for each half of the day, by their night one.
var nightFaces = map[string]pageTone{"farewell": farewellNight, "silentnight": silentNight}

func (t pageTone) vars() string {
	return fmt.Sprintf("color-scheme:%s;--page:%s;--surface:%s;--line:%s;--line2:%s;--ink:%s;--ink2:%s;--ink3:%s;--accent:%s;--good:%s;--warn:%s;"+
		"--display:%s;--display-style:%s;--display-weight:%s;--glow:%s",
		t.scheme, t.page, t.surface, t.line, t.line2, t.ink, t.ink2, t.ink3, t.accent, t.good, t.warn, t.display, t.displayStyle, t.displayWeight, t.glow)
}

// lookCSS is the :root rules of a site's look for a page the panel writes.
func lookCSS(tone string) template.CSS {
	if tone == "auto" {
		return template.CSS(":root{" + pageTones["ice"].vars() + "}@media (prefers-color-scheme:light){:root{" + pageTones["paper"].vars() + "}}")
	}
	if night, ok := nightFaces[tone]; ok {
		return template.CSS(":root{" + pageTones[tone].vars() + "}@media (prefers-color-scheme:dark){:root{" + night.vars() + "}}")
	}
	t, ok := pageTones[tone]
	if !ok {
		t = pageTones[siteTones[0]]
	}
	return template.CSS(":root{" + t.vars() + "}")
}

// lookColor is the colour browsers may paint around a page in a look (its theme-color).
func lookColor(tone string) string {
	if t, ok := pageTones[tone]; ok {
		return t.page
	}
	if tone == "auto" {
		return pageTones["ice"].page
	}
	return pageTones[siteTones[0]].page
}

// pageFrame is what the pages the panel writes for people outside it share - the users' page and the
// block page: the page itself, the brand line, the language switch (buttons there, links here), the
// headings, sections, figures and bar, each look's touches on them, and the Chinese type.
const pageFrame template.CSS = `*{box-sizing:border-box}body{margin:0;min-height:100vh;background:var(--page) fixed;background-image:var(--glow);color:var(--ink);font:14px/1.55 -apple-system,BlinkMacSystemFont,"SF Pro Text",system-ui,sans-serif;font-feature-settings:"tnum" 1;-webkit-font-smoothing:antialiased}
::selection{background:color-mix(in srgb,var(--accent) 22%,transparent)}
.top-bar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.brand{display:flex;align-items:center;gap:10px;font-size:11px;letter-spacing:.44em;text-transform:uppercase;color:var(--ink3)}.brand .mark{width:18px;height:18px;flex:none;object-fit:contain}
.lang-pick{display:inline-flex;gap:2px;padding:2px;border:1px solid var(--line);border-radius:999px;background:var(--surface)}
.lang-pick :is(a,button){border:0;text-decoration:none;background:none;color:var(--ink3);font:inherit;font-size:11px;padding:4px 9px;border-radius:999px;cursor:pointer;transition:color .2s,background .2s}
.lang-pick :is(a,button):hover{color:var(--ink)}
.lang-pick :is([aria-pressed="true"],[aria-current="page"]){background:color-mix(in srgb,var(--accent) 16%,transparent);color:var(--ink)}
h1{font:var(--display-style) 400 30px/1.15 var(--display);margin:10px 0 4px;letter-spacing:-.01em}
.sub{color:var(--ink3);font-size:13px}
section{border-top:1px solid var(--line);margin-top:28px;padding-top:16px}
h2{font-size:12px;font-weight:600;letter-spacing:.08em;margin:0 0 14px;color:var(--ink)}
.bar{height:3px;border-radius:3px;background:var(--line2);overflow:hidden;margin-top:10px}.bar i{display:block;height:100%;background:var(--accent)}
.figs{display:flex;gap:36px;flex-wrap:wrap}.fig b{display:block;font:var(--display-style) var(--display-weight) 26px/1.1 var(--display);letter-spacing:-.01em}.fig span{font-size:11px;color:var(--ink3)}
.paused{color:var(--warn)}.note{font-size:12px;color:var(--ink3);margin-top:28px}
.look-romance .brand{font:italic 400 15px/1 var(--display);letter-spacing:.02em;text-transform:none;color:var(--ink2)}.look-romance .brand .mark{width:22px;height:22px}
.look-romance h2{font:500 16px/1.3 var(--display);letter-spacing:.01em}
.look-romance section{border-top-color:transparent;background:linear-gradient(90deg,var(--line2),rgba(193,58,102,.35) 35%,transparent) top/100% 1px no-repeat}
.look-farewell body{font-family:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,serif}.look-farewell .brand{font:italic 500 16px/1 var(--display);letter-spacing:0;text-transform:none;color:var(--ink)}.look-farewell .brand .mark{width:22px;height:22px}
.look-farewell h1{font-style:normal;font-weight:500;letter-spacing:.04em}.look-farewell h2{font:500 16px/1.3 var(--display);letter-spacing:.06em}
.look-farewell section{border-top-color:transparent;background:linear-gradient(90deg,var(--line2),rgba(176,38,63,.4) 30%,transparent 70%) top/100% 1px no-repeat}
.look-farewell .bar i{background:linear-gradient(90deg,var(--accent),#b0263f)}.look-farewell :is(.lang-pick,.lang-pick :is(a,button)){border-radius:2px}
.look-silentnight .brand{font:300 17px/1 var(--display);letter-spacing:.02em;text-transform:none;color:var(--ink)}.look-silentnight .brand .mark{width:22px;height:22px}.look-silentnight h1{font-weight:200;letter-spacing:-.02em}
.look-umbrella .brand{letter-spacing:.42em;font-weight:600}.look-umbrella h1{text-transform:uppercase;letter-spacing:.08em;font-weight:500;font-size:26px}
.look-umbrella h2{text-transform:uppercase;letter-spacing:.16em;font-size:11px}
.look-postmodern body{background-image:radial-gradient(rgba(23,21,26,.15) 1.2px,transparent 1.6px);background-size:22px 22px}
.look-postmodern .brand{color:#17151a;font-weight:700}.look-postmodern h1{width:fit-content;letter-spacing:-.025em;background:linear-gradient(transparent 58%,#ffd23f 58% 92%,transparent 92%)}
.look-postmodern section{border-top:3px solid #17151a}.look-postmodern h2{display:inline-block;padding:5px 9px 4px;background:#6fdcb9;border:2px solid #17151a;box-shadow:2px 2px 0 #17151a;text-transform:uppercase;letter-spacing:.06em;font-family:var(--display);font-weight:700}
.look-postmodern .bar{height:10px;border:1.5px solid #17151a;border-radius:0;background:#fff}.look-postmodern .bar i{background:repeating-linear-gradient(-45deg,#2346d8 0 5px,#4a68ec 5px 10px)}
.look-postmodern .lang-pick{border:2px solid #17151a;background:#fff;box-shadow:2px 2px 0 #17151a}
.look-time .brand{font:400 20px/1 var(--display);letter-spacing:0;text-transform:none;color:var(--ink)}
.look-time h1{font-size:56px;letter-spacing:-.01em}
.look-time section{border-top:1px solid var(--line2)}.look-time h2{font:400 24px/1.15 var(--display);letter-spacing:0;text-transform:none;color:var(--ink)}
.look-time .bar{height:1px;border-radius:0;background:var(--line2);overflow:visible}.look-time .bar i{height:3px;margin-top:-1px;border-radius:0;background:#f2f4f8}
.look-time .lang-pick,.look-time .lang-pick :is(a,button){border-radius:0}
.look-minecraft body{background:linear-gradient(rgba(0,0,0,.1),rgba(0,0,0,.45)) fixed,url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='64' height='64' viewBox='0 0 16 16' shape-rendering='crispEdges'%3E%3Crect width='16' height='16' fill='%23241a12'/%3E%3Cpath fill='%2333261b' d='M1 0h1v1h-1zM3 0h1v1h-1zM6 0h1v1h-1zM8 0h1v1h-1zM10 0h1v1h-1zM11 0h1v1h-1zM14 0h1v1h-1zM5 1h1v1h-1zM8 1h1v1h-1zM9 1h1v1h-1zM1 2h1v1h-1zM2 2h1v1h-1zM3 3h1v1h-1zM6 3h1v1h-1zM8 3h1v1h-1zM6 4h1v1h-1zM14 4h1v1h-1zM1 5h1v1h-1zM2 5h1v1h-1zM4 5h1v1h-1zM8 5h1v1h-1zM3 6h1v1h-1zM10 6h1v1h-1zM3 7h1v1h-1zM10 7h1v1h-1zM12 7h1v1h-1zM13 7h1v1h-1zM1 8h1v1h-1zM2 8h1v1h-1zM3 8h1v1h-1zM4 8h1v1h-1zM6 8h1v1h-1zM9 8h1v1h-1zM13 8h1v1h-1zM2 9h1v1h-1zM3 9h1v1h-1zM8 9h1v1h-1zM11 9h1v1h-1zM13 9h1v1h-1zM3 11h1v1h-1zM4 11h1v1h-1zM8 12h1v1h-1zM8 13h1v1h-1zM9 13h1v1h-1zM12 13h1v1h-1zM2 14h1v1h-1zM3 14h1v1h-1zM2 15h1v1h-1zM13 15h1v1h-1z'/%3E%3Cpath fill='%2318110b' d='M15 0h1v1h-1zM12 1h1v1h-1zM3 2h1v1h-1zM12 2h1v1h-1zM0 5h1v1h-1zM5 5h1v1h-1zM4 6h1v1h-1zM5 6h1v1h-1zM6 6h1v1h-1zM14 7h1v1h-1zM15 7h1v1h-1zM10 8h1v1h-1zM7 9h1v1h-1zM4 10h1v1h-1zM9 10h1v1h-1zM0 11h1v1h-1zM6 11h1v1h-1zM14 11h1v1h-1zM15 11h1v1h-1zM0 12h1v1h-1zM1 12h1v1h-1zM14 12h1v1h-1zM7 13h1v1h-1zM11 14h1v1h-1zM12 14h1v1h-1zM14 14h1v1h-1zM0 15h1v1h-1zM15 15h1v1h-1z'/%3E%3Cpath fill='%233d2e21' d='M7 1h1v1h-1zM9 2h1v1h-1zM1 3h1v1h-1zM11 4h1v1h-1zM14 5h1v1h-1zM9 6h1v1h-1zM5 9h1v1h-1zM2 10h1v1h-1zM5 11h1v1h-1zM13 14h1v1h-1z'/%3E%3C/svg%3E") 0 0/64px 64px;image-rendering:pixelated;border-top:4px solid #6cb33d}
.look-minecraft main::before{content:"";position:fixed;left:0;right:0;top:4px;height:12px;background:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='64' height='16' viewBox='0 0 16 4' shape-rendering='crispEdges'%3E%3Crect x='0' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='1' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='2' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='3' y='0' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='4' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='4' y='1' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='5' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='5' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='5' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='6' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='7' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='7' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='7' y='2' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='8' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='9' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='9' y='1' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='10' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='10' y='1' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='10' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='11' y='0' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='11' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='11' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='12' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='12' y='1' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='12' y='2' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='13' y='0' width='1' height='1' fill='%235d9e34'/%3E%3Crect x='13' y='1' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='14' y='0' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='15' y='0' width='1' height='1' fill='%234f8a2b'/%3E%3Crect x='15' y='1' width='1' height='1' fill='%236cb33d'/%3E%3Crect x='15' y='2' width='1' height='1' fill='%235d9e34'/%3E%3C/svg%3E") 0 0/64px 16px repeat-x;pointer-events:none}
.look-minecraft :is(h1,h2,.brand){text-shadow:2px 2px 0 rgba(0,0,0,.75)}.look-minecraft h1{letter-spacing:0}.look-minecraft h2{color:#ffff55}
.look-minecraft .bar{height:6px;border-radius:0;background:#111;box-shadow:0 0 0 1px #000}.look-minecraft .bar i{border-radius:0;background:repeating-linear-gradient(90deg,#80ff20 0 9px,#3d8a10 9px 10px)}
.look-minecraft .lang-pick,.look-minecraft .lang-pick :is(a,button){border-radius:0}
html:lang(zh-Hans) body{font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei","Noto Sans CJK SC",system-ui,sans-serif;line-height:1.7;line-break:strict}
html:lang(zh-Hant) body{font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang TC","PingFang HK","Microsoft JhengHei","Noto Sans CJK TC",system-ui,sans-serif;line-height:1.7;line-break:strict}
html:lang(zh-Hans).look-romance{--display:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,楷体,楷体_gb2312,"Kaiti SC",STKaiti,KaiTi,"Songti SC",serif}
html:lang(zh-Hant).look-romance{--display:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,"Kaiti TC",STKaiti,"AR PL UKai TW","Songti TC",DFKai-SB,serif}
html:lang(zh-Hans).look-farewell{--display:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,"Songti SC","Noto Serif CJK SC","Source Han Serif SC",SimSun,serif}html:lang(zh-Hans).look-farewell body{font-family:var(--display)}
html:lang(zh-Hant).look-farewell{--display:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,"Songti TC","Noto Serif CJK TC","Source Han Serif TC",PMingLiU,serif}html:lang(zh-Hant).look-farewell body{font-family:var(--display)}
html:lang(zh-Hans).look-ink,html:lang(zh-Hans).look-time{--display:"New York","Charter",Georgia,"Songti SC","Noto Serif CJK SC","Source Han Serif SC",SimSun,serif}
html:lang(zh-Hant).look-ink,html:lang(zh-Hant).look-time{--display:"New York","Charter",Georgia,"Songti TC","Noto Serif CJK TC","Source Han Serif TC",PMingLiU,serif}
html:is(:lang(zh-Hans),:lang(zh-Hant)).look-romance :is(h1,h2,.brand,.fig b){font-style:normal;letter-spacing:.02em}
html:is(:lang(zh-Hans),:lang(zh-Hant)).look-umbrella :is(.brand,h1,h2){letter-spacing:.06em}
html:is(:lang(zh-Hans),:lang(zh-Hant)) .sub,html:is(:lang(zh-Hans),:lang(zh-Hant)) .note{line-height:1.75}`
