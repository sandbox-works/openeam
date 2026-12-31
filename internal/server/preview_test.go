package server

// Preview of consequences before a change of start, end or status of an
// initiative : the same change as the save in a transaction that is rolled
// back, compared before against after; 409 if the values changed since the
// preview; only who may save gets a preview.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// previewAnswer is the answer of a preview as the UI reads it.
type previewAnswer struct {
	analysis.Consequences
	Expect    maintenance.Expect `json:"expect"`
	Unchanged bool               `json:"unchanged"`
}

func fixToday(t *testing.T) {
	t.Helper()
	old := apiToday
	apiToday = func() string { return compareToday }
	t.Cleanup(func() { apiToday = old })
}

func postPreview(t *testing.T, h http.Handler, path string, body map[string]any) (int, previewAnswer, string) {
	t.Helper()
	body["preview"] = true
	b, _ := json.Marshal(body)
	rec := call(h, "POST", path, string(b), nil)
	var a previewAnswer
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatalf("answer: %v %s", err, rec.Body.String())
		}
	}
	return rec.Code, a, rec.Body.String()
}

func keysOf(l []analysis.ElemChange) []string {
	out := []string{}
	for _, c := range l {
		out = append(out, c.Key)
	}
	return out
}

func gapIDs(l []analysis.GapChange) []string {
	out := []string{}
	for _, g := range l {
		out = append(out, g.Kind+":"+g.Gap.Key)
	}
	slices.Sort(out)
	return out
}

// pictureAndGaps calculates, without the preview, the target state at date
// and the gaps of the current state today, for the comparison with the
// state after saving.
func pictureAndGaps(t *testing.T, r store.Repository, date string, lead int) (map[string]bool, map[string]bool) {
	t.Helper()
	in, gaps := map[string]bool{}, map[string]bool{}
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		pic, err := analysis.BuildPicture(tx, prio, "de", model.ModeTarget, date, compareToday)
		if err != nil {
			return err
		}
		for k, e := range pic.Elements {
			in[k] = e.In
		}
		rep, err := analysis.Gaps(tx, "de", compareToday, lead)
		for _, k := range rep.Kinds {
			for _, g := range k.Items {
				gaps[k.ID+":"+g.Key] = true
			}
		}
		return err
	})
	return in, gaps
}

