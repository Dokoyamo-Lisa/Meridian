package panel

// The network monitor: what crosses each server's network, as its agent counts it from packet headers
// (internal/agent/sniff, internal/netmon). The panel keeps the live view in memory - the last ten
// minutes second by second and the connections of the last hour - and the history in the database:
// per minute, and per day per remote address, service, program and protocol (net_* tables). It names
// services, countries and networks itself, matches addresses against the supervisor's blocklists and
// favourites, and raises alerts by the supervisor's rules. Alerts only tell: nothing is blocked or
// stopped by the monitor.

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
)

// netServerConf is one server's own monitor settings (net_servers).
type netServerConf struct {
	Off    bool            `json:"off" doc:"Leave this server out of the network monitor"`
	Ifaces []string        `json:"ifaces" doc:"The interfaces to watch by name; empty = those with a route to the Internet"`
	Filter proto.NetFilter `json:"filter" doc:"What to count: ip (4 or 6), protos (tcp, udp, icmp, icmpv6, arp, gre, esp, sctp), ports (443 or 8000-8100), hosts (addresses or ranges), not (count what does NOT match). Empty: everything"`
}

// validIface: a Linux interface name - 1-15 characters, no slash, no space, not . or ..
func validIface(s string) bool {
	if len(s) < 1 || len(s) > 15 || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == '/' || r == ':' || r > '~' {
			return false
		}
	}
	return true
}

// check validates a server's monitor settings; the error says what to change.
func (c *netServerConf) check() error {
	if len(c.Ifaces) > proto.NetMaxIfaces {
		return errStatus(400, fmt.Sprintf("watch at most %d interfaces", proto.NetMaxIfaces))
	}
	seen := map[string]bool{}
	ifs := c.Ifaces[:0]
	for _, i := range c.Ifaces {
		i = strings.TrimSpace(i)
		if !validIface(i) {
			return errStatus(400, fmt.Sprintf("%q is not an interface name (like eth0 or ens3)", i))
		}
		if !seen[i] {
			seen[i] = true
			ifs = append(ifs, i)
		}
	}
	c.Ifaces = ifs
	f := &c.Filter
	f.Protos = trimAll(f.Protos)
	f.Ports = trimAll(f.Ports)
	f.Hosts = trimAll(f.Hosts)
	if _, err := (netmon.Filter{IP: f.IP, Protos: f.Protos, Ports: f.Ports, Hosts: f.Hosts, Not: f.Not}).Compile(); err != nil {
		return errStatus(400, "filter: "+err.Error())
	}
	for i, p := range f.Protos {
		f.Protos[i] = strings.ToLower(p)
	}
	return nil
}

