package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
)

// ErrDemoExists lets a serving process reuse a database. The offline
// command must instead refuse it, without even opening SQLite.
var ErrDemoExists = errors.New("the demonstration database already exists")

// PrepareDemoData builds a closed database next to its final path. Only the
// app's reserved .demo-new files may be replaced after an interrupted build.
func PrepareDemoData(ctx context.Context, path string) (err error) {
	// Circuit puts the path in a file: URI. Keep it a literal file name.
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "?#%") {
		return errors.New("SQLITE_PATH must be a clean absolute path without ?, # or %")
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()

	// Two first starts can overlap. Lock the directory itself so a crash
	// releases the lock and leaves no lock file to clear on the next start.
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("SQLITE_PATH must point to a regular file")
		}
		return ErrDemoExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := checkSideFiles(path); err != nil {
		return err
	}

	stage := path + ".demo-new"
	if err := clearDemoStage(stage); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, clearDemoStage(stage)) }()
	if err := buildDemoData(ctx, stage); err != nil {
		return err
	}
	if err := checkSideFiles(stage); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Publish atomically without replacing even a concurrent creator's file.
	return os.Link(stage, path)
}

func checkSideFiles(path string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			return errors.New("unexpected SQLite side file for " + path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func clearDemoStage(stage string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
		name := stage + suffix
		info, err := os.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("unexpected demonstration staging file " + name)
		}
		if err := os.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

func buildDemoData(ctx context.Context, path string) (err error) {
	st, err := Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if _, _, err := st.Prepare(ctx, slog.Default()); err != nil {
		return err
	}
	if err := st.seedDemoGeneration(ctx); err != nil {
		return err
	}
	return st.checkDemoData(ctx)
}

func (s *Store) seedDemoGeneration(ctx context.Context) error {
	var generation [16]byte
	if _, err := rand.Read(generation[:]); err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE demo_generation (
			id INTEGER PRIMARY KEY CHECK (id = 1), value TEXT NOT NULL)`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO demo_generation (id, value) VALUES (1, ?)`, hex.EncodeToString(generation[:]))
		return err
	})
}

func (s *Store) checkDemoData(ctx context.Context) error {
	if _, err := s.ForDemo(ctx); err != nil {
		return err
	}
	var assets, categories, locations, inspections int
	if err := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM baseline_assets),
		(SELECT count(*) FROM baseline_categories), (SELECT count(*) FROM baseline_locations),
		(SELECT count(*) FROM baseline_inspections)`).Scan(&assets, &categories, &locations, &inspections); err != nil {
		return err
	}
	if assets != 76 || categories != 7 || locations != 8 || inspections != 68 {
		return fmt.Errorf("unexpected demonstration counts: %d assets, %d categories, %d locations and %d inspections", assets, categories, locations, inspections)
	}
	var invalidReferences bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pragma_foreign_key_check)`).Scan(&invalidReferences); err != nil {
		return err
	}
	if invalidReferences {
		return errors.New("the demonstration database has invalid references")
	}
	return sqlitex.Check(ctx, s.db)
}
