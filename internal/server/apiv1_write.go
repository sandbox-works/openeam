package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Write endpoints under /api/v1
//
// Writing needs a delivery key and always happens under its
// source; there is no source in the request. Checking values
// (NormValue), saving (SetValue) and the conflict rule (resolve) are
// the same as in the Excel import and in manual maintenance.
//
// - The source needs a priority. If it is missing (for example after 'Delete
//   all data'), every delivery is rejected with 409 source_without_priority
//   until an administrator sets it again.
// - Element types: a restricted key writes only its types;
//   for relationships this applies to both ends (403 type_not_allowed).
// - Repetitions do no harm: same value = 'unchanged', without a
//   new time; relationships are identified by type, from and to.
// - A program can delete only relationships entirely that its source
//   created and on which no other source has values. Otherwise it
//   only withdraws the values of its source.
// ---------------------------------------------------------------------------

const apiBulkMax = 5000 // entries per bulk delivery (elements and relationships)

// apiStatus is an error with HTTP status and code for the write endpoints.
type apiStatus struct {
	Status int
	Code   string
	M      lang.Msg
	Field  string
	Errors []ProblemItem // single rejected entries (bulk delivery, file import)
}

func (e *apiStatus) Error() string     { return e.M.In(lang.Default) }
func (e *apiStatus) Message() lang.Msg { return e.M }

// apiReject returns a rejection with status, fixed code, field and message from the
// language file; displayed according to Accept-Language (apiWriteFail).
func apiReject(status int, code, field, key string, kv ...any) error {
	return &apiStatus{Status: status, Code: code, Field: field, M: lang.NewMsg(key, kv...)}
}

// apiWriteFail answers errors of the write endpoints.
func apiWriteFail(w http.ResponseWriter, r *http.Request, err error) {
	var st *apiStatus
	if errors.As(err, &st) {
		writeProblem(w, r, Problem{Status: st.Status, Code: st.Code, Detail: st.M.In(apiLang(r)), Field: st.Field, Errors: st.Errors})
		return
	}
	apiError(w, r, err)
}

// deliverer holds the delivery key, source and time of a request.
type deliverer struct {
	token  *model.APIToken
	source string
	prio   map[string]int
	actor  accounts.Actor
	lang   string // language of the texts according to Accept-Language (apiLang)
}

// newDeliverer checks the source of the key: never 'manual', the priority
// must be set.
func newDeliverer(tx store.DataTx, r *http.Request) (*deliverer, error) {
	ta := requestAPIToken(r)
	if ta == nil || ta.Token.Role != model.TokenDeliver || ta.Token.Source == "" {
		return nil, apiReject(403, "forbidden", "", "err.api.deliver_only")
	}
	src := ta.Token.Source
	if model.IsManualSource(src) {
		return nil, apiReject(403, "foreign_source", "", "err.api.manual_source", "source", model.SourceArg(model.ManualSource))
	}
	prio, err := tx.Sources()
	if err != nil {
		return nil, err
	}
	if _, ok := prio[src]; !ok {
		return nil, apiReject(409, "source_without_priority", "", "err.api.source_without_priority", "source", src)
	}
	return &deliverer{token: ta.Token, source: src, prio: prio, actor: actorOf(r), lang: apiLang(r)}, nil
}

func (d *deliverer) typeAllowed(typ string) error {
	if accounts.TokenAllowed(d.token, accounts.ActAPIDeliver, typ) {
		return nil
	}
	return apiReject(403, "type_not_allowed", "type", "err.api.type_not_allowed", "allowed", accounts.TypesArg(d.token.Types), "type", model.TypeArg(typ))
}

// apiValue reads a value from JSON. Text, number or null (null = withdraw the value
// of this source).
func apiValue(raw json.RawMessage) (v string, null bool, err error) {
	s := strings.TrimSpace(string(raw))
	switch {
	case s == "null":
		return "", true, nil
	case strings.HasPrefix(s, `"`):
		err = json.Unmarshal(raw, &v)
		return v, false, err
	case s == "true" || s == "false":
		return "", false, lang.NewError("err.api.value_bool")
	}
	if _, e := strconv.ParseFloat(s, 64); e == nil {
		return s, false, nil
	}
	return "", false, lang.NewError("err.api.value_kind")
}

