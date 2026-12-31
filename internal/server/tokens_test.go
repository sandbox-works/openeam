package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestSQLiteUpgradeTokens: upgrade to schema 5: existing accounts become
// persons, existing relations have no creating source, there are no keys.
func TestSQLiteUpgradeTokens(t *testing.T) {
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
		ms[0].SQL, ms[1].SQL, ms[2].SQL, ms[3].SQL,
		`INSERT INTO schema_migrations VALUES (1, 'x'), (2, 'x'), (3, 'x'), (4, 'x')`,
		`INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, external_id, created_at)
		 VALUES ('u1', 'max', 'Max', 'administrator', 'x', 1, 'lokal', '', '2026-11-07T10:00:00Z')`,
		`INSERT INTO elements (id, key, type, created_at) VALUES ('e1', 'I-1', 'it', '2026-11-07T10:00:00Z'),
		 ('e2', 'H-1', 'hardware', '2026-11-07T10:00:00Z')`,
		`INSERT INTO relations (id, seq, type, from_id, to_id, created_at) VALUES ('r1', 1, 'läuft auf', 'e1', 'e2', '2026-11-07T10:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	r := testkit.OpenSQLite(t, path)
	if v, _ := r.SchemaVersion(); v != len(ms) || v < 5 {
		t.Fatalf("schema version %d", v)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		u, err := tx.UserByName("max")
		if err != nil || u == nil || u.Kind != "" || u.Role != model.RoleAdmin {
			t.Errorf("account after upgrade: %+v %v", u, err)
		}
		rel, err := tx.Relation("r1")
		if err != nil || rel == nil || rel.CreatedBySource != "" {
			t.Errorf("relation after upgrade: %+v %v", rel, err)
		}
		if l, err := tx.Tokens(); err != nil || len(l) != 0 {
			t.Errorf("keys after upgrade: %v %v", l, err)
		}
		return nil
	})
	// check constraints of the database: unknown key role and unknown
	// account kind are rejected
	for _, q := range []string{
		`INSERT INTO api_tokens (id, user_id, label, role, secret_hash, created_at, created_by, expires_at)
		 VALUES ('X', 'u1', 'x', 'administrator', 'h', 'a', 'u1', 'b')`,
		`UPDATE users SET kind = 'roboter' WHERE id = 'u1'`,
	} {
		if _, err := r.DB.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

// TestSQLiteUpgradeDeliveryPath: upgrade to schema 6: what a service account
// has written so far was a delivery through the API (side panel and import
// log show ‘Delivery’); values of persons stay ‘Import’.
func TestSQLiteUpgradeDeliveryPath(t *testing.T) {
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
		ms[0].SQL, ms[1].SQL, ms[2].SQL, ms[3].SQL, ms[4].SQL,
		`INSERT INTO schema_migrations VALUES (1, 'x'), (2, 'x'), (3, 'x'), (4, 'x'), (5, 'x')`,
		`INSERT INTO users (id, username, display_name, role, password_hash, active, auth_source, external_id, created_at, kind)
		 VALUES ('u1', 'max', 'Max', 'administrator', 'x', 1, 'lokal', '', '2026-11-07T10:00:00Z', 'person'),
		        ('d1', 'monitoring', 'Monitoring', 'leser', '', 1, 'lokal', '', '2026-11-07T10:00:00Z', 'dienst')`,
		`INSERT INTO sources (id, name, priority) VALUES ('s1', 'excel', 50), ('s2', 'Monitoring', 80)`,
		`INSERT INTO elements (id, key, type, created_at) VALUES ('e1', 'I-1', 'it', '2026-11-07T10:00:00Z')`,
		`INSERT INTO attribute_values (element_id, attribute, source_id, value, updated_at, changed_by) VALUES
		 ('e1', 'Name', 's1', 'Server', '2026-11-07T10:00:00Z', 'u1'),
		 ('e1', 'Umgebung', 's2', 'Produktion', '2026-11-07T10:00:00Z', 'd1')`,
		`INSERT INTO import_log (id, seq, time, file, sheet, source_id, target, new_count, changed_count, unchanged_count, error_count, conflict_count, user_id) VALUES
		 ('l1', 1, '2026-11-07T10:00:00Z', 'daten.xlsx', 'IT', 's1', 'it', 1, 0, 0, 0, 0, 'u1'),
		 ('l2', 2, '2026-11-07T11:00:00Z', 'Schnittstelle', 'x', 's2', 'api', 0, 1, 0, 0, 0, 'd1')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	r := testkit.OpenSQLite(t, path)
	if v, _ := r.SchemaVersion(); v != len(ms) || v < 6 {
		t.Fatalf("schema version %d", v)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		e, err := tx.Element("I-1")
		if err != nil || e == nil {
			t.Fatalf("element: %v", err)
		}
		if e.Attrs["name"][0].Via != "" || e.Attrs["environment"][0].Via != model.ViaDelivery {
			t.Errorf("route after upgrade: %+v", e.Attrs)
		}
		l, err := tx.Imports()
		if err != nil || len(l) != 2 || l[0].Kind != model.LogImport || l[1].Kind != model.ViaDelivery {
			t.Errorf("import log after upgrade: %+v %v", l, err)
		}
		return nil
	})
	if _, err := r.DB.Exec(`UPDATE attribute_values SET via = 'post'`); err == nil {
		t.Error("unknown route accepted")
	}
}

