package agent

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/agent/hy"
	"meridian/internal/agent/listen"
	"meridian/internal/proto"
)

// fakeProc is a /proc with listening sockets and the processes holding them.
type fakeProc struct {
	t     *testing.T
	root  string
	lines map[string][]string // net file -> socket lines
	inode int
}

func newFakeProc(t *testing.T) *fakeProc {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "proc", "net"), 0o755)
	os.MkdirAll(filepath.Join(root, "proc", "sys", "net", "ipv6"), 0o755)
	os.WriteFile(filepath.Join(root, "proc", "sys", "net", "ipv6", "bindv6only"), []byte("0\n"), 0o644)
	return &fakeProc{t: t, root: root, lines: map[string][]string{}, inode: 1000}
}

// listen makes pid (exe, unit, uid) listen on proto/port ("::" when v6, else 0.0.0.0).
func (f *fakeProc) listen(pid int, exe, unit string, uid int, protocol string, port int, v6 bool) {
	f.inode++
	file, local, st := protocol, fmt.Sprintf("00000000:%04X", port), "0A"
	if v6 {
		file, local = protocol+"6", fmt.Sprintf("%s:%04X", strings.Repeat("0", 32), port)
	}
	if protocol == "udp" {
		st = "07"
	}
	remote := strings.Repeat("0", len(local)-5) + ":0000"
	f.lines[file] = append(f.lines[file], fmt.Sprintf("   %d: %s %s %s 00000000:00000000 00:00000000 00000000 %5d        0 %d 1",
		len(f.lines[file]), local, remote, st, uid, f.inode))
	dir := filepath.Join(f.root, "proc", fmt.Sprint(pid))
	os.MkdirAll(filepath.Join(dir, "fd"), 0o755)
	os.Symlink(exe, filepath.Join(dir, "exe"))
	os.WriteFile(filepath.Join(dir, "cgroup"), []byte("0::/system.slice/"+unit+"\n"), 0o644)
	os.Symlink(fmt.Sprintf("socket:[%d]", f.inode), filepath.Join(dir, "fd", fmt.Sprint(f.inode)))
	f.write()
}

// stop ends every listener of pid.
func (f *fakeProc) stop(pid int) {
	dir := filepath.Join(f.root, "proc", fmt.Sprint(pid))
	fds, _ := os.ReadDir(filepath.Join(dir, "fd"))
	for _, fd := range fds {
		for file, ls := range f.lines {
			f.lines[file] = slices.DeleteFunc(ls, func(l string) bool { return strings.Contains(l, " "+fd.Name()+" 1") })
		}
	}
	os.RemoveAll(dir)
	f.write()
}

func (f *fakeProc) write() {
	for _, file := range []string{"tcp", "tcp6", "udp", "udp6"} {
		body := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
			strings.Join(f.lines[file], "\n") + "\n"
		os.WriteFile(filepath.Join(f.root, "proc", "net", file), []byte(body), 0o644)
	}
}

type fakeHold struct{ installed, removed int }

func (h *fakeHold) install() error { h.installed++; return nil }
func (h *fakeHold) remove()        { h.removed++ }

func policyAgent(f *fakeProc, ssh ...int) (*Agent, *fakeHold) {
	hold := &fakeHold{}
	a := &Agent{cfg: &Config{APIPort: 50000}, hy: &hy.Engine{AuthPort: 50001}, kick: make(chan struct{}, 1)}
	a.pol.scanner = listen.Scanner{Root: f.root, EphLo: 32768, EphHi: 60999}
	a.pol.addrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("203.0.113.5")} }
	a.pol.sshRead = func() []int { return ssh }
	a.pol.hold = hold
	return a, hold
}

// approve is what the panel sends for an inventory row.
func approve(inv *proto.Inventory, key, access string) proto.PolicyPort {
	for _, p := range inv.Ports {
		if proto.PortKey(p.Proto, p.Port) == key {
			return proto.PolicyPort{Proto: p.Proto, Port: p.Port, Service: p.Service, Program: p.Program, Unit: p.Unit, UID: p.UID, Access: access}
		}
	}
	panic("no " + key)
}

func portStatus(a *Agent, key string) proto.PolicyPortStatus {
	_, st := a.policyLive()
	for _, p := range st.Ports {
		if p.Key == key {
			return p
		}
	}
	return proto.PolicyPortStatus{}
}

