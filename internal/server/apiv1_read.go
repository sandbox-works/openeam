package server

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Read endpoints under /api/v1
//
// The handlers are thin: conflict rule (resolve), target state (buildPicture),
// criticality (derivedCrits), gaps (analyzeGaps) and graph (buildGraph) are
// the same functions as for the UI.
//
// Pages are cut in memory: all elements are loaded, sorted and filtered
// per request. For the size of an SME (a few
// thousand elements) that is enough; pages in the database are possible later.
// ---------------------------------------------------------------------------

// APIElement is an element in the response. attrs: resolved values.
type APIElement struct {
	Key       string                `json:"key"`
	Type      string                `json:"type"`
	Name      string                `json:"name"`
	Attrs     map[string]string     `json:"attrs"`
	Derived   map[string]any        `json:"derived"`
	Reasons   map[string]string     `json:"reasons"`          // reason per derived value, otherwise empty
	Conflicts []string              `json:"conflicts"`        // attributes on which sources contradict each other
	ChangedAt time.Time             `json:"changedAt"`        // latest delivery of a value
	Origin    map[string][]APIValue `json:"origin,omitempty"` // only with detail=origin
}

// APIValue is one value of a source (origin).
type APIValue struct {
	Source   string    `json:"source"`
	Value    string    `json:"value"`
	Priority int       `json:"priority"`
	At       time.Time `json:"at"`
	By       string    `json:"by,omitempty"` // display name of the account
	Valid    bool      `json:"valid"`        // this value is the resolved one
	Via      string    `json:"via"`          // way: import (file), delivery via the API or manual (UI)
}

// valueWay returns the way of a value for the API.
func valueWay(v model.Value) string {
	switch {
	case v.Via == model.ViaDelivery:
		return model.ViaDelivery
	case v.Source == model.ManualSource:
		return model.ViaManual
	}
	return model.LogImport
}

// APIRelation is a relationship in the response.
type APIRelation struct {
	ID              string                `json:"id"`
	Type            string                `json:"type"`
	From            string                `json:"from"`
	To              string                `json:"to"`
	Attrs           map[string]string     `json:"attrs"`
	Conflicts       []string              `json:"conflicts"`
	CreatedBySource string                `json:"createdBySource,omitempty"`
	Origin          map[string][]APIValue `json:"origin,omitempty"`
}

// apiReadCtx holds what all read endpoints need, loaded once per request.
type apiReadCtx struct {
	prio  map[string]int
	names map[string]string
	lng   string // language of the texts for people (Accept-Language)
}

func loadReadCtx(tx store.DataTx, lng string) (*apiReadCtx, error) {
	prio, err := tx.Sources()
	if err != nil {
		return nil, err
	}
	names, err := accounts.UserNames(tx, lng)
	if err != nil {
		return nil, err
	}
	return &apiReadCtx{prio: prio, names: names, lng: lng}, nil
}

// values returns resolved values, conflicts, the latest time and, on request, the
// origin of all values.
func (c *apiReadCtx) values(m map[string][]model.Value, origin bool) (attrs map[string]string, conflicts []string, changed time.Time, org map[string][]APIValue) {
	attrs, conflicts = map[string]string{}, []string{}
	if origin {
		org = map[string][]APIValue{}
	}
	for name, vals := range m {
		w, alt, ok := model.Resolve(c.prio, vals)
		if !ok {
			continue
		}
		attrs[name] = w.V
		if len(alt) > 0 {
			conflicts = append(conflicts, name)
		}
		for _, x := range vals {
			if x.At.After(changed) {
				changed = x.At
			}
			if origin {
				org[name] = append(org[name], APIValue{Source: x.Source, Value: x.V, Priority: c.prio[x.Source], At: x.At,
					By: c.names[x.By], Valid: x.Source == w.Source, Via: valueWay(x)})
			}
		}
		if origin {
			slices.SortFunc(org[name], func(a, b APIValue) int {
				if a.Valid != b.Valid {
					if a.Valid {
						return -1
					}
					return 1
				}
				if a.Priority != b.Priority {
					return b.Priority - a.Priority
				}
				return strings.Compare(a.Source, b.Source)
			})
		}
	}
	slices.Sort(conflicts)
	return
}

