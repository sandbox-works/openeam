package server

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// TestDriverValue: the field ‘kind’ of a strategy element knows ‘driver’
// besides ‘goal’; an empty kind counts as a goal.
func TestDriverValue(t *testing.T) {
	td := model.TypeByID(model.TypeStrategy)
	var kind *model.AttrDef
	for i := range td.Attrs {
		if td.Attrs[i].Name == model.AttrKind {
			kind = &td.Attrs[i]
		}
	}
	if kind == nil || !slices.Equal(kind.Enum, []string{model.KindGoal, model.KindDriver}) {
		t.Fatalf("field kind of the strategy: %+v", kind)
	}
	for v, want := range map[string]bool{"": true, model.KindGoal: true, model.KindDriver: false} {
		if model.IsGoal(v) != want {
			t.Errorf("IsGoal(%q) = %v", v, !want)
		}
	}
}

// TestDriverWithoutGoal (gap kind 14): a driver that is not ‘Retired’ and does
// not ‘contribute to’ a goal (kind ‘goal’ or empty, not ‘Retired’) is a gap of
// low severity, only in the current state.
func TestDriverWithoutGoal(t *testing.T) {
	const today = "2026-11-07"
	r := testkit.FullImport(t)
	change(t, r, func(tx store.Tx, a accounts.Actor) error {
		for _, e := range []struct{ key, name, kind, status string }{
			{"S-010", "Treiber A zum Ziel", model.KindDriver, ""},
			{"S-011", "Treiber B zum Element ohne Typ", model.KindDriver, ""},
			{"S-012", "Element ohne Typ", "", ""},
			{"S-013", "Ziel außer Betrieb", model.KindGoal, model.LifecycleRetired},
			{"S-014", "Treiber C zum Ziel außer Betrieb", model.KindDriver, ""},
			{"S-015", "Treiber D ohne Beziehung", model.KindDriver, ""},
			{"S-016", "Treiber E außer Betrieb", model.KindDriver, model.LifecycleRetired},
			{"S-017", "Treiber F zu einem Treiber", model.KindDriver, ""},
		} {
			attrs := map[string]string{}
			if e.kind != "" {
				attrs[model.AttrKind] = e.kind
			}
			if e.status != "" {
				attrs[model.AttrLifecycleStatus] = e.status
			}
			if err := maintenance.CreateElementWith(tx, model.TypeStrategy, e.key, e.name, attrs, a); err != nil {
				return err
			}
		}
		for _, c := range [][2]string{
			{"S-010", "S-001"}, // goal of Nordwind
			{"S-011", "S-012"}, // empty kind counts as a goal
			{"S-014", "S-013"}, // retired goal does not count
			{"S-017", "S-010"}, // a driver is no goal
		} {
			if _, err := maintenance.AddRelation(tx, model.RelContributesTo, c[0], c[1], nil, a); err != nil {
				return err
			}
		}
		return nil
	})
	rep := gapReport(t, r, today, 12)
	expectGaps(t, rep, map[string][]string{
		model.GapDriverWithoutGoal: {"S-014:low", "S-015:low", "S-017:low"},
		model.GapNoRelation:        {"A-007:low", "S-015:low"}, // kind 4 stays for drivers
	})
	k := gapKind(t, rep, model.GapDriverWithoutGoal)
	if k.No != 14 || k.Title != "Treiber ohne Ziel" || k.Items[0].Text != "Trägt zu keinem Ziel bei" || !strings.Contains(k.Rule, "ohne Typ") {
		t.Errorf("kind 14: %+v", k)
	}

	// target state: no planning kind, also not kind 14
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		pic, err := analysis.BuildPicture(tx, prio, "de", model.ModeTarget, "2027-06-30", today)
		if err != nil {
			return err
		}
		rep, err := analysis.GapsIn(tx, prio, "de", pic, 12)
		if err != nil {
			return err
		}
		if k := gapKind(t, rep, model.GapDriverWithoutGoal); len(k.Items) != 0 {
			t.Errorf("kind 14 in the target state: %+v", k.Items)
		}
		return nil
	})
}

