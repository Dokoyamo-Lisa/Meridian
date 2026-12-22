package tune

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"meridian/internal/agent/hostfw"
	"meridian/internal/agent/protect"
	"meridian/internal/agent/sshd"
	"meridian/internal/proto"
)

const (
	mainFile = "/etc/ssh/sshd_config"
	// PortFile holds the port set from the panel, where the SSH server reads files beside its main one
	PortFile   = sshd.DropInDir + "/00-meridian-port.conf"
	socketFile = "/etc/systemd/system/%s.d/meridian-port.conf"

	portComment = "# Rosélune: the SSH port, set in the panel (one-click setup)\n"
	blockEnd    = "# Rosélune: end\n"
	closedMark  = "# Rosélune closed this port: "
)

// move is a move under way: SSH answers on Old and New.
type move struct {
	New int   `json:"new"`
	Old []int `json:"old"`
	At  int64 `json:"at"`
	// what was opened for it, taken back when it is cancelled
	UFW       bool `json:"ufw,omitempty"`
	Firewalld bool `json:"firewalld,omitempty"`
	SELinux   bool `json:"selinux,omitempty"`
}

var (
	portLine   = regexp.MustCompile(`(?i)^\s*Port(\s+|\s*=\s*)"?(\d+)"?\s*(#.*)?$`)
	listenPort = regexp.MustCompile(`(?i)^\s*ListenAddress(\s+|\s*=\s*)"?(\[[^\]]+\]:\d+|[^\s:"]+:\d+)`)
	matchLine  = regexp.MustCompile(`(?i)^\s*Match\s`)
)

func fail(key, format string, a ...any) proto.TuneStep {
	return proto.TuneStep{Key: key, State: proto.TuneFailed, Detail: fmt.Sprintf(format, a...)}
}

// High says whether a port is one the setup would move SSH to.
func High(port int) bool { return port >= 1024 && port <= 65535 }

// move has SSH answer on a new port beside its old ones.
func (e *Engine) move(ctx context.Context, port int) proto.TuneStep {
	const key = "ssh_port"
	if !High(port) {
		return fail(key, "choose a port from 1024 to 65535")
	}
	k := e.load()
	if m := k.Move; m != nil {
		if m.New == port {
			return proto.TuneStep{Key: key, State: proto.TuneWaiting, Detail: waiting(m)}
		}
		return fail(key, "SSH is on its way to port %d - finish that or go back first", m.New)
	}
	s, err := e.settings(ctx)
	if err != nil {
		return fail(key, "the SSH server's settings could not be read: %v", err)
	}
	old := s.Ports()
	if !slices.ContainsFunc(old, func(p int) bool { return !High(p) }) {
		return proto.TuneStep{Key: key, State: proto.TuneSkipped, Detail: "SSH listens on " + words(old) + " already"}
	}
	if e.Taken != nil && e.Taken(port) {
		return fail(key, "port %d is taken on this server - choose another", port)
	}
	files := e.sshFiles()
	explicit := false
	for _, p := range files {
		b, err := os.ReadFile(e.path(p))
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(b), "\n") {
			if listenPort.MatchString(l) {
				return fail(key, "%s names a port in a ListenAddress line - change it there by hand", p)
			}
			explicit = explicit || portLine.MatchString(l)
		}
	}
	m := &move{New: port, Old: old, At: time.Now().Unix()}
	if err := e.openPort(ctx, m); err != nil {
		e.closePort(ctx, m)
		return fail(key, "%v", err)
	}
	// ports add up over every line; without a line it is 22, which must be named now
	ports := []int{port}
	if !explicit {
		ports = append(slices.Clone(old), port)
	}
	back := e.snapshot(files)
	err = e.setPorts(ports)
	if err == nil {
		err = e.take(ctx, append(slices.Clone(old), port))
	}
	if err != nil {
		e.restore(ctx, back)
		e.closePort(ctx, m)
		return fail(key, "%v - SSH stays as it was", err)
	}
	k.Move = m
	k.Mine[fmt.Sprintf("port:tcp:%d", port)] = "sshd"
	return proto.TuneStep{Key: key, State: proto.TuneWaiting, Detail: waiting(m)}
}

func waiting(m *move) string {
	return fmt.Sprintf("SSH answers on port %d and still on %s", m.New, words(m.Old))
}

