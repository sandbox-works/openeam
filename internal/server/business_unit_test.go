package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestBusinessUnitModel: type, allowed relationships, 'depends on' not with
// business unit, key prefix, effect in the graph.
func TestBusinessUnitModel(t *testing.T) {
	td := model.TypeByID("business_unit")
	if td == nil || td.Label != "Organisationseinheiten" {
		t.Fatalf("type business unit: %+v", td)
	}
	for _, a := range []string{"name", "description", "abbreviation", "lifecycle_status", "state", "valid_from", "valid_until", "responsible"} {
		if td.Attr(a) == nil {
			t.Errorf("field %q missing", a)
		}
	}
	for _, a := range []string{"criticality", "hierarchy_level"} {
		if td.Attr(a) != nil {
			t.Errorf("field %q does not belong to the business unit", a)
		}
	}
	for _, c := range []struct {
		rel, from, to string
		ok            bool
	}{
		{"performs", "business_unit", "capability", true},
		{"performs", "business_unit", "application", false},
		{"performs", "application", "capability", false},
		{"uses", "business_unit", "application", true},
		{"uses", "application", "business_unit", false},
		{"uses", "business_unit", "it_system", false},
		{"part_of", "business_unit", "business_unit", true},
		{"replaces", "business_unit", "business_unit", true},
		{"affects", "initiative", "business_unit", true},
		{"depends_on", "business_unit", "application", false},
		{"depends_on", "application", "business_unit", false},
		{"depends_on", "business_unit", "business_unit", false},
		{"depends_on", "application", "application", true},
		{"supports", "business_unit", "capability", false},
	} {
		if known, ok := model.RelTypeOK(c.rel, c.from, c.to); !known || ok != c.ok {
			t.Errorf("%s %s → %s: %v, expected %v", c.rel, c.from, c.to, ok, c.ok)
		}
	}
	if p := model.KeyPrefix(lang.Default, model.TypeBusinessUnit); p != "FB-" {
		t.Errorf("prefix %q", p)
	}

	// Graph: if the application fails, it hits the performing business unit
	// via the capability, the using one directly and via 'is part of'
	// the parent one
	r := testkit.NewRepo(t)
	if err := r.Update(func(tx store.Tx) error { return fbFixture(tx) }); err != nil {
		t.Fatal(err)
	}
	stages := func(key, dir string) (map[string]int, string) {
		out := map[string]int{}
		var g analysis.GraphResult
		testkit.View(t, r, func(tx store.Tx) (err error) {
			g, err = analysis.BuildGraph(tx, analysis.GraphQuery{Key: key, Dir: dir, Depth: 5, Mode: model.ModeCurrent, Today: "2026-11-07"})
			return err
		})
		for _, n := range g.Nodes {
			out[n.Key] = n.Stage
		}
		return out, g.SummaryText
	}
	up, sum := stages("A-1", "up")
	for k, want := range map[string]int{"F-1": 1, "FB-2": 1, "FB-1": 2, "FB-3": 3} {
		if up[k] != want {
			t.Errorf("failure A-1: %s at level %d, expected %d (%v)", k, up[k], want, up)
		}
	}
	if !strings.Contains(sum, "3 Organisationseinheiten") {
		t.Errorf("summary: %q", sum)
	}
	down, _ := stages("FB-3", "down")
	for k, want := range map[string]int{"FB-1": 1, "F-1": 2, "A-1": 3} {
		if down[k] != want {
			t.Errorf("dependencies FB-3: %s at level %d, expected %d (%v)", k, down[k], want, down)
		}
	}
}

// fbFixture: F-1 Vertrieb, A-1 CRM supports F-1; FB-1 Innendienst performs
// F-1 and is part of FB-3 Vertrieb; FB-2 Einkauf uses A-1 directly.
func fbFixture(tx store.Tx) error {
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	if err := tx.SetSource("excel", 50); err != nil {
		return err
	}
	for _, e := range [][3]string{{"F-1", "capability", "Vertrieb"}, {"A-1", "application", "CRM"},
		{"FB-1", "business_unit", "Innendienst"}, {"FB-2", "business_unit", "Einkauf"}, {"FB-3", "business_unit", "Vertrieb"}} {
		el := &model.Element{Key: e[0], Type: e[1], Attrs: map[string][]model.Value{}}
		importer.SetValue(el.Attrs, "name", "excel", e[2], "", "", now)
		if err := tx.PutElement(el); err != nil {
			return err
		}
	}
	for _, r := range [][3]string{{"supports", "A-1", "F-1"}, {"performs", "FB-1", "F-1"}, {"uses", "FB-2", "A-1"}, {"part_of", "FB-1", "FB-3"}} {
		if err := tx.PutRelation(&model.Relation{ID: r[0] + "|" + r[1] + "|" + r[2], Type: r[0], From: r[1], To: r[2], Attrs: map[string][]model.Value{}}); err != nil {
			return err
		}
	}
	return nil
}

