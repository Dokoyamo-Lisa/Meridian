package tune

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"meridian/internal/agent/sshd"
	"meridian/internal/proto"
)

const goodKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl me@laptop"

// host is a made-up server: an SSH server that listens where its files said when it last read them.
type host struct {
	*Engine
	t       *testing.T
	listens []int
	deaf    int // a port that never answers
	broken  bool
	ran     []string
	socket  bool
}

func newHost(t *testing.T, conf string) *host {
	h := &host{t: t, listens: []int{22}}
	root := t.TempDir()
	h.Engine = &Engine{Root: root, File: filepath.Join(root, "tune.json")}
	h.put("/etc/ssh/sshd_config", conf)
	h.put("/etc/passwd", "root:x:0:0:root:/root:/bin/bash\n")
	h.put(canPath, "reno cubic")
	h.put(ccPath, "cubic")
	h.put(qdiscPath, "fq_codel")
	h.SSHD = func(context.Context) (sshd.Settings, error) { return h.read(), nil }
	h.Test = func(context.Context) (string, error) {
		if h.broken {
			return "line 1: bad", errors.New("exit 255")
		}
		return "", nil
	}
	h.Reload = func(context.Context) error { h.listens = h.read().Ports(); return nil }
	h.Answers = func(_ context.Context, addr string) bool {
		_, p, _ := strings.Cut(addr, ":")
		n, _ := strconv.Atoi(p)
		return n != h.deaf && slices.Contains(h.listens, n)
	}
	h.Run = func(_ context.Context, name string, args ...string) (string, error) {
		cmd := name + " " + strings.Join(args, " ")
		h.ran = append(h.ran, cmd)
		switch {
		case cmd == "modprobe tcp_bbr":
			h.put(canPath, "reno cubic bbr")
			return "", nil
		case cmd == "modprobe sch_fq", strings.HasPrefix(cmd, "ufw ") && cmd != "ufw status", strings.HasPrefix(cmd, "tc qdisc replace"):
			return "", nil
		case cmd == "ufw status":
			return "Status: active", nil
		case cmd == "tc qdisc show dev eth0 root":
			return "qdisc mq 0: root", nil
		case cmd == "systemctl is-active ssh.socket" && h.socket:
			return "active", nil
		case cmd == "systemctl daemon-reload" && h.socket:
			return "", nil
		case cmd == "systemctl restart ssh.socket" && h.socket:
			h.listens = nil
			for _, m := range regexp.MustCompile(`ListenStream=(\d+)`).FindAllStringSubmatch(h.get("/etc/systemd/system/ssh.socket.d/meridian-port.conf"), -1) {
				n, _ := strconv.Atoi(m[1])
				h.listens = append(h.listens, n)
			}
			return "", nil
		}
		return "", errors.New("not here")
	}
	h.Cards = func() []string { return []string{"eth0"} }
	return h
}

