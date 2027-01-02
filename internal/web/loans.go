package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/wallclock"

	"github.com/backbar-dev/register/internal/store"
)

type loanRow struct {
	store.Loan
	Asset  store.Asset
	Status string
}

type loansView struct {
	Rows    []loanRow
	Paging  paging
	Overdue bool
}

func (s *Server) loans(w http.ResponseWriter, r *http.Request) {
	s.showLoans(w, r, false)
}

func (s *Server) overdueLoans(w http.ResponseWriter, r *http.Request) {
	s.showLoans(w, r, true)
}

func (s *Server) showLoans(w http.ResponseWriter, r *http.Request, overdue bool) {
	scope, ok := s.visible(w, r, "loans")
	if !ok {
		return
	}
	if !overdue && s.switchReturn(w, r, "loans", loanPath) {
		return
	}
	page, now := pageNumber(r), time.Now()
	list, err := s.store.Loans(r.Context(), scope, (page-1)*store.PageSize, overdue, now)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	v := loansView{Overdue: overdue, Paging: pageLinks(r, page, len(list) > store.PageSize)}
	for _, loan := range list[:min(len(list), store.PageSize)] {
		a, _ := c.Asset(loan.AssetID)
		v.Rows = append(v.Rows, loanRow{Loan: loan, Asset: a, Status: loan.Status(now)})
	}
	title := "Loans"
	if overdue {
		title = "Overdue returns"
	}
	s.render(w, r, http.StatusOK, "loans.html", title, v)
}

type loanView struct {
	Loan       loanRow
	Form       formView
	Inspection formView
}

func (s *Server) loan(w http.ResponseWriter, r *http.Request) {
	g, ok := s.check(w, r, "loans", ownership.Read)
	if !ok {
		return
	}
	loan, err := s.store.Loan(r.Context(), g)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	a, ok := s.assetForRecord(w, r, loan.AssetID)
	if !ok {
		return
	}
	s.render(w, r, http.StatusOK, "loan.html", "Loan details",
		loanView{Loan: loanRow{Loan: loan, Asset: a, Status: loan.Status(time.Now())}, Form: s.loanEditForm(a, loan), Inspection: s.newInspectionForm(a, loan.ID)})
}

func loanFields() []field {
	return append(dateFields("due", "Due"), formField("notes", "Loan notes", "textarea", 600, false))
}

func (s *Server) loanEditForm(a store.Asset, loan store.Loan) formView {
	v := formForAsset(a, "Change loan", "/admin/loans/"+loan.ID+"/change", "Save the loan", loanPath(loan.ID), loanFields()...)
	s.setTime(&v, "due", loan.DueAt)
	v.set("notes", loan.Notes)
	return v
}

func (s *Server) loanCreateForm(a store.Asset) formView {
	fields := append([]field{formField("borrower", "Borrower’s club email address", "email", 254, true)}, loanFields()...)
	v := formForAsset(a, "Record a loan", "/admin/loans/"+a.ID+"/record", "Record the loan", assetPath(a.ID), fields...)
	v.LoanAssetID = a.ID
	v.Help = "To lend this item to the demo member, enter member@example.com. Please do not enter a real address or personal information."
	if s.site.ClubVisit {
		v.set("borrower", "member@example.com")
		v.Help = "Use member@example.com to show this loan under My loans for the demo member."
	}
	s.suggestLoanDue(&v, time.Now())
	return v
}

// Use the club calendar, even when the server runs in UTC. Leave the
// time for the organiser if the suggested minute is skipped or repeated.
func (s *Server) suggestLoanDue(v *formView, now time.Time) {
	local := now.In(s.zone)
	day := local.AddDate(0, 0, 7)
	v.set("due_date", day.Format(time.DateOnly))
	if len(wallclock.Candidates(s.zone, day.Year(), day.Month(), day.Day(), local.Hour(), local.Minute())) == 1 {
		v.set("due_time", local.Format("15:04"))
	}
}

func (s *Server) recordLoanForm(w http.ResponseWriter, r *http.Request) {
	if a, items, ok := s.assetCatalogue(w, r); ok {
		s.reviewLoan(w, r, a, items)
	}
}

