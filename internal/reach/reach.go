// Package reach finds out whether ports of a server can be reached from where it runs: one TCP connection
// to each, closed at once, with nothing sent. The panel and the agents use it alike (Security > Listening).
package reach

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"meridian/internal/proto"
)

const (
	wait   = 4 * time.Second // for an answer
	atOnce = 16
)

// Check tries every port at every address. Addresses that refuse says no to are left out.
func Check(ctx context.Context, addrs []netip.Addr, ports []int, refuse func(netip.Addr) bool) []proto.PortSeen {
	var out []proto.PortSeen
	for _, a := range addrs {
		a = a.Unmap()
		if !a.IsGlobalUnicast() || a.IsPrivate() || a.Zone() != "" || refuse != nil && refuse(a) {
			continue
		}
		for _, p := range ports {
			if p > 0 && p < 65536 && len(out) < proto.PortCheckMax {
				out = append(out, proto.PortSeen{Addr: a.String(), Port: p})
			}
		}
	}
	gate := make(chan struct{}, atOnce)
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		gate <- struct{}{}
		go func(x *proto.PortSeen) {
			defer func() { <-gate; wg.Done() }()
			for range 2 { // silence is asked once more: one lost packet is no firewall
				if x.State, x.MS = one(ctx, net.JoinHostPort(x.Addr, strconv.Itoa(x.Port))); x.State != proto.ReachSilent {
					return
				}
			}
		}(&out[i])
	}
	wg.Wait()
	return out
}

func one(ctx context.Context, addr string) (string, int64) {
	start := time.Now()
	d := net.Dialer{Timeout: wait}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err == nil {
		_ = c.Close()
		return proto.ReachOpen, max(time.Since(start).Milliseconds(), 1)
	}
	return state(ctx, err), 0
}

// state says what a failed connection shows. Only an answer, or none, says something about the server;
// an error of this machine's own (no IPv6 here, say) says nothing.
func state(ctx context.Context, err error) string {
	var ne net.Error
	switch {
	case ctx.Err() != nil:
		return proto.ReachUnknown
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ECONNRESET),
		errors.Is(err, syscall.EHOSTUNREACH): // the server's firewall says "prohibited" this way
		return proto.ReachRefused
	case errors.Is(err, syscall.ETIMEDOUT), errors.Is(err, os.ErrDeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return proto.ReachSilent
	}
	return proto.ReachUnknown
}