// TestPreviewLater: moving the end of V-006 (A-020 new, successor of
// ShopWerk) from 31.12.2031 to 31.12.2027 closes the support gap of A-003
// today (lead 26), and the target state at the earlier end shows A-020 new
// and SalesPilot and ShopWerk removed; plan states in the period are
// listed, others not, without their own gap analysis. The manual end differs from the imported one: a new
// conflict today, as after saving. In the landscape A-020 has its own
// 'Valid from' (31.12.2031), which takes precedence over the end of the
// initiative; the test removes it, so that the end of V-006 counts. The
// preview stores nothing; after saving, picture and gaps are exactly what
// the preview said.
func TestPreviewLater(t *testing.T) {
	fixToday(t)
	r := laterLandscape(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleArchitect)
	testkit.Update(t, r, func(tx store.Tx) error {
		e, err := tx.Element("A-020")
		if err != nil {
			return err
		}
		delete(e.Attrs, model.AttrValidFrom)
		return tx.PutElement(e)
	})
	createPlan(t, h, `{"name":"Mitte 2029","date":"2029-06-30"}`)
	createPlan(t, h, `{"name":"Ende 2032","date":"2032-12-31"}`)
	createPlan(t, h, `{"name":"Vorher","date":"2027-06-30"}`)
	snap := dataSnapshot(t, r)
	inBefore, gapsBefore := pictureAndGaps(t, r, "2027-12-31", 26)

	code, a, raw := postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-006", "start": "2027-01-01", "end": "2027-12-31", "lead": 26})
	if code != 200 {
		t.Fatalf("preview: %d %s", code, raw)
	}
	if got := dataSnapshot(t, r); got != snap {
		t.Fatal("the preview changed data or the audit log")
	}
	if a.EffectBefore != "2031-12-31" || a.EffectAfter != "2027-12-31" || a.From != "2027-12-31" || a.Until != "2031-12-30" || a.None || a.Unchanged {
		t.Errorf("period: %+v", a.Consequences)
	}
	if got := gapIDs(a.Today.Closed); !slices.Contains(got, model.GapSupport+":A-003") || !slices.Equal(gapIDs(a.Today.New), []string{model.GapConflict + ":V-006"}) {
		t.Errorf("gaps today: closed %v, new %v", got, gapIDs(a.Today.New))
	}
	if a.Target == nil || a.Target.Date != "2027-12-31" {
		t.Fatalf("target: %+v", a.Target)
	}
	if got := keysOf(a.Target.New); !slices.Equal(got, []string{"A-020"}) {
		t.Errorf("new at 31.12.2027: %v", got)
	}
	if got := keysOf(a.Target.Gone); !slices.Equal(got, []string{"A-002", "A-003"}) {
		t.Errorf("removed at 31.12.2027: %v", got)
	}
	if got := keysOf(a.Target.Changed); !slices.Equal(got, []string{"A-004", "A-006"}) {
		t.Errorf("changed at 31.12.2027: %v", got)
	}
	for _, c := range a.Target.Gone {
		if c.Reason != "V-006" || len(c.Effects) != 1 || c.Effects[0].Effect != model.EffectReplaces {
			t.Errorf("reason of %s: %+v", c.Key, c)
		}
	}
	var names []string
	for _, p := range a.Plans {
		names = append(names, p.Name)
		if p.Gaps != nil || len(p.New) != 1 { // gaps only today and at the start of the period
			t.Errorf("plan state %s: %+v", p.Name, p.StateDiff)
		}
	}
	if !slices.Equal(names, []string{"Mitte 2029"}) {
		t.Errorf("plan states in the period: %v", names)
	}
	if a.NextBefore == nil || a.NextAfter == nil || a.NextBefore.Date != a.NextAfter.Date {
		t.Errorf("next change: %+v → %+v", a.NextBefore, a.NextAfter)
	}
	if got := a.Expect[model.AttrEndDate]; len(got) != 1 || got[0].V != "2031-12-31" {
		t.Errorf("expect: %+v", a.Expect)
	}

	// save with the values of the preview: the result is what the preview said
	b, _ := json.Marshal(map[string]any{"key": "V-006", "start": "2027-01-01", "end": "2027-12-31", "expect": a.Expect})
	if rec := call(h, "POST", "/api/manual/dates", string(b), nil); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	inAfter, gapsAfter := pictureAndGaps(t, r, "2027-12-31", 26)
	var gone, added []string
	for k, was := range inBefore {
		switch {
		case was && !inAfter[k]:
			gone = append(gone, k)
		case !was && inAfter[k]:
			added = append(added, k)
		}
	}
	slices.Sort(gone)
	slices.Sort(added)
	if !slices.Equal(gone, keysOf(a.Target.Gone)) || !slices.Equal(added, keysOf(a.Target.New)) {
		t.Errorf("after saving: removed %v, new %v; preview %v, %v", gone, added, keysOf(a.Target.Gone), keysOf(a.Target.New))
	}
	var closed, opened []string
	for k := range gapsBefore {
		if !gapsAfter[k] {
			closed = append(closed, k)
		}
	}
	for k := range gapsAfter {
		if !gapsBefore[k] {
			opened = append(opened, k)
		}
	}
	slices.Sort(closed)
	slices.Sort(opened)
	if !slices.Equal(closed, gapIDs(a.Today.Closed)) || !slices.Equal(opened, gapIDs(a.Today.New)) {
		t.Errorf("gaps after saving: closed %v, new %v; preview %v, %v", closed, opened, gapIDs(a.Today.Closed), gapIDs(a.Today.New))
	}
}

