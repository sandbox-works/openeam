package importer

// Import templates: Excel files in which a user prepares data without knowing
// the allowed values. Everything comes from the model (Types, RelTypes,
// IntRange): columns are field keys, the header row shows their display text
// from the language file (attr., relattr.), so that the import maps them
// without manual work; selection lists and number checks come from the same
// data the import checks with. Selection values and relation types are keys in
// the data and appear in the file as display texts (enum., rel.).

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// Columns and sheets of the template as keys; header row and sheet name
// from the language file (tmpl.column.<column>, tmpl.sheet.<sheet>). Texts
// of the template (notes, sample content) are keys tmpl.… in the language
// file and are shown when the file is created (tmplText).
const (
	TmplKeyCol     = ColKey // heading from import.column.key
	tmplNoteCol    = "note"
	tmplSampleNote = "tmpl.sample_note"
	tmplRelType    = model.RelFieldType // heading from tmpl.column.<field>
	tmplRelFrom    = model.RelFieldFrom
	tmplRelTo      = model.RelFieldTo
)

// Templates per language: sheet names, header rows, selection lists, notes,
// sample content and file name come from the language file of the language;
// the import recognises the template of every language (TemplateMapping).

// listSheet, noteSheet return the sheet names ‘Lists’ and ‘Notes’ of the language.
func listSheet(lng string) string { return lang.T(lng, "tmpl.sheet.lists") }
func noteSheet(lng string) string { return lang.T(lng, "tmpl.sheet.notes") }

// sampleMarker returns the part of a sample row key in the language
// („BSP“, in English „SAMPLE“); in the model it is „BSP“.
func sampleMarker(lng string) string { return lang.T(lng, "tmpl.sample_marker") }

// sampleKeyOf returns the key of a sample row in the language, with marker
// and prefix of the language („A-BSP-1“ becomes „A-SAMPLE-1“ in English,
// „FB-BSP-1“ becomes „BU-SAMPLE-1“).
func sampleKeyOf(lng, k string) string {
	return model.LocalKey(lng, strings.Replace(k, "BSP", sampleMarker(lng), 1))
}

// sampleKeyRE recognises keys of sample rows of the templates in every
// language: the marker as a word of its own, regardless of upper and
// lower case.
func sampleKeyRE() *regexp.Regexp {
	var marks []string
	for _, m := range lang.Texts() {
		if mk := m["tmpl.sample_marker"]; mk != "" {
			marks = append(marks, regexp.QuoteMeta(mk))
		}
	}
	return regexp.MustCompile(`(?i)(^|[^\pL])(` + strings.Join(marks, "|") + `)([^\pL]|$)`)
}

// tmplText returns the display text of a template text; values that are no
// key tmpl.… (keys, dates, numbers, product names) stay as they are.
func tmplText(lng, v string) string {
	if strings.HasPrefix(v, "tmpl.") {
		return lang.T(lng, v)
	}
	return v
}

// colWidth returns the width of a column in characters from the length of the
// column heading in the language: at least the base width (22, for ID, name
// and note their own), three characters margin for the bold font, at most 60.
func colWidth(header string, base float64) float64 {
	w := float64(utf8.RuneCountInString(header) + 3)
	return min(max(w, base), 60)
}

// TmplSheet is a data sheet of the template. Cols without ‘ID’ and ‘Note’,
// as field keys; for relations relation type, From (key), To (key) and
// relation attributes.
type TmplSheet struct {
	Target  string // element type or "relations"; the sheet name follows from it (name)
	Cols    []string
	Samples []map[string]string // sample rows, key = entry from Cols or TmplKeyCol, values as keys
}

type importTemplate struct {
	ID     string      // level in GET /api/templates?level=
	File   string      // key of the file name (when downloading and under testdata/templates/)
	Intro  string      // key in the language file
	Notes  [][2]string // notes only for this level: keys for topic and text
	Sheets []TmplSheet
}

// Name returns the sheet name in the language (display text of the type or ‘Relationships’).
func (s TmplSheet) Name(lng string) string {
	if s.Target == model.TargetRelations {
		return lang.T(lng, "import.target."+model.TargetRelations)
	}
	return model.TypeLabel(lng, s.Target)
}

// FileName returns the file name of the template in the language.
func (t importTemplate) FileName(lng string) string { return lang.T(lng, t.File) }

// keys returns the columns of the sheet in the order of the header row (ID,
// Cols, note); parallel to Headers.
func (s TmplSheet) keys() []string {
	var k []string
	if s.Target != model.TargetRelations {
		k = append(k, TmplKeyCol)
	}
	k = append(k, s.Cols...)
	return append(k, tmplNoteCol)
}