// derivedInfo holds derived values that the server computes. Criticality
// for IT systems and hardware (own value first, otherwise derived via
// 'runs on'/'is located in'), need for action from the gap analysis
// (support ends within the lead time, parameter lead, default 12
// months, or has ended, no successor) for types with support data, operating mode and protection need
// from deriveAttrs (the same computation as for the UI).
type derivedInfo struct {
	crits map[string]*analysis.CritView
	need  map[string]string // key -> text of the 'Support' gap
	attrs map[string]*analysis.DerivedAttrs
	pic   *analysis.Picture // current state today, for 'Used by'
	lang  string            // language of the reasons
	// portfolio of the current state by key (analysis.Portfolio)
	portfolio map[string]analysis.PortfolioItem
}

func loadDerived(tx store.DataTx, prio map[string]int, lng, today string, lead int) (*derivedInfo, error) {
	pic, err := analysis.BuildPicture(tx, prio, lng, model.ModeCurrent, today, today)
	if err != nil {
		return nil, err
	}
	crits, err := analysis.DerivedCrits(tx, prio, lng, pic)
	if err != nil {
		return nil, err
	}
	rep, err := analysis.Gaps(tx, lng, today, lead)
	if err != nil {
		return nil, err
	}
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	d := &derivedInfo{crits: crits, need: map[string]string{}, attrs: analysis.DeriveAttrs(lng, prio, els, rels), lang: lng, pic: pic}
	for _, k := range rep.Kinds {
		if k.ID == "support" {
			for _, g := range k.Items {
				d.need[g.Key] = g.Text
			}
		}
	}
	pf, err := analysis.Portfolio(tx, prio, lng, pic, lead)
	if err != nil {
		return nil, err
	}
	d.portfolio = map[string]analysis.PortfolioItem{}
	for _, it := range pf.Items {
		d.portfolio[it.Key] = it
	}
	return d, nil
}

// leadParam returns the lead time in months for need for action and gaps (parameter
// lead, 1 to 60, default 12 as in the UI).
func leadParam(r *http.Request) (int, error) {
	s := r.URL.Query().Get("lead")
	if s == "" {
		return 12, nil
	}
	lead, err := strconv.Atoi(s)
	if err != nil || lead < 1 || lead > 60 {
		return 0, model.Reject("lead", "err.api.lead_range")
	}
	return lead, nil
}

func hasSupportAttrs(typ string) bool {
	t := model.TypeByID(typ)
	return t != nil && t.Attr(model.AttrVendorSupportUntil) != nil
}

func (c *apiReadCtx) element(e *model.Element, d *derivedInfo, origin bool) APIElement {
	attrs, conflicts, changed, org := c.values(e.Attrs, origin)
	out := APIElement{Key: e.Key, Type: e.Type, Name: attrs[model.AttrName], Attrs: attrs, Derived: map[string]any{},
		Conflicts: conflicts, ChangedAt: changed, Origin: org}
	if out.Name == "" {
		out.Name = e.Key
	}
	reasons := map[string]string{}
	if e.Type == model.TypeITSystem || e.Type == model.TypeHardware {
		if v, derived := analysis.EffectiveCrit(attrs[model.AttrCriticality], d.crits[e.Key]); v != "" {
			out.Derived[model.AttrCriticality] = v
			if derived {
				reasons[model.AttrCriticality] = lang.Tr(c.lng, "api.reason.crit_derived", "reason", d.crits[e.Key].Text)
			} else {
				reasons[model.AttrCriticality] = lang.Tr(c.lng, "api.reason.crit_own")
			}
		}
	}
	if hasSupportAttrs(e.Type) {
		text, need := d.need[e.Key]
		out.Derived[model.DerivedActionNeeded] = need
		if need {
			reasons[model.DerivedActionNeeded] = text
		}
	}
	if da := d.attrs[e.Key]; da != nil {
		for name, dv := range map[string]*analysis.DerivedValue{model.AttrOperatingMode: da.OpMode, model.AttrProtectionNeed: da.Protection} {
			if dv == nil {
				continue
			}
			out.Derived[name] = dv.Value
			reasons[name] = dv.Text
		}
	}
	if it := d.portfolio[e.Key]; it.Suggestion != "" {
		out.Derived[model.DerivedPortfolioSuggestion] = it.Suggestion
		reasons[model.DerivedPortfolioSuggestion] = it.SuggestionReason(c.lng)
	}
	if usedTypes[e.Type] {
		keys := []string{}
		if pe := d.pic.Elements[e.Key]; pe != nil && len(pe.Users) > 0 {
			for _, u := range pe.Users {
				keys = append(keys, u.Key)
			}
			reasons[model.DerivedUsedBy] = analysis.UsersText(d.lang, &analysis.Usage{Users: pe.Users, Areas: pe.Areas})
		}
		out.Derived[model.DerivedUsedBy] = keys
	}
	out.Reasons = reasons
	return out
}

