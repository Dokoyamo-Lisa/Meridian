package panel

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"meridian/internal/proto"
)

// Users register their own addresses - po0's way. On a server where the supervisor turned it on
// (ServerAllow.Users, the server's page), the protocols, WireGuard and forwards take new connections
// only from addresses the users registered, besides the IP allowlist's and the panel's own. Other
// servers, SSH, the agents' link to the panel and the panel's own ports are not affected.
//
//   - A user registers the address they are on: from their own page ("Add my current address"), or
//     from their proxy app - a Loon plugin, a Surge or Shadowrocket module - with their personal key,
//     which does it by itself when the network changes. The apps reach the panel directly, never
//     through the proxy, and an address that is one of the account's servers is refused (the request
//     came through a proxy).
//   - An IPv6 address registers its /64: phones change their IPv6 address often within it.
//   - Each user registers up to reg_ips addresses (theirs, or their plan's; 3 by default, up to 30).
//     When they are all taken, the one seen longest ago makes way. An address already registered is
//     confirmed (seen now); a new one at most once a minute per user.
//   - Each user's addresses are theirs: registering, confirming and removing never touch another
//     user's.

const (
	regIPsDefault = 3
	regIPsMax     = 30
	regEvery      = time.Minute // a new address per user at most this often
)

// RegisteredIP is one address a user registered.
type RegisteredIP struct {
	Addr    string `json:"addr" doc:"An IPv4 address, or the /64 of an IPv6 one"`
	Created int64  `json:"created" doc:"When it was registered"`
	Seen    int64  `json:"seen" doc:"When it was last registered or confirmed: the oldest makes way when all are taken"`
	Via     string `json:"via" doc:"page (the user's page), app (a proxy app with the personal key) or panel (the supervisor)"`
}

// regAddr is the address a user registers for ip: the address itself (IPv4), or its /64 (IPv6).
func regAddr(ip netip.Addr) string {
	ip = ip.Unmap()
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}

