package netmon

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Filter limits what a capture keeps: everything when empty. The parts all have to match; within
// one part any entry does.
type Filter struct {
	IP     int      `json:"ip,omitempty"`     // 4 or 6 (0: both)
	Protos []string `json:"protos,omitempty"` // tcp, udp, icmp, icmpv6, arp, gre, esp, sctp
	Ports  []string `json:"ports,omitempty"`  // "443" or "8000-8100", either side
	Hosts  []string `json:"hosts,omitempty"`  // addresses or CIDR ranges, either side
	// Not turns it round: keep what does NOT match
	Not bool `json:"not,omitempty"`
}

// Limits for a Filter.
const (
	MaxFilterEntries = 64
)

// Matcher is a checked Filter, ready to test packets.
type Matcher struct {
	ip     int
	protos map[uint8]bool
	ports  [][2]uint16
	hosts  *Set
	not    bool
	empty  bool
}

// Compile checks f and makes it a Matcher; the error says what to change.
func (f Filter) Compile() (*Matcher, error) {
	m := &Matcher{ip: f.IP, not: f.Not}
	if f.IP != 0 && f.IP != 4 && f.IP != 6 {
		return nil, fmt.Errorf("IP version must be 4, 6 or empty for both")
	}
	if len(f.Protos) > MaxFilterEntries || len(f.Ports) > MaxFilterEntries || len(f.Hosts) > MaxFilterEntries {
		return nil, fmt.Errorf("a filter takes at most %d protocols, ports and addresses each", MaxFilterEntries)
	}
	for _, p := range f.Protos {
		n, ok := ProtoNumber(strings.ToLower(strings.TrimSpace(p)))
		if !ok {
			return nil, fmt.Errorf("unknown protocol %q - use tcp, udp, icmp, icmpv6, arp, gre, esp or sctp", p)
		}
		if m.protos == nil {
			m.protos = map[uint8]bool{}
		}
		m.protos[n] = true
	}
	for _, p := range f.Ports {
		r, err := parsePortRange(p)
		if err != nil {
			return nil, err
		}
		m.ports = append(m.ports, r)
	}
	var hosts []netip.Prefix
	for _, h := range f.Hosts {
		ps, ok := ParseEntry(h)
		if !ok {
			return nil, fmt.Errorf("%q is not an address or a range like 10.0.0.0/8", h)
		}
		hosts = append(hosts, ps...)
	}
	if len(hosts) > 0 {
		m.hosts = NewSet(hosts)
	}
	m.empty = f.IP == 0 && m.protos == nil && m.ports == nil && m.hosts == nil
	return m, nil
}

func parsePortRange(s string) ([2]uint16, error) {
	s = strings.TrimSpace(s)
	a, b, isRange := strings.Cut(s, "-")
	lo, err := strconv.ParseUint(strings.TrimSpace(a), 10, 16)
	hi := lo
	if err == nil && isRange {
		hi, err = strconv.ParseUint(strings.TrimSpace(b), 10, 16)
	}
	if err != nil || lo < 1 || hi < lo {
		return [2]uint16{}, fmt.Errorf("%q is not a port (1-65535) or a range like 8000-8100", s)
	}
	return [2]uint16{uint16(lo), uint16(hi)}, nil
}

// Empty says whether the matcher keeps everything.
func (m *Matcher) Empty() bool { return m == nil || (m.empty && !m.not) }

// Match says whether the capture keeps p.
func (m *Matcher) Match(p Packet) bool {
	if m == nil {
		return true
	}
	return m.match(p) != m.not
}

func (m *Matcher) match(p Packet) bool {
	if m.empty {
		return true
	}
	switch m.ip {
	case 4:
		if !p.Src.Is4() {
			return false
		}
	case 6:
		if !p.Src.Is6() {
			return false
		}
	}
	if m.protos != nil && !m.protos[p.Proto] {
		return false
	}
	if m.ports != nil {
		if !HasPorts(p.Proto) {
			return false
		}
		hit := false
		for _, r := range m.ports {
			if (p.SPort >= r[0] && p.SPort <= r[1]) || (p.DPort >= r[0] && p.DPort <= r[1]) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	if m.hosts != nil && !m.hosts.Contains(p.Src) && !m.hosts.Contains(p.Dst) {
		return false
	}
	return true
}
