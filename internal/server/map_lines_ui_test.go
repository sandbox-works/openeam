package server

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// TestRelationLinesOnlyBetweenShownTiles: a relationship line is drawn only
// when both ends are tiles shown in the same view. An end without a tile on
// the map (initiative, location, data object, filtered out) has no line and
// no stand-in point. Before the fix the map looked the end up in the whole
// page and found the tile of the hidden graph view (after 'Show impact'):
// its box is empty, so the line started at the top left corner of the page
// (found with Server Werk 1 and its location Serverraum Werk Bielefeld).
// A static check of web/app.js; the behaviour was checked in Chromium.
func TestRelationLinesOnlyBetweenShownTiles(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, c := range []struct{ fn, scope string }{
		{"function drawLinks(", "map.querySelector(`.tile[data-key="},
		{"function drawGraphLinks(", "graph.querySelector(`.tile[data-key="},
	} {
		body := funcBody(t, js, c.fn)
		if !strings.Contains(body, c.scope) {
			t.Errorf("%s: tiles not looked up in the own view (%q missing)", c.fn, c.scope)
		}
		if strings.Contains(body, "document.querySelector(") {
			t.Errorf("%s: looks tiles up in the whole page", c.fn)
		}
		if !strings.Contains(body, "if (!el || !el.getClientRects().length) return null;") {
			t.Errorf("%s: a tile that is not shown still gets a line", c.fn)
		}
		if !strings.Contains(body, "if (!a || !b) continue;") {
			t.Errorf("%s: a line without both ends is not left out", c.fn)
		}
	}
}

// TestRelationLineTooltip: the tooltip of a relationship line on the map and
// in the graph reads the relationship in its direction with its display name
// from the language file, as the side panel does for an outgoing
// relationship ('Virtualisierungscluster läuft auf Server Werk 1'), never
// the stored key such as 'runs_on'. Both views build the line in linkPath.
// A static check of web/app.js plus the texts in German and English.
func TestRelationLineTooltip(t *testing.T) {
	js := readWeb(t, "app.js")
	body := funcBody(t, js, "function linkPath(")
	want := "tt.textContent = t('ui.text.rel_sentence', { a: nameOf(r.from), rel: tRel(r.type), b: nameOf(r.to) });"
	if !strings.Contains(body, want) {
		t.Errorf("linkPath(): tooltip not from the language file (%q missing)", want)
	}
	for _, c := range []struct{ fn, call string }{
		{"function drawLinks(", "linkPath(NS, d, l.r, linkKind(l.r.type))"},
		{"function drawGraphLinks(", "linkPath(NS, d, l.e, linkKind(l.e.type))"},
	} {
		b := funcBody(t, js, c.fn)
		if !strings.Contains(b, c.call) {
			t.Errorf("%s: line not built with %q", c.fn, c.call)
		}
		if strings.Contains(b, "tt.textContent") {
			t.Errorf("%s: own tooltip next to linkPath()", c.fn)
		}
	}
	for lng, want := range map[string]string{
		"de": "Virtualisierungscluster läuft auf Server Werk 1",
		"en": "Virtualisation cluster runs on Server Plant 1",
	} {
		from, to := "Virtualisierungscluster", "Server Werk 1"
		if lng == "en" {
			from, to = "Virtualisation cluster", "Server Plant 1"
		}
		got := lang.T(lng, "ui.text.rel_sentence", "a", from, "rel", lang.T(lng, "rel."+model.RelRunsOn), "b", to)
		if got != want {
			t.Errorf("%s: tooltip %q, want %q", lng, got, want)
		}
	}
}

