package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// v1EndpointTable lists the rights of the key roles per endpoint under
// /api/v1, written down independently of the code. l = read key, f = delivery
// key, o = also without key or session (publicRoutes). Persons are in
// endpointTable.
var v1EndpointTable = map[string]string{
	"GET /api/v1/health":            "olf",
	"GET /api/v1/whoami":            "lf",
	"GET /api/v1/model":             "lf",
	"GET /api/v1/elements":          "lf",
	"GET /api/v1/elements/{key}":    "lf",
	"GET /api/v1/relations":         "lf",
	"GET /api/v1/sources":           "lf",
	"GET /api/v1/initiatives":       "lf",
	"GET /api/v1/picture":           "lf",
	"GET /api/v1/gaps":              "lf",
	"GET /api/v1/compare":           "lf",
	"GET /api/v1/plans":             "lf",
	"GET /api/v1/portfolio":         "lf",
	"GET /api/v1/graph":             "lf",
	"GET /api/v1/imports":           "lf",
	"PUT /api/v1/elements/{key}":    "f",
	"DELETE /api/v1/elements/{key}": "f",
	"PUT /api/v1/relations":         "f",
	"DELETE /api/v1/relations":      "f",
	"POST /api/v1/elements/bulk":    "f",
	"POST /api/v1/imports":          "f",
	"GET /api/v1/openapi.json":      "lf",
}

// v1Setup: administrator, data of the sample company and two service accounts
// with one key each: "lesekonto" with a read key, "lieferkonto" with a
// delivery key for the source "Monitoring".
type v1Fixture struct {
	r               store.Repository
	sv              *Server
	h               http.Handler
	adm             *model.User
	read, deliver   string // full keys
	readK, deliverK *model.APIToken
	readAcc, delAcc *model.User
}

func bearer(key string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key) }
}

// v1Key creates a key with the real clock, so that the tests still have
// valid keys in a year's time.
func v1Key(t *testing.T, r store.Repository, adm *model.User, in accounts.NewTokenRequest) (*model.APIToken, string) {
	t.Helper()
	if in.Expires == "" {
		in.Expires = time.Now().AddDate(0, 6, 0).Format("2006-01-02")
	}
	var k *model.APIToken
	var full string
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		k, full, err = accounts.CreateAPIToken(tx, adm, in, "127.0.0.1", time.Now())
		return err
	})
	return k, full
}

func v1Account(t *testing.T, r store.Repository, adm *model.User, name string) *model.User {
	t.Helper()
	var u *model.User
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		u, err = accounts.CreateServiceAccount(tx, adm, accounts.NewServiceAccount{Username: name, DisplayName: name}, "127.0.0.1", time.Now())
		return err
	})
	return u
}

func v1Setup(t *testing.T) *v1Fixture {
	t.Helper()
	f := &v1Fixture{r: testkit.FullImport(t)}
	f.adm = testkit.TestUser(t, f.r, "max", model.RoleAdmin, testPassword)
	f.readAcc = v1Account(t, f.r, f.adm, "lesekonto")
	f.delAcc = v1Account(t, f.r, f.adm, "lieferkonto")
	f.readK, f.read = v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.readAcc.ID, Label: "Dashboard", Role: model.TokenRead})
	f.deliverK, f.deliver = v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "Monitoring", Role: model.TokenDeliver,
		Source: "Monitoring", Priority: 50, Types: []string{"it_system", "hardware"}})
	f.sv = &Server{repo: f.r}
	f.h = specChecked(t, f.sv.Routes()) // check every v1 response against the description
	return f
}

// probeDeliver mounts a writing endpoint for the duration of the test, so that
// the checks before every writing endpoint are tested on their own.
func probeDeliver(t *testing.T, sv *Server) http.Handler {
	t.Helper()
	const p = "PUT /api/v1/probe"
	routeRights[p] = accounts.ActAPIDeliver
	t.Cleanup(func() { delete(routeRights, p) })
	sv.uploadStore()
	mux := sv.mux()
	mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if !readBody(w, r, &body) {
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "felder": len(body)})
	})
	return sv.withNetwork(securityHeaders(http.NewCrossOriginProtection().Handler(sv.withAuth(mux))))
}

