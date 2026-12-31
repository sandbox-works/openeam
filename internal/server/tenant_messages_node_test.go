package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// messagesHarness runs the real code of the tab tenants from web/app.js in
// Node with a minimal page: an element per selector, texts as their keys
// with the values behind them, answers of the server from a table.
const messagesHarness = `
const vm = require('vm'), fs = require('fs');
const src = fs.readFileSync(process.argv[2], 'utf8');
const cut = (a, b) => {
  const i = src.indexOf(a), j = src.indexOf(b, i);
  if (i < 0 || j < 0) { console.log(JSON.stringify({ error: 'not found: ' + a })); process.exit(0); }
  return src.slice(i, j);
};
const els = {};
const el = () => ({ hidden: false, value: '', textContent: '', className: '', dataset: {}, disabled: false, children: [],
  files: [], classList: { add() {}, remove() {}, toggle() {} }, focus() {}, select() {}, close() {}, showModal() {}, scrollIntoView() {},
  setAttribute() {}, querySelectorAll: () => [], append(...k) { this.children.push(...k); }, replaceChildren(...k) { this.children = k; } });
const $ = s => els[s] || (els[s] = el());
const sent = [], bodies = {}, answers = {};
const reply = path => {
  const a = answers[path.split('?')[0]];
  if (a && a.error) { const e = new Error(a.error); e.field = a.field || ''; return Promise.reject(e); }
  return Promise.resolve(a || {});
};
const ctx = { $, console, document: { querySelectorAll: () => [] }, localStorage: { getItem: () => null, setItem() {} },
  ME: { multiTenant: true, tenants: [{ id: 1, name: 'A', role: 'admin' }] }, R: {}, can: () => true, confirm: s => { ctx.asked = s; return true; },
  TENANT: 0, STALE: false, loadUsers() {}, t: (k, p) => k + (p ? ' ' + JSON.stringify(p) : ''), fmtNum: String, fmtDate: String, fmtDateTime: String,
  h: (tag, attrs, ...kids) => ({ tag, attrs: attrs || {}, kids: kids.flat(), querySelectorAll: () => [] }),
  api: (path) => { sent.push(path); return reply(path); }, postJSON: (path, body) => { sent.push(path); bodies[path] = body; return reply('POST ' + path); } };
vm.createContext(ctx);
vm.runInContext(cut('function setMsg(', 'function currentSheet(') + cut('const TN = {', '// A CSV file as text') +
  cut('const SYSTEM_VIEWS', 'function showView(') +
  '\nObject.assign(globalThis, { TENANT_MSGS, TN });', ctx);
const shown = () => Object.fromEntries(ctx.TENANT_MSGS.map(id => [id, $(id).textContent]).filter(x => x[1]));
const texts = node => node == null ? '' : typeof node !== 'object' ? String(node) : Array.isArray(node) ? node.map(texts).join('|') :
  [(node.attrs || {}).text || '', ...((node.kids || []).map(texts)), ...((node.children || []).map(texts))].filter(Boolean).join('|');
(async () => {
  const out = {};
  const A = { id: 1, name: 'Alpha', members: 0 };
  answers['/api/tenants'] = { tenants: [A], templates: ['start-vorlage.db'] };
  await ctx.loadTenants();
  out.choice = texts($('#tn-template'));
  ctx.openTenantReset(A);
  out.resetChoice = texts($('#tr-template'));

  // a name taken twice, then the template is deleted: the error goes (A2)
  answers['POST /api/tenants/templates'] = { error: 'taken', field: 'name' };
  await ctx.makeTemplate();
  out.taken = shown();
  answers['/api/tenants/templates'] = { templates: [{ name: 'start-vorlage.db', size: 1, at: '' }] };
  await ctx.deleteTemplate({ name: 'start-vorlage.db' });
  out.deleted = shown();
  out.asked = ctx.asked;
  out.list = texts($('#tp-table'));
  answers['POST /api/tenants/templates'] = { name: 'neu.db' };
  await ctx.makeTemplate();
  out.made = shown();

  // reset, then restore: "is empty now" goes (A3)
  answers['POST /api/tenants/reset'] = { template: '', backup: { name: 'b.db' }, deliveryKeys: 0 };
  ctx.openTenantReset(A);
  await ctx.onTenantReset({ preventDefault() {} });
  out.reset = shown();
  answers['POST /api/tenants/restore'] = { error: 'falsch', field: 'adminPassword' };
  ctx.restoreTenant(A, { name: 'b.db', at: '' });
  $('#rb-pw').value = 'geheim';
  await ctx.onRestore({ preventDefault() {} });
  out.restoreFailed = [$('#rb-msg').textContent, shown()];
  answers['POST /api/tenants/restore'] = { restored: 'b.db', replaced: 'c.db' };
  ctx.restoreTenant(A, { name: 'b.db', at: '' });
  $('#rb-pw').value = 'geheim';
  await ctx.onRestore({ preventDefault() {} });
  out.restored = shown();
  out.restoreBody = bodies['/api/tenants/restore'];
  out.restoreCleared = $('#rb-pw').value;

  // every message goes with a change of the page
  for (const id of ctx.TENANT_MSGS) ctx.setMsg(id, 'old', 'ok');
  $('#ex-all-result').replaceChildren('old');
  ctx.showTenantSub('export');
  out.switched = shown();
  out.exportLeft = $('#ex-all-result').children.length;

  // change of the tab (A5)
  const asks = (tenant, stale) => { ctx.TENANT = tenant; ctx.STALE = stale; const n = sent.length; ctx.checkTenant(); return sent.slice(n); };
  out.check = asks('1.0', false);
  out.checkNone = [...asks(0, false), ...asks('1.0', true)];

  // archive, reactivate, delete: rows by status, one dialog
  const B = { id: 2, name: 'Beta', members: 1, status: 'archived', archivedAt: '2026-12-20' };
  answers['/api/tenants'] = { tenants: [B, { ...A, status: 'active' }], templates: [] };
  await ctx.loadTenants();
  const rows = $('#tn-table').children[0].kids[1].kids;
  out.rows = rows.map(r => r.attrs.class + ':' + r.kids[5].kids.map(b => b.attrs.text).join(','));
  out.archivedName = rows[1].kids[1].kids[0].attrs.readonly;
  ctx.openTenantStep('delete', B);
  out.deleteDialog = [$('#ta-title').textContent, $('#ta-name-wrap').hidden, $('#ta-points').children.length];
  $('#ta-name').value = 'Beta'; $('#ta-pw').value = 'geheim';
  answers['POST /api/tenants/delete'] = { tenant: 2, backup: '000002-beta-2026.db' };
  await ctx.onTenantStep({ preventDefault() {} });
  out.deleteBody = bodies['/api/tenants/delete'];
  out.deleteDone = shown();
  out.deleteCleared = [$('#ta-pw').value, $('#ta-name').value];
  // the check before archiving: a hint, not for other steps, not after
  // the dialog moved on to another tenant
  const tick = () => new Promise(r => setImmediate(r));
  const box = () => [$('#ta-check').hidden, $('#ta-check').textContent, $('#ta-check').className];
  const checks = () => sent.filter(p => p.startsWith('/api/tenants/archive-check')).length;
  out.checkAsked = [checks()];
  answers['/api/tenants/archive-check'] = { tenant: 1, state: 'changed_since', export: 'openeam-export-x.zip', exportAt: 'T1', lastChange: 'T2' };
  ctx.openTenantStep('archive', A);
  out.checkHiddenFirst = $('#ta-check').hidden;
  await tick();
  out.checkStale = box();
  out.checkAsked.push(checks());
  answers['/api/tenants/archive-check'] = { tenant: 1, state: 'current', export: 'openeam-export-y.zip', exportAt: 'T3' };
  ctx.openTenantStep('archive', A);
  await tick();
  out.checkCurrent = box();
  ctx.openTenantStep('archive', A);
  ctx.openTenantStep('reactivate', B); // before the answer came
  await tick();
  out.checkMovedOn = box();
  answers['/api/tenants/archive-check'] = { error: 'kaputt' };
  ctx.openTenantStep('archive', A);
  await tick();
  out.checkFailed = box();
  answers['/api/tenants/archive-check'] = { tenant: 1, state: 'no_export' };
  ctx.openTenantStep('archive', A);
  await tick();
  out.archiveDialog = [$('#ta-name-wrap').hidden, $('#ta-points').children.length];
  answers['POST /api/tenants/archive'] = { error: 'falsch', field: 'adminPassword' };
  await ctx.onTenantStep({ preventDefault() {} });
  out.archiveFailed = [$('#ta-msg').textContent, shown()];
  out.archiveBody = bodies['/api/tenants/archive'];

  // an archived tenant: memberships "resting", a locked account stays
  // "locked"; backups with the note on restoring
  const members = [{ username: 'u', displayName: 'U', role: 'architect', active: true }, { username: 'v', displayName: 'V', role: 'reader', active: false }];
  const status = () => $('#tm-table').children[0].kids[1].kids.map(r => r.kids[3].attrs.text);
  ctx.TN.membersReadOnly = true; ctx.renderMembers(members); out.membersArchived = status();
  ctx.TN.membersReadOnly = false; ctx.renderMembers(members); out.membersActive = status();
  ctx.renderBackups(B, []); out.backupsNote = [$('#tb-archived').hidden];
  ctx.renderBackups({ ...A, status: 'active' }, []); out.backupsNote.push($('#tb-archived').hidden);
  console.log(JSON.stringify(out));
})().catch(e => console.log(JSON.stringify({ error: String(e && e.stack) })));
`

