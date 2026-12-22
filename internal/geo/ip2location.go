package geo

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

// A second opinion on where users are: IP2Location LITE (CC BY-SA 4.0), for a supervisor who has a free
// IP2Location account and saves its download token. Where answers from it, and from DB-IP for whatever
// it does not know. Country rules and servers' places stay with DB-IP (Lookup, Countries): changing
// who a country rule lets in is not what choosing where users are shown should do.
//
// A downloaded file takes the place of the last one only once it opens and knows well-known addresses.

const (
	altPrefix   = "ip2location-"
	altMax      = 1 << 30 // the largest file, unpacked
	altRetry    = 12 * time.Hour
	altCacheMax = 50000
)

var (
	altURL   = "https://www.ip2location.com/download" // tests point it at a stand-in
	altCheck = checkAlt                               // tests replace it
	// AltTokenRE is what an IP2Location download token looks like.
	AltTokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	AltCodeRE  = regexp.MustCompile(`^[A-Z0-9]{3,40}$`)
)

// AltSetup is what the supervisor's IP2Location account gives: the download token, and the codes of the two
// databases as its Download page lists them (MMDB edition; "" = the usual ones).
type AltSetup struct {
	Token string `json:"token"`
	City  string `json:"city,omitempty"`
	ASN   string `json:"asn,omitempty"`
}

// The usual codes. IP2Location says them only on an account's Download page, so they can be changed.
const (
	AltCity = "DB11LITEMMDB"
	AltASN  = "DBASNLITEMMDB"
)

func (s AltSetup) code(kind string) string {
	if kind == "asn" {
		return cmp.Or(s.ASN, AltASN)
	}
	return cmp.Or(s.City, AltCity)
}

// AltStatus is how the second source is doing.
type AltStatus struct {
	On      bool   // a token is saved
	Ready   bool   // a database is in use
	Date    string // which one: the day of its release
	Loading bool
	Err     string // why the last download failed
}

type altSource struct {
	mu      sync.RWMutex
	setup   AltSetup
	city    *maxminddb.Reader
	asn     *maxminddb.Reader
	date    string
	loading bool
	err     string
	wake    chan struct{}

	cmu   sync.Mutex
	cache map[string]*Info
}

// UseAlt sets the IP2Location account's token (none turns it off and deletes its files). The download starts by
// itself (Maintain).
func (d *DB) UseAlt(setup AltSetup) {
	a := &d.alt
	a.mu.Lock()
	changed := a.setup != setup
	a.setup, a.err = setup, ""
	if setup.Token == "" {
		a.close()
		if d.dir != "" {
			old, _ := filepath.Glob(filepath.Join(d.dir, altPrefix+"*.mmdb"))
			for _, f := range old {
				os.Remove(f)
			}
		}
	}
	if a.wake == nil {
		a.wake = make(chan struct{}, 1)
	}
	wake := a.wake
	a.mu.Unlock()
	a.forget()
	if changed && setup.Token != "" {
		d.loadAlt()
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// close lets the databases go (under mu).
func (a *altSource) close() {
	if a.city != nil {
		a.city.Close()
	}
	if a.asn != nil {
		a.asn.Close()
	}
	a.city, a.asn, a.date = nil, nil, ""
}

func (a *altSource) forget() {
	a.cmu.Lock()
	a.cache = nil
	a.cmu.Unlock()
}

// Alt says how the second source is doing.
func (d *DB) Alt() AltStatus {
	a := &d.alt
	a.mu.RLock()
	defer a.mu.RUnlock()
	return AltStatus{On: a.setup.Token != "", Ready: a.city != nil, Date: a.date, Loading: a.loading, Err: a.err}
}

// loadAlt opens the newest files kept.
func (d *DB) loadAlt() {
	if d.dir == "" {
		return
	}
	open := func(kind string) (*maxminddb.Reader, string) {
		path := latest(d.dir, altPrefix+kind+"-")
		if path == "" {
			return nil, ""
		}
		r, err := maxminddb.Open(path)
		if err != nil {
			slog.Warn("ip2location database", "err", err)
			return nil, ""
		}
		return r, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), altPrefix+kind+"-"), ".mmdb")
	}
	city, date := open("city")
	asn, _ := open("asn")
	a := &d.alt
	a.mu.Lock()
	a.close()
	a.city, a.asn, a.date = city, asn, date
	a.mu.Unlock()
	a.forget()
}

