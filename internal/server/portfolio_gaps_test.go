package server

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// portfolioGaps returns the keys per portfolio gap kind (16 to 20).
func (f *portfolioFixture) portfolioGaps(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	rep := gapReport(t, f.r, portfolioToday, 12)
	for _, id := range analysis.PortfolioGapKinds {
		keys := []string{}
		for _, g := range gapKind(t, rep, id).Items {
			keys = append(keys, g.Key)
		}
		slices.Sort(keys)
		out[id] = keys
	}
	return out
}

func (f *portfolioFixture) marks(t *testing.T) map[string]*analysis.Marks {
	t.Helper()
	var out map[string]*analysis.Marks
	testkit.View(t, f.r, func(tx store.Tx) (err error) {
		out, err = analysis.MapMarks(tx, lang.Default, portfolioToday, 12)
		return err
	})
	return out
}

// TestPortfolioGaps: for each of the kinds 16 to 20 an application that has
// the gap and one that has not, with severity and effect. The marks of the map
// stay as they are.
func TestPortfolioGaps(t *testing.T) {
	f := portfolioSetup(t)
	before := f.marks(t)
	f.rate(t, "A-007", "1", "2", "eliminate", "")          // no initiative at all
	f.rate(t, "A-009", "1", "3", "eliminate", "Altsystem") // V-002 retires it; phasing out
	f.rate(t, "A-003", "3", "2", "migrate", "")            // V-001 only changes it
	f.rate(t, "A-001", "4", "2", "migrate", "")            // V-001 replaces it
	f.rate(t, "A-005", "3", "3", "tolerate", "")           // suggestion: invest
	f.rate(t, "A-006", "3", "3", "tolerate", "reicht so")  // with a rationale
	f.rate(t, "A-004", "4", "3", "invest", "")             // open, but only a hint
	f.rate(t, "A-008", "3", "", "", "")                    // one rating missing, A-002: both
	want := map[string][]string{
		model.GapEliminateWithoutInitiative: {"A-007"},
		model.GapMigrateWithoutSuccessor:    {"A-003"},
		model.GapDecisionAgainstGrid:        {"A-005"},
		model.GapAssessmentAgainstFacts:     {"A-009"},
		model.GapApplicationUnassessed:      {"A-002", "A-008"},
	}
	if got := f.portfolioGaps(t); !reflect.DeepEqual(got, want) {
		t.Errorf("gaps %v, want %v", got, want)
	}
	rep := gapReport(t, f.r, portfolioToday, 12)
	for id, w := range map[string][3]string{ // severity, effect, text
		model.GapEliminateWithoutInitiative: {model.SevMedium, model.EffectRetires, "Soll eliminiert werden, aber kein Vorhaben nimmt sie außer Betrieb oder löst sie ab"},
		model.GapMigrateWithoutSuccessor:    {model.SevMedium, model.EffectReplaces, "Soll migriert werden, aber es gibt weder einen Nachfolger noch ein Vorhaben, das sie ablöst"},
		model.GapDecisionAgainstGrid:        {model.SevLow, "", "Die Entscheidung „tolerieren“ weicht vom Vorschlag „investieren“ ab, eine Begründung fehlt."},
		model.GapAssessmentAgainstFacts:     {model.SevLow, "", "Technische Qualität 3, aber der Lebenszyklus ist „Auslaufend“."},
		model.GapApplicationUnassessed:      {model.SevLow, "", "Es fehlt: Technische Qualität"},
	} {
		k := gapKind(t, rep, id)
		g := k.Items[len(k.Items)-1]
		if id == model.GapApplicationUnassessed {
			g = k.Items[slices.IndexFunc(k.Items, func(g analysis.Gap) bool { return g.Key == "A-008" })]
		}
		if k.Inactive || g.Severity != w[0] || g.Effect != w[1] || g.Text != w[2] {
			t.Errorf("%s: inactive %v, %+v", id, k.Inactive, g)
		}
	}
	if after := f.marks(t); !reflect.DeepEqual(after, before) {
		t.Error("ratings and decisions changed the marks of the map")
	}
	// expired support without a successor in time as the other fact
	f.set(t, "A-002", model.AttrBusinessValue, "4", model.AttrTechnicalQuality, "4", model.AttrVendorSupportUntil, "2026-06-30")
	if got := f.portfolioGaps(t)[model.GapAssessmentAgainstFacts]; !slices.Equal(got, []string{"A-002", "A-009"}) {
		t.Errorf("against the facts: %v", got)
	}
}

