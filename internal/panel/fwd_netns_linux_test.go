//go:build linux

package panel

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	agentnft "meridian/internal/agent/nft"
	"meridian/internal/proto"
)

// TestForwardingNetns runs users' port forwarding for real: the panel's rules, compiled for a server,
// applied by the agent's nftables engine, with real TCP and UDP traffic between three network
// namespaces - a client, the server and the destinations - and the agent's counters reported back.
// It needs root in a network namespace of its own, which an unprivileged user gets with:
//
//	go test -c -o /tmp/panel.test ./internal/panel
//	MERIDIAN_NETNS=1 unshare -rnm --propagation private /tmp/panel.test -test.run TestForwardingNetns -test.v
//
// (nft, socat and python3 installed). Nothing outside the namespaces is touched.
func TestForwardingNetns(t *testing.T) {
	if os.Getenv("MERIDIAN_NETNS") != "1" || os.Geteuid() != 0 {
		t.Skip("needs MERIDIAN_NETNS=1 and root in a namespace of its own (see the comment)")
	}
	for _, tool := range []string{"nft", "ip", "socat", "python3", "nsenter"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	n := newNetns(t)
	ctx := context.Background()

	// the panel: a server at 203.0.113.1 whose agent runs users' rules, and alice, who may forward
	h, owner, sid, alice, _ := fwdSetup(t)
	a := h.browser()
	a.login("alice", "alice-password-1")
	g := id(owner.must("POST", "/api/forward-grants", map[string]any{"user_id": alice, "server_id": sid, "network": "tcp+udp",
		"port_from": 20000, "port_to": 20009, "max_rules": 10}, 201)["id"])
	gp := fmt.Sprintf("/api/forward-grants/%d", g)
	rule := func(body map[string]any) int64 {
		t.Helper()
		body["grant_id"] = g
		return id(a.must("POST", "/api/portal/forwards", body, 201)["id"])
	}
	rp := func(r int64) string { return fmt.Sprintf("/api/portal/forwards/%d", r) }

	// the agent: what it applies and what it reports, as agent.go does it
	eng := agentnft.New()
	t.Cleanup(func() { eng.Remove() })
	seq := int64(0)
	last := now()
	var applied *proto.Applied
	apply := func() { // the state as an agent gets it (the hub), applied, and its revision reported
		t.Helper()
		if err := h.p.recompile(ctx, sid); err != nil {
			t.Fatal(err)
		}
		st := h.p.hub.get(sid).state
		if err := eng.Apply(agentnft.Spec{Forwards: st.Forwards, FwdGroups: st.FwdGroups, Blocked: st.BlockedIPs}); err != nil {
			t.Fatalf("apply: %v", err)
		}
		applied = &proto.Applied{Rev: st.Rev, OK: true, At: now()}
	}
	report := func() {
		t.Helper()
		var fwds []proto.FwdTraffic
		for fid, c := range eng.TakeAll().Forwards {
			fwds = append(fwds, proto.FwdTraffic{ID: fid, Up: c.Up, Down: c.Down, Conns: c.Conns})
		}
		seq++
		srv, _ := h.p.serverByID(ctx, sid)
		to := now()
		if _, err := h.p.ingest(ctx, srv, &proto.Report{Instance: "i", Batch: &proto.Batch{Seq: seq, From: last, To: to, Forwards: fwds},
			Live: &proto.Live{TS: to, Fwds: eng.FwdStates()}, Applied: applied}); err != nil {
			t.Fatal(err)
		}
		last = to
	}
	cycle := func() { report(); apply() } // a report, then the state it changed
	used := func() int64 {
		gr, err := h.p.fwdGrantByID(ctx, g)
		if err != nil {
			t.Fatal(err)
		}
		return gr.Used
	}

	// 1. TCP and UDP reach the destination
	r1 := rule(map[string]any{"name": "echo", "listen_port": 20000, "network": "tcp", "target": "198.51.100.7:7000"})
	r2 := rule(map[string]any{"name": "udp", "listen_port": 20001, "network": "udp", "target": "198.51.100.7:7002"})
	r3 := rule(map[string]any{"name": "sink", "listen_port": 20002, "network": "tcp", "target": "198.51.100.7:7003"})
	r4 := rule(map[string]any{"name": "stream", "listen_port": 20003, "network": "tcp", "target": "198.51.100.7:7001"})
	apply()
	n.mustEcho(t, "tcp", 20000, true)
	n.mustEcho(t, "udp", 20001, true)
	n.mustEcho(t, "tcp", 20004, false) // no rule there

	// 2. usage: upload plus download, as the kernel counted them, against what the client moved
	report()
	base := used()
	const upBytes = 5_000_000
	n.client(t, "upload", "20002", strconv.Itoa(upBytes))
	report()
	upUsed := used() - base
	got := n.clientInt(t, "download", "20003", "1.5")
	report()
	downUsed := used() - base - upUsed
	t.Logf("usage: uploaded %d bytes, counted %d (%+.2f%%); downloaded %d bytes, counted %d (%+.2f%%)",
		upBytes, upUsed, pct(upUsed, upBytes), got, downUsed, pct(downUsed, got))
	if upUsed < upBytes || upUsed > upBytes*106/100 || got < 1_000_000 || downUsed < got || downUsed > got*106/100 {
		t.Fatalf("usage counted %d for %d up, %d for %d down", upUsed, upBytes, downUsed, got)
	}

	// 3. the shared speed limit: 16 Mbit/s = 2,000,000 bytes/s each way, for all the rules together.
	// The kernel's limiter starts with a full bucket (a second at full speed, plus the burst), so the
	// rate is measured once that is spent: by the agent's own counters, as the kernel passed them
	owner.must("PATCH", gp, map[string]any{"mbps": 16}, 200)
	apply()
	steady := func(what string, runs ...[]string) {
		t.Helper()
		var ps []*proc
		for _, r := range runs {
			ps = append(ps, n.start(t, r...))
		}
		time.Sleep(2500 * time.Millisecond)
		eng.TakeAll()
		t0 := time.Now()
		time.Sleep(5 * time.Second)
		var up, down int64
		for _, c := range eng.TakeAll().Forwards {
			up, down = up+c.Up, down+c.Down
		}
		secs := time.Since(t0).Seconds()
		for _, p := range ps {
			p.wait(t)
		}
		for _, d := range []struct {
			way   string
			bytes int64
		}{{"up", up}, {"down", down}} {
			rate := float64(d.bytes) / secs
			if rate < 100_000 { // that way only carries the other's acknowledgements
				continue
			}
			t.Logf("speed limit 2,000,000 B/s, %s, %s: %.0f B/s (%.1f%%)", what, d.way, rate, rate/20_000)
			if rate < 1_900_000 || rate > 2_100_000 {
				t.Fatalf("%s, %s at %.0f B/s under a 2,000,000 B/s limit", what, d.way, rate)
			}
		}
	}
	steady("one download", []string{"download", "20003", "8"})
	steady("two downloads together", []string{"download", "20003", "8"}, []string{"download", "20003", "8"})
	steady("one upload", []string{"uploadfor", "20002", "8"})
	steady("an upload and a download at once (each way on its own)", []string{"uploadfor", "20002", "8"}, []string{"download", "20003", "8"})
	owner.must("PATCH", gp, map[string]any{"mbps": 0}, 200)
	apply()
	report()

	// 4. sources: only the addresses listed get in
	a.must("PATCH", rp(r1), map[string]any{"sources": []string{"192.0.2.0/24"}}, 200)
	apply()
	n.mustEcho(t, "tcp", 20000, false)
	a.must("PATCH", rp(r1), map[string]any{"sources": []string{"192.0.2.0/24", "203.0.113.2"}}, 200)
	apply()
	n.mustEcho(t, "tcp", 20000, true)
	a.must("PATCH", rp(r1), map[string]any{"sources": []string{}}, 200)
	apply()

	// 5. the user turns a rule off: its open connection ends, it stays off when the authorization is
	// turned off and on again, and runs once the user turns it on
	cut := n.hold(t, 20000)
	a.must("PATCH", rp(r1), map[string]any{"enabled": false}, 200)
	apply()
	cut.mustEnd(t, "the user turned the rule off")
	n.mustEcho(t, "tcp", 20000, false)
	owner.must("PATCH", gp, map[string]any{"enabled": false}, 200)
	apply()
	owner.must("PATCH", gp, map[string]any{"enabled": true}, 200)
	apply()
	n.mustEcho(t, "tcp", 20000, false)
	n.mustEcho(t, "udp", 20001, true) // the others run again
	a.must("PATCH", rp(r1), map[string]any{"enabled": true}, 200)
	apply()
	n.mustEcho(t, "tcp", 20000, true)

	// 6. the data allowance: a download that runs past it ends, every rule stops, and they run again
	// by themselves when the usage is reset
	report()
	const allowance = 3_000_000
	startUsed := used()
	owner.must("PATCH", gp, map[string]any{"quota": startUsed + allowance, "mbps": 16}, 200)
	apply()
	dl := n.start(t, "download", "20003", "30")
	echo := n.hold(t, 20000)
	start := time.Now()
	for !dl.done() && time.Since(start) < 20*time.Second {
		time.Sleep(500 * time.Millisecond)
		cycle()
	}
	took := time.Since(start)
	echo.mustEnd(t, "the allowance was used up")
	gotQ := dl.wait(t)
	cycle()
	spent := used() - startUsed
	t.Logf("allowance %d bytes, reports every 0.5s at 2 MB/s: the download ended after %.1fs with %d bytes; counted %d (%d past the allowance)",
		allowance, took.Seconds(), gotQ, spent, spent-allowance)
	if !dl.done() || gotQ > allowance+1_500_000 || gotQ < allowance-500_000 || spent < gotQ {
		t.Fatalf("the download got %d bytes with an allowance of %d", gotQ, allowance)
	}
	n.mustEcho(t, "tcp", 20000, false)
	n.mustEcho(t, "udp", 20001, false)
	owner.must("POST", gp+"/reset-usage", nil, 200)
	apply()
	n.mustEcho(t, "tcp", 20000, true)
	n.mustEcho(t, "udp", 20001, true)
	owner.must("PATCH", gp, map[string]any{"quota": 0, "mbps": 0}, 200)
	apply()

	// 7. an end date, and the authorization turned off, end open connections too
	for _, step := range []struct {
		what      string
		off, back map[string]any
	}{
		{"the authorization ended", map[string]any{"expires_at": now() - 1}, map[string]any{"expires_at": 0}},
		{"the authorization was turned off", map[string]any{"enabled": false}, map[string]any{"enabled": true}},
	} {
		c := n.hold(t, 20000)
		owner.must("PATCH", gp, step.off, 200)
		apply()
		c.mustEnd(t, step.what)
		owner.must("PATCH", gp, step.back, 200)
		apply()
		n.mustEcho(t, "tcp", 20000, true)
	}

	// 8. the server itself: an address of the server the panel does not know is still refused on the
	// server, and the rule says why; allowed as "self" it runs
	r5 := rule(map[string]any{"name": "self", "listen_port": 20005, "network": "tcp", "target": "198.51.100.1:9000"})
	apply()
	n.mustEcho(t, "tcp", 20005, false)
	report()
	if v := ruleOf(t, a, r5); v["status"] != "error" || !strings.Contains(v["message"].(string), "198.51.100.1") {
		t.Fatalf("a rule to the server itself: %v %v", v["status"], v["message"])
	}
	owner.must("PATCH", gp, map[string]any{"allow_targets": []string{"self"}}, 200)
	apply()
	n.mustEcho(t, "tcp", 20005, true)
	owner.must("PATCH", gp, map[string]any{"allow_targets": []string{}}, 200)
	apply()
	n.mustEcho(t, "tcp", 20005, false)
	a.must("DELETE", rp(r5), nil, 200)

	// 9. a private network: refused, unless the supervisor allows it; taken back, the rule stops
	a.must("POST", "/api/portal/forwards", map[string]any{"grant_id": g, "listen_port": 20006, "target": "10.9.0.7:7000"}, 400)
	owner.must("PATCH", gp, map[string]any{"allow_targets": []string{"10.9.0.0/24"}}, 200)
	rule(map[string]any{"name": "lan", "listen_port": 20006, "network": "tcp", "target": "10.9.0.7:7000"})
	apply()
	n.mustEcho(t, "tcp", 20006, true)
	c := n.hold(t, 20006)
	owner.must("PATCH", gp, map[string]any{"allow_targets": []string{}}, 200)
	apply()
	c.mustEnd(t, "the private network was taken back")
	n.mustEcho(t, "tcp", 20006, false)

	// 10. a rule removed: what it carried since the last report still counts
	report()
	before := used()
	got = n.clientInt(t, "download", "20003", "1")
	a.must("DELETE", rp(r4), nil, 200)
	apply()
	report()
	t.Logf("removed rule: downloaded %d bytes, counted %d after removing it", got, used()-before)
	if d := used() - before; d < got || d > got*106/100 {
		t.Fatalf("removed rule: counted %d of %d", d, got)
	}
	n.mustEcho(t, "tcp", 20003, false)

	// 11. a supervisor's own forward next to the users' runs as before
	owner.must("POST", fmt.Sprintf("/api/servers/%d/forwards", sid), map[string]any{"listen_port": 21000, "target": "198.51.100.7:7000"}, 201)
	apply()
	n.mustEcho(t, "tcp", 21000, true)
	_, _ = r2, r3
}

func pct(got, want int64) float64 { return float64(got-want) * 100 / float64(want) }

func ruleOf(t *testing.T, c *client, rid int64) map[string]any {
	t.Helper()
	for _, g := range c.must("GET", "/api/portal/forwards", nil, 200)["grants"].([]any) {
		for _, r := range g.(map[string]any)["rules"].([]any) {
			if m := r.(map[string]any); id(m["id"]) == rid {
				return m
			}
		}
	}
	t.Fatalf("rule %d not on the page", rid)
	return nil
}

// ---------------------------------------------------------------- the namespaces

// netns: this process is the server (203.0.113.1 towards the client, 198.51.100.1 towards the
// destinations); the client (203.0.113.2) and the destinations (198.51.100.7, and 10.9.0.7 behind
// it) each have a namespace of their own.
type netns struct {
	cpid, dest int // pids holding the namespaces
	py         string
}

const netnsClient = `
import socket, sys, time
mode, port = sys.argv[1], int(sys.argv[2])
def conn():
    s = socket.create_connection(("203.0.113.1", port), timeout=2)
    s.settimeout(2)
    return s
if mode == "echo":
    try:
        s = conn(); s.sendall(b"ping"); ok = s.recv(16) == b"ping"
    except OSError:
        ok = False
    print("ok" if ok else "fail")
elif mode == "uecho":
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(1.5)
    ok = False
    for _ in range(2):
        try:
            s.sendto(b"ping", ("203.0.113.1", port))
            ok = s.recv(16) == b"ping"
            break
        except OSError:
            pass
    print("ok" if ok else "fail")
elif mode == "download":
    secs = float(sys.argv[3]); s = conn(); n = 0; end = time.time() + secs
    try:
        while time.time() < end:
            b = s.recv(65536)
            if not b:
                break
            n += len(b)
    except OSError:
        pass
    print(n)
elif mode == "upload":
    total = int(sys.argv[3]); s = conn(); buf = b"x" * 65536; t0 = time.time(); sent = 0
    while sent < total:
        sent += s.send(buf[: min(len(buf), total - sent)])
    s.shutdown(socket.SHUT_WR); s.settimeout(30); s.recv(1)
    print(time.time() - t0)
elif mode == "uploadfor":
    secs = float(sys.argv[3]); s = conn(); buf = b"x" * 65536; end = time.time() + secs; sent = 0
    s.settimeout(10)
    while time.time() < end:
        sent += s.send(buf)
    print(sent)
elif mode == "hold":
    s = conn(); print("open", flush=True)
    while True:
        try:
            s.sendall(b"x")
            if s.recv(1) != b"x":
                raise OSError("closed")
        except OSError:
            print("ended", flush=True)
            break
        time.sleep(0.1)
`

func newNetns(t *testing.T) *netns {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", strings.Join(args, " "), err, out)
		}
	}
	hold := func() int {
		cmd := exec.Command("unshare", "-n", "sleep", "3600")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		return cmd.Process.Pid
	}
	n := &netns{cpid: hold(), dest: hold(), py: filepath.Join(t.TempDir(), "client.py")}
	if err := os.WriteFile(n.py, []byte(netnsClient), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	in := func(pid int, args ...string) {
		t.Helper()
		run(append([]string{"nsenter", "-t", strconv.Itoa(pid), "-n"}, args...)...)
	}
	run("ip", "link", "set", "lo", "up")
	run("ip", "link", "add", "vc", "type", "veth", "peer", "name", "vcp")
	run("ip", "link", "set", "vcp", "netns", strconv.Itoa(n.cpid))
	run("ip", "link", "add", "vt", "type", "veth", "peer", "name", "vtp")
	run("ip", "link", "set", "vtp", "netns", strconv.Itoa(n.dest))
	run("ip", "addr", "add", "203.0.113.1/24", "dev", "vc")
	run("ip", "link", "set", "vc", "up")
	run("ip", "addr", "add", "198.51.100.1/24", "dev", "vt")
	run("ip", "link", "set", "vt", "up")
	run("ip", "route", "add", "10.9.0.0/24", "via", "198.51.100.7")
	for _, args := range [][]string{{"ip", "link", "set", "lo", "up"}, {"ip", "addr", "add", "203.0.113.2/24", "dev", "vcp"},
		{"ip", "link", "set", "vcp", "up"}, {"ip", "route", "add", "default", "via", "203.0.113.1"}} {
		in(n.cpid, args...)
	}
	for _, args := range [][]string{{"ip", "link", "set", "lo", "up"}, {"ip", "addr", "add", "198.51.100.7/24", "dev", "vtp"},
		{"ip", "addr", "add", "10.9.0.7/32", "dev", "lo"}, {"ip", "link", "set", "vtp", "up"}, {"ip", "route", "add", "default", "via", "198.51.100.1"}} {
		in(n.dest, args...)
	}
	serve := func(pid int, args ...string) {
		var cmd *exec.Cmd
		if pid == 0 {
			cmd = exec.Command(args[0], args[1:]...)
		} else {
			cmd = exec.Command("nsenter", append([]string{"-t", strconv.Itoa(pid), "-n"}, args...)...)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	}
	serve(n.dest, "socat", "TCP-LISTEN:7000,fork,reuseaddr", "EXEC:cat")                    // echo
	serve(n.dest, "socat", "-u", "OPEN:/dev/zero", "TCP-LISTEN:7001,fork,reuseaddr")        // an endless stream
	serve(n.dest, "socat", "UDP-LISTEN:7002,fork,reuseaddr", "EXEC:cat")                    // UDP echo
	serve(n.dest, "socat", "-u", "TCP-LISTEN:7003,fork,reuseaddr", "SYSTEM:cat >/dev/null") // a sink that answers at the end
	serve(0, "socat", "TCP-LISTEN:9000,fork,reuseaddr", "EXEC:cat")                         // on the server itself
	time.Sleep(300 * time.Millisecond)
	return n
}

func (n *netns) cmd(args ...string) *exec.Cmd {
	return exec.Command("nsenter", append([]string{"-t", strconv.Itoa(n.cpid), "-n", "python3", n.py}, args...)...)
}

func (n *netns) client(t *testing.T, args ...string) string {
	t.Helper()
	out, err := n.cmd(args...).Output()
	if err != nil {
		t.Fatalf("client %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func (n *netns) clientInt(t *testing.T, args ...string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(n.client(t, args...), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (n *netns) mustEcho(t *testing.T, network string, port int, want bool) {
	t.Helper()
	mode := "echo"
	if network == "udp" {
		mode = "uecho"
	}
	if got := n.client(t, mode, strconv.Itoa(port)) == "ok"; got != want {
		t.Fatalf("%s port %d: reachable %v, want %v", network, port, got, want)
	}
}

type proc struct {
	cmd   *exec.Cmd
	lines chan string
	end   chan struct{}
}

func (n *netns) start(t *testing.T, args ...string) *proc {
	t.Helper()
	p := &proc{cmd: n.cmd(args...), lines: make(chan string, 16), end: make(chan struct{})}
	out, _ := p.cmd.StdoutPipe()
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.cmd.Process.Kill() })
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			p.lines <- sc.Text()
		}
		_ = p.cmd.Wait()
		close(p.end)
	}()
	return p
}