// TestPolicyInventoryAndSpec: what listens is reported with its program, unit and user; an approved
// port is in the table only while that program serves it - a port another program took, or one whose
// program stopped, is not, and a new port never is; entries reach the ports they are bound to, users'
// addresses the ports open to users (Hysteria2's hopping range with its port), and the relay's servers
// its port. A trial that is over gives no policy.
func TestPolicyInventoryAndSpec(t *testing.T) {
	f := newFakeProc(t)
	f.listen(100, "/usr/sbin/sshd", "ssh.service", 0, "tcp", 2222, true)
	f.listen(200, "/var/lib/meridian-agent/cores/xray-25.1/xray", "meridian-xray.service", 0, "tcp", 443, true)
	f.listen(300, "/var/lib/meridian-agent/cores/hysteria", "meridian-hy2@1.service", 0, "udp", 8443, true)
	f.listen(400, "/usr/sbin/mysqld", "mysql.service", 112, "tcp", 3306, false)
	f.listen(401, "/usr/bin/client", "app.service", 1000, "udp", 40000, false) // a client's socket (ephemeral range)
	a, hold := policyAgent(f, 2222)
	st := &proto.State{
		Xray:     &proto.Xray{Inbounds: []proto.XrayInbound{{Tag: "n1", Config: []byte(`{"port":443,"protocol":"vless"}`)}}},
		Hysteria: []proto.HyNode{{NodeID: 1, Port: 8443, HopPorts: "20000-20010"}},
		Relay:    &proto.Relay{Port: 40123, Allow: []string{"198.51.100.10"}},
	}
	a.nftSpec(st)
	inv, _ := a.policyLive()
	got := map[string]proto.InvPort{}
	for _, p := range inv.Ports {
		got[proto.PortKey(p.Proto, p.Port)] = p
	}
	if p := got["tcp/2222"]; p.Service != "ssh" || p.Program != "sshd" || p.Unit != "ssh.service" || p.Family != "both" || !p.Active {
		t.Errorf("SSH: %+v", p)
	}
	if p := got["tcp/443"]; p.Service != "proxy" || p.Program != "xray" {
		t.Errorf("Xray: %+v", p)
	}
	if p := got["tcp/3306"]; p.Service != "other" || p.UID != 112 || p.Family != "ipv4" {
		t.Errorf("MySQL: %+v", p)
	}
	if _, ok := got["udp/40000"]; ok {
		t.Error("a client's UDP socket is in the inventory")
	}

	// nothing approved: no port in the table, however much listens
	st.Policy = &proto.PortPolicy{Rev: "r1", Ports: []proto.PolicyPort{}}
	if ps := a.nftSpec(st).Policy; ps == nil || len(ps.OpenTCP)+len(ps.OpenUDP)+len(ps.UsersTCP)+len(ps.UsersUDP) != 0 {
		t.Fatalf("discovery let something in: %+v", ps)
	}
	st.Policy = &proto.PortPolicy{Rev: "r2", Ports: []proto.PolicyPort{
		approve(inv, "tcp/2222", proto.PolicyEntries), approve(inv, "tcp/443", proto.PolicyOpen), approve(inv, "udp/8443", proto.PolicyUsers)},
		Entries: []proto.PolicyEntry{{ID: 7, Addrs: []string{"198.51.100.7", "2001:db8:5::/64"}, Ports: []string{"tcp/2222", "tcp/3306"}}},
		Users:   []string{"192.0.2.50", "2001:db8:9::/64"}}
	spec := a.nftSpec(st)
	ps := spec.Policy
	a.policyDone(true, nil)
	if fmt.Sprint(ps.OpenTCP) != "[443]" || fmt.Sprint(ps.UsersUDP) != "[8443 20000-20010]" || fmt.Sprint(ps.Users) != "[192.0.2.50 2001:db8:9::/64]" {
		t.Errorf("the ports: open %v, users %v %v", ps.OpenTCP, ps.UsersUDP, ps.Users)
	}
	if e := ps.Entries[0]; fmt.Sprint(e.TCP) != "[2222]" || fmt.Sprint(e.Addrs) != "[198.51.100.7 2001:db8:5::/64]" {
		t.Errorf("the entry reaches its approved port only (3306 is not approved): %+v", e)
	}
	if ps.Relay != 40123 || fmt.Sprint(ps.RelayFrom) != "[198.51.100.10]" || fmt.Sprint(ps.Local) != "[203.0.113.5]" {
		t.Errorf("relay and local: %+v", ps)
	}
	if _, s := a.policyLive(); s.Rev != "r2" || s.Error != "" || !portStatus(a, "tcp/2222").Allowed {
		t.Errorf("the status: %+v", s)
	}
	if hold.installed == 0 {
		t.Error("the hold at boot was not set up")
	}

	// another program takes the SSH port: closed, and said why
	f.stop(100)
	f.listen(101, "/tmp/intruder", "session-1.scope", 1000, "tcp", 2222, true)
	a.pol.lookAround()
	ps = a.nftSpec(st).Policy
	a.policyDone(true, nil)
	if len(ps.Entries[0].TCP) != 0 || !strings.Contains(portStatus(a, "tcp/2222").Why, "intruder") {
		t.Errorf("a port another program took: %+v / %+v", ps.Entries[0], portStatus(a, "tcp/2222"))
	}
	// the same program as another user, without a unit, is not the same either
	f.stop(101)
	f.listen(102, "/usr/sbin/sshd", "", 1000, "tcp", 2222, true)
	a.pol.lookAround()
	if ps = a.nftSpec(st).Policy; len(ps.Entries[0].TCP) != 0 {
		t.Errorf("sshd in no unit as another user: %+v", ps.Entries[0])
	}
	// stopped: closed; back: open
	f.stop(102)
	a.pol.lookAround()
	ps = a.nftSpec(st).Policy
	a.policyDone(true, nil)
	if len(ps.Entries[0].TCP) != 0 || portStatus(a, "tcp/2222").Why != "not served now" {
		t.Errorf("a stopped service: %+v", portStatus(a, "tcp/2222"))
	}
	f.listen(103, "/usr/sbin/sshd", "ssh.service", 0, "tcp", 2222, true)
	a.pol.lookAround()
	if ps = a.nftSpec(st).Policy; fmt.Sprint(ps.Entries[0].TCP) != "[2222]" {
		t.Errorf("SSH back: %+v", ps.Entries[0])
	}
	// a new port: candidate only
	f.listen(500, "/usr/bin/redis-server", "redis.service", 110, "tcp", 6379, true)
	a.pol.lookAround()
	ps = a.nftSpec(st).Policy
	if slices.Contains(ps.OpenTCP, "6379") || slices.Contains(ps.Entries[0].TCP, "6379") {
		t.Error("a new port got in")
	}

	// the trial is over: no policy, the hold goes
	st.Policy.Until = time.Now().Add(-time.Second).Unix()
	if spec := a.nftSpec(st); spec.Policy != nil {
		t.Error("a policy whose trial is over")
	}
	a.policyDone(false, nil)
	if _, s := a.policyLive(); s != nil || hold.removed == 0 {
		t.Errorf("after the trial: %+v, hold removed %d", s, hold.removed)
	}
}

