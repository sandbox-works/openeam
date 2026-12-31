package server

// Start not after end: the rule in both stores and its message on every way
// (manual maintenance, import, /api/v1).

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

func initiative(key string, vals map[string]string, src string) *model.Element {
	e := &model.Element{Key: key, Type: model.TypeInitiative, Attrs: map[string][]model.Value{}}
	for a, v := range vals {
		e.Attrs[a] = []model.Value{{Source: src, V: v, At: testkit.Now}}
	}
	return e
}

func TestDatesInStore(t *testing.T) {
	r := testkit.NewRepo(t)
	testkit.Update(t, r, func(tx store.Tx) error {
		if err := tx.SetSource("excel", 50); err != nil {
			return err
		}
		return tx.SetSource("plan", 40)
	})
	// new element with start after end: rejected, nothing stored
	err := r.Update(func(tx store.Tx) error {
		return tx.PutElement(initiative("V-1", map[string]string{model.AttrName: "Eins", model.AttrStartDate: "2027-06-01", model.AttrEndDate: "2027-01-31"}, "excel"))
	})
	var de *model.DatesError
	if !errors.As(err, &de) || de.Start != "2027-06-01" || de.End != "2027-01-31" {
		t.Fatalf("start after end: %v", err)
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if e, _ := tx.Element("V-1"); e != nil {
			t.Error("rejected element was stored")
		}
		return nil
	})

	// old data with start after end: arises when a priority changes (not
	// checked); it stays until one of the two dates changes
	testkit.Update(t, r, func(tx store.Tx) error {
		e := initiative("V-2", map[string]string{model.AttrName: "Zwei", model.AttrStartDate: "2027-01-01", model.AttrEndDate: "2027-12-31"}, "excel")
		e.Attrs[model.AttrStartDate] = append(e.Attrs[model.AttrStartDate], model.Value{Source: "plan", V: "2028-06-01", At: testkit.Now})
		if err := tx.PutElement(e); err != nil {
			return err
		}
		return tx.SetSource("plan", 60)
	})
	set(t, r, "V-2", model.AttrName, "Zwei neu") // other field: allowed
	mustReject(t, r, model.AttrEndDate, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "V-2", model.AttrEndDate, "2028-03-01", testkit.Act(time.Now()))
	})
	set(t, r, "V-2", model.AttrEndDate, "2028-12-31") // repaired: allowed

	// a manual value that would put the end before the start
	mustReject(t, r, model.AttrEndDate, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "V-2", model.AttrEndDate, "2028-01-01", testkit.Act(time.Now()))
	})
	// discarding a manual value can bring back an end before the start
	set(t, r, "V-2", model.AttrStartDate, "2027-02-01") // manual 90 beats plan
	set(t, r, "V-2", model.AttrEndDate, "2027-12-31")
	testkit.Update(t, r, func(tx store.Tx) error {
		e, err := tx.Element("V-2")
		if err != nil {
			return err
		}
		importer.SetValue(e.Attrs, model.AttrEndDate, "excel", "2027-01-15", "", "", testkit.Now) // one value per source
		return tx.PutElement(e)                                                                   // manual end still wins: fine
	})
	mustReject(t, r, model.AttrEndDate, func(tx store.Tx) error {
		return maintenance.Discard(tx, "V-2", model.AttrEndDate, testkit.Act(time.Now()))
	})
	if v := attr(t, r, "V-2", model.AttrEndDate); v.V != "2027-12-31" || v.Src != model.ManualSource {
		t.Errorf("end after rejected discard: %+v", v)
	}
}

func TestDatesManualHTTP(t *testing.T) {
	s := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	e, _ := element(t, s, "V-003")
	start := attrViews(nil, nil, e.Attrs)[model.AttrStartDate].V
	if start == "" {
		t.Fatal("V-003 without start")
	}
	before, _ := time.Parse(time.DateOnly, start)
	rec := call(h, "POST", "/api/manual/attr", `{"key":"V-003","attr":"end_date","value":"`+before.AddDate(0, 0, -1).Format(time.DateOnly)+`"}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"end_date"`) || !strings.Contains(rec.Body.String(), "liegt nach dem Ende") {
		t.Errorf("end before start: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(h, "POST", "/api/manual/attr", `{"key":"V-003","attr":"end_date","value":"`+start+`"}`, nil)
	if rec.Code != 200 {
		t.Errorf("end equals start: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDatesImport(t *testing.T) {
	r := testkit.NewRepo(t)
	sh := importer.Sheet{Name: "Vorhaben", Rows: [][]string{
		{"Kennung", "Name", "Beginn", "Ende"},
		{"V-1", "Gut", "01.02.2027", "30.06.2027"},
		{"V-2", "Verdreht", "01.07.2027", "31.01.2027"},
		{"V-3", "Gleich", "01.07.2027", "01.07.2027"},
	}}
	res := testkit.ImportSheet(t, r, sh, model.TypeInitiative, "excel", 50)
	if res.New != 2 || res.Errors != 1 {
		t.Fatalf("import: %+v", res)
	}
	for _, d := range res.Details {
		if d.Key == "V-2" && (d.Status != model.WriteError || !strings.Contains(d.Message, "liegt nach dem Ende")) {
			t.Errorf("row V-2: %+v", d)
		}
	}
	testkit.View(t, r, func(tx store.Tx) error {
		if e, _ := tx.Element("V-2"); e != nil {
			t.Error("rejected row was stored")
		}
		return nil
	})
	// a relation to the rejected initiative names the row
	rel := importer.Sheet{Name: "Beziehungen", Rows: [][]string{{"Von", "Beziehungstyp", "Nach"}, {"V-2", "dient", "V-1"}}}
	var rr importer.Result
	rejected := map[string]lang.Msg{}
	importer.NoteRejected(rejected, "Vorhaben", res)
	testkit.Update(t, r, func(tx store.Tx) error {
		sg, err := importer.Suggest(tx, model.TargetRelations, testkit.HeadersOf(rel.Rows))
		if err != nil {
			return err
		}
		rr, err = importer.Apply(tx, importer.Request{Sheet: rel.Name, Target: model.TargetRelations, KeyColumn: sg.KeyColumn, Mapping: sg.Mapping,
			Source: "excel", Priority: 50, Rejected: rejected}, rel.Rows, time.Now())
		return err
	})
	if rr.Errors != 1 {
		t.Errorf("relation to the rejected initiative: %+v", rr)
	}
}

func TestDatesV1(t *testing.T) {
	f := v1WriteSetup(t)
	_, key := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.acc.ID, Label: "Planung", Role: model.TokenDeliver,
		Source: "Planung", Priority: 70})
	body := `{"type":"initiative","attrs":{"name":"Neu","start_date":"2027-07-01","end_date":"2027-01-31"}}`
	code, raw := send(t, f.h, key, "PUT", "/api/v1/elements/VH-NEU", body, nil)
	wantCode(t, "start after end", code, raw, http.StatusBadRequest, "start_after_end")
	if !strings.Contains(raw, "2027") {
		t.Errorf("message without the dates: %s", raw)
	}
	body = `{"type":"initiative","attrs":{"name":"Neu","start_date":"2027-01-01","end_date":"2027-01-31"}}`
	code, raw = send(t, f.h, key, "PUT", "/api/v1/elements/VH-NEU", body, nil)
	wantCode(t, "valid dates", code, raw, http.StatusCreated, "")
}
