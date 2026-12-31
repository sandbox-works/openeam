package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// change runs f on r as a manual change (internal actor without account).
func change(t *testing.T, r store.Repository, f func(tx store.Tx, a accounts.Actor) error) {
	t.Helper()
	testkit.Update(t, r, func(tx store.Tx) error { return f(tx, testkit.Act(time.Now())) })
}

// TestPlanningGaps: gap kinds 10 to 13 on Nordwind at 07.11.2026 with their
// borderline cases; kind 4 leaves initiatives out.
func TestPlanningGaps(t *testing.T) {
	const today = "2026-11-07"
	r := testkit.FullImport(t)
	change(t, r, func(tx store.Tx, a accounts.Actor) error {
		// (10) V-002 in progress ended yesterday: overdue
		if _, err := maintenance.SetDates(tx, "V-002", "2026-09-01", "2026-11-06", nil, a); err != nil {
			return err
		}
		// V-003 ends today: not yet overdue (only an end before today)
		if _, err := maintenance.SetDates(tx, "V-003", "2026-09-01", today, nil, a); err != nil {
			return err
		}
		// V-004 on hold with an end in the past: not overdue
		if _, err := maintenance.SetDates(tx, "V-004", "2026-01-01", "2026-06-30", nil, a); err != nil {
			return err
		}
		// (11), (12) and not (4): new initiatives without any relation,
		// one planned without end, one on hold
		if err := maintenance.CreateElementWith(tx, model.TypeInitiative, "V-010", "Ohne alles", map[string]string{model.AttrStatus: model.StatusPlanned}, a); err != nil {
			return err
		}
		if err := maintenance.CreateElementWith(tx, model.TypeInitiative, "V-011", "Zurückgestellt ohne alles", map[string]string{model.AttrStatus: model.StatusOnHold}, a); err != nil {
			return err
		}
		if err := maintenance.CreateElementWith(tx, model.TypeInitiative, "V-012", "Gleicher Tag", map[string]string{model.AttrStatus: model.StatusPlanned,
			model.AttrStartDate: "2027-01-01", model.AttrEndDate: "2027-12-31"}, a); err != nil {
			return err
		}
		for _, d := range [][2]string{
			{"V-001", "V-012"}, // same day 31.12.2027: no contradiction
			{"V-010", "V-001"}, // dependent without end: no contradiction
			{"V-003", "V-001"}, // ends 07.11.2026, before 31.12.2027: contradiction
			{"V-003", "V-004"}, // prerequisite on hold: own text
			{"V-003", "V-005"}, // prerequisite completed: no contradiction
			{"V-004", "V-001"}, // dependent on hold: not assessed
			{"V-005", "V-001"}, // dependent completed: not assessed
			{"V-002", "A-001"}, // initiative on application: no planning meaning
		} {
			if _, err := maintenance.AddRelation(tx, model.RelDependsOn, d[0], d[1], nil, a); err != nil {
				return err
			}
		}
		return nil
	})
	rep := gapReport(t, r, today, 12)
	expectGaps(t, rep, map[string][]string{
		model.GapNoRelation:              {"A-007:low"}, // only the application from the sample data, no initiative
		model.GapInitiativeOverdue:       {"V-002:low"},
		model.GapInitiativeWithoutGoal:   {"V-012:low", "V-010:low", "V-003:low"},
		model.GapInitiativeWithoutEffect: {"V-012:low", "V-010:low"},
		model.GapDependencyConflict:      {"V-003:medium", "V-003:medium"},
	})
	k := gapKind(t, rep, model.GapDependencyConflict)
	var texts []string
	for _, g := range k.Items {
		texts = append(texts, g.Text)
	}
	slices.Sort(texts)
	want := []string{
		"Endet 07.11.2026, vor seiner Voraussetzung „Einführung neues ERP“ (V-001, Ende 31.12.2027)",
		"Hängt ab von „Webshop-Relaunch“ (V-004), das zurückgestellt ist und nie wirkt",
	}
	if !slices.Equal(texts, want) {
		t.Errorf("texts kind 13:\n want %q\n got  %q", want, texts)
	}
	if g := gapKind(t, rep, model.GapInitiativeOverdue).Items[0]; g.Text != "Ende 06.11.2026 vorbei, Status noch „in Umsetzung“; das Zielbild zählt es als erfolgt" {
		t.Errorf("text kind 10: %q", g.Text)
	}
	if rep.Kinds[12].No != 13 || rep.Kinds[9].No != 10 {
		t.Errorf("numbers: %d %d", rep.Kinds[9].No, rep.Kinds[12].No)
	}

	// marks: the texts at the initiative for the roadmap, nothing computed in the UI
	var marks map[string]*analysis.Marks
	testkit.View(t, r, func(tx store.Tx) (err error) { marks, err = analysis.MapMarks(tx, "de", today, 12); return err })
	if m := marks["V-003"]; m == nil || len(m.Plan) != 3 || !slices.ContainsFunc(m.Plan, func(s string) bool { return strings.HasPrefix(s, "Endet 07.11.2026") }) {
		t.Errorf("marks V-003: %+v", m)
	}
	if m := marks["V-011"]; m != nil && len(m.Plan) != 0 {
		t.Errorf("marks of an initiative on hold: %+v", m)
	}
	// English
	var en analysis.GapReport
	testkit.View(t, r, func(tx store.Tx) (err error) { en, err = analysis.Gaps(tx, "en", today, 12); return err })
	if g := gapKind(t, en, model.GapInitiativeWithoutEffect); len(g.Items) != 2 || g.Items[0].Text != "Affects no element; no effect in the target state" {
		t.Errorf("English: %+v", g.Items)
	}
}

