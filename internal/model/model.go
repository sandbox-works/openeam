// Package model defines the metamodel: constants for every type, field, choice
// value and relation type (English keys), the schema, the data types of
// elements, relations, accounts and the audit log, and conflict resolution. It
// sits just above lang in the layers (lang < model < store < analysis <
// accounts < importer < maintenance < server < main).
package model

import (
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Model keys
//
// Every type, field, choice value and relation type has a constant here.
// The name of the constant follows the English key. Databases with the former
// (German) keys are converted by migration 0009. The display text comes only
// from the language file (lang/de.json, texts.go). Outside this file and the
// language file no model name appears as text in the code
// (TestNoModelNamesInCode).
// ---------------------------------------------------------------------------

// Element types
const (
	TypeStrategy     = "strategy"
	TypeCapability   = "capability"
	TypeApplication  = "application"
	TypeITSystem     = "it_system"
	TypeHardware     = "hardware"
	TypeBusinessUnit = "business_unit"
	TypeStakeholder  = "stakeholder"
	TypeInitiative   = "initiative"
	TypeLocation     = "location"
	TypeDataObject   = "data_object"
)

// Fields
const (
	AttrADMPhase             = "adm_phase"
	AttrAbbreviation         = "abbreviation"
	AttrAddressOrRegion      = "address_or_region"
	AttrApplicationType      = "application_type"
	AttrBusinessOwner        = "business_owner"
	AttrBusinessPurpose      = "business_purpose"
	AttrCapabilityKind       = "capability_kind"
	AttrCriticality          = "criticality"
	AttrDataClass            = "data_class"
	AttrDescription          = "description"
	AttrDeviceType           = "device_type"
	AttrEndDate              = "end_date"
	AttrEnvironment          = "environment"
	AttrHierarchyLevel       = "hierarchy_level"
	AttrInternalSupportUntil = "internal_support_until"
	AttrKind                 = "kind"
	AttrLifecycleStatus      = "lifecycle_status"
	AttrLocationType         = "location_type"
	AttrMaturity             = "maturity"
	AttrName                 = "name"
	AttrOperatingMode        = "operating_mode"
	AttrAssessmentNote       = "assessment_note"
	AttrBusinessValue        = "business_value"
	AttrPortfolioDecision    = "portfolio_decision"
	AttrTechnicalQuality     = "technical_quality"
	AttrOperator             = "operator"
	AttrOSAndVersion         = "os_and_version"
	AttrPriority             = "priority"
	AttrProtectionNeed       = "protection_need"
	AttrPurchaseDate         = "purchase_date"
	AttrResponsible          = "responsible"
	AttrRetentionPeriod      = "retention_period"
	AttrSerialNumber         = "serial_number"
	AttrStakeholderKind      = "stakeholder_kind"
	AttrStartDate            = "start_date"
	AttrState                = "state"
	AttrStatus               = "status"
	AttrStrategicImportance  = "strategic_importance"
	AttrSupportAndOperations = "support_and_operations"
	AttrSystemKind           = "system_kind"
	AttrValidFrom            = "valid_from"
	AttrValidUntil           = "valid_until"
	AttrVendor               = "vendor"
	AttrVendorAndModel       = "vendor_and_model"
	AttrVendorSupportUntil   = "vendor_support_until"
	AttrVersion              = "version"
	AttrWarrantyUntil        = "warranty_until"
)

// Attributes of a relation ; 'Description' is AttrDescription.
const (
	RelAttrDirection        = "direction"
	RelAttrProtocol         = "protocol"
	RelAttrExchangeFormat   = "exchange_format"
	RelAttrModeAndFrequency = "mode_and_frequency"
	RelAttrDataObjects      = "data_objects"
	RelAttrEffect           = "effect"
)

// Choice values
const (
	LifecyclePlanned    = "planned"
	LifecycleActive     = "active"
	LifecyclePhasingOut = "phasing_out"
	LifecycleRetired    = "retired"

	StateCurrent    = "current"
	StateTarget     = "target"
	StateTransition = "transition"

	CritLow              = "low"
	CritImportant        = "important"
	CritBusinessCritical = "business_critical"

	// KindGoal and KindDriver are the values of the field ‘kind’ of a strategy
	// element; an empty kind counts as a goal (IsGoal).
	KindGoal   = "goal"
	KindDriver = "driver"

	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"

	ImportanceDifferentiating = "differentiating"
	ImportanceStandard        = "standard"
	ImportanceMandatory       = "mandatory"

	CapKindOperational = "operational"
	CapKindSteering    = "steering"
	CapKindDynamic     = "dynamic"

	// Portfolio decisions: the field may get further values later
	DecisionTolerate  = "tolerate"
	DecisionInvest    = "invest"
	DecisionMigrate   = "migrate"
	DecisionEliminate = "eliminate"

	EnvProduction  = "production"
	EnvTest        = "test"
	EnvDevelopment = "development"
	EnvAcceptance  = "acceptance"

	StatusPlanned    = "planned"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusOnHold     = "on_hold"

	LocDataCenter  = "data_center"
	LocCloudRegion = "cloud_region"
	LocOffice      = "office"
	LocBranch      = "branch"

	DataPersonal     = "personal"
	DataConfidential = "confidential"
	DataInternal     = "internal"
	DataPublic       = "public"

	ProtNormal   = "normal"
	ProtHigh     = "high"
	ProtVeryHigh = "very_high"

	EffectNew      = "new"
	EffectChanges  = "changes"
	EffectReplaces = "replaces"
	EffectRetires  = "retires"

	StakeholderInternal = "internal"
	StakeholderExternal = "external"
)

// Relation types
const (
	RelSupports          = "supports"
	RelRunsOn            = "runs_on"
	RelContributesTo     = "contributes_to"
	RelExchangesDataWith = "exchanges_data_with"
	RelDependsOn         = "depends_on"
	RelReplaces          = "replaces"
	RelPartOf            = "part_of"
	RelProcesses         = "processes"
	RelAffects           = "affects"
	RelServes            = "serves"
	RelLocatedIn         = "located_in"
	RelPerforms          = "performs"
	RelUses              = "uses"
	RelHasConcern        = "has_concern"
)

// Keys outside the metamodel that are currently the same as a model name and
// therefore also live here : gap kinds, severities, write status, kind of
// maintainer.
const (
	GapSupport        = "support"
	GapCapability     = "capability_unsupported"
	GapApplication    = "application_without_capability"
	GapNoRelation     = "no_relation"
	GapConflict       = "conflict"
	GapNoOwner        = "no_owner"
	GapValidity       = "validity"
	GapNoBusinessUnit = "no_business_unit"
	GapRing           = "ring"
	// gap kinds 10 to 13, only in the current state
	GapInitiativeOverdue       = "initiative_overdue"
	GapInitiativeWithoutGoal   = "initiative_without_goal"
	GapInitiativeWithoutEffect = "initiative_without_effect"
	GapDependencyConflict      = "dependency_conflict"
	// gap kind 14, only in the current state
	GapDriverWithoutGoal = "driver_without_goal"
	// gap kind 15, only in the current state and only when there is at least
	// one 'has a concern about'
	GapGoalWithoutStakeholder = "goal_without_stakeholder"
	// gap kinds 16 to 20 of the portfolio, only in the current state and only
	// when at least one application is rated
	GapEliminateWithoutInitiative = "eliminate_without_initiative"
	GapMigrateWithoutSuccessor    = "migrate_without_successor"
	GapDecisionAgainstGrid        = "decision_against_grid"
	GapAssessmentAgainstFacts     = "assessment_against_facts"
	GapApplicationUnassessed      = "application_unassessed"

	SevHigh   = "high"
	SevMedium = "medium"
	SevLow    = "low"

	// Keys of derived details in /api/v1 (derived, reasons; A.5);
	// criticality, operating mode and protection need are named like their fields
	DerivedActionNeeded = "action_needed"
	DerivedUsedBy       = "used_by"
	DerivedLocation     = "location"
	// suggested portfolio decision, only with both ratings
	DerivedPortfolioSuggestion = "portfolio_suggestion"

	// Values of the API /api/v1
	DetailOrigin = "origin"   // detail=origin: all values of every source
	ViaManual    = "manual"   // APIValue.via: value from the UI
	ViaToken     = "token"    // WhoAmI.via: access key
	ViaSession   = "session"  // WhoAmI.via: UI session
	MapSaved     = "saved"    // APIImportSheet.mapping: saved mapping
	MapTemplate  = "template" // … unchanged header row of an import template
	MapProvided  = "provided" // … sent with the request
	SheetAll     = "all"      // /api/v1/imports: sheet=all reads all matching sheets

	// Picture (mode in /api/picture, /api/graph, /api/v1/picture, A.5): current
	// state today or target state at the reference date
	ModeCurrent = "current"
	ModeTarget  = "target"
	// ModeCompare is the third view of the map only (difference view): the UI
	// shows the target state at the reference date with the plan comparison
	// (/api/compare); /api/picture does not accept it.
	ModeCompare = "compare"

	// Status of a row on import and on writing via /api/v1 , display text
	// write.<status>
	WriteNew       = "created"
	WriteChanged   = "changed"
	WriteUnchanged = "unchanged"
	WriteError     = "error"

	MaintUnit = "business_unit" // kind of maintainer (store.go), prepared
)

// Impact of a relation type in the dependency graph (analysis.RelImpact):
// which end a failure reaches. /api/state relTypes[].impact carries
// analysis.DialogImpact, which adds ImpactPicture.
const (
	ImpactToTarget = "to_target" // failure of From hits To
	ImpactToSource = "to_source" // failure of To hits From
	ImpactBoth     = "both"      // either way
	ImpactNone     = ""          // no impact
	ImpactPicture  = "picture"   // no impact in the graph, but takes effect in the target state ('affects')
)

// Keys returns the model keys with their English names for the UI (/api/state,
// keys). So no model name appears there as text; app.js compares with
// K.rel.runs_on and so on. Name and value are the same.
func Keys() map[string]map[string]string {
	return map[string]map[string]string{
		"type": {
			"strategy": TypeStrategy, "capability": TypeCapability, "application": TypeApplication,
			"it_system": TypeITSystem, "hardware": TypeHardware, "business_unit": TypeBusinessUnit,
			"stakeholder": TypeStakeholder,
			"initiative":  TypeInitiative, "location": TypeLocation, "data_object": TypeDataObject,
		},
		"attr": {
			"name": AttrName, "description": AttrDescription, "lifecycle_status": AttrLifecycleStatus, "kind": AttrKind,
			"state": AttrState, "responsible": AttrResponsible, "criticality": AttrCriticality,
			"maturity": AttrMaturity, "status": AttrStatus, "start_date": AttrStartDate, "end_date": AttrEndDate,
			"adm_phase":          AttrADMPhase,
			"portfolio_decision": AttrPortfolioDecision,
			"business_value":     AttrBusinessValue, "technical_quality": AttrTechnicalQuality, "assessment_note": AttrAssessmentNote,
			"operating_mode": AttrOperatingMode, "protection_need": AttrProtectionNeed,
		},
		"relattr": {
			"direction": RelAttrDirection, "protocol": RelAttrProtocol, "exchange_format": RelAttrExchangeFormat,
			"mode_and_frequency": RelAttrModeAndFrequency, "data_objects": RelAttrDataObjects,
			"description": AttrDescription, "effect": RelAttrEffect,
		},
		"rel": {
			"supports": RelSupports, "runs_on": RelRunsOn, "contributes_to": RelContributesTo,
			"exchanges_data_with": RelExchangesDataWith, "depends_on": RelDependsOn, "replaces": RelReplaces,
			"part_of": RelPartOf, "processes": RelProcesses, "affects": RelAffects, "serves": RelServes,
			"located_in": RelLocatedIn, "performs": RelPerforms, "uses": RelUses,
			"has_concern": RelHasConcern,
		},
		"lifecycle": {
			"planned": LifecyclePlanned, "active": LifecycleActive, "phasing_out": LifecyclePhasingOut,
			"retired": LifecycleRetired,
		},
		"kind":   {"goal": KindGoal, "driver": KindDriver},
		"crit":   {"low": CritLow, "important": CritImportant, "business_critical": CritBusinessCritical},
		"impact": {"to_target": ImpactToTarget, "to_source": ImpactToSource, "both": ImpactBoth},
		"status": {
			"planned": StatusPlanned, "in_progress": StatusInProgress, "completed": StatusCompleted,
			"on_hold": StatusOnHold,
		},
		"effect": {"new": EffectNew, "changes": EffectChanges, "replaces": EffectReplaces, "retires": EffectRetires},
		"gap": {
			"support": GapSupport, "capability_unsupported": GapCapability,
			"application_without_capability": GapApplication, "no_relation": GapNoRelation,
			"conflict": GapConflict, "no_owner": GapNoOwner, "validity": GapValidity,
			"no_business_unit": GapNoBusinessUnit, "ring": GapRing,
			"initiative_overdue": GapInitiativeOverdue, "initiative_without_goal": GapInitiativeWithoutGoal,
			"initiative_without_effect": GapInitiativeWithoutEffect, "dependency_conflict": GapDependencyConflict,
			"driver_without_goal": GapDriverWithoutGoal, "goal_without_stakeholder": GapGoalWithoutStakeholder,
			"eliminate_without_initiative": GapEliminateWithoutInitiative, "migrate_without_successor": GapMigrateWithoutSuccessor,
			"decision_against_grid": GapDecisionAgainstGrid, "assessment_against_facts": GapAssessmentAgainstFacts,
			"application_unassessed": GapApplicationUnassessed,
		},
		"severity": {"high": SevHigh, "medium": SevMedium, "low": SevLow},
		"mode":     {"current": ModeCurrent, "target": ModeTarget, "compare": ModeCompare},
		"source":   {"manual": ManualSource},
		"write":    {"created": WriteNew, "changed": WriteChanged, "unchanged": WriteUnchanged, "error": WriteError},
	}
}

// ---------------------------------------------------------------------------
// Schema: element types and attributes
// ---------------------------------------------------------------------------

// AttrDef describes one attribute of an element type or relation.
type AttrDef struct {
	Name string   `json:"name"`
	Kind string   `json:"kind"` // text, date, enum, int
	Enum []string `json:"enum"` // allowed values for Kind "enum", else empty
	// Main marks one of the most important fields of its type, shown first in
	// the side panel (at most five per type, the name excluded). Only for
	// /api/state (MainAttrs), not part of /api/v1.
	Main bool `json:"-"`
}

// TypeDef describes an element type. Label is the display text of the type
// (plural); it is not set here but in the language file (type.<id>);
// texts.go sets it at start-up.
type TypeDef struct {
	ID    string    `json:"id"`
	Label string    `json:"label"`
	Attrs []AttrDef `json:"attrs"`
}

func txt(n string) AttrDef              { return AttrDef{Name: n, Kind: "text", Enum: []string{}} }
func dat(n string) AttrDef              { return AttrDef{Name: n, Kind: "date", Enum: []string{}} }
func num(n string) AttrDef              { return AttrDef{Name: n, Kind: "int", Enum: []string{}} }
func enm(n string, v ...string) AttrDef { return AttrDef{Name: n, Kind: "enum", Enum: v} }

// mainFields marks the named fields of attrs as most important (AttrDef.Main);
// an unknown name is a programming error.
func mainFields(attrs []AttrDef, names ...string) []AttrDef {
	for _, n := range names {
		i := slices.IndexFunc(attrs, func(a AttrDef) bool { return a.Name == n })
		if i < 0 {
			panic("model: main field " + n + " unknown")
		}
		attrs[i].Main = true
	}
	return attrs
}

// MainAttrs returns the most important fields of type typ in model order
// (AttrDef.Main), for the side panel via /api/state.
func MainAttrs(typ string) []string {
	out := []string{}
	if td := TypeByID(typ); td != nil {
		for _, a := range td.Attrs {
			if a.Main {
				out = append(out, a.Name)
			}
		}
	}
	return out
}

func cat(parts ...[]AttrDef) []AttrDef {
	var out []AttrDef
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func lifecycleAttrs() []AttrDef {
	return []AttrDef{
		enm(AttrLifecycleStatus, LifecyclePlanned, LifecycleActive, LifecyclePhasingOut, LifecycleRetired),
		enm(AttrState, StateCurrent, StateTarget, StateTransition),
		dat(AttrValidFrom), dat(AttrValidUntil), txt(AttrResponsible),
	}
}

func supportAttrs() []AttrDef {
	return []AttrDef{txt(AttrSupportAndOperations), dat(AttrVendorSupportUntil), dat(AttrInternalSupportUntil)}
}

// portfolioAttrs are the fields of the portfolio assessment: two axes from 1
// to 4, the decision (own right, accounts.FieldRight) and one rationale for
// both.
func portfolioAttrs() []AttrDef {
	return []AttrDef{num(AttrBusinessValue), num(AttrTechnicalQuality),
		enm(AttrPortfolioDecision, DecisionTolerate, DecisionInvest, DecisionMigrate, DecisionEliminate), txt(AttrAssessmentNote)}
}

// PortfolioTypes are the element types with a portfolio assessment: the
// calculation (analysis.Portfolio) and the API follow this list, not the type
// 'application'. A type on it needs the fields of portfolioAttrs.
var PortfolioTypes = []string{TypeApplication}

func critAttr() AttrDef { return enm(AttrCriticality, CritLow, CritImportant, CritBusinessCritical) }

var Types = []TypeDef{
	// mainFields(…): the most important fields of each type
	{TypeStrategy, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrDescription), enm(AttrKind, KindGoal, KindDriver),
			enm(AttrPriority, PriorityHigh, PriorityMedium, PriorityLow)},
		lifecycleAttrs()),
		AttrDescription, AttrPriority, AttrLifecycleStatus, AttrResponsible)},
	{TypeCapability, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrDescription), num(AttrHierarchyLevel), num(AttrMaturity),
			enm(AttrStrategicImportance, ImportanceDifferentiating, ImportanceStandard, ImportanceMandatory),
			enm(AttrCapabilityKind, CapKindOperational, CapKindSteering, CapKindDynamic)},
		lifecycleAttrs()),
		AttrDescription, AttrStrategicImportance, AttrMaturity, AttrLifecycleStatus, AttrResponsible)},
	{TypeApplication, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrBusinessPurpose), txt(AttrApplicationType), txt(AttrVendor), txt(AttrVersion),
			critAttr(), txt(AttrOperatingMode)},
		lifecycleAttrs(), supportAttrs(), portfolioAttrs()),
		AttrBusinessPurpose, AttrLifecycleStatus, AttrResponsible, AttrCriticality, AttrVendorSupportUntil)},
	{TypeITSystem, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrSystemKind), txt(AttrOSAndVersion),
			enm(AttrEnvironment, EnvProduction, EnvTest, EnvDevelopment, EnvAcceptance),
			critAttr()}, // optional, otherwise derived (crit.go)
		lifecycleAttrs(), supportAttrs()),
		AttrSystemKind, AttrLifecycleStatus, AttrResponsible, AttrCriticality, AttrVendorSupportUntil)},
	{TypeHardware, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrDeviceType), txt(AttrVendorAndModel), txt(AttrSerialNumber),
			dat(AttrPurchaseDate), dat(AttrWarrantyUntil),
			critAttr()}, // optional, otherwise derived (crit.go)
		lifecycleAttrs()),
		AttrDeviceType, AttrLifecycleStatus, AttrResponsible, AttrCriticality, AttrWarrantyUntil)},
	// Business unit: no layer of the map; hierarchy only via 'is part of', no
	// criticality. 'Responsible' = head.
	{TypeBusinessUnit, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrDescription), txt(AttrAbbreviation)},
		lifecycleAttrs()),
		AttrDescription, AttrAbbreviation, AttrResponsible)},
	// Stakeholder: a group or class with a concern, no person; no layer of the
	// map. 'Responsible' = contact.
	{TypeStakeholder, "", mainFields(cat(
		[]AttrDef{txt(AttrName), txt(AttrDescription),
			enm(AttrStakeholderKind, StakeholderInternal, StakeholderExternal)},
		lifecycleAttrs()),
		AttrDescription, AttrStakeholderKind, AttrResponsible)},
	{TypeInitiative, "", mainFields([]AttrDef{txt(AttrName), txt(AttrDescription),
		enm(AttrStatus, StatusPlanned, StatusInProgress, StatusCompleted, StatusOnHold),
		dat(AttrStartDate), dat(AttrEndDate), txt(AttrResponsible), txt(AttrADMPhase)},
		AttrStatus, AttrStartDate, AttrEndDate, AttrResponsible, AttrDescription)},
	{TypeLocation, "", mainFields([]AttrDef{txt(AttrName),
		enm(AttrLocationType, LocDataCenter, LocCloudRegion, LocOffice, LocBranch),
		txt(AttrAddressOrRegion), txt(AttrOperator)},
		AttrLocationType, AttrAddressOrRegion, AttrOperator)},
	{TypeDataObject, "", mainFields([]AttrDef{txt(AttrName),
		enm(AttrDataClass, DataPersonal, DataConfidential, DataInternal, DataPublic),
		enm(AttrProtectionNeed, ProtNormal, ProtHigh, ProtVeryHigh),
		txt(AttrBusinessOwner), txt(AttrRetentionPeriod)},
		AttrDataClass, AttrProtectionNeed, AttrBusinessOwner)},
}

