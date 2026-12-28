package web

import (
	"bytes"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/circuit/wordfilter"
	"github.com/backbar-dev/register/internal/config"
	"github.com/backbar-dev/register/internal/store"
)

func TestDamageRetry(t *testing.T) {
	s, err := New(Deps{Config: config.Config{PublicURL: "https://example.com"}, Log: slog.Default(), Site: Site{Title: "Equipment Log", Organisation: "South Bay", ContactEmail: "help@example.com", DataClass: "none", Pack: "drydock", Native: true}})
	if err != nil {
		t.Fatal(err)
	}
	a := store.Asset{ID: "SBSC-TRL-003"}
	for _, kind := range []string{"plain", "plain with photo", "inline"} {
		t.Run(kind, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/report-damage/"+a.ID, strings.NewReader("details=Loose+wheel"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if kind != "plain" {
				r.MultipartForm = &multipart.Form{File: map[string][]*multipart.FileHeader{"photo": {{Filename: "wheel.png"}}}}
			}
			if kind == "inline" {
				r.Header.Set("HX-Request", "true")
			}
			w := httptest.NewRecorder()
			s.damageError(w, r, a, store.Sentence("Check the report."))
			body := w.Body.String()
			if w.Code != 422 || !strings.Contains(body, "Check the report.") || !strings.Contains(body, `role="alert"`) {
				t.Fatal("missing validation message")
			}
			if strings.Contains(body, "photo was not kept") != (kind == "plain with photo") {
				t.Fatal("wrong attachment guidance")
			}
			if kind == "plain with photo" {
				expect(t, w, 422, `name="photo_again"`, `name="omit_photo"`)
			}
			if kind == "inline" {
				if strings.Contains(body, "<form") {
					t.Fatal("replaced file picker")
				}
			} else if !strings.Contains(body, "Loose wheel") {
				t.Fatal("lost description")
			}
			w = httptest.NewRecorder()
			damageReceipt(w, r, "saved", "")
			if kind == "inline" {
				if w.Code != 204 || w.Header().Get("HX-Redirect") != "/faults/saved" {
					t.Fatal("missing inline receipt")
				}
			} else if w.Code != 303 || w.Header().Get("Location") != "/faults/saved" {
				t.Fatal("missing plain receipt")
			}
		})
	}
}

func TestChecklistDamageReturn(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.ClubVisit = true
	f := fixture(t, site)
	const path = "/report-damage/SBSC-RAD-001"
	const marker = `name="via" value="kit"`
	expect(t, f.get(path+"?via=kit", taylor), 200, marker)
	expect(t, f.get(path+"?q=radio&via=kit", alex), 200, marker, `href="/assets/SBSC-RAD-001?q=radio&amp;via=kit"`)
	fields := url.Values{"via": {"kit"}, "details": {" "}}
	expect(t, f.post(path, fields, alex), 422, marker, `aria-invalid="true" aria-describedby="details-error"`, `href="/assets/SBSC-RAD-001?via=kit"`)
	fields.Set("details", "The radio has a cracked battery cover")
	saved := f.post(path, fields, alex)
	expect(t, saved, 303)
	receipt := saved.Header().Get("Location")
	if !strings.HasPrefix(receipt, "/faults/") || !strings.HasSuffix(receipt, "?via=kit") {
		t.Fatalf("missing checklist return in %q", receipt)
	}
	confirmation := f.get(receipt, alex)
	expect(t, confirmation, 200, "Back to the gear checklist", `href="/assets/SBSC-RAD-001?via=kit"`, `?via=kit#alternatives-heading`)
	if strings.Contains(confirmation.Body.String(), "Current condition") {
		t.Error("the report is not a fresh assessment of condition")
	}
	expect(t, f.get("/assets/SBSC-RAD-001?via=kit", alex), 200, `id="alternatives-heading"`, `href="/assets/SBSC-RAD-002?via=kit`)
	expect(t, f.post(path, fields, alex), 422, marker, `href="`+receipt+`"`)
	for _, page := range []*httptest.ResponseRecorder{
		f.get(path+"?via=other", alex),
		f.get(path+"?via=other", taylor),
		fixture(t, nativeSite).get(path+"?via=kit", alex),
	} {
		expect(t, page, 200)
		if strings.Contains(page.Body.String(), marker) {
			t.Error("unexpected checklist origin outside a member's checklist visit")
		}
	}
}

