package store

// Backup and restore of one tenant while the program runs: every tenant has
// its own backup folder (TenantBackupDir); a backup is a consistent copy of
// its data file only (VACUUM INTO over a read-only connection of its own, the
// pool is not touched and nothing is upgraded); a restore takes only a backup
// from that folder, checks it (integrity, role "tenant" with exactly this
// number, schema not newer than the program) and swaps the file under the
// entry of the tenant in the pool, keeping the file replaced.

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// Errors of the tenant backups. The server answers them with general texts
// without paths, numbers or names.
var (
	// ErrNoTenantFile: the tenant has no data file of SQLite (no file yet,
	// or the JSON store of the tests).
	ErrNoTenantFile = errors.New("store: tenant has no data file")
	// ErrBackupUnknown: the name is not a backup in the folder of the tenant.
	ErrBackupUnknown = errors.New("store: no such backup of the tenant")
	// ErrBackupDamaged: the backup cannot be read or is damaged.
	ErrBackupDamaged = errors.New("store: backup damaged")
	// ErrBackupWrongTenant: the backup is no data file of this tenant.
	ErrBackupWrongTenant = errors.New("store: backup of another file")
	// ErrBackupNewer: the backup has a newer schema than the program.
	ErrBackupNewer = errors.New("store: backup newer than the program")
	// ErrTenantBusy: transactions of the tenant did not end in time.
	ErrTenantBusy = errors.New("store: tenant busy")
)

// tenantBackupFormat is the name of the backup folder of a tenant below the
// backup folder of the installation.
const tenantBackupFormat = "tenant-%06d"

// TenantBackupDir returns the backup folder of tenant n:
// dir/backups/tenant-000001. Like TenantPath, it is the only place that builds
// such a path; names or other input never go into it.
func TenantBackupDir(dir string, n int64) (string, error) {
	if n <= 0 || n > MaxTenant {
		return "", errors.New("store: tenant number out of range")
	}
	return filepath.Join(dir, BackupDirName, fmt.Sprintf(tenantBackupFormat, n)), nil
}

// tenantRootOf returns the data folder of a data file at path (from
// TenantPath: dir/tenants/000001.db).
func tenantRootOf(path string) string { return filepath.Dir(filepath.Dir(path)) }

// TenantBackup is a backup of a tenant in its folder.
type TenantBackup struct {
	Name string    `json:"name"`
	Kind string    `json:"kind"` // BackupManual, BackupAuto, BackupBefore, BackupReplaced, BackupReset, BackupArchive
	At   time.Time `json:"at"`   // time of the file
	Size int64     `json:"size"`
}

// Kinds of backups in TenantBackup.Kind.
const (
	BackupManual   = "manual"
	BackupAuto     = "auto"
	BackupBefore   = "before_migration"
	BackupReplaced = "replaced"
	BackupReset    = "before_reset"
	BackupArchive  = "before_archive"
)

// backupKind returns the kind of a backup file by the start of its name.
func backupKind(name string) string {
	switch {
	case autoName.MatchString(name):
		return BackupAuto
	case strings.HasPrefix(name, "openeam-vor-schema-"):
		return BackupBefore
	case strings.HasPrefix(name, replacedPrefix):
		return BackupReplaced
	case strings.HasPrefix(name, resetPrefix):
		return BackupReset
	case strings.HasPrefix(name, archivePrefix):
		return BackupArchive
	}
	return BackupManual
}

// tenantFile returns the path of the data file of tenant n and
// ErrNoTenantFile if there is no such file.
func (p *TenantFiles) tenantFile(n int64) (string, error) {
	path, err := TenantPath(p.dir, n)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return "", ErrNoTenantFile
	}
	return path, nil
}

// readOnly opens a database file only for reading.
func readOnly(path string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=busy_timeout(5000)")
}