func (h *host) put(p, body string) {
	h.t.Helper()
	full := h.path(p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *host) get(p string) string {
	b, _ := os.ReadFile(h.path(p))
	return string(b)
}

// read is sshd -T: ports add up over the files that are read.
func (h *host) read() sshd.Settings {
	s := sshd.Settings{"permitrootlogin": {"yes"}, "pubkeyauthentication": {"yes"}, "passwordauthentication": {"yes"}, "authorizedkeysfile": {".ssh/authorized_keys"}}
	body := h.get(mainFile)
	if sshd.ReadsDropIns(h.Root) {
		all, _ := filepath.Glob(h.path(sshd.DropInDir + "/*.conf"))
		for _, f := range all {
			b, _ := os.ReadFile(f)
			body += "\n" + string(b)
		}
	}
	for _, l := range strings.Split(body, "\n") {
		if m := portLine.FindStringSubmatch(l); m != nil {
			s["port"] = append(s["port"], m[2])
		}
	}
	return s
}

func (h *host) do(t proto.Tune) proto.TuneStep {
	h.t.Helper()
	r := h.Do(context.Background(), t)
	if len(r.Steps) != 1 {
		h.t.Fatalf("steps: %+v", r.Steps)
	}
	return r.Steps[0]
}

func (h *host) want(st proto.TuneStep, state string, listens ...int) {
	h.t.Helper()
	if st.State != state || !slices.Equal(h.listens, listens) {
		h.t.Fatalf("got %+v listening on %v, want %s on %v", st, h.listens, state, listens)
	}
}

const include = "Include /etc/ssh/sshd_config.d/*.conf\n"

func TestPortMovesInTwoSteps(t *testing.T) {
	for name, conf := range map[string]string{
		"a line of its own":  include + "Port 22\nPermitRootLogin yes\n",
		"no line":            include + "#Port 22\n",
		"no files beside it": "Port 22\nMatch User git\n  X11Forwarding no\n",
		"neither":            "PermitRootLogin yes\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t, conf)
			h.want(h.do(proto.Tune{SSHPort: 23456}), proto.TuneWaiting, 22, 23456)
			h.want(h.do(proto.Tune{SSHPort: 23456}), proto.TuneWaiting, 22, 23456)
			h.want(h.do(proto.Tune{SSHPort: 30000}), proto.TuneFailed, 22, 23456)
			// the agent restarts in between: the move is known
			again := newHost(t, "")
			again.Root, again.File, again.listens = h.Root, h.File, h.listens
			if f := again.Do(context.Background(), proto.Tune{}); len(f.Steps) != 0 || again.facts.SSHNew != 23456 {
				t.Fatalf("the move was forgotten: %+v", again.facts)
			}
			h.want(h.do(proto.Tune{Finish: true}), proto.TuneDone, 23456)
			h.want(h.do(proto.Tune{SSHPort: 30000}), proto.TuneSkipped, 23456)
			if !strings.Contains(strings.Join(h.ran, "\n"), "ufw allow 23456/tcp") {
				t.Fatal("ufw was not told")
			}
			if !h.Mine(mainFile, digest([]byte(h.get(mainFile)))) && strings.Contains(h.get(mainFile), "Rosélune") {
				t.Fatal("the health check would take the change for someone else's")
			}
		})
	}
}

func TestPortGoesBack(t *testing.T) {
	conf := include + "Port 22\n"
	h := newHost(t, conf)
	h.do(proto.Tune{SSHPort: 23456})
	h.want(h.do(proto.Tune{Cancel: true}), proto.TuneDone, 22)
	if h.get(mainFile) != conf || h.get(PortFile) != "" {
		t.Fatalf("left behind: %q %q", h.get(mainFile), h.get(PortFile))
	}
	if h.ran[len(h.ran)-1] != "ufw delete allow 23456/tcp" && !slices.Contains(h.ran, "ufw delete allow 23456/tcp") {
		t.Fatal("ufw keeps the port open")
	}
}

// Whatever goes wrong, SSH stays where it was.
func TestPortStaysWhenItFails(t *testing.T) {
	conf := include + "Port 22\n"
	for name, spoil := range map[string]func(h *host){
		"does not answer":   func(h *host) { h.deaf = 23456 },
		"refused settings":  func(h *host) { h.broken = true },
		"taken":             func(h *host) { h.Taken = func(p int) bool { return p == 23456 } },
		"an address's port": func(h *host) { h.put(sshd.DropInDir+"/50-mine.conf", "ListenAddress 0.0.0.0:22\n") },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t, conf)
			spoil(h)
			h.want(h.do(proto.Tune{SSHPort: 23456}), proto.TuneFailed, 22)
			if h.get(mainFile) != conf || h.get(PortFile) != "" || h.load().Move != nil {
				t.Fatal("something was left behind")
			}
		})
	}
	// ...and when closing the old port fails, both stay
	h := newHost(t, conf)
	h.do(proto.Tune{SSHPort: 23456})
	h.broken = true
	h.want(h.do(proto.Tune{Finish: true}), proto.TuneFailed, 22, 23456)
	h.broken = false
	h.want(h.do(proto.Tune{Finish: true}), proto.TuneDone, 23456)
	for _, p := range []int{0, 22, 80, 1023, 65536, -5} {
		if p != 0 {
			if st := h.do(proto.Tune{SSHPort: p}); st.State != proto.TuneFailed {
				t.Fatalf("port %d was taken: %+v", p, st)
			}
		}
	}
}

