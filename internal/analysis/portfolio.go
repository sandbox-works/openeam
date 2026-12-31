package analysis

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Application portfolio: the only place that computes the
// suggestion from the two ratings, the deviation of the decision from it,
// the supporting facts and what implements the decision.
//
// It works on a finished picture (BuildPicture), so the same calculation
// serves the current state and any reference date. The ratings are always
// today's values. Nothing is stored: people decide, the program
// suggests. The types come from model.PortfolioTypes.
// ---------------------------------------------------------------------------

// PortfolioReport is the portfolio in one picture (/api/portfolio, /api/v1/portfolio).
type PortfolioReport struct {
	Mode string `json:"mode"` // model.ModeCurrent or model.ModeTarget
	Date string `json:"date"` // reference date; today for the current state
	Lead int    `json:"lead"` // lead time in months for the end of support
	// Items are the elements in the picture that are not retired, by key,
	// rated or not.
	Items []PortfolioItem `json:"items"`
}

// PortfolioItem is one element of the portfolio.
type PortfolioItem struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type"`
	// The two ratings from 1 to 4; missing if not entered.
	BusinessValue    int `json:"businessValue,omitempty"`
	TechnicalQuality int `json:"technicalQuality,omitempty"`
	// Suggestion is the decision that belongs to the field of the matrix and
	// so also names the field; missing without both ratings.
	Suggestion string `json:"suggestion,omitempty"`
	Decision   string `json:"decision,omitempty"` // as entered
	Note       string `json:"note,omitempty"`     // rationale as entered
	// Deviates: decision and suggestion differ. Contradicts: a high
	// technical quality although the facts say otherwise.
	Deviates    bool `json:"deviates"`
	Contradicts bool `json:"contradicts"`
	// Hints are the texts to both; a rationale switches off the one about the
	// deviation, not the one about the contradiction.
	Hints []string        `json:"hints"`
	Facts []PortfolioFact `json:"facts"`
	// the same hints by subject, for addGaps
	deviationHint string
	factHints     []string
	// Implementation of the decision; missing without a decision.
	Implementation *PortfolioImplementation `json:"implementation,omitempty"`
	// Gaps are the gaps of this element of the kinds PortfolioGapKinds, as in
	// the gap analysis; always empty in a target state and as long as no
	// element is rated.
	Gaps []PortfolioGap `json:"gaps"`
}

// PortfolioGap is one gap of the portfolio at its element.
type PortfolioGap struct {
	Kind     string `json:"kind"` // one of PortfolioGapKinds
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Text     string `json:"text"`
	// Effect is the effect with which a new initiative closes the gap;
	// missing if an initiative does not help.
	Effect string `json:"effect,omitempty"`
}

// PortfolioGapKinds lists the gap kinds of the portfolio (16 to 20) in the
// order of the gap analysis.
var PortfolioGapKinds = []string{model.GapEliminateWithoutInitiative, model.GapMigrateWithoutSuccessor,
	model.GapDecisionAgainstGrid, model.GapAssessmentAgainstFacts, model.GapApplicationUnassessed}

// PortfolioFact is one supporting fact for a rating, never turned into a number.
type PortfolioFact struct {
	Axis string `json:"axis"` // model.AttrBusinessValue or model.AttrTechnicalQuality
	Kind string `json:"kind"` // one of PortfolioFactKinds
	Text string `json:"text"`
}

// PortfolioImplementation says what carries out a decision.
type PortfolioImplementation struct {
	// Open: something would have to happen, but nothing is planned.
	Open bool `json:"open"`
	// Effect is the effect an initiative needs on the element to carry out
	// an open decision; only with Open.
	Effect      string               `json:"effect,omitempty"`
	Initiatives []Effect             `json:"initiatives"`
	Successors  []PortfolioSuccessor `json:"successors"` // only for 'migrate'
}

