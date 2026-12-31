package server

// Reset of a tenant and the templates for new tenants: only for the
// administration of the program (systemRoutes), 400 in single mode. Actions
// that destroy or replace data ask for the own password of the system
// administrator (accounts.ConfirmOwnPassword; a wrong one counts like a failed
// sign-in).

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ResetAnswer is the answer of POST /api/tenants/reset: the backup made
// before (no path), the template used ("" = empty) and the number of
// delivery keys of the tenant, whose sources have no priority any more
// until it is set again.
type ResetAnswer struct {
	Backup       store.TenantBackup `json:"backup"`
	Template     string             `json:"template"`
	DeliveryKeys int                `json:"deliveryKeys"`
}

// confirmed checks the own password of the system administrator in a
// transaction of its own (a failed attempt stays stored); false if it has
// answered already. action names the step for the system log
// (accounts.Confirm…).
func (sv *Server) confirmed(w http.ResponseWriter, r *http.Request, pw, action string) bool {
	var reject error
	if err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
		reject, err = accounts.ConfirmOwnPassword(tx, requestUser(r), pw, action, remoteAddr(r), time.Now())
		return err
	}); err != nil {
		failErr(w, r, 500, err)
		return false
	}
	if reject != nil {
		userWriteError(w, r, reject)
		return false
	}
	return true
}

// deliveryKeysOf counts the usable delivery keys of tenant n.
func (sv *Server) deliveryKeysOf(n int64, now time.Time) int {
	c := 0
	sv.accounts().View(func(tx store.AccountTx) error {
		ks, err := tx.Tokens()
		for _, k := range ks {
			if k.TenantID == n && k.Role == model.TokenDeliver && k.RevokedAt.IsZero() && k.ExpiresAt.After(now) {
				c++
			}
		}
		return err
	})
	return c
}

// tenantLifecycleRoutes registers the reset of a tenant.
func (sv *Server) tenantLifecycleRoutes(mux *http.ServeMux) {
	// Reset a tenant to empty or to a fresh copy of a template: own password
	// first; then a backup of the old file into the folder of the tenant (if
	// it fails, nothing is changed), the new file in its place, members and
	// keys stay, uploads of the tenant are dropped, open windows of the tenant
	// are told to reload (generation). The audit log of the tenant starts anew
	// with one entry; the system log has one too.
	mux.HandleFunc("POST /api/tenants/reset", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant        int64  `json:"tenant"`
			Template      string `json:"template"`
			AdminPassword string `json:"adminPassword"`
		}
		if !decode(w, r, &in) {
			return
		}
		if _, ok := sv.tenantIn(w, r, in.Tenant, model.TenantActive); !ok {
			return
		}
		if in.Template != "" && !sv.hasTemplate(in.Template) {
			userWriteError(w, r, model.Reject("template", "err.tenant.template_unknown", "name", templateLabel(in.Template)))
			return
		}
		if !sv.confirmed(w, r, in.AdminPassword, accounts.ConfirmReset) {
			return
		}
		done, ok := sv.startJob(in.Tenant)
		if !ok {
			jobBusy(w, r)
			return
		}
		defer done()
		t, ok := sv.tenantIn(w, r, in.Tenant, model.TenantActive) // archived meanwhile?
		if !ok {
			return
		}
		now := time.Now()
		res, err := sv.tenants.Reset(t.ID, in.Template, now, store.RestoreWait)
		if errors.Is(err, store.ErrResetBackup) { // nothing changed; the cause only in the log
			oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
			fail(w, 500, lang.Tr(requestLang(r), "err.tenant_reset.backup_failed"))
			return
		}
		if err != nil {
			backupFail(w, r, err)
			return
		}
		sv.uploadStore().dropTenant(t.ID)
		sv.tenantReplaced(t.ID)
		msg := lang.NewMsg("audit.tenant_reset_empty", "backup", res.Backup.Name)
		if in.Template != "" {
			msg = lang.NewMsg("audit.tenant_reset_template", "template", templateLabel(in.Template), "backup", res.Backup.Name)
		}
		sv.logInTenant(r, t.ID, "tenant_reset", t.Name, msg)
		sv.logCentral(r, "tenant_reset", t.Name, msg)
		writeJSON(w, 200, ResetAnswer{Backup: res.Backup, Template: in.Template, DeliveryKeys: sv.deliveryKeysOf(t.ID, now)})
	})
}

