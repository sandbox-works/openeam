package importer

// Tests of the import templates only: they move with the import to
// internal/importer; the tests with server and files under testdata/templates/
// stay in templates_test.go.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// tmplLangs lists the languages in which the templates are checked (built-in
// language files).
var tmplLangs = []string{lang.Default, "en"}

// newRepo returns an empty store like testkit.NewRepo (SQLite in a file in the
// test folder, with EA_STORE=json the JSON variant). The tests in package
// importer do not import testkit, because testkit imports the import (cycle).
func newRepo(t *testing.T) store.Repository {
	t.Helper()
	if os.Getenv("EA_STORE") == "json" {
		return store.NewJSONRepo("")
	}
	r, err := store.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// sheetNamed returns the sheet with this name (like sheetByName in main_test.go,
// which stays in the root folder).
func sheetNamed(sh []Sheet, name string) Sheet {
	for _, s := range sh {
		if s.Name == name {
			return s
		}
	}
	return Sheet{}
}

// buildTemplate builds a template and reads it back with the import reader.
func buildTemplate(t *testing.T, tp *importTemplate) ([]byte, []Sheet) {
	t.Helper()
	return buildTemplateIn(t, tp, lang.Default)
}

func buildTemplateIn(t *testing.T, tp *importTemplate, lng string) ([]byte, []Sheet) {
	t.Helper()
	b, err := tp.Build(lng)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := readXLSX(b)
	if err != nil {
		t.Fatalf("%s: own reader: %v", tp.ID, err)
	}
	return b, sh
}

// zipPart reads a part of the xlsx archive.
func zipPart(t *testing.T, b []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			out, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
	}
	t.Fatalf("part %s missing", name)
	return nil
}

type xValidation struct {
	Type     string `xml:"type,attr"`
	Operator string `xml:"operator,attr"`
	Sqref    string `xml:"sqref,attr"`
	Formula1 string `xml:"formula1"`
	Formula2 string `xml:"formula2"`
}

// sheetValidations returns the data validations of a sheet (1-based number).
func sheetValidations(t *testing.T, b []byte, n int) []xValidation {
	t.Helper()
	var ws struct {
		V []xValidation `xml:"dataValidations>dataValidation"`
	}
	if err := xml.Unmarshal(zipPart(t, b, "xl/worksheets/sheet"+strconv.Itoa(n)+".xml"), &ws); err != nil {
		t.Fatal(err)
	}
	return ws.V
}

// listValues reads the values of a list via its reference, such as Listen!$B$2:$B$5.
var listRefRe = regexp.MustCompile(`^([^!]+)!\$([A-Z]+)\$2:\$([A-Z]+)\$(\d+)$`)

func listValues(t *testing.T, sheets []Sheet, lng, ref string) (string, []string) {
	t.Helper()
	m := listRefRe.FindStringSubmatch(ref)
	if m == nil || m[2] != m[3] || m[1] != sheetRef(listSheet(lng)) {
		t.Fatalf("reference %q does not have the expected form", ref)
	}
	col := colIndex(m[2] + "1")
	ls := sheetNamed(sheets, listSheet(lng))
	var vals []string
	for _, row := range ls.Rows[1:] {
		if col < len(row) && row[col] != "" {
			vals = append(vals, row[col])
		}
	}
	if strconv.Itoa(len(vals)+1) != m[4] {
		t.Errorf("reference %q does not end at the last row of the list (%d values)", ref, len(vals))
	}
	return ls.Rows[0][col], vals
}

