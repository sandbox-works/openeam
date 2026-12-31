package model

import "github.com/sandbox-works/openeam/lang"

// ---------------------------------------------------------------------------
// Start not after end
//
// An element whose resolved start lies after its resolved end is rejected.
// The check is in PutElement of both stores and so applies on every way:
// manual maintenance, roadmap, import and /api/v1. It applies only when the
// resolved start or end changes; old data with start after end stays until
// one of the two dates is changed.
// ---------------------------------------------------------------------------

// DatesError means the resolved start of the element would lie after its
// resolved end.
type DatesError struct {
	Key, Start, End string
}

// Error returns the message in German.
func (e *DatesError) Error() string { return e.Message().In(lang.Default) }

// Message returns the message for display in any language.
func (e *DatesError) Message() lang.Msg {
	return lang.NewMsg("err.dates.start_after_end", "key", e.Key, "start", lang.DateArg(e.Start), "end", lang.DateArg(e.End))
}

// HasBothDates reports whether e carries values for start and end at all;
// only then can CheckDates fail. Stores use it to skip loading the old state.
func HasBothDates(e *Element) bool {
	return len(e.Attrs[AttrStartDate]) > 0 && len(e.Attrs[AttrEndDate]) > 0
}

// DatesSwapped reports whether the resolved start of e lies after its
// resolved end (old data, or a changed priority; CheckDates does not look at
// priorities). The roadmap shows such an initiative with a note.
func DatesSwapped(prio map[string]int, e *Element) bool {
	if !HasBothDates(e) {
		return false
	}
	start, end := ResolvedV(prio, e.Attrs, AttrStartDate), ResolvedV(prio, e.Attrs, AttrEndDate)
	return start != "" && end != "" && start > end
}

// CheckDates checks an element before it is stored. old is the stored
// state (nil for a new element), prio the priorities of the sources. It
// returns a *DatesError if the resolved start lies after the resolved end and
// one of the two differs from the stored state.
func CheckDates(prio map[string]int, old, e *Element) error {
	if !DatesSwapped(prio, e) {
		return nil
	}
	start, end := ResolvedV(prio, e.Attrs, AttrStartDate), ResolvedV(prio, e.Attrs, AttrEndDate)
	if old != nil && ResolvedV(prio, old.Attrs, AttrStartDate) == start && ResolvedV(prio, old.Attrs, AttrEndDate) == end {
		return nil
	}
	return &DatesError{Key: e.Key, Start: start, End: end}
}

// ManualOverruled reports whether a new manual value for a field with the
// values vals would not apply under the conflict rule, because a source with a
// higher priority than "manual" delivers a value. It returns that source and
// its priority (the strongest, if several). A manual value of equal priority
// would win as the younger delivery.
func ManualOverruled(prio map[string]int, vals []Value) (source string, priority int, overruled bool) {
	mine, ok := prio[ManualSource]
	if !ok {
		mine = ManualPriority
	}
	for _, v := range vals {
		if IsManualSource(v.Source) {
			continue
		}
		if p := prio[v.Source]; p > mine && (!overruled || p > priority || (p == priority && v.Source < source)) {
			source, priority, overruled = v.Source, p, true
		}
	}
	return source, priority, overruled
}
