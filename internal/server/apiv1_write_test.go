package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// v1Write: Nordwind (source excel, 50), administrator, service account
// "monitoring" with a delivery key for the source "Monitoring" (80), only
// IT systems and hardware, plus a read key.
type v1WriteFixture struct {
	r             store.Repository
	sv            *Server
	h             http.Handler
	adm           *model.User
	acc           *model.User
	deliver, read string
	deliverK      *model.APIToken
}

func v1WriteSetup(t *testing.T) *v1WriteFixture {
	t.Helper()
	old := apiToday
	apiToday = func() string { return "2026-11-07" }
	t.Cleanup(func() { apiToday = old })
	f := &v1WriteFixture{r: testkit.FullImport(t)}
	f.adm = testkit.TestUser(t, f.r, "max", model.RoleAdmin, testPassword)
	f.acc = v1Account(t, f.r, f.adm, "monitoring")
	f.deliverK, f.deliver = v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.acc.ID, Label: "Monitoring nachts", Role: model.TokenDeliver,
		Source: "Monitoring", Priority: 80, Types: []string{"it_system", "hardware"}})
	_, f.read = v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.acc.ID, Label: "Lesen", Role: model.TokenRead})
	f.sv = &Server{repo: f.r}
	f.h = specChecked(t, f.sv.Routes()) // check every v1 response against the description
	return f
}

func send(t *testing.T, h http.Handler, key, method, path, body string, v any) (int, string) {
	t.Helper()
	rec := call(h, method, path, body, bearer(key))
	if v != nil && rec.Code < 300 && rec.Code != 204 {
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			t.Fatalf("%s %s: %v %s", method, path, err, rec.Body.String())
		}
	}
	return rec.Code, rec.Body.String()
}

func wantCode(t *testing.T, name string, code int, body string, status int, problemCode string) {
	t.Helper()
	if code != status || (problemCode != "" && !strings.Contains(body, `"code":"`+problemCode+`"`)) {
		t.Errorf("%s: %d %s, expected %d %s", name, code, body, status, problemCode)
	}
}

func valueOf(t *testing.T, r store.Repository, key, attr, src string) *model.Value {
	t.Helper()
	var out *model.Value
	testkit.View(t, r, func(tx store.Tx) error {
		e, err := tx.Element(key)
		if e == nil {
			return err
		}
		for _, v := range e.Attrs[attr] {
			if v.Source == src {
				c := v
				out = &c
			}
		}
		return err
	})
	return out
}

