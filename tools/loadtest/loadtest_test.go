package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestGuardPath: the tool refuses data folders of the program and the
// repository, and accepts a folder outside.
func TestGuardPath(t *testing.T) {
	wd, _ := os.Getwd()
	for _, p := range []string{
		filepath.Join(t.TempDir(), "data", "openeam.db"),
		filepath.Join(wd, "x.db"),
	} {
		if guardPath(p) == nil {
			t.Errorf("%s accepted", p)
		}
	}
	if err := guardPath(filepath.Join(t.TempDir(), "lt", "openeam.db")); err != nil {
		t.Errorf("folder outside refused: %v", err)
	}
}

// TestGenSmall generates a small database with accounts for trying out
// and checks shares, conflicts, relations and accounts.
func TestGenSmall(t *testing.T) {
	db := filepath.Join(t.TempDir(), "lt", "openeam.db")
	if err := runGen([]string{"-n", "1000", "-audit", "50", "-demo", "-out", db}); err != nil {
		t.Fatal(err)
	}
	if err := runGen([]string{"-n", "10", "-out", db}); err == nil {
		t.Error("existing database overwritten")
	}
	repo, err := store.OpenSQLite(db)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	err = repo.View(func(tx store.Tx) error {
		es, err := tx.Elements()
		if err != nil {
			return err
		}
		perType := map[string]int{}
		conflicts := 0
		for _, e := range es {
			perType[e.Type]++
			if len(e.Attrs[model.AttrResponsible]) > 1 {
				conflicts++
			}
		}
		if len(es) != 1000 || perType[model.TypeApplication] != 255 || perType[model.TypeBusinessUnit] != 20 {
			t.Errorf("elements %d, per type %v", len(es), perType)
		}
		if conflicts == 0 {
			t.Error("no conflicts between sources")
		}
		rs, err := tx.Relations()
		if err != nil {
			return err
		}
		perRel := map[string]int{}
		for _, r := range rs {
			perRel[r.Type]++
		}
		if len(rs) < 1600 || perRel[model.RelAffects] == 0 || perRel[model.RelPartOf] == 0 || perRel[model.RelUses] == 0 ||
			perRel[model.RelDependsOn] == 0 {
			t.Errorf("relations %d, per type %v", len(rs), perRel)
		}
		for _, n := range []string{adminName, "verwalter", "pfleger", "leser"} {
			if u, err := tx.UserByName(n); err != nil || u == nil {
				t.Errorf("account %s missing (%v)", n, err)
			}
		}
		ms, err := tx.Maintainers()
		if len(ms) == 0 {
			t.Error("maintainer has no elements")
		}
		audit, err := tx.Audit()
		if len(audit) != 50 {
			t.Errorf("audit entries %d", len(audit))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"access.txt", "import-sample.xlsx"} {
		if !store.FileExists(filepath.Join(filepath.Dir(db), f)) {
			t.Errorf("%s missing", f)
		}
	}
}
