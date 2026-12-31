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
// Gap analysis: lists shortcomings of the landscape, grouped by
// kind, with severity. The rule for the end of support is only here
// (supportEnd, supportStatus); the marks of the map (MapMarks) and
// derived.action_needed in /api/v1 come from this calculation.
//
// Severity: high for expired support of business-critical
// systems; medium for support running out and a capability lacking support;
// low for missing details. Added and confirmed by the user (07.11.2026):
// expired support without business criticality medium, conflicts
// and expired validity low. For IT systems and hardware the derived
// criticality (crit.go) applies if no own value is entered.
// Elements with lifecycle status "Retired" are not assessed.
// ---------------------------------------------------------------------------

var sevRank = map[string]int{model.SevHigh: 0, model.SevMedium: 1, model.SevLow: 2}

// Gap is an entry of the gap overview. Key is the element opened by a
// click (for conflicts on relations, the start element).
type Gap struct {
	Key      string            `json:"key"`
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Severity string            `json:"severity"`
	Text     string            `json:"text"`
	Attr     string            `json:"attr,omitempty"`
	Winner   *model.ValueView  `json:"winner,omitempty"`
	Others   []model.ValueView `json:"others"` // differing values (conflicts only), else empty
	// Effect is the effect with which a new initiative closes the gap (kinds
	// 16 and 17, from PortfolioImplementation.Effect); otherwise empty.
	Effect string `json:"effect,omitempty"`
	// ref tells entries of the same kind at the same element apart (the
	// relation for conflicts on relations, the path for rings); with kind,
	// key and attribute it identifies an entry in the plan comparison.
	ref string
}

// GapKind is one kind of gap with its rule, entries and counts per severity.
type GapKind struct {
	ID         string         `json:"id"`
	No         int            `json:"no"`
	Title      string         `json:"title"`
	Rule       string         `json:"rule"`
	Items      []Gap          `json:"items"`
	BySeverity map[string]int `json:"bySeverity"`
	// Inactive marks a kind that the analysis did not apply because its
	// precondition is missing (kind 15 before the first concern; kinds
	// 16 to 20 before the first rating);
	// the gap page leaves it out.
	Inactive bool `json:"inactive,omitempty"`
}

// GapReport is the result of the gap analysis at a reference date and lead time.
type GapReport struct {
	Date       string         `json:"date"`
	Lead       int            `json:"lead"`
	Total      int            `json:"total"`
	BySeverity map[string]int `json:"bySeverity"`
	Kinds      []GapKind      `json:"kinds"`
}

// Status of the end of support of an element. The only rule for it: gap kind
// (1), action needed in /api/v1 and the colour 'End of support' as well as the
// marks of the map (MapMarks) use it.
const (
	supNone    = ""        // no support date
	SupExpired = "expired" // before the reference date
	SupSoon    = "soon"    // within the lead time
	SupLater   = "later"   // after the lead time
)

// supportEnd returns the earlier date of vendor and internal support and
// which attribute it is; empty if none is entered.
func supportEnd(prio map[string]int, e *model.Element) (date, which string) {
	for _, a := range []string{model.AttrVendorSupportUntil, model.AttrInternalSupportUntil} {
		if d := model.ResolvedV(prio, e.Attrs, a); d != "" && (date == "" || d < date) {
			date, which = d, a
		}
	}
	return date, which
}

// supportStatus classifies an end of support (today and horizon YYYY-MM-DD).
func supportStatus(date, today, horizon string) string {
	switch {
	case date == "":
		return supNone
	case date < today:
		return SupExpired
	case date <= horizon:
		return SupSoon
	}
	return SupLater
}

// successorInfo is the successor of an element at the end of support.
type successorInfo struct {
	inTime bool   // a successor applies on or before the end of support
	key    string // otherwise: the earliest later successor with a date
	name   string
	from   string // and from when it applies
	// planned: name of a planned successor without a date (only named
	// if there is no later successor with a date)
	planned, plannedKey string
}

