// Package store is the storage interface: Repository and Tx (cut into
// AccountTx and DataTx, with AccountStore and DataStore) for elements,
// relations, sources, accounts, sessions, the audit log, access keys and
// maintainers, implemented on SQLite (the program) and on a JSON file (tests
// only). It holds no domain logic and sits above lang and model (lang < model
// < store < analysis < accounts < importer < maintenance < server < main).
package store

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Storage interface
//
// Import, views and server depend only on Repository and Tx. Originally a
// JSON file was behind it (jsonRepo). SQLite and later PostgreSQL come as
// further implementations of the same interface, without the application
// code changing. Conflict resolution is not in the store but in the
// application (model.Resolve).
// ---------------------------------------------------------------------------

// Repository opens transactions on the data.
type Repository interface {
	// View runs fn read-only. fn must not change anything via tx.
	View(fn func(tx Tx) error) error
	// Update runs fn in exactly one transaction: if fn returns nil, everything
	// is committed, otherwise nothing.
	Update(fn func(tx Tx) error) error
	// Preview runs fn like Update but discards all changes at the end
	// (preview of an import).
	Preview(fn func(tx Tx) error) error
	// Location says where the data is (shown in the UI).
	Location() string
}

// The transaction is cut in two (multi-tenant mode): AccountTx for accounts,
// sessions, failed attempts and access keys, and DataTx for the landscape with
// its audit log, plan states and 'Maintaining accounts'. Both read accounts
// (AccountReader) and write the audit log (AuditTx). Today one file holds
// both; later the accounts live in a central file and the landscape in one
// file per tenant. Tx is the union, for the implementations, the tests and the
// few operations that still need both in one transaction.

// AccountReader reads accounts. The data side needs it for display names
// and for 'Maintaining accounts' (accounts as foreign keys of values,
// import log, maintainers and plan states).
type AccountReader interface {
	// User returns the account with this ID, nil if unknown.
	User(id string) (*model.User, error)
	// Users returns all accounts, sorted by user name.
	Users() ([]*model.User, error)
}

// AuditTx writes and reads the audit log. Today there is one log in one
// file; the account side writes system events (sign-in, accounts, keys),
// the data side the changes to the landscape.
type AuditTx interface {
	// AddAudit appends an entry to the audit log; Audit returns it in
	// chronological order. AuditQuery returns a page of the entries that
	// match the filter, newest first, and the total number of matches.
	AddAudit(e model.AuditEntry) error
	Audit() ([]model.AuditEntry, error)
	AuditQuery(f AuditFilter) ([]model.AuditEntry, int, error)
}

// DataTx is the access to the landscape within a transaction: elements,
// relations, sources, import log, mappings, 'Maintaining accounts', plan
// states, the audit log and reading accounts.
//
// The caller may change returned elements and relations in an Update or
// Preview transaction. The change is stored only by PutElement or
// PutRelation; no implementation may rely on it working without Put.
type DataTx interface {
	// Element returns the element with this key, nil if unknown.
	Element(key string) (*model.Element, error)
	// Elements returns all elements, sorted by key.
	Elements() ([]*model.Element, error)
	ElementCount() (int, error)
	// PutElement creates the element or replaces its values.
	PutElement(e *model.Element) error
	// DeleteElement deletes the element with its values and all relations that
	// start from it or lead to it. An unknown element is not an error.
	DeleteElement(key string) error

	// Relation returns the relation with this ID, nil if unknown.
	Relation(id string) (*model.Relation, error)
	// Relations returns all relations in the order of creation.
	Relations() ([]*model.Relation, error)
	// PutRelation creates the relation or replaces its values.
	PutRelation(r *model.Relation) error
	// DeleteRelation deletes the relation with its values. An unknown
	// relation is not an error.
	DeleteRelation(id string) error

	// Sources returns the sources with their priority (source -> 1..100).
	Sources() (map[string]int, error)
	SetSource(name string, priority int) error

	// Imports returns the import log in chronological order.
	Imports() ([]model.ImportLog, error)
	AddImport(l model.ImportLog) error

	// Mapping returns the saved column mapping, nil if none.
	Mapping(key string) (map[string]string, error)
	SetMapping(key string, m map[string]string) error

	// Reset deletes all landscape data (elements, relations, sources,
	// import log, mappings, 'Maintaining accounts', plan states). Accounts,
	// sessions, failed attempts, access keys and the audit log stay,
	// otherwise the administrator would lock themselves out.
	Reset() error

	// --- Maintaining accounts ---

	// Maintainers returns the 'Maintaining accounts' entries per key, only
	// for elements with entries, per element sorted by kind and reference.
	Maintainers() (map[string][]Maintainer, error)
	// SetMaintainers replaces the entries of an element; an empty list
	// deletes them. The element must exist, for kind 'account' also the
	// account. DeleteElement and Reset take the entries with them.
	SetMaintainers(key string, ms []Maintainer) error

	// --- Plan states ---

	// PlanStates returns all plan states, sorted by date, folded name and ID.
	PlanStates() ([]*model.PlanState, error)
	// PutPlanState creates or replaces the plan state (the key is the ID)
	// after model.CheckPlanState. A name that another plan state already has
	// (model.PlanNameKey) is rejected with model.PlanNameTaken; accounts in
	// CreatedBy and ChangedBy must exist. Reset takes plan states with it.
	PutPlanState(p *model.PlanState) error
	// DeletePlanState deletes the plan state; unknown is not an error.
	DeletePlanState(id string) error

	AccountReader
	AuditTx
}

