package server

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// newKeySteps goes through the form 'New element' of web/app.js and prints
// the field with the key after each step. It runs after the stand-in for the
// page from portfolioHarness; the server answers with 'next <type>'.
const newKeySteps = `
(async () => {
  let down = false;
  ctx.fetch = async path => {
    if (down) throw new Error('no connection');
    return { ok: true, status: 200, json: async () => ({ key: 'next ' + new URLSearchParams(path.split('?')[1]).get('type') }) };
  };
  ctx.app.start(input);
  const out = {}, field = id => panel.querySelector('#' + id), wait = async () => { for (let i = 0; i < 8; i++) await tick(); };
  const open = async () => { await vm.runInContext('openCreate()', ctx); };
  const type = v => { const n = field('new-key'); n.value = v; for (const f of n.on.input) f({ target: n }); };
  const pick = async v => { const n = field('new-type'); n.value = v; for (const f of n.on.change) f({ target: n }); await wait(); };
  const note = name => { out[name] = field('new-key').attrs.value || ''; };
  await open(); note('opened');
  await pick('initiative'); note('type changed');
  type('V-1'); type(''); await pick('hardware'); note('emptied, type changed');
  type('  '); await pick('initiative'); note('spaces, type changed');
  type('X-1'); await pick('hardware'); note('own key, type changed');
  await open(); down = true; await pick('initiative'); note('no answer');
  console.log(JSON.stringify(out));
})().catch(e => { console.error(e); process.exit(1); });
`

// TestNewKeyFollowsType: the form 'New element' suggests a key for the chosen
// type, also after the field was emptied; a key entered by hand stays, and
// without an answer no suggestion for another type is left.
func TestNewKeyFollowsType(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js not found: install node to run this test")
	}
	f := portfolioSetup(t)
	in := map[string]json.RawMessage{}
	for name, path := range map[string]string{"texts": "/api/texts?lang=de", "status": "/api/auth/status", "state": "/api/state"} {
		rec := call(f.adm, "GET", path, "", nil)
		if rec.Code != 200 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		in[name] = rec.Body.Bytes()
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	page, _, ok := strings.Cut(portfolioHarness, "(async () => {\n  ctx.app.start(input);")
	if !ok {
		t.Fatal("portfolioHarness has changed: the start of its steps is not found")
	}
	dir := t.TempDir()
	script, file := filepath.Join(dir, "harness.js"), filepath.Join(dir, "input.json")
	for name, content := range map[string][]byte{script: []byte(page + newKeySteps), file: b} {
		if err := os.WriteFile(name, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := exec.Command(node, script, testkit.Path(t, "web", "app.js"), file).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, res)
	}
	var got map[string]string
	if err := json.Unmarshal(res, &got); err != nil {
		t.Fatalf("%v\n%s", err, res)
	}
	want := map[string]string{
		"opened":                "next " + model.TypeApplication,
		"type changed":          "next " + model.TypeInitiative,
		"emptied, type changed": "next " + model.TypeHardware,
		"spaces, type changed":  "next " + model.TypeInitiative,
		"own key, type changed": "X-1",
		"no answer":             "",
	}
	if !maps.Equal(got, want) {
		t.Errorf("key in the form:\n got %v\nwant %v", got, want)
	}
}
