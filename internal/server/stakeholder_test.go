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
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// TestStakeholderModel: the element type stakeholder with its fields and the
// relation 'has a concern about' from stakeholders and organization units to
// strategy elements; 'depends on' and 'affects' leave stakeholders out.
func TestStakeholderModel(t *testing.T) {
	td := model.TypeByID(model.TypeStakeholder)
	if td == nil {
		t.Fatal("no element type stakeholder")
	}
	kind := td.Attr(model.AttrStakeholderKind)
	if kind == nil || !slices.Equal(kind.Enum, []string{model.StakeholderInternal, model.StakeholderExternal}) {
		t.Errorf("field stakeholder_kind: %+v", kind)
	}
	for _, a := range []string{model.AttrName, model.AttrDescription, model.AttrResponsible, model.AttrLifecycleStatus,
		model.AttrState, model.AttrValidFrom, model.AttrValidUntil} {
		if td.Attr(a) == nil {
			t.Errorf("stakeholder without field %s", a)
		}
	}
	for _, c := range []struct {
		rel, from, to string
		ok            bool
	}{
		{model.RelHasConcern, model.TypeStakeholder, model.TypeStrategy, true},
		{model.RelHasConcern, model.TypeBusinessUnit, model.TypeStrategy, true},
		{model.RelHasConcern, model.TypeStakeholder, model.TypeCapability, false},
		{model.RelHasConcern, model.TypeApplication, model.TypeStrategy, false},
		{model.RelHasConcern, model.TypeStrategy, model.TypeStakeholder, false},
		{model.RelPartOf, model.TypeStakeholder, model.TypeStakeholder, true},
		{model.RelReplaces, model.TypeStakeholder, model.TypeStakeholder, true},
		{model.RelDependsOn, model.TypeStakeholder, model.TypeApplication, false},
		{model.RelDependsOn, model.TypeApplication, model.TypeStakeholder, false},
		{model.RelDependsOn, model.TypeBusinessUnit, model.TypeApplication, false},
		{model.RelDependsOn, model.TypeApplication, model.TypeITSystem, true},
		{model.RelAffects, model.TypeInitiative, model.TypeStakeholder, false},
		{model.RelAffects, model.TypeInitiative, model.TypeBusinessUnit, true},
		{model.RelPerforms, model.TypeStakeholder, model.TypeCapability, false},
		{model.RelUses, model.TypeStakeholder, model.TypeApplication, false},
	} {
		if known, ok := model.RelTypeOK(c.rel, c.from, c.to); !known || ok != c.ok {
			t.Errorf("%s %s > %s: known %v ok %v, want ok %v", c.rel, c.from, c.to, known, ok, c.ok)
		}
	}
	if analysis.RelImpact(model.RelHasConcern) != model.ImpactNone {
		t.Errorf("has_concern: impact %q, want none", analysis.RelImpact(model.RelHasConcern))
	}
	// the button 'Create initiative for this gap' never at a stakeholder
	if slices.Contains(maintenance.GapInitiativeTypes(), model.TypeStakeholder) {
		t.Error("stakeholder in gapInitiativeTypes")
	}
	// key suggestion SH- in both languages
	r := testkit.FullImport(t)
	for _, lng := range []string{"de", "en"} {
		testkit.View(t, r, func(tx store.Tx) error {
			k, err := maintenance.SuggestKey(tx, lng, model.TypeStakeholder)
			if err == nil && k != "SH-001" {
				t.Errorf("%s: suggested key %q, want SH-001", lng, k)
			}
			return err
		})
	}
}

