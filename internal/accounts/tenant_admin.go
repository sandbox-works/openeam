package accounts

// Administration of the multi-tenant mode by the administrator of the program:
// list, create and rename tenants, manage their members. Only data of the
// central file: names, numbers, members; never anything of the landscape of a
// tenant.

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// TenantOverview is a tenant in the list of the administrator of the
// program: number, name, creation, number of members and status
// (model.TenantActive or TenantArchived, then with the time).
type TenantOverview struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"createdAt"`
	Members    int       `json:"members"`
	Status     string    `json:"status"`
	ArchivedAt time.Time `json:"archivedAt,omitzero"`
}

// TenantList returns all tenants but the deleted ones by number, with
// their number of members.
func TenantList(tx store.AccountTx) ([]TenantOverview, error) {
	ts, err := tx.Tenants()
	if err != nil {
		return nil, err
	}
	out := []TenantOverview{}
	for _, t := range ts {
		if t.Status == model.TenantDeleted {
			continue
		}
		ms, err := tx.Members(t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, TenantOverview{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt, Members: len(ms), Status: t.Status, ArchivedAt: t.ArchivedAt})
	}
	return out, nil
}

// tenantName trims a name for a tenant and checks length and emptiness and
// that it is not the placeholder of a deleted tenant.
func tenantName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", model.Reject("name", "err.tenant.name_missing")
	}
	if utf8.RuneCountInString(name) > maxTenantName {
		return "", model.Reject("name", "err.tenant.name_too_long", "n", maxTenantName)
	}
	if strings.HasPrefix(lang.Fold(name), deletedName) {
		return "", model.Reject("name", "err.tenant.name_reserved", "name", name)
	}
	return name, nil
}

// RenameTenant gives tenant id a new name and logs old and new name in the
// system log. The number, and with it the file, stays; stored audit
// entries keep the name they were written with.
func RenameTenant(tx store.AccountTx, by string, id int64, name, remote string, now time.Time) (*model.Tenant, error) {
	name, err := tenantName(name)
	if err != nil {
		return nil, err
	}
	t, err := activeTenant(tx, id)
	if err != nil {
		return nil, err
	}
	if t.Name == name {
		return t, nil
	}
	for _, o := range mustTenants(tx) {
		if o.ID != id && lang.Fold(o.Name) == lang.Fold(name) {
			return nil, model.Reject("name", "err.tenant.name_taken", "name", name)
		}
	}
	if err := tx.RenameTenant(id, name); err != nil {
		return nil, err
	}
	old := t.Name
	t.Name = name
	return t, tx.AddAudit(AuditEntry(now, by, "tenant_renamed", name,
		lang.NewMsg("audit.tenant_renamed", "n", id, "before", old, "after", name), remote))
}

// mustTenants returns all tenants, none on an error (the store reports it
// again on the write that follows).
func mustTenants(tx store.AccountTx) []*model.Tenant {
	ts, _ := tx.Tenants()
	return ts
}

// MemberView is a member of a tenant in the list of the administrator of
// the program.
type MemberView struct {
	UserID      string    `json:"userId"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	Role        string    `json:"role"`
	RoleLabel   string    `json:"roleLabel"`
	Active      bool      `json:"active"`
	Since       time.Time `json:"since"`
}

// TenantMembers returns the members of tenant id, sorted by user name;
// nil and a rejection if the tenant does not exist.
func TenantMembers(tx store.AccountTx, id int64, lng string) ([]MemberView, error) {
	if _, err := KnownTenant(tx, id); err != nil {
		return nil, err
	}
	ms, err := tx.Members(id)
	if err != nil {
		return nil, err
	}
	out := []MemberView{}
	for _, m := range ms {
		u, err := tx.User(m.UserID)
		if err != nil {
			return nil, err
		}
		if u == nil {
			continue
		}
		out = append(out, MemberView{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: m.Role,
			RoleLabel: RoleLabel(lng, m.Role), Active: u.Active, Since: m.Since})
	}
	slices.SortFunc(out, func(a, b MemberView) int { return strings.Compare(a.Username, b.Username) })
	return out, nil
}
