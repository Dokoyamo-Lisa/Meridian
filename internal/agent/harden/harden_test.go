package harden

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, root, p, body string) {
	t.Helper()
	full := filepath.Join(root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(root, p string) string {
	b, _ := os.ReadFile(filepath.Join(root, p))
	return strings.TrimSpace(string(b))
}

// TestKernel: loose settings become safe and strict ones stay; turned off, exactly what this changed goes
// back - not what somebody changed since - also when the agent started again in between.
func TestKernel(t *testing.T) {
	root := t.TempDir()
	before := map[string]string{"net/ipv4/tcp_syncookies": "0", "net/ipv4/conf/all/accept_redirects": "1", "net/ipv4/conf/eth0/send_redirects": "1",
		"kernel/kptr_restrict": "2", "kernel/dmesg_restrict": "0", "fs/suid_dumpable": "2", "fs/protected_regular": "2", "net/ipv4/ip_forward": "1"}
	for p, v := range before {
		put(t, root, "proc/sys/"+p, v+"\n")
	}
	e := &Engine{Root: root, File: filepath.Join(root, "harden.json")}
	if got := e.Kernel(true); got != "on" {
		t.Fatalf("on: %q", got)
	}
	for p, v := range map[string]string{"net/ipv4/tcp_syncookies": "1", "net/ipv4/conf/all/accept_redirects": "0", "net/ipv4/conf/eth0/send_redirects": "0",
		"kernel/kptr_restrict": "2", "kernel/dmesg_restrict": "1", "fs/suid_dumpable": "0", "fs/protected_regular": "2", "net/ipv4/ip_forward": "1"} {
		if got := get(root, "proc/sys/"+p); got != v {
			t.Errorf("%s = %s, want %s", p, got, v)
		}
	}
	e = &Engine{Root: root, File: e.File} // the agent starts again
	put(t, root, "proc/sys/net/ipv4/conf/wg0/accept_redirects", "1\n")
	if got := e.Kernel(true); got != "on" || get(root, "proc/sys/net/ipv4/conf/wg0/accept_redirects") != "0" {
		t.Errorf("a new interface: %q", got)
	}
	put(t, root, "proc/sys/kernel/dmesg_restrict", "2\n") // somebody else's since
	before["kernel/dmesg_restrict"] = "2"
	if got := e.Kernel(false); got != "" {
		t.Errorf("off: %q", got)
	}
	for p, v := range before {
		if got := get(root, "proc/sys/"+p); got != v {
			t.Errorf("after off %s = %s, want %s", p, got, v)
		}
	}
	if _, err := os.Stat(e.File); err == nil {
		t.Error("what was kept is still there")
	}
}

// TestUpdates: Debian's own unattended-upgrades does it - installed when it is missing, not tried over and
// over - and off removes what was written.
func TestUpdates(t *testing.T) {
	root := t.TempDir()
	clock := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	var ran []string
	fail, timer := true, "enabled"
	e := &Engine{Root: root, File: filepath.Join(root, "h.json"), Now: func() time.Time { return clock }}
	e.Run = func(_ context.Context, name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		ran = append(ran, line)
		switch {
		case strings.Contains(line, " install "):
			if fail {
				return "Reading...\nE: Could not get lock", errors.New("exit status 100")
			}
			put(t, root, "usr/bin/unattended-upgrade", "x")
		case strings.Contains(line, "is-enabled"):
			return timer, nil
		}
		return "", nil
	}
	ctx := context.Background()
	if got := e.Updates(ctx, true); !strings.Contains(got, "Debian and Ubuntu") || len(ran) != 0 {
		t.Errorf("another system: %q %v", got, ran)
	}
	put(t, root, "etc/apt/apt.conf.d/20auto-upgrades", "")
	put(t, root, "etc/needrestart/conf.d/x.conf", "")
	put(t, root, "run/systemd/system/x", "")
	if got := e.Updates(ctx, true); !strings.Contains(got, "Could not get lock") || len(ran) != 2 {
		t.Errorf("a failed install: %q %v", got, ran)
	}
	if e.Updates(ctx, true); len(ran) != 2 {
		t.Errorf("tried again at once: %v", ran)
	}
	clock, fail = clock.Add(2*time.Hour), false
	if got := e.Updates(ctx, true); got != "on" {
		t.Errorf("installed: %q", got)
	}
	if !strings.Contains(get(root, aptConf), `Unattended-Upgrade "1"`) || !strings.Contains(get(root, restartConf), "meridian") {
		t.Error("the settings were not written")
	}
	timer = "masked"
	if got := e.Updates(ctx, true); !strings.Contains(got, "apt-daily.timer") {
		t.Errorf("its timer is off: %q", got)
	}
	if e.Updates(ctx, false); get(root, aptConf) != "" {
		t.Error("off left the settings")
	}
}
