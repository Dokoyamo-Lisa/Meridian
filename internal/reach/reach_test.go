package reach

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"syscall"
	"testing"

	"meridian/internal/proto"
)

func TestStates(t *testing.T) {
	bg := context.Background()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	addr := l.Addr().String()
	if s, ms := one(bg, addr); s != proto.ReachOpen || ms < 1 {
		t.Errorf("open: %s %d", s, ms)
	}
	l.Close()
	if s, _ := one(bg, addr); s != proto.ReachRefused {
		t.Errorf("closed: %s", s)
	}
	over, cancel := context.WithCancel(bg)
	cancel()
	if s, _ := one(over, addr); s != proto.ReachUnknown {
		t.Errorf("given up: %s", s)
	}
	for err, want := range map[error]string{syscall.ENETUNREACH: proto.ReachUnknown, syscall.EHOSTUNREACH: proto.ReachRefused, syscall.ETIMEDOUT: proto.ReachSilent} {
		if s := state(bg, &net.OpError{Err: err}); s != want {
			t.Errorf("%v: %s", err, s)
		}
	}
}

// TestOnlyPublic: private, local and refused addresses are never connected to.
func TestOnlyPublic(t *testing.T) {
	var addrs []netip.Addr
	for _, a := range []string{"127.0.0.1", "10.0.0.1", "::1", "fe80::1", "169.254.169.254", "0.0.0.0", "224.0.0.1", "203.0.113.9"} {
		addrs = append(addrs, netip.MustParseAddr(a))
	}
	got := Check(context.Background(), addrs, []int{22}, func(a netip.Addr) bool { return a == netip.MustParseAddr("203.0.113.9") })
	if len(got) != 0 {
		t.Error(fmt.Sprint("connected to ", got))
	}
}
