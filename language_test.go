package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// Model names are only in model.go and in the language file. Code compares
// with constants (Go) or with the keys K.… (UI); display texts go through
// T()/t().

// modelNames lists what must not occur as text in the code:
// the German display texts of the model names (type, field, enum value,
// relation type, relation attribute) from the language file, the former German
// type IDs and keys with an underscore (such as lifecycle_status) that should
// only occur as a constant. One-word keys (name, status) are ordinary words
// too and are not checked.
func modelNames() map[string]string {
	m := map[string]string{}
	add := func(s, kind string) {
		if _, ok := m[s]; !ok && s != "" {
			m[s] = kind
		}
	}
	key := func(s, kind string) {
		if strings.Contains(s, "_") {
			add(s, kind+" (Schlüssel)")
		}
	}
	for _, t := range model.Types {
		key(t.ID, "Typ")
		add(model.TypeLabel(lang.Default, t.ID), "Typ (Anzeige)")
		for _, a := range t.Attrs {
			key(a.Name, "Feld")
			add(lang.AttrLabel(lang.Default, a.Name), "Feld (Anzeige)")
			for _, v := range a.Enum {
				key(v, "Auswahlwert")
				add(lang.EnumLabel(lang.Default, a.Name, v), "Auswahlwert (Anzeige)")
			}
		}
	}
	for _, r := range model.RelTypes {
		key(r.Name, "Beziehungstyp")
		add(lang.RelLabel(lang.Default, r.Name), "Beziehungstyp (Anzeige)")
	}
	for _, a := range model.RelAttrs {
		key(a.Name, "Beziehungsattribut")
		add(lang.RelAttrLabel(lang.Default, a.Name), "Beziehungsattribut (Anzeige)")
		for _, v := range a.Enum {
			key(v, "Auswahlwert")
			add(lang.EnumLabel(lang.Default, a.Name, v), "Auswahlwert (Anzeige)")
		}
	}
	for _, old := range []string{"strategie", "faehigkeit", "anwendung", "it", "fachbereich", "vorhaben", "standort", "daten"} {
		add(old, "frühere Typkennung")
	}
	return m
}

// TestNoModelNamesInCode checks that no model name (modelNames) occurs as a
// string in Go (except internal/model/model.go and tests) or in web/app.js.
// Comments do not count. The fixed texts of web/index.html are checked in
// language_ui_test.go.
func TestNoModelNamesInCode(t *testing.T) {
	names := modelNames()
	for _, f := range testkit.ProgramFiles(t) {
		if f == "internal/model/model.go" {
			continue
		}
		fs := token.NewFileSet()
		af, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			bl, ok := n.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(bl.Value)
			if err != nil {
				return true
			}
			if kind, ok := names[s]; ok {
				t.Errorf("%s: %s %q as text, use a constant from internal/model/model.go", fs.Position(bl.Pos()), kind, s)
			}
			return true
		})
	}
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range jsStrings(string(b)) {
		if kind, ok := names[l.s]; ok {
			t.Errorf("web/app.js:%d: %s %q as text, use K.… or t()", l.line, kind, l.s)
		}
	}
}

type jsLit struct {
	s    string
	line int
}

