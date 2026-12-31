package accounts_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// rejected says whether err is a rejection with the key of the message.
func rejected(err error, key string) bool {
	var ue *model.UserError
	return errors.As(err, &ue) && ue.M.Key == key
}

// TestTenantArchiveCentral: an archived tenant is no choice, cannot be chosen,
// renamed or given members, its keys answer tenant_archived and its
// memberships come back unchanged with the reactivation (generation up).
// Deleting only an archived one: keys revoked (those revoked before keep their
// time), one entry per membership, sessions in the tenant gone, the name free
// again, the number never; its keys then answer like any revoked key. A tenant
// cannot be named like the placeholder.
func TestTenantArchiveCentral(t *testing.T) {
	r := testkit.NewRepo(t)
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	anna := testkit.TestUser(t, r, "anna", model.RoleReader, "Anna-Passwort-2026")
	chef := testkit.TestUser(t, r, "chef", model.RoleAdmin, "Chef-Passwort-2026")
	var key, oldKey string
	var oldRevoked time.Time
	testkit.Update(t, r, func(tx store.Tx) error {
		for _, n := range []string{"Nord", "Süd"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", now); err != nil {
				return err
			}
		}
		if _, err := accounts.SetMembership(tx, "", 1, "anna", model.RoleAdmin, "", now); err != nil {
			return err
		}
		svc, err := accounts.CreateServiceAccount(tx, anna, accounts.NewServiceAccount{Username: "lieferant"}, "", now)
		if err != nil {
			return err
		}
		for i, k := range []*string{&key, &oldKey} {
			tok := &model.APIToken{UserID: svc.ID, Label: "k", Role: model.TokenRead, Types: []string{}, CreatedAt: now, CreatedBy: anna.ID, ExpiresAt: now.AddDate(0, 6, 0), TenantID: 1}
			if *k, err = accounts.StoreAPIToken(tx, tok, svc, anna, "", now); err != nil {
				return err
			}
			if i == 1 {
				oldRevoked = now.Add(-time.Hour)
				tok.RevokedAt, tok.RevokedBy = oldRevoked, anna.ID
				if err := tx.PutToken(tok); err != nil {
					return err
				}
			}
		}
		return nil
	})
	var session string
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		if session, err = accounts.NewSession(tx, anna.ID, now); err != nil {
			return err
		}
		_, err = accounts.ChooseTenant(tx, session, anna, 1, "", now)
		return err
	})
	keyAnswer := func(tx store.Tx, raw string) string {
		ta, rej, err := accounts.AuthenticateToken(tx, raw, "192.0.2.9", now)
		switch {
		case err != nil:
			t.Fatal(err)
		case rej != nil:
			return rej.Code
		case ta == nil:
			t.Fatal("neither key nor rejection")
		}
		return "ok"
	}
	testkit.Update(t, r, func(tx store.Tx) error {
		if err := accounts.DeleteTenant(tx, "", 1, "b.db", "", now); !rejected(err, "err.tenant.not_archived") {
			t.Errorf("delete while active: %v", err)
		}
		if err := accounts.ArchiveTenant(tx, "", 1, "vor.db", "", now); err != nil {
			return err
		}
		if err := accounts.ArchiveTenant(tx, "", 1, "vor.db", "", now); !rejected(err, "err.tenant.is_archived") {
			t.Errorf("archived twice: %v", err)
		}
		if ch, _ := accounts.Choices(tx, anna.ID); len(ch) != 0 {
			t.Errorf("archived tenant still a choice: %+v", ch)
		}
		if _, err := accounts.ChooseTenant(tx, session, anna, 1, "", now); !rejected(err, "err.tenant.archived_now") {
			t.Errorf("chosen while archived: %v", err)
		}
		if _, err := accounts.RenameTenant(tx, "", 1, "Neu", "", now); !rejected(err, "err.tenant.is_archived") {
			t.Errorf("renamed while archived: %v", err)
		}
		if _, err := accounts.SetMembership(tx, "", 1, "anna", model.RoleReader, "", now); !rejected(err, "err.tenant.is_archived") {
			t.Errorf("member changed while archived: %v", err)
		}
		if ok, _ := accounts.KeysAllowedIn(tx, anna, 1); ok {
			t.Error("new keys allowed while archived")
		}
		if got := keyAnswer(tx, key); got != "tenant_archived" {
			t.Errorf("key while archived: %s", got)
		}
		if got := keyAnswer(tx, oldKey); got != "token_revoked" {
			t.Errorf("revoked key while archived: %s, want revoked first", got)
		}
		if m, ok, _ := accounts.Member(tx, anna.ID, 1); !ok || m.TenantStatus != model.TenantArchived || m.Role != model.RoleAdmin {
			t.Errorf("membership while archived: %+v %v", m, ok)
		}
		if list, _ := accounts.TenantList(tx); len(list) != 2 || list[0].Status != model.TenantArchived || !list[0].ArchivedAt.Equal(now) {
			t.Errorf("list: %+v", list)
		}
		if err := accounts.ReactivateTenant(tx, "", 1, "", now); err != nil {
			return err
		}
		if ch, _ := accounts.Choices(tx, anna.ID); len(ch) != 1 || ch[0].Role != model.RoleAdmin || ch[0].Generation != 1 {
			t.Errorf("after reactivating: %+v", ch)
		}
		if got := keyAnswer(tx, key); got != "ok" {
			t.Errorf("key after reactivating: %s", got)
		}
		if err := accounts.ReactivateTenant(tx, "", 1, "", now); !rejected(err, "err.tenant.not_archived") {
			t.Errorf("reactivated twice: %v", err)
		}
		return accounts.ArchiveTenant(tx, "", 1, "vor.db", "", now)
	})
	testkit.Update(t, r, func(tx store.Tx) error {
		later := now.Add(time.Minute)
		if err := accounts.DeleteTenant(tx, chef.ID, 1, "000001-nord.db", "", later); err != nil {
			return err
		}
		ks, _ := tx.Tokens()
		for _, k := range ks {
			if k.RevokedAt.IsZero() {
				t.Errorf("key not revoked: %+v", k)
			}
			if k.RevokedBy == anna.ID && !k.RevokedAt.Equal(oldRevoked) {
				t.Error("a key revoked before got a new time")
			}
		}
		if got := keyAnswer(tx, key); got != "token_revoked" {
			t.Errorf("key of a deleted tenant: %s", got)
		}
		// a key of a deleted tenant that somehow is not revoked still does
		// not work, and says no more than a revoked one
		for _, k := range ks {
			if k.Label == "k" && k.RevokedBy != anna.ID {
				k.RevokedAt, k.RevokedBy = time.Time{}, ""
				if err := tx.PutToken(k); err != nil {
					return err
				}
			}
		}
		if got := keyAnswer(tx, key); got != "token_revoked" {
			t.Errorf("unrevoked key of a deleted tenant: %s", got)
		}
		if s, _ := tx.Session(accounts.TokenHash(session)); s != nil {
			t.Errorf("session in the deleted tenant: %+v", s)
		}
		if _, ok, _ := accounts.Member(tx, anna.ID, 1); ok {
			t.Error("membership still works")
		}
		if ms, _ := tx.Members(1); len(ms) != 1 {
			t.Errorf("the row of the membership is gone: %+v", ms)
		}
		if tn, _ := tx.Tenant(1); tn.Status != model.TenantDeleted || tn.Name != "#deleted-1" {
			t.Errorf("deleted: %+v", tn)
		}
		if _, err := accounts.TenantMembers(tx, 1, "de"); !rejected(err, "err.tenant.unknown") {
			t.Errorf("members of a deleted tenant: %v", err)
		}
		if list, _ := accounts.TenantList(tx); len(list) != 1 || list[0].ID != 2 {
			t.Errorf("list after deleting: %+v", list)
		}
		if _, err := accounts.CreateTenant(tx, "", "#Deleted-1", "", now); !rejected(err, "err.tenant.name_reserved") {
			t.Errorf("placeholder as a name: %v", err)
		}
		n, err := accounts.CreateTenant(tx, "", "Nord", "", now)
		if err != nil || n.ID != 3 {
			t.Errorf("name again: %+v %v", n, err)
		}
		au, _ := tx.Audit()
		var kinds []string
		for _, e := range au {
			if !e.Time.Before(later) {
				kinds = append(kinds, e.Action+"|"+e.Object)
			}
		}
		if got := strings.Join(kinds, " "); !strings.Contains(got, "token_revoked|") || strings.Count(got, "token_revoked") != 1 ||
			!strings.Contains(got, "membership_changed|anna") || !strings.Contains(got, "tenant_deleted|Nord") {
			t.Errorf("system log of the deletion: %s", got)
		}
		return nil
	})
}
