package subgen

import (
	"strings"
	"testing"
)

// The app updates of December 2026 (Rosélune 1.7.2), each checked against the app's own manual:
// Surge 6 (VLESS, HTTPUpgrade, Hysteria2 Salamander), Loon 3.5.4 (gRPC, REALITY over gRPC and
// XHTTP) and Quantumult X 1.9 (Hysteria2, AnyTLS and mieru).

func vlessEP(tr, sec string) Endpoint {
	e := Endpoint{Name: "Lab · VLESS", Kind: KindVLESS, Host: "203.0.113.5", Port: 443, UUID: gUUID, Transport: tr,
		Path: "/p", ServiceName: "svc", XHTTPMode: "auto", Security: sec}
	switch sec {
	case SecurityTLS:
		e.SNI, e.ALPN, e.Fingerprint = "proxy.example.com", []string{"h2", "http/1.1"}, "chrome"
	case SecurityReality:
		e.SNI, e.PublicKey, e.ShortID, e.Fingerprint = "www.apple.com", gPBK, gSID, "chrome"
	}
	return e
}

// TestSurgeVLESS: Surge iOS 6.0 and Mac 6.12 read VLESS (manual, Policies › VLESS) with TLS by
// tls=true, REALITY by reality-public-key over raw TCP, gRPC and XHTTP, the Vision flow over raw TCP
// or, with VLESS Encryption, over WebSocket, HTTPUpgrade and XHTTP, and gRPC only with TLS or REALITY.
func TestSurgeVLESS(t *testing.T) {
	line := func(e Endpoint) string {
		t.Helper()
		l, sec, why := surgeLine(e, 0)
		if why != "" || sec != "" {
			t.Fatalf("%s %s: %q", e.transport(), e.Security, why)
		}
		return l
	}
	r := vlessEP(TransportRaw, SecurityReality)
	r.Flow = "xtls-rprx-vision"
	if l := line(r); l != "Lab · VLESS = vless, 203.0.113.5, 443, username="+gUUID+", flow=xtls-rprx-vision, sni=www.apple.com, reality-public-key="+gPBK+", reality-short-id="+gSID {
		t.Errorf("REALITY Vision: %s", l)
	}
	if l := line(vlessEP(TransportGRPC, SecurityReality)); !strings.HasSuffix(l, ", reality-short-id="+gSID+", grpc=true, grpc-service-name=svc") {
		t.Errorf("REALITY gRPC: %s", l)
	}
	x := vlessEP(TransportXHTTP, SecurityTLS)
	x.HostHeader, x.PinSHA256, x.CertPEM = "cdn.example.com", gPin, gPEM
	if l := line(x); !strings.HasSuffix(l, ", tls=true, sni=proxy.example.com, server-cert-fingerprint-sha256="+gPin+
		", xhttp=true, xhttp-path=/p, xhttp-host=cdn.example.com, xhttp-mode=auto") {
		t.Errorf("XHTTP TLS pinned: %s", l)
	}
	up := vlessEP(TransportHTTPUpgrade, SecurityTLS)
	up.HostHeader = "cdn.example.com"
	if l := line(up); !strings.HasSuffix(l, ", tls=true, sni=proxy.example.com, ws=true, ws-http-upgrade=true, ws-path=/p, ws-headers=Host:cdn.example.com") {
		t.Errorf("HTTPUpgrade: %s", l)
	}
	enc := vlessEP(TransportWS, SecurityNone)
	enc.Encryption, enc.Flow = "mlkem768x25519plus.xorpub.0rtt."+gEncKey, "xtls-rprx-vision"
	if l := line(enc); !strings.HasSuffix(l, ", encryption=mlkem768x25519plus.xorpub.0rtt."+gEncKey+", flow=xtls-rprx-vision, ws=true, ws-path=/p") ||
		strings.Contains(l, "tls=") {
		t.Errorf("WebSocket with VLESS Encryption: %s", l)
	}
	// what Surge's VLESS page does not allow
	for _, c := range []struct {
		e   Endpoint
		why string
	}{
		{vlessEP(TransportGRPC, SecurityNone), whyGRPCNoTLS},
		{func() Endpoint {
			e := vlessEP(TransportGRPC, SecurityTLS)
			e.Flow = "xtls-rprx-vision"
			e.Encryption = enc.Encryption
			return e
		}(), whyVisionGRPC},
		{func() Endpoint { e := vlessEP(TransportWS, SecurityTLS); e.Flow = "xtls-rprx-vision"; return e }(), whyTransport},
		{vlessEP(TransportWS, SecurityReality), whyTransport},
		{func() Endpoint { e := vlessEP(TransportRaw, SecurityTLS); e.Encryption = "something.else"; return e }(), whyEncryption},
	} {
		if _, _, why := surgeLine(c.e, 0); why != c.why {
			t.Errorf("%s %s flow=%q: %q, want %q", c.e.transport(), c.e.Security, c.e.Flow, why, c.why)
		}
	}
	// VMess and Trojan: HTTPUpgrade (6.0), still no REALITY, gRPC or XHTTP
	vm := Endpoint{Name: "vm", Kind: KindVMess, Host: "203.0.113.5", Port: 80, UUID: gUUID, Transport: TransportHTTPUpgrade, Path: "/up"}
	if l, _, why := surgeLine(vm, 0); why != "" || !strings.HasSuffix(l, ", vmess-aead=true, ws=true, ws-http-upgrade=true, ws-path=/up") {
		t.Errorf("VMess HTTPUpgrade: %q %s", l, why)
	}
	tj := Endpoint{Name: "tj", Kind: KindTrojan, Host: "203.0.113.5", Port: 443, Password: "pw", Transport: TransportRaw,
		Security: SecurityReality, SNI: "www.apple.com", PublicKey: gPBK, ShortID: gSID}
	if _, _, why := surgeLine(tj, 0); why != whyTrojanReality {
		t.Errorf("Trojan REALITY: %s", why)
	}
	tj.Security, tj.Transport = SecurityTLS, TransportGRPC
	if _, _, why := surgeLine(tj, 0); why != whyTransport {
		t.Errorf("Trojan gRPC: %s", why)
	}
}

