package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// job runs a tenant job and returns exit code and output.
func job(t *testing.T, c *config, data string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runTenantJob(c, data, &out, &errOut)
	return code, out.String() + errOut.String()
}

// TestTenantJobs: create empty and from a template, set and end a membership
// with the mirror written at once, list; wrong combinations and paths as
// template names are refused.
func TestTenantJobs(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, store.DBFileName)
	c, err := store.OpenCentral(data)
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestUser(t, c, "anna", model.RoleReader, "Anna-Passwort-2026")
	c.Close()
	tpl, err := store.OpenSingle(filepath.Join(dir, store.TemplateDirName, "nordwind.db"))
	if err != nil {
		t.Fatal(err)
	}
	testkit.FullImportInto(t, tpl)
	tpl.Close()

	if code, out := job(t, &config{multiTenant: true, tenantCreate: "Gruppe 1"}, data); code != 0 || !strings.Contains(out, "Mandant 1 „Gruppe 1“ angelegt") {
		t.Fatalf("create: %d %s", code, out)
	}
	if code, out := job(t, &config{multiTenant: true, tenantCreate: "Einzeln", template: "nordwind.db"}, data); code != 0 || !strings.Contains(out, "aus der Vorlage nordwind.db") {
		t.Fatalf("create from template: %d %s", code, out)
	}
	for _, bad := range []*config{
		{multiTenant: true, tenantCreate: "Gruppe 1"},                        // name taken
		{multiTenant: true, tenantCreate: "X", template: "../openeam.db"},    // path as template
		{multiTenant: true, tenantCreate: "Y", template: "fehlt.db"},         // missing template
		{multiTenant: true, tenantMember: "9", user: "anna", role: "reader"}, // unknown tenant
		{multiTenant: true, tenantMember: "1", user: "anna", role: "chef"},   // unknown role
	} {
		if code, out := job(t, bad, data); code != 1 {
			t.Errorf("%+v: %d %s", bad, code, out)
		}
	}
	for _, bad := range []*config{{multiTenant: true, template: "nordwind.db"}, {multiTenant: true, tenantMember: "1", user: "anna"}, {multiTenant: true, tenantList: true, tenantCreate: "Z"}, {multiTenant: true, tenantCreate: "Z", role: "reader"}} {
		if code, _ := job(t, bad, data); code != 2 {
			t.Errorf("%+v: code %d, want 2", bad, code)
		}
	}
	for _, n := range []int64{3, 4} { // the refused creations left no file and no tenant behind
		if p, _ := store.TenantPath(dir, n); store.FileExists(p) {
			t.Errorf("file of tenant %d left behind", n)
		}
	}
	p2, _ := store.TenantPath(dir, 2)
	r, err := store.OpenTenant(p2, 2)
	if err != nil {
		t.Fatal(err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if n, _ := tx.ElementCount(); n != 41 {
			t.Errorf("tenant from template: %d elements", n)
		}
		return nil
	})
	r.Close()

	if code, out := job(t, &config{multiTenant: true, tenantMember: "2", user: "Anna", role: "architect"}, data); code != 0 || !strings.Contains(out, "anna ist im Mandanten 2 jetzt Architekt") {
		t.Fatalf("member: %d %s", code, out)
	}
	mirror := func() *model.User {
		r, err := store.OpenTenant(p2, 2)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		var u *model.User
		testkit.View(t, r, func(tx store.Tx) (err error) { u, err = tx.UserByName("anna"); return err })
		return u
	}
	if u := mirror(); u == nil || !u.Active || u.Role != model.RoleArchitect || u.PasswordHash != "" {
		t.Errorf("mirror after the membership: %+v", u)
	}
	centralBefore, _ := os.ReadFile(data)
	if code, out := job(t, &config{multiTenant: true, tenantList: true}, data); code != 0 || !strings.Contains(out, "1  Gruppe 1  (0 Mitglieder)") || !strings.Contains(out, "2  Einzeln  (1 Mitglied)  aktiv") {
		t.Errorf("list: %d %s", code, out)
	}
	if after, _ := os.ReadFile(data); !bytes.Equal(after, centralBefore) {
		t.Error("-tenant-list changed the central file")
	}
	// archived and deleted tenants with their status, a deleted one without name
	r2, err := store.OpenSQLite(data)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local)
	testkit.Update(t, r2, func(tx store.Tx) error {
		if err := tx.SetTenantStatus(1, model.TenantArchived, day); err != nil {
			return err
		}
		return tx.SetTenantStatus(2, model.TenantDeleted, day)
	})
	r2.Close()
	if code, out := job(t, &config{multiTenant: true, tenantList: true}, data); code != 0 || !strings.Contains(out, "1  Gruppe 1  (0 Mitglieder)  archiviert seit 2026-03-04") ||
		!strings.Contains(out, "2  gelöscht am 2026-03-04") || strings.Contains(out, "Einzeln") {
		t.Errorf("list with status: %d %s", code, out)
	}
	if r2, err = store.OpenSQLite(data); err != nil {
		t.Fatal(err)
	}
	testkit.Update(t, r2, func(tx store.Tx) error {
		if err := tx.SetTenantStatus(1, model.TenantActive, day); err != nil {
			return err
		}
		return tx.SetTenantStatus(2, model.TenantActive, day)
	})
	r2.Close()
	if code, out := job(t, &config{multiTenant: true, tenantMember: "2", user: "anna", role: accounts.RoleNone}, data); code != 0 || !strings.Contains(out, "beendet") {
		t.Fatalf("end: %d %s", code, out)
	}
	if u := mirror(); u == nil || u.Active {
		t.Errorf("mirror after the end: %+v", u)
	}
}

