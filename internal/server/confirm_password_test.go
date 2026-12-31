package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestConfirmCountsAsFailedAttempt: a wrong own
// password when confirming a new start password counts as a failed attempt
// like a failed sign-in, with the same counter (name and address): after five
// in a row confirming is blocked, even with the right password, and so is
// signing in with this name from this address. The only system administrator
// cannot lock themselves out for good: the open session stays valid, another
// address signs in, -unlock lifts the lock, and after the lock time it ends by
// itself. A right password resets the counter.
func TestConfirmCountsAsFailedAttempt(t *testing.T) {
	m := newMulti(t)
	chefU := m.person(t, "chef", model.RoleAdmin, nil) // the only system administrator
	anna := m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	chef, _ := m.login(t, "chef", 0)
	reset := func(pw string) *http.Response {
		rec := call(chef, "POST", "/api/users/update", `{"id":"`+anna.ID+`","resetPassword":true,"adminPassword":"`+pw+`"}`, nil)
		return rec.Result()
	}
	failures := func() *model.LoginFailure {
		var f *model.LoginFailure
		testkit.View(t, m.central, func(tx store.Tx) (err error) { f, err = tx.LoginFailure("chef", "192.0.2.1"); return err })
		return f
	}
	body := func(r *http.Response) string { var b bytes.Buffer; b.ReadFrom(r.Body); return b.String() }

	// two wrong, then the right one: the counter starts again
	for i := 0; i < 2; i++ {
		reset("falsch")
	}
	if f := failures(); f == nil || f.Count != 2 {
		t.Fatalf("after two wrong confirmations: %+v", f)
	}
	r := reset(testPassword)
	var first struct{ Password string }
	if json.NewDecoder(r.Body).Decode(&first); r.StatusCode != 200 || first.Password == "" {
		t.Fatalf("right confirmation: %d", r.StatusCode)
	}
	if f := failures(); f != nil {
		t.Errorf("counter after the right confirmation: %+v", f)
	}

	for i := 1; i <= 5; i++ {
		r := reset("falsch")
		b := body(r)
		if r.StatusCode != 400 || !strings.Contains(b, `"field":"adminPassword"`) {
			t.Errorf("attempt %d: %d %s", i, r.StatusCode, b)
		}
		if locked := strings.Contains(b, "gesperrt"); locked != (i == 5) {
			t.Errorf("attempt %d: locked %v: %s", i, locked, b)
		}
	}
	if r := reset(testPassword); r.StatusCode != 400 || !strings.Contains(body(r), "gesperrt") {
		t.Error("right password while locked accepted")
	}
	loginCookie(t, m.h, "anna", first.Password) // no further start password was set

	// not locked out for good
	if rec := call(chef, "GET", "/api/users", "", nil); rec.Code != 200 {
		t.Errorf("open session of the administrator after the lock: %d", rec.Code)
	}
	login := func(addr string) int {
		return call(m.h, "POST", "/api/auth/login", `{"username":"chef","password":"`+testPassword+`"}`,
			func(r *http.Request) { r.RemoteAddr = addr }).Code
	}
	if c := login("192.0.2.1:1234"); c == 200 {
		t.Error("sign-in from the same address while locked")
	}
	if c := login("198.51.100.7:1234"); c != 200 {
		t.Errorf("sign-in from another address: %d", c)
	}
	var reject error
	later := time.Now().Add(16 * time.Minute)
	if err := m.central.Preview(func(tx store.Tx) (err error) { // rolled back: the lock stays for the next check
		reject, err = accounts.ConfirmOwnPassword(tx, chefU, testPassword, accounts.ConfirmReset, "192.0.2.1", later)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if reject != nil {
		t.Errorf("after the lock time: %v", reject)
	}
	if err := EmergencyUnlock(m.central, "chef", time.Now()); err != nil {
		t.Fatal(err)
	}
	if r := reset(testPassword); r.StatusCode != 200 {
		t.Errorf("after -unlock: %d %s", r.StatusCode, body(r))
	}

	// the system log names the failed confirmations
	n := 0
	testkit.View(t, m.central, func(tx store.Tx) error {
		es, err := tx.Audit()
		for _, e := range es {
			if e.Action == "confirm_failed" {
				n++
			}
		}
		return err
	})
	if n != 7 {
		t.Errorf("%d entries confirm_failed in the system log, want 7", n)
	}
}

// failingUpdates is a data file whose writing transactions fail while
// fail is set.
type failingUpdates struct {
	store.Repository
	fail *atomic.Bool
}

func (f failingUpdates) Update(fn func(tx store.Tx) error) error {
	if f.fail.Load() {
		return errors.New("data file not writable")
	}
	return f.Repository.Update(fn)
}

// TestStartPasswordTenantAuditFails: if the entry in the audit log of a
// tenant cannot be written, the new start password is set all the same,
// the failure goes into the operations log (tenant_audit_failed), and the
// note for the account stays.
func TestStartPasswordTenantAuditFails(t *testing.T) {
	var fail atomic.Bool
	m := newMultiWith(t, 64, func(open func(string, int64) (store.Repository, error)) func(string, int64) (store.Repository, error) {
		return func(p string, n int64) (store.Repository, error) {
			r, err := open(p, n)
			if err != nil || n != 1 {
				return r, err
			}
			return failingUpdates{r, &fail}, nil
		}
	})
	m.person(t, "chef", model.RoleAdmin, nil)
	anna := m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	if err := m.pool.Data(1).View(func(store.DataTx) error { return nil }); err != nil { // file open, mirror written
		t.Fatal(err)
	}
	var logs bytes.Buffer
	oplog.Setup(&logs, "text")
	t.Cleanup(func() { oplog.Setup(os.Stderr, "text") })
	chef, _ := m.login(t, "chef", 0)
	fail.Store(true)
	rec := call(chef, "POST", "/api/users/update", `{"id":"`+anna.ID+`","resetPassword":true,"adminPassword":"`+testPassword+`"}`, nil)
	fail.Store(false)
	var out struct{ Password string }
	if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || out.Password == "" {
		t.Fatalf("start password despite the failed audit entry: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "event=tenant_audit_failed") || !strings.Contains(logs.String(), "tenant=1") {
		t.Errorf("operations log without tenant_audit_failed:\n%s", logs.String())
	}
	var st AuthStatus
	h := withCookie(loginCookie(t, m.h, "anna", out.Password))
	json.Unmarshal(call(m.h, "GET", "/api/auth/status", "", h).Body.Bytes(), &st)
	if st.User == nil || st.User.PasswordResetAt == "" || !st.User.MustChangePassword {
		t.Errorf("note for the account: %+v", st.User)
	}
	m.pool.Data(1).View(func(tx store.DataTx) error {
		es, _ := tx.Audit()
		for _, e := range es {
			if e.Action == "start_password_reset" {
				t.Error("audit entry written although the file failed")
			}
		}
		return nil
	})
}
