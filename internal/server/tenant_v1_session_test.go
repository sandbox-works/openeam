package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestV1SessionIsolation: /api/v1 also takes a session, and then the same
// rules hold as with a key. Every v1 case with the session of the
// administrator of B shows nothing of A and leaves A unchanged; the check
// value of A gives 409; and a session whose membership in A has ended no
// longer reads A (the membership is checked on every request, not taken from
// the session).
func TestV1SessionIsolation(t *testing.T) {
	env := newIsoEnv(t)
	before := snapshotA(t, env.multiEnv)
	hb, _ := env.login(t, "beate", 2)
	cases := map[string]isoCase{}
	for p, c := range isoCases(env) {
		if strings.Contains(p, " /api/v1/") && !publicRoutes[p] {
			c.as = "" // the session of beate instead of a key of B
			cases[p] = c
		}
	}
	if len(cases) < 15 {
		t.Fatalf("only %d v1 cases", len(cases))
	}
	for p, body := range runIso(t, env, hb, cases) {
		for _, mk := range isoMarkers {
			if strings.Contains(body, mk) {
				t.Errorf("%s with the session of B shows %q of A: %.200s", p, mk, body)
			}
		}
	}
	if !strings.HasPrefix(runIso(t, env, hb, map[string]isoCase{"GET /api/v1/elements": cases["GET /api/v1/elements"]})["GET /api/v1/elements"], "200") {
		t.Error("B does not read its own elements over /api/v1 with a session")
	}
	for p, body := range runIsoVariant(t, env, hb, cases, isoVariant{name: "check value of A", check: true}) {
		if isoScoped(p) && !strings.HasPrefix(body, "409") {
			t.Errorf("%s with the check value of A: %.120s, want 409", p, body)
		}
	}
	if after := snapshotA(t, env.multiEnv); after != before {
		t.Error("tenant A changed by v1 calls with the session of B")
	}

	// anna reads A over /api/v1 with her session; after the end of her
	// membership the same session reads nothing more of A
	ha, _ := env.login(t, "anna", 1)
	read := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		ha.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/elements?limit=500", nil))
		return rec
	}
	if rec := read(); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ALPHA-GEHEIM-ELEMENT") {
		t.Fatalf("counter-check: anna in A: %d %.200s", rec.Code, rec.Body.String())
	}
	// only the membership goes, the session stays (SetMembership would end
	// it as well): what is left is the check on every request
	testkit.Update(t, env.central, func(tx store.Tx) error { return tx.DeleteMembership(1, env.annaID) })
	rec := read()
	if rec.Code == 200 || strings.Contains(rec.Body.String(), "ALPHA-GEHEIM") {
		t.Errorf("after the end of the membership: %d %.200s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"tenant_missing"`) {
		t.Errorf("after the end of the membership: %d %s, want 403 tenant_missing", rec.Code, rec.Body.String())
	}
	// ended the regular way, the session ends too: 401
	hc, _ := env.login(t, "beate", 2)
	env.setMember(t, 2, "beate", accounts.RoleNone)
	rec = httptest.NewRecorder()
	hc.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/elements", nil))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Sitzung ist abgelaufen oder beendet") {
		t.Errorf("after SetMembership none: %d %s, want 401 with the session ended (finding 17)", rec.Code, rec.Body.String())
	}
}

// TestOpenAPIWithoutTenant: in multi-tenant mode the description of /api/v1
// holds no data of a tenant; every signed-in session gets it, also without
// a chosen tenant (system administration, a member before choosing), while
// every other v1 endpoint still needs a tenant. Without login it stays 401.
func TestOpenAPIWithoutTenant(t *testing.T) {
	m := newMulti(t)
	m.person(t, "sysverw8", model.RoleAdmin, nil)
	m.person(t, "mitglied8", model.RoleReader, map[int64]string{1: model.RoleReader})
	for _, name := range []string{"sysverw8", "mitglied8"} {
		h, _ := m.login(t, name, 0)
		if rec := call(h, "GET", "/api/v1/openapi.json", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"openapi"`) {
			t.Errorf("%s without a tenant: description %d %.120s", name, rec.Code, rec.Body.String())
		}
		if rec := call(h, "GET", "/api/v1/whoami", "", nil); rec.Code != 403 || !strings.Contains(rec.Body.String(), "tenant_missing") {
			t.Errorf("%s without a tenant: whoami %d %.120s", name, rec.Code, rec.Body.String())
		}
	}
	h, _ := m.login(t, "mitglied8", 1)
	if rec := call(h, "GET", "/api/v1/openapi.json", "", nil); rec.Code != 200 {
		t.Errorf("member with a tenant: %d", rec.Code)
	}
	if rec := call(m.h, "GET", "/api/v1/openapi.json", "", nil); rec.Code != 401 {
		t.Errorf("without login: %d", rec.Code)
	}
}
