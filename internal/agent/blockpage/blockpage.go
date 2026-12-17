// Package blockpage is the agent's block-page service (proto.BlockPage): two listeners on loopback
// that answer every request with a redirect to the page saying why a site is blocked - and do nothing
// else: they never connect anywhere, never pass a byte on, and keep nothing of what they read.
//
// Xray sends a blocked site's port 80 to the plain one and port 443 to the TLS one (the agent fills
// the two outbounds in: xray.Engine.BlockPage). Over TLS the service shows a certificate of its own,
// made in memory when it starts, which names no site: the browser says it is not the site's. A person
// who goes on gets the redirect; one who does not, a handshake that fails or an app that checks the
// certificate gets nothing - the site stays blocked either way.
//
// Xray puts the visitor's own address in front of each connection (a PROXY protocol v1 line). With
// the panel's own page (proto.BlockPage.Key), the service asks Xray, through Who, who is online from
// that address: when it is exactly one user, the redirect carries a signed link, good for ten
// minutes, that lets the page show that user their own name, usage and end date (proto.BlockWho).
// Xray lists an address under a user only while that user has a connection open from it, and the
// visitor's own is open, so one user means the visitor. The address is used for that question only
// and kept by nobody: every visit asks again, as an answer kept even for seconds could name someone
// else behind the same address.
package blockpage

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/netutil"

	"meridian/internal/proto"
)

// CertName is the only name the service's certificate carries.
const CertName = "Rosélune block page"

// Limits: a connection has Timeout to finish its handshake and request; at most MaxConns are served
// at once (more wait in the kernel's queue); a request's header is at most maxHeader bytes.
var (
	Timeout  = 5 * time.Second
	MaxConns = 256
)

const (
	maxHeader  = 8 << 10
	maxURL     = 2000
	maxCats    = 50
	maxDomains = 500
)

var domainRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
var catRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
var keyRE = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type config struct {
	page   *url.URL
	cats   map[string][]string // category -> domains
	server int64               // with key: links name the user (proto.BlockWho)
	key    string
}

// WhoWait is how long a visit waits to ask Who, and for its answer: past it the page names nobody.
// whoAtOnce is how many questions run at once.
var WhoWait = 1500 * time.Millisecond

const whoAtOnce = 4

// Service is the block-page service. Pref is the first of the two loopback ports it tries (the plain
// one, then the TLS one); when either is taken it takes any free ones. Who, when set, is the one user
// online from an address (false: nobody, or more than one).
type Service struct {
	Pref int
	Who  func(ctx context.Context, ip string) (sub int64, ok bool)

	whoSlots chan struct{}

	mu        sync.Mutex
	cfg       atomic.Pointer[config]
	cert      *tls.Certificate
	plain     *http.Server
	secure    *http.Server
	plainPort int
	tlsPort   int
}

