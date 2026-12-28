package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/register/internal/store"
)

type historyView struct {
	Asset     store.Asset
	Rows      []store.Inspection
	Paging    paging
	Page      int
	CompareAt time.Time
	Inline    bool
}

// The reference is a display aid only. Work belongs to the asset, not a specific report.
func (v *historyView) compareWork(raw string) {
	stamp, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || stamp <= 0 || len(raw) > 10 {
		return
	}
	v.CompareAt = time.Unix(stamp, 0).UTC()
	for _, link := range []*string{&v.Paging.Prev, &v.Paging.Next} {
		if *link != "" {
			*link += "&compare=" + strconv.FormatInt(stamp, 10)
		}
	}
}

func (v historyView) Timing(at time.Time) string {
	switch at.Truncate(time.Minute).Compare(v.CompareAt.Truncate(time.Minute)) {
	case -1:
		return "Before"
	case 1:
		return "After"
	default:
		return "Same minute"
	}
}

func (s *Server) maintenance(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	scope, ok := s.visible(w, r, "inspections")
	if !ok {
		return
	}
	seed, ok := s.visible(w, r, "baseline_inspections")
	if !ok {
		return
	}
	page := pageNumber(r)
	list, err := s.store.Inspections(r.Context(), scope, seed, a.ID, (page-1)*store.PageSize)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	v := historyView{Asset: a, Page: page, Rows: list[:min(len(list), store.PageSize)], Paging: pageLinks(r, page, len(list) > store.PageSize)}
	v.compareWork(r.URL.Query().Get("compare"))
	target := r.Header.Get("HX-Target")
	v.Inline = !v.CompareAt.IsZero() && (target == "comparison-slot" || target == "work-comparison")
	s.render(w, r, http.StatusOK, "history.html", "Maintenance history", v)
}

func (s *Server) inspectionFields(a store.Asset, i store.Inspection) formView {
	title, button, action := "Record an inspection or maintenance", "Save the record", historyPath(a.ID)+"/record"
	if i.ID != "" {
		title, action = "Change maintenance record", "/admin/inspections/"+i.ID
	}
	fields := append([]field{selectField("kind", "Record type", inspectionKinds),
		selectField("condition", "Condition after the work", conditions)}, dateFields("work", "Work")...)
	fields = append(fields, formField("details", "Work and findings", "textarea", 1500, true))
	v := formForAsset(a, title, action, button, historyPath(a.ID), fields...)
	if i.ID == "" {
		v.InspectionCheck = "check"
	}
	v.Help = "The latest work date and time determine the current condition. Leave personal information out of your findings."
	v.set("kind", i.Kind)
	v.set("condition", i.Condition)
	v.set("details", i.Details)
	s.setTime(&v, "work", i.OccurredAt)
	return v
}

func newInspection() store.Inspection {
	return store.Inspection{Kind: "Inspection", OccurredAt: time.Now().Truncate(time.Minute)}
}

// A return desk inspection uses the ordinary maintenance write. The loan
// reference only selects where to review the current condition afterwards.
var loanReference = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)

func (s *Server) newInspectionForm(a store.Asset, loanID string) formView {
	v := s.inspectionFields(a, newInspection())
	if loanReference.MatchString(loanID) {
		v.Action += "?loan=" + loanID
		v.Back = loanPath(loanID)
		v.Button = "Save and review the return"
	}
	return v
}

func (s *Server) inspectionForm(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAsset(w, r); ok {
		s.showForm(w, r, s.inspectionFields(a, newInspection()), nil)
	}
}

func (s *Server) readInspection(r *http.Request) (store.Inspection, error) {
	at, err := s.readTime(r, "work")
	return store.Inspection{Kind: posted(r, "kind"), Condition: posted(r, "condition"),
		Details: posted(r, "details"), OccurredAt: at}, err
}

func (s *Server) recordInspection(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	g, ok := s.create(w, r, "inspections")
	if !ok {
		return
	}
	form := s.newInspectionForm(a, r.URL.Query().Get("loan"))
	i, err := s.readInspection(r)
	var match string
	if err == nil {
		reviewed := posted(r, "inspection_check")
		if reviewed == "check" && posted(r, "repeat_of") != "" {
			reviewed = posted(r, "repeat_of")
		}
		match, err = s.store.RecordInspection(r.Context(), g, a, i, reviewed)
	}
	if err != nil {
		s.inspectionError(w, r, form, match, err)
		return
	}
	http.Redirect(w, r, form.Back, http.StatusSeeOther)
}

func (s *Server) inspectionError(w http.ResponseWriter, r *http.Request, form formView, match string, err error) {
	if errors.Is(err, store.ErrInspectionMatch) {
		form.InspectionCheck = match
		form.Heading = "Check the matching record"
		form.Button = "Save another record"
		form.Help = "Check the saved details before adding another record for the same work."
	}
	s.showForm(w, r, form, err)
}

func (s *Server) loadInspection(w http.ResponseWriter, r *http.Request) (store.Inspection, bool) {
	g, ok := s.check(w, r, "inspections", ownership.Read)
	if !ok {
		return store.Inspection{}, false
	}
	i, err := s.store.Inspection(r.Context(), g)
	if err != nil {
		s.refuse(w, r, err)
	}
	return i, err == nil
}

func inspectionPage(page int) string {
	if page <= 1 {
		return ""
	}
	return "?page=" + strconv.Itoa(page)
}

func (s *Server) correctionFields(a store.Asset, i store.Inspection, page int) formView {
	v := s.inspectionFields(a, i)
	v.Action += inspectionPage(page)
	v.Back += inspectionPage(page) + "#inspection-" + i.ID
	return v
}

func (s *Server) editInspectionForm(w http.ResponseWriter, r *http.Request) {
	i, ok := s.loadInspection(w, r)
	if !ok {
		return
	}
	if a, ok := s.assetForRecord(w, r, i.AssetID); ok {
		s.showForm(w, r, s.correctionFields(a, i, pageNumber(r)), nil)
	}
}

func (s *Server) editInspection(w http.ResponseWriter, r *http.Request) {
	g, ok := s.check(w, r, "inspections", ownership.Edit)
	if !ok {
		return
	}
	previous, ok := s.loadInspection(w, r)
	if !ok {
		return
	}
	a, ok := s.assetForRecord(w, r, previous.AssetID)
	if !ok {
		return
	}
	i, err := s.readInspection(r)
	if err == nil {
		scope, ok := s.visible(w, r, "inspections")
		if !ok {
			return
		}
		seed, ok := s.visible(w, r, "baseline_inspections")
		if !ok {
			return
		}
		page, positionErr := s.store.CorrectionPage(r.Context(), scope, seed, a.ID, previous.ID, i.OccurredAt)
		if positionErr != nil {
			s.refuse(w, r, positionErr)
			return
		}
		err = s.store.EditInspection(r.Context(), g, i)
		if err == nil {
			http.Redirect(w, r, historyPath(a.ID)+inspectionPage(page)+"#inspection-"+previous.ID, http.StatusSeeOther)
			return
		}
	}
	s.showForm(w, r, s.correctionFields(a, previous, pageNumber(r)), err)
}
