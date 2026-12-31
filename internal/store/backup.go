package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/sandbox-works/openeam/lang"
)

// Opening the database and backup.

// DBFileName is the database file.
const DBFileName = "openeam.db"

// HasDB reports whether dir holds a database (DBFileName).
func HasDB(dir string) bool { return FileExists(filepath.Join(dir, DBFileName)) }

// FileExists reports whether the file exists.
func FileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// ---------------------------------------------------------------------------
// Backup: consistent copy of the database while running
// ---------------------------------------------------------------------------

// Kinds of backups, told apart by the start of the file name: by hand (button,
// -backup) and before a migration the program never deletes; only automatic
// ones (autoName) are pruned.
const (
	manualPrefix = "openeam-"
	beforePrefix = "openeam-vor-schema-%d-" // before upgrading to schema %d
	autoPrefix   = "openeam-auto-"          // daily, pruned after -backup-keep
)

// autoName matches automatic backups only; time and counter from the name.
var autoName = regexp.MustCompile(`^openeam-auto-(\d{4}-\d{2}-\d{2}-\d{4})(?:-(\d+))?\.db$`)

// backupName returns a free file name dir/<prefix>YYYY-MM-DD-HHMM.db,
// with -2, -3 … if it exists.
func backupName(dir, prefix string, now time.Time) string {
	base := filepath.Join(dir, prefix+now.Format("2006-01-02-1504"))
	target := base + ".db"
	for i := 2; FileExists(target); i++ {
		target = fmt.Sprintf("%s-%d.db", base, i)
	}
	return target
}

// backupFile is a file being written as a backup.
type backupFile interface {
	io.Writer
	Sync() error
	Close() error
}

// createBackupFile creates a new backup file, readable only by the owner
// (it holds password hashes). Tests replace it to simulate a full drive.
var createBackupFile = func(p string) (backupFile, error) {
	return os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

// copyFile copies src to the new file dst and writes it to disk. If
// anything fails, dst is removed again: no half backup stays behind.
func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := createBackupFile(dst)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			out.Close()
			os.Remove(dst)
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

// backupBeforeMigration copies the database file before upgrading from schema
// have to want. In single mode and for the central file the program is not
// serving yet; a tenant data file is opened by the pool while the server runs,
// but nothing else uses that file before the opening has ended (other requests
// for the tenant wait for it). The transaction keeps other processes from
// writing during the copy. A failed opening locks the tenant until the next
// start, so the backup is made at most once per start (TenantFiles).
func (r *SQLiteRepo) backupBeforeMigration(have, want int, now time.Time) (string, error) {
	dir := r.BackupDir()
	if r.backups != "" {
		dir = r.backups
	}
	fail := func(err error) error {
		return lang.WrapError(err, "err.store.backup_before_migration", "have", have, "want", want, "dir", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fail(err)
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return "", fail(err)
	}
	defer tx.Rollback()
	target := backupName(dir, fmt.Sprintf(beforePrefix, want), now)
	if err := copyFile(r.path, target); err != nil {
		return "", fail(err)
	}
	return target, nil
}

// MigrationBackup returns the backup made before the upgrade at opening,
// with the schema versions before and after; empty if nothing was upgraded.
func (r *SQLiteRepo) MigrationBackup() (path string, from, to int) {
	return r.upgrade.backup, r.upgrade.from, r.upgrade.to
}

// Backup writes a copy to dir/openeam-YYYY-MM-DD-HHMM.db (by hand).
func (r *SQLiteRepo) Backup(dir string, now time.Time) (string, error) {
	return r.backupInto(dir, manualPrefix, now)
}

// AutoBackup writes an automatic backup openeam-auto-YYYY-MM-DD-HHMM.db to the
// backup folder.
func (r *SQLiteRepo) AutoBackup(now time.Time) (string, error) {
	return r.backupInto(r.BackupDir(), autoPrefix, now)
}

// backupInto writes a consistent copy while running (VACUUM INTO).
func (r *SQLiteRepo) backupInto(dir, prefix string, now time.Time) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	target := backupName(dir, prefix, now)
	if _, err := r.DB.Exec(`VACUUM INTO ?`, target); err != nil {
		return "", err
	}
	return target, nil
}

// autoFile is an automatic backup with the time from its name.
type autoFile struct {
	name string
	at   time.Time
	n    int
}

// autoBackups returns the automatic backups in dir, oldest first. Other
// files are never listed.
func autoBackups(dir string) ([]autoFile, error) {
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []autoFile
	for _, e := range es {
		m := autoName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		at, err := time.ParseInLocation("2006-01-02-1504", m[1], time.Local)
		if err != nil {
			continue
		}
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		out = append(out, autoFile{e.Name(), at, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].at.Equal(out[j].at) {
			return out[i].at.Before(out[j].at)
		}
		return out[i].n < out[j].n
	})
	return out, nil
}

// LastAutoBackup returns the time of the newest automatic backup in dir.
func LastAutoBackup(dir string) (time.Time, bool) {
	bs, err := autoBackups(dir)
	if err != nil || len(bs) == 0 {
		return time.Time{}, false
	}
	return bs[len(bs)-1].at, true
}

// PruneAutoBackups deletes the oldest automatic backups in dir so that keep
// remain, and returns the deleted names. Backups by hand, before a migration
// or replaced by a restore are never touched.
func PruneAutoBackups(dir string, keep int) ([]string, error) {
	bs, err := autoBackups(dir)
	if err != nil || len(bs) <= keep {
		return nil, err
	}
	var gone []string
	for _, b := range bs[:len(bs)-keep] {
		if err := os.Remove(filepath.Join(dir, b.name)); err != nil {
			return gone, err
		}
		gone = append(gone, b.name)
	}
	return gone, nil
}

// BackupDirName is the folder for backups next to the database.
const BackupDirName = "backups"

// BackupDir returns the folder for backups next to the database.
func (r *SQLiteRepo) BackupDir() string {
	return filepath.Join(filepath.Dir(r.path), BackupDirName)
}
