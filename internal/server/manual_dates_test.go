package server

// Dates of an initiative in one step, undo and creation with fields, and the
// lock for a stronger source in /api/state.

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

func postDates(t *testing.T, h http.Handler, key, start, end string) (int, DatesAnswer, string) {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"key": key, "start": start, "end": end})
	rec := call(h, "POST", "/api/manual/dates", string(b), nil)
	var a DatesAnswer
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatalf("answer: %v %s", err, rec.Body.String())
		}
	}
	return rec.Code, a, rec.Body.String()
}

func postUndo(t *testing.T, h http.Handler, u *maintenance.DatesUndo) (int, string) {
	t.Helper()
	b, _ := json.Marshal(u)
	rec := call(h, "POST", "/api/manual/dates/undo", string(b), nil)
	return rec.Code, rec.Body.String()
}

func datesAudit(t *testing.T, r store.Repository, action string) []model.AuditEntry {
	t.Helper()
	var out []model.AuditEntry
	testkit.View(t, r, func(tx store.Tx) (err error) {
		out, _, err = tx.AuditQuery(store.AuditFilter{Action: action, Limit: 100})
		return err
	})
	return out
}

func TestManualDates(t *testing.T) {
	s := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	start0, end0 := attr(t, s, "V-003", model.AttrStartDate).V, attr(t, s, "V-003", model.AttrEndDate).V

	// both dates in one step: manual values, one audit entry
	code, a, raw := postDates(t, h, "V-003", "01.03.2027", "2027-09-30")
	if code != 200 || a.Undo == nil || len(a.NotInEffect) != 0 || a.Message != "" {
		t.Fatalf("set dates: %d %s", code, raw)
	}
	if v := attr(t, s, "V-003", model.AttrStartDate); v.V != "2027-03-01" || v.Src != model.ManualSource {
		t.Errorf("start: %+v", v)
	}
	if v := attr(t, s, "V-003", model.AttrEndDate); v.V != "2027-09-30" || v.Src != model.ManualSource {
		t.Errorf("end: %+v", v)
	}
	if e := datesAudit(t, s, "dates_changed"); len(e) != 1 || !strings.Contains(e[0].Detail, "→") || e[0].Object != "V-003" {
		t.Errorf("audit: %+v", e)
	}
	if b := a.Undo.Before[model.AttrStartDate]; b.Manual {
		t.Errorf("before: no manual value expected: %+v", a.Undo.Before)
	}

	// the same dates again: nothing changes, nothing to undo
	if code, a2, raw := postDates(t, h, "V-003", "2027-03-01", "2027-09-30"); code != 200 || a2.Undo != nil {
		t.Errorf("same dates: %d %s", code, raw)
	}

	// start after end: 400 at the field that changed (the end first), nothing stored
	if code, _, raw := postDates(t, h, "V-003", "2027-10-01", "2027-09-30"); code != 400 || !strings.Contains(raw, `"field":"start_date"`) {
		t.Errorf("start after end, start changed: %d %s", code, raw)
	}
	if code, _, raw := postDates(t, h, "V-003", "2027-10-01", "2027-08-31"); code != 400 || !strings.Contains(raw, `"field":"end_date"`) {
		t.Errorf("start after end, both changed: %d %s", code, raw)
	}
	if v := attr(t, s, "V-003", model.AttrStartDate); v.V != "2027-03-01" {
		t.Errorf("start after rejection: %+v", v)
	}
	// wrong date: 400 at the field
	if code, _, raw := postDates(t, h, "V-003", "31.02.2027", "2027-09-30"); code != 400 || !strings.Contains(raw, `"field":"start_date"`) {
		t.Errorf("wrong date: %d %s", code, raw)
	}
	// element without dates
	if code, _, raw := postDates(t, h, "A-001", "2027-01-01", "2027-02-01"); code != 400 {
		t.Errorf("application: %d %s", code, raw)
	}

	// undo: the import values apply again, one audit entry
	if code, raw := postUndo(t, h, a.Undo); code != 200 {
		t.Fatalf("undo: %d %s", code, raw)
	}
	if v := attr(t, s, "V-003", model.AttrStartDate); v.V != start0 || v.Manual {
		t.Errorf("start after undo: %+v, expected %s", v, start0)
	}
	if v := attr(t, s, "V-003", model.AttrEndDate); v.V != end0 || v.Manual {
		t.Errorf("end after undo: %+v, expected %s", v, end0)
	}
	if e := datesAudit(t, s, "dates_undone"); len(e) != 1 {
		t.Errorf("audit undo: %+v", e)
	}
	// a second undo of the same change: the state is no longer the one after it
	if code, raw := postUndo(t, h, a.Undo); code != 409 {
		t.Errorf("second undo: %d %s", code, raw)
	}

	// undo restores an earlier manual value
	_, first, _ := postDates(t, h, "V-003", "2027-02-01", "2027-08-31")
	_, second, _ := postDates(t, h, "V-003", "2027-04-01", "2027-10-31")
	if first.Undo == nil || second.Undo == nil || !second.Undo.Before[model.AttrEndDate].Manual {
		t.Fatalf("two changes: %+v %+v", first, second)
	}
	if code, raw := postUndo(t, h, second.Undo); code != 200 {
		t.Fatalf("undo second: %d %s", code, raw)
	}
	if v := attr(t, s, "V-003", model.AttrEndDate); v.V != "2027-08-31" || v.Src != model.ManualSource {
		t.Errorf("end after undo of the second change: %+v", v)
	}
}

