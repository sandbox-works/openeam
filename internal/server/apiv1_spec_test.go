package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Schema checker for the subset of JSON Schema in use: $ref, allOf,
// anyOf, type (also as a list), enum, properties, required,
// additionalProperties, items, propertyNames.
// ---------------------------------------------------------------------------

type specChecker struct {
	doc   map[string]any // OpenAPI read as JSON
	comps map[string]any
	mux   *http.ServeMux // finds the endpoint for a request
}

var (
	checkerOnce sync.Once
	checker     *specChecker
)

func loadChecker(t *testing.T) *specChecker {
	t.Helper()
	checkerOnce.Do(func() {
		b, err := json.Marshal(openAPISpec(lang.Default))
		if err != nil {
			panic(err)
		}
		c := &specChecker{mux: http.NewServeMux()}
		if err := json.Unmarshal(b, &c.doc); err != nil {
			panic(err)
		}
		c.comps = c.doc["components"].(map[string]any)["schemas"].(map[string]any)
		for _, op := range v1Ops(lang.Default) {
			c.mux.HandleFunc(op.Method+" "+op.Path, func(http.ResponseWriter, *http.Request) {})
		}
		checker = c
	})
	return checker
}

func jsonType(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if x == math.Trunc(x) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "?"
}

// validate checks v against schema and returns the deviations with their path.
func (c *specChecker) validate(schema map[string]any, v any, path string) []string {
	if ref, ok := schema["$ref"].(string); ok {
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		s, ok := c.comps[name].(map[string]any)
		if !ok {
			return []string{path + ": unbekanntes Schema " + name}
		}
		return c.validate(s, v, path)
	}
	var errs []string
	if all, ok := schema["allOf"].([]any); ok {
		for _, s := range all {
			errs = append(errs, c.validate(s.(map[string]any), v, path)...)
		}
	}
	if anyOf, ok := schema["anyOf"].([]any); ok {
		match := false
		for _, s := range anyOf {
			if len(c.validate(s.(map[string]any), v, path)) == 0 {
				match = true
			}
		}
		if !match {
			errs = append(errs, fmt.Sprintf("%s: passt zu keiner Variante (%s)", path, jsonType(v)))
		}
	}
	if typ, ok := schema["type"]; ok {
		var types []string
		switch x := typ.(type) {
		case string:
			types = []string{x}
		case []any:
			for _, t := range x {
				types = append(types, t.(string))
			}
		}
		got := jsonType(v)
		if !slices.Contains(types, got) && !(got == "integer" && slices.Contains(types, "number")) {
			return append(errs, fmt.Sprintf("%s: %s statt %s", path, got, strings.Join(types, "/")))
		}
	}
	if enum, ok := schema["enum"].([]any); ok && !slices.Contains(enum, v) {
		errs = append(errs, fmt.Sprintf("%s: Wert %v nicht in der Aufzählung", path, v))
	}
	switch x := v.(type) {
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				if _, ok := x[r.(string)]; !ok {
					errs = append(errs, fmt.Sprintf("%s: Pflichtfeld %s fehlt", path, r))
				}
			}
		}
		if pn, ok := schema["propertyNames"].(map[string]any); ok {
			for k := range x {
				errs = append(errs, c.validate(pn, k, path+"{"+k+"}")...)
			}
		}
		for k, cv := range x {
			if ps, ok := props[k].(map[string]any); ok {
				errs = append(errs, c.validate(ps, cv, path+"."+k)...)
				continue
			}
			switch ap := schema["additionalProperties"].(type) {
			case map[string]any:
				errs = append(errs, c.validate(ap, cv, path+"."+k)...)
			case bool:
				if !ap {
					errs = append(errs, path+": Feld "+k+" nicht beschrieben")
				}
			default:
				if props != nil { // struct: every field must be described
					errs = append(errs, path+": Feld "+k+" nicht beschrieben")
				}
			}
		}
	case []any:
		if items, ok := schema["items"].(map[string]any); ok {
			for i, cv := range x {
				errs = append(errs, c.validate(items, cv, fmt.Sprintf("%s[%d]", path, i))...)
			}
		}
	}
	return errs
}

