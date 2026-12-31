package importer

import (
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Plausibility check when importing elements: warnings that do not prevent
// applying the import, but point to a probably wrong choice.
//
// (a) The data base is empty, and the file has columns that are fields of
//     another element type, but not of the chosen one. Typical case:
//     an update list (monitoring) is read before the main file; the
//     program suggests an element type and would create all rows as new
//     elements of this type.
// (b) More than half of the keys start with the prefix of another type
//     (A- application, I- IT system … as in keyPrefix, of every language;
//     existing data take precedence if other prefixes are usual there).
// (c) The file still contains sample rows of an import template (key with
//     „BSP“, in English „SAMPLE“, sampleKeyRE in templates.go).
// (d) On the relation sheet: most keys in ‘From’ and ‘To’ exist neither
//     in the stock nor in this import (orderWarning).

// prefixTypes maps key prefixes to element types: first the standard
// prefixes, then per prefix the most frequent type in the existing data.
func prefixTypes(els []*model.Element) map[string]string {
	out := map[string]string{}
	for lng := range lang.Texts() {
		for _, td := range model.Types {
			if p := model.KeyPrefix(lng, td.ID); p != "" {
				out[p] = td.ID
			}
		}
	}
	count := map[string]map[string]int{}
	for _, e := range els {
		m := model.KeyPattern.FindStringSubmatch(e.Key)
		if m == nil || m[1] == "" {
			continue
		}
		if count[m[1]] == nil {
			count[m[1]] = map[string]int{}
		}
		count[m[1]][e.Type]++
	}
	for p, byType := range count {
		best, n := "", 0
		for typ, c := range byType {
			if c > n || c == n && typ < best {
				best, n = typ, c
			}
		}
		out[p] = best
	}
	return out
}

// importWarnings checks an element import (the target is an element type).
// empty: the data base was empty before this sheet.
// sampleSolution is the end of warning (c), the same single and summarised.
const sampleSolution = "warn.import.samples_solution"

// shownKeys returns at most five keys, then „…“.
func shownKeys(keys []string) string {
	if len(keys) > 5 {
		return strings.Join(keys[:5], ", ") + " …"
	}
	return strings.Join(keys, ", ")
}

// importWarnings checks an element import. samples: the sample keys from
// (c); their warning then comes first, so that the multi-sheet import can
// merge them into one (sampleSummary).
// recognizeAttr returns the field of the type that a column heading means
// (key, display text of a language or alias), otherwise "".
func recognizeAttr(td *model.TypeDef, h string) string {
	names := make([]string, len(td.Attrs))
	for i, a := range td.Attrs {
		names[i] = a.Name
	}
	a, _ := lang.Recognize(names, lang.AttrKey, h)
	return a
}

func importWarnings(tx store.DataTx, req Request, headers []string, keys []string, empty bool) (out, samples []string, err error) {
	td := model.TypeByID(req.Target)
	if td == nil || len(keys) == 0 {
		return nil, nil, nil
	}

	// (c) sample rows of an import template are still in the file
	sampleRE := sampleKeyRE()
	for _, k := range keys {
		if sampleRE.MatchString(k) {
			samples = append(samples, k)
		}
	}
	if len(samples) > 0 {
		out = append(out, lang.Tr(req.Lang, "warn.import.samples", "n", len(samples), "keys", shownKeys(samples),
			"solution", lang.NewMsg(sampleSolution)))
	}

	// sheet name „Organisation“, but not chosen as business units
	if h := SheetNameHint(req.Sheet, false); h != nil && req.Target != model.TypeBusinessUnit {
		out = append(out, h.In(req.Lang))
	}

	// (a) empty data base and columns of another type
	if empty {
		var foreign []lang.Msg
		for _, h := range headers {
			if h == "" || h == req.KeyColumn || req.Mapping[h] != "" || recognizeAttr(td, h) != "" {
				continue
			}
			var of []lang.Arg
			for _, t := range model.Types {
				if t.ID != td.ID && recognizeAttr(&t, h) != "" {
					of = append(of, lang.QuoteArg(model.TypeArg(t.ID)))
				}
			}
			if len(of) > 0 {
				foreign = append(foreign, lang.NewMsg("warn.import.foreign_column", "column", h, "types", lang.ListArg(of)))
			}
		}
		if len(foreign) > 0 {
			out = append(out, lang.Tr(req.Lang, "warn.import.foreign", "n", len(foreign), "columns", lang.ListArg(foreign),
				"type", model.TypeArg(td.ID), "count", len(keys)))
		}
	}

	// (b) keys point to another type
	els, err := tx.Elements()
	if err != nil {
		return nil, nil, err
	}
	ptypes := prefixTypes(els)
	other := map[string]int{} // prefix -> count, other types only
	n := 0
	for _, k := range keys {
		m := model.KeyPattern.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		if t, ok := ptypes[m[1]]; ok && t != td.ID {
			other[m[1]]++
			n++
		}
	}
	if n*2 > len(keys) {
		var ps []string
		for p := range other {
			ps = append(ps, p)
		}
		sort.Slice(ps, func(i, j int) bool {
			return other[ps[i]] > other[ps[j]] || other[ps[i]] == other[ps[j]] && ps[i] < ps[j]
		})
		var parts []lang.Arg
		for _, p := range ps {
			parts = append(parts, lang.ArgOf(lang.NewMsg("warn.import.prefix_part", "count", other[p], "prefix", p, "type", model.TypeArg(ptypes[p]))))
		}
		out = append(out, lang.Tr(req.Lang, "warn.import.prefix", "count", n, "n", len(keys), "parts", lang.JoinArg(parts),
			"type", model.TypeArg(td.ID)))
	}
	return out, samples, nil
}

// orderWarning returns warning (d) on the relation sheet. If most keys from
// ‘From’ and ‘To’ (counted distinct) occur neither in the stock nor in this
// import, the elements have probably not been read yet. Elements of earlier
// sheets of the same import are already in the transaction; keys rejected in
// the same import (req.Rejected) count as occurring, unknownEnd names their
// rows.
func orderWarning(tx store.DataTx, req Request, ends []string) (string, error) {
	seen := map[string]bool{}
	var missing []string
	for _, k := range ends {
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		if _, ok := req.Rejected[k]; ok {
			continue
		}
		e, err := tx.Element(k)
		if err != nil {
			return "", err
		}
		if e == nil {
			missing = append(missing, k)
		}
	}
	if len(missing)*2 <= len(seen) {
		return "", nil
	}
	sort.Strings(missing)
	return lang.Tr(req.Lang, "warn.import.order", "count", len(missing), "n", len(seen), "keys", shownKeys(missing)), nil
}
