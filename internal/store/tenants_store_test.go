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

// bothStores runs fn against a JSON store in memory and a SQLite file.
func bothStores(t *testing.T, fn func(t *testing.T, r store.Repository)) {
	t.Run("json", func(t *testing.T) { fn(t, store.NewJSONRepo("")) })
	t.Run("sqlite", func(t *testing.T) { fn(t, testkit.OpenSQLite(t, filepath.Join(t.TempDir(), "k.db"))) })
}

// TestTenantsContract (multi-tenant mode, migration 12): tenants with
// running numbers that are never given twice, unique names, memberships
// with a role, the active tenant of a session, the last tenant of an
// account and the tenant of a key; both stores behave the same.
func TestTenantsContract(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	bothStores(t, func(t *testing.T, r store.Repository) {
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, id := range []string{"u1", "u2"} {
				if err := tx.PutUser(&model.User{ID: id, Username: id, Role: model.RoleReader, Active: true, CreatedAt: now, LastTenant: 2}); err != nil {
					return err
				}
			}
			a, b := &model.Tenant{Name: "A", CreatedAt: now}, &model.Tenant{Name: "B", CreatedAt: now}
			for _, tn := range []*model.Tenant{a, b} {
				if err := tx.CreateTenant(tn); err != nil {
					return err
				}
			}
			if a.ID != 1 || b.ID != 2 {
				t.Errorf("numbers %d %d, want 1 2", a.ID, b.ID)
			}
			if err := tx.CreateTenant(&model.Tenant{Name: "A", CreatedAt: now}); err == nil {
				t.Error("second tenant named A accepted")
			}
			if err := tx.PutMembership(model.Membership{TenantID: 9, UserID: "u1", Role: model.RoleReader, Since: now}); err == nil {
				t.Error("membership in an unknown tenant accepted")
			}
			if err := tx.PutMembership(model.Membership{TenantID: 1, UserID: "nobody", Role: model.RoleReader, Since: now}); err == nil {
				t.Error("membership of an unknown account accepted")
			}
			for _, m := range []model.Membership{
				{TenantID: 1, UserID: "u1", Role: model.RoleArchitect, Since: now},
				{TenantID: 2, UserID: "u1", Role: model.RoleReader, Since: now},
				{TenantID: 2, UserID: "u2", Role: model.RoleAdmin, Since: now},
				{TenantID: 1, UserID: "u1", Role: model.RoleAdmin, Since: now}, // replaces the first
			} {
				if err := tx.PutMembership(m); err != nil {
					return err
				}
			}
			for _, s := range []*model.Session{
				{IDHash: "s1", UserID: "u1", CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), TenantID: 1},
				{IDHash: "s2", UserID: "u1", CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), TenantID: 2},
			} {
				if err := tx.PutSession(s); err != nil {
					return err
				}
			}
			return tx.PutToken(&model.APIToken{ID: "k1", UserID: "u2", Label: "x", Role: model.TokenRead, Types: []string{},
				SecretHash: "h", CreatedAt: now, CreatedBy: "u2", ExpiresAt: now.Add(time.Hour), TenantID: 2})
		})
		testkit.Update(t, r, func(tx store.Tx) error {
			ms, _ := tx.Memberships("u1")
			if len(ms) != 2 || ms[0].TenantID != 1 || ms[0].Role != model.RoleAdmin || ms[1].TenantID != 2 {
				t.Errorf("memberships of u1: %+v", ms)
			}
			if ms, _ := tx.Members(2); len(ms) != 2 || ms[0].UserID != "u1" || ms[1].UserID != "u2" {
				t.Errorf("members of B: %+v", ms)
			}
			if s, _ := tx.Session("s2"); s == nil || s.TenantID != 2 {
				t.Errorf("session tenant: %+v", s)
			}
			if u, _ := tx.User("u1"); u == nil || u.LastTenant != 2 {
				t.Errorf("last tenant: %+v", u)
			}
			if k, _ := tx.Token("k1"); k == nil || k.TenantID != 2 {
				t.Errorf("key tenant: %+v", k)
			}
			if err := tx.DeleteTenantSessions("u1", 1); err != nil {
				return err
			}
			if s, _ := tx.Session("s1"); s != nil {
				t.Error("session in tenant 1 not ended")
			}
			if s, _ := tx.Session("s2"); s == nil {
				t.Error("session in tenant 2 ended as well")
			}
			return tx.DeleteMembership(1, "u1")
		})
		testkit.View(t, r, func(tx store.Tx) error {
			if ms, _ := tx.Memberships("u1"); len(ms) != 1 || ms[0].TenantID != 2 {
				t.Errorf("after the end of a membership: %+v", ms)
			}
			ts, _ := tx.Tenants()
			if len(ts) != 2 || ts[0].Name != "A" || ts[1].Name != "B" || !ts[0].CreatedAt.Equal(now) {
				t.Errorf("tenants: %+v", ts)
			}
			if tn, _ := tx.Tenant(3); tn != nil {
				t.Errorf("unknown tenant: %+v", tn)
			}
			return nil
		})
	})
}

