package panel

import (
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"meridian/internal/proto"
	"meridian/internal/update"
)

// ---------------------------------------------------------------- settings

// Settings are panel-wide. They are always written out in full, so what the UI shows is what is
// stored - no field silently falls back to a frontend default.
type Settings struct {
	SiteTitle        string  `json:"site_title" doc:"Panel name shown on pages and in apps"`
	PublicURL        string  `json:"public_url" doc:"How agents and browsers reach the panel, e.g. https://panel.example.com"`
	SubURL           string  `json:"sub_url" doc:"Optional separate base URL for subscription links"`
	Timezone         string  `json:"timezone" doc:"IANA timezone for day boundaries, e.g. Asia/Shanghai"`
	ConnLog          bool    `json:"conn_log" doc:"Record connecting IPs"`
	DestLog          bool    `json:"dest_log" doc:"Record destinations"`
	LogRetention     int     `json:"log_retention" doc:"Days to keep IP and destination history (1-400)"`
	AuditChanges     bool    `json:"audit_changes" doc:"Keep the change log: every change made through the API, by whom and how, with secrets redacted"`
	AuditBodies      bool    `json:"audit_bodies" doc:"Keep what each change asked for (the request, secrets redacted) in the change log"`
	AuditRetention   int     `json:"audit_retention" doc:"Days to keep the change log, configuration revisions, collection gaps and health history (7-1000)"`
	ReportInterval   float64 `json:"report_interval" doc:"Seconds between agent reports: 0.5, 1, 2 or 3 for a live view (more work for servers and the panel), or 5-120"`
	XrayVersion      string  `json:"xray_version" doc:"Xray version new servers install, e.g. 26.11.9"`
	HysteriaVersion  string  `json:"hysteria_version" doc:"Hysteria version new servers install"`
	RealmVersion     string  `json:"realm_version" doc:"realm version new servers install"`
	MitaVersion      string  `json:"mita_version" doc:"mieru server (mita) version servers install for mieru"`
	SnellVersion     string  `json:"snell_version" doc:"snell-server version servers install for Snell - one Rosélune can verify (5.0.1)"`
	SingBoxVersion   string  `json:"singbox_version" doc:"sing-box version servers install for AnyTLS"`
	Mirror           bool    `json:"mirror" doc:"Agents may download cores through the panel, when their official release does not answer"`
	CoreAutoUpgrade  bool    `json:"core_auto_upgrade" doc:"The proxy software follows its official releases on GitHub: once a day the panel looks for new ones of Xray, Hysteria, realm, mieru and sing-box and puts them into the versions here; servers install them between 03:00 and 05:00 panel time, one at a time - each program restarts once and its users reconnect by themselves. A version that does not run on a server is taken back and passed over. On for new panels. Off: versions change only here, and only a person upgrades servers. snell-server has no releases on GitHub"`
	AgentAutoUpgrade bool    `json:"agent_auto_upgrade" doc:"Servers' agents follow the panel by themselves, within minutes of it changing version, with nobody asked and nobody disconnected: the proxies keep running. On by default"`
	AutoUpdate       bool    `json:"auto_update" doc:"Install new Rosélune releases by themselves: checked every few hours, installed between 03:00 and 05:00 panel time, then every server's agent follows. Proxies keep running; only the panel restarts"`
	AutoRelay        int64   `json:"auto_relay" doc:"A server that keeps losing the panel (see panel_trouble on servers) is switched to reach it through this server, once - by itself, with an event; switch it back on its page at any time. 0 = off: the panel only tells"`
	Maintenance      bool    `json:"maintenance" doc:"Maintenance mode: only the supervisor can sign in; everyone else - users on their own pages, other accounts - sees \"Maintenance in progress\" and is signed out. Servers, protocols and subscriptions keep working"`
	MaintenanceNote  string  `json:"maintenance_note" doc:"A line added to the maintenance message, e.g. when it ends"`
	AgentTransport   string  `json:"agent_transport" doc:"How agents talk to the panel: ws = each over one lasting WebSocket (the default; an agent makes HTTP requests by itself while its WebSocket cannot be opened, e.g. behind a proxy that does not pass WebSockets) | http = HTTP requests only. Agents follow within a minute; nothing restarts"`

	StatusPage    string            `json:"status_page" doc:"off | home (the site's front page is the status page; the panel stays at /overview) | page (at /status)"`
	StatusDomain  string            `json:"status_domain" doc:"Optional domain that shows only the status page and the users' sign-in, e.g. status.example.com (point it at the panel)"`
	StatusAbout   string            `json:"status_about" doc:"A line of text on the sign-in page, e.g. who runs the service"`
	StatusHub     *serverLocation   `json:"status_hub" doc:"Where the panel is drawn on the status page's globe, with an arc from each server; null = not drawn"`
	StatusPublic  bool              `json:"status_public" doc:"Visitors see every server on the status page without signing in - where it is, up or down, load, bandwidth, traffic, expiry date - and sign in from its top-right button. Off: visitors see only the sign-in. Prices are never shown"`
	BlockPage     BlockPageSettings `json:"block_page" doc:"The block page (blockpage.go): changed only through PUT /api/block-page"`
	StatusIPs     bool              `json:"status_ips" doc:"The status page shows each server's public IP addresses - to everyone who opens it, you included (the panel always shows them). Off by default"`
	StatusNetwork bool              `json:"status_network" doc:"A server's details on the status page show its network profile: routes, network, usage, score and /24, with the address masked. The panel asks RIPEstat about its /24 and PeeringDB about its network, never about the address. Off by default"`
	// what of the status page visitors and users get, while it shows the servers to everyone (the
	// supervisor always sees all of it)
	StatusOverview bool     `json:"status_overview" doc:"Visitors and users get the overview - the globe, the totals, resources, bandwidth, throughput and the latest events. Off: they start at the list of servers. On by default"`
	StatusEvents   bool     `json:"status_events" doc:"Visitors and users see the servers' outages and recoveries of the last 30 days (the Events page, and on the overview). Off: only you see them. On by default"`
	StatusCharts   []string `json:"status_charts" doc:"The charts of a server's details (opened from its card) that visitors and users get: cpu, memory, disk, diskio, network, load, connections, temperature, ping (the ping monitors marked public). You always see all of them. All by default"`

	AgentPort int `json:"agent_port" doc:"Where new agents put their two loopback-only ports: the Xray API on this port, Hysteria's auth hook on the next (1024-65534, default 50000). Agents already installed keep theirs."`

	DefaultTone string `json:"default_tone" doc:"The look pages open with for people who have not picked one themselves (the palette button): romance (the default), umbrella, ice, celadon, ink, paper, mist, postmodern, time, minecraft, stranding, farewell (Farewell Letter: light or dark as the device is set), silentnight (Silent Night: morning or night as the device is set) - or auto: Ice, or Paper on a device set to light"`
	DefaultLang string `json:"default_lang" doc:"The language pages open with for people who have not picked one themselves: en (the default), zh-Hans (Chinese Simplified), zh-Hant (Chinese Traditional) or auto (follow the browser)"`

	LogoMark      string `json:"logo_mark" doc:"The built-in logo, shown while no logo is uploaded: rose (Rosélune's own, the default) | umbrella | confetti | pixel | bridge | letter | lantern"`
	LogoAnimation string `json:"logo_animation" doc:"How the logo moves while pages load and when someone signs in: assemble (the built-in logo's pieces fly in - the rose's petals, the umbrella's panels; an uploaded logo rises instead) | rise | pulse | spin | none. The logo itself is uploaded with PUT /api/settings/logo"`

	// when a user's data runs out (outofdata.go)
	QuotaMode     string `json:"quota_mode" doc:"When a user's data runs out, on every protocol: strict (the default) = everything they have open is cut at once and new connections are refused; loose = new connections are refused at once, and what they have open may go on until quota_grace_min minutes have passed or quota_grace_gb GB more were used, whichever comes first - then it is cut. Cutting what is open needs agents 1.3 or later (older ones only refuse new connections); WireGuard devices are cut at once in both modes"`
	QuotaGraceMin int    `json:"quota_grace_min" doc:"Loose mode: minutes what is open may go on (1-1440, default 10)"`
	QuotaGraceGB  int    `json:"quota_grace_gb" doc:"Loose mode: GB more what is open may use (1-1000, default 5)"`

	// the network monitor (netmon.go)
	NetMonitor   bool `json:"net_monitor" doc:"Watch every server's network: the agent reads the headers of every packet on the server's interfaces (never their content) and reports connections, hosts, services and programs (agents 1.6.3 and later). A server can be left out on its own Monitor settings"`
	NetRetention int  `json:"net_retention" doc:"Days to keep the network monitor's history: traffic per minute, per remote address, service and program (1-400, default 30)"`
	NetNames     bool `json:"net_names" doc:"Look up the names of the addresses servers talk to (reverse DNS, through each server's own resolver)"`
	NetPrograms  bool `json:"net_programs" doc:"Find which program on the server owns each connection"`
	NetFlows     int  `json:"net_flows" doc:"The most connections one live report carries, the busiest first (100-5000, default 200); what the rest carried is counted together"`
}

