package server

import (
	"encoding/json"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestVersionInResponses: the program version appears in whoami (key and
// session) and in the account bar status, there only when logged in.
func TestVersionInResponses(t *testing.T) {
	f := v1Setup(t)
	f.sv.Version = "0.9.0"
	var w WhoAmI
	rec := call(f.h, "GET", "/api/v1/whoami", "", bearer(f.read))
	json.Unmarshal(rec.Body.Bytes(), &w)
	if rec.Code != 200 || w.Version != "0.9.0" {
		t.Errorf("whoami with key: %d %s", rec.Code, rec.Body.String())
	}
	h := asUser(t, f.h, f.r, "lea", model.RoleReader)
	w = WhoAmI{}
	json.Unmarshal(call(h, "GET", "/api/v1/whoami", "", nil).Body.Bytes(), &w)
	if w.Version != "0.9.0" {
		t.Errorf("whoami with session: %+v", w)
	}

	var st AuthStatus
	json.Unmarshal(call(h, "GET", "/api/auth/status", "", nil).Body.Bytes(), &st)
	if st.User == nil || st.Version != "0.9.0" {
		t.Errorf("status logged in: %+v", st)
	}
	anon := call(f.h, "GET", "/api/auth/status", "", nil)
	st = AuthStatus{}
	json.Unmarshal(anon.Body.Bytes(), &st)
	if st.User != nil || st.Version != "" {
		t.Errorf("status without login shows the version: %s", anon.Body.String())
	}
}

// TestVersionDefault: without a version set by main the server says "dev".
func TestVersionDefault(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	h := loggedIn(t, sv, model.RoleReader)
	var st AuthStatus
	json.Unmarshal(call(h, "GET", "/api/auth/status", "", nil).Body.Bytes(), &st)
	if st.Version != "dev" {
		t.Errorf("version %q, want dev", st.Version)
	}
}
