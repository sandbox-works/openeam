package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// tenantPage reads GET /api/tenants as h.
func tenantPage(t *testing.T, h http.Handler) TenantAdminPage {
	t.Helper()
	rec := call(h, "GET", "/api/tenants", "", nil)
	var p TenantAdminPage
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != 200 {
		t.Fatalf("GET /api/tenants: %d %s", rec.Code, rec.Body.String())
	}
	return p
}

// centralLog returns the system log of the central file as text.
func centralLog(t *testing.T, m *multiEnv) string {
	t.Helper()
	var b strings.Builder
	testkit.View(t, m.central, func(tx store.Tx) error {
		es, err := tx.Audit()
		for _, e := range es {
			b.WriteString(e.Action + " " + e.Object + " " + e.Detail + "\n")
		}
		return err
	})
	return b.String()
}

// TestTenantAdminList: the system administrator sees every tenant with number,
// name, members and whether its file is locked; the list opens no data file.
// Tenant administrators, other members and accounts without a system right get
// 403; single mode 400.
func TestTenantAdminList(t *testing.T) {
	m := newMultiWith(t, 8, func(open func(string, int64) (store.Repository, error)) func(string, int64) (store.Repository, error) {
		return func(path string, n int64) (store.Repository, error) {
			if n == 2 {
				return nil, errors.New("damaged")
			}
			return open(path, n)
		}
	})
	m.person(t, "chef", model.RoleAdmin, nil)
	m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleReader})
	m.person(t, "otto", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	m.pool.Check(2) // the pool finds the damaged file of Beta
	m.pool.CloseIdle()
	chef, _ := m.login(t, "chef", 0)
	p := tenantPage(t, chef)
	if len(p.Tenants) != 2 || p.Tenants[0].Name != "Alpha" || p.Tenants[0].Members != 2 || p.Tenants[0].Locked ||
		p.Tenants[1].Name != "Beta" || p.Tenants[1].Members != 1 || !p.Tenants[1].Locked || p.Templates == nil {
		t.Errorf("list: %+v", p)
	}
	if n := m.pool.OpenCount(); n != 0 {
		t.Errorf("the list opened %d data files", n)
	}
	anna, _ := m.login(t, "anna", 1)
	otto, _ := m.login(t, "otto", 1)
	for name, h := range map[string]http.Handler{"tenant admin": anna, "architect": otto} {
		for _, c := range []struct{ method, path, body string }{
			{"GET", "/api/tenants", ""}, {"POST", "/api/tenants", `{"name":"X"}`}, {"POST", "/api/tenants/rename", `{"id":1,"name":"X"}`},
		} {
			if rec := call(h, c.method, c.path, c.body, nil); rec.Code != 403 {
				t.Errorf("%s %s %s: %d %s", name, c.method, c.path, rec.Code, rec.Body.String())
			}
		}
	}
	single := &Server{repo: testkit.NewRepo(t)}
	h := asUser(t, single.Routes(), single.repo, "chef", model.RoleAdmin)
	if rec := call(h, "GET", "/api/tenants", "", nil); rec.Code != 400 {
		t.Errorf("single mode: %d %s", rec.Code, rec.Body.String())
	}
}

