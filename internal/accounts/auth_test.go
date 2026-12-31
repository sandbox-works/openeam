package accounts_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// prodIterations holds the program's value before TestMain lowers it for
// fast tests. The program itself has no switch for it; only test files change
// pbkdf2Iterations.
var prodIterations = accounts.PBKDF2Iterations

func TestPasswordHash(t *testing.T) {
	if prodIterations != 600_000 {
		t.Errorf("program uses %d iterations, 600 000 is the fixed value", prodIterations)
	}
	h, err := accounts.HashPassword("richtig-langes-passwort")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^pbkdf2-sha256\$1000\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`).MatchString(h) {
		t.Errorf("format: %s", h)
	}
	if strings.Contains(h, "richtig") {
		t.Error("plain text in the hash")
	}
	if ok, rehash := accounts.CheckPassword(h, "richtig-langes-passwort"); !ok || rehash {
		t.Errorf("correct password: ok=%v rehash=%v", ok, rehash)
	}
	if ok, _ := accounts.CheckPassword(h, "richtig-langes-passworT"); ok {
		t.Error("wrong password accepted")
	}
	if h2, _ := accounts.HashPassword("richtig-langes-passwort"); h2 == h {
		t.Error("same salt for two hashes")
	}
	// fewer iterations than today: valid, but to be recomputed
	old, _ := accounts.HashWith("altes-passwort-123", []byte("0123456789abcdef"), 500)
	if ok, rehash := accounts.CheckPassword(old, "altes-passwort-123"); !ok || !rehash {
		t.Errorf("old hash: ok=%v rehash=%v", ok, rehash)
	}
	for _, bad := range []string{"", "x", "bcrypt$1$a$b", "pbkdf2-sha256$0$AA$AA", "pbkdf2-sha256$x$AA$AA",
		"pbkdf2-sha256$1000$!!$AA", strings.Replace(h, "$1000$", "$1001$", 1)} {
		if ok, _ := accounts.CheckPassword(bad, "richtig-langes-passwort"); ok {
			t.Errorf("broken hash %q accepted", bad)
		}
	}
}

func TestPasswordRules(t *testing.T) {
	for pw, want := range map[string]string{
		"kurz":                         "mindestens 12",
		"elf-zeichen":                  "mindestens 12",
		"zwölf-zeich":                  "mindestens 12", // 11 characters, 12 bytes
		"zwölf-zeiche":                 "",              // 12 characters
		strings.Repeat("a", 257):       "höchstens 256",
		"max.muster12":                 "Benutzername",
		"MAX.MUSTER-26":                "Benutzername",
		"max.muster-ist-architekt":     "",
		"Passwort1234":                 "zu bekannt",
		"123456789012":                 "zu bekannt",
		"ganz normaler satz ohne zahl": "",
	} {
		err := accounts.ValidatePassword("max.muster", pw)
		switch {
		case want == "" && err != nil:
			t.Errorf("%q rejected: %v", pw, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%q: %v, expected %q", pw, err, want)
		}
	}
}

func TestUsername(t *testing.T) {
	for in, want := range map[string]string{
		"  Max ":                "max",
		"m.muster@firma":        "m.muster@firma",
		"jürgen_k-2":            "jürgen_k-2",
		"x":                     "",
		"mit leerzeichen":       "",
		"semi;kolon":            "",
		strings.Repeat("a", 65): "",
		"ÄRGER.ß":               "ärger.ß",
		"Øystein":               "",
		"josé":                  "",
		"name+test":             "",
		"tab\tname":             "",
	} {
		got, err := accounts.NormalizeUsername(in)
		if want == "" {
			if err == nil {
				t.Errorf("%q accepted as %q", in, got)
			}
		} else if err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
}

func TestCreateAccount(t *testing.T) {
	r := testkit.NewRepo(t)
	u := testkit.TestUser(t, r, " Anna ", model.RoleArchitect, "ein-gutes-passwort")
	if u.Username != "anna" || u.DisplayName != "ANNA" || !u.Active || u.AuthSource != accounts.AuthLocal || !u.CreatedAt.Equal(testkit.Now) {
		t.Errorf("account: %+v", u)
	}
	for name, in := range map[string]accounts.NewUser{
		"doppelt":  {Username: "ANNA", Role: model.RoleReader, Password: "ein-gutes-passwort"},
		"Rolle":    {Username: "bob", Role: "chef", Password: "ein-gutes-passwort"},
		"Passwort": {Username: "bob", Role: model.RoleReader, Password: "kurz"},
		"name":     {Username: "b", Role: model.RoleReader, Password: "ein-gutes-passwort"},
	} {
		err := r.Update(func(tx store.Tx) error { _, err := accounts.CreateUser(tx, in, testkit.Now); return err })
		if _, ok := err.(*model.UserError); !ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	// without display name: user name
	b := testkit.TestUser(t, r, "bob", model.RoleReader, "ein-gutes-passwort")
	testkit.View(t, r, func(tx store.Tx) error {
		if u, _ := tx.UserByName("bob"); u == nil || u.ID != b.ID {
			t.Errorf("bob: %+v", u)
		}
		if n, _ := tx.UserCount(); n != 2 {
			t.Errorf("%d accounts", n)
		}
		return nil
	})
}

func TestSetup(t *testing.T) {
	code := accounts.NewSetupCode()
	if !regexp.MustCompile(`^\d{4}-\d{4}$`).MatchString(code) {
		t.Errorf("code %q", code)
	}
	if !accounts.SameSetupCode(code, " "+strings.ReplaceAll(code, "-", "")+" ") || accounts.SameSetupCode(code, "") || accounts.SameSetupCode("", "") {
		t.Error("comparison of the setup code")
	}
	r := testkit.NewRepo(t)
	in := accounts.NewUser{Username: "Max", DisplayName: "Max Muster", Role: model.RoleReader, Password: "ein-gutes-passwort"}
	setup := func(given string) error {
		return r.Update(func(tx store.Tx) error {
			_, err := accounts.SetupFirstAdmin(tx, code, given, in, "127.0.0.1", testkit.Now)
			return err
		})
	}
	if err := setup("0000-0000"); err == nil || !strings.Contains(err.Error(), "Einrichtungscode") {
		t.Errorf("wrong code: %v", err)
	}
	if err := setup(code); err != nil {
		t.Fatal(err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		u, _ := tx.UserByName("max")
		if u == nil || u.Role != model.RoleAdmin || u.DisplayName != "Max Muster" {
			t.Errorf("first administrator: %+v", u)
		}
		if au, _ := tx.Audit(); len(au) != 1 || au[0].Action != "setup" || au[0].UserID != u.ID {
			t.Errorf("audit log: %+v", au)
		}
		return nil
	})
	// a second time does not work, even with the correct code
	in.Username = "zweiter"
	if err := setup(code); err == nil || !strings.Contains(err.Error(), "schon erledigt") {
		t.Errorf("second setup: %v", err)
	}
}

func TestLogin(t *testing.T) {
	r := testkit.NewRepo(t)
	u := testkit.TestUser(t, r, "max", model.RoleAdmin, "ein-gutes-passwort")
	res := testkit.Login(t, r, " Max", "ein-gutes-passwort", "127.0.0.1", testkit.Now)
	if !res.OK() || res.User.ID != u.ID || len(res.Token) < 40 {
		t.Fatalf("login: %+v", res)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if s, _ := tx.Session(res.Token); s != nil {
			t.Error("session key stored in plain text")
		}
		s, _ := tx.Session(accounts.TokenHash(res.Token))
		if s == nil || s.UserID != u.ID || !s.ExpiresAt.Equal(testkit.Now.Add(7*24*time.Hour)) {
			t.Errorf("session: %+v", s)
		}
		if u, _ := tx.User(u.ID); !u.LastLoginAt.Equal(testkit.Now) {
			t.Errorf("last login: %v", u.LastLoginAt)
		}
		if au, _ := tx.Audit(); len(au) != 1 || au[0].Action != "login" || au[0].Remote != "127.0.0.1" {
			t.Errorf("audit log: %+v", au)
		}
		return nil
	})
	// wrong password and unknown name: same message
	bad := testkit.Login(t, r, "max", "falsch-falsch-falsch", "127.0.0.1", testkit.Now)
	unknown := testkit.Login(t, r, "niemand", "falsch-falsch-falsch", "127.0.0.1", testkit.Now)
	if bad.OK() || unknown.OK() || bad.Message.Key != accounts.MsgBadLogin || unknown.Message.Key != accounts.MsgBadLogin || bad.Token != "" {
		t.Errorf("failed attempts: %+v / %+v", bad, unknown)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if f, _ := tx.LoginFailure(accounts.UnknownNameKey("niemand"), "127.0.0.1"); f == nil || f.Count != 1 {
			t.Errorf("unknown name not counted: %+v", f)
		}
		// known account: with account and name; unknown name: without the
		// typed text (could be a password)
		au, _ := tx.Audit()
		if e := au[len(au)-2]; e.Action != "login_failed" || e.UserID != u.ID || e.Object != "max" ||
			!strings.HasPrefix(e.Detail, "falsches Passwort") {
			t.Errorf("audit log failed attempt known account: %+v", e)
		}
		if e := au[len(au)-1]; e.Action != "login_failed" || e.UserID != "" || e.Object != "" ||
			strings.Contains(e.Detail, "niemand") || !strings.HasPrefix(e.Detail, "unbekannter Benutzername") {
			t.Errorf("audit log failed attempt unknown name: %+v", e)
		}
		return nil
	})
	// locked account: own message with the correct password, no session
	testkit.Update(t, r, func(tx store.Tx) error {
		u, _ := tx.User(u.ID)
		u.Active = false
		return tx.PutUser(u)
	})
	if res := testkit.Login(t, r, "max", "ein-gutes-passwort", "127.0.0.1", testkit.Now); res.OK() || !strings.Contains(res.Message.In(lang.Default), "gesperrt") {
		t.Errorf("locked account: %+v", res)
	}
}

// Lockout per user name and sender address: guessing
// from another computer does not lock the administrator out on their own
// computer.
func TestLoginLockout(t *testing.T) {
	r := testkit.NewRepo(t)
	testkit.TestUser(t, r, "max", model.RoleAdmin, "ein-gutes-passwort")
	const attacker, ownAddr = "203.0.113.9", "127.0.0.1"
	at := testkit.Now
	for i := 1; i <= 4; i++ {
		if res := testkit.Login(t, r, "max", "geraten-geraten", attacker, at); res.Message.Key != accounts.MsgBadLogin {
			t.Fatalf("attempt %d: %+v", i, res)
		}
	}
	res := testkit.Login(t, r, "max", "geraten-geraten", attacker, at)
	if !res.LockedUntil.Equal(at.Add(15*time.Minute)) || !strings.Contains(res.Message.In(lang.Default), "Zu viele Fehlversuche") {
		t.Fatalf("5th attempt: %+v", res)
	}
	// locked out: even the correct password does not help from the other computer
	if res := testkit.Login(t, r, "max", "ein-gutes-passwort", attacker, at.Add(14*time.Minute)); res.OK() || res.LockedUntil.IsZero() {
		t.Errorf("logged in despite lockout: %+v", res)
	}
	// from the own computer it works at once
	if res := testkit.Login(t, r, "max", "ein-gutes-passwort", ownAddr, at.Add(time.Minute)); !res.OK() {
		t.Errorf("own computer locked out: %+v", res)
	}
	// after 15 minutes it also works from the other computer, the counter starts again
	if res := testkit.Login(t, r, "max", "geraten-geraten", attacker, at.Add(15*time.Minute)); res.Message.Key != accounts.MsgBadLogin {
		t.Errorf("after expiry: %+v", res)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if f, _ := tx.LoginFailure("max", attacker); f.Count != 1 || !f.LockedUntil.IsZero() {
			t.Errorf("counter after expiry: %+v", f)
		}
		return nil
	})
	if res := testkit.Login(t, r, "max", "ein-gutes-passwort", attacker, at.Add(16*time.Minute)); !res.OK() {
		t.Errorf("correct password after expiry: %+v", res)
	}
	// success resets the counter
	testkit.View(t, r, func(tx store.Tx) error {
		if f, _ := tx.LoginFailure("max", attacker); f != nil {
			t.Errorf("counter after success: %+v", f)
		}
		return nil
	})
	// failed attempts older than 15 minutes no longer count
	for i := 0; i < 4; i++ {
		testkit.Login(t, r, "max", "geraten-geraten", attacker, at.Add(time.Hour))
	}
	if res := testkit.Login(t, r, "max", "geraten-geraten", attacker, at.Add(2*time.Hour)); !res.LockedUntil.IsZero() {
		t.Errorf("old failed attempts counted: %+v", res)
	}
	// Emergency access: lift the lockout of a name
	for i := 0; i < 5; i++ {
		testkit.Login(t, r, "max", "geraten-geraten", ownAddr, at.Add(3*time.Hour))
	}
	if res := testkit.Login(t, r, "max", "ein-gutes-passwort", ownAddr, at.Add(3*time.Hour)); res.OK() {
		t.Fatal("lockout has no effect")
	}
	testkit.Update(t, r, func(tx store.Tx) error { return tx.ClearLoginFailures("max") })
	if res := testkit.Login(t, r, "max", "ein-gutes-passwort", ownAddr, at.Add(3*time.Hour)); !res.OK() {
		t.Errorf("after lifting: %+v", res)
	}
}

// At login a hash with fewer iterations is recomputed.
func TestLoginRehash(t *testing.T) {
	r := testkit.NewRepo(t)
	u := testkit.TestUser(t, r, "anna", model.RoleReader, "ein-gutes-passwort")
	testkit.Update(t, r, func(tx store.Tx) error {
		u, _ := tx.User(u.ID)
		u.PasswordHash, _ = accounts.HashWith("ein-gutes-passwort", []byte("0123456789abcdef"), 500)
		return tx.PutUser(u)
	})
	if res := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now); !res.OK() {
		t.Fatal(res.Message.In(lang.Default))
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if u, _ := tx.User(u.ID); !strings.HasPrefix(u.PasswordHash, "pbkdf2-sha256$1000$") {
			t.Errorf("not recomputed: %s", u.PasswordHash)
		}
		return nil
	})
	if res := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now); !res.OK() {
		t.Error("cannot log in after recomputing")
	}
}

func TestSessions(t *testing.T) {
	r := testkit.NewRepo(t)
	u := testkit.TestUser(t, r, "anna", model.RoleArchitect, "ein-gutes-passwort")
	token := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now).Token
	who := func(tok string, at time.Time) *model.User {
		t.Helper()
		var got *model.User
		testkit.Update(t, r, func(tx store.Tx) (err error) { got, err = accounts.SessionUser(tx, tok, at); return err })
		return got
	}
	lastSeen := func() time.Time {
		var s *model.Session
		testkit.View(t, r, func(tx store.Tx) (err error) { s, err = tx.Session(accounts.TokenHash(token)); return err })
		if s == nil {
			return time.Time{}
		}
		return s.LastSeenAt
	}
	if g := who(token, testkit.Now.Add(30*time.Second)); g == nil || g.ID != u.ID {
		t.Fatalf("session: %+v", g)
	}
	if !lastSeen().Equal(testkit.Now) {
		t.Error("already written after 30 seconds")
	}
	who(token, testkit.Now.Add(2*time.Minute))
	if !lastSeen().Equal(testkit.Now.Add(2 * time.Minute)) {
		t.Error("not written after 2 minutes")
	}
	if who("", testkit.Now) != nil || who("unbekannt", testkit.Now) != nil {
		t.Error("empty or unknown key accepted")
	}
	// used every 11 hours: lasts until the end after 7 days
	at := testkit.Now
	for at.Add(11 * time.Hour).Before(testkit.Now.Add(7 * 24 * time.Hour)) {
		at = at.Add(11 * time.Hour)
		if who(token, at) == nil {
			t.Fatalf("session ended too early: %v", at)
		}
	}
	if who(token, testkit.Now.Add(7*24*time.Hour)) != nil {
		t.Error("session still valid after 7 days")
	}
	if !lastSeen().IsZero() {
		t.Error("expired session not deleted")
	}
	// 12 hours without access
	t2 := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now).Token
	if who(t2, testkit.Now.Add(12*time.Hour)) != nil {
		t.Error("still valid after 12 hours without access")
	}
	// locked account: session ends
	t3 := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now).Token
	testkit.Update(t, r, func(tx store.Tx) error {
		u, _ := tx.User(u.ID)
		u.Active = false
		return tx.PutUser(u)
	})
	if who(t3, testkit.Now.Add(time.Minute)) != nil {
		t.Error("session of a locked account valid")
	}
	// logout ends at once and is written to the audit log
	testkit.Update(t, r, func(tx store.Tx) error {
		u, _ := tx.User(u.ID)
		u.Active = true
		return tx.PutUser(u)
	})
	t4 := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now).Token
	testkit.Update(t, r, func(tx store.Tx) error { return accounts.Logout(tx, t4, "x", testkit.Now.Add(time.Second)) })
	if who(t4, testkit.Now.Add(2*time.Second)) != nil {
		t.Error("still valid after logout")
	}
	testkit.Update(t, r, func(tx store.Tx) error { return accounts.Logout(tx, t4, "x", testkit.Now) }) // twice: no error
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		if last := au[len(au)-1]; last.Action != "logout" || last.UserID != u.ID || last.Object != "anna" {
			t.Errorf("audit log: %+v", last)
		}
		return nil
	})
}

func TestOwnPassword(t *testing.T) {
	r := testkit.NewRepo(t)
	testkit.TestUser(t, r, "anna", model.RoleReader, "ein-gutes-passwort")
	here := testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now).Token
	other := testkit.Login(t, r, "anna", "ein-gutes-passwort", "y", testkit.Now).Token
	change := func(oldPw, newPw string) error {
		return r.Update(func(tx store.Tx) error {
			u, _ := accounts.SessionUser(tx, here, testkit.Now)
			return accounts.ChangeOwnPassword(tx, u, oldPw, newPw, here, "x", testkit.Now)
		})
	}
	if err := change("falsch-falsch-falsch", "ein-neues-passwort"); err == nil || !strings.Contains(err.Error(), "bisherige") {
		t.Errorf("wrong old password: %v", err)
	}
	if err := change("ein-gutes-passwort", "kurz"); err == nil {
		t.Error("too short new password accepted")
	}
	if err := change("ein-gutes-passwort", "ein-neues-passwort"); err != nil {
		t.Fatal(err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if s, _ := tx.Session(accounts.TokenHash(here)); s == nil || !s.CreatedAt.Equal(testkit.Now) {
			t.Errorf("current session: %+v", s)
		}
		if s, _ := tx.Session(accounts.TokenHash(other)); s != nil {
			t.Error("other session not ended")
		}
		return nil
	})
	if testkit.Login(t, r, "anna", "ein-gutes-passwort", "x", testkit.Now).OK() || !testkit.Login(t, r, "anna", "ein-neues-passwort", "x", testkit.Now).OK() {
		t.Error("password change has no effect")
	}
}

// Rights table, written down here again independently of the code: L = reader,
// A = architect, V = administrator.
func TestRights(t *testing.T) {
	want := map[accounts.Action]string{
		accounts.ActView:           "LAVP",
		accounts.ActOwnPassword:    "LAVP",
		accounts.ActEditElement:    "AV", // maintainer only on own elements: condRights, test below
		accounts.ActCreateElement:  "AV",
		accounts.ActDeleteElement:  "AV",
		accounts.ActImport:         "AV",
		accounts.ActNewSourcePrio:  "AV",
		accounts.ActSetPriority:    "V",
		accounts.ActBackup:         "AV",
		accounts.ActExport:         "LPAV",
		accounts.ActReset:          "V",
		accounts.ActManageUsers:    "V",
		accounts.ActViewAudit:      "V",
		accounts.ActViewServerInfo: "V",
		accounts.ActAPIRead:        "LAVP",
		accounts.ActAPIDeliver:     "", // delivery key only
		accounts.ActSetMaintainers: "AV",
		accounts.ActEditPlans:      "AV", // not the maintainer
		accounts.ActDecide:         "V",  // portfolio decision
	}
	if len(want) != len(accounts.Rights) {
		t.Errorf("table in the test has %d actions, the code %d", len(want), len(accounts.Rights))
	}
	roles := map[string]string{"L": model.RoleReader, "A": model.RoleArchitect, "V": model.RoleAdmin, "P": model.RoleMaintainer}
	for a, w := range want {
		for short, role := range roles {
			u := &model.User{Role: role, Active: true}
			if got := accounts.Allowed(u, a, nil); got != strings.Contains(w, short) {
				t.Errorf("%s may %s: %v, expected %v", accounts.RoleLabel(lang.Default, role), a, got, !got)
			}
			u.Active = false
			if accounts.Allowed(u, a, nil) {
				t.Errorf("locked %s may %s", accounts.RoleLabel(lang.Default, role), a)
			}
		}
		if accounts.Allowed(nil, a, nil) || accounts.Allowed(&model.User{Role: "gast", Active: true}, a, nil) || maintenance.AllowedRoute(&model.User{Role: "gast", Active: true}, a) {
			t.Errorf("allowed without account or with unknown role: %s", a)
		}
		if accounts.Allowed(&model.User{Role: model.RoleAdmin, Kind: model.KindService, Active: true}, a, nil) || maintenance.AllowedRoute(&model.User{Role: model.RoleMaintainer, Kind: model.KindService, Active: true}, a) {
			t.Errorf("service account may %s without a key", a)
		}
		// endpoint allowed in principle: by role, for the maintainer additionally
		// ‘element-pflegen’ with a check per element
		for short, role := range roles {
			want := strings.Contains(w, short) || role == model.RoleMaintainer && a == accounts.ActEditElement
			if got := maintenance.AllowedRoute(&model.User{Role: role, Active: true}, a); got != want {
				t.Errorf("%s calls %s: %v, expected %v", accounts.RoleLabel(lang.Default, role), a, got, want)
			}
			if maintenance.AllowedRoute(&model.User{Role: role}, a) {
				t.Errorf("locked %s calls %s", accounts.RoleLabel(lang.Default, role), a)
			}
		}
	}
}

func TestAccountManagement(t *testing.T) {
	r := testkit.NewRepo(t)
	adm := testkit.TestUser(t, r, "max", model.RoleAdmin, "ein-gutes-passwort")
	var lea *model.User
	var pw string
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		lea, pw, err = accounts.AdminCreateUser(tx, adm, accounts.NewUser{Username: "Lea", DisplayName: "Lea Leser", Role: model.RoleReader}, "x", testkit.Now)
		return err
	})
	if lea.Username != "lea" || lea.Role != model.RoleReader || !regexp.MustCompile(`^[a-km-zA-HJ-NP-Z2-9]{4}(-[a-km-zA-HJ-NP-Z2-9]{4}){3}$`).MatchString(pw) {
		t.Errorf("created: %+v, initial password %q", lea, pw)
	}
	tok := testkit.Login(t, r, "lea", pw, "x", testkit.Now).Token
	if tok == "" {
		t.Fatal("login with initial password")
	}
	if err := r.Update(func(tx store.Tx) error {
		_, _, err := accounts.AdminCreateUser(tx, adm, accounts.NewUser{Username: "LEA", Role: model.RoleReader}, "x", testkit.Now)
		return err
	}); err == nil {
		t.Error("duplicate name created")
	}
	change := func(actor *model.User, ch accounts.UserChange) (string, error) {
		var p string
		err := r.Update(func(tx store.Tx) (err error) {
			p, err = accounts.AdminUpdateUser(tx, actor, ch, "x", testkit.Now)
			return err
		})
		return p, err
	}
	str := func(s string) *string { return &s }
	flag := func(b bool) *bool { return &b }
	alive := func(token string) bool {
		var u *model.User
		testkit.Update(t, r, func(tx store.Tx) (err error) { u, err = accounts.SessionUser(tx, token, testkit.Now); return err })
		return u != nil
	}
	// display name: session stays
	if _, err := change(adm, accounts.UserChange{ID: lea.ID, DisplayName: str("Lea L.")}); err != nil || !alive(tok) {
		t.Errorf("display name: %v, session %v", err, alive(tok))
	}
	// role: session ends
	if _, err := change(adm, accounts.UserChange{ID: lea.ID, Role: str(model.RoleArchitect)}); err != nil || alive(tok) {
		t.Errorf("role: %v, session %v", err, alive(tok))
	}
	// lock: session ends, login fails; unlock
	tok = testkit.Login(t, r, "lea", pw, "x", testkit.Now).Token
	if _, err := change(adm, accounts.UserChange{ID: lea.ID, Active: flag(false)}); err != nil || alive(tok) {
		t.Errorf("lock: %v", err)
	}
	if testkit.Login(t, r, "lea", pw, "x", testkit.Now).OK() {
		t.Error("locked account logged in")
	}
	change(adm, accounts.UserChange{ID: lea.ID, Active: flag(true)})
	// new initial password: the old one no longer applies, lockouts lifted
	for i := 0; i < 5; i++ {
		testkit.Login(t, r, "lea", "falsch-falsch-falsch", "x", testkit.Now)
	}
	pw2, err := change(adm, accounts.UserChange{ID: lea.ID, ResetPassword: true})
	if err != nil || pw2 == "" || pw2 == pw {
		t.Fatalf("reset: %q %v", pw2, err)
	}
	if testkit.Login(t, r, "lea", pw, "x", testkit.Now).OK() || !testkit.Login(t, r, "lea", pw2, "x", testkit.Now).OK() {
		t.Error("password after reset")
	}
	// nothing changed: no audit log entry
	if p, err := change(adm, accounts.UserChange{ID: lea.ID, DisplayName: str("Lea L.")}); err != nil || p != "" {
		t.Errorf("without change: %q %v", p, err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		var got []string
		au, _ := tx.Audit()
		for _, e := range au {
			if strings.HasPrefix(e.Action, "account_") {
				got = append(got, e.Action+": "+e.Detail)
			}
		}
		want := []string{"account_created: Rolle Leser", "account_changed: Anzeigename „Lea Leser“ → „Lea L.“",
			"account_changed: Rolle Leser → Architekt", "account_changed: gesperrt", "account_changed: entsperrt", "account_changed: neues Startpasswort"}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("audit log:\n%s", strings.Join(got, "\n"))
		}
		return nil
	})
	// own account: not role and lockout; display name and password yes
	for _, ch := range []accounts.UserChange{{ID: adm.ID, Role: str(model.RoleReader)}, {ID: adm.ID, Active: flag(false)}} {
		if _, err := change(adm, ch); err == nil || !strings.Contains(err.Error(), "anderer Administrator") {
			t.Errorf("own account %+v: %v", ch, err)
		}
	}
	if _, err := change(adm, accounts.UserChange{ID: adm.ID, DisplayName: str("Max M.")}); err != nil {
		t.Error(err)
	}
	// a second administrator may demote the first; the last active administrator stays
	if _, err := change(adm, accounts.UserChange{ID: lea.ID, Role: str(model.RoleAdmin)}); err != nil {
		t.Fatal(err)
	}
	testkit.View(t, r, func(tx store.Tx) (err error) { lea, err = tx.User(lea.ID); return err })
	if _, err := change(lea, accounts.UserChange{ID: adm.ID, Role: str(model.RoleArchitect)}); err != nil {
		t.Errorf("second administrator demotes the first: %v", err)
	}
	ghost := &model.User{ID: "außen", Role: model.RoleAdmin, Active: true} // caller who is not (or no longer) in the data
	if _, err := change(ghost, accounts.UserChange{ID: lea.ID, Active: flag(false)}); err == nil || !strings.Contains(err.Error(), "mindestens ein aktiver Administrator") {
		t.Errorf("last administrator locked: %v", err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if u, _ := tx.User(lea.ID); !u.Active || u.Role != model.RoleAdmin {
			t.Errorf("rejected change stored: %+v", u)
		}
		return nil
	})
	for name, ch := range map[string]accounts.UserChange{"unbekannt": {ID: "x", ResetPassword: true}, "Rolle": {ID: adm.ID, Role: str("chef")}} {
		if _, err := change(lea, ch); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
