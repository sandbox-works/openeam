package store

// Files of the multi-tenant mode: a central file with accounts, sessions,
// keys, tenants and memberships, and one data file per tenant under tenants/,
// named only after the tenant's number. A pool keeps a limited number of data
// files open.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/lang"
)

// TenantDirName is the folder of the tenant data files next to the
// central file.
const TenantDirName = "tenants"

// MaxTenant is the highest tenant number a file name can carry.
const MaxTenant = 999999

// ErrWrongRole: a file was opened in a role it does not have (a data file
// as central file, a central file as data file or in single mode).
var ErrWrongRole = errors.New("store: file has another role")

// ErrSingleHasData: the file of a single installation holds a landscape
// and cannot become a central file without a move (not built yet).
var ErrSingleHasData = errors.New("store: single file with data")

// TenantPath returns the path of the data file of tenant n:
// dir/tenants/000001.db. It is the only place that builds such a path; names
// or other input never go into it.
func TenantPath(dir string, n int64) (string, error) {
	if n <= 0 || n > MaxTenant {
		return "", lang.NewError("err.store.tenant_number", "n", n)
	}
	return filepath.Join(dir, TenantDirName, fmt.Sprintf("%06d.db", n)), nil
}

// hasLandscape says whether a file holds landscape data.
func hasLandscape(tx Tx) (bool, error) {
	if n, err := tx.ElementCount(); err != nil || n > 0 {
		return n > 0, err
	}
	if rs, err := tx.Relations(); err != nil || len(rs) > 0 {
		return len(rs) > 0, err
	}
	if ps, err := tx.Sources(); err != nil || len(ps) > 0 {
		return len(ps) > 0, err
	}
	if ps, err := tx.PlanStates(); err != nil || len(ps) > 0 {
		return len(ps) > 0, err
	}
	return false, nil
}

// claimRole checks the role of an opened file and gives a new file its
// role: kind "" = single mode (the file must not have a role), central or
// tenant n. A central file must not hold a landscape; a new data file must
// not hold accounts with a password (only mirror accounts).
func claimRole(r Repository, kind string, n int64) error {
	return r.Update(func(tx Tx) error {
		have, hn, err := tx.FileRole()
		if err != nil {
			return err
		}
		switch {
		case have == kind && hn == n:
			return nil
		case have != "":
			return lang.WrapError(ErrWrongRole, "err.store.file_role_wrong", "path", r.Location())
		case kind == "":
			return nil
		}
		if kind == model.FileCentral {
			if data, err := hasLandscape(tx); err != nil {
				return err
			} else if data {
				return lang.WrapError(ErrSingleHasData, "err.store.single_has_data", "path", r.Location())
			}
		} else if us, err := tx.Users(); err != nil {
			return err
		} else if slices.ContainsFunc(us, func(u *model.User) bool { return u.PasswordHash != "" }) {
			// real accounts: a file of the single mode, never a data file
			return lang.WrapError(ErrWrongRole, "err.store.file_role_wrong", "path", r.Location())
		}
		return tx.SetFileRole(kind, n)
	})
}

// OpenSingle opens the file of the single mode (like Open) and refuses a
// central or tenant file.
func OpenSingle(path string) (*SQLiteRepo, error) { return openAs(path, "", 0) }

// OpenCentral opens the central file of the multi-tenant mode. A new or
// empty file becomes the central file; a file of a single installation
// with data is refused (ErrSingleHasData), as is a tenant file.
func OpenCentral(path string) (*SQLiteRepo, error) { return openAs(path, model.FileCentral, 0) }

