package netmon

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func ipv4TCP(src, dst string, sp, dp uint16, flags uint8, payload int) []byte {
	b := make([]byte, 20+20+payload)
	b[0] = 0x45
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	b[9] = ProtoTCP
	copy(b[12:16], netip.MustParseAddr(src).AsSlice())
	copy(b[16:20], netip.MustParseAddr(dst).AsSlice())
	binary.BigEndian.PutUint16(b[20:], sp)
	binary.BigEndian.PutUint16(b[22:], dp)
	b[32] = 5 << 4
	b[33] = flags
	return b
}

func ipv6UDP(src, dst string, sp, dp uint16, payload int) []byte {
	b := make([]byte, 40+8+payload)
	b[0] = 0x60
	binary.BigEndian.PutUint16(b[4:], uint16(8+payload))
	b[6] = ProtoUDP
	copy(b[8:24], netip.MustParseAddr(src).AsSlice())
	copy(b[24:40], netip.MustParseAddr(dst).AsSlice())
	binary.BigEndian.PutUint16(b[40:], sp)
	binary.BigEndian.PutUint16(b[42:], dp)
	return b
}

func TestParse(t *testing.T) {
	p, ok := ParseRaw(ipv4TCP("10.0.0.2", "1.1.1.1", 50000, 443, FlagSYN, 0)[:54-14], 0)
	if !ok || p.Proto != ProtoTCP || p.SPort != 50000 || p.DPort != 443 || p.Flags != FlagSYN || p.Len != 40 {
		t.Fatalf("ipv4: %+v %v", p, ok)
	}
	b := ipv6UDP("2001:db8::1", "2001:db8::2", 5353, 53, 100)
	p, ok = ParseRaw(b[:60], len(b)) // cut short: the length still comes from the header
	if !ok || p.Proto != ProtoUDP || p.DPort != 53 || p.Len != 148 {
		t.Fatalf("ipv6: %+v %v", p, ok)
	}
	eth := append(make([]byte, 12), 0x81, 0x00, 0, 1, 0x08, 0x00) // one VLAN tag
	eth = append(eth, ipv4TCP("10.0.0.2", "1.1.1.1", 1, 2, 0, 10)...)
	p, ok = ParseEthernet(eth, 0)
	if !ok || p.SPort != 1 || p.Len != 50 {
		t.Fatalf("ethernet: %+v %v", p, ok)
	}
	if _, ok := ParseRaw([]byte{0x45, 0, 0}, 0); ok {
		t.Fatal("a cut header must not parse")
	}
}

func TestTable(t *testing.T) {
	tb := NewTable()
	now := time.Unix(1_700_000_000, 0)
	syn, _ := ParseRaw(ipv4TCP("10.0.0.2", "1.1.1.1", 50000, 443, FlagSYN, 0), 0)
	tb.Add(syn, Out, now)
	ack, _ := ParseRaw(ipv4TCP("1.1.1.1", "10.0.0.2", 443, 50000, FlagSYN|FlagACK, 960), 0)
	tb.Add(ack, In, now.Add(time.Second))
	other, _ := ParseRaw(ipv4TCP("10.0.0.2", "9.9.9.9", 50001, 22, FlagSYN, 0), 0)
	tb.Add(other, Out, now)
	flows, rest := tb.Take(1, now.Add(2*time.Second), func(f *Flow) { f.Program = "curl" })
	if len(flows) != 1 || rest.PktsOut != 1 {
		t.Fatalf("take: %+v rest %+v", flows, rest)
	}
	f := flows[0]
	if f.Remote.Port() != 443 || f.Total.BytesIn != 1000 || f.Total.BytesOut != 40 || f.Started != StartedHere || f.Program != "curl" {
		t.Fatalf("flow: %+v", f)
	}
	if name, port, _ := Service(f.Key, f.Started); name != "https" || port != 443 {
		t.Fatalf("service: %s %d", name, port)
	}
	if flows, _ := tb.Take(0, now.Add(3*time.Second), nil); len(flows) != 0 {
		t.Fatalf("nothing new must come again: %+v", flows)
	}
	if s := tb.Series(now.Unix() - 1); len(s) != 2 || s[0].BytesOut != 80 || s[1].BytesIn != 1000 {
		t.Fatalf("series: %+v", s)
	}
	tb.Take(0, now.Add(10*time.Minute), nil)
	if st := tb.Stats(); st.Flows != 0 || st.Packets != 3 {
		t.Fatalf("idle connections must be forgotten: %+v", st)
	}
}

func TestTableMax(t *testing.T) {
	tb := NewTable()
	tb.Max = 1
	now := time.Now()
	a, _ := ParseRaw(ipv4TCP("10.0.0.2", "1.1.1.1", 1, 443, FlagSYN, 0), 0)
	b, _ := ParseRaw(ipv4TCP("10.0.0.2", "1.1.1.2", 1, 443, FlagSYN, 0), 0)
	tb.Add(a, Out, now)
	tb.Add(b, Out, now)
	flows, rest := tb.Take(0, now, nil)
	if len(flows) != 1 || rest.BytesOut != 40 {
		t.Fatalf("over Max must be counted, not kept: %d %+v", len(flows), rest)
	}
}