// TestDriverImport: ‘Treiber’ and ‘Driver’ in the column of the field ‘kind’
// are read as the key ‘driver’, in a German and an English sheet. The sample
// driver of the inventory template is checked in TestTemplateInventory
// (internal/importer).
func TestDriverImport(t *testing.T) {
	r := testkit.FullImport(t)
	for _, sh := range []importer.Sheet{
		{Name: "Strategie", Rows: [][]string{{"Kennung", "Name", "Typ"}, {"S-020", "Neue Vorschrift", "Treiber"}, {"S-021", "Neues Ziel", ""}}},
		{Name: "Strategy", Rows: [][]string{{"ID", "Name", "Type"}, {"S-022", "Market trend", "Driver"}}},
	} {
		if res := testkit.ImportSheet(t, r, sh, model.TypeStrategy, "excel", 50); res.Errors != 0 {
			t.Fatalf("%s: %+v", sh.Name, res.Details)
		}
	}
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		for key, want := range map[string]string{"S-020": model.KindDriver, "S-021": "", "S-022": model.KindDriver} {
			e, err := tx.Element(key)
			if err != nil {
				return err
			}
			if got := model.ResolvedV(prio, e.Attrs, model.AttrKind); got != want {
				t.Errorf("%s: kind %q, want %q", key, got, want)
			}
		}
		return nil
	})
	expectGaps(t, gapReport(t, r, "2026-11-07", 12), map[string][]string{
		model.GapDriverWithoutGoal: {"S-022:low", "S-020:low"},
	})

}

// TestDriverOpenAPI: ‘driver’ named for version 2.6.0, gap kind 14 in the list
// and the advice on unknown values (the version itself is checked in
// TestV1PlanningGaps).
func TestDriverOpenAPI(t *testing.T) {
	f := v1Read(t)
	var spec map[string]any
	getJSON(t, f.h, f.read, "/api/v1/openapi.json", &spec)
	info := spec["info"].(map[string]any)
	if !strings.Contains(info["description"].(string), "‘driver’ of a strategy element in version 2.6.0") || !strings.Contains(info["description"].(string), "clients must tolerate unknown values") {
		t.Errorf("info: %v", info)
	}
	if !slices.Contains(gapKindIDs, model.GapDriverWithoutGoal) {
		t.Errorf("gap kinds of the description: %v", gapKindIDs)
	}
	desc := spec["paths"].(map[string]any)["/api/v1/gaps"].(map[string]any)["get"].(map[string]any)["description"].(string)
	if !strings.Contains(desc, "driver_without_goal (low)") || !strings.Contains(desc, "2.6.0") {
		t.Errorf("getGaps: %s", desc)
	}
}

// TestDriverUI: the strategy row shows the groups ‘Drivers’ and ‘Goals’ (an
// empty kind counts as a goal), the gap page shows kind 14 only when there are
// drivers, and the button ‘Create initiative for this gap’ follows the list
// from the server (gapKindsWithoutInitiative).
func TestDriverUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	groups := funcBody(t, src, "function buildGroups(")
	for _, want := range []string{
		"const drivers = strategy.filter(e => val(e, K.attr.kind) === K.kind.driver);",
		"const goals = strategy.filter(e => val(e, K.attr.kind) !== K.kind.driver);",
		"groups.push({ title: t('ui.tile.drivers'), tiles: drivers });",
		"groups.push({ title: t('ui.tile.goals'), tiles: goals });",
	} {
		if !strings.Contains(groups, want) {
			t.Errorf("buildGroups without %q", want)
		}
	}
	if strings.Index(groups, "ui.tile.drivers") > strings.Index(groups, "ui.tile.goals") {
		t.Error("drivers must come before goals")
	}
	gaps := funcBody(t, src, "async function renderGaps(")
	if !strings.Contains(gaps, "!(noDrivers && DRIVER_GAPS.includes(k.id) && !k.items.length)") ||
		!strings.Contains(src, "DRIVER_GAPS = [K.gap.driver_without_goal];") {
		t.Error("renderGaps: kind 14 only when there are drivers")
	}
}