func (s *Server) recordLoan(w http.ResponseWriter, r *http.Request) {
	a, items, ok := s.assetCatalogue(w, r)
	if !ok {
		return
	}
	if len(a.Reserved) > 0 {
		s.reviewLoan(w, r, a, items)
		return
	}
	g, err := s.own.CreateOnBehalf(r.Context(), "loans", posted(r, "borrower"))
	if errors.Is(err, ownership.ErrNotAnAddress) {
		s.showForm(w, r, s.loanCreateForm(a), store.Sentence("Enter the borrower’s club email address."))
		return
	}
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	if posted(r, "action") == "review" {
		s.reviewLoan(w, r, a, items)
		return
	}
	due, err := s.readTime(r, "due")
	if err != nil {
		s.showForm(w, r, s.loanCreateForm(a), err)
		return
	}
	id, err := s.store.RecordLoan(r.Context(), g, a, due, posted(r, "notes"), posted(r, "loan_revision"))
	if errors.Is(err, store.ErrReserved) {
		// A reservation won after this request read the catalogue.
		// Recheck before offering alternatives, preserving the draft.
		s.recordLoanForm(w, r)
		return
	}
	if errors.Is(err, store.ErrLoanChanged) {
		v := s.loanCreateForm(a)
		v.LoanConflict = true
		s.showForm(w, r, v, err)
		return
	}
	if errors.Is(err, store.ErrOnLoan) {
		// The other checkout may have won after we loaded the catalogue.
		a.OnLoan = true
		s.reviewLoan(w, r, a, items)
		return
	}
	if err != nil {
		s.showForm(w, r, s.loanCreateForm(a), err)
		return
	}
	http.Redirect(w, r, loanPath(id), http.StatusSeeOther)
}

// Opening a checkout or explicitly reviewing it can issue a new revision.
// Validation errors keep the submitted revision until the operator reviews.
func (s *Server) reviewLoan(w http.ResponseWriter, r *http.Request, a store.Asset, items []store.Asset) {
	v := s.loanCreateForm(a)
	if a.AvailableForLoan() {
		scope, ok := s.visible(w, r, "loans")
		if !ok {
			return
		}
		revision, err := s.store.LoanRevision(r.Context(), scope, a.ID)
		switch {
		case err == nil:
			if r.Method == http.MethodPost {
				v.Heading = "Review the loan"
				v.Help = "Check the borrower and due time. Update any notes that refer to the previous item before recording the loan."
				v.restore(r, nil, "")
			}
			v.LoanRevision = revision
			s.showForm(w, r, v, nil)
			return
		case errors.Is(err, store.ErrOnLoan):
			a.OnLoan = true
		default:
			s.refuse(w, r, err)
			return
		}
	}

	if r.Method == http.MethodGet {
		message := "Only available equipment can be loaned."
		if len(a.Reserved) > 0 {
			message = string(store.ErrReserved)
		}
		s.render(w, r, http.StatusUnprocessableEntity, "asset.html", a.Name,
			assetView{Asset: a, Alternatives: alternatives(a, items), Error: message})
		return
	}
	v.LoanConflict = true
	v.LoanAlternatives = alternatives(a, items)
	issue := store.Sentence("This item is no longer available for a loan.")
	if a.OnLoan {
		issue = store.ErrOnLoan
	} else if len(a.Reserved) > 0 {
		issue = store.ErrReserved
	}
	s.showForm(w, r, v, issue)
}

func (s *Server) editLoan(w http.ResponseWriter, r *http.Request) {
	g, ok := s.check(w, r, "loans", ownership.Edit)
	if !ok {
		return
	}
	readable, ok := s.check(w, r, "loans", ownership.Read)
	if !ok {
		return
	}
	loan, err := s.store.Loan(r.Context(), readable)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	a, ok := s.assetForRecord(w, r, loan.AssetID)
	if !ok {
		return
	}
	switch r.PostFormValue("action") {
	case "return":
		err = s.store.EditLoan(r.Context(), g, time.Time{}, "", true)
	case "save":
		var due time.Time
		due, err = s.readTime(r, "due")
		if err == nil {
			err = s.store.EditLoan(r.Context(), g, due, posted(r, "notes"), false)
		}
	default:
		err = store.Sentence("Choose a valid loan action.")
	}
	if err != nil {
		s.showForm(w, r, s.loanEditForm(a, loan), err)
		return
	}
	http.Redirect(w, r, loanPath(loan.ID), http.StatusSeeOther)
}