// APIItem is an element in a delivery.
type APIItem struct {
	Key   string                     `json:"key"`
	Type  string                     `json:"type"`
	Attrs map[string]json.RawMessage `json:"attrs"`
}

// APIRelItem is a relationship in a delivery.
type APIRelItem struct {
	Type  string                     `json:"type"`
	From  string                     `json:"from"`
	To    string                     `json:"to"`
	Attrs map[string]json.RawMessage `json:"attrs"`
}

// APIWriteResult is the result for one entry.
type APIWriteResult struct {
	Status  string   `json:"status"` // new, changed, unchanged
	Key     string   `json:"key,omitempty"`
	ID      string   `json:"id,omitempty"` // relationship
	Changes []string `json:"changes"`      // always present, empty if nothing changed
	// stored: a value of this source was saved or withdrawn.
	// 'changed' means, as in the Excel import: the resolved value changes.
	stored bool
	notes  []lang.Msg // changes for the audit log, with display texts instead of keys
}

// deliverElement writes the values of an element under the source of the
// key. Input errors are *apiStatus.
func (d *deliverer) deliverElement(tx store.DataTx, it APIItem) (APIWriteResult, []importer.Touch, error) {
	key, typ := model.Trim(it.Key), model.Trim(it.Type)
	res := APIWriteResult{Key: key, Changes: []string{}}
	if key == "" {
		return res, nil, apiReject(400, "invalid_value", "key", "err.api.key_empty")
	}
	td := model.TypeByID(typ)
	if td == nil {
		return res, nil, apiReject(400, "unknown_type", "type", "err.api.element_type_unknown", "type", typ)
	}
	if err := d.typeAllowed(typ); err != nil {
		return res, nil, err
	}
	ex, err := tx.Element(key)
	if err != nil {
		return res, nil, err
	}
	if ex != nil && ex.Type != typ {
		return res, nil, apiReject(409, "conflict", "type", "err.api.key_other_type", "key", key, "type", model.TypeArg(ex.Type))
	}
	set, drop := map[string]string{}, []string{}
	var errs []lang.Arg
	names := make([]string, 0, len(it.Attrs))
	for n := range it.Attrs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		ad := td.Attr(name)
		if ad == nil {
			errs = append(errs, lang.ArgOf(lang.NewMsg("err.import.attr_not_at_type", "attr", name, "type", model.TypeArg(td.ID))))
			continue
		}
		if accounts.FieldRight(name) != "" { // also null: a key neither sets nor withdraws it
			return res, nil, apiReject(400, "field_not_deliverable", "attrs", "err.api.field_not_deliverable", "attr", name)
		}
		raw, null, err := apiValue(it.Attrs[name])
		if err != nil {
			errs = append(errs, lang.ArgOf(lang.NewMsg("err.api.attr_value", "attr", name, "error", err)))
			continue
		}
		if null || model.Trim(raw) == "" {
			drop = append(drop, name)
			continue
		}
		v, err := importer.NormValueKey(ad, raw)
		if err != nil {
			errs = append(errs, lang.ArgOf(err))
			continue
		}
		set[name] = v
	}
	if len(errs) > 0 {
		return res, nil, apiReject(400, "invalid_value", "attrs", "fmt.text", "text", lang.JoinArgSep("fmt.join.groups", errs))
	}
	isNew := ex == nil
	if isNew {
		if set[model.AttrName] == "" {
			return res, nil, apiReject(400, "invalid_value", "attrs", "err.api.name_missing", "field", model.AttrName)
		}
		ex = &model.Element{Key: key, Type: typ, Attrs: map[string][]model.Value{}}
	}
	var touched []importer.Touch
	changed := false
	for _, ad := range td.Attrs {
		before := model.ResolvedV(d.prio, ex.Attrs, ad.Name)
		did := false
		if v, ok := set[ad.Name]; ok {
			did = importer.SetValue(ex.Attrs, ad.Name, d.source, v, d.actor.UserID, model.ViaDelivery, d.actor.Now)
			touched = append(touched, importer.Touch{Rel: false, Key: key, Attr: ad.Name})
		} else if slices.Contains(drop, ad.Name) {
			did = maintenance.RemoveValue(ex.Attrs, ad.Name, d.source)
		}
		if !did {
			continue
		}
		res.stored = true
		if after := model.ResolvedV(d.prio, ex.Attrs, ad.Name); after != before && !isNew {
			changed = true
			res.Changes = append(res.Changes, fmt.Sprintf("%s: %s → %s", ad.Name, importer.OrDash(before), importer.OrDash(after)))
			res.notes = append(res.notes, importer.ChangeMsg(ad.Name, before, after))
		}
	}
	switch {
	case isNew:
		res.Status, res.stored = model.WriteNew, true
	case changed:
		res.Status = model.WriteChanged
	default:
		res.Status = model.WriteUnchanged
	}
	if !res.stored {
		return res, touched, nil
	}
	return res, touched, datesReject(tx.PutElement(ex))
}

