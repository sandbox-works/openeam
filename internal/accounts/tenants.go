package accounts

// Tenants and memberships without HTTP (multi-tenant mode): the central file
// knows tenants and who belongs to which with which role. The role in a tenant
// decides about the landscape of that tenant; the role stored on the account
// decides only about the system (account management, SystemAllowed).
// Everything here works on the central file (AccountTx) and logs into its
// audit log.

import (
	"slices"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// RoleNone ends a membership (-tenant-member … -role none).
const RoleNone = "none"

// maxTenantName is the longest name of a tenant in characters.
const maxTenantName = 80

// SystemActions are the actions that concern the whole installation and not
// one tenant: in multi-tenant mode only the role on the account counts for
// them, never the role in a tenant.
var SystemActions = map[Action]bool{ActManageUsers: true}

// SystemAllowed decides about a system action in multi-tenant mode: only
// an active person account with the stored role admin.
func SystemAllowed(u *model.User, a Action) bool {
	return SystemActions[a] && Allowed(u, a, nil)
}

// InTenant returns a copy of the account with the role it has in a tenant;
// rights on the landscape are decided with this copy.
func InTenant(u *model.User, role string) *model.User {
	c := *u
	c.Role = role
	return &c
}

// CreateTenant creates a tenant with the next free number and logs it
// (by: the account that creates it, empty for a job in the terminal). The
// name is trimmed, must not be empty, at most 80 characters long and
// unique, also without regard to case; it never becomes part of a file name.
func CreateTenant(tx store.AccountTx, by, name, remote string, now time.Time) (*model.Tenant, error) {
	name, err := tenantName(name)
	if err != nil {
		return nil, err
	}
	for _, o := range mustTenants(tx) {
		if lang.Fold(o.Name) == lang.Fold(name) {
			return nil, model.Reject("name", "err.tenant.name_taken", "name", name)
		}
	}
	t := &model.Tenant{Name: name, CreatedAt: now.UTC()}
	if err := tx.CreateTenant(t); err != nil {
		return nil, err
	}
	return t, tx.AddAudit(AuditEntry(now, by, "tenant_created", name,
		lang.NewMsg("audit.tenant_created", "n", t.ID), remote))
}

// SetMembership sets the role of an account in a tenant; RoleNone ends the
// membership and with it the sessions of the account in that tenant at once.
// Service accounts are never members (their keys carry the tenant). The system
// log says membership_added for a new member, membership_changed for another
// role and for the end. by is the account that changes it, empty for a job in
// the terminal.
func SetMembership(tx store.AccountTx, by string, tenantID int64, username, role, remote string, now time.Time) (*model.User, error) {
	t, err := activeTenant(tx, tenantID)
	if err != nil {
		return nil, err
	}
	u, err := tx.UserByName(username)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, model.Reject("user", "err.tenant.user_unknown", "name", username)
	}
	if u.Kind == model.KindService {
		return nil, model.Reject("user", "err.tenant.service_member", "name", username)
	}
	if role == RoleNone {
		if err := tx.DeleteMembership(tenantID, u.ID); err != nil {
			return nil, err
		}
		if err := tx.DeleteTenantSessions(u.ID, tenantID); err != nil {
			return nil, err
		}
		return u, tx.AddAudit(AuditEntry(now, by, "membership_changed", u.Username,
			lang.NewMsg("audit.membership_ended", "tenant", t.Name), remote))
	}
	if !validRole(role) {
		return nil, model.Reject("role", "err.tenant.role_unknown", "role", role)
	}
	_, member, err := Member(tx, u.ID, tenantID) // before writing: joining and another role are different kinds
	if err != nil {
		return nil, err
	}
	if err := tx.PutMembership(model.Membership{TenantID: tenantID, UserID: u.ID, Role: role, Since: now.UTC()}); err != nil {
		return nil, err
	}
	detail := lang.NewMsg("audit.membership_set", "tenant", t.Name, "role", RoleArg(role))
	if member {
		return u, tx.AddAudit(AuditEntry(now, by, "membership_changed", u.Username, detail, remote))
	}
	return u, tx.AddAudit(AuditEntry(now, by, "membership_added", u.Username, detail, remote))
}

// MemberRole returns the role of an account in a tenant it can work in; ok
// false if it is not a member, the tenant does not exist or is not active
// (memberships of an archived tenant rest, those of a deleted one have
// ended).
func MemberRole(tx store.AccountTx, userID string, tenantID int64) (role string, ok bool, err error) {
	m, ok, err := Member(tx, userID, tenantID)
	if !ok || m.TenantStatus != model.TenantActive {
		return "", false, err
	}
	return m.Role, true, err
}

// Member returns the membership of an account in a tenant, with the
// generation and the status of the tenant read in the same query; ok false
// if it is not a member, or the tenant does not exist or is deleted. The
// caller checks for an archived tenant (TenantStatus).
func Member(tx store.AccountTx, userID string, tenantID int64) (m model.Membership, ok bool, err error) {
	if tenantID <= 0 {
		return m, false, nil
	}
	ms, err := tx.Memberships(userID)
	if err != nil {
		return m, false, err
	}
	for _, m := range ms {
		if m.TenantID == tenantID {
			return m, m.TenantStatus != model.TenantDeleted, nil
		}
	}
	return m, false, nil
}

// KeysAllowedIn says whether account u may create access keys for tenant n
// and set the priority of their sources there (multi-tenant mode): the
// tenant exists and u is a member whose role there may change priorities
// (administrator). Unknown tenant and missing membership give the same
// answer, so that nothing is told about other tenants.
func KeysAllowedIn(tx store.AccountTx, u *model.User, n int64) (bool, error) {
	if u == nil || n <= 0 {
		return false, nil
	}
	t, err := tx.Tenant(n)
	if err != nil || t == nil {
		return false, err
	}
	role, ok, err := MemberRole(tx, u.ID, n)
	if err != nil || !ok {
		return false, err
	}
	return Allowed(InTenant(u, role), ActSetPriority, nil), nil
}