// Backup writes a backup of the data file of tenant n into its backup
// folder, by hand or (auto) as an automatic one. It neither opens the file
// in the pool nor upgrades it; a file the pool has locked can be backed up
// too. It returns the new file with its size.
func (p *TenantFiles) Backup(n int64, auto bool, now time.Time) (TenantBackup, error) {
	path, err := p.tenantFile(n)
	if err != nil {
		return TenantBackup{}, err
	}
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return TenantBackup{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return TenantBackup{}, err
	}
	db, err := readOnly(path)
	if err != nil {
		return TenantBackup{}, err
	}
	defer db.Close()
	prefix := manualPrefix
	if auto {
		prefix = autoPrefix
	}
	target := backupName(dir, prefix, now)
	if _, err := db.Exec(`VACUUM INTO ?`, target); err != nil {
		os.Remove(target)
		return TenantBackup{}, err
	}
	b := TenantBackup{Name: filepath.Base(target), Kind: backupKind(filepath.Base(target)), At: now}
	if fi, err := os.Stat(target); err == nil {
		b.Size, b.At = fi.Size(), fi.ModTime()
	}
	return b, nil
}

// Backups returns the backups of tenant n, newest first; none if the
// folder does not exist. Only files ending in .db are listed.
func (p *TenantFiles) Backups(n int64) ([]TenantBackup, error) {
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return nil, err
	}
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []TenantBackup{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []TenantBackup{}
	for _, e := range es {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, TenantBackup{Name: e.Name(), Kind: backupKind(e.Name()), At: fi.ModTime(), Size: fi.Size()})
	}
	slices.SortStableFunc(out, func(a, b TenantBackup) int {
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		return strings.Compare(b.Name, a.Name)
	})
	return out, nil
}

// PruneAutoBackups deletes the oldest automatic backups of tenant n beyond
// keep (other backups stay).
func (p *TenantFiles) PruneAutoBackups(n int64, keep int) ([]string, error) {
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return nil, err
	}
	return PruneAutoBackups(dir, keep)
}

// LastAutoBackup returns the time of the newest automatic backup of tenant n.
func (p *TenantFiles) LastAutoBackup(n int64) (time.Time, bool) {
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return time.Time{}, false
	}
	return LastAutoBackup(dir)
}

// changeMark returns the mark of the changes in a data file: the highest
// number of an entry in its audit log, entries of the kinds ignore left out.
// Every change of the landscape writes an entry; opening, upgrading and the
// mirror of the members write none, so the mark does not move with them
// (unlike the time of the file).
func changeMark(path string, ignore []string) (int64, error) {
	db, err := readOnly(path)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	q := `SELECT COALESCE(MAX(seq), 0) FROM audit_log`
	args := []any{}
	if len(ignore) > 0 {
		q += ` WHERE action NOT IN (?` + strings.Repeat(`, ?`, len(ignore)-1) + `)`
		for _, a := range ignore {
			args = append(args, a)
		}
	}
	var m int64
	err = db.QueryRow(q, args...).Scan(&m)
	return m, err
}

// ChangedSinceAutoBackup says whether the landscape of tenant n has changed
// since its newest automatic backup: true without such a backup, otherwise
// when the mark of the changes (changeMark, entries of the kinds ignore left
// out) differs from that in the backup. ErrNoTenantFile if the tenant has no
// data file.
func (p *TenantFiles) ChangedSinceAutoBackup(n int64, ignore ...string) (bool, error) {
	path, err := p.tenantFile(n)
	if err != nil {
		return false, err
	}
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return false, err
	}
	files, err := autoBackups(dir)
	if err != nil || len(files) == 0 {
		return true, err
	}
	now, err := changeMark(path, ignore)
	if err != nil {
		return false, err
	}
	then, err := changeMark(filepath.Join(dir, files[len(files)-1].name), ignore)
	if err != nil {
		return true, nil // an unreadable backup is no backup
	}
	return now != then, nil
}