// Set applies the state's block page: nil stops the service; anything else (checked again here)
// starts it, or changes where it sends people while it runs.
func (s *Service) Set(bp *proto.BlockPage) error {
	if s == nil { // an agent without the service (tests): nothing runs, blocked sites stay blocked
		if bp != nil {
			return errors.New("the block page cannot run here")
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if bp == nil {
		s.stop()
		return nil
	}
	c, err := check(bp)
	if err != nil {
		s.stop()
		return err
	}
	s.cfg.Store(c)
	if s.plain != nil {
		return nil
	}
	if err := s.start(); err != nil {
		s.stop()
		return err
	}
	return nil
}

// Ports are the service's loopback ports (0, 0 while it is not running).
func (s *Service) Ports() (plain, secure int) {
	if s == nil {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plainPort, s.tlsPort
}

// check validates what the panel sent before anything listens.
func check(bp *proto.BlockPage) (*config, error) {
	if len(bp.URL) > maxURL {
		return nil, errors.New("the block page's address is too long")
	}
	u, err := url.Parse(bp.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(bp.URL, " \t\r\n") {
		return nil, errors.New("the block page must be an https address without a user name or password")
	}
	if len(bp.Categories) > maxCats {
		return nil, errors.New("too many block-page categories")
	}
	cats := map[string][]string{}
	n := 0
	for c, ds := range bp.Categories {
		if !catRE.MatchString(c) {
			return nil, fmt.Errorf("block-page category %q is not a valid name", c)
		}
		for _, d := range ds {
			d = strings.ToLower(d)
			if len(d) > 253 || !domainRE.MatchString(d) {
				return nil, fmt.Errorf("block-page category %s: %q is not a domain", c, d)
			}
			if n++; n > maxDomains {
				return nil, errors.New("too many block-page domains")
			}
			cats[c] = append(cats[c], d)
		}
	}
	c := &config{page: u, cats: cats}
	if bp.Key != "" {
		if !keyRE.MatchString(bp.Key) || bp.Server <= 0 {
			return nil, errors.New("the block page's key is not valid")
		}
		c.server, c.key = bp.Server, bp.Key
	}
	return c, nil
}

func (s *Service) start() error {
	if s.whoSlots == nil {
		s.whoSlots = make(chan struct{}, whoAtOnce)
	}
	if s.cert == nil {
		c, err := selfSigned()
		if err != nil {
			return err
		}
		s.cert = c
	}
	pl, err := listen(s.Pref)
	if err != nil {
		return err
	}
	tl, err := listen(s.Pref + 1)
	if err != nil {
		pl.Close()
		return err
	}
	tcfg := &tls.Config{Certificates: []tls.Certificate{*s.cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	s.plain, s.secure = s.server(), s.server()
	s.plainPort, s.tlsPort = pl.Addr().(*net.TCPAddr).Port, tl.Addr().(*net.TCPAddr).Port
	go func(srv *http.Server, ln net.Listener) { _ = srv.Serve(ln) }(s.plain, ppListener{netutil.LimitListener(pl, MaxConns)})
	go func(srv *http.Server, ln net.Listener) { _ = srv.Serve(ln) }(s.secure, tls.NewListener(ppListener{netutil.LimitListener(tl, MaxConns)}, tcfg))
	return nil
}

func (s *Service) server() *http.Server {
	srv := &http.Server{Handler: http.HandlerFunc(s.redirect), ReadHeaderTimeout: Timeout, ReadTimeout: Timeout,
		WriteTimeout: Timeout, IdleTimeout: time.Second, MaxHeaderBytes: maxHeader,
		ErrorLog:    log.New(io.Discard, "", 0), // failed handshakes are expected: people decline the warning
		ConnContext: withVisitor}
	srv.SetKeepAlivesEnabled(false)
	return srv
}

func (s *Service) stop() {
	for _, srv := range []*http.Server{s.plain, s.secure} {
		if srv != nil {
			_ = srv.Close()
		}
	}
	s.plain, s.secure, s.plainPort, s.tlsPort = nil, nil, 0, 0
	s.cfg.Store(nil)
}

// listen takes the loopback port asked for, or any free one when it is taken (0 asks for any).
func listen(port int) (net.Listener, error) {
	if port > 0 && port < 65536 {
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

// redirect answers every request the same way: to the block page, with the blocked site's category
// when it has one. Nothing of the request is kept.
func (s *Service) redirect(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Load()
	if c == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	loc := *c.page
	cat := c.category(r.Host)
	q := loc.Query()
	if cat != "" {
		q.Set("c", cat)
	}
	if c.key != "" {
		if sub, ok := s.who(r.Context(), visitor(r.Context())); ok {
			q.Set("u", proto.BlockWho(c.key, c.server, sub, time.Now().Unix()+proto.BlockWhoTTL, cat))
		}
	}
	loc.RawQuery = q.Encode()
	h := w.Header()
	h.Set("Location", loc.String())
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Connection", "close")
	w.WriteHeader(http.StatusFound)
}

// who is the one user online from ip, asked of Who for this visit alone.
func (s *Service) who(ctx context.Context, ip netip.Addr) (int64, bool) {
	if s.Who == nil || s.whoSlots == nil || !ip.IsValid() || ip.IsLoopback() || ip.IsUnspecified() {
		return 0, false
	}
	ctx, cancel := context.WithTimeout(ctx, WhoWait)
	defer cancel()
	select {
	case s.whoSlots <- struct{}{}:
		defer func() { <-s.whoSlots }()
	case <-ctx.Done():
		return 0, false
	}
	sub, ok := s.Who(ctx, ip.String())
	if ctx.Err() != nil {
		return 0, false
	}
	return sub, ok
}

// ppListener reads, on each connection, the PROXY protocol v1 line Xray writes first (the freedom
// outbound's proxyProtocol: 1): the visitor's own address. A connection without one is served the
// same way, naming nobody.
type ppListener struct{ net.Listener }

func (l ppListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &ppConn{Conn: c}, nil
}

// ppConn reads the line when it is first read from - on the connection's own goroutine, within its
// deadlines - so a slow one holds up nobody else.
type ppConn struct {
	net.Conn
	once sync.Once
	r    *bufio.Reader
	src  netip.Addr
}

func (c *ppConn) Read(b []byte) (int, error) {
	c.once.Do(c.header)
	return c.r.Read(b)
}

func (c *ppConn) source() netip.Addr {
	c.once.Do(c.header)
	return c.src
}

// maxPP is the longest PROXY v1 line, CRLF included (the protocol's own limit).
const maxPP = 107

func (c *ppConn) header() {
	c.r = bufio.NewReaderSize(c.Conn, 512)
	if head, err := c.r.Peek(6); err != nil || string(head) != "PROXY " {
		return // TLS starts with 0x16, a request with its method
	}
	line, err := c.r.ReadSlice('\n') // a header always ends its line; anything else is not one
	if err != nil || len(line) > maxPP || !bytes.HasSuffix(line, []byte("\r\n")) {
		return // what was read is gone: the request fails, as it would have
	}
	end := len(line) - 2
	f := strings.Fields(string(line[:end]))
	// PROXY TCP4|TCP6 source destination source-port destination-port
	if len(f) == 6 && (f[1] == "TCP4" || f[1] == "TCP6") {
		if a, err := netip.ParseAddr(f[2]); err == nil {
			c.src = a.Unmap()
		}
	}
}

type visitorKey struct{}

// withVisitor gives each request its connection, so the handler can ask for the visitor's address.
func withVisitor(ctx context.Context, c net.Conn) context.Context {
	if tc, ok := c.(*tls.Conn); ok {
		c = tc.NetConn()
	}
	if pc, ok := c.(*ppConn); ok {
		return context.WithValue(ctx, visitorKey{}, pc)
	}
	return ctx
}

// visitor is the address the request's PROXY line named (invalid: none).
func visitor(ctx context.Context) netip.Addr {
	if pc, ok := ctx.Value(visitorKey{}).(*ppConn); ok {
		return pc.source()
	}
	return netip.Addr{}
}

// category is the category of the site a request asked for ("" = none known).
func (c *config) category(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	best, bestLen := "", 0
	for cat, ds := range c.cats {
		for _, d := range ds {
			if (host == d || strings.HasSuffix(host, "."+d)) && len(d) > bestLen {
				best, bestLen = cat, len(d)
			}
		}
	}
	return best
}

// selfSigned makes the service's certificate: a new key each time the agent starts, kept in memory
// only, naming the block page and no site.
func selfSigned() (*tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: CertName, Organization: []string{"Rosélune"}},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(1, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
