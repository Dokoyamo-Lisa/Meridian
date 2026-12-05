package sniff

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// names looks up the names of the addresses the server talks to (reverse DNS through the host's own
// resolver), slowly and in the background: a name that is not known yet is simply left out of the
// report, and comes with a later one.
type names struct {
	enabled atomic.Bool

	mu      sync.Mutex
	cache   map[netip.Addr]nameEntry
	pending map[netip.Addr]bool
	queue   chan netip.Addr
	once    sync.Once
}

type nameEntry struct {
	name string
	exp  time.Time
}

const (
	nameTTL     = time.Hour
	noNameTTL   = 10 * time.Minute
	maxNames    = 50000
	namesPerSec = 20
)

func newNames() *names {
	return &names{cache: map[netip.Addr]nameEntry{}, pending: map[netip.Addr]bool{}, queue: make(chan netip.Addr, 1024)}
}

// of returns the name known for a; it asks for it when none is.
func (n *names) of(a netip.Addr) string {
	if !n.enabled.Load() || !a.IsValid() || a.IsLoopback() || a.IsMulticast() || a.IsUnspecified() || a.IsLinkLocalUnicast() {
		return ""
	}
	n.once.Do(func() { go n.work() })
	n.mu.Lock()
	defer n.mu.Unlock()
	if e, ok := n.cache[a]; ok && time.Now().Before(e.exp) {
		return e.name
	}
	if !n.pending[a] {
		select {
		case n.queue <- a:
			n.pending[a] = true
		default: // busy: asked again with a later report
		}
	}
	return ""
}

func (n *names) work() {
	tick := time.NewTicker(time.Second / namesPerSec)
	defer tick.Stop()
	for a := range n.queue {
		<-tick.C
		name := lookup(a)
		n.mu.Lock()
		delete(n.pending, a)
		if len(n.cache) >= maxNames {
			now := time.Now()
			for k, e := range n.cache {
				if now.After(e.exp) {
					delete(n.cache, k)
				}
			}
			if len(n.cache) >= maxNames {
				n.cache = map[netip.Addr]nameEntry{}
			}
		}
		ttl := nameTTL
		if name == "" {
			ttl = noNameTTL
		}
		n.cache[a] = nameEntry{name: name, exp: time.Now().Add(ttl)}
		n.mu.Unlock()
	}
}

func lookup(a netip.Addr) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	list, err := net.DefaultResolver.LookupAddr(ctx, a.String())
	if err != nil || len(list) == 0 {
		return ""
	}
	return cleanName(list[0])
}

// cleanName keeps a DNS name only when it looks like one: what a remote resolver answers reaches the
// panel's pages.
func cleanName(s string) string {
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	if len(s) == 0 || len(s) > 253 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_') {
			return ""
		}
	}
	return s
}