func TestV1Upsert(t *testing.T) {
	f := v1WriteSetup(t)
	const os = "os_and_version"
	body := `{"type":"it_system","attrs":{"os_and_version":"Windows Server 2012 R2 (ESU)"}}`

	var w APIElementWrite
	code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", body, &w)
	if code != 200 || w.Status != model.WriteChanged || w.Element.Attrs[os] != "Windows Server 2012 R2 (ESU)" ||
		len(w.Conflicts) != 1 || w.Conflicts[0].Winner.Source != "Monitoring" || len(w.Changes) != 1 {
		t.Fatalf("first delivery: %d %s", code, raw)
	}
	if o := w.Element.Origin[os]; len(o) != 2 || o[0].Source != "Monitoring" || o[0].By != "monitoring (Dienstkonto)" || !o[0].Valid {
		t.Errorf("origin: %+v", o)
	}
	first := valueOf(t, f.r, "I-004", os, "Monitoring")
	if first == nil || first.By != f.acc.ID {
		t.Fatalf("value: %+v", first)
	}

	// the same delivery again: unchanged, timestamp stays, no second value
	time.Sleep(5 * time.Millisecond)
	code, raw = send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", body, &w)
	again := valueOf(t, f.r, "I-004", os, "Monitoring")
	if code != 200 || w.Status != model.WriteUnchanged || !again.At.Equal(first.At) {
		t.Errorf("repetition: %d %s, timestamp %v → %v", code, raw, first.At, again.At)
	}
	if n := len(auditOf(t, f.r, "api_delivery")); n != 1 {
		t.Errorf("%d audit log entries, expected 1 (unchanged writes none)", n)
	}
	if e := auditOf(t, f.r, "api_delivery")[0]; e.Object != "I-004" || !strings.Contains(e.Detail, "Monitoring nachts") || e.UserID != f.acc.ID {
		t.Errorf("audit log: %+v", e)
	}

	// manual value (90) beats Monitoring (80)
	testkit.Update(t, f.r, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "I-004", os, "Windows Server 2016", accounts.Actor{UserID: f.adm.ID, Now: time.Now()})
	})
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", `{"type":"it_system","attrs":{"os_and_version":"Windows Server 2019"}}`, &w)
	if w.Element.Attrs[os] != "Windows Server 2016" || len(w.Conflicts) != 1 || w.Conflicts[0].Winner.Source != model.ManualSource {
		t.Errorf("manual value applies: %+v %+v", w.Element.Attrs[os], w.Conflicts)
	}

	// null withdraws the own value; the resolved value (manual value) stays,
	// so 'unchanged' as with the Excel import, but logged
	w = APIElementWrite{}
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", `{"type":"it_system","attrs":{"os_and_version":null}}`, &w)
	if w.Status != model.WriteUnchanged || valueOf(t, f.r, "I-004", os, "Monitoring") != nil || valueOf(t, f.r, "I-004", os, "excel") == nil ||
		len(w.Conflicts) != 0 {
		t.Errorf("withdrawal with null: %+v", w.APIWriteResult)
	}
	if n := len(auditOf(t, f.r, "api_delivery")); n != 3 {
		t.Errorf("%d audit log entries, expected 3", n)
	}
	// without a manual value: withdrawal changes the resolved value
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-003", `{"type":"it_system","attrs":{"os_and_version":"Windows Server 2022"}}`, nil)
	w = APIElementWrite{}
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-003", `{"type":"it_system","attrs":{"os_and_version":null}}`, &w)
	if w.Status != model.WriteChanged || w.Element.Attrs[os] != "Linux (KVM)" {
		t.Errorf("withdrawal without manual value: %+v %v", w.APIWriteResult, w.Element.Attrs[os])
	}

	// new element: 201 with Location, unchanged the second time
	rec := call(f.h, "PUT", "/api/v1/elements/I-099", `{"type":"it_system","attrs":{"name":"Monitoring-Proxy","environment":"production"}}`, bearer(f.deliver))
	if rec.Code != 201 || rec.Header().Get("Location") != "/api/v1/elements/I-099" {
		t.Errorf("create: %d %s", rec.Code, rec.Body.String())
	}
	w = APIElementWrite{}
	code, _ = send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-099", `{"type":"it_system","attrs":{"name":"Monitoring-Proxy","environment":"production"}}`, &w)
	if code != 200 || w.Status != model.WriteUnchanged {
		t.Errorf("create repeated: %d %+v", code, w.APIWriteResult)
	}

	// errors
	for _, c := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"ohne Name", "/api/v1/elements/I-100", `{"type":"it_system","attrs":{"environment":"test"}}`, 400, "invalid_value"},
		{"falscher Wert", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{"environment":"Mars"}}`, 400, "invalid_value"},
		{"unbekanntes Feld", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{"Farbe":"blau"}}`, 400, "invalid_value"},
		{"Wahrheitswert", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{"name":true}}`, 400, "invalid_value"},
		{"unbekannter Typ", "/api/v1/elements/I-001", `{"type":"server","attrs":{}}`, 400, "unknown_type"},
		{"anderer Typ", "/api/v1/elements/H-001", `{"type":"it_system","attrs":{"name":"x"}}`, 409, "conflict"},
		{"Typ nicht erlaubt", "/api/v1/elements/A-003", `{"type":"application","attrs":{"version":"2"}}`, 403, "type_not_allowed"},
		{"kein JSON", "/api/v1/elements/I-001", `{"type":`, 400, "invalid_value"},
	} {
		code, raw := send(t, f.h, f.deliver, "PUT", c.path, c.body, nil)
		wantCode(t, c.name, code, raw, c.status, c.code)
	}
	code, raw = send(t, f.h, f.read, "PUT", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{}}`, nil)
	wantCode(t, "Leseschlüssel", code, raw, 403, "forbidden")
	adm := asUser(t, f.h, f.r, "verwalter", model.RoleAdmin)
	if rec := call(adm, "PUT", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{}}`, nil); rec.Code != 403 {
		t.Errorf("session writes: %d", rec.Code)
	}

	// DELETE: all values of this source withdrawn, element and other sources stay
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{"environment":"test","system_kind":"VM"}}`, nil)
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/elements/I-001", "", nil)
	if code != 204 || valueOf(t, f.r, "I-001", "environment", "Monitoring") != nil || valueOf(t, f.r, "I-001", "name", "excel") == nil {
		t.Errorf("withdrawal: %d %s", code, raw)
	}
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/elements/I-001", "", nil)
	wantCode(t, "Rückzug wiederholt", code, raw, 404, "not_found")
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/elements/A-003", "", nil)
	wantCode(t, "Rückzug fremder Typ", code, raw, 403, "type_not_allowed")
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/elements/X-1", "", nil)
	wantCode(t, "Rückzug unbekannt", code, raw, 404, "not_found")
}

