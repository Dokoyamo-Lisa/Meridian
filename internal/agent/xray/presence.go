package xray

import (
	"net/netip"

	"meridian/internal/agent/conns"
	"meridian/internal/proto"
)

// Who is connected from where, at every report. Xray's own online list notes an address when a user
// opens a connection from it and forgets it a while later whatever happens: a device on one long
// connection (a stream, a call, a multiplexed or gRPC/XHTTP tunnel) drops off the list while it is
// still connected, and a device that has left stays on it until the list is next cleaned. So the
// agent looks at the connections themselves: the kernel's table of open TCP connections to each
// inbound's port (sock_diag), and the access log, which names the user of every connection by the
// client's address and port. A user is connected from an address exactly while one of their
// connections from it is open.
//
// Where that cannot tell, Xray's list stands: a connection over UDP has no connection of its own in
// the table; behind a CDN or a relay the address Xray reports (X-Forwarded-For, PROXY protocol) is
// never the one connected to the port. An address that has been seen connected to an inbound's port
// directly, though, is taken off as soon as nothing from it is open there any more.

// presenceFresh: an address Xray saw a new connection from this recently counts as connected - the
// connection may have been a short one, or not be in the access log yet.
const presenceFresh = 10

// directFor is how long an address stays known as one that connects to a port directly.
const directFor = 1800

// listedIP is one entry of Xray's online list.
type listedIP struct {
	sub, node int64
	ip        string
	last      int64
}

type devKey struct {
	sub, node int64
	ip        string
}

// devices works out who is connected from where now (device -> when last active), from Xray's
// online list and, when ok, the open TCP connections to the inbounds' ports.
func (c *cutter) devices(listed []listedIP, open map[conns.Target]bool, ok bool, now int64) map[devKey]int64 {
	out := map[devKey]int64{}
	openFrom := map[int]map[netip.Addr]bool{} // port -> addresses with a connection open to it
	if ok {
		for t := range open {
			if openFrom[t.Port] == nil {
				openFrom[t.Port] = map[netip.Addr]bool{}
			}
			openFrom[t.Port][t.Peer.Addr().Unmap()] = true
		}
		for tag, p := range c.ports {
			if len(openFrom[p]) == 0 {
				continue
			}
			if c.direct[tag] == nil {
				c.direct[tag] = map[netip.Addr]int64{}
			}
			for a := range openFrom[p] {
				c.direct[tag][a] = now
			}
		}
		for tag, as := range c.direct {
			for a, at := range as {
				if now-at > directFor || c.ports[tag] == 0 {
					delete(as, a)
				}
			}
			if len(as) == 0 {
				delete(c.direct, tag)
			}
		}
		// the users of the connections open now, by the access log
		for k, r := range c.conns {
			p := c.ports[k.tag]
			if p == 0 || !open[conns.Target{Port: p, Peer: k.peer}] {
				continue
			}
			node := r.node
			if n, isNode := proto.ParseInboundTag(k.tag); isNode {
				node = n
			}
			out[devKey{r.sub, node, k.peer.Addr().Unmap().String()}] = now
		}
	}
	for _, l := range listed {
		k := devKey{l.sub, l.node, l.ip}
		if _, have := out[k]; have {
			continue
		}
		p := c.ports[proto.InboundTag(l.node)]
		a, err := netip.ParseAddr(l.ip)
		if ok && p > 0 && err == nil && now-l.last > presenceFresh {
			a = a.Unmap()
			_, direct := c.direct[proto.InboundTag(l.node)][a]
			if direct && !openFrom[p][a] {
				continue // it connects directly, and nothing from it is open now: gone
			}
		}
		out[k] = l.last
	}
	return out
}
