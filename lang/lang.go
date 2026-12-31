// Package lang holds the language files and the translation layer: every
// text for people is looked up here by key, with placeholders, plural forms
// and recognition of names in every language. It is the lowest layer
// (lang < model < store < analysis < accounts < importer < maintenance <
// server < main) and knows nothing of the model.
package lang

// Language files: every text for people is in exactly one file per language
// under lang/, embedded in the program, plus files in data/languages/ next to
// the database (LoadDir). Server and UI read the same file; the UI fetches it
// via GET /api/texts. This file is the lowest layer and does not know the
// model (TestLayers); display texts that need the model (TypeLabel,
// SourceLabel, RelFieldKey, TypeDef.Label) are in internal/model/model.go.
//
// Key areas:
//   type.<type>                 type, plural ('Applications')
//   type.<type>.count.one|other type in counts ('1 application', '2 applications')
//   type.<type>.short           short form (row header of the map)
//   attr.<field>                field of an element
//   enum.<field>.<value>        choice value
//   rel.<type>, rel.<type>.inverse  relation type, reverse direction
//   relattr.<field>             attribute of a relation
//   ui.<place>.…                UI texts, place in the key:
//                               tab, button, column, tile, label, option,
//                               heading, hint (tooltip), text (sentences)
//   <key>.short                 short form in narrow places, else the long form
//   _meta.…                     details about the language

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed *.json
var langFS embed.FS

// Default is the language when nothing else is chosen.
const Default = "de"

// texts maps language -> key -> text. A variable with an initialiser, so
// that it is ready before other package variables that need texts
// (such as the sheet names of the import templates in templates.go).
var texts = mustLoadTexts()

// Texts returns all loaded language files (language → key → text). Read
// only; tests may plug in a language for their duration.
func Texts() map[string]map[string]string { return texts }

func mustLoadTexts() map[string]map[string]string {
	t, err := loadTexts()
	if err != nil {
		panic(err)
	}
	return t
}

// loadTexts reads all embedded language files. An error stops the
// program at start-up and shows up in every test.
func loadTexts() (map[string]map[string]string, error) {
	texts := map[string]map[string]string{}
	files, err := langFS.ReadDir(".")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		lng, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok {
			continue
		}
		b, err := langFS.ReadFile(f.Name())
		if err != nil {
			return nil, err
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("Sprachdatei lang/%s: %w", f.Name(), err)
		}
		texts[lng] = m
	}
	if texts[Default] == nil {
		return nil, fmt.Errorf("Sprachdatei lang/%s.json fehlt", Default)
	}
	return texts, nil
}

// T returns the text for key in language lng, falling back to German,
// then to the key itself. kv are pairs of placeholder and value:
// T(l, "x", "date", "31.12.2026") replaces {date}.
func T(lng, key string, kv ...string) string {
	s, ok := texts[lng][key]
	if !ok {
		if s, ok = texts[Default][key]; !ok {
			s = key
		}
	}
	if len(kv) < 2 {
		return s
	}
	// one pass: inserted values that themselves contain {…} stay
	// unchanged
	vals := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		vals[kv[i]] = kv[i+1]
	}
	return placeholderRE.ReplaceAllStringFunc(s, func(p string) string {
		if v, ok := vals[p[1:len(p)-1]]; ok {
			return v
		}
		return p
	})
}

// TextsOf returns all texts of a language for the UI (missing ones filled
// in from German).
func TextsOf(lng string) map[string]string {
	out := make(map[string]string, len(texts[Default]))
	for k, v := range texts[Default] {
		out[k] = v
	}
	for k, v := range texts[lng] {
		out[k] = v
	}
	return out
}

// metaKeys are the details every language file needs.
var metaKeys = []string{"_meta.name", "_meta.locale", "_meta.date", "_meta.complete"}

var placeholderRE = regexp.MustCompile(`\{[a-z_]+\}`)