// TestPortfolioGapUnassessed: once one application is rated, kind 20 lists
// those with one missing rating and those with none; planned and retired
// ones do not count, phasing out and without a lifecycle do.
func TestPortfolioGapUnassessed(t *testing.T) {
	f := portfolioSetup(t)
	f.rate(t, "A-001", "4", "2", "", "")
	f.set(t, "A-002", model.AttrBusinessValue, "3")    // quality missing
	f.set(t, "A-003", model.AttrTechnicalQuality, "3") // value missing
	f.set(t, "A-004", model.AttrLifecycleStatus, "planned")
	f.set(t, "A-005", model.AttrLifecycleStatus, "retired")
	f.set(t, "A-006", model.AttrLifecycleStatus, "")
	texts := map[string]string{}
	for _, g := range gapKind(t, gapReport(t, f.r, portfolioToday, 12), model.GapApplicationUnassessed).Items {
		texts[g.Key] = g.Text
	}
	const none = "Es fehlt: Fachlicher Wert, Technische Qualität"
	want := map[string]string{"A-002": "Es fehlt: Technische Qualität", "A-003": "Es fehlt: Fachlicher Wert",
		"A-006": none, "A-007": none, "A-008": none, "A-009": none}
	if !reflect.DeepEqual(texts, want) {
		t.Errorf("unassessed: %v, want %v", texts, want)
	}
}

// TestPortfolioGapsInactive: without a rating the kinds are not applied,
// not even with a decision; a rating at a retired application changes
// nothing, one rating at one in use is enough.
func TestPortfolioGapsInactive(t *testing.T) {
	f := portfolioSetup(t)
	check := func(name string, inactive bool) {
		t.Helper()
		rep := gapReport(t, f.r, portfolioToday, 12)
		for i, id := range analysis.PortfolioGapKinds {
			if k := gapKind(t, rep, id); k.No != 16+i || k.Inactive != inactive || inactive && len(k.Items) != 0 {
				t.Errorf("%s: kind %d %s inactive %v, %d items", name, k.No, id, k.Inactive, len(k.Items))
			}
		}
		_, items := f.report(t, "")
		for key, it := range items {
			if it.Gaps == nil || inactive && len(it.Gaps) != 0 {
				t.Errorf("%s: %s gaps %v", name, key, it.Gaps)
			}
		}
	}
	check("no rating", true)
	f.set(t, "A-007", decisionAttr, "eliminate")
	check("decision only", true)
	f.set(t, "A-009", model.AttrBusinessValue, "1", model.AttrLifecycleStatus, "retired")
	check("rating at a retired application", true)
	f.set(t, "A-008", model.AttrBusinessValue, "3")
	check("one rating", false)
	if got := f.portfolioGaps(t)[model.GapEliminateWithoutInitiative]; !slices.Equal(got, []string{"A-007"}) {
		t.Errorf("decision without own rating: %v", got)
	}
}

// TestPortfolioGapsEverywhere: gap analysis, /api/v1/gaps and the portfolio
// name the same gaps; a target state has none.
func TestPortfolioGapsEverywhere(t *testing.T) {
	f := portfolioSetup(t)
	f.rate(t, "A-007", "3", "3", "eliminate", "")
	f.rate(t, "A-009", "1", "3", "migrate", "")
	f.rate(t, "A-003", "3", "2", "migrate", "")
	type entry struct{ key, kind, severity, text, effect string }
	collect := func(path string) (out []entry) {
		rec := call(f.adm, "GET", path, "", nil)
		var rep analysis.GapReport
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &rep) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		for _, k := range rep.Kinds {
			for _, g := range k.Items {
				if slices.Contains(analysis.PortfolioGapKinds, k.ID) {
					out = append(out, entry{g.Key, k.ID, g.Severity, g.Text, g.Effect})
				}
			}
		}
		return out
	}
	sorted := func(l []entry) []entry {
		slices.SortFunc(l, func(a, b entry) int { return strings.Compare(a.key+a.kind, b.key+b.kind) })
		return l
	}
	fromPortfolio := func(query string) (out []entry) {
		_, items := f.report(t, query)
		for key, it := range items {
			for _, g := range it.Gaps {
				if g.Title == "" {
					t.Errorf("%s %s without a title", key, g.Kind)
				}
				out = append(out, entry{key, g.Kind, g.Severity, g.Text, g.Effect})
			}
		}
		return out
	}
	ui := sorted(collect("/api/gaps?date=" + portfolioToday))
	if len(ui) < 8 || !slices.Equal(ui, sorted(collect("/api/v1/gaps"))) || !slices.Equal(ui, sorted(fromPortfolio(""))) {
		t.Errorf("gap analysis, /api/v1/gaps and portfolio differ: %v", ui)
	}
	if got := fromPortfolio("?mode=target&date=2027-04-01"); len(got) != 0 {
		t.Errorf("target state: %v", got)
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		pic, err := analysis.BuildPicture(tx, prio, "de", model.ModeTarget, "2027-04-01", portfolioToday)
		if err != nil {
			return err
		}
		rep, err := analysis.GapsIn(tx, prio, "de", pic, 12)
		for _, id := range analysis.PortfolioGapKinds {
			if len(gapKind(t, rep, id).Items) != 0 {
				t.Errorf("target state: kind %s has items", id)
			}
		}
		return err
	})
}