// successorAt checks the successors ('replaces') of an element with end of
// support date (decisions of the user of 07.11.2026): a successor counts
// only if it already applies at the end of support, that is its 'Valid
// from' or the end of the initiative that brings it as 'new' is on or
// before date (validFrom as in the target state). Without such a date it
// counts only if it is in place: state 'Current' (or empty) and lifecycle
// not 'Planned'. A merely planned successor without a date does not count.
func successorAt(prio map[string]int, succ []*model.Element, effects map[string][]Effect, date string) successorInfo {
	var out successorInfo
	for _, s := range succ {
		name := model.ResolvedV(prio, s.Attrs, model.AttrName)
		if name == "" {
			name = s.Key
		}
		from := validFrom(prio, s, effects)
		if from == "" {
			if successorPresent(prio, s) {
				return successorInfo{inTime: true}
			}
			if out.plannedKey == "" || s.Key < out.plannedKey {
				out.planned, out.plannedKey = name, s.Key
			}
			continue
		}
		if from <= date {
			return successorInfo{inTime: true}
		}
		if out.key == "" || from < out.from || from == out.from && s.Key < out.key {
			out.key, out.name, out.from = s.Key, name, from
		}
	}
	return out
}

// successorPresent: a successor without a date counts as in place if its
// state is 'Current' (empty counts as 'Current', as in the target state)
// and it is not 'Planned'.
func successorPresent(prio map[string]int, s *model.Element) bool {
	z := model.ResolvedV(prio, s.Attrs, model.AttrState)
	return (z == "" || z == model.StateCurrent) && model.ResolvedV(prio, s.Attrs, model.AttrLifecycleStatus) != model.LifecyclePlanned
}

// text returns the part of the note text about the successor.
func (s successorInfo) text() lang.Msg {
	switch {
	case s.key != "":
		return lang.NewMsg("gap.support.successor_later", "name", s.name, "date", lang.DateArg(s.from))
	case s.plannedKey != "":
		return lang.NewMsg("gap.support.successor_undated", "name", s.planned)
	}
	return lang.NewMsg("gap.support.no_successor")
}

// leadHorizon returns the last day of a lead time of lead months from day.
func leadHorizon(day time.Time, lead int) string {
	return day.AddDate(0, lead, 0).Format("2006-01-02")
}

// Gaps evaluates the landscape at the reference date today (YYYY-MM-DD) in the
// current state. lead is the lead time in months for the end of support. Texts
// in language lng.
func Gaps(tx store.DataTx, lng, today string, lead int) (GapReport, error) {
	if _, err := time.Parse("2006-01-02", today); err != nil {
		return GapReport{}, lang.NewError("err.gaps.date_invalid", "value", today)
	}
	prio, err := tx.Sources()
	if err != nil {
		return GapReport{}, err
	}
	// same calculation as map and graph, current state at the reference date
	pic, err := BuildPicture(tx, prio, lng, model.ModeCurrent, today, today)
	if err != nil {
		return GapReport{}, err
	}
	return GapsIn(tx, prio, lng, pic, lead)
}