// finish closes the old ports: the new one was seen to work from outside.
func (e *Engine) finish(ctx context.Context) proto.TuneStep {
	const key = "ssh_port"
	k := e.load()
	m := k.Move
	if m == nil {
		return proto.TuneStep{Key: key, State: proto.TuneSkipped, Detail: "SSH is not on its way to another port"}
	}
	files := e.sshFiles()
	back := e.snapshot(files)
	err := e.setPorts([]int{m.New})
	for _, p := range files {
		if err != nil {
			break
		}
		if p == PortFile {
			continue
		}
		b, rerr := os.ReadFile(e.path(p))
		if rerr != nil {
			continue
		}
		own, rest := cutBlock(string(b))
		if next := closePorts(rest); next != rest {
			err = e.write(p, own+next, 0o644)
		}
	}
	if err == nil {
		err = e.take(ctx, []int{m.New})
	}
	if err != nil {
		e.restore(ctx, back)
		return fail(key, "%v - SSH still answers on %s and %d", err, words(m.Old), m.New)
	}
	k.Move = nil
	return proto.TuneStep{Key: key, State: proto.TuneDone, Detail: fmt.Sprintf("SSH listens on port %d only", m.New)}
}

// cancel goes back to the old ports.
func (e *Engine) cancel(ctx context.Context) proto.TuneStep {
	const key = "ssh_port"
	k := e.load()
	m := k.Move
	if m == nil {
		return proto.TuneStep{Key: key, State: proto.TuneSkipped, Detail: "SSH is not on its way to another port"}
	}
	back := e.snapshot(e.sshFiles())
	err := e.setPorts(nil)
	if err == nil {
		err = e.take(ctx, m.Old)
	}
	if err != nil {
		e.restore(ctx, back)
		return fail(key, "%v - SSH still answers on %s and %d", err, words(m.Old), m.New)
	}
	e.closePort(ctx, m)
	k.Move = nil
	return proto.TuneStep{Key: key, State: proto.TuneDone, Detail: "SSH listens on " + words(m.Old) + " as before"}
}

func words(ports []int) string {
	var s []string
	for _, p := range ports {
		s = append(s, strconv.Itoa(p))
	}
	w := "port "
	if len(s) > 1 {
		w = "ports "
	}
	return w + strings.Join(s, ", ")
}

// ---------------------------------------------------------------- the settings

// sshFiles are the SSH server's settings files that are there: the main one and those beside it.
func (e *Engine) sshFiles() []string {
	out := []string{mainFile}
	all, _ := filepath.Glob(e.path(sshd.DropInDir + "/*.conf"))
	for _, f := range all {
		out = append(out, sshd.DropInDir+"/"+filepath.Base(f))
	}
	return out
}

// snapshot keeps the files as they are; restore puts them back and has SSH read them again.
func (e *Engine) snapshot(files []string) map[string][]byte {
	out := map[string][]byte{PortFile: nil}
	for _, u := range sockets {
		out[fmt.Sprintf(socketFile, u)] = nil
	}
	for p := range out {
		files = append(files, p)
	}
	for _, p := range files {
		if b, err := os.ReadFile(e.path(p)); err == nil {
			out[p] = b
		}
	}
	return out
}

func (e *Engine) restore(ctx context.Context, back map[string][]byte) {
	for p, b := range back {
		if now, err := os.ReadFile(e.path(p)); b == nil {
			if err == nil {
				_ = os.Remove(e.path(p))
			}
		} else if err != nil || string(now) != string(b) {
			_ = e.write(p, string(b), 0o644)
		}
	}
	_ = e.reload(ctx, nil)
}

// setPorts writes the ports named by the panel (none: its lines go).
func (e *Engine) setPorts(ports []int) error {
	body := ""
	for _, p := range ports {
		body += "Port " + strconv.Itoa(p) + "\n"
	}
	if sshd.ReadsDropIns(e.Root) {
		if body == "" {
			err := os.Remove(e.path(PortFile))
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		return e.write(PortFile, portComment+body, 0o644)
	}
	// no files beside the main one are read: a block of its own at the top of it
	b, err := os.ReadFile(e.path(mainFile))
	if err != nil {
		return err
	}
	_, rest := cutBlock(string(b))
	if body != "" {
		body = portComment + body + blockEnd
	}
	return e.write(mainFile, body+rest, 0o644)
}

// cutBlock parts the panel's own lines at the top of the main file from the rest.
func cutBlock(s string) (own, rest string) {
	if !strings.HasPrefix(s, portComment) {
		return "", s
	}
	i := strings.Index(s, blockEnd)
	if i < 0 {
		return "", s
	}
	i += len(blockEnd)
	return s[:i], s[i:]
}

// closePorts turns the Port lines into comments, up to the first Match block (none may follow it).
func closePorts(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if matchLine.MatchString(l) {
			break
		}
		if portLine.MatchString(l) {
			lines[i] = closedMark + strings.TrimSpace(l)
		}
	}
	return strings.Join(lines, "\n")
}