func (p *proc) done() bool {
	select {
	case <-p.end:
		return true
	default:
		return false
	}
}

func (p *proc) wait(t *testing.T) int64 {
	t.Helper()
	select {
	case <-p.end:
	case <-time.After(40 * time.Second):
		t.Fatal("the client did not finish")
	}
	var last string
	for {
		select {
		case l := <-p.lines:
			last = l
			continue
		default:
		}
		break
	}
	v, _ := strconv.ParseInt(last, 10, 64)
	return v
}

// hold opens a connection that sends a byte every 0.1 s and waits for its echo.
func (n *netns) hold(t *testing.T, port int) *proc {
	t.Helper()
	p := n.start(t, "hold", strconv.Itoa(port))
	select {
	case l := <-p.lines:
		if l != "open" {
			t.Fatalf("hold %d: %s", port, l)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("hold %d: no connection", port)
	}
	return p
}

// mustEnd: the held connection stops working within 3 seconds.
func (p *proc) mustEnd(t *testing.T, why string) {
	t.Helper()
	start := time.Now()
	select {
	case l := <-p.lines:
		if l != "ended" {
			t.Fatalf("%s: %s", why, l)
		}
		t.Logf("%s: the open connection ended after %dms", why, time.Since(start).Milliseconds())
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: the open connection still works", why)
	}
	_ = p.cmd.Process.Kill()
}
