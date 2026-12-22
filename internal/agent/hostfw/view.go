package hostfw

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// View is the host's rules with the way packets take: which interface the internet is behind, and which
// one leads to an address.
type View struct {
	*Rules
	In4, In6 string // the interface of the default route ("" = none)
	routes   []route
}

type route struct {
	to    netip.Prefix
	iface string
}

// NewView adds the routes from a /proc (root is "/" on a host).
func NewView(rs *Rules, root string) *View {
	v := &View{Rules: rs}
	each := func(file string, f func([]string)) {
		fh, err := os.Open(filepath.Join(root, "proc", "net", file))
		if err != nil {
			return
		}
		defer fh.Close()
		sc := bufio.NewScanner(fh)
		for n := 0; sc.Scan() && n < 20000; n++ {
			f(strings.Fields(sc.Text()))
		}
	}
	each("route", func(f []string) { // Iface Destination Gateway Flags RefCnt Use Metric Mask
		if len(f) < 8 || f[0] == "Iface" {
			return
		}
		to, ok1 := le4(f[1])
		mask, ok2 := le4(f[7])
		if !ok1 || !ok2 {
			return
		}
		bits := 0
		for m := binary.BigEndian.Uint32(mask.AsSlice()); m&(1<<31) != 0; m <<= 1 {
			bits++
		}
		if bits == 0 {
			if v.In4 == "" {
				v.In4 = f[0]
			}
			return
		}
		v.routes = append(v.routes, route{netip.PrefixFrom(to, bits), f[0]})
	})
	each("ipv6_route", func(f []string) { // destination length source length gateway metric refcnt use flags iface
		if len(f) < 10 {
			return
		}
		raw, err := hex.DecodeString(f[0])
		bits, err2 := strconv.ParseUint(f[1], 16, 8)
		to, ok := netip.AddrFromSlice(raw)
		if err != nil || err2 != nil || !ok || bits > 128 || f[9] == "lo" {
			return
		}
		if bits == 0 {
			if v.In6 == "" {
				v.In6 = f[9]
			}
			return
		}
		v.routes = append(v.routes, route{netip.PrefixFrom(to, int(bits)), f[9]})
	})
	return v
}

func le4(s string) (netip.Addr, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 4 {
		return netip.Addr{}, false
	}
	return netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]}), true
}

func (v *View) in(v6 bool) string {
	if v6 {
		return v.In6
	}
	return v.In4
}

// Port says whom the host's rules let connect to a port of its own, over the families it listens on.
func (v *View) Port(proto string, port int, v4, v6 bool) Answer {
	if v == nil {
		return Answer{State: Unknown}
	}
	var as []Answer
	for _, six := range []bool{false, true} {
		if six && !v6 || !six && !v4 {
			continue
		}
		as = append(as, v.Who(Question{Proto: proto, Port: port, V6: six, In: v.in(six)}))
	}
	if len(as) == 0 {
		return Answer{State: Unknown}
	}
	return Widest(as...)
}

// Pass says whom the rules let through to where a published port leads.
func (v *View) Pass(p Published) Answer {
	if v == nil {
		return Answer{State: Unknown}
	}
	out, bits := "", -1
	for _, r := range v.routes {
		if r.to.Contains(p.To.Addr()) && r.to.Bits() > bits {
			out, bits = r.iface, r.to.Bits()
		}
	}
	return v.Who(Question{Proto: p.Proto, Port: int(p.To.Port()), V6: p.V6, Dst: p.To.Addr(), In: v.in(p.V6), Out: out, Forward: true})
}
