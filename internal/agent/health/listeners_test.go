package health

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/agent/hostfw"
	"meridian/internal/proto"
)

const boxID = "3f2a9c0de1b24c5d8e7f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5"

// serve makes a program in a service (or another group) that listens on addresses.
func (h *host) serve(pid int, exe, cgroup string, inode uint64) {
	h.proc(pid, filepath.Base(strings.TrimSuffix(exe, " (deleted)")), exe, 0, 0, inode)
	h.write(fmt.Sprintf("proc/%d/cgroup", pid), "0::"+cgroup+"\n")
}

func (h *host) parent(pid, ppid, uid int) {
	b, _ := os.ReadFile(h.path(fmt.Sprintf("proc/%d/stat", pid)))
	h.write(fmt.Sprintf("proc/%d/stat", pid), strings.Replace(string(b), ") S 1 ", fmt.Sprintf(") S %d ", ppid), 1))
	h.write(fmt.Sprintf("proc/%d/status", pid), fmt.Sprintf("Name:\tx\nUid:\t1000\t%d\t%d\t%d\n", uid, uid, uid))
}

func newMonitor(t *testing.T, h *host) *Monitor {
	return h.monitor(filepath.Join(t.TempDir(), "health.json"))
}

// TestListenerOwners: a port another program took is told of - by its file, service and container, never
// by a name - and a restart, an upgrade by the same service, a container made again, systemd handing a
// socket over and a program that cannot be found are not.
func TestListenerOwners(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	h.write("etc/passwd", "root:x:0:0:root:/root:/bin/bash\n")
	h.serve(700, "/usr/bin/nginx", "/system.slice/nginx.service", 7001)
	h.serve(701, "/opt/app/v1/server", "/system.slice/app.service", 7002)
	h.serve(702, "/usr/bin/node", "/system.slice/docker-"+boxID+".scope", 7003)
	h.serve(703, "/usr/lib/systemd/systemd", "/init.scope", 7004)
	h.serve(704, "/usr/bin/python3.12", "/system.slice/api.service", 7005)
	h.serve(705, "/usr/bin/redis-server", "/system.slice/redis.service", 7006)
	for i, p := range []int{80, 9100, 3000, 2222, 5000, 7000} {
		h.listen("tcp", "0.0.0.0", p, uint64(7001+i))
	}
	h.flush()
	step(t, h, m, 0)

	// each starts again: another process, other sockets
	h.tcp = nil
	h.listen("tcp", "0.0.0.0", 22, 1001)
	h.listen("tcp", "0.0.0.0", 443, 3001)
	for pid := 700; pid <= 705; pid++ {
		h.kill(pid)
	}
	h.serve(710, "/usr/bin/nginx (deleted)", "/system.slice/nginx.service", 7101) // upgraded while it runs
	h.write("usr/bin/nginx", "new")
	h.serve(711, "/opt/app/v2/server", "/system.slice/app.service", 7102)
	h.serve(712, "/usr/bin/node", "/system.slice/docker-"+strings.Repeat("ab", 32)+".scope", 7103)
	h.serve(713, "/usr/sbin/sshd", "/system.slice/ssh.service", 7104)
	h.serve(714, "/usr/bin/python3.13", "/system.slice/api.service", 7105)
	for i, p := range []int{80, 9100, 3000, 2222, 5000, 7000} { // 7000: nobody can be found
		h.listen("tcp", "0.0.0.0", p, uint64(7101+i))
	}
	h.flush()
	if got := step(t, h, m, ScanEvery); len(got) != 0 {
		t.Fatalf("after a restart: %v", keys(got))
	}

	// others take the ports: the same name from another place, the same interpreter from elsewhere, a
	// program outside the container, somebody's session
	h.serve(710, "/usr/local/bin/nginx", "/user.slice/user-0.slice/session-4.scope", 7101)
	h.serve(712, "/usr/bin/node", "/system.slice/other.service", 7103)
	h.serve(714, "/usr/bin/python3.13", "/user.slice/user-0.slice/session-4.scope", 7105)
	h.flush()
	m.owners = nil // the processes are others with numbers used again
	got := step(t, h, m, ScanEvery)
	for _, k := range []string{"port-owner:tcp:80:/usr/local/bin/nginx", "port-owner:tcp:3000:/usr/bin/node", "port-owner:tcp:5000:/usr/bin/python3.13"} {
		f, ok := got[k]
		if !ok || f.Severity != proto.SevWarning || !f.Lasting || proto.WatchOf(f.Kind, f.Key) != "ports" {
			t.Errorf("%s: %+v", k, f)
		}
	}
	if len(got) != 3 {
		t.Errorf("found: %v", keys(got))
	}
	if d := got["port-owner:tcp:80:/usr/local/bin/nginx"].Detail; !strings.Contains(d, "somebody's sign-in") || !strings.Contains(d, "/usr/bin/nginx (nginx.service) before") {
		t.Errorf("detail: %s", d)
	}
	// it goes on, told once; the old one is back: gone
	if got := step(t, h, m, ScanEvery); len(got) != 0 {
		t.Errorf("told again: %v", keys(got))
	}
	h.serve(710, "/usr/bin/nginx", "/system.slice/nginx.service", 7101)
	m.owners = nil
	step(t, h, m, ScanEvery)
	if m.s.Active["port-owner:tcp:80:/usr/local/bin/nginx"] != 0 {
		t.Error("the port is its old owner's again, and still held against it")
	}
}

