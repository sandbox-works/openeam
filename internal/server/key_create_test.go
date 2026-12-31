package server

// A new key in multi-tenant mode when a file fails: never a priority without a
// key, never a stored key that was not shown.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestKeyCreateFailures: the data file fails after the central file stored
// the key: the key is shown once with a warning, its source has no
// priority, the overview says so, and setting the priority makes it
// deliver. The mirror fails: the key is shown all the same, the failure is
// logged and the mirror is written at the next use of the file.
func TestKeyCreateFailures(t *testing.T) {
	m := newMulti(t)
	m.person(t, "chef", model.RoleAdmin, map[int64]string{1: model.RoleAdmin})
	chef, _ := m.login(t, "chef", 0)
	rec := call(chef, "POST", "/api/service-accounts", `{"username":"monitor","displayName":"Monitor"}`, nil)
	var sa struct{ ID string }
	if json.Unmarshal(rec.Body.Bytes(), &sa); rec.Code != 200 {
		t.Fatalf("service account: %d %s", rec.Code, rec.Body.String())
	}
	exp := time.Now().AddDate(0, 6, 0).Format("2006-01-02")
	body := func(label, role string) string {
		if role == model.TokenRead {
			return `{"userId":"` + sa.ID + `","label":"` + label + `","role":"read","expires":"` + exp + `","tenant":1}`
		}
		return `{"userId":"` + sa.ID + `","label":"` + label + `","role":"` + role + `","source":"monitoring","priority":40,"expires":"` + exp + `","tenant":1}`
	}
	type created struct{ ID, Key, Warning string }
	logBuf := captureLog(t)

	failKeyCommit = func() error { return errors.New("data file failed") }
	rec = call(chef, "POST", "/api/tokens", body("Lieferung", "deliver"), nil)
	recRead := call(chef, "POST", "/api/tokens", body("Lesen", "read"), nil)
	failKeyCommit = nil
	var del, read created
	if json.Unmarshal(rec.Body.Bytes(), &del); rec.Code != 200 || !strings.HasPrefix(del.Key, "eak_") || !strings.Contains(del.Warning, "„monitoring“") {
		t.Fatalf("deliver key after the failure: %d %s", rec.Code, rec.Body.String())
	}
	if json.Unmarshal(recRead.Body.Bytes(), &read); recRead.Code != 200 || read.Key == "" || read.Warning != "" {
		t.Errorf("read key after the failure: %d %s", recRead.Code, recRead.Body.String())
	}
	if !strings.Contains(logBuf.String(), "event=tenant_file_failed") || strings.Contains(logBuf.String(), del.Key) {
		t.Errorf("operations log: %s", logBuf.String())
	}
	var prio map[string]int
	m.pool.Data(1).View(func(tx store.DataTx) (err error) { prio, err = tx.Sources(); return err })
	if len(prio) != 0 {
		t.Errorf("priority despite the failed data file: %v", prio)
	}
	var page TokenAdminPage
	json.Unmarshal(call(chef, "GET", "/api/service-accounts", "", nil).Body.Bytes(), &page)
	found := false
	for _, k := range page.Tokens {
		if k.ID == del.ID {
			found = k.NoPriority
		}
	}
	if !found {
		t.Errorf("overview does not mark the source without priority: %+v", page.Tokens)
	}
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+del.Key) }
	put := `{"type":"application","attrs":{"name":"Geliefert"}}`
	if rec := call(m.h, "PUT", "/api/v1/elements/A-9", put, bearer); rec.Code != 409 {
		t.Errorf("delivery without priority: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(chef, "POST", "/api/tokens/source-priority", `{"source":"monitoring","priority":40,"tenant":1}`, nil); rec.Code != 200 {
		t.Fatalf("set the priority: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(m.h, "PUT", "/api/v1/elements/A-9", put, bearer); rec.Code != 201 {
		t.Errorf("delivery with priority: %d %s", rec.Code, rec.Body.String())
	}

	// the mirror fails: key shown, failure logged, mirror caught up
	rec = call(chef, "POST", "/api/service-accounts", `{"username":"zweiter","displayName":"Zweiter Dienst"}`, nil)
	json.Unmarshal(rec.Body.Bytes(), &sa)
	failMirror = func(n int64) error { return errors.New("mirror failed") }
	rec = call(chef, "POST", "/api/tokens", body("Zweiter", "read"), nil)
	failMirror = nil
	var second created
	if json.Unmarshal(rec.Body.Bytes(), &second); rec.Code != 200 || second.Key == "" {
		t.Fatalf("key with a failing mirror: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logBuf.String(), "event=mirror_failed") || !m.pool.Stale(1) {
		t.Errorf("mirror failure: stale %v, log %s", m.pool.Stale(1), logBuf.String())
	}
	var mirrored *model.User
	m.pool.Data(1).View(func(tx store.DataTx) (err error) { mirrored, err = tx.User(sa.ID); return err })
	if mirrored == nil || mirrored.DisplayName != "Zweiter Dienst" || m.pool.Stale(1) {
		t.Errorf("mirror not caught up: %+v, stale %v", mirrored, m.pool.Stale(1))
	}
}
