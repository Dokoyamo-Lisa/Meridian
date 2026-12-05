package sniff

import (
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"meridian/internal/agent/listen"
	"meridian/internal/netmon"
)

type sockKey struct {
	proto         string
	local, remote netip.AddrPort
}

type portKey struct {
	proto string
	port  uint16
}

// programs finds the program on the host that owns a connection, from /proc: the sockets
// (/proc/net/tcp ...) and which process holds each (/proc/<pid>/fd). It looks again at most every
// 10 seconds, in the background, and only asks /proc/<pid>/fd for sockets it has not seen.
type programs struct {
	enabled atomic.Bool
	scanner listen.Scanner

	mu       sync.Mutex
	local    map[netip.Addr]bool
	byConn   map[sockKey]string
	byPort   map[portKey]string // listeners and unconnected UDP sockets
	owners   map[uint64]string  // socket inode -> program
	at       time.Time
	scanning bool
}

func newPrograms() *programs {
	return &programs{local: map[netip.Addr]bool{}, byConn: map[sockKey]string{}, byPort: map[portKey]string{}, owners: map[uint64]string{}}
}

func (p *programs) setLocal(addrs []netip.Addr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.local = map[netip.Addr]bool{}
	for _, a := range addrs {
		p.local[a.Unmap()] = true
	}
}

// refresh looks at the sockets again when the last look is 10 seconds old.
func (p *programs) refresh() {
	if !p.enabled.Load() {
		return
	}
	p.mu.Lock()
	if p.scanning || time.Since(p.at) < 10*time.Second {
		p.mu.Unlock()
		return
	}
	p.scanning = true
	p.mu.Unlock()
	go p.scan()
}

// the most sockets whose owner one look searches for
const maxNewOwners = 20000

func (p *programs) scan() {
	conns := p.scanner.Conns(0)
	p.mu.Lock()
	known := p.owners
	p.mu.Unlock()
	var missing []uint64
	for _, c := range conns {
		if _, ok := known[c.Inode]; !ok && c.Inode != 0 && len(missing) < maxNewOwners {
			missing = append(missing, c.Inode)
		}
	}
	found := p.scanner.Owners(missing)
	owners := make(map[uint64]string, len(conns))
	byConn := make(map[sockKey]string, len(conns))
	byPort := map[portKey]string{}
	for _, c := range conns {
		prog, ok := known[c.Inode]
		if !ok {
			if o, ok := found[c.Inode]; ok {
				prog = o.Program
			}
		}
		if c.Inode == 0 {
			prog = "kernel"
		}
		if prog == "" {
			continue
		}
		owners[c.Inode] = prog
		if c.Remote.Port() == 0 && c.Remote.Addr().IsUnspecified() {
			byPort[portKey{c.Proto, c.Local.Port()}] = prog
		} else {
			byConn[sockKey{c.Proto, c.Local, c.Remote}] = prog
		}
	}
	p.mu.Lock()
	p.owners, p.byConn, p.byPort = owners, byConn, byPort
	p.at, p.scanning = time.Now(), false
	p.mu.Unlock()
}

// of names the program that owns a connection: "" when none is known, "kernel" for traffic the
// host forwards (WireGuard, port forwards, NAT) - a connection none of the host's addresses is part of.
func (p *programs) of(k netmon.Key) string {
	if !p.enabled.Load() {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.local) > 0 && !p.local[k.Local.Addr()] && !k.Local.Addr().IsMulticast() {
		return "kernel"
	}
	var proto string
	switch k.Proto {
	case netmon.ProtoTCP:
		proto = "tcp"
	case netmon.ProtoUDP:
		proto = "udp"
	default:
		return ""
	}
	if s, ok := p.byConn[sockKey{proto, k.Local, k.Remote}]; ok {
		return s
	}
	// a socket bound to all addresses lists 0.0.0.0 or ::
	for _, any := range []netip.Addr{netip.IPv4Unspecified(), netip.IPv6Unspecified()} {
		if s, ok := p.byConn[sockKey{proto, netip.AddrPortFrom(any, k.Local.Port()), k.Remote}]; ok {
			return s
		}
	}
	return p.byPort[portKey{proto, k.Local.Port()}]
}
