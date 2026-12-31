package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Automatic backup: once a day, right at the first start of a day and then
// every 24 hours, with an entry in the audit log and a line in the log. Only
// the newest keep automatic backups remain; backups by hand and before a
// migration stay. In multi-tenant mode the central file the same way and each
// tenant in its own folder (autoBackupTenants).

// backupCheck is how often the running program looks whether a backup is due.
const backupCheck = time.Hour

// autoBackupDue reports whether an automatic backup is due: at the start
// when there is none from today, while running when the newest is 24 hours
// old, and always when there is none at all.
func autoBackupDue(now, last time.Time, have, atStart bool) bool {
	switch {
	case !have:
		return true
	case atStart:
		y1, m1, d1 := now.Date()
		y2, m2, d2 := last.In(now.Location()).Date()
		return y1 != y2 || m1 != m2 || d1 != d2
	default:
		return now.Sub(last) >= 24*time.Hour
	}
}

// autoBackup makes the backup if it is due, deletes old automatic ones
// beyond keep and writes both to the audit log. It returns the new file
// ("" if none was due) and the deleted names.
func (sv *Server) autoBackup(now time.Time, keep int, atStart bool) (string, []string, error) {
	db, ok := sv.repo.(*store.SQLiteRepo)
	if !ok || db.Location() == "" {
		return "", nil, nil
	}
	dir := db.BackupDir()
	last, have := store.LastAutoBackup(dir)
	if !autoBackupDue(now, last, have, atStart) {
		return "", nil, nil
	}
	path, err := db.AutoBackup(now)
	if err != nil {
		sv.accounts().Update(func(tx store.AccountTx) error { // try; a full drive may stop this too
			return accounts.Actor{Now: now}.Log(tx, "backup", filepath.Base(dir), lang.NewMsg("audit.backup_auto_failed", "error", err.Error()))
		})
		return "", nil, err
	}
	var size int64
	if fi, err := os.Stat(path); err == nil {
		size = fi.Size()
	}
	gone, pruneErr := store.PruneAutoBackups(dir, keep)
	parts := []lang.Msg{lang.NewMsg("audit.backup_auto", "kb", (size+1023)/1024)}
	if len(gone) > 0 {
		parts = append(parts, lang.NewMsg("audit.backup_pruned", "n", len(gone), "keep", keep))
	}
	err = sv.accounts().Update(func(tx store.AccountTx) error {
		return accounts.Actor{Now: now}.Log(tx, "backup", filepath.Base(path), accounts.AuditDetails(parts))
	})
	if pruneErr != nil {
		err = pruneErr
	}
	return path, gone, err
}

// backupNeutral are the kinds of entries that do not count as a change of
// a tenant for the daily backup: the backups and exports themselves.
var backupNeutral = []string{"backup", "export"}

// tenantAutoResult is the outcome of one daily run over the tenants.
type tenantAutoResult struct {
	done      []string // names of the tenants backed up
	unchanged int      // due by time, but without a change since their last automatic backup
	pruned    int      // automatic backups deleted beyond keep
	errs      []error
}

