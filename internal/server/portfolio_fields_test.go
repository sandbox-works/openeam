package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// Portfolio fields of an application: business value, technical quality and
// rationale follow the right to edit the element, the portfolio decision
// belongs to the administrator on every way.

const decisionAttr = model.AttrPortfolioDecision

func setField(h http.Handler, key, attr, value string) (int, string) {
	b, _ := json.Marshal(map[string]string{"key": key, "attr": attr, "value": value})
	rec := call(h, "POST", "/api/manual/attr", string(b), nil)
	return rec.Code, rec.Body.String()
}

func discard(h http.Handler, key, attr string) (int, string) {
	rec := call(h, "POST", "/api/manual/discard", `{"key":"`+key+`","attr":"`+attr+`"}`, nil)
	return rec.Code, rec.Body.String()
}

// decisions returns the stored decision per source, "" if there is none.
func decisions(t *testing.T, r store.Repository, key string) string {
	t.Helper()
	var out []string
	testkit.View(t, r, func(tx store.Tx) error {
		e, err := tx.Element(key)
		if err != nil || e == nil {
			return err
		}
		for _, v := range e.Attrs[decisionAttr] {
			out = append(out, v.Source+"="+v.V)
		}
		return nil
	})
	return strings.Join(out, " ")
}

// TestPortfolioFieldLimits: 1 to 4 for both axes, only the four decisions,
// only at applications; nothing wrong is stored.
func TestPortfolioFieldLimits(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	clearRatings(t, sv.repo)
	adm := loggedIn(t, sv, model.RoleAdmin)
	for _, attr := range []string{model.AttrBusinessValue, model.AttrTechnicalQuality} {
		for _, v := range []string{"1", "4"} {
			if c, body := setField(adm, "A-001", attr, v); c != 200 {
				t.Errorf("%s %s: %d %s", attr, v, c, body)
			}
		}
		for _, v := range []string{"0", "5", "2,5", "hoch"} {
			if c, body := setField(adm, "A-001", attr, v); c != 400 || !strings.Contains(body, `"field":"`+attr+`"`) {
				t.Errorf("%s %s: %d %s", attr, v, c, body)
			}
		}
		if v := valueOf(t, sv.repo, "A-001", attr, model.ManualSource); v == nil || v.V != "4" {
			t.Errorf("%s stored: %+v", attr, v)
		}
	}
	for _, v := range []string{"tolerieren", "Invest", "migrate", "eliminieren"} {
		if c, body := setField(adm, "A-001", decisionAttr, v); c != 200 {
			t.Errorf("decision %s: %d %s", v, c, body)
		}
	}
	if c, _ := setField(adm, "A-001", decisionAttr, "behalten"); c != 400 {
		t.Errorf("unknown decision: %d", c)
	}
	if got := decisions(t, sv.repo, "A-001"); got != "manual=eliminate" {
		t.Errorf("decision stored: %q", got)
	}
	if c, _ := setField(adm, "I-001", model.AttrBusinessValue, "3"); c != 400 {
		t.Errorf("business value at an IT system: %d", c)
	}
}

