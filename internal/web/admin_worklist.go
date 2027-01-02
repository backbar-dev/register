package web

import (
	"net/http"
	"time"

	"github.com/backbar-dev/register/internal/store"
)

type adminView struct {
	Faults  []faultRow
	Due     []loanRow
	Overdue []loanRow
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request) {
	faults, ok := s.visible(w, r, "faults")
	if !ok {
		return
	}
	repairs, ok := s.visible(w, r, "fault_repairs")
	if !ok {
		return
	}
	loans, ok := s.visible(w, r, "loans")
	if !ok {
		return
	}

	openFaults, err := s.store.OpenFaults(r.Context(), faults, repairs)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	now := time.Now().In(s.zone)
	due, overdue, err := s.store.LoanWorklist(r.Context(), loans, now, now.AddDate(0, 0, 7))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	catalogue, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}

	v := adminView{}
	for _, fault := range openFaults {
		asset, _ := catalogue.Asset(fault.AssetID)
		v.Faults = append(v.Faults, faultRow{Fault: fault, Asset: asset})
	}
	rows := func(loans []store.Loan) []loanRow {
		items := make([]loanRow, 0, len(loans))
		for _, loan := range loans {
			asset, _ := catalogue.Asset(loan.AssetID)
			items = append(items, loanRow{Loan: loan, Asset: asset})
		}
		return items
	}
	v.Due, v.Overdue = rows(due), rows(overdue)
	s.render(w, r, http.StatusOK, "admin.html", "Administration", v)
}
