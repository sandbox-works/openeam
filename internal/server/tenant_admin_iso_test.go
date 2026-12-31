package server

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// tenantAdminCases are the calls on every endpoint of the administration of
// tenants, aimed at tenant A. A new endpoint under /api/tenants without a case
// here makes TestTenantAdminRoles red.
func tenantAdminCases() map[string][]isoCase {
	return map[string][]isoCase{
		"GET /api/tenants":  {{path: "/api/tenants"}},
		"POST /api/tenants": {{path: "/api/tenants", body: `{"name":"Neu-Iso"}`}},
		"POST /api/tenants/rename": {
			{path: "/api/tenants/rename", body: `{"id":1,"name":"Alpha neu"}`},
			{path: "/api/tenants/rename", body: `{"id":2,"name":"Beta neu"}`},
		},
		"GET /api/tenants/members": {{path: "/api/tenants/members?tenant=1"}, {path: "/api/tenants/members?tenant=2"}},
		"POST /api/tenants/members": {
			{path: "/api/tenants/members", body: `{"tenant":1,"username":"beate","role":"admin"}`},
			{path: "/api/tenants/members", body: `{"tenant":1,"username":"anna","role":"none"}`},
		},
		"POST /api/tenants/bulk/preview": {{path: "/api/tenants/bulk/preview", body: `{"csv":"Benutzername;Mandant;Rolle\nneu-iso;1;Leser\nbeate;Alpha;"}`}},
		// without a check value: 400 for the system administrator; the run
		// with preview and password is TestBulkCreate
		"POST /api/tenants/bulk": {{path: "/api/tenants/bulk", body: `{"csv":"Benutzername;Mandant\nneu-iso;1","adminPassword":"` + testPassword + `"}`, code: 400}},
		// backups: the list and a backup of A; a restore with an unknown name
		// (the real run is in TestTenantBackupBySystemAdmin)
		"GET /api/tenants/backups":  {{path: "/api/tenants/backups?tenant=1"}},
		"POST /api/tenants/backup":  {{path: "/api/tenants/backup", body: `{"tenant":1}`, code: backupCodeOfA()}},
		"POST /api/tenants/restore": {{path: "/api/tenants/restore", body: `{"tenant":1,"name":"openeam-gibt-es-nicht.db"}`, code: 400}},
		// reset with a template that does not exist: 400, nothing changed (the
		// real run is in TestTenantResetHTTP)
		"POST /api/tenants/reset": {{path: "/api/tenants/reset", body: `{"tenant":1,"template":"fehlt.db","adminPassword":"` + testPassword + `"}`, code: 400}},
		// templates: the list; a template of A by a system administrator
		// without the role administrator in A is refused; an unknown template
		// is not deleted (the real runs are in TestTenantTemplatesHTTP)
		"GET /api/tenants/templates": {{path: "/api/tenants/templates"}},
		// archive, reactivate, delete: refused before the password, nothing
		// changed (the real runs are in TestTenantArchiveHTTP)
		"POST /api/tenants/archive": {{path: "/api/tenants/archive", body: `{"tenant":99,"adminPassword":"x"}`, code: 400}},
		// check before archiving: only reads (the real runs are in TestArchiveCheck)
		"GET /api/tenants/archive-check": {{path: "/api/tenants/archive-check?tenant=1"}},
		"POST /api/tenants/reactivate":   {{path: "/api/tenants/reactivate", body: `{"tenant":1,"adminPassword":"x"}`, code: 400}},
		"POST /api/tenants/delete":       {{path: "/api/tenants/delete", body: `{"tenant":1,"name":"Alpha","adminPassword":"x"}`, code: 400}},
		// system log: the central file only (TestSystemAuditPage)
		"GET /api/system/audit":              {{path: "/api/system/audit"}, {path: "/api/system/audit?action=tenant_created"}},
		"POST /api/tenants/templates":        {{path: "/api/tenants/templates", body: `{"tenant":1,"name":"aus-a"}`, code: 400}},
		"POST /api/tenants/templates/delete": {{path: "/api/tenants/templates/delete", body: `{"name":"fehlt.db"}`, code: 400}},
		// bulk export: 200, or 409 with the JSON store of the tests (no tenant
		// has a file); the real run is in TestBulkExport
		"POST /api/tenants/export-all": {{path: "/api/tenants/export-all", code: bulkCode()}},
	}
}

// bulkCode is the status of a bulk export by the system administrator:
// 200, or 409 with the JSON store of the tests (no tenant has a file).
func bulkCode() int {
	if os.Getenv("EA_STORE") == "json" {
		return 409
	}
	return 200
}

// backupCodeOfA is the status of a backup of A by the system administrator:
// 200, or 400 with the JSON store of the tests (no file).
func backupCodeOfA() int {
	if os.Getenv("EA_STORE") == "json" {
		return 400
	}
	return 200
}

