//go:build linux

package nft

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

// The counters, asked of the kernel directly (nf_tables over netlink). `nft -j list table` starts a
// program that prints the whole table - the country rule's tens of thousands of ranges with it - to
// say a few numbers; the live view asks for them every second. Here only the rules, or the elements
// of the counting sets, are read. Where this does not work the callers fall back to nft.

const nftSubsys = 10 // NFNL_SUBSYS_NFTABLES

var errDumpChanged = errors.New("the table changed while it was read")

// nftGet asks nf_tables one question about the inet family and returns the answers' attributes.
func nftGet(c *netlink.Conn, msg uint16, flags netlink.HeaderFlags, attrs []netlink.Attribute) ([][]byte, error) {
	b, err := netlink.MarshalAttributes(attrs)
	if err != nil {
		return nil, err
	}
	req := netlink.Message{Header: netlink.Header{Type: netlink.HeaderType(nftSubsys<<8 | msg), Flags: netlink.Request | flags},
		Data: append([]byte{unix.NFPROTO_INET, unix.NFNETLINK_V0, 0, 0}, b...)}
	for range 3 { // a dump the table changed under is asked for again
		msgs, err := c.Execute(req)
		if err != nil {
			return nil, err
		}
		out, whole := make([][]byte, 0, len(msgs)), true
		for _, m := range msgs {
			if m.Header.Flags&netlink.DumpInterrupted != 0 {
				whole = false
			}
			if len(m.Data) >= 4 {
				out = append(out, m.Data[4:])
			}
		}
		if whole {
			return out, nil
		}
	}
	return nil, errDumpChanged
}

func nftName(typ uint16, s string) netlink.Attribute {
	return netlink.Attribute{Type: typ, Data: append([]byte(s), 0)}
}

// counterOf reads one expression: its bytes and packets when it is a counter.
func counterOf(ad *netlink.AttributeDecoder) (v [2]uint64, ok bool) {
	var name string
	for ad.Next() {
		switch ad.Type() {
		case unix.NFTA_EXPR_NAME:
			name = ad.String()
		case unix.NFTA_EXPR_DATA:
			if name != "counter" {
				continue
			}
			ad.Nested(func(d *netlink.AttributeDecoder) error {
				for d.Next() {
					if b := d.Bytes(); len(b) == 8 {
						switch d.Type() {
						case unix.NFTA_COUNTER_BYTES:
							v[0], ok = binary.BigEndian.Uint64(b), true
						case unix.NFTA_COUNTER_PACKETS:
							v[1], ok = binary.BigEndian.Uint64(b), true
						}
					}
				}
				return nil
			})
		}
	}
	return v, ok
}

// ruleComment finds the comment in a rule's user data (type, length, value; type 0 is the comment).
func ruleComment(b []byte) string {
	for len(b) >= 2 {
		n := int(b[1])
		if len(b) < 2+n {
			return ""
		}
		if b[0] == 0 {
			return strings.TrimRight(string(b[2:2+n]), "\x00")
		}
		b = b[2+n:]
	}
	return ""
}

// kernelRules sums the counters of a table's rules by the rules' comments: bytes, packets.
func kernelRules(table string) (map[string][2]uint64, error) {
	c, err := netlink.Dial(unix.NETLINK_NETFILTER, nil)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	msgs, err := nftGet(c, unix.NFT_MSG_GETRULE, netlink.Dump, []netlink.Attribute{nftName(unix.NFTA_RULE_TABLE, table)})
	if err != nil {
		return nil, err
	}
	sums := map[string][2]uint64{}
	for _, m := range msgs {
		ad, err := netlink.NewAttributeDecoder(m)
		if err != nil {
			return nil, err
		}
		var in, comment string
		var sum [2]uint64
		counted := false
		for ad.Next() {
			switch ad.Type() {
			case unix.NFTA_RULE_TABLE:
				in = ad.String()
			case unix.NFTA_RULE_USERDATA:
				comment = ruleComment(ad.Bytes())
			case unix.NFTA_RULE_EXPRESSIONS:
				ad.Nested(func(l *netlink.AttributeDecoder) error {
					for l.Next() {
						l.Nested(func(e *netlink.AttributeDecoder) error {
							if v, ok := counterOf(e); ok {
								sum[0], sum[1], counted = sum[0]+v[0], sum[1]+v[1], true
							}
							return nil
						})
					}
					return nil
				})
			}
		}
		if err := ad.Err(); err != nil {
			return nil, err
		}
		if in == table && comment != "" && counted { // an old kernel answers with every table's rules
			s := sums[comment]
			sums[comment] = [2]uint64{s[0] + sum[0], s[1] + sum[1]}
		}
	}
	return sums, nil
}

// kernelRates reads the counting table's sets like parseRates: "u|ip" / "d|ip" -> bytes, packets.
func kernelRates() (map[string][2]uint64, error) {
	c, err := netlink.Dial(unix.NETLINK_NETFILTER, nil)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	cur := map[string][2]uint64{}
	for _, set := range []string{"up4", "up6", "dn4", "dn6"} {
		msgs, err := nftGet(c, unix.NFT_MSG_GETSETELEM, netlink.Dump, []netlink.Attribute{
			nftName(unix.NFTA_SET_ELEM_LIST_TABLE, RateTable), nftName(unix.NFTA_SET_ELEM_LIST_SET, set)})
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			ad, err := netlink.NewAttributeDecoder(m)
			if err != nil {
				return nil, err
			}
			for ad.Next() {
				if ad.Type() != unix.NFTA_SET_ELEM_LIST_ELEMENTS {
					continue
				}
				ad.Nested(func(l *netlink.AttributeDecoder) error {
					for l.Next() {
						l.Nested(func(e *netlink.AttributeDecoder) error {
							if ip, v, ok := rateElem(e); ok {
								cur[set[:1]+"|"+ip.String()] = v
							}
							return nil
						})
					}
					return nil
				})
			}
			if err := ad.Err(); err != nil {
				return nil, err
			}
		}
	}
	return cur, nil
}

func rateElem(e *netlink.AttributeDecoder) (ip netip.Addr, v [2]uint64, ok bool) {
	for e.Next() {
		switch e.Type() {
		case unix.NFTA_SET_ELEM_KEY:
			e.Nested(func(k *netlink.AttributeDecoder) error {
				for k.Next() {
					if k.Type() == unix.NFTA_DATA_VALUE {
						ip, _ = netip.AddrFromSlice(k.Bytes())
					}
				}
				return nil
			})
		case unix.NFTA_SET_ELEM_EXPR:
			e.Nested(func(x *netlink.AttributeDecoder) error {
				v, ok = counterOf(x)
				return nil
			})
		}
	}
	return ip, v, ok && ip.IsValid()
}

// kernelTable says whether an inet table is there; an error means the kernel could not be asked.
func kernelTable(name string) (bool, error) {
	c, err := netlink.Dial(unix.NETLINK_NETFILTER, nil)
	if err != nil {
		return false, err
	}
	defer c.Close()
	msgs, err := nftGet(c, unix.NFT_MSG_GETTABLE, 0, []netlink.Attribute{nftName(unix.NFTA_TABLE_NAME, name)})
	if errors.Is(err, unix.ENOENT) {
		return false, nil
	}
	return err == nil && len(msgs) > 0, err
}
