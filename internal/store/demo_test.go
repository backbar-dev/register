package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
)

func TestDemoWriteRechecksGenerationAfterSQLiteLock(t *testing.T) {
	const before = "0123456789abcdef0123456789abcdef"
	const after = "fedcba9876543210fedcba9876543210"
	ctx := t.Context()
	var observer *demoBeginDriver
	st, err := OpenWith(ctx, filepath.Join(t.TempDir(), "demo.db"), func(d driver.Driver) driver.Driver {
		observer = &demoBeginDriver{Driver: d}
		return observer
	})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.db.SetMaxOpenConns(1)
	// Return the actual contention error immediately on this test connection.
	// Store.write still sees it and retries through its normal SQLite path.
	for _, setup := range []string{
		"PRAGMA busy_timeout = 0",
		"CREATE TABLE demo_generation (id INTEGER PRIMARY KEY CHECK(id = 1), value TEXT NOT NULL)",
	} {
		if _, err := st.db.ExecContext(ctx, setup); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.ExecContext(ctx, "INSERT INTO demo_generation VALUES (1, ?)", before); err != nil {
		t.Fatal(err)
	}
	demo, err := st.ForDemo(ctx)
	if err != nil {
		t.Fatal(err)
	}

	resetDB, err := sqlitex.Open(st.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer resetDB.Close()
	reset, err := resetDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reset.Rollback()
	if _, err := reset.ExecContext(ctx, "UPDATE demo_generation SET value = ? WHERE id = 1", after); err != nil {
		t.Fatal(err)
	}
	if err := demo.CheckDemoGeneration(ctx); err != nil {
		t.Fatalf("preflight rejected the still-current generation: %v", err)
	}

	var beginErrors []error
	var resetErr error
	observer.afterBegin = func(err error) {
		beginErrors = append(beginErrors, err)
		if len(beginErrors) == 1 {
			// The competing BEGIN has returned from SQLite. Publish the new
			// generation before the same Store.write call can retry.
			resetErr = reset.Commit()
		}
	}
	applied := false
	err = demo.write(ctx, func(tx *sql.Tx) error {
		applied = true
		_, err := demo.saveInspection(ctx, tx, "old-inspection", "SBSC-DGY-001", Inspection{
			Kind: "Inspection", Condition: "Good", Details: "Old visit's draft", OccurredAt: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC),
		}, "")
		return err
	})
	if resetErr != nil {
		t.Fatalf("commit reset: %v", resetErr)
	}
	if len(beginErrors) != 2 || beginErrors[1] != nil {
		t.Fatalf("expected one contended BEGIN and one successful retry, got %v", beginErrors)
	}
	const sqliteBusy = 5
	var sqliteErr interface{ Code() int }
	if !errors.As(beginErrors[0], &sqliteErr) || sqliteErr.Code()&0xff != sqliteBusy {
		t.Fatalf("expected first BEGIN to report SQLITE_BUSY, got %v", beginErrors[0])
	}
	if !errors.Is(err, ErrDemoVisitEnded) || applied {
		t.Fatalf("stale write returned %v and reached the write callback = %v", err, applied)
	}
	var count int
	if err := st.db.QueryRowContext(ctx, "SELECT count(*) FROM inspections WHERE id = ?", "old-inspection").Scan(&count); err != nil || count != 0 {
		t.Fatalf("found %d inspections from the old visit: %v", count, err)
	}
}

type demoBeginDriver struct {
	driver.Driver
	afterBegin func(error)
}

type demoSQLiteConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.QueryerContext
	driver.ExecerContext
}

func (d *demoBeginDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return &demoBeginConn{demoSQLiteConn: conn.(demoSQLiteConn), observer: d}, nil
}

type demoBeginConn struct {
	demoSQLiteConn
	observer *demoBeginDriver
}

func (c *demoBeginConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.demoSQLiteConn.BeginTx(ctx, opts)
	if c.observer.afterBegin != nil {
		c.observer.afterBegin(err)
	}
	return tx, err
}
