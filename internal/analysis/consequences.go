package analysis

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Preview of consequences: what a change of start, end or status of an initiative does
// before it is saved. Unlike Compare (two dates on the same data) this
// compares the same date on two states of the data: before the change and
// after it, both in one transaction that is rolled back.
//
//   - Gaps today: the current state today before and after (the support rule
//     looks at the end of a successor with 'new').
//   - Target state: at the earlier of the two dates from which the
//     initiative takes effect, with the period in which the
//     target state differs: from the earlier date to the day before the
//     later one, or open if the initiative takes effect only before or only
//     after the change (on hold, no end).
//   - Plan states with a date in this period, each with its own picture.
//   - 'Next change' after today, before and after.
//
// Pictures are calculated once per date and state of the data.
// ---------------------------------------------------------------------------

// frozenTx serves elements, relations and source priorities from a copy
// taken inside a transaction, so that the state before a change can still
// be calculated after the change in the same transaction. It is the only
// place that keeps such a copy; every other method goes to the transaction.
type frozenTx struct {
	store.DataTx
	els   []*model.Element
	byKey map[string]*model.Element
	rels  []*model.Relation
	prio  map[string]int
}

// Freeze returns a read view of tx with the elements, relations and source
// priorities as they are now; later changes in tx do not show in it. The
// calculations of this package read nothing else. Only for reading.
func Freeze(tx store.DataTx) (store.DataTx, error) {
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	prio, err := tx.Sources()
	if err != nil {
		return nil, err
	}
	f := &frozenTx{DataTx: tx, els: els, byKey: make(map[string]*model.Element, len(els)), prio: prio}
	for _, e := range els {
		f.byKey[e.Key] = e
	}
	for _, r := range rels { // the JSON store returns its own relations: copy them
		c := *r
		c.Attrs = make(map[string][]model.Value, len(r.Attrs))
		for k, vs := range r.Attrs {
			c.Attrs[k] = append([]model.Value(nil), vs...)
		}
		f.rels = append(f.rels, &c)
	}
	return f, nil
}

func (f *frozenTx) Elements() ([]*model.Element, error)        { return f.els, nil }
func (f *frozenTx) Element(key string) (*model.Element, error) { return f.byKey[key], nil }
func (f *frozenTx) Relations() ([]*model.Relation, error)      { return f.rels, nil }
func (f *frozenTx) Sources() (map[string]int, error) {
	out := make(map[string]int, len(f.prio))
	for k, v := range f.prio {
		out[k] = v
	}
	return out, nil
}

// StateDiff is the difference in one picture between before and after the
// change: elements removed, new or changed at Date, and the gaps.
type StateDiff struct {
	Date    string       `json:"date"`
	Gone    []ElemChange `json:"gone"`
	New     []ElemChange `json:"new"`
	Changed []ElemChange `json:"changed"`
	// Gaps are the differences of the gap analysis; nil if not calculated.
	Gaps *GapDiff `json:"gaps"`
}

// PlanDiff is the difference in the target state at a plan state.
type PlanDiff struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	StateDiff
}

// Consequences is the preview of a change of start, end or status of an
// initiative.
type Consequences struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Lead int    `json:"lead"`
	// EffectBefore and EffectAfter are the dates from which the initiative
	// takes effect before and after the change (its end); empty if it
	// never takes effect (on hold, no end).
	EffectBefore string `json:"effectBefore"`
	EffectAfter  string `json:"effectAfter"`
	// From and Until are the period in which the target state differs:
	// From is the earlier of the two dates, Until the day before the later
	// one, empty if the period has no end. Both empty: the target state is
	// the same at every date.
	From  string `json:"from"`
	Until string `json:"until"`
	// Today are the differences of the gaps in the current state today.
	Today GapDiff `json:"today"`
	// Target is the difference in the target state at From; nil without period.
	Target *StateDiff `json:"target"`
	// Plans are the plan states with a date in the period, by date.
	Plans []PlanDiff `json:"plans"`
	// NextBefore and NextAfter are the next change after today.
	NextBefore *Milestone `json:"nextBefore"`
	NextAfter  *Milestone `json:"nextAfter"`
	// None says that nothing of the above changes.
	None bool `json:"none"`
}

// PreviewOptions tune the preview: PlanGaps calculates the gap analysis for
// every plan state (otherwise only today and in the target state at From).
type PreviewOptions struct {
	PlanGaps bool
}

// takesEffect returns the date from which initiative e takes effect in the
// target state (its end, the same rule as projectEffects), empty if never.
func takesEffect(prio map[string]int, e *model.Element) string {
	if e == nil || model.ResolvedV(prio, e.Attrs, model.AttrStatus) == model.StatusOnHold {
		return ""
	}
	return model.ResolvedV(prio, e.Attrs, model.AttrEndDate)
}