func TestV1WriteRelations(t *testing.T) {
	f := v1WriteSetup(t)
	var out struct {
		APIWriteResult
		Relation APIRelation
	}
	body := `{"type":"runs_on","from":"I-005","to":"H-001","attrs":{"description":"vom Monitoring erkannt"}}`
	code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/relations", body, &out)
	if code != 201 || out.Status != model.WriteNew || out.Relation.CreatedBySource != "Monitoring" || out.Relation.Attrs["description"] == "" {
		t.Fatalf("create: %d %s", code, raw)
	}
	code, _ = send(t, f.h, f.deliver, "PUT", "/api/v1/relations", body, &out)
	if code != 200 || out.Status != model.WriteUnchanged {
		t.Errorf("repeated: %d %+v", code, out.APIWriteResult)
	}
	// own relation: delete completely, then 404
	var del struct {
		Deleted   bool
		Withdrawn []string
	}
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/relations?type=runs_on&from=I-005&to=H-001", "", &del)
	if code != 200 || !del.Deleted {
		t.Errorf("delete: %d %s", code, raw)
	}
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/relations?type=runs_on&from=I-005&to=H-001", "", nil)
	wantCode(t, "löschen wiederholt", code, raw, 404, "not_found")

	// relation from Excel: cannot be deleted; only withdraw the own attribute
	const excelRel = "/api/v1/relations?type=runs_on&from=I-001&to=H-003"
	code, raw = send(t, f.h, f.deliver, "DELETE", excelRel, "", nil)
	wantCode(t, "fremde Beziehung", code, raw, 403, "foreign_source")
	code, raw = send(t, f.h, f.deliver, "PUT", "/api/v1/relations", `{"type":"runs_on","from":"I-001","to":"H-003","attrs":{"protocol":"iSCSI"}}`, &out)
	if code != 200 || out.Status != model.WriteChanged || out.Relation.CreatedBySource != "excel" {
		t.Errorf("attribute on another source's relation: %d %s", code, raw)
	}
	code, raw = send(t, f.h, f.deliver, "DELETE", excelRel, "", &del)
	if code != 200 || del.Deleted || !slices.Equal(del.Withdrawn, []string{"protocol"}) {
		t.Errorf("withdrawal on another source's relation: %d %s", code, raw)
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		if rl, _ := tx.Relation("runs_on|I-001|H-003"); rl == nil || len(rl.Attrs) != 0 {
			t.Errorf("relation from Excel: %+v", rl)
		}
		return nil
	})

	for _, c := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"Ende vom falschen Typ", `{"type":"runs_on","from":"A-003","to":"I-004"}`, 403, "type_not_allowed"},
		{"Standort nicht erlaubt", `{"type":"located_in","from":"I-005","to":"L-003"}`, 403, "type_not_allowed"},
		{"unzulässig", `{"type":"runs_on","from":"H-001","to":"I-001"}`, 400, "relation_not_allowed"},
		{"unbekannter Typ", `{"type":"kennt","from":"I-001","to":"H-003"}`, 400, "unknown_type"},
		{"unbekanntes Ende", `{"type":"runs_on","from":"I-777","to":"H-001"}`, 404, "not_found"},
		{"unbekannte Angabe", `{"type":"runs_on","from":"I-001","to":"H-003","attrs":{"Farbe":"rot"}}`, 400, "invalid_value"},
	} {
		code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/relations", c.body, nil)
		wantCode(t, c.name, code, raw, c.status, c.code)
	}
	code, raw = send(t, f.h, f.deliver, "DELETE", "/api/v1/relations?type=runs_on&from=I-001", "", nil)
	wantCode(t, "ohne to", code, raw, 400, "invalid_value")
}