// Header returns the display text of a column in the header row.
func (s TmplSheet) Header(lng, col string) string {
	switch {
	case col == TmplKeyCol:
		return lang.T(lng, "import.column."+ColKey)
	case col == tmplNoteCol:
		return lang.T(lng, "tmpl.column."+tmplNoteCol)
	case col == tmplRelType || col == tmplRelFrom || col == tmplRelTo:
		return lang.T(lng, "tmpl.column."+col)
	case s.Target == model.TargetRelations:
		return lang.RelAttrLabel(lng, col)
	}
	return lang.AttrLabel(lng, col)
}

// Headers returns the complete header row of the sheet.
func (s TmplSheet) Headers(lng string) []string {
	var h []string
	for _, k := range s.keys() {
		h = append(h, s.Header(lng, k))
	}
	return h
}

// cell returns the display text of a value in the column col (selection
// value, relation type, template text).
func (s TmplSheet) cell(lng, col, v string) string {
	switch {
	case v == "":
		return ""
	case s.Target == model.TargetRelations && col == tmplRelType:
		return lang.RelLabel(lng, v)
	case col == TmplKeyCol || col == tmplRelFrom || col == tmplRelTo:
		return sampleKeyOf(lng, v)
	}
	if ad := s.attrDef(col); ad != nil && ad.Kind == "enum" {
		return lang.EnumLabel(lng, col, v)
	}
	return tmplText(lng, v)
}

// mapping returns the mapping column (header row) → field and the key column,
// as the import needs them. ‘Note’ stays unmapped and is skipped.
func (s TmplSheet) mapping(lng string) (map[string]string, string) {
	m := map[string]string{}
	for _, c := range s.Cols {
		m[s.Header(lng, c)] = c
	}
	if s.Target == model.TargetRelations {
		return m, ""
	}
	return m, s.Header(lng, TmplKeyCol)
}

// attrDef returns the attribute behind a column (field key; nil for ID,
// From, To, note).
func (s TmplSheet) attrDef(col string) *model.AttrDef {
	if s.Target == model.TargetRelations {
		for i := range model.RelAttrs {
			if model.RelAttrs[i].Name == col {
				return &model.RelAttrs[i]
			}
		}
		return nil
	}
	if td := model.TypeByID(s.Target); td != nil {
		return td.Attr(col)
	}
	return nil
}

// enumOf returns the allowed values (keys) of a column from the model, nil
// without fixed values. Relation types only as far as the template contains
// their element kinds (relTypes).
func (t importTemplate) enumOf(s TmplSheet, col string) []string {
	if s.Target == model.TargetRelations && col == tmplRelType {
		return t.relTypes()
	}
	if ad := s.attrDef(col); ad != nil && ad.Kind == "enum" {
		return ad.Enum
	}
	return nil
}

// relTypes returns the relation types from RelTypes that are allowed between
// the element kinds of the template (in the order of the model).
func (t importTemplate) relTypes() []string {
	has := map[string]bool{}
	for _, s := range t.Sheets {
		has[s.Target] = true
	}
	var out []string
	for _, rt := range model.RelTypes {
		for _, sig := range rt.Sig {
			from, to, _ := strings.Cut(sig, ">")
			if sig == "same" || (from == "*" || has[from]) && (to == "*" || has[to]) {
				out = append(out, rt.Name)
				break
			}
		}
	}
	return out
}

// relSigText returns the allowed combinations of a relation type as text,
// as far as the template contains the element kinds.
func (t importTemplate) relSigText(lng string, rt model.RelType) string {
	has := map[string]bool{}
	for _, s := range t.Sheets {
		has[s.Target] = true
	}
	label := func(id string) lang.Arg {
		if id == "*" {
			return lang.ArgOf(lang.NewMsg("tmpl.sig.any"))
		}
		return model.TypeArg(id)
	}
	var parts []string
	for _, sig := range rt.Sig {
		if sig == "same" {
			parts = append(parts, lang.T(lng, "tmpl.sig.same"))
			continue
		}
		from, to, _ := strings.Cut(sig, ">")
		if (from == "*" || has[from]) && (to == "*" || has[to]) {
			if sig == "*>*" {
				parts = append(parts, lang.T(lng, "tmpl.sig.between_any"))
				continue
			}
			parts = append(parts, lang.Tr(lng, "tmpl.sig.from_to", "from", label(from), "to", label(to)))
		}
	}
	return strings.Join(parts, lang.T(lng, "fmt.join.groups"))
}

// tmplList is a selection list, name and values as display texts.
type tmplList struct {
	Name   string
	Values []string
}

