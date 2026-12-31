package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// API for other programs: base of /api/v1
//
// - Login with an access key in the header "Authorization: Bearer eak_…"
//   or, read only, with a person's session.
// - If a request carries a key, only the key counts; a cookie is then
//   ignored. Keys are valid only here, not at the endpoints of the
//   UI. A key in the URL is rejected.
// - For service accounts only the role of the key decides; the stored
//   role of the account never counts (allowed is false for them).
// - Errors in a form after RFC 9457 with a fixed code (problem).
// - Rate limit per key or account, in memory.
// ---------------------------------------------------------------------------

const (
	apiV1Prefix  = "/api/v1/"
	apiMaxBody   = 10 << 20 // bytes per request
	apiPageSize  = 100
	apiPageLimit = 1000
)

// Rate limits per minute and class. Tests lower them.
var apiRateLimits = map[string]int{rateRead: 600, rateWrite: 120, rateImport: 10}

// Classes of the rate limit; display text api.rate.<class>.
const (
	rateRead   = "read"
	rateWrite  = "write"
	rateImport = "import"
)

// apiRateClass is the class of a request for the rate limit. Import endpoints
// add themselves here once they exist.
var apiRateClass = map[string]string{}

func rateClassOf(pattern string, act accounts.Action) string {
	if c := apiRateClass[pattern]; c != "" {
		return c
	}
	if act == accounts.ActAPIDeliver {
		return rateWrite
	}
	return rateRead
}

// ---------------------------------------------------------------------------
// Error form (RFC 9457)
// ---------------------------------------------------------------------------

// Problem is an error response. code is the fixed, machine-readable part; detail
// is for people and may change. Never with a key or headers.
type Problem struct {
	Type       string        `json:"type"`
	Title      string        `json:"title"`
	Status     int           `json:"status"`
	Code       string        `json:"code"`
	Detail     string        `json:"detail"`
	Field      string        `json:"field,omitempty"`
	Errors     []ProblemItem `json:"errors"`               // rejected entries of a bulk delivery, otherwise empty
	MustChange bool          `json:"mustChange,omitempty"` // initial password, as in the UI
	logged     bool          // a 500 already in the operations log with its cause (apiError)
}

// ProblemItem is one rejected entry of a bulk delivery.
type ProblemItem struct {
	Index  int    `json:"index"`
	Key    string `json:"key,omitempty"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// writeProblem writes the error response; title in the language from
// Accept-Language.
func writeProblem(w http.ResponseWriter, r *http.Request, p Problem) {
	if p.Status >= 500 && !p.logged { // every 500 goes to the operations log
		oplog.APIError.Log("method", r.Method, "path", r.URL.Path, "status", p.Status, "error", lang.Tr(lang.Default, "log.problem", "code", p.Code, "detail", p.Detail))
	}
	p.Type = "about:blank"
	if p.Errors == nil {
		p.Errors = []ProblemItem{}
	}
	if p.Title == "" {
		if k := "api.problem." + strconv.Itoa(p.Status); lang.HasText(k) {
			p.Title = lang.T(apiLang(r), k)
		}
	}
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	if p.Status == 401 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="OpenEAM"`)
	}
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// problem writes an error response with a message from the language file.
func problem(w http.ResponseWriter, r *http.Request, status int, code, key string, kv ...any) {
	problemText(w, r, status, code, lang.Tr(apiLang(r), key, kv...))
}

// problemText writes an error response with a text that is already a display text.
func problemText(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	writeProblem(w, r, Problem{Status: status, Code: code, Detail: detail})
}

