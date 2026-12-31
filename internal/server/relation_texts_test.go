package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestRelationExplanations checks the texts of the relationship dialog: every
// relation type has an explanation for both directions (one for 'exchanges
// data with', whose reverse reads the same), 'depends on' has its dialog name,
// every impact has its sentence, in every complete language, with the
// placeholders.
func TestRelationExplanations(t *testing.T) {
	for lng, m := range lang.Texts() {
		if m["_meta.complete"] != "true" {
			continue
		}
		need := func(key string, placeholders ...string) {
			s, ok := m[key]
			if !ok || strings.TrimSpace(s) == "" {
				t.Errorf("%s: %s missing", lng, key)
				return
			}
			for _, p := range placeholders {
				if !strings.Contains(s, "{"+p+"}") {
					t.Errorf("%s: %s without {%s}: %q", lng, key, p, s)
				}
			}
		}
		for _, rt := range model.RelTypes {
			need("rel."+rt.Name+".explain", "a", "b")
			inv := "rel." + rt.Name + ".inverse.explain"
			if rt.Name == model.RelExchangesDataWith {
				if _, ok := m[inv]; ok {
					t.Errorf("%s: %s should not exist, both directions read the same", lng, inv)
				}
				continue
			}
			need(inv, "a", "b")
		}
		need("rel." + model.RelDependsOn + ".dialog")
		need("rel.impact."+model.ImpactToSource, "from", "to")
		need("rel.impact."+model.ImpactToTarget, "from", "to")
		need("rel.impact." + model.ImpactBoth)
		need("rel.impact."+model.ImpactPicture, "to")
		need("rel.impact.none")
		need("rel.impact.planning")
	}
}

// TestStateRelTypesImpact checks that /api/state delivers every relation type
// with its impact and planning type from the analysis, so the UI does not need
// a rule of its own.
func TestStateRelTypesImpact(t *testing.T) {
	r := testkit.NewRepo(t)
	sv := &Server{repo: r}
	h := loggedIn(t, sv, model.RoleReader)
	rec := call(h, "GET", "/api/state", "", nil)
	var st StateView
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
		t.Fatalf("/api/state: %d %v", rec.Code, err)
	}
	if len(st.RelTypes) != len(model.RelTypes) {
		t.Fatalf("%d relation types in /api/state, model has %d", len(st.RelTypes), len(model.RelTypes))
	}
	for i, rt := range model.RelTypes {
		got := st.RelTypes[i]
		if got.Name != rt.Name || !slices.Equal(got.Sig, rt.Sig) || !slices.Equal(got.Except, rt.Except) {
			t.Errorf("%s: model entry changed in /api/state: %+v", rt.Name, got)
		}
		if got.Impact != analysis.DialogImpact(rt.Name) || got.PlanningWith != analysis.PlanningOnlyWith(rt.Name) {
			t.Errorf("%s: impact %q planningWith %q", rt.Name, got.Impact, got.PlanningWith)
		}
	}
	// raw JSON: impact always present, also when empty
	var raw struct {
		RelTypes []map[string]any `json:"relTypes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, m := range raw.RelTypes {
		if _, ok := m["impact"]; !ok {
			t.Errorf("relation type without field impact: %v", m)
		}
	}
}
