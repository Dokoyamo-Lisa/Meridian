package panel

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
)

// ---------------------------------------------------------------- what is happening now

type netServerState struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	Online    bool             `json:"online"`
	Supported bool             `json:"supported" doc:"Its agent runs the network monitor (1.6.3 and later)"`
	On        bool             `json:"on" doc:"The monitor watches this server"`
	Error     string           `json:"error,omitempty" doc:"Why it does not watch, in plain words"`
	Ifaces    []proto.NetIface `json:"ifaces"`
	Open      int              `json:"open" doc:"Connections the server tracks now"`
	Packets   uint64           `json:"packets" doc:"Packets read since the monitor started"`
	Drops     uint64           `json:"drops" doc:"Packets the capture lost because the server was busy - the traffic itself is never touched"`
	Since     int64            `json:"since"`
	Memory    int64            `json:"memory" doc:"About how much memory its connection table takes"`
	At        int64            `json:"at" doc:"When it last reported (Unix seconds)"`
	RateIn    float64          `json:"rate_in" doc:"Bytes per second to the server now"`
	RateOut   float64          `json:"rate_out"`
	Conf      netServerConf    `json:"conf"`
}

type netOverview struct {
	Servers   []netServerState `json:"servers"`
	Series    []proto.NetPoint `json:"series" doc:"The last ten minutes, second by second, of the servers asked for together"`
	Total     proto.NetCounts  `json:"total" doc:"What the series holds"`
	Domains   []netUseView     `json:"domains" doc:"The busiest sites by name (reverse DNS, folded like often visited sites: key the site, label one of its names)"`
	ASNs      []netUseView     `json:"asns" doc:"The busiest networks: key the autonomous system number (0 unknown), label its owner"`
	Hosts     []netUseView     `json:"hosts" doc:"The busiest remote addresses of the connections in the live view"`
	Services  []netUseView     `json:"services"`
	Programs  []netUseView     `json:"programs"`
	Countries []netUseView     `json:"countries"`
	Protos    []netUseView     `json:"protos"`
	Scopes    []netUseView     `json:"scopes" doc:"public, local, loopback, multicast"`
	Flagged   int              `json:"flagged" doc:"Connections to blocklisted addresses now"`
}