// ---------------------------------------------------------------------------
// Key logic without HTTP
// ---------------------------------------------------------------------------

var keyNow = time.Date(2026, 11, 7, 10, 0, 0, 0, time.Local)

// keySetup: administrator and service account "monitoring".
func keySetup(t *testing.T) (store.Repository, *model.User, *model.User) {
	t.Helper()
	r := testkit.NewRepo(t)
	adm := testkit.TestUser(t, r, "max", model.RoleAdmin, "ein-gutes-passwort")
	var svc *model.User
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		svc, err = accounts.CreateServiceAccount(tx, adm, accounts.NewServiceAccount{Username: "Monitoring", DisplayName: "Monitoring"}, "127.0.0.1", keyNow)
		return err
	})
	return r, adm, svc
}

func newKey(t *testing.T, r store.Repository, adm *model.User, in accounts.NewTokenRequest) (*model.APIToken, string) {
	t.Helper()
	var k *model.APIToken
	var full string
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		k, full, err = accounts.CreateAPIToken(tx, adm, in, "127.0.0.1", keyNow)
		return err
	})
	return k, full
}

func checkKey(t *testing.T, r store.Repository, raw, remote string, now time.Time) (*accounts.TokenAuth, *accounts.TokenReject) {
	t.Helper()
	var a *accounts.TokenAuth
	var rej *accounts.TokenReject
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		a, rej, err = accounts.AuthenticateToken(tx, raw, remote, now)
		return err
	})
	return a, rej
}

func auditOf(t *testing.T, r store.Repository, action string) []model.AuditEntry {
	t.Helper()
	var out []model.AuditEntry
	testkit.View(t, r, func(tx store.Tx) error {
		all, err := tx.Audit()
		for _, e := range all {
			if e.Action == action {
				out = append(out, e)
			}
		}
		return err
	})
	return out
}

func userErr(err error) string {
	var ue *model.UserError
	if errors.As(err, &ue) {
		return ue.Field + ": " + ue.Error()
	}
	if err == nil {
		return ""
	}
	return "kein userError: " + err.Error()
}

func TestTokenFormat(t *testing.T) {
	id, full := accounts.NewAPIToken()
	if len(id) != accounts.TokenIDLen || !strings.HasPrefix(full, "eak_"+id+"_") || len(full) != 4+12+1+52 {
		t.Fatalf("structure: %q %q", id, full)
	}
	if got, ok := accounts.ParseAPIToken(full); !ok || got != id {
		t.Errorf("parse: %q %v", got, ok)
	}
	if _, full2 := accounts.NewAPIToken(); full2 == full {
		t.Error("two identical keys")
	}
	for _, bad := range []string{"", "eak_", full[4:], "EAK_" + full[4:], full + "A", full[:len(full)-1],
		strings.Replace(full, "_", "-", 2), strings.ToLower(full), "eak_" + id + "_" + strings.Repeat("1", 52)} {
		if _, ok := accounts.ParseAPIToken(bad); ok {
			t.Errorf("accepted: %q", bad)
		}
	}
}