func defaultSettings() Settings {
	return Settings{
		SiteTitle:        productName,
		Timezone:         "UTC",
		ConnLog:          true,
		DestLog:          true,
		LogRetention:     30,
		NetMonitor:       false, // packet capture is for when it is wanted: it costs the servers and the panel
		NetRetention:     30,
		NetNames:         true,
		NetPrograms:      true,
		NetFlows:         proto.NetDefaultFlows,
		AuditChanges:     true,
		AuditBodies:      true,
		AuditRetention:   180,
		ReportInterval:   5,
		XrayVersion:      "26.11.9",
		HysteriaVersion:  "2.14.0",
		RealmVersion:     "2.9.6",
		MitaVersion:      "3.40.0",
		SnellVersion:     "5.0.1",
		SingBoxVersion:   "1.14.4",
		Mirror:           true,
		StatusPage:       "off",
		StatusPublic:     true,
		StatusOverview:   true,
		StatusEvents:     true,
		StatusCharts:     slices.Clone(chartKinds),
		DefaultTone:      "romance",
		DefaultLang:      "en",
		AgentAutoUpgrade: true,
		CoreAutoUpgrade:  true,
		LogoMark:         "rose",
		LogoAnimation:    "assemble",
		AgentPort:        50000,
		AgentTransport:   "ws",
		QuotaMode:        "strict",
		QuotaGraceMin:    10,
		QuotaGraceGB:     5,
	}
}

