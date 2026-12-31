package server

// Archive, reactivate and delete a tenant: only for the administration of the
// program (systemRoutes), 400 in single mode, each confirmed with the own
// password. Archiving backs the file up and closes the tenant; members, keys
// and sessions rest, open windows are told. Reactivating opens it with a new
// generation. Deleting takes only an archived tenant with its name typed in:
// last backup into backups/deleted, keys revoked, memberships ended, sessions
// removed, then the file goes; the number is never given again. Every step
// stands in the system log.

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ArchiveAnswer is the answer of POST /api/tenants/archive: the backup made
// before (no path).
type ArchiveAnswer struct {
	Tenant int64              `json:"tenant"`
	Backup store.TenantBackup `json:"backup"`
}

// ReactivateAnswer is the answer of POST /api/tenants/reactivate; Locked
// if the file cannot be opened now (the tenant is active, but locked like
// any tenant with a damaged file until a restore or the next start).
type ReactivateAnswer struct {
	Tenant int64 `json:"tenant"`
	Locked bool  `json:"locked"`
}

// DeleteAnswer is the answer of POST /api/tenants/delete: the name of the
// last backup in the folder deleted of the backups (no path).
type DeleteAnswer struct {
	Tenant int64  `json:"tenant"`
	Backup string `json:"backup"`
}

// stepFail answers an error of archiving, reactivating or deleting: the
// backup before failed (backupKey, nothing changed), the tenant was busy,
// it has no file, or the central step refused.
func stepFail(w http.ResponseWriter, r *http.Request, err error, backupKey string) {
	var ue *model.UserError
	switch {
	case errors.As(err, &ue):
		userWriteError(w, r, err)
	case errors.Is(err, store.ErrStepBackup):
		oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
		fail(w, 500, lang.Tr(requestLang(r), backupKey))
	case errors.Is(err, store.ErrTenantBusy):
		fail(w, 409, lang.Tr(requestLang(r), "err.tenant_archive.busy"))
	case errors.Is(err, store.ErrNoTenantFile):
		userWriteError(w, r, model.Reject("tenant", "err.tenant_archive.no_file"))
	default:
		backupFail(w, r, err)
	}
}

// tenantStep is the common start of the three steps: the tenant in the
// status want, the own password and the job lock of the tenant. The status
// is not read again under the lock: the central step (ArchiveTenant,
// ReactivateTenant, DeleteTenant) checks it in its transaction and refuses
// with the same answer. It returns the tenant and the end of the job; false
// if it has answered already. check runs on the tenant before the password.
func (sv *Server) tenantStep(w http.ResponseWriter, r *http.Request, n int64, want, pw, action string, check func(*model.Tenant) bool) (*model.Tenant, func(), bool) {
	t, ok := sv.tenantIn(w, r, n, want)
	if !ok || (check != nil && !check(t)) || !sv.confirmed(w, r, pw, action) {
		return nil, nil, false
	}
	beforeStepJob(n)
	done, ok := sv.startJob(n)
	if !ok {
		jobBusy(w, r)
		return nil, nil, false
	}
	return t, done, true
}

// beforeStepJob runs between the first check of a step and its job lock;
// tests replace it to change the tenant in between.
var beforeStepJob = func(int64) {}

// ArchiveCheck is the answer of GET /api/tenants/archive-check: whether the
// newest bulk export holds the current state of the tenant, shown as a hint
// in the dialog before archiving (it does not block). State is
// archiveCheckNone (no bulk export yet), archiveCheckMissing (the tenant is
// not in the newest one), archiveCheckStale (changed after it),
// archiveCheckCurrent, or the status of a tenant that is no longer active
// (model.TenantArchived, model.TenantDeleted): then there is nothing to
// check, and the answer says so instead of an error.
type ArchiveCheck struct {
	Tenant int64  `json:"tenant"`
	State  string `json:"state"`
	// Export and ExportAt name the newest bulk export (folder exports)
	Export   string    `json:"export,omitempty"`
	ExportAt time.Time `json:"exportAt,omitzero"`
	// LastChange is the newest change of the landscape of the tenant (its
	// audit log without backups and exports), zero without one
	LastChange time.Time `json:"lastChange,omitzero"`
	// ArchivedAt and DeletedAt for a tenant no longer active
	ArchivedAt time.Time `json:"archivedAt,omitzero"`
	DeletedAt  time.Time `json:"deletedAt,omitzero"`
}

// States of an ArchiveCheck besides the status of a tenant no longer active.
const (
	archiveCheckNone    = "no_export"
	archiveCheckMissing = "not_in_export"
	archiveCheckStale   = "changed_since"
	archiveCheckCurrent = "current"
)

// archiveCheck finds out for tenant t what ArchiveCheck says.
func (sv *Server) archiveCheck(t *model.Tenant) (ArchiveCheck, error) {
	c := ArchiveCheck{Tenant: t.ID, ArchivedAt: t.ArchivedAt, DeletedAt: t.DeletedAt}
	if t.Status == model.TenantArchived || t.Status == model.TenantDeleted {
		c.State = t.Status
		return c, nil
	}
	e, ok, err := sv.tenants.NewestExport()
	if err != nil {
		return c, err
	}
	if !ok {
		c.State = archiveCheckNone
		return c, nil
	}
	c.Export, c.ExportAt = e.Name, e.At
	prefix := fmt.Sprintf("%06d", t.ID) // the name may have changed since
	if !slices.ContainsFunc(e.Entries, func(n string) bool {
		return n == prefix+".xlsx" || strings.HasPrefix(n, prefix+"-") && strings.HasSuffix(n, ".xlsx")
	}) {
		c.State = archiveCheckMissing
		return c, nil
	}
	c.LastChange, err = sv.tenants.LastChange(t.ID, backupNeutral...)
	switch {
	case errors.Is(err, store.ErrNoTenantFile): // no file, nothing changed since
	case err != nil:
		return c, err
	}
	// the export has the time of its start in whole seconds; a change in
	// the same second counts as after it
	if !c.LastChange.IsZero() && !c.LastChange.Before(e.At) {
		c.State = archiveCheckStale
	} else {
		c.State = archiveCheckCurrent
	}
	return c, nil
}

