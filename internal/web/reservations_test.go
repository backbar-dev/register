package web

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
)

func TestReservationHTTPJourney(t *testing.T) {
	testkit.SkipInMutationRun(t)
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	// Saturday afternoon: the morning session has passed, today's afternoon
	// session starts at 1pm, and the next Saturday is February 6.
	now := time.Date(2027, time.January, 30, 12, 30, 0, 0, zone)
	f := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Store.WithClock(func() time.Time { return now })
	})

	const boat, nextSaturday = "SBSC-DGY-011", "2027-02-06"
	fields := func(day, session string) url.Values {
		return url.Values{
			"dinghy":          {boat},
			"day":             {day},
			"session":         {session},
			"demo_generation": {generationAfter},
		}
	}
	query := func(day, session string) string {
		return "/reservations?" + url.Values{"dinghy": {boat}, "day": {day}, "session": {session}}.Encode()
	}
	reserveForm := `<form class="reservation-action" method="post" action="/reservations"`

	count := func() int {
		t.Helper()
		db, err := sqlitex.Open(f.store.Path())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count(); got != 0 {
		t.Fatalf("new demo has %d reservations, want none", got)
	}

	// GET reviews valid upcoming weekend slots without saving one. Invalid,
	// duplicate, extra and non-seeded query values fall back to the ordinary
	// page and are never reflected.
	for _, tc := range []struct {
		day, session string
		wantForm     bool
	}{
		{"2027-01-30", "Afternoon", true}, // starts at 1pm, still upcoming
		{"2027-01-31", "Morning", true},
		{nextSaturday, "Morning", true},
		{"2027-02-07", "Afternoon", true},
		{"2027-01-30", "Morning", false}, // 8am has passed
		{"2027-01-29", "Afternoon", false},
		{"2027-02-01", "Morning", false}, // weekday
		{"2027-02-13", "Morning", false}, // today + 14 days is exclusive
	} {
		w := f.get(query(tc.day, tc.session), alex)
		expect(t, w, 200, "My reservations")
		if got := strings.Contains(w.Body.String(), reserveForm); got != tc.wantForm {
			t.Errorf("GET %s %s review form = %v, want %v", tc.day, tc.session, got, tc.wantForm)
		}
	}
	now = time.Date(2027, time.January, 30, 13, 0, 0, 0, zone)
	afterStart := f.get(query("2027-01-30", "Afternoon"), alex)
	expect(t, afterStart, 200, "My reservations")
	if strings.Contains(afterStart.Body.String(), reserveForm) {
		t.Fatal("GET offered the afternoon session after its 1pm start")
	}
	now = time.Date(2027, time.January, 30, 12, 30, 0, 0, zone)

	badQueries := []struct {
		path, hidden string
	}{
		{query(nextSaturday, "Morning") + "&dinghy=SBSC-DGY-012", "SBSC-DGY-012"},
		{query(nextSaturday, "Morning") + "&note=reservation-query-canary", "reservation-query-canary"},
		{"/reservations?dinghy=SBSC-DGY-999&day=" + nextSaturday + "&session=Morning", "SBSC-DGY-999"},
	}
	for _, tc := range badQueries {
		w := f.get(tc.path, alex)
		expect(t, w, 200, "My reservations")
		if strings.Contains(w.Body.String(), reserveForm) || strings.Contains(w.Body.String(), tc.hidden) {
			t.Errorf("malformed reservation query was reflected or reviewed: %q", tc.path)
		}
	}
	if got := count(); got != 0 {
		t.Fatalf("GET requests wrote %d reservations", got)
	}

	// The selected Saturday is strictly later than today. A native form
	// submission and an immediate double press resolve to the same reservation.
	review := f.get(query(nextSaturday, "Morning"), alex)
	expect(t, review, 200, reserveForm, `hx-post="/reservations"`, `name="demo_generation" value="`+generationAfter+`"`, nextSaturday)
	post := func() *http.Request {
		return demoForm("/reservations", fields(nextSaturday, "Morning"))
	}
	first := f.request(post(), alex)
	expect(t, first, 303)
	if first.Header().Get("Location") != query(nextSaturday, "Morning") {
		t.Fatalf("reserve Location = %q", first.Header().Get("Location"))
	}
	receipt := f.get(first.Header().Get("Location"), alex)
	expect(t, receipt, 200, "Your dinghy is reserved", "Saturday 6 February")
	replayed := f.request(post(), alex)
	expect(t, replayed, 303)
	if replayed.Header().Get("Location") != first.Header().Get("Location") || count() != 1 {
		t.Fatal("double press did not resolve to the one saved reservation")
	}

	ownerPage := f.get("/reservations", alex)
	expect(t, ownerPage, 200, "6 February", "Morning", "Cancel reservation")
	cancelAction := regexp.MustCompile(`action="/reservations/([^/]+)/cancel"`).FindStringSubmatch(ownerPage.Body.String())
	if len(cancelAction) != 2 {
		t.Fatal("owner page has no private cancel form")
	}
	id := cancelAction[1]
	heading, _, ok := strings.Cut(receipt.Body.String(), "reservation-demo-note")
	if !ok || !strings.Contains(heading, `<h1 id="reservation-receipt"`) ||
		!strings.Contains(heading, `action="/reservations/`+id+`/cancel"`) ||
		strings.Count(receipt.Body.String(), `class="reservation-cancel"`) != 1 {
		t.Fatal("expected one matching cancellation form alongside the reservation heading")
	}
	otherPage := f.get("/reservations", jamie)
	expect(t, otherPage, 200)
	if strings.Contains(otherPage.Body.String(), id) || strings.Contains(otherPage.Body.String(), "/reservations/"+id+"/cancel") {
		t.Fatal("another member can see the private reservation ID")
	}
	refusedCancel := f.request(demoForm("/reservations/"+id+"/cancel", url.Values{"demo_generation": {generationAfter}}), jamie)
	expect(t, refusedCancel, 404)
	if strings.Contains(refusedCancel.Body.String(), id) {
		t.Fatal("refused cancel disclosed the private reservation ID")
	}
	asset := f.get("/assets/"+boat, jamie)
	expect(t, asset, 200, "Morning", "6 Feb", "Reserved times")

	// A different member cannot take the occupied slot. The owner can cancel
	// it, then make a fresh reservation with a different private ID.
	conflict := f.request(demoForm("/reservations", fields(nextSaturday, "Morning")), taylor)
	expect(t, conflict, 422, "That session is taken.")
	if strings.Contains(conflict.Body.String(), reserveForm) {
		t.Fatal("conflict response offered a reservation form")
	}
	cancelled := f.request(demoForm("/reservations/"+id+"/cancel", url.Values{"demo_generation": {generationAfter}}), alex)
	expect(t, cancelled, 303)
	if cancelled.Header().Get("Location") != "/reservations" {
		t.Fatalf("cancel Location = %q", cancelled.Header().Get("Location"))
	}
	ownerPage = f.get("/reservations", alex)
	if strings.Contains(ownerPage.Body.String(), id) {
		t.Fatal("cancelled reservation remains in the owner's list")
	}
	loanPath := "/admin/loans/" + boat + "/record"
	revision := checkoutRevision(t, f.get(loanPath, taylor))
	retried := f.request(post(), alex)
	expect(t, retried, 303)
	ownerPage = f.get("/reservations", alex)
	newAction := regexp.MustCompile(`action="/reservations/([^/]+)/cancel"`).FindStringSubmatch(ownerPage.Body.String())
	if len(newAction) != 2 || newAction[1] == id {
		t.Fatalf("retry after cancellation did not get a fresh reservation ID: %q", newAction)
	}
	rebookedID := newAction[1]

	loanForm := f.get(loanPath, taylor)
	expect(t, loanForm, 422, "This dinghy has a reservation")
	if strings.Contains(loanForm.Body.String(), `action="/admin/loans/`+boat+`/record"`) || strings.Contains(loanForm.Body.String(), "Record the loan") {
		t.Fatal("reserved dinghy's loan form still offers a recording action")
	}

	// A reservation arrived while the desk had this loan form open.
	draft := f.request(demoForm(loanPath, url.Values{
		"demo_generation": {generationAfter},
		"borrower":        {"member@example.com"}, "loan_revision": {revision},
		"due_date": {"2027-02-01"}, "due_time": {"10:00"}, "notes": {"Rig at the shed"},
	}), taylor)
	expect(t, draft, 422, "This dinghy has a reservation", "Rig at the shed", "Available alternatives", "Check again")
	if strings.Contains(draft.Body.String(), `value="save"`) {
		t.Fatal("the stale loan form still offered to save")
	}

	inspection := demoForm("/admin/maintenance/"+boat+"/record", url.Values{
		"demo_generation": {generationAfter},
		"kind":            {"Maintenance"},
		"condition":       {"Needs attention"},
		"details":         {"A crack was found during the check."},
		"work_date":       {"2027-01-30"},
		"work_time":       {"12:00"},
	})
	inspected := f.request(inspection, taylor)
	expect(t, inspected, 303)

	ownerPage = f.get("/reservations", alex)
	expect(t, ownerPage, 200, "Needs attention")
	bookedAction := regexp.MustCompile(`action="/reservations/([^/]+)/cancel"`).FindStringSubmatch(ownerPage.Body.String())
	if len(bookedAction) != 2 || bookedAction[1] != rebookedID {
		t.Fatalf("inspection changed the owner's reservation ID: %q", bookedAction)
	}
	oldReview := f.get(query(nextSaturday, "Morning"), alex)
	expect(t, oldReview, 200, "already reserved")
	if strings.Contains(oldReview.Body.String(), reserveForm) {
		t.Fatal("old review offered another reservation after the dinghy needed attention")
	}

	retryAfterInspection := f.request(post(), alex)
	expect(t, retryAfterInspection, 303)
	if retryAfterInspection.Header().Get("Location") != query(nextSaturday, "Morning") || count() != 1 {
		t.Fatal("retry after inspection changed the existing reservation")
	}
	ownerPage = f.get("/reservations", alex)
	bookedAction = regexp.MustCompile(`action="/reservations/([^/]+)/cancel"`).FindStringSubmatch(ownerPage.Body.String())
	if len(bookedAction) != 2 || bookedAction[1] != rebookedID {
		t.Fatalf("retry after inspection changed the private reservation ID: %q", bookedAction)
	}

	newSlot := f.request(demoForm("/reservations", fields("2027-02-07", "Morning")), jamie)
	expect(t, newSlot, 422, "This dinghy is no longer available")
	if count() != 1 {
		t.Fatal("inspection-locked dinghy acquired a second reservation")
	}

	// A form held over the demo reset cannot create or cancel a reservation.
	db, err := sqlitex.Open(f.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE demo_generation SET value = ? WHERE id = 1", generationBefore); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	stale := f.request(demoForm("/reservations", fields(nextSaturday, "Morning")), alex)
	expect(t, stale, 409, "The club demo has restarted")
	staleCancel := f.request(demoForm("/reservations/"+newAction[1]+"/cancel", url.Values{"demo_generation": {generationAfter}}), alex)
	expect(t, staleCancel, 409, "The club demo has restarted")
	if count() != 1 {
		t.Fatal("a stale form changed the replacement data")
	}

	ordinary := fixture(t, nativeSite)
	expect(t, ordinary.get(query(nextSaturday, "Morning"), alex), 404)
}

func TestCancelFromReservations(t *testing.T) {
	testkit.SkipInMutationRun(t)
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, time.January, 30, 12, 30, 0, 0, zone)
	f := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Store.WithClock(func() time.Time { return now })
	})
	form := url.Values{"demo_generation": {generationAfter}, "dinghy": {"SBSC-DGY-011"}, "day": {"2027-02-06"}, "session": {"Morning"}}
	expect(t, f.request(demoForm("/reservations", form), alex), 303)
	page := f.get("/reservations", alex)
	expect(t, page, 200, `href="https://southbay.backbar.run/handbook/booking-club-boats/"`, `hx-target="#reservation-panel"`)
	action := regexp.MustCompile(`action="(/reservations/[^/]+/cancel)"`).FindStringSubmatch(page.Body.String())
	if len(action) != 2 {
		t.Fatal("missing cancel action")
	}
	cancel := func() *http.Request {
		r := demoForm(action[1], url.Values{"demo_generation": {generationAfter}})
		r.Header.Set("HX-Request", "true")
		return r
	}
	const receipt = "Reservation cancelled."
	denied := f.request(cancel(), jamie)
	expect(t, denied, 404)
	// Another visitor on the shared account saved a different session
	// while this page was open. A fresh read must include it.
	form.Set("day", "2027-02-07")
	expect(t, f.request(demoForm("/reservations", form), alex), 303)
	saved := f.request(cancel(), alex)
	expect(t, saved, 200, `id="reservation-panel"`, receipt, "7 February", "Cancel reservation")
	if saved.Header().Get("HX-Replace-Url") != "/reservations" || saved.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(saved.Body.String(), action[1]) {
		t.Fatal("expected a private, refreshed list without the cancelled reservation")
	}
	retry := f.request(cancel(), alex)
	expect(t, retry, 404)
	for _, body := range []string{denied.Body.String(), retry.Body.String(), f.get("/reservations", alex).Body.String()} {
		if strings.Contains(body, receipt) {
			t.Fatal("a request that did not cancel anything returned a receipt")
		}
	}
}

