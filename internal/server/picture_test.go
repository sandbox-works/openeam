package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func expectIn(t *testing.T, pic *analysis.Picture, want map[string]bool) {
	t.Helper()
	for k, in := range want {
		if e := pic.Elements[k]; e == nil || e.In != in {
			t.Errorf("%s %s: in picture expected %v, found %+v", pic.Date, k, in, e)
		}
	}
}

// Target state on the sample data (V-001 to V-005)
func TestPictureSampleData(t *testing.T) {
	s := testkit.FullImport(t)

	// ProFab ERP: V-001 (planned, end 31.12.2027) replaces it
	expectIn(t, picture(t, s, model.ModeTarget, "2026-12-01"), map[string]bool{"A-001": true})
	expectIn(t, picture(t, s, model.ModeTarget, "2027-12-30"), map[string]bool{"A-001": true})
	p := picture(t, s, model.ModeTarget, "2027-12-31") // already gone on the end day itself
	expectIn(t, p, map[string]bool{"A-001": false})
	p = picture(t, s, model.ModeTarget, "2028-01-01")
	expectIn(t, p, map[string]bool{"A-001": false})
	if g := p.Elements["A-001"].Gone; g == nil || g.Project != "V-001" || g.Effect != "replaces" {
		t.Errorf("A-001 dropped by: %+v", g)
	}
	if n := p.Elements["A-001"].Note; n != "entfällt durch „Einführung neues ERP“ (V-001, löst ab), Ende 31.12.2027" {
		t.Errorf("note: %q", n)
	}
	// 'changes' from V-001: stays, with flag only after the end
	if c := picture(t, s, model.ModeTarget, "2027-06-01").Elements["A-003"].Changes; len(c) != 0 {
		t.Errorf("A-003 before end of V-001: %+v", c)
	}
	if c := p.Elements["A-003"].Changes; !p.Elements["A-003"].In || len(c) != 1 || c[0].Project != "V-001" {
		t.Errorf("A-003 after end of V-001: %+v", p.Elements["A-003"])
	}
	// V-004 is on hold: no second flag on A-003
	if c := picture(t, s, model.ModeTarget, "2030-01-01").Elements["A-003"].Changes; len(c) != 1 {
		t.Errorf("A-003 with V-004 on hold: %+v", c)
	}

	// server hardware from V-003 (end 30.06.2027)
	expectIn(t, picture(t, s, model.ModeTarget, "2027-06-29"), map[string]bool{"H-001": true, "H-002": true})
	expectIn(t, picture(t, s, model.ModeTarget, "2027-07-01"), map[string]bool{"H-001": false, "H-002": false, "I-003": true})

	// cloud backup from V-005 (completed, end 31.10.2026): already there today,
	// not yet in the target state before the end
	expectIn(t, picture(t, s, model.ModeTarget, "2026-11-07"), map[string]bool{"I-005": true})
	expectIn(t, picture(t, s, model.ModeCurrent, "2026-11-07"), map[string]bool{"I-005": true})
	p = picture(t, s, model.ModeTarget, "2026-10-01")
	expectIn(t, p, map[string]bool{"I-005": false})
	if a := p.Elements["I-005"].Appears; a == nil || a.Project != "V-005" {
		t.Errorf("I-005 appears through: %+v", a)
	}

	// current state: initiatives have no effect, not even in the far future
	expectIn(t, picture(t, s, model.ModeCurrent, "2028-01-01"), map[string]bool{"A-001": true, "H-001": true})
	if c := picture(t, s, model.ModeCurrent, "2028-01-01").Elements["A-003"].Changes; len(c) != 0 {
		t.Errorf("current state with flag: %+v", c)
	}

	// Chain: without ProFab ERP, APP01 and DB01 carry less; DB01 keeps
	// business-critical via FinBook
	crit := func(date, key string) *analysis.CritView {
		return picture(t, s, model.ModeTarget, date).Elements[key].Crit
	}
	if c := crit("2026-12-01", "I-001"); c == nil || c.Text != "trägt geschäftskritische Anwendungen FinBook Buchhaltung und ProFab ERP" {
		t.Errorf("DB01 before: %+v", c)
	}
	if c := crit("2028-01-01", "I-001"); c == nil || c.Value != "business_critical" || !reflect.DeepEqual(c.Sources, []string{"A-005"}) {
		t.Errorf("DB01 after: %+v", c)
	}
	if c := crit("2028-01-01", "I-003"); c == nil || c.Text != "trägt geschäftskritische Anwendungen FertigPlus MES und FinBook Buchhaltung über APP01 Anwendungsserver" {
		t.Errorf("virtualisation cluster after: %+v", c)
	}
	// dropped servers carry nothing any more
	if c := crit("2027-07-01", "H-001"); c != nil {
		t.Errorf("H-001 after V-003: %+v", c)
	}
}

