package blockpage

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
)

func page() *proto.BlockPage {
	return &proto.BlockPage{URL: "https://panel.example.com/blocked", Categories: map[string][]string{
		"speedtest": {"speedtest.net", "fast.com"}, "video": {"example.net"}}}
}

// ask sends one request over conn and returns the status and Location.
func ask(t *testing.T, conn net.Conn, host string) (int, string) {
	t.Helper()
	fmt.Fprintf(conn, "GET /some/path?q=secret HTTP/1.1\r\nHost: %s\r\n\r\n", host)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

// TestBlockPage: plain and TLS requests get a redirect to the page with their site's category (a
// subdomain counts, the longest domain wins, an unknown site gets none) and nothing else; the request's
// path never reaches the page; the certificate names no site, so a client that checks it gets nothing;
// a handshake that never comes, a huge header and a stopped service all end in nothing; a bad page is
// refused before anything listens.
func TestBlockPage(t *testing.T) {
	s := &Service{}
	if err := s.Set(page()); err != nil {
		t.Fatal(err)
	}
	defer s.Set(nil)
	pp, tp := s.Ports()
	if pp == 0 || tp == 0 || pp == tp {
		t.Fatalf("ports %d %d", pp, tp)
	}

	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", pp))
	if err != nil {
		t.Fatal(err)
	}
	code, loc := ask(t, c, "www.speedtest.net")
	c.Close()
	if code != 302 || loc != "https://panel.example.com/blocked?c=speedtest" {
		t.Errorf("plain: %d %q", code, loc)
	}

	tc, err := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", tp), &tls.Config{ServerName: "fast.com", InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	if cn := tc.ConnectionState().PeerCertificates[0]; cn.Subject.CommonName != CertName || len(cn.DNSNames) != 0 {
		t.Errorf("the certificate names %q %v", cn.Subject.CommonName, cn.DNSNames)
	}
	code, loc = ask(t, tc, "fast.com:443")
	tc.Close()
	if code != 302 || loc != "https://panel.example.com/blocked?c=speedtest" || strings.Contains(loc, "secret") {
		t.Errorf("tls: %d %q", code, loc)
	}

	tc, err = tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", tp), &tls.Config{ServerName: "other.org", InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	if code, loc = ask(t, tc, "other.org"); code != 302 || loc != "https://panel.example.com/blocked" {
		t.Errorf("unknown site: %d %q", code, loc)
	}
	tc.Close()

	// a client that checks the certificate (every browser, before the person decides) gets nothing
	if tc, err := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", tp), &tls.Config{ServerName: "www.speedtest.net"}); err == nil {
		tc.Close()
		t.Error("a checked handshake succeeded")
	}

	// a huge header is refused
	c, _ = net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", pp))
	fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: fast.com\r\nX: %s\r\n\r\n", strings.Repeat("a", 64<<10))
	if resp, err := http.ReadResponse(bufio.NewReader(c), nil); err == nil && resp.StatusCode == 302 {
		t.Error("a huge header got the redirect")
	}
	c.Close()

	// the page can change while it runs
	p := page()
	p.URL = "https://example.org/why"
	if err := s.Set(p); err != nil {
		t.Fatal(err)
	}
	if p2, t2 := s.Ports(); p2 != pp || t2 != tp {
		t.Error("changing the page moved the ports")
	}
	c, _ = net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", pp))
	if _, loc = ask(t, c, "example.net"); loc != "https://example.org/why?c=video" {
		t.Errorf("after the change: %q", loc)
	}
	c.Close()

	// bad pages: refused, and the service stops (nothing is sent anywhere it was not meant to)
	for _, bad := range []string{"http://panel.example.com/b", "https://user:pw@panel.example.com/", "javascript:alert(1)", "https:///x", "https://a.example/\r\nX: y"} {
		if err := s.Set(&proto.BlockPage{URL: bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if p, q := s.Ports(); p != 0 || q != 0 {
		t.Error("still running after a bad page")
	}
	if err := s.Set(&proto.BlockPage{URL: "https://a.example/", Categories: map[string][]string{"x": {"not a domain"}}}); err == nil {
		t.Error("a bad domain accepted")
	}
	if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", pp), time.Second); err == nil {
		c.Close()
		t.Error("the stopped service still listens")
	}
}

// TestBlockPageSlowHandshake: a connection that never finishes its handshake is closed after Timeout.
func TestBlockPageSlowHandshake(t *testing.T) {
	old := Timeout
	Timeout = 300 * time.Millisecond
	defer func() { Timeout = old }()
	s := &Service{}
	if err := s.Set(page()); err != nil {
		t.Fatal(err)
	}
	defer s.Set(nil)
	_, tp := s.Ports()
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", tp))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	start := time.Now()
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Error("read something without a handshake")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("the connection stayed open %s", d)
	}
}

