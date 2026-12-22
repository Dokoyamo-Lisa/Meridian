package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"meridian/internal/proto"
)

func TestSiteOf(t *testing.T) {
	for host, want := range map[string]string{
		"www.youtube.com":            "youtube.com",
		"rr3---sn-x.googlevideo.com": "youtube.com",
		"i.ytimg.com":                "youtube.com",
		"pbs.twimg.com":              "x.com",
		"raw.githubusercontent.com":  "github.com",
		"news.bbc.co.uk":             "bbc.co.uk",
		"www.example.com.cn":         "example.com.cn",
		"shop.example.co.jp":         "example.co.jp",
		"WWW.Example.COM.":           "example.com",
		"cdn.oaistatic.com":          "chatgpt.com",
		"api.openai.com":             "openai.com", // a site of its own, not ChatGPT
		"203.0.113.7":                "203.0.113.7",
		"[2001:db8::1]":              "2001:db8::1",
		"::ffff:192.0.2.1":           "192.0.2.1",
		"router":                     "router",
		"":                           "",
	} {
		if got := siteOf(host); got != want {
			t.Errorf("siteOf(%q) = %q, want %q", host, got, want)
		}
	}
	d := testDB(t, t.TempDir())
	defer d.Close()
	for host, want := range map[string]bool{
		"connectivitycheck.gstatic.com": true, "captive.apple.com": true, "ocsp.digicert.com": true, "time.nist.gov": true,
		"dns.google": true, "1.courier-push-apple.com.akadns.net": false, "time.com": false, "www.youtube.com": false,
		"crl.example.org": true, "crlfans.com": false,
	} {
		cond, args := noiseSQL("host")
		var kept int
		if err := d.QueryRow(`SELECT COUNT(*) FROM (SELECT CAST(? AS TEXT) AS host) AS x WHERE `+cond, append([]any{host}, args...)...).Scan(&kept); err != nil {
			t.Fatal(err)
		}
		if got := kept == 0; got != want {
			t.Errorf("noise %q: %v, want %v", host, got, want)
		}
	}
}

func TestDestSites(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := newServer(t, b, "Tokyo")
	ctx := context.Background()
	if err := h.p.db.Write(ctx, func(tx *sql.Tx) error {
		for i := 1; i <= 2; i++ {
			if _, err := tx.Exec(`INSERT INTO subs (id, account_id, name, note, token, uuid, secret, scope, ip_limit, created_at, updated_at, cycle_start)
				VALUES (?, 1, ?, '', ?, ?, ?, '{"all":true}', 3, ?, ?, ?)`, i, fmt.Sprintf("u%d", i), fmt.Sprintf("tok%d", i),
				fmt.Sprintf("00000000-0000-4000-8000-%012d", i), fmt.Sprintf("sec%d", i), now(), now(), now()-3600); err != nil {
				return err
			}
		}
		// recorded before 1.6.4: no site, no hours
		_, err := tx.Exec(`INSERT INTO dest_log (day, sub_id, server_id, host, port, network, conns, bytes, last_seen) VALUES (?, 1, ?, 'old.wikipedia.org', 443, 'tcp', 2, 0, ?)`,
			h.p.dayKey(time.Now()), sid, now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	h.p.backfillSites(ctx)
	var site string
	if err := h.p.db.QueryRow(`SELECT site FROM dest_log WHERE host = 'old.wikipedia.org'`).Scan(&site); err != nil || site != "wikipedia.org" {
		t.Fatalf("backfill: %q %v", site, err)
	}

	srv, err := h.p.serverByID(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	report := func(seq int64, ts int64, dests ...proto.DestSeen) {
		t.Helper()
		rep := &proto.Report{Instance: "i1", Live: &proto.Live{TS: ts}, Batch: &proto.Batch{Seq: seq, From: ts - 10, To: ts, Dests: dests}}
		if seq == 1 {
			rep.Hello = &proto.Hello{Version: proto.Version, AgentVersion: Version}
		}
		if _, err := h.p.ingest(ctx, srv, rep); err != nil {
			t.Fatal(err)
		}
	}
	// a page load: 80 connections at once, one hour; a site visited at three hours of the day
	base := time.Now().Truncate(time.Hour).Add(-3 * time.Hour).Unix()
	report(1, base+60, proto.DestSeen{Sub: 1, Host: "burst.example.com", Port: 443, Net: "tcp", Conns: 80, Last: base + 60},
		proto.DestSeen{Sub: 1, Host: "www.youtube.com", Port: 443, Net: "tcp", Conns: 3, Last: base + 60},
		proto.DestSeen{Sub: 1, Host: "captive.apple.com", Port: 80, Net: "tcp", Conns: 1, Last: base + 60},
		proto.DestSeen{Sub: 1, Host: "198.51.100.9", Port: 443, Net: "tcp", Conns: 1, Last: base + 60})
	report(2, base+3600+60, proto.DestSeen{Sub: 1, Host: "i.ytimg.com", Port: 443, Net: "udp", Conns: 2, Last: base + 3660})
	report(3, base+7200+60, proto.DestSeen{Sub: 2, Host: "rr1---sn-a.googlevideo.com", Port: 443, Net: "udp", Conns: 1, Last: base + 7260})

	list := b.must("GET", "/api/dests/sites?days=1", nil, 200)
	sites := list["sites"].([]any)
	if len(sites) == 0 {
		t.Fatal("no sites")
	}
	top := sites[0].(map[string]any)
	if top["site"] != "youtube.com" || top["active_days"].(float64) != 1 || top["active_hours"].(float64) != 3 ||
		top["conns"].(float64) != 6 || top["subdomain_count"].(float64) != 3 || len(top["users"].([]any)) != 2 {
		t.Fatalf("often visited first: %v", top)
	}
	for _, x := range sites {
		s := x.(map[string]any)["site"]
		if s == "apple.com" || s == "198.51.100.9" {
			t.Fatalf("background names and addresses are hidden by default: %v", sites)
		}
	}
	byConns := b.must("GET", "/api/dests/sites?days=1&sort=conns", nil, 200)["sites"].([]any)
	if byConns[0].(map[string]any)["site"] != "example.com" {
		t.Fatalf("by connections: %v", byConns[0])
	}
	all := b.must("GET", "/api/dests/sites?days=1&hide_ip=0&hide_noise=0", nil, 200)["sites"].([]any)
	seen := map[any]bool{}
	for _, x := range all {
		seen[x.(map[string]any)["site"]] = true
	}
	if !seen["apple.com"] || !seen["198.51.100.9"] || !seen["wikipedia.org"] {
		t.Fatalf("asked for everything: %v", seen)
	}
	one := b.must("GET", "/api/dests/sites?days=1&user=2", nil, 200)["sites"].([]any)
	if len(one) != 1 || one[0].(map[string]any)["site"] != "youtube.com" {
		t.Fatalf("one user: %v", one)
	}
	b.must("GET", "/api/dests/sites?sort=bytes", nil, 400)

	// the names of one site
	var names []map[string]any
	if code, _, raw := b.do("GET", "/api/dests?days=1&site=youtube.com", nil); code != 200 || json.Unmarshal(raw, &names) != nil {
		t.Fatalf("a site's names: %d %s", code, raw)
	}
	if len(names) != 3 {
		t.Fatalf("a site's names: %v", names)
	}

	// users' sessions and read-only tokens are kept out like everywhere else
	anon := h.browser()
	if code, _, _ := anon.do("GET", "/api/dests/sites", nil); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}