func (s *Settings) normalize() {
	d := defaultSettings()
	s.SiteTitle = cleanName(s.SiteTitle, 64)
	if s.SiteTitle == "" {
		s.SiteTitle = d.SiteTitle
	}
	if s.AgentPort < 1024 || s.AgentPort > 65534 {
		s.AgentPort = d.AgentPort
	}
	s.AutoRelay = max(s.AutoRelay, 0)
	if s.AgentTransport != "http" {
		s.AgentTransport = d.AgentTransport
	}
	if !slices.Contains(siteTones, s.DefaultTone) && s.DefaultTone != "auto" {
		s.DefaultTone = d.DefaultTone
	}
	if !slices.Contains(siteLangs, s.DefaultLang) && s.DefaultLang != "auto" {
		s.DefaultLang = d.DefaultLang
	}
	if !slices.Contains(logoMarks, s.LogoMark) {
		s.LogoMark = d.LogoMark
	}
	if !slices.Contains(logoAnimations, s.LogoAnimation) {
		s.LogoAnimation = d.LogoAnimation
	}
	if s.QuotaMode != "loose" {
		s.QuotaMode = d.QuotaMode
	}
	if s.QuotaGraceMin < 1 {
		s.QuotaGraceMin = d.QuotaGraceMin
	}
	s.QuotaGraceMin = min(s.QuotaGraceMin, 1440)
	if s.QuotaGraceGB < 1 {
		s.QuotaGraceGB = d.QuotaGraceGB
	}
	s.QuotaGraceGB = min(s.QuotaGraceGB, 1000)
	s.PublicURL = strings.TrimRight(strings.TrimSpace(s.PublicURL), "/")
	s.SubURL = strings.TrimRight(strings.TrimSpace(s.SubURL), "/")
	if _, err := time.LoadLocation(s.Timezone); err != nil || s.Timezone == "" {
		s.Timezone = d.Timezone
	}
	if s.LogRetention < 1 {
		s.LogRetention = d.LogRetention
	}
	if s.LogRetention > 400 {
		s.LogRetention = 400
	}
	if s.NetRetention < 1 {
		s.NetRetention = d.NetRetention
	}
	s.NetRetention = min(s.NetRetention, 400)
	if s.NetFlows < 100 {
		s.NetFlows = d.NetFlows
	}
	s.NetFlows = min(s.NetFlows, proto.NetMaxFlows)
	if s.AuditRetention < 7 {
		s.AuditRetention = d.AuditRetention
	}
	s.AuditRetention = min(s.AuditRetention, 1000)
	s.ReportInterval = reportInterval(s.ReportInterval)
	if s.XrayVersion == "" {
		s.XrayVersion = d.XrayVersion
	}
	if s.RealmVersion == "" {
		s.RealmVersion = d.RealmVersion
	}
	if s.MitaVersion == "" {
		s.MitaVersion = d.MitaVersion
	}
	if s.SingBoxVersion == "" {
		s.SingBoxVersion = d.SingBoxVersion
	}
	if !slices.Contains(snellVersions(), s.SnellVersion) {
		s.SnellVersion = d.SnellVersion
	}
	if s.HysteriaVersion == "" {
		s.HysteriaVersion = d.HysteriaVersion
	}
	s.HysteriaVersion = strings.TrimPrefix(strings.TrimPrefix(s.HysteriaVersion, "app/"), "v")
	if s.StatusPage != "home" && s.StatusPage != "page" {
		s.StatusPage = "off"
	}
	s.StatusAbout = cleanNote(s.StatusAbout, 200)
	if s.StatusCharts == nil {
		s.StatusCharts = d.StatusCharts
	} else {
		charts := []string{}
		for _, c := range s.StatusCharts {
			if slices.Contains(chartKinds, c) && !slices.Contains(charts, c) {
				charts = append(charts, c)
			}
		}
		s.StatusCharts = charts
	}
	s.StatusDomain = strings.ToLower(strings.TrimSpace(s.StatusDomain))
	s.XrayVersion = strings.TrimPrefix(s.XrayVersion, "v")
	s.RealmVersion = strings.TrimPrefix(s.RealmVersion, "v")
	// a saved version older than the last release with a security fix is raised to today's: servers
	// still upgrade only on a click (or at night, with automatic core upgrades on)
	for _, f := range []struct {
		v          *string
		safe, ours string
	}{
		{&s.XrayVersion, xraySafe, d.XrayVersion},
		{&s.MitaVersion, mitaSafe, d.MitaVersion},
	} {
		if update.Newer(f.safe, *f.v) {
			*f.v = f.ours
		}
	}
}

// The oldest core releases without known security holes: Xray 26.10.21 dropped root certificates
// whose keys were broken and 26.10.31 turned MPTCP off (a Linux kernel hole made it a way in);
// mieru 3.40.0 closed a way around its private-address check.
const (
	xraySafe = "26.10.31"
	mitaSafe = "3.40.0"
)

// ---------------------------------------------------------------- accounts

type Account struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	Role         string `json:"role"`
	PasswordHash string `json:"-"`
	TOTPSecret   string `json:"-"`
	TOTPLast     int64  `json:"-"` // last accepted TOTP time step; a code is never accepted twice
	TOTP         bool   `json:"totp"`
	Enabled      bool   `json:"enabled"`
	MaxServers   int    `json:"max_servers"`
	MaxSubs      int    `json:"max_subs"`
	Note         string `json:"note"`
	CreatedAt    int64  `json:"created_at"`
	LastLoginAt  int64  `json:"last_login_at"`
	LastLoginIP  string `json:"last_login_ip"`
}

func (a *Account) IsOwner() bool { return a.Role == "owner" }

// ShownName is the server's name outside the panel: on the status page and the users' pages.
func (s *Server) ShownName() string {
	if s.PublicName != "" {
		return s.PublicName
	}
	return s.Name
}

const accountCols = `id, username, display_name, role, password_hash, totp_secret, totp_last, enabled, max_servers,
max_subs, note, created_at, last_login_at, last_login_ip`

func scanAccount(r interface{ Scan(...any) error }) (*Account, error) {
	a := &Account{}
	err := r.Scan(&a.ID, &a.Username, &a.DisplayName, &a.Role, &a.PasswordHash, &a.TOTPSecret, &a.TOTPLast, &a.Enabled,
		&a.MaxServers, &a.MaxSubs, &a.Note, &a.CreatedAt, &a.LastLoginAt, &a.LastLoginIP)
	if err != nil {
		return nil, err
	}
	a.TOTP = a.TOTPSecret != ""
	return a, nil
}

// ---------------------------------------------------------------- servers