// TestPortfolioGapInitiative: an initiative created with the effect the gap
// names closes it, as soon as it has an end; the preview of consequences
// says when a change of an initiative opens one.
func TestPortfolioGapInitiative(t *testing.T) {
	f := portfolioSetup(t)
	f.rate(t, "A-007", "1", "1", "eliminate", "")
	f.rate(t, "A-003", "3", "2", "migrate", "")
	f.rate(t, "A-009", "1", "1", "eliminate", "")
	for kind, key := range map[string]string{model.GapEliminateWithoutInitiative: "A-007", model.GapMigrateWithoutSuccessor: "A-003"} {
		k := gapKind(t, gapReport(t, f.r, portfolioToday, 12), kind)
		if len(k.Items) != 1 || k.Items[0].Key != key {
			t.Fatalf("%s: %+v", kind, k.Items)
		}
		b, _ := json.Marshal(map[string]any{"type": model.TypeInitiative, "key": "V-9" + key[2:], "name": "Neu " + key, "affects": key, "effect": k.Items[0].Effect,
			"attrs": map[string]string{model.AttrStatus: model.StatusPlanned, model.AttrEndDate: "2027-06-30"}})
		if rec := call(f.adm, "POST", "/api/manual/element", string(b), nil); rec.Code != 200 {
			t.Fatalf("%s: %d %s", b, rec.Code, rec.Body.String())
		}
		if left := f.portfolioGaps(t)[kind]; len(left) != 0 {
			t.Errorf("%s still open: %v", kind, left)
		}
	}
	code, a, raw := postPreview(t, f.adm, "/api/manual/attr", map[string]any{"key": "V-002", "attr": model.AttrStatus, "value": model.StatusOnHold})
	if code != 200 || !slices.ContainsFunc(a.Today.New, func(g analysis.GapChange) bool {
		return g.Gap.Key == "A-009" && g.Kind == model.GapEliminateWithoutInitiative
	}) {
		t.Errorf("preview: %d %s", code, raw)
	}
}

// TestPortfolioGapsUI runs the side panel with the answers of the server:
// each statement stands there once, with the severity of its gap, and the
// button sends the effect the gap names. The gap page passes on the effect.
func TestPortfolioGapsUI(t *testing.T) {
	src := readWeb(t, "app.js")
	if !strings.Contains(funcBody(t, src, "async function renderGaps("), "openCreate(g.key, g.effect || null)") {
		t.Error("renderGaps: the button does not pass on the effect of the gap")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: install node to run the rest of this test")
	}
	f := portfolioSetup(t)
	f.rate(t, "A-007", "3", "3", "eliminate", "")
	f.rate(t, "A-003", "3", "2", "migrate", "")
	f.rate(t, "A-002", "4", "4", "invest", "")
	got := runPortfolioUI(t, node, f.adm, map[string]any{"keys": []string{"A-007", "A-003", "A-002", "A-008"}}).Panels
	for key, want := range map[string][]string{
		"A-007": {"mittel Eliminieren ohne Vorhaben: Soll eliminiert", "niedrig Entscheidung weicht vom Vorschlag ab: Die Entscheidung"},
		"A-003": {"mittel Migrieren ohne Nachfolger: Soll migriert"},
		"A-002": {"Noch kein Vorhaben setzt die Entscheidung um."},
		"A-008": {"niedrig Anwendung nicht vollständig bewertet: Es fehlt: Fachlicher Wert, Technische Qualität"},
	} {
		for _, w := range want {
			if strings.Count(got[key].Text, w) != 1 {
				t.Errorf("%s: %q not exactly once in %s", key, w, got[key].Text)
			}
		}
		if open := strings.Contains(got[key].Text, "Noch kein Vorhaben setzt"); open != (key == "A-002") {
			t.Errorf("%s: open decision said twice or not at all: %s", key, got[key].Text)
		}
	}
	if strings.Contains(got["A-008"].Text, "Noch kein Vorschlag") {
		t.Errorf("A-008: missing ratings said twice: %s", got["A-008"].Text)
	}
	for key, effect := range map[string]string{"A-007": model.EffectRetires, "A-003": model.EffectReplaces, "A-002": model.EffectChanges} {
		if p := got[key]; !p.Button || p.Sent["effect"] != effect || p.Sent["affects"] != key {
			t.Errorf("%s: button %v sent %v, want %s", key, p.Button, p.Sent, effect)
		}
	}
	if got["A-008"].Button {
		t.Error("A-008: button although an initiative does not help")
	}
}
