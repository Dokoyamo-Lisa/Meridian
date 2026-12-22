package health

import (
	"context"
	"crypto/md5" //nolint:gosec // dpkg keeps MD5 sums of the files it installed: this compares with those
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"meridian/internal/agent/protect"
	"meridian/internal/proto"
)

// ---------------------------------------------------------------- shells driven from outside

var shellNames = []string{"sh", "bash", "dash", "zsh", "ash", "ksh", "mksh", "csh", "tcsh", "fish", "busybox"}

// shellSockets are the sockets that shells read their commands from (what they type into and what
// they print to), by the shell. A shell a person or sshd started has a terminal or a pipe there.
func (sc *scan) shellSockets() map[uint64]*proc {
	out := map[uint64]*proc{}
	for _, p := range sc.procs {
		if p.kthread || p.exe == "" || !slices.Contains(shellNames, filepath.Base(p.exe)) {
			continue
		}
		var ino [2]uint64
		for fd := range ino {
			link, err := os.Readlink(sc.m.path(fmt.Sprintf("proc/%d/fd/%d", p.pid, fd)))
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				break
			}
			ino[fd], _ = strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]"), 10, 64)
		}
		if ino[0] != 0 && ino[0] == ino[1] && len(out) < 100 {
			out[ino[0]] = p
		}
	}
	return out
}

// checkShells: a shell whose commands come over a connection this server made to an address on the
// internet - how an intruder who got a foothold drives a server (a reverse shell).
func (sc *scan) checkShells(shells map[uint64]*proc, socks []sock, serving map[uint16]bool) {
	for _, s := range socks {
		p := shells[s.inode]
		if p == nil || serving[s.local.Port()] || !protect.Public(s.remote.Addr()) {
			continue
		}
		f := proto.Finding{Key: "shell:" + filepath.Base(p.exe) + ":" + s.remote.Addr().Unmap().String(), Kind: proto.FindProcess, Severity: proto.SevCritical,
			Title: "A shell on this server is driven from " + s.remote.Addr().Unmap().String(),
			Detail: sc.describe(p) + ", taking its commands over a connection to " + s.remote.String() +
				". Intruders work this way. Stop it, then look for how they got in.", Fix: stopFix(p),
			Evidence: sc.evidence(p, []string{"takes its commands from " + s.remote.String()})}
		sc.calls[p] = "it takes its commands from " + s.remote.String()
		sc.last(f)
	}
}

// ---------------------------------------------------------------- the system's own programs

// systemPrograms are what intruders replace to hide or to collect passwords, by the package that
// installs them (Debian and Ubuntu: dpkg keeps a checksum of every file).
var systemPrograms = map[string][]string{
	"openssh-server": {"sshd", "sshd-session"}, "openssh-client": {"ssh"}, "sudo": {"sudo"},
	"util-linux": {"su", "login"}, "login": {"login", "su"}, "passwd": {"passwd"},
	"procps": {"ps", "top"}, "coreutils": {"ls"}, "iproute2": {"ss"}, "net-tools": {"netstat"}, "findutils": {"find"},
	"lsof": {"lsof"}, "bash": {"bash"}, "dash": {"dash"}, "cron": {"cron", "crontab"}, "systemd": {"systemd", "systemctl", "journalctl"},
	"libpam-modules": {"pam_unix.so"},
}

var md5RE = regexp.MustCompile(`^[0-9a-f]{32}$`)

