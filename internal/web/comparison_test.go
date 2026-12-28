package web

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestWorkComparison(t *testing.T) {
	r := httptest.NewRequest("GET", "/admin/maintenance/item?page=2&compare=1800000012", nil)
	v := historyView{Paging: pageLinks(r, 2, true)}
	for _, raw := range []string{"", "abc", "0", "-1", "99999999999"} {
		v.compareWork(raw)
		if !v.CompareAt.IsZero() {
			t.Fatalf("accepted %q", raw)
		}
	}
	v.compareWork(r.URL.Query().Get("compare"))
	if v.Paging.Prev != "/admin/maintenance/item?page=1&compare=1800000012" || v.Paging.Next != "/admin/maintenance/item?page=3&compare=1800000012" {
		t.Fatal(v.Paging)
	}
	for seconds, want := range map[int64]string{-1: "Before", 0: "Same minute", 59: "Same minute", 60: "After"} {
		if got := v.Timing(time.Unix(1800000000+seconds, 0)); got != want {
			t.Errorf("offset %d got %s, want %s", seconds, got, want)
		}
	}
}
