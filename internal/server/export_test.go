package server

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// exportNow is the time of the exports in the tests.
var exportNow = time.Date(2026, 12, 5, 14, 30, 0, 0, time.Local)

// landscapeLines returns the landscape as comparable lines: every element
// with type, key and each valid value that is not empty, every relation
// with type, from, to and its valid attributes. Origins, times and
// accounts are left out (the export leaves them out).
func landscapeLines(t *testing.T, r store.Repository) []string {
	t.Helper()
	var out []string
	testkit.View(t, r, func(tx store.Tx) error {
		prio, _ := tx.Sources()
		els, _ := tx.Elements()
		for _, e := range els {
			line := e.Type + " " + e.Key
			for _, a := range slices.Sorted(maps.Keys(e.Attrs)) {
				if v := model.ResolvedV(prio, e.Attrs, a); v != "" {
					line += fmt.Sprintf(" %s=%q", a, v)
				}
			}
			out = append(out, line)
		}
		rels, _ := tx.Relations()
		for _, rel := range rels {
			line := "rel " + rel.Type + " " + rel.From + " → " + rel.To
			for _, a := range slices.Sorted(maps.Keys(rel.Attrs)) {
				if v := model.ResolvedV(prio, rel.Attrs, a); v != "" {
					line += fmt.Sprintf(" %s=%q", a, v)
				}
			}
			out = append(out, line)
		}
		return nil
	})
	slices.Sort(out)
	return out
}

// exportOf exports the landscape of r in the language lng.
func exportOf(t *testing.T, r store.Repository, lng string) ([]byte, importer.ExportStats) {
	t.Helper()
	var b []byte
	var st importer.ExportStats
	testkit.View(t, r, func(tx store.Tx) (err error) {
		b, st, err = importer.Export(tx, lng, exportNow)
		return err
	})
	return b, st
}

