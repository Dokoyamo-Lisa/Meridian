//go:build linux

package sniff

import (
	"context"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
)

// TestCaptureLoopback reads real packets from the loopback interface. It needs CAP_NET_RAW: run it
// as root, or in a network namespace of its own (unshare -rn sh -c 'ip link set lo up; go test ...').
func TestCaptureLoopback(t *testing.T) {
	lo, err := net.InterfaceByName("lo")
	if err != nil || lo.Flags&net.FlagUp == 0 {
		t.Skip("no loopback interface that is up")
	}
	var seen atomic.Int64
	var outgoing atomic.Int64
	var drops atomic.Uint64
	tb := netmon.NewTable()
	c, err := openCapture(t.Context(), lo.Index, "lo", func(ts time.Time, pkttype uint8, et uint16, data []byte, wire int) {
		p, ok := netmon.ParseL3(et, data, wire)
		if !ok || p.Proto != netmon.ProtoUDP || p.DPort != 47999 {
			return
		}
		seen.Add(1)
		d := netmon.In
		if pkttype == pktOutgoing {
			outgoing.Add(1)
			d = netmon.Out
		}
		tb.Add(p, d, ts)
	}, &drops)
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skip("needs CAP_NET_RAW")
		}
		t.Fatal(err)
	}
	defer c.close()
	ln, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:47999")))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := net.Dial("udp", "127.0.0.1:47999")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for range 20 {
		conn.Write(make([]byte, 1000))
	}
	deadline := time.Now().Add(3 * time.Second)
	for seen.Load() < 40 && time.Now().Before(deadline) { // loopback: each one out and in
		time.Sleep(20 * time.Millisecond)
	}
	if seen.Load() < 40 || outgoing.Load() < 20 {
		t.Fatalf("seen %d packets, %d outgoing", seen.Load(), outgoing.Load())
	}
	flows, _ := tb.Take(0, time.Now(), nil)
	var bytes uint64
	for _, f := range flows {
		bytes += f.Total.BytesOut
	}
	if bytes != 20*1028 { // 1000 + UDP 8 + IPv4 20, whole although only 256 were kept
		t.Fatalf("bytes out %d", bytes)
	}
}

// TestMonitorEndToEnd runs the monitor on loopback, then a recording, through its public face.
func TestMonitorEndToEnd(t *testing.T) {
	if _, err := net.InterfaceByName("lo"); err != nil {
		t.Skip("no loopback")
	}
	dir := t.TempDir()
	var got []byte
	done := make(chan struct{})
	m := New(dir, func(_ context.Context, id string, off int64, data []byte, end bool) error {
		if off != int64(len(got)) {
			t.Errorf("piece at %d, have %d", off, len(got))
		}
		got = append(got, data...)
		if end {
			close(done)
		}
		return nil
	})
	defer m.Close()
	m.Apply(proto.NetMonSettings{On: true, Ifaces: []string{"lo"}, Programs: true})
	if l := m.Live(true); l.Error != "" {
		if strings.Contains(l.Error, "not permitted") {
			t.Skip("needs CAP_NET_RAW")
		}
		t.Fatal(l.Error)
	}
	id := strings.Repeat("ab", 16)
	if err := m.StartCapture(proto.NetCaptureArgs{ID: id, Seconds: 2, MaxBytes: 1 << 20, Snap: 96,
		Filter: proto.NetFilter{Ports: []string{"47998"}}}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:47998")))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, _ := net.Dial("udp", "127.0.0.1:47998")
	defer conn.Close()
	for range 10 {
		conn.Write([]byte("hello"))
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	live := m.Live(true)
	var found bool
	for _, f := range live.Flows {
		if strings.HasSuffix(f.R, ":47998") && f.P == "udp" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no flow to 47998 in %+v", live.Flows)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the recording never went up")
	}
	res, err := netmon.Import(strings.NewReader(string(got)), nil, 0)
	if err != nil || res.Packets < 10 {
		t.Fatalf("recording: %v %+v", err, res)
	}
	if b := m.TakeBatch(); b == nil || len(b.Hosts) == 0 || len(b.Services) == 0 {
		t.Fatalf("batch: %+v", b)
	}
	if files, _ := os.ReadDir(dir + "/captures"); len(files) != 0 {
		t.Fatalf("an uploaded recording must be removed: %v", files)
	}
}
