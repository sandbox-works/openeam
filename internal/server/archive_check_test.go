package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestArchiveCheck: before archiving, the administration of the program sees
// whether the newest bulk export holds the current state of the tenant: no
// export yet, the tenant not in it (no file, or an unreadable ZIP), changed
// after it, current; a renamed tenant is still found by its number. For an
// archived or a deleted tenant the answer says so (200 with the state), only
// an unknown number is an error.
func TestArchiveCheck(t *testing.T) {
	m, sys := bulkEnv(t)
	check := func(n int64) (int, ArchiveCheck) {
		t.Helper()
		rec := call(sys, "GET", "/api/tenants/archive-check?tenant="+strconv.FormatInt(n, 10), "", nil)
		var c ArchiveCheck
		json.Unmarshal(rec.Body.Bytes(), &c)
		return rec.Code, c
	}
	want := func(n int64, state string) ArchiveCheck {
		t.Helper()
		code, c := check(n)
		if code != 200 || c.State != state || c.Tenant != n {
			t.Fatalf("tenant %d: %d %+v, want state %s", n, code, c, state)
		}
		return c
	}
	want(1, archiveCheckNone)

	rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
	var res bulkResult
	if json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 {
		t.Fatalf("bulk export: %d %s", rec.Code, rec.Body.String())
	}
	dir := filepath.Join(m.dir, store.ExportDirName)
	// the export takes the time of its start in whole seconds, the changes
	// of bulkEnv happened in the same second: give the file a time after
	// them, then one before them
	moveTo := func(name string, at time.Time) string {
		t.Helper()
		to := "openeam-export-" + at.Format("2006-01-02-150405") + ".zip"
		if err := os.Rename(filepath.Join(dir, name), filepath.Join(dir, to)); err != nil {
			t.Fatal(err)
		}
		return to
	}
	later := moveTo(res.File, time.Now().Add(time.Minute))
	c := want(1, archiveCheckCurrent)
	if c.Export != later || c.ExportAt.IsZero() || c.LastChange.IsZero() || !c.LastChange.Before(c.ExportAt) {
		t.Errorf("current: %+v", c)
	}
	want(3, archiveCheckMissing) // no file yet: left out of the export

	// the last change is the newest entry of the landscape; the export and a
	// backup written after it do not count
	if rec := call(sys, "POST", "/api/tenants/backup", `{"tenant":1}`, nil); rec.Code != 200 {
		t.Fatalf("backup: %d %s", rec.Code, rec.Body.String())
	}
	var newest time.Time
	kinds := map[string]bool{}
	if err := m.pool.Data(1).View(func(tx store.DataTx) error {
		au, err := tx.Audit()
		for _, e := range au {
			kinds[e.Action] = true
			if e.Action != "backup" && e.Action != "export" && e.Time.After(newest) {
				newest = e.Time
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if c := want(1, archiveCheckCurrent); !kinds["backup"] || !kinds["export"] || newest.IsZero() || c.LastChange.UnixMilli() != newest.UnixMilli() {
		t.Errorf("last change %v, want %v (kinds in the log %v)", c.LastChange, newest, kinds)
	}

	if rec := call(sys, "POST", "/api/tenants/rename", `{"id":1,"name":"Ganz anders"}`, nil); rec.Code != 200 {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	want(1, archiveCheckCurrent) // found by the number, not by the name

	earlier := moveTo(later, time.Now().Add(-time.Hour))
	if c := want(1, archiveCheckStale); c.Export != earlier || !c.ExportAt.Before(c.LastChange) {
		t.Errorf("changed since: %+v", c)
	}

	// a newer file that is no ZIP: the tenant is not in it
	broken := "openeam-export-" + time.Now().Add(2*time.Minute).Format("2006-01-02-150405") + ".zip"
	if err := os.WriteFile(filepath.Join(dir, broken), []byte("kein zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c := want(1, archiveCheckMissing); c.Export != broken {
		t.Errorf("unreadable ZIP: %+v", c)
	}
	os.Remove(filepath.Join(dir, broken))

	// archived, then deleted: a clear answer, no error
	if rec := call(sys, "POST", "/api/tenants/archive", `{"tenant":2,"adminPassword":"`+testPassword+`"}`, nil); rec.Code != 200 {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body.String())
	}
	if c := want(2, model.TenantArchived); c.ArchivedAt.IsZero() || c.Export != "" {
		t.Errorf("archived: %+v", c)
	}
	if rec := call(sys, "POST", "/api/tenants/delete", `{"tenant":2,"name":"Beta","adminPassword":"`+testPassword+`"}`, nil); rec.Code != 200 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if c := want(2, model.TenantDeleted); c.DeletedAt.IsZero() {
		t.Errorf("deleted: %+v", c)
	}
	if code, _ := check(99); code != http.StatusBadRequest {
		t.Errorf("unknown tenant: %d", code)
	}
}