// importExport reads an exported file into a new empty store the way the
// import wizard does with "all sheets": the sheets by their names, the
// columns by their headings (importer.Suggest), in the UI language lng.
func importExport(t *testing.T, data []byte, lng string) (store.Repository, importer.BatchResult, int) {
	t.Helper()
	sheets, err := importer.ReadSheets("ausfuhr.xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	var items []importer.BatchItem
	for _, sh := range sheets {
		if tg := importer.GuessTarget(sh.Name); tg != "" {
			items = append(items, importer.BatchItem{Sheet: sh.Name, Target: tg})
		}
	}
	dst := testkit.NewRepo(t)
	var res importer.BatchResult
	testkit.Update(t, dst, func(tx store.Tx) (err error) {
		res, err = importer.ApplyBatch(tx, importer.BatchRequest{Source: "ausfuhr", Priority: 50, MayDecide: true, Items: items, Atomic: true, Lang: lng},
			"ausfuhr.xlsx", sheets, testkit.Act(exportNow), true)
		return err
	})
	return dst, res, len(sheets)
}

// diffLines returns the lines only in a and only in b.
func diffLines(a, b []string) (onlyA, onlyB []string) {
	inB := map[string]bool{}
	for _, l := range b {
		inB[l] = true
	}
	inA := map[string]bool{}
	for _, l := range a {
		inA[l] = true
		if !inB[l] {
			onlyA = append(onlyA, l)
		}
	}
	for _, l := range b {
		if !inA[l] {
			onlyB = append(onlyB, l)
		}
	}
	return onlyA, onlyB
}

// TestExportRoundTrip: an export imported again into an empty store gives the
// same elements with the same valid values and the same relations with their
// attributes: Nordwind, Nordwind with organisation units and stakeholders, and
// the landscape with later successors, exported in German and English and
// imported in the UI of the same and of the other language. With -short three
// of the twelve round trips: Nordwind with everything in both directions
// between the languages, the later landscape in German.
func TestExportRoundTrip(t *testing.T) {
	full := testkit.FullImport(t)
	testkit.FBImport(t, full)
	testkit.SHImport(t, full)
	for name, src := range map[string]store.Repository{
		"Nordwind":            testkit.FullImport(t),
		"Nordwind mit Zusatz": full,
		"Nordwind später":     laterLandscape(t),
	} {
		want := landscapeLines(t, src)
		if len(want) < 100 {
			t.Fatalf("%s: only %d lines", name, len(want))
		}
		for _, lng := range [][2]string{{"de", "de"}, {"en", "en"}, {"de", "en"}, {"en", "de"}} {
			if testing.Short() && !(name == "Nordwind mit Zusatz" && lng[0] != lng[1]) && !(name == "Nordwind später" && lng == [2]string{"de", "de"}) {
				continue
			}
			data, st := exportOf(t, src, lng[0])
			dst, res, nSheets := importExport(t, data, lng[1])
			if nSheets != len(model.Types)+2 || len(res.Sheets) != len(model.Types)+1 {
				t.Errorf("%s %v: %d sheets, %d imported", name, lng, nSheets, len(res.Sheets))
			}
			if res.Errors > 0 || len(res.Warnings) > 0 {
				for _, s := range res.Sheets {
					for _, d := range s.Result.Details {
						if d.Status == model.WriteError {
							t.Errorf("%s %v: %s row %d: %s", name, lng, s.Sheet, d.Row, d.Message)
						}
					}
				}
				t.Errorf("%s %v: %d errors, warnings %v", name, lng, res.Errors, res.Warnings)
			}
			got := landscapeLines(t, dst)
			onlyWant, onlyGot := diffLines(want, got)
			for _, l := range onlyWant {
				t.Errorf("%s %v: lost: %s", name, lng, l)
			}
			for _, l := range onlyGot {
				t.Errorf("%s %v: new: %s", name, lng, l)
			}
			els, rels, _ := testkit.Counts(t, src)
			if st.Elements != els || st.Relations != rels {
				t.Errorf("%s %v: numbers %+v, store %d %d", name, lng, st, els, rels)
			}
		}
	}
}

// TestExportValues: values that a spreadsheet likes to change come back as
// they were: a formula sign, leading zeros, a date in a text field, quotes
// and umlauts, a line break, a key with the marker of the sample rows, an
// empty field; dates and numbers as real cells.
func TestExportValues(t *testing.T) {
	src := testkit.NewRepo(t)
	at := exportNow
	val := func(v string) []model.Value { return []model.Value{{V: v, Source: model.ManualSource, At: at}} }
	testkit.Update(t, src, func(tx store.Tx) error {
		for _, e := range []*model.Element{
			{Key: "A-BSP-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{
				model.AttrName: val("=SUMME(A1)"), model.AttrVersion: val("007"), model.AttrResponsible: val("2026-01-01"),
				model.AttrVendor: val("„Müller & Söhne“ <GmbH>"), model.AttrBusinessPurpose: val("Zeile 1\nZeile 2"),
				model.AttrVendorSupportUntil: val("2027-03-31"), model.AttrCriticality: val(model.CritBusinessCritical)}},
			{Key: "F-1", Type: model.TypeCapability, Attrs: map[string][]model.Value{model.AttrName: val("Fähigkeit"), model.AttrMaturity: val("3")}},
		} {
			if err := tx.PutElement(e); err != nil {
				return err
			}
		}
		return tx.PutRelation(&model.Relation{ID: "supports|A-BSP-1|F-1", Type: model.RelSupports, From: "A-BSP-1", To: "F-1",
			Attrs: map[string][]model.Value{}, CreatedBySource: model.ManualSource})
	})
	want := landscapeLines(t, src)
	data, _ := exportOf(t, src, "de")
	dst, res, _ := importExport(t, data, "de")
	got := landscapeLines(t, dst)
	if a, b := diffLines(want, got); len(a)+len(b) > 0 || res.Errors > 0 {
		t.Errorf("values changed:\nlost %q\nnew  %q\n%+v", a, b, res.Sheets)
	}
	sheets, _ := importer.ReadSheets("x.xlsx", data)
	apps := testkit.SheetByName(sheets, "Anwendungssysteme")
	if len(apps.Rows) != 2 || apps.Rows[1][0] != "A-BSP-1" {
		t.Fatalf("sheet of applications: %q", apps.Rows)
	}
	raw := string(data)
	if strings.Contains(raw, "<f>") {
		t.Error("the file holds a formula")
	}
}
