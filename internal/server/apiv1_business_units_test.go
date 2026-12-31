package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// Business units via /api/v1: file import with sheet names and template,
// delivery of business units and their relations, OpenAPI.

// TestV1FileImportBusinessUnits: template ‘Inventory’ with all sheets in
// one step (mapping "template"), a sheet „Abteilungen“ is recognised as a
// business unit, the warning about the order appears here as well.
func TestV1FileImportBusinessUnits(t *testing.T) {
	f := v1Setup(t)
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "alle Typen", Role: model.TokenDeliver, Source: "Bestand", Priority: 40})

	xlsx, err := importer.TmplInventory.Build(lang.Default)
	if err != nil {
		t.Fatal(err)
	}
	var res APIImportResult
	code, raw := importVia(t, f.h, all, map[string]string{"sheet": "all", "preview": "true"}, "vorlage.xlsx", xlsx, &res)
	if code != 200 || res.Errors != 0 {
		t.Fatalf("template: %d %.500s", code, raw)
	}
	var fb *APIImportSheet
	for i := range res.Sheets {
		if res.Sheets[i].Sheet == "Organisationseinheiten" {
			fb = &res.Sheets[i]
		}
	}
	if fb == nil || fb.Target != "business_unit" || fb.Mapping != model.MapTemplate || fb.Result.New != 3 {
		t.Errorf("sheet business units: %+v", fb)
	}

	// sheet „Abteilungen“ with the header row of the template: target from the name
	var sh importer.TmplSheet
	for _, s := range importer.TmplInventory.Sheets {
		if s.Target == "business_unit" {
			sh = s
		}
	}
	rows := [][]string{sh.Headers(lang.Default)}
	row := make([]string, len(rows[0]))
	row[0], row[1] = "FB-100", "Qualität"
	rows = append(rows, row)
	deptSheet, err := importer.WriteXLSX([]importer.XlsxSheet{{Name: "Abteilungen", Header: true, Rows: rows}})
	if err != nil {
		t.Fatal(err)
	}
	res = APIImportResult{}
	code, raw = importVia(t, f.h, all, map[string]string{"sheet": "Abteilungen"}, "abteilungen.xlsx", deptSheet, &res)
	if code != 200 || len(res.Sheets) != 1 || res.Sheets[0].Target != "business_unit" || res.New != 1 {
		t.Fatalf("sheet Abteilungen: %d %.500s", code, raw)
	}

	// relations of the business units file without elements: warning about the order
	rel := [][]string{{"relation_type", "Von (Kennung)", "Nach (Kennung)"},
		{"performs", "FB-200", "F-900"}, {"uses", "FB-201", "A-900"}}
	rx, _ := importer.WriteXLSX([]importer.XlsxSheet{{Name: "Beziehungen", Header: true, Rows: rel}})
	res = APIImportResult{}
	code, raw = importVia(t, f.h, all, map[string]string{"sheet": "Beziehungen", "preview": "true",
		"mapping": `{"columns":{"relation_type":"relation_type","Von (Kennung)":"from","Nach (Kennung)":"to"}}`}, "rel.xlsx", rx, &res)
	if code != 200 || len(res.Sheets) != 1 || len(orderWarnings(res.Sheets[0].Result.Warnings)) != 1 {
		t.Errorf("order warning via the API: %d %.600s", code, raw)
	}
}

// TestV1DeliverBusinessUnits: a delivery key for business units (with
// capabilities and applications for the ends) creates a business unit,
// connects it with ‘performs’, ‘uses’ and ‘is part of’; ‘Used by’
// appears when reading. A ring is rejected.
func TestV1DeliverBusinessUnits(t *testing.T) {
	f := v1Setup(t)
	testkit.FBImport(t, f.r)
	_, key := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "Personalsystem", Role: model.TokenDeliver,
		Source: "Personal", Priority: 40, Types: []string{"business_unit", "capability", "application"}})

	code, raw := send(t, f.h, key, "PUT", "/api/v1/elements/FB-100", `{"type":"business_unit","attrs":{"name":"Qualität","abbreviation":"QS","lifecycle_status":"active","state":"current"}}`, nil)
	wantCode(t, "Fachbereich anlegen", code, raw, 201, "")
	for _, b := range []string{
		`{"type":"performs","from":"FB-100","to":"F-001"}`,
		`{"type":"uses","from":"FB-100","to":"A-001"}`,
		`{"type":"part_of","from":"FB-100","to":"FB-001"}`,
	} {
		code, raw = send(t, f.h, key, "PUT", "/api/v1/relations", b, nil)
		wantCode(t, b, code, raw, 201, "")
	}
	code, raw = send(t, f.h, key, "PUT", "/api/v1/relations", `{"type":"part_of","from":"FB-001","to":"FB-100"}`, nil)
	wantCode(t, "Ring", code, raw, 400, "ring_in_hierarchy")
	code, raw = send(t, f.h, key, "PUT", "/api/v1/relations", `{"type":"depends_on","from":"FB-100","to":"A-001"}`, nil)
	wantCode(t, "hängt ab von mit Fachbereich", code, raw, 400, "")

	// type restriction: a key only for IT systems delivers no business units
	code, raw = send(t, f.h, f.deliver, "PUT", "/api/v1/elements/FB-101", `{"type":"business_unit","attrs":{"name":"X"}}`, nil)
	wantCode(t, "fremder Typ", code, raw, 403, "type_not_allowed")

	var page struct{ Items []APIElement }
	code, raw = send(t, f.h, f.read, "GET", "/api/v1/elements?usedBy=FB-100", "", &page)
	keys := map[string]bool{}
	for _, e := range page.Items {
		keys[e.Key] = true
	}
	if code != 200 || !keys["F-001"] || !keys["A-001"] {
		t.Errorf("usedBy=FB-100: %d %.400s", code, raw)
	}
	var el APIElement
	send(t, f.h, f.read, "GET", "/api/v1/elements/A-001", "", &el)
	if b, _ := json.Marshal(el.Derived[model.DerivedUsedBy]); !strings.Contains(string(b), "FB-100") {
		t.Errorf("Used by on A-001: %s", b)
	}
	code, raw = send(t, f.h, f.read, "GET", "/api/v1/elements?type=business_unit", "", &page)
	if code != 200 || len(page.Items) != 7 {
		t.Errorf("type=fachbereich: %d elements, expected 7: %.300s", len(page.Items), raw)
	}
}

