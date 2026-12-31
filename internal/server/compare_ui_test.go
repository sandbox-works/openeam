package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestDifferenceViewUI: the map's third view takes everything from
// /api/compare and the picture of the target state; the UI calculates nothing
// about the comparison itself, and the graph stays at the target state.
func TestDifferenceViewUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html := read("app.js"), read("index.html")
	if !strings.Contains(html, `<option value="compare" data-t="ui.option.mode_compare">`) || !strings.Contains(html, `id="f-only"`) {
		t.Error("index.html: option 'compare' or the box 'Changes only' missing")
	}
	for _, must := range []string{
		"api('/api/compare?' + new URLSearchParams({ from: compareFrom(), to: F.date, lead: F.lead }))",
		"mode: picMode(), date: F.date, today: TODAY", // picture and graph in the target state
		"$('#gr-mode').value = picMode();",
	} {
		if !strings.Contains(js, must) {
			t.Errorf("app.js: %q missing", must)
		}
	}
	if n := strings.Count(js, "mode: picMode()"); n != 3 { // the portfolio too
		t.Errorf("picture, portfolio and graph should all ask for picMode(), found %d", n)
	}
	// the comparison is only looked up: the functions of the difference view
	// read C and CX, never S.relations or the picture's effects
	body := regexp.MustCompile(`(?s)function (indexCompare|diffText|gapDiffText|renderDiffNote)\(.*?\n}\n`)
	found := body.FindAllString(js, -1)
	if len(found) != 4 {
		t.Fatalf("functions of the difference view: found %d of 4", len(found))
	}
	for _, f := range found {
		for _, bad := range []string{"S.relations", "S.elements", "outR[", "inR[", "picOf(", "P.elements", "milestones"} {
			if strings.Contains(f, bad) {
				t.Errorf("difference view calculates with %s:\n%s", bad, f)
			}
		}
	}
}

// TestMapFieldsFollowState: after every load the fields of the map show the
// filter state F. Firefox puts old field values back after the reload on
// logging out; without this the field showed 'Changes by reference date' while
// the map was drawn in the current state, and choosing the view again did
// nothing. Checked in Firefox and Chromium.
func TestMapFieldsFollowState(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	body := funcBody(t, string(b), "async function load(")
	for _, must := range []string{"syncMapControls();", "$('#f-lines').checked = F.lines;", "$('#f-lead').value = $('#g-lead').value = $('#pm-lead').value = F.lead;"} {
		if !strings.Contains(body, must) {
			t.Errorf("load(): %q missing", must)
		}
	}
	sync := funcBody(t, string(b), "function syncMapControls(")
	for _, must := range []string{"$('#f-mode').value = F.mode;", "$('#f-date').value = F.date;", "$('#f-only').checked = F.only;", "$('#f-color').value = F.color;"} {
		if !strings.Contains(sync, must) {
			t.Errorf("syncMapControls(): %q missing", must)
		}
	}
}