// lists returns the selection lists of the template in the order of their
// first occurrence. Columns with the same name must have the same values.
func (t importTemplate) lists(lng string) ([]tmplList, error) {
	var out []tmplList
	idx := map[string]int{}
	for _, sh := range t.Sheets {
		for _, c := range sh.Cols {
			keys := t.enumOf(sh, c)
			if keys == nil {
				continue
			}
			name := sh.Header(lng, c)
			vals := make([]string, len(keys))
			for i, k := range keys {
				vals[i] = sh.cell(lng, c, k)
			}
			if i, ok := idx[name]; ok {
				if strings.Join(out[i].Values, "\x1f") != strings.Join(vals, "\x1f") {
					return nil, lang.NewError("err.template.list_differs", "column", name)
				}
				continue
			}
			idx[name] = len(out)
			out = append(out, tmplList{Name: name, Values: vals})
		}
	}
	return out, nil
}

// Build creates the template as xlsx: data sheets, ‘Notes’, ‘Lists’,
// all in the language lng.
func (t importTemplate) Build(lng string) ([]byte, error) {
	sheets, err := t.sheets(lng)
	if err != nil {
		return nil, err
	}
	return writeXLSXDate(sheets, xlsxDateFormat(lang.T(lng, "_meta.date")))
}

// sheets returns all sheets of the template as WriteXLSX writes them.
func (t importTemplate) sheets(lng string) ([]XlsxSheet, error) {
	lists, err := t.lists(lng)
	if err != nil {
		return nil, err
	}
	listRef := map[string]string{}
	ls := XlsxSheet{Name: listSheet(lng), Header: true, Rows: [][]string{{}}}
	for i, l := range lists {
		listRef[l.Name] = fmt.Sprintf("%s!$%s$2:$%s$%d", sheetRef(listSheet(lng)), colName(i), colName(i), len(l.Values)+1)
		ls.Rows[0] = append(ls.Rows[0], l.Name)
		ls.Widths = append(ls.Widths, 24)
		for r, v := range l.Values {
			for len(ls.Rows) <= r+1 {
				ls.Rows = append(ls.Rows, make([]string, len(lists)))
			}
			ls.Rows[r+1][i] = v
		}
	}

	var sheets []XlsxSheet
	for n, sh := range t.Sheets {
		hd, keys := sh.Headers(lng), sh.keys()
		xs := XlsxSheet{Name: sh.Name(lng), Header: true, Rows: [][]string{hd}, Grey: map[int]bool{}, Kinds: map[int]string{}, Selected: n == 0}
		for c, h := range hd {
			k := keys[c]
			if ad := sh.attrDef(k); ad != nil && (ad.Kind == "int" || ad.Kind == "date") {
				xs.Kinds[c] = ad.Kind // sample values as a real number or Excel date
			}
			w := 22.0
			switch {
			case k == TmplKeyCol:
				w = 12
			case k == model.AttrName:
				w = 30
			case k == tmplNoteCol:
				w = 40
			}
			xs.Widths = append(xs.Widths, colWidth(h, w))
			if ref, ok := listRef[h]; ok && t.enumOf(sh, k) != nil {
				xs.Valid = append(xs.Valid, xlsxValidation{Col: c, List: ref, Title: h,
					Prompt: lang.Tr(lng, "tmpl.prompt.list", "sheet", listSheet(lng))})
			}
			if ad := sh.attrDef(k); ad != nil && ad.Kind == "int" {
				lo, hi := IntRange(k)
				p := lang.T(lng, "tmpl.prompt.int")
				switch {
				case hi > 0:
					p = lang.Tr(lng, "tmpl.prompt.int_range", "min", lo, "max", hi)
				case lo > 0:
					p = lang.Tr(lng, "tmpl.prompt.int_min", "min", lo)
				}
				xs.Valid = append(xs.Valid, xlsxValidation{Col: c, Min: lo, Max: hi, Title: h, Prompt: p})
			}
		}
		for _, smp := range sh.Samples {
			row := make([]string, len(hd))
			for c, k := range keys {
				row[c] = sh.cell(lng, k, smp[k])
			}
			row[len(hd)-1] = lang.T(lng, tmplSampleNote)
			xs.Grey[len(xs.Rows)] = true
			xs.Rows = append(xs.Rows, row)
		}
		sheets = append(sheets, xs)
	}
	sheets = append(sheets, t.notesSheet(lng, lists), ls)
	return sheets, nil
}

