package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// UI texts: web/app.js and web/index.html contain
// no texts for people, only language file keys. index.html names
// them in data-t, data-t-title, data-t-placeholder and data-t-aria-label,
// app.js via t('…').

// uiKeyLike matches a string that looks like a key (also the prefix
// of a composed key such as 'type.').
var uiKeyLike = regexp.MustCompile(`^[a-z_]+\.([a-z0-9_]+\.)*[a-z0-9_]*$`)

// htmlTexts returns text nodes and attributes for people in index.html (without
// the content of <script> and <style>) with line number.
func htmlTexts(src string) []jsLit {
	var out []jsLit
	tok := regexp.MustCompile(`(?s)<!--.*?-->|<[^>]+>|[^<]+`)
	attr := regexp.MustCompile(`\s(title|placeholder|aria-label|alt)="([^"]*)"`)
	skip := ""
	for _, loc := range tok.FindAllStringIndex(src, -1) {
		x := src[loc[0]:loc[1]]
		line := 1 + strings.Count(src[:loc[0]], "\n")
		switch {
		case strings.HasPrefix(x, "<!--"):
		case strings.HasPrefix(x, "</"):
			if skip != "" && strings.HasPrefix(x, "</"+skip) {
				skip = ""
			}
		case strings.HasPrefix(x, "<"):
			for _, m := range attr.FindAllStringSubmatch(x, -1) {
				out = append(out, jsLit{m[2], line})
			}
			for _, tag := range []string{"script", "style"} {
				if strings.HasPrefix(x, "<"+tag) && !strings.HasSuffix(x, "/>") {
					skip = tag
				}
			}
		default:
			if skip == "" {
				if s := strings.TrimSpace(x); s != "" {
					out = append(out, jsLit{s, line})
				}
			}
		}
	}
	return out
}

