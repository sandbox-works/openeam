package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// planFixture: Nordwind with a service account (delivery and read key)
// and one logged-in account per role on the same server.
type planFixture struct {
	*v1WriteFixture
	role map[string]http.Handler
}

func planSetup(t *testing.T) planFixture {
	t.Helper()
	f := planFixture{v1WriteFixture: v1WriteSetup(t), role: map[string]http.Handler{}}
	for _, r := range []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin} {
		f.role[r] = loggedIn(t, f.sv, r)
	}
	return f
}

// plansAndAudit is the stored state of plan states plus the audit log, to
// show that a refused request changed nothing.
func plansAndAudit(t *testing.T, r store.Repository) string {
	t.Helper()
	var ps []*model.PlanState
	var au []model.AuditEntry
	testkit.View(t, r, func(tx store.Tx) (err error) {
		if ps, err = tx.PlanStates(); err != nil {
			return err
		}
		au, err = tx.Audit()
		return err
	})
	b, err := json.Marshal([]any{ps, au})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// lastAudit returns the newest audit entry.
func lastAudit(t *testing.T, r store.Repository) model.AuditEntry {
	t.Helper()
	var au []model.AuditEntry
	testkit.View(t, r, func(tx store.Tx) (err error) { au, err = tx.Audit(); return err })
	return au[len(au)-1]
}

func createPlan(t *testing.T, h http.Handler, body string) string {
	t.Helper()
	rec := call(h, "POST", "/api/plans", body, nil)
	var out struct {
		OK bool   `json:"ok"`
		ID string `json:"id"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || !out.OK || out.ID == "" {
		t.Fatalf("create %s: %d %s", body, rec.Code, rec.Body.String())
	}
	return out.ID
}

// TestPlanRights: architect and administrator maintain plan states; reader and
// maintainer get 403 for every endpoint and nothing changes; access keys write
// nothing, neither on the internal paths nor through /api/v1.
func TestPlanRights(t *testing.T) {
	f := planSetup(t)
	id := createPlan(t, f.role[model.RoleArchitect], `{"name":"Ende 2027","date":"2027-12-31"}`)
	adm := createPlan(t, f.role[model.RoleAdmin], `{"name":"Mitte 2028","date":"2028-06-30"}`)
	if rec := call(f.role[model.RoleAdmin], "POST", "/api/plans/update", `{"id":"`+id+`","name":"Ende 2027","date":"2028-01-31"}`, nil); rec.Code != 200 {
		t.Errorf("administrator changes the architect's plan state: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(f.role[model.RoleArchitect], "POST", "/api/plans/delete", `{"id":"`+adm+`"}`, nil); rec.Code != 200 {
		t.Errorf("architect deletes the administrator's plan state: %d %s", rec.Code, rec.Body.String())
	}

	before := plansAndAudit(t, f.r)
	for _, role := range []string{model.RoleReader, model.RoleMaintainer} {
		for path, body := range map[string]string{
			"/api/plans":        `{"name":"Leserplan","date":"2027-12-31"}`,
			"/api/plans/update": `{"id":"` + id + `","name":"Umbenannt","date":"2027-12-31"}`,
			"/api/plans/delete": `{"id":"` + id + `"}`,
		} {
			if rec := call(f.role[role], "POST", path, body, nil); rec.Code != 403 {
				t.Errorf("%s %s: %d %s", role, path, rec.Code, rec.Body.String())
			}
		}
	}
	// access keys: only under /api/v1, there is nothing to write plan states
	for name, key := range map[string]string{"read": f.read, "deliver": f.deliver} {
		if rec := call(f.sv.Routes(), "POST", "/api/plans", `{"name":"Schlüsselplan","date":"2027-12-31"}`, bearer(key)); rec.Code != 401 {
			t.Errorf("%s key on /api/plans: %d", name, rec.Code)
		}
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			if rec := call(f.h, method, "/api/v1/plans", `{"name":"Schlüsselplan","date":"2027-12-31"}`, bearer(key)); rec.Code < 400 {
				t.Errorf("%s key %s /api/v1/plans: %d", name, method, rec.Code)
			}
		}
	}
	if after := plansAndAudit(t, f.r); after != before {
		t.Error("refused requests changed plan states or the audit log")
	}
}

// TestPlanRejections: 400 with field for an empty or duplicate name and an
// invalid date, 404 for an unknown ID; the own name may stay (also in
// another spelling); messages in the language of the request.
func TestPlanRejections(t *testing.T) {
	f := planSetup(t)
	h := f.role[model.RoleArchitect]
	id := createPlan(t, h, `{"name":"Übergang Ende 2027","date":"2027-12-31"}`)
	other := createPlan(t, h, `{"name":"Mitte 2028","date":"2028-06-30"}`)
	before := plansAndAudit(t, f.r)
	for _, c := range []struct {
		path, body, field, text string
	}{
		{"/api/plans", `{"name":"   ","date":"2027-12-31"}`, model.PlanFieldName, "Bitte einen Namen"},
		{"/api/plans", `{"name":"übergang  ENDE 2027","date":"2028-01-01"}`, model.PlanFieldName, "gibt es schon"},
		{"/api/plans", `{"name":"Neu","date":"2027-02-30"}`, model.PlanFieldDate, "kein gültiges Datum"},
		{"/api/plans", `{"name":"Neu","date":"31.12.2027"}`, model.PlanFieldDate, "kein gültiges Datum"},
		{"/api/plans", `{"name":"Neu"}`, model.PlanFieldDate, "kein gültiges Datum"},
		{"/api/plans/update", `{"id":"` + other + `","name":"ÜBERGANG ende 2027","date":"2028-06-30"}`, model.PlanFieldName, "gibt es schon"},
		{"/api/plans/update", `{"id":"` + other + `","name":"","date":"2028-06-30"}`, model.PlanFieldName, "Bitte einen Namen"},
		{"/api/plans/update", `{"id":"` + other + `","name":"Mitte 2028","date":"2028-13-01"}`, model.PlanFieldDate, "kein gültiges Datum"},
	} {
		rec := call(h, "POST", c.path, c.body, nil)
		var out struct{ Error, Field string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != 400 || out.Field != c.field || !strings.Contains(out.Error, c.text) {
			t.Errorf("%s %s: %d %s, expected 400 field %q with %q", c.path, c.body, rec.Code, rec.Body.String(), c.field, c.text)
		}
	}
	for path, body := range map[string]string{
		"/api/plans/update": `{"id":"gibt-es-nicht","name":"X","date":"2027-12-31"}`,
		"/api/plans/delete": `{"id":"gibt-es-nicht"}`,
	} {
		if rec := call(h, "POST", path, body, nil); rec.Code != 404 || !strings.Contains(rec.Body.String(), "gibt es nicht") {
			t.Errorf("%s unknown ID: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	// English message by Accept-Language (the test account has no language)
	rec := call(h, "POST", "/api/plans", `{"name":"MITTE 2028","date":"2028-06-30"}`, func(r *http.Request) { r.Header.Set("Accept-Language", "en") })
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "already exists") {
		t.Errorf("English rejection: %d %s", rec.Code, rec.Body.String())
	}
	if after := plansAndAudit(t, f.r); after != before {
		t.Error("rejected requests changed plan states or the audit log")
	}
	// the own name in another spelling is allowed
	if rec := call(h, "POST", "/api/plans/update", `{"id":"`+id+`","name":"ÜBERGANG ENDE 2027","date":"2027-12-31"}`, nil); rec.Code != 200 {
		t.Errorf("own name in another spelling: %d %s", rec.Code, rec.Body.String())
	}
}

// TestPlanAudit: created, changed (old to new for name, date and
// description) and deleted, each with name and date; a change without a
// difference writes nothing.
func TestPlanAudit(t *testing.T) {
	f := planSetup(t)
	h := f.role[model.RoleArchitect]
	id := createPlan(t, h, `{"name":"  Ende 2027 ","date":"2027-12-31"}`)
	e := lastAudit(t, f.r)
	if e.Action != "plan_created" || e.Object != "Ende 2027" || e.Detail != "Planstand „Ende 2027“, Stichtag 31.12.2027" {
		t.Errorf("created: %+v", e)
	}
	if en := e.Msg.In("en"); en != "Plan state ‘Ende 2027’, reference date 31/12/2027" {
		t.Errorf("created in English: %s", en)
	}
	seq := e.Seq
	if rec := call(h, "POST", "/api/plans/update", `{"id":"`+id+`","name":"Ende 2027","date":"2027-12-31","description":""}`, nil); rec.Code != 200 {
		t.Fatalf("unchanged: %d %s", rec.Code, rec.Body.String())
	}
	if e := lastAudit(t, f.r); e.Seq != seq {
		t.Errorf("change without a difference logged: %+v", e)
	}
	if rec := call(h, "POST", "/api/plans/update", `{"id":"`+id+`","name":"Zielbild 2028","date":"2028-06-30","description":"ERP abgelöst"}`, nil); rec.Code != 200 {
		t.Fatalf("change: %d %s", rec.Code, rec.Body.String())
	}
	e = lastAudit(t, f.r)
	if want := "Name „Ende 2027“ → „Zielbild 2028“, Stichtag 31.12.2027 → 30.06.2028, Beschreibung (leer) → „ERP abgelöst“"; e.Action != "plan_changed" || e.Object != "Zielbild 2028" || e.Detail != want {
		t.Errorf("changed: %+v\n expected %s", e, want)
	}
	if rec := call(h, "POST", "/api/plans/update", `{"id":"`+id+`","name":"Zielbild 2028","date":"2028-06-30","description":"ERP und Webshop"}`, nil); rec.Code != 200 {
		t.Fatalf("change description: %d %s", rec.Code, rec.Body.String())
	}
	if e := lastAudit(t, f.r); e.Detail != "Beschreibung „ERP abgelöst“ → „ERP und Webshop“" {
		t.Errorf("description only: %s", e.Detail)
	}
	if rec := call(h, "POST", "/api/plans/delete", `{"id":"`+id+`"}`, nil); rec.Code != 200 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	e = lastAudit(t, f.r)
	if e.Action != "plan_deleted" || e.Object != "Zielbild 2028" || e.Detail != "Planstand „Zielbild 2028“, Stichtag 30.06.2028" {
		t.Errorf("deleted: %+v", e)
	}
	// the audit log shows the kind by name, in the language of the reader
	var page struct {
		Entries []struct {
			Action string `json:"action"`
			Label  string `json:"actionLabel"`
			Detail string `json:"detail"`
		} `json:"entries"`
	}
	rec := call(f.role[model.RoleAdmin], "GET", "/api/audit?action=plan_changed", "", func(r *http.Request) { r.Header.Set("Accept-Language", "en") })
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Entries) != 2 ||
		!strings.Contains(rec.Body.String(), "Plan state changed") || !strings.Contains(rec.Body.String(), "description ‘ERP abgelöst’ → ‘ERP und Webshop’") {
		t.Errorf("/api/audit in English: %d %s", rec.Code, rec.Body.String())
	}
}

// TestPlansInState: /api/state always carries plans (never null), sorted
// by date and name, with the names of the accounts, for every role and in
// German and English.
func TestPlansInState(t *testing.T) {
	f := planSetup(t)
	state := func(h http.Handler, lng string) (StateView, string) {
		t.Helper()
		rec := call(h, "GET", "/api/state", "", func(r *http.Request) { r.Header.Set("Accept-Language", lng) })
		var v StateView
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
			t.Fatalf("state: %d", rec.Code)
		}
		return v, rec.Body.String()
	}
	if _, raw := state(f.role[model.RoleReader], "de"); !strings.Contains(raw, `"plans":[]`) {
		t.Error(`without plan states: "plans":[] missing`)
	}
	arch := f.role[model.RoleArchitect]
	createPlan(t, arch, `{"name":"Ende 2027","date":"2027-12-31","description":"ERP abgelöst"}`)
	createPlan(t, arch, `{"name":"Abschluss 2027","date":"2027-12-31"}`)
	createPlan(t, f.role[model.RoleAdmin], `{"name":"Rückblick 2025","date":"2025-01-01"}`) // in the past: allowed
	var first []maintenance.PlanView
	for _, role := range []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin} {
		for _, lng := range []string{"de", "en"} {
			v, _ := state(f.role[role], lng)
			var got []string
			for _, p := range v.Plans {
				got = append(got, p.Date+" "+p.Name+" "+p.CreatedBy)
			}
			want := []string{"2025-01-01 Rückblick 2025 TEST-ADMIN", "2027-12-31 Abschluss 2027 TEST-ARCHITECT", "2027-12-31 Ende 2027 TEST-ARCHITECT"}
			if strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("%s %s: %v, expected %v", role, lng, got, want)
			}
			if first == nil {
				first = v.Plans
			} else if !same(t, v.Plans, first) {
				t.Errorf("%s %s: plans differ from the first answer", role, lng)
			}
		}
	}
	if p := first[2]; p.Description != "ERP abgelöst" || p.ChangedBy != "TEST-ARCHITECT" || p.CreatedAt.IsZero() || !p.ChangedAt.Equal(p.CreatedAt) {
		t.Errorf("plan state in /api/state: %+v", p)
	}
}
