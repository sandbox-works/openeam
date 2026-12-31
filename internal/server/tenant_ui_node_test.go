package server

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// checkValueHarness runs the real code of api() and postJSON() from
// web/app.js (cut out between "const STALE_FREE" and the end of postJSON)
// in Node with a fake fetch and a minimal page, and prints what went out.
const checkValueHarness = `
const vm = require('vm'), fs = require('fs');
const src = fs.readFileSync(process.argv[2], 'utf8');
const from = src.indexOf('const STALE_FREE');
const pj = src.indexOf('const postJSON');
const to = src.indexOf('});', pj) + 3;
if (from < 0 || pj < 0 || to < 3) { console.log(JSON.stringify({ error: 'api() not found in app.js' })); process.exit(0); }
const sent = [];
let reply = { status: 200, body: {} };
const el = () => ({ hidden: true, inert: false, focus() {}, close() {}, textContent: '', dataset: {} });
const ctx = {
  TENANT: 0, STALE: false, ME: { user: {} }, console,
  t: k => k, $: () => el(), showAuth() {}, openPasswordDialog() {}, refreshTenantChoice() {},
  document: { querySelectorAll: () => [], body: { classList: { add() {} } } },
  fetch: async (path, opts) => {
    sent.push({ path, headers: Object.assign({}, (opts || {}).headers) });
    const r = reply; reply = { status: 200, body: {} };
    return { status: r.status, ok: r.status < 400, statusText: '', json: async () => r.body };
  },
};
vm.createContext(ctx);
vm.runInContext(src.slice(from, to) + '\nglobalThis.__api = api; globalThis.__postJSON = postJSON; globalThis.STALE_TEXT_NOW = () => STALE_TEXT;', ctx);
(async () => {
  const out = {};
  const step = async (name, fn) => {
    const n = sent.length;
    let err = null;
    try { await fn(); } catch (e) { err = { status: e.status, message: e.message }; }
    out[name] = { sent: sent.slice(n), err };
  };
  ctx.TENANT = 2;
  await step('get', () => ctx.__api('/api/state'));
  await step('post', () => ctx.__postJSON('/api/manual/attr', { key: 'A-1' }));
  await step('own_headers', () => ctx.__api('/api/v1/plans', { headers: { Accept: 'application/json' } }));
  await step('upload', () => ctx.__api('/api/import/upload', { method: 'POST', body: 'form' }));
  ctx.TENANT = 0;
  await step('no_tenant', () => ctx.__api('/api/auth/status'));
  ctx.TENANT = 2;
  reply = { status: 409, body: { tenantChanged: true } };
  await step('switched', () => ctx.__api('/api/state'));
  await step('stale_blocked', () => ctx.__api('/api/state'));
  await step('stale_free', () => ctx.__api('/api/auth/status'));
  ctx.STALE = false; ctx.TENANT = '2.0';
  await step('gen_sent', () => ctx.__api('/api/state'));
  reply = { status: 409, body: { tenantReplaced: true, error: 'x' } };
  await step('replaced', () => ctx.__api('/api/state'));
  await step('replaced_blocked', () => ctx.__api('/api/manual/attr', { method: 'POST' }));
  out.replaced_text = ctx.STALE_TEXT_NOW();
  for (const [name, body] of [['archived', { tenantArchived: true, error: 'x' }], ['archived_v1', { code: 'tenant_archived', detail: 'x' }]]) {
    ctx.STALE = false;
    reply = { status: 409, body };
    await step(name, () => ctx.__api('/api/v1/whoami'));
    await step(name + '_blocked', () => ctx.__api('/api/state'));
    out[name + '_text'] = ctx.STALE_TEXT_NOW();
  }
  ctx.STALE = false;
  reply = { status: 409, body: { code: 'tenant_replaced', detail: 'x' } };
  await step('replaced_v1', () => ctx.__api('/api/v1/plans'));
  await step('replaced_v1_blocked', () => ctx.__api('/api/v1/elements'));
  console.log(JSON.stringify(out));
})();
`

