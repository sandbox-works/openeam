package server

import (
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestBusinessUnitsInGapAnalysis: action needed names the topmost using
// business units, the same on the map (⚠), in the gap analysis and in /api/v1;
// gap kind ‘capability without a performing business unit’ with coverage via
// the parent capability.
func TestBusinessUnitsInGapAnalysis(t *testing.T) {
	old := apiToday
	apiToday = func() string { return "2026-11-07" }
	t.Cleanup(func() { apiToday = old })
	f := v1Setup(t)
	testkit.FBImport(t, f.r)
	rep := gapReport(t, f.r, "2026-11-07", 12)
	expectGaps(t, rep, map[string][]string{
		model.GapSupport: {"I-002:medium", "A-001:medium"},
		// Angebotserstellung (F-006) is covered via Vertrieb (F-001)
		model.GapNoBusinessUnit: {"F-008:low"},
		model.GapRing:           {},
	})
	texts := map[string]string{}
	for _, g := range gapKind(t, rep, model.GapSupport).Items {
		texts[g.Key] = g.Text
	}
	for k, want := range map[string]string{
		"A-001": "kein Nachfolger. Genutzt von: Finanzen, Produktion, Vertrieb",
		"I-002": ". Genutzt von: Finanzen, Geschäftsführung, Produktion, Vertrieb",
	} {
		if !strings.HasSuffix(texts[k], want) {
			t.Errorf("%s: %q does not end with %q", k, texts[k], want)
		}
	}
	if g := gapKind(t, rep, model.GapNoBusinessUnit).Items[0]; g.Text != "Keine Organisationseinheit führt sie aus (auch keine übergeordnete Fähigkeit)" {
		t.Errorf("text: %q", g.Text)
	}
	// the same texts on the map and in the API
	var marks map[string]*analysis.Marks
	testkit.View(t, f.r, func(tx store.Tx) (err error) {
		marks, err = analysis.MapMarks(tx, lang.Default, "2026-11-07", 12)
		return err
	})
	var a1 APIElement
	getJSON(t, f.h, f.read, "/api/v1/elements/A-001", &a1)
	if marks["A-001"].Action != texts["A-001"] || a1.Reasons[model.DerivedActionNeeded] != texts["A-001"] {
		t.Errorf("map %q, API %q, gap %q", marks["A-001"].Action, a1.Reasons[model.DerivedActionNeeded], texts["A-001"])
	}
	if len(marks["F-008"].Gaps) != 1 { // only ‘without application’, the new kind gives no dashed border
		t.Errorf("marks F-008: %v", marks["F-008"].Gaps)
	}
	var fr analysis.GapReport
	if code := getJSON(t, f.h, f.read, "/api/v1/gaps?kind=no_business_unit,ring", &fr); code != 200 || len(fr.Kinds) != 2 || fr.Total != 1 {
		t.Errorf("v1 kind=no_business_unit,ring: %d %+v", code, fr)
	}

	// without business units: no message and no addition (Nordwind alone)
	plain := gapReport(t, testkit.FullImport(t), "2026-11-07", 12)
	expectGaps(t, plain, map[string][]string{model.GapNoBusinessUnit: {}})
	for _, g := range gapKind(t, plain, model.GapSupport).Items {
		if strings.Contains(g.Text, "Genutzt von") {
			t.Errorf("without business units: %q", g.Text)
		}
	}
}

// TestGapBusinessUnitSubCapability: a sub-capability counts as
// covered if a parent capability, also over several levels,
// has a performing business unit; upwards it does not apply. A
// business unit ‘Retired’ counts neither as coverage nor as a trigger.
func TestGapBusinessUnitSubCapability(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	build := func(fbState string) {
		if err := r.Update(func(tx store.Tx) error {
			if err := tx.SetSource("excel", 50); err != nil {
				return err
			}
			for _, e := range [][]string{{"F-1", "capability", "Ober"}, {"F-2", "capability", "Mitte"}, {"F-3", "capability", "Unten"},
				{"F-9", "capability", "Allein"}, {"FB-1", "business_unit", "Bereich"}, {"FB-2", "business_unit", "Mitte-Bereich"}} {
				el := &model.Element{Key: e[0], Type: e[1], Attrs: map[string][]model.Value{}}
				importer.SetValue(el.Attrs, "name", "excel", e[2], "", "", now)
				if e[1] == "business_unit" && fbState != "" {
					importer.SetValue(el.Attrs, "lifecycle_status", "excel", fbState, "", "", now)
				}
				if err := tx.PutElement(el); err != nil {
					return err
				}
			}
			for _, x := range [][3]string{{"part_of", "F-2", "F-1"}, {"part_of", "F-3", "F-2"}, {"performs", "FB-1", "F-1"}} {
				if err := tx.PutRelation(&model.Relation{ID: x[0] + "|" + x[1] + "|" + x[2], Type: x[0], From: x[1], To: x[2], Attrs: map[string][]model.Value{}}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	build("")
	expectGaps(t, gapReport(t, r, "2026-11-07", 12), map[string][]string{model.GapNoBusinessUnit: {"F-9:low"}})

	// only the middle capability is performed: the upper one stays open
	if err := r.Update(func(tx store.Tx) error {
		if err := tx.DeleteRelation("performs|FB-1|F-1"); err != nil {
			return err
		}
		return tx.PutRelation(&model.Relation{ID: "performs|FB-2|F-2", Type: "performs", From: "FB-2", To: "F-2", Attrs: map[string][]model.Value{}})
	}); err != nil {
		t.Fatal(err)
	}
	expectGaps(t, gapReport(t, r, "2026-11-07", 12), map[string][]string{model.GapNoBusinessUnit: {"F-9:low", "F-1:low"}})

	// all business units retired: there is none, so no message
	build("retired")
	expectGaps(t, gapReport(t, r, "2026-11-07", 12), map[string][]string{model.GapNoBusinessUnit: {}})
}

// TestGapRing: rings from old data are reported, one per ring, with the path;
// several parents are not a ring.
func TestGapRing(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	if err := r.Update(func(tx store.Tx) error {
		if err := tx.SetSource("excel", 50); err != nil {
			return err
		}
		for _, e := range [][]string{{"FB-1", "business_unit", "Vertrieb"}, {"FB-2", "business_unit", "Innendienst"}, {"FB-3", "business_unit", "Service"},
			{"FB-4", "business_unit", "Team"}, {"F-1", "capability", "Selbst"}, {"F-2", "capability", "A"}, {"F-3", "capability", "B"}, {"F-4", "capability", "C"}} {
			el := &model.Element{Key: e[0], Type: e[1], Attrs: map[string][]model.Value{}}
			importer.SetValue(el.Attrs, "name", "excel", e[2], "", "", now)
			if err := tx.PutElement(el); err != nil {
				return err
			}
		}
		for _, x := range [][2]string{{"FB-1", "FB-2"}, {"FB-2", "FB-1"}, {"FB-4", "FB-1"}, {"FB-4", "FB-3"}, // team under two units: not a ring
			{"F-1", "F-1"}, {"F-2", "F-3"}, {"F-3", "F-4"}, {"F-4", "F-2"}} {
			rel := &model.Relation{ID: model.RelPartOf + "|" + x[0] + "|" + x[1], Type: model.RelPartOf, From: x[0], To: x[1], Attrs: map[string][]model.Value{}}
			rel.AllowRing = true // as when taking over old data
			if err := tx.PutRelation(rel); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rep := gapReport(t, r, "2026-11-07", 12)
	expectGaps(t, rep, map[string][]string{model.GapRing: {"F-2:medium", "F-1:medium", "FB-1:medium"}}) // by name
	want := map[string]string{
		"FB-1": "Ring in „ist Teil von“: Vertrieb › Innendienst › Vertrieb",
		"F-1":  "Ring in „ist Teil von“: Selbst › Selbst",
		"F-2":  "Ring in „ist Teil von“: A › B › C › A",
	}
	for _, g := range gapKind(t, rep, model.GapRing).Items {
		if g.Text != want[g.Key] {
			t.Errorf("%s: %q, want %q", g.Key, g.Text, want[g.Key])
		}
	}
}

// TestGraphBusinessUnitsFirst: in the summary the business units come first.
func TestGraphBusinessUnitsFirst(t *testing.T) {
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	var g analysis.GraphResult
	testkit.View(t, r, func(tx store.Tx) (err error) {
		g, err = analysis.BuildGraph(tx, analysis.GraphQuery{Key: "I-002", Dir: "up", Depth: 5, Mode: model.ModeCurrent, Today: "2026-11-07"})
		return err
	})
	if len(g.Summary) == 0 || g.Summary[0].Type != "business_unit" || !strings.HasPrefix(g.SummaryText, "6 Organisationseinheiten, ") {
		t.Errorf("summary: %q %+v", g.SummaryText, g.Summary)
	}
}
