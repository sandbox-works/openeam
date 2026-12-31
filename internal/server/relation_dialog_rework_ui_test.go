package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// TestRelationDialogReworkUI checks the reworked relationship dialog
// statically: every kind has its own title line, with a fixed kind only
// 'General dependency', the others already stand above; the message without a
// chosen kind stands at the list of kinds, above the first one, in the warning
// colour and announced to screen readers; the element search drops the type
// selection when only one type is on offer and then lists the elements right
// away; the impact sentence comes from the server's field impact, 'affects'
// with its own sentence on the target state, and no sentence speaks of the
// 'impact analysis' any more. The behaviour was checked in the browser (no
// JavaScript engine in the Go tests).
func TestRelationDialogReworkUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	texts := funcBody(t, src, "function relKindTexts(")
	form := funcBody(t, src, "function relForm(")
	search := funcBody(t, src, "function elementSearch(")
	for _, c := range []struct{ where, part, why string }{
		// the title line
		{texts, "title: kind.type === K.rel.depends_on ? t('rel.depends_on.dialog') : rel,", "title line for every kind"},
		{src, "const relKindBody = x => [x.title ? h('strong', { class: 'rk-title', text: x.title }) : null,", "the title line"},
		{form, "relKindBody(kind.type === K.rel.depends_on ? x : { ...x, title: '' })", "with a fixed kind no second title, except 'General dependency'"},
		// the kinds
		{form, "const kindErr = R0.field === 'type' && R0.err;", "message of the kind"},
		{form, "'aria-invalid': kindErr ? 'true' : null, 'aria-describedby': kindErr ? 'rel-kind-err' : null }", "list marked invalid for screen readers"},
		{form, "h('legend', { text: t('ui.label.rel_step_kind') }),\n      kindErr ? h('p', { id: 'rel-kind-err', class: 'rk-err', role: 'alert', text: R0.err }) : null,\n      kinds.list.map(", "message above the first kind"},
		{form, "R0.err = t('ui.text.rel_pick_kind')", "text of the message"},
		// the message
		{search, "const single = offered.size === 1 ? [...offered][0] : '';", "only one type on offer"},
		{search, "const st = { q: '', type: single,", "filter set to that type, the elements right away"},
		{search, "single ? null : h('label', null, t('ui.label.element_type'), typeSel)", "no type selection"},
		{search, "st.type = single; st.active = -1; render();", "Escape keeps the only type"},
		// the sentence
		{texts, "const impact = planning ? 'planning' : (kind.rt.impact || 'none');", "sentence from the server's impact"},
	} {
		if !strings.Contains(c.where, c.part) {
			t.Errorf("%s: %q missing", c.why, c.part)
		}
	}
	if i, j := strings.Index(form, "kinds.list.map("), strings.Index(form, "// Extra details"); i < 0 || j < i || strings.Contains(form[i:j], "err('type')") {
		t.Error("message of the kind still below the list")
	}
	css, err := fs.ReadFile(web.Files, "style.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		"#panel .relform .rk-title { font-size: 13px; font-weight: 600; }",
		"#panel .relform .rel-kinds.invalid { border: 2px solid var(--warn);",
		"#panel .relform .rk-err { margin: 0; color: var(--warn); font-size: 13px; font-weight: 600;",
		".search-opt:hover { background: var(--surface-2); box-shadow: inset 3px 0 0 var(--accent); }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Errorf("style.css: %q missing", rule)
		}
	}
	if strings.Contains(string(css), ".rk-sentence { font-weight: 600; }") {
		t.Error("the sentence is still bold, the title line carries the kind")
	}
	// The button's name instead of 'impact analysis', in every complete language
	for lng, m := range lang.Texts() {
		if m["_meta.complete"] != "true" {
			continue
		}
		button := m["ui.button.show_impact"]
		for _, k := range []string{"rel.impact.none", "rel.impact.picture", "rel.impact.planning"} {
			if !strings.Contains(m[k], button) {
				t.Errorf("%s: %s does not name the button %q: %q", lng, k, button, m[k])
			}
		}
		if !strings.Contains(m["rel.impact.picture"], m["relattr.effect"]) {
			t.Errorf("%s: rel.impact.picture does not name the field %q", lng, m["relattr.effect"])
		}
		for k, v := range m {
			if strings.HasPrefix(k, "rel.impact.") && (strings.Contains(v, "Auswirkungsanalyse") || strings.Contains(v, "impact analysis")) {
				t.Errorf("%s: %s still speaks of the impact analysis: %q", lng, k, v)
			}
		}
	}
}
