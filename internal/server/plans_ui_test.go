package server

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/web"
)

// TestPlanChoiceUI: the choice 'Target state after …' lists plan states and
// initiatives in two groups, on the map and in the graph; choosing a plan
// state only looks up its date from /api/state, and a plan state that no
// longer exists falls back to the freely chosen date after every load, before
// the picture is fetched. A static check of web/app.js and index.html; the
// behaviour was checked in Firefox and Chromium.
func TestPlanChoiceUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html := read("app.js"), read("index.html")
	for _, pre := range []string{"f", "gr"} {
		for _, must := range []string{
			`<label id="` + pre + `-pick-wrap" hidden><span data-t="ui.label.target_after"></span>`,
			`<button type="button" id="` + pre + `-plans" class="ghost" hidden data-t="ui.button.plans"></button>`,
		} {
			if !strings.Contains(html, must) {
				t.Errorf("index.html: %q missing", must)
			}
		}
	}
	if !strings.Contains(js, "plan: 'plan_edit'") {
		t.Error("R.plan missing in web/app.js")
	}
	ctl := funcBody(t, js, "function renderTimeCtl(")
	for _, must := range []string{
		"t('ui.option.group_plans')", "t('ui.option.group_initiatives')",
		"value: PLAN_PICK + p.id",
		"$(`#${pre}-plans`).hidden = F.mode === K.mode.current || !can(R.plan);",
	} {
		if !strings.Contains(ctl, must) {
			t.Errorf("renderTimeCtl(): %q missing", must)
		}
	}
	// the date of a plan state is only looked up, never computed
	if !strings.Contains(js, "if (plan) F.date = plan.date;") {
		t.Error("choosing a plan state does not take its date")
	}
	resolve := funcBody(t, js, "function resolvePlanPick(")
	if !strings.Contains(resolve, "if (p) F.date = p.date; else F.pick = '';") {
		t.Errorf("resolvePlanPick(): fallback to the freely chosen date missing:\n%s", resolve)
	}
	load := funcBody(t, js, "async function load(")
	if r, p := strings.Index(load, "resolvePlanPick();"), strings.Index(load, "await loadPicture();"); r < 0 || p < 0 || r > p {
		t.Error("load(): resolvePlanPick() must run before loadPicture()")
	}
	if !strings.Contains(funcBody(t, js, "function renderPicNote("), "const plan = pickedPlan();") {
		t.Error("renderPicNote(): the name of the chosen plan state is not shown")
	}
	if !strings.Contains(funcBody(t, js, "function renderDiffNote("), "const fp = fromPlan(), tp = pickedPlan();") {
		t.Error("renderDiffNote(): the names of both sides are not shown")
	}
}

// TestCompareFromUI: 'Compare from: today | plan state …' only in the
// difference view, default today; from is the looked-up date of the plan
// state, to stays as chosen; a deleted plan state falls back to today after
// the next load, before the comparison is fetched. The question before 'Delete
// all data' names plan states and maintainers and what stays.
func TestCompareFromUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html := read("app.js"), read("index.html")
	if !strings.Contains(html, `<label id="f-from-wrap" hidden><span data-t="ui.label.compare_from"></span> <select id="f-from"></select></label>`) {
		t.Error("index.html: 'Compare from' missing")
	}
	for _, must := range []string{
		"const compareFrom = () => (fromPlan() ? fromPlan().date : TODAY);",
		"new URLSearchParams({ from: compareFrom(), to: F.date, lead: F.lead })",
	} {
		if !strings.Contains(js, must) {
			t.Errorf("app.js: %q missing", must)
		}
	}
	ctl := funcBody(t, js, "function renderFromCtl(")
	for _, must := range []string{"t('ui.option.compare_today')", "$('#f-from-wrap').hidden = F.mode !== K.mode.compare;", "$('#f-from').value = fromPlan() ? F.from : '';"} {
		if !strings.Contains(ctl, must) {
			t.Errorf("renderFromCtl(): %q missing", must)
		}
	}
	if !strings.Contains(funcBody(t, js, "function syncMapControls("), "renderFromCtl();") {
		t.Error("syncMapControls(): 'Compare from' is not written after every load")
	}
	if !strings.Contains(funcBody(t, js, "function resolvePlanPick("), "if (F.from && !planOfPick(F.from)) F.from = '';") {
		t.Error("resolvePlanPick(): a deleted plan state as starting point does not fall back to today")
	}
	if !strings.Contains(funcBody(t, js, "async function onReset("), "maintainers: t('ui.label.maintainers')") {
		t.Error("onReset(): the question does not name the maintainers")
	}
}

