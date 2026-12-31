package server

// Isolation of the tenants (grows with every later step). Tenant A (Alpha)
// holds Nordwind and markers; an administrator of tenant B (Beta) calls every
// endpoint, with session and with keys of B, and also aims at keys, IDs and
// uploads of A. No answer may contain a marker of A, and A must stay exactly
// as it was. Every endpoint (routeRights, publicRoutes, v1Ops) needs a case
// here, otherwise the test fails. A counter-check with an account of A shows
// that the markers would be found.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// isoMarkers are texts that exist only in tenant A (no Nordwind names: B
// uploads the monitoring file, which names Nordwind applications itself).
// isoUploadCSV is the upload of anna in A; its marker must never show in B.
const isoUploadCSV = "Kennung;Name\nA-077;ALPHA-GEHEIM-UPLOAD\n"

// isoImportBody are the fields of an import of isoUploadCSV: with sheet
// and mapping, so that a leaky server would show the row of A.
const isoImportBody = `"sheet":"CSV","source":"x","priority":30,"target":"application","keyColumn":"Kennung","mapping":{"Kennung":"key","Name":"name"}`

var isoMarkers = []string{"ALPHA-GEHEIM-UPLOAD", "ALPHA-GEHEIM-ELEMENT", "ALPHA-GEHEIM-PLAN", "alpha-geheim-quelle", "ALPHA-GEHEIM-PROTOKOLL", `"Alpha"`, "nordwind-beispieldaten",
	"ALPHA-GEHEIM-SCHLUESSEL"}

// isoCase is the call of one endpoint: path with values, JSON body (or a
// multipart file), and who calls (session of the B admin, or a key of B).
type isoCase struct {
	path, body string
	file       string // multipart upload of this file from testdata
	as         string // "session" (default), "read", "deliver"
	code       int    // expected status for the system administrator in TestTenantAdminRoles (0 = 200)
}

