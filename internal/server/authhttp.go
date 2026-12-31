package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Login in the HTTP server: session check before
// every endpoint, rights per endpoint (routeRights), endpoints /api/auth/*,
// session cookie, protection against foreign sites (CSRF), security headers.
// There is no way to switch the check off.
// ---------------------------------------------------------------------------

// publicRoutes are reachable without login.
var publicRoutes = map[string]bool{
	"GET /api/auth/status": true,
	"POST /api/auth/setup": true,
	"POST /api/auth/login": true,
	"GET /api/texts":       true, // language file, also for the login page
	"GET /api/v1/health":   true, // status check without login
}

// routeRights maps each endpoint to the required right (pattern as in mux.HandleFunc).
// An endpoint under /api/ that is missing here is blocked for everyone; a test
// checks that every registered endpoint is listed.
var routeRights = map[string]accounts.Action{
	"GET /api/v1/whoami":               accounts.ActAPIRead,
	"GET /api/v1/model":                accounts.ActAPIRead,
	"GET /api/v1/elements":             accounts.ActAPIRead,
	"GET /api/v1/elements/{key}":       accounts.ActAPIRead,
	"GET /api/v1/relations":            accounts.ActAPIRead,
	"GET /api/v1/sources":              accounts.ActAPIRead,
	"GET /api/v1/initiatives":          accounts.ActAPIRead,
	"GET /api/v1/picture":              accounts.ActAPIRead,
	"GET /api/v1/gaps":                 accounts.ActAPIRead,
	"GET /api/v1/compare":              accounts.ActAPIRead,
	"GET /api/v1/plans":                accounts.ActAPIRead,
	"GET /api/v1/portfolio":            accounts.ActAPIRead,
	"GET /api/v1/graph":                accounts.ActAPIRead,
	"GET /api/v1/imports":              accounts.ActAPIRead,
	"GET /api/v1/openapi.json":         accounts.ActAPIRead,
	"POST /api/tokens/source-priority": accounts.ActSetPriority,
	"PUT /api/v1/elements/{key}":       accounts.ActAPIDeliver,
	"DELETE /api/v1/elements/{key}":    accounts.ActAPIDeliver,
	"PUT /api/v1/relations":            accounts.ActAPIDeliver,
	"DELETE /api/v1/relations":         accounts.ActAPIDeliver,
	"POST /api/v1/elements/bulk":       accounts.ActAPIDeliver,
	"POST /api/v1/imports":             accounts.ActAPIDeliver,

	"POST /api/auth/logout":     accounts.ActOwnPassword,
	"POST /api/auth/password":   accounts.ActOwnPassword,
	"POST /api/auth/language":   accounts.ActOwnPassword,
	"POST /api/auth/reset-note": accounts.ActOwnPassword,
	"POST /api/auth/tenant":     accounts.ActOwnPassword, // choice of the tenant (multi-tenant mode)

	"GET /api/state":     accounts.ActView,
	"GET /api/gaps":      accounts.ActView,
	"GET /api/compare":   accounts.ActView,
	"GET /api/portfolio": accounts.ActView,
	"GET /api/graph":     accounts.ActView,
	"GET /api/picture":   accounts.ActView,

	"GET /api/manual/suggest-key":        accounts.ActCreateElement,
	"POST /api/manual/element":           accounts.ActCreateElement,
	"POST /api/manual/element/delete":    accounts.ActDeleteElement,
	"POST /api/manual/attr":              accounts.ActEditElement,
	"POST /api/manual/discard":           accounts.ActEditElement,
	"POST /api/manual/dates":             accounts.ActEditElement,
	"POST /api/manual/dates/undo":        accounts.ActEditElement,
	"POST /api/manual/relation":          accounts.ActEditElement,
	"POST /api/manual/relation/delete":   accounts.ActEditElement,
	"POST /api/manual/priority":          accounts.ActSetPriority,
	"POST /api/manual/maintainers":       accounts.ActSetMaintainers,
	"POST /api/plans":                    accounts.ActEditPlans,
	"POST /api/plans/update":             accounts.ActEditPlans,
	"POST /api/plans/delete":             accounts.ActEditPlans,
	"GET /api/users/names":               accounts.ActSetMaintainers,
	"POST /api/import/upload":            accounts.ActImport,
	"GET /api/templates":                 accounts.ActImport,
	"POST /api/import/mapping":           accounts.ActImport,
	"POST /api/import/preview":           accounts.ActImport,
	"POST /api/import/commit":            accounts.ActImport,
	"POST /api/import/batch/preview":     accounts.ActImport,
	"POST /api/import/batch/commit":      accounts.ActImport,
	"POST /api/backup":                   accounts.ActBackup,
	"GET /api/export":                    accounts.ActExport,
	"POST /api/reset":                    accounts.ActReset,
	"GET /api/users":                     accounts.ActManageUsers,
	"POST /api/users":                    accounts.ActManageUsers,
	"POST /api/users/update":             accounts.ActManageUsers,
	"GET /api/service-accounts":          accounts.ActManageUsers,
	"POST /api/service-accounts":         accounts.ActManageUsers,
	"POST /api/service-accounts/update":  accounts.ActManageUsers,
	"POST /api/tokens":                   accounts.ActManageUsers,
	"POST /api/tokens/update":            accounts.ActManageUsers,
	"GET /api/tenants":                   accounts.ActManageUsers, // multi-tenant administration
	"GET /api/tenants/backups":           accounts.ActManageUsers, // backups per tenant
	"GET /api/tenants/templates":         accounts.ActManageUsers, // templates
	"GET /api/tenants/archive-check":     accounts.ActManageUsers, // hint before archiving
	"POST /api/tenants/archive":          accounts.ActManageUsers, // archive, reactivate, delete
	"POST /api/tenants/reactivate":       accounts.ActManageUsers,
	"POST /api/tenants/delete":           accounts.ActManageUsers,
	"GET /api/system/audit":              accounts.ActManageUsers, // system log
	"POST /api/tenants/backup":           accounts.ActManageUsers,
	"POST /api/tenants/restore":          accounts.ActManageUsers,
	"POST /api/tenants/reset":            accounts.ActManageUsers, // reset of a tenant
	"POST /api/tenants/templates":        accounts.ActManageUsers, // templates
	"POST /api/tenants/templates/delete": accounts.ActManageUsers,
	"POST /api/tenants/export-all":       accounts.ActManageUsers,
	"POST /api/tenants":                  accounts.ActManageUsers,
	"POST /api/tenants/rename":           accounts.ActManageUsers,
	"GET /api/tenants/members":           accounts.ActManageUsers,
	"POST /api/tenants/members":          accounts.ActManageUsers,
	"POST /api/tenants/bulk/preview":     accounts.ActManageUsers,
	"POST /api/tenants/bulk":             accounts.ActManageUsers,
	"GET /api/audit":                     accounts.ActViewAudit,
}