// OpenCentralReadOnly opens the central file only for reading (-tenant-list):
// it creates no file, upgrades nothing and never sets a role. A missing file,
// a file with another schema and a file that is not a central file are
// refused.
func OpenCentralReadOnly(path string) (*SQLiteRepo, error) {
	if !FileExists(path) {
		return nil, lang.NewError("err.store.central_missing", "path", path)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	r := &SQLiteRepo{DB: db, path: path}
	fail := func(err error) (*SQLiteRepo, error) { db.Close(); return nil, err }
	var have int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&have); err != nil {
		return fail(lang.WrapError(ErrWrongRole, "err.store.file_role_wrong", "path", path))
	}
	if want := LatestSchema(); have != want {
		return fail(lang.NewError("err.store.read_only_schema", "path", path, "have", have, "want", want))
	}
	var kind string
	if err := r.View(func(tx Tx) (err error) { kind, _, err = tx.FileRole(); return err }); err != nil {
		return fail(err)
	}
	if kind != model.FileCentral {
		return fail(lang.WrapError(ErrWrongRole, "err.store.file_role_wrong", "path", path))
	}
	return r, nil
}

// OpenTenant opens the data file of tenant n at path (from TenantPath). A
// new file becomes the data file of n; a file of another role or another
// tenant is refused.
func OpenTenant(path string, n int64) (*SQLiteRepo, error) {
	if n <= 0 {
		return nil, lang.NewError("err.store.tenant_number", "n", n)
	}
	backups, err := TenantBackupDir(tenantRootOf(path), n)
	if err != nil {
		return nil, err
	}
	r, err := openSQLiteIn(path, backups)
	if err != nil {
		return nil, err
	}
	if err := claimRole(r, model.FileTenant, n); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

func openAs(path, kind string, n int64) (*SQLiteRepo, error) {
	r, err := OpenSQLite(path)
	if err != nil {
		return nil, err
	}
	if err := claimRole(r, kind, n); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// ClaimRole gives a store in memory or a JSON file its role like the
// opening functions do for SQLite (tests and the JSON variant).
func ClaimRole(r Repository, kind string, n int64) error { return claimRole(r, kind, n) }

// SyncMirror writes the members of a tenant into its data file as the mirror
// of the accounts: ID, user name, display name, kind, role in the tenant,
// active; never a password hash, a session or a language. Accounts in the
// mirror that are no longer members stay, inactive, so that origin and audit
// log keep their names.
func SyncMirror(r Repository, members []*model.User) error {
	return r.Update(func(tx Tx) error {
		seen := map[string]bool{}
		for _, u := range members {
			m := &model.User{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role,
				Active: u.Active, AuthSource: u.AuthSource, ExternalID: u.ExternalID, CreatedAt: u.CreatedAt, Kind: u.Kind}
			if m.AuthSource == "" {
				m.AuthSource = "local"
			}
			seen[u.ID] = true
			old, err := tx.User(u.ID)
			if err != nil {
				return err
			}
			if old != nil && *old == *m {
				continue
			}
			if err := tx.PutUser(m); err != nil {
				return err
			}
		}
		all, err := tx.Users()
		if err != nil {
			return err
		}
		for _, u := range all {
			if !seen[u.ID] && u.Active {
				u.Active = false
				if err := tx.PutUser(u); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// ErrTenantUnavailable: the data file of a tenant cannot be opened (a failed
// migration, a damaged file, a file of another role). Its text is general and
// names neither path, file nor tenant; the cause is in the operations log. The
// tenant stays locked until the next start .
var ErrTenantUnavailable = errors.New("store: tenant unavailable")

// ErrPoolClosed: the pool is closed or closing (end of the program).
var ErrPoolClosed = errors.New("store: tenant files closed")

// ErrTenantArchived: the tenant is archived or deleted; the pool opens its
// file for nobody until it is active again. Its text is general like that of
// ErrTenantUnavailable.
var ErrTenantArchived = errors.New("store: tenant archived")

// archivedErr returns ErrTenantArchived with the general text.
func archivedErr() error { return lang.WrapError(ErrTenantArchived, "err.tenant.archived_now") }

// unavailable returns ErrTenantUnavailable with the general text.
func unavailable() error { return lang.WrapError(ErrTenantUnavailable, "err.store.tenant_unavailable") }

// TenantFiles is the pool of open data files : at most limit files stay open;
// when more are needed, the one unused longest is closed as soon as no
// transaction runs on it. Each file keeps its one connection.
//
// Opening, migration, the backup before it and the mirror run outside the lock
// of the pool, under the entry of the one tenant: requests to other tenants go
// on; concurrent requests to the same tenant wait for the same opening. A file
// that cannot be opened locks its tenant until the next start: the pool
// remembers the error, so a failing migration is tried, and backed up, only
// once.
type TenantFiles struct {
	dir     string
	limit   int
	open    func(path string, n int64) (Repository, error)
	prepare func(n int64, r Repository) error

	mu     sync.Mutex
	files  map[int64]*tenantFile
	broken map[int64]error // tenants locked until the next start, with the cause
	// retired are the archived and deleted tenants: their files are not
	// opened (Retire at the start, Archive, Reactivate, Delete)
	retired map[int64]bool
	swap    map[int64]chan struct{} // tenants whose file a restore replaces; closed when done
	clock   uint64
	closed  bool
	idle    *sync.Cond // signalled when a file is given back (Close waits)
}

type tenantFile struct {
	r     Repository
	refs  int // users, including the one opening the file
	used  uint64
	last  time.Time     // last acquire or release (closing when idle)
	stale bool          // mirror not written by Refresh; written again at the next acquire
	ready chan struct{} // closed when the opening has ended (r or err set)
	err   error         // opening failed
}

// NewTenantFiles returns the pool for the data files under dir/tenants.
// open opens one file (OpenTenant for the program); prepare runs after
// each opening, before the first transaction (mirror of the members).
func NewTenantFiles(dir string, limit int, open func(path string, n int64) (Repository, error), prepare func(n int64, r Repository) error) *TenantFiles {
	if limit < 1 {
		limit = 1
	}
	p := &TenantFiles{dir: dir, limit: limit, open: open, prepare: prepare, files: map[int64]*tenantFile{}, broken: map[int64]error{}, retired: map[int64]bool{}, swap: map[int64]chan struct{}{}}
	p.idle = sync.NewCond(&p.mu)
	return p
}

// OpenTenantRepo is the opener of the program for NewTenantFiles. A
// migration while opening goes into the operations log with its backup.
func OpenTenantRepo(path string, n int64) (Repository, error) {
	r, err := OpenTenant(path, n)
	if err != nil {
		return nil, err
	}
	if b, from, to := r.MigrationBackup(); b != "" {
		oplog.Migration.Log("from", from, "to", to, "path", b)
	}
	return r, nil
}

// Data returns the landscape of tenant n. Every transaction takes the file
// from the pool and gives it back afterwards.
func (p *TenantFiles) Data(n int64) DataStore { return tenantStore{p, n} }

// Repo runs fn with the whole data file of tenant n (mirror, file role;
// not for handlers).
func (p *TenantFiles) Repo(n int64, fn func(r Repository) error) error {
	r, release, err := p.acquire(n)
	if err != nil {
		return err
	}
	defer release()
	return fn(r)
}

// Check opens the file of tenant n if needed and returns
// ErrTenantUnavailable if it cannot be used (the server asks before the
// handler, so that every endpoint answers alike).
func (p *TenantFiles) Check(n int64) error {
	_, release, err := p.acquire(n)
	if err == nil {
		release()
	}
	return err
}

// Broken returns the cause if tenant n is locked because its file could
// not be opened; nil otherwise.
func (p *TenantFiles) Broken(n int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.broken[n]
}

// Refresh writes the mirror again into the open file of tenant n (after a
// change of members or accounts); a file that is not open gets it at its next
// opening. If writing fails, the file is marked and the mirror is written
// again before its next transaction; the error is returned for the operations
// log.
func (p *TenantFiles) Refresh(n int64) error {
	p.mu.Lock()
	f, isOpen := p.files[n]
	opening := isOpen && f.r == nil
	p.mu.Unlock()
	if !isOpen || opening || p.prepare == nil {
		return nil // a file being opened gets the mirror with its opening
	}
	err := p.Repo(n, func(r Repository) error { return p.prepare(n, r) })
	if errors.Is(err, ErrTenantArchived) {
		return nil // archived meanwhile: the mirror comes with the next opening
	}
	if err != nil && !errors.Is(err, ErrPoolClosed) && !errors.Is(err, ErrTenantUnavailable) {
		p.mu.Lock()
		if f := p.files[n]; f != nil {
			f.stale = true
		}
		p.mu.Unlock()
	}
	return err
}

// Stale says whether the mirror of the open file of tenant n waits to be
// written again (tests).
func (p *TenantFiles) Stale(n int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	f := p.files[n]
	return f != nil && f.stale
}

// OpenCount returns the number of open files (tests).
func (p *TenantFiles) OpenCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.files)
}

// OpenTenants returns the numbers of the open files, sorted.
func (p *TenantFiles) OpenTenants() []int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]int64, 0, len(p.files))
	for n := range p.files {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (p *TenantFiles) acquire(n int64) (Repository, func(), error) {
	path, err := TenantPath(p.dir, n)
	if err != nil {
		return nil, nil, err
	}
	p.mu.Lock()
	for p.swap[n] != nil && !p.closed { // a restore replaces the file: wait for it
		ch := p.swap[n]
		p.mu.Unlock()
		<-ch
		p.mu.Lock()
	}
	if p.closed {
		p.mu.Unlock()
		return nil, nil, ErrPoolClosed
	}
	if p.retired[n] {
		p.mu.Unlock()
		return nil, nil, archivedErr()
	}
	if p.broken[n] != nil {
		p.mu.Unlock()
		return nil, nil, unavailable()
	}
	f := p.files[n]
	if f == nil { // this request opens the file; others for n wait for it
		f = &tenantFile{refs: 1, ready: make(chan struct{})}
		p.files[n] = f
		p.mu.Unlock()
		r, err := p.openFile(path, n)
		p.mu.Lock()
		if err != nil {
			f.err = err
			delete(p.files, n)
			close(f.ready)
			p.idle.Broadcast()
			p.mu.Unlock()
			return nil, nil, err
		}
		f.r = r
		close(f.ready)
	} else {
		f.refs++
		if f.r == nil { // being opened by another request
			p.mu.Unlock()
			<-f.ready
			p.mu.Lock()
			if f.err != nil {
				p.mu.Unlock()
				return nil, nil, f.err
			}
		}
		if f.stale && f.refs == 1 && p.prepare != nil {
			// a mirror Refresh could not write: try again, outside the lock
			// of the pool; if it fails once more the file stays usable with
			// the old mirror and stays marked
			f.stale = false
			p.mu.Unlock()
			err := p.prepare(n, f.r)
			p.mu.Lock()
			if err != nil {
				f.stale = true
			}
		}
	}
	p.clock++
	f.used = p.clock
	f.last = time.Now()
	p.trim()
	p.mu.Unlock()
	var once sync.Once
	return f.r, func() {
		once.Do(func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			f.refs--
			f.last = time.Now()
			p.idle.Broadcast()
			if !p.closed {
				p.trim()
			}
		})
	}, nil
}

// openFile opens the file of tenant n and writes the mirror (without the
// lock of the pool). If the file cannot be opened, the tenant is locked
// until the next start and the cause goes once into the operations log;
// the caller gets the general ErrTenantUnavailable. A mirror that cannot
// be written leaves the tenant unlocked (the next request tries again).
func (p *TenantFiles) openFile(path string, n int64) (Repository, error) {
	r, err := p.open(path, n)
	if err != nil {
		p.mu.Lock()
		p.broken[n] = err
		p.mu.Unlock()
		oplog.TenantUnavailable.Log("tenant", n, "path", path, "error", err)
		return nil, unavailable()
	}
	if p.prepare != nil {
		if err := p.prepare(n, r); err != nil {
			closeRepo(r)
			oplog.MirrorFailed.Log("tenant", n, "error", err)
			return nil, unavailable()
		}
	}
	return r, nil
}

// trim closes the files unused longest while more than limit are open
// and only files without a running transaction (p.mu held).
func (p *TenantFiles) trim() {
	for len(p.files) > p.limit {
		var victim int64
		var best *tenantFile
		for n, f := range p.files {
			if f.refs == 0 && (best == nil || f.used < best.used) {
				victim, best = n, f
			}
		}
		if best == nil {
			return // all busy: close later, at the next release
		}
		closeRepo(best.r)
		delete(p.files, victim)
	}
}

// CloseIdle closes every file without a running transaction; the pool
// stays usable and opens them again when needed (tests that check which
// files a request opens).
func (p *TenantFiles) CloseIdle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for n, f := range p.files {
		if f.refs == 0 {
			closeRepo(f.r)
			delete(p.files, n)
		}
	}
}

// IdleAfter is how long a tenant file stays open without any request before
// WatchIdle closes it; IdleEvery is how often WatchIdle looks. The program
// passes both to WatchIdle; tests pass shorter times.
const (
	IdleAfter = 10 * time.Minute
	IdleEvery = time.Minute
)

// CloseIdleFor closes every file that has had no transaction running for
// at least d and returns how many it closed. A file with a running
// transaction or being opened (refs > 0) is never closed; the next request
// opens a closed file again. Nothing is written to the operations log.
func (p *TenantFiles) CloseIdleFor(d time.Duration) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0
	}
	cutoff := time.Now().Add(-d)
	c := 0
	for n, f := range p.files {
		if f.refs == 0 && f.r != nil && !f.last.After(cutoff) {
			closeRepo(f.r)
			delete(p.files, n)
			c++
		}
	}
	return c
}

