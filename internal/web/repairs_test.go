package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestDamageRepairVisit(t *testing.T) {
	testkit.SkipInMutationRun(t)
	now := time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC)
	f := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) { d.Store.WithClock(func() time.Time { return now }) })
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", AdminRole}}
	const page = "/assets/" + seedAssetID
	const details = "The centreboard has split."
	const work = "Replaced the centreboard and sanded the edge."
	report := func(text string) string {
		res := f.request(demoForm("/report-damage/"+seedAssetID, url.Values{"details": {text}, "demo_generation": {generationAfter}}), member)
		expect(t, res, 303)
		return res.Header().Get("Location")
	}
	mail := func() string {
		w := f.request(httptest.NewRequest(http.MethodGet, demoOrigin+"/club-mail.json", nil), anonymous)
		expect(t, w, 200)
		return w.Body.String()
	}
	other := report("The jib sheet is frayed.")
	now = now.Add(time.Minute)
	path := report(details)
	// The newer report must not be the only one the lender can find.
	for _, target := range []string{"", "loan-reports"} {
		r := httptest.NewRequest(http.MethodGet, origin+"/faults?equipment="+seedAssetID, nil)
		r.Header.Set("HX-Target", target)
		checkout := f.request(r, admin)
		expect(t, checkout, 200, "2 open damage reports", path, details, other, "The jib sheet is frayed.", "Check this item before lending it.")
	}
	id := strings.TrimPrefix(path, "/faults/")
	action := historyPath(seedAssetID) + "/repair/" + id
	expect(t, f.get(path, admin), 200, "Record the repair", `action="`+action+`"`)
	expect(t, f.get(page, member), 200, "Open damage report", path, "Choose a session")
	expect(t, f.get("/faults", member), 200, "<strong>Open</strong>", details)
	if strings.Contains(mail(), "Repair recorded") {
		t.Fatal("open report claimed a repair")
	}
	fields := url.Values{"condition": {"Good"}, "details": {work}, "work_date": {"2027-01-02"}, "work_time": {"15:01"}, "demo_generation": {generationAfter}}
	expect(t, f.request(demoForm(action, fields), member), 403)
	expect(t, f.request(demoForm(historyPath("SBSC-DGY-002")+"/repair/"+id, fields), admin), 404)
	fields.Set("condition", "")
	expect(t, f.request(demoForm(action, fields), admin), 422, work, action)
	expect(t, f.get(path, member), 200, "<strong>Open</strong>")
	fields.Set("condition", "Good")
	now = now.Add(time.Minute)
	for range 2 {
		saved := f.request(demoForm(action, fields), admin)
		expect(t, saved, 303)
		if saved.Header().Get("Location") != path {
			t.Fatal("repair did not return to its report")
		}
	}
	ticket := f.get(path, admin)
	expect(t, ticket, 200, "<strong>Repaired</strong>", "View the repair")
	link := regexp.MustCompile(`href="(/admin/maintenance/[^"]*#inspection-([A-Z0-9]+))"`).FindStringSubmatch(ticket.Body.String())
	if len(link) != 3 || strings.Contains(ticket.Body.String(), action) {
		t.Fatal("expected one repair link and no repair form")
	}
	history := f.get(strings.Split(link[1], "#")[0], admin)
	expect(t, history, 200, `id="inspection-`+link[2]+`"`)
	if strings.Count(history.Body.String(), work) != 1 {
		t.Fatal("wrong number of saved repairs")
	}
	fields.Set("kind", "Inspection")
	expect(t, f.request(demoForm("/admin/inspections/"+link[2], fields), admin), 422, "Keep the record type as maintenance")
	expect(t, f.get(other, member), 200, "<strong>Open</strong>")
	// The centreboard repair took place after the frayed sheet was
	// reported. It must not soften that warning in either checkout view.
	for _, target := range []string{"", "loan-reports"} {
		r := httptest.NewRequest(http.MethodGet, origin+"/faults?equipment="+seedAssetID, nil)
		r.Header.Set("HX-Target", target)
		checkout := f.request(r, admin)
		expect(t, checkout, 200, "The jib sheet is frayed.", other, "Check this item before lending it.")
		for _, wrong := range []string{"<strong>Repaired</strong>", "Check whether it addressed this damage", "2 open damage reports", path} {
			if strings.Contains(checkout.Body.String(), wrong) {
				t.Errorf("a repair to the centreboard changed the sheet warning to %q", wrong)
			}
		}
	}
	expect(t, f.get(page, member), 200, "Open damage report", other, "Repair recorded", path)
	expect(t, f.get("/faults", member), 200, "<strong>Repaired</strong>", "<strong>Open</strong>")
	expect(t, f.get(path, jamie), 404)
	peer := f.get(page, jamie)
	expect(t, peer, 200)
	for _, private := range []string{path, other, "Open damage report", "Repair recorded"} {
		if strings.Contains(peer.Body.String(), private) {
			t.Errorf("another account saw %q", private)
		}
	}
	view := f.get(path, member)
	expect(t, view, 200, details, "<strong>Repaired</strong>")
	raw := mail()
	for _, private := range []string{work, link[2], "/admin/maintenance/"} {
		if strings.Contains(view.Body.String(), private) || strings.Contains(raw, private) {
			t.Errorf("exposed private maintenance value %q", private)
		}
	}
	if strings.Contains(raw, details) || strings.Contains(raw, member.Email) {
		t.Fatal("report content reached public mail")
	}
	var notices []clubLetter
	if err := json.Unmarshal([]byte(raw), &notices); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, n := range notices {
		if n.Account == "member" && strings.HasPrefix(n.Subject, "Repair recorded") {
			found++
			if n.Record != id || n.Kind != "damage" || n.At != now.UnixMilli() {
				t.Errorf("incorrect repair notice: %+v", n)
			}
		}
	}
	if found != 1 {
		t.Fatalf("got %d member repair notices", found)
	}
}

