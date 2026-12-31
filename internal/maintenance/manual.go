// Package maintenance holds manual maintenance in the UI and the maintainers
// with their rights per element, without HTTP. It sits in the layer
// maintenance, above importer and below server.
package maintenance

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Manual maintenance in the UI
//
// What a person enters is a value of the own source "manual" with an
// adjustable priority (default 90). Conflict resolution stays unchanged: a
// later import puts its value next to the manual one, and the higher priority
// wins. All functions work in one transaction (Tx); on an error nothing is
// applied.
// ---------------------------------------------------------------------------

// ensureManualSource creates the source "manual" with the default priority
// if it does not exist yet.
func ensureManualSource(tx store.DataTx) error {
	prio, err := tx.Sources()
	if err != nil {
		return err
	}
	if _, ok := prio[model.ManualSource]; ok {
		return nil
	}
	return tx.SetSource(model.ManualSource, model.ManualPriority)
}

// SetPriority sets the priority of the source "manual" (1 to 100) and logs the change.
func SetPriority(tx store.DataTx, p int, a accounts.Actor) error {
	if p < 1 || p > 100 {
		return model.Reject("priority", "err.priority.range")
	}
	old, existed, err := accounts.SourcePrio(tx, model.ManualSource)
	if err != nil {
		return err
	}
	if existed && old == p {
		return nil
	}
	if !existed {
		old = model.ManualPriority
	}
	if err := tx.SetSource(model.ManualSource, p); err != nil {
		return err
	}
	return a.Log(tx, "priority_changed", model.SourceLabel(lang.Default, model.ManualSource), lang.NewMsg("audit.import.priority_changed", "before", old, "after", p))
}

func loadElement(tx store.DataTx, key string) (*model.Element, *model.TypeDef, error) {
	e, err := tx.Element(key)
	if err != nil {
		return nil, nil, err
	}
	if e == nil {
		return nil, nil, model.Reject("", "err.element.gone", "key", key)
	}
	td := model.TypeByID(e.Type)
	if td == nil {
		return nil, nil, model.Reject("", "err.type.unknown", "type", e.Type)
	}
	return e, td, nil
}

// RemoveValue removes the value of a source; false if there was none.
func RemoveValue(m map[string][]model.Value, attr, src string) bool {
	vals := m[attr]
	for i := range vals {
		if vals[i].Source == src {
			vals = append(vals[:i], vals[i+1:]...)
			if len(vals) == 0 {
				delete(m, attr)
			} else {
				m[attr] = vals
			}
			return true
		}
	}
	return false
}

// HasOtherSource reports whether vals contain a value of a source other than src.
func HasOtherSource(vals []model.Value, src string) bool {
	for _, v := range vals {
		if v.Source != src {
			return true
		}
	}
	return false
}

// SetAttr stores a field value as source "manual".
// It is checked as on import (NormValue). An empty value removes the
// manual value if no other source fills the field; if another source
// delivers a value, "deliberately empty" is stored as the manual value.
func SetAttr(tx store.DataTx, key, attr, raw string, a accounts.Actor) error {
	return SetAttrExpect(tx, key, attr, raw, nil, a)
}