// TestPlanningGapsInPreview: a new contradiction appears by itself under 'Gaps
// today' in the preview of consequences. V-003 (end 30.06.2027) depends on
// V-002 (end 31.03.2027); moving the end of V-002 to 30.09.2027 makes V-003
// end before its prerequisite.
func TestPlanningGapsInPreview(t *testing.T) {
	fixToday(t)
	r := testkit.FullImport(t)
	change(t, r, func(tx store.Tx, a accounts.Actor) error {
		_, err := maintenance.AddRelation(tx, model.RelDependsOn, "V-003", "V-002", nil, a)
		return err
	})
	if g := gapKind(t, gapReport(t, r, compareToday, 12), model.GapDependencyConflict); len(g.Items) != 0 {
		t.Fatalf("contradiction before: %+v", g.Items)
	}
	h := loggedIn(t, &Server{repo: r}, model.RoleArchitect)
	code, a, raw := postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-002", "start": "2026-09-01", "end": "2027-09-30"})
	if code != 200 {
		t.Fatalf("preview: %d %s", code, raw)
	}
	if !slices.Contains(gapIDs(a.Today.New), model.GapDependencyConflict+":V-003") {
		t.Errorf("gaps today new: %v", gapIDs(a.Today.New))
	}
	// and back: moving it before 30.06.2027 closes it again
	change(t, r, func(tx store.Tx, ac accounts.Actor) error {
		_, err := maintenance.SetDates(tx, "V-002", "2026-09-01", "2027-09-30", nil, ac)
		return err
	})
	code, a, raw = postPreview(t, h, "/api/manual/dates", map[string]any{"key": "V-002", "start": "2026-09-01", "end": "2027-03-31"})
	if code != 200 || !slices.Contains(gapIDs(a.Today.Closed), model.GapDependencyConflict+":V-003") {
		t.Errorf("gaps today closed: %d %v %s", code, gapIDs(a.Today.Closed), raw)
	}
	// the target state of the preview has no planning kinds
	if a.Target != nil {
		for _, l := range [][]analysis.GapChange{a.Target.Gaps.New, a.Target.Gaps.Closed} {
			for _, g := range l {
				if analysis.PlanGapKinds[g.Kind] {
					t.Errorf("planning kind in the target state of the preview: %+v", g)
				}
			}
		}
	}
}
