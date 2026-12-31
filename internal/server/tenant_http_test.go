package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// multiEnv is a server in multi-tenant mode for tests: central file, pool
// of data files under dir/tenants, tenants 1 "Alpha" and 2 "Beta". With
// EA_STORE=json central file and data files are JSON stores.
type multiEnv struct {
	sv      *Server
	h       http.Handler
	central store.Repository
	pool    *store.TenantFiles
	dir     string
}

func newMulti(t *testing.T) *multiEnv { t.Helper(); return newMultiWith(t, 64, nil) }

// newMultiWith is newMulti with a limit of open data files and, if wrap is
// set, an opener of data files wrapped by it (tests of the pool).
func newMultiWith(t *testing.T, limit int, wrap func(open func(string, int64) (store.Repository, error)) func(string, int64) (store.Repository, error)) *multiEnv {
	t.Helper()
	dir := t.TempDir()
	var central store.Repository
	open := store.OpenTenantRepo
	if os.Getenv("EA_STORE") == "json" {
		central = store.NewJSONRepo(filepath.Join(dir, "openeam.json"))
		if err := store.ClaimRole(central, model.FileCentral, 0); err != nil {
			t.Fatal(err)
		}
		open = func(path string, n int64) (store.Repository, error) {
			r := store.NewJSONRepo(path + ".json")
			return r, store.ClaimRole(r, model.FileTenant, n)
		}
	} else {
		r, err := store.OpenCentral(filepath.Join(dir, "openeam.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		central = r
	}
	if wrap != nil {
		open = wrap(open)
	}
	pool := store.NewTenantFiles(dir, limit, open, TenantMirror(central))
	t.Cleanup(pool.Close)
	testkit.Update(t, central, func(tx store.Tx) error {
		for _, n := range []string{"Alpha", "Beta"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", testkit.Now); err != nil {
				return err
			}
		}
		return nil
	})
	sv := NewMultiServer(central, pool, nil)
	return &multiEnv{sv: sv, h: specChecked(t, sv.Routes()), central: central, pool: pool, dir: dir}
}

// person creates an account with the central role and the given
// memberships (tenant -> role).
func (m *multiEnv) person(t *testing.T, name, role string, member map[int64]string) *model.User {
	t.Helper()
	u := testkit.TestUser(t, m.central, name, role, testPassword)
	for n, r := range member {
		m.setMember(t, n, name, r)
	}
	return u
}

func (m *multiEnv) setMember(t *testing.T, n int64, name, role string) {
	t.Helper()
	testkit.Update(t, m.central, func(tx store.Tx) error {
		_, err := accounts.SetMembership(tx, "", n, name, role, "", time.Now())
		return err
	})
}

// login logs in and, with n > 0, chooses tenant n; the handler sends the
// cookie and, like the UI, the check value of the chosen tenant.
func (m *multiEnv) login(t *testing.T, name string, n int64) (http.Handler, *http.Cookie) {
	t.Helper()
	c := loginCookie(t, m.h, name, testPassword)
	if n > 0 {
		if rec := call(m.h, "POST", "/api/auth/tenant", `{"tenant":`+strconv.FormatInt(n, 10)+`}`, withCookie(c)); rec.Code != 200 {
			t.Fatalf("%s chooses %d: %d %s", name, n, rec.Code, rec.Body.String())
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(c)
		if n > 0 && r.Header.Get(TenantHeader) == "" {
			r.Header.Set(TenantHeader, strconv.FormatInt(n, 10))
		}
		m.h.ServeHTTP(w, r)
	}), c
}

func statusOf(t *testing.T, h http.Handler) AuthStatus {
	t.Helper()
	rec := call(h, "GET", "/api/auth/status", "", nil)
	var st AuthStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func newElement(h http.Handler, key, name string) int {
	return call(h, "POST", "/api/manual/element", `{"type":"`+model.TypeApplication+`","key":"`+key+`","name":"`+name+`"}`, nil).Code
}

// TestTenantChoice: after login no tenant is active and only the own
// account is reachable; a tenant is chosen only as a member; the role
// there decides; data stay in their tenant.
func TestTenantChoice(t *testing.T) {
	m := newMulti(t)
	m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleArchitect, 2: model.RoleReader})
	c := loginCookie(t, m.h, "anna", testPassword)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.AddCookie(c); m.h.ServeHTTP(w, r) })
	st := statusOf(t, h)
	if !st.MultiTenant || len(st.Tenants) != 2 || st.Tenant != nil || len(st.Rights) != 1 || st.Rights[0] != accounts.ActOwnPassword {
		t.Fatalf("status after login: %+v", st)
	}
	if rec := call(h, "GET", "/api/state", "", nil); rec.Code != 403 || !strings.Contains(rec.Body.String(), "chooseTenant") {
		t.Errorf("state without tenant: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "POST", "/api/auth/tenant", `{"tenant":3}`, nil); rec.Code != 400 {
		t.Errorf("tenant without membership: %d", rec.Code)
	}
	rec := call(h, "POST", "/api/auth/tenant", `{"tenant":1}`, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
		t.Fatal(rec.Code, err)
	}
	if st.Tenant == nil || st.Tenant.Name != "Alpha" || st.User.Role != model.RoleArchitect || !containsAction(st.Rights, accounts.ActEditElement) {
		t.Errorf("status in Alpha: %+v %+v", st.Tenant, st.Rights)
	}
	if code := newElement(h, "A-1", "Nur in Alpha"); code != 200 {
		t.Fatalf("create in Alpha: %d", code)
	}
	call(h, "POST", "/api/auth/tenant", `{"tenant":2}`, nil)
	if st := statusOf(t, h); st.Tenant == nil || st.Tenant.ID != 2 || containsAction(st.Rights, accounts.ActEditElement) || st.LastTenant != 2 {
		t.Errorf("status in Beta: %+v", st)
	}
	if code := newElement(h, "B-1", "x"); code != 403 {
		t.Errorf("reader in Beta creates: %d", code)
	}
	if body := call(h, "GET", "/api/state", "", nil).Body.String(); strings.Contains(body, "Nur in Alpha") {
		t.Error("element of Alpha in Beta")
	}
	// check value of another tab: 409 without reading or writing
	for _, req := range [][2]string{{"GET", "/api/state"}, {"POST", "/api/manual/element"}} {
		rec := call(h, req[0], req[1], `{"type":"`+model.TypeApplication+`","key":"X-1","name":"x"}`, func(r *http.Request) { r.Header.Set(TenantHeader, "1") })
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), "tenantChanged") {
			t.Errorf("%s with old check value: %d %s", req[1], rec.Code, rec.Body.String())
		}
	}
	if err := m.pool.Data(1).View(func(tx store.DataTx) error {
		if e, _ := tx.Element("X-1"); e != nil {
			t.Error("written despite 409")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func containsAction(l []accounts.Action, a accounts.Action) bool {
	for _, x := range l {
		if x == a {
			return true
		}
	}
	return false
}

// TestMembershipCheckedEveryRequest: a change of the membership takes effect
// with the next request, without logging out.
func TestMembershipCheckedEveryRequest(t *testing.T) {
	m := newMulti(t)
	m.person(t, "bert", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	h, _ := m.login(t, "bert", 1)
	if code := newElement(h, "A-1", "a"); code != 200 {
		t.Fatalf("architect creates: %d", code)
	}
	m.setMember(t, 1, "bert", model.RoleReader) // role lowered
	if code := newElement(h, "A-2", "b"); code != 403 {
		t.Errorf("after the change to reader: %d", code)
	}
	testkit.Update(t, m.central, func(tx store.Tx) error { // membership gone, session left
		u, _ := tx.UserByName("bert")
		return tx.DeleteMembership(1, u.ID)
	})
	if rec := call(h, "GET", "/api/state", "", nil); rec.Code != 403 || !strings.Contains(rec.Body.String(), "chooseTenant") {
		t.Errorf("without membership: %d %s", rec.Code, rec.Body.String())
	}
	m.setMember(t, 1, "bert", model.RoleReader)
	h, _ = m.login(t, "bert", 1)
	m.setMember(t, 1, "bert", accounts.RoleNone) // ends membership and session
	if rec := call(h, "GET", "/api/state", "", nil); rec.Code != 401 {
		t.Errorf("after role none: %d", rec.Code)
	}
}

// TestSystemRoutesCentralAdminOnly: account management only with the role
// admin on the account, never with admin in a tenant; the central admin needs
// no tenant for it but gets no landscape without membership.
func TestSystemRoutesCentralAdminOnly(t *testing.T) {
	m := newMulti(t)
	m.person(t, "tina", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "chef", model.RoleAdmin, nil)
	tina, _ := m.login(t, "tina", 1)
	if st := statusOf(t, tina); containsAction(st.Rights, accounts.ActManageUsers) || !containsAction(st.Rights, accounts.ActSetPriority) {
		t.Errorf("rights of the tenant admin: %v", st.Rights)
	}
	for p := range systemRoutes {
		method, path, _ := strings.Cut(p, " ")
		if rec := call(tina, method, path, "{}", nil); rec.Code != 403 {
			t.Errorf("tenant admin %s: %d", p, rec.Code)
		}
	}
	chef, _ := m.login(t, "chef", 0)
	if rec := call(chef, "GET", "/api/users", "", nil); rec.Code != 200 {
		t.Errorf("central admin, accounts: %d", rec.Code)
	}
	if rec := call(chef, "GET", "/api/state", "", nil); rec.Code != 403 {
		t.Errorf("central admin without membership, state: %d", rec.Code)
	}
	if st := statusOf(t, chef); !containsAction(st.Rights, accounts.ActManageUsers) || containsAction(st.Rights, accounts.ActView) {
		t.Errorf("rights of the central admin: %v", st.Rights)
	}
}

// TestTenantKey: a delivery key belongs to its tenant; its new source gets the
// priority in that tenant only; if storing the key fails, no priority remains;
// the key reads and writes only its tenant, and its service account is in the
// mirror of that tenant only.
func TestTenantKey(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin})
	chef, _ := m.login(t, "chef", 0)
	rec := call(chef, "POST", "/api/service-accounts", `{"username":"monitor","displayName":"Monitor"}`, nil)
	var sa struct{ ID string }
	if json.Unmarshal(rec.Body.Bytes(), &sa); rec.Code != 200 {
		t.Fatalf("service account: %d %s", rec.Code, rec.Body.String())
	}
	body := `{"userId":"` + sa.ID + `","label":"Lieferung","role":"deliver","source":"monitoring","priority":40,"expires":"` +
		time.Now().AddDate(0, 6, 0).Format("2006-01-02") + `","tenant":1}`
	sources := func(n int64) map[string]int {
		var p map[string]int
		m.pool.Data(n).View(func(tx store.DataTx) (err error) { p, err = tx.Sources(); return err })
		return p
	}
	failKeyStore = func() error { return errors.New("central file failed") }
	rec = call(chef, "POST", "/api/tokens", body, nil)
	failKeyStore = nil
	if rec.Code == 200 {
		t.Fatal("key created despite the failure")
	}
	if p := sources(1); len(p) != 0 {
		t.Errorf("priority left behind after the failure: %v", p)
	}
	if rec := call(chef, "POST", "/api/tokens", strings.Replace(body, `"tenant":1`, `"tenant":7`, 1), nil); rec.Code != 400 {
		t.Errorf("unknown tenant: %d", rec.Code)
	}
	rec = call(chef, "POST", "/api/tokens", body, nil)
	var key struct{ Key string }
	if json.Unmarshal(rec.Body.Bytes(), &key); rec.Code != 200 || key.Key == "" {
		t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
	}
	if p1, p2 := sources(1), sources(2); p1["monitoring"] != 40 || len(p2) != 0 {
		t.Errorf("priorities: Alpha %v, Beta %v", p1, p2)
	}
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key.Key) }
	rec = call(m.h, "PUT", "/api/v1/elements/A-9", `{"type":"application","attrs":{"name":"Geliefert"}}`, bearer)
	if rec.Code != 201 {
		t.Fatalf("delivery: %d %s", rec.Code, rec.Body.String())
	}
	for n, want := range map[int64]bool{1: true, 2: false} {
		m.pool.Data(n).View(func(tx store.DataTx) error {
			e, _ := tx.Element("A-9")
			u, _ := tx.User(sa.ID)
			if (e != nil) != want || (u != nil) != want {
				t.Errorf("tenant %d: element %v, service account in the mirror %v", n, e != nil, u != nil)
			}
			return nil
		})
	}
	if rec := call(m.h, "GET", "/api/v1/elements", "", func(r *http.Request) { bearer(r); r.Header.Set(TenantHeader, "2") }); rec.Code != 409 {
		t.Errorf("key with the check value of another tenant: %d", rec.Code)
	}
	var page TokenAdminPage
	rec = call(chef, "GET", "/api/service-accounts", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &page); len(page.Tenants) != 1 || page.Tenants[0].Sources["monitoring"] != 40 || page.Tokens[0].Tenant != 1 || page.Tokens[0].NoPriority {
		t.Errorf("overview: %+v", page)
	}
}