// TestRingInStore: the store itself rejects a ring, names the path, allows
// several parents and allows changing values on existing relationships.
func TestRingInStore(t *testing.T) {
	r := testkit.NewRepo(t)
	put := func(typ, from, to string) error {
		return r.Update(func(tx store.Tx) error {
			for _, k := range []string{from, to} {
				if e, _ := tx.Element(k); e == nil {
					if err := tx.PutElement(&model.Element{Key: k, Type: "capability", Attrs: map[string][]model.Value{}}); err != nil {
						return err
					}
				}
			}
			return tx.PutRelation(&model.Relation{ID: typ + "|" + from + "|" + to, Type: typ, From: from, To: to, Attrs: map[string][]model.Value{}})
		})
	}
	for _, p := range [][2]string{{"F-1", "F-2"}, {"F-2", "F-3"}, {"F-1", "F-4"}, {"F-4", "F-3"}} {
		if err := put(model.RelPartOf, p[0], p[1]); err != nil {
			t.Fatalf("%v: %v", p, err)
		}
	}
	var ring *model.RingError
	err := put(model.RelPartOf, "F-3", "F-1")
	if !errors.As(err, &ring) || err.Error() != "F-1 ist schon Teil von F-3 (über F-2); „F-3 ist Teil von F-1“ ergäbe einen Ring." {
		t.Errorf("ring over two levels: %v", err)
	}
	err = put(model.RelPartOf, "F-2", "F-1")
	if !errors.As(err, &ring) || err.Error() != "F-1 ist schon Teil von F-2; „F-2 ist Teil von F-1“ ergäbe einen Ring." {
		t.Errorf("direct ring: %v", err)
	}
	if err := put(model.RelPartOf, "F-5", "F-5"); !errors.As(err, &ring) || !strings.Contains(err.Error(), "nicht Teil von sich selbst") {
		t.Errorf("ring on itself: %v", err)
	}
	// other relationship types are not affected, only 'is part of'
	if err := put("depends_on", "F-3", "F-1"); err != nil {
		t.Errorf("'depends on' backwards: %v", err)
	}
	// saving an existing relationship again (such as new values) works
	if err := put(model.RelPartOf, "F-1", "F-2"); err != nil {
		t.Errorf("existing relationship: %v", err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		rels, err := tx.Relations()
		if len(rels) != 5 {
			t.Errorf("%d relationships, expected 5", len(rels))
		}
		return err
	})
}

