package panel

import (
	"context"
	"fmt"

	"meridian/internal/proto"
)

// A health check that goes silent. The agent scans every 15 minutes and says so in its reports; a server
// that is online and reports, but whose scans stopped coming, is one nobody watches - because the check
// fails there, or because somebody stopped it. It is told once, and again only after scans came back.

const silentAfter = 3600 // seconds without a scan, on a server that has been online all that time

// staleScans tells of the servers whose health check went silent. It runs every five minutes, and reads only
// what it needs of the servers that are online and were scanned before.
func (p *Panel) staleScans(ctx context.Context) {
	t := now()
	rows, err := p.db.QueryContext(ctx, `SELECT id, account_id, name, status_changed_at FROM servers
		WHERE deleted_at = 0 AND guest = 0 AND online = 1 AND id IN (SELECT server_id FROM server_health)`)
	if err != nil {
		logErr("silent health checks", err)
		return
	}
	type srv struct {
		id, account, since int64
		name               string
	}
	var silent []srv
	for rows.Next() {
		var s srv
		if rows.Scan(&s.id, &s.account, &s.name, &s.since) != nil {
			continue
		}
		since := max(p.startedAt, s.since) // before that nothing could arrive
		if v, ok := p.scans.Load(s.id); ok {
			since = max(since, v.(int64))
		}
		if t-since < silentAfter {
			p.silentTold.Delete(s.id)
			continue
		}
		silent = append(silent, s)
	}
	rows.Close()
	logErr("silent health checks", rows.Err())
	for _, s := range silent {
		if _, told := p.silentTold.LoadOrStore(s.id, true); !told {
			p.event(s.account, "warn", "risk_silent", s.id, 0, 0, silentText(s.name), map[string]any{"severity": proto.SevHigh})
		}
	}
}

func silentText(name string) string {
	return fmt.Sprintf("%s: its health check has gone silent - nobody watches this server now. Restart its agent (server page), and look at the agent's log if it stays silent", name)
}
