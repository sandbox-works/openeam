package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestRelationDialogUI checks the relationship dialog in web/app.js
// statically: first the element (the search, only elements with a kind the
// person may create), then only the kinds of exactly this pair as option
// fields with sentence, explanation and effect from the server; one own kind
// preselected, 'depends on' below as 'General dependency'; 'serves' before
// 'affects' and 'affects' last between two initiatives; maintainers only
// outgoing and never 'affects'/'serves'; a fixed kind for the roadmap buttons
// without the choice of the kind. The behaviour was checked in Chromium and
// Firefox.
func TestRelationDialogUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	kinds := funcBody(t, src, "function relKinds(")
	targets := funcBody(t, src, "function relTargets(")
	texts := funcBody(t, src, "function relKindTexts(")
	form := funcBody(t, src, "function relForm(")

	for _, c := range []struct{ where, part, why string }{
		// rights: maintainers only outgoing, never affects/serves
		{kinds, "const maint = !can(R.edit);", "maintainer recognised by the missing right to edit"},
		{kinds, "if (maint && MAINT_NEVER.includes(rt.name)) continue;", "maintainers never 'affects'/'serves'"},
		{kinds, "for (const dir of (maint || fixed) ? ['out'] : ['out', 'in'])", "maintainers and fixed kinds only outgoing"},
		{kinds, "dir === 'in' && rt.name === K.rel.exchanges_data_with", "'exchanges data with' only once"},
		{kinds, "relTypeOK(rt.name, e.type, o.type)", "only kinds allowed for the pair"},
		// order and preselection
		{kinds, "if (rt.name === K.rel.depends_on) general.push(kind);", "'depends on' below the own kinds"},
		{kinds, "rt.name === K.rel.affects && e.type === K.type.initiative && o.type === K.type.initiative) last.push(kind);", "'affects' last between initiatives"},
		{kinds, "[...serves, ...own.filter(x => x.type !== K.rel.serves)]", "'serves' before 'affects'"},
		{kinds, "preset: list.length === 1 && !last.length && !serves.length ? list[0].id : ''", "preselected only with exactly one own kind"},
		{kinds, "if (fixed && rt.name !== fixed) continue;", "fixed kind"},
		// the search offers only elements with a possible kind
		{targets, "relKinds(e, o, fixed).list.length > 0", "only elements with a kind"},
		// texts: sentence with both names, explanation, effect from the server
		{texts, "t('ui.text.rel_sentence', { a, rel, b })", "sentence with the element of the side panel first"},
		{texts, "t('rel.depends_on.dialog')", "'General dependency'"},
		{texts, "`rel.${kind.type}.inverse.explain`", "explanation in both directions"},
		{texts, "kind.rt.planningWith", "planning note from the server"},
		{texts, "kind.rt.impact || 'none'", "effect from the server"},
		// first element, then kind
		{form, "t('ui.label.rel_step_element')", "step 1"},
		{form, "t('ui.label.rel_step_kind')", "step 2"},
		{form, "elementSearch({ id: 'rel-search', elements: targets,", "step 1 is the search"},
		{form, "type: 'radio', name: 'rel-kind'", "kinds as option fields"},
		{form, "R0.err = t('ui.text.rel_pick_kind')", "message without a kind"},
		{form, "if (o && R0.fixed && kind) {", "fixed kind: no step 2"},
		{form, "t('ui.text.rel_fixed', { rel: tRel(R0.fixed) })", "fixed kind as text above"},
		{form, "postJSON('/api/manual/relation', body)", "saved as before"},
		{form, "!can(R.edit) ? h('p', { class: 'note maint-note', text: MAINT_REL_NOTE() }) : null", "note for maintainers"},
	} {
		if !strings.Contains(c.where, c.part) {
			t.Errorf("%s: %q missing", c.why, c.part)
		}
	}
	if strings.Index(form, "const step1") > strings.Index(form, "let step2") ||
		strings.Index(form, "step1, step2, extras") < 0 {
		t.Error("the element must come before the kind")
	}
	for _, gone := range []string{"function relChoices(", "id: 'rel-type'", "id: 'rel-to'", "ui.option.rel_out", "ui.option.rel_reverse"} {
		if strings.Contains(src, gone) {
			t.Errorf("old dialog still there: %q", gone)
		}
	}
	// roadmap buttons open the dialog with a fixed kind
	road := funcBody(t, src, "function renderRoadmap(")
	for _, want := range []string{"onclick: () => openRelation(p.key, rel) }", "openRelation(p.key, K.rel.depends_on, K.type.initiative)"} {
		if !strings.Contains(road, want) {
			t.Errorf("renderRoadmap lacks %q", want)
		}
	}
}