func TestServiceAccount(t *testing.T) {
	r, adm, svc := keySetup(t)
	if svc.Username != "monitoring" || svc.Kind != model.KindService || svc.PasswordHash != "" || svc.Role != "" {
		t.Fatalf("service account: %+v", svc)
	}
	if e := auditOf(t, r, "service_account_created"); len(e) != 1 || e[0].Object != "monitoring" || e[0].UserID != adm.ID {
		t.Errorf("audit log: %+v", e)
	}
	// names: the same rules, one namespace with persons
	for _, name := range []string{"max", "monitoring", "mo nitoring", "mоnitoring"} {
		err := r.Update(func(tx store.Tx) error {
			_, err := accounts.CreateServiceAccount(tx, adm, accounts.NewServiceAccount{Username: name}, "", keyNow)
			return err
		})
		if userErr(err) == "" || strings.HasPrefix(userErr(err), "kein") {
			t.Errorf("name %q: %v", name, err)
		}
	}
	// login: like an unknown name, without the name in the audit log
	res := testkit.Login(t, r, "monitoring", "", "10.0.0.5", keyNow)
	if res.OK() || res.Message.Key != accounts.MsgBadLogin {
		t.Errorf("login as service account: %+v", res)
	}
	for _, e := range auditOf(t, r, "login_failed") {
		if e.Object != "" || e.UserID != "" || !strings.HasPrefix(e.Detail, "unbekannter Benutzername") {
			t.Errorf("failed attempt with service account: %+v", e)
		}
	}
	// no rights without a key, no management as a person, no emergency access
	for _, a := range actionOrder {
		if accounts.Allowed(svc, a, nil) {
			t.Errorf("service account may %s", a)
		}
	}
	if err := r.Update(func(tx store.Tx) error {
		_, err := accounts.AdminUpdateUser(tx, adm, accounts.UserChange{ID: svc.ID, ResetPassword: true}, "", keyNow)
		return err
	}); !strings.Contains(userErr(err), "Dienstkonten werden") {
		t.Errorf("account management for persons: %v", err)
	}
	if _, err := EmergencyResetPassword(r, "monitoring", keyNow); err == nil || !strings.Contains(err.Error(), "Dienstkonto") {
		t.Errorf("emergency access: %v", err)
	}
	// name in display and audit log
	testkit.View(t, r, func(tx store.Tx) error {
		if n, _ := accounts.UserNames(tx, lang.Default); n[svc.ID] != "Monitoring (Dienstkonto)" {
			t.Errorf("display name: %q", n[svc.ID])
		}
		return nil
	})
	// lock with the number of affected keys, unlock
	newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Lesen", Role: model.TokenRead, Expires: "2027-11-07"})
	off, on := false, true
	testkit.Update(t, r, func(tx store.Tx) error {
		return accounts.UpdateServiceAccount(tx, adm, accounts.ServiceChange{ID: svc.ID, Active: &off}, "", keyNow)
	})
	testkit.Update(t, r, func(tx store.Tx) error {
		return accounts.UpdateServiceAccount(tx, adm, accounts.ServiceChange{ID: svc.ID, Active: &on}, "", keyNow)
	})
	e := auditOf(t, r, "service_account_changed")
	if len(e) != 2 || e[0].Detail != "gesperrt; 1 Schlüssel damit ungültig" || e[1].Detail != "entsperrt; 1 Schlüssel damit wieder gültig" {
		t.Errorf("audit log lockout: %+v", e)
	}
	if err := r.Update(func(tx store.Tx) error {
		return accounts.UpdateServiceAccount(tx, adm, accounts.ServiceChange{ID: adm.ID, Active: &off}, "", keyNow)
	}); userErr(err) == "" {
		t.Error("person locked via the service accounts")
	}
}

func TestCreateToken(t *testing.T) {
	r, adm, svc := keySetup(t)
	person := testkit.TestUser(t, r, "lea", model.RoleArchitect, "ein-gutes-passwort")
	ok := accounts.NewTokenRequest{UserID: svc.ID, Label: "Monitoring nachts", Role: model.TokenDeliver, Source: "Monitoring",
		Priority: 80, Types: []string{"it_system", "hardware", "it_system"}, Expires: "2027-11-07"}
	bad := []struct {
		field string
		in    func(accounts.NewTokenRequest) accounts.NewTokenRequest
	}{
		{"userId", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.UserID = person.ID; return n }},
		{"userId", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.UserID = "fehlt"; return n }},
		{"label", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Label = "  "; return n }},
		{"label", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Label = strings.Repeat("x", 81); return n }},
		{"role", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Role = model.RoleAdmin; return n }},
		{"role", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Role = model.TokenRead; return n }}, // read with source
		{"source", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Source = ""; return n }},
		{"source", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Source = "Manuell"; return n }},
		{"priority", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Priority = 0; return n }},
		{"priority", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Priority = 101; return n }},
		{"types", func(n accounts.NewTokenRequest) accounts.NewTokenRequest {
			n.Types = []string{"it_system", "server"}
			return n
		}},
		{"expires", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Expires = ""; return n }},
		{"expires", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Expires = "2026-11-07"; return n }}, // today
		{"expires", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Expires = "2028-11-08"; return n }}, // over 24 months
		{"expires", func(n accounts.NewTokenRequest) accounts.NewTokenRequest { n.Expires = "07.11.2027"; return n }},
	}
	for _, b := range bad {
		in := b.in(ok)
		err := r.Update(func(tx store.Tx) error {
			_, _, err := accounts.CreateAPIToken(tx, adm, in, "", keyNow)
			return err
		})
		if got := userErr(err); !strings.HasPrefix(got, b.field+":") {
			t.Errorf("%+v: %q", in, got)
		}
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if l, _ := tx.Tokens(); len(l) != 0 {
			t.Errorf("rejected keys stored: %d", len(l))
		}
		return nil
	})

	k, full := newKey(t, r, adm, ok)
	if strings.Join(k.Types, ",") != "it_system,hardware" || k.Source != "Monitoring" || k.Role != model.TokenDeliver ||
		k.SecretHash != accounts.TokenHash(full) || k.CreatedBy != adm.ID || k.UserID != svc.ID ||
		!k.ExpiresAt.Equal(time.Date(2027, 11, 8, 0, 0, 0, 0, time.Local)) {
		t.Errorf("key: %+v", k)
	}
	if strings.Contains(k.SecretHash, full[17:]) || k.ID != full[4:16] {
		t.Error("secret stored or identifier wrong")
	}
	e := auditOf(t, r, "token_created")
	if len(e) != 1 || e[0].Object != "„Monitoring nachts“ (eak_"+k.ID+")" ||
		e[0].Detail != "Dienstkonto monitoring, liefern, Quelle „Monitoring“, nur IT-Systeme, Hardware, gültig bis 07.11.2027" {
		t.Errorf("audit log: %+v", e)
	}
	// source created with priority; a second key does not change it
	ok2 := ok
	ok2.Priority, ok2.Types, ok2.Expires = 10, nil, "2028-11-07" // exactly 24 months
	newKey(t, r, adm, ok2)
	testkit.View(t, r, func(tx store.Tx) error {
		if p, _ := tx.Sources(); p["Monitoring"] != 80 {
			t.Errorf("priority: %v", p)
		}
		return nil
	})
	// read key, locked service account
	rk, _ := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Dashboard", Role: model.TokenRead, Expires: "2027-05-07"})
	if rk.Source != "" || len(rk.Types) != 0 {
		t.Errorf("read key: %+v", rk)
	}
	off := false
	testkit.Update(t, r, func(tx store.Tx) error {
		return accounts.UpdateServiceAccount(tx, adm, accounts.ServiceChange{ID: svc.ID, Active: &off}, "", keyNow)
	})
	if err := r.Update(func(tx store.Tx) error {
		_, _, err := accounts.CreateAPIToken(tx, adm, ok, "", keyNow)
		return err
	}); !strings.Contains(userErr(err), "gesperrt") {
		t.Errorf("key for locked service account: %v", err)
	}
}

