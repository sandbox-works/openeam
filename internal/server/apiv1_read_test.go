package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// v1Read: sample data with the fixed day 07.11.2026 (as in gaps_test.go).
func v1Read(t *testing.T) *v1Fixture {
	t.Helper()
	old := apiToday
	apiToday = func() string { return "2026-11-07" }
	t.Cleanup(func() { apiToday = old })
	return v1Setup(t)
}

func getJSON(t *testing.T, h http.Handler, key, path string, v any) int {
	t.Helper()
	rec := call(h, "GET", path, "", bearer(key))
	if rec.Code == 200 && v != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	return rec.Code
}

func wantProblem(t *testing.T, h http.Handler, key, path string, status int, code, field string) {
	t.Helper()
	rec := call(h, "GET", path, "", bearer(key))
	p := decodeProblem(t, rec.Body.Bytes())
	if rec.Code != status || p.Code != code || p.Field != field {
		t.Errorf("%s: %d %s, expected %d %s field %q", path, rec.Code, rec.Body.String(), status, code, field)
	}
}

// allPages pages through a whole list.
func allPages[T any](t *testing.T, f *v1Fixture, path string) ([]T, int) {
	t.Helper()
	var all []T
	pages := 0
	next := ""
	for {
		p := path
		if next != "" {
			p += "&after=" + next
		}
		var page Page[T]
		if c := getJSON(t, f.h, f.read, p, &page); c != 200 {
			t.Fatalf("%s: %d", p, c)
		}
		pages++
		all = append(all, page.Items...)
		if page.Next == "" || pages > 100 {
			return all, pages
		}
		next = page.Next
	}
}

func TestV1Elements(t *testing.T) {
	f := v1Read(t)
	count := map[string]int{}
	testkit.View(t, f.r, func(tx store.Tx) error {
		els, err := tx.Elements()
		for _, e := range els {
			count[e.Type]++
			count[""]++
		}
		return err
	})
	if count[""] != 41 {
		t.Fatalf("sample data: %d elements", count[""])
	}

	// page through everything: every key exactly once, ascending
	all, pages := allPages[APIElement](t, f, "/api/v1/elements?limit=10")
	if len(all) != 41 || pages != 5 {
		t.Errorf("%d elements on %d pages", len(all), pages)
	}
	keys := []string{}
	for _, e := range all {
		keys = append(keys, e.Key)
	}
	if !slices.IsSorted(keys) || len(slices.Compact(slices.Clone(keys))) != 41 {
		t.Errorf("order or duplicate: %v", keys)
	}
	var page Page[APIElement]
	getJSON(t, f.h, f.read, "/api/v1/elements", &page)
	if len(page.Items) != 41 || page.Next != "" {
		t.Errorf("default page: %d, next %q", len(page.Items), page.Next)
	}

	// filters
	for path, want := range map[string]int{
		"/api/v1/elements?type=it_system&type=hardware":                    count["it_system"] + count["hardware"],
		"/api/v1/elements?type=it_system,hardware":                         count["it_system"] + count["hardware"],
		"/api/v1/elements?type=initiative":                                 count["initiative"],
		"/api/v1/elements?q=erp":                                           2, // ProFab ERP, Einführung neues ERP
		"/api/v1/elements?q=a-00":                                          9, // keys A-001 to A-009
		"/api/v1/elements?source=excel":                                    41,
		"/api/v1/elements?changedSince=2099-01-01":                         0,
		"/api/v1/elements?changedSince=2020-01-01":                         41,
		"/api/v1/elements?type=application&lifecycle=active&state=current": -1,
	} {
		var p Page[APIElement]
		if c := getJSON(t, f.h, f.read, path, &p); c != 200 {
			t.Errorf("%s: %d", path, c)
			continue
		}
		if want >= 0 && len(p.Items) != want {
			t.Errorf("%s: %d, expected %d", path, len(p.Items), want)
		}
		for _, e := range p.Items {
			if strings.Contains(path, "lifecycle") && (e.Type != "application" || e.Attrs["lifecycle_status"] != "active" || e.Attrs["state"] != "current") {
				t.Errorf("lifecycle filter: %+v", e)
			}
		}
	}
	wantProblem(t, f.h, f.read, "/api/v1/elements?type=server", 400, "unknown_type", "type")
	wantProblem(t, f.h, f.read, "/api/v1/elements?source=gibtsnicht", 400, "invalid_value", "source")
	wantProblem(t, f.h, f.read, "/api/v1/elements?changedSince=gestern", 400, "invalid_value", "changedSince")
	wantProblem(t, f.h, f.read, "/api/v1/elements?limit=5000", 400, "invalid_value", "limit")

	// derived values: same calculation as gap analysis and criticality
	byKey := map[string]APIElement{}
	for _, e := range all {
		byKey[e.Key] = e
	}
	a1, i2 := byKey["A-001"], byKey["I-002"]
	if a1.Name != "ProFab ERP" || a1.Derived[model.DerivedActionNeeded] != true || !strings.Contains(a1.Reasons[model.DerivedActionNeeded], "31.12.2026") {
		t.Errorf("A-001: %+v", a1)
	}
	if _, ok := a1.Derived["criticality"]; ok {
		t.Errorf("application with derived criticality: %+v", a1.Derived)
	}
	if i2.Derived["criticality"] != "business_critical" || !strings.HasPrefix(i2.Reasons["criticality"], lang.Tr("de", "api.reason.crit_derived", "reason", "")) ||
		i2.Derived[model.DerivedActionNeeded] != true {
		t.Errorf("I-002: %+v %+v", i2.Derived, i2.Reasons)
	}
	if _, ok := byKey["S-001"].Derived[model.DerivedActionNeeded]; ok {
		t.Errorf("goal with need for action: %+v", byKey["S-001"].Derived)
	}
	if len(a1.Origin) != 0 {
		t.Error("origin without detail=origin")
	}
}