func trimAll(in []string) []string {
	out := []string{}
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (p *Panel) netServerConf(ctx context.Context, serverID int64) netServerConf {
	var raw string
	c := netServerConf{Ifaces: []string{}}
	if err := p.db.QueryRowContext(ctx, `SELECT conf FROM net_servers WHERE server_id = ?`, serverID).Scan(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	if c.Ifaces == nil {
		c.Ifaces = []string{}
	}
	return c
}

// netMonSettings is what a server's agent gets (compile.go).
func (p *Panel) netMonSettings(ctx context.Context, serverID int64, set Settings) proto.NetMonSettings {
	c := p.netServerConf(ctx, serverID)
	return proto.NetMonSettings{On: set.NetMonitor && !c.Off, Ifaces: c.Ifaces, Filter: c.Filter, Flows: set.NetFlows,
		Names: set.NetNames, Programs: set.NetPrograms}
}

// ---------------------------------------------------------------- live view (memory)

const (
	netFlowKeep    = time.Hour // connections idle for longer leave the live view
	netFlowMax     = 20000     // connections kept per server
	netSeriesMax   = proto.NetCaptureSecs
	netNameMax     = 253
	netProgMax     = 64
	netFlowsReport = proto.NetMaxFlows
)

type netFlowState struct {
	proto.NetFlow
	rateIn, rateOut float64 // bytes per second over the last report that carried it
	seen            int64   // when a report last carried it (Unix seconds)
}

type netServer struct {
	at     time.Time
	live   proto.NetLive // without Series and Flows
	series []proto.NetPoint
	flows  map[string]*netFlowState
}

type monStore struct {
	mu      sync.Mutex
	servers map[int64]*netServer
	fired   map[string]int64 // alert cooldowns: rule id + what it fired for -> when
	// whose connections the agents send (proto.ReportAck.NetFlows): the servers whose live view was
	// asked for lately, and those an alert rule that looks at connections covers
	watched   map[int64]time.Time
	ruleFlows map[int64]bool
	speed     map[int64]speedWatch // whose speeds someone looked at, and when (livespeed.go)
}

func newMonStore() *monStore {
	return &monStore{servers: map[int64]*netServer{}, fired: map[string]int64{}, watched: map[int64]time.Time{},
		ruleFlows: map[int64]bool{}, speed: map[int64]speedWatch{}}
}

// netWatchFor is how long after its live view (connections, overview) was last asked for a server's
// agent goes on sending its connections. The view asks again with every report while it is open.
const netWatchFor = 2 * time.Minute

// watch notes that the live view of these servers was asked for at t.
func (n *monStore) watch(ids []int64, t time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, id := range ids {
		n.watched[id] = t
	}
	if len(n.watched) > 10000 { // servers deleted since
		for id, at := range n.watched {
			if t.Sub(at) > netWatchFor {
				delete(n.watched, id)
			}
		}
	}
}

// flowsWanted says whether a server's next report is to carry its connections: while someone looks
// at them, or an alert rule does. Without them a report still carries the seconds' traffic, and the
// batches the history, as before.
func (n *monStore) flowsWanted(id int64, t time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.ruleFlows[id] {
		return true
	}
	at, ok := n.watched[id]
	return ok && t.Sub(at) < netWatchFor
}

// setRuleFlows notes whether an alert rule looks at a server's connections.
func (n *monStore) setRuleFlows(id int64, on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if on {
		n.ruleFlows[id] = true
	} else {
		delete(n.ruleFlows, id)
	}
}

// flowRule says whether an alert rule of this kind looks at the connections (the others look at the
// seconds' traffic or the history).
func flowRule(kind string) bool {
	return kind == "blocklist" || kind == "favorite" || kind == "suspicious"
}

func flowKey(f *proto.NetFlow) string { return f.P + "|" + f.L + "|" + f.R }

// sanitizeNetLive bounds what an agent says before the panel keeps and shows it.
func sanitizeNetLive(n *proto.NetLive) {
	n.Error = cleanNote(n.Error, 500)
	if len(n.Ifaces) > 64 {
		n.Ifaces = n.Ifaces[:64]
	}
	for i := range n.Ifaces {
		x := &n.Ifaces[i]
		if !validIface(x.Name) {
			x.Name = "?"
		}
		if len(x.Addrs) > 32 {
			x.Addrs = x.Addrs[:32]
		}
		addrs := x.Addrs[:0]
		for _, a := range x.Addrs {
			if pf, err := netip.ParsePrefix(a); err == nil {
				addrs = append(addrs, pf.String())
			}
		}
		x.Addrs = addrs
		switch x.Kind {
		case "ether", "wireguard", "tun", "loopback", "bridge", "vlan", "other":
		default:
			x.Kind = "other"
		}
	}
	if len(n.Series) > netSeriesMax {
		n.Series = n.Series[len(n.Series)-netSeriesMax:]
	}
	if len(n.Flows) > netFlowsReport {
		n.Flows = n.Flows[:netFlowsReport]
	}
	flows := n.Flows[:0]
	for _, f := range n.Flows {
		if _, ok := netmon.ProtoNumber(f.P); !ok && f.P != "ip" {
			continue
		}
		l, okL := cleanEndpoint(f.L)
		r, okR := cleanEndpoint(f.R)
		if !okL || !okR || f.BI < 0 || f.BO < 0 || f.PI < 0 || f.PO < 0 || f.Total.BI < 0 || f.Total.BO < 0 {
			continue
		}
		f.L, f.R = l, r
		f.Name = cleanHostName(f.Name)
		f.Prog = cleanName(f.Prog, netProgMax)
		if f.By > 2 {
			f.By = 0
		}
		flows = append(flows, f)
	}
	n.Flows = flows
	if len(n.Captures) > 16 {
		n.Captures = n.Captures[:16]
	}
	for i := range n.Captures {
		c := &n.Captures[i]
		c.Error = cleanNote(c.Error, 300)
		switch c.State {
		case "recording", "uploading", "done", "failed":
		default:
			c.State = "failed"
		}
	}
}

// cleanEndpoint: "address" or "address:port" / "[v6]:port", written the one way netip writes it.
func cleanEndpoint(s string) (string, bool) {
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()).String(), true
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap().String(), true
	}
	return "", false
}

