package web

import (
	"testing"

	"github.com/backbar-dev/register/internal/store"
)

func TestBoatDrawing(t *testing.T) {
	for _, c := range []struct {
		category, code string
		original       bool
		want           string
	}{
		{"dinghy", "SBSC-DGY-001", true, "single"},
		{"dinghy", "SBSC-DGY-011", true, "double"},
		{"dinghy", "SBSC-DGY-015", false, "dinghy"},
		{"keelboat", "", false, "keelboat"},
		{"rescue", "", false, "rescue"},
		{"shore", "", false, ""},
		{"shore", "SBSC-TRL-003", true, "trolley"},
		{"shore", "SBSC-TRL-003", false, ""},
		{"shore", "SBSC-XYZ-001", true, ""},
	} {
		if got := boatDrawing(store.Asset{CategoryID: c.category, Code: c.code, Baseline: c.original}); got != c.want {
			t.Errorf("%s: got %s, want %s", c.category, got, c.want)
		}
	}
}
