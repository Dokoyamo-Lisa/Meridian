// Package agent is the Meridian server agent. It keeps the host's proxy cores, WireGuard and
// nftables matching what the panel wants, and reports traffic, connecting IPs and destinations.
//
// It is built so that nothing it does can take traffic down on its own: cores run as their own
// systemd units (an agent restart or upgrade leaves them running), changes go through live APIs,
// a panel outage changes nothing, and the last known state is restored by itself after a reboot.
package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"meridian/internal/agent/acme"
	"meridian/internal/agent/blockpage"
	"meridian/internal/agent/cores"
	"meridian/internal/agent/harden"
	"meridian/internal/agent/health"
	"meridian/internal/agent/hy"
	"meridian/internal/agent/nft"
	"meridian/internal/agent/protect"
	"meridian/internal/agent/realm"
	"meridian/internal/agent/scan"
	"meridian/internal/agent/service"
	"meridian/internal/agent/sniff"
	"meridian/internal/agent/solo"
	"meridian/internal/agent/sshd"
	"meridian/internal/agent/sys"
	"meridian/internal/agent/tune"
	"meridian/internal/agent/wg"
	"meridian/internal/agent/xray"
	"meridian/internal/proto"
	"meridian/internal/reach"
)

var Version = "dev"

const (
	Unit    = "meridian-agent"
	BinPath = "/usr/local/bin/meridian-agent"
)

// Where the agent keeps its configuration and data (variables only so tests can point them elsewhere).
var (
	ConfDir  = "/etc/meridian-agent"
	ConfPath = "/etc/meridian-agent/agent.json"
	DataDir  = "/var/lib/meridian-agent"
	RunDir   = "/run/meridian-agent"
)

// DefaultAPIPort is where the agent's loopback-only ports start: the Xray API on it and Hysteria's
// auth hook one up. Away from the ports other panels use (x-ui and 3x-ui put Xray's API on 62789),
// so a server can run them side by side; the installer moves up when the pair is taken. An agent
// keeps the port it was installed with.
const DefaultAPIPort = 50000

type Config struct {
	Panel   string `json:"panel"`
	Token   string `json:"token"`
	APIPort int    `json:"xray_api_port"`
	// ACME overrides, for testing against a private certificate authority only
	ACMEDirectory string `json:"acme_directory,omitempty"`
	ACMECAFile    string `json:"acme_ca_file,omitempty"`
	// Shares are the other panels the server's own panel shares it with (share.go)
	Shares []ShareLink `json:"shares,omitempty"`
}

func LoadConfig() (*Config, error) {
	b, err := os.ReadFile(ConfPath)
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	if c.APIPort == 0 {
		c.APIPort = DefaultAPIPort
	}
	return c, nil
}