// TenantChoice is a tenant an account may choose, with its role there.
type TenantChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	// Generation counts the replacements of the data file (restore,
	// reset); the UI sends it with the number as check value.
	Generation int64  `json:"generation"`
	RoleLabel  string `json:"roleLabel,omitempty"` // set by the server for the UI
}

// Choices returns the active tenants of an account, sorted by name.
func Choices(tx store.AccountTx, userID string) ([]TenantChoice, error) {
	ms, err := tx.Memberships(userID)
	if err != nil {
		return nil, err
	}
	out := []TenantChoice{}
	for _, m := range ms {
		t, err := tx.Tenant(m.TenantID)
		if err != nil {
			return nil, err
		}
		if t != nil && t.Status == model.TenantActive {
			out = append(out, TenantChoice{ID: t.ID, Name: t.Name, Role: m.Role, Generation: t.Generation})
		}
	}
	slices.SortFunc(out, func(a, b TenantChoice) int { return strings.Compare(lang.Fold(a.Name), lang.Fold(b.Name)) })
	return out, nil
}

// ChooseTenant makes a tenant the active one of the session (token) after
// checking the membership, remembers it as the account's last tenant and
// logs the switch in the system log. Not a member: rejected, nothing
// changed.
func ChooseTenant(tx store.AccountTx, token string, u *model.User, tenantID int64, remote string, now time.Time) (*model.Tenant, error) {
	m, ok, err := Member(tx, u.ID, tenantID)
	if err != nil {
		return nil, err
	}
	if ok && m.TenantStatus == model.TenantArchived { // a member may know it
		return nil, model.Reject("tenant", "err.tenant.archived_now")
	}
	t, err := tx.Tenant(tenantID)
	if err != nil {
		return nil, err
	}
	if !ok || t == nil {
		return nil, model.Reject("tenant", "err.tenant.not_member")
	}
	s, err := tx.Session(TokenHash(token))
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, model.Reject("tenant", "err.auth.login_needed")
	}
	s.TenantID = tenantID
	if err := tx.PutSession(s); err != nil {
		return nil, err
	}
	acc, err := tx.User(u.ID)
	if err != nil {
		return nil, err
	}
	if acc != nil && acc.LastTenant != tenantID {
		acc.LastTenant = tenantID
		if err := tx.PutUser(acc); err != nil {
			return nil, err
		}
	}
	return t, tx.AddAudit(AuditEntry(now, u.ID, "tenant_chosen", t.Name, lang.NewMsg("audit.tenant_chosen", "n", t.ID), remote))
}

// MirrorMembers returns the accounts the data file of a tenant mirrors: the
// members with their role in the tenant, and the service accounts that hold a
// key of the tenant (their deliveries carry their ID). The store leaves out
// hash, language and sessions (store.SyncMirror).
func MirrorMembers(tx store.AccountTx, tenantID int64) ([]*model.User, error) {
	ms, err := tx.Members(tenantID)
	if err != nil {
		return nil, err
	}
	out := []*model.User{}
	seen := map[string]bool{}
	for _, m := range ms {
		u, err := tx.User(m.UserID)
		if err != nil {
			return nil, err
		}
		if u != nil {
			out = append(out, InTenant(u, m.Role))
			seen[u.ID] = true
		}
	}
	ks, err := tx.Tokens()
	if err != nil {
		return nil, err
	}
	for _, k := range ks {
		if k.TenantID != tenantID || seen[k.UserID] {
			continue
		}
		u, err := tx.User(k.UserID)
		if err != nil {
			return nil, err
		}
		if u != nil {
			out = append(out, u)
			seen[u.ID] = true
		}
	}
	return out, nil
}

// SystemRoleNone is the role of an account without a system right in
// multi-tenant mode: there the role stored on an account only decides about
// the administration of the program, and what a person may do in a tenant is
// set by the membership alone. The UI and the server know only two roles on
// the account: SystemRoleNone and model.RoleAdmin (administrator of the
// program). SystemRoleNone is stored as model.RoleReader, which gives no right
// anywhere without a membership; older accounts with another stored role count
// as SystemRoleNone as well.
const SystemRoleNone = "none"

// SystemRoleOf returns the role of an account as multi-tenant mode shows
// it: model.RoleAdmin or SystemRoleNone.
func SystemRoleOf(role string) string {
	if role == model.RoleAdmin {
		return model.RoleAdmin
	}
	return SystemRoleNone
}

// SystemRoleArg is the name of the role on an account in multi-tenant mode
// (role.system.admin, role.system.none).
func SystemRoleArg(role string) lang.Arg {
	if SystemRoleOf(role) == model.RoleAdmin {
		return lang.ArgOf(lang.NewMsg("role.system.admin"))
	}
	return lang.ArgOf(lang.NewMsg("role.system.none"))
}

// SystemRoleLabel is SystemRoleArg as text in language lng.
func SystemRoleLabel(lng, role string) string { return SystemRoleArg(role).In(lng) }

// storedSystemRole maps a role asked for on an account in multi-tenant mode
// to the stored role: admin stays admin, none becomes reader; every other
// role is refused, so that nobody creates an administrator of the program
// while meaning the administrator of a tenant.
func storedSystemRole(role string) (string, error) {
	switch role {
	case model.RoleAdmin:
		return model.RoleAdmin, nil
	case SystemRoleNone:
		return model.RoleReader, nil
	}
	return "", model.Reject("role", "err.role.system_only", "role", role)
}
