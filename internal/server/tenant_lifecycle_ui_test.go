package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestTenantLifecycleUI: static check of the UI for the rest of the
// administration of tenants. The tab tenants has four pages, one at a time; a
// reset asks for the own password and offers empty or a template, the answer
// names the backup and the delivery keys that stay; templates are made only
// from tenants the administrator of the program is administrator of; the
// system log is a tab of its own, also without a chosen tenant, and shares the
// code of the audit log; the tables of the administration stack on narrow
// screens and the header scrolls with the page there. The behaviour was
// checked in the browser.
func TestTenantLifecycleUI(t *testing.T) {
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
		{"showTenantSub", funcBody(t, js, "function showTenantSub("), []string{"TENANT_SUBS.includes(sub)", "dataset.sub = TN.sub", "aria-selected", "loadTemplates()"}},
		{"showView", funcBody(t, js, "function showView("), []string{"showTenantSub(TN.sub)", "#view-sysaudit", "loadLog(SA, 1)"}},
		{"renderTenants", funcBody(t, js, "function renderTenants("), []string{"openTenantReset(x)", "button('ui.button.tenant_reset', 'ui.label.tenant_reset_of'", "stacked(h('table'"}},
		{"openTenantReset", funcBody(t, js, "function openTenantReset("), []string{"#tr-template", "ui.option.tenant_empty", "TN.page.templates", "#tr-pw').value = ''", "showModal()"}},
		{"onTenantReset", funcBody(t, js, "async function onTenantReset("), []string{"/api/tenants/reset", "adminPassword: $('#tr-pw').value", "r.backup.name", "r.deliveryKeys", "ui.text.tenant_reset_keys_left", "err.field === 'adminPassword'"}},
		{"renderTemplates", funcBody(t, js, "function renderTemplates("), []string{"c.role === 'admin'", "#tp-none", "deleteTemplate(x)", "stacked(h('table'"}},
		{"makeTemplate", funcBody(t, js, "async function makeTemplate("), []string{"/api/tenants/templates'", "tenant: Number($('#tp-tenant').value)"}},
		{"deleteTemplate", funcBody(t, js, "async function deleteTemplate("), []string{"confirm(", "/api/tenants/templates/delete"}},
		{"loadLog", funcBody(t, js, "async function loadLog("), []string{"L.url + '?' + q", "renderAuditLog(L,"}},
		{"applyRights", funcBody(t, js, "function applyRights("), []string{`[data-view="sysaudit"]').hidden = !isSystemAdmin()`}},
		{"BACKUP_KINDS", js, []string{"'before_reset'", "const SA = { page: 1, pre: '#sa-', url: '/api/system/audit' }"}},
		{"index.html", html, []string{`data-view="sysaudit"`, `id="view-sysaudit"`, `data-sub="list"`, `data-sub="bulk"`, `data-sub="templates"`, `data-sub="export"`,
			`id="tr-dialog"`, `id="tr-pw"`, `autocomplete="current-password"`, `data-t="ui.text.tenant_reset_keys"`, `id="tp-tenant"`, `id="sa-action"`}},
		{"style.css", css, []string{`:not([data-view="sysaudit"])`, `#view-tenants:not([data-sub="templates"]) [data-subview="templates"]`,
			"table.stack thead { display: none; }", "header.top { position: static; }"}},
	}
	for _, c := range checks {
		for _, w := range c.want {
			if !strings.Contains(c.body, w) {
				t.Errorf("%s: %q missing", c.where, w)
			}
		}
	}
	// every card of the tab tenants belongs to exactly one page
	sec := html[strings.Index(html, `<section id="view-tenants"`):]
	sec = sec[:strings.Index(sec, "</section>")]
	if n, m := strings.Count(sec, `class="card"`), strings.Count(sec, `data-subview="`); n != m || n < 4 {
		t.Errorf("tab tenants: %d cards, %d with a page", n, m)
	}
}
