package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// TestPlanLineDragUI: who may change plan states drags the line of
// a single plan state with the mouse, one day per step; Escape puts it back;
// on release the UI writes the new date with /api/plans/update, without a
// preview, keeps the old date for the undo bar and writes it back on Undo. A
// plan state deleted in the meantime gives ui.text.plan_gone and a fresh list.
// Readers and lines with several plan states on one day are not dragged.
// Static check of web/app.js plus the server answers the UI relies on; the
// behaviour was checked in Firefox and Chromium.
func TestPlanLineDragUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	road := funcBody(t, js, "function renderRoadmap(")
	// only with the right and only a line with exactly one plan state
	if !strings.Contains(road, "if (can(R.plan) && g.plans.length === 1) dragPlanLine(line, g.plans[0], { start, end, pct });") {
		t.Error("renderRoadmap(): drag not limited to R.plan and one plan state")
	}
	title := funcBody(t, js, "const planLineTitle =")
	for _, must := range []string{"!can(R.plan) ? planTitle(g)", "'ui.text.plan_drag_same_day'", "'ui.text.plan_drag_hint'"} {
		if !strings.Contains(title, must) {
			t.Errorf("planLineTitle: %q missing", must)
		}
	}

	drag := funcBody(t, js, "function dragPlanLine(")
	for what, must := range map[string]string{
		"mouse only":              "if (ev.pointerType !== 'mouse' || ev.button !== 0 || DRAG) return;",
		"one day per step":        "DRAG.at = at0 + Math.round(dx / DRAG.perDay) * DAY;",
		"date shown while moving": "t('ui.text.plan_drag_date', { name: p.name, date: fmtDate(isoOf(DRAG.at - DAY)) })",
		"Escape cancels":          "if (ev.key !== 'Escape' || !DRAG) return;",
		"line jumps back":         "place(at0);",
		"save on release":         "await movePlan(p.id, date, p.name)",
		"old date for undo":       "RM.undo = { plan: p.id, name: p.name, old: p.date, date };",
		"click without drag":      "if (!g.moved) { line.releasePointerCapture(g.id); finish(); return; }",
		"no tooltip while moving": "DRAG.titles = [...parts()].map(n => [n, n.title]);",
		"tooltip cleared":         "n.title = '';",
		"tooltip back afterwards": "for (const [n, title] of DRAG.titles || []) n.title = title;",
	} {
		if !strings.Contains(drag, must) {
			t.Errorf("dragPlanLine(): %s: %q missing", what, must)
		}
	}
	if strings.Contains(drag, "confirmChange") {
		t.Error("dragPlanLine(): no preview for a plan state")
	}
	cancel := drag[strings.Index(drag, "const cancel"):]
	cancel = cancel[:strings.Index(cancel, "};")]
	if !strings.Contains(cancel, "place(at0);") {
		t.Errorf("cancel does not put the line back:\n%s", cancel)
	}

	move := funcBody(t, js, "async function movePlan(")
	for what, must := range map[string]string{
		"fresh name and description": "await refreshPlans();",
		"endpoint":                   "postJSON('/api/plans/update', { id, name: cur.name, date, description: cur.description || '' })",
		"deleted plan state":         "ex.status === 404 ? t('ui.text.plan_gone')",
		"list loaded again":          "await load();",
	} {
		if !strings.Contains(move, must) {
			t.Errorf("movePlan(): %s: %q missing", what, must)
		}
	}
	undo := funcBody(t, js, "async function undoPlanDate(")
	for _, must := range []string{"movePlan(u.plan, u.old, u.name)", "t('ui.text.plan_date_undone'"} {
		if !strings.Contains(undo, must) {
			t.Errorf("undoPlanDate(): %q missing", must)
		}
	}
	bar := funcBody(t, js, "function renderUndoBar(")
	for _, must := range []string{"if (u && u.plan)", "t('ui.text.plan_date_changed'", "onclick: undoPlanDate"} {
		if !strings.Contains(bar, must) {
			t.Errorf("renderUndoBar(): %q missing", must)
		}
	}
	for _, lng := range []string{"de", "en"} {
		for _, k := range []string{"ui.text.plan_drag_hint", "ui.text.plan_drag_same_day", "ui.text.plan_drag_date", "ui.text.plan_date_changed", "ui.text.plan_date_undone", "ui.text.plan_move_failed", "ui.text.plan_gone"} {
			if got := lang.T(lng, k); got == k || got == "" {
				t.Errorf("%s: text %s missing", lng, k)
			}
		}
	}

	// what the UI relies on in the server: the move, the undo (last writer
	// wins, no 409), 404 for a deleted plan state, 403 for a reader
	f := planSetup(t)
	arch := f.role[model.RoleArchitect]
	id := createPlan(t, arch, `{"name":"Mitte 2027","date":"2027-06-30","description":"Halbjahr"}`)
	upd := func(date string) int {
		return call(f.role[model.RoleArchitect], "POST", "/api/plans/update", `{"id":"`+id+`","name":"Mitte 2027","date":"`+date+`","description":"Halbjahr"}`, nil).Code
	}
	if c := upd("2027-07-15"); c != 200 {
		t.Errorf("move: %d", c)
	}
	if c := call(f.role[model.RoleAdmin], "POST", "/api/plans/update", `{"id":"`+id+`","name":"Mitte 2027","date":"2027-08-01","description":"Halbjahr"}`, nil).Code; c != 200 {
		t.Errorf("second writer: %d", c)
	}
	if c := upd("2027-06-30"); c != 200 {
		t.Errorf("undo after a second writer must win, no 409: %d", c)
	}
	if rec := call(f.role[model.RoleReader], "POST", "/api/plans/update", `{"id":"`+id+`","name":"Mitte 2027","date":"2027-09-01"}`, nil); rec.Code != 403 {
		t.Errorf("reader moves a plan state: %d", rec.Code)
	}
	if c := call(arch, "POST", "/api/plans/delete", `{"id":"`+id+`"}`, nil).Code; c != 200 {
		t.Fatalf("delete: %d", c)
	}
	if c := upd("2027-07-01"); c != 404 {
		t.Errorf("move of a deleted plan state: %d, want 404", c)
	}
}