// TestPreviewNordwind: the earlier end is the date of the target state; a
// change of the start only has no consequences; 'on hold' back to 'planned'
// takes effect from the end on, without an end of the period; 'Next change'
// moves.
func TestPreviewNordwind(t *testing.T) {
	fixToday(t)
	r := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleArchitect)

	// V-001 earlier: 31.12.2027 → 30.06.2027
	code, a, raw := postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-01-01", "end": "2027-06-30"})
	if code != 200 || a.From != "2027-06-30" || a.Until != "2027-12-30" || a.Target == nil {
		t.Fatalf("V-001: %d %s", code, raw)
	}
	if got := keysOf(a.Target.Gone); !slices.Equal(got, []string{"A-001"}) || a.Target.Gone[0].Postponed {
		t.Errorf("V-001 removed: %v", a.Target.Gone)
	}
	if got := keysOf(a.Target.Changed); !slices.Equal(got, []string{"A-003", "A-005", "I-002"}) {
		t.Errorf("V-001 changed: %v", got)
	}
	// the same end later again (the other way round): the same date, other direction
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-003", "start": "2026-11-01", "end": "2027-09-30"})
	if code != 200 || a.From != "2027-06-30" || a.Until != "2027-09-29" || a.Target == nil || len(a.Target.New) != 2 || len(a.Target.Gone) != 0 {
		t.Errorf("V-003 later: %d %s", code, raw)
	}

	// only the start: target state the same; the manual start differs from
	// the imported one, so the only consequence is a new conflict today
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-03-01", "end": "2027-12-31"})
	if code != 200 || a.None || a.From != "" || a.Target != nil || len(a.Plans) != 0 || a.Unchanged ||
		!slices.Equal(gapIDs(a.Today.New), []string{model.GapConflict + ":V-001"}) || len(a.Today.Closed) != 0 {
		t.Errorf("only the start: %d %s", code, raw)
	}
	if len(a.Today.New) != 1 {
		t.Fatalf("only the start: %+v", a.Today)
	}
	if c := a.Today.New[0].Cause; c != "Handwert weicht vom Wert aus excel ab; beide Werte bleiben sichtbar." {
		t.Errorf("cause of the conflict: %q", c)
	}
	// with a manual start already there: no consequences at all
	if code, _, raw := postDates(t, h, "V-001", "2027-03-01", "2027-12-31"); code != 200 {
		t.Fatalf("set start: %d %s", code, raw)
	}
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-02-01", "end": "2027-12-31"})
	if code != 200 || !a.None || a.Unchanged {
		t.Errorf("only the start again: %d %s", code, raw)
	}
	// nothing changes at all
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-03-01", "end": "2027-12-31"})
	if code != 200 || !a.None || !a.Unchanged {
		t.Errorf("same dates: %d %s", code, raw)
	}

	// V-001 later (31.12.2027 → 31.12.2028): ProFab ERP stays in the period and
	// the changes come later; marked as postponed, the gap at ProFab ERP is new
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-03-01", "end": "2028-12-31"})
	if code != 200 || a.Target == nil || keysOf(a.Target.New)[0] != "A-001" || !a.Target.New[0].Postponed || len(a.Target.Changed) != 3 || !a.Target.Changed[0].Postponed {
		t.Fatalf("V-001 later: %d %s", code, raw)
	}
	if got := gapIDs(a.Target.Gaps.New); !slices.Contains(got, model.GapSupport+":A-001") {
		t.Errorf("V-001 later, new gaps: %v", got)
	}
	if got := gapIDs(a.Target.Gaps.Closed); !slices.Equal(got, []string{model.GapCapability + ":F-002", model.GapCapability + ":F-004"}) {
		t.Errorf("V-001 later, closed gaps: %v", got)
	}
	// V-004 'on hold' → 'planned': takes effect from 31.12.2027 on, no end of the period
	code, a, raw = postPreview(t, h, "/api/manual/attr", map[string]any{"key": "V-004", "attr": model.AttrStatus, "value": model.StatusPlanned})
	if code != 200 || a.EffectBefore != "" || a.From != "2027-12-31" || a.Until != "" || a.Target == nil {
		t.Fatalf("V-004 status: %d %s", code, raw)
	}
	if got := keysOf(a.Target.Changed); !slices.Equal(got, []string{"A-003"}) || a.Target.Changed[0].Reason != "V-004" {
		t.Errorf("V-004 changed: %+v", a.Target.Changed)
	}
	if got := a.Expect[model.AttrStatus]; len(got) != 1 || got[0].V != model.StatusOnHold {
		t.Errorf("expect status: %+v", a.Expect)
	}

	// V-002 earlier: the next change after today moves to 01.02.2027
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-002", "start": "2026-09-01", "end": "2027-02-01"})
	if code != 200 || a.NextBefore == nil || a.NextAfter == nil || a.NextBefore.Date != "2027-03-31" || a.NextAfter.Date != "2027-02-01" || a.None {
		t.Errorf("next change: %d %s", code, raw)
	}
}

