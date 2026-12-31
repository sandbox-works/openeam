package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/lang"
)

// Backup from the command line, restore and the lock of the running program.

// replacedPrefix names the database replaced by a restore; never deleted.
const replacedPrefix = "openeam-ersetzt-"

// ErrRunning: the program is running with this database.
var ErrRunning = errors.New("program running")

// RunLock is held by the running program for its database, so that
// -restore does not replace the file under it and a second program does
// not start on the same database. The operating system releases it when
// the program ends, also after a crash.
type RunLock struct{ db *sql.DB }

// lockPath returns the lock file next to the database.
func lockPath(dbPath string) string { return dbPath + ".lock" }

// openLock opens the lock file as a small SQLite database: SQLite locks
// files the same way on every system, without a further package.
func openLock(dbPath string, exclusive bool) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(lockPath(dbPath)) + "?_pragma=journal_mode(MEMORY)&_pragma=busy_timeout(0)"
	if exclusive {
		dsn += "&_pragma=locking_mode(EXCLUSIVE)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS running (since TEXT)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`BEGIN EXCLUSIVE; COMMIT`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// LockRunning takes the lock for the database at dbPath; ErrRunning if
// another program holds it.
func LockRunning(dbPath string) (*RunLock, error) {
	db, err := openLock(dbPath, true)
	if err != nil {
		if isBusy(err) {
			return nil, lang.WrapError(ErrRunning, "err.store.running", "path", dbPath)
		}
		return nil, err
	}
	return &RunLock{db}, nil
}

// NeedsUpgrade says whether opening the file at path would upgrade an
// existing database to the schema of this program. It only reads (no new
// file, no migration, no backup); a missing or empty file and one without
// the table of the migrations need no upgrade.
func NeedsUpgrade(path string) (bool, error) {
	if !FileExists(path) {
		return false, nil
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return false, err
	}
	defer db.Close()
	var tables, have int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&tables); err != nil || tables == 0 {
		return false, err
	}
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&have); err != nil {
		return false, err
	}
	return have > 0 && have < LatestSchema(), nil
}

// Close releases the lock.
func (l *RunLock) Close() error { return l.db.Close() }

// isBusy reports a locked SQLite file.
func isBusy(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "SQLITE_BUSY") || strings.Contains(err.Error(), "database is locked"))
}

// BackupInfo describes a database file: schema version and numbers.
type BackupInfo struct {
	Path      string
	Size      int64
	Schema    int
	Elements  int
	Relations int
}

// inspect opens a database file read-only, checks it (PRAGMA
// integrity_check, a database of this program, schema not newer than the
// program) and counts elements and relations. It changes nothing.
func inspect(path string) (BackupInfo, error) {
	info := BackupInfo{Path: path}
	fi, err := os.Stat(path)
	if err != nil {
		return info, lang.WrapError(err, "err.restore.missing", "path", path)
	}
	if !fi.Mode().IsRegular() {
		return info, lang.NewError("err.restore.not_file", "path", path)
	}
	info.Size = fi.Size()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return info, err
	}
	defer db.Close()
	var check string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil {
		return info, lang.WrapError(err, "err.restore.unreadable", "path", path)
	}
	if check != "ok" {
		return info, lang.NewError("err.restore.damaged", "path", path, "detail", check)
	}
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&info.Schema); err != nil || info.Schema == 0 {
		return info, lang.NewError("err.restore.foreign", "path", path)
	}
	if latest := LatestSchema(); info.Schema > latest {
		return info, lang.NewError("err.restore.newer", "path", path, "have", info.Schema, "known", latest)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM elements`).Scan(&info.Elements); err != nil {
		return info, lang.NewError("err.restore.foreign", "path", path)
	}
	db.QueryRow(`SELECT COUNT(*) FROM relations`).Scan(&info.Relations)
	return info, nil
}

// BackupFile writes a backup of the database at dbPath to its backup
// folder (-backup). It opens the file read-only and never upgrades it, so
// it also works while the program is running; the backup counts as one by
// hand and is never deleted.
func BackupFile(dbPath string, now time.Time) (BackupInfo, error) {
	if !FileExists(dbPath) {
		return BackupInfo{}, lang.NewError("err.backup.no_database", "path", dbPath)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return BackupInfo{}, err
	}
	defer db.Close()
	dir := filepath.Join(filepath.Dir(dbPath), BackupDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return BackupInfo{}, err
	}
	target := backupName(dir, manualPrefix, now)
	if _, err := db.Exec(`VACUUM INTO ?`, target); err != nil {
		os.Remove(target)
		return BackupInfo{}, lang.WrapError(err, "err.backup.failed", "error", err.Error())
	}
	return inspect(target)
}

// RestoreResult tells what a restore did.
type RestoreResult struct {
	Restored BackupInfo // the backup now in place
	Replaced string     // where the database replaced lies; "" if there was none
}

// Restore puts the backup at the place of the database dbPath (-restore),
// only while the program is not running. It checks the backup first, keeps
// the current database as openeam-ersetzt-….db in the backup folder,
// copies the backup next to the database and only then puts it in place,
// so that a failure leaves the current database as it was. An older
// schema is upgraded at the next start (with a backup before).
func Restore(backup, dbPath string, now time.Time) (RestoreResult, error) {
	var res RestoreResult
	info, err := inspect(backup)
	if err != nil {
		return res, err
	}
	if a, b := absPath(backup), absPath(dbPath); a == b {
		return res, lang.NewError("err.restore.same", "path", backup)
	}
	lock, err := LockRunning(dbPath)
	if err != nil {
		return res, err
	}
	defer lock.Close()
	for _, f := range []string{"-journal", "-wal"} {
		if FileExists(dbPath + f) {
			return res, lang.NewError("err.restore.journal", "path", dbPath+f)
		}
	}
	dir := filepath.Join(filepath.Dir(dbPath), BackupDirName)
	if FileExists(dbPath) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return res, err
		}
		res.Replaced = backupName(dir, replacedPrefix, now)
		if err := copyFile(dbPath, res.Replaced); err != nil {
			return RestoreResult{}, lang.WrapError(err, "err.restore.keep_failed", "path", res.Replaced, "error", err.Error())
		}
	}
	if err := putInPlace(backup, dbPath); err != nil {
		return res, lang.WrapError(err, "err.restore.copy_failed", "error", err.Error())
	}
	info.Path = dbPath
	res.Restored = info
	return res, nil
}

// putInPlace copies src next to the database dbPath and only then renames
// the copy into its place (the file only, within its folder), so that a
// failure leaves dbPath as it was.
func putInPlace(src, dbPath string) error {
	tmp := dbPath + ".restore"
	os.Remove(tmp)
	if err := copyFile(src, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dbPath); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// absPath returns the cleaned absolute path (or p if that fails).
func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return filepath.Clean(a)
	}
	return p
}
