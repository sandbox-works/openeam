package analysis

import (
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Plan comparison
// 15.11.2026: what changes between the target state at the date
// From and the target state at the date To. The usual question is 'today
// against the reference date' (From = today), the same rule as 'new at the
// reference date'; any two dates are allowed (later for plan states,
// and the preview of consequences), also To before From.
//
//   - Only elements and gaps; no relations and no attributes.
//   - Removed: in the picture at From, not at To. New: the other way round.
//   - Changed: in both pictures, and an initiative with effect 'changes'
//     takes effect between the two dates (end after the earlier, on or
//     before the later date). The lifecycle 'Planned' to 'Active' in the
//     target state is not a change, it is only shown.
//   - Gaps: all nine kinds in the target state at both dates (GapsIn),
//     with the lead time counted from each date; closed, new and with a
//     different severity.
//
// Two pictures, two gap analyses on them; no picture is calculated twice.
// ---------------------------------------------------------------------------

// ElemChange is an element that is removed, new or changed between the two dates.
type ElemChange struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type"`
	// Effects are the initiatives behind the change: for removed and new the
	// one that removes or brings the element, for changed every 'changes'
	// in between; empty if only an own date ('Valid from', 'Valid until') is
	// the reason.
	Effects []Effect `json:"effects"`
	// Reason is the short form for display: 'from 01.01.2027', the key of
	// the initiative, or the note of the picture in which it is missing.
	Reason string `json:"reason"`
	// Postponed is set only in the preview of consequences: the element is
	// removed, new or changed in the period only because the effect of the
	// initiative comes later now (or never), such as an element with 'new'
	// that is not there yet.
	Postponed bool `json:"postponed,omitempty"`
}

// GapChange is a gap that is closed, new or has a different severity.
type GapChange struct {
	Kind string `json:"kind"` // gap kind, e.g. model.GapSupport
	No   int    `json:"no"`   // number of the kind (1 to 9)
	Gap  Gap    `json:"gap"`  // the entry at To; for closed gaps the entry at From
	// Before is the severity at From, only for a different severity.
	Before string `json:"before,omitempty"`
	// Cause is set for a new gap that arises only because a relation is
	// lost with an element that is removed (kinds no_relation,
	// capability_unsupported, application_without_capability), such as
	// "Relationship ‘processes’ is removed with V-001 (ProFab ERP)".
	Cause string `json:"cause,omitempty"`
}

// GapDiff are the differences between the gap analyses at the two dates.
type GapDiff struct {
	Closed    []GapChange `json:"closed"`  // at From, not at To
	New       []GapChange `json:"new"`     // at To, not at From
	Changed   []GapChange `json:"changed"` // at both, with a different severity
	TotalFrom int         `json:"totalFrom"`
	TotalTo   int         `json:"totalTo"`
}

// Comparison is the result of the plan comparison between the target state
// at From and the target state at To.
type Comparison struct {
	From    string       `json:"from"`
	To      string       `json:"to"`
	Lead    int          `json:"lead"`
	InFrom  int          `json:"inFrom"` // elements in the picture at From
	InTo    int          `json:"inTo"`   // elements in the picture at To
	Gone    []ElemChange `json:"gone"`
	New     []ElemChange `json:"new"`
	Changed []ElemChange `json:"changed"`
	Gaps    GapDiff      `json:"gaps"`
	// PicFrom and PicTo are the two pictures, for callers that show one of
	// them (the map in the difference view); not part of the answer.
	PicFrom *Picture `json:"-"`
	PicTo   *Picture `json:"-"`
}