// SetAttrExpect is SetAttr after a preview: with expect it first checks that
// the field still holds the values of the preview.
func SetAttrExpect(tx store.DataTx, key, attr, raw string, expect Expect, a accounts.Actor) error {
	e, td, err := loadElement(tx, key)
	if err != nil {
		return err
	}
	if err := editAllowed(tx, a, key); err != nil {
		return err
	}
	if err := fieldAllowed(tx, a, attr); err != nil {
		return err
	}
	if err := checkExpect(e, expect, attr); err != nil {
		return err
	}
	ad := td.Attr(attr)
	if ad == nil {
		return model.Reject(attr, "err.field.not_at_type", "field", model.AttrArg(attr), "type", model.TypeArg(td.ID))
	}
	if err := ensureManualSource(tx); err != nil {
		return err
	}
	before, err := accounts.ShownValue(tx, e.Attrs[attr])
	if err != nil {
		return err
	}
	changed := false
	if model.Trim(raw) == "" {
		if attr == model.AttrName {
			return model.Reject(attr, "err.name.empty")
		}
		if HasOtherSource(e.Attrs[attr], model.ManualSource) {
			changed = importer.SetValue(e.Attrs, attr, model.ManualSource, "", a.UserID, "", a.Now)
		} else {
			changed = RemoveValue(e.Attrs, attr, model.ManualSource)
		}
	} else {
		v, err := importer.NormValue(ad, raw)
		if err != nil {
			return model.RejectErr(attr, err)
		}
		changed = importer.SetValue(e.Attrs, attr, model.ManualSource, v, a.UserID, "", a.Now)
	}
	if !changed {
		return nil
	}
	if err := putElement(tx, e, attr); err != nil {
		return err
	}
	detail, err := fieldChangedText(tx, attr, before, e.Attrs[attr])
	if err != nil {
		return err
	}
	return a.Log(tx, "field_changed", key, detail)
}

// putElement stores e; a start after the end becomes a rejected input at field
// attr.
func putElement(tx store.DataTx, e *model.Element, attr string) error {
	err := tx.PutElement(e)
	var de *model.DatesError
	if errors.As(err, &de) {
		return model.RejectErr(attr, de)
	}
	return err
}

// fieldChangedText returns the summary text after a new manual value. If the
// resolved value changes, „alt → neu“. Otherwise the text says what the manual
// value does: it equals the resolved value and pins it, or a source with
// higher priority takes precedence and it does not apply.
func fieldChangedText(tx store.DataTx, attr, before string, vals []model.Value) (lang.Msg, error) {
	prio, err := tx.Sources()
	if err != nil {
		return lang.Msg{}, err
	}
	win, _, _ := model.Resolve(prio, vals)
	hand, stored := "", false
	for _, v := range vals {
		if model.IsManualSource(v.Source) {
			hand, stored = v.V, true
		}
	}
	switch {
	case stored && !model.IsManualSource(win.Source):
		return lang.NewMsg("audit.field_hand_overruled", "field", model.AttrArg(attr), "hand", lang.QuoteArg(model.ValueArg(attr, hand)),
			"source", model.SourceArg(win.Source)), nil
	case stored && win.V == before:
		return lang.NewMsg("audit.field_hand_unchanged", "field", model.AttrArg(attr), "hand", lang.QuoteArg(model.ValueArg(attr, hand))), nil
	}
	return lang.NewMsg("audit.field_changed", "field", model.AttrArg(attr), "before", lang.QuoteArg(model.ValueArg(attr, before)),
		"after", lang.QuoteArg(model.ValueArg(attr, win.V))), nil
}

// Discard discards the manual value of a field. After that the value of the
// source with the highest priority applies again.
func Discard(tx store.DataTx, key, attr string, a accounts.Actor) error {
	e, _, err := loadElement(tx, key)
	if err != nil {
		return err
	}
	if err := editAllowed(tx, a, key); err != nil {
		return err
	}
	if err := fieldAllowed(tx, a, attr); err != nil {
		return err
	}
	if attr == model.AttrName && !HasOtherSource(e.Attrs[attr], model.ManualSource) {
		return model.Reject(attr, "err.manual.name_not_discardable")
	}
	var hand string
	for _, v := range e.Attrs[attr] {
		if v.Source == model.ManualSource {
			hand = v.V
		}
	}
	if !RemoveValue(e.Attrs, attr, model.ManualSource) {
		return model.Reject(attr, "err.manual.no_manual_value", "field", model.AttrArg(attr))
	}
	if err := putElement(tx, e, attr); err != nil {
		return err
	}
	now, err := accounts.ShownValue(tx, e.Attrs[attr])
	if err != nil {
		return err
	}
	return a.Log(tx, "field_discarded", key, lang.NewMsg("audit.field_discarded", "field", model.AttrArg(attr), "hand", lang.QuoteArg(model.ValueArg(attr, hand)),
		"now", lang.QuoteArg(model.ValueArg(attr, now))))
}

