package web

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/register/internal/config"
	"github.com/backbar-dev/register/internal/store"
)

func TestLoanReview(t *testing.T) {
	f := fixture(t, nativeSite)
	s, err := New(Deps{Store: f.store, Config: config.Config{PublicURL: "https://example.com"}, Log: slog.Default(), Site: Site{Title: "Equipment Log", Organisation: "South Bay", ContactEmail: "help@example.com", DataClass: "none", Pack: "drydock", Native: true}})
	if err != nil {
		t.Fatal(err)
	}
	items := []store.Asset{{ID: "one", Code: "SBSC-DGY-001", Name: "Training dinghy 1", OnLoan: true}, {ID: "two", Code: "SBSC-DGY-002", Name: "Training dinghy 2"}}
	review := func(a store.Asset, code int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/admin/loans/"+a.ID+"/record", strings.NewReader("action=review&borrower=member@example.com&due_date=2027-04-04&due_time=02:30&due_choice=later&notes=Rack+1"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.reviewLoan(w, r.WithContext(taylor.Context(t.Context())), a, items)
		html := w.Body.String()
		if w.Code != code {
			t.Fatalf("got %d, want %d", w.Code, code)
		}
		for _, want := range []string{`value="member@example.com"`, `value="2027-04-04"`, `value="02:30"`, `value="later" selected`, "Rack 1"} {
			if !strings.Contains(html, want) {
				t.Fatalf("lost %s", want)
			}
		}
		return html
	}
	if html := review(items[0], 422); !strings.Contains(html, `formaction="/admin/loans/two/record"`) || strings.Contains(html, `value="save"`) {
		t.Fatal("expected alternative review only")
	}
	if html := review(items[1], 200); !strings.Contains(html, "Review the loan") || !strings.Contains(html, `action="/admin/loans/two/record"`) || !strings.Contains(html, `value="save"`) {
		t.Fatal("expected explicit confirmation")
	}
	items[1].OnLoan = true
	if html := review(items[1], 422); strings.Contains(html, "formaction=") || strings.Contains(html, `value="save"`) {
		t.Fatal("second item also taken")
	}
	// The catalogue view was loaded just before a second desk lent the
	// item. Do not issue a form for that loan's eventual returned state.
	stale := store.Asset{ID: seedAssetID, Code: seedAssetID, Name: "Training dinghy 1"}
	path := "/admin/loans/" + stale.ID + "/record"
	second := fixtureAt(t, nativeSite, f.store.Path())
	fields := second.loanForm(alex.Email, time.Now().Add(24*time.Hour))
	fields.Set("loan_revision", checkoutRevision(t, second.get(path, taylor)))
	expect(t, second.post(path, fields, taylor), 303)
	if html := review(stale, 422); strings.Contains(html, `value="save"`) || strings.Contains(html, `name="loan_revision"`) || !strings.Contains(html, string(store.ErrOnLoan)) {
		t.Fatal("offered a checkout against an open loan after reading stale availability")
	}
}
