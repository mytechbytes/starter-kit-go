package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestParseList(t *testing.T) {
	parse := func(query string) (ListParams, error) {
		return ParseList(httptest.NewRequest("GET", "/x?"+query, nil), "-at", "name")
	}
	if p, err := parse(""); err != nil || p != (ListParams{Page: 1, PageSize: 10, Sort: "at", Descending: true}) {
		t.Errorf("defaults: %+v %v", p, err)
	}
	if p, err := parse("page=3&pageSize=25&sort=name"); err != nil || p.Offset() != 50 || p.Descending {
		t.Errorf("asked: %+v %v", p, err)
	}
	for _, bad := range []string{"page=0", "page=x", "pageSize=101", "sort=password", "sort=-secret"} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