// placeholders returns the placeholders of a text, sorted and without duplicates.
func placeholders(s string) string {
	l := placeholderRE.FindAllString(s, -1)
	sort.Strings(l)
	out := l[:0]
	for i, p := range l {
		if i == 0 || p != l[i-1] {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

// checkLangFile checks a language file against the German one: _meta complete
// and valid, only keys of the German file, same placeholders, no empty text;
// with _meta.complete "true" all keys. It returns the problems as messages;
// empty means all right.
func checkLangFile(m, de map[string]string) []Msg {
	var out []Msg
	for _, k := range metaKeys {
		if strings.TrimSpace(m[k]) == "" {
			out = append(out, NewMsg("cli.lang.meta_missing", "key", k))
		}
	}
	if c := m["_meta.complete"]; c != "" && c != "true" && c != "false" {
		out = append(out, NewMsg("cli.lang.complete_value", "value", c))
	}
	if f := m["_meta.date"]; f != "" {
		if d := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC).Format(f); !strings.Contains(d, "31") || !strings.Contains(d, "12") || !strings.Contains(d, "2026") {
			out = append(out, NewMsg("cli.lang.date_pattern", "value", f))
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := m[k]
		if strings.TrimSpace(v) == "" {
			out = append(out, NewMsg("cli.lang.empty", "key", k))
		}
		if strings.HasPrefix(k, "_meta.") {
			continue
		}
		dv, ok := de[k]
		if !ok {
			out = append(out, NewMsg("cli.lang.unknown_key", "key", k))
			continue
		}
		if placeholders(v) != placeholders(dv) {
			out = append(out, NewMsg("cli.lang.placeholders", "key", k, "have", placeholders(v), "want", placeholders(dv)))
		}
	}
	if m["_meta.complete"] == "true" {
		for k := range de {
			if _, ok := m[k]; !ok {
				out = append(out, NewMsg("cli.lang.missing", "key", k))
				break
			}
		}
	}
	return out
}

// langCodeRE matches allowed names of additional language files (such as
// 'fr', 'pt-br', 'pseudo').
var langCodeRE = regexp.MustCompile(`^[a-z]{2,8}(-[a-z0-9]{2,8})?$`)

// LoadDir reads additional language files from dir (data/languages/ next to
// the database) and checks each with checkLangFile. A faulty file is not
// loaded; German comes only from the program. A file with the name of an
// embedded language replaces it (to check a translation without rebuilding).
// It returns lines for the terminal. Call it only at start-up, before the
// server accepts requests.
func LoadDir(dir string) []string {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil // no folder: nothing to load
	}
	var out []string
	for _, f := range files {
		code, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || f.IsDir() {
			continue
		}
		file := filepath.Join(dir, f.Name())
		if !langCodeRE.MatchString(code) || code == Default {
			out = append(out, Tr(Default, "cli.lang.name_invalid", "file", file))
			continue
		}
		b, err := os.ReadFile(file)
		m := map[string]string{}
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		if err != nil {
			out = append(out, Tr(Default, "cli.lang.unreadable", "file", file, "error", err))
			continue
		}
		if probs := checkLangFile(m, texts[Default]); len(probs) > 0 {
			out = append(out, Tr(Default, "cli.lang.rejected", "file", file, "n", len(probs), "problems", JoinArgSep("fmt.join.errors", MsgArgs(probs))))
			continue
		}
		texts[code] = m
		out = append(out, Tr(Default, "cli.lang.loaded", "file", file, "name", m["_meta.name"]))
	}
	return out
}

// AttrLabel returns the display text of an element field.
func AttrLabel(lng, name string) string { return T(lng, "attr."+name) }

// EnumLabel returns the display text of a choice value of field attr.
func EnumLabel(lng, attr, value string) string { return T(lng, "enum."+attr+"."+value) }

// RelLabel returns the display text of a relation type.
func RelLabel(lng, name string) string { return T(lng, "rel."+name) }

// RelAttrLabel returns the display text of a relation attribute.
func RelAttrLabel(lng, name string) string { return T(lng, "relattr."+name) }

// TypeCountLabel returns the type name for a count of n ('1 application').
func TypeCountLabel(lng, id string, n int) string { return T(lng, "type."+id+countSuffix(n)) }

func countSuffix(n int) string {
	if n == 1 {
		return ".count.one"
	}
	return ".count.other"
}

// ---------------------------------------------------------------------------
// Recognition on import: column
// headers, sheet names, relation types and choice values are valid in all
// available languages, plus the key itself and the aliases of old display
// texts (alias.<language key>, several separated by '|', permanent).
// Upper and lower case, spaces at the edges and repeated spaces inside do
// not count. The API /api/v1, by contrast, accepts only keys.
// ---------------------------------------------------------------------------

// Fold returns the comparison form used for recognition.
func Fold(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Spellings returns all spellings of the name key with the language key
// textKey: the key, the display text in every language and the aliases.
func Spellings(key, textKey string) []string {
	out := []string{key}
	for _, m := range texts {
		if s, ok := m[textKey]; ok {
			out = append(out, s)
		}
		if s, ok := m["alias."+textKey]; ok {
			out = append(out, strings.Split(s, "|")...)
		}
	}
	return out
}

// Recognize returns the name from names that v means; textKey maps a name
// to its language key.
func Recognize(names []string, textKey func(string) string, v string) (string, bool) {
	f := Fold(v)
	if f == "" {
		return "", false
	}
	for _, n := range names {
		for _, s := range Spellings(n, textKey(n)) {
			if Fold(s) == f {
				return n, true
			}
		}
	}
	return "", false
}

// valueLabel returns the display text of a value in field attr: for choice
// fields (also effect on relations) the display text of the choice value,
// otherwise the value.
func valueLabel(lng, attr, v string) string {
	if _, ok := texts[Default]["enum."+attr+"."+v]; ok {
		return EnumLabel(lng, attr, v)
	}
	return v
}

// FieldLabel returns the display text of a field on an element, otherwise
// on a relation (effect exists only there).
func FieldLabel(lng, name string) string {
	if _, ok := texts[Default][AttrKey(name)]; ok {
		return AttrLabel(lng, name)
	}
	return RelAttrLabel(lng, name)
}

// AttrKey returns the language key of an element field name on import.
func AttrKey(name string) string { return "attr." + name }

// RelKey returns the language key of a relation type.
func RelKey(name string) string { return "rel." + name }

// RelAttrKey returns the language key of a relation attribute.
func RelAttrKey(name string) string { return "relattr." + name }

// TypeKey returns the language key of an element type.
func TypeKey(id string) string { return "type." + id }

// EnumKeyOf returns a function that maps a choice value of field attr to its language key.
func EnumKeyOf(attr string) func(string) string {
	return func(v string) string { return "enum." + attr + "." + v }
}
