package store_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// sqlitePool returns a pool of SQLite data files in a folder of its own
// (backups need files; the JSON store has none) with tenants 1 to n
// opened once.
func sqlitePool(t *testing.T, n int64) (*store.TenantFiles, string) {
	t.Helper()
	dir := t.TempDir()
	p := store.NewTenantFiles(dir, 8, store.OpenTenantRepo, nil)
	t.Cleanup(p.Close)
	for i := int64(1); i <= n; i++ {
		if err := p.Check(i); err != nil {
			t.Fatal(err)
		}
	}
	return p, dir
}

// change stores application key with name in tenant n with an entry in its
// audit log of the kind action, like every change of the landscape.
func change(t *testing.T, p *store.TenantFiles, n int64, key, name, action string) {
	t.Helper()
	if err := p.Data(n).Update(func(tx store.DataTx) error {
		if err := tx.PutElement(&model.Element{Key: key, Type: model.TypeApplication, Attrs: map[string][]model.Value{
			model.AttrName: {{V: name, Source: model.ManualSource, At: time.Now()}},
		}}); err != nil {
			return err
		}
		return tx.AddAudit(model.AuditEntry{Time: time.Now(), Action: action, Object: key})
	}); err != nil {
		t.Fatal(err)
	}
}

// backupOf makes a backup of tenant n by hand and returns its name.
func backupOf(t *testing.T, p *store.TenantFiles, n int64, auto bool) string {
	t.Helper()
	b, err := p.Backup(n, auto, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return b.Name
}

// TestTenantBackupFolder: a backup holds the data file of its tenant only and
// lies in the folder of that tenant; the list shows only the backups of the
// tenant with their kind; a tenant without a data file has no backup.
func TestTenantBackupFolder(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	change(t, p, 1, "A-1", "Nur in Alpha", "element_created")
	change(t, p, 2, "B-1", "Nur in Beta", "element_created")
	name := backupOf(t, p, 1, false)
	auto := backupOf(t, p, 1, true)
	d1, _ := store.TenantBackupDir(dir, 1)
	if want := filepath.Join(dir, "backups", "tenant-000001"); d1 != want {
		t.Errorf("folder %s, expected %s", d1, want)
	}
	raw, err := os.ReadFile(filepath.Join(d1, name))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Nur in Alpha") || strings.Contains(string(raw), "Nur in Beta") {
		t.Error("the backup of tenant 1 does not hold exactly its data")
	}
	list, err := p.Backups(1)
	if err != nil || len(list) != 2 {
		t.Fatalf("list of tenant 1: %v %+v", err, list)
	}
	kinds := map[string]string{}
	for _, b := range list {
		kinds[b.Name] = b.Kind
		if b.Size <= 0 {
			t.Errorf("%s without size", b.Name)
		}
	}
	if kinds[name] != store.BackupManual || kinds[auto] != store.BackupAuto {
		t.Errorf("kinds %v", kinds)
	}
	if l2, _ := p.Backups(2); len(l2) != 0 {
		t.Errorf("tenant 2 has backups: %+v", l2)
	}
	if _, err := p.Backup(3, false, time.Now()); !errors.Is(err, store.ErrNoTenantFile) {
		t.Errorf("tenant without file: %v", err)
	}
	if _, err := store.TenantBackupDir(dir, 0); err == nil {
		t.Error("tenant 0 has a backup folder")
	}
}

