package importer

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// Excel limits per language: sheet names at most 31 characters, without [ ] :
// * ? / \ and unique regardless of upper/lower case ("Hinweise" and "Listen"
// are sheets too); title of the data validation (the column header) at most 32
// characters, prompt text at most 255. Checked are the texts of every language
// file that become sheet names and column headers, and the finished templates.

func checkSheetNames(t *testing.T, where string, names []string) {
	t.Helper()
	seen := map[string]string{}
	for _, n := range names {
		switch {
		case n == "":
			t.Errorf("%s: empty sheet name", where)
		case utf8.RuneCountInString(n) > 31:
			t.Errorf("%s: sheet name %q has %d characters, Excel allows 31", where, n, utf8.RuneCountInString(n))
		case strings.ContainsAny(n, `[]:*?/\`):
			t.Errorf("%s: sheet name %q contains a character that Excel does not allow", where, n)
		}
		if o, ok := seen[strings.ToLower(n)]; ok {
			t.Errorf("%s: sheet name %q equals %q", where, n, o)
		}
		seen[strings.ToLower(n)] = n
	}
}

func TestExcelLimitsPerLanguage(t *testing.T) {
	if len(lang.Texts()) == 0 {
		t.Fatal("no language file")
	}
	for lng, m := range lang.Texts() {
		get := func(key string) string {
			if s, ok := m[key]; ok {
				return s
			}
			return lang.Texts()[lang.Default][key] // missing texts come in German
		}
		// sheets of a template: one per type, relations, notes, lists
		names := []string{get("import.target." + model.TargetRelations), get("tmpl.sheet.notes"), get("tmpl.sheet.lists")}
		for _, ty := range model.Types {
			names = append(names, get(lang.TypeKey(ty.ID)))
		}
		checkSheetNames(t, "lang/"+lng+".json", names)
		// column headers become titles of the data validation
		var heads []string
		for _, ty := range model.Types {
			for _, a := range ty.Attrs {
				heads = append(heads, get(lang.AttrKey(a.Name)))
			}
		}
		for _, a := range model.RelAttrs {
			heads = append(heads, get(lang.RelAttrKey(a.Name)))
		}
		heads = append(heads, get("import.column."+model.RelFieldType))
		for _, h := range heads {
			if n := utf8.RuneCountInString(h); n > 32 {
				t.Errorf("lang/%s.json: column header %q has %d characters, title of the data validation at most 32", lng, h, n)
			}
		}
	}
	// the finished templates of every language
	for _, lng := range tmplLangs {
		for _, tm := range Templates {
			sheets, err := tm.sheets(lng)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, sh := range sheets {
				names = append(names, sh.Name)
				for _, v := range sh.Valid {
					if n := utf8.RuneCountInString(v.Title); n > 32 {
						t.Errorf("%s, sheet %s: title %q has %d characters, at most 32", tm.FileName(lng), sh.Name, v.Title, n)
					}
					if n := utf8.RuneCountInString(v.Prompt); n > 255 {
						t.Errorf("%s, sheet %s: prompt has %d characters, at most 255: %q", tm.FileName(lng), sh.Name, n, v.Prompt)
					}
					if v.Title == "" || v.Prompt == "" {
						t.Errorf("%s, sheet %s: data validation without title or prompt", tm.FileName(lng), sh.Name)
					}
				}
			}
			checkSheetNames(t, tm.FileName(lng), names)
		}
	}
}

// TestColumnWidthFromText: width from the length of the column header, at least
// 22 (key, name, note: own base width), at most 60; the two
// longest German headers fit completely.
func TestColumnWidthFromText(t *testing.T) {
	for _, c := range []struct {
		h    string
		base float64
		want float64
	}{
		{"Umgebung", 22, 22},
		{"Betriebssystem und Version", 22, 29},
		{strings.Repeat("x", 80), 22, 60},
		{"Kennung", 12, 12},
		{"Hinweis", 40, 40},
	} {
		if got := colWidth(c.h, c.base); got != c.want {
			t.Errorf("colWidth(%q, %v) = %v, expected %v", c.h, c.base, got, c.want)
		}
	}
	for _, lng := range tmplLangs {
		for _, tm := range Templates {
			sheets, err := tm.sheets(lng)
			if err != nil {
				t.Fatal(err)
			}
			for _, sh := range sheets[:len(tm.Sheets)] {
				for c, h := range sh.Rows[0] {
					if w := sh.Widths[c]; w < float64(utf8.RuneCountInString(h)) || w < 12 || w > 60 {
						t.Errorf("%s, sheet %s, column %q: width %v", tm.FileName(lng), sh.Name, h, w)
					}
				}
			}
		}
	}
}