type Server struct {
	ID              int64             `json:"id"`
	AccountID       int64             `json:"account_id"`
	Name            string            `json:"name"`
	Secret          string            `json:"-"`
	PassSecret      string            `json:"-"` // what proxy-pass credentials come from (see migration 12)
	Address         string            `json:"address"`
	Note            string            `json:"note"`
	Sort            int               `json:"sort"`
	CreatedAt       int64             `json:"created_at"`
	DeletedAt       int64             `json:"-"`
	InstanceID      string            `json:"-"`
	LastSeq         int64             `json:"-"`
	AgentVersion    string            `json:"agent_version"`
	Hostname        string            `json:"hostname"`
	OS              string            `json:"os"`
	Kernel          string            `json:"kernel"`
	Virt            string            `json:"virt" doc:"What it runs in, as its agent sees it: kvm, xen, vmware, hyper-v, openvz, lxc, docker ...; none = no hypervisor shows; empty = unknown"`
	Arch            string            `json:"arch"`
	CPUModel        string            `json:"cpu_model"`
	CPUCores        int               `json:"cpu_cores"`
	MemTotal        int64             `json:"mem_total"`
	DiskTotal       int64             `json:"disk_total"`
	IPv4            string            `json:"ipv4"`
	IPv6            string            `json:"ipv6"`
	Country         string            `json:"country"`
	City            string            `json:"city"`
	Lat             *float64          `json:"lat"`
	Lon             *float64          `json:"lon"`
	Caps            string            `json:"-"`
	BootTime        int64             `json:"boot_time"`
	AgentStartedAt  int64             `json:"agent_started_at"`
	FirstSeenAt     int64             `json:"first_seen_at"`
	LastSeenAt      int64             `json:"last_seen_at"`
	Online          bool              `json:"online"`
	StatusChangedAt int64             `json:"status_changed_at"`
	AppliedRev      string            `json:"applied_rev"`
	ApplyErrors     string            `json:"apply_errors"`
	PendingRestart  string            `json:"pending_restart"`
	XrayVersion     string            `json:"xray_version"`
	BwLimit         int64             `json:"bw_limit"`
	BwMode          string            `json:"bw_mode"`
	BwResetDay      int               `json:"bw_reset_day"`
	BwOffset        int64             `json:"bw_offset"`
	CycleRX         int64             `json:"cycle_rx"`
	CycleTX         int64             `json:"cycle_tx"`
	CycleStart      int64             `json:"cycle_start"`
	Price           float64           `json:"price"`
	Currency        string            `json:"currency"`
	BillingCycle    string            `json:"billing_cycle"`
	ExpiresOn       string            `json:"expires_on"`
	CountryMode     string            `json:"country_mode" doc:"'' = follows the global country rule, off = none, block or allow = its own"`
	CountryList     string            `json:"-"`
	Countries       []string          `json:"countries" doc:"Its own country rule's countries"`
	PublicName      string            `json:"public_name" doc:"The name users see - on the status page, their own page and in their apps; empty = the server's name"`
	StatusHidden    bool              `json:"status_hidden" doc:"Left off the status page"`
	LocManual       bool              `json:"loc_manual" doc:"The location was set by hand (not from the IP database)"`
	PublicPorts     string            `json:"public_ports" doc:"Ports the server's provider forwards to it (NAT servers, LXC and Incus containers), e.g. '20000-20019, 40001-40010:10001-10010'; empty = every port"`
	IPVersion       string            `json:"ip_version" doc:"'' = IPv4 and IPv6, ipv4 = IPv4 only, ipv6 = IPv6 only: how protocols reach sites, which address links use, and whether WireGuard may route IPv6"`
	Addrs           []string          `json:"addrs" doc:"The addresses on the server's own interfaces, as the agent reports them: what a protocol can be bound to"`
	XrayCode        string            `json:"xray_code" doc:"Your own Xray configuration (JSON, comments allowed), merged on top of what the panel generates: outbounds (added, or replacing one with the same tag), routing.rules (before the panel's), inbounds by tag (merged into that protocol, or added as your own) and other sections (dns, ...). Only the syntax is checked; Xray decides the rest"`
	PanelRelay      int64             `json:"panel_relay" doc:"The server whose agent this server's agent reaches the panel through (a relay, for a server with a poor route to the panel); 0 = directly"`
	RelayPort       int               `json:"relay_port" doc:"The TCP port this server listens on for the servers it relays to the panel (0 = none picked yet); a firewall in front of it must let that port in"`
	DDNS            bool              `json:"ddns" doc:"Its address is a name of its own that the panel follows (set by the panel when the name resolves to the addresses the agent reports, not a CDN): the panel checks it again after every change and says when it points elsewhere. A server set by IP address, or none, follows its agent's report by itself"`
	DDNSCloudflare  bool              `json:"ddns_cloudflare" doc:"With ddns: the panel keeps the name's A and AAAA records in Cloudflare pointing at the addresses the agent reports (DNS only, a short TTL), and removes the name's A or AAAA record when the server has no address of that kind. Other names are never touched. Needs the Cloudflare token (Settings)"`
	Guest           bool              `json:"guest" doc:"Another panel shares this server with you: your protocols, users and forwards run there, but its console, the agent's and the cores' upgrades, its country rule and relaying stay with its owner's panel (sharing.go)"`
	AddrPublic      map[string]string `json:"addr_public" doc:"For each private address in addrs, the public address its traffic leaves with - a cloud's elastic or floating IP in front of it - as the agent found by asking from that address (1.4 and later). A protocol bound to such an address is reached at its public one"`
	Guard           *GuardSettings    `json:"guard" doc:"The server's security mode (null: off). A server added to the panel starts with what is chosen for new servers (GET /api/security/new-servers) - see PUT /api/servers/{id}/guard"`
	WatchOff        []string          `json:"watch_off" doc:"What the server's health check does not tell of (empty: it tells of everything): ssh_logins, ssh_guessing, ssh_settings, ssh_keys, accounts, miners, hidden, shells, cpu, system_programs, own_programs, startup, cron, services, modules, logs, ports, traffic, load, disk or updates"`
	SetupScript     string            `json:"setup_script" doc:"A script the agent runs on the server after the cores are in place, to ready the environment (as root; 1.4). Set it with PUT /api/servers/{id}/setup"`
	SetupShell      string            `json:"setup_shell" doc:"The setup script's interpreter: /bin/sh (default) or /bin/bash"`
	SetupVersion    int64             `json:"setup_version" doc:"Changes each time the script is saved; the agent runs each version once"`
	Allowlist       *ServerAllow      `json:"allowlist" doc:"Whether the IP allowlist is on for this server and what it adds - its own entries and ports open to everyone (null: off, nothing added) - see PUT /api/servers/{id}/allowlist"`
	Policy          *ServerPolicy     `json:"port_policy" doc:"The server's port policy: whether it is on and the ports the supervisor approved (null: off, none approved) - see GET /api/servers/{id}/policy"`

	ports     portMap // PublicPorts, parsed
	addrList  string  // Addrs as stored
	addrPub   string  // AddrPublic as stored
	guardRaw  string  // Guard as stored
	allowRaw  string  // Allowlist as stored
	policyRaw string  // Policy as stored
	watchRaw  string  // WatchOff as stored
}

