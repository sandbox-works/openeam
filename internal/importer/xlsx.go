package importer

// Minimal reader for .xlsx files, using only the Go standard library
// (an xlsx file is a ZIP archive with XML files). Cell values are read
// as text; date cells are returned as YYYY-MM-DD.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// Sheet is one sheet of a file with its rows as text.
type Sheet struct {
	Name string
	Rows [][]string
}

type xText struct {
	T string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (x xText) String() string {
	if len(x.R) == 0 {
		return x.T
	}
	var b strings.Builder
	for _, r := range x.R {
		b.WriteString(r.T)
	}
	return b.String()
}

func readXLSX(data []byte) ([]Sheet, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, lang.WrapError(err, "err.xlsx.invalid")
	}
	b := newBudget()
	if len(zr.File) > b.lim.parts {
		return nil, limitError("err.xlsx.too_many_parts", "max", b.lim.parts)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	// decode streams one entry into fn; nothing of the entry is held as a
	// whole, and the entry may unpack to at most the limits of the budget
	decode := func(name string, fn func(d *xml.Decoder) error) error {
		f, ok := files[name]
		if !ok {
			return lang.NewError("err.xlsx.part_missing", "part", name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		pr := b.part(rc)
		return pr.check(fn(xml.NewDecoder(pr)))
	}
	missing := func(err error) bool {
		var me lang.MsgError
		return errors.As(err, &me) && me.Message().Key == "err.xlsx.part_missing"
	}

	// Shared strings, one <si> at a time; each one may fill a cell
	var shared []string
	err = decode("xl/sharedStrings.xml", func(d *xml.Decoder) error {
		return eachElement(d, "si", func(se xml.StartElement) error {
			var si xText
			if err := d.DecodeElement(&si, &se); err != nil {
				return err
			}
			if len(shared) >= b.lim.cells {
				return limitError("err.import.too_many_cells", "max", b.lim.cells)
			}
			shared = append(shared, si.String())
			return nil
		})
	})
	if err != nil && !missing(err) {
		return nil, err
	}

	// Formats: which cell formats are date formats? (position = format number)
	var dateXF []bool
	err = decode("xl/styles.xml", func(d *xml.Decoder) error {
		var st struct {
			NumFmts []struct {
				ID   int    `xml:"numFmtId,attr"`
				Code string `xml:"formatCode,attr"`
			} `xml:"numFmts>numFmt"`
			XFs []struct {
				NumFmtID int `xml:"numFmtId,attr"`
			} `xml:"cellXfs>xf"`
		}
		if err := d.Decode(&st); err != nil {
			return nil // as before: unreadable formats mean no dates
		}
		if len(st.XFs) > b.lim.styles || len(st.NumFmts) > b.lim.styles {
			return limitError("err.xlsx.too_many_styles", "max", b.lim.styles)
		}
		custom := map[int]string{}
		for _, nf := range st.NumFmts {
			custom[nf.ID] = nf.Code
		}
		dateXF = make([]bool, len(st.XFs))
		for i, xf := range st.XFs {
			if code, ok := custom[xf.NumFmtID]; ok {
				dateXF[i] = isDateCode(code)
			} else {
				dateXF[i] = isBuiltinDate(xf.NumFmtID)
			}
		}
		return nil
	})
	if err != nil && !missing(err) {
		return nil, err
	}

	// Workbook and relationships to the sheets
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := decode("xl/workbook.xml", func(d *xml.Decoder) error { return d.Decode(&wb) }); err != nil {
		return nil, err
	}
	if len(wb.Sheets) > b.lim.parts {
		return nil, limitError("err.xlsx.too_many_parts", "max", b.lim.parts)
	}
	targets := map[string]string{}
	var rels struct {
		R []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	err = decode("xl/_rels/workbook.xml.rels", func(d *xml.Decoder) error { return d.Decode(&rels) })
	if err != nil && !missing(err) {
		return nil, err
	}
	for _, r := range rels.R {
		t := r.Target
		if strings.HasPrefix(t, "/") {
			t = strings.TrimPrefix(t, "/")
		} else {
			t = path.Join("xl", t)
		}
		targets[r.ID] = t
	}

	var out []Sheet
	for i, s := range wb.Sheets {
		target := targets[s.RID]
		if target == "" {
			target = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
		var rows [][]string
		err := decode(target, func(d *xml.Decoder) (err error) {
			rows, err = parseSheet(d, shared, dateXF, b)
			return err
		})
		if missing(err) {
			return nil, err
		}
		if err != nil {
			return nil, lang.WrapError(err, "err.xlsx.sheet", "sheet", s.Name)
		}
		out = append(out, Sheet{Name: s.Name, Rows: rows})
	}
	if len(out) == 0 {
		return nil, lang.NewError("err.xlsx.no_sheet")
	}
	return out, nil
}

// eachElement calls fn for every start element with the local name name,
// at any depth; fn must consume the element (DecodeElement).
func eachElement(d *xml.Decoder, name string, fn func(xml.StartElement) error) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == name {
			if err := fn(se); err != nil {
				return err
			}
		}
	}
}

// xCell is one cell <c> of a sheet.
type xCell struct {
	Ref string `xml:"r,attr"`
	T   string `xml:"t,attr"`
	S   int    `xml:"s,attr"`
	V   string `xml:"v"`
	IS  xText  `xml:"is"`
}

// parseSheet reads the rows of a sheet one at a time. Row and column
// numbers are checked against the limits before anything is allocated;
// gaps between rows and inside a row count against the budget of the file.
func parseSheet(d *xml.Decoder, shared []string, dateXF []bool, b *budget) ([][]string, error) {
	var rows [][]string
	var line []string
	rowNum, ri, ci := 0, 0, 0
	inRow := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				inRow, ci, line = true, 0, []string{}
				ri++
				rowNum = ri
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						n, err := strconv.Atoi(strings.TrimSpace(a.Value))
						if err != nil || n < 1 || n > b.lim.rows {
							return nil, limitError("err.xlsx.row_number", "row", a.Value, "max", b.lim.rows)
						}
						rowNum = n
					}
				}
			case "c":
				if !inRow {
					continue
				}
				var c xCell
				if err := d.DecodeElement(&c, &t); err != nil {
					return nil, err
				}
				col := ci
				if c.Ref != "" {
					if col = colIndex(c.Ref); col >= b.lim.cols {
						return nil, limitError("err.import.too_many_columns", "max", b.lim.cols)
					} else if col < 0 {
						col = ci
					}
				}
				if col >= b.lim.cols {
					return nil, limitError("err.import.too_many_columns", "max", b.lim.cols)
				}
				if grow := col + 1 - len(line); grow > 0 {
					if err := b.useCells(grow); err != nil {
						return nil, err
					}
					line = append(line, make([]string, grow)...)
				}
				isDate := c.S >= 0 && c.S < len(dateXF) && dateXF[c.S]
				line[col] = cellText(c.T, c.V, c.IS.String(), isDate, shared)
				ci++
			}
		case xml.EndElement:
			if t.Name.Local != "row" || !inRow {
				continue
			}
			inRow = false
			if grow := rowNum - len(rows); grow > 0 {
				if err := b.useRows(grow); err != nil {
					return nil, err
				}
				rows = append(rows, make([][]string, grow)...)
			}
			rows[rowNum-1] = line
			ri = rowNum
		}
	}
	// remove empty rows at the end
	for len(rows) > 0 && rowEmpty(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}
	return rows, nil
}

