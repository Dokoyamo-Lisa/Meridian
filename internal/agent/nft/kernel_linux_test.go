//go:build linux

package nft

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

// TestKernelCounters reads the counters from a real nf_tables in a network namespace of its own: the
// test runs itself again there (skipped where the host allows no unprivileged namespaces).
func TestKernelCounters(t *testing.T) {
	inNamespace(t, "TestKernelCounters")
	b := newBatch(t)
	b.table(Table)
	b.chain(Table, "fwd")
	b.rule(Table, "fwd", "f7:up", 5000, 40)
	b.rule(Table, "fwd", "f7:up", 1000, 2) // two rules, one counter
	b.rule(Table, "fwd", "geo:in", 90, 3)
	b.table("other")
	b.chain("other", "fwd")
	b.rule("other", "fwd", "f7:up", 77, 7)
	b.table(RateTable)
	for i, s := range []string{"up4", "up6", "dn4", "dn6"} {
		b.set(RateTable, s, uint32(i+1), 4+12*(i%2))
	}
	b.elem(RateTable, "up4", "198.51.100.7", 1234, 5)
	b.elem(RateTable, "dn6", "2001:db8::5", 99, 1)
	b.commit()

	sums, err := kernelRules(Table)
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 2 || sums["f7:up"] != [2]uint64{6000, 42} || sums["geo:in"] != [2]uint64{90, 3} {
		t.Fatalf("rules: %v", sums)
	}
	cur, err := kernelRates()
	if err != nil {
		t.Fatal(err)
	}
	if len(cur) != 2 || cur["u|198.51.100.7"] != [2]uint64{1234, 5} || cur["d|2001:db8::5"] != [2]uint64{99, 1} {
		t.Fatalf("addresses: %v", cur)
	}
	if ok, err := kernelTable(Table); !ok || err != nil {
		t.Fatalf("the table is not found: %v %v", ok, err)
	}
	if ok, err := kernelTable("nothing"); ok || err != nil {
		t.Fatalf("a table that is not there: %v %v", ok, err)
	}
	e := New()
	e.applied = "x"
	if c := e.TakeAll(); c.Forwards[7].Up != 6000 || c.GeoDrops != 3 {
		t.Fatalf("counted: %+v", c)
	}
	if c := e.TakeAll(); len(c.Forwards) != 0 || c.GeoDrops != 0 {
		t.Fatalf("counted twice: %+v", c)
	}
}

func inNamespace(t testing.TB, name string) {
	t.Helper()
	if os.Getenv("MERIDIAN_IN_NETNS") == name {
		return
	}
	args := []string{"-test.run=^" + name + "$", "-test.v"}
	if strings.HasPrefix(name, "Benchmark") {
		args = []string{"-test.run=^$", "-test.bench=^" + name + "$"}
	}
	c := exec.Command(os.Args[0], args...)
	c.Env = append(os.Environ(), "MERIDIAN_IN_NETNS="+name)
	c.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}}}
	out, err := c.CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err != nil && !errors.As(err, &ee):
		t.Skipf("no network namespace of its own here: %v", err)
	case err != nil:
		t.Fatalf("in the namespace: %v\n%s", err, out)
	}
	t.Skipf("ran in a namespace of its own:\n%s", out)
}

// batch writes nf_tables objects over netlink, as nft does.
type batch struct {
	t    testing.TB
	c    *netlink.Conn
	msgs []netlink.Message
}

