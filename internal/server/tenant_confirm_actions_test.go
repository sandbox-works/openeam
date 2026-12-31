package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestConfirmFailedNamesAction: a wrong own password of the system
// administrator writes "confirmation failed" into the system log with a text
// that names the step really being confirmed, in German and English, for each
// of the seven steps that ask for it. The counter of failed attempts goes up
// by one each time, as before.
func TestConfirmFailedNamesAction(t *testing.T) {
	e := newArchiveEnv(t)
	if r := e.step("archive", 2, ""); r.code != 200 { // tenant B archived: reactivate and delete
		t.Fatal(r.code, r.body)
	}
	var nameB string
	testkit.View(t, e.central, func(tx store.Tx) error {
		tn, err := tx.Tenant(2)
		if tn != nil {
			nameB = tn.Name
		}
		return err
	})
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	cases := []struct {
		step, path, body string
		de, en           string
	}{
		{"start password", "/api/users/update", `{"id":"` + e.adaID + `","resetPassword":true,"adminPassword":"falsch"}`,
			"falsches eigenes Passwort beim Bestätigen eines Startpassworts, ", "wrong own password when confirming a start password, "},
		{"bulk", "/api/tenants/bulk", bulkBody(bulkSample, "pruefwert", nil, "falsch"),
			"falsches eigenes Passwort beim Anlegen von Konten aus einer CSV-Datei, ", "wrong own password when creating accounts from a CSV file, "},
		{"reset", "/api/tenants/reset", `{"tenant":1,"template":"","adminPassword":"falsch"}`,
			"falsches eigenes Passwort beim Zurücksetzen eines Mandanten, ", "wrong own password when resetting a tenant, "},
		{"archive", "/api/tenants/archive", `{"tenant":1,"adminPassword":"falsch"}`,
			"falsches eigenes Passwort beim Archivieren eines Mandanten, ", "wrong own password when archiving a tenant, "},
		{"reactivate", "/api/tenants/reactivate", `{"tenant":2,"adminPassword":"falsch"}`,
			"falsches eigenes Passwort beim Wiederaktivieren eines Mandanten, ", "wrong own password when reactivating a tenant, "},
		{"delete", "/api/tenants/delete", `{"tenant":2,"name":` + quote(nameB) + `,"adminPassword":"falsch"}`,
			"falsches eigenes Passwort beim Löschen eines Mandanten, ", "wrong own password when deleting a tenant, "},
		{"restore", "/api/tenants/restore", `{"tenant":1,"name":"openeam-x.db","adminPassword":"falsch"}`,
			"falsches eigenes Passwort beim Wiederherstellen einer Sicherung, ", "wrong own password when restoring a backup, "},
	}
	newest := func(lng string) string { // detail of the newest confirm_failed entry
		rec := call(e.sys, "GET", "/api/system/audit?action=confirm_failed&size=1", "", func(r *http.Request) { r.Header.Set("Accept-Language", lng) })
		var page accounts.AuditPage
		if json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != 200 || len(page.Entries) == 0 {
			t.Fatalf("system log: %d %s", rec.Code, rec.Body.String())
		}
		return page.Entries[0].Detail
	}
	for i, c := range cases {
		rec := call(e.sys, "POST", c.path, c.body, nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"adminPassword"`) {
			t.Errorf("%s: %d %s", c.step, rec.Code, rec.Body.String())
			continue
		}
		if n := countPrefix(centralActions(t, e.multiEnv), "confirm_failed|"); n != i+1 {
			t.Errorf("%s: %d entries confirm_failed, want %d", c.step, n, i+1)
		}
		if got := newest("de"); !strings.HasPrefix(got, c.de) {
			t.Errorf("%s: German text %q, want %q…", c.step, got, c.de)
		}
		if got := newest("en"); !strings.HasPrefix(got, c.en) {
			t.Errorf("%s: English text %q, want %q…", c.step, got, c.en)
		}
		testkit.Update(t, e.central, func(tx store.Tx) error { // the counter as before: one more failed attempt
			f, err := tx.LoginFailure("sys", "192.0.2.1")
			if err != nil {
				return err
			}
			if f == nil || f.Count != 1 {
				t.Errorf("%s: failed attempt not counted: %+v", c.step, f)
				return nil
			}
			return tx.DeleteLoginFailure("sys", "192.0.2.1") // no lock after five
		})
	}
}

// TestRestoreAsksOwnPassword: restoring a backup
// replaces the content like a reset and asks for the own password of the
// system administrator. Without it or with a wrong one nothing is restored (no
// entry, counter of the tenant unchanged, the element made after the backup
// still there); with the right one it works.
func TestRestoreAsksOwnPassword(t *testing.T) {
	e := newArchiveEnv(t)
	if rec := call(e.sys, "POST", "/api/tenants/backup", `{"tenant":1}`, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	name := backupsOf(t, e.sys, "1")[0].Name
	if newElement(e.ha, "A-2", "Nach-der-Sicherung") != 200 {
		t.Fatal("element after the backup")
	}
	generation := func() int64 {
		var g int64
		testkit.View(t, e.central, func(tx store.Tx) error {
			tn, err := tx.Tenant(1)
			if tn != nil {
				g = tn.Generation
			}
			return err
		})
		return g
	}
	before := generation()
	for _, pw := range []string{"", "falsch"} {
		rec := call(e.sys, "POST", "/api/tenants/restore", `{"tenant":1,"name":"`+name+`","adminPassword":"`+pw+`"}`, nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"adminPassword"`) {
			t.Errorf("password %q: %d %s", pw, rec.Code, rec.Body.String())
		}
	}
	if n := countPrefix(centralActions(t, e.multiEnv), "restore|"); n != 0 || generation() != before {
		t.Errorf("restored without the own password: %d entries, counter %d → %d", n, before, generation())
	}
	if rec := call(e.ha, "GET", "/api/state", "", nil); !strings.Contains(rec.Body.String(), "Nach-der-Sicherung") {
		t.Error("the element made after the backup is gone")
	}
	rec := call(e.sys, "POST", "/api/tenants/restore", `{"tenant":1,"name":"`+name+`","adminPassword":"`+testPassword+`"}`, nil)
	if rec.Code != 200 || countPrefix(centralActions(t, e.multiEnv), "restore|") != 1 || generation() != before+1 {
		t.Errorf("right password: %d %s", rec.Code, rec.Body.String())
	}
}
