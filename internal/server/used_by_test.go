package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// usersOf maps business unit → reasons, for comparison in tests.
func usersOf(p *analysis.Picture, k string) map[string]string {
	out := map[string]string{}
	if e := p.Elements[k]; e != nil {
		for _, u := range e.Users {
			s := strings.Join(u.Via, "; ")
			if u.Planned {
				s += " (geplant)"
			}
			out[u.Key] = s
		}
	}
	return out
}

func picAt(t *testing.T, r store.Repository, mode, date string) *analysis.Picture {
	t.Helper()
	var pic *analysis.Picture
	testkit.View(t, r, func(tx store.Tx) (err error) {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		pic, err = analysis.BuildPicture(tx, prio, lang.Default, mode, date, "2026-11-07")
		return err
	})
	return pic
}

// TestUsedByNordwind: the derivation on the sample data with business units.
// Sub-unit Innendienst counts with Vertrieb, Angebotserstellung via the parent
// capability Vertrieb, IT and hardware via 'runs on'.
func TestUsedByNordwind(t *testing.T) {
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	p := picAt(t, r, model.ModeCurrent, "2026-11-07")
	for k, want := range map[string]map[string]string{
		"A-001": {"FB-002": "über Innendienst", "FB-003": "über Auftragsabwicklung", "FB-004": "über Auftragsabwicklung",
			"FB-005": "über Einkauf und Lager; über Finanzen und Controlling"},
		"F-002":  {"FB-002": "über Innendienst", "FB-003": "führt aus", "FB-004": "führt aus"},
		"F-006":  {"FB-002": "über Vertrieb"},
		"A-002":  {"FB-002": "über Vertrieb; über Vertrieb › Angebotserstellung"},
		"A-005":  {"FB-001": "direkt", "FB-005": "über Finanzen und Controlling"},
		"A-007":  {"FB-002": "direkt", "FB-004": "direkt", "FB-005": "direkt"},
		"F-008":  {},
		"FB-003": {}, // business units themselves not
	} {
		if got := usersOf(p, k); !reflect.DeepEqual(got, want) {
			t.Errorf("%s used by %v, expected %v", k, got, want)
		}
	}
	if a := p.Elements["A-001"].Areas; a != 3 {
		t.Errorf("A-001: %d units, expected 3 (Vertrieb, Produktion, Finanzen)", a)
	}
	if a := p.Elements["A-005"].Areas; a != 2 {
		t.Errorf("A-005: %d units, expected 2", a)
	}
	// hardware via application › IT system › IT system
	if got := usersOf(p, "H-001")["FB-003"]; !strings.Contains(got, "über ProFab ERP › APP01 Anwendungsserver › Virtualisierungscluster") {
		t.Errorf("H-001 for Innendienst: %q", got)
	}
	// locations and data objects not
	for k, e := range p.Elements {
		if (strings.HasPrefix(k, "L-") || strings.HasPrefix(k, "D-")) && len(e.Users) > 0 {
			t.Errorf("%s has users %+v", k, e.Users)
		}
	}
	// target state after ProFab ERP is replaced (V-001): no longer used
	z := picAt(t, r, model.ModeTarget, "2028-01-01")
	if z.In("A-001") || len(z.Elements["A-001"].Users) > 0 {
		t.Errorf("A-001 in the target state 2028: %+v", z.Elements["A-001"])
	}
}