// TestStartModeGuard: a folder with tenants/ starts only with -multi-tenant; a
// file of the single mode with a landscape does not become a central file; a
// central file does not start in single mode.
func TestStartModeGuard(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, store.DBFileName)
	single, err := openData(&config{}, data)
	if err != nil {
		t.Fatal(err)
	}
	testkit.FullImportInto(t, single)
	single.Close()
	if r, err := openData(&config{multiTenant: true}, data); !errors.Is(err, store.ErrSingleHasData) {
		t.Errorf("single file with landscape in multi-tenant mode: %v", err)
		if r != nil {
			r.Close()
		}
	}

	dir = t.TempDir()
	data = filepath.Join(dir, store.DBFileName)
	if code, out := job(t, &config{multiTenant: true, tenantCreate: "A"}, data); code != 0 {
		t.Fatal(out)
	}
	if _, err := openData(&config{}, data); err == nil || !strings.Contains(err.Error(), "-multi-tenant") {
		t.Errorf("folder with tenants without -multi-tenant: %v", err)
	}
	os.RemoveAll(filepath.Join(dir, store.TenantDirName))
	if r, err := openData(&config{}, data); !errors.Is(err, store.ErrWrongRole) {
		t.Errorf("central file in single mode: %v", err)
		if r != nil {
			r.Close()
		}
	}
	if r, err := openData(&config{multiTenant: true}, data); err != nil {
		t.Errorf("central file in multi-tenant mode: %v", err)
	} else {
		r.Close()
	}
}

// TestMultiTenantOption: -multi-tenant as switch and EA_MULTI_TENANT.
func TestMultiTenantOption(t *testing.T) {
	if c := parse(t, []string{"-multi-tenant"}, nil); !c.multiTenant {
		t.Error("-multi-tenant not set")
	}
	if c := parse(t, nil, []string{"EA_MULTI_TENANT=true"}); !c.multiTenant {
		t.Error("EA_MULTI_TENANT=true not set")
	}
	if c := parse(t, []string{"-multi-tenant=false"}, []string{"EA_MULTI_TENANT=true"}); c.multiTenant {
		t.Error("option does not go before the variable")
	}
	if c := parse(t, nil, nil); c.multiTenant {
		t.Error("multi-tenant mode by default")
	}
	if _, err := parseConfig(nil, []string{"EA_MULTI_TENANT=vielleicht"}, nil); err == nil {
		t.Error("invalid value accepted")
	}
}