// TestOwnPortTaken: Rosélune's own port served by a stranger is serious - from the second scan on.
func TestOwnPortTaken(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	own := m.Own
	m.Own = func() (Own, bool) {
		o, ok := own()
		o.Serves = map[string]bool{"tcp:443": true}
		return o, ok
	}
	step(t, h, m, 0)
	h.kill(300)
	h.serve(301, "/usr/bin/haproxy", "/system.slice/haproxy.service", 3001)
	if got := step(t, h, m, ScanEvery); len(got) != 0 {
		t.Errorf("at once: %v", keys(got))
	}
	got := step(t, h, m, ScanEvery)
	f := got["port-owner:tcp:443:/usr/bin/haproxy"]
	if len(got) != 1 || f.Severity != proto.SevHigh {
		t.Fatalf("taken: %+v", got)
	}
	// with a file that is not its package's, in a temporary folder ... each thing against it counts once
	h.serve(302, "/tmp/x", "/user.slice/user-0.slice/session-1.scope", 3001)
	h.kill(301)
	step(t, h, m, ScanEvery)
	got = step(t, h, m, ScanEvery)
	if f := got["port-owner:tcp:443:/tmp/x"]; f.Severity != proto.SevHigh {
		t.Errorf("one thing against it: %+v", f)
	}
	h.connect("10.0.0.5", 40000, "203.0.113.50", 3333, 3009)
	h.link("proc/302/fd/9", "socket:[3009]")
	h.flush()
	got = step(t, h, m, ScanEvery)
	if f := got["port-owner:tcp:443:/tmp/x"]; f.Severity != proto.SevCritical || !strings.Contains(f.Detail, "temporary folder; it is connected to a mining pool") {
		t.Errorf("two things against it, told again: %+v", f)
	}
}