// TestTenantMessages runs the code of the tab tenants: a message of an action
// stays until the next action or a change of the page and no longer,
// templates are shown without .db, and a change of the tab asks the server
// whether the tenant is still the one shown. Skipped without Node.
func TestTenantMessages(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: install node to run this test")
	}
	script := filepath.Join(t.TempDir(), "harness.js")
	if err := os.WriteFile(script, []byte(messagesHarness), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := exec.Command(node, script, testkit.Path(t, "web", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, b)
	}
	var out struct {
		Error                                           string
		Choice, ResetChoice, Asked, List                string
		Taken, Deleted, Made, Reset, Restored, Switched map[string]string
		ExportLeft                                      int
		Check, CheckNone                                []string
		Rows                                            []string
		ArchivedName                                    bool
		DeleteDialog, ArchiveDialog, DeleteCleared      []any
		DeleteBody, ArchiveBody                         map[string]any
		DeleteDone                                      map[string]string
		ArchiveFailed, RestoreFailed, BackupsNote       []any
		RestoreBody                                     map[string]any
		RestoreCleared                                  string
		MembersArchived, MembersActive                  []string
		CheckAsked                                      []int
		CheckHiddenFirst                                bool
		CheckStale, CheckCurrent, CheckMovedOn          []any
		CheckFailed                                     []any
	}
	if err := json.Unmarshal(b, &out); err != nil || out.Error != "" {
		t.Fatalf("harness: %v %s\n%s", err, out.Error, b)
	}
	only := func(what string, got map[string]string, id, text string) {
		t.Helper()
		if len(got) != 1 || !strings.HasPrefix(got[id], text) {
			t.Errorf("%s: messages %v, want only %s %q", what, got, id, text)
		}
	}
	only("name taken", out.Taken, "#tp-make-msg", "taken")
	only("template deleted", out.Deleted, "#tp-msg", "ui.text.template_deleted")
	only("template made", out.Made, "#tp-make-msg", "ui.text.template_made")
	only("tenant reset", out.Reset, "#tn-msg", "ui.text.tenant_reset_done")
	if len(out.Rows) != 2 || out.Rows[0] != ":ui.button.members,ui.button.tenant_backup,ui.button.tenant_restore,ui.button.tenant_reset,ui.button.tenant_archive" ||
		out.Rows[1] != "archived:ui.button.members,ui.button.tenant_backup,ui.button.tenant_backups,ui.button.tenant_reactivate,ui.button.tenant_delete" || !out.ArchivedName {
		t.Errorf("rows (archived last, own buttons): %v, name read-only %v", out.Rows, out.ArchivedName)
	}
	if fmt.Sprint(out.DeleteDialog) != `[ui.heading.tenant_delete_of {"name":"Beta"} false 4]` || fmt.Sprint(out.ArchiveDialog) != "[true 5]" {
		t.Errorf("dialogs: %v %v", out.DeleteDialog, out.ArchiveDialog)
	}
	if fmt.Sprint(out.CheckAsked) != "[0 1]" || !out.CheckHiddenFirst ||
		fmt.Sprint(out.CheckStale) != `[false ui.text.archive_check_stale {"file":"openeam-export-x.zip","time":"T1","changed":"T2","date":""} notice-warn]` ||
		fmt.Sprint(out.CheckCurrent) != `[false ui.text.archive_check_current {"file":"openeam-export-y.zip","time":"T3","changed":"","date":""} notice-ok]` ||
		fmt.Sprint(out.CheckMovedOn[:2]) != "[true ]" ||
		fmt.Sprint(out.CheckFailed) != `[false ui.text.archive_check_failed {"error":"kaputt"} notice-warn]` {
		t.Errorf("check before archiving: asked %v, hidden first %v\n stale %v\n current %v\n moved on %v\n failed %v",
			out.CheckAsked, out.CheckHiddenFirst, out.CheckStale, out.CheckCurrent, out.CheckMovedOn, out.CheckFailed)
	}
	if out.DeleteBody["name"] != "Beta" || out.DeleteBody["adminPassword"] != "geheim" || out.DeleteBody["tenant"] != float64(2) {
		t.Errorf("delete sent %v", out.DeleteBody)
	}
	if _, has := out.ArchiveBody["name"]; has || out.ArchiveBody["tenant"] != float64(1) {
		t.Errorf("archive sent %v", out.ArchiveBody)
	}
	only("tenant deleted", out.DeleteDone, "#tn-msg", "ui.text.tenant_deleted_done")
	if !strings.Contains(out.DeleteDone["#tn-msg"], "000002-beta-2026.db") || fmt.Sprint(out.DeleteCleared) != "[ ]" {
		t.Errorf("after deleting: %v, fields %v", out.DeleteDone, out.DeleteCleared)
	}
	if fmt.Sprint(out.ArchiveFailed) != "[falsch map[]]" {
		t.Errorf("failed archiving (message only in the dialog): %v", out.ArchiveFailed)
	}
	only("backup restored", out.Restored, "#tb-msg", "ui.text.restore_done")
	if out.RestoreBody["adminPassword"] != "geheim" || out.RestoreBody["name"] != "b.db" || out.RestoreCleared != "" {
		t.Errorf("restore sent %v, password field after it %q", out.RestoreBody, out.RestoreCleared)
	}
	if fmt.Sprint(out.RestoreFailed) != "[falsch map[]]" {
		t.Errorf("failed restore (message only in the dialog): %v", out.RestoreFailed)
	}
	if fmt.Sprint(out.MembersArchived) != "[ui.text.membership_resting ui.text.locked]" || fmt.Sprint(out.MembersActive) != "[ui.text.active ui.text.locked]" {
		t.Errorf("status of members: archived %v, active %v", out.MembersArchived, out.MembersActive)
	}
	if fmt.Sprint(out.BackupsNote) != "[false true]" {
		t.Errorf("note on restoring (hidden?) archived, active: %v", out.BackupsNote)
	}
	if len(out.Switched) != 0 || out.ExportLeft != 0 {
		t.Errorf("after a change of the page: %v, %d lines of the bulk export", out.Switched, out.ExportLeft)
	}
	for what, s := range map[string]string{"choice": out.Choice, "choice of the reset": out.ResetChoice, "question": out.Asked,
		"list": out.List, "deleted": out.Deleted["#tp-msg"]} {
		if !strings.Contains(s, "start-vorlage") || strings.Contains(s, ".db") {
			t.Errorf("%s: %q, want the template without .db", what, s)
		}
	}
	if strings.Contains(out.Made["#tp-make-msg"], ".db") {
		t.Errorf("template made: %q", out.Made["#tp-make-msg"])
	}
	if len(out.Check) != 1 || out.Check[0] != "/api/v1/whoami" || len(out.CheckNone) != 0 {
		t.Errorf("change of the tab: asked %v; without a tenant or stale %v", out.Check, out.CheckNone)
	}
	js, err := os.ReadFile(testkit.Path(t, "web", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(funcBody(t, string(js), "function showView("), "if (!SYSTEM_VIEWS.includes(v)) checkTenant();") {
		t.Error("showView() does not ask whether the tenant is still the one shown")
	}
}

// TestRefusalsInAccountLanguage: the answers withAuth gives before the
// endpoint (tenant replaced, choose a tenant, no right) are in the language of
// the account, not of the browser ("gap analysis failed" with an English text
// in a German page).
func TestRefusalsInAccountLanguage(t *testing.T) {
	m := newMulti(t)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	ada, _ := m.login(t, "ada", 1)
	for _, c := range []struct{ account, browser, replaced, right string }{
		{"de", "en-GB", "wiederhergestellt oder zurückgesetzt", "nur für"},
		{"en", "de-DE", "restored or reset", "only"},
	} {
		if rec := call(ada, "POST", "/api/auth/language", `{"language":"`+c.account+`"}`, nil); rec.Code != 200 {
			t.Fatalf("language: %d %s", rec.Code, rec.Body.String())
		}
		ask := func(path, check string) (int, string) {
			rec := call(ada, "GET", path, "", func(r *http.Request) {
				r.Header.Set("Accept-Language", c.browser)
				r.Header.Set(TenantHeader, check)
			})
			return rec.Code, rec.Body.String()
		}
		if code, body := ask("/api/gaps?lead=18&date=2026-12-20", "1.7"); code != 409 || !strings.Contains(body, c.replaced) {
			t.Errorf("account %s, browser %s: %d %s", c.account, c.browser, code, body)
		}
		if code, body := ask("/api/tenants", "1.0"); code != 403 || !strings.Contains(strings.ToLower(body), c.right) {
			t.Errorf("account %s, browser %s, no right: %d %s", c.account, c.browser, code, body)
		}
		if code, _ := ask("/api/v1/whoami", "1.7"); code != 409 {
			t.Errorf("whoami with an old check value: %d, want 409", code)
		}
	}
}