// TestV1ReasonsInLanguage: the reason of the criticality of IT systems and
// hardware comes from the language file in the language of Accept-Language
// (derived or own value), never as fixed text.
func TestV1ReasonsInLanguage(t *testing.T) {
	f := v1Read(t)
	// an own value: I-005 gets a criticality of its own
	testkit.Update(t, f.r, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "I-005", model.AttrCriticality, model.CritLow, testkit.Act(testkit.Now))
	})
	reasons := func(acceptLang string) map[string]string {
		t.Helper()
		rec := call(f.h, "GET", "/api/v1/elements?type=it_system,hardware&limit=1000", "", func(r *http.Request) {
			bearer(f.read)(r)
			if acceptLang != "" {
				r.Header.Set("Accept-Language", acceptLang)
			}
		})
		var p Page[APIElement]
		if err := json.Unmarshal(rec.Body.Bytes(), &p); rec.Code != 200 || err != nil {
			t.Fatalf("%s: %d %v", acceptLang, rec.Code, err)
		}
		out := map[string]string{}
		for _, e := range p.Items {
			if r, ok := e.Reasons[model.AttrCriticality]; ok {
				out[e.Key] = r
			}
		}
		return out
	}
	for _, c := range []struct{ acceptLang, derived, own string }{
		{"", lang.Tr("de", "api.reason.crit_derived", "reason", ""), lang.Tr("de", "api.reason.crit_own")},
		{"de", lang.Tr("de", "api.reason.crit_derived", "reason", ""), lang.Tr("de", "api.reason.crit_own")},
		{"en", lang.Tr("en", "api.reason.crit_derived", "reason", ""), lang.Tr("en", "api.reason.crit_own")},
	} {
		got := reasons(c.acceptLang)
		derived, own := 0, 0
		for key, r := range got {
			switch {
			case r == c.own:
				own++
			case strings.HasPrefix(r, c.derived) && len(r) > len(c.derived):
				derived++
			default:
				t.Errorf("%q %s: reason %q, want %q… or %q", c.acceptLang, key, r, c.derived, c.own)
			}
			if c.acceptLang == "en" && germanMark.MatchString(r) {
				t.Errorf("%s: German in the English reason %q", key, r)
			}
		}
		if derived == 0 || own == 0 {
			t.Errorf("%q: %d derived and %d own reasons, want both (%v)", c.acceptLang, derived, own, got)
		}
	}
}

func TestV1SingleElement(t *testing.T) {
	f := v1Read(t)
	// second source with the same priority, newer: wins, conflict visible
	later := time.Now().Add(time.Hour)
	testkit.Update(t, f.r, func(tx store.Tx) error {
		e, _ := tx.Element("A-001")
		e.Attrs["version"] = append(e.Attrs["version"], model.Value{Source: "Monitoring", V: "8.3", At: later, By: f.delAcc.ID})
		if err := tx.PutElement(e); err != nil {
			return err
		}
		return tx.PutElement(&model.Element{Key: "NW/7", Type: "location", Attrs: map[string][]model.Value{"name": {{Source: "excel", V: "Lager 7", At: later}}}})
	})
	var e APIElement
	if c := getJSON(t, f.h, f.read, "/api/v1/elements/A-001?detail=origin", &e); c != 200 {
		t.Fatalf("A-001: %d", c)
	}
	if e.Attrs["version"] != "8.3" || !slices.Contains(e.Conflicts, "version") || !e.ChangedAt.Equal(later) {
		t.Errorf("conflict: %v %v %v", e.Attrs["version"], e.Conflicts, e.ChangedAt)
	}
	org := e.Origin["version"]
	if len(org) != 2 || !org[0].Valid || org[0].Source != "Monitoring" || org[0].By != "lieferkonto (Dienstkonto)" ||
		org[1].Valid || org[1].Value != "8.2" || org[1].Priority != 50 {
		t.Errorf("origin: %+v", org)
	}
	var page Page[APIElement]
	getJSON(t, f.h, f.read, "/api/v1/elements?changedSince="+url(later.Add(-time.Minute).Format(time.RFC3339)), &page)
	if len(page.Items) != 2 {
		t.Errorf("changedSince: %d", len(page.Items))
	}
	// key with a slash, sent as %2F
	if c := getJSON(t, f.h, f.read, "/api/v1/elements/NW%2F7", &e); c != 200 || e.Key != "NW/7" || e.Name != "Lager 7" {
		t.Errorf("key with /: %d %+v", c, e)
	}
	wantProblem(t, f.h, f.read, "/api/v1/elements/X-999", 404, "not_found", "")
}