func TestConcurrentRepairClosesReportOnce(t *testing.T) {
	testkit.SkipInMutationRun(t)
	file := filepath.Join(t.TempDir(), "repair.db")
	now := time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC)
	configure := func(d *Deps) { d.Store.WithClock(func() time.Time { return now }) }
	first, second := fixtureAt(t, nativeSite, file, configure), fixtureAt(t, nativeSite, file, configure)

	report := first.post("/report-damage/"+seedAssetID, url.Values{"details": {"A damaged centreboard."}}, alex)
	expect(t, report, 303)
	reportPath := report.Header().Get("Location")
	if !strings.HasPrefix(reportPath, "/faults/") {
		t.Fatalf("damage report redirected to %q", reportPath)
	}
	action := historyPath(seedAssetID) + "/repair/" + strings.TrimPrefix(reportPath, "/faults/")
	workAt := now.In(first.zone)
	repairForm := func(details string) url.Values {
		return url.Values{
			"condition": {"Good"},
			"details":   {details},
			"work_date": {workAt.Format(time.DateOnly)},
			"work_time": {workAt.Format("15:04")},
		}
	}
	notes := []string{"Replaced the centreboard assembly.", "Repaired the centreboard fitting."}
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for i, f := range []*webFixture{first, second} {
		fields := repairForm(notes[i])
		go func(f *webFixture, fields url.Values) {
			<-start
			responses <- f.post(action, fields, taylor)
		}(f, fields)
	}
	close(start)
	firstResult, secondResult := <-responses, <-responses
	for _, result := range []*httptest.ResponseRecorder{firstResult, secondResult} {
		expect(t, result, 303)
		if returnPath := result.Header().Get("Location"); returnPath != reportPath {
			t.Errorf("repair redirected to %q, want the original report %q", returnPath, reportPath)
		}
	}

	history := first.get(historyPath(seedAssetID), taylor)
	expect(t, history, 200)
	saved := 0
	for _, note := range notes {
		count := strings.Count(history.Body.String(), note)
		if count == 1 {
			saved++
		} else if count != 0 {
			t.Errorf("repair note %q appeared %d times in maintenance history", note, count)
		}
	}
	if saved != 1 {
		t.Fatalf("maintenance history contains %d of the two competing repairs, want exactly one", saved)
	}

	ticket := first.get(reportPath, taylor)
	expect(t, ticket, 200, "<strong>Repaired</strong>", "View the repair")
	if count := strings.Count(ticket.Body.String(), "View the repair"); count != 1 {
		t.Fatalf("report shows %d repair links, want exactly one", count)
	}
	if strings.Contains(ticket.Body.String(), "Record the repair") {
		t.Fatal("repaired report still offers another repair form")
	}
}
