package store_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestTenantStatusContract: archiving, reactivating and deleting set status
// and times; another status and an unknown tenant are errors; the number of a
// deleted tenant is never given again, also that of the highest one;
// DeleteSessionsOf ends only the sessions of that tenant. Both stores behave
// the same.
func TestTenantStatusContract(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	bothStores(t, func(t *testing.T, r store.Repository) {
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.PutUser(&model.User{ID: "u1", Username: "u1", Role: model.RoleReader, Active: true, CreatedAt: now}); err != nil {
				return err
			}
			for _, n := range []string{"A", "B"} {
				if err := tx.CreateTenant(&model.Tenant{Name: n, CreatedAt: now}); err != nil {
					return err
				}
			}
			for i, n := range []int64{0, 1, 2, 2} {
				s := &model.Session{IDHash: fmt.Sprint("s", i), UserID: "u1", CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), TenantID: n}
				if err := tx.PutSession(s); err != nil {
					return err
				}
			}
			if err := tx.SetTenantStatus(2, model.TenantArchived, now); err != nil {
				return err
			}
			if tn, _ := tx.Tenant(2); tn.Status != model.TenantArchived || !tn.ArchivedAt.Equal(now) {
				t.Errorf("archived: %+v", tn)
			}
			if err := tx.SetTenantStatus(2, model.TenantActive, now); err != nil {
				return err
			}
			if tn, _ := tx.Tenant(2); tn.Status != model.TenantActive || !tn.ArchivedAt.IsZero() {
				t.Errorf("active again: %+v", tn)
			}
			if err := tx.SetTenantStatus(2, model.TenantDeleted, now); err != nil {
				return err
			}
			if tn, _ := tx.Tenant(2); tn == nil || tn.Status != model.TenantDeleted || !tn.DeletedAt.Equal(now) {
				t.Errorf("deleted: %+v", tn)
			}
			if tx.SetTenantStatus(1, "gone", now) == nil || tx.SetTenantStatus(9, model.TenantArchived, now) == nil {
				t.Error("unknown status or tenant accepted")
			}
			if n, err := tx.DeleteSessionsOf(2); err != nil || n != 2 {
				t.Errorf("sessions of 2: %d %v", n, err)
			}
			if n, err := tx.DeleteSessionsOf(0); err != nil || n != 0 {
				t.Errorf("sessions without a tenant: %d %v", n, err)
			}
			for id, want := range map[string]bool{"s0": true, "s1": true, "s2": false, "s3": false} {
				if s, _ := tx.Session(id); (s != nil) != want {
					t.Errorf("session %s: %v, want %v", id, s != nil, want)
				}
			}
			c := &model.Tenant{Name: "C", CreatedAt: now}
			if err := tx.CreateTenant(c); err != nil {
				return err
			}
			if c.ID != 3 {
				t.Errorf("number after deleting the highest: %d, want 3", c.ID)
			}
			return nil
		})
	})
}

func noCommit(store.TenantBackup) error { return nil }

// fileBytes returns the bytes of the data file of tenant n, nil if it is gone.
func fileBytes(t *testing.T, dir string, n int64) []byte {
	t.Helper()
	path, _ := store.TenantPath(dir, n)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return b
}