// TestRingOnAllPaths: manual maintenance, multi-sheet import (with and
// without 'all or nothing'), single and bulk delivery, file import
// via the API; plus the rejection of 'depends on' with
// business unit. Taking over an old JSON file allows rings.
func TestRingOnAllPaths(t *testing.T) {
	f := v1WriteSetup(t)
	if err := f.r.Update(func(tx store.Tx) error {
		now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
		for _, k := range []string{"FB-1", "FB-2", "FB-3"} {
			e := &model.Element{Key: k, Type: "business_unit", Attrs: map[string][]model.Value{}}
			importer.SetValue(e.Attrs, "name", "excel", "Bereich "+k, "", "", now)
			if err := tx.PutElement(e); err != nil {
				return err
			}
		}
		for _, p := range [][2]string{{"FB-1", "FB-2"}, {"FB-2", "FB-3"}} {
			if err := tx.PutRelation(&model.Relation{ID: model.RelPartOf + "|" + p[0] + "|" + p[1], Type: model.RelPartOf, From: p[0], To: p[1], Attrs: map[string][]model.Value{}}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ringMsg := "FB-1 ist schon Teil von FB-3 (über FB-2); „FB-3 ist Teil von FB-1“ ergäbe einen Ring."
	ui := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)

	// manual maintenance: 400 with field and message
	rec := call(ui, "POST", "/api/manual/relation", `{"type":"part_of","from":"FB-3","to":"FB-1"}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), ringMsg) {
		t.Errorf("manual maintenance: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(ui, "POST", "/api/manual/relation", `{"type":"depends_on","from":"FB-1","to":"A-001"}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "Für Organisationseinheiten gibt es") {
		t.Errorf("manual maintenance 'depends on': %d %s", rec.Code, rec.Body.String())
	}

	// multi-sheet import: ring and 'depends on' as row errors, the
	// good row gets in; with atomic nothing
	file, err := importer.WriteXLSX([]importer.XlsxSheet{{Name: "Beziehungen", Rows: [][]string{{"relation_type", "Von (Kennung)", "Nach (Kennung)"},
		{"part_of", "FB-3", "FB-1"}, {"depends_on", "FB-1", "A-001"}, {"part_of", "FB-3", "FB-9"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.r.Update(func(tx store.Tx) error {
		return tx.PutElement(&model.Element{Key: "FB-9", Type: "business_unit", Attrs: map[string][]model.Value{}})
	}); err != nil {
		t.Fatal(err)
	}
	id := uiUpload(t, ui, "ring.xlsx", file)
	batch := func(path string, atomic bool) (int, importer.BatchResult, string) {
		b, _ := json.Marshal(importer.BatchRequest{UploadID: id, Source: "datei", Priority: 50, Atomic: atomic,
			Items: []importer.BatchItem{{Sheet: "Beziehungen", Target: "relations"}}})
		rec := call(ui, "POST", path, string(b), nil)
		var res importer.BatchResult
		json.Unmarshal(rec.Body.Bytes(), &res)
		return rec.Code, res, rec.Body.String()
	}
	if code, _, raw := batch("/api/import/batch/commit", true); code != 400 || !strings.Contains(raw, "Alles oder nichts") {
		t.Errorf("atomic: %d %s", code, raw)
	}
	if relExists(t, f.r, model.RelPartOf+"|FB-3|FB-9") {
		t.Error("atomic saved despite the ring")
	}
	code, res, raw := batch("/api/import/batch/commit", false)
	if code != 200 || res.New != 1 || res.Errors != 2 {
		t.Fatalf("import: %d %s", code, raw)
	}
	d := res.Sheets[0].Result.Details
	if d[0].Message != ringMsg || !strings.Contains(d[1].Message, "Für Organisationseinheiten gibt es") || d[2].Status != model.WriteNew {
		t.Errorf("import messages: %+v", d)
	}

	// API: single, bulk, file import
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.acc.ID, Label: "alle Typen", Role: model.TokenDeliver, Source: "Monitoring"})
	code, raw = send(t, f.h, all, "PUT", "/api/v1/relations", `{"type":"part_of","from":"FB-3","to":"FB-1"}`, nil)
	wantCode(t, "PUT Ring", code, raw, 400, "ring_in_hierarchy")
	if !strings.Contains(raw, ringMsg) {
		t.Errorf("PUT ring without path: %s", raw)
	}
	code, raw = send(t, f.h, all, "PUT", "/api/v1/relations", `{"type":"depends_on","from":"FB-1","to":"A-001"}`, nil)
	wantCode(t, "PUT hängt ab von", code, raw, 400, "relation_not_allowed")
	var bulk APIBulkResult
	code, raw = send(t, f.h, all, "POST", "/api/v1/elements/bulk", `{"elements":[],"relations":[{"type":"part_of","from":"FB-3","to":"FB-1"}]}`, &bulk)
	if code != 200 || bulk.Errors != 1 || bulk.Relations[0].Status != model.WriteError || !strings.Contains(raw, "ring_in_hierarchy") {
		t.Errorf("bulk delivery: %d %s", code, raw)
	}
	var imp APIImportResult
	if code, raw := importVia(t, f.h, all, map[string]string{"sheet": "Beziehungen", "target": "relations", "preview": "true"}, "ring.xlsx", file, &imp); code != 200 ||
		imp.Sheets[0].Result.Details[0].Message != ringMsg {
		t.Errorf("file import: %d %s", code, raw)
	}
	if relExists(t, f.r, model.RelPartOf+"|FB-3|FB-1") {
		t.Error("ring was saved")
	}
}

func relExists(t *testing.T, r store.Repository, id string) bool {
	t.Helper()
	var ok bool
	testkit.View(t, r, func(tx store.Tx) error {
		rel, err := tx.Relation(id)
		ok = rel != nil
		return err
	})
	return ok
}

// Upgrade to schema 7: the column organisation is called mandant, values and
// data stay.
func TestSQLiteUpgradeTenant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt.db")
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
	for _, m := range ms[:6] {
		qs = append(qs, m.SQL)
	}
	qs = append(qs,
		`INSERT INTO schema_migrations VALUES (1, 'x'), (2, 'x'), (3, 'x'), (4, 'x'), (5, 'x'), (6, 'x')`,
		`INSERT INTO elements (id, key, type, organisation, created_at) VALUES ('e1', 'I-1', 'it', 'Standard', '2026-11-07T10:00:00Z'),
		 ('e2', 'H-1', 'hardware', 'Werk Nord', '2026-11-07T10:00:00Z')`,
		`INSERT INTO relations (id, seq, type, from_id, to_id, created_at) VALUES ('r1', 1, 'läuft auf', 'e1', 'e2', '2026-11-07T10:00:00Z')`)
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	r := testkit.OpenSQLite(t, path)
	if v, _ := r.SchemaVersion(); v != len(ms) || v < 7 {
		t.Fatalf("schema version %d", v)
	}
	var got []string
	rows, err := r.DB.Query(`SELECT key, tenant FROM elements ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k, m string
		rows.Scan(&k, &m)
		got = append(got, k+"="+m)
	}
	rows.Close()
	if strings.Join(got, ",") != "H-1=Werk Nord,I-1=Standard" {
		t.Errorf("tenant after upgrade: %v", got)
	}
	var m string
	if err := r.DB.QueryRow(`SELECT tenant FROM relations WHERE id = 'r1'`).Scan(&m); err != nil || m != "Standard" {
		t.Errorf("relationship: %q %v", m, err)
	}
	for _, tab := range []string{"elements", "relations"} {
		if _, err := r.DB.Exec(`SELECT organisation FROM ` + tab); err == nil {
			t.Errorf("%s still has the column organisation", tab)
		}
	}
	testkit.View(t, r, func(tx store.Tx) error {
		rel, err := tx.Relation("r1")
		if rel == nil || rel.From != "I-1" || rel.To != "H-1" {
			t.Errorf("relationship after upgrade: %+v %v", rel, err)
		}
		return err
	})
}
