package web

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/router"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/circuit/wordfilter"

	"github.com/backbar-dev/register/internal/config"
)

const demoOrigin = config.DemoURL
const generationBefore = "348e3fc4806df2a233ab07d41caae1da"
const generationAfter = "03ccc5233eb52f62a0f77a29ba24e052"
const demoTrolley = "SBSC-TRL-003"

func demoDataset(t *testing.T, generation string) func(*Deps) {
	t.Helper()
	return func(d *Deps) {
		d.Config.PublicURL = demoOrigin
		db, err := sqlitex.Open(d.Store.Path())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.ExecContext(t.Context(), "CREATE TABLE demo_generation (id INTEGER PRIMARY KEY CHECK(id = 1), value TEXT NOT NULL)"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "INSERT INTO demo_generation VALUES (1, ?)", generation); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDemoNeedsPreparedDataset(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	deps := Deps{Config: config.Config{PublicURL: demoOrigin}, Store: f.store, Site: nativeSite}
	if _, err := New(deps); err == nil {
		t.Fatal("demo started without a prepared generation")
	}
	demoDataset(t, strings.ToUpper(generationBefore))(&deps)
	if _, err := New(deps); err == nil {
		t.Fatal("demo accepted an invalid generation")
	}

	ordinary := fixture(t, nativeSite, func(d *Deps) { d.Config.PublicURL = "https://register.backbar.run" })
	page := ordinary.get("/report-damage/"+demoTrolley, alex)
	expect(t, page, 200, `name="details"`)
	for _, text := range []string{"demo_generation", "Everyone can see what you enter."} {
		if strings.Contains(page.Body.String(), text) {
			t.Errorf("ordinary form contains %q", text)
		}
	}
}

func demoForm(path string, fields url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, demoOrigin+path, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", demoOrigin)
	return r
}

func TestDemoGuardsEveryChangingRoute(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	f := fixture(t, nativeSite, demoDataset(t, generationAfter))
	const draft = "Discard this old draft."
	stale := url.Values{"demo_generation": {generationBefore}, "details": {draft}}
	writes := 0
	for _, route := range f.handler.(*router.Router).Routes() {
		switch route.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			continue
		}
		writes++
		t.Run(route.Pattern, func(t *testing.T) {
			path := strings.ReplaceAll(route.Path, "{id}", demoTrolley)
			path = strings.ReplaceAll(path, "{fault}", "old-report")
			who := testkit.Identity{Email: taylor.Email, Roles: []string{route.Level.RoleName()}}
			refused := f.request(demoForm(path, stale), who)
			expect(t, refused, 409, "The club demo has restarted", "Find equipment")
			if strings.Contains(refused.Body.String(), draft) || strings.Contains(refused.Body.String(), demoTrolley) {
				t.Fatal("reset response retained the old draft or equipment number")
			}
		})
	}
	if writes != 14 {
		t.Fatalf("review the new set of %d changing routes", writes)
	}

	path := "/report-damage/" + demoTrolley
	wrongOrigin := demoForm(path, stale)
	wrongOrigin.Header.Set("Origin", origin)
	expect(t, f.request(wrongOrigin, alex), 403)
	expect(t, f.request(demoForm("/admin/categories", stale), alex), 403)

	for _, fields := range [][]string{nil, {generationBefore}, {generationAfter, generationAfter}} {
		refused := f.request(demoForm(path+"?demo_generation="+generationAfter, url.Values{"demo_generation": fields, "details": {draft}}), alex)
		expect(t, refused, 409, `href="/assets"`)
	}
}

func TestDemoDamagePhotoAcrossReset(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	path := "/report-damage/" + demoTrolley
	open := func(f *webFixture, path, generation string) string {
		t.Helper()
		page := f.get(path, alex)
		expect(t, page, 200, "Launching trolley 3")
		field := regexp.MustCompile(`name="demo_generation" value="([a-f0-9]{32})"`).FindStringSubmatch(page.Body.String())
		if len(field) != 2 || field[1] != generation {
			t.Fatal("damage form is missing its dataset generation")
		}
		return field[1]
	}
	first := fixture(t, nativeSite, demoDataset(t, generationBefore))
	second := fixture(t, nativeSite, demoDataset(t, generationAfter))
	held := open(first, path, generationBefore)
	current := open(second, path, generationAfter)

	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	const staleDraft = "The old wheel is loose."
	const filteredDraft = "The old wheel is shit."
	const freshDraft = "The new wheel is cracked."
	for _, tc := range []struct {
		name, generation, draft string
		htmx, extraFile         bool
	}{
		{name: "stale photo", generation: held, draft: staleDraft},
		{name: "word filter refusal", generation: held, draft: filteredDraft, htmx: true},
		{name: "text and file marker", generation: current, draft: staleDraft, extraFile: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := demoPhotoForm(t, path, tc.generation, tc.draft, photo.Bytes(), tc.extraFile)
			if tc.htmx {
				r.Header.Set("HX-Request", "true")
			}
			refused := second.request(r, alex)
			expect(t, refused, 409, `href="/assets"`, "Your change was not saved.")
			for _, text := range []string{tc.draft, current, wordfilter.Message, `name="details"`} {
				if strings.Contains(refused.Body.String(), text) {
					t.Errorf("reset response contains %q", text)
				}
			}
			if refused.Header().Get("Cache-Control") != "private, no-store" {
				t.Error("reset response can be cached")
			}
			if tc.htmx {
				recovery := refused.Header().Get("HX-Redirect")
				if recovery != "/assets?visit=ended" {
					t.Fatalf("HX-Redirect = %q", recovery)
				}
				expect(t, second.get(recovery, alex), 200, "Your change was not saved.", `href="/assets"`)
			}
		})
	}

	db, err := sqlitex.Open(second.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	count := func(want int) {
		t.Helper()
		var reports, photos int
		err := db.QueryRowContext(t.Context(), "SELECT count(*), count(photo) FROM faults").Scan(&reports, &photos)
		if err != nil || reports != want || photos != 0 {
			t.Fatalf("got %d reports and %d photos, want %d reports and no photos: %v", reports, photos, want, err)
		}
	}
	count(0)
	upload := demoPhotoForm(t, path, current, freshDraft, photo.Bytes(), false)
	upload.Header.Set("HX-Request", "true")
	expect(t, second.request(upload, alex), 422, "Send the form again without an attachment.")
	count(0)

	fresh := func() *http.Request {
		return demoForm(path, url.Values{"demo_generation": {current}, "details": {freshDraft}})
	}
	saved := second.request(fresh(), alex)
	expect(t, saved, 303)
	receipt := saved.Header().Get("Location")
	expect(t, second.get(receipt, alex), 200, freshDraft)
	expect(t, second.get(receipt+"/photo", alex), 404)
	expect(t, second.request(fresh(), alex), 422, `href="`+receipt+`"`, current)
	count(1)

	if _, err := db.ExecContext(t.Context(), "UPDATE demo_generation SET value = ? WHERE id = 1", generationBefore); err != nil {
		t.Fatal(err)
	}
	expect(t, second.request(fresh(), alex), 409, "The club demo has restarted")
	count(1)
}

func demoPhotoForm(t *testing.T, path, generation, details string, photo []byte, extraFile bool) *http.Request {
	t.Helper()
	return demoUploadForm(t, path, url.Values{"details": {details}, "demo_generation": {generation}}, photo, extraFile)
}

func demoUploadForm(t *testing.T, path string, fields url.Values, photo []byte, extraFile bool) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for key, values := range fields {
		for _, value := range values {
			if err := w.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	part, err := w.CreateFormFile("photo", "wheel.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(photo); err != nil {
		t.Fatal(err)
	}
	if extraFile {
		if _, err := w.CreateFormFile("demo_generation", "extra.txt"); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, demoOrigin+path, &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("Origin", demoOrigin)
	return r
}
