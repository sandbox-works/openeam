package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestElementSearchUI checks the element search in web/app.js statically: at
// most 50 hits with a note on the rest, name or key in any case, groups in the
// order of the model types, the type filter only with types that have hits,
// the types with their number when nothing is entered, combobox and listbox
// roles for screen readers, arrow keys, Enter and Escape (which only empties
// the search and does not close the side panel), and no request to the server
// of its own. The behaviour itself was checked in Chromium and Firefox (no
// JavaScript engine in the Go tests).
func TestElementSearchUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := strings.Index(src, "// Element search:")
	end := strings.Index(src, "// Relationship types that are possible for an element")
	if start < 0 || end < start {
		t.Fatal("element search block not found in app.js")
	}
	block := src[start:end]
	fn := func(name string) string {
		i := strings.Index(block, "function "+name+"(")
		if i < 0 {
			t.Fatalf("function %s missing", name)
		}
		j := strings.Index(block[i+1:], "\nfunction ")
		if j < 0 {
			return block[i:]
		}
		return block[i : i+1+j]
	}
	search, widget := fn("searchElements"), fn("elementSearch")

	for _, c := range []struct{ where, part, why string }{
		{block, "const SEARCH_MAX = 50;", "at most 50 hits"},
		{block, "toLocaleLowerCase(LOCALE)", "any case, after the language"},
		{search, "searchFold(val(e, K.attr.name)).includes(q) || searchFold(e.key).includes(q)", "name or key"},
		{search, "S.types.map(x => x.id)", "groups in the order of the model types"},
		{search, "!type || e.type === type", "type filter"},
		{search, "shown.slice(0, max)", "cut after max hits"},
		{search, "more: Math.max(0, shown.length - max)", "number of further hits"},
		{search, "const types = order.filter(ty => counts.has(ty))", "only types with hits, counted without the type filter"},
		{widget, "if (!st.q && !st.type) {", "without input: the types"},
		{widget, "st.rows.push({ type: x.type });", "a type row sets the filter"},
		{widget, "if (row.type) { st.type = row.type;", "choosing a type row sets the filter"},
		{widget, "t('ui.text.search_more', { n: shown.more })", "note on further hits"},
		{widget, "more.hidden = !shown.more;", "note only with further hits"},
		{widget, "t('ui.option.all_types')", "filter 'all types'"},
		{widget, "role: 'combobox'", "input is a combobox"},
		{widget, "'aria-controls': id + '-list'", "combobox names its list"},
		{widget, "role: 'listbox', 'aria-label': t('ui.label.search_results')", "labelled listbox"},
		{widget, "role: 'option'", "hits are options"},
		{widget, "role: 'group', 'aria-labelledby': head", "groups labelled by type"},
		{widget, "input.setAttribute('aria-activedescendant', o.id)", "active option announced"},
		{widget, "role: 'status'", "number of hits announced"},
		{widget, "ev.key === 'ArrowDown'", "arrow down"},
		{widget, "ev.key === 'ArrowUp'", "arrow up"},
		{widget, "ev.key === 'Enter'", "Enter chooses"},
		{widget, "st.rows.length === 1 ? 0 : -1", "Enter takes the only hit"},
		{widget, "ev.key === 'Escape' && (st.q || st.type !== single)", "Escape only with a search"},
		{widget, "ev.stopPropagation();", "Escape does not close the side panel"},
		{widget, "onmousedown: ev => ev.preventDefault()", "a click keeps the focus in the input"},
		{widget, "opts.onPick(row.el)", "the caller gets the element"},
	} {
		if !strings.Contains(c.where, c.part) {
			t.Errorf("%s: %q missing", c.why, c.part)
		}
	}
	for _, bad := range []string{"api(", "fetch(", "postJSON(", "relTypeOK(", "canEdit(", "canRel("} {
		if strings.Contains(block, bad) {
			t.Errorf("the search asks the server or applies a rule of its own: %q", bad)
		}
	}
	css, err := fs.ReadFile(web.Files, "style.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{".search-list {", "overflow-y: auto", ".search-opt.active {", ".search-opt {"} {
		if !strings.Contains(string(css), rule) {
			t.Errorf("style.css: %q missing", rule)
		}
	}
}
