package server

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Management of service accounts and access keys in the UI
// (administrators only, via the right accounts_manage).
// These endpoints accept sessions only; keys cannot create
// keys.
// ---------------------------------------------------------------------------

// ServiceAccountView is a service account for the UI.
type ServiceAccountView struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Active      bool   `json:"active"`
	CreatedAt   string `json:"createdAt"`
	Tokens      int    `json:"tokens"` // neither revoked nor expired
}

// TokenView is a key for the UI, without hash and without secret.
type TokenView struct {
	ID            string   `json:"id"`
	Prefix        string   `json:"prefix"` // eak_<prefix>
	Label         string   `json:"label"`
	Role          string   `json:"role"`
	RoleLabel     string   `json:"roleLabel"`
	Source        string   `json:"source"`
	Types         []string `json:"types"`
	TypeLabels    string   `json:"typeLabels"`
	OwnerID       string   `json:"ownerId"`
	OwnerName     string   `json:"ownerName"`     // display name of the service account
	OwnerUsername string   `json:"ownerUsername"` // name of the service account
	Expires       string   `json:"expires"`       // last valid day, YYYY-MM-DD
	State         string   `json:"state"`
	CreatedAt     string   `json:"createdAt"`
	CreatedBy     string   `json:"createdBy"`
	RevokedAt     string   `json:"revokedAt"`
	RevokedBy     string   `json:"revokedBy"`
	LastUsedAt    string   `json:"lastUsedAt"`
	LastUsedFrom  string   `json:"lastUsedFrom"`
	// NoPriority: delivery key whose source has no priority (for example
	// after 'Delete all data'); it cannot deliver until a priority is set again
	NoPriority bool `json:"noPriority"`
	// Tenant: number of the tenant of the key (multi-tenant mode), else 0
	Tenant int64 `json:"tenant,omitempty"`
}

// TokenAdminPage is the response of GET /api/service-accounts.
type TokenAdminPage struct {
	Accounts []ServiceAccountView `json:"accounts"`
	Tokens   []TokenView          `json:"tokens"`
	// Sources with their priority: of the one file in single mode; in
	// multi-tenant mode empty, the sources are per tenant (Tenants)
	Sources map[string]int `json:"sources"`
	// Tenants (multi-tenant mode): the tenants where the account is
	// administrator, with their sources, for the choice of the tenant of a new
	// key; never other tenants. Empty list in multi-tenant mode without such a
	// tenant, null in single mode.
	Tenants        []TenantSources `json:"tenants"`
	Types          []TypeChoice    `json:"types"`
	DefaultExpires string          `json:"defaultExpires"` // suggestion: 12 months
	MaxExpires     string          `json:"maxExpires"`     // at most 24 months
	MinExpires     string          `json:"minExpires"`     // tomorrow at the earliest
}

// TenantSources is a tenant with the priorities of its sources.
type TenantSources struct {
	ID      int64          `json:"id"`
	Name    string         `json:"name"`
	Sources map[string]int `json:"sources"`
	// Keys: the account may create keys here (member with the role
	// administrator); only these tenants are offered for a new key
	Keys bool `json:"keys"`
}

