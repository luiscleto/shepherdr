package access

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSideCases asks today's Shepherdr every recorded case again and writes the
// names of those that it accepted when they were recorded and refuses now.
func TestSideCases(t *testing.T) {
	folder := filepath.Join(os.Getenv("ORACLE_OUT"), "passkeys")
	var out strings.Builder
	out.WriteString("case\n")
	refused := 0
	for _, row := range readSampleTable(t, filepath.Join(folder, "cases.tsv")) {
		state, err := os.ReadFile(filepath.Join(folder, "states", row[2]+".json"))
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.Parse(time.RFC3339Nano, row[4])
		if err != nil {
			t.Fatal(err)
		}
		got, _ := answer(t, state, sample{name: row[0], kind: row[1], invitation: row[3], now: now, challenge: row[5], body: row[6]})
		switch {
		case got.answer == row[7] && got.credential == row[9]:
		case row[7] == "accepted" && got.answer != "accepted":
			refused++
			fmt.Fprintf(&out, "%s\n", row[0])
		default:
			t.Errorf("%s: %+v, recorded %q", row[0], got, row[7:])
		}
	}
	t.Logf("%d accepted cases are refused now", refused)
	if err := os.WriteFile(os.Getenv("SIDE_OUT"), []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
