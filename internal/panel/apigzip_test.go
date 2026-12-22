package panel

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAPIGzip: the API's long answers are compressed for this site's own pages and for tokens, and for
// nothing another site could make a browser ask.
func TestAPIGzip(t *testing.T) {
	list := make([]map[string]string, 200)
	for i := range list {
		list[i] = map[string]string{"name": "Tokyo", "status": "online"}
	}
	ask := func(h http.HandlerFunc, set map[string]string) *http.Response {
		r := httptest.NewRequest("GET", "/api/servers", nil)
		for k, v := range set {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		zipped(h)(w, r)
		return w.Result()
	}
	long := func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, list) }
	own := map[string]string{"Accept-Encoding": "gzip, br", csrfHeader: "1"}

	r := ask(long, own)
	if r.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(r.Header.Get("Vary"), "Accept-Encoding") {
		t.Fatalf("own page: %v", r.Header)
	}
	raw, _ := io.ReadAll(r.Body)
	zr, err := gzip.NewReader(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.NewDecoder(zr).Decode(&got); err != nil || len(got) != 200 {
		t.Fatalf("%v %d", err, len(got))
	}
	if r = ask(long, map[string]string{"Accept-Encoding": "gzip", "Authorization": "Bearer mdn_x"}); r.Header.Get("Content-Encoding") != "gzip" {
		t.Errorf("a token: %v", r.Header)
	}
	for name, set := range map[string]map[string]string{
		"another site's page": {"Accept-Encoding": "gzip"},
		"no gzip":             {csrfHeader: "1"},
	} {
		if r = ask(long, set); r.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s: %v", name, r.Header)
		}
	}
	short := func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) }
	if r = ask(short, own); r.Header.Get("Content-Encoding") != "" {
		t.Errorf("short: %v", r.Header)
	}
	bad := func(w http.ResponseWriter, _ *http.Request) { writeErr(w, errNotFound) }
	if r = ask(bad, own); r.StatusCode != 404 || r.Header.Get("Content-Encoding") != "" {
		t.Errorf("an error: %d %v", r.StatusCode, r.Header)
	}
	empty := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
	if r = ask(empty, own); r.StatusCode != 204 {
		t.Errorf("empty: %d", r.StatusCode)
	}
	file := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(make([]byte, 5000))
	}
	if r = ask(file, own); r.Header.Get("Content-Encoding") != "" {
		t.Errorf("a file: %v", r.Header)
	}
}
