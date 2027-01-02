package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/testkit"
)

func TestClubReservationVisit(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv(frame.EnvAncestor, "")
	t.Setenv(frame.EnvBuiltURL, "")
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, "https://demo.example.com/demo/switch?rd=https%3A%2F%2Fregister.example.org%2Fassets")
	cfg, err := frame.FromEnv(origin, "register")
	if err != nil {
		t.Fatal(err)
	}
	demo := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Frame = cfg
		d.Store.WithClock(func() time.Time { return time.Date(2027, 1, 1, 10, 0, 0, 0, d.Config.Zone) })
	})
	const boat = "SBSC-DGY-003"
	const page = "/assets/" + boat
	const day = "2027-01-02"
	const landing = "/assets?category=dinghy&status=Available"
	const list = `<ul class="reservation-items dinghy-list"`
	const inspect = `href="/assets/SBSC-DGY-003?category=dinghy&amp;status=Available"`
	const choose = `href="https://bookings.demo.backbar.run/bookings?dinghy=SBSC-DGY-003"`
	boats := demo.get(landing, alex)
	expect(t, boats, 200, "Choose a dinghy", "My reservations", "Switch to administrator",
		`<details class="reservation-action">`, "Search and filters", list, inspect, choose)
	if strings.Contains(boats.Body.String(), "SBSC-DGY-006") {
		t.Fatal("the dinghy that needs attention is in the available fleet")
	}
	expect(t, demo.get(landing+"&via=kit", alex), 200, "Back to the gear checklist", choose,
		`href="/assets/SBSC-DGY-003?category=dinghy&amp;status=Available&amp;via=kit"`)
	expect(t, demo.get(landing+"&q=no-such-dinghy", alex), 200, `<details class="reservation-action" open>`, "No match.", "Clear filters",
		`href="/assets?category=dinghy&amp;status=Available">Show all available dinghies</a>`)
	expect(t, demo.get(landing+"&via=kit&q=absent", alex), 200,
		`href="/assets?category=dinghy&amp;status=Available&amp;via=kit">Show all available dinghies</a>`)
	expect(t, demo.get(landing+"&q=003", alex), 200, `<details class="reservation-action" open>`, choose)
	expect(t, demo.get(page+"?category=dinghy&status=Available", alex), 200,
		`href="/assets?category=dinghy&amp;status=Available#item-SBSC-DGY-003"`)
	m := demo.get(page, alex)
	expect(t, m, 200, ">Catalogue</a>", "Switch to administrator", "Rack 3.")
	if strings.Contains(m.Body.String(), "Bookable by assessed members") {
		t.Fatal("demo appears to require an assessment")
	}
	ordinary := fixture(t, Site{})
	for _, body := range []string{ordinary.get(landing, alex).Body.String(), demo.get("/assets", alex).Body.String()} {
		if strings.Contains(body, list) || strings.Contains(body, choose) || !strings.Contains(body, "Equipment catalogue") {
			t.Fatal("the ordinary catalogue turned into the dinghy picker")
		}
	}
	expect(t, ordinary.get(page, alex), 200, "Rack 3. Bookable by assessed members.")
	var wire string
	mail := func(sessions bool) []clubLetter {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, demoOrigin+"/club-mail.json", nil)
		if sessions {
			r.Header.Set("X-Club-Sessions", "1")
		}
		w := httptest.NewRecorder()
		demo.handler.ServeHTTP(w, r)
		expect(t, w, 200)
		var letters []clubLetter
		wire = w.Body.String()
		decoder := json.NewDecoder(w.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&letters); err != nil {
			t.Fatal(err)
		}
		var found []clubLetter
		for _, l := range letters {
			if l.Kind == "reserved" {
				found = append(found, l)
			}
		}
		return found
	}
	if len(mail(true)) > 0 {
		t.Fatal("unexpected reservation before saving")
	}
	fields := url.Values{"dinghy": {boat}, "day": {day}, "session": {"Morning"}, "demo_generation": {generationAfter}}
	for range 2 {
		r := demoForm("/reservations", fields)
		r.Header.Set("HX-Request", "true")
		w := demo.request(r, alex)
		expect(t, w, 200, `data-reserved="SBSC-DGY-003/2027-01-02/Morning"`, "Your dinghy is reserved", "See other times", "Gear checklist", `data-switch-slot="SBSC-DGY-003/2027-01-02/Morning"`)
	}
	mine := demo.get("/reservations", alex)
	expect(t, mine, 200, "Switch to administrator", `data-switch-kind="reservations"`, ">Catalogue</a>", "Anyone using this account can cancel.")
	if strings.Count(mine.Body.String(), "every 12 hours") != 1 {
		t.Fatal("expected just one shared account notice")
	}
	cancel := regexp.MustCompile(`action="(/reservations/([^/"]+)/cancel)"`).FindStringSubmatch(mine.Body.String())
	if len(cancel) != 3 {
		t.Fatal("missing owner cancellation form")
	}
	expectedTime := time.Date(2027, 1, 2, 8, 0, 0, 0, demo.zone).UnixMilli()
	for _, enhanced := range []bool{true, false, true} {
		got := mail(enhanced)
		if !enhanced {
			if len(got) != 0 {
				t.Fatal("old reader received a new notice kind")
			}
			continue
		}
		if len(got) != 1 || got[0].Account != "club" || got[0].Record != boat+"/"+day+"/Morning" || got[0].At != expectedTime || got[0].Subject != "Club reservation · Single-handed training dinghy 3" {
			t.Fatalf("want the single public slot and its sailing time, got %+v", got)
		}
		for _, private := range []string{alex.Email, cancel[2], generationAfter} {
			if strings.Contains(wire, private) {
				t.Fatal("private field in club mail")
			}
		}
	}
	expected := `https://bookings.demo.backbar.run/bookings?dinghy=SBSC-DGY-003&amp;taken=20270102M`
	expect(t, demo.get(page, taylor), 200, expected, "Switch to member")
	expect(t, demo.get(landing, taylor), 200, expected, "Taken · Sat 2 Jan · Morning", "Switch to member", "Manage")
	conflict := demo.get("/reservations?dinghy="+boat+"&day="+day+"&session=Morning", taylor)
	expect(t, conflict, 200, expected, "That session is taken.", `data-switch-slot="SBSC-DGY-003/2027-01-02/Morning"`)
	if strings.Contains(conflict.Body.String(), cancel[2]) || strings.Contains(conflict.Body.String(), "Your dinghy is reserved") {
		t.Fatal("public session revealed another account's cancellation")
	}
	// A second account books a later sailing. All apps should see it first,
	// while the equipment list still starts with the next sailing.
	later := url.Values{"dinghy": {boat}, "day": {day}, "session": {"Afternoon"}, "demo_generation": {generationAfter}}
	expect(t, demo.request(demoForm("/reservations", later), taylor), 303)
	expect(t, demo.request(demoForm("/reservations", fields), alex), 303) // retry the first booking
	got := mail(true)
	if len(got) != 2 || got[0].Record != boat+"/"+day+"/Afternoon" || got[1].Record != boat+"/"+day+"/Morning" || got[0].At <= got[1].At {
		t.Fatalf("expected newest reservation first with its own sailing time: %+v", got)
	}
	expect(t, demo.get(page, taylor), 200, "Sat 2 Jan · Morning<br>Sat 2 Jan · Afternoon", expected+"-20270102A")
	second := regexp.MustCompile(`action="(/reservations/([^/"]+)/cancel)"`).FindStringSubmatch(demo.get("/reservations", taylor).Body.String())
	if len(second) != 3 {
		t.Fatal("missing second account cancellation")
	}
	for _, private := range []string{alex.Email, taylor.Email, cancel[2], second[2], generationAfter} {
		if strings.Contains(wire, private) {
			t.Fatal("private field in club reservation notices")
		}
	}
	expect(t, demo.request(demoForm(second[1], url.Values{"demo_generation": {generationAfter}}), taylor), 303)
	if remaining := mail(true); len(remaining) != 1 || remaining[0].Record != boat+"/"+day+"/Morning" {
		t.Fatal("cancelling the newer booking did not leave the earlier one first")
	}
	cancelAction := demoForm(cancel[1], url.Values{"demo_generation": {generationAfter}})
	cancelAction.Header.Set("HX-Request", "true")
	cancelled := demo.request(cancelAction, alex)
	expect(t, cancelled, 200, "Reservation cancelled.")
	if strings.Contains(cancelled.Body.String(), "data-switch-slot") {
		t.Fatal("role switch would reopen the cancelled sailing")
	}
	expect(t, demo.get(landing, taylor), 200, choose)
	if len(mail(true)) > 0 || strings.Contains(demo.get(page, taylor).Body.String(), "&amp;taken=") {
		t.Fatal("cancelled session still in club mail or picker")
	}
}