func TestReservationKeepsTheSession(t *testing.T) {
	testkit.SkipInMutationRun(t)
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Store.WithClock(func() time.Time { return time.Date(2027, 1, 30, 12, 30, 0, 0, zone) })
	})
	reserve := func(number, session string) *http.Request {
		r := demoForm("/reservations", url.Values{
			"demo_generation": {generationAfter}, "dinghy": {"SBSC-DGY-" + number},
			"day": {"2027-02-06"}, "session": {session},
		})
		r.Header.Set("HX-Request", "true")
		return r
	}
	// The same model booked for another time should still be offered.
	expect(t, f.request(reserve("012", "Morning"), alex), 200)
	expect(t, f.request(reserve("013", "Afternoon"), jamie), 200)
	saved := f.request(reserve("011", "Morning"), alex)
	expect(t, saved, 200, `id="reservation-receipt"`, "Your dinghy is reserved", "Two-person training dinghy 1", "Saturday 6 February", "Morning")
	if saved.Header().Get("HX-Retarget") != "#reservation-panel" || strings.Contains(saved.Body.String(), "Reserve dinghy</button>") {
		t.Fatal("a successful reservation should replace the original form with its result")
	}

	// A visitor arriving after another save can keep the same time.
	const path = "/reservations?day=2027-02-06&dinghy=SBSC-DGY-011&session=Morning"
	other := f.request(reserve("011", "Morning"), jamie)
	expect(t, other, 422, "That session is taken.")
	if other.Header().Get("HX-Retarget") != "#reservation-panel" || strings.Contains(other.Body.String(), "Your dinghy is reserved") {
		t.Fatal("a conflict should show alternatives without a receipt")
	}
	const replacement = "/reservations?day=2027-02-06&dinghy=SBSC-DGY-013&session=Morning"
	for _, body := range []string{saved.Body.String(), other.Body.String(), f.get(path, jamie).Body.String()} {
		if !strings.Contains(body, html.EscapeString(replacement)) || strings.Contains(body, "dinghy=SBSC-DGY-012") || strings.Contains(body, "dinghy=SBSC-DGY-001") {
			t.Fatal("expected a free two-person dinghy for the same morning")
		}
	}
	expect(t, f.get(replacement, jamie), 200, "Two-person training dinghy 3", "Reserve dinghy</button>")
	expect(t, f.request(reserve("013", "Morning"), jamie), 200, "Your dinghy is reserved")
	if strings.Contains(f.get(path, jamie).Body.String(), html.EscapeString(replacement)) {
		t.Fatal("a taken replacement was offered again")
	}
}
