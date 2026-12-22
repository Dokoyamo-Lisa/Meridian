package subgen

import (
	"net/url"
	"strings"
	"testing"
)

// TestRocketOffers goes through what Shadowrocket is offered and what it is not, and why.
func TestRocketOffers(t *testing.T) {
	const enc = "mlkem768x25519plus.random.1rtt."
	for _, c := range []struct {
		label, kind, transport, security, encryption string
		pinned                                       bool
		why, holds                                   string
	}{
		{label: "encrypted over REALITY", kind: KindVLESS, transport: TransportRaw, security: SecurityReality, encryption: enc + gEncKey, holds: "encryption=" + enc + gEncKey},
		{label: "encrypted without TLS", kind: KindVLESS, transport: TransportWS, encryption: enc + gEncKey, holds: "security=none"},
		{label: "VLESS XHTTP", kind: KindVLESS, transport: TransportXHTTP, security: SecurityTLS, holds: "type=xhttp"},
		{label: "VLESS HTTPUpgrade", kind: KindVLESS, transport: TransportHTTPUpgrade, security: SecurityTLS, holds: "type=httpupgrade"},
		{label: "Trojan gRPC", kind: KindTrojan, transport: TransportGRPC, security: SecurityTLS, holds: "type=grpc"},
		{label: "VMess XHTTP", kind: KindVMess, transport: TransportXHTTP, security: SecurityTLS, why: whyTransport},
		{label: "Trojan XHTTP", kind: KindTrojan, transport: TransportXHTTP, security: SecurityTLS, why: whyTransport},
		{label: "REALITY over XHTTP", kind: KindVLESS, transport: TransportXHTTP, security: SecurityReality, why: whyTransport},
		{label: "REALITY over gRPC", kind: KindVLESS, transport: TransportGRPC, security: SecurityReality, why: whyTransport},
		{label: "Trojan REALITY", kind: KindTrojan, transport: TransportRaw, security: SecurityReality, why: whyTrojanReality},
		{label: "AnyTLS", kind: KindAnyTLS, security: SecurityTLS, holds: "anytls://"},
		{label: "AnyTLS self-signed", kind: KindAnyTLS, security: SecurityTLS, pinned: true, why: whyNoPinAnyTLS},
		{label: "Hysteria2 self-signed", kind: KindHysteria2, pinned: true, why: whyNoPin},
	} {
		e := Endpoint{Name: c.label, Kind: c.kind, Host: "198.51.100.7", Port: 8443, UUID: gUUID, Password: "a-password", Transport: c.transport,
			Security: c.security, Encryption: c.encryption, SNI: "node.example.net", PublicKey: gPBK, ShortID: gSID}
		if c.pinned {
			e.PinSHA256, e.CertPEM = gPin, gPEM
		}
		if why := WhyNot(FormatShadowrocket, e); why != c.why {
			t.Errorf("%s: %q, want %q", c.label, why, c.why)
		}
		if list, _ := URIList([]Endpoint{e}, profileRocket); (list != "") != (c.why == "") || !strings.Contains(list, c.holds) {
			t.Errorf("%s: list %q lacks %q", c.label, list, c.holds)
		}
	}
}

// TestMieruLink writes links and reads them back, names and hosts that need escaping included.
func TestMieruLink(t *testing.T) {
	for _, c := range []struct{ host, transport, name, start, protocol string }{
		{"198.51.100.7", "", "Osaka", "mierus://ann:s3cret@198.51.100.7?mtu=1400&", "TCP"},
		{"2001:db8::7", "udp", "a+b & c", "mierus://ann:s3cret@[2001:db8::7]?mtu=1400&", "UDP"},
		{"node.example.net", "tcp", "大阪 #1", "mierus://ann:s3cret@node.example.net?mtu=1400&", "TCP"},
	} {
		link, why := uri(Endpoint{Name: c.name, Kind: KindMieru, Host: c.host, Port: 2999, Username: "ann", Password: "s3cret", Transport: c.transport}, profileRocket)
		if why != "" || !strings.HasPrefix(link, c.start) || strings.ContainsAny(link, " +#") {
			t.Errorf("%s: %q %s", c.name, link, why)
			continue
		}
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		if q := u.Query(); q.Get("port") != "2999" || q.Get("protocol") != c.protocol || q.Get("profile") != c.name || q.Get("multiplexing") != mieruMultiplex {
			t.Errorf("%s: read back as %v", c.name, q)
		}
	}
	for _, p := range []linkProfile{profileFull, profileSingBox} {
		if link, why := uri(Endpoint{Kind: KindMieru, Host: "198.51.100.7", Port: 2999}, p); link != "" || why != whyProtocol {
			t.Errorf("profile %d has a mieru link: %q %s", p, link, why)
		}
	}
}

// TestLoonAnyTLS: the whole line, with a certificate anybody can check and with a pinned one.
func TestLoonAnyTLS(t *testing.T) {
	e := Endpoint{Name: "Osaka", Kind: KindAnyTLS, Host: "node.example.net", Port: 8443, Password: "a-password", SNI: "node.example.net", Fingerprint: "ios"}
	const start = `Osaka=AnyTLS,node.example.net,8443,"a-password",sni=node.example.net`
	if line, why := loonLine(e); why != "" || line != start+",tls-profile=safari-ios18,udp=true" {
		t.Errorf("%q %s", line, why)
	}
	e.Fingerprint, e.PinSHA256, e.CertPEM = "firefox", gPin, gPEM
	if line, why := loonLine(e); why != "" || line != start+",tls-cert-sha256="+gPin+",udp=true" {
		t.Errorf("pinned: %q %s", line, why)
	}
}

// TestEncryptedVLESS: Loon has fields of its own for VLESS Encryption, Surge takes the client value as
// it is, and the apps without a field for it are not given the server.
func TestEncryptedVLESS(t *testing.T) {
	e := Endpoint{Name: "Osaka", Kind: KindVLESS, Host: "198.51.100.7", Port: 443, UUID: gUUID, Flow: "xtls-rprx-vision",
		Transport: TransportRaw, Security: SecurityReality, SNI: "www.example.com", PublicKey: gPBK, ShortID: gSID,
		Encryption: "mlkem768x25519plus.native.0rtt." + gEncKey}
	if line, why := loonLine(e); why != "" || !strings.Contains(line, ",flow=xtls-rprx-vision,") ||
		!strings.Contains(line, `,encryption-mode=native,encryption-rtt=0rtt,encryption-public-keys="`+gEncKey+`"`) {
		t.Errorf("Loon: %q %s", line, why)
	}
	if line, _, why := surgeLine(e, 0); why != "" || !strings.Contains(line, ", encryption="+e.Encryption+", flow=xtls-rprx-vision,") {
		t.Errorf("Surge: %q %s", line, why)
	}
	for _, f := range []string{FormatQuanX, FormatHiddify, FormatSingBox} {
		if why := WhyNot(f, e); why != whyEncryption {
			t.Errorf("%s: %q", f, why)
		}
	}
	e.Encryption = strings.Replace(e.Encryption, "native", "weird", 1)
	if _, why := loonLine(e); why != whyEncryption {
		t.Errorf("Loon took a mode it does not have: %q", why)
	}
}
