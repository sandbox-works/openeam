package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// attr returns the view of a field (resolved value, source, deviations).
func attr(t *testing.T, r store.Repository, key, name string) AttrView {
	t.Helper()
	e, prio := element(t, r, key)
	return attrViews(prio, nil, e.Attrs)[name]
}

// mustReject expects a rejected input at the field field.
func mustReject(t *testing.T, r store.Repository, field string, fn func(tx store.Tx) error) {
	t.Helper()
	err := r.Update(fn)
	var ue *model.UserError
	if !errors.As(err, &ue) {
		t.Fatalf("expected rejected input at %q, got: %v", field, err)
	}
	if ue.Field != field {
		t.Errorf("message at field %q instead of %q: %s", ue.Field, field, ue.Error())
	}
}

func set(t *testing.T, r store.Repository, key, name, value string) {
	t.Helper()
	testkit.Update(t, r, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, key, name, value, testkit.Act(time.Now()))
	})
}

func TestManualChange(t *testing.T) {
	s := testkit.FullImport(t)
	set(t, s, "A-001", "version", "9.0")
	a := attr(t, s, "A-001", "version")
	if a.V != "9.0" || a.Src != model.ManualSource || !a.Manual || len(a.Alt) != 1 || a.Alt[0].V != "8.2" || a.Alt[0].Source != "excel" {
		t.Errorf("version after manual change: %+v", a)
	}
	if _, prio := element(t, s, "A-001"); prio[model.ManualSource] != model.ManualPriority {
		t.Errorf("source manual with priority %d expected: %v", model.ManualPriority, prio)
	}
	// checks as in the import: date is normalised, choice normalised
	set(t, s, "A-001", "vendor_support_until", "30.06.2028")
	set(t, s, "A-001", "criticality", "WICHTIG")
	if v := attr(t, s, "A-001", "vendor_support_until").V; v != "2028-06-30" {
		t.Errorf("date: %q", v)
	}
	if v := attr(t, s, "A-001", "criticality").V; v != "important" {
		t.Errorf("choice: %q", v)
	}
	// Clearing: if an import delivers a value, "deliberately empty" counts as a manual value ...
	set(t, s, "A-001", "responsible", "")
	if a := attr(t, s, "A-001", "responsible"); a.V != "" || a.Src != model.ManualSource || len(a.Alt) != 1 {
		t.Errorf("deliberately empty: %+v", a)
	}
	rep := gapReport(t, s, "2026-11-07", 12)
	if got := gapKeys(t, rep, model.GapNoOwner); len(got) != 1 || got[0] != "A-001:low" {
		t.Errorf("gap analysis does not see the empty owner: %v", got)
	}
	// ... without another source the field disappears
	set(t, s, "A-002", "vendor_support_until", "2030-01-01")
	set(t, s, "A-002", "vendor_support_until", "")
	if e, _ := element(t, s, "A-002"); e.Attrs["vendor_support_until"] != nil {
		t.Errorf("empty manual value without another source should remove the field: %+v", e.Attrs["vendor_support_until"])
	}
}

