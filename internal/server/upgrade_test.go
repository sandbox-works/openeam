package server

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// Upgrade from schema 8 to 9: migration 0009 rewrites all
// stored German names to the English keys. It is based on a dump that the
// program produced before that migration
// (testdata/upgrade/schema8-nordwind.sql: import, manual maintenance, accounts
// of all roles, maintaining accounts, service account with keys, deliveries
// via /api/v1, audit log). Checked are: same number of rows, no German name
// left, mappings discarded, column tenant, source manual, keys of the
// relationships rewritten, all references valid, and the values of the main
// source equal a fresh import with the new program.
func TestUpgradeSchema9(t *testing.T) {
	for _, c := range []struct {
		name, fixture, source string
		fresh                 func(t *testing.T) store.Repository
	}{
		{"Nordwind", "schema8-nordwind.sql", "excel", func(t *testing.T) store.Repository {
			r := testkit.FullImport(t)
			testkit.FBImport(t, r)
			clearRatings(t, r) // the dump is older than the portfolio fields
			return r
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "alt.db")
			before := schema8DB(t, path, c.fixture)

			r := testkit.OpenSQLite(t, path)
			if v, _ := r.SchemaVersion(); v < 9 {
				t.Fatalf("schema version %d, expected at least 9", v)
			}
			after := tableCounts(t, r.DB)
			for tab, n := range before {
				want := n
				if tab == "column_mappings" {
					want = 0 // stored mappings are discarded
				}
				if after[tab] != want {
					t.Errorf("%s: %d rows, expected %d (before %d)", tab, after[tab], want, n)
				}
			}
			if before["column_mappings"] == 0 || before["api_tokens"] == 0 || before["element_maintainers"] == 0 {
				t.Fatalf("dump incomplete: %v", before)
			}
			checkSchema9Keys(t, r.DB)
			checkSameAsFresh(t, r, c.fresh(t), c.source)
		})
	}
}

// schema8DB creates a database in path with migrations 1 to 8,
// loads the dump and returns the number of rows per table.
func schema8DB(t *testing.T, path, fixture string) map[string]int {
	t.Helper()
	return oldSchemaDB(t, path, fixture, 8)
}

// oldSchemaDB creates a database in path with migrations 1 to version,
// loads the dump testdata/upgrade/<fixture> and returns the number of rows
// per table.
func oldSchemaDB(t *testing.T, path, fixture string, version int) map[string]int {
	t.Helper()
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	dump, err := os.ReadFile(testkit.Path(t, "testdata", "upgrade", fixture))
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`}
	for _, m := range ms[:version] {
		qs = append(qs, m.SQL, fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 'x')`, m.Version))
	}
	qs = append(qs, string(dump))
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return tableCounts(t, db)
}

func tableCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, tab := range []string{"elements", "attribute_values", "relations", "relation_values", "sources", "import_log",
		"column_mappings", "users", "audit_log", "api_tokens", "element_maintainers"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + tab).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[tab] = n
	}
	return out
}