// WatchIdle closes files idle for after (CloseIdleFor), looking every
// every, until ctx ends (end of the program); started by main.
func (p *TenantFiles) WatchIdle(ctx context.Context, after, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.CloseIdleFor(after)
		}
	}
}

// CloseGrace is the most time the end of the program waits for running
// transactions, for the tenant files and the central file together (main);
// with the grace time of the HTTP server (8 s) it stays below the 10
// seconds after which docker stop kills the program.
const CloseGrace = time.Second

// Close closes all open files at the end of the program (CloseWithin with
// CloseGrace).
func (p *TenantFiles) Close() { p.CloseWithin(CloseGrace) }

// CloseWithin closes all files at the end of the program: no file is opened
// any more, running transactions get up to grace to end, then every file is
// closed. It returns the number of files that were still in use when the grace
// time ran out.
func (p *TenantFiles) CloseWithin(grace time.Duration) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	deadline := time.Now().Add(grace)
	timer := time.AfterFunc(grace, func() { p.mu.Lock(); p.idle.Broadcast(); p.mu.Unlock() })
	defer timer.Stop()
	busy := func() int {
		c := 0
		for _, f := range p.files {
			if f.refs > 0 {
				c++
			}
		}
		return c
	}
	for busy() > 0 && time.Now().Before(deadline) {
		p.idle.Wait()
	}
	left := busy()
	for n, f := range p.files {
		if f.r != nil {
			closeRepo(f.r)
		}
		delete(p.files, n)
	}
	return left
}

