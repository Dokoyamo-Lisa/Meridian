// Package listen finds what listens on this host: every TCP socket waiting for connections and every
// unconnected UDP socket on an address others can reach, with the program that holds it - its name,
// the systemd unit (or OpenRC service) it runs in and its user. The port policy is built from it: a
// port the supervisor approved stays open only while the same program, in the same unit, serves it.
// It only reads /proc.
package listen

import (
	"bufio"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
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
	// V6Only: a socket on :: that takes no IPv4 connections (known over netlink only)
	V6Only bool
}

// rawSocket is a socket as the kernel lists it: who it is connected to tells a service from a client.
type rawSocket struct {
	Socket
	remote netip.AddrPort
}

// Owner is the program holding a socket.
type Owner struct {
	PID     int
	Program string // the executable's file name (sshd, xray ...); its comm when that cannot be read
	Unit    string // the systemd unit or OpenRC service it runs in ("ssh.service"); "" = none known
	Exe     string // the executable's path as the kernel knows it ("" = cannot be read)
	Deleted bool   // ...whose file is gone, or was replaced since
	Start   uint64 // when the process started, in clock ticks since boot: with PID it names one process
	Box     string // the container it runs in: the start of its id, or its name ("" = none)
}

// Origin says what started a program, from the group the kernel keeps it in: container, service, session
// (somebody's sign-in) - or "" when that is not known.
func (o Owner) Origin() string {
	switch {
	case o.Box != "":
		return "container"
	case strings.HasPrefix(o.Unit, "session-") || strings.HasPrefix(o.Unit, "user@"):
		return "session"
	case o.Unit != "" && !strings.HasSuffix(o.Unit, ".scope"):
		return "service"
	}
	return ""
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
	// Loopback lists sockets only this host can reach too
	Loopback bool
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

// Sockets lists the listening sockets others can reach (with Loopback, all of them).
func (s Scanner) Sockets() []Socket {
	out, _ := s.Look()
	return out
}

// Look is Sockets, and whether the list is whole: false when it could not all be read, or was too long.
func (s Scanner) Look() ([]Socket, bool) {
	lo, hi := s.EphLo, s.EphHi
	if lo == 0 && hi == 0 {
		lo, hi = s.ephemeral()
	}
	var raw []rawSocket
	whole := true
	err := errNotAsked
	if nz(s.Root, "/") == "/" {
		raw, err = diagSockets()
	}
	if err != nil {
		raw, whole = s.procSockets(s.path("proc", "net"))
	}
	var out []Socket
	for _, k := range raw {
		if len(out) == maxOut {
			return out, false
		}
		if k.Port == 0 || (k.Proto == "udp" && (k.remote.Port() != 0 || !k.remote.Addr().IsUnspecified())) {
			continue // a connected UDP socket talks to one peer: a client
		}
		if !s.Loopback && (k.Addr.IsLoopback() || (k.Addr.Is6() && k.Addr.IsLinkLocalUnicast())) {
			continue
		}
		if k.Proto == "udp" && k.Addr.IsUnspecified() && k.Port >= lo && k.Port <= hi && k.Inode != 0 {
			// a client's socket in the ephemeral range - unless nothing owns it (WireGuard)
			continue
		}
		out = append(out, k.Socket)
	}
	return out, whole
}

var errNotAsked = errors.New("not this host")

// procSockets reads a /proc/net: another network namespace's, or this host's where the kernel does not answer over netlink.
func (s Scanner) procSockets(dir string) (out []rawSocket, whole bool) {
	whole = true
	v6only := false
	if b, err := os.ReadFile(s.path("proc", "sys", "net", "ipv6", "bindv6only")); err == nil {
		v6only = strings.TrimSpace(string(b)) == "1"
	}
	for _, f := range []struct{ file, proto string }{{"tcp", "tcp"}, {"tcp6", "tcp"}, {"udp", "udp"}, {"udp6", "udp"}} {
		fh, err := os.Open(filepath.Join(dir, f.file))
		if err != nil {
			if !strings.HasSuffix(f.file, "6") {
				whole = false
			}
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 4096), 4096)
		n := 0
		for ; sc.Scan() && n < maxLines && len(out) < 4*maxOut; n++ {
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
			if !ok1 || !ok2 || err1 != nil || err2 != nil {
				continue
			}
			out = append(out, rawSocket{Socket: Socket{Proto: f.proto, Addr: local.Addr(), Port: int(local.Port()), UID: uid, Inode: inode,
				V6Only: v6only && local.Addr().Is6()}, remote: remote})
		}
		if sc.Err() != nil || n >= maxLines || len(out) >= 4*maxOut {
			whole = false
		}
		fh.Close()
	}
	return out, whole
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
	out, _ := s.OwnersSince(nil, inodes)
	return out
}

