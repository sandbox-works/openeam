package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// newFixture builds its own small data set with API and UI.
// Initiative Z-V (end 30.09.2027) replaces Z-OLD and brings ‘new’: Z-A without
// its own ‘Valid from’, Z-B with an earlier one (01.01.2027), Z-C with a later one
// (01.03.2028). Z-S has state ‘Target’ without a date (present on every day, so
// never ‘new’), Z-G only its own
// ‘Valid from’ (01.02.2027) without an initiative.
func newFixture(t *testing.T) *v1Fixture {
	t.Helper()
	old := apiToday
	apiToday = func() string { return "2026-11-07" }
	t.Cleanup(func() { apiToday = old })
	f := &v1Fixture{r: testkit.NewRepo(t)}
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	if err := f.r.Update(func(tx store.Tx) error {
		if err := tx.SetSource("excel", 50); err != nil {
			return err
		}
		mk := func(k, typ string, kv ...string) error {
			e := &model.Element{Key: k, Type: typ, Attrs: map[string][]model.Value{}}
			for i := 0; i+1 < len(kv); i += 2 {
				importer.SetValue(e.Attrs, kv[i], "excel", kv[i+1], "", "", now)
			}
			return tx.PutElement(e)
		}
		rel := func(to, w string) error {
			r := &model.Relation{ID: "affects|Z-V|" + to, Type: "affects", From: "Z-V", To: to, Attrs: map[string][]model.Value{}, CreatedBySource: "excel"}
			importer.SetValue(r.Attrs, "effect", "excel", w, "", "", now)
			return tx.PutRelation(r)
		}
		for _, err := range []error{
			mk("Z-OLD", "application", "name", "CRM alt"),
			mk("Z-A", "application", "name", "Cloud-CRM", "lifecycle_status", "planned"),
			mk("Z-B", "application", "name", "Portal", "valid_from", "2027-01-01"),
			mk("Z-C", "application", "name", "Archiv neu", "valid_from", "2028-03-01"),
			mk("Z-S", "application", "name", "Sollsystem", "state", "target"),
			mk("Z-G", "application", "name", "Chat", "valid_from", "2027-02-01"),
			mk("Z-V", "initiative", "name", "CRM ablösen", "status", "planned", "start_date", "2027-01-01", "end_date", "2027-09-30"),
			rel("Z-OLD", "replaces"), rel("Z-A", "new"), rel("Z-B", "new"), rel("Z-C", "new"),
		} {
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.adm = testkit.TestUser(t, f.r, "max", model.RoleAdmin, testPassword)
	f.readAcc = v1Account(t, f.r, f.adm, "lesekonto")
	f.readK, f.read = v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.readAcc.ID, Label: "Dashboard", Role: model.TokenRead})
	f.sv = &Server{repo: f.r}
	f.h = specChecked(t, f.sv.Routes())
	return f
}

// TestNewAtReferenceDate: ‘new at the reference date’ with reason, ‘Next change’ by
// the same rule (an own ‘Valid from’ is a date and takes precedence over the end
// of the initiative, earlier or later), UI equal to API.
func TestNewAtReferenceDate(t *testing.T) {
	f := newFixture(t)
	ui := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)
	get := func(path string, byKey bool) *analysis.Picture {
		t.Helper()
		rec := call(ui, "GET", path, "", nil)
		if byKey {
			rec = call(f.h, "GET", path, "", bearer(f.read))
		}
		var p analysis.Picture
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return &p
	}
	both := func(date string) *analysis.Picture {
		t.Helper()
		p := get("/api/picture?mode=target&date="+date+"&today=2026-11-07", false)
		if q := get("/api/v1/picture?mode=target&date="+date, true); !reflect.DeepEqual(p, q) {
			t.Errorf("%s: UI and API differ:\n%+v\n%+v", date, p, q)
		}
		return p
	}
	reason := func(p *analysis.Picture, k string) string {
		if e := p.Elements[k]; e != nil && e.In && e.New != nil {
			return e.New.Reason
		}
		return ""
	}

	p := both("2027-09-30")
	for k, want := range map[string]string{
		"Z-A": "Z-V", "Z-B": "ab 01.01.2027", "Z-G": "ab 01.02.2027", "Z-S": "", "Z-C": "", "Z-OLD": "", "Z-V": "",
	} {
		if got := reason(p, k); got != want {
			t.Errorf("30.09.2027 %s: reason %q, want %q", k, got, want)
		}
	}
	if a := p.Elements["Z-A"].New; a.Project != "Z-V" || a.Name != "CRM ablösen" || a.Date != "2027-09-30" {
		t.Errorf("Z-A: %+v", a)
	}
	if got := reason(both("2028-03-01"), "Z-C"); got != "ab 01.03.2028" {
		t.Errorf("Z-C at 01.03.2028: %q", got)
	}
	if got := reason(both("2026-12-15"), "Z-B"); got != "" {
		t.Errorf("Z-B before its valid from: %q", got)
	}
	// today itself nothing is new
	for k, e := range both("2026-11-07").Elements {
		if e.New != nil {
			t.Errorf("today %s: %+v", k, e.New)
		}
	}

	// dates: valid from of Z-B and Z-G, end of Z-V only with Z-OLD and
	// Z-A, valid from of Z-C
	type ms struct{ date, label, text string }
	var got []ms
	for _, m := range p.Milestones {
		got = append(got, ms{m.Date, m.Label, m.Text})
	}
	want := []ms{
		{"2027-01-01", "eigenes „Gültig von“", "Portal kommt hinzu"},
		{"2027-02-01", "eigenes „Gültig von“", "Chat kommt hinzu"},
		{"2027-09-30", "CRM ablösen", "CRM alt entfällt; Cloud-CRM kommt hinzu"},
		{"2028-03-01", "eigenes „Gültig von“", "Archiv neu kommt hinzu"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dates:\n %v\nwant\n %v", got, want)
	}
	// ‘Next change’ in the current state: the earlier own date, not the
	// end of the initiative
	currentPic := get("/api/picture?mode=current&today=2026-11-07", false)
	if currentPic.Next == nil || currentPic.Next.Date != "2027-01-01" || currentPic.Next.Text != "Portal kommt hinzu" {
		t.Errorf("next change: %+v", currentPic.Next)
	}
	if n := both("2027-02-01").Next; n == nil || n.Date != "2027-09-30" {
		t.Errorf("after 01.02.2027: %+v", n)
	}
}

// TestPictureLifecycle: in the target state ‘Planned’ counts as ‘Active’,
// only if the element is present at the reference date, as a separate field in the
// picture (same in UI and API); ‘Planned’ stays stored, the
// current state shows nothing.
func TestPictureLifecycle(t *testing.T) {
	f := newFixture(t)
	ui := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)
	pic := func(h http.Handler, path string, hdr func(*http.Request)) *analysis.Picture {
		t.Helper()
		rec := call(h, "GET", path, "", hdr)
		var p analysis.Picture
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return &p
	}
	for date, want := range map[string]string{"2027-09-30": "active", "2026-12-15": ""} {
		p := pic(ui, "/api/picture?mode=target&date="+date+"&today=2026-11-07", nil)
		if q := pic(f.h, "/api/v1/picture?mode=target&date="+date, bearer(f.read)); !reflect.DeepEqual(p, q) {
			t.Errorf("%s: UI and API differ", date)
		}
		if got := p.Elements["Z-A"].Lifecycle; got != want {
			t.Errorf("%s Z-A: %q, want %q", date, got, want)
		}
		for k, e := range p.Elements {
			if k != "Z-A" && e.Lifecycle != "" {
				t.Errorf("%s %s: %q without ‘Planned’", date, k, e.Lifecycle)
			}
		}
	}
	for k, e := range pic(ui, "/api/picture?mode=current&today=2026-11-07", nil).Elements {
		if e.Lifecycle != "" {
			t.Errorf("current state %s: %q", k, e.Lifecycle)
		}
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		e, err := tx.Element("Z-A")
		if e != nil && model.ResolvedV(nil, e.Attrs, "lifecycle_status") != "planned" {
			t.Errorf("stored value changed")
		}
		return err
	})
}