func TestDamageReportAfterLostReply(t *testing.T) {
	testkit.SkipInMutationRun(t)
	file := filepath.Join(t.TempDir(), "app.db")
	first, second := fixtureAt(t, nativeSite, file), fixtureAt(t, nativeSite, file)
	path := "/report-damage/" + seedAssetID
	fields := url.Values{"details": {"Loose front wheel"}}
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for _, f := range []*webFixture{first, second} {
		go func() {
			<-start
			responses <- f.post(path, fields, alex)
		}()
	}
	close(start)
	saved, match := <-responses, <-responses
	if saved.Code != 303 {
		saved, match = match, saved
	}
	expect(t, saved, 303)
	receipt := saved.Header().Get("Location")
	expect(t, match, 422, `href="`+receipt+`"`, `name="repeat_of"`, "Loose front wheel")

	// A second member can see the same fault and send their own report.
	expect(t, second.post(path, fields, jamie), 303)
	fields.Set("repeat_of", strings.TrimPrefix(receipt, "/faults/"))
	again := first.post(path, fields, alex)
	expect(t, again, 303)
	next := again.Header().Get("Location")
	if next == receipt {
		t.Fatal("an intentional second incident needs its own receipt")
	}
	expect(t, second.post(path, fields, alex), 422, `href="`+next+`"`)
}

func TestDamagePhotoClearedByFullPage(t *testing.T) {
	testkit.SkipInMutationRun(t)
	f := fixture(t, nativeSite)
	path := "/report-damage/" + seedAssetID
	fields := url.Values{"details": {"Loose wheel"}, "photo_again": {"1"}}
	expect(t, f.post(path, fields, alex), 422, "Choose your photo again", `name="photo_again"`)
	fields.Set("omit_photo", "1")
	expect(t, f.post(path, fields, alex), 303)
}

func TestDamageReportWordFilterRetry(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	const draft = "shit <sample>"
	const corrected = "Loose front wheel"
	path := "/report-damage/" + seedAssetID

	for _, mode := range []string{"plain", "htmx"} {
		t.Run(mode, func(t *testing.T) {
			f := fixture(t, nativeSite)
			post := func(request *http.Request) *httptest.ResponseRecorder {
				if mode == "htmx" {
					request.Header.Set("HX-Request", "true")
				}
				return f.request(request, alex)
			}

			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			if err := writer.WriteField("details", draft); err != nil {
				t.Fatal(err)
			}
			if _, err := writer.CreateFormFile("photo", "wheel.png"); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, origin+path, &body)
			request.Header.Set("Origin", origin)
			request.Header.Set("Content-Type", writer.FormDataContentType())

			refused := post(request)
			expect(t, refused, 422, wordfilter.Message, `role="alert"`)
			if got := refused.Header().Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("Cache-Control = %q, want private, no-store", got)
			}
			if strings.Contains(refused.Body.String(), draft) {
				t.Error("refusal contains raw draft markup")
			}
			switch mode {
			case "plain":
				expect(t, refused, 422, `<form`, `name="details"`, "shit &lt;sample&gt;", `name="photo_again"`, `name="omit_photo"`)
			case "htmx":
				want := `<p class="register-error" role="alert">` + wordfilter.Message + `</p>`
				if got := refused.Body.String(); got != want {
					t.Errorf("htmx refusal = %q, want %q", got, want)
				}
			}
			expect(t, f.get("/faults", taylor), 200, "There are no damage reports to show.")

			retry := post(form(path, url.Values{"details": {corrected}, "photo_again": {"1"}, "omit_photo": {"1"}}))
			if mode == "htmx" {
				expect(t, retry, 204)
				expect(t, f.get(retry.Header().Get("HX-Redirect"), alex), 200, corrected)
			} else {
				expect(t, retry, 303)
				expect(t, f.get(retry.Header().Get("Location"), alex), 200, corrected)
			}
		})
	}
}

func TestDamageReportWordFilterChecksAsset(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	f := fixture(t, nativeSite)
	const draft = "shit <sample>"
	refused := f.post("/report-damage/absent", url.Values{"details": {draft}}, alex)
	expect(t, refused, 404)
	for _, text := range []string{wordfilter.Message, "shit &lt;sample&gt;", draft} {
		if strings.Contains(refused.Body.String(), text) {
			t.Errorf("missing asset response contains %q", text)
		}
	}
}

func TestDamageReportWordFilterOtherRoute(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	f := fixture(t, nativeSite)
	request := form("/admin/categories", url.Values{"name": {"shit <sample>"}})
	request.Header.Set("HX-Request", "true")
	refused := f.request(request, taylor)
	expect(t, refused, 422, wordfilter.Message)
	if got := refused.Header().Get("HX-Reswap"); got != "none" {
		t.Errorf("HX-Reswap = %q, want none", got)
	}
	if strings.Contains(refused.Body.String(), "sample") {
		t.Error("unrelated refusal contains submitted text")
	}
}
