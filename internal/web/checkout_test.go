package web

import (
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/register/internal/store"
)

func checkoutRevision(t *testing.T, page *httptest.ResponseRecorder) string {
	t.Helper()
	match := regexp.MustCompile(`name="loan_revision" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
	if len(match) != 2 {
		t.Fatalf("no loan revision in HTTP %d response", page.Code)
	}
	return match[1]
}

func TestCheckoutAfterReturn(t *testing.T) {
	testkit.SkipInMutationRun(t)
	const item = "SBSC-TRL-002"
	const path = "/admin/loans/" + item + "/record"
	first := fixture(t, nativeSite)
	file := first.store.Path()
	second := fixtureAt(t, nativeSite, file)
	day := time.Now().In(first.zone).AddDate(0, 0, 3)
	due := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, day.Location())
	offered := func(desk *webFixture) url.Values {
		t.Helper()
		page := desk.get(path, taylor)
		expect(t, page, 200, "Record the loan")
		fields := desk.loanForm(alex.Email, due)
		fields.Set("loan_revision", checkoutRevision(t, page))
		fields.Set("action", "save")
		return fields
	}
	fields := offered(first)
	original := fields.Encode()
	// A form from before the change cannot start a new loan.
	fields.Del("loan_revision")
	expect(t, first.post(path, fields, taylor), 422, "Check again", alex.Email)
	fields = offered(first)
	if original != fields.Encode() {
		t.Fatal("unrecorded form changed the history")
	}

	// Send the same form through two independently opened instances.
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, desk := range []*webFixture{first, second} {
		go func() {
			<-start
			results <- desk.post(path, fields, taylor)
		}()
	}
	close(start)
	saved, unavailable := <-results, <-results
	if saved.Code != 303 {
		saved, unavailable = unavailable, saved
	}
	expect(t, saved, 303)
	expect(t, unavailable, 422, "already on loan", "Check again", alex.Email, fields.Get("due_date"), fields.Get("due_time"), fields.Get("notes"))
	initial := saved.Header().Get("Location")
	if !strings.HasPrefix(initial, "/loans/") {
		t.Fatalf("missing saved loan %q", initial)
	}
	expect(t, second.post("/admin"+initial+"/change", url.Values{"action": {"return"}}, taylor), 303)
	for _, desk := range []*webFixture{first, second} {
		if err := desk.store.Close(); err != nil {
			t.Fatal(err)
		}
	}
	resumed := fixtureAt(t, nativeSite, file)
	expect(t, resumed.get(initial, taylor), 200, "Returned", "Available")
	// Losing the acknowledgement does not make the old checkout valid again.
	if original != fields.Encode() {
		t.Fatal("submission changed")
	}
	stale := resumed.post(path, fields, taylor)
	expect(t, stale, 422, string(store.ErrLoanChanged), "Check again", alex.Email, fields.Get("due_date"), fields.Get("due_time"), fields.Get("notes"))
	if strings.Contains(stale.Body.String(), `value="save"`) || strings.Contains(stale.Body.String(), `name="loan_revision"`) {
		t.Fatal("stale form offered a direct write")
	}
	expect(t, resumed.get(initial, taylor), 200, "Returned", "Available")
	// Correcting another field cannot silently refresh the stale revision.
	fields.Set("due_date", "")
	invalid := resumed.post(path, fields, taylor)
	expect(t, invalid, 422)
	if checkoutRevision(t, invalid) != fields.Get("loan_revision") {
		t.Fatal("validation refreshed the stale form")
	}
	fields.Set("due_date", due.Format(time.DateOnly))
	fields.Set("action", "review")
	reviewed := resumed.post(path, fields, taylor)
	expect(t, reviewed, 200, "Review the loan", alex.Email, fields.Get("notes"))
	expect(t, resumed.get(initial, taylor), 200, "Returned", "Available")
	fields.Set("action", "save")
	fresh := offered(resumed)
	if fresh.Get("loan_revision") == fields.Get("loan_revision") || checkoutRevision(t, reviewed) != fresh.Get("loan_revision") {
		t.Fatal("review did not reflect the return")
	}
	fields.Set("loan_revision", fresh.Get("loan_revision"))
	if fields.Encode() != fresh.Encode() {
		t.Fatal("intentional repeat changed business fields")
	}
	next := resumed.post(path, fresh, taylor)
	expect(t, next, 303)
	nextID := next.Header().Get("Location")
	if nextID == initial || nextID == "" {
		t.Fatal("fresh checkout reused original loan")
	}
	replay, err := url.ParseQuery(original)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, resumed.post(path, replay, taylor), 422, "already on loan")
	expect(t, resumed.get("/loans", alex), 200, initial, nextID, "Returned", "On loan")
	expect(t, resumed.get(nextID, taylor), 200, "Record the return")
	expect(t, resumed.post("/admin"+nextID+"/change", url.Values{"action": {"return"}}, taylor), 303)
	expect(t, resumed.post(path, replay, taylor), 422, string(store.ErrLoanChanged))
	history := resumed.get("/loans", alex)
	expect(t, history, 200, initial, nextID)
	if strings.Count(history.Body.String(), `href="/loans/`) != 2 {
		t.Fatal("expected both loans and no others")
	}
	expect(t, resumed.get(initial, taylor), 200, "Returned", "Available")
	expect(t, resumed.get(nextID, taylor), 200, "Returned", "Available")
}
