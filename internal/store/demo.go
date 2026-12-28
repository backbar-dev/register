package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// The reset operator prepares this row in the same file as the catalogue.
// Ordinary installations do not have the table.
const readDemoGeneration = `SELECT value FROM demo_generation
	WHERE id = 1 AND typeof(value) = 'text'
	AND (SELECT count(*) FROM demo_generation) = 1`

var ErrDemoVisitEnded = errors.New("the demonstration has reset")

// ForDemo binds the server to the prepared dataset at startup.
func (s *Store) ForDemo(ctx context.Context) (*Store, error) {
	var value string
	if s == nil || s.db.QueryRowContext(ctx, readDemoGeneration).Scan(&value) != nil ||
		len(value) != 32 || strings.Trim(value, "0123456789abcdef") != "" {
		return nil, errors.New("prepare a fresh demo generation in the Register database before starting the demonstration")
	}
	demo := *s
	demo.demoGeneration = value
	return &demo, nil
}

// DemoGeneration returns the generation of the prepared demo, or empty for
// ordinary installations and route generation.
func (s *Store) DemoGeneration() string {
	if s == nil {
		return ""
	}
	return s.demoGeneration
}

// Equipment and damage reports can both carry a 48 KiB photo. Bound all
// four growing histories on the shared installation so the whole dataset,
// including long notes and indexes, fits the 20 MB trial budget.
const demoRowLimit = 120

func (s *Store) rowLimit(ordinary int) int {
	if s.demoGeneration != "" {
		return min(demoRowLimit, ordinary)
	}
	return ordinary
}

type demoGenerationReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// CheckDemoGeneration checks that this serving copy still has its prepared
// dataset before a submitted form is processed or its text is shown again.
func (s *Store) CheckDemoGeneration(ctx context.Context) error {
	return s.checkDemoGeneration(ctx, s.db)
}

func (s *Store) checkDemoGeneration(ctx context.Context, reader demoGenerationReader) error {
	if s.demoGeneration == "" {
		return nil
	}
	var value string
	if err := reader.QueryRowContext(ctx, readDemoGeneration).Scan(&value); err != nil || value != s.demoGeneration {
		return ErrDemoVisitEnded
	}
	return nil
}