func closeRepo(r Repository) {
	if c, ok := r.(io.Closer); ok {
		c.Close()
	}
}

type tenantStore struct {
	p *TenantFiles
	n int64
}

func (s tenantStore) run(do func(r Repository) error) error { return s.p.Repo(s.n, do) }

func (s tenantStore) View(fn func(tx DataTx) error) error {
	return s.run(func(r Repository) error { return r.View(func(tx Tx) error { return fn(tx) }) })
}

func (s tenantStore) Update(fn func(tx DataTx) error) error {
	return s.run(func(r Repository) error { return r.Update(func(tx Tx) error { return fn(tx) }) })
}

func (s tenantStore) Preview(fn func(tx DataTx) error) error {
	return s.run(func(r Repository) error { return r.Preview(func(tx Tx) error { return fn(tx) }) })
}

func (s tenantStore) Location() string {
	p, _ := TenantPath(s.p.dir, s.n)
	return p
}

// TemplateDirName is the folder of the templates for new tenants next to
// the central file (only the system administrator puts files there).
const TemplateDirName = "templates"

// TemplateAccountID is the fixed mirror account "Template": in a copy of a
// template every reference to an account of the template points to it, so that
// no name from elsewhere ends up in a tenant. Its user name cannot be given to
// a person (# is not allowed in user names).
const (
	TemplateAccountID   = "template"
	templateAccountName = "#template"
)

