package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

const testPassword = "test-passwort-lang"

// loggedIn logs in a test account of the role the normal way (account directly
// in the store, then POST /api/auth/login) and returns a handler that adds the
// session cookie to every request. No bypassing of the login.
func loggedIn(t *testing.T, sv *Server, role string) http.Handler {
	t.Helper()
	h := sv.Routes()
	return asUser(t, h, sv.repo, "test-"+role, role)
}

// asUser creates the account (if needed), logs it in and returns the
// handler with the cookie.
func asUser(t *testing.T, h http.Handler, r store.Repository, name, role string) http.Handler {
	t.Helper()
	var exists bool
	testkit.View(t, r, func(tx store.Tx) error { u, err := tx.UserByName(name); exists = u != nil; return err })
	if !exists {
		testkit.TestUser(t, r, name, role, testPassword)
	}
	c := loginCookie(t, h, name, testPassword)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.AddCookie(c)
		h.ServeHTTP(w, req)
	})
}

func loginCookie(t *testing.T, h http.Handler, name, pw string) *http.Cookie {
	t.Helper()
	rec := call(h, "POST", "/api/auth/login", `{"username":"`+name+`","password":"`+pw+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("login %s: %d %s", name, rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session" {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

// call sends a request; prep can change it beforehand (cookie, headers).
func call(h http.Handler, method, path, body string, prep func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if prep != nil {
		prep(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func withCookie(c *http.Cookie) func(*http.Request) { return func(r *http.Request) { r.AddCookie(c) } }

// TestEveryEndpointHasARight: every endpoint in the code is in routeRights or
// publicRoutes, and none is listed there that does not exist.
func TestEveryEndpointHasARight(t *testing.T) {
	re := regexp.MustCompile(`HandleFunc\("([A-Z]+ /api/[^"]+)"`)
	found := map[string]bool{}
	for _, f := range testkit.ProgramFiles(t) {
		b, _ := os.ReadFile(testkit.Path(t, f))
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			found[m[1]] = true
		}
	}
	if len(found) < 25 {
		t.Fatalf("only %d endpoints found", len(found))
	}
	for p := range found {
		if _, ok := routeRights[p]; !ok && !publicRoutes[p] {
			t.Errorf("endpoint without right: %s", p)
		}
	}
	for p := range routeRights {
		if !found[p] {
			t.Errorf("right for unknown endpoint: %s", p)
		}
	}
}

// endpointTable is the rights table per endpoint, here independent of the
// code: L = reader, P = maintainer, A = architect, V = administrator. P on the
// maintenance endpoints means: let through, the server checks each element
// (maintainers.go, tests in maintainers_http_test.go).
var endpointTable = map[string]string{
	"POST /api/auth/logout":              "LPAV",
	"POST /api/auth/password":            "LPAV",
	"POST /api/auth/language":            "LPAV",
	"POST /api/auth/reset-note":          "LPAV",
	"POST /api/auth/tenant":              "LPAV", // multi-tenant mode; 400 in single mode
	"GET /api/state":                     "LPAV",
	"GET /api/gaps":                      "LPAV",
	"GET /api/compare":                   "LPAV",
	"GET /api/portfolio":                 "LPAV",
	"GET /api/graph":                     "LPAV",
	"GET /api/picture":                   "LPAV",
	"GET /api/manual/suggest-key":        "AV",
	"POST /api/manual/element":           "AV",
	"POST /api/manual/element/delete":    "AV",
	"POST /api/manual/attr":              "PAV",
	"POST /api/manual/discard":           "PAV",
	"POST /api/manual/dates":             "PAV",
	"POST /api/manual/dates/undo":        "PAV",
	"POST /api/manual/relation":          "PAV",
	"POST /api/manual/relation/delete":   "PAV",
	"POST /api/manual/priority":          "V",
	"POST /api/import/upload":            "AV",
	"GET /api/templates":                 "AV",
	"POST /api/import/mapping":           "AV",
	"POST /api/import/preview":           "AV",
	"POST /api/import/commit":            "AV",
	"POST /api/import/batch/preview":     "AV",
	"POST /api/import/batch/commit":      "AV",
	"POST /api/backup":                   "AV",
	"GET /api/export":                    "LPAV", // Excel export of the own tenant
	"POST /api/reset":                    "V",
	"GET /api/users":                     "V",
	"GET /api/users/names":               "AV",
	"POST /api/manual/maintainers":       "AV",
	"POST /api/plans":                    "AV", // plan states: not the maintainer
	"POST /api/plans/update":             "AV",
	"POST /api/plans/delete":             "AV",
	"POST /api/users":                    "V",
	"POST /api/users/update":             "V",
	"GET /api/service-accounts":          "V",
	"POST /api/service-accounts":         "V",
	"POST /api/service-accounts/update":  "V",
	"POST /api/tokens":                   "V",
	"POST /api/tokens/update":            "V",
	"POST /api/tokens/source-priority":   "V",
	"GET /api/tenants":                   "V", // multi-tenant administration; 400 in single mode
	"POST /api/tenants":                  "V",
	"POST /api/tenants/rename":           "V",
	"GET /api/tenants/members":           "V",
	"POST /api/tenants/members":          "V",
	"POST /api/tenants/bulk/preview":     "V",
	"POST /api/tenants/bulk":             "V",
	"GET /api/tenants/backups":           "V", // backups per tenant; 400 in single mode
	"GET /api/tenants/archive-check":     "V", // hint before archiving; 400 in single mode
	"POST /api/tenants/backup":           "V",
	"POST /api/tenants/restore":          "V",
	"POST /api/tenants/reset":            "V", // 400 in single mode
	"POST /api/tenants/archive":          "V", // 400 in single mode
	"POST /api/tenants/reactivate":       "V",
	"POST /api/tenants/delete":           "V",
	"GET /api/tenants/templates":         "V",
	"GET /api/system/audit":              "V", // 400 in single mode
	"POST /api/tenants/templates":        "V",
	"POST /api/tenants/templates/delete": "V",
	"POST /api/tenants/export-all":       "V",
	"GET /api/audit":                     "V",
	"GET /api/v1/whoami":                 "LPAV",
	"GET /api/v1/model":                  "LPAV",
	"GET /api/v1/elements":               "LPAV",
	"GET /api/v1/elements/{key}":         "LPAV",
	"GET /api/v1/relations":              "LPAV",
	"GET /api/v1/sources":                "LPAV",
	"GET /api/v1/initiatives":            "LPAV",
	"GET /api/v1/picture":                "LPAV",
	"GET /api/v1/gaps":                   "LPAV",
	"GET /api/v1/compare":                "LPAV",
	"GET /api/v1/plans":                  "LPAV",
	"GET /api/v1/portfolio":              "LPAV",
	"GET /api/v1/graph":                  "LPAV",
	"GET /api/v1/imports":                "LPAV",
	"PUT /api/v1/elements/{key}":         "",
	"DELETE /api/v1/elements/{key}":      "",
	"PUT /api/v1/relations":              "",
	"DELETE /api/v1/relations":           "",
	"POST /api/v1/elements/bulk":         "",
	"POST /api/v1/imports":               "",
	"GET /api/v1/openapi.json":           "LPAV",
}

func TestRightsPerEndpoint(t *testing.T) {
	if len(endpointTable) != len(routeRights) {
		t.Errorf("table in the test: %d endpoints, in the code %d", len(endpointTable), len(routeRights))
	}
	patterns := make([]string, 0, len(endpointTable))
	for p := range endpointTable {
		patterns = append(patterns, p)
	}
	sort.Strings(patterns)
	// without login: 401 everywhere, public endpoints work
	anon := (&Server{repo: testkit.NewRepo(t)}).Routes()
	for _, p := range patterns {
		m, path, _ := strings.Cut(p, " ")
		if rec := call(anon, m, path, "{}", nil); rec.Code != 401 || !strings.Contains(rec.Body.String(), "Bitte anmelden") {
			t.Errorf("without login %s: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	if rec := call(anon, "GET", "/api/auth/status", "", nil); rec.Code != 200 {
		t.Errorf("status without login: %d", rec.Code)
	}
	if rec := call(anon, "GET", "/", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `data-t="ui.heading.app"`) {
		t.Errorf("UI without login: %d", rec.Code)
	}
	if rec := call(anon, "GET", "/api/gibt-es-nicht", "", nil); rec.Code != 401 {
		t.Errorf("unknown path without login: %d", rec.Code)
	}
	for short, role := range map[string]string{"L": model.RoleReader, "P": model.RoleMaintainer, "A": model.RoleArchitect, "V": model.RoleAdmin} {
		sv := &Server{repo: testkit.FullImport(t)}
		h := loggedIn(t, sv, role)
		for _, p := range patterns {
			if p == "POST /api/auth/logout" {
				continue // would otherwise end the session for the remaining calls
			}
			m, path, _ := strings.Cut(p, " ")
			rec := call(h, m, path, "{}", nil)
			denied := rec.Code == 401 || rec.Code == 403
			if want := strings.Contains(endpointTable[p], short); want == denied {
				t.Errorf("%s %s: %d %s, expected allowed=%v", accounts.RoleLabel(lang.Default, role), p, rec.Code, rec.Body.String(), want)
			}
			if rec.Code == 403 && !strings.Contains(rec.Body.String(), accounts.RoleLabel(lang.Default, role)) {
				t.Errorf("message without role: %s", rec.Body.String())
			}
		}
		if rec := call(h, "POST", "/api/auth/logout", "", nil); rec.Code != 200 {
			t.Errorf("%s logout: %d", accounts.RoleLabel(lang.Default, role), rec.Code)
		}
		if rec := call(h, "GET", "/api/state", "", nil); rec.Code != 401 {
			t.Errorf("%s after logout: %d", accounts.RoleLabel(lang.Default, role), rec.Code)
		}
	}
}

func TestSetupAndLoginHTTP(t *testing.T) {
	r := testkit.NewRepo(t)
	sv := &Server{repo: r}
	code, err := sv.PrepareSetup()
	if err != nil || code == "" {
		t.Fatalf("setup code: %q %v", code, err)
	}
	h := sv.Routes()
	var st AuthStatus
	json.Unmarshal(call(h, "GET", "/api/auth/status", "", nil).Body.Bytes(), &st)
	if !st.Setup || st.User != nil {
		t.Errorf("status before setup: %+v", st)
	}
	body := func(c string) string {
		return `{"code":"` + c + `","username":"Max","displayName":"Max Muster","password":"` + testPassword + `"}`
	}
	if rec := call(h, "POST", "/api/auth/setup", body("1111-1111"), nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"code"`) {
		t.Errorf("wrong code: %d %s", rec.Code, rec.Body.String())
	}
	rec := call(h, "POST", "/api/auth/setup", body(code), nil)
	if rec.Code != 200 {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	cs := rec.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != "session" || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode ||
		cs[0].Path != "/" || cs[0].Domain != "" || cs[0].Secure || len(cs[0].Value) < 40 {
		t.Errorf("Cookie: %+v", cs)
	}
	if !cs[0].Expires.After(time.Now().Add(6*24*time.Hour)) || cs[0].Expires.After(time.Now().Add(7*24*time.Hour+time.Minute)) {
		t.Errorf("cookie expiry: %v", cs[0].Expires)
	}
	json.Unmarshal(call(h, "GET", "/api/auth/status", "", withCookie(cs[0])).Body.Bytes(), &st)
	if st.Setup || st.User == nil || st.User.Username != "max" || st.User.Role != model.RoleAdmin || st.User.RoleLabel != "Administrator" ||
		len(st.Rights) != len(accounts.Rights)-1 { // all except api_deliver (delivery keys only)
		t.Errorf("status after setup: %+v", st)
	}
	if strings.Contains(call(h, "GET", "/api/auth/status", "", withCookie(cs[0])).Body.String(), "pbkdf2") {
		t.Error("password hash in the response")
	}
	// second setup rejected, even with the code
	if rec := call(h, "POST", "/api/auth/setup", body(code), nil); rec.Code != 400 {
		t.Errorf("second setup: %d", rec.Code)
	}
	// login: wrong, right; name in a different spelling
	if rec := call(h, "POST", "/api/auth/login", `{"username":"max","password":"falsch-falsch-falsch"}`, nil); rec.Code != 401 ||
		!strings.Contains(rec.Body.String(), "Benutzername oder Passwort falsch") || len(rec.Result().Cookies()) != 0 {
		t.Errorf("wrong password: %d %s", rec.Code, rec.Body.String())
	}
	c := loginCookie(t, h, "MAX", testPassword)
	if rec := call(h, "GET", "/api/state", "", withCookie(c)); rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("state: %d", rec.Code)
	}
	// change own password
	if rec := call(h, "POST", "/api/auth/password", `{"oldPassword":"falsch","newPassword":"neues-passwort-lang"}`, withCookie(c)); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), "oldPassword") {
		t.Errorf("password with wrong old one: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "POST", "/api/auth/password", `{"oldPassword":"`+testPassword+`","newPassword":"neues-passwort-lang"}`, withCookie(c)); rec.Code != 200 {
		t.Errorf("change password: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "GET", "/api/state", "", withCookie(c)); rec.Code != 200 {
		t.Errorf("current session after password change: %d", rec.Code)
	}
	if rec := call(h, "GET", "/api/state", "", withCookie(cs[0])); rec.Code != 401 {
		t.Errorf("other session after password change: %d", rec.Code)
	}
	// logout: cookie deleted, session invalid
	rec = call(h, "POST", "/api/auth/logout", "", withCookie(c))
	if rec.Code != 200 || len(rec.Result().Cookies()) != 1 || rec.Result().Cookies()[0].MaxAge >= 0 {
		t.Errorf("logout: %d %+v", rec.Code, rec.Result().Cookies())
	}
	if rec := call(h, "GET", "/api/state", "", withCookie(c)); rec.Code != 401 || len(rec.Result().Cookies()) != 1 {
		t.Errorf("after logout: %d %+v", rec.Code, rec.Result().Cookies())
	}
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		var acts []string
		for _, e := range au {
			acts = append(acts, e.Action)
		}
		want := "setup login_failed login password_changed logout"
		if strings.Join(acts, " ") != want {
			t.Errorf("audit log: %v", acts)
		}
		return nil
	})
}

// TestLoginLockoutHTTP: lockout via HTTP, per name and address; response 429 with the time.
func TestLoginLockoutHTTP(t *testing.T) {
	r := testkit.NewRepo(t)
	testkit.TestUser(t, r, "max", model.RoleAdmin, testPassword)
	h := (&Server{repo: r}).Routes()
	from := func(addr string) func(*http.Request) { return func(q *http.Request) { q.RemoteAddr = addr + ":5555" } }
	for i := 0; i < 5; i++ {
		call(h, "POST", "/api/auth/login", `{"username":"max","password":"geraten-geraten"}`, from("203.0.113.9"))
	}
	if rec := call(h, "POST", "/api/auth/login", `{"username":"max","password":"`+testPassword+`"}`, from("203.0.113.9")); rec.Code != 429 ||
		!strings.Contains(rec.Body.String(), "Zu viele Fehlversuche") {
		t.Errorf("locked: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "POST", "/api/auth/login", `{"username":"max","password":"`+testPassword+`"}`, from("127.0.0.1")); rec.Code != 200 {
		t.Errorf("own computer: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if f, _ := tx.LoginFailure("max", "203.0.113.9"); f == nil || f.Count != 5 {
			t.Errorf("counter with address without port: %+v", f)
		}
		return nil
	})
}

// TestForeignSitesAndHeaders: protection against foreign sites (CSRF) and security headers.
func TestForeignSitesAndHeaders(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	h := loggedIn(t, sv, model.RoleAdmin)
	for name, prep := range map[string]func(*http.Request){
		"Sec-Fetch-Site": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"Origin":         func(r *http.Request) { r.Header.Set("Origin", "http://boese.example") },
	} {
		if rec := call(h, "POST", "/api/reset", "{}", prep); rec.Code != 403 {
			t.Errorf("foreign site (%s): %d", name, rec.Code)
		}
		for path, body := range map[string]string{ // plan states
			"/api/plans":        `{"name":"Fremd","date":"2027-12-31"}`,
			"/api/plans/update": `{"id":"x","name":"Fremd","date":"2027-12-31"}`,
			"/api/plans/delete": `{"id":"x"}`,
		} {
			if rec := call(h, "POST", path, body, prep); rec.Code != 403 {
				t.Errorf("foreign site (%s) %s: %d", name, path, rec.Code)
			}
		}
	}
	if n, _, _ := testkit.Counts(t, sv.repo); n != 41 {
		t.Fatalf("foreign site has deleted: %d elements", n)
	}
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		if ps, _ := tx.PlanStates(); len(ps) != 0 {
			t.Errorf("foreign site created plan states: %+v", ps)
		}
		return nil
	})
	same := func(r *http.Request) {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Origin", "http://example.com")
	}
	if rec := call(h, "POST", "/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.1"}`, same); rec.Code != 200 {
		t.Errorf("own site: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "POST", "/api/plans", `{"name":"Ende 2027","date":"2027-12-31"}`, same); rec.Code != 200 {
		t.Errorf("own site, plan state: %d %s", rec.Code, rec.Body.String())
	}
	// reading from foreign sites is not writing; the cookie (SameSite=Strict) is not sent there anyway
	for _, path := range []string{"/", "/app.js", "/api/state", "/api/auth/status", "/api/compare?to=2028-06-30"} {
		rec := call(h, "GET", path, "", nil)
		hd := rec.Header()
		if !strings.Contains(hd.Get("Content-Security-Policy"), "default-src 'self'") || hd.Get("X-Frame-Options") != "DENY" ||
			hd.Get("X-Content-Type-Options") != "nosniff" || hd.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("headers %s: %v", path, hd)
		}
	}
}

// TestUINotStale: after an update no browser should keep using the old
// app.js or index.html. The files come with no-cache and an ETag; for the
// same ETag the server answers with 304.
func TestUINotStale(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	h := sv.Routes()
	for _, path := range []string{"/", "/app.js", "/style.css"} {
		rec := call(h, "GET", path, "", nil)
		etag := rec.Header().Get("ETag")
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" || etag == "" {
			t.Errorf("%s: %d %v", path, rec.Code, rec.Header())
			continue
		}
		again := call(h, "GET", path, "", func(r *http.Request) { r.Header.Set("If-None-Match", etag) })
		if again.Code != 304 {
			t.Errorf("%s with the same ETag: %d", path, again.Code)
		}
		if old := call(h, "GET", path, "", func(r *http.Request) { r.Header.Set("If-None-Match", `"alt"`) }); old.Code != 200 {
			t.Errorf("%s with an old ETag: %d", path, old.Code)
		}
	}
}

// TestStorageLocationAndUploadPerAccount: only the administrator sees the
// storage location; only its owner can import an uploaded file.
func TestStorageLocationAndUploadPerAccount(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	adm := loggedIn(t, sv, model.RoleAdmin)
	arch := loggedIn(t, sv, model.RoleArchitect)
	read := loggedIn(t, sv, model.RoleReader)
	state := func(h http.Handler) StateView {
		var v StateView
		json.Unmarshal(call(h, "GET", "/api/state", "", nil).Body.Bytes(), &v)
		return v
	}
	if v := state(read); v.DataFile != "" {
		t.Errorf("reader sees storage location: %q", v.DataFile)
	}
	if v := state(arch); v.DataFile != "" {
		t.Errorf("architect sees storage location: %q", v.DataFile)
	}
	// upload by adm, preview by arch
	var admID string
	testkit.View(t, sv.repo, func(tx store.Tx) error { u, _ := tx.UserByName("test-" + model.RoleAdmin); admID = u.ID; return nil })
	sv.uploadStore().set("u1", &Upload{UserID: admID, Filename: "x.csv", Sheets: []importer.Sheet{{Name: "x", Rows: [][]string{{"Kennung", "name"}, {"A-1", "Eins"}}}}, Created: time.Now()})
	req := `{"uploadId":"u1","sheet":"x","target":"application","keyColumn":"Kennung","mapping":{"name":"name"},"source":"test","priority":50}`
	if rec := call(arch, "POST", "/api/import/preview", req, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), "nicht mehr vorhanden") {
		t.Errorf("someone else's upload: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/import/preview", req, nil); rec.Code != 200 {
		t.Errorf("own upload: %d %s", rec.Code, rec.Body.String())
	}
}

// TestPriorityOnImport: architects import into an existing source with its
// priority; the given one applies only to new sources.
func TestPriorityOnImport(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)} // excel 50, monitoring 80
	arch := loggedIn(t, sv, model.RoleArchitect)
	adm := loggedIn(t, sv, model.RoleAdmin)
	var archID, admID string
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		a, _ := tx.UserByName("test-" + model.RoleArchitect)
		b, _ := tx.UserByName("test-" + model.RoleAdmin)
		archID, admID = a.ID, b.ID
		return nil
	})
	rows := [][]string{{"Kennung", "name"}, {"A-001", "ProFab ERP"}}
	sv.uploadStore().set("a", &Upload{UserID: archID, Filename: "x.csv", Sheets: []importer.Sheet{{Name: "x", Rows: rows}}, Created: time.Now()})
	sv.uploadStore().set("v", &Upload{UserID: admID, Filename: "x.csv", Sheets: []importer.Sheet{{Name: "x", Rows: rows}}, Created: time.Now()})
	imp := func(h http.Handler, up, src string, prio int) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"uploadId": up, "sheet": "x", "target": "update", "keyColumn": "Kennung",
			"mapping": map[string]string{"name": "name"}, "source": src, "priority": prio})
		if rec := call(h, "POST", "/api/import/commit", string(b), nil); rec.Code != 200 {
			t.Fatalf("import %s: %d %s", src, rec.Code, rec.Body.String())
		}
	}
	prio := func() map[string]int {
		var p map[string]int
		testkit.View(t, sv.repo, func(tx store.Tx) (err error) { p, err = tx.Sources(); return err })
		return p
	}
	imp(arch, "a", "excel", 95)
	imp(arch, "a", "neu", 70)
	if p := prio(); p["excel"] != 50 || p["neu"] != 70 {
		t.Errorf("architect: %v", p)
	}
	imp(adm, "v", "excel", 60)
	if p := prio(); p["excel"] != 60 {
		t.Errorf("administrator: %v", p)
	}
}