// take checks the settings, has the SSH server read them, and asks it at every port that should answer.
func (e *Engine) take(ctx context.Context, want []int) error {
	if msg, err := e.test(ctx); err != nil {
		return fmt.Errorf("the SSH server refuses the settings (%s)", strings.TrimSpace(msg))
	}
	s, err := e.settings(ctx)
	if err != nil {
		return fmt.Errorf("the SSH server's settings could not be read: %w", err)
	}
	want = slices.Clone(want)
	slices.Sort(want)
	if got := s.Ports(); !slices.Equal(got, slices.Compact(want)) {
		return fmt.Errorf("other settings on this server give SSH %s", words(got))
	}
	if err := e.reload(ctx, want); err != nil {
		return fmt.Errorf("the SSH server did not read its settings again: %w", err)
	}
	for _, p := range want {
		if !e.answers(ctx, s, p) {
			return fmt.Errorf("SSH does not answer on port %d", p)
		}
	}
	return nil
}

var sockets = []string{"ssh.socket", "sshd.socket"}

// reload has the SSH server listen as its settings say. Where systemd listens for it (ssh.socket), that is
// told the ports: by Ubuntu's own generator, or by a file of its own (ports nil: that file is gone again).
func (e *Engine) reload(ctx context.Context, ports []int) error {
	for _, u := range sockets {
		if out, err := e.run(ctx, "systemctl", "is-active", u); err != nil || strings.TrimSpace(out) != "active" {
			continue
		}
		file := fmt.Sprintf(socketFile, u)
		if _, err := os.Stat(e.path("/usr/lib/systemd/system-generators/sshd-socket-generator")); err != nil && ports != nil {
			body := "# Rosélune: the SSH port, set in the panel (one-click setup)\n[Socket]\nListenStream=\n"
			for _, p := range ports {
				body += "ListenStream=" + strconv.Itoa(p) + "\n"
			}
			if err := e.write(file, body, 0o644); err != nil {
				return err
			}
		}
		if _, err := e.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
		if _, err := e.run(ctx, "systemctl", "restart", u); err != nil {
			// it does not open while the server it starts still runs; sessions of their own go on without it
			_, _ = e.run(ctx, "systemctl", "stop", strings.TrimSuffix(u, ".socket")+".service")
			if out, err := e.run(ctx, "systemctl", "restart", u); err != nil {
				return fmt.Errorf("%s: %s", u, out)
			}
		}
		return nil
	}
	if e.Reload == nil {
		return errors.New("no way to reload it")
	}
	return e.Reload(ctx)
}

// answers asks the SSH server itself, at the addresses it listens on, for some seconds.
func (e *Engine) answers(ctx context.Context, s sshd.Settings, port int) bool {
	var at []string
	for _, l := range s["listenaddress"] {
		ap, err := netip.ParseAddrPort(l)
		if err != nil || int(ap.Port()) != port {
			continue
		}
		a := ap.Addr().Unmap()
		if a.IsUnspecified() {
			if a.Is4() {
				a = netip.MustParseAddr("127.0.0.1")
			} else {
				a = netip.IPv6Loopback()
			}
		}
		at = append(at, netip.AddrPortFrom(a, ap.Port()).String())
	}
	if len(at) == 0 {
		at = []string{net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), net.JoinHostPort("::1", strconv.Itoa(port))}
	}
	ask := e.Answers
	tries := 1
	if ask == nil {
		ask, tries = Banner, 12
	}
	for i := range tries {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(500 * time.Millisecond):
			}
		}
		for _, a := range at {
			if ask(ctx, a) {
				return true
			}
		}
	}
	return false
}

// Banner says whether an SSH server answers at addr.
func Banner(ctx context.Context, addr string) bool {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	b := make([]byte, 4)
	_, err = io.ReadFull(c, b)
	return err == nil && string(b) == "SSH-"
}

// ---------------------------------------------------------------- what else must let the port through