func TestCheckToken(t *testing.T) {
	r, adm, svc := keySetup(t)
	k, full := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Monitoring nachts", Role: model.TokenDeliver,
		Source: "Monitoring", Priority: 80, Expires: "2027-11-07"})

	a, rej := checkKey(t, r, full, "10.0.4.17", keyNow)
	if rej != nil || a == nil || a.Token.ID != k.ID || a.User.ID != svc.ID {
		t.Fatalf("valid key: %+v %+v", a, rej)
	}
	used := func() *model.APIToken {
		var got *model.APIToken
		testkit.View(t, r, func(tx store.Tx) (err error) { got, err = tx.Token(k.ID); return err })
		return got
	}
	if u := used(); !u.LastUsedAt.Equal(keyNow) || u.LastUsedFrom != "10.0.4.17" {
		t.Errorf("last used: %v %q", u.LastUsedAt, u.LastUsedFrom)
	}
	checkKey(t, r, full, "10.0.4.17", keyNow.Add(30*time.Second)) // within one minute: do not write
	if u := used(); !u.LastUsedAt.Equal(keyNow) {
		t.Errorf("last used written too often: %v", u.LastUsedAt)
	}
	checkKey(t, r, full, "10.0.4.18", keyNow.Add(40*time.Second)) // other address: write
	if u := used(); u.LastUsedFrom != "10.0.4.18" {
		t.Errorf("address: %q", u.LastUsedFrom)
	}

	// invalid: unknown, wrong secret, wrong form; same response
	other := "eak_" + k.ID + "_" + strings.Repeat("A", 52)
	for _, raw := range []string{other, "eak_AAAAAAAAAAAA_" + strings.Repeat("B", 52), "Bearer " + full, "geheim"} {
		if a, rej := checkKey(t, r, raw, "10.0.4.17", keyNow); a != nil || rej == nil || rej.Status != 401 ||
			rej.Code != "token_invalid" || rej.Message.Key != accounts.MsgBadToken {
			t.Errorf("%q: %+v %+v", raw, a, rej)
		}
	}

	// expired: exactly at expiry, still valid a moment before
	if _, rej := checkKey(t, r, full, "10.0.4.17", k.ExpiresAt.Add(-time.Nanosecond)); rej != nil {
		t.Errorf("shortly before expiry: %+v", rej)
	}
	_, rej = checkKey(t, r, full, "10.0.4.17", k.ExpiresAt)
	if rej == nil || rej.Status != 401 || rej.Code != "token_expired" || !strings.Contains(rej.Message.In(lang.Default), "gültig bis 07.11.2027") {
		t.Errorf("expired: %+v", rej)
	}
	// audit log at most once per day
	checkKey(t, r, full, "10.0.4.17", k.ExpiresAt.Add(time.Hour))
	if e := auditOf(t, r, "token_rejected"); len(e) != 1 || e[0].Detail != "abgelaufen (gültig bis 07.11.2027), benutzt von 10.0.4.17" ||
		e[0].UserID != svc.ID {
		t.Errorf("audit log expired: %+v", e)
	}
	checkKey(t, r, full, "10.0.4.17", k.ExpiresAt.Add(25*time.Hour))
	if e := auditOf(t, r, "token_rejected"); len(e) != 2 {
		t.Errorf("audit log on the next day: %d", len(e))
	}

	// locked: key and service account
	k2, full2 := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Zweiter", Role: model.TokenRead, Expires: "2027-11-07"})
	testkit.Update(t, r, func(tx store.Tx) error {
		return accounts.UpdateAPIToken(tx, adm, accounts.TokenChange{ID: k2.ID, Revoke: true}, "", keyNow)
	})
	if _, rej := checkKey(t, r, full2, "10.0.4.17", keyNow); rej == nil || rej.Code != "token_revoked" {
		t.Errorf("revoked key: %+v", rej)
	}
	_, full3 := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Dritter", Role: model.TokenRead, Expires: "2027-11-07"})
	off := false
	testkit.Update(t, r, func(tx store.Tx) error {
		return accounts.UpdateServiceAccount(tx, adm, accounts.ServiceChange{ID: svc.ID, Active: &off}, "", keyNow)
	})
	if _, rej := checkKey(t, r, full3, "10.0.4.17", keyNow); rej == nil || rej.Code != "token_revoked" {
		t.Errorf("service account locked: %+v", rej)
	}
	// expired and revoked keys do not count as failed attempts
	testkit.View(t, r, func(tx store.Tx) error {
		f, _ := tx.LoginFailure(accounts.TokenFailureName, "10.0.4.17")
		if f == nil || f.Count != 4 {
			t.Errorf("failed attempts: %+v", f)
		}
		return nil
	})
}