// TestWiderReach: a port that more of the world can reach - by its address, for each family, or because
// the host's rules let go of a management port - is told of; the narrower way is not.
func TestWiderReach(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	open, known := false, true
	m.Firewall = func() *hostfw.View {
		policy := "DROP"
		if open {
			policy = "ACCEPT"
		}
		if !known {
			return hostfw.NewView(&hostfw.Rules{}, h.root)
		}
		return hostfw.NewView(hostfw.ReadText("*filter\n:INPUT "+policy+" [0:0]\n-A INPUT -p tcp -m tcp --dport 8080 -j ACCEPT\nCOMMIT\n"), h.root)
	}
	h.write("proc/net/route", "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\neth0\t00000000\t0100000A\t0003\t0\t0\t0\t00000000\n")
	h.serve(700, "/usr/bin/pgserver", "/system.slice/pg.service", 7001)
	h.serve(701, "/usr/bin/web", "/system.slice/web.service", 7002)
	h.listen("tcp", "127.0.0.1", 5432, 7001)
	h.listen("tcp", "10.0.0.5", 8080, 7002)
	h.flush()
	step(t, h, m, 0)
	base := slices.Clone(h.tcp)
	h.listen("tcp", "0.0.0.0", 5432, 7001)
	h.listen("tcp", "0.0.0.0", 8080, 7002)
	h.flush()
	got := step(t, h, m, ScanEvery)
	if f := got["port-wider:tcp:8080"]; f.Severity != proto.SevWarning || !strings.Contains(f.Detail, "lets anyone connect") || !strings.Contains(f.Detail, "from its private network, now from every address") {
		t.Errorf("a web server: %+v", f)
	}
	if f := got["port-wider:tcp:5432"]; f.Severity != proto.SevWarning || !strings.Contains(f.Detail, "lets nobody from outside") {
		t.Errorf("a database the rules still keep: %+v", f)
	}
	if len(got) != 2 {
		t.Errorf("found: %v", keys(got))
	}
	// narrow again, then over IPv6 alone
	h.tcp = slices.Clone(base)
	h.flush()
	step(t, h, m, ScanEvery)
	if len(m.s.Active) != 0 {
		t.Errorf("still held: %v", m.s.Active)
	}
	h.listen("tcp", "2001:db8::5", 8080, 7002)
	h.flush()
	if got := step(t, h, m, ScanEvery); !strings.Contains(got["port-wider:tcp:8080"].Detail, "Over IPv6 it could be reached not at all, now from every address") {
		t.Errorf("over IPv6: %+v", got)
	}
	// the rules let go: SSH, genuine as it is, is open to everyone now
	h.tcp = slices.Clone(base)
	h.flush()
	known = false
	if got := step(t, h, m, ScanEvery); len(got) != 0 {
		t.Errorf("rules that cannot be read: %v", keys(got))
	}
	cov := m.s.Coverage // what the report carried
	if c := cov[slices.IndexFunc(cov, func(c proto.Coverage) bool { return c.Part == "firewall" })]; c.Problem == "" || c.At != h.clock.Add(-ScanEvery).Unix() {
		t.Errorf("coverage: %+v", c)
	}
	known, open = true, true
	got = step(t, h, m, ScanEvery)
	if f := got["port-wider:tcp:22"]; len(got) != 1 || f.Severity != proto.SevHigh {
		t.Errorf("the rules let go: %+v", got)
	}
}

// TestPublishedPorts: a container's port that the host passes on without a socket is found, with the
// program inside the container.
func TestPublishedPorts(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	nat := ""
	m.Firewall = func() *hostfw.View {
		return hostfw.NewView(hostfw.ReadText("*nat\n:PREROUTING ACCEPT [0:0]\n"+nat+"COMMIT\n"), h.root)
	}
	step(t, h, m, 0)
	nat = "-A PREROUTING -p tcp -m tcp --dport 8088 -j DNAT --to-destination 172.17.0.2:80\n"
	h.serve(900, "/usr/sbin/httpd", "/system.slice/docker-"+boxID+".scope", 9001)
	h.link("proc/1/ns/net", "net:[1]")
	h.link("proc/900/ns/net", "net:[2]")
	h.write("proc/900/net/fib_trie", "Main:\n  +-- 172.17.0.0/16\n     |-- 172.17.0.2\n        /32 host LOCAL\n")
	h.write("proc/900/net/tcp", "head\n0: 00000000:0050 00000000:0000 0A 0:0 00:0 0 0 0 9001 1 0\n")
	h.write("proc/900/net/tcp6", "head\n")
	h.write("proc/900/net/udp", "head\n")
	h.write("proc/900/net/udp6", "head\n")
	got := step(t, h, m, ScanEvery)
	f := got["port:tcp:8088"]
	if len(got) != 1 || !strings.Contains(f.Detail, "in the container "+boxID[:12]) || !strings.Contains(f.Detail, "passed on to 172.17.0.2:80") || f.Fix != nil {
		t.Errorf("published: %+v", got)
	}
	if f.Evidence == nil || f.Evidence.Box != boxID[:12] || f.Evidence.Origin != "container" {
		t.Errorf("evidence: %+v", f.Evidence)
	}
}

