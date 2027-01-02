package web

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/backbar"
	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/register/internal/config"
	"github.com/backbar-dev/register/internal/store"
)

const origin = "https://register.example.org"
const seedAssetID = "SBSC-DGY-001"

var alex = testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
var jamie = testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user"}}
var taylor = testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", AdminRole}}
var anonymous = testkit.Identity{}

type webFixture struct {
	store   *store.Store
	handler http.Handler
	signer  *testkit.Signer
	zone    *time.Location
}

func fixture(t *testing.T, site Site, configure ...func(*Deps)) *webFixture {
	t.Helper()
	return fixtureAt(t, site, filepath.Join(t.TempDir(), "app.db"), configure...)
}

func fixtureAt(t *testing.T, site Site, path string, configure ...func(*Deps)) *webFixture {
	t.Helper()
	t.Setenv(gateway.EnvProxyAddress, testkit.ProxyAddress)
	signer := testkit.SignedIdentity(t, "register")
	zone, err := config.Zone("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	site.Name = "register"
	deps := Deps{Config: config.Config{PublicURL: origin, Zone: zone}, Store: st, Site: site, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, configure := range configure {
		configure(&deps)
	}
	srv, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return &webFixture{store: deps.Store, handler: srv.Handler(), signer: signer, zone: zone}
}

func (f *webFixture) request(r *http.Request, id testkit.Identity) *httptest.ResponseRecorder {
	f.sign(r, id)
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, r)
	return response
}

func (f *webFixture) sign(r *http.Request, id testkit.Identity) {
	id.Sign(r)
	if id.Named() || len(id.Roles) != 0 || id.IsCard() {
		f.signer.Sign(r)
	}
}

func (f *webFixture) get(path string, id testkit.Identity) *httptest.ResponseRecorder {
	return f.request(httptest.NewRequest(http.MethodGet, origin+path, nil), id)
}

func get(h http.Handler, path, email, roles string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, origin+path, nil)
	request.Header.Set(gateway.HeaderEmail, email)
	request.Header.Set(gateway.HeaderRoles, roles)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	return response
}

func newServer(t *testing.T, site Site) http.Handler {
	testkit.SkipInMutationRun(t)
	f := fixture(t, site)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := testkit.Identity{Email: r.Header.Get(gateway.HeaderEmail)}
		if roles := r.Header.Get(gateway.HeaderRoles); roles != "" {
			id.Roles = strings.Split(roles, ",")
		}
		f.sign(r, id)
		f.handler.ServeHTTP(w, r)
	})
}

func form(path string, fields url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, origin+path, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	return r
}

func (f *webFixture) post(path string, fields url.Values, id testkit.Identity) *httptest.ResponseRecorder {
	return f.request(form(path, fields), id)
}

func expect(t *testing.T, w *httptest.ResponseRecorder, code int, body ...string) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("HTTP %d, want %d: %.700s", w.Code, code, w.Body.String())
	}
	for _, part := range body {
		if !strings.Contains(w.Body.String(), part) {
			t.Errorf("response has no %q", part)
		}
	}
}

func (f *webFixture) loanForm(borrower string, due time.Time) url.Values {
	due = due.In(f.zone)
	return url.Values{"loan_revision": {"0"}, "borrower": {borrower}, "due_date": {due.Format(time.DateOnly)}, "due_time": {due.Format("15:04")}, "notes": {"Private loan notes"}}
}

