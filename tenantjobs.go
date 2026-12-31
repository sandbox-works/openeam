package main

// Jobs of the multi-tenant mode: list tenants, create a tenant
// (empty or from a template in templates/), set or end a membership. They
// run only with -multi-tenant and work on the
// central file and answer plainly in the terminal (always
// German, like the other jobs). They may run while the server runs; a
// membership ended here takes effect with the next request (the server
// checks it on every request). Only a file that needs an upgrade first is
// never upgraded under a running server (lockForUpgrade).

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/server"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// tenantPoolSize is the most data files of tenants open at the same time ;
// more are opened as needed, the one unused longest is closed.
const tenantPoolSize = 64

// tenantJob says whether a tenant job is given.
func (c *config) tenantJob() bool {
	return c.tenantList || c.tenantCreate != "" || c.tenantMember != ""
}

// checkTenantJob checks the combination of the tenant options: one job,
// -template only with -tenant-create, -user and -role only (and both) with
// -tenant-member.
func checkTenantJob(c *config) error {
	if err := checkOneJob(c); err != nil {
		return err
	}
	switch {
	case !c.tenantJob() && (c.template != "" || c.user != "" || c.role != ""):
		return errors.New(startText("cli.tenant.options_alone"))
	case c.template != "" && c.tenantCreate == "":
		return errors.New(startText("cli.tenant.template_only_create"))
	case (c.user != "" || c.role != "") && c.tenantMember == "":
		return errors.New(startText("cli.tenant.user_only_member"))
	case c.tenantMember != "" && (c.user == "" || c.role == ""):
		return errors.New(startText("cli.tenant.member_needs"))
	}
	return nil
}

// runTenantJob runs the tenant job on the central file data and returns the
// exit code.
func runTenantJob(c *config, data string, out, errOut io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errOut, startText("cli.error", "error", err))
		return 1
	}
	if err := checkTenantJob(c); err != nil {
		fmt.Fprintln(errOut, startText("cli.start_aborted", "error", err))
		return 2
	}
	if !c.multiTenant { // never touch the file of a single installation
		fmt.Fprintln(errOut, startText("cli.start_aborted", "error", startText("cli.tenant.needs_multi_tenant")))
		return 2
	}
	if c.tenantList { // only reading: no new file, no upgrade, never a role
		central, err := store.OpenCentralReadOnly(data)
		if err != nil {
			return fail(inTenantsHint(data, err))
		}
		defer central.Close()
		return listTenants(central, out, fail)
	}
	dir := filepath.Dir(data)
	files := []string{data} // existing files the job opens for writing
	var n int64
	var tenantFile string
	if c.tenantMember != "" {
		var err error
		if n, err = strconv.ParseInt(strings.TrimSpace(c.tenantMember), 10, 64); err != nil || n <= 0 {
			return fail(errors.New(startText("cli.tenant.number_invalid", "value", c.tenantMember)))
		}
		if tenantFile, err = store.TenantPath(dir, n); err != nil {
			return fail(err)
		}
		files = append(files, tenantFile)
	}
	// before the first change, so that a job is done completely or not at all
	running, err := lockForUpgrade(data, files)
	if err != nil {
		return fail(err)
	}
	if running != nil {
		defer running.Close()
	}
	// like the start with -multi-tenant: a file of the single mode with a
	// landscape is refused, never turned into a central file
	central, err := openData(c, data)
	if err != nil {
		return fail(err)
	}
	defer central.Close()
	now := time.Now()
	switch {
	case c.tenantCreate != "":
		var t *model.Tenant
		var path string
		created := false // only a file made here is removed after an error
		err := store.AccountsOf(central).Update(func(tx store.AccountTx) (err error) {
			if t, err = accounts.CreateTenant(tx, "", c.tenantCreate, "", now); err != nil {
				return err
			}
			if path, err = store.TenantPath(dir, t.ID); err != nil {
				return err
			}
			if c.template == "" {
				if store.FileExists(path) {
					return errors.New(startText("cli.tenant.file_exists", "path", path))
				}
				r, err := store.OpenTenant(path, t.ID)
				if err != nil {
					return err
				}
				created = true
				return r.Close()
			}
			src, err := store.TemplatePath(dir, c.template)
			if err != nil {
				return err
			}
			if err := store.CopyTemplate(src, path, t.ID); err != nil {
				return err
			}
			created = true
			return nil
		})
		if err != nil {
			if created {
				os.Remove(path) // the tenant is not stored, its file must not stay
			}
			return fail(err)
		}
		if c.template != "" {
			fmt.Fprintln(out, startText("cli.tenant.created_from", "n", t.ID, "name", t.Name, "template", c.template, "path", path))
		} else {
			fmt.Fprintln(out, startText("cli.tenant.created", "n", t.ID, "name", t.Name, "path", path))
		}
		return 0
	default:
		role := strings.ToLower(strings.TrimSpace(c.role))
		var u *model.User
		if err := store.AccountsOf(central).Update(func(tx store.AccountTx) (err error) {
			u, err = accounts.SetMembership(tx, "", n, strings.ToLower(strings.TrimSpace(c.user)), role, "", now)
			return err
		}); err != nil {
			return fail(err)
		}
		// mirror in the data file at once (the running server reads the file)
		r, err := store.OpenTenant(tenantFile, n)
		if err != nil {
			return fail(err)
		}
		defer r.Close()
		if err := server.TenantMirror(central)(n, r); err != nil {
			return fail(err)
		}
		if role == accounts.RoleNone {
			fmt.Fprintln(out, startText("cli.tenant.member_ended", "n", n, "user", u.Username))
		} else {
			fmt.Fprintln(out, startText("cli.tenant.member_set", "n", n, "user", u.Username, "role", accounts.RoleLabel(lang.Default, role)))
		}
		return 0
	}
}

