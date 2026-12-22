package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"meridian/internal/proto"
	"meridian/internal/update"
)

// The proxy software follows its official releases (Settings › core_auto_upgrade): once a day - at two in
// the morning, before the night's installs - the panel asks GitHub for the newest release of Xray,
// Hysteria, realm, mieru and sing-box. A newer one becomes the version in Settings: new servers install it,
// and running ones follow between 03:00 and 05:00 (coreupgrades.go), when Rosélune itself updates too.
//
// Only finished releases count, never a pre-release, and only once every file servers need is there with its
// checksum. A release that did not run on a server (its agent went back to the version before) is passed
// over for good: Settings go back too, no other server tries it, and the next release has its turn.
//
// snell-server is not among them: it is closed source and has no releases on GitHub.

// followed are the cores that follow their releases, in the order they are shown.
var followed = []struct {
	core, label string
	set         func(*Settings) *string
}{
	{"xray", "Xray", func(s *Settings) *string { return &s.XrayVersion }},
	{"hysteria", "Hysteria", func(s *Settings) *string { return &s.HysteriaVersion }},
	{"realm", "realm", func(s *Settings) *string { return &s.RealmVersion }},
	{"mita", "mieru", func(s *Settings) *string { return &s.MitaVersion }},
	{"sing-box", "sing-box", func(s *Settings) *string { return &s.SingBoxVersion }},
}

// coreFollow is what the panel remembers of the cores' releases (settings key "core_follow").
type coreFollow struct {
	CheckedAt int64                  `json:"checked_at"`
	Cores     map[string]*coreLatest `json:"cores"`
}

type coreLatest struct {
	Version   string `json:"version"` // the newest release
	URL       string `json:"url"`
	Published int64  `json:"published"`
	Error     string `json:"error,omitempty"` // why the last look found nothing
	Before    string `json:"before,omitempty"`
	Skip      string `json:"skip,omitempty"` // a release that did not run on a server: never installed
	SkipWhy   string `json:"skip_why,omitempty"`
}

func (p *Panel) coreFollow() coreFollow {
	st := coreFollow{Cores: map[string]*coreLatest{}}
	var raw string
	if p.db.QueryRow(`SELECT value FROM settings WHERE key = 'core_follow'`).Scan(&raw) == nil {
		_ = json.Unmarshal([]byte(raw), &st)
	}
	if st.Cores == nil {
		st.Cores = map[string]*coreLatest{}
	}
	for _, f := range followed {
		if st.Cores[f.core] == nil {
			st.Cores[f.core] = &coreLatest{}
		}
	}
	return st
}

