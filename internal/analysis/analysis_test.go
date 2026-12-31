package analysis

// Tests of the analysis only (derived data from elements and relations),
// without import, accounts and server. In package analysis.

import (
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// TestDerivedRules checks special cases of the rules in derive.go.
func TestDerivedRules(t *testing.T) {
	val := func(v string) []model.Value { return []model.Value{{Source: "excel", V: v}} }
	el := func(key, typ string, attrs map[string]string) *model.Element {
		e := &model.Element{Key: key, Type: typ, Attrs: map[string][]model.Value{}}
		for k, v := range attrs {
			e.Attrs[k] = val(v)
		}
		return e
	}
	rel := func(typ, from, to string) *model.Relation {
		return &model.Relation{ID: typ + "|" + from + "|" + to, Type: typ, From: from, To: to}
	}
	els := []*model.Element{
		el("X1", "location", map[string]string{"name": "Keller", "operator": "EIGENER Betrieb"}),
		el("X2", "location", map[string]string{"name": "Leer"}),
		el("A1", "application", map[string]string{"name": "App"}),
		el("A2", "application", map[string]string{"operating_mode": "Cloud (SaaS)"}),
		el("I1", "it_system", map[string]string{"name": "VM"}),
		el("I2", "it_system", nil), el("I3", "it_system", nil), // cycle without location
		el("I4", "it_system", nil),
		el("H1", "hardware", nil),
		el("O1", "data_object", map[string]string{"name": "Normal", "protection_need": "normal"}),
		el("O2", "data_object", map[string]string{"name": "Hoch", "protection_need": "high"}),
		el("O3", "data_object", map[string]string{"name": "Auch hoch", "protection_need": "high"}),
		el("O4", "data_object", map[string]string{"name": "Ohne"}),
	}
	rels := []*model.Relation{
		rel("runs_on", "A1", "I1"), rel("runs_on", "I1", "H1"), rel("located_in", "H1", "X1"),
		rel("processes", "A1", "O1"), rel("processes", "A1", "O2"), rel("processes", "A1", "O3"), rel("processes", "A1", "O4"),
		rel("runs_on", "I2", "I3"), rel("runs_on", "I3", "I2"),
		rel("located_in", "I4", "X2"),
	}
	d := DeriveAttrs(lang.Default, map[string]int{"excel": 50}, els, rels)
	if a := d["A1"]; a == nil || a.Location != "X1" || a.OpMode.Value != "On-Premises (eigenes Haus)" || a.OpMode.From != "X1" ||
		a.Protection.Value != "high" || a.Protection.From != "O2" {
		t.Errorf("A1 over two levels, maximum, first one on a tie: %+v %+v %+v", a, a.OpMode, a.Protection)
	}
	if a := d["A2"]; a == nil || !a.OpMode.Own || a.OpMode.Value != "Cloud (SaaS)" || a.Protection != nil {
		t.Errorf("A2 own value, without data: %+v", a)
	}
	if d["I2"] != nil || d["I3"] != nil {
		t.Errorf("cycle without location: %+v %+v", d["I2"], d["I3"])
	}
	if a := d["I4"]; a == nil || a.OpMode.Value != "–" {
		t.Errorf("location without data: %+v", a)
	}
	if a := d["H1"]; a == nil || a.Location != "X1" || a.OpMode != nil || a.Protection != nil {
		t.Errorf("hardware: location only: %+v", a)
	}
}