// apiError answers an application error: a rejected input
// with field (400), otherwise 500 without details; those go to the server log.
func apiError(w http.ResponseWriter, r *http.Request, err error) {
	var ue *model.UserError
	if errors.As(err, &ue) {
		writeProblem(w, r, Problem{Status: 400, Code: "invalid_value", Detail: lang.ErrorText(apiLang(r), ue), Field: ue.Field})
		return
	}
	if archivedErr(err) { // archived while the request ran
		problem(w, r, 409, "tenant_archived", "err.tenant.archived")
		return
	}
	if unavailableErr(err) { // data file of the tenant locked or the program ending
		writeProblem(w, r, Problem{Status: 503, Code: "tenant_unavailable", Detail: lang.Tr(apiLang(r), "err.store.tenant_unavailable"), logged: true})
		return
	}
	now := time.Now()
	oplog.APIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
	writeProblem(w, r, Problem{Status: 500, Code: "internal_error", Detail: lang.Tr(apiLang(r), "err.api.internal", "time", now.Format("02.01.2006 15:04:05")), logged: true})
}

// ---------------------------------------------------------------------------
// Rate limit
// ---------------------------------------------------------------------------

// rateWindow is the time in which a bucket fills up again completely; a bucket
// untouched for so long is full and is forgotten.
const rateWindow = time.Minute

// rateMaxKeys is the most buckets kept at a time; beyond it the bucket
// used longest ago makes room.
const rateMaxKeys = 20000

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateBucket
	swept   time.Time // last removal of expired buckets
	max     int       // most buckets; 0 = rateMaxKeys (tests lower it)
}

type rateBucket struct {
	tokens float64
	last   time.Time
}

// sweepLocked forgets the buckets untouched for a whole window: they would
// be full again, like a new one.
func (l *rateLimiter) sweepLocked(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) >= rateWindow {
			delete(l.buckets, k)
		}
	}
	l.swept = now
}