// TestNoService: an agent without the service runs nothing and says so when asked for a page.
func TestNoService(t *testing.T) {
	var s *Service
	if p, q := s.Ports(); p != 0 || q != 0 {
		t.Error("ports without a service")
	}
	if s.Set(nil) != nil || s.Set(page()) == nil {
		t.Error("a missing service accepted a page")
	}
}

// TestBlockPageWho: with the panel's key, a request whose PROXY line names an address that Who knows
// gets a signed link naming that user, bound to the site's category; no line, an unknown or shared
// address, a slow Who or no key: no link. Every visit asks again. A bad key is refused.
func TestBlockPageWho(t *testing.T) {
	asked := 0
	s := &Service{Who: func(_ context.Context, ip string) (int64, bool) {
		asked++
		if ip == "198.51.100.7" {
			return 42, true
		}
		return 0, false
	}}
	bp := page()
	bp.Server, bp.Key = 9, "k3y-for-the-test_0123456789"
	if err := s.Set(bp); err != nil {
		t.Fatal(err)
	}
	defer s.Set(nil)
	pp, tp := s.Ports()

	plain := func(pre, host string) string {
		c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", pp))
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		fmt.Fprint(c, pre)
		_, loc := ask(t, c, host)
		return loc
	}
	loc := plain("PROXY TCP4 198.51.100.7 127.0.0.1 51000 80\r\n", "www.speedtest.net")
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	who := u.Query().Get("u")
	parts := strings.Split(who, ".")
	if u.Query().Get("c") != "speedtest" || len(parts) != 4 || parts[0] != "9" || parts[1] != "42" {
		t.Fatalf("link %q", loc)
	}
	end, _ := strconv.ParseInt(parts[2], 10, 64)
	if d := end - time.Now().Unix(); d < proto.BlockWhoTTL-5 || d > proto.BlockWhoTTL {
		t.Errorf("ends in %ds", d)
	}
	if who != proto.BlockWho(bp.Key, 9, 42, end, "speedtest") || parts[3] == proto.BlockWhoMAC(bp.Key, 9, 42, end, "") {
		t.Errorf("signature %q", who)
	}
	// every visit asks again: nothing is kept, as the next one could be someone else
	if plain("PROXY TCP4 198.51.100.7 127.0.0.1 51001 80\r\n", "fast.com") == "" || asked != 2 {
		t.Errorf("asked %d times", asked)
	}
	for _, pre := range []string{"", "PROXY TCP4 203.0.113.9 127.0.0.1 1 80\r\n", "PROXY UNKNOWN\r\n", "PROXY TCP4 127.0.0.1 127.0.0.1 1 80\r\n"} {
		if loc := plain(pre, "www.speedtest.net"); loc != "https://panel.example.com/blocked?c=speedtest" {
			t.Errorf("%q: %q", pre, loc)
		}
	}
	// over TLS, the line comes before the handshake; IPv6 too
	raw, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", tp))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(raw, "PROXY TCP6 2001:db8::5 ::1 51000 443\r\n")
	s.Who = func(_ context.Context, ip string) (int64, bool) { return 7, ip == "2001:db8::5" }
	tc := tls.Client(raw, &tls.Config{ServerName: "fast.com", InsecureSkipVerify: true})
	_, loc = ask(t, tc, "fast.com")
	tc.Close()
	if !strings.Contains(loc, "u=9.7.") {
		t.Errorf("tls: %q", loc)
	}
	// a Who that does not answer in time names nobody
	WhoWait = 50 * time.Millisecond
	defer func() { WhoWait = 1500 * time.Millisecond }()
	s.Who = func(ctx context.Context, _ string) (int64, bool) { <-ctx.Done(); return 1, true }
	if loc := plain("PROXY TCP4 192.0.2.1 127.0.0.1 1 80\r\n", "fast.com"); strings.Contains(loc, "u=") {
		t.Errorf("slow: %q", loc)
	}
	// no key (another page): never a link
	bp.Key = ""
	if err := s.Set(bp); err != nil {
		t.Fatal(err)
	}
	s.Who = func(context.Context, string) (int64, bool) { return 42, true }
	if loc := plain("PROXY TCP4 192.0.2.2 127.0.0.1 1 80\r\n", "fast.com"); strings.Contains(loc, "u=") {
		t.Errorf("no key: %q", loc)
	}
	for _, k := range []string{"short", "has space in the key....", strings.Repeat("a", 129)} {
		bad := page()
		bad.Server, bad.Key = 9, k
		if (&Service{}).Set(bad) == nil {
			t.Errorf("key %q accepted", k)
		}
	}
	bad := page()
	bad.Key = "k3y-for-the-test_0123456789"
	if (&Service{}).Set(bad) == nil {
		t.Error("key without a server accepted")
	}
}
