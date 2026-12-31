package accounts

// Archive, reactivate and delete a tenant in the central file. Each function
// is the central step of one action and runs in one transaction with its
// entries in the system log; the files are the matter of store.TenantFiles.

import (
	"fmt"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// deletedName starts the name a deleted tenant gets in the central file, so
// that its own name is free again; no tenant may be named like this.
const deletedName = "#deleted-"

// KnownTenant returns tenant id, active or archived; an unknown and a
// deleted one are rejected alike.
func KnownTenant(tx store.AccountTx, id int64) (*model.Tenant, error) {
	t, err := tx.Tenant(id)
	if err != nil {
		return nil, err
	}
	if t == nil || t.Status == model.TenantDeleted {
		return nil, model.Reject("tenant", "err.tenant.unknown", "n", id)
	}
	return t, nil
}

// activeTenant returns tenant id if it is active; an archived one can only
// be reactivated, backed up, exported or deleted.
func activeTenant(tx store.AccountTx, id int64) (*model.Tenant, error) {
	t, err := KnownTenant(tx, id)
	if err == nil && t.Status != model.TenantActive {
		return nil, model.Reject("tenant", "err.tenant.is_archived", "name", t.Name)
	}
	return t, err
}

// archivedTenant returns tenant id if it is archived.
func archivedTenant(tx store.AccountTx, id int64) (*model.Tenant, error) {
	t, err := KnownTenant(tx, id)
	if err == nil && t.Status != model.TenantArchived {
		return nil, model.Reject("tenant", "err.tenant.not_archived", "name", t.Name)
	}
	return t, err
}

// ArchiveTenant archives tenant id: nobody works in it any more, its
// memberships and keys rest, its sessions stay, so that every open window
// is told. backup is the name of the backup made before.
func ArchiveTenant(tx store.AccountTx, by string, id int64, backup, remote string, now time.Time) error {
	t, err := activeTenant(tx, id)
	if err != nil {
		return err
	}
	if err := tx.SetTenantStatus(id, model.TenantArchived, now); err != nil {
		return err
	}
	return tx.AddAudit(AuditEntry(now, by, "tenant_archived", t.Name, lang.NewMsg("audit.tenant_archived", "n", id, "backup", backup), remote))
}

// ReactivateTenant makes the archived tenant id active again and raises its
// generation, so that windows from before must reload. Memberships and
// keys work again as they were.
func ReactivateTenant(tx store.AccountTx, by string, id int64, remote string, now time.Time) error {
	t, err := archivedTenant(tx, id)
	if err != nil {
		return err
	}
	if err := tx.SetTenantStatus(id, model.TenantActive, now); err != nil {
		return err
	}
	if _, err := tx.BumpTenantGeneration(id); err != nil {
		return err
	}
	return tx.AddAudit(AuditEntry(now, by, "tenant_reactivated", t.Name, lang.NewMsg("audit.tenant_reactivated", "n", id), remote))
}

// DeleteTenant marks the archived tenant id as deleted. Its keys are revoked
// like by hand, never removed (those revoked before stay as they are); every
// membership ends with an entry, its row stays without effect; the sessions in
// the tenant are removed. The row of the tenant stays under a placeholder, so
// that the number is never given again and the name is free. backup is the
// name of the last backup.
func DeleteTenant(tx store.AccountTx, by string, id int64, backup, remote string, now time.Time) error {
	t, err := archivedTenant(tx, id)
	if err != nil {
		return err
	}
	ks, err := tx.Tokens()
	if err != nil {
		return err
	}
	for _, k := range ks {
		if k.TenantID != id || !k.RevokedAt.IsZero() {
			continue
		}
		if err := revokeToken(tx, k, by, remote, now); err != nil {
			return err
		}
	}
	ms, err := tx.Members(id)
	if err != nil {
		return err
	}
	for _, m := range ms {
		u, err := tx.User(m.UserID)
		if err != nil {
			return err
		}
		if u == nil {
			continue
		}
		if err := tx.AddAudit(AuditEntry(now, by, "membership_changed", u.Username,
			lang.NewMsg("audit.membership_ended", "tenant", t.Name), remote)); err != nil {
			return err
		}
	}
	if _, err := tx.DeleteSessionsOf(id); err != nil {
		return err
	}
	if err := tx.RenameTenant(id, fmt.Sprintf("%s%d", deletedName, id)); err != nil {
		return err
	}
	if err := tx.SetTenantStatus(id, model.TenantDeleted, now); err != nil {
		return err
	}
	return tx.AddAudit(AuditEntry(now, by, "tenant_deleted", t.Name, lang.NewMsg("audit.tenant_deleted", "n", id, "backup", backup), remote))
}