// An import between the change and the undo: 409, nothing overwritten. The
// import has a lower priority than "manual", so the resolved value stays the
// same; the undo still refuses, because a value of the field changed.
func TestManualDatesUndoAfterImport(t *testing.T) {
	s := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	_, a, raw := postDates(t, h, "V-003", "2027-03-01", "2027-09-30")
	if a.Undo == nil {
		t.Fatalf("set dates: %s", raw)
	}
	res := testkit.ImportSheet(t, s, importer.Sheet{Name: "Vorhaben", Rows: [][]string{{"Kennung", "Ende"}, {"V-003", "31.12.2027"}}},
		model.TypeInitiative, "excel", 50)
	if res.Errors != 0 {
		t.Fatalf("import: %+v", res)
	}
	auditBefore := len(datesAudit(t, s, "dates_undone"))
	code, raw := postUndo(t, h, a.Undo)
	if code != 409 || !strings.Contains(raw, "inzwischen geändert") {
		t.Errorf("undo after import: %d %s", code, raw)
	}
	end := attr(t, s, "V-003", model.AttrEndDate)
	if end.V != "2027-09-30" || end.Src != model.ManualSource || len(end.Alt) != 1 || end.Alt[0].V != "2027-12-31" {
		t.Errorf("end after refused undo: %+v", end)
	}
	if start := attr(t, s, "V-003", model.AttrStartDate); start.V != "2027-03-01" || start.Src != model.ManualSource {
		t.Errorf("start after refused undo: %+v", start)
	}
	if n := len(datesAudit(t, s, "dates_undone")); n != auditBefore {
		t.Errorf("refused undo in the audit log: %d entries", n)
	}
}

func TestManualDatesRights(t *testing.T) {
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
	for _, c := range []struct {
		name string
		h    http.Handler
		key  string
		want int
	}{
		{"reader", lea, "V-001", 403},
		{"maintainer, own initiative", pia, "V-001", 200},
		{"maintainer, foreign initiative", pia, "V-002", 403},
		{"architect", arch, "V-002", 200},
	} {
		code, a, raw := postDates(t, c.h, c.key, "2027-01-01", "2027-12-31")
		if code != c.want {
			t.Errorf("%s: %d %s", c.name, code, raw)
		}
		if code == 200 && c.h != nil {
			if code, raw := postUndo(t, c.h, a.Undo); code != 200 {
				t.Errorf("%s, undo: %d %s", c.name, code, raw)
			}
		}
	}
	// undo of a foreign initiative by the maintainer: 403
	_, a, _ := postDates(t, arch, "V-002", "2027-01-01", "2027-12-31")
	if code, raw := postUndo(t, pia, a.Undo); code != 403 {
		t.Errorf("maintainer undoes foreign initiative: %d %s", code, raw)
	}
	if code, raw := postUndo(t, lea, a.Undo); code != 403 {
		t.Errorf("reader undoes: %d %s", code, raw)
	}
}

