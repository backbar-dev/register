//go:build perf && (kitseed || kittest)

package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/backbar-dev/circuit/seed"
	"github.com/backbar-dev/circuit/sqlitex"

	"github.com/backbar-dev/register/internal/store"
)

func TestVersionedCatalogueCache(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "76-1.db")
	sidePath := filepath.Join(dir, "76-1.json")
	buildOrReuse := func(t *testing.T) {
		t.Helper()
		if err := run(ctx, "76", 1, dir, ""); err != nil {
			t.Fatal(err)
		}
	}
	buildOrReuse(t)
	dbBytes := read(t, dbPath)
	sideBytes := read(t, sidePath)
	var want sidecar
	if err := json.Unmarshal(sideBytes, &want); err != nil {
		t.Fatal(err)
	}
	plan := seed.DefaultPlan(catalogueSize)
	plan.Seed = 1
	migr, err := migrationsHash()
	if err != nil {
		t.Fatal(err)
	}
	check := func() bool { _, ok := reusable(ctx, dbPath, sidePath, "76", plan, migr); return ok }
	fixed := time.Unix(1000000000, 0)
	if err := os.Chtimes(dbPath, fixed, fixed); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sidePath, fixed, fixed); err != nil {
		t.Fatal(err)
	}
	buildOrReuse(t)
	for _, path := range []string{dbPath, sidePath} {
		info, err := os.Stat(path)
		if err != nil || !info.ModTime().Equal(fixed) {
			t.Fatalf("valid cache rewritten: %s %v", path, err)
		}
	}
	if !check() || !bytes.Equal(read(t, dbPath), dbBytes) || !bytes.Equal(read(t, sidePath), sideBytes) {
		t.Fatal("valid cache changed")
	}

	for _, name := range []string{"empty", "before catalogue migration", "changed catalogue", "changed migration ledger", "truncated", "missing", "incorrect sidecar checksum"} {
		t.Run(name, func(t *testing.T) {
			write(t, dbPath, dbBytes)
			write(t, sidePath, sideBytes)
			switch name {
			case "empty":
				write(t, dbPath, nil)
			case "before catalogue migration":
				if err := os.Remove(dbPath); err != nil {
					t.Fatal(err)
				}
				db, err := sqlitex.Open(dbPath)
				if err != nil {
					t.Fatal(err)
				}
				earlier := fstest.MapFS{}
				if err := fs.WalkDir(store.Migrations(), ".", func(n string, d fs.DirEntry, walkErr error) error {
					if walkErr != nil {
						return walkErr
					}
					if d.IsDir() || n == "0003_seed_catalogue.sql" {
						return nil
					}
					body, err := fs.ReadFile(store.Migrations(), n)
					if err != nil {
						return err
					}
					earlier[n] = &fstest.MapFile{Data: body}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				if err := sqlitex.Migrate(ctx, db, earlier); err != nil {
					t.Fatal(err)
				}
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			case "changed catalogue", "changed migration ledger":
				db, err := sqlitex.Open(dbPath)
				if err != nil {
					t.Fatal(err)
				}
				q := "UPDATE kit_migrations SET sha256='incorrect' WHERE name='0003_seed_catalogue.sql'"
				if name == "changed catalogue" {
					q = "DROP TRIGGER baseline_categories_no_update; UPDATE baseline_categories SET name='Changed fixture category' WHERE id='dinghy'"
				}
				if _, err := db.ExecContext(ctx, q); err != nil {
					t.Fatal(err)
				}
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			case "truncated":
				write(t, dbPath, dbBytes[:32])
			case "missing":
				if err := os.Remove(dbPath); err != nil {
					t.Fatal(err)
				}
			case "incorrect sidecar checksum":
				s := want
				s.Checksum = "sha256:incorrect"
				b, err := json.Marshal(s)
				if err != nil {
					t.Fatal(err)
				}
				write(t, sidePath, b)
			}
			var damaged []byte
			if name != "missing" {
				damaged = read(t, dbPath)
			}
			if check() {
				t.Fatal("damaged cache accepted")
			}
			if name == "missing" {
				if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
					t.Fatal("verification created the missing cache")
				}
			} else if !bytes.Equal(read(t, dbPath), damaged) {
				t.Fatal("verification changed the original")
			}
			buildOrReuse(t)
			if !check() || !bytes.Equal(read(t, sidePath), sideBytes) {
				t.Fatal("rebuild lost the canonical sidecar")
			}
		})
	}
	if err := run(ctx, "10000", 1, dir, ""); err == nil {
		t.Fatal("accepted a size other than the catalogue size")
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