// TestTemplateListsMatchModel: every column with fixed values has a
// drop-down list whose values are exactly those of the model, and every list on
// the sheet "Listen" belongs to such a column (both directions).
func TestTemplateListsMatchModel(t *testing.T) {
	for _, lng := range tmplLangs {
		for _, tp := range Templates {
			t.Run(lng+"/"+tp.ID, func(t *testing.T) {
				b, sheets := buildTemplateIn(t, tp, lng)
				used := map[string]bool{}
				for n, ts := range tp.Sheets {
					vals := sheetValidations(t, b, n+1)
					byCol := map[string]xValidation{}
					for _, v := range vals {
						c := regexp.MustCompile(`^([A-Z]+)2:`).FindStringSubmatch(v.Sqref)
						if c == nil {
							t.Fatalf("%s: range %q", ts.Name(lng), v.Sqref)
						}
						byCol[c[1]] = v
					}
					hd := ts.Headers(lng)
					for c, k := range ts.keys() {
						h := hd[c]
						v, has := byCol[colName(c)]
						var want []string // display texts of the model's values
						for _, x := range tp.enumOf(ts, k) {
							want = append(want, ts.cell(lng, k, x))
						}
						switch {
						case want != nil:
							if !has || v.Type != "list" {
								t.Errorf("%s/%s: drop-down list missing", ts.Name(lng), h)
								continue
							}
							name, got := listValues(t, sheets, lng, v.Formula1)
							used[name] = true
							if name != h || !slices.Equal(got, want) {
								t.Errorf("%s/%s: list ‘%s’ %v, model %v", ts.Name(lng), h, name, got, want)
							}
						case ts.attrDef(k) != nil && ts.attrDef(k).Kind == "int":
							lo, hi := IntRange(k)
							if !has || v.Type != "whole" || v.Formula1 != strconv.Itoa(lo) || hi > 0 && v.Formula2 != strconv.Itoa(hi) {
								t.Errorf("%s/%s: number check %+v, expected %d to %d", ts.Name(lng), h, v, lo, hi)
							}
						case has:
							t.Errorf("%s/%s: unexpected data validation %+v", ts.Name(lng), h, v)
						}
					}
				}
				for _, name := range sheetNamed(sheets, listSheet(lng)).Rows[0] {
					if !used[name] {
						t.Errorf("list ‘%s’ is not used by any column", name)
					}
				}
			})
		}
	}
}