// Chains with initiatives: replacement lowers the value, 'new' raises it from the end,
// status, missing end, cycle.
func TestPictureChains(t *testing.T) {
	s := testkit.NewRepo(t)
	now := time.Now()
	mk := func(tx store.Tx, typ, key string, attrs map[string]string) {
		t.Helper()
		if err := maintenance.CreateElement(tx, typ, key, key, testkit.Act(now)); err != nil {
			t.Fatal(err)
		}
		for a, v := range attrs {
			if err := maintenance.SetAttr(tx, key, a, v, testkit.Act(now)); err != nil {
				t.Fatal(err)
			}
		}
	}
	rel := func(tx store.Tx, typ, from, to string, attrs map[string]string) {
		t.Helper()
		if _, err := maintenance.AddRelation(tx, typ, from, to, attrs, testkit.Act(now)); err != nil {
			t.Fatal(err)
		}
	}
	testkit.Update(t, s, func(tx store.Tx) error {
		mk(tx, "hardware", "H-1", nil)
		mk(tx, "it_system", "I-1", nil)
		mk(tx, "application", "A-ALT", map[string]string{"criticality": "business_critical"})
		mk(tx, "application", "A-KLEIN", map[string]string{"criticality": "important"})
		mk(tx, "application", "A-NEU", map[string]string{"criticality": "business_critical", "state": "target"})
		rel(tx, "runs_on", "A-ALT", "I-1", nil)
		rel(tx, "runs_on", "A-KLEIN", "I-1", nil)
		rel(tx, "runs_on", "I-1", "H-1", nil)
		mk(tx, "initiative", "V-1", map[string]string{"status": "in_progress", "end_date": "2027-03-31"})
		rel(tx, "affects", "V-1", "A-ALT", map[string]string{"effect": "retires"})
		// second server, A-NEU comes onto it with V-2
		mk(tx, "hardware", "H-2", nil)
		mk(tx, "it_system", "I-2", nil)
		rel(tx, "runs_on", "I-2", "H-2", nil)
		rel(tx, "runs_on", "A-NEU", "I-2", nil)
		mk(tx, "initiative", "V-2", map[string]string{"status": "planned", "end_date": "2027-09-30"})
		rel(tx, "affects", "V-2", "A-NEU", map[string]string{"effect": "new"})
		// on hold and without end: no effect
		mk(tx, "initiative", "V-3", map[string]string{"status": "on_hold", "end_date": "2027-01-31"})
		rel(tx, "affects", "V-3", "A-KLEIN", map[string]string{"effect": "replaces"})
		mk(tx, "initiative", "V-4", map[string]string{"status": "planned"})
		rel(tx, "affects", "V-4", "A-KLEIN", map[string]string{"effect": "retires"})
		// cycle under an application whose replacement affects the cycle
		mk(tx, "it_system", "I-Z1", nil)
		mk(tx, "it_system", "I-Z2", nil)
		rel(tx, "runs_on", "I-Z1", "I-Z2", nil)
		rel(tx, "runs_on", "I-Z2", "I-Z1", nil)
		rel(tx, "runs_on", "A-ALT", "I-Z1", nil)
		return nil
	})
	val := func(p *analysis.Picture, k string) string {
		if c := p.Elements[k].Crit; c != nil {
			return c.Value
		}
		return ""
	}
	before, after, later := picture(t, s, model.ModeTarget, "2027-01-01"), picture(t, s, model.ModeTarget, "2027-04-01"), picture(t, s, model.ModeTarget, "2027-10-01")
	// replacement: server drops from business-critical to important, over two levels
	for k, want := range map[string][3]string{
		"I-1": {"business_critical", "important", "important"}, "H-1": {"business_critical", "important", "important"},
		"I-2": {"", "", "business_critical"}, "H-2": {"", "", "business_critical"},
		"I-Z1": {"business_critical", "", ""}, "I-Z2": {"business_critical", "", ""},
	} {
		if got := [3]string{val(before, k), val(after, k), val(later, k)}; got != want {
			t.Errorf("%s: %v, expected %v", k, got, want)
		}
	}
	expectIn(t, after, map[string]bool{"A-ALT": false, "A-KLEIN": true, "A-NEU": false})
	expectIn(t, later, map[string]bool{"A-NEU": true})
	// current state: target element missing, initiatives have no effect
	currentPic := picture(t, s, model.ModeCurrent, "2028-01-01")
	expectIn(t, currentPic, map[string]bool{"A-ALT": true, "A-NEU": false})
	if val(currentPic, "H-1") != "business_critical" || val(currentPic, "H-2") != "" {
		t.Errorf("current state: H-1 %q, H-2 %q", val(currentPic, "H-1"), val(currentPic, "H-2"))
	}
	// own Valid from takes precedence for 'new'
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "A-NEU", "valid_from", "2027-05-01", testkit.Act(now))
	})
	expectIn(t, picture(t, s, model.ModeTarget, "2027-06-01"), map[string]bool{"A-NEU": true})
	expectIn(t, picture(t, s, model.ModeTarget, "2027-04-01"), map[string]bool{"A-NEU": false})
	// 'completed' with an end after the reference date does not count yet at this reference date
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "V-1", "status", "completed", testkit.Act(now))
	})
	expectIn(t, picture(t, s, model.ModeTarget, "2027-01-01"), map[string]bool{"A-ALT": true})
	expectIn(t, picture(t, s, model.ModeTarget, "2027-03-31"), map[string]bool{"A-ALT": false})
	// Gap analysis uses the current state: V-1 is no reason, even after its end,
	// to downgrade I-1 (A-ALT is still kept as current, a maintenance case)
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "I-1", "vendor_support_until", "2026-01-31", testkit.Act(now))
	})
	expectGaps(t, gapReport(t, s, "2027-06-01", 12), map[string][]string{model.GapSupport: {"I-1:high"}})
	// wrong input
	mustReject(t, s, "mode", func(tx store.Tx) error {
		_, err := analysis.BuildPicture(tx, nil, lang.Default, "diff", "2027-01-01", "")
		return err
	})
	mustReject(t, s, "date", func(tx store.Tx) error {
		_, err := analysis.BuildPicture(tx, nil, lang.Default, model.ModeTarget, "bald", "")
		return err
	})
}