// A source with higher priority than "manual": /api/state names it, and the
// answer says that the manual values do not apply.
func TestManualDatesLock(t *testing.T) {
	s := testkit.FullImport(t)
	testkit.Update(t, s, func(tx store.Tx) error { return tx.SetSource("excel", 95) })
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	st := maintState(t, h)
	var v3, a1 *ElementView
	for i := range st.Elements {
		switch st.Elements[i].Key {
		case "V-003":
			v3 = &st.Elements[i]
		case "A-001":
			a1 = &st.Elements[i]
		}
	}
	if v3 == nil || v3.Locked[model.AttrEndDate].Source != "excel" || v3.Locked[model.AttrEndDate].Priority != 95 || v3.Locked[model.AttrStartDate].Source != "excel" {
		t.Fatalf("lock V-003: %+v", v3)
	}
	if a1 == nil || a1.Locked != nil {
		t.Errorf("lock on an application: %+v", a1)
	}
	code, a, raw := postDates(t, h, "V-003", "2027-03-01", "2027-09-30")
	if code != 200 || len(a.NotInEffect) != 2 || !strings.Contains(a.Message, "Vorrang") || !strings.Contains(a.Message, "excel") {
		t.Errorf("dates under a stronger source: %d %s", code, raw)
	}
	if e := datesAudit(t, s, "dates_changed"); len(e) != 1 || !strings.Contains(e[0].Detail, "gelten nicht") {
		t.Errorf("audit: %+v", e)
	}
	// equal priority: the manual value wins as the younger one, no lock
	testkit.Update(t, s, func(tx store.Tx) error { return tx.SetSource("excel", model.ManualPriority) })
	for _, e := range maintState(t, h).Elements {
		if e.Key == "V-003" && e.Locked != nil {
			t.Errorf("lock at equal priority: %+v", e.Locked)
		}
	}
}

func TestManualCreateWithFields(t *testing.T) {
	s := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	create := func(body string) (int, string) {
		rec := call(h, "POST", "/api/manual/element", body, nil)
		return rec.Code, rec.Body.String()
	}
	code, raw := create(`{"type":"initiative","key":"V-010","name":"ERP ablösen","attrs":{"start_date":"01.02.2027","end_date":"2027-06-30","status":"geplant","responsible":""}}`)
	if code != 200 {
		t.Fatalf("create: %d %s", code, raw)
	}
	for f, want := range map[string]string{model.AttrStartDate: "2027-02-01", model.AttrEndDate: "2027-06-30", model.AttrStatus: model.StatusPlanned} {
		if v := attr(t, s, "V-010", f); v.V != want || v.Src != model.ManualSource {
			t.Errorf("%s: %+v", f, v)
		}
	}
	if v := attr(t, s, "V-010", model.AttrResponsible); v.V != "" {
		t.Errorf("empty field stored: %+v", v)
	}
	if e := datesAudit(t, s, "element_created"); len(e) != 1 || !strings.Contains(e[0].Detail, "2027") {
		t.Errorf("audit: %+v", e)
	}
	for body, field := range map[string]string{
		`{"type":"initiative","key":"V-011","name":"x","attrs":{"start_date":"2027-07-01","end_date":"2027-06-30"}}`: model.AttrEndDate,
		`{"type":"initiative","key":"V-011","name":"x","attrs":{"status":"bald"}}`:                                   model.AttrStatus,
		`{"type":"initiative","key":"V-011","name":"x","attrs":{"criticality":"high"}}`:                              "criticality",
	} {
		if code, raw := create(body); code != 400 || !strings.Contains(raw, `"field":"`+field+`"`) {
			t.Errorf("%s: %d %s", body, code, raw)
		}
	}
	testkit.View(t, s, func(tx store.Tx) error {
		if e, _ := tx.Element("V-011"); e != nil {
			t.Error("rejected element was stored")
		}
		return nil
	})
	// without fields as before
	if code, raw := create(`{"type":"application","key":"A-010","name":"Neu"}`); code != 200 {
		t.Errorf("without fields: %d %s", code, raw)
	}
	// a maintainer never creates
	pia := loggedIn(t, &Server{repo: s}, model.RoleMaintainer)
	if rec := call(pia, "POST", "/api/manual/element", `{"type":"initiative","key":"V-012","name":"x"}`, nil); rec.Code != 403 {
		t.Errorf("maintainer creates: %d", rec.Code)
	}
}

