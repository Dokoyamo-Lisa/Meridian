// Package netmon is Rosélune's network monitor: it reads packet headers, keeps a table of the
// connections they belong to, names their services and reads and writes PCAP files. The agent feeds
// it from its capture (internal/agent/sniff); the panel uses it for PCAP files a supervisor imports.
//
// Its ideas follow Sniffnet (https://github.com/GyulyVGC/sniffnet, Apache-2.0); the code is
// Rosélune's own. Nothing here keeps a packet's payload: only addresses, ports, sizes and flags.
package netmon

import (
	"encoding/binary"
	"net/netip"
)

// Transport protocols, as IP numbers (ARP gets a number of its own outside IP's range).
const (
	ProtoICMP   uint8 = 1
	ProtoTCP    uint8 = 6
	ProtoUDP    uint8 = 17
	ProtoICMPv6 uint8 = 58
	ProtoARP    uint8 = 255
)

// Ethertypes the parser knows.
const (
	EtherIPv4 uint16 = 0x0800
	EtherARP  uint16 = 0x0806
	EtherIPv6 uint16 = 0x86dd
	EtherVLAN uint16 = 0x8100
	EtherQinQ uint16 = 0x88a8
)

// TCP flags kept per connection.
const (
	FlagFIN uint8 = 0x01
	FlagSYN uint8 = 0x02
	FlagRST uint8 = 0x04
	FlagACK uint8 = 0x10
)

// Packet is what one packet's headers say.
type Packet struct {
	Len      int        // bytes on the wire (the IP packet's length, or the frame's for ARP)
	Proto    uint8      // ProtoTCP, ProtoUDP, ProtoICMP, ProtoICMPv6, ProtoARP or another IP number
	Src, Dst netip.Addr // unmapped
	SPort    uint16
	DPort    uint16
	ICMPType uint8 // ICMP and ICMPv6: the message type
	Flags    uint8 // TCP flags
}

// ProtoName names a transport protocol the way the panel shows it.
func ProtoName(p uint8) string {
	switch p {
	case ProtoTCP:
		return "tcp"
	case ProtoUDP:
		return "udp"
	case ProtoICMP:
		return "icmp"
	case ProtoICMPv6:
		return "icmpv6"
	case ProtoARP:
		return "arp"
	case 47:
		return "gre"
	case 50:
		return "esp"
	case 132:
		return "sctp"
	default:
		return "ip"
	}
}

// ProtoNumber is ProtoName the other way round; 0 and false for a name it does not know.
func ProtoNumber(name string) (uint8, bool) {
	switch name {
	case "tcp":
		return ProtoTCP, true
	case "udp":
		return ProtoUDP, true
	case "icmp":
		return ProtoICMP, true
	case "icmpv6":
		return ProtoICMPv6, true
	case "arp":
		return ProtoARP, true
	case "gre":
		return 47, true
	case "esp":
		return 50, true
	case "sctp":
		return 132, true
	}
	return 0, false
}

// HasPorts says whether a protocol's connections are told apart by port.
func HasPorts(p uint8) bool { return p == ProtoTCP || p == ProtoUDP || p == 132 }

// ParseL3 reads a packet that starts at its network header, of the given ethertype (as AF_PACKET's
// datagram sockets deliver them). wire is the packet's full length when data was cut short (0: len(data)).
func ParseL3(ethertype uint16, data []byte, wire int) (Packet, bool) {
	if wire < len(data) {
		wire = len(data)
	}
	switch ethertype {
	case EtherIPv4:
		return parseIPv4(data, wire)
	case EtherIPv6:
		return parseIPv6(data, wire)
	case EtherARP:
		return parseARP(data, wire)
	}
	return Packet{}, false
}

// ParseRaw reads a packet with no link header at all: the IP version says what it is.
func ParseRaw(data []byte, wire int) (Packet, bool) {
	if len(data) < 1 {
		return Packet{}, false
	}
	switch data[0] >> 4 {
	case 4:
		return ParseL3(EtherIPv4, data, wire)
	case 6:
		return ParseL3(EtherIPv6, data, wire)
	}
	return Packet{}, false
}