// check checks a response against the endpoint: status documented,
// content type, body matches the schema. Unknown paths (404) and
// test endpoints must at least return a valid problem.
func (c *specChecker) check(r *http.Request, rec *httptest.ResponseRecorder) []string {
	_, pattern := c.mux.Handler(r)
	ct := rec.Header().Get("Content-Type")
	body := rec.Body.Bytes()
	var responses map[string]any
	if pattern != "" {
		method, p, _ := strings.Cut(pattern, " ")
		op := c.doc["paths"].(map[string]any)[p].(map[string]any)[strings.ToLower(method)].(map[string]any)
		responses = op["responses"].(map[string]any)
	}
	var schema map[string]any
	if responses != nil {
		resp, ok := responses[fmt.Sprint(rec.Code)].(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("Status %d nicht beschrieben", rec.Code)}
		}
		content, _ := resp["content"].(map[string]any)
		if content == nil {
			if len(body) > 0 {
				return []string{"Körper bei einer Antwort ohne Inhalt"}
			}
			return nil
		}
		for media, m := range content {
			if !strings.HasPrefix(ct, media) {
				return []string{fmt.Sprintf("Inhaltstyp %q statt %s", ct, media)}
			}
			schema = m.(map[string]any)["schema"].(map[string]any)
		}
	} else {
		if rec.Code < 400 {
			return nil // test endpoint (probeDeliver)
		}
		if !strings.HasPrefix(ct, "application/problem+json") {
			return []string{fmt.Sprintf("Fehler %d mit Inhaltstyp %q", rec.Code, ct)}
		}
		schema = map[string]any{"$ref": "#/components/schemas/Problem"}
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return []string{"kein JSON: " + err.Error()}
	}
	return c.validate(schema, v, "")
}

// specChecked checks every response under /api/v1/ against the description.
// v1Setup and v1WriteSetup put it in front, so that all v1 tests check as well.
func specChecked(t *testing.T, h http.Handler) http.Handler {
	c := loadChecker(t)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
			h.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
		if errs := c.check(r, rec); len(errs) > 0 {
			if len(errs) > 5 {
				errs = append(errs[:5], fmt.Sprintf("… und %d weitere", len(errs)-5))
			}
			t.Errorf("response does not match the description: %s %s → %d:\n  %s", r.Method, r.URL.Path, rec.Code, strings.Join(errs, "\n  "))
		}
	})
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestOpenAPITable: description, rights and rights table name the same
// endpoints; the right in the description is the one from routeRights.
func TestOpenAPITable(t *testing.T) {
	var spec, rights, table []string
	for _, op := range v1Ops(lang.Default) {
		spec = append(spec, op.Method+" "+op.Path)
	}
	for r := range routeRights {
		if strings.Contains(r, " /api/v1/") {
			rights = append(rights, r)
		}
	}
	for r := range publicRoutes {
		if strings.Contains(r, " /api/v1/") {
			rights = append(rights, r)
		}
	}
	for r := range v1EndpointTable {
		table = append(table, r)
	}
	sort.Strings(spec)
	sort.Strings(rights)
	sort.Strings(table)
	if !slices.Equal(spec, rights) || !slices.Equal(spec, table) {
		t.Errorf("endpoints differ:\ndescription %v\nrouteRights %v\ntable       %v", spec, rights, table)
	}
	c := loadChecker(t)
	for _, op := range v1Ops(lang.Default) {
		o := c.doc["paths"].(map[string]any)[op.Path].(map[string]any)[strings.ToLower(op.Method)].(map[string]any)
		want := string(routeRights[op.Method+" "+op.Path])
		if publicRoutes[op.Method+" "+op.Path] {
			want = specPublic
			if sec, ok := o["security"].([]any); !ok || len(sec) != 0 {
				t.Errorf("%s %s: public endpoint without empty security", op.Method, op.Path)
			}
		}
		if o["x-recht"] != want || o["x-recht"] == "" {
			t.Errorf("%s %s: right %v", op.Method, op.Path, o["x-recht"])
		}
		for _, p := range op.Params {
			if p.In == "path" && !strings.Contains(op.Path, "{"+p.Name+"}") {
				t.Errorf("%s %s: path parameter %s missing in the path", op.Method, op.Path, p.Name)
			}
		}
	}
}

