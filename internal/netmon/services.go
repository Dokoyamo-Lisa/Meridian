package netmon

import (
	"bufio"
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

//go:embed services.txt
var servicesTxt string

type svc struct {
	name string
	bad  bool // IANA lists unauthorized use of the port (malware known to use it)
}

var (
	svcOnce sync.Once
	svcTCP  map[uint16]svc
	svcUDP  map[uint16]svc
)

func loadServices() {
	svcTCP, svcUDP = map[uint16]svc{}, map[uint16]svc{}
	sc := bufio.NewScanner(strings.NewReader(servicesTxt))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		port, err := strconv.ParseUint(f[1], 10, 16)
		if err != nil {
			continue
		}
		s := svc{name: f[2], bad: len(f) > 3 && f[3] == "!"}
		switch f[0] {
		case "tcp":
			svcTCP[uint16(port)] = s
		case "udp":
			svcUDP[uint16(port)] = s
		}
	}
}

func lookupService(proto uint8, port uint16) (svc, bool) {
	svcOnce.Do(loadServices)
	if port == 0 {
		return svc{}, false
	}
	var s svc
	var ok bool
	switch proto {
	case ProtoTCP:
		s, ok = svcTCP[port]
	case ProtoUDP:
		s, ok = svcUDP[port]
	}
	return s, ok
}

// Service names what a connection is for, from its ports (IANA's registry). The port of the side
// that was connected to wins when the table knows who opened it; otherwise a known port, the lower one
// when both are. "" when no port is known. warn: IANA lists unauthorized use of that port.
func Service(k Key, started Started) (name string, port uint16, warn bool) {
	switch k.Proto {
	case ProtoICMP:
		return "icmp", 0, false
	case ProtoICMPv6:
		return "icmpv6", 0, false
	case ProtoARP:
		return "arp", 0, false
	}
	lp, rp := k.Local.Port(), k.Remote.Port()
	ls, lok := lookupService(k.Proto, lp)
	rs, rok := lookupService(k.Proto, rp)
	pick := func(s svc, p uint16) (string, uint16, bool) { return s.name, p, s.bad }
	switch {
	case started == StartedHere && rok:
		return pick(rs, rp)
	case started == StartedThere && lok:
		return pick(ls, lp)
	case lok && rok:
		if lp < rp {
			return pick(ls, lp)
		}
		return pick(rs, rp)
	case lok:
		return pick(ls, lp)
	case rok:
		return pick(rs, rp)
	}
	return "", 0, false
}

// ServiceByPort names a port alone ("" when IANA has nothing for it).
func ServiceByPort(proto uint8, port uint16) string {
	s, _ := lookupService(proto, port)
	return s.name
}

// ServiceCount is how many port names the table holds (for the docs and tests).
func ServiceCount() int {
	svcOnce.Do(loadServices)
	return len(svcTCP) + len(svcUDP)
}
