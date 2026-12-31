package server

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// ownUserField is the hidden field with the own user name in front of each
// field for the own password.
const ownUserField = `<input type="text" class="own-user" autocomplete="username" tabindex="-1" aria-hidden="true" readonly hidden>`

// TestOwnPasswordFieldsForPasswordManager: Firefox took the tenant name typed
// into the dialog "Delete" as the user name and offered to save it with the
// password of the system administrator. Every field for the own password
// (current-password, outside the sign-in form) has the hidden field with the
// own user name (autocomplete=username) right in front of it, inside the same
// dialog or block; any other text field there is autocomplete=off; and app.js
// fills the hidden fields with the user name of the session.
func TestOwnPasswordFieldsForPasswordManager(t *testing.T) {
	b, err := os.ReadFile(testkit.Path(t, "web", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	lines := strings.Split(html, "\n")
	pwField := regexp.MustCompile(`<input type="password" id="([a-z0-9-]+)" autocomplete="current-password"`)
	found := map[string]bool{}
	for i, l := range lines {
		m := pwField.FindStringSubmatch(l)
		if m == nil || m[1] == "auth-pw" { // the sign-in form has its real user name field
			continue
		}
		found[m[1]] = true
		if i == 0 || strings.TrimSpace(lines[i-1]) != ownUserField {
			t.Errorf("%s: no hidden field with the own user name right in front of it", m[1])
		}
	}
	for _, id := range []string{"pw-old", "tr-pw", "ta-pw", "rs-pw", "bk-pw", "rb-pw"} {
		if !found[id] {
			t.Errorf("%s: no field for the own password with autocomplete=current-password", id)
		}
	}
	if n := strings.Count(html, `class="own-user"`); n != len(found) {
		t.Errorf("%d hidden user name fields for %d password fields", n, len(found))
	}
	// in the dialogs with the own password no other field may look like a user name
	text := regexp.MustCompile(`<input type="text"[^>]*>`)
	for _, d := range regexp.MustCompile(`(?s)<dialog id="(tr|ta|rs|rb|pw)-dialog".*?</dialog>`).FindAllString(html, -1) {
		for _, f := range text.FindAllString(d, -1) {
			if f != ownUserField && !strings.Contains(f, `autocomplete="off"`) {
				t.Errorf("text field without autocomplete=off next to the own password: %s", f)
			}
		}
	}
	js, err := os.ReadFile(testkit.Path(t, "web", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(funcBody(t, string(js), "function applyRights("), "for (const el of document.querySelectorAll('input.own-user')) el.value = u.username;") {
		t.Error("app.js does not fill the hidden user name fields")
	}
}