// allow is a bucket per key/account and class; it holds perMin requests and refills
// evenly over one minute. Returns the waiting time when full.
func (l *rateLimiter) allow(key string, perMin int, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = map[string]*rateBucket{}
	}
	if now.Sub(l.swept) >= rateWindow {
		l.sweepLocked(now)
	}
	rate := float64(perMin) / 60 // per second
	b := l.buckets[key]
	if b == nil {
		max := l.max
		if max <= 0 {
			max = rateMaxKeys
		}
		if len(l.buckets) >= max {
			l.sweepLocked(now)
		}
		if len(l.buckets) >= max { // still full: the bucket used longest ago goes
			var oldest string
			for k, x := range l.buckets {
				if oldest == "" || x.last.Before(l.buckets[oldest].last) {
					oldest = k
				}
			}
			delete(l.buckets, oldest)
		}
		b = &rateBucket{tokens: float64(perMin), last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(float64(perMin), b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / rate * float64(time.Second))
	return false, wait
}

// ---------------------------------------------------------------------------
// Login and rights for /api/v1
// ---------------------------------------------------------------------------

const ctxAPIToken ctxKey = 100

// requestAPIToken returns the checked key of the request, nil for sessions.
func requestAPIToken(r *http.Request) *accounts.TokenAuth {
	a, _ := r.Context().Value(ctxAPIToken).(*accounts.TokenAuth)
	return a
}

// apiAllowed returns the right of the request. For keys only the
// key role decides (with element type for deliveries), for people the role.
func apiAllowed(r *http.Request, act accounts.Action, typ string) bool {
	if a := requestAPIToken(r); a != nil {
		return accounts.TokenAllowed(a.Token, act, typ)
	}
	return accounts.Allowed(requestUser(r), act, nil)
}

// tokenInQuery reports parameters that look like a key.
func tokenInQuery(r *http.Request) bool {
	for k, vs := range r.URL.Query() {
		switch strings.ToLower(k) {
		case "token", "access_token", "api_key", "apikey", "schluessel", "schlüssel", "bearer": // not "key": the key (ID) of an element
			return true
		}
		for _, v := range vs {
			if strings.Contains(v, accounts.TokenPrefix) {
				return true
			}
		}
	}
	return false
}

func isV1Pattern(p string) bool {
	_, path, _ := strings.Cut(p, " ")
	return strings.HasPrefix(path, apiV1Prefix)
}

// serveV1 checks a request to /api/v1 and passes it on to the endpoint.
func (sv *Server) serveV1(w http.ResponseWriter, r *http.Request, mux *http.ServeMux) {
	if tokenInQuery(r) {
		problem(w, r, 400, "token_in_query", "err.api.token_in_query")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, apiMaxBody)
	now := time.Now()
	if _, p := mux.Handler(r); publicRoutes[p] { // status check: no login, own limit per sender
		if ok, wait := sv.limiter.allow("health:"+remoteAddr(r), healthLimit, now); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(wait.Seconds())))))
			problem(w, r, 429, "rate_limited", "err.api.rate_limited", "max", healthLimit, "class", lang.NewMsg("api.rate.health"))
			return
		}
		mux.ServeHTTP(w, r)
		return
	}
	var u *model.User
	var ta *accounts.TokenAuth
	var tenant int64 // multi-tenant mode: from the key or the session
	gen := int64(-1) // generation of the tenant of a session (keys: not compared)
	if hdr := r.Header.Get("Authorization"); hdr != "" {
		scheme, raw, _ := strings.Cut(hdr, " ")
		if !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
			problem(w, r, 401, "token_invalid", "err.api.bearer_expected")
			return
		}
		var rej *accounts.TokenReject
		if err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			ta, rej, err = accounts.AuthenticateToken(tx, strings.TrimSpace(raw), remoteAddr(r), now)
			return err
		}); err != nil {
			apiError(w, r, err)
			return
		}
		if rej != nil {
			if rej.RetryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rej.RetryAfter.Seconds()))))
			}
			problemText(w, r, rej.Status, rej.Code, rej.Message.In(apiLang(r)))
			return
		}
		u, tenant = ta.User, ta.Token.TenantID
	} else {
		token := sessionToken(r)
		sa, err := sv.checkSession(token, now) // membership checked on every request
		if err != nil {
			apiError(w, r, err)
			return
		}
		u, tenant, gen = sa.user, sa.tenant, sa.generation
		if sa.archived && u != nil && !u.MustChangePassword {
			problem(w, r, 409, "tenant_archived", "err.tenant.archived")
			return
		}
		if u == nil {
			msg := "err.api.token_missing"
			if token != "" { // a session was sent but has ended
				msg = "err.api.session_ended"
			}
			problem(w, r, 401, "token_missing", msg)
			return
		}
		if u.MustChangePassword {
			writeProblem(w, r, Problem{Status: 403, Code: "password_change_required", Detail: lang.Tr(apiLang(r), msgMustChange), MustChange: true})
			return
		}
	}
	_, pattern := mux.Handler(r)
	if !isV1Pattern(pattern) { // otherwise the path would fall through to the UI "GET /"
		var allow []string
		for _, m := range []string{"GET", "PUT", "POST", "DELETE", "PATCH"} {
			c := r.Clone(r.Context())
			c.Method = m
			if _, p := mux.Handler(c); isV1Pattern(p) {
				allow = append(allow, m)
			}
		}
		if len(allow) > 0 {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			problem(w, r, 405, "method_not_allowed", "err.api.method_not_allowed", "allowed", strings.Join(allow, ", "))
			return
		}
		problem(w, r, 404, "not_found", "err.api.endpoint_unknown")
		return
	}
	// the description holds no data of a tenant: every signed-in session
	// gets it, also without a chosen tenant (system administration), and no
	// tenant file is asked
	specOnly := tenantFreeRoutes[pattern]
	if sv.Multi() && !specOnly {
		if tenant == 0 {
			problem(w, r, 403, "tenant_missing", "err.tenant.choose")
			return
		}
		switch staleTenant(r, tenant, gen) {
		case checkChanged:
			problem(w, r, 409, "tenant_changed", "err.tenant.changed")
			return
		case checkReplaced:
			problem(w, r, 409, "tenant_replaced", "err.tenant.replaced")
			return
		}
		cerr := sv.tenants.Check(tenant)
		if archivedErr(cerr) {
			problem(w, r, 409, "tenant_archived", "err.tenant.archived")
			return
		}
		if unavailableErr(cerr) { // logged once by the pool, not per request
			writeProblem(w, r, Problem{Status: 503, Code: "tenant_unavailable", Detail: lang.Tr(apiLang(r), "err.store.tenant_unavailable"), logged: true})
			return
		}
		r = withTenant(r, tenant)
	}
	act, known := routeRights[pattern]
	ctx := context.WithValue(context.WithValue(r.Context(), ctxUser, u), ctxAPIToken, ta)
	r = r.WithContext(ctx)
	if !known || !specOnly && !apiAllowed(r, act, "") { // the description: every login (both key roles may read anyway)
		m := lang.NewMsg("err.right.missing_role", "role", accounts.RoleArg(u.Role))
		if ta != nil {
			m = lang.NewMsg("err.right.missing_token", "role", accounts.TokenRoleArg(ta.Token.Role))
		}
		problemText(w, r, 403, "forbidden", m.In(apiLang(r)))
		return
	}
	class := rateClassOf(pattern, act)
	key := "konto:" + u.ID + ":" + class
	if ta != nil {
		key = "schluessel:" + ta.Token.ID + ":" + class
	}
	if ok, wait := sv.limiter.allow(key, apiRateLimits[class], now); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(wait.Seconds())))))
		problem(w, r, 429, "rate_limited", "err.api.rate_limited", "max", apiRateLimits[class], "class", lang.NewMsg("api.rate."+class))
		return
	}
	mux.ServeHTTP(w, r)
}