// monServers are the servers a request covers: one (?server=) or all of the account's.
func (p *Panel) monServers(r *http.Request, a *Account) ([]*Server, error) {
	if v := r.URL.Query().Get("server"); v != "" && v != "0" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, errStatus(400, "server must be a number")
		}
		s, err := p.ownServer(r.Context(), a, id)
		if err != nil {
			return nil, err
		}
		return []*Server{s}, nil
	}
	list, err := p.serversOf(r.Context(), scopeAccount(r, a))
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, s := range list {
		if s.DeletedAt == 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// snapshot copies what the live view holds of some servers.
func (n *monStore) snapshot(ids []int64) (map[int64]proto.NetLive, map[int64]time.Time, []proto.NetPoint, map[int64][]netFlowState) {
	n.mu.Lock()
	defer n.mu.Unlock()
	lives, ats, flows := map[int64]proto.NetLive{}, map[int64]time.Time{}, map[int64][]netFlowState{}
	sum := map[int64]*proto.NetCounts{}
	for _, id := range ids {
		s := n.servers[id]
		if s == nil {
			continue
		}
		lives[id], ats[id] = s.live, s.at
		for _, pt := range s.series {
			c := sum[pt.T]
			if c == nil {
				c = &proto.NetCounts{}
				sum[pt.T] = c
			}
			c.Add(pt.NetCounts)
		}
		list := make([]netFlowState, 0, len(s.flows))
		for _, f := range s.flows {
			list = append(list, *f)
		}
		flows[id] = list
	}
	var series []proto.NetPoint
	for t, c := range sum {
		series = append(series, proto.NetPoint{T: t, NetCounts: *c})
	}
	slices.SortFunc(series, func(a, b proto.NetPoint) int { return cmp.Compare(a.T, b.T) })
	if cut := time.Now().Unix() - netSeriesMax; len(series) > 0 && series[0].T < cut {
		i, _ := slices.BinarySearchFunc(series, cut, func(p proto.NetPoint, t int64) int { return cmp.Compare(p.T, t) })
		series = series[i:]
	}
	return lives, ats, series, flows
}

func (p *Panel) apiNetOverview(w http.ResponseWriter, r *http.Request, a *Account) error {
	servers, err := p.monServers(r, a)
	if err != nil {
		return err
	}
	ids := make([]int64, len(servers))
	for i, s := range servers {
		ids[i] = s.ID
	}
	p.mon.watch(ids, time.Now()) // their agents send the connections while this is open
	lives, ats, series, flows := p.mon.snapshot(ids)
	out := netOverview{Servers: []netServerState{}, Series: series}
	if out.Series == nil {
		out.Series = []proto.NetPoint{}
	}
	for _, pt := range series {
		out.Total.Add(pt.NetCounts)
	}
	set := p.settings()
	for _, s := range servers {
		st := netServerState{ID: s.ID, Name: s.Name, Online: s.Online, Supported: s.caps().NetMon, Ifaces: []proto.NetIface{},
			Conf: p.netServerConf(r.Context(), s.ID)}
		if l, ok := lives[s.ID]; ok {
			st.On, st.Error, st.Open, st.Packets, st.Drops, st.Since, st.Memory = l.On, l.Error, l.Open, l.Packets, l.Drops, l.Since, l.Memory
			if l.Ifaces != nil {
				st.Ifaces = l.Ifaces
			}
			st.At = ats[s.ID].Unix()
		}
		if !set.NetMonitor && st.Error == "" {
			st.Error = "the network monitor is off in Settings"
		} else if !st.Supported && s.FirstSeenAt > 0 {
			st.Error = "its agent is older than 1.6.3 - upgrade the agent to watch this server"
		}
		for _, f := range flows[s.ID] {
			st.RateIn += f.rateIn
			st.RateOut += f.rateOut
		}
		out.Servers = append(out.Servers, st)
	}
	namer := p.netNamer(r.Context(), a.ID, scopeAccount(r, a))
	hosts, svcs, progs, countries, protos, scopes := map[string]*netUseView{}, map[string]*netUseView{}, map[string]*netUseView{},
		map[string]*netUseView{}, map[string]*netUseView{}, map[string]*netUseView{}
	domains, asns := map[string]*netUseView{}, map[string]*netUseView{}
	recent := time.Now().Add(-netSeriesMax * time.Second).UnixMilli()
	for id, list := range flows {
		for i := range list {
			if list[i].Last < recent {
				continue
			}
			v := namer.view(id, &list[i])
			addUse(hosts, v.RemoteIP, v, func(u *netUseView) {
				u.Label, u.Country = nz(v.Name, v.Org), v.Country
				if v.Blocklist != "" {
					u.Flag = v.Blocklist
				}
			})
			sk := v.Proto
			if v.ServicePort > 0 {
				sk += "/" + strconv.Itoa(v.ServicePort)
			}
			addUse(svcs, sk, v, func(u *netUseView) { u.Label = v.Service })
			addUse(progs, nz(v.Program, "?"), v, nil)
			if v.Scope == "public" {
				addUse(countries, nz(v.Country, "--"), v, func(u *netUseView) { u.Country = v.Country })
				addUse(asns, strconv.FormatUint(uint64(v.ASN), 10), v, func(u *netUseView) { u.Label, u.Country = v.Org, v.Country })
			}
			if v.Name != "" {
				addUse(domains, siteOf(v.Name), v, func(u *netUseView) { u.Label, u.Country = v.Name, v.Country })
			}
			addUse(protos, v.Proto, v, nil)
			addUse(scopes, v.Scope, v, nil)
			if v.Blocklist != "" {
				out.Flagged++
			}
		}
	}
	out.Hosts, out.Services, out.Programs = topUses(hosts, 50), topUses(svcs, 50), topUses(progs, 50)
	out.Countries, out.Protos, out.Scopes = topUses(countries, 100), topUses(protos, 16), topUses(scopes, 4)
	out.Domains, out.ASNs = topUses(domains, 50), topUses(asns, 50)
	writeJSON(w, http.StatusOK, out)
	return nil
}

func addUse(m map[string]*netUseView, k string, v netFlowView, set func(*netUseView)) {
	if k == "" {
		return
	}
	u := m[k]
	if u == nil {
		if len(m) >= 50000 {
			return
		}
		u = &netUseView{Key: k}
		m[k] = u
		if set != nil {
			set(u)
		}
	}
	u.Conns++
	u.In += v.In
	u.Out += v.Out
	u.PktIn += v.PktIn
	u.PktOut += v.PktOut
}

type netFlowList struct {
	Rows  []netFlowView `json:"rows"`
	Total int           `json:"total" doc:"Connections that match, before limit"`
}

// apiNetFlows lists the connections of the live view (the last hour), filtered and sorted.
func (p *Panel) apiNetFlows(w http.ResponseWriter, r *http.Request, a *Account) error {
	servers, err := p.monServers(r, a)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	offset, limit := pageParams(r, 500, 5000)
	ids := make([]int64, len(servers))
	for i, s := range servers {
		ids[i] = s.ID
	}
	p.mon.watch(ids, time.Now()) // their agents send the connections while this is open
	_, _, _, flows := p.mon.snapshot(ids)
	namer := p.netNamer(r.Context(), a.ID, scopeAccount(r, a))
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	proto, scope, flag := q.Get("proto"), q.Get("scope"), q.Get("flag")
	program, service, country := q.Get("program"), q.Get("service"), strings.ToUpper(q.Get("country"))
	active := q.Get("active") == "1"
	var port int
	if v := q.Get("port"); v != "" {
		port, _ = strconv.Atoi(v)
	}
	out := netFlowList{Rows: []netFlowView{}}
	for id, list := range flows {
		for i := range list {
			v := namer.view(id, &list[i])
			switch {
			case proto != "" && v.Proto != proto,
				scope != "" && v.Scope != scope,
				program != "" && v.Program != program,
				service != "" && v.Service != service,
				country != "" && v.Country != country,
				port > 0 && v.LocalPort != port && v.RemotePort != port,
				active && v.RateIn+v.RateOut == 0,
				flag == "blocklist" && v.Blocklist == "",
				flag == "favorite" && !v.Favorite,
				flag == "suspicious" && !v.Suspicious:
				continue
			}
			if text != "" && !strings.Contains(strings.ToLower(v.Remote+" "+v.Local+" "+v.Name+" "+siteOf(v.Name)+" "+v.Org+" AS"+strconv.FormatUint(uint64(v.ASN), 10)+" "+
				v.Program+" "+v.Service+" "+v.Country+" "+v.Server), text) {
				continue
			}
			out.Rows = append(out.Rows, v)
		}
	}
	out.Total = len(out.Rows)
	sortFlows(out.Rows, q.Get("sort"))
	out.Rows = pageOf(out.Rows, offset, limit)
	writeJSON(w, http.StatusOK, out)
	return nil
}

// ---------------------------------------------------------------- history

type netHistory struct {
	Rows  []netUseView    `json:"rows"`
	Total proto.NetCounts `json:"total" doc:"Everything in the period (from the per-minute counts)"`
}

func (p *Panel) apiNetHistory(w http.ResponseWriter, r *http.Request, a *Account) error {
	servers, err := p.monServers(r, a)
	if err != nil {
		return err
	}
	if len(servers) == 0 {
		writeJSON(w, http.StatusOK, netHistory{Rows: []netUseView{}})
		return nil
	}
	set := p.settings()
	days := daysParam(r, 1, set.NetRetention)
	from := p.dayKey(time.Now().AddDate(0, 0, -(days - 1)))
	in, args := serverIn(servers)
	by := r.URL.Query().Get("by")
	text := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	namer := p.netNamer(r.Context(), a.ID, scopeAccount(r, a))
	out := netHistory{Rows: []netUseView{}}
	var rows *sql.Rows
	switch by {
	case "", "hosts", "countries", "asns", "domains":
		rows, err = p.db.QueryContext(r.Context(), `SELECT ip, MAX(name), SUM(conns), SUM(bi), SUM(bo), SUM(pi), SUM(po) FROM net_hosts
			WHERE server_id IN (`+in+`) AND day >= ? GROUP BY ip ORDER BY SUM(bi) + SUM(bo) DESC LIMIT 20000`, append(args, from)...)
	case "services", "programs", "protos":
		kind := map[string]string{"services": "service", "programs": "program", "protos": "proto"}[by]
		rows, err = p.db.QueryContext(r.Context(), `SELECT key, '', SUM(conns), SUM(bi), SUM(bo), SUM(pi), SUM(po) FROM net_use
			WHERE server_id IN (`+in+`) AND day >= ? AND kind = ? GROUP BY key ORDER BY SUM(bi) + SUM(bo) DESC LIMIT 5000`, append(args, from, kind)...)
	default:
		return errStatus(400, "by must be domains, hosts, countries, asns, services, programs or protos")
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	groups := map[string]*netUseView{}
	for rows.Next() {
		var u netUseView
		var name string
		if err := rows.Scan(&u.Key, &name, &u.Conns, &u.In, &u.Out, &u.PktIn, &u.PktOut); err != nil {
			return err
		}
		switch by {
		case "", "hosts":
			if a, err := netip.ParseAddr(u.Key); err == nil {
				pl := namer.place(a)
				u.Country, u.Label = pl.country, nz(name, pl.org)
				if pl.blocklist != "" {
					u.Flag = pl.blocklist
				} else if namer.favs.host.Contains(a) {
					u.Flag = "favorite"
				}
			}
			if text != "" && !strings.Contains(strings.ToLower(u.Key+" "+u.Label+" "+u.Country), text) {
				continue
			}
			if len(out.Rows) < 1000 {
				out.Rows = append(out.Rows, u)
			}
		case "domains": // the sites the names belong to; addresses without a name are under asns
			if name == "" {
				continue
			}
			k := siteOf(name)
			g := groups[k]
			if g == nil {
				g = &netUseView{Key: k, Label: name}
				if a, err := netip.ParseAddr(u.Key); err == nil {
					g.Country = namer.place(a).country
				}
				groups[k] = g
			}
			g.Conns += u.Conns
			g.In += u.In
			g.Out += u.Out
			g.PktIn += u.PktIn
			g.PktOut += u.PktOut
		case "countries", "asns":
			a, err := netip.ParseAddr(u.Key)
			if err != nil {
				continue
			}
			pl := namer.place(a)
			k, label := nz(pl.country, "--"), ""
			if by == "asns" {
				k, label = "0", "unknown"
				if pl.asn > 0 {
					k, label = strconv.FormatUint(uint64(pl.asn), 10), pl.org
				}
			}
			g := groups[k]
			if g == nil {
				g = &netUseView{Key: k, Label: label, Country: pl.country}
				groups[k] = g
			}
			g.Conns += u.Conns
			g.In += u.In
			g.Out += u.Out
			g.PktIn += u.PktIn
			g.PktOut += u.PktOut
		default:
			if by == "services" {
				u.Label = serviceLabel(u.Key)
			}
			if text != "" && !strings.Contains(strings.ToLower(u.Key+" "+u.Label), text) {
				continue
			}
			out.Rows = append(out.Rows, u)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(groups) > 0 {
		out.Rows = topUses(groups, 1000)
		if text != "" {
			out.Rows = slices.DeleteFunc(out.Rows, func(u netUseView) bool {
				return !strings.Contains(strings.ToLower(u.Key+" "+u.Label+" "+u.Country), text)
			})
		}
	}
	cut := time.Now().AddDate(0, 0, -(days - 1))
	_ = p.db.QueryRowContext(r.Context(), `SELECT COALESCE(SUM(bi), 0), COALESCE(SUM(bo), 0), COALESCE(SUM(pi), 0), COALESCE(SUM(po), 0)
		FROM net_minutes WHERE server_id IN (`+in+`) AND t >= ?`, append(args, dayStart(p, cut))...).Scan(&out.Total.BI, &out.Total.BO, &out.Total.PI, &out.Total.PO)
	writeJSON(w, http.StatusOK, out)
	return nil
}

func serverIn(servers []*Server) (string, []any) {
	marks := make([]string, len(servers))
	args := make([]any, len(servers))
	for i, s := range servers {
		marks[i], args[i] = "?", s.ID
	}
	return strings.Join(marks, ", "), args
}

type netMinutes struct {
	Step   int64            `json:"step" doc:"Seconds per point"`
	Points []proto.NetPoint `json:"points"`
}

// apiNetMinutes is the traffic history for a chart: per minute, or per larger step for long periods.
func (p *Panel) apiNetMinutes(w http.ResponseWriter, r *http.Request, a *Account) error {
	servers, err := p.monServers(r, a)
	if err != nil {
		return err
	}
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if hours < 1 {
		hours = 24
	}
	hours = min(hours, p.settings().NetRetention*24)
	out := netMinutes{Step: max(60, int64(hours)*3600/720/60*60), Points: []proto.NetPoint{}}
	if len(servers) == 0 {
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	in, args := serverIn(servers)
	from := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	rows, err := p.db.QueryContext(r.Context(), `SELECT t, bi, bo, pi, po FROM net_minutes WHERE server_id IN (`+in+`) AND t >= ? ORDER BY t`, append(args, from)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	idx := map[int64]int{}
	for rows.Next() {
		var t int64
		var c proto.NetCounts
		if err := rows.Scan(&t, &c.BI, &c.BO, &c.PI, &c.PO); err != nil {
			return err
		}
		t -= t % out.Step
		if i, ok := idx[t]; ok {
			out.Points[i].Add(c)
		} else {
			idx[t] = len(out.Points)
			out.Points = append(out.Points, proto.NetPoint{T: t, NetCounts: c})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// ---------------------------------------------------------------- a server's monitor settings

func (p *Panel) apiPutServerNetmon(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	srv, err := p.ownServer(r.Context(), a, id)
	if err != nil {
		return err
	}
	var in netServerConf
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.Ifaces == nil {
		in.Ifaces = []string{}
	}
	if err := in.check(); err != nil {
		return err
	}
	b, _ := json.Marshal(in)
	if _, err := p.db.Exec1(`INSERT INTO net_servers (server_id, conf) VALUES (?, ?) ON CONFLICT(server_id) DO UPDATE SET conf = excluded.conf`,
		srv.ID, string(b)); err != nil {
		return err
	}
	p.touchServers(srv.ID)
	writeJSON(w, http.StatusOK, in)
	return nil
}

// ---------------------------------------------------------------- blocklists

type netList struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Count     int    `json:"count" doc:"Address ranges in the list"`
	Enabled   bool   `json:"enabled"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

type netListInput struct {
	Name    *string `json:"name" doc:"What to call it"`
	Text    *string `json:"text" doc:"The list: one address, CIDR range or first-last range per line; # and ; start comments (published blocklists can be pasted as they are). Replaces what the list held"`
	Enabled *bool   `json:"enabled"`
}

type netListResult struct {
	netList
	Skipped int `json:"skipped" doc:"Lines that held no address"`
}

const (
	netListMax     = 20      // blocklists per account
	netListMaxText = 8 << 20 // the largest list text
)

func (p *Panel) apiNetLists(w http.ResponseWriter, r *http.Request, a *Account) error {
	rows, err := p.db.QueryContext(r.Context(), `SELECT id, name, count, enabled, created_at, updated_at FROM net_lists WHERE account_id = ? ORDER BY id`, a.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []netList{}
	for rows.Next() {
		var l netList
		var en int
		if err := rows.Scan(&l.ID, &l.Name, &l.Count, &en, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return err
		}
		l.Enabled = en != 0
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func parseListText(text string) (entries string, count, bad int, err error) {
	if len(text) > netListMaxText {
		return "", 0, 0, errStatus(http.StatusRequestEntityTooLarge, fmt.Sprintf("the list is larger than %d MB - split it", netListMaxText>>20))
	}
	ps, bad, err := netmon.ParseList(strings.NewReader(text))
	if err != nil {
		return "", 0, 0, errStatus(400, err.Error())
	}
	if len(ps) == 0 {
		return "", 0, bad, errStatus(400, "the list holds no address - one address or range per line")
	}
	set := netmon.NewSet(ps)
	var b strings.Builder
	for _, pf := range set.Prefixes() {
		b.WriteString(pf.String())
		b.WriteByte('\n')
	}
	return b.String(), set.Len(), bad, nil
}

func (p *Panel) apiCreateNetList(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in netListInput
	if err := readJSONMax(r, &in, netListMaxText+4096); err != nil {
		return err
	}
	if in.Name == nil || in.Text == nil {
		return errStatus(400, "give the list a name and its addresses")
	}
	name := cleanName(*in.Name, 64)
	if name == "" {
		return errStatus(400, "give the list a name")
	}
	var n int
	_ = p.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM net_lists WHERE account_id = ?`, a.ID).Scan(&n)
	if n >= netListMax {
		return errStatus(http.StatusConflict, fmt.Sprintf("at most %d blocklists - remove one first", netListMax))
	}
	entries, count, bad, err := parseListText(*in.Text)
	if err != nil {
		return err
	}
	t := now()
	res, err := p.db.Exec1(`INSERT INTO net_lists (account_id, name, entries, count, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?)`,
		a.ID, name, entries, count, t, t)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	p.monLists.forget(a.ID)
	writeJSON(w, http.StatusCreated, netListResult{netList: netList{ID: id, Name: name, Count: count, Enabled: true, CreatedAt: t, UpdatedAt: t}, Skipped: bad})
	return nil
}

func (p *Panel) apiUpdateNetList(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var l netList
	var en int
	err = p.db.QueryRowContext(r.Context(), `SELECT id, name, count, enabled, created_at, updated_at FROM net_lists WHERE id = ? AND account_id = ?`, id, a.ID).
		Scan(&l.ID, &l.Name, &l.Count, &en, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	l.Enabled = en != 0
	var in netListInput
	if err := readJSONMax(r, &in, netListMaxText+4096); err != nil {
		return err
	}
	res := netListResult{}
	l.UpdatedAt = now()
	if in.Name != nil {
		if l.Name = cleanName(*in.Name, 64); l.Name == "" {
			return errStatus(400, "give the list a name")
		}
	}
	if in.Enabled != nil {
		l.Enabled = *in.Enabled
	}
	if in.Text != nil {
		entries, count, bad, err := parseListText(*in.Text)
		if err != nil {
			return err
		}
		l.Count, res.Skipped = count, bad
		if _, err := p.db.Exec1(`UPDATE net_lists SET entries = ? WHERE id = ?`, entries, id); err != nil {
			return err
		}
	}
	if _, err := p.db.Exec1(`UPDATE net_lists SET name = ?, count = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		l.Name, l.Count, boolInt(l.Enabled), l.UpdatedAt, id); err != nil {
		return err
	}
	p.monLists.forget(a.ID)
	res.netList = l
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (p *Panel) apiDeleteNetList(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	res, err := p.db.Exec1(`DELETE FROM net_lists WHERE id = ? AND account_id = ?`, id, a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	p.monLists.forget(a.ID)
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------- favourites

type netFavorite struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind" doc:"host (an address or range) | service (a service's name, like https) | program"`
	Value     string `json:"value"`
	Note      string `json:"note"`
	CreatedAt int64  `json:"created_at"`
}

const netFavMax = 500

// ianaNameRE: a service's name as IANA writes them (https, ms-sql-s ...)
var ianaNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9.+_-]{0,31}$`)

func (p *Panel) apiNetFavorites(w http.ResponseWriter, r *http.Request, a *Account) error {
	rows, err := p.db.QueryContext(r.Context(), `SELECT id, kind, value, note, created_at FROM net_favorites WHERE account_id = ? ORDER BY kind, value`, a.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []netFavorite{}
	for rows.Next() {
		var f netFavorite
		if err := rows.Scan(&f.ID, &f.Kind, &f.Value, &f.Note, &f.CreatedAt); err != nil {
			return err
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (p *Panel) apiAddNetFavorite(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in netFavorite
	if err := readJSON(r, &in); err != nil {
		return err
	}
	in.Value = strings.TrimSpace(in.Value)
	switch in.Kind {
	case "host":
		ps, ok := netmon.ParseEntry(in.Value)
		if !ok || len(ps) != 1 {
			return errStatus(400, "a favourite host is an address or a range like 10.0.0.0/8")
		}
		in.Value = ps[0].String()
		if ps[0].IsSingleIP() {
			in.Value = ps[0].Addr().String()
		}
	case "service":
		in.Value = strings.ToLower(in.Value)
		if !ianaNameRE.MatchString(in.Value) {
			return errStatus(400, "a favourite service is a service's name, like https or ssh")
		}
	case "program":
		v, ok := cleanUseKey("program", in.Value)
		if !ok {
			return errStatus(400, "a favourite program is its name, like xray or sshd")
		}
		in.Value = v
	default:
		return errStatus(400, "kind must be host, service or program")
	}
	in.Note = cleanNote(in.Note, 200)
	var n int
	_ = p.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM net_favorites WHERE account_id = ?`, a.ID).Scan(&n)
	if n >= netFavMax {
		return errStatus(http.StatusConflict, fmt.Sprintf("at most %d favourites - remove one first", netFavMax))
	}
	in.CreatedAt = now()
	res, err := p.db.Exec1(`INSERT INTO net_favorites (account_id, kind, value, note, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(account_id, kind, value) DO UPDATE SET note = excluded.note`, a.ID, in.Kind, in.Value, in.Note, in.CreatedAt)
	if err != nil {
		return err
	}
	in.ID, _ = res.LastInsertId()
	writeJSON(w, http.StatusCreated, in)
	return nil
}

func (p *Panel) apiDeleteNetFavorite(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	res, err := p.db.Exec1(`DELETE FROM net_favorites WHERE id = ? AND account_id = ?`, id, a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

// ---------------------------------------------------------------- alert rules

const netRuleMax = 50

func (p *Panel) apiNetRules(w http.ResponseWriter, r *http.Request, a *Account) error {
	list, err := p.netRulesOf(r.Context(), a.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (p *Panel) ruleServerOK(ctx context.Context, a *Account, id int64) error {
	if id == 0 {
		return nil
	}
	_, err := p.ownServer(ctx, a, id)
	return err
}

func (p *Panel) apiCreateNetRule(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in netRule
	if err := readJSON(r, &in); err != nil {
		return err
	}
	in.Enabled = true
	if err := in.check(); err != nil {
		return err
	}
	if err := p.ruleServerOK(r.Context(), a, in.ServerID); err != nil {
		return err
	}
	list, err := p.netRulesOf(r.Context(), a.ID)
	if err != nil {
		return err
	}
	if len(list) >= netRuleMax {
		return errStatus(http.StatusConflict, fmt.Sprintf("at most %d alert rules - remove one first", netRuleMax))
	}
	in.CreatedAt = now()
	res, err := p.db.Exec1(`INSERT INTO net_rules (account_id, name, kind, server_id, threshold, dir, seconds, cooldown, enabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`, a.ID, in.Name, in.Kind, in.ServerID, in.Threshold, in.Dir, in.Seconds, in.Cooldown, in.CreatedAt)
	if err != nil {
		return err
	}
	in.ID, _ = res.LastInsertId()
	writeJSON(w, http.StatusCreated, in)
	return nil
}

func (p *Panel) apiUpdateNetRule(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	list, err := p.netRulesOf(r.Context(), a.ID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(x *netRule) bool { return x.ID == id })
	if i < 0 {
		return errNotFound
	}
	rule := *list[i]
	if err := readJSON(r, &rule); err != nil {
		return err
	}
	rule.ID = id
	if err := rule.check(); err != nil {
		return err
	}
	if err := p.ruleServerOK(r.Context(), a, rule.ServerID); err != nil {
		return err
	}
	if _, err := p.db.Exec1(`UPDATE net_rules SET name = ?, kind = ?, server_id = ?, threshold = ?, dir = ?, seconds = ?, cooldown = ?, enabled = ?
		WHERE id = ?`, rule.Name, rule.Kind, rule.ServerID, rule.Threshold, rule.Dir, rule.Seconds, rule.Cooldown, boolInt(rule.Enabled), id); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, rule)
	return nil
}

func (p *Panel) apiDeleteNetRule(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	res, err := p.db.Exec1(`DELETE FROM net_rules WHERE id = ? AND account_id = ?`, id, a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}