// url encodes a + in time zones for the URL.
func url(s string) string { return strings.ReplaceAll(s, "+", "%2B") }

func TestV1Relations(t *testing.T) {
	f := v1Read(t)
	all, _ := allPages[APIRelation](t, f, "/api/v1/relations?limit=20")
	if len(all) != 69 {
		t.Errorf("%d relations", len(all))
	}
	ids := map[string]bool{}
	for _, r := range all {
		ids[r.ID] = true
	}
	if len(ids) != 69 {
		t.Errorf("duplicates: %d distinct", len(ids))
	}
	var p Page[APIRelation]
	getJSON(t, f.h, f.read, "/api/v1/relations?element=A-001&type=runs_on", &p)
	if len(p.Items) != 2 {
		t.Errorf("A-001 runs on: %+v", p.Items)
	}
	for _, r := range p.Items {
		if r.From != "A-001" || r.Type != "runs_on" || r.CreatedBySource != "excel" {
			t.Errorf("relation: %+v", r)
		}
	}
	getJSON(t, f.h, f.read, "/api/v1/relations?from=V-001&type=affects", &p)
	if len(p.Items) != 4 || p.Items[0].Attrs["effect"] == "" {
		t.Errorf("V-001 affects: %+v", p.Items)
	}
	wantProblem(t, f.h, f.read, "/api/v1/relations?type=kennt", 400, "unknown_type", "type")
}

func TestV1SourcesAndInitiatives(t *testing.T) {
	f := v1Read(t)
	var src struct {
		Items []struct {
			Name     string
			Priority int
			Manual   bool
		}
	}
	getJSON(t, f.h, f.read, "/api/v1/sources", &src)
	if len(src.Items) != 2 || src.Items[0].Name != "Monitoring" || src.Items[1].Name != "excel" || src.Items[1].Priority != 50 {
		t.Errorf("sources: %+v", src.Items)
	}

	var pr Page[APIInitiative]
	getJSON(t, f.h, f.read, "/api/v1/initiatives", &pr)
	byKey := map[string]APIInitiative{}
	for _, p := range pr.Items {
		byKey[p.Key] = p
	}
	v1 := byKey["V-001"]
	if v1.Name != "Einführung neues ERP" || v1.End != "2027-12-31" || len(v1.Affects) != 4 || len(v1.Serves) != 1 ||
		v1.Affects[0] != (APIInitiativeRef{Key: "A-001", Name: "ProFab ERP", Type: "application", Effect: "replaces"}) || v1.Serves[0].Key != "S-001" {
		t.Errorf("V-001: %+v", v1)
	}
	getJSON(t, f.h, f.read, "/api/v1/initiatives?status=planned", &pr)
	for _, p := range pr.Items {
		if p.Status != "planned" {
			t.Errorf("status filter: %+v", p)
		}
	}
	if len(pr.Items) == 0 || len(pr.Items) == len(byKey) {
		t.Errorf("status filter has no effect: %d of %d", len(pr.Items), len(byKey))
	}
}

