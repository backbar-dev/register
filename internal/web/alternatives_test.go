package web

import (
	"testing"

	"github.com/backbar-dev/register/internal/store"
)

func TestAlternatives(t *testing.T) {
	a := store.Asset{ID: "held", Name: "Single-handed training dinghy 6", CategoryID: "dinghy", LocationID: "shed", Condition: "Needs attention"}
	items := []store.Asset{
		{ID: "far", Name: "Single-handed training dinghy 1", CategoryID: "dinghy", LocationID: "jetty"},
		{ID: "out", Name: "Single-handed training dinghy 2", CategoryID: "dinghy", OnLoan: true},
		{ID: "retired", Name: "Single-handed training dinghy 3", CategoryID: "dinghy", Retired: true},
		{ID: "repair", Name: "Single-handed training dinghy 4", CategoryID: "dinghy", Condition: "Needs attention"},
		{ID: "near", Name: "Single-handed training dinghy 5", CategoryID: "dinghy", LocationID: "shed"},
		{ID: "double", Name: "Two-person training dinghy 1", CategoryID: "dinghy"},
	}
	got := alternatives(a, items)
	if len(got) != 2 || got[0].ID != "near" || got[1].ID != "far" {
		t.Fatal(got)
	}
	a.Condition = "Good"
	if len(alternatives(a, items)) != 0 {
		t.Fatal("available item")
	}
}

func TestReservedDinghyHasOnlyUnreservedAlternatives(t *testing.T) {
	a := store.Asset{
		ID: "held", Name: "Single-handed training dinghy 6", CategoryID: "dinghy", LocationID: "shed",
		Condition: "Good", Reserved: []store.Slot{{Boat: "held", Day: "2027-01-03", Session: "Morning"}},
	}
	items := []store.Asset{
		a,
		{ID: "reserved", Name: "Single-handed training dinghy 4", CategoryID: "dinghy", LocationID: "shed", Condition: "Good", Reserved: []store.Slot{{Boat: "reserved", Day: "2027-01-03", Session: "Afternoon"}}},
		{ID: "replacement", Name: "Single-handed training dinghy 5", CategoryID: "dinghy", LocationID: "shed", Condition: "Good"},
	}
	got := alternatives(a, items)
	if len(got) != 1 || got[0].ID != "replacement" {
		t.Fatalf("reserved dinghy alternatives = %v, want only replacement", got)
	}
}

func TestBuoyancyAidAlternatives(t *testing.T) {
	a := store.Asset{ID: "out", Name: "Buoyancy aid 21", CategoryID: "safety", Baseline: true, Notes: "Large. Lent free.", OnLoan: true}
	items := []store.Asset{
		{ID: "small", Name: "Buoyancy aid 1", CategoryID: "safety", Baseline: true, Notes: "Small. Lent free."},
		{ID: "unknown", Name: "Buoyancy aid 41", CategoryID: "safety", Notes: "Large."},
		{ID: "radio", Name: "Handheld marine radio 1", CategoryID: "safety", Baseline: true},
		{ID: "large", Name: "Buoyancy aid 22", CategoryID: "safety", Baseline: true, Notes: "Large. Lent free."},
	}
	got := alternatives(a, items)
	if len(got) != 1 || got[0].ID != "large" {
		t.Fatal(got)
	}
}
