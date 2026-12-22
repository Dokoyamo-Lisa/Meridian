package panel

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

// The API's answers go out compressed: a list of servers or users is mostly the same words again and
// again, so a tenth of it crosses the network - on every page and every refresh.
//
// Only answers this site's own pages ask for are (they send the X-Meridian header, which another site's
// page cannot), or a program with a token: a page elsewhere can make a browser ask with its cookie, and
// must not learn anything from how small an answer gets.

const zipFrom = 1400 // about one packet: smaller answers gain nothing

var zippers = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return z
}}

func mayZip(r *http.Request) bool {
	if r.Method != http.MethodGet || !acceptsGzip(r) {
		return false
	}
	if _, ok := bearerToken(r); ok {
		return true
	}
	return r.Header.Get(csrfHeader) == "1"
}

// zipped compresses the JSON answers of h.
func zipped(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !mayZip(r) {
			h(w, r)
			return
		}
		z := &zipWriter{ResponseWriter: w}
		defer z.close()
		h(z, r)
	}
}

// zipWriter decides at the first bytes: JSON longer than zipFrom is compressed, the rest passes as it is.
type zipWriter struct {
	http.ResponseWriter
	status int
	begun  bool
	zw     *gzip.Writer
}

func (z *zipWriter) WriteHeader(status int) {
	if z.status == 0 {
		z.status = status
	}
}

func (z *zipWriter) begin(first int) {
	z.begun = true
	if z.status == 0 {
		z.status = http.StatusOK
	}
	h := z.Header()
	if strings.HasPrefix(h.Get("Content-Type"), "application/json") && h.Get("Content-Encoding") == "" {
		h.Add("Vary", "Accept-Encoding, "+csrfHeader)
		if first >= zipFrom && z.status == http.StatusOK {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			z.zw = zippers.Get().(*gzip.Writer)
			z.zw.Reset(z.ResponseWriter)
		}
	}
	z.ResponseWriter.WriteHeader(z.status)
}

func (z *zipWriter) Write(b []byte) (int, error) {
	if !z.begun {
		z.begin(len(b))
	}
	if z.zw != nil {
		return z.zw.Write(b)
	}
	return z.ResponseWriter.Write(b)
}

func (z *zipWriter) close() {
	if !z.begun && z.status != 0 {
		z.begin(0)
	}
	if z.zw != nil {
		_ = z.zw.Close()
		z.zw.Reset(nil)
		zippers.Put(z.zw)
		z.zw = nil
	}
}

func (z *zipWriter) Unwrap() http.ResponseWriter { return z.ResponseWriter }