func TestTokenFailedAttempts(t *testing.T) {
	r, adm, svc := keySetup(t)
	_, full := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Dashboard", Role: model.TokenRead, Expires: "2027-11-07"})
	testkit.TestUser(t, r, "lea", model.RoleReader, "ein-gutes-passwort")
	bad := "eak_AAAAAAAAAAAA_" + strings.Repeat("B", 52)
	now := keyNow
	for i := 1; i < accounts.TokenMaxFailures; i++ {
		now = now.Add(10 * time.Second)
		if _, rej := checkKey(t, r, bad, "10.0.4.99", now); rej == nil || rej.Status != 401 {
			t.Fatalf("attempt %d: %+v", i, rej)
		}
	}
	if e := auditOf(t, r, "token_failures"); len(e) != 0 {
		t.Errorf("audit log before the lockout: %+v", e)
	}
	_, rej := checkKey(t, r, bad, "10.0.4.99", now)
	if rej == nil || rej.Status != 429 || rej.Code != "too_many_failures" || rej.RetryAfter != accounts.TokenLockDuration {
		t.Fatalf("20th attempt: %+v", rej)
	}
	e := auditOf(t, r, "token_failures")
	if len(e) != 1 || e[0].Remote != "10.0.4.99" || e[0].UserID != "" || !strings.HasPrefix(e[0].Detail, "20 ungültige Schlüssel von 10.0.4.99, gesperrt bis ") {
		t.Errorf("audit log lockout: %+v", e)
	}
	// locked even with a valid key; other address free; persons on the
	// same computer can still log in
	if a, rej := checkKey(t, r, full, "10.0.4.99", now.Add(time.Minute)); a != nil || rej == nil || rej.Status != 429 {
		t.Errorf("valid key during the lockout: %+v %+v", a, rej)
	}
	if a, rej := checkKey(t, r, full, "10.0.4.17", now.Add(time.Minute)); a == nil || rej != nil {
		t.Errorf("other address: %+v", rej)
	}
	if res := testkit.Login(t, r, "lea", "ein-gutes-passwort", "10.0.4.99", now.Add(time.Minute)); !res.OK() {
		t.Errorf("login of a person from the locked address: %+v", res)
	}
	// free again after 15 minutes, counting starts anew
	if a, rej := checkKey(t, r, full, "10.0.4.99", now.Add(accounts.TokenLockDuration)); a == nil || rej != nil {
		t.Errorf("after the lockout expired: %+v", rej)
	}
	if _, rej := checkKey(t, r, bad, "10.0.4.99", now.Add(accounts.TokenLockDuration+time.Second)); rej == nil || rej.Status != 401 {
		t.Errorf("first attempt after the lockout: %+v", rej)
	}
	// emergency access lifts the lockout
	for i := 0; i < accounts.TokenMaxFailures; i++ {
		checkKey(t, r, bad, "10.0.4.98", now)
	}
	if err := EmergencyUnlock(r, accounts.TokenFailureName, now); err != nil {
		t.Fatal(err)
	}
	if a, rej := checkKey(t, r, full, "10.0.4.98", now.Add(time.Second)); a == nil || rej != nil {
		t.Errorf("after the emergency access: %+v", rej)
	}
}

func TestTokenRights(t *testing.T) {
	read := &model.APIToken{Role: model.TokenRead}
	all := &model.APIToken{Role: model.TokenDeliver, Source: "Monitoring"}
	some := &model.APIToken{Role: model.TokenDeliver, Source: "Monitoring", Types: []string{"it_system", "hardware"}}
	cases := []struct {
		k    *model.APIToken
		a    accounts.Action
		typ  string
		want bool
	}{
		{read, accounts.ActAPIRead, "", true}, {read, accounts.ActAPIDeliver, "", false}, {read, accounts.ActAPIDeliver, "it_system", false},
		{all, accounts.ActAPIRead, "", true}, {all, accounts.ActAPIDeliver, "application", true}, {all, accounts.ActAPIDeliver, "", true},
		{some, accounts.ActAPIDeliver, "it_system", true}, {some, accounts.ActAPIDeliver, "hardware", true}, {some, accounts.ActAPIDeliver, "application", false},
		{&model.APIToken{Role: model.TokenDeliver}, accounts.ActAPIDeliver, "it_system", false}, // never without a source
		{nil, accounts.ActAPIRead, "", false},
	}
	for _, c := range cases {
		if got := accounts.TokenAllowed(c.k, c.a, c.typ); got != c.want {
			t.Errorf("%+v %s %q: %v", c.k, c.a, c.typ, got)
		}
	}
	// keys may do nothing outside the API
	for _, a := range actionOrder {
		if a != accounts.ActAPIRead && a != accounts.ActAPIDeliver && (accounts.TokenAllowed(all, a, "") || accounts.TokenAllowed(read, a, "")) {
			t.Errorf("key may %s", a)
		}
	}
}