// TestCheckValueSentByAPI: the UI sends the check value X-OpenEAM-Tenant with
// every request while a tenant is shown, also with own headers (postJSON, JSON
// for /api/v1, uploads); without a tenant it sends none; after a 409 it sends
// nothing more except the ways without a tenant, and those without the check
// value. It runs the code of web/app.js itself, not a text search; it needs
// Node and is skipped without it (no new dependency in the repository).
func TestCheckValueSentByAPI(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: the check value of the UI is only checked statically (TestTenantUI); install node to run this test")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "harness.js")
	if err := os.WriteFile(script, []byte(checkValueHarness), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := exec.Command(node, script, testkit.Path(t, "web", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, b)
	}
	type sent struct {
		Path    string
		Headers map[string]string
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("output of the harness: %v\n%s", err, b)
	}
	var replacedText string
	json.Unmarshal(raw["replaced_text"], &replacedText)
	delete(raw, "replaced_text")
	// an archived tenant, both forms: its own text, nothing more goes out
	for _, name := range []string{"archived", "archived_v1"} {
		var text string
		json.Unmarshal(raw[name+"_text"], &text)
		delete(raw, name+"_text")
		if text != "ui.text.tenant_archived" {
			t.Errorf("%s: text %q", name, text)
		}
	}
	b, _ = json.Marshal(raw)
	var out map[string]struct {
		Sent []sent
		Err  *struct {
			Status  int
			Message string
		}
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("output of the harness: %v\n%s", err, b)
	}
	if len(out) == 0 {
		t.Fatalf("harness: %s", b)
	}
	for _, name := range []string{"get", "post", "own_headers", "upload", "switched"} {
		s := out[name].Sent
		if len(s) != 1 || s[0].Headers[TenantHeader] != "2" {
			t.Errorf("%s: sent %+v, want one request with %s: 2", name, s, TenantHeader)
		}
	}
	if h := out["post"].Sent; len(h) == 1 && !strings.HasPrefix(h[0].Headers["Content-Type"], "application/json") {
		t.Errorf("postJSON lost its Content-Type: %+v", h)
	}
	if h := out["own_headers"].Sent; len(h) == 1 && h[0].Headers["Accept"] != "application/json" {
		t.Errorf("own header lost: %+v", h)
	}
	if s := out["no_tenant"].Sent; len(s) != 1 || s[0].Headers[TenantHeader] != "" {
		t.Errorf("without a tenant: %+v, want no check value", s)
	}
	if e := out["switched"].Err; e == nil || e.Status != 409 {
		t.Errorf("409 not passed on: %+v", e)
	}
	if s, e := out["stale_blocked"].Sent, out["stale_blocked"].Err; len(s) != 0 || e == nil || e.Status != 409 {
		t.Errorf("after the switch a request went out: %+v %+v", s, e)
	}
	if s := out["stale_free"].Sent; len(s) != 1 || s[0].Headers[TenantHeader] != "" {
		t.Errorf("way without a tenant after the switch: %+v, want one request without check value", s)
	}
	// The check value carries the generation; after "restored or reset" (both
	// forms) the page is stale with its own text and sends nothing more
	if s := out["gen_sent"].Sent; len(s) != 1 || s[0].Headers[TenantHeader] != "2.0" {
		t.Errorf("check value with generation: %+v", s)
	}
	for _, name := range []string{"replaced", "replaced_v1", "archived", "archived_v1"} {
		if s, e := out[name].Sent, out[name].Err; len(s) != 1 || e == nil || e.Status != 409 {
			t.Errorf("%s: %+v %+v", name, s, e)
		}
		if s, e := out[name+"_blocked"].Sent, out[name+"_blocked"].Err; len(s) != 0 || e == nil || e.Status != 409 {
			t.Errorf("%s: a request went out afterwards: %+v %+v", name, s, e)
		}
	}
	if e := out["replaced_v1"].Err; e == nil || e.Message != "ui.text.tenant_replaced" {
		t.Errorf("409 of /api/v1: %+v, want the text of the page, not the one of the server", e)
	}
	if e := out["replaced_blocked"].Err; e == nil || e.Message != "ui.text.tenant_replaced" || replacedText != "ui.text.tenant_replaced" {
		t.Errorf("text after a replacement: %q %+v", replacedText, e)
	}
}

// TestCheckValueAssignedInAPI is the static part of this check that runs
// without Node: in api() the check value is assigned to opts.headers, and
// fetch gets exactly these opts.
func TestCheckValueAssignedInAPI(t *testing.T) {
	b, err := os.ReadFile(testkit.Path(t, "web", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	body := funcBody(t, string(b), "async function api(")
	for _, want := range []string{
		"opts = opts || {};",
		"opts.headers = { ...(opts.headers || {}), '" + TenantHeader + "': String(TENANT) };",
		"r = await fetch(path, opts);",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("api() without %q", want)
		}
	}
	if strings.Count(body, "fetch(") != 1 || strings.Count(body, "opts =") != 1 {
		t.Error("api() calls fetch or replaces opts more than once")
	}
}
