package importer

// Excel export of the landscape: one sheet per element type and one of
// relationships, with the same sheet names, headings and selection values the
// import recognises, so that the file can be imported again (also in single
// mode). Values are the valid value of each field; not exported: origins and
// priorities of the sources, accounts (maintainers, who changed), derived
// values and plan states (the import does not know them).

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ExportStats are the numbers of an export.
type ExportStats struct {
	Elements  int    `json:"elements"`
	Relations int    `json:"relations"`
	Cells     int    `json:"cells"`
	Lang      string `json:"lang"` // language of the file (German if the requested one does not fit into Excel)
}

// exportSheets returns the sheets of the export: one per element type in
// the order of the model, the relationships, and the notes.
func exportSheets(tx store.DataTx, lng string, now time.Time) ([]XlsxSheet, ExportStats, error) {
	var st ExportStats
	prio, err := tx.Sources()
	if err != nil {
		return nil, st, err
	}
	els, err := tx.Elements()
	if err != nil {
		return nil, st, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, st, err
	}
	byType := map[string][]*model.Element{}
	for _, e := range els {
		byType[e.Type] = append(byType[e.Type], e)
	}
	rows := 0
	for _, t := range model.Types {
		n := len(byType[t.ID]) + 1
		if n > limits.rows {
			return nil, st, limitError("err.export.too_large", "rows", limits.rows-1, "cells", limits.cells)
		}
		rows += n
		st.Cells += n * (len(t.Attrs) + 1)
	}
	if n := len(rels) + 1; n > limits.rows {
		return nil, st, limitError("err.export.too_large", "rows", limits.rows-1, "cells", limits.cells)
	}
	rows += len(rels) + 1
	st.Cells += (len(rels) + 1) * (len(model.RelFields) + len(model.RelAttrs))
	if st.Cells > limits.cells || rows > limits.rowSlots {
		return nil, st, limitError("err.export.too_large", "rows", limits.rows-1, "cells", limits.cells)
	}

	var sheets []XlsxSheet
	for i, t := range model.Types {
		sh := TmplSheet{Target: t.ID}
		cols := []string{TmplKeyCol}
		for _, a := range t.Attrs {
			cols = append(cols, a.Name)
		}
		xs := XlsxSheet{Name: sh.Name(lng), Header: true, Kinds: map[int]string{}, Selected: i == 0}
		head := make([]string, len(cols))
		for c, col := range cols {
			head[c] = sh.Header(lng, col)
			w := 22.0
			switch col {
			case TmplKeyCol:
				w = 12
			case model.AttrName:
				w = 30
			}
			if a := sh.attrDef(col); a != nil && (a.Kind == "int" || a.Kind == "date") {
				xs.Kinds[c] = a.Kind
			}
			xs.Widths = append(xs.Widths, colWidth(head[c], w))
		}
		xs.Rows = [][]string{head}
		list := byType[t.ID]
		slices.SortFunc(list, func(a, b *model.Element) int { return cmp.Compare(a.Key, b.Key) })
		for _, e := range list {
			row := make([]string, len(cols))
			row[0] = e.Key
			for c, col := range cols[1:] {
				row[c+1] = exportCell(lng, sh.attrDef(col), model.ResolvedV(prio, e.Attrs, col))
			}
			xs.Rows = append(xs.Rows, row)
		}
		st.Elements += len(list)
		sheets = append(sheets, xs)
	}

	sh := TmplSheet{Target: model.TargetRelations}
	cols := []string{tmplRelType, tmplRelFrom, tmplRelTo}
	for _, a := range model.RelAttrs {
		cols = append(cols, a.Name)
	}
	xs := XlsxSheet{Name: sh.Name(lng), Header: true, Kinds: map[int]string{}}
	head := make([]string, len(cols))
	for c, col := range cols {
		head[c] = sh.Header(lng, col)
		if a := sh.attrDef(col); a != nil && (a.Kind == "int" || a.Kind == "date") {
			xs.Kinds[c] = a.Kind
		}
		xs.Widths = append(xs.Widths, colWidth(head[c], 22))
	}
	xs.Rows = [][]string{head}
	slices.SortFunc(rels, func(a, b *model.Relation) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	for _, r := range rels {
		row := []string{lang.RelLabel(lng, r.Type), r.From, r.To}
		for _, a := range model.RelAttrs {
			row = append(row, exportCell(lng, &a, model.ResolvedV(prio, r.Attrs, a.Name)))
		}
		xs.Rows = append(xs.Rows, row)
	}
	st.Relations = len(rels)
	sheets = append(sheets, xs, exportNotes(lng, now, st))
	return sheets, st, nil
}

// exportCell returns the cell of a valid value: a selection value as its
// display text (a value the model does not know, from old data, stays as
// it is), everything else unchanged.
func exportCell(lng string, a *model.AttrDef, v string) string {
	if v == "" || a == nil || a.Kind != "enum" {
		return v
	}
	if key := "enum." + a.Name + "." + v; lang.HasText(key) {
		return lang.EnumLabel(lng, a.Name, v)
	}
	return v
}

// exportNotes returns the sheet ‘Notes’ of the export: when it was made,
// what it holds and how to import it again. The import skips it.
func exportNotes(lng string, now time.Time, st ExportStats) XlsxSheet {
	rows := [][]string{
		{lang.T(lng, "tmpl.notes.topic"), lang.T(lng, "tmpl.notes.text")},
		{lang.T(lng, "export.note.made"), lang.Tr(lng, "export.note.made_text", "date", lang.DateArg(now.Format("2006-01-02")), "time", now.Format("15:04"), "elements", st.Elements, "relations", st.Relations)},
		{lang.T(lng, "export.note.content"), lang.T(lng, "export.note.content_text")},
		{lang.T(lng, "export.note.left_out"), lang.T(lng, "export.note.left_out_text")},
		{lang.T(lng, "export.note.again"), lang.T(lng, "export.note.again_text")},
	}
	return XlsxSheet{Name: noteSheet(lng), Header: true, Rows: rows, Widths: []float64{26, 100}, Wrap: map[int]bool{1: true}}
}

// ExportSize returns the estimated memory of an export of elements and
// relations while it is built (cells and the XML of the sheets).
func ExportSize(elements, relations int) int64 {
	cols := 0
	for _, t := range model.Types {
		cols = max(cols, len(t.Attrs)+1)
	}
	return int64(elements*cols+relations*(len(model.RelFields)+len(model.RelAttrs))+1000) * 160
}

// exportWrite writes the sheets of an export (tests replace it).
var exportWrite = writeXLSXDate

// Export writes the landscape of tx as an Excel file in the language lng
// (exportSheets). A landscape beyond the limits of the import is refused
// with a LimitError, so that every export can be imported again. If the
// file cannot be written in lng (an additional language whose sheet names
// exceed the limits of Excel), it is written in German, like the import
// templates; ExportStats.Lang names the language of the file.
func Export(tx store.DataTx, lng string, now time.Time) ([]byte, ExportStats, error) {
	b, st, err := exportIn(tx, lng, now)
	var le *LimitError
	if err != nil && lng != lang.Default && !errors.As(err, &le) {
		return exportIn(tx, lang.Default, now)
	}
	return b, st, err
}

// exportIn is Export in exactly the language lng.
func exportIn(tx store.DataTx, lng string, now time.Time) ([]byte, ExportStats, error) {
	sheets, st, err := exportSheets(tx, lng, now)
	if err != nil {
		return nil, st, err
	}
	st.Lang = lng
	b, err := exportWrite(sheets, xlsxDateFormat(lang.T(lng, "_meta.date")))
	return b, st, err
}
