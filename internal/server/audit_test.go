package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// Who changed it: manual values and imports carry the account; the view for
// the UI names the display name; old values without an account stay without a
// person.
func TestWhoChanged(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)} // values from the time before login
	h := sv.Routes()
	anna := testkit.TestUser(t, sv.repo, "anna", model.RoleArchitect, testPassword)
	bernd := testkit.TestUser(t, sv.repo, "bernd", model.RoleArchitect, testPassword)
	testkit.Update(t, sv.repo, func(tx store.Tx) error {
		u, _ := tx.User(anna.ID)
		u.DisplayName = "Anna Albers"
		return tx.PutUser(u)
	})
	testkit.Update(t, sv.repo, func(tx store.Tx) error { // import from the time before login
		return tx.AddImport(model.ImportLog{Time: testkit.Now, File: "alt.xlsx", Sheet: "x", Source: "excel", Target: "application"})
	})
	ah := asUser(t, h, sv.repo, "anna", model.RoleArchitect)
	bh := asUser(t, h, sv.repo, "bernd", model.RoleArchitect)

	if rec := call(ah, "POST", "/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.0"}`, nil); rec.Code != 200 {
		t.Fatalf("change field: %d %s", rec.Code, rec.Body.String())
	}
	sv.uploadStore().set("b", &Upload{UserID: bernd.ID, Filename: "liste.csv",
		Sheets: []importer.Sheet{{Name: "liste", Rows: [][]string{{"Kennung", "vendor"}, {"A-002", "Neu GmbH"}}}}, Created: time.Now()})
	b, _ := json.Marshal(map[string]any{"uploadId": "b", "sheet": "liste", "target": "update", "keyColumn": "Kennung",
		"mapping": map[string]string{"vendor": "vendor"}, "source": "liste", "priority": 95})
	if rec := call(bh, "POST", "/api/import/commit", string(b), nil); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}

	testkit.View(t, sv.repo, func(tx store.Tx) error {
		e, _ := tx.Element("A-001")
		for _, v := range e.Attrs["version"] {
			if v.Source == model.ManualSource && v.By != anna.ID {
				t.Errorf("manual value without Anna: %+v", v)
			}
			if v.Source != model.ManualSource && v.By != "" {
				t.Errorf("old import value with a person: %+v", v)
			}
		}
		e, _ = tx.Element("A-002")
		for _, v := range e.Attrs["vendor"] {
			if v.Source == "liste" && v.By != bernd.ID {
				t.Errorf("import value without Bernd: %+v", v)
			}
		}
		im, _ := tx.Imports()
		if last := im[len(im)-1]; last.User != bernd.ID || last.File != "liste.csv" {
			t.Errorf("import log: %+v", last)
		}
		if im[0].User != "" {
			t.Errorf("old import with a person: %+v", im[0])
		}
		return nil
	})

	var st StateView
	json.Unmarshal(call(ah, "GET", "/api/state", "", nil).Body.Bytes(), &st)
	got := map[string]AttrView{}
	for _, e := range st.Elements {
		if e.Key == "A-001" {
			got["version"], got["name"] = e.Attrs["version"], e.Attrs["name"]
		}
		if e.Key == "A-002" {
			got["hersteller"] = e.Attrs["vendor"]
		}
	}
	if got["version"].By != "Anna Albers" || got["version"].Src != model.ManualSource {
		t.Errorf("view manual value: %+v", got["version"])
	}
	if got["hersteller"].By != "BERND" {
		t.Errorf("view import value: %+v", got["hersteller"])
	}
	if got["name"].By != "" {
		t.Errorf("value from before login with a person: %+v", got["name"])
	}
	if last := st.Imports[len(st.Imports)-1]; last.UserName != "BERND" || st.Imports[0].UserName != "" {
		t.Errorf("import log in the view: %+v / %+v", last, st.Imports[0])
	}
	// without a change the manual value stays with Anna, even if Bernd saves the same value
	call(bh, "POST", "/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.0"}`, nil)
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		e, _ := tx.Element("A-001")
		for _, v := range e.Attrs["version"] {
			if v.Source == model.ManualSource && v.By != anna.ID {
				t.Errorf("same value changed the person: %+v", v)
			}
		}
		return nil
	})
}