// Where is where a user's address is, as the pages show it: the second source's answer when it is on
// and knows the address, else DB-IP's.
func (d *DB) Where(ip string) *Info {
	if d == nil || ip == "" {
		return nil
	}
	a := &d.alt
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.city == nil {
		return d.Lookup(ip)
	}
	a.cmu.Lock()
	v, ok := a.cache[ip]
	a.cmu.Unlock()
	if ok {
		return v
	}
	addr, err := netip.ParseAddr(strings.Trim(ip, "[]"))
	if err != nil {
		return nil
	}
	addr = addr.Unmap()
	base := d.Lookup(ip)
	out := base
	var rec map[string]any
	if a.city.Lookup(addr).Decode(&rec) == nil {
		if info := altPlace(rec); info != nil {
			if base != nil {
				info.ASN, info.Org = base.ASN, base.Org
			}
			out = info
		}
	}
	if a.asn != nil {
		var rec map[string]any
		if a.asn.Lookup(addr).Decode(&rec) == nil {
			if n, org := altNetwork(rec); n != 0 {
				info := Info{}
				if out != nil {
					info = *out
				}
				info.ASN, info.Org = n, org
				out = &info
			}
		}
	}
	a.cmu.Lock()
	if a.cache == nil || len(a.cache) > altCacheMax {
		a.cache = map[string]*Info{}
	}
	a.cache[ip] = out
	a.cmu.Unlock()
	return out
}

// altPlace reads a place record, in GeoIP2's form (country.iso_code, city.names.en, location) or
// under IP2Location's own column names. Unknown places are "-" there.
func altPlace(rec map[string]any) *Info {
	text := func(path ...string) string {
		var v any = rec
		for _, k := range path {
			m, ok := v.(map[string]any)
			if !ok {
				return ""
			}
			v = m[k]
		}
		if s, ok := v.(string); ok && s != "-" {
			return s
		}
		return ""
	}
	num := func(m any, key string) float64 {
		if m, ok := m.(map[string]any); ok {
			switch v := m[key].(type) {
			case float64:
				return v
			case float32:
				return float64(v)
			case string:
				f, _ := strconv.ParseFloat(v, 64)
				return f
			}
		}
		return 0
	}
	first := func(list ...string) string {
		for _, s := range list {
			if s != "" {
				return s
			}
		}
		return ""
	}
	cc := strings.ToUpper(first(text("country", "iso_code"), text("country_code")))
	if !Codes[cc] {
		return nil
	}
	in := &Info{Country: cc, City: first(text("city", "names", "en"), text("city_name"), text("city"))}
	if in.Lat, in.Lon = num(rec["location"], "latitude"), num(rec["location"], "longitude"); in.Lat == 0 && in.Lon == 0 {
		in.Lat, in.Lon = num(rec, "latitude"), num(rec, "longitude")
	}
	return in
}

// altNetwork reads a network record: its number and who owns it.
func altNetwork(rec map[string]any) (uint, string) {
	var n uint
	for _, k := range []string{"autonomous_system_number", "asn"} {
		if s := strings.TrimPrefix(strings.ToUpper(fmt.Sprint(rec[k])), "AS"); n == 0 {
			if v, err := strconv.ParseUint(s, 10, 32); err == nil {
				n = uint(v)
			}
		}
	}
	for _, k := range []string{"autonomous_system_organization", "as", "as_name"} {
		if s, ok := rec[k].(string); ok && s != "" && s != "-" {
			return n, s
		}
	}
	return n, ""
}