func TestDeclaredRoutes(t *testing.T) {
	file, err := backbar.LoadDir(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Deps{Config: config.Config{PublicURL: origin}, Site: Site{Name: "register"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := backbar.CheckRouter(srv.Routes(), file); err != nil {
		t.Fatal(err)
	}
}

func TestClubRoleSwitch(t *testing.T) {
	const destination = "https://demo.example.com/demo/switch?rd=https%3A%2F%2Fregister.example.org%2Fassets"
	t.Setenv(frame.EnvAncestor, "")
	t.Setenv(frame.EnvBuiltURL, "")
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, destination)
	cfg, err := frame.FromEnv(origin, "register")
	if err != nil {
		t.Fatal(err)
	}
	configured := func(d *Deps) { d.Frame = cfg }
	club := Site{ClubVisit: true}
	demo := fixture(t, club, configured)
	disabled := fixture(t, club)
	ordinary := fixture(t, Site{}, configured)
	for _, tc := range []struct {
		id                        testkit.Identity
		path, role, target, label string
	}{
		{alex, "/assets", "Member", "admin", "Switch to administrator"},
		{taylor, "/assets", "Administrator", "member", "Switch to member"},
		{taylor, "/admin", "Administrator", "member", "Switch to member"},
	} {
		w := demo.get(tc.path, tc.id)
		expect(t, w, http.StatusOK, "South Bay Register", ">Front desk</a>", ">Bookings</a>", ">Register</a>", ">Requests</a>", "Signed in as <strong>"+tc.role+"</strong>", tc.label,
			`href="https://demo.example.com/demo/switch?as=`+tc.target+`&amp;rd=https%3A%2F%2Fregister.example.org%2Fassets"`)
		if strings.Contains(w.Body.String(), `data-visit=`) {
			t.Errorf("%s %s offers a return without a visit", tc.role, tc.path)
		}
		if strings.Count(w.Body.String(), `class="demo-switch"`) != 1 {
			t.Errorf("%s %s should have one switch", tc.role, tc.path)
		}
		for _, f := range []*webFixture{disabled, ordinary} {
			w = f.get(tc.path, tc.id)
			expect(t, w, http.StatusOK)
			if strings.Contains(w.Body.String(), "register-account") || strings.Contains(w.Body.String(), "demo-switch") {
				t.Errorf("%s %s shows a switch outside a configured club visit", tc.role, tc.path)
			}
		}
	}
	expect(t, demo.get("/assets", taylor), http.StatusOK, `href="/loans">Loans`, `href="/admin">Manage`)
	w := demo.get("/admin/assets/register", taylor)
	expect(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), "demo-switch") {
		t.Error("the equipment form should not switch accounts")
	}
}

func TestDemoLoanOffersMemberWithoutReplacingCorrections(t *testing.T) {
	demo := fixture(t, Site{ClubVisit: true})
	path := "/admin/loans/" + seedAssetID + "/record"
	expect(t, demo.get(path, taylor), http.StatusOK, `value="member@example.com"`)
	w := demo.post(path, url.Values{"borrower": {"sailing@example.com"}}, taylor)
	expect(t, w, http.StatusUnprocessableEntity, `value="sailing@example.com"`)
	ordinary := fixture(t, Site{})
	w = ordinary.get(path, taylor)
	expect(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), `value="member@example.com"`) {
		t.Error("ordinary checkout must not supply a borrower")
	}
}

func TestClubVisitOffersContextualAppLinks(t *testing.T) {
	site := nativeSite
	site.ClubVisit = true
	site.Native = true
	h := newServer(t, site)
	home := get(h, "/", "", "")
	assets := get(h, "/assets", alex.Email, "user")
	missingMember := get(h, "/assets/SBSC-RAD-099", alex.Email, "user")
	missingAdmin := get(h, "/assets/SBSC-RAD-099", taylor.Email, "user,admin")
	missingAnonymous := get(h, "/assets/SBSC-RAD-099", "", "")
	if strings.Contains(home.Body.String(), "for signed-in members") {
		t.Error("shared club home still asks visitors to sign in")
	}
	if home.Code != 200 || strings.Contains(home.Body.String(), "bookings.demo.backbar.run") || strings.Contains(home.Body.String(), "requests.demo.backbar.run") {
		t.Errorf("public home must not promote member tasks (status %d)", home.Code)
	}
	if assets.Code != 200 || !strings.Contains(assets.Body.String(), `href="https://southbay.backbar.run/handbook/" rel="noreferrer"`) || !strings.Contains(assets.Body.String(), "<span>Front desk</span>") {
		t.Errorf("member catalogue missing Front desk navigation (status %d)", assets.Code)
	}
	label := get(h, adminAssetPath(seedAssetID)+"/label", taylor.Email, "user,admin")
	expect(t, label, http.StatusOK, "Scan the QR code to open this equipment record.")
	if strings.Contains(label.Body.String(), "usual sign-in") {
		t.Error("club label should open the record directly")
	}
	expect(t, missingMember, http.StatusNotFound, `href="/assets">Return to the catalogue`)
	expect(t, missingAdmin, http.StatusNotFound, `href="/">Return to the home page`)
	expect(t, missingAnonymous, http.StatusUnauthorized, `href="/">Return to the home page`, "On the home page, choose “Open the catalogue” to try again.")
	if !strings.Contains(assets.Body.String(), "Everyone can see what you enter. Use fictional details only. The demo resets every 12 hours.") {
		t.Error("member catalogue missing shared demonstration notice")
	}
	const kit = `href="https://southbay.backbar.run/handbook/booking-club-boats/" rel="noreferrer"`
	const radio = "/assets/SBSC-RAD-001?q=radio&via=kit"
	results := get(h, "/assets?q=radio&via=kit", alex.Email, "user")
	if !strings.Contains(results.Body.String(), kit) || !strings.Contains(results.Body.String(), `href="/assets/SBSC-RAD-001?q=radio&amp;via=kit"`) {
		t.Error("radio search lost its checklist origin")
	}
	expect(t, get(h, radio, taylor.Email, "user,admin"), 200, kit)
	if !strings.Contains(get(h, radio, alex.Email, "user").Body.String(), kit) {
		t.Error("radio detail lost its checklist return")
	}
	for _, page := range []string{
		get(h, "/assets?q=radio", alex.Email, "user").Body.String(),
		get(h, "/assets?q=radio", taylor.Email, "user,admin").Body.String(),
		get(h, "/assets?via=other", alex.Email, "user").Body.String(),
	} {
		if strings.Contains(page, kit) {
			t.Error("checklist return outside a kit lookup")
		}
	}
	dinghy := get(h, "/assets/SBSC-DGY-001", alex.Email, "user")
	if dinghy.Code != 200 || !strings.Contains(dinghy.Body.String(), `href="https://bookings.demo.backbar.run/bookings?dinghy=SBSC-DGY-001" rel="noreferrer">Choose a session`) || strings.Contains(dinghy.Body.String(), "does not reserve") {
		t.Errorf("available dinghy missing the sailing planner handoff (status %d)", dinghy.Code)
	}
	expect(t, get(h, "/assets/SBSC-DGY-001", taylor.Email, "user,admin"), 200,
		`href="https://bookings.demo.backbar.run/bookings?dinghy=SBSC-DGY-001"`)
	damagedDinghy := get(h, "/assets/SBSC-DGY-006", alex.Email, "user")
	if damagedDinghy.Code != 200 || strings.Contains(damagedDinghy.Body.String(), "Plan an outing") {
		t.Errorf("dinghy needing attention must not offer the sailing planner (status %d)", damagedDinghy.Code)
	}
	trolley := get(h, "/assets/SBSC-TRL-003", alex.Email, "user")
	if trolley.Code != 200 || !strings.Contains(trolley.Body.String(), `<a class="button button--primary" href="https://requests.demo.backbar.run/requests/01KBP000000000000000000001" rel="noreferrer">View existing wheel repair</a>`) {
		t.Errorf("member trolley page missing the seeded repair handoff (status %d)", trolley.Code)
	}
	expect(t, get(h, "/assets/SBSC-TRL-003?via=kit", alex.Email, "user"), 200,
		`href="https://requests.demo.backbar.run/requests/01KBP000000000000000000001?example=gear"`, `status=Available&amp;via=kit`)
	expect(t, get(h, "/assets/SBSC-TRL-003?via=kit", taylor.Email, "user,admin"), 200,
		`href="https://requests.demo.backbar.run/requests/01KBP000000000000000000001?example=gear"`)

	for _, path := range []string{"/assets/SBSC-TRL-003", "/report-damage/SBSC-TRL-003"} {
		page := get(h, path, alex.Email, "user")
		if page.Code != 200 || !strings.Contains(page.Body.String(), "Administrators and anyone using this account can see your report and photo.") || strings.Contains(page.Body.String(), "Only you") {
			t.Errorf("%s must explain who can see a shared report and photo (status %d)", path, page.Code)
		}
	}
	if strings.Contains(home.Body.String()+assets.Body.String(), "club.example.invalid") {
		t.Error("club visit links to a rehearsal-only destination")
	}
}

