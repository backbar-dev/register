package store

import (
	"database/sql"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

// TestMigrationsKeepData runs each migration against a database that
// already holds rows, and fails when one loses them. A migration meant to
// destroy data carries a destroys-data line, and the decisions log in
// design-docs/_index.md names it; AGENTS.md says how.
func TestMigrationsKeepData(t *testing.T) {
	testkit.Migrations(t, Migrations(), testkit.MigrationOptions{
		Decisions: "../../design-docs/_index.md",
		Seed: func(t *testing.T, db *sql.DB, applied []string, _ string) {
			// The first migration creates loans. Every later migration
			// should run against a valid outstanding loan.
			if len(applied) == 0 {
				return
			}
			// The repair migration must not infer a repair just because the
			// same item has a later entry in its maintenance history.
			if _, err := db.Exec(`INSERT INTO faults VALUES('report','SBSC-TRL-002','member@example.org','Loose wheel',NULL,'2026-12-01T10:00:00Z');
   INSERT INTO inspections VALUES('check','SBSC-TRL-002','Maintenance','Good','New paint','2026-12-02T10:00:00Z')`); err != nil {
				t.Fatal(err)
			}
			// Generated timestamps need not satisfy due_at > created_at.
			// A valid loan also exercises its availability trigger.
			_, err := db.Exec(`INSERT INTO loans (id, asset_id, borrower, recorded_by, notes, created_at, due_at)
				VALUES ('original', 'SBSC-TRL-002', 'member@example.org', 'desk@example.org', '',
				        '2026-12-04T10:00:00Z', '2026-12-05T10:00:00Z')`)
			if err != nil {
				t.Fatal(err)
			}
		},
	})
}
