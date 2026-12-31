package store_test

// Tests of the store only (SQLite: foreign keys, values, upgrade, checks of
// the accounts, old JSON file), without import, accounts and server. In
// package store_test, so from outside.

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

func TestSQLiteForeignKeys(t *testing.T) {
	r := testkit.OpenSQLite(t, filepath.Join(t.TempDir(), "x.db"))
	now := time.Date(2026, 11, 7, 10, 0, 0, 123456789, time.FixedZone("MEZ", 3600))
	v := func(src, val string) []model.Value { return []model.Value{{Source: src, V: val, At: now}} }
	testkit.Update(t, r, func(tx store.Tx) error {
		for _, k := range []string{"A-1", "A-2"} {
			if err := tx.PutElement(&model.Element{Key: k, Type: "application", Attrs: map[string][]model.Value{"name": v("excel", k)}}); err != nil {
				return err
			}
		}
		return tx.PutRelation(&model.Relation{ID: "r1", Type: "exchanges_data_with", From: "A-1", To: "A-2",
			Attrs: map[string][]model.Value{"protocol": v("excel", "REST")}})
	})
	// relation to an unknown element is rejected
	if err := r.Update(func(tx store.Tx) error {
		return tx.PutRelation(&model.Relation{ID: "r2", Type: "x", From: "A-1", To: "A-9", Attrs: map[string][]model.Value{}})
	}); err == nil {
		t.Error("relation to unknown element stored")
	}
	// the same relation (type, start, target) with another ID is rejected
	if err := r.Update(func(tx store.Tx) error {
		return tx.PutRelation(&model.Relation{ID: "r3", Type: "exchanges_data_with", From: "A-1", To: "A-2", Attrs: map[string][]model.Value{}})
	}); err == nil {
		t.Error("duplicate relation stored")
	}
	// deleting takes values and relations including their values with it
	testkit.Update(t, r, func(tx store.Tx) error { return tx.DeleteElement("A-2") })
	for table, want := range map[string]int{"elements": 1, "attribute_values": 1, "relations": 0, "relation_values": 0, "sources": 1} {
		if n := testkit.RowCount(t, r, table); n != want {
			t.Errorf("%s: %d rows, expected %d", table, n, want)
		}
	}
}

// Values: time with nanoseconds and time zone, order per attribute,
// empty value (manual input "field cleared"), source without priority.
func TestSQLiteValues(t *testing.T) {
	r := testkit.OpenSQLite(t, filepath.Join(t.TempDir(), "x.db"))
	t1 := time.Date(2026, 11, 7, 10, 0, 0, 123456789, time.FixedZone("", 3600))
	t2 := t1.Add(time.Nanosecond)
	e := &model.Element{Key: "A-1", Type: "application", Attrs: map[string][]model.Value{
		"version": {{Source: "monitoring", V: "9.0", At: t2}, {Source: "excel", V: "8.2", At: t1}},
		"vendor":  {{Source: model.ManualSource, V: "", At: t1}},
	}}
	testkit.Update(t, r, func(tx store.Tx) error {
		if err := tx.SetSource("excel", 50); err != nil {
			return err
		}
		return tx.PutElement(e)
	})
	var got *model.Element
	testkit.View(t, r, func(tx store.Tx) (err error) { got, err = tx.Element("A-1"); return err })
	if len(got.Attrs["version"]) != 2 || got.Attrs["version"][0].Source != "monitoring" ||
		!got.Attrs["version"][0].At.Equal(t2) || !got.Attrs["version"][1].At.Equal(t1) {
		t.Errorf("version: %+v", got.Attrs["version"])
	}
	if h := got.Attrs["vendor"]; len(h) != 1 || h[0].V != "" {
		t.Errorf("empty value: %+v", h)
	}
	// sources without a fixed priority do not appear (as in the JSON file)
	testkit.View(t, r, func(tx store.Tx) error {
		if p, _ := tx.Sources(); !reflect.DeepEqual(p, map[string]int{"excel": 50}) {
			t.Errorf("sources: %v", p)
		}
		return nil
	})
	// change a value and remove one; an unchanged value stays
	testkit.Update(t, r, func(tx store.Tx) error {
		e, _ := tx.Element("A-1")
		e.Attrs["version"] = e.Attrs["version"][:1]
		e.Attrs["version"][0].V = "9.1"
		delete(e.Attrs, "vendor")
		return tx.PutElement(e)
	})
	testkit.View(t, r, func(tx store.Tx) (err error) { got, err = tx.Element("A-1"); return err })
	if v := got.Attrs["version"]; len(v) != 1 || v[0].V != "9.1" || len(got.Attrs) != 1 {
		t.Errorf("after change: %+v", got.Attrs)
	}
}