// templateRemap rewrites a fresh copy of a template: references to accounts
// point to the template account, maintainers by account and the audit log of
// the template go, and nothing of accounts, sessions, keys or tenants stays in
// the copy.
var templateRemap = []string{
	`UPDATE attribute_values SET changed_by = 'template' WHERE changed_by IS NOT NULL`,
	`UPDATE relation_values SET changed_by = 'template' WHERE changed_by IS NOT NULL`,
	`UPDATE import_log SET user_id = 'template' WHERE user_id IS NOT NULL`,
	`UPDATE plan_states SET created_by = 'template' WHERE created_by IS NOT NULL`,
	`UPDATE plan_states SET changed_by = 'template' WHERE changed_by IS NOT NULL`,
	`DELETE FROM element_maintainers WHERE kind = 'account'`,
	`UPDATE element_maintainers SET created_by = 'template' WHERE created_by IS NOT NULL`,
	`DELETE FROM audit_log`,
	`DELETE FROM sessions`,
	`DELETE FROM login_failures`,
	`DELETE FROM api_tokens`,
	`DELETE FROM tenant_members`,
	`DELETE FROM tenants`,
	`DELETE FROM file_role`,
	`DELETE FROM users WHERE id != 'template'`,
}

// TemplatePath returns the path of template name below dir/templates; the
// name is a plain file name, never a path.
func TemplatePath(dir, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", lang.NewError("err.store.template_name", "name", name)
	}
	p := filepath.Join(dir, TemplateDirName, name)
	if !FileExists(p) {
		return "", lang.NewError("err.store.template_missing", "path", p)
	}
	return p, nil
}

