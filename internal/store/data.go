package store

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/backbar-dev/circuit/sqlitex"
)

// A blank condition belongs to a retirement overlay on a catalogue item.
var allowed = []sqlitex.AllowedValues{
	{Table: "assets", Column: "condition", Values: []string{"", "Good", "Fair", "Needs attention"}},
	{Table: "inspections", Column: "kind", Values: []string{"Inspection", "Maintenance"}},
	{Table: "inspections", Column: "condition", Values: []string{"Good", "Fair", "Needs attention"}},
	{Table: "equipment_condition", Column: "condition", Values: []string{"Good", "Fair", "Needs attention"}},
}

// CheckValues checks the actual rows in a migrated copy or a test fixture.
func (s *Store) CheckValues(ctx context.Context) error {
	return sqlitex.CheckValues(ctx, s.db, allowed)
}

// DataDefinition uses the same constructors as normal startup. It never
// opens SQLITE_PATH, starts workers or includes a person's records.
func DataDefinition(ctx context.Context) (sqlitex.Definition, error) {
	dir, err := os.MkdirTemp("", "register-definition-")
	if err != nil {
		return sqlitex.Definition{}, err
	}
	defer os.RemoveAll(dir)
	s, err := Open(ctx, filepath.Join(dir, "app.db"))
	if err != nil {
		return sqlitex.Definition{}, err
	}
	defer s.Close()
	if _, _, err := s.Prepare(ctx, slog.Default()); err != nil {
		return sqlitex.Definition{}, err
	}
	return sqlitex.Describe(ctx, s.db, Migrations(), allowed)
}