// GuardSettings is a server's security mode: what its agent does by itself once the supervisor turned
// it on (guard.go).
type GuardSettings struct {
	SSHBan     bool     `json:"ssh_ban" doc:"Block, for a while, addresses that keep failing to sign in over SSH (as fail2ban does): 5 failures in 10 minutes, an hour - a day after 3 blocks in a day. Never a private address, one that signed in over SSH lately, or a trusted one"`
	KeysOnly   bool     `json:"keys_only" doc:"SSH takes keys only - no passwords - once an account that may sign in has a key (the agent checks first: nobody is locked out)"`
	StopMiners bool     `json:"stop_miners" doc:"Stop a known crypto-miner once the health check sees it at work (using the processor, or connected to a mining pool), its program into quarantine; never one marked expected"`
	Harden     bool     `json:"harden" doc:"Keep the kernel's settings on the safe side, live; what they were comes back when this is turned off (agent 1.7.5)"`
	Updates    bool     `json:"updates" doc:"Have Debian's or Ubuntu's unattended-upgrades install security updates every day; the server is never restarted by it (agent 1.7.5)"`
	Trusted    []string `json:"trusted" doc:"Addresses never blocked: the panel's own and the one the supervisor turned it on from"`
	At         int64    `json:"at" doc:"When it was turned on or last changed"`
	By         string   `json:"by" doc:"Who did; empty for what a new server starts with"`
}

const serverCols = `id, account_id, name, secret, address, note, sort, created_at, deleted_at, instance_id, last_seq,
agent_version, hostname, os, kernel, arch, cpu_model, cpu_cores, mem_total, disk_total, ipv4, ipv6, country, city,
lat, lon, caps, boot_time, agent_started_at, first_seen_at, last_seen_at, online, status_changed_at, applied_rev,
apply_errors, pending_restart, xray_version, bw_limit, bw_mode, bw_reset_day, bw_offset, cycle_rx, cycle_tx,
cycle_start, price, currency, billing_cycle, expires_on, country_mode, country_list, public_name, status_hidden, loc_manual, public_ports, ip_version, addrs, xray_code,
pass_secret, panel_relay, relay_port, ddns, ddns_cloudflare, guest, virt, addr_public, guard, setup_script, setup_shell, setup_version, allowlist, port_policy, watch_off`

func scanServer(r interface{ Scan(...any) error }) (*Server, error) {
	s := &Server{}
	var lat, lon sql.NullFloat64
	err := r.Scan(&s.ID, &s.AccountID, &s.Name, &s.Secret, &s.Address, &s.Note, &s.Sort, &s.CreatedAt, &s.DeletedAt,
		&s.InstanceID, &s.LastSeq, &s.AgentVersion, &s.Hostname, &s.OS, &s.Kernel, &s.Arch, &s.CPUModel, &s.CPUCores,
		&s.MemTotal, &s.DiskTotal, &s.IPv4, &s.IPv6, &s.Country, &s.City, &lat, &lon, &s.Caps, &s.BootTime,
		&s.AgentStartedAt, &s.FirstSeenAt, &s.LastSeenAt, &s.Online, &s.StatusChangedAt, &s.AppliedRev,
		&s.ApplyErrors, &s.PendingRestart, &s.XrayVersion, &s.BwLimit, &s.BwMode, &s.BwResetDay, &s.BwOffset,
		&s.CycleRX, &s.CycleTX, &s.CycleStart, &s.Price, &s.Currency, &s.BillingCycle, &s.ExpiresOn, &s.CountryMode,
		&s.CountryList, &s.PublicName, &s.StatusHidden, &s.LocManual, &s.PublicPorts, &s.IPVersion, &s.addrList,
		&s.XrayCode, &s.PassSecret, &s.PanelRelay, &s.RelayPort, &s.DDNS, &s.DDNSCloudflare, &s.Guest, &s.Virt, &s.addrPub, &s.guardRaw,
		&s.SetupScript, &s.SetupShell, &s.SetupVersion, &s.allowRaw, &s.policyRaw, &s.watchRaw)
	if err != nil {
		return nil, err
	}
	s.ports, _ = parsePortMap(s.PublicPorts) // stored as parsePortMap wrote it
	_ = json.Unmarshal([]byte(s.addrList), &s.Addrs)
	if s.Addrs == nil {
		s.Addrs = []string{}
	}
	_ = json.Unmarshal([]byte(s.addrPub), &s.AddrPublic)
	if s.AddrPublic == nil {
		s.AddrPublic = map[string]string{}
	}
	if s.allowRaw != "" {
		var al ServerAllow
		if json.Unmarshal([]byte(s.allowRaw), &al) == nil {
			s.Allowlist = &al
		}
	}
	if s.policyRaw != "" {
		var pol ServerPolicy
		if json.Unmarshal([]byte(s.policyRaw), &pol) == nil {
			s.Policy = &pol
		}
	}
	s.WatchOff = cleanWatches(strings.Split(s.watchRaw, ","))
	if s.guardRaw != "" {
		var g GuardSettings
		if json.Unmarshal([]byte(s.guardRaw), &g) == nil {
			s.Guard = &g
		}
	}
	_ = json.Unmarshal([]byte(s.CountryList), &s.Countries)
	if s.Countries == nil {
		s.Countries = []string{}
	}
	if lat.Valid && lon.Valid {
		s.Lat, s.Lon = &lat.Float64, &lon.Float64
	}
	return s, nil
}

