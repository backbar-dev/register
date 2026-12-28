package web

import (
	"github.com/backbar-dev/register/internal/store"
	"html"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCatalogueReferences(t *testing.T) {
	c := store.Catalogue{Assets: []store.Asset{
		{ID: "two", Code: "SBSC-TRL-002", Name: "Launching trolley 2", CategoryID: "shore"},
		{ID: "three", Code: "SBSC-TRL-003", Name: "Launching trolley 3", CategoryID: "shore", Condition: "Needs attention"},
	}}
	for _, tc := range []struct {
		query, filter string
		count         int
		first         string
	}{
		{"Wheel seized on launching trolley 3", "", 1, "three"},
		{"The left wheel on (sbsc-trl-003) will not turn.", "", 1, "three"},
		{"Wheel seized on launching trolley 30", "", 0, ""},
		{"Check SBSC-TRL-0034", "", 0, ""},
		{"Check SBSC-TRL-003-extra", "", 0, ""},
		{"Launching trolley 2 instead of SBSC-TRL-003", "", 1, "three"},
		{"Launching trolley 2 instead of SBSC-TRL-003", "&status=Available", 0, ""},
		{"Check SBSC-TRL-003", "&status=Available", 0, ""},
		{"Check SBSC-TRL-003", "&category=dinghy", 0, ""},
		{"Compare SBSC-TRL-002 and SBSC-TRL-003", "", 2, "two"},
		{"trolley", "", 2, "two"},
	} {
		r := httptest.NewRequest("GET", "/assets?q="+url.QueryEscape(tc.query)+tc.filter, nil)
		v := nativeSite.catalogueResults(r, c)
		if v.Total != tc.count || len(v.Assets) != tc.count || tc.count > 0 && v.Assets[0].ID != tc.first {
			t.Errorf("%s%s: %v", tc.query, tc.filter, v.Assets)
		}
	}
}

func TestClearFiltersKeepsTypedSearch(t *testing.T) {
	f := fixture(t, nativeSite)
	for _, q := range []string{"", "SBSC-TRL-003", "Rope & tackle + 3"} {
		values := url.Values{
			"q": {q}, "status": {"Available"}, "clear": {"filters"},
		}
		rec := f.get("/assets?"+values.Encode(), alex)
		want := "/assets"
		if q != "" {
			want += "?q=" + url.QueryEscape(q)
		}
		if got := rec.Header().Get("Location"); rec.Code != 303 || got != want {
			t.Errorf("clearing filters for %q returned %d %q, want 303 %q", q, rec.Code, got, want)
		}
	}
}

func TestAlternativeRetainsCatalogue(t *testing.T) {
	f := fixture(t, nativeSite)
	const origin = "&from=SBSC-TRL-003"
	const broken = "/assets/SBSC-TRL-003"
	const other = "/assets/SBSC-TRL-002"
	want := func(rec *httptest.ResponseRecorder, path string) {
		t.Helper()
		if rec.Code != 200 || !strings.Contains(html.UnescapeString(rec.Body.String()), `href="`+path+`"`) {
			t.Fatalf("response %d missing link to %s", rec.Code, path)
		}
	}
	for _, query := range []string{"?category=shore&location=ramp&q=launching+trolley", "?status=Needs+attention", "?q=SBSC-TRL-003"} {
		list := f.get("/assets"+query, alex)
		want(list, broken+query)
		want(f.get(broken+query, alex), other+query+origin)
		detail := f.get(other+query+origin, alex)
		want(detail, "/assets"+query+"#item-SBSC-TRL-003")
		const report = "/report-damage/SBSC-TRL-002"
		want(detail, report+query+origin)
		form := f.get(report+query+origin, alex)
		want(form, other+query+origin)
		expect(t, form, 200, `method="post" action="`+report+`"`)
		if !strings.Contains(list.Body.String(), `id="item-SBSC-TRL-003"`) {
			t.Fatal("return row missing")
		}
	}
	// Keep the originating row on the first page, even without a query.
	const jacket = "/assets/SBSC-LIF-014"
	const back = "?from=SBSC-LIF-014"
	want(f.get("/assets", alex), jacket+back)
	want(f.get(jacket+back, alex), "/assets#item-SBSC-LIF-014")
	want(f.get("/report-damage/SBSC-LIF-014"+back, alex), jacket+back)
	want(f.get(jacket, alex), "/assets")

	// An old link can outlive the row. Keep the list without a dead fragment.
	want(f.get(other+"?q=missing"+origin, alex), "/assets?q=missing")
	want(f.get(broken, alex), other)
}
