package importer

// Tests of the read limits (limits.go): a small file must not make the reader
// allocate gigabytes, and real import files still go through.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// maxAlloc is what reading one small hostile file may allocate in total:
// 4 MiB, with -race 8 MiB (allocFactor in race_on_test.go, race_off_test.go).
const maxAlloc = allocFactor * 4 << 20

// xlsxOf builds an Excel file from raw parts; sheets get the names
// Blatt1, Blatt2, … and the parts xl/worksheets/sheetN.xml.
func xlsxOf(t *testing.T, sheets []string, extra map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	add := func(name, body string) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	var wb, rels strings.Builder
	wb.WriteString(`<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	rels.WriteString(`<Relationships>`)
	for i, s := range sheets {
		fmt.Fprintf(&wb, `<sheet name="Blatt%d" r:id="rId%d"/>`, i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
		add(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), s)
	}
	add("xl/workbook.xml", wb.String()+`</sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", rels.String()+`</Relationships>`)
	for name, body := range extra {
		add(name, body)
	}
	z.Close()
	return b.Bytes()
}

// wsXML wraps rows into a worksheet.
func wsXML(rows string) string { return `<worksheet><sheetData>` + rows + `</sheetData></worksheet>` }

// allocOf returns the error of fn and the bytes it allocated.
func allocOf(fn func() error) (error, uint64) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	err := fn()
	runtime.ReadMemStats(&after)
	return err, after.TotalAlloc - before.TotalAlloc
}

// withLimits lowers the limits for one test.
func withLimits(t *testing.T, change func(l *readLimits)) {
	t.Helper()
	old := limits
	change(&limits)
	t.Cleanup(func() { limits = old })
}

// wantLimit expects a LimitError with key and an allocation below maxAlloc.
func wantLimit(t *testing.T, name string, data []byte, key string) {
	t.Helper()
	var sheets []Sheet
	err, n := allocOf(func() (err error) { sheets, err = ReadSheets(name, data); return err })
	var le *LimitError
	if !errors.As(err, &le) || le.M.Key != key {
		t.Fatalf("%s: want %s, got %v (%d sheets)", name, key, err, len(sheets))
	}
	if n > maxAlloc {
		t.Errorf("%s: %d bytes allocated, at most %d", name, n, maxAlloc)
	}
	t.Logf("%s: %d bytes, %s", name, len(data), err)
}

// TestHugeRowNumber: the 746-byte file of the review (row 300 000 000)
// and other row numbers outside 1 to 1 048 576 are refused at once.
func TestHugeRowNumber(t *testing.T) {
	for _, r := range []string{"300000000", "1048577", "0", "-5", "abc"} {
		data := xlsxOf(t, []string{wsXML(`<row r="` + r + `"><c r="A1" t="inlineStr"><is><t>x</t></is></c></row>`)}, nil)
		wantLimit(t, "row-"+r+".xlsx", data, "err.xlsx.row_number")
	}
}

// TestHugeColumn: a column beyond XFD (16 384) is refused, also a reference
// so long that the number would overflow; XFD itself is allowed.
func TestHugeColumn(t *testing.T) {
	for _, ref := range []string{"XFE1", "ZZZZZ1", strings.Repeat("Z", 40) + "1"} {
		data := xlsxOf(t, []string{wsXML(`<row r="1"><c r="` + ref + `" t="inlineStr"><is><t>x</t></is></c></row>`)}, nil)
		wantLimit(t, "col-"+ref[:4]+".xlsx", data, "err.import.too_many_columns")
	}
	data := xlsxOf(t, []string{wsXML(`<row r="1"><c r="XFD1" t="inlineStr"><is><t>x</t></is></c></row>`)}, nil)
	sh, err := ReadSheets("xfd.xlsx", data)
	if err != nil || len(sh[0].Rows[0]) != 16384 || sh[0].Rows[0][16383] != "x" {
		t.Fatalf("XFD: %v", err)
	}
}

// TestZipBomb: an entry that unpacks to much more than allowed is refused
// while reading, without holding it in memory; also the sum of entries.
func TestZipBomb(t *testing.T) {
	// below the limit an entry costs about twice its size while it is read
	// (the decoder copies text), so the limits here stay small
	withLimits(t, func(l *readLimits) { l.partBytes, l.totalBytes = 1<<20, 1<<20 })
	bomb := wsXML(strings.Repeat(" ", 8<<20))
	data := xlsxOf(t, []string{bomb}, nil)
	if len(data) > 64<<10 {
		t.Fatalf("bomb not small: %d bytes", len(data))
	}
	wantLimit(t, "bomb.xlsx", data, "err.import.unpacked_too_large")
	// two parts below the limit of one part, together above the total
	half := wsXML(strings.Repeat(" ", 600<<10))
	wantLimit(t, "two.xlsx", xlsxOf(t, []string{half, half}, nil), "err.import.unpacked_too_large")
	// shared strings count as well
	wantLimit(t, "shared.xlsx", xlsxOf(t, []string{wsXML("")}, map[string]string{"xl/sharedStrings.xml": `<sst>` + strings.Repeat(" ", 8<<20) + `</sst>`}),
		"err.import.unpacked_too_large")
}

