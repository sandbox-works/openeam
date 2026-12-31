package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestOldBusinessUnitSheetNames: the type business_unit is shown as
// ‘Organisationseinheiten’ / ‘Organization units’. Excel files written before
// that, with the sheet ‘Fachbereiche’ (German) or ‘Business units’ (English),
// are still recognised: the sheet name gives the target on upload and the rows
// are imported as organization units.
func TestOldBusinessUnitSheetNames(t *testing.T) {
	for _, c := range []struct{ file, newName, oldName string }{
		{"nordwind-fachbereiche.xlsx", "Organisationseinheiten", "Fachbereiche"},
		{"nordwind-fachbereiche.en.xlsx", "Organization units", "Business units"},
	} {
		t.Run(c.oldName, func(t *testing.T) {
			// the sample file as it was before the renaming: same rows, old sheet name
			var sheets []importer.XlsxSheet
			found := false
			for _, s := range testkit.LoadSheets(t, c.file) {
				name := s.Name
				if name == c.newName {
					name, found = c.oldName, true
				}
				sheets = append(sheets, importer.XlsxSheet{Name: name, Header: true, Rows: s.Rows})
			}
			if !found {
				t.Fatalf("%s has no sheet %q", c.file, c.newName)
			}
			x, err := importer.WriteXLSX(sheets)
			if err != nil {
				t.Fatal(err)
			}
			read, err := importer.ReadSheets("alt.xlsx", x)
			if err != nil {
				t.Fatal(err)
			}
			old := testkit.SheetByName(read, c.oldName)
			if got := importer.GuessTarget(old.Name); got != model.TypeBusinessUnit {
				t.Fatalf("sheet %q: target %q, want %q", old.Name, got, model.TypeBusinessUnit)
			}

			// the rows arrive as organization units
			r := testkit.FullImport(t)
			res := testkit.ImportSheet(t, r, old, importer.GuessTarget(old.Name), "excel", 50)
			if res.New != 6 || res.Errors != 0 {
				t.Errorf("import of %q: %d new, %d errors", old.Name, res.New, res.Errors)
			}

			// upload in the user interface: the same target, no hint
			sv := &Server{repo: r}
			adm := asUser(t, sv.Routes(), r, "verwalterin", model.RoleAdmin)
			body, ct := multipartBody(t, nil, "alt.xlsx", x)
			rec := call(adm, "POST", "/api/import/upload", body, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
			var up struct {
				Sheets []struct{ Name, Target, Hint string }
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
				t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
			}
			ok := false
			for _, s := range up.Sheets {
				if s.Name == c.oldName {
					ok = s.Target == model.TypeBusinessUnit && s.Hint == ""
				}
			}
			if !ok {
				t.Errorf("upload: sheet %q not recognised as %s: %s", c.oldName, lang.TypeKey(model.TypeBusinessUnit), rec.Body.String())
			}
		})
	}
}