// autoBackupTenants makes the daily backup of every active tenant (decision of
// the user): due like in single mode (autoBackupDue, per tenant) and only if
// the landscape has changed since its newest automatic backup
// (store.ChangedSinceAutoBackup: the audit log, not the time of the file,
// which opening, upgrading and the mirror change too). One tenant after the
// other, each over a read-only connection of its own; a tenant with a running
// backup, restore or export waits for the next run; an error stops only its
// tenant. Every backup stands in the audit log of its tenant; the system log
// gets one entry per run.
func (sv *Server) autoBackupTenants(now time.Time, keep int, atStart bool) tenantAutoResult {
	var res tenantAutoResult
	var ts []*model.Tenant
	if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
		ts, err = tx.Tenants()
		return err
	}); err != nil {
		res.errs = append(res.errs, err)
		return res
	}
	for _, t := range ts {
		if t.Status != model.TenantActive { // nothing changes in an archived tenant
			continue
		}
		last, have := sv.tenants.LastAutoBackup(t.ID)
		if !autoBackupDue(now, last, have, atStart) {
			continue
		}
		done, ok := sv.startJob(t.ID)
		if !ok {
			continue // the next run tries again
		}
		b, gone, err := sv.autoBackupTenant(t.ID, now, keep)
		done()
		switch {
		case errors.Is(err, store.ErrNoTenantFile), errors.Is(err, store.ErrTenantArchived): // archived meanwhile
		case err != nil:
			res.errs = append(res.errs, fmt.Errorf("tenant %d: %w", t.ID, err))
		case b == "":
			res.unchanged++
		default:
			res.done = append(res.done, t.Name)
			res.pruned += gone
		}
	}
	if len(res.done) > 0 {
		names := make([]lang.Arg, len(res.done))
		for i, n := range res.done {
			names[i] = lang.QuoteArg(n)
		}
		if err := sv.accounts().Update(func(tx store.AccountTx) error {
			return accounts.Actor{Now: now}.Log(tx, "backup", lang.T(lang.Default, "audit.object.tenants"),
				lang.NewMsg("audit.backup_auto_tenants", "n", len(res.done), "names", lang.ListArg(names)))
		}); err != nil {
			res.errs = append(res.errs, err)
		}
	}
	return res
}

// autoBackupTenant backs up tenant n if it has changed since its newest
// automatic backup, prunes beyond keep and writes the entry into its audit
// log. It returns the name of the new backup ("" if unchanged) and the
// number of backups deleted.
func (sv *Server) autoBackupTenant(n int64, now time.Time, keep int) (string, int, error) {
	changed, err := sv.tenants.ChangedSinceAutoBackup(n, backupNeutral...)
	if err != nil || !changed {
		return "", 0, err
	}
	b, err := sv.tenants.Backup(n, true, now)
	if err != nil {
		return "", 0, err
	}
	gone, pruneErr := sv.tenants.PruneAutoBackups(n, keep)
	parts := []lang.Msg{lang.NewMsg("audit.backup_auto", "kb", kb(b.Size))}
	if len(gone) > 0 {
		parts = append(parts, lang.NewMsg("audit.backup_pruned", "n", len(gone), "keep", keep))
	}
	err = sv.tenantData(n).Update(func(tx store.DataTx) error {
		return accounts.Actor{Now: now}.Log(tx, "backup", b.Name, accounts.AuditDetails(parts))
	})
	if pruneErr != nil {
		err = pruneErr
	}
	return b.Name, len(gone), err
}

// WatchBackups starts the automatic backup with keep automatic backups
// kept (-backup-keep): at once in the background, then every hour a look
// whether one is due. In multi-tenant mode the central file and every
// changed tenant (autoBackupTenants), each with keep automatic backups.
func (sv *Server) WatchBackups(keep int) {
	run := func(atStart bool) {
		now := time.Now()
		path, gone, err := sv.autoBackup(now, keep, atStart)
		if path != "" {
			oplog.BackupDone.Log("path", path)
		}
		if len(gone) > 0 {
			oplog.BackupPruned.Log("n", len(gone), "keep", keep)
		}
		if err != nil {
			oplog.BackupFailed.Log("error", err)
		}
		if !sv.Multi() {
			return
		}
		res := sv.autoBackupTenants(now, keep, atStart)
		if len(res.done) > 0 || res.unchanged > 0 {
			oplog.TenantBackups.Log("n", len(res.done), "unchanged", res.unchanged)
		}
		if res.pruned > 0 {
			oplog.BackupPruned.Log("n", res.pruned, "keep", keep)
		}
		for _, err := range res.errs {
			oplog.BackupFailed.Log("error", err)
		}
	}
	go func() { // in the background, so that a large database does not delay the start
		run(true)
		for range time.Tick(backupCheck) {
			run(false)
		}
	}()
}