func readWeb(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("web/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// uiValues returns all ui.… texts of the German language file, for comparing
// with whole strings in the code (catches short words such as "alle").
func uiValues() map[string]bool {
	out := map[string]bool{}
	for k, v := range lang.Texts()[lang.Default] {
		if strings.HasPrefix(k, "ui.") && utf8.RuneCountInString(v) >= 3 {
			out[v] = true
		}
	}
	return out
}

// germanInUI works like germanIn, plus whole ui.… texts of the language file.
func germanInUI(s string, words, values map[string]bool) string {
	if why := germanIn(s, words); why != "" {
		return why
	}
	if values[strings.TrimSpace(s)] {
		return "Text aus lang/de.json"
	}
	return ""
}

// cssSelector matches strings such as '#im-step3' or '.top nav button'; they are
// not texts (the "im" in them is not a German word).
var cssSelector = regexp.MustCompile(`^[#.\[][\w\-#.\[\]=*"':>~+(), ]*$`)

// uiNotTexts are strings in app.js that look German but are no texts for
// people (string → reason).
var uiNotTexts = map[string]string{"X-OpenEAM-Tenant": "name of an HTTP header with the program name (multi-tenant mode)"}

// TestNoGermanTextsInUI checks that neither app.js nor index.html
// contains text for people; index.html has no text with
// letters at all outside scripts.
func TestNoGermanTextsInUI(t *testing.T) {
	words, values := germanWords(), uiValues()
	js := jsStrings(readWeb(t, "app.js"))
	if len(js) < 1000 {
		t.Fatalf("only %d strings found in app.js", len(js))
	}
	for _, l := range js {
		if _, ok := uiNotTexts[l.s]; ok || cssSelector.MatchString(l.s) || uiKeyLike.MatchString(l.s) {
			continue
		}
		if why := germanInUI(l.s, words, values); why != "" {
			t.Errorf("web/app.js:%d: German text %q (%s), add it to lang/de.json under ui.… and use it with t()", l.line, l.s, why)
		}
	}
	letter := regexp.MustCompile(`\pL{2}`)
	for _, l := range htmlTexts(readWeb(t, "index.html")) {
		if letter.MatchString(l.s) {
			t.Errorf("web/index.html:%d: text %q, set it via data-t… from the language file", l.line, l.s)
		}
	}
	// style.css: text only via attr(…), never as content: '…'
	for i, line := range strings.Split(readWeb(t, "style.css"), "\n") {
		if regexp.MustCompile(`content:\s*['"][^'"]*\pL`).MatchString(line) {
			t.Errorf("web/style.css:%d: text in the CSS, set it via attr(data-…) from the language file: %s", i+1, strings.TrimSpace(line))
		}
	}
	// Counter-check
	for _, s := range []string{"alle", "Nur meine Elemente (", " (geplant)", "Sperren"} {
		if germanInUI(s, words, values) == "" {
			t.Errorf("counter-check: %q not recognised", s)
		}
	}
	for _, s := range []string{"#im-step3", "badge warn", "/api/import/preview", "ui.text.gap", "application/json"} {
		if !cssSelector.MatchString(s) && !uiKeyLike.MatchString(s) && germanInUI(s, words, values) != "" {
			t.Errorf("counter-check: %q wrongly recognised", s)
		}
	}
	if got := htmlTexts(`<p title="Hallo">Text <b>fett</b></p><script>x("Nein")</script>`); len(got) != 3 {
		t.Errorf("htmlTexts = %v", got)
	}
}

// uiKeysUsed returns the keys from app.js (strings with a known prefix) and
// index.html (data-t…), with line; prefixes of composed keys
// end with a dot.
func uiKeysUsed(t *testing.T) []jsLit {
	prefixes := map[string]bool{}
	for k := range lang.Texts()[lang.Default] {
		prefixes[k[:strings.IndexByte(k+".", '.')]] = true
	}
	var out []jsLit
	for _, l := range jsStrings(readWeb(t, "app.js")) {
		if uiKeyLike.MatchString(l.s) && prefixes[l.s[:strings.IndexByte(l.s, '.')]] {
			out = append(out, l)
		}
	}
	html := readWeb(t, "index.html")
	dataT := regexp.MustCompile(`data-t(?:-title|-placeholder|-aria-label)?="([^"]*)"`)
	for _, loc := range dataT.FindAllStringSubmatchIndex(html, -1) {
		out = append(out, jsLit{html[loc[2]:loc[3]], 1 + strings.Count(html[:loc[0]], "\n")})
	}
	return out
}

// TestUIKeysExist checks that every key the UI
// names is in lang/de.json (also as .one/.other), and every
// ui.… key of the language file is named in the UI.
func TestUIKeysExist(t *testing.T) {
	de := lang.Texts()[lang.Default]
	used := uiKeysUsed(t)
	if len(used) < 400 {
		t.Fatalf("only %d keys found in the UI", len(used))
	}
	var starts []string
	named := map[string]bool{}
	for _, l := range used {
		if strings.HasSuffix(l.s, ".") {
			starts = append(starts, l.s)
			found := false
			for k := range de {
				if strings.HasPrefix(k, l.s) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("web:%d: no key starts with %q", l.line, l.s)
			}
			continue
		}
		named[l.s] = true
		if _, ok := de[l.s]; ok {
			continue
		}
		if _, ok := de[l.s+".one"]; ok {
			continue
		}
		t.Errorf("web:%d: key %q missing in lang/de.json", l.line, l.s)
	}
	// unused ui.… keys
	plural := regexp.MustCompile(`\.(one|other|short)$`)
	for k := range de {
		if !strings.HasPrefix(k, "ui.") {
			continue
		}
		base := plural.ReplaceAllString(k, "")
		if named[base] {
			continue
		}
		dyn := false
		for _, s := range starts {
			if strings.HasPrefix(base, s) {
				dyn = true
				break
			}
		}
		if !dyn {
			t.Errorf("key %q is not used in the UI", k)
		}
	}
}

// TestShortFormNotLonger checks that a short form .short is not longer than
// the long form; soft hyphens do not count.
func TestShortFormNotLonger(t *testing.T) {
	n := 0
	for lng, m := range lang.Texts() {
		for k, v := range m {
			long, ok := strings.CutSuffix(k, ".short")
			if !ok {
				continue
			}
			n++
			lv, found := m[long]
			if !found {
				t.Errorf("%s: %q without long form %q", lng, k, long)
				continue
			}
			count := func(s string) int { return utf8.RuneCountInString(strings.ReplaceAll(s, "­", "")) }
			if count(v) > count(lv) {
				t.Errorf("%s: short form %q = %q is longer than %q", lng, k, v, lv)
			}
		}
	}
	if n == 0 {
		t.Error("no short form found")
	}
}

// TestTextFunctionNotShadowed checks that no variable and no parameter in app.js
// is called t; otherwise it shadows the text function t() and the page only
// breaks when it is called.
func TestTextFunctionNotShadowed(t *testing.T) {
	shadow := regexp.MustCompile(`\b(const|let|var)\s+t\b|[(\[,]\s*t\s*[,)\]=]|\bt\s*=>`)
	for i, line := range strings.Split(readWeb(t, "app.js"), "\n") {
		if m := shadow.FindString(line); m != "" {
			t.Errorf("web/app.js:%d: %q shadows t(): %s", i+1, m, strings.TrimSpace(line))
		}
	}
	for _, s := range []string{"const t = h('div')", "([t, list]) =>", "map(t => x)", "(a, t) => 1"} {
		if !shadow.MatchString(s) {
			t.Errorf("counter-check: %q not recognised", s)
		}
	}
	if shadow.MatchString("t('ui.text.gap', { n })") || shadow.MatchString("x.t = 1") {
		t.Error("counter-check: call wrongly recognised")
	}
}

// TestRoadmapColourPerStatus checks that the roadmap bars have a colour per
// status; the CSS class is named after the stored key (English, pb-in_progress
// instead of pb-in-umsetzung).
func TestRoadmapColourPerStatus(t *testing.T) {
	css := readWeb(t, "style.css")
	for _, st := range []string{model.StatusPlanned, model.StatusInProgress, model.StatusCompleted, model.StatusOnHold} {
		if !strings.Contains(css, ".pb-"+st+" {") {
			t.Errorf("web/style.css: no colour for status %q (.pb-%s)", st, st)
		}
	}
	if !strings.Contains(readWeb(t, "app.js"), "'rm-bar pb-' + st") {
		t.Error("web/app.js: bar without class pb-<status>")
	}
}

// TestTightPlaces: in tight places (button, tab, column header) the test
// reports a hint, not an error, when a translation is more than twice as long
// as the German text. The browser check with the pseudo language remains
// authoritative.
func TestTightPlaces(t *testing.T) {
	de := lang.Texts()[lang.Default]
	for lng, m := range lang.Texts() {
		if lng == lang.Default {
			continue
		}
		for k, v := range m {
			if !strings.HasPrefix(k, "ui.button.") && !strings.HasPrefix(k, "ui.tab.") && !strings.HasPrefix(k, "ui.column.") {
				continue
			}
			if d, ok := de[k]; ok && utf8.RuneCountInString(v) > 2*utf8.RuneCountInString(d) {
				t.Logf("hint %s: %q = %q, more than twice as long as %q", lng, k, v, d)
			}
		}
	}
}

// TestSpaceRulesInCSS checks rules that were once missing. The browser check
// with the pseudo language remains authoritative
// (docs/entwicklerdokumentation.md 7.2); this test only makes sure the rules
// do not disappear again.
func TestSpaceRulesInCSS(t *testing.T) {
	css := readWeb(t, "style.css")
	rule := func(sel string) string {
		t.Helper()
		m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sel) + `\s*\{([^}]*)\}`).FindStringSubmatch(css)
		if m == nil {
			t.Errorf("web/style.css: rule %q missing", sel)
			return ""
		}
		return m[1]
	}
	// never hyphenate column headers inside a word: otherwise the column shrinks to one syllable
	if th := rule("th"); !strings.Contains(th, "hyphens: manual") || strings.Contains(th, "anywhere") {
		t.Errorf("th: column headers may only wrap between words: %s", th)
	}
	// buttons in tables wrap below each other; the cell does not keep them on one line
	if regexp.MustCompile(`row-actions[^{]*\{[^}]*nowrap`).MatchString(css) {
		t.Error("td.row-actions with nowrap: buttons widen the table beyond its frame")
	}
	// fields in the grid at least as wide as their content (selects not cut off)
	if g := rule(".grid > label"); !strings.Contains(g, "min-width: fit-content") {
		t.Errorf(".grid > label: %s", g)
	}
	// long words do not widen the page
	if b := rule("body"); !strings.Contains(b, "overflow-wrap: break-word") {
		t.Errorf("body: %s", b)
	}
	// names on tiles wrap between words or with hyphenation, never anywhere in
	// a word; the badges move to a line of their own instead of squeezing the
	// name ("Auftragsabwicklun g" with four badges)
	if r := rule(".tile"); !strings.Contains(r, "flex-wrap: wrap") || !strings.Contains(r, "width: 168px") {
		t.Errorf(".tile: badges must be able to move to a line of their own: %s", r)
	}
	if r := rule(".tile .name"); !strings.Contains(r, "hyphens: auto") || !strings.Contains(r, "width: min-content") ||
		!strings.Contains(r, "min-width: 96px") || strings.Contains(r, "word-break") || strings.Contains(r, "anywhere") {
		t.Errorf(".tile .name: %s", r)
	}
	// row header of the map wide enough for "Anwendungen" without hyphenation
	m := regexp.MustCompile(`grid-template-columns: (\d+)px 1fr`).FindStringSubmatch(rule(".layer"))
	if m == nil {
		t.Error(".layer: width of the row header not found")
	} else if n, _ := strconv.Atoi(m[1]); n < 128 {
		t.Errorf(".layer: row header %dpx, at least 128px", n)
	}
}