// mustChangeRoutes lists everything allowed with an initial password. The
// status (GET /api/auth/status) is available without login anyway.
var mustChangeRoutes = map[string]bool{
	"POST /api/auth/password": true,
	"POST /api/auth/logout":   true,
}

const msgMustChange = "err.auth.must_change"

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxToken
)

// requestUser returns the logged-in account (nil on public endpoints).
func requestUser(r *http.Request) *model.User {
	u, _ := r.Context().Value(ctxUser).(*model.User)
	return u
}

// requestLang returns the language of the request for the UI: setting on the
// account, otherwise Accept-Language, otherwise German.
func requestLang(r *http.Request) string {
	acc := ""
	if u := requestUser(r); u != nil {
		acc = u.Language
	}
	return lang.Pick(acc, r.Header.Get("Accept-Language"))
}

// apiLang returns the language for /api/v1, from Accept-Language only: a
// program always gets the same response, no matter which account the key
// belongs to.
func apiLang(r *http.Request) string { return lang.Pick("", r.Header.Get("Accept-Language")) }

// actorOf returns the logged-in account of the request.
func actorOf(r *http.Request) accounts.Actor {
	a := accounts.Actor{Remote: remoteAddr(r), Now: time.Now()}
	if u := requestUser(r); u != nil {
		a.UserID = u.ID
	}
	return a
}

func requestToken(r *http.Request) string {
	t, _ := r.Context().Value(ctxToken).(string)
	return t
}

