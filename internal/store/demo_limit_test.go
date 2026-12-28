package store

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestDemoPhotoRowLimits(t *testing.T) {
	testkit.SkipInMutationRun(t)
	const limit = 120
	ordinary := open(t)
	operator := testkit.Identity{Email: "operator@example.invalid", Roles: []string{"user", "admin"}}
	ctx := operator.Context(t.Context())
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := ordinary.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE demo_generation (id INTEGER PRIMARY KEY CHECK(id = 1), value TEXT NOT NULL)`)
	exec(`INSERT INTO demo_generation VALUES (1, ?)`, "348e3fc4806df2a233ab07d41caae1da")
	demo, err := ordinary.ForDemo(ctx)
	if err != nil {
		t.Fatal(err)
	}

	const trolleyID = "SBSC-TRL-002"
	exec(`INSERT INTO assets VALUES (?, ?, '', '', '', '', '', 1, NULL)`, "SBSC-TRL-001", "SBSC-TRL-001")
	for i := 1; i < limit; i++ {
		exec(`INSERT INTO assets VALUES (?, ?, ?, 'shore', 'ramp', 'Good', '', 0, NULL)`,
			fmt.Sprintf("trolley-%d", i), fmt.Sprintf("SBSC-TRL-%03d", i+10), fmt.Sprintf("Launching trolley %d", i))
		exec(`INSERT INTO faults VALUES (?, ?, ?, ?, NULL, ?)`,
			fmt.Sprintf("fault-%d", i), trolleyID, operator.Email, fmt.Sprintf("Wear check %d", i), "2026-12-12T11:25:00Z")
	}

	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	assetGrant, err := demo.Records().Create(ctx, "assets")
	if err != nil {
		t.Fatal(err)
	}
	faultGrant, err := demo.Records().Create(ctx, "faults")
	if err != nil {
		t.Fatal(err)
	}
	faultScope, err := demo.Records().Visible(ctx, "faults")
	if err != nil {
		t.Fatal(err)
	}
	catalogue := Catalogue{Categories: []Lookup{{ID: "shore"}}, Locations: []Lookup{{ID: "ramp"}}}
	asset := Asset{Code: "SBSC-TRL-200", Name: "Launching trolley", CategoryID: "shore", LocationID: "ramp", Condition: "Good"}
	if _, err := demo.RegisterAsset(ctx, assetGrant, catalogue, asset, photo.Bytes()); err != nil {
		t.Fatalf("final demo equipment row: %v", err)
	}
	trolley := Asset{ID: trolleyID}
	if _, err := demo.ReportFault(ctx, faultGrant, faultScope, trolley, "Wheel has seized", photo.Bytes(), ""); err != nil {
		t.Fatalf("final demo damage report row: %v", err)
	}

	asset.Code = "SBSC-TRL-201"
	if _, err := demo.RegisterAsset(ctx, assetGrant, catalogue, asset, photo.Bytes()); !errors.Is(err, Sentence("This workspace has reached its equipment limit.")) {
		t.Fatalf("equipment beyond demo capacity: %v", err)
	}
	if _, err := demo.ReportFault(ctx, faultGrant, faultScope, trolley, "Bearing bracket is bent", photo.Bytes(), ""); !errors.Is(err, Sentence("This workspace has reached its damage report limit.")) {
		t.Fatalf("damage report beyond demo capacity: %v", err)
	}

	var assets, assetPhotos, faults, faultPhotos int
	err = ordinary.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM assets WHERE name <> ''),
		(SELECT count(photo) FROM assets),
		(SELECT count(*) FROM faults),
		(SELECT count(photo) FROM faults)`).Scan(&assets, &assetPhotos, &faults, &faultPhotos)
	if err != nil || assets != limit || faults != limit || assetPhotos != 1 || faultPhotos != 1 {
		t.Fatalf("equipment rows/photos %d/%d, damage report rows/photos %d/%d, error %v", assets, assetPhotos, faults, faultPhotos, err)
	}

	if _, err := ordinary.RegisterAsset(ctx, assetGrant, catalogue, asset, photo.Bytes()); err != nil {
		t.Fatalf("ordinary equipment above demo capacity: %v", err)
	}
	if _, err := ordinary.ReportFault(ctx, faultGrant, faultScope, trolley, "Bearing bracket is bent", photo.Bytes(), ""); err != nil {
		t.Fatalf("ordinary damage report above demo capacity: %v", err)
	}
}