// tenantArchiveRoutes registers the check before archiving, archiving,
// reactivating and deleting.
func (sv *Server) tenantArchiveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tenants/archive-check", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		n, _ := strconv.ParseInt(r.URL.Query().Get("tenant"), 10, 64)
		var t *model.Tenant
		if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			t, err = tx.Tenant(n) // a deleted tenant too: the answer says so
			return err
		}); err != nil {
			failErr(w, r, 500, err)
			return
		}
		if t == nil {
			userWriteError(w, r, model.Reject("tenant", "err.tenant.unknown", "n", n))
			return
		}
		c, err := sv.archiveCheck(t)
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, c)
	})

	mux.HandleFunc("POST /api/tenants/archive", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant        int64  `json:"tenant"`
			AdminPassword string `json:"adminPassword"`
		}
		if !decode(w, r, &in) {
			return
		}
		t, done, ok := sv.tenantStep(w, r, in.Tenant, model.TenantActive, in.AdminPassword, accounts.ConfirmArchive, nil)
		if !ok {
			return
		}
		defer done()
		now := time.Now()
		b, err := sv.tenants.Archive(t.ID, now, store.RestoreWait, func(b store.TenantBackup) error {
			return sv.accounts().Update(func(tx store.AccountTx) error {
				return accounts.ArchiveTenant(tx, requestUser(r).ID, t.ID, b.Name, remoteAddr(r), now)
			})
		})
		if err != nil {
			stepFail(w, r, err, "err.tenant_archive.backup_failed")
			return
		}
		sv.uploadStore().dropTenant(t.ID)
		writeJSON(w, 200, ArchiveAnswer{Tenant: t.ID, Backup: b})
	})

	mux.HandleFunc("POST /api/tenants/reactivate", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant        int64  `json:"tenant"`
			AdminPassword string `json:"adminPassword"`
		}
		if !decode(w, r, &in) {
			return
		}
		t, done, ok := sv.tenantStep(w, r, in.Tenant, model.TenantArchived, in.AdminPassword, accounts.ConfirmReactivate, nil)
		if !ok {
			return
		}
		defer done()
		now := time.Now()
		if err := sv.tenants.Reactivate(t.ID, store.RestoreWait, func() error {
			return sv.accounts().Update(func(tx store.AccountTx) error {
				return accounts.ReactivateTenant(tx, requestUser(r).ID, t.ID, remoteAddr(r), now)
			})
		}); err != nil {
			stepFail(w, r, err, "err.tenant_backup.failed")
			return
		}
		locked := sv.tenants.Check(t.ID) != nil // opens the file and writes the mirror
		if !locked {
			sv.logInTenant(r, t.ID, "tenant_reactivated", t.Name, lang.NewMsg("audit.tenant_reactivated", "n", t.ID))
		}
		writeJSON(w, 200, ReactivateAnswer{Tenant: t.ID, Locked: locked})
	})

	mux.HandleFunc("POST /api/tenants/delete", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant        int64  `json:"tenant"`
			Name          string `json:"name"`
			AdminPassword string `json:"adminPassword"`
		}
		if !decode(w, r, &in) {
			return
		}
		nameTyped := func(t *model.Tenant) bool { // exactly as listed, before the password
			if in.Name != t.Name {
				userWriteError(w, r, model.Reject("name", "err.tenant.delete_name"))
				return false
			}
			return true
		}
		t, done, ok := sv.tenantStep(w, r, in.Tenant, model.TenantArchived, in.AdminPassword, accounts.ConfirmDelete, nameTyped)
		if !ok {
			return
		}
		defer done()
		now := time.Now()
		b, err := sv.tenants.Delete(t.ID, t.Name, now, store.RestoreWait, func(b store.TenantBackup) error {
			return sv.accounts().Update(func(tx store.AccountTx) error {
				return accounts.DeleteTenant(tx, requestUser(r).ID, t.ID, b.Name, remoteAddr(r), now)
			})
		})
		if err != nil {
			stepFail(w, r, err, "err.tenant_delete.backup_failed")
			return
		}
		sv.uploadStore().dropTenant(t.ID)
		writeJSON(w, 200, DeleteAnswer{Tenant: t.ID, Backup: b.Name})
	})
}

// PrepareTenants tells the pool at the start which tenants are archived or
// deleted, and removes the file of a deleted tenant that an interrupted
// deletion left behind (its last backup was written before). main calls it
// before the server takes requests.
func (sv *Server) PrepareTenants() error {
	if !sv.Multi() {
		return nil
	}
	var ts []*model.Tenant
	if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
		ts, err = tx.Tenants()
		return err
	}); err != nil {
		return err
	}
	for _, t := range ts {
		if t.Status == model.TenantActive {
			continue
		}
		sv.tenants.Retire(t.ID)
		if t.Status == model.TenantDeleted {
			sv.tenants.FinishDelete(t.ID)
		}
	}
	return nil
}