func TestV1BulkDelivery(t *testing.T) {
	f := v1WriteSetup(t)
	const os = "os_and_version"
	payload := func(extra string) string {
		return `{"items":[
			{"key":"I-003","type":"it_system","attrs":{"os_and_version":"Linux (KVM), geprüft"}},
			{"key":"I-004","type":"it_system","attrs":{"os_and_version":"Windows Server 2022"}},
			{"key":"A-003","type":"application","attrs":{"version":"3"}},
			{"key":"H-009","type":"hardware","attrs":{"name":"Neuer Server","warranty_until":"31.12.2029"}},
			{"key":"I-005","type":"it_system","attrs":{"environment":"Mars"}}],
		"relations":[{"type":"runs_on","from":"I-005","to":"H-009"}]` + extra + `}`
	}
	before := valueOf(t, f.r, "I-003", os, "excel")

	// preview: nothing stored
	var res APIBulkResult
	code, raw := send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", payload(`,"preview":true`), &res)
	if code != 200 || res.Saved || res.Errors != 2 || res.New != 2 || valueOf(t, f.r, "I-003", os, "Monitoring") != nil {
		t.Fatalf("preview: %d %s", code, raw)
	}

	// all or nothing: 400, nothing stored
	code, raw = send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", payload(`,"atomic":true`), nil)
	p := decodeProblem(t, []byte(raw))
	if code != 400 || len(p.Errors) != 2 || p.Errors[0].Index != 2 || p.Errors[0].Code != "type_not_allowed" ||
		p.Errors[1].Index != 4 || p.Errors[1].Key != "I-005" || !strings.Contains(p.Detail, "nichts übernommen") {
		t.Errorf("atomic: %d %s", code, raw)
	}
	if valueOf(t, f.r, "I-003", os, "Monitoring") != nil || valueOf(t, f.r, "H-009", "name", "Monitoring") != nil {
		t.Error("atomic stored despite errors")
	}

	// apply the rest (default)
	code, raw = send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", payload(""), &res)
	if code != 200 || !res.Saved || res.New != 2 || res.Changed != 1 || res.Unchanged != 1 || res.Errors != 2 ||
		res.Items[2].Status != model.WriteError || res.Relations[0].Status != model.WriteNew || len(res.Conflicts) != 1 {
		t.Errorf("partial error: %d %s", code, raw)
	}
	if v := valueOf(t, f.r, "I-003", os, "Monitoring"); v == nil || v.V != "Linux (KVM), geprüft" || valueOf(t, f.r, "I-003", os, "excel").V != before.V {
		t.Errorf("I-003: %+v", v)
	}
	if v := valueOf(t, f.r, "H-009", "warranty_until", "Monitoring"); v == nil || v.V != "2029-12-31" {
		t.Errorf("date normalised: %+v", v)
	}

	// the same delivery again: nothing duplicated, only 'unchanged'
	var els1, rels1, els2, rels2 int
	cnt := func(e, r *int) {
		testkit.View(t, f.r, func(tx store.Tx) error {
			es, _ := tx.Elements()
			rs, _ := tx.Relations()
			*e, *r = len(es), len(rs)
			return nil
		})
	}
	cnt(&els1, &rels1)
	code, raw = send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", payload(""), &res)
	cnt(&els2, &rels2)
	if code != 200 || res.New != 0 || res.Changed != 0 || res.Unchanged != 4 || els1 != els2 || rels1 != rels2 {
		t.Errorf("repetition: %d %s; elements %d→%d, relations %d→%d", code, raw, els1, els2, rels1, rels2)
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		e, _ := tx.Element("I-003")
		n := 0
		for _, v := range e.Attrs[os] {
			if v.Source == "Monitoring" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d values of the source on the field", n)
		}
		logs, _ := tx.Imports()
		if len(logs) != 2 || logs[1].File != "Schnittstelle" || logs[1].Unchanged != 4 || logs[1].User != f.acc.ID || logs[1].Source != "Monitoring" {
			t.Errorf("import log: %+v", logs)
		}
		return nil
	})

	// limits
	var sb strings.Builder
	sb.WriteString(`{"items":[`)
	for i := 0; i <= apiBulkMax; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `{"key":"I-%d","type":"it_system","attrs":{"name":"x"}}`, 1000+i)
	}
	sb.WriteString(`]}`)
	code, raw = send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", sb.String(), nil)
	wantCode(t, "zu viele Einträge", code, raw, 413, "payload_too_large")
	code, raw = send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", `{"items":[]}`, nil)
	wantCode(t, "leer", code, raw, 400, "invalid_value")
}

