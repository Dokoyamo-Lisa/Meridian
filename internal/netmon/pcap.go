package netmon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// Link types (https://www.tcpdump.org/linktypes.html) the reader understands.
const (
	LinkNull     = 0   // BSD loopback
	LinkEthernet = 1   // Ethernet
	LinkRaw      = 101 // raw IPv4 or IPv6 - what the agent writes
	LinkRawAlt   = 12  // raw IP on some systems
	LinkLinuxSLL = 113 // Linux "cooked" capture
	LinkSLL2     = 276 // Linux "cooked" capture v2
	LinkIPv4     = 228
	LinkIPv6     = 229
)

// PcapWriter writes a classic PCAP file (microsecond timestamps, raw IP packets).
type PcapWriter struct {
	w       io.Writer
	snaplen int
	n       int64 // bytes written
}

// NewPcapWriter writes the file header; packets cut to snaplen bytes.
func NewPcapWriter(w io.Writer, snaplen int) (*PcapWriter, error) {
	h := make([]byte, 24)
	binary.LittleEndian.PutUint32(h[0:], 0xa1b2c3d4)
	binary.LittleEndian.PutUint16(h[4:], 2)
	binary.LittleEndian.PutUint16(h[6:], 4)
	binary.LittleEndian.PutUint32(h[16:], uint32(snaplen))
	binary.LittleEndian.PutUint32(h[20:], LinkRaw)
	if _, err := w.Write(h); err != nil {
		return nil, err
	}
	return &PcapWriter{w: w, snaplen: snaplen, n: 24}, nil
}

// Write adds one packet: data starts at its IP header, wire is its full length.
func (p *PcapWriter) Write(ts time.Time, data []byte, wire int) error {
	if len(data) > p.snaplen {
		data = data[:p.snaplen]
	}
	if wire < len(data) {
		wire = len(data)
	}
	var h [16]byte
	binary.LittleEndian.PutUint32(h[0:], uint32(ts.Unix()))
	binary.LittleEndian.PutUint32(h[4:], uint32(ts.Nanosecond()/1000))
	binary.LittleEndian.PutUint32(h[8:], uint32(len(data)))
	binary.LittleEndian.PutUint32(h[12:], uint32(wire))
	if _, err := p.w.Write(h[:]); err != nil {
		return err
	}
	if _, err := p.w.Write(data); err != nil {
		return err
	}
	p.n += 16 + int64(len(data))
	return nil
}

// Size is how many bytes the file has so far.
func (p *PcapWriter) Size() int64 { return p.n }

// PcapReader reads a classic PCAP file (either byte order, micro- or nanosecond timestamps).
type PcapReader struct {
	r       io.Reader
	order   binary.ByteOrder
	nano    bool
	link    uint32
	snaplen uint32
	buf     []byte
}

// ErrNotPcap is returned for files that are not classic PCAP.
var ErrNotPcap = errors.New("not a PCAP file - save the capture as .pcap (pcapng is not supported)")

// NewPcapReader reads the file header.
func NewPcapReader(r io.Reader) (*PcapReader, error) {
	h := make([]byte, 24)
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, ErrNotPcap
	}
	pr := &PcapReader{r: r}
	switch binary.LittleEndian.Uint32(h) {
	case 0xa1b2c3d4:
		pr.order = binary.LittleEndian
	case 0xa1b23c4d:
		pr.order, pr.nano = binary.LittleEndian, true
	case 0xd4c3b2a1:
		pr.order = binary.BigEndian
	case 0x4d3cb2a1:
		pr.order, pr.nano = binary.BigEndian, true
	default:
		return nil, ErrNotPcap
	}
	pr.snaplen = pr.order.Uint32(h[16:])
	pr.link = pr.order.Uint32(h[20:]) & 0x0fffffff
	switch pr.link {
	case LinkNull, LinkEthernet, LinkRaw, LinkRawAlt, LinkLinuxSLL, LinkSLL2, LinkIPv4, LinkIPv6:
	default:
		return nil, fmt.Errorf("PCAP link type %d is not supported - capture on an Ethernet or IP interface", pr.link)
	}
	if pr.snaplen == 0 || pr.snaplen > 262144 {
		pr.snaplen = 262144
	}
	return pr, nil
}

// Next reads one packet: when it was seen, the bytes kept and its full length. io.EOF at the end.
func (p *PcapReader) Next() (ts time.Time, data []byte, wire int, err error) {
	var h [16]byte
	if _, err = io.ReadFull(p.r, h[:]); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			err = io.EOF // a capture cut off mid-header: what came before still counts
		}
		return
	}
	sec, frac := p.order.Uint32(h[0:]), p.order.Uint32(h[4:])
	incl, orig := p.order.Uint32(h[8:]), p.order.Uint32(h[12:])
	if incl > p.snaplen {
		return ts, nil, 0, fmt.Errorf("a packet in the file is larger than the file allows - the file is damaged")
	}
	if cap(p.buf) < int(incl) {
		p.buf = make([]byte, incl)
	}
	data = p.buf[:incl]
	if _, err = io.ReadFull(p.r, data); err != nil {
		return ts, nil, 0, io.EOF
	}
	ns := int64(frac) * 1000
	if p.nano {
		ns = int64(frac)
	}
	return time.Unix(int64(sec), ns), data, int(orig), nil
}

// Parse reads one packet of the file's link type.
func (p *PcapReader) Parse(data []byte, wire int) (Packet, bool) {
	switch p.link {
	case LinkEthernet:
		return ParseEthernet(data, wire)
	case LinkRaw, LinkRawAlt:
		return ParseRaw(data, wire)
	case LinkIPv4:
		return ParseL3(EtherIPv4, data, wire)
	case LinkIPv6:
		return ParseL3(EtherIPv6, data, wire)
	case LinkNull:
		if len(data) < 4 {
			return Packet{}, false
		}
		return ParseRaw(data[4:], wire-4)
	case LinkLinuxSLL:
		if len(data) < 16 {
			return Packet{}, false
		}
		return ParseL3(binary.BigEndian.Uint16(data[14:16]), data[16:], wire-16)
	case LinkSLL2:
		if len(data) < 20 {
			return Packet{}, false
		}
		return ParseL3(binary.BigEndian.Uint16(data[0:2]), data[20:], wire-20)
	}
	return Packet{}, false
}

// SLLDir is the direction a Linux cooked header gives, when the file has one: ok is false otherwise.
func (p *PcapReader) SLLDir(data []byte) (Dir, bool) {
	var t uint16
	switch {
	case p.link == LinkLinuxSLL && len(data) >= 2:
		t = binary.BigEndian.Uint16(data[0:2])
	case p.link == LinkSLL2 && len(data) >= 11:
		t = uint16(data[10])
	default:
		return In, false
	}
	if t == 4 { // PACKET_OUTGOING
		return Out, true
	}
	return In, true
}