// PortfolioSuccessor is an element that replaces the one to be migrated.
type PortfolioSuccessor struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	From string `json:"from,omitempty"` // from when it applies; missing if it is already in place
}

// Kinds of supporting facts.
const (
	factCriticality  = model.AttrCriticality
	factCapabilities = "capabilities"
	factUsedBy       = model.DerivedUsedBy
	factLifecycle    = model.AttrLifecycleStatus
	factSupport      = "support"
	factSuccessor    = "successor"
)

// PortfolioFactKinds lists all kinds of supporting facts (for the API description).
var PortfolioFactKinds = []string{factCriticality, factCapabilities, factUsedBy, factLifecycle, factSupport, factSuccessor}

// highRating: 1 and 2 are low, 3 and 4 are high.
func highRating(n int) bool { return n >= 3 }

// suggestion returns the decision of the field of the matrix, empty if a
// rating is missing.
func suggestion(value, quality int) string {
	switch {
	case value == 0 || quality == 0:
		return ""
	case highRating(value) && highRating(quality):
		return model.DecisionInvest
	case highRating(value):
		return model.DecisionMigrate
	case highRating(quality):
		return model.DecisionTolerate
	}
	return model.DecisionEliminate
}

// PortfolioField is one field of the matrix: the decision it stands for and
// the steps of both ratings that belong to it, in display order.
type PortfolioField struct {
	Decision  string `json:"decision"`
	Values    []int  `json:"values"`
	Qualities []int  `json:"qualities"`
}

// PortfolioFields returns the fields of the matrix in display order (value
// from high to low, quality from low to high), derived from suggestion so
// that the matrix can never disagree with it.
func PortfolioFields() []PortfolioField {
	var out []PortfolioField
	for value := 4; value >= 1; value-- {
		for quality := 1; quality <= 4; quality++ {
			d := suggestion(value, quality)
			i := slices.IndexFunc(out, func(f PortfolioField) bool { return f.Decision == d })
			if i < 0 {
				i = len(out)
				out = append(out, PortfolioField{Decision: d})
			}
			if f := &out[i]; !slices.Contains(f.Values, value) {
				f.Values = append(f.Values, value)
			}
			if f := &out[i]; !slices.Contains(f.Qualities, quality) {
				f.Qualities = append(f.Qualities, quality)
			}
		}
	}
	return out
}

// rating reads a rating; anything but 1 to 4 counts as not entered.
func rating(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 4 {
		return 0
	}
	return n
}

// implementsDecision reports whether an initiative with this effect on the
// element carries out the decision. projectEffects has already left out
// initiatives on hold or without an end. A completed initiative says
// nothing about a decision to invest today, but the other two are done
// once it has taken effect.
func implementsDecision(decision, effect string, completed bool) bool {
	switch decision {
	case model.DecisionEliminate:
		return effect == model.EffectRetires || effect == model.EffectReplaces
	case model.DecisionMigrate:
		return effect == model.EffectReplaces
	case model.DecisionInvest:
		return effect == model.EffectChanges && !completed
	}
	return false
}

// implementingEffect returns the effect with which a new initiative carries
// out the decision, empty if nothing is needed. It is the usual one of
// those implementsDecision accepts; the person may choose another.
func implementingEffect(decision string) string {
	switch decision {
	case model.DecisionEliminate:
		return model.EffectRetires
	case model.DecisionMigrate:
		return model.EffectReplaces
	case model.DecisionInvest:
		return model.EffectChanges
	}
	return ""
}

// SuggestionReason explains a suggestion by the two ratings, for reasons in /api/v1.
func (it PortfolioItem) SuggestionReason(lng string) string {
	level := func(n int) lang.Msg {
		if highRating(n) {
			return lang.NewMsg("portfolio.level.high")
		}
		return lang.NewMsg("portfolio.level.low")
	}
	return lang.Tr(lng, "portfolio.reason", "value", it.BusinessValue, "value_level", level(it.BusinessValue),
		"quality", it.TechnicalQuality, "quality_level", level(it.TechnicalQuality))
}