// remoteAddr returns the caller's address without port. Behind a proxy,
// withNetwork evaluates X-Forwarded-For.
func remoteAddr(r *http.Request) string {
	if info, ok := requestNet(r); ok { // behind the web server: sender from X-Forwarded-For (network.go)
		return info.client
	}
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

// cookieName uses the stricter prefix __Host- with HTTPS (Secure only, path /,
// no domain).
func cookieName(r *http.Request) string {
	if isSecure(r) {
		return "__Host-session"
	}
	return "session"
}

func sessionToken(r *http.Request) string {
	if c, err := r.Cookie(cookieName(r)); err == nil {
		return c.Value
	}
	return ""
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, now time.Time) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(r), Value: token, Path: "/", Expires: now.Add(accounts.SessionMax),
		HttpOnly: true, Secure: isSecure(r), SameSite: http.SameSiteStrictMode})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(r), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isSecure(r), SameSite: http.SameSiteStrictMode})
}

// withAuth checks session and right before every endpoint under /api/. The
// UI (static files without data) can be fetched without login.
func (sv *Server) withAuth(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			mux.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, apiV1Prefix) || r.URL.Path == "/api/v1" {
			sv.serveV1(w, r, mux)
			return
		}
		if hdr := r.Header.Get("Authorization"); len(hdr) > 7 && strings.EqualFold(hdr[:7], "Bearer ") { // keys are valid only under /api/v1
			writeJSON(w, 401, map[string]any{"error": lang.Tr(requestLang(r), "err.auth.token_not_here"), "login": true})
			return
		}
		_, pattern := mux.Handler(r)
		if publicRoutes[pattern] {
			mux.ServeHTTP(w, r)
			return
		}
		token := sessionToken(r)
		sa, err := sv.checkSession(token, time.Now())
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		u := sa.central
		if u == nil {
			if token != "" {
				clearSessionCookie(w, r)
			}
			writeJSON(w, 401, map[string]any{"error": lang.Tr(requestLang(r), "err.auth.login_needed"), "login": true})
			return
		}
		// from here on answers, also refusals, are in the language of the account
		r = r.WithContext(context.WithValue(r.Context(), ctxUser, u))
		if pattern == "" { // unknown path or wrong method: response of the mux (404/405)
			mux.ServeHTTP(w, r)
			return
		}
		if u.MustChangePassword && !mustChangeRoutes[pattern] {
			writeJSON(w, 403, map[string]any{"error": lang.Tr(requestLang(r), msgMustChange), "mustChange": true})
			return
		}
		central := u
		if sv.Multi() { // tenant from the session, membership checked in checkSession (tenanthttp.go)
			var ok bool
			if r, u, ok = sv.multiAuth(w, r, pattern, sa); !ok {
				return
			}
		} else if act, known := routeRights[pattern]; !known || !maintenance.AllowedRoute(u, act) { // maintainer: check per element in the handler (maintainers.go)
			failMsg(w, r, 403, "err.right.missing_role", "role", accounts.RoleArg(u.Role))
			return
		}
		ctx := context.WithValue(context.WithValue(context.WithValue(r.Context(), ctxUser, u), ctxToken, token), centralCtxKey{}, central)
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

// securityHeaders sets headers against embedding, MIME sniffing and foreign
// content. The UI loads nothing from outside and has no
// inline scripts or styles in the HTML.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		if isSecure(r) { // HSTS only via HTTPS, directly or via the web server
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// hashSlot limits concurrent password checks so that many
// login attempts do not overload the machine.
func (sv *Server) hashSlot() (release func(), ok bool) {
	select {
	case sv.slots <- struct{}{}:
		return func() { <-sv.slots }, true
	case <-time.After(2 * time.Second):
		return nil, false
	}
}

// AuthStatus is the response of GET /api/auth/status.
type AuthStatus struct {
	Setup  bool              `json:"setup"` // no account yet: setup needed
	User   *UserInfo         `json:"user"`  // logged in, otherwise null
	Rights []accounts.Action `json:"rights"`
	// Language: language of this request (account, otherwise browser,
	// otherwise German); Languages: all languages to choose from
	Language  string      `json:"language"`
	Languages []lang.Info `json:"languages"`
	// AccountLanguage: setting on the account, empty = no choice (then the
	// browser applies); for the switch in the header bar
	AccountLanguage string `json:"accountLanguage"`
	// Version: program version for the account bar, only when logged in
	Version string `json:"version,omitempty"`
	// Multi-tenant mode: the tenants of the account, the active one (null =
	// none chosen) and the last one (preselection); in single mode MultiTenant
	// is false and the rest empty
	MultiTenant bool                    `json:"multiTenant"`
	Tenants     []accounts.TenantChoice `json:"tenants,omitempty"`
	Tenant      *TenantView             `json:"tenant,omitempty"`
	LastTenant  int64                   `json:"lastTenant,omitempty"`
}