// TestStakeholderConcerns: concerns by hand and over HTTP, the messages for
// relations that are not allowed (stakeholder and organization unit), no
// impact in the dependency graph.
func TestStakeholderConcerns(t *testing.T) {
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	change(t, r, func(tx store.Tx, a accounts.Actor) error {
		if err := maintenance.CreateElementWith(tx, model.TypeStakeholder, "SH-001", "Kunden",
			map[string]string{model.AttrStakeholderKind: model.StakeholderExternal}, a); err != nil {
			return err
		}
		if _, err := maintenance.AddRelation(tx, model.RelHasConcern, "SH-001", "S-002", nil, a); err != nil {
			return err
		}
		_, err := maintenance.AddRelation(tx, model.RelHasConcern, "FB-001", "S-002", nil, a)
		return err
	})
	sv := &Server{repo: r}
	h := loggedIn(t, sv, model.RoleArchitect)
	rec := call(h, "POST", "/api/manual/element", `{"type":"stakeholder","key":"SH-002","name":"Betriebsrat","attrs":{"stakeholder_kind":"intern"}}`, nil)
	if rec.Code != 200 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(h, "POST", "/api/manual/relation", `{"type":"hat Anliegen","from":"SH-002","to":"S-001"}`, nil)
	if rec.Code != 200 {
		t.Errorf("has_concern by its display: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range []struct{ body, want string }{
		{`{"type":"depends_on","from":"SH-002","to":"A-001"}`, "Für Stakeholder gibt es „hat Anliegen“ (zu Strategie-Elementen)."},
		{`{"type":"has_concern","from":"SH-002","to":"F-001"}`, "Für Stakeholder gibt es „hat Anliegen“"},
		{`{"type":"depends_on","from":"FB-001","to":"A-001"}`, "„nutzt“ (zu Anwendungssystemen) und „hat Anliegen“ (zu Strategie-Elementen)."},
		{`{"type":"affects","from":"V-001","to":"SH-002"}`, "Für Stakeholder gibt es"},
	} {
		rec := call(h, "POST", "/api/manual/relation", c.body, nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.body, rec.Code, rec.Body.String())
		}
	}
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		e, err := tx.Element("SH-002")
		if err != nil {
			return err
		}
		if got := model.ResolvedV(prio, e.Attrs, model.AttrStakeholderKind); got != model.StakeholderInternal {
			t.Errorf("SH-002: stakeholder_kind %q", got)
		}
		return nil
	})
	// English message
	if got := model.RelNotAllowed("err.relation.not_allowed", model.RelArg(model.RelDependsOn), model.TypeStakeholder, model.TypeApplication).In("en"); !strings.Contains(got, "Stakeholders have ‘has a concern about’ (to strategy elements).") {
		t.Errorf("English message: %s", got)
	}
	// graph: a concern has no impact, the goal does not reach its stakeholders
	for _, dir := range []string{"up", "down"} {
		res := graph(t, r, analysis.GraphQuery{Key: "S-002", Dir: dir, Mode: model.ModeCurrent, Lang: lang.Default})
		for _, n := range res.Nodes {
			if n.Key == "SH-001" || n.Key == "FB-001" {
				t.Errorf("graph %s from S-002 reaches %s", dir, n.Key)
			}
		}
	}
}