// TestV1SourceWithoutPriority: after 'Delete all data' the source of the
// delivery key no longer has a priority. Deliveries are rejected with a
// message that names the source, until an administrator sets the
// priority again.
func TestV1SourceWithoutPriority(t *testing.T) {
	f := v1WriteSetup(t)
	adm := asUser(t, f.h, f.r, "verwalter", model.RoleAdmin)
	if rec := call(adm, "POST", "/api/reset", "{}", nil); rec.Code != 200 {
		t.Fatalf("reset: %d", rec.Code)
	}
	item := `{"type":"it_system","attrs":{"name":"Neu nach dem Löschen"}}`
	for _, c := range []struct{ method, path, body string }{
		{"PUT", "/api/v1/elements/I-001", item},
		{"POST", "/api/v1/elements/bulk", `{"items":[{"key":"I-001","type":"it_system","attrs":{"name":"x"}}]}`},
		{"PUT", "/api/v1/relations", `{"type":"runs_on","from":"I-001","to":"H-001"}`},
	} {
		code, raw := send(t, f.h, f.deliver, c.method, c.path, c.body, nil)
		p := decodeProblem(t, []byte(raw))
		if code != 409 || p.Code != "source_without_priority" || !strings.Contains(p.Detail, "„Monitoring“") {
			t.Errorf("%s %s: %d %s", c.method, c.path, code, raw)
		}
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		if n, _ := tx.ElementCount(); n != 0 {
			t.Errorf("%d elements despite rejection", n)
		}
		return nil
	})
	// reading still works
	if code, _ := send(t, f.h, f.deliver, "GET", "/api/v1/whoami", "", nil); code != 200 {
		t.Errorf("read: %d", code)
	}

	// the administration shows it
	var page TokenAdminPage
	rec := call(adm, "GET", "/api/service-accounts", "", nil)
	json.Unmarshal(rec.Body.Bytes(), &page)
	for _, k := range page.Tokens {
		if k.NoPriority != (k.Role == model.TokenDeliver) {
			t.Errorf("NoPriority for %s: %v", k.Label, k.NoPriority)
		}
	}
	// set the priority again: only for sources of delivery keys, only when missing, only administrators
	for _, c := range []struct {
		body   string
		status int
	}{
		{`{"source":"manual","priority":80}`, 400},
		{`{"source":"Unbekannt","priority":80}`, 400},
		{`{"source":"Monitoring","priority":0}`, 400},
		{`{"source":"Monitoring","priority":80}`, 200},
		{`{"source":"Monitoring","priority":70}`, 400}, // already has one
	} {
		if rec := call(adm, "POST", "/api/tokens/source-priority", c.body, nil); rec.Code != c.status {
			t.Errorf("%s: %d %s", c.body, rec.Code, rec.Body.String())
		}
	}
	arch := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)
	if rec := call(arch, "POST", "/api/tokens/source-priority", `{"source":"Monitoring","priority":80}`, nil); rec.Code != 403 {
		t.Errorf("architect: %d", rec.Code)
	}
	if e := auditOf(t, f.r, "priority_changed"); len(e) != 1 || e[0].Object != "Monitoring" || !strings.Contains(e[0].Detail, "vorher keine") {
		t.Errorf("audit log: %+v", e)
	}
	code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-001", item, nil)
	wantCode(t, "nach neuer Priorität", code, raw, 201, "")
}