func TestManualValueAndImport(t *testing.T) {
	s := testkit.FullImport(t)
	set(t, s, "A-001", "version", "9.0")
	// monitoring (priority 80) delivers version 8.3: manual value (90) stays,
	// import value becomes a deviation
	res := testkit.ImportSheet(t, s, testkit.LoadSheets(t, "quelle-monitoring.csv")[0], "update", "monitoring", 80)
	a := attr(t, s, "A-001", "version")
	if a.V != "9.0" || a.Src != model.ManualSource || len(a.Alt) != 2 {
		t.Errorf("after import: %+v", a)
	}
	found := false
	for _, c := range res.Conflicts {
		if c.Key == "A-001" && c.Attr == "version" && c.Winner.V == "9.0" {
			found = true
		}
	}
	if !found {
		t.Errorf("import does not report the conflict with the manual value: %+v", res.Conflicts)
	}
	// a new Excel import does not overwrite the manual value
	testkit.ImportSheet(t, s, testkit.SheetByName(testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx"), "Anwendungssysteme"), "application", "excel", 50)
	if a := attr(t, s, "A-001", "version"); a.V != "9.0" {
		t.Errorf("manual value replaced by import: %+v", a)
	}
	// an import must not pose as "manual"
	err := s.Update(func(tx store.Tx) error {
		_, err := importer.Apply(tx, importer.Request{Target: "update", KeyColumn: "Kennung", Mapping: map[string]string{"version": "version"},
			Source: " Manuell ", Priority: 99}, [][]string{{"Kennung", "version"}, {"A-001", "1.0"}}, time.Now())
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "reserviert") {
		t.Errorf("import with source manual must be rejected: %v", err)
	}
	if a := attr(t, s, "A-001", "version"); a.V != "9.0" {
		t.Errorf("rejected import changed something: %+v", a)
	}
	// The conflict rule still applies: a source with higher priority wins, the
	// manual value stays visible
	testkit.ImportSheet(t, s, testkit.LoadSheets(t, "quelle-monitoring.csv")[0], "update", "monitoring", 95)
	a = attr(t, s, "A-001", "version")
	if a.V != "8.3" || !a.Manual {
		t.Errorf("priority 95 should win: %+v", a)
	}
	hasManual := false
	for _, o := range a.Alt {
		hasManual = hasManual || o.Source == model.ManualSource && o.V == "9.0"
	}
	if !hasManual {
		t.Errorf("manual value must stay visible as a deviation: %+v", a.Alt)
	}
	// the priority of "manual" can be set
	testkit.Update(t, s, func(tx store.Tx) error { return maintenance.SetPriority(tx, 99, testkit.Act(time.Now())) })
	if a := attr(t, s, "A-001", "version"); a.V != "9.0" {
		t.Errorf("after priority 99: %+v", a)
	}
	mustReject(t, s, "priority", func(tx store.Tx) error { return maintenance.SetPriority(tx, 101, testkit.Act(time.Now())) })
}

func TestDiscard(t *testing.T) {
	s := testkit.FullImport(t)
	testkit.ImportSheet(t, s, testkit.LoadSheets(t, "quelle-monitoring.csv")[0], "update", "monitoring", 80)
	set(t, s, "A-001", "version", "9.0")
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.Discard(tx, "A-001", "version", testkit.Act(time.Now()))
	})
	a := attr(t, s, "A-001", "version")
	if a.V != "8.3" || a.Src != "monitoring" || a.Manual {
		t.Errorf("after discarding the highest import source applies again: %+v", a)
	}
	mustReject(t, s, "version", func(tx store.Tx) error {
		return maintenance.Discard(tx, "A-001", "version", testkit.Act(time.Now()))
	})
	// the name of an element created by hand cannot be discarded
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.CreateElement(tx, "application", "A-010", "Neue App", testkit.Act(time.Now()))
	})
	mustReject(t, s, "name", func(tx store.Tx) error {
		return maintenance.Discard(tx, "A-010", "name", testkit.Act(time.Now()))
	})
	// an overridden name from the import can
	set(t, s, "A-001", "name", "ERP alt")
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.Discard(tx, "A-001", "name", testkit.Act(time.Now()))
	})
	if v := attr(t, s, "A-001", "name").V; v != "ProFab ERP" {
		t.Errorf("name after discarding: %q", v)
	}
}

func TestCreateAndKey(t *testing.T) {
	empty := testkit.NewRepo(t)
	var k string
	testkit.View(t, empty, func(tx store.Tx) (err error) {
		k, err = maintenance.SuggestKey(tx, lang.Default, "application")
		return err
	})
	if k != "A-001" {
		t.Errorf("suggestion without data: %s", k)
	}
	s := testkit.FullImport(t)
	for typ, want := range map[string]string{"application": "A-010", "capability": "F-009", "location": "L-004", "initiative": "V-006"} {
		testkit.View(t, s, func(tx store.Tx) (err error) { k, err = maintenance.SuggestKey(tx, lang.Default, typ); return err })
		if k != want {
			t.Errorf("suggestion %s: %s, expected %s", typ, k, want)
		}
	}
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.CreateElement(tx, "application", " A-010 ", " Zeiterfassung ", testkit.Act(time.Now()))
	})
	if a := attr(t, s, "A-010", "name"); a.V != "Zeiterfassung" || a.Src != model.ManualSource {
		t.Errorf("created element: %+v", a)
	}
	testkit.View(t, s, func(tx store.Tx) (err error) {
		k, err = maintenance.SuggestKey(tx, lang.Default, "application")
		return err
	})
	if k != "A-011" {
		t.Errorf("suggestion after creating: %s", k)
	}
	// a later import recognises the element by its key
	res := testkit.ImportSheet(t, s, importer.Sheet{Name: "x", Rows: [][]string{{"Kennung", "name", "version"}, {"A-010", "Zeit", "2.0"}}}, "application", "excel", 50)
	if res.New != 0 || res.Errors != 0 {
		t.Errorf("import after creating: %+v", res)
	}
	if a := attr(t, s, "A-010", "name"); a.V != "Zeiterfassung" || len(a.Alt) != 1 {
		t.Errorf("name after import: %+v", a)
	}
}