// GapsIn evaluates the landscape in the finished picture pic (from
// BuildPicture) at its reference date, so that a caller with a picture does
// not calculate it again (plan comparison). lead is the lead time in months
// for the end of support.
//
// In the current state every element counts that is not 'Retired', as the gap
// analysis always did (also elements with state 'Target'). In the target state
// only elements in the picture count, and only relations whose two ends are in
// the picture; an element that is removed by the reference date has no gaps
// there, and a capability whose only application is removed is without
// support. Successors ('replaces') count in both pictures with their own date
// (successorAt), also if they appear only after the reference date; the note
// then names them as later.
func GapsIn(tx store.DataTx, prio map[string]int, lng string, pic *Picture, lead int) (GapReport, error) {
	today := pic.Date
	day, err := time.Parse("2006-01-02", today)
	if err != nil {
		return GapReport{}, lang.NewError("err.gaps.date_invalid", "value", today)
	}
	horizon := leadHorizon(day, lead)
	allEls, err := tx.Elements()
	if err != nil {
		return GapReport{}, err
	}
	allRels, err := tx.Relations()
	if err != nil {
		return GapReport{}, err
	}
	target := pic.Mode == model.ModeTarget
	counts := func(k string) bool { return !target || pic.In(k) }
	allByKey := map[string]*model.Element{}
	byKey := map[string]*model.Element{}
	var els []*model.Element
	for _, e := range allEls {
		allByKey[e.Key] = e
		if counts(e.Key) {
			byKey[e.Key] = e
			els = append(els, e)
		}
	}
	var rels []*model.Relation
	successors := map[string][]*model.Element{} // replaced element -> elements that 'replace' it
	for _, r := range allRels {
		if r.Type == model.RelReplaces && allByKey[r.From] != nil {
			successors[r.To] = append(successors[r.To], allByKey[r.From])
		}
		if counts(r.From) && counts(r.To) {
			rels = append(rels, r)
		}
	}
	// derived criticality of this picture (BuildPicture calculated it)
	crits := map[string]*CritView{}
	for k, pe := range pic.Elements {
		if pe.Crit != nil {
			crits[k] = pe.Crit
		}
	}
	relCount := map[string]int{}
	hasIn := map[string]map[string]bool{}  // target -> relation type
	hasOut := map[string]map[string]bool{} // start -> relation type
	for _, r := range rels {
		relCount[r.From]++
		relCount[r.To]++
		if hasIn[r.To] == nil {
			hasIn[r.To] = map[string]bool{}
		}
		if hasOut[r.From] == nil {
			hasOut[r.From] = map[string]bool{}
		}
		hasIn[r.To][r.Type] = true
		hasOut[r.From][r.Type] = true
	}
	effects := projectEffects(prio, allByKey, allRels)
	v := func(e *model.Element, attr string) string { return model.ResolvedV(prio, e.Attrs, attr) }
	name := func(e *model.Element) string {
		if n := v(e, model.AttrName); n != "" {
			return n
		}
		return e.Key
	}
	inactive := func(e *model.Element) bool { return v(e, model.AttrLifecycleStatus) == model.LifecycleRetired }

	kinds := []GapKind{
		{ID: model.GapSupport},
		{ID: model.GapCapability},
		{ID: model.GapApplication},
		{ID: model.GapNoRelation},
		{ID: model.GapConflict},
		{ID: model.GapNoOwner},
		{ID: model.GapValidity},
		{ID: model.GapNoBusinessUnit},
		{ID: model.GapRing},
		{ID: model.GapInitiativeOverdue},
		{ID: model.GapInitiativeWithoutGoal},
		{ID: model.GapInitiativeWithoutEffect},
		{ID: model.GapDependencyConflict},
		{ID: model.GapDriverWithoutGoal},
		{ID: model.GapGoalWithoutStakeholder},
	}
	for _, id := range PortfolioGapKinds {
		kinds = append(kinds, GapKind{ID: id})
	}
	for i := range kinds {
		kinds[i].Title = lang.T(lng, "gap."+kinds[i].ID+".title")
		kinds[i].Rule = lang.Tr(lng, "gap."+kinds[i].ID+".rule", "lead", lead)
	}

	add := func(i int, e *model.Element, sev, text string) *Gap {
		kinds[i].Items = append(kinds[i].Items, Gap{Key: e.Key, Name: name(e), Type: e.Type, Severity: sev, Text: text})
		return &kinds[i].Items[len(kinds[i].Items)-1]
	}

	for _, e := range els {
		if inactive(e) {
			continue
		}
		// (1) end of support
		date, which := supportEnd(prio, e)
		succ := successorAt(prio, successors[e.Key], effects, date)
		if st := supportStatus(date, today, horizon); (st == SupExpired || st == SupSoon) && !succ.inTime {
			src := lang.NewMsg("gap.support.which." + which)
			if st == SupExpired {
				sev := model.SevMedium
				text := lang.Tr(lng, "gap.support.expired", "support", src, "date", lang.DateArg(date), "successor", succ.text())
				crit, derived := EffectiveCrit(v(e, model.AttrCriticality), crits[e.Key])
				if crit == model.CritBusinessCritical {
					sev = model.SevHigh
					if derived {
						text = lang.Tr(lng, "gap.support.critical_derived", "text", text, "reason", crits[e.Key].Text)
					}
				}
				add(0, e, sev, text+usedByText(lng, pic, e.Key))
			} else {
				add(0, e, model.SevMedium, lang.Tr(lng, "gap.support.soon", "support", src, "date", lang.DateArg(date), "lead", lead,
					"successor", succ.text())+usedByText(lng, pic, e.Key))
			}
		}
		// (2) capability without application
		if e.Type == model.TypeCapability && !hasIn[e.Key][model.RelSupports] {
			add(1, e, model.SevMedium, lang.T(lng, "gap.capability_unsupported.text"))
		}
		// (3) application without capability
		if e.Type == model.TypeApplication && !hasOut[e.Key][model.RelSupports] {
			add(2, e, model.SevLow, lang.T(lng, "gap.application_without_capability.text"))
		}
		// (4) without relation; not for initiatives, kinds 11 and 12 say more
		// precisely what is missing
		if relCount[e.Key] == 0 && e.Type != model.TypeInitiative {
			add(3, e, model.SevLow, lang.T(lng, "gap.no_relation.text"))
		}
		// (5) conflicts on attributes of the element
		attrs := make([]string, 0, len(e.Attrs))
		for a := range e.Attrs {
			attrs = append(attrs, a)
		}
		sort.Strings(attrs)
		for _, a := range attrs {
			if w, alt, ok := model.Resolve(prio, e.Attrs[a]); ok && len(alt) > 0 {
				g := add(4, e, model.SevLow, conflictText(lng, model.AttrArg(a), a, w, alt))
				g.Attr, g.Winner, g.Others = a, &w, alt
			}
		}
		// (6) application without responsible
		if e.Type == model.TypeApplication && v(e, model.AttrResponsible) == "" {
			add(5, e, model.SevLow, lang.T(lng, "gap.no_owner.text"))
		}
		// (7) validity expired, but active
		if until := v(e, model.AttrValidUntil); until != "" && until < today {
			if st := v(e, model.AttrLifecycleStatus); st == model.LifecycleActive || st == model.LifecyclePhasingOut {
				add(6, e, model.SevLow, lang.Tr(lng, "gap.validity.text", "date", lang.DateArg(until), "status", model.ValueArg(model.AttrLifecycleStatus, st)))
			}
		}
		// (8) capability without performing business unit: covered if 'used
		// by' (derivedUsers) names a business unit; that includes the parent
		// capabilities. Only capabilities in the picture.
		if e.Type == model.TypeCapability && len(pic.Units) > 0 && pic.In(e.Key) && len(pic.Elements[e.Key].Users) == 0 {
			add(7, e, model.SevLow, lang.T(lng, "gap.no_business_unit.text"))
		}
	}
	// (9) rings in 'is part of': one entry per ring at the element with the
	// smallest key
	for _, ring := range partOfRings(byKey, rels) {
		names := make([]string, len(ring))
		for i, k := range ring {
			names[i] = name(byKey[k])
		}
		g := add(8, byKey[ring[0]], model.SevMedium, lang.Tr(lng, "gap.ring.text", "path", strings.Join(names, " › ")))
		g.ref = strings.Join(ring, " ")
	}
	// (10) to (13) planning: only in the current state, not in a target state
	// (plan comparison, preview at a date)
	if !target {
		planningGaps(lng, today, els, rels, byKey, v, name, add)
		driverGaps(lng, els, rels, byKey, v, add)
		kinds[14].Inactive = !stakeholderGaps(lng, els, rels, byKey, v, add)
		// (16) to (20) portfolio: Portfolio is the only place that computes
		// them
		pf := portfolioIn(prio, lng, pic, lead, day, allEls, allRels)
		first := len(kinds) - len(PortfolioGapKinds)
		for i, id := range PortfolioGapKinds {
			kinds[first+i].Inactive = !pf.assessed()
			for _, it := range pf.Items {
				for _, pg := range it.Gaps {
					if pg.Kind == id {
						add(first+i, allByKey[it.Key], pg.Severity, pg.Text).Effect = pg.Effect
					}
				}
			}
		}
	}
	// (5) conflicts on relations; the start element is opened
	for _, r := range rels {
		from, to := byKey[r.From], byKey[r.To]
		if from == nil || to == nil || inactive(from) {
			continue
		}
		attrs := make([]string, 0, len(r.Attrs))
		for a := range r.Attrs {
			attrs = append(attrs, a)
		}
		sort.Strings(attrs)
		for _, a := range attrs {
			if w, alt, ok := model.Resolve(prio, r.Attrs[a]); ok && len(alt) > 0 {
				g := add(4, from, model.SevLow, lang.Tr(lng, "gap.conflict.relation", "relation", model.RelArg(r.Type), "to", name(to),
					"conflict", conflictText(lng, lang.ArgOf(lang.NewMsg(lang.RelAttrKey(a))), a, w, alt)))
				g.Attr, g.Winner, g.Others, g.ref = a, &w, alt, r.ID
			}
		}
	}

	rep := GapReport{Date: today, Lead: lead, BySeverity: map[string]int{model.SevHigh: 0, model.SevMedium: 0, model.SevLow: 0}}
	for i := range kinds {
		k := &kinds[i]
		k.No = i + 1
		if k.Items == nil {
			k.Items = []Gap{}
		}
		sort.SliceStable(k.Items, func(a, b int) bool {
			x, y := k.Items[a], k.Items[b]
			if sevRank[x.Severity] != sevRank[y.Severity] {
				return sevRank[x.Severity] < sevRank[y.Severity]
			}
			if lx, ly := strings.ToLower(x.Name), strings.ToLower(y.Name); lx != ly {
				return lx < ly
			}
			return x.Key < y.Key
		})
		k.BySeverity = map[string]int{model.SevHigh: 0, model.SevMedium: 0, model.SevLow: 0}
		for i, g := range k.Items {
			if g.Others == nil { // lists always present, also in /api/v1
				k.Items[i].Others = []model.ValueView{}
			}
			k.BySeverity[g.Severity]++
			rep.BySeverity[g.Severity]++
		}
		rep.Total += len(k.Items)
	}
	rep.Kinds = kinds
	return rep, nil
}