// distinct returns all different values of a query with one column.
func distinct(t *testing.T, db *sql.DB, q string) []string {
	t.Helper()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// checkSchema9Keys checks that every column with stored names holds only
// keys of the new model.
func checkSchema9Keys(t *testing.T, db *sql.DB) {
	t.Helper()
	onlyKeys := func(what string, got, allowed []string) {
		t.Helper()
		for _, g := range got {
			if !slices.Contains(allowed, g) {
				t.Errorf("%s: %q is not a key (allowed: %v)", what, g, allowed)
			}
		}
	}
	var rights []string
	for _, a := range accounts.AuditActions {
		rights = append(rights, a)
	}
	var relAttrs []string
	for _, a := range model.RelAttrs {
		relAttrs = append(relAttrs, a.Name)
	}
	onlyKeys("elements.type", distinct(t, db, `SELECT type FROM elements`), model.TypeIDs())
	onlyKeys("relations.type", distinct(t, db, `SELECT type FROM relations`), model.RelTypeNames())
	onlyKeys("relation_values.attr", distinct(t, db, `SELECT attribute FROM relation_values`), relAttrs)
	onlyKeys("users.role", distinct(t, db, `SELECT role FROM users`), []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin})
	onlyKeys("users.kind", distinct(t, db, `SELECT kind FROM users`), []string{model.KindPerson, model.KindService})
	onlyKeys("users.auth_source", distinct(t, db, `SELECT auth_source FROM users`), []string{accounts.AuthLocal})
	onlyKeys("api_tokens.role", distinct(t, db, `SELECT role FROM api_tokens`), []string{model.TokenRead, model.TokenDeliver})
	onlyKeys("element_maintainers.kind", distinct(t, db, `SELECT kind FROM element_maintainers`), []string{store.MaintAccount, model.MaintUnit})
	onlyKeys("attribute_values.via", distinct(t, db, `SELECT via FROM attribute_values`), []string{"", model.ViaDelivery})
	onlyKeys("relation_values.via", distinct(t, db, `SELECT via FROM relation_values`), []string{"", model.ViaDelivery})
	onlyKeys("import_log.kind", distinct(t, db, `SELECT kind FROM import_log`), []string{"import", model.ViaDelivery})
	onlyKeys("audit_log.action", distinct(t, db, `SELECT action FROM audit_log`), rights)
	onlyKeys("import_log.target", distinct(t, db, `SELECT target FROM import_log`), append(model.TypeIDs(), model.TargetRelations, model.TargetUpdate, "api"))
	for _, list := range distinct(t, db, `SELECT types FROM api_tokens WHERE types <> ''`) {
		onlyKeys("api_tokens.types", strings.Split(list, ","), model.TypeIDs())
	}
	if got := distinct(t, db, `SELECT name FROM sources`); slices.Contains(got, "manuell") || !slices.Contains(got, model.ManualSource) {
		t.Errorf("sources: %v", got)
	}

	// fields and choice values per type
	rows, err := db.Query(`SELECT DISTINCT e.type, v.attribute, v.value FROM attribute_values v JOIN elements e ON e.id = v.element_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var typ, attr, val string
		rows.Scan(&typ, &attr, &val)
		a := model.TypeByID(typ).Attr(attr)
		if a == nil {
			t.Errorf("field %q does not exist for type %s", attr, typ)
		} else if len(a.Enum) > 0 && !slices.Contains(a.Enum, val) {
			t.Errorf("%s.%s: value %q is not a key", typ, attr, val)
		}
	}
	rows.Close()
	for _, a := range model.RelAttrs {
		if len(a.Enum) > 0 {
			onlyKeys("relation_values "+a.Name, distinct(t, db, `SELECT value FROM relation_values WHERE attribute = '`+a.Name+`'`), a.Enum)
		}
	}

	// key of the relationship = type|from|to with the new type
	rows, err = db.Query(`SELECT r.id, r.type, f.key, o.key FROM relations r
		JOIN elements f ON f.id = r.from_id JOIN elements o ON o.id = r.to_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, typ, from, to string
		rows.Scan(&id, &typ, &from, &to)
		if id != typ+"|"+from+"|"+to {
			t.Errorf("relationship %q, expected %q", id, typ+"|"+from+"|"+to)
		}
	}
	rows.Close()

	// column tenant instead of mandant, all references valid
	for _, tab := range []string{"elements", "relations"} {
		if _, err := db.Exec(`SELECT tenant FROM ` + tab); err != nil {
			t.Errorf("%s without column tenant: %v", tab, err)
		}
		if _, err := db.Exec(`SELECT mandant FROM ` + tab); err == nil {
			t.Errorf("%s still has the column mandant", tab)
		}
	}
	if got := distinct(t, db, `SELECT "table" || ' ' || parent FROM pragma_foreign_key_check`); len(got) > 0 {
		t.Errorf("dangling references: %v", got)
	}
}