// TestSurgeHysteria2Salamander: Surge iOS 5.17 and Mac 6.4.3 take Salamander (salamander-password);
// other obfuscation stays out.
func TestSurgeHysteria2Salamander(t *testing.T) {
	hy := Endpoint{Name: "hy", Kind: KindHysteria2, Host: "203.0.113.5", Port: 443, Password: "pw", SNI: "hy.example.com",
		Obfs: "salamander", ObfsPassword: "obfs-pass"}
	if l, _, why := surgeLine(hy, 0); why != "" || l != "hy = hysteria2, 203.0.113.5, 443, password=pw, sni=hy.example.com, salamander-password=obfs-pass" {
		t.Errorf("Salamander: %q %s", l, why)
	}
	hy.Obfs = "gecko"
	if _, _, why := surgeLine(hy, 0); why != whyObfs {
		t.Errorf("unknown obfuscation: %s", why)
	}
	body, _ := Surge(nil, Info{Title: "t"}, "")
	if strings.Contains(string(body), "loglevel") {
		t.Errorf("Surge 6.1 drops loglevel from profiles:\n%s", body)
	}
}

// TestLoonGRPCAndReality: Loon 3.5.4 reads gRPC for VLESS, VMess and Trojan (TLS, REALITY or plain
// HTTP/2), and REALITY over raw TCP, gRPC and XHTTP - not over WebSocket. gRPC carries no alpn.
func TestLoonGRPCAndReality(t *testing.T) {
	g := vlessEP(TransportGRPC, SecurityReality)
	if l, why := loonLine(g); why != "" || l != `Lab · VLESS=VLESS,203.0.113.5,443,"`+gUUID+`",transport=grpc,grpc-service-name="svc",over-tls=true,public-key="`+gPBK+`",short-id=`+gSID+`,sni=www.apple.com,tls-profile=chrome,udp=true` {
		t.Errorf("VLESS gRPC REALITY: %q %s", l, why)
	}
	vm := Endpoint{Name: "vm", Kind: KindVMess, Host: "203.0.113.5", Port: 8080, UUID: gUUID, Transport: TransportGRPC, ServiceName: "vmess-grpc"}
	if l, why := loonLine(vm); why != "" || !strings.Contains(l, `,transport=grpc,grpc-service-name="vmess-grpc",alterId=0,over-tls=false,udp=true`) {
		t.Errorf("VMess gRPC h2c: %q %s", l, why)
	}
	tj := Endpoint{Name: "tj", Kind: KindTrojan, Host: "203.0.113.5", Port: 443, Password: "pw", Transport: TransportGRPC, ServiceName: "svc",
		Security: SecurityTLS, SNI: "proxy.example.com", ALPN: []string{"h2"}, PinSHA256: gPin}
	if l, why := loonLine(tj); why != "" || strings.Contains(l, "alpn") || !strings.Contains(l, `,transport=grpc,grpc-service-name="svc",over-tls=true,sni=proxy.example.com,tls-cert-sha256=`+gPin) {
		t.Errorf("Trojan gRPC pinned: %q %s", l, why)
	}
	tj.Transport, tj.Security, tj.SNI, tj.PublicKey, tj.ShortID, tj.PinSHA256 = TransportXHTTP, SecurityReality, "www.apple.com", gPBK, gSID, ""
	if l, why := loonLine(tj); why != "" || !strings.Contains(l, `,transport=xhttp,path="/",over-tls=true,public-key="`+gPBK+`"`) {
		t.Errorf("Trojan XHTTP REALITY: %q %s", l, why)
	}
	// Trojan over raw TCP keeps TLS implied, as the manual's examples write it
	tj.Transport = TransportRaw
	if l, _ := loonLine(tj); strings.Contains(l, "over-tls") {
		t.Errorf("Trojan raw REALITY: %s", l)
	}
	ws := vlessEP(TransportWS, SecurityReality)
	if _, why := loonLine(ws); why != whyTransport {
		t.Errorf("REALITY over WebSocket: %s", why)
	}
}

