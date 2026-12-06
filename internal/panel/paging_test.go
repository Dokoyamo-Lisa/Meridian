package panel

import (
	"net/http/httptest"
	"slices"
	"testing"
)

func TestPaging(t *testing.T) {
	for _, c := range []struct {
		url           string
		offset, limit int
	}{
		{"/x", 0, 300},
		{"/x?offset=40&limit=20", 40, 20},
		{"/x?offset=-5&limit=0", 0, 300},
		{"/x?limit=9999", 0, 500},
	} {
		o, l := pageParams(httptest.NewRequest("GET", c.url, nil), 300, 500)
		if o != c.offset || l != c.limit {
			t.Errorf("%s: offset %d limit %d, want %d %d", c.url, o, l, c.offset, c.limit)
		}
	}
	rows := []int{1, 2, 3, 4, 5}
	if got := pageOf(rows, 2, 2); !slices.Equal(got, []int{3, 4}) {
		t.Errorf("middle page: %v", got)
	}
	if got := pageOf(rows, 4, 20); !slices.Equal(got, []int{5}) {
		t.Errorf("last page: %v", got)
	}
	if got := pageOf(rows, 9, 20); len(got) != 0 {
		t.Errorf("past the end: %v", got)
	}
}