func TestV1PictureGapsGraph(t *testing.T) {
	f := v1Read(t)
	var pic analysis.Picture
	getJSON(t, f.h, f.read, "/api/v1/picture?mode=target&date=2027-12-31", &pic)
	if pic.Mode != model.ModeTarget || pic.Elements["A-001"] == nil || pic.Elements["A-001"].In || pic.Elements["A-001"].Gone.Project != "V-001" {
		t.Errorf("target state: %+v", pic.Elements["A-001"])
	}
	getJSON(t, f.h, f.read, "/api/v1/picture", &pic)
	if pic.Mode != model.ModeCurrent || pic.Date != "2026-11-07" || !pic.Elements["A-001"].In || pic.Elements["I-002"].Crit == nil ||
		pic.Elements["I-002"].Crit.Value != "business_critical" || pic.Next == nil {
		t.Errorf("current state: %+v %+v", pic.Elements["I-002"], pic.Next)
	}
	wantProblem(t, f.h, f.read, "/api/v1/picture?mode=bald", 400, "invalid_value", "mode")
	wantProblem(t, f.h, f.read, "/api/v1/picture?mode=target&date=31.12.2027", 400, "invalid_value", "date")

	// gaps: same numbers as analyzeGaps, filters count anew
	var want analysis.GapReport
	testkit.View(t, f.r, func(tx store.Tx) (err error) {
		want, err = analysis.Gaps(tx, lang.Default, "2027-02-01", 12)
		return err
	})
	var rep analysis.GapReport
	getJSON(t, f.h, f.read, "/api/v1/gaps?date=2027-02-01", &rep)
	if rep.Total != want.Total || rep.Total == 0 || rep.BySeverity[model.SevHigh] != want.BySeverity[model.SevHigh] {
		t.Errorf("gaps: %d/%v, expected %d/%v", rep.Total, rep.BySeverity, want.Total, want.BySeverity)
	}
	getJSON(t, f.h, f.read, "/api/v1/gaps?date=2027-02-01&severity=high,medium&kind=support", &rep)
	n := 0
	for _, g := range want.Kinds[0].Items {
		if g.Severity != model.SevLow {
			n++
		}
	}
	if len(rep.Kinds) != 1 || rep.Kinds[0].ID != "support" || rep.Total != n || n == 0 {
		t.Errorf("filter: %d kinds, %d gaps, expected %d", len(rep.Kinds), rep.Total, n)
	}
	for _, g := range rep.Kinds[0].Items {
		if g.Severity == model.SevLow {
			t.Errorf("low despite filter: %+v", g)
		}
	}
	getJSON(t, f.h, f.read, "/api/v1/gaps", &rep)
	if rep.Date != "2026-11-07" || rep.Lead != 12 {
		t.Errorf("default: %s %d", rep.Date, rep.Lead)
	}
	wantProblem(t, f.h, f.read, "/api/v1/gaps?severity=kritisch", 400, "invalid_value", "severity")
	wantProblem(t, f.h, f.read, "/api/v1/gaps?kind=alles", 400, "invalid_value", "kind")
	wantProblem(t, f.h, f.read, "/api/v1/gaps?lead=0", 400, "invalid_value", "lead")
	wantProblem(t, f.h, f.read, "/api/v1/gaps?date=morgen", 400, "invalid_value", "date")

	// graph: dependencies of ProFab ERP
	var g analysis.GraphResult
	if c := getJSON(t, f.h, f.read, "/api/v1/graph?key=A-001&dir=down&depth=2", &g); c != 200 || g.Start != "A-001" || len(g.Nodes) < 3 {
		t.Errorf("graph: %d %+v", c, g)
	}
	wantProblem(t, f.h, f.read, "/api/v1/graph", 400, "invalid_value", "key")
	wantProblem(t, f.h, f.read, "/api/v1/graph?key=X-999", 404, "not_found", "")
	wantProblem(t, f.h, f.read, "/api/v1/graph?key=A-001&dir=quer", 400, "invalid_value", "dir")
	wantProblem(t, f.h, f.read, "/api/v1/graph?key=A-001&depth=11", 400, "invalid_value", "depth")
}

func TestV1ImportLog(t *testing.T) {
	f := v1Read(t)
	base := time.Date(2026, 11, 7, 9, 0, 0, 0, time.Local)
	testkit.Update(t, f.r, func(tx store.Tx) error {
		for i := 0; i < 3; i++ {
			if err := tx.AddImport(model.ImportLog{Time: base.Add(time.Duration(i) * time.Minute), File: "liste.xlsx", Source: "excel",
				Target: "it_system", New: i, User: f.adm.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	var raw json.RawMessage
	getJSON(t, f.h, f.read, "/api/v1/imports", &raw)
	if strings.Contains(string(raw), f.adm.ID) || !strings.Contains(string(raw), `"userName":"MAX"`) {
		t.Errorf("account ID instead of name: %s", raw)
	}
	type entry struct {
		model.ImportLog
		ID string
	}
	all, pages := allPages[entry](t, f, "/api/v1/imports?limit=2")
	if len(all) != 3 || pages != 2 || all[0].New != 0 || all[2].New != 2 {
		t.Errorf("imports: %+v on %d pages", all, pages)
	}
}

func TestV1ReadWithSession(t *testing.T) {
	f := v1Read(t)
	h := asUser(t, f.h, f.r, "lea", model.RoleReader)
	rec := call(h, "GET", "/api/v1/elements?type=strategy", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"key":"S-001"`) {
		t.Errorf("reader with session: %d %s", rec.Code, rec.Body.String())
	}
}