// userIPs are a user's registered addresses, the newest first.
func (p *Panel) userIPs(ctx context.Context, subID int64) ([]RegisteredIP, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT addr, created_at, seen_at, via FROM user_ips WHERE sub_id = ? ORDER BY seen_at DESC, addr`, subID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RegisteredIP{}
	for rows.Next() {
		var r RegisteredIP
		if err := rows.Scan(&r.Addr, &r.Created, &r.Seen, &r.Via); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// viaServer: the address is one of the account's servers - a registration that came through a proxy,
// which would let everyone using that server in.
func (p *Panel) viaServer(ctx context.Context, accountID int64, ip netip.Addr) bool {
	servers, err := p.serversOf(ctx, accountID)
	if err != nil {
		return false
	}
	for _, s := range servers {
		for _, a := range p.currentAddrs(ctx, s) {
			if x, err := netip.ParseAddr(a); err == nil && x.Unmap() == ip.Unmap() {
				return true
			}
		}
	}
	return false
}

type regResult struct {
	Addr    string `json:"addr" doc:"The address registered: an IPv4 address, or the /64 of an IPv6 one"`
	Added   bool   `json:"added" doc:"It is new; false = it was registered already and is confirmed"`
	Removed string `json:"removed" doc:"The address that made way, seen longest ago (empty when none did)"`
	Limit   int    `json:"limit" doc:"How many addresses this user may register"`
}

// registerUserIP registers ip for user s (via: page, app or panel).
func (p *Panel) registerUserIP(ctx context.Context, s *Sub, ip netip.Addr, via string) (regResult, error) {
	ip = ip.Unmap()
	if !publicAddr(ip) {
		return regResult{}, errStatus(http.StatusBadRequest, fmt.Sprintf("%s is not a public address - register from the network you use the internet from", ip))
	}
	if p.viaServer(ctx, s.AccountID, ip) {
		return regResult{}, errStatus(http.StatusBadRequest, "this came through one of the servers, not from your own network - let the app reach the panel directly (the plugin and module do), or turn the proxy off for a moment and try again")
	}
	addr, t := regAddr(ip), now()
	limit := s.regLimit()
	res := regResult{Addr: addr, Limit: limit}
	err := p.db.Write(ctx, func(tx *sql.Tx) error {
		var seen int64
		err := tx.QueryRow(`SELECT seen_at FROM user_ips WHERE sub_id = ? AND addr = ?`, s.ID, addr).Scan(&seen)
		if err == nil {
			_, err = tx.Exec(`UPDATE user_ips SET seen_at = ?, via = ? WHERE sub_id = ? AND addr = ?`, t, via, s.ID, addr)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !p.limiter.allow(fmt.Sprintf("regip:%d", s.ID), 1, regEvery) {
			return errStatus(http.StatusTooManyRequests, "one new address a minute - try again in a minute")
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM user_ips WHERE sub_id = ?`, s.ID).Scan(&n); err != nil {
			return err
		}
		for ; n >= limit; n-- { // the one seen longest ago makes way
			var old string
			if err := tx.QueryRow(`SELECT addr FROM user_ips WHERE sub_id = ? ORDER BY seen_at, addr LIMIT 1`, s.ID).Scan(&old); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM user_ips WHERE sub_id = ? AND addr = ?`, s.ID, old); err != nil {
				return err
			}
			res.Removed = old
		}
		res.Added = true
		_, err = tx.Exec(`INSERT INTO user_ips (sub_id, addr, created_at, seen_at, via) VALUES (?, ?, ?, ?, ?)`, s.ID, addr, t, t, via)
		return err
	})
	if err != nil {
		return regResult{}, err
	}
	if res.Added {
		msg := fmt.Sprintf("%s registered %s (%s)", s.Name, addr, via)
		if res.Removed != "" {
			msg += fmt.Sprintf(" - %s, seen longest ago, made way", res.Removed)
		}
		p.event(s.AccountID, "info", "user_ip", 0, s.ID, 0, msg, nil)
		p.touchAccount(s.AccountID)
	}
	return res, nil
}

// regLimit is how many addresses a user may register.
func (s *Sub) regLimit() int {
	if s.RegIPs < 1 || s.RegIPs > regIPsMax {
		return regIPsDefault
	}
	return s.RegIPs
}

// trimUserIPs keeps a user's newest limit addresses (their limit was lowered).
func trimUserIPs(tx *sql.Tx, subID int64, limit int) error {
	_, err := tx.Exec(`DELETE FROM user_ips WHERE sub_id = ? AND addr NOT IN
		(SELECT addr FROM user_ips WHERE sub_id = ? ORDER BY seen_at DESC, addr LIMIT ?)`, subID, subID, limit)
	return err
}

// checkRegIPs checks a reg_ips value.
func checkRegIPs(v *int) error {
	if v != nil && (*v < 1 || *v > regIPsMax) {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("reg_ips is how many addresses a user may register: 1 to %d", regIPsMax))
	}
	return nil
}

// userAllowFor is the list a server's state carries while it lets in registered users only: the
// addresses its users registered, with the IP allowlist's and the panel's own; nil while it does not.
// subs are the users the server serves now.
func (p *Panel) userAllowFor(ctx context.Context, srv *Server, subs []*Sub) *proto.UserAllow {
	sa := srv.Allowlist
	if srv.Guest || sa == nil || !sa.Users || !srv.caps().UserAllow {
		return nil
	}
	out := &proto.UserAllow{Addrs: []string{}}
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] && len(out.Addrs) < proto.UserAllowMax {
			seen[s] = true
			out.Addrs = append(out.Addrs, s)
		}
	}
	pa := p.panelAddr(ctx, false)
	for _, s := range append(append([]string{}, pa.IPv4...), pa.IPv6...) {
		if a, err := netip.ParseAddr(s); err == nil {
			add(a.Unmap().String())
		}
	}
	if l, err := p.loadAllowlist(ctx); err == nil {
		for _, e := range l.Entries {
			add(e.Addr)
		}
	}
	for _, e := range sa.Entries {
		add(e.Addr)
	}
	ids := make([]int64, 0, len(subs))
	for _, s := range subs {
		ids = append(ids, s.ID)
	}
	slices.Sort(ids)
	rows, err := p.db.QueryContext(ctx, `SELECT sub_id, addr FROM user_ips ORDER BY seen_at DESC`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var addr string
		if rows.Scan(&id, &addr) == nil {
			if _, ok := slices.BinarySearch(ids, id); ok {
				add(addr)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- the user's page

type userIPsView struct {
	IPs     []RegisteredIP `json:"ips" doc:"The user's registered addresses, the newest first"`
	Limit   int            `json:"limit" doc:"How many they may register"`
	Servers []string       `json:"servers" doc:"The servers they use that let in registered addresses only"`
	Key     string         `json:"key" doc:"The user's personal key, for their proxy apps"`
	Loon    string         `json:"loon" doc:"The Loon plugin's link: it registers the address by itself when the network changes"`
	Surge   string         `json:"surge" doc:"The Surge and Shadowrocket module's link"`
	You     string         `json:"you" doc:"The address this request came from"`
}

func (p *Panel) userIPsOf(r *http.Request, s *Sub) (userIPsView, error) {
	ctx := r.Context()
	ips, err := p.userIPs(ctx, s.ID)
	if err != nil {
		return userIPsView{}, err
	}
	key, err := p.regKey(ctx, s)
	if err != nil {
		return userIPsView{}, err
	}
	base := p.subBase(r) + "/u/" + key
	v := userIPsView{IPs: ips, Limit: s.regLimit(), Servers: []string{}, Key: key, Loon: base + "/loon.plugin", Surge: base + "/surge.sgmodule", You: p.clientIP(r)}
	if servers, err := p.serversOf(ctx, s.AccountID); err == nil {
		for _, srv := range servers {
			if srv.Allowlist == nil || !srv.Allowlist.Users || srv.Guest {
				continue
			}
			if nodes, err := p.nodesOf(ctx, srv.ID); err == nil && s.Scope.HasServer(srv.ID, nodes) {
				v.Servers = append(v.Servers, srv.Name)
			}
		}
	}
	return v, nil
}

// regKey is the user's personal key, made the first time it is asked for.
func (p *Panel) regKey(ctx context.Context, s *Sub) (string, error) {
	if s.RegKey != "" {
		return s.RegKey, nil
	}
	k := randB64URL(24)
	if _, err := p.db.ExecContext(ctx, `UPDATE subs SET reg_key = ? WHERE id = ? AND reg_key = ''`, k, s.ID); err != nil {
		return "", err
	}
	fresh, err := p.subByID(ctx, s.ID)
	if err != nil {
		return "", err
	}
	s.RegKey = fresh.RegKey
	return s.RegKey, nil
}

func (p *Panel) apiPortalUserIPs(w http.ResponseWriter, r *http.Request, s *Sub) error {
	v, err := p.userIPsOf(r, s)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// apiPortalAddUserIP registers the address the user's page is opened from.
func (p *Panel) apiPortalAddUserIP(w http.ResponseWriter, r *http.Request, s *Sub) error {
	ip, err := netip.ParseAddr(p.clientIP(r))
	if err != nil {
		return errStatus(http.StatusBadRequest, "the panel cannot tell your address")
	}
	res, err := p.registerUserIP(r.Context(), s, ip, "page")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

type userIPRemoveInput struct {
	Addr string `json:"addr" doc:"The address to remove, as listed"`
}

// apiPortalRemoveUserIP removes one of the user's own addresses.
func (p *Panel) apiPortalRemoveUserIP(w http.ResponseWriter, r *http.Request, s *Sub) error {
	var in userIPRemoveInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	res, err := p.db.Exec1(`DELETE FROM user_ips WHERE sub_id = ? AND addr = ?`, s.ID, strings.TrimSpace(in.Addr))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errStatus(http.StatusNotFound, "that address is not registered")
	}
	p.event(s.AccountID, "info", "user_ip", 0, s.ID, 0, fmt.Sprintf("%s removed %s", s.Name, in.Addr), nil)
	p.touchAccount(s.AccountID)
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}

// apiPortalNewRegKey gives the user a new personal key: the apps with the old one stop registering.
func (p *Panel) apiPortalNewRegKey(w http.ResponseWriter, r *http.Request, s *Sub) error {
	if _, err := p.db.Exec1(`UPDATE subs SET reg_key = ? WHERE id = ?`, randB64URL(24), s.ID); err != nil {
		return err
	}
	fresh, err := p.subByID(r.Context(), s.ID)
	if err != nil {
		return err
	}
	v, err := p.userIPsOf(r, fresh)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// ---------------------------------------------------------------- the apps (personal key)

// subByRegKey finds the user a personal key belongs to (nil when none does, or they may not connect).
func (p *Panel) subByRegKey(ctx context.Context, key string) *Sub {
	if len(key) < 20 || len(key) > 64 {
		return nil
	}
	var id int64
	var stored string
	if err := p.db.QueryRowContext(ctx, `SELECT id, reg_key FROM subs WHERE reg_key = ?`, key).Scan(&id, &stored); err != nil {
		return nil
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(key)) != 1 {
		return nil
	}
	s, err := p.subByID(ctx, id)
	if err != nil || s.Paused {
		return nil
	}
	return s
}

// handleAppRegister: POST /u/{key}/register - a proxy app registers the address it calls from. Its
// answer is short plain text, for an app's notification.
func (p *Panel) handleAppRegister(w http.ResponseWriter, r *http.Request) {
	ip := p.clientIP(r)
	if p.limiter.exceeded("regkeyfail:"+ip, 20, 15*time.Minute) {
		http.Error(w, "Too many tries - wait a few minutes", http.StatusTooManyRequests)
		return
	}
	s := p.subByRegKey(r.Context(), r.PathValue("key"))
	if s == nil {
		p.limiter.allow("regkeyfail:"+ip, 20, 15*time.Minute)
		http.Error(w, "This key is not valid any more - add the plugin again from your page", http.StatusUnauthorized)
		return
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		http.Error(w, "The panel cannot tell your address", http.StatusBadRequest)
		return
	}
	res, err := p.registerUserIP(r.Context(), s, addr, "app")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		code, msg := http.StatusInternalServerError, "The panel had a problem - try again in a moment"
		var ae *apiError
		if errors.As(err, &ae) {
			code, msg = ae.Status, ae.Msg
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(msg))
		return
	}
	switch {
	case !res.Added:
		_, _ = fmt.Fprintf(w, "%s is registered", res.Addr)
	case res.Removed != "":
		_, _ = fmt.Fprintf(w, "%s registered (%s made way)", res.Addr, res.Removed)
	default:
		_, _ = fmt.Fprintf(w, "%s registered", res.Addr)
	}
}

// handleAppConfig serves the Loon plugin, the Surge / Shadowrocket module and their script for a
// personal key. The panel's host is reached DIRECT, never through the proxy - otherwise the panel
// would see a server's address instead of the user's.
func (p *Panel) handleAppConfig(w http.ResponseWriter, r *http.Request) {
	s := p.subByRegKey(r.Context(), r.PathValue("key"))
	if s == nil {
		http.NotFound(w, r)
		return
	}
	base := p.subBase(r)
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		http.NotFound(w, r)
		return
	}
	host := u.Hostname()
	reg := base + "/u/" + s.RegKey + "/register"
	script := base + "/u/" + s.RegKey + "/register.js"
	name := p.settings().SiteTitle
	if name == "" {
		name = "Rosélune"
	}
	rule := "DOMAIN," + host + ",DIRECT"
	if a, err := netip.ParseAddr(host); err == nil {
		rule = "IP-CIDR," + a.String() + "/32,DIRECT,no-resolve"
		if a.Is6() {
			rule = "IP-CIDR6," + a.String() + "/128,DIRECT,no-resolve"
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	switch r.PathValue("file") {
	case "loon.plugin":
		_, _ = fmt.Fprintf(w, `#!name=%s: my address
#!desc=Registers this device's address with %s when the network changes, so the servers that let in registered addresses only let it in.

[Rule]
%s

[Script]
network-changed script-path=%s, tag=%s address, timeout=15, enable=true
cron "*/30 * * * *" script-path=%s, tag=%s address (every 30 min), timeout=15, enable=true
`, cleanName(name, 40), cleanName(name, 40), rule, script, cleanName(name, 40), script, cleanName(name, 40))
	case "surge.sgmodule":
		_, _ = fmt.Fprintf(w, `#!name=%s: my address
#!desc=Registers this device's address with %s when the network changes (Surge, Shadowrocket).

[Rule]
%s

[Script]
%s-address = type=event,event-name=network-changed,script-path=%s,timeout=15
%s-address-cron = type=cron,cronexp="*/30 * * * *",script-path=%s,timeout=15
`, cleanName(name, 40), cleanName(name, 40), rule, slug(name), script, slug(name), script)
	case "register.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		// the app's own HTTP client, DIRECT: Loon takes node, Surge policy
		_, _ = fmt.Fprintf(w, `// %s: registers this device's address. It reaches the panel DIRECT, never through a proxy.
const url = %q;
const opts = { url: url, headers: { "X-Meridian": "1" }, body: "", node: "DIRECT", policy: "DIRECT", timeout: 15 };
const title = %q;
const notify = (t, s) => { if (typeof $notification !== "undefined") $notification.post(title, t, s); else if (typeof $notify !== "undefined") $notify(title, t, s); };
$httpClient.post(opts, (err, resp, body) => {
  if (err) notify("Could not reach the panel", String(err));
  else if (resp.status !== 200) notify("Not registered", String(body || resp.status));
  else if (String(body).indexOf("is registered") < 0) notify("Registered", String(body));
  $done();
});
`, cleanName(name, 40), reg, cleanName(name, 40)+" address")
	default:
		http.NotFound(w, r)
	}
}

// slug is a name for a module's script: letters and digits only.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "roselune"
	}
	return b.String()
}

// ---------------------------------------------------------------- the supervisor

type adminUserIPsOutput struct {
	IPs   []RegisteredIP `json:"ips" doc:"The user's registered addresses, the newest first"`
	Limit int            `json:"limit" doc:"How many they may register (reg_ips)"`
}

func (p *Panel) apiUserIPs(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	s, err := p.ownSub(r.Context(), a, id)
	if err != nil {
		return err
	}
	ips, err := p.userIPs(r.Context(), s.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, adminUserIPsOutput{IPs: ips, Limit: s.regLimit()})
	return nil
}

type adminUserIPInput struct {
	IP string `json:"ip" doc:"An address to register for the user"`
}

// apiAddUserIP registers an address for a user (the supervisor, or a token with full access).
func (p *Panel) apiAddUserIP(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	s, err := p.ownSub(r.Context(), a, id)
	if err != nil {
		return err
	}
	var in adminUserIPInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(in.IP))
	if err != nil {
		return errStatus(http.StatusBadRequest, "ip is an IP address, like 203.0.113.7")
	}
	res, err := p.registerUserIP(r.Context(), s, ip, "panel")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (p *Panel) apiRemoveUserIP(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	s, err := p.ownSub(r.Context(), a, id)
	if err != nil {
		return err
	}
	var in userIPRemoveInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	res, err := p.db.Exec1(`DELETE FROM user_ips WHERE sub_id = ? AND addr = ?`, s.ID, strings.TrimSpace(in.Addr))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errStatus(http.StatusNotFound, "that address is not registered for this user")
	}
	p.event(s.AccountID, "info", "user_ip", 0, s.ID, a.ID, fmt.Sprintf("%s removed %s's address %s", a.Username, s.Name, in.Addr), nil)
	p.touchAccount(s.AccountID)
	writeJSON(w, http.StatusOK, okResult{OK: true})
	return nil
}
