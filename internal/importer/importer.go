// Package importer reads Excel and CSV files, suggests the column mapping and
// imports elements and relations with checks and warnings; it also writes the
// import templates. It sits in the layer importer, above accounts and below
// maintenance and server.
package importer

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Reading files (Excel and CSV)
// ---------------------------------------------------------------------------

// ReadCSV reads a CSV file (with or without BOM, UTF-8 or Latin-1) and guesses the delimiter.
func ReadCSV(data []byte) ([][]string, error) {
	recs, _, err := ReadCSVLines(data)
	return recs, err
}

// ReadCSVLines is ReadCSV with the line in the file where each record starts
// (counted from 1): empty lines are skipped and a quoted value may span lines,
// so the index of a record is not its line (bulk creation of accounts names
// lines).
func ReadCSVLines(data []byte) ([][]string, []int, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) { // older Excel exports: Windows-1252 or Latin-1
		var u bytes.Buffer
		u.Grow(len(data) + len(data)/2)
		for _, b := range data {
			u.WriteRune(rune(b))
		}
		data = u.Bytes()
	}
	first := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		first = data[:i]
	}
	delim, best := ';', -1
	for _, d := range []rune{';', ',', '\t'} {
		if n := bytes.Count(first, []byte(string(d))); n > best {
			delim, best = d, n
		}
	}
	if err := csvCheck(data, byte(delim), newBudget()); err != nil {
		return nil, nil, err
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var recs [][]string
	var lines []int
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, lang.WrapError(err, "err.import.csv_unreadable")
		}
		line, _ := r.FieldPos(0)
		for i := range rec {
			rec[i] = model.Trim(rec[i])
		}
		recs, lines = append(recs, rec), append(lines, line)
	}
	for len(recs) > 0 && rowEmpty(recs[len(recs)-1]) {
		recs, lines = recs[:len(recs)-1], lines[:len(lines)-1]
	}
	return recs, lines, nil
}

// ReadSheets reads the sheets of an Excel file or a CSV file (as one sheet "CSV").
func ReadSheets(filename string, data []byte) ([]Sheet, error) {
	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".xlsx"), strings.HasSuffix(lower, ".xlsm"):
		return readXLSX(data)
	case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".txt"):
		rows, err := ReadCSV(data)
		if err != nil {
			return nil, err
		}
		return []Sheet{{Name: "CSV", Rows: rows}}, nil
	}
	return nil, lang.NewError("err.import.file_type")
}

// ---------------------------------------------------------------------------
// Import request and result
// ---------------------------------------------------------------------------

// Request is an import request for one sheet.
type Request struct {
	UploadID  string            `json:"uploadId"`
	Sheet     string            `json:"sheet"`
	Target    string            `json:"target"` // type ID, "update" or "relations"
	KeyColumn string            `json:"keyColumn"`
	Mapping   map[string]string `json:"mapping"` // column heading -> attribute
	Source    string            `json:"source"`
	Priority  int               `json:"priority"`
	// Atomic: "all or nothing". If a row has an error, nothing is stored when
	// applying (see AtomicFailed).
	Atomic bool   `json:"atomic"`
	By     string `json:"-"` // account ID of who imports (set by the server)
	// MayDecide: the importing account may set the portfolio decision. Set by
	// the server from the right portfolio_decide; false leaves the decision
	// out, with a note at the row.
	MayDecide bool   `json:"-"`
	File      string `json:"-"` // file name, only for messages (for CSV instead of the sheet)
	// Rejected: keys whose row was rejected in an earlier sheet of the same
	// import, with the place („Zeile 7 im Blatt …“). Only for the message on
	// relations to these elements.
	Rejected map[string]lang.Msg `json:"-"`
	// Lang: language of the messages in the result (set by the server; empty:
	// German).
	Lang string `json:"-"`
}