func cellText(t, v, inline string, isDate bool, shared []string) string {
	switch t {
	case "s":
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n < len(shared) {
			return model.Trim(shared[n])
		}
		return ""
	case "inlineStr":
		return model.Trim(inline)
	case "b":
		if strings.TrimSpace(v) == "1" {
			return "ja"
		}
		return "nein"
	case "str", "e":
		return model.Trim(v)
	case "d":
		return model.Trim(strings.SplitN(v, "T", 2)[0])
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	if isDate {
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		d := base.Add(time.Duration(f * 24 * float64(time.Hour)))
		if f == float64(int64(f)) {
			return d.Format("2006-01-02")
		}
		return d.Format("2006-01-02 15:04")
	}
	if f == float64(int64(f)) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// colIndex returns the column of a cell reference ("AB7" = 27), -1 without
// letters. Very long references stop at colCap, so that the number cannot
// overflow; the caller refuses such a column.
func colIndex(ref string) int {
	n := 0
	i := 0
	for ; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			n = n*26 + int(c-'A') + 1
		} else if c >= 'a' && c <= 'z' {
			n = n*26 + int(c-'a') + 1
		} else {
			break
		}
		n = min(n, colCap)
	}
	if i == 0 {
		return -1
	}
	return n - 1
}

func isBuiltinDate(id int) bool {
	switch {
	case id >= 14 && id <= 22, id >= 27 && id <= 36, id >= 45 && id <= 47, id >= 50 && id <= 58:
		return true
	}
	return false
}

func isDateCode(code string) bool {
	var b strings.Builder
	inQuote, inBracket := false, false
	for _, r := range code {
		switch {
		case r == '"':
			inQuote = !inQuote
		case inQuote:
		case r == '[':
			inBracket = true
		case r == ']':
			inBracket = false
		case inBracket:
		default:
			b.WriteRune(r)
		}
	}
	return strings.ContainsAny(strings.ToLower(b.String()), "ymd")
}

func rowEmpty(row []string) bool {
	for _, c := range row {
		if model.Trim(c) != "" {
			return false
		}
	}
	return true
}