func TestDeleteWithRelations(t *testing.T) {
	s := testkit.FullImport(t)
	var before int
	testkit.View(t, s, func(tx store.Tx) (err error) { before, err = maintenance.RelationsOf(tx, "A-001"); return err })
	if before != 14 { // 3 supports, 2 runs on, 5 interfaces, 3 processes, 1 affects
		t.Errorf("ProFab ERP: expected 14 relationships, found %d", before)
	}
	var n int
	testkit.Update(t, s, func(tx store.Tx) (err error) {
		n, err = maintenance.DeleteElement(tx, "A-001", testkit.Act(time.Now()))
		return err
	})
	if n != before {
		t.Errorf("reported %d, expected %d relationships deleted with it", n, before)
	}
	els, rels, _ := testkit.Counts(t, s)
	if els != 40 || rels != 69-before {
		t.Errorf("after deleting: %d elements, %d relationships", els, rels)
	}
	testkit.View(t, s, func(tx store.Tx) error {
		all, _ := tx.Relations()
		for _, r := range all {
			if r.From == "A-001" || r.To == "A-001" {
				t.Errorf("relationship to the deleted element left over: %s", r.ID)
			}
		}
		return nil
	})
	mustReject(t, s, "", func(tx store.Tx) error {
		_, err := maintenance.DeleteElement(tx, "A-001", testkit.Act(time.Now()))
		return err
	})
	// single relationship
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.DeleteRelation(tx, "supports|A-002|F-001", testkit.Act(time.Now()))
	})
	if _, rels2, _ := testkit.Counts(t, s); rels2 != rels-1 {
		t.Errorf("relationship not deleted: %d", rels2)
	}
	mustReject(t, s, "", func(tx store.Tx) error {
		return maintenance.DeleteRelation(tx, "supports|A-002|F-001", testkit.Act(time.Now()))
	})
	// a deleted relationship can be created again
	testkit.Update(t, s, func(tx store.Tx) error {
		_, err := maintenance.AddRelation(tx, "supports", "A-002", "F-001", nil, testkit.Act(time.Now()))
		return err
	})
}

func TestAddRelation(t *testing.T) {
	s := testkit.FullImport(t)
	var id string
	testkit.Update(t, s, func(tx store.Tx) (err error) {
		id, err = maintenance.AddRelation(tx, "tauscht daten aus mit", "A-007", "A-005", map[string]string{
			"direction": "von → nach", "protocol": "SFTP", "description": "Reisekosten", "mode_and_frequency": " "}, testkit.Act(time.Now()))
		return err
	})
	var r *model.Relation
	var prio map[string]int
	testkit.View(t, s, func(tx store.Tx) (err error) {
		r, _ = tx.Relation(id)
		prio, err = tx.Sources()
		return err
	})
	if r == nil || model.ResolvedV(prio, r.Attrs, "protocol") != "SFTP" || r.Attrs["mode_and_frequency"] != nil {
		t.Fatalf("interface: %+v", r)
	}
	testkit.Update(t, s, func(tx store.Tx) (err error) {
		id, err = maintenance.AddRelation(tx, "affects", "V-005", "A-007", map[string]string{"effect": "retires"}, testkit.Act(time.Now()))
		return err
	})
	testkit.View(t, s, func(tx store.Tx) error { r, _ = tx.Relation(id); return nil })
	if w := model.ResolvedV(prio, r.Attrs, "effect"); w != "retires" {
		t.Errorf("effect: %q", w)
	}
}

// Wrong input is rejected at the field; nothing is saved.
func TestInvalidInput(t *testing.T) {
	s := testkit.FullImport(t)
	now := time.Now()
	setAttr := func(key, name, v string) func(store.Tx) error {
		return func(tx store.Tx) error { return maintenance.SetAttr(tx, key, name, v, testkit.Act(now)) }
	}
	mustReject(t, s, "vendor_support_until", setAttr("A-001", "vendor_support_until", "31.02.2026"))
	mustReject(t, s, "criticality", setAttr("A-001", "criticality", "sehr kritisch"))
	mustReject(t, s, "maturity", setAttr("F-001", "maturity", "drei"))
	mustReject(t, s, "maturity", setAttr("F-001", "maturity", "7"))
	mustReject(t, s, "warranty_until", setAttr("A-001", "warranty_until", "2027-01-01")) // does not exist for applications
	mustReject(t, s, "name", setAttr("A-001", "name", "  "))
	mustReject(t, s, "", setAttr("A-999", "name", "x"))

	create := func(typ, key, name string) func(store.Tx) error {
		return func(tx store.Tx) error { return maintenance.CreateElement(tx, typ, key, name, testkit.Act(now)) }
	}
	mustReject(t, s, "type", create("gibtsnicht", "X-1", "x"))
	mustReject(t, s, "key", create("application", "", "x"))
	mustReject(t, s, "key", create("application", "A-001", "x"))
	mustReject(t, s, "key", create("application", "A|1", "x"))
	mustReject(t, s, "name", create("application", "A-050", " "))

	rel := func(typ, from, to string, attrs map[string]string) func(store.Tx) error {
		return func(tx store.Tx) error {
			_, err := maintenance.AddRelation(tx, typ, from, to, attrs, testkit.Act(now))
			return err
		}
	}
	mustReject(t, s, "type", rel("supports", "H-001", "F-001", nil)) // hardware does not support a capability
	mustReject(t, s, "type", rel("gibt es nicht", "A-001", "I-001", nil))
	mustReject(t, s, "to", rel("runs_on", "A-001", "I-002", nil)) // already exists
	mustReject(t, s, "to", rel("depends_on", "A-001", "A-001", nil))
	mustReject(t, s, "to", rel("runs_on", "A-001", "", nil))
	mustReject(t, s, "effect", rel("affects", "V-005", "A-007", map[string]string{"effect": "vielleicht"}))
	mustReject(t, s, "Farbe", rel("depends_on", "A-007", "A-001", map[string]string{"Farbe": "rot"}))

	// none of it is saved
	els, rels, _ := testkit.Counts(t, s)
	if els != 41 || rels != 69 {
		t.Errorf("after errors: %d elements, %d relationships", els, rels)
	}
	if a := attr(t, s, "A-001", "criticality"); a.V != "business_critical" || a.Manual {
		t.Errorf("criticality changed: %+v", a)
	}
	if _, prio := element(t, s, "A-001"); prio[model.ManualSource] != 0 {
		t.Errorf("rejected input must not create the source either: %v", prio)
	}
}