// altPeriod is the latest release at t: LITE comes out on the 1st and the 15th (UTC).
func altPeriod(t time.Time) string {
	t = t.UTC()
	day := 1
	if t.Day() >= 15 {
		day = 15
	}
	return time.Date(t.Year(), t.Month(), day, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// maintainAlt downloads each release once, while a token is saved.
func (d *DB) maintainAlt(ctx context.Context) {
	a := &d.alt
	a.mu.Lock()
	if a.wake == nil {
		a.wake = make(chan struct{}, 1)
	}
	wake := a.wake
	a.mu.Unlock()
	for {
		select {
		case <-wake: // asked for already: this turn does it
		default:
		}
		// a day's grace: the release is there some time during its day
		d.updateAlt(ctx, altPeriod(time.Now().Add(-24*time.Hour)))
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(altRetry):
		}
	}
}

func (d *DB) updateAlt(ctx context.Context, period string) {
	a := &d.alt
	a.mu.Lock()
	setup := a.setup
	if setup.Token == "" {
		a.mu.Unlock()
		return
	}
	a.loading = true
	a.mu.Unlock()
	changed := false
	var failed error
	for _, kind := range []string{"city", "asn"} {
		path := filepath.Join(d.dir, altPrefix+kind+"-"+period+".mmdb")
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := downloadAlt(ctx, setup, kind, path); err != nil {
			failed = errors.Join(failed, err)
			slog.Warn("ip2location download", "db", setup.code(kind), "err", err)
			continue
		}
		changed = true
		old, _ := filepath.Glob(filepath.Join(d.dir, altPrefix+kind+"-*.mmdb"))
		for _, f := range old {
			if f != path {
				os.Remove(f)
			}
		}
	}
	a.mu.Lock()
	a.loading, a.err = false, ""
	if failed != nil {
		a.err = failed.Error()
	}
	still := a.setup.Token != ""
	a.mu.Unlock()
	if changed && still {
		d.loadAlt()
	} else if !still { // turned off meanwhile: nothing of it stays
		d.UseAlt(AltSetup{})
	}
}

// downloadAlt fetches one database: a ZIP with the .mmdb in it, or a line of text saying why not. The
// token is in the address, so errors never carry it.
func downloadAlt(ctx context.Context, setup AltSetup, kind, path string) error {
	token := setup.Token
	hide := func(err error) error { return errors.New(strings.ReplaceAll(err.Error(), token, "***")) }
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, altURL+"?"+url.Values{"token": {token}, "file": {setup.code(kind)}}.Encode(), nil)
	if err != nil {
		return hide(err)
	}
	c := &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		// the files themselves are in IP2Location's storage at Cloudflare; the address with the token
		// does not go along as the referrer
		r.Header.Del("Referer")
		h := r.URL.Hostname()
		if len(via) > 3 || r.URL.Scheme != "https" || h != "ip2location.com" && !strings.HasSuffix(h, ".ip2location.com") && !strings.HasSuffix(h, ".r2.cloudflarestorage.com") {
			return errors.New("IP2Location sent the download somewhere unexpected")
		}
		return nil
	}}
	resp, err := c.Do(req)
	if err != nil {
		return hide(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("IP2Location answered %s", resp.Status)
	}
	zipped := path + ".zip.part"
	defer os.Remove(zipped)
	if err := copyTo(zipped, resp.Body); err != nil {
		return hide(err)
	}
	z, err := zip.OpenReader(zipped)
	if err != nil {
		said := ""
		if f, err := os.Open(zipped); err == nil {
			b, _ := io.ReadAll(io.LimitReader(f, 160))
			f.Close()
			said = strings.TrimSpace(strings.Map(func(r rune) rune {
				if r < 32 || r > 126 {
					return ' '
				}
				return r
			}, string(b)))
		}
		if said == "" || strings.HasPrefix(said, "<") {
			said = "no database in the answer - check the token"
		}
		return hide(fmt.Errorf("IP2Location says: %s", said))
	}
	defer z.Close()
	for _, f := range z.File {
		if !strings.EqualFold(filepath.Ext(f.Name), ".mmdb") {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		tmp := path + ".part"
		err = copyTo(tmp, in)
		in.Close()
		if err == nil {
			err = altCheck(kind, tmp)
		}
		if err != nil {
			os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, path)
	}
	return errors.New("IP2Location sent a ZIP file without a database in it")
}

func copyTo(path string, in io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(in, altMax+1))
	if err == nil && n > altMax {
		err = errors.New("the file is larger than a database can be")
	}
	return errors.Join(err, f.Close())
}

// checkAlt refuses a file that does not know well-known addresses: one in a form this panel cannot
// read would otherwise leave every user without a place.
func checkAlt(kind, path string) error {
	r, err := maxminddb.Open(path)
	if err != nil {
		return fmt.Errorf("the downloaded database cannot be read: %w", err)
	}
	defer r.Close()
	for _, ip := range []string{"8.8.8.8", "9.9.9.9"} {
		var rec map[string]any
		if r.Lookup(netip.MustParseAddr(ip)).Decode(&rec) != nil {
			continue
		}
		if n, _ := altNetwork(rec); kind == "asn" && n != 0 || kind == "city" && altPlace(rec) != nil {
			return nil
		}
	}
	return errors.New("the downloaded database is in a form this panel does not know - DB-IP stays in use")
}
