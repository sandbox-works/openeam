package server

import (
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// Warning about the order for the relations sheet.

func orderWarnings(ws []string) []string {
	var out []string
	for _, w := range ws {
		if strings.Contains(w, "weder im Bestand noch in diesem Import") {
			out = append(out, w)
		}
	}
	return out
}

// (a) Business units file without the main file: a warning instead of only single
// errors, sheet by sheet and with all sheets at once.
func TestOrderWarningWithoutMainFile(t *testing.T) {
	r := testkit.NewRepo(t)
	sh := testkit.LoadSheets(t, "nordwind-fachbereiche.xlsx")
	testkit.ImportSheet(t, r, testkit.SheetByName(sh, "Organisationseinheiten"), "business_unit", "excel", 50)
	res := preview(t, r, testkit.SheetByName(sh, "Beziehungen"), "relations")
	if res.Errors != 11 {
		t.Errorf("want 11 errors, found %d", res.Errors)
	}
	w := orderWarnings(res.Warnings)
	if len(w) != 1 {
		t.Fatalf("want one warning about the order, found %q", res.Warnings)
	}
	for _, s := range []string{"zuerst die Elemente", "A-005", "Hauptdatei"} {
		if !strings.Contains(w[0], s) {
			t.Errorf("warning without %q: %s", s, w[0])
		}
	}
	if strings.Contains(w[0], "FB-") {
		t.Errorf("business units are in the data and do not belong in the warning: %s", w[0])
	}

	// All sheets at once, without the main file: the business units come from
	// the same import, the capabilities and applications are still missing.
	b := batchPreview(t, testkit.NewRepo(t), "nordwind-fachbereiche.xlsx")
	var got []string
	for _, s := range b.Sheets {
		got = append(got, orderWarnings(s.Result.Warnings)...)
	}
	if len(got) != 1 {
		t.Errorf("all sheets without main file: want one warning, found %q", got)
	}

	// only the relations sheet on an empty data set: the business units are missing too
	res = preview(t, testkit.NewRepo(t), testkit.SheetByName(sh, "Beziehungen"), "relations")
	if len(orderWarnings(res.Warnings)) != 1 {
		t.Errorf("empty data set: want one warning, found %q", res.Warnings)
	}
}

// (b) Keys known: no warning.
func TestOrderNoWarningAfterMainFile(t *testing.T) {
	r := testkit.FullImport(t)
	sh := testkit.LoadSheets(t, "nordwind-fachbereiche.xlsx")
	testkit.ImportSheet(t, r, testkit.SheetByName(sh, "Organisationseinheiten"), "business_unit", "excel", 50)
	res := preview(t, r, testkit.SheetByName(sh, "Beziehungen"), "relations")
	if res.Errors != 0 || len(res.Warnings) != 0 {
		t.Errorf("after the main file: errors %d, warnings %q", res.Errors, res.Warnings)
	}
	// relations of the main file a second time: everything known
	res = preview(t, r, testkit.SheetByName(testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx"), "Beziehungen"), "relations")
	if len(res.Warnings) != 0 {
		t.Errorf("relations of the main file: unexpected warning %q", res.Warnings)
	}
}

// (c) All sheets at once: elements of the other sheets of the same file
// count as ‘in this import’. Main file on an empty data set and
// business units file after the main file: no warning.
func TestOrderAllSheetsAtOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		r    store.Repository
		file string
	}{
		{"Hauptdatei auf leerer Datenbasis", testkit.NewRepo(t), "nordwind-beispieldaten.xlsx"},
		{"Fachbereiche nach der Hauptdatei", testkit.FullImport(t), "nordwind-fachbereiche.xlsx"},
	} {
		b := batchPreview(t, c.r, c.file)
		for _, s := range b.Sheets {
			if len(s.Result.Warnings) > 0 || s.Result.Errors > 0 {
				t.Errorf("%s, sheet %s: errors %d, warnings %q", c.name, s.Sheet, s.Result.Errors, s.Result.Warnings)
			}
		}
	}
}

// Rejected element rows of the same import count as present: the
// row's message names them, a warning about the order would be wrong.
func TestOrderRejectedCount(t *testing.T) {
	r := testkit.NewRepo(t)
	up := &Upload{Filename: "x.xlsx", Sheets: []importer.Sheet{
		{Name: "Anwendungssysteme", Rows: [][]string{{"Kennung", "name", "criticality"},
			{"A-1", "Eins", "kritisch"}, {"A-2", "Zwei", "kritisch"}, {"A-3", "Drei", ""}}},
		{Name: "Beziehungen", Rows: [][]string{{"relation_type", "from", "to"},
			{"tauscht Daten mit", "A-1", "A-2"}, {"tauscht Daten mit", "A-2", "A-3"}}},
	}}
	var res importer.BatchResult
	err := r.Preview(func(tx store.Tx) (err error) {
		res, err = importer.ApplyBatch(tx, importer.BatchRequest{Source: "excel", Priority: 50, Items: []importer.BatchItem{
			{Sheet: "Anwendungssysteme", Target: "application"}, {Sheet: "Beziehungen", Target: "relations"}}}, up.Filename, up.Sheets, testkit.Act(time.Now()), false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Sheets {
		if len(orderWarnings(s.Result.Warnings)) > 0 {
			t.Errorf("sheet %s: unexpected warning %q", s.Sheet, s.Result.Warnings)
		}
	}
}

// Sheet names for business units: not „Organisation“.
func TestSheetNamesBusinessUnits(t *testing.T) {
	for name, want := range map[string]string{
		"Fachbereiche": "business_unit", "Organisationseinheiten": "business_unit", "Abteilungen": "business_unit",
		"abteilungen": "business_unit", " Organisationseinheiten ": "business_unit", "Organisation": "",
		"Organisationen": "", "Organization": "", "Organizations": "", "Organization units": "business_unit", "Business units": "business_unit",
	} {
		if got := importer.GuessTarget(name); got != want {
			t.Errorf("sheet ‘%s’: %q, want %q", name, got, want)
		}
	}
}

// Sheet „Organisation“: not recognised, but the preview says what to call it.
// Other names without a hint.
func TestSheetOrganisationHint(t *testing.T) {
	fb := testkit.SheetByName(testkit.LoadSheets(t, "nordwind-fachbereiche.xlsx"), "Organisationseinheiten")
	org := importer.Sheet{Name: "Organisation", Rows: fb.Rows}
	up := &Upload{Filename: "x.xlsx", Sheets: append(testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx"), org)}
	var items []importer.BatchItem
	for _, sh := range up.Sheets {
		if tg := importer.GuessTarget(sh.Name); tg != "" {
			items = append(items, importer.BatchItem{Sheet: sh.Name, Target: tg})
		}
	}
	run := func(items []importer.BatchItem) importer.BatchResult {
		var res importer.BatchResult
		if err := testkit.NewRepo(t).Preview(func(tx store.Tx) (err error) {
			res, err = importer.ApplyBatch(tx, importer.BatchRequest{Source: "excel", Priority: 50, Items: items}, up.Filename, up.Sheets, testkit.Act(time.Now()), false)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := run(items)
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "„Organisation“ wird nicht als Organisationseinheiten erkannt") ||
		!strings.Contains(res.Warnings[0], "„Organisationseinheiten“, „Fachbereiche“ oder „Abteilungen“") || !strings.Contains(res.Warnings[0], "nicht übernommen") {
		t.Errorf("hint for sheet Organisation: %q", res.Warnings)
	}
	// chosen as business units by hand: no hint
	res = run(append(items, importer.BatchItem{Sheet: "Organisation", Target: "business_unit"}))
	if len(res.Warnings) != 0 || res.Errors != 0 {
		t.Errorf("Organisation chosen as business units: warnings %q, errors %d", res.Warnings, res.Errors)
	}
	// single sheet with the wrong choice: hint in the preview
	if w := preview(t, testkit.NewRepo(t), org, "application").Warnings; len(w) == 0 || !strings.Contains(w[0], "Organisationseinheiten") {
		t.Errorf("single sheet Organisation as applications: %q", w)
	}
	if w := preview(t, testkit.NewRepo(t), org, "business_unit").Warnings; len(w) != 0 {
		t.Errorf("single sheet Organisation as business units: %q", w)
	}
	for _, name := range []string{"Fachbereiche", "Abteilungen", "Organisationseinheiten", "Organization units", "Anwendungssysteme", "Hinweise"} {
		if h := importer.SheetNameHint(name, false); h != nil {
			t.Errorf("sheet %s: unexpected hint %q", name, h.In(lang.Default))
		}
	}
}