// TestOpenAPIModel: enumerations come from the model.
func TestOpenAPIModel(t *testing.T) {
	c := loadChecker(t)
	enumOf := func(comp, field string) []string {
		t.Helper()
		s := c.comps[comp].(map[string]any)["properties"].(map[string]any)[field].(map[string]any)
		if it, ok := s["items"].(map[string]any); ok {
			s = it
		}
		var out []string
		for _, v := range s["enum"].([]any) {
			out = append(out, v.(string))
		}
		return out
	}
	if got := enumOf("APIElement", "type"); !slices.Equal(got, model.TypeIDs()) || len(got) != len(model.Types) {
		t.Errorf("element types: %v", got)
	}
	if got := enumOf("APIRelation", "type"); len(got) != len(model.RelTypes) || got[0] != model.RelTypes[0].Name {
		t.Errorf("relation types: %v", got)
	}
	// field names of all types as allowed keys in attrs
	pn := c.comps["APIElement"].(map[string]any)["properties"].(map[string]any)["attrs"].(map[string]any)["propertyNames"].(map[string]any)["enum"].([]any)
	for _, ty := range model.Types {
		for _, a := range ty.Attrs {
			if !slices.Contains(pn, any(a.Name)) {
				t.Errorf("field %s (%s) missing in attrs", a.Name, ty.ID)
			}
		}
	}
	// gap analysis kinds as in analyzeGaps
	r := testkit.NewRepo(t)
	testkit.View(t, r, func(tx store.Tx) error {
		rep, err := analysis.Gaps(tx, lang.Default, "2026-11-07", 12)
		var ids []string
		for _, k := range rep.Kinds {
			ids = append(ids, k.ID)
		}
		if !slices.Equal(ids, gapKindIDs) {
			t.Errorf("gap kinds %v, description %v", ids, gapKindIDs)
		}
		// the enum of GapKind.id and the text of getGaps name every kind
		// (clients must tolerate unknown values)
		if got := enumOf("GapKind", "id"); !slices.Equal(got, ids) {
			t.Errorf("GapKind.id: %v", got)
		}
		desc := lang.Tr(specLang, "spec.op.getGaps.desc")
		for _, id := range ids {
			if !strings.Contains(desc, id+" (") {
				t.Errorf("getGaps description lacks %s", id)
			}
		}
		return err
	})
	// error codes: Problem.code names all of them
	if got := enumOf("Problem", "code"); !slices.Equal(got, problemCodes) {
		t.Errorf("error codes: %v", got)
	}
}

// TestOpenAPIFetch: readable with a key or a session, 401 without login;
// valid JSON with all paths; every reference leads to a schema.
func TestOpenAPIFetch(t *testing.T) {
	f := v1Setup(t)
	for _, key := range []string{f.read, f.deliver} {
		rec := call(f.h, "GET", "/api/v1/openapi.json", "", bearer(key))
		var doc map[string]any
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &doc) != nil || doc["openapi"] != "3.1.0" {
			t.Fatalf("fetch: %d %.200s", rec.Code, rec.Body.String())
		}
		paths := doc["paths"].(map[string]any)
		for _, op := range v1Ops(lang.Default) {
			if _, ok := paths[op.Path].(map[string]any)[strings.ToLower(op.Method)]; !ok {
				t.Errorf("missing: %s %s", op.Method, op.Path)
			}
		}
		comps := doc["components"].(map[string]any)["schemas"].(map[string]any)
		for _, ref := range refsIn(doc) {
			if _, ok := comps[strings.TrimPrefix(ref, "#/components/schemas/")]; !ok {
				t.Errorf("dangling reference: %s", ref)
			}
		}
	}
	adm := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)
	if rec := call(adm, "GET", "/api/v1/openapi.json", "", nil); rec.Code != 200 {
		t.Errorf("with session: %d", rec.Code)
	}
	if rec := call(f.h, "GET", "/api/v1/openapi.json", "", nil); rec.Code != 401 {
		t.Errorf("without login: %d", rec.Code)
	}
}

func refsIn(v any) []string {
	var out []string
	switch x := v.(type) {
	case map[string]any:
		for k, c := range x {
			if s, ok := c.(string); ok && k == "$ref" {
				out = append(out, s)
			}
			out = append(out, refsIn(c)...)
		}
	case []any:
		for _, c := range x {
			out = append(out, refsIn(c)...)
		}
	}
	return out
}

