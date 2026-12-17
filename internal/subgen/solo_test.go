package subgen

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func yamlOf(t *testing.T, m omap) string {
	t.Helper()
	b, err := yaml.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestSoloKinds: mieru goes to mihomo, Stash, Shadowrocket, Loon and Quantumult X (the last two over
// TCP), Snell (version 4) to mihomo, Stash, Surge, sing-box and Loon; every other app says why not.
func TestSoloKinds(t *testing.T) {
	mieru := Endpoint{Name: "Tokyo · mieru", Kind: KindMieru, Host: "203.0.113.5", Port: 30001, Username: "u7", Password: "p-very-secret-1234", Transport: "tcp"}
	snell := Endpoint{Name: "Tokyo · Snell", Kind: KindSnell, Host: "203.0.113.5", Port: 31001, Password: "psk-very-secret-12345"}
	want := map[string]map[string]bool{
		KindMieru: {"mihomo": true, "stash": true, "shadowrocket": true, "loon": true, "quanx": true},
		KindSnell: {"mihomo": true, "stash": true, "surge": true, "singbox": true, "loon": true},
	}
	for _, e := range []Endpoint{mieru, snell} {
		for _, s := range Support(e) {
			if s.OK != want[e.Kind][s.App] {
				t.Errorf("%s in %s: ok %v (%s)", e.Kind, s.App, s.OK, s.Why)
			}
			if !s.OK && s.Why == "" {
				t.Errorf("%s in %s: no reason", e.Kind, s.App)
			}
		}
	}
	m, _ := clashProxy(mieru, false)
	if y := yamlOf(t, m); !strings.Contains(y, "type: mieru") || !strings.Contains(y, "transport: TCP") || !strings.Contains(y, "username: u7") {
		t.Errorf("mihomo mieru: %s", y)
	}
	m, _ = clashProxy(mieru, true)
	if y := yamlOf(t, m); !strings.Contains(y, "transport: tcp") || strings.Contains(y, "multiplexing") {
		t.Errorf("Stash mieru: %s", y)
	}
	m, _ = clashProxy(snell, false)
	if y := yamlOf(t, m); !strings.Contains(y, "type: snell") || !strings.Contains(y, "version: 4") || !strings.Contains(y, "psk: psk-very-secret-12345") {
		t.Errorf("mihomo snell: %s", y)
	}
	if l, _, why := surgeLine(snell, 0); why != "" || !strings.Contains(l, "= snell, 203.0.113.5, 31001, psk=psk-very-secret-12345, version=4") {
		t.Errorf("Surge snell: %q %s", l, why)
	}
	if l, why := loonLine(snell); why != "" || l != `Tokyo · Snell=Snell,203.0.113.5,31001,"psk-very-secret-12345",version=4,udp=true` {
		t.Errorf("Loon snell: %q %s", l, why)
	}
	if l, why := loonLine(mieru); why != "" || l != `Tokyo · mieru=mieru,203.0.113.5,30001,"u7","p-very-secret-1234",udp=true` {
		t.Errorf("Loon mieru: %q %s", l, why)
	}
	if l, why := quanxLine(mieru); why != "" || l != "mieru=203.0.113.5:30001, username=u7, password=p-very-secret-1234, udp-relay=true, udp-over-tcp=true, tag=Tokyo · mieru" {
		t.Errorf("Quantumult X mieru: %q %s", l, why)
	}
	overUDP := mieru
	overUDP.Transport = "udp"
	if _, why := loonLine(overUDP); why != whyMieruUDP {
		t.Errorf("Loon mieru over UDP: %s", why)
	}
	if _, why := quanxLine(overUDP); why != whyMieruUDP {
		t.Errorf("Quantumult X mieru over UDP: %s", why)
	}
	if o, _, why := singboxOutbound(snell); why != "" || o == nil {
		t.Errorf("sing-box snell: %s", why)
	}
	u, why := uri(mieru, profileRocket)
	if why != "" || u != "mierus://u7:p-very-secret-1234@203.0.113.5?mtu=1400&multiplexing=MULTIPLEXING_LOW&port=30001&profile=Tokyo%20%C2%B7%20mieru&protocol=TCP" {
		t.Errorf("Shadowrocket mieru: %q %s", u, why)
	}
	if u, why = uri(mieru, profileFull); u != "" || why != whyProtocol {
		t.Errorf("a mieru link for an Xray app: %q %s", u, why)
	}
	v6 := mieru
	v6.Host, v6.Transport = "2001:db8::5", "udp"
	if u, why = uri(v6, profileRocket); why != "" || !strings.Contains(u, "@[2001:db8::5]?") || !strings.Contains(u, "protocol=UDP") || strings.Contains(u, "@[2001:db8::5]:") {
		t.Errorf("Shadowrocket mieru IPv6: %q %s", u, why)
	}
}

// TestShadowrocketReadsWhatItSupports: VLESS Encryption, HTTPUpgrade and XHTTP go out as the share
// links Shadowrocket already stores. REALITY stays on raw TCP. sing-box 1.14 has no encryption
// field, so that profile still leaves the node out. A self-signed certificate is never a link.
func TestShadowrocketReadsWhatItSupports(t *testing.T) {
	enc := Endpoint{Name: "Tokyo · REALITY", Kind: KindVLESS, Host: "203.0.113.5", Port: 443, UUID: gUUID,
		Flow: "xtls-rprx-vision", Transport: TransportRaw, Security: SecurityReality, SNI: "www.apple.com",
		Fingerprint: "chrome", PublicKey: gPBK, ShortID: gSID,
		Encryption: "mlkem768x25519plus.native.0rtt." + gEncKey}
	if why := WhyNot(FormatShadowrocket, enc); why != "" {
		t.Fatalf("Shadowrocket encryption: %s", why)
	}
	u, why := uri(enc, profileRocket)
	if why != "" || !strings.Contains(u, "encryption=mlkem768x25519plus.native.0rtt."+gEncKey) {
		t.Fatalf("link: %s %s", u, why)
	}
	for _, f := range []string{FormatSingBox, FormatHiddify, FormatQuanX} {
		if why := WhyNot(f, enc); why != whyEncryption {
			t.Errorf("%s: %s", f, why)
		}
	}
	// Loon takes it in its own fields (encryption-mode, -rtt, -public-keys)
	if l, why := loonLine(enc); why != "" || !strings.Contains(l, `,encryption-mode=native,encryption-rtt=0rtt,encryption-public-keys="`+gEncKey+`"`) || !strings.Contains(l, ",flow=xtls-rprx-vision") {
		t.Errorf("Loon encryption: %q %s", l, why)
	}
	bad := enc
	bad.Encryption = "mlkem768x25519plus.weird.0rtt." + gEncKey
	if _, why := loonLine(bad); why != whyEncryption {
		t.Errorf("Loon took an unknown mode: %s", why)
	}
	// Surge 6 takes the client value as it is (encryption=)
	if l, _, why := surgeLine(enc, 0); why != "" || !strings.Contains(l, ", encryption=mlkem768x25519plus.native.0rtt."+gEncKey+", flow=xtls-rprx-vision,") {
		t.Errorf("surge: %q %s", l, why)
	}
	if o, _, why := singboxOutbound(enc); why != whyEncryption || o != nil {
		t.Errorf("sing-box emitted an encrypted VLESS node: %v %s", o, why)
	}
	xhttp := Endpoint{Name: "xhttp", Kind: KindVLESS, Host: "203.0.113.5", Port: 443, UUID: gUUID,
		Transport: TransportXHTTP, Path: "/x", XHTTPMode: "auto", Security: SecurityTLS, SNI: "proxy.example.com"}
	if why := WhyNot(FormatShadowrocket, xhttp); why != "" {
		t.Errorf("xhttp: %s", why)
	}
	if u, why = uri(xhttp, profileRocket); why != "" || !strings.Contains(u, "type=xhttp") {
		t.Errorf("xhttp link: %s %s", u, why)
	}
	up := xhttp
	up.Transport = TransportHTTPUpgrade
	if why := WhyNot(FormatShadowrocket, up); why != "" {
		t.Errorf("httpupgrade: %s", why)
	}
	// XHTTP is known only with VLESS: VMess over XHTTP stays out.
	vx := xhttp
	vx.Kind = KindVMess
	if why := WhyNot(FormatShadowrocket, vx); why != whyTransport {
		t.Errorf("VMess over XHTTP: %s", why)
	}
	xhttp.Security, xhttp.PublicKey, xhttp.ShortID = SecurityReality, gPBK, gSID
	if why := WhyNot(FormatShadowrocket, xhttp); why != whyTransport {
		t.Errorf("REALITY over XHTTP: %s", why)
	}
	hy := Endpoint{Name: "hy", Kind: KindHysteria2, Host: "203.0.113.5", Port: 443, Password: "pw",
		SNI: "www.bing.com", PinSHA256: gPin, CertPEM: gPEM}
	if why := WhyNot(FormatShadowrocket, hy); why != whyNoPin {
		t.Errorf("self-signed Hysteria2: %s", why)
	}
}

// TestAnyTLS: AnyTLS with a domain certificate goes to mihomo, Stash, Surge, sing-box, the
// Hiddify family, Shadowrocket (a link), Loon and Quantumult X; with a self-signed one only to the
// apps that pin it - mihomo (fingerprint), sing-box (the certificate itself), Surge, Loon and
// Quantumult X (server-cert-fingerprint-sha256 / tls-cert-sha256). Nothing ever turns certificate
// checks off.
func TestAnyTLS(t *testing.T) {
	domain := Endpoint{Name: "Tokyo · AnyTLS", Kind: KindAnyTLS, Host: "203.0.113.5", Port: 32001,
		Password: "Pa55-word_very-secret1", SNI: "proxy.example.com", Fingerprint: "chrome"}
	self := domain
	self.SNI, self.PinSHA256, self.CertPEM = "www.bing.com", strings.Repeat("ab", 32), "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"
	want := map[bool]map[string]bool{
		false: {"mihomo": true, "stash": true, "surge": true, "singbox": true, "hiddify": true, "shadowrocket": true, "loon": true, "quanx": true},
		true:  {"mihomo": true, "surge": true, "singbox": true, "loon": true, "quanx": true},
	}
	for _, e := range []Endpoint{domain, self} {
		for _, s := range Support(e) {
			if s.OK != want[e.selfSigned()][s.App] {
				t.Errorf("self-signed %v in %s: ok %v (%s)", e.selfSigned(), s.App, s.OK, s.Why)
			}
			if !s.OK && s.Why == "" {
				t.Errorf("%s: no reason", s.App)
			}
		}
	}
	m, _ := clashProxy(self, false)
	if y := yamlOf(t, m); !strings.Contains(y, "type: anytls") || !strings.Contains(y, "password: Pa55-word_very-secret1") ||
		!strings.Contains(y, "sni: www.bing.com") || !strings.Contains(y, "fingerprint: "+self.PinSHA256) ||
		!strings.Contains(y, "client-fingerprint: chrome") || strings.Contains(y, "skip-cert-verify") {
		t.Errorf("mihomo: %s", y)
	}
	m, _ = clashProxy(domain, true)
	if y := yamlOf(t, m); !strings.Contains(y, "type: anytls") || !strings.Contains(y, "sni: proxy.example.com") || strings.Contains(y, "fingerprint") {
		t.Errorf("Stash: %s", y)
	}
	if l, _, why := surgeLine(self, 0); why != "" || l != "Tokyo · AnyTLS = anytls, 203.0.113.5, 32001, password=Pa55-word_very-secret1, sni=www.bing.com, server-cert-fingerprint-sha256="+self.PinSHA256 {
		t.Errorf("Surge: %q %s", l, why)
	}
	o, _, why := singboxOutbound(self)
	var sb struct {
		Type, Password string
		TLS            map[string]any
	}
	b, _ := json.Marshal(o)
	if why != "" || json.Unmarshal(b, &sb) != nil || sb.Type != "anytls" || sb.Password != self.Password ||
		sb.TLS["certificate"] != strings.TrimSpace(self.CertPEM) || sb.TLS["server_name"] != "www.bing.com" || sb.TLS["insecure"] != nil {
		t.Errorf("sing-box: %s %s", b, why)
	}
	if u := URI(domain); u != "anytls://Pa55-word_very-secret1@203.0.113.5:32001/?fp=chrome&sni=proxy.example.com#Tokyo%20%C2%B7%20AnyTLS" {
		t.Errorf("link: %s", u)
	}
	if u := URI(self); u != "" {
		t.Errorf("a link for a self-signed certificate: %s", u)
	}
	if u, why := uri(domain, profileRocket); why != "" || u != URI(domain) {
		t.Errorf("Shadowrocket AnyTLS: %s %s", u, why)
	}
	if u, why := uri(self, profileRocket); u != "" || why != whyNoPinAnyTLS {
		t.Errorf("Shadowrocket self-signed AnyTLS: %q %s", u, why)
	}
	pin := strings.Repeat("ab", 32)
	if l, why := loonLine(domain); why != "" || l != `Tokyo · AnyTLS=AnyTLS,203.0.113.5,32001,"Pa55-word_very-secret1",sni=proxy.example.com,tls-profile=chrome,udp=true` || strings.Contains(l, "skip-cert-verify") {
		t.Errorf("Loon AnyTLS: %q %s", l, why)
	}
	if l, why := loonLine(self); why != "" || !strings.Contains(l, "tls-cert-sha256="+pin) || strings.Contains(l, "skip-cert-verify") {
		t.Errorf("Loon pinned AnyTLS: %q %s", l, why)
	}
	// Quantumult X: its certificate check is off unless written, so it is always written
	if l, why := quanxLine(domain); why != "" || l != "anytls=203.0.113.5:32001, password=Pa55-word_very-secret1, over-tls=true, tls-host=proxy.example.com, tls-verification=true, udp-relay=true, tag=Tokyo · AnyTLS" {
		t.Errorf("Quantumult X AnyTLS: %q %s", l, why)
	}
	if l, why := quanxLine(self); why != "" || !strings.Contains(l, ", tls-verification=true, tls-cert-sha256="+pin+",") {
		t.Errorf("Quantumult X pinned AnyTLS: %q %s", l, why)
	}
	if _, err := XrayOutbound(domain, "t"); err == nil {
		t.Error("Xray cannot reach an AnyTLS server")
	}
}

// TestSingBoxVersions: Snell came with sing-box 1.14 - an older app refuses a whole profile with it,
// so it goes only to apps that say they have 1.14 or later (the official apps put their sing-box
// version in their User-Agent); AnyTLS (1.12) goes to every app the format serves.
func TestSingBoxVersions(t *testing.T) {
	for ua, want := range map[string]string{
		"SFA (sing-box 1.12.4; language en_US)": "1.12.4", "SFI (sing-box 1.14.3; language zh-Hans_CN)": "1.14.3",
		"SFM (sing-box 1.13.0-beta.2; language en)": "1.13.0", "sing-box/1.14.0": "1.14.0", "Mozilla/5.0": "", "clash-verge/v2.2": "",
	} {
		if got := SingBoxOf(ua); got != want {
			t.Errorf("%q: %q", ua, got)
		}
	}
	snell := Endpoint{Name: "Snell", Kind: KindSnell, Host: "203.0.113.5", Port: 31001, Password: "psk-very-secret-12345"}
	anytls := Endpoint{Name: "AnyTLS", Kind: KindAnyTLS, Host: "203.0.113.5", Port: 32001, Password: "Pa55-word_very-secret1", SNI: "proxy.example.com"}
	for v, has := range map[string]bool{"": false, "1.12.4": false, "1.13.9": false, "1.14.0": true, "1.14.3": true, "2.0": true} {
		body, skipped := SingBox([]Endpoint{snell, anytls}, Info{SingBox: v})
		if strings.Contains(string(body), `"type": "snell"`) != has {
			t.Errorf("sing-box %q: Snell given %v", v, !has)
		}
		if !strings.Contains(string(body), `"type": "anytls"`) {
			t.Errorf("sing-box %q: AnyTLS left out", v)
		}
		if !has && (len(skipped) != 1 || !strings.Contains(skipped[0], "1.14")) {
			t.Errorf("sing-box %q: %v", v, skipped)
		}
	}
}