// TestPortfolioRightsManual: who may assess and who may decide by hand:
// set, change, empty, discard and create with a decision.
func TestPortfolioRightsManual(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	clearRatings(t, sv.repo)
	h := sv.Routes()
	adm := asUser(t, h, sv.repo, "vera", model.RoleAdmin)
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	pia := asUser(t, h, sv.repo, "pia", model.RoleMaintainer)
	lea := asUser(t, h, sv.repo, "lea", model.RoleReader)
	var piaID string
	testkit.View(t, sv.repo, func(tx store.Tx) error { u, err := tx.UserByName("pia"); piaID = u.ID; return err })
	if rec := call(arch, "POST", "/api/manual/maintainers", `{"key":"A-001","users":["`+piaID+`"]}`, nil); rec.Code != 200 {
		t.Fatalf("maintainer: %d %s", rec.Code, rec.Body.String())
	}

	// assessing: like maintaining
	for _, attr := range []string{model.AttrBusinessValue, model.AttrTechnicalQuality, model.AttrAssessmentNote} {
		for _, c := range []struct {
			name, key string
			h         http.Handler
			want      int
		}{{"admin", "A-001", adm, 200}, {"architect", "A-001", arch, 200}, {"maintainer own", "A-001", pia, 200},
			{"maintainer foreign", "A-002", pia, 403}, {"reader", "A-001", lea, 403}} {
			if code, body := setField(c.h, c.key, attr, "3"); code != c.want {
				t.Errorf("%s %s: %d %s, want %d", c.name, attr, code, body, c.want)
			}
		}
	}

	// deciding: only the administrator, whatever the way
	if c, body := setField(adm, "A-001", decisionAttr, "invest"); c != 200 {
		t.Fatalf("admin decides: %d %s", c, body)
	}
	for name, hh := range map[string]http.Handler{"architect": arch, "maintainer": pia, "reader": lea} {
		for _, v := range []string{"migrate", "invest", ""} {
			if c, _ := setField(hh, "A-001", decisionAttr, v); c != 403 {
				t.Errorf("%s sets decision %q: %d", name, v, c)
			}
		}
		if c, _ := discard(hh, "A-001", decisionAttr); c != 403 {
			t.Errorf("%s discards decision: %d", name, c)
		}
		if got := decisions(t, sv.repo, "A-001"); got != "manual=invest" {
			t.Fatalf("after %s: %q", name, got)
		}
	}
	if _, body := setField(arch, "A-001", decisionAttr, "migrate"); !strings.Contains(body, "Portfolio-Entscheidung") {
		t.Errorf("message does not name the field: %s", body)
	}
	// create with fields
	body := func(key, extra string) string {
		return `{"type":"application","key":"` + key + `","name":"Neu","attrs":{"business_value":"2"` + extra + `}}`
	}
	if rec := call(arch, "POST", "/api/manual/element", body("A-090", `,"portfolio_decision":"invest"`), nil); rec.Code != 403 {
		t.Errorf("architect creates with decision: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		if e, _ := tx.Element("A-090"); e != nil {
			t.Error("element was created despite 403")
		}
		return nil
	})
	if rec := call(arch, "POST", "/api/manual/element", body("A-091", ""), nil); rec.Code != 200 {
		t.Errorf("architect creates with business value: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/manual/element", body("A-092", `,"portfolio_decision":"invest"`), nil); rec.Code != 200 || decisions(t, sv.repo, "A-092") != "manual=invest" {
		t.Errorf("admin creates with decision: %d %s", rec.Code, rec.Body.String())
	}
	if c, body := discard(adm, "A-001", decisionAttr); c != 200 || decisions(t, sv.repo, "A-001") != "" {
		t.Errorf("admin discards: %d %s", c, body)
	}
	// deleting stays as it was: the decision goes with the element
	if rec := call(arch, "POST", "/api/manual/element/delete", `{"key":"A-092"}`, nil); rec.Code != 200 {
		t.Errorf("architect deletes an application with a decision: %d %s", rec.Code, rec.Body.String())
	}
}

const portfolioCSV = "Kennung;Name;Fachlicher Wert;Portfolio-Entscheidung\n" +
	"A-001;ProFab ERP;4;investieren\n" + // equals the value in effect
	"A-002;;3;migrieren\n" + // differs
	"A-003;;2;Quatsch\n" + // not even a valid value
	"A-004;;1;\n"

