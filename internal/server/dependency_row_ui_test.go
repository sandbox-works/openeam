package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// TestDependencyRowUI: the roadmap row shows 'depends on' and 'prerequisite
// for' between initiatives as text and the gaps 10 to 13 with ⚠ from
// marks[key].plan; '+ depends on' follows canRel (architect and administrator
// everywhere, maintainer at their own initiative, reader never) and offers
// only initiatives as target; the gap tab hides 'Create initiative for this
// gap' for kinds 10 to 13. The server part checks /api/state, the rest is a
// static check of web/app.js; the behaviour was checked in Chromium and
// Firefox.
func TestDependencyRowUI(t *testing.T) {
	old := apiToday
	apiToday = func() string { return "2026-11-07" }
	t.Cleanup(func() { apiToday = old })

	sv := &Server{repo: testkit.FullImport(t)}
	h := sv.Routes()
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	pia := asUser(t, h, sv.repo, "pia", model.RoleMaintainer)
	lea := asUser(t, h, sv.repo, "lea", model.RoleReader)
	type state struct {
		Marks map[string]struct {
			Plan []string `json:"plan"`
		} `json:"marks"`
		Mine map[string]any `json:"mine"`
	}
	get := func(hh http.Handler, lng string) state {
		t.Helper()
		rec := call(hh, "GET", "/api/state", "", func(r *http.Request) { r.Header.Set("Accept-Language", lng) })
		var s state
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &s) != nil {
			t.Fatalf("state: %d", rec.Code)
		}
		return s
	}
	// Nordwind today: V-003 serves no goal (kind 11), the server gives the text
	if p := get(lea, "de").Marks["V-003"].Plan; !slices.Equal(p, []string{"Dient keinem Ziel"}) {
		t.Errorf("V-003 plan marks: %q", p)
	}
	// a contradictory dependency: V-003 ends before its prerequisite V-001
	if rec := call(arch, "POST", "/api/manual/dates", `{"key":"V-003","start":"2026-09-01","end":"2027-06-30"}`, nil); rec.Code != 200 {
		t.Fatalf("dates: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(arch, "POST", "/api/manual/dates", `{"key":"V-001","start":"2026-01-01","end":"2027-12-31"}`, nil); rec.Code != 200 {
		t.Fatalf("dates: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(arch, "POST", "/api/manual/relation", `{"type":"depends_on","from":"V-003","to":"V-001"}`, nil); rec.Code != 200 {
		t.Fatalf("relation: %d %s", rec.Code, rec.Body.String())
	}
	p := get(lea, "en").Marks["V-003"].Plan
	if len(p) != 2 || p[0] != "Serves no goal" || !strings.HasPrefix(p[1], "Ends ") || !strings.Contains(p[1], "(V-001, end ") {
		t.Errorf("V-003 plan marks in English: %q", p)
	}
	if p := get(lea, "de").Marks["V-001"].Plan; len(p) != 0 {
		t.Errorf("the prerequisite has no mark of its own: %q", p)
	}
	// maintainer: 'mine' names the own initiative, which the button looks up
	var names []PersonName
	if rec := call(arch, "GET", "/api/users/names", "", nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &names) != nil {
		t.Fatalf("names: %d", rec.Code)
	}
	for _, n := range names {
		if n.Username == "pia" {
			if rec := call(arch, "POST", "/api/manual/maintainers", `{"key":"V-002","users":["`+n.ID+`"]}`, nil); rec.Code != 200 {
				t.Fatalf("maintainers: %d", rec.Code)
			}
		}
	}
	mine := get(pia, "de").Mine
	if _, ok := mine["V-002"]; !ok {
		t.Errorf("mine of the maintainer: %v", mine)
	}
	if _, ok := mine["V-003"]; ok {
		t.Errorf("V-003 is not the maintainer's: %v", mine)
	}
	if len(get(lea, "de").Mine) != 0 {
		t.Error("reader has own elements")
	}

	// the browser side
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	road := funcBody(t, src, "function renderRoadmap(")
	for _, want := range []string{
		// text rows from the stored relationships, between initiatives only
		"(outR[p.key] || []).filter(r => r.type === K.rel.depends_on && isInit(r.to))",
		"(inR[p.key] || []).filter(r => r.type === K.rel.depends_on && isInit(r.from))",
		"t('ui.text.rm_depends_on',", "t('ui.text.rm_prerequisite_for',",
		// ⚠ only from the server
		"...planGapsOf(p).map(g => h('div', { class: 'rm-gap', text: '⚠ ' + g }))",
		// the button follows canRel and preselects the kind and the target type
		"canRel({ from: p.key, type: K.rel.depends_on })",
		"openRelation(p.key, K.rel.depends_on, K.type.initiative)",
	} {
		if !strings.Contains(road, want) {
			t.Errorf("renderRoadmap lacks %q", want)
		}
	}
	if strings.Contains(road, "rm-dep-arrow") || strings.Contains(road, "marker") {
		t.Error("no arrows for dependencies")
	}
	if !strings.Contains(src, "const planGapsOf = e => marksOf(e).plan || [];") {
		t.Error("planGapsOf must only look up marks[key].plan")
	}
	// canRel: maintainers only from their own element and never 'affects'/'serves';
	// 'depends on' is not among those
	if !strings.Contains(src, "const canRel = r => can(R.edit) || (isMaint() && mineOf(r.from) && !MAINT_NEVER.includes(r.type));") ||
		!strings.Contains(src, "MAINT_NEVER = [K.rel.affects, K.rel.serves];") {
		t.Error("canRel or MAINT_NEVER changed")
	}
	if slices.Contains(maintenance.RelTypesNever, model.RelDependsOn) {
		t.Errorf("RelTypesNever: %v", maintenance.RelTypesNever)
	}
	// '+ depends on': the kind fixed, the search only with initiatives
	rel := funcBody(t, src, "function relTargets(")
	if !strings.Contains(rel, "if (o.key === e.key || (only && o.type !== only)) return false;") {
		t.Error("relTargets must limit the search to the given type")
	}
	if !strings.Contains(funcBody(t, src, "function openRelation("), "ED.rel = newRelDraft(rel, onlyType);") {
		t.Error("openRelation must pass the kind and the target type")
	}
	// gap tab: no 'Create initiative for this gap' at initiatives, so not for
	// kinds 10 to 13 either (TestGapInitiativeButton)
	if !strings.Contains(funcBody(t, src, "async function renderGaps("), "can(R.create) && S.gapInitiativeTypes.includes(g.type) && !S.gapKindsWithoutInitiative.includes(k.id) ?") {
		t.Error("gap button must follow the types from the server")
	}
}