// TestDeleteDeliverPriorityFlow plays through the flow from the UI: an
// administrator deletes all data, the delivery is rejected, the Accounts
// tab shows the hint with field and button (before the expiry warning,
// clearly highlighted), the priority is set, the delivery goes through
// and the hint disappears.
func TestDeleteDeliverPriorityFlow(t *testing.T) {
	f := v1WriteSetup(t)
	adm := asUser(t, f.h, f.r, "verwalter", model.RoleAdmin)
	readerUser := asUser(t, f.h, f.r, "leserin", model.RoleReader)
	item := `{"type":"it_system","attrs":{"name":"Nach dem Löschen"}}`
	if code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-001", item, nil); code != 200 {
		t.Fatalf("before deleting: %d %s", code, raw)
	}

	if rec := call(adm, "POST", "/api/reset", "{}", nil); rec.Code != 200 {
		t.Fatalf("delete all data: %d", rec.Code)
	}
	code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-001", item, nil)
	wantCode(t, "nach dem Löschen", code, raw, 409, "source_without_priority")

	// what the Accounts tab loads
	noPrio := func() map[string]bool {
		t.Helper()
		var page TokenAdminPage
		rec := call(adm, "GET", "/api/service-accounts", "", nil)
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
			t.Fatalf("accounts: %d %s", rec.Code, rec.Body.String())
		}
		m := map[string]bool{}
		for _, k := range page.Tokens {
			m[k.Role] = m[k.Role] || k.NoPriority
		}
		return m
	}
	if m := noPrio(); !m[model.TokenDeliver] || m[model.TokenRead] {
		t.Errorf("hint after deleting: %v", m)
	}
	if rec := call(readerUser, "GET", "/api/service-accounts", "", nil); rec.Code != 403 {
		t.Errorf("reader sees the administration: %d", rec.Code)
	}
	// the page has the hint before the expiry warning and highlighted
	page := call(adm, "GET", "/", "", nil).Body.String()
	i, j := strings.Index(page, `id="sk-noprio" class="notice-warn notice-alert"`), strings.Index(page, `id="sk-expiring"`)
	if i < 0 || j < 0 || i > j {
		t.Errorf("hint in index.html missing or after the expiry warning (%d, %d)", i, j)
	}

	if rec := call(adm, "POST", "/api/tokens/source-priority", `{"source":"Monitoring","priority":80}`, nil); rec.Code != 200 {
		t.Fatalf("set: %d %s", rec.Code, rec.Body.String())
	}
	code, raw = send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-001", item, nil)
	wantCode(t, "nach dem Festlegen", code, raw, 201, "")
	if m := noPrio(); m[model.TokenDeliver] {
		t.Errorf("hint stays after setting: %v", m)
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		if p, _ := tx.Sources(); p["Monitoring"] != 80 {
			t.Errorf("priority: %v", p)
		}
		return nil
	})
}