// SuggestKey suggests a free key: the most frequent prefix of the existing
// keys of this type with the next number; without elements of the type, the
// prefix of the language (keyPrefix).
func SuggestKey(tx store.DataTx, lng, typ string) (string, error) {
	if model.TypeByID(typ) == nil {
		return "", model.Reject("type", "err.type.unknown", "type", typ)
	}
	els, err := tx.Elements()
	if err != nil {
		return "", err
	}
	count := map[string]int{}
	maxNum, width := map[string]int{}, map[string]int{}
	taken := map[string]bool{}
	for _, e := range els {
		taken[e.Key] = true
		if e.Type != typ {
			continue
		}
		if m := model.KeyPattern.FindStringSubmatch(e.Key); m != nil {
			n, _ := strconv.Atoi(m[2])
			count[m[1]]++
			if n > maxNum[m[1]] {
				maxNum[m[1]] = n
			}
			if len(m[2]) > width[m[1]] {
				width[m[1]] = len(m[2])
			}
		}
	}
	prefix, w := model.KeyPrefix(lng, typ), 3
	best := 0
	for p, c := range count {
		if c > best || c == best && p < prefix {
			prefix, best, w = p, c, width[p]
		}
	}
	for n := maxNum[prefix] + 1; ; n++ {
		k := fmt.Sprintf("%s%0*d", prefix, w, n)
		if !taken[k] {
			return k, nil
		}
	}
}

// CreateElement creates a new element. Type, key and name are required; the
// key must not be taken yet.
func CreateElement(tx store.DataTx, typ, key, name string, a accounts.Actor) error {
	return CreateElementWith(tx, typ, key, name, nil, a)
}

// CreateElementWith creates an element like CreateElement and sets further
// fields as manual values in the same transaction (roadmap: name, start, end,
// status). Each value is checked as on import; an error names the field. Empty
// values are skipped.
func CreateElementWith(tx store.DataTx, typ, key, name string, attrs map[string]string, a accounts.Actor) error {
	td := model.TypeByID(typ)
	if td == nil {
		return model.Reject("type", "err.type.missing")
	}
	key, name = model.Trim(key), model.Trim(name)
	switch {
	case key == "":
		return model.Reject("key", "err.key.missing")
	case strings.ContainsAny(key, "|;"):
		return model.Reject("key", "err.key.chars")
	case name == "":
		return model.Reject("name", "err.name.missing")
	}
	ex, err := tx.Element(key)
	if err != nil {
		return err
	}
	if ex != nil {
		return model.Reject("key", "err.key.taken", "key", key, "type", model.TypeArg(ex.Type))
	}
	if err := ensureManualSource(tx); err != nil {
		return err
	}
	e := &model.Element{Key: key, Type: typ, Attrs: map[string][]model.Value{}}
	importer.SetValue(e.Attrs, model.AttrName, model.ManualSource, name, a.UserID, "", a.Now)
	names := make([]string, 0, len(attrs))
	for n := range attrs {
		names = append(names, n)
	}
	sort.Strings(names)
	var fields []lang.Arg
	for _, n := range names {
		raw := model.Trim(attrs[n])
		if n == model.AttrName || raw == "" {
			continue
		}
		ad := td.Attr(n)
		if ad == nil {
			return model.Reject(n, "err.field.not_at_type", "field", model.AttrArg(n), "type", model.TypeArg(td.ID))
		}
		if err := fieldAllowed(tx, a, n); err != nil {
			return err
		}
		v, err := importer.NormValue(ad, raw)
		if err != nil {
			return model.RejectErr(n, err)
		}
		importer.SetValue(e.Attrs, n, model.ManualSource, v, a.UserID, "", a.Now)
		fields = append(fields, lang.ArgOf(lang.NewMsg("audit.field_value", "field", model.AttrArg(n), "value", lang.QuoteArg(model.ValueArg(n, v)))))
	}
	if err := putElement(tx, e, model.AttrEndDate); err != nil {
		return err
	}
	if len(fields) > 0 {
		return a.Log(tx, "element_created", key, lang.NewMsg("audit.element_with_fields", "name", lang.QuoteArg(name), "type", model.TypeArg(td.ID),
			"fields", lang.JoinArg(fields)))
	}
	return a.Log(tx, "element_created", key, lang.NewMsg("audit.element", "name", lang.QuoteArg(name), "type", model.TypeArg(td.ID)))
}

