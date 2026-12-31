package analysis

import (
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Derivation of 'Used by'
//
// The only calculation for it; picture (/api/picture, /api/v1/picture), UI
// and /api/v1/elements read it. Rules:
//   - Capability: a business unit 'performs' it or a parent capability
//     (sub-capabilities via 'is part of', any depth; not
//     upwards).
//   - Application: a business unit 'uses' it ('directly') or it 'supports'
//     a capability that the business unit performs (also via the parent
//     capability).
//   - IT system, hardware: a used application 'runs on' them, also via
//     further IT systems. Not data objects and locations.
//   - Sub-units: what a business unit uses, every parent unit uses too
//     ('via Innendienst'), not the other way round.
//   - Only elements in the chosen picture count; 'Retired' counts neither
//     as target nor as intermediate link. 'Planned' counts, the use is then
//     'planned'; in the target state 'Planned' counts as 'Active'.
//   - Each element is visited only once per search (safe against cycles).
// ---------------------------------------------------------------------------

// UseView is a business unit that uses an element, with the reasons.
type UseView struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Via     []string `json:"via"`               // reasons: 'performs', 'directly', 'via Auftragsabwicklung' …
	Planned bool     `json:"planned,omitempty"` // only via planned elements ('Planned')
	Sub     bool     `json:"sub,omitempty"`     // only via sub-units (filter without sub-units)
}

// Usage holds all business units using an element; Areas counts the
// different top-level units (sub-units count towards their unit).
type Usage struct {
	Users []UseView `json:"users"`
	Areas int       `json:"areas"`
}

// reasons: reason → only planned? (an unplanned path wins)
type reasons map[string]bool

func (r reasons) add(why string, planned bool) {
	if p, ok := r[why]; !ok || p {
		r[why] = planned
	}
}

func (r reasons) planned() bool {
	for _, p := range r {
		if !p {
			return false
		}
	}
	return len(r) > 0
}

// AreaResult is the result of derivedUsers.
type AreaResult struct {
	Users        map[string]*Usage    // element → using business units (without users: missing)
	Contributors map[string][]UseView // goal → business units whose capabilities contribute
	Units        []UnitView           // business units in the picture by hierarchy
}

// UnitView is a business unit in the selection of the filter (indented by
// Depth; several parents: listed under each).
type UnitView struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Short    string   `json:"short,omitempty"` // abbreviation
	Depth    int      `json:"depth"`           // 0 = top-level unit
	Subunits []string `json:"subunits"`        // all sub-units, any depth
	Apps     int      `json:"apps"`            // used applications, with sub-units
	Planned  bool     `json:"planned,omitempty"`
}

