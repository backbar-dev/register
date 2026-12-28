package web

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"

	"github.com/backbar-dev/register/internal/config"
	"github.com/backbar-dev/register/internal/store"
)

func TestClubLettersUseFixedDemoEvents(t *testing.T) {
	f := fixture(t, nativeSite, demoDataset(t, generationAfter))
	db, err := sqlitex.Open(f.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, seed := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO loans(id,asset_id,borrower,recorded_by,notes,created_at,due_at,returned_at)
		  VALUES ('01KBP000000000000000000001','SBSC-DGY-001','member@example.com','admin@example.com','private note',
		         '2026-12-02T10:00:00Z','2026-12-10T10:00:00Z','2026-12-04T11:00:00Z')`, nil},
		{`INSERT INTO loans(id,asset_id,borrower,recorded_by,notes,created_at,due_at)
		  VALUES ('01KBP000000000000000000002','SBSC-DGY-001','someone@example.com','admin@example.com','outside loan',
		         '2026-12-03T10:00:00Z','2026-12-10T10:00:00Z')`, nil},
		{`INSERT INTO faults(id,asset_id,reporter,details,photo,created_at)
		  VALUES ('01KBP000000000000000000003','SBSC-DGY-001','member@example.com','private damage detail',X'010203','2026-12-05T10:00:00Z')`, nil},
		{`INSERT INTO faults(id,asset_id,reporter,details,created_at)
		  VALUES ('01KBP000000000000000000004','SBSC-DGY-001','someone@example.com','outside report','2026-12-06T10:00:00Z')`, nil},
	} {
		if _, err := db.ExecContext(t.Context(), seed.query, seed.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	srv, err := New(Deps{Config: config.Config{PublicURL: demoOrigin, Zone: f.zone}, Store: f.store, Site: nativeSite})
	if err != nil {
		t.Fatal(err)
	}
	letters, err := srv.clubLetters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(letters) != 6 {
		t.Fatalf("got %d letters, want six fixed-account events: %#v", len(letters), letters)
	}
	accounts := map[string]int{}
	kinds := map[string]int{}
	for _, letter := range letters {
		accounts[letter.Account]++
		kinds[letter.Kind]++
		if letter.Account != "member" && letter.Account != "admin" {
			t.Errorf("unexpected account label %q", letter.Account)
		}
		if letter.Kind != "loan" && letter.Kind != "returned" && letter.Kind != "damage" {
			t.Errorf("unexpected event kind %q", letter.Kind)
		}
		if letter.Record == "" || letter.Comment != "" || letter.At <= 0 || letter.Sample {
			t.Errorf("unsafe or incomplete event: %+v", letter)
		}
		joined := letter.Account + " " + letter.Kind + " " + letter.Record + " " + letter.Subject + " " + letter.Body
		for _, private := range []string{"member@example.com", "admin@example.com", "someone@example.com", "private note", "private damage detail", "outside loan", "outside report"} {
			if strings.Contains(joined, private) {
				t.Errorf("event exposed %q: %+v", private, letter)
			}
		}
		if !strings.Contains(letter.Subject, "Single-handed training dinghy 1") || !strings.Contains(letter.Subject, "SBSC-DGY-001") {
			t.Errorf("event does not use trusted baseline equipment identity: %+v", letter)
		}
	}
	if accounts["member"] != 3 || accounts["admin"] != 3 || kinds["loan"] != 2 || kinds["returned"] != 2 || kinds["damage"] != 2 {
		t.Fatalf("unexpected account and event mix: accounts=%v kinds=%v", accounts, kinds)
	}
	for i := 1; i < len(letters); i++ {
		if letters[i-1].At < letters[i].At {
			t.Fatalf("messages are not newest first: %+v", letters)
		}
	}
}

func TestClubLettersAreDemoOnlyBoundedAndResetAware(t *testing.T) {
	f := fixture(t, nativeSite)
	ordinary, err := New(Deps{Config: config.Config{PublicURL: origin, Zone: f.zone}, Store: f.store, Site: nativeSite})
	if err != nil {
		t.Fatal(err)
	}
	if letters, err := ordinary.clubLetters(context.Background()); err != nil || len(letters) != 0 {
		t.Fatalf("ordinary installation returned %d club letters, err %v", len(letters), err)
	}

	demo := fixture(t, nativeSite, demoDataset(t, generationAfter))
	db, err := sqlitex.Open(demo.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	for i := range 25 {
		id := fmt.Sprintf("01KBP000000000000000000%03d", i)
		at := time.Date(2026, 12, 1, 0, i, 0, 0, time.UTC).Format(time.RFC3339)
		if _, err := db.ExecContext(t.Context(), `INSERT INTO faults(id,asset_id,reporter,details,created_at) VALUES(?,?,?,?,?)`, id, "SBSC-DGY-001", "member@example.com", "Report", at); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	srv, err := New(Deps{Config: config.Config{PublicURL: demoOrigin, Zone: demo.zone}, Store: demo.store, Site: nativeSite})
	if err != nil {
		t.Fatal(err)
	}
	letters, err := srv.clubLetters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(letters) != 20 {
		t.Fatalf("got %d letters, want %d", len(letters), 20)
	}
	if letters[0].At != time.Date(2026, 12, 1, 0, 24, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("newest event has timestamp %d", letters[0].At)
	}
	accounts := map[string]bool{}
	for _, letter := range letters {
		accounts[letter.Account] = true
	}
	if !accounts["member"] || !accounts["admin"] {
		t.Fatalf("bounded list omitted a role despite available events: %v", accounts)
	}

	reset, err := sqlitex.Open(demo.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	checkMailReset(t, srv, func() {
		if _, err := reset.ExecContext(t.Context(), `UPDATE demo_generation SET value = ? WHERE id = 1`, generationBefore); err != nil {
			t.Fatal(err)
		}
	})
	if err := reset.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.clubLetters(context.Background()); !errors.Is(err, store.ErrDemoVisitEnded) {
		t.Fatalf("stale demo generation error = %v, want ErrDemoVisitEnded", err)
	}
}