// CreateInitiativeFor creates an element as CreateElementWith and, when
// affects is not empty, in the same transaction an 'affects' relationship from
// it to that element (initiative for a gap). At a gap the effect stays empty,
// no rule suggests one; from the portfolio the person sends effect. An effect
// without affects is rejected.
func CreateInitiativeFor(tx store.DataTx, typ, key, name string, attrs map[string]string, affects, effect string, a accounts.Actor) error {
	if err := CreateElementWith(tx, typ, key, name, attrs, a); err != nil {
		return err
	}
	affects, effect = model.Trim(affects), model.Trim(effect)
	if affects == "" {
		if effect != "" {
			return model.Reject("to", "err.relation.to_missing")
		}
		return nil
	}
	_, err := AddRelation(tx, model.RelAffects, model.Trim(key), affects, map[string]string{model.RelAttrEffect: effect}, a)
	return err
}

// GapInitiativeTypes lists the element types at whose gaps the gap analysis
// offers 'Create initiative for this gap' (CreateInitiativeFor): every type an
// initiative may affect, except initiatives themselves. An initiative for an
// initiative makes little sense; the model still allows 'affects' between
// initiatives. Gap kinds 10 to 13 and conflicts or rings at initiatives are
// thereby left out. Only the button is hidden; the endpoint stays as it is.
func GapInitiativeTypes() []string {
	var out []string
	for _, t := range model.Types {
		if _, ok := model.RelTypeOK(model.RelAffects, model.TypeInitiative, t.ID); ok && t.ID != model.TypeInitiative {
			out = append(out, t.ID)
		}
	}
	return out
}

// GapKindsWithoutInitiative lists the gap kinds at which the gap analysis
// never offers 'Create initiative for this gap', whatever the element type: a
// driver without a goal (kind 14) lacks a goal and a goal without a
// stakeholder (kind 15) lacks a concern, not an initiative. Kinds 18 to 20
// lack a rationale or a rating.
func GapKindsWithoutInitiative() []string {
	return []string{model.GapDriverWithoutGoal, model.GapGoalWithoutStakeholder,
		model.GapDecisionAgainstGrid, model.GapAssessmentAgainstFacts, model.GapApplicationUnassessed}
}

// RelationsOf counts the relations of an element (for the confirmation).
func RelationsOf(tx store.DataTx, key string) (int, error) {
	rels, err := tx.Relations()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rels {
		if r.From == key || r.To == key {
			n++
		}
	}
	return n, nil
}

// DeleteElement deletes an element with all its relations and returns the
// number of relations deleted with it.
func DeleteElement(tx store.DataTx, key string, a accounts.Actor) (int, error) {
	e, _, err := loadElement(tx, key)
	if err != nil {
		return 0, err
	}
	n, err := RelationsOf(tx, key)
	if err != nil {
		return 0, err
	}
	label := accounts.ElementLabel(tx, e)
	if err := tx.DeleteElement(key); err != nil {
		return 0, err
	}
	return n, a.Log(tx, "element_deleted", key, lang.NewMsg("audit.element_deleted", "element", label, "n", n))
}

