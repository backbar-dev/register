//go:build kittest

package web

import (
	"bytes"
	"database/sql"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
	app "github.com/backbar-dev/register"
	"github.com/backbar-dev/register/internal/store"
)

func TestRegisterFileAccessMatrix(t *testing.T) {
	f := fixture(t, nativeSite)
	var reservationID, matrixRepairID string
	f.store.WithReservationIDForTest(func() string { return reservationID })
	f.store.WithRepairIDForTest(func() string { return matrixRepairID })
	demoDeps := Deps{Store: f.store, Site: nativeSite}
	demoDeps.Config.Zone = f.zone
	demoDeps.Site.Name = "register"
	demoDataset(t, generationAfter)(&demoDeps)
	prepared, err := f.store.ForDemo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	prepared.WithClock(func() time.Time { return time.Date(2027, 1, 12, 9, 0, 0, 0, f.zone) })
	demoDeps.Store = prepared
	demoServer, err := New(demoDeps)
	if err != nil {
		t.Fatal(err)
	}
	demoHandler := demoServer.Handler()
	matrixHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/reservations" || strings.HasPrefix(r.URL.Path, "/reservations/") {
			demoHandler.ServeHTTP(w, r)
			return
		}
		f.handler.ServeHTTP(w, r)
	})
	m, err := app.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	db := f.store.MatrixDB()
	inTx := func(fn func(*sql.Tx) error) error {
		tx, err := db.BeginTx(t.Context(), nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := fn(tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	// Exercise each action on a different offered slot. The seed callback
	// runs inside a write transaction and must not open a second connection.
	var slots []store.Slot
	for _, day := range []string{"2027-01-16", "2027-01-17", "2027-01-23", "2027-01-24"} {
		for _, boat := range []string{"002", "003", "004", "005", "011", "012", "013", "014"} {
			for _, session := range []string{"Morning", "Afternoon"} {
				slots = append(slots, store.Slot{Boat: "SBSC-DGY-" + boat, Day: day, Session: session})
			}
		}
	}
	nextReservationSlot := func() store.Slot {
		if len(slots) == 0 {
			t.Fatal("matrix reservation fixture exhausted the offered sessions")
		}
		slot := slots[0]
		slots = slots[1:]
		return slot
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	seedAsset := func(tx *sql.Tx, key, marker string) error {
		_, err := tx.Exec(`INSERT INTO assets(id,code,name,category_id,location_id,condition,notes,photo) VALUES(?,?,?,'dinghy','shed','Good','',?)`, key, "MATRIX-"+key, marker, photo.Bytes())
		return err
	}
	o := testkit.Options{Manifest: m, Handler: matrixHandler, DB: db, Origin: origin, Signer: f.signer}
	o.Seed = func(t *testing.T, table string, who testkit.Identity, marker string) string {
		key := store.NewIDForTest()
		err := inTx(func(tx *sql.Tx) error {
			switch table {
			case "assets":
				return seedAsset(tx, key, marker)
			case "categories":
				_, err := tx.Exec("INSERT INTO categories(id,name) VALUES(?,?)", key, marker)
				return err
			case "locations":
				_, err := tx.Exec("INSERT INTO locations(id,name) VALUES(?,?)", key, marker)
				return err
			case "loans":
				// The loan list shows each loan's equipment, due date and a
				// link to /loans/<key>, but not its notes. The marker is the
				// loan's key as well, so a loan listed for a reader who may
				// not see it is found in the list. Its equipment gets a
				// name of its own, since the catalogue is public.
				key = marker
				asset := store.NewIDForTest()
				if err := seedAsset(tx, asset, "Loan equipment "+asset); err != nil {
					return err
				}
				_, err := tx.Exec(`INSERT INTO loans(id,asset_id,borrower,recorded_by,notes,created_at,due_at) VALUES(?,?,?,?,?,'2026-12-01T00:00:00Z','2026-12-02T00:00:00Z')`, key, asset, who.Email, "admin@example.org", marker)
				return err
			case "faults":
				// The equipment page links to the report without showing its text.
				key = marker
				_, err := tx.Exec(`INSERT INTO faults(id,asset_id,reporter,details,photo,created_at) VALUES(?,'SBSC-DGY-001',?,?,?,'2026-12-01T00:00:00Z')`, key, who.Email, marker, photo.Bytes())
				return err
			case "inspections":
				_, err := tx.Exec(`INSERT INTO inspections(id,asset_id,kind,condition,details,occurred_at) VALUES(?,'SBSC-DGY-001','Inspection','Good',?,'2026-12-01T00:00:00Z')`, key, marker)
				return err
			case "reservations":
				key = marker
				slot := nextReservationSlot()
				_, end, ok := slot.Times(f.zone)
				if !ok {
					return fmt.Errorf("invalid matrix reservation slot: %+v", slot)
				}
				_, err := tx.Exec(`INSERT INTO reservations(id,owner,asset_id,day,session,ends_at) VALUES(?,?,?,?,?,?)`, key, who.Email, slot.Boat, slot.Day, slot.Session, end.UTC().Format(time.RFC3339Nano))
				return err
			default:
				t.Fatalf("unhandled matrix table %s", table)
				return nil
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	o.SeedUnder = func(t *testing.T, table, parentKey string, who testkit.Identity, marker string) string {
		if table != "fault_repairs" {
			t.Fatalf("unhandled matrix child table %s", table)
		}
		key := marker
		err := inTx(func(tx *sql.Tx) error {
			var assetID string
			if err := tx.QueryRow("SELECT asset_id FROM faults WHERE id = ?", parentKey).Scan(&assetID); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO inspections(id,asset_id,kind,condition,details,occurred_at)
				VALUES(?,?,'Maintenance','Good',?,'2026-12-02T00:00:00Z')`, key, assetID, "Matrix maintenance "+marker); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT INTO fault_repairs(id,fault_id,recorded_at)
				VALUES(?,?,'2026-12-02T00:00:00Z')`, key, parentKey)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	// The matrix seeds a child under every parent. A report can have only
	// one repair, so this action needs an open report to start with.
	o.State = func(t *testing.T, table, key string, who testkit.Identity, state string) {
		if table != "faults" || state != "open" {
			t.Fatalf("unexpected matrix state %s.%s", table, state)
		}
		res, err := db.ExecContext(t.Context(), "DELETE FROM fault_repairs WHERE fault_id = ?", key)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			t.Fatalf("open report fixture: %d rows, %v", n, err)
		}
	}
	actions := make(map[string]testkit.Action, len(matrixActions))
	for key, action := range matrixActions {
		actions[key] = action
	}
	actions["fault.repair"] = testkit.CreateUnder("fault_repairs", func(parent, marker string) *http.Request {
		matrixRepairID = marker
		return matrixRepair(parent, marker)
	}).In("open")
	actions["reservation.list"] = testkit.List("reservations", func() *http.Request {
		return httptest.NewRequest(http.MethodGet, demoOrigin+"/reservations", nil)
	})
	actions["reservation.create"] = testkit.Create("reservations", func(marker string) *http.Request {
		reservationID = marker
		slot := nextReservationSlot()
		return matrixDemoForm("/reservations", url.Values{"dinghy": {slot.Boat}, "day": {slot.Day}, "session": {slot.Session}})
	})
	actions["reservation.cancel"] = testkit.OnRecord("reservations", func(key string) *http.Request {
		return matrixDemoForm("/reservations/"+key+"/cancel", nil)
	})
	// The registration form lists categories; it does not list existing assets.
	actions["asset.register-form"] = testkit.List("categories", matrixGet("/admin/assets/register"))
	// Request builders are pure. Seed enough independent equipment for each
	// successful loan and each signed negative probe before the runner starts.
	var loanAssets [64]string
	for i := range loanAssets {
		loanAssets[i] = store.NewIDForTest()
	}
	if err := inTx(func(tx *sql.Tx) error {
		for _, key := range loanAssets {
			if err := seedAsset(tx, key, "Loan fixture equipment"); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	loanIndex := 0
	actions["loan.create"] = testkit.CreateOnBehalf("loans", func(address, marker string) *http.Request {
		if loanIndex >= len(loanAssets) {
			t.Fatal("loan fixture pool exhausted")
		}
		asset := loanAssets[loanIndex]
		loanIndex++
		values := f.loanForm(address, time.Now().Add(72*time.Hour))
		values.Set("notes", marker)
		return form("/admin/loans/"+asset+"/record", values)
	})

	testkit.Run(t, matrixPath, o, actions)
}

func matrixDemoForm(path string, fields url.Values) *http.Request {
	values := make(url.Values, len(fields)+1)
	for key, valuesForKey := range fields {
		values[key] = append([]string(nil), valuesForKey...)
	}
	values.Set("demo_generation", generationAfter)
	return demoForm(path, values)
}