// TypeByID returns the element type with the given ID, nil if unknown.
func TypeByID(id string) *TypeDef {
	for i := range Types {
		if Types[i].ID == id {
			return &Types[i]
		}
	}
	return nil
}

// The display texts of the types (TypeDef.Label) come from the language
// file; set at start-up, after the language files are loaded (package variable texts).
func init() {
	for i := range Types {
		Types[i].Label = lang.T(lang.Default, "type."+Types[i].ID)
	}
}

// TypesIn returns the types with their display text (Label) in language lng.
func TypesIn(lng string) []TypeDef {
	out := append([]TypeDef{}, Types...)
	for i := range out {
		out[i].Label = TypeLabel(lng, out[i].ID)
	}
	return out
}

// TypeLabel returns the display text of a type, the ID itself for an unknown type.
func TypeLabel(lng, id string) string {
	if TypeByID(id) == nil {
		return id
	}
	return lang.T(lng, "type."+id)
}

// Display texts of the model as part of a message: they become text only at
// the edge, in the language of the request.

// TypeArg is the display text of a type, the ID itself for an unknown type.
func TypeArg(id string) lang.Arg {
	if TypeByID(id) == nil {
		return lang.Arg{V: id}
	}
	return lang.ArgOf(lang.NewMsg(lang.TypeKey(id)))
}

