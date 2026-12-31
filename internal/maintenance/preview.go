package maintenance

import (
	"context"
	"slices"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// ---------------------------------------------------------------------------
// Preview of consequences before a change of start, end or status of an
// initiative is saved. The change runs
// with the same function as the save (same checks: rights, values, start
// not after end), in a transaction that the caller rolls back
// (Repository.Preview); nothing is kept, also no audit entry. Only who may
// save the change gets a preview.
// ---------------------------------------------------------------------------

// PreviewFields are the fields of an initiative with a preview.
var PreviewFields = []string{model.AttrStartDate, model.AttrEndDate, model.AttrStatus}

// PreviewContext is what a preview needs besides the change: the request
// (it ends when the request is cancelled), language, today and lead time
// in months, and the options of the calculation.
type PreviewContext struct {
	Ctx   context.Context
	Lng   string
	Today string
	Lead  int
	Opt   analysis.PreviewOptions
}

// PreviewAnswer is the preview: the consequences and the stored values
// of the changed fields before the change; the UI sends Expect back with
// the save (409 if they changed in the meantime). Unchanged says that the
// change would change nothing.
type PreviewAnswer struct {
	*analysis.Consequences
	Expect    Expect `json:"expect"`
	Unchanged bool   `json:"unchanged"`
}

// previewInitiative loads the initiative key for a preview: it must exist,
// be an initiative and be editable by a.
func previewInitiative(tx store.DataTx, key string, a accounts.Actor) (*model.Element, error) {
	e, td, err := loadElement(tx, key)
	if err != nil {
		return nil, err
	}
	if td.ID != model.TypeInitiative {
		return nil, model.Reject("key", "err.preview.not_initiative", "type", model.TypeArg(td.ID))
	}
	if err := editAllowed(tx, a, key); err != nil {
		return nil, err
	}
	return e, nil
}

// PreviewDates calculates the consequences of SetDates for initiative key
// without keeping the change; tx must be a Preview transaction.
func PreviewDates(tx store.DataTx, key, start, end string, a accounts.Actor, pc PreviewContext) (*PreviewAnswer, error) {
	e, err := previewInitiative(tx, key, a)
	if err != nil {
		return nil, err
	}
	expect := expectOf(e, dateAttrs...)
	return preview(tx, key, expect, pc, func() (bool, error) {
		res, err := SetDates(tx, key, start, end, nil, a)
		return res.Undo != nil, err
	})
}

// PreviewAttr calculates the consequences of SetAttr for start, end or
// status of initiative key without keeping the change; tx must be a
// Preview transaction.
func PreviewAttr(tx store.DataTx, key, attr, raw string, a accounts.Actor, pc PreviewContext) (*PreviewAnswer, error) {
	if !slices.Contains(PreviewFields, attr) {
		return nil, model.Reject(attr, "err.preview.field", "field", model.AttrArg(attr))
	}
	e, err := previewInitiative(tx, key, a)
	if err != nil {
		return nil, err
	}
	expect := expectOf(e, attr)
	return preview(tx, key, expect, pc, func() (bool, error) {
		if err := SetAttr(tx, key, attr, raw, a); err != nil {
			return false, err
		}
		now, err := tx.Element(key)
		if err != nil {
			return false, err
		}
		return !sameStamps(stamps(now.Attrs[attr]), expect[attr]), nil
	})
}

// preview freezes the data, runs change and calculates the consequences.
func preview(tx store.DataTx, key string, expect Expect, pc PreviewContext, change func() (bool, error)) (*PreviewAnswer, error) {
	before, err := analysis.Freeze(tx)
	if err != nil {
		return nil, err
	}
	changed, err := change()
	if err != nil {
		return nil, err
	}
	c, err := analysis.Preview(pc.Ctx, before, tx, key, pc.Lng, pc.Today, pc.Lead, pc.Opt)
	if err != nil {
		return nil, err
	}
	return &PreviewAnswer{Consequences: c, Expect: expect, Unchanged: !changed}, nil
}
