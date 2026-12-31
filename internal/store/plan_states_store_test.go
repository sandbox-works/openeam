package store_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// Contract tests for plan states, the same for JSON and SQLite (called from
// TestJSONRepository and TestSQLiteRepository).
func testRepositoryPlanStates(t *testing.T, open func(t *testing.T) store.Repository) {
	created := time.Date(2026, 11, 15, 10, 0, 0, 123456789, time.UTC)
	changed := created.Add(90 * time.Minute)
	setup := func(t *testing.T) store.Repository {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, u := range []*model.User{
				{ID: "a1", Username: "anna", DisplayName: "Anna", Role: model.RoleArchitect, Active: true, AuthSource: "local", CreatedAt: created},
				{ID: "v1", Username: "vera", DisplayName: "Vera", Role: model.RoleAdmin, Active: true, AuthSource: "local", CreatedAt: created},
			} {
				if err := tx.PutUser(u); err != nil {
					return err
				}
			}
			return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
		})
		return r
	}
	get := func(t *testing.T, r store.Repository) []*model.PlanState {
		var out []*model.PlanState
		testkit.View(t, r, func(tx store.Tx) (err error) {
			out, err = tx.PlanStates()
			return err
		})
		return out
	}
	put := func(r store.Repository, p model.PlanState) error {
		return r.Update(func(tx store.Tx) error { return tx.PutPlanState(&p) })
	}
	names := func(ps []*model.PlanState) []string {
		out := []string{}
		for _, p := range ps {
			out = append(out, p.Name)
		}
		return out
	}

	t.Run("create, read, sort", func(t *testing.T) {
		r := setup(t)
		if ps := get(t, r); ps == nil || len(ps) != 0 {
			t.Fatalf("expected an empty list, not nil: %#v", ps)
		}
		end2027 := model.PlanState{ID: "p1", Name: "  Ende 2027 ", Date: "2027-12-31", Description: "ERP abgelöst",
			CreatedAt: created, CreatedBy: "a1", ChangedAt: changed, ChangedBy: "v1"}
		for _, p := range []model.PlanState{
			end2027,
			{ID: "p2", Name: "Übergang Mitte 2027", Date: "2027-06-30", CreatedAt: created, ChangedAt: created},
			{ID: "p3", Name: "abschluss 2027", Date: "2027-12-31", CreatedAt: created, ChangedAt: created}, // same date as p1
			{ID: "p4", Name: "Rückblick 2025", Date: "2025-01-01", CreatedAt: created, ChangedAt: created}, // in the past: allowed
		} {
			if err := put(r, p); err != nil {
				t.Fatalf("%s: %v", p.Name, err)
			}
		}
		ps := get(t, r)
		if want := []string{"Rückblick 2025", "Übergang Mitte 2027", "abschluss 2027", "Ende 2027"}; !reflect.DeepEqual(names(ps), want) {
			t.Errorf("order by date and folded name: %v, expected %v", names(ps), want)
		}
		want := end2027
		want.Name = "Ende 2027" // stored trimmed
		if got := *ps[3]; !reflect.DeepEqual(got, want) {
			t.Errorf("read back:\n got  %+v\n want %+v", got, want)
		}
		// returned values are copies: changes take effect only with PutPlanState
		ps[3].Name = "changed outside"
		if p := get(t, r)[3]; p.Name != "Ende 2027" {
			t.Errorf("returned plan state is not a copy: %s", p.Name)
		}
	})

	t.Run("replace and delete", func(t *testing.T) {
		r := setup(t)
		p := model.PlanState{ID: "p1", Name: "Ende 2027", Date: "2027-12-31", CreatedAt: created, CreatedBy: "a1", ChangedAt: created, ChangedBy: "a1"}
		if err := put(r, p); err != nil {
			t.Fatal(err)
		}
		// the same plan state may keep its name in another spelling
		p.Name, p.Date, p.Description, p.ChangedAt, p.ChangedBy = "ENDE 2027", "2028-01-31", "verschoben", changed, "v1"
		if err := put(r, p); err != nil {
			t.Fatalf("rename of the same plan state: %v", err)
		}
		if ps := get(t, r); len(ps) != 1 || !reflect.DeepEqual(*ps[0], p) {
			t.Errorf("replaced: %+v", ps)
		}
		testkit.Update(t, r, func(tx store.Tx) error { return tx.DeletePlanState("unknown") })
		testkit.Update(t, r, func(tx store.Tx) error { return tx.DeletePlanState("p1") })
		if ps := get(t, r); len(ps) != 0 {
			t.Errorf("deleted: %+v", ps)
		}
		// the name is free again
		p.ID = "p2"
		if err := put(r, p); err != nil {
			t.Errorf("name after delete: %v", err)
		}
	})

	t.Run("rejections", func(t *testing.T) {
		r := setup(t)
		if err := put(r, model.PlanState{ID: "p1", Name: "Übergang Ende 2027", Date: "2027-12-31", CreatedAt: created, ChangedAt: created}); err != nil {
			t.Fatal(err)
		}
		for name, c := range map[string]struct {
			p     model.PlanState
			field string
		}{
			"same name, other case and umlaut": {model.PlanState{ID: "p2", Name: "übergang ENDE 2027", Date: "2028-01-01"}, model.PlanFieldName},
			"same name, other white space":     {model.PlanState{ID: "p2", Name: " Übergang  Ende   2027", Date: "2028-01-01"}, model.PlanFieldName},
			"empty name":                       {model.PlanState{ID: "p2", Name: "   ", Date: "2028-01-01"}, model.PlanFieldName},
			"no real day":                      {model.PlanState{ID: "p2", Name: "B", Date: "2027-02-30"}, model.PlanFieldDate},
			"other date format":                {model.PlanState{ID: "p2", Name: "B", Date: "31.12.2027"}, model.PlanFieldDate},
			"empty date":                       {model.PlanState{ID: "p2", Name: "B"}, model.PlanFieldDate},
			"no ID":                            {model.PlanState{Name: "B", Date: "2028-01-01"}, ""},
			"unknown account created":          {model.PlanState{ID: "p2", Name: "B", Date: "2028-01-01", CreatedBy: "nobody"}, ""},
			"unknown account changed":          {model.PlanState{ID: "p2", Name: "B", Date: "2028-01-01", ChangedBy: "nobody"}, ""},
		} {
			c.p.CreatedAt, c.p.ChangedAt = created, created
			err := put(r, c.p)
			var ue *model.UserError
			switch {
			case err == nil:
				t.Errorf("%s: no error", name)
			case c.field != "" && (!errors.As(err, &ue) || ue.Field != c.field):
				t.Errorf("%s: %v, expected a rejection of field %q", name, err, c.field)
			}
		}
		if ps := get(t, r); len(ps) != 1 || ps[0].ID != "p1" {
			t.Errorf("expected nothing stored after errors: %+v", ps)
		}
	})

	t.Run("reset takes plan states with it", func(t *testing.T) {
		r := setup(t)
		if err := put(r, model.PlanState{ID: "p1", Name: "Ende 2027", Date: "2027-12-31", CreatedAt: created, CreatedBy: "a1", ChangedAt: created}); err != nil {
			t.Fatal(err)
		}
		testkit.Update(t, r, func(tx store.Tx) error { return tx.Reset() })
		if ps := get(t, r); len(ps) != 0 {
			t.Errorf("plan states after Reset: %+v", ps)
		}
		testkit.View(t, r, func(tx store.Tx) error {
			if n, _ := tx.UserCount(); n != 2 {
				t.Errorf("accounts after Reset: %d, expected 2", n)
			}
			return nil
		})
	})
}