// derivedUsers calculates 'Used by' for all elements in the picture pic,
// plus the goals of the used capabilities and the list of business units.
// Business units that are 'Retired' or not in the picture are missing everywhere.
func derivedUsers(tx store.DataTx, prio map[string]int, lng string, pic *Picture) (*AreaResult, error) {
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	byKey := map[string]*model.Element{}
	for _, e := range els {
		byKey[e.Key] = e
	}
	v := func(k, a string) string { return model.ResolvedV(prio, byKey[k].Attrs, a) }
	lifecycle := func(k string) string {
		if pe := pic.Elements[k]; pe != nil && pe.Lifecycle != "" {
			return pe.Lifecycle
		}
		return v(k, model.AttrLifecycleStatus)
	}
	active := func(k string) bool {
		return byKey[k] != nil && pic.In(k) && lifecycle(k) != model.LifecycleRetired
	}
	planned := func(k string) bool { return lifecycle(k) == model.LifecyclePlanned }
	name := func(k string) string {
		if n := v(k, model.AttrName); n != "" {
			return n
		}
		return k
	}
	typ := func(k string) string { return byKey[k].Type }

	execs := map[string][]string{}      // business unit → capabilities (performs)
	uses := map[string][]string{}       // business unit → applications (uses)
	supporters := map[string][]string{} // capability → applications (supports)
	subCaps := map[string][]string{}    // capability → sub-capabilities
	runsOn := map[string][]string{}     // element → what it runs on
	parents := map[string][]string{}    // business unit → parents
	for _, r := range rels {
		if !active(r.From) || !active(r.To) {
			continue
		}
		f, t := typ(r.From), typ(r.To)
		switch {
		case r.Type == model.RelPerforms:
			execs[r.From] = append(execs[r.From], r.To)
		case r.Type == model.RelUses:
			uses[r.From] = append(uses[r.From], r.To)
		case r.Type == model.RelSupports && f == model.TypeApplication && t == model.TypeCapability:
			supporters[r.To] = append(supporters[r.To], r.From)
		case r.Type == model.RelPartOf && f == model.TypeCapability && t == model.TypeCapability:
			subCaps[r.To] = append(subCaps[r.To], r.From)
		case r.Type == model.RelPartOf && f == model.TypeBusinessUnit && t == model.TypeBusinessUnit:
			parents[r.From] = append(parents[r.From], r.To)
		case r.Type == model.RelRunsOn:
			runsOn[r.From] = append(runsOn[r.From], r.To)
		}
	}
	for _, m := range []map[string][]string{execs, uses, supporters, subCaps, runsOn, parents} {
		for k := range m {
			sort.Strings(m[k])
		}
	}
	via := func(path []string) string {
		names := make([]string, len(path))
		for i, k := range path {
			names[i] = name(k)
		}
		return lang.Tr(lng, "users.via.path", "path", strings.Join(names, " › "))
	}
	anyPlanned := func(path []string) bool {
		for _, k := range path {
			if planned(k) {
				return true
			}
		}
		return false
	}
	// walk: breadth-first search from start via next; fn gets every reached
	// element with the path (without start). Each element only once.
	walk := func(start string, next map[string][]string, fn func(k string, path []string)) {
		prev := map[string]string{start: ""}
		queue := []string{start}
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			for _, n := range next[k] {
				if _, seen := prev[n]; seen {
					continue
				}
				prev[n] = k
				queue = append(queue, n)
				var path []string
				for x := n; x != start; x = prev[x] {
					path = append([]string{x}, path...)
				}
				fn(n, path)
			}
		}
	}

	// own: what a business unit uses itself (without sub-units)
	own := map[string]map[string]reasons{}
	for _, e := range els {
		org := e.Key
		if e.Type != model.TypeBusinessUnit || !active(org) {
			continue
		}
		m := map[string]reasons{}
		add := func(k, why string, p bool) {
			if m[k] == nil {
				m[k] = reasons{}
			}
			m[k].add(why, p || planned(org))
		}
		for _, f := range execs[org] {
			add(f, model.RelPerforms, planned(f))
			apps := func(c string, path []string) { // path: from f to c
				for _, a := range supporters[c] {
					add(a, via(path), anyPlanned(append(path, a)))
				}
			}
			apps(f, []string{f})
			walk(f, subCaps, func(c string, path []string) {
				full := append([]string{f}, path...)
				add(c, via(full[:len(full)-1]), anyPlanned(full))
				apps(c, full)
			})
		}
		for _, a := range uses[org] {
			add(a, viaDirect, planned(a))
		}
		// technology below the used applications
		var apps []string
		for a := range m {
			if typ(a) == model.TypeApplication {
				apps = append(apps, a)
			}
		}
		sort.Strings(apps)
		for _, a := range apps {
			ap := m[a].planned()
			walk(a, runsOn, func(k string, path []string) {
				full := append([]string{a}, path...)
				if m[k] == nil {
					m[k] = reasons{}
				}
				m[k].add(via(full[:len(full)-1]), ap || anyPlanned(full) || planned(org))
			})
		}
		own[org] = m
	}

	// Sub-units count towards the parent unit; roots: top-level
	// units per business unit (for Areas)
	type entry struct {
		rs  reasons
		own bool // also without sub-units (performed or used itself)
	}
	all := map[string]map[string]*entry{} // element → business unit → reasons
	put := func(k, org, why string, p, own bool) {
		if all[k] == nil {
			all[k] = map[string]*entry{}
		}
		x := all[k][org]
		if x == nil {
			x = &entry{rs: reasons{}}
			all[k][org] = x
		}
		x.rs.add(why, p)
		x.own = x.own || own
	}
	roots := map[string][]string{}
	for org, m := range own {
		for k, rs := range m {
			for why, p := range rs {
				put(k, org, why, p, true)
			}
		}
		top := map[string]bool{}
		if len(parents[org]) == 0 {
			top[org] = true
		}
		walk(org, parents, func(p string, path []string) {
			if len(parents[p]) == 0 {
				top[p] = true
			}
			// path from below: sub-unit(s) between p and org
			chain := append([]string{org}, path[:len(path)-1]...)
			for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
				chain[i], chain[j] = chain[j], chain[i]
			}
			for k, rs := range m {
				put(k, p, via(chain), rs.planned() || anyPlanned(chain) || planned(p), false)
			}
		})
		if len(top) == 0 { // only in old data with a ring: counts on its own
			top[org] = true
		}
		for t := range top {
			roots[org] = append(roots[org], t)
		}
	}
	view := func(org string, x *entry) UseView {
		uv := UseView{Key: org, Name: name(org), Planned: x.rs.planned(), Sub: !x.own}
		for why := range x.rs {
			uv.Via = append(uv.Via, why)
		}
		sort.Slice(uv.Via, func(i, j int) bool { return viaLess(uv.Via[i], uv.Via[j]) })
		for i, why := range uv.Via {
			switch why { // reasons are text for people
			case model.RelPerforms:
				uv.Via[i] = lang.RelLabel(lng, model.RelPerforms)
			case viaDirect:
				uv.Via[i] = lang.T(lng, "users.via.direct")
			}
		}
		return uv
	}

	res := &AreaResult{Users: map[string]*Usage{}, Contributors: map[string][]UseView{}, Units: []UnitView{}}
	for k, m := range all {
		if typ(k) == model.TypeBusinessUnit {
			continue
		}
		u := &Usage{Users: []UseView{}}
		areas := map[string]bool{}
		for org, x := range m {
			u.Users = append(u.Users, view(org, x))
			for _, r := range roots[org] {
				areas[r] = true
			}
		}
		sort.Slice(u.Users, func(i, j int) bool { return u.Users[i].Key < u.Users[j].Key })
		u.Areas = len(areas)
		res.Users[k] = u
	}

	// Goals: business units whose capabilities contribute to them (only for
	// the 'Business unit' filter of the map; no 'Used by')
	contrib := map[string]map[string]*entry{}
	for _, r := range rels {
		if r.Type != model.RelContributesTo || !active(r.From) || !active(r.To) || typ(r.From) != model.TypeCapability {
			continue
		}
		for org, x := range all[r.From] {
			if contrib[r.To] == nil {
				contrib[r.To] = map[string]*entry{}
			}
			c := contrib[r.To][org]
			if c == nil {
				c = &entry{rs: reasons{}}
				contrib[r.To][org] = c
			}
			c.rs.add(via([]string{r.From}), x.rs.planned())
			c.own = c.own || x.own
		}
	}
	for k, m := range contrib {
		for org, x := range m {
			res.Contributors[k] = append(res.Contributors[k], view(org, x))
		}
		sort.Slice(res.Contributors[k], func(i, j int) bool { return res.Contributors[k][i].Key < res.Contributors[k][j].Key })
	}

	// List of business units by hierarchy (for the selection in the filter):
	// top-level first, sub-units indented below, per level by name
	children := map[string][]string{}
	var orgs []string
	for org := range own {
		orgs = append(orgs, org)
		for _, p := range parents[org] {
			children[p] = append(children[p], org)
		}
	}
	byName := func(l []string) {
		sort.Slice(l, func(i, j int) bool {
			if a, b := name(l[i]), name(l[j]); a != b {
				return a < b
			}
			return l[i] < l[j]
		})
	}
	byName(orgs)
	for k := range children {
		byName(children[k])
	}
	apps := map[string]int{}
	for k, u := range res.Users {
		if typ(k) == model.TypeApplication {
			for _, x := range u.Users {
				apps[x.Key]++
			}
		}
	}
	listed := map[string]bool{}
	var add func(org string, depth int, path map[string]bool)
	add = func(org string, depth int, path map[string]bool) {
		if path[org] {
			return // ring in old data
		}
		listed[org] = true
		uv := UnitView{Key: org, Name: name(org), Short: v(org, model.AttrAbbreviation), Depth: depth, Apps: apps[org],
			Planned: planned(org), Subunits: []string{}}
		walk(org, children, func(k string, _ []string) { uv.Subunits = append(uv.Subunits, k) })
		sort.Strings(uv.Subunits)
		res.Units = append(res.Units, uv)
		path[org] = true
		for _, c := range children[org] {
			add(c, depth+1, path)
		}
		delete(path, org)
	}
	for _, org := range orgs {
		if len(parents[org]) == 0 {
			add(org, 0, map[string]bool{})
		}
	}
	for _, org := range orgs { // only in a ring: without a top-level unit
		if !listed[org] {
			add(org, 0, map[string]bool{})
		}
	}
	return res, nil
}

