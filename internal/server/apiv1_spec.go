package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Machine-readable description of the API:
// OpenAPI 3.1 as JSON at GET /api/v1/openapi.json, without a third-party package.
//
// - The endpoints are written by hand in v1Ops (path, purpose, parameters,
//   request and response type, possible errors). The required right comes from
//   routeRights, so that there is only one place for it.
// - The schemas are generated from the Go types of the responses (fields, required
//   = without omitempty, lists, pointers); so the description cannot differ from the
//   code. Descriptions are written by hand in specDesc.
// - Enumerations (element types, relationship types, field names, allowed values)
//   are generated from the model (specEnums).
//
// Tests (apiv1_spec_test.go): table = routeRights = v1EndpointTable,
// enumerations = model, and every response of all v1 tests is checked against its
// schema and the documented status codes.
// ---------------------------------------------------------------------------

// specParam is a parameter in the query or path.
type specParam struct {
	Name, In, Desc string
	Required       bool
	Schema         map[string]any
}

// specOp is one endpoint.
type specOp struct {
	Method, Path, ID string
	Summary, Desc    string
	Params           []specParam
	Body             any         // sample value of the request type; specMultipart for the file import
	OK               map[int]any // success responses: status → sample value of the type (nil = no body)
	Errors           []int       // error statuses beyond those always possible
	Public           bool        // without login (publicRoutes): no security, only errors 400 and 429
}

// specMultipart marks the file import (multipart/form-data).
type specMultipart struct{}

// specCommonErrors are the errors any endpoint can return: key in the URL (400),
// not logged in, no right, rate limit or too many failed attempts (429),
// internal error.
var specCommonErrors = []int{400, 401, 403, 429, 500}

// specPublicErrors are the errors of an endpoint without login: key in the URL
// (400) and rate limit (429).
var specPublicErrors = []int{400, 429}

// specPattern is the route of the description; serveV1 serves it without
// the checks of the tenant (it holds no data of one).
const specPattern = "GET /api/v1/openapi.json"

// specTenantErrors are the errors of the multi-tenant mode that serveV1 can
// return at every endpoint with login before the handler runs: check value
// of another tenant, data file replaced or tenant archived (409) and data
// file of the tenant not available (503). No tenant chosen is a 403
// (tenant_missing), already in specCommonErrors.
var specTenantErrors = []int{409, 503}

// specPublic is the value of x-recht for an endpoint without login.
const specPublic = "public"

func strSchema(desc string, enum ...string) map[string]any {
	s := map[string]any{"type": "string"}
	if desc != "" {
		s["description"] = desc
	}
	if len(enum) > 0 {
		s["enum"] = enum
	}
	return s
}

func intSchema(desc string, min, max int) map[string]any {
	return map[string]any{"type": "integer", "description": desc, "minimum": min, "maximum": max}
}

func qp(name, desc string, schema map[string]any) specParam {
	return specParam{Name: name, In: "query", Desc: desc, Schema: schema}
}

func specPageParams(lng string) []specParam {
	return []specParam{
		qp("limit", lang.Tr(lng, "spec.param.limit"), intSchema("", 1, 1000)),
		qp("after", lang.Tr(lng, "spec.param.after"), strSchema("")),
	}
}

// attrNames returns all field names of the element types, sorted and without duplicates.
func attrNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range model.Types {
		for _, a := range t.Attrs {
			if !seen[a.Name] {
				seen[a.Name] = true
				out = append(out, a.Name)
			}
		}
	}
	sort.Strings(out)
	return out
}

func relAttrNames() []string {
	out := make([]string, 0, len(model.RelAttrs))
	for _, a := range model.RelAttrs {
		out = append(out, a.Name)
	}
	return out
}

// gapKindIDs lists the kinds of the gap analysis (gaps.go, same order).
var gapKindIDs = []string{model.GapSupport, model.GapCapability, model.GapApplication, model.GapNoRelation, model.GapConflict, model.GapNoOwner, model.GapValidity, model.GapNoBusinessUnit, model.GapRing,
	model.GapInitiativeOverdue, model.GapInitiativeWithoutGoal, model.GapInitiativeWithoutEffect, model.GapDependencyConflict, model.GapDriverWithoutGoal, model.GapGoalWithoutStakeholder,
	model.GapEliminateWithoutInitiative, model.GapMigrateWithoutSuccessor, model.GapDecisionAgainstGrid, model.GapAssessmentAgainstFacts, model.GapApplicationUnassessed}