// AttrArg is the display text of an element field; unknown names unchanged.
func AttrArg(name string) lang.Arg {
	if !lang.HasText(lang.AttrKey(name)) {
		return lang.Arg{V: name}
	}
	return lang.ArgOf(lang.NewMsg(lang.AttrKey(name)))
}

// FieldArg is the display text of a field on an element, otherwise on a
// relation (like lang.FieldLabel); unknown names unchanged.
func FieldArg(name string) lang.Arg {
	switch {
	case lang.HasText(lang.AttrKey(name)):
		return lang.ArgOf(lang.NewMsg(lang.AttrKey(name)))
	case lang.HasText(lang.RelAttrKey(name)):
		return lang.ArgOf(lang.NewMsg(lang.RelAttrKey(name)))
	}
	return lang.Arg{V: name}
}

// RelArg is the display text of a relation type; unknown names unchanged.
func RelArg(name string) lang.Arg {
	if !lang.HasText(lang.RelKey(name)) {
		return lang.Arg{V: name}
	}
	return lang.ArgOf(lang.NewMsg(lang.RelKey(name)))
}

// ValueArg is the display text of a value in field attr (choice value), otherwise the value.
func ValueArg(attr, v string) lang.Arg {
	if k := lang.EnumKeyOf(attr)(v); lang.HasText(k) {
		return lang.ArgOf(lang.NewMsg(k))
	}
	return lang.Arg{V: v}
}

