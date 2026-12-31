package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestTolerantEnumValues: upper and lower case, leading/trailing and repeated
// inner spaces do not count; the model's spelling is stored. Other spellings
// remain an error.
func TestTolerantEnumValues(t *testing.T) {
	lc := model.TypeByID("application").Attr("lifecycle_status")
	for in, want := range map[string]string{
		"active": "active", "  aktiv ": "active", "IN PLANUNG": "planned", "in   planung": "planned",
		"außer\tbetrieb": "retired", " AUSLAUFEND": "phasing_out",
	} {
		if got, err := importer.NormValue(lc, in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"aktv", "InPlanung", "Außer-Betrieb", "produktiv"} {
		_, err := importer.NormValue(lc, in)
		want := fmt.Sprintf("Lebenszyklusstatus: unbekannter Wert %q (erlaubt: In Planung, Aktiv, Auslaufend, Außer Betrieb)", strings.TrimSpace(in))
		if err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %s", in, err, want)
		}
	}
	if got, ok := lang.Recognize(model.RelTypeNames(), lang.RelKey, "  LÄUFT   auf "); !ok || got != "runs_on" {
		t.Errorf("relation type: %q %v", got, ok)
	}
}

// messagesWorkbook returns elements and relations with allowed, tolerated and
// wrong values; the column „Krit“ is named differently from the field.
func messagesWorkbook(t *testing.T) []byte {
	t.Helper()
	b, err := importer.WriteXLSX([]importer.XlsxSheet{
		{Name: "Fähigkeiten", Rows: [][]string{{"Kennung", "Name"}, {"Z-CAP", "Vertrieb"}}},
		{Name: "Anwendungssysteme", Rows: [][]string{{"Kennung", "Name", "Kritikalität", "Lebenszyklusstatus"},
			{"Z-1", "Eins", "WICHTIG", "in  planung"},
			{"Z-2", "Zwei", "kritisch", "Aktiv"},
			{"Z-3", "Drei", "", "lebt"}}},
		{Name: "Beziehungen", Rows: [][]string{{"Beziehungstyp", "Von (Kennung)", "Nach (Kennung)"},
			{"UNTERSTÜTZT", "Z-1", "Z-CAP"},
			{"unterstuetzt", "Z-1", "Z-CAP"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// errorRows maps row → message of the rejected rows per sheet.
func errorRows(sheets map[string]importer.Result) map[string]string {
	out := map[string]string{}
	for sh, r := range sheets {
		for _, d := range r.Details {
			if d.Status == model.WriteError {
				out[fmt.Sprintf("%s/%d", sh, d.Row)] = d.Message
			}
		}
	}
	return out
}

// TestMessageWithLocation: the message names sheet or file, row, the file's
// column, the value found and the allowed values, also for the relation type.
// UI (multi-sheet and single import) and API (POST /api/v1/imports) return the
// same messages.
func TestMessageWithLocation(t *testing.T) {
	f := v1Setup(t)
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "alle Typen", Role: model.TokenDeliver, Source: "Monitoring"})
	ui := asUser(t, f.h, f.r, "verwalterin", model.RoleAdmin)

	// multi-sheet: apply once in the UI (stores the
	// mapping), then both ways as a preview on the same state
	file := messagesWorkbook(t)
	id := uiUpload(t, ui, "meldungen.xlsx", file)
	items := []importer.BatchItem{{Sheet: "Fähigkeiten", Target: "capability"}, {Sheet: "Anwendungssysteme", Target: "application"}, {Sheet: "Beziehungen", Target: "relations"}}
	batch := func(path string) importer.BatchResult {
		b, _ := json.Marshal(importer.BatchRequest{UploadID: id, Source: "datei", Priority: 50, Items: items})
		rec := call(ui, "POST", path, string(b), nil)
		var res importer.BatchResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return res
	}
	batch("/api/import/batch/commit")
	uiSheets := map[string]importer.Result{}
	for _, s := range batch("/api/import/batch/preview").Sheets {
		uiSheets[s.Sheet] = s.Result
	}
	var api APIImportResult
	if code, raw := importVia(t, f.h, all, map[string]string{"sheet": "all", "preview": "true"}, "meldungen.xlsx", file, &api); code != 200 {
		t.Fatalf("API: %d %s", code, raw)
	}
	apiSheets := map[string]importer.Result{}
	for _, s := range api.Sheets {
		apiSheets[s.Sheet] = s.Result
	}

	critMsg := `Blatt „Anwendungssysteme“, Zeile 3, Spalte „Kritikalität“: unbekannter Wert "kritisch" (erlaubt: unkritisch, wichtig, geschäftskritisch)`
	lc := `Blatt „Anwendungssysteme“, Zeile 4, Spalte „Lebenszyklusstatus“: unbekannter Wert "lebt" (erlaubt: In Planung, Aktiv, Auslaufend, Außer Betrieb)`
	rel := `Blatt „Beziehungen“, Zeile 3, Spalte „Beziehungstyp“: unbekannter Wert "unterstuetzt" (erlaubt: ` + lang.JoinArg(importer.LabelsOf(model.RelTypeNames(), lang.RelKey)).In(lang.Default) + `)`
	want := map[string]string{"Anwendungssysteme/3": critMsg, "Anwendungssysteme/4": lc, "Beziehungen/3": rel}
	for name, got := range map[string]map[string]string{"Oberfläche": errorRows(uiSheets), "Schnittstelle": errorRows(apiSheets)} {
		if len(got) != len(want) {
			t.Errorf("%s: %d errors, want %d: %v", name, len(got), len(want), got)
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s:\n %s\nwant\n %s", name, k, got[k], w)
			}
		}
	}

	// tolerated and stored in the model's spelling
	testkit.View(t, f.r, func(tx store.Tx) error {
		e, err := tx.Element("Z-1")
		if err != nil || e == nil {
			t.Fatalf("Z-1 missing: %v", err)
		}
		if k, l := model.ResolvedV(nil, e.Attrs, "criticality"), model.ResolvedV(nil, e.Attrs, "lifecycle_status"); k != "important" || l != "planned" {
			t.Errorf("Z-1: %q, %q", k, l)
		}
		r, err := tx.Relation("supports|Z-1|Z-CAP")
		if r == nil {
			t.Errorf("relation „UNTERSTÜTZT“ not stored as „unterstützt“")
		}
		return err
	})

	// CSV, column with a different name, single import and API with
	// mapping sent along
	csv := []byte("Kennung;Name;Krit\nZ-10;Zehn; Geschäftskritisch \nZ-11;Elf;kritisch\n")
	cid := uiUpload(t, ui, "liste.csv", csv)
	b, _ := json.Marshal(importer.Request{UploadID: cid, Sheet: "CSV", Target: "application", KeyColumn: "Kennung",
		Mapping: map[string]string{"Name": "name", "Krit": "criticality"}, Source: "datei", Priority: 50})
	rec := call(ui, "POST", "/api/import/preview", string(b), nil)
	var single importer.Result
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &single) != nil {
		t.Fatalf("single import: %d %s", rec.Code, rec.Body.String())
	}
	if code, raw := importVia(t, f.h, all, map[string]string{"target": "application", "preview": "true",
		"mapping": `{"keyColumn":"Kennung","columns":{"Name":"name","Krit":"criticality"}}`}, "liste.csv", csv, &api); code != 200 {
		t.Fatalf("API CSV: %d %s", code, raw)
	}
	w := `Datei „liste.csv“, Zeile 3, Spalte „Krit“ (Feld Kritikalität): unbekannter Wert "kritisch" (erlaubt: unkritisch, wichtig, geschäftskritisch)`
	for name, got := range map[string]map[string]string{
		"Oberfläche CSV":    errorRows(map[string]importer.Result{"CSV": single}),
		"Schnittstelle CSV": errorRows(map[string]importer.Result{"CSV": api.Sheets[0].Result}),
	} {
		if len(got) != 1 || got["CSV/3"] != w {
			t.Errorf("%s: %v\nwant row 3: %s", name, got, w)
		}
	}
	if single.New != 1 || api.New != 1 {
		t.Errorf("„ Geschäftskritisch “ not accepted: UI %d new, API %d new", single.New, api.New)
	}
}

// TestDateWithSlash: DD/MM/YYYY as in en-GB is recognised in every language,
// month first (12/31/2027) never.
func TestDateWithSlash(t *testing.T) {
	for in, want := range map[string]string{"31/12/2027": "2027-12-31", "1/2/2027": "2027-02-01", "31.12.2027": "2027-12-31", "2027-12-31": "2027-12-31"} {
		if got, ok := importer.NormDate(in); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
	if got, ok := importer.NormDate("12/31/2027"); ok {
		t.Errorf("12/31/2027 accepted as %s", got)
	}
	// via the import of an English file
	r := testkit.FullImport(t)
	csv := "ID;Name;Vendor support until\nA-001;ProFab ERP;31/12/2028\n"
	rows, err := importer.ReadCSV([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	res := testkit.ImportSheet(t, r, importer.Sheet{Name: "x.csv", Rows: rows}, model.TargetUpdate, "en-test", 60)
	if res.Errors != 0 || attr(t, r, "A-001", model.AttrVendorSupportUntil).V != "2028-12-31" {
		t.Errorf("import: %+v, value %+v", res.Details, attr(t, r, "A-001", model.AttrVendorSupportUntil))
	}
}
