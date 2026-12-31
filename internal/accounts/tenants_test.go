package accounts_test

import (
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestTenantsAndMemberships: tenants with checked names, memberships with a
// role, choice of a tenant only as a member, the end of a membership ends the
// sessions in that tenant, and the system log records all of it.
func TestTenantsAndMemberships(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	anna := testkit.TestUser(t, r, "anna", model.RoleReader, "Anna-Passwort-2026")
	testkit.Update(t, r, func(tx store.Tx) error {
		for _, bad := range []string{"", "   ", string(make([]rune, 81))} {
			if _, err := accounts.CreateTenant(tx, "", bad, "", now); err == nil {
				t.Errorf("name %q accepted", bad)
			}
		}
		for _, n := range []string{"  Nord  West ", "Süd"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", now); err != nil {
				return err
			}
		}
		if tn, _ := tx.Tenant(1); tn == nil || tn.Name != "Nord West" {
			t.Errorf("name not trimmed: %+v", tn)
		}
		if _, err := accounts.SetMembership(tx, "", 1, "anna", "chief", "", now); err == nil {
			t.Error("unknown role accepted")
		}
		if _, err := accounts.SetMembership(tx, "", 9, "anna", model.RoleReader, "", now); err == nil {
			t.Error("unknown tenant accepted")
		}
		if _, err := accounts.SetMembership(tx, "", 1, "nobody", model.RoleReader, "", now); err == nil {
			t.Error("unknown account accepted")
		}
		if _, err := accounts.SetMembership(tx, "", 1, "anna", model.RoleArchitect, "", now); err != nil {
			return err
		}
		ch, err := accounts.Choices(tx, anna.ID)
		if len(ch) != 1 || ch[0].Name != "Nord West" || ch[0].Role != model.RoleArchitect {
			t.Errorf("choices: %+v %v", ch, err)
		}
		return nil
	})
	var token string
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		token, err = accounts.NewSession(tx, anna.ID, now)
		return err
	})
	testkit.Update(t, r, func(tx store.Tx) error {
		if _, err := accounts.ChooseTenant(tx, token, anna, 2, "", now); err == nil {
			t.Error("tenant chosen without membership")
		}
		if _, err := accounts.ChooseTenant(tx, token, anna, 1, "", now); err != nil {
			return err
		}
		s, _ := tx.Session(accounts.TokenHash(token))
		u, _ := tx.User(anna.ID)
		if s.TenantID != 1 || u.LastTenant != 1 {
			t.Errorf("session %d, last tenant %d", s.TenantID, u.LastTenant)
		}
		_, err := accounts.SetMembership(tx, "", 1, "anna", accounts.RoleNone, "", now)
		return err
	})
	testkit.View(t, r, func(tx store.Tx) error {
		if s, _ := tx.Session(accounts.TokenHash(token)); s != nil {
			t.Error("session in the tenant survives the end of the membership")
		}
		if _, ok, _ := accounts.MemberRole(tx, anna.ID, 1); ok {
			t.Error("still a member")
		}
		got := map[string]int{}
		entries, _ := tx.Audit()
		for _, e := range entries {
			got[e.Action]++
		}
		if got["tenant_created"] != 2 || got["membership_added"] != 1 || got["membership_changed"] != 1 || got["tenant_chosen"] != 1 {
			t.Errorf("system log: %v", got)
		}
		return nil
	})
}

// TestSystemRights: account management only with the role admin stored on the
// account; the role admin in a tenant gives no system right, and the role in a
// tenant decides about the landscape.
func TestSystemRights(t *testing.T) {
	admin := &model.User{ID: "a", Role: model.RoleAdmin, Active: true}
	reader := &model.User{ID: "r", Role: model.RoleReader, Active: true}
	if !accounts.SystemAllowed(admin, accounts.ActManageUsers) {
		t.Error("central admin may not manage accounts")
	}
	tenantAdmin := accounts.InTenant(reader, model.RoleAdmin)
	if accounts.SystemAllowed(reader, accounts.ActManageUsers) {
		t.Error("reader may manage accounts")
	}
	if !accounts.Allowed(tenantAdmin, accounts.ActSetPriority, nil) || reader.Role != model.RoleReader {
		t.Error("role in the tenant not applied, or the account changed")
	}
	if accounts.SystemAllowed(admin, accounts.ActView) {
		t.Error("view counted as system action")
	}
}