// notesSheet returns the sheet ‘Notes’ with required columns, date format,
// allowed values, sample rows and the notes of the level.
func (t importTemplate) notesSheet(lng string, lists []tmplList) XlsxSheet {
	var data []lang.Arg
	hasRel := false
	for _, sh := range t.Sheets {
		data = append(data, lang.QuoteArg(sh.Name(lng)))
		hasRel = hasRel || sh.Target == model.TargetRelations
	}
	must := "tmpl.hint.required"
	if hasRel {
		must = "tmpl.hint.required_relations"
	}
	rows := [][]string{
		{lang.T(lng, "tmpl.notes.topic"), lang.T(lng, "tmpl.notes.text")},
		{lang.T(lng, "tmpl.hint.template.title"), lang.T(lng, t.Intro)},
		{lang.T(lng, "tmpl.hint.sheets.title"), lang.Tr(lng, "tmpl.hint.sheets", "sheets", lang.ListArg(data), "notes", noteSheet(lng), "lists", listSheet(lng))},
		{lang.T(lng, "tmpl.hint.required.title"), lang.Tr(lng, "tmpl.hint.required_all", "required", lang.NewMsg(must))},
		{lang.T(lng, "tmpl.hint.key.title"), lang.T(lng, "tmpl.hint.key")},
		{lang.T(lng, "tmpl.hint.date.title"), lang.T(lng, "tmpl.hint.date")},
		{lang.T(lng, "tmpl.hint.enum.title"), lang.Tr(lng, "tmpl.hint.enum", "lists", listSheet(lng))},
	}
	for _, l := range lists {
		rows = append(rows, []string{lang.Tr(lng, "tmpl.hint.allowed.title", "column", l.Name), strings.Join(l.Values, lang.T(lng, "fmt.list.sep"))})
	}
	for _, sh := range t.Sheets {
		for _, c := range sh.Cols {
			if ad := sh.attrDef(c); ad != nil && ad.Kind == "int" {
				lo, hi := IntRange(c)
				txt := lang.T(lng, "tmpl.hint.int")
				switch {
				case hi > 0:
					txt = lang.Tr(lng, "tmpl.hint.int_range", "min", lo, "max", hi)
				case lo > 0:
					txt = lang.Tr(lng, "tmpl.hint.int_min", "min", lo)
				}
				rows = append(rows, []string{lang.Tr(lng, "tmpl.hint.int.title", "column", sh.Header(lng, c)), txt})
			}
		}
	}
	if hasRel {
		allowed := map[string]bool{}
		for _, n := range t.relTypes() {
			allowed[n] = true
		}
		for _, rt := range model.RelTypes {
			if allowed[rt.Name] {
				rows = append(rows, []string{lang.Tr(lng, "tmpl.hint.relation.title", "relation", model.RelArg(rt.Name)), t.relSigText(lng, rt)})
			}
		}
	}
	rows = append(rows,
		[]string{lang.T(lng, "tmpl.hint.samples.title"), lang.T(lng, "tmpl.hint.samples")},
		[]string{lang.Tr(lng, "tmpl.hint.note_column.title", "column", lang.T(lng, "tmpl.column."+tmplNoteCol)), lang.T(lng, "tmpl.hint.note_column")},
		[]string{lang.T(lng, "tmpl.hint.source.title"), lang.Tr(lng, "tmpl.hint.source", "manual", model.SourceArg(model.ManualSource))},
	)
	for _, n := range t.Notes {
		rows = append(rows, []string{lang.T(lng, n[0]), lang.T(lng, n[1])})
	}
	return XlsxSheet{Name: noteSheet(lng), Header: true, Rows: rows, Widths: []float64{26, 100}, Wrap: map[int]bool{1: true}}
}