// centralAdminData returns tenants, memberships and the roles of all
// accounts in the central file as text.
func centralAdminData(t *testing.T, m *multiEnv) string {
	t.Helper()
	var b strings.Builder
	testkit.View(t, m.central, func(tx store.Tx) error {
		ts, _ := tx.Tenants()
		us, _ := tx.Users()
		var all []any
		for _, tn := range ts {
			ms, _ := tx.Members(tn.ID)
			all = append(all, tn, ms)
		}
		for _, u := range us {
			all = append(all, u.Username, u.Role, u.Active)
		}
		return json.NewEncoder(&b).Encode(all)
	})
	return b.String()
}

// landscapeOnlyA is landscapeA without the audit log (a change of members
// writes one entry there, nothing else).
func landscapeOnlyA(t *testing.T, m *multiEnv) string {
	t.Helper()
	var b strings.Builder
	m.pool.Data(1).View(func(tx store.DataTx) error {
		es, _ := tx.Elements()
		rs, _ := tx.Relations()
		src, _ := tx.Sources()
		ps, _ := tx.PlanStates()
		ims, _ := tx.Imports()
		mt, _ := tx.Maintainers()
		return json.NewEncoder(&b).Encode([]any{es, rs, src, ps, ims, mt})
	})
	return b.String()
}

// TestTenantAdminRoles: the administrator of a tenant, a maintainer and a
// reader of A call every endpoint of the administration of tenants: 403
// everywhere, no data of a tenant in any answer, nothing changed in the
// central file or in A. A system administrator who is member nowhere sees
// names, numbers and members (the data of the central file) and may change
// them, but no answer shows anything of the landscape of A, and the landscape
// of A stays as it was.
func TestTenantAdminRoles(t *testing.T) {
	env := newIsoEnv(t)
	m := env.multiEnv
	cases := tenantAdminCases()
	for p := range systemRoutes {
		if strings.Contains(p, " /api/tenants") && len(cases[p]) == 0 {
			t.Errorf("no case for %s in tenantAdminCases", p)
		}
	}
	m.person(t, "pia", model.RoleReader, map[int64]string{1: model.RoleMaintainer})
	m.person(t, "lea", model.RoleReader, map[int64]string{1: model.RoleReader})
	m.person(t, "sys", model.RoleAdmin, nil)
	landscapeMarkers := []string{}
	for _, mk := range isoMarkers {
		if mk != `"Alpha"` {
			landscapeMarkers = append(landscapeMarkers, mk)
		}
	}
	beforeCentral, beforeA := centralAdminData(t, m), landscapeA(t, m)
	for _, who := range []string{"anna", "pia", "lea"} {
		h, _ := m.login(t, who, 1)
		for p, cs := range cases {
			method, _, _ := strings.Cut(p, " ")
			for _, c := range cs {
				rec := call(h, method, c.path, c.body, nil)
				if rec.Code != 403 {
					t.Errorf("%s: %s %s: %d %s", who, p, c.body, rec.Code, rec.Body.String())
				}
				for _, mk := range append(landscapeMarkers, `"Alpha"`, "Beta", "beate") {
					if strings.Contains(rec.Body.String(), mk) {
						t.Errorf("%s: %s shows %q", who, p, mk)
					}
				}
			}
		}
		// also without an active tenant: the role in a tenant gives no system right
		h0, _ := m.login(t, who, 0)
		if rec := call(h0, "GET", "/api/tenants", "", nil); rec.Code != 403 {
			t.Errorf("%s without a tenant: %d", who, rec.Code)
		}
	}
	if after := centralAdminData(t, m); after != beforeCentral {
		t.Errorf("central file changed by members of A:\n%s\n%s", beforeCentral, after)
	}
	if after := landscapeA(t, m); after != beforeA {
		t.Error("A changed by members of A")
	}

	beforeA = landscapeOnlyA(t, m)
	sys, _ := m.login(t, "sys", 0)
	for p, cs := range cases {
		method, _, _ := strings.Cut(p, " ")
		for _, c := range cs {
			rec := call(sys, method, c.path, c.body, nil)
			if want := cmp.Or(c.code, 200); rec.Code != want {
				t.Errorf("system administrator: %s %s: %d %s", p, c.body, rec.Code, rec.Body.String())
			}
			for _, mk := range landscapeMarkers {
				if strings.Contains(rec.Body.String(), mk) {
					t.Errorf("system administrator: %s shows %q of the landscape of A: %.300s", p, mk, rec.Body.String())
				}
			}
		}
	}
	if after := landscapeOnlyA(t, m); after != beforeA {
		t.Error("landscape of A changed by the administration of tenants")
	}
	// still member nowhere: the administration does not open A for sys
	if rec := call(sys, "POST", "/api/auth/tenant", `{"tenant":1}`, nil); rec.Code != 400 {
		t.Errorf("sys chooses A: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(sys, "GET", "/api/state", "", func(r *http.Request) { r.Header.Set(TenantHeader, fmt.Sprint(1)) }); rec.Code == 200 {
		t.Error("sys reads the state of A")
	}
}
