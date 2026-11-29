package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"meridian/internal/agent/hy"
	"meridian/internal/agent/nft"
	"meridian/internal/proto"
)

// TestPolicyNetns runs the port policy on a real network stack: this process's network namespace is
// the server, a second namespace on a veth pair the clients, and real programs listen (copies of
// socat named after the services they stand for, so the program names are those an approval names).
// It needs a namespace of its own and nft, socat, python3 and nsenter: test/policy/netns.sh runs it
// (twice, as two servers with different SSH ports).
func TestPolicyNetns(t *testing.T) {
	if os.Getenv("MERIDIAN_NETNS_TEST") == "" {
		t.Skip("run test/policy/netns.sh: this test changes the firewall of its own network namespace")
	}
	sshPort := 22
	if n, err := strconv.Atoi(os.Getenv("MERIDIAN_NETNS_SSH")); err == nil {
		sshPort = n
	}
	sshKey := proto.PortKey("tcp", sshPort)
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	// the clients' namespace
	cl := exec.Command("unshare", "-n", "sleep", "600")
	if err := cl.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cl.Process.Kill(); cl.Wait() })
	pid := strconv.Itoa(cl.Process.Pid)
	for i := 0; i < 50; i++ {
		a, _ := os.Readlink("/proc/self/ns/net")
		b, _ := os.Readlink("/proc/" + pid + "/ns/net")
		if b != "" && a != b {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	in := func(args ...string) { t.Helper(); run(append([]string{"nsenter", "-t", pid, "-n"}, args...)...) }
	run("ip", "link", "set", "lo", "up")
	run("ip", "link", "add", "vs", "type", "veth", "peer", "name", "vc")
	run("ip", "link", "set", "vc", "netns", pid)
	run("ip", "addr", "add", "203.0.113.1/24", "dev", "vs")
	run("ip", "-6", "addr", "add", "2001:db8:1::1/48", "dev", "vs", "nodad")
	run("ip", "link", "set", "vs", "up")
	run("ip", "route", "add", "198.51.100.0/24", "dev", "vs")
	run("ip", "-6", "route", "add", "2001:db8:5::/48", "dev", "vs")
	run("ip", "-6", "route", "add", "2001:db8:6::/48", "dev", "vs")
	in("ip", "link", "set", "lo", "up")
	in("ip", "link", "set", "vc", "up")
	for _, a := range []string{"198.51.100.7/32", "198.51.100.8/32", "198.51.100.20/32"} {
		in("ip", "addr", "add", a, "dev", "vc")
	}
	for _, a := range []string{"2001:db8:5::7/128", "2001:db8:6::7/128"} {
		in("ip", "-6", "addr", "add", a, "dev", "vc", "nodad")
	}
	in("ip", "route", "add", "203.0.113.0/24", "dev", "vc")
	in("ip", "-6", "route", "add", "2001:db8:1::/48", "dev", "vc")

	// the programs: socat, named after what each stands for
	bin := t.TempDir()
	socat, err := exec.LookPath("socat")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sshd", "xray", "hysteria", "mysqld", "intruder", "redis-server"} {
		b, _ := os.ReadFile(socat)
		if err := os.WriteFile(filepath.Join(bin, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	procs := map[string]*exec.Cmd{}
	start := func(name, spec string) {
		t.Helper()
		c := exec.Command(filepath.Join(bin, name), spec, "EXEC:cat")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		procs[name] = c
		t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	}
	stop := func(name string) {
		if c := procs[name]; c != nil {
			c.Process.Kill()
			c.Wait()
			delete(procs, name)
		}
	}
	tcp6 := func(port int) string { return fmt.Sprintf("TCP6-LISTEN:%d,ipv6only=0,reuseaddr,fork", port) }
	start("sshd", tcp6(sshPort))
	start("xray", tcp6(443))
	start("hysteria", "UDP6-RECVFROM:8443,ipv6only=0,reuseaddr,fork")
	start("mysqld", "TCP4-LISTEN:3306,reuseaddr,fork")
	time.Sleep(300 * time.Millisecond)

	probe := filepath.Join(bin, "probe.py")
	os.WriteFile(probe, []byte(`import socket, sys, time
kind, src, dst, port = sys.argv[1:5]
hold = len(sys.argv) > 5
fam = socket.AF_INET6 if ':' in dst else socket.AF_INET
s = socket.socket(fam, socket.SOCK_STREAM if kind == 'tcp' else socket.SOCK_DGRAM)
s.settimeout(1.0)
s.bind((src, 0))
try:
    if kind == 'tcp':
        s.connect((dst, int(port)))
        s.sendall(b'a\n'); d = s.recv(10)
        if hold:
            time.sleep(float(sys.argv[5]))
            s.sendall(b'b\n'); d = s.recv(10)
        print('open' if d else 'closed')
    else:
        s.sendto(b'a\n', (dst, int(port))); d, _ = s.recvfrom(10); print('open')
except ConnectionRefusedError:
    print('refused')
except socket.timeout:
    print('timeout')
except OSError as e:
    print('error', e)
`), 0o644)
	reach := func(kind, src, dst string, port int) string {
		t.Helper()
		out, _ := exec.Command("nsenter", "-t", pid, "-n", "python3", probe, kind, src, dst, strconv.Itoa(port)).CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	expect := func(what, kind, src, dst string, port int, want string) {
		t.Helper()
		if got := reach(kind, src, dst, port); got != want {
			t.Errorf("%s (%s %s -> %s:%d): %s, want %s", what, kind, src, dst, port, got, want)
		}
	}
	const srv4, srv6 = "203.0.113.1", "2001:db8:1::1"

	a := &Agent{cfg: &Config{APIPort: 50000}, hy: &hy.Engine{AuthPort: 50001}, nft: nft.New(), kick: make(chan struct{}, 8)}
	a.pol.sshRead = func() []int { return []int{sshPort} }
	a.pol.hold = &fakeHold{}
	apply := func(st *proto.State) error {
		t.Helper()
		a.pol.lookAround()
		spec := a.nftSpec(st)
		err := a.nft.Apply(spec)
		a.policyDone(spec.Policy != nil, err)
		return err
	}
	st := &proto.State{Hysteria: []proto.HyNode{{NodeID: 1, Port: 8443}}}
	if err := apply(st); err != nil {
		t.Fatal(err)
	}
	expect("no policy yet", "tcp", "198.51.100.8", srv4, sshPort, "open")
	expect("no policy yet", "tcp", "198.51.100.8", srv4, 3306, "open")
	expect("no policy yet, nothing listening", "tcp", "198.51.100.8", srv4, 4000, "refused")

	inv, _ := a.policyLive()
	st.Policy = &proto.PortPolicy{Rev: "r1", Ports: []proto.PolicyPort{
		approve(inv, sshKey, proto.PolicyEntries), approve(inv, "tcp/443", proto.PolicyUsers), approve(inv, "udp/8443", proto.PolicyOpen)},
		Entries: []proto.PolicyEntry{{ID: 1, Addrs: []string{"198.51.100.7", "2001:db8:5::/64"}, Ports: []string{sshKey}}},
		Users:   []string{"198.51.100.20"}}
	if err := apply(st); err != nil {
		t.Fatal(err)
	}
	expect("the entry, IPv4", "tcp", "198.51.100.7", srv4, sshPort, "open")
	expect("the entry, IPv6 /64", "tcp", "2001:db8:5::7", srv6, sshPort, "open")
	expect("another address", "tcp", "198.51.100.8", srv4, sshPort, "timeout")
	expect("another IPv6 /64", "tcp", "2001:db8:6::7", srv6, sshPort, "timeout")
	expect("the entry on a port it is not bound to", "tcp", "198.51.100.7", srv4, 443, "timeout")
	expect("a user's address on the users' port", "tcp", "198.51.100.20", srv4, 443, "open")
	expect("a user's address on SSH (entries only)", "tcp", "198.51.100.20", srv4, sshPort, "timeout")
	expect("a port open to everyone", "udp", "198.51.100.8", srv4, 8443, "open")
	expect("a port open to everyone, IPv6", "udp", "2001:db8:6::7", srv6, 8443, "open")
	expect("a port nobody approved (silently)", "tcp", "198.51.100.7", srv4, 3306, "timeout")
	expect("a port nothing listens on (silently, no reset)", "tcp", "198.51.100.7", srv4, 4000, "timeout")

	// the entry reports a new address: it replaces the old one; a connection already open stays
	hold := exec.Command("nsenter", "-t", pid, "-n", "python3", probe, "tcp", "198.51.100.7", srv4, strconv.Itoa(sshPort), "1.5")
	held := &strings.Builder{}
	hold.Stdout = held
	hold.Start()
	time.Sleep(400 * time.Millisecond)
	st.Policy.Rev, st.Policy.Entries[0].Addrs = "r2", []string{"198.51.100.8"}
	if err := apply(st); err != nil {
		t.Fatal(err)
	}
	hold.Wait()
	if strings.TrimSpace(held.String()) != "open" {
		t.Errorf("a connection open before the change: %q", held.String())
	}
	expect("the new address", "tcp", "198.51.100.8", srv4, sshPort, "open")
	expect("the old address", "tcp", "198.51.100.7", srv4, sshPort, "timeout")

	// another program takes the SSH port: closed until approved again
	stop("sshd")
	start("intruder", tcp6(sshPort))
	time.Sleep(300 * time.Millisecond)
	apply(st)
	expect("a port another program took", "tcp", "198.51.100.8", srv4, sshPort, "timeout")
	if why := portStatus(a, sshKey).Why; !strings.Contains(why, "intruder") {
		t.Errorf("why it is closed: %q", why)
	}
	// it stops; SSH comes back: open again
	stop("intruder")
	time.Sleep(200 * time.Millisecond)
	apply(st)
	if why := portStatus(a, sshKey).Why; why != "not served now" {
		t.Errorf("a stopped service: %q", why)
	}
	start("sshd", tcp6(sshPort))
	time.Sleep(300 * time.Millisecond)
	apply(st)
	expect("SSH back", "tcp", "198.51.100.8", srv4, sshPort, "open")
	// a new port is a candidate, closed
	start("redis-server", tcp6(6379))
	time.Sleep(300 * time.Millisecond)
	apply(st)
	expect("a new port", "tcp", "198.51.100.8", srv4, 6379, "timeout")

	// nftables refuses the new rules: the ones in force stay
	fake := t.TempDir()
	real, _ := exec.LookPath("nft")
	os.WriteFile(filepath.Join(fake, "nft"), []byte("#!/bin/sh\nif [ \"$1\" = -f ]; then cat >/dev/null; echo 'Error: injected failure' >&2; exit 1; fi\nexec "+real+" \"$@\"\n"), 0o755)
	path := os.Getenv("PATH")
	os.Setenv("PATH", fake+":"+path)
	st.Policy.Rev, st.Policy.Entries[0].Addrs = "r3", []string{"198.51.100.7"}
	if err := apply(st); err == nil {
		t.Error("the injected failure did not fail")
	}
	os.Setenv("PATH", path)
	if _, s := a.policyLive(); s.Rev != "r2" || s.Want != "r3" || !strings.Contains(s.Error, "injected") {
		t.Errorf("after a failure: %+v", s)
	}
	expect("after a failure, the policy in force", "tcp", "198.51.100.8", srv4, sshPort, "open")
	expect("after a failure, not the new one", "tcp", "198.51.100.7", srv4, sshPort, "timeout")
	if err := apply(st); err != nil {
		t.Fatal(err)
	}
	expect("applied on the next try", "tcp", "198.51.100.7", srv4, sshPort, "open")

	// a reboot: the tables are gone, the hold loads before the network, a program took the SSH port
	hf := filepath.Join(t.TempDir(), "hold.nft")
	os.WriteFile(hf, []byte(nft.HoldScript()), 0o600)
	run("nft", "delete", "table", "inet", nft.Table)
	run("nft", "-f", hf)
	stop("sshd")
	start("intruder", tcp6(sshPort))
	time.Sleep(300 * time.Millisecond)
	expect("held at boot", "udp", "198.51.100.8", srv4, 8443, "timeout")
	expect("held at boot", "tcp", "198.51.100.7", srv4, sshPort, "timeout")
	expect("held at boot", "tcp", "198.51.100.7", srv4, 3306, "timeout")
	b := &Agent{cfg: &Config{APIPort: 50000}, hy: &hy.Engine{AuthPort: 50001}, nft: nft.New(), kick: make(chan struct{}, 8)}
	b.pol.sshRead, b.pol.hold = a.pol.sshRead, &fakeHold{}
	a = b
	if err := apply(st); err != nil { // the agent starts with the state it saved
		t.Fatal(err)
	}
	if nft.HoldActive() {
		t.Error("the hold stays after the agent applied the policy")
	}
	expect("after the agent started", "udp", "198.51.100.8", srv4, 8443, "open")
	expect("after the agent started, the SSH port another program took", "tcp", "198.51.100.7", srv4, sshPort, "timeout")
	stop("intruder")
	start("sshd", tcp6(sshPort))
	time.Sleep(300 * time.Millisecond)
	apply(st)
	expect("after the agent started, SSH", "tcp", "198.51.100.7", srv4, sshPort, "open")

	// the trial ends (or the supervisor turns it off): every port as before
	st.Policy.Until = time.Now().Add(-time.Second).Unix()
	if err := apply(st); err != nil {
		t.Fatal(err)
	}
	expect("off", "tcp", "198.51.100.8", srv4, 3306, "open")
	expect("off", "tcp", "198.51.100.20", srv4, sshPort, "open")
}
