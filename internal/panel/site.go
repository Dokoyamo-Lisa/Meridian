package panel

import (
	"net/netip"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// The sites people visit: a destination's host folded into the website it belongs to, so a list of
// "often visited" is not flooded by the many names one site loads its pages from
// (www.youtube.com, i.ytimg.com and rr3---sn-x.googlevideo.com are all YouTube).

// siteAliases: the registrable domains a site serves its pages, pictures and video from, and the
// site they belong to. Only names that belong to a single website go here - a shared CDN
// (cloudfront.net, akamaized.net) says nothing about which site it served.
var siteAliases = map[string]string{
	"googlevideo.com": "youtube.com", "ytimg.com": "youtube.com", "youtu.be": "youtube.com", "youtube-nocookie.com": "youtube.com",
	"ggpht.com":   "youtube.com",
	"gstatic.com": "google.com", "googleapis.com": "google.com", "googleusercontent.com": "google.com", "1e100.net": "google.com",
	"twimg.com": "x.com", "t.co": "x.com", "twitter.com": "x.com",
	"githubusercontent.com": "github.com", "githubassets.com": "github.com", "github.io": "github.com",
	"fbcdn.net": "facebook.com", "facebook.net": "facebook.com", "fb.com": "facebook.com", "messenger.com": "facebook.com",
	"cdninstagram.com": "instagram.com",
	"discordapp.com":   "discord.com", "discordapp.net": "discord.com", "discord.gg": "discord.com", "discord.media": "discord.com",
	"oaistatic.com": "chatgpt.com", "oaiusercontent.com": "chatgpt.com",
	"whatsapp.net": "whatsapp.com", "wa.me": "whatsapp.com",
	"telegram.org": "telegram.org", "t.me": "telegram.org", "telegram.me": "telegram.org", "telesco.pe": "telegram.org",
	"nflxvideo.net": "netflix.com", "nflximg.net": "netflix.com", "nflxext.com": "netflix.com", "nflxso.net": "netflix.com",
	"tiktokcdn.com": "tiktok.com", "tiktokv.com": "tiktok.com", "tiktokcdn-us.com": "tiktok.com", "byteoversea.com": "tiktok.com",
	"redditmedia.com": "reddit.com", "redditstatic.com": "reddit.com", "redd.it": "reddit.com",
	"spotifycdn.com": "spotify.com", "scdn.co": "spotify.com", "spoti.fi": "spotify.com",
	"licdn.com": "linkedin.com", "lnkd.in": "linkedin.com",
	"pinimg.com":    "pinterest.com",
	"twitchcdn.net": "twitch.tv", "jtvnw.net": "twitch.tv", "ttvnw.net": "twitch.tv",
	"steamstatic.com": "steampowered.com", "steamcommunity.com": "steampowered.com", "steamserver.net": "steampowered.com",
	"claudeusercontent.com": "claude.ai",
	"wikimedia.org":         "wikipedia.org",
	"sstatic.net":           "stackoverflow.com",
}

// siteOf is the site a destination host belongs to: its registrable domain (eTLD+1: bbc.co.uk,
// example.com.cn), folded by siteAliases; an address stays itself. Lower-case, without a trailing dot.
func siteOf(host string) string {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	if h == "" {
		return ""
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return a.Unmap().String()
	}
	// a site's own names first, at any depth: some are public suffixes of their own
	// (githubusercontent.com lets anyone have a name under it)
	for d := h; ; {
		if s, ok := siteAliases[d]; ok {
			return s
		}
		i := strings.IndexByte(d, '.')
		if i < 0 {
			break
		}
		d = d[i+1:]
	}
	site, err := publicsuffix.EffectiveTLDPlusOne(h)
	if err != nil { // a public suffix itself, or a single label (a name on a local network)
		site = h
	}
	return site
}

// siteIsIP: the site is an address - a connection with no name to it.
func siteIsIP(site string) bool {
	_, err := netip.ParseAddr(site)
	return err == nil
}

// Background names: what devices reach by themselves - checking they are online, the time,
// certificate revocation, encrypted DNS, push channels. Shown only when asked for: they say nothing
// about what a person visited. Nothing is blocked; this only filters a list.
var (
	noiseHosts = []string{
		"connectivitycheck.gstatic.com", "connectivitycheck.android.com", "clients3.google.com", "clients1.google.com",
		"captive.apple.com", "www.msftconnecttest.com", "msftconnecttest.com", "www.msftncsi.com", "detectportal.firefox.com",
		"nmcheck.gnome.org", "network-test.debian.org", "connectivity-check.ubuntu.com", "cp.cloudflare.com",
		"dns.google", "dns.google.com", "cloudflare-dns.com", "one.one.one.one", "dns.quad9.net", "doh.opendns.com",
		"mtalk.google.com", "android.clients.google.com", "api.push.apple.com", "push.apple.com",
		"time.apple.com", "time.windows.com", "time.google.com", "pool.ntp.org",
	}
	// a prefix counts only with two more labels after it: time.nist.gov is the clock, time.com a site
	noisePrefixes = []string{"ocsp.", "crl.", "time.", "ntp.", "captive.", "connectivitycheck.", "push."}
	noiseSuffixes = []string{".push.apple.com", ".pool.ntp.org", ".ntp.org", ".gvt1.com", ".digicert.com", ".pki.goog", ".lencr.org"}
)

// noiseSQL is a condition on a host column that leaves the background names out, with its arguments.
func noiseSQL(col string) (string, []any) {
	var parts []string
	var args []any
	for _, h := range noiseHosts {
		parts = append(parts, col+" = ?")
		args = append(args, h)
	}
	for _, p := range noisePrefixes {
		parts = append(parts, col+" LIKE ?")
		args = append(args, p+"%.%")
	}
	for _, s := range noiseSuffixes {
		parts = append(parts, col+" LIKE ?")
		args = append(args, "%"+s)
	}
	return "NOT (" + strings.Join(parts, " OR ") + ")", args
}

// isNoise is noiseSQL for one host, in Go.
func isNoise(host string) bool {
	h := strings.ToLower(host)
	for _, x := range noiseHosts {
		if h == x {
			return true
		}
	}
	for _, p := range noisePrefixes {
		if strings.HasPrefix(h, p) && strings.Contains(h[len(p):], ".") {
			return true
		}
	}
	for _, s := range noiseSuffixes {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}