// checkTenantBackup checks the backup name of tenant n before a restore:
// a file of the backup folder of n (never a path), readable and intact
// (integrity_check), the data file of exactly tenant n, schema not newer
// than the program.
func (p *TenantFiles) checkTenantBackup(n int64, name string) (string, BackupInfo, error) {
	list, err := p.Backups(n)
	if err != nil {
		return "", BackupInfo{}, err
	}
	if name != filepath.Base(name) || !slices.ContainsFunc(list, func(b TenantBackup) bool { return b.Name == name }) {
		return "", BackupInfo{}, ErrBackupUnknown
	}
	dir, _ := TenantBackupDir(p.dir, n)
	path := filepath.Join(dir, name)
	info, err := inspect(path)
	switch {
	case info.Schema > LatestSchema():
		return "", info, ErrBackupNewer
	case err != nil:
		return "", info, fmt.Errorf("%w: %v", ErrBackupDamaged, err)
	}
	db, err := readOnly(path)
	if err != nil {
		return "", info, fmt.Errorf("%w: %v", ErrBackupDamaged, err)
	}
	defer db.Close()
	var kind string
	var tenant int64
	if err := db.QueryRow(`SELECT kind, tenant_id FROM file_role`).Scan(&kind, &tenant); err != nil || kind != model.FileTenant || tenant != n {
		return "", info, ErrBackupWrongTenant
	}
	return path, info, nil
}

// RestoreWait is the most time a restore waits for running transactions of
// the tenant before it gives up with ErrTenantBusy.
const RestoreWait = 10 * time.Second

// Restore puts the backup name of tenant n in place of its data file while
// the program runs. The backup is checked first (checkTenantBackup). Then
// new transactions of n wait, running ones get up to wait to end
// (otherwise ErrTenantBusy, nothing changed), the file is closed, kept as
// openeam-ersetzt-….db in the backup folder of n (never deleted), the backup
// is copied next to it and renamed into its place. A lock of the tenant
// after a failed opening ends; the next transaction opens the file again,
// upgrades an older schema (with a backup before) and writes the mirror of
// the members. Other tenants go on all the time.
func (p *TenantFiles) Restore(n int64, name string, now time.Time, wait time.Duration) (RestoreResult, error) {
	var res RestoreResult
	if p.Retired(n) {
		return res, archivedErr()
	}
	src, info, err := p.checkTenantBackup(n, name)
	if err != nil {
		return res, err
	}
	path, err := TenantPath(p.dir, n)
	if err != nil {
		return res, err
	}
	dir, _ := TenantBackupDir(p.dir, n)
	err = p.replaceFile(n, wait, func() error {
		if FileExists(path) {
			res.Replaced = backupName(dir, replacedPrefix, now)
			if err := copyFile(path, res.Replaced); err != nil {
				res.Replaced = ""
				return err
			}
		}
		return putInPlace(src, path)
	})
	if err != nil {
		return RestoreResult{}, err
	}
	info.Path = path
	res.Restored = info
	return res, nil
}

// replaceFile runs swap while tenant n is closed and no transaction runs on
// it (restore, reset): new transactions of n wait, running ones get up to
// wait to end (otherwise ErrTenantBusy and swap does not run), the file is
// closed, and a journal next to it stops everything. After a successful
// swap a lock of the tenant after a failed opening ends; the next
// transaction opens the file again, upgrades an older schema (with a
// backup before) and writes the mirror of the members. Only one
// replacement of a tenant runs at a time; other tenants go on.
func (p *TenantFiles) replaceFile(n int64, wait time.Duration, swap func() error) error {
	path, err := TenantPath(p.dir, n)
	if err != nil {
		return err
	}
	p.mu.Lock()
	for p.swap[n] != nil { // one replacement of a tenant at a time
		ch := p.swap[n]
		p.mu.Unlock()
		<-ch
		p.mu.Lock()
	}
	if p.closed {
		p.mu.Unlock()
		return ErrPoolClosed
	}
	done := make(chan struct{})
	p.swap[n] = done
	defer func() {
		p.mu.Lock()
		delete(p.swap, n)
		close(done)
		p.mu.Unlock()
	}()
	deadline := time.Now().Add(wait)
	timer := time.AfterFunc(wait, func() { p.mu.Lock(); p.idle.Broadcast(); p.mu.Unlock() })
	defer timer.Stop()
	for f := p.files[n]; f != nil && f.refs > 0; f = p.files[n] {
		if !time.Now().Before(deadline) {
			p.mu.Unlock()
			return ErrTenantBusy
		}
		p.idle.Wait()
	}
	if f := p.files[n]; f != nil {
		if f.r != nil {
			closeRepo(f.r)
		}
		delete(p.files, n)
	}
	p.mu.Unlock()

	for _, j := range []string{"-journal", "-wal"} {
		if FileExists(path + j) {
			return fmt.Errorf("%w: journal next to the file", ErrTenantBusy)
		}
	}
	if err := swap(); err != nil {
		return err
	}
	p.mu.Lock()
	delete(p.broken, n)
	p.mu.Unlock()
	return nil
}