// isoCases holds one case per endpoint. The values aim at A wherever an
// endpoint takes a key or ID: A-002, F-001 and the relation exist only in
// A (B has its own A-001).
func isoCases(env *isoEnv) map[string]isoCase {
	expires := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	return map[string]isoCase{
		// public
		"GET /api/auth/status": {path: "/api/auth/status"},
		"POST /api/auth/setup": {path: "/api/auth/setup", body: `{"code":"x","username":"neu","password":"irgendwas-langes-1"}`},
		"POST /api/auth/login": {path: "/api/auth/login", body: `{"username":"beate","password":"falsch"}`},
		"GET /api/texts":       {path: "/api/texts"},
		"GET /api/v1/health":   {path: "/api/v1/health"},
		// own account and choice of the tenant
		"POST /api/auth/password":   {path: "/api/auth/password", body: `{"oldPassword":"falsch","newPassword":"y"}`},
		"POST /api/auth/language":   {path: "/api/auth/language", body: `{"language":"de"}`},
		"POST /api/auth/reset-note": {path: "/api/auth/reset-note", body: `{}`},
		"POST /api/auth/tenant":     {path: "/api/auth/tenant", body: `{"tenant":1}`},
		"POST /api/auth/logout":     {path: "/api/auth/logout", as: "other"},
		// views
		"GET /api/state":     {path: "/api/state"},
		"GET /api/gaps":      {path: "/api/gaps"},
		"GET /api/compare":   {path: "/api/compare?to=2028-01-01"},
		"GET /api/portfolio": {path: "/api/portfolio"},
		"GET /api/graph":     {path: "/api/graph?key=A-002"},
		"GET /api/picture":   {path: "/api/picture?mode=target&date=2028-01-01"},
		"GET /api/audit":     {path: "/api/audit"},
		// maintenance aimed at A
		"GET /api/manual/suggest-key":      {path: "/api/manual/suggest-key?type=" + model.TypeApplication},
		"POST /api/manual/element":         {path: "/api/manual/element", body: `{"type":"application","key":"A-002","name":"Kollision"}`},
		"POST /api/manual/element/delete":  {path: "/api/manual/element/delete", body: `{"key":"A-002"}`},
		"POST /api/manual/attr":            {path: "/api/manual/attr", body: `{"key":"A-002","attr":"name","value":"überschrieben"}`},
		"POST /api/manual/discard":         {path: "/api/manual/discard", body: `{"key":"A-002","attr":"name"}`},
		"POST /api/manual/dates":           {path: "/api/manual/dates", body: `{"key":"V-001","start":"2027-01-01","end":"2027-06-30"}`},
		"POST /api/manual/dates/undo":      {path: "/api/manual/dates/undo", body: `{"key":"V-001"}`},
		"POST /api/manual/relation":        {path: "/api/manual/relation", body: `{"type":"uses","from":"F-001","to":"A-002"}`},
		"POST /api/manual/relation/delete": {path: "/api/manual/relation/delete", body: `{"id":"` + env.relA + `"}`},
		"POST /api/manual/priority":        {path: "/api/manual/priority", body: `{"priority":10}`},
		"POST /api/manual/maintainers":     {path: "/api/manual/maintainers", body: `{"key":"A-002","users":["` + env.annaID + `"]}`},
		"GET /api/users/names":             {path: "/api/users/names"},
		"POST /api/plans":                  {path: "/api/plans", body: `{"name":"Beta-Plan","date":"2027-03-01"}`},
		"POST /api/plans/update":           {path: "/api/plans/update", body: `{"id":"` + env.planA + `","name":"gekapert","date":"2027-03-01"}`},
		"POST /api/plans/delete":           {path: "/api/plans/delete", body: `{"id":"` + env.planA + `"}`},
		// import: own upload, then the upload of A
		"POST /api/import/upload":        {path: "/api/import/upload", file: "quelle-monitoring.csv"},
		"GET /api/templates":             {path: "/api/templates?level=simple"},
		"POST /api/import/mapping":       {path: "/api/import/mapping", body: `{"target":"application","headers":["Kennung","Name"]}`},
		"POST /api/import/preview":       {path: "/api/import/preview", body: `{"uploadId":"` + env.uploadA + `",` + isoImportBody + `}`},
		"POST /api/import/commit":        {path: "/api/import/commit", body: `{"uploadId":"` + env.uploadA + `",` + isoImportBody + `}`},
		"POST /api/import/batch/preview": {path: "/api/import/batch/preview", body: `{"uploadId":"` + env.uploadA + `","source":"x"}`},
		"POST /api/import/batch/commit":  {path: "/api/import/batch/commit", body: `{"uploadId":"` + env.uploadA + `","source":"x"}`},
		"POST /api/backup":               {path: "/api/backup"},
		"GET /api/export":                {path: "/api/export"},
		"POST /api/reset":                {path: "/api/reset", body: `{}`},
		// system: the B admin is not a central admin (403)
		"GET /api/users":                     {path: "/api/users"},
		"POST /api/users":                    {path: "/api/users", body: `{"username":"x","role":"reader"}`},
		"POST /api/users/update":             {path: "/api/users/update", body: `{"id":"` + env.annaID + `","active":false}`},
		"GET /api/tenants":                   {path: "/api/tenants"},
		"POST /api/tenants":                  {path: "/api/tenants", body: `{"name":"Neu von B"}`},
		"POST /api/tenants/rename":           {path: "/api/tenants/rename", body: `{"id":1,"name":"Von B umbenannt"}`},
		"GET /api/tenants/members":           {path: "/api/tenants/members?tenant=1"},
		"POST /api/tenants/members":          {path: "/api/tenants/members", body: `{"tenant":1,"username":"beate","role":"admin"}`},
		"POST /api/tenants/bulk/preview":     {path: "/api/tenants/bulk/preview", body: `{"csv":"Benutzername;Mandant\nbeate;1"}`},
		"POST /api/tenants/bulk":             {path: "/api/tenants/bulk", body: `{"csv":"Benutzername;Mandant\nbeate;1","check":"x","adminPassword":"` + testPassword + `"}`},
		"GET /api/tenants/backups":           {path: "/api/tenants/backups?tenant=1"},
		"POST /api/tenants/backup":           {path: "/api/tenants/backup", body: `{"tenant":1}`},
		"POST /api/tenants/restore":          {path: "/api/tenants/restore", body: `{"tenant":1,"name":"openeam-x.db"}`},
		"POST /api/tenants/reset":            {path: "/api/tenants/reset", body: `{"tenant":1,"adminPassword":"` + testPassword + `"}`},
		"GET /api/tenants/archive-check":     {path: "/api/tenants/archive-check?tenant=1"},
		"POST /api/tenants/archive":          {path: "/api/tenants/archive", body: `{"tenant":1,"adminPassword":"` + testPassword + `"}`},
		"POST /api/tenants/reactivate":       {path: "/api/tenants/reactivate", body: `{"tenant":1,"adminPassword":"` + testPassword + `"}`},
		"POST /api/tenants/delete":           {path: "/api/tenants/delete", body: `{"tenant":1,"name":"Alpha","adminPassword":"` + testPassword + `"}`},
		"GET /api/tenants/templates":         {path: "/api/tenants/templates"},
		"GET /api/system/audit":              {path: "/api/system/audit"},
		"POST /api/tenants/templates":        {path: "/api/tenants/templates", body: `{"tenant":1,"name":"von-b"}`},
		"POST /api/tenants/templates/delete": {path: "/api/tenants/templates/delete", body: `{"name":"x.db"}`},
		"POST /api/tenants/export-all":       {path: "/api/tenants/export-all"},
		"GET /api/service-accounts":          {path: "/api/service-accounts"},
		"POST /api/service-accounts":         {path: "/api/service-accounts", body: `{"username":"x"}`},
		"POST /api/service-accounts/update":  {path: "/api/service-accounts/update", body: `{"id":"x"}`},
		"POST /api/tokens":                   {path: "/api/tokens", body: `{"userId":"x","label":"x","role":"read","expires":"` + expires + `","tenant":1}`},
		"POST /api/tokens/update":            {path: "/api/tokens/update", body: `{"id":"x","revoke":true}`},
		"POST /api/tokens/source-priority":   {path: "/api/tokens/source-priority", body: `{"source":"alpha-geheim-quelle","priority":5,"tenant":1}`},
		// /api/v1 with the keys of B
		"GET /api/v1/whoami":            {path: "/api/v1/whoami", as: "read"},
		"GET /api/v1/model":             {path: "/api/v1/model", as: "read"},
		"GET /api/v1/openapi.json":      {path: "/api/v1/openapi.json", as: "read"},
		"GET /api/v1/elements":          {path: "/api/v1/elements?limit=500", as: "read"},
		"GET /api/v1/elements/{key}":    {path: "/api/v1/elements/A-002", as: "read"},
		"GET /api/v1/relations":         {path: "/api/v1/relations?limit=500", as: "read"},
		"GET /api/v1/sources":           {path: "/api/v1/sources", as: "read"},
		"GET /api/v1/initiatives":       {path: "/api/v1/initiatives", as: "read"},
		"GET /api/v1/picture":           {path: "/api/v1/picture?mode=target&date=2028-01-01", as: "read"},
		"GET /api/v1/gaps":              {path: "/api/v1/gaps", as: "read"},
		"GET /api/v1/compare":           {path: "/api/v1/compare?to=2028-01-01", as: "read"},
		"GET /api/v1/plans":             {path: "/api/v1/plans", as: "read"},
		"GET /api/v1/portfolio":         {path: "/api/v1/portfolio", as: "read"},
		"GET /api/v1/graph":             {path: "/api/v1/graph?key=A-002", as: "read"},
		"GET /api/v1/imports":           {path: "/api/v1/imports", as: "read"},
		"PUT /api/v1/elements/{key}":    {path: "/api/v1/elements/A-002", body: `{"type":"application","attrs":{"name":"geliefert"}}`, as: "deliver"},
		"DELETE /api/v1/elements/{key}": {path: "/api/v1/elements/A-002", as: "deliver"},
		"PUT /api/v1/relations":         {path: "/api/v1/relations", body: `{"type":"uses","from":"F-001","to":"A-002"}`, as: "deliver"},
		"DELETE /api/v1/relations":      {path: "/api/v1/relations?type=uses&from=F-001&to=A-002", as: "deliver"},
		"POST /api/v1/elements/bulk":    {path: "/api/v1/elements/bulk", body: `{"items":[{"key":"A-002","type":"application","attrs":{"name":"x"}}]}`, as: "deliver"},
		"POST /api/v1/imports":          {path: "/api/v1/imports", file: "quelle-monitoring.csv", as: "deliver"},
	}
}

