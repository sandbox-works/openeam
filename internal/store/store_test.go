package store_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// Contract tests for the store interface. They are written independently
// of the implementation and run against JSON and SQLite, later
// also against PostgreSQL.

func testRepository(t *testing.T, open func(t *testing.T) store.Repository) {
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	el := func(key, name string) *model.Element {
		return &model.Element{Key: key, Type: "application", Attrs: map[string][]model.Value{"name": {{Source: "excel", V: name, At: now}}}}
	}

	t.Run("Übernehmen und Lesen", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.SetSource("excel", 50); err != nil {
				return err
			}
			if err := tx.PutElement(el("A-2", "Zwei")); err != nil {
				return err
			}
			if err := tx.PutElement(el("A-1", "Eins")); err != nil {
				return err
			}
			for _, id := range []string{"depends_on|A-2|A-1", "depends_on|A-1|A-2"} {
				p := strings.Split(id, "|")
				r := &model.Relation{ID: id, Type: p[0], From: p[1], To: p[2], Attrs: map[string][]model.Value{}}
				if err := tx.PutRelation(r); err != nil {
					return err
				}
			}
			if err := tx.SetMapping("k", map[string]string{"name": "name"}); err != nil {
				return err
			}
			return tx.AddImport(model.ImportLog{Time: now, File: "x.xlsx", New: 2})
		})
		testkit.View(t, r, func(tx store.Tx) error {
			els, _ := tx.Elements()
			if len(els) != 2 || els[0].Key != "A-1" || els[1].Key != "A-2" {
				t.Errorf("elements not sorted by key: %v", els)
			}
			if n, _ := tx.ElementCount(); n != 2 {
				t.Errorf("ElementCount %d", n)
			}
			if e, _ := tx.Element("A-1"); e == nil || e.Attrs["name"][0].V != "Eins" {
				t.Errorf("element A-1: %+v", e)
			}
			if e, _ := tx.Element("fehlt"); e != nil {
				t.Errorf("unknown element should be nil: %+v", e)
			}
			rels, _ := tx.Relations()
			if len(rels) != 2 || rels[0].ID != "depends_on|A-2|A-1" {
				t.Errorf("relations not in order of creation: %v", rels)
			}
			if p, _ := tx.Sources(); p["excel"] != 50 {
				t.Errorf("sources: %v", p)
			}
			if m, _ := tx.Mapping("k"); m["name"] != "name" {
				t.Errorf("mapping: %v", m)
			}
			if m, _ := tx.Mapping("fehlt"); m != nil {
				t.Errorf("unknown mapping should be nil: %v", m)
			}
			if im, _ := tx.Imports(); len(im) != 1 || im[0].New != 2 {
				t.Errorf("import log: %+v", im)
			}
			return nil
		})
	})

	t.Run("Fehler rollt zurück", func(t *testing.T) {
		r := open(t)
		boom := errors.New("Abbruch")
		err := r.Update(func(tx store.Tx) error {
			_ = tx.SetSource("excel", 50)
			_ = tx.PutElement(el("A-1", "Eins"))
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("error not passed on: %v", err)
		}
		testkit.View(t, r, func(tx store.Tx) error {
			if n, _ := tx.ElementCount(); n != 0 {
				t.Errorf("after error %d elements stored", n)
			}
			if p, _ := tx.Sources(); len(p) != 0 {
				t.Errorf("after error sources stored: %v", p)
			}
			return nil
		})
	})

	t.Run("Vorschau verwirft", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error { return tx.PutElement(el("A-1", "Eins")) })
		err := r.Preview(func(tx store.Tx) error {
			e, _ := tx.Element("A-1")
			importer.SetValue(e.Attrs, "name", "excel", "Geändert", "", "", now)
			if err := tx.PutElement(e); err != nil {
				return err
			}
			if err := tx.PutElement(el("A-2", "Zwei")); err != nil {
				return err
			}
			if n, _ := tx.ElementCount(); n != 2 { // visible inside the preview
				t.Errorf("in the preview %d elements", n)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		testkit.View(t, r, func(tx store.Tx) error {
			if n, _ := tx.ElementCount(); n != 1 {
				t.Errorf("after preview %d elements", n)
			}
			if e, _ := tx.Element("A-1"); e.Attrs["name"][0].V != "Eins" {
				t.Errorf("preview changed a value: %+v", e.Attrs["name"])
			}
			return nil
		})
	})

	t.Run("Element und Beziehung löschen", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, k := range []string{"A-1", "A-2", "A-3"} {
				if err := tx.PutElement(el(k, k)); err != nil {
					return err
				}
			}
			for _, id := range []string{"depends_on|A-1|A-2", "depends_on|A-3|A-1", "depends_on|A-2|A-3"} {
				p := strings.Split(id, "|")
				if err := tx.PutRelation(&model.Relation{ID: id, Type: p[0], From: p[1], To: p[2], Attrs: map[string][]model.Value{}}); err != nil {
					return err
				}
			}
			return nil
		})
		// deleting an element takes its relations with it
		testkit.Update(t, r, func(tx store.Tx) error { return tx.DeleteElement("A-1") })
		testkit.View(t, r, func(tx store.Tx) error {
			rels, _ := tx.Relations()
			if len(rels) != 1 || rels[0].ID != "depends_on|A-2|A-3" {
				t.Errorf("after DeleteElement: %v", rels)
			}
			if e, _ := tx.Element("A-1"); e != nil {
				t.Error("A-1 still there")
			}
			return nil
		})
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.DeleteRelation("depends_on|A-2|A-3"); err != nil {
				return err
			}
			if err := tx.DeleteRelation("gibt es nicht"); err != nil {
				return err
			}
			return tx.DeleteElement("gibt es nicht")
		})
		if els, rels, _ := testkit.Counts(t, r); els != 2 || rels != 0 {
			t.Errorf("after DeleteRelation: %d elements, %d relations", els, rels)
		}
		// a relation created again goes to the end of the order
		testkit.Update(t, r, func(tx store.Tx) error {
			_ = tx.PutRelation(&model.Relation{ID: "x|A-2|A-3", Type: "x", From: "A-2", To: "A-3", Attrs: map[string][]model.Value{}})
			return tx.PutRelation(&model.Relation{ID: "y|A-3|A-2", Type: "y", From: "A-3", To: "A-2", Attrs: map[string][]model.Value{}})
		})
		testkit.View(t, r, func(tx store.Tx) error {
			if rels, _ := tx.Relations(); len(rels) != 2 || rels[0].ID != "x|A-2|A-3" {
				t.Errorf("order: %v", rels)
			}
			return nil
		})
	})

	t.Run("Löschen", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			_ = tx.SetSource("excel", 50)
			_ = tx.AddImport(model.ImportLog{Time: now})
			return tx.PutElement(el("A-1", "Eins"))
		})
		testkit.Update(t, r, func(tx store.Tx) error { return tx.Reset() })
		if els, rels, imps := testkit.Counts(t, r); els+rels+imps != 0 {
			t.Errorf("after deleting: %d elements, %d relations, %d audit log", els, rels, imps)
		}
	})
}

