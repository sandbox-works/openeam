package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestTenantUI: static check of the multi-tenant part of the UI. Every request
// carries the check value of the shown tenant; 409 shows the notice to reload;
// without a tenant the choice appears; a choice reloads the whole page;
// account management without tenant shows only the tab Accounts; the key form
// sends the tenant. The behaviour was checked in the browser.
func TestTenantUI(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(web.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js, html, css := read("app.js"), read("index.html"), read("style.css")
	checks := []struct {
		where, body string
		want        []string
	}{
		{"api", funcBody(t, js, "async function api("), []string{"if (TENANT && !STALE)", "'" + TenantHeader + "': String(TENANT)", "if (STALE && !free)", "tenantChangedIn(", "tenantMissingIn(", "markStale(staleKindOf(r.status, j))", "refreshTenantChoice()"}},
		{"tenantChangedIn", js, []string{"j.tenantChanged || j.code === 'tenant_changed'", "j.tenantReplaced || j.code === 'tenant_replaced'", "j.tenantArchived || j.code === 'tenant_archived'", "j.chooseTenant || j.code === 'tenant_missing'"}},
		{"markStale", funcBody(t, js, "function markStale("), []string{"#tenant-stale", "stale-mode", ".inert = true", "STALE_TEXTS[kind]", "#tenant-stale-text"}},
		{"STALE_TEXTS", js, []string{"replaced: 'ui.text.tenant_replaced'", "archived: 'ui.text.tenant_archived'"}},
		{"renderTokens", funcBody(t, js, "function renderTokens("), []string{"filter(x => x.keys)", "ui.option.choose_tenant", ": '';"}},
		{"afterLogin", funcBody(t, js, "async function afterLogin("), []string{"TENANT = st.tenant ? checkValueOf(st.tenant) : 0", "st.multiTenant && !st.tenant", "showTenantChoice()"}},
		{"chooseTenant", funcBody(t, js, "async function chooseTenant("), []string{"/api/auth/tenant", "location.reload()"}},
		{"showTenantChoice", funcBody(t, js, "function showTenantChoice("), []string{"const list = ME.tenants || []", "list.map(", "ui.text.no_membership", "#tenant-accounts", "can(R.users)", "ME.lastTenant"}},
		{"showAuth", funcBody(t, js, "function showAuth("), []string{"TENANT = 0", "#auth-tenant"}},
		{"onCreateToken", funcBody(t, js, "async function onCreateToken("), []string{"tenant: Number($('#sk-tenant').value)"}},
		{"setSourcePriority", funcBody(t, js, "async function setSourcePriority("), []string{"tenant: tenant || 0"}},
		{"applyRights", funcBody(t, js, "function applyRights("), []string{"#me-tenant", "#me-switch", "ME.multiTenant"}},
		{"index.html", html, []string{`id="auth-tenant"`, `id="tenant-list"`, `id="tenant-stale"`, `id="me-switch"`, `id="sk-tenant"`, `id="tenant-logout"`}},
		{"style.css", css, []string{".system-mode header.top nav button:not([data-view=\"users\"])", ".stale-banner", ".stale-mode main"}},
	}
	for _, c := range checks {
		for _, w := range c.want {
			if !strings.Contains(c.body, w) {
				t.Errorf("%s: %q missing", c.where, w)
			}
		}
	}
}

// TestAllRequestsThroughAPI: every request of the UI goes through api(),
// which sends the check value of the tenant and handles 409 and 403: in
// web/app.js exactly one fetch( and it is in api(), no other way to the
// server; every link or form to /api/ in web/index.html is listed here
// with the reason why it may go without the check value.
func TestAllRequestsThroughAPI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	if n := strings.Count(js, "fetch("); n != 1 {
		t.Errorf("web/app.js has %d fetch(, want exactly 1 (in api())", n)
	}
	if !strings.Contains(funcBody(t, js, "async function api("), "fetch(") {
		t.Error("the one fetch( is not in api()")
	}
	for _, other := range []string{"XMLHttpRequest", "sendBeacon", "EventSource", "WebSocket", "import(", ".submit()"} {
		if strings.Contains(js, other) {
			t.Errorf("web/app.js uses %s: requests must go through api()", other)
		}
	}
	// links and forms to /api/ that go without the check value, with reason
	allowed := map[string]string{
		"/api/templates?level=simple":   "import template: built from the model and the language, reads no data of a tenant",
		"/api/templates?level=standard": "import template: built from the model and the language, reads no data of a tenant",
	}
	h, err := fs.ReadFile(web.Files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:href|action|src)="(/api/[^"]*)"`).FindAllStringSubmatch(string(h), -1) {
		found[m[1]] = true
		if _, ok := allowed[m[1]]; !ok {
			t.Errorf("web/index.html links to %s without the check value: go through api() or list it here with a reason", m[1])
		}
	}
	for p := range allowed {
		if !found[p] {
			t.Errorf("allowed link %s no longer in web/index.html: remove it from the list", p)
		}
	}
	if regexp.MustCompile("(?:href|action|src)\\s*[:=]\\s*['\"`]/api/").MatchString(js) {
		t.Error("web/app.js builds a link or form to /api/ that goes around api()")
	}
}