// AccountTx is the access to accounts, sessions, failed attempts and access
// keys within a transaction, with the audit log.
type AccountTx interface {
	AccountReader
	// UserByName returns the account with this user name (written exactly
	// so; the application writes names in lower case), nil if unknown.
	UserByName(name string) (*model.User, error)
	UserCount() (int, error)
	// PutUser creates or replaces the account (the key is the ID). A user name
	// that another account already has is an error. Accounts are never
	// deleted, only locked.
	PutUser(u *model.User) error

	// Session returns the session for the hash of its key, nil if unknown.
	Session(idHash string) (*model.Session, error)
	PutSession(s *model.Session) error
	// DeleteSession ends a session; unknown is not an error.
	DeleteSession(idHash string) error
	// DeleteUserSessions ends all sessions of an account.
	DeleteUserSessions(userID string) error
	// DeleteExpiredSessions deletes sessions whose end (ExpiresAt) is not
	// after now or that have not been used since idleBefore
	// (LastSeenAt not after idleBefore).
	DeleteExpiredSessions(now, idleBefore time.Time) error

	// LoginFailure returns the failed attempts for user name and address,
	// nil if none.
	LoginFailure(username, remote string) (*model.LoginFailure, error)
	PutLoginFailure(f *model.LoginFailure) error
	// DeleteLoginFailure deletes the counter for user name and address.
	DeleteLoginFailure(username, remote string) error
	// ClearLoginFailures deletes all counters of a user name (emergency access).
	ClearLoginFailures(username string) error

	// --- Access keys ---

	// Token returns the key with this identifier, nil if unknown.
	Token(id string) (*model.APIToken, error)
	// Tokens returns all keys in the order of creation.
	Tokens() ([]*model.APIToken, error)
	// PutToken creates or replaces the key (the key is the identifier). The
	// account must exist. Keys are never deleted, only revoked.
	PutToken(k *model.APIToken) error

	// --- Tenants and memberships (multi-tenant mode, migration 12) ---

	// Tenants returns all tenants by number.
	Tenants() ([]*model.Tenant, error)
	// Tenant returns the tenant with this number, nil if unknown.
	Tenant(id int64) (*model.Tenant, error)
	// CreateTenant stores a new tenant and sets its number, the next one
	// never used before. A name another tenant has is an error.
	CreateTenant(t *model.Tenant) error
	// RenameTenant gives tenant id a new name. An unknown tenant or a name
	// another tenant has is an error; the number stays.
	RenameTenant(id int64, name string) error
	// BumpTenantGeneration counts one more replacement of the data file of
	// tenant id (restore, reset; migration 14) and returns the new
	// generation. An unknown tenant is an error.
	BumpTenantGeneration(id int64) (int64, error)
	// SetTenantStatus sets the status of tenant id (model.TenantActive,
	// TenantArchived, TenantDeleted) with the time of the step; active
	// clears the time of archiving. An unknown tenant is an error. The row
	// of a deleted tenant stays, so that its number is never given again.
	SetTenantStatus(id int64, status string, at time.Time) error
	// Memberships returns the memberships of an account by tenant number,
	// each with generation and status of its tenant.
	Memberships(userID string) ([]model.Membership, error)
	// Members returns the members of a tenant by account ID.
	Members(tenantID int64) ([]model.Membership, error)
	// PutMembership creates or replaces a membership; tenant and account
	// must exist.
	PutMembership(m model.Membership) error
	// DeleteMembership ends a membership; unknown is not an error.
	DeleteMembership(tenantID int64, userID string) error
	// DeleteTenantSessions ends the sessions of an account whose active tenant
	// is this one.
	DeleteTenantSessions(userID string, tenantID int64) error
	// DeleteSessionsOf ends the sessions of every account whose active
	// tenant is this one (deletion of the tenant) and returns their number.
	DeleteSessionsOf(tenantID int64) (int, error)

	AuditTx
}