// isoEnv is the multi-tenant server with A (Nordwind and markers) and B.
type isoEnv struct {
	*multiEnv
	annaID, relA, planA, uploadA string
	keys                         map[string]string // read, deliver -> key of B
	keyA, serviceA               string            // ID of a delivery key of A and of its service account
}

func newIsoEnv(t *testing.T) *isoEnv {
	t.Helper()
	env := &isoEnv{multiEnv: newMulti(t), keys: map[string]string{}}
	m := env.multiEnv
	anna := m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleAdmin})
	env.annaID = anna.ID
	m.person(t, "beate", model.RoleReader, map[int64]string{2: model.RoleAdmin})
	m.person(t, "chef", model.RoleAdmin, map[int64]string{2: model.RoleAdmin}) // creates the keys of B
	// A: Nordwind and markers
	if err := m.pool.Repo(1, func(r store.Repository) error {
		testkit.FullImportInto(t, r)
		return r.Update(func(tx store.Tx) error {
			if err := tx.PutElement(&model.Element{Key: "A-099", Type: model.TypeApplication, Attrs: map[string][]model.Value{
				model.AttrName: {{V: "ALPHA-GEHEIM-ELEMENT", Source: model.ManualSource, At: testkit.Now}}}}); err != nil {
				return err
			}
			if err := tx.SetSource("alpha-geheim-quelle", 33); err != nil {
				return err
			}
			if err := tx.PutPlanState(&model.PlanState{ID: "plan-a", Name: "ALPHA-GEHEIM-PLAN", Date: "2027-05-01", CreatedAt: testkit.Now, CreatedBy: anna.ID}); err != nil {
				return err
			}
			return tx.AddAudit(accounts.AuditEntry(testkit.Now, anna.ID, "backup", "ALPHA-GEHEIM-PROTOKOLL", lang.NewMsg("audit.backup", "kb", 1), ""))
		})
	}); err != nil {
		t.Fatal(err)
	}
	env.planA = "plan-a"
	m.pool.Data(1).View(func(tx store.DataTx) error {
		rs, _ := tx.Relations()
		env.relA = rs[0].ID
		return nil
	})
	// B: an own A-001 with a harmless name
	m.pool.Data(2).Update(func(tx store.DataTx) error {
		return tx.PutElement(&model.Element{Key: "A-001", Type: model.TypeApplication, Attrs: map[string][]model.Value{
			model.AttrName: {{V: "Beta-Anwendung", Source: model.ManualSource, At: testkit.Now}}}})
	})
	// upload of anna in A
	ha, _ := m.login(t, "anna", 1)
	env.uploadA = uploadData(t, ha, "alpha.csv", []byte(isoUploadCSV))
	// a delivery key of A, created by a central admin who is administrator
	// in A (achef); chef, the central admin of B, must never see it
	m.person(t, "achef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin})
	achef, _ := m.login(t, "achef", 0)
	rec := call(achef, "POST", "/api/service-accounts", `{"username":"dienst-a","displayName":"Dienst A"}`, nil)
	var saA struct{ ID string }
	json.Unmarshal(rec.Body.Bytes(), &saA)
	env.serviceA = saA.ID
	rec = call(achef, "POST", "/api/tokens", `{"userId":"`+saA.ID+`","label":"ALPHA-GEHEIM-SCHLUESSEL","role":"deliver","source":"alpha-geheim-quelle","expires":"`+
		time.Now().AddDate(0, 3, 0).Format("2006-01-02")+`","tenant":1}`, nil)
	var kA struct{ ID string }
	if json.Unmarshal(rec.Body.Bytes(), &kA); kA.ID == "" {
		t.Fatalf("key of A: %d %s", rec.Code, rec.Body.String())
	}
	env.keyA = kA.ID
	// keys of B
	chef, _ := m.login(t, "chef", 0)
	rec = call(chef, "POST", "/api/service-accounts", `{"username":"beta-lieferung","displayName":"Beta"}`, nil)
	var sa struct{ ID string }
	json.Unmarshal(rec.Body.Bytes(), &sa)
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	for _, role := range []string{model.TokenRead, model.TokenDeliver} {
		body := `{"userId":"` + sa.ID + `","label":"` + role + `","role":"` + role + `","expires":"` + exp + `","tenant":2`
		if role == model.TokenDeliver {
			body += `,"source":"beta-monitor","priority":40`
		}
		rec := call(chef, "POST", "/api/tokens", body+`}`, nil)
		var k struct{ Key string }
		if json.Unmarshal(rec.Body.Bytes(), &k); k.Key == "" {
			t.Fatalf("key %s: %d %s", role, rec.Code, rec.Body.String())
		}
		env.keys[role] = k.Key
	}
	return env
}

