package store_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// countingPool returns a pool of the variant open whose files count their
// openings and closings.
func countingPool(t *testing.T, open func(string, int64) (store.Repository, error), limit int) (*store.TenantFiles, *atomic.Int32, *atomic.Int32) {
	var opened, closed atomic.Int32
	dir := t.TempDir()
	p := store.NewTenantFiles(dir, limit, func(path string, n int64) (store.Repository, error) {
		r, err := open(path, n)
		if err != nil {
			return nil, err
		}
		opened.Add(1)
		return countClose{r, &closed}, nil
	}, nil)
	t.Cleanup(p.Close)
	return p, &opened, &closed
}

// putApp stores application key with name in tenant n.
func putApp(t *testing.T, p *store.TenantFiles, n int64, key, name string) {
	t.Helper()
	if err := p.Data(n).Update(func(tx store.DataTx) error {
		return tx.PutElement(&model.Element{Key: key, Type: model.TypeApplication, Attrs: map[string][]model.Value{
			model.AttrName: {{V: name, Source: model.ManualSource, At: time.Now()}},
		}})
	}); err != nil {
		t.Fatal(err)
	}
}

// nameOf reads the stored name of key in tenant n ("" if missing).
func nameOf(t *testing.T, p *store.TenantFiles, n int64, key string) string {
	t.Helper()
	name := ""
	if err := p.Data(n).View(func(tx store.DataTx) error {
		e, err := tx.Element(key)
		if err != nil || e == nil {
			return err
		}
		if v := e.Attrs[model.AttrName]; len(v) > 0 {
			name = v[0].V
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return name
}

// waitFor polls cond for up to two seconds.
func waitFor(cond func() bool) bool {
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return true
		}
	}
	return cond()
}

// TestTenantPoolIdleClose: WatchIdle closes a file nobody has used for the
// idle time; the next request opens it again and sees the same data. A file
// used again in the meantime stays open.
func TestTenantPoolIdleClose(t *testing.T) {
	for name, open := range openers() {
		t.Run(name, func(t *testing.T) {
			p, opened, closed := countingPool(t, open, 4)
			putApp(t, p, 1, "A-1", "Alpha")
			putApp(t, p, 2, "A-1", "Beta")
			if n := p.CloseIdleFor(time.Hour); n != 0 {
				t.Errorf("closed %d files used just now", n)
			}
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			go p.WatchIdle(ctx, 80*time.Millisecond, 10*time.Millisecond)
			if !waitFor(func() bool { return p.OpenCount() == 0 }) {
				t.Fatalf("%d files open after the idle time, want 0", p.OpenCount())
			}
			if c := closed.Load(); c != 2 {
				t.Errorf("%d files closed, want 2", c)
			}
			if got := nameOf(t, p, 1, "A-1"); got != "Alpha" {
				t.Errorf("tenant 1 after opening again: %q, want Alpha", got)
			}
			if got := nameOf(t, p, 2, "A-1"); got != "Beta" {
				t.Errorf("tenant 2 after opening again: %q, want Beta", got)
			}
			if o := opened.Load(); o != 4 {
				t.Errorf("%d openings, want 4 (two, then each once more)", o)
			}
			stop()
		})
	}
}

// TestTenantPoolIdleKeepsBusyFile: a file with a running transaction is never
// closed, however long it runs; the transaction ends normally, and only then
// does the idle time start.
func TestTenantPoolIdleKeepsBusyFile(t *testing.T) {
	for name, open := range openers() {
		t.Run(name, func(t *testing.T) {
			p, _, closed := countingPool(t, open, 4)
			inside, finish := make(chan struct{}), make(chan struct{})
			result := make(chan error, 1)
			go func() {
				result <- p.Data(1).Update(func(tx store.DataTx) error {
					close(inside)
					<-finish
					return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{
						model.AttrName: {{V: "Alpha", Source: model.ManualSource, At: time.Now()}},
					}})
				})
			}()
			<-inside
			if n := p.CloseIdleFor(0); n != 0 {
				t.Errorf("closed %d files with a running transaction", n)
			}
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			go p.WatchIdle(ctx, 20*time.Millisecond, 5*time.Millisecond)
			time.Sleep(150 * time.Millisecond)
			if c, o := closed.Load(), p.OpenCount(); c != 0 || o != 1 {
				t.Errorf("during the transaction: %d closed, %d open, want 0 and 1", c, o)
			}
			close(finish)
			if err := <-result; err != nil {
				t.Fatalf("running transaction: %v", err)
			}
			if !waitFor(func() bool { return closed.Load() == 1 }) {
				t.Error("file not closed after the transaction and the idle time")
			}
			stop()
			if got := nameOf(t, p, 1, "A-1"); got != "Alpha" {
				t.Errorf("after opening again: %q, want Alpha", got)
			}
		})
	}
}

// TestTenantPoolIdleAfterClose: once the pool is closed, the watcher does
// nothing (the end of the program closes the files itself).
func TestTenantPoolIdleAfterClose(t *testing.T) {
	p, _, _ := countingPool(t, jsonOpener, 4)
	putApp(t, p, 1, "A-1", "Alpha")
	p.Close()
	if n := p.CloseIdleFor(0); n != 0 {
		t.Errorf("closed %d files after Close", n)
	}
}
