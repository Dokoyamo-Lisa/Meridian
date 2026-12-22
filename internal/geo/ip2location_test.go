package geo

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAltRecords(t *testing.T) {
	geoip := map[string]any{"country": map[string]any{"iso_code": "JP"}, "city": map[string]any{"names": map[string]any{"en": "Osaka"}},
		"location": map[string]any{"latitude": 34.7, "longitude": float32(135.5)}}
	flat := map[string]any{"country_code": "JP", "city_name": "Osaka", "latitude": "34.7", "longitude": "135.5"}
	for name, rec := range map[string]map[string]any{"GeoIP2": geoip, "columns": flat} {
		if in := altPlace(rec); in == nil || in.Country != "JP" || in.City != "Osaka" || in.Lat != 34.7 || in.Lon != 135.5 {
			t.Errorf("%s: %+v", name, in)
		}
	}
	if in := altPlace(map[string]any{"country_code": "-", "city_name": "-"}); in != nil {
		t.Errorf("an unknown address has a place: %+v", in)
	}
	for _, rec := range []map[string]any{{"autonomous_system_number": uint64(13335), "autonomous_system_organization": "Cloudflare"},
		{"asn": "AS13335", "as": "Cloudflare"}} {
		if n, org := altNetwork(rec); n != 13335 || org != "Cloudflare" {
			t.Errorf("%v: %d %q", rec, n, org)
		}
	}
}

func TestAltPeriod(t *testing.T) {
	for day, want := range map[int]string{1: "2026-12-01", 14: "2026-12-01", 15: "2026-12-15", 31: "2026-12-15"} {
		if got := altPeriod(time.Date(2026, 12, day, 5, 0, 0, 0, time.UTC)); got != want {
			t.Errorf("day %d: %s", day, got)
		}
	}
}

// TestAltDownload: the database comes out of the ZIP and stays only if it is usable; IP2Location's
// refusal is said in its words, never with the token; turning it off leaves no file.
func TestAltDownload(t *testing.T) {
	token := strings.Repeat("aB3", 16)
	answer := func() []byte { return []byte("NO PERMISSION for " + token) }
	asked := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != token {
			t.Errorf("asked with %v", r.URL.Query())
		}
		asked[r.URL.Query().Get("file")] = true
		w.Write(answer())
	}))
	defer srv.Close()
	oldURL, oldCheck := altURL, altCheck
	defer func() { altURL, altCheck = oldURL, oldCheck }()
	altURL = srv.URL
	d := &DB{dir: t.TempDir(), cache: map[string]*Info{"198.51.100.7": {Country: "DE"}}}
	d.UseAlt(AltSetup{Token: token, ASN: "OTHERCODE"})
	d.updateAlt(context.Background(), "2026-12-15")
	if st := d.Alt(); !st.On || st.Ready || !strings.Contains(st.Err, "NO PERMISSION") || strings.Contains(st.Err, token) {
		t.Fatalf("refused: %+v", st)
	}
	answer = func() []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		z.Create("LICENSE.TXT")
		f, _ := z.Create("IP2LOCATION-LITE-DB11.MMDB")
		f.Write([]byte("not a database"))
		z.Close()
		return b.Bytes()
	}
	d.updateAlt(context.Background(), "2026-12-15")
	if st := d.Alt(); st.Ready || !strings.Contains(st.Err, "cannot be read") {
		t.Fatalf("an unusable file: %+v", st)
	}
	if !asked[AltCity] || !asked["OTHERCODE"] || len(asked) != 2 {
		t.Errorf("asked for %v", asked)
	}
	left := func() []string { f, _ := filepath.Glob(filepath.Join(d.dir, "*")); return f }
	if len(left()) != 0 {
		t.Fatalf("left behind: %v", left())
	}
	altCheck = func(string, string) error { return nil }
	d.updateAlt(context.Background(), "2026-12-15")
	if b, _ := os.ReadFile(filepath.Join(d.dir, "ip2location-city-2026-12-15.mmdb")); string(b) != "not a database" {
		t.Fatalf("unpacked: %q, %v", b, left())
	}
	if in := d.Where("198.51.100.7"); in == nil || in.Country != "DE" { // nothing usable: DB-IP answers
		t.Errorf("where: %+v", in)
	}
	d.UseAlt(AltSetup{})
	if len(left()) != 0 || d.Alt().On {
		t.Errorf("turned off, but %v", left())
	}
}
