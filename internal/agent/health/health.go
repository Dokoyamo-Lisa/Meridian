// Package health is the agent's health check: a light scan every few minutes that looks for signs
// that the server was broken into or is abused - crypto-miners, programs running from temporary
// folders, new ports, accounts, SSH keys, scheduled tasks and services, kernel modules, SSH
// sign-ins, traffic Meridian does not account for, Meridian's own programs changed.
//
// The first scan only records what is normal on the server (the baseline, kept on disk); findings
// are about what changed after it, plus things that are bad in themselves. Findings go to the panel
// in reports. The check only tells: it never stops, blocks or changes anything. A finding may offer
// a fix (proto.Fix) - what agent/protect would do about it once the supervisor confirms it.
//
// It reads /proc and files and runs no shell; the one command it runs (journalctl) gets fixed
// arguments and a cursor it checked. It runs at the lowest CPU and disk priority, hashes large files
// only when they change, and bounds everything it keeps.
package health

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"

	"meridian/internal/agent/hostfw"
	"meridian/internal/agent/listen"
	"meridian/internal/agent/sshd"
	"meridian/internal/proto"
)

// Own is what Meridian itself runs on the server, from the panel's state.
type Own struct {
	Ports   map[string]bool   // "tcp:443", "udp:8443": protocols, WireGuard, forwards and the agent's own ports
	Data    string            // the agent's data folder: Meridian's cores live in <Data>/cores
	Agent   string            // the agent's program file
	Digests map[string]string // SHA-256 of release files the panel vouched for, "core/version/asset"
	Serves  map[string]bool   // those of Ports that one of Rosélune's own programs must hold
	Off     []string          // what the supervisor does not want to hear of (proto.Watches)
}

// Monitor runs the health check. Set the fields before Run.
type Monitor struct {
	Root  string        // "/" on a server; tests use a folder with their own proc, etc and var
	File  string        // where the baseline and the findings not yet delivered are kept
	Every time.Duration // between scans (0 = ScanEvery)
	// Own says what Meridian runs here; false while the agent has no state yet (the scan then waits)
	Own func() (Own, bool)
	// Journal reads sshd's lines from the system journal after cursor, or since since when cursor is
	// empty; nil (no systemd) means the log files
	Journal func(ctx context.Context, cursor string, since time.Time) (lines []string, next string, err error)
	Self    string // the running agent's program, to hash ("/proc/self/exe"); "" = not checked
	Cores   int    // processor cores (0 = runtime.NumCPU())
	Now     func() time.Time
	// SSHD reads the SSH server's effective settings (sshd -T); nil = sshd.Read on a server, nothing
	// in tests that leave it out
	SSHD func(ctx context.Context) (sshd.Settings, error)
	// OnMiner hears, at every scan, of each known crypto-miner that is seen at work: its name or its
	// command line is a miner's, and it uses the processor or is connected to a pool (the security
	// mode stops those, and nothing on less)
	OnMiner func(f proto.Finding)
	// Firewall reads the host's own firewall rules (nil: not asked)
	Firewall func() *hostfw.View
	// Guards says which protections the supervisor asked for are not in force, and why (nil: not asked)
	Guards func() []proto.GuardCheck
	// Mine says whether a file (its path and digest) or a key ("ssh_keys:<account>" and its fingerprint) is
	// as the supervisor had Rosélune leave it (the one-click setup): no news (nil: not asked)
	Mine func(what, sum string) bool
	// Updates lists the security updates that wait (nil = apt's on a server, nothing in tests); Disk is
	// how large a file system is and how much of it is free (nil = the real one on a server)
	Updates func(ctx context.Context) ([]string, error)
	Disk    func(path string) (total, free uint64, err error)

	askOnce sync.Once
	ask     chan chan struct{} // scans asked for (ScanNow)

	mu       sync.Mutex
	s        saved
	loaded   bool
	selfSum  string
	scans    int64 // scans since the agent started
	reported int64 // the scan the last health report was made after
	sent     int64 // ... and the last one that reached the panel

	// in memory only: they start over with the agent
	cpu       map[procKey]cpuSample
	traffic   []trafficSample
	carried   int64 // bytes Meridian's protocols and forwards carried, all told
	binWrong  map[string]int
	owners    map[uint64]listen.Owner // who holds each listening socket, from the last scan
	strangers map[string]string       // Rosélune's ports held by others at the last scan: by whom
	unguarded map[string]bool         // protections not in force at the last scan
	replaced  map[string]bool         // cores' program files the agent put in place again: not a change to flag
}