// TestTemplateHeaderMapped: on an empty data set the import maps
// every column of the template without manual work, except ‘Note’, and
// exactly as the template intends.
func TestTemplateHeaderMapped(t *testing.T) {
	r := newRepo(t)
	for _, lng := range tmplLangs {
		for _, tp := range Templates {
			for _, ts := range tp.Sheets {
				if got := GuessTarget(ts.Name(lng)); got != ts.Target {
					t.Errorf("%s/%s: sheet name leads to %q, expected %q", tp.ID, ts.Name(lng), got, ts.Target)
				}
				err := r.View(func(tx store.Tx) error {
					sg, err := Suggest(tx, ts.Target, ts.Headers(lng))
					if err != nil {
						return err
					}
					m, key := ts.mapping(lng)
					if sg.KeyColumn != key && ts.Target != "relations" {
						t.Errorf("%s/%s: key column %q", tp.ID, ts.Name(lng), sg.KeyColumn)
					}
					for _, h := range ts.Headers(lng) {
						switch {
						case h == ts.Header(lng, tmplNoteCol) || h == key:
							if sg.Mapping[h] != "" {
								t.Errorf("%s/%s: ‘%s’ should not be mapped", tp.ID, ts.Name(lng), h)
							}
						case sg.Mapping[h] == "" || sg.Mapping[h] != m[h]:
							t.Errorf("%s/%s: ‘%s’ mapped to %q, expected %q", tp.ID, ts.Name(lng), h, sg.Mapping[h], m[h])
						}
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			for _, extra := range []string{noteSheet(lng), listSheet(lng)} {
				if g := GuessTarget(extra); g != "" {
					t.Errorf("sheet ‘%s’ would be imported as %q", extra, g)
				}
			}
		}
	}
}

// importTemplateSamples imports a template including sample rows like
// ‘Import all sheets at once’ (target from the sheet name).
func importTemplateSamples(t *testing.T, r store.Repository, tp *importTemplate) BatchResult {
	t.Helper()
	return importTemplateSamplesIn(t, r, tp, lang.Default)
}

func importTemplateSamplesIn(t *testing.T, r store.Repository, tp *importTemplate, lng string) BatchResult {
	t.Helper()
	_, sheets := buildTemplateIn(t, tp, lng)
	req := BatchRequest{UploadID: "x", Source: "excel", Priority: 50, MayDecide: true} // as an administrator
	for _, sh := range sheets {
		if tg := GuessTarget(sh.Name); tg != "" {
			req.Items = append(req.Items, BatchItem{Sheet: sh.Name, Target: tg})
		}
	}
	var res BatchResult
	err := r.Update(func(tx store.Tx) error {
		var err error
		res, err = ApplyBatch(tx, req, tp.FileName(lng), sheets, accounts.Actor{Now: time.Now()}, true)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestTemplateImportWithSamples: every template can be imported with its
// sample rows without errors; per sheet there are as many
// entries as there are sample rows, and the preview warns about the
// sample rows.
func TestTemplateImportWithSamples(t *testing.T) {
	for _, lng := range tmplLangs {
		for _, tp := range Templates {
			t.Run(lng+"/"+tp.ID, func(t *testing.T) {
				r := newRepo(t)
				res := importTemplateSamplesIn(t, r, tp, lng)
				if len(res.Sheets) != len(tp.Sheets) {
					t.Fatalf("%d sheets imported, expected %d", len(res.Sheets), len(tp.Sheets))
				}
				for _, sr := range res.Sheets {
					var ts TmplSheet
					for _, s := range tp.Sheets {
						if s.Name(lng) == sr.Sheet {
							ts = s
						}
					}
					if sr.Result.Errors != 0 || sr.Result.New != len(ts.Samples) || sr.Result.Rows != len(ts.Samples) {
						t.Errorf("%s: %d rows, %d new, %d errors, expected %d new without errors: %+v",
							sr.Sheet, sr.Result.Rows, sr.Result.New, sr.Result.Errors, len(ts.Samples), sr.Result.Details)
					}
					found := false
					for _, w := range sr.Result.Warnings {
						found = found || strings.Contains(w, "Beispielzeile")
					}
					// per sheet only if only one sheet has sample rows; otherwise
					// one combined warning for the file
					if want := ts.Target != "relations" && len(elemSheets(tp)) == 1; found != want {
						t.Errorf("%s: warning about sample rows in the sheet: %v, expected %v: %v", sr.Sheet, found, want, sr.Result.Warnings)
					}
				}
				if es := elemSheets(tp); len(es) > 1 {
					n := 0
					for _, s := range es {
						n += len(s.Samples)
					}
					head := fmt.Sprintf("%d Beispielzeilen in %d Blättern aus einer Importvorlage, Kennung mit „BSP“ oder „SAMPLE“: ", n, len(es))
					if len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], head) {
						t.Fatalf("combined warning: %v, expected start %q", res.Warnings, head)
					}
					for _, s := range es {
						if !strings.Contains(res.Warnings[0], s.Name(lng)+": "+sampleKeyOf(lng, s.Samples[0][TmplKeyCol])) {
							t.Errorf("sheet %s missing in %s", s.Name(lng), res.Warnings[0])
						}
					}
				} else if len(res.Warnings) != 0 {
					t.Errorf("warning for the file with one sheet: %v", res.Warnings)
				}
			})
		}
	}
}

// TestTemplateSimpleValues: the sample values arrive normalised.
func TestTemplateSimpleValues(t *testing.T) {
	for _, lng := range tmplLangs {
		r := newRepo(t)
		importTemplateSamplesIn(t, r, &TmplSimple, lng)
		key := sampleKeyOf(lng, "A-BSP-1")
		err := r.View(func(tx store.Tx) error {
			e, err := tx.Element(key)
			if err != nil || e == nil {
				t.Fatalf("%s: %s missing: %v", lng, key, err)
			}
			for attr, want := range map[string]string{"name": lang.T(lng, "tmpl.sample.a_bsp_1.name"),
				"vendor_support_until": "2028-12-31", "criticality": "business_critical", "lifecycle_status": "active",
				"business_value": "4", "technical_quality": "3", "portfolio_decision": "invest"} {
				if got := e.Attrs[attr]; len(got) != 1 || got[0].V != want || got[0].Source != "excel" {
					t.Errorf("%s: %s: %+v, expected %q", lng, attr, got, want)
				}
			}
			if _, ok := e.Attrs[tmplNoteCol]; ok || len(e.Attrs) != 9 {
				t.Errorf("%s: column ‘Note’ was imported", lng)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if got, want := lang.T(lang.Default, "tmpl.sample.a_bsp_1.name"), "Warenwirtschaft (Beispiel)"; got != want {
		t.Errorf("German sample name %q", got)
	}
	if got := sampleKeyOf("en", "A-BSP-1"); got != "A-SAMPLE-1" {
		t.Errorf("English sample key %q", got)
	}
}

// TestTemplateFile: structure of the file: the same on every build, sheets in the
// expected order, sample rows grey, header row frozen.
func TestTemplateFile(t *testing.T) {
	for _, lng := range tmplLangs {
		for _, tp := range Templates {
			a, sheets := buildTemplateIn(t, tp, lng)
			b, _ := buildTemplateIn(t, tp, lng)
			if !bytes.Equal(a, b) {
				t.Errorf("%s: two builds give different files", tp.ID)
			}
			var names []string
			for _, s := range tp.Sheets {
				names = append(names, s.Name(lng))
			}
			names = append(names, noteSheet(lng), listSheet(lng))
			var got []string
			for _, s := range sheets {
				got = append(got, s.Name)
			}
			if !slices.Equal(got, names) {
				t.Errorf("%s: sheets %v, expected %v", tp.ID, got, names)
			}
			for n, ts := range tp.Sheets {
				x := string(zipPart(t, a, "xl/worksheets/sheet"+strconv.Itoa(n+1)+".xml"))
				if !strings.Contains(x, `state="frozen"`) {
					t.Errorf("%s/%s: header row not frozen", tp.ID, ts.Name(lng))
				}
				rows := sheetNamed(sheets, ts.Name(lng)).Rows
				if !slices.Equal(rows[0], ts.Headers(lng)) {
					t.Errorf("%s/%s: header row %v", tp.ID, ts.Name(lng), rows[0])
				}
				for i := range ts.Samples {
					r := i + 2
					if !strings.Contains(x, `<c r="A`+strconv.Itoa(r)+`" s="`+strconv.Itoa(xfGrey)+`"`) {
						t.Errorf("%s/%s: sample row %d not grey", tp.ID, ts.Name(lng), r)
					}
					if last := rows[r-1][len(rows[r-1])-1]; last != lang.T(lng, tmplSampleNote) {
						t.Errorf("%s/%s: row %d note %q", tp.ID, ts.Name(lng), r, last)
					}
					key := rows[r-1][0]
					if ts.Target == "relations" {
						continue
					}
					if !sampleKeyRE().MatchString(key) || !strings.Contains(key, sampleMarker(lng)) {
						t.Errorf("%s/%s: key %q without the marker of the language", tp.ID, ts.Name(lng), key)
					}
				}
			}
			notes := sheetNamed(sheets, noteSheet(lng))
			text := ""
			for _, r := range notes.Rows {
				text += strings.Join(r, " ") + "\n"
			}
			words := []string{lang.T(lng, "tmpl.hint.required.title"), lang.T(lng, "tmpl.hint.date.title"),
				lang.Tr(lng, "tmpl.hint.allowed.title", "column", lang.AttrLabel(lng, model.AttrCriticality)), lang.T(lng, "tmpl.hint.samples.title"),
				lang.Tr(lng, "fmt.quote", "v", lang.T(lng, "source.manual"))}
			if lng == lang.Default {
				words = append(words, "Pflichtspalten", "Datumsformat", "Erlaubte Werte: Kritikalität", "Beispielzeilen", "„manuell“")
			}
			for _, w := range words {
				if !strings.Contains(text, w) {
					t.Errorf("%s/%s: notes without %q", lng, tp.ID, w)
				}
			}
		}
	}
}

func TestSampleKey(t *testing.T) {
	re := sampleKeyRE()
	for k, want := range map[string]bool{"A-BSP-1": true, "BSP-3": true, "I-bsp-2": true, "F_BSP": true,
		"A-001": false, "ABSPX": false, "BSPX-1": false, "": false,
		"A-SAMPLE-1": true, "fb-sample-2": true, "SAMPLES-1": false, "EXAMPLE-1": false} {
		if got := re.MatchString(k); got != want {
			t.Errorf("%q: %v, expected %v", k, got, want)
		}
	}
}

// TestTemplateInventory: numbers per sheet when importing via ‘all sheets’,
// relation types without the initiative types, and the sample relations
// fit together (operating mode of the sample application computed from the location via ‘runs on’
// and ‘is located in’).
func TestTemplateInventory(t *testing.T) {
	want := map[string]int{"Strategie": 3, "Fähigkeiten": 2, "Anwendungssysteme": 2, "IT-Systeme": 2,
		"Hardware": 2, "Standorte": 2, "Datenobjekte": 2, "Organisationseinheiten": 3, "Stakeholder": 2, "Beziehungen": 21}
	r := newRepo(t)
	res := importTemplateSamples(t, r, &TmplInventory)
	if len(res.Sheets) != len(want) {
		t.Fatalf("%d sheets imported, expected %d", len(res.Sheets), len(want))
	}
	for _, sr := range res.Sheets {
		if n, ok := want[sr.Sheet]; !ok || sr.Result.New != n || sr.Result.Errors != 0 {
			t.Errorf("%s: %d new, %d errors, expected %d new", sr.Sheet, sr.Result.New, sr.Result.Errors, n)
		}
	}
	if res.New != 41 || res.Errors != 0 || len(res.Warnings)+countWarnings(res) != 1 {
		t.Errorf("total %d new, %d errors, warnings %q, expected 41 new and only the warning about sample rows", res.New, res.Errors, res.Warnings)
	}
	got := TmplInventory.relTypes()
	// without ‘affects’/‘serves’ (no initiatives), with ‘performs’/‘uses’
	if slices.Contains(got, "affects") || slices.Contains(got, "serves") || !slices.Contains(got, "performs") ||
		!slices.Contains(got, "uses") || !slices.Contains(got, model.RelHasConcern) || len(got) != len(model.RelTypes)-2 {
		t.Errorf("relation types of the inventory template: %v", got)
	}
	if got := TmplSimple.relTypes(); slices.Contains(got, "performs") || slices.Contains(got, "uses") || slices.Contains(got, model.RelHasConcern) {
		t.Errorf("simple has no business units, still %v", got)
	}
	notes := TmplInventory.notesSheet(lang.Default, nil)
	for _, want := range []string{"Beziehung: führt aus", "Beziehung: nutzt", "Beziehung: hat Anliegen", "Organisationseinheiten", "Stakeholder", "Treiber"} {
		found := false
		for _, row := range notes.Rows {
			found = found || row[0] == want
		}
		if !found {
			t.Errorf("notes sheet without row ‘%s’", want)
		}
	}
	if got := TmplSimple.relTypes(); slices.Contains(got, "supports") {
		t.Errorf("simple has no capabilities, still %v", got)
	}
	err := r.View(func(tx store.Tx) error {
		els, err := tx.Elements()
		if err != nil {
			return err
		}
		rels, err := tx.Relations()
		if err != nil {
			return err
		}
		der := analysis.DeriveAttrs(lang.Default, map[string]int{"excel": 50}, els, rels)
		if d := der["A-BSP-1"]; d == nil || d.OpMode == nil || d.OpMode.Value != "On-Premises (eigenes Haus)" || d.Location != "L-BSP-1" {
			t.Errorf("operating mode of A-BSP-1 (via I-BSP-1 and H-BSP-1): %+v", d)
		}
		if d := der["A-BSP-2"]; d == nil || d.Location != "L-BSP-2" {
			t.Errorf("location of A-BSP-2 (via I-BSP-2): %+v", d)
		}
		// connected: every sample element has a relation, and all
		// are connected via relations
		adj := map[string][]string{}
		for _, r := range rels {
			adj[r.From] = append(adj[r.From], r.To)
			adj[r.To] = append(adj[r.To], r.From)
		}
		seen := map[string]bool{els[0].Key: true}
		for todo := []string{els[0].Key}; len(todo) > 0; todo = todo[1:] {
			for _, n := range adj[todo[0]] {
				if !seen[n] {
					seen[n] = true
					todo = append(todo, n)
				}
			}
		}
		for _, e := range els {
			if !seen[e.Key] {
				t.Errorf("%s is not connected to the other samples", e.Key)
			}
		}
		rep, err := analysis.Gaps(tx, lang.Default, "2026-11-07", 12)
		if err != nil {
			return err
		}
		for _, k := range rep.Kinds {
			// the sample driver S-BSP-3 contributes to the goal S-BSP-1
			if k.ID == model.GapDriverWithoutGoal && len(k.Items) != 0 {
				t.Errorf("sample driver without goal: %+v", k.Items)
			}
			// every sample goal has a concern (kind 15)
			if k.ID == model.GapGoalWithoutStakeholder && len(k.Items) != 0 {
				t.Errorf("sample goal without stakeholder: %+v", k.Items)
			}
			if (k.ID == model.GapNoRelation || k.ID == model.GapNoBusinessUnit || k.ID == model.GapRing) && len(k.Items) > 0 {
				t.Errorf("gap ‘%s’: %+v", k.Title, k.Items)
			}
		}
		// stakeholders: kind as in the template; every sample goal has a
		// concern, so that ‘goal without stakeholder’ stays empty
		prio := map[string]int{"excel": 50}
		concern := map[string]bool{}
		for _, r := range rels {
			if r.Type == model.RelHasConcern {
				concern[r.To] = true
			}
		}
		for _, e := range els {
			switch {
			case e.Type == model.TypeStakeholder:
				want := map[string]string{"SH-BSP-1": model.StakeholderExternal, "SH-BSP-2": model.StakeholderInternal}[e.Key]
				if got := model.ResolvedV(prio, e.Attrs, model.AttrStakeholderKind); got != want {
					t.Errorf("%s: stakeholder kind %q, want %q", e.Key, got, want)
				}
			case e.Type == model.TypeStrategy && model.IsGoal(model.ResolvedV(prio, e.Attrs, model.AttrKind)) && !concern[e.Key]:
				t.Errorf("sample goal %s without a concern", e.Key)
			}
		}
		// ‘Used by’ works: sales via the internal sales team for time recording
		pic, err2 := analysis.BuildPicture(tx, map[string]int{"excel": 50}, lang.Default, model.ModeCurrent, "2026-11-07", "2026-11-07")
		if err2 != nil {
			return err2
		}
		u := map[string]bool{}
		if e := pic.Elements["A-BSP-2"]; e != nil {
			for _, x := range e.Users {
				u[x.Key] = true
			}
		}
		if len(u) != 3 || !u["FB-BSP-1"] || !u["FB-BSP-2"] || !u["FB-BSP-3"] {
			t.Errorf("Used by A-BSP-2: %v", u)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// countWarnings returns the warnings of all sheets together.
func countWarnings(res BatchResult) int {
	n := 0
	for _, s := range res.Sheets {
		n += len(s.Result.Warnings)
	}
	return n
}

// elemSheets returns the sheets of a template with elements (without relations).
func elemSheets(tp *importTemplate) []TmplSheet {
	var out []TmplSheet
	for _, s := range tp.Sheets {
		if s.Target != "relations" {
			out = append(out, s)
		}
	}
	return out
}

// TestTemplateNumbersAndDates: numbers and dates of the sample rows are
// real Excel numbers or Excel dates (DD.MM.YYYY), not text, and the
// own reader reads them back as a number or YYYY-MM-DD.
func TestTemplateNumbersAndDates(t *testing.T) {
	b, err := TmplInventory.Build(lang.Default)
	if err != nil {
		t.Fatal(err)
	}
	if st := string(zipPart(t, b, "xl/styles.xml")); !strings.Contains(st, `<numFmt numFmtId="164" formatCode="dd\.mm\.yyyy"/>`) {
		t.Errorf("date format missing in styles.xml")
	}
	sheets, err := readXLSX(b)
	if err != nil {
		t.Fatal(err)
	}
	cell := func(sheet, col string) (xml, read string) {
		for i, ts := range TmplInventory.Sheets {
			if ts.Name(lang.Default) != sheet {
				continue
			}
			c := slices.Index(ts.keys(), col)
			ref := colName(c) + "2"
			x := string(zipPart(t, b, "xl/worksheets/sheet"+strconv.Itoa(i+1)+".xml"))
			if j := strings.Index(x, `<c r="`+ref+`"`); j >= 0 {
				xml = x[j : j+strings.Index(x[j:], "</c>")+4]
			}
			return xml, sheets[i].Rows[1][c]
		}
		t.Fatalf("sheet %s missing", sheet)
		return
	}
	for _, tc := range []struct{ sheet, col, xml, read string }{
		{"Fähigkeiten", "maturity", `<v>3</v>`, "3"},
		{"Fähigkeiten", "hierarchy_level", `<v>1</v>`, "1"},
		{"Anwendungssysteme", "vendor_support_until", `s="6"><v>47118</v>`, "2028-12-31"},
		{"Hardware", "warranty_until", `s="6"><v>47208</v>`, "2029-03-31"},
	} {
		x, r := cell(tc.sheet, tc.col)
		if !strings.Contains(x, tc.xml) || strings.Contains(x, "inlineStr") || r != tc.read {
			t.Errorf("%s/%s: %s read %q, expected %s and %q", tc.sheet, tc.col, x, r, tc.xml, tc.read)
		}
	}
}

// TestTemplateEnglishKeyAndDate: the English template uses the English key
// prefixes (BU-SAMPLE-1 instead of FB-SAMPLE-1, G-, C-) and shows a date as
// DD/MM/YYYY; the note names this format. The German one stays with FB-BSP-1
// and DD.MM.YYYY.
func TestTemplateEnglishKeyAndDate(t *testing.T) {
	for _, c := range []struct{ lang, fmtCode, bu, goal, capab, hint string }{
		{lang.Default, `dd\.mm\.yyyy`, "FB-BSP-1", "S-BSP-1", "F-BSP-1", "TT.MM.JJJJ"},
		{"en", `dd\/mm\/yyyy`, "BU-SAMPLE-1", "G-SAMPLE-1", "C-SAMPLE-1", "DD/MM/YYYY (31/12/2027)"},
	} {
		b, sheets := buildTemplateIn(t, &TmplInventory, c.lang)
		if st := string(zipPart(t, b, "xl/styles.xml")); !strings.Contains(st, `formatCode="`+c.fmtCode+`"`) {
			t.Errorf("%s: date format not %s", c.lang, c.fmtCode)
		}
		all := ""
		for _, s := range sheets {
			for _, r := range s.Rows {
				all += strings.Join(r, "|") + "\n"
			}
		}
		for _, k := range []string{c.bu, c.goal, c.capab} {
			if !strings.Contains(all, k) {
				t.Errorf("%s: key %s missing", c.lang, k)
			}
		}
		if c.lang == "en" && (strings.Contains(all, "FB-") || strings.Contains(all, "S-SAMPLE") || strings.Contains(all, "F-SAMPLE")) {
			t.Errorf("en: German prefix in the template")
		}
		if !strings.Contains(all, c.hint) {
			t.Errorf("%s: note does not name %s", c.lang, c.hint)
		}
	}
	if got := xlsxDateFormat("02/01/2006"); got != `dd\/mm\/yyyy` {
		t.Errorf("xlsxDateFormat: %s", got)
	}
}

// TestReadCSVLines: the line of each record in the file, also after empty
// lines and a quoted value over two lines; trailing empty rows are gone.
func TestReadCSVLines(t *testing.T) {
	rows, lines, err := ReadCSVLines([]byte("a;b\n\nc;\"d\ne\"\nf;g\n;\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || fmt.Sprint(lines) != "[1 3 5]" || rows[1][1] != "d\ne" {
		t.Errorf("rows %q lines %v", rows, lines)
	}
}
