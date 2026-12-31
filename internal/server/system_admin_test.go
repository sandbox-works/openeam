package server

// The administrator of the program (central role admin) in multi-tenant mode:
// on every system endpoint he sees nothing of the landscape of a tenant they
// are not a member of (names, sources, priorities, keys) and changes no key
// there. Locking a whole service account stays allowed as an emergency stop.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// isoSystemCases are the calls of the central admin of B on all system
// endpoints, aimed at tenant A wherever an endpoint takes a key, a tenant
// or a source.
func isoSystemCases(env *isoEnv) map[string][]isoCase {
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	return map[string][]isoCase{
		"GET /api/users":            {{path: "/api/users"}},
		"POST /api/users":           {{path: "/api/users", body: `{"username":"neu-x","displayName":"Neu"}`}},
		"POST /api/users/update":    {{path: "/api/users/update", body: `{"id":"` + env.annaID + `","displayName":"Anna A."}`}},
		"GET /api/service-accounts": {{path: "/api/service-accounts"}},
		// administration of tenants: names and numbers of all tenants are the
		// data of the central file the system administrator manages
		"GET /api/tenants":         {{path: "/api/tenants"}},
		"POST /api/tenants":        {{path: "/api/tenants", body: `{"name":"Neu-X"}`}},
		"POST /api/tenants/rename": {{path: "/api/tenants/rename", body: `{"id":1,"name":"Alpha"}`}},
		// members of A: account names only, never the landscape; a change
		// of members is aimed at B (it writes into the log of the tenant)
		"GET /api/tenants/members":  {{path: "/api/tenants/members?tenant=1"}},
		"POST /api/tenants/members": {{path: "/api/tenants/members", body: `{"tenant":2,"username":"chef","role":"admin"}`}},
		// bulk creation aimed at B; the real run is in TestBulkCreate
		"POST /api/tenants/bulk/preview": {{path: "/api/tenants/bulk/preview", body: `{"csv":"Benutzername;Mandant\nchef;2"}`}},
		"POST /api/tenants/bulk":         {{path: "/api/tenants/bulk", body: `{"csv":"Benutzername;Mandant\nchef;2"}`}},
		// backups: the list of A names files only; a backup aimed at B (it
		// writes into the log of the tenant); a restore of A with an unknown
		// name changes nothing
		"GET /api/tenants/backups":  {{path: "/api/tenants/backups?tenant=1"}},
		"POST /api/tenants/backup":  {{path: "/api/tenants/backup", body: `{"tenant":2}`}},
		"POST /api/tenants/restore": {{path: "/api/tenants/restore", body: `{"tenant":1,"name":"openeam-gibt-es-nicht.db"}`}},
		// reset aimed at B with a template that does not exist: the answer
		// names nothing of A
		"POST /api/tenants/reset": {{path: "/api/tenants/reset", body: `{"tenant":2,"template":"fehlt.db","adminPassword":"` + testPassword + `"}`}},
		// templates: a template from A, where the system administrator is no
		// member, is refused without anything of A; one from B (administrator
		// there) names only file and size
		"GET /api/tenants/templates": {{path: "/api/tenants/templates"}},
		// archive, reactivate, delete aimed at B or at no tenant: refused
		// before the password, the answer names nothing of A
		"POST /api/tenants/archive": {{path: "/api/tenants/archive", body: `{"tenant":99,"adminPassword":"x"}`}},
		// check before archiving: names of the export and times, nothing of
		// the landscape of A
		"GET /api/tenants/archive-check": {{path: "/api/tenants/archive-check?tenant=1"}},
		"POST /api/tenants/reactivate":   {{path: "/api/tenants/reactivate", body: `{"tenant":2,"adminPassword":"x"}`}},
		"POST /api/tenants/delete":       {{path: "/api/tenants/delete", body: `{"tenant":2,"name":"Beta","adminPassword":"x"}`}},
		// system log: never an entry or a name of the landscape of A
		"GET /api/system/audit":              {{path: "/api/system/audit"}, {path: "/api/system/audit?size=200"}},
		"POST /api/tenants/templates":        {{path: "/api/tenants/templates", body: `{"tenant":1,"name":"aus-a"}`}, {path: "/api/tenants/templates", body: `{"tenant":2,"name":"aus-b"}`}},
		"POST /api/tenants/templates/delete": {{path: "/api/tenants/templates/delete", body: `{"name":"fehlt.db"}`}},
		// bulk export: the file goes into the folder exports, the answer names
		// only the file and the numbers
		"POST /api/tenants/export-all": {{path: "/api/tenants/export-all"}},
		"POST /api/service-accounts":   {{path: "/api/service-accounts", body: `{"username":"dienst-x"}`}},
		"POST /api/service-accounts/update": {{path: "/api/service-accounts/update",
			body: `{"id":"` + env.serviceA + `","displayName":"Dienst A neu"}`}},
		"POST /api/tokens": {
			{path: "/api/tokens", body: `{"userId":"` + env.serviceA + `","label":"x","role":"read","expires":"` + exp + `","tenant":1}`},
			{path: "/api/tokens", body: `{"userId":"` + env.serviceA + `","label":"x","role":"deliver","source":"alpha-geheim-quelle","priority":5,"expires":"` + exp + `","tenant":1}`},
		},
		"POST /api/tokens/update": {
			{path: "/api/tokens/update", body: `{"id":"` + env.keyA + `","revoke":true}`},
			{path: "/api/tokens/update", body: `{"id":"` + env.keyA + `","expires":"` + exp + `"}`},
		},
		"POST /api/tokens/source-priority": {
			{path: "/api/tokens/source-priority", body: `{"source":"alpha-geheim-quelle","priority":5,"tenant":1}`},
		},
	}
}