// SourceArg is the display text of a source (only 'manual' has its own).
func SourceArg(name string) lang.Arg {
	if name == ManualSource {
		return lang.ArgOf(lang.NewMsg("source." + ManualSource))
	}
	return lang.Arg{V: name}
}

// errArg is the message of an error as a value (errors without a message: their text).
func errArg(err error) lang.Arg { return lang.ArgOf(err) }

// RejectErr is a rejected input at field field with the message of err.
func RejectErr(field string, err error) error {
	var me lang.MsgError
	if errors.As(err, &me) {
		return &UserError{Field: field, M: me.Message()}
	}
	return &UserError{Field: field, M: lang.NewMsg("fmt.text", "text", err.Error())}
}

// TypeIDs returns the keys of all element types in the order of Types.
func TypeIDs() []string {
	out := make([]string, 0, len(Types))
	for _, t := range Types {
		out = append(out, t.ID)
	}
	return out
}

// RelTypeNames returns the keys of all relation types in the order of
// RelTypes.
func RelTypeNames() []string {
	out := make([]string, 0, len(RelTypes))
	for _, rt := range RelTypes {
		out = append(out, rt.Name)
	}
	return out
}

// Attr returns the attribute definition with the given name, nil if the type has none.
func (t *TypeDef) Attr(name string) *AttrDef {
	for i := range t.Attrs {
		if t.Attrs[i].Name == name {
			return &t.Attrs[i]
		}
	}
	return nil
}

