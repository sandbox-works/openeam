package server

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// File import in one step via the API.
//
// POST /api/v1/imports, multipart/form-data, delivery keys only:
//   file     file (.xlsx or .csv), required
//   sheet    sheet name or "all" (sheetAll); not needed with only one sheet (CSV)
//   target   type key, "update" or "relations"; if missing, guessed from the
//            sheet name as in the multi-sheet import of the UI
//   preview  "true": check only, save nothing
//   atomic   "true": all or nothing; if one row has an error,
//            nothing is saved and nothing is logged (400 with errors)
//   mapping  JSON {"keyColumn": "ID", "columns": {"Column": "attribute"}};
//            if missing, the mapping saved in the UI applies, without a matching mapping 400 mapping_missing
//
// The same rules apply as for the import in the UI (Apply):
// checking of values, conflict rule, plausibility warnings. The source is
// always that of the key; its priority stays unchanged. The file is
// read in memory only and not kept. A file import is
// an "import" (import log, side panel), not a "delivery".
// ---------------------------------------------------------------------------

// APIImportMapping is the column mapping in the field mapping.
type APIImportMapping struct {
	KeyColumn string            `json:"keyColumn"`
	Columns   map[string]string `json:"columns"`
}

// APIImportSheet is the result of one sheet.
type APIImportSheet struct {
	Sheet   string          `json:"sheet"`
	Target  string          `json:"target"`
	Mapping string          `json:"mapping"` // saved, template (import template) or provided (sent along)
	Result  importer.Result `json:"result"`
}

// APIImportResult is the response of POST /api/v1/imports.
type APIImportResult struct {
	Preview   bool             `json:"preview"`
	Saved     bool             `json:"saved"`
	File      string           `json:"file"`
	Source    string           `json:"source"`
	Sheets    []APIImportSheet `json:"sheets"`
	New       int              `json:"new"`
	Changed   int              `json:"changed"`
	Unchanged int              `json:"unchanged"`
	Errors    int              `json:"errors"`
	Conflicts int              `json:"conflicts"`
	Warnings  []string         `json:"warnings"` // notes on the whole file, such as an unrecognised sheet 'Organisation'
}

// apiImportForm holds the fields read from the request.
type apiImportForm struct {
	filename string
	data     []byte
	sheet    string
	target   string
	preview  bool
	atomic   bool
	mapping  *APIImportMapping
}

// readImportForm reads the body as multipart/form-data, without
// temporary files on disk. Errors are *apiStatus.
func readImportForm(r *http.Request) (*apiImportForm, error) {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, apiReject(415, "unsupported_media_type", "", "err.api.import.multipart_expected")
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, apiReject(400, "invalid_value", "", "err.api.multipart_invalid", "error", err)
	}
	f := &apiImportForm{}
	seen := map[string]bool{}
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, bodyError(err)
		}
		name := p.FormName()
		if seen[name] {
			return nil, apiReject(400, "invalid_value", name, "err.api.import.field_twice", "field", name)
		}
		seen[name] = true
		b, err := io.ReadAll(p)
		if err != nil {
			return nil, bodyError(err)
		}
		v := model.Trim(string(b))
		switch name {
		case "file":
			f.filename, f.data = model.Trim(p.FileName()), b
			if f.filename == "" {
				return nil, apiReject(400, "invalid_value", "file", "err.api.import.file_name")
			}
		case "sheet":
			f.sheet = v
		case "target":
			f.target = v
		case "preview", "atomic":
			on := false
			switch strings.ToLower(v) {
			case "", "false", "0", "nein":
			case "true", "1", "ja":
				on = true
			default:
				return nil, apiReject(400, "invalid_value", name, "err.api.import.bool", "field", name)
			}
			if name == "preview" {
				f.preview = on
			} else {
				f.atomic = on
			}
		case "mapping":
			var m APIImportMapping
			dec := json.NewDecoder(strings.NewReader(v))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&m); err != nil {
				return nil, apiReject(400, "invalid_value", "mapping",
					"err.api.import.mapping_form", "error", err)
			}
			f.mapping = &m
		default:
			return nil, apiReject(400, "invalid_value", name, "err.api.import.field_unknown_form", "field", name)
		}
	}
	if f.data == nil {
		return nil, apiReject(400, "invalid_value", "file", "err.api.import.file_missing")
	}
	return f, nil
}

