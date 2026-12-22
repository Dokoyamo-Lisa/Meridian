package health

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"meridian/internal/agent/hostfw"
	"meridian/internal/agent/listen"
	"meridian/internal/proto"
)

// What listens on the server, and whose it is. Three things are told of: a port that opened, a port
// another program took, and a port that more of the world can reach than before - each family of
// addresses by itself, and ports that containers publish with the rest. Who holds a port is its program
// file, its service or its container, and never its name alone. A program that cannot be found is
// "unknown", which is never taken for a change.

// How far a socket's address reaches.
const (
	reachNone = iota
	reachSelf // this server alone
	reachNear // a private network
	reachAll  // every address, or a public one
)

// bound is a port as it was last accepted: what a change is measured against.
type bound struct {
	V4      int    `json:"v4,omitempty"` // how far it reached, over IPv4 and IPv6
	V6      int    `json:"v6,omitempty"`
	Exe     string `json:"exe,omitempty"` // who held it ("" with Kernel false: not known)
	Unit    string `json:"unit,omitempty"`
	Box     bool   `json:"box,omitempty"` // in a container (its id changes whenever it is made again)
	UID     int    `json:"uid,omitempty"`
	Kernel  bool   `json:"kernel,omitempty"`
	Told    bool   `json:"told,omitempty"`    // opened after the baseline and was told of
	Checked bool   `json:"checked,omitempty"` // the host's rules were known, and Open is what they said
	Open    bool   `json:"open,omitempty"`    // anyone could connect
}

// maxBound is the most ports the baseline remembers.
const maxBound = 4000

// port is one port as this scan sees it.
type port struct {
	key    string // "tcp:443"
	proto  string
	num    int
	v4, v6 int
	binds  []string
	kernel bool // a socket of the kernel's own (WireGuard)
	owner  listen.Owner
	uid    int
	pass   *hostfw.Published // published: passed on to a container
	who    hostfw.Answer
}

