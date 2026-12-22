package health

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"meridian/internal/agent/sshd"
	"meridian/internal/proto"
)

func md5sum(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// TestShells: a shell driven over a connection to the internet is found;
// one with a terminal, one that answers somebody's connection and one inside a private network are not.
func TestShells(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	shell := func(pid int, inode string) {
		h.proc(pid, "bash", "/usr/bin/bash", 0, 0)
		h.link("proc/"+strconv.Itoa(pid)+"/fd/0", inode)
		h.link("proc/"+strconv.Itoa(pid)+"/fd/1", inode)
	}
	shell(500, "/dev/pts/0")
	shell(501, "socket:[9001]")
	h.connect("192.0.2.1", 45000, "10.0.0.5", 4444, 9001)
	shell(502, "socket:[9002]")
	h.connect("192.0.2.1", 22, "198.51.100.7", 50000, 9002)
	h.flush()
	if got := step(t, h, m, 0); len(got) != 0 {
		t.Fatalf("harmless shells: %v", keys(got))
	}
	shell(503, "socket:[9003]")
	h.connect("192.0.2.1", 45001, "8.8.4.4", 4444, 9003)
	h.flush()
	got := step(t, h, m, 5*time.Minute)
	f := got["shell:bash:8.8.4.4"]
	if len(got) != 1 || f.Severity != proto.SevCritical || f.Fix == nil || f.Fix.PID != 503 || proto.WatchOf(f.Kind, f.Key) != "shells" {
		t.Errorf("a reverse shell: %+v", got)
	}
}

// TestSystemPrograms: a program that is not what its package installed is found at the second look, an
// upgrade and one the administrator diverted are not.
func TestSystemPrograms(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	info := "var/lib/dpkg/info/"
	h.write("usr/sbin/sshd", "sshd 1")
	h.write("usr/bin/ss", "ss 1")
	h.write("usr/bin/ps", "mine")
	h.write(info+"openssh-server.md5sums", md5sum("sshd 1")+"  usr/sbin/sshd\n"+md5sum("x")+"  usr/share/doc/sshd\n")
	h.write(info+"iproute2:amd64.md5sums", md5sum("ss 1")+"  usr/bin/ss\n")
	h.write(info+"procps.md5sums", md5sum("ps 1")+"  usr/bin/ps\n")
	h.write("var/lib/dpkg/diversions", "/usr/bin/ps\n/usr/bin/ps.distrib\nlocal\n")
	step(t, h, m, 0)
	h.write("usr/bin/ss", "ss 22") // being upgraded: the list comes a moment later
	if got := step(t, h, m, 5*time.Minute); len(got) != 0 {
		t.Errorf("in the middle of an upgrade: %v", keys(got))
	}
	h.write(info+"iproute2:amd64.md5sums", md5sum("ss 22")+"  usr/bin/ss\n")
	h.write("usr/sbin/sshd", "sshd with a back door")
	if got := step(t, h, m, 5*time.Minute); len(got) != 0 {
		t.Errorf("at the first look: %v", keys(got))
	}
	got := step(t, h, m, 5*time.Minute)
	if f := got["system:/usr/sbin/sshd"]; len(got) != 1 || f.Severity != proto.SevHigh || proto.WatchOf(f.Kind, f.Key) != "system_programs" {
		t.Errorf("a replaced sshd: %+v", got)
	}
	h.write("usr/sbin/sshd", "sshd 1")
	step(t, h, m, 5*time.Minute)
	if len(m.s.Active) != 0 {
		t.Errorf("installed again, still held: %v", m.s.Active)
	}
}

// TestLogs: a sign-in log that was emptied or deleted is told of; one that logrotate moved or copied away
// is not.
func TestLogs(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	h.clock = time.Now() // the copies' times are real
	h.write("var/log/wtmp", strings.Repeat("x", 4096))
	h.write("var/log/btmp", strings.Repeat("x", 2048))
	step(t, h, m, 0)
	// rotated by renaming, and by copying
	if err := os.Rename(h.path("var/log/wtmp"), h.path("var/log/wtmp.1")); err != nil {
		t.Fatal(err)
	}
	h.write("var/log/wtmp", "")
	h.write("var/log/btmp-20261222", strings.Repeat("x", 2048))
	h.write("var/log/btmp", "")
	if got := step(t, h, m, time.Minute); len(got) != 0 {
		t.Errorf("rotated: %v", keys(got))
	}
	h.write("var/log/wtmp", strings.Repeat("y", 100))
	h.write("var/log/auth.log", strings.Repeat("a line\n", 100))
	step(t, h, m, time.Hour)
	h.write("var/log/wtmp", "")
	_ = os.Remove(h.path("var/log/auth.log"))
	got := step(t, h, m, 5*time.Minute)
	if len(got) != 2 || got["logs:/var/log/wtmp"].Severity != proto.SevHigh || !strings.Contains(got["logs:/var/log/auth.log"].Title, "deleted") {
		t.Errorf("cleared: %+v", got)
	}
}

// TestDiskAndUpdates: a disk that fills up is told of twice at most; security updates once they waited a
// day - and apt is not asked at every scan.
func TestDiskAndUpdates(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	free, asked := uint64(20), 0
	wait := []string{"openssl", "openssh-server"}
	m.Disk = func(string) (uint64, uint64, error) { return 100, free, nil }
	m.Updates = func(context.Context) ([]string, error) { asked++; return wait, nil }
	if got := step(t, h, m, 0); len(got) != 0 {
		t.Errorf("at first: %v", keys(got))
	}
	free = 8
	if got := step(t, h, m, 5*time.Minute); len(got) != 1 || got["disk:/"].Severity != proto.SevWarning || asked != 1 {
		t.Errorf("nearly full: %v (apt asked %d times)", keys(got), asked)
	}
	free = 1
	if got := step(t, h, m, 13*time.Hour); len(got) != 1 || got["disk-full:/"].Severity != proto.SevHigh || asked != 2 {
		t.Errorf("full: %v (apt asked %d times)", keys(got), asked)
	}
	free = 50
	if got := step(t, h, m, 12*time.Hour); len(got) != 1 || !strings.Contains(got["security-updates"].Detail, "openssl, openssh-server") {
		t.Errorf("waiting: %+v", got)
	}
	wait = nil
	step(t, h, m, 13*time.Hour)
	if len(m.s.Active) != 0 {
		t.Errorf("installed, still held: %v", m.s.Active)
	}
	out := "NOTE: This is only a simulation!\nInst openssl [3.0.11-1] (3.0.13-1 Debian-Security:12/stable-security [arm64])\n" +
		"Inst vim [9] (10 Debian:12.9/stable [arm64])\nInst libssl3:arm64 (3.0.2 Ubuntu:22.04/jammy-updates, Ubuntu:22.04/jammy-security [arm64]) []\nConf openssl (3)\n"
	if got := securityOf(out); !slices.Equal(got, []string{"openssl", "libssl3:arm64"}) {
		t.Errorf("apt's simulation: %v", got)
	}
}

// TestWatchOff: what the supervisor turned off is not told of; turned on again, only what happens from then
// on is - and what still holds.
func TestWatchOff(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	own := m.Own
	off := []string{"cron", "load"}
	m.Own = func() (Own, bool) { o, ok := own(); o.Off = off; return o, ok }
	step(t, h, m, 0)
	h.appendTo("etc/crontab", "* * * * * root x\n")
	h.write("proc/loadavg", "9 9 9 1/100 1000\n")
	h.appendTo("etc/sudoers", "x ALL=(ALL) ALL\n")
	if got := step(t, h, m, 5*time.Minute); len(got) != 1 || got["file:/etc/sudoers"].Key == "" {
		t.Errorf("turned off: %v", keys(got))
	}
	off = nil
	if got := step(t, h, m, 5*time.Minute); len(got) != 1 || got["load"].Key == "" {
		t.Errorf("turned on again: %v", keys(got))
	}
	h.appendTo("etc/crontab", "* * * * * root y\n")
	if got := step(t, h, m, 5*time.Minute); len(got) != 1 || got["file:/etc/crontab"].Key == "" {
		t.Errorf("a change after that: %v", keys(got))
	}
}

// TestOtherKeyPlaces: SSH told to read its keys elsewhere is followed there - the keys already there are
// learned, one added later is told of (without the button, which knows the usual places only). A service's
// own file is watched, a link to the system's is not.
func TestOtherKeyPlaces(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	place := ".ssh/authorized_keys"
	m.SSHD = func(context.Context) (sshd.Settings, error) {
		return sshd.Settings{"authorizedkeysfile": {place}, "port": {"22"}}, nil
	}
	h.write("etc/systemd/system/app.service", "[Service]\nExecStart=/opt/app\n")
	h.write("lib/systemd/system/ssh.service", "one\n")
	h.link("etc/systemd/system/sshd.service", h.path("lib/systemd/system/ssh.service"))
	h.write("etc/systemd/system/meridian-agent.service", "one\n")
	step(t, h, m, 0)
	h.write("etc/ssh/keys/root", opsKey+"\n")
	place = "/etc/ssh/keys/%u .ssh/authorized_keys"
	if got := step(t, h, m, 5*time.Minute); len(got) != 0 {
		t.Errorf("a new place: %v", keys(got))
	}
	h.appendTo("etc/ssh/keys/root", evilKey+"\n")
	h.write("etc/systemd/system/app.service", "[Service]\nExecStart=/opt/other\n")
	h.write("lib/systemd/system/ssh.service", "two\n")
	h.write("etc/systemd/system/meridian-agent.service", "two\n")
	got := step(t, h, m, 5*time.Minute)
	if f := got["ssh_keys:root:"+evilFP]; f.Key == "" || f.Fix != nil {
		t.Errorf("a key added there: %+v", f)
	}
	if len(got) != 2 || got["file:/etc/systemd/system/app.service"].Kind != proto.FindService {
		t.Errorf("found: %v", keys(got))
	}
}

// TestKeyWorked: a key that signed in - since the check began, or in the lines from before - and nothing else.
func TestKeyWorked(t *testing.T) {
	h := newHost(t)
	m := h.monitor(filepath.Join(t.TempDir(), "health.json"))
	step(t, h, m, 0)
	h.appendTo("var/log/auth.log", "Oct  9 12:01:00 box sshd[9]: Accepted password for root from 203.0.113.5 port 5000 ssh2\n")
	step(t, h, m, 5*time.Minute)
	if m.KeyWorked(nil) {
		t.Error("a password counted")
	}
	line := "Oct  9 12:06:00 box sshd[9]: Accepted publickey for root from 203.0.113.5 port 5001 ssh2: ED25519 " + opsFP + "\n"
	if !m.KeyWorked([]string{line}) {
		t.Error("the lines from before did not count")
	}
	h.appendTo("var/log/auth.log", line)
	step(t, h, m, 5*time.Minute)
	if !m.KeyWorked(nil) {
		t.Error("a key sign-in did not count")
	}
}