// problemCodes lists the fixed error codes (code in Problem).
var problemCodes = []string{
	"relation_not_allowed", "unsupported_media_type", "internal_error", "conflict", "method_not_allowed",
	"not_found", "password_change_required", "foreign_source", "source_without_priority", "forbidden", "ring_in_hierarchy", "start_after_end",
	"token_expired", "token_missing", "token_revoked", "token_in_query", "token_invalid",
	"type_not_allowed", "unknown_type", "invalid_value", "payload_too_large", "rate_limited", "too_many_failures", "mapping_missing",
	"tenant_changed", "tenant_missing", "tenant_unavailable", // multi-tenant mode (OpenAPI 2.9.0)
	"tenant_replaced",       // data file of the tenant replaced (OpenAPI 2.10.0)
	"tenant_archived",       // tenant archived (OpenAPI 2.11.0)
	"field_not_deliverable", // portfolio decision (OpenAPI 2.13.0)
}

var writeStatus = []string{model.WriteNew, model.WriteChanged, model.WriteUnchanged, model.WriteError}

// specEnums returns the allowed values per field (Type.Field; for lists they apply to the entries).
func specEnums() map[string][]string {
	targets := append(model.TypeIDs(), model.TargetUpdate, model.TargetRelations)
	return map[string][]string{
		"APIElement.type": model.TypeIDs(), "APIItem.type": model.TypeIDs(), "TypeDef.id": model.TypeIDs(), "WhoAmIToken.types": model.TypeIDs(),
		"Gap.type": model.TypeIDs(), "GraphNode.type": model.TypeIDs(),
		"APIRelation.type": model.RelTypeNames(), "APIRelItem.type": model.RelTypeNames(), "APIRelType.name": model.RelTypeNames(),
		"APIWriteResult.status": writeStatus, "RowResult.status": writeStatus,
		"APIValue.via":             {model.LogImport, model.ViaDelivery, model.ViaManual},
		"ImportLog.kind":           {model.LogImport, model.ViaDelivery},
		"ImportLog.target":         append(targets, "api"),
		"APIImportSheet.target":    targets,
		"APIImportSheet.mapping":   {model.MapSaved, model.MapTemplate, model.MapProvided},
		"Gap.severity":             {model.SevHigh, model.SevMedium, model.SevLow},
		"APICompareGap.before":     {model.SevHigh, model.SevMedium, model.SevLow},
		"APICompareGap.after":      {model.SevHigh, model.SevMedium, model.SevLow},
		"PortfolioReport.mode":     {model.ModeCurrent, model.ModeTarget},
		"PortfolioItem.type":       model.PortfolioTypes,
		"PortfolioItem.suggestion": portfolioDecisions, "PortfolioItem.decision": portfolioDecisions,
		"PortfolioFact.axis":             {model.AttrBusinessValue, model.AttrTechnicalQuality},
		"PortfolioFact.kind":             analysis.PortfolioFactKinds,
		"PortfolioGap.kind":              analysis.PortfolioGapKinds,
		"PortfolioGap.severity":          {model.SevHigh, model.SevMedium, model.SevLow},
		"PortfolioGap.effect":            {model.EffectReplaces, model.EffectRetires},
		"Gap.effect":                     {model.EffectReplaces, model.EffectRetires},
		"PortfolioImplementation.effect": {model.EffectReplaces, model.EffectChanges, model.EffectRetires},
		"APICompareGap.kind":             gapKindIDs,
		"APICompareGap.type":             model.TypeIDs(),
		"APICompareElement.type":         model.TypeIDs(),
		"GapKind.id":                     gapKindIDs,
		"Picture.mode":                   {model.ModeCurrent, model.ModeTarget},
		"AttrDef.kind":                   {"text", "date", "enum", "int"},
		"WhoAmI.via":                     {model.ViaToken, model.ViaSession},
		"APIHealth.status":               {HealthOK, HealthError},
		"WhoAmIAccount.kind":             {model.KindPerson, model.KindService},
		"WhoAmIToken.role":               {model.TokenRead, model.TokenDeliver},
		"Problem.code":                   problemCodes,
		"ProblemItem.code":               problemCodes,
	}
}