// TestEmergencyAccess: emergency access via the command line.
func TestEmergencyAccess(t *testing.T) {
	r := testkit.NewRepo(t)
	u := testkit.TestUser(t, r, "max", model.RoleAdmin, testPassword)
	h := (&Server{repo: r}).Routes()
	c := loginCookie(t, h, "max", testPassword)
	testkit.Update(t, r, func(tx store.Tx) error {
		u, _ := tx.User(u.ID)
		u.Active = false
		return tx.PutUser(u)
	})
	for i := 0; i < 5; i++ {
		call(h, "POST", "/api/auth/login", `{"username":"max","password":"vergessen-vergessen"}`, nil)
	}
	if _, err := EmergencyResetPassword(r, "niemand", testkit.Now); err == nil || !strings.Contains(err.Error(), "niemand") {
		t.Errorf("unknown account: %v", err)
	}
	pw, err := EmergencyResetPassword(r, " Max ", testkit.Now)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[a-zA-Z2-9]{4}(-[a-zA-Z2-9]{4}){3}$`).MatchString(pw) || accounts.ValidatePassword("max", pw) != nil {
		t.Errorf("initial password %q", pw)
	}
	if rec := call(h, "GET", "/api/state", "", withCookie(c)); rec.Code != 401 {
		t.Errorf("old session after emergency access: %d", rec.Code)
	}
	loginCookie(t, h, "max", pw) // active, lockout lifted, new password
	// only lift the lockout
	for i := 0; i < 5; i++ {
		call(h, "POST", "/api/auth/login", `{"username":"max","password":"vergessen-vergessen"}`, nil)
	}
	if err := EmergencyUnlock(r, "MAX", testkit.Now); err != nil {
		t.Fatal(err)
	}
	loginCookie(t, h, "max", pw)
	testkit.View(t, r, func(tx store.Tx) error {
		var acts []string
		au, _ := tx.Audit()
		for _, e := range au {
			if strings.HasPrefix(e.Action, "emergency_") {
				acts = append(acts, e.Action+"/"+e.Remote)
			}
		}
		if strings.Join(acts, " ") != "emergency_password/Kommandozeile emergency_unlock/Kommandozeile" {
			t.Errorf("audit log: %v", acts)
		}
		return nil
	})
}

// TestRightNamesInUI: the UI hides elements by the right names from
// /api/auth/status (object R in web/app.js); every name there must exist in the server.
func TestRightNamesInUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)const R = \{(.*?)\};`).FindSubmatch(b)
	if block == nil {
		t.Fatal("object R not found")
	}
	names := regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(block[1], -1)
	if len(names) < 8 {
		t.Fatalf("only %d rights in R", len(names))
	}
	for _, m := range names {
		if _, ok := accounts.Rights[accounts.Action(m[1])]; !ok {
			t.Errorf("right %q from web/app.js unknown to the server", m[1])
		}
	}
}

