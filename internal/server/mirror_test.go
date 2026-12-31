package server

// The mirror of accounts in the data files of the tenants after changes to
// accounts and service accounts.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestMirrorFollowsAccounts: display name and lock of a person and of a
// service account reach the mirror of every open file they appear in at
// once, not only at the next opening; a tenant they do not appear in stays
// unchanged. A mirror that cannot be written is logged and written at the
// next use of the file.
func TestMirrorFollowsAccounts(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin})
	anna := m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	chef, _ := m.login(t, "chef", 0)
	rec := call(chef, "POST", "/api/service-accounts", `{"username":"monitor","displayName":"Monitor"}`, nil)
	var sa struct{ ID string }
	json.Unmarshal(rec.Body.Bytes(), &sa)
	exp := time.Now().AddDate(0, 6, 0).Format("2006-01-02")
	if rec := call(chef, "POST", "/api/tokens", `{"userId":"`+sa.ID+`","label":"L","role":"read","expires":"`+exp+`","tenant":1}`, nil); rec.Code != 200 {
		t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
	}
	mirror := func(n int64, id string) *model.User {
		var u *model.User
		m.pool.Data(n).View(func(tx store.DataTx) (err error) { u, err = tx.User(id); return err })
		return u
	}
	mirror(1, anna.ID)
	mirror(2, anna.ID) // both files open

	for _, c := range []struct{ path, body string }{
		{"/api/users/update", `{"id":"` + anna.ID + `","displayName":"Anna Neu"}`},
		{"/api/users/update", `{"id":"` + anna.ID + `","active":false}`},
		{"/api/service-accounts/update", `{"id":"` + sa.ID + `","displayName":"Monitor Neu"}`},
		{"/api/service-accounts/update", `{"id":"` + sa.ID + `","active":false}`},
	} {
		if rec := call(chef, "POST", c.path, c.body, nil); rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", c.path, c.body, rec.Code, rec.Body.String())
		}
	}
	// read straight from the open files, without the pool preparing them
	direct := func(n int64, id string) *model.User {
		var u *model.User
		m.pool.Repo(n, func(r store.Repository) error {
			return store.DataOf(r).View(func(tx store.DataTx) (err error) { u, err = tx.User(id); return err })
		})
		return u
	}
	if u := direct(1, anna.ID); u == nil || u.DisplayName != "Anna Neu" || u.Active {
		t.Errorf("anna in the mirror of A: %+v", u)
	}
	if u := direct(1, sa.ID); u == nil || u.DisplayName != "Monitor Neu" || u.Active {
		t.Errorf("service account in the mirror of A: %+v", u)
	}
	if u := direct(2, anna.ID); u != nil {
		t.Errorf("anna in the mirror of B: %+v", u)
	}

	// failing mirror: logged, marked, caught up
	logBuf := captureLog(t)
	failMirror = func(n int64) error { return errors.New("mirror failed") }
	rec = call(chef, "POST", "/api/users/update", `{"id":"`+anna.ID+`","displayName":"Anna Später"}`, nil)
	failMirror = nil
	if rec.Code != 200 || !strings.Contains(logBuf.String(), "event=mirror_failed") || !m.pool.Stale(1) {
		t.Fatalf("failing mirror: %d %s, stale %v, log %s", rec.Code, rec.Body.String(), m.pool.Stale(1), logBuf.String())
	}
	if u := mirror(1, anna.ID); u == nil || u.DisplayName != "Anna Später" || m.pool.Stale(1) {
		t.Errorf("mirror not caught up: %+v, stale %v", u, m.pool.Stale(1))
	}
}