// RelType is a relation type with its allowed combinations.
type RelType struct {
	Name string   `json:"name"`
	Sig  []string `json:"sig"` // "from>to", "*" = any, "same" = same type
	// Except lists the types that may not be at either end, even if Sig
	// matches (such as 'depends on' not with a business unit, nor with a
	// stakeholder).
	Except []string `json:"except,omitempty"`
}

var RelTypes = []RelType{
	{RelSupports, []string{TypeApplication + ">" + TypeCapability}, nil},
	{RelRunsOn, []string{TypeApplication + ">" + TypeITSystem, TypeITSystem + ">" + TypeITSystem, TypeITSystem + ">" + TypeHardware}, nil},
	{RelContributesTo, []string{TypeCapability + ">" + TypeStrategy, TypeStrategy + ">" + TypeStrategy}, nil},
	{RelExchangesDataWith, []string{TypeApplication + ">" + TypeApplication}, nil},
	{RelDependsOn, []string{"*>*"}, []string{TypeBusinessUnit, TypeStakeholder}},
	{RelReplaces, []string{"same"}, nil},
	{RelPartOf, []string{"same"}, nil},
	{RelProcesses, []string{TypeApplication + ">" + TypeDataObject}, nil},
	{RelAffects, []string{TypeInitiative + ">*"}, []string{TypeStakeholder}},
	{RelServes, []string{TypeInitiative + ">" + TypeStrategy}, nil},
	{RelLocatedIn, []string{TypeITSystem + ">" + TypeLocation, TypeHardware + ">" + TypeLocation}, nil},
	{RelPerforms, []string{TypeBusinessUnit + ">" + TypeCapability}, nil},
	{RelUses, []string{TypeBusinessUnit + ">" + TypeApplication}, nil},
	// Stakeholders and organization units have concerns at strategy elements
	// (goals and drivers); no impact
	{RelHasConcern, []string{TypeStakeholder + ">" + TypeStrategy, TypeBusinessUnit + ">" + TypeStrategy}, nil},
}

