package store_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestUpgradeResetNote (migration 13): a central file, a data file of a tenant
// and a file of single mode with schema 12 get the column password_reset_at;
// existing accounts stay unchanged and without a note, and the note is stored
// and read again. The JSON store keeps it as well.
func TestUpgradeResetNote(t *testing.T) {
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 13 {
		t.Fatalf("only %d migrations", len(ms))
	}
	at := time.Date(2026, 12, 5, 17, 30, 0, 0, time.UTC)
	for _, kind := range []string{"single", model.FileCentral, model.FileTenant} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.db")
			db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
			if err != nil {
				t.Fatal(err)
			}
			qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
			for _, m := range ms[:12] {
				qs = append(qs, m.SQL, fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 'x')`, m.Version))
			}
			switch kind {
			case model.FileCentral:
				qs = append(qs, `INSERT INTO file_role VALUES (1, 'central', 0)`)
			case model.FileTenant:
				qs = append(qs, `INSERT INTO file_role VALUES (1, 'tenant', 3)`)
			}
			qs = append(qs, `INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, created_at, must_change_password, last_tenant)
				 VALUES ('u1', 'anna', 'Anna', 'architect', 'x', 1, 'local', '2026-12-01T10:00:00Z', 1, 3)`)
			for _, q := range qs {
				if _, err := db.Exec(q); err != nil {
					t.Fatalf("%v: %.80s", err, q)
				}
			}
			db.Close()

			var r *store.SQLiteRepo
			switch kind {
			case model.FileCentral:
				r, err = store.OpenCentral(path)
			case model.FileTenant:
				r, err = store.OpenTenant(path, 3)
			default:
				r, err = store.OpenSQLite(path)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if v, _ := r.SchemaVersion(); v != len(ms) {
				t.Fatalf("schema version %d, want %d", v, len(ms))
			}
			var u *model.User
			testkit.Update(t, r, func(tx store.Tx) (err error) {
				if u, err = tx.User("u1"); err != nil || u == nil {
					return err
				}
				if !u.PasswordResetAt.IsZero() || u.Role != model.RoleArchitect || !u.MustChangePassword || u.LastTenant != 3 || u.DisplayName != "Anna" {
					t.Errorf("account after the upgrade: %+v", u)
				}
				u.PasswordResetAt = at
				return tx.PutUser(u)
			})
			testkit.View(t, r, func(tx store.Tx) (err error) {
				u, err = tx.User("u1")
				if err == nil && !u.PasswordResetAt.Equal(at) {
					t.Errorf("note read again: %v", u.PasswordResetAt)
				}
				return err
			})
		})
	}
	t.Run("json", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "k.json")
		r := store.NewJSONRepo(path)
		testkit.Update(t, r, func(tx store.Tx) error {
			return tx.PutUser(&model.User{ID: "u1", Username: "anna", Role: model.RoleReader, Active: true, CreatedAt: at, PasswordResetAt: at})
		})
		testkit.View(t, store.NewJSONRepo(path), func(tx store.Tx) error {
			u, err := tx.User("u1")
			if err == nil && !u.PasswordResetAt.Equal(at) {
				t.Errorf("JSON store: %v", u.PasswordResetAt)
			}
			return err
		})
	})
}