// TestQuantumultXNewProtocols: Quantumult X 1.9 reads Hysteria2 and mieru, 1.7 AnyTLS (sample.conf).
// Its certificate check is off unless tls-verification=true is written, so every line that uses TLS
// says it - a self-signed certificate is pinned on top, never accepted unchecked.
func TestQuantumultXNewProtocols(t *testing.T) {
	hy := Endpoint{Name: "hy", Kind: KindHysteria2, Host: "2001:db8::5", Port: 443, Password: "pw", SNI: "hy.example.com",
		Obfs: "salamander", ObfsPassword: "obfs-pass", HopPorts: "20000-30000", DownMbps: 100, UpMbps: 20}
	if l, why := quanxLine(hy); why != "" || l != "hysteria2=[2001:db8::5]:443, password=pw, tls-host=hy.example.com, tls-verification=true, "+
		"salamander-password=obfs-pass, port-hopping=20000-30000, download-bandwidth=100, udp-relay=true, tag=hy" {
		t.Errorf("Hysteria2: %q %s", l, why)
	}
	hy.PinSHA256, hy.CertPEM = gPin, gPEM
	if l, _ := quanxLine(hy); !strings.Contains(l, ", tls-verification=true, tls-cert-sha256="+gPin+",") {
		t.Errorf("pinned Hysteria2: %s", l)
	}
	hy.Obfs = "gecko"
	if _, why := quanxLine(hy); why != whyObfs {
		t.Errorf("unknown obfuscation: %s", why)
	}
	// every line of every protocol it takes: TLS means tls-verification=true; REALITY has its own check
	for _, e := range append(matrix(), goldenEndpoints()...) {
		l, why := quanxLine(e)
		if why != "" {
			continue
		}
		usesTLS := (e.tls() && !e.reality()) || e.Kind == KindHysteria2 || e.Kind == KindAnyTLS
		if usesTLS && !strings.Contains(l, ", tls-verification=true") {
			t.Errorf("no certificate check: %s", l)
		}
		if e.selfSigned() && !strings.Contains(l, "tls-cert-sha256="+e.PinSHA256) {
			t.Errorf("self-signed but not pinned: %s", l)
		}
		if strings.Contains(l, "tls-verification=false") {
			t.Errorf("certificate check off: %s", l)
		}
	}
}
