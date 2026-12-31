package importer

import (
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Recognition on import: key, display text in every language and aliases; the
// API accepts only keys.

// withLang adds another language file for one test.
func withLang(t *testing.T, lng string, m map[string]string) {
	t.Helper()
	lang.Texts()[lng] = m
	t.Cleanup(func() { delete(lang.Texts(), lng) })
}

func TestRecognizeAllLanguages(t *testing.T) {
	withLang(t, "xx", map[string]string{
		lang.TypeKey(model.TypeApplication):                                          "Applications",
		"alias." + lang.TypeKey(model.TypeHardware):                                  "Devices|Geräte",
		lang.AttrKey(model.AttrCriticality):                                          "Criticality",
		"alias." + lang.AttrKey(model.AttrLifecycleStatus):                           "Lebenszyklus",
		lang.EnumKeyOf(model.AttrCriticality)(model.CritBusinessCritical):            "Business critical",
		lang.RelKey(model.RelRunsOn):                                                 "runs on",
		"import.target." + model.TargetRelations:                                     "Relations",
		"import.column." + ColKey:                                                    "Identifier",
		"import.column." + model.RelFieldFrom:                                        "From",
		lang.EnumKeyOf(model.AttrLifecycleStatus)(model.LifecycleRetired):            "Retired",
		"alias." + lang.EnumKeyOf(model.AttrLifecycleStatus)(model.LifecycleRetired): "abgeschaltet",
	})
	app := model.TypeByID(model.TypeApplication)

	// Sheet names: display text of every language, key, alias, relations in the name
	for sheet, want := range map[string]string{
		"Applications":           model.TypeApplication,
		"Anwendungssysteme":      model.TypeApplication,
		model.TypeApplication:    model.TypeApplication,
		"  devices ":             model.TypeHardware,
		"Geräte":                 model.TypeHardware,
		"Abteilungen":            model.TypeBusinessUnit,
		"Organisationseinheiten": model.TypeBusinessUnit, // display today
		"Organization units":     model.TypeBusinessUnit,
		"Fachbereiche":           model.TypeBusinessUnit, // former display, now an alias
		"Business units":         model.TypeBusinessUnit,
		"Organisation units":     model.TypeBusinessUnit,
		"Organization":           "", // reserved like „Organisation“, although the beginning of „Organization units“
		"Organisations":          "",
		"Relations 2026":         model.TargetRelations,
		"Beziehungen":            model.TargetRelations,
		"Organisation":           "",
		"Sonstiges":              "",
	} {
		if got := GuessTarget(sheet); got != want {
			t.Errorf("guessTarget(%q) = %q, expected %q", sheet, got, want)
		}
	}

	// Column headers
	if err := newRepo(t).View(func(tx store.Tx) error {
		sg, err := Suggest(tx, model.TypeApplication, []string{"Identifier", "name", "criticality", "LEBENSZYKLUS", lang.AttrLabel(lang.Default, model.AttrResponsible), "Unbekannt"})
		if err != nil {
			return err
		}
		if sg.KeyColumn != "Identifier" || sg.Mapping["criticality"] != model.AttrCriticality || sg.Mapping["LEBENSZYKLUS"] != model.AttrLifecycleStatus ||
			sg.Mapping[lang.AttrLabel(lang.Default, model.AttrResponsible)] != model.AttrResponsible || sg.Mapping["name"] != model.AttrName || sg.Mapping["Unbekannt"] != "" {
			t.Errorf("mapping %+v", sg)
		}
		sg, err = Suggest(tx, model.TargetRelations, []string{"relation_type", "From", "Nach (Kennung)", "description"})
		if err != nil {
			return err
		}
		if sg.Mapping["relation_type"] != model.RelFieldType || sg.Mapping["From"] != model.RelFieldFrom || sg.Mapping["Nach (Kennung)"] != model.RelFieldTo ||
			sg.Mapping["description"] != model.AttrDescription || sg.KeyColumn != "" {
			t.Errorf("mapping relations %+v", sg)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Enum values and relation types
	crit := app.Attr(model.AttrCriticality)
	lc := app.Attr(model.AttrLifecycleStatus)
	for _, c := range []struct {
		a    *model.AttrDef
		in   string
		want string
	}{
		{crit, "business critical", model.CritBusinessCritical},
		{crit, lang.EnumLabel(lang.Default, model.AttrCriticality, model.CritBusinessCritical), model.CritBusinessCritical},
		{crit, model.CritBusinessCritical, model.CritBusinessCritical},
		{lc, "Abgeschaltet", model.LifecycleRetired},
		{lc, "retired", model.LifecycleRetired},
	} {
		if got, err := NormValue(c.a, c.in); err != nil || got != c.want {
			t.Errorf("normValue(%s, %q) = %q, %v; expected %q", c.a.Name, c.in, got, err, c.want)
		}
	}
	if got, ok := lang.Recognize(model.RelTypeNames(), lang.RelKey, "RUNS  on"); !ok || got != model.RelRunsOn {
		t.Errorf("relation type: %q %v", got, ok)
	}

	// API: only the key, written exactly so
	if got, err := NormValueKey(crit, " "+model.CritBusinessCritical+" "); err != nil || got != model.CritBusinessCritical {
		t.Errorf("normValueKey key: %q %v", got, err)
	}
	if _, err := NormValueKey(crit, "business critical"); err == nil {
		t.Error("normValueKey accepts a display text")
	}
}
