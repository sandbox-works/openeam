package server

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// TestGapInitiativeButton: the gap analysis offers 'Create initiative for this
// gap' at every gap except those at an initiative. The server names the
// element types in /api/state (gapInitiativeTypes); the UI only looks them up.
// Checked on Nordwind with gaps of every kind, also kinds 5 (conflict) and 9
// (ring) at initiatives and kinds 10 to 13.
func TestGapInitiativeButton(t *testing.T) {
	// the list from the server: every type an initiative may affect, except initiatives
	types := maintenance.GapInitiativeTypes()
	for _, td := range model.Types {
		_, ok := model.RelTypeOK(model.RelAffects, model.TypeInitiative, td.ID)
		if want := ok && td.ID != model.TypeInitiative; slices.Contains(types, td.ID) != want {
			t.Errorf("type %s: offered %v, want %v", td.ID, !want, want)
		}
	}
	if slices.Contains(types, model.TypeInitiative) || !slices.Contains(types, model.TypeApplication) {
		t.Fatalf("gapInitiativeTypes = %v", types)
	}

	// Nordwind with gaps at initiatives of every kind that can occur there
	r := testkit.FullImport(t)
	testkit.Update(t, r, func(tx store.Tx) error {
		a := testkit.Act(time.Now())
		// (10) overdue
		if _, err := maintenance.SetDates(tx, "V-002", "2026-09-01", "2026-11-06", nil, a); err != nil {
			return err
		}
		// (11), (12): an initiative without any relation
		if err := maintenance.CreateElementWith(tx, model.TypeInitiative, "V-010", "Ohne alles", map[string]string{model.AttrStatus: model.StatusPlanned}, a); err != nil {
			return err
		}
		// (13) contradiction of dates
		if _, err := maintenance.AddRelation(tx, model.RelDependsOn, "V-002", "V-001", nil, a); err != nil {
			return err
		}
		// (5) conflict at an initiative and at an application
		if err := maintenance.SetAttr(tx, "V-001", model.AttrResponsible, "Jemand anders", a); err != nil {
			return err
		}
		if err := maintenance.SetAttr(tx, "A-001", model.AttrVersion, "8.3", a); err != nil {
			return err
		}
		// (9) ring of initiatives, as in old data
		for _, x := range [][2]string{{"V-003", "V-004"}, {"V-004", "V-003"}} {
			rel := &model.Relation{ID: model.RelPartOf + "|" + x[0] + "|" + x[1], Type: model.RelPartOf, From: x[0], To: x[1], Attrs: map[string][]model.Value{}}
			rel.AllowRing = true
			if err := tx.PutRelation(rel); err != nil {
				return err
			}
		}
		return nil
	})

	// /api/state delivers the same list to every role
	sv := NewServer(r, nil)
	for _, role := range []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect} {
		h := loggedIn(t, sv, role)
		rec := call(h, "GET", "/api/state", "", nil)
		if rec.Code != 200 {
			t.Fatalf("%s: /api/state %d", role, rec.Code)
		}
		var st struct {
			GapInitiativeTypes        []string `json:"gapInitiativeTypes"`
			GapKindsWithoutInitiative []string `json:"gapKindsWithoutInitiative"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(st.GapKindsWithoutInitiative, []string{model.GapDriverWithoutGoal, model.GapGoalWithoutStakeholder,
			model.GapDecisionAgainstGrid, model.GapAssessmentAgainstFacts, model.GapApplicationUnassessed}) {
			t.Errorf("%s: gapKindsWithoutInitiative = %v", role, st.GapKindsWithoutInitiative)
		}
		if !slices.Equal(st.GapInitiativeTypes, types) {
			t.Errorf("%s: gapInitiativeTypes = %v, want %v", role, st.GapInitiativeTypes, types)
		}
	}

	// per gap: offered exactly when not at an initiative
	rep := gapReport(t, r, "2026-11-07", 12)
	offered, hidden := map[string]int{}, map[string]int{}
	for _, k := range rep.Kinds {
		for _, g := range k.Items {
			if slices.Contains(types, g.Type) {
				offered[k.ID]++
			} else {
				hidden[k.ID]++
			}
			if slices.Contains(types, g.Type) == (g.Type == model.TypeInitiative) {
				t.Errorf("kind %s at %s (%s): offered %v", k.ID, g.Key, g.Type, slices.Contains(types, g.Type))
			}
		}
	}
	for _, id := range []string{model.GapInitiativeOverdue, model.GapInitiativeWithoutGoal, model.GapInitiativeWithoutEffect, model.GapDependencyConflict} {
		if offered[id] > 0 || hidden[id] == 0 {
			t.Errorf("kind %s: offered %d, hidden %d; want only hidden", id, offered[id], hidden[id])
		}
	}
	for _, id := range []string{model.GapConflict, model.GapRing} {
		if hidden[id] == 0 {
			t.Errorf("kind %s: no gap at an initiative to hide", id)
		}
	}
	for _, id := range []string{model.GapSupport, model.GapCapability, model.GapNoRelation, model.GapConflict} {
		if offered[id] == 0 {
			t.Errorf("kind %s: button no longer offered", id)
		}
	}
	checkGapButtonUI(t)
}

// checkGapButtonUI: the button in renderGaps depends only on the right and
// the list from the server, no rule of its own (kinds, relTypeOK).
func checkGapButtonUI(t *testing.T) {
	t.Helper()
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	gaps := funcBody(t, src, "async function renderGaps(")
	if !strings.Contains(gaps, "can(R.create) && S.gapInitiativeTypes.includes(g.type) && !S.gapKindsWithoutInitiative.includes(k.id) ? h('div', null, h('button', { type: 'button', class: 'small g-new'") {
		t.Error("renderGaps: the button must follow S.gapInitiativeTypes")
	}
	for _, bad := range []string{"PLAN_GAPS", "NO_INITIATIVE_GAPS", "K.gap.driver_without_goal ?", "K.type.initiative, g.type", "g.type !== K.type.initiative", "g.type === K.type.initiative"} {
		if strings.Contains(src, bad) {
			t.Errorf("app.js: own rule for the gap button: %q", bad)
		}
	}
}
