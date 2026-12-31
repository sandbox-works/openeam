package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestHealth: the status check answers without login with status and version
// only, also with a wrong key (no failed attempt), and passes the description
// (specChecked in v1Setup).
func TestHealth(t *testing.T) {
	f := v1Setup(t)
	f.sv.Version = "0.9.0"
	for name, prep := range map[string]func(*http.Request){
		"without login": nil,
		"read key":      bearer(f.read),
		"wrong key":     bearer("eak_nichtda_falsch"),
	} {
		rec := call(f.h, "GET", "/api/v1/health", "", prep)
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		if rec.Code != 200 || m["status"] != "ok" || m["version"] != "0.9.0" || len(m) != 2 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := call(f.h, "GET", "/api/v1/health?token="+f.read, "", nil); rec.Code != 400 {
		t.Errorf("key in the URL: %d", rec.Code)
	}
	if rec := call(f.h, "POST", "/api/v1/health", "", nil); rec.Code != 405 && rec.Code != 401 {
		t.Errorf("POST: %d %s", rec.Code, rec.Body.String())
	}
}

// TestHealthRateLimit: at most healthLimit calls per minute and sender.
func TestHealthRateLimit(t *testing.T) {
	f := v1Setup(t)
	var last int
	for i := 0; i <= healthLimit; i++ {
		last = call(f.h, "GET", "/api/v1/health", "", nil).Code
	}
	if last != 429 {
		t.Errorf("call %d: %d, want 429", healthLimit+1, last)
	}
}

// TestHealthDatabaseGone: if the database cannot be read, 503 with status
// "error" and no details (they go to the log).
func TestHealthDatabaseGone(t *testing.T) {
	repo := testkit.OpenSQLite(t, filepath.Join(t.TempDir(), "openeam.db"))
	sv := &Server{repo: repo, Version: "0.9.0"}
	h := specChecked(t, sv.Routes())
	if rec := call(h, "GET", "/api/v1/health", "", nil); rec.Code != 200 {
		t.Fatalf("open: %d %s", rec.Code, rec.Body.String())
	}
	repo.Close()
	rec := call(h, "GET", "/api/v1/health", "", nil)
	if rec.Code != 503 || strings.TrimSpace(rec.Body.String()) != `{"status":"error","version":"0.9.0"}` {
		t.Errorf("closed: %d %s", rec.Code, rec.Body.String())
	}
}

// failingRepo is a store whose transactions all fail (central file not
// readable).
type failingRepo struct{ store.Repository }

func (failingRepo) View(func(store.Tx) error) error   { return errors.New("central file not readable") }
func (failingRepo) Update(func(store.Tx) error) error { return errors.New("central file not readable") }

// TestHealthMultiTenant: in multi-tenant mode the status check looks at
// the central file only: 200 with status and version and nothing about
// tenants (no marker of tenant A, no name, number or path), no data file
// opened; 503 if the central file cannot be read.
func TestHealthMultiTenant(t *testing.T) {
	env := newIsoEnv(t)
	env.sv.Version = "0.9.0"
	env.pool.CloseIdle() // no data file open; the check must not open one
	rec := call(env.h, "GET", "/api/v1/health", "", nil)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"status":"ok","version":"0.9.0"}` {
		t.Errorf("multi-tenant mode: %d %s", rec.Code, rec.Body.String())
	}
	for _, leak := range append(slices.Clone(isoMarkers), "Alpha", "Beta", "tenant", "000001", ".db") {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("answer names %q: %s", leak, rec.Body.String())
		}
	}
	if n := env.pool.OpenCount(); n != 0 {
		t.Errorf("status check opened %d data files", n)
	}

	broken := NewMultiServer(failingRepo{env.central}, env.pool, nil)
	broken.Version = "0.9.0"
	rec = call(broken.Routes(), "GET", "/api/v1/health", "", nil)
	if rec.Code != 503 || strings.TrimSpace(rec.Body.String()) != `{"status":"error","version":"0.9.0"}` {
		t.Errorf("central file not readable: %d %s", rec.Code, rec.Body.String())
	}
}

// TestHealthMultiTenantSchema: a central file with a schema other than the
// program's gives 503 (SQLite only; the JSON store has no schema).
func TestHealthMultiTenantSchema(t *testing.T) {
	if os.Getenv("EA_STORE") == "json" {
		t.Skip("schema of the SQLite file")
	}
	m := newMulti(t)
	if rec := call(m.h, "GET", "/api/v1/health", "", nil); rec.Code != 200 {
		t.Fatalf("before: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := m.central.(*store.SQLiteRepo).DB.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (999, 'x')`); err != nil {
		t.Fatal(err)
	}
	if rec := call(m.h, "GET", "/api/v1/health", "", nil); rec.Code != 503 {
		t.Errorf("newer schema: %d %s", rec.Code, rec.Body.String())
	}
}