// addrIP is the server's address when it was set by hand to a public IP address, or "". (A private
// one - a test VM, a LAN - is in no IP database: the agent's public IP places such a server.)
func (s *Server) addrIP() string {
	if a, err := netip.ParseAddr(s.Address); err == nil && publicAddr(a.Unmap()) {
		return a.Unmap().String()
	}
	return ""
}

// Host is the address clients connect to: the one set by hand, else the public IP the agent
// reports - IPv4 first, or IPv6 first on a server set to IPv6 only (and never the other kind on a
// server set to one).
func (s *Server) Host() string {
	if s.Address != "" {
		return s.Address
	}
	switch s.IPVersion {
	case "ipv4":
		return s.IPv4
	case "ipv6":
		return s.IPv6
	}
	if s.IPv4 != "" {
		return s.IPv4
	}
	return s.IPv6
}

// caps is what the server's agent says it supports (nothing before it first connects).
func (s *Server) caps() proto.Caps {
	var c proto.Caps
	_ = json.Unmarshal([]byte(s.Caps), &c)
	return c
}

// agent06 says whether the server's agent takes what came with 0.6 - a protocol's own address,
// Hysteria2's own settings and IP version, shared certificates - or has not connected yet (it then
// installs the panel's version). Older agents leave those out without a word.
func (s *Server) agent06() bool { return s.FirstSeenAt == 0 || s.caps().Certs }

// needAgent06 refuses something an older agent would leave out.
func needAgent06(what string) error {
	return errStatus(http.StatusBadRequest, what+" needs agent 0.6 or later on this server - upgrade its agent first (More actions › Upgrade agent)")
}

// v6 says whether the server uses IPv6 at all: not when set to IPv4 only, nor when its kernel has
// IPv6 turned off.
func (s *Server) v6() bool { return s.IPVersion != "ipv4" && !s.caps().NoIPv6 }

// v4 says whether the server uses IPv4.
func (s *Server) v4() bool { return s.IPVersion != "ipv6" }

// BwUsed applies the server's counting mode to its cycle counters.
func (s *Server) BwUsed() int64 {
	var v int64
	switch s.BwMode {
	case "up":
		v = s.CycleTX
	case "down":
		v = s.CycleRX
	case "max":
		v = max(s.CycleTX, s.CycleRX)
	default:
		v = s.CycleTX + s.CycleRX
	}
	return v + s.BwOffset
}

// ---------------------------------------------------------------- nodes

type Node struct {
	ID          int64           `json:"id"`
	ServerID    int64           `json:"server_id"`
	Kind        string          `json:"kind"`
	Name        string          `json:"name"`
	Port        int             `json:"port"`
	Enabled     bool            `json:"enabled"`
	Settings    json.RawMessage `json:"settings"`
	Host        string          `json:"host"`
	PassNode    int64           `json:"pass_node"`
	PassExt     int64           `json:"pass_ext" doc:"Proxy pass through an external node (its id); 0 = none. A protocol passes through a protocol (pass_node) or an external node, not both"`
	PassOnly    bool            `json:"pass_only" doc:"Serves only proxy passes from other servers: users cannot connect to it directly and it is left out of their links"`
	BindIP      string          `json:"bind_ip" doc:"The server address this protocol has to itself: it listens there, its traffic leaves from there and links use it (a public one). Empty = all of the server's addresses"`
	Blocked     []string        `json:"blocked_sites" doc:"Sites this protocol does not reach, each with its subdomains (anthropic.com, google.com). Not for Snell and WireGuard, which cannot tell sites apart"`
	Code        string          `json:"code" doc:"The protocol's own settings, merged on top of what the panel generates: JSON for Xray protocols (inbound fields, outbounds, rules for its traffic), YAML for Hysteria2. Only the syntax is checked"`
	PassIP      string          `json:"pass_ip" doc:"Which IP version its proxy pass reaches the next server with: '' = as the servers allow, prefer-v4, prefer-v6 (the other when there is none), v4, v6 (that one only)"`
	OutIP       string          `json:"out_ip" doc:"Which IP version its traffic reaches sites with (and so what arrives here through a proxy pass): '' = as the server does, prefer-v4, prefer-v6, v4, v6. Xray protocols only"`
	PassBackups []int64         `json:"pass_backups" doc:"The backup exits of its proxy pass, first choice first (protocol ids; -1 = leave directly from this server, last only): while the main line does not answer, traffic takes the first backup that does, and goes back when the main one answers again. Xray checks every line each minute"`
	OutAddr     string          `json:"out_addr" doc:"The server address its traffic leaves for sites from (one of the server's addrs; '' = as the server does), for a server with several. Xray protocols only"`
	Sort        int             `json:"sort"`
	CreatedAt   int64           `json:"created_at"`
	UpdatedAt   int64           `json:"updated_at"`
}

const nodeCols = `id, server_id, kind, name, port, enabled, settings, host, pass_node, pass_only, bind_ip, code, sort,
created_at, updated_at, pass_ext, blocked_sites, pass_ip, out_ip, pass_backups, out_addr`

