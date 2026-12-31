package importer

// Limits for reading one import file: the memory and the time a file may cost
// follow the cells it really holds, never a number written in the file. A file
// beyond a limit is refused with a LimitError before anything large is
// allocated; the server answers it with 413.

import (
	"io"

	"github.com/sandbox-works/openeam/lang"
)

// colCap is where colIndex stops counting (far beyond any limit).
const colCap = 1 << 30

// readLimits are the limits of one file. Tests lower them through limits.
type readLimits struct {
	rows       int   // highest row number of a sheet (Excel: 1 048 576), rows of a CSV file
	cols       int   // highest column of a row (Excel: 16 384, column XFD)
	cells      int   // cells of the whole file; a gap in a row counts as cells
	rowSlots   int   // rows of the whole file; a gap between rows counts as rows
	parts      int   // entries of the ZIP archive of an Excel file
	styles     int   // cell formats of an Excel file (Excel itself allows 64 000)
	partBytes  int64 // unpacked size of one entry
	totalBytes int64 // unpacked size of all entries read
}

// limits are the limits of the program. 2 000 000 cells hold, for
// example, 80 000 rows with 25 columns. The sheets are read as a stream,
// so the unpacked size costs time, not memory; what is kept follows the
// cells (see SheetsSize).
var limits = readLimits{
	rows:       1 << 20,
	cols:       1 << 14,
	cells:      2_000_000,
	rowSlots:   2_000_000,
	parts:      4096,
	styles:     65536,
	partBytes:  256 << 20,
	totalBytes: 512 << 20,
}

// LimitError is a file beyond a read limit. Its text names the limit; the
// server answers it with 413.
type LimitError struct{ M lang.Msg }

// Error returns the text in the default language.
func (e *LimitError) Error() string { return e.M.In(lang.Default) }

// Message returns the text of the error as a message (lang.MsgError).
func (e *LimitError) Message() lang.Msg { return e.M }

func limitError(key string, kv ...any) error { return &LimitError{M: lang.NewMsg(key, kv...)} }

// budget counts what reading one file has used so far.
type budget struct {
	lim      readLimits
	unpacked int64
	cells    int
	rowSlots int
}

func newBudget() *budget { return &budget{lim: limits} }

// useCells takes n more cells; error when the file would hold too many.
func (b *budget) useCells(n int) error {
	if n > b.lim.cells-b.cells {
		return limitError("err.import.too_many_cells", "max", b.lim.cells)
	}
	b.cells += n
	return nil
}

// useRows takes n more rows (gaps included).
func (b *budget) useRows(n int) error {
	if n > b.lim.rowSlots-b.rowSlots {
		return limitError("err.import.too_many_rows", "max", b.lim.rowSlots)
	}
	b.rowSlots += n
	return nil
}

// tooLarge is the error for an entry or a file that unpacks to too much.
func (b *budget) tooLarge() error {
	return limitError("err.import.unpacked_too_large", "mb", b.lim.totalBytes>>20, "part_mb", b.lim.partBytes>>20)
}

// partReader reads one unpacked entry through io.LimitReader and fails,
// instead of cutting the entry short, as soon as the entry or the whole
// file is larger than allowed. over stays set, so that the caller reports
// the limit even if the XML decoder hides the error of the reader.
type partReader struct {
	r     io.Reader
	n     int64
	max   int64
	b     *budget
	over  bool
	limit error
}

func (b *budget) part(r io.Reader) *partReader {
	max := min(b.lim.partBytes, b.lim.totalBytes-b.unpacked)
	return &partReader{r: io.LimitReader(r, max+1), max: max, b: b}
}

func (p *partReader) Read(buf []byte) (int, error) {
	if p.over {
		return 0, p.limit
	}
	k, err := p.r.Read(buf)
	p.n += int64(k)
	p.b.unpacked += int64(k)
	if p.n > p.max {
		p.over, p.limit = true, p.b.tooLarge()
		return 0, p.limit
	}
	return k, err
}

// check returns the limit error if the entry was too large, otherwise err.
func (p *partReader) check(err error) error {
	if p.over {
		return p.limit
	}
	return err
}

// csvCheck counts the records and fields of a CSV file the way
// encoding/csv reads them with LazyQuotes (a quoted field may hold the
// delimiter and line breaks, "" is a quote, a quote elsewhere is a
// character; empty lines do not count), without allocating anything. It
// refuses the file before parsing if it has too many rows, a row with too
// many columns, or too many cells: encoding/csv would allocate every field
// of a record at once.
func csvCheck(data []byte, delim byte, b *budget) error {
	rows, cells := 0, 0
	fields, empty, start := 1, true, true
	end := func() error {
		if empty {
			fields, start = 1, true
			return nil
		}
		rows++
		cells += fields
		switch {
		case fields > b.lim.cols:
			return limitError("err.import.too_many_columns", "max", b.lim.cols)
		case rows > b.lim.rows:
			return limitError("err.import.too_many_rows", "max", b.lim.rows)
		case cells > b.lim.cells:
			return limitError("err.import.too_many_cells", "max", b.lim.cells)
		}
		fields, empty, start = 1, true, true
		return nil
	}
	for i, n := 0, len(data); i < n; i++ {
		c := data[i]
		switch {
		case c == '"' && start: // quoted field up to " before a delimiter, a line break or the end
			empty, start = false, false
			for i++; i < n; i++ {
				if data[i] != '"' {
					continue
				}
				if i+1 < n && data[i+1] == '"' {
					i++
					continue
				}
				if i+1 == n || data[i+1] == delim || data[i+1] == '\n' || data[i+1] == '\r' {
					break
				}
			}
		case c == delim:
			fields++
			empty, start = false, true
		case c == '\n':
			if err := end(); err != nil {
				return err
			}
		case c == '\r':
		default:
			empty, start = false, false
		}
		if fields > b.lim.cols { // stop early on one very long row
			return limitError("err.import.too_many_columns", "max", b.lim.cols)
		}
	}
	return end()
}

// SheetsSize estimates the memory that read sheets take: the text of the
// cells plus the overhead of each cell (string header, rounding of the
// allocation) and row (measured: about 34 MB kept for 1 000 000 short
// cells, estimated 43 MB).
func SheetsSize(sheets []Sheet) int64 {
	var n int64
	for _, sh := range sheets {
		n += int64(len(sh.Name)) + 24
		for _, row := range sh.Rows {
			n += 24
			for _, c := range row {
				n += int64(len(c)) + 32
			}
		}
	}
	return n
}
