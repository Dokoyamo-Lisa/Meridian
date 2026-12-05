package panel

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sync"
	"syscall"
	"testing"
	"time"

	"meridian/internal/proto"
)

// The performance benchmarks: the same scenarios run against the code before and after the 1.6.1
// changes (perf.go). A fleet of 40 servers and 3000 users; each report names 10 of them.

const (
	benchServers = 40
	benchUsers   = 3000
)

func benchFleet(b *testing.B) (*harness, *client, []*Server) {
	t := &testing.T{}
	h := newHarness(t)
	h.t = t
	c := h.browser()
	c.login("owner", "owner-password-1")
	err := h.p.db.Write(context.Background(), func(tx *sql.Tx) error {
		for i := 1; i <= benchUsers; i++ {
			if _, err := tx.Exec(`INSERT INTO subs (id, account_id, name, note, token, uuid, secret, scope, ip_limit, created_at, updated_at, cycle_start)
				VALUES (?, 1, ?, '', ?, ?, ?, '{"all":true}', 3, ?, ?, ?)`, i, fmt.Sprintf("u%d", i), fmt.Sprintf("tok%d", i),
				fmt.Sprintf("00000000-0000-4000-8000-%012d", i), fmt.Sprintf("sec%d", i), now(), now(), now()-3600); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	var srvs []*Server
	for i := 0; i < benchServers; i++ {
		sid := id(c.must("POST", "/api/servers", map[string]any{"name": fmt.Sprintf("s%d", i), "protocols": []string{}}, 201)["server"].(map[string]any)["id"])
		if _, err := h.p.db.Exec1(`UPDATE servers SET first_seen_at = ?, online = 1, last_seen_at = ?, ipv4 = ?, caps = '{"nftables":true}' WHERE id = ?`,
			now(), now(), fmt.Sprintf("198.51.100.%d", i+1), sid); err != nil {
			b.Fatal(err)
		}
		s, _ := h.p.serverByID(context.Background(), sid)
		srvs = append(srvs, s)
	}
	return h, c, srvs
}

// BenchmarkIngestReport: one server's report - live data and a batch naming 10 of the 3000 users.
func BenchmarkIngestReport(b *testing.B) {
	h, _, srvs := benchFleet(b)
	perfOn()
	ctx := context.Background()
	var ru0, ru1 syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru0)
	defer func() {
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru1)
		spent := ru1.Utime.Nano() + ru1.Stime.Nano() - ru0.Utime.Nano() - ru0.Stime.Nano()
		b.ReportMetric(float64(spent)/1e6/float64(b.N), "cpu-ms/report")
	}()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv, _ := h.p.serverByID(ctx, srvs[i%len(srvs)].ID)
		var tr []proto.UserTraffic
		var online []proto.OnlineUser
		for k := 0; k < 10; k++ {
			u := int64((i*10+k)%benchUsers + 1)
			tr = append(tr, proto.UserTraffic{Sub: u, Node: 1, Up: 1000, Down: 5000})
			online = append(online, proto.OnlineUser{Sub: u, Node: 1, IPs: []proto.OnlineIP{{IP: fmt.Sprintf("203.0.113.%d", k+1), Since: now(), Last: now()}}})
		}
		rep := &proto.Report{Instance: "i", Batch: &proto.Batch{Seq: int64(i/len(srvs) + 1), From: now() - 10, To: now(), Traffic: tr},
			Live: &proto.Live{TS: now(), Online: online}}
		if _, err := h.p.ingest(ctx, srv, rep); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkOverviewViewers: 16 viewers ask for the overview at once, every round.
func BenchmarkOverviewViewers(b *testing.B) {
	h, c, _ := benchFleet(b)
	perfOn()
	req := func() {
		r, _ := http.NewRequest("GET", h.srv.URL+"/api/overview", nil)
		r.Header.Set("X-Meridian", "1")
		resp, err := c.http.Do(r)
		if err != nil {
			b.Error(err)
			return
		}
		resp.Body.Close()
	}
	cpu := func() time.Duration {
		var ru syscall.Rusage
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
		return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
	}
	var spent time.Duration
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		before := cpu()
		var wg sync.WaitGroup
		for v := 0; v < 16; v++ {
			wg.Add(1)
			go func() { defer wg.Done(); req() }()
		}
		wg.Wait()
		spent += cpu() - before
		time.Sleep(time.Second + 10*time.Millisecond) // the next refresh
	}
	b.ReportMetric(float64(spent.Microseconds())/1000/float64(b.N), "cpu-ms/round")
}
