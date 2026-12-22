package health

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"meridian/internal/agent/protect"
	"meridian/internal/proto"
)

// sock is one socket from /proc/net.
type sock struct {
	net    string // tcp | udp
	local  netip.AddrPort
	remote netip.AddrPort
	state  string // hex: 0A = TCP listening, 01 = established, 07 = UDP unconnected
	inode  uint64
}

const (
	maxSockets   = 20000   // connections the check keeps from one scan
	maxSockLines = 2000000 // lines it reads from each /proc/net file at most
	maxFDs       = 200000  // file descriptors it looks at to find a connection's program
)

// readSockets reads /proc/net/{tcp,tcp6,udp,udp6} line by line and keeps the sockets the check looks
// at: TCP connections to mining pool ports, and those of want (inodes). A busy server has hundreds of
// thousands of connections; none of the others is ever held in memory. whole: nothing was left out.
func (m *Monitor) readSockets(want map[uint64]*proc) (out []sock, whole bool) {
	whole = true
	for _, f := range []struct{ file, net string }{{"tcp", "tcp"}, {"tcp6", "tcp"}} {
		fh, err := os.Open(m.path(filepath.Join("proc", "net", f.file)))
		if err != nil {
			whole = whole && f.file == "tcp6"
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 4096), 4096)
		for n := 0; sc.Scan() && n < maxSockLines; n++ {
			if n == 0 {
				continue // the header
			}
			x := strings.Fields(sc.Text())
			if len(x) < 10 {
				continue
			}
			if x[3] != "01" {
				continue // established connections only
			}
			_, p, _ := strings.Cut(x[2], ":")
			if port, err := strconv.ParseUint(p, 16, 16); err != nil || !slices.Contains(poolPorts, uint16(port)) {
				if ino, err := strconv.ParseUint(x[9], 10, 64); err != nil || want[ino] == nil {
					continue
				}
			}
			local, ok1 := parseHexAddr(x[1])
			remote, ok2 := parseHexAddr(x[2])
			inode, err := strconv.ParseUint(x[9], 10, 64)
			if !ok1 || !ok2 || err != nil {
				continue
			}
			out = append(out, sock{net: f.net, local: local, remote: remote, state: x[3], inode: inode})
			if len(out) == maxSockets {
				fh.Close()
				return out, false
			}
		}
		whole = whole && sc.Err() == nil
		fh.Close()
	}
	return out, whole
}

// parseHexAddr reads "0100007F:0016": the address in the kernel's byte order, 32 bits at a time.
func parseHexAddr(s string) (netip.AddrPort, bool) {
	a, p, ok := strings.Cut(s, ":")
	if !ok {
		return netip.AddrPort{}, false
	}
	port, err := strconv.ParseUint(p, 16, 16)
	if err != nil {
		return netip.AddrPort{}, false
	}
	raw, err := hex.DecodeString(a)
	if err != nil || (len(raw) != 4 && len(raw) != 16) {
		return netip.AddrPort{}, false
	}
	for i := 0; i+4 <= len(raw); i += 4 { // each 32-bit word is little-endian
		raw[i], raw[i+1], raw[i+2], raw[i+3] = raw[i+3], raw[i+2], raw[i+1], raw[i]
	}
	addr, _ := netip.AddrFromSlice(raw)
	return netip.AddrPortFrom(addr.Unmap(), uint16(port)), true
}

// poolPorts are ports crypto-mining pools take connections on.
var poolPorts = []uint16{3333, 3334, 3335, 3336, 3357, 4444, 5555, 5588, 6666, 7777, 9999, 10128, 10343, 14433, 14444,
	20128, 20580, 45560, 45700}

// ephemeral is the range the kernel picks client ports from: an unconnected UDP socket there is a
// program sending, not a service listening.
func (m *Monitor) ephemeral() (int, int) {
	b, err := readSmall(m.path("proc/sys/net/ipv4/ip_local_port_range"), 64)
	if err == nil {
		f := strings.Fields(string(b))
		if len(f) == 2 {
			lo, err1 := strconv.Atoi(f[0])
			hi, err2 := strconv.Atoi(f[1])
			if err1 == nil && err2 == nil && lo > 0 && hi >= lo {
				return lo, hi
			}
		}
	}
	return 32768, 60999
}

// checkSockets looks for shells driven from outside and for connections to mining pool ports. Such a port
// alone says nothing - other services use the same numbers - so it counts only for a program that is a
// miner by its name or command line, or that has something else against it (scan.odd). A connection others
// made to a port that listens here never counts: its far port is whatever the visitor's system picked.
func (sc *scan) checkSockets() {
	shells := sc.shellSockets()
	socks, whole := sc.m.readSockets(shells)
	if !whole {
		sc.cover("connections", "not every connection could be read")
	}
	var pools []sock
	need := map[uint64]bool{}
	serving := map[uint16]bool{} // TCP ports that listen here, whatever the address
	for _, p := range sc.ports {
		if p.proto == "tcp" {
			serving[uint16(p.num)] = true //nolint:gosec // a port
		}
	}
	sc.checkShells(shells, socks, serving)
	for _, s := range socks {
		if !slices.Contains(poolPorts, s.remote.Port()) || serving[s.local.Port()] || s.remote.Addr().IsLoopback() {
			continue
		}
		pools = append(pools, s)
		need[s.inode] = true
	}
	if len(pools) == 0 {
		return
	}
	owners := sc.socketOwners(need)
	for _, s := range pools {
		p := owners[s.inode]
		if p == nil || sc.isOwn(p) {
			continue // Meridian's own (users' traffic goes anywhere), or gone
		}
		name := nz(p.comm, filepath.Base(p.exe))
		sev, why := proto.SevCritical, ""
		sc.calls[p] = "it is connected to a mining pool port (" + s.remote.String() + ")"
		if seen := sc.miners[p]; seen != nil {
			seen.linked = true
		} else {
			if sc.odd[p] == "" || !protect.Public(s.remote.Addr()) {
				continue
			}
			sev, why = proto.SevHigh, " The program also "+sc.odd[p]+"."
		}
		sc.last(proto.Finding{Key: "pool:" + strings.ToLower(name), Kind: proto.FindMiner, Severity: sev,
			Title:  name + " is connected to a mining pool port",
			Detail: fmt.Sprintf("%s, connected to %s - a port crypto-mining pools use.%s", sc.describe(p), s.remote, why), Fix: stopFix(p),
			Evidence: sc.evidence(p, []string{"connected to " + s.remote.String()})})
	}
}

// socketOwners finds the processes holding the given sockets, through /proc/<pid>/fd: those of
// every program but Meridian's cores - Xray may hold tens of thousands of connections.
func (sc *scan) socketOwners(need map[uint64]bool) map[uint64]*proc {
	out := map[uint64]*proc{}
	budget := maxFDs
	for _, p := range sc.procs {
		if len(out) == len(need) {
			break
		}
		if p.kthread || sc.isCore(p) {
			continue
		}
		dir := sc.m.path(filepath.Join("proc", strconv.Itoa(p.pid), "fd"))
		fds, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if budget--; budget < 0 {
				sc.cover("connections", "too many open files to find every connection's program")
				return out
			}
			link, err := os.Readlink(filepath.Join(dir, fd.Name()))
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			ino, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]"), 10, 64)
			if err == nil && need[ino] && out[ino] == nil {
				out[ino] = p
			}
		}
	}
	return out
}