// TestPoolArchive: archiving writes a backup first, leaves the file as it is
// and closes the tenant for every use, also for restore and reset; the other
// tenant goes on. If the backup or the central step fails, nothing is changed
// and no backup of the failed step is left. Reactivating opens the tenant with
// its data.
func TestPoolArchive(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	change(t, p, 1, "A-1", "Alpha", "element_created")
	change(t, p, 2, "B-1", "Beta", "element_created")
	before := fileBytes(t, dir, 1)
	stop := errors.New("central file full")
	if _, err := p.Archive(1, time.Now(), time.Second, func(store.TenantBackup) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("failed commit: %v", err)
	}
	if l, _ := p.Backups(1); len(l) != 0 || p.Retired(1) || len(namesIn(t, p, 1)) != 1 {
		t.Errorf("after a failed commit: backups %v, retired %v", l, p.Retired(1))
	}
	b, err := p.Archive(1, time.Now(), time.Second, noCommit)
	if err != nil || b.Kind != store.BackupArchive || !strings.HasPrefix(b.Name, "openeam-vor-archivieren-") {
		t.Fatalf("archive: %+v %v", b, err)
	}
	bd, _ := store.TenantBackupDir(dir, 1)
	if raw, _ := os.ReadFile(filepath.Join(bd, b.Name)); !bytes.Equal(raw, before) {
		t.Error("the backup is not the file")
	}
	for what, err := range map[string]error{
		"read":    p.Data(1).View(func(store.DataTx) error { t.Error("read"); return nil }),
		"write":   p.Data(1).Update(func(store.DataTx) error { t.Error("written"); return nil }),
		"check":   p.Check(1),
		"restore": func() error { _, err := p.Restore(1, b.Name, time.Now(), time.Second); return err }(),
		"reset":   func() error { _, err := p.Reset(1, "", time.Now(), time.Second); return err }(),
	} {
		if !errors.Is(err, store.ErrTenantArchived) {
			t.Errorf("%s while archived: %v", what, err)
		}
	}
	if err := p.Refresh(1); err != nil {
		t.Errorf("mirror while archived: %v", err)
	}
	if _, err := p.Backup(1, false, time.Now()); err != nil {
		t.Errorf("backup while archived: %v", err)
	}
	seen := 0
	if err := p.ReadArchived(1, func(d store.DataStore) error {
		return d.View(func(tx store.DataTx) (err error) { seen, err = tx.ElementCount(); return err })
	}); err != nil || seen != 1 {
		t.Errorf("copy for the export: %d %v", seen, err)
	}
	if es, _ := os.ReadDir(p.ExportDir()); len(es) != 0 {
		t.Errorf("left in exports: %v", es)
	}
	if !bytes.Equal(fileBytes(t, dir, 1), before) {
		t.Error("the file changed while archived")
	}
	if len(namesIn(t, p, 2)) != 1 {
		t.Error("the other tenant is gone")
	}
	if err := p.Reactivate(1, time.Second, func() error { return stop }); !errors.Is(err, stop) || !p.Retired(1) {
		t.Errorf("failed reactivation: %v, retired %v", err, p.Retired(1))
	}
	if err := p.Reactivate(1, time.Second, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := namesIn(t, p, 1); !slices.Equal(got, []string{"A-1"}) {
		t.Errorf("after reactivating: %v", got)
	}
}

// TestPoolArchiveBackupFails: without a backup neither archiving nor
// deleting changes anything.
func TestPoolArchiveBackupFails(t *testing.T) {
	p, dir := sqlitePool(t, 1)
	change(t, p, 1, "A-1", "Alpha", "element_created")
	commit := func(store.TenantBackup) error { t.Error("central step without a backup"); return nil }
	bd, _ := store.TenantBackupDir(dir, 1)
	for _, d := range []string{bd, store.DeletedBackupDir(dir)} { // a file in place of the folder
		if err := os.MkdirAll(filepath.Dir(d), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(d, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := fileBytes(t, dir, 1)
	if _, err := p.Archive(1, time.Now(), time.Second, commit); !errors.Is(err, store.ErrStepBackup) || p.Retired(1) {
		t.Errorf("archive: %v", err)
	}
	if _, err := p.Delete(1, "Alpha", time.Now(), time.Second, commit); !errors.Is(err, store.ErrStepBackup) {
		t.Errorf("delete: %v", err)
	}
	if !bytes.Equal(fileBytes(t, dir, 1), before) {
		t.Error("the file changed")
	}
	if _, err := p.Archive(7, time.Now(), time.Second, commit); !errors.Is(err, store.ErrNoTenantFile) {
		t.Errorf("archive without a file: %v", err)
	}
	if _, err := p.Delete(7, "x", time.Now(), time.Second, commit); !errors.Is(err, store.ErrNoTenantFile) {
		t.Errorf("delete without a file: %v", err)
	}
	if err := p.Reactivate(7, time.Second, func() error { return commit(store.TenantBackup{}) }); !errors.Is(err, store.ErrNoTenantFile) {
		t.Errorf("reactivate without a file: %v", err)
	}
}

// TestPoolDelete: the last backup lies in backups/deleted with number, name
// and time and holds the file byte for byte before it goes; a failed central
// step leaves everything; earlier backups stay; a name never becomes a path.
func TestPoolDelete(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	change(t, p, 1, "A-1", "Alpha", "element_created")
	if _, err := p.Backup(1, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Archive(1, time.Now(), time.Second, noCommit); err != nil {
		t.Fatal(err)
	}
	before := fileBytes(t, dir, 1)
	now := time.Date(2026, 12, 20, 18, 5, 0, 0, time.Local)
	stop := errors.New("no")
	if _, err := p.Delete(1, "Grüße ../ X", now, time.Second, func(store.TenantBackup) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("failed commit: %v", err)
	}
	if es, _ := os.ReadDir(store.DeletedBackupDir(dir)); len(es) != 0 || !bytes.Equal(fileBytes(t, dir, 1), before) {
		t.Errorf("after a failed commit: %v", es)
	}
	undo := store.SilentlyBadCopies() // the copy differs without an error: nothing deleted
	b, err := p.Delete(1, "Grüße ../ X", now, time.Second, func(store.TenantBackup) error { t.Error("commit after a bad copy"); return nil })
	undo()
	if es, _ := os.ReadDir(store.DeletedBackupDir(dir)); !errors.Is(err, store.ErrStepBackup) || len(es) != 0 || !bytes.Equal(fileBytes(t, dir, 1), before) {
		t.Errorf("after a bad copy: %v %v", err, es)
	}
	b, err = p.Delete(1, "Grüße ../ X", now, time.Second, func(b store.TenantBackup) error {
		if raw, _ := os.ReadFile(filepath.Join(store.DeletedBackupDir(dir), b.Name)); !bytes.Equal(raw, before) {
			t.Error("central step before the backup is complete")
		}
		return nil
	})
	if err != nil || b.Name != "000001-gruesse-x-2026-12-20-1805.db" {
		t.Fatalf("delete: %+v %v", b, err)
	}
	if fileBytes(t, dir, 1) != nil {
		t.Error("the file is still there")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "backups", "deleted", b.Name)); !bytes.Equal(raw, before) {
		t.Error("the last backup is not the file")
	}
	if l, _ := p.Backups(1); len(l) != 2 {
		t.Errorf("earlier backups: %v", l)
	}
	if err := p.Check(1); !errors.Is(err, store.ErrTenantArchived) || fileBytes(t, dir, 1) != nil {
		t.Errorf("a deleted tenant opened again: %v", err)
	}
}

// TestPoolArchiveWhileBusy: archiving waits for a running transaction,
// which ends as if nothing happened; one that takes too long stops the
// archiving (ErrTenantBusy) and nothing is changed; transactions that
// start meanwhile either finish before or are refused, none is lost
// (-race).
func TestPoolArchiveWhileBusy(t *testing.T) {
	p, _ := sqlitePool(t, 1)
	change(t, p, 1, "A-0", "Alpha", "element_created")
	in, out := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		p.Data(1).View(func(store.DataTx) error { close(in); <-out; return nil })
	})
	<-in
	if _, err := p.Archive(1, time.Now(), 50*time.Millisecond, noCommit); !errors.Is(err, store.ErrTenantBusy) || p.Retired(1) {
		t.Errorf("archive during a long request: %v", err)
	}
	close(out)
	wg.Wait()
	var mu sync.Mutex
	written := 0
	for i := range 8 {
		wg.Go(func() {
			for j := range 20 {
				err := p.Data(1).Update(func(tx store.DataTx) error { return tx.SetSource(fmt.Sprintf("Q%d-%d", i, j), 50) })
				if errors.Is(err, store.ErrTenantArchived) {
					return
				}
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				written++
				mu.Unlock()
			}
		})
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := p.Archive(1, time.Now(), 5*time.Second, noCommit); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if err := p.Reactivate(1, time.Second, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := p.Data(1).View(func(tx store.DataTx) error {
		s, err := tx.Sources()
		n := 0
		for k := range s {
			if strings.HasPrefix(k, "Q") {
				n++
			}
		}
		if n != written {
			t.Errorf("%d writes confirmed, %d in the file", written, n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// TestPruneExports: the newest exports stay, sorted by time and, in the same
// second, by number (-10 is newer than -2); the file just written stays also
// with a clock set back; other files are never touched.
func TestPruneExports(t *testing.T) {
	p, _ := sqlitePool(t, 1)
	if err := os.MkdirAll(p.ExportDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(names ...string) {
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(p.ExportDir(), n), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	e := func(s string) string { return "openeam-export-" + s + ".zip" }
	foreign := []string{"openeam-export-alt.zip", "notizen.txt", "openeam-export-2020-01-01-000000.zip.bak"}
	put(foreign...)
	put(e("2026-12-20-100000"), e("2026-12-20-100000-2"), e("2026-12-20-100000-10"), e("2026-12-19-100000"), e("2026-12-21-100000"), e("2026-12-18-100000"))
	newest := e("2026-12-01-100000") // clock set back
	put(newest)
	gone, err := p.PruneExports(3, newest) // the same second: -2 before -10
	if err != nil || !slices.Equal(gone, []string{e("2026-12-18-100000"), e("2026-12-19-100000"), e("2026-12-20-100000"), e("2026-12-20-100000-2")}) {
		t.Errorf("removed %v %v", gone, err)
	}
	var left []string
	es, _ := os.ReadDir(p.ExportDir())
	for _, x := range es {
		left = append(left, x.Name())
	}
	want := append(slices.Clone(foreign), newest, e("2026-12-20-100000-10"), e("2026-12-21-100000"))
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Errorf("left %v, want %v", left, want)
	}
}
