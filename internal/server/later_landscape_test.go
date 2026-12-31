package server

import (
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// laterLandscape is Nordwind with two more planned applications and an old server, for the
// cases that the sample data does not have:
//   - A-020 'Neue Handelsplattform' has its own 'Valid from' (31.12.2031)
//     and comes with V-006. It replaces ShopWerk (A-003, support until
//     30.06.2028) and SalesPilot (A-002, no support date): a successor
//     that only applies years after the end of support.
//   - A-022 'Reiseportal' comes with V-007 and replaces TravelEasy
//     (A-007); it only processes D-003, so its protection need is 'normal'.
//   - I-006 has had no vendor support since 2023 and carries ProFab ERP
//     (A-001, business-critical) until V-001 removes it: a gap that becomes
//     less severe.
//   - A-006 is changed by V-007 and V-006, two initiatives with different
//     ends.
//
// The values have the source and priority of the import (excel, 50).
func laterLandscape(t *testing.T) store.Repository {
	t.Helper()
	r := testkit.FullImport(t)
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	testkit.Update(t, r, func(tx store.Tx) error {
		for _, e := range []struct {
			key, typ string
			attrs    map[string]string
		}{
			{"A-020", model.TypeApplication, map[string]string{model.AttrName: "Neue Handelsplattform", model.AttrApplicationType: "SaaS",
				model.AttrCriticality: model.CritBusinessCritical, model.AttrLifecycleStatus: model.LifecyclePlanned, model.AttrState: model.StateTarget,
				model.AttrValidFrom: "2031-12-31", model.AttrResponsible: "IT-Leitung"}},
			{"A-022", model.TypeApplication, map[string]string{model.AttrName: "Reiseportal", model.AttrApplicationType: "SaaS",
				model.AttrCriticality: model.CritLow, model.AttrLifecycleStatus: model.LifecyclePlanned, model.AttrState: model.StateTarget,
				model.AttrValidFrom: "2028-06-30", model.AttrResponsible: "Leitung Finanzen"}},
			{"I-006", model.TypeITSystem, map[string]string{model.AttrName: "APP00 Altserver", model.AttrOSAndVersion: "Windows Server 2012 R2",
				model.AttrLifecycleStatus: model.LifecycleActive, model.AttrState: model.StateCurrent,
				model.AttrVendorSupportUntil: "2023-10-10", model.AttrResponsible: "IT-Leitung"}},
			{"V-006", model.TypeInitiative, map[string]string{model.AttrName: "Handelsplattform einführen", model.AttrStatus: model.StatusPlanned,
				model.AttrStartDate: "2027-01-01", model.AttrEndDate: "2031-12-31", model.AttrResponsible: "IT-Leitung"}},
			{"V-007", model.TypeInitiative, map[string]string{model.AttrName: "Reiseportal einführen", model.AttrStatus: model.StatusPlanned,
				model.AttrStartDate: "2027-06-01", model.AttrEndDate: "2028-06-30", model.AttrResponsible: "Leitung Finanzen"}},
		} {
			el := &model.Element{Key: e.key, Type: e.typ, Attrs: map[string][]model.Value{}}
			for a, v := range e.attrs {
				importer.SetValue(el.Attrs, a, "excel", v, "", "", now)
			}
			if err := tx.PutElement(el); err != nil {
				return err
			}
		}
		for _, rel := range []struct{ typ, from, to, effect string }{
			{model.RelReplaces, "A-020", "A-003", ""},
			{model.RelReplaces, "A-020", "A-002", ""},
			{model.RelReplaces, "A-022", "A-007", ""},
			{model.RelRunsOn, "A-001", "I-006", ""},
			{model.RelProcesses, "A-022", "D-003", ""},
			{model.RelServes, "V-006", "S-001", ""},
			{model.RelServes, "V-007", "S-001", ""},
			{model.RelAffects, "V-006", "A-020", model.EffectNew},
			{model.RelAffects, "V-006", "A-003", model.EffectReplaces},
			{model.RelAffects, "V-006", "A-002", model.EffectReplaces},
			{model.RelAffects, "V-006", "A-004", model.EffectChanges},
			{model.RelAffects, "V-006", "A-006", model.EffectChanges},
			{model.RelAffects, "V-007", "A-022", model.EffectNew},
			{model.RelAffects, "V-007", "A-007", model.EffectReplaces},
			{model.RelAffects, "V-007", "A-006", model.EffectChanges},
		} {
			rl := &model.Relation{ID: rel.typ + "|" + rel.from + "|" + rel.to, Type: rel.typ, From: rel.from, To: rel.to,
				Attrs: map[string][]model.Value{}, CreatedBySource: "excel"}
			if rel.effect != "" {
				importer.SetValue(rl.Attrs, model.RelAttrEffect, "excel", rel.effect, "", "", now)
			}
			if err := tx.PutRelation(rl); err != nil {
				return err
			}
		}
		return nil
	})
	return r
}
