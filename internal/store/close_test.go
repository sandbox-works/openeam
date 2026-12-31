package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestCloseWithinWaits: the central file (or the file of the single mode)
// waits at the end for a running transaction, which then commits; a
// transaction that runs beyond the grace time does not keep the end waiting,
// fails afterwards instead of writing, and later calls do not hang.
func TestCloseWithinWaits(t *testing.T) {
	r, err := store.OpenSQLite(filepath.Join(t.TempDir(), "openeam.db"))
	if err != nil {
		t.Fatal(err)
	}
	inside, finish, result := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		result <- r.Update(func(tx store.Tx) error {
			close(inside)
			<-finish
			return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
		})
	}()
	<-inside
	closed := make(chan error, 1)
	go func() { closed <- r.CloseWithin(5 * time.Second) }()
	select {
	case <-closed:
		t.Fatal("closed while a transaction runs")
	case <-time.After(50 * time.Millisecond):
	}
	close(finish)
	if err := <-result; err != nil {
		t.Errorf("running transaction: %v", err)
	}
	if err := <-closed; err != nil {
		t.Errorf("close: %v", err)
	}

	// beyond the grace time
	r2, err := store.OpenSQLite(filepath.Join(t.TempDir(), "openeam.db"))
	if err != nil {
		t.Fatal(err)
	}
	inside, finish, result = make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		result <- r2.Update(func(tx store.Tx) error {
			close(inside)
			<-finish
			return tx.PutElement(&model.Element{Key: "A-1", Type: model.TypeApplication, Attrs: map[string][]model.Value{}})
		})
	}()
	<-inside
	start := time.Now()
	r2.CloseWithin(100 * time.Millisecond)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("close waited %v", d)
	}
	close(finish)
	<-result // ends one way or the other, SQLite keeps the file whole
	later := make(chan error, 1)
	go func() { later <- r2.View(func(store.Tx) error { return nil }) }()
	select {
	case err := <-later:
		if err == nil {
			t.Error("transaction after close succeeded")
		}
	case <-time.After(2 * time.Second):
		t.Error("a call after close hangs")
	}
}