// TestRelationArrowHeads: the arrow heads of the relationship lines on the
// map and in the graph. (1) The head points the way the last piece of line
// runs: every path ends with a straight piece at right angles to the tile
// edge (same x on the map, same y in the graph), and the marker sits on the
// end point (refX at the tip). (2) Lines start and end LINK.gap away from
// the tile edge. (3) Heads at the same tile edge stand side by side:
// spreadEnds orders them by the other end and spaces them, the tips at least
// LINK.min apart, all on one point only when the edge is too short.
// (4) Fixed size LINK.head, the same as the marker, full colour with a rim
// in the background colour; the graph fades only the line, not the head.
// A static check; the geometry itself (deviation 0 degrees, gap 3 px, no
// two tips closer than 8 px for ProFab ERP and Virtualisierungscluster) was
// measured in Chromium and Firefox at 1400 and 390 px.
func TestRelationArrowHeads(t *testing.T) {
	js, html, css := readWeb(t, "app.js"), readWeb(t, "index.html"), readWeb(t, "style.css")

	m := regexp.MustCompile(`const LINK = \{ gap: (\d+), stub: (\d+), head: (\d+), step: (\d+), min: (\d+), share: ([\d.]+) \};`).FindStringSubmatch(js)
	if m == nil {
		t.Fatal("web/app.js: LINK missing or changed in form")
	}
	num := func(i int) float64 { f, _ := strconv.ParseFloat(m[i], 64); return f }
	gap, stub, head, step, minTip, share := num(1), num(2), num(3), num(4), num(5), num(6)
	if gap < 2 || stub < head || step < head || minTip <= 0 || minTip > head || share <= 0 || share > 1 {
		t.Errorf("LINK out of range: gap %v, stub %v, head %v, step %v, min %v, share %v", gap, stub, head, step, minTip, share)
	}
	for _, id := range []string{"arr", "gr-arr"} {
		want := fmt.Sprintf(`<marker id="%s" class="arr" viewBox="0 0 10 10" refX="10" refY="5" markerWidth="%s" markerHeight="%s" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z"/></marker>`, id, m[3], m[3])
		if !strings.Contains(html, want) {
			t.Errorf("index.html: marker #%s not of size LINK.head with the tip on the end point:\nwant %s", id, want)
		}
	}
	for _, must := range []string{
		"marker.arr { overflow: visible; }",
		"marker.arr path { fill: var(--accent); stroke: var(--surface);",
		"#gr-links path.ln { fill: none; stroke: var(--accent); stroke-width: 1.6; stroke-linecap: round; stroke-opacity: .75; }",
		"#gr-links path.ln.hl { stroke-width: 3; stroke-opacity: 1; }",
	} {
		if !strings.Contains(css, must) {
			t.Errorf("style.css: %q missing", must)
		}
	}

	spread := funcBody(t, js, "function spreadEnds(")
	for _, must := range []string{"ends.sort((x, y) => x.other - y.other);", "Math.min(LINK.step, length * LINK.share / (n - 1))", "step < LINK.min ? 0 : (i - (n - 1) / 2) * step"} {
		if !strings.Contains(spread, must) {
			t.Errorf("spreadEnds(): %q missing", must)
		}
	}
	ends := funcBody(t, js, "function linkEnds(")
	for _, must := range []string{"add(l.bEdge, l.bLen, l.aPos, o => { l.bOff = o; });", "if (l.both) add(l.aEdge, l.aLen, l.bPos, o => { l.aOff = o; });", "spreadEnds(e.ends, e.length)"} {
		if !strings.Contains(ends, must) {
			t.Errorf("linkEnds(): %q missing", must)
		}
	}

	for _, c := range []struct {
		fn   string
		must []string
	}{
		{"function drawLinks(", []string{
			"ay: aTop ? a.t - LINK.gap : a.b + LINK.gap, by: bTop ? b.t - LINK.gap : b.b + LINK.gap,",
			"aEdge: r.from + (aTop ? '|t' : '|b'), bEdge: r.to + (bTop ? '|t' : '|b'),",
			"linkEnds(lines);",
			"const ax = l.a.cx + l.aOff, bx = l.b.cx + l.bOff;",
			"d = `M${ax},${l.ay} L${ax},${l.ay - s} C${ax},${l.ay - s - lift} ${bx},${l.by - s - lift} ${bx},${l.by - s} L${bx},${l.by}`;",
			"d = `M${ax},${l.ay} L${ax},${y1} C${ax},${m} ${bx},${m} ${bx},${y2} L${bx},${l.by}`;",
			"p.setAttribute('marker-end', 'url(#arr)');",
		}},
		{"function drawGraphLinks(", []string{
			"x1: right ? a.r + LINK.gap : a.l - LINK.gap, x2: right ? b.l - LINK.gap : b.r + LINK.gap,",
			"aEdge: e.from + (right ? '|r' : '|l'), bEdge: e.to + (right ? '|l' : '|r'),",
			"linkEnds(lines);",
			"const y1 = l.a.cy + l.aOff, y2 = l.b.cy + l.bOff;",
			"const d = `M${l.x1},${y1} L${xs1},${y1} C${m},${y1} ${m},${y2} ${xs2},${y2} L${l.x2},${y2}`;",
			"p.setAttribute('marker-end', 'url(#gr-arr)');",
		}},
	} {
		body := funcBody(t, js, c.fn)
		for _, must := range c.must {
			if !strings.Contains(body, must) {
				t.Errorf("%s: %q missing", c.fn, must)
			}
		}
	}
	if !strings.Contains(js, "const linkStub = space => Math.max(0, Math.min(LINK.stub, space / 2));") {
		t.Error("web/app.js: linkStub missing: the straight pieces must not overlap when tiles are close")
	}
}

func readWeb(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(web.Files, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestGroupTitleAboveLines: relationship lines that enter a tile from above
// pass behind the title of its group, never through its text: the title
// has a layer of its own above the lines, the background of the group, and
// is only as wide as its text. Between title and tiles there is room for an
// arrow head and its distance from the tile (LINK in web/app.js). A static
// check; the picture was checked in Firefox, light and dark, wide and narrow.
func TestGroupTitleAboveLines(t *testing.T) {
	css, js := readWeb(t, "style.css"), readWeb(t, "app.js")
	group, title, lines := cssRule(t, css, ".group"), cssRule(t, css, ".group > .gtitle"), cssRule(t, css, "#links")
	if z, err := strconv.Atoi(title["z-index"]); err != nil || z < 1 || title["position"] != "relative" || lines["z-index"] != "" {
		t.Errorf("title not above the lines: position %q, z-index %q, lines %q", title["position"], title["z-index"], lines["z-index"])
	}
	if title["background"] == "" || title["background"] != group["background"] {
		t.Errorf("title: background %q, group %q", title["background"], group["background"])
	}
	if title["align-self"] != "flex-start" {
		t.Errorf("title as wide as the group: align-self %q", title["align-self"])
	}
	px := func(what, v string) int {
		n, err := strconv.Atoi(strings.TrimSuffix(v, "px"))
		if err != nil {
			t.Fatalf("%s: %q is not a length in px", what, v)
		}
		return n
	}
	m := regexp.MustCompile(`const LINK = \{ gap: (\d+), stub: \d+, head: (\d+),`).FindStringSubmatch(js)
	if m == nil {
		t.Fatal("app.js: LINK not found")
	}
	room := px("gap", group["gap"]) + px("margin-bottom", title["margin-bottom"])
	if need := px("LINK.gap", m[1]) + px("LINK.head", m[2]); room < need {
		t.Errorf("%d px between title and tiles, an arrow head needs %d", room, need)
	}
}