func TestTokenExtendAndRevoke(t *testing.T) {
	r, adm, svc := keySetup(t)
	k, _ := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Dashboard", Role: model.TokenRead, Expires: "2026-11-27"})
	set := func(ch accounts.TokenChange) error {
		return r.Update(func(tx store.Tx) error { return accounts.UpdateAPIToken(tx, adm, ch, "127.0.0.1", keyNow) })
	}
	d := "2028-11-08"
	if err := set(accounts.TokenChange{ID: k.ID, Expires: &d}); !strings.HasPrefix(userErr(err), "expires:") {
		t.Errorf("over 24 months: %v", err)
	}
	// hint 'expires soon' once, possible again after extension
	var n int
	testkit.Update(t, r, func(tx store.Tx) (err error) { n, err = accounts.NoteExpiringTokens(tx, keyNow); return err })
	if n != 1 {
		t.Errorf("hints: %d", n)
	}
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		n, err = accounts.NoteExpiringTokens(tx, keyNow.Add(time.Hour))
		return err
	})
	if n != 0 {
		t.Errorf("hint twice: %d", n)
	}
	if e := auditOf(t, r, "token_expiring"); len(e) != 1 || e[0].Detail != "gilt nur noch bis 27.11.2026" || e[0].UserID != svc.ID {
		t.Errorf("audit log expiry: %+v", e)
	}
	d = "2027-11-07"
	if err := set(accounts.TokenChange{ID: k.ID, Expires: &d}); err != nil {
		t.Fatal(err)
	}
	if e := auditOf(t, r, "token_changed"); len(e) != 1 || e[0].Detail != "gültig bis 27.11.2026 → 07.11.2027" {
		t.Errorf("audit log extend: %+v", e)
	}
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		n, err = accounts.NoteExpiringTokens(tx, time.Date(2027, 10, 20, 0, 0, 0, 0, time.Local))
		return err
	})
	if n != 1 {
		t.Errorf("hint after extension: %d", n)
	}
	// revoke, then neither extend nor revoke again; no more hints
	if err := set(accounts.TokenChange{ID: k.ID, Revoke: true}); err != nil {
		t.Fatal(err)
	}
	if e := auditOf(t, r, "token_revoked"); len(e) != 1 || e[0].Object != "„Dashboard“ (eak_"+k.ID+")" {
		t.Errorf("audit log revoke: %+v", e)
	}
	if err := set(accounts.TokenChange{ID: k.ID, Revoke: true}); userErr(err) == "" {
		t.Error("revoked twice")
	}
	if err := set(accounts.TokenChange{ID: k.ID, Expires: &d}); userErr(err) == "" {
		t.Error("revoked key extended")
	}
	if err := set(accounts.TokenChange{ID: "fehlt", Revoke: true}); userErr(err) == "" {
		t.Error("unknown key")
	}
	testkit.View(t, r, func(tx store.Tx) error {
		got, _ := tx.Token(k.ID)
		owner, _ := tx.User(svc.ID)
		if s := accounts.TokenState(got, owner, keyNow); s != accounts.TokenRevoked {
			t.Errorf("state: %s", s)
		}
		return nil
	})
}

func TestTokenState(t *testing.T) {
	owner := &model.User{Active: true, Kind: model.KindService}
	exp := keyNow.Add(60 * 24 * time.Hour)
	cases := []struct {
		k     *model.APIToken
		owner *model.User
		now   time.Time
		want  string
	}{
		{&model.APIToken{ExpiresAt: exp}, owner, keyNow, accounts.TokenValid},
		{&model.APIToken{ExpiresAt: exp}, owner, exp.Add(-accounts.TokenExpiryNotice), accounts.TokenExpiring},
		{&model.APIToken{ExpiresAt: exp}, owner, exp, accounts.TokenExpired},
		{&model.APIToken{ExpiresAt: exp, RevokedAt: keyNow}, owner, keyNow, accounts.TokenRevoked},
		{&model.APIToken{ExpiresAt: exp}, &model.User{Kind: model.KindService}, keyNow, accounts.TokenOwnerOff},
	}
	for _, c := range cases {
		if got := accounts.TokenState(c.k, c.owner, c.now); got != c.want {
			t.Errorf("%+v: %s, expected %s", c.k, got, c.want)
		}
	}
}

