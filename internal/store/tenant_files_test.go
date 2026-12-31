package store_test

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestTenantPath: the file name comes only from the number, always below
// tenants/ and six digits long; numbers outside the range are refused.
func TestTenantPath(t *testing.T) {
	dir := t.TempDir()
	p, err := store.TenantPath(dir, 1)
	if err != nil || p != filepath.Join(dir, "tenants", "000001.db") {
		t.Errorf("tenant 1: %q %v", p, err)
	}
	if p, _ := store.TenantPath(dir, 999999); filepath.Base(p) != "999999.db" {
		t.Errorf("tenant 999999: %q", p)
	}
	for _, n := range []int64{0, -1, 1000000} {
		if p, err := store.TenantPath(dir, n); err == nil {
			t.Errorf("number %d accepted: %q", n, p)
		}
	}
}

// numberFile matches a format for a file named only after a number, such
// as "%06d.db" or "tenants/%d.db" (not "%s-%d.db" of the backups).
var numberFile = regexp.MustCompile(`(^|[/\\])%0?\d*[dv]\.db$`)

// backupFolder matches the format of the backup folder of a tenant
// ("tenant-%06d"); only TenantBackupDir builds it.
var backupFolder = regexp.MustCompile(`(^|[/\\])tenant-%`)

// TestTenantPathOnlyPlace: no program
// file outside TenantPath builds a path to a tenant file. The check reads
// the syntax (go/parser), not the text: a string literal with a path
// element "tenants" (also "tenants/…" or "x/tenants"), a format of a file
// named only after a number (such as "%06d.db") and the name TenantDirName are allowed only in
// TenantPath and in the declaration of TenantDirName; the folder itself
// (without a file name) also in tenantsDir of the start guard. Struct tags
// (json:"tenants") are no paths. Counter-check: the check finds the
// literal in TenantPath.
// apiRoute matches an HTTP route of the server, with or without method:
// "/api/tenants", "POST /api/tenants/rename". Such literals name endpoints,
// never files.
var apiRoute = regexp.MustCompile(`^(?:(?:GET|POST|PUT|DELETE|PATCH) )?/api/[a-z0-9/{}._-]*$`)

func TestTenantPathOnlyPlace(t *testing.T) {
	allowed := map[string]bool{ // file:function where the name may appear
		"internal/store/tenants.go:TenantPath":    true,
		"internal/store/tenants.go:TenantDirName": true, // the const declaration
		"tenantjobs.go:tenantsDir":                true, // the folder, for the start guard
		// the backup folder of a tenant: only its format, used by TenantBackupDir
		"internal/store/tenant_backup.go:tenantBackupFormat": true,
	}
	var found, inTenantPath []string
	for _, f := range testkit.ProgramFiles(t) {
		if !strings.HasSuffix(f, ".go") || strings.HasSuffix(f, "_test.go") {
			continue
		}
		f = filepath.ToSlash(f)
		file, err := parser.ParseFile(token.NewFileSet(), testkit.Path(t, f), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			where := ""
			switch d := d.(type) {
			case *ast.FuncDecl:
				where = d.Name.Name
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					if v, ok := sp.(*ast.ValueSpec); ok && len(v.Names) == 1 && (v.Names[0].Name == "TenantDirName" || v.Names[0].Name == "tenantBackupFormat") {
						where = v.Names[0].Name
					}
				}
			}
			tags := map[ast.Node]bool{}
			ast.Inspect(d, func(n ast.Node) bool {
				if fl, ok := n.(*ast.Field); ok && fl.Tag != nil {
					tags[fl.Tag] = true
				}
				hit := ""
				switch n := n.(type) {
				case *ast.BasicLit:
					if n.Kind != token.STRING || tags[n] {
						return true
					}
					v, err := strconv.Unquote(n.Value)
					if err != nil || apiRoute.MatchString(v) {
						return true // an HTTP route like "GET /api/tenants" is no file path
					}
					for _, el := range strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == '\\' }) {
						if strings.EqualFold(el, "tenants") {
							hit = "literal " + n.Value
						}
					}
					if numberFile.MatchString(v) || backupFolder.MatchString(v) {
						hit = "format " + n.Value
					}
				case *ast.Ident:
					if n.Name == "TenantDirName" {
						hit = "name TenantDirName"
					}
				}
				if hit == "" {
					return true
				}
				if f == "internal/store/tenants.go" && where == "TenantPath" {
					inTenantPath = append(inTenantPath, hit)
				}
				if !allowed[f+":"+where] {
					found = append(found, f+" ("+where+"): "+hit)
				}
				return true
			})
		}
	}
	for _, h := range found {
		t.Errorf("%s: a path to tenant files outside store.TenantPath; use TenantPath", h)
	}
	if len(inTenantPath) < 2 {
		t.Errorf("counter-check: the check does not see the path in TenantPath: %v", inTenantPath)
	}
}

