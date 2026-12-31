package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// Portfolio calculation on Nordwind with business units, today fixed to
// 07.11.2026. The sample file has no ratings; the tests enter them.

const portfolioToday = "2026-11-07"

type portfolioFixture struct {
	r   store.Repository
	h   http.Handler // all routes
	adm http.Handler
}

// clearRatings takes the four portfolio fields off all applications: the
// sample data is fully rated, tests of the rules enter their own ratings.
func clearRatings(t *testing.T, r store.Repository) {
	t.Helper()
	testkit.Update(t, r, func(tx store.Tx) error {
		els, err := tx.Elements()
		if err != nil {
			return err
		}
		for _, e := range els {
			if e.Type != model.TypeApplication {
				continue
			}
			for _, a := range []string{model.AttrBusinessValue, model.AttrTechnicalQuality, decisionAttr, model.AttrAssessmentNote} {
				delete(e.Attrs, a)
			}
			if err := tx.PutElement(e); err != nil {
				return err
			}
		}
		return nil
	})
}

// portfolioSetup is Nordwind with organization units, without the ratings of
// the sample data.
func portfolioSetup(t *testing.T) *portfolioFixture {
	t.Helper()
	f := ratedSetup(t)
	clearRatings(t, f.r)
	return f
}

// ratedSetup is Nordwind with organization units, rated as in the sample data.
func ratedSetup(t *testing.T) *portfolioFixture {
	t.Helper()
	old := apiToday
	apiToday = func() string { return portfolioToday }
	t.Cleanup(func() { apiToday = old })
	repo := testkit.FullImport(t)
	testkit.FBImport(t, repo)
	sv := &Server{repo: repo}
	h := sv.Routes()
	return &portfolioFixture{r: sv.repo, h: h, adm: asUser(t, h, sv.repo, "vera", model.RoleAdmin)}
}

func (f *portfolioFixture) set(t *testing.T, key string, kv ...string) {
	t.Helper()
	for i := 0; i < len(kv); i += 2 {
		if c, body := setField(f.adm, key, kv[i], kv[i+1]); c != 200 {
			t.Fatalf("%s %s=%s: %d %s", key, kv[i], kv[i+1], c, body)
		}
	}
}

func (f *portfolioFixture) rate(t *testing.T, key, value, quality, decision, note string) {
	t.Helper()
	f.set(t, key, model.AttrBusinessValue, value, model.AttrTechnicalQuality, quality, decisionAttr, decision, model.AttrAssessmentNote, note)
}

func (f *portfolioFixture) relate(t *testing.T, typ, from, to, effect string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"type": typ, "from": from, "to": to, "attrs": map[string]string{"effect": effect}})
	if effect == "" {
		b, _ = json.Marshal(map[string]any{"type": typ, "from": from, "to": to})
	}
	if rec := call(f.adm, "POST", "/api/manual/relation", string(b), nil); rec.Code != 200 {
		t.Fatalf("%s: %d %s", b, rec.Code, rec.Body.String())
	}
}

func (f *portfolioFixture) create(t *testing.T, typ, key, name string, attrs map[string]string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"type": typ, "key": key, "name": name, "attrs": attrs})
	if rec := call(f.adm, "POST", "/api/manual/element", string(b), nil); rec.Code != 200 {
		t.Fatalf("%s: %d %s", b, rec.Code, rec.Body.String())
	}
}

func (f *portfolioFixture) report(t *testing.T, query string) (analysis.PortfolioReport, map[string]analysis.PortfolioItem) {
	t.Helper()
	rec := call(f.adm, "GET", "/api/portfolio"+query, "", nil)
	var rep analysis.PortfolioReport
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &rep) != nil {
		t.Fatalf("/api/portfolio%s: %d %s", query, rec.Code, rec.Body.String())
	}
	m := map[string]analysis.PortfolioItem{}
	for _, it := range rep.Items {
		m[it.Key] = it
	}
	return rep, m
}