// TestPreviewRejections: a preview checks like the save (rights, values,
// start not after end, only start, end and status of an initiative).
func TestPreviewRejections(t *testing.T) {
	fixToday(t)
	sv := &Server{repo: testkit.FullImport(t)}
	h := sv.Routes()
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	pia := asUser(t, h, sv.repo, "pia", model.RoleMaintainer)
	lea := asUser(t, h, sv.repo, "lea", model.RoleReader)
	var pid string
	testkit.View(t, sv.repo, func(tx store.Tx) error { u, err := tx.UserByName("pia"); pid = u.ID; return err })
	b, _ := json.Marshal(map[string]any{"key": "V-001", "users": []string{pid}})
	if rec := call(arch, "POST", "/api/manual/maintainers", string(b), nil); rec.Code != 200 {
		t.Fatalf("maintainers: %d %s", rec.Code, rec.Body.String())
	}
	snap := dataSnapshot(t, sv.repo)
	dates := func(key, start, end string) map[string]any {
		return map[string]any{"key": key, "start": start, "end": end}
	}
	for _, c := range []struct {
		name  string
		h     http.Handler
		path  string
		body  map[string]any
		want  int
		field string
	}{
		{"reader", lea, "/api/manual/dates", dates("V-001", "2027-01-01", "2027-06-30"), 403, ""},
		{"reader, status", lea, "/api/manual/attr", map[string]any{"key": "V-004", "attr": "status", "value": "planned"}, 403, ""},
		{"maintainer, own initiative", pia, "/api/manual/dates", dates("V-001", "2027-01-01", "2027-06-30"), 200, ""},
		{"maintainer, foreign initiative", pia, "/api/manual/dates", dates("V-002", "2027-01-01", "2027-06-30"), 403, ""},
		{"maintainer, foreign status", pia, "/api/manual/attr", map[string]any{"key": "V-004", "attr": "status", "value": "planned"}, 403, ""},
		{"start after end", arch, "/api/manual/dates", dates("V-001", "2028-01-01", "2027-06-30"), 400, model.AttrEndDate},
		{"no date", arch, "/api/manual/dates", dates("V-001", "2027-01-01", "bald"), 400, model.AttrEndDate},
		{"unknown key", arch, "/api/manual/dates", dates("V-999", "2027-01-01", "2027-06-30"), 400, ""},
		{"not an initiative", arch, "/api/manual/attr", map[string]any{"key": "A-001", "attr": "lifecycle_status", "value": "retired"}, 400, "lifecycle_status"},
		{"other field", arch, "/api/manual/attr", map[string]any{"key": "V-001", "attr": "name", "value": "X"}, 400, "name"},
		{"unknown status", arch, "/api/manual/attr", map[string]any{"key": "V-001", "attr": "status", "value": "soon"}, 400, "status"},
		{"lead out of range", arch, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-01-01", "end": "2027-06-30", "lead": 99}, 400, "lead"},
	} {
		code, _, raw := postPreview(t, c.h, c.path, c.body)
		if code != c.want {
			t.Errorf("%s: %d %s", c.name, code, raw)
			continue
		}
		if c.field != "" {
			var e struct{ Field string }
			if json.Unmarshal([]byte(raw), &e); e.Field != c.field {
				t.Errorf("%s: field %q, expected %q: %s", c.name, e.Field, c.field, raw)
			}
		}
	}
	if got := dataSnapshot(t, sv.repo); got != snap {
		t.Error("a preview changed data or the audit log")
	}
}

// TestPreviewStale: a save with the values of the preview is refused with 409
// if the dates or the status changed in between, for example by an import;
// nothing is stored. Without expect the save works as before.
func TestPreviewStale(t *testing.T) {
	fixToday(t)
	r := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleArchitect)
	importValue := func(key, attr, v string) {
		t.Helper()
		testkit.Update(t, r, func(tx store.Tx) error {
			e, err := tx.Element(key)
			if err != nil {
				return err
			}
			importer.SetValue(e.Attrs, attr, "excel", v, "", "", time.Now().Add(time.Minute))
			return tx.PutElement(e)
		})
	}
	save := func(path string, body map[string]any) (int, string) {
		b, _ := json.Marshal(body)
		rec := call(h, "POST", path, string(b), nil)
		return rec.Code, rec.Body.String()
	}

	// dates: an import in between → 409, nothing stored
	_, a, _ := postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-01-01", "end": "2027-06-30"})
	importValue("V-001", model.AttrEndDate, "2028-03-31")
	snap := dataSnapshot(t, r)
	code, raw := save("/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-01-01", "end": "2027-06-30", "expect": a.Expect})
	if code != 409 || !strings.Contains(raw, "seit der Vorschau") {
		t.Errorf("dates after an import: %d %s", code, raw)
	}
	if dataSnapshot(t, r) != snap {
		t.Error("409, but data changed")
	}
	// a new preview, then the save works
	_, a, _ = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-01-01", "end": "2027-06-30"})
	if code, raw := save("/api/manual/dates", map[string]any{"key": "V-001", "start": "2027-01-01", "end": "2027-06-30", "expect": a.Expect}); code != 200 {
		t.Errorf("save after a new preview: %d %s", code, raw)
	}
	if v := attr(t, r, "V-001", model.AttrEndDate); v.V != "2027-06-30" || v.Src != model.ManualSource {
		t.Errorf("end after saving: %+v", v)
	}

	// status: the same in the side panel
	_, a, _ = postPreview(t, h, "/api/manual/attr", map[string]any{"key": "V-004", "attr": "status", "value": "planned"})
	importValue("V-004", model.AttrStatus, model.StatusInProgress)
	code, raw = save("/api/manual/attr", map[string]any{"key": "V-004", "attr": "status", "value": "planned", "expect": a.Expect})
	if code != 409 || !strings.Contains(raw, "Status") {
		t.Errorf("status after an import: %d %s", code, raw)
	}
	// without expect (as): saved
	if code, raw := save("/api/manual/attr", map[string]any{"key": "V-004", "attr": "status", "value": "planned"}); code != 200 {
		t.Errorf("save without expect: %d %s", code, raw)
	}
}