func (p *Panel) saveCoreFollow(st coreFollow) {
	b, _ := json.Marshal(st)
	_, err := p.db.Exec1(`INSERT INTO settings (key, value) VALUES ('core_follow', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(b))
	logErr("the cores' releases", err)
}

// followDue says whether it is time to look: at two in the morning, or once a day has passed (the panel was
// off then).
func followDue(checked int64, t time.Time) bool {
	since := t.Sub(time.Unix(checked, 0))
	return since >= 24*time.Hour || t.Hour() == 2 && since >= 2*time.Hour
}

// followJob looks for new releases when it is time (every minute's look; the asking is once a day).
func (p *Panel) followJob(ctx context.Context) {
	if os.Getenv("MERIDIAN_NO_UPDATE_CHECK") != "" || !p.settings().CoreAutoUpgrade ||
		!followDue(p.coreFollow().CheckedAt, time.Now().In(p.loc())) || !p.followBusy.CompareAndSwap(false, true) {
		return
	}
	go func() { // GitHub may be slow
		defer p.followBusy.Store(false)
		p.checkCores(ctx)
	}()
}

// followSoon has the releases looked at within a minute: the supervisor just turned following on.
func (p *Panel) followSoon() {
	p.followMu.Lock()
	defer p.followMu.Unlock()
	st := p.coreFollow()
	st.CheckedAt = 0
	p.saveCoreFollow(st)
}

// githubReleases is where releases are looked up; tests point it elsewhere.
var githubReleases = "https://api.github.com"

// latestCore asks GitHub for the newest finished release of a core, with the checksums of its files.
func latestCore(ctx context.Context, core string) (coreLatest, map[string]string, error) {
	rel := coreReleases[core]
	b, err := githubGet(ctx, githubReleases+"/repos/"+rel.repo+"/releases/latest", 4<<20)
	if err != nil {
		return coreLatest{}, nil, err
	}
	var r struct {
		Tag       string    `json:"tag_name"`
		URL       string    `json:"html_url"`
		Published time.Time `json:"published_at"`
		Draft     bool      `json:"draft"`
		Pre       bool      `json:"prerelease"`
		Assets    []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return coreLatest{}, nil, errors.New("GitHub's answer could not be read")
	}
	v := strings.TrimPrefix(strings.TrimPrefix(r.Tag, "app/"), "v")
	if _, ok := update.ParseVersion(v); !ok || !versionRE.MatchString(v) || rel.tag(v) != r.Tag || r.Draft || r.Pre {
		return coreLatest{}, nil, fmt.Errorf("the newest release %q is not one Rosélune installs", cleanName(r.Tag, 40))
	}
	sums := map[string]string{}
	for _, a := range r.Assets {
		d := strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:"))
		if len(d) == 64 && slices.Contains(rel.files(v), a.Name) {
			sums[core+"/"+v+"/"+a.Name] = d
		}
	}
	if len(sums) < len(rel.assets) {
		return coreLatest{}, nil, fmt.Errorf("release %s has not all its files yet", v)
	}
	return coreLatest{Version: v, URL: "https://github.com/" + rel.repo + "/releases/tag/" + r.Tag, Published: r.Published.Unix()}, sums, nil
}

// checkCores looks at every core's releases now and takes the newer ones into Settings - when they follow
// their releases; otherwise it only says what there is.
func (p *Panel) checkCores(ctx context.Context) {
	p.followMu.Lock()
	defer p.followMu.Unlock()
	st := p.coreFollow()
	st.CheckedAt = now()
	set := p.settings()
	var news []string
	for _, f := range followed {
		c := st.Cores[f.core]
		got, sums, err := latestCore(ctx, f.core)
		if err != nil {
			c.Error = cleanNote(err.Error(), 200)
			continue
		}
		c.Version, c.URL, c.Published, c.Error = got.Version, got.URL, got.Published, ""
		have := f.set(&set)
		if !set.CoreAutoUpgrade || got.Version == c.Skip || !update.Newer(got.Version, *have) {
			continue
		}
		p.digests.mu.Lock()
		for k, d := range sums {
			p.digests.m[k] = d
		}
		p.digests.mu.Unlock()
		news = append(news, f.label+" "+*have+" → "+got.Version)
		c.Before, *have = *have, got.Version
	}
	if len(news) > 0 {
		if err := p.takeVersions(set); err != nil {
			logErr("the cores' new versions", err)
			return
		}
		p.event(0, "info", "core_release", 0, 0, 0, "New releases: "+strings.Join(news, ", ")+". New servers install them; running ones follow at night (03:00-05:00), one at a time", nil)
	}
	p.saveCoreFollow(st)
}

// takeVersions puts set's core versions into Settings as they are now, and has the servers told.
func (p *Panel) takeVersions(set Settings) error {
	cur := p.settings()
	for _, f := range followed {
		*f.set(&cur) = *f.set(&set)
	}
	if err := p.saveSettings(cur); err != nil {
		return err
	}
	p.digests.kick()
	return p.compileAll(context.Background())
}

// coreSetbacks looks for automatic upgrades that went back because the new version did not run: that
// release is passed over from then on, on every server.
func (p *Panel) coreSetbacks(ctx context.Context) {
	p.followMu.Lock()
	defer p.followMu.Unlock()
	st := p.coreFollow()
	set := p.settings()
	changed := false
	rows, err := p.db.QueryContext(ctx, `SELECT a.kind, a.args, a.output, s.name FROM actions a JOIN servers s ON s.id = a.server_id
		WHERE a.created_by = 0 AND a.status = 'failed' AND a.done_at > ? AND a.kind IN (?, ?, ?, ?) ORDER BY a.id`,
		now()-86400, proto.ActionUpgradeXray, proto.ActionUpgradeHysteria, proto.ActionUpgradeRealm, proto.ActionUpgradeSolo)
	if err != nil {
		return
	}
	type failure struct{ kind, args, output, server string }
	var list []failure
	for rows.Next() {
		var x failure
		if rows.Scan(&x.kind, &x.args, &x.output, &x.server) == nil && (strings.Contains(x.output, "rolled back") || strings.Contains(x.output, "is rejected by")) {
			list = append(list, x)
		}
	}
	rows.Close()
	for _, x := range list {
		var tried map[string]string // core -> version
		if json.Unmarshal([]byte(x.args), &tried) != nil {
			continue
		}
		for _, f := range followed {
			v := tried[f.core]
			c := st.Cores[f.core]
			// one action may upgrade two programs: only the one that is named went back
			if v == "" || v == c.Skip || *f.set(&set) != v || x.kind == proto.ActionUpgradeSolo && !strings.Contains(x.output, f.core+" "+v+" did not stay up") {
				continue
			}
			c.Skip, c.SkipWhy = v, cleanNote(x.server+": "+firstLine(x.output), 300)
			changed = true
			back := "; Settings keep it for new servers - choose another version there"
			if c.Before != "" && c.Before != v {
				*f.set(&set) = c.Before
				back = " and new servers install " + c.Before + " again"
			}
			p.event(0, "warn", "core_release", 0, 0, 0, fmt.Sprintf("%s %s did not run on %s, which went back to the version before. No other server installs it%s. The next release is tried again",
				f.label, v, x.server, back), nil)
		}
	}
	if !changed {
		return
	}
	logErr("the cores' versions", p.takeVersions(set))
	p.saveCoreFollow(st)
}

// ---------------------------------------------------------------- what the pages show

type coreView struct {
	Name      string `json:"name" doc:"Xray, Hysteria, realm, mieru, sing-box or snell-server"`
	Version   string `json:"version" doc:"The version in Settings: new servers install it"`
	Latest    string `json:"latest" doc:"The newest release on GitHub (empty: not looked up yet, or not on GitHub)"`
	URL       string `json:"url"`
	Published int64  `json:"published"`
	Error     string `json:"error" doc:"Why the last look found nothing"`
	Behind    int    `json:"behind" doc:"Servers that run an older version"`
	Skipped   string `json:"skipped" doc:"A release that is passed over because it did not run on a server"`
	SkipWhy   string `json:"skip_why"`
	Follows   bool   `json:"follows" doc:"Whether it can follow its releases (snell-server cannot: it has none on GitHub)"`
}

func (p *Panel) coreViews(ctx context.Context) ([]coreView, int64) {
	st, set := p.coreFollow(), p.settings()
	behind := map[string]int{}
	if servers, err := p.serversOf(ctx, 0); err == nil {
		for _, s := range servers {
			if s.Guest {
				continue
			}
			for core, v := range p.coresOf(s) {
				if want := wanted(set, core); update.Newer(want, v) {
					behind[core]++
				}
			}
		}
	}
	var out []coreView
	for _, f := range followed {
		c := st.Cores[f.core]
		out = append(out, coreView{Name: f.label, Version: *f.set(&set), Latest: c.Version, URL: c.URL, Published: c.Published, Error: c.Error,
			Behind: behind[f.core], Skipped: c.Skip, SkipWhy: c.SkipWhy, Follows: true})
	}
	return append(out, coreView{Name: "snell-server", Version: set.SnellVersion}), st.CheckedAt
}

func wanted(set Settings, core string) string {
	for _, f := range followed {
		if f.core == core {
			return *f.set(&set)
		}
	}
	return ""
}
