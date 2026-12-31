package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestV1LanguageFromAcceptLanguage: /api/v1 returns texts (detail, title) only
// by Accept-Language, never by the account's language; keys and codes stay the
// same. The OpenAPI description is always English. The test sets the English
// texts itself.
func TestV1LanguageFromAcceptLanguage(t *testing.T) {
	en := lang.Texts()["en"]
	saved := map[string]string{}
	for k, v := range map[string]string{
		"err.api.element_unknown": `There is no element with key "{key}".`,
		"api.problem.404":         "Not found",
		"spec.info.title":         "IT landscape, interface v1",
	} {
		saved[k] = en[k]
		en[k] = v
	}
	specMu.Lock()
	specJSON = map[string][]byte{}
	specMu.Unlock()
	defer func() {
		for k, v := range saved {
			if v == "" {
				delete(en, k)
			} else {
				en[k] = v
			}
		}
		specMu.Lock()
		specJSON = map[string][]byte{}
		specMu.Unlock()
	}()

	r := testkit.NewRepo(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleReader)
	if rec := call(h, "POST", "/api/auth/language", `{"language":"en"}`, nil); rec.Code != 200 {
		t.Fatalf("set language: %d %s", rec.Code, rec.Body.String())
	}
	accept := func(l string) func(*http.Request) {
		return func(req *http.Request) {
			if l != "" {
				req.Header.Set("Accept-Language", l)
			}
		}
	}
	for _, c := range []struct{ accept, detail, title, spec string }{
		{"", `Ein Element mit der Kennung "X-9" gibt es nicht.`, "Nicht gefunden", "IT landscape, interface v1"},
		{"de-DE", `Ein Element mit der Kennung "X-9" gibt es nicht.`, "Nicht gefunden", "IT landscape, interface v1"},
		{"en-GB,en;q=0.9", `There is no element with key "X-9".`, "Not found", "IT landscape, interface v1"},
	} {
		rec := call(h, "GET", "/api/v1/elements/X-9", "", accept(c.accept))
		body := rec.Body.String()
		if rec.Code != 404 || !strings.Contains(body, `"code":"not_found"`) ||
			!strings.Contains(body, `"detail":`+jsonStr(c.detail)) || !strings.Contains(body, `"title":"`+c.title+`"`) {
			t.Errorf("Accept-Language %q: %d %s", c.accept, rec.Code, body)
		}
		rec = call(h, "GET", "/api/v1/openapi.json", "", accept(c.accept))
		if !strings.Contains(rec.Body.String(), `"title": "`+c.spec+`"`) {
			t.Errorf("OpenAPI with Accept-Language %q: title missing (%q)", c.accept, c.spec)
		}
	}
}

func jsonStr(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// TestAuditInReaderLanguage: summary texts in the audit log are stored as a
// message (key and values) in the database and appear in the reader's
// language; the stored German version remains.
func TestAuditInReaderLanguage(t *testing.T) {
	en := lang.Texts()["en"]
	for k, v := range map[string]string{
		"audit.import.priority_changed": "Priority {before} → {after}",
		"audit.label.priority_changed":  "Priority changed",
	} {
		old, had := en[k]
		en[k] = v
		defer func() {
			if had {
				en[k] = old
			} else {
				delete(en, k)
			}
		}()
	}
	r := testkit.NewRepo(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleAdmin)
	if rec := call(h, "POST", "/api/manual/priority", `{"priority":95}`, nil); rec.Code != 200 {
		t.Fatalf("priority: %d %s", rec.Code, rec.Body.String())
	}
	read := func(accept string) accounts.AuditEntryView {
		t.Helper()
		var p accounts.AuditPage
		rec := call(h, "GET", "/api/audit?action=priority_changed", "", func(req *http.Request) {
			if accept != "" {
				req.Header.Set("Accept-Language", accept)
			}
		})
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || len(p.Entries) != 1 {
			t.Fatalf("audit log: %d %s", rec.Code, rec.Body.String())
		}
		return p.Entries[0]
	}
	if e := read(""); e.Detail != "Priorität 90 → 95" || e.ActionLabel != "Priorität geändert" || e.Msg != nil {
		t.Errorf("German: %+v", e)
	}
	if e := read("en-GB"); e.Detail != "Priority 90 → 95" || e.ActionLabel != "Priority changed" {
		t.Errorf("English: %+v", e)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		es, _, err := tx.AuditQuery(store.AuditFilter{Action: "priority_changed", Limit: 10})
		if err == nil && (len(es) != 1 || es[0].Detail != "Priorität 90 → 95" || es[0].Msg == nil || es[0].Msg.Key != "audit.import.priority_changed") {
			t.Errorf("stored: %+v", es)
		}
		return err
	})
}