func reachOf(a netip.Addr) int {
	a = a.Unmap()
	switch {
	case a.IsLoopback():
		return reachSelf
	case a.IsUnspecified():
		return reachAll
	case a.IsPrivate(), a.IsLinkLocalUnicast(), cgnat.Contains(a):
		return reachNear
	}
	return reachAll
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// interpreters run whatever they are given: the program file alone does not say who it is.
var interpreters = []string{"python", "node", "nodejs", "java", "ruby", "perl", "php", "bun", "deno", "dotnet", "mono", "lua", "bash", "sh", "dash", "busybox", "socat", "nc", "ncat"}

func interpreter(exe string) bool {
	b := strings.TrimRight(filepath.Base(exe), "0123456789.-")
	return slices.Contains(interpreters, b)
}

// systemDirs are where a distribution's packages put programs.
var systemDirs = []string{"/usr/bin/", "/usr/sbin/", "/usr/lib/", "/usr/lib64/", "/usr/libexec/", "/bin/", "/sbin/", "/lib/", "/lib64/"}

func inSystem(path string) bool {
	return slices.ContainsFunc(systemDirs, func(d string) bool { return strings.HasPrefix(path, d) })
}

// genuine: a common system service that is one - by its file's place, not started from somebody's
// session, and with nothing wrong about the file. A name alone says nothing.
func (sc *scan) genuine(o listen.Owner) bool {
	return inSystem(o.Exe) && slices.Contains(systemNames, filepath.Base(o.Exe)) && o.Origin() != "session" && o.Box == "" && !sc.badFile(o.Exe)
}

// badFile: a program file that is not what its package or the agent installed (the last scan's look).
func (sc *scan) badFile(exe string) bool {
	_, sys := sc.prev.Active["system:"+exe]
	return exe != "" && sys
}

func (sc *scan) ownExe(exe string) bool { return exe != "" && sc.isOwn(&proc{exe: exe}) }

// readListeners finds every listening port with its owner, once per scan.
func (sc *scan) readListeners() {
	m := sc.m
	s := listen.Scanner{Root: m.Root, Loopback: true}
	socks, whole := s.Look()
	if !whole {
		sc.cover("listeners", "not every listening socket could be read")
	}
	lo, hi := m.ephemeral()
	inodes := make([]uint64, 0, len(socks))
	for _, k := range socks {
		inodes = append(inodes, k.Inode)
	}
	m.mu.Lock()
	known := m.owners
	m.mu.Unlock()
	owners, all := s.OwnersSince(known, inodes)
	if !all {
		sc.cover("listeners", "some programs could not be looked into: who holds a port may be unknown")
	}
	m.mu.Lock()
	m.owners = owners
	m.mu.Unlock()
	var pub []hostfw.Published
	if m.Firewall != nil {
		sc.fw = m.Firewall()
	}
	if sc.fw == nil || sc.fw.Rules == nil || !sc.fw.Known {
		if m.Firewall != nil {
			sc.cover("firewall", "the host's firewall rules could not be read")
		}
	} else {
		pub = sc.fw.Published()
	}
	sc.ports = map[string]*port{}
	sc.listens = map[int][]string{}
	get := func(pr string, n int) *port {
		key := pr + ":" + strconv.Itoa(n)
		p := sc.ports[key]
		if p == nil {
			p = &port{key: key, proto: pr, num: n, kernel: true, uid: -1}
			sc.ports[key] = p
		}
		return p
	}
	for _, k := range socks {
		key := k.Proto + ":" + strconv.Itoa(k.Port)
		if k.Proto == "udp" && k.Port >= lo && k.Port <= hi && !sc.own.Ports[key] && k.Inode != 0 {
			continue // a program's sending socket, not a service
		}
		p := get(k.Proto, k.Port)
		r := reachOf(k.Addr)
		if k.Addr.Is4() {
			p.v4 = max(p.v4, r)
		} else {
			p.v6 = max(p.v6, r)
			if k.Addr.IsUnspecified() && !k.V6Only {
				p.v4 = max(p.v4, r)
			}
		}
		at := netip.AddrPortFrom(k.Addr, uint16(k.Port)).String() //nolint:gosec // a port
		if !slices.Contains(p.binds, at) && len(p.binds) < 16 {
			p.binds = append(p.binds, at)
		}
		if k.Inode == 0 {
			continue
		}
		p.kernel = false
		if o := owners[k.Inode]; o.PID != 0 {
			sc.listens[o.PID] = append(sc.listens[o.PID], k.Proto+" "+at)
			// a program that is not Rosélune's is the one to look at, where several hold a port
			if p.owner.PID == 0 || sc.ownExe(p.owner.Exe) && !sc.ownExe(o.Exe) {
				p.owner, p.uid = o, k.UID
			}
		}
	}
	for i := range pub { // published: the way leads past the host's own sockets
		p := get(pub[i].Proto, pub[i].Port)
		p.pass, p.kernel = &pub[i], false
		if pub[i].V6 {
			p.v6 = reachAll
		} else {
			p.v4 = reachAll
		}
		if o, ok := s.Inside(pub[i].Proto, pub[i].To); ok {
			p.owner = o
		}
	}
	for _, p := range sc.ports {
		sort.Strings(p.binds)
		switch {
		case p.pass != nil:
			p.who = sc.fw.Pass(*p.pass)
		case sc.fw != nil:
			p.who = sc.fw.Port(p.proto, p.num, p.v4 >= reachNear, p.v6 >= reachNear)
		default:
			p.who = hostfw.Answer{State: hostfw.Unknown}
		}
	}
}

// managed says whether a port runs the server or holds its data: one nobody means to show the world.
func (sc *scan) managed(p *port) bool {
	return p.proto == "tcp" && proto.ManagePort(p.num, filepath.Base(p.owner.Exe))
}

// same says whether a port is still held by who held it when it was accepted: the same file, service or
// container - so a restart, an upgrade by the same service and a container made again are no change.
func (sc *scan) same(b bound, p *port) bool {
	o := p.owner
	switch {
	case p.kernel || b.Kernel:
		return p.kernel == b.Kernel
	case o.PID == 0 || o.Exe == "" || b.Exe == "":
		return true // not known: no change to tell of
	case (o.Box != "") != b.Box:
		return false
	case o.Box != "":
		return filepath.Base(o.Exe) == filepath.Base(b.Exe)
	}
	service := strings.HasSuffix(o.Unit, ".service") || strings.HasSuffix(o.Unit, ".socket")
	switch {
	case o.Exe == b.Exe && !interpreter(o.Exe):
		return true
	case o.Unit == b.Unit && (service || o.Exe == b.Exe && p.uid == b.UID):
		return !service || !sc.changedUnit(o.Unit)
	}
	// systemd holds a socket for the service it starts on demand, and the service holds it afterwards
	for _, x := range [2]string{o.Exe, b.Exe} {
		if filepath.Base(x) == "systemd" && inSystem(x) {
			other := o
			if x == o.Exe {
				other = listen.Owner{Exe: b.Exe}
			}
			return sc.genuine(other)
		}
	}
	return false
}

// changedUnit: a service's own file was added or changed lately (services.go tells of it by itself).
func (sc *scan) changedUnit(unit string) bool { return unit != "" && sc.next.Units[unit] != 0 }

func accept(b bound, p *port) bound {
	n := bound{V4: max(b.V4, p.v4), V6: max(b.V6, p.v6), Told: b.Told, Kernel: p.kernel, Checked: b.Checked, Open: b.Open}
	if p.owner.Exe != "" {
		n.Exe, n.Unit, n.Box, n.UID = p.owner.Exe, p.owner.Unit, p.owner.Box != "", p.uid
	} else {
		n.Exe, n.Unit, n.Box, n.UID = b.Exe, b.Unit, b.Box, b.UID
	}
	if p.who.State != hostfw.Unknown {
		n.Checked, n.Open = true, p.exposed()
	}
	return n
}

// exposed: the socket and the host's rules let anyone on the internet connect.
func (p *port) exposed() bool {
	return max(p.v4, p.v6) == reachAll && p.who.State == hostfw.Open
}

// checkPorts compares what listens with what was accepted.
func (sc *scan) checkPorts() {
	sc.next.Bound = map[string]bound{}
	// an agent before 1.7.5 kept the ports' numbers alone: what listens now is taken as it is, once
	learn := sc.first || sc.prev.Bound == nil
	keys := make([]string, 0, len(sc.ports))
	for k := range sc.ports {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	stranger := map[string]string{}
	for _, k := range keys {
		p := sc.ports[k]
		if len(sc.next.Bound) >= maxBound {
			sc.cover("listeners", "too many ports to remember them all")
			break
		}
		if sc.own.Ports[k] {
			// Rosélune's own: served by one of its programs, or by the kernel
			if sc.own.Serves[k] && p.owner.Exe != "" && !sc.ownExe(p.owner.Exe) {
				stranger[k] = p.owner.Exe
				if sc.m.strangers[k] == p.owner.Exe { // twice: not a moment of an upgrade
					sc.taken(p, bound{}, true)
				}
			}
			continue
		}
		b, had := sc.prev.Bound[k]
		if learn {
			_, told := sc.prev.Active["port:"+k]
			n := accept(bound{}, p)
			n.Told = told // told of already: it stays told, and what the supervisor decided stays decided
			sc.next.Bound[k] = n
			if told {
				sc.opened(p)
			}
			continue
		}
		if !had {
			n := accept(bound{}, p)
			sc.next.Bound[k] = n
			if p.v4 <= reachSelf && p.v6 <= reachSelf || sc.genuine(p.owner) && (!sc.managed(p) || sc.m.Mine != nil && sc.m.Mine("port:"+k, "sshd")) || sc.ownExe(p.owner.Exe) {
				continue
			}
			n.Told = true
			sc.next.Bound[k] = n
			sc.opened(p)
			continue
		}
		if b.Told {
			sc.opened(p)
		}
		same := sc.same(b, p)
		if !same {
			sc.taken(p, b, false)
		}
		wider := sc.widened(p, b)
		n := b
		if same && !wider {
			n = accept(b, p)
		}
		sc.next.Bound[k] = n
	}
	// a port that closed is remembered - it may open again as it was - but not one that opened after the
	// baseline: that is told of again
	for k, b := range sc.prev.Bound {
		if _, on := sc.next.Bound[k]; !on && !sc.own.Ports[k] && len(sc.next.Bound) < maxBound && (!b.Told || sc.gaps["listeners"] != "") {
			sc.next.Bound[k] = b
			if b.Told {
				sc.lasting["port:"+k] = proto.Finding{Key: "port:" + k} // not seen, because not everything was: it stays as it is
			}
		}
	}
	sc.m.strangers = stranger
}

func where(p *port) string {
	if p.pass != nil {
		return "published and passed on to " + p.pass.To.String()
	}
	if len(p.binds) == 0 {
		return ""
	}
	return "listening on " + strings.Join(p.binds[:min(len(p.binds), 4)], ", ")
}

// ruled says what the host's rules make of a port.
func ruled(a hostfw.Answer) string {
	switch a.State {
	case hostfw.Open:
		return "The host's firewall lets anyone connect"
	case hostfw.Closed:
		return "The host's firewall lets nobody from outside connect"
	case hostfw.Some:
		return "The host's firewall lets only " + strings.Join(a.From[:min(len(a.From), 5)], ", ") + " connect"
	}
	return "What the host's firewall lets through is not known"
}

// holder says who holds a port.
func (sc *scan) holder(p *port) string {
	o := p.owner
	switch {
	case p.kernel:
		return "The kernel itself holds it (a tunnel or a kernel module)"
	case o.PID == 0:
		return "Whose it is is unknown: its program had ended, or could not be looked into"
	}
	return sc.identity(o)
}

func (sc *scan) identity(o listen.Owner) string {
	s := fmt.Sprintf("Process %d runs %s", o.PID, nz(o.Exe, o.Program))
	if u := sc.processUser(o.PID); u != "" {
		s += " as " + u
	}
	switch o.Origin() {
	case "container":
		s += ", in the container " + o.Box
	case "service":
		s += ", started by " + o.Unit
	case "session":
		s += ", started from somebody's sign-in"
	}
	return s
}

// against is what speaks against a port's program, each thing once: independent of each other, and none of
// them the port itself. What only deserves a look comes back as leads.
func (sc *scan) against(p *port) (evidence, leads []string) {
	o := p.owner
	pr := sc.byPID[o.PID]
	if o.PID == 0 {
		return nil, nil
	}
	if sc.badFile(o.Exe) {
		evidence = append(evidence, "its file is not the one its package installed")
	}
	if pr != nil {
		switch x := sc.odd[pr]; {
		case sc.miners[pr] != nil:
			evidence = append(evidence, "it is a known crypto-miner")
		case strings.HasPrefix(x, "poses"), strings.HasPrefix(x, "runs from a temporary"), strings.HasPrefix(x, "runs from memory"):
			evidence = append(evidence, "it "+x)
		case x != "":
			leads = append(leads, "it "+x)
		}
		if w := sc.calls[pr]; w != "" {
			evidence = append(evidence, w)
		}
	}
	if sc.changedUnit(o.Unit) {
		// installing something does this too: it counts beside other evidence only
		if len(evidence) > 0 {
			evidence = append(evidence, "its service "+o.Unit+" was added or changed lately")
		} else {
			leads = append(leads, "its service "+o.Unit+" was added or changed lately")
		}
	}
	if pr != nil && pr.euid == 0 && !inSystem(o.Exe) {
		leads = append(leads, "it runs as root")
	}
	return evidence, leads
}

func (sc *scan) told(p *port, f proto.Finding, base string, text string) {
	evidence, leads := sc.against(p)
	switch {
	case len(evidence) >= 2:
		base = proto.SevCritical
	case len(evidence) == 1:
		base = worse(base, proto.SevHigh)
	}
	f.Kind, f.Severity = proto.FindPort, base
	f.Detail = sc.holder(p)
	if w := where(p); w != "" {
		f.Detail += ", " + w
	}
	f.Detail += ". " + text + ruled(p.who) + "."
	if len(evidence) > 0 {
		f.Detail += " What speaks against it: " + strings.Join(evidence, "; ") + "."
	}
	if len(leads) > 0 {
		f.Detail += " Worth a look: " + strings.Join(leads, "; ") + "."
	}
	pr := sc.byPID[p.owner.PID]
	if pr != nil {
		f.Evidence = sc.evidence(pr, append(evidence, leads...))
		if p.owner.Box == "" && !sc.genuine(p.owner) && !sc.isOwn(pr) {
			f.Fix = stopFix(pr)
		}
	}
	sc.last(f)
}

func label(k string) string {
	pr, n, _ := strings.Cut(k, ":")
	return n + "/" + pr
}

func (sc *scan) opened(p *port) {
	if p.v4 <= reachSelf && p.v6 <= reachSelf {
		return // reachable from this server only by now
	}
	sev := proto.SevWarning
	if sc.managed(p) && p.exposed() {
		sev = proto.SevHigh
	}
	sc.told(p, proto.Finding{Key: "port:" + p.key, Title: "A new port is open: " + label(p.key)}, sev,
		"It was closed when the health check started and is not one of Rosélune's. Mark it expected if you opened it. ")
}

func (sc *scan) taken(p *port, b bound, own bool) {
	who := nz(p.owner.Exe, "the kernel")
	f := proto.Finding{Key: "port-owner:" + p.key + ":" + cleanText(who, 200), Title: "Another program took the port " + label(p.key) + ": " + filepath.Base(who)}
	if own {
		sc.told(p, f, proto.SevHigh, "The port is one of Rosélune's: its own program should serve it. ")
		return
	}
	was := nz(b.Exe, "the kernel")
	if b.Box {
		was += " in a container"
	} else if b.Unit != "" {
		was += " (" + b.Unit + ")"
	}
	sev := proto.SevWarning
	if sc.managed(p) {
		sev = proto.SevHigh
	}
	sc.told(p, f, sev, "It was held by "+was+" before. Mark it expected if you changed that. ")
}

var reachWords = map[int]string{reachNone: "not at all", reachSelf: "from this server only", reachNear: "from its private network", reachAll: "from every address"}

// widened: more of the world can reach the port than when it was accepted - because of the address it
// listens on, or because the host's rules let go.
func (sc *scan) widened(p *port, b bound) bool {
	var how []string
	for _, x := range []struct {
		fam      string
		was, now int
	}{{"IPv4", b.V4, p.v4}, {"IPv6", b.V6, p.v6}} {
		if x.now > x.was && x.now >= reachNear {
			how = append(how, fmt.Sprintf("over %s it could be reached %s, now %s", x.fam, reachWords[x.was], reachWords[x.now]))
		}
	}
	bind := len(how) > 0
	if !bind && b.Checked && !b.Open && p.exposed() && sc.managed(p) {
		how = append(how, "the host's firewall used to keep others out")
	}
	if len(how) == 0 {
		return false
	}
	sev := proto.SevWarning
	if sc.managed(p) && max(p.v4, p.v6) == reachAll && max(b.V4, b.V6) < reachAll || !bind {
		sev = proto.SevHigh
	}
	if p.who.State == hostfw.Closed {
		sev = proto.SevWarning
	}
	text := strings.Join(how, "; ")
	sc.told(p, proto.Finding{Key: "port-wider:" + p.key, Title: "More can reach the port " + label(p.key) + " than before"}, sev,
		strings.ToUpper(text[:1])+text[1:]+". Mark it expected if you wanted that. ")
	return true
}

func rank(sev string) int {
	return slices.Index([]string{proto.SevInfo, proto.SevWarning, proto.SevHigh, proto.SevCritical}, sev)
}

func worse(a, b string) string {
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// ---------------------------------------------------------------- evidence

// evidence is what is known of a process now: kept with the finding, so that it can be looked at when the
// process is long gone. Never its command line or its environment - they may hold secrets.
func (sc *scan) evidence(p *proc, signals []string) *proto.Evidence {
	s := listen.Scanner{Root: sc.m.Root}
	o := s.Owner(p.pid)
	e := &proto.Evidence{At: sc.at.UTC().Unix(), PID: p.pid, Start: p.start, StartedAt: sc.startedAt(p.start), EUID: p.euid,
		Exe: p.exe, Deleted: p.deleted, Signals: signals}
	if o.Start == p.start {
		e.Unit, e.Box, e.Origin = o.Unit, o.Box, o.Origin()
	} else {
		e.Partial = "the process ended while it was looked at"
	}
	if p.exe == "" {
		e.Partial = "its program file could not be read"
	}
	if pp := sc.byPID[p.ppid]; pp != nil {
		po := s.Owner(pp.pid)
		e.Parent = &proto.EvidenceParent{PID: pp.pid, Exe: nz(pp.exe, pp.comm), Unit: po.Unit, Box: po.Box}
	}
	e.Listens = slices.Clone(sc.listens[p.pid])
	sort.Strings(e.Listens)
	if len(e.Listens) > 20 {
		e.Listens = append(e.Listens[:20:20], fmt.Sprintf("and %d more", len(sc.listens[p.pid])-20))
	}
	return e
}

// startedAt turns clock ticks since boot into a time (0: the boot time cannot be read).
func (sc *scan) startedAt(ticks uint64) int64 {
	if sc.boot == 0 {
		sc.boot = -1
		if b, err := readSmall(sc.m.path("proc/stat"), 4<<20); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "btime "); ok {
					sc.boot, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
				}
			}
		}
	}
	if sc.boot <= 0 {
		return 0
	}
	return sc.boot + int64(ticks/clkTck) //nolint:gosec // seconds since boot
}