// saved is what the check keeps on disk.
type saved struct {
	ID         string              `json:"id"`
	BaselineAt int64               `json:"baseline_at"`
	ScannedAt  int64               `json:"scanned_at"`
	Seq        int64               `json:"seq"`
	Files      map[string]fileSum  `json:"files"`  // watched files by path
	Users      map[string]account  `json:"users"`  // /etc/passwd
	Shadow     map[string]string   `json:"shadow"` // a digest of each account's password hash (never the hash)
	Keys       map[string][]string `json:"keys"`   // authorized key fingerprints per file
	Services   []string            `json:"services"`
	Modules    []string            `json:"modules"`
	Ports      []string            `json:"ports"`              // listening at the baseline
	Cores      map[string]fileSum  `json:"cores"`              // Meridian's programs (the agent's and the cores') as last seen
	Expect     string              `json:"expect,omitempty"`   // the agent program the agent is upgrading itself to
	Replaced   []string            `json:"replaced,omitempty"` // cores' program files the agent put in place again, not yet scanned
	SSH        sshPos              `json:"ssh"`
	SSHGood    map[string]int64    `json:"ssh_good,omitempty"`   // addresses that signed in over SSH, and when last: never offered for blocking
	Globs      []string            `json:"globs,omitempty"`      // the watched files' patterns the baseline covers
	KeyAt      int64               `json:"key_at,omitempty"`     // when someone last signed in over SSH with a key
	KeyPlaces  []string            `json:"key_places,omitempty"` // where SSH looks for keys, as the baseline covers it
	System     map[string]fileSum  `json:"system,omitempty"`     // the system's programs, with their MD5 (dpkg's kind) as SHA
	Logs       map[string]fileSum  `json:"logs,omitempty"`       // the sign-in logs' size and inode
	Waiting    []string            `json:"waiting,omitempty"`    // security updates that wait, since when, and when that was looked up
	WaitSince  int64               `json:"wait_since,omitempty"`
	WaitAt     int64               `json:"wait_at,omitempty"`
	Active     map[string]int64    `json:"active"`             // lasting findings that hold now, since when
	Worst      map[string]string   `json:"worst,omitempty"`    // ...and how serious each was when last told
	Bound      map[string]bound    `json:"bound,omitempty"`    // the ports as they were last accepted (listeners.go); nil: an older agent's record
	Units      map[string]int64    `json:"units,omitempty"`    // services whose own file was added or changed, and when
	Covered    map[string]int64    `json:"covered,omitempty"`  // when each part of the scan last saw everything
	Coverage   []proto.Coverage    `json:"coverage,omitempty"` // the last scan's
	Pending    []proto.Finding     `json:"pending,omitempty"`
}

// ScanEvery is how often the check runs.
const ScanEvery = 15 * time.Minute

// Limits on what the check keeps and sends.
const (
	maxPending  = 300 // findings waiting for the panel
	maxPerScan  = 60  // new findings one scan may add
	maxPerSend  = 100 // findings in one report
	defaultScan = ScanEvery
)

func (m *Monitor) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Monitor) path(p string) string { return filepath.Join(m.Root, p) }

func (m *Monitor) cores() int {
	if m.Cores > 0 {
		return m.Cores
	}
	return runtime.NumCPU()
}