// TestOldBaseline: the first scan after an agent from before 1.7.5 takes the ports as they are, tells of
// nothing it did not tell of before, and keeps what was told of as it was.
func TestOldBaseline(t *testing.T) {
	h := newHost(t)
	file := filepath.Join(t.TempDir(), "health.json")
	m := h.monitor(file)
	step(t, h, m, 0)
	h.serve(700, "/usr/bin/known", "/system.slice/known.service", 7001)
	h.serve(701, "/usr/sbin/sshd", "/system.slice/ssh.service", 7002)
	h.serve(702, "/opt/told", "/system.slice/told.service", 7003)
	h.listen("tcp", "0.0.0.0", 9100, 7001)
	h.listen("tcp", "0.0.0.0", 2222, 7002) // an SSH server an older agent never told of
	h.listen("tcp", "0.0.0.0", 7777, 7003)
	h.flush()
	var old map[string]any
	b, _ := os.ReadFile(file)
	if err := json.Unmarshal(b, &old); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"bound", "units", "covered", "coverage", "worst"} {
		delete(old, k)
	}
	old["ports"] = []string{"tcp:22", "tcp:443", "tcp:9100"}
	old["active"] = map[string]int64{"port:tcp:7777": 1700000000}
	b, _ = json.Marshal(old)
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	m = h.monitor(file)
	if got := step(t, h, m, ScanEvery); len(got) != 0 {
		t.Errorf("the first scan told of %v", keys(got))
	}
	if m.s.Active["port:tcp:7777"] != 1700000000 {
		t.Errorf("what was told of: %v", m.s.Active)
	}
	h.kill(702)
	h.serve(703, "/opt/elsewhere", "/system.slice/x.service", 7003)
	got := step(t, h, m, ScanEvery)
	if len(got) != 1 || got["port-owner:tcp:7777:/opt/elsewhere"].Key == "" {
		t.Errorf("after that: %v", keys(got))
	}
}

// TestDeletedPrograms: a deleted file alone is something to look at; together with where it was, who
// started it and whom it talks to it is serious. A program in memory is a container's runtime only when
// its name, what started it and its container agree.
func TestDeletedPrograms(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	h.serve(700, "/usr/bin/upgraded (deleted)", "/system.slice/upgraded.service", 0)
	h.serve(701, "/opt/x/agent (deleted)", "/user.slice/user-0.slice/session-9.scope", 7001)
	h.listen("tcp", "0.0.0.0", 4000, 7001)
	h.serve(710, "/usr/bin/containerd-shim-runc-v2", "/system.slice/containerd.service", 0)
	h.serve(711, "/memfd:runc_cloned:/proc/self/exe (deleted)", "/system.slice/docker-"+boxID+".scope", 0)
	h.parent(711, 710, 0)
	h.serve(712, "/memfd:runc_cloned:/proc/self/exe (deleted)", "/system.slice/evil.service", 0) // the name alone
	h.serve(713, "/memfd:kit (deleted)", "/system.slice/docker-"+boxID+".scope", 0)
	h.parent(713, 710, 0)
	h.serve(720, "/tmp/containerd-shim-runc-v2", "/system.slice/containerd.service", 0) // a runtime from /tmp
	h.serve(721, "/memfd:runc_cloned:x (deleted)", "/system.slice/docker-"+boxID+".scope", 0)
	h.parent(721, 720, 0)
	h.flush()
	got := step(t, h, m, 0)
	for k, sev := range map[string]string{"deleted:/usr/bin/upgraded": proto.SevWarning, "deleted:/opt/x/agent": proto.SevHigh, "memory:runtime": proto.SevInfo,
		"memory:runc_cloned:/proc/self/exe": proto.SevHigh, "memory:kit": proto.SevHigh, "memory:runc_cloned:x": proto.SevHigh, "tmp:/tmp/containerd-shim-runc-v2": proto.SevHigh} {
		if f := got[k]; f.Severity != sev {
			t.Errorf("%s: %+v", k, f)
		}
	}
	if len(got) != 7 {
		t.Errorf("found: %v", keys(got))
	}
	if got["memory:runtime"].Fix != nil {
		t.Error("a container being started is offered to be stopped")
	}
}