// jsStrings returns the strings in JavaScript without comments and regular
// expressions; for template literals (`…`) each fixed part between ${…} separately.
// A simple reader, good enough for app.js.
func jsStrings(src string) []jsLit {
	var out []jsLit
	line := 1
	prev := byte('(') // last non-space character: decides whether / starts an expression
	r := []byte(src)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '\n':
			line++
			continue
		case c == ' ' || c == '\t' || c == '\r':
			continue
		case c == '/' && i+1 < len(r) && r[i+1] == '/':
			for i < len(r) && r[i] != '\n' {
				i++
			}
			i--
			continue
		case c == '/' && i+1 < len(r) && r[i+1] == '*':
			for i += 2; i+1 < len(r) && !(r[i] == '*' && r[i+1] == '/'); i++ {
				if r[i] == '\n' {
					line++
				}
			}
			i++
		case c == '/' && strings.IndexByte("(,=:[!&|?{};+", prev) >= 0:
			for i++; i < len(r) && r[i] != '/' && r[i] != '\n'; i++ {
				if r[i] == '\\' {
					i++
				} else if r[i] == '[' {
					for i++; i < len(r) && r[i] != ']'; i++ {
						if r[i] == '\\' {
							i++
						}
					}
				}
			}
		case c == '\'' || c == '"' || c == '`':
			start := line
			var sb strings.Builder
			flush := func() {
				out = append(out, jsLit{sb.String(), start})
				sb.Reset()
			}
			for i++; i < len(r) && r[i] != c; i++ {
				switch {
				case r[i] == '\\' && i+1 < len(r):
					i++
					sb.WriteByte(r[i])
				case c == '`' && r[i] == '$' && i+1 < len(r) && r[i+1] == '{':
					flush()
					// skip the expression; strings inside it count
					depth := 0
					j := i + 1
					for ; j < len(r); j++ {
						if r[j] == '{' {
							depth++
						} else if r[j] == '}' {
							depth--
							if depth == 0 {
								break
							}
						} else if r[j] == '\n' {
							line++
						}
					}
					for _, l := range jsStrings(string(r[i+2 : j])) {
						out = append(out, jsLit{l.s, start + l.line - 1})
					}
					i = j
					start = line
				default:
					if r[i] == '\n' {
						line++
					}
					sb.WriteByte(r[i])
				}
			}
			flush()
		}
		prev = c
	}
	return out
}

func TestJSStrings(t *testing.T) {
	src := "a = 'x'; // 'kommentar'\n/* 'block' */ b = /'re'/i.test(\"y\") + `v${f('z')}w`;"
	var got []string
	for _, l := range jsStrings(src) {
		got = append(got, l.s)
	}
	if strings.Join(got, "|") != "x|y|v|z|w" {
		t.Errorf("found %q", got)
	}
}