func cleanHostName(s string) string {
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	if len(s) > netNameMax {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_') {
			return ""
		}
	}
	return s
}

// put takes a live report's network part.
func (n *monStore) put(id int64, lv *proto.NetLive, at time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	s := n.servers[id]
	if s == nil {
		s = &netServer{flows: map[string]*netFlowState{}}
		n.servers[id] = s
	}
	// the seconds this report covers: its series, else the time since the last one
	secs := float64(len(lv.Series))
	if secs == 0 && !s.at.IsZero() {
		secs = at.Sub(s.at).Seconds()
	}
	if secs < 0.5 {
		secs = 0.5
	}
	s.at = at
	for _, pt := range lv.Series {
		if k := len(s.series); k > 0 && pt.T <= s.series[k-1].T {
			continue
		}
		s.series = append(s.series, pt)
	}
	if len(s.series) > netSeriesMax {
		s.series = slices.Delete(s.series, 0, len(s.series)-netSeriesMax)
	}
	ts := at.Unix()
	for _, f := range lv.Flows {
		k := flowKey(&f)
		st := s.flows[k]
		if st == nil {
			if len(s.flows) >= netFlowMax {
				continue
			}
			st = &netFlowState{}
			s.flows[k] = st
		}
		name, prog := st.Name, st.Prog
		st.NetFlow = f
		if st.Name == "" {
			st.Name = name
		}
		if st.Prog == "" {
			st.Prog = prog
		}
		st.rateIn, st.rateOut = float64(f.BI)/secs, float64(f.BO)/secs
		st.seen = ts
	}
	for k, st := range s.flows {
		if st.seen < ts {
			st.rateIn, st.rateOut = 0, 0
		}
		if ts-st.Last/1000 > int64(netFlowKeep.Seconds()) {
			delete(s.flows, k)
		}
	}
	keep := *lv
	keep.Series, keep.Flows = nil, nil
	if keep.Ifaces == nil { // agents send them when they change (1.6.4)
		keep.Ifaces = s.live.Ifaces
	}
	s.live = keep
}

// liveOf is a server's last network report (without series and connections).
func (n *monStore) liveOf(id int64) *proto.NetLive {
	n.mu.Lock()
	defer n.mu.Unlock()
	if s := n.servers[id]; s != nil {
		l := s.live
		return &l
	}
	return nil
}

func (n *monStore) drop(id int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.servers, id)
	delete(n.watched, id)
	delete(n.ruleFlows, id)
}

// ---------------------------------------------------------------- history (database)

// storeNetBatch writes a batch's network part (in applyBatch's transaction).
func storeNetBatch(tx *sql.Tx, srv *Server, b *proto.NetBatch, day string, ts int64) error {
	if b == nil {
		return nil
	}
	if len(b.Minutes) > 24*60 || len(b.Hosts) > proto.NetMaxHosts || len(b.Services) > 2000 || len(b.Programs) > 500 || len(b.Protos) > 64 {
		return fmt.Errorf("network report from %s is too large", srv.Name)
	}
	ok := func(c proto.NetCounts) bool { return c.BI >= 0 && c.BO >= 0 && c.PI >= 0 && c.PO >= 0 }
	for _, m := range b.Minutes {
		if !ok(m.NetCounts) || m.T <= 0 || m.T > ts+3600 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO net_minutes (server_id, t, bi, bo, pi, po) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(server_id, t) DO UPDATE SET bi = bi + excluded.bi, bo = bo + excluded.bo, pi = pi + excluded.pi, po = po + excluded.po`,
			srv.ID, m.T-m.T%60, m.BI, m.BO, m.PI, m.PO); err != nil {
			return err
		}
	}
	for _, h := range b.Hosts {
		a, err := netip.ParseAddr(h.IP)
		if err != nil || !ok(h.NetCounts) || h.Conns < 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO net_hosts (day, server_id, ip, name, conns, bi, bo, pi, po, first_seen, last_seen)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(day, server_id, ip) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE name END, conns = conns + excluded.conns,
			bi = bi + excluded.bi, bo = bo + excluded.bo, pi = pi + excluded.pi, po = po + excluded.po,
			last_seen = MAX(last_seen, excluded.last_seen)`,
			day, srv.ID, a.Unmap().String(), cleanHostName(h.Name), h.Conns, h.BI, h.BO, h.PI, h.PO, ts, ts); err != nil {
			return err
		}
	}
	if b.Rest != (proto.NetCounts{}) && ok(b.Rest) {
		if _, err := storeUse(tx, day, srv.ID, "host", "other", proto.NetUse{NetCounts: b.Rest}); err != nil {
			return err
		}
	}
	for kind, list := range map[string][]proto.NetUse{"service": b.Services, "program": b.Programs, "proto": b.Protos} {
		for _, u := range list {
			if !ok(u.NetCounts) || u.Conns < 0 {
				continue
			}
			key, valid := cleanUseKey(kind, u.Key)
			if !valid {
				continue
			}
			if _, err := storeUse(tx, day, srv.ID, kind, key, u); err != nil {
				return err
			}
		}
	}
	return nil
}

