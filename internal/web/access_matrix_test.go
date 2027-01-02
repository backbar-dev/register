package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/register/internal/config"
)

const matrixPath = "../../design-docs/access-matrix.md"

var nextAssetCode atomic.Int32

func matrixGet(path string) func() *http.Request {
	return func() *http.Request { return httptest.NewRequest(http.MethodGet, origin+path, nil) }
}

func matrixRecord(prefix, suffix string) func(string) *http.Request {
	return func(key string) *http.Request { return matrixGet(prefix + key + suffix)() }
}

func matrixChange(prefix, suffix string, fields func(string) url.Values) func(string) *http.Request {
	return func(key string) *http.Request { return form(prefix+key+suffix, fields(key)) }
}

func matrixRegistration(marker string) url.Values {
	return url.Values{"code": {"SBSC-MAT-" + strconv.Itoa(int(1000+nextAssetCode.Add(1)))}, "name": {marker},
		"category": {"dinghy"}, "location": {"shed"}, "condition": {"Good"}}
}

func matrixRecordLoan(address, marker string) *http.Request {
	zone, _ := config.Zone("Australia/Melbourne")
	due := time.Now().In(zone).Add(72 * time.Hour)
	return form("/admin/loans/SBSC-DGY-001/record", url.Values{"loan_revision": {"0"}, "borrower": {address}, "due_date": {due.Format(time.DateOnly)},
		"due_time": {due.Format("15:04")}, "notes": {marker}})
}

func matrixInspection(marker string) url.Values {
	return url.Values{"kind": {"Inspection"}, "condition": {"Good"}, "details": {marker}, "work_date": {"2026-09-03"}, "work_time": {"10:00"}}
}

func matrixRepair(parent, marker string) *http.Request {
	fields := matrixInspection(marker)
	fields.Del("kind")
	return form("/admin/maintenance/SBSC-DGY-001/repair/"+parent, fields)
}

// matrixActions bind each documented rule to the real request it describes.
// TestRegisterMatrixRows checks this inventory. TestRegisterFileAccessMatrix
// runs every binding through Circuit against the app's database.
var matrixActions = map[string]testkit.Action{
	"admin.loans":         testkit.List("loans", matrixGet("/admin")),
	"admin.damage":        testkit.List("faults", matrixGet("/admin")),
	"asset.list":          testkit.List("assets", matrixGet("/assets")),
	"asset.read":          testkit.OnRecord("assets", matrixRecord("/assets/", "")),
	"asset.register":      testkit.Create("assets", func(marker string) *http.Request { return form("/admin/assets/register", matrixRegistration(marker)) }),
	"asset.retire":        testkit.OnRecord("assets", matrixChange("/admin/assets/", "/retire", func(string) url.Values { return nil })),
	"asset.label":         testkit.OnRecord("assets", matrixRecord("/admin/assets/", "/label")),
	"asset.qr":            testkit.OnRecord("assets", matrixRecord("/admin/assets/", "/qr")),
	"asset.photo":         testkit.OnRecord("assets", matrixRecord("/assets/", "/photo")),
	"asset.register-form": testkit.List("assets", matrixGet("/admin/assets/register")),
	"loan.create-form":    testkit.OnRecord("assets", matrixRecord("/admin/loans/", "/record")),
	"loan.list":           testkit.List("loans", matrixGet("/loans")),
	"loan.read":           testkit.OnRecord("loans", matrixRecord("/loans/", "")),
	"loan.create":         testkit.CreateOnBehalf("loans", matrixRecordLoan),
	"loan.edit":           testkit.OnRecord("loans", matrixChange("/admin/loans/", "/change", func(string) url.Values { return url.Values{"action": {"return"}} })),
	"loan.overdue":        testkit.List("loans", matrixGet("/admin/loans/overdue")),
	"fault.create-form":   testkit.OnRecord("assets", matrixRecord("/report-damage/", "")),
	"fault.create": testkit.Create("faults", func(marker string) *http.Request {
		return form("/report-damage/SBSC-DGY-001", url.Values{"details": {marker}})
	}),
	"fault.read":      testkit.OnRecord("faults", matrixRecord("/faults/", "")),
	"fault.photo":     testkit.OnRecord("faults", matrixRecord("/faults/", "/photo")),
	"fault.repairs":   testkit.List("fault_repairs", matrixGet("/assets/SBSC-DGY-001")),
	"fault.list":      testkit.List("faults", matrixGet("/faults")),
	"fault.repair":    testkit.CreateUnder("fault_repairs", matrixRepair).In("open"),
	"category.list":   testkit.List("categories", matrixGet("/categories")),
	"category.manage": testkit.List("categories", matrixGet("/admin/categories")),
	"category.create": testkit.Create("categories", func(marker string) *http.Request { return form("/admin/categories", url.Values{"name": {marker}}) }),
	"category.edit":   testkit.OnRecord("categories", matrixChange("/admin/categories/", "", func(key string) url.Values { return url.Values{"name": {"Category " + key}} })),
	"location.list":   testkit.List("locations", matrixGet("/locations")),
	"location.manage": testkit.List("locations", matrixGet("/admin/locations")),
	"location.create": testkit.Create("locations", func(marker string) *http.Request { return form("/admin/locations", url.Values{"name": {marker}}) }),
	"location.edit":   testkit.OnRecord("locations", matrixChange("/admin/locations/", "", func(key string) url.Values { return url.Values{"name": {"Location " + key}} })),
	"inspection.create": testkit.Create("inspections", func(marker string) *http.Request {
		return form("/admin/maintenance/SBSC-DGY-001/record", matrixInspection(marker))
	}),
	"inspection.create-form": testkit.OnRecord("assets", matrixRecord("/admin/maintenance/", "/record")),
	"inspection.edit":        testkit.OnRecord("inspections", matrixChange("/admin/inspections/", "", func(string) url.Values { return matrixInspection("An inspection was corrected.") })),
	"inspection.edit-form":   testkit.OnRecord("inspections", matrixRecord("/admin/inspections/", "")),
	"inspection.list":        testkit.OnRecord("assets", matrixRecord("/admin/maintenance/", "")),
	"reservation.list":       testkit.List("reservations", matrixGet("/reservations")),
	"reservation.create": testkit.Create("reservations", func(marker string) *http.Request {
		return form("/reservations", url.Values{"dinghy": {"SBSC-DGY-001"}, "day": {"2027-01-09"}, "session": {"Morning"}})
	}),
	"reservation.cancel": testkit.OnRecord("reservations", matrixChange("/reservations/", "/cancel", func(string) url.Values { return nil })),
}

func TestRegisterMatrixRows(t *testing.T) {
	matrix, err := testkit.LoadMatrix(matrixPath)
	if err != nil {
		t.Fatal(err)
	}
	testkit.Reconcile(t, matrix, matrixActions)
}