// checkSystemPrograms compares them with what their packages installed. A file that differs for two
// scans counts: while a package is upgraded its files are newer than its checksums for a moment.
func (sc *scan) checkSystemPrograms() {
	m := sc.m
	sc.next.System = map[string]fileSum{}
	diverted, _ := readSmall(m.path("/var/lib/dpkg/diversions"), 1<<20)
	moved := strings.Split(string(diverted), "\n")
	pkgs := make([]string, 0, len(systemPrograms))
	for p := range systemPrograms {
		pkgs = append(pkgs, p)
	}
	sort.Strings(pkgs)
	for _, pkg := range pkgs {
		lists, _ := filepath.Glob(m.path("/var/lib/dpkg/info/" + pkg + ".md5sums"))
		more, _ := filepath.Glob(m.path("/var/lib/dpkg/info/" + pkg + ":*.md5sums"))
		for _, list := range append(lists, more...) {
			b, err := readSmall(list, 1<<20)
			if err != nil {
				continue
			}
			for _, l := range strings.Split(string(b), "\n") {
				want, rel, ok := strings.Cut(l, "  ")
				if !ok || !md5RE.MatchString(want) || strings.Contains(rel, "..") || !slices.Contains(systemPrograms[pkg], filepath.Base(rel)) ||
					strings.HasPrefix(rel, "usr/share/") || strings.HasPrefix(rel, "etc/") {
					continue
				}
				p := "/" + rel
				if slices.Contains(moved, p) {
					continue // the administrator had dpkg put another file there
				}
				got, ok := sumProgram(m.path(p), sc.prev.System[p], sc.at)
				if !ok {
					continue
				}
				sc.next.System[p] = got
				m.mu.Lock()
				if m.binWrong == nil {
					m.binWrong = map[string]int{}
				}
				if got.SHA != want {
					m.binWrong[p]++
				} else {
					delete(m.binWrong, p)
				}
				n := m.binWrong[p]
				m.mu.Unlock()
				if n < 2 {
					continue
				}
				sc.last(proto.Finding{Key: "system:" + p, Kind: proto.FindBinary, Severity: proto.SevHigh,
					Title: "A system program is not the one its package installed: " + p,
					Detail: "It differs from the file of the package " + pkg + ". Intruders replace such programs to hide or to collect passwords. " +
						"Unless you built it yourself, look for how they got in, and install the package again (apt-get install --reinstall " + pkg + ")."})
			}
		}
	}
}

// sumProgram is a program's MD5 (as fileSum.SHA), reused while the file looks the same and is less than
// a day old.
func sumProgram(path string, old fileSum, now time.Time) (fileSum, bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 64<<20 {
		return fileSum{}, false
	}
	s := stamp(fi)
	if old.SHA != "" && old.Size == s.Size && old.Mod == s.Mod && old.Chg == s.Chg && old.Inode == s.Inode && now.Sub(time.Unix(old.At, 0)) < rehashAge {
		return old, true
	}
	f, err := os.Open(path)
	if err != nil {
		return fileSum{}, false
	}
	defer f.Close()
	h := md5.New() //nolint:gosec // see the import
	if _, err := io.Copy(h, io.LimitReader(f, 64<<20)); err != nil {
		return fileSum{}, false
	}
	s.SHA, s.At = hex.EncodeToString(h.Sum(nil)), now.Unix()
	return s, true
}

// ---------------------------------------------------------------- the sign-in logs

// signInLogs record who signed in: what intruders empty when they leave.
var signInLogs = []struct{ path, sev string }{
	{"/var/log/auth.log", proto.SevHigh}, {"/var/log/secure", proto.SevHigh}, {"/var/log/wtmp", proto.SevHigh}, {"/var/log/btmp", proto.SevWarning},
}

// checkLogs: a sign-in log that shrank or disappeared without having been rotated (logrotate leaves the
// old one beside it).
func (sc *scan) checkLogs() {
	sc.next.Logs = map[string]fileSum{}
	for _, l := range signInLogs {
		full := sc.m.path(l.path)
		old, had := sc.prev.Logs[l.path]
		fi, err := os.Lstat(full)
		there := err == nil && fi.Mode().IsRegular()
		if there {
			s := stamp(fi)
			sc.next.Logs[l.path] = fileSum{Size: s.Size, Inode: s.Inode}
		}
		if sc.first || !had || old.Size == 0 {
			continue
		}
		cur := sc.next.Logs[l.path]
		if there && cur.Inode == old.Inode && cur.Size >= old.Size {
			continue
		}
		if sc.rotated(full, old) {
			continue
		}
		what := "was emptied"
		if !there {
			what = "was deleted"
		}
		sc.event(proto.Finding{Key: "logs:" + l.path, Kind: proto.FindLogs, Severity: l.sev,
			Title: "A sign-in log " + what + ": " + l.path,
			Detail: fmt.Sprintf("It held %d KB at the check before, and no rotated copy of it is there. Intruders clear it to hide who signed in - unless you cleaned it up yourself.",
				max(old.Size/1024, 1))})
	}
}

