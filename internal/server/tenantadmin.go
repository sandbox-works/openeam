package server

// Administration of the multi-tenant mode in the UI: tenants and their members
// for the administrator of the program (system right accounts_manage,
// systemRoutes). Only data of the central file; no endpoint here reads or
// shows the landscape of a tenant. In single mode every endpoint answers 400.

import (
	"errors"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// TenantAdminView is a tenant in GET /api/tenants: the central data and
// whether the pool has locked its file since the start (Locked; the list
// opens no file, so a damaged file not used since the start is not known).
type TenantAdminView struct {
	accounts.TenantOverview
	Locked bool `json:"locked"`
}

// TenantAdminPage is the answer of GET /api/tenants.
type TenantAdminPage struct {
	Tenants   []TenantAdminView `json:"tenants"`
	Templates []string          `json:"templates"`
}

// singleModeRefused answers 400 in single mode (the endpoints of the
// multi-tenant administration exist there, but do nothing).
func (sv *Server) singleModeRefused(w http.ResponseWriter, r *http.Request) bool {
	if sv.Multi() {
		return false
	}
	failMsg(w, r, 400, "err.tenant.single_mode")
	return true
}

func (sv *Server) tenantAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tenants", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var list []accounts.TenantOverview
		if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			list, err = accounts.TenantList(tx)
			return err
		}); err != nil {
			failErr(w, r, 500, err)
			return
		}
		page := TenantAdminPage{Tenants: []TenantAdminView{}, Templates: sv.tenants.Templates()}
		for _, t := range list {
			page.Tenants = append(page.Tenants, TenantAdminView{TenantOverview: t, Locked: sv.tenants.Broken(t.ID) != nil})
		}
		writeJSON(w, 200, page)
	})

	// Create a tenant, empty or from a template in templates/.
	mux.HandleFunc("POST /api/tenants", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Name     string `json:"name"`
			Template string `json:"template"`
		}
		if !decode(w, r, &in) {
			return
		}
		var t *model.Tenant
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			if t, err = accounts.CreateTenant(tx, requestUser(r).ID, in.Name, remoteAddr(r), time.Now()); err != nil {
				return err
			}
			if in.Template == "" {
				return sv.tenants.NoFileYet(t.ID)
			}
			if err := sv.tenants.CreateFromTemplate(t.ID, in.Template); err != nil {
				return model.Reject("template", "err.tenant.template_failed", "name", templateLabel(in.Template))
			}
			return nil
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		// open the file once: an empty tenant gets its file, both get the mirror
		if err := sv.tenants.Check(t.ID); err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, TenantAdminView{TenantOverview: accounts.TenantOverview{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt}})
	})

	mux.HandleFunc("POST /api/tenants/rename", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		if !decode(w, r, &in) {
			return
		}
		var t *model.Tenant
		if err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			t, err = accounts.RenameTenant(tx, requestUser(r).ID, in.ID, in.Name, remoteAddr(r), time.Now())
			return err
		}); err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"id": t.ID, "name": t.Name})
	})

	// Members of one tenant (?tenant=n): accounts with their role there.
	mux.HandleFunc("GET /api/tenants/members", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		n, _ := strconv.ParseInt(r.URL.Query().Get("tenant"), 10, 64)
		var out []accounts.MemberView
		if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			out, err = accounts.TenantMembers(tx, n, requestLang(r))
			return err
		}); err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"tenant": n, "members": out})
	})

	// Add a member, change the role in the tenant, or end the membership
	// (role "none"; ends the sessions of the account in this tenant at
	// once). The role on the account stays as it is.
	mux.HandleFunc("POST /api/tenants/members", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant   int64  `json:"tenant"`
			Username string `json:"username"`
			Role     string `json:"role"`
		}
		if !decode(w, r, &in) {
			return
		}
		now := time.Now()
		role := strings.ToLower(strings.TrimSpace(in.Role))
		var u *model.User
		if err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			u, err = accounts.SetMembership(tx, requestUser(r).ID, in.Tenant, strings.ToLower(strings.TrimSpace(in.Username)), role, remoteAddr(r), now)
			return err
		}); err != nil {
			userWriteError(w, r, err)
			return
		}
		sv.refreshMirror(in.Tenant)
		sv.noteMembersInTenant(in.Tenant, []memberNote{{u.DisplayName, role}}, remoteAddr(r), now)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// memberNote is a change of members for the log of a tenant: display
// name and new role there (RoleNone: membership ended).
type memberNote struct{ name, role string }

