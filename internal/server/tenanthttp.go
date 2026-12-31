package server

// Multi-tenant mode in the server: every request carries at most one tenant,
// from the session or from the access key, never from request parameters.
// withAuth puts it into the context; sv.data(r) reads it only from there. The
// membership is checked on every request, so ending one takes effect at once.

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// TenantHeader is the check value the UI sends with every request: the
// number of the tenant it shows. If it differs from the active tenant of
// the session (switched in another tab), the server answers 409 without
// reading or writing.
const TenantHeader = "X-OpenEAM-Tenant"

type tenantCtxKey struct{}

// requestTenant returns the tenant of the request (0 = none, and always 0
// in single mode).
func requestTenant(r *http.Request) int64 {
	n, _ := r.Context().Value(tenantCtxKey{}).(int64)
	return n
}

func withTenant(r *http.Request, n int64) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), tenantCtxKey{}, n))
}

// NewMultiServer builds the server of the multi-tenant mode: the central
// file for accounts, sessions, keys and tenants, and the pool of the data
// files.
func NewMultiServer(central store.Repository, tenants *store.TenantFiles, proxies []netip.Prefix) *Server {
	return &Server{repo: central, tenants: tenants, proxies: proxies}
}

// Multi says whether the server runs in multi-tenant mode.
func (sv *Server) Multi() bool { return sv.tenants != nil }

// tenantData returns the landscape of tenant n (multi-tenant mode only;
// for system endpoints that act on the tenant of a key).
func (sv *Server) tenantData(n int64) store.DataStore {
	if n <= 0 {
		return noTenant{}
	}
	return sv.tenants.Data(n)
}

// archivedErr says whether err means that the tenant was archived or deleted
// (409 with its own text).
func archivedErr(err error) bool { return errors.Is(err, store.ErrTenantArchived) }

// writeArchived answers 409: the tenant of the session or of the request has
// been archived; the UI shows its own notice to reload.
func writeArchived(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 409, map[string]any{"error": lang.Tr(requestLang(r), "err.tenant.archived"), "tenantArchived": true})
}

// unavailableErr says whether err means that the data of the tenant cannot
// be used now (503 instead of an error with details).
func unavailableErr(err error) bool {
	return errors.Is(err, store.ErrTenantUnavailable) || errors.Is(err, store.ErrPoolClosed)
}

// errNoTenant: a landscape was asked for without an active tenant; withAuth
// prevents that, this is the guard behind it.
var errNoTenant = errors.New("server: no active tenant")

// noTenant is the landscape of a request without a tenant: every access
// fails.
type noTenant struct{}

func (noTenant) View(func(store.DataTx) error) error    { return errNoTenant }
func (noTenant) Update(func(store.DataTx) error) error  { return errNoTenant }
func (noTenant) Preview(func(store.DataTx) error) error { return errNoTenant }
func (noTenant) Location() string                       { return "" }