func scanNode(r interface{ Scan(...any) error }) (*Node, error) {
	n := &Node{}
	var settings, blocked, backups string
	err := r.Scan(&n.ID, &n.ServerID, &n.Kind, &n.Name, &n.Port, &n.Enabled, &settings, &n.Host, &n.PassNode, &n.PassOnly,
		&n.BindIP, &n.Code, &n.Sort, &n.CreatedAt, &n.UpdatedAt, &n.PassExt, &blocked, &n.PassIP, &n.OutIP, &backups, &n.OutAddr)
	if err != nil {
		return nil, err
	}
	n.Settings = json.RawMessage(settings)
	_ = json.Unmarshal([]byte(backups), &n.PassBackups)
	if n.PassBackups == nil {
		n.PassBackups = []int64{}
	}
	n.Blocked = []string{}
	_ = json.Unmarshal([]byte(blocked), &n.Blocked)
	return n, nil
}

// ---------------------------------------------------------------- forwards

type Forward struct {
	ID            int64    `json:"id"`
	ServerID      int64    `json:"server_id"`
	Name          string   `json:"name"`
	ListenPort    int      `json:"listen_port"`
	Network       string   `json:"network"`
	Target        string   `json:"target"`
	Engine        string   `json:"engine"`
	ProxyProtocol bool     `json:"proxy_protocol"`
	Enabled       bool     `json:"enabled"`
	UpTotal       int64    `json:"up_total"`
	DownTotal     int64    `json:"down_total"`
	CreatedAt     int64    `json:"created_at"`
	UpdatedAt     int64    `json:"updated_at"`
	PublicPort    int      `json:"public_port,omitempty" doc:"The port devices connect to, when the server's provider forwards the listen port under another number"`
	TargetNow     string   `json:"target_now,omitempty" doc:"Where the kernel forwards now when target names one of your servers: that server's address as its agent reports it"`
	GrantID       int64    `json:"grant_id" doc:"The user's port forwarding authorization this rule belongs to; 0 = your own forward"`
	Sources       []string `json:"sources" doc:"A user's rule: the addresses and networks that may connect ([] = everyone)"`
	Locked        bool     `json:"locked" doc:"A user's rule you turned off: only you can turn it on again"`
	Owner         string   `json:"owner,omitempty" doc:"A user's rule: the user's name"`
}

const forwardCols = `id, server_id, name, listen_port, network, target, engine, proxy_protocol, enabled, up_total,
down_total, created_at, updated_at, grant_id, sources, locked`

func scanForward(r interface{ Scan(...any) error }) (*Forward, error) {
	f := &Forward{}
	var sources string
	err := r.Scan(&f.ID, &f.ServerID, &f.Name, &f.ListenPort, &f.Network, &f.Target, &f.Engine, &f.ProxyProtocol,
		&f.Enabled, &f.UpTotal, &f.DownTotal, &f.CreatedAt, &f.UpdatedAt, &f.GrantID, &sources, &f.Locked)
	f.Sources = []string{}
	_ = json.Unmarshal([]byte(sources), &f.Sources)
	return f, err
}

// ---------------------------------------------------------------- subscriptions

