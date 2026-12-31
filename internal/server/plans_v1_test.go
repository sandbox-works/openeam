package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestV1Plans (OpenAPI 2.4.0): GET /api/v1/plans for read and delivery key and
// every role with a session; the list is always present, sorted by date and
// folded name, equal to the store, the same in every language, account names
// but never account IDs. Every key response is checked against the description
// (specChecked in v1WriteSetup).
func TestV1Plans(t *testing.T) {
	f := planSetup(t)
	if code, raw := send(t, f.h, f.read, "GET", "/api/v1/plans", "", nil); code != 200 || raw != `{"items":[]}`+"\n" {
		t.Fatalf("without plan states: %d %q", code, raw)
	}
	arch, adm := f.role[model.RoleArchitect], f.role[model.RoleAdmin]
	createPlan(t, arch, `{"name":"Ende 2027","date":"2027-12-31","description":"ERP abgelöst"}`)
	createPlan(t, arch, `{"name":"abschluss 2027","date":"2027-12-31"}`)
	late := createPlan(t, adm, `{"name":"Übergang 2028","date":"2028-06-30"}`)
	createPlan(t, adm, `{"name":"Rückblick 2025","date":"2025-01-01"}`)
	if rec := call(adm, "POST", "/api/plans/update", `{"id":"`+late+`","name":"Übergang 2028","date":"2028-06-30","description":"Webshop neu"}`, nil); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}

	var want []APIPlan
	testkit.View(t, f.r, func(tx store.Tx) (err error) { want, err = apiPlans(tx, "de"); return err })
	var got Page[APIPlan]
	code, raw := send(t, f.h, f.read, "GET", "/api/v1/plans", "", &got)
	if code != 200 || !same(t, got.Items, want) {
		t.Fatalf("read key: %d %s\n store %+v", code, raw, want)
	}
	var order []string
	for _, p := range got.Items {
		order = append(order, p.Date+" "+p.Name+" "+p.CreatedBy+"/"+p.ChangedBy)
	}
	if w := []string{"2025-01-01 Rückblick 2025 TEST-ADMIN/TEST-ADMIN", "2027-12-31 abschluss 2027 TEST-ARCHITECT/TEST-ARCHITECT",
		"2027-12-31 Ende 2027 TEST-ARCHITECT/TEST-ARCHITECT", "2028-06-30 Übergang 2028 TEST-ADMIN/TEST-ADMIN"}; strings.Join(order, "|") != strings.Join(w, "|") {
		t.Errorf("order and names: %v\n expected %v", order, w)
	}
	if p := got.Items[3]; p.Description != "Webshop neu" || !p.ChangedAt.After(p.CreatedAt) || p.ID != late {
		t.Errorf("changed plan state: %+v", p)
	}
	var users []*model.User
	testkit.View(t, f.r, func(tx store.Tx) (err error) { users, err = tx.Users(); return err })
	for _, u := range users {
		if strings.Contains(raw, u.ID) {
			t.Errorf("account ID of %s in the answer", u.Username)
		}
	}

	// same answer for the delivery key, every session role and every language
	answers := map[string]string{}
	for _, lng := range []string{"de", "en", "fr"} {
		al := func(r *http.Request) { r.Header.Set("Accept-Language", lng) }
		for _, key := range []string{f.read, f.deliver} {
			rec := call(f.h, "GET", "/api/v1/plans", "", func(r *http.Request) { bearer(key)(r); al(r) })
			answers["key "+lng+" "+key[:12]] = rec.Body.String()
		}
		for role, h := range f.role {
			answers[role+" "+lng] = call(h, "GET", "/api/v1/plans", "", al).Body.String()
		}
	}
	for who, a := range answers {
		if a != raw {
			t.Errorf("%s: answer differs\n%s\n expected\n%s", who, a, raw)
		}
	}
}

// TestV1PlansReadOnly: neither keys nor sessions write plan states through
// /api/v1; plan states and audit log are the same before and after.
func TestV1PlansReadOnly(t *testing.T) {
	f := planSetup(t)
	id := createPlan(t, f.role[model.RoleAdmin], `{"name":"Ende 2027","date":"2027-12-31"}`)
	before := plansAndAudit(t, f.r)
	body := `{"id":"` + id + `","name":"Über die Schnittstelle","date":"2030-01-01"}`
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, path := range []string{"/api/v1/plans", "/api/v1/plans/" + id} {
			for name, key := range map[string]string{"read": f.read, "deliver": f.deliver} {
				if code, raw := send(t, f.h, key, method, path, body, nil); code < 400 {
					t.Errorf("%s key %s %s: %d %s", name, method, path, code, raw)
				}
			}
			for role, h := range f.role {
				if rec := call(h, method, path, body, nil); rec.Code < 400 {
					t.Errorf("%s %s %s: %d %s", role, method, path, rec.Code, rec.Body.String())
				}
			}
		}
	}
	for name, key := range map[string]string{"read": f.read, "deliver": f.deliver} {
		for _, path := range []string{"/api/plans", "/api/plans/update", "/api/plans/delete"} {
			if rec := call(f.h, "POST", path, body, bearer(key)); rec.Code != 401 {
				t.Errorf("%s key POST %s: %d", name, path, rec.Code)
			}
		}
	}
	if after := plansAndAudit(t, f.r); after != before {
		t.Error("write attempts changed plan states or the audit log")
	}
	var got Page[APIPlan]
	if code, _ := send(t, f.h, f.read, "GET", "/api/v1/plans", "", &got); code != 200 || len(got.Items) != 1 || got.Items[0].Name != "Ende 2027" {
		t.Errorf("after write attempts: %d %+v", code, got.Items)
	}
}
