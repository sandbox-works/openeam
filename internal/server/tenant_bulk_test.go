package server

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// bulkBody is the JSON body of a bulk endpoint.
func bulkBody(csv, check string, allOrNothing *bool, pw string) string {
	b, _ := json.Marshal(map[string]any{"csv": csv, "check": check, "allOrNothing": allOrNothing, "adminPassword": pw})
	return string(b)
}

// bulkPreview calls the preview and decodes the plan.
func bulkPreview(t *testing.T, h http.Handler, csv string) accounts.BulkPlan {
	t.Helper()
	rec := call(h, "POST", "/api/tenants/bulk/preview", bulkBody(csv, "", nil, ""), nil)
	var p accounts.BulkPlan
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != 200 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	return p
}

// bulkSample has every kind of row: new accounts (also one in two
// tenants), an existing account with another display name, an unchanged
// membership, and four errors. Lines count from the header (1).
const bulkSample = "Benutzername;Anzeigename;Mandant;Rolle\n" +
	"neu1;Neu Eins;1;\n" + // 2 create, architect
	"neu2;Neu Zwei;alpha;Leser\n" + // 3 create, by name
	"neu1;;Beta;Pfleger\n" + // 4 member (created in line 2)
	"anna;Anna Anders;1;Architekt\n" + // 5 member, hint on the display name
	"anna;;2;reader\n" + // 6 unchanged
	"\n" + // 7 empty, skipped
	"Bad Name!;X;1;\n" + // 8 error: username
	"neu3;N3;99;\n" + // 9 error: tenant
	"neu4;N4;1;Chef\n" + // 10 error: role
	"neu2;;Alpha;\n" // 11 error: twice for Alpha

