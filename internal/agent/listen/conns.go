package listen

import (
	"bufio"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// Conn is one TCP or UDP socket of any state: a listener, a connection, a socket that sends.
type Conn struct {
	Proto  string // tcp | udp
	Local  netip.AddrPort
	Remote netip.AddrPort // unspecified for listeners and unconnected UDP sockets
	Inode  uint64         // 0: the kernel's own (a connection closing, WireGuard)
}

// Conns lists every TCP and UDP socket on the host, at most max of them (0: 200 000).
func (s Scanner) Conns(max int) []Conn {
	if max <= 0 {
		max = 200000
	}
	var out []Conn
	for _, f := range []struct{ file, proto string }{{"tcp", "tcp"}, {"tcp6", "tcp"}, {"udp", "udp"}, {"udp6", "udp"}} {
		fh, err := os.Open(s.path("proc", "net", f.file))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 4096), 4096)
		for n := 0; sc.Scan() && n < maxLines && len(out) < max; n++ {
			if n == 0 {
				continue
			}
			x := strings.Fields(sc.Text())
			if len(x) < 10 {
				continue
			}
			local, ok1 := parseHexAddr(x[1])
			remote, ok2 := parseHexAddr(x[2])
			inode, err := strconv.ParseUint(x[9], 10, 64)
			if !ok1 || !ok2 || err != nil {
				continue
			}
			out = append(out, Conn{Proto: f.proto, Local: local, Remote: remote, Inode: inode})
		}
		fh.Close()
	}
	return out
}

// Owner finds the program of one process (for callers that know the PID).
func (s Scanner) Owner(pid int) Owner { return s.owner(pid) }
