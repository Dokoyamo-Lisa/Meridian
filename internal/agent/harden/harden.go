// Package harden keeps two things about the system itself on the safe side while the security mode asks
// for them (agent/guard.go), and puts them back as they were when it no longer does:
//
//   - Kernel: a few of the kernel's settings that make a break-in harder and cost nothing. They are set
//     live, in /proc/sys, and never touch routing, forwarding or anything traffic depends on; what they
//     were is kept in File.
//   - Updates: Debian's and Ubuntu's own unattended-upgrades installs security updates every day. It never
//     restarts the server, and Rosélune's services are kept from being restarted along with others.
package harden

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Engine does both. Root is "/" on a server; tests use a folder of their own.
type Engine struct {
	Root string
	File string // where the kernel's settings from before are kept
	// Run runs a program with fixed arguments (nil = exec); Now is the clock (nil = time.Now)
	Run func(ctx context.Context, name string, args ...string) (string, error)
	Now func() time.Time

	mu    sync.Mutex
	tried time.Time // when installing unattended-upgrades was last tried, and why it did not work
	why   string
}

func (e *Engine) path(p string) string { return filepath.Join(e.Root, p) }

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) run(ctx context.Context, name string, args ...string) (string, error) {
	if e.Run != nil {
		return e.Run(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_SUSPEND=1")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// setting is one of the kernel's: its place in /proc/sys (a pattern) and the value it should have. With
// atLeast a higher one is stricter and stays.
type setting struct {
	glob    string
	want    int
	atLeast bool
}

var settings = []setting{
	// a flood of half-open connections does not shut others out
	{"net/ipv4/tcp_syncookies", 1, true},
	// nobody on the way tells this server, or its neighbours through it, where to send packets
	{"net/ipv4/conf/*/accept_redirects", 0, false},
	{"net/ipv4/conf/*/secure_redirects", 0, false},
	{"net/ipv4/conf/*/send_redirects", 0, false},
	{"net/ipv4/conf/*/accept_source_route", 0, false},
	{"net/ipv6/conf/*/accept_redirects", 0, false},
	{"net/ipv6/conf/*/accept_source_route", 0, false},
	// ordinary accounts do not see the kernel's addresses and messages, or into each other's programs
	{"kernel/kptr_restrict", 1, true},
	{"kernel/dmesg_restrict", 1, true},
	{"kernel/yama/ptrace_scope", 1, true},
	{"kernel/unprivileged_bpf_disabled", 2, true}, // 2 and not 1: 1 cannot be taken back
	// no tricks with links and files left in shared folders
	{"fs/protected_hardlinks", 1, true},
	{"fs/protected_symlinks", 1, true},
	{"fs/protected_fifos", 1, true},
	{"fs/protected_regular", 1, true},
	{"fs/suid_dumpable", 0, false},
}

func (s setting) holds(v int) bool { return v == s.want || s.atLeast && v > s.want && s.want > 0 }

func (e *Engine) read(p string) (int, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

func (e *Engine) kept() map[string]int {
	old := map[string]int{}
	if b, err := os.ReadFile(e.File); err == nil {
		_ = json.Unmarshal(b, &old)
	}
	return old
}

// Kernel keeps the settings (on), or puts back what they were. It says "on" while all hold, otherwise
// why not ("" when off).
func (e *Engine) Kernel(on bool) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	old := e.kept()
	if !on {
		for name, was := range old {
			p := e.path("proc/sys/" + name)
			if !filepath.IsLocal(name) {
				continue
			}
			for _, s := range settings {
				if ok, _ := filepath.Match(s.glob, name); !ok {
					continue
				}
				if v, err := e.read(p); err == nil && v == s.want { // still as this set it
					_ = os.WriteFile(p, []byte(strconv.Itoa(was)+"\n"), 0o644)
				}
			}
		}
		_ = os.Remove(e.File)
		return ""
	}
	type change struct {
		path string
		want int
	}
	var todo []change
	for _, s := range settings {
		paths, _ := filepath.Glob(e.path("proc/sys/" + s.glob))
		for _, p := range paths {
			v, err := e.read(p)
			if err != nil || s.holds(v) {
				continue
			}
			name, err := filepath.Rel(e.path("proc/sys"), p)
			if err != nil {
				continue
			}
			old[name] = v
			todo = append(todo, change{p, s.want})
		}
	}
	if len(todo) == 0 {
		return "on"
	}
	// what they were comes first: a crash in between never loses it
	b, _ := json.Marshal(old)
	if err := os.WriteFile(e.File+".tmp", b, 0o600); err != nil {
		return "the settings from before could not be kept: " + err.Error()
	}
	if err := os.Rename(e.File+".tmp", e.File); err != nil {
		return "the settings from before could not be kept: " + err.Error()
	}
	var failed error
	n := 0
	for _, c := range todo {
		if err := os.WriteFile(c.path, []byte(strconv.Itoa(c.want)+"\n"), 0o644); err != nil {
			failed = err
			n++
		}
	}
	switch {
	case failed == nil:
		for _, c := range todo { // written is not yet in force: some systems take the value and keep theirs
			if v, err := e.read(c.path); err != nil || v != c.want {
				name, _ := filepath.Rel(e.path("proc/sys"), c.path)
				return "the kernel did not take " + name
			}
		}
		return "on"
	case errors.Is(failed, syscall.EROFS) || errors.Is(failed, fs.ErrPermission):
		return "this server's kernel belongs to its host (a container): its settings can only be changed there"
	}
	return fmt.Sprintf("%d of the kernel's settings could not be changed: %v", n, failed)
}

const (
	aptConf     = "/etc/apt/apt.conf.d/99meridian-guard"
	restartConf = "/etc/needrestart/conf.d/meridian.conf"
	tryAgain    = time.Hour
)

const aptBody = `// Rosélune's security mode: the system installs its security updates by itself.
// Turn it off in the panel (Security > Protection), which removes this file.
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
`

// needrestart restarts services after an update; Rosélune's carry their own libraries and must not drop
// users' connections for nothing.
const restartBody = `# Rosélune: its services are not restarted along with others after an update
$nrconf{override_rc}{qr(^meridian)} = 0;
`

// Updates has the system install its security updates by itself (on), or leaves that to its own settings
// again. It says "on", or why not ("" when off).
func (e *Engine) Updates(ctx context.Context, on bool) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !on {
		_ = os.Remove(e.path(aptConf))
		return ""
	}
	if fi, err := os.Stat(e.path("/etc/apt/apt.conf.d")); err != nil || !fi.IsDir() {
		return "this works on Debian and Ubuntu only: turn on the system's own automatic updates by hand"
	}
	if fi, err := os.Stat(e.path("/etc/needrestart/conf.d")); err == nil && fi.IsDir() {
		if err := keep(e.path(restartConf), restartBody); err != nil {
			return "writing " + restartConf + ": " + err.Error()
		}
	}
	if _, err := os.Stat(e.path("/usr/bin/unattended-upgrade")); err != nil {
		if e.why != "" && e.now().Sub(e.tried) < tryAgain {
			return e.why
		}
		e.tried = e.now()
		if e.why = e.install(ctx); e.why != "" {
			return e.why
		}
	}
	if err := keep(e.path(aptConf), aptBody); err != nil {
		return "writing " + aptConf + ": " + err.Error()
	}
	if _, err := os.Stat(e.path("/run/systemd/system")); err == nil {
		for _, unit := range []string{"apt-daily.timer", "apt-daily-upgrade.timer"} {
			out, _ := e.run(ctx, "systemctl", "is-enabled", unit)
			if s := strings.TrimSpace(out); s == "disabled" || strings.HasPrefix(s, "masked") {
				return unit + " is turned off on this server - turn it on: systemctl unmask " + unit + " && systemctl enable --now " + unit
			}
		}
	}
	return "on"
}

// Remove puts everything back: the agent is leaving this server.
func (e *Engine) Remove() {
	e.Kernel(false)
	e.Updates(context.Background(), false)
	_ = os.Remove(e.path(restartConf))
}

// install puts the system's own package for it in place, from the archives the server already uses.
func (e *Engine) install(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	const lock = "DPkg::Lock::Timeout=120"
	_, _ = e.run(ctx, "apt-get", "-q", "-o", lock, "update") // a list that is old may still do
	if out, err := e.run(ctx, "apt-get", "-q", "-y", "-o", lock, "--no-install-recommends", "install", "unattended-upgrades"); err != nil {
		return "unattended-upgrades could not be installed (" + lastLine(out, err) + ") - it is tried again every hour"
	}
	if _, err := os.Stat(e.path("/usr/bin/unattended-upgrade")); err != nil {
		return "unattended-upgrades is not there after installing it - install it by hand: apt-get install unattended-upgrades"
	}
	return ""
}

func lastLine(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		if len(l) > 200 {
			l = strings.ToValidUTF8(l[:200], "")
		}
		return l
	}
	return err.Error()
}

// keep writes a file unless it is there already as it should be.
func keep(path, body string) error {
	if b, err := os.ReadFile(path); err == nil && string(b) == body {
		return nil
	}
	return os.WriteFile(path, []byte(body), 0o644)
}