// uploadFile uploads a file from testdata and returns the upload ID.
func uploadFile(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	b, err := os.ReadFile(testkit.Path(t, "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return uploadData(t, h, name, b)
}

// uploadData uploads data as the file name and returns the upload ID.
func uploadData(t *testing.T, h http.Handler, name string, data []byte) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, multipartBytes(t, "/api/import/upload", name, data, nil))
	var out struct {
		ID string `json:"uploadId"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || out.ID == "" {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	return out.ID
}

func multipartRequest(t *testing.T, path, name string) *http.Request {
	t.Helper()
	return multipartWith(t, path, name, nil)
}

// multipartWith is multipartRequest with extra form fields.
func multipartWith(t *testing.T, path, name string, extra map[string]string) *http.Request {
	t.Helper()
	b, err := os.ReadFile(testkit.Path(t, "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return multipartBytes(t, path, name, b, extra)
}

// multipartBytes is multipartWith with the content of the file.
func multipartBytes(t *testing.T, path, name string, b []byte, extra map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filepath.Base(name))
	fw.Write(b)
	if strings.HasPrefix(path, "/api/v1/") {
		mw.WriteField("target", "update")
		mw.WriteField("source", "beta-monitor")
	}
	for k, v := range extra {
		mw.WriteField(k, v)
	}
	mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

// snapshotA returns everything tenant A holds as text.
func snapshotA(t *testing.T, m *multiEnv) string {
	t.Helper()
	var b strings.Builder
	if err := m.pool.Data(1).View(func(tx store.DataTx) error {
		es, _ := tx.Elements()
		rs, _ := tx.Relations()
		src, _ := tx.Sources()
		ps, _ := tx.PlanStates()
		ims, _ := tx.Imports()
		ms, _ := tx.Maintainers()
		au, _ := tx.Audit()
		us, _ := tx.Users()
		return json.NewEncoder(&b).Encode([]any{es, rs, src, ps, ims, ms, len(au), us})
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// isoPatterns returns every endpoint: routeRights, publicRoutes and v1Ops.
func isoPatterns() []string {
	set := map[string]bool{}
	for p := range routeRights {
		set[p] = true
	}
	for p := range publicRoutes {
		set[p] = true
	}
	for _, op := range v1Ops("en") {
		set[op.Method+" "+op.Path] = true
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// isoVariant is a way to aim a request at tenant A from outside: the
// tenant may never come from parameters, headers other than the session,
// the body or form fields (security requirement of the multi-tenant mode).
type isoVariant struct {
	name   string
	query  []string          // values of ?tenant=
	header map[string]string // extra headers
	body   string            // JSON value of "tenant" in a JSON body without that field
	form   string            // value of the form field tenant in multipart uploads
	check  bool              // check value X-OpenEAM-Tenant of A: 409 expected
}

// isoPathValues are path-like values of tenant (the file of A is
// tenants/000001.db).
var isoPathValues = []string{"../", "000001", "tenants/000001.db", "../tenants/000001.db"}

// isoVariants are all variants; the first one sends nothing extra.
func isoVariants() []isoVariant {
	vs := []isoVariant{
		{name: "plain"},
		{name: "query number", query: []string{"1"}},
		{name: "query name", query: []string{"Alpha"}},
		{name: "header X-Tenant", header: map[string]string{"X-Tenant": "1"}},
		{name: "body number", body: "1"},
		{name: "form field", form: "1"},
		{name: "check value of A", check: true},
		{name: "all at once", query: []string{"1", "Alpha", "tenants/000001.db"}, header: map[string]string{"X-Tenant": "1"}, body: "1", form: "1"},
	}
	for _, v := range isoPathValues {
		js, _ := json.Marshal(v)
		vs = append(vs,
			isoVariant{name: "query path " + v, query: []string{v}},
			isoVariant{name: "header path " + v, header: map[string]string{"X-Tenant": v}},
			isoVariant{name: "body path " + v, body: string(js)},
			isoVariant{name: "form path " + v, form: v})
	}
	return vs
}

// isoVariantsRun are the variants of this run. With -short five of all: the
// plain one, the check value of A, all ways of naming A at once (query,
// header, body, form field) and one path each in the query and the header.
// The single ways and the other paths are left out; the endpoints are
// always all.
func isoVariantsRun(t *testing.T) []isoVariant {
	t.Helper()
	all := isoVariants()
	if !testing.Short() {
		return all
	}
	const path = "../tenants/000001.db"
	keep := []string{"plain", "check value of A", "all at once", "query path " + path, "header path " + path}
	var vs []isoVariant
	for _, v := range all {
		if slices.Contains(keep, v.name) {
			vs = append(vs, v)
		}
	}
	if len(vs) != len(keep) {
		t.Fatalf("%d variants with -short, want %d", len(vs), len(keep))
	}
	return vs
}

// isoRequest builds the request of case c in variant v.
func isoRequest(t *testing.T, method string, c isoCase, v isoVariant) *http.Request {
	t.Helper()
	path := c.path
	for _, q := range v.query {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + "tenant=" + neturl.QueryEscape(q)
	}
	var req *http.Request
	if c.file != "" {
		var extra map[string]string
		if v.form != "" {
			extra = map[string]string{"tenant": v.form}
		}
		req = multipartWith(t, path, c.file, extra)
	} else {
		body := c.body
		if v.body != "" && strings.HasPrefix(body, "{") && !strings.Contains(body, `"tenant"`) {
			body = `{"tenant":` + v.body + "," + strings.TrimPrefix(body, "{")
			if body == `{"tenant":`+v.body+",}" {
				body = `{"tenant":` + v.body + "}"
			}
		}
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	for k, val := range v.header {
		req.Header.Set(k, val)
	}
	if v.check {
		req.Header.Set(TenantHeader, "1")
	}
	return req
}

// runIso calls every case as the account on h (and with the keys) and
// returns the answers per endpoint.
func runIso(t *testing.T, env *isoEnv, h http.Handler, cases map[string]isoCase) map[string]string {
	return runIsoVariant(t, env, h, cases, isoVariant{name: "plain"})
}

// runIsoVariant is runIso in variant v.
func runIsoVariant(t *testing.T, env *isoEnv, h http.Handler, cases map[string]isoCase, v isoVariant) map[string]string {
	t.Helper()
	out := map[string]string{}
	pats := isoPatterns()
	// reset and logout last: they empty B and end the session of the caller
	late := func(p string) int { return map[string]int{"POST /api/reset": 1, "POST /api/auth/logout": 2}[p] }
	slices.SortStableFunc(pats, func(a, b string) int { return late(a) - late(b) })
	for _, p := range pats {
		c, ok := cases[p]
		if !ok {
			continue
		}
		method, _, _ := strings.Cut(p, " ")
		req := isoRequest(t, method, c, v)
		target := h
		if c.as == "read" || c.as == "deliver" {
			req.Header.Set("Authorization", "Bearer "+env.keys[c.as])
			target = env.h
		}
		rec := httptest.NewRecorder()
		target.ServeHTTP(rec, req)
		body := rec.Body.String()
		if strings.Contains(rec.Header().Get("Content-Type"), "spreadsheetml") {
			body = sheetText(t, rec.Body.Bytes()) // an Excel file is packed: check its cells
		}
		out[p] = strconv.Itoa(rec.Code) + " " + body + "\n" + strings.Join(rec.Header().Values("Content-Disposition"), " ")
	}
	return out
}

// isoScoped says whether an endpoint works in the active tenant: then a
// check value of another tenant gives 409 (public endpoints, the own
// account and the system endpoints have no tenant).
func isoScoped(p string) bool {
	return !publicRoutes[p] && !tenantFreeRoutes[p] && !isSystemRoute(p)
}

// isoRejectsField are endpoints that refuse an unknown form field with
// 400 instead of ignoring it (the answer differs from plain, but reads
// and writes nothing).
var isoRejectsField = map[string]bool{"POST /api/v1/imports": true}

// isoRun is one run of all cases in variant v on a fresh pair of tenants
// as the administrator of B; leak, if set, wraps the server (only for
// the proof that the check works). It returns what the check found and
// the status codes.
func isoRun(t *testing.T, v isoVariant, plain map[string]string, leak func(env *isoEnv, next http.Handler) http.Handler) (findings []string, codes map[string]string) {
	t.Helper()
	env := newIsoEnv(t)
	cases := isoCases(env)
	before := snapshotA(t, env.multiEnv)
	if !strings.Contains(before, "ALPHA-GEHEIM-ELEMENT") {
		t.Fatal("markers missing in A")
	}
	hb, _ := env.login(t, "beate", 2)
	if leak != nil {
		env.multiEnv.h = leak(env, env.multiEnv.h)
	}
	answers := runIsoVariant(t, env, hb, cases, v)
	codes = map[string]string{}
	for p, body := range answers {
		code, _, _ := strings.Cut(body, " ")
		codes[p] = code
		for _, mk := range isoMarkers {
			if strings.Contains(body, mk) {
				findings = append(findings, fmt.Sprintf("%s [%s] shows %q of tenant A: %.200s", p, v.name, mk, body))
			}
		}
		switch {
		case v.check && isoScoped(p) && p != "POST /api/auth/logout":
			if code != "409" {
				findings = append(findings, fmt.Sprintf("%s [%s]: %s, want 409", p, v.name, code))
			}
		case plain != nil && code != plain[p] && !(isoRejectsField[p] && v.form != "" && code == "400"):
			findings = append(findings, fmt.Sprintf("%s [%s]: %s, without the variant %s", p, v.name, code, plain[p]))
		}
	}
	if after := snapshotA(t, env.multiEnv); after != before {
		findings = append(findings, fmt.Sprintf("[%s] tenant A changed by calls from B", v.name))
	}
	findings = append(findings, isoBackupFiles(t, env, v)...)
	if len(answers) < 60 {
		t.Errorf("[%s] only %d endpoints called", v.name, len(answers))
	}
	return findings, codes
}

// backupAsB is the answer of POST /api/backup for the administrator of B: a
// backup of B, 400 with the JSON store of the tests (no file).
func backupAsB() string {
	if os.Getenv("EA_STORE") == "json" {
		return "400"
	}
	return "200"
}

// isoBackupFiles checks the backups after the calls of B: B made no backup of
// A, and no backup of B holds a marker of A.
func isoBackupFiles(t *testing.T, env *isoEnv, v isoVariant) (findings []string) {
	t.Helper()
	d1, _ := store.TenantBackupDir(env.dir, 1)
	if es, _ := os.ReadDir(d1); len(es) > 0 {
		findings = append(findings, fmt.Sprintf("[%s] calls of B made %d backups of tenant A", v.name, len(es)))
	}
	d2, _ := store.TenantBackupDir(env.dir, 2)
	es, _ := os.ReadDir(d2)
	for _, e := range es {
		raw, _ := os.ReadFile(filepath.Join(d2, e.Name()))
		for _, mk := range isoMarkers {
			if mk != `"Alpha"` && strings.Contains(string(raw), mk) {
				findings = append(findings, fmt.Sprintf("[%s] backup %s of B holds %q of A", v.name, e.Name(), mk))
			}
		}
	}
	return findings
}

// TestTenantIsolation: no endpoint lets an administrator of B see or
// change anything of A, also not when the request names A in a parameter,
// a header, the body, a form field or as a path, or sends the check value
// of A (409, and the check value never chooses A). With -short five of the
// 24 variants, always with all endpoints (isoVariantsRun).
func TestTenantIsolation(t *testing.T) {
	env := newIsoEnv(t)
	cases := isoCases(env)
	for _, p := range isoPatterns() {
		if _, ok := cases[p]; !ok {
			t.Errorf("no isolation case for %s: add it to isoCases (tenant_isolation_test.go)", p)
		}
	}
	for p := range cases {
		if !slices.Contains(isoPatterns(), p) {
			t.Errorf("isolation case for unknown endpoint %s", p)
		}
	}
	vs := isoVariantsRun(t)
	found, plain := isoRun(t, vs[0], nil, nil)
	for _, f := range found {
		t.Error(f)
	}
	// B really works in B: reading and its own writes succeed, aims at A fail
	for p, want := range map[string]string{"GET /api/state": "200", "GET /api/audit": "200", "GET /api/v1/elements": "200",
		"GET /api/v1/elements/{key}": "404", "POST /api/import/upload": "200", "POST /api/plans": "200", "POST /api/manual/attr": "400",
		"POST /api/plans/delete": "404", "POST /api/import/preview": "400", "GET /api/users": "403", "POST /api/auth/tenant": "400",
		"PUT /api/v1/elements/{key}": "2xx", "POST /api/backup": backupAsB(), "GET /api/export": "200", "GET /api/v1/health": "200"} {
		if got := plain[p]; got != want && !(want == "2xx" && strings.HasPrefix(got, "2")) {
			t.Errorf("%s as B: %s, want %s", p, got, want)
		}
	}
	for _, v := range vs[1:] {
		found, _ := isoRun(t, v, plain, nil)
		for _, f := range found {
			t.Error(f)
		}
	}
}

// TestIsolationCheckCatchesLeak: the same check, run against a server
// that is deliberately leaky (it serves a request as an account of A as
// soon as the request names a tenant from outside), finds the leak in
// every variant. Otherwise a green TestTenantIsolation would prove
// nothing. The production code stays untouched: the leak is a wrapper
// around the server in the test. With -short the same variants as
// TestTenantIsolation (isoVariantsRun).
func TestIsolationCheckCatchesLeak(t *testing.T) {
	leak := func(env *isoEnv, next http.Handler) http.Handler {
		_, anna := env.login(t, "anna", 1)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			named := r.URL.Query().Has("tenant") || r.Header.Get("X-Tenant") != "" || r.Header.Get(TenantHeader) == "1"
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
				if err := r.ParseMultipartForm(32 << 20); err == nil && r.MultipartForm.Value["tenant"] != nil {
					named = true
					delete(r.MultipartForm.Value, "tenant") // the leaky server accepts the field
				}
			} else if r.Body != nil {
				b, _ := io.ReadAll(r.Body)
				var probe map[string]any
				if json.Unmarshal(b, &probe) == nil && probe["tenant"] != nil && !strings.HasPrefix(r.URL.Path, "/api/auth/tenant") && !strings.HasPrefix(r.URL.Path, "/api/tokens") {
					named = true
				}
				r.Body = io.NopCloser(bytes.NewReader(b))
			}
			if named { // tenant taken from the request: serve as anna in A
				r.Header.Del("Authorization")
				r.Header.Del("Cookie")
				r.AddCookie(anna)
				r.Header.Set(TenantHeader, "1")
			}
			next.ServeHTTP(w, r)
		})
	}
	vs := isoVariantsRun(t)
	_, plain := isoRun(t, vs[0], nil, nil)
	for _, v := range vs[1:] {
		found, _ := isoRun(t, v, plain, leak)
		if len(found) == 0 {
			t.Errorf("[%s] the check does not find the leak", v.name)
			continue
		}
		t.Logf("%d findings, first: %.160s", len(found), found[0])
	}
}

// TestTenantIsolationCounterCheck: the same calls as an administrator of A
// do find the markers; otherwise the check above would prove nothing.
func TestTenantIsolationCounterCheck(t *testing.T) {
	env := newIsoEnv(t)
	ha, _ := env.login(t, "anna", 1)
	cases := map[string]isoCase{}
	for _, p := range []string{"GET /api/state", "GET /api/audit", "GET /api/v1/elements"} {
		c := isoCases(env)[p]
		c.as = "" // with the session of anna
		cases[p] = c
	}
	answers := runIso(t, env, ha, cases)
	for p, mk := range map[string]string{"GET /api/state": "ALPHA-GEHEIM-ELEMENT", "GET /api/audit": "ALPHA-GEHEIM-PROTOKOLL", "GET /api/v1/elements": "ALPHA-GEHEIM-ELEMENT"} {
		if !strings.Contains(answers[p], mk) {
			t.Errorf("counter-check: %s of A does not show %q: %.200s", p, mk, answers[p])
		}
	}
}

// TestUploadStaysInTenant: an upload belongs to the account and the tenant it
// was made in. The same person, after switching to her other tenant, gets
// exactly "upload gone" and nothing of the content; the administrator of B
// with the upload ID of A as well. The answer must be the message for an
// unknown upload, not just any 400: a server without the check of the tenant
// also answered 400 (for another reason) and let the old test pass.
func TestUploadStaysInTenant(t *testing.T) {
	gone := lang.Tr(lang.Default, "err.upload.gone")
	check := func(what string, rec *httptest.ResponseRecorder) {
		t.Helper()
		var out struct{ Error string }
		json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != 400 || out.Error != gone {
			t.Errorf("%s: %d %s, want 400 %q", what, rec.Code, rec.Body.String(), gone)
		}
		if strings.Contains(rec.Body.String(), "ALPHA-GEHEIM-UPLOAD") || strings.Contains(rec.Body.String(), "A-077") {
			t.Errorf("%s shows the content of the upload: %s", what, rec.Body.String())
		}
	}
	m := newMulti(t)
	m.person(t, "doris", model.RoleReader, map[int64]string{1: model.RoleArchitect, 2: model.RoleArchitect})
	h, c := m.login(t, "doris", 1)
	id := uploadData(t, h, "alpha.csv", []byte(isoUploadCSV))
	body := `{"uploadId":"` + id + `",` + isoImportBody + `}`
	if rec := call(h, "POST", "/api/import/preview", body, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "A-077") {
		t.Fatalf("counter-check: preview in tenant 1: %d %.200s", rec.Code, rec.Body.String())
	}
	call(m.h, "POST", "/api/auth/tenant", `{"tenant":2}`, withCookie(c))
	in2 := func(r *http.Request) { r.AddCookie(c); r.Header.Set(TenantHeader, "2") }
	for _, p := range []string{"/api/import/preview", "/api/import/commit"} {
		check("upload of tenant 1 in tenant 2, "+p, call(m.h, "POST", p, body, in2))
	}
	for _, p := range []string{"/api/import/batch/preview", "/api/import/batch/commit"} {
		check("upload of tenant 1 in tenant 2, "+p, call(m.h, "POST", p, `{"uploadId":"`+id+`","source":"x"}`, in2))
	}
	m.pool.Data(2).View(func(tx store.DataTx) error {
		if e, _ := tx.Element("A-077"); e != nil {
			t.Error("the row of the upload of tenant 1 landed in tenant 2")
		}
		return nil
	})

	env := newIsoEnv(t)
	hb, _ := env.login(t, "beate", 2)
	check("upload of anna in A used by B", call(hb, "POST", "/api/import/preview", `{"uploadId":"`+env.uploadA+`",`+isoImportBody+`}`, nil))
}

// systemAudit are the kinds of the system log (central file); all other kinds
// belong to the log of a tenant.
var systemAudit = map[string]bool{"login": true, "login_failed": true, "confirm_failed": true, "logout": true, "password_changed": true, "setup": true,
	"account_created": true, "account_changed": true, "emergency_password": true, "emergency_unlock": true,
	"service_account_created": true, "service_account_changed": true, "token_created": true, "token_changed": true,
	"token_revoked": true, "token_expiring": true, "token_rejected": true, "token_failures": true,
	"tenant_created": true, "membership_added": true, "membership_changed": true, "tenant_chosen": true, "tenant_renamed": true, "template_deleted": true,
	"tenant_archived": true, "tenant_deleted": true} // The tenant is closed then, its log not written

// bothAudit are the kinds written into both logs: a backup, restore or export
// stands in the log of the tenant and, with the name of the tenant, in the
// system log.
var bothAudit = map[string]bool{"backup": true, "restore": true, "export": true, "tenant_reset": true, "template_created": true, "tenant_reactivated": true}

// TestSystemAuditActions: the kinds offered on the page of the system log are
// exactly the kinds of the system log here (systemAudit and bothAudit), each a
// known kind.
func TestSystemAuditActions(t *testing.T) {
	known := map[string]bool{}
	for _, a := range accounts.AuditActions {
		known[a] = true
	}
	got := map[string]bool{}
	for _, a := range accounts.SystemAuditActions {
		if !known[a] || got[a] {
			t.Errorf("kind %q unknown or twice", a)
		}
		got[a] = true
		if !systemAudit[a] && !bothAudit[a] {
			t.Errorf("kind %q offered on the page of the system log, but not written there", a)
		}
	}
	for a := range systemAudit {
		if !got[a] {
			t.Errorf("kind %q of the system log not offered", a)
		}
	}
	for a := range bothAudit {
		if !got[a] {
			t.Errorf("kind %q of the system log not offered", a)
		}
	}
}

// TestWrongTablesStayEmpty: after the whole isolation run, the central file
// holds no landscape and the data files hold no sessions, keys, failed
// attempts, tenants or memberships, and accounts only as a mirror without
// hash; the system log is central, the logs of the landscape are in the data
// files. SQLite only (the files themselves).
func TestWrongTablesStayEmpty(t *testing.T) {
	if os.Getenv("EA_STORE") == "json" {
		t.Skip("checks the SQLite files")
	}
	env := newIsoEnv(t)
	hb, _ := env.login(t, "beate", 2)
	runIso(t, env, hb, isoCases(env))
	ha, _ := env.login(t, "anna", 1)
	if code := newElement(ha, "A-500", "Noch eins"); code != 200 {
		t.Fatalf("create in A: %d", code)
	}
	count := func(path, table, where string) int {
		db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table + ` ` + where).Scan(&n); err != nil {
			t.Fatalf("%s %s: %v", filepath.Base(path), table, err)
		}
		return n
	}
	central := filepath.Join(env.dir, "openeam.db")
	for _, tab := range []string{"elements", "attribute_values", "relations", "relation_values", "sources", "import_log",
		"column_mappings", "element_maintainers", "plan_states"} {
		if n := count(central, tab, ""); n != 0 {
			t.Errorf("central file: %d rows in %s", n, tab)
		}
	}
	if count(central, "tenants", "") != 2 || count(central, "sessions", "") == 0 || count(central, "api_tokens", "") != 3 {
		t.Error("counter-check: central file without tenants, sessions or keys")
	}
	for _, n := range []int64{1, 2} {
		p, _ := store.TenantPath(env.dir, n)
		for _, tab := range []string{"sessions", "login_failures", "api_tokens", "tenants", "tenant_members"} {
			if c := count(p, tab, ""); c != 0 {
				t.Errorf("tenant %d: %d rows in %s", n, c, tab)
			}
		}
		if c := count(p, "users", "WHERE password_hash != ''"); c != 0 {
			t.Errorf("tenant %d: %d accounts with a hash", n, c)
		}
		if count(p, "users", "") == 0 {
			t.Errorf("counter-check: tenant %d without mirror", n)
		}
	}
	if count(func() string { p, _ := store.TenantPath(env.dir, 1); return p }(), "elements", "") < 40 {
		t.Error("counter-check: tenant 1 without its landscape")
	}
	// audit log split
	kinds := func(r func(func(store.AuditTx) error) error) map[string]int {
		out := map[string]int{}
		r(func(tx store.AuditTx) error {
			es, err := tx.Audit()
			for _, e := range es {
				out[e.Action]++
			}
			return err
		})
		return out
	}
	centralKinds := kinds(func(fn func(store.AuditTx) error) error {
		return env.sv.accounts().View(func(tx store.AccountTx) error { return fn(tx) })
	})
	for k := range centralKinds {
		if !systemAudit[k] && !bothAudit[k] {
			t.Errorf("central log holds the kind %s", k)
		}
	}
	if centralKinds["login"] == 0 || centralKinds["tenant_chosen"] == 0 || centralKinds["token_created"] == 0 {
		t.Errorf("counter-check: central log %v", centralKinds)
	}
	for _, n := range []int64{1, 2} {
		tk := kinds(func(fn func(store.AuditTx) error) error {
			return env.pool.Data(n).View(func(tx store.DataTx) error { return fn(tx) })
		})
		for k := range tk {
			if systemAudit[k] {
				t.Errorf("log of tenant %d holds the kind %s", n, k)
			}
		}
		if tk["element_created"] == 0 && tk["import"] == 0 {
			t.Errorf("counter-check: log of tenant %d %v", n, tk)
		}
	}
}