// TestOpenAPIBusinessUnits: the description knows the type and its
// relation types.
func TestOpenAPIBusinessUnits(t *testing.T) {
	f := v1Setup(t)
	code, raw := send(t, f.h, f.read, "GET", "/api/v1/openapi.json", "", nil)
	if code != 200 {
		t.Fatal(code)
	}
	for _, s := range []string{`"business_unit"`, `"performs"`, `"uses"`, `"abbreviation"`, `"ring_in_hierarchy"`} {
		if !strings.Contains(raw, s) {
			t.Errorf("OpenAPI without %s", s)
		}
	}
}

// TestV1SheetOrganisation: sheet=all names the skipped sheet
// „Organisation“ under warnings; on its own without target 400 with the hint.
// The UI gets the hint already on upload.
func TestV1SheetOrganisation(t *testing.T) {
	f := v1Setup(t)
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "alle Typen", Role: model.TokenDeliver, Source: "Bestand", Priority: 40})
	var sh importer.TmplSheet
	for _, s := range importer.TmplInventory.Sheets {
		if s.Target == "business_unit" {
			sh = s
		}
	}
	row := make([]string, len(sh.Headers(lang.Default)))
	row[0], row[1] = "FB-100", "Qualität"
	org := importer.XlsxSheet{Name: "Organisation", Header: true, Rows: [][]string{sh.Headers(lang.Default), row}}
	deptSheet := importer.XlsxSheet{Name: "Abteilungen", Header: true, Rows: [][]string{sh.Headers(lang.Default), {"FB-101", "Einkauf"}}}
	x, err := importer.WriteXLSX([]importer.XlsxSheet{deptSheet, org})
	if err != nil {
		t.Fatal(err)
	}
	var res APIImportResult
	code, raw := importVia(t, f.h, all, map[string]string{"sheet": "all", "preview": "true"}, "org.xlsx", x, &res)
	if code != 200 || len(res.Sheets) != 1 || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "„Organisation“") {
		t.Errorf("sheet=all: %d %.600s", code, raw)
	}
	code, raw = importVia(t, f.h, all, map[string]string{"sheet": "Organisation"}, "org.xlsx", x, nil)
	wantCode(t, "Organisation ohne target", code, raw, 400, "invalid_value")
	if !strings.Contains(raw, "target=business_unit") {
		t.Errorf("message without hint at target=business_unit: %s", raw)
	}
	res = APIImportResult{}
	code, raw = importVia(t, f.h, all, map[string]string{"sheet": "Organisation", "target": "business_unit", "preview": "true"}, "org.xlsx", x, &res)
	if code != 200 || res.New != 1 || len(res.Warnings) != 0 || len(res.Sheets[0].Result.Warnings) != 0 {
		t.Errorf("Organisation with target=fachbereich: %d %.400s", code, raw)
	}

	adm := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)
	body, ct := multipartBody(t, nil, "org.xlsx", x)
	rec := call(adm, "POST", "/api/import/upload", body, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
	var up struct {
		Sheets []struct{ Name, Target, Hint string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil || len(up.Sheets) != 2 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	for _, s := range up.Sheets {
		if (s.Name == "Organisation") != (s.Hint != "") || s.Name == "Abteilungen" && s.Target != "business_unit" {
			t.Errorf("upload, sheet %s: target %q, hint %q", s.Name, s.Target, s.Hint)
		}
	}
}