func newBatch(t testing.TB) *batch {
	c, err := netlink.Dial(unix.NETLINK_NETFILTER, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &batch{t: t, c: c}
}

func attrs(as ...netlink.Attribute) []byte {
	b, err := netlink.MarshalAttributes(as)
	if err != nil {
		panic(err)
	}
	return b
}

func nested(typ uint16, as ...netlink.Attribute) netlink.Attribute {
	return netlink.Attribute{Type: typ | netlink.Nested, Data: attrs(as...)}
}

func be32(typ uint16, v uint32) netlink.Attribute {
	return netlink.Attribute{Type: typ, Data: binary.BigEndian.AppendUint32(nil, v)}
}

func be64(typ uint16, v uint64) netlink.Attribute {
	return netlink.Attribute{Type: typ, Data: binary.BigEndian.AppendUint64(nil, v)}
}

func counter(typ uint16, bytes, packets uint64) netlink.Attribute {
	return nested(typ, nftName(unix.NFTA_EXPR_NAME, "counter"),
		nested(unix.NFTA_EXPR_DATA, be64(unix.NFTA_COUNTER_BYTES, bytes), be64(unix.NFTA_COUNTER_PACKETS, packets)))
}

func (b *batch) add(msg uint16, flags netlink.HeaderFlags, as ...netlink.Attribute) {
	b.msgs = append(b.msgs, netlink.Message{Header: netlink.Header{Type: netlink.HeaderType(nftSubsys<<8 | msg),
		Flags: netlink.Request | netlink.Create | flags}, Data: append([]byte{unix.NFPROTO_INET, 0, 0, 0}, attrs(as...)...)})
}

func (b *batch) table(name string) {
	b.add(unix.NFT_MSG_NEWTABLE, 0, nftName(unix.NFTA_TABLE_NAME, name))
}

func (b *batch) chain(table, name string) {
	b.add(unix.NFT_MSG_NEWCHAIN, 0, nftName(unix.NFTA_CHAIN_TABLE, table), nftName(unix.NFTA_CHAIN_NAME, name))
}

func (b *batch) rule(table, chain, comment string, bytes, packets uint64) {
	ud := append([]byte{0, byte(len(comment) + 1)}, append([]byte(comment), 0)...)
	b.add(unix.NFT_MSG_NEWRULE, netlink.Append, nftName(unix.NFTA_RULE_TABLE, table), nftName(unix.NFTA_RULE_CHAIN, chain),
		nested(unix.NFTA_RULE_EXPRESSIONS, counter(unix.NFTA_LIST_ELEM, bytes, packets)),
		netlink.Attribute{Type: unix.NFTA_RULE_USERDATA, Data: ud})
}

func (b *batch) set(table, name string, id uint32, keyLen int) {
	b.add(unix.NFT_MSG_NEWSET, 0, nftName(unix.NFTA_SET_TABLE, table), nftName(unix.NFTA_SET_NAME, name),
		be32(unix.NFTA_SET_FLAGS, unix.NFT_SET_EVAL|unix.NFT_SET_TIMEOUT), be64(unix.NFTA_SET_TIMEOUT, 120_000),
		be32(unix.NFTA_SET_KEY_TYPE, 7), be32(unix.NFTA_SET_KEY_LEN, uint32(keyLen)), be32(unix.NFTA_SET_ID, id),
		nested(unix.NFTA_SET_DESC, be32(unix.NFTA_SET_DESC_SIZE, 65536)))
}

func (b *batch) elem(table, set, ip string, bytes, packets uint64) {
	b.add(unix.NFT_MSG_NEWSETELEM, 0, nftName(unix.NFTA_SET_ELEM_LIST_TABLE, table), nftName(unix.NFTA_SET_ELEM_LIST_SET, set),
		nested(unix.NFTA_SET_ELEM_LIST_ELEMENTS, nested(unix.NFTA_LIST_ELEM,
			nested(unix.NFTA_SET_ELEM_KEY, netlink.Attribute{Type: unix.NFTA_DATA_VALUE, Data: netip.MustParseAddr(ip).AsSlice()}),
			counter(unix.NFTA_SET_ELEM_EXPR, bytes, packets))))
}

func (b *batch) commit() {
	b.t.Helper()
	edge := func(typ uint16) netlink.Message {
		return netlink.Message{Header: netlink.Header{Type: netlink.HeaderType(typ), Flags: netlink.Request}, Data: []byte{0, 0, 0, nftSubsys}}
	}
	msgs := append([]netlink.Message{edge(unix.NFNL_MSG_BATCH_BEGIN)}, b.msgs...)
	msgs[len(msgs)-1].Header.Flags |= netlink.Acknowledge
	msgs = append(msgs, edge(unix.NFNL_MSG_BATCH_END))
	if _, err := b.c.SendMessages(msgs); err != nil {
		b.t.Fatal(err)
	}
	if _, err := b.c.Receive(); err != nil {
		b.t.Fatal(err)
	}
	b.msgs = nil
}

// BenchmarkKernelRead is what the live view asks of the kernel each time: 50 counted forwards and
// 300 devices' addresses, beside a country rule's 12,000 ranges that are not read.
func BenchmarkKernelRead(b *testing.B) {
	inNamespace(b, "BenchmarkKernelRead")
	w := newBatch(b)
	w.table(Table)
	w.chain(Table, "fwd")
	for i := range 50 {
		w.rule(Table, "fwd", fmt.Sprintf("f%d:up", i), 1e9, 1e6)
		w.rule(Table, "fwd", fmt.Sprintf("f%d:down", i), 1e9, 1e6)
	}
	w.set(Table, "geo4", 9, 4)
	w.table(RateTable)
	for i, s := range []string{"up4", "up6", "dn4", "dn6"} {
		w.set(RateTable, s, uint32(i+1), 4+12*(i%2))
	}
	w.commit()
	for i := range 12_000 {
		w.elem(Table, "geo4", fmt.Sprintf("20.%d.%d.0", i/250, i%250), 0, 0)
		if i < 300 {
			w.elem(RateTable, "up4", fmt.Sprintf("198.51.%d.%d", i/200, i%200), 1e9, 1e6)
			w.elem(RateTable, "dn4", fmt.Sprintf("198.51.%d.%d", i/200, i%200), 1e9, 1e6)
		}
		if i%200 == 199 {
			w.commit()
		}
	}
	for b.Loop() {
		if s, err := kernelRules(Table); err != nil || len(s) != 100 {
			b.Fatal(len(s), err)
		}
		if s, err := kernelRates(); err != nil || len(s) != 600 {
			b.Fatal(len(s), err)
		}
	}
}

// BenchmarkParseListing is the least the old way took on top of nft itself: reading its listing of
// the same table, country ranges and all.
func BenchmarkParseListing(b *testing.B) {
	var s strings.Builder
	s.WriteString(`{"nftables": [{"set": {"family": "inet", "name": "geo4", "table": "meridian", "elem": [`)
	for i := range 12_000 {
		if i > 0 {
			s.WriteString(", ")
		}
		fmt.Fprintf(&s, `{"prefix": {"addr": "20.%d.%d.0", "len": 24}}`, i/250, i%250)
	}
	s.WriteString(`]}}`)
	for i := range 100 {
		fmt.Fprintf(&s, `, {"rule": {"family": "inet", "table": "meridian", "chain": "fwd", "handle": %d, "comment": "f%d:up", "expr": [{"counter": {"packets": 1000000, "bytes": 1000000000}}]}}`, i, i)
	}
	s.WriteString("]}")
	doc := []byte(s.String())
	for b.Loop() {
		if m, ok := parseRules(doc); !ok || len(m) != 100 {
			b.Fatal(len(m))
		}
	}
}