// usedTypes lists the types for which 'Used by' is computed (derivedUsers).
var usedTypes = map[string]bool{model.TypeCapability: true, model.TypeApplication: true, model.TypeITSystem: true, model.TypeHardware: true}

// usedBy reports whether the element (current state) is used by the business unit org,
// also via its sub-units.
func (d *derivedInfo) usedBy(key, org string) bool {
	pe := d.pic.Elements[key]
	if pe == nil {
		return false
	}
	for _, u := range pe.Users {
		if u.Key == org {
			return true
		}
	}
	return false
}

func (c *apiReadCtx) relation(r *model.Relation, origin bool) APIRelation {
	attrs, conflicts, _, org := c.values(r.Attrs, origin)
	return APIRelation{ID: r.ID, Type: r.Type, From: r.From, To: r.To, Attrs: attrs, Conflicts: conflicts,
		CreatedBySource: r.CreatedBySource, Origin: org}
}

// ---------------------------------------------------------------------------
// Parameters
// ---------------------------------------------------------------------------

// apiToday returns today's date for current state, criticality and need for action.
// Tests set a fixed day.
var apiToday = func() string { return time.Now().Format("2006-01-02") }

func dateParam(r *http.Request, name, def string) (string, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def, nil
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return "", model.Reject(name, "err.api.date_invalid", "param", name)
	}
	return s, nil
}

