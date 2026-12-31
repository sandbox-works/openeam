package analysis

import (
	"sort"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Dependency graph
//
// Starting from a start element, a breadth-first search follows the
// relations over several levels. Each element is visited only once: cycles
// do not lead to an endless search, and an element reachable via several
// paths is placed at the shortest level.
//
// Effect per relation type (who is affected if an element fails):
//   supports, contributes to, is part of:      the target of the relation
//   runs on, located in, performs,
//   uses:                                      the start of the relation
//   exchanges data with, depends on:           both sides
//   processes, replaces, affects, serves:      no operational dependency
// Direction "up" follows this effect ("What is affected if this fails?"),
// "down" follows it backwards ("What does the element depend on?").
// ---------------------------------------------------------------------------

const (
	impactNone = iota
	impactToTarget
	impactToSource
	impactBoth
)

var relImpact = map[string]int{
	model.RelSupports:          impactToTarget,
	model.RelContributesTo:     impactToTarget,
	model.RelPartOf:            impactToTarget,
	model.RelRunsOn:            impactToSource,
	model.RelLocatedIn:         impactToSource,
	model.RelExchangesDataWith: impactBoth,
	model.RelDependsOn:         impactBoth,
	model.RelPerforms:          impactToSource, // if the capability fails, it hits the business unit
	model.RelUses:              impactToSource, // if the application fails, it hits the business unit
}

// planningOnly reports whether r is a 'depends on' with an initiative at
// either end: between initiatives it is a planning hint only (gap kind 13),
// and an initiative is no operational element, so the relation has no impact
// in the dependency graph. 'Depends on' between other types keeps its impact.
func planningOnly(r *model.Relation, byKey map[string]*model.Element) bool {
	w := PlanningOnlyWith(r.Type)
	return w != "" && (byKey[r.From].Type == w || byKey[r.To].Type == w)
}

// PlanningOnlyWith returns the element type that turns a relation of type rel
// into a planning hint without impact when it is at either end (planningOnly),
// empty if there is none. Only 'depends on' has one: the initiative.
func PlanningOnlyWith(rel string) string {
	if rel == model.RelDependsOn {
		return model.TypeInitiative
	}
	return ""
}

// RelImpact returns the impact of relation type rel in the dependency graph as
// a model key (model.ImpactToTarget, ImpactToSource, ImpactBoth or
// ImpactNone), from the same table as BuildGraph (relImpact). The UI uses it
// for the sentence on consequences in the relationship dialog.
func RelImpact(rel string) string {
	switch relImpact[rel] {
	case impactToTarget:
		return model.ImpactToTarget
	case impactToSource:
		return model.ImpactToSource
	case impactBoth:
		return model.ImpactBoth
	}
	return model.ImpactNone
}

// DialogImpact returns the sentence key for relation type rel in the
// relationship dialog (/api/state relTypes[].impact): the impact in the
// dependency graph (RelImpact), and model.ImpactPicture for a type without
// impact there that changes the target state (ActsInPicture, 'affects').
func DialogImpact(rel string) string {
	if imp := RelImpact(rel); imp != model.ImpactNone || !ActsInPicture(rel) {
		return imp
	}
	return model.ImpactPicture
}

// GraphQuery holds the parameters of a dependency graph request.
type GraphQuery struct {
	Key       string
	Dir       string   // "up" (affected) or "down" (depends on)
	Depth     int      // depth limit, 1 to 10
	Mode      string   // model.ModeCurrent or model.ModeTarget (as on the map)
	Date      string   // reference date for the target state, YYYY-MM-DD
	Today     string   // today's date, YYYY-MM-DD
	Lifecycle []string // display filter lifecycle, "–" = not set
	Resp      string   // display filter responsible
	Area      string   // display filter business unit (key), empty = all
	AreaOwn   bool     // business unit without sub-units (default: with)
	Lang      string   // language of the texts (summary, reasons)
}

// GraphNode is an element in the graph with the level at which it was reached.
type GraphNode struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Stage int    `json:"stage"`
}