// TestTenantJobsLeaveSingleFile: the tenant jobs run only with -multi-tenant.
// A file of the single mode stays byte for byte the same after every job
// without the option, after -tenant-list (read only, never a role) and, if it
// holds a landscape, after every job (the start guard); the single mode starts
// with it afterwards. -tenant-list never creates a file.
func TestTenantJobsLeaveSingleFile(t *testing.T) {
	jobs := []*config{{tenantList: true}, {tenantCreate: "Gruppe 1"}, {tenantCreate: "X", template: "fehlt.db"},
		{tenantMember: "1", user: "anna", role: "reader"}}
	for _, landscape := range []bool{false, true} {
		for _, multi := range []bool{false, true} {
			for _, j := range jobs {
				c := *j
				c.multiTenant = multi
				if multi && !landscape && !c.tenantList {
					continue // an empty single file becomes a central file, like at the start
				}
				data := filepath.Join(t.TempDir(), store.DBFileName)
				single, err := openData(&config{}, data)
				if err != nil {
					t.Fatal(err)
				}
				testkit.TestUser(t, single, "anna", model.RoleAdmin, "Anna-Passwort-2026")
				if landscape {
					testkit.FullImportInto(t, single)
				}
				single.Close()
				sum := func() [32]byte {
					b, err := os.ReadFile(data)
					if err != nil {
						t.Fatal(err)
					}
					return sha256.Sum256(b)
				}
				before := sum()
				code, out := job(t, &c, data)
				if code == 0 {
					t.Errorf("landscape %v, %+v: accepted: %s", landscape, c, out)
				}
				if !multi && !strings.Contains(out, "-multi-tenant") {
					t.Errorf("%+v: message without the option: %s", c, out)
				}
				if sum() != before {
					t.Errorf("landscape %v, %+v changed the file of the single mode", landscape, c)
				}
				if store.FileExists(filepath.Join(filepath.Dir(data), store.TenantDirName)) {
					t.Errorf("landscape %v, %+v made the folder tenants/", landscape, c)
				}
				if r, err := openData(&config{}, data); err != nil {
					t.Errorf("landscape %v, %+v: single mode does not start: %v", landscape, c, err)
				} else {
					r.Close()
				}
			}
		}
	}
	missing := filepath.Join(t.TempDir(), store.DBFileName)
	if code, _ := job(t, &config{tenantList: true, multiTenant: true}, missing); code == 0 || store.FileExists(missing) {
		t.Errorf("-tenant-list without a central file: code %d, file created %v", code, store.FileExists(missing))
	}
}

// TestDataInTenantsHint: -data with a file in the folder of the tenants is
// refused as before (store.ErrWrongRole), and the message names the central
// file to give instead, in both modes and for -tenant-list.
func TestDataInTenantsHint(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, store.DBFileName)
	if code, out := job(t, &config{multiTenant: true, tenantCreate: "Vertrieb"}, data); code != 0 {
		t.Fatalf("create: %d %s", code, out)
	}
	file := filepath.Join(dir, store.TenantDirName, "000001.db")
	for _, mt := range []bool{false, true} {
		r, err := openData(&config{multiTenant: mt}, file)
		if !errors.Is(err, store.ErrWrongRole) {
			if r != nil {
				r.Close()
			}
			t.Fatalf("multi-tenant %v: %v, expected the wrong role", mt, err)
		}
		if !strings.Contains(err.Error(), "-data erwartet die zentrale Datei, hier "+data) {
			t.Errorf("multi-tenant %v: %v", mt, err)
		}
	}
	if code, out := job(t, &config{multiTenant: true, tenantList: true}, file); code != 1 || !strings.Contains(out, data) {
		t.Errorf("list: %d %s", code, out)
	}
	if _, err := openData(&config{}, filepath.Join(t.TempDir(), "elsewhere", store.DBFileName)); err != nil {
		t.Fatal(err) // a new file elsewhere: no hint, no error
	}
}

