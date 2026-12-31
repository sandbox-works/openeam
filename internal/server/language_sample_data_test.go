package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// English Nordwind version: nordwind-beispieldaten.en.xlsx and
// nordwind-fachbereiche.en.xlsx and nordwind-stakeholder.en.xlsx from
// tools/sample_data.py have the same structure and the same numbers as the
// German files, with English names and keys. The import recognises files of
// every language, also in the UI of the other language.

// enKey returns the key of the English version (PREFIX in tools/sample_data.py).
func enKey(k string) string {
	for _, p := range [][2]string{{"FB-", "BU-"}, {"S-", "G-"}, {"F-", "C-"}, {"V-", "IN-"}} {
		if strings.HasPrefix(k, p[0]) {
			return p[1] + k[len(p[0]):]
		}
	}
	return k
}

// importAllSheets imports all recognised sheets of a file, elements before
// relations (target from the sheet name as in ‘All sheets at once’).
func importAllSheets(t *testing.T, r store.Repository, file string) {
	t.Helper()
	sh := testkit.LoadSheets(t, file)
	var rels []importer.Sheet
	n := 0
	for _, s := range sh {
		switch tg := importer.GuessTarget(s.Name); tg {
		case "":
		case model.TargetRelations:
			rels = append(rels, s)
		default:
			n++
			if res := testkit.ImportSheet(t, r, s, tg, "excel", 50); res.Errors > 0 {
				t.Fatalf("%s/%s: errors %+v", file, s.Name, res.Details)
			}
		}
	}
	for _, s := range rels {
		if res := testkit.ImportSheet(t, r, s, model.TargetRelations, "excel", 50); res.Errors > 0 {
			t.Fatalf("%s/%s: errors %+v", file, s.Name, res.Details)
		}
	}
	if n == 0 || len(rels) != 1 {
		t.Fatalf("%s: %d element sheets, %d relation sheets recognised", file, n, len(rels))
	}
}

