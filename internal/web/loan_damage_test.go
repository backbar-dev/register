package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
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

func TestLoanDamagePagesKeepEquipment(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	for i := range store.PageSize + 1 {
		text := fmt.Sprintf("Crack in plank %d", i)
		expect(t, f.post("/report-damage/"+seedAssetID, url.Values{"details": {text}}, alex), 303)
	}
	const path = "/faults?equipment=" + seedAssetID
	expect(t, f.get(path, taylor), 200, "25+ open damage reports", path+"&amp;page=2")
	next := f.get(path+"&page=2", taylor)
	expect(t, next, 200, "Check this item before lending it.", path+"&amp;page=1")
	if strings.Count(next.Body.String(), "Crack in plank") != 1 {
		t.Fatal("expected the remaining report for this item")
	}
}