// ---------------------------------------------------------------------------
// First endpoints: whoami, model
// ---------------------------------------------------------------------------

// APIHealth is the response of GET /api/v1/health: status and program version
// only, no data.
type APIHealth struct {
	Status  string `json:"status"`  // HealthOK or HealthError
	Version string `json:"version"` // program version
}

// Values of APIHealth.Status.
const (
	// HealthOK: the database answers.
	HealthOK = "ok"
	// HealthError: the reading transaction failed (status 503).
	HealthError = "error"
)

// healthLimit is the number of status checks per minute and sender.
const healthLimit = 60

// WhoAmI is the response of GET /api/v1/whoami.
type WhoAmI struct {
	Via     string            `json:"via"` // token (access key) or session
	Account WhoAmIAccount     `json:"account"`
	Token   *WhoAmIToken      `json:"token,omitempty"`
	Rights  []accounts.Action `json:"rights"`
	Version string            `json:"version"` // program version
}

// WhoAmIAccount is the account part of the whoami response.
type WhoAmIAccount struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Kind        string `json:"kind"`           // KindPerson or KindService
	Role        string `json:"role,omitempty"` // people only
}

// WhoAmIToken is the key part of the whoami response; missing for sessions.
type WhoAmIToken struct {
	ID        string   `json:"id"` // key prefix eak_…
	Label     string   `json:"label"`
	Role      string   `json:"role"`
	Source    string   `json:"source,omitempty"`
	Types     []string `json:"types"`
	Expires   string   `json:"expires"`   // last valid day
	DaysLeft  int      `json:"daysLeft"`  // days until expiry
	ExpiresAt string   `json:"expiresAt"` // end of validity, RFC 3339
}

// APIModel is the response of GET /api/v1/model (types, attributes, relationships).
type APIModel struct {
	Types    []model.TypeDef `json:"types"`
	RelTypes []APIRelType    `json:"relTypes"`
	RelAttrs []model.AttrDef `json:"relAttrs"`
}

