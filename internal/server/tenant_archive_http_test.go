package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// archiveEnv is a multi-tenant installation (SQLite) with ada (administrator
// in A, architect in B), the system administrator sys (no member), chef
// (system administrator and administrator in A, for the keys), an
// element in A and in B, and a read key and a delivery key of A.
type archiveEnv struct {
	*multiEnv
	ha, hb, sys    http.Handler
	read, deliver  string
	adaID, service string
}

func newArchiveEnv(t *testing.T) *archiveEnv {
	t.Helper()
	e := &archiveEnv{multiEnv: newMultiSQLite(t)}
	ada := e.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleArchitect})
	e.adaID = ada.ID
	e.person(t, "sys", model.RoleAdmin, nil)
	e.ha, _ = e.login(t, "ada", 1)
	e.hb, _ = e.login(t, "ada", 2)
	e.sys, _ = e.login(t, "sys", 0)
	e.person(t, "chef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin}) // keys need both rights
	chef, _ := e.login(t, "chef", 0)
	if newElement(e.ha, "A-1", "Alpha-Daten") != 200 || newElement(e.hb, "B-1", "Beta-Daten") != 200 {
		t.Fatal("elements")
	}
	var svc *model.User
	testkit.Update(t, e.central, func(tx store.Tx) (err error) {
		svc, err = accounts.CreateServiceAccount(tx, ada, accounts.NewServiceAccount{Username: "lieferdienst"}, "", time.Now())
		return err
	})
	e.service = svc.ID
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	for _, k := range []struct {
		to   *string
		body string
	}{
		{&e.read, `{"userId":"` + svc.ID + `","label":"lesen","role":"read","expires":"` + exp + `","tenant":1}`},
		{&e.deliver, `{"userId":"` + svc.ID + `","label":"liefern","role":"deliver","source":"monitoring","priority":40,"expires":"` + exp + `","tenant":1}`},
	} {
		rec := call(chef, "POST", "/api/tokens", k.body, nil)
		var out struct{ Key string }
		if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || out.Key == "" {
			t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
		}
		*k.to = out.Key
	}
	return e
}

func keyAuth(key string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key) }
}

// step posts an archive, reactivate or delete of tenant n as the system
// administrator.
// extra is added to the body; a password in it takes the place of the right one.
func (e *archiveEnv) step(what string, n int64, extra string) *bytesRec {
	if !strings.Contains(extra, "adminPassword") {
		extra += `,"adminPassword":"` + testPassword + `"`
	}
	rec := call(e.sys, "POST", "/api/tenants/"+what, `{"tenant":`+strconv.FormatInt(n, 10)+extra+`}`, nil)
	return &bytesRec{rec.Code, rec.Body.String()}
}

type bytesRec struct {
	code int
	body string
}

// statusOfTenant returns the stored status of tenant n.
func (e *archiveEnv) statusOfTenant(t *testing.T, n int64) string {
	t.Helper()
	var s string
	testkit.View(t, e.central, func(tx store.Tx) error {
		tn, err := tx.Tenant(n)
		if tn != nil {
			s = tn.Status
		}
		return err
	})
	return s
}

