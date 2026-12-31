package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// TestLanguageOnAccount checks the choice over HTTP. Without a setting the browser
// applies, with a setting the account (also against the browser), empty = the
// browser again; unknown language 400 with field. /api/state returns the texts
// of the chosen language (missing ones in German), both stores.
func TestLanguageOnAccount(t *testing.T) {
	r := testkit.NewRepo(t)
	h := loggedIn(t, &Server{repo: r}, model.RoleReader)
	en := func(req *http.Request) { req.Header.Set("Accept-Language", "en-GB,en;q=0.9") }
	status := func(prep func(*http.Request)) AuthStatus {
		t.Helper()
		var st AuthStatus
		rec := call(h, "GET", "/api/auth/status", "", prep)
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
			t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
		}
		return st
	}
	// texts like the UI: language from the status, then /api/texts
	locale := func(prep func(*http.Request)) string {
		t.Helper()
		var tx map[string]string
		rec := call(h, "GET", "/api/texts?lang="+status(prep).Language, "", prep)
		if err := json.Unmarshal(rec.Body.Bytes(), &tx); err != nil {
			t.Fatal(err)
		}
		if want := lang.T(tx["_meta.locale"][:2], "type.application"); tx["type.application"] != want {
			t.Errorf("texts of the language in /api/texts: %q, want %q", tx["type.application"], want)
		}
		return tx["_meta.locale"]
	}
	if st := status(nil); st.Language != "de" || len(st.Languages) < 2 {
		t.Errorf("no choice: %+v", st)
	}
	if st := status(en); st.Language != "en" || locale(en) != "en-GB" || locale(nil) != "de-DE" {
		t.Errorf("browser English: %+v", st)
	}
	if rec := call(h, "POST", "/api/auth/language", `{"language":"en"}`, nil); rec.Code != 200 {
		t.Fatalf("set language: %d %s", rec.Code, rec.Body.String())
	}
	if st := status(nil); st.Language != "en" || locale(nil) != "en-GB" {
		t.Errorf("account English, browser without setting: %+v", st)
	}
	call(h, "POST", "/api/auth/language", `{"language":"de"}`, nil)
	if st := status(en); st.Language != "de" || locale(en) != "de-DE" {
		t.Errorf("account German before browser English: %+v", st)
	}
	rec := call(h, "POST", "/api/auth/language", `{"language":"xx"}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"language"`) {
		t.Errorf("unknown language: %d %s", rec.Code, rec.Body.String())
	}
	call(h, "POST", "/api/auth/language", `{"language":""}`, nil)
	if st := status(en); st.Language != "en" {
		t.Errorf("choice withdrawn, browser English: %+v", st)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		u, err := tx.UserByName("test-" + model.RoleReader)
		if err == nil && u.Language != "" {
			t.Errorf("stored: %q", u.Language)
		}
		return err
	})
}

// TestLanguageOnLogin: login and setup answer with the account's language,
// with choice and list, so the UI takes it over without reloading. After
// logging out the browser's language applies again.
func TestLanguageOnLogin(t *testing.T) {
	r := testkit.NewRepo(t)
	sv := &Server{repo: r}
	h := sv.Routes()
	acceptLang := func(l string) func(*http.Request) {
		return func(req *http.Request) { req.Header.Set("Accept-Language", l) }
	}
	decodeStatus := func(rec *httptest.ResponseRecorder) AuthStatus {
		t.Helper()
		var st AuthStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
			t.Fatalf("response: %d %s", rec.Code, rec.Body.String())
		}
		return st
	}
	anna := testkit.TestUser(t, r, "anna", model.RoleReader, testPassword)
	testkit.TestUser(t, r, "bert", model.RoleReader, testPassword)
	testkit.Update(t, r, func(tx store.Tx) error { return accounts.SetOwnLanguage(tx, anna.ID, "en") })
	login := func(name, browser string) (AuthStatus, *http.Cookie) {
		t.Helper()
		rec := call(h, "POST", "/api/auth/login", `{"username":"`+name+`","password":"`+testPassword+`"}`, acceptLang(browser))
		st := decodeStatus(rec)
		for _, c := range rec.Result().Cookies() {
			if c.Name == "session" {
				return st, c
			}
		}
		t.Fatal("no session cookie")
		return st, nil
	}

	// account English, browser German: the response carries the account's language
	st, cookie := login("anna", "de-DE,de;q=0.9")
	if st.User == nil || st.Language != "en" || st.AccountLanguage != "en" || len(st.Languages) < 2 {
		t.Errorf("login with account English: %+v", st)
	}
	var tx map[string]string
	json.Unmarshal(call(h, "GET", "/api/texts?lang="+st.Language, "", nil).Body.Bytes(), &tx)
	if tx["_meta.locale"] != "en-GB" {
		t.Errorf("texts after login: %q", tx["_meta.locale"])
	}
	withCookie := func(browser string) func(*http.Request) {
		return func(req *http.Request) { req.AddCookie(cookie); req.Header.Set("Accept-Language", browser) }
	}
	if st := decodeStatus(call(h, "GET", "/api/auth/status", "", withCookie("de-DE"))); st.Language != "en" || st.AccountLanguage != "en" {
		t.Errorf("status after login: %+v", st)
	}
	// logout: login page in the browser's language, without choice
	if rec := call(h, "POST", "/api/auth/logout", "{}", withCookie("de-DE")); rec.Code != 200 {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
	if st := decodeStatus(call(h, "GET", "/api/auth/status", "", withCookie("de-DE"))); st.User != nil || st.Language != "de" || st.AccountLanguage != "" || len(st.Languages) < 2 {
		t.Errorf("status after logout: %+v", st)
	}
	// cross-check: account without choice follows the browser
	if st, _ := login("bert", "en-GB,en;q=0.9"); st.Language != "en" || st.AccountLanguage != "" {
		t.Errorf("account without choice, browser English: %+v", st)
	}
	if st, _ := login("bert", ""); st.Language != "de" || st.AccountLanguage != "" {
		t.Errorf("account without choice, browser without setting: %+v", st)
	}

	// setup: same response as the status
	sv2 := &Server{repo: testkit.NewRepo(t)}
	code, err := sv2.PrepareSetup()
	if err != nil {
		t.Fatal(err)
	}
	body := `{"code":"` + code + `","username":"max","displayName":"Max","password":"` + testPassword + `"}`
	if st := decodeStatus(call(sv2.Routes(), "POST", "/api/auth/setup", body, acceptLang("en"))); st.User == nil || st.Language != "en" || st.AccountLanguage != "" || len(st.Languages) < 2 || len(st.Rights) == 0 {
		t.Errorf("setup: %+v", st)
	}

	// UI: takes the language from the login response and falls back
	// to the browser when the session has expired
	jsb, _ := fs.ReadFile(web.Files, "app.js")
	js := string(jsb)
	for _, want := range []string{
		"const st = await postJSON('/api/auth/login'",
		"if (st.language && st.language !== LANG) await loadTexts(st.language);",
		"renderLangPick(st);",
		"if (ME) browserTexts();",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("web/app.js: %q missing", want)
		}
	}
}
