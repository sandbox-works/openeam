// Package analysis derives everything that is calculated, not stored: the
// picture (current state or target state at a reference date, with the
// effect of initiatives), the dependency graph, derived criticality,
// location, operating mode and protection need, 'Used by' and the gap
// analysis. It knows neither accounts nor import nor HTTP and sits above
// store (lang < model < store < analysis < accounts < importer <
// maintenance < server < main).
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
// Target state at a reference date with the effect of initiatives,
// one calculation for map, dependency graph, derived criticality and gap
// analysis. Decided by the user on 2026-11-07:
//
// Current state (today): only state "Current", Valid from/until against
// today. Initiatives have no effect; the current state shows what the data says.
//
// Target state at the reference date: every state, Valid from/until against
// the reference date, plus the initiatives via "affects" and their effect:
//   - An initiative takes effect if its end is on or before the reference
//     date. The start does not count. Without an end it has no effect.
//   - "on hold" never takes effect; planned, in progress and completed take
//     effect at the end (the plan is assumed to be kept).
//   - "replaces" and "retires": the element is removed from the end (an
//     earlier own Valid until still applies).
//   - "new": the element appears from the end; an own Valid from takes precedence.
//   - "changes": the element stays, marked "Change completed".
//
// 'New at the reference date': everything that is
// there in the target state at the reference date but not in the target
// state of today (same rule on both days), with a reason: own 'Valid from'
// ('from 01.01.2027') or the initiative with effect 'new' ('V-001'). An
// element without a date (such as state 'Target') is there on both days and
// so not new. The same rule applies to the dates (milestones, 'Next
// change'): an element with its own 'Valid from' is added on that day, not
// at the end of the initiative.
// ---------------------------------------------------------------------------

// Effect is the effect of an initiative on an element.
type Effect struct {
	Project string `json:"initiative"`
	Name    string `json:"name"`
	Effect  string `json:"effect"`
	End     string `json:"end"`
}

// PicElem is the state of an element in the chosen picture.
type PicElem struct {
	In      bool      `json:"in"`
	Note    string    `json:"note,omitempty"`    // reason if it is missing (target state)
	Gone    *Effect   `json:"gone,omitempty"`    // initiative by which it is removed
	Appears *Effect   `json:"appears,omitempty"` // initiative by which it appears
	Changes []Effect  `json:"changes"`           // "changes", completed by the reference date
	New     *Arrival  `json:"new,omitempty"`     // there in the target state, not today (new at the reference date)
	Crit    *CritView `json:"crit,omitempty"`    // derived criticality in this picture
	// Lifecycle is the lifecycle in the target state, set only if it differs
	// from the stored value ('Active' instead of stored 'Planned').
	// Never stored; current state and gap analysis keep the stored value.
	Lifecycle string `json:"lifecycle,omitempty"`
	// Leaves is the first initiative with which the element is removed
	// ('replaces' or 'retires'), also after the reference date; only in the
	// target state. For the note 'Today: ⚠ … · removed with V-001 on
	// 30.09.2027'.
	Leaves *Effect `json:"leaves,omitempty"`
	// Users are the business units that use the element in this picture
	// (derivedUsers in business_units.go); Areas is the number of different
	// top-level business units among them (sub-units count towards their
	// unit).
	Users []UseView `json:"users,omitempty"`
	Areas int       `json:"areas,omitempty"`
	// Contributors are, for goals, the business units whose capabilities
	// contribute to them (for the 'Business unit' filter, no 'Used by').
	Contributors []UseView `json:"contributors,omitempty"`
}

// Picture is the state of all elements in the chosen picture (current state or target state at a reference date).
type Picture struct {
	Mode     string              `json:"mode"` // model.ModeCurrent or model.ModeTarget
	Date     string              `json:"date"` // reference date; today for the current state
	Elements map[string]*PicElem `json:"elements"`
	// Dates on which initiatives take effect (all, by date), and the next
	// date after Date (nil: no further change planned)
	Milestones []Milestone `json:"milestones"`
	Next       *Milestone  `json:"next"`
	// Units are the business units in the picture by hierarchy (derivedUsers),
	// for the selection in the 'Business unit' filter.
	Units []UnitView `json:"units"`
}

// Arrival says why an element is there in the target state but not today.
type Arrival struct {
	Date    string `json:"date,omitempty"`       // from when: own 'Valid from' or end of the initiative
	Project string `json:"initiative,omitempty"` // initiative with effect 'new', if it is the reason
	Name    string `json:"name,omitempty"`       // name of this initiative
	Reason  string `json:"reason"`               // short form for display: 'from 01.01.2027' or 'V-001'
}

// Milestone is a date on which the picture changes: end of initiatives
// (same end combined) or a future own 'Valid from'.
type Milestone struct {
	Date     string   `json:"date"`
	Projects []string `json:"initiatives"` // keys of the initiatives; empty if only an own 'Valid from' takes effect
	Label    string   `json:"label"`       // names of the initiatives, e.g. "Einführung neues ERP"
	Text     string   `json:"text"`        // effect in short form, e.g. "ProFab ERP entfällt; …"
}