// rotated says whether a log's old content went into a copy beside it since the scan before.
func (sc *scan) rotated(full string, old fileSum) bool {
	copies, _ := filepath.Glob(full + ".*")
	dated, _ := filepath.Glob(full + "-*")
	for _, c := range append(copies, dated...) {
		fi, err := os.Lstat(c)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			continue
		}
		s := stamp(fi)
		if s.Inode != 0 && s.Inode == old.Inode || max(s.Chg, s.Mod) >= time.Unix(sc.prev.ScannedAt, 0).Add(-time.Minute).UnixNano() {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- the disk

// checkDisk: a file system that is nearly full - users' connections go on, but the system cannot write
// its logs, updates or certificates.
func (sc *scan) checkDisk() {
	use := sc.m.Disk
	if use == nil {
		if sc.m.Root != "/" {
			return
		}
		use = diskUse
	}
	var seen []uint64 // one disk under several folders counts once
	for _, dir := range []string{"/", "/var", "/var/lib/meridian-agent"} {
		total, free, err := use(dir)
		if err != nil || total == 0 || slices.Contains(seen, total) {
			continue
		}
		seen = append(seen, total)
		used := 100 - int(free*100/total)
		if used < 90 {
			continue
		}
		key, sev, title := "disk:"+dir, proto.SevWarning, "The disk is nearly full"
		if used >= 97 {
			key, sev, title = "disk-full:"+dir, proto.SevHigh, "The disk is full"
		}
		sc.last(proto.Finding{Key: key, Kind: proto.FindDisk, Severity: sev, Title: title,
			Detail: fmt.Sprintf("%d%% of %s is used, %.1f GB are free. When it is full, the server can no longer write logs, updates or certificates. "+
				"Look for what grew (du -xh / | sort -h | tail) - old logs and container images are the usual ones.", used, dir, float64(free)/(1<<30))})
	}
}

// ---------------------------------------------------------------- security updates

const (
	updatesEvery = 12 * time.Hour // how often the package manager is asked (it takes a second of processor time)
	updatesGrace = 24 * time.Hour // a system that updates itself has this long before anything is said
)

// checkUpdates: security updates of the system that have waited for more than a day.
func (sc *scan) checkUpdates(ctx context.Context) {
	sc.next.Waiting, sc.next.WaitSince, sc.next.WaitAt = sc.prev.Waiting, sc.prev.WaitSince, sc.prev.WaitAt
	list := sc.m.Updates
	if list == nil {
		if sc.m.Root != "/" {
			return
		}
		list = aptUpdates
	}
	if slices.Contains(sc.own.Off, "updates") {
		return // not wanted: the package manager is not asked at all
	}
	due := sc.at.Sub(time.Unix(sc.prev.WaitAt, 0)) >= updatesEvery
	if fi, err := os.Stat(sc.m.path("/var/lib/dpkg/status")); err == nil && len(sc.prev.Waiting) > 0 && fi.ModTime().Unix() > sc.prev.WaitAt {
		due = true // something was installed: maybe they were
	}
	if due {
		sc.next.WaitAt = sc.at.Unix()
		if got, err := list(ctx); err == nil {
			sc.next.Waiting = got
			switch {
			case len(got) == 0:
				sc.next.WaitSince = 0
			case sc.prev.WaitSince == 0 || !slices.ContainsFunc(got, func(p string) bool { return slices.Contains(sc.prev.Waiting, p) }):
				// the first, or all others than last time: those were installed
				sc.next.WaitSince = sc.at.Unix()
			}
		}
	}
	n := len(sc.next.Waiting)
	if n == 0 || sc.at.Sub(time.Unix(sc.next.WaitSince, 0)) < updatesGrace {
		return
	}
	names := strings.Join(sc.next.Waiting[:min(n, 8)], ", ")
	if n > 8 {
		names += fmt.Sprintf(" and %d more", n-8)
	}
	sc.last(proto.Finding{Key: "security-updates", Kind: proto.FindUpdate, Severity: proto.SevWarning,
		Title:  "Security updates of the system wait to be installed",
		Detail: names + ". Install them (apt-get update && apt-get upgrade), or let the server do it by itself: Security › Protection."})
}

var aptInstRE = regexp.MustCompile(`^Inst ([a-z0-9][a-z0-9+.:-]{0,100}) .*\(\S+ ([^)]*)\)`)

// aptUpdates asks apt which updates it would install, and keeps those from a security archive. It only
// simulates: nothing is installed, and no lock is taken.
func aptUpdates(ctx context.Context) ([]string, error) {
	apt, err := exec.LookPath("apt-get")
	if err != nil {
		return nil, errors.New("no apt here")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, apt, "-s", "-q", "-o", "Debug::NoLocking=1", "--with-new-pkgs", "upgrade")
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return securityOf(string(out)), nil
}

// securityOf reads apt's simulation: "Inst openssl [3.0.11-1] (3.0.13-1 Debian-Security:12/stable-security [amd64])".
func securityOf(out string) []string {
	var list []string
	for _, l := range strings.Split(out, "\n") {
		if m := aptInstRE.FindStringSubmatch(l); m != nil && strings.Contains(strings.ToLower(m[2]), "security") && len(list) < 500 {
			list = append(list, m[1])
		}
	}
	return list
}