// Run scans every few minutes until ctx ends. The first scan waits a little, so the agent has
// applied its state (and Meridian's ports are known) first.
func (m *Monitor) Run(ctx context.Context) {
	if m == nil {
		return
	}
	m.load()
	every := m.Every
	if every <= 0 {
		every = defaultScan
	}
	wait := time.Minute
	for {
		var ran chan struct{} // closed once the scan somebody asked for is over
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case ran = <-m.asks():
		}
		wait = every
		done := make(chan struct{})
		go func() {
			defer close(done)
			// what the scan reads comes from a server that may be broken into: a scan that trips over
			// it is logged and skipped, never the end of the agent
			defer func() {
				if r := recover(); r != nil {
					slog.Error("health: a scan failed", "err", r)
				}
			}()
			// the lowest priority, on a thread of its own that ends with the scan
			lowerPriority()
			m.Scan(ctx)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			return
		}
		if ran != nil {
			close(ran)
		}
	}
}

func (m *Monitor) asks() chan chan struct{} {
	m.askOnce.Do(func() { m.ask = make(chan chan struct{}) })
	return m.ask
}

// ScanNow has the next scan run at once, in its turn, and waits for it (a few minutes at most). Right after
// another one it does nothing: some findings count only once two scans apart saw them.
func (m *Monitor) ScanNow(ctx context.Context) {
	if m == nil {
		return
	}
	m.mu.Lock()
	last := m.s.ScannedAt
	m.mu.Unlock()
	if d := m.now().Unix() - last; d >= 0 && d < 60 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	ran := make(chan struct{})
	select {
	case m.asks() <- ran:
	case <-ctx.Done():
		return
	}
	select {
	case <-ran:
	case <-ctx.Done():
	}
}

// load reads what the check kept, and hashes the running agent, once.
func (m *Monitor) load() {
	m.mu.Lock()
	if m.loaded {
		m.mu.Unlock()
		return
	}
	m.loaded = true
	if b, err := os.ReadFile(m.File); err == nil {
		if err := json.Unmarshal(b, &m.s); err != nil {
			slog.Warn("health: the saved baseline is unreadable - starting a new one", "err", err)
			m.s = saved{}
		}
	}
	m.mu.Unlock()
	if m.Self != "" {
		sum, _ := hashFile(m.path(m.Self), true)
		m.mu.Lock()
		m.selfSum = sum
		m.mu.Unlock()
	}
}

// save writes what the check keeps. The caller holds m.mu.
func (m *Monitor) save() {
	if m.File == "" {
		return
	}
	b, err := json.Marshal(&m.s)
	if err != nil {
		return
	}
	tmp := m.File + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, m.File)
	}
}

// Report is the health part of the next report: the findings the panel does not have yet, and which
// lasting ones hold. nil when nothing changed since the last one that arrived.
func (m *Monitor) Report() *proto.Health {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.s.ID == "" || (len(m.s.Pending) == 0 && m.scans == m.sent) {
		return nil
	}
	h := &proto.Health{ID: m.s.ID, BaselineAt: m.s.BaselineAt, ScannedAt: m.s.ScannedAt, Agent: m.selfSum,
		Active: make([]string, 0, len(m.s.Active)), Coverage: m.s.Coverage}
	m.reported = m.scans
	n := min(len(m.s.Pending), maxPerSend)
	h.Findings = append([]proto.Finding(nil), m.s.Pending[:n]...)
	for k := range m.s.Active {
		h.Active = append(h.Active, k)
	}
	sort.Strings(h.Active)
	return h
}

// Delivered says a report with h reached the panel: its findings are done.
func (m *Monitor) Delivered(h *proto.Health) {
	if m == nil || h == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if h.ID != m.s.ID {
		return
	}
	var top int64
	for _, f := range h.Findings {
		top = max(top, f.Seq)
	}
	m.sent = m.reported
	if top == 0 {
		return
	}
	keep := m.s.Pending[:0]
	for _, f := range m.s.Pending {
		if f.Seq > top {
			keep = append(keep, f)
		}
	}
	m.s.Pending = keep
	m.save()
}

// Carried adds what Meridian's protocols and forwards carried since the last call (bytes, both
// directions): traffic the server sends beyond that is what the traffic check looks at.
func (m *Monitor) Carried(bytes int64) {
	if m == nil || bytes <= 0 {
		return
	}
	m.mu.Lock()
	m.carried += bytes
	m.mu.Unlock()
}