// TestEvidence: what is kept of a process, and what never is.
func TestEvidence(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	h.write("proc/stat", "cpu 1 2 3\nbtime 1700000000\n")
	h.serve(600, "/usr/sbin/cron", "/system.slice/cron.service", 0)
	h.serve(601, "/tmp/.x/kit", "/system.slice/cron.service", 6001)
	h.parent(601, 600, 0) // started by uid 1000, with root's rights
	h.cmdline(601, "/tmp/.x/kit", "--password", "hunter2")
	h.write("proc/601/environ", "TOKEN=hunter2\x00")
	h.listen("tcp", "0.0.0.0", 31337, 6001)
	h.listen("tcp", "::", 31337, 6001)
	h.flush()
	f := step(t, h, m, 0)["tmp:/tmp/.x/kit"]
	e := f.Evidence
	if e == nil || e.At != h.clock.Unix() || e.PID != 601 || e.Start != 6010 || e.StartedAt != 1700000060 || e.EUID != 0 || e.Exe != "/tmp/.x/kit" ||
		e.Unit != "cron.service" || e.Origin != "service" || e.Parent == nil || e.Parent.PID != 600 || e.Parent.Exe != "/usr/sbin/cron" ||
		fmt.Sprint(e.Listens) != "[tcp 0.0.0.0:31337 tcp [::]:31337]" || fmt.Sprint(e.Signals) != "[runs from a temporary folder]" {
		t.Errorf("evidence: %+v", e)
	}
	if b, _ := json.Marshal(f); strings.Contains(string(b), "hunter2") || strings.Contains(string(b), "password") {
		t.Errorf("a command line or an environment left the server: %s", b)
	}
}

// TestIncomplete: what could not be read is said, with when it last could, and nothing is taken for gone.
func TestIncomplete(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	h := newHost(t)
	m := newMonitor(t, h)
	step(t, h, m, 0)
	h.serve(700, "/opt/new", "/system.slice/new.service", 7001)
	h.listen("tcp", "0.0.0.0", 9100, 7001)
	h.flush()
	fd := h.path("proc/700/fd")
	if err := os.Chmod(fd, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(fd, 0o755) }()
	f := step(t, h, m, ScanEvery)["port:tcp:9100"]
	if !strings.Contains(f.Detail, "Whose it is is unknown") || f.Fix != nil {
		t.Errorf("whose it is: %+v", f)
	}
	c := m.s.Coverage
	if i := slices.IndexFunc(c, func(c proto.Coverage) bool { return c.Part == "listeners" }); c[i].Problem == "" || c[i].At != h.clock.Add(-ScanEvery).Unix() {
		t.Errorf("coverage: %+v", c)
	}
	// the socket list cannot be read at all: the port stays as it was told
	for _, x := range []string{"tcp", "udp"} {
		if err := os.Remove(h.path("proc/net/" + x)); err != nil {
			t.Fatal(err)
		}
	}
	step(t, h, m, ScanEvery)
	if m.s.Active["port:tcp:9100"] == 0 {
		t.Error("a port that was not looked at was taken for closed")
	}
}

// TestGuardsNotInForce: a protection that is asked for and not in force is told of at the second scan, and
// is gone when it is; one that waits for something is no trouble.
func TestGuardsNotInForce(t *testing.T) {
	h := newHost(t)
	m := newMonitor(t, h)
	checks := []proto.GuardCheck{{Part: "keys_only", State: "waiting", Why: "sign in once"}, {Part: "ssh_ban", State: "off", Why: "the table is gone"}}
	m.Guards = func() []proto.GuardCheck { return checks }
	if got := step(t, h, m, 0); len(got) != 0 {
		t.Errorf("at once: %v", keys(got))
	}
	got := step(t, h, m, ScanEvery)
	if f := got["guard:ssh_ban"]; len(got) != 1 || f.Severity != proto.SevHigh || proto.WatchOf(f.Kind, f.Key) != "guards" {
		t.Errorf("not in force: %+v", got)
	}
	checks[1].State = "on"
	step(t, h, m, time.Minute)
	if len(m.s.Active) != 0 {
		t.Errorf("in force again, still told: %v", m.s.Active)
	}
}
