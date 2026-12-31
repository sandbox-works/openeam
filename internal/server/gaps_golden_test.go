package server

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// writeGapGolden: go test -run TestGapsCurrentStateUnchanged ./internal/server -args -write-gap-golden
var writeGapGolden = flag.Bool("write-gap-golden", false, "rewrite testdata/gaps/current-state.txt")

// gapGoldenLines writes the gap analysis and the map marks of the current
// state as one line per entry, in the order of the report.
func gapGoldenLines(t *testing.T, r store.Repository, name, lng, day string, lead int) []string {
	t.Helper()
	var out []string
	head := fmt.Sprintf("%s %s %s lead %d", name, lng, day, lead)
	testkit.View(t, r, func(tx store.Tx) error {
		rep, err := analysis.Gaps(tx, lng, day, lead)
		if err != nil {
			return err
		}
		out = append(out, fmt.Sprintf("%s | total %d | high %d medium %d low %d", head, rep.Total,
			rep.BySeverity["high"], rep.BySeverity["medium"], rep.BySeverity["low"]))
		for _, k := range rep.Kinds {
			out = append(out, fmt.Sprintf("%s | kind %d %s | %s | %s | %v", head, k.No, k.ID, k.Title, k.Rule, k.BySeverity))
			for _, g := range k.Items {
				line := fmt.Sprintf("%s | %s | %s | %s | %s | %s | %s | %s", head, k.ID, g.Key, g.Name, g.Type, g.Severity, g.Attr, g.Text)
				if g.Winner != nil {
					line += fmt.Sprintf(" | winner %s %s %d", g.Winner.V, g.Winner.Source, g.Winner.Prio)
				}
				for _, o := range g.Others {
					line += fmt.Sprintf(" | other %s %s %d", o.V, o.Source, o.Prio)
				}
				out = append(out, line)
			}
		}
		marks, err := analysis.MapMarks(tx, lng, day, lead)
		if err != nil {
			return err
		}
		var ml []string
		for k, m := range marks {
			line := head + " | mark " + k
			if m.Support != nil {
				line += " | support " + m.Support.Status + " " + m.Support.Date
			}
			if m.Action != "" {
				line += " | action " + m.Action
			}
			for _, g := range m.Gaps {
				line += " | gap " + g
			}
			ml = append(ml, line)
		}
		sort.Strings(ml)
		out = append(out, ml...)
		return nil
	})
	return out
}

// TestGapsCurrentStateUnchanged compares the gap analysis of the current state
// line by line with the recorded result (testdata/gaps/current-state.txt):
// Gaps takes a finished picture, its result for the current state must stay
// the same.
func TestGapsCurrentStateUnchanged(t *testing.T) {
	nordwind := testkit.FullImport(t)
	withUnits := testkit.FullImport(t)
	testkit.FBImport(t, withUnits)
	withStakeholders := testkit.FullImport(t)
	testkit.FBImport(t, withStakeholders)
	testkit.SHImport(t, withStakeholders)
	later := laterLandscape(t)
	var got []string
	for _, d := range []struct {
		name string
		r    store.Repository
	}{{"Nordwind", nordwind}, {"Nordwind+units", withUnits}, {"Nordwind+stakeholders", withStakeholders}, {"Nordwind+later", later}} {
		for _, lng := range []string{"de", "en"} {
			for _, day := range []string{"2026-11-07", "2027-02-01", "2028-06-30"} {
				for _, lead := range []int{12, 26} {
					got = append(got, gapGoldenLines(t, d.r, d.name, lng, day, lead)...)
				}
			}
		}
	}
	path := testkit.Path(t, "testdata", "gaps", "current-state.txt")
	text := strings.Join(got, "\n") + "\n"
	if *writeGapGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(want) != len(got) {
		t.Errorf("%d lines, expected %d", len(got), len(want))
	}
	for i := 0; i < len(want) && i < len(got); i++ {
		if want[i] != got[i] {
			t.Errorf("line %d:\n got  %s\n want %s", i+1, got[i], want[i])
			break
		}
	}
}