// TestTenantArchiveHTTP: archiving only with the own password and a backup
// before; then every way into A answers with its own 409, without reading
// anything: an open session in the UI and in /api/v1, the read key, the
// delivery key; a new login sees no A, choosing A is refused; B goes on for
// the same account. Changing A is refused; backing it up and listing backups
// and members works. Reactivating restores everything with the data unchanged;
// windows from before must reload.
func TestTenantArchiveHTTP(t *testing.T) {
	e := newArchiveEnv(t)
	before := snapshotA(t, e.multiEnv)
	file, _ := store.TenantPath(e.dir, 1)
	raw, _ := os.ReadFile(file)
	if r := e.step("archive", 1, `,"adminPassword":"falsch"`); r.code != 400 || e.statusOfTenant(t, 1) != model.TenantActive {
		t.Fatalf("wrong password: %+v", r)
	}
	r := e.step("archive", 1, "")
	var ans ArchiveAnswer
	if json.Unmarshal([]byte(r.body), &ans); r.code != 200 || ans.Backup.Kind != store.BackupArchive || strings.Contains(r.body, e.dir) {
		t.Fatalf("archive: %+v", r)
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(after, raw) {
		t.Error("the file changed by archiving")
	}
	if r := e.step("archive", 1, ""); r.code != 400 {
		t.Errorf("archived twice: %+v", r)
	}

	// the open window of A, in the UI and through /api/v1 with the session
	for _, p := range []string{"/api/state", "/api/gaps", "/api/v1/whoami", "/api/v1/elements"} {
		rec := call(e.ha, "GET", p, "", nil)
		if body := rec.Body.String(); rec.Code != 409 || !(strings.Contains(body, `"tenantArchived":true`) || strings.Contains(body, `"code":"tenant_archived"`)) || strings.Contains(body, "Alpha-Daten") {
			t.Errorf("open session %s: %d %s", p, rec.Code, body)
		}
	}
	if rec := call(e.ha, "POST", "/api/manual/element", `{"type":"application","key":"A-2","name":"x"}`, nil); rec.Code != 409 {
		t.Errorf("write in the open session: %d", rec.Code)
	}
	// keys of A
	for name, key := range map[string]string{"read": e.read, "deliver": e.deliver} {
		rec := call(e.h, "GET", "/api/v1/elements", "", keyAuth(key))
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"code":"tenant_archived"`) {
			t.Errorf("%s key: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := call(e.h, "PUT", "/api/v1/elements/A-9", `{"type":"application","attrs":{"name":"x"}}`, keyAuth(e.deliver)); rec.Code != 409 {
		t.Errorf("delivery: %d %s", rec.Code, rec.Body.String())
	}
	// a new login: A is no choice and cannot be chosen; B works
	fresh := loginCookie(t, e.h, "ada", testPassword)
	st := statusOf(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.AddCookie(fresh); e.h.ServeHTTP(w, r) }))
	if len(st.Tenants) != 1 || st.Tenants[0].ID != 2 || st.Tenant != nil {
		t.Errorf("status after login: %+v %+v", st.Tenants, st.Tenant)
	}
	if rec := call(e.h, "POST", "/api/auth/tenant", `{"tenant":1}`, withCookie(fresh)); rec.Code != 400 {
		t.Errorf("choose A: %d %s", rec.Code, rec.Body.String())
	}
	if st := statusOf(t, e.ha); st.Tenant != nil || len(st.Tenants) != 1 {
		t.Errorf("status of the old window: %+v", st.Tenant)
	}
	if rec := call(e.hb, "GET", "/api/state", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Beta-Daten") {
		t.Errorf("B for the same account: %d", rec.Code)
	}
	// the administration: changing refused, looking allowed
	for _, c := range []struct{ path, body string }{
		{"/api/tenants/rename", `{"id":1,"name":"Neu"}`},
		{"/api/tenants/members", `{"tenant":1,"username":"sys","role":"reader"}`},
		{"/api/tenants/restore", `{"tenant":1,"name":"` + ans.Backup.Name + `"}`},
		{"/api/tenants/reset", `{"tenant":1,"adminPassword":"` + testPassword + `"}`},
		{"/api/tenants/bulk/preview", `{"csv":"Benutzername;Mandant\nsys;1"}`},
	} {
		rec := call(e.sys, "POST", c.path, c.body, nil)
		if c.path == "/api/tenants/bulk/preview" {
			if !strings.Contains(rec.Body.String(), "archiviert") || strings.Contains(rec.Body.String(), `"members":1`) {
				t.Errorf("bulk: %s", rec.Body.String())
			}
			continue
		}
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "archiviert") {
			t.Errorf("%s while archived: %d %s", c.path, rec.Code, rec.Body.String())
		}
	}
	if rec := call(e.sys, "POST", "/api/tenants/backup", `{"tenant":1}`, nil); rec.Code != 200 {
		t.Errorf("backup while archived: %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{"/api/tenants/backups?tenant=1", "/api/tenants/members?tenant=1"} {
		if rec := call(e.sys, "GET", p, "", nil); rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	var page TenantAdminPage
	json.Unmarshal(call(e.sys, "GET", "/api/tenants", "", nil).Body.Bytes(), &page)
	if len(page.Tenants) != 2 || page.Tenants[0].Status != model.TenantArchived || page.Tenants[0].ArchivedAt.IsZero() {
		t.Errorf("list: %+v", page.Tenants)
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(after, raw) {
		t.Error("the file changed while archived")
	}

	if r := e.step("reactivate", 1, ""); r.code != 200 || strings.Contains(r.body, `"locked":true`) {
		t.Fatalf("reactivate: %+v", r)
	}
	if rec := call(e.ha, "GET", "/api/state", "", nil); rec.Code != 200 { // check value without a generation
		t.Errorf("open session after reactivating: %d", rec.Code)
	}
	if rec := call(e.ha, "GET", "/api/state", "", withCheck("1.0")); rec.Code != 409 || !strings.Contains(rec.Body.String(), "tenantReplaced") {
		t.Errorf("window from before the archiving: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(e.h, "PUT", "/api/v1/elements/A-9", `{"type":"application","attrs":{"name":"Geliefert"}}`, keyAuth(e.deliver)); rec.Code != 201 {
		t.Errorf("delivery after reactivating: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(e.h, "POST", "/api/auth/tenant", `{"tenant":1}`, withCookie(fresh)); rec.Code != 200 {
		t.Errorf("choose A after reactivating: %d", rec.Code)
	}
	var es []string
	e.pool.Data(1).View(func(tx store.DataTx) error {
		all, _ := tx.Elements()
		for _, x := range all {
			es = append(es, x.Key)
		}
		return nil
	})
	if !slices.Equal(es, []string{"A-1", "A-9"}) {
		t.Errorf("elements of A: %v", es)
	}
	_ = before
	if au := auditActions(t, e.pool.Data(1)); countPrefix(au, "tenant_reactivated||Alpha") != 1 || countPrefix(au, "tenant_archived") != 0 || countPrefix(au, "backup") != 0 {
		t.Errorf("log of A: %v", au)
	}
}

// TestTenantArchiveDataUnchanged: archive and reactivate leave the data of
// A exactly as they were (landscape, sources, log apart from the one entry
// of the reactivation, mirror).
func TestTenantArchiveDataUnchanged(t *testing.T) {
	e := newArchiveEnv(t)
	before := snapshotA(t, e.multiEnv)
	if r := e.step("archive", 1, ""); r.code != 200 {
		t.Fatal(r)
	}
	if r := e.step("reactivate", 1, ""); r.code != 200 {
		t.Fatal(r)
	}
	var b strings.Builder
	e.pool.Data(1).View(func(tx store.DataTx) error {
		es, _ := tx.Elements()
		rs, _ := tx.Relations()
		src, _ := tx.Sources()
		ps, _ := tx.PlanStates()
		ims, _ := tx.Imports()
		ms, _ := tx.Maintainers()
		au, _ := tx.Audit()
		us, _ := tx.Users()
		return json.NewEncoder(&b).Encode([]any{es, rs, src, ps, ims, ms, len(au) - 1, us})
	})
	if b.String() != before {
		t.Errorf("data of A changed:\n%s\n%s", before, b.String())
	}
}

// TestTenantStepCheckedUnderJobLock: if another step changes the tenant
// between the first check and the job lock, the status is checked once
// more under the lock and the step refused with the answer of a step on a
// tenant in the wrong status (archived twice, reactivated twice).
func TestTenantStepCheckedUnderJobLock(t *testing.T) {
	e := newArchiveEnv(t)
	inner := ""
	old := beforeStepJob
	t.Cleanup(func() { beforeStepJob = old })
	beforeStepJob = func(n int64) {
		if inner != "" {
			what := inner
			inner = ""
			if r := e.step(what, n, ""); r.code != 200 {
				t.Errorf("%s in between: %+v", what, r)
			}
		}
	}
	for _, c := range []struct{ step, want string }{{"archive", "Erst wieder aktivieren"}, {"reactivate", "nicht archiviert"}} {
		inner = c.step
		if r := e.step(c.step, 1, ""); r.code != 400 || !strings.Contains(r.body, c.want) {
			t.Errorf("%s after the same in between: %+v", c.step, r)
		}
	}
	if au := centralActions(t, e.multiEnv); countPrefix(au, "tenant_archived|") != 1 || countPrefix(au, "tenant_reactivated|") != 1 {
		t.Errorf("system log: %v", au)
	}
}

// TestTenantArchiveRefusals: a tenant without a file is neither archived nor
// deleted; a backup that cannot be written leaves the tenant active; the
// steps answer 400 in single mode (TestRightsPerEndpoint).
func TestTenantArchiveRefusals(t *testing.T) {
	e := newArchiveEnv(t)
	testkit.Update(t, e.central, func(tx store.Tx) error {
		_, err := accounts.CreateTenant(tx, "", "Ohne Datei", "", time.Now())
		return err
	})
	if r := e.step("archive", 3, ""); r.code != 400 || !strings.Contains(r.body, "keine Datendatei") {
		t.Errorf("without a file: %+v", r)
	}
	bd, _ := store.TenantBackupDir(e.dir, 1)
	os.MkdirAll(filepath.Dir(bd), 0o755)
	if err := os.WriteFile(bd, nil, 0o600); err != nil { // a file in place of the folder
		t.Fatal(err)
	}
	if r := e.step("archive", 1, ""); r.code != 500 || !strings.Contains(r.body, "unverändert") || e.statusOfTenant(t, 1) != model.TenantActive {
		t.Errorf("backup fails: %+v", r)
	}
	if rec := call(e.ha, "GET", "/api/state", "", nil); rec.Code != 200 {
		t.Errorf("A after the failed archiving: %d", rec.Code)
	}
}

// TestTenantDeleteHTTP: deleting is refused for an active tenant, with a wrong
// name (before the password, which is not counted) and with a wrong password;
// a failed last backup deletes nothing. Then: the last backup in
// backups/deleted with number, name and time holds the file; the file is gone;
// keys revoked and answering like any revoked key, without a word about the
// tenant; sessions in A removed; memberships ended in the system log; the name
// is free again, the number never: a new tenant after deleting the highest one
// gets a higher number. Earlier backups stay.
func TestTenantDeleteHTTP(t *testing.T) {
	e := newArchiveEnv(t)
	testkit.Update(t, e.central, func(tx store.Tx) error {
		_, err := accounts.CreateTenant(tx, "", "Gamma Süd", "", time.Now())
		return err
	})
	if err := e.pool.Check(3); err != nil { // its file
		t.Fatal(err)
	}
	if r := e.step("delete", 3, `,"name":"Gamma Süd"`); r.code != 400 || !strings.Contains(r.body, "nicht archiviert") {
		t.Errorf("delete while active: %+v", r)
	}
	if r := e.step("archive", 3, ""); r.code != 200 {
		t.Fatal(r)
	}
	if r := e.step("delete", 3, `,"name":"gamma süd"`); r.code != 400 || !strings.Contains(r.body, `"field":"name"`) {
		t.Errorf("wrong name: %+v", r)
	}
	if n := countPrefix(centralActions(t, e.multiEnv), "confirm_failed|"); n != 0 {
		t.Errorf("a wrong name counted as a failed password: %d", n)
	}
	if r := e.step("delete", 3, `,"name":"Gamma Süd","adminPassword":"falsch"`); r.code != 400 || !strings.Contains(r.body, "adminPassword") {
		t.Errorf("wrong password: %+v", r)
	}
	dd := store.DeletedBackupDir(e.dir)
	os.MkdirAll(filepath.Dir(dd), 0o755)
	os.WriteFile(dd, nil, 0o600)
	if r := e.step("delete", 3, `,"name":"Gamma Süd"`); r.code != 500 || e.statusOfTenant(t, 3) != model.TenantArchived {
		t.Errorf("last backup fails: %+v", r)
	}
	os.Remove(dd)
	file, _ := store.TenantPath(e.dir, 3)
	raw, _ := os.ReadFile(file)
	r := e.step("delete", 3, `,"name":"Gamma Süd"`)
	var ans DeleteAnswer
	if json.Unmarshal([]byte(r.body), &ans); r.code != 200 || !strings.HasPrefix(ans.Backup, "000003-gamma-sued-") {
		t.Fatalf("delete: %+v", r)
	}
	if last, _ := os.ReadFile(filepath.Join(e.dir, "backups", "deleted", ans.Backup)); !bytes.Equal(last, raw) {
		t.Error("the last backup is not the file")
	}
	if store.FileExists(file) {
		t.Error("the file is still there")
	}
	if l, _ := e.pool.Backups(3); len(l) != 1 || l[0].Kind != store.BackupArchive {
		t.Errorf("earlier backups: %v", l)
	}
	var page TenantAdminPage
	json.Unmarshal(call(e.sys, "GET", "/api/tenants", "", nil).Body.Bytes(), &page)
	if len(page.Tenants) != 2 {
		t.Errorf("list: %+v", page.Tenants)
	}
	rec := call(e.sys, "POST", "/api/tenants", `{"name":"Gamma Süd"}`, nil)
	var made TenantAdminView
	if json.Unmarshal(rec.Body.Bytes(), &made); rec.Code != 200 || made.ID != 4 {
		t.Errorf("new tenant after deleting the highest: %d %s", rec.Code, rec.Body.String())
	}
}

// TestTenantDeleteKeysAndSessions: deleting A revokes its keys (they then
// answer 401 token_revoked like any revoked key, without the tenant),
// removes the sessions in A (ada is logged out there, her session in B
// stays), ends the memberships and writes it all into the system log
// without a secret.
func TestTenantDeleteKeysAndSessions(t *testing.T) {
	e := newArchiveEnv(t)
	if r := e.step("archive", 1, ""); r.code != 200 {
		t.Fatal(r)
	}
	if r := e.step("delete", 1, `,"name":"Alpha"`); r.code != 200 {
		t.Fatal(r)
	}
	for name, key := range map[string]string{"read": e.read, "deliver": e.deliver} {
		rec := call(e.h, "GET", "/api/v1/whoami", "", keyAuth(key))
		if rec.Code != 401 || !strings.Contains(rec.Body.String(), `"code":"token_revoked"`) || strings.Contains(rec.Body.String(), "andant") {
			t.Errorf("%s key of a deleted tenant: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := call(e.ha, "GET", "/api/state", "", nil); rec.Code != 401 {
		t.Errorf("session in A: %d", rec.Code)
	}
	if rec := call(e.hb, "GET", "/api/state", "", nil); rec.Code != 200 {
		t.Errorf("session in B: %d", rec.Code)
	}
	ca := centralActions(t, e.multiEnv)
	ca = ca[slices.Index(ca, "tenant_archived|Alpha"):]
	for _, want := range []string{"tenant_archived|Alpha", "tenant_deleted|Alpha", "membership_changed|ada"} {
		if countPrefix(ca, want) != 1 {
			t.Errorf("system log without %s: %v", want, ca)
		}
	}
	if n := countPrefix(ca, "token_revoked|"); n != 2 {
		t.Errorf("%d keys revoked in the system log", n)
	}
	var all []model.AuditEntry
	testkit.View(t, e.central, func(tx store.Tx) (err error) { all, err = tx.Audit(); return err })
	for _, x := range all {
		line := fmt.Sprint(x.Object, x.Detail)
		for _, secret := range []string{testPassword, e.read, e.deliver, e.read[16:], e.deliver[16:]} {
			if strings.Contains(line, secret) {
				t.Errorf("secret in the system log: %s", line)
			}
		}
	}
	if rec := call(e.sys, "POST", "/api/tokens/update", `{"id":"x","revoke":true}`, nil); rec.Code == 500 {
		t.Errorf("tokens after deleting: %d", rec.Code)
	}
}

// TestTenantArchiveWhileRequests (-race): archiving and deleting while
// requests of A run: every answer is 200 or the 409 of the archiving
// (sessions) or a 401 after the deletion; every write confirmed with 200 is
// in the file; no request reads A after the archiving.
func TestTenantArchiveWhileRequests(t *testing.T) {
	e := newArchiveEnv(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := map[string]bool{}
	stop := make(chan struct{})
	bad := make(chan string, 64)
	for i := range 4 {
		wg.Go(func() {
			for j := 0; ; j++ {
				select {
				case <-stop:
					return
				default:
				}
				key := fmt.Sprintf("R-%d-%d", i, j)
				switch code := newElement(e.ha, key, "x"); code {
				case 200:
					mu.Lock()
					ok[key] = true
					mu.Unlock()
				case 409, 401:
				default:
					bad <- fmt.Sprintf("%s: %d", key, code)
				}
				if c := call(e.h, "PUT", "/api/v1/elements/D-"+key, `{"type":"application","attrs":{"name":"x"}}`, keyAuth(e.deliver)).Code; c != 201 && c != 409 && c != 401 {
					bad <- fmt.Sprintf("delivery %s: %d", key, c)
				}
			}
		})
	}
	time.Sleep(30 * time.Millisecond)
	r := e.step("archive", 1, "")
	file, _ := store.TenantPath(e.dir, 1)
	raw, _ := os.ReadFile(file)
	time.Sleep(30 * time.Millisecond)
	if r.code != 200 {
		t.Fatalf("archive during requests: %+v", r)
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(after, raw) {
		t.Error("written after the archiving")
	}
	if r := e.step("reactivate", 1, ""); r.code != 200 {
		t.Fatal(r)
	}
	time.Sleep(20 * time.Millisecond)
	if r := e.step("archive", 1, ""); r.code != 200 {
		t.Fatal(r)
	}
	if r := e.step("delete", 1, `,"name":"Alpha"`); r.code != 200 {
		t.Fatal(r)
	}
	close(stop)
	wg.Wait()
	close(bad)
	for b := range bad {
		t.Error(b)
	}
	var last string
	es, _ := os.ReadDir(store.DeletedBackupDir(e.dir))
	if len(es) == 1 {
		last = filepath.Join(store.DeletedBackupDir(e.dir), es[0].Name())
	}
	data, err := os.ReadFile(last)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ok) == 0 {
		t.Fatal("no write went through before the archiving")
	}
	for key := range ok {
		if !bytes.Contains(data, []byte(key)) {
			t.Errorf("write %s confirmed but not in the last backup", key)
		}
	}
}

// TestPrepareTenantsAtStart: after a restart archived and deleted tenants
// stay closed, and the file a deletion left behind is removed.
func TestPrepareTenantsAtStart(t *testing.T) {
	e := newArchiveEnv(t)
	if r := e.step("archive", 2, ""); r.code != 200 {
		t.Fatal(r)
	}
	if r := e.step("archive", 1, ""); r.code != 200 {
		t.Fatal(r)
	}
	file, _ := store.TenantPath(e.dir, 1)
	raw, _ := os.ReadFile(file)
	if r := e.step("delete", 1, `,"name":"Alpha"`); r.code != 200 {
		t.Fatal(r)
	}
	os.WriteFile(file, raw, 0o600) // as if the program had stopped before removing it
	pool := store.NewTenantFiles(e.dir, 8, store.OpenTenantRepo, TenantMirror(e.central))
	t.Cleanup(pool.Close)
	sv := NewMultiServer(e.central, pool, nil)
	if err := sv.PrepareTenants(); err != nil {
		t.Fatal(err)
	}
	if store.FileExists(file) {
		t.Error("the file of the deleted tenant is still there")
	}
	for _, n := range []int64{1, 2} {
		if err := pool.Check(n); !archivedErr(err) {
			t.Errorf("tenant %d after the start: %v", n, err)
		}
	}
}

// TestBulkExportKeepsFive: after seven bulk exports exactly the five newest
// are in the folder; the removed ones stand in the answer and in the system
// log; other files there stay. An archived tenant is exported from a copy (its
// file stays as it is, its log gets nothing), a deleted one is left out
// without a word.
func TestBulkExportKeepsFive(t *testing.T) {
	m, sys := bulkEnv(t)
	dir := filepath.Join(m.dir, store.ExportDirName)
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "notiz.txt"), []byte("x"), 0o600)
	var files []string
	var last bulkResult
	for i := range 7 {
		rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
		last = bulkResult{}
		if json.Unmarshal(rec.Body.Bytes(), &last); rec.Code != 200 {
			t.Fatalf("export %d: %d %s", i, rec.Code, rec.Body.String())
		}
		files = append(files, last.File)
		if want := max(0, len(files)-5); len(last.Removed) != min(1, want) {
			t.Errorf("export %d removed %v", i, last.Removed)
		}
	}
	got := exportFiles(t, m)
	want := append(slices.Clone(files[2:]), "notiz.txt")
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("folder: %v, want %v", got, want)
	}
	if !slices.Equal(last.Removed, files[1:2]) {
		t.Errorf("removed by the last: %v", last.Removed)
	}
	if n := countPrefix(centralActions(t, m), "export|"); n != 7 {
		t.Errorf("%d exports in the system log", n)
	}
	var details []string
	testkit.View(t, m.central, func(tx store.Tx) error {
		au, err := tx.Audit()
		for _, x := range au {
			if strings.Contains(x.Detail, "entfernt") {
				details = append(details, x.Detail)
			}
		}
		return err
	})
	if len(details) != 2 || !strings.Contains(details[1], files[1]) {
		t.Errorf("removed exports in the system log: %v", details)
	}

	// archived B from a copy, the deleted C not at all
	ex := &archiveEnv{multiEnv: m, sys: sys}
	if r := ex.step("archive", 2, ""); r.code != 200 {
		t.Fatal(r)
	}
	file, _ := store.TenantPath(m.dir, 2)
	raw, _ := os.ReadFile(file)
	logB := len(auditActions(t, store.DataOf(testkit.OpenSQLite(t, file))))
	m.pool.Check(3)
	if r := ex.step("archive", 3, ""); r.code != 200 {
		t.Fatal(r)
	}
	if r := ex.step("delete", 3, `,"name":"Größe & Söhne GmbH"`); r.code != 200 {
		t.Fatal(r)
	}
	rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
	var res bulkResult
	if json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || res.Tenants != 2 || len(res.Skipped) != 0 {
		t.Fatalf("with an archived and a deleted tenant: %d %s", rec.Code, rec.Body.String())
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(after, raw) {
		t.Error("the bulk export changed the file of the archived tenant")
	}
	if n := len(auditActions(t, store.DataOf(testkit.OpenSQLite(t, file)))); n != logB {
		t.Errorf("log of the archived tenant: %d entries, before %d", n, logB)
	}
	if strings.Contains(rec.Body.String(), "deleted") {
		t.Errorf("the deleted tenant is named: %s", rec.Body.String())
	}
}