// RelAttrs are the attributes of a relation (interface details).
var RelAttrs = []AttrDef{
	txt(RelAttrDirection), txt(RelAttrProtocol), txt(RelAttrExchangeFormat), txt(RelAttrModeAndFrequency),
	txt(RelAttrDataObjects), txt(AttrDescription),
	enm(RelAttrEffect, EffectNew, EffectChanges, EffectReplaces, EffectRetires), // only for "affects"
}

// RelNotAllowed returns the message 'relation is not allowed between type
// and type' after RelTypeOK (manual maintenance, import, API); if one end is
// a business unit, the version with a hint (key + "_business_unit"), if
// one end is a stakeholder, the one for stakeholders (key + "_stakeholder").
func RelNotAllowed(key string, rel lang.Arg, from, to string) lang.Msg {
	switch {
	case from == TypeStakeholder || to == TypeStakeholder:
		key += "_stakeholder"
	case from == TypeBusinessUnit || to == TypeBusinessUnit:
		key += "_business_unit"
	}
	return lang.NewMsg(key, "relation", rel, "from", TypeArg(from), "to", TypeArg(to))
}

// Fields that can be mapped on relation import (display text
// import.column.<field>)
const (
	RelFieldType = "relation_type"
	RelFieldFrom = "from"
	RelFieldTo   = "to"
)

var RelFields = []string{RelFieldType, RelFieldFrom, RelFieldTo}

// RelFieldKey returns the language key of the columns of a relation row
// (relation type, from, to), otherwise of a relation attribute.
func RelFieldKey(name string) string {
	for _, f := range RelFields {
		if f == name {
			return "import.column." + name
		}
	}
	return lang.RelAttrKey(name)
}

// Import targets other than the element types
const (
	TargetUpdate    = "update"
	TargetRelations = "relations"
)

// RelTypeOK reports whether the relation type name is known and whether it
// is allowed from type from to type to.
func RelTypeOK(name, from, to string) (known, ok bool) {
	for _, rt := range RelTypes {
		if rt.Name != name {
			continue
		}
		if slices.Contains(rt.Except, from) || slices.Contains(rt.Except, to) {
			return true, false
		}
		for _, s := range rt.Sig {
			switch {
			case s == "same" && from == to, s == "*>*":
				return true, true
			case s == from+">"+to, s == from+">*":
				return true, true
			}
		}
		return true, false
	}
	return false, false
}

// ---------------------------------------------------------------------------
// Data: values carry their origin, one value per source
// ---------------------------------------------------------------------------

// Value is the value of a field from one source, with time, account and way.
type Value struct {
	Source string    `json:"source"`
	V      string    `json:"v"`
	At     time.Time `json:"at"`
	// By is the ID of the account that wrote the value; empty for values from
	// before login existed.
	By string `json:"by,omitempty"`
	// Via is the way of the value. "" = file import or input in the UI,
	// ViaDelivery = delivered via the API.
	Via string `json:"via,omitempty"`
}

// ViaDelivery marks a value or log entry that came via the API (delivery
// key), not from a file.
const ViaDelivery = "delivery"

// Element is an element with its key, type and the values of every source per field.
type Element struct {
	Key   string             `json:"key"`
	Type  string             `json:"type"`
	Attrs map[string][]Value `json:"attrs"`
}

// Relation is a typed, directed relation between two elements, with attribute values per source.
type Relation struct {
	ID    string             `json:"id"`
	Type  string             `json:"type"`
	From  string             `json:"from"`
	To    string             `json:"to"`
	Attrs map[string][]Value `json:"attrs"`
	// CreatedBySource is the source that created the relation, empty for
	// relations from before that. Set only on creation.
	CreatedBySource string `json:"createdBySource,omitempty"`
	// AllowRing is set only by tests, to recreate old data with a ring (from
	// before the ring check); there rings in 'is part of' remain, otherwise
	// the check would fail.
	AllowRing bool `json:"-"`
}

// ImportLog is an entry in the import log (file import or bulk delivery).
type ImportLog struct {
	Time      time.Time `json:"time"`
	File      string    `json:"file"`
	Sheet     string    `json:"sheet"`
	Source    string    `json:"source"`
	Target    string    `json:"target"`
	New       int       `json:"new"`
	Changed   int       `json:"changed"`
	Unchanged int       `json:"unchanged"`
	Errors    int       `json:"errors"`
	Conflicts int       `json:"conflicts"`
	User      string    `json:"user,omitempty"` // account ID of who imported
	Kind      string    `json:"kind"`           // LogImport (file) or ViaDelivery (bulk delivery)
}

// LogImport marks an import log entry for a file import.
const LogImport = "import"

// ---------------------------------------------------------------------------
// Accounts, sessions, failed attempts, audit log
// ---------------------------------------------------------------------------

// Roles. The maintainer changes only elements where they are listed under
// 'Maintaining accounts'; the database knows the role since migration 0002.
const (
	RoleReader     = "reader"
	RoleArchitect  = "architect"
	RoleAdmin      = "admin"
	RoleMaintainer = "maintainer"
)

