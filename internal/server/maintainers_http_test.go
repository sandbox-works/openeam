package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// Maintainers over HTTP: rights per element at the endpoints of manual
// maintenance, setting maintaining accounts, name list and /api/state.
func TestMaintainerHTTP(t *testing.T) {
	sv := &Server{repo: testkit.FullImport(t)}
	testkit.FBImport(t, sv.repo)
	h := sv.Routes()
	arch := asUser(t, h, sv.repo, "arne", model.RoleArchitect)
	pia := asUser(t, h, sv.repo, "pia", model.RoleMaintainer)
	lea := asUser(t, h, sv.repo, "lea", model.RoleReader)

	// name list: only for architect and administrator, only persons
	rec := call(arch, "GET", "/api/users/names", "", nil)
	var names []PersonName
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &names) != nil {
		t.Fatalf("names: %d %s", rec.Code, rec.Body.String())
	}
	ids := map[string]string{}
	for _, n := range names {
		ids[n.Username] = n.ID
		if n.Username == "pia" && n.RoleLabel != "Pfleger" {
			t.Errorf("role Pia: %+v", n)
		}
	}
	if ids["pia"] == "" || ids["lea"] == "" {
		t.Fatalf("names incomplete: %+v", names)
	}
	for name, hh := range map[string]http.Handler{"Pfleger": pia, "Leser": lea} {
		if rec := call(hh, "GET", "/api/users/names", "", nil); rec.Code != 403 {
			t.Errorf("names as %s: %d", name, rec.Code)
		}
	}

	// set maintaining accounts: architect yes, maintainer no
	set := func(hh http.Handler, key string, users ...string) int {
		b, _ := json.Marshal(map[string]any{"key": key, "users": users})
		return call(hh, "POST", "/api/manual/maintainers", string(b), nil).Code
	}
	if c := set(pia, "A-002", ids["pia"]); c != 403 {
		t.Errorf("maintainer sets maintaining accounts: %d", c)
	}
	for _, key := range []string{"A-001", "F-001", "V-001"} {
		if c := set(arch, key, ids["pia"]); c != 200 {
			t.Fatalf("architect sets %s: %d", key, c)
		}
	}
	if c := set(arch, "A-001", ids["pia"], ids["lea"]); c != 200 {
		t.Fatalf("reader added: %d", c)
	}

	// fields: own and inherited element yes, foreign 403, reader never
	attr := func(hh http.Handler, key string) (int, string) {
		rec := call(hh, "POST", "/api/manual/attr", `{"key":"`+key+`","attr":"responsible","value":"von Hand"}`, nil)
		return rec.Code, rec.Body.String()
	}
	for key, want := range map[string]int{"A-001": 200, "F-006": 200, "A-002": 403} {
		if c, body := attr(pia, key); c != want {
			t.Errorf("Pia changes %s: %d %s, want %d", key, c, body, want)
		}
	}
	if c, body := attr(pia, "A-002"); !strings.Contains(body, "A-002") {
		t.Errorf("message does not name the element: %d %s", c, body)
	}
	if c, _ := attr(lea, "A-001"); c != 403 {
		t.Errorf("reader with entry changes: %d", c)
	}
	if rec := call(pia, "POST", "/api/manual/discard", `{"key":"A-001","attr":"responsible"}`, nil); rec.Code != 200 {
		t.Errorf("Pia discards own manual value: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(pia, "POST", "/api/manual/discard", `{"key":"A-002","attr":"responsible"}`, nil); rec.Code != 403 {
		t.Errorf("Pia discards foreign: %d", rec.Code)
	}

	// create, delete, import and priority stay forbidden
	for _, c := range []struct{ m, p, body string }{
		{"POST", "/api/manual/element", `{"type":"application","key":"A-099","name":"Neu"}`},
		{"POST", "/api/manual/element/delete", `{"key":"A-001"}`},
		{"POST", "/api/import/preview", `{}`},
		{"POST", "/api/manual/priority", `{"priority":50}`},
		{"GET", "/api/manual/suggest-key?type=application", ""},
	} {
		if rec := call(pia, c.m, c.p, c.body, nil); rec.Code != 403 {
			t.Errorf("Pia %s %s: %d", c.m, c.p, rec.Code)
		}
	}

	// relations: only with own from-end, never ‘affects’/‘serves’
	st := maintState(t, pia)
	runs := map[string]bool{}
	var foreign string
	for _, r := range st.Relations {
		if r.Type == "runs_on" && r.From == "A-001" {
			runs[r.To] = true
		}
		if r.Type == "runs_on" && strings.HasPrefix(r.From, "I-") && foreign == "" {
			foreign = r.ID
		}
	}
	free := ""
	for _, e := range st.Elements {
		if e.Type == "it_system" && !runs[e.Key] && free == "" {
			free = e.Key
		}
	}
	if free == "" || foreign == "" {
		t.Fatalf("test data: free %q, foreign %q", free, foreign)
	}
	rel := func(typ, from, to string) *httptest.ResponseRecorder {
		return call(pia, "POST", "/api/manual/relation", `{"type":"`+typ+`","from":"`+from+`","to":"`+to+`"}`, nil)
	}
	rec = rel("runs_on", "A-001", free)
	var created struct{ ID string }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &created) != nil || created.ID == "" {
		t.Fatalf("own relation: %d %s", rec.Code, rec.Body.String())
	}
	if rec := rel("runs_on", "A-002", free); rec.Code != 403 || !strings.Contains(rec.Body.String(), "Von-Element") {
		t.Errorf("foreign from-end: %d %s", rec.Code, rec.Body.String())
	}
	if rec := rel("affects", "V-001", "A-001"); rec.Code != 403 {
		t.Errorf("affects despite own initiative: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(pia, "POST", "/api/manual/relation/delete", `{"id":"`+foreign+`"}`, nil); rec.Code != 403 {
		t.Errorf("delete foreign relation: %d", rec.Code)
	}
	if rec := call(pia, "POST", "/api/manual/relation/delete", `{"id":"`+created.ID+`"}`, nil); rec.Code != 200 {
		t.Errorf("delete own relation: %d %s", rec.Code, rec.Body.String())
	}

	// /api/state: effective maintaining accounts with origin, ‘my elements’
	st = maintState(t, pia)
	if _, ok := st.Mine["A-001"]; !ok || st.Mine["F-006"] == "" || st.Mine["A-002"] != "" {
		t.Errorf("Mine: %v", st.Mine)
	}
	if _, ok := st.Mine["A-002"]; ok {
		t.Errorf("A-002 does not belong to Pia")
	}
	got := map[string]maintenance.MaintainerView{}
	for _, m := range st.Maintainers["A-001"] {
		got[m.Name] = m
	}
	if !got["PIA"].Effective || got["LEA"].Effective || got["LEA"].RoleLabel != "Leser" || len(got) != 2 {
		t.Errorf("maintaining accounts A-001: %+v", st.Maintainers["A-001"])
	}
	if ms := st.Maintainers["F-006"]; len(ms) != 1 || ms[0].Name != "PIA" || ms[0].Via != "F-001" {
		t.Errorf("inherited F-006: %+v", ms)
	}
	if st := maintState(t, arch); len(st.Mine) != 0 || len(st.Maintainers["A-001"]) != 2 {
		t.Errorf("architect: mine %v, maintaining accounts %v", st.Mine, st.Maintainers["A-001"])
	}
}