func TestDinghyListWithNoTimeLeft(t *testing.T) {
	testkit.SkipInMutationRun(t)
	demo := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		// The morning of the first Saturday has already started. Seven choices remain.
		d.Store.WithClock(func() time.Time { return time.Date(2027, 1, 2, 9, 0, 0, 0, d.Config.Zone) })
	})
	const boat = "SBSC-DGY-003"
	const all = "/assets?category=dinghy&status=Available"
	const one = all + "&q=" + boat
	const full = "All sessions taken"
	const plan = `href="https://bookings.demo.backbar.run/bookings" rel="noreferrer">Plan a sail without reserving</a>`
	for _, day := range []string{"2027-01-02", "2027-01-03", "2027-01-09", "2027-01-10"} {
		for _, session := range []string{"Morning", "Afternoon"} {
			if day == "2027-01-02" && session == "Morning" {
				continue
			}
			fields := url.Values{"dinghy": {boat}, "day": {day}, "session": {session}, "demo_generation": {generationAfter}}
			expect(t, demo.request(demoForm("/reservations", fields), alex), 303)
		}
	}
	fullList := demo.get(one, taylor)
	expect(t, fullList, 200, full, "Review times for Single-handed training dinghy 3", plan, "Show all available dinghies",
		"taken=20270102A-20270103M-20270103A-20270109M-20270109A-20270110M-20270110A")
	if strings.Contains(fullList.Body.String(), "Choose a session for Single-handed training dinghy 3") {
		t.Fatal("a full boat still offers a choice")
	}
	expect(t, demo.get("/assets/"+boat+"?via=kit", taylor), 200, full, "Review times", `href="/assets?category=dinghy&amp;status=Available&amp;via=kit">find another dinghy</a>`)
	review := demo.get("/reservations?dinghy="+boat+"&day=2027-01-02&session=Afternoon", taylor)
	expect(t, review, 200, "That session is taken.", "Find another dinghy")
	if strings.Contains(review.Body.String(), "Choose another time") {
		t.Fatal("the review offered a time on a full boat")
	}
	mixed := demo.get(all, taylor)
	expect(t, mixed, 200, full, "Choose a session for")
	if strings.Contains(mixed.Body.String(), plan) {
		t.Fatal("one full boat hid the other choices")
	}
	match := regexp.MustCompile(`action="(/reservations/[^/"]+/cancel)"`).FindStringSubmatch(demo.get("/reservations", alex).Body.String())
	if len(match) != 2 {
		t.Fatal("missing cancellation")
	}
	expect(t, demo.request(demoForm(match[1], url.Values{"demo_generation": {generationAfter}}), alex), 303)
	reopened := demo.get(one, taylor)
	expect(t, reopened, 200, "Choose a session for Single-handed training dinghy 3", "Next free · Sat 2 Jan · Afternoon")
	if strings.Contains(reopened.Body.String(), full) {
		t.Fatal("a cancelled session still appears full")
	}
}