// UserInfo is an account without password hash, for API responses.
type UserInfo struct {
	Username           string `json:"username"`
	DisplayName        string `json:"displayName"`
	Role               string `json:"role"`
	RoleLabel          string `json:"roleLabel"`
	MustChangePassword bool   `json:"mustChangePassword"`
	// PasswordResetAt (multi-tenant mode): when the administration of the
	// program set the start password; empty if there is no note to show
	PasswordResetAt string `json:"passwordResetAt,omitempty"`
}

// userInfo returns the account for the header bar, role in the account's language.
func userInfo(u *model.User, r *http.Request) *UserInfo {
	lng := lang.Pick(u.Language, r.Header.Get("Accept-Language"))
	info := &UserInfo{Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, RoleLabel: accounts.RoleLabel(lng, u.Role),
		MustChangePassword: u.MustChangePassword}
	if !u.PasswordResetAt.IsZero() {
		info.PasswordResetAt = u.PasswordResetAt.Format(time.RFC3339)
	}
	return info
}

// authStatusOf builds the response of status, login and setup, always
// with the same structure. Language from account, browser, German; without an account (not
// logged in) the browser's language. Login and setup thus return
// the account's language at once, not that of the request without a session.
func (sv *Server) authStatusOf(u *model.User, r *http.Request) AuthStatus {
	st := AuthStatus{Rights: []accounts.Action{}, Languages: lang.Languages()}
	acc := ""
	if u != nil {
		st.User, st.Rights, st.Version = userInfo(u, r), rightsOf(u), sv.version()
		if lang.Known(u.Language) {
			acc = u.Language
		}
	}
	st.AccountLanguage = acc
	st.Language = lang.Pick(acc, r.Header.Get("Accept-Language"))
	return st
}

// writeStatus answers with the status after login or setup; a new session
// has no tenant yet.
func (sv *Server) writeStatus(w http.ResponseWriter, r *http.Request, u *model.User, s *model.Session) {
	st := sv.authStatusOf(u, r)
	if sv.Multi() {
		if err := sv.tenantStatus(&st, u, s, r); err != nil {
			failErr(w, r, 500, err)
			return
		}
	}
	writeJSON(w, 200, st)
}

func rightsOf(u *model.User) []accounts.Action {
	out := []accounts.Action{}
	for _, a := range actionOrder {
		if accounts.Allowed(u, a, nil) {
			out = append(out, a)
		}
	}
	return out
}

var actionOrder = []accounts.Action{accounts.ActView, accounts.ActOwnPassword, accounts.ActEditElement, accounts.ActCreateElement, accounts.ActDeleteElement, accounts.ActImport,
	accounts.ActNewSourcePrio, accounts.ActSetPriority, accounts.ActBackup, accounts.ActReset, accounts.ActManageUsers, accounts.ActViewAudit, accounts.ActViewServerInfo,
	accounts.ActAPIRead, accounts.ActAPIDeliver, accounts.ActSetMaintainers, accounts.ActEditPlans, accounts.ActExport, accounts.ActDecide}

// userWriteError answers a rejected input with 400 and field.
func userWriteError(w http.ResponseWriter, r *http.Request, err error) {
	var ue *model.UserError
	if errors.As(err, &ue) {
		writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		return
	}
	failErr(w, r, 500, err)
}