// TestStateDatesSwapped: start after end through a changed priority (the check
// of start and end does not look at priorities) is flagged in /api/state; the
// roadmap shows such an initiative with a note instead of failing.
func TestStateDatesSwapped(t *testing.T) {
	s := testkit.FullImport(t)
	testkit.Update(t, s, func(tx store.Tx) error { return tx.SetSource("excel", 95) })
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	swapped := func() map[string]bool {
		out := map[string]bool{}
		for _, e := range maintState(t, h).Elements {
			if e.DatesSwapped {
				out[e.Key] = true
			}
		}
		return out
	}
	if got := swapped(); len(got) != 0 {
		t.Fatalf("swapped in the sample data: %v", got)
	}
	start := attr(t, s, "V-003", model.AttrStartDate).V
	// the manual end lies before the start, but excel still wins: allowed
	if code, _, raw := postDates(t, h, "V-003", start, "2020-01-31"); code != 200 {
		t.Fatalf("dates under a stronger source: %d %s", code, raw)
	}
	if got := swapped(); len(got) != 0 {
		t.Fatalf("swapped while excel wins: %v", got)
	}
	testkit.Update(t, s, func(tx store.Tx) error { return tx.SetSource("excel", 50) })
	if got := swapped(); !got["V-003"] || len(got) != 1 {
		t.Errorf("swapped after the priority change: %v", got)
	}
}

// TestDatesDialogChecksInput: the browser turns an invalid date such as
// 31.09.2027 into an empty value, and the server stores an empty value as an
// emptied date. So the dialog 'Dates' checks both fields before it sends
// anything: an invalid date (validity.badInput) and emptying a date that was
// set are rejected at the field. A static check of web/app.js; the behaviour
// itself was checked in Firefox and Chromium.
func TestDatesDialogChecksInput(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := strings.Index(src, "async function saveDates(")
	if start < 0 {
		t.Fatal("saveDates missing in web/app.js")
	}
	body := src[start:]
	body = body[:strings.Index(body, "\n}\n")]
	post := strings.Index(body, "postJSON('/api/manual/dates'")
	if post < 0 {
		t.Fatal("saveDates does not post to /api/manual/dates")
	}
	for _, want := range []string{"validity.badInput", "'ui.text.date_invalid'", "'ui.text.date_required'", "if (bad) return;"} {
		if i := strings.Index(body, want); i < 0 || i > post {
			t.Errorf("saveDates: %q missing before the request", want)
		}
	}
}

// TestRoadmapDragRules: dragging a bar is a shortcut for the dialog 'Dates'. A
// static check of web/app.js: mouse only, saving only on release through
// /api/manual/dates, Escape cancels, no drag with a lock or swapped dates or
// without the right. The behaviour itself was checked in Firefox and Chromium.
func TestRoadmapDragRules(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := strings.Index(src, "function dragBar(")
	if start < 0 {
		t.Fatal("dragBar missing in web/app.js")
	}
	body := src[start:]
	body = body[:strings.Index(body, "\n}\n")]
	part := func(event string) string {
		i := strings.Index(body, "'"+event+"'")
		if i < 0 {
			t.Fatalf("dragBar: no handler for %s", event)
		}
		rest := body[i:]
		if j := strings.Index(rest[1:], "bar.addEventListener("); j >= 0 {
			rest = rest[:j+1]
		}
		return rest
	}
	// pointerdown on the bar and on the diamond both go through begin()
	begin := strings.Index(body, "const begin = ")
	if begin < 0 || !strings.Contains(body[begin:], "ev.pointerType !== 'mouse'") || !strings.Contains(part("pointerdown"), "begin(ev") {
		t.Error("pointerdown: dragging must be limited to the mouse")
	}
	if strings.Contains(part("pointermove"), "postJSON") {
		t.Error("pointermove must not save")
	}
	if !strings.Contains(part("pointerup"), "postJSON('/api/manual/dates'") {
		t.Error("pointerup must save through /api/manual/dates")
	}
	if !strings.Contains(part("pointerup"), "RM.undo =") {
		t.Error("pointerup must feed the undo bar")
	}
	for _, want := range []string{"'Escape'", "stopImmediatePropagation", "Math.min(s0 + d * DAY, e0)", "Math.max(e0 + d * DAY, s0)"} {
		if !strings.Contains(body, want) {
			t.Errorf("dragBar: %q missing", want)
		}
	}
	for _, want := range []string{
		"const mayEdit = canEdit(p.key) && !p.datesSwapped;",
		"const drag = mayEdit && !lockedAttrs(p).length;",
		"if (mayEdit) dragBar(",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("renderRoadmap: %q missing", want)
		}
	}
}