func decodeProblem(t *testing.T, b []byte) Problem {
	t.Helper()
	var p Problem
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("not a problem form: %s", b)
	}
	return p
}

func TestV1WhoAmI(t *testing.T) {
	f := v1Setup(t)
	rec := call(f.h, "GET", "/api/v1/whoami", "", bearer(f.deliver))
	if rec.Code != 200 {
		t.Fatalf("whoami: %d %s", rec.Code, rec.Body.String())
	}
	var w WhoAmI
	json.Unmarshal(rec.Body.Bytes(), &w)
	if w.Via != model.ViaToken || w.Account.Username != "lieferkonto" || w.Account.Kind != model.KindService || w.Account.Role != "" {
		t.Errorf("account: %+v", w)
	}
	if w.Token == nil || w.Token.Role != model.TokenDeliver || w.Token.Source != "Monitoring" || strings.Join(w.Token.Types, ",") != "it_system,hardware" ||
		w.Token.ID != "eak_"+f.deliverK.ID || w.Token.DaysLeft < 150 || w.Token.Expires == "" {
		t.Errorf("key: %+v", w.Token)
	}
	if strings.Join(rightsStr(w.Rights), ",") != "api_read,api_deliver" {
		t.Errorf("rights: %v", w.Rights)
	}
	if strings.Contains(rec.Body.String(), f.deliver[len("eak_")+accounts.TokenIDLen+1:]) {
		t.Error("secret in the response")
	}

	// person with a session: reads, never delivers
	h := asUser(t, f.h, f.r, "lea", model.RoleArchitect)
	rec = call(h, "GET", "/api/v1/whoami", "", nil)
	w = WhoAmI{}
	json.Unmarshal(rec.Body.Bytes(), &w)
	if rec.Code != 200 || w.Via != model.ViaSession || w.Account.Role != model.RoleArchitect || w.Token != nil ||
		strings.Join(rightsStr(w.Rights), ",") != "api_read" {
		t.Errorf("session: %d %s", rec.Code, rec.Body.String())
	}
}

func rightsStr(as []accounts.Action) []string {
	out := []string{}
	for _, a := range as {
		out = append(out, string(a))
	}
	return out
}

func TestV1Model(t *testing.T) {
	f := v1Setup(t)
	rec := call(f.h, "GET", "/api/v1/model", "", bearer(f.read))
	var m APIModel
	if err := json.Unmarshal(rec.Body.Bytes(), &m); rec.Code != 200 || err != nil {
		t.Fatalf("model: %d %s", rec.Code, rec.Body.String())
	}
	if len(m.Types) != len(model.Types) || len(m.RelTypes) != len(model.RelTypes) || len(m.RelAttrs) != len(model.RelAttrs) {
		t.Errorf("size: %d types, %d relation types", len(m.Types), len(m.RelTypes))
	}
	found := false
	for _, rt := range m.RelTypes {
		if rt.Name == "runs_on" {
			for _, c := range rt.Combinations {
				found = found || (c.From == "it_system" && c.To == "hardware")
			}
		}
	}
	if !found {
		t.Errorf("‘runs on’ without it → hardware: %+v", m.RelTypes)
	}
}