// noteMembersInTenant writes changes of members into the audit log of the
// tenant: display name and role there, nothing about other tenants, without
// the administrator of the program (no member there). The central change is
// already stored; a log that cannot be written goes to the operations log.
func (sv *Server) noteMembersInTenant(n int64, notes []memberNote, remote string, now time.Time) {
	err := sv.tenantData(n).Update(func(tx store.DataTx) error {
		for _, m := range notes {
			msg := lang.NewMsg("audit.tenant_member.set", "role", accounts.RoleArg(m.role))
			if m.role == accounts.RoleNone {
				msg = lang.NewMsg("audit.tenant_member.ended")
			}
			if err := tx.AddAudit(accounts.AuditEntry(now, "", "tenant_member", m.name, msg, remote)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		oplog.TenantAuditFailed.Log("tenant", n, "error", err)
	}
}

// BulkStartPassword is a start password in the answer of a bulk creation:
// shown once, never stored, never logged.
type BulkStartPassword struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

// BulkResult is the answer of POST /api/tenants/bulk: the plan as carried
// out and the start passwords of the new accounts.
type BulkResult struct {
	accounts.BulkPlan
	Passwords []BulkStartPassword `json:"passwords"`
}

// bulkInput is the body of both bulk endpoints.
type bulkInput struct {
	CSV           string `json:"csv"`
	Check         string `json:"check"`
	AllOrNothing  *bool  `json:"allOrNothing"` // default true
	AdminPassword string `json:"adminPassword"`
}

// bulkWorkers is the number of start passwords hashed at once: half of the
// processors, so that logins still get their turn.
func bulkWorkers() int { return max(1, runtime.GOMAXPROCS(0)/2) }

// bulkTable is the table of a bulk file with the line of each row.
type bulkTable struct {
	rows  [][]string
	lines []int
}

// readBulk reads the body of a bulk endpoint (with a limit) and the table
// in it; false if it has answered.
func readBulk(w http.ResponseWriter, r *http.Request) (bulkInput, bulkTable, bool) {
	var in bulkInput
	r.Body = http.MaxBytesReader(w, r.Body, 2*accounts.BulkMaxBytes+4096) // JSON escapes
	if !decode(w, r, &in) {
		return in, bulkTable{}, false
	}
	if len(in.CSV) > accounts.BulkMaxBytes {
		userWriteError(w, r, model.Reject("csv", "err.bulk.too_large", "mb", accounts.BulkMaxBytes>>20))
		return in, bulkTable{}, false
	}
	rows, lines, err := importer.ReadCSVLines([]byte(in.CSV))
	if err != nil {
		userWriteError(w, r, model.Reject("csv", "err.bulk.csv"))
		return in, bulkTable{}, false
	}
	return in, bulkTable{rows, lines}, true
}

func (sv *Server) bulkRoutes(mux *http.ServeMux) {
	// The plan of a bulk creation, nothing stored.
	mux.HandleFunc("POST /api/tenants/bulk/preview", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		_, table, ok := readBulk(w, r)
		if !ok {
			return
		}
		var plan *accounts.BulkPlan
		if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			plan, err = accounts.PlanBulk(tx, table.rows, table.lines, requestLang(r))
			return err
		}); err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, plan)
	})

	// Carry out the plan the preview showed (check value), confirmed with the
	// own password. Start passwords only in the answer.
	mux.HandleFunc("POST /api/tenants/bulk", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		in, table, ok := readBulk(w, r)
		if !ok {
			return
		}
		if in.Check == "" {
			failMsg(w, r, 400, "err.bulk.check_missing")
			return
		}
		admin, lng, remote, now := requestUser(r), requestLang(r), remoteAddr(r), time.Now()
		release, ok := sv.hashSlot()
		if !ok {
			failMsg(w, r, 503, "err.server.busy")
			return
		}
		var reject error
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) { // own transaction: a failed attempt stays stored
			reject, err = accounts.ConfirmOwnPassword(tx, admin, in.AdminPassword, accounts.ConfirmBulk, remote, now)
			return err
		})
		release()
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		if reject != nil {
			userWriteError(w, r, reject)
			return
		}
		var plan *accounts.BulkPlan
		if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			plan, err = accounts.PlanBulk(tx, table.rows, table.lines, lng)
			return err
		}); err != nil {
			userWriteError(w, r, err)
			return
		}
		if plan.Check != in.Check {
			failMsg(w, r, 409, "err.bulk.stale")
			return
		}
		if (in.AllOrNothing == nil || *in.AllOrNothing) && plan.Counts.Errors > 0 {
			failMsg(w, r, 400, "err.bulk.has_errors")
			return
		}
		if plan.Counts.Members == 0 {
			failMsg(w, r, 400, "err.bulk.nothing")
			return
		}
		pw, hashes, err := accounts.BulkPasswords(plan, bulkWorkers())
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		err = sv.accounts().Update(func(tx store.AccountTx) error {
			again, err := accounts.PlanBulk(tx, table.rows, table.lines, lng)
			if err != nil {
				return err
			}
			if again.Check != in.Check { // changed while the passwords were hashed
				return accounts.ErrBulkStale
			}
			plan = again
			return accounts.ApplyBulk(tx, admin.ID, plan, pw, hashes, remote, now)
		})
		if errors.Is(err, accounts.ErrBulkStale) {
			failMsg(w, r, 409, "err.bulk.stale")
			return
		}
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		res := BulkResult{BulkPlan: *plan, Passwords: []BulkStartPassword{}}
		perTenant := map[int64][]memberNote{}
		var order []int64
		for _, row := range plan.Rows {
			switch row.Action {
			case accounts.BulkCreate:
				res.Passwords = append(res.Passwords, BulkStartPassword{row.Username, row.DisplayName, pw[row.Username]})
				fallthrough
			case accounts.BulkMember, accounts.BulkRole:
				if perTenant[row.Tenant] == nil {
					order = append(order, row.Tenant)
				}
				perTenant[row.Tenant] = append(perTenant[row.Tenant], memberNote{row.DisplayName, row.Role})
			}
		}
		for _, n := range order {
			sv.refreshMirror(n)
			sv.noteMembersInTenant(n, perTenant[n], remote, now)
		}
		writeJSON(w, 200, res)
	})
}
