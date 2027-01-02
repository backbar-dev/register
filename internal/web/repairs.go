package web

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/register/internal/store"
)

// The report identifies the repair. Ordinary inspections, including those
// made after a report, do not say which problem they fixed.
func (s *Server) repairFields(a store.Asset, fault string) formView {
	fields := append([]field{selectField("condition", "Condition after the repair", conditions)}, dateFields("work", "Repair")...)
	fields = append(fields, formField("details", "Work and findings", "textarea", 1500, true))
	v := formForAsset(a, "Record the repair", historyPath(a.ID)+"/repair/"+url.PathEscape(fault), "Save repair and close report", faultPath(fault), fields...)
	v.Help = "The person who reported the damage will see that it’s repaired. Only administrators can read your findings."
	v.InspectionCheck = "check"
	s.setTime(&v, "work", newInspection().OccurredAt)
	return v
}

func (s *Server) recordRepair(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	g, ok := s.create(w, r, "inspections")
	if !ok {
		return
	}
	fault := r.PathValue("fault")
	repair, err := s.own.CreateUnder(r.Context(), "fault_repairs", fault)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	form := s.repairFields(a, fault)
	i, err := s.readInspection(r)
	i.Kind = "Maintenance"
	var match string
	if err == nil {
		reviewed := posted(r, "repeat_of")
		if reviewed == "" {
			reviewed = "check"
		}
		match, err = s.store.RecordRepair(r.Context(), g, repair, a, i, reviewed)
	}
	if err != nil && !errors.Is(err, store.ErrRepaired) {
		s.inspectionError(w, r, form, match, err)
		return
	}
	// A second activation opens the committed report, never a second record.
	http.Redirect(w, r, form.Back, http.StatusSeeOther)
}

// Locate the saved repair in the same order as the history page, including
// older dates and subsequent corrections. Its notes stay on the admin route.
func (s *Server) repairURL(r *http.Request, fault store.Fault) (string, error) {
	ctx := r.Context()
	g, err := s.own.Check(ctx, "inspections", fault.RepairID, ownership.Read)
	if err != nil {
		return "", err
	}
	i, err := s.store.Inspection(ctx, g)
	if err != nil {
		return "", err
	}
	local, err := s.own.Visible(ctx, "inspections")
	if err != nil {
		return "", err
	}
	seed, err := s.own.Visible(ctx, "baseline_inspections")
	if err != nil {
		return "", err
	}
	page, err := s.store.CorrectionPage(ctx, local, seed, fault.AssetID, i.ID, i.OccurredAt)
	if err != nil {
		return "", err
	}
	return historyPath(fault.AssetID) + inspectionPage(page) + "#inspection-" + i.ID, nil
}