// TestStakeholderV1Model: /api/v1/model keeps 'except' as the first excluded
// type (deprecated) and lists all of them in 'exceptTypes'; OpenAPI 2.7.0
// names the additions.
func TestStakeholderV1Model(t *testing.T) {
	f := v1Read(t)
	var m struct {
		Types    []struct{ ID string } `json:"types"`
		RelTypes []APIRelType          `json:"relTypes"`
	}
	getJSON(t, f.h, f.read, "/api/v1/model", &m)
	if !slices.ContainsFunc(m.Types, func(x struct{ ID string }) bool { return x.ID == model.TypeStakeholder }) {
		t.Errorf("types: %+v", m.Types)
	}
	want := map[string]APIRelType{
		model.RelDependsOn:  {Except: model.TypeBusinessUnit, ExceptTypes: []string{model.TypeBusinessUnit, model.TypeStakeholder}},
		model.RelAffects:    {Except: model.TypeStakeholder, ExceptTypes: []string{model.TypeStakeholder}},
		model.RelHasConcern: {},
	}
	for _, rt := range m.RelTypes {
		w, ok := want[rt.Name]
		if !ok {
			if rt.Except != "" || rt.ExceptTypes != nil {
				t.Errorf("%s: except %q %v", rt.Name, rt.Except, rt.ExceptTypes)
			}
			continue
		}
		delete(want, rt.Name)
		if rt.Except != w.Except || !slices.Equal(rt.ExceptTypes, w.ExceptTypes) {
			t.Errorf("%s: except %q %v, want %q %v", rt.Name, rt.Except, rt.ExceptTypes, w.Except, w.ExceptTypes)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing relation types: %v", want)
	}
	var spec map[string]any
	getJSON(t, f.h, f.read, "/api/v1/openapi.json", &spec)
	info := spec["info"].(map[string]any)
	if info["version"] != "2.16.0" || !strings.Contains(info["description"].(string), "the element type stakeholder and the relationship type has_concern in version 2.7.0") ||
		!strings.Contains(info["description"].(string), "exceptTypes lists all of them") {
		t.Errorf("info: %v", info)
	}
}

// TestStakeholderImport: the sheet ‘Stakeholder’ is recognised by its name in
// both languages and by the aliases ‘Anspruchsgruppen’, ‘Interessengruppen’
// and ‘Stakeholders’; values and ‘has a concern about’ are read in German and
// English; the old sheet name ‘Fachbereiche’ still means organization units,
// also next to the stakeholders.
func TestStakeholderImport(t *testing.T) {
	for name, want := range map[string]string{
		"Stakeholder": model.TypeStakeholder, "Stakeholders": model.TypeStakeholder, "stakeholder": model.TypeStakeholder,
		"Anspruchsgruppen": model.TypeStakeholder, "Interessengruppen": model.TypeStakeholder, "Interest groups": model.TypeStakeholder,
		"Fachbereiche": model.TypeBusinessUnit, "Business units": model.TypeBusinessUnit, "Organisationseinheiten": model.TypeBusinessUnit,
	} {
		if got := importer.GuessTarget(name); got != want {
			t.Errorf("sheet %q: target %q, want %q", name, got, want)
		}
	}

	var units [][]string
	for _, s := range testkit.LoadSheets(t, "nordwind-fachbereiche.xlsx") {
		if s.Name == "Organisationseinheiten" {
			units = s.Rows
		}
	}
	for _, c := range []struct {
		lng          string
		stake, rels  importer.Sheet
		unitSheet    string
		wantKind     map[string]string
		wantConcerns int
	}{
		{"de",
			importer.Sheet{Name: "Anspruchsgruppen", Rows: [][]string{{"Kennung", "Name", "Stakeholder-Art"}, {"SH-001", "Kunden", "extern"}, {"SH-002", "Betriebsrat", "intern"}}},
			importer.Sheet{Name: "Beziehungen", Rows: [][]string{{"Beziehungstyp", "Von", "Nach"}, {"hat Anliegen", "SH-001", "S-002"}, {"hat Anliegen", "SH-002", "S-001"}, {"hat Anliegen", "FB-001", "S-002"}}},
			"Fachbereiche", map[string]string{"SH-001": model.StakeholderExternal, "SH-002": model.StakeholderInternal}, 3},
		{"en",
			importer.Sheet{Name: "Stakeholders", Rows: [][]string{{"ID", "Name", "Stakeholder type"}, {"SH-001", "Customers", "External"}, {"SH-002", "Works council", "internal"}}},
			importer.Sheet{Name: "Relationships", Rows: [][]string{{"Relationship type", "From", "To"}, {"has a concern about", "SH-001", "S-002"}, {"Has a concern about", "SH-002", "S-001"}, {"has_concern", "FB-001", "S-002"}}},
			"Business units", map[string]string{"SH-001": model.StakeholderExternal, "SH-002": model.StakeholderInternal}, 3},
	} {
		t.Run(c.lng, func(t *testing.T) {
			r := testkit.FullImport(t)
			for _, sh := range []importer.Sheet{{Name: c.unitSheet, Rows: units}, c.stake, c.rels} {
				res := testkit.ImportSheet(t, r, sh, importer.GuessTarget(sh.Name), "excel", 50)
				if res.Errors != 0 || res.New == 0 {
					t.Fatalf("%s: %d new, %d errors: %+v", sh.Name, res.New, res.Errors, res.Details)
				}
			}
			testkit.View(t, r, func(tx store.Tx) error {
				prio, err := tx.Sources()
				if err != nil {
					return err
				}
				for key, want := range c.wantKind {
					e, err := tx.Element(key)
					if err != nil {
						return err
					}
					if e.Type != model.TypeStakeholder || model.ResolvedV(prio, e.Attrs, model.AttrStakeholderKind) != want {
						t.Errorf("%s: type %s, kind %q", key, e.Type, model.ResolvedV(prio, e.Attrs, model.AttrStakeholderKind))
					}
				}
				if e, err := tx.Element("FB-001"); err != nil || e.Type != model.TypeBusinessUnit {
					t.Errorf("FB-001 from the sheet %q: %+v %v", c.unitSheet, e, err)
				}
				rels, err := tx.Relations()
				if err != nil {
					return err
				}
				n := 0
				for _, r := range rels {
					if r.Type == model.RelHasConcern {
						n++
						if r.To != "S-001" && r.To != "S-002" {
							t.Errorf("concern to %s", r.To)
						}
					}
				}
				if n != c.wantConcerns {
					t.Errorf("%d concerns, want %d", n, c.wantConcerns)
				}
				return nil
			})
		})
	}

	// a concern of an application is rejected as a row error with the hint
	r := testkit.FullImport(t)
	res := testkit.ImportSheet(t, r, importer.Sheet{Name: "Beziehungen", Rows: [][]string{{"Beziehungstyp", "Von", "Nach"}, {"hat Anliegen", "A-001", "S-001"}}},
		model.TargetRelations, "excel", 50)
	if res.Errors != 1 || len(res.Details) == 0 || !strings.Contains(res.Details[0].Message, "nicht erlaubt") {
		t.Errorf("concern of an application: %+v", res)
	}
}

// TestStakeholderUI: stakeholders stand in the strategy row as a group of
// their own in a full-width line above drivers and goals, only when there are
// any; the row counts them, ‘My elements only’ does not list them again below
// the map, and the full-width line adds no gap of its own (no empty break
// element in the flex row).
func TestStakeholderUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !strings.Contains(src, "types: id === K.type.strategy ? [id, K.type.stakeholder] : [id]") {
		t.Error("LAYERS: the strategy row without stakeholders")
	}
	groups := funcBody(t, src, "function buildGroups(")
	for _, want := range []string{
		"const stakeholders = els.filter(e => e.type === K.type.stakeholder);",
		"const strategy = els.filter(e => e.type !== K.type.stakeholder);",
		"if (stakeholders.length) groups.push({ title: t('ui.tile.stakeholders'), tiles: stakeholders, row: true });",
	} {
		if !strings.Contains(groups, want) {
			t.Errorf("buildGroups without %q", want)
		}
	}
	if i, j := strings.Index(groups, "ui.tile.stakeholders"), strings.Index(groups, "ui.tile.drivers"); i < 0 || i > j {
		t.Error("stakeholders must come before drivers")
	}
	m := funcBody(t, src, "function renderMap(")
	for _, want := range []string{
		"const els = S.elements.filter(e => L.types.includes(e.type) && visible(e));",
		"const total = S.elements.filter(e => L.types.includes(e.type)).length;",
		"body.append(g.row ? h('div', { class: 'group-row' }, box) : box);",
	} {
		if !strings.Contains(m, want) {
			t.Errorf("renderMap without %q", want)
		}
	}
	if !strings.Contains(funcBody(t, src, "function renderMineMore("), "const onMap = new Set(LAYERS.flatMap(L => L.types));") {
		t.Error("renderMineMore lists stakeholders although they have a tile")
	}
	css, err := fs.ReadFile(web.Files, "style.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".group-row { flex: 0 0 100%; display: flex; min-width: 0; }") {
		t.Error("style.css without .group-row")
	}
}

