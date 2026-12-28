//go:build perf && (kitseed || kittest)

package store

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/backbar-dev/circuit/seed"
	"github.com/backbar-dev/circuit/sqlitex"
)

// CatalogueChecksum computes the dataset's semantic checksum on the app's
// already-open shared database. The table order is part of the dataset format.
func (s *Store) CatalogueChecksum(ctx context.Context) (string, error) {
	return catalogueChecksum(ctx, s.db)
}

func catalogueChecksum(ctx context.Context, db *sql.DB) (string, error) {
	return seed.Checksum(ctx, db, "baseline_assets", "baseline_categories", "baseline_locations", "baseline_inspections")
}

// CheckCatalogueSnapshot verifies the single database file the performance
// runner would copy. Only a private copy is opened. Its required migrations
// must already be present before the catalogue rows are read.
func CheckCatalogueSnapshot(ctx context.Context, snapshot io.Reader) (sum string, err error) {
	dir, err := os.MkdirTemp("", "register-catalogue-")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	path := filepath.Join(dir, "catalogue.db")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, snapshot)
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	db, err := sqlitex.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := sqlitex.Check(ctx, db); err != nil {
		return "", err
	}
	if err := sqlitex.Applied(ctx, db, Migrations()); err != nil {
		return "", err
	}
	return catalogueChecksum(ctx, db)
}