// ActsInPicture reports whether relations of type rel change the target state
// (projectEffects): only 'affects' from an initiative. The relationship dialog
// says so (DialogImpact).
func ActsInPicture(rel string) bool {
	return rel == model.RelAffects
}

// projectEffects returns the effects of the initiatives per affected
// element, sorted by end per element. 'On hold', initiatives without an end
// and 'affects' without an effect do not count.
func projectEffects(prio map[string]int, byKey map[string]*model.Element, rels []*model.Relation) map[string][]Effect {
	v := func(e *model.Element, a string) string { return model.ResolvedV(prio, e.Attrs, a) }
	effects := map[string][]Effect{}
	for _, r := range rels {
		p := byKey[r.From]
		if !ActsInPicture(r.Type) || p == nil || p.Type != model.TypeInitiative || v(p, model.AttrStatus) == model.StatusOnHold {
			continue
		}
		end := v(p, model.AttrEndDate)
		w := model.ResolvedV(prio, r.Attrs, model.RelAttrEffect)
		if end == "" || w == "" || byKey[r.To] == nil {
			continue
		}
		name := v(p, model.AttrName)
		if name == "" {
			name = p.Key
		}
		effects[r.To] = append(effects[r.To], Effect{Project: p.Key, Name: name, Effect: w, End: end})
	}
	for _, l := range effects {
		sort.Slice(l, func(i, j int) bool {
			if l[i].End != l[j].End {
				return l[i].End < l[j].End
			}
			return l[i].Project < l[j].Project
		})
	}
	return effects
}

// validFrom returns from when an element exists, as in the target state:
// own 'Valid from', otherwise the earliest end of an initiative with effect
// 'new'; empty if there is no such date (the element already applies).
func validFrom(prio map[string]int, e *model.Element, effects map[string][]Effect) string {
	if fromDate := model.ResolvedV(prio, e.Attrs, model.AttrValidFrom); fromDate != "" {
		return fromDate
	}
	for _, ef := range effects[e.Key] { // sorted by end
		if ef.Effect == model.EffectNew {
			return ef.End
		}
	}
	return ""
}

// In reports whether the element exists in this picture.
func (p *Picture) In(k string) bool { e := p.Elements[k]; return e != nil && e.In }

// BuildPicture calculates the picture. mode model.ModeCurrent (reference
// date = date as today) or model.ModeTarget (target state at reference date date).
// today is the current day; 'new at the reference date' and the future
// 'Valid from' dates refer to it (empty: like date). Texts (notes, reasons,
// dates) in language lng.
func BuildPicture(tx store.DataTx, prio map[string]int, lng, mode, date, today string) (*Picture, error) {
	if mode == "" {
		mode = model.ModeCurrent
	}
	if mode != model.ModeCurrent && mode != model.ModeTarget {
		return nil, model.Reject("mode", "err.picture.mode_unknown", "mode", mode)
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, model.Reject("date", "err.date.invalid", "value", date)
	}
	if today == "" || mode == model.ModeCurrent {
		today = date
	}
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

	effects := projectEffects(prio, byKey, rels)

	pic := &Picture{Mode: mode, Date: date, Elements: map[string]*PicElem{}}
	ownFrom := map[string]string{} // own 'Valid from' per element
	for _, e := range els {
		if fromDate := v(e, model.AttrValidFrom); fromDate != "" {
			ownFrom[e.Key] = fromDate
		}
	}
	pic.Milestones = milestones(lng, effects, ownFrom, today, func(k string) string {
		if n := v(byKey[k], model.AttrName); n != "" {
			return n
		}
		return k
	})
	for i := range pic.Milestones {
		if pic.Milestones[i].Date > date {
			pic.Next = &pic.Milestones[i]
			break
		}
	}
	if mode == model.ModeCurrent { // in the current state initiatives have no effect
		effects = nil
	}
	for _, e := range els {
		pe := &PicElem{In: true, Changes: []Effect{}}
		pic.Elements[e.Key] = pe
		z := v(e, model.AttrState)
		if z == "" {
			z = model.StateCurrent
		}
		if mode == model.ModeCurrent && z != model.StateCurrent {
			pe.In = false
			continue
		}
		fromDate, untilDate := v(e, model.AttrValidFrom), v(e, model.AttrValidUntil)
		var gone *Effect
		for i := range effects[e.Key] {
			ef := &effects[e.Key][i]
			switch ef.Effect {
			case model.EffectNew:
				if fromDate == "" && pe.Appears == nil { // earliest end (the list is sorted)
					pe.Appears = ef
				}
			case model.EffectReplaces, model.EffectRetires:
				if pe.Leaves == nil {
					pe.Leaves = ef
				}
				if ef.End <= date && gone == nil {
					gone = ef
				}
			case model.EffectChanges:
				if ef.End <= date {
					pe.Changes = append(pe.Changes, *ef)
				}
			}
		}
		switch {
		case fromDate != "" && fromDate > date:
			pe.In, pe.Note = false, lang.Tr(lng, "picture.note.valid_from", "date", lang.DateArg(fromDate))
		case pe.Appears != nil && pe.Appears.End > date:
			pe.In, pe.Note = false, lang.Tr(lng, "picture.note.appears", "name", pe.Appears.Name, "project", pe.Appears.Project,
				"effect", model.ValueArg(model.RelAttrEffect, model.EffectNew), "date", lang.DateArg(pe.Appears.End))
		case untilDate != "" && untilDate < date:
			pe.In, pe.Note = false, lang.Tr(lng, "picture.note.valid_until", "date", lang.DateArg(untilDate))
		case gone != nil:
			pe.In, pe.Gone = false, gone
			pe.Note = lang.Tr(lng, "picture.note.gone", "name", gone.Name, "project", gone.Project,
				"effect", model.ValueArg(model.RelAttrEffect, gone.Effect), "date", lang.DateArg(gone.End))
		}
		if !pe.In {
			pe.Changes = []Effect{}
		}
		// new at the reference date: there in the target state, not in the
		// target state of today. What would already be removed today is also
		// gone at the reference date; that leaves the two reasons why it is
		// still missing today.
		if mode == model.ModeTarget && pe.In && date > today {
			switch {
			case fromDate != "" && fromDate > today:
				pe.New = &Arrival{Date: fromDate, Reason: lang.Tr(lng, "picture.new.from", "date", lang.DateArg(fromDate))}
			case pe.Appears != nil && pe.Appears.End > today:
				pe.New = &Arrival{Date: pe.Appears.End, Project: pe.Appears.Project, Name: pe.Appears.Name, Reason: pe.Appears.Project}
			}
		}
		// What is there in the target state is in operation there: only
		// 'Planned' becomes 'Active', only for display.
		if mode == model.ModeTarget && pe.In && v(e, model.AttrLifecycleStatus) == model.LifecyclePlanned {
			pe.Lifecycle = model.LifecycleActive
		}
	}
	crits, err := DerivedCrits(tx, prio, lng, pic)
	if err != nil {
		return nil, err
	}
	for k, c := range crits {
		pic.Elements[k].Crit = c
	}
	ar, err := derivedUsers(tx, prio, lng, pic)
	if err != nil {
		return nil, err
	}
	for k, u := range ar.Users {
		pic.Elements[k].Users, pic.Elements[k].Areas = u.Users, u.Areas
	}
	for k, c := range ar.Contributors {
		pic.Elements[k].Contributors = c
	}
	pic.Units = ar.Units
	return pic, nil
}