// Portfolio computes the portfolio on the finished picture pic; lead is the
// lead time in months for the end of support, counted from its date.
func Portfolio(tx store.DataTx, prio map[string]int, lng string, pic *Picture, lead int) (PortfolioReport, error) {
	day, err := time.Parse("2006-01-02", pic.Date)
	if err != nil {
		return PortfolioReport{}, lang.NewError("err.gaps.date_invalid", "value", pic.Date)
	}
	els, err := tx.Elements()
	if err != nil {
		return PortfolioReport{}, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return PortfolioReport{}, err
	}
	return portfolioIn(prio, lng, pic, lead, day, els, rels), nil
}

// portfolioIn is Portfolio on elements and relations already read (GapsIn);
// day is the date of pic.
func portfolioIn(prio map[string]int, lng string, pic *Picture, lead int, day time.Time, els []*model.Element, rels []*model.Relation) PortfolioReport {
	rep := PortfolioReport{Mode: pic.Mode, Date: pic.Date, Lead: lead, Items: []PortfolioItem{}}
	horizon := leadHorizon(day, lead)
	v := func(e *model.Element, a string) string { return model.ResolvedV(prio, e.Attrs, a) }
	name := func(e *model.Element) string {
		if n := v(e, model.AttrName); n != "" {
			return n
		}
		return e.Key
	}
	retired := func(e *model.Element) bool { return v(e, model.AttrLifecycleStatus) == model.LifecycleRetired }
	byKey := map[string]*model.Element{}
	for _, e := range els {
		byKey[e.Key] = e
	}
	effects := projectEffects(prio, byKey, rels)
	successors := map[string][]*model.Element{} // as in GapsIn: also those not yet in the picture
	capabilities := map[string][]*model.Element{}
	for _, r := range rels {
		from, to := byKey[r.From], byKey[r.To]
		if from == nil || to == nil {
			continue
		}
		switch r.Type {
		case model.RelReplaces:
			successors[r.To] = append(successors[r.To], from)
		case model.RelSupports:
			if pic.In(r.To) && !retired(to) {
				capabilities[r.From] = append(capabilities[r.From], to)
			}
		}
	}

	for _, e := range els {
		if !slices.Contains(model.PortfolioTypes, e.Type) || !pic.In(e.Key) || retired(e) {
			continue
		}
		pe := pic.Elements[e.Key]
		it := PortfolioItem{Key: e.Key, Name: name(e), Type: e.Type,
			BusinessValue: rating(v(e, model.AttrBusinessValue)), TechnicalQuality: rating(v(e, model.AttrTechnicalQuality)),
			Decision: v(e, model.AttrPortfolioDecision), Note: v(e, model.AttrAssessmentNote),
			Hints: []string{}, Facts: []PortfolioFact{}, Gaps: []PortfolioGap{}}
		it.Suggestion = suggestion(it.BusinessValue, it.TechnicalQuality)

		fact := func(axis, kind string, text string) {
			it.Facts = append(it.Facts, PortfolioFact{Axis: axis, Kind: kind, Text: text})
		}
		// business value: criticality, capabilities, business units
		if c := v(e, model.AttrCriticality); c != "" {
			fact(model.AttrBusinessValue, factCriticality, lang.Tr(lng, "portfolio.fact.criticality", "value", model.ValueArg(model.AttrCriticality, c)))
		}
		fact(model.AttrBusinessValue, factCapabilities, capabilityText(lng, prio, capabilities[e.Key]))
		if len(pic.Units) > 0 { // without business units there is nothing to say
			if len(pe.Users) == 0 {
				fact(model.AttrBusinessValue, factUsedBy, lang.T(lng, "portfolio.fact.used_by_none"))
			} else {
				names := make([]string, len(pe.Users))
				for i, u := range pe.Users {
					names[i] = u.Name
				}
				fact(model.AttrBusinessValue, factUsedBy, lang.Tr(lng, "portfolio.fact.used_by", "n", len(names), "names", lang.ListArg(names)))
			}
		}
		// technical quality: lifecycle, end of support, successor
		lifecycle := v(e, model.AttrLifecycleStatus)
		if pe.Lifecycle != "" {
			lifecycle = pe.Lifecycle
		}
		if lifecycle != "" {
			fact(model.AttrTechnicalQuality, factLifecycle, lang.Tr(lng, "portfolio.fact.lifecycle", "value", model.ValueArg(model.AttrLifecycleStatus, lifecycle)))
		}
		end, which := supportEnd(prio, e)
		status := supportStatus(end, pic.Date, horizon)
		succ := successorAt(prio, successors[e.Key], effects, end)
		if status == supNone {
			fact(model.AttrTechnicalQuality, factSupport, lang.T(lng, "portfolio.fact.support_none"))
		} else {
			key := map[string]string{SupExpired: "portfolio.fact.support_expired", SupSoon: "portfolio.fact.support_soon",
				SupLater: "portfolio.fact.support_later"}[status]
			fact(model.AttrTechnicalQuality, factSupport, lang.Tr(lng, key,
				"support", lang.NewMsg("gap.support.which."+which), "date", lang.DateArg(end), "lead", lead))
			if succ.inTime {
				fact(model.AttrTechnicalQuality, factSuccessor, lang.T(lng, "portfolio.fact.successor_in_time"))
			} else if status != SupLater || len(successors[e.Key]) > 0 {
				fact(model.AttrTechnicalQuality, factSuccessor, lang.Tr(lng, "portfolio.fact.successor_not_in_time", "successor", succ.text()))
			}
		}

		if it.Decision != "" && it.Suggestion != "" && it.Decision != it.Suggestion {
			it.Deviates = true
			if strings.TrimSpace(it.Note) == "" {
				it.deviationHint = lang.Tr(lng, "portfolio.hint.deviates",
					"decision", model.ValueArg(model.AttrPortfolioDecision, it.Decision), "suggestion", model.ValueArg(model.AttrPortfolioDecision, it.Suggestion))
				it.Hints = append(it.Hints, it.deviationHint)
			}
		}
		if highRating(it.TechnicalQuality) {
			if status == SupExpired && !succ.inTime {
				it.Contradicts = true
				it.factHints = append(it.factHints, lang.Tr(lng, "portfolio.hint.contradicts_support", "quality", it.TechnicalQuality, "date", lang.DateArg(end)))
			}
			if lifecycle == model.LifecyclePhasingOut {
				it.Contradicts = true
				it.factHints = append(it.factHints, lang.Tr(lng, "portfolio.hint.contradicts_lifecycle", "quality", it.TechnicalQuality,
					"value", model.ValueArg(model.AttrLifecycleStatus, lifecycle)))
			}
			it.Hints = append(it.Hints, it.factHints...)
		}

		if it.Decision != "" {
			impl := &PortfolioImplementation{Initiatives: []Effect{}, Successors: []PortfolioSuccessor{}}
			for _, ef := range effects[e.Key] {
				if implementsDecision(it.Decision, ef.Effect, v(byKey[ef.Project], model.AttrStatus) == model.StatusCompleted) {
					impl.Initiatives = append(impl.Initiatives, ef)
				}
			}
			if it.Decision == model.DecisionMigrate {
				// in place or with a date; whether in time for the end of support is a fact above
				for _, s := range successors[e.Key] {
					from := validFrom(prio, s, effects)
					if retired(s) || from == "" && !successorPresent(prio, s) {
						continue
					}
					if from <= pic.Date {
						from = ""
					}
					impl.Successors = append(impl.Successors, PortfolioSuccessor{Key: s.Key, Name: name(s), From: from})
				}
				slices.SortFunc(impl.Successors, func(a, b PortfolioSuccessor) int { return strings.Compare(a.Key, b.Key) })
			}
			impl.Open = it.Decision != model.DecisionTolerate && len(impl.Initiatives) == 0 && len(impl.Successors) == 0
			if impl.Open {
				impl.Effect = implementingEffect(it.Decision)
			}
			it.Implementation = impl
		}
		rep.Items = append(rep.Items, it)
	}
	slices.SortFunc(rep.Items, func(a, b PortfolioItem) int { return strings.Compare(a.Key, b.Key) })
	if pic.Mode == model.ModeCurrent && rep.assessed() {
		for i := range rep.Items {
			it := &rep.Items[i]
			it.addGaps(lng, v(byKey[it.Key], model.AttrLifecycleStatus) == model.LifecyclePlanned)
		}
	}
	return rep
}

