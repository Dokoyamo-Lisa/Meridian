package panel

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"meridian/internal/proto"
)

// A health finding's history (risk_events), beside its current status (risks). In order:
//
//	found          the agent reported it (evidence: what it said - title, detail, severity, the fix it
//	               offered with the identifiers it names: process and start time, program, file hash,
//	               key fingerprint, account, unit)
//	holds / gone   a lasting condition is listed again by a scan after it was not, or no longer listed
//	decided        someone acknowledged it, marked it expected or opened it again
//	protect_asked  a protective step was asked for (who, what), undo_asked its undo
//	protect_done / protect_failed / undone / undo_failed   what the agent answered
//	resolved       the first scan after a step that was done no longer lists the condition
//	still_holds    the first scan after a step that was done still lists it: the step completed, the
//	               condition did not go
//
// The server's own (risk_id 0): baseline - a new record of what is normal, with why as far as the
// panel can tell; scan_gap - scans that did not come (every 15 minutes is normal; agents before 1.7.5: every 5); dropped - findings
// over the 500 one report may carry.

const scanEvery = 15 * 60

func riskEventTx(tx *sql.Tx, server, risk, ts int64, kind, actor, detail, evidence string, ref int64) error {
	_, err := tx.Exec(`INSERT INTO risk_events (server_id, risk_id, ts, kind, actor, detail, evidence, ref_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		server, risk, ts, kind, truncate(actor, 120), truncate(detail, 1000), truncate(evidence, 12000), ref)
	return err
}

// findingEvent keeps one report of a finding, with what the agent said.
func findingEvent(tx *sql.Tx, server, risk int64, f proto.Finding, status string) error {
	ev, _ := json.Marshal(map[string]any{"kind": f.Kind, "severity": f.Severity, "title": f.Title, "detail": f.Detail,
		"lasting": f.Lasting, "fix": f.Fix, "status_after": status, "process": f.Evidence})
	return riskEventTx(tx, server, risk, f.At, "found", "", f.Title, string(ev), 0)
}

// activeRisks are a server's lasting conditions that held at the last scan.
func activeRisks(tx *sql.Tx, server int64) (map[int64]bool, error) {
	rows, err := tx.Query(`SELECT id, active FROM risks WHERE server_id = ?`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var on bool
		if rows.Scan(&id, &on) == nil {
			out[id] = on
		}
	}
	return out, rows.Err()
}

// activeChanges records the conditions that started or stopped holding with a scan, and - for a
// protective step that was done - whether the scan after it still found the condition.
func activeChanges(tx *sql.Tx, server int64, before map[int64]bool, scanned int64) error {
	after, err := activeRisks(tx, server)
	if err != nil {
		return err
	}
	for id, on := range after {
		was, known := before[id]
		switch {
		case known && was && !on:
			if err := riskEventTx(tx, server, id, scanned, "gone", "", "the scan no longer finds it", "", 0); err != nil {
				return err
			}
		case known && !was && on:
			if err := riskEventTx(tx, server, id, scanned, "holds", "", "the scan finds it again", "", 0); err != nil {
				return err
			}
		}
	}
	// steps done before this scan whose result was not checked yet
	rows, err := tx.Query(`SELECT p.id, p.risk_id, p.title FROM protections p WHERE p.server_id = ? AND p.state = 'done' AND p.risk_id > 0
		AND p.done_at <= ? AND NOT EXISTS (SELECT 1 FROM risk_events e WHERE e.ref_id = p.id AND e.kind IN ('resolved', 'still_holds'))`, server, scanned)
	if err != nil {
		return err
	}
	type step struct {
		id, risk int64
		title    string
	}
	var steps []step
	for rows.Next() {
		var s step
		if rows.Scan(&s.id, &s.risk, &s.title) == nil {
			steps = append(steps, s)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, s := range steps {
		kind, detail := "resolved", "the first scan after the step no longer finds it"
		if after[s.risk] {
			kind, detail = "still_holds", "the step completed, but the first scan after it still finds the condition"
		}
		if err := riskEventTx(tx, server, s.risk, scanned, kind, "", detail, "", s.id); err != nil {
			return err
		}
	}
	return nil
}

// healthMeta records a new baseline, scans that did not come and findings left out.
func healthMeta(tx *sql.Tx, srv *Server, oldID string, h *proto.Health, lastScan int64, dropped int, t int64) error {
	if oldID != h.ID {
		base := h.BaselineAt
		if base <= 0 || base > t+300 {
			base = t
		}
		why := "the server's first record of what is normal (accounts, keys, services, ports, programs): later scans are compared with it"
		if oldID != "" {
			why = "a new record of what is normal replaced the earlier one - the agent's data folder was reset or the agent reinstalled (the panel cannot tell which); changes before it are not compared with it"
		}
		if err := riskEventTx(tx, srv.ID, 0, base, "baseline", "", why, fmt.Sprintf(`{"baseline":%q}`, h.ID), 0); err != nil {
			return err
		}
	}
	scanned := h.ScannedAt
	if scanned <= 0 || scanned > t+300 {
		scanned = t
	}
	if lastScan > 0 && scanned-lastScan > 3*scanEvery {
		if err := riskEventTx(tx, srv.ID, 0, scanned, "scan_gap", "",
			fmt.Sprintf("no health scan from %s to %s: what happened on the server in between was not looked at as it happened",
				time.Unix(lastScan, 0).UTC().Format(time.RFC3339), time.Unix(scanned, 0).UTC().Format(time.RFC3339)), "", 0); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO collection_gaps (server_id, kind, reason, from_ts, to_ts, lost, created_at) VALUES (?, 'health', ?, ?, ?, 0, ?)`,
			srv.ID, "no health scan arrived (the server or its agent was down, or the panel was away)", lastScan, scanned, t); err != nil {
			return err
		}
	}
	if dropped > 0 {
		if err := riskEventTx(tx, srv.ID, 0, t, "dropped", "", fmt.Sprintf("%d findings over the 500 one report carries were left out", dropped), "", 0); err != nil {
			return err
		}
	}
	return nil
}

// protectEvent records what the agent answered to a protective step or its undo.
func protectEvent(tx *sql.Tx, server, risk, step int64, state string, ar proto.ActionResult) {
	kind := ""
	switch {
	case state == "pending" && ar.OK:
		kind = "protect_done"
	case state == "pending":
		kind = "protect_failed"
	case state == "undoing" && ar.OK:
		kind = "undone"
	case state == "undoing":
		kind = "undo_failed"
	default:
		return
	}
	logErr("risk history", riskEventTx(tx, server, risk, now(), kind, "agent", truncate(firstLine(ar.Output), 300), "", step))
}