// OwnersSince is Owners, knowing what an earlier look found: a socket whose process still runs - the same
// one, by when it started - is not looked for again. whole is false when some processes could not be
// looked into, so that a socket without an owner may have one.
func (s Scanner) OwnersSince(known map[uint64]Owner, inodes []uint64) (out map[uint64]Owner, whole bool) {
	want := map[uint64]bool{}
	out, whole = map[uint64]Owner{}, true
	for _, i := range inodes {
		if i == 0 {
			continue
		}
		if o, ok := known[i]; ok && o.PID > 0 && s.started(o.PID) == o.Start && o.Start != 0 {
			out[i] = o
			continue
		}
		want[i] = true
	}
	if len(want) == 0 {
		return out, true
	}
	left := len(want)
	procs, err := os.ReadDir(s.path("proc"))
	if err != nil {
		return out, false
	}
	seen := 0
	for _, d := range procs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fds, err := os.ReadDir(s.path("proc", d.Name(), "fd"))
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				whole = false
			}
			continue
		}
		var o *Owner
		for _, fd := range fds {
			if seen++; seen > maxFDs {
				return out, false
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
			left--
		}
		if left == 0 {
			break
		}
	}
	return out, whole
}

// started is when a process started, in clock ticks since boot (0: it is gone).
func (s Scanner) started(pid int) uint64 {
	b, err := os.ReadFile(s.path("proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0
	}
	l := string(b)
	f := strings.Fields(l[strings.LastIndexByte(l, ')')+1:]) // the name may hold spaces and parentheses
	if len(f) < 20 {
		return 0
	}
	n, _ := strconv.ParseUint(f[19], 10, 64)
	return n
}

func (s Scanner) owner(pid int) Owner {
	id := strconv.Itoa(pid)
	o := Owner{PID: pid, Start: s.started(pid)}
	if exe, err := os.Readlink(s.path("proc", id, "exe")); err == nil {
		exe, o.Deleted = strings.CutSuffix(exe, " (deleted)") // a program upgraded while it runs, or worse
		o.Exe, o.Program = exe, filepath.Base(exe)
	}
	if o.Program == "" || o.Program == "." || o.Program == "/" {
		b, _ := os.ReadFile(s.path("proc", id, "comm"))
		o.Program = strings.TrimSpace(string(b))
	}
	o.Program = clean(o.Program)
	if b, err := os.ReadFile(s.path("proc", id, "cgroup")); err == nil {
		o.Unit, o.Box = unitOf(string(b)), boxOf(string(b))
	}
	return o
}

var (
	boxIDRE  = regexp.MustCompile(`(?:^|[/\-:])([0-9a-f]{64})(?:\.scope)?(?:/|$)`)
	boxLXCRE = regexp.MustCompile(`/lxc(?:\.payload)?[./]([A-Za-z0-9_.-]{1,64})`)
)

// boxOf takes the container from a /proc/<pid>/cgroup: the start of the id Docker, Podman, containerd
// and Kubernetes name its group by, or an LXC container's name. A name others chose is never taken for it.
func boxOf(cg string) string {
	for _, line := range strings.Split(cg, "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		if m := boxIDRE.FindAllStringSubmatch(parts[2], -1); len(m) > 0 {
			return m[len(m)-1][1][:12]
		}
		if m := boxLXCRE.FindStringSubmatch(parts[2]); m != nil {
			return clean(m[1])
		}
	}
	return ""
}

// Inside finds the program that listens at an address inside another network namespace of this host - a
// container's, behind a port the host publishes.
func (s Scanner) Inside(proto string, to netip.AddrPort) (Owner, bool) {
	own, _ := os.Readlink(s.path("proc", "1", "ns", "net"))
	procs, _ := os.ReadDir(s.path("proc"))
	seen := map[string]bool{own: true, "": true}
	for _, d := range procs {
		if _, err := strconv.Atoi(d.Name()); err != nil {
			continue
		}
		ns, _ := os.Readlink(s.path("proc", d.Name(), "ns", "net"))
		if seen[ns] || len(seen) > 200 {
			continue
		}
		seen[ns] = true
		if !s.holds(d.Name(), to.Addr()) {
			continue
		}
		socks, _ := s.procSockets(s.path("proc", d.Name(), "net"))
		var inodes []uint64
		for _, k := range socks {
			if k.Proto == proto && k.Port == int(to.Port()) && (k.Addr.IsUnspecified() || k.Addr == to.Addr()) {
				inodes = append(inodes, k.Inode)
			}
		}
		for _, o := range s.Owners(inodes) {
			return o, true
		}
		return Owner{}, false
	}
	return Owner{}, false
}

// holds says whether a process's network has an address.
func (s Scanner) holds(pid string, a netip.Addr) bool {
	if a.Is6() {
		b, _ := os.ReadFile(s.path("proc", pid, "net", "if_inet6"))
		x := a.As16()
		return strings.Contains(string(b), hex.EncodeToString(x[:]))
	}
	b, _ := os.ReadFile(s.path("proc", pid, "net", "fib_trie"))
	return strings.Contains(string(b), "-- "+a.String()+"\n")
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