// importPortfolio imports portfolioCSV in the UI, as a single sheet or as a
// batch, and returns the result of the sheet.
func importPortfolio(t *testing.T, h http.Handler, source string, batch, commit bool) (importer.Result, int, string) {
	t.Helper()
	id := uiUpload(t, h, "portfolio.csv", []byte(portfolioCSV))
	step := "preview"
	if commit {
		step = "commit"
	}
	if batch {
		b, _ := json.Marshal(importer.BatchRequest{UploadID: id, Source: source, Priority: 50, Items: []importer.BatchItem{{Sheet: "CSV", Target: "application"}}})
		rec := call(h, "POST", "/api/import/batch/"+step, string(b), nil)
		var res importer.BatchResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || len(res.Sheets) != 1 {
			return importer.Result{}, rec.Code, rec.Body.String()
		}
		return res.Sheets[0].Result, 200, rec.Body.String()
	}
	// mayDecide in the body must not help
	rec := call(h, "POST", "/api/import/"+step, `{"uploadId":"`+id+`","sheet":"CSV","target":"application","keyColumn":"Kennung","source":"`+source+`","priority":50,
		"MayDecide":true,"mayDecide":true,"mapping":{"Name":"name","Fachlicher Wert":"business_value","Portfolio-Entscheidung":"portfolio_decision"}}`, nil)
	var res importer.Result
	json.Unmarshal(rec.Body.Bytes(), &res)
	return res, rec.Code, rec.Body.String()
}

func notesOf(res importer.Result) map[string]string {
	out := map[string]string{}
	for _, d := range res.Details {
		if len(d.Notes) > 0 {
			out[d.Key] = strings.Join(d.Notes, "|")
		}
	}
	return out
}

// TestPortfolioImportRights: an architect's import leaves only the decision
// out, with a note where the file differs from the value in effect; the
// administrator's import stores it. Single sheet and batch, preview and commit.
func TestPortfolioImportRights(t *testing.T) {
	for _, batch := range []bool{false, true} {
		sv := &Server{repo: testkit.FullImport(t)}
		clearRatings(t, sv.repo)
		h := sv.Routes()
		adm := asUser(t, h, sv.repo, "vera", model.RoleAdmin)
		arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
		if c, body := setField(adm, "A-001", decisionAttr, "invest"); c != 200 {
			t.Fatalf("admin: %d %s", c, body)
		}
		for _, commit := range []bool{false, true} {
			res, code, raw := importPortfolio(t, arch, "bewertung", batch, commit)
			notes := notesOf(res)
			if code != 200 || res.Errors != 0 || len(notes) != 2 || !strings.Contains(notes["A-002"], "„migrieren“") || !strings.Contains(notes["A-003"], "„Quatsch“") {
				t.Errorf("batch %v commit %v: %d notes %v errors %d %s", batch, commit, code, notes, res.Errors, raw)
			}
			if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "2 Zeilen") {
				t.Errorf("batch %v commit %v: warnings %q", batch, commit, res.Warnings)
			}
		}
		for key, want := range map[string]string{"A-001": "manual=invest", "A-002": "", "A-003": "", "A-004": ""} {
			if got := decisions(t, sv.repo, key); got != want {
				t.Errorf("batch %v: %s after the architect's import %q, want %q", batch, key, got, want)
			}
		}
		if v := valueOf(t, sv.repo, "A-002", model.AttrBusinessValue, "bewertung"); v == nil || v.V != "3" {
			t.Errorf("batch %v: rest of the row not imported: %+v", batch, v)
		}
		res, code, raw := importPortfolio(t, adm, "bewertung", batch, true)
		if code != 200 || len(notesOf(res)) != 0 || res.Errors != 1 { // the invalid value is an error for the administrator
			t.Errorf("batch %v admin: %d %s", batch, code, raw)
		}
		if got := decisions(t, sv.repo, "A-002"); got != "bewertung=migrate" {
			t.Errorf("batch %v: admin's import %q", batch, got)
		}
		// a second source by hand: conflict, the manual value wins
		if c, body := setField(adm, "A-002", decisionAttr, "eliminate"); c != 200 {
			t.Fatalf("%d %s", c, body)
		}
		res, _, _ = importPortfolio(t, adm, "bewertung", batch, true)
		found := false
		for _, c := range res.Conflicts {
			found = found || c.Key == "A-002" && c.Attr == decisionAttr && c.Winner.V == "eliminate"
		}
		if !found {
			t.Errorf("batch %v: no conflict at A-002: %+v", batch, res.Conflicts)
		}
		// the architect's import does not touch what the administrator imported under the same source
		importPortfolio(t, arch, "bewertung", batch, true)
		if got := decisions(t, sv.repo, "A-002"); !strings.Contains(got, "bewertung=migrate") || !strings.Contains(got, "manual=eliminate") {
			t.Errorf("batch %v: %q", batch, got)
		}
	}
}

