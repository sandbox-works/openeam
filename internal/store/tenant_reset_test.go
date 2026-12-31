package store_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/store"
)

// namesIn returns the names of the elements of tenant n.
func namesIn(t *testing.T, p *store.TenantFiles, n int64) []string {
	t.Helper()
	var out []string
	if err := p.Data(n).View(func(tx store.DataTx) error {
		es, err := tx.Elements()
		for _, e := range es {
			out = append(out, e.Key)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTenantReset: a reset to empty and to a template replaces the data file
// of the tenant while the pool runs; before, the old file goes into the backup
// folder of the tenant as openeam-vor-zuruecksetzen-….db with its data; the
// new file is the data file of the same tenant; the other tenant is not
// touched; nothing is left next to the file.
func TestTenantReset(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	change(t, p, 1, "A-1", "Alt in Alpha", "element_created")
	change(t, p, 2, "B-1", "Beta bleibt", "element_created")

	// a template made from tenant 2 (as a copy of its file)
	src, _ := store.TenantPath(dir, 2)
	if err := os.MkdirAll(filepath.Join(dir, store.TemplateDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(src)
	if err := os.WriteFile(filepath.Join(dir, store.TemplateDirName, "vorlage.db"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := p.Reset(1, "", time.Now(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got := namesIn(t, p, 1); len(got) != 0 {
		t.Errorf("after the reset to empty: %v", got)
	}
	if res.Backup.Kind != store.BackupReset || !strings.HasPrefix(res.Backup.Name, "openeam-vor-zuruecksetzen-") || res.Backup.Size == 0 {
		t.Errorf("backup before: %+v", res.Backup)
	}
	d1, _ := store.TenantBackupDir(dir, 1)
	old, err := os.ReadFile(filepath.Join(d1, res.Backup.Name))
	if err != nil || !bytes.Contains(old, []byte("Alt in Alpha")) {
		t.Errorf("the backup does not hold the old data: %v", err)
	}
	if list, _ := p.Backups(1); len(list) != 1 || list[0].Kind != store.BackupReset {
		t.Errorf("backups of tenant 1: %+v", list)
	}

	if _, err := p.Reset(1, "vorlage.db", time.Now(), time.Second); err != nil {
		t.Fatal(err)
	}
	if got := namesIn(t, p, 1); len(got) != 1 || got[0] != "B-1" {
		t.Errorf("after the reset to the template: %v", got)
	}
	var audit int
	p.Data(1).View(func(tx store.DataTx) error { au, _ := tx.Audit(); audit = len(au); return nil })
	if audit != 0 {
		t.Errorf("audit log of the template copied: %d entries", audit)
	}
	path1, _ := store.TenantPath(dir, 1)
	r, err := store.OpenTenant(path1, 1) // the role of the file: tenant 1
	if err != nil {
		t.Fatalf("new file is no data file of tenant 1: %v", err)
	}
	r.Close()
	if got := namesIn(t, p, 2); len(got) != 1 {
		t.Errorf("tenant 2 touched: %v", got)
	}
	if _, err := p.Reset(1, "../vorlage.db", time.Now(), time.Second); err == nil {
		t.Error("template with a path accepted")
	}
	if _, err := p.Reset(1, "fehlt.db", time.Now(), time.Second); err == nil {
		t.Error("unknown template accepted")
	}
	es, _ := os.ReadDir(filepath.Join(dir, store.TenantDirName))
	for _, e := range es {
		if strings.Contains(e.Name(), ".reset") || strings.Contains(e.Name(), "journal") {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

// TestTenantResetWithoutBackupChangesNothing: if the backup before the reset
// cannot be written (backup folder not writable), the reset stops before the
// old file is touched: the file stays byte for byte, the data stay readable,
// nothing new is left.
func TestTenantResetWithoutBackupChangesNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the rights of the folder")
	}
	p, dir := sqlitePool(t, 1)
	change(t, p, 1, "A-1", "Bleibt", "element_created")
	p.CloseIdle()
	path, _ := store.TenantPath(dir, 1)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d1, _ := store.TenantBackupDir(dir, 1)
	if err := os.MkdirAll(d1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(d1, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(d1, 0o755) })

	_, err = p.Reset(1, "", time.Now(), time.Second)
	if !errors.Is(err, store.ErrResetBackup) {
		t.Fatalf("reset without backup: %v", err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("the file changed although the backup failed")
	}
	if got := namesIn(t, p, 1); len(got) != 1 || got[0] != "A-1" {
		t.Errorf("data after the failed reset: %v", got)
	}
	if es, _ := os.ReadDir(d1); len(es) != 0 {
		t.Errorf("left in the backup folder: %v", es)
	}
	if _, err := os.Stat(path + ".reset"); !errors.Is(err, os.ErrNotExist) {
		t.Error("new file left next to the old one")
	}
}

// TestTenantResetNoFileYet: a tenant without a data file (created empty, never
// opened) gets one; there is nothing to back up.
func TestTenantResetNoFileYet(t *testing.T) {
	p, _ := sqlitePool(t, 0)
	res, err := p.Reset(3, "", time.Now(), time.Second)
	if err != nil || res.Backup.Name != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if !p.HasFile(3) {
		t.Error("no file after the reset")
	}
	if l, _ := p.Backups(3); len(l) != 0 {
		t.Errorf("backups: %+v", l)
	}
}