// TestLanguageFileComplete checks that every language file has a display
// text for every model key, no
// display text is empty, and names stay unambiguous when recognised: within
// a type no column header (key, display text of any language,
// alias) means two fields, no enum value two values, no sheet name two types
// and no relation type two types. The UI keys
// (modelKeys) are valid names.
func TestLanguageFileComplete(t *testing.T) {
	for lng, m := range lang.Texts() {
		if m["_meta.complete"] != "true" {
			continue // incomplete language: falls back to German (TestLanguageFiles)
		}
		need := func(key string) {
			t.Helper()
			if v, ok := m[key]; !ok {
				t.Errorf("lang/%s.json: %q missing", lng, key)
			} else if strings.TrimSpace(v) == "" {
				t.Errorf("lang/%s.json: %q is empty", lng, key)
			}
		}
		for _, ty := range model.Types {
			need(lang.TypeKey(ty.ID))
			need(lang.TypeKey(ty.ID) + ".count.one")
			need(lang.TypeKey(ty.ID) + ".count.other")
			for _, a := range ty.Attrs {
				need(lang.AttrKey(a.Name))
				for _, v := range a.Enum {
					need(lang.EnumKeyOf(a.Name)(v))
				}
			}
		}
		for _, r := range model.RelTypes {
			need(lang.RelKey(r.Name))
			need(lang.RelKey(r.Name) + ".inverse")
		}
		for _, a := range model.RelAttrs {
			need(lang.RelAttrKey(a.Name))
			for _, v := range a.Enum {
				need(lang.EnumKeyOf(a.Name)(v))
			}
		}
		for _, f := range model.RelFields {
			need("import.column." + f)
		}
		for _, k := range []string{"import.column." + importer.ColKey, "import.target." + model.TargetRelations, "import.target." + model.TargetUpdate,
			"source." + model.ManualSource, "_meta.locale", "_meta.name"} {
			need(k)
		}
		for _, w := range []string{model.WriteNew, model.WriteChanged, model.WriteUnchanged, model.WriteError} {
			need("write." + w)
		}
		for _, sv := range []string{model.SevHigh, model.SevMedium, model.SevLow} {
			need("severity." + sv)
		}
	}

	// Unambiguous when recognised
	unique := func(where string, names []string, textKey func(string) string) {
		t.Helper()
		seen := map[string]string{}
		for _, n := range names {
			for _, sp := range lang.Spellings(n, textKey(n)) {
				f := lang.Fold(sp)
				if o, ok := seen[f]; ok && o != n {
					t.Errorf("%s: %q means %s and %s", where, sp, o, n)
				}
				seen[f] = n
			}
		}
	}
	for _, tg := range model.ImportTargets(lang.Default) {
		tk := lang.AttrKey
		if tg.ID == model.TargetRelations {
			tk = model.RelFieldKey
		}
		unique("Spalten von "+tg.ID, append([]string{importer.ColKey}, tg.Attrs...), func(n string) string {
			if n == importer.ColKey {
				return "import.column." + importer.ColKey
			}
			return tk(n)
		})
	}
	for _, ty := range model.Types {
		for _, a := range ty.Attrs {
			unique("Werte von "+a.Name, a.Enum, lang.EnumKeyOf(a.Name))
		}
	}
	for _, a := range model.RelAttrs {
		unique("Werte von "+a.Name, a.Enum, lang.EnumKeyOf(a.Name))
	}
	unique("Blattnamen", model.TypeIDs(), lang.TypeKey)
	unique("Beziehungstypen", model.RelTypeNames(), lang.RelKey)

	// UI keys: every value is a model key
	// or another known key
	known := map[string]bool{model.SevHigh: true, model.SevMedium: true, model.SevLow: true,
		model.WriteNew: true, model.WriteChanged: true, model.WriteUnchanged: true, model.WriteError: true, model.ModeCurrent: true, model.ModeTarget: true, model.ModeCompare: true, model.ManualSource: true,
		model.ImpactToTarget: true, model.ImpactToSource: true, model.ImpactBoth: true}
	for _, k := range []string{model.GapSupport, model.GapCapability, model.GapApplication, model.GapNoRelation, model.GapConflict, model.GapNoOwner, model.GapValidity, model.GapNoBusinessUnit, model.GapRing,
		model.GapInitiativeOverdue, model.GapInitiativeWithoutGoal, model.GapInitiativeWithoutEffect, model.GapDependencyConflict, model.GapDriverWithoutGoal, model.GapGoalWithoutStakeholder,
		model.GapEliminateWithoutInitiative, model.GapMigrateWithoutSuccessor, model.GapDecisionAgainstGrid, model.GapAssessmentAgainstFacts, model.GapApplicationUnassessed} {
		known[k] = true
	}
	for _, ty := range model.Types {
		known[ty.ID] = true
		for _, a := range ty.Attrs {
			known[a.Name] = true
			for _, v := range a.Enum {
				known[v] = true
			}
		}
	}
	for _, r := range model.RelTypes {
		known[r.Name] = true
	}
	for _, a := range model.RelAttrs {
		known[a.Name] = true
		for _, v := range a.Enum {
			known[v] = true
		}
	}
	for group, m := range model.Keys() {
		for k, v := range m {
			if !known[v] {
				t.Errorf("modelKeys %s.%s = %q is not a model key", group, k, v)
			}
		}
	}
	// T: fallback and placeholders
	if got := lang.T("xx", "rel."+model.RelRunsOn); got != lang.RelLabel(lang.Default, model.RelRunsOn) {
		t.Errorf("T without language: %q", got)
	}
	if got := lang.T(lang.Default, "gibt.es.nicht"); got != "gibt.es.nicht" {
		t.Errorf("T without key: %q", got)
	}
}