// TestPortfolioExportAgain: an export with decisions, imported again by an
// architect, is quiet: no note, no warning, nothing changed.
func TestPortfolioExportAgain(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	clearRatings(t, sv.repo)
	h := sv.Routes()
	adm := asUser(t, h, sv.repo, "vera", model.RoleAdmin)
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	for attr, v := range map[string]string{model.AttrBusinessValue: "4", model.AttrTechnicalQuality: "2", decisionAttr: "migrate", model.AttrAssessmentNote: "Support endet"} {
		if c, body := setField(adm, "A-001", attr, v); c != 200 {
			t.Fatalf("%s: %d %s", attr, c, body)
		}
	}
	for _, lng := range []string{"de", "en"} {
		data, _ := exportOf(t, sv.repo, lng)
		id := uiUpload(t, arch, "ausfuhr.xlsx", data)
		sheet := model.TypeLabel(lng, "application")
		b, _ := json.Marshal(importer.BatchRequest{UploadID: id, Source: "ausfuhr-" + lng, Priority: 40, Items: []importer.BatchItem{{Sheet: sheet, Target: "application"}}})
		rec := call(arch, "POST", "/api/import/batch/commit", string(b), nil)
		var res importer.BatchResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
			t.Fatalf("%s: %d %s", lng, rec.Code, rec.Body.String())
		}
		r := res.Sheets[0].Result
		if r.Errors != 0 || r.Changed != 0 || len(r.Warnings) != 0 || len(notesOf(r)) != 0 {
			t.Errorf("%s: %+v", lng, r)
		}
		if got := decisions(t, sv.repo, "A-001"); got != "manual=migrate" {
			t.Errorf("%s: %q", lng, got)
		}
		if v := valueOf(t, sv.repo, "A-001", model.AttrTechnicalQuality, "ausfuhr-"+lng); v == nil || v.V != "2" {
			t.Errorf("%s: quality not in the export: %+v", lng, v)
		}
	}
}