// Templates returns the file names of the templates for new tenants
// (dir/templates, files ending in .db), sorted; none if the folder is
// missing.
func (p *TenantFiles) Templates() []string {
	es, err := os.ReadDir(filepath.Join(p.dir, TemplateDirName))
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range es {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".db") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// CreateFromTemplate makes the data file of the new tenant n from template
// name (CopyTemplate), before the pool opens it for the first time. An
// unknown template and an existing file are errors; nothing stays behind.
func (p *TenantFiles) CreateFromTemplate(n int64, name string) error {
	if !slices.Contains(p.Templates(), name) {
		return lang.NewError("err.store.template_name", "name", name)
	}
	src, err := TemplatePath(p.dir, name)
	if err != nil {
		return err
	}
	dst, err := TenantPath(p.dir, n)
	if err != nil {
		return err
	}
	p.mu.Lock()
	_, open := p.files[n]
	p.mu.Unlock()
	if open {
		return lang.NewError("err.store.tenant_file_exists", "path", dst)
	}
	return CopyTemplate(src, dst, n)
}

// NoFileYet says whether tenant n has no data file yet (a new tenant
// without template: the pool creates the file at its first opening). A
// file left behind under the number is reported as an error.
func (p *TenantFiles) NoFileYet(n int64) error {
	path, err := TenantPath(p.dir, n)
	if err != nil {
		return err
	}
	if FileExists(path) {
		return lang.NewError("err.store.tenant_file_exists", "path", path)
	}
	return nil
}

// CopyTemplate makes the data file of tenant n at dst from the template src :
// a copy with VACUUM INTO, upgraded to the current schema, accounts replaced
// by the template account, the audit log empty, and then the role of tenant n.
// The template stays as it is; on an error dst is removed.
func CopyTemplate(src, dst string, n int64) (err error) {
	if FileExists(dst) {
		return lang.NewError("err.store.tenant_file_exists", "path", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(dst)
		}
	}()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(src)+"?mode=ro")
	if err != nil {
		return err
	}
	_, err = db.Exec(`VACUUM INTO ?`, dst)
	db.Close()
	if err != nil {
		return lang.WrapError(err, "err.store.template_copy", "path", src)
	}
	r, err := OpenSQLite(dst)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := remapTemplate(r.DB); err != nil {
		return lang.WrapError(err, "err.store.template_copy", "path", src)
	}
	return claimRole(r, model.FileTenant, n)
}