// TestPictureLifecycleGraph: the lifecycle filter in the graph counts
// in the target state as on the map (‘Active’), in the current state the stored value.
func TestPictureLifecycleGraph(t *testing.T) {
	f := newFixture(t)
	if err := f.r.Update(func(tx store.Tx) error {
		if err := tx.PutElement(&model.Element{Key: "Z-I", Type: "itsystem", Attrs: map[string][]model.Value{}}); err != nil {
			return err
		}
		return tx.PutRelation(&model.Relation{ID: "runs_on|Z-A|Z-I", Type: "runs_on", From: "Z-A", To: "Z-I", Attrs: map[string][]model.Value{}, CreatedBySource: "excel"})
	}); err != nil {
		t.Fatal(err)
	}
	has := func(mode, date, lc string) bool {
		t.Helper()
		var g analysis.GraphResult
		testkit.View(t, f.r, func(tx store.Tx) (err error) {
			g, err = analysis.BuildGraph(tx, analysis.GraphQuery{Key: "Z-I", Dir: "up", Depth: 3, Mode: mode, Date: date, Today: "2026-11-07", Lifecycle: []string{lc}})
			return err
		})
		for _, n := range g.Nodes {
			if n.Key == "Z-A" {
				return true
			}
		}
		return false
	}
	if !has(model.ModeTarget, "2027-09-30", "active") || has(model.ModeTarget, "2027-09-30", "planned") {
		t.Errorf("target state: Z-A must be filtered as ‘Active’")
	}
	if !has(model.ModeCurrent, "", "planned") || has(model.ModeCurrent, "", "active") {
		t.Errorf("current state: Z-A must be filtered as ‘Planned’")
	}
}

// TestPictureLeavesWith: in the target state the picture names per element the
// first initiative with which it drops out, also before its end; in the
// current state not. UI equal to API.
func TestPictureLeavesWith(t *testing.T) {
	f := newFixture(t)
	ui := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)
	pic := func(h http.Handler, path string, hdr func(*http.Request)) *analysis.Picture {
		t.Helper()
		rec := call(h, "GET", path, "", hdr)
		var p analysis.Picture
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return &p
	}
	for _, date := range []string{"2026-11-07", "2027-01-01", "2027-09-30", "2028-01-01"} {
		p := pic(ui, "/api/picture?mode=target&date="+date+"&today=2026-11-07", nil)
		if q := pic(f.h, "/api/v1/picture?mode=target&date="+date, bearer(f.read)); !reflect.DeepEqual(p, q) {
			t.Errorf("%s: UI and API differ", date)
		}
		lv := p.Elements["Z-OLD"].Leaves
		if lv == nil || lv.Project != "Z-V" || lv.End != "2027-09-30" || lv.Effect != "replaces" {
			t.Errorf("%s Z-OLD: %+v", date, lv)
		}
		for k, e := range p.Elements {
			if k != "Z-OLD" && e.Leaves != nil {
				t.Errorf("%s %s: %+v", date, k, e.Leaves)
			}
		}
	}
	for k, e := range pic(ui, "/api/picture?mode=current&today=2026-11-07", nil).Elements {
		if e.Leaves != nil {
			t.Errorf("current state %s: %+v", k, e.Leaves)
		}
	}
}
