package subgen

import (
	"fmt"
	"strings"
	"unicode"
)

// oneLine removes everything that could end a line or a comment in a line-based config.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return ' '
		}
		return r
	}, s)), " ")
}

// lineSafe makes a name safe for the Surge / Quantumult X / Loon line formats: one line, none of
// their separators. Only for names - it changes the text.
func lineSafe(s string) string {
	return strings.TrimSpace(strings.NewReplacer(",", " ", "=", "-", "\"", "'", "(", "[", ")", "]").Replace(oneLine(s)))
}

// surgeName makes a proxy name safe for Surge's line format.
func surgeName(n string) string { return lineSafe(n) }

// lineFieldsWhy says why an endpoint's values cannot go into a line format (Surge, Quantumult X,
// Loon). Values are written as they are - "=" is fine (Shadowsocks 2022 keys end in "=", paths
// such as /ws?ed=2048 have one): options are split at their first "=". A comma, a double quote or a
// line break would end the option, the quoted value or the line, so such a protocol is left out
// rather than changed.
func lineFieldsWhy(e Endpoint) string {
	vals := []string{e.Host, e.SNI, e.HostHeader, e.Path, e.Username, e.Password, e.UUID, e.Method, e.Flow,
		e.PublicKey, e.ShortID, e.ObfsPassword, e.Fingerprint, e.ServiceName, e.XHTTPMode, e.Encryption, e.HopPorts}
	vals = append(vals, e.ALPN...)
	if e.WG != nil {
		vals = append(vals, e.WG.PrivateKey, e.WG.PeerPublicKey, e.WG.PresharedKey, e.WG.Address4, e.WG.Address6)
		vals = append(vals, e.WG.DNS...)
		vals = append(vals, e.WG.AllowedIPs...)
	}
	for _, v := range vals {
		if strings.ContainsAny(v, ",\"") || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return whyLineChars
		}
	}
	return ""
}

// surgeTLS returns the TLS options of a Surge VMess / Trojan line, or a reason it cannot be expressed.
// REALITY is VLESS's alone in Surge (surgeVLESS).
func surgeTLS(e Endpoint) (string, string) {
	switch e.Security {
	case SecurityReality:
		if e.Kind == KindTrojan {
			return "", whyTrojanReality
		}
		return "", whyReality
	case SecurityTLS:
		return ", tls=true" + surgeCert(e), ""
	}
	return "", ""
}

// surgeCert is the server name and, for a self-signed certificate, its pin: Surge's shared TLS options.
func surgeCert(e Endpoint) string {
	s := ", sni=" + e.SNI
	if e.pinned() {
		s += ", server-cert-fingerprint-sha256=" + e.PinSHA256
	}
	return s
}

// surgeWS returns the WebSocket and HTTPUpgrade options of a Surge line (HTTPUpgrade is
// ws-http-upgrade on top of ws=true: iOS 6.0.0 and Mac 6.12.0 and later), "" for raw TCP, or a reason
// the transport is unsupported.
func surgeWS(e Endpoint) (string, string) {
	switch e.transport() {
	case TransportRaw:
		return "", ""
	case TransportWS, TransportHTTPUpgrade:
		s := ", ws=true"
		if e.transport() == TransportHTTPUpgrade {
			s += ", ws-http-upgrade=true"
		}
		s += ", ws-path=" + nz(e.Path, "/")
		if e.HostHeader != "" {
			s += ", ws-headers=Host:" + e.HostHeader // Header:Value pairs, as the manual writes them
		}
		return s, ""
	}
	return "", whyTransport
}