// driverGaps adds the gap kind 14 (index 13): a driver (strategy element with
// kind ‘driver’, not ‘Retired’) that does not ‘contribute to’ any goal. A goal
// is a strategy element with kind ‘goal’ or an empty kind (model.IsGoal) that
// is not ‘Retired’ either.
func driverGaps(lng string, els []*model.Element, rels []*model.Relation, byKey map[string]*model.Element,
	v func(*model.Element, string) string, add func(int, *model.Element, string, string) *Gap) {
	retired := func(e *model.Element) bool { return v(e, model.AttrLifecycleStatus) == model.LifecycleRetired }
	toGoal := map[string]bool{}
	for _, r := range rels {
		to := byKey[r.To]
		if r.Type == model.RelContributesTo && to != nil && to.Type == model.TypeStrategy &&
			model.IsGoal(v(to, model.AttrKind)) && !retired(to) {
			toGoal[r.From] = true
		}
	}
	for _, e := range els {
		if e.Type == model.TypeStrategy && v(e, model.AttrKind) == model.KindDriver && !retired(e) && !toGoal[e.Key] {
			add(13, e, model.SevLow, lang.T(lng, "gap.driver_without_goal.text"))
		}
	}
}

// stakeholderGaps adds gap kind 15 (index 14): a goal (kind 'goal' or empty,
// not 'Retired') at which no stakeholder and no organisation unit has a
// concern, neither directly nor through a driver or a sub-goal that
// contributes to it, over any number of steps of 'contributes to' (safe
// against cycles). Stakeholders, organisation units, drivers and sub-goals
// that are 'Retired' pass nothing on. Only when there is at least one 'has a
// concern about' at all, whatever the lifecycle of its ends; otherwise every
// goal would be a gap. It reports whether the kind applies.
func stakeholderGaps(lng string, els []*model.Element, rels []*model.Relation, byKey map[string]*model.Element,
	v func(*model.Element, string) string, add func(int, *model.Element, string, string) *Gap) bool {
	retired := func(e *model.Element) bool { return v(e, model.AttrLifecycleStatus) == model.LifecycleRetired }
	any := false
	covered := map[string]bool{} // strategy elements with a concern
	up := map[string][]string{}  // strategy element -> strategy elements it contributes to
	for _, r := range rels {
		from, to := byKey[r.From], byKey[r.To]
		if from == nil || to == nil {
			continue
		}
		switch r.Type {
		case model.RelHasConcern:
			any = true
			if (from.Type == model.TypeStakeholder || from.Type == model.TypeBusinessUnit) && !retired(from) &&
				to.Type == model.TypeStrategy && !retired(to) {
				covered[to.Key] = true
			}
		case model.RelContributesTo:
			if from.Type == model.TypeStrategy && to.Type == model.TypeStrategy && !retired(from) && !retired(to) {
				up[from.Key] = append(up[from.Key], to.Key)
			}
		}
	}
	if !any {
		return false
	}
	// pass each concern upwards along 'contributes to'
	queue := make([]string, 0, len(covered))
	for k := range covered {
		queue = append(queue, k)
	}
	for len(queue) > 0 {
		k := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, n := range up[k] {
			if !covered[n] {
				covered[n] = true
				queue = append(queue, n)
			}
		}
	}
	for _, e := range els {
		if e.Type == model.TypeStrategy && model.IsGoal(v(e, model.AttrKind)) && !retired(e) && !covered[e.Key] {
			add(14, e, model.SevLow, lang.T(lng, "gap.goal_without_stakeholder.text"))
		}
	}
	return true
}

