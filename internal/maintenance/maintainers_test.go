package maintenance_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// Maintainers without HTTP: Nordwind with business units. F-006
// Angebotserstellung is part of F-001 Vertrieb, FB-003 Innendienst is part of
// FB-002 Vertrieb.

type maintFixture struct {
	r                       store.Repository
	arch, pia, lea, svc, ex accounts.Actor
}

func maintSetup(t *testing.T) *maintFixture {
	t.Helper()
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	now := time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC)
	f := &maintFixture{r: r}
	mk := func(id, name, role, kind string) accounts.Actor {
		testkit.Update(t, r, func(tx store.Tx) error {
			return tx.PutUser(&model.User{ID: id, Username: name, DisplayName: strings.ToUpper(name[:1]) + name[1:], Role: role, Kind: kind,
				PasswordHash: "x", Active: true, AuthSource: "local", CreatedAt: now})
		})
		return accounts.Actor{UserID: id, Remote: "test", Now: now}
	}
	f.arch = mk("u-arch", "arne", model.RoleArchitect, "")
	f.pia = mk("u-pia", "pia", model.RoleMaintainer, "")
	f.lea = mk("u-lea", "lea", model.RoleReader, "")
	f.svc = mk("u-svc", "monitoring", "", model.KindService)
	f.ex = mk("u-ex", "ex", model.RoleMaintainer, "")
	return f
}

func (f *maintFixture) set(t *testing.T, key string, ids ...string) {
	t.Helper()
	testkit.Update(t, f.r, func(tx store.Tx) error { return maintenance.SetMaintainers(tx, key, ids, f.arch) })
}

func isForbidden(err error) bool {
	var fe *maintenance.ForbiddenError
	return errors.As(err, &fe)
}

func TestMaintainerFields(t *testing.T) {
	f := maintSetup(t)
	f.set(t, "A-001", "u-pia")
	f.set(t, "F-001", "u-pia")
	f.set(t, "FB-002", "u-pia", "u-lea")
	testkit.View(t, f.r, func(tx store.Tx) error {
		for key, want := range map[string]bool{
			"A-001": true, "A-002": false, // direct / foreign
			"F-001": true, "F-006": true, // sub-capability inherits
			"FB-002": true, "FB-003": true, // sub-unit inherits
			"I-002": false, // not via 'runs on'
			"F-002": false,
		} {
			err := maintenance.EditAllowed(tx, f.pia, key)
			if (err == nil) != want || err != nil && !isForbidden(err) {
				t.Errorf("Pia changes %s: %v, expected %v", key, err, want)
			}
		}
		// architect may do everything, reader nothing despite the entry,
		// service account nothing
		if err := maintenance.EditAllowed(tx, f.arch, "A-002"); err != nil {
			t.Errorf("architect: %v", err)
		}
		if err := maintenance.EditAllowed(tx, f.lea, "FB-002"); !isForbidden(err) {
			t.Errorf("reader with entry: %v", err)
		}
		if err := maintenance.EditAllowed(tx, f.svc, "A-001"); !isForbidden(err) {
			t.Errorf("service account: %v", err)
		}
		if err := maintenance.EditAllowed(tx, f.pia, "A-002"); err == nil || !strings.Contains(err.Error(), "„SmartQuote“ (A-002)") && !strings.Contains(err.Error(), "(A-002)") {
			t.Errorf("message does not name the element: %v", err)
		}
		// not upwards: maintainer of the sub-capability only
		return nil
	})
	f.set(t, "F-006", "u-ex")
	testkit.View(t, f.r, func(tx store.Tx) error {
		if err := maintenance.EditAllowed(tx, f.ex, "F-006"); err != nil {
			t.Errorf("Ex on F-006: %v", err)
		}
		if err := maintenance.EditAllowed(tx, f.ex, "F-001"); !isForbidden(err) {
			t.Errorf("Ex on F-001 (upwards): %v", err)
		}
		eff, err := maintenance.EffectiveMaintainers(tx)
		if err != nil {
			return err
		}
		got := map[string]string{}
		for _, m := range eff["F-006"] {
			got[m.UserID] = m.Via
		}
		if len(got) != 2 || got["u-pia"] != "F-001" || got["u-ex"] != "" {
			t.Errorf("F-006 maintaining accounts: %v (Pia via F-001, Ex direct)", got)
		}
		return nil
	})

	// Locked or role changed: right gone at once
	testkit.Update(t, f.r, func(tx store.Tx) error {
		u, _ := tx.User("u-pia")
		u.Active = false
		return tx.PutUser(u)
	})
	testkit.View(t, f.r, func(tx store.Tx) error {
		if err := maintenance.EditAllowed(tx, f.pia, "A-001"); !isForbidden(err) {
			t.Errorf("locked Pia: %v", err)
		}
		return nil
	})
}