// surgeVLESS renders a VLESS line (Surge iOS 6.0.0 and Mac 6.12.0 and later), as the manual's VLESS
// page writes it: TLS by tls=true, REALITY by reality-public-key (over raw TCP, gRPC or XHTTP), the
// Vision flow over raw TCP with TLS or REALITY or, with VLESS Encryption, over WebSocket, HTTPUpgrade
// and XHTTP - never over gRPC. gRPC needs TLS or REALITY. UDP needs no option (XUDP).
func surgeVLESS(e Endpoint, name string) (string, string) {
	tr := e.transport()
	if e.Flow != "" {
		if e.Flow != "xtls-rprx-vision" {
			return "", whyProtocol
		}
		if tr == TransportGRPC {
			return "", whyVisionGRPC
		}
		if !e.encrypted() && (tr != TransportRaw || (!e.tls() && !e.reality())) {
			return "", whyTransport
		}
	}
	if e.reality() && tr != TransportRaw && tr != TransportGRPC && tr != TransportXHTTP {
		return "", whyTransport
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s = vless, %s, %d, username=%s", name, e.Host, e.Port, e.UUID)
	if e.encrypted() {
		if !strings.HasPrefix(e.Encryption, "mlkem768x25519plus.") {
			return "", whyEncryption
		}
		b.WriteString(", encryption=" + e.Encryption) // the client value as Xray writes it
	}
	if e.Flow != "" {
		b.WriteString(", flow=" + e.Flow)
	}
	switch e.Security {
	case SecurityReality:
		fmt.Fprintf(&b, ", sni=%s, reality-public-key=%s", e.SNI, e.PublicKey)
		if e.ShortID != "" {
			b.WriteString(", reality-short-id=" + e.ShortID)
		}
	case SecurityTLS:
		b.WriteString(", tls=true" + surgeCert(e))
	}
	switch tr {
	case TransportGRPC:
		if !e.tls() && !e.reality() {
			return "", whyGRPCNoTLS
		}
		b.WriteString(", grpc=true, grpc-service-name=" + e.ServiceName)
	case TransportXHTTP:
		b.WriteString(", xhttp=true, xhttp-path=" + nz(e.Path, "/"))
		if e.HostHeader != "" {
			b.WriteString(", xhttp-host=" + e.HostHeader)
		}
		if e.XHTTPMode != "" {
			b.WriteString(", xhttp-mode=" + e.XHTTPMode)
		}
	default:
		ws, why := surgeWS(e)
		if why != "" {
			return "", why
		}
		b.WriteString(ws)
	}
	return b.String(), ""
}

// surgeLine renders one endpoint as a Surge [Proxy] line (plus a [WireGuard] section), or says why
// Surge cannot use it.
func surgeLine(e Endpoint, i int) (line, section, why string) {
	name := surgeName(e.Name)
	if why := lineFieldsWhy(e); why != "" {
		return "", "", why
	}
	switch e.Kind {
	case KindVLESS:
		line, why := surgeVLESS(e, name)
		return line, "", why
	case KindVMess, KindTrojan:
		ws, why := surgeWS(e)
		if why != "" {
			return "", "", why
		}
		tls, why := surgeTLS(e)
		if why != "" {
			return "", "", why
		}
		if e.Kind == KindVMess {
			return fmt.Sprintf("%s = vmess, %s, %d, username=%s, vmess-aead=true%s%s", name, e.Host, e.Port, e.UUID, tls, ws), "", ""
		}
		// Trojan always runs over TLS; Surge implies it
		return fmt.Sprintf("%s = trojan, %s, %d, password=%s%s%s", name, e.Host, e.Port, e.Password,
			strings.Replace(tls, ", tls=true", "", 1), ws), "", ""
	case KindSnell:
		return fmt.Sprintf("%s = snell, %s, %d, psk=%s, version=%d", name, e.Host, e.Port, e.Password, nzInt(e.Version, SnellVersion)), "", ""
	case KindAnyTLS: // Surge iOS 5.17.0 and Mac 6.4.3 and later; it takes Surge's shared TLS options
		line = fmt.Sprintf("%s = anytls, %s, %d, password=%s, sni=%s", name, e.Host, e.Port, e.Password, e.SNI)
		if e.selfSigned() {
			line += ", server-cert-fingerprint-sha256=" + e.PinSHA256
		}
		return line, "", ""
	case KindHysteria2:
		line = fmt.Sprintf("%s = hysteria2, %s, %d, password=%s, sni=%s", name, e.Host, e.Port, e.Password, e.SNI)
		if e.PinSHA256 != "" {
			line += ", server-cert-fingerprint-sha256=" + e.PinSHA256
		}
		switch e.Obfs { // Salamander: Surge iOS 5.17.0 and Mac 6.4.3 and later
		case "":
		case "salamander":
			line += ", salamander-password=" + e.ObfsPassword
		default:
			return "", "", whyObfs
		}
		if e.DownMbps > 0 {
			line += fmt.Sprintf(", download-bandwidth=%d", e.DownMbps)
		}
		if from, to, ok := e.hop(); ok { // Surge rotates among these instead of the main port
			line += ", port-hopping=" + from + "-" + to
		}
		return line, "", ""
	case KindShadowsocks:
		return fmt.Sprintf("%s = ss, %s, %d, encrypt-method=%s, password=%s, udp-relay=true", name, e.Host, e.Port,
			e.Method, e.Password), "", ""
	case KindSOCKS:
		return fmt.Sprintf("%s = socks5, %s, %d, %s, %s, udp-relay=true", name, e.Host, e.Port, e.Username, e.Password), "", ""
	case KindHTTP:
		if e.tls() {
			line = fmt.Sprintf("%s = https, %s, %d, %s, %s, sni=%s", name, e.Host, e.Port, e.Username, e.Password, e.SNI)
			if e.pinned() {
				line += ", server-cert-fingerprint-sha256=" + e.PinSHA256
			}
			return line, "", ""
		}
		return fmt.Sprintf("%s = http, %s, %d, %s, %s", name, e.Host, e.Port, e.Username, e.Password), "", ""
	case KindWireGuard:
		if e.WG == nil {
			return "", "", whyProtocol
		}
		sec := fmt.Sprintf("WG%d", i+1)
		line = fmt.Sprintf("%s = wireguard, section-name=%s", name, sec)
		var b strings.Builder
		fmt.Fprintf(&b, "[WireGuard %s]\nprivate-key = %s\nself-ip = %s\n", sec, e.WG.PrivateKey, e.WG.Address4)
		if e.WG.Address6 != "" {
			fmt.Fprintf(&b, "self-ip-v6 = %s\n", e.WG.Address6)
		}
		if len(e.WG.DNS) > 0 {
			fmt.Fprintf(&b, "dns-server = %s\n", strings.Join(e.WG.DNS, ", "))
		}
		fmt.Fprintf(&b, "mtu = %d\n", min(e.WG.MTU, 1420)) // Surge takes 576 to 1420
		peer := fmt.Sprintf("public-key = %s, allowed-ips = \"%s\", endpoint = %s",
			e.WG.PeerPublicKey, strings.Join(e.WG.routes(), ", "), hostPort(e.Host, e.Port))
		if e.WG.Keepalive > 0 {
			peer += fmt.Sprintf(", keepalive = %d", e.WG.Keepalive)
		}
		if e.WG.PresharedKey != "" {
			peer += ", preshared-key = " + e.WG.PresharedKey
		}
		fmt.Fprintf(&b, "peer = (%s)\n", peer)
		return line, b.String(), ""
	}
	return "", "", whyProtocol
}

// Surge renders a managed Surge profile.
func Surge(eps []Endpoint, info Info, subURL string) ([]byte, []string) {
	var proxies, wgSections, names, skipped []string
	for i, e := range eps {
		line, section, why := surgeLine(e, i)
		if why != "" {
			skipped = append(skipped, skipOf(e, why))
			continue
		}
		proxies = append(proxies, line)
		names = append(names, surgeName(e.Name))
		if section != "" {
			wgSections = append(wgSections, section)
		}
	}

	var b strings.Builder
	if subURL != "" {
		fmt.Fprintf(&b, "#!MANAGED-CONFIG %s interval=43200 strict=false\n\n", subURL)
	}
	fmt.Fprintf(&b, "# %s - generated by Rosélune.\n\n", oneLine(info.Title))
	// no loglevel: Surge iOS 6.1 ignores it and drops it from the profile
	b.WriteString("[General]\nipv6 = true\n")
	b.WriteString("skip-proxy = 127.0.0.1, 192.168.0.0/16, 10.0.0.0/8, 172.16.0.0/12, 100.64.0.0/10, 169.254.0.0/16, localhost, *.local\n")
	b.WriteString("dns-server = 1.1.1.1, 8.8.8.8\n")
	b.WriteString("internet-test-url = https://www.gstatic.com/generate_204\nproxy-test-url = https://www.gstatic.com/generate_204\n\n")
	b.WriteString("[Proxy]\n")
	for _, p := range proxies {
		b.WriteString(p + "\n")
	}
	b.WriteString("\n[Proxy Group]\n")
	if len(names) > 0 {
		fmt.Fprintf(&b, "%s = select, %s, %s, DIRECT\n", groupProxy, groupAuto, strings.Join(names, ", "))
		// the test URL is proxy-test-url above: Surge ignores a group's own url= now
		fmt.Fprintf(&b, "%s = url-test, %s, interval=600, tolerance=50\n", groupAuto, strings.Join(names, ", "))
	} else {
		// nothing this app can use: refuse traffic rather than send it out unprotected
		fmt.Fprintf(&b, "%s = select, REJECT\n", groupProxy)
	}
	b.WriteString("\n[Rule]\n")
	for _, c := range privateCIDRs {
		if v6(c) == "" {
			fmt.Fprintf(&b, "IP-CIDR,%s,DIRECT,no-resolve\n", c)
		} else {
			fmt.Fprintf(&b, "IP-CIDR6,%s,DIRECT,no-resolve\n", c)
		}
	}
	fmt.Fprintf(&b, "FINAL,%s,dns-failed\n", groupProxy)
	for _, s := range wgSections {
		b.WriteString("\n" + s)
	}
	return []byte(b.String()), skipped
}

// Quantumult X documents its server lines in the sample configuration of its repository
// (crossutility/Quantumult-X, sample.conf, v1.9.0 build 973): REALITY through reality-base64-pubkey on
// lines that use TLS, AnyTLS (1.7.0), Hysteria2 and mieru (1.9.0); no VLESS Encryption, gRPC,
// HTTPUpgrade, XHTTP, WireGuard or Snell. Its certificate check is off unless tls-verification=true
// is written, so every line with TLS carries it (a self-signed certificate is pinned with
// tls-cert-sha256 on top, as sample.conf says - never tls-verification=false).

// quanxObfs returns the obfs part of a Quantumult X VLESS / VMess / Trojan line.
func quanxObfs(e Endpoint) (string, string) {
	host := nz(e.SNI, e.HostHeader)
	switch e.transport() {
	case TransportRaw:
		if e.tls() || e.reality() {
			return ", obfs=over-tls, obfs-host=" + host, ""
		}
		return "", ""
	case TransportWS:
		mode := "ws"
		if e.tls() {
			mode = "wss"
		}
		return ", obfs=" + mode + ", obfs-host=" + nz(e.HostHeader, host) + ", obfs-uri=" + nz(e.Path, "/"), ""
	}
	return "", whyTransport
}

// quanxReality returns the REALITY keys of a Quantumult X line: with them, its TLS is REALITY.
func quanxReality(e Endpoint) string {
	if !e.reality() {
		return ""
	}
	return fmt.Sprintf(", reality-base64-pubkey=%s, reality-hex-shortid=%s", e.PublicKey, e.ShortID)
}

// quanxTLS returns the certificate checks of a Quantumult X line.
func quanxTLS(e Endpoint) string {
	if !e.tls() {
		return ""
	}
	return quanxVerify(e)
}

// quanxVerify turns the certificate check on (it is off when not written) and pins a self-signed
// certificate.
func quanxVerify(e Endpoint) string {
	s := ", tls-verification=true"
	if e.selfSigned() {
		s += ", tls-cert-sha256=" + e.PinSHA256
	}
	return s
}

// quanxLine renders one endpoint as a Quantumult X server line, or says why it cannot.
func quanxLine(e Endpoint) (string, string) {
	tag := lineSafe(e.Name)
	if why := lineFieldsWhy(e); why != "" {
		return "", why
	}
	switch e.Kind {
	case KindVLESS:
		if e.encrypted() {
			return "", whyEncryption // "The method field for vless should be none"
		}
		obfs, why := quanxObfs(e)
		if why != "" {
			return "", why
		}
		line := fmt.Sprintf("vless=%s, method=none, password=%s%s%s", hostPort(e.Host, e.Port), e.UUID, obfs, quanxReality(e))
		if e.Flow != "" {
			line += ", vless-flow=" + e.Flow
		}
		return fmt.Sprintf("%s%s, udp-relay=true, tag=%s", line, quanxTLS(e), tag), ""
	case KindVMess:
		obfs, why := quanxObfs(e)
		if why != "" {
			return "", why
		}
		return fmt.Sprintf("vmess=%s, method=aes-128-gcm, password=%s%s%s, aead=true, udp-relay=true, tag=%s",
			hostPort(e.Host, e.Port), e.UUID, obfs, quanxTLS(e), tag), ""
	case KindTrojan:
		switch e.transport() {
		case TransportRaw:
			return fmt.Sprintf("trojan=%s, password=%s, over-tls=true, tls-host=%s%s%s, udp-relay=true, tag=%s",
				hostPort(e.Host, e.Port), e.Password, e.SNI, quanxReality(e), quanxTLS(e), tag), ""
		case TransportWS:
			return fmt.Sprintf("trojan=%s, password=%s, obfs=wss, obfs-host=%s, obfs-uri=%s%s, udp-relay=true, tag=%s",
				hostPort(e.Host, e.Port), e.Password, nz(e.HostHeader, e.SNI), nz(e.Path, "/"), quanxTLS(e), tag), ""
		}
		return "", whyTransport
	case KindShadowsocks:
		return fmt.Sprintf("shadowsocks=%s, method=%s, password=%s, udp-relay=true, tag=%s",
			hostPort(e.Host, e.Port), e.Method, e.Password, tag), ""
	case KindHTTP:
		if e.tls() {
			return fmt.Sprintf("http=%s, username=%s, password=%s, over-tls=true, tls-host=%s%s, tag=%s",
				hostPort(e.Host, e.Port), e.Username, e.Password, e.SNI, quanxTLS(e), tag), ""
		}
		return fmt.Sprintf("http=%s, username=%s, password=%s, over-tls=false, tag=%s", hostPort(e.Host, e.Port),
			e.Username, e.Password, tag), ""
	case KindSOCKS:
		return fmt.Sprintf("socks5=%s, username=%s, password=%s, udp-relay=true, tag=%s", hostPort(e.Host, e.Port),
			e.Username, e.Password, tag), ""
	case KindHysteria2: // 1.9.0; always TLS 1.3 over QUIC, so no over-tls
		line := fmt.Sprintf("hysteria2=%s, password=%s, tls-host=%s%s", hostPort(e.Host, e.Port), e.Password, e.SNI, quanxVerify(e))
		switch e.Obfs {
		case "":
		case "salamander":
			line += ", salamander-password=" + e.ObfsPassword
		default:
			return "", whyObfs
		}
		if from, to, ok := e.hop(); ok {
			line += ", port-hopping=" + from + "-" + to
		}
		if e.DownMbps > 0 {
			line += fmt.Sprintf(", download-bandwidth=%d", e.DownMbps)
		}
		return line + ", udp-relay=true, tag=" + tag, ""
	case KindAnyTLS: // 1.7.0; UDP goes over the TLS connection by itself
		return fmt.Sprintf("anytls=%s, password=%s, over-tls=true, tls-host=%s%s, udp-relay=true, tag=%s",
			hostPort(e.Host, e.Port), e.Password, e.SNI, quanxVerify(e), tag), ""
	case KindMieru: // 1.9.0; mieru over TCP, its UDP relay inside that connection (both options needed)
		if t := nz(e.Transport, "tcp"); t != "tcp" {
			return "", whyMieruUDP
		}
		return fmt.Sprintf("mieru=%s, username=%s, password=%s, udp-relay=true, udp-over-tcp=true, tag=%s",
			hostPort(e.Host, e.Port), e.Username, e.Password, tag), ""
	}
	return "", whyProtocol
}

// QuantumultX renders server lines for a Quantumult X "server_remote" resource.
func QuantumultX(eps []Endpoint) ([]byte, []string) {
	var b strings.Builder
	var skipped []string
	for _, e := range eps {
		line, why := quanxLine(e)
		if why != "" {
			skipped = append(skipped, skipOf(e, why))
			continue
		}
		b.WriteString(line + "\n")
	}
	return []byte(b.String()), skipped
}

// WGConf renders a standard WireGuard configuration file (official apps, wg-quick).
func WGConf(e Endpoint) string {
	if e.WG == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n[Interface]\nPrivateKey = %s\n", oneLine(e.Name), e.WG.PrivateKey)
	addrs := []string{e.WG.Address4 + "/32"}
	if e.WG.Address6 != "" {
		addrs = append(addrs, e.WG.Address6+"/128")
	}
	fmt.Fprintf(&b, "Address = %s\n", strings.Join(addrs, ", "))
	if len(e.WG.DNS) > 0 {
		fmt.Fprintf(&b, "DNS = %s\n", strings.Join(e.WG.DNS, ", "))
	}
	fmt.Fprintf(&b, "MTU = %d\n\n[Peer]\nPublicKey = %s\n", e.WG.MTU, e.WG.PeerPublicKey)
	if e.WG.PresharedKey != "" {
		fmt.Fprintf(&b, "PresharedKey = %s\n", e.WG.PresharedKey)
	}
	fmt.Fprintf(&b, "AllowedIPs = %s\nEndpoint = %s\n", strings.Join(e.WG.AllowedIPs, ", "), hostPort(oneLine(e.Host), e.Port))
	if e.WG.Keepalive > 0 {
		fmt.Fprintf(&b, "PersistentKeepalive = %d\n", e.WG.Keepalive)
	}
	return b.String()
}