// systemRoutes are the endpoints of the whole installation in multi-tenant
// mode: account management with service accounts and keys, each with the right
// the central account needs there. Only the role stored on the account counts
// (central admin), never the role in a tenant; they need no active tenant. The
// right is that of routeRights except where systemRightDiffers says otherwise
// (the exception stands here, not as a rewrite in multiAuth).
var systemRoutes = map[string]accounts.Action{
	"GET /api/users":                     accounts.ActManageUsers,
	"POST /api/users":                    accounts.ActManageUsers,
	"POST /api/users/update":             accounts.ActManageUsers,
	"GET /api/service-accounts":          accounts.ActManageUsers,
	"POST /api/service-accounts":         accounts.ActManageUsers,
	"POST /api/service-accounts/update":  accounts.ActManageUsers,
	"POST /api/tokens":                   accounts.ActManageUsers,
	"POST /api/tokens/update":            accounts.ActManageUsers,
	"GET /api/tenants":                   accounts.ActManageUsers, // multi-tenant administration
	"POST /api/tenants":                  accounts.ActManageUsers,
	"POST /api/tenants/rename":           accounts.ActManageUsers,
	"GET /api/tenants/members":           accounts.ActManageUsers,
	"POST /api/tenants/members":          accounts.ActManageUsers,
	"POST /api/tenants/bulk/preview":     accounts.ActManageUsers,
	"POST /api/tenants/bulk":             accounts.ActManageUsers,
	"GET /api/tenants/backups":           accounts.ActManageUsers, // backups per tenant
	"POST /api/tenants/backup":           accounts.ActManageUsers,
	"POST /api/tenants/restore":          accounts.ActManageUsers,
	"POST /api/tenants/reset":            accounts.ActManageUsers, // reset of a tenant
	"GET /api/tenants/archive-check":     accounts.ActManageUsers, // hint before archiving
	"POST /api/tenants/archive":          accounts.ActManageUsers,
	"POST /api/tenants/reactivate":       accounts.ActManageUsers,
	"POST /api/tenants/delete":           accounts.ActManageUsers,
	"GET /api/tenants/templates":         accounts.ActManageUsers, // templates
	"GET /api/system/audit":              accounts.ActManageUsers, // system log
	"POST /api/tenants/templates":        accounts.ActManageUsers,
	"POST /api/tenants/templates/delete": accounts.ActManageUsers,
	"POST /api/tenants/export-all":       accounts.ActManageUsers,
	// single mode: priority_change (routeRights); here centrally the right to
	// manage keys, the role in the tenant of the key checks the handler
	// (accounts.KeysAllowedIn)
	"POST /api/tokens/source-priority": accounts.ActManageUsers,
}

// systemRightDiffers lists the system endpoints whose central right in
// multi-tenant mode differs from routeRights (checked by
// TestSystemRoutesRights).
var systemRightDiffers = map[string]bool{
	"POST /api/tokens/source-priority": true,
}

// tenantFreeRoutes need a login but no active tenant: own account and the
// choice of the tenant.
var tenantFreeRoutes = map[string]bool{
	"POST /api/auth/logout":     true,
	"POST /api/auth/password":   true,
	"POST /api/auth/language":   true,
	"POST /api/auth/tenant":     true,
	"POST /api/auth/reset-note": true,
	// the description of /api/v1 holds no data of a tenant (serveV1)
	specPattern: true,
}

// sessionTenant checks the active tenant of a session against the memberships
// (on every request): the account in its role there and the number; 0 and the
// account unchanged if there is no active tenant or the membership has ended
// (then the session forgets the tenant). An archived tenant gives 0 too, with
// archived true: the session keeps it, so that every window of the tenant is
// told why it cannot go on.
func sessionTenant(tx store.AccountTx, u *model.User, s *model.Session) (eff *model.User, n, gen int64, archived bool, err error) {
	if s == nil || s.TenantID == 0 {
		return u, 0, 0, false, nil
	}
	m, ok, err := accounts.Member(tx, u.ID, s.TenantID)
	if err != nil {
		return nil, 0, 0, false, err
	}
	if !ok {
		s.TenantID = 0
		return u, 0, 0, false, tx.PutSession(s)
	}
	if m.TenantStatus == model.TenantArchived {
		return u, 0, 0, true, nil
	}
	return accounts.InTenant(u, m.Role), s.TenantID, m.Generation, false, nil
}

// Answers of the check value X-OpenEAM-Tenant (staleTenant).
const (
	checkOK       = iota
	checkChanged  // another tenant than the one of the session
	checkReplaced // same tenant, but its data file was replaced since
)

// staleTenant compares the check value of a request with the active tenant and
// its generation (on a mismatch nothing is read or written). The value is
// "number.generation" (UI) or "number"; without a generation only the number
// counts. gen < 0 compares only the number (access keys: no session, no
// generation). It never chooses anything.
func staleTenant(r *http.Request, active, gen int64) int {
	v := r.Header.Get(TenantHeader)
	if v == "" {
		return checkOK
	}
	num, g, hasGen := strings.Cut(v, ".")
	if num != strconv.FormatInt(active, 10) {
		return checkChanged
	}
	if hasGen && gen >= 0 && g != strconv.FormatInt(gen, 10) {
		return checkReplaced
	}
	return checkOK
}

