package panel

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Keeping the panel light as servers, users and viewers grow.
//
//   - Pages that refresh at the report pace (the overview, live traffic) are computed once per moment
//     and shared: every viewer asking within sharedFor of the first gets the same answer, and viewers
//     asking while it is computed wait for it instead of computing it again (sharedGET).
//   - The overview's 14 days of history change slowly: computed at most once a minute (daysFor).
//   - Device limits are checked after reports, at most once every limitCoalesce per account: a check
//     reads every user of the account, and a fleet's reports arrive together. A report in between
//     schedules one check right after, so the last report is always checked.
//   - A report's batch reads only the users it names (batchSubs, audit.go).
//
// Nothing here touches accounting or enforcement: quotas, cuts and revocations follow the reports as
// before, whether anyone has a page open or not.

type sharedEntry struct {
	at     time.Time
	status int
	ctype  string
	body   []byte
	done   chan struct{}
}

type sharedCache struct {
	mu sync.Mutex
	m  map[string]*sharedEntry
}

// sharedMax is the longest an answer is shared (0: never - tests that change data between requests).
var sharedMax = time.Second

// sharedFor is how long an answer is shared: half a report interval, at most sharedMax.
func (p *Panel) sharedFor() time.Duration {
	iv := time.Duration(p.settings().ReportInterval * float64(time.Second))
	return min(max(iv/2, 100*time.Millisecond), sharedMax)
}

// sharedGET wraps a GET handler whose answer depends only on the account it covers and the query.
func (p *Panel) sharedGET(h handlerFunc) handlerFunc { return p.sharedWithin(p.sharedFor, h) }

// sharedLive is sharedGET for the live speeds, which change several times a second.
func (p *Panel) sharedLive(h handlerFunc) handlerFunc {
	return p.sharedWithin(func() time.Duration { return min(p.sharedFor(), streamMS*time.Millisecond/2) }, h)
}

func (p *Panel) sharedWithin(within func() time.Duration, h handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, a *Account) error {
		ttl := within()
		if ttl <= 0 {
			return h(w, r, a)
		}
		key := fmt.Sprintf("%s?%s|%d|%t", r.URL.Path, r.URL.RawQuery, scopeAccount(r, a), canWrite(r))
		c := &p.shared
		c.mu.Lock()
		if c.m == nil {
			c.m = map[string]*sharedEntry{}
		}
		e := c.m[key]
		if e != nil {
			c.mu.Unlock()
			<-e.done
			if time.Since(e.at) <= ttl && e.status == http.StatusOK {
				w.Header().Set("Content-Type", e.ctype)
				w.WriteHeader(e.status)
				_, _ = w.Write(e.body)
				return nil
			}
			c.mu.Lock()
			if c.m[key] == e {
				delete(c.m, key)
			}
			if cur := c.m[key]; cur != nil { // another viewer is computing it again
				c.mu.Unlock()
				return p.sharedWithin(within, h)(w, r, a)
			}
		}
		e = &sharedEntry{done: make(chan struct{})}
		c.m[key] = e
		for k, old := range c.m { // forget answers nobody asked for in a while
			select {
			case <-old.done:
				if time.Since(old.at) > time.Minute {
					delete(c.m, k)
				}
			default:
			}
		}
		c.mu.Unlock()
		rec := &recorder{header: http.Header{}, status: http.StatusOK}
		r2 := r.WithContext(context.WithoutCancel(r.Context())) // one viewer leaving does not fail the others
		err := h(rec, r2, a)
		e.at, e.status, e.ctype, e.body = time.Now(), rec.status, rec.header.Get("Content-Type"), bytes.Clone(rec.buf.Bytes())
		if err != nil {
			e.status = http.StatusInternalServerError
		}
		close(e.done)
		if err != nil {
			return err
		}
		for k, v := range rec.header {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.status)
		_, _ = w.Write(rec.buf.Bytes())
		return nil
	}
}

// ---------------------------------------------------------------- history, once a minute

type daysEntry struct {
	at   time.Time
	days []dayTraffic
}

var (
	daysMu    sync.Mutex
	daysCache = map[string]daysEntry{}
)

