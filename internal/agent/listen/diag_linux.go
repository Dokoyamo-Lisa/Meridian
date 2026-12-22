//go:build linux

package listen

import (
	"encoding/binary"
	"errors"
	"net/netip"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

// The kernel lists the listening sockets by themselves when asked over netlink (sock_diag, what ss
// uses). /proc/net/tcp prints every connection of the host with them - hundreds of thousands of lines
// on a busy proxy - to find a handful.

const (
	sockDiagByFamily = 20 // SOCK_DIAG_BY_FAMILY
	diagV6Only       = 11 // INET_DIAG_SKV6ONLY
	stateClose       = 7  // an unconnected UDP socket
	stateListen      = 10
)

var errDiag = errors.New("an answer that is no socket")

// diagSockets lists the listening TCP and the unconnected UDP sockets of this network namespace.
func diagSockets() ([]rawSocket, error) {
	c, err := netlink.Dial(unix.NETLINK_SOCK_DIAG, nil)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var out []rawSocket
	for _, q := range []struct {
		family, proto byte
		state         uint32
		name          string
	}{{unix.AF_INET, unix.IPPROTO_TCP, stateListen, "tcp"}, {unix.AF_INET6, unix.IPPROTO_TCP, stateListen, "tcp"},
		{unix.AF_INET, unix.IPPROTO_UDP, stateClose, "udp"}, {unix.AF_INET6, unix.IPPROTO_UDP, stateClose, "udp"}} {
		req := make([]byte, 56) // struct inet_diag_req_v2
		req[0], req[1] = q.family, q.proto
		binary.NativeEndian.PutUint32(req[4:], 1<<q.state)
		msgs, err := c.Execute(netlink.Message{Header: netlink.Header{Type: sockDiagByFamily, Flags: netlink.Request | netlink.Dump}, Data: req})
		if err != nil {
			if q.family == unix.AF_INET6 {
				continue // a kernel without IPv6
			}
			return nil, err
		}
		for _, m := range msgs {
			s, err := diagSocket(m.Data, q.name)
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// diagSocket reads a struct inet_diag_msg and the attributes behind it.
func diagSocket(b []byte, proto string) (rawSocket, error) {
	if len(b) < 72 {
		return rawSocket{}, errDiag
	}
	addr := func(b []byte) netip.Addr { return netip.AddrFrom16([16]byte(b[:16])) }
	s := rawSocket{Socket: Socket{Proto: proto, Port: int(binary.BigEndian.Uint16(b[4:])), UID: int(binary.NativeEndian.Uint32(b[64:])),
		Inode: uint64(binary.NativeEndian.Uint32(b[68:]))}}
	rport := binary.BigEndian.Uint16(b[6:])
	if b[0] == unix.AF_INET {
		s.Addr = netip.AddrFrom4([4]byte(b[8:12]))
		s.remote = netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[24:28])), rport)
	} else {
		s.Addr = addr(b[8:]).Unmap()
		s.remote = netip.AddrPortFrom(addr(b[24:]).Unmap(), rport)
	}
	attrs, err := netlink.UnmarshalAttributes(b[72:])
	if err != nil {
		return s, nil
	}
	for _, a := range attrs {
		if a.Type == diagV6Only && len(a.Data) > 0 {
			s.V6Only = a.Data[0] != 0
		}
	}
	return s, nil
}