func (sv *Server) authRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		token := sessionToken(r)
		var u *model.User
		var s *model.Session
		setup := false
		err := sv.accounts().Update(func(tx store.AccountTx) error {
			n, err := tx.UserCount()
			if err != nil {
				return err
			}
			setup = n == 0
			u, s, err = accounts.SessionOf(tx, token, time.Now())
			return err
		})
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		st := sv.authStatusOf(u, r)
		st.Setup = setup
		if sv.Multi() {
			if err := sv.tenantStatus(&st, u, s, r); err != nil {
				failErr(w, r, 500, err)
				return
			}
		}
		writeJSON(w, 200, st)
	})

	// Language file for the UI: the same file as in the server, missing texts
	// in German. lang from the status, otherwise the browser's language.
	mux.HandleFunc("GET /api/texts", func(w http.ResponseWriter, r *http.Request) {
		lng := r.URL.Query().Get("lang")
		if !lang.Known(lng) {
			lng = requestLang(r)
		}
		writeJSON(w, 200, lang.TextsOf(lng))
	})

	mux.HandleFunc("POST /api/auth/setup", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"code"`
			accounts.NewUser
		}
		if !decode(w, r, &in) {
			return
		}
		release, ok := sv.hashSlot()
		if !ok {
			failMsg(w, r, 503, "err.server.busy")
			return
		}
		defer release()
		now := time.Now()
		var u *model.User
		var token string
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			sv.mu.Lock()
			code := sv.setupCode
			sv.mu.Unlock()
			if u, err = accounts.SetupFirstAdmin(tx, code, in.Code, in.NewUser, remoteAddr(r), now); err != nil {
				return err
			}
			token, err = accounts.NewSession(tx, u.ID, now)
			return err
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		sv.mu.Lock()
		sv.setupCode = "" // valid only once
		sv.mu.Unlock()
		setSessionCookie(w, r, token, now)
		sv.writeStatus(w, r, u, nil)
	})

	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if !decode(w, r, &in) {
			return
		}
		release, ok := sv.hashSlot()
		if !ok {
			failMsg(w, r, 503, "err.server.busy")
			return
		}
		defer release()
		now := time.Now()
		var res accounts.LoginResult
		if err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			res, err = accounts.Login(tx, in.Username, in.Password, remoteAddr(r), now)
			return err
		}); err != nil {
			failErr(w, r, 500, err)
			return
		}
		switch {
		case res.OK():
			setSessionCookie(w, r, res.Token, now)
			sv.writeStatus(w, r, res.User, nil)
		case !res.LockedUntil.IsZero():
			writeJSON(w, 429, map[string]string{"error": res.Message.In(requestLang(r))})
		default:
			writeJSON(w, 401, map[string]string{"error": res.Message.In(requestLang(r))})
		}
	})

	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if err := sv.accounts().Update(func(tx store.AccountTx) error {
			return accounts.Logout(tx, requestToken(r), remoteAddr(r), time.Now())
		}); err != nil {
			failErr(w, r, 500, err)
			return
		}
		clearSessionCookie(w, r)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	// POST /api/auth/language {"language": "en"}: choose one's own language;
	// empty = no choice (then browser, otherwise German).
	mux.HandleFunc("POST /api/auth/language", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Language string `json:"language"`
		}
		if !decode(w, r, &in) {
			return
		}
		u := requestUser(r)
		err := sv.accounts().Update(func(tx store.AccountTx) error { return accounts.SetOwnLanguage(tx, u.ID, in.Language) })
		var ue *model.UserError
		switch {
		case errors.As(err, &ue):
			writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), err), "field": ue.Field})
		case err != nil:
			failErr(w, r, 500, err)
		default:
			writeJSON(w, 200, map[string]string{"language": lang.Pick(in.Language, r.Header.Get("Accept-Language"))})
		}
	})

	// POST /api/auth/reset-note: the person has read the note about a start
	// password set by the administration of the program.
	mux.HandleFunc("POST /api/auth/reset-note", func(w http.ResponseWriter, r *http.Request) {
		if err := sv.accounts().Update(func(tx store.AccountTx) error { return accounts.ConfirmResetNote(tx, requestUser(r).ID) }); err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/auth/password", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Old string `json:"oldPassword"`
			New string `json:"newPassword"`
		}
		if !decode(w, r, &in) {
			return
		}
		release, ok := sv.hashSlot()
		if !ok {
			failMsg(w, r, 503, "err.server.busy")
			return
		}
		defer release()
		err := sv.accounts().Update(func(tx store.AccountTx) error {
			u, err := tx.User(requestUser(r).ID)
			if err != nil {
				return err
			}
			return accounts.ChangeOwnPassword(tx, u, in.Old, in.New, requestToken(r), remoteAddr(r), time.Now())
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// AccountView is an account for account management, without password hash.
type AccountView struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	RoleLabel   string `json:"roleLabel"`
	Active      bool   `json:"active"`
	CreatedAt   string `json:"createdAt"`
	LastLoginAt string `json:"lastLoginAt"` // empty: never logged in
	Self        bool   `json:"self"`
	// Tenants (multi-tenant mode): names of the tenants the account is a
	// member of, shown before a new start password
	Tenants []string `json:"tenants,omitempty"`
}

// accountView builds the view of an account; in multi-tenant mode its role is
// only the role on the account, SystemRoleNone or admin.
func (sv *Server) accountView(u *model.User, me *model.User, lng string) AccountView {
	v := AccountView{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, RoleLabel: accounts.RoleLabel(lng, u.Role),
		Active: u.Active, CreatedAt: u.CreatedAt.Format(time.RFC3339), Self: me != nil && u.ID == me.ID}
	if sv.Multi() {
		v.Role, v.RoleLabel = accounts.SystemRoleOf(u.Role), accounts.SystemRoleLabel(lng, u.Role)
	}
	if !u.LastLoginAt.IsZero() {
		v.LastLoginAt = u.LastLoginAt.Format(time.RFC3339)
	}
	return v
}

// PersonName is an entry of the name list for 'Maintaining accounts'.
type PersonName struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	RoleLabel string `json:"roleLabel"`
	Active    bool   `json:"active"`
}

// userAdminRoutes registers account management (administrators only, see routeRights).
func (sv *Server) userAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		out := []AccountView{}
		err := sv.accounts().View(func(tx store.AccountTx) error {
			us, err := tx.Users()
			for _, u := range us {
				if u.Kind != model.KindService { // service accounts are listed under /api/service-accounts
					v := sv.accountView(u, requestUser(r), requestLang(r))
					if sv.Multi() {
						cs, err := accounts.Choices(tx, u.ID)
						if err != nil {
							return err
						}
						v.Tenants = []string{}
						for _, c := range cs {
							v.Tenants = append(v.Tenants, c.Name)
						}
					}
					out = append(out, v)
				}
			}
			return err
		})
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, out)
	})

	// Name list of people for 'Maintaining accounts' (right maintainers_change,
	// so also for architects): only what the selection needs.
	mux.HandleFunc("GET /api/users/names", func(w http.ResponseWriter, r *http.Request) {
		out := []PersonName{}
		// from the data file: in multi-tenant mode the mirror of the members
		// with their role in the tenant, in single mode all accounts
		err := sv.data(r).View(func(tx store.DataTx) error {
			us, err := tx.Users()
			for _, u := range us {
				if u.Kind != model.KindService {
					out = append(out, PersonName{ID: u.ID, Name: accounts.DisplayName(requestLang(r), u), Username: u.Username,
						Role: u.Role, RoleLabel: accounts.RoleLabel(requestLang(r), u.Role), Active: u.Active})
				}
			}
			return err
		})
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, out)
	})

	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		var in accounts.NewUser
		if !decode(w, r, &in) {
			return
		}
		in.MultiTenant = sv.Multi()
		release, ok := sv.hashSlot()
		if !ok {
			failMsg(w, r, 503, "err.server.busy")
			return
		}
		defer release()
		var u *model.User
		var pw string
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			u, pw, err = accounts.AdminCreateUser(tx, requestUser(r), in, remoteAddr(r), time.Now())
			return err
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"user": sv.accountView(u, requestUser(r), requestLang(r)), "password": pw})
	})

	mux.HandleFunc("POST /api/users/update", func(w http.ResponseWriter, r *http.Request) {
		var in accounts.UserChange
		if !decode(w, r, &in) {
			return
		}
		in.MultiTenant = sv.Multi()
		release, ok := sv.hashSlot()
		if !ok {
			failMsg(w, r, 503, "err.server.busy")
			return
		}
		defer release()
		var pw, name string
		var tenants []accounts.TenantChoice
		now := time.Now()
		if in.MultiTenant && in.ResetPassword { // own transaction: a failed attempt stays stored
			var reject error
			if err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
				reject, err = accounts.ConfirmOwnPassword(tx, requestUser(r), in.AdminPassword, accounts.ConfirmStartPassword, remoteAddr(r), now)
				return err
			}); err != nil {
				failErr(w, r, 500, err)
				return
			}
			if reject != nil {
				userWriteError(w, r, reject)
				return
			}
			in.Confirmed = true
		}
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			if pw, err = accounts.AdminUpdateUser(tx, requestUser(r), in, remoteAddr(r), now); err != nil || pw == "" || !sv.Multi() {
				return err
			}
			u, err := tx.User(in.ID)
			if err != nil {
				return err
			}
			name = u.Username
			tenants, err = accounts.Choices(tx, in.ID)
			return err
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		sv.refreshAccount(in.ID) // display name and lock into the mirrors
		sv.noteResetInTenants(tenants, name, remoteAddr(r), now)
		writeJSON(w, 200, map[string]string{"password": pw})
	})
}

// noteResetInTenants writes a new start password set by the administration of
// the program into the audit log of every tenant the account belongs to: only
// this account, nothing about other tenants, and without the administrator,
// who is no member there. The central change is already stored; a log that
// cannot be written goes to the operations log.
func (sv *Server) noteResetInTenants(tenants []accounts.TenantChoice, name, remote string, now time.Time) {
	for _, t := range tenants {
		err := sv.tenantData(t.ID).Update(func(tx store.DataTx) error {
			return tx.AddAudit(accounts.AuditEntry(now, "", "start_password_reset", name,
				lang.NewMsg("audit.start_password_reset"), remote))
		})
		if err != nil {
			oplog.TenantAuditFailed.Log("tenant", t.ID, "error", err)
		}
	}
}

// PrepareSetup creates the setup code as long as there is no account. Empty if
// the setup is already done.
func (sv *Server) PrepareSetup() (string, error) {
	var n int
	if err := sv.accounts().View(func(tx store.AccountTx) (err error) { n, err = tx.UserCount(); return err }); err != nil {
		return "", err
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if n == 0 {
		sv.setupCode = accounts.NewSetupCode()
	}
	return sv.setupCode, nil
}

// keepPriority: whoever may not change existing priorities imports into an
// existing source with its previous priority. For a new source the given one
// applies.
func keepPriority(tx store.DataTx, u *model.User, source string, prio *int) error {
	if accounts.Allowed(u, accounts.ActSetPriority, nil) {
		return nil
	}
	ps, err := tx.Sources()
	if err != nil {
		return err
	}
	if p, ok := ps[model.Trim(source)]; ok {
		*prio = p
	}
	return nil
}

// ---------------------------------------------------------------------------
// Emergency access via the command line: while the program is stopped
// ---------------------------------------------------------------------------

// EmergencyResetPassword sets a new initial password, makes the account
// active again, ends its sessions and lifts lockouts of the name.
func EmergencyResetPassword(repo store.Repository, username string, now time.Time) (string, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	pw := accounts.ReadablePassword()
	err := store.AccountsOf(repo).Update(func(tx store.AccountTx) error {
		u, err := tx.UserByName(name)
		if err != nil {
			return err
		}
		if u == nil {
			return lang.NewError("cli.account_unknown", "name", name)
		}
		if u.Kind == model.KindService {
			return lang.NewError("cli.account_service", "name", name)
		}
		if u.PasswordHash, err = accounts.HashPassword(pw); err != nil {
			return err
		}
		u.Active = true
		u.MustChangePassword = true
		if err := tx.PutUser(u); err != nil {
			return err
		}
		if err := tx.DeleteUserSessions(u.ID); err != nil {
			return err
		}
		if err := tx.ClearLoginFailures(name); err != nil {
			return err
		}
		return tx.AddAudit(accounts.AuditEntry(now, u.ID, "emergency_password", name, lang.NewMsg("audit.emergency_password"),
			lang.T(lang.Default, "audit.remote.cli")))
	})
	if err != nil {
		return "", err
	}
	return pw, nil
}

// EmergencyUnlock only lifts the lockouts after failed attempts.
func EmergencyUnlock(repo store.Repository, username string, now time.Time) error {
	name := strings.ToLower(strings.TrimSpace(username))
	return store.AccountsOf(repo).Update(func(tx store.AccountTx) error {
		if err := tx.ClearLoginFailures(name); err != nil {
			return err
		}
		u, err := tx.UserByName(name)
		if err != nil {
			return err
		}
		uid := ""
		if u != nil {
			uid = u.ID
		}
		return tx.AddAudit(accounts.AuditEntry(now, uid, "emergency_unlock", name, lang.NewMsg("audit.emergency_unlock"),
			lang.T(lang.Default, "audit.remote.cli")))
	})
}