// testRepositoryAccounts checks accounts, sessions, failed attempts, audit log
// and "who changed it".
func testRepositoryAccounts(t *testing.T, open func(t *testing.T) store.Repository) {
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	user := func(id, name, role string) *model.User {
		return &model.User{ID: id, Username: name, DisplayName: strings.ToUpper(name), Role: role,
			PasswordHash: "pbkdf2-sha256$1$x$y", Active: true, AuthSource: "local", CreatedAt: now}
	}

	t.Run("Konten", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.PutUser(user("u2", "zoe", model.RoleReader)); err != nil {
				return err
			}
			return tx.PutUser(user("u1", "anna", model.RoleAdmin))
		})
		testkit.View(t, r, func(tx store.Tx) error {
			us, _ := tx.Users()
			if len(us) != 2 || us[0].Username != "anna" || us[1].Username != "zoe" {
				t.Errorf("accounts not sorted by name: %+v", us)
			}
			if n, _ := tx.UserCount(); n != 2 {
				t.Errorf("UserCount %d", n)
			}
			u, _ := tx.UserByName("anna")
			if u == nil || u.ID != "u1" || u.Role != model.RoleAdmin || !u.Active || u.DisplayName != "ANNA" ||
				u.PasswordHash != "pbkdf2-sha256$1$x$y" || u.AuthSource != "local" || !u.CreatedAt.Equal(now) || !u.LastLoginAt.IsZero() {
				t.Errorf("anna: %+v", u)
			}
			if u, _ := tx.User("u2"); u == nil || u.Username != "zoe" {
				t.Errorf("User(u2): %+v", u)
			}
			if u, _ := tx.User("fehlt"); u != nil {
				t.Errorf("unknown account: %+v", u)
			}
			if u, _ := tx.UserByName("fehlt"); u != nil {
				t.Errorf("unknown name: %+v", u)
			}
			return nil
		})
		// change: lock, role, last login; only Put takes effect
		testkit.Update(t, r, func(tx store.Tx) error {
			u, _ := tx.User("u2")
			u.Active, u.Role, u.LastLoginAt = false, model.RoleArchitect, now.Add(time.Hour)
			return tx.PutUser(u)
		})
		testkit.Update(t, r, func(tx store.Tx) error {
			u, _ := tx.User("u1")
			u.Role = model.RoleReader // without Put
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			u, _ := tx.User("u2")
			if u.Active || u.Role != model.RoleArchitect || !u.LastLoginAt.Equal(now.Add(time.Hour)) {
				t.Errorf("after change: %+v", u)
			}
			if u, _ := tx.User("u1"); u.Role != model.RoleAdmin {
				t.Errorf("change stored without Put: %+v", u)
			}
			return nil
		})
		// the name of another account is taken
		if err := r.Update(func(tx store.Tx) error { return tx.PutUser(user("u3", "anna", model.RoleReader)) }); err == nil {
			t.Error("duplicate user name stored")
		}
	})

	t.Run("Sitzungen", func(t *testing.T) {
		r := open(t)
		sess := func(h, uid string, last, exp time.Time) *model.Session {
			return &model.Session{IDHash: h, UserID: uid, CreatedAt: now, LastSeenAt: last, ExpiresAt: exp}
		}
		testkit.Update(t, r, func(tx store.Tx) error {
			_ = tx.PutUser(user("u1", "anna", model.RoleAdmin))
			_ = tx.PutUser(user("u2", "zoe", model.RoleReader))
			for _, s := range []*model.Session{
				sess("a", "u1", now, now.Add(48*time.Hour)),
				sess("b", "u1", now, now.Add(48*time.Hour)),
				sess("c", "u2", now, now.Add(48*time.Hour)),
				sess("alt", "u2", now.Add(-13*time.Hour), now.Add(48*time.Hour)), // unused for too long
				sess("ende", "u2", now, now),                                     // end reached
			} {
				if err := tx.PutSession(s); err != nil {
					return err
				}
			}
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			s, _ := tx.Session("a")
			if s == nil || s.UserID != "u1" || !s.CreatedAt.Equal(now) || !s.ExpiresAt.Equal(now.Add(48*time.Hour)) {
				t.Errorf("session a: %+v", s)
			}
			if s, _ := tx.Session("fehlt"); s != nil {
				t.Errorf("unknown session: %+v", s)
			}
			return nil
		})
		testkit.Update(t, r, func(tx store.Tx) error {
			s, _ := tx.Session("a")
			s.LastSeenAt = now.Add(time.Minute)
			if err := tx.PutSession(s); err != nil {
				return err
			}
			if err := tx.DeleteExpiredSessions(now, now.Add(-12*time.Hour)); err != nil {
				return err
			}
			if err := tx.DeleteSession("b"); err != nil {
				return err
			}
			return tx.DeleteSession("gibt es nicht")
		})
		have := func(want ...string) {
			t.Helper()
			testkit.View(t, r, func(tx store.Tx) error {
				for _, h := range []string{"a", "b", "c", "alt", "ende"} {
					s, _ := tx.Session(h)
					if (s != nil) != slices.Contains(want, h) {
						t.Errorf("session %s: %+v, expected present=%v", h, s, slices.Contains(want, h))
					}
				}
				return nil
			})
		}
		have("a", "c")
		testkit.View(t, r, func(tx store.Tx) error {
			if s, _ := tx.Session("a"); !s.LastSeenAt.Equal(now.Add(time.Minute)) {
				t.Errorf("LastSeenAt: %+v", s)
			}
			return nil
		})
		testkit.Update(t, r, func(tx store.Tx) error { return tx.DeleteUserSessions("u2") })
		have("a")
	})

	t.Run("Fehlversuche", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, f := range []*model.LoginFailure{
				{Username: "anna", Remote: "10.0.0.1", Count: 5, LockedUntil: now.Add(15 * time.Minute), LastAt: now},
				{Username: "anna", Remote: "10.0.0.2", Count: 1, LastAt: now},
				{Username: "niemand", Remote: "10.0.0.1", Count: 2, LastAt: now},
			} {
				if err := tx.PutLoginFailure(f); err != nil {
					return err
				}
			}
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			f, _ := tx.LoginFailure("anna", "10.0.0.1")
			if f == nil || f.Count != 5 || !f.LockedUntil.Equal(now.Add(15*time.Minute)) || !f.LastAt.Equal(now) {
				t.Errorf("anna/10.0.0.1: %+v", f)
			}
			if f, _ := tx.LoginFailure("anna", "10.0.0.2"); f == nil || !f.LockedUntil.IsZero() {
				t.Errorf("anna/10.0.0.2: %+v", f)
			}
			if f, _ := tx.LoginFailure("anna", "10.0.0.9"); f != nil {
				t.Errorf("unknown pair: %+v", f)
			}
			return nil
		})
		testkit.Update(t, r, func(tx store.Tx) error {
			f, _ := tx.LoginFailure("niemand", "10.0.0.1")
			f.Count = 3
			if err := tx.PutLoginFailure(f); err != nil {
				return err
			}
			return tx.DeleteLoginFailure("anna", "10.0.0.2")
		})
		testkit.View(t, r, func(tx store.Tx) error {
			if f, _ := tx.LoginFailure("niemand", "10.0.0.1"); f.Count != 3 {
				t.Errorf("nobody: %+v", f)
			}
			if f, _ := tx.LoginFailure("anna", "10.0.0.2"); f != nil {
				t.Errorf("not deleted: %+v", f)
			}
			return nil
		})
		testkit.Update(t, r, func(tx store.Tx) error { return tx.ClearLoginFailures("anna") })
		testkit.View(t, r, func(tx store.Tx) error {
			if f, _ := tx.LoginFailure("anna", "10.0.0.1"); f != nil {
				t.Errorf("lockout not lifted: %+v", f)
			}
			if f, _ := tx.LoginFailure("niemand", "10.0.0.1"); f == nil {
				t.Error("other counter deleted")
			}
			return nil
		})
	})

	t.Run("Protokoll und wer hat geändert", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			_ = tx.PutUser(user("u1", "anna", model.RoleAdmin))
			_ = tx.PutUser(user("u2", "zoe", model.RoleArchitect))
			if err := tx.AddAudit(model.AuditEntry{Time: now, Action: "login_failed", Object: "anna", Remote: "10.0.0.1"}); err != nil {
				return err
			}
			if err := tx.AddAudit(model.AuditEntry{Time: now.Add(time.Second), UserID: "u1", Action: "field_changed", Object: "A-1",
				Detail: "Name: „Eins“ → „One“", Remote: "10.0.0.1"}); err != nil {
				return err
			}
			e := &model.Element{Key: "A-1", Type: "application", Attrs: map[string][]model.Value{
				"name":    {{Source: model.ManualSource, V: "One", At: now, By: "u1"}, {Source: "excel", V: "Eins", At: now}},
				"version": {{Source: model.ManualSource, V: "2", At: now, By: "u1"}},
			}}
			_ = tx.PutElement(e)
			_ = tx.PutElement(&model.Element{Key: "A-2", Type: "application", Attrs: map[string][]model.Value{}})
			_ = tx.PutRelation(&model.Relation{ID: "r1", Type: "depends_on", From: "A-1", To: "A-2",
				Attrs: map[string][]model.Value{"criticality": {{Source: model.ManualSource, V: "high", At: now, By: "u2"}}}})
			return tx.AddImport(model.ImportLog{Time: now, File: "x.xlsx", Source: "excel", User: "u2", New: 1})
		})
		// only the person changes: still stored
		testkit.Update(t, r, func(tx store.Tx) error {
			e, _ := tx.Element("A-1")
			e.Attrs["version"][0].By = "u2"
			return tx.PutElement(e)
		})
		testkit.View(t, r, func(tx store.Tx) error {
			au, _ := tx.Audit()
			if len(au) != 2 || au[0].Action != "login_failed" || au[0].UserID != "" || au[0].Object != "anna" ||
				au[1].UserID != "u1" || au[1].Detail != "Name: „Eins“ → „One“" || au[1].Remote != "10.0.0.1" || !au[1].Time.Equal(now.Add(time.Second)) {
				t.Errorf("audit log: %+v", au)
			}
			e, _ := tx.Element("A-1")
			if n := e.Attrs["name"]; len(n) != 2 || n[0].By != "u1" || n[1].By != "" {
				t.Errorf("Name: %+v", n)
			}
			if v := e.Attrs["version"]; v[0].By != "u2" {
				t.Errorf("version: %+v", v)
			}
			if rel, _ := tx.Relation("r1"); rel.Attrs["criticality"][0].By != "u2" {
				t.Errorf("relation: %+v", rel.Attrs)
			}
			if im, _ := tx.Imports(); len(im) != 1 || im[0].User != "u2" {
				t.Errorf("import log: %+v", im)
			}
			return nil
		})
		// 'Delete all data' leaves accounts, sessions, failed attempts and audit log in place
		testkit.Update(t, r, func(tx store.Tx) error {
			_ = tx.PutSession(&model.Session{IDHash: "s", UserID: "u1", CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)})
			_ = tx.PutLoginFailure(&model.LoginFailure{Username: "zoe", Remote: "x", Count: 1, LastAt: now})
			return tx.Reset()
		})
		testkit.View(t, r, func(tx store.Tx) error {
			n, _ := tx.UserCount()
			s, _ := tx.Session("s")
			f, _ := tx.LoginFailure("zoe", "x")
			au, _ := tx.Audit()
			els, _ := tx.ElementCount()
			if n != 2 || s == nil || f == nil || len(au) != 2 || els != 0 {
				t.Errorf("after reset: %d accounts, session %v, failed attempt %v, %d audit log, %d elements", n, s, f, len(au), els)
			}
			return nil
		})
	})
}

