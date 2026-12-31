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

// TestTenantGenerationContract (migration 14): a new tenant is active with
// generation 0; BumpTenantGeneration counts up per tenant, an unknown tenant
// is an error; memberships carry generation and status of their tenant, and
// storing a membership does not store them. Both stores behave the same.
func TestTenantGenerationContract(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	bothStores(t, func(t *testing.T, r store.Repository) {
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.PutUser(&model.User{ID: "u1", Username: "u1", Role: model.RoleReader, Active: true, CreatedAt: now}); err != nil {
				return err
			}
			for _, n := range []string{"A", "B"} {
				tn := &model.Tenant{Name: n, CreatedAt: now}
				if err := tx.CreateTenant(tn); err != nil {
					return err
				}
				if tn.Status != model.TenantActive || tn.Generation != 0 {
					t.Errorf("new tenant: %+v", tn)
				}
			}
			for _, n := range []int64{1, 2} {
				if err := tx.PutMembership(model.Membership{TenantID: n, UserID: "u1", Role: model.RoleReader, Since: now, Generation: 99, TenantStatus: "x"}); err != nil {
					return err
				}
			}
			for want := int64(1); want <= 2; want++ {
				if g, err := tx.BumpTenantGeneration(1); err != nil || g != want {
					t.Errorf("bump: %d %v, want %d", g, err, want)
				}
			}
			if _, err := tx.BumpTenantGeneration(9); err == nil {
				t.Error("unknown tenant bumped")
			}
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			a, _ := tx.Tenant(1)
			b, _ := tx.Tenant(2)
			if a.Generation != 2 || b.Generation != 0 || a.Status != model.TenantActive || !a.ArchivedAt.IsZero() || !a.DeletedAt.IsZero() {
				t.Errorf("tenants: %+v %+v", a, b)
			}
			ms, err := tx.Memberships("u1")
			if err != nil || len(ms) != 2 {
				t.Fatalf("memberships: %+v %v", ms, err)
			}
			if ms[0].Generation != 2 || ms[1].Generation != 0 || ms[0].TenantStatus != model.TenantActive || ms[1].TenantStatus != model.TenantActive {
				t.Errorf("memberships with their tenant: %+v", ms)
			}
			if mb, _ := tx.Members(1); len(mb) != 1 || mb[0].Generation != 2 {
				t.Errorf("members: %+v", mb)
			}
			return err
		})
	})
}

// TestUpgradeTenantState (migration 14): a central file with schema 13
// keeps its tenants and memberships; they become active with generation 0
// and empty times, and the new columns can be used. A data file of a
// tenant and a file of single mode upgrade as well.
func TestUpgradeTenantState(t *testing.T) {
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 14 || ms[13].Version != 14 {
		t.Fatalf("migration 14 missing (%d migrations)", len(ms))
	}
	for _, kind := range []string{"single", model.FileCentral, model.FileTenant} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.db")
			db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
			if err != nil {
				t.Fatal(err)
			}
			qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
			for _, m := range ms[:13] {
				qs = append(qs, m.SQL, fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 'x')`, m.Version))
			}
			switch kind {
			case model.FileCentral:
				qs = append(qs, `INSERT INTO file_role VALUES (1, 'central', 0)`,
					`INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, created_at)
					 VALUES ('u1', 'anna', 'Anna', 'architect', 'x', 1, 'local', '2026-12-01T10:00:00Z')`,
					`INSERT INTO tenants (id, name, created_at) VALUES (1, 'Alpha', '2026-12-01T10:00:00Z'), (4, 'Beta', '2026-12-02T10:00:00Z')`,
					`INSERT INTO tenant_members VALUES (4, 'u1', 'admin', '2026-12-02T11:00:00Z')`)
			case model.FileTenant:
				qs = append(qs, `INSERT INTO file_role VALUES (1, 'tenant', 3)`)
			}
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
			testkit.Update(t, r, func(tx store.Tx) error {
				ts, err := tx.Tenants()
				if err != nil {
					return err
				}
				if kind != model.FileCentral {
					if len(ts) != 0 {
						t.Errorf("tenants in a %s file: %+v", kind, ts)
					}
					return nil
				}
				if len(ts) != 2 || ts[0].Name != "Alpha" || ts[1].ID != 4 {
					t.Fatalf("tenants after the upgrade: %+v", ts)
				}
				for _, tn := range ts {
					if tn.Status != model.TenantActive || tn.Generation != 0 || !tn.ArchivedAt.IsZero() || !tn.DeletedAt.IsZero() {
						t.Errorf("tenant after the upgrade: %+v", tn)
					}
				}
				if m, _ := tx.Memberships("u1"); len(m) != 1 || m[0].Role != model.RoleAdmin || m[0].TenantStatus != model.TenantActive {
					t.Errorf("membership after the upgrade: %+v", m)
				}
				if g, err := tx.BumpTenantGeneration(4); err != nil || g != 1 {
					t.Errorf("bump after the upgrade: %d %v", g, err)
				}
				return nil
			})
			if kind == model.FileCentral {
				raw := r.DB
				if _, err := raw.Exec(`UPDATE tenants SET status = 'gone' WHERE id = 1`); err == nil {
					t.Error("unknown status accepted")
				}
			}
		})
	}
}
