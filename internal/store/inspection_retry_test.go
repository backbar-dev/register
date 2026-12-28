package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestInspectionRetry(t *testing.T) {
	st := open(t)
	otherStore := open(t)
	ctx := context.Background()
	i := Inspection{Kind: "Inspection", Condition: "Good", Details: "Rudder checked", OccurredAt: time.Date(2026, 12, 12, 11, 25, 0, 0, time.UTC)}
	save := func(st *Store, id, asset, reviewed, want string) {
		t.Helper()
		var got string
		err := st.write(ctx, func(tx *sql.Tx) error {
			var err error
			got, err = st.saveInspection(ctx, tx, id, asset, i, reviewed)
			return err
		})
		if got != want {
			t.Fatalf("%s: got %q, want %q (%v)", id, got, want, err)
		}
		if id != want {
			if !errors.Is(err, ErrInspectionMatch) {
				t.Fatalf("expected matching record, got %v", err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	const firstAsset = "SBSC-DGY-001"
	const otherAsset = "SBSC-TRL-002"
	save(st, "first", firstAsset, "check", "first")
	save(st, "retry", firstAsset, "check", "first")
	save(st, "another", firstAsset, "first", "another")
	save(st, "retry-again", firstAsset, "first", "another")
	save(st, "other", otherAsset, "check", "other")
	save(otherStore, "independent", firstAsset, "check", "independent")
	i.Condition = "Needs attention"
	save(st, "changed", firstAsset, "check", "changed")
	i.OccurredAt = i.OccurredAt.Add(time.Minute)
	save(st, "later", firstAsset, "check", "later")
	checkCount := func(st *Store, want int) {
		t.Helper()
		var count int
		if err := st.db.QueryRowContext(ctx, `SELECT count(*) FROM inspections`).Scan(&count); err != nil || count != want {
			t.Fatalf("count %d, want %d, err %v", count, want, err)
		}
	}
	checkCount(st, 5)
	checkCount(otherStore, 1)
}
