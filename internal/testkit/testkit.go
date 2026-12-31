// Package testkit holds shared helpers for the tests of several packages
// (layer importer). Only test files use it, never the program (TestLayers
// checks this). Keep it small: only what at least two packages need; the
// account helpers (TestUser, Act) are here, the helpers with import
// (FullImport, LoadSheets …, import.go).
package testkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// NewRepo returns an empty store for a test: by default
// SQLite in a file in the test folder, with EA_STORE=json the JSON variant
// in memory. With -short the file is a copy of an empty database made once
// per test process (template); without -short every call runs all
// migrations.
func NewRepo(t *testing.T) store.Repository {
	t.Helper()
	if os.Getenv("EA_STORE") == "json" {
		return store.NewJSONRepo("")
	}
	if testing.Short() {
		return emptyTemplate.open(t, func(store.Repository) {})
	}
	r, err := store.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// Update runs fn in a committed transaction.
func Update(t *testing.T, r store.Repository, fn func(tx store.Tx) error) {
	t.Helper()
	if err := r.Update(fn); err != nil {
		t.Fatal(err)
	}
}

// View runs fn read-only.
func View(t *testing.T, r store.Repository, fn func(tx store.Tx) error) {
	t.Helper()
	if err := r.View(fn); err != nil {
		t.Fatal(err)
	}
}

// Counts returns the number of elements, relationships and entries in the
// import log.
func Counts(t *testing.T, r store.Repository) (els, rels, imports int) {
	t.Helper()
	View(t, r, func(tx store.Tx) error {
		e, _ := tx.Elements()
		rl, _ := tx.Relations()
		im, _ := tx.Imports()
		els, rels, imports = len(e), len(rl), len(im)
		return nil
	})
	return
}

// OpenSQLite opens an SQLite file for a test (always SQLite, even
// with EA_STORE=json) and closes it at the end.
func OpenSQLite(t *testing.T, path string) *store.SQLiteRepo {
	t.Helper()
	r, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// RowCount returns the number of rows of a table.
func RowCount(t *testing.T, r *store.SQLiteRepo, table string) int {
	t.Helper()
	var n int
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Now is the fixed time at which TestUser creates accounts.
var Now = time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)

// TestUser creates an account in a test directly via the store (no other way
// around the login); display name = user name in capitals.
func TestUser(t *testing.T, r store.Repository, name, role, pw string) *model.User {
	t.Helper()
	var u *model.User
	Update(t, r, func(tx store.Tx) (err error) {
		u, err = accounts.CreateUser(tx, accounts.NewUser{Username: name, DisplayName: strings.ToUpper(name), Role: role, Password: pw}, Now)
		return err
	})
	return u
}

// Act returns an actor without an account (internal call without checks)
// at time t.
func Act(t time.Time) accounts.Actor { return accounts.Actor{Now: t, Remote: "test"} }

// Login logs in name with pw from the address remote at time now
// (accounts.Login in one transaction); an error ends the test.
func Login(t *testing.T, r store.Repository, name, pw, remote string, now time.Time) accounts.LoginResult {
	t.Helper()
	var res accounts.LoginResult
	Update(t, r, func(tx store.Tx) (err error) {
		res, err = accounts.Login(tx, name, pw, remote, now)
		return err
	})
	return res
}