// assessed reports whether the portfolio is in use: at least one element has
// at least one rating. A decision alone does not count.
func (rep PortfolioReport) assessed() bool {
	return slices.ContainsFunc(rep.Items, func(it PortfolioItem) bool { return it.BusinessValue > 0 || it.TechnicalQuality > 0 })
}

// addGaps sets the gaps of an element from what is already computed about it.
// An open decision to invest is no gap, only a hint. planned: the element is
// not in use yet, so missing ratings are no gap.
func (it *PortfolioItem) addGaps(lng string, planned bool) {
	add := func(kind, severity, text, effect string) {
		it.Gaps = append(it.Gaps, PortfolioGap{Kind: kind, Title: lang.T(lng, "gap."+kind+".title"), Severity: severity, Text: text, Effect: effect})
	}
	if im := it.Implementation; im != nil && im.Open {
		switch it.Decision {
		case model.DecisionEliminate:
			add(model.GapEliminateWithoutInitiative, model.SevMedium, lang.T(lng, "gap.eliminate_without_initiative.text"), im.Effect)
		case model.DecisionMigrate:
			add(model.GapMigrateWithoutSuccessor, model.SevMedium, lang.T(lng, "gap.migrate_without_successor.text"), im.Effect)
		}
	}
	if it.deviationHint != "" {
		add(model.GapDecisionAgainstGrid, model.SevLow, it.deviationHint, "")
	}
	if len(it.factHints) > 0 {
		add(model.GapAssessmentAgainstFacts, model.SevLow, strings.Join(it.factHints, " "), "")
	}
	if it.Suggestion == "" && !planned {
		var missing []lang.Arg
		if it.BusinessValue == 0 {
			missing = append(missing, model.AttrArg(model.AttrBusinessValue))
		}
		if it.TechnicalQuality == 0 {
			missing = append(missing, model.AttrArg(model.AttrTechnicalQuality))
		}
		add(model.GapApplicationUnassessed, model.SevLow, lang.Tr(lng, "gap.application_unassessed.text", "fields", lang.JoinArg(missing)), "")
	}
}

// capabilityText says how many capabilities an element supports and how many
// of them have which strategic importance.
func capabilityText(lng string, prio map[string]int, caps []*model.Element) string {
	if len(caps) == 0 {
		return lang.T(lng, "portfolio.fact.capabilities_none")
	}
	text := lang.NewMsg("portfolio.fact.capabilities", "n", len(caps))
	var parts []lang.Arg
	for _, imp := range []string{model.ImportanceDifferentiating, model.ImportanceStandard, model.ImportanceMandatory} {
		n := 0
		for _, c := range caps {
			if model.ResolvedV(prio, c.Attrs, model.AttrStrategicImportance) == imp {
				n++
			}
		}
		if n > 0 {
			parts = append(parts, lang.ArgOf(lang.NewMsg("portfolio.fact.importance", "value", model.ValueArg(model.AttrStrategicImportance, imp), "n", n)))
		}
	}
	if len(parts) == 0 {
		return text.In(lng)
	}
	return lang.Tr(lng, "portfolio.fact.capabilities_importance", "text", text, "parts", lang.JoinArg(parts))
}
