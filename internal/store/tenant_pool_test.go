package store_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// openerFor returns the opener of the variant under test (SQLite or JSON)
// for the pool tests below.
func openers() map[string]func(string, int64) (store.Repository, error) {
	return map[string]func(string, int64) (store.Repository, error){"sqlite": store.OpenTenantRepo, "json": jsonOpener}
}

// TestTenantPoolBrokenFile: a file that cannot be opened locks only its own
// tenant. The pool remembers the error and does not try again until the
// program starts again, so a failing migration makes its backup at most once;
// the error the caller sees names neither path, file name nor number nor the
// cause; other tenants go on.
func TestTenantPoolBrokenFile(t *testing.T) {
	for name, open := range openers() {
		t.Run(name, func(t *testing.T) {
			var tries atomic.Int32
			cause := errors.New("SQL logic error: duplicate column name")
			p := store.NewTenantFiles(t.TempDir(), 4, func(path string, n int64) (store.Repository, error) {
				if n == 2 {
					tries.Add(1)
					return nil, fmt.Errorf("Datenbank %s: Migration 0013: %w", path, cause)
				}
				return open(path, n)
			}, nil)
			defer p.Close()
			for i := 0; i < 5; i++ {
				err := p.Data(2).View(func(tx store.DataTx) error { return nil })
				if !errors.Is(err, store.ErrTenantUnavailable) {
					t.Fatalf("request %d: %v, want ErrTenantUnavailable", i, err)
				}
				for _, bad := range []string{"tenants", "000002", ".db", "SQL", "Migration", "2"} {
					if strings.Contains(err.Error(), bad) {
						t.Errorf("error %q names %q", err.Error(), bad)
					}
				}
			}
			if n := tries.Load(); n != 1 {
				t.Errorf("%d attempts to open, want 1 until the next start", n)
			}
			if got := p.Broken(2); !errors.Is(got, cause) {
				t.Errorf("remembered cause: %v", got)
			}
			if err := p.Data(1).Update(func(tx store.DataTx) error {
				return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
			}); err != nil {
				t.Errorf("other tenant: %v", err)
			}
		})
	}
}

// TestTenantPoolSlowOpen: opening a file happens outside the lock of the pool.
// While one file takes long to open, requests to an open file and the opening
// of another file go on; concurrent requests to the slow tenant wait for the
// same opening instead of opening twice.
//
// The slow opening ends only when the test releases it, so an answer for
// another tenant before that proves by itself that nothing waits. The time
// limit only ends the test if something does wait: a multiple of what a
// normal opening takes here and now (load, -race), at least ten seconds.
func TestTenantPoolSlowOpen(t *testing.T) {
	for name, open := range openers() {
		t.Run(name, func(t *testing.T) {
			release := make(chan struct{})
			endSlowOpen := sync.OnceFunc(func() { close(release) })
			var slowOpens atomic.Int32
			p := store.NewTenantFiles(t.TempDir(), 4, func(path string, n int64) (store.Repository, error) {
				if n == 2 {
					slowOpens.Add(1)
					<-release
				}
				return open(path, n)
			}, nil)
			defer p.Close()
			defer endSlowOpen() // before Close, also when the test fails
			view := func(n int64) error { return p.Data(n).View(func(tx store.DataTx) error { return nil }) }
			start := time.Now()
			if err := view(1); err != nil {
				t.Fatal(err)
			}
			limit := max(10*time.Second, 50*time.Since(start))
			var wg sync.WaitGroup
			errs := make(chan error, 3)
			for i := 0; i < 3; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); errs <- view(2) }()
			}
			for slowOpens.Load() == 0 {
				time.Sleep(time.Millisecond)
			}
			done := make(chan error, 2)
			go func() { done <- view(1) }()
			go func() { done <- view(3) }()
			timeout := time.After(limit)
			for i := 0; i < 2; i++ {
				select {
				case err := <-done:
					if err != nil {
						t.Error(err)
					}
				case <-timeout:
					t.Fatalf("a request to another tenant waits for the slow opening (no answer in %s)", limit)
				}
			}
			endSlowOpen()
			wg.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					t.Error(err)
				}
			}
			if n := slowOpens.Load(); n != 1 {
				t.Errorf("slow file opened %d times, want 1", n)
			}
		})
	}
}