// FileTx reads and sets the role of the file (migration 12): no role =
// single mode, model.FileCentral or model.FileTenant with its number.
// Only the opening of files uses it.
type FileTx interface {
	// FileRole returns the role of the file; kind "" = single mode.
	FileRole() (kind string, tenant int64, err error)
	// SetFileRole sets the role once; a file never changes its role.
	SetFileRole(kind string, tenant int64) error
}

// Tx is the access to everything in one file within a transaction: the
// union of AccountTx and DataTx, with the role of the file (FileTx).
type Tx interface {
	AccountTx
	DataTx
	FileTx
}

// AccountStore opens transactions on the accounts. Today it is the same file
// as the landscape (AccountsOf); later the central file.
type AccountStore interface {
	// View runs fn read-only.
	View(fn func(tx AccountTx) error) error
	// Update runs fn in exactly one transaction.
	Update(fn func(tx AccountTx) error) error
}

// DataStore opens transactions on the landscape of one tenant. Today it is the
// same file as the accounts (DataOf); later one file per tenant.
type DataStore interface {
	// View runs fn read-only.
	View(fn func(tx DataTx) error) error
	// Update runs fn in exactly one transaction.
	Update(fn func(tx DataTx) error) error
	// Preview runs fn like Update but discards all changes at the end.
	Preview(fn func(tx DataTx) error) error
	// Location says where the data is (shown in the UI).
	Location() string
}

// AccountsOf returns the accounts of a repository holding everything in one
// file.
func AccountsOf(r Repository) AccountStore { return accountStore{r} }

// DataOf returns the landscape of a repository holding everything in one
// file.
func DataOf(r Repository) DataStore { return dataStore{r} }

type accountStore struct{ r Repository }

func (s accountStore) View(fn func(tx AccountTx) error) error {
	return s.r.View(func(tx Tx) error { return fn(tx) })
}

func (s accountStore) Update(fn func(tx AccountTx) error) error {
	return s.r.Update(func(tx Tx) error { return fn(tx) })
}

type dataStore struct{ r Repository }

func (s dataStore) View(fn func(tx DataTx) error) error {
	return s.r.View(func(tx Tx) error { return fn(tx) })
}

func (s dataStore) Update(fn func(tx DataTx) error) error {
	return s.r.Update(func(tx Tx) error { return fn(tx) })
}

func (s dataStore) Preview(fn func(tx DataTx) error) error {
	return s.r.Preview(func(tx Tx) error { return fn(tx) })
}

func (s dataStore) Location() string { return s.r.Location() }

// sortPlanStates sorts by date, folded name and ID (shared by both stores).
func sortPlanStates(ps []*model.PlanState) {
	sort.Slice(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if ka, kb := model.PlanNameKey(a.Name), model.PlanNameKey(b.Name); ka != kb {
			return ka < kb
		}
		return a.ID < b.ID
	})
}

// Maintainer is an entry in 'Maintaining accounts'. Kind MaintAccount: Ref is
// the account ID. MaintUnit (business unit, Ref = key) is only prepared in
// storage and not used.
type Maintainer struct {
	Kind string    `json:"kind"`
	Ref  string    `json:"ref"`
	At   time.Time `json:"at"`
	By   string    `json:"by,omitempty"` // account that set the entry
}

// MaintAccount is a kind of entry (MaintUnit is in internal/model/model.go,
// because it has the same value as the business unit type).
const MaintAccount = "account"

// checkMaintainers checks kind and duplicates, shared by both stores.
func checkMaintainers(key string, ms []Maintainer) error {
	seen := map[string]bool{}
	for _, m := range ms {
		if m.Kind != MaintAccount && m.Kind != model.MaintUnit {
			return lang.NewError("err.store.maint_kind", "key", key, "kind", m.Kind)
		}
		if m.Ref == "" || seen[m.Kind+"\x00"+m.Ref] {
			return lang.NewError("err.store.maint_duplicate", "key", key, "ref", m.Ref)
		}
		seen[m.Kind+"\x00"+m.Ref] = true
	}
	return nil
}

func sortMaintainers(ms []Maintainer) {
	sort.Slice(ms, func(i, j int) bool {
		return ms[i].Kind < ms[j].Kind || ms[i].Kind == ms[j].Kind && ms[i].Ref < ms[j].Ref
	})
}

