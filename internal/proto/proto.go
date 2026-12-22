// Package proto is the contract between the panel and its agents.
//
// The panel computes one State per server: everything that server should be running. The agent
// long-polls for it, applies only what changed (users and inbounds go through the Xray API, so a
// change never restarts a core) and sends Reports back: system metrics, traffic, the IPs that
// connected and where their traffic went.
package proto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Version of this contract. A state carries the contract it needs; an agent that speaks an older
// one keeps its current configuration and only accepts the upgrade action, so it can never apply a
// state it only half understands.
const Version = 4

// ---------------------------------------------------------------- desired state (panel -> agent)

type State struct {
	Contract     int           `json:"contract"`
	Rev          string        `json:"rev"`
	ServerID     int64         `json:"server_id"`
	Decommission bool          `json:"decommission,omitempty"` // the server was deleted: remove everything we manage
	Agent        AgentSettings `json:"agent"`
	Cores        Cores         `json:"cores"`
	Xray         *Xray         `json:"xray,omitempty"`
	Hysteria     []HyNode      `json:"hysteria,omitempty"`
	WireGuard    []WGInterface `json:"wireguard,omitempty"`
	Forwards     []Forward     `json:"forwards,omitempty"`
	BlockedIPs   []string      `json:"blocked_ips,omitempty"` // dropped by nftables before reaching any service
	Certs        []SharedCert  `json:"certs,omitempty"`       // shared certificates the inbounds refer to
	Geo          *GeoRule      `json:"geo,omitempty"`         // who may connect, by country
	Actions      []Action      `json:"actions,omitempty"`
	// PanelVia: this server's agent reaches the panel through another server the operator chose -
	// its addresses, "ip:port", best first. Empty = directly. Relay: this server passes other servers'
	// agents through to the panel. Both need agents 1.0 or later (Caps.Relay); older ones ignore them.
	PanelVia []string `json:"panel_via,omitempty"`
	Relay    *Relay   `json:"relay,omitempty"`
	// Speed: users whose devices together get at most Mbps on this server, each way - the agent
	// limits the traffic to and from the addresses they are connected from (Caps.Limits).
	Speed []SpeedLimit `json:"speed,omitempty"`
	// Refuse: devices (addresses) of users who are over their device limit, turned away until one
	// of their allowed devices goes offline - Hysteria2 sign-ins from them are refused here (Xray
	// gets a routing rule in its configuration).
	Refuse []Refusal `json:"refuse,omitempty"`
	// Ping: addresses this server measures the way to, at fixed intervals (1.0 and later); the
	// results come back in the batches, so a link that was down loses none of them.
	Ping []PingTarget `json:"ping,omitempty"`
	// Solo: protocols whose server takes one user per process - mieru (mita) and Snell: each user
	// has their own process on their own port, so usage, cuts and limits are exact per user
	// (Caps.Solo, 1.3 and later).
	Solo []SoloNode `json:"solo,omitempty"`
	// Grace: users taken off because their data ran out whose connections already open may stay
	// until Until (the supervisor's loose mode); new ones are refused all the same. Any other user
	// who is taken off a protocol has the connections still open there cut at once (Caps.Cut).
	Grace []Grace `json:"grace,omitempty"`
	// Guard is the server's security mode, which the supervisor turned on with a confirmed click
	// (Caps.Guard; 1.4 and later): nil = off.
	Guard *Guard `json:"guard,omitempty"`
	// WatchOff are the kinds of trouble the supervisor does not want this server's health check to tell
	// of (Watches; Caps.GuardMore): empty = it tells of everything.
	WatchOff []string `json:"watch_off,omitempty"`
	// Setup is a script the supervisor wrote for this server, run once (per version) by the agent
	// after the cores are in place, as root (Caps.Setup; 1.4 and later): nil = none.
	Setup *SetupScript `json:"setup,omitempty"`
	// Allow is the server's IP allowlist, which the supervisor turned on with a confirmed click
	// (Caps.HostAllow; 1.5.5 and later): nil = off.
	Allow *HostAllow `json:"allow,omitempty"`
	// BlockPage: web pages of the protocols' and users' blocked sites are sent to a page saying why,
	// which the supervisor turned on (Caps.BlockPage; 1.7.0): nil = off, they are only blocked.
	BlockPage *BlockPage `json:"block_page,omitempty"`
	// UserAllow: the server's protocols, WireGuard and forwards take new connections only from the
	// addresses its users registered (and the allowlist's and the panel's) - po0's way, turned on by the
	// supervisor for this server (Caps.UserAllow; 1.5.5): nil = off.
	UserAllow *UserAllow `json:"user_allow,omitempty"`
	// Policy is the server's port policy, which the supervisor turned on with a confirmed click
	// (Caps.PortPolicy; 1.6.0): nil = off. While it is on, nothing new reaches this host but what it
	// lets in.
	Policy *PortPolicy `json:"policy,omitempty"`
	// FwdGroups: the users' port forwarding authorizations on this server that limit speed - every
	// Forward with that Group shares the limit, each way (Caps.UserForwards; 1.6.1).
	FwdGroups []FwdGroup `json:"fwd_groups,omitempty"`
}

// FwdGroup is one user's port forwarding authorization on this server: all its rules (Forward.Group)
// together get at most Mbps, each way.
type FwdGroup struct {
	ID   int64 `json:"id"`
	Mbps int   `json:"mbps"`
}

// PortPolicy: new inbound connections to this host - IPv4 and IPv6, every port - are dropped without
// an answer, except to the ports the supervisor approved from what the agent reported (Live.Inventory),
// and only while each is served by the program it was approved for (a port another program took, or one
// whose program stopped, is closed until approved again). Each approved port says who may connect:
// everyone, the users' registered addresses, or only the entries bound to it. Connections already open,
// replies to this host's own, loopback, WireGuard clients inside their tunnel and the ICMP that IPv4 and
// IPv6 need are never refused; the relay port takes the servers it relays. The agent reports what it
// applied (Live.Policy) and keeps the last policy that worked when a new one fails. After a reboot the
// host holds every new connection until the agent has checked its ports again.
type PortPolicy struct {
	Rev     string        `json:"rev"`               // this policy's revision: Live.Policy.Rev once applied
	Ports   []PolicyPort  `json:"ports"`             // the approved ports
	Entries []PolicyEntry `json:"entries,omitempty"` // the supervisor's entries, each with its own addresses
	Users   []string      `json:"users,omitempty"`   // users' registered addresses (ports open to "users")
	// Until: a trial - the agent drops the policy by itself at this Unix time unless the panel sends one
	// without it first (0 = until the supervisor turns it off)
	Until int64 `json:"until,omitempty"`
}

// PolicyPort is one approved port.
type PolicyPort struct {
	Proto   string `json:"proto"`          // tcp | udp
	Port    int    `json:"port"`           // 1-65535
	Service string `json:"service"`        // what the agent reported it as (InvPort.Service)
	Program string `json:"program"`        // the program it must be served by (InvPort.Program)
	Unit    string `json:"unit,omitempty"` // ...in this unit (InvPort.Unit; "" = no unit known: then as UID)
	UID     int    `json:"uid"`
	Access  string `json:"access"` // PolicyOpen | PolicyUsers | PolicyEntries
}

// Who may open connections to an approved port.
const (
	PolicyOpen    = "open"    // everyone
	PolicyUsers   = "users"   // users' registered addresses, and the entries bound to it
	PolicyEntries = "entries" // only the entries bound to it
)

// PolicyEntry is one of the supervisor's entries ("management-ssh"): the addresses its credential last
// reported, and the ports it may reach ("tcp/22").
type PolicyEntry struct {
	ID    int64    `json:"id"`
	Addrs []string `json:"addrs"`
	Ports []string `json:"ports"`
}

// Limits of a PortPolicy: agents use the first ones only.
const (
	PolicyMaxPorts   = 256
	PolicyMaxEntries = 64
	PolicyMaxAddrs   = 8 // per entry
)

// PortKey is how ports are named in a policy: "tcp/22".
func PortKey(protocol string, port int) string { return protocol + "/" + strconv.Itoa(port) }

// UserAllow lists the addresses and networks (an IPv6 user registers their /64) that may open
// connections to the server's services while it lets in registered users only.
type UserAllow struct {
	Addrs []string `json:"addrs"`
}

// UserAllowMax is the most addresses a UserAllow carries; agents use the first ones only.
const UserAllowMax = 20000

// HostAllow keeps the server's own ports - SSH and whatever else runs on it besides Rosélune - closed
// to every address but Addrs. What Rosélune serves (protocols, WireGuard, forwards, the relay port for
// the servers it relays, Let's Encrypt's check while the server keeps certificates) stays open to
// everyone, and so do TCP and UDP (the supervisor's own exceptions). Connections already open stay.
type HostAllow struct {
	Addrs []string `json:"addrs"`         // IP addresses and networks (CIDR) that may connect
	TCP   []int    `json:"tcp,omitempty"` // ports open to everyone besides the services
	UDP   []int    `json:"udp,omitempty"`
	// Until: a trial - the agent drops the allowlist by itself at this Unix time unless the panel
	// sends one without it first (0 = until the supervisor turns it off)
	Until int64 `json:"until,omitempty"`
}

// HostAllowMax is the most addresses a HostAllow carries; agents use the first ones only.
const HostAllowMax = 512

// HostAllowOld is that of agents before 1.7.5.
const HostAllowOld = 64

// SetupScript is a script the agent runs on the server after the cores are prepared, to ready the
// environment the panel needs (install a package, open a firewall, tune the kernel). It runs as
// root, once for each Version (the supervisor's confirmed click changes it); its output is reported
// (Live.Setup). The supervisor turns it off by clearing it.
type SetupScript struct {
	Version int64  `json:"version"`
	Shell   string `json:"shell"`
	Script  string `json:"script"`
}

// Guard is what the server's security mode does by itself. Each part only works once the
// supervisor turned it on, and stops when they turn it off.
type Guard struct {
	// SSHBan blocks, for a while, the addresses that keep failing to sign in over SSH (as fail2ban
	// does): never a private address, one that signed in lately, or one in Trusted
	SSHBan bool `json:"ssh_ban,omitempty"`
	// KeysOnly: SSH takes keys only - no passwords, no empty passwords - while an account that may
	// sign in has a key (the agent checks first and says why not)
	KeysOnly bool `json:"keys_only,omitempty"`
	// StopMiners stops a known crypto-miner the health check sees at work, and moves its program into
	// quarantine when it sits outside the system's folders
	StopMiners bool `json:"stop_miners,omitempty"`
	// Harden keeps the kernel's settings on the safe side (agent/harden; 1.7.5)
	Harden bool `json:"harden,omitempty"`
	// Updates has the system install its security updates by itself (agent/harden; 1.7.5)
	Updates bool `json:"updates,omitempty"`
	// Trusted are addresses never blocked: the panel's, and the supervisor's own
	Trusted []string `json:"trusted,omitempty"`
	// Expected are the keys of the findings the supervisor marked expected: never stopped
	Expected []string `json:"expected,omitempty"`
}

