package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// writeDataModel: go test -run TestDataModelDoc . -args -write-datamodel
var writeDataModel = flag.Bool("write-datamodel", false, "rewrite docs/datenmodell.md and docs/en/data-model.md")

// Files of the data model reference: the hand-written sentences and the two
// generated pages (German and English).
const dataModelTexts = "docs/datenmodell-texte.json"

var dataModelPages = map[string]string{"de": "docs/datenmodell.md", "en": "docs/en/data-model.md"}

// dmText is a sentence in both languages.
type dmText struct {
	De string `json:"de"`
	En string `json:"en"`
}

func (x dmText) in(lng string) string {
	if lng == "en" {
		return x.En
	}
	return x.De
}

// dmNote is a difference from the requirements: kind "missing" (required,
// not implemented today) or "open" (decision pending).
type dmNote struct {
	Kind string `json:"kind"`
	dmText
}

type dmEntry struct {
	dmText
	Required bool              `json:"required,omitempty"`
	ByType   map[string]dmText `json:"by_type,omitempty"`
	Notes    []dmNote          `json:"notes,omitempty"`
}

type dmRel struct {
	dmText
	Attrs []string `json:"attrs"`
	Rules dmText   `json:"rules"`
	Notes []dmNote `json:"notes,omitempty"`
}

type dmDerived struct {
	dmText
	Name  dmText   `json:"name"`
	Notes []dmNote `json:"notes,omitempty"`
}

// dmTexts is docs/datenmodell-texte.json.
type dmTexts struct {
	Comment      string                       `json:"_comment"`
	Labels       map[string]map[string]string `json:"labels"`
	GeneralNotes []dmNote                     `json:"general_notes"`
	Types        map[string]dmEntry           `json:"types"`
	Attrs        map[string]dmEntry           `json:"attrs"`
	Rels         map[string]dmRel             `json:"rels"`
	RelAttrs     map[string]dmEntry           `json:"rel_attrs"`
	RelNotes     []dmNote                     `json:"rel_notes"`
	Derived      map[string]dmDerived         `json:"derived"`
}

// derivedKeys are the derived details in /api/v1 (derived): criticality,
// operating mode and protection need are named like their fields.
var derivedKeys = []string{model.AttrCriticality, model.AttrOperatingMode, model.AttrProtectionNeed,
	model.DerivedLocation, model.DerivedUsedBy, model.DerivedActionNeeded, model.DerivedPortfolioSuggestion}

func loadDataModelTexts(t *testing.T) *dmTexts {
	t.Helper()
	b, err := os.ReadFile(testkit.Path(t, dataModelTexts))
	if err != nil {
		t.Fatal(err)
	}
	var x dmTexts
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&x); err != nil {
		t.Fatalf("%s: %v", dataModelTexts, err)
	}
	return &x
}

