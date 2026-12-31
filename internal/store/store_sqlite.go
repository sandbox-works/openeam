package store

import (
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // SQLite without a C dependency

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Implementation of the storage interface with SQLite. Schema in
// migrations/*.sql, numbered, recorded in schema_migrations. The conflict rule
// stays in the application; here only values per element/relation, attribute
// and source are stored.
//
// A single connection: all accesses run one after another, as with the JSON
// file (one user at a time). Every View, Update and Preview function is a
// real database transaction; Preview is rolled back at the end.
//
// SQLite specifics (placeholders, PRAGMA, rowid) stay in this file.
// ---------------------------------------------------------------------------

//go:embed migrations/*.sql
var migrationFS embed.FS

const tsFormat = time.RFC3339Nano

// SQLiteRepo is a store in an SQLite file.
type SQLiteRepo struct {
	mu sync.Mutex
	// DB is the connection to the database; outside the package only for
	// tests and checks (direct SQL, such as when upgrading old schemas).
	DB      *sql.DB
	path    string
	backups string   // folder of the backups before a migration; "" = next to the file (BackupDir)
	upgrade struct { // set by migrate when an existing database was upgraded
		from, to int
		backup   string
	}
}

// OpenSQLite opens (or creates) the database file and applies missing
// migrations. The program opens via Open; outside the package only for
// tests and checks.
func OpenSQLite(path string) (*SQLiteRepo, error) { return openSQLiteIn(path, "") }

// openSQLiteIn is OpenSQLite with the folder for the backup before a migration
// ("" = BackupDir): a tenant data file keeps it in the backup folder of its
// tenant, where a restore finds it.
func openSQLiteIn(path, backups string) (*SQLiteRepo, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(DELETE)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	r := &SQLiteRepo{DB: db, path: path, backups: backups}
	if err := r.migrate(); err != nil {
		db.Close()
		return nil, lang.WrapError(err, "err.store.open", "path", path)
	}
	return r, nil
}

// Close closes the database connection.
func (r *SQLiteRepo) Close() error { return r.DB.Close() }

// CloseWithin closes the database at the end of the program and gives a
// running transaction up to grace to end first (the central file like the
// tenant files). After grace it closes anyway; a transaction still running
// then fails with its next statement, and SQLite rolls it back. It never
// blocks later calls for ever: the lock taken for waiting is given back as
// soon as it is held.
func (r *SQLiteRepo) CloseWithin(grace time.Duration) error {
	got, done := make(chan struct{}), make(chan struct{})
	go func() {
		r.mu.Lock()
		close(got)
		<-done
		r.mu.Unlock()
	}()
	select {
	case <-got:
	case <-time.After(grace):
	}
	err := r.DB.Close()
	close(done)
	return err
}

// Location returns the path of the database file.
func (r *SQLiteRepo) Location() string { return r.path }

// migration is a numbered schema change (file name 0001_name.sql);
// Version and SQL only for tests and checks.
type migration struct {
	Version int
	name    string
	SQL     string
}

// Migrations returns all embedded migrations in their order. Outside the
// package only for tests and checks.
func Migrations() ([]migration, error) {
	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, f := range files {
		base := filepath.Base(f)
		n, err := strconv.Atoi(strings.SplitN(base, "_", 2)[0])
		if err != nil {
			return nil, lang.NewError("err.store.migration_name", "name", base)
		}
		b, err := migrationFS.ReadFile(f)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{Version: n, name: base, SQL: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	for i, m := range out {
		if m.Version != i+1 {
			return nil, lang.NewError("err.store.migration_gap", "name", m.name)
		}
	}
	return out, nil
}

// LatestSchema returns the schema version this program brings, the number of the
// last embedded migration (0 if the migrations cannot be read).
func LatestSchema() int {
	ms, err := Migrations()
	if err != nil || len(ms) == 0 {
		return 0
	}
	return ms[len(ms)-1].Version
}

// migrate applies all migrations not yet applied, each in its own transaction.
// During the migrations the foreign key check is off, so that a migration can
// recreate and copy tables (SQLite cannot change check rules; DROP TABLE would
// otherwise delete dependent rows via ON DELETE CASCADE, such as sessions).
// Before each migration is committed, PRAGMA foreign_key_check checks that all
// references are valid; otherwise it is rolled back. The check can only be
// switched outside a transaction; there is exactly one connection
// (SetMaxOpenConns(1)).
func (r *SQLiteRepo) migrate() error {
	if _, err := r.DB.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	ms, err := Migrations()
	if err != nil {
		return err
	}
	var have int
	if err := r.DB.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&have); err != nil {
		return err
	}
	if have > len(ms) {
		return lang.NewError("err.store.schema_newer", "have", have, "known", len(ms))
	}
	if have == len(ms) {
		return nil
	}
	if have > 0 { // an existing database: no upgrade without a backup
		p, err := r.backupBeforeMigration(have, len(ms), time.Now())
		if err != nil {
			return err
		}
		r.upgrade.from, r.upgrade.to, r.upgrade.backup = have, len(ms), p
	}
	if _, err := r.DB.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer r.DB.Exec(`PRAGMA foreign_keys = ON`)
	for _, m := range ms[have:] {
		tx, err := r.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(m.SQL); err != nil {
			tx.Rollback()
			return lang.WrapError(err, "err.store.migration", "name", m.name)
		}
		if err := foreignKeyCheck(tx); err != nil {
			tx.Rollback()
			return lang.WrapError(err, "err.store.migration", "name", m.name)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			m.Version, time.Now().UTC().Format(tsFormat)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// foreignKeyCheck returns an error if a reference points nowhere.
func foreignKeyCheck(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent string
		var rowid sql.NullInt64
		var fk int
		if err := rows.Scan(&table, &rowid, &parent, &fk); err != nil {
			return err
		}
		return lang.NewError("err.store.dangling", "table", table, "row", rowid.Int64, "parent", parent)
	}
	return rows.Err()
}

// SchemaCurrent checks that a repository has the schema of this program
// (status check of the central file in multi-tenant mode): for SQLite the
// highest migration in the file is the last one the program knows; the
// JSON store has no schema.
func SchemaCurrent(r Repository) error {
	db, ok := r.(*SQLiteRepo)
	if !ok {
		return nil
	}
	ms, err := Migrations()
	if err != nil {
		return err
	}
	v, err := db.SchemaVersion()
	if err != nil {
		return err
	}
	if v != len(ms) {
		return fmt.Errorf("store: schema version %d, the program expects %d", v, len(ms))
	}
	return nil
}

// SchemaVersion returns the highest applied migration (start line, tests and checks).
func (r *SQLiteRepo) SchemaVersion() (int, error) {
	var v int
	err := r.DB.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v)
	return v, err
}

func (r *SQLiteRepo) run(fn func(tx Tx) error, commit bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	stx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	t := &sqliteTx{tx: stx, srcID: map[string]string{}}
	if err := fn(t); err != nil {
		stx.Rollback()
		return err
	}
	if !commit {
		return stx.Rollback()
	}
	return stx.Commit()
}

// View runs fn read-only in a database transaction.
func (r *SQLiteRepo) View(fn func(tx Tx) error) error { return r.run(fn, false) }

// Update runs fn in one database transaction and commits it if fn returns nil.
func (r *SQLiteRepo) Update(fn func(tx Tx) error) error { return r.run(fn, true) }

// Preview runs fn in a database transaction and always rolls it back.
func (r *SQLiteRepo) Preview(fn func(tx Tx) error) error { return r.run(fn, false) }

// NewUUID creates a random UUID (version 4) for database IDs.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type sqliteTx struct {
	tx    *sql.Tx
	srcID map[string]string // source -> ID, cache per transaction
}

// sourceID returns the ID of the source and creates it without a priority if needed.
func (t *sqliteTx) sourceID(name string) (string, error) {
	if id, ok := t.srcID[name]; ok {
		return id, nil
	}
	var id string
	err := t.tx.QueryRow(`SELECT id FROM sources WHERE name = ?`, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		id = NewUUID()
		_, err = t.tx.Exec(`INSERT INTO sources (id, name, priority) VALUES (?, ?, NULL)`, id, name)
	}
	if err != nil {
		return "", err
	}
	t.srcID[name] = id
	return id, nil
}

// storedValue is a row from attribute_values or relation_values.
type storedValue struct {
	owner, attr, source, v, at, by, via string
}

// readValues reads the values (table attribute_values or relation_values)
// for the owner IDs in where/args, in the order of creation.
func (t *sqliteTx) readValues(table, ownerCol, where string, args ...any) (map[string]map[string][]model.Value, error) {
	rows, err := t.tx.Query(`SELECT v.`+ownerCol+`, v.attribute, s.name, v.value, v.updated_at, COALESCE(v.changed_by, ''), v.via
		FROM `+table+` v JOIN sources s ON s.id = v.source_id `+where+` ORDER BY v.rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string][]model.Value{}
	for rows.Next() {
		var sv storedValue
		if err := rows.Scan(&sv.owner, &sv.attr, &sv.source, &sv.v, &sv.at, &sv.by, &sv.via); err != nil {
			return nil, err
		}
		at, err := time.Parse(tsFormat, sv.at)
		if err != nil {
			return nil, lang.WrapError(err, "err.store.time", "value", sv.at)
		}
		if out[sv.owner] == nil {
			out[sv.owner] = map[string][]model.Value{}
		}
		out[sv.owner][sv.attr] = append(out[sv.owner][sv.attr], model.Value{Source: sv.source, V: sv.v, At: at, By: sv.by, Via: sv.via})
	}
	return out, rows.Err()
}

// writeValues matches the stored values of an owner with attrs: insert new
// ones, update changed ones, delete removed ones. The only place where values
// are overwritten: the entry in the history table will be added here later.
func (t *sqliteTx) writeValues(table, ownerCol, owner string, attrs map[string][]model.Value) error {
	old, err := t.readValues(table, ownerCol, `WHERE v.`+ownerCol+` = ?`, owner)
	if err != nil {
		return err
	}
	type k struct{ attr, src string }
	have := map[k]model.Value{}
	for a, vs := range old[owner] {
		for _, v := range vs {
			have[k{a, v.Source}] = v
		}
	}
	want := map[k]bool{}
	names := make([]string, 0, len(attrs))
	for a := range attrs {
		names = append(names, a)
	}
	sort.Strings(names)
	for _, a := range names {
		for _, v := range attrs[a] {
			key := k{a, v.Source}
			want[key] = true
			o, ok := have[key]
			if ok && o.V == v.V && o.At.Equal(v.At) && o.By == v.By && o.Via == v.Via {
				continue
			}
			sid, err := t.sourceID(v.Source)
			if err != nil {
				return err
			}
			at := v.At.Format(tsFormat)
			if ok {
				_, err = t.tx.Exec(`UPDATE `+table+` SET value = ?, updated_at = ?, changed_by = ?, via = ? WHERE `+ownerCol+` = ? AND attribute = ? AND source_id = ?`,
					v.V, at, nullStr(v.By), v.Via, owner, a, sid)
			} else {
				_, err = t.tx.Exec(`INSERT INTO `+table+` (`+ownerCol+`, attribute, source_id, value, updated_at, changed_by, via) VALUES (?, ?, ?, ?, ?, ?, ?)`,
					owner, a, sid, v.V, at, nullStr(v.By), v.Via)
			}
			if err != nil {
				return err
			}
		}
	}
	for key := range have {
		if want[key] {
			continue
		}
		sid, err := t.sourceID(key.src)
		if err != nil {
			return err
		}
		if _, err := t.tx.Exec(`DELETE FROM `+table+` WHERE `+ownerCol+` = ? AND attribute = ? AND source_id = ?`, owner, key.attr, sid); err != nil {
			return err
		}
	}
	return nil
}

// --- Elements ---

func (t *sqliteTx) elements(where string, args ...any) ([]*model.Element, error) {
	rows, err := t.tx.Query(`SELECT id, key, type FROM elements `+where+` ORDER BY key`, args...)
	if err != nil {
		return nil, err
	}
	type row struct{ id, key, typ string }
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.key, &r.typ); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return []*model.Element{}, nil
	}
	vw := ""
	var vargs []any
	if len(list) == 1 {
		vw, vargs = `WHERE v.element_id = ?`, []any{list[0].id}
	}
	vals, err := t.readValues("attribute_values", "element_id", vw, vargs...)
	if err != nil {
		return nil, err
	}
	out := make([]*model.Element, 0, len(list))
	for _, r := range list {
		attrs := vals[r.id]
		if attrs == nil {
			attrs = map[string][]model.Value{}
		}
		out = append(out, &model.Element{Key: r.key, Type: r.typ, Attrs: attrs})
	}
	return out, nil
}

func (t *sqliteTx) Element(key string) (*model.Element, error) {
	l, err := t.elements(`WHERE key = ?`, key)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (t *sqliteTx) Elements() ([]*model.Element, error) { return t.elements("") }

func (t *sqliteTx) ElementCount() (int, error) {
	var n int
	err := t.tx.QueryRow(`SELECT COUNT(*) FROM elements`).Scan(&n)
	return n, err
}

func (t *sqliteTx) elementID(key string) (string, error) {
	var id string
	err := t.tx.QueryRow(`SELECT id FROM elements WHERE key = ?`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (t *sqliteTx) PutElement(e *model.Element) error {
	if model.HasBothDates(e) {
		old, err := t.Element(e.Key)
		if err != nil {
			return err
		}
		prio, err := t.Sources()
		if err != nil {
			return err
		}
		if err := model.CheckDates(prio, old, e); err != nil {
			return err
		}
	}
	id, err := t.elementID(e.Key)
	if err != nil {
		return err
	}
	if id == "" {
		id = NewUUID()
		_, err = t.tx.Exec(`INSERT INTO elements (id, key, type, created_at) VALUES (?, ?, ?, ?)`,
			id, e.Key, e.Type, time.Now().UTC().Format(tsFormat))
	} else {
		_, err = t.tx.Exec(`UPDATE elements SET type = ? WHERE id = ?`, e.Type, id)
	}
	if err != nil {
		return err
	}
	return t.writeValues("attribute_values", "element_id", id, e.Attrs)
}

// DeleteElement: values and relations disappear via the cascading delete of
// the foreign keys.
func (t *sqliteTx) DeleteElement(key string) error {
	_, err := t.tx.Exec(`DELETE FROM elements WHERE key = ?`, key)
	return err
}

// --- Relations ---

func (t *sqliteTx) relations(where string, args ...any) ([]*model.Relation, error) {
	rows, err := t.tx.Query(`SELECT r.id, r.type, f.key, o.key, COALESCE(s.name, '') FROM relations r
		JOIN elements f ON f.id = r.from_id JOIN elements o ON o.id = r.to_id
		LEFT JOIN sources s ON s.id = r.created_by_source `+where+` ORDER BY r.seq`, args...)
	if err != nil {
		return nil, err
	}
	var out []*model.Relation
	for rows.Next() {
		r := &model.Relation{}
		if err := rows.Scan(&r.ID, &r.Type, &r.From, &r.To, &r.CreatedBySource); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return []*model.Relation{}, nil
	}
	vw := ""
	var vargs []any
	if len(out) == 1 {
		vw, vargs = `WHERE v.relation_id = ?`, []any{out[0].ID}
	}
	vals, err := t.readValues("relation_values", "relation_id", vw, vargs...)
	if err != nil {
		return nil, err
	}
	for _, r := range out {
		r.Attrs = vals[r.ID]
		if r.Attrs == nil {
			r.Attrs = map[string][]model.Value{}
		}
	}
	return out, nil
}

func (t *sqliteTx) Relation(id string) (*model.Relation, error) {
	l, err := t.relations(`WHERE r.id = ?`, id)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (t *sqliteTx) Relations() ([]*model.Relation, error) { return t.relations("") }

func (t *sqliteTx) PutRelation(r *model.Relation) error {
	ids := [2]string{}
	for i, k := range []string{r.From, r.To} {
		id, err := t.elementID(k)
		if err != nil {
			return err
		}
		if id == "" {
			return lang.NewError("err.store.relation_end", "id", r.ID, "key", k)
		}
		ids[i] = id
	}
	var exists int
	if err := t.tx.QueryRow(`SELECT COUNT(*) FROM relations WHERE id = ?`, r.ID).Scan(&exists); err != nil {
		return err
	}
	var err error
	if exists == 0 {
		if err := model.CheckRing(r, t.partOfEdges); err != nil {
			return err
		}
		var src any // source that creates it; NULL if none
		if r.CreatedBySource != "" {
			id, err := t.sourceID(r.CreatedBySource)
			if err != nil {
				return err
			}
			src = id
		}
		_, err = t.tx.Exec(`INSERT INTO relations (id, seq, type, from_id, to_id, created_at, created_by_source)
			VALUES (?, (SELECT COALESCE(MAX(seq), 0) + 1 FROM relations), ?, ?, ?, ?, ?)`,
			r.ID, r.Type, ids[0], ids[1], time.Now().UTC().Format(tsFormat), src)
	} else {
		_, err = t.tx.Exec(`UPDATE relations SET type = ?, from_id = ?, to_id = ? WHERE id = ?`, r.Type, ids[0], ids[1], r.ID)
	}
	if err != nil {
		return err
	}
	return t.writeValues("relation_values", "relation_id", r.ID, r.Attrs)
}

// partOfEdges returns all 'is part of' relations as key → parent keys
// (for model.CheckRing).
func (t *sqliteTx) partOfEdges() (map[string][]string, error) {
	rows, err := t.tx.Query(`SELECT f.key, p.key FROM relations r
		JOIN elements f ON f.id = r.from_id JOIN elements p ON p.id = r.to_id
		WHERE r.type = ?`, model.RelPartOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	up := map[string][]string{}
	for rows.Next() {
		var c, p string
		if err := rows.Scan(&c, &p); err != nil {
			return nil, err
		}
		up[c] = append(up[c], p)
	}
	return up, rows.Err()
}

func (t *sqliteTx) DeleteRelation(id string) error {
	_, err := t.tx.Exec(`DELETE FROM relations WHERE id = ?`, id)
	return err
}

// --- Sources, audit log, mappings ---

// Sources returns only sources with a set priority (like the JSON file).
func (t *sqliteTx) Sources() (map[string]int, error) {
	rows, err := t.tx.Query(`SELECT name, priority FROM sources WHERE priority IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var n string
		var p int
		if err := rows.Scan(&n, &p); err != nil {
			return nil, err
		}
		out[n] = p
	}
	return out, rows.Err()
}

func (t *sqliteTx) SetSource(name string, priority int) error {
	id, err := t.sourceID(name)
	if err != nil {
		return err
	}
	_, err = t.tx.Exec(`UPDATE sources SET priority = ? WHERE id = ?`, priority, id)
	return err
}

func (t *sqliteTx) Imports() ([]model.ImportLog, error) {
	rows, err := t.tx.Query(`SELECT l.time, l.file, l.sheet, COALESCE(s.name, ''), l.target, l.new_count, l.changed_count,
		l.unchanged_count, l.error_count, l.conflict_count, COALESCE(l.user_id, ''), l.kind
		FROM import_log l LEFT JOIN sources s ON s.id = l.source_id ORDER BY l.seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ImportLog{}
	for rows.Next() {
		var l model.ImportLog
		var at string
		if err := rows.Scan(&at, &l.File, &l.Sheet, &l.Source, &l.Target, &l.New, &l.Changed, &l.Unchanged, &l.Errors, &l.Conflicts, &l.User, &l.Kind); err != nil {
			return nil, err
		}
		if l.Time, err = time.Parse(tsFormat, at); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (t *sqliteTx) AddImport(l model.ImportLog) error {
	var src any
	if l.Source != "" {
		id, err := t.sourceID(l.Source)
		if err != nil {
			return err
		}
		src = id
	}
	_, err := t.tx.Exec(`INSERT INTO import_log (id, seq, time, file, sheet, source_id, target, new_count, changed_count,
		unchanged_count, error_count, conflict_count, user_id, kind)
		VALUES (?, (SELECT COALESCE(MAX(seq), 0) + 1 FROM import_log), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), l.Time.Format(tsFormat), l.File, l.Sheet, src, l.Target, l.New, l.Changed, l.Unchanged, l.Errors, l.Conflicts, nullStr(l.User), importKind(l.Kind))
	return err
}

func (t *sqliteTx) Mapping(key string) (map[string]string, error) {
	var raw string
	err := t.tx.QueryRow(`SELECT mapping FROM column_mappings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, err
	}
	return m, nil
}

func (t *sqliteTx) SetMapping(key string, m map[string]string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = t.tx.Exec(`INSERT INTO column_mappings (key, mapping) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET mapping = excluded.mapping`, key, string(b))
	return err
}

// Reset deletes all landscape data; the schema stays, and so do accounts,
// sessions, failed attempts and the audit log.
func (t *sqliteTx) Reset() error {
	for _, tbl := range []string{"plan_states", "element_maintainers", "relation_values", "relations", "attribute_values", "elements", "import_log", "column_mappings", "sources"} {
		if _, err := t.tx.Exec(`DELETE FROM ` + tbl); err != nil {
			return err
		}
	}
	t.srcID = map[string]string{}
	return nil
}

// --- Accounts, sessions, failed attempts, audit log ---

// nullStr: empty text becomes NULL (foreign keys on accounts).
func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullTime: zero value becomes NULL, otherwise RFC 3339.
func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Format(tsFormat)
}

func parseNullTime(s sql.NullString) (time.Time, error) {
	if !s.Valid {
		return time.Time{}, nil
	}
	return time.Parse(tsFormat, s.String)
}

func parseTimes(dst []*time.Time, src []string) error {
	for i, s := range src {
		t, err := time.Parse(tsFormat, s)
		if err != nil {
			return lang.WrapError(err, "err.store.time", "value", s)
		}
		*dst[i] = t
	}
	return nil
}

const userCols = `id, username, display_name, role, password_hash, active, auth_source, external_id, created_at, last_login_at, must_change_password, kind, language, last_tenant, password_reset_at`

func (t *sqliteTx) users(where string, args ...any) ([]*model.User, error) {
	rows, err := t.tx.Query(`SELECT `+userCols+` FROM users `+where+` ORDER BY username`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.User{}
	for rows.Next() {
		u := &model.User{}
		var created, kind, reset string
		var last sql.NullString
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.PasswordHash, &u.Active,
			&u.AuthSource, &u.ExternalID, &created, &last, &u.MustChangePassword, &kind, &u.Language, &u.LastTenant, &reset); err != nil {
			return nil, err
		}
		if kind == model.KindService { // column role does not count for service accounts (migration 5)
			u.Kind, u.Role = model.KindService, ""
		}
		if err := parseTimes([]*time.Time{&u.CreatedAt}, []string{created}); err != nil {
			return nil, err
		}
		if u.LastLoginAt, err = parseNullTime(last); err != nil {
			return nil, err
		}
		if reset != "" {
			if u.PasswordResetAt, err = time.Parse(tsFormat, reset); err != nil {
				return nil, err
			}
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (t *sqliteTx) oneUser(where string, args ...any) (*model.User, error) {
	l, err := t.users(where, args...)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (t *sqliteTx) User(id string) (*model.User, error) { return t.oneUser(`WHERE id = ?`, id) }
func (t *sqliteTx) UserByName(name string) (*model.User, error) {
	return t.oneUser(`WHERE username = ?`, name)
}
func (t *sqliteTx) Users() ([]*model.User, error) { return t.users("") }

func (t *sqliteTx) UserCount() (int, error) {
	var n int
	err := t.tx.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (t *sqliteTx) PutUser(u *model.User) error {
	var other string
	err := t.tx.QueryRow(`SELECT id FROM users WHERE username = ? AND id <> ?`, u.Username, u.ID).Scan(&other)
	if err == nil {
		return lang.NewError("err.store.username_taken", "name", u.Username)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	role, kind := u.Role, model.KindPerson
	if u.Kind == model.KindService {
		// The check rule of the column role (migration 2) requires a role; for
		// service accounts it does not count and becomes empty again on reading.
		role, kind = model.RoleReader, model.KindService
	} else if u.Kind != "" {
		return lang.NewError("err.store.account_kind", "name", u.Username, "kind", u.Kind)
	}
	resetAt := ""
	if !u.PasswordResetAt.IsZero() {
		resetAt = u.PasswordResetAt.Format(tsFormat)
	}
	_, err = t.tx.Exec(`INSERT INTO users (`+userCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET username = excluded.username, display_name = excluded.display_name,
		role = excluded.role, password_hash = excluded.password_hash, active = excluded.active,
		auth_source = excluded.auth_source, external_id = excluded.external_id,
		created_at = excluded.created_at, last_login_at = excluded.last_login_at,
		must_change_password = excluded.must_change_password, kind = excluded.kind,
		language = excluded.language, last_tenant = excluded.last_tenant,
		password_reset_at = excluded.password_reset_at`,
		u.ID, u.Username, u.DisplayName, role, u.PasswordHash, u.Active, u.AuthSource, u.ExternalID,
		u.CreatedAt.Format(tsFormat), nullTime(u.LastLoginAt), u.MustChangePassword, kind, u.Language, u.LastTenant, resetAt)
	return err
}

func (t *sqliteTx) Session(idHash string) (*model.Session, error) {
	s := &model.Session{IDHash: idHash}
	var c, l, e string
	err := t.tx.QueryRow(`SELECT user_id, created_at, last_seen_at, expires_at, tenant_id FROM sessions WHERE id_hash = ?`, idHash).
		Scan(&s.UserID, &c, &l, &e, &s.TenantID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := parseTimes([]*time.Time{&s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt}, []string{c, l, e}); err != nil {
		return nil, err
	}
	return s, nil
}

func (t *sqliteTx) PutSession(s *model.Session) error {
	_, err := t.tx.Exec(`INSERT INTO sessions (id_hash, user_id, created_at, last_seen_at, expires_at, tenant_id) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id_hash) DO UPDATE SET user_id = excluded.user_id, created_at = excluded.created_at,
		last_seen_at = excluded.last_seen_at, expires_at = excluded.expires_at, tenant_id = excluded.tenant_id`,
		s.IDHash, s.UserID, s.CreatedAt.Format(tsFormat), s.LastSeenAt.Format(tsFormat), s.ExpiresAt.Format(tsFormat), s.TenantID)
	return err
}

func (t *sqliteTx) DeleteSession(idHash string) error {
	_, err := t.tx.Exec(`DELETE FROM sessions WHERE id_hash = ?`, idHash)
	return err
}

func (t *sqliteTx) DeleteUserSessions(userID string) error {
	_, err := t.tx.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// DeleteExpiredSessions compares in Go, not in SQL: the timestamps are
// text with a time zone and cannot be compared safely as text.
func (t *sqliteTx) DeleteExpiredSessions(now, idleBefore time.Time) error {
	rows, err := t.tx.Query(`SELECT id_hash, last_seen_at, expires_at FROM sessions`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var h, l, e string
		if err := rows.Scan(&h, &l, &e); err != nil {
			rows.Close()
			return err
		}
		var last, exp time.Time
		if err := parseTimes([]*time.Time{&last, &exp}, []string{l, e}); err != nil {
			rows.Close()
			return err
		}
		if !exp.After(now) || !last.After(idleBefore) {
			gone = append(gone, h)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, h := range gone {
		if err := t.DeleteSession(h); err != nil {
			return err
		}
	}
	return nil
}

func (t *sqliteTx) LoginFailure(username, remote string) (*model.LoginFailure, error) {
	f := &model.LoginFailure{Username: username, Remote: remote}
	var locked sql.NullString
	var last string
	err := t.tx.QueryRow(`SELECT count, locked_until, last_at FROM login_failures WHERE username = ? AND remote = ?`,
		username, remote).Scan(&f.Count, &locked, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if f.LockedUntil, err = parseNullTime(locked); err != nil {
		return nil, err
	}
	if err := parseTimes([]*time.Time{&f.LastAt}, []string{last}); err != nil {
		return nil, err
	}
	return f, nil
}

func (t *sqliteTx) PutLoginFailure(f *model.LoginFailure) error {
	_, err := t.tx.Exec(`INSERT INTO login_failures (username, remote, count, locked_until, last_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (username, remote) DO UPDATE SET count = excluded.count, locked_until = excluded.locked_until,
		last_at = excluded.last_at`,
		f.Username, f.Remote, f.Count, nullTime(f.LockedUntil), f.LastAt.Format(tsFormat))
	return err
}

func (t *sqliteTx) DeleteLoginFailure(username, remote string) error {
	_, err := t.tx.Exec(`DELETE FROM login_failures WHERE username = ? AND remote = ?`, username, remote)
	return err
}

func (t *sqliteTx) ClearLoginFailures(username string) error {
	_, err := t.tx.Exec(`DELETE FROM login_failures WHERE username = ?`, username)
	return err
}

func (t *sqliteTx) AddAudit(e model.AuditEntry) error {
	dm := ""
	if e.Msg != nil {
		b, err := json.Marshal(e.Msg)
		if err != nil {
			return err
		}
		dm = string(b)
	}
	_, err := t.tx.Exec(`INSERT INTO audit_log (id, seq, time, at, user_id, action, object, detail, remote, detail_msg)
		VALUES (?, (SELECT COALESCE(MAX(seq), 0) + 1 FROM audit_log), ?, ?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), e.Time.Format(tsFormat), e.Time.UnixMilli(), nullStr(e.UserID), e.Action, e.Object, e.Detail, e.Remote, dm)
	return err
}

func (t *sqliteTx) Audit() ([]model.AuditEntry, error) {
	return t.auditRows(`ORDER BY seq`)
}

func (t *sqliteTx) AuditQuery(f AuditFilter) ([]model.AuditEntry, int, error) {
	var where []string
	var args []any
	if !f.From.IsZero() {
		where, args = append(where, "at >= ?"), append(args, f.From.UnixMilli())
	}
	if !f.To.IsZero() {
		where, args = append(where, "at < ?"), append(args, f.To.UnixMilli())
	}
	switch f.UserID {
	case "":
	case AuditNoUser:
		where = append(where, "user_id IS NULL")
	default:
		where, args = append(where, "user_id = ?"), append(args, f.UserID)
	}
	if f.Action != "" {
		where, args = append(where, "action = ?"), append(args, f.Action)
	}
	cond := ""
	if len(where) > 0 {
		cond = "WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := t.tx.QueryRow(`SELECT COUNT(*) FROM audit_log `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit == 0 {
		limit = -1
	}
	out, err := t.auditRows(cond+` ORDER BY seq DESC LIMIT ? OFFSET ?`, append(args, limit, f.Offset)...)
	return out, total, err
}

func (t *sqliteTx) auditRows(rest string, args ...any) ([]model.AuditEntry, error) {
	rows, err := t.tx.Query(`SELECT seq, time, COALESCE(user_id, ''), action, object, detail, remote, detail_msg FROM audit_log `+rest, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AuditEntry{}
	for rows.Next() {
		var e model.AuditEntry
		var at, dm string
		if err := rows.Scan(&e.Seq, &at, &e.UserID, &e.Action, &e.Object, &e.Detail, &e.Remote, &dm); err != nil {
			return nil, err
		}
		if dm != "" {
			e.Msg = &lang.Msg{}
			if err := json.Unmarshal([]byte(dm), e.Msg); err != nil {
				return nil, lang.WrapError(err, "err.store.audit_msg", "seq", e.Seq)
			}
		}
		if err := parseTimes([]*time.Time{&e.Time}, []string{at}); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- Access keys (migration 5) ---

const tokenCols = `id, user_id, label, role, source, types, secret_hash, created_at, created_by, expires_at,
	revoked_at, revoked_by, expiry_noted_at, rejected_noted_at, last_used_at, last_used_from, tenant_id`

func (t *sqliteTx) tokens(where string, args ...any) ([]*model.APIToken, error) {
	rows, err := t.tx.Query(`SELECT `+tokenCols+` FROM api_tokens `+where+` ORDER BY created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.APIToken{}
	for rows.Next() {
		k := &model.APIToken{}
		var types, created, expires string
		var revoked, revokedBy, noted, rejected, used sql.NullString
		if err := rows.Scan(&k.ID, &k.UserID, &k.Label, &k.Role, &k.Source, &types, &k.SecretHash, &created,
			&k.CreatedBy, &expires, &revoked, &revokedBy, &noted, &rejected, &used, &k.LastUsedFrom, &k.TenantID); err != nil {
			return nil, err
		}
		k.Types = splitList(types)
		k.RevokedBy = revokedBy.String
		if err := parseTimes([]*time.Time{&k.CreatedAt, &k.ExpiresAt}, []string{created, expires}); err != nil {
			return nil, err
		}
		for _, p := range []struct {
			dst *time.Time
			src sql.NullString
		}{{&k.RevokedAt, revoked}, {&k.ExpiryNotedAt, noted}, {&k.RejectedNotedAt, rejected}, {&k.LastUsedAt, used}} {
			if *p.dst, err = parseNullTime(p.src); err != nil {
				return nil, err
			}
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (t *sqliteTx) Token(id string) (*model.APIToken, error) {
	l, err := t.tokens(`WHERE id = ?`, id)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (t *sqliteTx) Tokens() ([]*model.APIToken, error) { return t.tokens("") }

func (t *sqliteTx) PutToken(k *model.APIToken) error {
	var revokedBy any
	if k.RevokedBy != "" {
		revokedBy = k.RevokedBy
	}
	_, err := t.tx.Exec(`INSERT INTO api_tokens (`+tokenCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET user_id = excluded.user_id, label = excluded.label, role = excluded.role,
		source = excluded.source, types = excluded.types, secret_hash = excluded.secret_hash,
		created_at = excluded.created_at, created_by = excluded.created_by, expires_at = excluded.expires_at,
		revoked_at = excluded.revoked_at, revoked_by = excluded.revoked_by,
		expiry_noted_at = excluded.expiry_noted_at, rejected_noted_at = excluded.rejected_noted_at,
		last_used_at = excluded.last_used_at, last_used_from = excluded.last_used_from, tenant_id = excluded.tenant_id`,
		k.ID, k.UserID, k.Label, k.Role, k.Source, strings.Join(k.Types, ","), k.SecretHash,
		k.CreatedAt.Format(tsFormat), k.CreatedBy, k.ExpiresAt.Format(tsFormat),
		nullTime(k.RevokedAt), revokedBy, nullTime(k.ExpiryNotedAt), nullTime(k.RejectedNotedAt),
		nullTime(k.LastUsedAt), k.LastUsedFrom, k.TenantID)
	return err
}

// splitList: "a,b" -> [a b], "" -> empty list.
func splitList(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, ",") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// --- Maintaining accounts (migration 0008) ---

func (t *sqliteTx) Maintainers() (map[string][]Maintainer, error) {
	rows, err := t.tx.Query(`SELECT e.key, m.kind, m.ref, m.created_at, COALESCE(m.created_by, '')
		FROM element_maintainers m JOIN elements e ON e.id = m.element_id ORDER BY e.key, m.kind, m.ref`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Maintainer{}
	for rows.Next() {
		var key, at string
		var m Maintainer
		if err := rows.Scan(&key, &m.Kind, &m.Ref, &at, &m.By); err != nil {
			return nil, err
		}
		if m.At, err = time.Parse(tsFormat, at); err != nil {
			return nil, err
		}
		out[key] = append(out[key], m)
	}
	return out, rows.Err()
}

func (t *sqliteTx) SetMaintainers(key string, ms []Maintainer) error {
	id, err := t.elementID(key)
	if err != nil {
		return err
	}
	if id == "" {
		return lang.NewError("err.store.maint_element", "key", key)
	}
	if err := checkMaintainers(key, ms); err != nil {
		return err
	}
	for _, m := range ms {
		if m.Kind != MaintAccount {
			continue
		}
		if u, err := t.User(m.Ref); err != nil {
			return err
		} else if u == nil {
			return lang.NewError("err.store.maint_account", "key", key, "id", m.Ref)
		}
	}
	if _, err := t.tx.Exec(`DELETE FROM element_maintainers WHERE element_id = ?`, id); err != nil {
		return err
	}
	for _, m := range ms {
		if _, err := t.tx.Exec(`INSERT INTO element_maintainers (element_id, kind, ref, created_at, created_by) VALUES (?, ?, ?, ?, ?)`,
			id, m.Kind, m.Ref, m.At.UTC().Format(tsFormat), nullStr(m.By)); err != nil {
			return err
		}
	}
	return nil
}

// --- Plan states ---

func (t *sqliteTx) PlanStates() ([]*model.PlanState, error) {
	rows, err := t.tx.Query(`SELECT id, name, ref_date, description, created_at, COALESCE(created_by, ''), changed_at, COALESCE(changed_by, '')
		FROM plan_states`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.PlanState{}
	for rows.Next() {
		var p model.PlanState
		var created, changed string
		if err := rows.Scan(&p.ID, &p.Name, &p.Date, &p.Description, &created, &p.CreatedBy, &changed, &p.ChangedBy); err != nil {
			return nil, err
		}
		if p.CreatedAt, err = time.Parse(tsFormat, created); err != nil {
			return nil, err
		}
		if p.ChangedAt, err = time.Parse(tsFormat, changed); err != nil {
			return nil, err
		}
		out = append(out, &p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortPlanStates(out)
	return out, nil
}

func (t *sqliteTx) PutPlanState(p *model.PlanState) error {
	if err := model.CheckPlanState(p); err != nil {
		return err
	}
	key := model.PlanNameKey(p.Name)
	var other string
	switch err := t.tx.QueryRow(`SELECT id FROM plan_states WHERE name_key = ? AND id <> ?`, key, p.ID).Scan(&other); {
	case err == nil:
		return model.PlanNameTaken(p.Name)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	for _, by := range []string{p.CreatedBy, p.ChangedBy} {
		if by == "" {
			continue
		}
		if u, err := t.User(by); err != nil {
			return err
		} else if u == nil {
			return lang.NewError("err.store.plan_account", "id", p.ID, "account", by)
		}
	}
	_, err := t.tx.Exec(`INSERT INTO plan_states (id, name, name_key, ref_date, description, created_at, created_by, changed_at, changed_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, name_key = excluded.name_key, ref_date = excluded.ref_date,
			description = excluded.description, created_at = excluded.created_at, created_by = excluded.created_by,
			changed_at = excluded.changed_at, changed_by = excluded.changed_by`,
		p.ID, p.Name, key, p.Date, p.Description, p.CreatedAt.UTC().Format(tsFormat), nullStr(p.CreatedBy),
		p.ChangedAt.UTC().Format(tsFormat), nullStr(p.ChangedBy))
	return err
}

func (t *sqliteTx) DeletePlanState(id string) error {
	_, err := t.tx.Exec(`DELETE FROM plan_states WHERE id = ?`, id)
	return err
}

// --- Tenants and memberships (multi-tenant mode, migration 12) ---

func (t *sqliteTx) tenants(where string, args ...any) ([]*model.Tenant, error) {
	rows, err := t.tx.Query(`SELECT id, name, created_at, status, generation, archived_at, deleted_at FROM tenants `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.Tenant{}
	for rows.Next() {
		var tn model.Tenant
		var at, archived, deleted string
		if err := rows.Scan(&tn.ID, &tn.Name, &at, &tn.Status, &tn.Generation, &archived, &deleted); err != nil {
			return nil, err
		}
		if tn.CreatedAt, err = time.Parse(tsFormat, at); err != nil {
			return nil, err
		}
		if tn.ArchivedAt, err = optTime(archived); err != nil {
			return nil, err
		}
		if tn.DeletedAt, err = optTime(deleted); err != nil {
			return nil, err
		}
		out = append(out, &tn)
	}
	return out, rows.Err()
}

func (t *sqliteTx) Tenants() ([]*model.Tenant, error) { return t.tenants("") }

func (t *sqliteTx) Tenant(id int64) (*model.Tenant, error) {
	l, err := t.tenants(`WHERE id = ?`, id)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (t *sqliteTx) CreateTenant(tn *model.Tenant) error {
	var other int64
	switch err := t.tx.QueryRow(`SELECT id FROM tenants WHERE name = ?`, tn.Name).Scan(&other); {
	case err == nil:
		return lang.NewError("err.store.tenant_name_taken", "name", tn.Name)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	res, err := t.tx.Exec(`INSERT INTO tenants (name, created_at) VALUES (?, ?)`, tn.Name, tn.CreatedAt.UTC().Format(tsFormat))
	if err != nil {
		return err
	}
	tn.ID, err = res.LastInsertId()
	tn.Status = model.TenantActive
	return err
}

// optTime reads a time column that is empty when not set.
func optTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(tsFormat, s)
}

func (t *sqliteTx) BumpTenantGeneration(id int64) (int64, error) {
	var g int64
	err := t.tx.QueryRow(`UPDATE tenants SET generation = generation + 1 WHERE id = ? RETURNING generation`, id).Scan(&g)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, lang.NewError("err.store.tenant_unknown")
	}
	return g, err
}

func (t *sqliteTx) SetTenantStatus(id int64, status string, at time.Time) error {
	stamp := at.UTC().Format(tsFormat)
	var set string
	args := []any{status}
	switch status {
	case model.TenantActive:
		set = `archived_at = ''`
	case model.TenantArchived:
		set, args = `archived_at = ?`, append(args, stamp)
	case model.TenantDeleted:
		set, args = `deleted_at = ?`, append(args, stamp)
	default:
		return lang.NewError("err.store.tenant_status", "status", status)
	}
	res, err := t.tx.Exec(`UPDATE tenants SET status = ?, `+set+` WHERE id = ?`, append(args, id)...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmpErr(err, lang.NewError("err.store.tenant_unknown"))
	}
	return nil
}

func (t *sqliteTx) RenameTenant(id int64, name string) error {
	var other int64
	switch err := t.tx.QueryRow(`SELECT id FROM tenants WHERE name = ? AND id != ?`, name, id).Scan(&other); {
	case err == nil:
		return lang.NewError("err.store.tenant_name_taken", "name", name)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	res, err := t.tx.Exec(`UPDATE tenants SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmpErr(err, lang.NewError("err.store.tenant_unknown"))
	}
	return nil
}

// cmpErr returns err if set, otherwise alt.
func cmpErr(err, alt error) error {
	if err != nil {
		return err
	}
	return alt
}

func (t *sqliteTx) memberships(where string, args ...any) ([]model.Membership, error) {
	rows, err := t.tx.Query(`SELECT m.tenant_id, m.user_id, m.role, m.since, t.generation, t.status
		FROM tenant_members m JOIN tenants t ON t.id = m.tenant_id `+where+` ORDER BY m.tenant_id, m.user_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Membership{}
	for rows.Next() {
		var m model.Membership
		var at string
		if err := rows.Scan(&m.TenantID, &m.UserID, &m.Role, &at, &m.Generation, &m.TenantStatus); err != nil {
			return nil, err
		}
		if m.Since, err = time.Parse(tsFormat, at); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (t *sqliteTx) Memberships(userID string) ([]model.Membership, error) {
	return t.memberships(`WHERE m.user_id = ?`, userID)
}

func (t *sqliteTx) Members(tenantID int64) ([]model.Membership, error) {
	return t.memberships(`WHERE m.tenant_id = ?`, tenantID)
}

func (t *sqliteTx) PutMembership(m model.Membership) error {
	if tn, err := t.Tenant(m.TenantID); err != nil {
		return err
	} else if tn == nil {
		return lang.NewError("err.store.member_tenant", "tenant", m.TenantID)
	}
	if u, err := t.User(m.UserID); err != nil {
		return err
	} else if u == nil {
		return lang.NewError("err.store.member_account", "id", m.UserID)
	}
	_, err := t.tx.Exec(`INSERT INTO tenant_members (tenant_id, user_id, role, since) VALUES (?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = excluded.role, since = excluded.since`,
		m.TenantID, m.UserID, m.Role, m.Since.UTC().Format(tsFormat))
	return err
}

func (t *sqliteTx) DeleteMembership(tenantID int64, userID string) error {
	_, err := t.tx.Exec(`DELETE FROM tenant_members WHERE tenant_id = ? AND user_id = ?`, tenantID, userID)
	return err
}

func (t *sqliteTx) DeleteSessionsOf(tenantID int64) (int, error) {
	if tenantID <= 0 { // 0 = sessions without a tenant, never meant here
		return 0, nil
	}
	res, err := t.tx.Exec(`DELETE FROM sessions WHERE tenant_id = ?`, tenantID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (t *sqliteTx) DeleteTenantSessions(userID string, tenantID int64) error {
	_, err := t.tx.Exec(`DELETE FROM sessions WHERE user_id = ? AND tenant_id = ?`, userID, tenantID)
	return err
}

// --- Role of the file (migration 12) ---

func (t *sqliteTx) FileRole() (string, int64, error) {
	var kind string
	var n int64
	err := t.tx.QueryRow(`SELECT kind, tenant_id FROM file_role WHERE id = 1`).Scan(&kind, &n)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return kind, n, err
}

func (t *sqliteTx) SetFileRole(kind string, tenant int64) error {
	if err := checkFileRole(t, kind, tenant); err != nil {
		return err
	}
	_, err := t.tx.Exec(`INSERT INTO file_role (id, kind, tenant_id) VALUES (1, ?, ?)`, kind, tenant)
	return err
}
