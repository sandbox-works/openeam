package store_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

var restoreDay = time.Date(2026, 11, 13, 10, 15, 0, 0, time.Local)

// nordwindDB writes the full Nordwind data to dir/data/openeam.db and
// returns its path (database closed).
func nordwindDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data", store.DBFileName)
	r, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	testkit.FullImportInto(t, r)
	r.Close()
	return path
}

// TestBackupFile (-backup): a backup by hand in the backup folder, also
// while the database is open; an old database is copied, not upgraded.
func TestBackupFile(t *testing.T) {
	path := nordwindDB(t)
	r, err := store.OpenSQLite(path) // as if the program were running
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, err := store.BackupFile(path, restoreDay)
	if err != nil {
		t.Fatal(err)
	}
	if b.Path != filepath.Join(filepath.Dir(path), "backups", "openeam-2026-11-13-1015.db") || b.Elements != 41 || b.Relations != 69 || b.Schema != store.LatestSchema() || b.Size == 0 {
		t.Errorf("backup %+v", b)
	}
	if _, err := store.BackupFile(filepath.Join(t.TempDir(), "none.db"), restoreDay); err == nil || store.FileExists(filepath.Join(t.TempDir(), "none.db")) {
		t.Errorf("missing database: %v", err)
	}
	// schema 8: copied as it is, the database stays at 8
	old := filepath.Join(t.TempDir(), store.DBFileName)
	before := schema8File(t, old)
	b, err = store.BackupFile(old, restoreDay)
	if err != nil || b.Schema != 8 {
		t.Fatalf("schema 8: %+v %v", b, err)
	}
	sameRows(t, "database after -backup", rowsOf(t, old), before)
}

// TestRunLock: only one program per database; the lock goes with Close.
func TestRunLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), store.DBFileName)
	l, err := store.LockRunning(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.LockRunning(path); !errors.Is(err, store.ErrRunning) || !strings.Contains(err.Error(), "läuft schon") {
		t.Errorf("second lock: %v", err)
	}
	l.Close()
	l, err = store.LockRunning(path)
	if err != nil {
		t.Errorf("after Close: %v", err)
	} else {
		l.Close()
	}
}

// TestRestore (-restore): checks the backup, keeps the current database
// as openeam-ersetzt-…, puts the backup in place; refuses while the
// program is running and leaves everything as it was.
func TestRestore(t *testing.T) {
	path := nordwindDB(t)
	b, err := store.BackupFile(path, restoreDay)
	if err != nil {
		t.Fatal(err)
	}
	// change the database after the backup
	r, _ := store.OpenSQLite(path)
	testkit.Update(t, r, func(tx store.Tx) error { return tx.Reset() })
	r.Close()
	changed := rowsOf(t, path)
	if changed["elements"] != 0 {
		t.Fatalf("reset: %v", changed)
	}

	// running: refused, nothing changed
	l, err := store.LockRunning(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Restore(b.Path, path, restoreDay); !errors.Is(err, store.ErrRunning) {
		t.Errorf("while running: %v", err)
	}
	l.Close()
	sameRows(t, "after refusal", rowsOf(t, path), changed)

	res, err := store.Restore(b.Path, path, restoreDay)
	if err != nil {
		t.Fatal(err)
	}
	if res.Restored.Elements != 41 || res.Restored.Path != path || filepath.Base(res.Replaced) != "openeam-ersetzt-2026-11-13-1015.db" {
		t.Errorf("result %+v", res)
	}
	if got := rowsOf(t, path); got["elements"] != 41 || got["relations"] != 69 || got["ok"] != 1 {
		t.Errorf("restored %v", got)
	}
	sameRows(t, "replaced", rowsOf(t, res.Replaced), changed)
	if store.FileExists(path + ".restore") {
		t.Error("temporary file left")
	}
	// the program opens it normally
	r, err = store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if els, _, _ := testkit.Counts(t, r); els != 41 {
		t.Errorf("after opening: %d elements", els)
	}
	r.Close()
}

// TestRestoreChecks: damaged, foreign, newer, the database itself and a
// journal from an interrupted run are refused; the database stays.
func TestRestoreChecks(t *testing.T) {
	path := nordwindDB(t)
	before := rowsOf(t, path)
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o600)
		return p
	}
	good, _ := os.ReadFile(path)
	damaged := append([]byte(nil), good...)
	for i := 8192; i < 16384 && i < len(damaged); i++ {
		damaged[i] = 0xA5
	}
	newer := write("newer.db", good)
	db, _ := sql.Open("sqlite", "file:"+filepath.ToSlash(newer))
	db.Exec(`INSERT INTO schema_migrations VALUES (99, 'x')`)
	db.Close()
	foreign := filepath.Join(dir, "foreign.db")
	db, _ = sql.Open("sqlite", "file:"+filepath.ToSlash(foreign))
	db.Exec(`CREATE TABLE notes (x)`)
	db.Close()
	for _, c := range []struct{ name, file, want string }{
		{"missing", filepath.Join(dir, "none.db"), "nicht lesbar"},
		{"text file", write("notes.txt", []byte("not a database")), "openeam.db"},
		{"damaged", write("damaged.db", damaged), "Nichts zurückgespielt"},
		{"newer", newer, "Schemastand 99"},
		{"foreign", foreign, "keine Datenbank von OpenEAM"},
		{"itself", path, "die Datenbank selbst"},
		{"folder", dir, "keine Datei"},
	} {
		_, err := store.Restore(c.file, path, restoreDay)
		if err == nil {
			t.Errorf("%s: restored", c.name)
		}
		if c.name != "text file" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, expected %q", c.name, err, c.want)
		}
	}
	b, _ := store.BackupFile(path, restoreDay)
	os.WriteFile(path+"-journal", []byte("x"), 0o600)
	if _, err := store.Restore(b.Path, path, restoreDay); err == nil || !strings.Contains(err.Error(), "abgebrochenen Lauf") {
		t.Errorf("journal: %v", err)
	}
	os.Remove(path + "-journal")
	sameRows(t, "database", rowsOf(t, path), before)
	if es, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "backups", "openeam-ersetzt-*")); len(es) != 0 {
		t.Errorf("replaced copies after refusals: %v", es)
	}
}

// TestRestoreFullDrive: if the copy fails, the current database stays.
func TestRestoreFullDrive(t *testing.T) {
	path := nordwindDB(t)
	b, err := store.BackupFile(path, restoreDay)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := store.OpenSQLite(path)
	testkit.Update(t, r, func(tx store.Tx) error { return tx.Reset() })
	r.Close()
	before := rowsOf(t, path)
	undo := store.FullDriveAfter(4096)
	_, err = store.Restore(b.Path, path, restoreDay)
	undo()
	if err == nil || !strings.Contains(err.Error(), "no space left on device") {
		t.Errorf("full drive: %v", err)
	}
	sameRows(t, "database", rowsOf(t, path), before)
	if store.FileExists(path+".restore") || store.FileExists(path+"-journal") {
		t.Error("half files left")
	}
}

// TestRestoreOlderSchema: a backup with schema 8 is restored as it is and
// upgraded at the next opening, with a backup before.
func TestRestoreOlderSchema(t *testing.T) {
	path := nordwindDB(t)
	old := filepath.Join(t.TempDir(), "alt.db")
	schema8File(t, old)
	res, err := store.Restore(old, path, restoreDay)
	if err != nil || res.Restored.Schema != 8 {
		t.Fatalf("%+v %v", res, err)
	}
	r, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if p, from, _ := r.MigrationBackup(); p == "" || from != 8 {
		t.Errorf("upgrade: %s %d", p, from)
	}
}