func maintState(t *testing.T, h http.Handler) StateView {
	t.Helper()
	rec := call(h, "GET", "/api/state", "", nil)
	var st StateView
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil {
		t.Fatalf("state: %d %s", rec.Code, rec.Body.String())
	}
	return st
}

// The UI does not compute its own elements itself but
// reads ‘mine’ from /api/state; the list of forbidden relation types is
// the same as in the server, the role maintainer can be chosen in account management.
func TestMaintainerUI(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	// MAINT_NEVER = [K.rel.affects, K.rel.serves]; keys from modelKeys
	m := regexp.MustCompile(`MAINT_NEVER = \[(K\.rel\.[^\]]*)\];`).FindStringSubmatch(js)
	if m == nil {
		t.Fatal("MAINT_NEVER not found")
	}
	var got []string
	for _, x := range regexp.MustCompile(`K\.rel\.(\w+)`).FindAllStringSubmatch(m[1], -1) {
		got = append(got, model.Keys()["rel"][x[1]])
	}
	if strings.Join(got, ",") != strings.Join(maintenance.RelTypesNever, ",") {
		t.Errorf("UI %v, server %v", got, maintenance.RelTypesNever)
	}
	for _, want := range []string{"S.mine", "S.maintainers", "'/api/manual/maintainers'", "'/api/users/names'", "const ROLES = ['reader', 'maintainer', 'architect', 'admin']"} {
		if !strings.Contains(js, want) {
			t.Errorf("web/app.js without %s", want)
		}
	}
	html, _ := fs.ReadFile(web.Files, "index.html")
	if !strings.Contains(string(html), `<option value="maintainer" data-t="role.label.maintainer"></option>`) {
		t.Error("role maintainer missing when creating an account")
	}
}
