package model

import (
	"strings"
	"time"

	"github.com/sandbox-works/openeam/lang"
)

// PlanState is a named transition (plan state): name, reference date and
// description. It stores only the date, never a copy of the landscape or a
// list of initiatives; its content is the target state at Date (BuildPicture)
// and changes with the initiatives. No status, no source, no tenant; not
// importable and not deliverable.
type PlanState struct {
	ID          string    `json:"id"`          // UUID, created by the program
	Name        string    `json:"name"`        // unique ignoring case (PlanNameKey)
	Date        string    `json:"date"`        // reference date YYYY-MM-DD, also in the past
	Description string    `json:"description"` // free text, may be empty
	CreatedAt   time.Time `json:"createdAt"`
	CreatedBy   string    `json:"createdBy,omitempty"` // account ID, empty for internal calls
	ChangedAt   time.Time `json:"changedAt"`
	ChangedBy   string    `json:"changedBy,omitempty"` // account ID of the last change
}

// Fields of a plan state in rejections (UserError.Field).
const (
	PlanFieldName = "name"
	PlanFieldDate = "date"
)

// PlanNameKey is the folded name that must be unique among plan states:
// lower case (also umlauts) and inner white space collapsed, so 'Ende 2027'
// and ' ende  2027' are the same name.
func PlanNameKey(name string) string { return lang.Fold(name) }

// CheckPlanState checks a plan state before it is stored, the same for both
// stores: name not empty, date a real day YYYY-MM-DD, ID set. The name is
// stored trimmed. Uniqueness of the name needs the other plan states and is
// checked by the store (PlanNameTaken).
func CheckPlanState(p *PlanState) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.ID == "" {
		return lang.NewError("err.plan.id_missing")
	}
	if p.Name == "" {
		return Reject(PlanFieldName, "err.plan.name_empty")
	}
	if d, err := time.Parse("2006-01-02", p.Date); err != nil || d.Format("2006-01-02") != p.Date {
		return Reject(PlanFieldDate, "err.plan.date_invalid", "date", p.Date)
	}
	return nil
}

// PlanNameTaken is the rejection for a name another plan state already has
// (ignoring case).
func PlanNameTaken(name string) error {
	return Reject(PlanFieldName, "err.plan.name_taken", "name", lang.QuoteArg(name))
}
