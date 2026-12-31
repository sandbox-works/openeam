package store_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/store"
)

// Measurements for the multi-tenant mode, no limits; numbers to compare a load
// run with. Run:
//
//	go test -run '^$' -bench 'TenantFile' -benchtime 50x ./internal/store/
//
// The page cache of the operating system is warm in all of them.

// BenchmarkTenantFileNew opens a new tenant file: create the file, run all
// migrations, write the file role.
func BenchmarkTenantFileNew(b *testing.B) {
	dir := b.TempDir()
	for i := 0; b.Loop(); i++ {
		r, err := store.OpenTenantRepo(tenantFile(b, dir, int64(i+1)), int64(i+1))
		if err != nil {
			b.Fatal(err)
		}
		r.(interface{ Close() error }).Close()
	}
}

// BenchmarkTenantFileReopen opens an existing tenant file again, as the
// pool does after closing it (idle or pushed out): open, check the schema
// and the file role.
func BenchmarkTenantFileReopen(b *testing.B) {
	dir := b.TempDir()
	path := tenantFile(b, dir, 1)
	r, err := store.OpenTenantRepo(path, 1)
	if err != nil {
		b.Fatal(err)
	}
	r.(interface{ Close() error }).Close()
	for b.Loop() {
		r, err := store.OpenTenantRepo(path, 1)
		if err != nil {
			b.Fatal(err)
		}
		r.(interface{ Close() error }).Close()
	}
}

// BenchmarkTenantFileInPool is a read transaction on a file the pool holds
// open (the normal case of a request).
func BenchmarkTenantFileInPool(b *testing.B) {
	p := store.NewTenantFiles(b.TempDir(), 4, store.OpenTenantRepo, nil)
	defer p.Close()
	view := func() error {
		return p.Data(1).View(func(tx store.DataTx) error { _, err := tx.ElementCount(); return err })
	}
	if err := view(); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if err := view(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkTenantFileMemory opens 64 empty tenant files in the pool and
// reports the growth of the Go heap and of the resident memory (Linux) per
// open file.
func BenchmarkTenantFileMemory(b *testing.B) {
	const files = 64
	for b.Loop() {
		p := store.NewTenantFiles(b.TempDir(), files, store.OpenTenantRepo, nil)
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		rss0 := residentKB()
		for n := int64(1); n <= files; n++ {
			if err := p.Data(n).View(func(tx store.DataTx) error { _, err := tx.ElementCount(); return err }); err != nil {
				b.Fatal(err)
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		b.ReportMetric(float64(after.HeapInuse-before.HeapInuse)/1024/files, "heapKB/file")
		if rss0 > 0 {
			b.ReportMetric(float64(residentKB()-rss0)/files, "rssKB/file")
		}
		if p.OpenCount() != files {
			b.Fatalf("%d files open", p.OpenCount())
		}
		p.Close()
	}
}

func tenantFile(b *testing.B, dir string, n int64) string {
	path, err := store.TenantPath(dir, n)
	if err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		b.Fatal(err)
	}
	return path
}

// residentKB returns VmRSS of this process in KB (0 without /proc).
func residentKB() int64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			v, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			return v
		}
	}
	return 0
}