// portfolioDecisions are the four decisions of the matrix.
var portfolioDecisions = []string{model.DecisionTolerate, model.DecisionInvest, model.DecisionMigrate, model.DecisionEliminate}

// specPropNames returns the allowed keys in objects with free names.
func specPropNames() map[string][]string {
	return map[string][]string{
		"APIElement.attrs": attrNames(), "APIElement.origin": attrNames(), "APIItem.attrs": attrNames(),
		"APIRelation.attrs": relAttrNames(), "APIRelation.origin": relAttrNames(), "APIRelItem.attrs": relAttrNames(),
		"APIElement.derived": {model.AttrCriticality, model.DerivedActionNeeded, model.DerivedLocation, model.AttrOperatingMode, model.AttrProtectionNeed, model.DerivedUsedBy, model.DerivedPortfolioSuggestion},
	}
}

// specDesc returns the description of a type or field (Type.Field) from the
// language file (spec.desc.<name>), empty if there is none.
func specDesc(lng, name string) string {
	if name == "UnitView.short" {
		return lang.AttrLabel(lng, model.AttrAbbreviation)
	}
	if !lang.HasText("spec.desc." + name) {
		return ""
	}
	return lang.Tr(lng, "spec.desc."+name)
}

func v1Ops(lng string) []specOp {
	key := specParam{Name: "key", In: "path", Required: true, Desc: lang.Tr(lng, "spec.param.key"), Schema: strSchema("")}
	detail := qp("detail", lang.Tr(lng, "spec.param.detail"), strSchema("", model.DetailOrigin))
	date := qp("date", lang.Tr(lng, "spec.param.date"), map[string]any{"type": "string", "format": "date"})
	lead := qp("lead", lang.Tr(lng, "spec.param.lead"), intSchema("", 1, 60))
	list := func(desc string, enum []string) map[string]any {
		s := map[string]any{"type": "string", "description": lang.Tr(lng, "spec.list", "what", desc)}
		if enum != nil {
			s["description"] = lang.Tr(lng, "spec.list_values", "what", desc, "values", lang.JoinArg(importer.KeysOf(enum)))
		}
		return s
	}
	return []specOp{
		{Method: "GET", Path: "/api/v1/health", ID: "health", Summary: lang.Tr(lng, "spec.op.health.summary"),
			Desc: lang.Tr(lng, "spec.op.health.desc"), OK: map[int]any{200: APIHealth{}, 503: APIHealth{}}, Public: true},
		{Method: "GET", Path: "/api/v1/whoami", ID: "whoami", Summary: lang.Tr(lng, "spec.op.whoami.summary"),
			Desc: lang.Tr(lng, "spec.op.whoami.desc"), OK: map[int]any{200: WhoAmI{}}},
		{Method: "GET", Path: "/api/v1/model", ID: "getModel", Summary: lang.Tr(lng, "spec.op.getModel.summary"),
			Desc: lang.Tr(lng, "spec.op.getModel.desc"),
			OK:   map[int]any{200: APIModel{}}},
		{Method: "GET", Path: "/api/v1/openapi.json", ID: "getOpenAPI", Summary: lang.Tr(lng, "spec.op.getOpenAPI.summary"),
			Desc: lang.Tr(lng, "spec.op.getOpenAPI.desc"), OK: map[int]any{200: map[string]any{}}},
		{Method: "GET", Path: "/api/v1/elements", ID: "listElements", Summary: lang.Tr(lng, "spec.op.listElements.summary"),
			Desc: lang.Tr(lng, "spec.op.listElements.desc"),
			Params: append([]specParam{
				qp("type", "", list(lang.Tr(lng, "spec.list.type"), model.TypeIDs())),
				qp("lifecycle", "", list(lang.AttrLabel(lng, model.AttrLifecycleStatus), nil)),
				qp("state", "", list(lang.Tr(lng, "spec.list.state"), nil)),
				qp("q", lang.Tr(lng, "spec.param.q"), strSchema("")),
				qp("source", lang.Tr(lng, "spec.param.source"), strSchema("")),
				qp("usedBy", lang.Tr(lng, "spec.param.usedBy"), strSchema("")),
				qp("changedSince", lang.Tr(lng, "spec.param.changedSince"), strSchema("")),
				detail,
				qp("lead", lang.Tr(lng, "spec.param.lead.2"), intSchema("", 1, 60)),
			}, specPageParams(lng)...),
			OK: map[int]any{200: Page[APIElement]{}}, Errors: []int{400}},
		{Method: "GET", Path: "/api/v1/elements/{key}", ID: "getElement", Summary: lang.Tr(lng, "spec.op.getElement.summary"),
			Params: []specParam{key, detail, qp("lead", lang.Tr(lng, "spec.param.lead.2"), intSchema("", 1, 60))},
			OK:     map[int]any{200: APIElement{}}, Errors: []int{404}},
		{Method: "GET", Path: "/api/v1/relations", ID: "listRelations", Summary: lang.Tr(lng, "spec.op.listRelations.summary"),
			Params: append([]specParam{
				qp("type", "", list(lang.Tr(lng, "spec.list.relation_type"), model.RelTypeNames())),
				qp("from", lang.Tr(lng, "spec.param.from"), strSchema("")),
				qp("to", lang.Tr(lng, "spec.param.to"), strSchema("")),
				qp("element", lang.Tr(lng, "spec.param.element"), strSchema("")),
				detail,
			}, specPageParams(lng)...),
			OK: map[int]any{200: Page[APIRelation]{}}, Errors: []int{400}},
		{Method: "GET", Path: "/api/v1/sources", ID: "listSources", Summary: lang.Tr(lng, "spec.op.listSources.summary"),
			Desc: lang.Tr(lng, "spec.op.listSources.desc"), OK: map[int]any{200: Page[APISource]{}}},
		{Method: "GET", Path: "/api/v1/initiatives", ID: "listInitiatives", Summary: model.TypeLabel(lng, model.TypeInitiative),
			Desc:   lang.Tr(lng, "spec.op.listInitiatives.desc"),
			Params: []specParam{qp("status", "", list(lang.Tr(lng, "spec.list.initiative_status"), nil))}, OK: map[int]any{200: Page[APIInitiative]{}}},
		{Method: "GET", Path: "/api/v1/picture", ID: "getPicture", Summary: lang.Tr(lng, "spec.op.getPicture.summary"),
			Params: []specParam{qp("mode", lang.Tr(lng, "spec.param.mode"), strSchema("", model.ModeCurrent, model.ModeTarget)), date},
			OK:     map[int]any{200: analysis.Picture{}}, Errors: []int{400}},
		{Method: "GET", Path: "/api/v1/gaps", ID: "getGaps", Summary: lang.Tr(lng, "spec.op.getGaps.summary"),
			Desc: lang.Tr(lng, "spec.op.getGaps.desc"),
			Params: []specParam{date, lead,
				qp("severity", "", list(lang.Tr(lng, "spec.list.severity"), []string{model.SevHigh, model.SevMedium, model.SevLow})),
				qp("kind", "", list(lang.Tr(lng, "spec.list.kind"), gapKindIDs))},
			OK: map[int]any{200: analysis.GapReport{}}, Errors: []int{400}},
		{Method: "GET", Path: "/api/v1/compare", ID: "getCompare", Summary: lang.Tr(lng, "spec.op.getCompare.summary"),
			Desc: lang.Tr(lng, "spec.op.getCompare.desc"),
			Params: []specParam{qp("from", lang.Tr(lng, "spec.param.compare_from"), strSchema("")),
				{Name: "to", In: "query", Required: true, Desc: lang.Tr(lng, "spec.param.compare_to"), Schema: strSchema("")}, lead},
			OK: map[int]any{200: APICompare{}}, Errors: []int{400}},
		{Method: "GET", Path: "/api/v1/portfolio", ID: "getPortfolio", Summary: lang.Tr(lng, "spec.op.getPortfolio.summary"),
			Desc:   lang.Tr(lng, "spec.op.getPortfolio.desc"),
			Params: []specParam{qp("mode", lang.Tr(lng, "spec.param.mode"), strSchema("", model.ModeCurrent, model.ModeTarget)), date, lead},
			OK:     map[int]any{200: analysis.PortfolioReport{}}, Errors: []int{400}},
		{Method: "GET", Path: "/api/v1/plans", ID: "listPlans", Summary: lang.Tr(lng, "spec.op.listPlans.summary"),
			Desc: lang.Tr(lng, "spec.op.listPlans.desc"), OK: map[int]any{200: Page[APIPlan]{}}},
		{Method: "GET", Path: "/api/v1/graph", ID: "getGraph", Summary: lang.Tr(lng, "spec.op.getGraph.summary"),
			Params: []specParam{{Name: "key", In: "query", Required: true, Desc: lang.Tr(lng, "spec.param.key"), Schema: strSchema("")},
				qp("dir", lang.Tr(lng, "spec.param.dir"), strSchema("", "up", "down")),
				qp("depth", lang.Tr(lng, "spec.param.depth"), intSchema("", 1, 10)),
				qp("mode", lang.Tr(lng, "spec.param.mode.2"), strSchema("", model.ModeCurrent, model.ModeTarget)), date},
			OK: map[int]any{200: analysis.GraphResult{}}, Errors: []int{400, 404}},
		{Method: "GET", Path: "/api/v1/imports", ID: "listImports", Summary: lang.Tr(lng, "spec.op.listImports.summary"),
			Desc: lang.Tr(lng, "spec.op.listImports.desc"), Params: specPageParams(lng),
			OK: map[int]any{200: Page[APIImportLog]{}}, Errors: []int{400}},

		{Method: "PUT", Path: "/api/v1/elements/{key}", ID: "putElement", Summary: lang.Tr(lng, "spec.op.putElement.summary"),
			Desc:   lang.Tr(lng, "spec.op.putElement.desc"),
			Params: []specParam{key}, Body: APIItem{}, OK: map[int]any{200: APIElementWrite{}, 201: APIElementWrite{}},
			Errors: []int{400, 409, 413, 415}},
		{Method: "DELETE", Path: "/api/v1/elements/{key}", ID: "withdrawElement", Summary: lang.Tr(lng, "spec.op.withdrawElement.summary"),
			Desc:   lang.Tr(lng, "spec.op.withdrawElement.desc"),
			Params: []specParam{key}, OK: map[int]any{204: nil}, Errors: []int{404, 409}},
		{Method: "PUT", Path: "/api/v1/relations", ID: "putRelation", Summary: lang.Tr(lng, "spec.op.putRelation.summary"),
			Body: APIRelItem{}, OK: map[int]any{200: APIRelationWrite{}, 201: APIRelationWrite{}}, Errors: []int{400, 404, 409, 413, 415}},
		{Method: "DELETE", Path: "/api/v1/relations", ID: "deleteRelation", Summary: lang.Tr(lng, "spec.op.deleteRelation.summary"),
			Desc: lang.Tr(lng, "spec.op.deleteRelation.desc"),
			Params: []specParam{
				{Name: "type", In: "query", Required: true, Desc: lang.Tr(lng, "spec.param.type"), Schema: strSchema("", model.RelTypeNames()...)},
				{Name: "from", In: "query", Required: true, Desc: lang.Tr(lng, "spec.param.from"), Schema: strSchema("")},
				{Name: "to", In: "query", Required: true, Desc: lang.Tr(lng, "spec.param.to"), Schema: strSchema("")},
			},
			OK: map[int]any{200: APIRelationDelete{}}, Errors: []int{400, 404, 409}},
		{Method: "POST", Path: "/api/v1/elements/bulk", ID: "bulkDeliver", Summary: lang.Tr(lng, "spec.op.bulkDeliver.summary"),
			Desc: lang.Tr(lng, "spec.op.bulkDeliver.desc"),
			Body: APIBulkRequest{}, OK: map[int]any{200: APIBulkResult{}}, Errors: []int{400, 409, 413, 415}},
		{Method: "POST", Path: "/api/v1/imports", ID: "importFile", Summary: lang.Tr(lng, "spec.op.importFile.summary"),
			Desc: lang.Tr(lng, "spec.op.importFile.desc"),
			Body: specMultipart{}, OK: map[int]any{200: APIImportResult{}}, Errors: []int{400, 409, 413, 415}},
	}
}