// TestMirrorWithoutSecrets: the data file of a tenant holds its members
// with their role there, never a password hash; the names list for
// 'Maintaining accounts' shows only members.
func TestMirrorWithoutSecrets(t *testing.T) {
	m := newMulti(t)
	m.person(t, "pia", model.RoleReader, map[int64]string{1: model.RoleMaintainer})
	m.person(t, "otto", model.RoleAdmin, map[int64]string{2: model.RoleArchitect})
	m.person(t, "arne", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	h, _ := m.login(t, "arne", 1)
	var names []PersonName
	rec := call(h, "GET", "/api/users/names", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &names); rec.Code != 200 || len(names) != 2 {
		t.Fatalf("names: %d %s", rec.Code, rec.Body.String())
	}
	for _, n := range names {
		if n.Username == "otto" {
			t.Error("member of Beta in the list of Alpha")
		}
		if n.Username == "pia" && n.Role != model.RoleMaintainer {
			t.Errorf("role in the mirror: %+v", n)
		}
	}
	m.pool.Data(1).View(func(tx store.DataTx) error {
		us, _ := tx.Users()
		for _, u := range us {
			if u.PasswordHash != "" {
				t.Errorf("hash of %s in the data file", u.Username)
			}
		}
		return nil
	})
}

// TestOnlyOwnMemberships: the status lists only the tenants the account is
// a member of, even if other accounts are members elsewhere; another
// tenant cannot be chosen. The choice page shows only this list (static
// check in TestTenantUI: showTenantChoice reads ME.tenants).
func TestOnlyOwnMemberships(t *testing.T) {
	m := newMulti(t)
	m.person(t, "tina", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	m.person(t, "otto", model.RoleReader, map[int64]string{2: model.RoleReader})
	h, _ := m.login(t, "tina", 0)
	st := statusOf(t, h)
	if len(st.Tenants) != 1 || st.Tenants[0].ID != 1 || st.Tenants[0].Name != "Alpha" {
		t.Fatalf("tenants of tina: %+v", st.Tenants)
	}
	if body := call(h, "GET", "/api/auth/status", "", nil).Body.String(); strings.Contains(body, "Beta") {
		t.Errorf("status names Beta: %s", body)
	}
	if rec := call(h, "POST", "/api/auth/tenant", `{"tenant":2}`, nil); rec.Code != 400 || strings.Contains(rec.Body.String(), "Beta") {
		t.Errorf("choosing Beta: %d %s", rec.Code, rec.Body.String())
	}
	o, _ := m.login(t, "otto", 0)
	if st := statusOf(t, o); len(st.Tenants) != 1 || st.Tenants[0].ID != 2 {
		t.Errorf("tenants of otto: %+v", st.Tenants)
	}
}

// TestKeyOnlyWhereAdmin: a key (and the priority of its source) only for a
// tenant where the account is a member with the role administrator; an
// unknown tenant, a tenant without membership and one with another role
// get the same answer, which names no other tenant.
func TestKeyOnlyWhereAdmin(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin})
	chef, _ := m.login(t, "chef", 0)
	rec := call(chef, "POST", "/api/service-accounts", `{"username":"monitor"}`, nil)
	var sa struct{ ID string }
	if json.Unmarshal(rec.Body.Bytes(), &sa); rec.Code != 200 {
		t.Fatalf("service account: %d %s", rec.Code, rec.Body.String())
	}
	key := func(tenant string) *httptest.ResponseRecorder {
		return call(chef, "POST", "/api/tokens", `{"userId":"`+sa.ID+`","label":"k`+tenant+`","role":"deliver","source":"mon","priority":40,"expires":"`+
			time.Now().AddDate(0, 6, 0).Format("2006-01-02")+`","tenant":`+tenant+`}`, nil)
	}
	var answers []string
	for _, tenant := range []string{"2", "9", "0"} { // no membership, unknown, none chosen
		rec := key(tenant)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"tenant"`) {
			t.Errorf("key for tenant %s: %d %s", tenant, rec.Code, rec.Body.String())
		}
		answers = append(answers, rec.Body.String())
	}
	m.setMember(t, 2, "chef", model.RoleArchitect) // member, but not administrator
	answers = append(answers, key("2").Body.String())
	for _, a := range answers {
		if a != answers[0] || strings.Contains(a, "Beta") || strings.Contains(a, "Alpha") {
			t.Errorf("answers differ or name a tenant: %s / %s", a, answers[0])
		}
	}
	if rec := call(chef, "POST", "/api/tokens/source-priority", `{"source":"mon","priority":5,"tenant":2}`, nil); rec.Code != 400 {
		t.Errorf("priority in tenant 2: %d %s", rec.Code, rec.Body.String())
	}
	m.pool.Data(2).View(func(tx store.DataTx) error {
		if p, _ := tx.Sources(); len(p) != 0 {
			t.Errorf("priority in tenant 2 after the refusals: %v", p)
		}
		return nil
	})
	if rec := key("1"); rec.Code != 200 {
		t.Errorf("key in tenant 1 (administrator): %d %s", rec.Code, rec.Body.String())
	}
	// in tenant 1 the priority endpoint passes the checks of account and
	// tenant (it once gave 403 always in multi-tenant mode) and reaches the
	// rule of the source: priority already set with the key
	if rec := call(chef, "POST", "/api/tokens/source-priority", `{"source":"mon","priority":5,"tenant":1}`, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"source"`) {
		t.Errorf("priority in tenant 1: %d %s", rec.Code, rec.Body.String())
	}
	var page TokenAdminPage
	json.Unmarshal(call(chef, "GET", "/api/service-accounts", "", nil).Body.Bytes(), &page)
	for _, ts := range page.Tenants {
		if ts.Keys != (ts.ID == 1) {
			t.Errorf("tenant %d offered for keys: %v", ts.ID, ts.Keys)
		}
	}
}

// isSystemRoute says whether p is an endpoint of the whole installation.
func isSystemRoute(p string) bool { _, ok := systemRoutes[p]; return ok }

// TestSystemRoutesRights: every system endpoint is in routeRights, and its
// central right is the one there unless systemRightDiffers names it; such an
// exception really differs.
func TestSystemRoutesRights(t *testing.T) {
	for p, act := range systemRoutes {
		single, known := routeRights[p]
		switch {
		case !known:
			t.Errorf("%s: system endpoint without an entry in routeRights", p)
		case systemRightDiffers[p] && single == act:
			t.Errorf("%s: listed as exception but the same right %s", p, act)
		case !systemRightDiffers[p] && single != act:
			t.Errorf("%s: %s in multi-tenant mode, %s in routeRights, not listed in systemRightDiffers", p, act, single)
		}
		if !accounts.SystemActions[act] {
			t.Errorf("%s: %s is no system right", p, act)
		}
	}
	for p := range systemRightDiffers {
		if !isSystemRoute(p) {
			t.Errorf("%s: exception without a system endpoint", p)
		}
	}
}
