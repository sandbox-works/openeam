package store_test

import (
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// Contract tests 'Maintaining accounts', the same for JSON and SQLite (called
// from TestJSONRepository and TestSQLiteRepository).
func testRepositoryMaintainers(t *testing.T, open func(t *testing.T) store.Repository) {
	now := time.Date(2026, 11, 8, 10, 0, 0, 123456789, time.UTC)
	setup := func(t *testing.T) store.Repository {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, u := range []*model.User{
				{ID: "p1", Username: "pia", DisplayName: "Pia", Role: model.RoleMaintainer, Active: true, AuthSource: "local", CreatedAt: now},
				{ID: "p2", Username: "paul", DisplayName: "Paul", Role: model.RoleArchitect, Active: true, AuthSource: "local", CreatedAt: now},
			} {
				if err := tx.PutUser(u); err != nil {
					return err
				}
			}
			for _, k := range []string{"A-1", "A-2", "FB-1"} {
				if err := tx.PutElement(&model.Element{Key: k, Type: "application", Attrs: map[string][]model.Value{}}); err != nil {
					return err
				}
			}
			return tx.PutRelation(&model.Relation{ID: "r1", Type: "exchanges_data_with", From: "A-1", To: "A-2", Attrs: map[string][]model.Value{}})
		})
		return r
	}
	get := func(t *testing.T, r store.Repository) map[string][]store.Maintainer {
		var out map[string][]store.Maintainer
		testkit.View(t, r, func(tx store.Tx) (err error) {
			out, err = tx.Maintainers()
			return err
		})
		return out
	}

	t.Run("Setzen, Lesen, Ersetzen", func(t *testing.T) {
		r := setup(t)
		if m := get(t, r); len(m) != 0 {
			t.Fatalf("expected empty: %v", m)
		}
		testkit.Update(t, r, func(tx store.Tx) error {
			return tx.SetMaintainers("A-1", []store.Maintainer{{Kind: store.MaintAccount, Ref: "p2", At: now, By: "p2"},
				{Kind: store.MaintAccount, Ref: "p1", At: now, By: "p2"}, {Kind: model.MaintUnit, Ref: "FB-1", At: now}})
		})
		m := get(t, r)["A-1"]
		if len(m) != 3 || m[2].Kind != model.MaintUnit || m[0].Ref != "p1" || m[1].Ref != "p2" || !m[0].At.Equal(now) || m[0].By != "p2" || m[2].By != "" {
			t.Errorf("read: %+v", m)
		}
		testkit.Update(t, r, func(tx store.Tx) error {
			return tx.SetMaintainers("A-1", []store.Maintainer{{Kind: store.MaintAccount, Ref: "p1", At: now}})
		})
		if m := get(t, r)["A-1"]; len(m) != 1 || m[0].Ref != "p1" {
			t.Errorf("replaced: %+v", m)
		}
		testkit.Update(t, r, func(tx store.Tx) error { return tx.SetMaintainers("A-1", nil) })
		if m := get(t, r); len(m) != 0 {
			t.Errorf("empty list deletes: %v", m)
		}
	})

	t.Run("Fehler", func(t *testing.T) {
		r := setup(t)
		for name, c := range map[string]struct {
			key string
			ms  []store.Maintainer
		}{
			"Element fehlt": {"X-9", []store.Maintainer{{Kind: store.MaintAccount, Ref: "p1", At: now}}},
			"Konto fehlt":   {"A-1", []store.Maintainer{{Kind: store.MaintAccount, Ref: "nix", At: now}}},
			"Art unbekannt": {"A-1", []store.Maintainer{{Kind: "gruppe", Ref: "p1", At: now}}},
			"doppelt":       {"A-1", []store.Maintainer{{Kind: store.MaintAccount, Ref: "p1", At: now}, {Kind: store.MaintAccount, Ref: "p1", At: now}}},
		} {
			if err := r.Update(func(tx store.Tx) error { return tx.SetMaintainers(c.key, c.ms) }); err == nil {
				t.Errorf("%s: no error", name)
			}
		}
		if m := get(t, r); len(m) != 0 {
			t.Errorf("expected nothing stored after errors: %v", m)
		}
	})

	t.Run("Löschen und Reset", func(t *testing.T) {
		r := setup(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.SetMaintainers("A-1", []store.Maintainer{{Kind: store.MaintAccount, Ref: "p1", At: now}}); err != nil {
				return err
			}
			return tx.SetMaintainers("A-2", []store.Maintainer{{Kind: store.MaintAccount, Ref: "p1", At: now}})
		})
		testkit.Update(t, r, func(tx store.Tx) error { return tx.DeleteElement("A-1") })
		if m := get(t, r); len(m) != 1 || m["A-2"] == nil {
			t.Errorf("after deleting A-1: %v", m)
		}
		testkit.Update(t, r, func(tx store.Tx) error { return tx.Reset() })
		if m := get(t, r); len(m) != 0 {
			t.Errorf("after reset: %v", m)
		}
		testkit.View(t, r, func(tx store.Tx) error {
			if u, _ := tx.User("p1"); u == nil {
				t.Error("reset deleted the account")
			}
			return nil
		})
	})
}
