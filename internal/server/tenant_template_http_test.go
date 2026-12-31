package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestTenantTemplatesHTTP: the system administrator makes a template only from
// a tenant in which they are administrator (unknown and foreign tenants get
// the same answer); the template holds the landscape, no names of members and
// no audit log; it is listed, a new tenant can be made from it, and it can be
// deleted; the steps stand in the system log and the making also in the log of
// the tenant.
func TestTenantTemplatesHTTP(t *testing.T) {
	m := newMultiSQLite(t)
	m.person(t, "sys", model.RoleAdmin, map[int64]string{1: model.RoleAdmin, 2: model.RoleArchitect})
	m.person(t, "konto-mit-geheimnis", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	ha, _ := m.login(t, "sys", 1)
	newElement(ha, "A-1", "Vorlagen-Landschaft")
	sys, _ := m.login(t, "sys", 0)

	var refused []string
	for _, body := range []string{`{"tenant":2,"name":"aus-b"}`, `{"tenant":99,"name":"aus-x"}`} {
		rec := call(sys, "POST", "/api/tenants/templates", body, nil)
		if rec.Code != 400 {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
		refused = append(refused, rec.Body.String())
	}
	if refused[0] != refused[1] {
		t.Errorf("foreign and unknown tenant answer differently: %v", refused)
	}
	if rec := call(sys, "POST", "/api/tenants/templates", `{"tenant":1,"name":"../x"}`, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"name"`) {
		t.Errorf("bad name: %d %s", rec.Code, rec.Body.String())
	}

	rec := call(sys, "POST", "/api/tenants/templates", `{"tenant":1,"name":"start-vorlage"}`, nil)
	var info store.TemplateInfo
	if json.Unmarshal(rec.Body.Bytes(), &info); rec.Code != 200 || info.Name != "start-vorlage.db" {
		t.Fatalf("make: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), m.dir) {
		t.Errorf("answer with a path: %s", rec.Body.String())
	}
	if rec := call(sys, "POST", "/api/tenants/templates", `{"tenant":1,"name":"start-vorlage"}`, nil); rec.Code != 400 {
		t.Errorf("same name again: %d", rec.Code)
	}
	raw, _ := os.ReadFile(filepath.Join(m.dir, store.TemplateDirName, "start-vorlage.db"))
	if !strings.Contains(string(raw), "Vorlagen-Landschaft") || strings.Contains(string(raw), "konto-mit-geheimnis") {
		t.Error("template without the landscape or with a member")
	}
	var list struct{ Templates []store.TemplateInfo }
	if rec := call(sys, "GET", "/api/tenants/templates", "", nil); json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Templates) != 1 {
		t.Errorf("list: %s", rec.Body.String())
	}
	// the logs name a template like the pages, without .db
	if as := auditActions(t, m.pool.Data(1)); countPrefix(as, "template_created||start-vorlage") != 1 || countPrefix(as, "template_created||start-vorlage.db") != 0 {
		t.Errorf("log of A: %v", as)
	}
	rec = call(sys, "POST", "/api/tenants", `{"name":"Aus Vorlage","template":"start-vorlage.db"}`, nil)
	var made TenantAdminView
	if json.Unmarshal(rec.Body.Bytes(), &made); rec.Code != 200 {
		t.Fatalf("tenant from the template: %d %s", rec.Code, rec.Body.String())
	}
	if err := m.pool.Data(made.ID).View(func(tx store.DataTx) error {
		e, err := tx.Element("A-1")
		if e == nil {
			t.Error("new tenant without the landscape of the template")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if rec := call(sys, "POST", "/api/tenants/templates/delete", `{"name":"../start-vorlage.db"}`, nil); rec.Code != 400 {
		t.Errorf("delete with a path: %d", rec.Code)
	}
	if rec := call(sys, "POST", "/api/tenants/templates/delete", `{"name":"start-vorlage.db"}`, nil); rec.Code != 200 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if len(m.pool.Templates()) != 0 {
		t.Error("template still there")
	}
	central := centralActions(t, m)
	if countPrefix(central, "template_created|Alpha") != 1 || countPrefix(central, "template_deleted|start-vorlage") != 1 || countPrefix(central, "template_deleted|start-vorlage.db") != 0 {
		t.Errorf("system log: %v", central)
	}
}
