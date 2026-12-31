package analysis

import (
	"strings"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Derived details operating mode and protection need ("derived, not stored").
// The only calculation for them: the UI gets the result via /api/state
// (StateView.Derived), other programs via /api/v1/elements (derived, reasons).
//
// - Location: 'located in' directly, otherwise via 'runs on' (up to six
//   levels) the first location found. Also used to group the map by
//   location.
// - Operating mode (applications, IT systems): an own value takes
//   precedence; otherwise from the location: cloud region → 'Cloud', operator
//   starts with 'in-house' → 'On-premises (own site)', other operator →
//   'Service provider data centre', location without details → '–'.
// - Protection need (applications): maximum of the data objects that the
//   application 'processes'; on a tie the first one found counts.
//
// It is calculated on the stored data (as before in the UI), not on the
// target state.
// ---------------------------------------------------------------------------

// DerivedValue is a derived value with its reason.
type DerivedValue struct {
	Value string `json:"value"`
	Own   bool   `json:"own,omitempty"`  // own value of the element, not derived
	From  string `json:"from,omitempty"` // key of the element the value comes from
	Text  string `json:"text"`           // reason for display
}

// DerivedAttrs are the derived details of an element.
type DerivedAttrs struct {
	Location   string        `json:"location,omitempty"`   // key of the location
	OpMode     *DerivedValue `json:"opMode,omitempty"`     // operating mode
	Protection *DerivedValue `json:"protection,omitempty"` // protection need
}

var protectionRank = map[string]int{model.ProtNormal: 1, model.ProtHigh: 2, model.ProtVeryHigh: 3}

// DeriveAttrs calculates location, operating mode and protection need for
// all elements. Elements without any detail are missing from the result.
func DeriveAttrs(lng string, prio map[string]int, els []*model.Element, rels []*model.Relation) map[string]*DerivedAttrs {
	byKey := make(map[string]*model.Element, len(els))
	for _, e := range els {
		byKey[e.Key] = e
	}
	out := map[string][]*model.Relation{}
	for _, r := range rels { // order as stored
		out[r.From] = append(out[r.From], r)
	}
	v := func(e *model.Element, a string) string {
		if e == nil {
			return ""
		}
		return model.ResolvedV(prio, e.Attrs, a)
	}
	name := func(k string) string {
		if n := v(byKey[k], model.AttrName); n != "" {
			return n
		}
		return k
	}
	var location func(k string, depth int) string
	location = func(k string, depth int) string {
		for _, r := range out[k] {
			if r.Type == model.RelLocatedIn {
				return r.To
			}
		}
		if depth > 5 {
			return ""
		}
		for _, r := range out[k] {
			if r.Type == model.RelRunsOn {
				if l := location(r.To, depth+1); l != "" {
					return l
				}
			}
		}
		return ""
	}

	res := map[string]*DerivedAttrs{}
	for _, e := range els {
		d := &DerivedAttrs{Location: location(e.Key, 0)}
		if e.Type == model.TypeApplication || e.Type == model.TypeITSystem {
			if own := v(e, model.AttrOperatingMode); own != "" {
				d.OpMode = &DerivedValue{Value: own, Own: true, Text: lang.T(lng, "derive.own_value")}
			} else if d.Location != "" {
				s := byKey[d.Location]
				typ, op := v(s, model.AttrLocationType), v(s, model.AttrOperator)
				val := lang.T(lng, "fmt.none")
				switch {
				case typ == model.LocCloudRegion:
					val = lang.T(lng, "derive.op_mode.cloud")
				case ownOperator(op):
					val = lang.T(lng, "derive.op_mode.on_premises")
				case op != "":
					val = lang.T(lng, "derive.op_mode.provider")
				}
				d.OpMode = &DerivedValue{Value: val, From: d.Location, Text: lang.Tr(lng, "derive.from_location", "location", name(d.Location))}
			}
		}
		if e.Type == model.TypeApplication {
			for _, r := range out[e.Key] {
				if r.Type != model.RelProcesses {
					continue
				}
				val := v(byKey[r.To], model.AttrProtectionNeed)
				if protectionRank[val] == 0 {
					continue
				}
				if d.Protection == nil || protectionRank[val] > protectionRank[d.Protection.Value] {
					d.Protection = &DerivedValue{Value: val, From: r.To,
						Text: lang.Tr(lng, "derive.protection_from", "name", name(r.To))}
				}
			}
		}
		if d.Location != "" || d.OpMode != nil || d.Protection != nil {
			res[e.Key] = d
		}
	}
	return res
}

// ownOperator reports whether the operator of a location is the own company
// ("eigener Betrieb", "Eigenbetrieb"; free text, recognised by the start of
// a word in every language: derive.operator.own).
func ownOperator(op string) bool {
	op = strings.ToLower(strings.TrimSpace(op))
	if op == "" {
		return false
	}
	for _, m := range lang.Texts() {
		if p := strings.ToLower(m["derive.operator.own"]); p != "" && strings.HasPrefix(op, p) {
			return true
		}
	}
	return false
}
