package maintenance

import (
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Plan states: create, change and delete,
// without HTTP. A plan state holds only name, reference date and
// description; its content is the target state at that date. Right
// plan_edit (architect, administrator); every change and its audit
// entry are written in the same transaction.
// ---------------------------------------------------------------------------

// NotFoundError means the object of a request does not exist (any more);
// nothing was changed. HTTP 404.
type NotFoundError struct{ M lang.Msg }

// Error returns the message in the default language.
func (e *NotFoundError) Error() string { return e.M.In(lang.Default) }

// Message returns the message for display in any language.
func (e *NotFoundError) Message() lang.Msg { return e.M }

// PlanInput is a plan state as entered: for creating without ID, for
// changing with ID and all three fields (the whole plan state is replaced).
type PlanInput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Date        string `json:"date"` // YYYY-MM-DD
	Description string `json:"description"`
}

// PlanView is a plan state for the UI (/api/state): account names instead
// of account IDs, in the language of the request.
type PlanView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Date        string    `json:"date"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	CreatedBy   string    `json:"createdBy"`
	ChangedAt   time.Time `json:"changedAt"`
	ChangedBy   string    `json:"changedBy"`
}

// PlanViews returns all plan states for the UI, sorted by date and name
// (never nil). names maps account IDs to display names (accounts.UserNames).
func PlanViews(tx store.DataTx, names map[string]string) ([]PlanView, error) {
	ps, err := tx.PlanStates()
	if err != nil {
		return nil, err
	}
	out := make([]PlanView, 0, len(ps))
	for _, p := range ps {
		out = append(out, PlanView{ID: p.ID, Name: p.Name, Date: p.Date, Description: p.Description,
			CreatedAt: p.CreatedAt, CreatedBy: names[p.CreatedBy], ChangedAt: p.ChangedAt, ChangedBy: names[p.ChangedBy]})
	}
	return out, nil
}

// planAllowed checks the right plan_edit; an empty Actor.UserID is an
// internal call without a check (tests, program).
func planAllowed(tx store.DataTx, a accounts.Actor) error {
	if a.UserID == "" {
		return nil
	}
	u, err := tx.User(a.UserID)
	if err != nil {
		return err
	}
	if !accounts.Allowed(u, accounts.ActEditPlans, nil) {
		return forbid("err.plan.not_allowed")
	}
	return nil
}

// planByID returns the plan state with this ID or a *NotFoundError.
func planByID(tx store.DataTx, id string) (*model.PlanState, error) {
	ps, err := tx.PlanStates()
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, &NotFoundError{M: lang.NewMsg("err.plan.unknown")}
}

// planSummary is 'Plan state “End 2027”, reference date 31/12/2027' for the
// audit log.
func planSummary(p *model.PlanState) lang.Msg {
	return lang.NewMsg("audit.plan.summary", "name", lang.QuoteArg(p.Name), "date", lang.DateArg(p.Date))
}

// CreatePlan creates a plan state and returns it. Name required and unique
// ignoring case and white space, date a real day (model.CheckPlanState,
// store); rejections as *model.UserError with field.
func CreatePlan(tx store.DataTx, in PlanInput, a accounts.Actor) (*model.PlanState, error) {
	if err := planAllowed(tx, a); err != nil {
		return nil, err
	}
	p := &model.PlanState{ID: store.NewUUID(), Name: in.Name, Date: strings.TrimSpace(in.Date), Description: strings.TrimSpace(in.Description),
		CreatedAt: a.Now, CreatedBy: a.UserID, ChangedAt: a.Now, ChangedBy: a.UserID}
	if err := tx.PutPlanState(p); err != nil {
		return nil, err
	}
	return p, a.Log(tx, "plan_created", p.Name, planSummary(p))
}

// UpdatePlan replaces name, date and description of a plan state. The plan
// state may keep its own name (also in another spelling). Without a change
// nothing is written, not even to the audit log; otherwise the audit entry
// names every changed field old to new.
func UpdatePlan(tx store.DataTx, in PlanInput, a accounts.Actor) error {
	if err := planAllowed(tx, a); err != nil {
		return err
	}
	old, err := planByID(tx, in.ID)
	if err != nil {
		return err
	}
	p := *old
	p.Name, p.Date, p.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Date), strings.TrimSpace(in.Description)
	var parts []lang.Msg
	if p.Name != old.Name {
		parts = append(parts, lang.NewMsg("audit.plan.name", "old", lang.QuoteArg(old.Name), "new", lang.QuoteArg(p.Name)))
	}
	if p.Date != old.Date {
		parts = append(parts, lang.NewMsg("audit.plan.date", "old", lang.DateArg(old.Date), "new", lang.DateArg(p.Date)))
	}
	if p.Description != old.Description {
		parts = append(parts, lang.NewMsg("audit.plan.description", "old", lang.QuoteArg(old.Description), "new", lang.QuoteArg(p.Description)))
	}
	if len(parts) == 0 {
		return nil
	}
	p.ChangedAt, p.ChangedBy = a.Now, a.UserID
	if err := tx.PutPlanState(&p); err != nil {
		return err
	}
	return a.Log(tx, "plan_changed", p.Name, accounts.AuditDetails(parts))
}

// DeletePlan deletes a plan state for good (no undo); the audit entry keeps
// name and date. The question before deleting is asked by the UI.
func DeletePlan(tx store.DataTx, id string, a accounts.Actor) error {
	if err := planAllowed(tx, a); err != nil {
		return err
	}
	p, err := planByID(tx, id)
	if err != nil {
		return err
	}
	if err := tx.DeletePlanState(id); err != nil {
		return err
	}
	return a.Log(tx, "plan_deleted", p.Name, planSummary(p))
}