// RowResult is the result of one imported row.
type RowResult struct {
	Row     int      `json:"row"`
	Key     string   `json:"key"`
	Status  string   `json:"status"` // new, changed, unchanged, error
	Message string   `json:"message,omitempty"`
	Changes []string `json:"changes"` // "field: old → new" with keys (for programs)
	// ChangesText: the same changes for humans, with display texts of field
	// and value (the UI shows only these)
	ChangesText []string `json:"changesText"`
	// Notes: values of this row that were left out although the row itself is
	// applied (a field the importing account may not set)
	Notes []string `json:"notes"`
}

// ConflictInfo describes a conflict at a field touched by the import.
type ConflictInfo struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"` // display text: name of the element or "relation type: from → to"
	Attr   string            `json:"attr"`
	Winner model.ValueView   `json:"winner"`
	Others []model.ValueView `json:"others"`
	// For humans: field, resolved and differing values with display texts of
	// value and source („9.9 (manuell, Priorität 90)“)
	AttrLabel  string   `json:"attrLabel"`
	WinnerText string   `json:"winnerText"`
	OthersText []string `json:"othersText"`
}

// changeText returns a change of a resolved value for humans.
func changeText(lng, attr, before, after string) string {
	return ChangeMsg(attr, before, after).In(lng)
}

// ChangeMsg returns a change of a resolved value as a message.
func ChangeMsg(attr, before, after string) lang.Msg {
	return lang.NewMsg("fmt.change", "field", model.FieldArg(attr), "before", dashArg(attr, before), "after", dashArg(attr, after))
}

// dashArg returns the display text of a value, empty as „–“.
func dashArg(attr, v string) lang.Arg {
	if v == "" {
		return lang.ArgOf(lang.NewMsg("fmt.none"))
	}
	return model.ValueArg(attr, v)
}

// shownSourceValue returns a value with source and priority for humans.
func shownSourceValue(lng, attr string, v model.ValueView) string {
	val := model.ValueArg(attr, v.V)
	if v.V == "" {
		val = lang.ArgOf(lang.NewMsg("fmt.empty"))
	}
	return lang.Tr(lng, "fmt.source_value", "value", val, "source", model.SourceArg(v.Source), "priority", v.Prio)
}

// ConflictAt returns the conflict at a touched field, otherwise nil. The only
// place that describes conflicts for import and /api/v1.
func ConflictAt(tx store.DataTx, lng string, prio map[string]int, t Touch) (*ConflictInfo, error) {
	var m map[string][]model.Value
	name := ""
	if t.Rel {
		rl, err := tx.Relation(t.Key)
		if err != nil || rl == nil {
			return nil, err
		}
		from, err := store.NameOf(tx, prio, rl.From)
		if err != nil {
			return nil, err
		}
		to, err := store.NameOf(tx, prio, rl.To)
		if err != nil {
			return nil, err
		}
		m = rl.Attrs
		name = lang.Tr(lng, "fmt.relation_name", "relation", model.RelArg(rl.Type), "from", from, "to", to)
	} else {
		el, err := tx.Element(t.Key)
		if err != nil || el == nil {
			return nil, err
		}
		if name, err = store.NameOf(tx, prio, t.Key); err != nil {
			return nil, err
		}
		m = el.Attrs
	}
	w, alt, ok := model.Resolve(prio, m[t.Attr])
	if !ok || len(alt) == 0 {
		return nil, nil
	}
	c := &ConflictInfo{Key: t.Key, Name: name, Attr: t.Attr, Winner: w, Others: alt,
		AttrLabel: lang.FieldLabel(lng, t.Attr), WinnerText: shownSourceValue(lng, t.Attr, w), OthersText: []string{}}
	for _, o := range alt {
		c.OthersText = append(c.OthersText, shownSourceValue(lng, t.Attr, o))
	}
	return c, nil
}

// Result is the result of importing one sheet.
type Result struct {
	Rows      int            `json:"rows"`
	New       int            `json:"new"`
	Changed   int            `json:"changed"`
	Unchanged int            `json:"unchanged"`
	Errors    int            `json:"errors"`
	Details   []RowResult    `json:"details"`
	Conflicts []ConflictInfo `json:"conflicts"`
	Truncated bool           `json:"truncated"`
	Warnings  []string       `json:"warnings"` // suspected wrong type or wrong order (importcheck.go)
	rejected  map[string]int // key -> row, rejected element rows (not truncated like Details)
	samples   []string       // sample keys (warning c, first in Warnings)
}