// planningGaps adds the gap kinds 10 to 13 for initiatives (indexes 9 to
// 12 of the kinds): overdue (end before today, planned or in progress),
// without goal ('serves') and without effect ('affects'), and 'depends on'
// between initiatives that contradicts the plan: the dependent initiative
// ends before its prerequisite (same day and missing ends are no
// contradiction), or the prerequisite is on hold. Initiatives on hold or
// completed are not assessed for 11 to 13.
func planningGaps(lng, today string, els []*model.Element, rels []*model.Relation, byKey map[string]*model.Element,
	v func(*model.Element, string) string, name func(*model.Element) string, add func(int, *model.Element, string, string) *Gap) {
	isInit := func(e *model.Element) bool { return e != nil && e.Type == model.TypeInitiative }
	assessed := func(e *model.Element) bool {
		st := v(e, model.AttrStatus)
		return st != model.StatusOnHold && st != model.StatusCompleted
	}
	serves, affects := map[string]bool{}, map[string]bool{}
	for _, r := range rels {
		switch r.Type {
		case model.RelServes:
			serves[r.From] = true
		case model.RelAffects:
			affects[r.From] = true
		}
	}
	for _, e := range els {
		if !isInit(e) {
			continue
		}
		st, end := v(e, model.AttrStatus), v(e, model.AttrEndDate)
		if end != "" && end < today && (st == model.StatusPlanned || st == model.StatusInProgress) {
			add(9, e, model.SevLow, lang.Tr(lng, "gap.initiative_overdue.text", "date", lang.DateArg(end), "status", model.ValueArg(model.AttrStatus, st)))
		}
		if !assessed(e) {
			continue
		}
		if !serves[e.Key] {
			add(10, e, model.SevLow, lang.T(lng, "gap.initiative_without_goal.text"))
		}
		if !affects[e.Key] {
			add(11, e, model.SevLow, lang.T(lng, "gap.initiative_without_effect.text"))
		}
	}
	for _, r := range rels {
		dep, pre := byKey[r.From], byKey[r.To]
		if r.Type != model.RelDependsOn || !isInit(dep) || !isInit(pre) || r.From == r.To || !assessed(dep) {
			continue
		}
		var g *Gap
		switch end, preEnd := v(dep, model.AttrEndDate), v(pre, model.AttrEndDate); {
		case v(pre, model.AttrStatus) == model.StatusOnHold:
			g = add(12, dep, model.SevMedium, lang.Tr(lng, "gap.dependency_conflict.on_hold", "name", name(pre), "key", pre.Key))
		case v(pre, model.AttrStatus) == model.StatusCompleted:
		case end != "" && preEnd != "" && end < preEnd:
			g = add(12, dep, model.SevMedium, lang.Tr(lng, "gap.dependency_conflict.text", "date", lang.DateArg(end),
				"name", name(pre), "key", pre.Key, "end", lang.DateArg(preEnd)))
		}
		if g != nil {
			g.ref = r.ID
		}
	}
}