// TestV1OnlyKeyRoleCounts: for service accounts only the role of the key
// decides. The role stored for the account (in SQLite always "reader",
// because the column requires a role) never grants a right, not even when
// someone sets it to administrator in the database. Example: a reading
// account with a delivery key may deliver, a delivering account with a
// read key may not.
func TestV1OnlyKeyRoleCounts(t *testing.T) {
	for _, stored := range []string{model.RoleReader, model.RoleArchitect, model.RoleAdmin} {
		t.Run(stored, func(t *testing.T) {
			r := testkit.FullImport(t)
			adm := testkit.TestUser(t, r, "max", model.RoleAdmin, testPassword)
			// names chosen like roles, so that a mix-up would stand out
			readAccount := v1Account(t, r, adm, "lesekonto")
			deliverAccount := v1Account(t, r, adm, "lieferkonto")
			setStoredRole(t, r, readAccount.ID, stored)
			setStoredRole(t, r, deliverAccount.ID, stored)
			_, deliverKey := v1Key(t, r, adm, accounts.NewTokenRequest{UserID: readAccount.ID, Label: "schreibt", Role: model.TokenDeliver,
				Source: "Monitoring", Priority: 50})
			_, readKey := v1Key(t, r, adm, accounts.NewTokenRequest{UserID: deliverAccount.ID, Label: "liest", Role: model.TokenRead})
			sv := &Server{repo: r}
			h := probeDeliver(t, sv)

			// the stored role does not help: allowed is always false for service accounts
			testkit.View(t, r, func(tx store.Tx) error {
				for _, id := range []string{readAccount.ID, deliverAccount.ID} {
					u, _ := tx.User(id)
					for _, a := range actionOrder {
						if accounts.Allowed(u, a, nil) {
							t.Errorf("service account with stored role %q has right %s", stored, a)
						}
					}
				}
				return nil
			})

			// reading account with a delivery key: reads and delivers
			if rec := call(h, "PUT", "/api/v1/probe", `{"a":1}`, bearer(deliverKey)); rec.Code != 200 {
				t.Errorf("delivery key on the reading account: %d %s", rec.Code, rec.Body.String())
			}
			if rec := call(h, "GET", "/api/v1/model", "", bearer(deliverKey)); rec.Code != 200 {
				t.Errorf("delivery key does not read: %d", rec.Code)
			}
			// delivering account with a read key: reads, does not deliver
			if rec := call(h, "GET", "/api/v1/model", "", bearer(readKey)); rec.Code != 200 {
				t.Errorf("read key does not read: %d", rec.Code)
			}
			rec := call(h, "PUT", "/api/v1/probe", `{"a":1}`, bearer(readKey))
			if p := decodeProblem(t, rec.Body.Bytes()); rec.Code != 403 || p.Code != "forbidden" || !strings.Contains(p.Detail, "Rolle lesen") {
				t.Errorf("read key on the delivering account delivers: %d %s", rec.Code, rec.Body.String())
			}
			// UI endpoints: none of the keys, whatever role is stored
			for _, key := range []string{deliverKey, readKey} {
				for _, p := range []string{"GET /api/state", "GET /api/users", "POST /api/reset", "GET /api/audit"} {
					m, path, _ := strings.Cut(p, " ")
					if rec := call(h, m, path, "{}", bearer(key)); rec.Code != 401 {
						t.Errorf("key on %s: %d", p, rec.Code)
					}
				}
			}
			// whoami does not name the stored role
			rec = call(h, "GET", "/api/v1/whoami", "", bearer(readKey))
			if strings.Contains(rec.Body.String(), `"role":"`+stored+`"`) || !strings.Contains(rec.Body.String(), `"rights":["api_read"]`) {
				t.Errorf("whoami: %s", rec.Body.String())
			}
		})
	}
}

// setStoredRole writes the role of an account into the store, bypassing
// the application, as someone with access to the file could.
func setStoredRole(t *testing.T, r store.Repository, id, role string) {
	t.Helper()
	if sr, ok := r.(*store.SQLiteRepo); ok {
		if _, err := sr.DB.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, id); err != nil {
			t.Fatal(err)
		}
		return
	}
	testkit.Update(t, r, func(tx store.Tx) error {
		u, err := tx.User(id)
		if err != nil {
			return err
		}
		u.Role = role
		return tx.PutUser(u)
	})
}