// TestOpenRoles: a file is opened only in its role. A data file never as
// central file and the other way round, a data file only for its own
// tenant, neither of both in single mode; a single file with data does not
// become a central file.
func TestOpenRoles(t *testing.T) {
	dir := t.TempDir()
	central := filepath.Join(dir, "openeam.db")
	c, err := store.OpenCentral(central)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	t1, _ := store.TenantPath(dir, 1)
	d, err := store.OpenTenant(t1, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	for name, open := range map[string]func() (*store.SQLiteRepo, error){
		"data file as central file":   func() (*store.SQLiteRepo, error) { return store.OpenCentral(t1) },
		"data file of another tenant": func() (*store.SQLiteRepo, error) { return store.OpenTenant(t1, 2) },
		"data file in single mode":    func() (*store.SQLiteRepo, error) { return store.OpenSingle(t1) },
		"central file as data file":   func() (*store.SQLiteRepo, error) { return store.OpenTenant(central, 1) },
		"central file in single mode": func() (*store.SQLiteRepo, error) { return store.OpenSingle(central) },
	} {
		if r, err := open(); !errors.Is(err, store.ErrWrongRole) {
			t.Errorf("%s: %v", name, err)
			if r != nil {
				r.Close()
			}
		}
	}
	for _, again := range []func() (*store.SQLiteRepo, error){
		func() (*store.SQLiteRepo, error) { return store.OpenCentral(central) },
		func() (*store.SQLiteRepo, error) { return store.OpenTenant(t1, 1) },
	} {
		r, err := again()
		if err != nil {
			t.Fatalf("opening again: %v", err)
		}
		r.Close()
	}

	single := filepath.Join(t.TempDir(), "openeam.db")
	s, err := store.OpenSingle(single)
	if err != nil {
		t.Fatal(err)
	}
	testkit.Update(t, s, func(tx store.Tx) error {
		return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
	})
	s.Close()
	if r, err := store.OpenCentral(single); !errors.Is(err, store.ErrSingleHasData) {
		t.Errorf("single file with data as central file: %v", err)
		if r != nil {
			r.Close()
		}
	}
	if r, err := store.OpenSingle(single); err != nil {
		t.Errorf("single file again in single mode: %v", err)
	} else {
		r.Close()
	}
}

// jsonOpener opens tenant files as JSON files with their role, like
// OpenTenant does for SQLite.
func jsonOpener(path string, n int64) (store.Repository, error) {
	r := store.NewJSONRepo(path + ".json")
	return r, store.ClaimRole(r, model.FileTenant, n)
}

// TestTenantPool: at most limit files stay open; the one unused longest is
// closed first, never one with a running transaction; data survive closing and
// opening again; the mirror runs at every opening.
func TestTenantPool(t *testing.T) {
	for name, open := range map[string]func(string, int64) (store.Repository, error){
		"sqlite": store.OpenTenantRepo, "json": jsonOpener,
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			prepared := map[int64]int{}
			p := store.NewTenantFiles(t.TempDir(), 2, open, func(n int64, r store.Repository) error {
				mu.Lock()
				prepared[n]++
				mu.Unlock()
				return nil
			})
			defer p.Close()
			put := func(n int64, key string) {
				t.Helper()
				if err := p.Data(n).Update(func(tx store.DataTx) error {
					return tx.PutElement(&model.Element{Key: key, Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
				}); err != nil {
					t.Fatal(err)
				}
			}
			put(1, "A-1")
			put(2, "B-1")
			put(3, "C-1") // closes 1
			if got := p.OpenTenants(); len(got) != 2 || got[0] != 2 || got[1] != 3 {
				t.Errorf("open after three: %v, want [2 3]", got)
			}
			put(2, "B-2")
			put(1, "A-2") // opens 1 again, closes 3 (unused longest)
			if got := p.OpenTenants(); len(got) != 2 || got[0] != 1 || got[1] != 2 {
				t.Errorf("open: %v, want [1 2]", got)
			}
			if prepared[1] != 2 || prepared[3] != 1 {
				t.Errorf("mirror runs: %v", prepared)
			}
			if err := p.Data(1).View(func(tx store.DataTx) error {
				for _, k := range []string{"A-1", "A-2"} {
					if e, _ := tx.Element(k); e == nil {
						t.Errorf("%s lost after closing", k)
					}
				}
				if e, _ := tx.Element("B-1"); e != nil {
					t.Error("B-1 of tenant 2 in tenant 1")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			// a running transaction keeps its file open beyond the limit
			inside, done := make(chan struct{}), make(chan struct{})
			go p.Data(1).View(func(tx store.DataTx) error { close(inside); <-done; return nil })
			<-inside
			put(3, "C-2")
			put(4, "D-1")
			if !contains(p.OpenTenants(), 1) {
				t.Errorf("busy file closed: %v", p.OpenTenants())
			}
			close(done)
			deadline := time.Now().Add(2 * time.Second)
			for p.OpenCount() > 2 && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if p.OpenCount() != 2 {
				t.Errorf("after the transaction %d files open: %v", p.OpenCount(), p.OpenTenants())
			}
		})
	}
}

func contains(l []int64, n int64) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}

// TestSyncMirror: the members go into the data file without password hash;
// former members stay inactive, so that names in origin and audit log remain;
// nobody is deleted.
func TestSyncMirror(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	bothStores(t, func(t *testing.T, r store.Repository) {
		anna := &model.User{ID: "u1", Username: "anna", DisplayName: "Anna", Role: model.RoleArchitect, Active: true,
			PasswordHash: "secret-hash", CreatedAt: now, Language: "en", MustChangePassword: true}
		bob := &model.User{ID: "u2", Username: "bob", DisplayName: "Bob", Role: model.RoleReader, Active: true, PasswordHash: "h", CreatedAt: now}
		if err := store.SyncMirror(r, []*model.User{anna, bob}); err != nil {
			t.Fatal(err)
		}
		if err := store.SyncMirror(r, []*model.User{anna}); err != nil {
			t.Fatal(err)
		}
		testkit.View(t, r, func(tx store.Tx) error {
			us, _ := tx.Users()
			if len(us) != 2 {
				t.Fatalf("mirror: %d accounts", len(us))
			}
			for _, u := range us {
				if u.PasswordHash != "" || u.Language != "" || u.MustChangePassword {
					t.Errorf("mirror carries more than it may: %+v", u)
				}
			}
			if u, _ := tx.User("u1"); !u.Active || u.Role != model.RoleArchitect || u.DisplayName != "Anna" {
				t.Errorf("member: %+v", u)
			}
			if u, _ := tx.User("u2"); u.Active {
				t.Errorf("former member still active: %+v", u)
			}
			return nil
		})
	})
}

// TestCopyTemplate: a tenant from a template gets its landscape but nothing of
// its accounts: references point to the template account, the audit log is
// empty, no sessions or keys; the template stays as it is; a file that exists
// is never overwritten.
func TestCopyTemplate(t *testing.T) {
	dir := t.TempDir()
	tplDir := filepath.Join(dir, store.TemplateDirName)
	src := filepath.Join(tplDir, "nordwind.db")
	tpl, err := store.OpenSingle(src)
	if err != nil {
		t.Fatal(err)
	}
	testkit.FullImportInto(t, tpl)
	u := testkit.TestUser(t, tpl, "vorlage", model.RoleAdmin, "Vorlage-Passwort-2026")
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	testkit.Update(t, tpl, func(tx store.Tx) error {
		if err := tx.PutPlanState(&model.PlanState{ID: "p1", Name: "Plan", Date: "2027-01-01", CreatedAt: now, CreatedBy: u.ID}); err != nil {
			return err
		}
		if err := tx.SetMaintainers("A-001", []store.Maintainer{{Kind: store.MaintAccount, Ref: u.ID, At: now}}); err != nil {
			return err
		}
		return tx.AddAudit(model.AuditEntry{Time: now, UserID: u.ID, Action: "import", Object: "x"})
	})
	if _, err := tpl.DB.Exec(`UPDATE attribute_values SET changed_by = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	tpl.Close()
	before, _ := os.ReadFile(src)

	if _, err := store.TemplatePath(dir, "../openeam.db"); err == nil {
		t.Error("path as template name accepted")
	}
	p, err := store.TemplatePath(dir, "nordwind.db")
	if err != nil {
		t.Fatal(err)
	}
	dst, _ := store.TenantPath(dir, 3)
	if err := store.CopyTemplate(p, dst, 3); err != nil {
		t.Fatal(err)
	}
	if err := store.CopyTemplate(p, dst, 3); err == nil {
		t.Error("existing file overwritten")
	}
	if after, _ := os.ReadFile(src); !bytes.Equal(before, after) {
		t.Error("template changed")
	}
	r, err := store.OpenTenant(dst, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	testkit.View(t, r, func(tx store.Tx) error {
		if n, _ := tx.ElementCount(); n != 41 {
			t.Errorf("elements: %d", n)
		}
		us, _ := tx.Users()
		if len(us) != 1 || us[0].ID != store.TemplateAccountID || us[0].DisplayName != "Vorlage" || us[0].PasswordHash != "" {
			t.Errorf("accounts in the copy: %+v", us)
		}
		if au, _ := tx.Audit(); len(au) != 0 {
			t.Errorf("audit log of the template copied: %d", len(au))
		}
		ps, _ := tx.PlanStates()
		if len(ps) != 1 || ps[0].CreatedBy != store.TemplateAccountID {
			t.Errorf("plan state: %+v", ps)
		}
		if ms, _ := tx.Maintainers(); len(ms) != 0 {
			t.Errorf("maintainers by account copied: %v", ms)
		}
		return nil
	})
	var other int
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM attribute_values WHERE changed_by IS NOT NULL AND changed_by != 'template'`).Scan(&other); err != nil || other != 0 {
		t.Errorf("values with an account of the template: %d %v", other, err)
	}
}
