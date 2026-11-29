// Package listen finds what listens on this host: every TCP socket waiting for connections and every
// unconnected UDP socket on an address others can reach, with the program that holds it - its name,
// the systemd unit (or OpenRC service) it runs in and its user. The port policy is built from it: a
// port the supervisor approved stays open only while the same program, in the same unit, serves it.
// It only reads /proc.
package listen

import (
	"bufio"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"net/netip"
)

// Socket is one listening socket.
type Socket struct {
	Proto string // tcp | udp
	Addr  netip.Addr
	Port  int
	UID   int
	Inode uint64
}

// Owner is the program holding a socket.
type Owner struct {
	PID     int
	Program string // the executable's file name (sshd, xray ...); its comm when that cannot be read
	Unit    string // the systemd unit or OpenRC service it runs in ("ssh.service"); "" = none known
}

// Listener is a socket and its owner (Owner is empty for a kernel socket: WireGuard, or a socket whose
// process could not be found).
type Listener struct {
	Socket
	Owner
}

// Scanner reads a /proc. Root is "/" on a host; tests give a directory laid out the same way.
type Scanner struct {
	Root string
	// Ephemeral is the range the kernel picks client ports from (0, 0 = read it): an unconnected UDP
	// socket there is a program sending, not a service.
	EphLo, EphHi int
}

const (
	maxLines = 2000000 // lines read from each /proc/net file at most
	maxFDs   = 200000  // file descriptors looked at to find the owners
	maxOut   = 4096    // sockets kept
)

func (s Scanner) path(p ...string) string {
	return filepath.Join(append([]string{nz(s.Root, "/")}, p...)...)
}

func nz(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// Sockets lists the listening sockets others can reach (loopback ones left out).
func (s Scanner) Sockets() []Socket {
	lo, hi := s.EphLo, s.EphHi
	if lo == 0 && hi == 0 {
		lo, hi = s.ephemeral()
	}
	var out []Socket
	for _, f := range []struct{ file, proto string }{{"tcp", "tcp"}, {"tcp6", "tcp"}, {"udp", "udp"}, {"udp6", "udp"}} {
		fh, err := os.Open(s.path("proc", "net", f.file))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 4096), 4096)
		for n := 0; sc.Scan() && n < maxLines && len(out) < maxOut; n++ {
			if n == 0 {
				continue
			}
			x := strings.Fields(sc.Text())
			if len(x) < 10 {
				continue
			}
			if (f.proto == "tcp" && x[3] != "0A") || (f.proto == "udp" && x[3] != "07") {
				continue
			}
			local, ok1 := parseHexAddr(x[1])
			remote, ok2 := parseHexAddr(x[2])
			uid, err1 := strconv.Atoi(x[7])
			inode, err2 := strconv.ParseUint(x[9], 10, 64)
			if !ok1 || !ok2 || err1 != nil || err2 != nil || local.Port() == 0 {
				continue
			}
			if f.proto == "udp" && (remote.Port() != 0 || !remote.Addr().IsUnspecified()) {
				continue // a connected UDP socket talks to one peer: a client
			}
			a := local.Addr()
			if a.IsLoopback() || (a.Is6() && a.IsLinkLocalUnicast()) {
				continue
			}
			port := int(local.Port())
			if f.proto == "udp" && a.IsUnspecified() && port >= lo && port <= hi && inode != 0 {
				// a client's socket in the ephemeral range - unless nothing owns it (WireGuard)
				continue
			}
			out = append(out, Socket{Proto: f.proto, Addr: a, Port: port, UID: uid, Inode: inode})
		}
		fh.Close()
	}
	return out
}

func (s Scanner) ephemeral() (int, int) {
	b, err := os.ReadFile(s.path("proc", "sys", "net", "ipv4", "ip_local_port_range"))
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
	for i := 0; i+4 <= len(raw); i += 4 {
		raw[i], raw[i+1], raw[i+2], raw[i+3] = raw[i+3], raw[i+2], raw[i+1], raw[i]
	}
	addr, _ := netip.AddrFromSlice(raw)
	return netip.AddrPortFrom(addr.Unmap(), uint16(port)), true
}