// AuditFilter selects audit log entries. Empty fields do not filter.
// From is inclusive, To exclusive. UserID AuditNoUser selects the
// entries without an account (for example failed attempts with an unknown
// name). Limit 0 means no limit.
type AuditFilter struct {
	From, To time.Time
	UserID   string
	Action   string
	Offset   int
	Limit    int
}

// AuditNoUser is the filter value for entries without an account.
const AuditNoUser = "-"

func (f AuditFilter) match(e model.AuditEntry) bool {
	switch {
	case !f.From.IsZero() && e.Time.Before(f.From),
		!f.To.IsZero() && !e.Time.Before(f.To),
		f.UserID == AuditNoUser && e.UserID != "",
		f.UserID != "" && f.UserID != AuditNoUser && e.UserID != f.UserID,
		f.Action != "" && e.Action != f.Action:
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// Implementation with a JSON file
// ---------------------------------------------------------------------------

// jsonData is the content of the file. Field names and order stay as they
// are, so that existing files are still read and look the same.
type jsonData struct {
	Elements  map[string]*model.Element    `json:"elements"`
	Relations map[string]*model.Relation   `json:"relations"`
	RelOrder  []string                     `json:"relOrder"`
	Sources   map[string]int               `json:"sources"` // source -> priority
	Imports   []model.ImportLog            `json:"imports"`
	Mappings  map[string]map[string]string `json:"mappings"`

	// Accounts etc.; missing in old files and in the takeover.
	Users    map[string]*model.User         `json:"users,omitempty"`    // ID -> account
	Sessions map[string]*model.Session      `json:"sessions,omitempty"` // hash -> session
	Failures map[string]*model.LoginFailure `json:"failures,omitempty"` // name \x1f address
	Audit    []model.AuditEntry             `json:"audit,omitempty"`
	Tokens   map[string]*model.APIToken     `json:"tokens,omitempty"` // identifier -> key

	// Maintaining accounts: key -> entries
	Maintainers map[string][]Maintainer `json:"maintainers,omitempty"`

	// Plan states: ID -> plan state; missing in older files
	PlanStates map[string]*model.PlanState `json:"planStates,omitempty"`

	// Tenants and memberships (multi-tenant mode); missing in older files
	Tenants    map[int64]*model.Tenant `json:"tenants,omitempty"`
	LastTenant int64                   `json:"lastTenant,omitempty"` // highest number ever given
	Members    []model.Membership      `json:"members,omitempty"`
	// Role of the file: "" = single mode
	FileKind   string `json:"fileKind,omitempty"`
	FileTenant int64  `json:"fileTenant,omitempty"`
}

func (d *jsonData) ensure() {
	if d.Elements == nil {
		d.Elements = map[string]*model.Element{}
	}
	if d.Relations == nil {
		d.Relations = map[string]*model.Relation{}
	}
	if d.Sources == nil {
		d.Sources = map[string]int{}
	}
	if d.Mappings == nil {
		d.Mappings = map[string]map[string]string{}
	}
	if d.Users == nil {
		d.Users = map[string]*model.User{}
	}
	if d.Sessions == nil {
		d.Sessions = map[string]*model.Session{}
	}
	if d.Failures == nil {
		d.Failures = map[string]*model.LoginFailure{}
	}
	if d.Tokens == nil {
		d.Tokens = map[string]*model.APIToken{}
	}
	if d.Tenants == nil {
		d.Tenants = map[int64]*model.Tenant{}
	}
}

func (d *jsonData) clone() *jsonData {
	b, _ := json.Marshal(d)
	c := &jsonData{}
	_ = json.Unmarshal(b, c)
	c.ensure()
	return c
}

// jsonRepo keeps the data in memory and writes it to the file on every
// committed transaction. A transaction works on a copy; only when it ends
// without error and the file is written does the copy become the new
// state. Empty path: in memory only (for tests).
type jsonRepo struct {
	mu   sync.Mutex
	path string
	data *jsonData
}

// NewJSONRepo returns a store as a JSON file (empty path: in memory only).
// The program uses only SQLite; for tests and checks only.
func NewJSONRepo(path string) *jsonRepo {
	r := &jsonRepo{path: path, data: &jsonData{}}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, r.data)
		}
	}
	r.data.ensure()
	return r
}

func (r *jsonRepo) Location() string { return r.path }