// nordwindDump returns elements (type and choice values, numbers, dates), relations,
// gaps per kind, derived values and the target state, keys in the
// English form; free texts are left out.
func nordwindDump(t *testing.T, r store.Repository, toEN bool) []string {
	t.Helper()
	key := func(k string) string {
		if toEN {
			return enKey(k)
		}
		return k
	}
	var out []string
	testkit.View(t, r, func(tx store.Tx) error {
		prio, _ := tx.Sources()
		els, _ := tx.Elements()
		rels, _ := tx.Relations()
		for _, e := range els {
			td := model.TypeByID(e.Type)
			var vals []string
			for _, a := range td.Attrs {
				if a.Kind != "enum" && a.Kind != "int" && a.Kind != "date" {
					continue
				}
				if v := model.ResolvedV(prio, e.Attrs, a.Name); v != "" {
					vals = append(vals, a.Name+"="+v)
				}
			}
			out = append(out, "E "+key(e.Key)+" "+e.Type+" "+strings.Join(vals, ","))
		}
		for _, rl := range rels {
			var attrs []string
			if v := rl.Attrs[model.RelAttrEffect]; len(v) > 0 {
				attrs = append(attrs, "effect="+v[0].V)
			}
			if v := rl.Attrs[model.RelAttrDataObjects]; len(v) > 0 {
				attrs = append(attrs, "data="+v[0].V)
			}
			out = append(out, "R "+rl.Type+" "+key(rl.From)+" "+key(rl.To)+" "+strings.Join(attrs, ","))
		}
		for _, today := range []string{"2026-11-07", "2027-02-01"} {
			rep, err := analysis.Gaps(tx, "en", today, 12)
			if err != nil {
				return err
			}
			for _, k := range rep.Kinds {
				for _, g := range k.Items {
					out = append(out, "G "+today+" "+k.ID+" "+key(g.Key)+" "+g.Severity)
				}
			}
		}
		for k, d := range analysis.DeriveAttrs("en", prio, els, rels) {
			s := "D " + key(k) + " " + key(d.Location)
			if d.OpMode != nil {
				s += " op=" + d.OpMode.Value
			}
			if d.Protection != nil {
				s += " prot=" + d.Protection.Value + "/" + key(d.Protection.From)
			}
			out = append(out, s)
		}
		pic, err := analysis.BuildPicture(tx, prio, "en", model.ModeTarget, "2027-12-31", "2026-11-07")
		if err != nil {
			return err
		}
		for k, pe := range pic.Elements {
			if pe.In {
				out = append(out, "P "+key(k))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func TestEnglishSampleDataMatch(t *testing.T) {
	de := testkit.FullImport(t)
	testkit.FBImport(t, de)
	testkit.SHImport(t, de)
	en := testkit.NewRepo(t)
	importAllSheets(t, en, "nordwind-beispieldaten.en.xlsx")
	els, rels, _ := testkit.Counts(t, en)
	if els != 41 || rels != 69 {
		t.Errorf("English main file: %d elements, %d relations, want 41 and 69", els, rels)
	}
	importAllSheets(t, en, "nordwind-fachbereiche.en.xlsx")
	if els, rels, _ := testkit.Counts(t, en); els != 47 || rels != 81 {
		t.Errorf("with business units: %d elements, %d relations, want 47 and 81", els, rels)
	}
	importAllSheets(t, en, "nordwind-stakeholder.en.xlsx")
	if els, rels, _ := testkit.Counts(t, en); els != 53 || rels != 88 {
		t.Errorf("with stakeholders: %d elements, %d relations, want 53 and 88", els, rels)
	}
	a, b := nordwindDump(t, de, true), nordwindDump(t, en, false)
	if !slices.Equal(a, b) {
		for _, s := range a {
			if !slices.Contains(b, s) {
				t.Errorf("German only: %s", s)
			}
		}
		for _, s := range b {
			if !slices.Contains(a, s) {
				t.Errorf("English only: %s", s)
			}
		}
	}
	if len(a) < 150 {
		t.Errorf("only %d values compared", len(a))
	}
	// names are English
	e, _ := element(t, en, "C-001")
	if v := e.Attrs[model.AttrName]; len(v) != 1 || v[0].V != "Sales" {
		t.Errorf("C-001: name %+v", v)
	}
	// monitoring: the same conflicts as with the German version
	for _, c := range []struct {
		r    store.Repository
		file string
	}{{de, "quelle-monitoring.csv"}, {en, "quelle-monitoring.en.csv"}} {
		sh := testkit.LoadSheets(t, c.file)[0]
		res := testkit.ImportSheet(t, c.r, sh, model.TargetUpdate, "Monitoring", 80)
		if res.Errors != 0 || res.Changed != 2 || res.Unchanged != 7 || len(res.Conflicts) != 2 {
			t.Errorf("%s: %d changed, %d unchanged, %d conflicts, %d errors, want 2, 7, 2, 0", c.file, res.Changed, res.Unchanged, len(res.Conflicts), res.Errors)
		}
	}
}

// TestImportAcrossLanguages: the German file can be imported in the English
// UI and the English one in the German UI: sheets are recognised by
// name, columns mapped without manual work, no errors.
func TestImportAcrossLanguages(t *testing.T) {
	for _, c := range []struct{ file, uiLang string }{
		{"nordwind-beispieldaten.xlsx", "en"},
		{"nordwind-beispieldaten.en.xlsx", "de"},
	} {
		t.Run(c.file, func(t *testing.T) {
			r := testkit.NewRepo(t)
			sv := &Server{repo: r}
			inner := sv.Routes()
			h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req.Header.Set("Accept-Language", c.uiLang)
				inner.ServeHTTP(w, req)
			})
			adm := asUser(t, h, r, "max", model.RoleAdmin)
			body, ct := multipartBody(t, nil, c.file, testFile(t, c.file))
			rec := call(adm, "POST", "/api/import/upload", body, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
			var up struct {
				ID     string `json:"uploadId"`
				Sheets []struct {
					Name   string `json:"name"`
					Target string `json:"target"`
				} `json:"sheets"`
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &up) != nil {
				t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
			}
			var items []string
			for _, s := range up.Sheets {
				if s.Target != "" {
					items = append(items, fmt.Sprintf(`{"sheet":%q,"target":%q}`, s.Name, s.Target))
				}
			}
			if len(items) != 9 {
				t.Fatalf("%d sheets recognised, want 9: %+v", len(items), up.Sheets)
			}
			rec = call(adm, "POST", "/api/import/batch/commit", fmt.Sprintf(`{"uploadId":%q,"source":"excel","priority":50,"items":[%s]}`,
				up.ID, strings.Join(items, ",")), nil)
			var res importer.BatchResult
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
				t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
			}
			if res.New != 41+69 || res.Errors != 0 || len(res.Warnings) != 0 {
				t.Errorf("%d new, %d errors, warnings %v; want 110 new", res.New, res.Errors, res.Warnings)
			}
			for _, s := range res.Sheets {
				if len(s.Result.Warnings) != 0 {
					t.Errorf("%s: warnings %v", s.Sheet, s.Result.Warnings)
				}
			}
		})
	}
}
