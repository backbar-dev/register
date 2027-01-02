package web

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAdminWorklistLinksOpenDamageAndUpcomingLoan(t *testing.T) {
	f := fixture(t, nativeSite)
	damage := f.post("/report-damage/"+seedAssetID, url.Values{"details": {"Loose rudder"}}, alex)
	expect(t, damage, 303)
	loan := f.post("/admin/loans/SBSC-TRL-001/record", f.loanForm(alex.Email, time.Now().In(f.zone).Add(48*time.Hour)), taylor)
	expect(t, loan, 303)

	page := f.get("/admin", taylor)
	expect(t, page, 200,
		"Open damage reports", "Due in the next 7 days", "Overdue returns",
		"Loose rudder", `href="/faults/`, `href="/loans/`, "Borrower alex@demo.example.invalid",
		`href="/admin/loans/overdue">All overdue returns`, "Add equipment", "Manage categories")
	if strings.Contains(page.Body.String(), "No open damage reports.") || strings.Contains(page.Body.String(), "No returns are due in the next 7 days.") {
		t.Fatal("worklist shows an empty state beside a matching record")
	}
}

func TestAdminWorklistEmptyStates(t *testing.T) {
	f := fixture(t, nativeSite)
	page := f.get("/admin", taylor)
	expect(t, page, 200,
		"No open damage reports.",
		"No returns are due in the next 7 days.",
		"No loans are overdue.")
}