// AddRelation creates a relation. Only the type combinations of the model are
// allowed; additional data are checked as on import.
func AddRelation(tx store.DataTx, typ, from, to string, attrs map[string]string, a accounts.Actor) (string, error) {
	canon, ok := lang.Recognize(model.RelTypeNames(), lang.RelKey, typ)
	if !ok {
		return "", model.Reject("type", "err.relation.type_missing")
	}
	fe, err := tx.Element(from)
	if err != nil {
		return "", err
	}
	te, err := tx.Element(to)
	if err != nil {
		return "", err
	}
	switch {
	case fe == nil:
		return "", model.Reject("from", "err.relation.from_unknown", "key", from)
	case te == nil:
		return "", model.Reject("to", "err.relation.to_missing")
	case from == to:
		return "", model.Reject("to", "err.relation.self")
	}
	if err := relationAllowed(tx, a, canon, from); err != nil {
		return "", err
	}
	if _, ok := model.RelTypeOK(canon, fe.Type, te.Type); !ok {
		return "", &model.UserError{Field: "type", M: model.RelNotAllowed("err.relation.not_allowed", model.RelArg(canon), fe.Type, te.Type)}
	}
	id := canon + "|" + from + "|" + to
	ex, err := tx.Relation(id)
	if err != nil {
		return "", err
	}
	if ex != nil {
		return "", model.Reject("to", "err.relation.exists")
	}
	if err := ensureManualSource(tx); err != nil {
		return "", err
	}
	r := &model.Relation{ID: id, Type: canon, From: from, To: to, Attrs: map[string][]model.Value{}, CreatedBySource: model.ManualSource}
	for name, raw := range attrs {
		if model.Trim(raw) == "" {
			continue
		}
		var ad *model.AttrDef
		for i := range model.RelAttrs {
			if model.RelAttrs[i].Name == name {
				ad = &model.RelAttrs[i]
			}
		}
		if ad == nil {
			return "", model.Reject(name, "err.relation.attr_unknown", "name", name)
		}
		v, err := importer.NormValue(ad, raw)
		if err != nil {
			return "", model.RejectErr(name, err)
		}
		importer.SetValue(r.Attrs, name, model.ManualSource, v, a.UserID, "", a.Now)
	}
	if err := tx.PutRelation(r); err != nil {
		var ring *model.RingError
		if errors.As(err, &ring) {
			return "", model.RejectErr("to", ring)
		}
		return "", err
	}
	detail := lang.NewMsg("audit.relation", "relation", model.RelArg(canon))
	var extra []lang.Arg
	for _, ad := range model.RelAttrs {
		if vals := r.Attrs[ad.Name]; len(vals) > 0 {
			extra = append(extra, lang.ArgOf(lang.NewMsg("audit.relation_attr", "attr", lang.ArgOf(lang.NewMsg(lang.RelAttrKey(ad.Name))),
				"value", lang.QuoteArg(model.ValueArg(ad.Name, vals[0].V)))))
		}
	}
	if len(extra) > 0 {
		detail = lang.NewMsg("audit.relation_attrs", "relation", model.RelArg(canon), "attrs", lang.JoinArg(extra))
	}
	return id, a.Log(tx, "relation_created", accounts.RelationObject(from, to), detail)
}

// DeleteRelation deletes a relation and logs it.
func DeleteRelation(tx store.DataTx, id string, a accounts.Actor) error {
	r, err := tx.Relation(id)
	if err != nil {
		return err
	}
	if r == nil {
		return model.Reject("", "err.relation.gone")
	}
	if err := relationAllowed(tx, a, r.Type, r.From); err != nil {
		return err
	}
	if err := tx.DeleteRelation(id); err != nil {
		return err
	}
	return a.Log(tx, "relation_deleted", accounts.RelationObject(r.From, r.To), lang.NewMsg("audit.relation", "relation", model.RelArg(r.Type)))
}