func TestClubVisitMarksOriginalTrolleyNoteAfterRepair(t *testing.T) {
	f := fixture(t, nativeSite, demoDataset(t, generationAfter))
	path := assetPath("SBSC-TRL-003")
	initial := f.get(path, alex)
	expect(t, initial, http.StatusOK, "Needs attention", "One wheel has seized.")
	if strings.Contains(initial.Body.String(), "Original note") {
		t.Fatal("the initial equipment note should not be marked historical")
	}

	yesterday := time.Now().In(f.zone).AddDate(0, 0, -1)
	fields := url.Values{
		"demo_generation": {generationAfter}, "kind": {"Maintenance"}, "condition": {"Good"},
		"details": {"Replaced the seized wheel."}, "work_date": {yesterday.Format(time.DateOnly)},
		"work_time": {"12:00"},
	}
	receipt := f.request(demoForm(historyPath("SBSC-TRL-003")+"/record", fields), taylor)
	expect(t, receipt, http.StatusSeeOther)

	repaired := f.get(path, alex)
	expect(t, repaired, http.StatusOK, `>Available<`, "Original note</strong><br>One wheel has seized.",
		`<a class="button" href="https://requests.demo.backbar.run/requests/01KBP000000000000000000001" rel="noreferrer">View existing wheel repair</a>`)
	if strings.Contains(repaired.Body.String(), `<a class="button button--primary" href="https://requests.demo.backbar.run/requests/01KBP000000000000000000001"`) {
		t.Fatal("the existing repair link should not be primary after the trolley is repaired")
	}

	ordinary := fixture(t, nativeSite)
	ordinaryDetail := ordinary.get(path, alex)
	expect(t, ordinaryDetail, http.StatusOK, "One wheel has seized.")
	if strings.Contains(ordinaryDetail.Body.String(), "Original note") || strings.Contains(ordinaryDetail.Body.String(), "View existing wheel repair") {
		t.Fatal("ordinary equipment detail contains member-demo copy")
	}
}