// User is a user account. Username is lower case and unique. PasswordHash must
// never appear in an API response; there are separate types for display.
type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"displayName"`
	Role         string    `json:"role"`
	PasswordHash string    `json:"passwordHash"`
	Active       bool      `json:"active"`
	AuthSource   string    `json:"authSource"` // "local"; later OIDC/LDAP
	ExternalID   string    `json:"externalId"`
	CreatedAt    time.Time `json:"createdAt"`
	LastLoginAt  time.Time `json:"lastLoginAt"` // zero value: never logged in
	// MustChangePassword: start password, choose your own first
	MustChangePassword bool `json:"mustChangePassword,omitempty"`
	// Kind is empty for people, KindService for service accounts. A service
	// account has no password, never logs in and only carries access keys; its
	// role does not count.
	Kind string `json:"kind,omitempty"`
	// Language is the chosen language (name of the language file), empty = not
	// chosen; then the browser, else German (migration 10)
	Language string `json:"language,omitempty"`
	// LastTenant is the tenant used last (multi-tenant mode, migration 12),
	// preselected on the choice page; 0 = none.
	LastTenant int64 `json:"lastTenant,omitempty"`
	// PasswordResetAt is the time the administration of the program set a
	// start password (multi-tenant mode, migration 13); the person sees a
	// note after signing in until they confirm it. Zero value: no note.
	PasswordResetAt time.Time `json:"passwordResetAt,omitzero"`
}

// KindService marks a service account.
const KindService = "service"

// KindPerson marks the account of a person (column users.kind).
const KindPerson = "person"

// Roles of an access key.
const (
	TokenRead    = "read"    // read only
	TokenDeliver = "deliver" // read and deliver under exactly one source
)

// APIToken is an access key for other programs. Only the hash is stored, never
// the key itself.
type APIToken struct {
	ID         string   `json:"id"`     // identifier, not secret
	UserID     string   `json:"userId"` // service account
	Label      string   `json:"label"`
	Role       string   `json:"role"`   // TokenRead or TokenDeliver
	Source     string   `json:"source"` // source of a delivery key, else empty
	Types      []string `json:"types"`  // allowed element types, empty = all
	SecretHash string   `json:"secretHash"`

	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
	ExpiresAt time.Time `json:"expiresAt"`
	RevokedAt time.Time `json:"revokedAt"` // zero value: not revoked
	RevokedBy string    `json:"revokedBy"`

	ExpiryNotedAt   time.Time `json:"expiryNotedAt"`   // notice 'expires soon' logged
	RejectedNotedAt time.Time `json:"rejectedNotedAt"` // last logged rejection
	LastUsedAt      time.Time `json:"lastUsedAt"`
	LastUsedFrom    string    `json:"lastUsedFrom"`
	// TenantID is the tenant the key belongs to (multi-tenant mode,
	// migration 12); 0 in single mode.
	TenantID int64 `json:"tenantId,omitempty"`
}

// Session is a login session. Only the hash of the session key is stored,
// never the key itself.
type Session struct {
	IDHash     string    `json:"idHash"`
	UserID     string    `json:"userId"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	ExpiresAt  time.Time `json:"expiresAt"` // latest end
	// TenantID is the active tenant of the session (multi-tenant mode,
	// migration 12); 0 = none chosen yet, and always 0 in single mode.
	TenantID int64 `json:"tenantId,omitempty"`
}

// Tenant is a tenant of the multi-tenant mode (migration 12): a running
// number, never reused, and a display name. Its data file is named after
// the number only.
type Tenant struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	// Status is TenantActive, TenantArchived or TenantDeleted (migration
	// 14); empty counts as active.
	Status string `json:"status"`
	// Generation counts the times the data file was replaced (restore,
	// reset; migration 14); a window loaded with an older one must reload.
	Generation int64 `json:"generation"`
	// ArchivedAt and DeletedAt are the times of these steps, zero if not.
	ArchivedAt time.Time `json:"archivedAt,omitzero"`
	DeletedAt  time.Time `json:"deletedAt,omitzero"`
}

// States of a tenant (migration 14).
const (
	TenantActive   = "active"
	TenantArchived = "archived"
	TenantDeleted  = "deleted"
)

// Membership says that an account belongs to a tenant, with its role there.
type Membership struct {
	TenantID int64     `json:"tenantId"`
	UserID   string    `json:"userId"`
	Role     string    `json:"role"`
	Since    time.Time `json:"since"`
	// Generation and TenantStatus are read with the membership from the
	// tenant (migration 14), so that the check of a request needs no
	// second query; never stored with the membership.
	Generation   int64  `json:"-"`
	TenantStatus string `json:"-"`
}

// File roles of a database file (migration 12): FileCentral is the central
// file of the multi-tenant mode, FileTenant the data file of one tenant.
// A file without a role is a file of the single mode.
const (
	FileCentral = "central"
	FileTenant  = "tenant"
)

// LoginFailure counts failed attempts per user name and sender address.
// Username can also be a name that does not exist.
type LoginFailure struct {
	Username    string    `json:"username"`
	Remote      string    `json:"remote"`
	Count       int       `json:"count"`
	LockedUntil time.Time `json:"lockedUntil"` // zero value: not locked
	LastAt      time.Time `json:"lastAt"`
}

// AuditEntry is an entry in the audit log.
type AuditEntry struct {
	Seq    int64     `json:"seq"` // running number, sets the order
	Time   time.Time `json:"time"`
	UserID string    `json:"userId"` // empty if nobody was logged in
	Action string    `json:"action"`
	Object string    `json:"object"`
	Detail string    `json:"detail"` // summary text as it was written
	Remote string    `json:"remote"`
	// Msg is the summary text as key and values; missing in older entries. The
	// audit log page shows it in the language of the reader, otherwise Detail.
	Msg *lang.Msg `json:"msg,omitempty"`
}

// ---------------------------------------------------------------------------
// Conflict resolution: highest priority wins, on a tie the more
// recent delivery. Losing, differing values stay visible.
// ---------------------------------------------------------------------------

// ValueView is a value as shown: source, value, priority, person and way.
type ValueView struct {
	Source string `json:"src"`
	V      string `json:"v"`
	Prio   int    `json:"prio"`
	By     string `json:"by,omitempty"` // display name of the person (only in the view for the UI)
	Via    string `json:"via,omitempty"`
}

