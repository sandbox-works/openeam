package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestBrokenTenantFile: the data file of tenant 2 fails its migration. Five
// requests to it give 503 with a general text in the language of the request,
// without path, file name, tenant number or SQL text, and at most one backup
// before the migration; the details are in the operations log. Tenant 1 of the
// same instance goes on. Always SQLite: the failure is a failing migration.
func TestBrokenTenantFile(t *testing.T) {
	dir := t.TempDir()
	central, err := store.OpenCentral(filepath.Join(dir, store.DBFileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { central.Close() })
	testkit.Update(t, central, func(tx store.Tx) error {
		for _, n := range []string{"Alpha", "Beta"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", testkit.Now); err != nil {
				return err
			}
		}
		return nil
	})
	m := &multiEnv{central: central, dir: dir}
	start := func() { // a (new) start of the program on the same folder
		m.pool = store.NewTenantFiles(dir, 64, store.OpenTenantRepo, TenantMirror(central))
		t.Cleanup(m.pool.Close)
		m.sv = NewMultiServer(central, m.pool, nil)
		m.h = specChecked(t, m.sv.Routes()) // v1 answers checked against the description, 503 included
	}
	start()
	m.person(t, "chef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin, 2: model.RoleAdmin})
	chef, _ := m.login(t, "chef", 0)
	rec := call(chef, "POST", "/api/service-accounts", `{"username":"leser","displayName":"Leser"}`, nil)
	var sa struct{ ID string }
	if json.Unmarshal(rec.Body.Bytes(), &sa); rec.Code != 200 {
		t.Fatalf("service account: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(chef, "POST", "/api/tokens", `{"userId":"`+sa.ID+`","label":"Lesen","role":"read","expires":"`+
		time.Now().AddDate(0, 6, 0).Format("2006-01-02")+`","tenant":2}`, nil)
	var key struct{ Key string }
	if json.Unmarshal(rec.Body.Bytes(), &key); rec.Code != 200 || key.Key == "" {
		t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
	}
	for _, n := range []int64{1, 2} { // both files exist with the current schema
		if err := m.pool.Data(n).View(func(store.DataTx) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	m.pool.Close()

	// break tenant 2: the last migration is forgotten and fails again
	p2, _ := store.TenantPath(dir, 2)
	db := testkit.OpenSQLite(t, p2)
	if _, err := db.DB.Exec(`DELETE FROM schema_migrations WHERE version = ?`, store.LatestSchema()); err != nil {
		t.Fatal(err)
	}
	db.Close()

	var logs bytes.Buffer
	oplog.Setup(&logs, "text")
	t.Cleanup(func() { oplog.Setup(os.Stderr, "text") })
	start()
	h2, _ := m.login(t, "chef", 0)
	choose := call(h2, "POST", "/api/auth/tenant", `{"tenant":2}`, nil)
	if choose.Code != 200 && choose.Code != 503 {
		t.Fatalf("choose tenant 2: %d %s", choose.Code, choose.Body.String())
	}
	secret := []string{dir, "tenants", "000002", ".db", "SQL", "igration", "duplicate", "2"}
	check := func(what, text string) {
		t.Helper()
		if text == "" {
			t.Errorf("%s: no text", what)
		}
		for _, s := range secret {
			if strings.Contains(text, s) {
				t.Errorf("%s names %q: %s", what, s, text)
			}
		}
	}
	for i, lng := range []string{"de", "en", "de", "en", "de"} {
		rec := call(h2, "GET", "/api/state", "", func(r *http.Request) {
			r.Header.Set(TenantHeader, "2")
			r.Header.Set("Accept-Language", lng)
		})
		var body struct{ Error string }
		json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != 503 {
			t.Errorf("request %d: %d %s, want 503", i, rec.Code, rec.Body.String())
		}
		check("UI answer", body.Error)
		if lng == "en" && strings.Contains(body.Error, "Mandant") {
			t.Errorf("English answer in German: %s", body.Error)
		}
	}
	rec = call(m.h, "GET", "/api/v1/elements", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key.Key) })
	var p Problem
	if json.Unmarshal(rec.Body.Bytes(), &p); rec.Code != 503 || p.Code != "tenant_unavailable" {
		t.Errorf("v1: %d %s", rec.Code, rec.Body.String())
	}
	check("v1 answer", p.Detail+p.Title)
	backups, _ := filepath.Glob(filepath.Join(dir, store.TenantDirName, store.BackupDirName, "*"))
	if len(backups) > 1 {
		t.Errorf("%d backups before the migration, want at most 1: %v", len(backups), backups)
	}
	if l := logs.String(); !strings.Contains(l, "tenant_unavailable") || !strings.Contains(l, p2) || strings.Count(l, "tenant_unavailable") != 1 {
		t.Errorf("operations log should name the file once:\n%s", l)
	}

	h1, _ := m.login(t, "chef", 1)
	if rec := call(h1, "GET", "/api/state", "", nil); rec.Code != 200 {
		t.Errorf("tenant 1: %d %s", rec.Code, rec.Body.String())
	}
}

// TestBrokenTenantUI: if the landscape of the chosen tenant answers 503, the
// UI goes back to the choice of the tenant and shows the text of the server
// there (static check of web/app.js).
func TestBrokenTenantUI(t *testing.T) {
	b, err := os.ReadFile(testkit.Path(t, "web/app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	i := strings.Index(src, "async function afterLogin(")
	if i < 0 {
		t.Fatal("afterLogin not found")
	}
	body := src[i:]
	body = body[:strings.Index(body, "\n}\n")]
	for _, want := range []string{"err.status === 503", "showTenantChoice();", "$('#auth-tenant-msg').textContent = err.message"} {
		if !strings.Contains(body, want) {
			t.Errorf("afterLogin without %q", want)
		}
	}
}