func TestBookingURLOnlyCarriesSeededAvailableDinghies(t *testing.T) {
	for _, id := range []string{
		"SBSC-DGY-001", "SBSC-DGY-002", "SBSC-DGY-003", "SBSC-DGY-004", "SBSC-DGY-005", "SBSC-DGY-006",
		"SBSC-DGY-011", "SBSC-DGY-012", "SBSC-DGY-013", "SBSC-DGY-014",
	} {
		view := assetView{Asset: store.Asset{ID: id, CategoryID: "dinghy", Condition: "Good", Baseline: true}}
		want := "https://bookings.demo.backbar.run/bookings?dinghy=" + id
		if got := view.BookingURL(); got != want {
			t.Errorf("BookingURL for %s = %q, want %q", id, got, want)
		}
	}
	for _, asset := range []store.Asset{
		{ID: "SBSC-DGY-006", CategoryID: "dinghy", Condition: "Needs attention", Baseline: true},
		{ID: "SBSC-DGY-007", CategoryID: "dinghy", Condition: "Good"},
		{ID: "SBSC-DGY-015", CategoryID: "dinghy", Condition: "Good"},
		{ID: "SBSC-RIB-001", CategoryID: "rescue", Condition: "Good"},
		{ID: "SBSC-DGY-001", CategoryID: "dinghy", Condition: "Good"},
	} {
		if got := (assetView{Asset: asset}).BookingURL(); got != "" {
			t.Errorf("BookingURL for %+v = %q, want no handoff", asset, got)
		}
	}
}

func TestTakenSessionSnapshotIsCanonicalAndBounded(t *testing.T) {
	zone, err := config.Zone("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, time.January, 30, 12, 30, 0, 0, zone)
	asset := store.Asset{ID: "SBSC-DGY-011", Reserved: []store.Slot{
		{Boat: "SBSC-DGY-011", Day: "2027-01-30", Session: "Morning"}, // started
		{Boat: "SBSC-DGY-011", Day: "2027-01-30", Session: "Afternoon"},
		{Boat: "SBSC-DGY-31", Day: "2027-01-31", Session: "Morning"}, // another boat
		{Boat: "SBSC-DGY-011", Day: "2027-01-31", Session: "Morning"},
		{Boat: "SBSC-DGY-011", Day: "2027-01-31", Session: "Afternoon"},
		{Boat: "SBSC-DGY-011", Day: "2027-02-06", Session: "Morning"},
		{Boat: "SBSC-DGY-011", Day: "2027-02-06", Session: "Morning"}, // duplicate
		{Boat: "SBSC-DGY-011", Day: "2027-02-06", Session: "Afternoon"},
		{Boat: "SBSC-DGY-011", Day: "2027-02-07", Session: "Morning"},
		{Boat: "SBSC-DGY-011", Day: "2027-02-07", Session: "Afternoon"},
		{Boat: "SBSC-DGY-011", Day: "2027-02-13", Session: "Morning"}, // outside window
		{Boat: "SBSC-DGY-011", Day: "2027-02-01", Session: "Morning"}, // weekday
		{Boat: "SBSC-DGY-011", Day: "2027-02-07", Session: "Night"},
	}}
	want := "20270130A-20270131M-20270131A-20270206M-20270206A-20270207M-20270207A"
	if got := takenSessionSnapshot(asset, now); got != want {
		t.Fatalf("snapshot = %q, want %q", got, want)
	}
}

func TestDemoBookingURLCarriesOnlyCurrentSeededSnapshot(t *testing.T) {
	zone, err := config.Zone("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, time.January, 30, 12, 30, 0, 0, zone)
	f := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Store.WithClock(func() time.Time { return now })
	})
	s, err := New(Deps{Config: config.Config{PublicURL: demoOrigin, Zone: zone}, Store: f.store, Site: nativeSite})
	if err != nil {
		t.Fatal(err)
	}
	asset := store.Asset{
		ID: "SBSC-DGY-011", CategoryID: "dinghy", Baseline: true, Condition: "Good",
		Reserved: []store.Slot{{Boat: "SBSC-DGY-011", Day: "2027-02-06", Session: "Morning"}},
	}
	want := "https://bookings.demo.backbar.run/bookings?dinghy=SBSC-DGY-011&taken=20270206M"
	if got := s.demoBookingURL(asset); got != want {
		t.Fatalf("demo booking URL = %q, want %q", got, want)
	}
	asset.Baseline = false
	if got := s.demoBookingURL(asset); got != "" {
		t.Fatalf("non-seeded booking URL = %q, want empty", got)
	}
	asset.Baseline = true
	s.cfg.PublicURL = origin
	if got := s.demoBookingURL(asset); got != "" {
		t.Fatalf("non-demo booking URL = %q, want empty", got)
	}
}