// brief puts what a test expects of an item on one line: suggestion, flags,
// implementation.
func brief(it analysis.PortfolioItem) string {
	out := it.Suggestion
	if out == "" {
		out = "unrated"
	}
	if it.Deviates {
		out += " deviates"
	}
	if it.Contradicts {
		out += " contradicts"
	}
	out += fmt.Sprintf(" hints=%d", len(it.Hints))
	if im := it.Implementation; im != nil {
		for _, i := range im.Initiatives {
			out += " " + i.Project + ":" + i.Effect
		}
		for _, s := range im.Successors {
			out += " " + s.Key + "@" + s.From
		}
		if im.Open {
			out += " open"
		}
	}
	return out
}

func factsOf(it analysis.PortfolioItem) string {
	out := []string{}
	for _, f := range it.Facts {
		out = append(out, f.Kind+"="+f.Text)
	}
	return strings.Join(out, "; ")
}

// TestPortfolioNordwind: a fixed expectation for each application with own
// ratings, in the current state and in the target state.
func TestPortfolioNordwind(t *testing.T) {
	f := portfolioSetup(t)
	f.rate(t, "A-001", "4", "2", "migrate", "")
	f.rate(t, "A-002", "4", "4", "", "")
	f.rate(t, "A-003", "3", "2", "invest", "")
	f.rate(t, "A-004", "4", "3", "invest", "")
	f.rate(t, "A-005", "3", "3", "tolerate", "Pflichtsystem, reicht so")
	f.rate(t, "A-006", "3", "3", "invest", "")
	f.rate(t, "A-007", "2", "3", "tolerate", "")
	f.rate(t, "A-008", "3", "", "", "")
	f.rate(t, "A-009", "1", "1", "eliminate", "")
	want := map[string]string{
		"A-001": "migrate hints=0 V-001:replaces",
		"A-002": "invest hints=0",
		"A-003": "migrate deviates hints=1 V-001:changes", // V-004 is on hold
		"A-004": "invest hints=0 open",
		"A-005": "invest deviates hints=0", // with a rationale
		"A-006": "invest hints=0 V-002:changes",
		"A-007": "tolerate hints=0", // nothing needed
		"A-008": "unrated hints=0",  // one rating is not enough
		"A-009": "eliminate hints=0 V-002:retires",
	}
	rep, got := f.report(t, "")
	if rep.Mode != model.ModeCurrent || rep.Date != portfolioToday || rep.Lead != 12 || len(rep.Items) != len(want) {
		t.Errorf("report: %s %s %d, %d items", rep.Mode, rep.Date, rep.Lead, len(rep.Items))
	}
	for k, w := range want {
		if g := brief(got[k]); g != w {
			t.Errorf("%s: %s, want %s", k, g, w)
		}
	}
	if im := got["A-001"].Implementation; im.Initiatives[0].End != "2027-12-31" {
		t.Errorf("end: %+v", im)
	}
	for k, w := range map[string]string{
		"A-001": "criticality=Kritikalität: geschäftskritisch; capabilities=unterstützt 3 Fähigkeiten (differenzierend: 1, Standard: 1, Pflichtaufgabe: 1); used_by=genutzt von 4 Organisationseinheiten: ",
		"A-007": "criticality=Kritikalität: unkritisch; capabilities=unterstützt keine Fähigkeit; used_by=genutzt von 3 Organisationseinheiten: ",
	} {
		if g := factsOf(got[k]); !strings.HasPrefix(g, w) {
			t.Errorf("%s facts: %s", k, g)
		}
	}
	for k, w := range map[string]string{
		"A-001": "lifecycle_status=Lebenszyklus: Aktiv; support=Herstellersupport endet am 31.12.2026 (innerhalb von 12 Monaten); successor=zum Support-Ende: kein Nachfolger",
		"A-007": "lifecycle_status=Lebenszyklus: Aktiv; support=kein Support-Ende eingetragen",
		"A-003": "support=Herstellersupport bis 30.06.2028",
		"A-009": "lifecycle_status=Lebenszyklus: Auslaufend; support=Herstellersupport seit 31.12.2025 abgelaufen; successor=Nachfolger zum Support-Ende vorhanden",
	} {
		if g := factsOf(got[k]); !strings.HasSuffix(g, w) {
			t.Errorf("%s facts: %s", k, g)
		}
	}
	// the lead time decides what counts as soon
	if _, m := f.report(t, "?lead=1"); !strings.Contains(factsOf(m["A-001"]), "Herstellersupport bis 31.12.2026") {
		t.Errorf("lead 1: %s", factsOf(m["A-001"]))
	}
	// target state: ProFab ERP and ArchivPro are gone, the ratings stay today's
	rep, got = f.report(t, "?mode=target&date=2027-12-31")
	if _, a := got["A-001"]; a || len(rep.Items) != 7 || rep.Mode != model.ModeTarget || rep.Date != "2027-12-31" {
		t.Errorf("target state: %+v", rep)
	}
	if g := brief(got["A-003"]); g != want["A-003"] {
		t.Errorf("target state A-003: %s", g)
	}
	if _, m := f.report(t, "?mode=target&date=2027-04-01"); m["A-001"].Key == "" || m["A-009"].Key != "" {
		t.Error("target state 01.04.2027: ProFab ERP there, ArchivPro gone")
	}
}