func TestPictureHTTP(t *testing.T) {
	s := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: s}, model.RoleReader)
	get := func(url string) (int, analysis.Picture) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		var p analysis.Picture
		_ = json.NewDecoder(strings.NewReader(rec.Body.String())).Decode(&p)
		return rec.Code, p
	}
	code, p := get("/api/picture?mode=target&date=2028-01-01&today=2026-11-07")
	if code != 200 || p.Date != "2028-01-01" || p.Elements["A-001"].In || p.Elements["H-003"].Crit == nil {
		t.Errorf("target state: %d %+v", code, p.Elements["A-001"])
	}
	code, p = get("/api/picture?mode=current&date=2028-01-01&today=2026-11-07")
	if code != 200 || p.Date != "2026-11-07" || !p.Elements["A-001"].In {
		t.Errorf("current state: %d %s", code, p.Date)
	}
	if c := p.Elements["H-001"].Crit; c == nil || c.Value != "business_critical" {
		t.Errorf("current state H-001: %+v", c)
	}
	if p.Next == nil || p.Next.Date != "2027-03-31" || len(p.Milestones) != 4 {
		t.Errorf("dates in the current state: %+v, %d", p.Next, len(p.Milestones))
	}
	if code, _ := get("/api/picture?mode=target&date=morgen"); code != 400 {
		t.Errorf("wrong date: %d", code)
	}
}