// ResetResult is the result of a reset: the backup made before (empty if
// the tenant had no file yet).
type ResetResult struct {
	Backup TenantBackup `json:"backup"`
}

// resetPrefix starts the name of the backup made before a reset.
const resetPrefix = "openeam-vor-zuruecksetzen-"

// resetSuffix is the end of the name of a new data file being built next to
// the file of the tenant (reset).
const resetSuffix = ".reset"

// ErrResetBackup: the backup before a reset failed; nothing was changed.
var ErrResetBackup = errors.New("store: backup before the reset failed")

// Reset replaces the data file of tenant n by a new one while the program
// runs: empty with the current schema, or a fresh copy of template
// (CopyTemplate: no accounts, audit log empty). The new file is built first
// next to the old one; then, with the tenant closed (replaceFile), the old
// file is copied into the backup folder of n as openeam-vor-zuruecksetzen-….db
// and only after that copy succeeded is the new file put into its place
// (putInPlace). If the backup fails (ErrResetBackup) the old file stays
// untouched, byte for byte. The members are kept in the central file; the
// mirror is written at the next opening.
func (p *TenantFiles) Reset(n int64, template string, now time.Time, wait time.Duration) (ResetResult, error) {
	var res ResetResult
	if p.Retired(n) {
		return res, archivedErr()
	}
	path, err := TenantPath(p.dir, n)
	if err != nil {
		return res, err
	}
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return res, err
	}
	tmp := path + resetSuffix
	os.Remove(tmp)
	defer os.Remove(tmp)
	if template != "" {
		if !slices.Contains(p.Templates(), template) {
			return res, lang.NewError("err.store.template_name", "name", template)
		}
		src, err := TemplatePath(p.dir, template)
		if err != nil {
			return res, err
		}
		if err := CopyTemplate(src, tmp, n); err != nil {
			return res, err
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(tmp), 0o755); err != nil {
			return res, err
		}
		r, err := OpenTenant(tmp, n)
		if err != nil {
			return res, err
		}
		r.Close()
	}
	err = p.replaceFile(n, wait, func() error {
		if FileExists(path) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("%w: %v", ErrResetBackup, err)
			}
			target := backupName(dir, resetPrefix, now)
			if err := copyFile(path, target); err != nil {
				return fmt.Errorf("%w: %v", ErrResetBackup, err)
			}
			res.Backup = TenantBackup{Name: filepath.Base(target), Kind: backupKind(filepath.Base(target)), At: now}
			if fi, err := os.Stat(target); err == nil {
				res.Backup.Size, res.Backup.At = fi.Size(), fi.ModTime()
			}
		}
		return putInPlace(tmp, path) // the one rename of a file in its folder (TestNeverMovesFolders)
	})
	if err != nil {
		return ResetResult{}, err
	}
	return res, nil
}

// HasFile says whether tenant n has a data file (a new tenant without
// template has none until its first opening).
func (p *TenantFiles) HasFile(n int64) bool {
	_, err := p.tenantFile(n)
	return err == nil
}

// ExportDirName is the folder of the bulk exports in the data folder.
const ExportDirName = "exports"

// ExportDir returns the folder of the bulk exports of all tenants: exports
// in the data folder, next to the central file. Only the administration of
// the program writes there; only PruneExports removes the oldest of them.
func (p *TenantFiles) ExportDir() string { return filepath.Join(p.dir, ExportDirName) }