// sessionAuth is the result of checkSession: the central account of a valid
// session (nil without one), the account in its role in the active tenant
// (in the single mode the central account) and the active tenant (0 for
// none or in the single mode).
type sessionAuth struct {
	central, user *model.User
	session       *model.Session
	tenant        int64
	generation    int64 // of the active tenant (migration 14)
	archived      bool  // the tenant of the session is archived
}

// checkSession is the one check of a session for the UI (withAuth) and /api/v1
// (serveV1): the session by its token and, in multi-tenant mode, the
// membership in the active tenant, both in one transaction on every request.
// An empty token is no session.
func (sv *Server) checkSession(token string, now time.Time) (sessionAuth, error) {
	var a sessionAuth
	if token == "" {
		return a, nil
	}
	err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
		if a.central, a.session, err = accounts.SessionOf(tx, token, now); err != nil || a.central == nil {
			return err
		}
		a.user = a.central
		if sv.Multi() {
			a.user, a.tenant, a.generation, a.archived, err = sessionTenant(tx, a.central, a.session)
		}
		return err
	})
	return a, err
}

// multiAuth is the part of withAuth for the multi-tenant mode after
// checkSession: it decides with the central account (system endpoints) or
// with the role in the active tenant and returns the request with account
// and tenant in the context; false if it has answered already.
func (sv *Server) multiAuth(w http.ResponseWriter, r *http.Request, pattern string, sa sessionAuth) (*http.Request, *model.User, bool) {
	central, eff, n := sa.central, sa.user, sa.tenant
	if act, system := systemRoutes[pattern]; system {
		if !accounts.SystemAllowed(central, act) {
			failMsg(w, r, 403, "err.tenant.system_only")
			return nil, nil, false
		}
		return r, central, true
	}
	if tenantFreeRoutes[pattern] {
		return withTenant(r, n), eff, true
	}
	if sa.archived { // before everything else: the window of the tenant is told
		writeArchived(w, r)
		return nil, nil, false
	}
	if n == 0 { // before the check value: without a tenant the UI shows the choice
		writeJSON(w, 403, map[string]any{"error": lang.Tr(requestLang(r), "err.tenant.choose"), "chooseTenant": true})
		return nil, nil, false
	}
	switch staleTenant(r, n, sa.generation) {
	case checkChanged:
		writeJSON(w, 409, map[string]any{"error": lang.Tr(requestLang(r), "err.tenant.changed"), "tenantChanged": true})
		return nil, nil, false
	case checkReplaced:
		writeJSON(w, 409, map[string]any{"error": lang.Tr(requestLang(r), "err.tenant.replaced"), "tenantReplaced": true})
		return nil, nil, false
	}
	if err := sv.tenants.Check(n); archivedErr(err) { // archived since the check of the session
		writeArchived(w, r)
		return nil, nil, false
	} else if unavailableErr(err) {
		writeJSON(w, 503, map[string]any{"error": lang.Tr(requestLang(r), "err.store.tenant_unavailable"), "tenantUnavailable": true})
		return nil, nil, false
	}
	act, known := routeRights[pattern]
	if !known || accounts.SystemActions[act] || !maintenance.AllowedRoute(eff, act) {
		failMsg(w, r, 403, "err.right.missing_role", "role", accounts.RoleArg(eff.Role))
		return nil, nil, false
	}
	return withTenant(r, n), eff, true
}

// TenantView is the active tenant in /api/auth/status.
type TenantView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	RoleLabel string `json:"roleLabel"`
	// Generation of the data file (migration 14): part of the check value.
	Generation int64 `json:"generation"`
}