func TestSetAndList(t *testing.T) {
	ps, bad, err := ParseList(strings.NewReader("# list\n1.2.3.4\n10.0.0.0/8 ; private\n192.168.1.10-192.168.1.20,x\nnonsense\n2001:db8::/32\n"))
	if err != nil || bad != 1 {
		t.Fatalf("parse: %v bad=%d", err, bad)
	}
	s := NewSet(ps)
	for addr, want := range map[string]bool{"1.2.3.4": true, "1.2.3.5": false, "10.200.1.1": true, "192.168.1.15": true,
		"192.168.1.21": false, "2001:db8:1::1": true, "2001:db9::1": false} {
		if got := s.Contains(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: %v", addr, got)
		}
	}
	if r := rangePrefixes(netip.MustParseAddr("10.0.0.0"), netip.MustParseAddr("10.0.0.255")); len(r) != 1 || r[0].Bits() != 24 {
		t.Fatalf("range: %v", r)
	}
	if ScopeOf(netip.MustParseAddr("100.64.1.1")) != ScopeLocal || ScopeOf(netip.MustParseAddr("8.8.8.8")) != ScopePublic {
		t.Fatal("scope")
	}
}

func TestFilter(t *testing.T) {
	m, err := Filter{Protos: []string{"tcp"}, Ports: []string{"400-500"}, Hosts: []string{"1.1.1.0/24"}}.Compile()
	if err != nil {
		t.Fatal(err)
	}
	p, _ := ParseRaw(ipv4TCP("10.0.0.2", "1.1.1.1", 50000, 443, 0, 0), 0)
	q, _ := ParseRaw(ipv4TCP("10.0.0.2", "1.1.1.1", 50000, 22, 0, 0), 0)
	if !m.Match(p) || m.Match(q) {
		t.Fatal("match")
	}
	for _, bad := range []Filter{{IP: 5}, {Protos: []string{"quic"}}, {Ports: []string{"0"}}, {Ports: []string{"9-1"}}, {Hosts: []string{"x"}}} {
		if _, err := bad.Compile(); err == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
}

func TestPcapRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w, err := NewPcapWriter(&buf, 96)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 5000)
	w.Write(now, ipv4TCP("10.0.0.2", "1.1.1.1", 50000, 443, FlagSYN, 500), 0)
	w.Write(now, ipv6UDP("2001:db8::1", "2001:db8::2", 5353, 53, 10), 0)
	res, err := Import(&buf, LocalSet([]netip.Addr{netip.MustParseAddr("10.0.0.2")}), 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Packets != 2 || res.Skipped != 0 {
		t.Fatalf("import: %+v", res)
	}
	flows, _ := res.Table.Take(0, now, nil)
	if len(flows) != 2 {
		t.Fatalf("flows: %+v", flows)
	}
	for _, f := range flows {
		if f.Proto == ProtoTCP && (f.Total.BytesOut != 540 || f.Local.Addr().String() != "10.0.0.2") {
			t.Fatalf("tcp flow: %+v", f)
		}
	}
	if _, err := NewPcapReader(strings.NewReader("not a pcap file at all..")); err == nil {
		t.Fatal("garbage must be refused")
	}
	svcOnce.Do(loadServices)
	if n := len(svcTCP) + len(svcUDP); n < 10000 {
		t.Fatalf("services: %d", n)
	}
}

// TestTableOpen: the open connections that carried nothing since the last Take, the busiest first,
// without what skip names and what Take forgets - and Take counts as before.
func TestTableOpen(t *testing.T) {
	tb := NewTable()
	now := time.Now()
	local := netip.MustParseAddr("203.0.113.5")
	add := func(port uint16, n int, at time.Time, flags uint8) {
		tb.Add(Packet{Len: n, Proto: ProtoTCP, Src: netip.MustParseAddr("198.51.100.7"), Dst: local, SPort: port, DPort: 443, Flags: flags}, In, at)
	}
	add(1, 100, now.Add(-5*time.Second), FlagACK)
	add(2, 9000, now.Add(-5*time.Second), FlagACK)
	add(3, 500, now.Add(-3*time.Minute), FlagACK)  // idle too long: forgotten
	add(4, 700, now.Add(-30*time.Second), FlagFIN) // ended
	if open := tb.Open(10, now, nil, nil); len(open) != 0 {
		t.Fatalf("before a Take everything is busy: %v", open)
	}
	if taken, _ := tb.Take(0, now, nil); len(taken) != 4 {
		t.Fatalf("taken %d", len(taken))
	}
	add(1, 50, now, FlagACK)
	labelled := 0
	open := tb.Open(10, now, func(k Key) bool { return false }, func(*Flow) { labelled++ })
	if len(open) != 1 || open[0].Remote.Port() != 2 || open[0].Delta != (Counts{}) || open[0].Total.BytesIn != 9000 || labelled != 1 {
		t.Fatalf("open: %+v (labelled %d)", open, labelled)
	}
	if open = tb.Open(10, now, func(k Key) bool { return k.Remote.Port() == 2 }, nil); len(open) != 0 {
		t.Fatalf("skipped: %+v", open)
	}
	if taken, _ := tb.Take(0, now, nil); len(taken) != 1 || taken[0].Delta.BytesIn != 50 {
		t.Fatalf("Take after Open: %+v", taken)
	}
}