// TestGoalWithoutStakeholder (gap kind 15): a goal (kind ‘goal’ or empty, not
// ‘Retired’) is a gap of low severity if no stakeholder and no organisation
// unit has a concern about it, directly or through drivers and sub-goals over
// any number of steps of ‘contributes to’; retired ends and links pass nothing
// on; the kind is missing until the first concern and in a target state.
func TestGoalWithoutStakeholder(t *testing.T) {
	const today = "2026-11-07"
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	if k := gapKind(t, gapReport(t, r, today, 12), model.GapGoalWithoutStakeholder); len(k.Items) != 0 || k.No != 15 || !k.Inactive {
		t.Fatalf("kind 15 without any concern: %+v", k)
	}
	change(t, r, func(tx store.Tx, a accounts.Actor) error {
		for _, e := range []struct{ typ, key, name, kind, status string }{
			{model.TypeStakeholder, "SH-001", "Kunden", "", ""},
			{model.TypeStakeholder, "SH-002", "Alter Stakeholder", "", model.LifecycleRetired},
			{model.TypeStrategy, "S-010", "Treiber mit Anliegen", model.KindDriver, ""},
			{model.TypeStrategy, "S-011", "Teilziel mit Anliegen", model.KindGoal, ""},
			{model.TypeStrategy, "S-012", "Oberziel über Teilziel", "", ""},
			{model.TypeStrategy, "S-013", "Oberstes Ziel über zwei Stufen", model.KindGoal, ""},
			{model.TypeStrategy, "S-014", "Ziel mit Anliegen eines alten Stakeholders", model.KindGoal, ""},
			{model.TypeStrategy, "S-015", "Teilziel außer Betrieb", model.KindGoal, model.LifecycleRetired},
			{model.TypeStrategy, "S-016", "Ziel über ein Teilziel außer Betrieb", model.KindGoal, ""},
			{model.TypeStrategy, "S-017", "Ring A", model.KindGoal, ""},
			{model.TypeStrategy, "S-018", "Ring B", model.KindGoal, ""},
			{model.TypeStrategy, "S-019", "Treiber ohne Anliegen", model.KindDriver, ""},
		} {
			attrs := map[string]string{}
			if e.kind != "" {
				attrs[model.AttrKind] = e.kind
			}
			if e.status != "" {
				attrs[model.AttrLifecycleStatus] = e.status
			}
			if err := maintenance.CreateElementWith(tx, e.typ, e.key, e.name, attrs, a); err != nil {
				return err
			}
		}
		for _, c := range []struct{ typ, from, to string }{
			{model.RelHasConcern, "SH-001", "S-010"},   // concern at a driver ...
			{model.RelContributesTo, "S-010", "S-001"}, // ... reaches the goal S-001
			{model.RelHasConcern, "FB-002", "S-011"},   // organisation unit counts
			{model.RelContributesTo, "S-011", "S-012"}, // sub-goal -> goal
			{model.RelContributesTo, "S-012", "S-013"}, // two steps
			{model.RelHasConcern, "SH-002", "S-014"},   // retired stakeholder does not count
			{model.RelHasConcern, "SH-001", "S-015"},   // retired sub-goal ...
			{model.RelContributesTo, "S-015", "S-016"}, // ... passes nothing on
			{model.RelContributesTo, "S-017", "S-018"}, // ring without concern
			{model.RelContributesTo, "S-018", "S-017"}, //
			{model.RelContributesTo, "S-019", "S-002"}, // driver without concern
		} {
			if _, err := maintenance.AddRelation(tx, c.typ, c.from, c.to, nil, a); err != nil {
				return err
			}
		}
		return nil
	})
	rep := gapReport(t, r, today, 12)
	k := gapKind(t, rep, model.GapGoalWithoutStakeholder)
	var got []string
	for _, g := range k.Items {
		got = append(got, g.Key+":"+g.Severity)
	}
	slices.Sort(got)
	want := []string{"S-002:low", "S-014:low", "S-016:low", "S-017:low", "S-018:low"}
	if !slices.Equal(got, want) || k.Inactive {
		t.Errorf("kind 15: %v, want %v", got, want)
	}
	if k.No != 15 || k.Title != "Ziel ohne Stakeholder" || k.Items[0].Text != "Niemand hat ein Anliegen an diesem Ziel" ||
		!strings.Contains(k.Rule, "Organisationseinheit") || strings.Contains(k.Rule, "Fachbereich") {
		t.Errorf("kind 15: %+v", k)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		rep, err := analysis.Gaps(tx, "en", today, 12)
		if err != nil {
			return err
		}
		if k := gapKind(t, rep, model.GapGoalWithoutStakeholder); k.Title != "Goal without a stakeholder" ||
			k.Items[0].Text != "Nobody has a concern about this goal" || !strings.Contains(k.Rule, "organization unit") {
			t.Errorf("kind 15 in English: %+v", k)
		}
		return nil
	})

	// a ring with a concern: covered, the walk ends
	change(t, r, func(tx store.Tx, a accounts.Actor) error {
		_, err := maintenance.AddRelation(tx, model.RelHasConcern, "SH-001", "S-017", nil, a)
		return err
	})
	got = nil
	for _, g := range gapKind(t, gapReport(t, r, today, 12), model.GapGoalWithoutStakeholder).Items {
		got = append(got, g.Key)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"S-002", "S-014", "S-016"}) {
		t.Errorf("kind 15 after the concern in the ring: %v", got)
	}

	// target state: not kind 15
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
		if k := gapKind(t, rep, model.GapGoalWithoutStakeholder); len(k.Items) != 0 {
			t.Errorf("kind 15 in the target state: %+v", k.Items)
		}
		return nil
	})
}