// SoloNode is a protocol of the one-user-per-process kind on this server.
type SoloNode struct {
	NodeID    int64      `json:"node_id"`
	Kind      string     `json:"kind"`                // mieru | snell | anytls
	Transport string     `json:"transport,omitempty"` // mieru: tcp | udp
	Bind      string     `json:"bind,omitempty"`      // the server address it listens on; empty = all
	Users     []SoloUser `json:"users"`
	// Blocked are the sites it does not reach, each with its subdomains (mieru, AnyTLS; Caps.BlockSites)
	Blocked []string `json:"blocked,omitempty"`
	// AnyTLS's certificate (sing-box): its PEMs - a self-signed, an own or a shared one - or ACME, the
	// domain of a Let's Encrypt certificate the agent keeps instead (and passes on as PEMs)
	CertPEM string `json:"cert_pem,omitempty"`
	KeyPEM  string `json:"key_pem,omitempty"`
	ACME    string `json:"acme,omitempty"`
}

// SoloUser is one user of a SoloNode: their own port and credentials.
type SoloUser struct {
	Sub    int64  `json:"s"`
	Port   int    `json:"port"`
	Name   string `json:"name,omitempty"` // mieru's user name
	Secret string `json:"secret"`         // mieru's and AnyTLS's password, Snell's PSK
	// Blocked are the sites this user alone does not reach, on top of SoloNode.Blocked
	Blocked []string `json:"blocked,omitempty"`
}

// SoloMieruMTU is the packet size of users' mieru servers; links that name one name this.
const SoloMieruMTU = 1400

// Grace is one user's open connections allowed to finish: until Until (Unix seconds), unless the
// state stops listing the user earlier.
type Grace struct {
	Sub   int64 `json:"s"`
	Until int64 `json:"until"`
}

// PingTarget is one address a server pings: ICMP echo, or the time a TCP connection takes.
type PingTarget struct {
	ID       int64  `json:"id"`
	Target   string `json:"target"` // a host name or an IP address
	Kind     string `json:"kind"`   // icmp | tcp
	Port     int    `json:"port,omitempty"`
	Interval int    `json:"interval"` // seconds between rounds
}

// PingResult is one round of probes to a PingTarget: Sent probes, Lost of them, and the round
// trips of the others in milliseconds.
type PingResult struct {
	ID   int64   `json:"id"`
	TS   int64   `json:"ts"`
	Sent int     `json:"sent"`
	Lost int     `json:"lost"`
	Min  float64 `json:"min,omitempty"`
	Avg  float64 `json:"avg,omitempty"`
	Max  float64 `json:"max,omitempty"`
}

// SpeedLimit is one user's speed limit.
type SpeedLimit struct {
	Sub  int64 `json:"s"`
	Mbps int   `json:"mbps"`
}

// Refusal is one user's devices turned away.
type Refusal struct {
	Sub int64    `json:"s"`
	IPs []string `json:"ips"`
}

// Relay is a server's part in passing other servers' agents through to the panel: it listens on
// Port (TCP, every address) and joins each connection from one of the Allow addresses - the relayed
// servers' - to the panel, unread. TLS and the sealed bodies stay end to end.
type Relay struct {
	Port  int      `json:"port"`
	Allow []string `json:"allow"`
}

// GeoRule limits who may connect to the server's protocols and forwards, by country. The address
// list is large, so the state carries only its hash; the agent fetches it from
// /agent/v1/geo/{hash} (signed and sealed like the state) and keeps a copy for restarts.
type GeoRule struct {
	Mode      string   `json:"mode"`             // block: these countries may not connect | allow: only these may
	Countries []string `json:"countries"`        // for display and logs
	List      string   `json:"list"`             // SHA-256 of the GeoList document
	Except    []string `json:"except,omitempty"` // addresses and networks that always get in
}

// GeoList is the address space of a GeoRule's countries: ranges "a-b" or single addresses.
type GeoList struct {
	Countries []string `json:"countries"`
	Source    string   `json:"source"`
	V4        []string `json:"v4"`
	V6        []string `json:"v6"`
}

type AgentSettings struct {
	ReportInterval int `json:"report_interval"` // seconds; agents before 1.4.9 read only this, and only from 5 up
	// ReportMS is the same interval in milliseconds, which may be under 5 seconds (down to 500 ms): a
	// live view for the price of more work on the server and the panel. 0 = ReportInterval decides.
	ReportMS      int    `json:"report_ms,omitempty"`
	ConnLog       bool   `json:"conn_log"` // record which IPs connected (Xray access log)
	DestLog       bool   `json:"dest_log"` // record where traffic went
	LatestVersion string `json:"latest_version,omitempty"`
	// ACMEPort is where Let's Encrypt's check arrives on a server whose provider forwards TCP port 80
	// to another port (NAT servers, containers); 0 = port 80 itself.
	ACMEPort int `json:"acme_port,omitempty"`
	// Transport is how the agent talks to the panel: "" = over its WebSocket (WSPath, falling back to
	// HTTP by itself while that cannot be opened), "http" = HTTP requests only (1.0 and later).
	Transport string `json:"transport,omitempty"`
	// NetMon: the network monitor (Caps.NetMon; 1.6.3 and later)
	NetMon NetMonSettings `json:"netmon"`
}

// Cores pins the versions the agent runs. Upgrades happen only through an explicit action.
type Cores struct {
	Xray     string `json:"xray,omitempty"`
	Hysteria string `json:"hysteria,omitempty"`
	Realm    string `json:"realm,omitempty"`
	Mita     string `json:"mita,omitempty"`    // mieru's server
	Snell    string `json:"snell,omitempty"`   // snell-server
	SingBox  string `json:"singbox,omitempty"` // sing-box, AnyTLS's server
	Mirror   string `json:"mirror,omitempty"`  // panel download mirror: tried after GitHub (1.4 and later; before it, first)
	// Digests are SHA-256 checksums of release files, keyed "core/version/asset". The panel takes
	// them from GitHub over HTTPS; arriving in the signed state they let the agent verify a
	// download from the (possibly plain-HTTP) mirror.
	Digests map[string]string `json:"digests,omitempty"`
}

// Xray is the Xray part of a server. Base holds outbounds/routing/dns; the agent adds api, stats,
// policy and log itself. Inbounds carry their clients separately so the agent can diff them.
type Xray struct {
	Base     json.RawMessage `json:"base"`
	Inbounds []XrayInbound   `json:"inbounds"`
}

type XrayInbound struct {
	Tag     string          `json:"tag"`
	Config  json.RawMessage `json:"config"` // full inbound object; settings.clients left out
	Clients []XrayClient    `json:"clients,omitempty"`
	// ACME names the domain whose Let's Encrypt certificate the inbound uses. The config refers to
	// the files as ACMEPrefix+domain+"/cert" and ".../key"; the agent resolves them and leaves the
	// inbound out until the certificate exists.
	ACME string `json:"acme,omitempty"`
	// Cert is the shared certificate (State.Certs) the inbound's config refers to as CertRef.
	Cert int64 `json:"cert,omitempty"`
}

// ACMEPrefix marks a certificate file reference the agent resolves to its own certificate store.
const ACMEPrefix = "@acme/"

// CertPrefix marks a reference to a shared certificate's file ("@cert/12/cert"), which the agent
// writes from State.Certs.
const CertPrefix = "@cert/"

// CertRef names a shared certificate's file for the agent to resolve.
func CertRef(id int64, which string) string {
	return CertPrefix + strconv.FormatInt(id, 10) + "/" + which
}