// TestUsedByUIMatchesAPI: /api/picture (UI),
// /api/v1/picture and derived 'Used by' in /api/v1/elements
// agree; the filter usedBy returns exactly the used elements.
func TestUsedByUIMatchesAPI(t *testing.T) {
	old := apiToday
	apiToday = func() string { return "2026-11-07" }
	t.Cleanup(func() { apiToday = old })
	f := v1Setup(t)
	testkit.FBImport(t, f.r)
	ui := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)
	pic := func(h http.Handler, path string, key string) *analysis.Picture {
		t.Helper()
		var rec = call(h, "GET", path, "", nil)
		if key != "" {
			rec = call(h, "GET", path, "", bearer(key))
		}
		var p analysis.Picture
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return &p
	}
	p := pic(ui, "/api/picture?mode=current&today=2026-11-07", "")
	if q := pic(f.h, "/api/v1/picture?mode=current", f.read); !reflect.DeepEqual(p, q) {
		t.Errorf("UI and API differ")
	}
	var page Page[APIElement]
	if code := getJSON(t, f.h, f.read, "/api/v1/elements?limit=500", &page); code != 200 {
		t.Fatalf("elements: %d", code)
	}
	for _, e := range page.Items {
		var want []string
		for _, u := range p.Elements[e.Key].Users {
			want = append(want, u.Key)
		}
		got, has := e.Derived[model.DerivedUsedBy]
		if !usedTypes[e.Type] {
			if has {
				t.Errorf("%s (%s) has 'Used by'", e.Key, e.Type)
			}
			continue
		}
		var keys []string
		for _, x := range got.([]any) {
			keys = append(keys, x.(string))
		}
		if !slices.Equal(keys, want) {
			t.Errorf("%s: API %v, UI %v", e.Key, keys, want)
		}
		if len(want) > 0 && e.Reasons[model.DerivedUsedBy] == "" {
			t.Errorf("%s: reason missing", e.Key)
		}
	}
	var a1 APIElement
	getJSON(t, f.h, f.read, "/api/v1/elements/A-001", &a1)
	if want := "Vertrieb (über Innendienst); Innendienst (über Auftragsabwicklung); Produktion (über Auftragsabwicklung); Finanzen (über Einkauf und Lager; über Finanzen und Controlling)"; a1.Reasons[model.DerivedUsedBy] != want {
		t.Errorf("reason A-001: %q", a1.Reasons[model.DerivedUsedBy])
	}

	// filter usedBy: Vertrieb also uses what Innendienst uses
	var vt Page[APIElement]
	getJSON(t, f.h, f.read, "/api/v1/elements?usedBy=FB-002&limit=500", &vt)
	var got, want []string
	for _, e := range vt.Items {
		got = append(got, e.Key)
	}
	for k, e := range p.Elements {
		for _, u := range e.Users {
			if u.Key == "FB-002" {
				want = append(want, k)
			}
		}
	}
	sort.Strings(want)
	if !slices.Equal(got, want) || !slices.Contains(got, "A-001") || !slices.Contains(got, "F-006") {
		t.Errorf("usedBy=FB-002: %v, expected %v", got, want)
	}
	wantProblem(t, f.h, f.read, "/api/v1/elements?usedBy=FB-999", 400, "invalid_value", "usedBy")
	wantProblem(t, f.h, f.read, "/api/v1/elements?usedBy=F-001", 400, "invalid_value", "usedBy")
}

