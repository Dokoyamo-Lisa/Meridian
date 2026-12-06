package panel

import (
	"cmp"
	"context"
	"database/sql"
	"log/slog"
	"math/bits"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Often visited sites: the destinations users reached (dest_log), folded into the websites they belong
// to (site.go) and ranked by how often - on how many days and at how many hours of those days - rather
// than by connections, which one page load can raise by a hundred.

type siteUser struct {
	ID    int64 `json:"id"`
	Conns int64 `json:"conns" doc:"Connections this user made to the site"`
	Days  int   `json:"days" doc:"Days this user reached it on"`
	Hours int   `json:"hours" doc:"Hours of those days this user reached it in"`
	Last  int64 `json:"last"`
}

type siteRow struct {
	Site        string     `json:"site" doc:"The website: its registrable domain, with the names it loads from folded in (i.ytimg.com counts for youtube.com); an address when the destination had no name"`
	IP          bool       `json:"ip" doc:"The site is an address - the connection had no name"`
	ActiveDays  int        `json:"active_days" doc:"Days it was reached on"`
	ActiveHours int        `json:"active_hours" doc:"Hours of those days it was reached in, added up (at most 24 a day)"`
	Conns       int64      `json:"conns" doc:"Connections to it, every name, port and protocol together"`
	Bytes       int64      `json:"bytes" doc:"Bytes, where measured (WireGuard)"`
	Subdomains  int        `json:"subdomain_count" doc:"Different names of the site reached"`
	Users       []siteUser `json:"users" doc:"Who reached it, most often first"`
	Last        int64      `json:"last"`
}

type siteList struct {
	Days  int       `json:"days" doc:"The days the list covers"`
	Sites []siteRow `json:"sites"`
	More  bool      `json:"more" doc:"There are more sites after this page (offset + limit)"`
	Total int       `json:"total" doc:"Sites that match, in every page"`
}

const sitesMax = 300

// siteCol is a row's site; rows from before 1.6.4 have theirs filled in by backfillSites.
const siteCol = `CASE WHEN site = '' THEN host ELSE site END`

// apiDestSites lists the sites users reached, most often first.
func (p *Panel) apiDestSites(w http.ResponseWriter, r *http.Request, a *Account) error {
	q := r.URL.Query()
	days := daysParam(r, 7, 400)
	where, args := accountFilter(scopeAccount(r, a))
	where += " AND day >= ?"
	args = append(args, p.dayKey(time.Now().AddDate(0, 0, -(days-1))))
	if v, err := strconv.ParseInt(q.Get("server"), 10, 64); err == nil && v > 0 {
		where += " AND server_id = ?"
		args = append(args, v)
	}
	if v, err := strconv.ParseInt(q.Get("user"), 10, 64); err == nil && v > 0 {
		where += " AND sub_id = ?"
		args = append(args, v)
	}
	if s := strings.ToLower(strings.TrimSpace(q.Get("q"))); s != "" {
		if len(s) > 253 {
			return errStatus(400, "the search is too long - use part of a domain or address")
		}
		where += " AND (site LIKE ? OR host LIKE ?)"
		args = append(args, "%"+s+"%", "%"+s+"%")
	}
	if q.Get("hide_noise") != "0" {
		n, nargs := noiseSQL("host")
		where += " AND " + n
		args = append(args, nargs...)
	}
	hideIP := q.Get("hide_ip") != "0"
	sortBy := q.Get("sort")
	switch sortBy {
	case "", "freq", "conns", "users", "last":
	default:
		return errStatus(400, "sort must be freq, conns, users or last")
	}

	// one row per site, day, user and set of hours: the hours of a day are put together in Go
	// (SQLite has no OR over rows)
	rows, err := p.db.QueryContext(r.Context(), `SELECT `+siteCol+` AS s, day, sub_id, hours_mask, SUM(conns), SUM(bytes), MAX(last_seen)
		FROM dest_log WHERE `+where+` GROUP BY s, day, sub_id, hours_mask LIMIT 500000`, args...)
	if err != nil {
		return err
	}
	type userAcc struct {
		siteUser
		days map[string]uint32
	}
	type acc struct {
		row   siteRow
		days  map[string]uint32
		users map[int64]*userAcc
	}
	sites := map[string]*acc{}
	for rows.Next() {
		var site, day string
		var sub, mask, conns, nbytes, last int64
		if err := rows.Scan(&site, &day, &sub, &mask, &conns, &nbytes, &last); err != nil {
			rows.Close()
			return err
		}
		if hideIP && siteIsIP(site) {
			continue
		}
		s := sites[site]
		if s == nil {
			s = &acc{row: siteRow{Site: site, IP: siteIsIP(site)}, days: map[string]uint32{}, users: map[int64]*userAcc{}}
			sites[site] = s
		}
		s.days[day] |= uint32(mask)
		s.row.Conns += conns
		s.row.Bytes += nbytes
		s.row.Last = max(s.row.Last, last)
		u := s.users[sub]
		if u == nil {
			u = &userAcc{siteUser: siteUser{ID: sub}, days: map[string]uint32{}}
			s.users[sub] = u
		}
		u.days[day] |= uint32(mask)
		u.Conns += conns
		u.Last = max(u.Last, last)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// a day's lit hours; a row from before 1.6.4 knows none, and counts as one
	hoursOf := func(m map[string]uint32) (d, h int) {
		for _, mask := range m {
			d++
			h += max(1, bits.OnesCount32(mask&(1<<24-1)))
		}
		return d, h
	}
	out := siteList{Days: days, Sites: []siteRow{}}
	for _, s := range sites {
		s.row.ActiveDays, s.row.ActiveHours = hoursOf(s.days)
		for _, u := range s.users {
			u.Days, u.Hours = hoursOf(u.days)
			s.row.Users = append(s.row.Users, u.siteUser)
		}
		slices.SortFunc(s.row.Users, func(x, y siteUser) int {
			return cmp.Or(cmp.Compare(y.Days, x.Days), cmp.Compare(y.Hours, x.Hours), cmp.Compare(y.Conns, x.Conns), cmp.Compare(x.ID, y.ID))
		})
		out.Sites = append(out.Sites, s.row)
	}
	slices.SortFunc(out.Sites, func(x, y siteRow) int {
		var c int
		switch sortBy {
		case "conns":
			c = cmp.Compare(y.Conns, x.Conns)
		case "users":
			c = cmp.Compare(len(y.Users), len(x.Users))
		case "last":
			c = cmp.Compare(y.Last, x.Last)
		}
		return cmp.Or(c, cmp.Compare(y.ActiveDays, x.ActiveDays), cmp.Compare(y.ActiveHours, x.ActiveHours),
			cmp.Compare(y.Conns, x.Conns), cmp.Compare(y.Last, x.Last), strings.Compare(x.Site, y.Site))
	})
	offset, limit := pageParams(r, sitesMax, sitesMax)
	out.Total = len(out.Sites)
	out.Sites = pageOf(out.Sites, offset, limit)
	out.More = offset+len(out.Sites) < out.Total
	if err := p.siteSubdomains(r.Context(), out.Sites, where, args); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// siteSubdomains counts the different names of each listed site.
func (p *Panel) siteSubdomains(ctx context.Context, list []siteRow, where string, args []any) error {
	if len(list) == 0 {
		return nil
	}
	at := make(map[string]int, len(list))
	marks := make([]string, len(list))
	for i, s := range list {
		at[s.Site] = i
		marks[i] = "?"
		args = append(args, s.Site)
	}
	rows, err := p.db.QueryContext(ctx, `SELECT `+siteCol+` AS s, COUNT(DISTINCT host) FROM dest_log WHERE `+where+`
		AND `+siteCol+` IN (`+strings.Join(marks, ", ")+`) GROUP BY s`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var site string
		var n int
		if err := rows.Scan(&site, &n); err != nil {
			return err
		}
		if i, ok := at[site]; ok {
			list[i].Subdomains = n
		}
	}
	return rows.Err()
}

// siteRules is the version of how hosts are folded into sites (site.go): raise it when siteAliases or
// siteOf change, and the panel names the sites it recorded again.
const siteRules = "1"

// backfillSites fills in the site of the destinations recorded before 1.6.4, or under other rules, a
// few hundred names at a time so reports are not held up.
func (p *Panel) backfillSites(ctx context.Context) {
	var have string
	_ = p.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'site_rules'`).Scan(&have)
	if have != siteRules {
		if _, err := p.db.Exec1(`UPDATE dest_log SET site = '' WHERE site != ''`); err != nil {
			slog.Warn("sites: naming the sites again", "err", err)
			return
		}
		if _, err := p.db.Exec1(`INSERT INTO settings (key, value) VALUES ('site_rules', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, siteRules); err != nil {
			slog.Warn("sites: naming the sites again", "err", err)
			return
		}
	}
	for ctx.Err() == nil {
		rows, err := p.db.QueryContext(ctx, `SELECT DISTINCT host FROM dest_log WHERE site = '' LIMIT 500`)
		if err != nil {
			slog.Warn("sites: reading destinations", "err", err)
			return
		}
		var hosts []string
		for rows.Next() {
			var h string
			if rows.Scan(&h) == nil {
				hosts = append(hosts, h)
			}
		}
		rows.Close()
		if len(hosts) == 0 {
			return
		}
		err = p.db.Write(ctx, func(tx *sql.Tx) error {
			for _, h := range hosts {
				site := siteOf(h)
				if site == "" {
					site = h
				}
				if site == "" { // an empty host: nothing to name it by
					site = "-"
				}
				if _, err := tx.Exec(`UPDATE dest_log SET site = ? WHERE site = '' AND host = ?`, truncate(site, 253), h); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			slog.Warn("sites: naming older destinations", "err", err)
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(50 * time.Millisecond):
		}
	}
}