// milestones groups the effects by date (sorted): end of initiatives and
// future own 'Valid from' (after today). An element with its own 'Valid
// from' is added on that day, not at the end of an initiative with effect
// 'new' (the same rule as in BuildPicture).
func milestones(lng string, effects map[string][]Effect, ownFrom map[string]string, today string, name func(string) string) []Milestone {
	type acc struct {
		projects map[string]string   // key -> name
		by       map[string][]string // effect group -> element names
	}
	byDate := map[string]*acc{}
	at := func(d string) *acc {
		a := byDate[d]
		if a == nil {
			a = &acc{projects: map[string]string{}, by: map[string][]string{}}
			byDate[d] = a
		}
		return a
	}
	for el, fromDate := range ownFrom {
		if fromDate > today {
			a := at(fromDate)
			if n := name(el); !contains(a.by[model.EffectNew], n) {
				a.by[model.EffectNew] = append(a.by[model.EffectNew], n)
			}
		}
	}
	for el, l := range effects {
		for _, ef := range l {
			a := at(ef.End)
			a.projects[ef.Project] = ef.Name
			if ef.Effect == model.EffectNew && ownFrom[el] != "" {
				continue // own 'Valid from' takes precedence
			}
			g := ef.Effect
			if g == model.EffectRetires {
				g = model.EffectReplaces
			}
			if n := name(el); !contains(a.by[g], n) { // each element only once per group
				a.by[g] = append(a.by[g], n)
			}
		}
	}
	out := []Milestone{}
	for d, a := range byDate {
		m := Milestone{Date: d}
		for k := range a.projects {
			m.Projects = append(m.Projects, k)
		}
		sort.Strings(m.Projects)
		var names []string
		for _, k := range m.Projects {
			names = append(names, a.projects[k])
		}
		m.Label = lang.ListArg(names).In(lng)
		if len(names) == 0 {
			m.Label = lang.T(lng, "picture.milestone.own_valid_from")
			m.Projects = []string{}
		}
		var parts []string
		for _, w := range []string{model.EffectReplaces, model.EffectNew, model.EffectChanges} {
			l := a.by[w]
			if len(l) == 0 {
				continue
			}
			sort.Strings(l)
			who := lang.ListArg(l)
			if len(l) > 3 {
				who = lang.ArgOf(lang.NewMsg("picture.milestone.elements", "n", len(l)))
			}
			parts = append(parts, lang.Tr(lng, "picture.milestone."+w, "n", len(l), "who", who))
		}
		m.Text = strings.Join(parts, lang.T(lng, "fmt.join.groups"))
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func contains(l []string, x string) bool {
	for _, y := range l {
		if y == x {
			return true
		}
	}
	return false
}
