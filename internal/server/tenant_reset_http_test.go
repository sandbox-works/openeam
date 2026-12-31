package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// generationOf returns the stored generation of tenant n.
func generationOf(t *testing.T, m *multiEnv, n int64) int64 {
	t.Helper()
	var g int64
	testkit.View(t, m.central, func(tx store.Tx) error {
		tn, err := tx.Tenant(n)
		if tn != nil {
			g = tn.Generation
		}
		return err
	})
	return g
}

// centralActions returns the kinds and objects of the system log.
func centralActions(t *testing.T, m *multiEnv) []string {
	t.Helper()
	var out []string
	testkit.View(t, m.central, func(tx store.Tx) error {
		au, err := tx.Audit()
		for _, e := range au {
			out = append(out, e.Action+"|"+e.Object)
		}
		return err
	})
	return out
}

// TestTenantResetHTTP: the system administrator resets tenant A only with the
// own password (missing and wrong: 400, a wrong one counts as failed attempt,
// nothing changed); then A is empty, or holds the data of the template, its
// members stay, its audit log starts with one entry, the system log has one,
// the answer names the backup made before (no path) and the delivery keys of
// A; B is not touched.
func TestTenantResetHTTP(t *testing.T) {
	m := newMultiSQLite(t)
	ada := m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "bob", model.RoleReader, map[int64]string{2: model.RoleAdmin})
	m.person(t, "sys", model.RoleAdmin, nil)
	ha, _ := m.login(t, "ada", 1)
	hb, _ := m.login(t, "bob", 2)
	sys, _ := m.login(t, "sys", 0)
	newElement(ha, "A-1", "Alpha-Alt")
	newElement(hb, "B-1", "Beta-Vorlage")
	testkit.Update(t, m.central, func(tx store.Tx) error { // a delivery key of A
		return tx.PutToken(&model.APIToken{ID: "k1", UserID: ada.ID, Label: "x", Role: model.TokenDeliver, Source: "monitoring",
			SecretHash: "h", CreatedAt: time.Now(), CreatedBy: ada.ID, ExpiresAt: time.Now().Add(time.Hour), TenantID: 1})
	})

	before := snapshotA(t, m)
	for _, pw := range []string{"", "falsch"} {
		rec := call(sys, "POST", "/api/tenants/reset", `{"tenant":1,"adminPassword":"`+pw+`"}`, nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "adminPassword") {
			t.Errorf("password %q: %d %s", pw, rec.Code, rec.Body.String())
		}
	}
	if snapshotA(t, m) != before || generationOf(t, m, 1) != 0 {
		t.Fatal("reset without the right password changed A")
	}
	if n := countPrefix(centralActions(t, m), "confirm_failed|"); n != 1 {
		t.Errorf("%d failed confirmations in the system log, want 1", n)
	}
	if rec := call(sys, "POST", "/api/tenants/reset", `{"tenant":99,"adminPassword":"`+testPassword+`"}`, nil); rec.Code != 400 {
		t.Errorf("unknown tenant: %d", rec.Code)
	}

	rec := call(sys, "POST", "/api/tenants/reset", `{"tenant":1,"adminPassword":"`+testPassword+`"}`, nil)
	var ans ResetAnswer
	if json.Unmarshal(rec.Body.Bytes(), &ans); rec.Code != 200 {
		t.Fatalf("reset: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(ans.Backup.Name, "openeam-vor-zuruecksetzen-") || strings.ContainsAny(ans.Backup.Name, `/\`) || ans.DeliveryKeys != 1 || ans.Template != "" {
		t.Errorf("answer: %+v", ans)
	}
	if body := rec.Body.String(); strings.Contains(body, m.dir) || strings.Contains(body, "tenants/") {
		t.Errorf("the answer names a path: %s", body)
	}
	if state := call(ha, "GET", "/api/state", "", nil).Body.String(); strings.Contains(state, "Alpha-Alt") {
		t.Error("A not empty after the reset")
	}
	if au := auditActions(t, m.pool.Data(1)); len(au) != 1 || !strings.HasPrefix(au[0], "tenant_reset||") {
		t.Errorf("audit log of A after the reset: %v", au)
	}
	if n := countPrefix(centralActions(t, m), "tenant_reset|Alpha"); n != 1 {
		t.Errorf("%d resets of Alpha in the system log", n)
	}
	if rec := call(ha, "GET", "/api/state", "", nil); rec.Code != 200 {
		t.Errorf("member of A after the reset: %d", rec.Code)
	}
	if generationOf(t, m, 1) != 1 || generationOf(t, m, 2) != 0 {
		t.Errorf("generations %d %d", generationOf(t, m, 1), generationOf(t, m, 2))
	}

	// reset to a template (a copy of the file of B)
	src, _ := store.TenantPath(m.dir, 2)
	raw, _ := os.ReadFile(src)
	os.MkdirAll(filepath.Join(m.dir, store.TemplateDirName), 0o755)
	if err := os.WriteFile(filepath.Join(m.dir, store.TemplateDirName, "beta.db"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if rec := call(sys, "POST", "/api/tenants/reset", `{"tenant":1,"template":"../beta.db","adminPassword":"`+testPassword+`"}`, nil); rec.Code != 400 {
		t.Errorf("template with a path: %d", rec.Code)
	}
	rec = call(sys, "POST", "/api/tenants/reset", `{"tenant":1,"template":"beta.db","adminPassword":"`+testPassword+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("reset to the template: %d %s", rec.Code, rec.Body.String())
	}
	if state := call(ha, "GET", "/api/state", "", nil).Body.String(); !strings.Contains(state, "Beta-Vorlage") {
		t.Error("A without the data of the template")
	}
	if state := call(hb, "GET", "/api/state", "", nil).Body.String(); !strings.Contains(state, "Beta-Vorlage") {
		t.Error("B changed")
	}
	if l := backupsOf(t, sys, "1"); len(l) != 2 || l[0].Kind != store.BackupReset {
		t.Errorf("backups of A: %+v", l)
	}
}

// TestTenantResetBackupFails: if the backup before the reset cannot be written
// (backup folder not writable), the reset stops before the old file is
// touched: 500 with a general text, the file byte for byte as before, the
// generation not counted up, no entry in either log.
func TestTenantResetBackupFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the rights of the folder")
	}
	m := newMultiSQLite(t)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "sys", model.RoleAdmin, nil)
	ha, _ := m.login(t, "ada", 1)
	sys, _ := m.login(t, "sys", 0)
	newElement(ha, "A-1", "Bleibt")
	path, _ := store.TenantPath(m.dir, 1)
	d1, _ := store.TenantBackupDir(m.dir, 1)
	os.MkdirAll(d1, 0o755)
	if err := os.Chmod(d1, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(d1, 0o755) })
	auBefore := len(auditActions(t, m.pool.Data(1)))
	m.pool.CloseIdle()
	before, _ := os.ReadFile(path)

	rec := call(sys, "POST", "/api/tenants/reset", `{"tenant":1,"adminPassword":"`+testPassword+`"}`, nil)
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "unverändert") || strings.Contains(rec.Body.String(), m.dir) {
		t.Errorf("reset without backup: %d %s", rec.Code, rec.Body.String())
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the file changed although the backup failed")
	}
	if g := generationOf(t, m, 1); g != 0 {
		t.Errorf("generation counted up: %d", g)
	}
	if n := countPrefix(centralActions(t, m), "tenant_reset|"); n != 0 {
		t.Error("reset in the system log")
	}
	if au := auditActions(t, m.pool.Data(1)); len(au) != auBefore {
		t.Errorf("audit log of A changed: %v", au)
	}
	if state := call(ha, "GET", "/api/state", "", withCheck("1.0")).Body.String(); !strings.Contains(state, "Bleibt") {
		t.Error("A after the failed reset")
	}
}