// Compare compares the target state at from with the target state at to
// (YYYY-MM-DD). today is the current day (as in BuildPicture, for 'new at
// the reference date' within each picture), lead the lead time in months for
// the end of support. Texts in language lng.
func Compare(tx store.DataTx, prio map[string]int, lng, from, to, today string, lead int) (*Comparison, error) {
	picFrom, err := BuildPicture(tx, prio, lng, model.ModeTarget, from, today)
	if err != nil {
		return nil, err
	}
	picTo, err := BuildPicture(tx, prio, lng, model.ModeTarget, to, today)
	if err != nil {
		return nil, err
	}
	gapsFrom, err := GapsIn(tx, prio, lng, picFrom, lead)
	if err != nil {
		return nil, err
	}
	gapsTo, err := GapsIn(tx, prio, lng, picTo, lead)
	if err != nil {
		return nil, err
	}
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	c := &Comparison{From: from, To: to, Lead: lead, Gone: []ElemChange{}, New: []ElemChange{}, Changed: []ElemChange{},
		PicFrom: picFrom, PicTo: picTo}
	lo, hi := from, to // the earlier and the later date
	if to < from {
		lo, hi = to, from
	}
	for _, e := range els {
		name := model.ResolvedV(prio, e.Attrs, model.AttrName)
		if name == "" {
			name = e.Key
		}
		pf, pt := picFrom.Elements[e.Key], picTo.Elements[e.Key]
		if pf.In {
			c.InFrom++
		}
		if pt.In {
			c.InTo++
		}
		ch := ElemChange{Key: e.Key, Name: name, Type: e.Type, Effects: []Effect{}}
		switch {
		case pf.In && !pt.In:
			ch.Reason = pt.Note
			if pt.Gone != nil {
				ch.Effects = append(ch.Effects, *pt.Gone)
			} else if pt.Appears != nil && pt.Appears.End > to { // To before From: not there yet
				ch.Effects = append(ch.Effects, *pt.Appears)
			}
			c.Gone = append(c.Gone, ch)
		case !pf.In && pt.In:
			ch.Reason = pf.Note
			own := model.ResolvedV(prio, e.Attrs, model.AttrValidFrom)
			switch {
			case own != "" && own > from && own <= to:
				ch.Reason = lang.Tr(lng, "picture.new.from", "date", lang.DateArg(own))
			case pt.Appears != nil && pt.Appears.End > from && pt.Appears.End <= to:
				ch.Effects = append(ch.Effects, *pt.Appears)
				ch.Reason = pt.Appears.Project
			case pf.Gone != nil: // To before From: not removed yet
				ch.Effects = append(ch.Effects, *pf.Gone)
			}
			c.New = append(c.New, ch)
		case pf.In && pt.In:
			later := pt
			if to < from {
				later = pf
			}
			var keys []string
			for _, ef := range later.Changes {
				if ef.End > lo && ef.End <= hi {
					ch.Effects = append(ch.Effects, ef)
					keys = append(keys, ef.Project)
				}
			}
			if len(ch.Effects) > 0 {
				ch.Reason = strings.Join(keys, lang.T(lng, "fmt.list.sep"))
				c.Changed = append(c.Changed, ch)
			}
		}
	}
	for _, l := range [][]ElemChange{c.Gone, c.New, c.Changed} {
		sort.Slice(l, func(i, j int) bool { return l[i].Key < l[j].Key })
	}
	c.Gaps = diffGaps(gapsFrom, gapsTo)
	addCauses(lng, c, rels)
	return c, nil
}

// causeRelation reports whether relation r, lost for element key, can be
// the reason for a new gap of this kind (the same relations the gap
// analysis looks at).
func causeRelation(kind, key string, r *model.Relation) bool {
	switch kind {
	case model.GapNoRelation:
		return true
	case model.GapCapability:
		return r.Type == model.RelSupports && r.To == key
	case model.GapApplication:
		return r.Type == model.RelSupports && r.From == key
	}
	return false
}

// addCauses names, for new gaps, the relations lost with removed elements:
// both ends in the picture at From, one of them removed by To.
func addCauses(lng string, c *Comparison, rels []*model.Relation) {
	gone := map[string]*ElemChange{}
	for i := range c.Gone {
		gone[c.Gone[i].Key] = &c.Gone[i]
	}
	for i := range c.Gaps.New {
		g := &c.Gaps.New[i]
		var texts []string
		for _, r := range rels {
			if r.From != g.Gap.Key && r.To != g.Gap.Key || !causeRelation(g.Kind, g.Gap.Key, r) {
				continue
			}
			other := r.To
			if other == g.Gap.Key {
				other = r.From
			}
			o := gone[other]
			if o == nil || !c.PicFrom.In(g.Gap.Key) && !c.PicFrom.In(other) {
				continue
			}
			var text string
			if len(o.Effects) > 0 {
				text = lang.Tr(lng, "compare.cause.initiative", "relation", model.RelArg(r.Type), "initiative", o.Effects[0].Project, "name", o.Name)
			} else {
				text = lang.Tr(lng, "compare.cause.date", "relation", model.RelArg(r.Type), "name", o.Name, "reason", o.Reason)
			}
			if !contains(texts, text) {
				texts = append(texts, text)
			}
		}
		sort.Strings(texts)
		if len(texts) > 0 {
			g.Cause = lang.ListArg(texts).In(lng)
		}
	}
}

// gapID identifies an entry of the gap analysis across two pictures.
func gapID(kind string, g Gap) string {
	return kind + "\x00" + g.Key + "\x00" + g.Attr + "\x00" + g.ref
}

// diffGaps compares two gap reports; the lists keep the order of the reports
// (kind, severity, name).
func diffGaps(from, to GapReport) GapDiff {
	d := GapDiff{Closed: []GapChange{}, New: []GapChange{}, Changed: []GapChange{}, TotalFrom: from.Total, TotalTo: to.Total}
	index := func(rep GapReport) map[string]Gap {
		m := map[string]Gap{}
		for _, k := range rep.Kinds {
			for _, g := range k.Items {
				m[gapID(k.ID, g)] = g
			}
		}
		return m
	}
	before, after := index(from), index(to)
	for _, k := range from.Kinds {
		for _, g := range k.Items {
			if _, ok := after[gapID(k.ID, g)]; !ok {
				d.Closed = append(d.Closed, GapChange{Kind: k.ID, No: k.No, Gap: g})
			}
		}
	}
	for _, k := range to.Kinds {
		for _, g := range k.Items {
			b, ok := before[gapID(k.ID, g)]
			switch {
			case !ok:
				d.New = append(d.New, GapChange{Kind: k.ID, No: k.No, Gap: g})
			case b.Severity != g.Severity:
				d.Changed = append(d.Changed, GapChange{Kind: k.ID, No: k.No, Gap: g, Before: b.Severity})
			}
		}
	}
	return d
}