// conflictText: label is the display text of field attr; values and sources
// appear with their display text.
func conflictText(lng string, label lang.Arg, attr string, w model.ValueView, alt []model.ValueView) string {
	var others []string
	for _, o := range alt {
		others = append(others, lang.Tr(lng, "gap.conflict.other", "value", model.ValueArg(attr, o.V), "source", model.SourceArg(o.Source), "priority", o.Prio))
	}
	return lang.Tr(lng, "gap.conflict.text", "field", label, "value", model.ValueArg(attr, w.V), "source", model.SourceArg(w.Source),
		"priority", w.Prio, "others", strings.Join(others, lang.T(lng, "fmt.join.groups")))
}

// ---------------------------------------------------------------------------
// Marks of the map: they come from the same calculation as the gap
// analysis (Gaps) and derived.action_needed in /api/v1. The UI only
// shows them.
// ---------------------------------------------------------------------------

// MapGapKinds are the gap kinds the map shows dashed.
var MapGapKinds = map[string]bool{model.GapCapability: true, model.GapNoRelation: true}

// SupportMark is the status of the end of support for the colour 'End of support'.
type SupportMark struct {
	Status string `json:"status"` // expired, soon, later (supportStatus)
	Date   string `json:"date"`
}

// Marks are the marks of an element on the map.
type Marks struct {
	Support *SupportMark `json:"support,omitempty"`
	Action  string       `json:"action,omitempty"` // action needed (text of gap kind 'support')
	Gaps    []string     `json:"gaps,omitempty"`   // texts of the gap kinds in MapGapKinds
	// Plan are the texts of the gap kinds 10 to 13 (PlanGapKinds) at an
	// initiative, for the roadmap.
	Plan []string `json:"plan,omitempty"`
}

