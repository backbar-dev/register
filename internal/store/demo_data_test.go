package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareDemoData(t *testing.T) {
	var previousGeneration string
	for range 2 {
		dir := t.TempDir()
		path := filepath.Join(dir, "register.db")
		if err := PrepareDemoData(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "register.db" {
			t.Fatalf("prepared directory contains %v, error %v", entries, err)
		}
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := PrepareDemoData(t.Context(), path); err == nil {
			t.Fatal("prepared over an existing database")
		}
		if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
			t.Fatalf("refused preparation changed the database, error %v", err)
		}

		st, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := st.Close(); err != nil {
				t.Error(err)
			}
		})
		if err := st.Ready(t.Context()); err != nil {
			t.Fatal(err)
		}
		demo, err := st.ForDemo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if demo.DemoGeneration() == previousGeneration {
			t.Fatal("preparation reused a generation")
		}
		previousGeneration = demo.DemoGeneration()
		var count int
		if err := st.db.QueryRow(`SELECT count(*) FROM baseline_assets`).Scan(&count); err != nil || count != 76 {
			t.Fatalf("prepared catalogue has %d assets, error %v", count, err)
		}
		var occurredAt string
		if err := st.db.QueryRow(`SELECT occurred_at FROM baseline_inspections WHERE id = 'seed-SBSC-DGY-001'`).Scan(&occurredAt); err != nil || occurredAt != "2026-09-13T01:00:00Z" {
			t.Fatalf("prepared inspection has date %q, error %v", occurredAt, err)
		}
		if _, err := st.db.Exec(`UPDATE baseline_inspections SET occurred_at = occurred_at`); err == nil {
			t.Fatal("prepared catalogue allowed an inspection update")
		}
	}
}

func TestPrepareDemoDataRefusesUnsafePath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"relative.db", dir + "/./app.db", dir + "/app.db?mode=memory", dir + "/app%2f.db", dir + "/app#1.db"} {
		if err := PrepareDemoData(t.Context(), name); err == nil || !strings.Contains(err.Error(), "SQLITE_PATH") {
			t.Errorf("SQLITE_PATH %q returned %v, want a path error", name, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("after rejecting paths, directory contained %v, error %v", entries, err)
	}
}

func TestPrepareDemoDataCleansUpAfterCancellation(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := PrepareDemoData(ctx, filepath.Join(dir, "app.db")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled preparation returned %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("after cancellation, directory contained %v, error %v", entries, err)
	}
}
