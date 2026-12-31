package accounts

import (
	"strconv"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Who changed what, and the audit log
//
// Every writing action gets an Actor: who (account ID), from where
// (address) and when. The account is stored with the written value (Value.By)
// and in the import log (ImportLog.User); the action itself as an entry in
// the audit log. Secrets (passwords, start passwords, setup code,
// session keys) never go into a detail; TestNoSecrets checks this.
// ---------------------------------------------------------------------------

// Actor is who writes, from which address, at which time.
type Actor struct {
	UserID string
	Remote string
	Now    time.Time
}

// Log writes an audit log entry for this person. The summary text is a
// message; its German text and the message itself are stored, and it is shown
// in the language of the reading person.
func (a Actor) Log(tx store.AuditTx, action, object string, detail lang.Msg) error {
	return tx.AddAudit(AuditEntry(a.Now, a.UserID, action, object, detail, a.Remote))
}

// AuditEntry returns an audit log entry with the summary text as a message
// (without a key: no summary text).
func AuditEntry(now time.Time, user, action, object string, detail lang.Msg, remote string) model.AuditEntry {
	e := model.AuditEntry{Time: now, UserID: user, Action: action, Object: object, Remote: remote}
	if detail.Key != "" {
		e.Detail, e.Msg = detail.In(lang.Default), &detail
	}
	return e
}

// AuditDetails joins several parts of a summary text with commas.
func AuditDetails(parts []lang.Msg) lang.Msg {
	return lang.NewMsg("audit.details", "items", lang.JoinArg(lang.MsgArgs(parts)))
}

// AuditActions lists all kinds of entries in the order of the selection
// list; names in the language file (audit.label.<kind>).
// TestEveryAuditActionHasAName checks that every kind written in the code
// is listed here.
var AuditActions = []string{
	"login",
	"login_failed",
	"confirm_failed",
	"logout",
	"password_changed",
	"setup",
	"account_created",
	"account_changed",
	"emergency_password",
	"emergency_unlock",
	"service_account_created",
	"service_account_changed",
	"token_created",
	"token_changed",
	"token_revoked",
	"token_expiring",
	"token_rejected",
	"token_failures",
	"tenant_created",
	"membership_added",
	"membership_changed",
	"tenant_chosen",
	"tenant_renamed",
	"tenant_member",
	"tenant_reset",
	"tenant_archived",
	"tenant_reactivated",
	"tenant_deleted",
	"template_created",
	"template_deleted",
	"start_password_reset",
	"field_changed",
	"field_discarded",
	"dates_changed",
	"dates_undone",
	"element_created",
	"element_deleted",
	"relation_created",
	"relation_deleted",
	"maintainers_changed",
	"plan_created",
	"plan_changed",
	"plan_deleted",
	"priority_changed",
	"import",
	"api_delivery",
	"api_withdrawal",
	"backup",
	"restore",
	"export",
	"reset_all",
}

// SystemAuditActions lists the kinds of entries the system log of the
// multi-tenant mode holds (central file: sign-ins, accounts, keys, tenants,
// members, and the steps of the administration on tenants that also stand
// in the log of the tenant), in the order of AuditActions; the filter of
// the page of the system log offers only these.
var SystemAuditActions = []string{
	"login", "login_failed", "confirm_failed", "logout", "password_changed", "setup",
	"account_created", "account_changed", "emergency_password", "emergency_unlock",
	"service_account_created", "service_account_changed",
	"token_created", "token_changed", "token_revoked", "token_expiring", "token_rejected", "token_failures",
	"tenant_created", "membership_added", "membership_changed", "tenant_chosen", "tenant_renamed", "tenant_reset",
	"tenant_archived", "tenant_reactivated", "tenant_deleted",
	"template_created", "template_deleted", "backup", "restore", "export",
}

// AuditLabel returns the name of a kind in the language lng.
func AuditLabel(lng, action string) string {
	if !lang.HasText("audit.label." + action) {
		return action
	}
	return lang.T(lng, "audit.label."+action)
}

// quoted returns a value for an object in the audit log, shortened to 80 characters.
func quoted(v string) string { return lang.QuoteArg(v).In(lang.Default) }

// ShownValue returns the resolved value of a field according to the conflict
// rule ("" if none).
func ShownValue(tx store.DataTx, vals []model.Value) (string, error) {
	prio, err := tx.Sources()
	if err != nil {
		return "", err
	}
	w, _, _ := model.Resolve(prio, vals)
	return w.V, nil
}

// ElementLabel returns "„ProFab ERP“ (Anwendungssysteme)" for summary texts.
func ElementLabel(tx store.DataTx, e *model.Element) lang.Msg {
	name, _ := ShownValue(tx, e.Attrs[model.AttrName])
	return lang.NewMsg("audit.element", "name", lang.QuoteArg(name), "type", model.TypeArg(e.Type))
}

// ImportObject returns file and sheet of an import.
func ImportObject(file, sheet string) string {
	if sheet == "" {
		return file
	}
	return file + " / " + sheet
}

// RelationObject returns the audit log object for a relation from one key to another.
func RelationObject(from, to string) string { return from + " → " + to }

// SourcePrio returns the current priority of a source and whether it exists.
func SourcePrio(tx store.DataTx, source string) (int, bool, error) {
	ps, err := tx.Sources()
	if err != nil {
		return 0, false, err
	}
	p, ok := ps[model.Trim(source)]
	return p, ok, nil
}

// ---------------------------------------------------------------------------
// Account names for display
// ---------------------------------------------------------------------------

// UserNames maps account ID -> display name (or else username), also for
// locked accounts, so that origin and audit log still name the person.
func UserNames(tx store.AccountReader, lng string) (map[string]string, error) {
	us, err := tx.Users()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(us))
	for _, u := range us {
		out[u.ID] = DisplayName(lng, u)
	}
	return out, nil
}