// Owners finds the programs holding the sockets with these inodes.
func (s Scanner) Owners(inodes []uint64) map[uint64]Owner {
	want := map[uint64]bool{}
	for _, i := range inodes {
		if i != 0 {
			want[i] = true
		}
	}
	out := map[uint64]Owner{}
	if len(want) == 0 {
		return out
	}
	procs, _ := os.ReadDir(s.path("proc"))
	seen := 0
	for _, d := range procs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fds, err := os.ReadDir(s.path("proc", d.Name(), "fd"))
		if err != nil {
			continue
		}
		var o *Owner
		for _, fd := range fds {
			if seen++; seen > maxFDs {
				return out
			}
			l, err := os.Readlink(s.path("proc", d.Name(), "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(l, "socket:[") {
				continue
			}
			ino, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(l, "socket:["), "]"), 10, 64)
			if err != nil || !want[ino] {
				continue
			}
			if _, done := out[ino]; done {
				continue // the first process found holds it (a parent before its forks, mostly)
			}
			if o == nil {
				x := s.owner(pid)
				o = &x
			}
			out[ino] = *o
		}
		if len(out) == len(want) {
			break
		}
	}
	return out
}

func (s Scanner) owner(pid int) Owner {
	id := strconv.Itoa(pid)
	o := Owner{PID: pid}
	if exe, err := os.Readlink(s.path("proc", id, "exe")); err == nil {
		exe = strings.TrimSuffix(exe, " (deleted)") // a program upgraded while it runs
		o.Program = filepath.Base(exe)
	}
	if o.Program == "" || o.Program == "." || o.Program == "/" {
		b, _ := os.ReadFile(s.path("proc", id, "comm"))
		o.Program = strings.TrimSpace(string(b))
	}
	o.Program = clean(o.Program)
	if b, err := os.ReadFile(s.path("proc", id, "cgroup")); err == nil {
		o.Unit = unitOf(string(b))
	}
	return o
}

// unitOf takes the unit from a /proc/<pid>/cgroup: the last path element that is a systemd unit
// ("/system.slice/ssh.service" -> ssh.service), or an OpenRC service ("/openrc.sshd" -> sshd).
func unitOf(cg string) string {
	best := ""
	for _, line := range strings.Split(cg, "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		// cgroup v2 ("0::/...") is the truth; v1's name=systemd hierarchy otherwise
		v2 := parts[0] == "0"
		if !v2 && parts[1] != "name=systemd" {
			continue
		}
		if !v2 && best != "" {
			continue
		}
		for _, el := range slices.Backward(strings.Split(parts[2], "/")) {
			u := ""
			switch {
			case strings.HasSuffix(el, ".service"), strings.HasSuffix(el, ".socket"), strings.HasSuffix(el, ".scope"):
				u = el
			case strings.HasPrefix(el, "openrc."):
				u = strings.TrimPrefix(el, "openrc.")
			}
			if u != "" {
				best = clean(u)
				break
			}
		}
	}
	return best
}

// clean keeps a name to printable ASCII without spaces, at most 64 bytes.
func clean(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s) && len(b) < 64; i++ {
		if c := s[i]; c > 32 && c < 127 {
			b = append(b, c)
		}
	}
	return string(b)
}

// Scan lists the listeners with their owners, ordered by protocol, port and address.
func (s Scanner) Scan() []Listener {
	socks := s.Sockets()
	inodes := make([]uint64, 0, len(socks))
	for _, k := range socks {
		inodes = append(inodes, k.Inode)
	}
	owners := s.Owners(inodes)
	out := make([]Listener, 0, len(socks))
	for _, k := range socks {
		out = append(out, Listener{Socket: k, Owner: owners[k.Inode]})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Proto != out[j].Proto {
			return out[i].Proto < out[j].Proto
		}
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Addr.Less(out[j].Addr)
	})
	return out
}

// Fingerprint says what Sockets found, cheaply comparable: the owners are looked up again only when
// it changes.
func Fingerprint(socks []Socket) string {
	keys := make([]string, 0, len(socks))
	for _, k := range socks {
		keys = append(keys, k.Proto+" "+k.Addr.String()+" "+strconv.Itoa(k.Port)+" "+strconv.FormatUint(k.Inode, 10))
	}
	sort.Strings(keys)
	return strings.Join(keys, "\n")
}
