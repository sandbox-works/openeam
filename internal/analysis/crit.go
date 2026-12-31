package analysis

import (
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Derived criticality for IT systems and hardware.
//
// Rule: an IT system or hardware is as critical as the most critical
// element that builds on it via "runs on" or "located in", directly or over
// several levels (maximum). Applications and IT systems/hardware with their
// own value count. Data exchange and "depends on" do not count;
// applications inherit nothing. Elements "Retired" pass nothing on. An own
// value takes precedence (EffectiveCrit). Calculated, not stored, like
// operating mode and protection need.
//
// State of the data: only elements that exist in the chosen picture count
// (current state today or target state at the reference date, BuildPicture).
// Removed elements pass nothing on; new ones count from when they appear.

var critRank = map[string]int{model.CritLow: 1, model.CritImportant: 2, model.CritBusinessCritical: 3}

// Relation types via which criticality is passed down.
var critRels = map[string]bool{model.RelRunsOn: true, model.RelLocatedIn: true}

// CritView is a derived criticality with its reason and the elements it comes from.
type CritView struct {
	Value   string   `json:"value"`
	Text    string   `json:"text"`          // e.g. "trägt geschäftskritische Anwendung ProFab ERP"
	Sources []string `json:"sources"`       // keys of the elements that determine the value
	Via     []string `json:"via,omitempty"` // keys of the elements directly on top, via which it comes
}

// DerivedCrits calculates the derived criticality of all IT systems and
// hardware in the picture pic. Elements without a value are missing from the result.
func DerivedCrits(tx store.DataTx, prio map[string]int, lng string, pic *Picture) (map[string]*CritView, error) {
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
	v := func(e *model.Element, a string) string { return model.ResolvedV(prio, e.Attrs, a) }
	active := func(k string) bool {
		e := byKey[k]
		return e != nil && pic.In(k) && v(e, model.AttrLifecycleStatus) != model.LifecycleRetired
	}
	name := func(k string) string {
		if n := v(byKey[k], model.AttrName); n != "" {
			return n
		}
		return k
	}
	carried := map[string][]string{} // carrier -> elements that run on it or are located in it
	for _, r := range rels {
		if critRels[r.Type] && active(r.From) && active(r.To) {
			carried[r.To] = append(carried[r.To], r.From)
		}
	}

	out := map[string]*CritView{}
	for _, e := range els {
		if (e.Type != model.TypeITSystem && e.Type != model.TypeHardware) || !active(e.Key) {
			continue
		}
		// Breadth-first search upwards; visited remembers the first level of the path.
		// Each element is visited only once, so cycles end by themselves.
		first := map[string]string{e.Key: ""}
		stage := map[string]int{e.Key: 0}
		queue := []string{e.Key}
		best := 0
		var srcs []string
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			for _, u := range carried[k] {
				if _, seen := first[u]; seen {
					continue
				}
				first[u] = first[k]
				if k == e.Key {
					first[u] = u
				}
				stage[u] = stage[k] + 1
				queue = append(queue, u)
				if r := critRank[v(byKey[u], model.AttrCriticality)]; r > best {
					best, srcs = r, []string{u}
				} else if r > 0 && r == best {
					srcs = append(srcs, u)
				}
			}
		}
		if best == 0 {
			continue
		}
		sort.SliceStable(srcs, func(i, j int) bool {
			if stage[srcs[i]] != stage[srcs[j]] {
				return stage[srcs[i]] < stage[srcs[j]]
			}
			return name(srcs[i]) < name(srcs[j])
		})
		cv := &CritView{Value: v(byKey[srcs[0]], model.AttrCriticality), Sources: srcs}
		seenVia := map[string]bool{}
		for _, s := range srcs {
			if f := first[s]; f != s && !seenVia[f] {
				seenVia[f] = true
				cv.Via = append(cv.Via, f)
			}
		}
		// Text: grouped by type, e.g. "trägt geschäftskritische Anwendungen A und B über C"
		// Word form per type and number in the language file (crit.carries.<type>,
		// German with an ending on the criticality value)
		var parts []string
		for _, typ := range []string{model.TypeApplication, model.TypeITSystem, model.TypeHardware} {
			var names []string
			for _, s := range srcs {
				if byKey[s].Type == typ {
					names = append(names, name(s))
				}
			}
			if len(names) > 0 {
				parts = append(parts, lang.Tr(lng, "crit.carries."+typ, "n", len(names), "crit", model.ValueArg(model.AttrCriticality, cv.Value),
					"names", lang.ListArg(names)))
			}
		}
		carries := strings.Join(parts, lang.T(lng, "crit.join"))
		cv.Text = lang.Tr(lng, "crit.text", "carries", carries)
		if len(cv.Via) > 0 {
			var via []string
			for _, k := range cv.Via {
				via = append(via, name(k))
			}
			cv.Text = lang.Tr(lng, "crit.text_via", "carries", carries, "via", lang.ListArg(via))
		}
		out[e.Key] = cv
	}
	return out, nil
}

// EffectiveCrit returns the own value if there is one, otherwise the derived one.
func EffectiveCrit(own string, d *CritView) (value string, derived bool) {
	if own != "" || d == nil {
		return own, false
	}
	return d.Value, true
}