// TestSchemaChecker: the checker detects the errors it is meant to find.
func TestSchemaChecker(t *testing.T) {
	c := loadChecker(t)
	ref := func(n string) map[string]any { return map[string]any{"$ref": "#/components/schemas/" + n} }
	for _, x := range []struct {
		name, schema, body string
		ok                 bool
	}{
		{"gültig", "APIWriteResult", `{"status":"created","key":"A-1","changes":[]}`, true},
		{"Liste null", "APIWriteResult", `{"status":"created","key":"A-1","changes":null}`, false},
		{"Pflichtfeld fehlt", "APIWriteResult", `{"status":"created","key":"A-1"}`, false},
		{"Wert außerhalb", "APIWriteResult", `{"status":"vielleicht","changes":[]}`, false},
		{"fremdes Feld", "APIWriteResult", `{"status":"created","changes":[],"extra":1}`, false},
		{"Zahl statt Text", "APISource", `{"name":1,"priority":50,"manual":false}`, false},
		{"Feldname unbekannt", "APIItem", `{"key":"I-1","type":"it_system","attrs":{"Farbe":"rot"}}`, false},
		{"null erlaubt", "Picture", `{"mode":"current","date":"2026-11-07","elements":{},"milestones":[],"next":null,"units":[]}`, true},
	} {
		var v any
		json.Unmarshal([]byte(x.body), &v)
		errs := c.validate(ref(x.schema), v, "")
		if (len(errs) == 0) != x.ok {
			t.Errorf("%s: expected ok=%v, deviations %v", x.name, x.ok, errs)
		}
	}
}

// TestOpenAPIEnglishOnly: the description is English, also for a German
// request, and contains no German text any more (no fallback).
func TestOpenAPIEnglishOnly(t *testing.T) {
	f := v1Setup(t)
	var docs [][]byte
	for _, al := range []string{"de", "en", ""} {
		rec := call(f.h, "GET", "/api/v1/openapi.json", "", func(r *http.Request) {
			bearer(f.read)(r)
			if al != "" {
				r.Header.Set("Accept-Language", al)
			}
		})
		if rec.Code != 200 {
			t.Fatalf("%q: %d", al, rec.Code)
		}
		docs = append(docs, rec.Body.Bytes())
	}
	if !bytes.Equal(docs[0], docs[1]) || !bytes.Equal(docs[0], docs[2]) {
		t.Error("description depends on Accept-Language")
	}
	var doc any
	json.Unmarshal(docs[0], &doc)
	n := 0
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				walk(path+"/"+k, c)
			}
		case []any:
			for i, c := range x {
				walk(fmt.Sprintf("%s/%d", path, i), c)
			}
		case string:
			n++
			// exception: the old name from v1 before 2.0.0, given as an example
			x = strings.ReplaceAll(x, "instead of Kritikalität", "")
			if strings.ContainsAny(x, "äöüÄÖÜß„“") || germanMark.MatchString(x) {
				t.Errorf("German text in %s: %q", path, x)
			}
		}
	}
	walk("", doc)
	if n < 500 {
		t.Errorf("only %d texts checked", n)
	}
}

// TestOpenAPITenantErrors: in the multi-tenant mode serveV1 answers at every
// endpoint with login before the handler (tenant_missing 403,
// tenant_changed/tenant_replaced/tenant_archived 409, tenant_unavailable
// 503); the description names these statuses at every such operation, also
// the reading ones, and at the public status check none of them. The
// multi-tenant tests check every v1 answer against the description as well
// (specChecked in newMultiWith and TestBrokenTenantFile).
func TestOpenAPITenantErrors(t *testing.T) {
	c := loadChecker(t)
	for _, op := range v1Ops(lang.Default) {
		o := c.doc["paths"].(map[string]any)[op.Path].(map[string]any)[strings.ToLower(op.Method)].(map[string]any)
		resp := o["responses"].(map[string]any)
		for _, st := range []string{"403", "409", "503"} {
			r, ok := resp[st].(map[string]any)
			switch {
			case op.Public && st != "503" && ok:
				t.Errorf("%s %s: public endpoint describes %s", op.Method, op.Path, st)
			case op.Public:
			case op.Method+" "+op.Path == specPattern && st == "503": // no tenant file asked
				if ok {
					t.Errorf("%s %s: describes 503, but asks no tenant file", op.Method, op.Path)
				}
			case !ok:
				t.Errorf("%s %s: status %s of the multi-tenant mode not described", op.Method, op.Path, st)
			case r["content"].(map[string]any)["application/problem+json"] == nil:
				t.Errorf("%s %s: status %s not as problem", op.Method, op.Path, st)
			}
		}
	}
	for _, code := range []string{"tenant_missing", "tenant_changed", "tenant_replaced", "tenant_archived", "tenant_unavailable"} {
		if !slices.Contains(problemCodes, code) {
			t.Errorf("code %s missing in problemCodes", code)
		}
	}
}
