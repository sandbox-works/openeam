package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// bulkEnv is a multi-tenant installation with Alpha and Beta holding one
// element each, a third tenant without a file yet, and the system
// administrator logged in.
func bulkEnv(t *testing.T) (*multiEnv, http.Handler) {
	t.Helper()
	m := newMultiSQLite(t)
	testkit.Update(t, m.central, func(tx store.Tx) error {
		_, err := accounts.CreateTenant(tx, "", "Größe & Söhne GmbH", "", testkit.Now)
		return err
	})
	m.person(t, "adakonto7", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleAdmin})
	m.person(t, "sysverw7", model.RoleAdmin, nil)
	a1, _ := m.login(t, "adakonto7", 1)
	newElement(a1, "A-1", "NUR-IN-ALPHA")
	a2, _ := m.login(t, "adakonto7", 2)
	newElement(a2, "B-1", "NUR-IN-BETA")
	sys, _ := m.login(t, "sysverw7", 0)
	return m, sys
}

// exportFiles returns the files in the folder exports.
func exportFiles(t *testing.T, m *multiEnv) []string {
	t.Helper()
	es, _ := os.ReadDir(filepath.Join(m.dir, store.ExportDirName))
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// TestBulkExport: the system administrator writes one ZIP file with the export
// of every tenant into the folder exports; the answer names the file without a
// path and the tenants left out; every file in it holds only its tenant and no
// accounts; the logs of the tenants and the system log name the run; a second
// run at the same time is refused.
func TestBulkExport(t *testing.T) {
	m, sys := bulkEnv(t)
	rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
	var res bulkResult
	if json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || res.Tenants != 2 || res.Size == 0 || res.Folder != "exports" ||
		strings.ContainsAny(res.File, `/\`) || !strings.HasPrefix(res.File, "openeam-export-") || strings.Contains(rec.Body.String(), m.dir) {
		t.Fatalf("bulk export: %d %s", rec.Code, rec.Body.String())
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Tenant != 3 || res.Skipped[0].Reason != "noch ohne Daten" {
		t.Errorf("left out: %+v", res.Skipped)
	}
	if got := exportFiles(t, m); !slices.Equal(got, []string{res.File}) {
		t.Fatalf("folder exports: %v", got)
	}
	raw, err := os.ReadFile(filepath.Join(m.dir, "exports", res.File))
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Join(m.dir, "exports", res.File)); fi.Size() != res.Size || fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("file: %d bytes, mode %v", fi.Size(), fi.Mode())
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		txt := sheetText(t, data)
		own, other := "NUR-IN-ALPHA", "NUR-IN-BETA"
		if strings.HasPrefix(f.Name, "000002") {
			own, other = other, own
		}
		if !strings.Contains(txt, own) || strings.Contains(txt, other) {
			t.Errorf("%s: own %v, other %v", f.Name, strings.Contains(txt, own), strings.Contains(txt, other))
		}
		for _, secret := range []string{"adakonto7", "sysverw7", "pbkdf2", testPassword} {
			if strings.Contains(txt, secret) {
				t.Errorf("%s holds %q", f.Name, secret)
			}
		}
	}
	if !slices.Equal(names, []string{"000001-alpha.xlsx", "000002-beta.xlsx"}) {
		t.Errorf("files in the ZIP: %v", names)
	}
	for n, want := range map[int64]int{1: 1, 2: 1} {
		if got := countPrefix(auditActions(t, m.pool.Data(n)), "export||"+res.File); got != want {
			t.Errorf("tenant %d: %d entries of the bulk export", n, got)
		}
	}
	central := 0
	testkit.View(t, m.central, func(tx store.Tx) error {
		au, err := tx.Audit()
		for _, e := range au {
			if e.Action == "export" && strings.Contains(e.Detail, res.File) {
				central++
			}
		}
		return err
	})
	if got := central; got != 1 {
		t.Errorf("%d entries in the system log", got)
	}
	rec = call(sys, "POST", "/api/tenants/export-all", "", nil) // same second: a new name, nothing overwritten
	if rec.Code != 200 || len(exportFiles(t, m)) != 2 {
		t.Errorf("second run: %d %v", rec.Code, exportFiles(t, m))
	}
	m.sv.bulk = true
	if rec := call(sys, "POST", "/api/tenants/export-all", "", nil); rec.Code != 429 {
		t.Errorf("second run at the same time: %d", rec.Code)
	}
	m.sv.bulk = false
	ada, _ := m.login(t, "adakonto7", 1)
	if rec := call(ada, "POST", "/api/tenants/export-all", "", nil); rec.Code != 403 {
		t.Errorf("administrator of a tenant: %d", rec.Code)
	}
}

// TestBulkExportLimits: a busy tenant is left out after the wait; beyond
// the size or the time, or with no tenant exported, the run stops and
// leaves no file behind.
func TestBulkExportLimits(t *testing.T) {
	m, sys := bulkEnv(t)
	m.sv.bulkLim = bulkLimits{wait: 100 * time.Millisecond}
	done, _ := m.sv.startJob(2)
	rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
	var res bulkResult
	if json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || res.Tenants != 1 || len(res.Skipped) != 2 ||
		res.Skipped[0].Name != "Beta" || !strings.Contains(res.Skipped[0].Reason, "belegt") {
		t.Errorf("busy tenant: %d %s", rec.Code, rec.Body.String())
	}
	if n := countPrefix(auditActions(t, m.pool.Data(2)), "export|"); n != 0 {
		t.Errorf("busy tenant logged %d exports", n)
	}
	done()
	before := exportFiles(t, m)
	for name, c := range map[string]struct {
		lim  bulkLimits
		want string
	}{
		"size": {bulkLimits{size: 1000}, "größer als 0 MB"},
		"time": {bulkLimits{time: time.Nanosecond}, "Sekunden abgebrochen"},
	} {
		m.sv.bulkLim = c.lim
		rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		if got := exportFiles(t, m); !slices.Equal(got, before) {
			t.Errorf("%s: files left behind: %v", name, got)
		}
	}
	m.sv.bulkLim = bulkLimits{wait: time.Millisecond}
	d1, _ := m.sv.startJob(1)
	d2, _ := m.sv.startJob(2)
	if rec := call(sys, "POST", "/api/tenants/export-all", "", nil); rec.Code != 409 || !strings.Contains(rec.Body.String(), "Kein Mandant") {
		t.Errorf("nothing exported: %d %s", rec.Code, rec.Body.String())
	}
	d1()
	d2()
	if got := exportFiles(t, m); !slices.Equal(got, before) {
		t.Errorf("files left behind: %v", got)
	}
}

// TestBulkEntryName: names in the ZIP file are safe on every system.
func TestBulkEntryName(t *testing.T) {
	for in, want := range map[string]string{
		"Alpha":                   "000007-alpha.xlsx",
		"Größe & Söhne GmbH":      "000007-groesse-soehne-gmbh.xlsx",
		"../../etc/passwd":        "000007-etc-passwd.xlsx",
		"  ":                      "000007.xlsx",
		"日本":                      "000007.xlsx",
		strings.Repeat("ab ", 30): "000007-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-a.xlsx",
	} {
		if got := bulkEntryName(7, in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