// TestTokenSecretStaysSecret: the key appears nowhere except in the one return
// value on creation: not in the audit log, not in messages, not in the
// database.
func TestTokenSecretStaysSecret(t *testing.T) {
	r, adm, svc := keySetup(t)
	k, full := newKey(t, r, adm, accounts.NewTokenRequest{UserID: svc.ID, Label: "Monitoring nachts", Role: model.TokenDeliver,
		Source: "Monitoring", Priority: 80, Expires: "2026-11-20"})
	secret := full[len("eak_")+accounts.TokenIDLen+1:]
	var msgs []string
	for _, raw := range []string{full, full + "x", strings.Replace(full, secret[:4], "AAAA", 1)} {
		_, rej := checkKey(t, r, raw, "10.0.4.17", keyNow)
		if rej != nil {
			msgs = append(msgs, rej.Message.In(lang.Default), rej.Code)
		}
	}
	testkit.Update(t, r, func(tx store.Tx) error { _, err := accounts.NoteExpiringTokens(tx, keyNow); return err })
	_, rej := checkKey(t, r, full, "10.0.4.17", k.ExpiresAt)
	msgs = append(msgs, rej.Message.In(lang.Default))
	testkit.Update(t, r, func(tx store.Tx) error {
		return accounts.UpdateAPIToken(tx, adm, accounts.TokenChange{ID: k.ID, Revoke: true}, "", keyNow)
	})
	_, rej = checkKey(t, r, full, "10.0.4.17", keyNow)
	msgs = append(msgs, rej.Message.In(lang.Default))
	for i := 0; i < accounts.TokenMaxFailures; i++ {
		_, rej = checkKey(t, r, full+"x", "10.0.4.17", keyNow)
	}
	msgs = append(msgs, rej.Message.In(lang.Default))
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		for _, e := range au {
			msgs = append(msgs, e.Object, e.Detail, e.Remote)
		}
		return nil
	})
	for _, m := range msgs {
		if strings.Contains(m, secret) || strings.Contains(m, secret[:16]) {
			t.Errorf("secret in %q", m)
		}
	}
	if loc := r.Location(); loc != "" {
		if b, err := os.ReadFile(loc); err == nil && strings.Contains(string(b), secret[:16]) {
			t.Error("secret in the database file")
		}
	}
}

// TestTokenManagementHTTP: management through the UI endpoints.
func TestTokenManagementHTTP(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	adm := loggedIn(t, sv, model.RoleAdmin)
	arch := loggedIn(t, sv, model.RoleArchitect)

	rec := call(adm, "POST", "/api/service-accounts", `{"username":"Monitoring","displayName":"Monitoring"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("service account: %d %s", rec.Code, rec.Body.String())
	}
	var acc struct{ ID, Username string }
	json.Unmarshal(rec.Body.Bytes(), &acc)
	if rec := call(adm, "POST", "/api/service-accounts", `{"username":"monitoring"}`, nil); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), `"field":"username"`) {
		t.Errorf("duplicate: %d %s", rec.Code, rec.Body.String())
	}

	exp := time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	rec = call(adm, "POST", "/api/tokens", `{"userId":"`+acc.ID+`","label":"Monitoring nachts","role":"deliver",`+
		`"source":"Monitoring","priority":80,"types":["it_system","hardware"],"expires":"`+exp+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
	}
	var created struct{ ID, Prefix, Label, Key string }
	json.Unmarshal(rec.Body.Bytes(), &created)
	if _, ok := accounts.ParseAPIToken(created.Key); !ok || created.Prefix != "eak_"+created.ID {
		t.Fatalf("response: %+v", created)
	}
	if rec := call(adm, "POST", "/api/tokens", `{"userId":"`+acc.ID+`","label":"x","role":"read","expires":"2099-01-01"}`, nil); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), `"field":"expires"`) {
		t.Errorf("valid for too long: %d %s", rec.Code, rec.Body.String())
	}

	// overview: without key and hash, with state and limits for the date
	rec = call(adm, "GET", "/api/service-accounts", "", nil)
	var page TokenAdminPage
	json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page.Accounts) != 1 || page.Accounts[0].Username != "monitoring" || page.Accounts[0].Tokens != 1 ||
		len(page.Tokens) != 1 || page.Tokens[0].State != accounts.TokenValid || page.Tokens[0].Expires != exp ||
		page.Tokens[0].OwnerName != "Monitoring" || page.Tokens[0].OwnerUsername != "monitoring" || page.Tokens[0].TypeLabels != "IT-Systeme, Hardware" ||
		page.Sources["Monitoring"] != 80 || page.DefaultExpires != exp || page.MaxExpires == "" || len(page.Types) != len(model.Types) {
		t.Errorf("overview: %s", rec.Body.String())
	}
	secret := created.Key[17:]
	for _, path := range []string{"/api/service-accounts", "/api/audit", "/api/state", "/api/users"} {
		if body := call(adm, "GET", path, "", nil).Body.String(); strings.Contains(body, secret[:16]) ||
			strings.Contains(body, accounts.TokenHash(created.Key)) {
			t.Errorf("key or hash in %s", path)
		}
	}
	// list of persons without service accounts
	var users []AccountView
	json.Unmarshal(call(adm, "GET", "/api/users", "", nil).Body.Bytes(), &users)
	for _, u := range users {
		if u.Username == "monitoring" {
			t.Error("service account in the account list")
		}
	}
	// extend, revoke, lock service account
	later := time.Now().AddDate(2, 0, 0).Format("2006-01-02")
	if rec := call(adm, "POST", "/api/tokens/update", `{"id":"`+created.ID+`","expires":"`+later+`"}`, nil); rec.Code != 200 {
		t.Errorf("extend: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/tokens/update", `{"id":"`+created.ID+`","revoke":true}`, nil); rec.Code != 200 {
		t.Errorf("revoke: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/service-accounts/update", `{"id":"`+acc.ID+`","active":false}`, nil); rec.Code != 200 {
		t.Errorf("lock service account: %d %s", rec.Code, rec.Body.String())
	}
	json.Unmarshal(call(adm, "GET", "/api/service-accounts", "", nil).Body.Bytes(), &page)
	if page.Tokens[0].State != accounts.TokenRevoked || page.Tokens[0].Expires != later || page.Accounts[0].Active ||
		!strings.HasPrefix(page.Tokens[0].RevokedBy, "TEST-ADMIN") {
		t.Errorf("after changes: %+v %+v", page.Tokens[0], page.Accounts[0])
	}
	// an architect may do none of this
	for _, c := range [][2]string{{"GET", "/api/service-accounts"}, {"POST", "/api/service-accounts"},
		{"POST", "/api/service-accounts/update"}, {"POST", "/api/tokens"}, {"POST", "/api/tokens/update"}} {
		if rec := call(arch, c[0], c[1], "{}", nil); rec.Code != 403 {
			t.Errorf("architect %s %s: %d", c[0], c[1], rec.Code)
		}
	}
	// a key does not open the UI endpoints
	h := sv.Routes()
	if rec := call(h, "GET", "/api/state", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+created.Key) }); rec.Code != 401 {
		t.Errorf("key on the UI: %d", rec.Code)
	}
}