// SharedCert is one of the panel's shared certificates, for the inbounds that use it.
type SharedCert struct {
	ID      int64  `json:"id"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

// CertState is what a server holds of a shared certificate: the SHA-256 of the leaf on disk, and
// of the leaf each TLS inbound using it serves right now.
type CertState struct {
	ID        int64        `json:"id"`
	Installed string       `json:"installed,omitempty"`
	Served    []ServedCert `json:"served,omitempty"`
}

type ServedCert struct {
	Node   int64  `json:"node"`
	SHA256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
	At     int64  `json:"at"`
}

type XrayClient struct {
	Email   string          `json:"email"`
	JSON    json.RawMessage `json:"json"`    // the object written into settings.clients
	Account XrayAccount     `json:"account"` // the same data, typed for the live API
}

type XrayAccount struct {
	// vless | vmess | trojan | ss2022 | shadowsocks (classic) | hysteria | socks | http. SOCKS5 and
	// HTTP users cannot change in a running Xray: the agent re-opens those inbounds instead.
	Kind     string `json:"kind"`
	ID       string `json:"id,omitempty"`
	Flow     string `json:"flow,omitempty"`
	Password string `json:"password,omitempty"`
	Username string `json:"username,omitempty"`
	Method   string `json:"method,omitempty"` // classic Shadowsocks cipher
}

// HyNode is a Hysteria2 node, served by the official Hysteria server. Users authenticate against
// the agent over HTTP, so adding or removing one never touches the running server.
type HyNode struct {
	NodeID       int64    `json:"node_id"`
	Port         int      `json:"port"`
	CertPEM      string   `json:"cert_pem,omitempty"`
	KeyPEM       string   `json:"key_pem,omitempty"`
	ACME         string   `json:"acme,omitempty"`          // domain of a Let's Encrypt certificate the agent keeps instead
	ObfsPassword string   `json:"obfs_password,omitempty"` // salamander when set
	UpMbps       int      `json:"up_mbps,omitempty"`
	DownMbps     int      `json:"down_mbps,omitempty"`
	Users        []HyUser `json:"users"`
	// Bind is the server address the node listens on and its traffic leaves from; empty = every
	// address. Mode is how it reaches sites: 4, 6, 46 (IPv4 first, the default) or 64.
	Bind string `json:"bind,omitempty"`
	Mode string `json:"mode,omitempty"`
	// Custom is the operator's own configuration (a JSON object, from their YAML), merged on top of
	// what the agent writes; auth and trafficStats stay the agent's.
	Custom json.RawMessage `json:"custom,omitempty"`
	// HopPorts is a UDP port range ("20000-30000") the agent's firewall redirects to Port, for apps
	// that hop between ports (Caps.PortHop). Hysteria itself never sees it: changing it restarts nothing.
	HopPorts string `json:"hop_ports,omitempty"`
}

type HyUser struct {
	ID       string `json:"id"` // proto.Email form for subscriptions, "p<node>" for proxy pass
	Password string `json:"password"`
}

type WGInterface struct {
	NodeID     int64    `json:"node_id"`
	Name       string   `json:"name"`
	PrivateKey string   `json:"private_key"`
	ListenPort int      `json:"listen_port"`
	Address    []string `json:"address"` // gateway addresses with prefix, e.g. 10.66.0.1/20
	MTU        int      `json:"mtu"`
	DNS        bool     `json:"dns"` // serve DNS on the gateway address (and log the lookups)
	Peers      []WGPeer `json:"peers"`
	// SNAT is the server address the devices' traffic leaves from (the protocol's own address); empty
	// = the address of the outgoing interface. An IPv6 gateway address means IPv6 is routed too.
	SNAT string `json:"snat,omitempty"`
}

type WGPeer struct {
	SubID        int64    `json:"sub_id"`
	PublicKey    string   `json:"public_key"`
	PresharedKey string   `json:"preshared_key,omitempty"`
	AllowedIPs   []string `json:"allowed_ips"`
}

type Forward struct {
	ID            int64  `json:"id"`
	ListenPort    int    `json:"listen_port"`
	Network       string `json:"network"` // tcp | udp | tcp+udp
	Target        string `json:"target"`  // host:port
	Engine        string `json:"engine"`  // nft (kernel NAT, default) | realm
	ProxyProtocol bool   `json:"proxy_protocol,omitempty"`
	// Group: the user's authorization this rule belongs to (0 = the supervisor's own forward). A user's
	// rule is a kernel forward (Engine nft) that is held to its group's speed limit (State.FwdGroups),
	// takes new connections only from Sources when there are any, and never leads to this host or to
	// private, loopback, link-local (cloud metadata) or multicast addresses - a name is resolved and
	// checked by the agent - except the networks in Allow ("self" = this host), which the supervisor
	// allowed (Caps.UserForwards; 1.6.1). Agents that lack it get no users' rules.
	Group   int64    `json:"group,omitempty"`
	Sources []string `json:"sources,omitempty"`
	Allow   []string `json:"allow,omitempty"`
}

// AllowSelf in Forward.Allow lets a user's rule lead to this host itself.
const AllowSelf = "self"

// FwdState is how a user's forward runs on the server (Live.Fwds): the addresses its target leads to
// now, or why it cannot run.
type FwdState struct {
	ID    int64    `json:"id"`
	Addrs []string `json:"addrs,omitempty"`
	Error string   `json:"error,omitempty"`
}

// Action is a one-off operation an admin asked for (restart a core, upgrade it, ...). The agent
// runs each id once and reports the result.
type Action struct {
	ID   int64           `json:"id"`
	Kind string          `json:"kind"`
	Args json.RawMessage `json:"args,omitempty"`
	// At is when the panel made it: with the id, what the agent knows a done action by - a new panel's
	// first actions have the ids an earlier panel's had (1.3.2 and later; 0 from older panels)
	At int64 `json:"at,omitempty"`
}

const (
	ActionRestartXray = "restart_xray"
	// ActionRestartPending restarts exactly what waits for a restart: Xray when settings wait, and
	// each Hysteria2 protocol whose configuration waits (agents 0.6.3 and later, Caps.RestartPending)
	ActionRestartPending = "restart_pending"
	// ActionRestartAll restarts everything that carries traffic, once, with what it should run now
	// (what waited for a restart included): Xray, every Hysteria2 server, every user's own server
	// (mieru, Snell, AnyTLS), the realm forwards - and then the agent itself, which never touches
	// traffic (Caps.RestartAll, 1.3.1 and later)
	ActionRestartAll  = "restart_all"
	ActionUpgradeXray = "upgrade_xray"
	// ActionProtect does a finding's fix the supervisor confirmed, or undoes it (Protect; Caps.Protect)
	ActionProtect = "protect"
	// ActionUpgradeHysteria / ActionUpgradeRealm switch the server to the version in the panel's
	// settings and restart those cores (agents 0.7 and later); until then a server keeps its version
	ActionUpgradeHysteria = "upgrade_hysteria"
	ActionUpgradeRealm    = "upgrade_realm"
	// ActionUpgradeSolo switches the users' own servers - mieru (mita), Snell and AnyTLS (sing-box) -
	// to the versions in State.Cores, and restarts the users' processes of each program that changed
	// (Caps.UpgradeSolo, 1.5.3 and later)
	ActionUpgradeSolo = "upgrade_solo"
	// ActionReinstall downloads the official release of the cores the server runs again (the versions
	// in use), checks it, puts it in place and restarts those cores - or, with Reinstall.Rebuild or
	// Reinstall.Clean, the whole server's proxies (Reinstall; Caps.Reinstall, 1.4)
	ActionReinstall = "reinstall"
	// ActionInstallCores installs the cores a server lacks (Xray, Hysteria) from their official
	// releases, on the supervisor's request: a server that ran before agent 1.4 is not given cores it
	// never had without asking (Prepare shows them as missing; Caps.Prepare, 1.4)
	ActionInstallCores = "install_cores"
	ActionUpgradeAgent = "upgrade_agent"
	ActionCheckTarget  = "check_target" // probe a REALITY target from the server
	ActionScan         = "scan"         // find proxy software already running on the server (read only)
	ActionStopService  = "stop_service" // take over: stop and disable a unit the last scan found
	ActionCheckExit    = "check_exit"   // reach an external node from the server (ExitCheck; agents 1.0 and later)
	// ActionCheckPorts tries the ports of another server from this one (PortCheck; Caps.GuardMore, 1.7.5)
	ActionCheckPorts = "check_ports"
	// ActionTune is the one-click setup's part on the server itself (Tune; Caps.Tune, 1.7.5): the answer is
	// a TuneResult
	ActionTune = "tune"
	// ActionCheckNow has the agent look at the protections and run the health check at once, and try again
	// what it could not set up (Caps.CheckNow, 1.7.7)
	ActionCheckNow = "check_now"

	ActionConsole = "console" // open the supervisor's console: a shell joined to the panel (Caps.Console)
	// ActionShareAdd / ActionShareRemove: the server's own panel shares it with another panel, or stops
	// (ShareAdd / ShareRemove; Caps.Share). Only the server's own panel can; a panel it is shared with
	// leaves by removing the server on its side.
	ActionShareAdd    = "share_add"
	ActionShareRemove = "share_remove"
)

// ShareAdd shares the server with another panel: the agent reports to it too and runs what it sets
// up - everything but the console; the host itself stays the server's own panel's.
type ShareAdd struct {
	Panel string `json:"panel"` // how the agent reaches that panel: https://host[:port]
	Token string `json:"token"` // the agent token that panel made for its record of this server
	Name  string `json:"name,omitempty"`
}

// ShareRemove stops sharing the server with a panel.
type ShareRemove struct {
	Panel string `json:"panel"`
}

// ShareStatus is one panel a server is shared with, as its own panel sees it in the hello.
type ShareStatus struct {
	Panel     string `json:"panel"` // that panel's address (scheme and host)
	Name      string `json:"name,omitempty"`
	Connected bool   `json:"connected"` // it answered in the last two minutes
	LastAt    int64  `json:"last_at,omitempty"`
	Error     string `json:"error,omitempty"` // why the agent cannot reach it, or what of it does not run
}

// PortCheck asks the agent whether ports of another of the supervisor's servers can be reached from this
// one (ActionCheckPorts): one TCP connection each, closed at once.
type PortCheck struct {
	For   int64    `json:"for"` // the panel's number of the server looked at (the agent gives it no meaning)
	Addrs []string `json:"addrs"`
	Ports []int    `json:"ports"`
}

// PortCheckMax is the most connections one check makes.
const PortCheckMax = 200

// PortSeen is what one of them met.
type PortSeen struct {
	Addr  string `json:"addr"`
	Port  int    `json:"port"`
	State string `json:"state"`
	MS    int64  `json:"ms,omitempty"` // open: how long the connection took
}

// PortCheckResult is the action's output.
type PortCheckResult struct {
	Seen []PortSeen `json:"seen"`
}

// What a connection met. Unknown: the check itself could not be made, which says nothing of the server.
const (
	ReachOpen    = "open"
	ReachRefused = "refused"
	ReachSilent  = "silent"
	ReachUnknown = "unknown"
)

// Tune is what the one-click setup asks of the server itself, each part on its own (ActionTune). What is
// done already is skipped.
type Tune struct {
	BBR bool   `json:"bbr,omitempty"` // BBR with the fq queue, now and after every restart
	Key string `json:"key,omitempty"` // an SSH public key that may sign in as root
	// SSHPort moves SSH there in two steps: it answers on the old ports and the new one until Finish - or
	// Cancel, which goes back.
	SSHPort int  `json:"ssh_port,omitempty"`
	Finish  bool `json:"finish,omitempty"`
	Cancel  bool `json:"cancel,omitempty"`
}

// TuneResult is the answer: how each part went.
type TuneResult struct {
	Steps []TuneStep `json:"steps"`
}

// TuneStep is one part of the one-click setup.
type TuneStep struct {
	Key    string `json:"key"`   // bbr | ssh_key | ssh_port
	State  string `json:"state"` // done | skipped (it was so already) | waiting (the old SSH port is open too) | failed
	Detail string `json:"detail,omitempty"`
}

const (
	TuneDone    = "done"
	TuneSkipped = "skipped"
	TuneWaiting = "waiting"
	TuneFailed  = "failed"
)

// HostSetup is how the host stands on what the one-click setup does.
type HostSetup struct {
	CC        string `json:"cc,omitempty"`    // the congestion control new connections get
	Qdisc     string `json:"qdisc,omitempty"` // the queue network cards get
	SSH       bool   `json:"ssh"`             // there is an SSH server whose settings could be read
	SSHPorts  []int  `json:"ssh_ports,omitempty"`
	SSHNew    int    `json:"ssh_new,omitempty"` // SSH is moving there: the old ports are still open
	SSHSince  int64  `json:"ssh_since,omitempty"`
	Passwords bool   `json:"passwords,omitempty"` // SSH takes passwords
	Key       bool   `json:"key,omitempty"`       // an account that may sign in over SSH has a key
	Fail2ban  bool   `json:"fail2ban,omitempty"`  // the system's own fail2ban watches SSH
}

// Fast says whether BBR runs with the fq queue.
func (h *HostSetup) Fast() bool {
	return h != nil && strings.HasPrefix(h.CC, "bbr") && h.Qdisc == "fq"
}

// CleanSSHKey checks an SSH public key as someone pasted it: one key on one line, without options, of a
// kind and size that is safe today.
func CleanSSHKey(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case strings.Contains(s, "PRIVATE KEY"):
		return "", errors.New("that is a private key - never give it to anyone; paste the public one (the file that ends in .pub)")
	case s == "" || len(s) > 4096 || strings.ContainsAny(s, "\r\n\x00"):
		return "", errors.New("paste one SSH public key, on one line")
	}
	f := strings.Fields(s)
	if len(f) < 2 {
		return "", errors.New("that is not an SSH public key - it starts with ssh-ed25519 or ssh-rsa")
	}
	blob, err := base64.StdEncoding.DecodeString(f[1])
	n := 0
	if len(blob) > 4 {
		n = int(blob[0])<<24 | int(blob[1])<<16 | int(blob[2])<<8 | int(blob[3])
	}
	if err != nil || n <= 0 || n > 64 || len(blob) < 4+n+32 || string(blob[4:4+n]) != f[0] {
		return "", errors.New("that is not an SSH public key - copy the whole line of the .pub file")
	}
	switch f[0] {
	case "ssh-ed25519", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521", "sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com":
	case "ssh-rsa":
		if len(blob) < 256+4+n {
			return "", errors.New("that RSA key is too short to be safe - use ssh-ed25519, or RSA with 2048 bits or more")
		}
	default:
		return "", fmt.Errorf("%s keys are not taken - use ssh-ed25519", f[0])
	}
	comment := strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.Join(f[2:], " "))
	if r := []rune(comment); len(r) > 100 {
		comment = string(r[:100])
	}
	return strings.TrimSpace(f[0] + " " + f[1] + " " + comment), nil
}

// managePorts run a server or hold its data (SSH, remote desktops, Docker, Kubernetes, databases ...): ports
// nobody means to show the world.
var managePorts = []int{22, 23, 111, 445, 873, 1433, 2049, 2375, 2376, 2379, 2380, 3306, 3389, 5432, 5601, 5900, 5901, 5984, 5985, 6379, 6443, 8006,
	8086, 9000, 9090, 9200, 9300, 10000, 10250, 11211, 15672, 27017}

// ManagePort says whether a TCP port runs a server or holds its data, by its number or by the program
// that serves it.
func ManagePort(port int, program string) bool {
	return program == "sshd" || slices.Contains(managePorts, port)
}

// ExitCheck asks the agent to reach an external node from the server (ActionCheckExit): a TCP
// connection, then a TLS handshake checked against SNI when the node uses TLS or REALITY.
type ExitCheck struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	TLS  bool   `json:"tls,omitempty"`
	SNI  string `json:"sni,omitempty"`
}

// ExitResult is what an ExitCheck found.
type ExitResult struct {
	OK    bool   `json:"ok"`
	Addr  string `json:"addr,omitempty"` // the address it connected to
	MS    int64  `json:"ms,omitempty"`   // the connection, and the TLS handshake when there was one
	TLS   bool   `json:"tls,omitempty"`  // a TLS handshake with a valid certificate for SNI succeeded
	Error string `json:"error,omitempty"`
}

// TargetCheck asks the agent to test REALITY camouflage sites from the server (ActionCheckTarget).
type TargetCheck struct {
	NodeID  int64        `json:"node_id"`
	Auto    bool         `json:"auto"` // a new node: the panel may switch to the best working site
	Targets []TargetSpec `json:"targets"`
}

// TargetSpec is one camouflage to test: the server name clients send and where REALITY forwards
// unauthenticated visitors. Own is the admin's own site on this server (Addr on loopback).
type TargetSpec struct {
	SNI  string `json:"sni"`
	Addr string `json:"addr"`
	Own  bool   `json:"own,omitempty"`
}

// TargetResult is the outcome of testing one camouflage.
type TargetResult struct {
	Target string `json:"target"` // the server name
	Addr   string `json:"addr"`
	OK     bool   `json:"ok"`
	MS     int64  `json:"ms,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ---------------------------------------------------------------- reports (agent -> panel)

// Report is what an agent sends. Applied is what the agent applied: to a panel that answers
// ReportAck.Lean and Same, agents 1.6.6 send it when it changed (and whole every few minutes) - a
// report without it changes nothing.
type Report struct {
	Instance      string         `json:"instance"` // random id of this agent installation
	Hello         *Hello         `json:"hello,omitempty"`
	Batch         *Batch         `json:"batch,omitempty"`
	Live          *Live          `json:"live,omitempty"`
	Applied       *Applied       `json:"applied,omitempty"`
	ActionResults []ActionResult `json:"action_results,omitempty"`
	Health        *Health        `json:"health,omitempty"` // what the health check found (agents 1.0 and later)
}

type ReportAck struct {
	Ack int64 `json:"ack"`
	// Same: the panel keeps each server's last report, and the next one may leave out what has not
	// changed since (Live.Same) - for as long as the panel answers with this same value (it changes
	// when the panel starts again). Empty: an older panel, every report whole (1.6.5 and later).
	Same string `json:"same,omitempty"`
	// Lean: what else the panel takes (0 from older panels: nothing). LeanReports (1.6.6): the parts
	// in LiveSlowLean and Report.Applied may be left out like LiveSlow (with Same); each user's
	// speed in Live.Rates only where it is not the sum of their Live.NodeRates (SumRates); the network
	// monitor's connections only while NetFlows says so.
	Lean int `json:"lean,omitempty"`
	// NetFlows: the panel wants the network monitor's connections (Live.Net.Flows) - someone has its
	// live view of this server open, or an alert rule looks at them. Only with Lean: older panels get
	// them always.
	NetFlows bool `json:"net_flows,omitempty"`
	// LiveMS (1.7.0): someone is watching this server's speed now (the Monitor's live view, the
	// supervisor's dashboard): report this often, in milliseconds (500 to 5000), for as long as the
	// panel keeps answering so - and some seconds after, should an answer be lost. Only the pace of
	// reports changes: the counts still go at most every few seconds and are counted exactly once, as
	// before. 0: the pace State.Agent asks for.
	LiveMS int `json:"live_ms,omitempty"`
	// StreamMS: the same to an agent with a channel of its own for live speeds (Caps.LiveStream): send
	// SpeedNow to SpeedPath this often, in milliseconds, and leave the reports as they are. 0: nobody
	// is watching. Such an agent is never asked for LiveMS.
	StreamMS int `json:"stream_ms,omitempty"`
}

// SpeedPath is where an agent sends SpeedNow while someone watches (ReportAck.StreamMS), signed and
// sealed like a report. The panel keeps the last one in memory and nothing else.
const SpeedPath = "/agent/v1/live"

// SpeedNow is the speed now of a server's users and of the server itself, in bytes a second.
type SpeedNow struct {
	NodeRates []NodeRate `json:"node_rates,omitempty"`
	IPRates   []IPRate   `json:"ip_rates,omitempty"`
	RX        int64      `json:"rx"`
	TX        int64      `json:"tx"`
}

// SpeedAck answers it: how often to go on, in milliseconds; 0: nobody is watching any more.
type SpeedAck struct {
	MS int `json:"ms"`
}

// LeanReports is the Lean of this contract: see ReportAck.Lean.
const LeanReports = 1

// LiveSlow are the parts of a live report that change seldom (the names Live.Same uses): an agent
// sends each when it changed, and leaves it out otherwise, when the panel takes that (ReportAck.Same).
var LiveSlow = []string{"ports", "certs", "taken", "shares", "inventory", "policy"}

// LiveSlowLean are more such parts, for panels that answer ReportAck.Lean (1.6.6): the cores' state,
// how the users' forwards run, preparing the server, the security mode, the setup script's result,
// what the agent and the cores take of the host and the outbox's figures (both measured every 30
// seconds), and how the agent reaches the panel.
var LiveSlowLean = []string{"cores", "fwds", "prepare", "guard", "setup", "usage", "outbox", "link", "host"}

// SumRates is each user's speed now on a server as its report says it: its Rates entry where it has
// one, else the sum of the user's NodeRates (agents 1.6.6 send Rates only where they differ from that
// sum - truncating per protocol can lose a byte a second; older agents send all of them).
func SumRates(rates []UserRate, nodes []NodeRate) map[int64][2]int64 {
	out := map[int64][2]int64{}
	for _, x := range nodes {
		if x.Sub > 0 && x.Up >= 0 && x.Down >= 0 {
			v := out[x.Sub]
			out[x.Sub] = [2]int64{v[0] + x.Up, v[1] + x.Down}
		}
	}
	for _, x := range rates {
		if x.Sub > 0 && x.Up >= 0 && x.Down >= 0 {
			out[x.Sub] = [2]int64{x.Up, x.Down}
		}
	}
	for k, v := range out {
		if v == [2]int64{} {
			delete(out, k)
		}
	}
	return out
}

// LeanRates is what of rates a lean report carries: the users whose speed is not the sum of their
// speeds per protocol (SumRates).
func LeanRates(rates []UserRate, nodes []NodeRate) []UserRate {
	sum := SumRates(nil, nodes)
	var out []UserRate
	for _, x := range rates {
		if sum[x.Sub] != [2]int64{x.Up, x.Down} {
			out = append(out, x)
		}
	}
	return out
}

type Hello struct {
	Version      int    `json:"version"`
	AgentVersion string `json:"agent_version"`
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Arch         string `json:"arch"`
	CPUModel     string `json:"cpu_model"`
	CPUCores     int    `json:"cpu_cores"`
	MemTotal     uint64 `json:"mem_total"`
	DiskTotal    uint64 `json:"disk_total"`
	IPv4         string `json:"ipv4"`
	IPv6         string `json:"ipv6"`
	BootTime     int64  `json:"boot_time"`
	StartedAt    int64  `json:"started_at"`
	Caps         Caps   `json:"caps"`
	// Addrs are the addresses on the server's own interfaces (not loopback, link-local or Meridian's
	// WireGuard): what a protocol can be bound to. Agents before 0.6 leave it out.
	Addrs []string `json:"addrs,omitempty"`
	// AddrPublic: for each of Addrs that is not a public address itself, the public address its
	// traffic leaves with - a cloud's elastic or floating IP in front of it - as an echo service saw a
	// connection made from it. Missing: not known (no answer, or a provider's shared NAT that
	// gives no address of its own). Agents before 1.4 leave it out.
	AddrPublic map[string]string `json:"addr_public,omitempty"`
	// IPv4Gone, IPv6Gone: the host has no public address of that kind any more (no route to the
	// internet of that kind in two checks in a row). An empty IPv4 or IPv6 alone is a lookup that
	// failed this time: the panel keeps the address it knew. Agents before 1.0 leave them out.
	IPv4Gone bool `json:"ipv4_gone,omitempty"`
	IPv6Gone bool `json:"ipv6_gone,omitempty"`
	// Guest: to a panel the server is shared with, that it is (the console, the agent's and the
	// cores' upgrades, the country rule and relaying stay with the server's own panel).
	Guest bool `json:"guest,omitempty"`
	// Virt is what the host runs in: kvm, xen, vmware, hyper-v, virtualbox, apple, vm (a machine of
	// unknown kind), openvz, lxc, docker, podman, wsl ...; "none" when no hypervisor shows, "" unknown.
	// Agents before 1.0 leave it out.
	Virt string `json:"virt,omitempty"`
}

type Caps struct {
	Systemd   bool `json:"systemd"`
	WireGuard bool `json:"wireguard"`
	Conntrack bool `json:"conntrack"`
	Nftables  bool `json:"nftables"`
	// NoIPv6: the kernel has IPv6 turned off (ipv6.disable=1 or disable_ipv6=1): nothing IPv6 may be
	// configured. WG6: the agent can route IPv6 through WireGuard (0.6 and later, with nftables).
	NoIPv6 bool `json:"no_ipv6,omitempty"`
	WG6    bool `json:"wg6,omitempty"`
	// Certs: the agent resolves shared certificates (0.6 and later).
	Certs    bool `json:"certs,omitempty"`
	Iptables bool `json:"iptables"`
	// APIPort is the first of the agent's two loopback-only ports: the Xray API on it, Hysteria's
	// auth hook one up (0 from agents before 0.4.2).
	APIPort int `json:"api_port,omitempty"`
	// RestartPending: the agent understands ActionRestartPending (0.6.3 and later).
	RestartPending bool `json:"restart_pending,omitempty"`
	// Relay: the agent reaches the panel through a relay (State.PanelVia) and relays other servers'
	// agents (State.Relay) - 1.0 and later.
	Relay bool `json:"relay,omitempty"`
	// PortHop: the agent redirects Hysteria2's HyNode.HopPorts with nftables (1.0 and later).
	PortHop bool `json:"port_hop,omitempty"`
	// NAT64: the host's resolver gives names with only IPv4 addresses an IPv6 address (DNS64) that
	// the provider's NAT64 carries on to IPv4 - an IPv6-only server then reaches them by name.
	NAT64 bool `json:"nat64,omitempty"`
	// Limits: the agent enforces users' speed limits and turns away devices over a limit
	// (State.Speed, State.Refuse) - 1.0 and later.
	Limits bool `json:"limits,omitempty"`
	// Console: the agent opens the supervisor's console (ActionConsole); false when this server
	// turned it off (/etc/meridian-agent/no-console, MERIDIAN_NO_CONSOLE=1) or the agent is older.
	Console bool `json:"console,omitempty"`
	// Share: the agent can be shared with up to two more panels (ActionShareAdd; 1.0 and later).
	Share bool `json:"share,omitempty"`
	// Cut: a user taken off a protocol loses the connections they still had open there too, at once
	// or when their State.Grace ends (1.3 and later); older agents only refuse new connections.
	Cut bool `json:"cut,omitempty"`
	// Solo: the agent runs mieru and Snell (State.Solo; 1.3 and later).
	Solo bool `json:"solo,omitempty"`
	// AnyTLS: the agent runs AnyTLS with sing-box (a SoloNode kind; 1.3.1 and later).
	AnyTLS bool `json:"anytls,omitempty"`
	// BlockSites: the agent keeps mieru and AnyTLS from a protocol's blocked sites (SoloNode.Blocked;
	// 1.4.4 and later).
	BlockSites bool `json:"block_sites,omitempty"`
	// BlockPage: the agent answers blocked web pages with a redirect to the block page
	// (State.BlockPage; 1.7.0)
	BlockPage bool `json:"block_page,omitempty"`
	// LiveSpeed: reports faster while someone watches (ReportAck.LiveMS)
	LiveSpeed bool `json:"live_speed,omitempty"`
	// LiveStream: sends live speeds on a channel of their own (ReportAck.StreamMS)
	LiveStream bool `json:"live_stream,omitempty"`
	// RestartAll: the agent understands ActionRestartAll (1.3.1 and later).
	RestartAll bool `json:"restart_all,omitempty"`
	// Protect: the agent offers fixes with its findings and does them on request (ActionProtect;
	// 1.3.1 and later).
	Protect bool `json:"protect,omitempty"`
	// Prepare: the agent prepares the server by itself - the cores, from their official releases,
	// and a look at what the host offers - and reports how it goes (Live.Prepare; 1.4 and later).
	Prepare bool `json:"prepare,omitempty"`
	// Reinstall: the agent installs the cores it runs again on request (ActionReinstall; 1.4).
	Reinstall bool `json:"reinstall,omitempty"`
	// Guard: the agent runs the server's security mode (State.Guard; 1.4 and later).
	Guard bool `json:"guard,omitempty"`
	// GuardMore: ...with Harden and Updates, and State.WatchOff, and says what it verified
	// (GuardStatus.Checks), who listens and what the host's rules let through (InvPort; 1.7.5 and later).
	GuardMore bool `json:"guard_more,omitempty"`
	// Tune: the agent sets up BBR and fq, adds the supervisor's SSH key and moves SSH to another port on
	// request (ActionTune), and says how the host stands on those (Live.Host; 1.7.5).
	Tune bool `json:"tune,omitempty"`
	// CoreBack: an upgrade of any core whose new version does not stay up goes back to the one before, and
	// Live.Cores says which realm runs (1.7.7).
	CoreBack bool `json:"core_back,omitempty"`
	// CheckNow: the agent checks its protections and the server's health on request (ActionCheckNow; 1.7.7).
	CheckNow bool `json:"check_now,omitempty"`
	// Setup: the agent runs the supervisor's setup script after the cores (State.Setup, Live.Setup).
	Setup bool `json:"setup,omitempty"`
	// UpgradeSolo: the agent upgrades mieru, Snell and AnyTLS on request (ActionUpgradeSolo; 1.5.3).
	UpgradeSolo bool `json:"upgrade_solo,omitempty"`
	// Rates: the agent measures speed now per user and per client address (Live.Rates, IPRates).
	Rates bool `json:"rates,omitempty"`
	// HostAllow: the agent keeps the server's own ports to the IP allowlist (State.Allow; 1.5.5).
	HostAllow bool `json:"host_allow,omitempty"`
	// UserAllow: the agent lets only users' registered addresses reach its services (State.UserAllow; 1.5.5).
	UserAllow bool `json:"user_allow,omitempty"`
	// PortPolicy: the agent reports the ports it serves (Live.Inventory) and keeps the host to the
	// port policy (State.Policy, Live.Policy; 1.6.0).
	PortPolicy bool `json:"port_policy,omitempty"`
	// UserForwards: the agent runs users' port forwarding rules (Forward.Group, State.FwdGroups) and
	// reports how each runs (Live.Fwds); it needs nftables (1.6.1).
	UserForwards bool `json:"user_forwards,omitempty"`
	// NetMon: the agent runs the network monitor (AgentSettings.NetMon, Live.Net, Batch.Net,
	// ActionNetCapture; 1.6.3)
	NetMon bool `json:"netmon,omitempty"`
}

// The console's WebSocket: the agent dials ConsolePath + the session's id; every message starts with
// its kind - what the shell prints or what is typed, the window's size (cols, rows: two big-endian
// uint16 each), the end ({"exit": code}), and from the panel to the browser that the shell is there.
const (
	ConsolePath  = "/agent/v1/console/"
	ConsoleData  = 0x00
	ConsoleSize  = 0x01
	ConsoleEnd   = 0x03
	ConsoleReady = 0x04
)

// Batch holds everything that accumulates. It carries a sequence number so a retried batch is
// counted exactly once.
type Batch struct {
	Seq      int64         `json:"seq"`
	From     int64         `json:"from"`
	To       int64         `json:"to"`
	Traffic  []UserTraffic `json:"traffic,omitempty"`
	Forwards []FwdTraffic  `json:"forwards,omitempty"`
	IPs      []IPSeen      `json:"ips,omitempty"`
	Dests    []DestSeen    `json:"dests,omitempty"`
	NIC      NICDelta      `json:"nic,omitzero"`
	Events   []AgentEvent  `json:"events,omitempty"`
	GeoDrops int64         `json:"geo_drops,omitempty"` // packets the country rule dropped
	Pings    []PingResult  `json:"pings,omitempty"`     // rounds of the State's Ping targets
	// Dropped: records the agent could not keep while this batch accumulated - over its limits (1.6.1;
	// keys DropIPs, DropDests, DropEvents, DropPings). Traffic and forward bytes are never dropped.
	Dropped map[string]int64 `json:"dropped,omitempty"`
	// Net: what the network monitor counted (Caps.NetMon)
	Net *NetBatch `json:"net,omitempty"`
}

// What a Batch may have dropped.
const (
	DropIPs    = "ips"    // client addresses (the connection log)
	DropDests  = "dests"  // destinations
	DropEvents = "events" // agent events
	DropPings  = "pings"  // ping monitor rounds
)

type UserTraffic struct {
	Sub  int64 `json:"s"`
	Node int64 `json:"n"`
	Up   int64 `json:"u"`
	Down int64 `json:"d"`
}

type FwdTraffic struct {
	ID    int64 `json:"f"`
	Up    int64 `json:"u"`
	Down  int64 `json:"d"`
	Conns int64 `json:"c"`
}

type IPSeen struct {
	Sub   int64  `json:"s"`
	Node  int64  `json:"n"`
	IP    string `json:"ip"`
	First int64  `json:"first"`
	Last  int64  `json:"last"`
	Conns int64  `json:"c"`
}

type DestSeen struct {
	Sub   int64  `json:"s"`
	Node  int64  `json:"n"`
	Host  string `json:"h"`
	Port  int    `json:"p"`
	Net   string `json:"net"`
	Conns int64  `json:"c"`
	Bytes int64  `json:"b,omitempty"` // only where it can be measured exactly (WireGuard)
	Last  int64  `json:"last"`
	// IP: the address the connection went to, when Host is a name taken from a DNS answer (WireGuard's
	// resolver; 1.6.1) - the name never replaces it
	IP string `json:"ip,omitempty"`
	// Names: several names were valid for that address when the connection started (a shared address,
	// a CDN): Host is the address, and which name the device meant is not known
	Names string `json:"names,omitempty"`
}

type NICDelta struct {
	RX int64 `json:"rx"`
	TX int64 `json:"tx"`
}

type AgentEvent struct {
	TS      int64  `json:"ts"`
	Kind    string `json:"kind"` // core_started | core_exited | apply_failed | ...
	Level   string `json:"level"`
	Message string `json:"message"`
}

type Live struct {
	// TS: when the agent made the report - no panel reads it (the panel notes when a report came);
	// agents 1.6.6 and later leave it out
	TS     int64                 `json:"ts,omitempty"`
	Sys    Sys                   `json:"sys"`
	Online []OnlineUser          `json:"online,omitempty"`
	Cores  map[string]CoreStatus `json:"cores,omitempty"`
	Ports  []int                 `json:"ports,omitempty"` // TCP+UDP ports in use on the host
	Certs  []CertState           `json:"certs,omitempty"` // the shared certificates held and served
	// PanelPath is how the agent reached the panel last: "relay" or "direct" (1.0 and later);
	// RelayError says why the relay failed when it went directly instead. RelayConns are the other
	// servers' connections this one passes through to the panel now. PanelConn is what it talks to
	// the panel over: "websocket" or "http"; ConnError says why not its WebSocket, when it wants one.
	PanelPath  string `json:"panel_path,omitempty"`
	RelayError string `json:"relay_error,omitempty"`
	RelayConns int    `json:"relay_conns,omitempty"`
	PanelConn  string `json:"panel_conn,omitempty"`
	ConnError  string `json:"conn_error,omitempty"`
	// Shares: to the server's own panel, the other panels it shares the server with (1.0 and later).
	// Taken: to every panel, the ports the other panels' protocols and forwards use on this server,
	// as ranges (first, last).
	Shares []ShareStatus `json:"shares,omitempty"`
	Taken  [][2]int      `json:"taken,omitempty"`
	// Prepare: how preparing the server goes or went (Caps.Prepare); Guard: what the security mode
	// does now (Caps.Guard)
	Prepare *Prepare     `json:"prepare,omitempty"`
	Guard   *GuardStatus `json:"guard,omitempty"`
	Setup   *SetupResult `json:"setup,omitempty"`
	// Host: how the host stands on what the one-click setup does (Caps.Tune)
	Host *HostSetup `json:"host,omitempty"`
	// Rates: each user's speed now - what their protocols carried for them since the last report,
	// per second. A proxy pass's exit counts its entry's traffic under the entry's identity, never a
	// user's, so a user going through a pass is counted once, where they connect. IPRates: each
	// client address's speed now, counted by the firewall on the users' protocols' ports, for the
	// addresses users are online from here only (1.4.3 and later). To a panel that answers
	// ReportAck.Lean, Rates has only the users whose speed is not the sum of their NodeRates (SumRates).
	Rates   []UserRate `json:"rates,omitempty"`
	IPRates []IPRate   `json:"ip_rates,omitempty"`
	// NodeRates: Rates again, protocol by protocol (agents 1.4.5 and later)
	NodeRates []NodeRate `json:"node_rates,omitempty"`
	// Inventory: the ports this host serves, as the agent finds them (Caps.PortPolicy) - the
	// candidates for the port policy. Policy: what of the port policy is in force.
	Inventory *Inventory    `json:"inventory,omitempty"`
	Policy    *PolicyStatus `json:"policy,omitempty"`
	// Fwds: how the users' forwards run here (Caps.UserForwards)
	Fwds []FwdState `json:"fwds,omitempty"`
	// Usage: what the agent and each core it runs take of the host now (1.6.1); Outbox: what keeping
	// the reports on disk cost since the agent started
	Usage  []ProcUsage  `json:"usage,omitempty"`
	Outbox *OutboxStats `json:"outbox,omitempty"`
	// Net: the network monitor now (Caps.NetMon)
	Net *NetLive `json:"net,omitempty"`
	// Same: the parts (LiveSlow) left out because they are what the last report delivered to this
	// panel said (ReportAck.Same; 1.6.5 and later). SameMask: the same for a panel that answers
	// ReportAck.Lean, as bits in the order of SlowParts (1.6.6) - a few bytes instead of the names.
	Same     []string `json:"same,omitempty"`
	SameMask uint64   `json:"same_mask,omitempty"`
}

// SlowParts are LiveSlow and LiveSlowLean in the order of Live.SameMask's bits (new ones only ever
// go at the end).
func SlowParts() []string { return append(slices.Clone(LiveSlow), LiveSlowLean...) }

// PackSame moves the names in Same to SameMask.
func (l *Live) PackSame() {
	all := SlowParts()
	for _, f := range l.Same {
		if i := slices.Index(all, f); i >= 0 && i < 64 {
			l.SameMask |= 1 << i
		}
	}
	l.Same = nil
}

// SameParts are the parts the report left out: Same and SameMask.
func (l *Live) SameParts() []string {
	out := slices.Clone(l.Same)
	for i, f := range SlowParts() {
		if i < 64 && l.SameMask&(1<<i) != 0 && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// KeepSame fills in the parts of l that it names in Same from the last report, and says whether it
// could (prev nil: nothing kept - the agent is to send everything next time).
func (l *Live) KeepSame(prev *Live) bool {
	parts := l.SameParts()
	l.Same, l.SameMask = nil, 0
	if len(parts) > 0 && prev == nil {
		return false
	}
	for _, f := range parts {
		l.swapSlow(f, prev)
	}
	return true
}

// LeaveSame takes out of l the slow parts (of parts: LiveSlow, and LiveSlowLean for a panel that takes
// them) whose encoding is what sent says the panel has (part -> digest), names them in Same, and
// returns the digests of what it sends now.
func (l *Live) LeaveSame(sent map[string]string, digest func(any) string, parts ...[]string) map[string]string {
	now := map[string]string{}
	for _, list := range parts {
		for _, f := range list {
			d := digest(l.swapSlow(f, nil))
			now[f] = d
			if sent == nil || sent[f] != d {
				continue
			}
			l.swapSlow(f, &Live{})
			l.Same = append(l.Same, f)
		}
	}
	return now
}

// swapSlow returns what the slow part f of l is (to digest it) and, when from is given, puts from's
// in its place (from an empty Live: leaves it out). Unknown names change nothing.
func (l *Live) swapSlow(f string, from *Live) any {
	var v any
	switch f {
	case "ports":
		if v = l.Ports; from != nil {
			l.Ports = from.Ports
		}
	case "certs":
		if v = l.Certs; from != nil {
			l.Certs = from.Certs
		}
	case "taken":
		if v = l.Taken; from != nil {
			l.Taken = from.Taken
		}
	case "shares":
		if v = l.Shares; from != nil {
			l.Shares = from.Shares
		}
	case "inventory":
		if v = l.Inventory; from != nil {
			l.Inventory = from.Inventory
		}
	case "policy":
		if v = l.Policy; from != nil {
			l.Policy = from.Policy
		}
	case "cores":
		if v = l.Cores; from != nil {
			l.Cores = from.Cores
		}
	case "fwds":
		if v = l.Fwds; from != nil {
			l.Fwds = from.Fwds
		}
	case "prepare":
		if v = l.Prepare; from != nil {
			l.Prepare = from.Prepare
		}
	case "guard":
		if v = l.Guard; from != nil {
			l.Guard = from.Guard
		}
	case "setup":
		if v = l.Setup; from != nil {
			l.Setup = from.Setup
		}
	case "host":
		if v = l.Host; from != nil {
			l.Host = from.Host
		}
	case "usage":
		if v = l.Usage; from != nil {
			l.Usage = from.Usage
		}
	case "outbox":
		if v = l.Outbox; from != nil {
			l.Outbox = from.Outbox
		}
	case "link":
		if v = []any{l.PanelPath, l.RelayError, l.RelayConns, l.PanelConn, l.ConnError}; from != nil {
			l.PanelPath, l.RelayError, l.RelayConns, l.PanelConn, l.ConnError = from.PanelPath, from.RelayError, from.RelayConns, from.PanelConn, from.ConnError
		}
	}
	return v
}

// ProcUsage is one program's share of the host: processor (percent of one core, averaged since the
// last report), memory (resident bytes) and how many processes it has (the users' own servers: one
// each).
type ProcUsage struct {
	Name  string  `json:"name"` // agent | xray | hysteria | realm | mita | snell-server | sing-box
	CPU   float64 `json:"cpu"`
	RSS   int64   `json:"rss"`
	Procs int     `json:"procs"`
}

// OutboxStats: how often the agent wrote its outbox and how many bytes, how many writes it could leave
// out because nothing worth keeping had changed, and the size of the batch in flight.
type OutboxStats struct {
	Writes  int64 `json:"writes"`
	Bytes   int64 `json:"bytes"`
	Skipped int64 `json:"skipped"`
	Pending int64 `json:"pending"`
}

// Inventory is what the agent found listening on the host, and what it serves without a socket of
// its own (kernel forwards, WireGuard).
type Inventory struct {
	At    int64     `json:"at"` // when it last looked (Unix seconds)
	Ports []InvPort `json:"ports"`
	// Published are the ports the host passes on to containers without a socket of its own (1.7.5)
	Published []InvPort `json:"published,omitempty"`
	RulesAt   int64     `json:"rules_at,omitempty"` // when the host's firewall rules were last read (0: they could not be)
	Partial   string    `json:"partial,omitempty"`  // what could not be read, and why
}

// InvPort is one port: one program serving one protocol's port, on one or both address families.
type InvPort struct {
	Proto   string `json:"proto"`          // tcp | udp
	Port    int    `json:"port"`           // 1-65535
	Bind    string `json:"bind"`           // the address it listens on: 0.0.0.0, ::, or one address
	Family  string `json:"family"`         // ipv4 | ipv6 | both
	Service string `json:"service"`        // ssh | proxy | wireguard | forward | relay | panel | other
	Program string `json:"program"`        // the program's name (sshd, xray ...), kernel for forwards and WireGuard
	Unit    string `json:"unit,omitempty"` // the systemd unit or OpenRC service it runs in
	UID     int    `json:"uid"`            // the user it runs as (-1 for the kernel)
	Active  bool   `json:"active"`         // something serves it now (false: expected or approved, but stopped)
	// what follows is 1.7.5's (Caps.GuardMore)
	Path    string   `json:"path,omitempty"`      // the program's file
	Started int64    `json:"started,omitempty"`   // when its process started (Unix seconds)
	Box     string   `json:"container,omitempty"` // the container it runs in
	Origin  string   `json:"origin,omitempty"`    // what started it: service | container | session ("" = not known)
	Binds   []string `json:"binds,omitempty"`     // every address it listens on
	To      string   `json:"to,omitempty"`        // published: the container's address it is passed on to
	// Rules is what the host's own firewall rules (not Rosélune's) let through: open | some | closed | unknown
	Rules string   `json:"rules,omitempty"`
	From  []string `json:"from,omitempty"` // some: from where
}

// Same says whether p serves what an approval was given for: the same program in the same unit (as
// the same user when no unit is known).
func (p InvPort) Same(a PolicyPort) bool {
	if p.Proto != a.Proto || p.Port != a.Port || p.Program != a.Program || p.Unit != a.Unit {
		return false
	}
	return p.Unit != "" || p.UID == a.UID
}

// InventoryMax is the most ports an inventory lists.
const InventoryMax = 512

// PolicyStatus is what the agent applied of the port policy.
type PolicyStatus struct {
	Rev     string              `json:"rev,omitempty"`   // the revision in force ("" = none)
	Want    string              `json:"want,omitempty"`  // the latest one received, while it could not be applied
	Error   string              `json:"error,omitempty"` // why it could not
	At      int64               `json:"at"`              // when the agent last applied it
	Hold    bool                `json:"hold,omitempty"`  // the reboot hold is in force: nothing new comes in yet
	Ports   []PolicyPortStatus  `json:"ports,omitempty"`
	Entries []PolicyEntryStatus `json:"entries,omitempty"`
}

// PolicyPortStatus says whether an approved port lets anyone in now, and why not.
type PolicyPortStatus struct {
	Key     string `json:"key"` // tcp/22
	Allowed bool   `json:"allowed"`
	Why     string `json:"why,omitempty"` // not served now | now served by <program>
}

// PolicyEntryStatus: the addresses of an entry that are in force.
type PolicyEntryStatus struct {
	ID    int64    `json:"id"`
	Addrs []string `json:"addrs"`
}

// UserRate is a user's speed now on one server, in bytes per second.
type UserRate struct {
	Sub  int64 `json:"s"`
	Up   int64 `json:"u"`
	Down int64 `json:"d"`
}

// NodeRate is a user's speed now on one protocol, in bytes per second.
type NodeRate struct {
	Sub  int64 `json:"s"`
	Node int64 `json:"n"`
	Up   int64 `json:"u"`
	Down int64 `json:"d"`
}

// IPRate is a client address's speed now on one server, in bytes per second.
type IPRate struct {
	IP   string `json:"ip"`
	Up   int64  `json:"u"`
	Down int64  `json:"d"`
}

// SetupResult is how the setup script went, for the panel to show.
type SetupResult struct {
	Version  int64  `json:"version"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished,omitempty"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	Error    string `json:"error,omitempty"`
}

// Prepare is the agent's preparation of the server: the cores the panel's protocols need, from
// their official releases (checked against their published checksums), and what the host offers.
type Prepare struct {
	Started  int64      `json:"started"`
	Finished int64      `json:"finished,omitempty"` // 0 while it runs
	Steps    []PrepStep `json:"steps"`
}

// PrepStep is one thing preparing the server does or looks at.
type PrepStep struct {
	Key    string `json:"key"`   // xray | hysteria | nftables | wireguard | time | address
	Title  string `json:"title"` // e.g. "Xray 25.10.15"
	State  string `json:"state"` // waiting | running | done | failed | missing
	Detail string `json:"detail,omitempty"`
	Done   int64  `json:"done,omitempty"`  // bytes downloaded so far
	Total  int64  `json:"total,omitempty"` // bytes to download; 0 = not known
}

// Prep step states.
const (
	PrepWaiting = "waiting"
	PrepRunning = "running"
	PrepDone    = "done"
	PrepFailed  = "failed"  // it will be tried again
	PrepMissing = "missing" // the host lacks it: what depends on it cannot run (Detail says what to do)
)

// GuardStatus is what the server's security mode does now.
type GuardStatus struct {
	Banned   []Ban  `json:"banned,omitempty"`    // addresses blocked from SSH now
	KeysOnly string `json:"keys_only,omitempty"` // "on" when SSH takes keys only; otherwise why not
	Stopped  int    `json:"stopped,omitempty"`   // programs stopped since the agent started
	Harden   string `json:"harden,omitempty"`    // "on" when the kernel's settings are kept safe; otherwise why not
	Updates  string `json:"updates,omitempty"`   // "on" when the system installs its security updates; otherwise why not
	// Checks: each protection asked for, as the agent last found it on the host - not what it was told to
	// do, but what it saw (1.7.5 and later)
	Checks []GuardCheck `json:"checks,omitempty"`
}

// GuardCheck is one protection as the agent last found it.
type GuardCheck struct {
	Part  string `json:"part"`          // ssh_ban | keys_only | stop_miners | harden | updates | port_policy
	State string `json:"state"`         // on | off (asked for, not in force) | waiting (not yet, for a good reason)
	Why   string `json:"why,omitempty"` // why it is not on
	At    int64  `json:"at"`            // when that was looked at
	// Next: when a part that could not be set up is tried again (it is not looked at before)
	Next int64 `json:"next,omitempty"`
}

// GuardParts are the parts of the security mode, and the port policy.
var GuardParts = []string{"ssh_ban", "keys_only", "stop_miners", "harden", "updates", "port_policy"}

// Ban is an address the security mode blocks from SSH, until when, and why.
type Ban struct {
	IP    string `json:"ip"`
	Until int64  `json:"until"`
	Fails int    `json:"fails"`
}

// Reinstall asks for the cores to install again: xray, hysteria, or all of those the server runs.
type Reinstall struct {
	Core string `json:"core"` // xray | hysteria | all
	// Rebuild: every core the server runs is installed again (checked; the old files come back when a
	// download fails), what was generated for the proxies is cleared, and the agent restarts and builds
	// it all again from the state - the same protocols, ports and keys.
	Rebuild bool `json:"rebuild,omitempty"`
	// Clean: the panel has removed the server's protocols and forwards; the agent clears the cores and
	// everything it set up for proxies, then starts over as on a new server - fresh cores from their
	// official releases, the setup script once more.
	Clean bool `json:"clean,omitempty"`
}

type Sys struct {
	CPU       float64 `json:"cpu"`
	Load1     float64 `json:"load1"`
	Load5     float64 `json:"load5"`
	Load15    float64 `json:"load15"`
	MemTotal  uint64  `json:"mem_total"`
	MemUsed   uint64  `json:"mem_used"`
	SwapTotal uint64  `json:"swap_total"`
	SwapUsed  uint64  `json:"swap_used"`
	DiskTotal uint64  `json:"disk_total"`
	DiskUsed  uint64  `json:"disk_used"`
	Uptime    int64   `json:"uptime"`
	TCP       int     `json:"tcp"`
	UDP       int     `json:"udp"`
	RXRate    int64   `json:"rx_rate"` // bytes per second
	TXRate    int64   `json:"tx_rate"`
	// DiskRead and DiskWrite are the whole disks' bytes per second (1.0 and later). Temps are the
	// temperature sensors the host has, in °C by name - none in most virtual machines.
	DiskRead  int64              `json:"disk_read,omitempty"`
	DiskWrite int64              `json:"disk_write,omitempty"`
	Temps     map[string]float64 `json:"temps,omitempty"`
}

type OnlineUser struct {
	Sub  int64      `json:"s"`
	Node int64      `json:"n"`
	IPs  []OnlineIP `json:"ips"`
}

type OnlineIP struct {
	IP    string `json:"ip"`
	Since int64  `json:"since"`
	Last  int64  `json:"last"`
}

type CoreStatus struct {
	Running bool   `json:"running"`
	Version string `json:"version,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Since   int64  `json:"since,omitempty"`
	Error   string `json:"error,omitempty"`
}

type Applied struct {
	Rev     string   `json:"rev"`
	OK      bool     `json:"ok"`
	Errors  []string `json:"errors,omitempty"`
	At      int64    `json:"at"`
	Pending []string `json:"pending,omitempty"` // changes that need a confirmed restart
}

type ActionResult struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	Output string `json:"output,omitempty"`
}

// ---------------------------------------------------------------- health (agent -> panel)

// Health is what the agent's health check found: signs that the server was broken into or is
// abused. The first scan only records what is normal on the server (the baseline); findings are
// about what changed since, plus things that are bad in themselves (a crypto-miner,
// /etc/ld.so.preload, a program whose file was deleted). Panels before 1.0 ignore it.
type Health struct {
	ID         string    `json:"id"` // random id of the baseline; a new one starts Seq over
	BaselineAt int64     `json:"baseline_at"`
	ScannedAt  int64     `json:"scanned_at"`
	Findings   []Finding `json:"findings,omitempty"` // new since the panel last had them, oldest first; sent until a report is acknowledged
	Active     []string  `json:"active,omitempty"`   // keys of the lasting findings that still hold
	Agent      string    `json:"agent,omitempty"`    // SHA-256 of the running agent program
	// Coverage: how much the last scan could see, part by part (1.7.5 and later)
	Coverage []Coverage `json:"coverage,omitempty"`
}

// Coverage is one part of the health check: when it last saw everything, and what kept it from that.
type Coverage struct {
	Part    string `json:"part"`              // programs | listeners | firewall | connections | sign-ins
	At      int64  `json:"at,omitempty"`      // when it last saw all of it (0: never)
	Problem string `json:"problem,omitempty"` // why the last scan did not ("" = it did)
}

// Evidence is what the agent saw of a process when it was found, kept so that it can be looked at after
// the process ended. It never holds a command line or an environment: they may contain secrets.
type Evidence struct {
	At        int64           `json:"at"`                   // when (Unix seconds, UTC)
	PID       int             `json:"pid"`                  // the process...
	Start     uint64          `json:"start,omitempty"`      // ...and when it started, in clock ticks since boot: together they name one process
	StartedAt int64           `json:"started_at,omitempty"` // the same as a time (0: not known)
	EUID      int             `json:"euid"`                 // the account whose rights it has (-1: not known)
	Exe       string          `json:"exe,omitempty"`        // its program file
	Deleted   bool            `json:"deleted,omitempty"`    // ...which no longer existed
	Origin    string          `json:"origin,omitempty"`     // what started it: service | container | session ("" = not known)
	Unit      string          `json:"unit,omitempty"`       // its service
	Box       string          `json:"container,omitempty"`  // its container
	Parent    *EvidenceParent `json:"parent,omitempty"`
	Listens   []string        `json:"listens,omitempty"` // what it listened on: "tcp 0.0.0.0:22"
	Signals   []string        `json:"signals,omitempty"` // what spoke against it, in words
	Partial   string          `json:"partial,omitempty"` // what could not be read, and why
}

// EvidenceParent is the process that started the one found.
type EvidenceParent struct {
	PID  int    `json:"pid"`
	Exe  string `json:"exe,omitempty"`
	Unit string `json:"unit,omitempty"`
	Box  string `json:"container,omitempty"`
}

// Finding is one thing the health check noticed. The same thing found again has the same key, so
// the panel recognises it - and the operator can say it is expected.
type Finding struct {
	Seq      int64  `json:"seq"`
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"` // info | warning | high | critical
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	At       int64  `json:"at"`
	// Lasting: a condition that holds until it stops (a process, an open port), listed in Active
	// while it does; otherwise a one-off event (a changed file, a sign-in)
	Lasting bool `json:"lasting,omitempty"`
	// Fix is what the agent can do about it once the supervisor confirms (ActionProtect; 1.3.1 and
	// later): nothing happens without that click
	Fix *Fix `json:"fix,omitempty"`
	// Evidence is what was seen of the process it is about (1.7.5 and later)
	Evidence *Evidence `json:"evidence,omitempty"`
}

// Fix is a protective step a finding offers: what to do, and exactly to what - as the agent saw it,
// so that it acts on that and nothing else (a process that is gone, or a file that changed since,
// is left alone). The agent checks it all again before it does anything.
type Fix struct {
	Kind   string   `json:"kind"`             // Fix...
	PID    int      `json:"pid,omitempty"`    // stop_process: the process, and when it started (a reused pid is another one)
	Start  uint64   `json:"start,omitempty"`  // ... in clock ticks since boot (/proc/<pid>/stat)
	Path   string   `json:"path,omitempty"`   // stop_process: its program; remove_key: the authorized_keys file; quarantine: the file
	SHA256 string   `json:"sha256,omitempty"` // quarantine: the file as it was found
	Key    string   `json:"key,omitempty"`    // remove_key: the key's fingerprint, SHA256:...
	User   string   `json:"user,omitempty"`   // lock_account
	Unit   string   `json:"unit,omitempty"`   // disable_service
	Addrs  []string `json:"addrs,omitempty"`  // block_ssh: the addresses to refuse on the SSH server's port
}

// Kinds of fixes.
const (
	FixStopProcess    = "stop_process"    // stop the process; its program file goes to quarantine where such files do not belong
	FixRemoveKey      = "remove_key"      // take an SSH key out of an authorized_keys file
	FixLockAccount    = "lock_account"    // lock an account (no password, no SSH key gets in) and end what it runs
	FixDisableService = "disable_service" // stop a service and keep it from starting at boot
	FixQuarantine     = "quarantine"      // move a file into the agent's quarantine
	FixKeysOnly       = "ssh_keys_only"   // SSH takes keys only: no passwords, no empty passwords
	FixBlockSSH       = "block_ssh"       // refuse addresses on the SSH server's port
)

// Protect is ActionProtect's argument: do a finding's fix - ID is the panel's id for it, under which
// the agent keeps what undoing it needs - or undo the fix done under ID.
type Protect struct {
	ID   int64 `json:"id"`
	Fix  *Fix  `json:"fix,omitempty"`
	Undo bool  `json:"undo,omitempty"`
}

// Severities of findings, least serious first.
const (
	SevInfo     = "info"
	SevWarning  = "warning"
	SevHigh     = "high"
	SevCritical = "critical"
)

// Kinds of findings.
const (
	FindMiner   = "miner"    // a known crypto-miner, or a process talking to a mining pool
	FindProcess = "process"  // a program run from a temporary folder, deleted, or posing as a kernel thread
	FindCPU     = "cpu"      // a program that kept a processor busy for a long time
	FindPort    = "port"     // a port opened after the baseline that is not Meridian's or a system service's
	FindAccount = "account"  // accounts added, a second uid 0, passwords and administrator rights changed
	FindSSHKeys = "ssh_keys" // authorized_keys changed
	FindPreload = "preload"  // /etc/ld.so.preload
	FindCron    = "cron"     // scheduled tasks
	FindService = "service"  // services set to start at boot
	FindModule  = "module"   // kernel modules loaded
	FindSSH     = "ssh"      // sign-ins over SSH and bursts of failed ones
	FindTraffic = "traffic"  // far more sent than Meridian carries
	FindLoad    = "load"     // load average above twice the cores
	FindBinary  = "binary"   // Meridian's own programs changed
	FindFile    = "file"     // where malware stays: shell start-up files, programs with administrator rights in temporary folders (1.3.1)
	FindUpdate  = "update"   // updates installed that take a restart of the server (1.3.1), security updates that wait (1.7.5)
	FindLogs    = "logs"     // the sign-in logs were emptied or deleted (1.7.5)
	FindDisk    = "disk"     // a disk that is nearly full (1.7.5)
	FindGuard   = "guard"    // a protection that was asked for and is not in force (1.7.5)
)

// Watches are what the health check looks for, as the supervisor turns it on and off per server
// (State.WatchOff). WatchOf says which one a finding belongs to.
var Watches = []string{"ssh_logins", "ssh_guessing", "ssh_settings", "ssh_keys", "accounts",
	"miners", "hidden", "shells", "cpu", "system_programs", "own_programs",
	"startup", "cron", "services", "modules", "logs",
	"ports", "traffic", "load", "disk", "updates", "guards"}

// WatchOf is the watch a finding belongs to, by its kind and key ("" for one of a newer agent).
func WatchOf(kind, key string) string {
	switch kind {
	case FindMiner:
		return "miners"
	case FindProcess:
		if strings.HasPrefix(key, "shell:") {
			return "shells"
		}
		return "hidden"
	case FindSSH:
		switch {
		case strings.HasPrefix(key, "ssh-login:"), strings.HasPrefix(key, "ssh-password:"):
			return "ssh_logins"
		case key == "ssh-failed":
			return "ssh_guessing"
		}
		return "ssh_settings"
	case FindFile:
		if strings.HasPrefix(key, "suid:") {
			return "hidden"
		}
		return "startup"
	case FindBinary:
		if strings.HasPrefix(key, "system:") {
			return "system_programs"
		}
		return "own_programs"
	}
	return map[string]string{FindCPU: "cpu", FindPort: "ports", FindAccount: "accounts", FindSSHKeys: "ssh_keys",
		FindPreload: "startup", FindCron: "cron", FindService: "services", FindModule: "modules", FindTraffic: "traffic",
		FindLoad: "load", FindUpdate: "updates", FindLogs: "logs", FindDisk: "disk", FindGuard: "guards"}[kind]
}

// ---------------------------------------------------------------- identities

// Email is how a subscription is named inside Xray: one entry per subscription per node, so the
// stats and online lists tell both apart.
func Email(sub, node int64) string {
	return "s" + strconv.FormatInt(sub, 10) + ".n" + strconv.FormatInt(node, 10)
}

// ParseEmail reverses Email. It also accepts the stat-name form "user>>>s1.n2>>>online".
func ParseEmail(s string) (sub, node int64, ok bool) {
	s = strings.TrimPrefix(s, "user>>>")
	if i := strings.Index(s, ">>>"); i >= 0 {
		s = s[:i]
	}
	if !strings.HasPrefix(s, "s") {
		return 0, 0, false
	}
	a, b, found := strings.Cut(s[1:], ".n")
	if !found {
		return 0, 0, false
	}
	x, err1 := strconv.ParseInt(a, 10, 64)
	y, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil || x <= 0 || y <= 0 {
		return 0, 0, false
	}
	return x, y, true
}

// InboundTag names the Xray inbound of a node.
func InboundTag(node int64) string { return "n" + strconv.FormatInt(node, 10) }

// ParseInboundTag reverses InboundTag ("n12" -> 12).
func ParseInboundTag(tag string) (int64, bool) {
	if !strings.HasPrefix(tag, "n") {
		return 0, false
	}
	v, err := strconv.ParseInt(tag[1:], 10, 64)
	return v, err == nil && v > 0
}

// WGName is the kernel interface name of a WireGuard node.
func WGName(node int64) string { return fmt.Sprintf("uwg%d", node) }

// BlockPage is where the agent sends web pages of blocked sites (State.BlockPage). The panel routes
// a blocked site's TCP port 80 to the outbound BlockPageHTTPTag and port 443 to BlockPageTLSTag,
// both sent as blackholes: the agent alone turns its own into redirects to its block-page service
// (loopback only, a firewall mark of its own), so anywhere it does not - a guest's, a service that
// did not start - they stay blocked. The service answers every request with a redirect to URL and
// nothing else; over HTTPS with a certificate of its own, which names no site - the browser warns
// that it is not the site's, and only a person who goes on reaches the page.
type BlockPage struct {
	// URL is the page: https, no user name or password. The agent adds "?c=" and the category of the
	// blocked site when Categories has it.
	URL string `json:"url"`
	// Categories are the blocked sites the page knows a reason for: category -> domains (each with
	// its subdomains).
	Categories map[string][]string `json:"categories,omitempty"`
	// Server and Key let the agent say whose device a visit came from (panels from 1.7.3, only for
	// the panel's own page): when Xray lists exactly one user online from the visitor's address, the
	// redirect carries "u=" BlockWho - the server, the user, an end and a signature made with Key -
	// and the page shows that user their own name, usage and end date. Anything else: no "u=".
	Server int64  `json:"server,omitempty"`
	Key    string `json:"key,omitempty"`
}

// BlockWhoTTL is how long a block-page link that names a user is good for.
const BlockWhoTTL = 10 * 60 // seconds

// BlockWho is the "u=" of a block-page link that names a user: "server.user.end.signature", the
// signature HMAC-SHA256 with BlockPage.Key over the rest and the site's category, in base64url,
// 22 characters (128 bits).
func BlockWho(key string, server, sub, end int64, category string) string {
	return fmt.Sprintf("%d.%d.%d.%s", server, sub, end, BlockWhoMAC(key, server, sub, end, category))
}

// BlockWhoMAC is the signature in BlockWho.
func BlockWhoMAC(key string, server, sub, end int64, category string) string {
	m := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(m, "rosélune-block-page|%d|%d|%d|%s", server, sub, end, category)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))[:22]
}

const (
	BlockPageHTTPTag = "block-page-http"
	BlockPageTLSTag  = "block-page-tls"
)
