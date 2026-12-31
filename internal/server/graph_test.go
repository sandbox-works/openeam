package server

import (
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

func graph(t *testing.T, r store.Repository, q analysis.GraphQuery) analysis.GraphResult {
	t.Helper()
	if q.Today == "" {
		q.Today = "2026-11-07"
	}
	if q.Depth == 0 {
		q.Depth = 3
	}
	var res analysis.GraphResult
	testkit.View(t, r, func(tx store.Tx) (err error) {
		res, err = analysis.BuildGraph(tx, q)
		return err
	})
	return res
}

// stages returns the sorted keys per level.
func stages(res analysis.GraphResult) map[int][]string {
	out := map[int][]string{}
	for _, n := range res.Nodes {
		out[n.Stage] = append(out[n.Stage], n.Key)
	}
	for _, l := range out {
		sort.Strings(l)
	}
	return out
}

func expectStages(t *testing.T, res analysis.GraphResult, want map[int][]string) {
	t.Helper()
	if got := stages(res); !reflect.DeepEqual(got, want) {
		t.Errorf("levels:\n want %v\n found %v", want, got)
	}
}

// What fails if the application server APP01 fails?
func TestGraphAPP01Outage(t *testing.T) {
	s := testkit.FullImport(t)
	res := graph(t, s, analysis.GraphQuery{Key: "I-002", Dir: "up"})
	expectStages(t, res, map[int][]string{
		0: {"I-002"},
		1: {"A-001", "A-003", "A-004", "A-005"},                            // run on APP01
		2: {"A-002", "A-006", "F-001", "F-002", "F-003", "F-004", "F-005"}, // their capabilities and data partners
		3: {"F-006", "F-007", "S-001", "S-002"},                            // goals, further capabilities via data partners
	})
	if res.SummaryText != "2 Ziele, 7 Fähigkeiten, 6 Anwendungen, 3 Vorhaben" {
		t.Errorf("summary: %q", res.SummaryText)
	}
	if !reflect.DeepEqual(res.Projects, []string{"V-001", "V-002", "V-004"}) {
		t.Errorf("initiatives: %v", res.Projects)
	}
	if res.BeyondDepth != 0 || res.Filtered != 0 {
		t.Errorf("hidden: depth %d, filter %d", res.BeyondDepth, res.Filtered)
	}
	// lines keep the direction of the relation and connect adjacent levels
	st := map[string]int{}
	for _, n := range res.Nodes {
		st[n.Key] = n.Stage
	}
	ids := map[string]bool{}
	for _, e := range res.Edges {
		ids[e.ID] = true
		d := st[e.From] - st[e.To]
		if d != 1 && d != -1 {
			t.Errorf("line across more than one level: %+v", e)
		}
	}
	for _, id := range []string{"runs_on|A-001|I-002", "supports|A-001|F-005", "supports|A-005|F-005", "contributes_to|F-002|S-001"} {
		if !ids[id] {
			t.Errorf("line %s missing", id)
		}
	}
	// FinBook and ProFab both lead to "Finanzen und Controlling": once, level 2
	n := 0
	for _, x := range res.Nodes {
		if x.Key == "F-005" {
			n++
		}
	}
	if n != 1 || st["F-005"] != 2 {
		t.Errorf("F-005 %d times, level %d", n, st["F-005"])
	}
}

// What does ProFab ERP depend on? With a depth limit.
func TestGraphProFabDependencies(t *testing.T) {
	s := testkit.FullImport(t)
	res := graph(t, s, analysis.GraphQuery{Key: "A-001", Dir: "down"})
	expectStages(t, res, map[int][]string{
		0: {"A-001"},
		1: {"A-002", "A-003", "A-004", "A-005", "A-006", "I-001", "I-002"}, // servers and data exchange (both directions)
		2: {"H-003", "I-003", "I-004"},
		3: {"H-001", "H-002", "L-002"},
	})
	// Serverraum Werk Bielefeld (L-001) is at level 4: a hint instead of showing it
	if res.BeyondDepth != 1 {
		t.Errorf("beyond the depth: %d, want 1", res.BeyondDepth)
	}
	if res.SummaryText != "5 Anwendungen, 4 IT-Systeme, 3 Hardware, 1 Standort, 4 Vorhaben" {
		t.Errorf("summary: %q", res.SummaryText)
	}
	deeper := graph(t, s, analysis.GraphQuery{Key: "A-001", Dir: "down", Depth: 4})
	if st := stages(deeper); !reflect.DeepEqual(st[4], []string{"L-001"}) || deeper.BeyondDepth != 0 {
		t.Errorf("depth 4: %v, beyond %d", st[4], deeper.BeyondDepth)
	}
	one := graph(t, s, analysis.GraphQuery{Key: "A-001", Dir: "down", Depth: 1})
	if len(one.Nodes) != 8 || one.BeyondDepth != 7 {
		t.Errorf("depth 1: %d nodes, %d beyond", len(one.Nodes), one.BeyondDepth)
	}
	// no capability or goal downwards
	for _, n := range res.Nodes {
		if n.Type == "capability" || n.Type == "strategy" || n.Type == "data_object" {
			t.Errorf("unexpected downwards: %+v", n)
		}
	}
}

func TestGraphWithoutRelations(t *testing.T) {
	s := testkit.FullImport(t)
	for _, dir := range []string{"up", "down"} {
		res := graph(t, s, analysis.GraphQuery{Key: "A-007", Dir: dir})
		if len(res.Nodes) != 1 || res.Nodes[0].Key != "A-007" || len(res.Edges) != 0 || res.SummaryText != "" || res.BeyondDepth != 0 {
			t.Errorf("%s: %+v", dir, res)
		}
	}
}

// Cycle via "depends on" and several paths to the same element
func TestGraphCycle(t *testing.T) {
	s := testkit.NewRepo(t)
	now := time.Now()
	testkit.Update(t, s, func(tx store.Tx) error {
		for _, k := range []string{"X-1", "X-2", "X-3", "X-4"} {
			if err := maintenance.CreateElement(tx, "application", k, k, testkit.Act(now)); err != nil {
				return err
			}
		}
		for _, p := range [][2]string{{"X-1", "X-2"}, {"X-2", "X-3"}, {"X-3", "X-1"}, {"X-1", "X-4"}, {"X-3", "X-4"}} {
			if _, err := maintenance.AddRelation(tx, "depends_on", p[0], p[1], nil, testkit.Act(now)); err != nil {
				return err
			}
		}
		return nil
	})
	for _, dir := range []string{"up", "down"} {
		res := graph(t, s, analysis.GraphQuery{Key: "X-1", Dir: dir, Depth: 10})
		expectStages(t, res, map[int][]string{0: {"X-1"}, 1: {"X-2", "X-3", "X-4"}})
	}
	res := graph(t, s, analysis.GraphQuery{Key: "X-2", Dir: "up", Depth: 10})
	expectStages(t, res, map[int][]string{0: {"X-2"}, 1: {"X-1", "X-3"}, 2: {"X-4"}})
}

// Filters as on the map
func TestGraphFilter(t *testing.T) {
	s := testkit.FullImport(t)
	// owner only hides, the chain continues
	res := graph(t, s, analysis.GraphQuery{Key: "I-002", Dir: "up", Resp: "Geschäftsführung"})
	expectStages(t, res, map[int][]string{0: {"I-002"}, 3: {"S-001", "S-002"}})
	if res.Filtered != 13 { // 15 affected, of which 2 goals of the Geschäftsführung shown
		t.Errorf("hidden by filter: %d, want 13", res.Filtered)
	}
	// lifecycle
	res = graph(t, s, analysis.GraphQuery{Key: "A-001", Dir: "down", Lifecycle: []string{"active"}})
	if res.Filtered != 1 { // location L-002 has no lifecycle (L-001 is beyond level 3)
		t.Errorf("lifecycle active: %d hidden", res.Filtered)
	}
	// target state 2027: everything there (V-001 only ends on 31.12.2027)
	res = graph(t, s, analysis.GraphQuery{Key: "I-002", Dir: "up", Mode: model.ModeTarget, Date: "2027-06-01"})
	if st := stages(res); !reflect.DeepEqual(st[1], []string{"A-001", "A-003", "A-004", "A-005"}) ||
		!reflect.DeepEqual(st[3], []string{"F-006", "F-007", "S-001", "S-002"}) {
		t.Errorf("target state 2027: %v", st)
	}
	// target state 2029: ProFab ERP is replaced by V-001, the chain via the ERP
	// drops out; "Lieferzeiten um 20 % senken" (S-002) only applies until the end of 2028
	res = graph(t, s, analysis.GraphQuery{Key: "I-002", Dir: "up", Mode: model.ModeTarget, Date: "2029-06-01"})
	if st := stages(res); !reflect.DeepEqual(st, map[int][]string{0: {"I-002"}, 1: {"A-003", "A-004", "A-005"},
		2: {"F-001", "F-003", "F-005"}, 3: {"S-001"}}) {
		t.Errorf("target state 2029: %v", st)
	}
}

func TestGraphErrors(t *testing.T) {
	s := testkit.FullImport(t)
	for field, q := range map[string]analysis.GraphQuery{
		"key":   {Key: "A-999", Dir: "up", Depth: 3},
		"dir":   {Key: "A-001", Dir: "seitwärts", Depth: 3},
		"depth": {Key: "A-001", Dir: "up", Depth: 0},
		"date":  {Key: "A-001", Dir: "up", Depth: 3, Mode: model.ModeTarget, Date: "bald"},
	} {
		mustReject(t, s, field, func(tx store.Tx) error { _, err := analysis.BuildGraph(tx, q); return err })
	}
}