// daysFor is accountDays, computed at most once a minute.
func (p *Panel) daysFor(ctx context.Context, acct int64, days int) []dayTraffic {
	key := fmt.Sprintf("%d/%d/%s", acct, days, p.dayKey(time.Now()))
	daysMu.Lock()
	e, ok := daysCache[key]
	daysMu.Unlock()
	if ok && time.Since(e.at) < time.Minute {
		return e.days
	}
	d := p.accountDays(ctx, acct, days)
	daysMu.Lock()
	if len(daysCache) > 256 {
		daysCache = map[string]daysEntry{}
	}
	daysCache[key] = daysEntry{at: time.Now(), days: d}
	daysMu.Unlock()
	return d
}

// ---------------------------------------------------------------- device limits, coalesced

// limitCoalesce is the least time between two device-limit checks of one account (0 in tests).
var limitCoalesce = 2 * time.Second

type limitRun struct {
	last      time.Time
	scheduled bool
}

var (
	limitMu   sync.Mutex
	limitRuns = map[int64]*limitRun{}
)

// checkLimitsSoon checks an account's device limits now, or right after the last check's window
// when one ran a moment ago - never skipping the newest report.
func (p *Panel) checkLimitsSoon(ctx context.Context, acct int64) {
	if limitCoalesce <= 0 {
		p.checkIPLimits(ctx, acct)
		return
	}
	limitMu.Lock()
	lr := limitRuns[acct]
	if lr == nil {
		lr = &limitRun{}
		limitRuns[acct] = lr
	}
	wait := limitCoalesce - time.Since(lr.last)
	if wait <= 0 {
		lr.last = time.Now()
		limitMu.Unlock()
		p.checkIPLimits(ctx, acct)
		return
	}
	if lr.scheduled {
		limitMu.Unlock()
		return
	}
	lr.scheduled = true
	limitMu.Unlock()
	bg := context.WithoutCancel(ctx)
	time.AfterFunc(wait, func() {
		limitMu.Lock()
		lr.scheduled, lr.last = false, time.Now()
		limitMu.Unlock()
		p.checkIPLimits(bg, acct)
	})
}

// ---------------------------------------------------------------- users' own page

// A user's page refreshes at the report pace, like the supervisor's live pages, but what it shows
// (their devices, servers, usage) changes only with a report: each user's answer is kept for most of
// a report interval, and every refresh in between is that answer again. A change the user makes
// themself (any other request of theirs) drops it at once.

type portalEntry struct {
	at    time.Time
	ctype string
	body  []byte
}

type portalCache struct {
	mu sync.Mutex
	m  map[string]portalEntry
}

// portalFor is how long a user's answer is kept: most of a report interval, at least half a second,
// never past sharedMax when that is 0 (tests that change data between requests).
func (p *Panel) portalFor() time.Duration {
	if sharedMax <= 0 {
		return 0
	}
	iv := time.Duration(p.settings().ReportInterval * float64(time.Second))
	return max(iv*4/5, 500*time.Millisecond)
}

// portalShared wraps a GET handler of the users' page whose answer depends only on the user and the
// address the page was reached at (links are built from it).
func (p *Panel) portalShared(h portalFunc) portalFunc {
	return func(w http.ResponseWriter, r *http.Request, s *Sub) error {
		ttl := p.portalFor()
		if ttl <= 0 {
			return h(w, r, s)
		}
		key := fmt.Sprintf("%d|%s|%s|%t", s.ID, r.URL.Path, r.Host, p.isHTTPS(r))
		c := &p.portalC
		c.mu.Lock()
		e, ok := c.m[key]
		c.mu.Unlock()
		if ok && time.Since(e.at) < ttl {
			w.Header().Set("Content-Type", e.ctype)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(e.body)
			return nil
		}
		rec := &recorder{header: http.Header{}, status: http.StatusOK}
		if err := h(rec, r, s); err != nil {
			return err
		}
		if rec.status == http.StatusOK {
			c.mu.Lock()
			if c.m == nil {
				c.m = map[string]portalEntry{}
			}
			for k, old := range c.m { // forget the answers of users who left
				if time.Since(old.at) > time.Minute+ttl {
					delete(c.m, k)
				}
			}
			c.m[key] = portalEntry{at: time.Now(), ctype: rec.header.Get("Content-Type"), body: bytes.Clone(rec.buf.Bytes())}
			c.mu.Unlock()
		}
		for k, v := range rec.header {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.status)
		_, _ = w.Write(rec.buf.Bytes())
		return nil
	}
}

// forget drops a user's kept answers (they changed something).
func (c *portalCache) forget(sub int64) {
	prefix := fmt.Sprintf("%d|", sub)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(c.m, k)
		}
	}
}
