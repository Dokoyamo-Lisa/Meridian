package subgen

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"meridian/internal/proto"
)

// mieruMultiplex is how many streams share a connection: the client decides it, the server takes any.
const mieruMultiplex = "MULTIPLEXING_LOW"

// mieruLink writes a mieru server as the short share link of mieru's client documentation. Unlike
// other links it has the port among the parameters and nothing but the host after the "@".
func mieruLink(e Endpoint) string {
	host := strings.Trim(e.Host, "[]")
	if a, err := netip.ParseAddr(host); err == nil && a.Is6() {
		host = "[" + host + "]"
	}
	params := []string{
		"mtu=" + strconv.Itoa(proto.SoloMieruMTU),
		"multiplexing=" + mieruMultiplex,
		"port=" + strconv.Itoa(e.Port),
		"profile=" + percent(e.Name),
		"protocol=" + strings.ToUpper(nz(e.Transport, "tcp")),
	}
	return "mierus://" + percent(e.Username) + ":" + percent(e.Password) + "@" + host + "?" + strings.Join(params, "&")
}

// percent escapes everything but the characters RFC 3986 calls unreserved, so the result reads the
// same wherever it stands in a link (a space is %20, never "+").
func percent(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', strings.IndexByte("-_.~", c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
