package store_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// Tests that only concern the SQLite variant: migrations, file,
// foreign keys, uniqueness, times. The contract tests are in
// store_test.go and run against both variants.

func TestSQLiteMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data_object", "openeam.db")
	r := testkit.OpenSQLite(t, path)
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := r.SchemaVersion(); err != nil || v != len(ms) || v < 1 {
		t.Fatalf("schema version %d (%v), expected %d", v, err, len(ms))
	}
	sh := testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx")
	testkit.ImportSheet(t, r, testkit.SheetByName(sh, "Anwendungssysteme"), "application", "excel", 50)
	testkit.Update(t, r, func(tx store.Tx) error {
		return tx.AddImport(model.ImportLog{Time: time.Now(), File: "x.xlsx", Source: "excel", New: 9})
	})
	r.Close()

	// open again: no migration twice, data still there
	r2 := testkit.OpenSQLite(t, path)
	if n := testkit.RowCount(t, r2, "schema_migrations"); n != len(ms) {
		t.Errorf("schema_migrations: %d rows, expected %d", n, len(ms))
	}
	if els, _, imps := testkit.Counts(t, r2); els != 9 || imps != 1 {
		t.Errorf("after opening again %d elements, %d audit log entries", els, imps)
	}
	if r2.Location() != path {
		t.Errorf("Location %q", r2.Location())
	}
	// a failed transaction does not change the file
	_ = r2.Update(func(tx store.Tx) error {
		_ = tx.Reset()
		return errors.New("Abbruch")
	})
	r2.Close()
	if els, _, _ := testkit.Counts(t, testkit.OpenSQLite(t, path)); els != 9 {
		t.Errorf("file changed after abort: %d elements", els)
	}

	// database of a newer program is not touched
	newer := filepath.Join(t.TempDir(), "neu.db")
	r3 := testkit.OpenSQLite(t, newer)
	if _, err := r3.DB.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (99, 'x')`); err != nil {
		t.Fatal(err)
	}
	r3.Close()
	if _, err := store.OpenSQLite(newer); err == nil {
		t.Error("database with a newer schema was opened")
	}
}

// The same sequence on both variants leads to the same data
// (sample data and monitoring list, manual input, deletion).
func TestSQLiteMatchesJSON(t *testing.T) {
	now := time.Date(2026, 11, 7, 9, 30, 0, 0, time.UTC)
	run := func(r store.Repository) string {
		sh := testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx")
		for _, p := range []struct{ sheet, target string }{
			{"Strategie", "strategy"}, {"Fähigkeiten", "capability"}, {"Anwendungssysteme", "application"},
			{"IT-Systeme", "it_system"}, {"Hardware", "hardware"}, {"Standorte", "location"},
			{"Datenobjekte", "data_object"}, {"Vorhaben", "initiative"}, {"Beziehungen", "relations"},
		} {
			testkit.Update(t, r, func(tx store.Tx) error {
				s := testkit.SheetByName(sh, p.sheet)
				sg, err := importer.Suggest(tx, p.target, testkit.HeadersOf(s.Rows))
				if err != nil {
					return err
				}
				_, err = importer.Apply(tx, importer.Request{Sheet: s.Name, Target: p.target, KeyColumn: sg.KeyColumn,
					Mapping: sg.Mapping, Source: "excel", Priority: 50}, s.Rows, now)
				return err
			})
		}
		csv := testkit.LoadSheets(t, "quelle-monitoring.csv")[0]
		testkit.Update(t, r, func(tx store.Tx) error {
			sg, err := importer.Suggest(tx, "update", testkit.HeadersOf(csv.Rows))
			if err != nil {
				return err
			}
			_, err = importer.Apply(tx, importer.Request{Sheet: csv.Name, Target: "update", KeyColumn: sg.KeyColumn,
				Mapping: sg.Mapping, Source: "monitoring", Priority: 80}, csv.Rows, now.Add(time.Hour))
			return err
		})
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := maintenance.SetAttr(tx, "A-001", "version", "9.0", testkit.Act(now.Add(2*time.Hour))); err != nil {
				return err
			}
			_, err := maintenance.DeleteElement(tx, "H-004", testkit.Act(time.Now()))
			return err
		})
		var out struct {
			Elements  []*model.Element
			Relations []*model.Relation
			Sources   map[string]int
			Imports   []model.ImportLog
		}
		testkit.View(t, r, func(tx store.Tx) (err error) {
			if out.Elements, err = tx.Elements(); err != nil {
				return err
			}
			if out.Relations, err = tx.Relations(); err != nil {
				return err
			}
			if out.Sources, err = tx.Sources(); err != nil {
				return err
			}
			out.Imports, err = tx.Imports()
			return err
		})
		// relation IDs are random: replace them by type, start and target
		for _, rel := range out.Relations {
			rel.ID = rel.Type + "|" + rel.From + "|" + rel.To
		}
		b, _ := json.MarshalIndent(out, "", " ")
		return string(b)
	}
	j := run(store.NewJSONRepo(""))
	s := run(testkit.OpenSQLite(t, filepath.Join(t.TempDir(), "x.db")))
	if j != s {
		t.Errorf("JSON and SQLite differ (%d to %d characters)", len(j), len(s))
		for i := 0; i < len(j) && i < len(s); i++ {
			if j[i] != s[i] {
				lo := max(0, i-200)
				t.Logf("JSON:   …%s", j[lo:min(len(j), i+200)])
				t.Logf("SQLite: …%s", s[lo:min(len(s), i+200)])
				break
			}
		}
	}
}
