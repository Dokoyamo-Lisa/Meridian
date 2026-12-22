package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"meridian/internal/proto"
)

// TestCoreFollow: the proxy software follows its releases - finished ones with every file only - into
// Settings; servers upgrade one at a time; a version that had to go back on one server is taken out of
// Settings, no other server tries it, and the release after it has its turn.
func TestCoreFollow(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	b := h.browser()
	b.login("owner", "owner-password-1")

	rel := map[string]string{"xray": "v27.1.1", "hysteria": "app/v2.99.0", "realm": "v2.99.0", "mita": "v3.99.0", "sing-box": "v1.99.0"}
	pre, half := "hysteria", "realm" // a pre-release, and one whose files are not all there yet
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for core, c := range coreReleases {
			if r.URL.Path != "/repos/"+c.repo+"/releases/latest" {
				continue
			}
			var assets []map[string]string
			for _, f := range c.files(strings.TrimPrefix(strings.TrimPrefix(rel[core], "app/"), "v")) {
				assets = append(assets, map[string]string{"name": f, "digest": "sha256:" + strings.Repeat("ab", 32)})
			}
			if core == half {
				assets = assets[:1]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": rel[core], "prerelease": core == pre, "published_at": "2026-12-01T00:00:00Z", "assets": assets})
			return
		}
		http.NotFound(w, r)
	}))
	defer gh.Close()
	was := githubReleases
	githubReleases = gh.URL
	defer func() { githubReleases = was }()

	old := h.p.settings()
	off := old
	off.CoreAutoUpgrade = false
	if err := h.p.saveSettings(off); err != nil {
		t.Fatal(err)
	}
	h.p.checkCores(ctx)
	if s := h.p.settings(); s.XrayVersion != old.XrayVersion || h.p.coreFollow().Cores["xray"].Version != "27.1.1" {
		t.Errorf("turned off, a look changed Settings: %s, latest %+v", s.XrayVersion, h.p.coreFollow().Cores["xray"])
	}
	if err := h.p.saveSettings(old); err != nil {
		t.Fatal(err)
	}
	h.p.checkCores(ctx)
	s := h.p.settings()
	if s.XrayVersion != "27.1.1" || s.MitaVersion != "3.99.0" || s.SingBoxVersion != "1.99.0" {
		t.Errorf("newer releases are not in Settings: %s %s %s", s.XrayVersion, s.MitaVersion, s.SingBoxVersion)
	}
	if s.HysteriaVersion != old.HysteriaVersion || s.RealmVersion != old.RealmVersion || s.SnellVersion != old.SnellVersion {
		t.Errorf("a pre-release, an unfinished release or snell was taken: %s %s %s", s.HysteriaVersion, s.RealmVersion, s.SnellVersion)
	}
	if !h.p.digests.complete("xray", "27.1.1") {
		t.Error("the release's checksums are not known")
	}
	pre, half = "", ""
	h.p.checkCores(ctx)

	// three servers: two that go back by themselves, and one with an older agent
	var ids []int64
	for i, caps := range []proto.Caps{{CoreBack: true}, {CoreBack: true}, {}} {
		addr := fmt.Sprintf("203.0.113.%d", 10+i)
		sid := id(b.must("POST", "/api/servers", map[string]any{"name": fmt.Sprintf("s%d", i), "address": addr}, 201)["server"].(map[string]any)["id"])
		helloCaps(t, h, sid, addr, caps)
		if _, err := h.p.db.Exec1(`UPDATE servers SET online = 1 WHERE id = ?`, sid); err != nil {
			t.Fatal(err)
		}
		h.p.live.put(sid, proto.Live{TS: now(), Cores: map[string]proto.CoreStatus{"realm": {Running: true, Version: "2.9.0"},
			"mieru": {Running: true, Version: "3.40.0"}, "sing-box": {Running: true, Version: "1.99.0"}}})
		ids = append(ids, sid)
	}
	kinds := []any{proto.ActionUpgradeXray, proto.ActionUpgradeHysteria, proto.ActionUpgradeRealm, proto.ActionUpgradeSolo}
	next := func() (act int64, server int64, kind, args string) {
		t.Helper()
		h.p.nextCoreUpgrade(ctx, kinds)
		h.p.nextCoreUpgrade(ctx, kinds) // one at a time: a second look starts nothing
		var n int
		if err := h.p.db.QueryRow(`SELECT COUNT(*) FROM actions WHERE status = 'pending' AND created_by = 0`).Scan(&n); err != nil || n > 1 {
			t.Fatalf("%d upgrades at once (%v)", n, err)
		}
		_ = h.p.db.QueryRow(`SELECT id, server_id, kind, args FROM actions WHERE status = 'pending' AND created_by = 0`).Scan(&act, &server, &kind, &args)
		return
	}
	done := func(act int64, status, out string) {
		t.Helper()
		if _, err := h.p.db.Exec1(`UPDATE actions SET status = ?, output = ?, done_at = ? WHERE id = ?`, status, out, now(), act); err != nil {
			t.Fatal(err)
		}
	}
	act, server, kind, args := next()
	if server != ids[0] || kind != proto.ActionUpgradeRealm || !strings.Contains(args, `"version":"2.99.0"`) {
		t.Fatalf("first: server %d %s %s", server, kind, args)
	}
	done(act, "failed", "upgrading realm to 2.99.0: realm 2.99.0 did not stay up; rolled back to 2.9.0: unknown field")
	act, server, kind, args = next()
	if server != ids[0] || kind != proto.ActionUpgradeSolo || args != `{"mita":"3.99.0"}` {
		t.Fatalf("second: server %d %s %s", server, kind, args)
	}
	if v := h.p.settings().RealmVersion; v != old.RealmVersion {
		t.Errorf("a version that does not run stays in Settings: %s", v)
	}
	done(act, "done", "")
	h.p.checkCores(ctx)
	if v := h.p.settings().RealmVersion; v != old.RealmVersion {
		t.Errorf("a release that was passed over came back: %s", v)
	}
	rel["realm"] = "v2.99.1"
	h.p.checkCores(ctx)
	if v := h.p.settings().RealmVersion; v != "2.99.1" {
		t.Errorf("the release after it is not taken: %s", v)
	}
	// the first server had its try today; the second follows; the third's agent cannot go back
	for _, want := range []string{proto.ActionUpgradeRealm, proto.ActionUpgradeSolo} {
		act, server, kind, _ = next()
		if server != ids[1] || kind != want {
			t.Fatalf("then: server %d %s, want %s", server, kind, want)
		}
		done(act, "done", "")
	}
	if act, server, kind, _ = next(); act != 0 {
		t.Errorf("nothing is due, yet server %d gets %s", server, kind)
	}

	cores := b.must("GET", "/api/update", nil, 200)["cores"].([]any)
	if len(cores) != 6 || cores[2].(map[string]any)["skipped"] != "2.99.0" || cores[5].(map[string]any)["follows"] != false {
		t.Errorf("what the page shows: %v", cores)
	}
}

