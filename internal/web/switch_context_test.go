package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/testkit"
)

func TestClubSwitchContextPages(t *testing.T) {
	t.Setenv(frame.EnvAncestor, "")
	t.Setenv(frame.EnvBuiltURL, "")
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, "https://demo.example.com/demo/switch?rd=https%3A%2F%2Fregister.example.org%2Fassets")
	cfg, err := frame.FromEnv(origin, "register")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	demo := fixture(t, nativeSite, demoDataset(t, generationAfter), func(d *Deps) {
		d.Frame = cfg
		d.Store.WithClock(func() time.Time { return now })
	})

	registered := demo.request(demoForm("/admin/assets/register", url.Values{
		"code": {"SBSC-DGY-115"}, "name": {"Spare trainer"}, "category": {"dinghy"},
		"location": {"shed"}, "condition": {"Good"}, "demo_generation": {generationAfter},
	}), taylor)
	expect(t, registered, 303)
	assetURL := registered.Header().Get("Location")
	assetID := strings.TrimPrefix(assetURL, "/assets/")
	if !recordReference.MatchString(assetID) {
		t.Fatalf("unexpected registered asset key %q", assetID)
	}

	report := demo.request(demoForm("/report-damage/"+demoTrolley, url.Values{
		"demo_generation": {generationAfter}, "details": {"The wheel needs attention."},
	}), alex)
	expect(t, report, 303)
	reportPath := report.Header().Get("Location")
	reportID := strings.TrimPrefix(reportPath, "/faults/")
	if reportID == "" || reportPath == reportID {
		t.Fatalf("damage report returned unexpected path %q", reportPath)
	}
	for i := 1; i <= 25; i++ {
		now = now.Add(time.Second)
		newer := demo.request(demoForm("/report-damage/"+demoTrolley, url.Values{
			"demo_generation": {generationAfter}, "details": {fmt.Sprintf("Newer return context report %d.", i)},
		}), alex)
		expect(t, newer, 303)
	}
	expect(t, demo.get("/faults?page=2", alex), 200, "The wheel needs attention.")

	for _, path := range []string{
		"/admin/loans/" + seedAssetID + "/record",
		historyPath(demoTrolley) + "/record",
	} {
		page := demo.get(path, taylor)
		expect(t, page, 200)
		if strings.Contains(page.Body.String(), `class="demo-switch"`) {
			t.Errorf("editing page %s offers a role switch", path)
		}
	}

	loanFields := demo.loanForm(alex.Email, time.Now().Add(24*time.Hour))
	loanFields.Set("demo_generation", generationAfter)
	loan := demo.request(demoForm("/admin/loans/"+seedAssetID+"/record", loanFields), taylor)
	expect(t, loan, 303)
	loanPath := loan.Header().Get("Location")
	loanID := strings.TrimPrefix(loanPath, "/loans/")
	if loanID == "" || loanPath == loanID {
		t.Fatalf("loan returned unexpected path %q", loanPath)
	}

	for _, tc := range []struct {
		path, kind, id, role string
		who                  testkit.Identity
	}{
		{reportPath, "fault", reportID, "Member", alex},
		{reportPath, "fault", reportID, "Administrator", taylor},
		{loanPath, "loan", loanID, "Member", alex},
		{loanPath, "loan", loanID, "Administrator", taylor},
		{historyPath(demoTrolley), "asset", demoTrolley, "Administrator", taylor},
		{historyPath(assetID), "asset", assetID, "Administrator", taylor},
		{"/faults", "fault-list", "", "Member", alex},
		{"/loans", "loan-list", "", "Member", alex},
		{"/admin/loans/overdue", "loan-list", "", "Administrator", taylor},
	} {
		page := demo.get(tc.path, tc.who)
		attrs := `data-visit="` + generationAfter + `" data-account="` + tc.role + `" data-switch-kind="` + tc.kind + `"`
		if tc.id != "" {
			attrs += ` data-switch-id="` + tc.id + `"`
		}
		expect(t, page, 200, `class="demo-switch"`, `Signed in as <strong>`+tc.role+`</strong>`, attrs)
		if strings.Contains(page.Body.String(), `data-switch-url=`) {
			t.Errorf("%s stores a return URL", tc.path)
		}
	}

	for _, tc := range []struct {
		list, id, target string
		who              testkit.Identity
	}{
		{"/faults", reportID, reportPath, alex},
		{"/faults", reportID, reportPath, taylor},
		{"/loans", loanID, loanPath, alex},
		{"/loans", loanID, loanPath, taylor},
	} {
		query := url.Values{"returning": {tc.id}, "visit": {generationAfter}}
		result := demo.get(tc.list+"?"+query.Encode(), tc.who)
		expect(t, result, 303)
		if got := result.Header().Get("Location"); got != tc.target {
			t.Errorf("return hint sent %s to %q, want %q", tc.list, got, tc.target)
		}
	}

	for _, tc := range []struct {
		list, id, visit string
		who             testkit.Identity
	}{
		{"/faults", reportID, generationAfter, jamie},
		{"/loans", loanID, generationAfter, jamie},
		{"/faults", reportID, generationBefore, alex},
		{"/faults", "../../admin", generationAfter, alex},
	} {
		query := url.Values{"returning": {tc.id}, "visit": {tc.visit}}
		result := demo.get(tc.list+"?"+query.Encode(), tc.who)
		expect(t, result, 200)
		if result.Header().Get("Location") != "" || strings.Contains(result.Body.String(), "The wheel needs attention.") {
			t.Errorf("unavailable or stale return hint exposed a record on %s", tc.list)
		}
	}
}
