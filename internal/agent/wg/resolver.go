package wg

import (
	"bufio"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// resolver is the DNS server WireGuard clients use. It forwards to the host's resolvers and
// remembers which name each client looked up for which address, so traffic to an address can be
// shown by name.
type resolver struct {
	addr     string
	upstream []string
	udp, tcp *dns.Server

	mu      sync.Mutex
	answers map[netip.Addr]map[netip.Addr][]nameEntry
}

// nameEntry is one answer: a name that led a device to an address, when the answer came and until
// when it was valid (its TTL). Answers are kept half an hour, for connections that start later.
type nameEntry struct {
	name   string
	at     time.Time
	valid  time.Time
	forget time.Time
}

// nameSlack allows for the time between an answer and the connection the device opens with it.
const nameSlack = 2 * time.Second

func upstreams(self string) []string {
	var out []string
	f, err := os.Open("/etc/resolv.conf")
	if err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) >= 2 && fields[0] == "nameserver" && fields[1] != self {
				if ip := net.ParseIP(fields[1]); ip != nil {
					out = append(out, net.JoinHostPort(fields[1], "53"))
				}
			}
		}
	}
	if len(out) == 0 {
		out = []string{"1.1.1.1:53", "8.8.8.8:53"}
	}
	return out
}

func startResolver(addr string) (*resolver, error) {
	r := &resolver{addr: addr, upstream: upstreams(addr), answers: map[netip.Addr]map[netip.Addr][]nameEntry{}}
	listen := net.JoinHostPort(addr, "53")
	pc, err := net.ListenPacket("udp", listen)
	if err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", listen)
	if err != nil {
		pc.Close()
		return nil, err
	}
	r.udp = &dns.Server{PacketConn: pc, Handler: r}
	r.tcp = &dns.Server{Listener: l, Handler: r}
	go r.udp.ActivateAndServe()
	go r.tcp.ActivateAndServe()
	return r, nil
}

func (r *resolver) stop() {
	if r.udp != nil {
		r.udp.Shutdown()
	}
	if r.tcp != nil {
		r.tcp.Shutdown()
	}
}

func (r *resolver) ServeDNS(w dns.ResponseWriter, q *dns.Msg) {
	var client netip.Addr
	if a, ok := w.RemoteAddr().(*net.UDPAddr); ok {
		client, _ = netip.AddrFromSlice(a.IP)
	} else if a, ok := w.RemoteAddr().(*net.TCPAddr); ok {
		client, _ = netip.AddrFromSlice(a.IP)
	}
	client = client.Unmap()
	var resp *dns.Msg
	for _, up := range r.upstream {
		c := &dns.Client{Net: "udp", Timeout: 3 * time.Second}
		m, _, err := c.Exchange(q, up)
		if err == nil && m != nil && m.Truncated {
			c.Net = "tcp"
			m, _, err = c.Exchange(q, up)
		}
		if err == nil && m != nil {
			resp = m
			break
		}
	}
	if resp == nil {
		resp = new(dns.Msg)
		resp.SetRcode(q, dns.RcodeServerFailure)
	} else if len(q.Question) > 0 && client.IsValid() {
		name := strings.TrimSuffix(strings.ToLower(q.Question[0].Name), ".")
		r.record(client, name, resp.Answer)
	}
	_ = w.WriteMsg(resp)
}

func (r *resolver) record(client netip.Addr, name string, rrs []dns.RR) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.answers[client]
	if m == nil {
		m = map[netip.Addr][]nameEntry{}
		r.answers[client] = m
	}
	for _, rr := range rrs {
		var ip net.IP
		ttl := rr.Header().Ttl
		switch v := rr.(type) {
		case *dns.A:
			ip = v.A
		case *dns.AAAA:
			ip = v.AAAA
		default:
			continue
		}
		a, ok := netip.AddrFromSlice(ip)
		if !ok {
			continue
		}
		// an answer counts for connections that start while it is valid (its TTL, at least 5 seconds);
		// it is kept half an hour, and a newer answer never changes what an earlier connection was named
		valid := now.Add(max(time.Duration(ttl)*time.Second, 5*time.Second))
		k := a.Unmap()
		list := m[k][:0:0]
		for _, e := range m[k] {
			if e.forget.After(now) && e.name != name {
				list = append(list, e)
			}
		}
		if len(list) >= 8 {
			list = list[1:]
		}
		m[k] = append(list, nameEntry{name: name, at: now, valid: valid, forget: now.Add(max(time.Until(valid), 30*time.Minute))})
	}
	if len(m) > 20000 {
		for k, list := range m {
			if len(list) == 0 || list[len(list)-1].forget.Before(now) {
				delete(m, k)
			}
		}
	}
}

// namesFor are the names a device had for dst when a connection to it started: the answers that
// were valid then (several: the address is shared - a CDN - and the name is not known).
func (r *resolver) namesFor(client, dst netip.Addr, started time.Time) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	if m := r.answers[client]; m != nil {
		for _, e := range m[dst] {
			if !e.at.After(started.Add(nameSlack)) && !started.After(e.valid) {
				out = append(out, e.name)
			}
		}
	}
	return out
}