// datesReject turns a start after the end into 400 start_after_end; other
// errors pass through.
func datesReject(err error) error {
	var de *model.DatesError
	if errors.As(err, &de) {
		return apiReject(400, "start_after_end", "attrs", "fmt.text", "text", de.Message())
	}
	return err
}

// relEnds checks the type and ends of a relationship.
func (d *deliverer) relEnds(tx store.DataTx, typ, from, to string) (string, error) {
	canon := ""
	for _, rt := range model.RelTypes {
		if rt.Name == model.Trim(typ) { // keys only
			canon = rt.Name
		}
	}
	if canon == "" {
		return "", apiReject(400, "unknown_type", "type", "err.api.relation_type_unknown", "type", typ)
	}
	var types []string
	for _, k := range []struct{ field, key string }{{"from", from}, {"to", to}} {
		e, err := tx.Element(model.Trim(k.key))
		if err != nil {
			return "", err
		}
		if e == nil {
			return "", apiReject(404, "not_found", k.field, "err.api.element_unknown", "key", k.key)
		}
		if err := d.typeAllowed(e.Type); err != nil {
			return "", apiReject(403, "type_not_allowed", k.field, "err.api.type_not_allowed_end", "reason", err, "key", e.Key, "type", model.TypeArg(e.Type))
		}
		types = append(types, e.Type)
	}
	if _, ok := model.RelTypeOK(canon, types[0], types[1]); !ok {
		return "", apiReject(400, "relation_not_allowed", "type", "fmt.text", "text", model.RelNotAllowed("err.relation.not_allowed", lang.Arg{V: canon}, types[0], types[1]))
	}
	return canon + "|" + model.Trim(from) + "|" + model.Trim(to), nil
}