func storeUse(tx *sql.Tx, day string, serverID int64, kind, key string, u proto.NetUse) (sql.Result, error) {
	return tx.Exec(`INSERT INTO net_use (day, server_id, kind, key, conns, bi, bo, pi, po) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(day, server_id, kind, key) DO UPDATE SET conns = conns + excluded.conns, bi = bi + excluded.bi,
		bo = bo + excluded.bo, pi = pi + excluded.pi, po = po + excluded.po`, day, serverID, kind, key, u.Conns, u.BI, u.BO, u.PI, u.PO)
}

// cleanUseKey checks a service ("tcp/443", "tcp/other", "icmp"), program or protocol key.
func cleanUseKey(kind, k string) (string, bool) {
	switch kind {
	case "service":
		proto, port, hasPort := strings.Cut(k, "/")
		if _, ok := netmon.ProtoNumber(proto); !ok && proto != "ip" {
			return "", false
		}
		if !hasPort {
			return proto, true
		}
		if port == "other" {
			return k, true
		}
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", false
		}
		return proto + "/" + strconv.Itoa(n), true
	case "program":
		k = cleanName(k, netProgMax)
		return k, k != ""
	case "proto":
		if _, ok := netmon.ProtoNumber(k); ok || k == "ip" {
			return k, true
		}
	}
	return "", false
}

