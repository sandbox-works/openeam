package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// dataSnapshot returns elements, relations and the number of audit entries
// as text, to show that a request wrote nothing.
func dataSnapshot(t *testing.T, r store.Repository) string {
	t.Helper()
	var out []byte
	testkit.View(t, r, func(tx store.Tx) error {
		els, err := tx.Elements()
		if err != nil {
			return err
		}
		rels, err := tx.Relations()
		if err != nil {
			return err
		}
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		out, err = json.Marshal([]any{els, rels, prio})
		return err
	})
	return fmt.Sprintf("%s|%d", out, auditCount(t, r))
}

// compareDirect is the answer calculated without HTTP (analysis.Compare).
func compareDirect(t *testing.T, r store.Repository, lng, from, to string, lead int) APICompare {
	t.Helper()
	var out APICompare
	testkit.View(t, r, func(tx store.Tx) (err error) {
		out, err = compareView(tx, lng, from, to, compareToday, lead)
		return err
	})
	return out
}

func elemKeys(l []APICompareElement) []string {
	out := []string{}
	for _, e := range l {
		out = append(out, e.Key)
	}
	return out
}

// /api/v1/compare: read and delivery key may read, the answer matches the
// description (specChecked) and the plan comparison without HTTP, nothing is written.
func TestCompareV1(t *testing.T) {
	f := v1Read(t)
	before := dataSnapshot(t, f.r)
	var got APICompare
	for _, key := range []string{f.read, f.deliver} {
		if code, body := send(t, f.h, key, "GET", "/api/v1/compare?to=2028-06-30", "", &got); code != 200 {
			t.Fatalf("compare: %d %s", code, body)
		}
	}
	if got.From != compareToday || got.To != "2028-06-30" || got.Lead != 12 {
		t.Errorf("from %s to %s lead %d", got.From, got.To, got.Lead)
	}
	if !reflect.DeepEqual(elemKeys(got.Gone), []string{"A-001", "A-009", "H-001", "H-002"}) ||
		!reflect.DeepEqual(elemKeys(got.Changed), []string{"A-003", "A-005", "A-006", "I-002", "I-003"}) || len(got.New) != 0 {
		t.Errorf("elements: gone %v new %v changed %v", elemKeys(got.Gone), elemKeys(got.New), elemKeys(got.Changed))
	}
	if g := got.Gone[0]; g.Name != "ProFab ERP" || g.Type != model.TypeApplication || len(g.Initiatives) != 1 ||
		g.Initiatives[0].Project != "V-001" || g.Initiatives[0].Effect != model.EffectReplaces || g.Initiatives[0].End != "2027-12-31" {
		t.Errorf("A-001: %+v", g)
	}
	// texts in the language of Accept-Language, otherwise the same as without HTTP
	var de APICompare
	for _, lng := range []string{"en", "de"} {
		r := call(f.h, "GET", "/api/v1/compare?to=2028-06-30", "", func(r *http.Request) {
			bearer(f.read)(r)
			r.Header.Set("Accept-Language", lng)
		})
		var got APICompare
		if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if want := compareDirect(t, f.r, lng, compareToday, "2028-06-30", 12); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: v1 answer differs from the plan comparison:\n got  %+v\n want %+v", lng, got, want)
		}
		de = got
	}
	// gaps with severity before and after
	var sev []string
	for _, g := range de.Gaps.Changed {
		sev = append(sev, g.Kind+" "+g.Key+" "+g.Before+">"+g.After)
	}
	if !reflect.DeepEqual(sev, []string{"support I-002 medium>high"}) {
		t.Errorf("gaps changed: %v", sev)
	}
	for _, g := range de.Gaps.Closed {
		if g.Before == "" || g.After != "" {
			t.Errorf("closed gap: %+v", g)
		}
	}
	for _, g := range de.Gaps.New {
		if g.Before != "" || g.After == "" {
			t.Errorf("new gap: %+v", g)
		}
	}
	// same date: empty lists, never null; backwards allowed
	code, body := send(t, f.h, f.read, "GET", "/api/v1/compare?from=2027-07-01&to=2027-07-01", "", nil)
	for _, must := range []string{`"gone":[]`, `"new":[]`, `"changed":[]`, `"closed":[]`} {
		if code != 200 || !strings.Contains(body, must) {
			t.Errorf("same date without %s: %d %s", must, code, body)
		}
	}
	var back APICompare
	if code, body := send(t, f.h, f.read, "GET", "/api/v1/compare?from=2028-06-30&to=2026-11-07", "", &back); code != 200 ||
		!reflect.DeepEqual(elemKeys(back.New), []string{"A-001", "A-009", "H-001", "H-002"}) {
		t.Errorf("backwards: %d %s", code, body)
	}
	// errors: clear code and field
	for _, c := range []struct{ path, field string }{
		{"/api/v1/compare", "to"},
		{"/api/v1/compare?to=2028-13-01", "to"},
		{"/api/v1/compare?to=morgen", "to"},
		{"/api/v1/compare?from=2026-02-30&to=2028-06-30", "from"},
		{"/api/v1/compare?to=2028-06-30&lead=0", "lead"},
		{"/api/v1/compare?to=2028-06-30&lead=x", "lead"},
	} {
		code, body := send(t, f.h, f.read, "GET", c.path, "", nil)
		wantCode(t, c.path, code, body, 400, "invalid_value")
		if !strings.Contains(body, `"field":"`+c.field+`"`) {
			t.Errorf("%s: field %s missing in %s", c.path, c.field, body)
		}
	}
	if after := dataSnapshot(t, f.r); after != before {
		t.Error("the comparison changed the data or the audit log")
	}
}

// /api/compare for the UI: every role reads the same answer as /api/v1/compare.
func TestCompareUI(t *testing.T) {
	f := v1Read(t)
	want := compareDirect(t, f.r, "de", compareToday, "2028-06-30", 26)
	for _, role := range []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin} {
		h := loggedIn(t, f.sv, role)
		before := dataSnapshot(t, f.r) // logging in writes to the audit log
		rec := call(h, "GET", "/api/compare?from="+compareToday+"&to=2028-06-30&lead=26", "", nil)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", role, rec.Code, rec.Body.String())
		}
		var got APICompare
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: answer differs from the plan comparison", role)
		}
		if after := dataSnapshot(t, f.r); after != before {
			t.Errorf("%s: the comparison changed the data or the audit log", role)
		}
	}
	h := loggedIn(t, f.sv, model.RoleReader)
	for _, c := range []struct{ path, field string }{
		{"/api/compare", "to"},
		{"/api/compare?to=2028-02-30", "to"},
		{"/api/compare?from=x&to=2028-06-30", "from"},
		{"/api/compare?to=2028-06-30&lead=61", "lead"},
	} {
		rec := call(h, "GET", c.path, "", nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"`+c.field+`"`) || !strings.Contains(rec.Body.String(), `"error":"`) {
			t.Errorf("%s: %d %s", c.path, rec.Code, rec.Body.String())
		}
	}
	if rec := call(h, "GET", "/api/compare", "", nil); !strings.Contains(rec.Body.String(), "Der Stichtag „to“ fehlt") {
		t.Errorf("message: %s", rec.Body.String())
	}
}
