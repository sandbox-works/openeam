package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// portfolioHarness loads the whole web/app.js in Node with a small stand-in
// for the page, gives it the real answers of the server for one role and
// prints what the side panel offers: it runs the code instead of comparing
// text.
const portfolioHarness = `
const vm = require('vm'), fs = require('fs');
const input = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'));
class Node {
  constructor(tag) { this.tag = tag; this.nodeType = 1; this.kids = []; this.attrs = {}; this.on = {}; this.hidden = false; this.dataset = {}; this.className = '';
    this.style = { setProperty() {}, cssText: '' }; this.classList = { add() {}, remove() {}, toggle() {}, contains: () => false }; }
  get firstChild() { return this.kids[0] || null; }
  get childElementCount() { return this.kids.length; }
  set textContent(v) { this.kids = [text(v)]; }
  get textContent() { return this.nodeType === 3 ? this.data : this.kids.map(k => k.textContent).join(''); }
  set value(v) { this.val = v; } get value() { return this.val !== undefined ? this.val : this.attrs.value; }
  setAttribute(k, v) { this.attrs[k] = String(v); }  removeAttribute(k) { delete this.attrs[k]; }
  addEventListener(k, f) { (this.on[k] = this.on[k] || []).push(f); }
  append(...k) { this.kids.push(...k.map(x => (x && x.nodeType ? x : text(x)))); }
  replaceWith(n) { const p = [panel, ...panel.all()].find(x => x.kids.includes(this)); p.kids[p.kids.indexOf(this)] = n; }
  replaceChildren(...k) { this.kids = []; this.append(...k); }
  all() { return this.kids.flatMap(k => (k.nodeType === 1 ? [k, ...k.all()] : [])); }
  querySelector(s) { return this.querySelectorAll(s)[0] || null; }
  querySelectorAll(s) {
    if (s === ':scope > dt') return this.kids.filter(k => k.tag === 'dt');
    if (s[0] === '#') return this.all().filter(k => k.attrs.id === s.slice(1));
    return [];
  }
  scrollIntoView() {} focus() {} click() { for (const f of this.on.click || []) f({ preventDefault() {}, stopPropagation() {}, target: this }); }
}
const text = v => { const n = new Node(''); n.nodeType = 3; n.data = String(v); return n; };
const panel = new Node('aside'), other = {};
const sent = [];
const document = {
  createElement: x => new Node(x), createTextNode: text, documentElement: new Node('html'), body: new Node('body'),
  addEventListener() {}, getElementById: id => panel.querySelector('#' + id), querySelectorAll: () => [],
  querySelector: s => (s === '#panel' ? panel : panel.querySelector(s) || (s.startsWith('#pf-') || s.startsWith('#panel-') ? null : (other[s] = other[s] || new Node('div')))),
};
const ctx = { document, console, Intl, URLSearchParams, setTimeout: () => 0, localStorage: { getItem: () => null, setItem() {} }, window: { addEventListener() {} },
  fetch: async (path, opts) => {
    sent.push({ path: path.split('?')[0], body: opts && opts.body ? JSON.parse(opts.body) : null });
    const body = path.startsWith('/api/portfolio') ? input.portfolio : path.startsWith('/api/manual/suggest-key') ? { key: 'V-900' } : path.startsWith('/api/manual/') ? { key: 'V-900' } : input.state;
    return { ok: true, status: 200, json: async () => body };
  } };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\n;globalThis.app = { start(i) { TX = i.texts; ME = i.status; S = i.state; initModel(); index(); P = { mode: K.mode.current, elements: {}, units: [] }; PANEL_PREF = { portfolio: true }; load = async () => {}; },' +
  ' open(k) { sel = k; renderPanel(k); }, wait: loadPortfolio, tab(show, sort, down) { Object.assign(PM, { show, sort, down }); renderPortfolio(); },' +
  ' colour: () => setColor("portfolio"), tile(k) { const n = tile(byKey[k]); return [COLORS.portfolio.of(byKey[k]), n.className, n.attrs.title.split("\\n").pop()]; } };', ctx);
const tick = () => new Promise(r => setImmediate(r));
(async () => {
  ctx.app.start(input);
  const out = {}, panels = {};
  for (const key of input.keys || []) {
    ctx.app.open(key);
    for (let i = 0; i < 5; i++) await tick();
    const area = panel.all().find(n => n.className === 'p-sec p-portfolio');
    const o = panels[key] = { area: !!area, pencils: [], discards: [], button: false, text: area ? area.textContent : '' };
    if (!area) continue;
    const list = area.all();
    list.forEach((n, i) => {
      if (n.tag !== 'dd') return;
      const name = list.slice(0, i).reverse().find(x => x.tag === 'dt').attrs.id.slice(3);
      if (n.all().some(x => x.className === 'icon')) o.pencils.push(name);
      if (n.all().some(x => x.className === 'linkbtn')) o.discards.push(name);
    });
    const b = panel.querySelector('#pf-new');
    o.button = !!b;
    if (b) {
      b.click();
      for (let i = 0; i < 5; i++) await tick();
      panel.all().find(n => n.className === 'primary').click();
      for (let i = 0; i < 5; i++) await tick();
      o.sent = sent.filter(x => x.path === '/api/manual/element').pop().body;
    }
  }
  await ctx.app.wait(); out.panels = panels;
  out.tab = (input.tab || []).map(x => {
    ctx.app.tab(x.show, x.sort, x.down);
    const cells = {};
    for (const c of other['#pm-matrix'].all().filter(n => n.className === 'pm-cell')) {
      const tiles = c.kids.filter(n => n.className.startsWith('pm-tile'));
      if (c.kids.length) cells[c.attrs['aria-label']] = tiles.map(n => n.attrs['data-key'] + (n.className.includes('decided') ? '*' : '') + (n.textContent.includes('⚠') ? '!' : '')).concat(c.kids.filter(n => !tiles.includes(n)).map(n => n.textContent));
    }
    return { cells, rows: other['#pm-list'].all().filter(n => n.tag === 'tr' && n.attrs['data-key']).map(n => n.attrs['data-key']), unrated: other['#pm-unrated'].textContent };
  });
  if (input.colours) { await ctx.app.colour(); out.colours = Object.fromEntries(input.colours.map(k => [k, ctx.app.tile(k)])); }
  console.log(JSON.stringify(out));
})().catch(e => { console.error(e); process.exit(1); });
`