// TestEmergencyNeedsStoppedProgram: -reset-password and -unlock run only while
// the program is stopped. With the lock of a running program they change
// nothing and say so (exit code 1); afterwards they work. The tenant jobs keep
// running while the server runs (a membership takes effect with the next
// request): -tenant-list and -tenant-member with the lock held.
func TestEmergencyNeedsStoppedProgram(t *testing.T) {
	for _, multi := range []bool{false, true} {
		dir := t.TempDir()
		data := filepath.Join(dir, store.DBFileName)
		open := store.OpenSingle
		if multi {
			open = store.OpenCentral
		}
		r, err := open(data)
		if err != nil {
			t.Fatal(err)
		}
		testkit.TestUser(t, r, "anna", model.RoleReader, "Anna-Passwort-2026")
		if multi {
			testkit.Update(t, r, func(tx store.Tx) error {
				_, err := accounts.CreateTenant(tx, "", "Alpha", "", testkit.Now)
				return err
			})
		}
		r.Close()
		sum := func() [32]byte {
			b, err := os.ReadFile(data)
			if err != nil {
				t.Fatal(err)
			}
			return sha256.Sum256(b)
		}
		run := func(c *config) (int, string) {
			var out, errOut bytes.Buffer
			code := runEmergency(c, data, &out, &errOut)
			return code, out.String() + errOut.String()
		}

		running, err := store.LockRunning(data) // the server runs
		if err != nil {
			t.Fatal(err)
		}
		before := sum()
		for _, c := range []*config{{multiTenant: multi, resetPassword: "anna"}, {multiTenant: multi, unlock: "anna"}} {
			if code, out := run(c); code != 1 || !strings.Contains(out, "läuft schon") || !strings.Contains(out, "beenden") {
				t.Errorf("multi %v, %+v with the server running: %d %q", multi, c, code, out)
			}
		}
		if sum() != before {
			t.Errorf("multi %v: the database changed while the server runs", multi)
		}
		if multi { // tenant jobs without a lock of their own
			if code, out := job(t, &config{multiTenant: true, tenantList: true}, data); code != 0 || !strings.Contains(out, "Alpha") {
				t.Errorf("-tenant-list with the server running: %d %s", code, out)
			}
			if code, out := job(t, &config{multiTenant: true, tenantMember: "1", user: "anna", role: "reader"}, data); code != 0 {
				t.Errorf("-tenant-member with the server running: %d %s", code, out)
			}
		}
		running.Close() // the server has stopped

		if code, out := run(&config{multiTenant: multi, unlock: "anna"}); code != 0 || !strings.Contains(out, "anna") {
			t.Errorf("multi %v, -unlock with the server stopped: %d %q", multi, code, out)
		}
		if code, out := run(&config{multiTenant: multi, resetPassword: "anna"}); code != 0 || !strings.Contains(out, "anna") {
			t.Errorf("multi %v, -reset-password with the server stopped: %d %q", multi, code, out)
		}
		if again, err := store.LockRunning(data); err != nil { // and the lock is free again afterwards
			t.Errorf("multi %v: lock not released: %v", multi, err)
		} else {
			again.Close()
		}
	}
}

