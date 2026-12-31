package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// autoFiles returns the number of automatic backups of tenant n.
func autoFiles(t *testing.T, m *multiEnv, n int64) int {
	t.Helper()
	list, err := m.pool.Backups(n)
	if err != nil {
		t.Fatal(err)
	}
	c := 0
	for _, b := range list {
		if b.Kind == store.BackupAuto {
			c++
		}
	}
	return c
}

// TestAutoBackupMultiTenant: the daily backup comes back in multi-tenant mode:
// the central file and every tenant, each in its own folder with keep
// automatic backups; due by time like in single mode and, for a tenant, only
// after a change of its landscape (opening and the mirror are no change); a
// damaged tenant stops only itself; a tenant with a running job waits for the
// next run; the system log gets one entry per run, the log of each tenant its
// backup.
func TestAutoBackupMultiTenant(t *testing.T) {
	m := newMultiSQLite(t)
	m.person(t, "ada", model.RoleReader, map[int64]string{1: model.RoleAdmin, 2: model.RoleAdmin})
	for _, n := range []int64{1, 2} {
		if err := m.pool.Check(n); err != nil {
			t.Fatal(err)
		}
	}
	h1, _ := m.login(t, "ada", 1)
	newElement(h1, "A-1", "eins")
	day := time.Date(2026, 12, 1, 2, 0, 0, 0, time.Local)

	// first start: central file and both tenants (no automatic backup yet)
	if path, _, err := m.sv.autoBackup(day, 3, true); path == "" || err != nil {
		t.Fatalf("central file: %q %v", path, err)
	}
	res := m.sv.autoBackupTenants(day, 3, true)
	if len(res.done) != 2 || len(res.errs) != 0 {
		t.Fatalf("first run: %+v", res)
	}
	if autoFiles(t, m, 1) != 1 || autoFiles(t, m, 2) != 1 {
		t.Error("one automatic backup per tenant expected")
	}
	if es, _ := os.ReadDir(filepath.Join(m.dir, "backups")); len(es) != 3 { // central backup and two folders
		t.Errorf("backup folder: %d entries", len(es))
	}
	// an hour later: not due
	if res := m.sv.autoBackupTenants(day.Add(time.Hour), 3, false); len(res.done)+res.unchanged != 0 {
		t.Errorf("an hour later: %+v", res)
	}
	// next day: tenant 1 changed, tenant 2 only opened (mirror written)
	newElement(h1, "A-2", "zwei")
	m.pool.CloseIdle()
	m.sv.refreshMirror(2)
	if err := m.pool.Check(2); err != nil {
		t.Fatal(err)
	}
	res = m.sv.autoBackupTenants(day.Add(25*time.Hour), 3, false)
	if len(res.done) != 1 || res.done[0] != "Alpha" || res.unchanged != 1 {
		t.Errorf("second day: %+v", res)
	}
	// keep: five more days with changes in tenant 1
	for i := 2; i <= 6; i++ {
		newElement(h1, "A-1"+string(rune('0'+i)), "x")
		m.sv.autoBackupTenants(day.Add(time.Duration(i)*25*time.Hour), 3, false)
	}
	if autoFiles(t, m, 1) != 3 || autoFiles(t, m, 2) != 1 {
		t.Errorf("kept: tenant 1 %d, tenant 2 %d", autoFiles(t, m, 1), autoFiles(t, m, 2))
	}
	// a running job: tenant 1 waits; a damaged tenant 2: only itself
	done, _ := m.sv.startJob(1)
	newElement(h1, "A-30", "x")
	m.pool.CloseIdle()
	p2, _ := store.TenantPath(m.dir, 2)
	if err := os.WriteFile(p2, []byte("kaputt"), 0o600); err != nil {
		t.Fatal(err)
	}
	res = m.sv.autoBackupTenants(day.Add(10*24*time.Hour), 3, false)
	done()
	if len(res.done) != 0 || len(res.errs) != 1 || !strings.Contains(res.errs[0].Error(), "tenant 2") {
		t.Errorf("busy and damaged: %+v", res)
	}
	if res := m.sv.autoBackupTenants(day.Add(10*24*time.Hour+time.Hour), 3, false); len(res.done) != 1 || res.done[0] != "Alpha" {
		t.Errorf("next run after the job: %+v", res)
	}
	// logs: each backup in the log of tenant 1, one entry per run centrally
	if n := countPrefix(auditActions(t, m.pool.Data(1)), "backup||openeam-auto-"); n < 7 {
		t.Errorf("%d automatic backups in the log of tenant 1", n)
	}
	var central int
	m.sv.accounts().View(func(tx store.AccountTx) error {
		au, _ := tx.Audit()
		for _, e := range au {
			if e.Action == "backup" && e.Object == "Mandanten" {
				central++
			}
		}
		return nil
	})
	if central != 8 {
		t.Errorf("%d entries of the daily backup of tenants in the system log, expected one per run with a backup (8)", central)
	}
}