// TestBulkCreate: preview with a plan per row and a check value; carrying it
// out needs the check value and the own password (a wrong one counts as a
// failed attempt), with "all or nothing" (default) a file with errors creates
// nothing, without it the rows without errors are carried out. New accounts
// get a start password shown once in the answer, which works at login and must
// be changed; the passwords are in no log. Each membership is in the log of
// its tenant with display name and role.
func TestBulkCreate(t *testing.T) {
	logs := captureLog(t)
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	m.person(t, "anna", model.RoleReader, map[int64]string{2: model.RoleReader})
	chef, _ := m.login(t, "chef", 0)

	p := bulkPreview(t, chef, bulkSample)
	type want struct {
		line              int
		user, action, err string
	}
	wants := []want{
		{2, "neu1", accounts.BulkCreate, ""}, {3, "neu2", accounts.BulkCreate, ""}, {4, "neu1", accounts.BulkMember, ""},
		{5, "anna", accounts.BulkMember, ""}, {6, "anna", accounts.BulkUnchanged, ""},
		{8, "Bad Name!", accounts.BulkError, "Benutzername"}, {9, "neu3", accounts.BulkError, "„99“"},
		{10, "neu4", accounts.BulkError, "„Chef“"}, {11, "neu2", accounts.BulkError, "Zeile 3"},
	}
	if len(p.Rows) != len(wants) {
		t.Fatalf("rows: %+v", p.Rows)
	}
	for i, w := range wants {
		r := p.Rows[i]
		if r.Line != w.line || r.Username != w.user || r.Action != w.action || !strings.Contains(r.Error, w.err) {
			t.Errorf("row %d: %+v, want %+v", i, r, w)
		}
	}
	if r := p.Rows[0]; r.Role != model.RoleArchitect || r.TenantName != "Alpha" || r.DisplayName != "Neu Eins" {
		t.Errorf("empty role: %+v", r)
	}
	if r := p.Rows[3]; r.DisplayName != "ANNA" || !strings.Contains(r.Hint, "„ANNA“") {
		t.Errorf("existing account: %+v", r)
	}
	if p.Counts != (accounts.BulkCounts{Accounts: 2, Members: 4, Unchanged: 1, Errors: 4}) || len(p.Check) != 64 {
		t.Errorf("counts %+v check %q", p.Counts, p.Check)
	}
	if again := bulkPreview(t, chef, bulkSample); again.Check != p.Check {
		t.Error("the same file gives another check value")
	}

	accountsBefore := centralAdminData(t, m)
	off := false
	for _, c := range []struct {
		name, body string
		code       int
		text       string
	}{
		{"without preview", bulkBody(bulkSample, "", &off, testPassword), 400, "Vorschau"},
		{"wrong password", bulkBody(bulkSample, p.Check, &off, "falsch-falsch-falsch"), 400, "Passwort"},
		{"no password", bulkBody(bulkSample, p.Check, &off, ""), 400, "Passwort"},
		{"other check", bulkBody(bulkSample, strings.Repeat("0", 64), &off, testPassword), 409, "Vorschau"},
		{"other file", bulkBody(bulkSample+"neu5;;1;\n", p.Check, &off, testPassword), 409, "Vorschau"},
		{"all or nothing by default", bulkBody(bulkSample, p.Check, nil, testPassword), 400, "Alles oder nichts"},
	} {
		rec := call(chef, "POST", "/api/tenants/bulk", c.body, nil)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.text) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body.String())
		}
		if c.name == "wrong password" { // counts like a failed login (the right one later clears it)
			testkit.View(t, m.central, func(tx store.Tx) error {
				if f, _ := tx.LoginFailure("chef", "192.0.2.1"); f == nil || f.Count != 1 {
					t.Errorf("wrong password not counted: %+v", f)
				}
				return nil
			})
		}
	}
	if centralAdminData(t, m) != accountsBefore {
		t.Error("a refused bulk creation changed accounts or memberships")
	}

	rec := call(chef, "POST", "/api/tenants/bulk", bulkBody(bulkSample, p.Check, &off, testPassword), nil)
	var res BulkResult
	if json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || len(res.Passwords) != 2 || res.Counts != p.Counts {
		t.Fatalf("bulk: %d %s", rec.Code, rec.Body.String())
	}
	pw := map[string]string{}
	for _, s := range res.Passwords {
		pw[s.Username] = s.Password
	}
	if pw["neu1"] == "" || pw["neu2"] == "" || pw["neu1"] == pw["neu2"] {
		t.Fatalf("start passwords: %+v", res.Passwords)
	}
	members := map[string]string{}
	testkit.View(t, m.central, func(tx store.Tx) error {
		for _, name := range []string{"neu1", "neu2", "anna"} {
			u, _ := tx.UserByName(name)
			if name != "anna" && (!u.MustChangePassword || u.Role != model.RoleReader || u.DisplayName == "") {
				t.Errorf("new account %s: %+v", name, u)
			}
			if name == "anna" && u.DisplayName != "ANNA" {
				t.Errorf("display name of anna changed: %q", u.DisplayName)
			}
			ms, _ := tx.Memberships(u.ID)
			for _, mb := range ms {
				members[fmt.Sprintf("%s@%d", name, mb.TenantID)] = mb.Role
			}
		}
		return nil
	})
	wantMembers := map[string]string{"neu1@1": "architect", "neu1@2": "maintainer", "neu2@1": "reader", "anna@1": "architect", "anna@2": "reader"}
	if fmt.Sprint(members) != fmt.Sprint(wantMembers) {
		t.Errorf("memberships %v, want %v", members, wantMembers)
	}
	c := loginCookie(t, m.h, "neu1", pw["neu1"])
	if st := statusOf(t, withCookieHandler(m.h, c)); st.User == nil || !st.User.MustChangePassword {
		t.Errorf("neu1 after login: %+v", st.User)
	}
	var neu2 string
	testkit.View(t, m.central, func(tx store.Tx) error {
		u, err := tx.UserByName("neu2")
		neu2 = u.ID
		return err
	})
	m.pool.Data(1).View(func(tx store.DataTx) error {
		if u, _ := tx.User(neu2); u == nil || u.Role != model.RoleReader {
			t.Errorf("mirror of Alpha: %+v", u)
		}
		return nil
	})
	logA, logB := tenantLog(t, m, 1), tenantLog(t, m, 2)
	for _, w := range []string{"|tenant_member|Neu Eins|", "|tenant_member|Neu Zwei|", "|tenant_member|ANNA|"} {
		if !strings.Contains(logA, w) {
			t.Errorf("log of Alpha lacks %q:\n%s", w, logA)
		}
	}
	if !strings.Contains(logB, "|tenant_member|Neu Eins|") || strings.Contains(logB, "Neu Zwei") || strings.Contains(logA+logB, "chef") ||
		strings.Contains(logA, "Beta") || strings.Contains(logB, "Alpha") {
		t.Errorf("logs of the tenants:\n%s\n%s", logA, logB)
	}
	all := rawAudit(t, centralAudit(m)) + rawAudit(t, tenantAudit(m, 1)) + rawAudit(t, tenantAudit(m, 2)) + logs.String()
	for _, s := range pw {
		if strings.Contains(all, s) {
			t.Errorf("start password %q in a log", s)
		}
	}
	// the same file again: everything there, nothing to do
	p2 := bulkPreview(t, chef, bulkSample)
	if p2.Counts.Accounts != 0 || p2.Counts.Members != 0 || p2.Counts.Unchanged != 5 {
		t.Errorf("second preview: %+v", p2.Counts)
	}
	if rec := call(chef, "POST", "/api/tenants/bulk", bulkBody(bulkSample, p2.Check, &off, testPassword), nil); rec.Code != 400 {
		t.Errorf("nothing to do: %d %s", rec.Code, rec.Body.String())
	}
}

