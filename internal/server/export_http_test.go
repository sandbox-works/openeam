package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// sheetText returns all cells of an Excel file as text ("" if it is none).
func sheetText(t *testing.T, data []byte) string {
	t.Helper()
	sheets, err := importer.ReadSheets("x.xlsx", data)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, sh := range sheets {
		b.WriteString(sh.Name + "\n")
		for _, row := range sh.Rows {
			b.WriteString(strings.Join(row, "\t") + "\n")
		}
	}
	return b.String()
}

// TestExportHTTP (rights per function): every role exports in single mode; the
// answer is an Excel file with a name without path, and the export stands in
// the audit log.
func TestExportHTTP(t *testing.T) {
	r := testkit.FullImport(t)
	sv := &Server{repo: r}
	for _, role := range []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin} {
		h := loggedIn(t, sv, role)
		rec := call(h, "GET", "/api/export", "", nil)
		cd := rec.Header().Get("Content-Disposition")
		if rec.Code != 200 || rec.Header().Get("Content-Type") != xlsxType ||
			cd != `attachment; filename="openeam-ausfuhr-`+time.Now().Format("2006-01-02")+`.xlsx"` {
			t.Fatalf("%s: %d %q %.200s", role, rec.Code, cd, rec.Body.String())
		}
		if txt := sheetText(t, rec.Body.Bytes()); !strings.Contains(txt, "ProFab ERP") || !strings.Contains(txt, "Beziehungen") {
			t.Errorf("%s: the file lacks the landscape", role)
		}
	}
	n := 0
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		for _, e := range au {
			if e.Action == "export" {
				n++
			}
		}
		return nil
	})
	if n != 4 {
		t.Errorf("%d exports in the audit log", n)
	}
}

// TestExportMultiTenant: a member exports only the tenant of the session,
// whatever the request names; a system administrator without membership cannot
// export; the export stands in the log of the tenant and in the system log; at
// most one run per tenant; the memory is limited like for uploads.
func TestExportMultiTenant(t *testing.T) {
	m := newMulti(t)
	m.person(t, "lea", model.RoleReader, map[int64]string{1: model.RoleReader, 2: model.RoleReader})
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleAdmin})
	m.person(t, "sys", model.RoleAdmin, nil)
	a1, _ := m.login(t, "ada", 1)
	newElement(a1, "A-1", "NUR-IN-ALPHA")
	a2, _ := m.login(t, "ada", 2)
	newElement(a2, "B-1", "NUR-IN-BETA")
	lea, _ := m.login(t, "lea", 2)
	for _, path := range []string{"/api/export", "/api/export?tenant=1", "/api/export?tenant=Alpha"} {
		rec := call(lea, "GET", path, "", func(r *http.Request) { r.Header.Set("X-Tenant", "1") })
		txt := sheetText(t, rec.Body.Bytes())
		if rec.Code != 200 || !strings.Contains(txt, "NUR-IN-BETA") || strings.Contains(txt, "NUR-IN-ALPHA") {
			t.Errorf("%s: %d, Beta %v, Alpha %v", path, rec.Code, strings.Contains(txt, "NUR-IN-BETA"), strings.Contains(txt, "NUR-IN-ALPHA"))
		}
		if cd := rec.Header().Get("Content-Disposition"); strings.Contains(cd, "Beta") || strings.ContainsAny(strings.TrimPrefix(cd, "attachment; "), `/\`) {
			t.Errorf("file name %q", cd)
		}
	}
	sys, _ := m.login(t, "sys", 0)
	if rec := call(sys, "GET", "/api/export", "", nil); rec.Code != 403 {
		t.Errorf("system administrator without membership: %d", rec.Code)
	}
	if n := countPrefix(auditActions(t, m.pool.Data(2)), "export|"); n != 3 {
		t.Errorf("%d exports in the log of Beta", n)
	}
	if n := countPrefix(auditActions(t, m.pool.Data(1)), "export|"); n != 0 {
		t.Errorf("%d exports in the log of Alpha", n)
	}
	central := 0
	m.sv.accounts().View(func(tx store.AccountTx) error {
		au, _ := tx.Audit()
		for _, e := range au {
			if e.Action == "export" && e.Object == "Beta" {
				central++
			}
		}
		return nil
	})
	if central != 3 {
		t.Errorf("%d exports of Beta in the system log", central)
	}
	done, _ := m.sv.startJob(2)
	if rec := call(lea, "GET", "/api/export", "", nil); rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Errorf("while busy: %d", rec.Code)
	}
	done()
	m.sv.uploads = newUploadStore(uploadLimits{perAccount: 2, running: 2, total: 1000, ttl: time.Minute, sweep: time.Minute, file: 1000})
	if rec := call(lea, "GET", "/api/export", "", nil); rec.Code != 413 {
		t.Errorf("beyond the memory of the uploads: %d %s", rec.Code, rec.Body.String())
	}
}