// listParam reads a parameter given several times or comma-separated (type=it&type=hardware or type=it,hardware).
func listParam(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func checkTypes(types []string) error {
	for _, t := range types {
		if model.TypeByID(t) == nil {
			ids := []string{}
			for _, x := range model.Types {
				ids = append(ids, x.ID)
			}
			return model.Reject("type", "err.api.type_unknown", "type", t, "allowed", strings.Join(ids, ", "))
		}
	}
	return nil
}

func parseSince(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, model.Reject("changedSince", "err.api.changed_since_invalid")
}

// apiFail answers errors of the read endpoints: unknown type with its own
// code, otherwise like apiError.
func apiFail(w http.ResponseWriter, r *http.Request, err error) {
	if ue, ok := err.(*model.UserError); ok && ue.Field == "type" {
		writeProblem(w, r, Problem{Status: 400, Code: "unknown_type", Detail: lang.ErrorText(apiLang(r), ue), Field: ue.Field})
		return
	}
	apiError(w, r, err)
}

// ---------------------------------------------------------------------------
// Endpoints
// ---------------------------------------------------------------------------

func (sv *Server) apiV1ReadRoutes(mux *http.ServeMux) {
	// Elements with filters and pages
	mux.HandleFunc("GET /api/v1/elements", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		limit, after, err := pageParams(r)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		lead, err := leadParam(r)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		types := listParam(r, "type")
		if err := checkTypes(types); err != nil {
			apiFail(w, r, err)
			return
		}
		lifecycle, state, source := listParam(r, "lifecycle"), listParam(r, "state"), qs.Get("source")
		usedBy := qs.Get("usedBy")
		q := strings.ToLower(strings.TrimSpace(qs.Get("q")))
		var since time.Time
		if s := qs.Get("changedSince"); s != "" {
			if since, err = parseSince(s); err != nil {
				apiFail(w, r, err)
				return
			}
		}
		origin := qs.Get("detail") == model.DetailOrigin
		var page Page[APIElement]
		err = sv.data(r).View(func(tx store.DataTx) error {
			c, err := loadReadCtx(tx, apiLang(r))
			if err != nil {
				return err
			}
			if source != "" {
				if _, ok := c.prio[source]; !ok {
					return model.Reject("source", "err.api.source_unknown", "source", source)
				}
			}
			if usedBy != "" {
				org, err := tx.Element(usedBy)
				if err != nil {
					return err
				}
				if org == nil || org.Type != model.TypeBusinessUnit {
					return model.Reject("usedBy", "err.api.business_unit_unknown", "key", usedBy)
				}
			}
			d, err := loadDerived(tx, c.prio, apiLang(r), apiToday(), lead)
			if err != nil {
				return err
			}
			els, err := tx.Elements()
			if err != nil {
				return err
			}
			slices.SortFunc(els, func(a, b *model.Element) int { return strings.Compare(a.Key, b.Key) })
			var match []APIElement
			for _, e := range els {
				if after != "" && e.Key <= after {
					continue
				}
				if len(types) > 0 && !slices.Contains(types, e.Type) {
					continue
				}
				if source != "" && !hasSource(e.Attrs, source) {
					continue
				}
				if usedBy != "" && !d.usedBy(e.Key, usedBy) {
					continue
				}
				x := c.element(e, d, origin)
				if len(lifecycle) > 0 && !slices.Contains(lifecycle, x.Attrs[model.AttrLifecycleStatus]) {
					continue
				}
				if len(state) > 0 && !slices.Contains(state, x.Attrs[model.AttrState]) {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(x.Key), q) && !strings.Contains(strings.ToLower(x.Name), q) {
					continue
				}
				if !since.IsZero() && x.ChangedAt.Before(since) {
					continue
				}
				match = append(match, x)
				if len(match) > limit { // one more: is there another page?
					break
				}
			}
			page = pageOf(match, func(x APIElement) string { return x.Key }, "", limit)
			return nil
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, page)
	})

	mux.HandleFunc("GET /api/v1/elements/{key}", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		lead, err := leadParam(r)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		origin := r.URL.Query().Get("detail") == model.DetailOrigin
		var out *APIElement
		err = sv.data(r).View(func(tx store.DataTx) error {
			e, err := tx.Element(key)
			if err != nil || e == nil {
				return err
			}
			c, err := loadReadCtx(tx, apiLang(r))
			if err != nil {
				return err
			}
			d, err := loadDerived(tx, c.prio, apiLang(r), apiToday(), lead)
			if err != nil {
				return err
			}
			x := c.element(e, d, origin)
			out = &x
			return nil
		})
		switch {
		case err != nil:
			apiFail(w, r, err)
		case out == nil:
			problem(w, r, 404, "not_found", "err.api.element_unknown", "key", key)
		default:
			writeJSON(w, 200, out)
		}
	})

	// Relationships with filters and pages, sorted by ID
	mux.HandleFunc("GET /api/v1/relations", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		limit, after, err := pageParams(r)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		types := listParam(r, "type")
		for _, t := range types {
			if !slices.ContainsFunc(model.RelTypes, func(rt model.RelType) bool { return rt.Name == t }) {
				writeProblem(w, r, Problem{Status: 400, Code: "unknown_type", Field: "type",
					Detail: lang.Tr(apiLang(r), "err.api.relation_type_unknown", "type", t)})
				return
			}
		}
		from, to, elem := qs.Get("from"), qs.Get("to"), qs.Get("element")
		origin := qs.Get("detail") == model.DetailOrigin
		var page Page[APIRelation]
		err = sv.data(r).View(func(tx store.DataTx) error {
			c, err := loadReadCtx(tx, apiLang(r))
			if err != nil {
				return err
			}
			rels, err := tx.Relations()
			if err != nil {
				return err
			}
			slices.SortFunc(rels, func(a, b *model.Relation) int { return strings.Compare(a.ID, b.ID) })
			var match []APIRelation
			for _, rel := range rels {
				if (after != "" && rel.ID <= after) ||
					(len(types) > 0 && !slices.Contains(types, rel.Type)) ||
					(from != "" && rel.From != from) || (to != "" && rel.To != to) ||
					(elem != "" && rel.From != elem && rel.To != elem) {
					continue
				}
				match = append(match, c.relation(rel, origin))
				if len(match) > limit {
					break
				}
			}
			page = pageOf(match, func(x APIRelation) string { return x.ID }, "", limit)
			return nil
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, page)
	})

	// Sources with priority
	mux.HandleFunc("GET /api/v1/sources", func(w http.ResponseWriter, r *http.Request) {
		out := Page[APISource]{Items: []APISource{}}
		err := sv.data(r).View(func(tx store.DataTx) error {
			prio, err := tx.Sources()
			for name, p := range prio {
				out.Items = append(out.Items, APISource{Name: name, Priority: p, Manual: model.IsManualSource(name)})
			}
			slices.SortFunc(out.Items, func(a, b APISource) int {
				if a.Priority != b.Priority {
					return b.Priority - a.Priority
				}
				return strings.Compare(a.Name, b.Name)
			})
			return err
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})

	// Initiatives with affected elements and goals
	mux.HandleFunc("GET /api/v1/initiatives", func(w http.ResponseWriter, r *http.Request) {
		status := listParam(r, "status")
		out := Page[APIInitiative]{Items: []APIInitiative{}}
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			out.Items, err = apiInitiatives(tx, status)
			return err
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})

	// Plan states: read only, sorted by date and name
	mux.HandleFunc("GET /api/v1/plans", func(w http.ResponseWriter, r *http.Request) {
		out := Page[APIPlan]{Items: []APIPlan{}}
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			out.Items, err = apiPlans(tx, apiLang(r))
			return err
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})

	// Current state or target state at the reference date (same computation as the map)
	mux.HandleFunc("GET /api/v1/picture", func(w http.ResponseWriter, r *http.Request) {
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = model.ModeCurrent
		}
		date, err := dateParam(r, "date", apiToday())
		if err != nil {
			apiFail(w, r, err)
			return
		}
		if mode == model.ModeCurrent {
			date = apiToday() // the current state is always today; initiatives have no effect
		}
		var pic *analysis.Picture
		err = sv.data(r).View(func(tx store.DataTx) error {
			prio, err := tx.Sources()
			if err != nil {
				return err
			}
			pic, err = analysis.BuildPicture(tx, prio, apiLang(r), mode, date, apiToday())
			return err
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, pic)
	})

	// Gap analysis with filters by severity and kind
	mux.HandleFunc("GET /api/v1/gaps", func(w http.ResponseWriter, r *http.Request) {
		date, err := dateParam(r, "date", apiToday())
		if err != nil {
			apiFail(w, r, err)
			return
		}
		lead, err := leadParam(r)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		sevs, kinds := listParam(r, "severity"), listParam(r, "kind")
		for _, s := range sevs {
			if s != model.SevHigh && s != model.SevMedium && s != model.SevLow {
				apiFail(w, r, model.Reject("severity", "err.api.severity_unknown", "severity", s, "allowed", strings.Join([]string{model.SevHigh, model.SevMedium, model.SevLow}, ", ")))
				return
			}
		}
		var rep analysis.GapReport
		err = sv.data(r).View(func(tx store.DataTx) (err error) {
			rep, err = analysis.Gaps(tx, apiLang(r), date, lead)
			return err
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		known := []string{}
		for _, k := range rep.Kinds {
			known = append(known, k.ID)
		}
		for _, k := range kinds {
			if !slices.Contains(known, k) {
				apiFail(w, r, model.Reject("kind", "err.api.kind_unknown", "kind", k, "allowed", strings.Join(known, ", ")))
				return
			}
		}
		writeJSON(w, 200, filterGaps(rep, sevs, kinds))
	})

	// Plan comparison: target state at from (default today) against the target state at to
	mux.HandleFunc("GET /api/v1/compare", func(w http.ResponseWriter, r *http.Request) {
		from, to, lead, err := compareParams(r, apiToday())
		if err != nil {
			apiFail(w, r, err)
			return
		}
		var out APICompare
		err = sv.data(r).View(func(tx store.DataTx) (err error) {
			out, err = compareView(tx, apiLang(r), from, to, apiToday(), lead)
			return err
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})

	// Dependencies of an element
	// Portfolio: ratings, suggestion, facts and implementation per element
	mux.HandleFunc("GET /api/v1/portfolio", func(w http.ResponseWriter, r *http.Request) {
		out, err := sv.portfolioView(r, apiLang(r))
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, out)
	})

	mux.HandleFunc("GET /api/v1/graph", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		q := analysis.GraphQuery{Key: qs.Get("key"), Dir: qs.Get("dir"), Depth: 3, Mode: qs.Get("mode"), Lang: apiLang(r),
			Date: qs.Get("date"), Today: apiToday()}
		if q.Key == "" {
			apiFail(w, r, model.Reject("key", "err.api.key_missing"))
			return
		}
		if d := qs.Get("depth"); d != "" {
			n, err := strconv.Atoi(d)
			if err != nil || n < 1 || n > 10 {
				apiFail(w, r, model.Reject("depth", "err.api.depth_range"))
				return
			}
			q.Depth = n
		}
		var res analysis.GraphResult
		found := false
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			e, err := tx.Element(q.Key)
			if err != nil || e == nil {
				return err
			}
			found = true
			res, err = analysis.BuildGraph(tx, q)
			return err
		})
		switch {
		case err != nil:
			apiFail(w, r, err)
		case !found:
			problem(w, r, 404, "not_found", "err.api.element_unknown", "key", q.Key)
		default:
			writeJSON(w, 200, res)
		}
	})

	// Import log, oldest first
	mux.HandleFunc("GET /api/v1/imports", func(w http.ResponseWriter, r *http.Request) {
		limit, after, err := pageParams(r)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		var page Page[APIImportLog]
		err = sv.data(r).View(func(tx store.DataTx) error {
			logs, err := tx.Imports()
			if err != nil {
				return err
			}
			names, err := accounts.UserNames(tx, apiLang(r))
			if err != nil {
				return err
			}
			all := make([]APIImportLog, 0, len(logs))
			for i, l := range logs {
				user := l.User
				l.User = "" // account ID not exposed, only the name
				all = append(all, APIImportLog{ImportLogView: ImportLogView{ImportLog: l, UserName: names[user]},
					ID: fmt.Sprintf("%s-%06d", l.Time.UTC().Format("20060102T150405.000000000"), i)})
			}
			slices.SortStableFunc(all, func(a, b APIImportLog) int { return strings.Compare(a.ID, b.ID) })
			page = pageOf(all, func(x APIImportLog) string { return x.ID }, after, limit)
			return nil
		})
		if err != nil {
			apiFail(w, r, err)
			return
		}
		writeJSON(w, 200, page)
	})
}

func hasSource(m map[string][]model.Value, source string) bool {
	for _, vals := range m {
		for _, v := range vals {
			if v.Source == source {
				return true
			}
		}
	}
	return false
}

// filterGaps keeps only the requested severities and kinds and
// counts again.
func filterGaps(rep analysis.GapReport, sevs, kinds []string) analysis.GapReport {
	if len(sevs) == 0 && len(kinds) == 0 {
		return rep
	}
	out := analysis.GapReport{Date: rep.Date, Lead: rep.Lead, BySeverity: map[string]int{}, Kinds: []analysis.GapKind{}}
	for _, k := range rep.Kinds {
		if len(kinds) > 0 && !slices.Contains(kinds, k.ID) {
			continue
		}
		nk := k
		nk.Items, nk.BySeverity = []analysis.Gap{}, map[string]int{}
		for _, g := range k.Items {
			if len(sevs) > 0 && !slices.Contains(sevs, g.Severity) {
				continue
			}
			nk.Items = append(nk.Items, g)
			nk.BySeverity[g.Severity]++
			out.BySeverity[g.Severity]++
			out.Total++
		}
		out.Kinds = append(out.Kinds, nk)
	}
	return out
}

// ---------------------------------------------------------------------------
// Initiatives
// ---------------------------------------------------------------------------

// APISource is a source with priority (GET /api/v1/sources).
type APISource struct {
	Name     string `json:"name"`
	Priority int    `json:"priority"`
	Manual   bool   `json:"manual"` // manual entries in the UI
}

// APIPlan is a plan state (GET /api/v1/plans): a named transition with a
// reference date; its content is the target state at date
// (/api/v1/picture?mode=target&date=, /api/v1/compare?from=&to=). Accounts
// only by display name, never by ID, as in origin.by and imports.userName.
type APIPlan struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Date        string    `json:"date"` // reference date YYYY-MM-DD
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	ChangedAt   time.Time `json:"changedAt"`
	ChangedBy   string    `json:"changedBy,omitempty"`
}

// apiPlans returns all plan states for /api/v1/plans in the order of the
// store (date, then folded name), never nil.
func apiPlans(tx store.DataTx, lng string) ([]APIPlan, error) {
	ps, err := tx.PlanStates()
	if err != nil {
		return nil, err
	}
	names, err := accounts.UserNames(tx, lng)
	if err != nil {
		return nil, err
	}
	out := make([]APIPlan, 0, len(ps))
	for _, p := range ps {
		out = append(out, APIPlan{ID: p.ID, Name: p.Name, Date: p.Date, Description: p.Description,
			CreatedAt: p.CreatedAt, CreatedBy: names[p.CreatedBy], ChangedAt: p.ChangedAt, ChangedBy: names[p.ChangedBy]})
	}
	return out, nil
}

// APIImportLog is an entry in the import log (GET /api/v1/imports).
type APIImportLog struct {
	ImportLogView
	ID string `json:"id"`
}

// APIInitiative is an initiative with effect.
type APIInitiative struct {
	Key         string             `json:"key"`
	Name        string             `json:"name"`
	Status      string             `json:"status"`
	Start       string             `json:"start,omitempty"`
	End         string             `json:"end,omitempty"`
	Responsible string             `json:"responsible,omitempty"`
	Description string             `json:"description,omitempty"`
	Affects     []APIInitiativeRef `json:"affects"` // via 'affects', with effect
	Serves      []APIInitiativeRef `json:"serves"`  // goals via 'serves'
}

// APIInitiativeRef is an element an initiative affects or a goal it serves.
type APIInitiativeRef struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Effect string `json:"effect,omitempty"`
}

