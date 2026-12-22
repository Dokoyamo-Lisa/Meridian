package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"meridian/internal/proto"
	"meridian/internal/update"
)

// Cores that upgrade themselves. A running server keeps its cores' versions until someone upgrades
// them - unless Settings › core_auto_upgrade is on: then the versions in Settings follow the official
// releases (corefollow.go), and at night (03:00 to 05:00 in the panel's time zone) the panel upgrades one
// server at a time to them - each program that upgrades restarts once and its users reconnect by
// themselves. An upgrade the panel started is not started again for the same server for a day, whatever
// came of it, and a version that did not run on one server is not tried on the next.

// upgradeWait is how long an upgrade may take before the next server has its turn.
const upgradeWait = 30 * 60

// coreAutoUpgrade starts the next automatic core upgrade, when one is due.
func (p *Panel) coreAutoUpgrade(ctx context.Context) {
	if !p.settings().CoreAutoUpgrade {
		return
	}
	kinds := []any{proto.ActionUpgradeXray, proto.ActionUpgradeHysteria, proto.ActionUpgradeRealm, proto.ActionUpgradeSolo}
	// a server that went away with its upgrade does not hold up the others, nor restart by day once it is back
	if _, err := p.db.Exec1(`UPDATE actions SET status = 'failed', output = 'the server did not answer in time', done_at = ?
		WHERE status = 'pending' AND created_by = 0 AND kind IN (?, ?, ?, ?) AND created_at < ?`, append(append([]any{now()}, kinds...), now()-upgradeWait)...); err != nil {
		return
	}
	if h := time.Now().In(p.loc()).Hour(); h < 3 || h >= 5 {
		return
	}
	p.nextCoreUpgrade(ctx, kinds)
}

// nextCoreUpgrade upgrades the next server that is due, once the one before is done.
func (p *Panel) nextCoreUpgrade(ctx context.Context, kinds []any) {
	var busy int
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM actions WHERE status = 'pending' AND created_by = 0 AND kind IN (?, ?, ?, ?)`,
		kinds...).Scan(&busy); err != nil || busy > 0 {
		return // one server at a time
	}
	p.coreSetbacks(ctx) // before the next server: did the last one have to go back?
	set := p.settings()
	servers, err := p.serversOf(ctx, 0)
	if err != nil {
		return
	}
	for _, s := range servers {
		if !s.Online || s.Guest {
			continue
		}
		for _, u := range p.coresBehind(s, set) {
			var recent int
			if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM actions WHERE server_id = ? AND kind = ? AND created_by = 0 AND created_at > ?`,
				s.ID, u.kind, now()-86400).Scan(&recent); err != nil || recent > 0 {
				continue // tried within a day
			}
			args, _ := json.Marshal(u.to)
			if _, err := p.db.Exec1(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, ?, ?, 0)`,
				s.ID, u.kind, string(args), now()); err != nil {
				return
			}
			p.event(s.AccountID, "warn", "core_upgrade", s.ID, 0, 0, fmt.Sprintf("Upgrading %s on %s by itself, at night (Settings › Updates): it restarts once and its users reconnect by themselves",
				u.text, s.Name), nil)
			p.touchServers(s.ID)
			return
		}
	}
}

// coreUpgrade is an action that brings a server's cores up to the versions in Settings.
type coreUpgrade struct {
	kind string
	to   map[string]string // core -> version (and "version", for one core), the action's arguments
	text string            // "Xray from 26.11.9 to 26.12.1"
}

// coresOf are the cores a server runs and their versions, as its agent reports them.
func (p *Panel) coresOf(s *Server) map[string]string {
	out := map[string]string{}
	if v := strings.TrimPrefix(s.XrayVersion, "v"); v != "" {
		out["xray"] = v
	}
	ls := p.live.get(s.ID)
	if ls == nil {
		return out
	}
	names := map[string]string{"realm": "realm", "mieru": "mita", "sing-box": "sing-box"}
	for name, c := range ls.Live.Cores {
		v := strings.TrimPrefix(c.Version, "v")
		core := names[name]
		if strings.HasPrefix(name, "hysteria-") {
			core = "hysteria"
		}
		if core != "" && v != "" {
			out[core] = v
		}
	}
	return out
}

// coresBehind are the upgrades a server is due: what it runs is older than the version in Settings. Those
// besides Xray only with agents that go back when a new version does not run (Xray's always did).
func (p *Panel) coresBehind(s *Server, set Settings) []coreUpgrade {
	has := p.coresOf(s)
	var out []coreUpgrade
	add := func(kind string, cores ...string) {
		u := coreUpgrade{kind: kind, to: map[string]string{}}
		var parts []string
		for _, f := range followed {
			v, want := has[f.core], *f.set(&set)
			if !slices.Contains(cores, f.core) || v == "" || !update.Newer(want, v) {
				continue
			}
			u.to[f.core] = want
			if len(cores) == 1 {
				u.to["version"] = want
			}
			parts = append(parts, f.label+" from "+v+" to "+want)
		}
		if len(parts) > 0 {
			u.text = strings.Join(parts, " and ")
			out = append(out, u)
		}
	}
	add(proto.ActionUpgradeXray, "xray")
	if s.caps().CoreBack {
		add(proto.ActionUpgradeHysteria, "hysteria")
		add(proto.ActionUpgradeRealm, "realm")
		add(proto.ActionUpgradeSolo, "mita", "sing-box")
	}
	return out
}