// TestPlanDialogUI: the dialog 'Plan states' sends only to /api/plans…, shows
// server errors at the field (name, date) and asks before deleting; after
// every change it loads the state again.
func TestPlanDialogUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	save := funcBody(t, js, "async function savePlan(")
	for _, must := range []string{
		"postJSON('/api/plans/update', { id: p.id, ...body })", "postJSON('/api/plans', body)",
		"if (ex.field === 'name' || ex.field === 'date') planFieldError(ex.field, ex.message);",
		"t('ui.text.plan_gone')", "await load();",
	} {
		if !strings.Contains(save, must) {
			t.Errorf("savePlan(): %q missing", must)
		}
	}
	del := funcBody(t, js, "async function deletePlan(")
	if c, p := strings.Index(del, "if (!confirm(t('ui.text.confirm_delete_plan'"), strings.Index(del, "postJSON('/api/plans/delete'"); c < 0 || p < 0 || c > p {
		t.Errorf("deletePlan(): question before deleting missing:\n%s", del)
	}
	if !strings.Contains(del, "await load();") {
		t.Error("deletePlan(): state not loaded again")
	}
}

// TestStalePlanRefreshUI: a plan state deleted in a second browser while it
// is the starting point of 'Compare from' must fall back to today on the next
// change of the reference date, without reloading the page. Before every
// picture request that uses a plan state, the UI reads the list of plan states
// again (GET /api/v1/plans with the session) and checks the choice with
// resolvePlanPick; the list fits the one from /api/state and no longer holds
// the deleted plan state.
func TestStalePlanRefreshUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	if !strings.Contains(js, "const usesPlan = () => F.mode !== K.mode.current && (F.pick.startsWith(PLAN_PICK) || (F.mode === K.mode.compare && !!F.from));") {
		t.Error("usesPlan(): 'Compare from' with a plan state is not covered")
	}
	refresh := funcBody(t, js, "async function refreshPlans(")
	if a, r := strings.Index(refresh, "S.plans = (await api('/api/v1/plans')).items || [];"), strings.Index(refresh, "resolvePlanPick();"); a < 0 || r < 0 || a > r {
		t.Errorf("refreshPlans(): list not read again before the choice is checked:\n%s", refresh)
	}
	changed := funcBody(t, js, "async function pictureChanged(")
	if f, p := strings.Index(changed, "usesPlan() && await refreshPlans()"), strings.Index(changed, "await loadPicture()"); f < 0 || p < 0 || f > p {
		t.Errorf("pictureChanged(): plan states must be read again before the picture:\n%s", changed)
	}
	if !strings.Contains(changed, "if (fresh) { syncMapControls(); syncGraphControls(); }") {
		t.Error("pictureChanged(): the choice fields are not written after the check")
	}

	// the request the UI makes: two browsers, the first one keeps its list
	f := planSetup(t)
	first, second := f.role[model.RoleReader], f.role[model.RoleArchitect]
	mid := createPlan(t, second, `{"name":"Mitte 2027","date":"2027-06-30"}`)
	createPlan(t, second, `{"name":"Ende 2027","date":"2027-12-31"}`)
	type plan struct{ ID, Name, Date string }
	plansIn := func(rec *httptest.ResponseRecorder, what string) []plan {
		t.Helper()
		var out struct {
			Plans []plan `json:"plans"`
			Items []plan `json:"items"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body.String())
		}
		return append(out.Plans, out.Items...)
	}
	state := plansIn(call(first, "GET", "/api/state", "", nil), "state")
	if len(state) != 2 || state[0].ID != mid {
		t.Fatalf("state before: %+v", state)
	}
	if rec := call(second, "POST", "/api/plans/delete", `{"id":"`+mid+`"}`, nil); rec.Code != 200 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	got := plansIn(call(first, "GET", "/api/v1/plans", "", nil), "list after delete")
	if want := plansIn(call(first, "GET", "/api/state", "", nil), "state after delete"); !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].Name != "Ende 2027" {
		t.Errorf("list after delete: %+v\n state %+v", got, want)
	}
}
