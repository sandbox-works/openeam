package analysis

import (
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
)

// TestRelImpactMatchesGraph checks that RelImpact, which /api/state passes to
// the relationship dialog, gives the same impact as the table the dependency
// graph uses, for every relation type of the model.
func TestRelImpactMatchesGraph(t *testing.T) {
	want := map[int]string{impactNone: model.ImpactNone, impactToTarget: model.ImpactToTarget, impactToSource: model.ImpactToSource, impactBoth: model.ImpactBoth}
	for _, rt := range model.RelTypes {
		if got := RelImpact(rt.Name); got != want[relImpact[rt.Name]] {
			t.Errorf("%s: RelImpact %q, graph table %q", rt.Name, got, want[relImpact[rt.Name]])
		}
	}
	for name := range relImpact {
		if known, _ := model.RelTypeOK(name, "", ""); !known {
			t.Errorf("graph table names unknown relation type %q", name)
		}
	}
}

// TestPlanningOnlyWith checks the type that makes a relation a planning hint:
// only 'depends on' with an initiative at either end, and planningOnly follows
// it.
func TestPlanningOnlyWith(t *testing.T) {
	for _, rt := range model.RelTypes {
		want := ""
		if rt.Name == model.RelDependsOn {
			want = model.TypeInitiative
		}
		if got := PlanningOnlyWith(rt.Name); got != want {
			t.Errorf("%s: PlanningOnlyWith %q, want %q", rt.Name, got, want)
		}
	}
	byKey := map[string]*model.Element{
		"V-1": {Key: "V-1", Type: model.TypeInitiative},
		"V-2": {Key: "V-2", Type: model.TypeInitiative},
		"A-1": {Key: "A-1", Type: model.TypeApplication},
		"A-2": {Key: "A-2", Type: model.TypeApplication},
	}
	cases := []struct {
		typ, from, to string
		want          bool
	}{
		{model.RelDependsOn, "V-1", "V-2", true},
		{model.RelDependsOn, "V-1", "A-1", true},
		{model.RelDependsOn, "A-1", "V-1", true},
		{model.RelDependsOn, "A-1", "A-2", false},
		{model.RelAffects, "V-1", "A-1", false},
	}
	for _, c := range cases {
		if got := planningOnly(&model.Relation{Type: c.typ, From: c.from, To: c.to}, byKey); got != c.want {
			t.Errorf("planningOnly(%s %s→%s) = %v, want %v", c.typ, c.from, c.to, got, c.want)
		}
	}
}

// TestDialogImpact: the dialog gets the impact of the graph, and 'picture'
// only for a type without impact there that changes the target state; that is
// 'affects' alone, the type projectEffects reads.
func TestDialogImpact(t *testing.T) {
	for _, rt := range model.RelTypes {
		want := RelImpact(rt.Name)
		if want == model.ImpactNone && ActsInPicture(rt.Name) {
			want = model.ImpactPicture
		}
		if got := DialogImpact(rt.Name); got != want {
			t.Errorf("%s: DialogImpact %q, want %q", rt.Name, got, want)
		}
		if ActsInPicture(rt.Name) != (rt.Name == model.RelAffects) {
			t.Errorf("%s: ActsInPicture %v", rt.Name, ActsInPicture(rt.Name))
		}
	}
	if DialogImpact(model.RelAffects) != model.ImpactPicture || DialogImpact(model.RelServes) != model.ImpactNone {
		t.Errorf("affects %q, serves %q", DialogImpact(model.RelAffects), DialogImpact(model.RelServes))
	}
}
