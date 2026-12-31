package server

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// TestSidePanelUI checks the side panel in eight areas: /api/state delivers the
// most important fields per type from the model, and web/app.js only looks
// them up; head, action needed (a section that never folds), relationships
// with '+ Add relationship' beside the heading and the dialog above the
// list, key details, more details, maintenance, tools, empty fields and
// deleting, in this order; areas 3 to 8 are <details> with the defaults
// remembered per browser in a try block, with the
// exceptions for a contradiction, the dialog and a field being edited; the
// focus returns to the button after the dialog. Key details
// without origin, ≠ at the value, the origin collected under 'More details
// and origin'. The behaviour was checked
// in Chromium and Firefox (no JavaScript engine in the Go tests).
func TestSidePanelUI(t *testing.T) {
	r := testkit.NewRepo(t)
	sv := &Server{repo: r}
	rec := call(loggedIn(t, sv, model.RoleReader), "GET", "/api/state", "", nil)
	var st struct {
		MainAttrs map[string][]string `json:"mainAttrs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
		t.Fatalf("/api/state: %d %v", rec.Code, err)
	}
	for _, td := range model.Types {
		if !slices.Equal(st.MainAttrs[td.ID], model.MainAttrs(td.ID)) {
			t.Errorf("%s: mainAttrs %v, model %v", td.ID, st.MainAttrs[td.ID], model.MainAttrs(td.ID))
		}
	}

	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	panel := funcBody(t, src, "function renderPanel(")
	last := -1
	for _, part := range []string{
		"h('section', { class: 'p-action'",
		"kids.push(h('div', { class: 'p-rel-wrap' }, relAdd, panelSection('rel'",
		"panelSection('main'",
		"panelSection('portfolio'",
		"panelSection('more'",
		"panelSection('maint'",
		"panelSection('tools'",
		"panelSection('empty'",
	} {
		i := strings.Index(panel, part)
		if i < 0 {
			t.Errorf("renderPanel: %q missing", part)
			continue
		}
		if i < last {
			t.Errorf("renderPanel: %q out of order", part)
		}
		last = i
	}
	for _, c := range []struct{ where, part, why string }{
		{panel, "const mains = S.mainAttrs[e.type] || [];", "key details from the server"},
		{panel, "for (const [name] of conflicts) PS.open[areaOf(name)] = true;", "a contradiction opens the area of its field"},
		{panel, "if (ED.rel) PS.open.rel = true;", "the dialog opens 'relationships'"},
		{panel, "if (ED.attr) PS.open[", "a field being edited stays visible"},
		{panel, "if (acts.length) kids.push(", "action needed only when there is something to do"},
		{panel, "if (ED.rel && canEdit(k)) relKids.push(relForm(e));\n  if (rels.length) {", "dialog above the list"},
		{panel, "canEdit(k) && !ED.rel ? h('button', { type: 'button', id: 'rel-add'", "button only for editors, hidden during the dialog"},
		{panel, "t('ui.text.panel_mine')", "right line for maintainers"},
		{panel, "t('ui.text.panel_view_only')", "right line for readers"},
		{panel, "t(can(R.del) ? 'ui.heading.panel_empty_delete' : 'ui.heading.panel_empty'", "heading after the right to delete"},
		{src, "const PANEL_DEFAULT = { rel: true, main: true, portfolio: false, more: false, maint: false, tools: false, empty: false };", "defaults of the sections"},
		{src, "try { localStorage.setItem(PANEL_OPEN_KEY, JSON.stringify(PANEL_PREF)); } catch (_)", "remembered per browser, storage may be blocked"},
		{src, "h('details', { class: 'p-sec p-' + id, open: !!PS.open[id] }, h('summary', null, h('h3', { text: title })), kids);", "areas as <details> with the heading in the summary"},
		{funcBody(t, src, "function relForm("), "focusRelAdd();", "focus back on the button after the dialog"},
	} {
		if !strings.Contains(c.where, c.part) {
			t.Errorf("%s: %q missing", c.why, c.part)
		}
	}
	// Key details without origin, the origin of them under 'More details and
	// origin'; a contradiction stays as ≠ at the value and in action needed,
	// both jump to the origin.
	row := funcBody(t, src, "function fieldRow(")
	for _, c := range []struct{ where, part, why string }{
		{panel, "mainDl.append(...fieldRow(e, ad, true));", "key details in brief"},
		{panel, "if (e.attrs[ad.name]) originDl.append(...originRow(e, ad));", "origin of a filled key detail collected"},
		{panel, "h('h4', { class: 'p-origin-h', text: t('ui.heading.panel_origin') })", "origin under its own heading"},
		{panel, "jumpTo(k, areaOf(name), mains.includes(name) ? originId(name) : fieldId(name))", "action needed jumps to the origin"},
		{row, "if (a && !brief) dd.append(...originParts(e, ad, a));", "no origin line in brief"},
		{row, "brief && a && a.alt && a.alt.length ? h('a', { href: '#' + originId(ad.name), class: 'badge conf fv-conf', text: '≠'", "≠ at the value"},
		{row, "jumpTo(k, 'more', originId(ad.name))", "≠ jumps to the origin"},
		{funcBody(t, src, "function originParts("), "t('ui.button.discard_manual')", "discarding with the origin"},
	} {
		if !strings.Contains(c.where, c.part) {
			t.Errorf("%s: %q missing", c.why, c.part)
		}
	}
	if strings.Contains(row, "originText(") || strings.Contains(row, "discard_manual") {
		t.Error("fieldRow: origin only through originParts")
	}
	if strings.Index(panel, "panelSection('more'") > strings.Index(panel, "panelSection('maint'") {
		t.Error("order of the areas changed")
	}
	if strings.Contains(panel, "K.attr.description, K.attr.") || strings.Contains(src, "MAIN_ATTRS") {
		t.Error("renderPanel: own list of key details")
	}
	if strings.Contains(panel, "panelSection('action'") {
		t.Error("action needed must not fold")
	}
}
