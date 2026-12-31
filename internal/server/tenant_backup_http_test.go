package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// newMultiSQLite is newMulti with data files of SQLite also under
// EA_STORE=json (backups need files).
func newMultiSQLite(t *testing.T) *multiEnv {
	t.Helper()
	t.Setenv("EA_STORE", "sqlite")
	return newMulti(t)
}

// backupsOf returns the backups of tenant n as the system administrator
// sees them.
func backupsOf(t *testing.T, sys http.Handler, n string) []store.TenantBackup {
	t.Helper()
	rec := call(sys, "GET", "/api/tenants/backups?tenant="+n, "", nil)
	var out struct{ Backups []store.TenantBackup }
	if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 {
		t.Fatalf("backups of %s: %d %s", n, rec.Code, rec.Body.String())
	}
	return out.Backups
}

// auditActions returns the kinds of the entries in the audit log of a
// data store or of the central file, with the account of each.
func auditActions(t *testing.T, ds store.DataStore) []string {
	t.Helper()
	var out []string
	if err := ds.View(func(tx store.DataTx) error {
		au, err := tx.Audit()
		for _, e := range au {
			out = append(out, e.Action+"|"+e.UserID+"|"+e.Object)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func countPrefix(l []string, prefix string) int {
	n := 0
	for _, s := range l {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

// TestTenantBackupRights (rights per function): architect and administrator of
// a tenant back up their own tenant, maintainer and reader do not, a system
// administrator without membership not through /api/backup; the answer names
// time and size, no path. The backup lies in the folder of the tenant and
// stands in the audit log of the tenant and in the system log.
func TestTenantBackupRights(t *testing.T) {
	m := newMultiSQLite(t)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "arno", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	m.person(t, "pia", model.RoleReader, map[int64]string{1: model.RoleMaintainer})
	m.person(t, "lea", model.RoleReader, map[int64]string{1: model.RoleReader})
	m.person(t, "sys", model.RoleAdmin, nil)
	for who, want := range map[string]int{"ada": 200, "arno": 200, "pia": 403, "lea": 403} {
		h, _ := m.login(t, who, 1)
		rec := call(h, "POST", "/api/backup", "", nil)
		if rec.Code != want {
			t.Errorf("%s: %d %s", who, rec.Code, rec.Body.String())
		}
		if body := rec.Body.String(); strings.Contains(body, "path") || strings.Contains(body, m.dir) || strings.Contains(body, ".db") {
			t.Errorf("%s: the answer names a path or a file: %s", who, body)
		}
	}
	sys, _ := m.login(t, "sys", 0)
	if rec := call(sys, "POST", "/api/backup", "", nil); rec.Code == 200 {
		t.Errorf("system administrator without a tenant backs up: %s", rec.Body.String())
	}
	if l := backupsOf(t, sys, "1"); len(l) != 2 {
		t.Errorf("backups of tenant 1: %+v", l)
	}
	if l := backupsOf(t, sys, "2"); len(l) != 0 {
		t.Errorf("backups of tenant 2: %+v", l)
	}
	if rec := call(sys, "GET", "/api/tenants/backups?tenant=77", "", nil); rec.Code != 400 {
		t.Errorf("unknown tenant: %d", rec.Code)
	}
	if n := countPrefix(auditActions(t, m.pool.Data(1)), "backup|"); n != 2 {
		t.Errorf("%d backups in the audit log of tenant 1", n)
	}
	var central []string
	testkit.View(t, m.central, func(tx store.Tx) error {
		au, _ := tx.Audit()
		for _, e := range au {
			central = append(central, e.Action+"|"+e.Object)
		}
		return nil
	})
	if n := countPrefix(central, "backup|Alpha"); n != 2 {
		t.Errorf("%d backups of Alpha in the system log: %v", n, central)
	}
}

// TestTenantBackupBySystemAdmin: the system administrator backs up and
// restores a tenant while the server runs; the restored tenant shows the data
// of the backup at once, the file replaced stays in the list; the entries in
// the audit log of the tenant name no account; an upload of the tenant from
// before is gone.
func TestTenantBackupBySystemAdmin(t *testing.T) {
	m := newMultiSQLite(t)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "sys", model.RoleAdmin, nil)
	ada, _ := m.login(t, "ada", 1)
	sys, _ := m.login(t, "sys", 0)
	if code := newElement(ada, "A-1", "vorher"); code != 200 {
		t.Fatal(code)
	}
	rec := call(sys, "POST", "/api/tenants/backup", `{"tenant":1}`, nil)
	var b store.TenantBackup
	if json.Unmarshal(rec.Body.Bytes(), &b); rec.Code != 200 || b.Name == "" || strings.ContainsAny(b.Name, `/\`) {
		t.Fatalf("backup: %d %s", rec.Code, rec.Body.String())
	}
	if code := newElement(ada, "A-2", "nachher"); code != 200 {
		t.Fatal(code)
	}
	up := uploadFile(t, ada, "quelle-monitoring.csv")
	rec = call(sys, "POST", "/api/tenants/restore", `{"tenant":1,"name":"`+b.Name+`","adminPassword":"`+testPassword+`"}`, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "openeam-ersetzt-") {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
	state := call(ada, "GET", "/api/state", "", nil).Body.String()
	if !strings.Contains(state, "vorher") || strings.Contains(state, "nachher") {
		t.Error("the restored tenant does not show the data of the backup")
	}
	if rec := call(ada, "POST", "/api/import/preview", `{"uploadId":"`+up+`","sheet":"CSV","source":"x","priority":30,"target":"update","keyColumn":"Kennung","mapping":{"Name":"name"}}`, nil); rec.Code != 400 {
		t.Errorf("upload from before the restore still usable: %d", rec.Code)
	}
	kinds := map[string]int{}
	for _, x := range backupsOf(t, sys, "1") {
		kinds[x.Kind]++
	}
	if kinds[store.BackupManual] != 1 || kinds[store.BackupReplaced] != 1 {
		t.Errorf("backups after the restore: %v", kinds)
	}
	au := auditActions(t, m.pool.Data(1))
	// the restored file is the state of the backup, made before its entry
	if countPrefix(au, "restore||"+b.Name) != 1 || countPrefix(au, "element_created|") != 1 {
		t.Errorf("audit log of tenant 1: %v", au)
	}
}

// TestRestoreOtherTenantRefused: a backup of tenant B put into the folder of A
// is refused with a text that names nothing of B; a name with a path is
// refused like an unknown one; A stays as it was.
func TestRestoreOtherTenantRefused(t *testing.T) {
	m := newMultiSQLite(t)
	m.person(t, "sys", model.RoleAdmin, nil)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	ada, _ := m.login(t, "ada", 1)
	newElement(ada, "A-1", "Alpha-Daten")
	sys, _ := m.login(t, "sys", 0)
	if err := m.pool.Check(2); err != nil { // the file of B (POST /api/tenants opens it)
		t.Fatal(err)
	}
	for _, n := range []string{"1", "2"} {
		if rec := call(sys, "POST", "/api/tenants/backup", `{"tenant":`+n+`}`, nil); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
	ofB := backupsOf(t, sys, "2")[0].Name
	d1, _ := store.TenantBackupDir(m.dir, 1)
	d2, _ := store.TenantBackupDir(m.dir, 2)
	raw, err := os.ReadFile(filepath.Join(d2, ofB))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d1, "openeam-von-beta.db"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshotA(t, m)
	for name, want := range map[string]string{
		"openeam-von-beta.db":     "gehört nicht zu diesem Mandanten",
		"../tenant-000002/" + ofB: "gibt es für diesen Mandanten nicht",
		"../../tenants/000002.db": "gibt es für diesen Mandanten nicht",
	} {
		rec := call(sys, "POST", "/api/tenants/restore", `{"tenant":1,"name":"`+name+`","adminPassword":"`+testPassword+`"}`, nil)
		body := rec.Body.String()
		if rec.Code != 400 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", name, rec.Code, body)
		}
		for _, leak := range []string{"Beta", "000002", m.dir, "tenants"} {
			if strings.Contains(body, leak) {
				t.Errorf("%s: the answer names %q: %s", name, leak, body)
			}
		}
	}
	if snapshotA(t, m) != before {
		t.Error("tenant A changed by a refused restore")
	}
	// the same backup in its own tenant works
	if rec := call(sys, "POST", "/api/tenants/restore", `{"tenant":2,"name":"`+ofB+`","adminPassword":"`+testPassword+`"}`, nil); rec.Code != 200 {
		t.Errorf("backup of B in B: %d %s", rec.Code, rec.Body.String())
	}
}

// TestTenantJobOnlyOnce: while a run on a tenant is not finished, a further
// backup or restore of the same tenant answers 429 with Retry-After; another
// tenant is not held up.
func TestTenantJobOnlyOnce(t *testing.T) {
	m := newMultiSQLite(t)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "sys", model.RoleAdmin, nil)
	ada, _ := m.login(t, "ada", 1)
	sys, _ := m.login(t, "sys", 0)
	if err := m.pool.Check(2); err != nil {
		t.Fatal(err)
	}
	done, ok := m.sv.startJob(1)
	if !ok {
		t.Fatal("no job")
	}
	for _, c := range []struct {
		h          http.Handler
		path, body string
	}{
		{ada, "/api/backup", ""},
		{sys, "/api/tenants/backup", `{"tenant":1}`},
		{sys, "/api/tenants/restore", `{"tenant":1,"name":"x.db","adminPassword":"` + testPassword + `"}`},
	} {
		rec := call(c.h, "POST", c.path, c.body, nil)
		if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
			t.Errorf("%s while busy: %d %s", c.path, rec.Code, rec.Body.String())
		}
	}
	if rec := call(sys, "POST", "/api/tenants/backup", `{"tenant":2}`, nil); rec.Code != 200 {
		t.Errorf("other tenant: %d %s", rec.Code, rec.Body.String())
	}
	done()
	if rec := call(ada, "POST", "/api/backup", "", nil); rec.Code != 200 {
		t.Errorf("after the job: %d %s", rec.Code, rec.Body.String())
	}
}

// TestTenantBackupWithoutFile: the JSON store of the tests has no data file
// of SQLite; a backup answers 400 with a general text. In single mode the
// endpoints of the administration answer 400.
func TestTenantBackupWithoutFile(t *testing.T) {
	t.Setenv("EA_STORE", "json")
	m := newMulti(t)
	m.person(t, "sys", model.RoleAdmin, nil)
	sys, _ := m.login(t, "sys", 0)
	rec := call(sys, "POST", "/api/tenants/backup", `{"tenant":1}`, nil)
	if rec.Code != 400 || strings.Contains(rec.Body.String(), m.dir) {
		t.Errorf("backup without a file: %d %s", rec.Code, rec.Body.String())
	}
	single := loggedIn(t, &Server{repo: testkit.NewRepo(t)}, model.RoleAdmin)
	for _, c := range [][3]string{{"GET", "/api/tenants/backups?tenant=1", ""}, {"POST", "/api/tenants/backup", `{"tenant":1}`},
		{"POST", "/api/tenants/restore", `{"tenant":1,"name":"x"}`}} {
		if rec := call(single, c[0], c[1], c[2], nil); rec.Code != 400 {
			t.Errorf("single mode %s: %d", c[1], rec.Code)
		}
	}
}