// TestDeliveryKeyLimits: the source never comes from the request, and
// no key writes under 'manual', even if someone enters it in the
// database.
func TestDeliveryKeyLimits(t *testing.T) {
	f := v1WriteSetup(t)
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-002",
		`{"type":"it_system","source":"excel","priority":100,"attrs":{"environment":"test"}}`, nil)
	if valueOf(t, f.r, "I-002", "environment", "Monitoring") == nil || valueOf(t, f.r, "I-002", "environment", "excel").V == "test" {
		t.Error("source taken from the body")
	}
	testkit.View(t, f.r, func(tx store.Tx) error {
		if p, _ := tx.Sources(); p["excel"] != 50 || p["Monitoring"] != 80 {
			t.Errorf("priorities changed: %v", p)
		}
		return nil
	})
	// a key cannot be created for 'manual' …
	testkit.Update(t, f.r, func(tx store.Tx) error {
		_, _, err := accounts.CreateAPIToken(tx, f.adm, accounts.NewTokenRequest{UserID: f.acc.ID, Label: "x", Role: model.TokenDeliver, Source: "Manuell",
			Expires: time.Now().AddDate(0, 1, 0).Format("2006-01-02")}, "", time.Now())
		if !strings.HasPrefix(userErr(err), "source: ") {
			t.Errorf("key for manual: %v", err)
		}
		return nil
	})
	// … and even when entered bypassing the application it does not write
	testkit.Update(t, f.r, func(tx store.Tx) error {
		k, _ := tx.Token(f.deliverK.ID)
		k.Source = model.ManualSource
		return tx.PutToken(k)
	})
	code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-002", `{"type":"it_system","attrs":{"environment":"production"}}`, nil)
	wantCode(t, "Quelle manuell", code, raw, 403, "foreign_source")
}

// TestV1DeliveryInUI: for a delivered value the UI shows the
// service account as the origin.
func TestV1DeliveryInUI(t *testing.T) {
	f := v1WriteSetup(t)
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", `{"type":"it_system","attrs":{"environment":"acceptance"}}`, nil)
	// Monitoring (80) beats excel (50); the excel value stays visible, a manual entry (90) beats Monitoring
	send(t, f.h, f.deliver, "POST", "/api/v1/elements/bulk", `{"items":[{"key":"I-004","type":"it_system","attrs":{"os_and_version":"Windows Server 2022"}}]}`, nil)
	edit := asUser(t, f.h, f.r, "architektin", model.RoleArchitect)
	if rec := call(edit, "POST", "/api/manual/attr", `{"key":"I-004","attr":"os_and_version","value":"Windows Server 2019"}`, nil); rec.Code != 200 {
		t.Fatalf("manual entry: %d %s", rec.Code, rec.Body.String())
	}
	adm := asUser(t, f.h, f.r, "verwalter", model.RoleAdmin)
	var st StateView
	rec := call(adm, "GET", "/api/state", "", nil)
	json.Unmarshal(rec.Body.Bytes(), &st)
	for _, e := range st.Elements {
		if e.Key == "I-004" {
			if a := e.Attrs["environment"]; a.V != "acceptance" || a.Src != "Monitoring" || a.By != "monitoring (Dienstkonto)" || a.Via != model.ViaDelivery {
				t.Errorf("origin: %+v", a)
			}
			// from the file: route empty, the UI writes 'Import'
			if a := e.Attrs["name"]; a.Src != "excel" || a.Via != "" {
				t.Errorf("origin name: %+v", a)
			}
			// a losing delivered value carries the route as well
			if a := e.Attrs["os_and_version"]; len(a.Alt) != 2 || a.Alt[0].Via != model.ViaDelivery || a.Alt[1].Via != "" {
				t.Errorf("differing value: %+v", a)
			}
		}
	}
	// import log: bulk delivery as 'Delivery', file import as 'Import'
	if !slices.ContainsFunc(st.Imports, func(l ImportLogView) bool { return l.Kind == model.ViaDelivery && l.Source == "Monitoring" }) {
		t.Errorf("bulk delivery missing as delivery in the import log: %+v", st.Imports)
	}
}

// nullsIn looks for fields with null in a JSON response. Lists and objects
// are always present in /api/v1 (empty instead of null); null is only
// allowed for the named single fields.
func nullsIn(raw string, allowed ...string) []string {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return []string{"kein JSON: " + err.Error()}
	}
	var out []string
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				if c == nil && !slices.Contains(allowed, k) {
					out = append(out, path+"."+k)
				}
				walk(path+"."+k, c)
			}
		case []any:
			for i, c := range x {
				walk(fmt.Sprintf("%s[%d]", path, i), c)
			}
		}
	}
	walk("", v)
	return out
}

