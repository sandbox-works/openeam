package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// After an initial password (new account, new initial password, emergency
// access) the server only allows ‘Change password’, ‘Log out’ and the status.
// The first administrator from the setup chooses their own password and is not
// affected.
func TestForcePasswordChange(t *testing.T) {
	r := testkit.NewRepo(t)
	sv := &Server{repo: r}
	code, err := sv.PrepareSetup()
	if err != nil {
		t.Fatal(err)
	}
	h := sv.Routes()
	rec := call(h, "POST", "/api/auth/setup", `{"code":"`+code+`","username":"verwalter","password":"`+testPassword+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	adm := withCookie(rec.Result().Cookies()[0])
	if rec := call(h, "GET", "/api/state", "", adm); rec.Code != 200 {
		t.Errorf("first administrator need not change: %d %s", rec.Code, rec.Body.String())
	}

	// create account: flag set
	rec = call(h, "POST", "/api/users", `{"username":"lea","displayName":"Lea Leser","role":"architect"}`, adm)
	var created struct {
		User     AccountView
		Password string
	}
	json.Unmarshal(rec.Body.Bytes(), &created)
	start := created.Password
	mustChange := func(want bool) {
		t.Helper()
		testkit.View(t, r, func(tx store.Tx) error {
			u, _ := tx.UserByName("lea")
			if u.MustChangePassword != want {
				t.Errorf("flag = %v, want %v", u.MustChangePassword, want)
			}
			return nil
		})
	}
	mustChange(true)
	c1 := loginCookie(t, h, "lea", start) // login works
	c2 := loginCookie(t, h, "lea", start) // second device
	var st AuthStatus
	json.Unmarshal(call(h, "GET", "/api/auth/status", "", withCookie(c1)).Body.Bytes(), &st)
	if st.User == nil || !st.User.MustChangePassword {
		t.Errorf("status: %+v", st.User)
	}

	// every other endpoint: 403 with a clear message, also those the
	// role would otherwise be allowed
	patterns := make([]string, 0, len(endpointTable))
	for p := range endpointTable {
		patterns = append(patterns, p)
	}
	sort.Strings(patterns)
	for _, p := range patterns {
		if mustChangeRoutes[p] {
			continue
		}
		m, path, _ := strings.Cut(p, " ")
		rec := call(h, m, path, "{}", withCookie(c1))
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"mustChange":true`) ||
			!strings.Contains(rec.Body.String(), "Bitte zuerst ein eigenes Passwort wählen") {
			t.Errorf("%s with initial password: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	if len(mustChangeRoutes) != 2 || !mustChangeRoutes["POST /api/auth/password"] || !mustChangeRoutes["POST /api/auth/logout"] {
		t.Errorf("allowed endpoints: %v", mustChangeRoutes)
	}

	// new password equal to the initial password: rejected
	pw := func(c *http.Cookie, old, newPW string) *http.Response {
		return call(h, "POST", "/api/auth/password", `{"oldPassword":"`+old+`","newPassword":"`+newPW+`"}`, withCookie(c)).Result()
	}
	if res := pw(c1, start, start); res.StatusCode != 400 {
		t.Errorf("same password: %d", res.StatusCode)
	}
	rec = call(h, "POST", "/api/auth/password", `{"oldPassword":"`+start+`","newPassword":"`+start+`"}`, withCookie(c1))
	if !strings.Contains(rec.Body.String(), "unterscheiden") || !strings.Contains(rec.Body.String(), `"field":"newPassword"`) {
		t.Errorf("message: %s", rec.Body.String())
	}
	mustChange(true)

	// change: flag gone, this device keeps working, the other one is logged out
	if res := pw(c1, start, "leas-eigenes-passwort"); res.StatusCode != 200 {
		t.Fatalf("change: %d", res.StatusCode)
	}
	mustChange(false)
	if rec := call(h, "GET", "/api/state", "", withCookie(c1)); rec.Code != 200 {
		t.Errorf("after the change: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "GET", "/api/state", "", withCookie(c2)); rec.Code != 401 {
		t.Errorf("second device after the change: %d", rec.Code)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		var found bool
		for _, e := range au {
			found = found || (e.Action == "password_changed" && e.Object == "lea" && e.Detail == "Startpasswort durch eigenes ersetzt")
		}
		if !found {
			t.Error("audit log without „Startpasswort durch eigenes ersetzt“")
		}
		return nil
	})

	// new initial password by the administrator: flagged again; logout works
	rec = call(h, "POST", "/api/users/update", `{"id":"`+created.User.ID+`","resetPassword":true}`, adm)
	var reset struct{ Password string }
	json.Unmarshal(rec.Body.Bytes(), &reset)
	mustChange(true)
	c3 := loginCookie(t, h, "lea", reset.Password)
	if rec := call(h, "GET", "/api/state", "", withCookie(c3)); rec.Code != 403 {
		t.Errorf("after new initial password: %d", rec.Code)
	}
	if rec := call(h, "POST", "/api/auth/logout", "", withCookie(c3)); rec.Code != 200 {
		t.Errorf("logout with initial password: %d %s", rec.Code, rec.Body.String())
	}

	// emergency access: flagged as well
	if _, err := EmergencyResetPassword(r, "verwalter", time.Now()); err != nil {
		t.Fatal(err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if u, _ := tx.UserByName("verwalter"); !u.MustChangePassword {
			t.Error("emergency access without flag")
		}
		return nil
	})

}

// Upgrade to schema 4: existing accounts need not change their password.
func TestSQLiteUpgradePasswordChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt.db")
	ms, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		ms[0].SQL, ms[1].SQL, ms[2].SQL,
		`INSERT INTO schema_migrations VALUES (1, 'x'), (2, 'x'), (3, 'x')`,
		`INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, external_id, created_at)
		 VALUES ('u1', 'max', 'Max', 'administrator', 'x', 1, 'lokal', '', '2026-11-07T10:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	r := testkit.OpenSQLite(t, path)
	testkit.View(t, r, func(tx store.Tx) error {
		u, err := tx.UserByName("max")
		if err != nil || u == nil || u.MustChangePassword {
			t.Errorf("account after upgrade: %+v %v", u, err)
		}
		return nil
	})
}