// Level ‘Simple’: applications only, without relations.
var TmplSimple = importTemplate{
	ID: "simple", File: "tmpl.file.simple",
	Intro: "tmpl.intro.simple",
	Notes: [][2]string{
		{"tmpl.note.simple.import.title", "tmpl.note.simple.import.text"},
		{lang.AttrKey(model.AttrOperatingMode), "tmpl.note.simple.operating_mode.text"},
		{lang.AttrKey(model.AttrBusinessValue), "tmpl.note.business_value.text"},
		{lang.AttrKey(model.AttrTechnicalQuality), "tmpl.note.technical_quality.text"},
		{lang.AttrKey(model.AttrPortfolioDecision), "tmpl.note.portfolio_decision.text"},
		{"tmpl.note.simple.no_relations.title", "tmpl.note.simple.no_relations.text"},
	},
	Sheets: []TmplSheet{{
		Target: model.TypeApplication,
		Cols: []string{model.AttrName, model.AttrResponsible, model.AttrLifecycleStatus, model.AttrVendorSupportUntil, model.AttrCriticality,
			model.AttrBusinessValue, model.AttrTechnicalQuality, model.AttrPortfolioDecision, model.AttrAssessmentNote},
		Samples: []map[string]string{
			{TmplKeyCol: "A-BSP-1", model.AttrName: "tmpl.sample.a_bsp_1.name", model.AttrResponsible: "tmpl.sample.a_bsp_1.responsible",
				model.AttrLifecycleStatus: model.LifecycleActive, model.AttrVendorSupportUntil: "31.12.2028", model.AttrCriticality: model.CritBusinessCritical,
				model.AttrBusinessValue: "4", model.AttrTechnicalQuality: "3", model.AttrPortfolioDecision: model.DecisionInvest, model.AttrAssessmentNote: "tmpl.sample.a_bsp_1.assessment_note"},
			{TmplKeyCol: "A-BSP-2", model.AttrName: "tmpl.sample.a_bsp_2.name", model.AttrResponsible: "tmpl.sample.a_bsp_2.responsible",
				model.AttrLifecycleStatus: model.LifecyclePhasingOut, model.AttrVendorSupportUntil: "30.06.2027", model.AttrCriticality: model.CritImportant,
				model.AttrBusinessValue: "3", model.AttrTechnicalQuality: "2", model.AttrPortfolioDecision: model.DecisionMigrate, model.AttrAssessmentNote: "tmpl.sample.a_bsp_2.assessment_note"},
			{TmplKeyCol: "A-BSP-3", model.AttrName: "tmpl.sample.a_bsp_3.name", model.AttrResponsible: "tmpl.sample.a_bsp_3.responsible",
				model.AttrLifecycleStatus: model.LifecyclePlanned, model.AttrCriticality: model.CritLow},
		},
	}},
}