// portfolioPanel is what the side panel of one element offers.
type portfolioPanel struct {
	Area              bool
	Pencils, Discards []string
	Button            bool
	Text              string
	Sent              map[string]any
}

// portfolioTab is the matrix (per step the keys, * decided, ! hint) and the
// list of the tab for one choice of 'Show' and sorting.
type portfolioTab struct {
	Cells   map[string][]string
	Rows    []string
	Unrated string
}

type portfolioUI struct {
	Panels map[string]portfolioPanel
	Tab    []portfolioTab
	// Colours of map tiles in the colour mode 'Portfolio decision':
	// stripe, classes, last line of the tooltip.
	Colours map[string][]string
}

// runPortfolioUI runs web/app.js in Node with the answers of the server h.
func runPortfolioUI(t *testing.T, node string, h http.Handler, in map[string]any) portfolioUI {
	t.Helper()
	for name, path := range map[string]string{"texts": "/api/texts?lang=de", "status": "/api/auth/status", "state": "/api/state", "portfolio": "/api/portfolio"} {
		rec := call(h, "GET", path, "", nil)
		if rec.Code != 200 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		in[name] = json.RawMessage(rec.Body.Bytes())
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script, file := filepath.Join(dir, "harness.js"), filepath.Join(dir, "input.json")
	for name, content := range map[string][]byte{script: []byte(portfolioHarness), file: b} {
		if err := os.WriteFile(name, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(node, script, testkit.Path(t, "web", "app.js"), file).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got portfolioUI
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return got
}

// TestPortfolioPanelRights runs web/app.js for each role with the answers of
// the server for this role: pencil and discard at the four fields, and 'Create
// initiative' for an open decision with the effect the server names. The form
// then sends exactly that.
func TestPortfolioPanelRights(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: install node to run this test; TestPortfolioFieldUI checks the text only")
	}
	f := portfolioSetup(t)
	f.rate(t, "A-001", "4", "2", "eliminate", "")
	f.rate(t, "A-002", "4", "4", "invest", "")
	pia := testkit.TestUser(t, f.r, "pia", model.RoleMaintainer, testPassword)
	if rec := call(f.adm, "POST", "/api/manual/maintainers", `{"key":"A-001","users":["`+pia.ID+`"]}`, nil); rec.Code != 200 {
		t.Fatalf("maintainer: %d %s", rec.Code, rec.Body.String())
	}
	ratings := []string{model.AttrBusinessValue, model.AttrTechnicalQuality, model.AttrAssessmentNote}
	all := []string{model.AttrBusinessValue, model.AttrTechnicalQuality, decisionAttr, model.AttrAssessmentNote}
	const own, foreign, server = "A-001", "A-002", "I-001"
	for _, c := range []struct {
		user, role string
		own, other []string // fields with a pencil at the own and at a foreign element
		button     bool
	}{
		{"lea", model.RoleReader, nil, nil, false},
		{"pia", model.RoleMaintainer, ratings, nil, false},
		{"arno", model.RoleArchitect, ratings, ratings, true},
		{"vera", model.RoleAdmin, all, all, true},
	} {
		got := runPortfolioUI(t, node, asUser(t, f.h, f.r, c.user, c.role), map[string]any{"keys": []string{own, foreign, server}}).Panels
		if got[server].Area {
			t.Errorf("%s: area 'Portfolio' at an IT system", c.role)
		}
		for key, want := range map[string][]string{own: c.own, foreign: c.other} {
			g := got[key]
			if !g.Area || !slices.Equal(g.Pencils, want) && len(g.Pencils)+len(want) > 0 {
				t.Errorf("%s %s: pencils %v, want %v", c.role, key, g.Pencils, want)
			}
			for _, d := range g.Discards {
				if !slices.Contains(want, d) {
					t.Errorf("%s %s: discard offered at %s", c.role, key, d)
				}
			}
			if slices.Contains(want, decisionAttr) != slices.Contains(g.Discards, decisionAttr) {
				t.Errorf("%s %s: discard at the decision: %v", c.role, key, g.Discards)
			}
			if want := c.button && key == foreign; g.Button != want { // only there the decision is open
				t.Errorf("%s %s: button for an initiative %v, want %v", c.role, key, g.Button, want)
			}
			if g.Button && (g.Sent["affects"] != key || g.Sent["effect"] != model.EffectChanges || g.Sent["type"] != model.TypeInitiative) {
				t.Errorf("%s %s: sent %v", c.role, key, g.Sent)
			}
		}
		// everybody reads suggestion, hint and what is open
		for _, want := range []string{"4 – unverzichtbar", "2 – mit deutlichen Mängeln", "Vorschlag: migrieren", "weicht vom Vorschlag", "Umgesetzt durch V-001 (löst ab, 31.12.2027)", "Kritikalität: geschäftskritisch"} {
			if key := own; !strings.Contains(got[key].Text, want) {
				t.Errorf("%s: %q missing in %s", c.role, want, got[key].Text)
			}
		}
	}
}

// TestPortfolioTabUI runs the tab with the answers of the server: each
// application stands in the step of its two ratings, an overfull step passes
// the rest on to the list, 'Show' and sorting work, applications without a
// value stay at the end in both directions.
func TestPortfolioTabUI(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: install node to run this test")
	}
	f := portfolioSetup(t)
	f.rate(t, "A-001", "4", "2", "migrate", "")
	f.rate(t, "A-002", "4", "4", "eliminate", "")
	f.rate(t, "A-003", "2", "3", "migrate", "Vorgabe")
	f.rate(t, "A-004", "1", "1", "", "")
	const extra = 14
	testkit.Update(t, f.r, func(tx store.Tx) error {
		for i := range extra {
			key := fmt.Sprintf("A-1%02d", i)
			if err := maintenance.CreateElementWith(tx, model.TypeApplication, key, fmt.Sprintf("Zusatz %02d", i),
				map[string]string{model.AttrBusinessValue: "3", model.AttrTechnicalQuality: "4"}, testkit.Act(testkit.Now)); err != nil {
				return err
			}
		}
		return nil
	})
	show := func(show, sort string, down bool) map[string]any {
		return map[string]any{"show": show, "sort": sort, "down": down}
	}
	got := runPortfolioUI(t, node, f.adm, map[string]any{"tab": []any{show("", "name", false), show("", "value", true), show("", "value", false),
		show("unrated", "name", false), show("undecided", "name", false), show("hints", "name", false),
		show("gaps", "hints", true)}}).Tab
	if len(got) != 7 {
		t.Fatalf("%d answers", len(got))
	}
	cell := func(v, q int) string { return fmt.Sprintf("Fachlicher Wert %d, Technische Qualität %d", v, q) }
	c := got[0].Cells
	for want, have := range map[string][]string{"A-001*": c[cell(4, 2)], "A-002*!": c[cell(4, 4)], "A-003*!": c[cell(2, 3)], "A-004": c[cell(1, 1)]} {
		if len(have) != 1 || have[0] != want {
			t.Errorf("tile %s: %v", want, have)
		}
	}
	if full := c[cell(3, 4)]; len(c) != 5 || len(full) != 13 || full[0] != "A-100" || full[12] != "und 2 weitere" {
		t.Errorf("overfull step: %v in %v", full, c)
	}
	const unrated = 5 // of the nine sample applications
	if n := len(got[0].Rows); n != 9+extra || !strings.HasPrefix(got[0].Unrated, "Nicht bewertet: 5 Anwendungen.") {
		t.Errorf("%d rows, %q", n, got[0].Unrated)
	}
	if r := got[1].Rows; r[0] != "A-001" || r[1] != "A-002" || r[2] != "A-100" || r[17] != "A-004" {
		t.Errorf("by value, high first: %v", r)
	}
	if r := got[2].Rows; r[0] != "A-004" || r[1] != "A-003" || !slices.Equal(r[18:], got[1].Rows[18:]) {
		t.Errorf("by value, low first: %v", r)
	}
	if n := len(got[3].Rows); n != unrated {
		t.Errorf("unrated: %v", got[3].Rows)
	}
	if n := len(got[4].Rows); n != 9+extra-3 {
		t.Errorf("undecided: %d", n)
	}
	if !slices.Equal(got[5].Rows, []string{"A-002"}) {
		t.Errorf("with a hint: %v", got[5].Rows)
	}
	// A-002: two gaps, one of them medium; A-003: medium; then the five unrated ones
	if r := got[6].Rows; len(r) != 2+unrated || r[0] != "A-002" || r[1] != "A-003" {
		t.Errorf("with a gap: %v", r)
	}
}

// TestPortfolioColours: in the colour mode the stripe follows the decision, a
// mere suggestion is hatched, everything else stays grey, and the map gets no
// further sign.
func TestPortfolioColours(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: install node to run this test")
	}
	f := portfolioSetup(t)
	f.rate(t, "A-002", "4", "4", "eliminate", "")
	f.rate(t, "A-003", "2", "3", "", "")
	keys := []string{"A-002", "A-003", "A-004", "I-001"}
	got := runPortfolioUI(t, node, f.adm, map[string]any{"colours": keys}).Colours
	for i, want := range []struct {
		stripe, text string
		hatched      bool
	}{
		{"var(--pf-eliminate)", "Entscheidung: eliminieren", false},
		{"var(--pf-tolerate)", "Vorschlag: tolerieren", true},
		{"#c5c9d0", "", false},
		{"#c5c9d0", "", false},
	} {
		g := got[keys[i]]
		if len(g) != 3 || g[0] != want.stripe || strings.Contains(g[1], "derived") != want.hatched || want.text != "" && g[2] != want.text {
			t.Errorf("%s: %q, want %+v", keys[i], g, want)
		}
	}
}