// deliverRelation creates a relationship or sets its values under the
// source of the key.
func (d *deliverer) deliverRelation(tx store.DataTx, it APIRelItem) (APIWriteResult, []importer.Touch, error) {
	id, err := d.relEnds(tx, it.Type, it.From, it.To)
	if err != nil {
		return APIWriteResult{}, nil, err
	}
	res := APIWriteResult{ID: id, Changes: []string{}}
	set, drop := map[string]string{}, []string{}
	var errs []lang.Arg
	for name, raw := range it.Attrs {
		var ad *model.AttrDef
		for i := range model.RelAttrs {
			if model.RelAttrs[i].Name == name {
				ad = &model.RelAttrs[i]
			}
		}
		if ad == nil {
			errs = append(errs, lang.ArgOf(lang.NewMsg("err.api.relation_attr_unknown", "attr", name)))
			continue
		}
		s, null, err := apiValue(raw)
		if err != nil {
			errs = append(errs, lang.ArgOf(lang.NewMsg("err.api.attr_value", "attr", name, "error", err)))
			continue
		}
		if null || model.Trim(s) == "" {
			drop = append(drop, name)
			continue
		}
		v, err := importer.NormValueKey(ad, s)
		if err != nil {
			errs = append(errs, lang.ArgOf(err))
			continue
		}
		set[name] = v
	}
	if len(errs) > 0 {
		sort.Slice(errs, func(i, j int) bool { return errs[i].In(lang.Default) < errs[j].In(lang.Default) })
		return res, nil, apiReject(400, "invalid_value", "attrs", "fmt.text", "text", lang.JoinArgSep("fmt.join.groups", errs))
	}
	rel, err := tx.Relation(id)
	if err != nil {
		return res, nil, err
	}
	isNew := rel == nil
	if isNew {
		parts := strings.SplitN(id, "|", 3)
		rel = &model.Relation{ID: id, Type: parts[0], From: parts[1], To: parts[2], Attrs: map[string][]model.Value{}, CreatedBySource: d.source}
	}
	var touched []importer.Touch
	changed := false
	for _, ad := range model.RelAttrs {
		before := model.ResolvedV(d.prio, rel.Attrs, ad.Name)
		did := false
		if v, ok := set[ad.Name]; ok {
			did = importer.SetValue(rel.Attrs, ad.Name, d.source, v, d.actor.UserID, model.ViaDelivery, d.actor.Now)
			touched = append(touched, importer.Touch{Rel: true, Key: id, Attr: ad.Name})
		} else if slices.Contains(drop, ad.Name) {
			did = maintenance.RemoveValue(rel.Attrs, ad.Name, d.source)
		}
		if did {
			res.stored = true
			if after := model.ResolvedV(d.prio, rel.Attrs, ad.Name); after != before && !isNew {
				changed = true
				res.Changes = append(res.Changes, fmt.Sprintf("%s: %s → %s", ad.Name, importer.OrDash(before), importer.OrDash(after)))
				res.notes = append(res.notes, importer.ChangeMsg(ad.Name, before, after))
			}
		}
	}
	switch {
	case isNew:
		res.Status, res.stored = model.WriteNew, true
	case changed:
		res.Status = model.WriteChanged
	default:
		res.Status = model.WriteUnchanged
	}
	if !res.stored {
		return res, touched, nil
	}
	if err := tx.PutRelation(rel); err != nil {
		var ring *model.RingError
		if errors.As(err, &ring) {
			return res, nil, apiReject(400, "ring_in_hierarchy", "to", "fmt.text", "text", ring.Message())
		}
		return res, nil, err
	}
	return res, touched, nil
}

// conflictsOf returns the conflicts on the touched fields, as in the import.
func conflictsOf(tx store.DataTx, lng string, prio map[string]int, touched []importer.Touch) ([]importer.ConflictInfo, error) {
	out := []importer.ConflictInfo{}
	seen := map[importer.Touch]bool{}
	for _, t := range touched {
		if seen[t] {
			continue
		}
		seen[t] = true
		c, err := importer.ConflictAt(tx, lng, prio, t)
		if err != nil {
			return out, err
		}
		if c != nil {
			out = append(out, *c)
		}
	}
	return out, nil
}

func tokenObjectOf(k *model.APIToken) string { return tokenRef(k).In(lang.Default) }

// tokenRef returns "key ‘Monitoring’ (eak_…)" as a value of a message.
func tokenRef(k *model.APIToken) lang.Msg {
	return lang.NewMsg("audit.token_ref", "label", k.Label, "id", accounts.TokenPrefix+k.ID)
}

// deliveryDetail returns the summary text of a delivery with status, source, changes
// and key.
func (d *deliverer) deliveryDetail(res APIWriteResult) lang.Msg {
	m := lang.NewMsg("audit.api.delivery", "status", lang.NewMsg("write."+res.Status), "source", d.source)
	if len(res.notes) > 0 {
		m = lang.NewMsg("audit.api.delivery_changes", "status", lang.NewMsg("write."+res.Status), "source", d.source, "notes", lang.JoinArgSep("fmt.join.groups", lang.MsgArgs(res.notes)))
	}
	return lang.NewMsg("audit.with_token", "detail", m, "token", tokenRef(d.token))
}

// ---------------------------------------------------------------------------
// Endpoints
// ---------------------------------------------------------------------------

// APIElementWrite is the response of PUT /api/v1/elements/{key}.
type APIElementWrite struct {
	APIWriteResult
	Conflicts []importer.ConflictInfo `json:"conflicts"`
	Element   APIElement              `json:"element"`
}

// APIRelationWrite is the response of PUT /api/v1/relations.
type APIRelationWrite struct {
	APIWriteResult
	Conflicts []importer.ConflictInfo `json:"conflicts"`
	Relation  APIRelation             `json:"relation"`
}

