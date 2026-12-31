package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// TestPlanLinesUI: the roadmap shows every plan state in the shown period as a
// dashed line at its reference date, with the name in a strip below the time
// axis; plan states on the same day share one line, the strip shows the first
// name and '+n', the tooltip lists all. A click on a line or a name opens the
// target state with that plan state. The toggle 'Show plan states' is
// remembered per browser. No own date arithmetic beyond placing the line;
// dragging: TestPlanLineDragUI. A static check of web/app.js, index.html and
// style.css; the behaviour was checked in Firefox and Chromium.
func TestPlanLinesUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html, css := read("app.js"), read("index.html"), read("style.css")

	// toggle in the toolbar, on by default, remembered in try/catch
	if !strings.Contains(html, `<input type="checkbox" id="r-plans"> <span data-t="ui.label.show_plans"></span>`) {
		t.Error("index.html: toggle #r-plans missing")
	}
	for _, must := range []string{
		"RM.plans = (() => { try { return localStorage.getItem(RM_PLANS_KEY) !== '0'; } catch (_) { return true; } })();",
		"$('#r-plans').checked = RM.plans;",
		"$('#r-plans').addEventListener('change', e => setRoadmapPlans(e.target.checked));",
	} {
		if !strings.Contains(js, must) {
			t.Errorf("web/app.js: %q missing", must)
		}
	}
	set := funcBody(t, js, "function setRoadmapPlans(")
	if !strings.Contains(set, "try {") || !strings.Contains(set, "renderRoadmap();") {
		t.Errorf("setRoadmapPlans(): storage in try/catch or redraw missing:\n%s", set)
	}

	// the list comes from the existing plan list, refreshed when the roadmap opens
	groups := funcBody(t, js, "function planGroups(")
	for _, must := range []string{"plansOf()", "day >= start && day < end", "plans: []", ".plans.push(p)"} {
		if !strings.Contains(groups, must) {
			t.Errorf("planGroups(): %q missing", must)
		}
	}
	if !strings.Contains(js, "if (v === 'roadmap') { renderRoadmap(); refreshPlans()") {
		t.Error("showView('roadmap') does not refresh the plan list")
	}

	// line in the axis and in every row, strip with buttons; nothing to drag
	road := funcBody(t, js, "function renderRoadmap(")
	for _, must := range []string{
		"const pgs = RM.plans ? planGroups(start, end) : [];",
		"class: 'rm-plan'", "title: planTitle(g)", "onclick: () => openPlanTarget(g.plans[0])",
		"t('ui.text.plan_line_more', { name: g.plans[0].name, more: g.plans.length - 1 })",
		"h('button', {", "class: 'rm-plan-name'", "'aria-label': t('ui.label.plan_line'",
		"if (pgs.length) rows.push(planStrip());",
		"grid(), planLines(), todayLine(), bar",
		"layoutPlanStrip(root);",
	} {
		if !strings.Contains(road, must) {
			t.Errorf("renderRoadmap(): %q missing", must)
		}
	}
	// only a line with exactly one plan state is dragged, and only with R.plan
	if !strings.Contains(road, "if (can(R.plan) && g.plans.length === 1) dragPlanLine(line, g.plans[0], { start, end, pct });") {
		t.Error("renderRoadmap(): drag of a plan line not limited to R.plan and one plan state")
	}
	// tooltip: name, date and description of every plan state of the day
	title := funcBody(t, js, "const planTitle =")
	for _, must := range []string{"g.plans.map(", "t('ui.text.plan_line_title', { name: p.name, date: fmtDate(p.date) })", "p.description"} {
		if !strings.Contains(title, must) {
			t.Errorf("planTitle: %q missing", must)
		}
	}
	// click: target state with this plan state
	open := funcBody(t, js, "function openPlanTarget(")
	for _, must := range []string{"F.mode = K.mode.target;", "F.pick = PLAN_PICK + p.id;", "F.date = p.date;", "showView('map');", "pictureChanged();"} {
		if !strings.Contains(open, must) {
			t.Errorf("openPlanTarget(): %q missing", must)
		}
	}
	// colour as a token for light and dark
	if strings.Count(css, "--plan:") < 2 || !strings.Contains(css, "border-left: 2px dashed var(--plan)") {
		t.Error("style.css: dashed line or --plan for light and dark missing")
	}
	// texts in both languages
	for _, lng := range []string{"de", "en"} {
		for _, k := range []string{"ui.label.show_plans", "ui.label.plan_states", "ui.label.plan_line", "ui.text.plan_line_title", "ui.text.plan_line_more"} {
			if got := lang.T(lng, k); got == k || got == "" {
				t.Errorf("%s: text %s missing", lng, k)
			}
		}
	}
}