// TestTokenInThreeSteps: CheckAPIToken and StoreAPIToken work on the
// accounts, TokenSource on the data; a rejected priority stores nothing;
// the key carries its tenant.
func TestTokenInThreeSteps(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	admin := testkit.TestUser(t, r, "chef", model.RoleAdmin, "Chef-Passwort-2026")
	var svc *model.User
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		svc, err = accounts.CreateServiceAccount(tx, admin, accounts.NewServiceAccount{Username: "monitor", DisplayName: "Monitor"}, "", now)
		return err
	})
	in := accounts.NewTokenRequest{UserID: svc.ID, Label: "x", Role: model.TokenDeliver, Source: "monitoring",
		Expires: now.AddDate(0, 3, 0).Format("2006-01-02"), Tenant: 4}
	testkit.Update(t, r, func(tx store.Tx) error {
		k, _, err := accounts.CheckAPIToken(tx, admin, in, now)
		if err != nil {
			return err
		}
		if k.TenantID != 4 || k.ID != "" {
			t.Errorf("checked key: %+v", k)
		}
		if err := accounts.TokenSource(tx, k, 0); err == nil {
			t.Error("new source without priority accepted")
		}
		if p, _ := tx.Sources(); len(p) != 0 {
			t.Errorf("priority stored: %v", p)
		}
		return nil
	})
	in.Priority = 40
	testkit.Update(t, r, func(tx store.Tx) error {
		k, full, err := accounts.CreateAPIToken(tx, admin, in, "", now)
		if err != nil {
			return err
		}
		if full == "" || k.TenantID != 4 {
			t.Errorf("key %+v", k)
		}
		if p, _ := tx.Sources(); p["monitoring"] != 40 {
			t.Errorf("priority %v", p)
		}
		return nil
	})
}

// TestMembershipAuditKinds: the system log tells joining from a change:
// membership_added for a new member and for one who comes back after the
// end, membership_changed for another role and for the end; names in both
// languages.
func TestMembershipAuditKinds(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	testkit.TestUser(t, r, "anna", model.RoleReader, "Anna-Passwort-2026")
	testkit.Update(t, r, func(tx store.Tx) error {
		for _, n := range []string{"Nord", "Süd"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", now); err != nil {
				return err
			}
		}
		return nil
	})
	for i, c := range []struct {
		tenant                 int64
		role, kind, de, detail string
	}{
		{1, model.RoleReader, "membership_added", "Mitglied hinzugefügt", "Mandant Nord, Rolle Leser"},
		{2, model.RoleReader, "membership_added", "Mitglied hinzugefügt", "Mandant Süd, Rolle Leser"}, // a member elsewhere is new here
		{1, model.RoleArchitect, "membership_changed", "Mitgliedschaft geändert", "Mandant Nord, Rolle Architekt"},
		{1, accounts.RoleNone, "membership_changed", "Mitgliedschaft geändert", "Mandant Nord, Mitgliedschaft beendet"},
		{1, model.RoleArchitect, "membership_added", "Mitglied hinzugefügt", "Mandant Nord, Rolle Architekt"},
	} {
		testkit.Update(t, r, func(tx store.Tx) error {
			before, err := tx.Audit()
			if err != nil {
				return err
			}
			seen := map[int64]bool{}
			for _, e := range before {
				seen[e.Seq] = true
			}
			if _, err := accounts.SetMembership(tx, "", c.tenant, "anna", c.role, "", now); err != nil {
				return err
			}
			after, err := tx.Audit()
			var added []model.AuditEntry
			for _, e := range after {
				if !seen[e.Seq] {
					added = append(added, e)
				}
			}
			if len(added) != 1 || added[0].Action != c.kind || added[0].Detail != c.detail || accounts.AuditLabel("de", added[0].Action) != c.de {
				t.Errorf("step %d (%s in %d): %+v, want one %s %q", i, c.role, c.tenant, added, c.kind, c.detail)
			}
			return err
		})
	}
	for lng, want := range map[string]string{"de": "Mitglied hinzugefügt", "en": "Member added"} {
		if got := accounts.AuditLabel(lng, "membership_added"); got != want {
			t.Errorf("%s: %q, want %q", lng, got, want)
		}
	}
}