// Over HTTP: errors come back with field names, success is visible in the state.
func TestManualMaintenanceHTTP(t *testing.T) {
	h := loggedIn(t, &Server{repo: testkit.FullImport(t)}, model.RoleArchitect)
	post := func(path, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := post("/api/manual/attr", `{"key":"A-001","attr":"vendor_support_until","value":"kein Datum"}`)
	if code != 400 || out["field"] != "vendor_support_until" || !strings.Contains(out["error"].(string), "kein gültiges Datum") {
		t.Errorf("error: %d %v", code, out)
	}
	if code, out = post("/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.0"}`); code != 200 {
		t.Fatalf("change: %d %v", code, out)
	}
	if code, out = post("/api/manual/element/delete", `{"key":"A-007"}`); code != 200 || out["relations"] != float64(0) {
		t.Errorf("delete: %d %v", code, out)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	var st StateView
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	for _, e := range st.Elements {
		if e.Key == "A-001" && (e.Attrs["version"].V != "9.0" || !e.Attrs["version"].Manual || e.Attrs["version"].Src != model.ManualSource) {
			t.Errorf("state: %+v", e.Attrs["version"])
		}
		if e.Key == "A-007" {
			t.Error("A-007 should be deleted")
		}
	}
	if st.Sources[model.ManualSource] != model.ManualPriority {
		t.Errorf("sources: %v", st.Sources)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/manual/suggest-key?type=hardware", nil))
	if !strings.Contains(rec.Body.String(), `"H-005"`) {
		t.Errorf("key suggestion: %s", rec.Body.String())
	}
}

// TestKeySuggestionPerLanguage: without elements of the type the program
// suggests the prefix of the language (English G-, C-, IN-, BU-), otherwise
// the prefix of the existing keys.
func TestKeySuggestionPerLanguage(t *testing.T) {
	empty := testkit.NewRepo(t)
	for _, c := range []struct{ lang, typ, want string }{
		{lang.Default, model.TypeStrategy, "S-001"}, {"en", model.TypeStrategy, "G-001"},
		{"en", model.TypeCapability, "C-001"}, {"en", model.TypeInitiative, "IN-001"},
		{"en", model.TypeBusinessUnit, "BU-001"}, {"en", model.TypeApplication, "A-001"},
		{lang.Default, model.TypeBusinessUnit, "FB-001"},
	} {
		var k string
		testkit.View(t, empty, func(tx store.Tx) (err error) { k, err = maintenance.SuggestKey(tx, c.lang, c.typ); return err })
		if k != c.want {
			t.Errorf("%s %s: %s, expected %s", c.lang, c.typ, k, c.want)
		}
	}
	// existing German keys take precedence in English too
	s := testkit.FullImport(t)
	var k string
	testkit.View(t, s, func(tx store.Tx) (err error) {
		k, err = maintenance.SuggestKey(tx, "en", model.TypeCapability)
		return err
	})
	if k != "F-009" {
		t.Errorf("en with German data: %s, expected F-009", k)
	}
	// over HTTP by the language of the UI
	sv := &Server{repo: empty}
	h := asUser(t, sv.Routes(), empty, "arno", model.RoleArchitect)
	rec := call(h, "GET", "/api/manual/suggest-key?type=strategy", "", func(r *http.Request) { r.Header.Set("Accept-Language", "en") })
	if !strings.Contains(rec.Body.String(), `"G-001"`) {
		t.Errorf("HTTP en: %d %s", rec.Code, rec.Body.String())
	}
}