// PlanGapKinds are the gap kinds of the planning, shown at the initiative in
// the roadmap.
var PlanGapKinds = map[string]bool{model.GapInitiativeOverdue: true, model.GapInitiativeWithoutGoal: true,
	model.GapInitiativeWithoutEffect: true, model.GapDependencyConflict: true}

// MapMarks calculates the marks of all elements at the reference date today
// with a lead time of lead months. Elements without marks are missing from the result.
func MapMarks(tx store.DataTx, lng, today string, lead int) (map[string]*Marks, error) {
	rep, err := Gaps(tx, lng, today, lead)
	if err != nil {
		return nil, err
	}
	day, _ := time.Parse("2006-01-02", today) // checked by Gaps
	horizon := leadHorizon(day, lead)
	prio, err := tx.Sources()
	if err != nil {
		return nil, err
	}
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	out := map[string]*Marks{}
	get := func(k string) *Marks {
		if out[k] == nil {
			out[k] = &Marks{}
		}
		return out[k]
	}
	for _, e := range els {
		if date, _ := supportEnd(prio, e); date != "" {
			get(e.Key).Support = &SupportMark{Status: supportStatus(date, today, horizon), Date: date}
		}
	}
	for _, k := range rep.Kinds {
		for _, g := range k.Items {
			switch {
			case k.ID == "support":
				get(g.Key).Action = g.Text
			case MapGapKinds[k.ID]:
				m := get(g.Key)
				m.Gaps = append(m.Gaps, g.Text)
			case PlanGapKinds[k.ID]:
				m := get(g.Key)
				m.Plan = append(m.Plan, g.Text)
			}
		}
	}
	return out, nil
}

