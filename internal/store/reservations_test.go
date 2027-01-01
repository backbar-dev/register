package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/testkit"
)

func TestReservationsAreExclusiveAndRecheckEquipment(t *testing.T) {
	testkit.SkipInMutationRun(t)
	ctx := t.Context()
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, time.January, 2, 9, 0, 0, 0, zone)
	path := filepath.Join(t.TempDir(), "register.db")
	if err := PrepareDemoData(ctx, path); err != nil {
		t.Fatal(err)
	}

	openDemo := func() *Store {
		t.Helper()
		base, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		base.WithClock(func() time.Time { return now })
		demo, err := base.ForDemo(ctx)
		if err != nil {
			base.Close()
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := base.Close(); err != nil {
				t.Errorf("close demo store: %v", err)
			}
		})
		return demo
	}
	first, second := openDemo(), openDemo()

	one := testkit.Identity{Email: "one@example.invalid", Roles: []string{"user"}}
	two := testkit.Identity{Email: "two@example.invalid", Roles: []string{"user"}}
	oneCtx, twoCtx := one.Context(ctx), two.Context(ctx)
	oneGrant, err := first.Records().Create(oneCtx, "reservations")
	if err != nil {
		t.Fatal(err)
	}
	twoGrant, err := second.Records().Create(twoCtx, "reservations")
	if err != nil {
		t.Fatal(err)
	}
	slot := Slot{Boat: "SBSC-DGY-001", Day: "2027-01-03", Session: "Morning"}

	type result struct {
		owner string
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	claim := func(owner string, st *Store, c context.Context, grant ownership.Grant) {
		<-start
		results <- result{owner, st.Reserve(c, grant, slot, zone)}
	}
	go claim(one.Email, first, oneCtx, oneGrant)
	go claim(two.Email, second, twoCtx, twoGrant)
	close(start)
	var winner string
	for range 2 {
		result := <-results
		switch {
		case result.err == nil && winner == "":
			winner = result.owner
		case errors.Is(result.err, ErrSlotUnavailable):
		default:
			t.Fatalf("reservation race for %s returned %v", result.owner, result.err)
		}
	}
	if winner == "" {
		t.Fatal("no account won the reservation race")
	}

	var publicRows int
	if err := first.db.QueryRowContext(ctx, `SELECT count(*) FROM reserved_sessions`).Scan(&publicRows); err != nil || publicRows != 1 {
		t.Fatalf("public reserved session count = %d, want 1: %v", publicRows, err)
	}
	rows, err := first.db.QueryContext(ctx, `SELECT * FROM reserved_sessions LIMIT 0`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := rows.Columns()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"id", "asset_id", "day", "session"}; !slices.Equal(columns, want) {
		t.Fatalf("reserved_sessions columns = %v, want only %v", columns, want)
	}

	var winnerStore *Store
	var winnerCtx context.Context
	for _, account := range []struct {
		owner string
		ctx   context.Context
		s     *Store
	}{{one.Email, oneCtx, first}, {two.Email, twoCtx, second}} {
		scope, err := account.s.Records().Visible(account.ctx, "reservations")
		if err != nil {
			t.Fatal(err)
		}
		owned, err := account.s.Reservations(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if account.owner == winner {
			want = 1
			winnerStore, winnerCtx = account.s, account.ctx
		}
		if len(owned) != want {
			t.Fatalf("%s sees %d reservations, want %d", account.owner, len(owned), want)
		}
	}

	admin := testkit.Identity{Email: "operator@example.invalid", Roles: []string{"user", "admin"}}
	adminCtx := admin.Context(ctx)
	loanScope, err := first.Records().Visible(adminCtx, "loans")
	if err != nil {
		t.Fatal(err)
	}
	recordedLoan := func(boat, borrower string) error {
		t.Helper()
		asset := releaseAsset(t, first, adminCtx, boat)
		grant, err := first.Records().CreateOnBehalf(adminCtx, "loans", borrower)
		if err != nil {
			return err
		}
		revision, err := first.LoanRevision(ctx, loanScope, asset.ID)
		if err != nil {
			return err
		}
		_, err = first.RecordLoan(ctx, grant, asset, now.Add(24*time.Hour), "Training session", revision)
		return err
	}
	if err := recordedLoan(slot.Boat, one.Email); !errors.Is(err, ErrReserved) {
		t.Fatalf("loan after reservation = %v, want ErrReserved", err)
	}
	if err := recordedLoan("SBSC-DGY-002", two.Email); err != nil {
		t.Fatalf("record loan before reservation: %v", err)
	}
	if err := first.Reserve(oneCtx, oneGrant, Slot{Boat: "SBSC-DGY-002", Day: slot.Day, Session: slot.Session}, zone); !errors.Is(err, ErrBoatUnavailable) {
		t.Fatalf("reservation during loan = %v, want ErrBoatUnavailable", err)
	}

	assetGrant, err := first.Records().Create(adminCtx, "assets")
	if err != nil {
		t.Fatal(err)
	}
	retired := releaseAsset(t, first, adminCtx, "SBSC-DGY-003")
	if err := first.RetireAsset(adminCtx, assetGrant, retired); err != nil {
		t.Fatalf("retire boat: %v", err)
	}
	if err := first.Reserve(oneCtx, oneGrant, Slot{Boat: retired.ID, Day: slot.Day, Session: slot.Session}, zone); !errors.Is(err, ErrBoatUnavailable) {
		t.Fatalf("reservation of retired boat = %v, want ErrBoatUnavailable", err)
	}

	inspectionGrant, err := first.Records().Create(adminCtx, "inspections")
	if err != nil {
		t.Fatal(err)
	}
	needsAttention := releaseAsset(t, first, adminCtx, "SBSC-DGY-004")
	if _, err := first.RecordInspection(ctx, inspectionGrant, needsAttention, Inspection{
		Kind: "Inspection", Condition: "Needs attention", Details: "Test inspection", OccurredAt: now,
	}, ""); err != nil {
		t.Fatalf("record new inspection: %v", err)
	}
	if err := first.Reserve(oneCtx, oneGrant, Slot{Boat: needsAttention.ID, Day: slot.Day, Session: slot.Session}, zone); !errors.Is(err, ErrBoatUnavailable) {
		t.Fatalf("reservation after new needs-attention inspection = %v, want ErrBoatUnavailable", err)
	}
	if err := first.Reserve(oneCtx, oneGrant, Slot{Boat: "SBSC-DGY-005", Day: "2027-01-02", Session: "Morning"}, zone); !errors.Is(err, ErrSailingClosed) {
		t.Fatalf("past session reservation = %v, want ErrSailingClosed", err)
	}

	scope, err := winnerStore.Records().Visible(winnerCtx, "reservations")
	if err != nil {
		t.Fatal(err)
	}
	owned, err := winnerStore.Reservations(ctx, scope)
	if err != nil || len(owned) != 1 {
		t.Fatalf("winner reservation = %v, %v", owned, err)
	}
	grant, err := winnerStore.Records().Check(winnerCtx, "reservations", owned[0].ID, ownership.Edit)
	if err != nil {
		t.Fatal(err)
	}
	if err := winnerStore.CancelReservation(winnerCtx, grant); err != nil {
		t.Fatalf("cancel reservation: %v", err)
	}
	if err := first.db.QueryRowContext(ctx, `SELECT count(*) FROM reserved_sessions`).Scan(&publicRows); err != nil || publicRows != 0 {
		t.Fatalf("public reserved session count after cancel = %d, want 0: %v", publicRows, err)
	}
}
