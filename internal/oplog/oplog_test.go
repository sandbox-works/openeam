package oplog_test

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestEvents: fixed English names in snake_case, each once, each with a
// text in every language file.
func TestEvents(t *testing.T) {
	name := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	seen := map[string]bool{}
	for _, e := range oplog.All() {
		if !name.MatchString(e.Name()) || seen[e.Name()] {
			t.Errorf("event name %q", e.Name())
		}
		seen[e.Name()] = true
		for _, lng := range []string{"de", "en"} {
			if _, ok := lang.Texts()[lng][e.Key()]; !ok {
				if _, ok := lang.Texts()[lng][e.Key()+".other"]; !ok {
					t.Errorf("%s: no text %s in %s", e.Name(), e.Key(), lng)
				}
			}
		}
	}
}

// TestFormats: text and JSON, one line per event with event name, level,
// text from the language file and the values as fields.
func TestFormats(t *testing.T) {
	defer oplog.Setup(os.Stderr, "text")
	var b bytes.Buffer
	oplog.Setup(&b, "json")
	oplog.BackupDone.Log("path", "/srv/data/backups/openeam-auto-2026-11-13-0930.db")
	var line map[string]any
	if err := json.Unmarshal(b.Bytes(), &line); err != nil {
		t.Fatalf("%v: %s", err, b.String())
	}
	if line["event"] != "backup_done" || line["level"] != "INFO" || line["path"] != "/srv/data/backups/openeam-auto-2026-11-13-0930.db" ||
		line["msg"] != "Automatische Sicherung erstellt: /srv/data/backups/openeam-auto-2026-11-13-0930.db" || line["time"] == nil {
		t.Errorf("json %v", line)
	}
	b.Reset()
	oplog.Setup(&b, "text")
	oplog.BackupFailed.Log("error", os.ErrPermission)
	if s := b.String(); !strings.Contains(s, `level=ERROR msg="Automatische Sicherung fehlgeschlagen`) || !strings.Contains(s, "event=backup_failed") ||
		!strings.Contains(s, `error="permission denied"`) || strings.Count(s, "\n") != 1 {
		t.Errorf("text %q", s)
	}
	// the error output of the HTTP server: one event per line
	b.Reset()
	oplog.HTTPServer.Writer().Write([]byte("http: TLS handshake error from 192.0.2.7:5555: EOF\nsecond\n"))
	if s := b.String(); strings.Count(s, "event=http_server") != 2 || !strings.Contains(s, "TLS handshake error") {
		t.Errorf("writer %q", s)
	}
}

// TestOnlyThroughEvents: the program writes its operations log only through
// the events of this package, not with the log package or slog directly
// (tools for developers excepted).
func TestOnlyThroughEvents(t *testing.T) {
	for _, f := range testkit.ProgramFiles(t) {
		if strings.HasPrefix(f, "tools/") || f == "internal/oplog/oplog.go" {
			continue
		}
		src, _ := os.ReadFile(testkit.Path(t, f))
		for _, bad := range []string{"log.Print", "log.Fatal", "log.Panic", "slog.Info", "slog.Warn", "slog.Error", "slog.Log", "slog.New"} {
			if strings.Contains(string(src), bad) {
				t.Errorf("%s uses %s; write an event of internal/oplog instead", f, bad)
			}
		}
	}
}

// TestEventTextsOneLine: an event is one line, so no text of an event has a
// line break or another control character, in no language (the text format
// would write a line break as \n into the line).
func TestEventTextsOneLine(t *testing.T) {
	for lng, texts := range lang.Texts() {
		for _, e := range oplog.All() {
			found := false
			for _, key := range []string{e.Key(), e.Key() + ".one", e.Key() + ".other"} {
				text, ok := texts[key]
				found = found || ok
				if i := strings.IndexFunc(text, unicode.IsControl); i >= 0 {
					t.Errorf("%s: %s has the control character %q: %q", lng, key, text[i], text)
				}
			}
			if !found {
				t.Errorf("%s: no text for %s", lng, e.Name())
			}
		}
	}
}

// TestSetupCodeLine: the line with the setup code in both formats: message
// without a control character, the code in it and in its own field.
func TestSetupCodeLine(t *testing.T) {
	defer oplog.Setup(os.Stderr, "text")
	const code = "4821-7730"
	var b bytes.Buffer
	oplog.Setup(&b, "text")
	oplog.SetupCode.Log("code", code)
	if s := b.String(); strings.Contains(s, `\n`) || strings.Count(s, "\n") != 1 || !strings.Contains(s, "ersten Verwalter: "+code+" (gilt nur") ||
		!strings.Contains(s, "event=setup_code") || !strings.Contains(s, "code="+code) {
		t.Errorf("text %q", s)
	}
	b.Reset()
	oplog.Setup(&b, "json")
	oplog.SetupCode.Log("code", code)
	var line map[string]any
	if err := json.Unmarshal(b.Bytes(), &line); err != nil {
		t.Fatalf("%v: %s", err, b.String())
	}
	msg, _ := line["msg"].(string)
	if strings.ContainsFunc(msg, unicode.IsControl) || !strings.Contains(msg, code) || line["code"] != code || line["event"] != "setup_code" {
		t.Errorf("json %v", line)
	}
}

// TestWindowsPaths: the text format shows Windows paths with single
// backslashes, in the message and in the fields, with and without spaces;
// quotes and line breaks stay escaped. The JSON format is ordinary JSON.
func TestWindowsPaths(t *testing.T) {
	defer oplog.Setup(os.Stderr, "text")
	var b bytes.Buffer
	for _, p := range []string{`C:\Users\max\openeam\data\openeam.db`, `C:\Users\Max Muster\new\data\openeam.db`, `\\server\share\openeam.db`, `\\server\my share\openeam.db`} {
		b.Reset()
		oplog.Setup(&b, "text")
		oplog.Start.Log("version", "1.2.3", "schema", 14, "url", "http://127.0.0.1:8080", "data", p)
		s := b.String()
		field := "data=" + p
		if strings.Contains(p, " ") {
			field = `data="` + p + `"`
		}
		if !strings.Contains(s, "(Daten: "+p+", ") || !strings.HasSuffix(s, " "+field+"\n") || strings.Count(s, "\n") != 1 {
			t.Errorf("text %q", s)
		}
		b.Reset()
		oplog.Setup(&b, "json")
		oplog.Start.Log("version", "1.2.3", "schema", 14, "url", "http://127.0.0.1:8080", "data", p)
		var line map[string]any
		if err := json.Unmarshal(b.Bytes(), &line); err != nil {
			t.Fatalf("%v: %s", err, b.String())
		}
		if msg, _ := line["msg"].(string); line["data"] != p || !strings.Contains(msg, p) {
			t.Errorf("json %v", line)
		}
	}
	b.Reset()
	oplog.Setup(&b, "text")
	oplog.HTTPServer.Log("error", "a \"b\"\nc\\\" event=d")
	if s := b.String(); strings.Count(s, "\n") != 1 || !strings.Contains(s, `a \"b\"\nc`) {
		t.Errorf("escapes %q", s)
	}
}