// olderSchema takes the latest migration (14, state of a tenant) back in
// the file at path, as if an earlier version of the program had written it.
func olderSchema(t *testing.T, path string) {
	t.Helper()
	if store.LatestSchema() != 14 {
		t.Fatalf("schema %d: take back the new migration here", store.LatestSchema())
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{`ALTER TABLE tenants DROP COLUMN status`, `ALTER TABLE tenants DROP COLUMN generation`,
		`ALTER TABLE tenants DROP COLUMN archived_at`, `ALTER TABLE tenants DROP COLUMN deleted_at`, `DELETE FROM schema_migrations WHERE version = 14`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

// folderFiles returns the content of every file under dir by path, without
// the lock file of the running program.
func folderFiles(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(path, ".lock") {
			return err
		}
		b, err := os.ReadFile(path)
		out[path] = sha256.Sum256(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTenantJobsUpgradeOnlyStopped: a tenant job never upgrades a file
// under a running server, neither the central file nor the file of the
// tenant. It stops before the first change: exit code 1, a message that
// names the file, every file byte for byte the same, no backup. With the
// server stopped the same job upgrades (with a backup before) and runs.
// Without a needed upgrade the jobs run next to the server, and an old
// file of another tenant does not matter.
func TestTenantJobsUpgradeOnlyStopped(t *testing.T) {
	create := &config{multiTenant: true, tenantCreate: "Neu"}
	member := &config{multiTenant: true, tenantMember: "1", user: "anna", role: "architect"}
	base := t.TempDir() // made once, copied for each case (the account costs time)
	for _, name := range []string{"Alpha", "Beta"} {
		if code, out := job(t, &config{multiTenant: true, tenantCreate: name}, filepath.Join(base, store.DBFileName)); code != 0 {
			t.Fatal(out)
		}
	}
	r, err := store.OpenCentral(filepath.Join(base, store.DBFileName))
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestUser(t, r, "anna", model.RoleReader, "Anna-Passwort-2026")
	r.Close()
	for _, c := range []struct {
		name    string
		old     []string // files with the older schema
		job     *config
		refused string // file the message names while the server runs; "" = the job runs
	}{
		{"create, central file old", []string{"central"}, create, "central"},
		{"member, central file old", []string{"central"}, member, "central"},
		{"member, file of the tenant old", []string{"000001.db"}, member, "000001.db"},
		{"member, both old", []string{"central", "000001.db"}, member, "central"},
		{"create, all current", nil, create, ""},
		{"member, all current", nil, member, ""},
		{"create, file of a tenant old", []string{"000001.db"}, create, ""},
		{"member, file of another tenant old", []string{"000002.db"}, member, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(base)); err != nil {
				t.Fatal(err)
			}
			data := filepath.Join(dir, store.DBFileName)
			file := func(name string) string {
				if name == "central" {
					return data
				}
				return filepath.Join(dir, store.TenantDirName, name)
			}
			for _, name := range c.old {
				olderSchema(t, file(name))
			}
			before := folderFiles(t, dir)

			running, err := store.LockRunning(data) // the server runs
			if err != nil {
				t.Fatal(err)
			}
			code, out := job(t, c.job, data)
			if c.refused == "" {
				if code != 0 {
					t.Errorf("with the server running: %d %s", code, out)
				}
				running.Close()
				return
			}
			if code != 1 || !strings.Contains(out, file(c.refused)+" hat einen älteren Stand") || !strings.Contains(out, "beenden") {
				t.Errorf("with the server running: %d %s", code, out)
			}
			if after := folderFiles(t, dir); !maps.Equal(after, before) {
				t.Errorf("files changed or added with the server running:\n before %v\n after %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
			}
			running.Close() // the server has stopped

			if code, out := job(t, c.job, data); code != 0 {
				t.Fatalf("with the server stopped: %d %s", code, out)
			}
			for _, name := range c.old {
				if old, err := store.NeedsUpgrade(file(name)); err != nil || old {
					t.Errorf("%s not upgraded: %v %v", name, old, err)
				}
			}
			backups := 0
			for path := range folderFiles(t, dir) {
				if strings.HasPrefix(filepath.Base(path), "openeam-vor-schema-14-") {
					backups++
				}
			}
			if backups != len(c.old) {
				t.Errorf("%d backups before the upgrade, want %d", backups, len(c.old))
			}
			if again, err := store.LockRunning(data); err != nil {
				t.Errorf("lock not released: %v", err)
			} else {
				again.Close()
			}
		})
	}
}

// TestNeedsUpgrade: only an existing database with an older schema needs an
// upgrade; asking creates nothing and changes nothing.
func TestNeedsUpgrade(t *testing.T) {
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"current.db", "old.db"} {
		r, err := store.OpenCentral(path(name))
		if err != nil {
			t.Fatal(err)
		}
		r.Close()
	}
	olderSchema(t, path("old.db"))
	for name, text := range map[string]string{"empty.db": "", "foreign.db": strings.Repeat("no database ", 100)} {
		if err := os.WriteFile(path(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := folderFiles(t, dir)
	for name, want := range map[string]bool{"missing.db": false, "empty.db": false, "current.db": false, "old.db": true} {
		if got, err := store.NeedsUpgrade(path(name)); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", name, got, err, want)
		}
	}
	if _, err := store.NeedsUpgrade(path("foreign.db")); err == nil {
		t.Error("a file that is no database: no error")
	}
	if !maps.Equal(folderFiles(t, dir), before) {
		t.Error("asking changed or created a file")
	}
}