// TestUsedBySpecialCases: sub-capability over several levels, not
// upwards; sub-unit upwards, not downwards; 'Out of service' as target
// and intermediate link; 'Planned' planned, not in the target state; initiative in the
// target state; ring in old data.
func TestUsedBySpecialCases(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	if err := r.Update(func(tx store.Tx) error {
		if err := tx.SetSource("excel", 50); err != nil {
			return err
		}
		for _, e := range [][]string{
			{"F-P", "capability", "Ober"}, {"F-C", "capability", "Kind"}, {"F-CC", "capability", "Enkel"},
			{"A-C", "application", "Enkel-App"}, {"A-U", "application", "Team-App"},
			{"A-X", "application", "Alt-App", "retired"}, {"I-X", "it_system", "Alt-Server"},
			{"I-Y", "it_system", "Alter Zwischenserver", "retired"}, {"H-Y", "hardware", "Blech"},
			{"A-P", "application", "Plan-App", "planned"}, {"I-P", "it_system", "Plan-Server"},
			{"FB-A", "business_unit", "Bereich"}, {"FB-B", "business_unit", "Kindbereich"}, {"FB-U", "business_unit", "Unter"},
			{"FB-R1", "business_unit", "Ring 1"}, {"FB-R2", "business_unit", "Ring 2"}, {"A-R", "application", "Ring-App"},
			{"V-1", "initiative", "Enkel-App ablösen"},
		} {
			el := &model.Element{Key: e[0], Type: e[1], Attrs: map[string][]model.Value{}}
			importer.SetValue(el.Attrs, "name", "excel", e[2], "", "", now)
			if len(e) > 3 {
				importer.SetValue(el.Attrs, "lifecycle_status", "excel", e[3], "", "", now)
			}
			if e[1] == "initiative" {
				importer.SetValue(el.Attrs, "status", "excel", "planned", "", "", now)
				importer.SetValue(el.Attrs, "end_date", "excel", "2027-06-30", "", "", now)
			}
			if err := tx.PutElement(el); err != nil {
				return err
			}
		}
		for _, x := range [][]string{
			{"part_of", "F-C", "F-P"}, {"part_of", "F-CC", "F-C"},
			{"performs", "FB-A", "F-P"}, {"performs", "FB-B", "F-C"},
			{"supports", "A-C", "F-CC"}, {"supports", "A-X", "F-P"}, {"supports", "A-P", "F-P"},
			{"runs_on", "A-X", "I-X"}, {"runs_on", "A-C", "I-Y"}, {"runs_on", "I-Y", "H-Y"}, {"runs_on", "A-P", "I-P"},
			{"part_of", "FB-U", "FB-A"}, {"uses", "FB-U", "A-U"},
			{"part_of", "FB-R1", "FB-R2"}, {"part_of", "FB-R2", "FB-R1", "ring"}, {"uses", "FB-R1", "A-R"},
			{"affects", "V-1", "A-C", "replaces"},
		} {
			rel := &model.Relation{ID: x[0] + "|" + x[1] + "|" + x[2], Type: x[0], From: x[1], To: x[2], Attrs: map[string][]model.Value{}}
			if len(x) > 3 && x[3] == "ring" {
				rel.AllowRing = true // as when taking over old data
			} else if len(x) > 3 {
				importer.SetValue(rel.Attrs, "effect", "excel", x[3], "", "", now)
			}
			if err := tx.PutRelation(rel); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := picAt(t, r, model.ModeCurrent, "2026-11-07")
	for k, want := range map[string]map[string]string{
		"F-C":  {"FB-A": "über Ober", "FB-B": "führt aus"},
		"F-CC": {"FB-A": "über Ober › Kind", "FB-B": "über Kind"},
		"A-C":  {"FB-A": "über Ober › Kind › Enkel", "FB-B": "über Kind › Enkel"},
		"F-P":  {"FB-A": "führt aus"}, // not upwards: not FB-B
		"A-U":  {"FB-U": "direkt", "FB-A": "über Unter"},
		"A-X":  {}, "I-X": {}, // out of service: neither target nor intermediate link
		"I-Y": {}, "H-Y": {},
		"A-P": {"FB-A": "über Ober (geplant)"},
		"I-P": {"FB-A": "über Plan-App (geplant)"},
		"A-R": {"FB-R1": "direkt", "FB-R2": "über Ring 1"},
	} {
		if got := usersOf(p, k); !reflect.DeepEqual(got, want) {
			t.Errorf("current %s: %v, expected %v", k, got, want)
		}
	}
	if a := p.Elements["A-U"].Areas; a != 1 {
		t.Errorf("A-U: %d units, expected 1 (Unter belongs to Bereich)", a)
	}
	if a := p.Elements["A-R"].Areas; a != 2 {
		t.Errorf("A-R (ring): %d units, expected 2", a)
	}
	// target state after V-1: grandchild app gone, plan app is in operation there
	z := picAt(t, r, model.ModeTarget, "2027-07-01")
	for k, want := range map[string]map[string]string{
		"A-C":  {},
		"F-CC": {"FB-A": "über Ober › Kind", "FB-B": "über Kind"},
		"A-P":  {"FB-A": "über Ober"},
		"I-P":  {"FB-A": "über Plan-App"},
	} {
		if got := usersOf(z, k); !reflect.DeepEqual(got, want) {
			t.Errorf("target state %s: %v, expected %v", k, got, want)
		}
	}
}

// TestBusinessUnitFilter: list of business units by hierarchy, goals
// via the contributing capabilities, flag 'only via sub-units'
// and the filter in the graph (same rule as the map: areaShown).
func TestBusinessUnitFilter(t *testing.T) {
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	p := picAt(t, r, model.ModeCurrent, "2026-11-07")
	var list []string
	for _, u := range p.Units {
		list = append(list, strings.Repeat(">", u.Depth)+u.Key)
	}
	if want := "FB-005 FB-001 FB-006 FB-004 FB-002 >FB-003"; strings.Join(list, " ") != want {
		t.Errorf("business units %v, expected %s (by name, Innendienst under Vertrieb)", list, want)
	}
	for _, u := range p.Units {
		switch u.Key {
		case "FB-002":
			if u.Apps != 5 || strings.Join(u.Subunits, ",") != "FB-003" || u.Short != "VT" {
				t.Errorf("Vertrieb: %+v", u)
			}
		case "FB-003":
			if u.Apps != 1 || len(u.Subunits) != 0 {
				t.Errorf("Innendienst: %+v", u)
			}
		}
	}
	sub := func(k, org string) (found, onlySub bool) {
		for _, u := range append(p.Elements[k].Users, p.Elements[k].Contributors...) {
			if u.Key == org {
				return true, u.Sub
			}
		}
		return false, false
	}
	for _, c := range []struct {
		key, org       string
		found, onlySub bool
	}{
		{"A-001", "FB-002", true, true},  // only via Innendienst
		{"A-001", "FB-003", true, false}, // itself
		{"A-002", "FB-002", true, false},
		{"S-001", "FB-002", true, false}, // Vertrieb contributes to S-001
		{"S-002", "FB-004", true, false}, // Fertigung und Montage
		{"S-002", "FB-002", false, false},
	} {
		if f, s := sub(c.key, c.org); f != c.found || s != c.onlySub {
			t.Errorf("%s/%s: found %v, only via sub-units %v", c.key, c.org, f, s)
		}
	}
	if len(p.Elements["S-001"].Users) != 0 {
		t.Errorf("goal with 'used by': %+v", p.Elements["S-001"].Users)
	}

	// graph: failure of APP01 with filter Vertrieb; shown is only what the
	// map shows with the same filter (and the start element)
	for _, own := range []bool{false, true} {
		var g analysis.GraphResult
		testkit.View(t, r, func(tx store.Tx) (err error) {
			g, err = analysis.BuildGraph(tx, analysis.GraphQuery{Key: "I-002", Dir: "up", Depth: 5, Mode: model.ModeCurrent, Today: "2026-11-07", Area: "FB-002", AreaOwn: own})
			return err
		})
		var all analysis.GraphResult
		testkit.View(t, r, func(tx store.Tx) (err error) {
			all, err = analysis.BuildGraph(tx, analysis.GraphQuery{Key: "I-002", Dir: "up", Depth: 5, Mode: model.ModeCurrent, Today: "2026-11-07"})
			return err
		})
		shownKeys := map[string]bool{}
		for _, n := range g.Nodes {
			shownKeys[n.Key] = true
		}
		for _, n := range all.Nodes {
			if n.Key == "I-002" {
				continue
			}
			want := analysis.AreaShown(p, n.Key, n.Type, "FB-002", !own)
			if shownKeys[n.Key] != want {
				t.Errorf("without sub-units=%v: %s shown %v, expected %v", own, n.Key, shownKeys[n.Key], want)
			}
		}
		if g.Filtered == 0 {
			t.Errorf("without sub-units=%v: nothing hidden", own)
		}
		if shownKeys["FB-003"] == own {
			t.Errorf("without sub-units=%v: Innendienst shown %v", own, shownKeys["FB-003"])
		}
	}
}

// TestBusinessUnitsInUI: the UI reads 'used by',
// number of units and list of business units from the server's picture and
// computes no chain itself; filter and colour mode exist on the map
// and graph.
func TestBusinessUnitsInUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, s := range []string{"picOf(e).users", "picOf(e).areas", "P.units", "pe.contributors", "u.sub", "p.set('area'", "p.set('areaSub'"} {
		if !strings.Contains(src, s) {
			t.Errorf("web/app.js: %q missing", s)
		}
	}
	// 'performs' and 'uses' only as labels (language file), never as
	// a path: the UI does not compare with these relationship types.
	for _, s := range []string{"K.rel.performs", "K.rel.uses", "'" + model.RelPerforms + "'", "'" + model.RelUses + "'"} {
		if strings.Contains(src, s) {
			t.Errorf("web/app.js: %s occurs (only labels allowed)", s)
		}
	}
	h, err := fs.ReadFile(web.Files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`id="f-area"`, `id="gr-area"`, `id="f-area-sub" checked`, `id="gr-area-sub" checked`} {
		if !strings.Contains(string(h), s) {
			t.Errorf("web/index.html: %s missing", s)
		}
	}
	if n := strings.Count(string(h), `<option value="areas" data-t="type.business_unit"></option>`); n != 2 {
		t.Errorf("colour mode business units %d times, expected 2 (map, graph)", n)
	}
}
