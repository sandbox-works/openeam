package testkit

import (
	"os"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// Helpers with import. The tests in package importer therefore do not use
// testkit (cycle); they have their own small helpers.

// LoadSheets reads a file from testdata/ in the root folder.
func LoadSheets(t *testing.T, name string) []importer.Sheet {
	t.Helper()
	b, err := os.ReadFile(Path(t, "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	sh, err := importer.ReadSheets(name, b)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// SheetByName returns the sheet with this name, otherwise an empty one.
func SheetByName(sh []importer.Sheet, name string) importer.Sheet {
	for _, s := range sh {
		if s.Name == name {
			return s
		}
	}
	return importer.Sheet{}
}

// HeadersOf returns the header row of a sheet, without surrounding spaces.
func HeadersOf(rows [][]string) []string {
	var h []string
	for _, c := range rows[0] {
		h = append(h, model.Trim(c))
	}
	return h
}

// ImportSheet imports a sheet with the suggested mapping, as an administrator
// (including the portfolio decision).
func ImportSheet(t *testing.T, r store.Repository, sh importer.Sheet, target, source string, prio int) importer.Result {
	t.Helper()
	var res importer.Result
	err := r.Update(func(tx store.Tx) error {
		sg, err := importer.Suggest(tx, target, HeadersOf(sh.Rows))
		if err != nil {
			return err
		}
		res, err = importer.Apply(tx, importer.Request{Sheet: sh.Name, Target: target, KeyColumn: sg.KeyColumn,
			Mapping: sg.Mapping, Source: source, Priority: prio, MayDecide: true}, sh.Rows, time.Now())
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", sh.Name, err)
	}
	return res
}

// FullImport reads the main Nordwind file (testdata/nordwind-beispieldaten.xlsx)
// into a new store. With -short (SQLite) the store is a copy of a database
// into which this test process imported the file once (template).
func FullImport(t *testing.T) store.Repository {
	t.Helper()
	if testing.Short() && os.Getenv("EA_STORE") != "json" {
		return nordwindTemplate.open(t, func(r store.Repository) { FullImportInto(t, r) })
	}
	return FullImportInto(t, NewRepo(t))
}

// FullImportInto reads the main Nordwind file into s: every sheet with a
// recognised target (like 'Import all sheets at once', not the sheet with
// notes), in the order of the file, source excel with priority 50.
func FullImportInto(t *testing.T, s store.Repository) store.Repository {
	t.Helper()
	importAll(t, s, "nordwind-beispieldaten.xlsx", 9)
	return s
}

// FBImport loads the business units for Nordwind
// (testdata/nordwind-fachbereiche.xlsx, after FullImport), like FullImport.
func FBImport(t *testing.T, r store.Repository) {
	t.Helper()
	importAll(t, r, "nordwind-fachbereiche.xlsx", 2)
}

// SHImport loads the drivers, stakeholders and concerns for Nordwind
// (testdata/nordwind-stakeholder.xlsx, after FullImport and FBImport, because
// two concerns come from organization units), like FullImport.
func SHImport(t *testing.T, r store.Repository) {
	t.Helper()
	importAll(t, r, "nordwind-stakeholder.xlsx", 3)
}

// importAll imports every sheet with a recognised target of a file from
// testdata/ in the order of the file; want sheets are expected, the
// last one with the relationships.
func importAll(t *testing.T, s store.Repository, file string, want int) {
	t.Helper()
	n, last := 0, ""
	for _, sh := range LoadSheets(t, file) {
		target := importer.GuessTarget(sh.Name)
		if target == "" {
			continue
		}
		if res := ImportSheet(t, s, sh, target, "excel", 50); res.Errors > 0 {
			t.Fatalf("%s %s: errors %+v", file, sh.Name, res.Details)
		}
		n, last = n+1, target
	}
	if n != want || last != model.TargetRelations {
		t.Fatalf("%s: %d sheets imported, last %q; want %d, relations last", file, n, last, want)
	}
}