// A database with schema version 1 (before login) is brought to
// version 2 when opened; existing values and audit log stay, without a person.
func TestSQLiteUpgradeToLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt.db")
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		ms[0].SQL,
		`INSERT INTO schema_migrations VALUES (1, 'x')`,
		`INSERT INTO sources VALUES ('s1', 'excel', 50)`,
		`INSERT INTO elements (id, key, type, created_at) VALUES ('e1', 'A-1', 'anwendung', '2026-11-07T10:00:00Z')`,
		`INSERT INTO attribute_values VALUES ('e1', 'Name', 's1', 'Eins', '2026-11-07T10:00:00Z')`,
		`INSERT INTO import_log VALUES ('i1', 1, '2026-11-07T10:00:00Z', 'x.xlsx', 'Blatt', 's1', 'anwendung', 1, 0, 0, 0, 0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	r := testkit.OpenSQLite(t, path)
	if v, _ := r.SchemaVersion(); v != len(ms) || v < 2 {
		t.Fatalf("schema version %d", v)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		e, _ := tx.Element("A-1")
		if e == nil || e.Attrs["name"][0].V != "Eins" || e.Attrs["name"][0].By != "" {
			t.Errorf("element after upgrade: %+v", e)
		}
		if im, _ := tx.Imports(); len(im) != 1 || im[0].User != "" || im[0].File != "x.xlsx" {
			t.Errorf("audit log after upgrade: %+v", im)
		}
		if n, _ := tx.UserCount(); n != 0 {
			t.Errorf("%d accounts", n)
		}
		return nil
	})
}

// Foreign keys and checks of the account tables.
func TestSQLiteAccountChecks(t *testing.T) {
	r := testkit.OpenSQLite(t, filepath.Join(t.TempDir(), "x.db"))
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	testkit.Update(t, r, func(tx store.Tx) error {
		return tx.PutUser(&model.User{ID: "u1", Username: "anna", Role: model.RoleAdmin, PasswordHash: "h", Active: true, AuthSource: "local", CreatedAt: now})
	})
	for name, fn := range map[string]func(tx store.Tx) error{
		"Sitzung ohne Konto": func(tx store.Tx) error {
			return tx.PutSession(&model.Session{IDHash: "s", UserID: "u9", CreatedAt: now, LastSeenAt: now, ExpiresAt: now})
		},
		"Wert von unbekanntem Konto": func(tx store.Tx) error {
			return tx.PutElement(&model.Element{Key: "A-1", Type: "application", Attrs: map[string][]model.Value{
				"name": {{Source: model.ManualSource, V: "x", At: now, By: "u9"}}}})
		},
		"Protokoll von unbekanntem Konto": func(tx store.Tx) error {
			return tx.AddAudit(model.AuditEntry{Time: now, UserID: "u9", Action: "x"})
		},
		"unbekannte Rolle": func(tx store.Tx) error {
			return tx.PutUser(&model.User{ID: "u2", Username: "bob", Role: "chef", PasswordHash: "h", CreatedAt: now})
		},
	} {
		if err := r.Update(fn); err == nil {
			t.Errorf("%s: stored", name)
		}
	}
	if n := testkit.RowCount(t, r, "sessions") + testkit.RowCount(t, r, "elements") + testkit.RowCount(t, r, "audit_log"); n != 0 {
		t.Errorf("%d rows after rejected changes", n)
	}
}

// TestSQLiteUpgradeMaintainers: a database with schema 7 is upgraded to 8;
// data stays, the new table is empty and usable.
func TestSQLiteUpgradeMaintainers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt.db")
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
	for _, m := range ms[:7] {
		qs = append(qs, m.SQL)
	}
	qs = append(qs,
		`INSERT INTO schema_migrations VALUES (1, 'x'), (2, 'x'), (3, 'x'), (4, 'x'), (5, 'x'), (6, 'x'), (7, 'x')`,
		`INSERT INTO elements (id, key, type, created_at) VALUES ('e1', 'A-1', 'anwendung', '2026-11-07T10:00:00Z')`,
		`INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, created_at)
		 VALUES ('u1', 'pia', 'Pia', 'pfleger', 'x', 1, 'lokal', '2026-11-07T10:00:00Z')`)
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %.80s", err, q)
		}
	}
	db.Close()

	r := testkit.OpenSQLite(t, path)
	if v, _ := r.SchemaVersion(); v != len(ms) || v < 8 {
		t.Fatalf("schema version %d", v)
	}
	now := time.Date(2026, 11, 8, 9, 0, 0, 0, time.UTC)
	testkit.Update(t, r, func(tx store.Tx) error {
		if u, _ := tx.User("u1"); u == nil || u.Role != model.RoleMaintainer {
			t.Errorf("maintainer account after upgrade: %+v", u)
		}
		return tx.SetMaintainers("A-1", []store.Maintainer{{Kind: store.MaintAccount, Ref: "u1", At: now}})
	})
	var n int
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM element_maintainers`).Scan(&n); err != nil || n != 1 {
		t.Errorf("entries: %d %v", n, err)
	}
	if _, err := r.DB.Exec(`INSERT INTO element_maintainers VALUES ('e1', 'gruppe', 'x', 'y', NULL)`); err == nil || !strings.Contains(err.Error(), "CHECK") {
		t.Errorf("check rule for kind missing: %v", err)
	}
}

// A migration with a reference into nothing is rolled back.
func TestMigrationDanglingReference(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "fk.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF;
		CREATE TABLE a (id TEXT PRIMARY KEY);
		CREATE TABLE b (id TEXT PRIMARY KEY, a_id TEXT NOT NULL REFERENCES a (id))`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ForeignKeyCheck(tx); err != nil {
		t.Errorf("empty: %v", err)
	}
	tx.Exec(`INSERT INTO b VALUES ('b1', 'fehlt')`)
	if err := store.ForeignKeyCheck(tx); err == nil || !strings.Contains(err.Error(), "Tabelle b") {
		t.Errorf("dangling reference not reported: %v", err)
	}
	tx.Rollback()
}