func (r *jsonRepo) View(fn func(tx Tx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fn(&jsonTx{r.data})
}

func (r *jsonRepo) Update(fn func(tx Tx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	work := r.data.clone()
	if err := fn(&jsonTx{work}); err != nil {
		return err
	}
	if err := r.save(work); err != nil {
		return err
	}
	r.data = work
	return nil
}

func (r *jsonRepo) Preview(fn func(tx Tx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fn(&jsonTx{r.data.clone()})
}

func (r *jsonRepo) save(d *jsonData) error {
	if r.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

type jsonTx struct{ d *jsonData }

// Element returns a copy, as SQLite does: a change only counts once it is
// written back with PutElement (and PutElement can compare with the stored state).
func (t *jsonTx) Element(key string) (*model.Element, error) {
	return cloneElement(t.d.Elements[key]), nil
}

func cloneElement(e *model.Element) *model.Element {
	if e == nil {
		return nil
	}
	c := &model.Element{Key: e.Key, Type: e.Type, Attrs: make(map[string][]model.Value, len(e.Attrs))}
	for k, vs := range e.Attrs {
		c.Attrs[k] = append([]model.Value(nil), vs...)
	}
	return c
}

func (t *jsonTx) Elements() ([]*model.Element, error) {
	keys := make([]string, 0, len(t.d.Elements))
	for k := range t.d.Elements {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]*model.Element, 0, len(keys))
	for _, k := range keys {
		out = append(out, cloneElement(t.d.Elements[k]))
	}
	return out, nil
}

func (t *jsonTx) ElementCount() (int, error) { return len(t.d.Elements), nil }

func (t *jsonTx) PutElement(e *model.Element) error {
	if model.HasBothDates(e) {
		prio, err := t.Sources()
		if err != nil {
			return err
		}
		if err := model.CheckDates(prio, t.d.Elements[e.Key], e); err != nil {
			return err
		}
	}
	t.d.Elements[e.Key] = cloneElement(e)
	return nil
}

func (t *jsonTx) DeleteElement(key string) error {
	delete(t.d.Elements, key)
	delete(t.d.Maintainers, key)
	for id, r := range t.d.Relations {
		if r.From == key || r.To == key {
			delete(t.d.Relations, id)
		}
	}
	t.d.compactOrder()
	return nil
}

func (t *jsonTx) Relation(id string) (*model.Relation, error) { return t.d.Relations[id], nil }

func (t *jsonTx) Relations() ([]*model.Relation, error) {
	out := make([]*model.Relation, 0, len(t.d.RelOrder))
	for _, id := range t.d.RelOrder {
		if r := t.d.Relations[id]; r != nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (t *jsonTx) PutRelation(r *model.Relation) error {
	if old, ok := t.d.Relations[r.ID]; !ok {
		if err := model.CheckRing(r, func() (map[string][]string, error) {
			up := map[string][]string{}
			for _, x := range t.d.Relations {
				if x.Type == model.RelPartOf {
					up[x.From] = append(up[x.From], x.To)
				}
			}
			return up, nil
		}); err != nil {
			return err
		}
		t.d.RelOrder = append(t.d.RelOrder, r.ID)
	} else {
		r.CreatedBySource = old.CreatedBySource // set only on creation
	}
	t.d.Relations[r.ID] = r
	return nil
}

func (t *jsonTx) DeleteRelation(id string) error {
	delete(t.d.Relations, id)
	t.d.compactOrder()
	return nil
}

// compactOrder removes deleted relations from the order, so that they are
// sorted to the end when created again.
func (d *jsonData) compactOrder() {
	out := d.RelOrder[:0]
	for _, id := range d.RelOrder {
		if _, ok := d.Relations[id]; ok {
			out = append(out, id)
		}
	}
	d.RelOrder = out
}

func (t *jsonTx) Sources() (map[string]int, error) {
	out := make(map[string]int, len(t.d.Sources))
	for k, v := range t.d.Sources {
		out[k] = v
	}
	return out, nil
}

func (t *jsonTx) SetSource(name string, priority int) error {
	t.d.Sources[name] = priority
	return nil
}

func (t *jsonTx) Imports() ([]model.ImportLog, error) {
	out := append([]model.ImportLog{}, t.d.Imports...)
	for i := range out {
		out[i].Kind = importKind(out[i].Kind)
	}
	return out, nil
}

func (t *jsonTx) AddImport(l model.ImportLog) error {
	l.Kind = importKind(l.Kind)
	t.d.Imports = append(t.d.Imports, l)
	return nil
}

// importKind: empty counts as a file import (entries from before that).
func importKind(k string) string {
	if k == "" {
		return model.LogImport
	}
	return k
}

func (t *jsonTx) Mapping(key string) (map[string]string, error) { return t.d.Mappings[key], nil }

func (t *jsonTx) SetMapping(key string, m map[string]string) error {
	t.d.Mappings[key] = m
	return nil
}

func (t *jsonTx) Reset() error {
	*t.d = jsonData{Users: t.d.Users, Sessions: t.d.Sessions, Failures: t.d.Failures, Audit: t.d.Audit, Tokens: t.d.Tokens}
	t.d.ensure()
	return nil
}

// Return copies, so that changes take effect only with Put (as with SQLite).

func (t *jsonTx) User(id string) (*model.User, error) {
	if u := t.d.Users[id]; u != nil {
		c := *u
		return &c, nil
	}
	return nil, nil
}

func (t *jsonTx) UserByName(name string) (*model.User, error) {
	for _, u := range t.d.Users {
		if u.Username == name {
			c := *u
			return &c, nil
		}
	}
	return nil, nil
}

func (t *jsonTx) Users() ([]*model.User, error) {
	out := make([]*model.User, 0, len(t.d.Users))
	for _, u := range t.d.Users {
		c := *u
		out = append(out, &c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

func (t *jsonTx) UserCount() (int, error) { return len(t.d.Users), nil }

func (t *jsonTx) PutUser(u *model.User) error {
	for id, o := range t.d.Users {
		if id != u.ID && o.Username == u.Username {
			return lang.NewError("err.store.username_taken", "name", u.Username)
		}
	}
	c := *u
	t.d.Users[u.ID] = &c
	return nil
}

func (t *jsonTx) Session(idHash string) (*model.Session, error) {
	if s := t.d.Sessions[idHash]; s != nil {
		c := *s
		return &c, nil
	}
	return nil, nil
}

func (t *jsonTx) PutSession(s *model.Session) error {
	c := *s
	t.d.Sessions[s.IDHash] = &c
	return nil
}

func (t *jsonTx) DeleteSession(idHash string) error {
	delete(t.d.Sessions, idHash)
	return nil
}

func (t *jsonTx) DeleteUserSessions(userID string) error {
	for h, s := range t.d.Sessions {
		if s.UserID == userID {
			delete(t.d.Sessions, h)
		}
	}
	return nil
}

func (t *jsonTx) DeleteExpiredSessions(now, idleBefore time.Time) error {
	for h, s := range t.d.Sessions {
		if !s.ExpiresAt.After(now) || !s.LastSeenAt.After(idleBefore) {
			delete(t.d.Sessions, h)
		}
	}
	return nil
}

func failureKey(username, remote string) string { return username + "\x1f" + remote }

func (t *jsonTx) LoginFailure(username, remote string) (*model.LoginFailure, error) {
	if f := t.d.Failures[failureKey(username, remote)]; f != nil {
		c := *f
		return &c, nil
	}
	return nil, nil
}

func (t *jsonTx) PutLoginFailure(f *model.LoginFailure) error {
	c := *f
	t.d.Failures[failureKey(f.Username, f.Remote)] = &c
	return nil
}

func (t *jsonTx) DeleteLoginFailure(username, remote string) error {
	delete(t.d.Failures, failureKey(username, remote))
	return nil
}

func (t *jsonTx) ClearLoginFailures(username string) error {
	for k, f := range t.d.Failures {
		if f.Username == username {
			delete(t.d.Failures, k)
		}
	}
	return nil
}

func (t *jsonTx) AddAudit(e model.AuditEntry) error {
	e.Seq = int64(len(t.d.Audit)) + 1
	t.d.Audit = append(t.d.Audit, e)
	return nil
}

func (t *jsonTx) AuditQuery(f AuditFilter) ([]model.AuditEntry, int, error) {
	out, total := []model.AuditEntry{}, 0
	for i := len(t.d.Audit) - 1; i >= 0; i-- {
		e := t.d.Audit[i]
		if !f.match(e) {
			continue
		}
		total++
		if total > f.Offset && (f.Limit == 0 || len(out) < f.Limit) {
			out = append(out, e)
		}
	}
	return out, total, nil
}

func (t *jsonTx) Audit() ([]model.AuditEntry, error) {
	return append([]model.AuditEntry{}, t.d.Audit...), nil
}

// --- Access keys ---

func (t *jsonTx) Token(id string) (*model.APIToken, error) {
	if k := t.d.Tokens[id]; k != nil {
		c := *k
		c.Types = append([]string{}, k.Types...)
		return &c, nil
	}
	return nil, nil
}

func (t *jsonTx) Tokens() ([]*model.APIToken, error) {
	out := make([]*model.APIToken, 0, len(t.d.Tokens))
	for id := range t.d.Tokens {
		k, _ := t.Token(id)
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (t *jsonTx) PutToken(k *model.APIToken) error {
	if t.d.Users[k.UserID] == nil {
		return lang.NewError("err.store.token_account", "id", k.ID, "account", k.UserID)
	}
	c := *k
	c.Types = append([]string{}, k.Types...)
	t.d.Tokens[k.ID] = &c
	return nil
}

func (t *jsonTx) Maintainers() (map[string][]Maintainer, error) {
	out := map[string][]Maintainer{}
	for k, ms := range t.d.Maintainers {
		c := append([]Maintainer{}, ms...)
		sortMaintainers(c)
		out[k] = c
	}
	return out, nil
}

func (t *jsonTx) SetMaintainers(key string, ms []Maintainer) error {
	if t.d.Elements[key] == nil {
		return lang.NewError("err.store.maint_element", "key", key)
	}
	if err := checkMaintainers(key, ms); err != nil {
		return err
	}
	for _, m := range ms {
		if m.Kind == MaintAccount && t.d.Users[m.Ref] == nil {
			return lang.NewError("err.store.maint_account", "key", key, "id", m.Ref)
		}
	}
	if len(ms) == 0 {
		delete(t.d.Maintainers, key)
		return nil
	}
	if t.d.Maintainers == nil {
		t.d.Maintainers = map[string][]Maintainer{}
	}
	c := append([]Maintainer{}, ms...)
	for i := range c {
		c[i].At = c[i].At.UTC()
	}
	t.d.Maintainers[key] = c
	return nil
}

func (t *jsonTx) PlanStates() ([]*model.PlanState, error) {
	out := make([]*model.PlanState, 0, len(t.d.PlanStates))
	for _, p := range t.d.PlanStates {
		c := *p
		out = append(out, &c)
	}
	sortPlanStates(out)
	return out, nil
}

func (t *jsonTx) PutPlanState(p *model.PlanState) error {
	if err := model.CheckPlanState(p); err != nil {
		return err
	}
	key := model.PlanNameKey(p.Name)
	for _, o := range t.d.PlanStates {
		if o.ID != p.ID && model.PlanNameKey(o.Name) == key {
			return model.PlanNameTaken(p.Name)
		}
	}
	for _, by := range []string{p.CreatedBy, p.ChangedBy} {
		if by != "" && t.d.Users[by] == nil {
			return lang.NewError("err.store.plan_account", "id", p.ID, "account", by)
		}
	}
	if t.d.PlanStates == nil {
		t.d.PlanStates = map[string]*model.PlanState{}
	}
	c := *p
	c.CreatedAt, c.ChangedAt = c.CreatedAt.UTC(), c.ChangedAt.UTC()
	t.d.PlanStates[p.ID] = &c
	return nil
}

func (t *jsonTx) DeletePlanState(id string) error {
	delete(t.d.PlanStates, id)
	return nil
}

// NameOf returns the resolved name of an element, falling back to the key.
func NameOf(tx DataTx, prio map[string]int, key string) (string, error) {
	e, err := tx.Element(key)
	if err != nil {
		return "", err
	}
	if e != nil {
		if w, _, ok := model.Resolve(prio, e.Attrs[model.AttrName]); ok {
			return w.V, nil
		}
	}
	return key, nil
}

// checkFileRole checks a role before it is set: central without number,
// tenant with a number above 0, and a file that has a role keeps it.
func checkFileRole(tx FileTx, kind string, tenant int64) error {
	switch {
	case kind == model.FileCentral && tenant == 0, kind == model.FileTenant && tenant > 0:
	default:
		return lang.NewError("err.store.file_role_bad", "kind", kind, "tenant", tenant)
	}
	have, _, err := tx.FileRole()
	if err != nil {
		return err
	}
	if have != "" {
		return lang.NewError("err.store.file_role_set", "kind", have)
	}
	return nil
}

// --- Tenants and memberships in the JSON store ---

func (t *jsonTx) Tenants() ([]*model.Tenant, error) {
	out := []*model.Tenant{}
	for _, tn := range t.d.Tenants {
		c := *tn
		if c.Status == "" { // file from before migration 14
			c.Status = model.TenantActive
		}
		out = append(out, &c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (t *jsonTx) Tenant(id int64) (*model.Tenant, error) {
	if tn := t.d.Tenants[id]; tn != nil {
		c := *tn
		if c.Status == "" { // file from before migration 14
			c.Status = model.TenantActive
		}
		return &c, nil
	}
	return nil, nil
}

func (t *jsonTx) CreateTenant(tn *model.Tenant) error {
	for _, o := range t.d.Tenants {
		if o.Name == tn.Name {
			return lang.NewError("err.store.tenant_name_taken", "name", tn.Name)
		}
	}
	t.d.LastTenant++
	tn.ID = t.d.LastTenant
	if tn.Status == "" {
		tn.Status = model.TenantActive
	}
	c := *tn
	t.d.Tenants[tn.ID] = &c
	return nil
}

func (t *jsonTx) BumpTenantGeneration(id int64) (int64, error) {
	tn := t.d.Tenants[id]
	if tn == nil {
		return 0, lang.NewError("err.store.tenant_unknown")
	}
	tn.Generation++
	return tn.Generation, nil
}

func (t *jsonTx) SetTenantStatus(id int64, status string, at time.Time) error {
	tn := t.d.Tenants[id]
	if tn == nil {
		return lang.NewError("err.store.tenant_unknown")
	}
	switch status {
	case model.TenantActive:
		tn.ArchivedAt = time.Time{}
	case model.TenantArchived:
		tn.ArchivedAt = at.UTC()
	case model.TenantDeleted:
		tn.DeletedAt = at.UTC()
	default:
		return lang.NewError("err.store.tenant_status", "status", status)
	}
	tn.Status = status
	return nil
}

func (t *jsonTx) RenameTenant(id int64, name string) error {
	tn := t.d.Tenants[id]
	if tn == nil {
		return lang.NewError("err.store.tenant_unknown")
	}
	for oid, o := range t.d.Tenants {
		if oid != id && o.Name == name {
			return lang.NewError("err.store.tenant_name_taken", "name", name)
		}
	}
	tn.Name = name
	return nil
}

func (t *jsonTx) memberships(keep func(m model.Membership) bool) []model.Membership {
	out := []model.Membership{}
	for _, m := range t.d.Members {
		if keep(m) {
			if tn := t.d.Tenants[m.TenantID]; tn != nil {
				m.Generation, m.TenantStatus = tn.Generation, cmp.Or(tn.Status, model.TenantActive)
			}
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TenantID != out[j].TenantID {
			return out[i].TenantID < out[j].TenantID
		}
		return out[i].UserID < out[j].UserID
	})
	return out
}

func (t *jsonTx) Memberships(userID string) ([]model.Membership, error) {
	return t.memberships(func(m model.Membership) bool { return m.UserID == userID }), nil
}

func (t *jsonTx) Members(tenantID int64) ([]model.Membership, error) {
	return t.memberships(func(m model.Membership) bool { return m.TenantID == tenantID }), nil
}

func (t *jsonTx) PutMembership(m model.Membership) error {
	if t.d.Tenants[m.TenantID] == nil {
		return lang.NewError("err.store.member_tenant", "tenant", m.TenantID)
	}
	if t.d.Users[m.UserID] == nil {
		return lang.NewError("err.store.member_account", "id", m.UserID)
	}
	for i, o := range t.d.Members {
		if o.TenantID == m.TenantID && o.UserID == m.UserID {
			m.Generation, m.TenantStatus = 0, ""
			t.d.Members[i] = m
			return nil
		}
	}
	m.Generation, m.TenantStatus = 0, ""
	t.d.Members = append(t.d.Members, m)
	return nil
}

func (t *jsonTx) DeleteMembership(tenantID int64, userID string) error {
	t.d.Members = slices.DeleteFunc(t.d.Members, func(m model.Membership) bool { return m.TenantID == tenantID && m.UserID == userID })
	return nil
}

func (t *jsonTx) DeleteSessionsOf(tenantID int64) (int, error) {
	n := 0
	for h, s := range t.d.Sessions {
		if tenantID > 0 && s.TenantID == tenantID {
			delete(t.d.Sessions, h)
			n++
		}
	}
	return n, nil
}

func (t *jsonTx) DeleteTenantSessions(userID string, tenantID int64) error {
	for h, s := range t.d.Sessions {
		if s.UserID == userID && s.TenantID == tenantID {
			delete(t.d.Sessions, h)
		}
	}
	return nil
}

func (t *jsonTx) FileRole() (string, int64, error) { return t.d.FileKind, t.d.FileTenant, nil }

func (t *jsonTx) SetFileRole(kind string, tenant int64) error {
	if err := checkFileRole(t, kind, tenant); err != nil {
		return err
	}
	t.d.FileKind, t.d.FileTenant = kind, tenant
	return nil
}