// TestTenantAdminCreateRename: create an empty tenant (file and mirror at
// once), a name twice (also with other case) refused, rename with old and new
// name in the system log, a name of another tenant refused.
func TestTenantAdminCreateRename(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	chef, _ := m.login(t, "chef", 0)
	rec := call(chef, "POST", "/api/tenants", `{"name":"  Gruppe   3 "}`, nil)
	var v TenantAdminView
	if json.Unmarshal(rec.Body.Bytes(), &v); rec.Code != 200 || v.ID != 3 || v.Name != "Gruppe 3" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if err := m.pool.Data(3).View(func(tx store.DataTx) error { return nil }); err != nil {
		t.Errorf("new tenant not usable: %v", err)
	}
	for _, body := range []string{`{"name":"gruppe 3"}`, `{"name":""}`, `{"name":"` + strings.Repeat("x", 81) + `"}`} {
		if rec := call(chef, "POST", "/api/tenants", body, nil); rec.Code != 400 {
			t.Errorf("create %s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	if rec := call(chef, "POST", "/api/tenants/rename", `{"id":3,"name":"Gruppe Drei"}`, nil); rec.Code != 200 {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range []struct {
		body string
		code int
	}{{`{"id":3,"name":"alpha"}`, 400}, {`{"id":9,"name":"Neu"}`, 400}, {`{"id":3,"name":" "}`, 400}} {
		if rec := call(chef, "POST", "/api/tenants/rename", c.body, nil); rec.Code != c.code {
			t.Errorf("rename %s: %d %s", c.body, rec.Code, rec.Body.String())
		}
	}
	p := tenantPage(t, chef)
	if len(p.Tenants) != 3 || p.Tenants[2].Name != "Gruppe Drei" {
		t.Errorf("after rename: %+v", p.Tenants)
	}
	log := centralLog(t, m)
	for _, want := range []string{"tenant_created Gruppe 3", "tenant_renamed Gruppe Drei", "„Gruppe 3“ → „Gruppe Drei“"} {
		if !strings.Contains(log, want) {
			t.Errorf("system log lacks %q:\n%s", want, log)
		}
	}
}

// TestTenantAdminFromTemplate (SQLite only): a tenant from a template in
// templates/ gets its landscape; a name that is no template (a path, a file
// that is not there) is refused and leaves neither tenant nor file.
func TestTenantAdminFromTemplate(t *testing.T) {
	if os.Getenv("EA_STORE") == "json" {
		t.Skip("templates are SQLite files")
	}
	m := newMulti(t)
	tpl, err := store.OpenSingle(filepath.Join(m.dir, store.TemplateDirName, "nordwind.db"))
	if err != nil {
		t.Fatal(err)
	}
	testkit.FullImportInto(t, tpl)
	tpl.Close()
	m.person(t, "chef", model.RoleAdmin, nil)
	chef, _ := m.login(t, "chef", 0)
	if p := tenantPage(t, chef); len(p.Templates) != 1 || p.Templates[0] != "nordwind.db" {
		t.Errorf("templates: %v", p.Templates)
	}
	if rec := call(chef, "POST", "/api/tenants", `{"name":"Mit Vorlage","template":"nordwind.db"}`, nil); rec.Code != 200 {
		t.Fatalf("from template: %d %s", rec.Code, rec.Body.String())
	}
	m.pool.Data(3).View(func(tx store.DataTx) error {
		if n, _ := tx.ElementCount(); n != 41 {
			t.Errorf("tenant from template: %d elements, want 41", n)
		}
		return nil
	})
	for _, tp := range []string{"../openeam.db", "fehlt.db", "../templates/nordwind.db"} {
		rec := call(chef, "POST", "/api/tenants", `{"name":"Schlecht","template":"`+tp+`"}`, nil)
		if rec.Code != 400 || strings.Contains(rec.Body.String(), m.dir) {
			t.Errorf("template %s: %d %s", tp, rec.Code, rec.Body.String())
		}
	}
	if p := tenantPage(t, chef); len(p.Tenants) != 3 {
		t.Errorf("tenants after refused templates: %d", len(p.Tenants))
	}
	if p, _ := store.TenantPath(m.dir, 4); store.FileExists(p) {
		t.Error("file left behind by a refused template")
	}
}

// tenantLog returns the audit log of tenant n as text.
func tenantLog(t *testing.T, m *multiEnv, n int64) string {
	t.Helper()
	var b strings.Builder
	if err := m.pool.Data(n).View(func(tx store.DataTx) error {
		es, err := tx.Audit()
		for _, e := range es {
			b.WriteString(e.UserID + "|" + e.Action + "|" + e.Object + "|" + e.Detail + "\n")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestTenantAdminMembers: the system administrator adds a member, changes the
// role in the tenant and ends the membership. Each change is in the system log
// and, with display name and role only, in the log of that tenant; the mirror
// follows at once; ending it ends the session in that tenant at once; the role
// on the account stays. Unknown tenant, unknown account, unknown role and a
// service account are refused and change nothing.
func TestTenantAdminMembers(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	anna := m.person(t, "anna", model.RoleReader, map[int64]string{2: model.RoleReader})
	testkit.Update(t, m.central, func(tx store.Tx) error {
		u, _ := tx.User(anna.ID)
		u.DisplayName = "Anna Beispiel"
		return tx.PutUser(u)
	})
	chef, _ := m.login(t, "chef", 0)
	set := func(n int64, user, role string) (int, string) {
		rec := call(chef, "POST", "/api/tenants/members", fmt.Sprintf(`{"tenant":%d,"username":%q,"role":%q}`, n, user, role), nil)
		return rec.Code, rec.Body.String()
	}
	members := func(n int64) []accounts.MemberView {
		rec := call(chef, "GET", fmt.Sprintf("/api/tenants/members?tenant=%d", n), "", nil)
		var out struct{ Members []accounts.MemberView }
		if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 {
			t.Fatalf("members of %d: %d %s", n, rec.Code, rec.Body.String())
		}
		return out.Members
	}
	if code, body := set(1, " Anna ", model.RoleArchitect); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	if ms := members(1); len(ms) != 1 || ms[0].Username != "anna" || ms[0].Role != model.RoleArchitect || ms[0].DisplayName != "Anna Beispiel" {
		t.Errorf("members of 1: %+v", ms)
	}
	ha, _ := m.login(t, "anna", 1)
	if st := statusOf(t, ha); st.Tenant == nil || st.Tenant.Role != model.RoleArchitect {
		t.Errorf("anna in Alpha: %+v", st.Tenant)
	}
	m.pool.Data(1).View(func(tx store.DataTx) error {
		if u, _ := tx.User(anna.ID); u == nil || u.Role != model.RoleArchitect || !u.Active {
			t.Errorf("mirror of Alpha: %+v", u)
		}
		return nil
	})
	if code, body := set(1, "anna", model.RoleReader); code != 200 {
		t.Fatalf("change: %d %s", code, body)
	}
	if st := statusOf(t, ha); st.Tenant == nil || st.Tenant.Role != model.RoleReader {
		t.Errorf("anna after the change: %+v", st.Tenant)
	}
	if code, body := set(1, "anna", "none"); code != 200 {
		t.Fatalf("end: %d %s", code, body)
	}
	if rec := call(ha, "GET", "/api/state", "", nil); rec.Code == 200 {
		t.Error("session in Alpha still works after the end of the membership")
	}
	if ms := members(1); len(ms) != 0 {
		t.Errorf("members after the end: %+v", ms)
	}
	testkit.View(t, m.central, func(tx store.Tx) error {
		if u, _ := tx.User(anna.ID); u.Role != model.RoleReader {
			t.Errorf("role on the account changed: %s", u.Role)
		}
		return nil
	})
	log := tenantLog(t, m, 1)
	if strings.Count(log, "|tenant_member|Anna Beispiel|") != 3 || strings.Contains(log, "Beta") || strings.Contains(log, "chef") {
		t.Errorf("log of Alpha:\n%s", log)
	}
	if strings.Contains(tenantLog(t, m, 2), "tenant_member") {
		t.Error("log of Beta names the change in Alpha")
	}
	alpha := 0
	for _, l := range strings.Split(centralLog(t, m), "\n") {
		if (strings.HasPrefix(l, "membership_added anna ") || strings.HasPrefix(l, "membership_changed anna ")) && strings.Contains(l, "Alpha") {
			alpha++
		}
	}
	if alpha != 3 {
		t.Errorf("%d entries about Alpha in the system log, want 3", alpha)
	}
	// refusals: nothing changes
	sa := testkit.TestUser(t, m.central, "dienst", model.RoleReader, testPassword)
	testkit.Update(t, m.central, func(tx store.Tx) error {
		u, _ := tx.User(sa.ID)
		u.Kind = model.KindService
		return tx.PutUser(u)
	})
	before := centralLog(t, m)
	for _, c := range []struct {
		n          int64
		user, role string
		want       string
	}{
		{99, "anna", model.RoleReader, "99"},
		{0, "anna", model.RoleReader, "0"},
		{1, "niemand", model.RoleReader, "niemand"},
		{1, "anna", "chef", "chef"},
		{1, "anna", "", ""},
		{1, "dienst", model.RoleReader, "dienst"},
	} {
		code, body := set(c.n, c.user, c.role)
		if code != 400 || !strings.Contains(body, c.want) {
			t.Errorf("tenant %d user %q role %q: %d %s", c.n, c.user, c.role, code, body)
		}
	}
	if rec := call(chef, "GET", "/api/tenants/members?tenant=99", "", nil); rec.Code != 400 {
		t.Errorf("members of an unknown tenant: %d", rec.Code)
	}
	if after := centralLog(t, m); after != before {
		t.Error("a refused change was logged")
	}
	if ms := members(1); len(ms) != 0 {
		t.Errorf("members after the refusals: %+v", ms)
	}
}
