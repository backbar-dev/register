package web

import (
	"testing"
	"time"

	"github.com/backbar-dev/register/internal/store"
)

func TestInspectionObservation(t *testing.T) {
	s := &Server{zone: time.UTC}
	a := store.Asset{ID: "trolley", Condition: "Good"}
	for _, tc := range []struct {
		name   string
		record store.Inspection
		want   string
	}{
		{"new", newInspection(), ""},
		{"correction", store.Inspection{ID: "earlier", OccurredAt: time.Now(), Condition: "Needs attention"}, "Needs attention"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := s.inspectionFields(a, tc.record)
			for _, f := range v.Fields {
				if f.Name == "condition" {
					if !f.Required || f.Value != tc.want {
						t.Fatalf("required=%v condition=%q, want required and %q", f.Required, f.Value, tc.want)
					}
					return
				}
			}
			t.Fatal("missing condition field")
		})
	}
}

func TestReturnInspection(t *testing.T) {
	s := &Server{zone: time.UTC}
	a := store.Asset{ID: "SBSC-DGY-002", Condition: "Good", OnLoan: true}
	const id = "01KBP000000000000000000042"
	v := s.newInspectionForm(a, id)
	if v.Action != historyPath(a.ID)+"/record?loan="+id || v.Back != loanPath(id) {
		t.Fatal(v.Action, v.Back)
	}
	plain := s.newInspectionForm(a, "")
	if plain.Action != historyPath(a.ID)+"/record" || plain.Back != historyPath(a.ID) {
		t.Fatal(plain.Action, plain.Back)
	}
	a.Condition = "Needs attention"
	a.OnLoan = false
	if a.Status() != "Needs attention" {
		t.Fatal(a.Status())
	}
}

func TestNewInspectionCheck(t *testing.T) {
	s := &Server{zone: time.UTC}
	a := store.Asset{ID: "trolley"}
	if s.newInspectionForm(a, "").InspectionCheck != "check" || s.newInspectionForm(a, "01KBP000000000000000000042").InspectionCheck != "check" {
		t.Fatal("missing duplicate check on a new inspection")
	}
	if s.inspectionFields(a, store.Inspection{ID: "existing"}).InspectionCheck != "" {
		t.Fatal("correction treated as new work")
	}
}