// sheetPlace returns the place for messages, „im Blatt „…““ or for CSV „in der Datei“.
func sheetPlace(sheet string) lang.Msg {
	if sheet == "" || sheet == "CSV" {
		return lang.NewMsg("place.in_file")
	}
	return lang.NewMsg("place.in_sheet", "sheet", sheet)
}

// RowPlace returns „Zeile 7 im Blatt „…““.
func RowPlace(row int, sheet string) lang.Msg {
	return lang.NewMsg("place.row", "row", row, "place", sheetPlace(sheet))
}

// NoteRejected records the rejected keys of a sheet in into, so that a later
// relation sheet of the same import can name them.
func NoteRejected(into map[string]lang.Msg, sheet string, res Result) {
	for k, row := range res.rejected {
		if _, ok := into[k]; !ok {
			into[k] = RowPlace(row, sheet)
		}
	}
}

// AtomicFailed returns the message when "all or nothing" applies nothing
// because of rows with errors.
func AtomicFailed(errors int) error {
	return lang.NewError("err.import.atomic_failed", "n", errors)
}

const maxDetails = 400

// Normalize makes lists always present, even if empty (UI and /api/v1).
func (r *Result) Normalize() {
	if r.Details == nil {
		r.Details = []RowResult{}
	}
	if r.Conflicts == nil {
		r.Conflicts = []ConflictInfo{}
	}
	if r.Warnings == nil {
		r.Warnings = []string{}
	}
	for i := range r.Details {
		if r.Details[i].ChangesText == nil {
			r.Details[i].ChangesText = []string{}
		}
		if r.Details[i].Notes == nil {
			r.Details[i].Notes = []string{}
		}
		if r.Details[i].Changes == nil {
			r.Details[i].Changes = []string{}
		}
	}
	for i := range r.Conflicts {
		if r.Conflicts[i].Others == nil {
			r.Conflicts[i].Others = []model.ValueView{}
		}
	}
}

func (r *Result) add(rr RowResult) {
	switch rr.Status {
	case model.WriteNew:
		r.New++
	case model.WriteChanged:
		r.Changed++
	case model.WriteUnchanged:
		r.Unchanged++
	case model.WriteError:
		r.Errors++
	}
	if len(r.Details) < maxDetails {
		r.Details = append(r.Details, rr)
	} else {
		r.Truncated = true
	}
}

// SetValue stores the value of a source with the account that writes it
// (by). If the value is unchanged, time and account of the first
// delivery stay. It returns whether anything changed.
// via: viaDelivery for deliveries through the API, otherwise "".
func SetValue(m map[string][]model.Value, attr, src, v, by, via string, now time.Time) bool {
	vals := m[attr]
	for i := range vals {
		if vals[i].Source == src {
			if vals[i].V == v {
				return false
			}
			vals[i].V, vals[i].At, vals[i].By, vals[i].Via = v, now, by, via
			return true
		}
	}
	m[attr] = append(vals, model.Value{Source: src, V: v, At: now, By: by, Via: via})
	return true
}

// ---------------------------------------------------------------------------
// Checking and normalising single values
// ---------------------------------------------------------------------------