// TestPreviewOptions: without gaps per plan state the plan states in the
// period have no gap analysis, except one at the date of the target state; a
// cancelled request stops the calculation.
func TestPreviewOptions(t *testing.T) {
	r := laterLandscape(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleArchitect)
	createPlan(t, h, `{"name":"Mitte 2029","date":"2029-06-30"}`)
	createPlan(t, h, `{"name":"Ende 2027","date":"2027-12-31"}`)
	run := func(ctx context.Context, opt analysis.PreviewOptions) (*maintenance.PreviewAnswer, error) {
		var out *maintenance.PreviewAnswer
		err := r.Preview(func(tx store.Tx) (err error) {
			out, err = maintenance.PreviewDates(tx, "V-006", "2027-01-01", "2027-12-31", testkit.Act(time.Now()),
				maintenance.PreviewContext{Ctx: ctx, Lng: "de", Today: compareToday, Lead: 18, Opt: opt})
			return err
		})
		return out, err
	}
	a, err := run(context.Background(), analysis.PreviewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Plans) != 2 || a.Plans[0].Gaps == nil || a.Plans[1].Gaps != nil {
		t.Errorf("without gaps per plan state: %+v", a.Plans)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := run(ctx, analysis.PreviewOptions{PlanGaps: true}); err != context.Canceled {
		t.Errorf("cancelled: %v", err)
	}
}
