package panel

import (
	"net/http"
	"strconv"
)

// pageParams reads ?offset= and ?limit=: the part of a list the UI loads as it is scrolled. Without
// limit the list keeps its old length (def); limit is at most maxN, offset at least 0.
func pageParams(r *http.Request, def, maxN int) (offset, limit int) {
	q := r.URL.Query()
	offset, _ = strconv.Atoi(q.Get("offset"))
	offset = max(offset, 0)
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil || limit <= 0 {
		limit = def
	}
	return offset, min(limit, maxN)
}

// pageOf is the rows from offset, at most limit of them.
func pageOf[T any](rows []T, offset, limit int) []T {
	if offset >= len(rows) {
		return rows[:0]
	}
	return rows[offset:min(len(rows), offset+limit)]
}
