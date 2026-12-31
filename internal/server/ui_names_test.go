package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// TestUIFunctionNamesUnique: every function declared in web/app.js has its own
// name. JavaScript does not complain about a second declaration with the same
// name; the later one silently replaces the earlier everywhere. That happened
// once: renderLog(L, r) of the audit pages replaced renderLog() of the import
// log, load() called it without arguments and broke after every load with "L
// is undefined". Also checked: load() still renders the import log through a
// function that takes no arguments.
func TestUIFunctionNamesUnique(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	decl := regexp.MustCompile(`(?m)^\s*(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)\s*\(([^)]*)\)`)
	seen := map[string]int{}
	params := map[string]string{}
	for _, m := range decl.FindAllStringSubmatch(js, -1) {
		seen[m[1]]++
		params[m[1]] = strings.TrimSpace(m[2])
	}
	if len(seen) < 100 {
		t.Fatalf("only %d functions found; the pattern does not fit web/app.js any more", len(seen))
	}
	for name, n := range seen {
		if n > 1 {
			t.Errorf("web/app.js declares function %s %d times; the last one replaces the others", name, n)
		}
	}
	// a top-level const, let or class must not reuse a function name either
	other := regexp.MustCompile(`(?m)^(?:const|let|var|class)\s+([A-Za-z_$][\w$]*)`)
	for _, m := range other.FindAllStringSubmatch(js, -1) {
		if seen[m[1]] > 0 {
			t.Errorf("web/app.js: %s is a function and also a top-level %s", m[1], strings.Fields(m[0])[0])
		}
	}
	if !strings.Contains(funcBody(t, js, "async function load("), "renderLog();") || params["renderLog"] != "" {
		t.Errorf("load() renders the import log with renderLog(), which takes no arguments; renderLog(%s)", params["renderLog"])
	}
}