// TestCellAndRowBudget: cells, gaps in rows, gaps between rows, shared
// strings, styles and ZIP entries are counted against the limits.
func TestCellAndRowBudget(t *testing.T) {
	withLimits(t, func(l *readLimits) { l.cells, l.rowSlots, l.parts, l.styles = 100, 50, 6, 10 })
	var many strings.Builder
	for i := 1; i <= 101; i++ {
		fmt.Fprintf(&many, `<row r="%d"><c t="inlineStr"><is><t>x</t></is></c></row>`, i%50+1)
	}
	wantLimit(t, "cells.xlsx", xlsxOf(t, []string{wsXML(many.String())}, nil), "err.import.too_many_cells")
	wantLimit(t, "gap.xlsx", xlsxOf(t, []string{wsXML(`<row r="1"><c r="CW1" t="inlineStr"><is><t>x</t></is></c></row>`)}, nil),
		"err.import.too_many_cells") // column 101
	wantLimit(t, "rows.xlsx", xlsxOf(t, []string{wsXML(`<row r="51"><c t="inlineStr"><is><t>x</t></is></c></row>`)}, nil),
		"err.import.too_many_rows")
	wantLimit(t, "sst.xlsx", xlsxOf(t, []string{wsXML("")}, map[string]string{"xl/sharedStrings.xml": `<sst>` + strings.Repeat(`<si><t>a</t></si>`, 101) + `</sst>`}),
		"err.import.too_many_cells")
	wantLimit(t, "styles.xlsx", xlsxOf(t, []string{wsXML("")}, map[string]string{"xl/styles.xml": `<styleSheet><cellXfs>` + strings.Repeat(`<xf numFmtId="14"/>`, 11) + `</cellXfs></styleSheet>`}),
		"err.xlsx.too_many_styles")
	extra := map[string]string{}
	for i := range 5 {
		extra[fmt.Sprintf("docProps/x%d.xml", i)] = "<x/>"
	}
	wantLimit(t, "parts.xlsx", xlsxOf(t, []string{wsXML("")}, extra), "err.xlsx.too_many_parts")
}

// TestRowsKeepTheirNumbers: rows stay at their number (gaps as empty
// rows), rows without r follow the previous one, dates and shared strings
// are read as before.
func TestRowsKeepTheirNumbers(t *testing.T) {
	data := xlsxOf(t, []string{wsXML(`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="G1" s="1"><v>46000</v></c></row>` +
		`<row r="4"><c r="J4" t="inlineStr"><is><r><t>a</t></r><r><t>b</t></r></is></c></row><row><c t="str"><v>5</v></c></row>`)},
		map[string]string{"xl/sharedStrings.xml": `<sst><si><t> Kennung </t></si></sst>`,
			"xl/styles.xml": `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`})
	sh, err := ReadSheets("ok.xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%q", sh[0].Rows)
	if want := `[["Kennung" "" "" "" "" "" "2025-12-09"] [] [] ["" "" "" "" "" "" "" "" "" "ab"] ["5"]]`; got != want {
		t.Errorf("rows %s, want %s", got, want)
	}
}

// TestRealFilesStillRead: the sample data and a large inventory list
// (80 000 rows with 25 columns, exactly the most cells) stay within the
// limits.
func TestRealFilesStillRead(t *testing.T) {
	for _, f := range []string{"nordwind-beispieldaten.xlsx", "nordwind-stakeholder.en.xlsx", "quelle-monitoring.csv"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ReadSheets(f, b); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if testing.Short() {
		t.Skip("large list only without -short")
	}
	rows := [][]string{}
	for i := range 80000 {
		row := make([]string, 25)
		for j := range row {
			row[j] = fmt.Sprintf("Wert %d-%d", i, j)
		}
		rows = append(rows, row)
	}
	data, err := WriteXLSX([]XlsxSheet{{Name: "IT-Systeme", Rows: rows, Header: true}})
	if err != nil {
		t.Fatal(err)
	}
	sh, err := ReadSheets("inventar.xlsx", data)
	if err != nil || len(sh[0].Rows) != 80000 {
		t.Fatalf("inventory of 2 000 000 cells (%d MB): %v", len(data)>>20, err)
	}
	if n := SheetsSize(sh); n < 60<<20 || n > 100<<20 {
		t.Errorf("estimate %d MB", n>>20)
	}
}

// TestCSVLimits: rows, columns and cells of a CSV file are counted before
// parsing, the way encoding/csv reads them.
func TestCSVLimits(t *testing.T) {
	// one line of 20 000 delimiters: refused with default limits, cheaply
	wantLimit(t, "wide.csv", []byte("a"+strings.Repeat(";", 20000)+"\n"), "err.import.too_many_columns")
	withLimits(t, func(l *readLimits) { l.rows, l.cols, l.cells = 5, 3, 10 })
	wantLimit(t, "cols.csv", []byte("a;b;c;d\n"), "err.import.too_many_columns")
	wantLimit(t, "rows.csv", []byte(strings.Repeat("a\n", 6)), "err.import.too_many_rows")
	wantLimit(t, "cells.csv", []byte(strings.Repeat("a;b;c\n", 4)), "err.import.too_many_cells")
	// delimiters and line breaks in quotes are not columns or rows; empty
	// lines do not count; a lazy quote is a character
	ok := "\"x;y;z;w\";b\n\n\"line\nbreak\nhere\";\"say \"\"hi\"\"\"\nab\"c;d\r\n"
	rows, err := ReadCSV([]byte(ok))
	if err != nil || len(rows) != 3 || rows[0][0] != "x;y;z;w" || rows[1][1] != `say "hi"` || rows[2][0] != `ab"c` {
		t.Fatalf("quoted CSV: %q %v", rows, err)
	}
	// Latin-1 still converted
	if rows, err := ReadCSV([]byte("Name;Ort\nM\xfcller;K\xf6ln\n")); err != nil || rows[1][0] != "Müller" {
		t.Fatalf("Latin-1: %q %v", rows, err)
	}
}