// ---------------------------------------------------------------- programs in memory and deleted ones

var runtimes = []string{"containerd-shim-runc-v2", "containerd-shim", "containerd", "dockerd", "conmon", "podman", "crio", "buildkitd", "runc", "crun"}

func runtimeUnit(u string) bool {
	for _, p := range []string{"containerd.", "docker.", "podman", "crio.", "libpod-conmon-", "buildkit."} {
		if strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}

// containerStart: a container's runtime starts each container from a copy of itself in memory. That is
// what a program in memory is only when three things agree: what it is called and does (the runtime's own
// memory file), who started it (a runtime installed on this system, run by its own service), and that it
// is in a container's group. Any of them alone can be faked.
func (sc *scan) containerStart(p *proc) bool {
	name := strings.TrimPrefix(p.exe, "/memfd:")
	if name == p.exe || !strings.HasPrefix(name, "runc_cloned:") && !strings.HasPrefix(name, "crun_cloned:") && !strings.HasPrefix(name, "libcrun:") {
		return false
	}
	s := listen.Scanner{Root: sc.m.Root}
	if s.Owner(p.pid).Box == "" {
		return false
	}
	for q, n := sc.byPID[p.ppid], 0; q != nil && n < 6; q, n = sc.byPID[q.ppid], n+1 {
		if q.exe == "" || q.deleted || !inSystem(q.exe) || !slices.Contains(runtimes, filepath.Base(q.exe)) || sc.badFile(q.exe) {
			continue
		}
		if runtimeUnit(s.Owner(q.pid).Unit) {
			return true
		}
	}
	return false
}

// gone judges a program whose file no longer exists. That alone is something to look at - upgrades and
// clean-ups leave such programs behind; it is serious together with where the file was, what started the
// program, and whether it talks to others.
func (sc *scan) gone(p *proc) (proto.Finding, []string) {
	base := filepath.Base(p.exe)
	if name, ok := strings.CutPrefix(p.exe, "/memfd:"); ok {
		if sc.containerStart(p) {
			sc.odd[p] = ""
			return proto.Finding{Key: "memory:runtime", Kind: proto.FindProcess, Severity: proto.SevInfo,
				Title:  "A container's runtime runs from memory",
				Detail: sc.describe(p) + ". Runtimes start containers from a copy of themselves in memory: its name, the service that started it and the container it belongs to agree."}, nil
		}
		sc.odd[p] = "runs from memory, without a file"
		return proto.Finding{Key: "memory:" + cleanText(name, 200), Kind: proto.FindProcess, Severity: proto.SevHigh,
			Title:  "A program runs from memory, without a file: " + nz(p.comm, base),
			Detail: sc.describe(p) + ". Nothing on the disk shows what it is; malware runs like this. Container runtimes do too, but nothing here proves it is one."}, []string{"runs from memory"}
	}
	sc.odd[p] = "runs from a file that was deleted"
	o := listen.Scanner{Root: sc.m.Root}.Owner(p.pid)
	var more []string
	if !inSystem(p.exe) {
		more = append(more, "its file lay outside the folders of the system's programs")
	}
	if x := o.Origin(); x == "" || x == "session" {
		more = append(more, "no service or container started it")
	}
	if l := sc.outward(p); l != "" {
		more = append(more, "it "+l)
	}
	sev, text := proto.SevWarning, " An upgrade leaves such programs behind until they are restarted; malware deletes itself after it starts."
	if len(more) >= 2 {
		sev = proto.SevHigh
	}
	if len(more) > 0 {
		text += " What speaks against it: " + strings.Join(more, "; ") + "."
	}
	return proto.Finding{Key: "deleted:" + p.exe, Kind: proto.FindProcess, Severity: sev,
		Title:  "A program runs whose file was deleted: " + nz(p.comm, base),
		Detail: sc.describe(p) + ". Its file " + p.exe + " no longer exists." + text}, more
}

// outward: a program that others can reach.
func (sc *scan) outward(p *proc) string {
	for _, l := range sc.listens[p.pid] {
		_, at, _ := strings.Cut(l, " ")
		if ap, err := netip.ParseAddrPort(at); err == nil && reachOf(ap.Addr()) > reachSelf {
			return "takes connections on " + at
		}
	}
	return ""
}

// ---------------------------------------------------------------- how much a scan could see

// cover notes that a part of the scan saw less than there is, and why (the first reason stands).
func (sc *scan) cover(part, why string) {
	if sc.gaps[part] == "" {
		sc.gaps[part] = why
	}
}

// coverParts are the parts whose reach is reported.
var coverParts = []string{"programs", "listeners", "firewall", "connections", "sign-ins"}

func (sc *scan) coverage() []proto.Coverage {
	sc.next.Covered = map[string]int64{}
	out := make([]proto.Coverage, 0, len(coverParts))
	for _, part := range coverParts {
		c := proto.Coverage{Part: part, At: sc.prev.Covered[part], Problem: sc.gaps[part]}
		if c.Problem == "" {
			c.At = sc.at.Unix()
		}
		if c.At > 0 {
			sc.next.Covered[part] = c.At
		}
		out = append(out, c)
	}
	return out
}

func denied(err error) bool { return errors.Is(err, os.ErrPermission) }
