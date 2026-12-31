package server

import (
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// preview runs a single import as a preview only (nothing is stored).
func preview(t *testing.T, r store.Repository, sh importer.Sheet, target string) importer.Result {
	t.Helper()
	var res importer.Result
	err := r.Preview(func(tx store.Tx) error {
		sg, err := importer.Suggest(tx, target, testkit.HeadersOf(sh.Rows))
		if err != nil {
			return err
		}
		res, err = importer.Apply(tx, importer.Request{Sheet: sh.Name, Target: target, KeyColumn: sg.KeyColumn,
			Mapping: sg.Mapping, Source: "test", Priority: 50, MayDecide: true}, sh.Rows, time.Now())
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", sh.Name, err)
	}
	return res
}

func batchPreview(t *testing.T, r store.Repository, file string) importer.BatchResult {
	t.Helper()
	sheets := testkit.LoadSheets(t, file)
	up := &Upload{Filename: file, Sheets: sheets}
	var items []importer.BatchItem
	for _, sh := range sheets {
		if tg := importer.GuessTarget(sh.Name); tg != "" {
			items = append(items, importer.BatchItem{Sheet: sh.Name, Target: tg})
		}
	}
	var res importer.BatchResult
	err := r.Preview(func(tx store.Tx) (err error) {
		res, err = importer.ApplyBatch(tx, importer.BatchRequest{Source: "excel", Priority: 50, MayDecide: true, Items: items}, up.Filename, up.Sheets, testkit.Act(time.Now()), false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// Regular flow: main file into an empty data set, then the monitoring list
// as an update, as an administrator. No warning.
func TestImportWarningRegular(t *testing.T) {
	var s store.Repository = testkit.NewRepo(t)
	res := batchPreview(t, s, "nordwind-beispieldaten.xlsx")
	if len(res.Sheets) != 9 {
		t.Fatalf("want 9 sheets, found %d", len(res.Sheets))
	}
	for _, sh := range res.Sheets {
		if len(sh.Result.Warnings) > 0 {
			t.Errorf("sheet %s: unexpected warning %v", sh.Sheet, sh.Result.Warnings)
		}
	}
	// also each sheet on its own as the first sheet on an empty data set
	for _, sh := range testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx") {
		if tg := importer.GuessTarget(sh.Name); tg != "" && tg != "relations" {
			if w := preview(t, testkit.NewRepo(t), sh, tg).Warnings; len(w) > 0 {
				t.Errorf("sheet %s on its own: unexpected warning %v", sh.Name, w)
			}
		}
	}
	s = testkit.FullImport(t)
	csv := testkit.LoadSheets(t, "quelle-monitoring.csv")[0]
	if w := preview(t, s, csv, "update").Warnings; len(w) > 0 {
		t.Errorf("monitoring after main file: unexpected warning %v", w)
	}
	// multi-sheet import a second time (data set full): no warning either
	for _, sh := range batchPreview(t, s, "nordwind-beispieldaten.xlsx").Sheets {
		if len(sh.Result.Warnings) > 0 {
			t.Errorf("second run, sheet %s: %v", sh.Sheet, sh.Result.Warnings)
		}
	}
}

// Trap (a): monitoring list before the main file, type applications.
func TestImportWarningEmptyData(t *testing.T) {
	s := testkit.NewRepo(t)
	csv := testkit.LoadSheets(t, "quelle-monitoring.csv")[0]
	res := preview(t, s, csv, "application")
	if res.New != 9 {
		t.Fatalf("preview: %d new, want 9", res.New)
	}
	if len(res.Warnings) != 1 {
		t.Fatalf("want one warning, found %v", res.Warnings)
	}
	w := res.Warnings[0]
	for _, part := range []string{"Es gibt noch keine Elemente", "„Betriebssystem und Version“ (gehört zum Typ „IT-Systeme“)",
		"9 neue Elemente vom Typ „Anwendungssysteme“", "zuerst die Hauptdatei", "Vorhandene Elemente aktualisieren"} {
		if !strings.Contains(w, part) {
			t.Errorf("warning without %q: %s", part, w)
		}
	}
	// the warning does not block: applying is possible
	res = testkit.ImportSheet(t, s, csv, "application", "monitoring", 80)
	if res.New != 9 || len(res.Warnings) != 1 {
		t.Errorf("apply: %d new, warnings %v", res.New, res.Warnings)
	}
}

// Trap (b): keys match another type.
func TestImportWarningKeys(t *testing.T) {
	s := testkit.FullImport(t)
	rows := [][]string{
		{"Kennung", "name"},
		{"I-101", "Server A"}, {"I-102", "Server B"}, {"I-103", "Server C"}, {"A-101", "Anwendung"},
	}
	w := preview(t, s, importer.Sheet{Name: "Liste", Rows: rows}, "application").Warnings
	if len(w) != 1 || !strings.Contains(w[0], "3 von 4 Kennungen") || !strings.Contains(w[0], "3 mit „I-“ (IT-Systeme)") ||
		!strings.Contains(w[0], "Gewählt ist „Anwendungssysteme“") {
		t.Errorf("warning: %v", w)
	}
	// right type: no warning
	if w := preview(t, s, importer.Sheet{Name: "Liste", Rows: rows}, "it_system").Warnings; len(w) != 0 {
		t.Errorf("type IT systems: %v", w)
	}
	// exactly half foreign: not yet suspicious
	half := [][]string{{"Kennung", "name"}, {"I-201", "x"}, {"A-201", "y"}}
	if w := preview(t, s, importer.Sheet{Name: "Liste", Rows: half}, "application").Warnings; len(w) != 0 {
		t.Errorf("half: %v", w)
	}
	// own prefixes from the existing data count: "APP-" is an IT system prefix here
	testkit.Update(t, s, func(tx store.Tx) error {
		for _, k := range []string{"APP-1", "APP-2"} {
			if err := maintenance.CreateElement(tx, "it_system", k, k, testkit.Act(time.Now())); err != nil {
				return err
			}
		}
		return nil
	})
	own := [][]string{{"Kennung", "name"}, {"APP-3", "x"}, {"APP-4", "y"}}
	if w := preview(t, s, importer.Sheet{Name: "Liste", Rows: own}, "application").Warnings; len(w) != 1 {
		t.Errorf("own prefixes: %v", w)
	}
	// unknown prefixes are not suspicious
	unk := [][]string{{"Kennung", "name"}, {"X-1", "x"}, {"X-2", "y"}}
	if w := preview(t, s, importer.Sheet{Name: "Liste", Rows: unk}, "application").Warnings; len(w) != 0 {
		t.Errorf("unknown prefixes: %v", w)
	}
}