func apiInitiatives(tx store.DataTx, status []string) ([]APIInitiative, error) {
	prio, err := tx.Sources()
	if err != nil {
		return nil, err
	}
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	byKey := map[string]*model.Element{}
	for _, e := range els {
		byKey[e.Key] = e
	}
	name := func(e *model.Element) string {
		if n := model.ResolvedV(prio, e.Attrs, model.AttrName); n != "" {
			return n
		}
		return e.Key
	}
	out := []APIInitiative{}
	idx := map[string]int{}
	slices.SortFunc(els, func(a, b *model.Element) int { return strings.Compare(a.Key, b.Key) })
	for _, e := range els {
		if e.Type != model.TypeInitiative {
			continue
		}
		v := func(a string) string { return model.ResolvedV(prio, e.Attrs, a) }
		if len(status) > 0 && !slices.Contains(status, v(model.AttrStatus)) {
			continue
		}
		idx[e.Key] = len(out)
		out = append(out, APIInitiative{Key: e.Key, Name: name(e), Status: v(model.AttrStatus), Start: v(model.AttrStartDate), End: v(model.AttrEndDate),
			Responsible: v(model.AttrResponsible), Description: v(model.AttrDescription), Affects: []APIInitiativeRef{}, Serves: []APIInitiativeRef{}})
	}
	for _, r := range rels {
		i, ok := idx[r.From]
		t := byKey[r.To]
		if !ok || t == nil {
			continue
		}
		ref := APIInitiativeRef{Key: t.Key, Name: name(t), Type: t.Type}
		switch r.Type {
		case model.RelAffects:
			ref.Effect = model.ResolvedV(prio, r.Attrs, model.RelAttrEffect)
			out[i].Affects = append(out[i].Affects, ref)
		case model.RelServes:
			out[i].Serves = append(out[i].Serves, ref)
		}
	}
	for i := range out {
		for _, l := range [][]APIInitiativeRef{out[i].Affects, out[i].Serves} {
			slices.SortFunc(l, func(a, b APIInitiativeRef) int { return strings.Compare(a.Key, b.Key) })
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Plan comparison: /api/compare for the UI and /api/v1/compare,
// same answer from analysis.Compare. The UI calculates nothing itself.
// ---------------------------------------------------------------------------

// APICompare is the answer of the plan comparison between the target state
// at From and the target state at To (/api/compare, /api/v1/compare).
type APICompare struct {
	From    string              `json:"from"`
	To      string              `json:"to"`
	Lead    int                 `json:"lead"`
	InFrom  int                 `json:"inFrom"` // elements in the picture at From
	InTo    int                 `json:"inTo"`   // elements in the picture at To
	Gone    []APICompareElement `json:"gone"`
	New     []APICompareElement `json:"new"`
	Changed []APICompareElement `json:"changed"`
	Gaps    APICompareGaps      `json:"gaps"`
}

// APICompareElement is an element that is removed, new or changed between the two dates.
type APICompareElement struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type"`
	// Initiatives behind the change with effect and end; empty if only an
	// own date ('Valid from', 'Valid until') is the reason.
	Initiatives []analysis.Effect `json:"initiatives"`
	Reason      string            `json:"reason"`
}

// APICompareGaps are the differences of the gap analysis in the target state at both dates.
type APICompareGaps struct {
	TotalFrom int             `json:"totalFrom"`
	TotalTo   int             `json:"totalTo"`
	Closed    []APICompareGap `json:"closed"`  // at From, not at To
	New       []APICompareGap `json:"new"`     // at To, not at From
	Changed   []APICompareGap `json:"changed"` // at both, with a different severity
}

// APICompareGap is one gap in the comparison; Before is empty for new gaps,
// After for closed ones.
type APICompareGap struct {
	Kind   string `json:"kind"`
	No     int    `json:"no"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Text   string `json:"text"`
	// Cause names the relations lost with removed elements, for new gaps
	// that arise only from that; otherwise empty.
	Cause string `json:"cause,omitempty"`
}

// portfolioView answers /api/portfolio and /api/v1/portfolio alike: the
// parameters mode (default current), date (only for the target state) and
// lead, the texts in language lng.
func (sv *Server) portfolioView(r *http.Request, lng string) (out analysis.PortfolioReport, err error) {
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = model.ModeCurrent
	}
	date, err := dateParam(r, "date", apiToday())
	if err != nil {
		return out, err
	}
	if mode == model.ModeCurrent {
		date = apiToday() // the current state is always today, as in /api/v1/picture
	}
	lead, err := leadParam(r)
	if err != nil {
		return out, err
	}
	err = sv.data(r).View(func(tx store.DataTx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		pic, err := analysis.BuildPicture(tx, prio, lng, mode, date, apiToday())
		if err != nil {
			return err
		}
		out, err = analysis.Portfolio(tx, prio, lng, pic, lead)
		return err
	})
	return out, err
}

// compareParams reads from (default today), to (required) and lead.
func compareParams(r *http.Request, today string) (from, to string, lead int, err error) {
	if from, err = dateParam(r, "from", today); err != nil {
		return
	}
	if r.URL.Query().Get("to") == "" {
		return "", "", 0, model.Reject("to", "err.compare.to_missing")
	}
	if to, err = dateParam(r, "to", ""); err != nil {
		return
	}
	lead, err = leadParam(r)
	return
}

// compareView runs the plan comparison and turns it into the answer;
// elements by key, gaps by kind, key and text.
func compareView(tx store.DataTx, lng, from, to, today string, lead int) (APICompare, error) {
	prio, err := tx.Sources()
	if err != nil {
		return APICompare{}, err
	}
	c, err := analysis.Compare(tx, prio, lng, from, to, today, lead)
	if err != nil {
		return APICompare{}, err
	}
	elems := func(l []analysis.ElemChange) []APICompareElement {
		out := make([]APICompareElement, 0, len(l))
		for _, e := range l {
			out = append(out, APICompareElement{Key: e.Key, Name: e.Name, Type: e.Type, Initiatives: e.Effects, Reason: e.Reason})
		}
		return out
	}
	gaps := func(l []analysis.GapChange, before, after bool) []APICompareGap {
		out := make([]APICompareGap, 0, len(l))
		for _, g := range l {
			x := APICompareGap{Kind: g.Kind, No: g.No, Key: g.Gap.Key, Name: g.Gap.Name, Type: g.Gap.Type, Text: g.Gap.Text, Cause: g.Cause}
			switch {
			case before && after:
				x.Before, x.After = g.Before, g.Gap.Severity
			case before:
				x.Before = g.Gap.Severity
			default:
				x.After = g.Gap.Severity
			}
			out = append(out, x)
		}
		slices.SortStableFunc(out, func(a, b APICompareGap) int {
			if a.No != b.No {
				return a.No - b.No
			}
			if a.Key != b.Key {
				return strings.Compare(a.Key, b.Key)
			}
			return strings.Compare(a.Text, b.Text)
		})
		return out
	}
	return APICompare{From: c.From, To: c.To, Lead: c.Lead, InFrom: c.InFrom, InTo: c.InTo,
		Gone: elems(c.Gone), New: elems(c.New), Changed: elems(c.Changed),
		Gaps: APICompareGaps{TotalFrom: c.Gaps.TotalFrom, TotalTo: c.Gaps.TotalTo,
			Closed: gaps(c.Gaps.Closed, true, false), New: gaps(c.Gaps.New, false, true), Changed: gaps(c.Gaps.Changed, true, true)}}, nil
}