// TestTenantRestoreChecks: a restore takes only a backup of the folder of the
// tenant, intact, of exactly this tenant and not newer than the program;
// otherwise nothing changes. A backup of tenant B put into the folder of A is
// refused.
func TestTenantRestoreChecks(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	change(t, p, 1, "A-1", "Alpha", "element_created")
	change(t, p, 2, "B-1", "Beta", "element_created")
	d1, _ := store.TenantBackupDir(dir, 1)
	d2, _ := store.TenantBackupDir(dir, 2)
	ofB := backupOf(t, p, 2, false)
	backupOf(t, p, 1, false) // the folder of A exists
	copyInto := func(src, name string) {
		t.Helper()
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d1, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copyInto(filepath.Join(d2, ofB), "openeam-von-b.db")
	if err := os.WriteFile(filepath.Join(d1, "openeam-kaputt.db"), []byte("no database"), 0o600); err != nil {
		t.Fatal(err)
	}
	copyInto(filepath.Join(d1, backupOf(t, p, 1, false)), "openeam-neuer.db")
	db, err := sql.Open("sqlite", filepath.Join(d1, "openeam-neuer.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (999, '2030-01-01')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	path1, _ := store.TenantPath(dir, 1)
	before, _ := os.ReadFile(path1)
	for name, want := range map[string]error{
		"openeam-von-b.db":            store.ErrBackupWrongTenant,
		"openeam-kaputt.db":           store.ErrBackupDamaged,
		"openeam-neuer.db":            store.ErrBackupNewer,
		"openeam-gibt-es-nicht.db":    store.ErrBackupUnknown,
		"../tenant-000002/" + ofB:     store.ErrBackupUnknown,
		"/etc/passwd":                 store.ErrBackupUnknown,
		"":                            store.ErrBackupUnknown,
		"../../tenants/000002.db":     store.ErrBackupUnknown,
		"..":                          store.ErrBackupUnknown,
		"openeam-von-b.db/../../x.db": store.ErrBackupUnknown,
	} {
		_, err := p.Restore(1, name, time.Now(), time.Second)
		if !errors.Is(err, want) {
			t.Errorf("%q: %v, expected %v", name, err, want)
		}
		if err != nil && strings.Contains(err.Error(), "Beta") {
			t.Errorf("%q: the error names the other tenant: %v", name, err)
		}
	}
	if after, _ := os.ReadFile(path1); string(after) != string(before) {
		t.Error("a refused restore changed the data file")
	}
	if nameOf(t, p, 1, "A-1") != "Alpha" || nameOf(t, p, 1, "B-1") != "" {
		t.Error("tenant 1 changed")
	}
}

// TestTenantRestoreWhileRunning: the backup replaces the file of tenant 1
// while requests to both tenants run; tenant 2 goes on without an error,
// requests to tenant 1 wait and then see the restored data; the file replaced
// stays as openeam-ersetzt-… in the folder of tenant 1. Run with -race.
func TestTenantRestoreWhileRunning(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	change(t, p, 1, "A-1", "vorher", "element_created")
	name := backupOf(t, p, 1, false)
	change(t, p, 1, "A-1", "nachher", "field_changed")
	change(t, p, 1, "A-2", "neu", "element_created")

	var stop atomic.Bool
	var wg sync.WaitGroup
	var fails atomic.Int32
	for w := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := int64(1 + w%2)
			for i := 0; !stop.Load(); i++ {
				var err error
				if i%3 == 0 {
					err = p.Data(n).Update(func(tx store.DataTx) error {
						return tx.PutElement(&model.Element{Key: "X-" + string(rune('a'+w)), Type: model.TypeApplication,
							Attrs: map[string][]model.Value{model.AttrName: {{V: "x", Source: model.ManualSource, At: time.Now()}}}})
					})
				} else {
					err = p.Data(n).View(func(tx store.DataTx) error { _, err := tx.Elements(); return err })
				}
				if err != nil {
					fails.Add(1)
					t.Errorf("tenant %d: %v", n, err)
					return
				}
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	res, err := p.Restore(1, name, time.Now(), 5*time.Second)
	time.Sleep(20 * time.Millisecond)
	stop.Store(true)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if got := nameOf(t, p, 1, "A-1"); got != "vorher" {
		t.Errorf("A-1 after the restore: %q", got)
	}
	if nameOf(t, p, 1, "A-2") != "" {
		t.Error("A-2 still there")
	}
	d1, _ := store.TenantBackupDir(dir, 1)
	if filepath.Dir(res.Replaced) != d1 || !strings.HasPrefix(filepath.Base(res.Replaced), "openeam-ersetzt-") {
		t.Fatalf("replaced file at %s", res.Replaced)
	}
	raw, err := os.ReadFile(res.Replaced)
	if err != nil || !strings.Contains(string(raw), "nachher") {
		t.Errorf("the replaced file does not hold the data before: %v", err)
	}
	if list, _ := p.Backups(1); len(list) != 2 {
		t.Errorf("backups after the restore: %+v", list)
	}
	if fails.Load() > 0 {
		t.Errorf("%d requests failed", fails.Load())
	}
}

// TestTenantRestoreBusy: a transaction of the tenant that does not end in
// time stops the restore; nothing is changed and no file is left behind.
func TestTenantRestoreBusy(t *testing.T) {
	p, dir := sqlitePool(t, 1)
	change(t, p, 1, "A-1", "vorher", "element_created")
	name := backupOf(t, p, 1, false)
	change(t, p, 1, "A-1", "nachher", "field_changed")
	hold, held := make(chan struct{}), make(chan struct{})
	go p.Data(1).View(func(store.DataTx) error { close(held); <-hold; return nil })
	<-held
	_, err := p.Restore(1, name, time.Now(), 50*time.Millisecond)
	close(hold)
	if !errors.Is(err, store.ErrTenantBusy) {
		t.Fatalf("restore during a long transaction: %v", err)
	}
	if nameOf(t, p, 1, "A-1") != "nachher" {
		t.Error("data changed")
	}
	if list, _ := p.Backups(1); len(list) != 1 {
		t.Errorf("files left behind: %+v", list)
	}
	path, _ := store.TenantPath(dir, 1)
	if store.FileExists(path + ".restore") {
		t.Error("temporary file left behind")
	}
}

// TestTenantRestoreUnlocks: a tenant locked because its file could not be
// opened works again after the restore of an intact backup.
func TestTenantRestoreUnlocks(t *testing.T) {
	p, dir := sqlitePool(t, 1)
	change(t, p, 1, "A-1", "gut", "element_created")
	name := backupOf(t, p, 1, false)
	p.CloseIdle()
	path, _ := store.TenantPath(dir, 1)
	if err := os.WriteFile(path, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.Check(1); !errors.Is(err, store.ErrTenantUnavailable) {
		t.Fatalf("damaged file: %v", err)
	}
	if _, err := p.Restore(1, name, time.Now(), time.Second); err != nil {
		t.Fatal(err)
	}
	if err := p.Check(1); err != nil || nameOf(t, p, 1, "A-1") != "gut" {
		t.Errorf("after the restore: %v", err)
	}
}

// TestChangedSinceAutoBackup: the daily backup of a tenant is due only after a
// change of its landscape. Opening the file, the mirror, an upgrade and
// entries of backups leave the mark alone, although they change the time of
// the file; a change of the landscape moves it.
func TestChangedSinceAutoBackup(t *testing.T) {
	p, dir := sqlitePool(t, 1)
	changed := func() bool {
		t.Helper()
		c, err := p.ChangedSinceAutoBackup(1, "backup", "export")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	if !changed() {
		t.Error("without an automatic backup: not due")
	}
	change(t, p, 1, "A-1", "a", "element_created")
	backupOf(t, p, 1, true)
	if changed() {
		t.Error("right after the backup: due")
	}
	backupOf(t, p, 1, false) // by hand: no automatic one, no change
	if err := p.Data(1).Update(func(tx store.DataTx) error {
		return tx.AddAudit(model.AuditEntry{Time: time.Now(), Action: "backup", Object: "x"})
	}); err != nil {
		t.Fatal(err)
	}
	// an older schema upgraded at the next opening: the file changes, the
	// landscape does not
	p.CloseIdle()
	path, _ := store.TenantPath(dir, 1)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// undo the latest migration (14, state of a tenant)
	for _, q := range []string{`ALTER TABLE tenants DROP COLUMN status`, `ALTER TABLE tenants DROP COLUMN generation`,
		`ALTER TABLE tenants DROP COLUMN archived_at`, `ALTER TABLE tenants DROP COLUMN deleted_at`, `DELETE FROM schema_migrations WHERE version = 14`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	old := time.Now().Add(-time.Hour)
	os.Chtimes(path, old, old)
	if err := p.Check(1); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); !fi.ModTime().After(old) {
		t.Fatal("the upgrade did not change the file")
	}
	if changed() {
		t.Error("after opening with an upgrade: due")
	}
	list, _ := p.Backups(1)
	if !strings.HasPrefix(list[0].Name, "openeam-vor-schema-14-") || list[0].Kind != store.BackupBefore {
		t.Errorf("backup before the upgrade not in the folder of the tenant: %+v", list)
	}
	change(t, p, 1, "A-1", "b", "field_changed")
	if !changed() {
		t.Error("after a change: not due")
	}
	if _, err := p.ChangedSinceAutoBackup(2); !errors.Is(err, store.ErrNoTenantFile) {
		t.Errorf("tenant without file: %v", err)
	}
}

// TestTenantAutoBackupKeep: only the newest keep automatic backups of a
// tenant stay; backups by hand and of other tenants are not touched.
func TestTenantAutoBackupKeep(t *testing.T) {
	p, _ := sqlitePool(t, 2)
	day := time.Date(2026, 12, 1, 3, 0, 0, 0, time.Local)
	manual := backupOf(t, p, 1, false)
	for i := range 5 {
		if _, err := p.Backup(1, true, day.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	other := backupOf(t, p, 2, true)
	gone, err := p.PruneAutoBackups(1, 3)
	if err != nil || len(gone) != 2 {
		t.Fatalf("pruned %v %v", gone, err)
	}
	list, _ := p.Backups(1)
	if len(list) != 4 {
		t.Errorf("left: %+v", list)
	}
	names := ""
	for _, b := range list {
		names += b.Name + " "
	}
	if !strings.Contains(names, manual) || strings.Contains(names, "2026-12-01") || strings.Contains(names, "2026-12-02") {
		t.Errorf("wrong ones pruned: %s", names)
	}
	if l2, _ := p.Backups(2); len(l2) != 1 || l2[0].Name != other {
		t.Errorf("tenant 2: %+v", l2)
	}
	if last, ok := p.LastAutoBackup(1); !ok || last.Format("2006-01-02 15:04") != "2026-12-05 03:00" {
		t.Errorf("last automatic backup %v %v", last, ok)
	}
}
