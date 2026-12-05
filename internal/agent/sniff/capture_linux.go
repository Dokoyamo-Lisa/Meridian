//go:build linux

package sniff

import (
	"context"
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

const pktOutgoing = unix.PACKET_OUTGOING

// The ring: 16 blocks of 1 MB. Each block goes to the reader when it is full or 50 ms old, so a
// quiet interface is still read promptly; a reader that falls behind makes the kernel drop packets
// from the capture (counted), never from the traffic.
const (
	ringBlockSize = 1 << 20
	ringBlocks    = 16
	ringFrameSize = 1 << 11
	ringTimeoutMS = 50
	// what the kernel copies of each packet: the IP header with options, TCP's with options - room
	// for recordings (proto.NetCaptureSnap)
	captureSnap = 256
)

// Offsets in the kernel's tpacket_block_desc and tpacket3_hdr (linux/if_packet.h).
const (
	blkStatus     = 8
	blkNumPkts    = 12
	blkFirstPkt   = 16
	hdrNextOffset = 0
	hdrSec        = 4
	hdrNsec       = 8
	hdrSnaplen    = 12
	hdrLen        = 16
	hdrNet        = 26
	hdrSize       = 48 // TPACKET_ALIGN(sizeof(struct tpacket3_hdr)): the sockaddr_ll follows
	sllProtocol   = 2
	sllPkttype    = 10
)

// handler gets each packet: when, PACKET_HOST/OUTGOING/..., its ethertype, the bytes kept (from the
// network header on) and its full length.
type handler func(ts time.Time, pkttype uint8, ethertype uint16, data []byte, wire int)

type capture struct {
	fd     int
	ring   []byte
	cancel context.CancelFunc
	done   chan struct{}
	failed atomic.Bool
	once   sync.Once
}

// openCapture starts reading one interface.
func openCapture(parent context.Context, ifindex int, name string, h handler, drops *atomic.Uint64) (*capture, error) {
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, int(htons(unix.ETH_P_ALL)))
	if err != nil {
		return nil, fmt.Errorf("open a packet socket: %w", err)
	}
	fail := func(what string, err error) (*capture, error) {
		unix.Close(fd)
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	// keep only the first captureSnap bytes of each packet: a filter's answer is how much to keep
	prog, err := bpf.Assemble([]bpf.Instruction{bpf.RetConstant{Val: captureSnap}})
	if err != nil {
		return fail("snap filter", err)
	}
	filter := make([]unix.SockFilter, len(prog))
	for i, ins := range prog {
		filter[i] = unix.SockFilter{Code: ins.Op, Jt: ins.Jt, Jf: ins.Jf, K: ins.K}
	}
	if err := unix.SetsockoptSockFprog(fd, unix.SOL_SOCKET, unix.SO_ATTACH_FILTER,
		&unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}); err != nil {
		return fail("snap filter", err)
	}
	if err := unix.SetsockoptInt(fd, unix.SOL_PACKET, unix.PACKET_VERSION, unix.TPACKET_V3); err != nil {
		return fail("TPACKET_V3 (kernel 3.2 or later)", err)
	}
	req := unix.TpacketReq3{Block_size: ringBlockSize, Block_nr: ringBlocks, Frame_size: ringFrameSize,
		Frame_nr: ringBlockSize / ringFrameSize * ringBlocks, Retire_blk_tov: ringTimeoutMS}
	if err := unix.SetsockoptTpacketReq3(fd, unix.SOL_PACKET, unix.PACKET_RX_RING, &req); err != nil {
		return fail("packet ring", err)
	}
	ring, err := unix.Mmap(fd, 0, ringBlockSize*ringBlocks, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED|unix.MAP_LOCKED)
	if err != nil {
		ring, err = unix.Mmap(fd, 0, ringBlockSize*ringBlocks, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	}
	if err != nil {
		return fail("map the packet ring", err)
	}
	if err := unix.Bind(fd, &unix.SockaddrLinklayer{Protocol: htons(unix.ETH_P_ALL), Ifindex: ifindex}); err != nil {
		unix.Munmap(ring)
		return fail("bind to "+name, err)
	}
	ctx, cancel := context.WithCancel(parent)
	c := &capture{fd: fd, ring: ring, cancel: cancel, done: make(chan struct{})}
	go c.loop(ctx, h, drops)
	return c, nil
}

func htons(v uint16) uint16 { return v<<8 | v>>8 }

func (c *capture) dead() bool { return c.failed.Load() }

func (c *capture) close() {
	c.once.Do(func() {
		c.cancel()
		<-c.done
		unix.Munmap(c.ring)
		unix.Close(c.fd)
	})
}

func (c *capture) loop(ctx context.Context, h handler, drops *atomic.Uint64) {
	defer close(c.done)
	block := 0
	lastStats := time.Now()
	pfd := []unix.PollFd{{Fd: int32(c.fd), Events: unix.POLLIN | unix.POLLERR}}
	for ctx.Err() == nil {
		b := c.ring[block*ringBlockSize : (block+1)*ringBlockSize]
		status := (*uint32)(unsafe.Pointer(&b[blkStatus]))
		if atomic.LoadUint32(status)&unix.TP_STATUS_USER == 0 {
			if time.Since(lastStats) > time.Second {
				c.stats(drops)
				lastStats = time.Now()
			}
			_, err := unix.Poll(pfd, 250)
			if err != nil && err != unix.EINTR {
				c.failed.Store(true)
				return
			}
			if pfd[0].Revents&(unix.POLLERR|unix.POLLNVAL) != 0 && pfd[0].Revents&unix.POLLIN == 0 {
				c.failed.Store(true) // the interface went away
				return
			}
			continue
		}
		c.walk(b, h)
		atomic.StoreUint32(status, unix.TP_STATUS_KERNEL)
		block = (block + 1) % ringBlocks
	}
}

func (c *capture) walk(b []byte, h handler) {
	n := int(binary.NativeEndian.Uint32(b[blkNumPkts:]))
	off := int(binary.NativeEndian.Uint32(b[blkFirstPkt:]))
	for i := 0; i < n && off > 0 && off+hdrSize+12 <= len(b); i++ {
		p := b[off:]
		next := int(binary.NativeEndian.Uint32(p[hdrNextOffset:]))
		sec := binary.NativeEndian.Uint32(p[hdrSec:])
		nsec := binary.NativeEndian.Uint32(p[hdrNsec:])
		snap := int(binary.NativeEndian.Uint32(p[hdrSnaplen:]))
		wire := int(binary.NativeEndian.Uint32(p[hdrLen:]))
		net := int(binary.NativeEndian.Uint16(p[hdrNet:]))
		ethertype := binary.BigEndian.Uint16(p[hdrSize+sllProtocol:])
		pkttype := p[hdrSize+sllPkttype]
		if net+snap <= len(p) {
			h(time.Unix(int64(sec), int64(nsec)), pkttype, ethertype, p[net:net+snap], wire)
		}
		if next == 0 {
			break
		}
		off += next
	}
}

// stats adds what the kernel dropped since the last look (reading the counters resets them).
func (c *capture) stats(drops *atomic.Uint64) {
	st, err := unix.GetsockoptTpacketStatsV3(c.fd, unix.SOL_PACKET, unix.PACKET_STATISTICS)
	if err == nil {
		drops.Add(uint64(st.Drops))
	}
}