// NormDate recognises a date in the accepted formats and returns it as YYYY-MM-DD.
func NormDate(s string) (string, bool) {
	// DD/MM/YYYY as in en-GB (never month first); recognised in every language.
	for _, l := range []string{"2006-01-02", "02.01.2006", "2.1.2006", "02/01/2006", "2/1/2006", "2006-01-02 15:04", "2006-01-02T15:04:05", "02.01.2006 15:04", "02/01/2006 15:04"} {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

// IntRange returns the limits for number fields (hi 0 = no upper limit, lo 0 =
// no lower limit). The only place; the import templates use it for their
// data validation (templates.go) and /api/state for the number fields of the UI.
func IntRange(name string) (lo, hi int) {
	switch name {
	case model.AttrMaturity:
		return 1, 5
	case model.AttrBusinessValue, model.AttrTechnicalQuality:
		return 1, 4 // no middle: 1 and 2 low, 3 and 4 high
	case model.AttrHierarchyLevel:
		return 1, 0
	}
	return 0, 0
}

// valueError is a rejected value. Error() gives the message for manual
// maintenance and delivery („Kritikalität: unbekannter Wert …“); for a file
// import cellError builds the message with sheet, row and column.
type valueError struct {
	Field   lang.Arg   // display text of the field (for /api/v1 the key)
	M       lang.Msg   // what is wrong, with the value found
	Allowed []lang.Arg // allowed values, only for selection fields
}

func (e *valueError) Error() string { return e.Message().In(lang.Default) }
func (e *valueError) Message() lang.Msg {
	return lang.NewMsg("err.value.at_field", "field", e.Field, "problem", e.problem())
}

// problem returns what is wrong, for selection fields with the allowed values.
func (e *valueError) problem() lang.Msg {
	if len(e.Allowed) == 0 {
		return e.M
	}
	return lang.NewMsg("err.value.allowed", "problem", e.M, "allowed", lang.JoinArg(e.Allowed))
}

// LabelsOf returns the display texts of the names as values, for example for
// "allowed: …" in messages to humans.
func LabelsOf(names []string, textKey func(string) string) []lang.Arg {
	out := make([]lang.Arg, len(names))
	for i, n := range names {
		out[i] = lang.ArgOf(lang.NewMsg(textKey(n)))
	}
	return out
}

// KeysOf returns names as values, unchanged (keys for /api/v1).
func KeysOf(names []string) []lang.Arg {
	out := make([]lang.Arg, len(names))
	for i, n := range names {
		out[i] = lang.Arg{V: n}
	}
	return out
}

// NormValue checks and normalises a value from import or manual maintenance.
// Selection values are recognised in all languages, as keys and regardless of
// upper and lower case and spaces; it returns the key. Messages name the
// display texts.
func NormValue(a *model.AttrDef, raw string) (string, error) { return normValueAs(a, raw, false) }

// NormValueKey is like NormValue for the API /api/v1: selection values only as
// keys; messages name the field and the allowed values as keys.
func NormValueKey(a *model.AttrDef, raw string) (string, error) { return normValueAs(a, raw, true) }

func normValueAs(a *model.AttrDef, raw string, keysOnly bool) (string, error) {
	v := model.Trim(raw)
	attr := model.FieldArg(a.Name)
	if keysOnly {
		attr = lang.Arg{V: a.Name}
	}
	bad := func(key string, kv ...any) error {
		return &valueError{Field: attr, M: lang.NewMsg(key, kv...)}
	}
	switch a.Kind {
	case "date":
		d, ok := NormDate(v)
		if !ok {
			return "", bad("err.value.date", "value", v)
		}
		return d, nil
	case "int":
		f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil || f != float64(int(f)) {
			return "", bad("err.value.int", "value", v)
		}
		n := int(f)
		lo, hi := IntRange(a.Name)
		if hi > 0 && (n < lo || n > hi) {
			return "", bad("err.value.range", "value", n, "min", lo, "max", hi)
		}
		if hi == 0 && lo > 0 && n < lo {
			return "", bad("err.value.min", "value", n, "min", lo)
		}
		return strconv.Itoa(n), nil
	case "enum":
		if keysOnly {
			if slices.Contains(a.Enum, v) {
				return v, nil
			}
			return "", &valueError{Field: attr, M: lang.NewMsg("err.value.unknown", "value", v), Allowed: KeysOf(a.Enum)}
		}
		if e, ok := lang.Recognize(a.Enum, lang.EnumKeyOf(a.Name), v); ok {
			return e, nil
		}
		return "", &valueError{Field: attr, M: lang.NewMsg("err.value.unknown", "value", v), Allowed: LabelsOf(a.Enum, lang.EnumKeyOf(a.Name))}
	}
	return v, nil
}

// filePlace returns „Blatt „Anwendungssysteme““ or for CSV „Datei „liste.csv““.
func filePlace(req Request) lang.Msg {
	if req.Sheet == "" || req.Sheet == "CSV" {
		if req.File != "" {
			return lang.NewMsg("place.file_named", "file", req.File)
		}
		return lang.NewMsg("place.file")
	}
	return lang.NewMsg("place.sheet", "sheet", req.Sheet)
}

// cellError returns the message on a cell in a file import with sheet or file,
// row, column name from the file (and field, if named differently), the value
// found and, for selection fields, the allowed values.
func cellError(req Request, row int, col string, err error) string {
	where := lang.NewMsg("place.cell", "place", filePlace(req), "row", row, "column", col)
	var ve *valueError
	if !errors.As(err, &ve) {
		return lang.Tr(req.Lang, "err.import.cell", "where", where, "problem", err)
	}
	if !strings.EqualFold(col, ve.Field.In(req.Lang)) {
		where = lang.NewMsg("place.cell_field", "where", where, "field", ve.Field)
	}
	return lang.Tr(req.Lang, "err.import.cell", "where", where, "problem", ve.problem())
}

// ---------------------------------------------------------------------------
// Suggestion for the column mapping: saved mapping or
// same heading
// ---------------------------------------------------------------------------

// MappingKey returns the key under which the mapping for a target and header row is saved.
func MappingKey(target string, headers []string) string {
	return target + "|" + strings.Join(headers, "\x1f")
}

// MappingSuggestion is the suggested column mapping and key column.
type MappingSuggestion struct {
	Mapping   map[string]string `json:"mapping"`
	KeyColumn string            `json:"keyColumn"`
	Saved     bool              `json:"saved"`
}

// ColKey is the name of the key column (display text import.column.key).
const ColKey = "key"

// Suggest suggests the mapping: saved mapping, template header row or matching headings.
func Suggest(tx store.DataTx, target string, headers []string) (MappingSuggestion, error) {
	m, err := tx.Mapping(MappingKey(target, headers))
	if err != nil {
		return MappingSuggestion{}, err
	}
	saved := m != nil
	if m == nil {
		m = TemplateMapping(target, headers) // header row of an import template
	}
	if m != nil {
		sg := MappingSuggestion{Mapping: map[string]string{}, Saved: saved}
		for k, v := range m {
			if k == "\x00key" {
				sg.KeyColumn = v
			} else {
				sg.Mapping[k] = v
			}
		}
		return sg, nil
	}
	sg := MappingSuggestion{Mapping: map[string]string{}}
	var allowed []string
	for _, t := range model.ImportTargets(lang.Default) {
		if t.ID == target {
			allowed = t.Attrs
		}
	}
	textKey := lang.AttrKey
	if target == model.TargetRelations {
		textKey = model.RelFieldKey
	}
	for _, h := range headers {
		if a, ok := lang.Recognize(allowed, textKey, h); ok {
			sg.Mapping[h] = a
		}
		if _, ok := lang.Recognize([]string{ColKey}, func(string) string { return "import.column." + ColKey }, h); ok &&
			target != model.TargetRelations && sg.KeyColumn == "" {
			sg.KeyColumn = h
		}
	}
	if sg.KeyColumn == "" && target != model.TargetRelations && len(headers) > 0 {
		sg.KeyColumn = headers[0]
	}
	delete(sg.Mapping, sg.KeyColumn)
	return sg, nil
}

// ---------------------------------------------------------------------------
// Running the import. Runs inside a transaction: when applying in
// Repository.Update, for the preview in Repository.Preview.
// ---------------------------------------------------------------------------

// Touch is a field of an element or relation touched by an import or delivery.
type Touch struct {
	Rel  bool
	Key  string
	Attr string
}

// unknownEnd returns the message for a relation end that does not exist. If
// the element's row was rejected in the same import, it names the place.
func unknownEnd(req Request, key string) string {
	if where, ok := req.Rejected[key]; ok {
		return lang.Tr(req.Lang, "err.import.end_rejected", "key", key, "where", where)
	}
	return lang.Tr(req.Lang, "err.import.end_unknown", "key", key)
}

// Apply imports the rows of one sheet according to req.
func Apply(tx store.DataTx, req Request, rows [][]string, now time.Time) (Result, error) {
	var res Result
	if len(rows) == 0 {
		return res, lang.NewError("err.import.sheet_empty")
	}
	if model.Trim(req.Source) == "" {
		return res, lang.NewError("err.import.source_name_missing")
	}
	if model.IsManualSource(req.Source) {
		return res, lang.NewError("err.import.source_reserved", "source", model.SourceArg(model.ManualSource))
	}
	if req.Priority < 1 || req.Priority > 100 {
		return res, lang.NewError("err.import.priority_range")
	}
	if err := tx.SetSource(req.Source, req.Priority); err != nil {
		return res, err
	}
	prio, err := tx.Sources()
	if err != nil {
		return res, err
	}

	headers := make([]string, len(rows[0]))
	idx := map[string]int{}
	for i, h := range rows[0] {
		headers[i] = model.Trim(h)
		if _, dup := idx[headers[i]]; !dup && headers[i] != "" {
			idx[headers[i]] = i
		}
	}
	cell := func(row []string, col string) string {
		if i, ok := idx[col]; ok && i < len(row) {
			return model.Trim(row[i])
		}
		return ""
	}
	var touched []Touch

	if req.Target == model.TargetRelations {
		field := map[string]string{} // field -> column heading
		for _, h := range headers {
			if a := req.Mapping[h]; a != "" {
				field[a] = h
			}
		}
		for _, f := range model.RelFields {
			if field[f] == "" {
				return res, lang.NewError("err.import.relation_column", "column", lang.ArgOf(lang.NewMsg(model.RelFieldKey(f))))
			}
		}
		var ends []string
		for i := 1; i < len(rows); i++ {
			if !rowEmpty(rows[i]) {
				ends = append(ends, cell(rows[i], field[model.RelFieldFrom]), cell(rows[i], field[model.RelFieldTo]))
			}
		}
		if w, err := orderWarning(tx, req, ends); err != nil {
			return res, err
		} else if w != "" {
			res.Warnings = append(res.Warnings, w)
		}
		for i := 1; i < len(rows); i++ {
			row := rows[i]
			if rowEmpty(row) {
				continue
			}
			res.Rows++
			typ, from, to := cell(row, field[model.RelFieldType]), cell(row, field[model.RelFieldFrom]), cell(row, field[model.RelFieldTo])
			rr := RowResult{Row: i + 1, Key: from + " → " + to}
			fail := func(msg string) { rr.Status, rr.Message = model.WriteError, msg; res.add(rr) }
			fe, err := tx.Element(from)
			if err != nil {
				return res, err
			}
			te, err := tx.Element(to)
			if err != nil {
				return res, err
			}
			switch {
			case typ == "" || from == "" || to == "":
				fail(lang.Tr(req.Lang, "err.import.relation_incomplete"))
				continue
			case fe == nil:
				fail(unknownEnd(req, from))
				continue
			case te == nil:
				fail(unknownEnd(req, to))
				continue
			}
			canon, ok := lang.Recognize(model.RelTypeNames(), lang.RelKey, typ)
			if !ok {
				fail(cellError(req, i+1, field[model.RelFieldType], &valueError{Field: lang.ArgOf(lang.NewMsg(model.RelFieldKey(model.RelFieldType))),
					M: lang.NewMsg("err.value.unknown", "value", typ), Allowed: LabelsOf(model.RelTypeNames(), lang.RelKey)}))
				continue
			}
			if _, ok := model.RelTypeOK(canon, fe.Type, te.Type); !ok {
				fail(model.RelNotAllowed("err.import.relation_not_allowed", model.RelArg(canon), fe.Type, te.Type).In(req.Lang))
				continue
			}
			vals := map[string]string{}
			var errs []string
			for _, ad := range model.RelAttrs {
				col, ok := field[ad.Name]
				if !ok {
					continue
				}
				if v := cell(row, col); v != "" {
					nv, err := NormValue(&ad, v)
					if err != nil {
						errs = append(errs, cellError(req, i+1, col, err))
						continue
					}
					vals[ad.Name] = nv
				}
			}
			if len(errs) > 0 {
				fail(strings.Join(errs, lang.Tr(req.Lang, "fmt.join.errors")))
				continue
			}
			id := canon + "|" + from + "|" + to
			rel, err := tx.Relation(id)
			if err != nil {
				return res, err
			}
			isNew := rel == nil
			nTouched := len(touched)
			if isNew {
				rel = &model.Relation{ID: id, Type: canon, From: from, To: to, Attrs: map[string][]model.Value{}, CreatedBySource: req.Source}
			}
			var changes, texts []string
			changed := isNew
			for _, ad := range model.RelAttrs {
				v, ok := vals[ad.Name]
				if !ok {
					continue
				}
				before := model.ResolvedV(prio, rel.Attrs, ad.Name)
				SetValue(rel.Attrs, ad.Name, req.Source, v, req.By, "", now)
				touched = append(touched, Touch{true, id, ad.Name})
				if after := model.ResolvedV(prio, rel.Attrs, ad.Name); after != before && !isNew {
					changed = true
					changes = append(changes, fmt.Sprintf("%s: %s → %s", ad.Name, OrDash(before), after))
					texts = append(texts, changeText(req.Lang, ad.Name, before, after))
				}
			}
			if err := tx.PutRelation(rel); err != nil {
				var ring *model.RingError
				if !errors.As(err, &ring) {
					return res, err
				}
				touched = touched[:nTouched] // nothing stored
				fail(ring.Message().In(req.Lang))
				continue
			}
			rr.Changes, rr.ChangesText = changes, texts
			switch {
			case isNew:
				rr.Status = model.WriteNew
			case changed:
				rr.Status = model.WriteChanged
			default:
				rr.Status = model.WriteUnchanged
			}
			res.add(rr)
		}
	} else {
		if _, ok := idx[req.KeyColumn]; !ok {
			return res, lang.NewError("err.import.key_column_missing", "column", req.KeyColumn)
		}
		if req.Target != model.TargetUpdate && model.TypeByID(req.Target) == nil {
			return res, lang.NewError("err.import.type_unknown", "type", req.Target)
		}
		n, err := tx.ElementCount()
		if err != nil {
			return res, err
		}
		if req.Target == model.TargetUpdate && n == 0 {
			return res, lang.NewError("err.import.update_empty")
		}
		if req.Target != model.TargetUpdate {
			var keys []string
			for i := 1; i < len(rows); i++ {
				if k := cell(rows[i], req.KeyColumn); k != "" && !rowEmpty(rows[i]) {
					keys = append(keys, k)
				}
			}
			if res.Warnings, res.samples, err = importWarnings(tx, req, headers, keys, n == 0); err != nil {
				return res, err
			}
		}
		leftOut := 0 // rows with a note; the details end after maxDetails rows
		for i := 1; i < len(rows); i++ {
			row := rows[i]
			if rowEmpty(row) {
				continue
			}
			res.Rows++
			key := cell(row, req.KeyColumn)
			rr := RowResult{Row: i + 1, Key: key}
			fail := func(msg string) {
				rr.Status, rr.Message = model.WriteError, msg
				res.add(rr)
				if key != "" {
					if res.rejected == nil {
						res.rejected = map[string]int{}
					}
					if _, ok := res.rejected[key]; !ok {
						res.rejected[key] = rr.Row
					}
				}
			}
			if key == "" {
				fail(lang.Tr(req.Lang, "err.import.key_missing"))
				continue
			}
			ex, err := tx.Element(key)
			if err != nil {
				return res, err
			}
			typ := req.Target
			switch {
			case req.Target == model.TargetUpdate && ex == nil:
				fail(lang.Tr(req.Lang, "err.import.key_unknown"))
				continue
			case req.Target == model.TargetUpdate:
				typ = ex.Type
			case ex != nil && ex.Type != typ:
				fail(lang.Tr(req.Lang, "err.import.key_other_type", "type", model.TypeArg(ex.Type)))
				continue
			}
			td := model.TypeByID(typ)
			vals := map[string]string{}
			var errs, notes []string
			for _, h := range headers {
				attr := req.Mapping[h]
				if attr == "" || h == req.KeyColumn {
					continue
				}
				raw := cell(row, h)
				if raw == "" {
					continue
				}
				ad := td.Attr(attr)
				if ad == nil {
					errs = append(errs, lang.Tr(req.Lang, "err.import.attr_not_at_type", "attr", attr, "type", model.TypeArg(td.ID)))
					continue
				}
				if accounts.FieldRight(attr) != "" && !req.MayDecide {
					// never stored; a note only if the file differs from the
					// value in effect, so that a re-imported export stays quiet
					shown := lang.QuoteArg(raw)
					if v, err := NormValue(ad, raw); err == nil {
						if ex != nil && model.ResolvedV(prio, ex.Attrs, attr) == v {
							continue
						}
						shown = lang.QuoteArg(model.ValueArg(attr, v))
					}
					notes = append(notes, lang.Tr(req.Lang, "import.note.field_left_out", "field", model.AttrArg(attr), "value", shown))
					continue
				}
				v, err := NormValue(ad, raw)
				if err != nil {
					errs = append(errs, cellError(req, i+1, h, err))
					continue
				}
				vals[attr] = v
			}
			if len(errs) > 0 {
				fail(strings.Join(errs, lang.Tr(req.Lang, "fmt.join.errors")))
				continue
			}
			if ex == nil && vals[model.AttrName] == "" {
				fail(lang.Tr(req.Lang, "err.import.name_missing"))
				continue
			}
			isNew := ex == nil
			if isNew {
				ex = &model.Element{Key: key, Type: typ, Attrs: map[string][]model.Value{}}
			}
			changed := false
			var changes, texts []string
			nTouched := len(touched)
			for _, ad := range td.Attrs {
				v, ok := vals[ad.Name]
				if !ok {
					continue
				}
				before := model.ResolvedV(prio, ex.Attrs, ad.Name)
				SetValue(ex.Attrs, ad.Name, req.Source, v, req.By, "", now)
				touched = append(touched, Touch{false, key, ad.Name})
				if after := model.ResolvedV(prio, ex.Attrs, ad.Name); after != before && !isNew {
					changed = true
					changes = append(changes, fmt.Sprintf("%s: %s → %s", ad.Name, OrDash(before), after))
					texts = append(texts, changeText(req.Lang, ad.Name, before, after))
				}
			}
			if err := tx.PutElement(ex); err != nil {
				var de *model.DatesError
				if !errors.As(err, &de) {
					return res, err
				}
				touched = touched[:nTouched] // nothing stored
				fail(de.Message().In(req.Lang))
				continue
			}
			rr.Changes, rr.ChangesText, rr.Notes = changes, texts, notes
			if len(notes) > 0 {
				leftOut++
			}
			switch {
			case isNew:
				rr.Status = model.WriteNew
			case changed:
				rr.Status = model.WriteChanged
			default:
				rr.Status = model.WriteUnchanged
			}
			res.add(rr)
		}
		if leftOut > 0 {
			res.Warnings = append(res.Warnings, lang.Tr(req.Lang, "import.warn.decision_left_out", "field", model.AttrArg(model.AttrPortfolioDecision), "n", leftOut))
		}
	}

	// Conflicts: attributes this delivery has touched and for which several
	// sources deliver different values
	seen := map[Touch]bool{}
	for _, t := range touched {
		if seen[t] {
			continue
		}
		seen[t] = true
		c, err := ConflictAt(tx, req.Lang, prio, t)
		if err != nil {
			return res, err
		}
		if c != nil {
			res.Conflicts = append(res.Conflicts, *c)
		}
	}
	sort.SliceStable(res.Conflicts, func(i, j int) bool { return res.Conflicts[i].Key < res.Conflicts[j].Key })
	return res, nil
}

// OrDash returns s, or „–“ if s is empty.
func OrDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