// TestGoalWithoutStakeholderUI: the gap page leaves out a kind the server
// marks inactive (kind 15 before the first concern) and does not repeat the
// rule; no button ‘Create initiative for this gap’ comes from
// gapKindsWithoutInitiative.
func TestGoalWithoutStakeholderUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	body := funcBody(t, string(b), "async function renderGaps(")
	if !strings.Contains(body, "rep.kinds.filter(k => !k.inactive && ") {
		t.Error("renderGaps does not leave out inactive kinds")
	}
	for _, bad := range []string{"has_concern", "K.gap.goal_without_stakeholder"} {
		if strings.Contains(body, bad) {
			t.Errorf("renderGaps repeats the rule of kind 15: %q", bad)
		}
	}
	if !strings.Contains(body, "!S.gapKindsWithoutInitiative.includes(k.id)") {
		t.Error("renderGaps without gapKindsWithoutInitiative")
	}
}

// TestStakeholderSampleData: the additional Nordwind file with drivers,
// stakeholders and concerns (testdata/nordwind-stakeholder.xlsx, after the
// main file and the organization units) shows exactly one driver without a
// goal (S-004, kind 14) and exactly one goal without a concern (S-001, kind
// 15), in German and in English; every new element has a relationship; the
// filter ‘Organization unit’ hides drivers and stakeholders.
func TestStakeholderSampleData(t *testing.T) {
	const today = "2026-11-07"
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	before := gapReport(t, r, today, 12)
	testkit.SHImport(t, r)
	if els, rels, _ := testkit.Counts(t, r); els != 53 || rels != 88 {
		t.Errorf("%d elements, %d relations, want 53 and 88", els, rels)
	}
	keys := func(k analysis.GapKind) []string {
		var out []string
		for _, g := range k.Items {
			out = append(out, g.Key)
		}
		slices.Sort(out)
		return out
	}
	rep := gapReport(t, r, today, 12)
	if got := keys(gapKind(t, rep, model.GapDriverWithoutGoal)); !slices.Equal(got, []string{"S-004"}) {
		t.Errorf("kind 14: %v, want [S-004]", got)
	}
	if k := gapKind(t, rep, model.GapGoalWithoutStakeholder); k.Inactive || !slices.Equal(keys(k), []string{"S-001"}) {
		t.Errorf("kind 15: %v (inactive %v), want [S-001]", keys(k), k.Inactive)
	}
	if a, b := keys(gapKind(t, before, model.GapNoRelation)), keys(gapKind(t, rep, model.GapNoRelation)); !slices.Equal(a, b) {
		t.Errorf("kind 4 changed: %v, before %v", b, a)
	}
	if rep.Total != before.Total+2 {
		t.Errorf("%d gaps, want %d", rep.Total, before.Total+2)
	}
	p := picAt(t, r, model.ModeCurrent, today)
	for _, k := range []string{"S-003", "S-004", "SH-001", "SH-002", "SH-003", "SH-004"} {
		if pe := p.Elements[k]; pe == nil || !pe.In {
			t.Fatalf("%s not in the picture", k)
		}
		typ := model.TypeStrategy
		if strings.HasPrefix(k, "SH-") {
			typ = model.TypeStakeholder
		}
		if analysis.AreaShown(p, k, typ, "FB-002", true) {
			t.Errorf("%s shown with the filter Vertrieb", k)
		}
	}

	en := testkit.NewRepo(t)
	for _, f := range []string{"nordwind-beispieldaten.en.xlsx", "nordwind-fachbereiche.en.xlsx", "nordwind-stakeholder.en.xlsx"} {
		importAllSheets(t, en, f)
	}
	testkit.View(t, en, func(tx store.Tx) error {
		rep, err := analysis.Gaps(tx, "en", today, 12)
		if err != nil {
			return err
		}
		if got := keys(gapKind(t, rep, model.GapDriverWithoutGoal)); !slices.Equal(got, []string{"G-004"}) {
			t.Errorf("English kind 14: %v, want [G-004]", got)
		}
		k := gapKind(t, rep, model.GapGoalWithoutStakeholder)
		if !slices.Equal(keys(k), []string{"G-001"}) || k.Items[0].Name != "End-to-end digital order processing" {
			t.Errorf("English kind 15: %+v", k.Items)
		}
		return nil
	})
	e, _ := element(t, en, "SH-001")
	if v := e.Attrs[model.AttrName]; len(v) != 1 || v[0].V != "Customers" {
		t.Errorf("SH-001: name %+v", v)
	}
	if v := e.Attrs[model.AttrStakeholderKind]; len(v) != 1 || v[0].V != model.StakeholderExternal {
		t.Errorf("SH-001: kind %+v", v)
	}
}