// APIRelType is a relationship type with its allowed combinations. "*" means any
// type; sameType: source and target must be of the same type.
type APIRelType struct {
	Name         string          `json:"name"`
	Combinations []APIRelCombine `json:"combinations"`
	// Except is the first type in ExceptTypes; deprecated since 2.7.0,
	// kept for clients of 2.6.0 and earlier.
	Except string `json:"except,omitempty"`
	// ExceptTypes lists every type that may not be at either end (2.7.0).
	ExceptTypes []string `json:"exceptTypes,omitempty"`
}

// APIRelCombine is one allowed combination of source and target type.
type APIRelCombine struct {
	From     string `json:"from"`
	To       string `json:"to"`
	SameType bool   `json:"sameType,omitempty"`
}

func apiModel() APIModel {
	m := APIModel{Types: model.Types, RelAttrs: model.RelAttrs, RelTypes: []APIRelType{}}
	for _, rt := range model.RelTypes {
		t := APIRelType{Name: rt.Name, Combinations: []APIRelCombine{}, ExceptTypes: rt.Except}
		if len(rt.Except) > 0 {
			t.Except = rt.Except[0]
		}
		for _, s := range rt.Sig {
			if s == "same" {
				t.Combinations = append(t.Combinations, APIRelCombine{From: "*", To: "*", SameType: true})
				continue
			}
			from, to, _ := strings.Cut(s, ">")
			t.Combinations = append(t.Combinations, APIRelCombine{From: from, To: to})
		}
		m.RelTypes = append(m.RelTypes, t)
	}
	return m
}

func (sv *Server) apiV1Routes(mux *http.ServeMux) {
	// GET /api/v1/health: 200 if a reading transaction on the database works,
	// otherwise 503; the reason goes only to the log. In multi-tenant mode the
	// central file is checked (the request has no tenant); the answer says
	// nothing about tenants.
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		h := APIHealth{Status: HealthOK, Version: sv.version()}
		check := func() error {
			return sv.data(r).View(func(tx store.DataTx) error { _, err := tx.Sources(); return err })
		}
		if sv.Multi() {
			check = sv.centralHealthy
		}
		if err := check(); err != nil {
			oplog.HealthFailed.Log("error", err)
			h.Status = HealthError
			writeJSON(w, 503, h)
			return
		}
		writeJSON(w, 200, h)
	})
	mux.HandleFunc("GET /api/v1/whoami", func(w http.ResponseWriter, r *http.Request) {
		u := requestUser(r)
		out := WhoAmI{Via: model.ViaSession, Account: WhoAmIAccount{Username: u.Username, DisplayName: u.DisplayName, Kind: model.KindPerson, Role: u.Role},
			Rights: []accounts.Action{}, Version: sv.version()}
		if ta := requestAPIToken(r); ta != nil {
			k := ta.Token
			out.Via, out.Account.Kind, out.Account.Role = model.ViaToken, model.KindService, ""
			out.Token = &WhoAmIToken{ID: accounts.TokenPrefix + k.ID, Label: k.Label, Role: k.Role, Source: k.Source, Types: k.Types,
				Expires:   accounts.LastValidDay(k).In(time.Local).Format("2006-01-02"),
				DaysLeft:  int(time.Until(k.ExpiresAt).Hours() / 24),
				ExpiresAt: k.ExpiresAt.Format(time.RFC3339)}
		}
		for _, a := range []accounts.Action{accounts.ActAPIRead, accounts.ActAPIDeliver} {
			if apiAllowed(r, a, "") {
				out.Rights = append(out.Rights, a)
			}
		}
		writeJSON(w, 200, out)
	})

	mux.HandleFunc("GET /api/v1/model", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, apiModel())
	})

	sv.apiV1ReadRoutes(mux)
	sv.apiV1WriteRoutes(mux)
	sv.apiV1ImportRoutes(mux)
	sv.apiV1SpecRoutes(mux)
}

// ---------------------------------------------------------------------------
// Pages via a cursor
// ---------------------------------------------------------------------------