// GraphEdge is a relation in its own direction (for the arrow).
type GraphEdge struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	From string `json:"from"`
	To   string `json:"to"`
}

// GraphCount is the number of elements of one type in the graph summary.
type GraphCount struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// GraphResult is the result of BuildGraph: nodes, edges and summary.
type GraphResult struct {
	Start       string       `json:"start"`
	Dir         string       `json:"dir"`
	Depth       int          `json:"depth"`
	Nodes       []GraphNode  `json:"nodes"`
	Edges       []GraphEdge  `json:"edges"`
	Summary     []GraphCount `json:"summary"`
	SummaryText string       `json:"summaryText"`
	Projects    []string     `json:"initiatives"` // initiatives that touch the shown elements
	BeyondDepth int          `json:"beyondDepth"` // reachable, but deeper than the limit
	Filtered    int          `json:"filtered"`    // within the limit, but hidden by filters
}

// shown applies the display filters lifecycle, responsible and business unit.
func shown(prio map[string]int, e *model.Element, q GraphQuery, pic *Picture) bool {
	if len(q.Lifecycle) > 0 {
		lc := model.ResolvedV(prio, e.Attrs, model.AttrLifecycleStatus)
		if pe := pic.Elements[e.Key]; pe != nil && pe.Lifecycle != "" {
			lc = pe.Lifecycle // in the target state as on the map
		}
		if lc == "" {
			lc = "–"
		}
		ok := false
		for _, l := range q.Lifecycle {
			ok = ok || l == lc
		}
		if !ok {
			return false
		}
	}
	if q.Area != "" && !AreaShown(pic, e.Key, e.Type, q.Area, !q.AreaOwn) {
		return false
	}
	return q.Resp == "" || model.ResolvedV(prio, e.Attrs, model.AttrResponsible) == q.Resp
}

type step struct {
	to  string
	rel *model.Relation
}