// usedByText is the addition to action needed: the top-level business units
// that use the element today (sub-units count towards their unit, like the
// number of units), by name.
func usedByText(lng string, pic *Picture, key string) string {
	pe := pic.Elements[key]
	if pe == nil || len(pe.Users) == 0 {
		return ""
	}
	top := map[string]bool{}
	for _, u := range pic.Units {
		if u.Depth == 0 {
			top[u.Key] = true
		}
	}
	var names []string
	for _, u := range pe.Users {
		if top[u.Key] {
			n := u.Name
			if u.Planned {
				n = lang.Tr(lng, "gap.support.used_by_planned", "name", n)
			}
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return lang.Tr(lng, "gap.support.used_by", "names", strings.Join(names, lang.T(lng, "fmt.list.sep")))
}

// partOfRings returns the rings in 'is part of' (strongly connected
// components with more than one element or a self-reference, Tarjan). Per
// ring one path from the smallest key back to it, such as [FB-1 FB-2 FB-1].
func partOfRings(byKey map[string]*model.Element, rels []*model.Relation) [][]string {
	up := map[string][]string{}
	self := map[string]bool{}
	for _, r := range rels {
		if r.Type != model.RelPartOf || byKey[r.From] == nil || byKey[r.To] == nil {
			continue
		}
		up[r.From] = append(up[r.From], r.To)
		if r.From == r.To {
			self[r.From] = true
		}
	}
	var keys []string
	for k := range up {
		keys = append(keys, k)
		sort.Strings(up[k])
	}
	sort.Strings(keys)
	index, low, onStack := map[string]int{}, map[string]int{}, map[string]bool{}
	var stack []string
	var comps [][]string
	n := 0
	var strong func(v string)
	strong = func(v string) {
		index[v], low[v] = n, n
		n++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range up[v] {
			if _, seen := index[w]; !seen {
				strong(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			var c []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				c = append(c, w)
				if w == v {
					break
				}
			}
			comps = append(comps, c)
		}
	}
	for _, k := range keys {
		if _, seen := index[k]; !seen {
			strong(k)
		}
	}
	var rings [][]string
	for _, c := range comps {
		sort.Strings(c)
		start := c[0]
		if len(c) == 1 {
			if self[start] {
				rings = append(rings, []string{start, start})
			}
			continue
		}
		in := map[string]bool{}
		for _, k := range c {
			in[k] = true
		}
		inner := map[string][]string{}
		for _, k := range c {
			for _, t := range up[k] {
				if in[t] {
					inner[k] = append(inner[k], t)
				}
			}
		}
		// first step from start in the ring, then the shortest path back
		for _, t := range inner[start] {
			if t == start {
				continue
			}
			if p := model.RingPath(inner, t, start); p != nil {
				rings = append(rings, append([]string{start}, p...))
				break
			}
		}
	}
	sort.Slice(rings, func(i, j int) bool { return rings[i][0] < rings[j][0] })
	return rings
}
