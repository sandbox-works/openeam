package maintenance

import (
	"errors"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Dates of an initiative in one step, with undo. Start and end are manual
// values like any field (source "manual"); the roadmap changes both together
// in one transaction with one audit entry.
// ---------------------------------------------------------------------------

// dateAttrs are the two date fields in the order start, end.
var dateAttrs = []string{model.AttrStartDate, model.AttrEndDate}

// DateBefore is the manual value of a date field before a change: Manual
// says whether there was one, V is its value.
type DateBefore struct {
	Manual bool   `json:"manual"`
	V      string `json:"v,omitempty"`
}

// ValueStamp is one stored value of a field (source, value, time), without
// the account. UndoDates and a save after a preview (Expect) compare them
// with the current state.
type ValueStamp struct {
	Source string    `json:"source"`
	V      string    `json:"v"`
	At     time.Time `json:"at"`
}

// DatesUndo is what the UI sends back to take a change of dates back once.
// Before holds the manual values before the change, After all stored values
// of both fields after it.
type DatesUndo struct {
	Key    string                  `json:"key"`
	Before map[string]DateBefore   `json:"before"`
	After  map[string][]ValueStamp `json:"after"`
}

// DatesResult is the answer to SetDates. Undo is nil if nothing changed.
// NotInEffect names the fields whose manual value does not apply because a
// source with higher priority takes precedence; Message says so.
type DatesResult struct {
	Undo        *DatesUndo `json:"undo"`
	NotInEffect []string   `json:"notInEffect"`
	Message     *lang.Msg  `json:"-"`
}

// Expect holds, per field, the stored values seen in a preview. A save with
// Expect changes nothing and returns a *StaleError if a field no longer holds
// exactly these values (the same comparison as in UndoDates). Only the fields
// named are checked.
type Expect map[string][]ValueStamp

// StaleError means the values changed in the meantime (for example by an
// import); nothing was changed. HTTP 409. Without Preview it is about the
// change that should be taken back (UndoDates); with Preview about the
// values seen in a preview, Field names the field for a single field.
type StaleError struct {
	Key     string
	Preview bool
	Field   string
}

// Error returns the message in German.
func (e *StaleError) Error() string { return e.Message().In(lang.Default) }

// Message returns the message for display in any language.
func (e *StaleError) Message() lang.Msg {
	switch {
	case e.Preview && e.Field != "":
		return lang.NewMsg("err.preview.stale_field", "key", e.Key, "field", model.AttrArg(e.Field))
	case e.Preview:
		return lang.NewMsg("err.preview.stale_dates", "key", e.Key)
	}
	return lang.NewMsg("err.dates.undo_stale", "key", e.Key)
}

// checkExpect compares the fields named in want with e (see Expect).
func checkExpect(e *model.Element, want Expect, field string) error {
	for attr, w := range want {
		if !sameStamps(stamps(e.Attrs[attr]), w) {
			return &StaleError{Key: e.Key, Preview: true, Field: field}
		}
	}
	return nil
}

// expectOf returns the stored values of the fields attrs, for Expect.
func expectOf(e *model.Element, attrs ...string) Expect {
	out := Expect{}
	for _, a := range attrs {
		out[a] = stamps(e.Attrs[a])
	}
	return out
}

func stamps(vals []model.Value) []ValueStamp {
	out := make([]ValueStamp, 0, len(vals))
	for _, v := range vals {
		out = append(out, ValueStamp{Source: v.Source, V: v.V, At: v.At})
	}
	return out
}

func sameStamps(a, b []ValueStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		found := false
		for _, y := range b {
			if x.Source == y.Source && x.V == y.V && x.At.Equal(y.At) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// loadDated loads an element that has both date fields and checks the right
// to edit it.
func loadDated(tx store.DataTx, key string, a accounts.Actor) (*model.Element, *model.TypeDef, error) {
	e, td, err := loadElement(tx, key)
	if err != nil {
		return nil, nil, err
	}
	for _, attr := range dateAttrs {
		if td.Attr(attr) == nil {
			return nil, nil, model.Reject(attr, "err.field.not_at_type", "field", model.AttrArg(attr), "type", model.TypeArg(td.ID))
		}
	}
	if err := editAllowed(tx, a, key); err != nil {
		return nil, nil, err
	}
	return e, td, nil
}

// SetDates sets start and end of an element as manual values in one step.
// Values are checked as on import; an empty value behaves as in SetAttr. Start
// after end is rejected at the field that changed, the end first. With expect
// (after a preview) it first checks that the dates are still those of the
// preview.
func SetDates(tx store.DataTx, key, start, end string, expect Expect, a accounts.Actor) (DatesResult, error) {
	res := DatesResult{NotInEffect: []string{}}
	e, td, err := loadDated(tx, key, a)
	if err != nil {
		return res, err
	}
	if err := checkExpect(e, expect, ""); err != nil {
		return res, err
	}
	if err := ensureManualSource(tx); err != nil {
		return res, err
	}
	prio, err := tx.Sources()
	if err != nil {
		return res, err
	}
	undo := &DatesUndo{Key: key, Before: map[string]DateBefore{}, After: map[string][]ValueStamp{}}
	before := map[string]string{}
	changed := map[string]bool{}
	for i, attr := range dateAttrs {
		raw := []string{start, end}[i]
		for _, v := range e.Attrs[attr] {
			if v.Source == model.ManualSource {
				undo.Before[attr] = DateBefore{Manual: true, V: v.V}
			}
		}
		before[attr] = model.ResolvedV(prio, e.Attrs, attr)
		if model.Trim(raw) == "" {
			if HasOtherSource(e.Attrs[attr], model.ManualSource) {
				changed[attr] = importer.SetValue(e.Attrs, attr, model.ManualSource, "", a.UserID, "", a.Now)
			} else {
				changed[attr] = RemoveValue(e.Attrs, attr, model.ManualSource)
			}
			continue
		}
		v, err := importer.NormValue(td.Attr(attr), raw)
		if err != nil {
			return res, model.RejectErr(attr, err)
		}
		changed[attr] = importer.SetValue(e.Attrs, attr, model.ManualSource, v, a.UserID, "", a.Now)
	}
	if !changed[model.AttrStartDate] && !changed[model.AttrEndDate] {
		return res, nil
	}
	field := model.AttrStartDate
	if changed[model.AttrEndDate] {
		field = model.AttrEndDate
	}
	if err := putElement(tx, e, field); err != nil {
		return res, err
	}
	for _, attr := range dateAttrs {
		undo.After[attr] = stamps(e.Attrs[attr])
	}
	res.Undo = undo
	prio, err = tx.Sources() // "manual" may be new
	if err != nil {
		return res, err
	}
	var over string
	hand := map[string]string{}
	for _, attr := range dateAttrs {
		win, _, _ := model.Resolve(prio, e.Attrs[attr])
		stored := false
		for _, v := range e.Attrs[attr] {
			if v.Source == model.ManualSource {
				hand[attr], stored = v.V, true
			}
		}
		if stored && !model.IsManualSource(win.Source) {
			res.NotInEffect = append(res.NotInEffect, attr)
			over = win.Source
		}
	}
	after := func(attr string) lang.Arg {
		return lang.QuoteArg(model.ValueArg(attr, model.ResolvedV(prio, e.Attrs, attr)))
	}
	msg := lang.NewMsg("audit.dates_changed",
		"start_before", lang.QuoteArg(model.ValueArg(model.AttrStartDate, before[model.AttrStartDate])), "start_after", after(model.AttrStartDate),
		"end_before", lang.QuoteArg(model.ValueArg(model.AttrEndDate, before[model.AttrEndDate])), "end_after", after(model.AttrEndDate))
	if over != "" {
		msg = lang.NewMsg("audit.dates_hand_overruled", "start", lang.QuoteArg(model.ValueArg(model.AttrStartDate, hand[model.AttrStartDate])),
			"end", lang.QuoteArg(model.ValueArg(model.AttrEndDate, hand[model.AttrEndDate])), "source", model.SourceArg(over))
		res.Message = &msg
	}
	return res, a.Log(tx, "dates_changed", key, msg)
}

// UndoDates takes a change of SetDates back: the manual values of both fields
// are restored as they were before. It does so only if both fields still hold
// exactly the values after the change (source, value, time); otherwise, for
// example after an import in between, it changes nothing and returns a
// *StaleError.
func UndoDates(tx store.DataTx, u DatesUndo, a accounts.Actor) error {
	e, _, err := loadDated(tx, u.Key, a)
	if err != nil {
		return err
	}
	for _, attr := range dateAttrs {
		if !sameStamps(stamps(e.Attrs[attr]), u.After[attr]) {
			return &StaleError{Key: u.Key}
		}
	}
	changed := false
	for _, attr := range dateAttrs {
		if b := u.Before[attr]; b.Manual {
			changed = importer.SetValue(e.Attrs, attr, model.ManualSource, b.V, a.UserID, "", a.Now) || changed
		} else {
			changed = RemoveValue(e.Attrs, attr, model.ManualSource) || changed
		}
	}
	if !changed {
		return nil
	}
	if err := putElement(tx, e, model.AttrEndDate); err != nil {
		return err
	}
	prio, err := tx.Sources()
	if err != nil {
		return err
	}
	now := func(attr string) lang.Arg {
		return lang.QuoteArg(model.ValueArg(attr, model.ResolvedV(prio, e.Attrs, attr)))
	}
	return a.Log(tx, "dates_undone", u.Key, lang.NewMsg("audit.dates_undone", "start", now(model.AttrStartDate), "end", now(model.AttrEndDate)))
}

// IsStale reports whether err is a *StaleError.
func IsStale(err error) bool {
	var se *StaleError
	return errors.As(err, &se)
}