// TestPortfolioDeliveryNever: a delivery key reads the decision but never
// sets, empties, imports or withdraws it, even under a source an
// administrator has imported a decision with.
func TestPortfolioDeliveryNever(t *testing.T) {
	f := v1Setup(t)
	clearRatings(t, f.r)
	_, key := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "Bewertung", Role: model.TokenDeliver, Source: "bewertung", Priority: 50})
	adm := asUser(t, f.h, f.r, "vera", model.RoleAdmin)
	if res, code, raw := importPortfolio(t, adm, "bewertung", false, true); code != 200 || res.Changed+res.Unchanged != 3 {
		t.Fatalf("admin's import: %d %s", code, raw)
	}
	const before = "bewertung=migrate"
	same := func(name string) {
		t.Helper()
		if got := decisions(t, f.r, "A-002"); got != before {
			t.Errorf("%s: decision %q, want %q", name, got, before)
		}
	}
	same("import")
	for _, v := range []string{`"invest"`, `"migrate"`, `""`, `null`} {
		body := `{"key":"A-002","type":"application","attrs":{"business_value":"1","portfolio_decision":` + v + `}}`
		code, raw := send(t, f.h, key, "PUT", "/api/v1/elements/A-002", body, nil)
		wantCode(t, "PUT "+v, code, raw, 400, "field_not_deliverable")
		same("PUT " + v)
		code, raw = send(t, f.h, key, "POST", "/api/v1/elements/bulk", `{"items":[`+body+`]}`, nil)
		if !strings.Contains(raw, "field_not_deliverable") {
			t.Errorf("bulk %s: %d %s", v, code, raw)
		}
		same("bulk " + v)
	}
	if v := valueOf(t, f.r, "A-002", model.AttrBusinessValue, "bewertung"); v == nil || v.V != "3" {
		t.Errorf("rejected delivery changed the business value: %+v", v)
	}
	// the other fields can be delivered, the decision can be read
	if code, raw := send(t, f.h, key, "PUT", "/api/v1/elements/A-002", `{"key":"A-002","type":"application","attrs":{"business_value":"2","technical_quality":"1","assessment_note":"alt"}}`, nil); code != 200 {
		t.Errorf("deliver ratings: %d %s", code, raw)
	}
	var el APIElement
	if code, raw := send(t, f.h, f.read, "GET", "/api/v1/elements/A-002", "", &el); code != 200 || el.Attrs[decisionAttr] != "migrate" {
		t.Errorf("read: %d %s", code, raw)
	}
	// file import with the key: left out with a note
	csv := strings.Replace(portfolioCSV, "A-002;;3;migrieren", "A-002;;3;eliminieren", 1)
	var res APIImportResult
	code, raw := importVia(t, f.h, key, map[string]string{"target": "application",
		"mapping": `{"keyColumn":"Kennung","columns":{"Name":"name","Fachlicher Wert":"business_value","Portfolio-Entscheidung":"portfolio_decision"}}`}, "portfolio.csv", []byte(csv), &res)
	if code != 200 || len(res.Sheets) != 1 {
		t.Fatalf("file import: %d %s", code, raw)
	}
	if n := notesOf(res.Sheets[0].Result); !strings.Contains(n["A-002"], "eliminate") && !strings.Contains(n["A-002"], "eliminieren") {
		t.Errorf("file import: notes %v", n)
	}
	same("file import")
	// withdrawing all values of the source keeps the decision
	if code, raw := send(t, f.h, key, "DELETE", "/api/v1/elements/A-002", "", nil); code != 204 {
		t.Errorf("withdraw: %d %s", code, raw)
	}
	same("withdraw")
	if v := valueOf(t, f.r, "A-002", model.AttrBusinessValue, "bewertung"); v != nil {
		t.Errorf("withdraw left the business value: %+v", v)
	}
}

// TestPortfolioTenantRole: in multi-tenant mode the role in the tenant
// counts, not the one at the account or in another tenant.
func TestPortfolioTenantRole(t *testing.T) {
	m := newMulti(t)
	m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleArchitect})
	m.person(t, "sys", model.RoleAdmin, map[int64]string{1: model.RoleArchitect})
	for _, c := range []struct {
		name string
		n    int64
		want int
	}{{"sys", 1, 403}, {"anna", 1, 200}, {"anna", 2, 403}} {
		h, _ := m.login(t, c.name, c.n)
		call(h, "POST", "/api/manual/element", `{"type":"application","key":"A-1","name":"X"}`, nil)
		if code, body := setField(h, "A-1", decisionAttr, "invest"); code != c.want {
			t.Errorf("%s in tenant %d: %d %s, want %d", c.name, c.n, code, body, c.want)
		}
		res, code, raw := importPortfolio(t, h, "datei", false, false)
		if notes := len(notesOf(res)) > 0; code != 200 || notes != (c.want == 403) {
			t.Errorf("%s in tenant %d: import %d %s", c.name, c.n, code, raw)
		}
	}
}

// TestPortfolioSchemaUnchanged: the new fields need no migration; the
// schema stays at 14.
func TestPortfolioSchemaUnchanged(t *testing.T) {
	ms, err := store.Migrations()
	if n := len(ms); err != nil || n != 14 {
		t.Errorf("schema version %d: the portfolio fields need none, adjust this test only with a new migration", n)
	}
}

// TestPortfolioFieldUI: pencil and discard ask for the right of the field.
func TestPortfolioFieldUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{
		"decide: 'portfolio_decide'",
		"const canField = (k, attr) => canEdit(k) && (attr !== K.attr.portfolio_decision || can(R.decide));",
		"canField(k, ad.name) ? h('button', { type: 'button', class: 'icon', title: t('ui.hint.edit')",
		"if (a.manual && canField(e.key, ad.name)) {",
		"out.push(...importNotes(r.details));", "out.push(...importNotes(res.details));",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js misses %q", want)
		}
	}
}