func TestPortWithSystemdsSocket(t *testing.T) {
	h := newHost(t, include)
	h.socket = true
	h.want(h.do(proto.Tune{SSHPort: 23456}), proto.TuneWaiting, 22, 23456)
	h.want(h.do(proto.Tune{Finish: true}), proto.TuneDone, 23456)
	h = newHost(t, include)
	h.socket = true
	h.deaf = 23456
	h.do(proto.Tune{SSHPort: 23456})
	if h.get("/etc/systemd/system/ssh.socket.d/meridian-port.conf") != "" {
		t.Fatal("the socket's file was left behind")
	}
}

func TestBBR(t *testing.T) {
	h := newHost(t, include)
	st := h.do(proto.Tune{BBR: true})
	if st.State != proto.TuneDone || h.word(ccPath) != "bbr" || h.word(qdiscPath) != "fq" || !h.facts.Fast() {
		t.Fatalf("%+v %q %q", st, h.word(ccPath), h.word(qdiscPath))
	}
	if !strings.Contains(h.get(sysctlFile), "net.ipv4.tcp_congestion_control = bbr") || !slices.Contains(h.ran, "tc qdisc replace dev eth0 root mq") {
		t.Fatalf("not kept, or the card was left out: %v", h.ran)
	}
	if st = h.do(proto.Tune{BBR: true}); st.State != proto.TuneSkipped {
		t.Fatalf("done twice: %+v", st)
	}
	// a kernel without it stays as it was
	h = newHost(t, include)
	h.Run = func(context.Context, string, ...string) (string, error) { return "", errors.New("no") }
	if st = h.do(proto.Tune{BBR: true}); st.State != proto.TuneFailed || h.word(qdiscPath) != "fq_codel" || h.get(sysctlFile) != "" {
		t.Fatalf("%+v", st)
	}
	// a container: the queue is not there to set, the control stays too
	h = newHost(t, include)
	os.Remove(h.path(qdiscPath))
	h.put(canPath, "cubic bbr")
	_ = os.Remove(h.path("/proc/sys/net/core"))
	if st = h.do(proto.Tune{BBR: true}); st.State != proto.TuneFailed || h.word(ccPath) != "cubic" {
		t.Fatalf("%+v %q", st, h.word(ccPath))
	}
}

func TestKey(t *testing.T) {
	h := newHost(t, include)
	h.put("/root/.ssh/authorized_keys", "# mine") // no line break at its end
	if st := h.do(proto.Tune{Key: goodKey}); st.State != proto.TuneDone {
		t.Fatalf("%+v", st)
	}
	if got := h.get("/root/.ssh/authorized_keys"); got != "# mine\n"+goodKey+"\n" || !h.facts.Key {
		t.Fatalf("%q", got)
	}
	fp, _, _, _ := sshd.KeyFingerprint(goodKey)
	if !h.Mine("ssh_keys:root", fp) || h.Mine("ssh_keys:root", "SHA256:other") || h.Mine("ssh_keys:root", "") {
		t.Fatal("the health check would flag it, or let another through")
	}
	if st := h.do(proto.Tune{Key: "ssh-ed25519 " + strings.Fields(goodKey)[1] + " again"}); st.State != proto.TuneSkipped {
		t.Fatalf("%+v", st)
	}
	for _, bad := range []string{"-----BEGIN OPENSSH PRIVATE KEY-----", `command="sh" ` + goodKey, goodKey + "\n" + goodKey, "ssh-dss AAAA", "ssh-ed25519 AAAA", "hello"} {
		if st := h.do(proto.Tune{Key: bad}); st.State != proto.TuneFailed {
			t.Fatalf("%q was taken", bad)
		}
	}
	h = newHost(t, include)
	if err := os.MkdirAll(h.path("/root"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", h.path("/root/.ssh")); err != nil {
		t.Fatal(err)
	}
	if st := h.do(proto.Tune{Key: goodKey}); st.State != proto.TuneFailed {
		t.Fatal("written through a link")
	}
}
