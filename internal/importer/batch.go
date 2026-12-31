package importer

import (
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// SheetNameHint returns a hint for a sheet name that is deliberately not
// recognised, otherwise nil. „Organisation“ (also „Organisationen“ and the
// English spellings, reservedSheet) often means organization units, but is
// reserved for the tenant.
// api: the hint for /api/v1 (target=business_unit instead of the choice in
// the UI).
func SheetNameHint(sheet string, api bool) *lang.Msg {
	if reservedSheet(sheet) {
		how := lang.NewMsg("warn.sheet.organisation.how_ui")
		if api {
			how = lang.NewMsg("warn.sheet.organisation.how_api", "target", model.TypeBusinessUnit)
		}
		m := lang.NewMsg("warn.sheet.organisation", "sheet", model.Trim(sheet), "how", how)
		return &m
	}
	return nil
}

// reservedSheet: „Organisation“ in German and English spellings, reserved for
// the tenant. Since the type business_unit is shown as
// „Organisationseinheiten“ / „Organization units“, these names are also the
// beginning of a type label and GuessTarget must exclude them.
func reservedSheet(sheet string) bool {
	switch strings.ToLower(model.Trim(sheet)) {
	case "organisation", "organisationen", "organisations", "organization", "organizations":
		return true
	}
	return false
}

// SkippedSheetHints returns hints on sheets with rows that are not imported
// and whose name has a hint (SheetNameHint).
func SkippedSheetHints(lng string, sheets []Sheet, items []BatchItem, api bool) []string {
	used := map[string]bool{}
	for _, it := range items {
		used[it.Sheet] = true
	}
	out := []string{}
	for _, sh := range sheets {
		if h := SheetNameHint(sh.Name, api); h != nil && !used[sh.Name] && len(sh.Rows) > 1 {
			out = append(out, lang.Tr(lng, "warn.sheet.skipped", "hint", *h))
		}
	}
	return out
}

// GuessTarget guesses from the sheet name what the rows describe: the display
// text of a type in one of the languages (also its beginning), its key or
// exactly one alias (for organization units „Fachbereiche“, „Abteilungen“);
// relations if the word for them is in the name. „Organisation“ deliberately
// not (reservedSheet): the word is reserved for the tenant. Empty means
// unknown; the sheet is not included automatically.
func GuessTarget(sheet string) string {
	n := lang.Fold(sheet)
	if n == "" || reservedSheet(sheet) {
		return ""
	}
	for _, w := range lang.Spellings(model.TargetRelations, "import.target."+model.TargetRelations) {
		if strings.Contains(n, lang.Fold(w)) {
			return model.TargetRelations
		}
	}
	if t, ok := lang.Recognize(model.TypeIDs(), lang.TypeKey, n); ok {
		return t
	}
	for _, t := range model.Types {
		for _, m := range lang.Texts() { // beginning only for display texts, not for keys and aliases
			l := lang.Fold(m[lang.TypeKey(t.ID)])
			if l != "" && (strings.HasPrefix(n, l) || strings.HasPrefix(l, n) && len(n) >= 4) {
				return t.ID
			}
		}
	}
	return ""
}

// BatchItem is one sheet of a multi-sheet import with its target.
type BatchItem struct {
	Sheet  string `json:"sheet"`
	Target string `json:"target"`
}

// BatchRequest is a multi-sheet import of one uploaded file.
type BatchRequest struct {
	UploadID  string      `json:"uploadId"`
	Source    string      `json:"source"`
	Priority  int         `json:"priority"`
	Items     []BatchItem `json:"items"`
	Atomic    bool        `json:"atomic"` // "all or nothing": apply nothing if one row has an error
	MayDecide bool        `json:"-"`      // as in Request (set by the server)
	Lang      string      `json:"-"`      // language of the messages (set by the server; empty: German)
}

// BatchSheetResult is the result of one sheet in a multi-sheet import.
type BatchSheetResult struct {
	Sheet  string `json:"sheet"`
	Target string `json:"target"`
	Result Result `json:"result"`
}

// BatchResult is the result of a multi-sheet import with totals.
type BatchResult struct {
	Sheets    []BatchSheetResult `json:"sheets"`
	New       int                `json:"new"`
	Changed   int                `json:"changed"`
	Unchanged int                `json:"unchanged"`
	Errors    int                `json:"errors"`
	Conflicts int                `json:"conflicts"`
	// Warnings: hints on the whole file; sample rows from several sheets
	// are summarised here instead of per sheet (sampleSummary).
	Warnings []string `json:"warnings"`
}

// sampleSummary merges the warning "sample rows" (c) of several sheets into
// one and removes it from the sheets. With only one sheet with sample rows
// it stays there.
func (out *BatchResult) sampleSummary(lng string, samples map[string][]string) {
	var parts []string
	n, sheets := 0, 0
	for i := range out.Sheets {
		sh := &out.Sheets[i]
		ks := samples[sh.Sheet]
		if len(ks) == 0 {
			continue
		}
		n += len(ks)
		sheets++
		parts = append(parts, lang.Tr(lng, "warn.import.samples_sheet", "sheet", sh.Sheet, "keys", shownKeys(ks)))
	}
	out.Warnings = []string{}
	if sheets < 2 {
		return
	}
	for i := range out.Sheets {
		r := &out.Sheets[i].Result
		if len(samples[out.Sheets[i].Sheet]) > 0 && len(r.Warnings) > 0 {
			r.Warnings = r.Warnings[1:]
		}
	}
	out.Warnings = append(out.Warnings, lang.Tr(lng, "warn.import.samples_sheets", "count", n, "sheets", sheets,
		"parts", strings.Join(parts, lang.T(lng, "fmt.join.groups")), "solution", lang.NewMsg(sampleSolution)))
}

// TargetRank returns the import order of a target: elements first, then updates, relations last.
func TargetRank(t string) int {
	if t == model.TargetRelations {
		return 1000
	}
	if t == model.TargetUpdate {
		return 500
	}
	for i := range model.Types {
		if model.Types[i].ID == t {
			return i
		}
	}
	return 900
}

// ApplyBatch runs several sheets in a sensible order (elements first, then
// updates, relations last), all in the same transaction. On an error
// ApplyBatch returns it and the transaction is discarded. With commitInfo,
// column mappings and import log are written too (only when applying, not in
// the preview).
func ApplyBatch(tx store.DataTx, req BatchRequest, file string, sheets []Sheet, a accounts.Actor, commitInfo bool) (BatchResult, error) {
	now := a.Now
	var out BatchResult
	items := append([]BatchItem{}, req.Items...)
	rejected := map[string]lang.Msg{}
	samples := map[string][]string{}
	type logEntry struct {
		item    BatchItem
		headers []string
		sg      MappingSuggestion
		oldPrio int
		existed bool
		res     Result
	}
	var logs []logEntry
	sort.SliceStable(items, func(i, j int) bool { return TargetRank(items[i].Target) < TargetRank(items[j].Target) })
	for _, it := range items {
		var rows [][]string
		for _, sh := range sheets {
			if sh.Name == it.Sheet {
				rows = sh.Rows
			}
		}
		if len(rows) == 0 {
			return out, lang.NewError("err.batch.sheet_missing", "sheet", it.Sheet)
		}
		if it.Target == "" {
			return out, lang.NewError("err.batch.target_missing", "sheet", it.Sheet)
		}
		var headers []string
		for _, h := range rows[0] {
			headers = append(headers, model.Trim(h))
		}
		sg, err := Suggest(tx, it.Target, headers)
		if err != nil {
			return out, err
		}
		if it.Target != model.TargetRelations && sg.KeyColumn == "" {
			return out, lang.NewError("err.batch.key_column_missing", "sheet", it.Sheet)
		}
		oldPrio, existed, err := accounts.SourcePrio(tx, req.Source)
		if err != nil {
			return out, err
		}
		res, err := Apply(tx, Request{Sheet: it.Sheet, Target: it.Target, KeyColumn: sg.KeyColumn,
			Mapping: sg.Mapping, Source: req.Source, Priority: req.Priority, By: a.UserID, MayDecide: req.MayDecide, File: file, Rejected: rejected, Lang: req.Lang}, rows, now)
		if err != nil {
			return out, lang.WrapError(err, "err.batch.at_sheet", "sheet", it.Sheet)
		}
		NoteRejected(rejected, it.Sheet, res)
		samples[it.Sheet] = res.samples
		res.Normalize()
		out.Sheets = append(out.Sheets, BatchSheetResult{Sheet: it.Sheet, Target: it.Target, Result: res})
		out.New += res.New
		out.Changed += res.Changed
		out.Unchanged += res.Unchanged
		out.Errors += res.Errors
		out.Conflicts += len(res.Conflicts)
		logs = append(logs, logEntry{it, headers, sg, oldPrio, existed, res})
	}
	out.sampleSummary(req.Lang, samples)
	out.Warnings = append(out.Warnings, SkippedSheetHints(req.Lang, sheets, req.Items, false)...)
	if !commitInfo {
		return out, nil
	}
	// Mapping and audit log only after the last sheet: with "all or
	// nothing" no entry is made on errors (the transaction rolls back).
	if req.Atomic && out.Errors > 0 {
		return out, AtomicFailed(out.Errors)
	}
	for _, l := range logs {
		m := map[string]string{}
		for k, v := range l.sg.Mapping {
			if v != "" {
				m[k] = v
			}
		}
		m["\x00key"] = l.sg.KeyColumn
		if err := tx.SetMapping(MappingKey(l.item.Target, l.headers), m); err != nil {
			return out, err
		}
		if err := tx.AddImport(model.ImportLog{Time: now, File: file, Sheet: l.item.Sheet, Source: req.Source,
			Target: l.item.Target, New: l.res.New, Changed: l.res.Changed, Unchanged: l.res.Unchanged,
			Errors: l.res.Errors, Conflicts: len(l.res.Conflicts), User: a.UserID}); err != nil {
			return out, err
		}
		if err := a.Log(tx, "import", accounts.ImportObject(file, l.item.Sheet),
			Detail(l.item.Target, req.Source, l.oldPrio, l.existed, req.Priority, l.res)); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Detail returns the summary text of an import with counts and priority.
func Detail(target, source string, oldPrio int, existed bool, newPrio int, res Result) lang.Msg {
	label := model.TypeArg(target)
	if k := "import.target." + target; lang.HasText(k) {
		label = lang.ArgOf(lang.NewMsg(k))
	}
	p := lang.NewMsg("audit.import.priority", "priority", newPrio)
	switch {
	case !existed:
		p = lang.NewMsg("audit.import.priority_new", "priority", newPrio)
	case oldPrio != newPrio:
		p = lang.NewMsg("audit.import.priority_changed", "before", oldPrio, "after", newPrio)
	}
	return lang.NewMsg("audit.import_summary", "target", label, "source", model.Trim(source), "priority", p, "new", res.New, "changed", res.Changed,
		"unchanged", res.Unchanged, "errors", res.Errors, "conflicts", lang.NewMsg("fmt.count.conflicts", "n", len(res.Conflicts)))
}
