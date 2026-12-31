package server

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// element returns an element and the source priorities.
func element(t *testing.T, r store.Repository, key string) (e *model.Element, prio map[string]int) {
	t.Helper()
	testkit.View(t, r, func(tx store.Tx) (err error) {
		if e, err = tx.Element(key); err != nil {
			return err
		}
		prio, err = tx.Sources()
		return err
	})
	if e == nil {
		t.Fatalf("element %s missing", key)
	}
	return e, prio
}

func TestReadXLSX(t *testing.T) {
	sh := testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx")
	if len(sh) != 10 {
		t.Fatalf("want 10 sheets, found %d", len(sh))
	}
	app := testkit.SheetByName(sh, "Anwendungssysteme")
	if len(app.Rows) != 10 {
		t.Fatalf("Anwendungssysteme: want 10 rows, found %d", len(app.Rows))
	}
	got := app.Rows[1]
	if got[0] != "A-001" || got[5] != "8.2" || got[12] != "2026-12-31" {
		t.Fatalf("row A-001 read wrongly: %q", got)
	}
	if fae := testkit.SheetByName(sh, "Fähigkeiten"); fae.Rows[1][3] != "1" || fae.Rows[1][4] != "3" {
		t.Fatalf("numbers read wrongly: %q", fae.Rows[1])
	}
}

func TestReadCSV(t *testing.T) {
	sh := testkit.LoadSheets(t, "quelle-monitoring.csv")
	if len(sh) != 1 || len(sh[0].Rows) != 10 {
		t.Fatalf("CSV: unexpected size")
	}
	if sh[0].Rows[1][2] != "8.3" {
		t.Fatalf("CSV read wrongly: %q", sh[0].Rows[1])
	}
}

func TestImportComplete(t *testing.T) {
	s := testkit.FullImport(t)
	els, rels, _ := testkit.Counts(t, s)
	if els != 41 {
		t.Errorf("want 41 elements, found %d", els)
	}
	if rels != 69 {
		t.Errorf("want 69 relations, found %d", rels)
	}
	// importing the same file again creates nothing new (no duplicates)
	sh := testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx")
	res := testkit.ImportSheet(t, s, testkit.SheetByName(sh, "Anwendungssysteme"), "application", "excel", 50)
	if res.New != 0 || res.Changed != 0 || res.Unchanged != 9 {
		t.Errorf("second import: %+v", res)
	}
}

func TestConflicts(t *testing.T) {
	s := testkit.FullImport(t)
	mon := testkit.LoadSheets(t, "quelle-monitoring.csv")[0]
	res := testkit.ImportSheet(t, s, mon, "update", "monitoring", 80)
	if res.Errors > 0 {
		t.Fatalf("errors: %+v", res.Details)
	}
	if len(res.Conflicts) != 2 {
		t.Fatalf("want 2 conflicts, found %d: %+v", len(res.Conflicts), res.Conflicts)
	}
	erp, prio := element(t, s, "A-001")
	w, alt, _ := model.Resolve(prio, erp.Attrs["version"])
	if w.V != "8.3" || len(alt) != 1 || alt[0].V != "8.2" {
		t.Errorf("ERP version: winner %+v, differing %+v", w, alt)
	}
	app01, _ := element(t, s, "I-002")
	w, alt, _ = model.Resolve(prio, app01.Attrs["os_and_version"])
	if w.V != "Windows Server 2019" || len(alt) != 1 {
		t.Errorf("operating system: %+v %+v", w, alt)
	}
	// lower priority does not win
	testkit.Update(t, s, func(tx store.Tx) error { return tx.SetSource("monitoring", 10) })
	erp, prio = element(t, s, "A-001")
	if w, _, _ := model.Resolve(prio, erp.Attrs["version"]); w.V != "8.2" {
		t.Errorf("with low priority 8.2 should apply, %s applies", w.V)
	}
}

func TestErrorRows(t *testing.T) {
	s := testkit.NewRepo(t)
	rows := [][]string{
		{"Kennung", "name", "maturity", "valid_from", "state"},
		{"F-1", "Vertrieb", "3", "01.02.2026", "current"},
		{"F-2", "Einkauf", "7", "", ""},
		{"F-3", "Lager", "2", "kein Datum", ""},
		{"", "Ohne Kennung", "", "", ""},
		{"F-5", "Finanzen", "", "", "Vielleicht"},
	}
	var res importer.Result
	testkit.Update(t, s, func(tx store.Tx) (err error) {
		res, err = importer.Apply(tx, importer.Request{Target: "capability", KeyColumn: "Kennung",
			Mapping: map[string]string{"name": "name", "maturity": "maturity", "valid_from": "valid_from", "state": "state"},
			Source:  "test", Priority: 50}, rows, time.Now())
		return err
	})
	if res.New != 1 || res.Errors != 4 {
		t.Errorf("want 1 new and 4 errors: %+v", res)
	}
	f1, prio := element(t, s, "F-1")
	if v := model.ResolvedV(prio, f1.Attrs, "valid_from"); v != "2026-02-01" {
		t.Errorf("date not normalised: %q", v)
	}
}

