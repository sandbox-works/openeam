package server

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// upgradeTables are the tables whose rows migration 0011 must leave alone.
var upgradeTables = []string{"elements", "attribute_values", "relations", "relation_values", "sources", "import_log",
	"column_mappings", "users", "audit_log", "api_tokens", "element_maintainers"}

// tableRows returns all rows of a table as text, in the order of the rowid,
// to compare a table before and after a migration; with cols only these
// columns (those that existed before, so that later migrations that add
// columns do not count as a change).
func tableRows(t *testing.T, db *sql.DB, table string, cols ...string) []string {
	t.Helper()
	sel := "*"
	if len(cols) > 0 {
		sel = strings.Join(cols, ", ")
	}
	rows, err := db.Query(`SELECT ` + sel + ` FROM ` + table + ` ORDER BY rowid`)
	if err != nil {
		t.Fatalf("%s: %v", table, err)
	}
	defer rows.Close()
	cols, _ = rows.Columns()
	out := []string{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for i, v := range vals {
			fmt.Fprintf(&b, "%s=%v|", cols[i], v)
		}
		out = append(out, b.String())
	}
	return out
}

// tableColumns returns the column names of a table in their order.
func tableColumns(t *testing.T, db *sql.DB, table string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info('` + table + `') ORDER BY cid`)
	if err != nil {
		t.Fatalf("%s: %v", table, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

// Upgrade to schema 11 (plan states): migration 0011 only adds the empty table
// plan_states. Checked on a dump with schema 10
// (testdata/upgrade/schema10-nordwind.sql: Nordwind with business units,
// monitoring import, service account with delivery and read key, one
// maintaining account) and on the two dumps with schema 8: every row of every
// table stays the same (schema 10) or the same in number (schema 8, after the
// rewrites of 0009), accounts stay, the new table is there and empty, and a
// plan state can be stored afterwards.
func TestUpgradeSchema11(t *testing.T) {
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		fixture string
		version int
	}{
		{"schema10-nordwind.sql", 10},
		{"schema8-nordwind.sql", 8},
	} {
		t.Run(c.fixture, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.db")
			before := oldSchemaDB(t, path, c.fixture, c.version)
			if before["elements"] == 0 || before["users"] == 0 || before["audit_log"] == 0 || before["api_tokens"] == 0 {
				t.Fatalf("dump incomplete: %v", before)
			}
			if c.version == 10 {
				for _, tab := range upgradeTables { // the new dump has rows in every table
					if before[tab] == 0 {
						t.Fatalf("dump with schema 10 without rows in %s: %v", tab, before)
					}
				}
			}
			rowsBefore, colsBefore := map[string][]string{}, map[string][]string{}
			if c.version == 10 {
				raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
				if err != nil {
					t.Fatal(err)
				}
				for _, tab := range upgradeTables {
					rowsBefore[tab] = tableRows(t, raw, tab)
					colsBefore[tab] = tableColumns(t, raw, tab)
				}
				raw.Close()
			}
			r := testkit.OpenSQLite(t, path)
			if v, _ := r.SchemaVersion(); v != len(ms) || v < 11 {
				t.Fatalf("schema version %d, expected %d", v, len(ms))
			}
			after := tableCounts(t, r.DB)
			for _, tab := range upgradeTables {
				if tab == "column_mappings" && c.version < 9 {
					continue // 0009 discards the mappings
				}
				if after[tab] != before[tab] {
					t.Errorf("%s: %d rows before, %d after", tab, before[tab], after[tab])
				}
				if c.version == 10 {
					// columns of later migrations (0012: tenants) are left out;
					// TestSQLiteUpgradeTenants checks them
					if got := tableRows(t, r.DB, tab, colsBefore[tab]...); !reflect.DeepEqual(got, rowsBefore[tab]) {
						t.Errorf("%s: rows changed by the upgrade", tab)
					}
				}
			}
			var n int
			if err := r.DB.QueryRow(`SELECT COUNT(*) FROM plan_states`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("plan_states after the upgrade: %d rows, %v", n, err)
			}
			// the upgraded database takes plan states, with an existing account
			var admin string
			testkit.View(t, r, func(tx store.Tx) error {
				us, err := tx.Users()
				if err != nil {
					return err
				}
				for _, u := range us {
					if u.Role == model.RoleAdmin && u.Kind != model.KindService {
						admin = u.ID
					}
				}
				return nil
			})
			if admin == "" {
				t.Fatal("no administrator in the dump")
			}
			now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
			testkit.Update(t, r, func(tx store.Tx) error {
				return tx.PutPlanState(&model.PlanState{ID: "p1", Name: "Ende 2027", Date: "2027-12-31", CreatedAt: now, CreatedBy: admin, ChangedAt: now, ChangedBy: admin})
			})
			testkit.View(t, r, func(tx store.Tx) error {
				if ps, err := tx.PlanStates(); err != nil || len(ps) != 1 || ps[0].CreatedBy != admin {
					t.Errorf("plan state after the upgrade: %+v, %v", ps, err)
				}
				return nil
			})
		})
	}
}
