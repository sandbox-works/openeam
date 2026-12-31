package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// latencies collects the durations and errors of one kind of request.
type latencies struct {
	mu     sync.Mutex
	d      []time.Duration
	errs   int
	locked int // errors with "database is locked" or "busy"
	first  string
}

func (l *latencies) add(d time.Duration, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.d = append(l.d, d)
	if err != nil {
		l.errs++
		msg := err.Error()
		if strings.Contains(msg, "locked") || strings.Contains(msg, "busy") {
			l.locked++
		}
		if l.first == "" {
			l.first = msg
		}
	}
}

func (l *latencies) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.d) == 0 {
		return "no requests"
	}
	s := slices.Clone(l.d)
	slices.Sort(s)
	q := func(p float64) float64 { return ms(s[min(len(s)-1, int(float64(len(s))*p))]) }
	out := fmt.Sprintf("n %5d  p50 %8.1f ms  p95 %8.1f ms  max %8.1f ms  errors %d (locked %d)", len(s), q(0.5), q(0.95), ms(s[len(s)-1]), l.errs, l.locked)
	if l.first != "" {
		out += "  first error: " + l.first
	}
	return out
}

func runConcurrent(args []string) error {
	fs := flag.NewFlagSet("concurrent", flag.ExitOnError)
	db := fs.String("db", "", "generated database (changed: values of the writers)")
	scenario := fs.String("scenario", "store", "store: readers and one writer on the store, per variant; http: the same over HTTP (program as today); writers: import and bulk delivery at once; backup: backup during an import")
	variant := fs.String("variant", "today", "store only: today (store of the program), sql-today, sql-wal, sql-readers, sql-wal-readers (see storeLoad)")
	readers := fs.Int("readers", 10, "number of reading goroutines")
	dur := fs.Duration("dur", 20*time.Second, "duration of the reading load")
	every := fs.Duration("every", 100*time.Millisecond, "pause of the writer between two changes")
	fs.Parse(args)
	if *db == "" {
		return fmt.Errorf("-db is missing")
	}
	if err := guardPath(*db); err != nil {
		return err
	}
	switch *scenario {
	case "store":
		return storeLoad(*db, *variant, *readers, *dur, *every)
	case "http":
		return httpLoad(*db, *readers, *dur, *every)
	case "writers":
		return twoWriters(*db)
	case "backup":
		return backupDuringImport(*db)
	}
	return fmt.Errorf("unknown scenario %s", *scenario)
}

// storeLoad: readers read all elements and relations in a loop (the read part
// of /api/state), one writer changes one field per transaction. Variant
// "today" uses the store of the program (one connection). The other variants
// open the file directly with the same driver and the same queries as the
// store, because the program has no switch for them and must not get one for
// this test: sql-today (as the store: DELETE, one connection), sql-wal (WAL,
// one connection), sql-readers (DELETE, own connection per reader with BEGIN
// DEFERRED), sql-wal-readers.
func storeLoad(db, variant string, readers int, dur, every time.Duration) error {
	var read func(i int) error
	var write func(key, v string) error
	keys, err := appKeys(db) // first: the store switches the journal back to DELETE
	if err != nil {
		return err
	}
	wal := strings.Contains(variant, "wal")
	switch variant {
	case "today":
		repo, err := store.OpenSQLite(db)
		if err != nil {
			return err
		}
		defer repo.Close()
		read = func(int) error {
			return repo.View(func(tx store.Tx) error {
				if _, err := tx.Elements(); err != nil {
					return err
				}
				_, err := tx.Relations()
				return err
			})
		}
		write = func(key, v string) error {
			return repo.Update(func(tx store.Tx) error {
				e, err := tx.Element(key)
				if err != nil || e == nil {
					return err
				}
				e.Attrs[model.AttrVersion] = []model.Value{{Source: srcFile, V: v, At: time.Now().UTC()}}
				return tx.PutElement(e)
			})
		}
	case "sql-today", "sql-wal", "sql-readers", "sql-wal-readers":
		w, err := openSQL(db, wal, false)
		if err != nil {
			return err
		}
		defer w.Close()
		conns := make([]*sql.DB, readers)
		for i := range conns {
			conns[i] = w
			if strings.HasSuffix(variant, "readers") {
				if conns[i], err = openSQL(db, wal, true); err != nil {
					return err
				}
				defer conns[i].Close()
			}
		}
		read = func(i int) error { return readAll(conns[i]) }
		write = func(key, v string) error { return writeOne(w, key, v) }
	default:
		return fmt.Errorf("unknown variant %s", variant)
	}
	var rd, wr latencies
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := range readers {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				t0 := time.Now()
				err := read(i)
				rd.add(time.Since(t0), err)
			}
		})
	}
	var walMax int64
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(every):
			}
			t0 := time.Now()
			err := write(keys[(i*7919)%len(keys)], fmt.Sprintf("w%d", i))
			wr.add(time.Since(t0), err)
			if fi, err := os.Stat(db + "-wal"); err == nil {
				walMax = max(walMax, fi.Size())
			}
		}
	})
	time.Sleep(dur)
	close(stop)
	wg.Wait()
	fmt.Printf("variant %-16s readers %d, %s\n", variant, readers, dur)
	fmt.Printf("  read  (all elements + relations): %s\n", &rd)
	fmt.Printf("  write (one field):                %s\n", &wr)
	if wal {
		fmt.Printf("  largest WAL file during the run: %.1f MB\n", mb(walMax))
	}
	return nil
}