// ParseEthernet reads an Ethernet frame (802.1Q and QinQ tags skipped).
func ParseEthernet(data []byte, wire int) (Packet, bool) {
	if len(data) < 14 {
		return Packet{}, false
	}
	et := binary.BigEndian.Uint16(data[12:14])
	off := 14
	for (et == EtherVLAN || et == EtherQinQ) && len(data) >= off+4 {
		et = binary.BigEndian.Uint16(data[off+2 : off+4])
		off += 4
	}
	if wire < len(data) {
		wire = len(data)
	}
	p, ok := ParseL3(et, data[off:], wire-off)
	if ok && et == EtherARP {
		p.Len = wire
	}
	return p, ok
}

func parseIPv4(b []byte, wire int) (Packet, bool) {
	if len(b) < 20 || b[0]>>4 != 4 {
		return Packet{}, false
	}
	ihl := int(b[0]&0x0f) * 4
	if ihl < 20 || len(b) < ihl {
		return Packet{}, false
	}
	p := Packet{Proto: b[9], Src: netip.AddrFrom4([4]byte(b[12:16])), Dst: netip.AddrFrom4([4]byte(b[16:20]))}
	p.Len = int(binary.BigEndian.Uint16(b[2:4]))
	if p.Len < ihl {
		p.Len = wire
	}
	frag := binary.BigEndian.Uint16(b[6:8]) & 0x1fff
	if frag != 0 { // a later fragment carries no transport header: count it, ports unknown
		return p, true
	}
	transport(&p, b[ihl:])
	return p, true
}

func parseIPv6(b []byte, wire int) (Packet, bool) {
	if len(b) < 40 || b[0]>>4 != 6 {
		return Packet{}, false
	}
	p := Packet{Src: netip.AddrFrom16([16]byte(b[8:24])).Unmap(), Dst: netip.AddrFrom16([16]byte(b[24:40])).Unmap()}
	p.Len = int(binary.BigEndian.Uint16(b[4:6])) + 40
	if p.Len == 40 { // jumbogram or unknown: what was on the wire
		p.Len = wire
	}
	next, off := b[6], 40
	for range 8 { // extension headers
		switch next {
		case 0, 43, 60: // hop-by-hop, routing, destination options
			if len(b) < off+8 {
				p.Proto = next
				return p, true
			}
			next, off = b[off], off+(int(b[off+1])+1)*8
		case 44: // fragment
			if len(b) < off+8 {
				p.Proto = next
				return p, true
			}
			fragOff := binary.BigEndian.Uint16(b[off+2:off+4]) >> 3
			next, off = b[off], off+8
			if fragOff != 0 {
				p.Proto = next
				return p, true
			}
		default:
			p.Proto = next
			if off <= len(b) {
				transport(&p, b[off:])
			}
			return p, true
		}
	}
	p.Proto = next
	return p, true
}

func transport(p *Packet, t []byte) {
	switch p.Proto {
	case ProtoTCP:
		if len(t) >= 14 {
			p.SPort, p.DPort = binary.BigEndian.Uint16(t[0:2]), binary.BigEndian.Uint16(t[2:4])
			p.Flags = t[13] & (FlagFIN | FlagSYN | FlagRST | FlagACK)
		}
	case ProtoUDP, 132:
		if len(t) >= 4 {
			p.SPort, p.DPort = binary.BigEndian.Uint16(t[0:2]), binary.BigEndian.Uint16(t[2:4])
		}
	case ProtoICMP, ProtoICMPv6:
		if len(t) >= 1 {
			p.ICMPType = t[0]
		}
	}
}

func parseARP(b []byte, wire int) (Packet, bool) {
	// Ethernet + IPv4 ARP only: htype 1, ptype 0x0800, hlen 6, plen 4
	if len(b) < 28 || binary.BigEndian.Uint16(b[2:4]) != EtherIPv4 || b[4] != 6 || b[5] != 4 {
		return Packet{}, false
	}
	return Packet{Proto: ProtoARP, Len: wire, ICMPType: b[7], // the operation: 1 request, 2 reply
		Src: netip.AddrFrom4([4]byte(b[14:18])), Dst: netip.AddrFrom4([4]byte(b[24:28]))}, true
}