// rawAudit returns audit entries as JSON, with the values of their message
// (not only the text).
func rawAudit(t *testing.T, view func(func([]model.AuditEntry)) error) string {
	t.Helper()
	var out []byte
	if err := view(func(es []model.AuditEntry) { out, _ = json.Marshal(es) }); err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// centralAudit and tenantAudit read the audit log of the central file and
// of tenant n for rawAudit.
func centralAudit(m *multiEnv) func(func([]model.AuditEntry)) error {
	return func(use func([]model.AuditEntry)) error {
		return m.central.View(func(tx store.Tx) error { es, err := tx.Audit(); use(es); return err })
	}
}

func tenantAudit(m *multiEnv, n int64) func(func([]model.AuditEntry)) error {
	return func(use func([]model.AuditEntry)) error {
		return m.pool.Data(n).View(func(tx store.DataTx) error { es, err := tx.Audit(); use(es); return err })
	}
}

// withCookieHandler sends every request with cookie c.
func withCookieHandler(h http.Handler, c *http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.AddCookie(c); h.ServeHTTP(w, r) })
}

// TestBulkStaleBetweenPreviewAndRun: a change of accounts between preview and
// run gives 409 and creates nothing.
func TestBulkStaleBetweenPreviewAndRun(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	chef, _ := m.login(t, "chef", 0)
	csv := "Benutzername;Mandant\nneu1;1\nneu2;2\n"
	p := bulkPreview(t, chef, csv)
	m.person(t, "neu2", model.RoleReader, nil) // created meanwhile
	before := centralAdminData(t, m)
	off := false
	rec := call(chef, "POST", "/api/tenants/bulk", bulkBody(csv, p.Check, &off, testPassword), nil)
	if rec.Code != 409 || strings.Contains(rec.Body.String(), "password") {
		t.Errorf("stale: %d %s", rec.Code, rec.Body.String())
	}
	if centralAdminData(t, m) != before {
		t.Error("a stale plan changed accounts")
	}
}

