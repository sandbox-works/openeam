package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// resetSnapshot is what 'Delete all data' must keep or remove.
type resetSnapshot struct {
	elements, relations, sources int
	maintainers                  map[string][]store.Maintainer
	plans                        []*model.PlanState
	users                        []*model.User
	tokens                       []*model.APIToken
	audit                        []model.AuditEntry
}

// same compares two values in their JSON form: the JSON store keeps times
// with another inner form after copying a transaction, the instant is the same.
func same(t *testing.T, a, b any) bool {
	t.Helper()
	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(ja) == string(jb)
}

func takeResetSnapshot(t *testing.T, r store.Repository) resetSnapshot {
	t.Helper()
	var s resetSnapshot
	testkit.View(t, r, func(tx store.Tx) (err error) {
		if s.elements, err = tx.ElementCount(); err != nil {
			return err
		}
		rels, err := tx.Relations()
		if err != nil {
			return err
		}
		s.relations = len(rels)
		src, err := tx.Sources()
		if err != nil {
			return err
		}
		s.sources = len(src)
		if s.maintainers, err = tx.Maintainers(); err != nil {
			return err
		}
		if s.plans, err = tx.PlanStates(); err != nil {
			return err
		}
		if s.users, err = tx.Users(); err != nil {
			return err
		}
		if s.tokens, err = tx.Tokens(); err != nil {
			return err
		}
		s.audit, err = tx.Audit()
		return err
	})
	return s
}

// TestResetAll: 'Delete all data' over POST /api/reset removes the landscape
// with 'Maintaining accounts' and plan states; accounts, service accounts,
// access keys and the audit log stay, and the audit log gets exactly one
// entry. Only the administrator may.
func TestResetAll(t *testing.T) {
	f := v1WriteSetup(t) // Nordwind, administrator, service account with delivery and read key
	pia := testkit.TestUser(t, f.r, "pia", model.RoleMaintainer, testPassword)
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	testkit.Update(t, f.r, func(tx store.Tx) error {
		if err := tx.SetMaintainers("A-001", []store.Maintainer{{Kind: store.MaintAccount, Ref: pia.ID, At: now, By: f.adm.ID}}); err != nil {
			return err
		}
		return tx.PutPlanState(&model.PlanState{ID: "p1", Name: "Ende 2027", Date: "2027-12-31", CreatedAt: now, CreatedBy: f.adm.ID, ChangedAt: now, ChangedBy: f.adm.ID})
	})
	architect := loggedIn(t, f.sv, model.RoleArchitect)
	admin := loggedIn(t, f.sv, model.RoleAdmin)

	before := takeResetSnapshot(t, f.r)
	if before.elements == 0 || before.relations == 0 || len(before.maintainers) != 1 || len(before.plans) != 1 || len(before.tokens) != 2 {
		t.Fatalf("setup incomplete: %d elements, %d relations, maintainers %v, plans %d, keys %d",
			before.elements, before.relations, before.maintainers, len(before.plans), len(before.tokens))
	}
	// the architect may not; nothing changes
	if rec := call(architect, "POST", "/api/reset", "", nil); rec.Code != 403 {
		t.Fatalf("architect: %d %s", rec.Code, rec.Body.String())
	}
	if again := takeResetSnapshot(t, f.r); again.elements != before.elements || again.relations != before.relations ||
		!same(t, again.maintainers, before.maintainers) || !same(t, again.plans, before.plans) ||
		!same(t, again.users, before.users) || !same(t, again.tokens, before.tokens) || !same(t, again.audit, before.audit) {
		t.Fatal("refused reset changed the data")
	}

	if rec := call(admin, "POST", "/api/reset", "", nil); rec.Code != 200 {
		t.Fatalf("administrator: %d %s", rec.Code, rec.Body.String())
	}
	after := takeResetSnapshot(t, f.r)
	if after.elements != 0 || after.relations != 0 || after.sources != 0 {
		t.Errorf("landscape left: %d elements, %d relations, %d sources", after.elements, after.relations, after.sources)
	}
	if len(after.maintainers) != 0 || len(after.plans) != 0 {
		t.Errorf("maintaining accounts %v or plan states %v left", after.maintainers, after.plans)
	}
	if !same(t, after.users, before.users) {
		t.Error("accounts changed")
	}
	if !same(t, after.tokens, before.tokens) {
		t.Error("access keys changed")
	}
	if len(after.audit) != len(before.audit)+1 || !same(t, after.audit[:len(before.audit)], before.audit) ||
		after.audit[len(before.audit)].Action != "reset_all" {
		t.Errorf("audit log: %d entries before, %d after, expected the old ones and one 'reset_all'", len(before.audit), len(after.audit))
	}
}