// openSQL opens the database file like the store (same driver, foreign
// keys, busy_timeout 5 s), with WAL or DELETE; deferred for readers. Only
// one connection per handle, as in the store.
func openSQL(db string, wal, deferred bool) (*sql.DB, error) {
	journal, lock := "DELETE", "immediate"
	if wal {
		journal = "WAL"
	}
	if deferred {
		lock = "deferred"
	}
	h, err := sql.Open("sqlite", "file:"+filepath.ToSlash(db)+"?_pragma=foreign_keys(1)&_pragma=journal_mode("+journal+")&_pragma=busy_timeout(5000)&_txlock="+lock)
	if err != nil {
		return nil, err
	}
	h.SetMaxOpenConns(1)
	return h, h.Ping()
}

// readAll reads what tx.Elements and tx.Relations read: elements, relations
// and the values of both with their source, in one read transaction.
func readAll(h *sql.DB) error {
	tx, err := h.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`SELECT id, key, type FROM elements ORDER BY key`,
		`SELECT v.element_id, v.attribute, s.name, v.value, v.updated_at, COALESCE(v.changed_by, ''), v.via FROM attribute_values v JOIN sources s ON s.id = v.source_id ORDER BY v.rowid`,
		`SELECT r.id, r.type, f.key, t.key, COALESCE(r.created_by_source, '') FROM relations r JOIN elements f ON f.id = r.from_id JOIN elements t ON t.id = r.to_id ORDER BY r.seq`,
		`SELECT v.relation_id, v.attribute, s.name, v.value, v.updated_at, COALESCE(v.changed_by, ''), v.via FROM relation_values v JOIN sources s ON s.id = v.source_id ORDER BY v.rowid`,
	} {
		rows, err := tx.Query(q)
		if err != nil {
			return err
		}
		cols, _ := rows.Columns()
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return err
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

// writeOne changes one field of one element from the file source.
func writeOne(h *sql.DB, key, v string) error {
	tx, err := h.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`UPDATE attribute_values SET value = ?, updated_at = ? WHERE attribute = ?
		AND element_id = (SELECT id FROM elements WHERE key = ?)
		AND source_id = (SELECT id FROM sources WHERE name = ?)`, v, time.Now().UTC().Format(time.RFC3339Nano), model.AttrVersion, key, srcFile)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// appKeys returns the keys of all applications.
func appKeys(db string) ([]string, error) {
	repo, err := store.OpenSQLite(db)
	if err != nil {
		return nil, err
	}
	defer repo.Close()
	var keys []string
	err = repo.View(func(tx store.Tx) error {
		es, err := tx.Elements()
		for _, e := range es {
			if e.Type == model.TypeApplication {
				keys = append(keys, e.Key)
			}
		}
		return err
	})
	return keys, err
}

// httpLoad: the program as today; readers load /api/state, one person
// changes a field by hand.
func httpLoad(db string, readers int, dur, every time.Duration) error {
	b, err := start(db)
	if err != nil {
		return err
	}
	defer b.stop()
	b.out = io.Discard
	if err := b.setup(); err != nil {
		return err
	}
	var rd, wr latencies
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range readers {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				req, _ := http.NewRequest("GET", b.base+"/api/state", nil)
				t0 := time.Now()
				st, _, err := b.do(req)
				rd.add(time.Since(t0), statusErr(st, err))
			}
		})
	}
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(every):
			}
			key := b.apps[(i*7919)%len(b.apps)]
			body := fmt.Sprintf(`{"key":%q,"attr":%q,"value":"w%d"}`, key, model.AttrVersion, i)
			req, _ := http.NewRequest("POST", b.base+"/api/manual/attr", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			t0 := time.Now()
			st, _, err := b.do(req)
			wr.add(time.Since(t0), statusErr(st, err))
		}
	})
	time.Sleep(dur)
	close(stop)
	wg.Wait()
	fmt.Printf("http (program as today), readers %d, %s\n", readers, dur)
	fmt.Printf("  read  GET /api/state:          %s\n", &rd)
	fmt.Printf("  write POST /api/manual/attr:   %s\n", &wr)
	return nil
}