// TestBulkFileErrors: errors of the whole file (columns, limits, empty) answer
// 400 with one message and no plan; headers and roles are recognised in
// English too.
func TestBulkFileErrors(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	chef, _ := m.login(t, "chef", 0)
	many := func(n int, tenant string) string {
		var b strings.Builder
		b.WriteString("Benutzername;Mandant\n")
		for i := range n {
			fmt.Fprintf(&b, "person%04d;%s\n", i, tenant)
		}
		return b.String()
	}
	for _, c := range []struct{ name, csv, text string }{
		{"no tenant column", "Benutzername;Rolle\nx;Leser\n", "„Mandant“"},
		{"column twice", "Benutzername;Mandant;Username\nx;1;y\n", "zweimal"},
		{"only a header", "Benutzername;Mandant\n\n", "keine Zeilen"},
		{"empty", "", "keine Zeilen"},
		{"too many rows", many(accounts.BulkMaxRows+1, "99"), "höchstens 1000"},
		{"too many new accounts", many(accounts.BulkMaxNew+1, "1"), "201 neue Konten"},
		{"too large", "Benutzername;Mandant\n" + strings.Repeat("x", accounts.BulkMaxBytes), "1 MB"},
	} {
		rec := call(chef, "POST", "/api/tenants/bulk/preview", bulkBody(c.csv, "", nil, ""), nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), c.text) || strings.Contains(rec.Body.String(), `"rows"`) {
			t.Errorf("%s: %d %.200s", c.name, rec.Code, rec.Body.String())
		}
	}
	if p := bulkPreview(t, chef, many(accounts.BulkMaxNew, "1")); p.Counts.Accounts != accounts.BulkMaxNew {
		t.Errorf("at the limit: %+v", p.Counts)
	}
	p := bulkPreview(t, chef, "Username,Display name,Tenant,Role\nx1,X One,Beta,Maintainer\nx2,,1,administrator\n")
	if len(p.Rows) != 2 || p.Rows[0].Role != model.RoleMaintainer || p.Rows[0].Tenant != 2 || p.Rows[1].Role != model.RoleAdmin || p.Counts.Errors != 0 {
		t.Errorf("English file: %+v", p.Rows)
	}
	single := &Server{repo: testkit.NewRepo(t)}
	h := asUser(t, single.Routes(), single.repo, "chef", model.RoleAdmin)
	for _, path := range []string{"/api/tenants/bulk/preview", "/api/tenants/bulk"} {
		if rec := call(h, "POST", path, bulkBody("Benutzername;Mandant\nx;1\n", "", nil, ""), nil); rec.Code != 400 {
			t.Errorf("single mode %s: %d", path, rec.Code)
		}
	}
}

// bulkTiming switches on TestBulkTiming:
// go test -run TestBulkTiming ./internal/server -args -bulk-timing
var bulkTiming = flag.Bool("bulk-timing", false, "measure the bulk creation of accounts with real password hashes")

// TestBulkTiming measures a bulk creation of 20, 100 and 200 new accounts in
// two tenants with the hashes of the program (600 000 iterations), from the
// request to the answer, and the preview of the same file. Only with
// -bulk-timing; the numbers go into the developer documentation.
func TestBulkTiming(t *testing.T) {
	if !*bulkTiming {
		t.Skip("only with -args -bulk-timing")
	}
	saved := accounts.PBKDF2Iterations
	t.Cleanup(func() { accounts.PBKDF2Iterations = saved })
	for _, n := range []int{20, 100, 200} {
		accounts.PBKDF2Iterations = saved
		m := newMulti(t)
		m.person(t, "chef", model.RoleAdmin, nil)
		chef, _ := m.login(t, "chef", 0)
		var b strings.Builder
		b.WriteString("Benutzername;Anzeigename;Mandant;Rolle\n")
		for i := range n {
			fmt.Fprintf(&b, "person%03d;Person %d;%d;\n", i, i, 1+i%2)
		}
		csv := b.String()
		start := time.Now()
		p := bulkPreview(t, chef, csv)
		preview := time.Since(start)
		accounts.PBKDF2Iterations = 600_000
		off := false
		start = time.Now()
		rec := call(chef, "POST", "/api/tenants/bulk", bulkBody(csv, p.Check, &off, testPassword), nil)
		run := time.Since(start)
		if rec.Code != 200 {
			t.Fatalf("%d accounts: %d %.300s", n, rec.Code, rec.Body.String())
		}
		t.Logf("%3d accounts: preview %v, run %v (%d hashes at once, %d processors)",
			n, preview.Round(time.Millisecond), run.Round(10*time.Millisecond), bulkWorkers(), runtime.GOMAXPROCS(0))
	}
}