func TestRegisterMemberAndAdminFlows(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	other := fixture(t, nativeSite)
	base := assetPath(seedAssetID)
	expect(t, f.get("/", anonymous), 200, "Equipment Log")
	expect(t, f.get("/privacy", anonymous), 200, "Privacy")
	expect(t, f.get("/assets", anonymous), 401)
	expect(t, f.get("/assets?q=SBSC-DGY-001", alex), 200, "Single-handed training dinghy 1")
	expect(t, f.get("/assets?q=SBSC-DGY-001&status=Available&extra=ignored", alex), 200,
		`scope="row" id="item-SBSC-DGY-001"`, `href="/assets/SBSC-DGY-001?q=SBSC-DGY-001&amp;status=Available"`)
	expect(t, f.get(base+"?status=On+loan&location=shed&page=2&category=boats&q=rig%26sail&extra=ignored", alex), 200,
		`href="/assets?category=boats&amp;location=shed&amp;page=2&amp;q=rig%26sail&amp;status=On&#43;loan">Catalogue`)
	expect(t, f.get(base+"?q=SBSC-DGY-001&status=Available", alex), 200,
		`href="/assets?q=SBSC-DGY-001&amp;status=Available#item-SBSC-DGY-001">Catalogue`)
	expect(t, f.get(base, alex), 200, `href="/assets">Catalogue`, "Available", "Dinghy · Type illustration")
	expect(t, f.get(adminAssetPath(seedAssetID)+"/label", alex), 403)
	expect(t, f.get(adminAssetPath(seedAssetID)+"/label", taylor), 200, "Print label", "SBSC-DGY-001", "requires the usual sign-in")
	expect(t, f.get(adminAssetPath(seedAssetID)+"/qr", taylor), 200)
	expect(t, f.get(base, anonymous), 401)

	expect(t, f.post("/admin/loans/"+seedAssetID+"/record", f.loanForm(alex.Email, time.Now().Add(24*time.Hour)), alex), 403)
	loan := f.post("/admin/loans/"+seedAssetID+"/record", f.loanForm(alex.Email, time.Now().Add(24*time.Hour)), taylor)
	expect(t, loan, 303)
	loanURL := loan.Header().Get("Location")
	expect(t, f.get(loanURL, alex), 200, "Private loan notes")
	expect(t, f.get(loanURL, jamie), 404)
	expect(t, other.get(loanURL, taylor), 404)
	expect(t, f.get("/loans", jamie), 200, "There are no loans to show.")
	expect(t, f.get("/loans", alex), 200, "Single-handed training dinghy 1")
	expect(t, f.get(base, jamie), 200, "On loan")
	expect(t, other.get(base, taylor), 200, "Available")
	if strings.Contains(f.get(base, jamie).Body.String(), "Private loan notes") {
		t.Fatal("loan notes appeared on the catalogue")
	}
	const prerequisite = "Record the return before retiring this equipment."
	const retireButton = "Retire this equipment"
	onLoan := f.get(base, taylor)
	expect(t, onLoan, 200, prerequisite, `href="/loans">Workspace loans</a>`)
	if strings.Contains(onLoan.Body.String(), retireButton) || strings.Contains(f.get(base, jamie).Body.String(), prerequisite) {
		t.Fatal("unexpected retirement controls while the equipment is on loan")
	}
	// A form opened before checkout must still be refused by the store.
	stale := f.post(adminAssetPath(seedAssetID)+"/retire", nil, taylor)
	expect(t, stale, 422, prerequisite, `href="/loans">Workspace loans</a>`)
	if strings.Count(stale.Body.String(), prerequisite) != 1 || strings.Contains(stale.Body.String(), retireButton) {
		t.Fatal("stale retirement form did not give a single recovery step")
	}
	expect(t, f.post("/admin/loans/"+seedAssetID+"/record", f.loanForm(jamie.Email, time.Now().Add(24*time.Hour)), taylor), 422, "already on loan")
	id := strings.TrimPrefix(loanURL, "/loans/")
	editURL := "/admin/loans/" + id + "/change"
	expect(t, f.post(editURL, url.Values{"action": {"return"}}, jamie), 403)
	expect(t, other.post(editURL, url.Values{"action": {"return"}}, taylor), 404)
	expect(t, f.post(editURL, url.Values{"action": {"return"}}, taylor), 303)
	expect(t, f.get(loanURL, taylor), 200, "Returned")
	expect(t, f.get(base, jamie), 200, "Available")
	expect(t, f.get(base, taylor), 200, retireButton)
	expect(t, f.post(adminAssetPath(seedAssetID)+"/retire", nil, taylor), 303)
	expect(t, f.get(base, jamie), 200, "Retired")
	expect(t, other.get(base, taylor), 200, "Available")
	expect(t, f.post("/admin/loans/"+seedAssetID+"/record", f.loanForm(alex.Email, time.Now().Add(24*time.Hour)), taylor), 422, "Retired equipment cannot be loaned.")
}