func statusErr(st int, err error) error {
	if err != nil {
		return err
	}
	if st >= 300 {
		return fmt.Errorf("status %d", st)
	}
	return nil
}

// twoWriters: a file import (1000 rows) and a bulk delivery (1000 elements)
// at the same time, compared with each alone.
func twoWriters(db string) error {
	b, err := start(db)
	if err != nil {
		return err
	}
	defer b.stop()
	b.out = io.Discard
	if err := b.setup(); err != nil {
		return err
	}
	file, err := importFile(b.apps, 1000)
	if err != nil {
		return err
	}
	bulk := func(round int) (time.Duration, error) {
		var items []map[string]any
		for i := range 1000 {
			items = append(items, map[string]any{"key": fmt.Sprintf("BULK-%d-%05d", round, i), "type": model.TypeApplication,
				"attrs": map[string]string{model.AttrName: fmt.Sprintf("bulk %d", i), model.AttrVersion: "1.0"}})
		}
		body, _ := json.Marshal(map[string]any{"items": items})
		req, _ := http.NewRequest("POST", b.base+"/api/v1/elements/bulk", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+b.deliver)
		t0 := time.Now()
		st, _, err := b.do(req)
		return time.Since(t0), statusErr(st, err)
	}
	imp := func() (time.Duration, error) {
		t0 := time.Now()
		st, _, body, err := b.postImport(file, b.deliver)
		if err == nil && st == 200 && !strings.Contains(string(body), `"errors":0`) {
			err = fmt.Errorf("import with errors")
		}
		return time.Since(t0), statusErr(st, err)
	}
	dI, eI := imp()
	dB, eB := bulk(1)
	fmt.Printf("alone:    import 1000 rows %s (%v), bulk 1000 elements %s (%v)\n", round(dI), eI, round(dB), eB)
	var wg sync.WaitGroup
	wg.Go(func() { dI, eI = imp() })
	wg.Go(func() { dB, eB = bulk(2) })
	t0 := time.Now()
	wg.Wait()
	fmt.Printf("together: import 1000 rows %s (%v), bulk 1000 elements %s (%v), both done after %s\n", round(dI), eI, round(dB), eB, round(time.Since(t0)))
	return nil
}

// backupDuringImport: a backup starts while an import of 5000 rows runs.
func backupDuringImport(db string) error {
	b, err := start(db)
	if err != nil {
		return err
	}
	defer b.stop()
	b.out = io.Discard
	if err := b.setup(); err != nil {
		return err
	}
	file, err := importFile(b.apps, 5000)
	if err != nil {
		return err
	}
	var dI, dB time.Duration
	var eI, eB error
	var wg sync.WaitGroup
	t0 := time.Now()
	wg.Go(func() {
		st, _, _, err := b.postImport(file, b.deliver)
		dI, eI = time.Since(t0), statusErr(st, err)
	})
	time.Sleep(50 * time.Millisecond)
	wg.Go(func() {
		t1 := time.Now()
		req, _ := http.NewRequest("POST", b.base+"/api/backup", nil)
		st, _, err := b.do(req)
		dB, eB = time.Since(t1), statusErr(st, err)
	})
	wg.Wait()
	fmt.Printf("import 5000 rows %s (%v); backup started 50 ms later, took %s (%v)\n", round(dI), eI, round(dB), eB)
	return nil
}
