package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/backbar-dev/register/internal/store"
)

func TestClubVisitAidSizeChoices(t *testing.T) {
	site := nativeSite
	site.ClubVisit = true
	f := fixture(t, site)
	const search = "/assets?q=Buoyancy+aid&via=kit"
	expect(t, f.get(search+"&page=2", alex), 200, "40 items match", "Buoyancy aid 40 · Extra large")
	filtered := f.get(search+"&category=safety&location=changing&status=Available&page=2", alex)
	expect(t, filtered, 200, `href="/assets?category=safety&amp;location=changing&amp;q=Large&#43;buoyancy&#43;aid&amp;status=Available&amp;via=kit"`)

	const query = "?q=Large+buoyancy+aid&via=kit"
	results := f.get("/assets"+query, alex)
	expect(t, results, 200, "10 items match", "Buoyancy aid 21 · Large", "Buoyancy aid 30 · Large",
		`href="/assets/SBSC-LIF-021?q=Large&#43;buoyancy&#43;aid&amp;via=kit"`)
	expect(t, f.get("/assets/SBSC-LIF-021"+query, alex), 200, `href="/assets?q=Large&#43;buoyancy&#43;aid&amp;via=kit#item-SBSC-LIF-021"`)
	ordinary := fixture(t, nativeSite).get(search, alex)
	if strings.Contains(ordinary.Body.String(), `class="aid-sizes"`) {
		t.Fatal("ordinary catalogue offered demo sizes")
	}
}

func TestClubSizeSearchRequiresKnownSize(t *testing.T) {
	site := nativeSite
	site.ClubVisit = true
	c := store.Catalogue{Assets: []store.Asset{
		{Name: "Extra large buoyancy aid"},
		{Name: "Buoyancy aid"},
		{Name: "Buoyancy aid 1", Notes: "Large. User data."},
	}}
	r := httptest.NewRequest("GET", "/assets?q=Large+buoyancy+aid", nil)
	if got := site.catalogueResults(r, c); got.Total != 0 {
		t.Fatalf("unrelated size match %v", got.Assets)
	}
	if got := nativeSite.catalogueResults(r, c); got.Total != 1 || got.Assets[0].Name != "Extra large buoyancy aid" {
		t.Fatal("ordinary substring search changed")
	}
	c.Assets = append(c.Assets, store.Asset{Name: "Large buoyancy aid"},
		store.Asset{Name: "LARGE buoyancy aid 42"}, store.Asset{Name: "Extra large buoyancy aid 42"})
	if got := site.catalogueResults(r, c); got.Total != 2 || got.Assets[0].Name != "Large buoyancy aid" || got.Assets[1].Name != "LARGE buoyancy aid 42" {
		t.Fatalf("expected exact names including numbered items, got %v", got.Assets)
	}
}