// Level ‘Inventory’ (file "standard"): the five layers, locations, data
// objects and business units with the core columns, plus relations; without
// initiatives and without effect. The sample rows fit together, so that the
// relations of the template resolve on import.
var TmplInventory = importTemplate{
	ID: "standard", File: "tmpl.file.standard",
	Intro: "tmpl.intro.standard",
	Notes: [][2]string{
		{"tmpl.note.standard.import.title", "tmpl.note.standard.import.text"},
		{"tmpl.note.standard.relations.title", "tmpl.note.standard.relations.text"},
		{lang.AttrKey(model.AttrOperatingMode), "tmpl.note.standard.operating_mode.text"},
		{lang.AttrKey(model.AttrBusinessValue), "tmpl.note.business_value.text"},
		{lang.AttrKey(model.AttrTechnicalQuality), "tmpl.note.technical_quality.text"},
		{lang.AttrKey(model.AttrPortfolioDecision), "tmpl.note.portfolio_decision.text"},
		{"tmpl.note.standard.samples.title", "tmpl.note.standard.samples.text"},
		{lang.TypeKey(model.TypeBusinessUnit), "tmpl.note.standard.business_unit.text"},
		{lang.TypeKey(model.TypeStakeholder), "tmpl.note.standard.stakeholder.text"},
		{lang.TypeKey(model.TypeInitiative), "tmpl.note.standard.initiative.text"},
		{lang.EnumKeyOf(model.AttrKind)(model.KindDriver), "tmpl.note.standard.driver.text"},
	},
	Sheets: []TmplSheet{
		{Target: model.TypeStrategy,
			Cols: []string{model.AttrName, model.AttrDescription, model.AttrKind, model.AttrPriority, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
			Samples: []map[string]string{
				{TmplKeyCol: "S-BSP-1", model.AttrName: "tmpl.sample.s_bsp_1.name", model.AttrDescription: "tmpl.sample.s_bsp_1.description",
					model.AttrKind: model.KindGoal, model.AttrPriority: model.PriorityHigh, model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.s_bsp_1.responsible"},
				{TmplKeyCol: "S-BSP-2", model.AttrName: "tmpl.sample.s_bsp_2.name", model.AttrKind: model.KindGoal, model.AttrPriority: model.PriorityMedium,
					model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.s_bsp_2.responsible"},
				{TmplKeyCol: "S-BSP-3", model.AttrName: "tmpl.sample.s_bsp_3.name", model.AttrDescription: "tmpl.sample.s_bsp_3.description", model.AttrKind: model.KindDriver,
					model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent},
			}},
		{Target: model.TypeCapability,
			Cols: []string{model.AttrName, model.AttrDescription, model.AttrHierarchyLevel, model.AttrMaturity, model.AttrStrategicImportance, model.AttrCapabilityKind,
				model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
			Samples: []map[string]string{
				{TmplKeyCol: "F-BSP-1", model.AttrName: "tmpl.sample.f_bsp_1.name", model.AttrHierarchyLevel: "1", model.AttrMaturity: "3",
					model.AttrStrategicImportance: model.ImportanceDifferentiating, model.AttrCapabilityKind: model.CapKindOperational, model.AttrLifecycleStatus: model.LifecycleActive,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.f_bsp_1.responsible"},
				{TmplKeyCol: "F-BSP-2", model.AttrName: "tmpl.sample.f_bsp_2.name", model.AttrHierarchyLevel: "1", model.AttrMaturity: "2",
					model.AttrStrategicImportance: model.ImportanceMandatory, model.AttrCapabilityKind: model.CapKindSteering, model.AttrLifecycleStatus: model.LifecycleActive,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.f_bsp_2.responsible"},
			}},
		{Target: model.TypeApplication,
			Cols: []string{model.AttrName, model.AttrBusinessPurpose, model.AttrVendor, model.AttrVersion, model.AttrCriticality, model.AttrLifecycleStatus, model.AttrState,
				model.AttrResponsible, model.AttrVendorSupportUntil, model.AttrInternalSupportUntil,
				model.AttrBusinessValue, model.AttrTechnicalQuality, model.AttrPortfolioDecision, model.AttrAssessmentNote},
			Samples: []map[string]string{
				{TmplKeyCol: "A-BSP-1", model.AttrName: "tmpl.sample.a_bsp_1.name", model.AttrBusinessPurpose: "tmpl.sample.a_bsp_1.business_purpose",
					model.AttrVendor: "tmpl.sample.a_bsp_1.vendor", model.AttrVersion: "5.2", model.AttrCriticality: model.CritBusinessCritical,
					model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.a_bsp_1.responsible",
					model.AttrVendorSupportUntil: "31.12.2028",
					model.AttrBusinessValue:      "4", model.AttrTechnicalQuality: "3", model.AttrPortfolioDecision: model.DecisionInvest, model.AttrAssessmentNote: "tmpl.sample.a_bsp_1.assessment_note"},
				{TmplKeyCol: "A-BSP-2", model.AttrName: "tmpl.sample.a_bsp_2.name", model.AttrBusinessPurpose: "tmpl.sample.a_bsp_2.business_purpose",
					model.AttrVendor: "tmpl.sample.a_bsp_2.vendor", model.AttrVersion: "2.1", model.AttrCriticality: model.CritImportant, model.AttrLifecycleStatus: model.LifecyclePhasingOut,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.a_bsp_2.responsible", model.AttrVendorSupportUntil: "30.06.2027",
					model.AttrInternalSupportUntil: "31.12.2027",
					model.AttrBusinessValue:        "3", model.AttrTechnicalQuality: "2", model.AttrPortfolioDecision: model.DecisionMigrate, model.AttrAssessmentNote: "tmpl.sample.a_bsp_2.assessment_note"},
			}},
		{Target: model.TypeITSystem,
			Cols: []string{model.AttrName, model.AttrSystemKind, model.AttrOSAndVersion, model.AttrEnvironment, model.AttrLifecycleStatus, model.AttrState,
				model.AttrResponsible, model.AttrVendorSupportUntil, model.AttrInternalSupportUntil},
			Samples: []map[string]string{
				{TmplKeyCol: "I-BSP-1", model.AttrName: "tmpl.sample.i_bsp_1.name", model.AttrSystemKind: "tmpl.sample.i_bsp_1.system_kind",
					model.AttrOSAndVersion: "Windows Server 2022", model.AttrEnvironment: model.EnvProduction, model.AttrLifecycleStatus: model.LifecycleActive,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.i_bsp_1.responsible"},
				{TmplKeyCol: "I-BSP-2", model.AttrName: "tmpl.sample.i_bsp_2.name", model.AttrSystemKind: "tmpl.sample.i_bsp_2.system_kind",
					model.AttrOSAndVersion: "Ubuntu 24.04 LTS", model.AttrEnvironment: model.EnvTest, model.AttrLifecycleStatus: model.LifecycleActive,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.i_bsp_2.responsible"},
			}},
		{Target: model.TypeHardware,
			Cols: []string{model.AttrName, model.AttrDeviceType, model.AttrVendorAndModel, model.AttrWarrantyUntil, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
			Samples: []map[string]string{
				{TmplKeyCol: "H-BSP-1", model.AttrName: "tmpl.sample.h_bsp_1.name", model.AttrDeviceType: "tmpl.sample.h_bsp_1.device_type",
					model.AttrVendorAndModel: "tmpl.sample.h_bsp_1.vendor_and_model", model.AttrWarrantyUntil: "31.03.2029", model.AttrLifecycleStatus: model.LifecycleActive,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.h_bsp_1.responsible"},
				{TmplKeyCol: "H-BSP-2", model.AttrName: "tmpl.sample.h_bsp_2.name", model.AttrDeviceType: "tmpl.sample.h_bsp_2.device_type",
					model.AttrVendorAndModel: "tmpl.sample.h_bsp_2.vendor_and_model", model.AttrWarrantyUntil: "30.09.2027", model.AttrLifecycleStatus: model.LifecycleActive,
					model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.h_bsp_2.responsible"},
			}},
		{Target: model.TypeLocation,
			Cols: []string{model.AttrName, model.AttrLocationType, model.AttrAddressOrRegion, model.AttrOperator},
			Samples: []map[string]string{
				{TmplKeyCol: "L-BSP-1", model.AttrName: "tmpl.sample.l_bsp_1.name", model.AttrLocationType: model.LocDataCenter,
					model.AttrAddressOrRegion: "tmpl.sample.l_bsp_1.address_or_region", model.AttrOperator: "tmpl.sample.l_bsp_1.operator"},
				{TmplKeyCol: "L-BSP-2", model.AttrName: "tmpl.sample.l_bsp_2.name", model.AttrLocationType: model.LocCloudRegion,
					model.AttrAddressOrRegion: "tmpl.sample.l_bsp_2.address_or_region", model.AttrOperator: "tmpl.sample.l_bsp_2.operator"},
			}},
		{Target: model.TypeDataObject,
			Cols: []string{model.AttrName, model.AttrDataClass, model.AttrProtectionNeed, model.AttrBusinessOwner},
			Samples: []map[string]string{
				{TmplKeyCol: "D-BSP-1", model.AttrName: "tmpl.sample.d_bsp_1.name", model.AttrDataClass: model.DataPersonal, model.AttrProtectionNeed: model.ProtHigh,
					model.AttrBusinessOwner: "tmpl.sample.d_bsp_1.business_owner"},
				{TmplKeyCol: "D-BSP-2", model.AttrName: "tmpl.sample.d_bsp_2.name", model.AttrDataClass: model.DataPersonal, model.AttrProtectionNeed: model.ProtNormal,
					model.AttrBusinessOwner: "tmpl.sample.d_bsp_2.business_owner"},
			}},
		{Target: model.TypeBusinessUnit,
			Cols: []string{model.AttrName, model.AttrDescription, model.AttrAbbreviation, model.AttrLifecycleStatus, model.AttrState, model.AttrValidFrom, model.AttrValidUntil, model.AttrResponsible},
			Samples: []map[string]string{
				{TmplKeyCol: "FB-BSP-1", model.AttrName: "tmpl.sample.fb_bsp_1.name", model.AttrDescription: "tmpl.sample.fb_bsp_1.description", model.AttrAbbreviation: "tmpl.sample.fb_bsp_1.abbreviation",
					model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.fb_bsp_1.responsible"},
				{TmplKeyCol: "FB-BSP-2", model.AttrName: "tmpl.sample.fb_bsp_2.name", model.AttrDescription: "tmpl.sample.fb_bsp_2.description", model.AttrAbbreviation: "tmpl.sample.fb_bsp_2.abbreviation",
					model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent, model.AttrValidFrom: "01.01.2024", model.AttrResponsible: "tmpl.sample.fb_bsp_2.responsible"},
				{TmplKeyCol: "FB-BSP-3", model.AttrName: "tmpl.sample.fb_bsp_3.name", model.AttrAbbreviation: "tmpl.sample.fb_bsp_3.abbreviation",
					model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent, model.AttrResponsible: "tmpl.sample.fb_bsp_3.responsible"},
			}},
		// Stakeholders with a concern each, so that neither they nor the
		// sample goals become a gap (also not 'goal without stakeholder'
		// later)
		{Target: model.TypeStakeholder,
			Cols: []string{model.AttrName, model.AttrDescription, model.AttrStakeholderKind, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
			Samples: []map[string]string{
				{TmplKeyCol: "SH-BSP-1", model.AttrName: "tmpl.sample.sh_bsp_1.name", model.AttrDescription: "tmpl.sample.sh_bsp_1.description",
					model.AttrStakeholderKind: model.StakeholderExternal, model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent,
					model.AttrResponsible: "tmpl.sample.sh_bsp_1.responsible"},
				{TmplKeyCol: "SH-BSP-2", model.AttrName: "tmpl.sample.sh_bsp_2.name", model.AttrDescription: "tmpl.sample.sh_bsp_2.description",
					model.AttrStakeholderKind: model.StakeholderInternal, model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent,
					model.AttrResponsible: "tmpl.sample.sh_bsp_2.responsible"},
			}},
		{Target: model.TargetRelations,
			Cols: []string{tmplRelType, tmplRelFrom, tmplRelTo, model.AttrDescription},
			Samples: []map[string]string{
				{tmplRelType: model.RelContributesTo, tmplRelFrom: "F-BSP-1", tmplRelTo: "S-BSP-1"},
				{tmplRelType: model.RelContributesTo, tmplRelFrom: "F-BSP-2", tmplRelTo: "S-BSP-2"},
				{tmplRelType: model.RelContributesTo, tmplRelFrom: "S-BSP-3", tmplRelTo: "S-BSP-1"},
				{tmplRelType: model.RelSupports, tmplRelFrom: "A-BSP-1", tmplRelTo: "F-BSP-1", model.AttrDescription: "tmpl.sample.rel_a_bsp_1_f_bsp_1.description"},
				{tmplRelType: model.RelSupports, tmplRelFrom: "A-BSP-2", tmplRelTo: "F-BSP-2"},
				{tmplRelType: model.RelProcesses, tmplRelFrom: "A-BSP-1", tmplRelTo: "D-BSP-1"},
				{tmplRelType: model.RelProcesses, tmplRelFrom: "A-BSP-2", tmplRelTo: "D-BSP-2"},
				{tmplRelType: model.RelExchangesDataWith, tmplRelFrom: "A-BSP-2", tmplRelTo: "A-BSP-1", model.AttrDescription: "tmpl.sample.rel_a_bsp_2_a_bsp_1.description"},
				{tmplRelType: model.RelRunsOn, tmplRelFrom: "A-BSP-1", tmplRelTo: "I-BSP-1"},
				{tmplRelType: model.RelRunsOn, tmplRelFrom: "A-BSP-2", tmplRelTo: "I-BSP-2"},
				{tmplRelType: model.RelRunsOn, tmplRelFrom: "I-BSP-1", tmplRelTo: "H-BSP-1"},
				{tmplRelType: model.RelLocatedIn, tmplRelFrom: "H-BSP-1", tmplRelTo: "L-BSP-1"},
				{tmplRelType: model.RelLocatedIn, tmplRelFrom: "H-BSP-2", tmplRelTo: "L-BSP-1"},
				{tmplRelType: model.RelLocatedIn, tmplRelFrom: "I-BSP-2", tmplRelTo: "L-BSP-2"},
				{tmplRelType: model.RelPerforms, tmplRelFrom: "FB-BSP-1", tmplRelTo: "F-BSP-1"},
				{tmplRelType: model.RelPerforms, tmplRelFrom: "FB-BSP-3", tmplRelTo: "F-BSP-2"},
				{tmplRelType: model.RelPartOf, tmplRelFrom: "FB-BSP-2", tmplRelTo: "FB-BSP-1", model.AttrDescription: "tmpl.sample.rel_fb_bsp_2_fb_bsp_1.description"},
				{tmplRelType: model.RelUses, tmplRelFrom: "FB-BSP-2", tmplRelTo: "A-BSP-2", model.AttrDescription: "tmpl.sample.rel_fb_bsp_2_a_bsp_2.description"},
				{tmplRelType: model.RelHasConcern, tmplRelFrom: "SH-BSP-1", tmplRelTo: "S-BSP-1"},
				{tmplRelType: model.RelHasConcern, tmplRelFrom: "SH-BSP-2", tmplRelTo: "S-BSP-2"},
				{tmplRelType: model.RelHasConcern, tmplRelFrom: "FB-BSP-1", tmplRelTo: "S-BSP-1"},
			}},
	},
}

var Templates = []*importTemplate{&TmplSimple, &TmplInventory}

// TemplateByID returns the template with the level ID id, or nil.
func TemplateByID(id string) *importTemplate {
	for _, t := range Templates {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// TemplateMapping returns a fixed mapping for a sheet whose header row
// matches exactly that of a template sheet with the same target, in the
// form of the saved mappings (Tx.Mapping, key column under "\x00key").
// nil if no template matches. Applies after a saved mapping, in the UI
// (Suggest) and for POST /api/v1/imports (planImport).
func TemplateMapping(target string, headers []string) map[string]string {
	key := MappingKey(target, headers)
	for _, t := range Templates {
		for _, s := range t.Sheets {
			if s.Target != target {
				continue
			}
			lng := ""
			for _, l := range lang.Languages() {
				if MappingKey(s.Target, s.Headers(l.Code)) == key {
					lng = l.Code
					break
				}
			}
			if lng == "" {
				continue
			}
			m, k := s.mapping(lng)
			out := map[string]string{}
			for c, f := range m {
				out[c] = f
			}
			if k != "" {
				out["\x00key"] = k
			}
			return out
		}
	}
	return nil
}

// sheetRef returns a sheet name for a reference in a formula (in single
// quotes if it contains spaces or special characters).
func sheetRef(name string) string {
	for _, r := range name {
		if !(r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r > 127) {
			return "'" + strings.ReplaceAll(name, "'", "''") + "'"
		}
	}
	return name
}