func bodyError(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return apiReject(413, "payload_too_large", "", "err.api.too_large", "mb", apiMaxBody>>20)
	}
	return apiReject(400, "invalid_value", "", "err.api.body_unreadable", "error", err)
}

func validTarget(t string) bool {
	if t == model.TargetUpdate || t == model.TargetRelations {
		return true
	}
	return model.TypeByID(t) != nil
}

// importPlan is one sheet with target and mapping.
type importPlan struct {
	sheet   importer.Sheet
	target  string
	headers []string
	key     string
	columns map[string]string
	from    string // mapSaved, mapTemplate or mapProvided
}

// planImport chooses the sheets and their mapping. Errors are *apiStatus.
func planImport(tx store.DataTx, lng string, f *apiImportForm, sheets []importer.Sheet) ([]importPlan, error) {
	var chosen []importer.BatchItem
	switch {
	case f.sheet == model.SheetAll:
		if f.target != "" {
			return nil, apiReject(400, "invalid_value", "target", "err.api.import.target_with_all")
		}
		if f.mapping != nil {
			return nil, apiReject(400, "invalid_value", "mapping", "err.api.import.mapping_all")
		}
		for _, sh := range sheets {
			if t := importer.GuessTarget(sh.Name); t != "" && len(sh.Rows) > 0 {
				chosen = append(chosen, importer.BatchItem{Sheet: sh.Name, Target: t})
			}
		}
		if len(chosen) == 0 {
			return nil, apiReject(400, "invalid_value", "sheet", "err.api.import.no_sheet_fits")
		}
	default:
		name := f.sheet
		if name == "" {
			if len(sheets) != 1 {
				names := make([]string, 0, len(sheets))
				for _, sh := range sheets {
					names = append(names, sh.Name)
				}
				return nil, apiReject(400, "invalid_value", "sheet", "err.api.import.sheets_many", "sheets", lang.JoinArg(importer.KeysOf(names)))
			}
			name = sheets[0].Name
		}
		found := false
		for _, sh := range sheets {
			found = found || sh.Name == name
		}
		if !found {
			return nil, apiReject(400, "invalid_value", "sheet", "err.api.import.sheet_unknown", "sheet", name)
		}
		t := f.target
		if t == "" {
			t = importer.GuessTarget(name)
		}
		if t == "" {
			m := lang.NewMsg("err.api.target_missing", "sheet", name)
			if h := importer.SheetNameHint(name, true); h != nil {
				m = lang.NewMsg("fmt.sentences", "first", m, "second", *h)
			}
			return nil, apiReject(400, "invalid_value", "target", "fmt.text", "text", m)
		}
		chosen = []importer.BatchItem{{Sheet: name, Target: t}}
	}

	var plans []importPlan
	var missing []ProblemItem
	for i, it := range chosen {
		if !validTarget(it.Target) {
			return nil, apiReject(400, "unknown_type", "target", "err.api.import.target_unknown", "target", it.Target)
		}
		var sh importer.Sheet
		for _, s := range sheets {
			if s.Name == it.Sheet {
				sh = s
			}
		}
		if len(sh.Rows) == 0 {
			return nil, apiReject(400, "invalid_value", "sheet", "err.api.import.sheet_empty", "sheet", it.Sheet)
		}
		p := importPlan{sheet: sh, target: it.Target}
		for _, h := range sh.Rows[0] {
			p.headers = append(p.headers, model.Trim(h))
		}
		if f.mapping != nil {
			p.key, p.columns, p.from = model.Trim(f.mapping.KeyColumn), f.mapping.Columns, model.MapProvided
			if p.columns == nil {
				p.columns = map[string]string{}
			}
		} else {
			m, err := tx.Mapping(importer.MappingKey(it.Target, p.headers))
			if err != nil {
				return nil, err
			}
			from := model.MapSaved
			if m == nil {
				if m = importer.TemplateMapping(it.Target, p.headers); m != nil {
					from = model.MapTemplate
				}
			}
			if m == nil {
				missing = append(missing, ProblemItem{Index: i, Key: it.Sheet, Code: "mapping_missing",
					Detail: lang.Tr(lng, "err.api.import.mapping_missing_sheet", "sheet", it.Sheet, "target", it.Target, "columns", lang.JoinArg(importer.KeysOf(p.headers)))})
				continue
			}
			p.columns, p.from = map[string]string{}, from
			for k, v := range m {
				if k == "\x00key" {
					p.key = v
				} else {
					p.columns[k] = v
				}
			}
		}
		if err := checkPlanColumns(p); err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	if len(missing) > 0 {
		return nil, &apiStatus{Status: 400, Code: "mapping_missing", Field: "mapping", Errors: missing,
			M: lang.NewMsg("err.api.import.mapping_missing")}
	}
	sort.SliceStable(plans, func(i, j int) bool {
		return importer.TargetRank(plans[i].target) < importer.TargetRank(plans[j].target)
	})
	return plans, nil
}

// checkPlanColumns checks that the mapped columns exist in the sheet and the attributes in the target.
func checkPlanColumns(p importPlan) error {
	has := map[string]bool{}
	for _, h := range p.headers {
		has[h] = true
	}
	if p.target != model.TargetRelations {
		if p.key == "" {
			return apiReject(400, "invalid_value", "mapping", "err.api.import.key_column_missing", "sheet", p.sheet.Name)
		}
		if !has[p.key] {
			return apiReject(400, "invalid_value", "mapping", "err.api.import.key_column_unknown", "sheet", p.sheet.Name, "column", p.key)
		}
	}
	var allowed []string
	for _, t := range model.ImportTargets(lang.Default) {
		if t.ID == p.target {
			allowed = t.Attrs
		}
	}
	for col, attr := range p.columns {
		if attr == "" {
			continue
		}
		if !has[col] {
			return apiReject(400, "invalid_value", "mapping", "err.api.import.column_unknown", "sheet", p.sheet.Name, "column", col)
		}
		if !containsStr(allowed, attr) {
			return apiReject(400, "invalid_value", "mapping", "err.api.import.field_unknown", "sheet", p.sheet.Name, "field", attr, "target", p.target)
		}
	}
	return nil
}

func containsStr(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// checkPlanTypes: a key restricted to element types may write only these
// types, also for "update" (existing elements) and for
// relationships (both ends). Checked before the import, row by row.
func (d *deliverer) checkPlanTypes(tx store.DataTx, p importPlan) error {
	if len(d.token.Types) == 0 {
		return nil
	}
	if p.target != model.TargetUpdate && p.target != model.TargetRelations {
		return d.typeAllowed(p.target)
	}
	col := map[string]int{}
	for i, h := range p.headers {
		col[h] = i
	}
	var ends []int
	if p.target == model.TargetUpdate {
		ends = []int{col[p.key]}
	} else {
		for c, a := range p.columns {
			if a == "Von" || a == "Nach" {
				ends = append(ends, col[c])
			}
		}
	}
	var bad []ProblemItem
	for n, row := range p.sheet.Rows[1:] {
		for _, i := range ends {
			if i >= len(row) || model.Trim(row[i]) == "" {
				continue
			}
			e, err := tx.Element(model.Trim(row[i]))
			if err != nil {
				return err
			}
			if e != nil && d.typeAllowed(e.Type) != nil {
				bad = append(bad, ProblemItem{Index: n + 2, Key: e.Key, Code: "type_not_allowed",
					Detail: lang.Tr(d.lang, "err.api.import.row_type", "sheet", p.sheet.Name, "row", n+2, "key", e.Key, "type", model.TypeArg(e.Type))})
			}
		}
	}
	if len(bad) > 0 {
		return &apiStatus{Status: 403, Code: "type_not_allowed", Field: "file", Errors: bad,
			M: lang.NewMsg("err.api.import.type_not_allowed", "allowed", accounts.TypesArg(d.token.Types))}
	}
	return nil
}

// runImport runs the sheets in one transaction (elements before
// updates before relationships) and on commit writes the import log
// and the audit log. The saved mapping stays as it is.
func (d *deliverer) runImport(tx store.DataTx, f *apiImportForm, plans []importPlan, commit bool) (APIImportResult, error) {
	out := APIImportResult{Preview: !commit, File: f.filename, Source: d.source, Sheets: []APIImportSheet{}}
	prio := d.prio[d.source]
	rejected := map[string]lang.Msg{}
	for _, p := range plans {
		if err := d.checkPlanTypes(tx, p); err != nil {
			return out, err
		}
		res, err := importer.Apply(tx, importer.Request{Sheet: p.sheet.Name, Target: p.target, KeyColumn: p.key, Mapping: p.columns,
			MayDecide: false, // a delivery key never decides
			Source:    d.source, Priority: prio, By: d.actor.UserID, File: f.filename, Rejected: rejected, Lang: d.lang}, p.sheet.Rows, d.actor.Now)
		if err != nil {
			return out, apiReject(400, "invalid_value", "file", "err.api.import.sheet_error", "sheet", p.sheet.Name, "error", err)
		}
		importer.NoteRejected(rejected, p.sheet.Name, res)
		res.Normalize()
		out.Sheets = append(out.Sheets, APIImportSheet{Sheet: p.sheet.Name, Target: p.target, Mapping: p.from, Result: res})
		out.New += res.New
		out.Changed += res.Changed
		out.Unchanged += res.Unchanged
		out.Errors += res.Errors
		out.Conflicts += len(res.Conflicts)
	}
	if !commit {
		return out, nil
	}
	// Audit log only after the last sheet: with atomic, errors leave
	// no entry (the error rolls back the transaction).
	if f.atomic && out.Errors > 0 {
		lng := d.lang
		var items []ProblemItem
		for _, sh := range out.Sheets {
			for _, d := range sh.Result.Details {
				if d.Status == model.WriteError {
					items = append(items, ProblemItem{Index: d.Row, Key: d.Key, Code: "invalid_value",
						Detail: lang.Tr(lng, "err.import.at_row", "where", importer.RowPlace(d.Row, sh.Sheet), "problem", d.Message)})
				}
			}
		}
		return out, &apiStatus{Status: 400, Code: "invalid_value", Field: "file", Errors: items,
			M: lang.NewMsg("err.api.import.atomic", "n", out.Errors)}
	}
	for _, sh := range out.Sheets {
		res := sh.Result
		if err := tx.AddImport(model.ImportLog{Time: d.actor.Now, File: f.filename, Sheet: sh.Sheet, Source: d.source,
			Target: sh.Target, New: res.New, Changed: res.Changed, Unchanged: res.Unchanged, Errors: res.Errors,
			Conflicts: len(res.Conflicts), User: d.actor.UserID, Kind: model.LogImport}); err != nil {
			return out, err
		}
		if err := d.actor.Log(tx, "import", accounts.ImportObject(f.filename, sh.Sheet),
			lang.NewMsg("audit.import_api", "detail", importer.Detail(sh.Target, d.source, prio, true, prio, res), "token", tokenRef(d.token))); err != nil {
			return out, err
		}
	}
	out.Saved = commit
	return out, nil
}

func (sv *Server) apiV1ImportRoutes(mux *http.ServeMux) {
	apiRateClass["POST /api/v1/imports"] = rateImport

	mux.HandleFunc("POST /api/v1/imports", func(w http.ResponseWriter, r *http.Request) {
		slot, err := sv.uploadStore().begin(requestUser(r).ID)
		if err != nil {
			apiUploadFail(w, r, err)
			return
		}
		defer slot.done()
		f, err := readImportForm(r)
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		sheets, err := importer.ReadSheets(f.filename, f.data)
		f.data = nil // the file is not kept
		var le *importer.LimitError
		if errors.As(err, &le) {
			apiWriteFail(w, r, apiReject(413, "payload_too_large", "file", "err.api.import.file_unreadable", "error", err))
			return
		}
		if err != nil {
			apiWriteFail(w, r, apiReject(400, "invalid_value", "file", "err.api.import.file_unreadable", "error", err))
			return
		}
		if err := slot.hold(uploadSize(sheets)); err != nil {
			apiUploadFail(w, r, err)
			return
		}
		var out APIImportResult
		work := func(commit bool) func(tx store.DataTx) error {
			return func(tx store.DataTx) error {
				d, err := newDeliverer(tx, r)
				if err != nil {
					return err
				}
				plans, err := planImport(tx, d.lang, f, sheets)
				if err != nil {
					return err
				}
				out, err = d.runImport(tx, f, plans, commit)
				var used []importer.BatchItem
				for _, p := range plans {
					used = append(used, importer.BatchItem{Sheet: p.sheet.Name})
				}
				if f.sheet == model.SheetAll {
					out.Warnings = importer.SkippedSheetHints(d.lang, sheets, used, true)
				} else {
					out.Warnings = []string{}
				}
				return err
			}
		}
		if f.preview {
			err = sv.data(r).Preview(work(false))
		} else {
			err = sv.data(r).Update(work(true))
		}
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})
}