// TemplateInfo is a template for new tenants in the folder templates.
type TemplateInfo struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	At   time.Time `json:"at"` // time of the file
}

// TemplateList returns the templates with size and time, by name.
func (p *TenantFiles) TemplateList() []TemplateInfo {
	out := []TemplateInfo{}
	for _, name := range p.Templates() {
		fi, err := os.Stat(filepath.Join(p.dir, TemplateDirName, name))
		if err != nil {
			continue
		}
		out = append(out, TemplateInfo{Name: name, Size: fi.Size(), At: fi.ModTime()})
	}
	return out
}

// templateNameRE is the rule for the name of a new template: small letters,
// digits and hyphens, at most 40, starting with a letter or digit; the file is
// the name with .db.
var templateNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// ErrTemplateName: the name of a new template breaks templateNameRE.
var ErrTemplateName = errors.New("store: template name not allowed")

// ErrTemplateExists: a template of that name exists already.
var ErrTemplateExists = errors.New("store: template exists")

// MakeTemplate makes the template name (file name.db in the folder templates)
// from the data file of tenant n while the program runs: a consistent copy
// over a read-only connection of its own (like Backup), then stripped exactly
// like a copy for a new tenant (templateRemap: no accounts, sessions, keys,
// maintainers by account, audit log, role of the file; references to accounts
// point to the template account) and compacted, so that nothing deleted stays
// in free pages. An existing template is never overwritten; on an error
// nothing is left. The pool is not touched.
func (p *TenantFiles) MakeTemplate(n int64, name string) (TemplateInfo, error) {
	var info TemplateInfo
	if !templateNameRE.MatchString(name) {
		return info, ErrTemplateName
	}
	src, err := p.tenantFile(n)
	if err != nil {
		return info, err
	}
	dir := filepath.Join(p.dir, TemplateDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return info, err
	}
	final := filepath.Join(dir, name+".db")
	if FileExists(final) {
		return info, ErrTemplateExists
	}
	part := filepath.Join(dir, "."+name+".part") // not listed (no .db)
	os.Remove(part)
	defer os.Remove(part)
	db, err := readOnly(src)
	if err != nil {
		return info, err
	}
	_, err = db.Exec(`VACUUM INTO ?`, part)
	db.Close()
	if err != nil {
		return info, err
	}
	if err := stripTemplate(part); err != nil {
		return info, err
	}
	pdb, err := readOnly(part)
	if err != nil {
		return info, err
	}
	_, err = pdb.Exec(`VACUUM INTO ?`, final) // compacted: no deleted rows in free pages
	pdb.Close()
	if err != nil {
		os.Remove(final)
		return info, err
	}
	fi, err := os.Stat(final)
	if err != nil {
		return info, err
	}
	return TemplateInfo{Name: name + ".db", Size: fi.Size(), At: fi.ModTime()}, nil
}

// stripTemplate removes from the copy at path what a template must not
// hold (remapTemplate).
func stripTemplate(path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	return remapTemplate(db)
}

// remapTemplate rewrites a copy of a data file in one transaction
// (templateRemap): the template account first, then the references to accounts
// on it, and everything of accounts, sessions, keys, tenants, the audit log
// and the role of the file removed. Used for a new tenant from a template and
// for a new template from a tenant.
func remapTemplate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO users (id, username, display_name, role, password_hash, active, auth_source, created_at)
		VALUES (?, ?, ?, 'reader', '', 0, 'local', ?)`, TemplateAccountID, templateAccountName,
		lang.T(lang.Default, "account.template_name"), time.Now().UTC().Format(tsFormat)); err != nil {
		return err
	}
	for _, q := range templateRemap {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteTemplate deletes the template name (a file name from Templates,
// never a path). Tenants made from it are not touched.
func (p *TenantFiles) DeleteTemplate(name string) error {
	if !slices.Contains(p.Templates(), name) {
		return lang.NewError("err.store.template_name", "name", name)
	}
	path, err := TemplatePath(p.dir, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
