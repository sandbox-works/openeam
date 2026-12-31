package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// multipartBody builds a body like curl -F: fields and optionally a file.
func multipartBody(t *testing.T, fields map[string]string, filename string, data []byte) (string, string) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if filename != "" {
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(data)
	}
	mw.Close()
	return b.String(), mw.FormDataContentType()
}

// importVia sends a file to POST /api/v1/imports.
func importVia(t *testing.T, h http.Handler, key string, fields map[string]string, filename string, data []byte, v any) (int, string) {
	t.Helper()
	body, ct := multipartBody(t, fields, filename, data)
	rec := call(h, "POST", "/api/v1/imports", body, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", ct)
	})
	if v != nil && rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			t.Fatalf("response: %v %s", err, rec.Body.String())
		}
	}
	return rec.Code, rec.Body.String()
}

// uiUpload uploads a file in the UI and returns the upload ID.
func uiUpload(t *testing.T, h http.Handler, filename string, data []byte) string {
	t.Helper()
	body, ct := multipartBody(t, nil, filename, data)
	rec := call(h, "POST", "/api/import/upload", body, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
	var up struct {
		ID string `json:"uploadId"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &up) != nil || up.ID == "" {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	return up.ID
}

func testFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(testkit.Path(t, "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestV1FileImport: Nordwind data, the monitoring list as CSV. Without a
// stored mapping mapping_missing; after a person has imported the list
// once in the UI, the same import works in one step through the API,
// under the source of the key.
func TestV1FileImport(t *testing.T) {
	f := v1Setup(t)
	csv := testFile(t, "quelle-monitoring.csv")
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "Monitoring alle Typen", Role: model.TokenDeliver, Source: "Monitoring"})
	adm := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)
	monValue := func(key, attr string) *model.Value { return valueOf(t, f.r, key, attr, "Monitoring") }

	// 1. without a stored mapping
	code, raw := importVia(t, f.h, all, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, nil)
	wantCode(t, "ohne Zuordnung", code, raw, 400, "mapping_missing")
	if !strings.Contains(raw, `"errors":[{"index":0,"key":"CSV","code":"mapping_missing"`) {
		t.Errorf("sheet missing in errors: %s", raw)
	}

	// 2. a person imports the list once in the UI (own source)
	id := uiUpload(t, adm, "quelle-monitoring.csv", csv)
	if rec := call(adm, "POST", "/api/import/commit", `{"uploadId":"`+id+`","sheet":"CSV","target":"update","keyColumn":"Kennung",`+
		`"mapping":{"Version":"version","Betriebssystem und Version":"os_and_version"},"source":"monitoring-hand","priority":40}`, nil); rec.Code != 200 {
		t.Fatalf("import in the UI: %d %s", rec.Code, rec.Body.String())
	}

	// 3. preview changes nothing
	var res APIImportResult
	code, raw = importVia(t, f.h, all, map[string]string{"target": "update", "preview": "true"}, "quelle-monitoring.csv", csv, &res)
	if code != 200 || !res.Preview || res.Saved || len(res.Sheets) != 1 || res.Sheets[0].Mapping != model.MapSaved || res.Errors != 0 {
		t.Fatalf("preview: %d %s", code, raw)
	}
	if monValue("A-001", "version") != nil {
		t.Error("preview has stored")
	}

	// 4. apply
	res = APIImportResult{}
	code, raw = importVia(t, f.h, all, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, &res)
	if code != 200 || res.Preview || !res.Saved || res.Source != "Monitoring" || res.File != "quelle-monitoring.csv" || res.Errors != 0 {
		t.Fatalf("import: %d %s", code, raw)
	}
	if n := nullsIn(raw, "next"); len(n) > 0 {
		t.Errorf("null instead of list: %v", n)
	}
	v := monValue("A-001", "version")
	if v == nil || v.V != "8.3" || v.By != f.delAcc.ID || v.Via != "" {
		t.Errorf("value after the import: %+v", v)
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		p, _ := tx.Sources()
		if p["Monitoring"] != 50 {
			t.Errorf("priority changed: %v", p)
		}
		l, _ := tx.Imports()
		last := l[len(l)-1]
		if last.Kind != model.LogImport || last.File != "quelle-monitoring.csv" || last.Source != "Monitoring" || last.User != f.delAcc.ID {
			t.Errorf("import log: %+v", last)
		}
		return nil
	})
	if e := auditOf(t, f.r, "import"); len(e) != 2 || !strings.Contains(e[1].Detail, "über die Schnittstelle") || e[1].UserID != f.delAcc.ID {
		t.Errorf("audit log: %+v", e)
	}

	// 5. once more: nothing duplicated, everything unchanged
	res = APIImportResult{}
	importVia(t, f.h, all, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, &res)
	if res.New != 0 || res.Changed != 0 || res.Unchanged != 9 {
		t.Errorf("repetition: %+v", res)
	}

	// 6. key only for IT systems and hardware: the list contains applications
	code, raw = importVia(t, f.h, f.deliver, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, nil)
	wantCode(t, "Typbeschränkung", code, raw, 403, "type_not_allowed")
	var p Problem
	json.Unmarshal([]byte(raw), &p)
	if len(p.Errors) != 6 || p.Errors[0].Key != "A-001" || p.Errors[0].Index != 2 {
		t.Errorf("rejected rows: %+v", p.Errors)
	}

	// 7. mapping sent along: other columns, not stored
	hosts := []byte("ID;Hostname\nI-001;DB01 neu\n")
	res = APIImportResult{}
	code, raw = importVia(t, f.h, f.deliver, map[string]string{"target": "it_system",
		"mapping": `{"keyColumn":"ID","columns":{"Hostname":"name"}}`}, "hosts.csv", hosts, &res)
	if code != 200 || res.Sheets[0].Mapping != model.MapProvided || res.Changed != 1 {
		t.Errorf("mapping sent along: %d %s", code, raw)
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		if m, _ := tx.Mapping(importer.MappingKey("it_system", []string{"ID", "Hostname"})); m != nil {
			t.Errorf("mapping stored: %v", m)
		}
		return nil
	})
}

// TestV1FileImportAllSheets: sheet=all like the multi-sheet import of the
// UI, elements before relations.
func TestV1FileImportAllSheets(t *testing.T) {
	f := v1Setup(t)
	xlsx := testFile(t, "nordwind-beispieldaten.xlsx")
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "alle Typen", Role: model.TokenDeliver, Source: "Monitoring"})

	code, raw := importVia(t, f.h, all, map[string]string{"sheet": "all"}, "nordwind.xlsx", xlsx, nil)
	wantCode(t, "alle ohne Zuordnung", code, raw, 400, "mapping_missing")
	var p Problem
	json.Unmarshal([]byte(raw), &p)
	if len(p.Errors) != 9 {
		t.Errorf("%d sheets without mapping, expected 9: %s", len(p.Errors), raw)
	}

	// the multi-sheet import in the UI stores the mappings
	adm := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)
	id := uiUpload(t, adm, "nordwind.xlsx", xlsx)
	items := []string{}
	for _, it := range [][2]string{{"Strategie", "strategy"}, {"Fähigkeiten", "capability"}, {"Anwendungssysteme", "application"},
		{"IT-Systeme", "it_system"}, {"Hardware", "hardware"}, {"Standorte", "location"}, {"Datenobjekte", "data_object"},
		{"Vorhaben", "initiative"}, {"Beziehungen", "relations"}} {
		items = append(items, `{"sheet":"`+it[0]+`","target":"`+it[1]+`"}`)
	}
	if rec := call(adm, "POST", "/api/import/batch/commit", `{"uploadId":"`+id+`","source":"excel","priority":50,"items":[`+strings.Join(items, ",")+`]}`, nil); rec.Code != 200 {
		t.Fatalf("multi-sheet import: %d %s", rec.Code, rec.Body.String())
	}

	var res APIImportResult
	code, raw = importVia(t, f.h, all, map[string]string{"sheet": "all", "preview": "true"}, "nordwind.xlsx", xlsx, &res)
	if code != 200 || len(res.Sheets) != 9 || res.Errors != 0 || res.Sheets[8].Target != "relations" || res.Sheets[0].Target != "strategy" {
		t.Errorf("all sheets: %d %.400s", code, raw)
	}
	for _, s := range []string{`"target":"it_system"`, `"mapping"`} { // sheet=all with target or mapping
		fields := map[string]string{"sheet": "all"}
		if strings.Contains(s, "target") {
			fields["target"] = "it_system"
		} else {
			fields["mapping"] = `{"keyColumn":"Kennung","columns":{}}`
		}
		code, raw = importVia(t, f.h, all, fields, "nordwind.xlsx", xlsx, nil)
		wantCode(t, "alle mit "+s, code, raw, 400, "invalid_value")
	}
}

// TestV1FileImportErrors: form, size, rights.
func TestV1FileImportErrors(t *testing.T) {
	f := v1Setup(t)
	csv := testFile(t, "quelle-monitoring.csv")
	cases := []struct {
		name     string
		key      string
		fields   map[string]string
		filename string
		data     []byte
		status   int
		code     string
	}{
		{"ohne Datei", f.deliver, map[string]string{"target": "it_system"}, "", nil, 400, "invalid_value"},
		{"unbekanntes Feld", f.deliver, map[string]string{"source": "excel"}, "x.csv", csv, 400, "invalid_value"},
		{"unbekanntes Ziel", f.deliver, map[string]string{"target": "server"}, "x.csv", csv, 400, "unknown_type"},
		{"Blatt fehlt", f.deliver, map[string]string{"sheet": "Tabelle1", "target": "it_system"}, "x.csv", csv, 400, "invalid_value"},
		{"Dateityp", f.deliver, map[string]string{"target": "it_system"}, "x.pdf", csv, 400, "invalid_value"},
		{"Zuordnung kaputt", f.deliver, map[string]string{"target": "it_system", "mapping": "{"}, "x.csv", csv, 400, "invalid_value"},
		{"Spalte fehlt", f.deliver, map[string]string{"target": "it_system", "mapping": `{"keyColumn":"ID","columns":{}}`}, "x.csv", csv, 400, "invalid_value"},
		{"Feld fremd", f.deliver, map[string]string{"target": "it_system", "mapping": `{"keyColumn":"Kennung","columns":{"version":"version"}}`}, "x.csv", csv, 400, "invalid_value"},
		{"Leseschlüssel", f.read, map[string]string{"target": "it_system"}, "x.csv", csv, 403, "forbidden"},
		{"zu groß", f.deliver, map[string]string{"target": "it_system"}, "x.csv", bytes.Repeat([]byte("a;b\n"), 3<<20), 413, "payload_too_large"},
	}
	for _, c := range cases {
		code, raw := importVia(t, f.h, c.key, c.fields, c.filename, c.data, nil)
		wantCode(t, c.name, code, raw, c.status, c.code)
	}
	// JSON instead of multipart
	rec := call(f.h, "POST", "/api/v1/imports", `{"file":"x"}`, bearer(f.deliver))
	wantCode(t, "JSON", rec.Code, rec.Body.String(), 415, "unsupported_media_type")
	if n, _, _ := testkit.Counts(t, f.r); n != 41 {
		t.Errorf("%d elements after rejected imports", n)
	}
}
