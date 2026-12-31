package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// Texts for people are only in the language file. The tests
// here check the Go code without tests: no German text literals, and
// every language file key the code names is in
// lang/de.json. Comments do not count.

// germanAllowed lists strings that look German but are not texts for
// people (file → literal → reason).
var germanAllowed = map[string]map[string]string{
	"internal/server/apiv1.go": {"schlüssel": "Name eines Parameters, der nach einem Zugangsschlüssel aussieht",
		`Bearer realm="OpenEAM"`: "Kopf WWW-Authenticate mit dem Programmnamen"},
	"internal/accounts/auth.go":     {"qwertzuiopü": "Liste naheliegender Passwörter", "äöüß._-@": "erlaubte Zeichen im Benutzernamen"},
	"internal/server/tenanthttp.go": {"X-OpenEAM-Tenant": "Name eines HTTP-Kopfs mit dem Programmnamen (Mandantenbetrieb)"},
	"internal/accounts/tokens.go":   {"#zugangsschlüssel": "gespeicherter Name für Fehlversuche mit Schlüsseln"},
	"lang/lang.go": {"Sprachdatei lang/%s: %w": "Fehler beim Laden der eingebetteten Sprachdatei selbst; Texte gibt es da noch nicht",
		"Sprachdatei lang/%s.json fehlt": "ebenso"},
}

// germanStop lists common German words that do not occur in English
// identifiers.
var germanStop = regexp.MustCompile(`\b(der|die|das|und|oder|nicht|ist|ein|eine|einen|für|mit|bitte|gibt|kein|keine|wird|werden|nur|auf|bei|von|zum|zur|im|den|dem|des|sich|es)\b`)

// germanWords holds capitalised words (5 letters or more) of the German
// language file, such as "Dienstkonto" or "Hinweis".
func germanWords() map[string]bool {
	out := map[string]bool{}
	word := regexp.MustCompile(`\p{Lu}\p{Ll}{4,}`)
	for k, v := range lang.Texts()[lang.Default] {
		if strings.HasPrefix(k, "_meta.") {
			continue
		}
		for _, w := range word.FindAllString(v, -1) {
			out[w] = true
		}
	}
	// also English or product names: words that code, API and
	// file formats need (header rows, Excel style "Standard", sample
	// "Windows Server 2022")
	for _, w := range []string{"Server", "Standard", "Windows", "Bearer", "Content", "Retry", "After", "Authorization", "Forwarded", "Proto", "Strict",
		"Security", "Transport", "Options", "Policy", "Control", "Cache", "Accept", "Language", "Origin", "Frame",
		"Disposition", "Length", "Range", "Location", "Excel", "Dienst", "Problem",
		"Types"} { // "Types": API field exceptTypes in the German OpenAPI text, OOXML [Content_Types].xml
		delete(out, w)
	}
	return out
}

// germanIn returns the reason why s looks like a German text, otherwise "".
func germanIn(s string, words map[string]bool) string {
	if strings.ContainsAny(s, "äöüÄÖÜß„“") {
		return "Umlaut oder deutsches Anführungszeichen"
	}
	if m := germanStop.FindString(s); m != "" {
		return "Wort „" + m + "“"
	}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if words[f] {
			return "Wort „" + f + "“ aus der Sprachdatei"
		}
	}
	return ""
}

type goLit struct {
	file, s string
	pos     token.Position
}

// goLiterals returns all strings in the Go code without tests, without import
// paths and field tags (json:"…").
func goLiterals(t *testing.T) []goLit {
	t.Helper()
	var out []goLit
	for _, f := range testkit.ProgramFiles(t) {
		fs := token.NewFileSet()
		af, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		tags := map[*ast.BasicLit]bool{}
		ast.Inspect(af, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.Field:
				if x.Tag != nil {
					tags[x.Tag] = true
				}
			case *ast.BasicLit:
				if x.Kind == token.STRING && !tags[x] {
					if s, err := strconv.Unquote(x.Value); err == nil {
						out = append(out, goLit{f, s, fs.Position(x.Pos())})
					}
				}
			}
			return true
		})
	}
	return out
}

// TestNoGermanTextsInCode checks that there is no German text as a string in
// the Go code outside the language file. Recognised by umlauts, German
// quotation marks, common words and words of the German
// language file; exceptions in germanAllowed with a reason.
func TestNoGermanTextsInCode(t *testing.T) {
	words := germanWords()
	used := map[string]bool{}
	for _, l := range goLiterals(t) {
		if _, ok := germanAllowed[l.file][l.s]; ok {
			used[l.file+"\x00"+l.s] = true
			continue
		}
		if why := germanIn(l.s, words); why != "" {
			t.Errorf("%s: German text %q (%s), add it to lang/de.json and use it via lang.NewMsg/lang.Tr/lang.T", l.pos, l.s, why)
		}
	}
	for f, m := range germanAllowed {
		for s := range m {
			if !used[f+"\x00"+s] {
				t.Errorf("exception %s %q is no longer needed", f, s)
			}
		}
	}
	// Counter-check
	for _, s := range []string{"Fehler: %v", " (Dienstkonto)", "Die Datei fehlt."} {
		if germanIn(s, words) == "" {
			t.Errorf("counter-check: %q not recognised", s)
		}
	}
	for _, s := range []string{"application/json", "Bearer", "err.api.too_large", "SELECT key FROM elements WHERE type = ?"} {
		if why := germanIn(s, words); why != "" {
			t.Errorf("counter-check: %q wrongly recognised (%s)", s, why)
		}
	}
}

// TestKeysInCodeExist checks that every string in the Go code that looks like
// a language file key (known prefix such as err., audit.) is in
// lang/de.json; if it ends with a dot (the key is put
// together), at least one key starts with this prefix.
func TestKeysInCodeExist(t *testing.T) {
	de := lang.Texts()[lang.Default]
	prefixes := map[string]bool{}
	for k := range de {
		prefixes[k[:strings.IndexByte(k+".", '.')]] = true
	}
	keyLike := regexp.MustCompile(`^[a-z_]+\.[a-z0-9_.]*$`)
	checked := 0
	for _, l := range goLiterals(t) {
		if !keyLike.MatchString(l.s) || !prefixes[l.s[:strings.IndexByte(l.s, '.')]] {
			continue
		}
		checked++
		if strings.HasSuffix(l.s, ".") {
			found := false
			for k := range de {
				if strings.HasPrefix(k, l.s) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: no key starts with %q", l.pos, l.s)
			}
			continue
		}
		if _, ok := de[l.s]; !ok {
			if _, ok := de[l.s+".one"]; !ok {
				t.Errorf("%s: key %q missing in lang/de.json", l.pos, l.s)
			}
		}
	}
	if checked < 300 {
		t.Errorf("only %d keys found in the code", checked)
	}
}