// Every writing action ends up in the audit log with person, object and
// summary text; field changes with old and new value.
func TestAuditWritingActions(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	h := sv.Routes()
	adm := asUser(t, h, sv.repo, "verwalter", model.RoleAdmin)
	var uid string
	testkit.View(t, sv.repo, func(tx store.Tx) error { u, _ := tx.UserByName("verwalter"); uid = u.ID; return nil })
	start := auditCount(t, sv.repo)
	steps := []struct{ path, body string }{
		{"/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.0"}`},
		{"/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.0"}`}, // unchanged: no entry
		{"/api/manual/discard", `{"key":"A-001","attr":"version"}`},
		{"/api/manual/element", `{"type":"application","key":"A-099","name":"Zeiterfassung"}`},
		{"/api/manual/relation", `{"type":"supports","from":"A-099","to":"F-001"}`},
		{"/api/manual/relation/delete", `{"id":"supports|A-099|F-001"}`},
		{"/api/manual/relation", `{"type":"supports","from":"A-099","to":"F-001"}`},
		{"/api/manual/element/delete", `{"key":"A-099"}`},
		{"/api/manual/priority", `{"priority":95}`},
		{"/api/manual/priority", `{"priority":95}`}, // unchanged
		{"/api/reset", `{}`},
	}
	for _, s := range steps {
		if rec := call(adm, "POST", s.path, s.body, nil); rec.Code != 200 {
			t.Fatalf("%s: %d %s", s.path, rec.Code, rec.Body.String())
		}
	}
	var got []string
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		au, _ := tx.Audit()
		for _, e := range au[start:] {
			if e.UserID != uid || e.Remote != "192.0.2.1" {
				t.Errorf("person or address missing: %+v", e)
			}
			got = append(got, e.Action+" | "+e.Object+" | "+e.Detail)
		}
		return nil
	})
	want := []string{
		"field_changed | A-001 | Version: „8.2“ → „9.0“",
		"field_discarded | A-001 | Version: Handwert „9.0“ verworfen, gilt jetzt „8.2“",
		"element_created | A-099 | „Zeiterfassung“ (Anwendungssysteme)",
		"relation_created | A-099 → F-001 | unterstützt",
		"relation_deleted | A-099 → F-001 | unterstützt",
		"relation_created | A-099 → F-001 | unterstützt",
		"element_deleted | A-099 | „Zeiterfassung“ (Anwendungssysteme), 1 Beziehung mitgelöscht",
		"priority_changed | manuell | Priorität 90 → 95",
		"reset_all |  | 41 Elemente und 69 Beziehungen gelöscht; Konten, Zugangsschlüssel und Protokoll bleiben",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("audit log:\n%s\nexpected:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestAuditManualValueWithoutEffect: if a new manual value does not change the
// resolved value, the summary text says what it does instead of „3“ → „3“.
// Counter-check: a real change stays „old → new“.
func TestAuditManualValueWithoutEffect(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	h := sv.Routes()
	adm := asUser(t, h, sv.repo, "verwalter", model.RoleAdmin)
	set := func(key, attr, value string) {
		t.Helper()
		body := `{"key":"` + key + `","attr":"` + attr + `","value":"` + value + `"}`
		if rec := call(adm, "POST", "/api/manual/attr", body, nil); rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", key, attr, rec.Code, rec.Body.String())
		}
	}
	start := auditCount(t, sv.repo)
	set("F-001", model.AttrMaturity, "3") // (1) as Excel: keeps the value
	set("F-001", model.AttrMaturity, "4") // counter-check: the resolved value changes
	set("F-001", model.AttrMaturity, "4") // unchanged: no entry
	// (2) Excel gets precedence over 'manual' (90): the manual value does not apply
	testkit.Update(t, sv.repo, func(tx store.Tx) error { return tx.SetSource("excel", 95) })
	set("A-001", model.AttrVersion, "9.5")
	set("A-002", model.AttrVersion, "") // 'deliberately empty', does not apply either
	var got []string
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		au, _ := tx.Audit()
		for _, e := range au[start:] {
			got = append(got, e.Action+" | "+e.Object+" | "+e.Detail)
		}
		return nil
	})
	want := []string{
		"field_changed | F-001 | Reifegrad: Handwert „3“ gesetzt, gültiger Wert unverändert",
		"field_changed | F-001 | Reifegrad: „3“ → „4“",
		"field_changed | A-001 | Version: Handwert „9.5“ gesetzt, gilt nicht, Quelle „excel“ hat Vorrang",
		"field_changed | A-002 | Version: Handwert (leer) gesetzt, gilt nicht, Quelle „excel“ hat Vorrang",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("audit log:\n%s\nexpected:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// display for an English reader: own key, not 'old → new'
	var page struct {
		Entries []struct{ Detail string } `json:"entries"`
	}
	en := func(req *http.Request) { req.Header.Set("Accept-Language", "en") }
	call(adm, "POST", "/api/auth/language", `{"language":"en"}`, nil)
	json.Unmarshal(call(adm, "GET", "/api/audit?action=field_changed", "", en).Body.Bytes(), &page)
	joined := ""
	for _, e := range page.Entries {
		joined += e.Detail + "\n"
	}
	for _, s := range []string{"manual value ‘3’ set, valid value unchanged", "not in effect, source ‘excel’ takes precedence"} {
		if !strings.Contains(joined, s) {
			t.Errorf("English: %q missing in\n%s", s, joined)
		}
	}
}

// Import and backup in the audit log, with file, counts and priority.
func TestAuditImportAndBackup(t *testing.T) {
	dir := t.TempDir()
	r, err := store.OpenSQLite(filepath.Join(dir, "openeam.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	sv := &Server{repo: r}
	h := sv.Routes()
	adm := asUser(t, h, r, "verwalter", model.RoleAdmin)
	var uid string
	testkit.View(t, r, func(tx store.Tx) error { u, _ := tx.UserByName("verwalter"); uid = u.ID; return nil })
	sh := testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx")
	sv.uploadStore().set("x", &Upload{UserID: uid, Filename: "nordwind.xlsx", Sheets: sh, Created: time.Now()})
	b, _ := json.Marshal(map[string]any{"uploadId": "x", "source": "excel", "priority": 50,
		"items": []importer.BatchItem{{Sheet: "Anwendungssysteme", Target: "application"}, {Sheet: "IT-Systeme", Target: "it_system"}}})
	if rec := call(adm, "POST", "/api/import/batch/commit", string(b), nil); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(adm, "POST", "/api/backup", "", nil); rec.Code != 200 {
		t.Fatalf("backup: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		var got []string
		for _, e := range au {
			if e.Action == "import" || e.Action == "backup" {
				if e.UserID != uid {
					t.Errorf("without a person: %+v", e)
				}
				got = append(got, e.Action+" | "+e.Object+" | "+regexp.MustCompile(`\d+ KB`).ReplaceAllString(e.Detail, "n KB"))
			}
		}
		want := []string{
			"import | nordwind.xlsx / Anwendungssysteme | Anwendungssysteme, Quelle „excel“ (Priorität 50, neue Quelle): 9 neu, 0 geändert, 0 unverändert, 0 Fehler, 0 Konflikte",
			"import | nordwind.xlsx / IT-Systeme | IT-Systeme, Quelle „excel“ (Priorität 50): 5 neu, 0 geändert, 0 unverändert, 0 Fehler, 0 Konflikte",
		}
		if len(got) != 3 || strings.Join(got[:2], "\n") != strings.Join(want, "\n") ||
			!regexp.MustCompile(`^backup \| openeam-\d{4}-\d\d-\d\d-\d{4}\.db \| Sicherung erstellt \(n KB\)$`).MatchString(got[2]) {
			t.Errorf("audit log:\n%s", strings.Join(got, "\n"))
		}
		return nil
	})
}

func auditCount(t *testing.T, r store.Repository) int {
	t.Helper()
	var n int
	testkit.View(t, r, func(tx store.Tx) error { au, err := tx.Audit(); n = len(au); return err })
	return n
}

// Filter by period, account and action, page by page, newest first; same
// results in JSON and SQLite (runs against JSON with EA_STORE=json).
func TestAuditFilterAndPages(t *testing.T) {
	r := testkit.NewRepo(t)
	a := testkit.TestUser(t, r, "anna", model.RoleArchitect, testPassword)
	b := testkit.TestUser(t, r, "bernd", model.RoleReader, testPassword)
	start := auditCount(t, r)
	day := time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local)
	testkit.Update(t, r, func(tx store.Tx) error {
		for i := 0; i < 120; i++ {
			e := model.AuditEntry{Time: day.Add(time.Duration(i) * 6 * time.Hour), Action: "login", Object: fmt.Sprint(i), Remote: "x"}
			switch i % 3 {
			case 0:
				e.UserID = a.ID
			case 1:
				e.UserID, e.Action = b.ID, "field_changed"
			}
			if err := tx.AddAudit(e); err != nil {
				return err
			}
		}
		return nil
	})
	q := func(f store.AuditFilter) ([]model.AuditEntry, int) {
		var es []model.AuditEntry
		var n int
		testkit.View(t, r, func(tx store.Tx) (err error) { es, n, err = tx.AuditQuery(f); return err })
		return es, n
	}
	objs := func(es []model.AuditEntry) string {
		var s []string
		for _, e := range es {
			s = append(s, e.Object)
		}
		return strings.Join(s, ",")
	}
	es, n := q(store.AuditFilter{Limit: 5})
	if n != 120+start || objs(es) != "119,118,117,116,115" || es[0].Seq <= es[1].Seq {
		t.Errorf("newest first: %d %s", n, objs(es))
	}
	if es, _ := q(store.AuditFilter{Limit: 5, Offset: 5}); objs(es) != "114,113,112,111,110" {
		t.Errorf("page 2: %s", objs(es))
	}
	if es, n := q(store.AuditFilter{UserID: a.ID, Limit: 3}); n != 40 || objs(es) != "117,114,111" {
		t.Errorf("account: %d %s", n, objs(es))
	}
	if es, n := q(store.AuditFilter{UserID: store.AuditNoUser}); n != 40 || objs(es[:2]) != "119,116" {
		t.Errorf("without account: %d %s", n, objs(es))
	}
	if es, n := q(store.AuditFilter{Action: "field_changed", UserID: b.ID, Limit: 2}); n != 40 || objs(es) != "118,115" {
		t.Errorf("action: %d %s", n, objs(es))
	}
	// 2 November all day: entries 4 to 7 (every six hours from 9 o'clock on the 1st)
	f, _, err := accounts.ParseAuditFilter(map[string][]string{"from": {"2026-11-02"}, "to": {"2026-11-02"}})
	if err != nil {
		t.Fatal(err)
	}
	if es, n := q(f); n != 4 || objs(es) != "6,5,4,3" {
		t.Errorf("period: %d %s", n, objs(es))
	}
	f.Action = "login"
	f.UserID = store.AuditNoUser
	if es, n := q(f); n != 1 || objs(es) != "5" {
		t.Errorf("period and action: %d %s", n, objs(es))
	}
	for _, bad := range []map[string][]string{
		{"from": {"2.11.2026"}}, {"from": {"2026-11-03"}, "to": {"2026-11-02"}}, {"page": {"0"}}, {"size": {"5000"}},
	} {
		if _, _, err := accounts.ParseAuditFilter(bad); err == nil {
			t.Errorf("rejection expected: %v", bad)
		}
	}
}

// GET /api/audit: pages, names, selection lists, only for administrators.
func TestAuditHTTP(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	h := sv.Routes()
	adm := asUser(t, h, sv.repo, "verwalter", model.RoleAdmin)
	arch := asUser(t, h, sv.repo, "arno", model.RoleArchitect)
	for i := 0; i < 60; i++ {
		call(h, "POST", "/api/auth/login", `{"username":"arno","password":"falsch-falsch-falsch"}`,
			func(r *http.Request) { r.RemoteAddr = fmt.Sprintf("192.0.2.%d:1", i) })
	}
	if rec := call(arch, "GET", "/api/audit", "", nil); rec.Code != 403 {
		t.Errorf("architect: %d", rec.Code)
	}
	var p accounts.AuditPage
	rec := call(adm, "GET", "/api/audit?page=2&action=login_failed", "", nil)
	json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != 200 || p.Total != 60 || p.Pages != 2 || p.Page != 2 || len(p.Entries) != 10 || p.PageSize != accounts.AuditPageSize {
		t.Fatalf("page 2: %d total %d pages %d entries %d", rec.Code, p.Total, p.Pages, len(p.Entries))
	}
	if e := p.Entries[0]; e.User != "ARNO" || e.Username != "arno" || e.ActionLabel != "Anmeldung fehlgeschlagen" {
		t.Errorf("entry: %+v", e)
	}
	if len(p.Users) != 2 || len(p.Actions) != len(accounts.AuditActions) {
		t.Errorf("selection lists: %d accounts, %d actions", len(p.Users), len(p.Actions))
	}
	if rec := call(adm, "GET", "/api/audit?from=gestern", "", nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"from"`) {
		t.Errorf("wrong date: %d %s", rec.Code, rec.Body.String())
	}
}

// Every action the code writes to the audit log has a name for the UI,
// and every action in the list occurs in the code.
func TestEveryAuditActionHasAName(t *testing.T) {
	re := regexp.MustCompile(`(?:Action: "|\.Log\(tx, "|AuditEntry\(\w+, (?:[\w.]+|""), "|logInTenant\(r, [\w.]+, "|logCentral\(r, ")([^"]+)"`)
	used := map[string]bool{}
	for _, f := range testkit.ProgramFiles(t) {
		src, _ := os.ReadFile(testkit.Path(t, f))
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			used[m[1]] = true
		}
	}
	known := map[string]bool{}
	for _, a := range accounts.AuditActions {
		known[a] = true
		if !used[a] {
			t.Errorf("action %q is in the list but does not occur in the code", a)
		}
		if !lang.HasText("audit.label." + a) {
			t.Errorf("action %q has no name in the language file (audit.label.%s)", a, a)
		}
	}
	for a := range used {
		if !known[a] {
			t.Errorf("action %q has no name in auditActions", a)
		}
	}
}

// Upgrade from schema 2 to 3: existing audit log entries get the
// timestamp for the filter.
func TestSQLiteUpgradeAudit(t *testing.T) {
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
		ms[0].SQL, ms[1].SQL,
		`INSERT INTO schema_migrations VALUES (1, 'x'), (2, 'x')`,
		`INSERT INTO audit_log VALUES ('a1', 1, '2026-11-07T13:17:00.25+01:00', NULL, 'anmelden-fehlgeschlagen', '', 'x', '127.0.0.1')`,
		`INSERT INTO audit_log VALUES ('a2', 2, '2026-11-08T00:30:00Z', NULL, 'anmelden-fehlgeschlagen', '', 'y', '127.0.0.1')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	r := testkit.OpenSQLite(t, path)
	var at int64
	if err := r.DB.QueryRow(`SELECT at FROM audit_log WHERE id = 'a1'`).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 7, 12, 17, 0, 250e6, time.UTC).UnixMilli(); at != want {
		t.Errorf("at = %d, expected %d", at, want)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		es, n, err := tx.AuditQuery(store.AuditFilter{From: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)})
		if err != nil || n != 1 || es[0].Detail != "y" || es[0].Seq != 2 {
			t.Errorf("filter after upgrade: %d %+v %v", n, es, err)
		}
		return nil
	})
}

// Upper and lower case and spaces in the user name: „Anna“ and
// „anna“ are the same account; spaces inside are not allowed.
func TestUsernameUnique(t *testing.T) {
	r := testkit.NewRepo(t)
	admin := testkit.TestUser(t, r, "verwalter", model.RoleAdmin, testPassword)
	var pw string
	testkit.Update(t, r, func(tx store.Tx) (err error) {
		_, pw, err = accounts.AdminCreateUser(tx, admin, accounts.NewUser{Username: "Anna", Role: model.RoleReader}, "x", testkit.Now)
		return err
	})
	for _, name := range []string{"anna", "ANNA", " Anna ", "\tanna\n"} {
		err := r.Update(func(tx store.Tx) error {
			_, _, err := accounts.AdminCreateUser(tx, admin, accounts.NewUser{Username: name, Role: model.RoleReader}, "x", testkit.Now)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "gibt es schon") {
			t.Errorf("%q as second account: %v", name, err)
		}
	}
	for _, name := range []string{"anna m", "an na", "anna m"} {
		if _, err := accounts.NormalizeUsername(name); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
	for _, name := range []string{"ANNA", " Anna "} {
		if res := testkit.Login(t, r, name, pw, "x", testkit.Now); !res.OK() {
			t.Errorf("login as %q: %s", name, res.Message.In(lang.Default))
		}
	}
	testkit.View(t, r, func(tx store.Tx) error {
		us, _ := tx.Users()
		if len(us) != 2 || us[0].Username != "anna" {
			t.Errorf("accounts: %d %+v", len(us), us[0])
		}
		return nil
	})
}

// Secrets (passwords, initial passwords, setup code, session
// tokens, password hashes) never appear in the audit log, the log output
// or error messages. Initial passwords appear only in the one response
// that hands them out; session tokens only in the cookie.
func TestNoSecrets(t *testing.T) {
	var logs bytes.Buffer
	oplog.Setup(&logs, "text")
	t.Cleanup(func() { oplog.Setup(os.Stderr, "text") })

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "openeam.db")
	repo, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sv := &Server{repo: repo}
	code, err := sv.PrepareSetup()
	if err != nil {
		t.Fatal(err)
	}
	h := sv.Routes()
	const (
		adminPw  = "geheim-verwalter-1"
		adminPw2 = "geheim-verwalter-2"
		wrongPw  = "falsch-geraten-77"
		shortPw  = "kurz-123"
		annaPw   = "geheim-anna-12345"
	)
	secrets := []string{code, adminPw, adminPw2, wrongPw, shortPw, annaPw}
	var bodies []string // all responses except the intended outputs
	do := func(c *http.Cookie, method, path, body string) *http.Response {
		t.Helper()
		var prep func(*http.Request)
		if c != nil {
			prep = withCookie(c)
		}
		rec := call(h, method, path, body, prep)
		bodies = append(bodies, rec.Body.String())
		return rec.Result()
	}
	cookie := func(res *http.Response) *http.Cookie {
		for _, c := range res.Cookies() {
			if c.Name == "session" && c.Value != "" {
				secrets = append(secrets, c.Value)
				return c
			}
		}
		t.Fatalf("no cookie: %d", res.StatusCode)
		return nil
	}
	setup := func(c, pw string) string {
		return `{"code":"` + c + `","username":"verwalter","displayName":"Vera Verwalter","password":"` + pw + `"}`
	}
	do(nil, "POST", "/api/auth/setup", setup("0000-0000", adminPw))
	do(nil, "POST", "/api/auth/setup", setup(code, shortPw))
	adm := cookie(do(nil, "POST", "/api/auth/setup", setup(code, adminPw)))
	do(nil, "POST", "/api/auth/login", `{"username":"verwalter","password":"`+wrongPw+`"}`)
	do(nil, "POST", "/api/auth/login", `{"username":"`+adminPw+`","password":"`+adminPw+`"}`) // password in the name field
	for i := 0; i < 5; i++ {                                                                  // locks the pair: event in the log, never the name
		do(nil, "POST", "/api/auth/login", `{"username":"ernst","password":"`+wrongPw+`"}`)
	}
	do(adm, "POST", "/api/auth/password", `{"oldPassword":"`+wrongPw+`","newPassword":"`+adminPw2+`"}`)
	do(adm, "POST", "/api/auth/password", `{"oldPassword":"`+adminPw+`","newPassword":"`+shortPw+`"}`)
	do(adm, "POST", "/api/auth/password", `{"oldPassword":"`+adminPw+`","newPassword":"`+adminPw2+`"}`)
	adm = cookie(do(nil, "POST", "/api/auth/login", `{"username":"verwalter","password":"`+adminPw2+`"}`))

	// Create an account and reset the initial password: the password appears in
	// exactly this one response.
	rec := call(h, "POST", "/api/users", `{"username":"Anna","displayName":"Anna Albers","role":"architect"}`, withCookie(adm))
	var created struct {
		User     AccountView
		Password string
	}
	json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Password == "" {
		t.Fatalf("create: %s", rec.Body.String())
	}
	start1 := created.Password
	rec = call(h, "POST", "/api/users/update", `{"id":"`+created.User.ID+`","resetPassword":true}`, withCookie(adm))
	var reset struct{ Password string }
	json.Unmarshal(rec.Body.Bytes(), &reset)
	if reset.Password == "" {
		t.Fatalf("reset: %s", rec.Body.String())
	}
	secrets = append(secrets, start1, reset.Password)
	do(nil, "POST", "/api/auth/login", `{"username":"anna","password":"`+start1+`"}`) // old initial password
	anna := cookie(do(nil, "POST", "/api/auth/login", `{"username":"anna","password":"`+reset.Password+`"}`))
	do(anna, "POST", "/api/auth/password", `{"oldPassword":"`+reset.Password+`","newPassword":"`+annaPw+`"}`)
	do(anna, "POST", "/api/users/update", `{"id":"`+created.User.ID+`","resetPassword":true}`) // 403
	do(anna, "POST", "/api/auth/logout", "")
	do(adm, "GET", "/api/users", "")
	do(adm, "GET", "/api/audit?size=200", "")
	do(adm, "GET", "/api/state", "")
	do(adm, "GET", "/api/auth/status", "")
	// emergency access via the command line
	emPw, err := EmergencyResetPassword(repo, "anna", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	secrets = append(secrets, emPw)
	do(nil, "POST", "/api/auth/login", `{"username":"anna","password":"`+emPw+`"}`)
	if err := EmergencyUnlock(repo, "anna", time.Now()); err != nil {
		t.Fatal(err)
	}

	var hashes []string
	var audit []byte
	testkit.View(t, repo, func(tx store.Tx) error {
		us, _ := tx.Users()
		for _, u := range us {
			hashes = append(hashes, u.PasswordHash)
		}
		au, _ := tx.Audit()
		audit, _ = json.Marshal(au)
		if len(au) < 12 {
			t.Errorf("only %d audit log entries", len(au))
		}
		return nil
	})
	repo.Close()
	do(adm, "GET", "/api/state", "") // database closed: error 500, into the log
	dbFile, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]string{
		"protocol":  string(audit),
		"Log":       logs.String(),
		"Antworten": strings.Join(bodies, "\n"),
		"Datenbank": string(dbFile),
	}
	for _, want := range []string{"event=login_locked", "event=ui_error"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log without %s:\n%s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), "ernst") {
		t.Error("user name in the operations log")
	}
	if _, err := os.Stat(dbPath + "-wal"); err == nil {
		t.Error("WAL file still there after closing")
	}
	for where, text := range places {
		for _, s := range secrets {
			if s != "" && strings.Contains(text, s) {
				t.Errorf("secret %q appears in: %s", s, where)
			}
		}
		if where != "Datenbank" {
			for _, hs := range append(hashes, "pbkdf2-sha256$") {
				if strings.Contains(text, hs) {
					t.Errorf("password hash appears in: %s", where)
				}
			}
		}
	}
}

// On creation only a–z, ä, ö, ü, ß, 0–9 and . _ - @; the message names the
// allowed characters and the rejected one. Existing accounts with other
// characters can still log in.
func TestUsernameCharacters(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	adm := loggedIn(t, sv, model.RoleAdmin)
	h := sv.Routes()
	for name, shown := range map[string]string{
		"аnna":   "„а“ (Zeichen U+0430)", // Cyrillic а
		"anna!":  "„!“",
		"an#na":  "„#“",
		"anna m": "ein Leerzeichen",
		"anna m": "ein Leerzeichen",
		"annа":   "U+0430",
	} {
		b, _ := json.Marshal(map[string]string{"username": name, "role": "reader"})
		rec := call(adm, "POST", "/api/users", string(b), nil)
		body := rec.Body.String()
		if rec.Code != 400 || !strings.Contains(body, `"field":"username"`) || !strings.Contains(body, shown) ||
			!strings.Contains(body, "a–z, ä, ö, ü, ß, Ziffern 0–9 und . _ - @") {
			t.Errorf("%q: %d %s", name, rec.Code, body)
		}
	}
	// allowed, also with capitals and umlauts
	if rec := call(adm, "POST", "/api/users", `{"username":"Jürgen.Weiß@Nordwind","role":"reader"}`, nil); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"username":"jürgen.weiß@nordwind"`) {
		t.Errorf("allowed name: %d %s", rec.Code, rec.Body.String())
	}
	// setup checks the same way
	r2 := testkit.NewRepo(t)
	sv2 := &Server{repo: r2}
	code, _ := sv2.PrepareSetup()
	if rec := call(sv2.Routes(), "POST", "/api/auth/setup", `{"code":"`+code+`","username":"аdmin","password":"`+testPassword+`"}`, nil); rec.Code != 400 {
		t.Errorf("setup with Cyrillic name: %d", rec.Code)
	}
	// existing account with a name no longer allowed today: login works
	testkit.Update(t, sv.repo, func(tx store.Tx) error {
		hash, err := accounts.HashPassword(testPassword)
		if err != nil {
			return err
		}
		return tx.PutUser(&model.User{ID: store.NewUUID(), Username: "josé", DisplayName: "José", Role: model.RoleReader,
			PasswordHash: hash, Active: true, AuthSource: accounts.AuthLocal, CreatedAt: testkit.Now})
	})
	c := loginCookie(t, h, "José", testPassword)
	if rec := call(h, "GET", "/api/state", "", withCookie(c)); rec.Code != 200 {
		t.Errorf("old account josé: %d", rec.Code)
	}
}