// netRetention drops history older than the settings keep (jobs.go).
func netRetention(tx *sql.Tx, set Settings, dayKey func(time.Time) string) error {
	cut := time.Now().AddDate(0, 0, -set.NetRetention)
	if _, err := tx.Exec(`DELETE FROM net_minutes WHERE t < ?`, cut.Unix()); err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM net_hosts WHERE day < ?`, `DELETE FROM net_use WHERE day < ?`} {
		if _, err := tx.Exec(q, dayKey(cut)); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- naming connections

// netFlowView is one connection as the panel shows it.
type netFlowView struct {
	ServerID    int64   `json:"server_id" doc:"The server it crossed"`
	Server      string  `json:"server" doc:"The server's name"`
	Proto       string  `json:"proto" doc:"tcp | udp | icmp | icmpv6 | arp | gre | esp | sctp | ip"`
	Local       string  `json:"local" doc:"The server's side: address:port"`
	Remote      string  `json:"remote" doc:"The other side: address:port"`
	RemoteIP    string  `json:"remote_ip" doc:"The other side's address"`
	RemotePort  int     `json:"remote_port" doc:"The other side's port (0 without ports)"`
	LocalPort   int     `json:"local_port" doc:"The server's port (0 without ports)"`
	Service     string  `json:"service" doc:"What it is for, from IANA's port registry (https, ssh ...); empty when not known"`
	ServicePort int     `json:"service_port" doc:"The port the service was named from"`
	Suspicious  bool    `json:"suspicious" doc:"IANA lists unauthorized use of that port (malware known to use it)"`
	Scope       string  `json:"scope" doc:"public (the Internet) | local (a private or link-local network) | loopback | multicast"`
	Country     string  `json:"country" doc:"The other side's country (ISO code)"`
	City        string  `json:"city"`
	ASN         uint    `json:"asn" doc:"The other side's network (autonomous system number)"`
	Org         string  `json:"org" doc:"The network's owner"`
	Name        string  `json:"name" doc:"The other side's name, by reverse DNS"`
	Program     string  `json:"program" doc:"The program on the server that owns it; kernel for traffic the server forwards"`
	OpenedBy    string  `json:"opened_by" doc:"server | remote | empty when not known"`
	In          int64   `json:"in" doc:"Bytes to the server, since it started"`
	Out         int64   `json:"out" doc:"Bytes from the server"`
	PktIn       int64   `json:"pkt_in"`
	PktOut      int64   `json:"pkt_out"`
	RateIn      float64 `json:"rate_in" doc:"Bytes per second to the server now"`
	RateOut     float64 `json:"rate_out" doc:"Bytes per second from the server now"`
	First       int64   `json:"first" doc:"When it started (Unix milliseconds)"`
	Last        int64   `json:"last" doc:"When it last carried something (Unix milliseconds)"`
	Flags       string  `json:"flags,omitempty" doc:"TCP flags seen: SYN, ACK, FIN, RST"`
	Ended       bool    `json:"ended" doc:"A TCP connection that closed (FIN or RST seen)"`
	ICMP        int     `json:"icmp,omitempty" doc:"The last ICMP type (ARP: 1 request, 2 reply)"`
	Blocklist   string  `json:"blocklist,omitempty" doc:"The blocklist the other side's address is on"`
	Favorite    bool    `json:"favorite" doc:"The address, service or program is a favourite"`
}

func tcpFlags(f uint8) string {
	var out []string
	for _, x := range []struct {
		b uint8
		n string
	}{{netmon.FlagSYN, "SYN"}, {netmon.FlagACK, "ACK"}, {netmon.FlagFIN, "FIN"}, {netmon.FlagRST, "RST"}} {
		if f&x.b != 0 {
			out = append(out, x.n)
		}
	}
	return strings.Join(out, " ")
}

// netKey turns a wire flow back into a netmon.Key (for naming its service).
func netKey(f *proto.NetFlow) (netmon.Key, bool) {
	pn, ok := netmon.ProtoNumber(f.P)
	if !ok {
		return netmon.Key{}, false
	}
	parse := func(s string) netip.AddrPort {
		if ap, err := netip.ParseAddrPort(s); err == nil {
			return ap
		}
		a, _ := netip.ParseAddr(s)
		return netip.AddrPortFrom(a, 0)
	}
	return netmon.Key{Proto: pn, Local: parse(f.L), Remote: parse(f.R)}, true
}

// netNamer names connections: services, places, blocklists and favourites.
type netNamer struct {
	p      *Panel
	lists  []netListSet
	favs   netFavs
	cache  map[netip.Addr]*netPlace
	server map[int64]string
}

type netPlace struct {
	country, city, org string
	asn                uint
	blocklist          string
}

// netNamer names connections with the blocklists and favourites of accountID, and the names of the
// servers of serversOf (0: every account's).
func (p *Panel) netNamer(ctx context.Context, accountID, serversOf int64) *netNamer {
	n := &netNamer{p: p, lists: p.monLists.forAccount(ctx, p, accountID), favs: p.netFavsOf(ctx, accountID),
		cache: map[netip.Addr]*netPlace{}, server: map[int64]string{}}
	if srvs, err := p.serversOf(ctx, serversOf); err == nil {
		for _, s := range srvs {
			n.server[s.ID] = s.Name
		}
	}
	return n
}

func (n *netNamer) place(a netip.Addr) *netPlace {
	if pl, ok := n.cache[a]; ok {
		return pl
	}
	pl := &netPlace{}
	if netmon.ScopeOf(a) == netmon.ScopePublic {
		if g := n.p.geo.Where(a.String()); g != nil {
			pl.country, pl.city, pl.asn, pl.org = g.Country, g.City, g.ASN, g.Org
		}
	}
	for _, l := range n.lists {
		if l.set.Contains(a) {
			pl.blocklist = l.name
			break
		}
	}
	if len(n.cache) < 100000 {
		n.cache[a] = pl
	}
	return pl
}

func (n *netNamer) view(serverID int64, st *netFlowState) netFlowView {
	f := &st.NetFlow
	v := netFlowView{ServerID: serverID, Server: n.server[serverID], Proto: f.P, Local: f.L, Remote: f.R,
		Name: f.Name, Program: f.Prog, In: f.Total.BI, Out: f.Total.BO, PktIn: f.Total.PI, PktOut: f.Total.PO,
		RateIn: st.rateIn, RateOut: st.rateOut, First: f.First, Last: f.Last, Flags: tcpFlags(f.Flags), ICMP: int(f.ICMP)}
	switch f.By {
	case uint8(netmon.StartedHere):
		v.OpenedBy = "server"
	case uint8(netmon.StartedThere):
		v.OpenedBy = "remote"
	}
	k, ok := netKey(f)
	if !ok {
		v.Scope = "public"
		return v
	}
	v.Ended = k.Proto == netmon.ProtoTCP && f.Flags&(netmon.FlagFIN|netmon.FlagRST) != 0
	v.RemoteIP, v.RemotePort, v.LocalPort = k.Remote.Addr().String(), int(k.Remote.Port()), int(k.Local.Port())
	name, port, warn := netmon.Service(k, netmon.Started(f.By))
	v.Service, v.ServicePort, v.Suspicious = name, int(port), warn
	v.Scope = string(netmon.ScopeOf(k.Remote.Addr()))
	pl := n.place(k.Remote.Addr())
	v.Country, v.City, v.ASN, v.Org, v.Blocklist = pl.country, pl.city, pl.asn, pl.org, pl.blocklist
	v.Favorite = n.favs.host.Contains(k.Remote.Addr()) || (v.Service != "" && n.favs.service[v.Service]) || (v.Program != "" && n.favs.program[v.Program])
	return v
}

// ---------------------------------------------------------------- alerts

// netRule is an alert rule: when a server's traffic passes a threshold, or it talks to a blocklisted
// address or a favourite, an event goes to the timeline (and to notifications: the "network" group).
type netRule struct {
	ID        int64  `json:"id"`
	Name      string `json:"name" doc:"What the alert says it is"`
	Kind      string `json:"kind" doc:"rate (bytes per second over threshold) | packets (packets per second) | data (bytes in a day) | blocklist (an address on an enabled blocklist) | favorite (a favourite host, service or program is active) | suspicious (a port IANA lists unauthorized use of)"`
	ServerID  int64  `json:"server_id" doc:"Only this server; 0 = every server"`
	Threshold int64  `json:"threshold" doc:"rate: bytes per second; packets: packets per second; data: bytes per day"`
	Dir       string `json:"dir" doc:"in | out | both: which traffic counts"`
	Seconds   int    `json:"seconds" doc:"rate and packets: the average over this many seconds (1-600)"`
	Cooldown  int    `json:"cooldown" doc:"Seconds before the same alert may come again (60-86400)"`
	Enabled   bool   `json:"enabled"`
	LastFired int64  `json:"last_fired" doc:"When it last fired (Unix seconds)"`
	CreatedAt int64  `json:"created_at"`
}

var netRuleKinds = []string{"rate", "packets", "data", "blocklist", "favorite", "suspicious"}

func (r *netRule) check() error {
	r.Name = cleanName(r.Name, 64)
	if r.Name == "" {
		return errStatus(400, "give the rule a name")
	}
	if !slices.Contains(netRuleKinds, r.Kind) {
		return errStatus(400, "kind must be one of "+strings.Join(netRuleKinds, ", "))
	}
	switch r.Dir {
	case "":
		r.Dir = "both"
	case "in", "out", "both":
	default:
		return errStatus(400, "dir must be in, out or both")
	}
	switch r.Kind {
	case "rate", "packets", "data":
		if r.Threshold < 1 {
			return errStatus(400, "set a threshold above 0")
		}
	default:
		r.Threshold = 0
	}
	if r.Seconds == 0 {
		r.Seconds = 10
	}
	if r.Seconds < 1 || r.Seconds > netSeriesMax {
		return errStatus(400, fmt.Sprintf("seconds must be 1 to %d", netSeriesMax))
	}
	if r.Cooldown == 0 {
		r.Cooldown = 600
	}
	if r.Cooldown < 60 || r.Cooldown > 86400 {
		return errStatus(400, "cooldown must be 60 to 86400 seconds")
	}
	return nil
}

func (p *Panel) netRulesOf(ctx context.Context, accountID int64) ([]*netRule, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT id, name, kind, server_id, threshold, dir, seconds, cooldown, enabled, last_fired, created_at
		FROM net_rules WHERE account_id = ? ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*netRule{}
	for rows.Next() {
		r := &netRule{}
		var en int
		if err := rows.Scan(&r.ID, &r.Name, &r.Kind, &r.ServerID, &r.Threshold, &r.Dir, &r.Seconds, &r.Cooldown, &en, &r.LastFired, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Enabled = en != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// netAlerts checks a server's rules after a live report.
func (p *Panel) netAlerts(ctx context.Context, srv *Server) {
	rules, err := p.netRulesOf(ctx, srv.AccountID)
	if err != nil {
		return
	}
	var active []*netRule
	needFlows := false
	for _, r := range rules {
		if r.Enabled && (r.ServerID == 0 || r.ServerID == srv.ID) {
			active = append(active, r)
			needFlows = needFlows || flowRule(r.Kind)
		}
	}
	p.mon.setRuleFlows(srv.ID, needFlows) // such a rule needs the connections with every report
	if len(active) == 0 {
		return
	}
	p.mon.mu.Lock()
	s := p.mon.servers[srv.ID]
	var series []proto.NetPoint
	var flows []netFlowState
	if s != nil {
		series = slices.Clone(s.series)
		for _, f := range s.flows {
			if f.seen == s.at.Unix() { // carried something in this report
				flows = append(flows, *f)
			}
		}
	}
	p.mon.mu.Unlock()
	if s == nil {
		return
	}
	var namer *netNamer
	t := now()
	for _, r := range active {
		var msg, what string
		switch r.Kind {
		case "rate", "packets":
			var sum, secs int64
			for i := len(series) - 1; i >= 0 && secs < int64(r.Seconds); i-- {
				c := series[i].NetCounts
				in, out := c.BI, c.BO
				if r.Kind == "packets" {
					in, out = c.PI, c.PO
				}
				sum += dirSum(r.Dir, in, out)
				secs++
			}
			if secs == 0 || sum/secs < r.Threshold {
				continue
			}
			unit := fmtBytes(sum/secs) + "/s"
			if r.Kind == "packets" {
				unit = fmt.Sprintf("%d packets/s", sum/secs)
			}
			msg = fmt.Sprintf("%s: %s - %s %s over %d s", srv.Name, r.Name, dirWord(r.Dir), unit, secs)
		case "data":
			var bi, bo int64
			_ = p.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(bi), 0), COALESCE(SUM(bo), 0) FROM net_minutes WHERE server_id = ? AND t >= ?`,
				srv.ID, dayStart(p, time.Now())).Scan(&bi, &bo)
			if v := dirSum(r.Dir, bi, bo); v < r.Threshold {
				continue
			} else {
				msg = fmt.Sprintf("%s: %s - %s %s today", srv.Name, r.Name, dirWord(r.Dir), fmtBytes(v))
				what = p.dayKey(time.Now())
			}
		case "blocklist", "favorite", "suspicious":
			if namer == nil {
				namer = p.netNamer(ctx, srv.AccountID, srv.AccountID)
			}
			var hits []string
			for i := range flows {
				v := namer.view(srv.ID, &flows[i])
				hit := ""
				switch {
				case r.Kind == "blocklist" && v.Blocklist != "":
					hit = fmt.Sprintf("%s (%s)", v.RemoteIP, v.Blocklist)
				case r.Kind == "favorite" && v.Favorite:
					hit = nz(v.Name, v.RemoteIP)
				case r.Kind == "suspicious" && v.Suspicious:
					hit = fmt.Sprintf("%s port %d (%s)", v.RemoteIP, v.ServicePort, v.Service)
				}
				if hit != "" && !slices.Contains(hits, hit) {
					hits = append(hits, hit)
				}
			}
			if len(hits) == 0 {
				continue
			}
			slices.Sort(hits)
			what = strings.Join(hits, ",")
			shown := hits
			if len(shown) > 3 {
				shown = append(slices.Clone(shown[:3]), fmt.Sprintf("%d more", len(hits)-3))
			}
			msg = fmt.Sprintf("%s: %s - %s", srv.Name, r.Name, strings.Join(shown, ", "))
		}
		key := fmt.Sprintf("%d|%d|%s", r.ID, srv.ID, what)
		p.mon.mu.Lock()
		last := p.mon.fired[key]
		if t-last < int64(r.Cooldown) {
			p.mon.mu.Unlock()
			continue
		}
		p.mon.fired[key] = t
		if len(p.mon.fired) > 10000 {
			for k, v := range p.mon.fired {
				if t-v > 86400 {
					delete(p.mon.fired, k)
				}
			}
		}
		p.mon.mu.Unlock()
		p.event(srv.AccountID, "warn", "net_alert", srv.ID, 0, 0, msg, map[string]any{"rule": r.ID, "kind": r.Kind})
		if _, err := p.db.ExecContext(ctx, `UPDATE net_rules SET last_fired = ? WHERE id = ?`, t, r.ID); err != nil {
			slog.Error("net rule", "err", err)
		}
	}
}

