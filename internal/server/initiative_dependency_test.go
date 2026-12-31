package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// allGraphs is the dependency graph of every element in both directions,
// as a basis to compare.
func allGraphs(t *testing.T, r store.Repository) map[string]analysis.GraphResult {
	t.Helper()
	var keys []string
	testkit.View(t, r, func(tx store.Tx) error {
		els, err := tx.Elements()
		for _, e := range els {
			keys = append(keys, e.Key)
		}
		return err
	})
	out := map[string]analysis.GraphResult{}
	for _, k := range keys {
		for _, dir := range []string{"up", "down"} {
			out[k+"/"+dir] = graph(t, r, analysis.GraphQuery{Key: k, Dir: dir, Depth: 10})
		}
	}
	return out
}

func addRel(t *testing.T, r store.Repository, typ, from, to string) {
	t.Helper()
	testkit.Update(t, r, func(tx store.Tx) error {
		_, err := maintenance.AddRelation(tx, typ, from, to, nil, testkit.Act(time.Now()))
		return err
	})
}

// TestDependencyGraphWithInitiatives: 'depends on' with an initiative at
// either end has no impact in the dependency graph; every graph of Nordwind
// stays exactly the same, in both directions and over all levels, and no
// initiative appears as affected. 'Depends on' between two applications keeps
// its impact.
func TestDependencyGraphWithInitiatives(t *testing.T) {
	r := testkit.FullImport(t)
	before := allGraphs(t, r)
	addRel(t, r, model.RelDependsOn, "V-002", "V-001") // initiative on initiative
	addRel(t, r, model.RelDependsOn, "V-003", "A-001") // initiative on application (allowed)
	addRel(t, r, model.RelDependsOn, "A-005", "V-004") // application on initiative
	after := allGraphs(t, r)
	for k, b := range before {
		a := after[k]
		if !reflect.DeepEqual(a.Nodes, b.Nodes) || !reflect.DeepEqual(a.Edges, b.Edges) || !reflect.DeepEqual(a.Projects, b.Projects) || a.SummaryText != b.SummaryText {
			t.Errorf("graph %s changed:\n before %+v\n after  %+v", k, stages(b), stages(a))
		}
	}
	// outage of ProFab ERP: no initiative among the affected elements
	for _, n := range after["A-001/up"].Nodes {
		if n.Type == model.TypeInitiative {
			t.Errorf("initiative %s affected by the outage of A-001", n.Key)
		}
	}
	// from an initiative: no neighbours via 'depends on'
	if res := after["V-002/down"]; len(res.Nodes) != 1 || len(res.Edges) != 0 {
		t.Errorf("V-002 down: %v", stages(res))
	}

	// between two applications 'depends on' still has an impact
	var from, to string
	for _, a := range []string{"A-001", "A-002", "A-003", "A-004", "A-005", "A-006", "A-007", "A-008", "A-009"} {
		for _, b := range []string{"A-001", "A-002", "A-003", "A-004", "A-005", "A-006", "A-007", "A-008", "A-009"} {
			if a == b || from != "" {
				continue
			}
			up := after[b+"/up"]
			if !slices.ContainsFunc(up.Nodes, func(n analysis.GraphNode) bool { return n.Key == a }) {
				from, to = a, b
			}
		}
	}
	if from == "" {
		t.Fatal("test data: no pair of applications without a path")
	}
	addRel(t, r, model.RelDependsOn, from, to)
	up := graph(t, r, analysis.GraphQuery{Key: to, Dir: "up", Depth: 1})
	if !slices.ContainsFunc(up.Nodes, func(n analysis.GraphNode) bool { return n.Key == from && n.Stage == 1 }) {
		t.Errorf("%s depends on %s: not affected by its outage: %v", from, to, stages(up))
	}
}

// TestDependencyRightsAndPaths: a maintainer creates 'depends on' only from an
// initiative they maintain (to any initiative), never from a foreign one; a
// reader never; import and /api/v1 create the relation like any other.
func TestDependencyRightsAndPaths(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	h := sv.Routes()
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	pia := asUser(t, h, sv.repo, "pia", model.RoleMaintainer)
	lea := asUser(t, h, sv.repo, "lea", model.RoleReader)
	var names []PersonName
	if rec := call(arch, "GET", "/api/users/names", "", nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &names) != nil {
		t.Fatalf("names: %d", rec.Code)
	}
	pid := ""
	for _, n := range names {
		if n.Username == "pia" {
			pid = n.ID
		}
	}
	if rec := call(arch, "POST", "/api/manual/maintainers", `{"key":"V-002","users":["`+pid+`"]}`, nil); rec.Code != 200 {
		t.Fatalf("maintainers: %d %s", rec.Code, rec.Body.String())
	}
	rel := func(hh http.Handler, from, to string) int {
		return call(hh, "POST", "/api/manual/relation", `{"type":"depends_on","from":"`+from+`","to":"`+to+`"}`, nil).Code
	}
	if c := rel(pia, "V-002", "V-001"); c != 200 {
		t.Errorf("maintainer from own initiative: %d", c)
	}
	if c := rel(pia, "V-003", "V-002"); c != 403 {
		t.Errorf("maintainer from foreign initiative: %d", c)
	}
	if c := rel(lea, "V-003", "V-001"); c != 403 {
		t.Errorf("reader: %d", c)
	}
	if c := rel(arch, "V-003", "V-001"); c != 200 {
		t.Errorf("architect: %d", c)
	}

	// import: sheet of relations
	r := testkit.FullImport(t)
	res := testkit.ImportSheet(t, r, importer.Sheet{Name: "Beziehungen", Rows: [][]string{
		{"Von", "Beziehungstyp", "Nach"}, {"V-002", "hängt ab von", "V-001"}}}, model.TargetRelations, "excel", 50)
	if res.Errors > 0 {
		t.Fatalf("import: %+v", res)
	}
	found := false
	testkit.View(t, r, func(tx store.Tx) error {
		rels, err := tx.Relations()
		for _, x := range rels {
			found = found || (x.Type == model.RelDependsOn && x.From == "V-002" && x.To == "V-001")
		}
		return err
	})
	if !found {
		t.Error("import did not create V-002 depends on V-001")
	}

	// /api/v1: a delivery key without type limit
	f := v1WriteSetup(t)
	_, key := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.acc.ID, Label: "Planung", Role: model.TokenDeliver, Source: "Planung", Priority: 70})
	code, raw := send(t, f.h, key, "PUT", "/api/v1/relations", `{"type":"depends_on","from":"V-003","to":"V-005"}`, nil)
	if code != 201 {
		t.Errorf("v1 delivery: %d %s", code, raw)
	}
}