// TestPortfolioMatrix: all 16 pairs of ratings, and a missing one.
func TestPortfolioMatrix(t *testing.T) {
	f := portfolioSetup(t)
	grid := map[string]string{ // rows: business value 1 to 4, columns: technical quality 1 to 4
		"1": "eett", "2": "eett", "3": "mmii", "4": "mmii"}
	names := map[byte]string{'e': "eliminate", 't': "tolerate", 'm': "migrate", 'i': "invest"}
	for value, row := range grid {
		for i := range row {
			f.set(t, "A-002", model.AttrBusinessValue, value, model.AttrTechnicalQuality, fmt.Sprint(i+1))
			if _, m := f.report(t, ""); m["A-002"].Suggestion != names[row[i]] {
				t.Errorf("value %s quality %d: %q, want %s", value, i+1, m["A-002"].Suggestion, names[row[i]])
			}
		}
	}
	for _, missing := range []string{model.AttrBusinessValue, model.AttrTechnicalQuality} {
		f.rate(t, "A-002", "1", "1", "invest", "")
		f.set(t, "A-002", missing, "")
		if _, m := f.report(t, ""); m["A-002"].Suggestion != "" || m["A-002"].Deviates || len(m["A-002"].Hints) != 0 {
			t.Errorf("without %s: %s", missing, brief(m["A-002"]))
		}
	}
}

// TestPortfolioContradiction: a high technical quality against expired
// support without a successor in time and against 'phasing out'.
func TestPortfolioContradiction(t *testing.T) {
	f := portfolioSetup(t)
	check := func(name, key, want string) {
		t.Helper()
		if _, m := f.report(t, ""); brief(m[key]) != want {
			t.Errorf("%s: %s, want %s (%v)", name, brief(m[key]), want, m[key].Hints)
		}
	}
	f.rate(t, "A-009", "1", "3", "", "") // phasing out; expired, but with DocuFlow in time
	check("phasing out", "A-009", "tolerate contradicts hints=1")
	f.set(t, "A-009", model.AttrLifecycleStatus, "active")
	check("active, successor in time", "A-009", "tolerate hints=0")
	f.rate(t, "A-002", "1", "3", "invest", "steht so fest")
	f.set(t, "A-002", model.AttrVendorSupportUntil, "2026-06-30")
	check("expired, rationale", "A-002", "tolerate deviates contradicts hints=1 open")
	f.set(t, "A-002", model.AttrTechnicalQuality, "2")
	check("low quality", "A-002", "eliminate deviates hints=0 open")
	f.set(t, "A-002", model.AttrTechnicalQuality, "3", model.AttrVendorSupportUntil, "2026-12-31")
	check("not expired yet", "A-002", "tolerate deviates hints=0 open")
}