// dayBefore returns the day before d (YYYY-MM-DD).
func dayBefore(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

// stateAt is a picture with its gaps (gaps may be missing).
type stateAt struct {
	pic  *Picture
	gaps *GapReport
}

// Preview calculates the consequences for initiative key between before (a
// view from Freeze, taken before the change) and after (the transaction
// with the change). today is the current day, lead the lead time in
// months; texts in language lng. It stops with ctx.Err() as soon as ctx
// ends (the request was cancelled).
func Preview(ctx context.Context, before, after store.DataTx, key, lng, today string, lead int, opt PreviewOptions) (*Consequences, error) {
	prioB, err := before.Sources()
	if err != nil {
		return nil, err
	}
	prioA, err := after.Sources()
	if err != nil {
		return nil, err
	}
	eb, err := before.Element(key)
	if err != nil {
		return nil, err
	}
	ea, err := after.Element(key)
	if err != nil {
		return nil, err
	}
	c := &Consequences{Key: key, Lead: lead, Plans: []PlanDiff{},
		EffectBefore: takesEffect(prioB, eb), EffectAfter: takesEffect(prioA, ea)}
	if ea != nil {
		c.Name = model.ResolvedV(prioA, ea.Attrs, model.AttrName)
	}
	if c.Name == "" {
		c.Name = key
	}
	if c.EffectBefore != c.EffectAfter {
		lo, hi := c.EffectBefore, c.EffectAfter
		if lo == "" || hi != "" && hi < lo {
			lo, hi = hi, lo
		}
		c.From = lo
		if hi != "" {
			c.Until = dayBefore(hi)
		}
	}

	els, err := after.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := after.Relations()
	if err != nil {
		return nil, err
	}
	// one picture per date and state of the data
	type pair struct{ b, a stateAt }
	calc := func(tx store.DataTx, prio map[string]int, mode, date string, withGaps bool) (stateAt, error) {
		if err := ctx.Err(); err != nil {
			return stateAt{}, err
		}
		pic, err := BuildPicture(tx, prio, lng, mode, date, today)
		if err != nil {
			return stateAt{}, err
		}
		s := stateAt{pic: pic}
		if withGaps {
			rep, err := GapsIn(tx, prio, lng, pic, lead)
			if err != nil {
				return stateAt{}, err
			}
			s.gaps = &rep
		}
		return s, nil
	}
	both := func(mode, date string, withGaps bool) (pair, error) {
		var p pair
		var err error
		if p.b, err = calc(before, prioB, mode, date, withGaps); err != nil {
			return p, err
		}
		p.a, err = calc(after, prioA, mode, date, withGaps)
		return p, err
	}

	now, err := both(model.ModeCurrent, today, true)
	if err != nil {
		return nil, err
	}
	c.Today = diffGaps(*now.b.gaps, *now.a.gaps)
	addCauses(lng, &Comparison{Gone: []ElemChange{}, Gaps: c.Today, PicFrom: now.b.pic}, rels)
	c.NextBefore, c.NextAfter = now.b.pic.Next, now.a.pic.Next

	if c.From != "" {
		target := map[string]pair{}
		diffAt := func(date string, withGaps bool) (StateDiff, error) {
			p, ok := target[date]
			if !ok || withGaps && p.b.gaps == nil {
				var err error
				if p, err = both(model.ModeTarget, date, withGaps); err != nil {
					return StateDiff{}, err
				}
				target[date] = p
			}
			return stateDiff(lng, prioA, date, p.b, p.a, els, rels, withGaps), nil
		}
		d, err := diffAt(c.From, true)
		if err != nil {
			return nil, err
		}
		c.Target = &d
		plans, err := after.PlanStates()
		if err != nil {
			return nil, err
		}
		for _, ps := range plans {
			if ps.Date < c.From || c.Until != "" && ps.Date > c.Until {
				continue
			}
			d, err := diffAt(ps.Date, opt.PlanGaps || ps.Date == c.From)
			if err != nil {
				return nil, err
			}
			c.Plans = append(c.Plans, PlanDiff{ID: ps.ID, Name: ps.Name, StateDiff: d})
		}
	}
	conflictCauses(lng, key, &c.Today)
	if c.Target != nil && c.Target.Gaps != nil {
		conflictCauses(lng, key, c.Target.Gaps)
	}
	for i := range c.Plans {
		if c.Plans[i].Gaps != nil {
			conflictCauses(lng, key, c.Plans[i].Gaps)
		}
	}
	c.None = emptyGapDiff(c.Today) && sameMilestone(c.NextBefore, c.NextAfter) && (c.Target == nil || c.Target.empty())
	for _, p := range c.Plans {
		c.None = c.None && p.empty()
	}
	return c, nil
}

func emptyGapDiff(d GapDiff) bool { return len(d.Closed)+len(d.New)+len(d.Changed) == 0 }

func (d StateDiff) empty() bool {
	return len(d.Gone)+len(d.New)+len(d.Changed) == 0 && (d.Gaps == nil || emptyGapDiff(*d.Gaps))
}

func sameMilestone(a, b *Milestone) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Date == b.Date && a.Label == b.Label && a.Text == b.Text
}