// ---------------------------------------------------------------------------
// Schemas from Go types
// ---------------------------------------------------------------------------

type schemaGen struct {
	lang      string
	comps     map[string]any
	enums     map[string][]string
	propNames map[string][]string
}

var (
	timeType = reflect.TypeOf(time.Time{})
	rawType  = reflect.TypeOf(json.RawMessage{})
)

// compName returns the name in the components section, Page[main.APIElement] → PageAPIElement.
func compName(t reflect.Type) string {
	n := t.Name()
	if i := strings.Index(n, "["); i >= 0 {
		inner := n[i+1 : len(n)-1]
		if j := strings.LastIndex(inner, "."); j >= 0 {
			inner = inner[j+1:]
		}
		n = n[:i] + inner
	}
	return n
}

func (g *schemaGen) of(t reflect.Type) map[string]any {
	switch {
	case t == timeType:
		return map[string]any{"type": "string", "format": "date-time"}
	case t == rawType:
		return map[string]any{"type": []any{"string", "number", "null"}}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return g.of(t.Elem())
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64, reflect.Int32:
		return map[string]any{"type": "integer"}
	case reflect.Float64, reflect.Float32:
		return map[string]any{"type": "number"}
	case reflect.Slice, reflect.Array:
		return map[string]any{"type": "array", "items": g.of(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": g.of(t.Elem())}
	case reflect.Interface:
		return map[string]any{}
	case reflect.Struct:
		name := compName(t)
		if _, ok := g.comps[name]; !ok {
			g.comps[name] = map[string]any{} // placeholder against recursion
			props, req := map[string]any{}, []string{}
			g.fields(t, name, props, &req)
			s := map[string]any{"type": "object", "properties": props, "required": req}
			base := name
			if i := strings.Index(t.Name(), "["); i >= 0 {
				base = t.Name()[:i]
			}
			if d := specDesc(g.lang, base); d != "" {
				s["description"] = d
			}
			g.comps[name] = s
		}
		return map[string]any{"$ref": "#/components/schemas/" + name}
	}
	return map[string]any{}
}

// fields collects the JSON fields of a struct, embedded ones included.
func (g *schemaGen) fields(t reflect.Type, owner string, props map[string]any, req *[]string) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" || (!f.IsExported() && !f.Anonymous) {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			et := f.Type
			if et.Kind() == reflect.Pointer {
				et = et.Elem()
			}
			g.fields(et, compName(et), props, req)
			continue
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		omit := strings.Contains(opts, "omitempty")
		s := g.of(f.Type)
		key := owner + "." + name
		if e, ok := g.enums[key]; ok {
			if s["type"] == "array" {
				s["items"] = map[string]any{"type": "string", "enum": e}
			} else {
				s = map[string]any{"type": "string", "enum": e}
			}
		}
		if pn, ok := g.propNames[key]; ok {
			s["propertyNames"] = map[string]any{"enum": pn}
		}
		if d := specDesc(g.lang, key); d != "" {
			if _, isRef := s["$ref"]; isRef {
				s = map[string]any{"allOf": []any{s}, "description": d}
			} else {
				s["description"] = d
			}
		}
		if f.Type.Kind() == reflect.Pointer && !omit {
			s = map[string]any{"anyOf": []any{s, map[string]any{"type": "null"}}}
		}
		props[name] = s
		if !omit {
			*req = append(*req, name)
		}
	}
}

