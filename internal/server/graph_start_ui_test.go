package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestGraphStartUI checks statically that the dependencies tab chooses its
// start element with the element search of the relationship dialog: no select
// with every element any more and no search of its own, all elements from
// /api/state on offer (the server accepts any as start), the chosen element as
// text with 'Other element', and the other ways in unchanged (side panel and
// gap analysis via showGraph, double click on a tile). The behaviour was
// checked in Chromium and Firefox.
func TestGraphStartUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := funcBody(t, src, "function renderGraphStart(")
	for _, c := range []struct{ part, why string }{
		{"elementSearch({ id: 'gr-search', elements: S.elements,", "the search on all elements"},
		{"onPick: x => { G.start = x.key; G.picking = false; renderGraph();", "choosing sets the start and draws the graph"},
		{"t('ui.label.start_element')", "labelled 'Start element'"},
		{"t('ui.button.rel_change_element')", "'Other element' as in the relationship dialog"},
		{"id: 'gr-start-name'", "the chosen element as text"},
		{"G.startData === S", "built again only when start or data change"},
	} {
		if !strings.Contains(start, c.part) {
			t.Errorf("%s: %q missing in renderGraphStart", c.why, c.part)
		}
	}
	// no search or rule of its own
	for _, bad := range []string{".filter(", "includes(", "toLowerCase", "searchFold(", "relTypeOK(", "api(", "fetch("} {
		if strings.Contains(start, bad) {
			t.Errorf("renderGraphStart searches or filters on its own: %q", bad)
		}
	}
	if !strings.Contains(funcBody(t, src, "function syncGraphControls("), "renderGraphStart();") {
		t.Error("syncGraphControls must draw the start element")
	}
	// the old select is gone
	html, err := fs.ReadFile(web.Files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), `<select id="gr-start">`) || !strings.Contains(string(html), `<div id="gr-start" class="gr-start"></div>`) {
		t.Error("index.html: the start element must be the search area, not a select")
	}
	if strings.Contains(src, "$('#gr-start').addEventListener('change'") || strings.Contains(src, "ui.option.pick_element") {
		t.Error("app.js: rest of the old select")
	}
	// the other ways in stay
	for _, want := range []string{
		"function showGraph(k, dir) {\n  G.start = k; G.picking = false;",
		"el.addEventListener('dblclick', () => { G.start = n.key; G.picking = false; renderGraph(); });",
		"onclick: () => showGraph(k, 'up')",
		"onclick: () => showGraph(k, 'down')",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("way into the graph missing: %q", want)
		}
	}
	if !strings.Contains(funcBody(t, src, "async function renderGaps("), "showGraph(g.key, 'up')") {
		t.Error("the gap analysis must still open the graph")
	}
}