// TestDataModelDoc: docs/datenmodell-texte.json has exactly one entry for
// every element type, field, relation type, relation attribute and derived
// detail of the model, every sentence in both languages; docs/datenmodell.md
// and docs/en/data-model.md are what the model and these sentences give.
// The file has no other fields (unknown ones are refused), in particular
// no references to the private planning.
func TestDataModelDoc(t *testing.T) {
	x := loadDataModelTexts(t)
	fields := map[string]map[string]bool{} // field -> types that have it
	for _, td := range model.Types {
		for _, a := range td.Attrs {
			if fields[a.Name] == nil {
				fields[a.Name] = map[string]bool{}
			}
			fields[a.Name][td.ID] = true
		}
	}
	relAttrs := map[string]bool{}
	for _, a := range model.RelAttrs {
		relAttrs[a.Name] = true
	}
	same := func(what string, have []string, want []string) {
		t.Helper()
		sort.Strings(have)
		sort.Strings(want)
		if strings.Join(have, ",") != strings.Join(want, ",") {
			t.Errorf("%s in %s: %v\n model: %v", what, dataModelTexts, have, want)
		}
	}
	same("types", keysOf(x.Types), model.TypeIDs())
	same("fields", keysOf(x.Attrs), keysOf(fields))
	same("relation types", keysOf(x.Rels), model.RelTypeNames())
	same("relation attributes", keysOf(x.RelAttrs), keysOf(relAttrs))
	same("derived details", keysOf(x.Derived), append([]string{}, derivedKeys...))
	same("label languages", keysOf(x.Labels), keysOf(dataModelPages))
	for lng, l := range x.Labels {
		for k := range x.Labels["de"] {
			if l[k] == "" {
				t.Errorf("label %s missing in %s", k, lng)
			}
		}
	}

	both := func(where string, s dmText) {
		t.Helper()
		if strings.TrimSpace(s.De) == "" || strings.TrimSpace(s.En) == "" {
			t.Errorf("%s: sentence missing in one language", where)
		}
	}
	notes := func(where string, ns []dmNote) {
		t.Helper()
		for _, n := range ns {
			both(where+" note", n.dmText)
			if n.Kind != "missing" && n.Kind != "open" {
				t.Errorf("%s: unknown kind of note %q", where, n.Kind)
			}
		}
	}
	for k, e := range x.Types {
		both("type "+k, e.dmText)
		notes("type "+k, e.Notes)
	}
	for k, e := range x.Attrs {
		both("field "+k, e.dmText)
		notes("field "+k, e.Notes)
		for typ, s := range e.ByType {
			both("field "+k+" of "+typ, s)
			if !fields[k][typ] {
				t.Errorf("field %s: type %s has no such field", k, typ)
			}
		}
	}
	for k, e := range x.Rels {
		both("relation "+k, e.dmText)
		both("relation rules "+k, e.Rules)
		notes("relation "+k, e.Notes)
		for _, a := range e.Attrs {
			if !relAttrs[a] {
				t.Errorf("relation %s: unknown attribute %s", k, a)
			}
		}
	}
	for k, e := range x.RelAttrs {
		both("relation attribute "+k, e.dmText)
		notes("relation attribute "+k, e.Notes)
	}
	for k, e := range x.Derived {
		both("derived "+k, e.dmText)
		both("derived name "+k, e.Name)
		notes("derived "+k, e.Notes)
	}
	notes("general", x.GeneralNotes)
	notes("relations", x.RelNotes)

	for lng, path := range dataModelPages {
		want := renderDataModel(x, lng)
		file := testkit.Path(t, path)
		if *writeDataModel {
			if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%v (write with -args -write-datamodel)", err)
		}
		if string(got) != want {
			t.Errorf("%s does not match the model and %s; rewrite with: go test -run TestDataModelDoc . -args -write-datamodel", path, dataModelTexts)
		}
	}
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// cell makes a text fit into one cell of a Markdown table.
func cell(s string) string { return strings.ReplaceAll(s, "|", "\\|") }

// renderDataModel writes the reference page in language lng.
func renderDataModel(x *dmTexts, lng string) string {
	L := x.Labels[lng]
	other := "en"
	if lng == "en" {
		other = "de"
	}
	sub := func(s string, kv ...string) string {
		for i := 0; i+1 < len(kv); i += 2 {
			s = strings.ReplaceAll(s, "{"+kv[i]+"}", kv[i+1])
		}
		return s
	}
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	typeName := func(id string) string { return model.TypeLabel(lng, id) }
	noteLines := func(ns []dmNote) {
		for _, n := range ns {
			head := L["note_open"]
			if n.Kind == "missing" {
				head = L["note_missing"]
			}
			p("- **%s:** %s\n", head, n.in(lng))
		}
		if len(ns) > 0 {
			p("\n")
		}
	}
	kindName := map[string]string{"text": L["kind_text"], "date": L["kind_date"], "int": L["kind_int"], "enum": L["kind_enum"]}

	p("# %s\n\n%s\n\n%s\n\n", L["title"], L["generated"], L["other_language"])

	p("## %s\n\n%s\n\n", L["h_overview"], L["intro_types"])
	p("| %s | %s | %s | %s | %s | %s |\n|---|---|---|---|---|---|\n", L["col_key"], L["col_de"], L["col_en"], L["col_prefix"], L["col_desc"], L["col_type"])
	for _, td := range model.Types {
		p("| `%s` | %s | %s | %s / %s | %s | [→](#%s) |\n", td.ID, model.TypeLabel("de", td.ID), model.TypeLabel("en", td.ID),
			model.KeyPrefix(lng, td.ID), model.KeyPrefix(other, td.ID), cell(x.Types[td.ID].in(lng)), td.ID)
	}
	p("\n### %s\n\n", L["h_general"])
	noteLines(x.GeneralNotes)

	p("## %s\n\n", L["h_types"])
	for _, td := range model.Types {
		e := x.Types[td.ID]
		p("<a id=\"%s\"></a>\n\n### %s (`%s`)\n\n%s %s\n\n", td.ID, typeName(td.ID), td.ID, e.in(lng),
			sub(L["prefix_text"], "de", model.KeyPrefix("de", td.ID), "en", model.KeyPrefix("en", td.ID)))
		p("| %s | %s | %s | %s | %s | %s | %s | %s | %s |\n|---|---|---|---|---|---|---|---|---|\n",
			L["col_key"], L["col_de"], L["col_en"], L["col_desc"], L["col_kind"], L["col_values"], L["col_required"], L["col_import"], L["col_manual"])
		var fieldNotes []dmNote
		for _, a := range td.Attrs {
			f := x.Attrs[a.Name]
			desc := f.dmText
			if s, ok := f.ByType[td.ID]; ok {
				desc = s
			}
			values := L["none"]
			if len(a.Enum) > 0 {
				var vs []string
				for _, v := range a.Enum {
					vs = append(vs, fmt.Sprintf("`%s` %s / %s", v, lang.EnumLabel("de", a.Name, v), lang.EnumLabel("en", a.Name, v)))
				}
				values = strings.Join(vs, "; ")
			}
			req := L["optional"]
			if f.Required {
				req = L["yes"]
			}
			p("| `%s` | %s | %s | %s | %s | %s | %s | %s | %s |\n", a.Name, lang.AttrLabel("de", a.Name), lang.AttrLabel("en", a.Name),
				cell(desc.in(lng)), kindName[a.Kind], cell(values), req, L["yes"], L["yes"])
			fieldNotes = append(fieldNotes, notesFor(f.Notes, a.Name, lang.AttrLabel(lng, a.Name))...)
		}
		p("\n")
		noteLines(append(append([]dmNote{}, e.Notes...), fieldNotes...))
	}

	p("## %s\n\n%s\n\n", L["h_rels"], L["intro_rels"])
	for _, rt := range model.RelTypes {
		e := x.Rels[rt.Name]
		p("### %s (`%s`)\n\n%s\n\n", lang.RelLabel(lng, rt.Name), rt.Name, e.in(lng))
		p("| %s | %s |\n|---|---|\n", L["col_property"], L["col_value"])
		p("| %s | `%s` |\n", L["col_key"], rt.Name)
		p("| %s | %s / %s |\n", L["row_display"], lang.RelLabel("de", rt.Name), lang.RelLabel("en", rt.Name))
		p("| %s | %s / %s |\n", L["row_inverse"], lang.T("de", "rel."+rt.Name+".inverse"), lang.T("en", "rel."+rt.Name+".inverse"))
		var ends []string
		for _, s := range rt.Sig {
			switch {
			case s == "same":
				ends = append(ends, L["same_type"])
			default:
				from, to, _ := strings.Cut(s, ">")
				name := func(id string) string {
					if id == "*" {
						return L["any_type"]
					}
					return typeName(id)
				}
				ends = append(ends, name(from)+" → "+name(to))
			}
		}
		switch len(rt.Except) {
		case 0:
		case 1:
			ends = append(ends, sub(L["except"], "type", typeName(rt.Except[0])))
		default:
			var names []string
			for _, x := range rt.Except {
				names = append(names, typeName(x))
			}
			ends = append(ends, sub(L["except_many"], "types", strings.Join(names, ", ")))
		}
		p("| %s | %s |\n", L["row_ends"], cell(strings.Join(ends, "; ")))
		p("| %s | %s |\n", L["row_direction"], L["directed"])
		var as []string
		for _, a := range e.Attrs {
			as = append(as, fmt.Sprintf("%s (`%s`)", lang.RelAttrLabel(lng, a), a))
		}
		p("| %s | %s |\n", L["row_attrs"], strings.Join(as, ", "))
		p("| %s | %s |\n\n", L["row_rules"], cell(e.Rules.in(lng)))
		noteLines(e.Notes)
	}

	p("## %s\n\n", L["h_rel_attrs"])
	p("| %s | %s | %s | %s | %s | %s |\n|---|---|---|---|---|---|\n", L["col_key"], L["col_de"], L["col_en"], L["col_desc"], L["col_kind"], L["col_values"])
	var raNotes []dmNote
	for _, a := range model.RelAttrs {
		e := x.RelAttrs[a.Name]
		values := L["none"]
		if len(a.Enum) > 0 {
			var vs []string
			for _, v := range a.Enum {
				vs = append(vs, fmt.Sprintf("`%s` %s / %s", v, lang.EnumLabel("de", a.Name, v), lang.EnumLabel("en", a.Name, v)))
			}
			values = strings.Join(vs, "; ")
		}
		p("| `%s` | %s | %s | %s | %s | %s |\n", a.Name, lang.RelAttrLabel("de", a.Name), lang.RelAttrLabel("en", a.Name), cell(e.in(lng)), kindName[a.Kind], cell(values))
		raNotes = append(raNotes, notesFor(e.Notes, a.Name, lang.RelAttrLabel(lng, a.Name))...)
	}
	p("\n")
	noteLines(append(raNotes, x.RelNotes...))

	p("## %s\n\n%s\n\n", L["h_derived"], L["intro_derived"])
	p("| %s | %s | %s |\n|---|---|---|\n", L["col_detail"], L["col_api"], L["col_rule"])
	var dNotes []dmNote
	for _, k := range derivedKeys {
		e := x.Derived[k]
		p("| %s | `%s` | %s |\n", e.Name.in(lng), k, cell(e.in(lng)))
		dNotes = append(dNotes, notesFor(e.Notes, k, e.Name.in(lng))...)
	}
	p("\n")
	noteLines(dNotes)
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// notesFor puts the name of the field before the sentence of each note.
func notesFor(ns []dmNote, key, label string) []dmNote {
	out := make([]dmNote, 0, len(ns))
	for _, n := range ns {
		n.De = fmt.Sprintf("%s (`%s`): %s", label, key, n.De)
		n.En = fmt.Sprintf("%s (`%s`): %s", label, key, n.En)
		out = append(out, n)
	}
	return out
}
