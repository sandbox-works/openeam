package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestTenantsUI: the tab Tenants exists hidden and is shown only to the
// administrator of the program in multi-tenant mode, also in system mode; the
// start passwords of a bulk creation go only into the page and, on request,
// into a file built in the browser, never into the storage of the browser; a
// run sends the check value of the preview. A static check of web/; the
// behaviour was checked in Chromium and Firefox.
func TestTenantsUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html, css := read("app.js"), read("index.html"), read("style.css")
	if !strings.Contains(html, `<button type="button" data-view="tenants" hidden data-t="ui.tab.tenants"></button>`) ||
		!strings.Contains(html, `<section id="view-tenants" hidden>`) {
		t.Error("index.html: tab or view of the tenants missing or not hidden")
	}
	if !strings.Contains(css, `.system-mode header.top nav button:not([data-view="users"]):not([data-view="tenants"])`) {
		t.Error("style.css: system mode hides the tab Tenants")
	}
	if body := funcBody(t, js, "function isSystemAdmin("); !strings.Contains(body, "ME.multiTenant && can(R.users)") {
		t.Errorf("isSystemAdmin: %s", body)
	}
	if body := funcBody(t, js, "function applyRights("); !strings.Contains(body, `$('.top nav [data-view="tenants"]').hidden = !isSystemAdmin();`) {
		t.Error("applyRights does not show the tab Tenants by isSystemAdmin")
	}
	if body := funcBody(t, js, "function showView("); !strings.Contains(body, "if (v === 'tenants') { showTenantSub(TN.sub); loadTenants(); }") {
		t.Error("showView does not load the tenants")
	}
	run := funcBody(t, js, "async function bulkRun(")
	for _, must := range []string{"check: TN.bulk.check", "adminPassword: $('#bk-pw').value", "$('#bk-pw').value = '';", "showBulkPasswords(r.passwords)"} {
		if !strings.Contains(run, must) {
			t.Errorf("bulkRun: %q missing", must)
		}
	}
	file := funcBody(t, js, "function savePasswordFile(")
	if !strings.Contains(file, "new Blob(") || !strings.Contains(file, "URL.revokeObjectURL(url)") {
		t.Error("savePasswordFile does not build the file in the browser")
	}
	for _, name := range []string{"function showBulkPasswords(", "function savePasswordFile(", "async function bulkRun("} {
		body := funcBody(t, js, name)
		for _, never := range []string{"localStorage", "sessionStorage", "indexedDB", "fetch(", "postJSON('/api/", "console."} {
			if strings.Contains(body, never) && !(name == "async function bulkRun(" && never == "postJSON('/api/") {
				t.Errorf("%s uses %s", name, never)
			}
		}
	}
}

// cssRule returns the declarations of the rule with exactly this selector
// in css (the first one), by property.
func cssRule(t *testing.T, css, selector string) map[string]string {
	t.Helper()
	_, rest, ok := strings.Cut(css, "\n"+selector+" {")
	if !ok {
		t.Fatalf("style.css: no rule %s", selector)
	}
	body, _, _ := strings.Cut(rest, "}")
	out := map[string]string{}
	for _, d := range strings.Split(body, ";") {
		if k, v, ok := strings.Cut(d, ":"); ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// TestNoticeBoxes: good news (.notice-ok, the check before archiving) and a
// warning (.notice-warn) stand in the same box; only the colour of the edge
// differs, and it comes from a variable that has a value for light and for
// dark. Neither sets a text colour, so the text stays as readable as any.
func TestNoticeBoxes(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	good, warn := cssRule(t, css, ".notice-ok"), cssRule(t, css, ".notice-warn")
	if good["border-left"] != "3px solid var(--ok)" || warn["border-left"] != "3px solid var(--warn)" {
		t.Errorf("edges: %q and %q", good["border-left"], warn["border-left"])
	}
	for _, p := range []string{"margin", "padding", "background", "border-radius"} {
		if good[p] == "" || good[p] != warn[p] {
			t.Errorf("%s: %q for good news, %q for a warning", p, good[p], warn[p])
		}
	}
	if good["color"] != "" || warn["color"] != "" {
		t.Errorf("own text colour: %q and %q", good["color"], warn["color"])
	}
	light, dark, ok := strings.Cut(css, "@media (prefers-color-scheme: dark)")
	if !ok || !strings.Contains(light, "--ok: #") || !strings.Contains(dark, "--ok: #") {
		t.Error("style.css: --ok without a value for light or for dark")
	}
}