// BuildGraph builds the dependency graph from the start element q.Key in direction q.Dir up to depth q.Depth.
func BuildGraph(tx store.DataTx, q GraphQuery) (GraphResult, error) {
	switch {
	case q.Dir == "":
		q.Dir = "up"
	case q.Dir != "up" && q.Dir != "down":
		return GraphResult{}, model.Reject("dir", "err.graph.dir_unknown", "dir", q.Dir)
	}
	if q.Depth < 1 || q.Depth > 10 {
		return GraphResult{}, model.Reject("depth", "err.graph.depth_range")
	}
	if q.Today == "" {
		q.Today = time.Now().Format("2006-01-02")
	}
	if q.Mode == model.ModeTarget && q.Date == "" {
		q.Date = q.Today
	}
	for _, d := range []string{q.Today, q.Date} {
		if d == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return GraphResult{}, model.Reject("date", "err.date.invalid", "value", d)
		}
	}
	start, err := tx.Element(q.Key)
	if err != nil {
		return GraphResult{}, err
	}
	if start == nil {
		return GraphResult{}, model.Reject("key", "err.graph.start_missing")
	}
	prio, err := tx.Sources()
	if err != nil {
		return GraphResult{}, err
	}
	els, err := tx.Elements()
	if err != nil {
		return GraphResult{}, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return GraphResult{}, err
	}
	byKey := map[string]*model.Element{}
	for _, e := range els {
		byKey[e.Key] = e
	}
	// only elements that exist in the chosen picture (picture.go); the start always
	day := q.Today
	if q.Mode == model.ModeTarget {
		day = q.Date
	}
	pic, err := BuildPicture(tx, prio, q.Lang, q.Mode, day, q.Today)
	if err != nil {
		return GraphResult{}, err
	}
	exists := func(k string) bool { return byKey[k] != nil && (k == q.Key || pic.In(k)) }

	// neighbours in search direction
	next := map[string][]step{}
	add := func(from, to string, r *model.Relation) { next[from] = append(next[from], step{to, r}) }
	for _, r := range rels {
		if !exists(r.From) || !exists(r.To) || r.From == r.To || planningOnly(r, byKey) {
			continue
		}
		imp := relImpact[r.Type]
		toTarget := imp == impactToTarget || imp == impactBoth // failure of From hits To
		toSource := imp == impactToSource || imp == impactBoth // failure of To hits From
		if q.Dir == "down" {
			toTarget, toSource = toSource, toTarget
		}
		if toTarget {
			add(r.From, r.To, r)
		}
		if toSource {
			add(r.To, r.From, r)
		}
	}

	// breadth-first search without limit; stage holds the shortest level per element
	stage := map[string]int{q.Key: 0}
	queue := []string{q.Key}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		for _, s := range next[k] {
			if _, seen := stage[s.to]; !seen {
				stage[s.to] = stage[k] + 1
				queue = append(queue, s.to)
			}
		}
	}

	res := GraphResult{Start: q.Key, Dir: q.Dir, Depth: q.Depth, Nodes: []GraphNode{}, Edges: []GraphEdge{}, Summary: []GraphCount{}, Projects: []string{}}
	vis := map[string]bool{}
	for k, st := range stage {
		switch {
		case st > q.Depth:
			res.BeyondDepth++
		case k != q.Key && !shown(prio, byKey[k], q, pic):
			res.Filtered++
		default:
			vis[k] = true
			res.Nodes = append(res.Nodes, GraphNode{Key: k, Type: byKey[k].Type, Stage: st})
		}
	}
	rank := map[string]int{}
	for i, t := range model.Types {
		rank[t.ID] = i
	}
	nameOfKey := func(k string) string {
		if n := model.ResolvedV(prio, byKey[k].Attrs, model.AttrName); n != "" {
			return n
		}
		return k
	}
	sort.Slice(res.Nodes, func(i, j int) bool {
		a, b := res.Nodes[i], res.Nodes[j]
		if a.Stage != b.Stage {
			return a.Stage < b.Stage
		}
		if rank[a.Type] != rank[b.Type] {
			return rank[a.Type] < rank[b.Type]
		}
		if na, nb := strings.ToLower(nameOfKey(a.Key)), strings.ToLower(nameOfKey(b.Key)); na != nb {
			return na < nb
		}
		return a.Key < b.Key
	})

	// lines: steps from level n to level n+1 between shown elements
	seenEdge := map[string]bool{}
	for _, n := range res.Nodes {
		for _, s := range next[n.Key] {
			if vis[s.to] && stage[s.to] == n.Stage+1 && !seenEdge[s.rel.ID] {
				seenEdge[s.rel.ID] = true
				res.Edges = append(res.Edges, GraphEdge{ID: s.rel.ID, Type: s.rel.Type, From: s.rel.From, To: s.rel.To})
			}
		}
	}

	// summary per layer (without start) and touched initiatives
	count := map[string]int{}
	for _, n := range res.Nodes {
		if n.Key != q.Key {
			count[n.Type]++
		}
	}
	// business units first: 'Who is hit?' is the question of management
	order := []model.TypeDef{*model.TypeByID(model.TypeBusinessUnit)}
	for _, t := range model.Types {
		if t.ID != model.TypeBusinessUnit {
			order = append(order, t)
		}
	}
	var parts []string
	for _, t := range order {
		if c := count[t.ID]; c > 0 {
			l := lang.TypeCountLabel(q.Lang, t.ID, c)
			res.Summary = append(res.Summary, GraphCount{Type: t.ID, Label: l, Count: c})
			parts = append(parts, lang.Tr(q.Lang, "graph.summary.count", "n", c, "label", l))
		}
	}
	proj := map[string]bool{}
	for _, r := range rels {
		if r.Type == model.RelAffects && vis[r.To] && !vis[r.From] && exists(r.From) {
			proj[r.From] = true
		}
	}
	for p := range proj {
		res.Projects = append(res.Projects, p)
	}
	sort.Strings(res.Projects)
	if n := len(res.Projects); n > 0 {
		parts = append(parts, lang.Tr(q.Lang, "graph.summary.projects", "n", n))
	}
	res.SummaryText = strings.Join(parts, lang.T(q.Lang, "fmt.list.sep")) // empty: nothing found
	return res, nil
}