// TestFileRoleContract: a file without a role is a file of the single mode;
// a role is set once, never changed, and only in a valid form.
func TestFileRoleContract(t *testing.T) {
	bothStores(t, func(t *testing.T, r store.Repository) {
		testkit.Update(t, r, func(tx store.Tx) error {
			if k, n, err := tx.FileRole(); k != "" || n != 0 || err != nil {
				t.Errorf("new file: %q %d %v", k, n, err)
			}
			for _, bad := range []struct {
				kind string
				n    int64
			}{{model.FileCentral, 1}, {model.FileTenant, 0}, {"other", 0}} {
				if err := tx.SetFileRole(bad.kind, bad.n); err == nil {
					t.Errorf("role %s %d accepted", bad.kind, bad.n)
				}
			}
			if err := tx.SetFileRole(model.FileTenant, 7); err != nil {
				return err
			}
			if err := tx.SetFileRole(model.FileCentral, 0); err == nil {
				t.Error("role changed")
			}
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			if k, n, _ := tx.FileRole(); k != model.FileTenant || n != 7 {
				t.Errorf("role %q %d", k, n)
			}
			return nil
		})
	})
}

// TestSQLiteUpgradeTenants: a file with schema 11 gets the tenant tables;
// existing accounts, sessions and keys stay, without a tenant and without
// a role of the file (single mode).
func TestSQLiteUpgradeTenants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 12 {
		t.Fatalf("only %d migrations", len(ms))
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
	for _, m := range ms[:11] {
		qs = append(qs, m.SQL, fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 'x')`, m.Version))
	}
	qs = append(qs,
		`INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, created_at)
		 VALUES ('u1', 'anna', 'Anna', 'architect', 'x', 1, 'local', '2026-12-01T10:00:00Z')`,
		`INSERT INTO sessions (id_hash, user_id, created_at, last_seen_at, expires_at)
		 VALUES ('s1', 'u1', '2026-12-01T10:00:00Z', '2026-12-01T10:00:00Z', '2026-12-01T22:00:00Z')`)
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %.80s", err, q)
		}
	}
	db.Close()

	r := testkit.OpenSQLite(t, path)
	if v, _ := r.SchemaVersion(); v != len(ms) {
		t.Fatalf("schema version %d, want %d", v, len(ms))
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if u, _ := tx.User("u1"); u == nil || u.LastTenant != 0 || u.Role != model.RoleArchitect {
			t.Errorf("account: %+v", u)
		}
		if s, _ := tx.Session("s1"); s == nil || s.TenantID != 0 {
			t.Errorf("session: %+v", s)
		}
		if ts, _ := tx.Tenants(); len(ts) != 0 {
			t.Errorf("tenants: %+v", ts)
		}
		if k, _, _ := tx.FileRole(); k != "" {
			t.Errorf("role of the file: %q", k)
		}
		return nil
	})
}

// TestRenameTenantContract: a tenant gets a new name under the same number;
// the name of another tenant and an unknown number are errors; both stores
// behave the same.
func TestRenameTenantContract(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	bothStores(t, func(t *testing.T, r store.Repository) {
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, n := range []string{"A", "B"} {
				if err := tx.CreateTenant(&model.Tenant{Name: n, CreatedAt: now}); err != nil {
					return err
				}
			}
			if err := tx.RenameTenant(1, "B"); err == nil {
				t.Error("name of tenant 2 given to tenant 1")
			}
			if err := tx.RenameTenant(7, "X"); err == nil {
				t.Error("unknown tenant renamed")
			}
			if err := tx.RenameTenant(1, "A2"); err != nil {
				return err
			}
			if err := tx.RenameTenant(1, "A2"); err != nil { // same name again
				return err
			}
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			a, err := tx.Tenant(1)
			if err != nil || a == nil || a.Name != "A2" || !a.CreatedAt.Equal(now) {
				t.Errorf("after rename: %+v %v", a, err)
			}
			return err
		})
	})
}
