package store

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestOpenFaultsAndLoanWorklist(t *testing.T) {
	testkit.SkipInMutationRun(t)
	ctx := t.Context()
	s := open(t)
	admin := testkit.Identity{Email: "worklist-admin@example.invalid", Roles: []string{"user", "admin"}}
	adminCtx := admin.Context(ctx)
	faults, err := s.Records().Visible(adminCtx, "faults")
	if err != nil {
		t.Fatal(err)
	}
	repairs, err := s.Records().Visible(adminCtx, "fault_repairs")
	if err != nil {
		t.Fatal(err)
	}
	loans, err := s.Records().Visible(adminCtx, "loans")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	for n := range 7 {
		created := timestamp(now.Add(-time.Duration(20-n) * time.Hour))
		if _, err := s.db.ExecContext(ctx, `INSERT INTO faults(id, asset_id, reporter, details, photo, created_at)
			VALUES (?, ?, 'member@example.invalid', ?, NULL, ?)`, "work-fault-"+strconv.Itoa(n), "SBSC-DGY-001", "Report "+strconv.Itoa(n), created); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO inspections(id, asset_id, kind, condition, details, occurred_at)
		VALUES ('work-inspection', 'SBSC-DGY-001', 'Maintenance', 'Good', 'Repair recorded', ?)`, timestamp(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO fault_repairs(id, fault_id, recorded_at)
		VALUES ('work-inspection', 'work-fault-0', ?)`, timestamp(now)); err != nil {
		t.Fatal(err)
	}
	openFaults, err := s.OpenFaults(ctx, faults, repairs)
	if err != nil {
		t.Fatal(err)
	}
	var gotFaults []string
	for _, fault := range openFaults {
		gotFaults = append(gotFaults, fault.ID)
	}
	wantFaults := []string{"work-fault-1", "work-fault-2", "work-fault-3", "work-fault-4", "work-fault-5"}
	if !reflect.DeepEqual(gotFaults, wantFaults) {
		t.Fatalf("open faults = %v, want oldest five unrepaired reports %v", gotFaults, wantFaults)
	}

	created := timestamp(now.Add(-30 * 24 * time.Hour))
	insertLoan := func(id, asset string, due time.Time, returned *time.Time) {
		t.Helper()
		var err error
		if returned == nil {
			_, err = s.db.ExecContext(ctx, `INSERT INTO loans(id, asset_id, borrower, recorded_by, notes, created_at, due_at)
				VALUES (?, ?, 'member@example.invalid', 'worklist-admin@example.invalid', '', ?, ?)`, id, asset, created, timestamp(due))
		} else {
			_, err = s.db.ExecContext(ctx, `INSERT INTO loans(id, asset_id, borrower, recorded_by, notes, created_at, due_at, returned_at)
				VALUES (?, ?, 'member@example.invalid', 'worklist-admin@example.invalid', '', ?, ?, ?)`, id, asset, created, timestamp(due), timestamp(*returned))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for n := range 6 {
		insertLoan("work-due-"+strconv.Itoa(n), "SBSC-DGY-00"+strconv.Itoa(n+1), now.Add(time.Duration(n+1)*24*time.Hour), nil)
	}
	insertLoan("work-overdue-1", "SBSC-TRL-001", now.Add(-24*time.Hour), nil)
	insertLoan("work-overdue-2", "SBSC-TRL-002", now.Add(-48*time.Hour), nil)
	insertLoan("work-future", "SBSC-RAD-001", now.Add(8*24*time.Hour), nil)
	returned := now.Add(-time.Hour)
	insertLoan("work-returned", "SBSC-RAD-002", now.Add(2*24*time.Hour), &returned)

	due, overdue, err := s.LoanWorklist(ctx, loans, now, now.AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	var gotDue, gotOverdue []string
	for _, loan := range due {
		gotDue = append(gotDue, loan.ID)
	}
	for _, loan := range overdue {
		gotOverdue = append(gotOverdue, loan.ID)
	}
	wantDue := []string{"work-due-0", "work-due-1", "work-due-2", "work-due-3", "work-due-4"}
	wantOverdue := []string{"work-overdue-2", "work-overdue-1"}
	if !reflect.DeepEqual(gotDue, wantDue) || !reflect.DeepEqual(gotOverdue, wantOverdue) {
		t.Fatalf("due/overdue worklists = %v/%v, want %v/%v", gotDue, gotOverdue, wantDue, wantOverdue)
	}
}