// ---------------------------------------------------------------------------
// Assembly
// ---------------------------------------------------------------------------

// specLang is the language of the description (English for developers,
// independent of Accept-Language; complete, TestOpenAPIEnglishOnly).
const specLang = "en"

// Description per language, generated once.
var (
	specMu   sync.Mutex
	specJSON = map[string][]byte{}
)

func openAPISpec(lng string) map[string]any {
	g := &schemaGen{lang: lng, comps: map[string]any{}, enums: specEnums(), propNames: specPropNames()}
	problemRef := g.of(reflect.TypeOf(Problem{}))
	paths := map[string]any{}
	for _, op := range v1Ops(lng) {
		o := map[string]any{"operationId": op.ID, "summary": op.Summary, "tags": []string{"v1"},
			"x-recht": string(routeRights[op.Method+" "+op.Path])}
		common := append(append([]int{}, specCommonErrors...), specTenantErrors...)
		if op.Method+" "+op.Path == specPattern { // no tenant check; 409 stays for a key or session of an archived tenant
			common = append(append([]int{}, specCommonErrors...), 409)
		}
		if op.Public {
			o["x-recht"], o["security"], common = specPublic, []any{}, specPublicErrors
		}
		if op.Desc != "" {
			o["description"] = op.Desc
		}
		var params []any
		for _, p := range op.Params {
			pm := map[string]any{"name": p.Name, "in": p.In, "schema": p.Schema}
			if p.Desc != "" {
				pm["description"] = p.Desc
			}
			if p.Required {
				pm["required"] = true
			}
			params = append(params, pm)
		}
		if params != nil {
			o["parameters"] = params
		}
		switch b := op.Body.(type) {
		case nil:
		case specMultipart:
			o["requestBody"] = map[string]any{"required": true, "content": map[string]any{"multipart/form-data": map[string]any{
				"schema": map[string]any{"type": "object", "required": []string{"file"}, "properties": map[string]any{
					"file":    map[string]any{"type": "string", "format": "binary", "description": lang.Tr(lng, "spec.import.file")},
					"sheet":   map[string]any{"type": "string", "description": lang.Tr(lng, "spec.import.sheet")},
					"target":  map[string]any{"type": "string", "enum": append(model.TypeIDs(), model.TargetUpdate, model.TargetRelations), "description": lang.Tr(lng, "spec.import.target")},
					"preview": map[string]any{"type": "string", "enum": []string{"true", "false"}, "description": lang.Tr(lng, "spec.import.preview")},
					"atomic":  map[string]any{"type": "string", "enum": []string{"true", "false"}, "description": lang.Tr(lng, "spec.import.atomic")},
					"mapping": map[string]any{"type": "string", "description": lang.Tr(lng, "spec.import.mapping")},
				}}}}}
		default:
			o["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": g.of(reflect.TypeOf(b))}}}
		}
		resp := map[string]any{}
		for st, v := range op.OK {
			r := map[string]any{"description": lang.Tr(lng, "spec.status."+itoa(st))}
			if v != nil {
				r["content"] = map[string]any{"application/json": map[string]any{"schema": g.of(reflect.TypeOf(v))}}
			}
			resp[itoa(st)] = r
		}
		for _, st := range append(append([]int{}, common...), op.Errors...) {
			r := map[string]any{"description": lang.Tr(lng, "api.problem."+itoa(st)),
				"content": map[string]any{"application/problem+json": map[string]any{"schema": problemRef}}}
			if st == 429 {
				r["headers"] = map[string]any{"Retry-After": map[string]any{"description": lang.Tr(lng, "spec.retry_after"), "schema": map[string]any{"type": "integer"}}}
			}
			resp[itoa(st)] = r
		}
		o["responses"] = resp
		item, _ := paths[op.Path].(map[string]any)
		if item == nil {
			item = map[string]any{}
			paths[op.Path] = item
		}
		item[strings.ToLower(op.Method)] = o
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": lang.Tr(lng, "spec.info.title", "subtitle", lang.T(lng, "ui.label.subtitle")), "version": "2.16.0",
			"description": lang.Tr(lng, "spec.info.description")},
		"servers":  []any{map[string]any{"url": "/"}},
		"security": []any{map[string]any{"token": []any{}}, map[string]any{"session": []any{}}},
		"paths":    paths,
		"components": map[string]any{
			"schemas": g.comps,
			"securitySchemes": map[string]any{
				"token":   map[string]any{"type": "http", "scheme": "bearer", "description": lang.Tr(lng, "spec.security.token")},
				"session": map[string]any{"type": "apiKey", "in": "cookie", "name": "session", "description": lang.Tr(lng, "spec.security.session")},
			},
		},
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func (sv *Server) apiV1SpecRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/openapi.json", func(w http.ResponseWriter, r *http.Request) { // = specPattern
		lng := specLang // English only
		specMu.Lock()
		b, ok := specJSON[lng]
		if !ok {
			b, _ = json.MarshalIndent(openAPISpec(lng), "", "  ")
			specJSON[lng] = b
		}
		specMu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(b)
	})
}