// Resolve chooses the resolved value from the values of the sources. prio
// holds the priority of each source (Tx.Sources).
func Resolve(prio map[string]int, vals []Value) (win ValueView, alt []ValueView, ok bool) {
	if len(vals) == 0 {
		return win, nil, false
	}
	best := 0
	better := func(a, b Value) bool {
		pa, pb := prio[a.Source], prio[b.Source]
		if pa != pb {
			return pa > pb
		}
		if !a.At.Equal(b.At) {
			return a.At.After(b.At)
		}
		return a.Source < b.Source
	}
	for i := range vals {
		if better(vals[i], vals[best]) {
			best = i
		}
	}
	w := vals[best]
	win = ValueView{Source: w.Source, V: w.V, Prio: prio[w.Source], Via: w.Via}
	for i, v := range vals {
		if i != best && v.V != w.V {
			alt = append(alt, ValueView{Source: v.Source, V: v.V, Prio: prio[v.Source], Via: v.Via})
		}
	}
	sort.Slice(alt, func(i, j int) bool { return alt[i].Prio > alt[j].Prio })
	return win, alt, true
}

// ResolvedV is the resolved value of a field after Resolve, empty without a value.
func ResolvedV(prio map[string]int, m map[string][]Value, attr string) string {
	w, _, ok := Resolve(prio, m[attr])
	if !ok {
		return ""
	}
	return w.V
}

// ImportTarget is a target of the import (element type, update or relations) with its columns.
type ImportTarget struct {
	ID    string    `json:"id"`
	Label string    `json:"label"`
	Attrs []string  `json:"attrs"`
	Defs  []AttrDef `json:"-"`
}

// ImportTargets returns the import targets with display text in language lng.
func ImportTargets(lng string) []ImportTarget {
	var out []ImportTarget
	for _, t := range Types {
		var names []string
		for _, a := range t.Attrs {
			names = append(names, a.Name)
		}
		out = append(out, ImportTarget{ID: t.ID, Label: TypeLabel(lng, t.ID), Attrs: names})
	}
	seen := map[string]bool{}
	var union []string
	for _, t := range Types {
		for _, a := range t.Attrs {
			if !seen[a.Name] {
				seen[a.Name] = true
				union = append(union, a.Name)
			}
		}
	}
	out = append(out, ImportTarget{ID: TargetUpdate, Label: lang.T(lng, "import.target."+TargetUpdate), Attrs: union})
	rel := append([]string{}, RelFields...)
	for _, a := range RelAttrs {
		rel = append(rel, a.Name)
	}
	out = append(out, ImportTarget{ID: TargetRelations, Label: lang.T(lng, "import.target."+TargetRelations), Attrs: rel})
	return out
}

// Trim removes white space at both ends of s.
func Trim(s string) string { return strings.TrimSpace(s) }

// ---------------------------------------------------------------------------
// Rejected inputs
// ---------------------------------------------------------------------------

// UserError is a rejected input (HTTP 400). Field names the field where the UI
// shows the message; M is the message, shown in the language of the request
// (lang.ErrorText).
type UserError struct {
	Field string
	M     lang.Msg
}

// Error returns the message in German.
func (e *UserError) Error() string { return e.M.In(lang.Default) }

// Message returns the message for display in any language.
func (e *UserError) Message() lang.Msg { return e.M }

// Reject returns a rejected input at field field with a message from the
// language file.
func Reject(field, key string, kv ...any) error {
	return &UserError{Field: field, M: lang.NewMsg(key, kv...)}
}

// ---------------------------------------------------------------------------
// Source of manual input and keys
// ---------------------------------------------------------------------------

// Source of manual input (display text 'manual') and its default priority.
const (
	ManualSource   = "manual"
	ManualPriority = 90
)

// IsGoal reports whether a strategy element with the resolved value kind of
// the field ‘kind’ is a goal: ‘goal’ or empty. A driver is not.
func IsGoal(kind string) bool { return kind == "" || kind == KindGoal }

// IsManualSource reports whether the name is reserved for the UI; it may
// not be used on import, otherwise an import would replace manual values.
// Reserved are the key and its display text in every language
// ('manuell').
func IsManualSource(name string) bool {
	_, ok := lang.Recognize([]string{ManualSource}, func(string) string { return "source." + ManualSource }, name)
	return ok
}

// SourceLabel returns the display text of a source; only the source of manual
// input has its own (source.manual), other sources are names given by users.
func SourceLabel(lng, name string) string {
	if name == ManualSource {
		return lang.T(lng, "source."+ManualSource)
	}
	return name
}

// KeyPrefix returns the default key prefix per type in the language
// (prefix.key.<type> in the language file: German S-, F-, V-, FB-, English
// G-, C-, IN-, BU-; A-, I-, H-, L-, D- in both), if there are no elements of the type yet.
func KeyPrefix(lng, typ string) string { return lang.T(lng, "prefix.key."+typ) }

// LocalKey returns a key with the German prefix of a type in the language
// ('FB-BSP-1' becomes 'BU-BSP-1' in English); other keys unchanged.
func LocalKey(lng, k string) string {
	best, out := "", k
	for _, td := range Types {
		if p := KeyPrefix(lang.Default, td.ID); strings.HasPrefix(k, p) && len(p) > len(best) {
			best, out = p, KeyPrefix(lng, td.ID)+k[len(p):]
		}
	}
	return out
}

// KeyPattern splits a key into prefix and running number.
var KeyPattern = regexp.MustCompile(`^(.*?)(\d+)$`)