// checkSameAsFresh checks that elements, relationships and values of the main source
// are the same after the upgrade as after a fresh import.
func checkSameAsFresh(t *testing.T, got, fresh store.Repository, source string) {
	t.Helper()
	snap := func(r store.Repository) []string {
		var out []string
		testkit.View(t, r, func(tx store.Tx) error {
			es, err := tx.Elements()
			if err != nil {
				return err
			}
			for _, e := range es {
				for attr, vals := range e.Attrs {
					for _, v := range vals {
						if v.Source == source {
							out = append(out, fmt.Sprintf("%s %s %s=%s", e.Key, e.Type, attr, v.V))
						}
					}
				}
			}
			rs, err := tx.Relations()
			if err != nil {
				return err
			}
			for _, rel := range rs {
				if rel.CreatedBySource == source {
					out = append(out, "rel "+rel.ID)
				}
				for attr, vals := range rel.Attrs {
					for _, v := range vals {
						if v.Source == source {
							out = append(out, fmt.Sprintf("%s %s=%s", rel.ID, attr, v.V))
						}
					}
				}
			}
			return nil
		})
		sort.Strings(out)
		return out
	}
	a, b := snap(got), snap(fresh)
	if len(b) < 100 {
		t.Fatalf("fresh import too small: %d", len(b))
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			t.Errorf("missing after the upgrade: %s", x)
		}
	}
	for _, x := range a {
		if !slices.Contains(b, x) {
			t.Errorf("only after the upgrade: %s", x)
		}
	}
}

// Upgrade to schema 10: accounts without a chosen language, audit log entries
// keep their summary text and have no message; afterwards language and message
// can be saved and read again.
func TestUpgradeSchema10(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt.db")
	before := schema8DB(t, path, "schema8-nordwind.sql")
	r := testkit.OpenSQLite(t, path)
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := r.SchemaVersion(); v != len(ms) || v < 10 {
		t.Fatalf("schema version %d, expected %d", v, len(ms))
	}
	if after := tableCounts(t, r.DB); after["users"] != before["users"] || after["audit_log"] != before["audit_log"] {
		t.Fatalf("rows before %v, after %v", before, after)
	}
	var uid string
	testkit.View(t, r, func(tx store.Tx) error {
		us, err := tx.Users()
		if err != nil {
			return err
		}
		for _, u := range us {
			if u.Language != "" {
				t.Errorf("account %s: language %q after the upgrade", u.Username, u.Language)
			}
		}
		uid = us[0].ID
		es, err := tx.Audit()
		if err != nil {
			return err
		}
		for _, e := range es {
			if e.Msg != nil || e.Detail == "" && e.Action == "import" {
				t.Errorf("entry %d after the upgrade: %+v", e.Seq, e)
			}
		}
		return nil
	})
	m := lang.NewMsg("fmt.quote", "v", lang.DateArg("2026-12-31"))
	testkit.Update(t, r, func(tx store.Tx) error {
		u, err := tx.User(uid)
		if err != nil {
			return err
		}
		u.Language = "en"
		if err := tx.PutUser(u); err != nil {
			return err
		}
		return tx.AddAudit(model.AuditEntry{Time: time.Now(), Action: "import", Detail: m.In(lang.Default), Msg: &m})
	})
	testkit.View(t, r, func(tx store.Tx) error {
		u, _ := tx.User(uid)
		if u.Language != "en" {
			t.Errorf("language saved: %q", u.Language)
		}
		es, _ := tx.Audit()
		last := es[len(es)-1]
		if last.Msg == nil || last.Msg.In("en") != "‘31/12/2026’" || last.Detail != "„31.12.2026“" {
			t.Errorf("message in the audit log: %+v", last)
		}
		return nil
	})
}
