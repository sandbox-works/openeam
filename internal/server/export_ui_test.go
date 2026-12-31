package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestExportAndBackupUI: a static check of web/app.js and web/index.html for
// the export, the backups per tenant and the bulk export; the behaviour was
// checked in Chromium and Firefox.
func TestExportAndBackupUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	html, err := fs.ReadFile(web.Files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{`id="im-export"`, `id="im-export-btn"`, `id="tb-card"`, `id="tb-table"`, `id="ex-all"`, `id="ex-all-result"`} {
		if !strings.Contains(string(html), id) {
			t.Errorf("index.html: %s missing", id)
		}
	}
	if strings.Contains(string(html), `href="/api/export"`) {
		t.Error("the export is a plain link: it would go out without the check value of the tenant")
	}
	// the export: every role with the right; through api() with the check
	// value of the tenant, never from a tab that shows another tenant
	if !strings.Contains(src, "$('#im-export').hidden = !can(R.exp);") || !strings.Contains(src, "exp: 'export'") {
		t.Error("the export card does not follow the right export")
	}
	dl := funcBody(t, src, "async function apiDownload(")
	for _, want := range []string{"await api(path, { raw: true })", "URL.revokeObjectURL"} {
		if !strings.Contains(dl, want) {
			t.Errorf("apiDownload: %q missing", want)
		}
	}
	if !strings.Contains(funcBody(t, src, "async function onExport("), "apiDownload('/api/export')") {
		t.Error("onExport does not use apiDownload")
	}
	// the backup of the own tenant answers without a path
	if !strings.Contains(funcBody(t, src, "async function onBackup("), "r.path ? t('ui.text.backup_done'") {
		t.Error("onBackup shows a path that the multi-tenant mode does not send")
	}
	// tab ‘Tenants’: back up and restore per row, restore only in a dialog
	// with the own password
	row := funcBody(t, src, "function renderTenants(")
	for _, want := range []string{"backupTenant(x, ev.target)", "loadBackups(x.id)"} {
		if !strings.Contains(row, want) {
			t.Errorf("renderTenants: %q missing", want)
		}
	}
	rs := funcBody(t, src, "function restoreTenant(")
	if !strings.Contains(rs, "t('ui.text.confirm_restore'") || !strings.Contains(rs, "$('#rb-dialog').showModal()") || strings.Contains(rs, "/api/tenants/restore") {
		t.Error("restoreTenant must open the dialog with the question and send nothing")
	}
	if on := funcBody(t, src, "async function onRestore("); !strings.Contains(on, "postJSON('/api/tenants/restore', { tenant: x.id, name: b.name, adminPassword: $('#rb-pw').value })") {
		t.Error("onRestore does not send the own password")
	}
	// the bulk export stays on the server
	ea := funcBody(t, src, "async function exportAll(")
	if !strings.Contains(ea, "postJSON('/api/tenants/export-all'") || strings.Contains(ea, "apiDownload") || strings.Contains(ea, "createObjectURL") {
		t.Error("exportAll must only start the bulk export on the server")
	}
	if strings.Contains(ea, ": null") {
		t.Error("exportAll hands null to replaceChildren, which writes it as text")
	}
}
