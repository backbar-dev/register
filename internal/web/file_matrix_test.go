//go:build kittest

package web

import (
	"bytes"
	"database/sql"
	"image"
	"image/jpeg"
	"net/http"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
	app "github.com/backbar-dev/register"
	"github.com/backbar-dev/register/internal/store"
)

func TestRegisterFileAccessMatrix(t *testing.T) {
	f := fixture(t, nativeSite)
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
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	seedAsset := func(tx *sql.Tx, key, marker string) error {
		_, err := tx.Exec(`INSERT INTO assets(id,code,name,category_id,location_id,condition,notes,photo) VALUES(?,?,?,'dinghy','shed','Good','',?)`, key, "MATRIX-"+key, marker, photo.Bytes())
		return err
	}
	o := testkit.Options{Manifest: m, Handler: f.handler, DB: db, Origin: origin, Signer: f.signer}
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
				_, err := tx.Exec(`INSERT INTO faults(id,asset_id,reporter,details,photo,created_at) VALUES(?,'SBSC-DGY-001',?,?,?,'2026-12-01T00:00:00Z')`, key, who.Email, marker, photo.Bytes())
				return err
			case "inspections":
				_, err := tx.Exec(`INSERT INTO inspections(id,asset_id,kind,condition,details,occurred_at) VALUES(?,'SBSC-DGY-001','Inspection','Good',?,'2026-12-01T00:00:00Z')`, key, marker)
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
	actions := make(map[string]testkit.Action, len(matrixActions))
	for key, action := range matrixActions {
		actions[key] = action
	}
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