// Dates of the initiatives ('Target state after initiative', 'Next change')
func TestPictureMilestones(t *testing.T) {
	s := testkit.FullImport(t)
	p := picture(t, s, model.ModeCurrent, "2026-11-07")
	type ms struct{ date, label, text string }
	var got []ms
	for _, m := range p.Milestones {
		got = append(got, ms{m.Date, m.Label, m.Text})
	}
	want := []ms{
		{"2026-10-31", "Cloud-Backup einführen", "Cloud-Backup-Speicher kommt hinzu"},
		{"2027-03-31", "Migration Altarchiv", "ArchivPro (Altsystem) entfällt; DocuFlow DMS wird geändert"},
		{"2027-06-30", "Serverhardware Werk Bielefeld erneuern", "Server Werk 1 und Server Werk 2 entfallen; Virtualisierungscluster wird geändert"},
		{"2027-12-31", "Einführung neues ERP", "ProFab ERP entfällt; APP01 Anwendungsserver, FinBook Buchhaltung und ShopWerk Webshop werden geändert"},
	} // V-004 is on hold and missing
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dates:\n%v\nexpected\n%v", got, want)
	}
	// choice 'after V-001': the reference date is the end, and V-001 already has its effect there
	var v001 string
	for _, m := range p.Milestones {
		if reflect.DeepEqual(m.Projects, []string{"V-001"}) {
			v001 = m.Date
		}
	}
	if v001 != "2027-12-31" {
		t.Errorf("reference date after V-001: %q", v001)
	}
	expectIn(t, picture(t, s, model.ModeTarget, v001), map[string]bool{"A-001": false})

	// next change: from the current state today, then from date to date
	next := func(mode, date string) string {
		if n := picture(t, s, mode, date).Next; n != nil {
			return n.Date + " " + strings.Join(n.Projects, ",")
		}
		return ""
	}
	for _, c := range [][3]string{
		{model.ModeCurrent, "2026-11-07", "2027-03-31 V-002"},
		{model.ModeTarget, "2026-11-07", "2027-03-31 V-002"},
		{model.ModeTarget, "2027-03-31", "2027-06-30 V-003"}, // on the date itself it already has its effect, the next one is the following
		{model.ModeTarget, "2027-06-30", "2027-12-31 V-001"},
		{model.ModeTarget, "2027-12-31", ""}, // no further change planned
		{model.ModeTarget, "2030-01-01", ""},
	} {
		if got := next(c[0], c[1]); got != c[2] {
			t.Errorf("next change %s %s: %q, expected %q", c[0], c[1], got, c[2])
		}
	}

	// two initiatives with the same end: one entry; an initiative without end is missing
	now := time.Now()
	testkit.Update(t, s, func(tx store.Tx) error {
		if err := maintenance.SetAttr(tx, "V-004", "status", "planned", testkit.Act(now)); err != nil {
			return err
		}
		if err := maintenance.CreateElement(tx, "initiative", "V-009", "Ohne Termin", testkit.Act(now)); err != nil {
			return err
		}
		_, err := maintenance.AddRelation(tx, "affects", "V-009", "A-002", map[string]string{"effect": "retires"}, testkit.Act(now))
		return err
	})
	p = picture(t, s, model.ModeTarget, "2027-07-01")
	if n := len(p.Milestones); n != 4 {
		t.Errorf("dates with the same end: %d, expected 4", n)
	}
	last := p.Milestones[len(p.Milestones)-1]
	if last.Date != "2027-12-31" || !reflect.DeepEqual(last.Projects, []string{"V-001", "V-004"}) ||
		last.Label != "Einführung neues ERP und Webshop-Relaunch" ||
		last.Text != "ProFab ERP entfällt; APP01 Anwendungsserver, FinBook Buchhaltung und ShopWerk Webshop werden geändert" {
		t.Errorf("merged: %+v", last)
	}
	if p.Next == nil || p.Next.Date != "2027-12-31" {
		t.Errorf("next change: %+v", p.Next)
	}
	expectIn(t, picture(t, s, model.ModeTarget, "2030-01-01"), map[string]bool{"A-002": true})
}