func dirSum(dir string, in, out int64) int64 {
	switch dir {
	case "in":
		return in
	case "out":
		return out
	}
	return in + out
}

func dirWord(dir string) string {
	switch dir {
	case "in":
		return "in"
	case "out":
		return "out"
	}
	return "in and out"
}

func dayStart(p *Panel, t time.Time) int64 {
	loc, err := time.LoadLocation(p.settings().Timezone)
	if err != nil {
		loc = time.UTC
	}
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc).Unix()
}

// ---------------------------------------------------------------- blocklists and favourites

type netListSet struct {
	id   int64
	name string
	set  *netmon.Set
}

// netListCache keeps the parsed blocklists per account; a change to a list drops it.
type netListCache struct {
	mu   sync.Mutex
	sets map[int64][]netListSet
}

func (c *netListCache) forAccount(ctx context.Context, p *Panel, accountID int64) []netListSet {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.sets[accountID]; ok {
		return s
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id, name, entries FROM net_lists WHERE account_id = ? AND enabled = 1 ORDER BY id`, accountID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []netListSet
	for rows.Next() {
		var l netListSet
		var entries string
		if rows.Scan(&l.id, &l.name, &entries) != nil {
			continue
		}
		ps, _, _ := netmon.ParseList(strings.NewReader(entries))
		l.set = netmon.NewSet(ps)
		out = append(out, l)
	}
	if c.sets == nil {
		c.sets = map[int64][]netListSet{}
	}
	c.sets[accountID] = out
	return out
}

func (c *netListCache) forget(accountID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sets, accountID)
}

type netFavs struct {
	host    *netmon.Set
	service map[string]bool
	program map[string]bool
}

func (p *Panel) netFavsOf(ctx context.Context, accountID int64) netFavs {
	f := netFavs{service: map[string]bool{}, program: map[string]bool{}}
	rows, err := p.db.QueryContext(ctx, `SELECT kind, value FROM net_favorites WHERE account_id = ?`, accountID)
	if err != nil {
		f.host = netmon.NewSet(nil)
		return f
	}
	defer rows.Close()
	var hosts []netip.Prefix
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		switch k {
		case "host":
			if ps, ok := netmon.ParseEntry(v); ok {
				hosts = append(hosts, ps...)
			}
		case "service":
			f.service[v] = true
		case "program":
			f.program[v] = true
		}
	}
	f.host = netmon.NewSet(hosts)
	return f
}

// ---------------------------------------------------------------- shared helpers

// sortFlows orders connections by a column the UI offers.
func sortFlows(list []netFlowView, by string) {
	slices.SortFunc(list, func(a, b netFlowView) int {
		switch by {
		case "bytes":
			return cmp.Compare(b.In+b.Out, a.In+a.Out)
		case "packets":
			return cmp.Compare(b.PktIn+b.PktOut, a.PktIn+a.PktOut)
		case "first":
			return cmp.Compare(b.First, a.First)
		case "last":
			return cmp.Compare(b.Last, a.Last)
		default: // rate now, then bytes
			if c := cmp.Compare(b.RateIn+b.RateOut, a.RateIn+a.RateOut); c != 0 {
				return c
			}
			return cmp.Compare(b.In+b.Out, a.In+a.Out)
		}
	})
}