// openPort has SELinux, ufw and firewalld take the new port, and looks at the host's rules.
func (e *Engine) openPort(ctx context.Context, m *move) error {
	p := strconv.Itoa(m.New)
	if e.word("/sys/fs/selinux/enforce") == "1" {
		if out, err := e.run(ctx, "semanage", "port", "-a", "-t", "ssh_port_t", "-p", "tcp", p); err == nil {
			m.SELinux = true
		} else if out2, err := e.run(ctx, "semanage", "port", "-m", "-t", "ssh_port_t", "-p", "tcp", p); err != nil {
			return fmt.Errorf("SELinux must allow SSH on port %s first (semanage, from policycoreutils-python-utils): %s", p, firstLine(out+"\n"+out2))
		}
	}
	if out, err := e.run(ctx, "ufw", "status"); err == nil && strings.HasPrefix(out, "Status: active") {
		if out, err := e.run(ctx, "ufw", "allow", p+"/tcp"); err != nil {
			return fmt.Errorf("ufw did not open port %s: %s", p, firstLine(out))
		}
		m.UFW = true
	}
	if out, err := e.run(ctx, "firewall-cmd", "--state"); err == nil && strings.HasPrefix(out, "running") {
		if out, err := e.run(ctx, "firewall-cmd", "--add-port="+p+"/tcp"); err != nil {
			return fmt.Errorf("firewalld did not open port %s: %s", p, firstLine(out))
		}
		m.Firewalld = true
		_, _ = e.run(ctx, "firewall-cmd", "--permanent", "--add-port="+p+"/tcp")
	}
	if e.Rules != nil {
		if e.Rules().Port("tcp", m.New, true, false).State == hostfw.Closed {
			return fmt.Errorf("this server's own firewall keeps port %s closed - open it there first", p)
		}
	}
	return nil
}

// closePort takes back what openPort opened.
func (e *Engine) closePort(ctx context.Context, m *move) {
	p := strconv.Itoa(m.New)
	if m.UFW {
		_, _ = e.run(ctx, "ufw", "delete", "allow", p+"/tcp")
	}
	if m.Firewalld {
		_, _ = e.run(ctx, "firewall-cmd", "--remove-port="+p+"/tcp")
		_, _ = e.run(ctx, "firewall-cmd", "--permanent", "--remove-port="+p+"/tcp")
	}
	if m.SELinux {
		_, _ = e.run(ctx, "semanage", "port", "-d", "-t", "ssh_port_t", "-p", "tcp", p)
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// ---------------------------------------------------------------- the supervisor's key

// CleanKey checks an SSH public key as the supervisor pasted it: one line, no options before it.
func CleanKey(line string) (string, error) { return proto.CleanSSHKey(line) }

func (e *Engine) addKey(ctx context.Context, line string) proto.TuneStep {
	const key = "ssh_key"
	line, err := CleanKey(line)
	if err != nil {
		return fail(key, "%v", err)
	}
	s, err := e.settings(ctx)
	if err != nil {
		return fail(key, "the SSH server's settings could not be read: %v", err)
	}
	if !s.RootKeys() || s.Get("pubkeyauthentication") == "no" {
		return fail(key, "root may not sign in with a key on this server (PermitRootLogin, PubkeyAuthentication) - add the key to your own account there")
	}
	if f := s.Get("authorizedkeysfile"); f != "" && !slices.ContainsFunc(strings.Fields(f), func(x string) bool {
		return x == ".ssh/authorized_keys" || x == "%h/.ssh/authorized_keys"
	}) {
		return fail(key, "this server reads keys from another place (%s) - add the key there", f)
	}
	home := protect.Home(e.Root, "root")
	if home == "" || home == "/" || !filepath.IsAbs(home) {
		return fail(key, "root has no home folder here")
	}
	dir, file := filepath.Join(home, ".ssh"), filepath.Join(home, ".ssh/authorized_keys")
	for _, p := range []string{dir, file} {
		if fi, err := os.Lstat(e.path(p)); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return fail(key, "%s is a link - add the key by hand", p)
		}
	}
	fp, _, _, _ := sshd.KeyFingerprint(line)
	old, err := os.ReadFile(e.path(file))
	if err != nil && !errors.Is(err, os.ErrNotExist) || len(old) > 1<<20 {
		return fail(key, "%s could not be read", file)
	}
	for _, l := range strings.Split(string(old), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			if have, _, _, ok := sshd.KeyFingerprint(l); ok && have == fp {
				return proto.TuneStep{Key: key, State: proto.TuneSkipped, Detail: "root has this key already"}
			}
		}
	}
	if err := os.MkdirAll(e.path(dir), 0o700); err != nil {
		return fail(key, "%v", err)
	}
	body := string(old)
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	e.load().Mine["ssh_keys:root"] = fp // before the file: the health check may look at any moment
	if err := e.write(file, body+line+"\n", 0o600); err != nil {
		return fail(key, "%v", err)
	}
	return proto.TuneStep{Key: key, State: proto.TuneDone, Detail: "the key may sign in as root: " + fp}
}
