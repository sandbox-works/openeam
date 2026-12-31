package server

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// The ratings of Nordwind carry the portfolio example of the user guide: all
// four decisions, and each of the gap kinds 16 to 19 once.

// TestPortfolioSampleData: rating, decision and what the program says about
// it for each application, the gaps, and the two steps of the example in the
// guide that close a gap.
func TestPortfolioSampleData(t *testing.T) {
	f := ratedSetup(t)
	want := map[string]string{ // value/quality decision | suggestion, flags, implementation
		"A-001": "4/2 migrate | migrate hints=0 V-001:replaces",
		"A-002": "3/4 invest | invest hints=0 open",
		"A-003": "3/2 migrate | migrate hints=0 open", // V-001 only changes it, V-004 is on hold
		"A-004": "4/3 invest | invest hints=0 open",
		"A-005": "4/3 tolerate | invest deviates hints=0", // with a rationale
		"A-006": "3/3 invest | invest hints=0 V-002:changes",
		"A-007": "2/2 eliminate | eliminate hints=0 open",
		"A-008": "3/4 tolerate | invest deviates hints=1", // without a rationale
		"A-009": "1/3 eliminate | tolerate deviates contradicts hints=1 V-002:retires",
	}
	_, items := f.report(t, "")
	got := map[string]string{}
	for key, it := range items {
		got[key] = string(rune('0'+it.BusinessValue)) + "/" + string(rune('0'+it.TechnicalQuality)) + " " + it.Decision + " | " + brief(it)
		if (it.Note == "") != (key == "A-008") {
			t.Errorf("%s: rationale %q", key, it.Note)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	gaps := map[string][]string{
		model.GapEliminateWithoutInitiative: {"A-007"},
		model.GapMigrateWithoutSuccessor:    {"A-003"},
		model.GapDecisionAgainstGrid:        {"A-008"},
		model.GapAssessmentAgainstFacts:     {"A-009"},
		model.GapApplicationUnassessed:      {},
	}
	if g := f.portfolioGaps(t); !reflect.DeepEqual(g, gaps) {
		t.Errorf("gaps %v, want %v", g, gaps)
	}

	f.create(t, model.TypeInitiative, "V-006", "TravelEasy ablösen", map[string]string{model.AttrStatus: model.StatusPlanned, model.AttrEndDate: "2027-09-30"})
	f.relate(t, model.RelAffects, "V-006", "A-007", model.EffectRetires)
	f.set(t, "A-008", model.AttrAssessmentNote, "Reicht so")
	gaps[model.GapEliminateWithoutInitiative], gaps[model.GapDecisionAgainstGrid] = []string{}, []string{}
	if g := f.portfolioGaps(t); !reflect.DeepEqual(g, gaps) {
		t.Errorf("after the example: %v, want %v", g, gaps)
	}
}

// TestPortfolioSampleDataArchitect: an architect who loads Nordwind gets the
// ratings but none of the nine decisions, and the preview says so.
func TestPortfolioSampleDataArchitect(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	h := sv.Routes()
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	var items []importer.BatchItem
	for _, sh := range testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx") {
		if tg := importer.GuessTarget(sh.Name); tg != "" {
			items = append(items, importer.BatchItem{Sheet: sh.Name, Target: tg})
		}
	}
	file, err := os.ReadFile(testkit.Path(t, "testdata", "nordwind-beispieldaten.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	id := uiUpload(t, arch, "nordwind-beispieldaten.xlsx", file)
	b, _ := json.Marshal(importer.BatchRequest{UploadID: id, Source: "excel", Priority: 50, Items: items})
	for _, step := range []string{"preview", "commit"} {
		rec := call(arch, "POST", "/api/import/batch/"+step, string(b), nil)
		var res importer.BatchResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Errors != 0 {
			t.Fatalf("%s: %d %s", step, rec.Code, rec.Body.String())
		}
		i := slices.IndexFunc(res.Sheets, func(s importer.BatchSheetResult) bool { return s.Sheet == "Anwendungssysteme" })
		if w := res.Sheets[i].Result.Warnings; len(w) != 1 || !strings.Contains(w[0], "In 9 Zeilen") {
			t.Errorf("%s: warnings %q", step, w)
		}
	}
	for _, key := range []string{"A-001", "A-009"} {
		if d := decisions(t, sv.repo, key); d != "" {
			t.Errorf("%s: decision %q", key, d)
		}
		if v := valueOf(t, sv.repo, key, model.AttrBusinessValue, "excel"); v == nil || v.V == "" {
			t.Errorf("%s: no business value", key)
		}
	}
}
