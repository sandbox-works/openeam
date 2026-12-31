package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// withCheck sets the check value X-OpenEAM-Tenant of a window.
func withCheck(v string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(TenantHeader, v) }
}

// statusTenant returns number and generation of the active tenant from
// /api/auth/status.
func statusTenant(t *testing.T, h http.Handler) (int64, int64) {
	t.Helper()
	var st struct{ Tenant *TenantView }
	rec := call(h, "GET", "/api/auth/status", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &st); rec.Code != 200 || st.Tenant == nil {
		t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
	}
	return st.Tenant.ID, st.Tenant.Generation
}

// replaceActions are the ways the system administrator replaces the data file
// of tenant 1: each must count the generation up.
var replaceActions = map[string]func(t *testing.T, m *multiEnv, sys http.Handler){
	"restore": func(t *testing.T, m *multiEnv, sys http.Handler) {
		t.Helper()
		if rec := call(sys, "POST", "/api/tenants/backup", `{"tenant":1}`, nil); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		name := backupsOf(t, sys, "1")[0].Name
		if rec := call(sys, "POST", "/api/tenants/restore", `{"tenant":1,"name":"`+name+`","adminPassword":"`+testPassword+`"}`, nil); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
	},
	"reset": func(t *testing.T, m *multiEnv, sys http.Handler) {
		t.Helper()
		if rec := call(sys, "POST", "/api/tenants/reset", `{"tenant":1,"adminPassword":"`+testPassword+`"}`, nil); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
	},
}

// TestReplacedTabGetsNotice: a window of tenant 1 loaded before a restore (or
// a reset) gets 409 with the notice "restored or reset" at its next request
// and neither reads nor writes, also through /api/v1 with the session; a
// window loaded afterwards works; a window of tenant 2 is not touched; a check
// value without generation compares only the number.
func TestReplacedTabGetsNotice(t *testing.T) {
	for name, replace := range replaceActions {
		t.Run(name, func(t *testing.T) {
			m := newMultiSQLite(t)
			m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleArchitect})
			m.person(t, "bob", model.RoleReader, map[int64]string{2: model.RoleArchitect})
			m.person(t, "sys", model.RoleAdmin, nil)
			ada, _ := m.login(t, "ada", 1)
			bob, _ := m.login(t, "bob", 2)
			sys, _ := m.login(t, "sys", 0)
			if code := newElement(ada, "A-1", "vorher"); code != 200 {
				t.Fatal(code)
			}
			n, g := statusTenant(t, ada)
			if n != 1 || g != 0 {
				t.Fatalf("tenant %d generation %d before", n, g)
			}
			old := withCheck("1.0")
			if rec := call(ada, "GET", "/api/state", "", old); rec.Code != 200 {
				t.Fatalf("before: %d", rec.Code)
			}
			_, gb := statusTenant(t, bob)

			replace(t, m, sys)

			before := snapshotA(t, m)
			rec := call(ada, "GET", "/api/state", "", old)
			if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"tenantReplaced":true`) || strings.Contains(rec.Body.String(), "vorher") {
				t.Errorf("reading with the old generation: %d %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "wiederhergestellt oder zurückgesetzt") {
				t.Errorf("text of the notice: %s", rec.Body.String())
			}
			rec = call(ada, "POST", "/api/manual/element", `{"type":"`+model.TypeApplication+`","key":"A-9","name":"alter Tab"}`, old)
			if rec.Code != 409 {
				t.Errorf("writing with the old generation: %d %s", rec.Code, rec.Body.String())
			}
			for _, path := range []string{"/api/v1/elements", "/api/v1/plans", "/api/v1/elements/A-1"} {
				rec = call(ada, "GET", path, "", old)
				if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"code":"tenant_replaced"`) || strings.Contains(rec.Body.String(), "vorher") {
					t.Errorf("%s with the session and the old generation: %d %s", path, rec.Code, rec.Body.String())
				}
			}
			if after := snapshotA(t, m); after != before {
				t.Error("the old window changed the tenant")
			}
			_, g = statusTenant(t, ada)
			if g < 1 {
				t.Fatalf("generation after %s: %d", name, g)
			}
			fresh := withCheck("1." + i64(g))
			if rec := call(ada, "GET", "/api/state", "", fresh); rec.Code != 200 {
				t.Errorf("reloaded window: %d %s", rec.Code, rec.Body.String())
			}
			if rec := call(ada, "GET", "/api/v1/elements", "", fresh); rec.Code != 200 {
				t.Errorf("reloaded window, /api/v1: %d", rec.Code)
			}
			if rec := call(ada, "GET", "/api/state", "", withCheck("1")); rec.Code != 200 {
				t.Errorf("check value without generation: %d", rec.Code)
			}
			if rec := call(ada, "GET", "/api/state", "", withCheck("2."+i64(g))); rec.Code != 409 || !strings.Contains(rec.Body.String(), `"tenantChanged":true`) {
				t.Errorf("other tenant: %d %s", rec.Code, rec.Body.String())
			}
			if _, g2 := statusTenant(t, bob); g2 != gb {
				t.Errorf("generation of tenant 2 changed: %d → %d", gb, g2)
			}
			if rec := call(bob, "GET", "/api/state", "", withCheck("2."+i64(gb))); rec.Code != 200 {
				t.Errorf("window of tenant 2: %d", rec.Code)
			}
			var tn *model.Tenant
			if err := m.central.View(func(tx store.Tx) (err error) { tn, err = tx.Tenant(1); return err }); err != nil || tn.Generation != g {
				t.Errorf("stored generation %+v %v", tn, err)
			}
		})
	}
}

func i64(n int64) string { return strconv.FormatInt(n, 10) }
