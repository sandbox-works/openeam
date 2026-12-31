package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestSystemAuditPage: the system administrator reads the system log with
// filter and pages: who did what when with accounts, tenants and sign-ins; it
// never holds an entry, a name or a value of the landscape of a tenant, nor a
// password or hash; the filter offers only the kinds of the system log;
// administrators, maintainers and readers of a tenant get 403, and in single
// mode it does not exist (400).
func TestSystemAuditPage(t *testing.T) {
	m := newMulti(t)
	m.person(t, "sys", model.RoleAdmin, nil)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	ha, _ := m.login(t, "ada", 1)
	if code := newElement(ha, "A-77", "Fach-Marke-77"); code != 200 {
		t.Fatal(code)
	}
	call(ha, "POST", "/api/plans", `{"name":"Plan-Marke-77","date":"2027-01-01"}`, nil)
	sys, _ := m.login(t, "sys", 0)
	if rec := call(sys, "POST", "/api/tenants", `{"name":"Gamma"}`, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	// an entry about a key of A (written by the administrator of A when the
	// key is made): label and source belong to A
	testkit.Update(t, m.central, func(tx store.Tx) error {
		return tx.AddAudit(accounts.AuditEntry(time.Now(), "", "token_created", "„Schlüssel-Marke-77“ (eak_X)", lang.NewMsg("audit.details", "items", "Quelle-Marke-77"), ""))
	})

	rec := call(sys, "GET", "/api/system/audit?size=200", "", nil)
	var page accounts.AuditPage
	if json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != 200 {
		t.Fatalf("system log: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, bad := range []string{"Fach-Marke-77", "Plan-Marke-77", "A-77", "Schlüssel-Marke-77", "Quelle-Marke-77", testPassword, "pbkdf2", "secretHash", "passwordHash"} {
		if strings.Contains(body, bad) {
			t.Errorf("system log names %q", bad)
		}
	}
	kinds := map[string]int{}
	for _, e := range page.Entries {
		kinds[e.Action]++
		if e.Action == "login" && e.Username == "" {
			t.Errorf("sign-in without who: %+v", e)
		}
		if e.Action == "token_created" && (e.Object != "Zugangsschlüssel (Einzelheiten nicht angezeigt)" || e.Detail != "" || e.Time.IsZero()) {
			t.Errorf("entry about a key: %+v", e)
		}
	}
	if kinds["token_created"] != 1 || kinds["login"] < 2 || kinds["tenant_created"] < 1 || kinds["element_created"] != 0 || kinds["plan_created"] != 0 {
		t.Errorf("kinds in the system log: %v", kinds)
	}
	if len(page.Actions) != len(accounts.SystemAuditActions) {
		t.Errorf("filter offers %d kinds, want %d", len(page.Actions), len(accounts.SystemAuditActions))
	}

	rec = call(sys, "GET", "/api/system/audit?action=tenant_created", "", nil)
	page = accounts.AuditPage{}
	json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page.Entries) == 0 {
		t.Error("filter by kind: nothing")
	}
	for _, e := range page.Entries {
		if e.Action != "tenant_created" || (e.Object == "Gamma" && e.Username != "sys") {
			t.Errorf("filter by kind: %+v", e)
		}
	}
	rec = call(sys, "GET", "/api/system/audit?size=1&page=2", "", nil)
	page = accounts.AuditPage{}
	if json.Unmarshal(rec.Body.Bytes(), &page); len(page.Entries) != 1 || page.Pages < 2 {
		t.Errorf("pages: %d entries, %d pages", len(page.Entries), page.Pages)
	}
	if rec := call(sys, "GET", "/api/system/audit?from=gestern", "", nil); rec.Code != 400 {
		t.Errorf("bad date: %d", rec.Code)
	}
	for _, role := range []string{model.RoleAdmin, model.RoleMaintainer, model.RoleReader} {
		name := "x-" + role
		m.person(t, name, model.RoleReader, map[int64]string{1: role})
		h, _ := m.login(t, name, 1)
		if rec := call(h, "GET", "/api/system/audit", "", nil); rec.Code != 403 {
			t.Errorf("%s of A: %d", role, rec.Code)
		}
	}

	single := loggedIn(t, &Server{repo: testkit.NewRepo(t)}, model.RoleAdmin)
	if rec := call(single, "GET", "/api/system/audit", "", nil); rec.Code != 400 {
		t.Errorf("single mode: %d", rec.Code)
	}
}

// TestMembershipKindsInSystemLog: adding a member in the UI and changing
// the role are two kinds in the system log, both offered by its filter,
// each found only under its own kind and named in the language of the page.
func TestMembershipKindsInSystemLog(t *testing.T) {
	m := newMulti(t)
	m.person(t, "sys", model.RoleAdmin, nil)
	m.person(t, "anna", model.RoleReader, nil)
	sys, _ := m.login(t, "sys", 0)
	for _, role := range []string{model.RoleReader, model.RoleArchitect} {
		if rec := call(sys, "POST", "/api/tenants/members", `{"tenant":1,"username":"anna","role":"`+role+`"}`, nil); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
	for lng, want := range map[string]map[string]string{
		"de": {"membership_added": "Mitglied hinzugefügt", "membership_changed": "Mitgliedschaft geändert"},
		"en": {"membership_added": "Member added", "membership_changed": "Membership changed"},
	} {
		for kind, label := range want {
			rec := call(sys, "GET", "/api/system/audit?action="+kind, "", func(r *http.Request) { r.Header.Set("Accept-Language", lng) })
			var page accounts.AuditPage
			if json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != 200 {
				t.Fatalf("%s: %d %s", kind, rec.Code, rec.Body.String())
			}
			n := 0
			for _, e := range page.Entries {
				if e.Action != kind {
					t.Errorf("%s: entry of kind %s", kind, e.Action)
				}
				if e.Object == "anna" {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%s: %d entries about anna, want 1", kind, n)
			}
			offered := ""
			for _, a := range page.Actions {
				if a.ID == kind {
					offered = a.Label
				}
			}
			if offered != label {
				t.Errorf("%s, %s: filter offers %q, want %q", lng, kind, offered, label)
			}
		}
	}
}