// stateDiff compares the picture before with the picture after at the same
// date: removed (there before, not after), new and changed (an effect
// 'changes' completed in only one of them).
func stateDiff(lng string, prio map[string]int, date string, b, a stateAt, els []*model.Element, rels []*model.Relation, withGaps bool) StateDiff {
	d := StateDiff{Date: date, Gone: []ElemChange{}, New: []ElemChange{}, Changed: []ElemChange{}}
	for _, e := range els {
		pb, pa := b.pic.Elements[e.Key], a.pic.Elements[e.Key]
		if pb == nil || pa == nil {
			continue
		}
		ch := ElemChange{Key: e.Key, Name: e.Key, Type: e.Type, Effects: []Effect{}}
		if n := model.ResolvedV(prio, e.Attrs, model.AttrName); n != "" {
			ch.Name = n
		}
		switch {
		case pb.In && !pa.In:
			ch.Reason = pa.Note
			if pa.Gone != nil {
				ch.Effects = append(ch.Effects, *pa.Gone)
				ch.Reason = pa.Gone.Project
			} else if pb.Appears != nil { // it comes only later now (or never)
				ch.Effects = append(ch.Effects, *pb.Appears)
				ch.Reason = pb.Appears.Project
				ch.Postponed = true
			}
			d.Gone = append(d.Gone, ch)
		case !pb.In && pa.In:
			ch.Reason = pb.Note
			if pa.Appears != nil {
				ch.Effects = append(ch.Effects, *pa.Appears)
				ch.Reason = pa.Appears.Project
			} else if pb.Gone != nil { // it is removed only later now (or never)
				ch.Effects = append(ch.Effects, *pb.Gone)
				ch.Reason = pb.Gone.Project
				ch.Postponed = true
			}
			d.New = append(d.New, ch)
		case pb.In && pa.In:
			var keys []string
			// only completed before the change: the change comes later now (or never)
			ch.Postponed = len(onlyIn(pa.Changes, pb.Changes)) == 0
			for _, ef := range append(onlyIn(pb.Changes, pa.Changes), onlyIn(pa.Changes, pb.Changes)...) {
				ch.Effects = append(ch.Effects, ef)
				if !contains(keys, ef.Project) {
					keys = append(keys, ef.Project)
				}
			}
			if len(ch.Effects) > 0 {
				ch.Reason = strings.Join(keys, lang.T(lng, "fmt.list.sep"))
				d.Changed = append(d.Changed, ch)
			}
		}
	}
	for _, l := range [][]ElemChange{d.Gone, d.New, d.Changed} {
		sort.Slice(l, func(i, j int) bool { return l[i].Key < l[j].Key })
	}
	if withGaps && b.gaps != nil && a.gaps != nil {
		g := diffGaps(*b.gaps, *a.gaps)
		addCauses(lng, &Comparison{Gone: d.Gone, Gaps: g, PicFrom: b.pic}, rels)
		d.Gaps = &g
	}
	return d
}

// onlyIn returns the effects of x that are not in y (same initiative and
// effect; a moved end that is completed in both is no change at this date).
func onlyIn(x, y []Effect) []Effect {
	var out []Effect
	for _, ef := range x {
		found := false
		for _, o := range y {
			if o.Project == ef.Project && o.Effect == ef.Effect {
				found = true
				break
			}
		}
		if !found {
			out = append(out, ef)
		}
	}
	return out
}

// conflictCauses names the reason of a new conflict at a field of the
// initiative key itself: the new manual value differs from the value of
// another source. Both values stay; the conflict is no error. addCauses names
// only relations lost with removed elements.
func conflictCauses(lng, key string, d *GapDiff) {
	for i := range d.New {
		g := &d.New[i]
		if g.Kind != model.GapConflict || g.Gap.Key != key || g.Gap.ref != "" || g.Cause != "" {
			continue
		}
		var srcs []lang.Arg
		for _, v := range append([]model.ValueView{*orEmpty(g.Gap.Winner)}, g.Gap.Others...) {
			if v.Source != "" && !model.IsManualSource(v.Source) {
				srcs = append(srcs, model.SourceArg(v.Source))
			}
		}
		if len(srcs) > 0 {
			g.Cause = lang.Tr(lng, "preview.cause.conflict", "sources", lang.JoinArg(srcs))
		}
	}
}

func orEmpty(v *model.ValueView) *model.ValueView {
	if v == nil {
		return &model.ValueView{}
	}
	return v
}