// tenantStatus adds the multi-tenant part to the status: memberships, the
// active tenant, the last one, and the rights: system rights from the
// account, the others from the role in the active tenant.
func (sv *Server) tenantStatus(st *AuthStatus, central *model.User, s *model.Session, r *http.Request) error {
	st.MultiTenant = true
	st.Tenants = []accounts.TenantChoice{}
	if central == nil {
		return nil
	}
	var eff *model.User
	var n, gen int64
	err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
		if st.Tenants, err = accounts.Choices(tx, central.ID); err != nil {
			return err
		}
		eff, n, gen, _, err = sessionTenant(tx, central, s) // archived: no tenant, the choice shows the others
		return err
	})
	if err != nil {
		return err
	}
	st.LastTenant = central.LastTenant
	lng := st.Language
	for i := range st.Tenants {
		st.Tenants[i].RoleLabel = accounts.RoleLabel(lng, st.Tenants[i].Role)
	}
	rights := []accounts.Action{}
	for _, a := range actionOrder {
		switch {
		case accounts.SystemActions[a]:
			if accounts.SystemAllowed(central, a) {
				rights = append(rights, a)
			}
		case a == accounts.ActOwnPassword:
			if accounts.Allowed(central, a, nil) {
				rights = append(rights, a)
			}
		case n != 0 && accounts.Allowed(eff, a, nil):
			rights = append(rights, a)
		}
	}
	st.Rights = rights
	if n != 0 {
		for _, c := range st.Tenants {
			if c.ID == n {
				st.Tenant = &TenantView{ID: c.ID, Name: c.Name, Role: c.Role, RoleLabel: accounts.RoleLabel(lng, c.Role), Generation: gen}
			}
		}
		st.User.Role, st.User.RoleLabel = eff.Role, accounts.RoleLabel(lng, eff.Role)
	} else if st.User != nil {
		// no tenant chosen: the role on the account
		st.User.Role, st.User.RoleLabel = accounts.SystemRoleOf(central.Role), accounts.SystemRoleLabel(lng, central.Role)
	}
	return nil
}

// tenantRoutes registers POST /api/auth/tenant {"tenant": n}: choose the
// active tenant of the session (only as a member); the answer is the new
// status. In single mode 400.
func (sv *Server) tenantRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/tenant", func(w http.ResponseWriter, r *http.Request) {
		if !sv.Multi() {
			failMsg(w, r, 400, "err.tenant.single_mode")
			return
		}
		var in struct {
			Tenant int64 `json:"tenant"`
		}
		if !decode(w, r, &in) {
			return
		}
		token := requestToken(r)
		central := requestCentral(r)
		var s *model.Session
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			if _, err = accounts.ChooseTenant(tx, token, central, in.Tenant, remoteAddr(r), time.Now()); err != nil {
				return err
			}
			s, err = tx.Session(accounts.TokenHash(token))
			return err
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		u, err := sv.reloadUser(central.ID)
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		st := sv.authStatusOf(u, r)
		if err := sv.tenantStatus(&st, u, s, r); err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, st)
	})
}

func (sv *Server) reloadUser(id string) (u *model.User, err error) {
	err = sv.accounts().View(func(tx store.AccountTx) (err error) {
		u, err = tx.User(id)
		return err
	})
	return u, err
}

type centralCtxKey struct{}

// requestCentral returns the account as stored centrally (its own role),
// requestUser the account in its role in the active tenant.
func requestCentral(r *http.Request) *model.User {
	if u, ok := r.Context().Value(centralCtxKey{}).(*model.User); ok {
		return u
	}
	return requestUser(r)
}

// failMirror lets a test fail writing the mirror of tenant n.
var failMirror func(n int64) error

// TenantMirror returns the preparation of a data file for the pool: the mirror
// of the members and of the service accounts with keys of the tenant, read
// from the central file.
func TenantMirror(central store.Repository) func(n int64, r store.Repository) error {
	return func(n int64, r store.Repository) error {
		if failMirror != nil {
			if err := failMirror(n); err != nil {
				return err
			}
		}
		var us []*model.User
		if err := store.AccountsOf(central).View(func(tx store.AccountTx) (err error) {
			us, err = accounts.MirrorMembers(tx, n)
			return err
		}); err != nil {
			return err
		}
		return store.SyncMirror(r, us)
	}
}
