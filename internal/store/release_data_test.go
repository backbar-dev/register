package store

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/testkit"
)

// TestReleaseData checks that both writers keep the return and the subsequent
// checkout as separate loans, even when the borrower, due time and notes match.
func TestReleaseData(t *testing.T) {
	if path := os.Getenv("KITCOMPAT_DB"); path != "" {
		step, err := strconv.Atoi(os.Getenv("KITCOMPAT_STEP"))
		if err != nil || step < 0 || step > 3 {
			t.Fatal("kitcompat needs a step from 0 to 3")
		}
		checkReleaseLoans(t, path, step)
		return
	}
	path := filepath.Join(t.TempDir(), "register.db")
	for step := range 4 {
		checkReleaseLoans(t, path, step)
	}
}

func checkReleaseLoans(t *testing.T, path string, step int) {
	t.Helper()
	const assetID = "SBSC-TRL-002"
	const notes = "Launch trolley for the practice session.\nReturn to the ramp."
	borrower := testkit.Identity{Email: "release-borrower@example.invalid", Roles: []string{"user"}}
	operator := testkit.Identity{Email: "release-operator@example.invalid", Roles: []string{"user", "admin"}}
	member, admin := borrower.Context(t.Context()), operator.Context(t.Context())

	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Errorf("open %d: close store: %v", step, err)
		}
	}()

	start := time.Date(2026, 1, 14, 9, 0, 0, 0, time.UTC)
	returnedAt := start.Add(5 * time.Minute)
	lentAgainAt := start.Add(8 * time.Minute)
	due := start.Add(24 * time.Hour)
	now := []time.Time{start, returnedAt, lentAgainAt, lentAgainAt.Add(time.Minute)}[step]
	s.WithClock(func() time.Time { return now })

	a := releaseAsset(t, s, admin, assetID)
	wantStatus := []string{"Available", "On loan", "Available", "On loan"}[step]
	if status := a.Status(); status != wantStatus {
		t.Fatalf("open %d: equipment status %q, want %q", step, status, wantStatus)
	}
	scope, err := s.Records().Visible(member, "loans")
	if err != nil {
		t.Fatal(err)
	}
	history, err := s.Loans(member, scope, 0, false, now)
	if err != nil {
		t.Fatal(err)
	}
	wantCount := []int{0, 1, 1, 2}[step]
	if len(history) != wantCount {
		t.Fatalf("open %d: got %d loans, want %d", step, len(history), wantCount)
	}
	for i, loan := range history {
		wantCreated, wantReturned := start, time.Time{}
		if step == 3 && i == 0 {
			wantCreated = lentAgainAt
		} else if step >= 2 {
			wantReturned = returnedAt
		}
		if loan.ID == "" || loan.AssetID != assetID || loan.Borrower != borrower.Email ||
			loan.RecordedBy != operator.Email || loan.Notes != notes ||
			!loan.CreatedAt.Equal(wantCreated) || !loan.DueAt.Equal(due) || !loan.ReturnedAt.Equal(wantReturned) {
			t.Fatalf("open %d: loan %d changed: %+v", step, i, loan)
		}
	}

	switch step {
	case 0, 2:
		grant, err := s.Records().CreateOnBehalf(admin, "loans", borrower.Email)
		if err != nil {
			t.Fatal(err)
		}
		id, err := s.RecordLoan(admin, grant, a, due, notes, strconv.Itoa(wantCount))
		if err != nil || id == "" || (step == 2 && id == history[0].ID) {
			t.Fatalf("open %d: save loan returned %q, %v", step, id, err)
		}
	case 1:
		grant, err := s.Records().Check(admin, "loans", history[0].ID, ownership.Edit)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.EditLoan(admin, grant, time.Time{}, "", true); err != nil {
			t.Fatalf("open %d: return loan: %v", step, err)
		}
	case 3:
		if history[0].ID == history[1].ID {
			t.Fatal("the new checkout reused the returned loan")
		}
	}
	// Old writers must still be able to report damage after the migration.
	// Exercise the original positional INSERT both before and after upgrade.
	const before, after = "Torn cover", "Missing wheel pin"
	if step == 0 || step == 2 {
		g, err := s.Records().Create(member, "faults")
		if err != nil {
			t.Fatal(err)
		}
		visible, err := s.Records().Visible(member, "faults")
		if err != nil {
			t.Fatal(err)
		}
		text := before
		if step == 2 {
			text = after
		}
		if _, err := s.ReportFault(member, g, visible, a, text, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	var first, second int
	err = s.db.QueryRowContext(t.Context(), `SELECT count(*) FILTER (WHERE details=?), count(*) FILTER (WHERE details=?)
 FROM faults WHERE asset_id=? AND reporter=?`, before, after, a.ID, borrower.Email).Scan(&first, &second)
	if err != nil || first != 1 || second != step/2 {
		t.Fatalf("open %d: original reports %d, later reports %d, error %v", step, first, second, err)
	}

}

func releaseAsset(t *testing.T, s *Store, ctx context.Context, id string) Asset {
	t.Helper()
	var scopes CatalogueScopes
	for _, item := range []struct {
		table string
		scope *ownership.Scope
	}{
		{"assets", &scopes.Assets},
		{"availability", &scopes.Availability},
		{"equipment_condition", &scopes.EquipmentCondition},
		{"categories", &scopes.Categories},
		{"locations", &scopes.Locations},
		{"baseline_assets", &scopes.BaselineAssets},
		{"baseline_categories", &scopes.BaselineCategories},
		{"baseline_locations", &scopes.BaselineLocations},
	} {
		scope, err := s.Records().Visible(ctx, item.table)
		if err != nil {
			t.Fatal(err)
		}
		*item.scope = scope
	}
	catalogue, err := s.Catalogue(ctx, scopes)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := catalogue.Asset(id)
	if err != nil {
		t.Fatal(err)
	}
	return asset
}
