package store

import (
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestSeedCatalogueIsImmutable(t *testing.T) {
	testkit.SkipInMutationRun(t)
	st := open(t)
	var count int
	if err := st.db.QueryRow(`SELECT count(*) FROM baseline_assets`).Scan(&count); err != nil || count != 76 {
		t.Fatalf("seed catalogue has %d records, %v", count, err)
	}
	if _, err := st.db.Exec(`UPDATE baseline_assets SET retired = 1 WHERE id = 'SBSC-DGY-001'`); err == nil {
		t.Fatal("the seed catalogue allowed an update")
	}
}