// TestTenantPoolUnderLoad: many requests to more tenants than the limit, with
// opening and closing all the time (run with -race). Afterwards at most limit
// files are open and every file opened was closed except those still open.
func TestTenantPoolUnderLoad(t *testing.T) {
	for name, open := range openers() {
		t.Run(name, func(t *testing.T) {
			var opened, closed atomic.Int32
			p := store.NewTenantFiles(t.TempDir(), 3, func(path string, n int64) (store.Repository, error) {
				r, err := open(path, n)
				if err != nil {
					return nil, err
				}
				opened.Add(1)
				return countClose{r, &closed}, nil
			}, func(n int64, r store.Repository) error { return nil })
			var wg sync.WaitGroup
			for g := 0; g < 12; g++ {
				wg.Add(1)
				go func(g int) {
					defer wg.Done()
					for i := 0; i < 15; i++ {
						n := int64((g+i)%8 + 1)
						if err := p.Data(n).Update(func(tx store.DataTx) error {
							return tx.PutElement(&model.Element{Key: fmt.Sprintf("A-%d-%d", g, i), Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
						}); err != nil {
							t.Error(err)
							return
						}
						_ = p.Refresh(n)
					}
				}(g)
			}
			wg.Wait()
			if c := p.OpenCount(); c > 3 {
				t.Errorf("%d files open, limit 3", c)
			}
			if o, c := opened.Load(), closed.Load(); int(o-c) != p.OpenCount() {
				t.Errorf("opened %d, closed %d, open %d", o, c, p.OpenCount())
			}
			p.Close()
			if o, c := opened.Load(), closed.Load(); o != c {
				t.Errorf("after Close: opened %d, closed %d", o, c)
			}
		})
	}
}

// countClose counts the closing of a store.
type countClose struct {
	store.Repository
	n *atomic.Int32
}

func (c countClose) Close() error {
	c.n.Add(1)
	if cl, ok := c.Repository.(interface{ Close() error }); ok {
		return cl.Close()
	}
	return nil
}

// TestTenantPoolCloseWaits: Close waits for running transactions (up to its
// grace time) before it closes their files, and after Close no file is opened
// again.
func TestTenantPoolCloseWaits(t *testing.T) {
	for name, open := range openers() {
		t.Run(name, func(t *testing.T) {
			var opens atomic.Int32
			p := store.NewTenantFiles(t.TempDir(), 4, func(path string, n int64) (store.Repository, error) {
				opens.Add(1)
				return open(path, n)
			}, nil)
			inside, finish := make(chan struct{}), make(chan struct{})
			result := make(chan error, 1)
			go func() {
				result <- p.Data(1).Update(func(tx store.DataTx) error {
					close(inside)
					<-finish
					return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
				})
			}()
			<-inside
			closed := make(chan struct{})
			go func() { p.CloseWithin(5 * time.Second); close(closed) }()
			time.Sleep(50 * time.Millisecond)
			select {
			case <-closed:
				t.Fatal("Close did not wait for the running transaction")
			default:
			}
			if err := p.Data(2).View(func(tx store.DataTx) error { return nil }); !errors.Is(err, store.ErrPoolClosed) {
				t.Errorf("new request while closing: %v, want ErrPoolClosed", err)
			}
			close(finish)
			if err := <-result; err != nil {
				t.Errorf("running transaction: %v", err)
			}
			<-closed
			if err := p.Data(1).View(func(tx store.DataTx) error { return nil }); !errors.Is(err, store.ErrPoolClosed) {
				t.Errorf("after Close: %v", err)
			}
			if n := opens.Load(); n != 1 {
				t.Errorf("%d files opened, want 1 (none after Close)", n)
			}
		})
	}
}

// TestTenantPoolCloseGrace: a transaction that runs beyond the grace time does
// not keep Close waiting for ever.
func TestTenantPoolCloseGrace(t *testing.T) {
	p := store.NewTenantFiles(t.TempDir(), 4, jsonOpener, nil)
	inside, finish := make(chan struct{}), make(chan struct{})
	defer close(finish)
	go p.Data(1).View(func(tx store.DataTx) error { close(inside); <-finish; return nil })
	<-inside
	start := time.Now()
	p.CloseWithin(100 * time.Millisecond)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Close took %v", d)
	}
}
