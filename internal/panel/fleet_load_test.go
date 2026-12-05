package panel

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"meridian/internal/proto"
	"meridian/internal/seal"
)

// TestFleetLoad runs a simulated fleet against the panel for a while and measures what it costs:
// servers reporting over HTTP exactly as agents do (sealed, signed), every report with live data and
// a batch, while people keep the overview and live traffic open. The same file runs unchanged against
// older versions, so the figures compare. Off unless MERIDIAN_FLEET=1:
//
//	MERIDIAN_FLEET=1 FLEET_SERVERS=200 FLEET_USERS=10000 FLEET_SECONDS=120 FLEET_VIEWERS=16 \
//	  go test -run TestFleetLoad -v ./internal/panel
//
// Reports are built before the clock starts, so what is measured is the panel (and the HTTP client,
// the same for every version). Database writes are what the process sent to the disk (TMPDIR must be
// on one).
func TestFleetLoad(t *testing.T) {
	if os.Getenv("MERIDIAN_FLEET") != "1" {
		t.Skip("MERIDIAN_FLEET=1 runs it")
	}
	env := func(k string, d int) int {
		if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
			return v
		}
		return d
	}
	nServers, nUsers, secs, nViewers := env("FLEET_SERVERS", 200), env("FLEET_USERS", 10000), env("FLEET_SECONDS", 120), env("FLEET_VIEWERS", 16)
	const every = 10 // seconds between a server's reports
	const perReport = 25

	h := newHarness(t)
	c := h.browser()
	c.login("owner", "owner-password-1")
	ctx := context.Background()
	if err := h.p.db.Write(ctx, func(tx *sql.Tx) error {
		for i := 1; i <= nUsers; i++ {
			if _, err := tx.Exec(`INSERT INTO subs (id, account_id, name, note, token, uuid, secret, scope, ip_limit, created_at, updated_at, cycle_start)
				VALUES (?, 1, ?, '', ?, ?, ?, '{"all":true}', 3, ?, ?, ?)`, i, fmt.Sprintf("u%d", i), fmt.Sprintf("tok%d", i),
				fmt.Sprintf("00000000-0000-4000-8000-%012d", i), fmt.Sprintf("sec%d", i), now(), now(), now()-3600); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	type fleetServer struct {
		id   int64
		keys *seal.Keys
	}
	var srvs []fleetServer
	for i := 0; i < nServers; i++ {
		sid := id(c.must("POST", "/api/servers", map[string]any{"name": fmt.Sprintf("s%d", i), "protocols": []string{}}, 201)["server"].(map[string]any)["id"])
		if _, err := h.p.db.Exec1(`UPDATE servers SET first_seen_at = ?, online = 1, last_seen_at = ?, ipv4 = ? WHERE id = ?`,
			now(), now(), fmt.Sprintf("198.51.%d.%d", 100+i/250, i%250+1), sid); err != nil {
			t.Fatal(err)
		}
		s, _ := h.p.serverByID(ctx, sid)
		keys, err := seal.Derive(s.Secret)
		if err != nil {
			t.Fatal(err)
		}
		srvs = append(srvs, fleetServer{sid, keys})
	}
	perfOn()

	// every report of the run, built ahead: 25 users online on each server, their traffic, the
	// addresses they came from and where they went
	type job struct {
		at   time.Duration
		srv  int
		body []byte
	}
	var jobs []job
	start := time.Now().Add(2 * time.Second)
	wire := 0
	for i, s := range srvs {
		offset := time.Duration(i) * time.Duration(every) * time.Second / time.Duration(nServers)
		for k := 0; ; k++ {
			at := offset + time.Duration(k*every)*time.Second
			if at >= time.Duration(secs)*time.Second {
				break
			}
			ts := start.Add(at).Unix()
			var tr []proto.UserTraffic
			var online []proto.OnlineUser
			var ips []proto.IPSeen
			var dests []proto.DestSeen
			var rates []proto.UserRate
			for u := 0; u < perReport; u++ {
				sub := int64((i*perReport+u+k*7)%nUsers + 1)
				ip := fmt.Sprintf("203.0.%d.%d", (i+u)%250, u+1)
				tr = append(tr, proto.UserTraffic{Sub: sub, Node: 1, Up: 200_000, Down: 3_000_000})
				online = append(online, proto.OnlineUser{Sub: sub, Node: 1, IPs: []proto.OnlineIP{{IP: ip, Since: ts - 300, Last: ts}}})
				ips = append(ips, proto.IPSeen{Sub: sub, Node: 1, IP: ip, First: ts - 300, Last: ts, Conns: 4})
				dests = append(dests, proto.DestSeen{Sub: sub, Node: 1, Host: fmt.Sprintf("site%d.example.com", (u+k)%60), Port: 443, Net: "tcp", Conns: 3, Last: ts})
				rates = append(rates, proto.UserRate{Sub: sub, Up: 20_000, Down: 300_000})
			}
			rep := proto.Report{Instance: "fleet", Batch: &proto.Batch{Seq: int64(k + 1), From: ts - every, To: ts, Traffic: tr, IPs: ips, Dests: dests,
				NIC: proto.NICDelta{RX: 90_000_000, TX: 88_000_000}},
				Live: &proto.Live{TS: ts, Online: online, Rates: rates, Cores: map[string]proto.CoreStatus{"xray": {Running: true, Version: "25.1.1"}}}}
			plain, _ := json.Marshal(rep)
			body := s.keys.Seal("/agent/v1/report", plain)
			wire += len(body)
			jobs = append(jobs, job{at: at, srv: i, body: body})
		}
	}
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].at < jobs[b].at })

	var mu sync.Mutex
	lat := map[string][]time.Duration{}
	var failed, sockBytes atomic.Int64 // what went over the sockets, both ways (bodies and headers)
	note := func(what string, d time.Duration, ok bool) {
		mu.Lock()
		lat[what] = append(lat[what], d)
		mu.Unlock()
		if !ok {
			failed.Add(1)
		}
	}
	agentHTTP := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 512}}

	// memory, every 200 ms
	var peakHeap, peakSys uint64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tk := time.NewTicker(200 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				var ms runtime.MemStats
				runtime.ReadMemStats(&ms)
				peakHeap, peakSys = max(peakHeap, ms.HeapInuse), max(peakSys, ms.Sys)
			}
		}
	}()
	runtime.GC()
	var ms0 runtime.MemStats
	runtime.ReadMemStats(&ms0)
	io0, cpu0, wc0 := diskWrites(), cpuNow(), ioField("wchar")
	for time.Now().Before(start) {
		time.Sleep(time.Millisecond)
	}
	t0 := time.Now()

	// the servers
	for _, j := range jobs {
		j := j
		wg.Add(1)
		go func() {
			defer wg.Done()
			time.Sleep(time.Until(t0.Add(j.at)))
			req, _ := http.NewRequest(http.MethodPost, h.srv.URL+"/agent/v1/report", bytes.NewReader(j.body))
			req.Header.Set("Content-Type", seal.ContentType)
			signed(req, srvs[j.srv].id, srvs[j.srv].keys, j.body)
			b := time.Now()
			resp, err := agentHTTP.Do(req)
			ok := err == nil && resp.StatusCode == http.StatusOK
			if err == nil {
				n, _ := io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				sockBytes.Add(int64(len(j.body)) + n + headerBytes(req.Header) + headerBytes(resp.Header) + 64)
			}
			note("report", time.Since(b), ok)
		}()
	}
	// the people looking: the overview page refreshes its figures and live traffic every 2 seconds
	for v := 0; v < nViewers; v++ {
		vc := h.browser()
		vc.login("owner", "owner-password-1")
		wg.Add(1)
		go func(v int) {
			defer wg.Done()
			time.Sleep(time.Duration(v) * 2 * time.Second / time.Duration(nViewers))
			for time.Since(t0) < time.Duration(secs)*time.Second {
				for _, path := range []string{"/api/overview", "/api/live"} {
					req, _ := http.NewRequest(http.MethodGet, h.srv.URL+path, nil)
					req.Header.Set("X-Meridian", "1")
					b := time.Now()
					resp, err := vc.http.Do(req)
					ok := err == nil && resp.StatusCode == http.StatusOK
					if err == nil {
						n, _ := io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
						sockBytes.Add(n + headerBytes(req.Header) + headerBytes(resp.Header) + 64)
					}
					note(strings.TrimPrefix(path, "/api/"), time.Since(b), ok)
				}
				time.Sleep(2 * time.Second)
			}
		}(v)
	}
	time.Sleep(time.Duration(secs) * time.Second)
	close(stop)
	wg.Wait()
	wall := time.Since(t0)
	cpu := cpuNow() - cpu0
	h.p.db.Exec1(`PRAGMA wal_checkpoint(PASSIVE)`)
	written := diskWrites() - io0
	sqliteBytes := ioField("wchar") - wc0 - sockBytes.Load()

	q := func(d []time.Duration, p float64) float64 {
		if len(d) == 0 {
			return 0
		}
		sort.Slice(d, func(a, b int) bool { return d[a] < d[b] })
		return float64(d[min(len(d)-1, int(float64(len(d))*p))].Microseconds()) / 1000
	}
	t.Logf("fleet: %d servers reporting every %ds, %d users, %d viewers, %ds", nServers, every, nUsers, nViewers, secs)
	t.Logf("processor: %.2f cores on average (%.1f s in %.1f s)", cpu.Seconds()/wall.Seconds(), cpu.Seconds(), wall.Seconds())
	t.Logf("memory: heap in use %.0f MB at the start, %.0f MB at the peak; from the system %.0f MB at the peak", mb(ms0.HeapInuse), mb(peakHeap), mb(peakSys))
	t.Logf("disk writes: %.1f MB (%.1f KB per report, %.0f MB an hour)", mb(uint64(written)), float64(written)/1024/float64(len(jobs)),
		mb(uint64(float64(written)*3600/wall.Seconds())))
	t.Logf("database writes: %.1f MB written by the panel's own write calls (%.1f KB per report, %.0f MB an hour) - the disk-level figure above also counts the kernel writing the same pages again",
		mb(uint64(sqliteBytes)), float64(sqliteBytes)/1024/float64(len(jobs)), mb(uint64(float64(sqliteBytes)*3600/wall.Seconds())))
	t.Logf("telemetry: %d bytes per report on average (sealed body), %.0f KB an hour per server", wire/len(jobs), float64(wire)/float64(nServers)*3600/float64(secs)/1024)
	for _, what := range []string{"report", "overview", "live"} {
		d := lat[what]
		t.Logf("%-8s %5d requests: p50 %7.1f ms, p95 %7.1f ms, p99 %7.1f ms, max %7.1f ms", what, len(d), q(d, .5), q(d, .95), q(d, .99), q(d, 1))
	}
	if n := failed.Load(); n > 0 {
		t.Errorf("%d requests failed", n)
	}
}

func mb(b uint64) float64 { return float64(b) / (1 << 20) }

func cpuNow() time.Duration {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// diskWrites is what this process has sent to the disk (Linux); 0 elsewhere.
func diskWrites() int64 { return ioField("write_bytes") }

// ioField reads a figure of /proc/self/io (Linux; 0 elsewhere): wchar is every byte passed to write
// calls (files and sockets), write_bytes what reached the disk layer.
func ioField(name string) int64 {
	b, err := os.ReadFile("/proc/self/io")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, name+": "); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			return n
		}
	}
	return 0
}

func headerBytes(h http.Header) int64 {
	n := int64(0)
	for k, vs := range h {
		for _, v := range vs {
			n += int64(len(k) + len(v) + 4)
		}
	}
	return n
}