func TestDemoLoanAndInspectionRowLimits(t *testing.T) {
	testkit.SkipInMutationRun(t)
	const limit = 120
	const borrower = "member@example.invalid"
	const historyAsset = "SBSC-DGY-001"
	operator := testkit.Identity{Email: "operator@example.invalid", Roles: []string{"user", "admin"}}
	now := time.Date(2026, 12, 13, 11, 25, 0, 0, time.UTC)

	for _, mode := range []string{"demo", "ordinary"} {
		t.Run(mode, func(t *testing.T) {
			ctx := operator.Context(t.Context())
			st := open(t)
			st.WithClock(func() time.Time { return now })
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := st.db.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "demo" {
				exec(`CREATE TABLE demo_generation (id INTEGER PRIMARY KEY CHECK(id = 1), value TEXT NOT NULL)`)
				exec(`INSERT INTO demo_generation VALUES (1, ?)`, "0123456789abcdef0123456789abcdef")
				demo, err := st.ForDemo(ctx)
				if err != nil {
					t.Fatal(err)
				}
				st = demo
			}

			// Keep the existing history on another item so both attempts
			// exercise the workspace-wide cap.
			created := timestamp(now.Add(-48 * time.Hour))
			returned := timestamp(now.Add(-24 * time.Hour))
			for i := 1; i < limit; i++ {
				exec(`INSERT INTO loans (id, asset_id, borrower, recorded_by, notes, created_at, due_at, returned_at)
					VALUES (?, ?, ?, ?, '', ?, ?, ?)`, fmt.Sprintf("returned-loan-%d", i), historyAsset, borrower, operator.Email, created, returned, returned)
				exec(`INSERT INTO inspections (id, asset_id, kind, condition, details, occurred_at)
					VALUES (?, ?, 'Inspection', 'Good', ?, ?)`, fmt.Sprintf("inspection-%d", i), historyAsset, fmt.Sprintf("Hull check %d", i), returned)
			}

			loanGrant, err := st.Records().CreateOnBehalf(ctx, "loans", borrower)
			if err != nil {
				t.Fatal(err)
			}
			loanScope, err := st.Records().Visible(ctx, "loans")
			if err != nil {
				t.Fatal(err)
			}
			inspectionGrant, err := st.Records().Create(ctx, "inspections")
			if err != nil {
				t.Fatal(err)
			}
			mustRecord := func(id string, err error, operation string) {
				t.Helper()
				if err != nil || id == "" {
					t.Fatalf("%s returned %q, %v", operation, id, err)
				}
			}
			recordLoan := func(a Asset) (string, error) {
				t.Helper()
				revision, err := st.LoanRevision(ctx, loanScope, a.ID)
				if err != nil {
					t.Fatal(err)
				}
				return st.RecordLoan(ctx, loanGrant, a, now.Add(24*time.Hour), "Training session", revision)
			}
			recordInspection := func(a Asset) (string, error) {
				i := Inspection{Kind: "Inspection", Condition: "Good", Details: "Rudder checked", OccurredAt: now}
				return st.RecordInspection(ctx, inspectionGrant, a, i, "check")
			}

			last := releaseAsset(t, st, ctx, "SBSC-DGY-002")
			id, err := recordLoan(last)
			mustRecord(id, err, "loan at the demo limit")
			id, err = recordInspection(last)
			mustRecord(id, err, "inspection at the demo limit")

			extra := releaseAsset(t, st, ctx, "SBSC-DGY-003")
			loanID, loanErr := recordLoan(extra)
			inspectionID, inspectionErr := recordInspection(extra)
			wantCount := limit + 1
			if mode == "demo" {
				wantCount = limit
				if loanID != "" || !errors.Is(loanErr, Sentence("This workspace has reached its loan limit.")) {
					t.Errorf("loan beyond demo capacity returned %q, %v", loanID, loanErr)
				}
				if inspectionID != "" || !errors.Is(inspectionErr, Sentence("This workspace has reached its maintenance record limit.")) {
					t.Errorf("inspection beyond demo capacity returned %q, %v", inspectionID, inspectionErr)
				}
			} else {
				mustRecord(loanID, loanErr, "ordinary loan beyond the demo limit")
				mustRecord(inspectionID, inspectionErr, "ordinary inspection beyond the demo limit")
			}

			var loans, inspections int
			err = st.db.QueryRowContext(ctx, `SELECT
				(SELECT count(*) FROM loans),
				(SELECT count(*) FROM inspections)`).Scan(&loans, &inspections)
			if err != nil || loans != wantCount || inspections != wantCount {
				t.Fatalf("loans %d and inspections %d, want %d each, error %v", loans, inspections, wantCount, err)
			}
		})
	}
}