// TestBulkExampleFiles: the example files of the user guide
// (testdata/konten-mandanten.csv, English .en.csv) give the plan the guide
// describes, with the tenants of its examples: four new accounts, five
// memberships, no error.
func TestBulkExampleFiles(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	chef, _ := m.login(t, "chef", 0)
	for _, c := range []struct{ file, north, south string }{
		{"konten-mandanten.csv", "Gruppe Nord", "Gruppe Süd"},
		{"konten-mandanten.en.csv", "Group North", "Group South"},
	} {
		for id, name := range map[int]string{1: c.north, 2: c.south} {
			if rec := call(chef, "POST", "/api/tenants/rename", fmt.Sprintf(`{"id":%d,"name":%q}`, id, name), nil); rec.Code != 200 {
				t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
			}
		}
		data, err := os.ReadFile(testkit.Path(t, "testdata/"+c.file))
		if err != nil {
			t.Fatal(err)
		}
		p := bulkPreview(t, chef, string(data))
		if p.Counts != (accounts.BulkCounts{Accounts: 4, Members: 5}) {
			t.Errorf("%s: %+v %+v", c.file, p.Counts, p.Rows)
		}
		if r := p.Rows[2]; r.Username != "tom.krause" || r.Tenant != 2 || r.Role != model.RoleMaintainer || r.Action != accounts.BulkMember {
			t.Errorf("%s row 4: %+v", c.file, r)
		}
		if r := p.Rows[3]; r.Role != model.RoleArchitect {
			t.Errorf("%s: empty role: %+v", c.file, r)
		}
	}
}

// TestBulkMembershipAudit: accounts from a file write the same kinds into
// the system log as by hand: a new account and a new member are added,
// another role of an existing member is a change.
func TestBulkMembershipAudit(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, nil)
	m.person(t, "anna", model.RoleReader, map[int64]string{2: model.RoleReader})
	chef, _ := m.login(t, "chef", 0)
	before := centralLog(t, m)
	csv := "Benutzername;Anzeigename;Mandant;Rolle\nneu1;Neu Eins;1;Leser\nanna;;1;Leser\nanna;;2;Architekt\n"
	p := bulkPreview(t, chef, csv)
	if rec := call(chef, "POST", "/api/tenants/bulk", bulkBody(csv, p.Check, nil, testPassword), nil); rec.Code != 200 {
		t.Fatalf("bulk: %d %s", rec.Code, rec.Body.String())
	}
	count := func(log, line string) int { return strings.Count(log, line+"\n") }
	after := centralLog(t, m)
	for _, want := range []string{
		"membership_added neu1 Mandant Alpha, Rolle Leser",
		"membership_added anna Mandant Alpha, Rolle Leser",
		"membership_changed anna Mandant Beta, Rolle Architekt",
	} {
		if n := count(after, want) - count(before, want); n != 1 {
			t.Errorf("%q: %d new entries, want 1\n%s", want, n, after)
		}
	}
	if strings.Contains(after, "membership_changed neu1") || strings.Contains(after, "membership_changed anna Mandant Alpha") {
		t.Errorf("joining logged as a change:\n%s", after)
	}
}