// tenantNamesShown are the system endpoints that may name tenant A: the
// account list (tenants of each account) and the administration of tenants.
// Nothing else of A, never its landscape.
var tenantNamesShown = map[string]bool{"GET /api/users": true, "GET /api/tenants": true, "POST /api/tenants/rename": true,
	"GET /api/system/audit": true} // the system log names the tenants it acted on

// landscapeA is snapshotA without the mirror of accounts: the landscape,
// sources, plans, imports, maintaining accounts and audit log of A.
func landscapeA(t *testing.T, m *multiEnv) string {
	t.Helper()
	var b strings.Builder
	if err := m.pool.Data(1).View(func(tx store.DataTx) error {
		es, _ := tx.Elements()
		rs, _ := tx.Relations()
		src, _ := tx.Sources()
		ps, _ := tx.PlanStates()
		ims, _ := tx.Imports()
		ms, _ := tx.Maintainers()
		au, _ := tx.Audit()
		n := 0
		for _, e := range au {
			if e.Action != "export" || e.UserID != "" { // a bulk export only notes itself
				n++
			}
		}
		return json.NewEncoder(&b).Encode([]any{es, rs, src, ps, ims, ms, n})
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// keyOfA returns the stored key of A as text (everything but nothing secret).
func keyOfA(t *testing.T, env *isoEnv) string {
	t.Helper()
	var out []byte
	env.sv.accounts().View(func(tx store.AccountTx) error {
		k, err := tx.Token(env.keyA)
		out, _ = json.Marshal(k)
		return err
	})
	return string(out)
}

// TestSystemAdminSeesNoTenantData: chef is administrator of the program and
// member only of B. No system endpoint shows them a marker of A, none
// changes the key of A or A itself, the key of A answers like an unknown
// key, a tenant they are not a member of like an unknown tenant, and the
// overview opens no data file of a foreign tenant.
func TestSystemAdminSeesNoTenantData(t *testing.T) {
	env := newIsoEnv(t)
	cases := isoSystemCases(env)
	for p := range systemRoutes {
		if len(cases[p]) == 0 {
			t.Errorf("no case of the central admin for the system endpoint %s", p)
		}
	}
	beforeA, beforeKey := landscapeA(t, env.multiEnv), keyOfA(t, env)
	for _, tenant := range []int64{0, 2} { // without and with the active tenant B
		h, _ := env.login(t, "chef", tenant)
		for p, cs := range cases {
			method, _, _ := strings.Cut(p, " ")
			for _, c := range cs {
				rec := call(h, method, c.path, c.body, nil)
				for _, mk := range isoMarkers {
					// the one exception: the account list names the tenants of
					// each account, shown before a new start password; nothing
					// else of the tenant
					if mk == `"Alpha"` && tenantNamesShown[p] {
						continue
					}
					if strings.Contains(rec.Body.String(), mk) {
						t.Errorf("%s %s shows %q of tenant A: %.300s", p, c.body, mk, rec.Body.String())
					}
				}
			}
		}
	}
	if after := keyOfA(t, env); after != beforeKey {
		t.Errorf("key of A changed:\n%s\n%s", beforeKey, after)
	}
	if after := landscapeA(t, env.multiEnv); after != beforeA {
		t.Error("tenant A changed by the central admin of B")
	}
	if n := countPrefix(auditActions(t, env.pool.Data(1)), "export||"); os.Getenv("EA_STORE") != "json" && n != 2 {
		t.Errorf("A notes %d bulk exports, want 2", n)
	}
	// the display names are central account data: the mirror of A follows them
	// at once, nothing else of A changes
	env.pool.Data(1).View(func(tx store.DataTx) error {
		if u, _ := tx.User(env.annaID); u == nil || u.DisplayName != "Anna A." {
			t.Errorf("anna in the mirror of A: %+v", u)
		}
		if u, _ := tx.User(env.serviceA); u == nil || u.DisplayName != "Dienst A neu" {
			t.Errorf("service account in the mirror of A: %+v", u)
		}
		return nil
	})

	// the key of A answers like an unknown key, tenant A like an unknown one
	h, _ := env.login(t, "chef", 0)
	same := func(name, a, b string) {
		ra, rb := call(h, "POST", "/api/tokens/update", a, nil), call(h, "POST", "/api/tokens/update", b, nil)
		if ra.Code != rb.Code || ra.Body.String() != rb.Body.String() || ra.Code == 200 {
			t.Errorf("%s: %d %s, unknown: %d %s", name, ra.Code, ra.Body.String(), rb.Code, rb.Body.String())
		}
	}
	same("revoke the key of A", `{"id":"`+env.keyA+`","revoke":true}`, `{"id":"gibtsnicht","revoke":true}`)
	exp := time.Now().AddDate(0, 4, 0).Format("2006-01-02")
	same("extend the key of A", `{"id":"`+env.keyA+`","expires":"`+exp+`"}`, `{"id":"gibtsnicht","expires":"`+exp+`"}`)
	for _, path := range []string{"/api/tokens", "/api/tokens/source-priority"} {
		body := `{"userId":"` + env.serviceA + `","label":"x","role":"read","expires":"` + exp + `","source":"alpha-geheim-quelle","priority":5,"tenant":`
		if path != "/api/tokens" {
			body = `{"source":"alpha-geheim-quelle","priority":5,"tenant":`
		}
		ra, rb := call(h, "POST", path, body+`1}`, nil), call(h, "POST", path, body+`77}`, nil)
		if ra.Code != 400 || ra.Code != rb.Code || ra.Body.String() != rb.Body.String() {
			t.Errorf("%s tenant A: %d %s, unknown tenant: %d %s", path, ra.Code, ra.Body.String(), rb.Code, rb.Body.String())
		}
	}

	// the overview: B and its keys, the central service accounts, nothing of A,
	// and only the file of B is opened
	env.pool.CloseIdle()
	var page TokenAdminPage
	rec := call(h, "GET", "/api/service-accounts", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != 200 {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	if len(page.Tenants) != 1 || page.Tenants[0].ID != 2 || !page.Tenants[0].Keys || page.Tenants[0].Sources["beta-monitor"] != 40 {
		t.Errorf("tenants in the overview: %+v", page.Tenants)
	}
	for _, k := range page.Tokens {
		if k.Tenant != 2 {
			t.Errorf("key of tenant %d in the overview: %+v", k.Tenant, k)
		}
	}
	if len(page.Tokens) != 2 {
		t.Errorf("%d keys in the overview, want the 2 of B", len(page.Tokens))
	}
	var sawA bool
	for _, a := range page.Accounts {
		if a.ID == env.serviceA {
			sawA = true
			if a.Tokens != 0 {
				t.Errorf("service account of A counts %d keys for the central admin of B", a.Tokens)
			}
		}
	}
	if !sawA {
		t.Error("the central service accounts are missing in the overview")
	}
	if open := env.pool.OpenTenants(); len(open) != 1 || open[0] != 2 {
		t.Errorf("the overview opened the data files %v, want only B", open)
	}

	// emergency stop: locking the whole service account of A stays allowed
	// (central, in the system log) and makes its keys unusable
	if rec := call(h, "POST", "/api/service-accounts/update", `{"id":"`+env.serviceA+`","active":false}`, nil); rec.Code != 200 {
		t.Fatalf("emergency stop: %d %s", rec.Code, rec.Body.String())
	}
	var k *model.APIToken
	var owner *model.User
	env.sv.accounts().View(func(tx store.AccountTx) (err error) {
		if k, err = tx.Token(env.keyA); err == nil {
			owner, err = tx.User(env.serviceA)
		}
		return err
	})
	if owner.Active || !k.RevokedAt.IsZero() {
		t.Errorf("emergency stop: service account active %v, key revoked %v", owner.Active, !k.RevokedAt.IsZero())
	}
}
