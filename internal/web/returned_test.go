package web

import (
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/register/internal/store"
)

func TestReturnedAvailability(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []store.Asset{
		{ID: "a", Condition: "Good"}, {ID: "a", Condition: "Needs attention"}, {ID: "a", OnLoan: true}, {ID: "a", Retired: true}, {},
	} {
		row := loanRow{Loan: store.Loan{AssetID: "a", ReturnedAt: time.Now()}, Asset: a, Status: "Returned"}
		for page, data := range map[string]any{"loans.html": loansView{Rows: []loanRow{row}}, "loan.html": loanView{Loan: row}} {
			var b strings.Builder
			if err := pages.byName[page].ExecuteTemplate(&b, "content", view{Data: data}); err != nil {
				t.Fatal(err)
			}
			marker := `data-state="` + a.Status() + `"`
			if page == "loan.html" {
				marker = "<dt>Availability now</dt><dd>" + a.Status() + "</dd>"
			}
			if !strings.Contains(b.String(), `data-state="Returned"`) || strings.Contains(b.String(), marker) != (a.ID != "") {
				t.Errorf("%s returned loan with asset %+v has incorrect availability", page, a)
			}
		}
	}
}
