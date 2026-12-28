package web

import (
	"html"
	"net/url"
	"strings"
	"testing"
)

func TestChecklistDamageKeepsCatalogue(t *testing.T) {
	site := nativeSite
	site.ClubVisit = true
	f := fixture(t, site)
	const asset = "/assets/SBSC-LIF-032"
	const report = "/report-damage/SBSC-LIF-032"
	const filters = "?category=safety&location=changing&q=Extra+large+buoyancy+aid&status=Available&via=kit"
	const query = filters + "&from=SBSC-LIF-031"
	check := func(body string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(html.UnescapeString(body), want) {
				t.Errorf("missing %s", want)
			}
		}
	}
	detail := f.get(asset+query, alex)
	check(detail.Body.String(), `href="`+report+query+`"`, `hx-post="`+report+query+`"`)
	form := f.get(report+query, alex)
	check(form.Body.String(), `action="`+report+query+`"`, `href="`+asset+query+`"`)
	fields := url.Values{"via": {"kit"}, "details": {" "}}
	failed := f.post(report+query, fields, alex)
	expect(t, failed, 422)
	check(failed.Body.String(), `action="`+report+query+`"`, `href="`+asset+query+`"`)
	fields.Set("details", "The buckle is cracked")
	saved := f.post(report+query+"&details=discard&next=discard", fields, alex)
	expect(t, saved, 303)
	receipt := saved.Header().Get("Location")
	if !strings.HasPrefix(receipt, "/faults/") || !strings.HasSuffix(receipt, query) {
		t.Fatalf("wrong return search %q", receipt)
	}
	check(f.get(receipt, alex).Body.String(), `href="`+asset+query+`"`, `href="`+asset+query+`#alternatives-heading"`)
	duplicate := f.post(report+query, fields, alex)
	expect(t, duplicate, 422)
	check(duplicate.Body.String(), `href="`+receipt+`"`)
	check(detail.Body.String(), `href="/assets`+filters+`#item-SBSC-LIF-031"`)
}
