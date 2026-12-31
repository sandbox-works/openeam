package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// atomicWorkbook returns a file with a faulty application (A-2,
// criticality „kritisch“) and relations to A-2 and to a key
// that exists nowhere (A-9).
func atomicWorkbook(t *testing.T) []byte {
	t.Helper()
	b, err := importer.WriteXLSX([]importer.XlsxSheet{
		{Name: "Fähigkeiten", Rows: [][]string{{"Kennung", "name"}, {"F-1", "Vertrieb"}}},
		{Name: "Anwendungssysteme", Rows: [][]string{{"Kennung", "name", "criticality"},
			{"A-1", "ERP", "business_critical"}, {"A-2", "CRM", "kritisch"}, {"A-3", "Intranet", "low"}}},
		{Name: "Beziehungen", Rows: [][]string{{"relation_type", "Von (Kennung)", "Nach (Kennung)"},
			{"supports", "A-1", "F-1"}, {"supports", "A-2", "F-1"}, {"supports", "A-9", "F-1"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// nothingStored checks: no elements, no import log, no audit log entry
// „import“, no source „datei“.
func nothingStored(t *testing.T, name string, r store.Repository) {
	t.Helper()
	testkit.View(t, r, func(tx store.Tx) error {
		n, err := tx.ElementCount()
		if err != nil {
			return err
		}
		logs, err := tx.Imports()
		if err != nil {
			return err
		}
		audit, _, err := tx.AuditQuery(store.AuditFilter{Action: "import", Limit: 10})
		if err != nil {
			return err
		}
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		if n != 0 || len(logs) != 0 || len(audit) != 0 || prio["datei"] != 0 {
			t.Errorf("%s: %d elements, %d imports, %d audit log entries, source %d – expected nothing", name, n, len(logs), len(audit), prio["datei"])
		}
		return nil
	})
}

// TestAllOrNothingUI: with atomic neither the multi-sheet nor the
// single-sheet import stores anything while a row has an
// error; without atomic the good rows are applied. The message
// for relations names the rejected row.
func TestAllOrNothingUI(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	h := loggedIn(t, sv, model.RoleArchitect)
	id := uiUpload(t, h, "bestand.xlsx", atomicWorkbook(t))
	items := []importer.BatchItem{{Sheet: "Fähigkeiten", Target: "capability"}, {Sheet: "Anwendungssysteme", Target: "application"}, {Sheet: "Beziehungen", Target: "relations"}}
	batch := func(path string, atomic bool) (int, string) {
		b, _ := json.Marshal(importer.BatchRequest{UploadID: id, Source: "datei", Priority: 50, Items: items, Atomic: atomic})
		rec := call(h, "POST", path, string(b), nil)
		return rec.Code, rec.Body.String()
	}

	// preview with atomic: result as usual, with the messages
	code, raw := batch("/api/import/batch/preview", true)
	var res importer.BatchResult
	if code != 200 || json.Unmarshal([]byte(raw), &res) != nil || res.Errors != 3 || res.New != 4 {
		t.Fatalf("preview: %d %s", code, raw)
	}
	rel := res.Sheets[2].Result.Details
	if want := `Element "A-2" ist unbekannt oder wurde in diesem Import abgelehnt (Zeile 3 im Blatt „Anwendungssysteme“)`; rel[1].Message != want {
		t.Errorf("relation to rejected row:\n %s\nwant\n %s", rel[1].Message, want)
	}
	if !strings.Contains(rel[2].Message, `Element "A-9" ist unbekannt: Es fehlt im Bestand`) {
		t.Errorf("relation to missing key: %s", rel[2].Message)
	}

	// apply with atomic: 400, nothing stored
	code, raw = batch("/api/import/batch/commit", true)
	if code != 400 || !strings.Contains(raw, "Alles oder nichts") || !strings.Contains(raw, "3 Zeilen mit Fehlern") {
		t.Errorf("multi-sheet with atomic: %d %s", code, raw)
	}
	nothingStored(t, "Mehrblatt mit atomic", sv.repo)

	// single sheet with atomic: likewise
	single := func(path string, atomic bool) (int, string) {
		b, _ := json.Marshal(importer.Request{UploadID: id, Sheet: "Anwendungssysteme", Target: "application", KeyColumn: "Kennung",
			Mapping: map[string]string{"name": "name", "criticality": "criticality"}, Source: "datei", Priority: 50, Atomic: atomic})
		rec := call(h, "POST", path, string(b), nil)
		return rec.Code, rec.Body.String()
	}
	if code, raw := single("/api/import/preview", true); code != 200 || !strings.Contains(raw, `"errors":1`) {
		t.Errorf("single-sheet preview with atomic: %d %s", code, raw)
	}
	if code, raw := single("/api/import/commit", true); code != 400 || !strings.Contains(raw, "Alles oder nichts") {
		t.Errorf("single sheet with atomic: %d %s", code, raw)
	}
	nothingStored(t, "Einzelblatt mit atomic", sv.repo)

	// without atomic: the good rows are applied
	if code, raw := batch("/api/import/batch/commit", false); code != 200 || !strings.Contains(raw, `"new":4`) {
		t.Fatalf("multi-sheet without atomic: %d %s", code, raw)
	}
	testkit.View(t, sv.repo, func(tx store.Tx) error {
		n, err := tx.ElementCount()
		logs, _ := tx.Imports()
		if n != 3 || len(logs) != 3 {
			t.Errorf("without atomic: %d elements, %d imports; want 3 and 3", n, len(logs))
		}
		return err
	})
}

// TestAllOrNothingAPI: POST /api/v1/imports with atomic=true
// rejects with 400 and the list of rows and stores nothing; with
// preview it stays a preview (200); without atomic as before.
func TestAllOrNothingAPI(t *testing.T) {
	f := v1Setup(t)
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "alle Typen", Role: model.TokenDeliver, Source: "Monitoring"})
	file, err := importer.WriteXLSX([]importer.XlsxSheet{{Name: "Anwendungssysteme", Rows: [][]string{{"ID", "Bezeichnung", "Krit"},
		{"A-100", "Neu eins", "important"}, {"A-101", "Neu zwei", "kritisch"}}}})
	if err != nil {
		t.Fatal(err)
	}
	fields := func(extra ...string) map[string]string {
		m := map[string]string{"sheet": "Anwendungssysteme", "target": "application",
			"mapping": `{"keyColumn":"ID","columns":{"Bezeichnung":"name","Krit":"criticality"}}`}
		for i := 0; i+1 < len(extra); i += 2 {
			m[extra[i]] = extra[i+1]
		}
		return m
	}
	counts := func() (n, logs int, a100 bool) {
		testkit.View(t, f.r, func(tx store.Tx) error {
			n, _ = tx.ElementCount()
			l, _ := tx.Imports()
			logs = len(l)
			e, err := tx.Element("A-100")
			a100 = e != nil
			return err
		})
		return
	}
	n0, l0, _ := counts()

	var res APIImportResult
	if code, raw := importVia(t, f.h, all, fields("atomic", "true", "preview", "true"), "neu.xlsx", file, &res); code != 200 || res.Errors != 1 || res.Saved {
		t.Errorf("preview with atomic: %d %s", code, raw)
	}
	code, raw := importVia(t, f.h, all, fields("atomic", "true"), "neu.xlsx", file, nil)
	wantCode(t, "atomic", code, raw, 400, "invalid_value")
	if !strings.Contains(raw, `"key":"A-101"`) || !strings.Contains(raw, "Zeile 3 im Blatt „Anwendungssysteme“") || !strings.Contains(raw, "nichts übernommen") {
		t.Errorf("atomic: error list missing: %s", raw)
	}
	if n, l, a := counts(); n != n0 || l != l0 || a {
		t.Errorf("atomic: %d→%d elements, %d→%d imports, A-100 present: %v", n0, n, l0, l, a)
	}
	code, raw = importVia(t, f.h, all, fields("atomic", "vielleicht"), "neu.xlsx", file, nil)
	wantCode(t, "atomic ungültig", code, raw, 400, "invalid_value")

	if code, raw := importVia(t, f.h, all, fields("atomic", "false"), "neu.xlsx", file, &res); code != 200 || !res.Saved || res.New != 1 || res.Errors != 1 {
		t.Errorf("without atomic: %d %s", code, raw)
	}
	if n, l, a := counts(); n != n0+1 || l != l0+1 || !a {
		t.Errorf("without atomic: %d→%d elements, %d→%d imports, A-100 present: %v", n0, n, l0, l, a)
	}
}
