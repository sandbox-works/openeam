package testkit

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sandbox-works/openeam/internal/store"
)

// template is a database that is prepared once per test process and then
// copied for every test, only with -short: preparing it (all migrations,
// import of Nordwind) takes most of the time of many tests with -race.
// It is made from the migrations and the sample data of this very run in
// the temporary folder of the first test that needs it; only its bytes
// stay, in memory, so nothing is left for a later run.
type template struct {
	mu   sync.Mutex
	data []byte
}

var emptyTemplate, nordwindTemplate template

// open returns a new database of the test t, a copy of the template; the
// first call makes the template with fill. Every test has its own file.
func (tp *template) open(t *testing.T, fill func(store.Repository)) store.Repository {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	if err := os.WriteFile(path, tp.bytes(t, fill), 0o600); err != nil {
		t.Fatal(err)
	}
	return OpenSQLite(t, path)
}

// bytes returns the content of the template and makes it if it is missing
// (also after a test that failed while making it).
func (tp *template) bytes(t *testing.T, fill func(store.Repository)) []byte {
	t.Helper()
	tp.mu.Lock()
	defer tp.mu.Unlock()
	if tp.data != nil {
		return tp.data
	}
	path := filepath.Join(t.TempDir(), "template.db")
	r, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close() // if fill ends the test
	fill(r)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tp.data = data
	return data
}