// TypeChoice is an element type to choose from for a delivery key.
type TypeChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func rfc(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// tokenAdminPage builds the overview from the accounts, without the
// priorities of the sources (fillPriorities, outside the transaction: in
// single mode both are the same file with one connection).
func tokenAdminPage(tx store.AccountTx, now time.Time, lng string) (TokenAdminPage, error) {
	p := TokenAdminPage{Accounts: []ServiceAccountView{}, Tokens: []TokenView{}, Types: []TypeChoice{}}
	us, err := tx.Users()
	if err != nil {
		return p, err
	}
	byID := map[string]*model.User{}
	for _, u := range us {
		byID[u.ID] = u
	}
	names, err := accounts.UserNames(tx, lng)
	if err != nil {
		return p, err
	}
	ks, err := tx.Tokens()
	if err != nil {
		return p, err
	}
	for _, u := range us {
		if u.Kind != model.KindService {
			continue
		}
		n, err := accounts.UsableTokens(tx, u.ID, now)
		if err != nil {
			return p, err
		}
		p.Accounts = append(p.Accounts, ServiceAccountView{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
			Active: u.Active, CreatedAt: rfc(u.CreatedAt), Tokens: n})
	}
	for _, k := range ks {
		owner := byID[k.UserID]
		ownerName, ownerUser := k.UserID, k.UserID
		if owner != nil {
			ownerName, ownerUser = owner.DisplayName, owner.Username
		}
		v := TokenView{ID: k.ID, Tenant: k.TenantID, Prefix: accounts.TokenPrefix + k.ID, Label: k.Label, Role: k.Role, RoleLabel: accounts.TokenRoleLabel(lng, k.Role),
			Source: k.Source, Types: k.Types, TypeLabels: accounts.TypeLabels(lng, k.Types), OwnerID: k.UserID, OwnerName: ownerName, OwnerUsername: ownerUser,
			Expires: accounts.LastValidDay(k).In(time.Local).Format("2006-01-02"), State: accounts.TokenState(k, owner, now),
			CreatedAt: rfc(k.CreatedAt), CreatedBy: names[k.CreatedBy], RevokedAt: rfc(k.RevokedAt), RevokedBy: names[k.RevokedBy],
			LastUsedAt: rfc(k.LastUsedAt), LastUsedFrom: k.LastUsedFrom}
		p.Tokens = append(p.Tokens, v)
	}
	p.Sources = map[string]int{}
	for _, t := range model.Types {
		p.Types = append(p.Types, TypeChoice{ID: t.ID, Label: model.TypeLabel(lng, t.ID)})
	}
	today := now.In(time.Local)
	p.MinExpires = today.AddDate(0, 0, 1).Format("2006-01-02")
	p.DefaultExpires = today.AddDate(0, accounts.TokenDefaultMonths, 0).Format("2006-01-02")
	p.MaxExpires = today.AddDate(0, accounts.TokenMaxMonths, 0).Format("2006-01-02")
	return p, nil
}

func (sv *Server) tokenAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/service-accounts", func(w http.ResponseWriter, r *http.Request) {
		var p TokenAdminPage
		err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			p, err = tokenAdminPage(tx, time.Now(), requestLang(r))
			if err != nil || !sv.Multi() {
				return err
			}
			return limitToOwnTenants(tx, &p, requestCentral(r))
		})
		if err == nil {
			err = fillPriorities(&p, sv.sourcesOf)
		}
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, p)
	})

	mux.HandleFunc("POST /api/service-accounts", func(w http.ResponseWriter, r *http.Request) {
		var in accounts.NewServiceAccount
		if !decode(w, r, &in) {
			return
		}
		var u *model.User
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			u, err = accounts.CreateServiceAccount(tx, requestUser(r), in, remoteAddr(r), time.Now())
			return err
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]string{"id": u.ID, "username": u.Username})
	})

	mux.HandleFunc("POST /api/service-accounts/update", func(w http.ResponseWriter, r *http.Request) {
		var in accounts.ServiceChange
		if !decode(w, r, &in) {
			return
		}
		err := sv.accounts().Update(func(tx store.AccountTx) error {
			return accounts.UpdateServiceAccount(tx, requestUser(r), in, remoteAddr(r), time.Now())
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		sv.refreshAccount(in.ID) // display name and lock into the mirrors
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	// The key appears only in this one response.
	mux.HandleFunc("POST /api/tokens", func(w http.ResponseWriter, r *http.Request) {
		var in accounts.NewTokenRequest
		if !decode(w, r, &in) {
			return
		}
		var k *model.APIToken
		var full string
		var warning *lang.Msg
		var err error
		if sv.Multi() {
			k, full, warning, err = sv.createTenantToken(r, in)
		} else {
			in.Tenant = 0
			err = sv.joint(r).Update(func(tx store.Tx) (err error) {
				now := time.Now()
				if k, full, err = accounts.CreateAPIToken(tx, requestUser(r), in, remoteAddr(r), now); err != nil {
					return err
				}
				_, err = accounts.NoteExpiringTokens(tx, now) // if it expires soon, log it right away
				return err
			})
		}
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		out := map[string]string{"id": k.ID, "prefix": accounts.TokenPrefix + k.ID, "label": k.Label, "key": full}
		if warning != nil {
			out["warning"] = warning.In(requestLang(r))
		}
		writeJSON(w, 200, out)
	})

	mux.HandleFunc("POST /api/tokens/source-priority", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Source   string `json:"source"`
			Priority int    `json:"priority"`
			Tenant   int64  `json:"tenant"` // multi-tenant mode: tenant of the key
		}
		if !decode(w, r, &in) {
			return
		}
		var keys []*model.APIToken
		err := sv.accounts().View(func(tx store.AccountTx) (err error) {
			if sv.Multi() {
				if ok, err := accounts.KeysAllowedIn(tx, requestCentral(r), in.Tenant); err != nil || !ok {
					return cmp.Or(err, errKeyTenant)
				}
			}
			keys, err = tx.Tokens()
			return err
		})
		if err == nil {
			data := sv.data(r)
			if sv.Multi() {
				keys = slices.DeleteFunc(keys, func(k *model.APIToken) bool { return k.TenantID != in.Tenant })
				data = sv.tenantData(in.Tenant)
			}
			err = data.Update(func(tx store.DataTx) error {
				return setDeliverySourcePriority(keys, tx, in.Source, in.Priority, actorOf(r))
			})
		}
		sv.answerUpdate(w, r, err, func() any { return map[string]bool{"ok": true} })
	})

	mux.HandleFunc("POST /api/tokens/update", func(w http.ResponseWriter, r *http.Request) {
		var in accounts.TokenChange
		if !decode(w, r, &in) {
			return
		}
		err := sv.accounts().Update(func(tx store.AccountTx) error {
			now := time.Now()
			if sv.Multi() {
				// a key of a tenant where the account is not administrator
				// answers like an unknown key
				k, err := tx.Token(in.ID)
				if err != nil {
					return err
				}
				if k != nil {
					if ok, err := accounts.KeysAllowedIn(tx, requestCentral(r), k.TenantID); err != nil || !ok {
						return cmp.Or(err, errUnknownKey)
					}
				}
			}
			if err := accounts.UpdateAPIToken(tx, requestUser(r), in, remoteAddr(r), now); err != nil {
				return err
			}
			_, err := accounts.NoteExpiringTokens(tx, now)
			return err
		})
		if err != nil {
			userWriteError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// setDeliverySourcePriority sets the priority of the source of a
// delivery key again if it has none (for example after 'Delete all
// data'). This way does not change existing priorities.
func setDeliverySourcePriority(ks []*model.APIToken, tx store.DataTx, source string, p int, a accounts.Actor) error {
	source = model.Trim(source)
	if p < 1 || p > 100 {
		return model.Reject("priority", "err.priority.range")
	}
	if model.IsManualSource(source) {
		return model.Reject("source", "err.token.no_delivery_manual", "source", model.SourceArg(model.ManualSource))
	}
	if !slices.ContainsFunc(ks, func(k *model.APIToken) bool { return k.Role == model.TokenDeliver && k.Source == source }) {
		return model.Reject("source", "err.token.no_delivery_key", "source", source)
	}
	prio, err := tx.Sources()
	if err != nil {
		return err
	}
	if old, ok := prio[source]; ok {
		return model.Reject("source", "err.token.priority_set", "source", source, "priority", old)
	}
	if err := tx.SetSource(source, p); err != nil {
		return err
	}
	return a.Log(tx, "priority_changed", source, lang.NewMsg("audit.priority_set_delivery", "priority", p))
}

// WatchTokenExpiry writes the note 'expires soon' to the audit log at start
// and daily after that.
func (sv *Server) WatchTokenExpiry() {
	check := func() {
		var n int
		err := sv.accounts().Update(func(tx store.AccountTx) (err error) {
			n, err = accounts.NoteExpiringTokens(tx, time.Now())
			return err
		})
		if err != nil {
			oplog.TokenCheck.Log("error", err)
		} else if n > 0 {
			oplog.TokensExpire.Log("n", n)
		}
	}
	check()
	go func() {
		for range time.Tick(24 * time.Hour) {
			check()
		}
	}()
}

// fillPriorities adds the sources and marks delivery keys whose source has
// no priority; sourcesOf returns the priorities of a tenant (0 = the one
// file in single mode, nil in multi-tenant mode).
func fillPriorities(p *TokenAdminPage, sourcesOf func(n int64) (map[string]int, error)) error {
	cache := map[int64]map[string]int{}
	for i := range p.Tokens {
		n := p.Tokens[i].Tenant
		if _, ok := cache[n]; !ok {
			src, err := sourcesOf(n)
			if err != nil {
				return err
			}
			cache[n] = src
		}
		_, ok := cache[n][p.Tokens[i].Source]
		p.Tokens[i].NoPriority = p.Tokens[i].Role == model.TokenDeliver && !ok
	}
	src, err := sourcesOf(0)
	if err != nil {
		return err
	}
	if src != nil {
		p.Sources = src
	}
	delete(p.Sources, model.ManualSource)
	for i := range p.Tenants {
		if p.Tenants[i].Sources, err = sourcesOf(p.Tenants[i].ID); err != nil {
			return err
		}
		delete(p.Tenants[i].Sources, model.ManualSource)
	}
	return nil
}

// sourcesOf returns the priorities of the sources of a tenant; n = 0 is
// the one file in single mode (nil in multi-tenant mode).
func (sv *Server) sourcesOf(n int64) (src map[string]int, err error) {
	data := store.DataOf(sv.repo)
	if sv.Multi() {
		if n == 0 {
			return nil, nil
		}
		data = sv.tenantData(n)
	}
	err = data.View(func(tx store.DataTx) (err error) {
		src, err = tx.Sources()
		return err
	})
	return src, err
}

// errUnknownKey is the answer for an unknown key and for a key of a foreign
// tenant alike.
var errUnknownKey = model.Reject("", "err.token.unknown")

// limitToOwnTenants cuts the overview in multi-tenant mode down to what the
// administrator of the program may see: only tenants where they are a member
// with the role administrator (accounts.KeysAllowedIn), only their keys, and
// per service account only the usable keys among them. The service accounts
// themselves are central and stay visible; locking one is the emergency stop
// for all its keys. Names, sources and keys of other tenants never appear, and
// fillPriorities opens only the files of the tenants left.
func limitToOwnTenants(tx store.AccountTx, p *TokenAdminPage, u *model.User) error {
	ts, err := tx.Tenants()
	if err != nil {
		return err
	}
	p.Tenants = []TenantSources{}
	own := map[int64]bool{}
	for _, t := range ts {
		ok, err := accounts.KeysAllowedIn(tx, u, t.ID)
		if err != nil {
			return err
		}
		if ok {
			own[t.ID] = true
			p.Tenants = append(p.Tenants, TenantSources{ID: t.ID, Name: t.Name, Keys: true})
		}
	}
	p.Tokens = slices.DeleteFunc(p.Tokens, func(k TokenView) bool { return !own[k.Tenant] })
	usable := map[string]int{}
	for _, k := range p.Tokens {
		if k.State != accounts.TokenRevoked && k.State != accounts.TokenExpired { // like accounts.UsableTokens
			usable[k.OwnerID]++
		}
	}
	for i := range p.Accounts {
		p.Accounts[i].Tokens = usable[p.Accounts[i].ID]
	}
	return nil
}

// failKeyStore lets a test fail the central step of a new key after the
// priority is written; nil in the program.
var failKeyStore func() error

// errKeyTenant: the chosen tenant does not exist, or the account is not an
// administrator there; the same answer for both (nothing about other
// tenants).
var errKeyTenant = model.Reject("tenant", "err.tenant.key_not_allowed")

// failKeyCommit lets a test fail the data file of the tenant after the key
// is stored centrally, like a commit of the data file that fails.
var failKeyCommit func() error

// createTenantToken creates a key of a tenant in multi-tenant mode in two
// files: the central transaction (check, store the key) runs inside the
// transaction of the tenant's data file (priority of a new source). If the key
// fails, the data file rolls back, no priority stays. Lock order: data file
// before central file, only here.
//
// The central file commits first. If the data file fails after that, the key
// is stored and usable but its new source has no priority: the key is returned
// all the same, shown exactly once, with warning; the overview then marks the
// source without priority, and the priority is set there (POST
// /api/tokens/source-priority). A mirror that cannot be written is logged and
// caught up at the next opening of the file (refreshMirror); it never hides
// the key either.
func (sv *Server) createTenantToken(r *http.Request, in accounts.NewTokenRequest) (*model.APIToken, string, *lang.Msg, error) {
	if err := sv.accounts().View(func(tx store.AccountTx) error {
		ok, err := accounts.KeysAllowedIn(tx, requestCentral(r), in.Tenant)
		if err == nil && !ok {
			err = errKeyTenant
		}
		return err
	}); err != nil {
		return nil, "", nil, err
	}
	var k *model.APIToken
	var full string
	stored := false
	err := sv.tenantData(in.Tenant).Update(func(dtx store.DataTx) error {
		err := sv.accounts().Update(func(atx store.AccountTx) error {
			now := time.Now()
			var owner *model.User
			var err error
			if k, owner, err = accounts.CheckAPIToken(atx, requestCentral(r), in, now); err != nil {
				return err
			}
			if err := accounts.TokenSource(dtx, k, in.Priority); err != nil {
				return err
			}
			if failKeyStore != nil {
				if err := failKeyStore(); err != nil {
					return err
				}
			}
			if full, err = accounts.StoreAPIToken(atx, k, owner, requestCentral(r), remoteAddr(r), now); err != nil {
				return err
			}
			_, err = accounts.NoteExpiringTokens(atx, now)
			return err
		})
		if err != nil {
			return err
		}
		stored = true
		if failKeyCommit != nil {
			return failKeyCommit()
		}
		return nil
	})
	var warning *lang.Msg
	switch {
	case err != nil && !stored:
		return nil, "", nil, err
	case err != nil:
		oplog.TenantFileFailed.Log("tenant", in.Tenant, "error", err)
		if k.Role == model.TokenDeliver {
			w := lang.NewMsg("err.token.stored_without_priority", "source", k.Source)
			warning = &w
		}
	}
	sv.refreshMirror(in.Tenant) // service account into the mirror
	return k, full, warning, nil
}

// refreshAccount writes the mirrors of every tenant an account appears in
// again: the tenants it is a member of and those it holds a key of. Only open
// files are written, the others get the mirror at their next opening; failures
// go to the operations log. Single mode: nothing.
func (sv *Server) refreshAccount(userID string) {
	if !sv.Multi() {
		return
	}
	ids := map[int64]bool{}
	err := sv.accounts().View(func(tx store.AccountTx) error {
		ms, err := tx.Memberships(userID)
		if err != nil {
			return err
		}
		for _, m := range ms {
			ids[m.TenantID] = true
		}
		ks, err := tx.Tokens()
		for _, k := range ks {
			if k.UserID == userID && k.TenantID > 0 {
				ids[k.TenantID] = true
			}
		}
		return err
	})
	if err != nil {
		// tenants unknown: every open file, so that none keeps an old mirror
		// unmarked (each failure is logged with its tenant)
		for _, n := range sv.tenants.OpenTenants() {
			ids[n] = true
		}
	}
	for n := range ids {
		sv.refreshMirror(n)
	}
}

// refreshMirror writes the mirror of accounts into the data file of tenant n
// again. A failure is logged; the pool then writes the mirror at the next use
// of the file (store.TenantFiles.Refresh).
func (sv *Server) refreshMirror(n int64) {
	if err := sv.tenants.Refresh(n); err != nil {
		oplog.MirrorFailed.Log("tenant", n, "error", err)
	}
}
