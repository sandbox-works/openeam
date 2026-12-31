package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestMakeTemplate: a template made from a tenant holds its landscape and
// nothing of accounts, members, maintainers by account or the audit log, not
// even in free pages of the file; references to accounts point to the template
// account; a new tenant made from it works; names follow the rule, an existing
// template is never overwritten, a tenant without a file has none; delete
// takes only a template name.
func TestMakeTemplate(t *testing.T) {
	p, dir := sqlitePool(t, 2)
	now := time.Now()
	if err := p.Repo(1, func(r store.Repository) error {
		return store.SyncMirror(r, []*model.User{{ID: "u-zz", Username: "konto-zz-geheim", DisplayName: "Zora Zett-Geheim", Role: model.RoleAdmin, Active: true, CreatedAt: now}})
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.Data(1).Update(func(tx store.DataTx) error {
		if err := tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{
			model.AttrName: {{V: "Landschaft bleibt", Source: model.ManualSource, At: now, By: "u-zz"}},
		}}); err != nil {
			return err
		}
		if err := tx.SetMaintainers("A-1", []store.Maintainer{{Kind: "account", Ref: "u-zz", At: now, By: "u-zz"}}); err != nil {
			return err
		}
		return tx.AddAudit(model.AuditEntry{Time: now, UserID: "u-zz", Action: "element_created", Object: "A-1", Detail: "Protokoll-Geheimnis-42"})
	}); err != nil {
		t.Fatal(err)
	}

	info, err := p.MakeTemplate(1, "start-vorlage")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "start-vorlage.db" || info.Size == 0 {
		t.Errorf("info: %+v", info)
	}
	raw, err := os.ReadFile(filepath.Join(dir, store.TemplateDirName, info.Name))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"konto-zz-geheim", "Zora Zett-Geheim", "u-zz", "Protokoll-Geheimnis-42"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("template holds %q", secret)
		}
	}
	if !strings.Contains(string(raw), "Landschaft bleibt") {
		t.Error("template without the landscape")
	}
	if l := p.TemplateList(); len(l) != 1 || l[0].Name != "start-vorlage.db" || l[0].Size != info.Size {
		t.Errorf("list: %+v", l)
	}
	if es, _ := os.ReadDir(filepath.Join(dir, store.TemplateDirName)); len(es) != 1 {
		t.Errorf("left behind in templates: %v", es)
	}

	// a new tenant from it: the landscape with the template account
	if err := p.CreateFromTemplate(3, info.Name); err != nil {
		t.Fatal(err)
	}
	if err := p.Data(3).View(func(tx store.DataTx) error {
		e, err := tx.Element("A-1")
		if err != nil || e == nil || e.Attrs[model.AttrName][0].By != store.TemplateAccountID {
			t.Errorf("element in the new tenant: %+v %v", e, err)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := p.MakeTemplate(2, "start-vorlage"); !errors.Is(err, store.ErrTemplateExists) {
		t.Errorf("existing template overwritten: %v", err)
	}
	for _, bad := range []string{"", "../x", "Vorlage", "a b", "-x", "x.db", strings.Repeat("a", 41), "a/b"} {
		if _, err := p.MakeTemplate(2, bad); !errors.Is(err, store.ErrTemplateName) {
			t.Errorf("name %q: %v", bad, err)
		}
	}
	if _, err := p.MakeTemplate(7, "ohne-datei"); !errors.Is(err, store.ErrNoTenantFile) {
		t.Errorf("tenant without a file: %v", err)
	}
	for _, bad := range []string{"../start-vorlage.db", "fehlt.db", ""} {
		if err := p.DeleteTemplate(bad); err == nil {
			t.Errorf("deleted %q", bad)
		}
	}
	if err := p.DeleteTemplate("start-vorlage.db"); err != nil {
		t.Fatal(err)
	}
	if len(p.Templates()) != 0 {
		t.Error("template still there")
	}
	if !p.HasFile(3) {
		t.Error("the tenant made from the template went with it")
	}
}
