package web

import (
	"bytes"
	"html"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/router"
	"github.com/backbar-dev/circuit/testkit"
)

func TestDemoMultipartRequiresGenerationInBody(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	f := fixture(t, nativeSite, demoDataset(t, generationAfter))
	const details = "The trolley wheel is loose."
	path := "/report-damage/" + demoTrolley + "?demo_generation=" + generationAfter
	submit := func(withGeneration bool) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		if err := form.WriteField("details", details); err != nil {
			t.Fatal(err)
		}
		if withGeneration {
			if err := form.WriteField("demo_generation", generationAfter); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, demoOrigin+path, &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("Origin", demoOrigin)
		return f.request(r, alex)
	}

	expect(t, submit(false), http.StatusConflict, "The club demo has restarted")
	saved := submit(true)
	expect(t, saved, http.StatusSeeOther)
	expect(t, f.get(saved.Header().Get("Location"), alex), http.StatusOK, details)
}

func TestDemoRejectsStaleDamageFormBeforeUploadRefusal(t *testing.T) {
	t.Setenv("WORD_FILTER", "on")
	f := fixture(t, nativeSite, demoDataset(t, generationAfter))
	path := "/report-damage/" + demoTrolley
	const details = "The trolley wheel is loose."
	invalidPhoto := []byte("<svg/>")

	stale := demoPhotoForm(t, path, generationBefore, details, invalidPhoto, false)
	expect(t, f.request(stale, alex), http.StatusConflict, `href="/assets"`, "Your change was not saved.")

	current := demoPhotoForm(t, path, generationAfter, details, invalidPhoto, false)
	expect(t, f.request(current, alex), http.StatusUnprocessableEntity, "Send the form again without an attachment.")

	expect(t, f.get("/faults?equipment="+demoTrolley, taylor), http.StatusOK, "No damage reports are visible for this item.")
}

func TestDemoGenerationInEveryWriteForm(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	now := time.Date(2027, 1, 12, 2, 0, 0, 0, time.UTC)
	f := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Store.WithClock(func() time.Time { return now })
	})

	formPattern := regexp.MustCompile(`(?s)<form\b([^>]*)>(.*?)</form>`)
	postMethod := regexp.MustCompile(`\smethod="post"(?:\s|$)`)
	actionAttr := regexp.MustCompile(`\saction="([^"]+)"`)
	generationInput := regexp.MustCompile(`<input\b[^>]*\sname="demo_generation"[^>]*>`)
	posts := http.NewServeMux()
	routes := f.handler.(*router.Router).Routes()
	for _, route := range routes {
		if route.Method == http.MethodPost {
			posts.HandleFunc("POST "+route.Path, func(http.ResponseWriter, *http.Request) {})
		}
	}
	covered := map[string]bool{}
	checkPage := func(path string, who testkit.Identity, wantActions ...string) *httptest.ResponseRecorder {
		t.Helper()
		page := f.get(path, who)
		expect(t, page, http.StatusOK)
		counts := map[string]int{}
		for _, form := range formPattern.FindAllStringSubmatch(page.Body.String(), -1) {
			if !postMethod.MatchString(form[1]) {
				continue
			}
			attr := actionAttr.FindStringSubmatch(form[1])
			if len(attr) != 2 {
				t.Errorf("%s has a POST form without an action", path)
				continue
			}
			action := html.UnescapeString(attr[1])
			if action == demoOrigin+"/_backbar/sign-out" {
				continue
			}
			_, pattern := posts.Handler(httptest.NewRequest(http.MethodPost, action, nil))
			if pattern == "" {
				t.Errorf("%s has a POST form for an unregistered action %q", path, action)
			}
			covered[pattern] = true
			counts[action]++
			inputs := generationInput.FindAllString(form[2], -1)
			if len(inputs) != 1 || !strings.Contains(inputs[0], ` type="hidden"`) || !strings.Contains(inputs[0], ` value="`+generationAfter+`"`) {
				t.Errorf("%s POST form for %q has generation fields %v, want one hidden field with the active generation", path, action, inputs)
			}
		}
		for _, action := range wantActions {
			if counts[action] == 0 {
				t.Errorf("%s is missing POST form for %q", path, action)
			}
			counts[action]--
		}
		return page
	}
	save := func(path string, fields url.Values, who testkit.Identity) string {
		t.Helper()
		fields.Set("demo_generation", generationAfter)
		result := f.request(demoForm(path, fields), who)
		expect(t, result, http.StatusSeeOther)
		return result.Header().Get("Location")
	}

	damage := "/report-damage/" + demoTrolley
	checkPage(damage, alex, damage)
	checkPage(assetPath(demoTrolley), taylor, damage, adminAssetPath(demoTrolley)+"/retire")
	checkPage("/admin/assets/register", taylor, "/admin/assets/register")
	checkPage("/admin/categories", taylor, "/admin/categories", "/admin/categories/dinghy")
	checkPage("/admin/locations", taylor, "/admin/locations", "/admin/locations/shed")

	sailing := url.Values{"dinghy": {"SBSC-DGY-011"}, "day": {"2027-01-16"}, "session": {"Morning"}}
	checkPage("/reservations?"+sailing.Encode(), alex, "/reservations")
	checkPage(save("/reservations", sailing, alex), alex)

	recordLoan := "/admin/loans/" + seedAssetID + "/record"
	loanPage := checkPage(recordLoan, taylor, recordLoan)
	loanFields := f.loanForm(alex.Email, now.AddDate(0, 0, 1))
	loanFields.Set("loan_revision", checkoutRevision(t, loanPage))
	loanLocation := save(recordLoan, loanFields, taylor)
	loanID := strings.TrimPrefix(loanLocation, "/loans/")
	changeLoan := "/admin/loans/" + loanID + "/change"
	checkPage(loanLocation, taylor, changeLoan, changeLoan, historyPath(seedAssetID)+"/record?loan="+loanID)

	recordWork := historyPath(demoTrolley) + "/record"
	faultLocation := save(damage, url.Values{"details": {"Loose trolley wheel"}}, alex)
	checkPage(faultLocation, taylor, historyPath(demoTrolley)+"/repair/"+strings.TrimPrefix(faultLocation, "/faults/"))
	checkPage(recordWork, taylor, recordWork)
	workTime := now.Add(-time.Hour).In(f.zone)
	save(recordWork, url.Values{
		"kind": {"Inspection"}, "condition": {"Good"}, "details": {"Trolley checked"},
		"work_date": {workTime.Format(time.DateOnly)}, "work_time": {workTime.Format("15:04")},
	}, taylor)
	history := f.get(historyPath(demoTrolley), taylor)
	expect(t, history, http.StatusOK)
	editWork := regexp.MustCompile(`href="(/admin/inspections/[^"]+)"`).FindStringSubmatch(history.Body.String())
	if len(editWork) != 2 {
		t.Fatal("maintenance history has no inspection correction link")
	}
	checkPage(editWork[1], taylor, editWork[1])

	for _, route := range routes {
		if route.Method == http.MethodPost && !covered["POST "+route.Path] {
			t.Errorf("no rendered POST form checked for %s", route.Path)
		}
	}
}