// APIRelationDelete is the response of DELETE /api/v1/relations.
type APIRelationDelete struct {
	ID        string   `json:"id"`
	Deleted   bool     `json:"deleted"`   // relationship deleted entirely
	Withdrawn []string `json:"withdrawn"` // withdrawn values, if it stays
	Reason    string   `json:"reason,omitempty"`
}

// APIBulkRequest is the body of POST /api/v1/elements/bulk.
type APIBulkRequest struct {
	Items     []APIItem    `json:"items"`
	Relations []APIRelItem `json:"relations"`
	Preview   bool         `json:"preview"` // check only, save nothing
	Atomic    bool         `json:"atomic"`  // all or nothing
}

// APIBulkResult is the response of a bulk delivery.
type APIBulkResult struct {
	Preview   bool                    `json:"preview"`
	Atomic    bool                    `json:"atomic"`
	Saved     bool                    `json:"saved"` // was saved
	New       int                     `json:"new"`
	Changed   int                     `json:"changed"`
	Unchanged int                     `json:"unchanged"`
	Errors    int                     `json:"errors"`
	Items     []APIWriteResult        `json:"items"`     // per element, in the order of the request (faulty ones with status "error")
	Relations []APIWriteResult        `json:"relations"` // per relationship
	Problems  []ProblemItem           `json:"problems"`  // rejected entries
	Conflicts []importer.ConflictInfo `json:"conflicts"`
}

var errRollback = errors.New("rollback")

