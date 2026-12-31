package server

// Backup and restore per tenant while the server runs: a member with the right
// backup backs up their own tenant (POST /api/backup); the administrator of
// the program backs up and restores any tenant in the tab „Mandanten“
// (systemRoutes). Answers name no paths, and errors nothing of other tenants.
// Every backup and restore goes into the audit log of the tenant and into the
// system log. At most one run (backup, restore, export) per tenant at a time.

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// jobRetry is the wait the answer 429 of a busy tenant suggests, in seconds.
const jobRetry = 5

// startJob marks a run (backup, restore, export) on tenant n (0 in single
// mode); false if one runs already. done ends it.
func (sv *Server) startJob(n int64) (done func(), ok bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.jobs == nil {
		sv.jobs = map[int64]bool{}
	}
	if sv.jobs[n] {
		return nil, false
	}
	sv.jobs[n] = true
	return func() {
		sv.mu.Lock()
		delete(sv.jobs, n)
		sv.mu.Unlock()
	}, true
}

// jobBusy answers 429: another run on the tenant is not finished.
func jobBusy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", strconv.Itoa(jobRetry))
	failMsg(w, r, 429, "err.tenant_job.busy", "seconds", jobRetry)
}

// backupFail answers an error of a backup or a restore with a general text
// without paths, numbers or names; the cause of a 500 goes to the operations
// log.
func backupFail(w http.ResponseWriter, r *http.Request, err error) {
	for _, c := range []struct {
		err    error
		status int
		key    string
	}{
		{store.ErrNoTenantFile, 400, "err.tenant_backup.no_file"},
		{store.ErrBackupUnknown, 400, "err.tenant_backup.unknown"},
		{store.ErrBackupWrongTenant, 400, "err.tenant_backup.wrong_tenant"},
		{store.ErrBackupDamaged, 400, "err.tenant_backup.damaged"},
		{store.ErrBackupNewer, 400, "err.tenant_backup.newer"},
		{store.ErrTenantBusy, 409, "err.tenant_backup.busy"},
		{store.ErrTenantArchived, 400, "err.tenant.archived_now"},
	} {
		if errors.Is(err, c.err) {
			fail(w, c.status, lang.T(requestLang(r), c.key))
			return
		}
	}
	if unavailableErr(err) {
		failErr(w, r, 503, err)
		return
	}
	oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
	fail(w, 500, lang.T(requestLang(r), "err.tenant_backup.failed"))
}

// knownTenant returns tenant n of the central file, active or archived; it
// answers 400 for an unknown or deleted one.
func (sv *Server) knownTenant(w http.ResponseWriter, r *http.Request, n int64) (*model.Tenant, bool) {
	var t *model.Tenant
	if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
		t, err = accounts.KnownTenant(tx, n)
		return err
	}); err != nil {
		userWriteError(w, r, err)
		return nil, false
	}
	return t, true
}

// tenantIn returns tenant n if it has the status want (model.TenantActive or
// TenantArchived); otherwise it answers 400 and false. Handlers that change a
// tenant ask before and again after taking its job lock.
func (sv *Server) tenantIn(w http.ResponseWriter, r *http.Request, n int64, want string) (*model.Tenant, bool) {
	t, ok := sv.knownTenant(w, r, n)
	switch {
	case !ok:
		return nil, false
	case t.Status == want:
		return t, true
	case want == model.TenantActive:
		userWriteError(w, r, model.Reject("tenant", "err.tenant.is_archived", "name", t.Name))
	default:
		userWriteError(w, r, model.Reject("tenant", "err.tenant.not_archived", "name", t.Name))
	}
	return nil, false
}

// logCentral writes an entry into the system log; a failure goes to the
// operations log (the backup or restore itself is done).
func (sv *Server) logCentral(r *http.Request, action, object string, msg lang.Msg) {
	if err := sv.accounts().Update(func(tx store.AccountTx) error {
		return actorOf(r).Log(tx, action, object, msg)
	}); err != nil {
		oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
	}
}

// logInTenant writes an entry without an account into the audit log of tenant
// n (actions of the administration of the program).
func (sv *Server) logInTenant(r *http.Request, n int64, action, object string, msg lang.Msg) {
	if err := sv.tenantData(n).Update(func(tx store.DataTx) error {
		return tx.AddAudit(accounts.AuditEntry(time.Now(), "", action, object, msg, remoteAddr(r)))
	}); err != nil {
		oplog.TenantAuditFailed.Log("tenant", n, "error", err)
	}
}

// kb returns a size in KB, rounded up.
func kb(size int64) int64 { return (size + 1023) / 1024 }

