package server

// Accounts in multi-tenant mode: only two roles on the account, and a new
// start password only with the own password of the administrator of the
// program, a note to the account and an entry in the audit log of every tenant
// it belongs to.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestAccountRolesMultiTenant: in multi-tenant mode an account has the
// role 'none' (no system right) or 'admin' (administrator of the program);
// the roles of a tenant are refused on the account, old stored roles show
// as 'none', and 'none' on such an account changes nothing. In single mode
// everything stays as before.
func TestAccountRolesMultiTenant(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	m.person(t, "alt", model.RoleArchitect, map[int64]string{1: model.RoleArchitect}) // role stored before
	chef, _ := m.login(t, "chef", 0)
	for _, role := range []string{model.RoleArchitect, model.RoleMaintainer, model.RoleReader, ""} {
		rec := call(chef, "POST", "/api/users", `{"username":"x-`+role+`","role":"`+role+`"}`, nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "ohne Systemrecht") {
			t.Errorf("role %q on a new account: %d %s", role, rec.Code, rec.Body.String())
		}
	}
	for name, role := range map[string]string{"nina": "none", "sven": "admin"} {
		rec := call(chef, "POST", "/api/users", `{"username":"`+name+`","role":"`+role+`"}`, nil)
		var out struct{ User AccountView }
		if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || out.User.Role != role {
			t.Errorf("new account %s with %s: %d %s", name, role, rec.Code, rec.Body.String())
		}
	}
	stored := func(name string) string {
		var u *model.User
		m.sv.accounts().View(func(tx store.AccountTx) (err error) { u, err = tx.UserByName(name); return err })
		return u.Role
	}
	if stored("nina") != model.RoleReader || stored("sven") != model.RoleAdmin {
		t.Errorf("stored roles: nina %s, sven %s", stored("nina"), stored("sven"))
	}
	list := func() map[string]AccountView {
		var l []AccountView
		json.Unmarshal(call(chef, "GET", "/api/users", "", nil).Body.Bytes(), &l)
		out := map[string]AccountView{}
		for _, v := range l {
			out[v.Username] = v
		}
		return out
	}
	l := list()
	for name, want := range map[string][2]string{"alt": {"none", "ohne Systemrecht"}, "nina": {"none", "ohne Systemrecht"},
		"sven": {"admin", "Systemverwalter"}, "chef": {"admin", "Systemverwalter"}} {
		if l[name].Role != want[0] || l[name].RoleLabel != want[1] {
			t.Errorf("%s in the list: %s %q, want %s %q", name, l[name].Role, l[name].RoleLabel, want[0], want[1])
		}
	}
	id := func(name string) string { return l[name].ID }
	// 'none' on an old architect changes nothing, its sessions stay
	alt, _ := m.login(t, "alt", 1)
	if rec := call(chef, "POST", "/api/users/update", `{"id":"`+id("alt")+`","role":"none"}`, nil); rec.Code != 200 || stored("alt") != model.RoleArchitect {
		t.Errorf("none on an old architect: %d %s, stored %s", rec.Code, rec.Body.String(), stored("alt"))
	}
	if code := call(alt, "GET", "/api/state", "", nil).Code; code != 200 {
		t.Errorf("session of alt after 'none': %d", code)
	}
	for _, role := range []string{model.RoleArchitect, model.RoleMaintainer, model.RoleReader} {
		if rec := call(chef, "POST", "/api/users/update", `{"id":"`+id("nina")+`","role":"`+role+`"}`, nil); rec.Code != 400 {
			t.Errorf("change to %s: %d %s", role, rec.Code, rec.Body.String())
		}
	}
	if rec := call(chef, "POST", "/api/users/update", `{"id":"`+id("nina")+`","role":"admin"}`, nil); rec.Code != 200 || stored("nina") != model.RoleAdmin {
		t.Errorf("none -> admin: %d, stored %s", rec.Code, stored("nina"))
	}
	if rec := call(chef, "POST", "/api/users/update", `{"id":"`+id("nina")+`","role":"none"}`, nil); rec.Code != 200 || stored("nina") != model.RoleReader {
		t.Errorf("admin -> none: %d, stored %s", rec.Code, stored("nina"))
	}
	// the system log names the roles on the account
	var detail string
	m.sv.accounts().View(func(tx store.AccountTx) error {
		es, err := tx.Audit()
		for _, e := range es {
			if e.Object == "nina" {
				detail += e.Detail + " | "
			}
		}
		return err
	})
	if !strings.Contains(detail, "ohne Systemrecht") || !strings.Contains(detail, "Systemverwalter") || strings.Contains(detail, "Leser") {
		t.Errorf("system log of nina: %s", detail)
	}

	// the header bar without an active tenant names the role on the account,
	// in a tenant the role there
	if st := statusOf(t, chef); st.User.Role != "admin" || st.User.RoleLabel != "Systemverwalter" {
		t.Errorf("chef without a tenant: %+v", st.User)
	}
	if st := statusOf(t, alt); st.User.Role != model.RoleArchitect || st.User.RoleLabel != "Architekt" {
		t.Errorf("alt in tenant 1: %+v", st.User)
	}
	altFree, _ := m.login(t, "alt", 0)
	if st := statusOf(t, altFree); st.User.Role != "none" || st.User.RoleLabel != "ohne Systemrecht" {
		t.Errorf("alt without a tenant: %+v", st.User)
	}

	// single mode: the four roles as before, 'none' unknown
	f := v1Setup(t)
	adm := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)
	if rec := call(adm, "POST", "/api/users", `{"username":"arne","role":"architect"}`, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"role":"architect"`) {
		t.Errorf("single mode, architect: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/users", `{"username":"nils","role":"none"}`, nil); rec.Code != 400 {
		t.Errorf("single mode, none: %d %s", rec.Code, rec.Body.String())
	}
}

// TestStartPasswordMultiTenant: in multi-tenant mode a new start password
// needs the own password of the administrator of the program; the account
// list names the tenants of the account beforehand; the person sees a note
// after signing in until confirming it, also after choosing an own
// password; every tenant of the account gets an entry in its audit log,
// without the administrator, and no other tenant does. Single mode: as
// before, without confirmation and without a note.
func TestStartPasswordMultiTenant(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	anna := m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	chef, _ := m.login(t, "chef", 0)

	var list []AccountView
	json.Unmarshal(call(chef, "GET", "/api/users", "", nil).Body.Bytes(), &list)
	for _, v := range list {
		if v.Username == "anna" && (len(v.Tenants) != 1 || v.Tenants[0] != "Alpha") {
			t.Errorf("tenants of anna in the list: %v", v.Tenants)
		}
		if v.Username == "chef" && len(v.Tenants) != 0 {
			t.Errorf("tenants of chef in the list: %#v", v.Tenants)
		}
	}

	for body, want := range map[string]string{
		`{"id":"` + anna.ID + `","resetPassword":true}`:                          "eigenen Passwort",
		`{"id":"` + anna.ID + `","resetPassword":true,"adminPassword":"falsch"}`: "stimmt nicht",
	} {
		rec := call(chef, "POST", "/api/users/update", body, nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), want) || !strings.Contains(rec.Body.String(), `"field":"adminPassword"`) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	loginCookie(t, m.h, "anna", testPassword) // unchanged: the old password still works

	rec := call(chef, "POST", "/api/users/update", `{"id":"`+anna.ID+`","resetPassword":true,"adminPassword":"`+testPassword+`"}`, nil)
	var out struct{ Password string }
	if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || out.Password == "" {
		t.Fatalf("with confirmation: %d %s", rec.Code, rec.Body.String())
	}
	h := withCookie(loginCookie(t, m.h, "anna", out.Password))
	st := func() AuthStatus {
		var s AuthStatus
		json.Unmarshal(call(m.h, "GET", "/api/auth/status", "", h).Body.Bytes(), &s)
		return s
	}
	if s := st(); s.User == nil || s.User.PasswordResetAt == "" || !s.User.MustChangePassword {
		t.Fatalf("status after the reset: %+v", s.User)
	}
	if rec := call(m.h, "POST", "/api/auth/password", `{"oldPassword":"`+out.Password+`","newPassword":"Eigenes-Passwort-2026"}`, h); rec.Code != 200 {
		t.Fatalf("own password: %d %s", rec.Code, rec.Body.String())
	}
	if s := st(); s.User == nil || s.User.PasswordResetAt == "" {
		t.Errorf("note gone after the own password: %+v", s.User)
	}
	if rec := call(m.h, "POST", "/api/auth/reset-note", `{}`, h); rec.Code != 200 {
		t.Fatalf("confirm the note: %d %s", rec.Code, rec.Body.String())
	}
	if s := st(); s.User == nil || s.User.PasswordResetAt != "" {
		t.Errorf("note after confirming: %+v", s.User)
	}

	// audit log of the tenants: an entry in A (member), none in B
	for n, want := range map[int64]int{1: 1, 2: 0} {
		got := 0
		m.sv.tenantData(n).View(func(tx store.DataTx) error {
			es, err := tx.Audit()
			for _, e := range es {
				if e.Action == "start_password_reset" {
					got++
					if e.Object != "anna" || e.UserID != "" || !strings.Contains(e.Detail, "Startpasswort") {
						t.Errorf("entry in tenant %d: %+v", n, e)
					}
				}
			}
			return err
		})
		if got != want {
			t.Errorf("tenant %d: %d entries, want %d", n, got, want)
		}
	}

	// single mode
	f := v1Setup(t)
	adm := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)
	asUser(t, f.h, f.r, "bernd", model.RoleReader)
	var users []AccountView
	json.Unmarshal(call(adm, "GET", "/api/users", "", nil).Body.Bytes(), &users)
	for _, v := range users {
		if v.Tenants != nil {
			t.Errorf("single mode, tenants of %s: %v", v.Username, v.Tenants)
		}
		if v.Username != "bernd" {
			continue
		}
		rec := call(adm, "POST", "/api/users/update", `{"id":"`+v.ID+`","resetPassword":true}`, nil)
		if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || out.Password == "" {
			t.Fatalf("single mode without confirmation: %d %s", rec.Code, rec.Body.String())
		}
		var s AuthStatus
		json.Unmarshal(call(f.h, "GET", "/api/auth/status", "", withCookie(loginCookie(t, f.h, "bernd", out.Password))).Body.Bytes(), &s)
		if s.User == nil || s.User.PasswordResetAt != "" {
			t.Errorf("single mode, note: %+v", s.User)
		}
	}
}