func TestJSONRepository(t *testing.T) {
	open := func(t *testing.T) store.Repository { return store.NewJSONRepo("") }
	testRepository(t, open)
	testRepositoryAccounts(t, open)
	testRepositoryTokens(t, open)
	testRepositoryMaintainers(t, open)
	testRepositoryPlanStates(t, open)
}

func TestSQLiteRepository(t *testing.T) {
	open := func(t *testing.T) store.Repository {
		r, err := store.OpenSQLite(filepath.Join(t.TempDir(), "openeam.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		return r
	}
	testRepository(t, open)
	testRepositoryAccounts(t, open)
	testRepositoryTokens(t, open)
	testRepositoryMaintainers(t, open)
	testRepositoryPlanStates(t, open)
}

func TestJSONFileKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data_object", "store.json")
	r := store.NewJSONRepo(path)
	sh := testkit.LoadSheets(t, "nordwind-beispieldaten.xlsx")
	testkit.ImportSheet(t, r, testkit.SheetByName(sh, "Anwendungssysteme"), "application", "excel", 50)
	// open again: same state from the file
	r2 := store.NewJSONRepo(path)
	if els, _, _ := testkit.Counts(t, r2); els != 9 {
		t.Errorf("after opening again %d elements, expected 9", els)
	}
	if r2.Location() != path {
		t.Errorf("Location %q", r2.Location())
	}
	// a failed transaction does not change the file
	_ = r2.Update(func(tx store.Tx) error {
		_ = tx.Reset()
		return errors.New("Abbruch")
	})
	if els, _, _ := testkit.Counts(t, store.NewJSONRepo(path)); els != 9 {
		t.Errorf("file changed after abort: %d elements", els)
	}
}

// Contract test for service accounts, access keys and the creating source of a
// relation.
func testRepositoryTokens(t *testing.T, open func(t *testing.T) store.Repository) {
	now := time.Date(2026, 11, 7, 10, 0, 0, 123456789, time.UTC)

	t.Run("Dienstkonto", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.PutUser(&model.User{ID: "p1", Username: "max", DisplayName: "Max", Role: model.RoleAdmin,
				PasswordHash: "x", Active: true, AuthSource: "local", CreatedAt: now}); err != nil {
				return err
			}
			return tx.PutUser(&model.User{ID: "d1", Username: "monitoring", DisplayName: "Monitoring", Kind: model.KindService,
				Active: true, AuthSource: "local", CreatedAt: now})
		})
		testkit.View(t, r, func(tx store.Tx) error {
			d, _ := tx.UserByName("monitoring")
			if d == nil || d.Kind != model.KindService || d.Role != "" || d.PasswordHash != "" || !d.Active {
				t.Errorf("service account: %+v", d)
			}
			if p, _ := tx.User("p1"); p == nil || p.Kind != "" || p.Role != model.RoleAdmin {
				t.Errorf("person: %+v", p)
			}
			return nil
		})
		// same name as a person: taken (one shared name space)
		if err := r.Update(func(tx store.Tx) error {
			return tx.PutUser(&model.User{ID: "d2", Username: "max", Kind: model.KindService, Active: true, CreatedAt: now})
		}); err == nil {
			t.Error("service account stored with the name of a person")
		}
	})

	t.Run("Schlüssel", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, u := range []*model.User{
				{ID: "p1", Username: "max", DisplayName: "Max", Role: model.RoleAdmin, PasswordHash: "x", Active: true, AuthSource: "local", CreatedAt: now},
				{ID: "d1", Username: "monitoring", DisplayName: "Monitoring", Kind: model.KindService, Active: true, AuthSource: "local", CreatedAt: now},
			} {
				if err := tx.PutUser(u); err != nil {
					return err
				}
			}
			if err := tx.PutToken(&model.APIToken{ID: "BBBB", UserID: "d1", Label: "Dashboard", Role: model.TokenRead,
				SecretHash: "h2", CreatedAt: now.Add(time.Minute), CreatedBy: "p1", ExpiresAt: now.AddDate(1, 0, 0)}); err != nil {
				return err
			}
			return tx.PutToken(&model.APIToken{ID: "AAAA", UserID: "d1", Label: "Monitoring nachts", Role: model.TokenDeliver,
				Source: "Monitoring", Types: []string{"it_system", "hardware"}, SecretHash: "h1",
				CreatedAt: now, CreatedBy: "p1", ExpiresAt: now.AddDate(1, 0, 0)})
		})
		testkit.View(t, r, func(tx store.Tx) error {
			l, _ := tx.Tokens()
			if len(l) != 2 || l[0].ID != "AAAA" || l[1].ID != "BBBB" {
				t.Fatalf("order of creation: %+v", l)
			}
			k, _ := tx.Token("AAAA")
			if k == nil || k.UserID != "d1" || k.Label != "Monitoring nachts" || k.Role != model.TokenDeliver ||
				k.Source != "Monitoring" || strings.Join(k.Types, ",") != "it_system,hardware" || k.SecretHash != "h1" ||
				!k.CreatedAt.Equal(now) || k.CreatedBy != "p1" || !k.ExpiresAt.Equal(now.AddDate(1, 0, 0)) ||
				!k.RevokedAt.IsZero() || k.RevokedBy != "" || !k.ExpiryNotedAt.IsZero() || !k.RejectedNotedAt.IsZero() ||
				!k.LastUsedAt.IsZero() || k.LastUsedFrom != "" {
				t.Errorf("key: %+v", k)
			}
			if k, _ := tx.Token("BBBB"); k == nil || k.Types == nil || len(k.Types) != 0 || k.Source != "" {
				t.Errorf("read key: %+v", k)
			}
			if k, _ := tx.Token("fehlt"); k != nil {
				t.Errorf("unknown identifier: %+v", k)
			}
			return nil
		})
		// change: lock, notes, used; only Put takes effect
		testkit.Update(t, r, func(tx store.Tx) error {
			k, _ := tx.Token("AAAA")
			k.RevokedAt, k.RevokedBy = now.Add(2*time.Hour), "p1"
			k.ExpiryNotedAt, k.RejectedNotedAt = now.Add(time.Hour), now.Add(3*time.Hour)
			k.LastUsedAt, k.LastUsedFrom = now.Add(90*time.Minute), "10.0.4.17"
			k.ExpiresAt = now.AddDate(2, 0, 0)
			if err := tx.PutToken(k); err != nil {
				return err
			}
			b, _ := tx.Token("BBBB")
			b.Label = "ohne Put"
			return nil
		})
		testkit.View(t, r, func(tx store.Tx) error {
			k, _ := tx.Token("AAAA")
			if !k.RevokedAt.Equal(now.Add(2*time.Hour)) || k.RevokedBy != "p1" || !k.ExpiryNotedAt.Equal(now.Add(time.Hour)) ||
				!k.RejectedNotedAt.Equal(now.Add(3*time.Hour)) || !k.LastUsedAt.Equal(now.Add(90*time.Minute)) ||
				k.LastUsedFrom != "10.0.4.17" || !k.ExpiresAt.Equal(now.AddDate(2, 0, 0)) {
				t.Errorf("after change: %+v", k)
			}
			if b, _ := tx.Token("BBBB"); b.Label != "Dashboard" {
				t.Errorf("change stored without Put: %+v", b)
			}
			return nil
		})
		// key for an unknown account: error
		if err := r.Update(func(tx store.Tx) error {
			return tx.PutToken(&model.APIToken{ID: "CCCC", UserID: "fehlt", Label: "x", Role: model.TokenRead, SecretHash: "h",
				CreatedAt: now, CreatedBy: "p1", ExpiresAt: now})
		}); err == nil {
			t.Error("key without account stored")
		}
		// 'Delete all data' leaves keys in place, also the delivery key
		// with its source
		testkit.Update(t, r, func(tx store.Tx) error {
			if err := tx.SetSource("Monitoring", 80); err != nil {
				return err
			}
			return tx.Reset()
		})
		testkit.View(t, r, func(tx store.Tx) error {
			if l, _ := tx.Tokens(); len(l) != 2 {
				t.Errorf("after reset %d keys", len(l))
			}
			if k, _ := tx.Token("AAAA"); k == nil || k.Source != "Monitoring" {
				t.Errorf("delivery key after reset: %+v", k)
			}
			return nil
		})
	})

	t.Run("Anlegende Quelle einer Beziehung", func(t *testing.T) {
		r := open(t)
		testkit.Update(t, r, func(tx store.Tx) error {
			for _, k := range []string{"I-1", "H-1", "H-2"} {
				if err := tx.PutElement(&model.Element{Key: k, Type: "it_system", Attrs: map[string][]model.Value{}}); err != nil {
					return err
				}
			}
			if err := tx.PutRelation(&model.Relation{ID: "a", Type: "runs_on", From: "I-1", To: "H-1",
				Attrs: map[string][]model.Value{}, CreatedBySource: "Monitoring"}); err != nil {
				return err
			}
			return tx.PutRelation(&model.Relation{ID: "b", Type: "runs_on", From: "I-1", To: "H-2", Attrs: map[string][]model.Value{}})
		})
		// putting it again does not change the creating source
		testkit.Update(t, r, func(tx store.Tx) error {
			return tx.PutRelation(&model.Relation{ID: "a", Type: "runs_on", From: "I-1", To: "H-1",
				Attrs: map[string][]model.Value{}, CreatedBySource: "Excel"})
		})
		testkit.View(t, r, func(tx store.Tx) error {
			a, _ := tx.Relation("a")
			b, _ := tx.Relation("b")
			if a == nil || a.CreatedBySource != "Monitoring" || b == nil || b.CreatedBySource != "" {
				t.Errorf("creating source: %+v %+v", a, b)
			}
			if l, _ := tx.Relations(); len(l) != 2 || l[0].CreatedBySource != "Monitoring" {
				t.Errorf("Relations: %+v", l)
			}
			// a source without a fixed priority does not appear in Sources()
			if s, _ := tx.Sources(); len(s) != 0 {
				t.Errorf("sources: %v", s)
			}
			return nil
		})
	})
}