func (c *Config) Save() error {
	if err := os.MkdirAll(ConfDir, 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(ConfPath, b, 0o600)
}

type Agent struct {
	blockPage *blockpage.Service
	cfg       *Config
	client    *Client
	xray      *xray.Engine
	hy        *hy.Engine
	nft       *nft.Engine
	wg        *wg.Engine
	realm     *realm.Engine
	facts     slowFacts // host facts looked up at the pace they change (slowfacts.go)
	certs     *acme.Manager
	sampler   *sys.Sampler
	out       *outbox
	started   time.Time
	boot      string // the kernel's boot id (see Baselines)
	tooNew    string // the revision of a state this agent is too old for: asked for again only once it changes

	mu          sync.Mutex
	state       *proto.State
	applied     *proto.Applied
	results     []proto.ActionResult
	done        map[int64]int64 // actions started: id -> when the panel made it (0: not known)
	events      []proto.AgentEvent
	lastHello   time.Time
	rateAt      time.Time            // the last report's speeds were measured up to then (rates.go)
	liveEvery   time.Duration        // someone watches the speed: report this often (ReportAck.LiveMS)
	liveUntil   time.Time            // ... until then, unless the panel says so again
	stream      speedStream          // the live speeds' own channel to the panel (speedstream.go)
	batchAt     time.Time            // when the last batch of counts went
	netAt       time.Time            // when the network monitor's counts last went into the outbox
	rateWins    map[int]*rateWindow  // the last reports' counts behind the speeds, per panel (0: the home panel)
	same        sameState            // what of the live report the home panel has already (livesame.go)
	presence    presenceLog          // when each device online went to the connection log (iplog.go)
	limitWarned time.Time            // when a speed limit failure was last logged (limits.go)
	sharedTold  map[string]time.Time // speed limits left off an address another user shares, when last told (limits.go)
	cons        consoles             // the supervisor's consoles open now (console.go)
	lastCaps    proto.Caps           // what the last hello said the host supports
	lastAddrs   []string             // the addresses the last hello listed
	cores       map[string]proto.CoreStatus
	kick        chan struct{}
	applyMu     sync.Mutex
	geo         *geoCache                                     // the country list last read, built for the rule that asked for it
	geoActive   *geoCache                                     // the country rule in force: the last one nftables applied (geoRecord on disk)
	fetchGeo    func(context.Context, string) ([]byte, error) // the country list from the panel (nil: client.GeoList; tests replace it)
	scanned     map[string]bool                               // units the last scan found: the only ones a takeover may stop
	shared      sharedCerts                                   // the panel's shared certificates this server holds and serves
	relay       *relayServer                                  // passes other servers' agents through to the panel (relay.go)
	actions     string                                        // the actions file (empty: in DataDir; tests keep their own)
	actionsMu   sync.Mutex                                    // one write of the actions file at a time
	health      *health.Monitor                               // signs of a break-in or abuse, reported to the panel
	solo        *solo.Engine                                  // mieru, Snell and AnyTLS: one process per user (solo/)
	protect     *protect.Engine                               // fixes of health findings the supervisor confirmed (protect/)
	tune        *tune.Engine
	harden      *harden.Engine // the kernel's settings and the updates, for the security mode (guard.go)
	resolvers   []string       // the host's name servers the nftables table lets that account ask
	pub         publicAddrs    // the public addresses between hellos (publicaddr.go)
	prep        preparer       // preparing the server: its cores and what the host offers (prepare.go)
	guard       guardian       // the server's security mode, when the supervisor turned it on (guard.go)
	setup       runner         // the supervisor's setup script (setup.go)

	// the panels the server is shared with (share.go): their links, and the state the host runs -
	// the home's with theirs laid over it - with what of theirs could not run
	ping   *pinger         // the ping monitors (ping.go)
	net    *sniff.Monitor  // the network monitor (sniff/): the home panel's alone
	runCtx context.Context // lives as long as the agent runs

	gmu       sync.Mutex
	guests    map[int]*guest
	cfgMu     sync.Mutex
	full      *proto.State
	mergeErrs map[int][]string

	// allowTimer applies the state again when the IP allowlist's or the port policy's trial ends
	// (allowEnds; under mu)
	allowTimer *time.Timer
	// pol is the port policy: what listens, and what of the policy is in force (policy.go)
	pol policyRun
}

// geoCache keeps the address list of the country rule, by hash, in memory and on disk (so the rule
// is back right after a reboot, even while the panel is unreachable).
type geoCache struct {
	hash string
	spec *nft.GeoSpec
}

func New(cfg *Config) (*Agent, error) {
	c, err := NewClient(cfg.Panel, cfg.Token, Version)
	if err != nil {
		return nil, err
	}
	// connection logs (client IPs, destinations) live in RunDir: root only. DataDir holds cores
	// that realm's unprivileged user must be able to reach, but nobody may list it.
	for d, mode := range map[string]os.FileMode{DataDir: 0o711, RunDir: 0o700, ConfDir: 0o755} {
		if err := os.MkdirAll(d, mode); err != nil {
			return nil, err
		}
		_ = os.Chmod(d, mode)
	}
	a := &Agent{cfg: cfg, client: c, nft: nft.New(), wg: wg.New(), sampler: &sys.Sampler{}, ping: newPinger(), runCtx: context.Background(),
		out: loadOutbox(filepath.Join(DataDir, "outbox.json")), started: time.Now(), done: map[int64]int64{},
		kick: make(chan struct{}, 1), cores: map[string]proto.CoreStatus{}}
	a.xray = &xray.Engine{Base: DataDir, ConfDir: filepath.Join(ConfDir, "xray"), RunDir: RunDir, APIPort: cfg.APIPort,
		Events: a.event, Reserved: func() []int { return append([]int{cfg.APIPort}, a.hy.LocalPorts()...) }}
	a.wg.Events = a.event
	a.hy = &hy.Engine{Base: DataDir, ConfDir: filepath.Join(ConfDir, "hy2"), RunDir: RunDir, AuthPort: cfg.APIPort + 1,
		Events: a.event}
	a.realm = &realm.Engine{Base: DataDir, ConfDir: filepath.Join(ConfDir, "realm")}
	// blocked web pages: a redirect to the page saying why (blockpage/), on the two ports after the
	// agent's own pair when they are free
	a.blockPage = &blockpage.Service{Pref: cfg.APIPort + 2}
	a.xray.BlockPage = a.blockPage.Ports
	a.blockPage.Who = a.xray.WhoFrom // the one user online from a visitor's address (blockpage/)
	// the users' own servers' control sockets: the account's to write, outside RunDir (root's alone)
	a.solo = &solo.Engine{Base: DataDir, ConfDir: filepath.Join(ConfDir, "solo"), RunDir: SoloRunDir(),
		Events: a.event}
	a.health = a.newHealth()
	// recordings wait in RunDir (root's alone) until the panel has them
	a.net = sniff.New(filepath.Join(RunDir, "netmon"), c.UploadCapture)
	a.health.OnMiner = a.guardMiner // the security mode stops a crypto-miner at work (guard.go)
	a.harden = &harden.Engine{Root: "/", File: filepath.Join(DataDir, "harden.json")}
	a.protect = &protect.Engine{Root: "/", Dir: filepath.Join(DataDir, "protect"), Own: ownPath, Trusted: a.health.TrustedSSH,
		KeyWorked: a.keyWorked}
	a.tune = &tune.Engine{Root: "/", File: filepath.Join(DataDir, "tune.json"), Reload: a.protect.ReloadSSH, Hold: a.protect.Hold,
		Taken: a.tcpTaken, Rules: a.rulesNow, Cards: a.cards}
	a.health.Mine = a.tune.Mine // what the setup changed itself is no news
	a.restoreBaselines()
	a.certs = &acme.Manager{Dir: filepath.Join(DataDir, "certs"), Directory: cfg.ACMEDirectory, CAFile: cfg.ACMECAFile,
		Events: a.event, OnChange: a.reapply, OnListen: a.acmeListens}
	a.relay = newRelayServer(c.link.host)
	cores.SetTransport(c.link) // the panel's mirror the way the panel's requests go (a relay, when there is one)
	a.prep.notify = func() {
		select {
		case a.kick <- struct{}{}:
		default:
		}
	}
	cores.SetProgress(a.prep.progress)
	// no state yet: a new server, whose cores are installed by themselves (prepare.go)
	a.prep.load(!isFile(a.statePath()))
	a.loadDone()
	return a, nil
}

// restoreBaselines makes counting go on where the last agent stopped (see Baselines).
func (a *Agent) restoreBaselines() {
	a.boot = sys.BootID()
	switch b := a.out.Baselines; {
	case b == nil:
		// an agent that saved none ran before (or the file was lost): what the kernel and the logs
		// hold now was counted by it
		a.wg.Restore(nil)
		a.nft.Restore(nil)
		a.xray.RestoreLog(nil)
		a.hy.RestoreLogs(nil)
	case b.Boot != a.boot:
		// the machine restarted: every counter and log started over, and nothing in them was counted
		a.wg.Restore(map[string][2]int64{})
		a.nft.Restore(map[string][2]uint64{})
		a.xray.RestoreLog(&sys.LogPos{})
		a.hy.RestoreLogs(map[int64]sys.LogPos{})
	default:
		a.wg.Restore(nz(b.WG))
		a.nft.Restore(nz(b.NFT))
		x := b.Xray
		a.xray.RestoreLog(&x)
		a.hy.RestoreLogs(nz(b.Hy))
	}
}

// nzs is s, or d when s is empty.
func nzs(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// nz is m, or an empty map for nil (known, but nothing in it).
func nz[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return map[K]V{}
	}
	return m
}

// reapply applies the current state again (a certificate arrived).
func (a *Agent) reapply() {
	if st := a.current(); st != nil {
		go a.apply(context.Background(), st, false)
	}
}

// withCerts resolves Let's Encrypt certificates: inbounds and Hysteria2 nodes whose certificate is
// ready get the files, the others are left out until it is (they are listed in waiting).
func (a *Agent) withCerts(st *proto.State) (*proto.Xray, []proto.HyNode, []proto.SoloNode, []string) {
	var domains, waiting []string
	installed := a.shared.install(st.Certs)
	if st.Xray != nil {
		for _, in := range st.Xray.Inbounds {
			if in.ACME != "" {
				domains = append(domains, in.ACME)
			}
		}
	}
	for _, n := range st.Hysteria {
		if n.ACME != "" {
			domains = append(domains, n.ACME)
		}
	}
	for _, n := range st.Solo {
		if n.ACME != "" {
			domains = append(domains, n.ACME)
		}
	}
	a.certs.SetPort(st.Agent.ACMEPort)
	if runtimeOK() {
		a.net.Apply(st.Agent.NetMon) // the network monitor follows its settings (sniff/)
	}
	a.certs.Want(domains)
	wait := func(d string) {
		msg := "waiting for the Let's Encrypt certificate for " + d
		if p := a.certs.Problem(d); p != "" {
			msg += ": " + p
		}
		waiting = append(waiting, msg)
	}
	var xr *proto.Xray
	if st.Xray != nil {
		xr = &proto.Xray{Base: st.Xray.Base}
		for _, in := range st.Xray.Inbounds {
			if in.Cert > 0 { // a shared certificate: the files are installed above
				in, msg := resolveShared(in, installed)
				if msg != "" {
					waiting = append(waiting, msg)
					continue
				}
				xr.Inbounds = append(xr.Inbounds, in)
				continue
			}
			if in.ACME == "" {
				xr.Inbounds = append(xr.Inbounds, in)
				continue
			}
			if !acme.ValidDomain(in.ACME) || !a.certs.Ready(in.ACME) {
				wait(in.ACME)
				continue
			}
			cert, key := a.certs.Paths(in.ACME)
			cfg := strings.NewReplacer(
				`"`+proto.ACMEPrefix+in.ACME+`/cert"`, strconvQuote(cert),
				`"`+proto.ACMEPrefix+in.ACME+`/key"`, strconvQuote(key)).Replace(string(in.Config))
			if strings.Contains(cfg, proto.ACMEPrefix) { // a reference to another domain: refuse
				waiting = append(waiting, "inbound "+in.Tag+" refers to a certificate it did not ask for")
				continue
			}
			in.Config = json.RawMessage(cfg)
			xr.Inbounds = append(xr.Inbounds, in)
		}
	}
	// Hysteria2 and AnyTLS take the certificate itself
	pems := func(domain string) (string, string, bool) {
		if !acme.ValidDomain(domain) || !a.certs.Ready(domain) {
			wait(domain)
			return "", "", false
		}
		cert, key := a.certs.Paths(domain)
		cb, err1 := os.ReadFile(cert)
		kb, err2 := os.ReadFile(key)
		if err1 != nil || err2 != nil {
			wait(domain)
			return "", "", false
		}
		return string(cb), string(kb), true
	}
	var hys []proto.HyNode
	for _, n := range st.Hysteria {
		if n.ACME != "" {
			var ok bool
			if n.CertPEM, n.KeyPEM, ok = pems(n.ACME); !ok {
				continue
			}
		}
		hys = append(hys, n)
	}
	var solos []proto.SoloNode
	for _, n := range st.Solo {
		if n.ACME != "" {
			var ok bool
			if n.CertPEM, n.KeyPEM, ok = pems(n.ACME); !ok {
				continue
			}
		}
		solos = append(solos, n)
	}
	return xr, hys, solos, waiting
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (a *Agent) event(kind, level, msg string) {
	slog.Info("event", "kind", kind, "msg", msg)
	a.mu.Lock()
	a.events = append(a.events, proto.AgentEvent{TS: time.Now().Unix(), Kind: kind, Level: level, Message: msg})
	a.mu.Unlock()
}

// Run blocks until ctx ends.
func (a *Agent) Run(ctx context.Context) error {
	// restore the last known state at once (after a reboot WireGuard and nftables are empty)
	if st := a.loadState(); st != nil {
		slog.Info("restoring last known state", "rev", st.Rev)
		a.apply(ctx, st, false)
	}
	a.runCtx = ctx
	a.ping.check = guestPingCheck // a guest's monitors measure the internet only
	a.startGuests(ctx)            // the panels it is shared with (share.go)
	go a.watch(ctx)
	go a.reconcileLoop(ctx)
	go a.certs.Run(ctx)
	go a.health.Run(ctx)
	go a.watchPublic(ctx)
	go a.watchGuard(ctx)
	go a.watchPorts(ctx)  // what listens, for the port policy (policy.go)
	a.net.ResumeUploads() // recordings an earlier run left (sniff/record.go)
	defer a.net.Close()
	go a.streamLoop(ctx) // the live speeds, while someone watches (speedstream.go)
	a.reportLoop(ctx)
	return nil
}

// ---------------------------------------------------------------- state

func (a *Agent) watch(ctx context.Context) {
	backoff := time.Second
	first := true
	for ctx.Err() == nil {
		rev := ""
		if st := a.current(); st != nil && !first {
			rev = st.Rev // after a restart, always fetch the full state once
		}
		a.mu.Lock()
		if a.tooNew != "" { // a state this agent cannot apply: wait for the next one, never loop on it
			rev = a.tooNew
		}
		a.mu.Unlock()
		st, err := a.client.State(ctx, rev, 25)
		if err != nil {
			var se *statusError
			if errors.As(err, &se) && se.code == http.StatusUnauthorized {
				slog.Error("panel refused this agent", "err", err)
			} else {
				slog.Warn("panel unreachable - keeping the current configuration", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		first = false
		if st != nil {
			a.apply(ctx, st, true)
		}
	}
}

func (a *Agent) current() *proto.State {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

// reconcileLoop re-applies the current state now and then, which repairs drift (a core that was
// restarted by hand, a port that became free) without any restart.
func (a *Agent) reconcileLoop(ctx context.Context) {
	t := time.NewTicker(60 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if st := a.current(); st != nil {
				a.apply(ctx, st, false)
				a.mu.Lock()
				full := a.full
				a.mu.Unlock()
				if full == nil {
					full = st
				}
				a.shared.check(ctx, full)
			}
		}
	}
}

// apply makes the host match st. fresh is true for a state just received from the panel.
func (a *Agent) apply(ctx context.Context, st *proto.State, fresh bool) {
	a.applyMu.Lock()
	defer a.applyMu.Unlock()
	a.client.follow(st) // first: even an agent too old for this state may need the relay for its upgrade
	if st.Contract > proto.Version {
		// a newer panel: keep running what we have, accept only the upgrade
		var acts []proto.Action
		for _, act := range st.Actions {
			if act.Kind == proto.ActionUpgradeAgent {
				acts = append(acts, act)
			}
		}
		a.runActions(st, acts)
		a.mu.Lock()
		a.tooNew = st.Rev
		a.applied = &proto.Applied{Rev: st.Rev, OK: false, At: time.Now().Unix(), Errors: []string{fmt.Sprintf(
			"the panel needs a newer agent (contract %d, this agent speaks %d) - upgrade the agent; the current configuration keeps running",
			st.Contract, proto.Version)}}
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	a.tooNew = ""
	a.mu.Unlock()
	if st.Decommission {
		a.decommission()
		return
	}
	var errs, pending []string
	note := func(what string, err error) {
		if err != nil {
			errs = append(errs, what+": "+err.Error())
		}
	}
	// what the host runs: this state, with the panels it is shared with laid over it (sharemerge.go);
	// the host itself - cores, the country rule, relaying - follows this state alone
	full, mergeErrs := mergeShared(st, a.guestStates(), []int{a.cfg.APIPort, a.cfg.APIPort + 1})
	logOn := st.Agent.ConnLog || st.Agent.DestLog
	for _, g := range a.guestStates() {
		logOn = logOn || g.st.Agent.ConnLog || g.st.Agent.DestLog
	}
	geo, gerr := a.geoSpec(ctx, st.Geo)
	note("country rule", gerr)

	cores.SetDigests(st.Cores.Digests)
	if a.guard.set(st.Guard) { // the security mode was turned on, off or changed (guard.go)
		go a.guardKeys(context.Background(), st.Guard, time.Now(), true)
		go a.guardMore(context.Background())
	}
	if !runtimeOK() {
		note("agent", errors.New("this host is not Linux with systemd"))
	} else {
		// a core that could not be downloaded keeps running as it is; everything else applies
		ready := a.prepare(ctx, st)
		// the block page first: Xray's two outbounds for it need its ports (off: they only block)
		note("block page", a.blockPage.Set(st.BlockPage))
		xr, hys, solos, waiting := a.withCerts(full)
		grace := graceOf(full.Grace) // users taken off whose open connections may stay a while
		a.xray.SetGrace(grace)
		a.hy.SetGrace(grace)
		a.solo.SetGrace(grace)
		for _, w := range waiting {
			errs = append(errs, "certificate: "+w)
		}
		if ready.xray != nil {
			note("download", ready.xray)
		} else {
			res, err := a.xray.Apply(ctx, xr, st.Cores.Xray, st.Cores.Mirror, logOn, false)
			note("xray", err)
			pending = append(pending, res.Pending...)
			a.xray.Cut() // the connections users taken off still have open go too (xray/cuts.go)
		}
		a.hy.SetRefused(full.Refuse) // devices over a user's limit, refused at sign-in (hy/limits.go)
		a.hy.SetSpeed(full.Speed)    // speed limits: Hysteria2 sign-ins must keep to them (hy/limits.go)
		if ready.hysteria != nil {
			note("download", ready.hysteria)
		} else {
			note("hysteria", a.hy.Apply(ctx, hys, st.Cores.Hysteria, st.Cores.Mirror))
			pending = append(pending, a.hy.Pending()...)
		}
		note("wireguard", a.wg.Apply(full.WireGuard))
		note("mieru, Snell and AnyTLS", a.solo.Apply(ctx, solos, st.Cores))
		pending = append(pending, a.solo.Pending()...) // users' servers still running as root
		if ready.realm != nil {
			note("download", ready.realm)
		} else {
			note("realm", a.realm.Apply(ctx, ownForwards(full.Forwards), st.Cores.Realm, st.Cores.Mirror))
		}
		// nftables is optional (a bare Alpine has none): without it, country rules, IP blocks and kernel
		// forwards do not apply here - the panel says so on the server page - and the rest runs
		if nft.Available() {
			if holdFirewall(st.Geo, geoOf(geo), a.nft.Active()) {
				// a new table would leave the country rule out: the one in force stays, rules and all
				note("nftables", errors.New("left as it was until the country list can be read, so the country rule stays in force"))
			} else {
				spec := a.nftSpec(full)
				spec.Geo = geoOf(geo)
				err := a.nft.Apply(spec)
				note("nftables", err)
				a.policyDone(spec.Policy != nil, err) // what of the port policy is in force (policy.go)
				var until []int64
				if full.Allow != nil {
					until = append(until, full.Allow.Until)
				}
				if full.Policy != nil {
					until = append(until, full.Policy.Until)
				}
				a.allowEnds(until...)
				if err == nil {
					a.setGeoActive(geo)
				}
				// speed per client address, in a table of its own: the users' protocols' ports (rates.go)
				note("speed per address", nft.ApplyRates(spec.TCPPorts, spec.UDPPorts))
				a.mu.Lock()
				a.resolvers = spec.Resolvers // what the users' servers' account may ask (nft solo_out)
				a.mu.Unlock()
			}
		}
	}
	note("relay for other servers", a.relay.Apply(st.Relay, a.relayTaken(full)))
	a.ping.Set(a.runCtx, full.Ping) // the ping monitors (ping.go)

	a.runActions(st, st.Actions)
	a.maybePrepare(st) // the cores and what the host offers, by itself (prepare.go)
	a.maybeSetup(st)   // the supervisor's setup script, after the cores (setup.go)

	// what went wrong with a guest's part is that guest's to hear (in its own ids)
	homeErrs, guestErrs := splitErrs(errs)
	at := time.Now().Unix()
	for _, g := range a.guestList() {
		g.mu.Lock()
		if g.state != nil && g.tooNew == "" {
			ge := append(append([]string{}, mergeErrs[g.slot]...), guestErrs[g.slot]...)
			g.applied = &proto.Applied{Rev: g.state.Rev, OK: len(ge) == 0, Errors: ge, Pending: pending, At: at}
		}
		g.mu.Unlock()
	}
	a.mu.Lock()
	a.state = st
	a.full, a.mergeErrs = full, mergeErrs
	a.applied = &proto.Applied{Rev: st.Rev, OK: len(homeErrs) == 0, Errors: homeErrs, Pending: pending, At: at}
	a.mu.Unlock()
	if fresh {
		a.saveState(st)
		if len(errs) > 0 {
			slog.Warn("applied with errors", "rev", st.Rev, "errors", strings.Join(errs, "; "))
		} else {
			slog.Info("applied", "rev", st.Rev)
		}
		select {
		case a.kick <- struct{}{}:
		default:
		}
	}
}

// runActions starts each new action once, in the background: actions can take a while (downloads,
// probes) and must never hold up configuration.
func (a *Agent) runActions(st *proto.State, acts []proto.Action) {
	for _, act := range acts {
		a.mu.Lock()
		at, seen := a.done[act.ID]
		// the same action: the same id - and the same time the panel made it, where both are known
		done := seen && (at == act.At || at == 0 || act.At == 0)
		a.done[act.ID] = act.At
		a.mu.Unlock()
		if done {
			continue
		}
		a.saveDone()
		go func(act proto.Action) {
			out, err := a.runAction(context.Background(), st, act)
			r := proto.ActionResult{ID: act.ID, OK: err == nil, Output: out}
			if err != nil {
				r.Output = err.Error()
			}
			a.mu.Lock()
			a.results = append(a.results, r)
			a.mu.Unlock()
			a.saveDone() // kept until the panel has it: an agent upgrade restarts the agent right after
			select {
			case a.kick <- struct{}{}:
			default:
			}
		}(act)
	}
}

// prepare downloads every core the state needs before anything is changed, so a slow or failed
// download never leaves a protocol half moved.
// The cores prepare downloads; each is applied only when it is in place, so one download that fails
// holds back that core alone and every other change still goes through.
type prepared struct{ xray, hysteria, realm error }

func (a *Agent) prepare(ctx context.Context, st *proto.State) prepared {
	var p prepared
	if st.Xray != nil && len(st.Xray.Inbounds) > 0 && !a.xray.Installed() {
		if err := a.xray.Install(ctx, st.Cores.Xray, st.Cores.Mirror); err != nil {
			p.xray = fmt.Errorf("installing Xray %s: %w", st.Cores.Xray, err)
		}
	}
	if len(st.Hysteria) > 0 {
		if _, err := cores.InUse(ctx, DataDir, "hysteria", st.Cores.Hysteria, st.Cores.Mirror); err != nil {
			p.hysteria = fmt.Errorf("installing Hysteria %s: %w", st.Cores.Hysteria, err)
		}
	}
	for _, f := range st.Forwards {
		if f.Engine == "realm" {
			if _, err := cores.InUse(ctx, DataDir, "realm", st.Cores.Realm, st.Cores.Mirror); err != nil {
				p.realm = fmt.Errorf("installing realm %s: %w", st.Cores.Realm, err)
			}
			break
		}
	}
	return p
}

// guestPingCheck refuses a guest panel's monitor an address that is not public: the address the
// probes go to, resolved once for the round (pinger.round).
func guestPingCheck(t proto.PingTarget, addr netip.Addr) error {
	if slot, _ := slotOf(t.ID); slot > 0 && !publicIP(addr) {
		return fmt.Errorf("%s is not a public address", addr)
	}
	return nil
}

// geoWanted says whether a state asks for a country rule.
func geoWanted(r *proto.GeoRule) bool { return r != nil && (r.Mode == "block" || r.Mode == "allow") }

// holdFirewall says whether to leave the firewall as it is instead of applying a new table: the state
// wants a country rule, there is no list to build it from (geoSpec), and a table is in force - one
// this agent applied, or one left from before a restart, whose geo chains may be all that keeps the
// rule. A new table would drop them until the list came back. With no table at all there is no rule
// to keep, and the rest - IP blocks, forwards, the users' servers' guard - had better apply.
func holdFirewall(r *proto.GeoRule, geo *nft.GeoSpec, active bool) bool {
	return geoWanted(r) && geo == nil && active
}

// geoOf is a country rule's firewall sets, or nil for none.
func geoOf(g *geoCache) *nft.GeoSpec {
	if g == nil {
		return nil
	}
	return g.spec
}

// geoSpec turns the country rule into firewall sets, from the list the rule names: in memory, on
// disk (whole) or fetched. When that list cannot be had, it is the rule in force that stays - the
// last one nftables applied, its own countries, mode and exceptions, from memory or after a restart
// from disk - never another list that happens to be on disk: an old block list applied as a new
// allow rule (or as a block rule for other countries) would let in the very countries kept out.
// With no rule in force it is nil, and holdFirewall decides.
func (a *Agent) geoSpec(ctx context.Context, r *proto.GeoRule) (*geoCache, error) {
	if !geoWanted(r) {
		a.geo = nil
		return nil, nil
	}
	if a.geo != nil && a.geo.hash == r.List {
		g := *a.geo.spec
		g.Allow, g.Except = r.Mode == "allow", r.Except
		return &geoCache{hash: r.List, spec: &g}, nil
	}
	path := filepath.Join(DataDir, "geo-"+r.List+".json")
	body, err := readGeoList(r.List)
	if err != nil {
		fetch := a.fetchGeo
		if fetch == nil {
			fetch = a.client.GeoList
		}
		fctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		body, err = fetch(fctx, r.List)
		cancel()
		if err != nil {
			if in := a.geoInForce(); in != nil {
				return in, fmt.Errorf("the country rule in force stays until the new country list can be fetched: %w", err)
			}
			return nil, fmt.Errorf("cannot fetch the country list: %w", err)
		}
		if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != r.List {
			return a.geoInForce(), errors.New("the country list from the panel does not match the rule")
		}
		tmp := path + ".tmp"
		if os.WriteFile(tmp, body, 0o600) == nil {
			_ = os.Rename(tmp, path) // the list in force stays on disk until another one is applied (setGeoActive)
		}
	}
	var list proto.GeoList
	if err := json.Unmarshal(body, &list); err != nil {
		return a.geoInForce(), fmt.Errorf("country list: %w", err)
	}
	g := &geoCache{hash: r.List, spec: &nft.GeoSpec{Allow: r.Mode == "allow", V4: list.V4, V6: list.V6, Except: r.Except}}
	a.geo = g
	return g, nil
}

// readGeoList is the country list kept on disk under its hash, if it is whole.
func readGeoList(hash string) ([]byte, error) {
	if !hexRE.MatchString(hash) {
		return nil, errors.New("not a country list")
	}
	body, err := os.ReadFile(filepath.Join(DataDir, "geo-"+hash+".json"))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != hash {
		return nil, errors.New("damaged copy")
	}
	return body, nil
}

// geoRecord is the country rule in force, kept in DataDir next to its list so that a restart (or a
// reboot, which empties nftables) puts the same rule back while the panel is out of reach.
type geoRecord struct {
	List   string   `json:"list"`
	Allow  bool     `json:"allow"`
	Except []string `json:"except,omitempty"`
}

func geoRecordPath() string { return filepath.Join(DataDir, "geo-in-force") }

// setGeoActive notes the country rule nftables just applied (nil: none), and keeps only its list.
func (a *Agent) setGeoActive(g *geoCache) {
	a.geoActive = g
	if g == nil {
		os.Remove(geoRecordPath())
		return
	}
	body, _ := json.Marshal(geoRecord{List: g.hash, Allow: g.spec.Allow, Except: g.spec.Except})
	tmp := geoRecordPath() + ".tmp"
	if os.WriteFile(tmp, body, 0o600) != nil || os.Rename(tmp, geoRecordPath()) != nil {
		return
	}
	keep := filepath.Join(DataDir, "geo-"+g.hash+".json")
	old, _ := filepath.Glob(filepath.Join(DataDir, "geo-*.json"))
	for _, f := range old {
		if f != keep {
			os.Remove(f)
		}
	}
}

// geoInForce is the country rule nftables last applied: in memory, or after a restart from its record
// and its whole list on disk. Nil when there is none, or what is on disk cannot be trusted.
func (a *Agent) geoInForce() *geoCache {
	if a.geoActive != nil {
		return a.geoActive
	}
	raw, err := os.ReadFile(geoRecordPath())
	if err != nil {
		return nil
	}
	var rec geoRecord
	if json.Unmarshal(raw, &rec) != nil {
		return nil
	}
	body, err := readGeoList(rec.List)
	if err != nil {
		return nil
	}
	var list proto.GeoList
	if json.Unmarshal(body, &list) != nil {
		return nil
	}
	a.geoActive = &geoCache{hash: rec.List, spec: &nft.GeoSpec{Allow: rec.Allow, V4: list.V4, V6: list.V6, Except: rec.Except}}
	return a.geoActive
}

// ownForwards are the supervisor's forwards: users' rules are kernel forwards only, which check where
// they lead (nft/userfwd.go) - realm never runs one.
func ownForwards(list []proto.Forward) []proto.Forward {
	var out []proto.Forward
	for _, f := range list {
		if f.Group == 0 {
			out = append(out, f)
		}
	}
	return out
}

// nftSpec derives the nftables table from the state.
func (a *Agent) nftSpec(st *proto.State) (spec nft.Spec) {
	spec = nft.Spec{Forwards: st.Forwards, Blocked: st.BlockedIPs, Speed: st.Speed, FwdGroups: st.FwdGroups}
	// the Xray API and the Hysteria auth/stats endpoints listen on loopback without passwords:
	// only root (the agent and the cores) may connect to them
	spec.LocalOnly = append([]int{a.cfg.APIPort}, a.hy.LocalPorts()...)
	if p, t := a.blockPage.Ports(); p > 0 && t > 0 {
		spec.BlockPage = []int{p, t}
	}
	if st.Xray != nil {
		for _, in := range st.Xray.Inbounds {
			var obj struct {
				Port     int    `json:"port"`
				Protocol string `json:"protocol"`
				Settings struct {
					UDP bool `json:"udp"`
				} `json:"settings"`
			}
			if json.Unmarshal(in.Config, &obj) != nil || obj.Port == 0 {
				continue
			}
			switch {
			case obj.Protocol == "hysteria":
				spec.UDPPorts = append(spec.UDPPorts, obj.Port)
				spec.XrayUDP = append(spec.XrayUDP, obj.Port)
			case obj.Protocol == "shadowsocks", obj.Protocol == "socks" && obj.Settings.UDP:
				spec.TCPPorts = append(spec.TCPPorts, obj.Port)
				spec.UDPPorts = append(spec.UDPPorts, obj.Port)
				spec.XrayTCP = append(spec.XrayTCP, obj.Port)
				spec.XrayUDP = append(spec.XrayUDP, obj.Port)
			default:
				spec.TCPPorts = append(spec.TCPPorts, obj.Port)
				spec.XrayTCP = append(spec.XrayTCP, obj.Port)
			}
		}
	}
	spec.UDPPorts = append(spec.UDPPorts, hy.Ports(st.Hysteria)...)
	spec.Hysteria = st.Hysteria // their port hopping ranges
	// mieru, Snell and AnyTLS users' own ports - those in grace too, refusing new connections - and
	// the account their servers run as, kept from this host and private networks (solo/)
	spec.SoloUID = a.solo.UID()
	spec.Resolvers = sys.Resolvers()
	// addresses that kept guessing SSH passwords, blocked on the supervisor's request (protect/) or by
	// the security mode (guard.go)
	spec.SSHBlocked = a.protect.Blocked()
	for _, ip := range a.guard.banned() {
		if !slices.Contains(spec.SSHBlocked, ip) {
			spec.SSHBlocked = append(spec.SSHBlocked, ip)
		}
	}
	if len(spec.SSHBlocked) > 0 {
		if s, err := sshd.Read(context.Background()); err == nil {
			spec.SSHPorts = s.Ports()
		}
	}
	// the IP allowlist for the host's own ports: what Rosélune serves stays open, and so do the relay
	// port for the servers relayed here and Let's Encrypt's check while certificates are kept here
	if spec.Allow = nft.AllowFrom(st.Allow, time.Now().Unix()); spec.Allow != nil {
		if st.Relay != nil {
			spec.Allow.Relay, spec.Allow.RelayFrom = st.Relay.Port, st.Relay.Allow
		}
		if keepsCerts(st) {
			spec.Allow.ACME = 80
			if p := st.Agent.ACMEPort; p > 0 && p < 65536 {
				spec.Allow.ACME = p
			}
		}
	}
	spec.Users = nft.UsersFrom(st.UserAllow)                // services for registered users' addresses only (po0's way)
	defer func() { spec.Policy = a.policySpec(st, spec) }() // the port policy, once the services are known (policy.go)
	running, noNew := a.solo.Running(solo.Wanted(st.Solo))
	refused := map[int64][]string{}
	for _, r := range st.Refuse {
		refused[r.Sub] = append(refused[r.Sub], r.IPs...)
	}
	for _, i := range running {
		if i.TCP() {
			spec.TCPPorts = append(spec.TCPPorts, i.Port)
		}
		if i.UDP() {
			spec.UDPPorts = append(spec.UDPPorts, i.Port)
		}
		spec.Solo = append(spec.Solo, nft.SoloPort{Node: i.Node, Sub: i.Sub, Port: i.Port, TCP: i.TCP(), UDP: i.UDP(), NoNew: noNew[i.Key()],
			Refused: refused[i.Sub]})
	}
	limited := map[int64]bool{}
	for _, l := range st.Speed {
		limited[l.Sub] = true
	}
	for _, w := range st.WireGuard {
		for _, peer := range w.Peers { // a limited user's speed, by their own tunnel addresses
			if limited[peer.SubID] {
				spec.WGSpeed = append(spec.WGSpeed, nft.WGSpeed{Sub: peer.SubID, Iface: w.Name, Addrs: peer.AllowedIPs})
			}
		}
		spec.UDPPorts = append(spec.UDPPorts, w.ListenPort)
		g := nft.WGNat{NodeID: w.NodeID, Iface: w.Name, SNAT: w.SNAT}
		for _, ad := range w.Address {
			if _, n, err := net.ParseCIDR(ad); err == nil {
				if strings.Contains(ad, ".") {
					g.Subnet4 = n.String()
				} else if !sys.IPv6Off() {
					g.Subnet6 = n.String()
				}
			}
		}
		spec.WG = append(spec.WG, g)
	}
	return spec
}

// keepsCerts: the state has a Let's Encrypt certificate for this server to obtain and renew.
func keepsCerts(st *proto.State) bool {
	if st.Xray != nil {
		for _, in := range st.Xray.Inbounds {
			if in.ACME != "" {
				return true
			}
		}
	}
	for _, n := range st.Hysteria {
		if n.ACME != "" {
			return true
		}
	}
	for _, n := range st.Solo {
		if n.ACME != "" {
			return true
		}
	}
	return false
}

// allowEnds applies the state again when the allowlist's or the port policy's trial is over (the
// first of untils still to come), so it ends on time on the server itself - also while the panel
// cannot be reached.
func (a *Agent) allowEnds(untils ...int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.allowTimer != nil {
		a.allowTimer.Stop()
		a.allowTimer = nil
	}
	var next time.Duration
	for _, u := range untils {
		if u == 0 {
			continue
		}
		if d := time.Until(time.Unix(u, 0)); d > 0 && (next == 0 || d < next) {
			next = d
		}
	}
	if next > 0 {
		a.allowTimer = time.AfterFunc(next+time.Second, a.reapply)
	}
}

func runtimeOK() bool { return runtime.GOOS == "linux" }

// ---------------------------------------------------------------- actions

func (a *Agent) runAction(ctx context.Context, st *proto.State, act proto.Action) (string, error) {
	var args map[string]any
	_ = json.Unmarshal(act.Args, &args)
	switch act.Kind {
	case proto.ActionRestartXray:
		if err := a.xray.Restart(ctx); err != nil {
			return "", err
		}
		a.event("core_restarted", "warn", "Xray restarted on request")
		a.reapply()
		return "Xray restarted", nil
	case proto.ActionRestartPending:
		var done []string
		if a.xray.Waiting() {
			if err := a.xray.Restart(ctx); err != nil {
				return "", err
			}
			a.event("core_restarted", "warn", "Xray restarted on request to apply the settings that waited")
			done = append(done, "Xray")
		}
		n, err := a.hy.RestartPending(ctx)
		if n > 0 {
			a.event("core_restarted", "warn", fmt.Sprintf("Hysteria2 restarted on request to apply the configuration that waited (%d protocol(s))", n))
			done = append(done, fmt.Sprintf("%d Hysteria2 protocol(s)", n))
		}
		ns, serr := a.solo.RestartPending()
		if ns > 0 {
			who := fmt.Sprintf("%d users' own servers", ns)
			if ns == 1 {
				who = "1 user's own server"
			}
			a.event("core_restarted", "warn", who+" (mieru, Snell) restarted on request: they run without root rights now")
			done = append(done, who)
		}
		a.reapply()
		if err = errors.Join(err, serr); err != nil {
			return strings.Join(done, " and "), err
		}
		if len(done) == 0 {
			return "nothing waited for a restart", nil
		}
		return strings.Join(done, " and ") + " restarted", nil
	case proto.ActionRestartAll:
		return a.restartAll(ctx)
	case proto.ActionReinstall:
		var r proto.Reinstall
		if err := json.Unmarshal(act.Args, &r); err != nil || (r.Core != "xray" && r.Core != "hysteria" && r.Core != "all") {
			return "", errors.New("reinstall: the core is xray, hysteria or all")
		}
		if r.Rebuild || r.Clean { // the whole server's proxies (rebuild.go)
			return a.rebuild(ctx, st, r.Clean)
		}
		return a.reinstall(ctx, st, r.Core)
	case proto.ActionInstallCores:
		return a.installCores(ctx, st) // prepare.go
	case proto.ActionProtect:
		var p proto.Protect
		if err := json.Unmarshal(act.Args, &p); err != nil {
			return "", errors.New("unreadable fix")
		}
		out, err := a.protect.Do(ctx, p)
		what := "a fix"
		if p.Fix != nil {
			what = strings.ReplaceAll(p.Fix.Kind, "_", " ")
		}
		if p.Undo {
			what = fmt.Sprintf("undo %d", p.ID)
		}
		if err != nil {
			a.event("protect", "warn", "Protective step not done ("+what+"): "+err.Error())
		} else {
			a.event("protect", "warn", "Protective step on request ("+what+"): "+out)
		}
		if (p.Fix != nil && p.Fix.Kind == proto.FixBlockSSH) || p.Undo {
			a.reapply() // nftables follows the addresses blocked from SSH
		}
		return out, err
	case proto.ActionUpgradeXray:
		v, _ := args["version"].(string)
		if v == "" {
			v = st.Cores.Xray
		}
		return a.xray.Upgrade(ctx, strings.TrimPrefix(v, "v"), st.Cores.Mirror)
	case proto.ActionUpgradeHysteria, proto.ActionUpgradeRealm:
		name, label, want := "hysteria", "Hysteria", st.Cores.Hysteria
		if act.Kind == proto.ActionUpgradeRealm {
			name, label, want = "realm", "realm", st.Cores.Realm
		}
		if v, _ := args["version"].(string); v != "" {
			want = v
		}
		want = strings.TrimPrefix(want, "v")
		units, restart := a.hy.Units(), a.hy.RestartAll
		if name == "realm" {
			units, restart = a.realm.Units(), a.realm.RestartAll
		}
		prev, n, err := cores.Move{Base: DataDir, Name: name, Version: want, Mirror: st.Cores.Mirror, Up: service.Up(units), Restart: restart,
			Unsteady: service.Unsteady, Why: service.Logs}.Do(ctx)
		if n == 0 && err != nil {
			a.reapply()
			return "", fmt.Errorf("upgrading %s to %s: %w", label, want, err)
		}
		a.event("core_restarted", "warn", fmt.Sprintf("%s upgraded from %s to %s on request (%d restarted)", label, nzs(prev, "none"), want, n))
		a.reapply()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s %s -> %s (%d restarted)", label, nzs(prev, "none"), want, n), nil
	case proto.ActionUpgradeSolo:
		changed, n, err := a.solo.Upgrade(ctx, st.Cores)
		if len(changed) > 0 {
			a.event("core_restarted", "warn", fmt.Sprintf("Users' own servers upgraded on request: %s (%d restarted)", strings.Join(changed, ", "), n))
			a.reapply()
		}
		if err != nil {
			return "", fmt.Errorf("upgrading the users' own servers: %w", err)
		}
		if len(changed) == 0 {
			return "mieru, Snell and AnyTLS already run the versions in the panel's settings", nil
		}
		return fmt.Sprintf("%s (%d restarted)", strings.Join(changed, ", "), n), nil
	case proto.ActionUpgradeAgent:
		sums, _ := args["sha256"].(map[string]any)
		want, _ := sums[runtime.GOARCH].(string)
		return a.upgradeSelf(ctx, want)
	case proto.ActionCheckTarget:
		var req proto.TargetCheck
		_ = json.Unmarshal(act.Args, &req)
		if len(req.Targets) > 16 {
			req.Targets = req.Targets[:16]
		}
		out := map[string]any{"node_id": req.NodeID, "auto": req.Auto}
		// test the sites side by side, four at a time
		results := make([]proto.TargetResult, len(req.Targets))
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for i, t := range req.Targets {
			wg.Add(1)
			go func(i int, t proto.TargetSpec) {
				defer wg.Done()
				sem <- struct{}{}
				results[i] = a.xray.TestTarget(ctx, t)
				<-sem
			}(i, t)
		}
		wg.Wait()
		out["results"] = results
		b, _ := json.Marshal(out)
		return string(b), nil
	case proto.ActionScan:
		res := scan.Run(func(unit string) bool { return strings.HasPrefix(unit, "meridian-") })
		units := map[string]bool{}
		for _, f := range res.Found {
			if f.Unit != "" {
				units[f.Unit] = true
			}
		}
		a.mu.Lock()
		a.scanned = units
		a.mu.Unlock()
		b, err := json.Marshal(res)
		if err != nil {
			return "", err
		}
		if len(b) > 4<<20 {
			return "", errors.New("the existing configuration is too large to import (over 4 MB)")
		}
		return string(b), nil
	case proto.ActionStopService:
		unit, _ := args["unit"].(string)
		if !unitRE.MatchString(unit) || strings.HasPrefix(unit, "meridian-") {
			return "", fmt.Errorf("%q is not a service this agent may stop", unit)
		}
		a.mu.Lock()
		ok := a.scanned[unit]
		a.mu.Unlock()
		if !ok {
			return "", fmt.Errorf("%s was not found by the last scan - scan the server again first", unit)
		}
		if err := service.DisableNow(unit); err != nil {
			return "", err
		}
		a.event("service_stopped", "warn", unit+" stopped and disabled for the takeover")
		return unit + " stopped and disabled", nil
	case proto.ActionConsole:
		return a.startConsole(args) // console.go
	case proto.ActionShareAdd: // the server's own panel shares it with another (share.go)
		return a.shareAdd(ctx, act.Args)
	case proto.ActionShareRemove:
		return a.shareRemove(act.Args)
	case proto.ActionCheckExit:
		var req proto.ExitCheck
		if err := json.Unmarshal(act.Args, &req); err != nil {
			return "", errors.New("the check's settings cannot be read")
		}
		b, _ := json.Marshal(checkExit(ctx, req))
		return string(b), nil
	case proto.ActionTune: // the one-click setup's part on this host (tune/)
		return a.tuneAction(ctx, act.Args)
	case proto.ActionCheckNow: // the protections and the health check, now
		return a.checkNow(ctx), nil
	case proto.ActionCheckPorts: // are another server's ports open to the outside, seen from here?
		var req proto.PortCheck
		if err := json.Unmarshal(act.Args, &req); err != nil {
			return "", errors.New("the check's settings cannot be read")
		}
		var addrs []netip.Addr
		for _, x := range req.Addrs {
			if ip, err := netip.ParseAddr(x); err == nil && len(addrs) < 16 {
				addrs = append(addrs, ip)
			}
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		b, _ := json.Marshal(proto.PortCheckResult{Seen: reach.Check(ctx, addrs, req.Ports, nil)})
		return string(b), nil
	case proto.ActionNetCapture: // a recording of packet headers, uploaded when it ends (sniff/record.go)
		var req proto.NetCaptureArgs
		if err := json.Unmarshal(act.Args, &req); err != nil {
			return "", errors.New("the recording's settings cannot be read")
		}
		if !runtimeOK() {
			return "", errors.New("recordings work on Linux only")
		}
		if err := a.net.StartCapture(req); err != nil {
			return "", err
		}
		return "recording", nil
	case proto.ActionNetCaptureStop:
		var req proto.NetCaptureArgs
		_ = json.Unmarshal(act.Args, &req)
		a.net.StopCapture(req.ID)
		return "stopping", nil
	}
	return "", fmt.Errorf("unknown action %q", act.Kind)
}

// unitRE: a service another program runs, as the scan names it - a systemd unit ("x-ui.service") or
// an OpenRC service ("x-ui")
var unitRE = regexp.MustCompile(`^[A-Za-z0-9@_:-][A-Za-z0-9@_.:-]{0,119}$`)

// upgradeSelf replaces the agent binary with the panel's and restarts the agent unit. Cores keep
// running; only the agent process restarts. want is the binary's SHA-256 as sent by the panel in
// the signed state - the download itself may travel over plain HTTP, the checksum never does.
func (a *Agent) upgradeSelf(ctx context.Context, want string) (string, error) {
	want = strings.ToLower(strings.TrimSpace(want))
	if len(want) != 64 {
		return "", errors.New("the panel sent no checksum for this agent build - upgrade the panel first")
	}
	// a repeated request (an upgrade whose result was lost, sent again): no needless restart. The
	// running binary counts, not the file - an upgrade that wrote it but never restarted still has to
	if cur, err := os.ReadFile("/proc/self/exe"); err == nil {
		if h := sha256.Sum256(cur); hex.EncodeToString(h[:]) == want {
			return "the agent runs this build already - nothing to do", nil
		}
	}
	name := "meridian-agent-linux-" + runtime.GOARCH
	base := strings.TrimRight(a.cfg.Panel, "/") + "/agent/v1/download/" + name
	get := func(u string) ([]byte, error) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		resp, err := (&http.Client{Transport: a.client.link, Timeout: 10 * time.Minute}).Do(req) // through the relay, when there is one
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", u, resp.Status)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	}
	bin, err := get(base)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(bin)
	if hex.EncodeToString(h[:]) != want {
		return "", errors.New("downloaded agent does not match the checksum the panel sent")
	}
	tmp := BinPath + ".new"
	a.health.Upgrading(want) // the agent's own new program: no finding
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return "", err
	}
	if out, err := exec.Command(tmp, "version").CombinedOutput(); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("new agent does not run: %s", strings.TrimSpace(string(out)))
	}
	if err := os.Rename(tmp, BinPath); err != nil {
		return "", err
	}
	go func() {
		time.Sleep(3 * time.Second) // let the result reach the panel first
		if service.Init() == "openrc" {
			// supervise-daemon starts the new binary when this process ends (an rc-service restart
			// from inside the service would stop its own caller half way)
			os.Exit(0)
		}
		_ = service.Restart(Unit)
	}()
	return "agent upgraded; restarting the agent (traffic is not affected)", nil
}

// restartAll restarts everything that carries traffic, on the supervisor's request: Xray, every
// Hysteria2 server and every user's own server (mieru, Snell, AnyTLS), each with what it should run
// now - whatever waited for a restart included - and the realm forwards; then the agent itself, once
// the result is on its way (that restart touches no traffic). Devices reconnect by themselves.
func (a *Agent) restartAll(ctx context.Context) (string, error) {
	var done, errs []string
	if a.xray.Installed() {
		if err := a.xray.Restart(ctx); err != nil {
			errs = append(errs, "Xray: "+err.Error())
		} else {
			done = append(done, "Xray")
		}
	}
	count := func(one, many string, n int, err error) {
		if err != nil {
			errs = append(errs, many+": "+err.Error())
		}
		switch {
		case n == 1:
			done = append(done, "1 "+one)
		case n > 1:
			done = append(done, fmt.Sprintf("%d %s", n, many))
		}
	}
	n, err := a.hy.RestartAll()
	count("Hysteria2 server", "Hysteria2 servers", n, err)
	n, err = a.solo.RestartAll()
	count("user's own server (mieru, Snell, AnyTLS)", "users' own servers (mieru, Snell, AnyTLS)", n, err)
	n, err = a.realm.RestartAll()
	count("realm forward", "realm forwards", n, err)
	what := "nothing carried traffic"
	if len(done) > 0 {
		what = strings.Join(done, ", ")
	}
	a.event("core_restarted", "warn", "Restarted on request: "+what+"; the agent restarts too")
	a.reapply()
	go func() {
		time.Sleep(3 * time.Second) // let the result reach the panel first
		if service.Init() == "openrc" {
			os.Exit(0) // supervise-daemon starts it again (see upgradeSelf)
		}
		_ = service.Restart(Unit)
	}()
	if len(errs) > 0 {
		return what + " restarted; the agent restarts too", errors.New(strings.Join(errs, "; "))
	}
	return what + " restarted; the agent restarts too", nil
}

// SoloRunDir is where users' own servers keep their sockets (mita's control sockets), the
// account's to write.
func SoloRunDir() string { return filepath.Join(filepath.Dir(RunDir), "meridian-solo") }

// ownPath says whether a path is Rosélune's own on this server: the agent, its data (cores, state)
// and its settings. Protective steps never touch those.
func ownPath(p string) bool {
	if p == BinPath || p == BinPath+".new" {
		return true
	}
	for _, d := range []string{DataDir, ConfDir, RunDir} {
		if p == d || strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- reports

// reportEvery is how often the panel wants reports: its milliseconds when it sends them (down to half
// a second), else its seconds (from 5), else 10 seconds.
func reportEvery(st *proto.State) time.Duration {
	switch {
	case st == nil:
	case st.Agent.ReportMS >= 500:
		return time.Duration(min(st.Agent.ReportMS, 120000)) * time.Millisecond
	case st.Agent.ReportInterval >= 5:
		return time.Duration(st.Agent.ReportInterval) * time.Second
	}
	return 10 * time.Second
}

// rateWin is the window of counts behind one panel's speeds (slot 0: the home panel).
func (a *Agent) rateWin(slot int) *rateWindow {
	if a.rateWins == nil {
		a.rateWins = map[int]*rateWindow{}
	}
	w := a.rateWins[slot]
	if w == nil {
		w = &rateWindow{}
		a.rateWins[slot] = w
	}
	return w
}

// batchEvery is the longest the accumulated counts wait before they go with a report: with reports
// faster than this, the counts go with every report that is due one, so the panel records traffic a few
// times a minute however fast the live view is.
const batchEvery = 5 * time.Second

// netBatchEvery: how often the network monitor's counts join the outbox (see report).
const netBatchEvery = time.Minute

// liveFor is how long reports stay fast after the panel last asked for it: a lost answer does not end
// the live view at once, and a closed one ends soon.
const liveFor = 15 * time.Second

// watched takes what the panel's answer says of the live view (ReportAck.LiveMS).
func (a *Agent) watched(ms int, t time.Time) {
	if ms < 500 {
		a.liveEvery, a.liveUntil = 0, time.Time{}
		return
	}
	a.liveEvery = time.Duration(min(ms, 5000)) * time.Millisecond
	a.liveUntil = t.Add(liveFor)
}

// nextReport is the time to the next report: the panel's pace, or the live view's while someone
// watches and it is faster. Only reports go faster: the counts still go every batchEvery at most.
func (a *Agent) nextReport(t time.Time) time.Duration {
	every := reportEvery(a.current())
	if a.liveEvery > 0 && a.liveEvery < every && t.Before(a.liveUntil) {
		return a.liveEvery
	}
	return every
}

func (a *Agent) reportLoop(ctx context.Context) {
	a.sampler.Sample()
	interval := func() time.Duration { return a.nextReport(time.Now()) }
	timer := time.NewTimer(2 * time.Second)
	for {
		select {
		case <-ctx.Done():
			if runtimeOK() {
				a.out.addNet(a.net.TakeBatch()) // kept with the rest, sent when the agent is back
			}
			a.out.flush()
			return
		case <-timer.C:
		case <-a.kick:
		}
		a.report(ctx)
		timer.Reset(interval())
	}
}

func (a *Agent) report(ctx context.Context) {
	st := a.current()
	connLog, destLog := true, true
	if st != nil {
		connLog, destLog = st.Agent.ConnLog, st.Agent.DestLog
	}
	homeConn, homeDest := connLog, destLog
	guests := a.guestStates()
	for _, g := range guests { // collected when any panel wants them; each gets only what it asked for
		connLog = connLog || g.st.Agent.ConnLog
		destLog = destLog || g.st.Agent.DestLog
	}
	a.sampler.Sample()
	counted := a.nft.TakeAll()

	live := &proto.Live{Sys: a.sampler.Sys(), Ports: a.facts.listening(),
		Cores: map[string]proto.CoreStatus{}, Certs: a.shared.report(), RelayConns: a.relay.open()}
	a.client.linkStatus(live)
	live.Fwds = a.nft.FwdStates()       // how the users' forwarding rules run (nft/userfwd.go)
	live.Usage = a.facts.use()          // what the agent and the cores take of the host (slowfacts.go)
	live.Outbox = a.facts.outbox(a.out) // what keeping the reports on disk cost (slowfacts.go)
	if runtimeOK() {
		// the network monitor now (sniff/) - its connections while the panel wants them (livesame.go)
		live.Net = a.net.Live(a.same.flows())
	}
	var traffic []proto.UserTraffic
	var ips []proto.IPSeen
	var dests []proto.DestSeen
	if runtimeOK() {
		xc := a.xray.Collect(ctx, connLog, destLog)
		if a.xray.Installed() {
			live.Cores["xray"] = xc.Status
		}
		traffic = append(traffic, xc.Traffic...)
		ips = append(ips, xc.IPs...)
		dests = append(dests, xc.Dests...)
		live.Online = append(live.Online, xc.Online...)

		hc := a.hy.Collect(connLog, destLog)
		for id, cs := range hc.Status {
			live.Cores[fmt.Sprintf("hysteria-%d", id)] = cs
		}
		traffic = append(traffic, hc.Traffic...)
		ips = append(ips, hc.IPs...)
		dests = append(dests, hc.Dests...)
		live.Online = append(live.Online, hc.Online...)

		wc := a.wg.Collect(connLog, destLog)
		traffic = append(traffic, wc.Traffic...)
		ips = append(ips, wc.IPs...)
		dests = append(dests, wc.Dests...)
		live.Online = append(live.Online, wc.Online...)
		a.mu.Lock()
		full := a.full
		a.mu.Unlock()
		if full == nil {
			full = st
		}
		// mieru and Snell: each user's port - what it carried, the devices on it - and their
		// processes; grace that ended stops a process (solo/)
		a.solo.Expire(solo.Wanted(full.Solo))
		for k, d := range counted.Solo {
			traffic = append(traffic, proto.UserTraffic{Sub: k[1], Node: k[0], Up: d[0], Down: d[1]})
		}
		so := a.solo.Online()
		live.Online = append(live.Online, so...)
		if connLog {
			for _, u := range so {
				for _, ip := range u.IPs {
					ips = append(ips, proto.IPSeen{Sub: u.Sub, Node: u.Node, IP: ip.IP, First: ip.Since, Last: ip.Last})
				}
			}
		}
		// devices that stay online go to the connection log once a minute, not with every report (iplog.go)
		ips = a.presence.thin(ips, time.Now().Unix())
		for name, cs := range a.solo.Status() {
			live.Cores[name] = cs
		}
		if cs, on := a.realm.Status(); on {
			live.Cores["realm"] = cs
		}
		a.limitDevices(full, live.Online) // users' speed limits follow their devices (limits.go)
	}
	var fwds []proto.FwdTraffic
	for id, c := range counted.Forwards {
		fwds = append(fwds, proto.FwdTraffic{ID: id, Up: c.Up, Down: c.Down, Conns: c.Conns})
	}
	rx, tx := a.sampler.TakeNIC()
	a.health.Carried(carriedBytes(traffic, fwds))
	// the panels the server is shared with get their own part (share.go); the host's load, ports and
	// Xray's state are every panel's
	host := *live
	host.Online, host.Certs, host.Cores = nil, nil, map[string]proto.CoreStatus{}
	host.Net = nil // what crosses the host's network is the home panel's alone
	if xs, ok := live.Cores["xray"]; ok {
		host.Cores["xray"] = xs
	}
	traffic, ips, dests, fwds, parts := splitCollected(traffic, ips, dests, live, fwds)
	// speed now, per user and per client address (rates.go): over the time since the last report
	var ipBytes map[string][2]int64
	if runtimeOK() && nft.Available() {
		ipBytes = nft.TakeIPBytes()
	}
	secs := 0.0
	if !a.rateAt.IsZero() {
		secs = time.Since(a.rateAt).Seconds()
	}
	a.rateAt = time.Now()
	a.stream.setOnline(live.Online)
	rt, rip, rsecs := a.rateWin(0).add(secs, traffic, ipBytes) // over 5 seconds at least (rates.go)
	live.Rates, live.IPRates, live.NodeRates = userRates(rt, rsecs), ipRates(rip, live.Online, rsecs), nodeRates(rt, rsecs)
	pings := a.ping.Take()
	var homePings []proto.PingResult
	guestPings := map[int][]proto.PingResult{}
	for _, r := range pings {
		if slot, own := slotOf(r.ID); slot > 0 {
			r.ID = own
			guestPings[slot] = append(guestPings[slot], r)
		} else {
			homePings = append(homePings, r)
		}
	}
	a.out.addPings(homePings)
	if !homeConn {
		ips = nil
	}
	if !homeDest {
		dests = nil
	}
	for _, g := range a.guestList() {
		p := parts[g.slot]
		if p == nil {
			p = &guestPart{cores: map[string]proto.CoreStatus{}}
		}
		g.mu.Lock()
		gConn, gDest := g.state != nil && g.state.Agent.ConnLog, g.state != nil && g.state.Agent.DestLog
		gl := host
		gl.Online, gl.Certs = p.online, p.certs
		gt, gip, gsecs := a.rateWin(g.slot).add(secs, p.traffic, ipBytes)
		gl.Rates, gl.IPRates, gl.NodeRates = userRates(gt, gsecs), ipRates(gip, p.online, gsecs), nodeRates(gt, gsecs)
		gl.Cores = map[string]proto.CoreStatus{}
		for k, v := range host.Cores {
			gl.Cores[k] = v
		}
		for k, v := range p.cores {
			gl.Cores[k] = v
		}
		g.live = &gl
		g.mu.Unlock()
		gi, gd := p.ips, p.dests
		if !gConn {
			gi = nil
		}
		if !gDest {
			gd = nil
		}
		g.out.add(p.traffic, p.fwds, gi, gd, proto.NICDelta{RX: rx, TX: tx}, nil, 0, nil)
		g.out.addPings(guestPings[g.slot])
		g.saveOut()
	}

	a.mu.Lock()
	events := a.events
	a.events = nil
	results := append([]proto.ActionResult(nil), a.results...)
	applied := a.applied
	// the host facts every 10 minutes - or at once when what it supports changes (nftables installed)
	// or its addresses do (one added or gone: protocols bound to it and the panel's warnings follow;
	// a new public address: links to this server follow)
	caps := a.facts.hostCaps()
	caps.APIPort = a.cfg.APIPort
	caps.RestartPending = true
	caps.Certs = true   // resolves the panel's shared certificates
	caps.Relay = true   // reaches the panel through a relay, and relays others
	caps.PortHop = true // redirects Hysteria2's port hopping ranges
	caps.Limits = true  // enforces users' speed limits and turns away devices over a limit
	caps.Console = consoleAllowed()
	caps.Share = true       // can be shared with other panels (share.go)
	caps.Cut = true         // cuts the open connections of users taken off (xray/cuts.go, hy)
	caps.Solo = true        // runs mieru and Snell, one process per user (solo/)
	caps.AnyTLS = true      // and AnyTLS, with sing-box
	caps.BlockSites = true  // keeps them from a protocol's blocked sites (solo/)
	caps.BlockPage = true   // sends blocked web pages to the block page (blockpage/)
	caps.RestartAll = true  // restarts everything on request (restartAll)
	caps.Protect = true     // offers fixes with findings and does them on request (protect/)
	caps.Prepare = true     // prepares the server by itself and says how it goes (prepare.go)
	caps.Reinstall = true   // installs its cores again on request (prepare.go)
	caps.Guard = true       // runs the security mode the supervisor turns on (guard.go)
	caps.GuardMore = true   // ...with all its parts, and only the health checks wanted
	caps.CheckNow = true    // looks at the protections and the server's health on request (guardcheck.go)
	caps.CoreBack = true    // goes back to the version before when a core's new one does not run (cores/switch.go)
	caps.Tune = true        // sets up BBR and fq, a key and the SSH port on request (tune/)
	caps.Setup = true       // runs the supervisor's setup script after the cores (setup.go)
	caps.Rates = true       // measures speed now, per user and per client address (rates.go)
	caps.LiveSpeed = true   // reports faster while someone watches (ReportAck.LiveMS)
	caps.LiveStream = true  // sends the live speeds on a channel of their own (speedstream.go)
	caps.UpgradeSolo = true // upgrades mieru, Snell and AnyTLS on request (solo/)
	caps.HostAllow = true   // keeps the server's own ports to the IP allowlist (nft allow_in)
	caps.UserAllow = true   // lets only users' registered addresses reach its services (nft users)
	caps.PortPolicy = true  // reports what listens and keeps the host to the port policy (policy.go)
	// runs users' forwarding rules, which need nftables (nft/userfwd.go)
	caps.UserForwards = caps.Nftables
	caps.NetMon = runtimeOK() // the network monitor (sniff/)
	addrs := sys.LocalAddrs()
	// the host's name servers changed: the users' servers' account may ask the new ones (nft solo_out)
	if a.resolvers != nil && !slices.Equal(a.resolvers, sys.Resolvers()) {
		a.resolvers = nil
		defer a.reapply()
	}
	sendHello := time.Since(a.lastHello) > 10*time.Minute || caps != a.lastCaps || !slices.Equal(addrs, a.lastAddrs) || a.pub.moved()
	a.mu.Unlock()

	a.out.add(traffic, fwds, ips, dests, proto.NICDelta{RX: rx, TX: tx}, events, counted.GeoDrops, &Baselines{Boot: a.boot,
		WG: a.wg.Baseline(), NFT: a.nft.Baseline(), Xray: a.xray.LogPos(), Hy: a.hy.LogPos()})
	// what the network monitor counted, counted once like traffic - once a minute: its history is kept
	// per minute, and fewer, larger batches cost the panel less than one every few seconds
	if runtimeOK() && time.Since(a.netAt) >= netBatchEvery {
		a.out.addNet(a.net.TakeBatch())
		a.netAt = time.Now()
	}
	a.mu.Lock()
	mergeErrs := a.mergeErrs
	a.mu.Unlock()
	live.Shares = a.shareStatus(mergeErrs) // the panels the server is shared with (share.go)
	live.Prepare = a.prep.status()         // preparing the server (prepare.go)
	live.Guard = a.guard.status()          // the security mode (guard.go)
	live.Host = a.hostSetup()              // BBR, SSH ... for the one-click setup (tune/)
	live.Setup = a.setup.status()          // the supervisor's setup script (setup.go)
	live.Taken = a.takenFor(0)
	live.Inventory, live.Policy = a.policyLive() // the port policy: the home panel's alone (policy.go)
	// the counts: in flight until the panel has them; new ones at most every batchEvery
	batch := a.out.pending()
	if batch == nil && (reportEvery(st) >= batchEvery || time.Since(a.batchAt) >= batchEvery || len(events) > 0) {
		batch = a.out.next()
	}
	rep := &proto.Report{Instance: a.out.Instance, Batch: batch, Live: live, Applied: applied,
		ActionResults: results, Health: a.health.Report()}
	// what changes seldom goes only when it changed, if the panel keeps it (livesame.go)
	sameNow, sameFull := a.same.leave(rep)
	// on disk before it leaves: the batch in flight and the counters it came from go together, so a
	// stop during the send neither repeats nor loses anything
	a.out.save()
	if sendHello {
		h := sys.Hello(Version, a.started)
		h.Caps = caps
		rep.Hello = h
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	ack, err := a.client.Report(rctx, rep)
	cancel()
	if err != nil {
		slog.Warn("report not delivered - will resend", "err", err)
		a.out.save()
		return
	}
	a.out.ack(ack.Ack)
	a.watched(ack.LiveMS, time.Now())
	a.stream.ask(ack.StreamMS)
	a.same.delivered(ack, sameNow, sameFull)
	if batch != nil {
		a.batchAt = time.Now()
	}
	a.out.save()
	a.health.Delivered(rep.Health)
	a.mu.Lock()
	if sendHello {
		a.lastHello = time.Now()
		a.lastCaps = caps
		a.lastAddrs = addrs
		a.pub.delivered(rep.Hello)
	}
	// results that reached the panel are done
	keep := a.results[:0]
	for _, r := range a.results {
		delivered := false
		for _, s := range results {
			if s.ID == r.ID {
				delivered = true
			}
		}
		if !delivered {
			keep = append(keep, r)
		}
	}
	delivered := len(keep) < len(a.results)
	a.results = keep
	a.mu.Unlock()
	if delivered {
		a.saveDone()
	}
}

// ---------------------------------------------------------------- persistence

func (a *Agent) statePath() string { return filepath.Join(DataDir, "state.json") }

func (a *Agent) saveState(st *proto.State) {
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	tmp := a.statePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, a.statePath())
	}
}

func (a *Agent) loadState() *proto.State {
	b, err := os.ReadFile(a.statePath())
	if err != nil {
		return nil
	}
	var st proto.State
	if json.Unmarshal(b, &st) != nil || st.Rev == "" {
		return nil
	}
	return &st
}

func (a *Agent) donePath() string {
	if a.actions != "" { // a test's own file: DataDir is not read at all
		return a.actions
	}
	return filepath.Join(DataDir, "actions-done.json")
}

// actionsFile is what the agent keeps of actions: the ids it started (each runs once, across restarts
// too - an upgrade restarts the agent), when the panel made each, and the results the panel has not
// acknowledged yet, so a result outlives a restart before the next report (an upgrade's always does).
type actionsFile struct {
	Done    []int64              `json:"done"`
	At      map[string]int64     `json:"at,omitempty"` // id -> Action.At
	Results []proto.ActionResult `json:"results,omitempty"`
}

func (a *Agent) loadDone() {
	b, err := os.ReadFile(a.donePath())
	if err != nil {
		return
	}
	var f actionsFile
	if json.Unmarshal(b, &f) != nil {
		if json.Unmarshal(b, &f.Done) != nil { // agents before 1.0 kept the ids alone
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, id := range f.Done {
		a.done[id] = f.At[strconv.FormatInt(id, 10)]
	}
	a.results = append(a.results, f.Results...)
}

func (a *Agent) saveDone() {
	a.actionsMu.Lock()
	defer a.actionsMu.Unlock()
	a.mu.Lock()
	f := actionsFile{Done: make([]int64, 0, len(a.done)), At: map[string]int64{}, Results: slices.Clone(a.results)}
	at := map[int64]int64{}
	for id, t := range a.done {
		f.Done = append(f.Done, id)
		at[id] = t
	}
	a.mu.Unlock()
	slices.Sort(f.Done)
	if len(f.Done) > 1000 { // the newest: ids only grow
		f.Done = f.Done[len(f.Done)-1000:]
	}
	for _, id := range f.Done {
		if at[id] != 0 {
			f.At[strconv.FormatInt(id, 10)] = at[id]
		}
	}
	b, _ := json.Marshal(f)
	tmp := a.donePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, a.donePath())
	}
}

// decommission removes everything the agent manages and the agent itself: the panel deleted
// this server.
func (a *Agent) decommission() {
	slog.Warn("this server was deleted in the panel - removing Rosélune from it")
	Uninstall(false)
	os.Exit(0)
}

// graceOf is State.Grace as user -> until.
func graceOf(list []proto.Grace) map[int64]int64 {
	out := make(map[int64]int64, len(list))
	for _, g := range list {
		if g.Sub > 0 && g.Until > out[g.Sub] {
			out[g.Sub] = g.Until
		}
	}
	return out
}