func TestRegisterOverdueAndValidation(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	past := time.Now().Add(-72 * time.Hour)
	f.store.WithClock(func() time.Time { return past })
	fields := f.loanForm(alex.Email, past.Add(24*time.Hour))
	fields.Set("borrower", "Alex <alex@demo.example.invalid>")
	path := "/admin/loans/" + seedAssetID + "/record"
	expect(t, f.post(path, fields, taylor), 422, "Enter the borrower")
	fields.Set("borrower", strings.ToUpper(alex.Email))
	expect(t, f.post(path, fields, taylor), 303)
	expect(t, f.get("/admin/loans/overdue", taylor), 200, `aria-label="Single-handed training dinghy 1 · Overdue · `, `aria-hidden="true">Borrower</span>`, `aria-hidden="true">Due</span>`)
	expect(t, f.get("/loans", alex), 200, `aria-label="Single-handed training dinghy 1 · Overdue · `, `aria-hidden="true">Due</span>`)
	expect(t, f.get("/admin/loans/overdue", alex), 403)
}

func TestDamageReportLinksForSameEquipment(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	var links []string
	for _, detail := range []string{"Split seat", "Torn cover"} {
		result := f.post("/report-damage/"+seedAssetID, url.Values{"details": {detail}}, alex)
		expect(t, result, 303)
		links = append(links, `aria-label="Single-handed training dinghy 1 `+detail+`" href="`+result.Header().Get("Location")+`"`)
	}
	expect(t, f.get("/faults", alex), 200, links...)
	expect(t, f.get("/faults", taylor), 200, links...)
}

func TestRegisterDamagePhotoAndCSRF(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	other := fixture(t, nativeSite)
	path := "/report-damage/" + seedAssetID
	expect(t, f.get(path, alex), 200, `name="details"`)
	noOrigin := form(path, url.Values{"details": {"Missing origin"}})
	noOrigin.Header.Del("Origin")
	expect(t, f.request(noOrigin, alex), 403)
	wrongOrigin := form(path, url.Values{"details": {"Wrong origin"}})
	wrongOrigin.Header.Set("Origin", "https://another.example.org")
	expect(t, f.request(wrongOrigin, alex), 403)
	list := f.get("/faults", alex)
	expect(t, list, 200)
	if strings.Contains(list.Body.String(), "Missing origin") || strings.Contains(list.Body.String(), "Wrong origin") {
		t.Fatal("a report without the correct origin was saved")
	}
	expect(t, f.post(path, url.Values{"details": {""}}, alex), 422, "Describe the damage")
	expect(t, f.request(photoForm(t, path, []byte("<svg/>")), alex), 422, "Choose one JPEG or PNG")
	var photo bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.Black)
	if err := png.Encode(&photo, img); err != nil {
		t.Fatal(err)
	}
	report := f.request(photoForm(t, path, photo.Bytes()), alex)
	expect(t, report, 303)
	id := report.Header().Get("Location")
	expect(t, f.get(id, alex), 200, "Cracked &lt;script&gt; fitting")
	expect(t, f.get(id+"/photo", alex), 200)
	expect(t, f.get(id, jamie), 404)
	expect(t, f.get(id+"/photo", jamie), 404)
	expect(t, other.get(id+"/photo", taylor), 404)
	expect(t, f.get(id+"/photo", taylor), 200)
	expect(t, f.get("/faults", alex), 200, "Cracked")
	if strings.Contains(f.get("/faults", jamie).Body.String(), "Cracked") {
		t.Fatal("private report leaked")
	}
}

func photoForm(t *testing.T, path string, content []byte) *http.Request {
	t.Helper()
	var data bytes.Buffer
	writer := multipart.NewWriter(&data)
	if err := writer.WriteField("details", "Cracked <script> fitting"); err != nil {
		t.Fatal(err)
	}
	photo, err := writer.CreateFormFile("photo", "photo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := photo.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, origin+path, &data)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Origin", origin)
	return r
}

