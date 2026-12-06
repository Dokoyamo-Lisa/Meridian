package xray

import (
	"net/netip"
	"testing"

	"meridian/internal/agent/conns"
	"meridian/internal/proto"
)

// TestPresence: a user is connected from an address exactly while one of their connections from it
// is open - on a long connection Xray's list has forgotten, and not after it closed - while what the
// connection table cannot see (UDP, addresses behind a CDN) goes by Xray's list.
func TestPresence(t *testing.T) {
	c := newCutter()
	next := &rendered{
		inbounds: map[string]map[string]any{"n5": {"port": float64(443)}},
		clients:  map[string]map[string]proto.XrayClient{"n5": {proto.Email(1, 5): {}, proto.Email(2, 5): {}}},
	}
	c.follow(next, func(email string) (int64, int64, bool) { return proto.ParseEmail(email) })
	c.seen(AccessEntry{OK: true, Inbound: "n5", SrcIP: "198.51.100.7", SrcPort: 40001, TS: 100}, 1, 5)
	c.seen(AccessEntry{OK: true, Inbound: "n5", SrcIP: "198.51.100.7", SrcPort: 40002, TS: 100}, 2, 5)
	c.seen(AccessEntry{OK: true, Inbound: "n5", SrcIP: "203.0.113.9", SrcPort: 50001, TS: 100}, 2, 5)
	open := map[conns.Target]bool{
		{Port: 443, Peer: netip.MustParseAddrPort("198.51.100.7:40001")}: true, // user 1's long connection
		{Port: 443, Peer: netip.MustParseAddrPort("203.0.113.9:50001")}:  true,
	}
	const now = 1000
	// Xray's list: user 1 is gone from it (connected long ago), user 3 comes through a CDN
	listed := []listedIP{
		{sub: 2, node: 5, ip: "203.0.113.9", last: 900},
		{sub: 3, node: 5, ip: "192.0.2.50", last: 500},
	}
	got := c.devices(listed, open, true, now)
	for _, k := range []devKey{{1, 5, "198.51.100.7"}, {2, 5, "203.0.113.9"}, {3, 5, "192.0.2.50"}} {
		if _, ok := got[k]; !ok {
			t.Errorf("%v missing: %v", k, got)
		}
	}
	if _, ok := got[devKey{2, 5, "198.51.100.7"}]; ok {
		t.Error("user 2's closed connection behind user 1's address counted")
	}

	// 203.0.113.9 disconnects: off at once, though Xray still lists it
	delete(open, conns.Target{Port: 443, Peer: netip.MustParseAddrPort("203.0.113.9:50001")})
	got = c.devices(listed, open, true, now+5)
	if _, ok := got[devKey{2, 5, "203.0.113.9"}]; ok {
		t.Error("a device that left is still online")
	}
	// a new connection Xray saw a moment ago counts, even before the access log has it
	listed = append(listed, listedIP{sub: 2, node: 5, ip: "203.0.113.9", last: now + 4})
	if _, ok := c.devices(listed, open, true, now+5)[devKey{2, 5, "203.0.113.9"}]; !ok {
		t.Error("a fresh connection is not online")
	}
	// without the connection table, Xray's list as it is
	got = c.devices(listed[:1], nil, false, now+5)
	if len(got) != 1 {
		t.Errorf("without the table: %v", got)
	}
}
