package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestConsequencesDialogUI: dragging, the dialog 'Dates' and the side panel
// (start, end, status of an initiative) ask the server for the consequences
// first (preview: true, with the lead time) and save only after 'Save', with
// expect; Cancel aborts the request and puts the bar back; 409 loads the data
// again with a clear text. The dialog only shows what the server sends. A
// static check of web/app.js and index.html; the behaviour was checked in
// Firefox and Chromium.
func TestConsequencesDialogUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html := read("app.js"), read("index.html")
	for _, must := range []string{`<dialog id="cons-dialog" aria-labelledby="cd-title">`, `<div id="cd-body" aria-live="polite"></div>`,
		`id="cd-save" class="primary" data-t="ui.button.save"`, `id="cd-cancel" class="ghost" data-t="ui.button.cancel"`} {
		if !strings.Contains(html, must) {
			t.Errorf("index.html: %q missing", must)
		}
	}
	confirm := funcBody(t, js, "function confirmChange(")
	for _, must := range []string{"new AbortController()", "t('ui.text.cons_calculating')", "$('#cons-dialog').showModal();",
		"body: JSON.stringify({ ...body, preview: true, lead: F.lead })", "signal: ctrl.signal", "$('#cd-save').disabled = true;"} {
		if !strings.Contains(confirm, must) {
			t.Errorf("confirmChange(): %q missing", must)
		}
	}
	// the dialog opens before the answer arrives
	if o, a := strings.Index(confirm, "showModal()"), strings.Index(confirm, "api(path"); o < 0 || a < 0 || o > a {
		t.Error("confirmChange(): the dialog must open before the request")
	}
	if !strings.Contains(funcBody(t, js, "function closeCons("), "c.ctrl.abort();") {
		t.Error("closeCons(): Cancel does not end the calculation")
	}
	if !strings.Contains(js, "$('#cons-dialog').addEventListener('cancel', ev => { ev.preventDefault(); closeCons(null); });") {
		t.Error("Escape does not cancel the preview")
	}
	// the dialog computes nothing: no request and no date arithmetic in renderCons
	render := funcBody(t, js, "function renderCons(")
	for _, never := range []string{"api(", "postJSON(", "utc(", "new Date(", "DAY"} {
		if strings.Contains(render, never) {
			t.Errorf("renderCons(): %q, the dialog only shows the answer", never)
		}
	}
	for _, must := range []string{"a.unchanged", "a.none", "a.today", "a.target", "a.until", "a.plans", "a.nextBefore", "a.nextAfter"} {
		if !strings.Contains(render, must) {
			t.Errorf("renderCons(): %q not shown", must)
		}
	}
	// whether an effect comes only later is the server's word (postponed), not computed
	if elems := funcBody(t, js, "function consElems("); !strings.Contains(elems, "x.postponed ? CONS_LATER[kind] : CONS_ELEM[kind]") || strings.Contains(elems, "ef.effect ===") {
		t.Errorf("consElems(): postponed must come from the server:\n%s", elems)
	}
	if !strings.Contains(funcBody(t, js, "function consGaps("), "x.cause ?") {
		t.Error("consGaps(): the cause from the server is not shown")
	}
	// every caller: preview first, save with expect, 409 with its own text
	for _, c := range []struct{ head, cancel, stale string }{
		{"async function saveDates(", "if (!ok) return;", "consStale(name);"},
		{"function dragBar(", "if (!ok) { place(s0, e0); return; }", "if (ex.status === 409) { consStale(name); return; }"},
		{"async function saveField(", "if (!ok) return;", "t('ui.text.cons_stale'"},
	} {
		body := funcBody(t, js, c.head)
		p, s := strings.Index(body, "confirmChange("), strings.Index(body, "ok.expect")
		if p < 0 || s < 0 || p > s {
			t.Errorf("%s preview before saving with expect missing", c.head)
		}
		for _, must := range []string{c.cancel, c.stale, "if (ok.error) throw ok.error;"} {
			if !strings.Contains(body, must) {
				t.Errorf("%s %q missing", c.head, must)
			}
		}
	}
	if !strings.Contains(js, "const previewField = name => [K.attr.start_date, K.attr.end_date, K.attr.status].includes(name);") {
		t.Error("previewField differs from maintenance.PreviewFields")
	}
	stale := funcBody(t, js, "async function consStale(")
	for _, must := range []string{"t('ui.text.cons_stale', { name })", "await load();"} {
		if !strings.Contains(stale, must) {
			t.Errorf("consStale(): %q missing", must)
		}
	}
}
