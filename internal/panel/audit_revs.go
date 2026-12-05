package panel

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	"meridian/internal/proto"
)

// Configuration revisions (server_revs). Every desired state a server is given is a revision (its
// content hash); it is recorded when it is compiled, with the newest "update" mark it covers, and the
// agent's reports say what became of it:
//
//	sent       compiled and offered to the agent; nothing heard yet
//	applied    the agent applied it without errors
//	partial    the agent applied it, with errors in parts (errors says which)
//	pending    applied, but some of it waits for a confirmed restart (pending says what)
//	superseded a newer revision came before the agent reported this one
//
// A change in the change log (audit.go) is followed to its server's revision by its mark: the first
// revision whose mark is at least the change's. Marks are numbered per panel run (boot), so after a
// restart a change made before it is matched to no revision rather than a wrong one - it stays "not
// known" there. What the agent applied is what it reported; whether the change had the effect its
// author wanted is not something the panel can see.

type revMark struct {
	rev  string
	mark int64
}

type markRec struct {
	seq    int64
	server int64
}

const maxRecentMarks = 20000

// markNow is the newest mark so far.
func (h *hub) markNow() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

// marksSince are the servers marked after mark from, with the newest mark of each.
func (h *hub) marksSince(from int64) map[int64]int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[int64]int64{}
	for i := len(h.recent) - 1; i >= 0 && h.recent[i].seq > from; i-- {
		if r := h.recent[i]; out[r.server] < r.seq {
			out[r.server] = r.seq
		}
	}
	return out
}

func (h *hub) takenMark(id int64) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.taken[id]
}

// recordRev keeps a new revision of a server, or moves the newest mark of its current one forward
// (a change that left this server as it was).
func (p *Panel) recordRev(ctx context.Context, id int64, old *compiled, rev string) {
	mark, boot, t := p.hub.takenMark(id), p.hub.boot, now()
	if v, ok := p.revSeen.Load(id); ok && v.(revMark).rev == rev && v.(revMark).mark >= mark {
		return // nothing new to keep: no write
	}
	err := p.db.Write(ctx, func(tx *sql.Tx) error {
		var last int64
		var lastRev, lastBoot string
		err := tx.QueryRow(`SELECT id, rev, boot FROM server_revs WHERE server_id = ? ORDER BY id DESC LIMIT 1`, id).Scan(&last, &lastRev, &lastBoot)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && lastRev == rev {
			_, err := tx.Exec(`UPDATE server_revs SET mark = MAX(mark, ?), boot = ? WHERE id = ? AND (boot = ? OR mark = 0)`, mark, boot, last, boot)
			return err
		}
		if _, err := tx.Exec(`UPDATE server_revs SET outcome = 'superseded', ended_at = ? WHERE server_id = ? AND outcome = 'sent'`, t, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE server_revs SET ended_at = ? WHERE server_id = ? AND ended_at = 0`, t, id); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO server_revs (server_id, rev, mark, boot, compiled_at) VALUES (?, ?, ?, ?, ?)`, id, rev, mark, boot, t)
		return err
	})
	if err != nil {
		slog.Warn("revision not recorded", "server", id, "err", err)
		return
	}
	p.revSeen.Store(id, revMark{rev, mark})
}

// revApplied records what the agent said about a revision (ingest.go, in the report's transaction).
func revApplied(tx *sql.Tx, serverID int64, a *proto.Applied, errs, pending string, t int64) error {
	outcome := "applied"
	switch {
	case errs != "":
		outcome = "partial"
	case pending != "":
		outcome = "pending"
	}
	_, err := tx.Exec(`UPDATE server_revs SET outcome = ?, errors = ?, pending = ?,
		applied_at = CASE WHEN applied_at = 0 THEN ? ELSE applied_at END
		WHERE id = (SELECT MAX(id) FROM server_revs WHERE server_id = ? AND rev = ?)`,
		outcome, truncate(errs, 4000), truncate(pending, 2000), t, serverID, strings.TrimSpace(a.Rev))
	return err
}