// DisplayName returns the display name of an account, with a suffix for service accounts.
func DisplayName(lng string, u *model.User) string { return AccountArg(u).In(lng) }

// AccountArg returns the display name as a message value.
func AccountArg(u *model.User) lang.Arg {
	name := u.Username
	if model.Trim(u.DisplayName) != "" {
		name = u.DisplayName
	}
	if u.Kind == model.KindService {
		return lang.ArgOf(lang.NewMsg("account.service_name", "name", name))
	}
	return lang.Arg{V: name}
}

// ---------------------------------------------------------------------------
// Audit log page: GET /api/audit (administrator only)
// ---------------------------------------------------------------------------

const (
	AuditPageSize    = 50
	auditMaxPageSize = 200
)

// AuditEntryView is an audit log entry with the names for display.
type AuditEntryView struct {
	model.AuditEntry
	User        string `json:"user"` // display name, empty if no account
	Username    string `json:"username"`
	ActionLabel string `json:"actionLabel"`
}

// AuditPage is one page of the audit log with the choices for the filters.
type AuditPage struct {
	Entries  []AuditEntryView `json:"entries"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	Pages    int              `json:"pages"`
	PageSize int              `json:"pageSize"`
	// for the selection lists of the filters
	Users   []AuditUser       `json:"users"`
	Actions []AuditActionView `json:"actions"`
}

// AuditUser is an account in the user filter of the audit log.
type AuditUser struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Active   bool   `json:"active"`
}

// AuditActionView is a kind of entry with its display name.
type AuditActionView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ParseAuditFilter reads filter and page from the request: from and to as
// days YYYY-MM-DD (both inclusive, local time of the server), user
// (account ID or "-" for without account), action, page (from 1), size.
func ParseAuditFilter(q map[string][]string) (store.AuditFilter, int, error) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return model.Trim(v[0])
		}
		return ""
	}
	var f store.AuditFilter
	day := func(k string) (time.Time, error) {
		s := get(k)
		if s == "" {
			return time.Time{}, nil
		}
		t, err := time.ParseInLocation("2006-01-02", s, time.Local)
		if err != nil {
			return t, model.Reject(k, "err.audit.date_invalid")
		}
		return t, nil
	}
	var err error
	if f.From, err = day("from"); err != nil {
		return f, 0, err
	}
	if f.To, err = day("to"); err != nil {
		return f, 0, err
	}
	if !f.To.IsZero() {
		f.To = f.To.AddDate(0, 0, 1) // up to and including this day
	}
	if !f.From.IsZero() && !f.To.IsZero() && !f.From.Before(f.To) {
		return f, 0, model.Reject("to", "err.audit.range_reversed")
	}
	f.UserID, f.Action = get("user"), get("action")
	page, size := 1, AuditPageSize
	if s := get("page"); s != "" {
		if page, err = strconv.Atoi(s); err != nil || page < 1 {
			return f, 0, model.Reject("page", "err.audit.page_invalid")
		}
	}
	if s := get("size"); s != "" {
		if size, err = strconv.Atoi(s); err != nil || size < 1 || size > auditMaxPageSize {
			return f, 0, model.Reject("size", "err.audit.size_invalid")
		}
	}
	f.Offset, f.Limit = (page-1)*size, size
	return f, page, nil
}