// TestPortfolioImplementation: which initiatives and successors carry out
// which decision.
func TestPortfolioImplementation(t *testing.T) {
	f := portfolioSetup(t)
	n := 0
	initiative := func(target, effect, status, end string) string {
		n++
		key := fmt.Sprintf("V-9%02d", n)
		f.create(t, model.TypeInitiative, key, key, map[string]string{model.AttrStatus: status, model.AttrEndDate: end})
		f.relate(t, model.RelAffects, key, target, effect)
		return key
	}
	drop := func(key string) {
		if rec := call(f.adm, "POST", "/api/manual/element/delete", `{"key":"`+key+`"}`, nil); rec.Code != 200 {
			t.Fatalf("delete %s: %d", key, rec.Code)
		}
	}
	const app = "A-002" // no initiative in the sample data
	impl := func(decision string) bool {
		f.set(t, app, decisionAttr, decision)
		_, m := f.report(t, "")
		return !m[app].Implementation.Open
	}
	for _, c := range []struct {
		effect, status, end string
		eliminate, migrate  bool
		invest              bool
	}{
		{model.EffectRetires, model.StatusPlanned, "2027-06-30", true, false, false},
		{model.EffectReplaces, model.StatusPlanned, "2027-06-30", true, true, false},
		{model.EffectChanges, model.StatusInProgress, "2027-06-30", false, false, true},
		{model.EffectNew, model.StatusPlanned, "2026-06-30", false, false, false},
		{model.EffectRetires, model.StatusCompleted, "2026-06-30", true, false, false},
		{model.EffectReplaces, model.StatusCompleted, "2026-06-30", true, true, false},
		{model.EffectChanges, model.StatusCompleted, "2026-06-30", false, false, false},
		{model.EffectReplaces, model.StatusOnHold, "2027-06-30", false, false, false},
		{model.EffectChanges, model.StatusOnHold, "2027-06-30", false, false, false},
		{model.EffectReplaces, model.StatusPlanned, "", false, false, false},
	} {
		key := initiative(app, c.effect, c.status, c.end)
		for decision, want := range map[string]bool{"eliminate": c.eliminate, "migrate": c.migrate, "invest": c.invest, "tolerate": true} {
			if got := impl(decision); got != want {
				t.Errorf("%s %s end %q, decision %s: implemented %v, want %v", c.effect, c.status, c.end, decision, got, want)
			}
		}
		drop(key)
	}
	// successors count only for 'migrate': in place or with a date, even a late one
	f.create(t, model.TypeApplication, "A-090", "CRM neu", map[string]string{})
	f.relate(t, model.RelReplaces, "A-090", app, "")
	for _, c := range []struct {
		name string
		set  []string
		want string
	}{
		{"in place", nil, "unrated hints=0 A-090@"},
		{"planned without date", []string{model.AttrLifecycleStatus, "planned"}, "unrated hints=0 open"},
		{"planned with date", []string{model.AttrValidFrom, "2029-01-01"}, "unrated hints=0 A-090@2029-01-01"},
		{"retired", []string{model.AttrLifecycleStatus, "retired", model.AttrValidFrom, ""}, "unrated hints=0 open"},
	} {
		f.set(t, "A-090", c.set...)
		f.set(t, app, decisionAttr, "migrate")
		if _, m := f.report(t, ""); brief(m[app]) != c.want {
			t.Errorf("successor %s: %s, want %s", c.name, brief(m[app]), c.want)
		}
	}
	f.set(t, "A-090", model.AttrLifecycleStatus, "active")
	if impl("eliminate") {
		t.Error("a successor alone does not carry out 'eliminate'")
	}
}

// TestPortfolioLeavesOutRetired: retired applications and capabilities do not count.
func TestPortfolioLeavesOutRetired(t *testing.T) {
	f := portfolioSetup(t)
	f.set(t, "A-007", model.AttrLifecycleStatus, "retired")
	f.set(t, "F-005", model.AttrLifecycleStatus, "retired")
	rep, m := f.report(t, "")
	if len(rep.Items) != 8 || m["A-007"].Key != "" {
		t.Errorf("%d items, A-007 %+v", len(rep.Items), m["A-007"])
	}
	if !strings.Contains(factsOf(m["A-001"]), "unterstützt 2 Fähigkeiten") {
		t.Errorf("retired capability counts: %s", factsOf(m["A-001"]))
	}
}