// viaDirect is the reason 'directly' (the business unit uses the
// application via 'uses'), shown as users.via.direct.
const viaDirect = "direct"

// viaLess sorts 'performs' and 'directly' first, then alphabetically.
func viaLess(a, b string) bool {
	rank := func(s string) int {
		switch s {
		case model.RelPerforms:
			return 0
		case viaDirect:
			return 1
		}
		return 2
	}
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra < rb
	}
	return a < b
}

// UsersText returns "Innendienst (via Auftragsabwicklung); Vertrieb (via
// Innendienst)" for reasons (/api/v1/elements).
func UsersText(lng string, u *Usage) string {
	parts := make([]string, len(u.Users))
	for i, x := range u.Users {
		p := lang.Tr(lng, "users.reason", "name", x.Name, "via", strings.Join(x.Via, lang.T(lng, "fmt.join.groups")))
		if x.Planned {
			p = lang.Tr(lng, "users.reason_planned", "reason", p)
		}
		parts[i] = p
	}
	return strings.Join(parts, lang.T(lng, "fmt.join.groups"))
}

// AreaShown is the 'Business unit' filter (map and graph alike): the element
// belongs to the landscape of business unit area in the picture pic.
// Without sub-units (withSub false) only what it uses itself counts. Goals
// via the contributing capabilities; business units: itself and its
// sub-units.
func AreaShown(pic *Picture, key, typ, area string, withSub bool) bool {
	if typ == model.TypeBusinessUnit {
		if key == area {
			return true
		}
		if !withSub {
			return false
		}
		for _, u := range pic.Units {
			if u.Key == area {
				for _, s := range u.Subunits {
					if s == key {
						return true
					}
				}
			}
		}
		return false
	}
	pe := pic.Elements[key]
	if pe == nil {
		return false
	}
	for _, list := range [][]UseView{pe.Users, pe.Contributors} {
		for _, u := range list {
			if u.Key == area && (withSub || !u.Sub) {
				return true
			}
		}
	}
	return false
}