func TestAccountManagementHTTP(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	adm := loggedIn(t, sv, model.RoleAdmin)
	h := sv.Routes()
	rec := call(adm, "POST", "/api/users", `{"username":"Arno","displayName":"Arno Architekt","role":"architect"}`, nil)
	var created struct {
		User     AccountView
		Password string
	}
	json.Unmarshal(rec.Body.Bytes(), &created)
	if rec.Code != 200 || created.User.Username != "arno" || created.User.RoleLabel != "Architekt" || created.Password == "" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/users", `{"username":"arno","role":"reader"}`, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"username"`) {
		t.Errorf("duplicate: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(adm, "GET", "/api/users", "", nil)
	var list []AccountView
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 2 || list[0].Username != "arno" || list[0].LastLoginAt != "" || !list[1].Self || strings.Contains(rec.Body.String(), "pbkdf2") {
		t.Errorf("list: %s", rec.Body.String())
	}
	c := loginCookie(t, h, "arno", created.Password)
	if rec := call(h, "GET", "/api/users", "", withCookie(c)); rec.Code != 403 {
		t.Errorf("architect sees accounts: %d", rec.Code)
	}
	rec = call(adm, "POST", "/api/users/update", `{"id":"`+created.User.ID+`","role":"reader","resetPassword":true}`, nil)
	var res struct{ Password string }
	json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || res.Password == "" || res.Password == created.Password {
		t.Errorf("change: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "GET", "/api/state", "", withCookie(c)); rec.Code != 401 {
		t.Errorf("session after role change: %d", rec.Code)
	}
	c = loginCookie(t, h, "arno", res.Password)
	var st AuthStatus
	json.Unmarshal(call(h, "GET", "/api/auth/status", "", withCookie(c)).Body.Bytes(), &st)
	if st.User.Role != model.RoleReader {
		t.Errorf("new role: %+v", st.User)
	}
	var me AccountView
	for _, a := range list {
		if a.Self {
			me = a
		}
	}
	if rec := call(adm, "POST", "/api/users/update", `{"id":"`+me.ID+`","active":false}`, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), "anderer Administrator") {
		t.Errorf("locking oneself: %d %s", rec.Code, rec.Body.String())
	}
}

// TestContentSecurityPolicy: the policy sent with the user interface allows
// the browser no foreign source at all, so that even a mistake in the page
// could not load or send anything outside.
func TestContentSecurityPolicy(t *testing.T) {
	rec := httptest.NewRecorder()
	securityHeaders(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	policy := map[string][]string{}
	for _, d := range strings.Split(rec.Header().Get("Content-Security-Policy"), ";") {
		f := strings.Fields(d)
		if len(f) < 2 {
			t.Fatalf("directive %q without a source", d)
		}
		policy[f[0]] = f[1:]
		for _, src := range f[1:] {
			if src != "'self'" && src != "'none'" && !(src == "data:" && f[0] == "img-src") {
				t.Errorf("%s allows %s", f[0], src)
			}
		}
	}
	// default-src covers scripts, styles, fonts and connections; the
	// others do not fall back to it
	for _, d := range []string{"default-src", "base-uri", "form-action", "frame-ancestors"} {
		if policy[d] == nil {
			t.Errorf("directive %s missing", d)
		}
	}
}