func TestV1RightsPerKeyRole(t *testing.T) {
	f := v1Setup(t)
	for p, act := range routeRights {
		if isV1Pattern(p) {
			if _, ok := v1EndpointTable[p]; !ok {
				t.Errorf("%s (%s) missing in v1EndpointTable", p, act)
			}
		}
	}
	for p, want := range v1EndpointTable {
		if _, ok := routeRights[p]; !ok && !publicRoutes[p] {
			t.Errorf("%s missing in routeRights", p)
		}
		m, path, _ := strings.Cut(p, " ")
		if rec := call(f.h, m, path, "", nil); (rec.Code == 401 || rec.Code == 403) == strings.Contains(want, "o") {
			t.Errorf("without key on %s: %d %s", p, rec.Code, rec.Body.String())
		}
		if publicRoutes[p] != strings.Contains(want, "o") {
			t.Errorf("%s: public in the code %v, in the table %q", p, publicRoutes[p], want)
		}
		for short, key := range map[string]string{"l": f.read, "f": f.deliver} {
			rec := call(f.h, m, path, "{}", bearer(key))
			if denied := rec.Code == 401 || rec.Code == 403; denied == strings.Contains(want, short) {
				t.Errorf("key %s on %s: %d %s", short, p, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestV1Authentication(t *testing.T) {
	f := v1Setup(t)
	h := probeDeliver(t, f.sv)
	adm := asUser(t, h, f.r, "max", model.RoleAdmin)

	check := func(name string, rec *http.Response, body []byte, status int, code string) {
		t.Helper()
		if rec.StatusCode != status {
			t.Errorf("%s: %d %s", name, rec.StatusCode, body)
			return
		}
		if code == "" {
			return
		}
		if ct := rec.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
			t.Errorf("%s: content type %q", name, ct)
		}
		p := decodeProblem(t, body)
		if p.Code != code || p.Status != status || p.Type != "about:blank" || p.Title == "" || p.Detail == "" {
			t.Errorf("%s: %+v", name, p)
		}
		if status == 401 && !strings.HasPrefix(rec.Header.Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: without WWW-Authenticate", name)
		}
	}
	do := func(name string, h http.Handler, method, path, body string, prep func(*http.Request), status int, code string) {
		t.Helper()
		rec := call(h, method, path, body, prep)
		check(name, rec.Result(), rec.Body.Bytes(), status, code)
	}

	do("ohne alles", f.h, "GET", "/api/v1/whoami", "", nil, 401, "token_missing")
	do("falsches Schema", f.h, "GET", "/api/v1/whoami", "", func(r *http.Request) { r.Header.Set("Authorization", "Basic YTpi") }, 401, "token_invalid")
	do("leerer Bearer", f.h, "GET", "/api/v1/whoami", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") }, 401, "token_invalid")
	do("Unsinn", f.h, "GET", "/api/v1/whoami", "", bearer("eak_quatsch"), 401, "token_invalid")
	do("kleines bearer", f.h, "GET", "/api/v1/whoami", "", func(r *http.Request) { r.Header.Set("Authorization", "bearer "+f.read) }, 200, "")

	// key in the URL: rejected, even when it is correct
	do("Schlüssel in der Adresse", f.h, "GET", "/api/v1/whoami?token="+f.read, "", nil, 400, "token_in_query")
	do("Schlüssel als Wert", f.h, "GET", "/api/v1/whoami?q="+f.read, "", bearer(f.read), 400, "token_in_query")

	// only the bearer counts: a valid administrator session does not help a wrong key
	do("Sitzung mit falschem Schlüssel", adm, "GET", "/api/v1/whoami", "", bearer(f.read+"x"), 401, "token_invalid")
	// a session may read, but never deliver
	do("Sitzung liest", adm, "GET", "/api/v1/model", "", nil, 200, "")
	do("Sitzung liefert nicht", adm, "PUT", "/api/v1/probe", "{}", nil, 403, "forbidden")
	// key on the UI: 401
	if rec := call(f.h, "GET", "/api/state", "", bearer(f.read)); rec.Code != 401 || !strings.Contains(rec.Body.String(), "/api/v1") {
		t.Errorf("key on /api/state: %d %s", rec.Code, rec.Body.String())
	}
	// key and session on the UI: the key makes the request invalid
	if rec := call(adm, "GET", "/api/state", "", bearer(f.read)); rec.Code != 401 {
		t.Errorf("key with session on /api/state: %d", rec.Code)
	}
	// Basic auth of a web server in front does not disturb the UI
	if rec := call(adm, "GET", "/api/state", "", func(r *http.Request) { r.Header.Set("Authorization", "Basic YTpi") }); rec.Code != 200 {
		t.Errorf("Basic on /api/state: %d", rec.Code)
	}

	// unknown paths and wrong methods
	do("unbekannt ohne Anmeldung", f.h, "GET", "/api/v1/gibt-es-nicht", "", nil, 401, "token_missing")
	do("unbekannt angemeldet", f.h, "GET", "/api/v1/gibt-es-nicht", "", bearer(f.read), 404, "not_found")
	do("v1 ohne Pfad", f.h, "GET", "/api/v1", "", bearer(f.read), 404, "not_found")
	rec := call(f.h, "POST", "/api/v1/whoami", "{}", bearer(f.read))
	check("falsche Methode", rec.Result(), rec.Body.Bytes(), 405, "method_not_allowed")
	if a := rec.Header().Get("Allow"); a != "GET" {
		t.Errorf("Allow: %q", a)
	}

	// a delivery key limited to its types may still deliver in general (the endpoint checks the type)
	do("Lieferung", h, "PUT", "/api/v1/probe", `{"a":1,"b":2}`, bearer(f.deliver), 200, "")
	do("kein JSON", h, "PUT", "/api/v1/probe", `{"a":`, bearer(f.deliver), 400, "invalid_value")
	do("falscher Inhaltstyp", h, "PUT", "/api/v1/probe", `a=1`, func(r *http.Request) {
		bearer(f.deliver)(r)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}, 415, "unsupported_media_type")
	big := `{"a":"` + strings.Repeat("x", apiMaxBody) + `"}`
	do("zu groß", h, "PUT", "/api/v1/probe", big, bearer(f.deliver), 413, "payload_too_large")

	// revoked key, locked account, expired key
	testkit.Update(t, f.r, func(tx store.Tx) error {
		return accounts.UpdateAPIToken(tx, f.adm, accounts.TokenChange{ID: f.readK.ID, Revoke: true}, "127.0.0.1", time.Now())
	})
	do("gesperrt", f.h, "GET", "/api/v1/whoami", "", bearer(f.read), 401, "token_revoked")
	no := false
	testkit.Update(t, f.r, func(tx store.Tx) error {
		return accounts.UpdateServiceAccount(tx, f.adm, accounts.ServiceChange{ID: f.delAcc.ID, Active: &no}, "127.0.0.1", time.Now())
	})
	do("Konto gesperrt", f.h, "GET", "/api/v1/whoami", "", bearer(f.deliver), 401, "token_revoked")
	testkit.Update(t, f.r, func(tx store.Tx) error {
		k, _ := tx.Token(f.deliverK.ID)
		k.ExpiresAt = time.Now().Add(-time.Minute)
		u, _ := tx.User(f.delAcc.ID)
		u.Active = true
		if err := tx.PutUser(u); err != nil {
			return err
		}
		return tx.PutToken(k)
	})
	do("abgelaufen", f.h, "GET", "/api/v1/whoami", "", bearer(f.deliver), 401, "token_expired")
}

func TestV1FailedAttempts(t *testing.T) {
	f := v1Setup(t)
	for i := 0; i < accounts.TokenMaxFailures; i++ {
		call(f.h, "GET", "/api/v1/whoami", "", bearer(f.read+"x"))
	}
	rec := call(f.h, "GET", "/api/v1/whoami", "", bearer(f.read))
	if p := decodeProblem(t, rec.Body.Bytes()); rec.Code != 429 || p.Code != "too_many_failures" || rec.Header().Get("Retry-After") == "" {
		t.Errorf("after %d failed attempts: %d %s", accounts.TokenMaxFailures, rec.Code, rec.Body.String())
	}
	// another computer is not affected
	rec = call(f.h, "GET", "/api/v1/whoami", "", func(r *http.Request) { bearer(f.read)(r); r.RemoteAddr = "10.0.4.18:4711" })
	if rec.Code != 200 {
		t.Errorf("other computer: %d %s", rec.Code, rec.Body.String())
	}
}

func TestV1RateLimit(t *testing.T) {
	old := apiRateLimits[rateRead]
	apiRateLimits[rateRead] = 3
	t.Cleanup(func() { apiRateLimits[rateRead] = old })
	f := v1Setup(t)
	for i := 0; i < 3; i++ {
		if rec := call(f.h, "GET", "/api/v1/model", "", bearer(f.read)); rec.Code != 200 {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	rec := call(f.h, "GET", "/api/v1/model", "", bearer(f.read))
	if p := decodeProblem(t, rec.Body.Bytes()); rec.Code != 429 || p.Code != "rate_limited" || rec.Header().Get("Retry-After") == "" {
		t.Errorf("fourth request: %d %s", rec.Code, rec.Body.String())
	}
	// another key has its own bucket
	if rec := call(f.h, "GET", "/api/v1/model", "", bearer(f.deliver)); rec.Code != 200 {
		t.Errorf("other key: %d", rec.Code)
	}

	// the bucket refills over time
	var l rateLimiter
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		if ok, _ := l.allow("k", 60, now); !ok {
			t.Fatalf("request %d rejected", i)
		}
	}
	if ok, wait := l.allow("k", 60, now); ok || wait <= 0 || wait > time.Second {
		t.Errorf("61st request: %v, wait %v", ok, wait)
	}
	if ok, _ := l.allow("k", 60, now.Add(time.Second)); !ok {
		t.Error("free again after one second")
	}
}

// TestRateLimiterForgets: buckets untouched for a whole window are removed
// (they would be full again), and there are never more than the most buckets
// allowed; a bucket in use keeps its count.
func TestRateLimiterForgets(t *testing.T) {
	l := rateLimiter{max: 100}
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	for i := range 5000 { // many senders, one request each
		l.allow(fmt.Sprintf("health:10.0.%d.%d", i/256, i%256), 60, now.Add(time.Duration(i)*time.Millisecond))
		if len(l.buckets) > 100 {
			t.Fatalf("%d buckets after %d senders", len(l.buckets), i+1)
		}
	}
	// within the window the busy bucket stays empty, unless it was the
	// oldest and had to make room
	l2 := rateLimiter{max: 100}
	for range 60 {
		l2.allow("busy", 60, now)
	}
	for i := range 50 {
		l2.allow(fmt.Sprintf("k%d", i), 60, now)
	}
	if ok, _ := l2.allow("busy", 60, now); ok {
		t.Error("busy bucket forgotten within the window")
	}
	// after the window everything untouched goes at the next request
	later := now.Add(rateWindow)
	l2.allow("new", 60, later)
	if len(l2.buckets) != 1 {
		t.Errorf("%d buckets after the window, want 1", len(l2.buckets))
	}
	if ok, _ := l2.allow("busy", 60, later); !ok {
		t.Error("full again after the window")
	}
	if rateMaxKeys < 1000 || rateWindow != time.Minute {
		t.Errorf("limits of the program: %d, %v", rateMaxKeys, rateWindow)
	}
}

func TestV1Pages(t *testing.T) {
	all := []string{"a", "b", "c", "d", "e"}
	id := func(s string) string { return s }
	p := pageOf(all, id, "", 2)
	if strings.Join(p.Items, "") != "ab" || p.Next == "" {
		t.Fatalf("page 1: %+v", p)
	}
	after, err := decodeCursor(p.Next)
	if err != nil || after != "b" {
		t.Fatalf("cursor: %q %v", after, err)
	}
	p = pageOf(all, id, after, 2)
	after, _ = decodeCursor(p.Next)
	p = pageOf(all, id, after, 2)
	if strings.Join(p.Items, "") != "e" || p.Next != "" {
		t.Errorf("last page: %+v", p)
	}
	if p := pageOf(all, id, "", 5); p.Next != "" || len(p.Items) != 5 {
		t.Errorf("exactly full: %+v", p)
	}
	if p := pageOf(all, id, "zz", 5); len(p.Items) != 0 || p.Next != "" || p.Items == nil {
		t.Errorf("past the end: %+v", p)
	}
	// entry deleted between two pages: it continues after the cursor
	if p := pageOf([]string{"a", "c", "d"}, id, "b", 5); strings.Join(p.Items, "") != "cd" {
		t.Errorf("after deleting: %+v", p)
	}
	for _, q := range []string{"limit=0", "limit=1001", "limit=x", "after=quatsch", "after=c1.!!"} {
		r, _ := http.NewRequest("GET", "/api/v1/x?"+q, nil)
		if _, _, err := pageParams(r); err == nil {
			t.Errorf("%s accepted", q)
		}
	}
	r, _ := http.NewRequest("GET", "/api/v1/x?limit=1000&after="+encodeCursor("NW-APP-01"), nil)
	if l, a, err := pageParams(r); l != 1000 || a != "NW-APP-01" || err != nil {
		t.Errorf("valid: %d %q %v", l, a, err)
	}
}

// TestV1NoSecretInResponseAndLog: the key appears neither in a response
// nor in the server log nor in the audit log nor in the database file,
// not even on errors.
func TestV1NoSecretInResponseAndLog(t *testing.T) {
	var logBuf bytes.Buffer
	oplog.Setup(&logBuf, "text")
	t.Cleanup(func() { oplog.Setup(os.Stderr, "text") })
	f := v1Setup(t)
	h := probeDeliver(t, f.sv)
	secrets := []string{}
	for _, k := range []string{f.read, f.deliver} {
		s := k[len("eak_")+accounts.TokenIDLen+1:]
		secrets = append(secrets, s, s[:16])
	}
	var out bytes.Buffer
	collect := func(rec interface {
		Result() *http.Response
	}) {
		res := rec.Result()
		b, _ := io.ReadAll(res.Body)
		out.Write(b)
		for k, v := range res.Header {
			out.WriteString(k + ": " + strings.Join(v, ",") + "\n")
		}
	}
	for _, key := range []string{f.read, f.deliver} {
		for _, req := range []struct{ m, p, b string }{
			{"GET", "/api/v1/whoami", ""}, {"GET", "/api/v1/model", ""}, {"POST", "/api/v1/whoami", "{}"},
			{"GET", "/api/v1/nichts", ""}, {"PUT", "/api/v1/probe", `{"a":`}, {"PUT", "/api/v1/probe", "{}"},
			{"GET", "/api/state", ""}, {"GET", "/api/v1/whoami?token=" + key, ""},
		} {
			collect(call(h, req.m, req.p, req.b, bearer(key)))
			collect(call(h, req.m, req.p, req.b, bearer(key+"x")))
			collect(call(h, req.m, req.p, req.b, bearer(strings.ToLower(key))))
		}
	}
	testkit.Update(t, f.r, func(tx store.Tx) error {
		return accounts.UpdateAPIToken(tx, f.adm, accounts.TokenChange{ID: f.readK.ID, Revoke: true}, "127.0.0.1", time.Now())
	})
	collect(call(h, "GET", "/api/v1/whoami", "", bearer(f.read)))
	for i := 0; i < accounts.TokenMaxFailures+2; i++ {
		collect(call(h, "GET", "/api/v1/whoami", "", bearer(f.deliver+"y")))
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		for _, e := range au {
			out.WriteString(e.Object + e.Detail + e.Remote + "\n")
		}
		return nil
	})
	file := []byte{}
	if loc := f.r.Location(); loc != "" {
		file, _ = os.ReadFile(loc)
	}
	for _, s := range secrets {
		if strings.Contains(out.String(), s) {
			t.Errorf("secret %s… in response or audit log", s[:4])
		}
		if strings.Contains(logBuf.String(), s) {
			t.Errorf("secret %s… in the server log", s[:4])
		}
		if bytes.Contains(file, []byte(s)) {
			t.Errorf("secret %s… in the database file", s[:4])
		}
	}
	if !strings.Contains(out.String(), "token_in_query") || !strings.Contains(out.String(), "too_many_failures") {
		t.Error("error cases not run through")
	}
}
