//go:build kittest

package web

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"

	app "github.com/backbar-dev/register"
	"github.com/backbar-dev/register/internal/config"
	"github.com/backbar-dev/register/internal/store"
)

// TestQueryPlans checks the same signed Register journey against the main
// database at two data sizes. Register's catalogue and activity tables share
// that database; the historical per-team store fixtures are not needed.
func TestQueryPlans(t *testing.T) {
	if os.Getenv("PERF_HARNESS") != "1" {
		t.Skip("set PERF_HARNESS=1 to observe Register's signed query journeys")
	}

	type observation struct {
		size       int
		executions int64
		distinct   int
	}
	var report []observation
	for _, size := range []int{1000, 7} {
		t.Run(fmt.Sprintf("rows_%d", size), func(t *testing.T) {
			ctx := t.Context()
			t.Setenv(gateway.EnvProxyAddress, testkit.ProxyAddress)
			signer := testkit.SignedIdentity(t, "register")
			path := filepath.Join(t.TempDir(), "register.sqlite")

			// Initialize the main Register database, then seed its current
			// equipment tables directly before installing the plan observer.
			initial, err := store.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			if err := initial.Close(); err != nil {
				t.Fatal(err)
			}
			seedDB, err := sqlitex.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			seedPlanRows(t, ctx, seedDB, size)
			if err := seedDB.Close(); err != nil {
				t.Fatal(err)
			}

			queries, plans := new(testkit.Queries), new(testkit.Plans)
			wrap := func(d driver.Driver) driver.Driver { return plans.Wrap(queries.Wrap(d)) }
			st, err := store.OpenWith(ctx, path, wrap)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			m, err := app.Manifest()
			if err != nil {
				t.Fatal(err)
			}
			srv, err := New(Deps{Config: config.Config{PublicURL: origin}, Store: st,
				Site: Site{Name: m.Name, Title: "Equipment Log", Organisation: "Org", ContactEmail: "help@example.org", DataClass: "none"}})
			if err != nil {
				t.Fatal(err)
			}
			who := testkit.Identity{Email: "plan-admin@example.invalid", Roles: []string{"user", AdminRole}}
			plans.Reset()
			before := queries.Count()
			paths := []string{"/assets", "/assets?category=dinghy", "/assets/SBSC-DGY-001", "/admin/loans/SBSC-TRL-002/record", "/loans", "/faults",
				"/admin/categories", "/admin/locations", "/admin/loans/overdue", "/admin/maintenance/SBSC-DGY-001"}
			for _, target := range paths {
				r := httptest.NewRequest(http.MethodGet, origin+target, nil)
				who.Sign(r)
				signer.Sign(r)
				w := httptest.NewRecorder()
				srv.Handler().ServeHTTP(w, r)
				if w.Code != http.StatusOK {
					t.Errorf("GET %s answered %d", target, w.Code)
				}
			}
			obs := observation{size: size, executions: queries.Count() - before, distinct: plans.Statements()}
			if obs.executions == 0 || obs.distinct == 0 {
				t.Fatal("signed pages ran no observed queries")
			}

			// The store's existing connection is the main database. Reopen
			// this same file for SQLite's EXPLAIN support after the journey.
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sqlitex.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			findings, err := testkit.CheckPlans(ctx, db, plans, testkit.PlanOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for _, finding := range findings {
				if finding.Level == "fail" {
					t.Errorf("fixture of %d: a statement reads the whole of %s: %s [%s] [%s]", size, finding.Table, finding.Reason, finding.SQL, finding.Detail)
				}
			}
			checkPlanRows(t, ctx, db, size)
			report = append(report, obs)
		})
	}
	if len(report) == 2 && report[0].executions != report[1].executions {
		t.Errorf("query count grew with fixture rows: %d versus %d", report[0].executions, report[1].executions)
	}
	t.Logf("signed journey query counts (large fixture, small fixture): %+v", report)
}

func seedPlanRows(t *testing.T, ctx context.Context, db *sql.DB, size int) {
	t.Helper()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for n := range size {
		id := fmt.Sprintf("plan-%04d", n)
		if n < store.MaxAssets {
			if _, err := tx.ExecContext(ctx, "INSERT INTO assets(id,code,name,category_id,location_id,condition,notes) VALUES(?,?,?,'dinghy','shed','Good','')", id, "PLAN-"+id, "Synthetic equipment "+id); err != nil {
				t.Fatal(err)
			}
		}
		asset := fmt.Sprintf("plan-%04d", n%min(size, store.MaxAssets))
		if _, err := tx.ExecContext(ctx, "INSERT INTO loans(id,asset_id,borrower,recorded_by,notes,created_at,due_at,returned_at) VALUES(?,?,?,?,?,'2026-12-01T00:00:00Z','2026-12-03T00:00:00Z','2026-12-02T00:00:00Z')", id, asset, "plan-admin@example.invalid", "plan-admin@example.invalid", "Synthetic loan"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO faults(id,asset_id,reporter,details,created_at) VALUES(?,'SBSC-DGY-001',?,?,'2026-12-01T00:00:00Z')", id, "plan-admin@example.invalid", "Synthetic damage report"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO inspections(id,asset_id,kind,condition,details,occurred_at) VALUES(?,'SBSC-DGY-001','Inspection','Good',?,'2026-12-01T00:00:00Z')", id, "Synthetic inspection"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func checkPlanRows(t *testing.T, ctx context.Context, db *sql.DB, size int) {
	t.Helper()
	var assets, loans, faults, inspections, catalogue int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM assets WHERE id LIKE 'plan-%'), (SELECT count(*) FROM loans), (SELECT count(*) FROM faults), (SELECT count(*) FROM inspections), (SELECT count(*) FROM baseline_assets)").Scan(&assets, &loans, &faults, &inspections, &catalogue); err != nil {
		t.Fatal(err)
	}
	if assets != min(size, store.MaxAssets) || loans != size || faults != size || inspections != size || catalogue != 76 {
		t.Errorf("main DB fixture counts: %d %d %d %d; catalogue %d; want %d %d %d %d; catalogue 76", assets, loans, faults, inspections, catalogue, min(size, store.MaxAssets), size, size, size)
	}
}