func TestRegisterOverlaysMaintenanceAndReset(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	other := fixture(t, nativeSite)
	expect(t, f.post("/admin/categories/dinghy", url.Values{"name": {"Training boats"}}, taylor), 303)
	expect(t, f.get("/categories", alex), 200, "Training boats")
	expect(t, other.get("/categories", taylor), 200, "Dinghy")
	expect(t, f.post("/admin/locations/shed", url.Values{"name": {"East shed"}}, taylor), 303)
	expect(t, f.get(assetPath(seedAssetID), alex), 200, "East shed")
	expect(t, other.get(assetPath(seedAssetID), taylor), 200, "Boat shed")
	registered := f.post("/admin/assets/register", url.Values{"code": {"SBSC-DGY-115"}, "name": {"Spare trainer"},
		"category": {"dinghy"}, "location": {"shed"}, "condition": {"Good"}}, taylor)
	expect(t, registered, 303)
	newAsset := registered.Header().Get("Location")
	expect(t, f.get(newAsset, alex), 200, "Spare trainer")
	expect(t, other.get(newAsset, taylor), 404)
	at := time.Now().Add(-time.Hour).In(f.zone)
	i := url.Values{"kind": {"Maintenance"}, "condition": {"Good"}, "details": {"Replaced the shackle"},
		"work_date": {at.Format(time.DateOnly)}, "work_time": {at.Format("15:04")}}
	path := historyPath(seedAssetID)
	expect(t, f.post(path+"/record", i, alex), 403)
	expect(t, f.post(path+"/record", i, taylor), 303)
	history := f.get(path, taylor)
	expect(t, history, 200, "Replaced the shackle", "Club history")
	prefix := `href="/admin/inspections/`
	_, after, ok := strings.Cut(history.Body.String(), prefix)
	if !ok {
		t.Fatal("history has no edit link")
	}
	inspectID, _, _ := strings.Cut(after, `"`)
	edit := "/admin/inspections/" + inspectID
	i.Set("details", "Replaced the shackle and split pin")
	expect(t, f.post(edit, i, alex), 403)
	expect(t, other.post(edit, i, taylor), 404)
	expect(t, f.post(edit, i, taylor), 303)
	expect(t, f.get(path, taylor), 200, "Replaced the shackle and split pin")
	expect(t, f.get(path, alex), 403)
	i.Set("condition", "Needs attention")
	expect(t, f.post(edit, i, taylor), 303)
	expect(t, f.get(assetPath(seedAssetID), alex), 200, "Needs attention")
	expect(t, other.get(assetPath(seedAssetID), taylor), 200, "Available")
	expect(t, f.post("/admin/loans/"+seedAssetID+"/record",
		f.loanForm(alex.Email, time.Now().Add(24*time.Hour)), taylor), 422, "needs attention")
	expect(t, other.get(path, taylor), 200, "Club history")
	if strings.Contains(other.get(path, taylor).Body.String(), "Replaced the shackle") {
		t.Fatal("maintenance leaked")
	}
	reset := fixture(t, nativeSite)
	expect(t, reset.get(newAsset, taylor), 404)
	expect(t, reset.get(assetPath(seedAssetID), taylor), 200, "Boat shed", "Available")
	expect(t, f.get(newAsset, taylor), 200, "Spare trainer")
	expect(t, f.get(path, taylor), 200, "Replaced the shackle and split pin")
}

func TestRegisterIndependentCopies(t *testing.T) {
	testkit.SkipInMutationRun(t)
	first := fixture(t, nativeSite)
	second := fixture(t, nativeSite)

	const firstCategory = "Training equipment"
	const secondCategory = "Racing equipment"
	const manage = "/admin/categories"
	expect(t, first.post(manage, url.Values{"name": {firstCategory}}, taylor), 303)
	expect(t, second.post(manage, url.Values{"name": {secondCategory}}, taylor), 303)

	for _, path := range []string{"/assets", manage} {
		firstPage, secondPage := first.get(path, taylor), second.get(path, taylor)
		expect(t, firstPage, 200, firstCategory)
		expect(t, secondPage, 200, secondCategory)
		if strings.Contains(firstPage.Body.String(), secondCategory) ||
			strings.Contains(secondPage.Body.String(), firstCategory) {
			t.Errorf("%s shows a category from another copy", path)
		}
	}
}

func TestOverdueReturnForRepeatLoan(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	now := time.Now().Add(-7 * 24 * time.Hour)
	f.store.WithClock(func() time.Time { return now })
	record := func(borrower string) string {
		t.Helper()
		path := "/admin/loans/" + seedAssetID + "/record"
		fields := f.loanForm(borrower, now.Add(24*time.Hour))
		fields.Set("loan_revision", checkoutRevision(t, f.get(path, taylor)))
		w := f.post(path, fields, taylor)
		expect(t, w, 303)
		return w.Header().Get("Location")
	}
	checkIn := func(path string) {
		t.Helper()
		w := f.post("/admin"+path+"/change", url.Values{"action": {"return"}}, taylor)
		expect(t, w, 303)
		if w.Header().Get("Location") != path {
			t.Fatal("return did not reopen the selected loan")
		}
	}
	first := record(alex.Email)
	checkIn(first)
	now = now.Add(48 * time.Hour)
	second := record(jamie.Email)
	const queue = "/admin/loans/overdue"
	const link = `href="/admin/loans/overdue">Overdue returns</a>`
	list := f.get(queue, taylor)
	expect(t, list, 200, second, jamie.Email)
	if strings.Contains(list.Body.String(), first) {
		t.Fatal("earlier returned loan still listed as overdue")
	}
	expect(t, f.get(second, taylor), 200, link, "Record the return")
	now = now.Add(48 * time.Hour)
	checkIn(second)
	expect(t, f.get(second, taylor), 200, "Returned", link)
	expect(t, f.get(queue, taylor), 200, "No loans are overdue.")
	expect(t, f.get("/loans", taylor), 200, first, second)
}