// Sub is a user: a subscription link with its limits, and optionally a sign-in so the user can see
// their own usage.
type Sub struct {
	ID           int64  `json:"id"`
	AccountID    int64  `json:"-"`
	Name         string `json:"name"`
	Note         string `json:"note"`
	Login        string `json:"username" doc:"Sign-in name for the user's own page; empty = no sign-in"`
	PasswordHash string `json:"-"`
	CanSignIn    bool   `json:"can_sign_in" doc:"A username and password are set"`
	LastLoginAt  int64  `json:"last_login_at"`
	LastLoginIP  string `json:"last_login_ip"`
	Token        string `json:"token"`
	UUID         string `json:"-"`
	Secret       string `json:"-"`
	Paused       bool   `json:"paused"`
	PausedAt     int64  `json:"paused_at"`
	Quota        int64  `json:"quota"`
	ResetDay     int    `json:"reset_day"`
	ExpiresAt    int64  `json:"expires_at"`
	IPLimit      int    `json:"ip_limit"`
	Scope        Scope  `json:"scope"`
	CycleUp      int64  `json:"cycle_up"`
	CycleDown    int64  `json:"cycle_down"`
	CycleStart   int64  `json:"cycle_start"`
	TotalUp      int64  `json:"total_up"`
	TotalDown    int64  `json:"total_down"`
	LastOnlineAt int64  `json:"last_online_at"`
	LastFetchAt  int64  `json:"last_fetch_at"`
	LastFetchIP  string `json:"last_fetch_ip"`
	LastFetchUA  string `json:"last_fetch_ua"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	CountMode    string `json:"count_mode" doc:"What counts toward the quota: both (upload and download), down (download only), up (upload only), max (whichever is larger)"`
	StartsAt     int64  `json:"starts_at" doc:"When the user's period started (Unix seconds): resets every reset_every days count from it; 0 = when the user was created"`
	ResetEvery   int    `json:"reset_every" doc:"Usage resets every this many days, counted from starts_at; 0 = on reset_day each month (or never when that is 0 too)"`
	SpeedLimit   int    `json:"speed_limit" doc:"The most the user's devices get together on each server, in Mbps (1000 = 1 Gbps); 0 = no limit"`
	DeviceMode   string `json:"device_mode" doc:"Devices over ip_limit: '' = an alert only; refuse = devices beyond the limit are turned away until one goes offline"`
	PlanID       int64  `json:"plan_id" doc:"The preset plan last applied (0 = none). The user keeps their own values: changing the plan later changes nobody"`
	// limits per protocol (nodequota.go)
	NodeQuotas    NodeQuotas `json:"node_quotas" doc:"Limits per protocol: protocol id -> bytes per cycle, counted like the quota"`
	NodeQuotaMode string     `json:"node_quota_mode" doc:"When a protocol's limit is used up: '' = an alert only; stop = that protocol stops serving the user until the cycle starts over"`
	OutAt         int64      `json:"out_at" doc:"When the user's data ran out (Unix seconds); 0 = it has not"`
	SiteBlock     SiteBlock  `json:"site_block" doc:"Sites this user alone does not reach, on the protocols chosen"`
	RegIPs        int        `json:"reg_ips" doc:"How many addresses the user may register for the servers that let in registered addresses only (1-30, 3 by default): when all are taken, the one seen longest ago makes way"`
	RegKey        string     `json:"-"`
	SelfIPLimit   int        `json:"self_ip_limit" doc:"The most devices (addresses) the user themself lets use their account at once, set on their own page; devices beyond it are turned away like a device limit in refuse mode, for this user alone (0 = none of their own)"`
}

// start is when the user's period started: starts_at, or their creation.
func (s *Sub) start() int64 {
	if s.StartsAt > 0 {
		return s.StartsAt
	}
	return s.CreatedAt
}

// Scope says what a subscription can connect to: whole servers (with the protocols added to them
// later) and single protocols. Both empty means everything on all of the account's servers,
// including ones added later - unless None says nothing at all: what is left when every server and
// protocol a user had was removed.
type Scope struct {
	Servers []int64 `json:"servers,omitempty"`
	Nodes   []int64 `json:"protocols,omitempty"`
	None    bool    `json:"none,omitempty"`
}

// All says whether the scope is everything.
func (sc Scope) All() bool { return !sc.None && len(sc.Servers) == 0 && len(sc.Nodes) == 0 }

// HasNode says whether the subscription can use one protocol.
func (sc Scope) HasNode(serverID, nodeID int64) bool {
	return sc.All() || slices.Contains(sc.Servers, serverID) || slices.Contains(sc.Nodes, nodeID)
}

// HasServer says whether the subscription can use any of a server's protocols (nodes).
func (sc Scope) HasServer(serverID int64, nodes []*Node) bool {
	if sc.All() || slices.Contains(sc.Servers, serverID) {
		return true
	}
	for _, n := range nodes {
		if slices.Contains(sc.Nodes, n.ID) {
			return true
		}
	}
	return false
}

func (sc Scope) String() string {
	if sc.All() {
		return ""
	}
	b, _ := json.Marshal(sc)
	return string(b)
}

// usersOf are the subscriptions that may connect to a protocol: those whose scope has it, and none
// for a protocol that serves only proxy passes.
func usersOf(subs []*Sub, n *Node) []*Sub {
	if n.PassOnly {
		return nil
	}
	out := make([]*Sub, 0, len(subs))
	for _, s := range subs {
		if s.Scope.HasNode(n.ServerID, n.ID) {
			out = append(out, s)
		}
	}
	return out
}

const subCols = `id, account_id, name, note, token, uuid, secret, paused, paused_at, quota, reset_day, expires_at,
ip_limit, scope, cycle_up, cycle_down, cycle_start, total_up, total_down, last_online_at, last_fetch_at,
last_fetch_ip, last_fetch_ua, created_at, updated_at, login, password_hash, last_login_at, last_login_ip,
count_mode, starts_at, reset_every, speed_limit, device_mode, plan_id, node_quotas, node_quota_mode, out_at, site_block, self_ip_limit, reg_ips, reg_key`

func scanSub(r interface{ Scan(...any) error }) (*Sub, error) {
	s := &Sub{}
	var scope, nq, block string
	err := r.Scan(&s.ID, &s.AccountID, &s.Name, &s.Note, &s.Token, &s.UUID, &s.Secret, &s.Paused, &s.PausedAt,
		&s.Quota, &s.ResetDay, &s.ExpiresAt, &s.IPLimit, &scope, &s.CycleUp, &s.CycleDown,
		&s.CycleStart, &s.TotalUp, &s.TotalDown, &s.LastOnlineAt, &s.LastFetchAt, &s.LastFetchIP, &s.LastFetchUA,
		&s.CreatedAt, &s.UpdatedAt, &s.Login, &s.PasswordHash, &s.LastLoginAt, &s.LastLoginIP,
		&s.CountMode, &s.StartsAt, &s.ResetEvery, &s.SpeedLimit, &s.DeviceMode, &s.PlanID, &nq, &s.NodeQuotaMode, &s.OutAt, &block, &s.SelfIPLimit, &s.RegIPs, &s.RegKey)
	if err != nil {
		return nil, err
	}
	s.NodeQuotas = parseNodeQuotas(nq)
	s.SiteBlock = parseSiteBlock(block)
	s.CanSignIn = s.Login != "" && s.PasswordHash != ""
	if scope != "" {
		_ = json.Unmarshal([]byte(scope), &s.Scope)
	}
	return s, nil
}

// Used is what counts toward the quota this cycle, as the user's count mode says.
func (s *Sub) Used() int64 { return countedUsage(s.CountMode, s.CycleUp, s.CycleDown) }

// countedUsage is what of up and down counts in a count mode.
func countedUsage(mode string, up, down int64) int64 {
	switch mode {
	case "down":
		return down
	case "up":
		return up
	case "max":
		return max(up, down)
	}
	return up + down
}

// fastReports are the report intervals under 5 seconds the panel offers: a view that keeps up with
// the servers, paid for with more work on them and here.
var fastReports = []float64{0.5, 1, 2, 3}

// reportInterval keeps a report interval to what agents can do: one of fastReports, or whole seconds
// from 5 to 120. Anything else goes to the nearest of those.
func reportInterval(v float64) float64 {
	switch {
	case math.IsNaN(v) || v <= 0:
		return 5
	case v >= 5:
		return min(math.Round(v), 120)
	case v > 4:
		return 5
	}
	best := fastReports[0]
	for _, f := range fastReports {
		if math.Abs(f-v) < math.Abs(best-v) {
			best = f
		}
	}
	return best
}