func TestMaintainerRelations(t *testing.T) {
	f := maintSetup(t)
	f.set(t, "A-001", "u-pia")
	f.set(t, "F-001", "u-pia")
	testkit.View(t, f.r, func(tx store.Tx) error {
		for _, c := range []struct {
			typ, from string
			ok        bool
		}{
			{"runs_on", "A-001", true},  // own From end
			{"supports", "A-001", true}, //
			{"runs_on", "A-002", false}, // foreign From end, even if the target were own
			{"part_of", "F-006", true},  // move an inherited child
			{"part_of", "F-002", false}, // pull a foreign element under an own one
			{"affects", "A-001", false}, // never
			{"serves", "A-001", false},  //
			{"exchanges_data_with", "A-003", false},
		} {
			err := maintenance.RelationAllowed(tx, f.pia, c.typ, c.from)
			if (err == nil) != c.ok || err != nil && !isForbidden(err) {
				t.Errorf("%s from %s: %v, expected %v", c.typ, c.from, err, c.ok)
			}
		}
		if err := maintenance.RelationAllowed(tx, f.pia, "runs_on", "A-002"); err == nil || !strings.Contains(err.Error(), "Von-Element") {
			t.Errorf("message without explanation: %v", err)
		}
		if err := maintenance.RelationAllowed(tx, f.arch, "affects", "V-001"); err != nil {
			t.Errorf("architect affects: %v", err)
		}
		if err := maintenance.RelationAllowed(tx, f.lea, "runs_on", "A-001"); !isForbidden(err) {
			t.Errorf("reader: %v", err)
		}
		return nil
	})
}

// Ring in old data (only possible via the takeover): inheritance ends.
func TestMaintainerInheritanceRing(t *testing.T) {
	f := maintSetup(t)
	testkit.Update(t, f.r, func(tx store.Tx) error {
		r := &model.Relation{ID: "ring", Type: model.RelPartOf, From: "F-001", To: "F-006", Attrs: map[string][]model.Value{}, AllowRing: true}
		return tx.PutRelation(r)
	})
	f.set(t, "F-006", "u-pia")
	testkit.View(t, f.r, func(tx store.Tx) error {
		eff, err := maintenance.EffectiveMaintainers(tx)
		if err != nil {
			return err
		}
		if len(eff) != 2 || len(eff["F-001"]) != 1 || eff["F-001"][0].Via != "F-006" || eff["F-006"][0].Via != "" {
			t.Errorf("ring: %+v", eff)
		}
		return nil
	})
}

func TestSetMaintainers(t *testing.T) {
	f := maintSetup(t)
	f.set(t, "A-001", "u-pia", "u-lea")
	f.set(t, "A-001", "u-pia", "u-lea") // unchanged: no second entry
	f.set(t, "A-001", "u-pia", "u-ex")
	testkit.View(t, f.r, func(tx store.Tx) error {
		ms, _ := tx.Maintainers()
		if len(ms["A-001"]) != 2 || ms["A-001"][0].Ref != "u-ex" || ms["A-001"][1].Ref != "u-pia" || ms["A-001"][1].By != "u-arch" {
			t.Errorf("entries: %+v", ms["A-001"])
		}
		var details []string
		es, _ := tx.Audit()
		for _, e := range es {
			if e.Action == "maintainers_changed" {
				details = append(details, e.Object+": "+e.Detail)
			}
		}
		if strings.Join(details, " | ") != "A-001: + Lea, + Pia | A-001: + Ex, − Lea" {
			t.Errorf("audit log: %q", details)
		}
		return nil
	})
	for name, c := range map[string]struct {
		a   accounts.Actor
		ids []string
		key string
	}{
		"Pfleger selbst": {f.pia, []string{"u-pia", "u-ex"}, "A-001"},
		"Leserin":        {f.lea, []string{"u-lea"}, "A-002"},
		"Dienstkonto":    {f.arch, []string{"u-svc"}, "A-002"},
		"unbekannt":      {f.arch, []string{"u-nix"}, "A-002"},
		"Element fehlt":  {f.arch, []string{"u-pia"}, "X-1"},
	} {
		err := f.r.Update(func(tx store.Tx) error { return maintenance.SetMaintainers(tx, c.key, c.ids, c.a) })
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// deleting an element takes the entries with it
	testkit.Update(t, f.r, func(tx store.Tx) error { _, err := maintenance.DeleteElement(tx, "A-001", f.arch); return err })
	testkit.View(t, f.r, func(tx store.Tx) error {
		if ms, _ := tx.Maintainers(); len(ms) != 0 {
			t.Errorf("after deleting: %v", ms)
		}
		return nil
	})
}
