package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

var backupDay = time.Date(2026, 11, 7, 15, 30, 0, 0, time.Local)

func TestBackup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	os.MkdirAll(dir, 0o755)
	r, err := store.OpenSQLite(filepath.Join(dir, store.DBFileName))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	testkit.FullImportInto(t, r)
	p1, err := r.Backup(r.BackupDir(), backupDay)
	if err != nil {
		t.Fatal(err)
	}
	if p1 != filepath.Join(dir, store.BackupDirName, "openeam-2026-11-07-1530.db") {
		t.Errorf("path %q", p1)
	}
	p2, _ := r.Backup(r.BackupDir(), backupDay)
	if !strings.HasSuffix(p2, "openeam-2026-11-07-1530-2.db") {
		t.Errorf("second backup %q", p2)
	}
	// a change after the backup is not in it
	testkit.Update(t, r, func(tx store.Tx) error { return tx.Reset() })
	b := testkit.OpenSQLite(t, p1)
	if els, rels, imps := testkit.Counts(t, b); els != 41 || rels != 69 || imps != 0 {
		t.Errorf("backup: %d elements, %d relations, %d log entries", els, rels, imps)
	}

	// over HTTP
	h := loggedIn(t, &Server{repo: r}, model.RoleArchitect)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/backup", nil))
	var res struct {
		Path string
		Size int64
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || !strings.HasPrefix(filepath.Base(res.Path), "openeam-") || res.Size == 0 {
		t.Errorf("HTTP: %d %s", rec.Code, rec.Body.String())
	}
	// JSON variant: no backup
	rec = httptest.NewRecorder()
	loggedIn(t, &Server{repo: store.NewJSONRepo("")}, model.RoleAdmin).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/backup", nil))
	if rec.Code != 400 {
		t.Errorf("JSON variant: %d", rec.Code)
	}
}

// TestAutoBackupDue: at the start only if there is none from today, while
// running only after 24 hours, always if there is none.
func TestAutoBackupDue(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		now, last     string
		have, atStart bool
		want          bool
	}{
		{"2026-11-13 08:00", "", false, true, true},
		{"2026-11-13 08:00", "", false, false, true},
		{"2026-11-13 08:00", "2026-11-12 23:00", true, true, true},   // first start of the day
		{"2026-11-13 08:00", "2026-11-13 07:00", true, true, false},  // already today
		{"2026-11-13 22:59", "2026-11-12 23:00", true, false, false}, // running: not yet 24 h
		{"2026-11-13 23:00", "2026-11-12 23:00", true, false, true},  // running: 24 h
		{"2026-11-20 08:00", "2026-11-12 23:00", true, false, true},  // long pause
	} {
		var last time.Time
		if c.last != "" {
			last = at(c.last)
		}
		if got := autoBackupDue(at(c.now), last, c.have, c.atStart); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// TestAutoBackupKeep: the automatic backup lands in the backup folder, is
// logged, and only the newest -backup-keep automatic backups remain; backups
// by hand, before a migration, replaced ones and other files, also those under
// an earlier name (landkarte-…), stay. A second run on the same day does
// nothing.
func TestAutoBackupKeep(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r, err := store.OpenSQLite(filepath.Join(dir, store.DBFileName))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	testkit.FullImportInto(t, r)
	bdir := r.BackupDir()
	os.MkdirAll(bdir, 0o755)
	keepAlways := []string{
		"landkarte-2026-10-01-1200.db",                         // by hand (button, -backup)
		"landkarte-vor-schema-10-2026-10-02-0800.db",           // before a migration
		"landkarte-ersetzt-2026-10-03-0900.db",                 // replaced by a restore
		"landkarte-auto-2026-10-01-0700.db", "eigene-kopie.db", // not the program's
		"openeam-2026-10-04-1200.db", "openeam-vor-schema-11-2026-10-05-0800.db", "openeam-ersetzt-2026-10-06-0900.db",
		"openeam-auto-notes.txt",
	}
	var old []string
	for d := 1; d <= 16; d++ { // 16 automatic backups from 16 days in October
		old = append(old, fmt.Sprintf("openeam-auto-2026-10-%02d-0700.db", d))
	}
	old = append(old, "openeam-auto-2026-10-16-0700-2.db", "openeam-auto-2026-10-17-0700.db")
	for _, f := range append(slices.Clone(keepAlways), old...) {
		os.WriteFile(filepath.Join(bdir, f), []byte("x"), 0o600)
	}
	sv := &Server{repo: r}
	now := time.Date(2026, 11, 13, 9, 30, 0, 0, time.Local)
	path, gone, err := sv.autoBackup(now, 14, true)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "openeam-auto-2026-11-13-0930.db" || filepath.Dir(path) != bdir {
		t.Errorf("path %s", path)
	}
	if els, rels, _ := testkit.Counts(t, testkit.OpenSQLite(t, path)); els != 41 || rels != 69 {
		t.Errorf("backup: %d elements, %d relations", els, rels)
	}
	// 18 old + 1 new = 19 automatic, 14 remain: the 5 oldest go
	if !slices.Equal(gone, old[:5]) {
		t.Errorf("deleted %v", gone)
	}
	for _, f := range keepAlways {
		if !store.FileExists(filepath.Join(bdir, f)) {
			t.Errorf("%s deleted", f)
		}
	}
	for _, f := range old[5:] {
		if !store.FileExists(filepath.Join(bdir, f)) {
			t.Errorf("%s deleted", f)
		}
	}
	var entry *model.AuditEntry
	testkit.View(t, r, func(tx store.Tx) error {
		es, err := tx.Audit()
		for i := range es {
			if es[i].Action == "backup" && es[i].Object == filepath.Base(path) {
				entry = &es[i]
			}
		}
		return err
	})
	if entry == nil || entry.UserID != "" || !strings.Contains(entry.Detail, "Automatische Sicherung erstellt") || !strings.Contains(entry.Detail, "5 ältere automatische Sicherungen gelöscht (es bleiben 14)") {
		t.Errorf("audit %+v", entry)
	}
	// same day again, at start or later: nothing
	for _, atStart := range []bool{true, false} {
		if p, g, err := sv.autoBackup(now.Add(2*time.Hour), 14, atStart); p != "" || g != nil || err != nil {
			t.Errorf("second run: %s %v %v", p, g, err)
		}
	}
	// next day: one more, the oldest automatic one goes
	p, g, err := sv.autoBackup(now.Add(24*time.Hour), 14, false)
	if err != nil || p == "" || len(g) != 1 || g[0] != old[5] {
		t.Errorf("next day: %s %v %v", p, g, err)
	}
	// JSON variant: no automatic backup, no error
	if p, _, err := (&Server{repo: store.NewJSONRepo("")}).autoBackup(now, 14, true); p != "" || err != nil {
		t.Errorf("JSON variant: %s %v", p, err)
	}
}
