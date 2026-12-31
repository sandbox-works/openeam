package importer

// Small writer for xlsx files without a third-party package, used for the
// import templates (templates.go). It can only do what the templates need:
// texts, whole numbers and dates (as a real Excel number or Excel date in the
// format DD.MM.YYYY), a bold and frozen header row, rows with grey background,
// column widths, line wrapping and data validation (selection list from a
// range, whole number with limits). The same content gives the same file: all
// parts of the zip archive carry a fixed time stamp.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/lang"
)

// xlsxValidation is the data validation for a column from row 2.
type xlsxValidation struct {
	Col    int    // column, 0-based
	List   string // reference to the allowed values, e.g. Listen!$A$2:$A$5; empty = whole number
	Min    int    // whole number: smallest value
	Max    int    // whole number: largest value, 0 = no upper limit
	Title  string // heading of the message on wrong input
	Prompt string // text of the message
}

// XlsxSheet is one sheet. Rows[0] is the header row if Header is set.
type XlsxSheet struct {
	Name   string
	Rows   [][]string
	Header bool         // first row bold and frozen when scrolling
	Grey   map[int]bool // rows (0-based) with grey background
	Wrap   map[int]bool // columns (0-based) with line wrapping
	// Kinds: columns (0-based) with numbers ("int") or dates
	// ("date"). Values that fit are written as a number or Excel date,
	// everything else as text. The header row stays text.
	Kinds    map[int]string
	Widths   []float64 // column widths in characters
	Valid    []xlsxValidation
	LastRow  int  // last row to which the data validation applies (default 1000)
	Selected bool // sheet visible on opening
}

// xlsxTime is the fixed time stamp of all parts, so that the file stays the
// same byte for byte for the same content.
var xlsxTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Cell formats in styles.xml (order of cellXfs)
const (
	xfNormal = 0
	xfHeader = 1
	xfGrey   = 2
	xfWrap   = 3
	xfGreyW  = 4
	xfDate   = 5 // date in the format of the file (numFmt 164, xlsxDateFormat)
	xfGreyD  = 6 // date, grey background
)

// excelEpoch is day 0 of the Excel date count (because of the leap year bug
// of 1900 it is 30.12.1899; valid for all days from March 1900).
var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

// excelDate returns the Excel day number for a date (YYYY-MM-DD or DD.MM.YYYY).
func excelDate(v string) (int, bool) {
	iso, ok := NormDate(v)
	if !ok {
		return 0, false
	}
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return 0, false
	}
	return int(t.Sub(excelEpoch).Hours() / 24), true
}

const xlsxStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<numFmts count="1"><numFmt numFmtId="164" formatCode="%s"/></numFmts>
<fonts count="2"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font><font><b/><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts>
<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFD9D9D9"/><bgColor indexed="64"/></patternFill></fill></fills>
<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="7">
<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>
<xf numFmtId="0" fontId="0" fillId="2" borderId="0" xfId="0" applyFill="1"/>
<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf>
<xf numFmtId="0" fontId="0" fillId="2" borderId="0" xfId="0" applyFill="1" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf>
<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
<xf numFmtId="164" fontId="0" fillId="2" borderId="0" xfId="0" applyNumberFormat="1" applyFill="1"/>
</cellXfs>
<cellStyles count="1"><cellStyle name="Standard" xfId="0" builtinId="0"/></cellStyles>
</styleSheet>
`

// colName returns the column letters for a 0-based index (0 → A, 26 → AA).
func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func xmlEsc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func sheetXML(sh XlsxSheet) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	b.WriteString(`<sheetViews><sheetView workbookViewId="0"`)
	if sh.Selected {
		b.WriteString(` tabSelected="1"`)
	}
	b.WriteString(`>`)
	if sh.Header {
		b.WriteString(`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>`)
	}
	b.WriteString(`</sheetView></sheetViews><sheetFormatPr defaultRowHeight="15"/>`)
	if len(sh.Widths) > 0 {
		b.WriteString(`<cols>`)
		for i, w := range sh.Widths {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%g" customWidth="1"/>`, i+1, i+1, w)
		}
		b.WriteString(`</cols>`)
	}
	b.WriteString(`<sheetData>`)
	for r, row := range sh.Rows {
		fmt.Fprintf(&b, `<row r="%d">`, r+1)
		for c, v := range row {
			st := xfNormal
			switch {
			case sh.Header && r == 0:
				st = xfHeader
			case sh.Grey[r] && sh.Wrap[c]:
				st = xfGreyW
			case sh.Grey[r]:
				st = xfGrey
			case sh.Wrap[c]:
				st = xfWrap
			}
			if v == "" && st == xfNormal {
				continue
			}
			ref := fmt.Sprintf("%s%d", colName(c), r+1)
			if v == "" {
				fmt.Fprintf(&b, `<c r="%s" s="%d"/>`, ref, st)
				continue
			}
			if !(sh.Header && r == 0) {
				switch sh.Kinds[c] {
				case "int":
					if n, err := strconv.Atoi(v); err == nil {
						fmt.Fprintf(&b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, st, n)
						continue
					}
				case "date":
					if n, ok := excelDate(v); ok {
						ds := xfDate
						if sh.Grey[r] {
							ds = xfGreyD
						}
						fmt.Fprintf(&b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, ds, n)
						continue
					}
				}
			}
			fmt.Fprintf(&b, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, st, xmlEsc(v))
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData>`)
	if len(sh.Valid) > 0 {
		last := sh.LastRow
		if last == 0 {
			last = 1000
		}
		fmt.Fprintf(&b, `<dataValidations count="%d">`, len(sh.Valid))
		for _, v := range sh.Valid {
			ref := fmt.Sprintf("%s2:%s%d", colName(v.Col), colName(v.Col), last)
			// Warning instead of a block: the import checks anyway and
			// recognises other spellings; Excel should forbid nothing for good.
			msg := fmt.Sprintf(`allowBlank="1" showErrorMessage="1" errorStyle="warning" errorTitle="%s" error="%s" sqref="%s"`,
				xmlEsc(v.Title), xmlEsc(v.Prompt), ref)
			switch {
			case v.List != "":
				fmt.Fprintf(&b, `<dataValidation type="list" %s><formula1>%s</formula1></dataValidation>`, msg, xmlEsc(v.List))
			case v.Max > 0:
				fmt.Fprintf(&b, `<dataValidation type="whole" operator="between" %s><formula1>%d</formula1><formula2>%d</formula2></dataValidation>`, msg, v.Min, v.Max)
			default:
				fmt.Fprintf(&b, `<dataValidation type="whole" operator="greaterThanOrEqual" %s><formula1>%d</formula1></dataValidation>`, msg, v.Min)
			}
		}
		b.WriteString(`</dataValidations>`)
	}
	b.WriteString(`<pageMargins left="0.7" right="0.7" top="0.79" bottom="0.79" header="0.3" footer="0.3"/>`)
	b.WriteString(`</worksheet>`)
	return b.String()
}

// xlsxDateFormat returns the Excel number format for a Go date layout (_meta.date
// of the language): 02.01.2006 becomes dd\.mm\.yyyy, 02/01/2006 becomes
// dd\/mm\/yyyy (fixed separator, not by the regional settings of Excel).
func xlsxDateFormat(layout string) string {
	var b strings.Builder
	for i := 0; i < len(layout); {
		switch {
		case strings.HasPrefix(layout[i:], "2006"):
			b.WriteString("yyyy")
			i += 4
		case strings.HasPrefix(layout[i:], "01"):
			b.WriteString("mm")
			i += 2
		case strings.HasPrefix(layout[i:], "02"):
			b.WriteString("dd")
			i += 2
		default:
			b.WriteByte('\\')
			b.WriteByte(layout[i])
			i++
		}
	}
	return b.String()
}

// WriteXLSX creates the file from the sheets in the given order, with
// dates as DD.MM.YYYY.
func WriteXLSX(sheets []XlsxSheet) ([]byte, error) {
	return writeXLSXDate(sheets, xlsxDateFormat("02.01.2006"))
}

// writeXLSXDate is like WriteXLSX, with dates in the Excel format dateFmt.
func writeXLSXDate(sheets []XlsxSheet, dateFmt string) ([]byte, error) {
	if len(sheets) == 0 {
		return nil, lang.NewError("err.xlsx.write_no_sheets")
	}
	var ct, wb, rels strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
`)
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<bookViews><workbookView/></bookViews><sheets>`)
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
`)
	active := 0
	names := map[string]bool{}
	for i, sh := range sheets {
		if sh.Name == "" || len([]rune(sh.Name)) > 31 || strings.ContainsAny(sh.Name, `[]:*?/\`) || names[strings.ToLower(sh.Name)] {
			return nil, lang.NewError("err.xlsx.write_sheet_name", "sheet", sh.Name)
		}
		names[strings.ToLower(sh.Name)] = true
		if sh.Selected {
			active = i
		}
		fmt.Fprintf(&ct, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+"\n", i+1)
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEsc(sh.Name), i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`+"\n", i+1, i+1)
	}
	ct.WriteString(`</Types>`)
	wbs := strings.Replace(wb.String(), `<workbookView/>`, fmt.Sprintf(`<workbookView activeTab="%d"/>`, active), 1) + `</sheets></workbook>`
	fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`+"\n", len(sheets)+1)
	rels.WriteString(`</Relationships>`)

	parts := []struct{ name, body string }{
		{"[Content_Types].xml", ct.String()},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`},
		{"xl/workbook.xml", wbs},
		{"xl/_rels/workbook.xml.rels", rels.String()},
		{"xl/styles.xml", fmt.Sprintf(xlsxStyles, dateFmt)},
	}
	for i, sh := range sheets {
		parts = append(parts, struct{ name, body string }{fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), sheetXML(sh)})
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: xlsxTime})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(p.body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