func (sv *Server) apiV1WriteRoutes(mux *http.ServeMux) {
	apiRateClass["POST /api/v1/elements/bulk"] = rateImport

	// Upsert of an element
	mux.HandleFunc("PUT /api/v1/elements/{key}", func(w http.ResponseWriter, r *http.Request) {
		var in APIItem
		if !readBody(w, r, &in) {
			return
		}
		in.Key = r.PathValue("key")
		var out APIElementWrite
		err := sv.data(r).Update(func(tx store.DataTx) error {
			d, err := newDeliverer(tx, r)
			if err != nil {
				return err
			}
			res, touched, err := d.deliverElement(tx, in)
			if err != nil {
				return err
			}
			out.APIWriteResult = res
			if out.Conflicts, err = conflictsOf(tx, d.lang, d.prio, touched); err != nil {
				return err
			}
			if res.stored {
				if err := d.actor.Log(tx, "api_delivery", in.Key, d.deliveryDetail(res)); err != nil {
					return err
				}
			}
			e, err := tx.Element(in.Key)
			if err != nil {
				return err
			}
			c, err := loadReadCtx(tx, apiLang(r))
			if err != nil {
				return err
			}
			dv, err := loadDerived(tx, c.prio, apiLang(r), apiToday(), 12)
			if err != nil {
				return err
			}
			out.Element = c.element(e, dv, true)
			return nil
		})
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		status := 200
		if out.Status == model.WriteNew {
			status = 201
			w.Header().Set("Location", "/api/v1/elements/"+urlPathEscape(in.Key))
		}
		writeJSON(w, status, out)
	})

	// Withdraw all values of this source on an element
	mux.HandleFunc("DELETE /api/v1/elements/{key}", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		err := sv.data(r).Update(func(tx store.DataTx) error {
			d, err := newDeliverer(tx, r)
			if err != nil {
				return err
			}
			e, err := tx.Element(key)
			if err != nil {
				return err
			}
			if e == nil {
				return apiReject(404, "not_found", "", "err.api.element_unknown", "key", key)
			}
			if err := d.typeAllowed(e.Type); err != nil {
				return err
			}
			var gone []string
			for attr := range e.Attrs {
				if accounts.FieldRight(attr) != "" {
					continue // imported by an administrator under the same source; not the key's to withdraw
				}
				if maintenance.RemoveValue(e.Attrs, attr, d.source) {
					gone = append(gone, attr)
				}
			}
			if len(gone) == 0 {
				return apiReject(404, "not_found", "", "err.api.no_values_of_source", "key", key, "source", d.source)
			}
			sort.Strings(gone)
			if err := datesReject(tx.PutElement(e)); err != nil {
				return err
			}
			return d.actor.Log(tx, "api_withdrawal", key, lang.NewMsg("audit.api.withdrawn", "source", d.source,
				"fields", lang.JoinArg(importer.LabelsOf(gone, lang.AttrKey)), "token", tokenRef(d.token)))
		})
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		w.WriteHeader(204)
	})

	// Upsert of a relationship
	mux.HandleFunc("PUT /api/v1/relations", func(w http.ResponseWriter, r *http.Request) {
		var in APIRelItem
		if !readBody(w, r, &in) {
			return
		}
		var out APIRelationWrite
		err := sv.data(r).Update(func(tx store.DataTx) error {
			d, err := newDeliverer(tx, r)
			if err != nil {
				return err
			}
			res, touched, err := d.deliverRelation(tx, in)
			if err != nil {
				return err
			}
			out.APIWriteResult = res
			if out.Conflicts, err = conflictsOf(tx, d.lang, d.prio, touched); err != nil {
				return err
			}
			rel, err := tx.Relation(res.ID)
			if err != nil {
				return err
			}
			c, err := loadReadCtx(tx, apiLang(r))
			if err != nil {
				return err
			}
			out.Relation = c.relation(rel, true)
			if !res.stored {
				return nil
			}
			action := "api_delivery"
			return d.actor.Log(tx, action, relObject(rel), d.deliveryDetail(res))
		})
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		status := 200
		if out.Status == model.WriteNew {
			status = 201
		}
		writeJSON(w, status, out)
	})

	// Delete a relationship (own) or withdraw own values
	mux.HandleFunc("DELETE /api/v1/relations", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		var out APIRelationDelete
		err := sv.data(r).Update(func(tx store.DataTx) error {
			d, err := newDeliverer(tx, r)
			if err != nil {
				return err
			}
			for _, p := range []string{"type", "from", "to"} {
				if model.Trim(qs.Get(p)) == "" {
					return apiReject(400, "invalid_value", p, "err.api.relation_param_missing", "param", p)
				}
			}
			id, err := d.relEnds(tx, qs.Get("type"), qs.Get("from"), qs.Get("to"))
			if err != nil {
				return err
			}
			rel, err := tx.Relation(id)
			if err != nil {
				return err
			}
			if rel == nil {
				return apiReject(404, "not_found", "", "err.api.relation_unknown")
			}
			out.ID, out.Withdrawn = id, []string{}
			other := false
			for _, vals := range rel.Attrs {
				other = other || maintenance.HasOtherSource(vals, d.source)
			}
			if rel.CreatedBySource == d.source && !other {
				if err := tx.DeleteRelation(id); err != nil {
					return err
				}
				out.Deleted = true
				return d.actor.Log(tx, "api_withdrawal", relObject(rel), lang.NewMsg("audit.api.relation_deleted", "source", d.source, "token", tokenRef(d.token)))
			}
			for attr := range rel.Attrs {
				if maintenance.RemoveValue(rel.Attrs, attr, d.source) {
					out.Withdrawn = append(out.Withdrawn, attr)
				}
			}
			if len(out.Withdrawn) == 0 {
				return apiReject(403, "foreign_source", "", "err.api.relation_foreign", "source", d.source)
			}
			sort.Strings(out.Withdrawn)
			out.Reason = lang.T(d.lang, "api.relation_kept")
			if err := tx.PutRelation(rel); err != nil {
				return err
			}
			return d.actor.Log(tx, "api_withdrawal", relObject(rel), lang.NewMsg("audit.api.withdrawn", "source", d.source,
				"fields", lang.JoinArg(importer.LabelsOf(out.Withdrawn, lang.RelAttrKey)), "token", tokenRef(d.token)))
		})
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})

	// Bulk delivery
	mux.HandleFunc("POST /api/v1/elements/bulk", func(w http.ResponseWriter, r *http.Request) {
		var in APIBulkRequest
		if !readBody(w, r, &in) {
			return
		}
		if n := len(in.Items) + len(in.Relations); n > apiBulkMax {
			problem(w, r, 413, "payload_too_large", "err.api.bulk_too_many", "max", apiBulkMax, "n", n)
			return
		}
		if len(in.Items)+len(in.Relations) == 0 {
			writeProblem(w, r, Problem{Status: 400, Code: "invalid_value", Field: "items", Detail: lang.Tr(apiLang(r), "err.api.bulk_empty")})
			return
		}
		out := APIBulkResult{Preview: in.Preview, Atomic: in.Atomic, Items: []APIWriteResult{}, Relations: []APIWriteResult{},
			Problems: []ProblemItem{}, Conflicts: []importer.ConflictInfo{}}
		work := func(tx store.DataTx) error {
			d, err := newDeliverer(tx, r)
			if err != nil {
				return err
			}
			var touched []importer.Touch
			count := func(res APIWriteResult) {
				switch res.Status {
				case model.WriteNew:
					out.New++
				case model.WriteChanged:
					out.Changed++
				case model.WriteUnchanged:
					out.Unchanged++
				}
			}
			bad := func(i int, key string, err error) error {
				var st *apiStatus
				if !errors.As(err, &st) {
					return err
				}
				out.Errors++
				out.Problems = append(out.Problems, ProblemItem{Index: i, Key: key, Code: st.Code, Detail: st.M.In(apiLang(r))})
				return nil
			}
			for i, it := range in.Items {
				res, t, err := d.deliverElement(tx, it)
				if err != nil {
					if err := bad(i, it.Key, err); err != nil {
						return err
					}
					out.Items = append(out.Items, APIWriteResult{Status: model.WriteError, Key: it.Key, Changes: []string{}})
					continue
				}
				count(res)
				touched = append(touched, t...)
				out.Items = append(out.Items, res)
			}
			for i, it := range in.Relations {
				res, t, err := d.deliverRelation(tx, it)
				if err != nil {
					if err := bad(len(in.Items)+i, it.Type+"|"+it.From+"|"+it.To, err); err != nil {
						return err
					}
					out.Relations = append(out.Relations, APIWriteResult{Status: model.WriteError, ID: it.Type + "|" + it.From + "|" + it.To, Changes: []string{}})
					continue
				}
				count(res)
				touched = append(touched, t...)
				out.Relations = append(out.Relations, res)
			}
			if out.Conflicts, err = conflictsOf(tx, d.lang, d.prio, touched); err != nil {
				return err
			}
			if in.Preview || (in.Atomic && out.Errors > 0) {
				return errRollback
			}
			out.Saved = true
			if err := tx.AddImport(model.ImportLog{Time: d.actor.Now, File: lang.T(lang.Default, "audit.api.object"), Sheet: tokenObjectOf(d.token), Source: d.source,
				Target: "api", New: out.New, Changed: out.Changed, Unchanged: out.Unchanged, Errors: out.Errors,
				Conflicts: len(out.Conflicts), User: d.actor.UserID, Kind: model.ViaDelivery}); err != nil {
				return err
			}
			return d.actor.Log(tx, "import", lang.T(lang.Default, "audit.api.object")+" / "+tokenObjectOf(d.token), lang.NewMsg("audit.api.batch_summary",
				"source", d.source, "new", out.New, "changed", out.Changed, "unchanged", out.Unchanged, "errors", out.Errors,
				"conflicts", lang.NewMsg("fmt.count.conflicts", "n", len(out.Conflicts))))
		}
		err := sv.data(r).Update(work)
		if errors.Is(err, errRollback) {
			err = nil
		}
		if err != nil {
			apiWriteFail(w, r, err)
			return
		}
		if in.Atomic && out.Errors > 0 && !in.Preview {
			writeProblem(w, r, Problem{Status: 400, Code: "invalid_value", Errors: out.Problems,
				Detail: lang.Tr(apiLang(r), "err.api.bulk_atomic", "errors", out.Errors, "n", len(in.Items)+len(in.Relations))})
			return
		}
		writeJSON(w, 200, out)
	})
}

func relObject(r *model.Relation) string {
	return lang.RelLabel(lang.Default, r.Type) + ": " + r.From + " → " + r.To
}

func urlPathEscape(s string) string {
	return strings.NewReplacer("%", "%25", "/", "%2F", "?", "%3F", "#", "%23", " ", "%20").Replace(s)
}