// backupOwnTenant is POST /api/backup in multi-tenant mode: a backup of the
// active tenant of the session, never of another. The answer names time and
// size, no path .
func (sv *Server) backupOwnTenant(w http.ResponseWriter, r *http.Request) {
	n := requestTenant(r)
	done, ok := sv.startJob(n)
	if !ok {
		jobBusy(w, r)
		return
	}
	defer done()
	b, err := sv.tenants.Backup(n, false, time.Now())
	if err != nil {
		backupFail(w, r, err)
		return
	}
	if err := sv.data(r).Update(func(tx store.DataTx) error {
		return actorOf(r).Log(tx, "backup", b.Name, lang.NewMsg("audit.backup", "kb", kb(b.Size)))
	}); archivedErr(err) {
		writeArchived(w, r) // archived right after the backup
		return
	} else if err != nil {
		failMsg(w, r, 500, "err.backup.not_logged", "error", err)
		return
	}
	if t, err := sv.tenantName(n); err == nil {
		sv.logCentral(r, "backup", t, lang.NewMsg("audit.backup", "kb", kb(b.Size)))
	}
	writeJSON(w, 200, map[string]any{"at": b.At, "size": b.Size})
}

// tenantName returns the name of tenant n from the central file.
func (sv *Server) tenantName(n int64) (string, error) {
	name := ""
	err := sv.accounts().View(func(tx store.AccountTx) error {
		t, err := tx.Tenant(n)
		if t != nil {
			name = t.Name
		}
		return err
	})
	return name, err
}

// tenantReplaced counts the generation of tenant n up after its data file was
// replaced (restore, reset), so that every open window of the tenant gets the
// notice to reload at its next request. Only after the replacement: a window
// reloading before it would otherwise show the old data under the new
// generation. A failure goes to the log only (the file is replaced already).
func (sv *Server) tenantReplaced(n int64) {
	if err := sv.accounts().Update(func(tx store.AccountTx) error {
		_, err := tx.BumpTenantGeneration(n)
		return err
	}); err != nil {
		oplog.GenerationFailed.Log("tenant", n, "error", err)
	}
}

// tenantBackupRoutes are the backups and restores of the administration of
// the program (systemRoutes; 400 in single mode).
func (sv *Server) tenantBackupRoutes(mux *http.ServeMux) {
	// The backups of one tenant (?tenant=n): names, kinds, times, sizes.
	mux.HandleFunc("GET /api/tenants/backups", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		n, _ := strconv.ParseInt(r.URL.Query().Get("tenant"), 10, 64)
		if _, ok := sv.knownTenant(w, r, n); !ok {
			return
		}
		list, err := sv.tenants.Backups(n)
		if err != nil {
			backupFail(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"tenant": n, "backups": list})
	})

	mux.HandleFunc("POST /api/tenants/backup", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant int64 `json:"tenant"`
		}
		if !decode(w, r, &in) {
			return
		}
		if _, ok := sv.knownTenant(w, r, in.Tenant); !ok {
			return
		}
		done, ok := sv.startJob(in.Tenant)
		if !ok {
			jobBusy(w, r)
			return
		}
		defer done()
		t, ok := sv.knownTenant(w, r, in.Tenant) // status under the job lock
		if !ok {
			return
		}
		b, err := sv.tenants.Backup(t.ID, false, time.Now())
		if err != nil {
			backupFail(w, r, err)
			return
		}
		if t.Status == model.TenantActive { // the log of an archived tenant stays as it is
			sv.logInTenant(r, t.ID, "backup", b.Name, lang.NewMsg("audit.backup_by_admin", "kb", kb(b.Size)))
		}
		sv.logCentral(r, "backup", t.Name, lang.NewMsg("audit.backup", "kb", kb(b.Size)))
		writeJSON(w, 200, b)
	})

	// Restore a backup of the folder of the tenant. The file replaced stays as
	// openeam-ersetzt-… in the same folder; members and sessions stay; uploads
	// of the tenant are dropped (a preview of the old data must not be applied
	// to the restored ones). It asks for the own password of the system
	// administrator first, like a reset: a wrong one restores nothing and
	// counts like a failed sign-in.
	mux.HandleFunc("POST /api/tenants/restore", func(w http.ResponseWriter, r *http.Request) {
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
		if _, ok := sv.tenantIn(w, r, in.Tenant, model.TenantActive); !ok {
			return
		}
		if !sv.confirmed(w, r, in.AdminPassword, accounts.ConfirmRestore) { // replaces the content like a reset
			return
		}
		done, ok := sv.startJob(in.Tenant)
		if !ok {
			jobBusy(w, r)
			return
		}
		defer done()
		t, ok := sv.tenantIn(w, r, in.Tenant, model.TenantActive)
		if !ok {
			return
		}
		res, err := sv.tenants.Restore(t.ID, in.Name, time.Now(), store.RestoreWait)
		if err != nil {
			backupFail(w, r, err)
			return
		}
		sv.uploadStore().dropTenant(t.ID)
		sv.tenantReplaced(t.ID)
		replaced := filepath.Base(res.Replaced)
		sv.logInTenant(r, t.ID, "restore", in.Name, lang.NewMsg("audit.restore", "name", in.Name, "replaced", replaced))
		sv.logCentral(r, "restore", t.Name, lang.NewMsg("audit.restore", "name", in.Name, "replaced", replaced))
		writeJSON(w, 200, map[string]any{"restored": in.Name, "replaced": replaced})
	})
}
