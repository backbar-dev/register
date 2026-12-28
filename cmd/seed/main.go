//go:build perf && (kitseed || kittest)

// Command seed builds a deterministic dataset for make perf (make seed;
// docs/PERFORMANCE.md, "Seeded data"). Build it with the perf and kitseed tags.
//
//	go run -tags perf,kitseed ./cmd/seed -size 76 [-seed 1] [-dir perf/data] [-facts FILE]
//
// The pinned performance runner moves one database into its sandbox, so this
// dataset is the app's versioned 76-asset catalogue, including its history.
// The query-plan test seeds longer histories separately.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/backbar-dev/circuit/seed"

	"github.com/backbar-dev/register/internal/store"
)

// schema names the sidecar's format.
const schema = "backbar.dataset/1"

const catalogueSize = 76

// sidecar is <size>-<seed>.json.
type sidecar struct {
	Schema     string `json:"schema"`
	Name       string `json:"name"`
	Size       int    `json:"size"`
	Seed       uint64 `json:"seed"`
	Method     string `json:"method"`
	Checksum   string `json:"checksum"`
	Migrations string `json:"migrations"`
}

func main() {
	size := flag.String("size", "", "the catalogue dataset size (76)")
	seedN := flag.Uint64("seed", 1, "the plan's seed")
	dir := flag.String("dir", "perf/data", "where the dataset is kept")
	facts := flag.String("facts", "", "a make perf facts file to append the dataset's facts to")
	flag.Parse()
	if err := run(context.Background(), *size, *seedN, *dir, *facts); err != nil {
		fmt.Fprintln(os.Stderr, "make seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, size string, seedN uint64, dir, factsPath string) error {
	n, err := seed.ParseSize(size)
	if err != nil {
		return err
	}
	if n != catalogueSize {
		return fmt.Errorf("the versioned catalogue has exactly %d assets", catalogueSize)
	}
	name := strings.ToLower(size)
	plan := seed.DefaultPlan(n)
	plan.Seed = seedN
	base := filepath.Join(dir, fmt.Sprintf("%s-%d", name, seedN))
	dbPath, sidePath := base+".db", base+".json"

	migr, err := migrationsHash()
	if err != nil {
		return err
	}
	side, ok := reusable(ctx, dbPath, sidePath, name, plan, migr)
	if ok {
		fmt.Printf("The dataset %s is up to date: %s\n", name, dbPath)
	} else {
		if side, err = build(ctx, dir, dbPath, sidePath, name, plan, migr); err != nil {
			return err
		}
		fmt.Printf("Built the dataset %s (%d assets, %s): %s\n", name, plan.Size, side.Method, dbPath)
	}
	if factsPath != "" {
		f, err := os.OpenFile(factsPath, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			return err
		}
		fmt.Fprintf(f, "dataset=%s\ndataset_size=%d\ndataset_seed=%d\ndataset_method=%s\ndataset_checksum=%s\n",
			side.Name, side.Size, side.Seed, side.Method, side.Checksum)
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// migrationsHash is a hash of the app's migration files in name order, so a
// dataset built before a migration changed is rebuilt.
func migrationsHash() (string, error) {
	fsys := store.Migrations()
	var names []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	h := sha256.New()
	var l [8]byte
	for _, p := range names {
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return "", err
		}
		for _, part := range [][]byte{[]byte(p), b} {
			binary.BigEndian.PutUint64(l[:], uint64(len(part)))
			h.Write(l[:])
			h.Write(part)
		}
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// reusable reports whether the cached dataset matches the plan, the
// migrations and its own sidecar. The check reads a copy, so the cache is
// never touched.
func reusable(ctx context.Context, dbPath, sidePath, name string, plan seed.Plan, migr string) (sidecar, bool) {
	var s sidecar
	b, err := os.ReadFile(sidePath)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return s, false
	}
	if s.Schema != schema || s.Name != name || s.Size != plan.Size || s.Seed != plan.Seed || s.Migrations != migr || s.Method != method(plan) {
		return s, false
	}
	f, err := os.Open(dbPath)
	if err != nil {
		return s, false
	}
	sum, err := store.CheckCatalogueSnapshot(ctx, f)
	return s, errors.Join(err, f.Close()) == nil && sum == s.Checksum
}

func method(seed.Plan) string { return "versioned-catalogue" }

// build makes the dataset in a temporary file beside the cache and moves it
// into place, then writes the sidecar.
func build(ctx context.Context, dir, dbPath, sidePath, name string, plan seed.Plan, migr string) (sidecar, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return sidecar{}, err
	}
	_ = os.Remove(sidePath)
	tmp, err := os.MkdirTemp(dir, ".build-")
	if err != nil {
		return sidecar{}, err
	}
	defer os.RemoveAll(tmp)
	work := filepath.Join(tmp, "data.db")

	m := method(plan)
	st, err := store.Open(ctx, work)
	if err != nil {
		return sidecar{}, err
	}
	sum, err := st.CatalogueChecksum(ctx)
	if err = errors.Join(err, st.Close()); err != nil {
		return sidecar{}, err
	}
	for _, ext := range []string{"-wal", "-shm"} {
		_ = os.Remove(work + ext)
		_ = os.Remove(dbPath + ext)
	}
	if err := os.Rename(work, dbPath); err != nil {
		return sidecar{}, err
	}
	s := sidecar{Schema: schema, Name: name, Size: plan.Size, Seed: plan.Seed, Method: m, Checksum: sum, Migrations: migr}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return sidecar{}, err
	}
	if err := os.WriteFile(sidePath+".tmp", append(b, '\n'), 0o644); err != nil {
		return sidecar{}, err
	}
	if err := os.Rename(sidePath+".tmp", sidePath); err != nil {
		return sidecar{}, err
	}
	// The cache must pass the same check a later run makes, or it is not
	// complete (for example, a WAL that was not checkpointed into the file).
	if _, ok := reusable(ctx, dbPath, sidePath, name, plan, migr); !ok {
		_ = os.Remove(sidePath)
		return sidecar{}, errors.New("the dataset does not match its own checksum after it was built")
	}
	return s, nil
}