func TestUpdateWithoutData(t *testing.T) {
	s := testkit.NewRepo(t)
	mon := testkit.LoadSheets(t, "quelle-monitoring.csv")[0]
	err := s.Update(func(tx store.Tx) error {
		sg, err := importer.Suggest(tx, "update", testkit.HeadersOf(mon.Rows))
		if err != nil {
			return err
		}
		_, err = importer.Apply(tx, importer.Request{Target: "update", KeyColumn: sg.KeyColumn, Mapping: sg.Mapping,
			Source: "monitoring", Priority: 80}, mon.Rows, time.Now())
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "noch keine Elemente") {
		t.Errorf("want an understandable message, got: %v", err)
	}
}

func TestRelationCheck(t *testing.T) {
	s := testkit.FullImport(t)
	rows := [][]string{
		{"relation_type", "Von (Kennung)", "Nach (Kennung)"},
		{"supports", "H-001", "F-001"}, // hardware supports no capability
		{"runs_on", "A-999", "I-001"},  // unknown element
		{"gibt es nicht", "A-001", "I-001"},
	}
	var res importer.Result
	testkit.Update(t, s, func(tx store.Tx) error {
		sg, _ := importer.Suggest(tx, "relations", rows[0])
		res, _ = importer.Apply(tx, importer.Request{Target: "relations", Mapping: sg.Mapping, Source: "x", Priority: 50}, rows, time.Now())
		return nil
	})
	if res.Errors != 3 {
		t.Errorf("want 3 errors: %+v", res.Details)
	}
}

func TestBatch(t *testing.T) {
	b, _ := os.ReadFile(testkit.Path(t, "testdata", "nordwind-beispieldaten.xlsx"))
	sh, _ := importer.ReadSheets("x.xlsx", b)
	up := &Upload{Filename: "x.xlsx", Sheets: sh}
	var items []importer.BatchItem
	for _, s := range sh { // deliberately in file order, relations must not run first
		if g := importer.GuessTarget(s.Name); g != "" {
			items = append(items, importer.BatchItem{Sheet: s.Name, Target: g})
		}
	}
	if len(items) != len(sh)-1 && len(items) != len(sh) {
		t.Fatalf("sheet names not recognised: %d of %d", len(items), len(sh))
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	s := testkit.NewRepo(t)
	var res importer.BatchResult
	err := s.Preview(func(tx store.Tx) (err error) {
		res, err = importer.ApplyBatch(tx, importer.BatchRequest{Source: "excel", Priority: 50, Items: items}, up.Filename, up.Sheets, testkit.Act(time.Now()), false)
		return err
	})
	if err != nil || res.Errors != 0 {
		t.Fatalf("preview: %v %+v", err, res)
	}
	if els, _, _ := testkit.Counts(t, s); els != 0 {
		t.Fatal("preview must not change anything")
	}
	testkit.Update(t, s, func(tx store.Tx) error {
		_, err := importer.ApplyBatch(tx, importer.BatchRequest{Source: "excel", Priority: 50, Items: items}, up.Filename, up.Sheets, testkit.Act(time.Now()), true)
		return err
	})
	if els, rels, imps := testkit.Counts(t, s); els != 41 || rels != 69 || imps != len(items) {
		t.Errorf("elements %d, relations %d, log %d", els, rels, imps)
	}
	// abort on unknown sheet
	err = s.Preview(func(tx store.Tx) error {
		_, err := importer.ApplyBatch(tx, importer.BatchRequest{Source: "x", Priority: 50, Items: []importer.BatchItem{{Sheet: "Gibt es nicht", Target: "it_system"}}}, up.Filename, up.Sheets, testkit.Act(time.Now()), false)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "Gibt es nicht") {
		t.Errorf("want error with sheet name: %v", err)
	}
}

func TestInitiatives(t *testing.T) {
	s := testkit.FullImport(t)
	var rels []*model.Relation
	var servesRel, affectsRel *model.Relation
	var prio map[string]int
	testkit.View(t, s, func(tx store.Tx) (err error) {
		rels, _ = tx.Relations()
		servesRel, _ = tx.Relation("serves|V-001|S-001")
		affectsRel, _ = tx.Relation("affects|V-002|A-009")
		prio, err = tx.Sources()
		return err
	})
	n := 0
	for _, r := range rels {
		if r.Type == "affects" {
			n++
		}
	}
	if n != 11 {
		t.Errorf("want 11 relations of type affects, found %d", n)
	}
	// strategy only holds goals: the initiative serves the goal directly
	if servesRel == nil {
		t.Error("want: V-001 serves S-001")
	}
	if known, _ := model.RelTypeOK("setzt um", "strategy", "application"); known {
		t.Error("relation type 'setzt um' is replaced and must no longer be known")
	}
	if w := model.ResolvedV(prio, affectsRel.Attrs, "effect"); w != "retires" {
		t.Errorf("effect: %q", w)
	}
	rows := [][]string{
		{"relation_type", "Von (Kennung)", "Nach (Kennung)", "effect"},
		{"affects", "V-001", "A-001", "vielleicht"}, // invalid effect
		{"affects", "A-001", "V-001", "new"},        // wrong direction
	}
	var res importer.Result
	testkit.Update(t, s, func(tx store.Tx) error {
		sg, _ := importer.Suggest(tx, "relations", rows[0])
		res, _ = importer.Apply(tx, importer.Request{Target: "relations", Mapping: sg.Mapping, Source: "x", Priority: 50}, rows, time.Now())
		return nil
	})
	if res.Errors != 2 {
		t.Errorf("want 2 errors: %+v", res.Details)
	}
}
