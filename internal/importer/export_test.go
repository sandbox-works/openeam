package importer

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// exportStore returns a store with n applications.
func exportStore(t *testing.T, n int) store.Repository {
	t.Helper()
	r := newRepo(t)
	if err := r.Update(func(tx store.Tx) error {
		for i := range n {
			if err := tx.PutElement(&model.Element{Key: fmt.Sprintf("A-%03d", i), Type: model.TypeApplication, Attrs: map[string][]model.Value{
				model.AttrName: {{V: "x", Source: model.ManualSource, At: time.Now()}}}}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return r
}

// TestExportLimits: a landscape beyond the limits of the import (rows of a
// sheet, cells, rows of the file) is refused with a LimitError before a
// file is written, so that every export can be imported again; within the
// limits the export works.
func TestExportLimits(t *testing.T) {
	r := exportStore(t, 30)
	export := func() error {
		var err error
		r.View(func(tx store.Tx) error { _, _, err = Export(tx, "de", time.Now()); return nil })
		return err
	}
	if err := export(); err != nil {
		t.Fatalf("within the limits: %v", err)
	}
	for name, change := range map[string]func(l *readLimits){
		"rows of a sheet": func(l *readLimits) { l.rows = 30 },
		"cells":           func(l *readLimits) { l.cells = 500 },
		"rows of a file":  func(l *readLimits) { l.rowSlots = 35 },
	} {
		t.Run(name, func(t *testing.T) {
			withLimits(t, change)
			err := export()
			if err == nil || !strings.Contains(err.Error(), "zu umfangreich") {
				t.Errorf("%v", err)
			} else if _, ok := err.(*LimitError); !ok {
				t.Errorf("no LimitError: %T", err)
			}
		})
	}
}

// TestExportEmpty: an empty landscape gives a file with every sheet and
// its header row, which the import reads without an error.
func TestExportEmpty(t *testing.T) {
	r := newRepo(t)
	var data []byte
	var st ExportStats
	if err := r.View(func(tx store.Tx) (err error) { data, st, err = Export(tx, "en", time.Now()); return err }); err != nil {
		t.Fatal(err)
	}
	sheets, err := ReadSheets("x.xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != len(model.Types)+2 || st.Elements != 0 || st.Relations != 0 {
		t.Errorf("%d sheets, %+v", len(sheets), st)
	}
	for _, sh := range sheets[:len(model.Types)+1] {
		if len(sh.Rows) != 1 || GuessTarget(sh.Name) == "" {
			t.Errorf("sheet %q: %d rows, target %q", sh.Name, len(sh.Rows), GuessTarget(sh.Name))
		}
	}
	if GuessTarget(sheets[len(sheets)-1].Name) != "" {
		t.Error("the notes sheet would be imported")
	}
}

// TestExportLanguageFallback: a language whose sheets cannot be written
// (an additional language with too long sheet names) gives the export in
// German, like the import templates; a limit of the size does not.
func TestExportLanguageFallback(t *testing.T) {
	r := exportStore(t, 3)
	old := exportWrite
	t.Cleanup(func() { exportWrite = old })
	exportWrite = func(sheets []XlsxSheet, dateFmt string) ([]byte, error) {
		if sheets[0].Name != (TmplSheet{Target: model.Types[0].ID}).Name("de") {
			return nil, fmt.Errorf("sheet name too long")
		}
		return old(sheets, dateFmt)
	}
	var data []byte
	var st ExportStats
	if err := r.View(func(tx store.Tx) (err error) { data, st, err = Export(tx, "en", time.Now()); return err }); err != nil {
		t.Fatal(err)
	}
	sheets, err := ReadSheets("x.xlsx", data)
	if err != nil || st.Lang != "de" || st.Elements != 3 || sheets[0].Name != (TmplSheet{Target: model.Types[0].ID}).Name("de") {
		t.Errorf("fallback: %v, %+v, %v", err, st, sheets[0].Name)
	}
	if err := r.View(func(tx store.Tx) (err error) { _, st, err = Export(tx, "de", time.Now()); return err }); err != nil || st.Lang != "de" {
		t.Errorf("German: %v %+v", err, st)
	}
	exportWrite = func([]XlsxSheet, string) ([]byte, error) { return nil, fmt.Errorf("disk full") }
	if err := r.View(func(tx store.Tx) (err error) { _, _, err = Export(tx, "en", time.Now()); return err }); err == nil {
		t.Error("an error in German too must come back")
	}
}