// lockForUpgrade takes the lock of the running program for the central file
// data if opening one of files would upgrade it, and returns nil if none
// needs that. While the server runs, the job then stops here: no file is
// changed and no backup is made. A file whose schema cannot be read counts
// like an old one, so that only a stopped program lets the job go on.
func lockForUpgrade(data string, files []string) (*store.RunLock, error) {
	for _, f := range files {
		old, err := store.NeedsUpgrade(f)
		if err == nil && !old {
			continue
		}
		running, lockErr := store.LockRunning(data)
		if errors.Is(lockErr, store.ErrRunning) && old {
			key := "cli.tenant.upgrade_central"
			if f != data {
				key = "cli.tenant.upgrade_tenant"
			}
			return nil, lang.WrapError(lockErr, key, "path", f)
		}
		return running, lockErr
	}
	return nil, nil
}

func listTenants(central store.Repository, out io.Writer, fail func(error) int) int {
	type row struct {
		t       *model.Tenant
		members int
	}
	var rows []row
	if err := store.AccountsOf(central).View(func(tx store.AccountTx) error {
		ts, err := tx.Tenants()
		for _, t := range ts {
			ms, err := tx.Members(t.ID)
			if err != nil {
				return err
			}
			rows = append(rows, row{t, len(ms)})
		}
		return err
	}); err != nil {
		return fail(err)
	}
	if len(rows) == 0 {
		fmt.Fprintln(out, startText("cli.tenant.none"))
		return 0
	}
	day := func(t time.Time) string { return t.Local().Format("2006-01-02") }
	for _, r := range rows {
		switch r.t.Status {
		case model.TenantDeleted: // name and memberships are gone; the number stays taken
			fmt.Fprintln(out, startText("cli.tenant.line_deleted", "id", r.t.ID, "date", day(r.t.DeletedAt)))
		case model.TenantArchived:
			fmt.Fprintln(out, startText("cli.tenant.line", "id", r.t.ID, "name", r.t.Name, "n", r.members)+"  "+
				startText("cli.tenant.status_archived", "date", day(r.t.ArchivedAt)))
		default:
			fmt.Fprintln(out, startText("cli.tenant.line", "id", r.t.ID, "name", r.t.Name, "n", r.members)+"  "+startText("cli.tenant.status_active"))
		}
	}
	return 0
}

// tenantsDir returns the folder of the data files next to the central file.
func tenantsDir(data string) string { return filepath.Join(filepath.Dir(data), store.TenantDirName) }

// checkMode refuses a start whose mode does not fit the data folder: a folder
// with tenants/ only with -multi-tenant. The other direction (a file of the
// single mode with a landscape as central file) refuses store.OpenCentral.
func checkMode(c *config, data string) error {
	if fi, err := os.Stat(tenantsDir(data)); err == nil && fi.IsDir() && !c.multiTenant {
		return errors.New(startText("cli.tenant.folder_without_mode", "dir", tenantsDir(data)))
	}
	return nil
}

// openData opens the database for the start after checkMode: the central
// file in multi-tenant mode (refused if it is a file of the single mode with
// a landscape), otherwise the file of the single mode (refused if it is a
// central file or a data file).
func openData(c *config, data string) (*store.SQLiteRepo, error) {
	if err := checkMode(c, data); err != nil {
		return nil, err
	}
	open := store.OpenSingle
	if c.multiTenant {
		open = store.OpenCentral
	}
	r, err := open(data)
	return r, inTenantsHint(data, err)
}

// inTenantsHint adds to an error about the file data, when data lies in the
// folder of the tenants, that -data expects the central file next to that
// folder. Other errors stay as they are.
func inTenantsHint(data string, err error) error {
	dir := filepath.Dir(data)
	if err == nil || dir != tenantsDir(dir) { // tenantsDir(dir): the folder of the tenants next to dir
		return err
	}
	return lang.WrapError(err, "cli.data_in_tenants", "central", filepath.Join(filepath.Dir(dir), store.DBFileName))
}