// TestTokenExpiringSoonOnCreate: a key that expires soon is in the audit
// log right on creation, not only at the next daily run.
func TestTokenExpiringSoonOnCreate(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	adm := loggedIn(t, sv, model.RoleAdmin)
	rec := call(adm, "POST", "/api/service-accounts", `{"username":"dashboard"}`, nil)
	var acc struct{ ID string }
	json.Unmarshal(rec.Body.Bytes(), &acc)
	soon := time.Now().AddDate(0, 0, 20).Format("2006-01-02")
	if rec := call(adm, "POST", "/api/tokens", `{"userId":"`+acc.ID+`","label":"Dashboard","role":"read","expires":"`+soon+`"}`, nil); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if e := auditOf(t, sv.repo, "token_expiring"); len(e) != 1 {
		t.Errorf("audit log: %+v", e)
	}
	var page TokenAdminPage
	json.Unmarshal(call(adm, "GET", "/api/service-accounts", "", nil).Body.Bytes(), &page)
	if page.Tokens[0].State != accounts.TokenExpiring {
		t.Errorf("state: %s", page.Tokens[0].State)
	}
}

// TestServiceAccountNamespace: service accounts and persons share the
// names, ignoring upper and lower case, in both directions and also
// through the administration endpoints.
func TestServiceAccountNamespace(t *testing.T) {
	r, adm, _ := keySetup(t) // person "max", service account "monitoring"
	for _, name := range []string{"max", "Max", "MAX", " max "} {
		testkit.Update(t, r, func(tx store.Tx) error {
			_, err := accounts.CreateServiceAccount(tx, adm, accounts.NewServiceAccount{Username: name}, "127.0.0.1", keyNow)
			if ue := userErr(err); !strings.HasPrefix(ue, "username: ") || !strings.Contains(ue, "gibt es schon") {
				t.Errorf("service account %q like person: %v", name, err)
			}
			return nil
		})
	}
	for _, name := range []string{"monitoring", "Monitoring", "MONITORING"} {
		testkit.Update(t, r, func(tx store.Tx) error {
			_, _, err := accounts.AdminCreateUser(tx, adm, accounts.NewUser{Username: name, Role: model.RoleReader}, "127.0.0.1", keyNow)
			if ue := userErr(err); !strings.HasPrefix(ue, "username: ") {
				t.Errorf("person %q like service account: %v", name, err)
			}
			_, err = accounts.CreateServiceAccount(tx, adm, accounts.NewServiceAccount{Username: name}, "127.0.0.1", keyNow)
			if !strings.HasPrefix(userErr(err), "username: ") {
				t.Errorf("second service account %q: %v", name, err)
			}
			return nil
		})
	}
	// via HTTP
	h := asUser(t, (&Server{repo: r}).Routes(), r, "verwalter", model.RoleAdmin)
	if rec := call(h, "POST", "/api/users", `{"username":"Monitoring","displayName":"x","role":"reader"}`, nil); rec.Code != 400 {
		t.Errorf("person via HTTP: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "POST", "/api/service-accounts", `{"username":"MAX"}`, nil); rec.Code != 400 {
		t.Errorf("service account via HTTP: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, r, func(tx store.Tx) error {
		us, _ := tx.Users()
		if len(us) != 3 { // max, monitoring, verwalter
			t.Errorf("%d accounts, expected 3", len(us))
		}
		return nil
	})
}