// TestPolicyKeepsLastGood: a policy that is not valid is refused and the last one that worked stays
// in force; a table nftables refuses leaves the policy in force as it was, and both say why.
func TestPolicyKeepsLastGood(t *testing.T) {
	f := newFakeProc(t)
	f.listen(100, "/usr/sbin/sshd", "ssh.service", 0, "tcp", 22, false)
	a, _ := policyAgent(f, 22)
	st := &proto.State{}
	a.nftSpec(st)
	inv, _ := a.policyLive()
	good := &proto.PortPolicy{Rev: "good", Ports: []proto.PolicyPort{approve(inv, "tcp/22", proto.PolicyOpen)}}
	st.Policy = good
	a.nftSpec(st)
	a.policyDone(true, nil)

	for _, bad := range []*proto.PortPolicy{
		{Rev: "bad1", Ports: []proto.PolicyPort{{Proto: "tcp", Port: 22, Program: "sshd", Access: "everyone"}}},
		{Rev: "bad2", Ports: []proto.PolicyPort{{Proto: "icmp", Port: 22, Program: "sshd", Access: "open"}}},
		{Rev: "bad3", Ports: good.Ports, Entries: []proto.PolicyEntry{{ID: 1, Addrs: []string{"0.0.0.0/0"}}}},
		{Rev: "bad4", Ports: good.Ports, Entries: []proto.PolicyEntry{{ID: 1, Addrs: []string{"198.51.100.7"}, Ports: []string{"tcp/0"}}}},
		{Rev: "", Ports: good.Ports},
	} {
		st.Policy = bad
		ps := a.nftSpec(st).Policy
		a.policyDone(ps != nil, nil)
		_, s := a.policyLive()
		if ps == nil || ps.Rev != "good" || fmt.Sprint(ps.OpenTCP) != "[22]" || s.Rev != "good" || s.Want != bad.Rev || !strings.Contains(s.Error, "refused") {
			t.Errorf("%s: spec %+v, status %+v", bad.Rev, ps, s)
		}
	}
	// nftables refuses the table: the revision in force stays, the one wanted is named
	next := &proto.PortPolicy{Rev: "next", Ports: good.Ports, Entries: []proto.PolicyEntry{{ID: 2, Addrs: []string{"198.51.100.8"}, Ports: []string{"tcp/22"}}}}
	st.Policy = next
	a.nftSpec(st)
	a.policyDone(true, errors.New("nft: Error: syntax error"))
	if _, s := a.policyLive(); s.Rev != "good" || s.Want != "next" || !strings.Contains(s.Error, "syntax error") {
		t.Errorf("after nftables refused it: %+v", s)
	}
	// it applies on the next try
	a.nftSpec(st)
	a.policyDone(true, nil)
	if _, s := a.policyLive(); s.Rev != "next" || s.Error != "" || fmt.Sprint(s.Entries) != "[{2 [198.51.100.8]}]" {
		t.Errorf("applied: %+v", s)
	}
	// none ever worked: an invalid first policy leaves the server without one, and says so
	b, _ := policyAgent(f, 22)
	st.Policy = &proto.PortPolicy{Rev: "bad", Ports: []proto.PolicyPort{{Proto: "tcp", Port: 22, Access: "open"}}}
	if ps := b.nftSpec(st).Policy; ps != nil {
		t.Errorf("an invalid first policy was applied: %+v", ps)
	}
	b.policyDone(false, nil)
	if _, s := b.policyLive(); s == nil || s.Rev != "" || s.Want != "bad" || !strings.Contains(s.Error, "without one") {
		t.Errorf("an invalid first policy: %+v", s)
	}
}
