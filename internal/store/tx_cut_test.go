package store_test

import (
	"errors"
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

func methodNames(t reflect.Type) []string {
	var out []string
	for i := range t.NumMethod() {
		out = append(out, t.Method(i).Name)
	}
	sort.Strings(out)
	return out
}

// TestTxCut (multi-tenant mode): the transaction is cut into the account side
// and the data side. The data side has no access to passwords, sessions,
// failed attempts or keys and cannot write accounts; the account side cannot
// touch the landscape. Both share only reading accounts and the audit log, and
// Tx is exactly their union with the role of the file (FileTx).
func TestTxCut(t *testing.T) {
	data := methodNames(reflect.TypeFor[store.DataTx]())
	acc := methodNames(reflect.TypeFor[store.AccountTx]())
	shared := append(methodNames(reflect.TypeFor[store.AccountReader]()), methodNames(reflect.TypeFor[store.AuditTx]())...)
	sort.Strings(shared)

	accountOnly := []string{"UserByName", "UserCount", "PutUser",
		"Session", "PutSession", "DeleteSession", "DeleteUserSessions", "DeleteExpiredSessions",
		"LoginFailure", "PutLoginFailure", "DeleteLoginFailure", "ClearLoginFailures",
		"Token", "Tokens", "PutToken"}
	for _, m := range accountOnly {
		if slices.Contains(data, m) {
			t.Errorf("DataTx has the account method %s", m)
		}
		if !slices.Contains(acc, m) {
			t.Errorf("AccountTx lacks %s", m)
		}
	}
	for _, m := range data {
		if slices.Contains(acc, m) && !slices.Contains(shared, m) {
			t.Errorf("%s is on both sides but neither reading accounts nor the audit log", m)
		}
	}
	for _, m := range []string{"Element", "PutElement", "Relation", "Sources", "SetSource", "Reset", "Maintainers", "PlanStates", "Mapping", "Imports"} {
		if slices.Contains(acc, m) {
			t.Errorf("AccountTx has the landscape method %s", m)
		}
	}
	for _, m := range []string{"Tenants", "Tenant", "CreateTenant", "Memberships", "Members", "PutMembership", "DeleteMembership", "DeleteTenantSessions", "SetTenantStatus", "DeleteSessionsOf"} {
		if slices.Contains(data, m) {
			t.Errorf("DataTx has the tenant method %s", m)
		}
		if !slices.Contains(acc, m) {
			t.Errorf("AccountTx lacks %s", m)
		}
	}
	file := methodNames(reflect.TypeFor[store.FileTx]())
	union := slices.Compact(slices.Sorted(slices.Values(append(append(slices.Clone(data), acc...), file...))))
	if all := methodNames(reflect.TypeFor[store.Tx]()); !slices.Equal(all, union) {
		t.Errorf("Tx is not the union of AccountTx, DataTx and FileTx:\nTx    %v\nunion %v", all, union)
	}
}

// TestStoresOfOneFile: AccountsOf and DataOf open their transactions on the
// same file (one tenant): what one side writes, the other reads; Update
// commits, Preview and a failed Update do not.
func TestStoresOfOneFile(t *testing.T) {
	r := testkit.NewRepo(t)
	acc, data := store.AccountsOf(r), store.DataOf(r)
	if data.Location() != r.Location() {
		t.Errorf("location %q, want %q", data.Location(), r.Location())
	}
	if err := acc.Update(func(tx store.AccountTx) error {
		return tx.PutUser(&model.User{ID: "u1", Username: "anna", Role: model.RoleArchitect, Active: true, CreatedAt: testkit.Now})
	}); err != nil {
		t.Fatal(err)
	}
	put := func(key string) func(tx store.DataTx) error {
		return func(tx store.DataTx) error {
			return tx.PutElement(&model.Element{Key: key, Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
		}
	}
	if err := data.Update(put("A-1")); err != nil {
		t.Fatal(err)
	}
	if err := data.Preview(put("A-2")); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := data.Update(func(tx store.DataTx) error { _ = put("A-3")(tx); return boom }); !errors.Is(err, boom) {
		t.Fatalf("failed update: %v", err)
	}
	if err := data.View(func(tx store.DataTx) error {
		u, err := tx.User("u1")
		if err != nil || u == nil || u.Username != "anna" {
			t.Errorf("data side does not read the account: %v %v", u, err)
		}
		for key, want := range map[string]bool{"A-1": true, "A-2": false, "A-3": false} {
			e, err := tx.Element(key)
			if err != nil || (e != nil) != want {
				t.Errorf("%s: present %v, want %v (%v)", key, e != nil, want, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := acc.View(func(tx store.AccountTx) error {
		n, err := tx.UserCount()
		if err != nil || n != 1 {
			t.Errorf("accounts: %d %v", n, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
