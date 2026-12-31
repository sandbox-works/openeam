package store_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// schema8File writes a database with schema 8 from the dump in
// testdata/upgrade (as written by the program before migration 0009) and
// returns the number of rows per table.
func schema8File(t *testing.T, path string) map[string]int {
	t.Helper()
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	dump, err := os.ReadFile(testkit.Path(t, "testdata", "upgrade", "schema8-nordwind.sql"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
	for _, m := range ms[:8] {
		qs = append(qs, m.SQL, fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 'x')`, m.Version))
	}
	for _, q := range append(qs, string(dump)) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return rowsOf(t, path)
}

// rowsOf opens the file directly and counts the rows of every table, plus
// the schema version under "schema" and the integrity check under "ok".
func rowsOf(t *testing.T, path string) map[string]int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	out := map[string]int{}
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	for _, n := range tables {
		var c int
		db.QueryRow(`SELECT COUNT(*) FROM "` + n + `"`).Scan(&c)
		out[n] = c
	}
	var v int
	db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v)
	out["schema"] = v
	var check string
	db.QueryRow(`PRAGMA integrity_check`).Scan(&check)
	if check == "ok" {
		out["ok"] = 1
	}
	return out
}

func sameRows(t *testing.T, what string, got, want map[string]int) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d tables, expected %d", what, len(got), len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s %d, expected %d", what, k, got[k], v)
		}
	}
}

// TestBackupBeforeMigration: upgrading the Nordwind database with schema 8
// from testdata/upgrade first copies it, unchanged, to
// backups/openeam-vor-schema-<new>-….db; a new or current database gets no
// such backup.
func TestBackupBeforeMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, store.DBFileName)
	before := schema8File(t, path)
	if before["schema"] != 8 || before["ok"] != 1 || before["elements"] == 0 {
		t.Fatalf("fixture %v", before)
	}
	repo, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	backup, from, to := repo.MigrationBackup()
	latest := store.LatestSchema()
	if from != 8 || to != latest {
		t.Errorf("upgrade %d → %d", from, to)
	}
	want := fmt.Sprintf("openeam-vor-schema-%d-", latest)
	if filepath.Dir(backup) != filepath.Join(dir, store.BackupDirName) || !strings.HasPrefix(filepath.Base(backup), want) {
		t.Errorf("backup %s, expected %s/%s…", backup, store.BackupDirName, want)
	}
	if v, _ := repo.SchemaVersion(); v != latest {
		t.Errorf("schema %d after opening", v)
	}
	repo.Close()
	sameRows(t, "backup", rowsOf(t, backup), before)
	if info, err := os.Stat(backup); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("backup mode %v %v", info, err)
	}

	// opening again: nothing to upgrade, no further backup
	repo, err = store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if p, _, _ := repo.MigrationBackup(); p != "" {
		t.Errorf("second opening made backup %s", p)
	}
	repo.Close()
	if es, _ := os.ReadDir(filepath.Join(dir, store.BackupDirName)); len(es) != 1 {
		t.Errorf("%d backups", len(es))
	}

	// a new database: no backup and no backup folder
	fresh := filepath.Join(t.TempDir(), store.DBFileName)
	repo, err = store.OpenSQLite(fresh)
	if err != nil {
		t.Fatal(err)
	}
	repo.Close()
	if p, _, _ := repo.MigrationBackup(); p != "" || store.FileExists(filepath.Join(filepath.Dir(fresh), store.BackupDirName)) {
		t.Errorf("new database: backup %q", p)
	}
}

// TestFullDriveBlocksUpgrade: if the backup before the upgrade does not fit
// on the drive, the program does not start; the database stays exactly as it
// was (schema 8, same rows, intact, no journal) and no half backup remains.
func TestFullDriveBlocksUpgrade(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, store.DBFileName)
	before := schema8File(t, path)
	undo := store.FullDriveAfter(64 << 10)
	defer undo()
	repo, err := store.OpenSQLite(path)
	if err == nil {
		repo.Close()
		t.Fatal("started although the backup failed")
	}
	msg := err.Error()
	for _, w := range []string{"keine Sicherung", "Schemastand 8", "no space left on device", "unverändert"} {
		if !strings.Contains(msg, w) {
			t.Errorf("message without %q: %s", w, msg)
		}
	}
	sameRows(t, "database", rowsOf(t, path), before)
	if es, _ := os.ReadDir(filepath.Join(dir, store.BackupDirName)); len(es) != 0 {
		t.Errorf("half backup left: %v", es)
	}
	for _, f := range []string{"-journal", "-wal"} {
		if store.FileExists(path + f) {
			t.Errorf("%s left", f)
		}
	}
	// with room again the same database upgrades normally
	undo()
	repo, err = store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	if p, _, _ := repo.MigrationBackup(); p == "" {
		t.Error("no backup on the second try")
	}
}