// TestV1ListsAlwaysPresent: programs need no case distinction.
// "changes" is present also for 'unchanged', "errors" in every error
// response, "reasons" on every element; nowhere null instead of a list.
func TestV1ListsAlwaysPresent(t *testing.T) {
	f := v1WriteSetup(t)
	put := `{"type":"it_system","attrs":{"os_and_version":"Windows Server 2022"}}`
	send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", put, nil)
	code, raw := send(t, f.h, f.deliver, "PUT", "/api/v1/elements/I-004", put, nil)
	if code != 200 || !strings.Contains(raw, `"status":"unchanged"`) || !strings.Contains(raw, `"changes":[]`) {
		t.Errorf("unchanged without empty list changes: %d %s", code, raw)
	}
	send(t, f.h, f.deliver, "PUT", "/api/v1/relations", `{"type":"runs_on","from":"I-004","to":"H-001"}`, nil)

	for _, c := range []struct{ key, method, path, body, must string }{
		{f.read, "GET", "/api/v1/whoami", "", ""},
		{f.read, "GET", "/api/v1/model", "", `"enum":[]`},
		{f.read, "GET", "/api/v1/elements?limit=500", "", `"reasons":{}`},
		{f.read, "GET", "/api/v1/elements/I-004?detail=origin", "", `"via":"delivery"`},
		{f.read, "GET", "/api/v1/relations?limit=500", "", ""},
		{f.read, "GET", "/api/v1/sources", "", ""},
		{f.read, "GET", "/api/v1/initiatives", "", ""},
		{f.read, "GET", "/api/v1/picture", "", `"changes":[]`},
		{f.read, "GET", "/api/v1/picture?mode=target&date=2030-01-01", "", ""},
		{f.read, "GET", "/api/v1/gaps", "", `"others":[]`},
		{f.read, "GET", "/api/v1/graph?key=I-004", "", ""},
		{f.read, "GET", "/api/v1/compare?to=2032-06-30", "", `"initiatives":[]`},
		{f.read, "GET", "/api/v1/compare?to=2026-11-07", "", `"closed":[]`},
		{f.read, "GET", "/api/v1/plans", "", `"items":[]`}, // the sample data has no plan states
		{f.read, "GET", "/api/v1/elements/GIBTESNICHT", "", `"errors":[]`},
		{f.deliver, "PUT", "/api/v1/elements/I-004", put, `"changes":[]`},
		{f.deliver, "PUT", "/api/v1/relations", `{"type":"runs_on","from":"I-004","to":"H-001"}`, `"changes":[]`},
		{f.deliver, "POST", "/api/v1/elements/bulk", `{"items":[{"key":"I-004","type":"it_system","attrs":{"os_and_version":"Windows Server 2022"}},{"key":"A-001","type":"application","attrs":{}}]}`, `"changes":[]`},
		{f.read, "GET", "/api/v1/imports", "", `"kind":"delivery"`},
		{f.deliver, "DELETE", "/api/v1/relations?type=runs_on&from=I-004&to=H-001", "", ""},
		{f.deliver, "PUT", "/api/v1/elements/I-004", `{"type":"it_system","attrs":{"Gibt es nicht":"x"}}`, `"errors":[]`},
	} {
		code, raw := send(t, f.h, c.key, c.method, c.path, c.body, nil)
		if code == 0 || raw == "" {
			t.Errorf("%s %s: no response", c.method, c.path)
			continue
		}
		if n := nullsIn(raw, "next"); len(n) > 0 {
			t.Errorf("%s %s: null instead of list at %v", c.method, c.path, n)
		}
		if c.must != "" && !strings.Contains(raw, c.must) {
			t.Errorf("%s %s: %s missing in %.300s", c.method, c.path, c.must, raw)
		}
	}
}
