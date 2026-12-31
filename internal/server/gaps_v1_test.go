package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestV1PlanningGaps (OpenAPI 2.5.0): /api/v1/gaps delivers gap kinds 10 to 13
// with their keys, the kind filter accepts them, the English texts are right,
// and the description lists every kind.
func TestV1PlanningGaps(t *testing.T) {
	f := v1Read(t)
	change(t, f.r, func(tx store.Tx, a accounts.Actor) error {
		if _, err := maintenance.SetDates(tx, "V-001", "2026-01-01", "2027-12-31", nil, a); err != nil {
			return err
		}
		if _, err := maintenance.SetDates(tx, "V-003", "2026-09-01", "2027-06-30", nil, a); err != nil {
			return err
		}
		_, err := maintenance.AddRelation(tx, model.RelDependsOn, "V-003", "V-001", nil, a)
		return err
	})
	english := func(r *http.Request) {
		bearer(f.read)(r)
		r.Header.Set("Accept-Language", "en")
	}
	get := func(path string, prep func(*http.Request)) analysis.GapReport {
		t.Helper()
		rec := call(f.h, "GET", path, "", prep)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		var rep analysis.GapReport
		if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		return rep
	}

	// all kinds are listed, the new ones with their keys
	rep := get("/api/v1/gaps", bearer(f.read))
	var ids []string
	for _, k := range rep.Kinds {
		ids = append(ids, k.ID)
	}
	if !slices.Equal(ids, gapKindIDs) || len(ids) != 20 {
		t.Fatalf("kinds %v, expected %v", ids, gapKindIDs)
	}

	// filter by the new kinds, English texts
	rep = get("/api/v1/gaps?kind="+model.GapInitiativeWithoutGoal+","+model.GapDependencyConflict, english)
	if len(rep.Kinds) != 2 || rep.Kinds[0].ID != model.GapInitiativeWithoutGoal || rep.Kinds[1].ID != model.GapDependencyConflict {
		t.Fatalf("filter: %+v", rep.Kinds)
	}
	goal, dep := rep.Kinds[0], rep.Kinds[1]
	if goal.No != 11 || goal.Title != "Initiative without a goal" || len(goal.Items) != 1 || goal.Items[0].Key != "V-003" ||
		goal.Items[0].Severity != model.SevLow || goal.Items[0].Text != "Serves no goal" {
		t.Errorf("kind 11: %+v", goal)
	}
	if dep.No != 13 || dep.Title != "Contradictory dependency between initiatives" || len(dep.Items) != 1 || dep.Items[0].Key != "V-003" ||
		dep.Items[0].Severity != model.SevMedium {
		t.Fatalf("kind 13: %+v", dep)
	}
	if txt := dep.Items[0].Text; !strings.HasPrefix(txt, "Ends ") || !strings.Contains(txt, ", before its prerequisite ‘") ||
		!strings.Contains(txt, "(V-001, end ") {
		t.Errorf("kind 13 text: %q", txt)
	}
	if rep.Total != 2 || rep.BySeverity[model.SevMedium] != 1 || rep.BySeverity[model.SevLow] != 1 {
		t.Errorf("totals: %d %v", rep.Total, rep.BySeverity)
	}
	// severity and kind together
	rep = get("/api/v1/gaps?severity=medium&kind="+model.GapInitiativeOverdue+","+model.GapInitiativeWithoutEffect+","+model.GapDependencyConflict, bearer(f.read))
	if len(rep.Kinds) != 3 || rep.Total != 1 || len(rep.Kinds[2].Items) != 1 {
		t.Errorf("severity and kind: %d %+v", rep.Total, rep.Kinds)
	}
	wantProblem(t, f.h, f.read, "/api/v1/gaps?kind=initiative_late", 400, "invalid_value", "kind")

	// the description names every kind with its severity and the advice on unknown values
	var spec map[string]any
	getJSON(t, f.h, f.read, "/api/v1/openapi.json", &spec)
	if v := spec["info"].(map[string]any)["version"]; v != "2.16.0" { // 2.5.0, 2.6.0 driver, 2.7.0 stakeholder, 2.8.0 kind 15, 2.9.0 tenants, 2.10.0 tenant_replaced, 2.11.0 tenant_archived, 2.12.0 the multi-tenant errors at every endpoint, 2.13.0 portfolio fields, 2.14.0 portfolio, 2.15.0 effect, 2.16.0 kinds 16 to 20
		t.Errorf("version %v", v)
	}
	op := spec["paths"].(map[string]any)["/api/v1/gaps"].(map[string]any)["get"].(map[string]any)
	desc, _ := op["description"].(string)
	for _, id := range gapKindIDs {
		if !strings.Contains(desc, id+" (") {
			t.Errorf("description lacks %s: %q", id, desc)
		}
	}
	if !strings.Contains(desc, "clients must tolerate unknown values of kind") {
		t.Errorf("description lacks the advice: %q", desc)
	}
}
