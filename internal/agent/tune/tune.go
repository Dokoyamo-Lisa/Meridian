// Package tune does the one-click setup's part on the server itself, once the supervisor confirmed it: BBR
// with the fq queue, the supervisor's SSH key, and SSH on another port. What is so already is left alone. The
// other parts - blocking addresses that guess passwords, SSH by keys only - are the security mode's.
//
// SSH moves in two steps, so that nobody is locked out: it answers on the old ports and the new one together
// until the panel saw the new one answer from outside, or the supervisor signed in there; only then do the old
// ones close. Every change is checked first (sshd -t, sshd -T), then by asking SSH itself at each port, and
// taken back when anything is not as it should be. Sessions already open stay.
package tune

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"meridian/internal/agent/hostfw"
	"meridian/internal/agent/protect"
	"meridian/internal/agent/sshd"
	"meridian/internal/proto"
)

// Engine does the setup. Root is "/" on a server; tests use a folder of their own.
type Engine struct {
	Root string
	File string // what it keeps: a move under way, and what it changed itself
	// Run runs a program with fixed arguments (nil = exec); SSHD and Test are sshd -T and -t; Reload has the
	// SSH server read its settings again (protect.Engine.ReloadSSH)
	Run    func(ctx context.Context, name string, args ...string) (string, error)
	SSHD   func(ctx context.Context) (sshd.Settings, error)
	Test   func(ctx context.Context) (string, error)
	Reload func(ctx context.Context) error
	// Answers says whether an SSH server answers at addr; Taken whether something listens on a TCP port or
	// Rosélune means to
	Answers func(ctx context.Context, addr string) bool
	Taken   func(port int) bool
	Rules   func() *hostfw.View // the host's own firewall, read now
	Cards   func() []string     // the network cards the internet is behind
	// Hold keeps others from changing SSH's settings meanwhile; it returns what lets go
	Hold func() func()

	mu     sync.Mutex
	kept   *kept
	factMu sync.Mutex
	facts  *proto.HostSetup
	factAt time.Time
}

type kept struct {
	Move *move             `json:"move,omitempty"`
	Mine map[string]string `json:"mine,omitempty"` // what this changed -> the digest it left it with (health check)
}

func (e *Engine) path(p string) string { return filepath.Join(e.Root, p) }

func (e *Engine) run(ctx context.Context, name string, args ...string) (string, error) {
	if e.Run != nil {
		return e.Run(ctx, name, args...)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// load reads what was kept; the caller holds mu.
func (e *Engine) load() *kept {
	if e.kept == nil {
		e.kept = &kept{}
		if b, err := os.ReadFile(e.File); err == nil {
			_ = json.Unmarshal(b, e.kept)
		}
		if e.kept.Mine == nil {
			e.kept.Mine = map[string]string{}
		}
	}
	return e.kept
}

func (e *Engine) save() error {
	b, _ := json.Marshal(e.kept)
	if err := os.WriteFile(e.File+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(e.File+".tmp", e.File)
}

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// write puts a file in place whole, keeping its rights where it is there already.
func (e *Engine) write(p, body string, mode os.FileMode) error {
	full := e.path(p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	if fi, err := os.Stat(full); err == nil {
		// in place: it keeps its owner, its rights, its label and what links to it
		mode = fi.Mode().Perm()
	}
	if err := os.WriteFile(full, []byte(body), mode); err != nil {
		return err
	}
	e.load().Mine[p] = digest([]byte(body))
	return nil
}

// Mine says whether what the health check found changed is as this package left it: a file by its path and
// digest, or a key by "ssh_keys:<account>" and its fingerprint.
func (e *Engine) Mine(what, sum string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return sum != "" && e.load().Mine[what] == sum
}

// Do does what the supervisor confirmed, each part on its own.
func (e *Engine) Do(ctx context.Context, t proto.Tune) proto.TuneResult {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.load()
	res := proto.TuneResult{Steps: []proto.TuneStep{}}
	if t.BBR {
		res.Steps = append(res.Steps, e.bbr(ctx))
	}
	if t.Key != "" || t.SSHPort != 0 || t.Finish || t.Cancel {
		if e.Hold != nil {
			defer e.Hold()()
		}
	}
	if t.Key != "" {
		res.Steps = append(res.Steps, e.addKey(ctx, t.Key))
	}
	switch {
	case t.Finish:
		res.Steps = append(res.Steps, e.finish(ctx))
	case t.Cancel:
		res.Steps = append(res.Steps, e.cancel(ctx))
	case t.SSHPort != 0:
		res.Steps = append(res.Steps, e.move(ctx, t.SSHPort))
	}
	_ = e.save()
	e.look(ctx)
	return res
}

const factsEvery = 5 * time.Minute

// Facts is how the host stood when it was last looked at: every few minutes, and after each change. It never
// waits (nil: not looked yet).
func (e *Engine) Facts(ctx context.Context) *proto.HostSetup {
	e.factMu.Lock()
	defer e.factMu.Unlock()
	if time.Since(e.factAt) >= factsEvery {
		e.factAt = time.Now()
		go func() {
			if e.mu.TryLock() { // a change under way looks when it is done
				defer e.mu.Unlock()
				e.look(ctx)
			}
		}()
	}
	return e.facts
}

// look finds out how the host stands; the caller holds mu.
func (e *Engine) look(ctx context.Context) {
	h := &proto.HostSetup{CC: e.word(ccPath), Qdisc: e.word(qdiscPath)}
	if s, err := e.settings(ctx); err == nil {
		h.SSH, h.SSHPorts, h.Passwords = true, s.Ports(), s.Passwords() || s.Get("permitemptypasswords") == "yes"
		h.Key = protect.HasKey(e.Root, s)
		if m := e.load().Move; m != nil {
			h.SSHNew, h.SSHSince = m.New, m.At
		}
	}
	if _, err := os.Stat(e.path("/run/fail2ban/fail2ban.sock")); err == nil {
		_, err := e.run(ctx, "fail2ban-client", "status", "sshd")
		h.Fail2ban = err == nil
	}
	e.factMu.Lock()
	e.facts, e.factAt = h, time.Now()
	e.factMu.Unlock()
}

func (e *Engine) settings(ctx context.Context) (sshd.Settings, error) {
	if e.SSHD != nil {
		return e.SSHD(ctx)
	}
	return sshd.Read(ctx)
}

func (e *Engine) test(ctx context.Context) (string, error) {
	if e.Test != nil {
		return e.Test(ctx)
	}
	return sshd.Test(ctx)
}
