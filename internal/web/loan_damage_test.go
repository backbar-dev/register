package web

import (
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/register/internal/store"
)

func TestLoanDamageSummary(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 12, 10, 20, 30, 0, time.UTC)
	for _, tc := range []struct {
		repair, want, reject string
	}{
		{"", "Check this item before lending it.", "Repaired"},
		{"repair", "Repaired", "Check this item before lending it."},
	} {
		row := faultRow{Fault: store.Fault{ID: "report", Details: "Loose rudder", CreatedAt: at, RepairID: tc.repair, RepairedAt: at.Add(time.Minute)}}
		var b strings.Builder
		data := faultList{Rows: []faultRow{row}}
		if err := pages.byName["_partials"].ExecuteTemplate(&b, "latest-damage", view{Data: data}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b.String(), tc.reject) {
			t.Fatalf("repair %q unexpectedly showed %q", tc.repair, tc.reject)
		}
		for _, want := range []string{tc.want, "Loose rudder", `href="/faults/report"`} {
			if !strings.Contains(b.String(), want) {
				t.Fatalf("repair %q missing %s", tc.repair, want)
			}
		}
	}
	var b strings.Builder
	if err := pages.byName["_partials"].ExecuteTemplate(&b, "latest-damage", view{Data: faultList{}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "No damage reports are visible") {
		t.Fatal(b.String())
	}
}