// TestFollowDue: at two in the morning, or a day after the last look.
func TestFollowDue(t *testing.T) {
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 10, 0, 0, time.UTC) }
	for _, c := range []struct {
		last, now time.Time
		want      bool
	}{
		{time.Unix(0, 0), at(5, 15), true}, {at(5, 15), at(5, 23), false}, {at(5, 13), at(6, 2), true},
		{at(6, 2), at(6, 2), false}, {at(6, 2), at(7, 1), false}, {at(6, 2), at(7, 2), true}, {at(5, 20), at(6, 2), true},
	} {
		if got := followDue(c.last.Unix(), c.now); got != c.want {
			t.Errorf("looked %s, now %s: %v", c.last, c.now, got)
		}
	}
}

// TestCoreFollowOldPanels: an update of Rosélune does not turn following on; only new panels start with it.
func TestCoreFollowOldPanels(t *testing.T) {
	h := newHarness(t)
	if _, err := h.p.db.Exec1(`UPDATE settings SET value = '{"logo_mark":"rose"}' WHERE key = 'panel'`); err != nil {
		t.Fatal(err)
	}
	if err := h.p.loadSettings(); err != nil {
		t.Fatal(err)
	}
	if h.p.settings().CoreAutoUpgrade {
		t.Error("a panel from before starts to upgrade its servers' cores")
	}
}