// templateLabel is the name of a template as people see it: its file name
// without the ending .db.
func templateLabel(file string) string { return strings.TrimSuffix(file, ".db") }

// hasTemplate says whether name is a template in the folder templates.
func (sv *Server) hasTemplate(name string) bool {
	for _, x := range sv.tenants.Templates() {
		if x == name {
			return true
		}
	}
	return false
}

// templateFail answers an error of the templates with a general text; the
// cause of a 500 goes to the operations log.
func templateFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrTemplateName):
		userWriteError(w, r, model.Reject("name", "err.template.name_invalid"))
	case errors.Is(err, store.ErrTemplateExists):
		userWriteError(w, r, model.Reject("name", "err.template.exists"))
	case errors.Is(err, store.ErrNoTenantFile):
		userWriteError(w, r, model.Reject("tenant", "err.template.no_file"))
	default:
		oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
		fail(w, 500, lang.Tr(requestLang(r), "err.template.failed"))
	}
}

// tenantTemplateRoutes registers the administration of the templates for new
// tenants: list, make from a tenant, delete. No upload.
func (sv *Server) tenantTemplateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tenants/templates", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		writeJSON(w, 200, map[string]any{"templates": sv.tenants.TemplateList()})
	})

	// Make a template from a tenant: only from a tenant in which the system
	// administrator is an administrator themselves (no landscape of a tenant
	// without membership); an unknown tenant and one without that role get the
	// same answer.
	mux.HandleFunc("POST /api/tenants/templates", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Tenant int64  `json:"tenant"`
			Name   string `json:"name"`
		}
		if !decode(w, r, &in) {
			return
		}
		var t *model.Tenant
		var role string
		if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			if t, err = tx.Tenant(in.Tenant); err != nil || t == nil {
				return err
			}
			role, _, err = accounts.MemberRole(tx, requestUser(r).ID, in.Tenant)
			return err
		}); err != nil {
			failErr(w, r, 500, err)
			return
		}
		if t == nil || role != model.RoleAdmin {
			userWriteError(w, r, model.Reject("tenant", "err.template.source_not_allowed"))
			return
		}
		done, ok := sv.startJob(t.ID)
		if !ok {
			jobBusy(w, r)
			return
		}
		defer done()
		if _, ok := sv.tenantIn(w, r, t.ID, model.TenantActive); !ok { // MemberRole saw it active; archived meanwhile?
			return
		}
		info, err := sv.tenants.MakeTemplate(t.ID, in.Name)
		if err != nil {
			templateFail(w, r, err)
			return
		}
		msg := lang.NewMsg("audit.template_created", "name", templateLabel(info.Name), "kb", kb(info.Size))
		sv.logInTenant(r, t.ID, "template_created", templateLabel(info.Name), msg)
		sv.logCentral(r, "template_created", t.Name, msg)
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("POST /api/tenants/templates/delete", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		var in struct {
			Name string `json:"name"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !sv.hasTemplate(in.Name) {
			userWriteError(w, r, model.Reject("name", "err.tenant.template_unknown", "name", templateLabel(in.Name)))
			return
		}
		if err := sv.tenants.DeleteTemplate(in.Name); err != nil {
			templateFail(w, r, err)
			return
		}
		sv.logCentral(r, "template_deleted", templateLabel(in.Name), lang.NewMsg("audit.template_deleted", "name", templateLabel(in.Name)))
		writeJSON(w, 200, map[string]any{"deleted": in.Name})
	})
}
