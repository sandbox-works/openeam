package store_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/store"
)

// TestAutoBackupNames: only the names of the program (openeam-auto-…)
// count for the last automatic backup and for pruning; other files, also
// automatic backups under an earlier name, never do.
func TestAutoBackupNames(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"openeam-auto-2026-11-01-0700.db", "openeam-auto-2026-11-02-0700.db", "openeam-auto-2026-11-03-0700.db",
		"landkarte-auto-2026-11-04-0700.db", "openeam-2026-11-05-0700.db", "auto-2026-11-06-0700.db"} {
		os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600)
	}
	at, ok := store.LastAutoBackup(dir)
	if !ok || !at.Equal(time.Date(2026, 11, 3, 7, 0, 0, 0, time.Local)) {
		t.Errorf("last: %v %v", at, ok)
	}
	gone, err := store.PruneAutoBackups(dir, 1)
	if err != nil || len(gone) != 2 || gone[0] != "openeam-auto-2026-11-01-0700.db" || gone[1] != "openeam-auto-2026-11-02-0700.db" {
		t.Errorf("pruned %v %v", gone, err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 4 {
		t.Errorf("left: %v", es)
	}
}