// pageParams reads limit (1 to 1000, default 100) and after (cursor from
// the previous response).
func pageParams(r *http.Request) (limit int, after string, err error) {
	limit = apiPageSize
	if s := r.URL.Query().Get("limit"); s != "" {
		n, e := strconv.Atoi(s)
		if e != nil || n < 1 || n > apiPageLimit {
			return 0, "", model.Reject("limit", "err.api.limit_range", "max", apiPageLimit)
		}
		limit = n
	}
	if s := r.URL.Query().Get("after"); s != "" {
		if after, err = decodeCursor(s); err != nil {
			return 0, "", model.Reject("after", "err.api.cursor_invalid")
		}
	}
	return limit, after, nil
}

// encodeCursor encodes the cursor, the last sort key, so that nobody relies on
// its form.
func encodeCursor(s string) string { return "c1." + base64.RawURLEncoding.EncodeToString([]byte(s)) }

func decodeCursor(s string) (string, error) {
	rest, ok := strings.CutPrefix(s, "c1.")
	if !ok {
		return "", errors.New("unbekannte Form")
	}
	b, err := base64.RawURLEncoding.DecodeString(rest)
	return string(b), err
}

// Page is one page of a list. next is missing on the last page.
type Page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next,omitempty"`
}

// pageOf cuts the entries after after out of a list sorted ascending
// by sortKey.
func pageOf[T any](all []T, sortKey func(T) string, after string, limit int) Page[T] {
	start := 0
	if after != "" {
		start = len(all)
		for i, x := range all {
			if sortKey(x) > after {
				start = i
				break
			}
		}
	}
	end := min(start+limit, len(all))
	p := Page[T]{Items: append([]T{}, all[start:end]...)}
	if end < len(all) && end > start {
		p.Next = encodeCursor(sortKey(all[end-1]))
	}
	return p
}

// readBody reads a JSON body into v. Too large: 413, not JSON: 415,
// malformed: 400. On false the response has already been written.
func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		problem(w, r, 415, "unsupported_media_type", "err.api.json_expected")
		return false
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			problem(w, r, 413, "payload_too_large", "err.api.too_large", "mb", apiMaxBody>>20)
			return false
		}
		problem(w, r, 400, "invalid_value", "err.api.json_invalid", "error", err)
		return false
	}
	return true
}

// keyGuard is the landscape of a request with an access key: every
// write checks the key once more right before it is saved, in the same
// transaction, so that revoking a key, locking its service account
// (emergency stop) or its expiry also stops writes that were running at
// that moment (401, nothing saved). Reads that are running finish.
// Multi-tenant mode: the central file is read inside the transaction of
// the tenant file (lock order tenant file, then central file, as for a new
// key); single mode: the same transaction.
// beforeKeyCheck lets a test hold a write with key id between its work
// and the second check of the key (nil in the program).
var beforeKeyCheck func(id string)

type keyGuard struct {
	store.DataStore
	sv *Server
	id string
}

func (g keyGuard) Update(fn func(tx store.DataTx) error) error {
	return g.DataStore.Update(func(tx store.DataTx) error {
		if err := fn(tx); err != nil {
			return err
		}
		if beforeKeyCheck != nil {
			beforeKeyCheck(g.id)
		}
		var rej *accounts.TokenReject
		var err error
		if g.sv.tenants == nil {
			at, ok := tx.(store.AccountTx)
			if !ok {
				return errors.New("server: single file without accounts")
			}
			rej, err = accounts.TokenStillUsable(at, g.id, time.Now())
		} else {
			err = g.sv.accounts().View(func(at store.AccountTx) (err error) {
				rej, err = accounts.TokenStillUsable(at, g.id, time.Now())
				return err
			})
		}
		if err != nil {
			return err
		}
		if rej != nil {
			return &apiStatus{Status: rej.Status, Code: rej.Code, M: rej.Message}
		}
		return nil
	})
}
