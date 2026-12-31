package server

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// manyTenantsLong runs TestManyTenantsConcurrently in its long form:
// go test -run TestManyTenantsConcurrently ./internal/server -args -many-tenants-long
var manyTenantsLong = flag.Bool("many-tenants-long", false, "TestManyTenantsConcurrently: 100 tenants, pool 64, 20 requests per tenant")

// countingFiles wraps an opener of data files and counts openings and
// closings, so that a test can see every file the pool opened was closed.
type countingFiles struct{ opened, closed atomic.Int32 }

func (c *countingFiles) wrap(open func(string, int64) (store.Repository, error)) func(string, int64) (store.Repository, error) {
	return func(path string, n int64) (store.Repository, error) {
		r, err := open(path, n)
		if err != nil {
			return nil, err
		}
		c.opened.Add(1)
		return closeCounter{r, &c.closed}, nil
	}
}

type closeCounter struct {
	store.Repository
	n *atomic.Int32
}

func (c closeCounter) Close() error {
	c.n.Add(1)
	if cl, ok := c.Repository.(interface{ Close() error }); ok {
		return cl.Close()
	}
	return nil
}

// openTenantFiles counts the file descriptors of this process on files
// under dir/tenants (-1 where /proc/self/fd does not exist).
func openTenantFiles(dir string) int {
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	prefix := filepath.Join(dir, store.TenantDirName) + string(filepath.Separator)
	c := 0
	for _, fd := range fds {
		if target, err := os.Readlink(filepath.Join("/proc/self/fd", fd.Name())); err == nil && strings.HasPrefix(target, prefix) {
			c++
		}
	}
	return c
}

// TestManyTenantsConcurrently: more tenants than the pool holds files, one
// architect each, many reading and writing requests at the same time across
// all tenants, so that files are closed and opened again all the time (run
// with -race). Checks: every request answers 200 (no error because a file was
// pushed out of the pool), every read shows only marks of its own tenant,
// every tenant holds exactly its own elements, at most the limit of files is
// open, every file opened was closed except those open, and no file descriptor
// is left. Normal form: 100 tenants, pool 8, 6 requests per tenant; with
// -short 20 tenants, pool 4; long form with -args -many-tenants-long (pool 64,
// 20).
func TestManyTenantsConcurrently(t *testing.T) {
	tenants, limit, perTenant, workers := 100, 8, 6, 32
	switch {
	case *manyTenantsLong:
		limit, perTenant, workers = 64, 20, 64
	case testing.Short():
		tenants, limit, perTenant = 20, 4, 4
	}
	var files countingFiles
	m := newMultiWith(t, limit, files.wrap)
	testkit.Update(t, m.central, func(tx store.Tx) error {
		for i := 3; i <= tenants; i++ { // 1 and 2 exist
			if _, err := accounts.CreateTenant(tx, "", fmt.Sprintf("Mandant %03d", i), "", testkit.Now); err != nil {
				return err
			}
		}
		return nil
	})
	hs := make([]http.Handler, tenants+1)
	for n := 1; n <= tenants; n++ {
		name := fmt.Sprintf("arch%03d", n)
		m.person(t, name, model.RoleReader, map[int64]string{int64(n): model.RoleArchitect})
		hs[n], _ = m.login(t, name, int64(n))
	}
	type job struct {
		n     int
		i     int
		write bool
	}
	jobs := make(chan job)
	errs := make(chan string, tenants*perTenant)
	mark := regexp.MustCompile(`T\d{3}-`)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				own := fmt.Sprintf("T%03d-", j.n)
				if j.write {
					key := fmt.Sprintf("A-%d", j.i)
					if r := call(hs[j.n], "POST", "/api/manual/element", `{"type":"`+model.TypeApplication+`","key":"`+key+`","name":"`+own+key+`"}`, nil); r.Code != 200 {
						errs <- fmt.Sprintf("tenant %d writes %s: %d %.160s", j.n, key, r.Code, r.Body.String())
					}
					continue
				}
				r := call(hs[j.n], "GET", "/api/state", "", nil)
				if r.Code != 200 {
					errs <- fmt.Sprintf("tenant %d reads: %d %.160s", j.n, r.Code, r.Body.String())
				}
				for _, got := range mark.FindAllString(r.Body.String(), -1) {
					if got != own {
						errs <- fmt.Sprintf("tenant %d reads mark %s", j.n, got)
						break
					}
				}
			}
		}()
	}
	// interleave the tenants so that the pool keeps changing files
	for i := 0; i < perTenant; i++ {
		for n := 1; n <= tenants; n++ {
			jobs <- job{n: n, i: i / 2, write: i%2 == 0}
		}
	}
	close(jobs)
	wg.Wait()
	close(errs)
	shown := 0
	for e := range errs {
		if shown++; shown <= 20 {
			t.Error(e)
		}
	}
	if shown > 20 {
		t.Errorf("… and %d more errors", shown-20)
	}
	writes := (perTenant + 1) / 2
	for n := 1; n <= tenants; n++ {
		own := fmt.Sprintf("T%03d-", n)
		if err := m.pool.Data(int64(n)).View(func(tx store.DataTx) error {
			es, err := tx.Elements()
			if err != nil {
				return err
			}
			mine := 0
			for _, e := range es {
				if v := e.Attrs[model.AttrName]; len(v) > 0 && strings.HasPrefix(v[0].V, own) {
					mine++
				} else {
					t.Errorf("tenant %d holds %s (%v)", n, e.Key, e.Attrs[model.AttrName])
				}
			}
			if mine != writes {
				t.Errorf("tenant %d: %d own elements, want %d", n, mine, writes)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	open := m.pool.OpenCount()
	if open > limit {
		t.Errorf("%d files open, limit %d", open, limit)
	}
	if o, c := files.opened.Load(), files.closed.Load(); int(o-c) != open {
		t.Errorf("opened %d, closed %d, open %d", o, c, open)
	}
	if os.Getenv("EA_STORE") != "json" {
		if fds := openTenantFiles(m.dir); fds >= 0 && fds != open {
			t.Errorf("%d file descriptors on tenant files, %d files open", fds, open)
		}
	}
	m.pool.Close()
	if o, c := files.opened.Load(), files.closed.Load(); o != c {
		t.Errorf("after Close: opened %d, closed %d", o, c)
	}
	if fds := openTenantFiles(m.dir); fds > 0 {
		t.Errorf("after Close: %d file descriptors on tenant files", fds)
	}
	t.Logf("%d tenants, pool %d, %d requests, %d openings", tenants, limit, tenants*perTenant, files.opened.Load())
}