func TestInspectionFromDamageReport(t *testing.T) {
	f := fixture(t, nativeSite)
	const damage = "The cover has a tear along the seam."
	result := f.post("/report-damage/"+seedAssetID, url.Values{"details": {damage}}, alex)
	expect(t, result, 303)
	report := result.Header().Get("Location")
	path := historyPath(seedAssetID)
	view := f.get(report, taylor)
	expect(t, view, 200, damage, "Record the repair", `action="`+path+`/repair/`+strings.TrimPrefix(report, "/faults/")+`"`, `href="`+path+`"`, `href="`+report+`"`)
	if strings.Count(view.Body.String(), damage) != 1 {
		t.Fatal("the inspection must start with blank findings")
	}
	at := time.Now().Add(-time.Hour).In(f.zone)
	const work = "Replaced the cover and checked the seams."
	receipt := f.post(path+"/record", url.Values{"kind": {"Maintenance"}, "condition": {"Good"}, "details": {work}, "work_date": {at.Format(time.DateOnly)}, "work_time": {at.Format("15:04")}}, taylor)
	expect(t, receipt, 303)
	if receipt.Header().Get("Location") != path {
		t.Fatal("expected history for the reported equipment")
	}
	history := f.get(path, taylor)
	expect(t, history, 200, work)
	if strings.Contains(history.Body.String(), damage) {
		t.Fatal("report text was copied to history")
	}
	expect(t, f.get(report, alex), 200, damage, "<strong>Open</strong>")
}

func TestCorrectionFollowsInspectionDate(t *testing.T) {
	f := fixture(t, nativeSite)
	path := historyPath(seedAssetID)
	at := time.Now().Add(-2 * time.Hour).In(f.zone)
	fields := url.Values{"kind": {"Maintenance"}, "condition": {"Good"}, "details": {"Checked the shackle."}, "work_date": {at.Format(time.DateOnly)}, "work_time": {at.Format("15:04")}}
	for range store.PageSize {
		expect(t, f.post(path+"/record", fields, taylor), 303)
	}
	fields.Set("work_date", "1961-01-05")
	fields.Set("details", "Replaced the shackle.")
	expect(t, f.post(path+"/record", fields, taylor), 303)
	older := f.get(path+"?page=2", taylor)
	expect(t, older, 200, "Replaced the shackle.")
	_, rest, ok := strings.Cut(older.Body.String(), `href="/admin/inspections/`)
	if !ok {
		t.Fatal("missing correction link")
	}
	id, _, _ := strings.Cut(rest, `"`)
	id, _, _ = strings.Cut(id, "?")
	edit := "/admin/inspections/" + id + "?page=2"
	back := path + "?page=2#inspection-" + id
	expect(t, f.get(edit, taylor), 200, `href="`+back+`"`, `action="`+edit+`"`)
	fields.Set("details", "")
	expect(t, f.post(edit, fields, taylor), 422, `href="`+back+`"`, `action="`+edit+`"`)
	fields.Set("details", "Replaced the split pin.")
	save := func(want string) {
		t.Helper()
		result := f.post(edit, fields, taylor)
		expect(t, result, 303)
		if got := result.Header().Get("Location"); got != want {
			t.Fatalf("returned to %q, want %q", got, want)
		}
		page, _, _ := strings.Cut(want, "#")
		expect(t, f.get(page, taylor), 200, `id="inspection-`+id+`"`, "Replaced the split pin.")
	}
	save(back)
	at = at.Add(time.Hour)
	fields.Set("work_date", at.Format(time.DateOnly))
	fields.Set("work_time", at.Format("15:04"))
	save(path + "#inspection-" + id)
	edit = "/admin/inspections/" + id
	fields.Set("work_date", "1961-01-05")
	save(back)
}

func TestClubContact(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.ContactEmail = "help@example.org"
	site.ClubVisit = true
	h := newServer(t, site)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/", 200}, {"/privacy", 200}, {"/admin", 403},
	} {
		w := get(h, tc.path, "member@example.org", "user")
		html := w.Body.String()
		if w.Code != tc.want || strings.Contains(html, site.ContactEmail) || !strings.Contains(html, `href="https://southbay.backbar.run/handbook/"`) {
			t.Errorf("%s returned %d, want %d with a Front desk link and no sample contact", tc.path, w.Code, tc.want)
		}
	}
	site.ClubVisit = false
	page := get(newServer(t, site), "/privacy", "", "")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "mailto:"+site.ContactEmail) {
		t.Error("ordinary privacy page lost the site's contact")
	}
}