// TestPortfolioTypeList: the calculation follows model.PortfolioTypes.
func TestPortfolioTypeList(t *testing.T) {
	for _, typ := range model.Types {
		listed := false
		for _, p := range model.PortfolioTypes {
			listed = listed || p == typ.ID
		}
		if has := typ.Attr(model.AttrPortfolioDecision) != nil; has != listed {
			t.Errorf("%s: fields %v, in PortfolioTypes %v", typ.ID, has, listed)
		}
	}
	f := portfolioSetup(t)
	old := model.PortfolioTypes
	defer func() { model.PortfolioTypes = old }()
	model.PortfolioTypes = []string{model.TypeApplication, model.TypeITSystem}
	rep, m := f.report(t, "")
	if len(rep.Items) != 14 || m["I-001"].Type != model.TypeITSystem {
		t.Errorf("with IT systems: %d items", len(rep.Items))
	}
}

// TestPortfolioHTTP: UI and /api/v1 give the same answer in both languages
// for every role and key, nothing is written, wrong parameters are named.
func TestPortfolioHTTP(t *testing.T) {
	f := v1Read(t) // every /api/v1 answer is checked against the description
	adm := asUser(t, f.h, f.r, "vera", model.RoleAdmin)
	for _, x := range [][3]string{{"A-001", "4", "2"}, {"A-009", "1", "3"}} {
		setField(adm, x[0], model.AttrBusinessValue, x[1])
		setField(adm, x[0], model.AttrTechnicalQuality, x[2])
		setField(adm, x[0], decisionAttr, "migrate")
	}
	before := dataSnapshot(t, f.r)
	for _, q := range []string{"", "?mode=target&date=2027-06-30&lead=26"} {
		for _, lng := range []string{"de", "en"} {
			al := func(r *http.Request) { r.Header.Set("Accept-Language", lng) }
			answers := map[string]string{}
			for _, key := range []string{f.read, f.deliver} {
				rec := call(f.h, "GET", "/api/v1/portfolio"+q, "", func(r *http.Request) { bearer(key)(r); al(r) })
				if rec.Code != 200 {
					t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
				}
				answers["key "+key[:8]] = rec.Body.String()
			}
			for _, role := range []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin} {
				h := asUser(t, f.h, f.r, "p-"+role, role)
				for _, path := range []string{"/api/portfolio", "/api/v1/portfolio"} {
					answers[role+path] = call(h, "GET", path+q, "", al).Body.String()
				}
			}
			want := answers["key "+f.read[:8]]
			if hint := map[string]string{"de": "Technische Qualität 3, aber", "en": "Technical quality 3, but"}[lng]; q == "" && !strings.Contains(want, hint) {
				t.Errorf("%s: no %q in %s", lng, hint, want)
			}
			for who, a := range answers {
				if a != want {
					t.Errorf("%s%s %s differs: %.300s", who, q, lng, a)
				}
			}
		}
	}
	for q, field := range map[string]string{"?mode=bild": "mode", "?mode=target&date=morgen": "date", "?lead=0": "lead", "?lead=x": "lead"} {
		wantProblem(t, f.h, f.read, "/api/v1/portfolio"+q, 400, "invalid_value", field)
		if rec := call(adm, "GET", "/api/portfolio"+q, "", nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"`+field+`"`) {
			t.Errorf("/api/portfolio%s: %d %s", q, rec.Code, rec.Body.String())
		}
	}
	if rec := call(f.h, "GET", "/api/portfolio", "", nil); rec.Code != 401 {
		t.Errorf("without login: %d", rec.Code)
	}
	// the accounts created above are the only writes
	if a, b := strings.SplitN(before, "|", 2)[0], strings.SplitN(dataSnapshot(t, f.r), "|", 2)[0]; a != b {
		t.Error("reading the portfolio changed data")
	}
}

// TestPortfolioDerived: derived.portfolio_suggestion in /api/v1/elements,
// with a reason, is the suggestion of the portfolio and never the decision.
func TestPortfolioDerived(t *testing.T) {
	f := v1Read(t)
	clearRatings(t, f.r)
	adm := asUser(t, f.h, f.r, "vera", model.RoleAdmin)
	setField(adm, "A-001", model.AttrBusinessValue, "4")
	setField(adm, "A-001", model.AttrTechnicalQuality, "2")
	setField(adm, "A-001", decisionAttr, "invest")
	setField(adm, "A-002", model.AttrBusinessValue, "4")
	for _, key := range []string{"A-001", "A-002", "I-001"} {
		var el APIElement
		if code := getJSON(t, f.h, f.read, "/api/v1/elements/"+key, &el); code != 200 {
			t.Fatalf("%s: %d", key, code)
		}
		s, has := el.Derived[model.DerivedPortfolioSuggestion]
		if key != "A-001" {
			if has || el.Reasons[model.DerivedPortfolioSuggestion] != "" {
				t.Errorf("%s: %v", key, s)
			}
			continue
		}
		if s != "migrate" || !reflect.DeepEqual(el.Reasons[model.DerivedPortfolioSuggestion], "Fachlicher Wert 4 (hoch), Technische Qualität 2 (niedrig)") {
			t.Errorf("%s: %v, %q", key, s, el.Reasons[model.DerivedPortfolioSuggestion])
		}
	}
}

// TestPortfolioInitiativeWithEffect: an open decision names the effect it
// needs, an initiative created with it and an end closes it. Only who may
// create elements gets that far; nothing stays of a rejected request.
func TestPortfolioInitiativeWithEffect(t *testing.T) {
	f := portfolioSetup(t)
	const app = "A-002" // no initiative in the sample data
	body := func(key, affects, effect string) string {
		b, _ := json.Marshal(map[string]any{"type": model.TypeInitiative, "key": key, "name": key,
			"attrs": map[string]string{model.AttrEndDate: "2027-06-30"}, "affects": affects, "effect": effect})
		return string(b)
	}
	for i, c := range []struct{ decision, effect string }{
		{model.DecisionEliminate, model.EffectRetires}, {model.DecisionMigrate, model.EffectReplaces}, {model.DecisionInvest, model.EffectChanges},
	} {
		f.set(t, app, decisionAttr, c.decision)
		_, m := f.report(t, "")
		if im := m[app].Implementation; !im.Open || im.Effect != c.effect {
			t.Errorf("%s: %+v, want open with effect %s", c.decision, im, c.effect)
		}
		key := fmt.Sprintf("V-8%02d", i)
		if rec := call(f.adm, "POST", "/api/manual/element", body(key, app, c.effect), nil); rec.Code != 200 {
			t.Fatalf("%s: %d %s", c.decision, rec.Code, rec.Body.String())
		}
		_, m = f.report(t, "")
		if im := m[app].Implementation; im.Open || im.Effect != "" || len(im.Initiatives) != 1 || im.Initiatives[0].Project != key {
			t.Errorf("%s after %s: %+v", c.decision, key, im)
		}
		if rec := call(f.adm, "POST", "/api/manual/element/delete", `{"key":"`+key+`"}`, nil); rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
	}
	f.set(t, app, decisionAttr, model.DecisionTolerate)
	if _, m := f.report(t, ""); m[app].Implementation.Open || m[app].Implementation.Effect != "" {
		t.Errorf("tolerate: %+v", m[app].Implementation)
	}

	pia := testkit.TestUser(t, f.r, "pia", model.RoleMaintainer, testPassword)
	if rec := call(f.adm, "POST", "/api/manual/maintainers", `{"key":"`+app+`","users":["`+pia.ID+`"]}`, nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	for _, c := range []struct {
		user, role, body, field string
		code                    int
	}{
		{"lea", model.RoleReader, body("V-810", app, model.EffectRetires), "", 403},
		{"pia", model.RoleMaintainer, body("V-811", app, model.EffectRetires), "", 403}, // even at the own application
		{"lea", model.RoleReader, body("V-815", "", ""), "", 403},                       // stopped before the relationship is checked
		{"pia", model.RoleMaintainer, body("V-816", "", ""), "", 403},
		{"arno", model.RoleArchitect, body("V-812", app, "sprengt"), "effect", 400},
		{"arno", model.RoleArchitect, body("V-813", "", model.EffectRetires), "to", 400},
		{"arno", model.RoleArchitect, body("V-814", app, model.EffectRetires), "", 200},
	} {
		rec := call(asUser(t, f.h, f.r, c.user, c.role), "POST", "/api/manual/element", c.body, nil)
		if rec.Code != c.code || c.field != "" && !strings.Contains(rec.Body.String(), `"field":"`+c.field+`"`) {
			t.Errorf("%s %s: %d %s", c.user, c.body, rec.Code, rec.Body.String())
		}
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		for _, k := range []string{"V-810", "V-811", "V-812", "V-813", "V-815", "V-816"} {
			if e, _ := tx.Element(k); e != nil {
				t.Errorf("%s stored", k)
			}
		}
		if r, err := tx.Relation(model.RelAffects + "|V-814|" + app); err != nil || r == nil || r.Attrs[model.RelAttrEffect][0].V != model.EffectRetires {
			t.Errorf("relation: %+v %v", r, err)
		}
		return nil
	})
}

// TestStateNumberLimits: the limits the UI puts on number fields are those of
// the check on saving.
func TestStateNumberLimits(t *testing.T) {
	f := portfolioSetup(t)
	var st struct {
		PortfolioTypes []string
		Limits         map[string]struct{ Min, Max int }
	}
	if rec := call(f.adm, "GET", "/api/state", "", nil); json.Unmarshal(rec.Body.Bytes(), &st) != nil || !reflect.DeepEqual(st.PortfolioTypes, model.PortfolioTypes) {
		t.Errorf("portfolioTypes: %v", st.PortfolioTypes)
	}
	n := 0
	for _, td := range model.Types {
		for i := range td.Attrs {
			ad := &td.Attrs[i]
			lim, has := st.Limits[ad.Name]
			if ad.Kind != "int" {
				if has {
					t.Errorf("%s is no number field", ad.Name)
				}
				continue
			}
			n++
			ok := func(v int) bool { _, err := importer.NormValue(ad, fmt.Sprint(v)); return err == nil }
			if !has || !ok(lim.Min) || ok(lim.Min-1) || lim.Max > 0 && (!ok(lim.Max) || ok(lim.Max+1)) || lim.Max == 0 && !ok(99) {
				t.Errorf("%s: limits %+v do not match the check", ad.Name, lim)
			}
		}
	}
	if n != 4 {
		t.Errorf("%d number fields", n)
	}
}

// TestPortfolioFields: the layout of the matrix in /api/state covers each pair
// of ratings once and names the same decision as the suggestion.
func TestPortfolioFields(t *testing.T) {
	f := portfolioSetup(t)
	var st struct{ PortfolioFields []analysis.PortfolioField }
	if rec := call(f.adm, "GET", "/api/state", "", nil); json.Unmarshal(rec.Body.Bytes(), &st) != nil {
		t.Fatal(rec.Body.String())
	}
	want := []analysis.PortfolioField{
		{Decision: model.DecisionMigrate, Values: []int{4, 3}, Qualities: []int{1, 2}},
		{Decision: model.DecisionInvest, Values: []int{4, 3}, Qualities: []int{3, 4}},
		{Decision: model.DecisionEliminate, Values: []int{2, 1}, Qualities: []int{1, 2}},
		{Decision: model.DecisionTolerate, Values: []int{2, 1}, Qualities: []int{3, 4}},
	}
	if !reflect.DeepEqual(st.PortfolioFields, want) {
		t.Errorf("fields: %+v", st.PortfolioFields)
	}
	for _, field := range st.PortfolioFields {
		f.rate(t, "A-001", fmt.Sprint(field.Values[1]), fmt.Sprint(field.Qualities[0]), "", "")
		if _, m := f.report(t, ""); m["A-001"].Suggestion != field.Decision {
			t.Errorf("%+v: suggestion %s", field, m["A-001"].Suggestion)
		}
	}
}