// Upgrading says the agent is replacing its own program with one of this SHA-256: that change is
// expected.
func (m *Monitor) Upgrading(sha string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.s.Expect = sha
	m.save()
	m.mu.Unlock()
}

// Replaced says the agent installed a core's program file again (path, under the agent's data
// directory): the new file is the one to watch, not a change to flag.
// It is kept on disk too: a reinstall restarts the agent within seconds, before the next scan.
func (m *Monitor) Replaced(path string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.replaced == nil {
		m.replaced = map[string]bool{}
	}
	m.replaced[path] = true
	if !slices.Contains(m.s.Replaced, path) && len(m.s.Replaced) < 64 {
		m.s.Replaced = append(m.s.Replaced, path)
		m.save()
	}
	m.mu.Unlock()
}

// wasReplaced says whether the agent put path in place again since the last scan, and forgets it.
func (m *Monitor) wasReplaced(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := slices.Contains(m.s.Replaced, path)
	if kept {
		m.s.Replaced = slices.DeleteFunc(m.s.Replaced, func(p string) bool { return p == path })
		m.save()
	}
	if m.replaced[path] || kept {
		delete(m.replaced, path)
		return true
	}
	return false
}

// Scan runs one scan now.
func (m *Monitor) Scan(ctx context.Context) {
	m.load()
	own, ok := Own{}, false
	if m.Own != nil {
		own, ok = m.Own()
	}
	if !ok {
		return // no state yet: which ports are Meridian's is unknown
	}
	t := m.now()
	m.mu.Lock()
	first := m.s.ID == ""
	if first {
		m.s = saved{ID: newID(), BaselineAt: t.Unix()}
	}
	prev := m.s
	sc := &scan{m: m, own: own, at: t, first: first, prev: &prev, next: &saved{}}
	m.mu.Unlock()
	sc.run(ctx)

	// who hears of miners at work hears of them once the lock is let go
	defer func() {
		if m.OnMiner != nil {
			for _, f := range sc.minersAtWork() {
				m.OnMiner(f)
			}
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.s.ID != prev.ID { // a reset happened meanwhile (it cannot, but never mix two baselines)
		return
	}
	n := sc.next
	m.s.ScannedAt = t.Unix()
	m.s.Files, m.s.Users, m.s.Shadow, m.s.Keys = n.Files, n.Users, n.Shadow, n.Keys
	m.s.Services, m.s.Modules, m.s.Cores, m.s.SSH = n.Services, n.Modules, n.Cores, n.SSH
	m.s.SSHGood, m.s.Globs, m.s.KeyPlaces, m.s.KeyAt = n.SSHGood, n.Globs, n.KeyPlaces, n.KeyAt
	m.s.System, m.s.Logs = n.System, n.Logs
	m.s.Waiting, m.s.WaitSince, m.s.WaitAt = n.Waiting, n.WaitSince, n.WaitAt
	m.s.Bound, m.s.Units, m.s.Covered, m.s.Coverage = n.Bound, n.Units, n.Covered, n.Coverage
	if first {
		m.s.Ports = n.Ports
	}
	if m.s.Expect != "" && m.s.Expect == m.selfSum {
		m.s.Expect = "" // the agent runs the program it upgraded itself to
	}
	// lasting findings are reported when they start; events when they happen
	active, worst := map[string]int64{}, map[string]string{}
	added := 0
	keys := make([]string, 0, len(sc.lasting))
	for k := range sc.lasting {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f := sc.lasting[k]
		if since, was := m.s.Active[k]; was {
			active[k], worst[k] = since, nz(m.s.Worst[k], f.Severity)
			if f.Severity == "" || rank(f.Severity) <= rank(worst[k]) || added == maxPerScan {
				continue
			}
			// it got worse: told again
			worst[k] = f.Severity
			m.emit(f, t)
			added++
			continue
		}
		if added == maxPerScan {
			continue // not active yet: it is reported by a later scan
		}
		active[k], worst[k] = t.Unix(), f.Severity
		m.emit(f, t)
		added++
	}
	for _, f := range sc.events {
		if added >= maxPerScan {
			break
		}
		m.emit(f, t)
		added++
	}
	m.s.Active, m.s.Worst = active, worst
	m.scans++
	m.save()
}

// emit queues a finding for the panel. The caller holds m.mu.
func (m *Monitor) emit(f proto.Finding, t time.Time) {
	m.s.Seq++
	f.Seq, f.At = m.s.Seq, t.Unix()
	m.s.Pending = append(m.s.Pending, f)
	if over := len(m.s.Pending) - maxPending; over > 0 {
		m.s.Pending = slices.Delete(m.s.Pending, 0, over) // the panel is long unreachable: the oldest go
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// scan is one run of the checks: what it found, and what it saw (the baseline for the next one).
type scan struct {
	m     *Monitor
	own   Own
	at    time.Time
	first bool
	prev  *saved // what the scan before saw (prev.ScannedAt: when it ran)
	next  *saved

	procs   []*proc
	miners  map[*proc]*minerSeen // processes whose name or command line is a miner's
	odd     map[*proc]string     // other processes with something against them, and what
	byPID   map[int]*proc
	calls   map[*proc]string  // programs with a connection that speaks against them, and what
	ports   map[string]*port  // what listens (listeners.go)
	listens map[int][]string  // ...by process
	fw      *hostfw.View      // the host's firewall rules
	gaps    map[string]string // parts that could not see everything, and why
	boot    int64
	sshd    sshd.Settings // the SSH server's settings (nil: none, or unreadable)
	lasting map[string]proto.Finding
	events  []proto.Finding
}

func (sc *scan) run(ctx context.Context) {
	sc.lasting, sc.gaps, sc.calls = map[string]proto.Finding{}, map[string]string{}, map[*proc]string{}
	sc.checkAccounts() // first: the others name accounts
	sc.readSSHD(ctx)
	sc.checkKeys()
	sc.checkFiles()
	sc.checkServices()
	sc.checkModules()
	sc.readProcs()
	sc.readListeners()
	sc.checkProcesses()
	sc.checkSockets()
	sc.checkPorts()
	sc.checkBinaries()
	sc.checkSSH(ctx)
	sc.checkSSHSettings()
	sc.checkSUID()
	sc.checkSystemPrograms()
	sc.checkLogs()
	sc.checkDisk()
	sc.checkUpdates(ctx)
	sc.checkReboot()
	sc.checkLoad()
	sc.checkTraffic()
	sc.checkGuards()
	sc.next.Coverage = sc.coverage()
}

// TrustedSSH are the addresses that signed in over SSH lately: protective steps never block them.
func (m *Monitor) TrustedSSH() []string {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.s.SSHGood))
	for a := range m.s.SSHGood {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// KeyWorked says whether someone signed in over SSH with a key lately: only then does the security mode
// take passwords away. before are the SSH server's lines from before the check began.
func (m *Monitor) KeyWorked(before []string) bool {
	m.mu.Lock()
	at := m.s.KeyAt
	m.mu.Unlock()
	return at > m.now().Add(-goodDays*24*time.Hour).Unix() || slices.ContainsFunc(before, keyLine)
}

func keyLine(l string) bool {
	x := acceptedRE.FindStringSubmatch(l)
	return x != nil && x[1] == "publickey"
}

// off says whether the supervisor does not want to hear of this kind of finding. The checks run all the
// same, so that turned on again they compare with yesterday and not with the day they were turned off.
func (sc *scan) off(f proto.Finding) bool {
	return len(sc.own.Off) > 0 && slices.Contains(sc.own.Off, proto.WatchOf(f.Kind, f.Key))
}

// last records a lasting finding: it holds now.
func (sc *scan) last(f proto.Finding) {
	if sc.off(f) {
		return
	}
	f.Lasting = true
	if _, ok := sc.lasting[f.Key]; !ok {
		sc.lasting[f.Key] = f
	}
}

// event records something that happened since the last scan.
func (sc *scan) event(f proto.Finding) {
	if sc.off(f) {
		return
	}
	f.Lasting = false
	sc.events = append(sc.events, f)
}
