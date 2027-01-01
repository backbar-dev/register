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
	expect(t, demo.get(landing+"&q=no-such-dinghy", alex), 200, `<details class="reservation-action" open>`, "No match.", "Clear filters")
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
		if err := json.Unmarshal(w.Body.Bytes(), &letters); err != nil {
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
		expect(t, w, 200, `data-reserved="SBSC-DGY-003/2027-01-02/Morning"`, "Dinghy reserved for this account.")
	}
	mine := demo.get("/reservations", alex)
	expect(t, mine, 200, "Switch to administrator", ">Catalogue</a>", "Anyone using this account can cancel.")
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
		raw, _ := json.Marshal(got)
		for _, private := range []string{alex.Email, cancel[2], generationAfter} {
			if strings.Contains(string(raw), private) {
				t.Fatal("private field in club mail")
			}
		}
	}
	expected := `https://bookings.demo.backbar.run/bookings?dinghy=SBSC-DGY-003&amp;taken=20270102M`
	expect(t, demo.get(page, taylor), 200, expected, "Switch to member")
	expect(t, demo.get(landing, taylor), 200, expected, "Taken · Sat 2 Jan · Morning", "Switch to member", "Manage")
	conflict := demo.get("/reservations?dinghy="+boat+"&day="+day+"&session=Morning", taylor)
	expect(t, conflict, 200, expected, "That session is taken.")
	if strings.Contains(conflict.Body.String(), cancel[2]) {
		t.Fatal("public session revealed another account's cancellation")
	}
	expect(t, demo.request(demoForm(cancel[1], url.Values{"demo_generation": {generationAfter}}), alex), 303)
	expect(t, demo.get(landing, taylor), 200, choose)
	if len(mail(true)) > 0 || strings.Contains(demo.get(page, taylor).Body.String(), "&amp;taken=") {
		t.Fatal("cancelled session still in club mail or picker")
	}
}
