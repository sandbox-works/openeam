package server

import (
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// compareToday is the fixed 'today' of the plan comparison tests.
const compareToday = "2026-11-07"

// comparison runs the plan comparison on r (German texts, lead time 12).
func comparison(t *testing.T, r store.Repository, from, to string) *analysis.Comparison {
	t.Helper()
	var c *analysis.Comparison
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		c, err = analysis.Compare(tx, prio, "de", from, to, compareToday, 12)
		return err
	})
	return c
}

// changeKeys returns 'key:initiatives' per element, e.g. "A-004:V-005,V-001".
func changeKeys(l []analysis.ElemChange) []string {
	out := []string{}
	for _, e := range l {
		var p []string
		for _, ef := range e.Effects {
			p = append(p, ef.Project)
		}
		out = append(out, e.Key+":"+strings.Join(p, ","))
	}
	return out
}

// gapChangeKeys returns 'kind key severity' (with 'before>' for a changed severity), sorted.
func gapChangeKeys(l []analysis.GapChange) []string {
	out := []string{}
	for _, g := range l {
		s := g.Kind + " " + g.Gap.Key + " "
		if g.Before != "" {
			s += g.Before + ">"
		}
		out = append(out, s+g.Gap.Severity)
	}
	sort.Strings(out)
	return out
}

func expectList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got  %q\n want %q", what, got, want)
	}
}

// Nordwind with business units: today against 30.06.2028 (V-001 to V-003
// take effect, V-004 is on hold, V-005 is already done today).
func TestCompareNordwind(t *testing.T) {
	r := testkit.FullImport(t)
	testkit.FBImport(t, r)
	c := comparison(t, r, compareToday, "2028-06-30")
	if c.InFrom != 47 || c.InTo != 43 {
		t.Errorf("elements in the pictures: %d and %d, expected 47 and 43", c.InFrom, c.InTo)
	}
	expectList(t, "removed", changeKeys(c.Gone), []string{"A-001:V-001", "A-009:V-002", "H-001:V-003", "H-002:V-003"})
	expectList(t, "new", changeKeys(c.New), []string{})
	// 'changes' of V-001 (end 31.12.2027), V-002 and V-003; A-003 only once:
	// V-004 'changes' it too, but is on hold
	expectList(t, "changed", changeKeys(c.Changed), []string{"A-003:V-001", "A-005:V-001", "A-006:V-002", "I-002:V-001", "I-003:V-003"})
	if g := c.Gone[0]; g.Name != "ProFab ERP" || g.Type != model.TypeApplication || g.Effects[0].Effect != model.EffectReplaces ||
		g.Reason != "entfällt durch „Einführung neues ERP“ (V-001, löst ab), Ende 31.12.2027" {
		t.Errorf("A-001: %+v", g)
	}
	if c.Changed[0].Reason != "V-001" {
		t.Errorf("reason of A-003: %q", c.Changed[0].Reason)
	}
	// gaps: ProFab ERP is gone with its support gap; without it capabilities
	// F-002 and F-004 lose their application; APP01's support has expired
	// by then and it carries business-critical applications
	expectList(t, "gaps closed", gapChangeKeys(c.Gaps.Closed), []string{"support A-001 medium"})
	expectList(t, "gaps new", gapChangeKeys(c.Gaps.New), []string{
		"capability_unsupported F-002 medium", "capability_unsupported F-004 medium",
		"support A-003 medium", "support A-005 medium", "support I-001 medium"})
	expectList(t, "gaps severity", gapChangeKeys(c.Gaps.Changed), []string{"support I-002 medium>high"})
	for _, g := range c.Gaps.New {
		want := ""
		if g.Kind == model.GapCapability {
			want = "Beziehung „unterstützt“ entfällt mit V-001 (ProFab ERP)"
		}
		if g.Cause != want {
			t.Errorf("cause of %s %s: %q", g.Kind, g.Gap.Key, g.Cause)
		}
	}
	if c.Gaps.TotalFrom != 5 || c.Gaps.TotalTo != 9 {
		t.Errorf("gaps total %d and %d, expected 5 and 9", c.Gaps.TotalFrom, c.Gaps.TotalTo)
	}
	// the lead time counts from each date
	for _, g := range c.Gaps.New {
		if g.Gap.Key == "I-001" && !strings.HasPrefix(g.Gap.Text, "Herstellersupport endet am 30.06.2028 (innerhalb von 12 Monaten)") {
			t.Errorf("I-001: %q", g.Gap.Text)
		}
	}

	// half way: only V-002 and V-003 have taken effect by 01.07.2027
	c = comparison(t, r, compareToday, "2027-07-01")
	expectList(t, "removed 2027", changeKeys(c.Gone), []string{"A-009:V-002", "H-001:V-003", "H-002:V-003"})
	expectList(t, "changed 2027", changeKeys(c.Changed), []string{"A-006:V-002", "I-003:V-003"})
	expectList(t, "gaps severity 2027", gapChangeKeys(c.Gaps.Changed), []string{"support A-001 medium>high", "support I-002 medium>high"})

	// from a later date: only what changes after it ('changes' of V-001 only)
	c = comparison(t, r, "2027-07-01", "2028-06-30")
	expectList(t, "removed later", changeKeys(c.Gone), []string{"A-001:V-001"})
	expectList(t, "changed later", changeKeys(c.Changed), []string{"A-003:V-001", "A-005:V-001", "I-002:V-001"})
}

// Later successors: today against 30.06.2032 with new applications through own
// 'Valid from' and an element changed by two initiatives.
func TestCompareLater(t *testing.T) {
	r := laterLandscape(t)
	c := comparison(t, r, compareToday, "2032-06-30")
	expectList(t, "removed", changeKeys(c.Gone), []string{"A-001:V-001", "A-002:V-006", "A-003:V-006", "A-007:V-007", "A-009:V-002", "H-001:V-003", "H-002:V-003", "S-002:"})
	expectList(t, "new", changeKeys(c.New), []string{"A-020:", "A-022:"})
	if n := c.New[0]; n.Reason != "ab 31.12.2031" || len(n.Effects) != 0 {
		t.Errorf("A-020 (own 'Valid from'): %+v", n)
	}
	expectList(t, "changed", changeKeys(c.Changed), []string{"A-004:V-006", "A-005:V-001", "A-006:V-002,V-007,V-006", "I-002:V-001", "I-003:V-003"})
	if c.Changed[2].Reason != "V-002, V-007, V-006" {
		t.Errorf("reason of A-006: %q", c.Changed[2].Reason)
	}
	expectList(t, "gaps closed", gapChangeKeys(c.Gaps.Closed), []string{"application_without_capability A-007 low", "support A-001 medium"})
	expectList(t, "gaps severity", gapChangeKeys(c.Gaps.Changed), []string{"support I-002 medium>high", "support I-006 high>medium"})
	// what only removed applications used is left without relations
	var noRel []string
	for _, g := range c.Gaps.New {
		if g.Kind == model.GapNoRelation {
			noRel = append(noRel, g.Gap.Key)
		}
	}
	sort.Strings(noRel)
	expectList(t, "new without relation", noRel, []string{"D-001", "F-004", "I-006"})
	// the cause of such a gap: the relation removed with the initiative
	causes := map[string]string{}
	for _, g := range c.Gaps.New {
		causes[g.Gap.Key] = g.Cause
	}
	if causes["D-001"] != "Beziehung „verarbeitet“ entfällt mit V-001 (ProFab ERP), Beziehung „verarbeitet“ entfällt mit V-006 (SalesPilot CRM) und Beziehung „verarbeitet“ entfällt mit V-006 (ShopWerk Webshop)" ||
		causes["F-002"] != "Beziehung „unterstützt“ entfällt mit V-001 (ProFab ERP)" || causes["A-004"] != "" {
		t.Errorf("causes: %q", causes)
	}
	if c.InFrom != 44 || c.InTo != 38 || len(c.Gaps.New) != 14 || c.Gaps.TotalTo != 17 {
		t.Errorf("counts: in %d and %d, new gaps %d, gaps at To %d", c.InFrom, c.InTo, len(c.Gaps.New), c.Gaps.TotalTo)
	}
}

// Edge cases: the same date, a date before today (both directions), lists
// always present.
func TestCompareEdgeCases(t *testing.T) {
	nordwind := testkit.FullImport(t)
	later := laterLandscape(t)
	for _, d := range []struct {
		name string
		r    store.Repository
	}{{"Nordwind", nordwind}, {"Nordwind later", later}} {
		t.Run(d.name, func(t *testing.T) {
			for _, day := range []string{compareToday, "2028-06-30"} {
				c := comparison(t, d.r, day, day)
				if len(c.Gone)+len(c.New)+len(c.Changed)+len(c.Gaps.Closed)+len(c.Gaps.New)+len(c.Gaps.Changed) != 0 ||
					c.InFrom != c.InTo || c.Gaps.TotalFrom != c.Gaps.TotalTo {
					t.Errorf("same date %s: %+v", day, c)
				}
				if c.Gone == nil || c.New == nil || c.Changed == nil || c.Gaps.Closed == nil || c.Gaps.New == nil || c.Gaps.Changed == nil {
					t.Errorf("same date %s: lists must be present", day)
				}
			}
			// both directions mirror each other
			for _, pair := range [][2]string{{"2026-10-01", compareToday}, {compareToday, "2029-12-31"}, {"2027-03-31", "2031-12-31"}} {
				fwd, back := comparison(t, d.r, pair[0], pair[1]), comparison(t, d.r, pair[1], pair[0])
				keys := func(l []analysis.ElemChange) []string {
					out := []string{}
					for _, e := range l {
						out = append(out, e.Key)
					}
					return out
				}
				expectList(t, pair[0]+" removed = new backwards", keys(fwd.Gone), keys(back.New))
				expectList(t, pair[0]+" new = removed backwards", keys(fwd.New), keys(back.Gone))
				expectList(t, pair[0]+" changed both ways", changeKeys(fwd.Changed), changeKeys(back.Changed))
				expectList(t, pair[0]+" gaps closed = new backwards", gapChangeKeys(fwd.Gaps.Closed), gapChangeKeys(back.Gaps.New))
			}
		})
	}
	// a date before today: the cloud backup (V-005, completed, end 31.10.2026)
	// is not there yet on 01.10.2026; the location only linked to it is then
	// without relation (its initiative too, but initiatives do not count for
	// kind 4)
	c := comparison(t, nordwind, compareToday, "2026-10-01")
	expectList(t, "removed before today", changeKeys(c.Gone), []string{"I-005:V-005"})
	if !strings.HasPrefix(c.Gone[0].Reason, "erscheint erst mit Ende von „Cloud-Backup einführen“ (V-005, neu)") {
		t.Errorf("reason: %q", c.Gone[0].Reason)
	}
	expectList(t, "gaps before today", gapChangeKeys(c.Gaps.New), []string{"no_relation L-003 low"})
	c = comparison(t, nordwind, "2026-10-01", compareToday)
	expectList(t, "new up to today", changeKeys(c.New), []string{"I-005:V-005"})
	if c.New[0].Reason != "V-005" {
		t.Errorf("reason: %q", c.New[0].Reason)
	}
	// invalid date
	testkit.View(t, nordwind, func(tx store.Tx) error {
		prio, _ := tx.Sources()
		if _, err := analysis.Compare(tx, prio, "de", compareToday, "2027-13-01", compareToday, 12); err == nil {
			t.Error("invalid date accepted")
		}
		return nil
	})
}

// Initiatives that do not take effect: on hold, without an end; the
// lifecycle 'Planned' to 'Active' in the target state is no change.
func TestCompareNoEffect(t *testing.T) {
	r := testkit.FullImport(t)
	act := testkit.Act(time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC))
	testkit.Update(t, r, func(tx store.Tx) error {
		if err := maintenance.SetAttr(tx, "V-003", model.AttrStatus, model.StatusOnHold, act); err != nil {
			return err
		}
		if err := maintenance.SetAttr(tx, "V-002", model.AttrEndDate, "", act); err != nil {
			return err
		}
		// in the target state on both dates, 'Planned' shown as 'Active'
		return maintenance.CreateElementWith(tx, model.TypeApplication, "A-090", "Planned without date",
			map[string]string{model.AttrState: model.StateTarget, model.AttrLifecycleStatus: model.LifecyclePlanned}, act)
	})
	c := comparison(t, r, compareToday, "2028-06-30")
	expectList(t, "removed", changeKeys(c.Gone), []string{"A-001:V-001"})
	expectList(t, "new", changeKeys(c.New), []string{})
	expectList(t, "changed", changeKeys(c.Changed), []string{"A-003:V-001", "A-005:V-001", "I-002:V-001"})
	if pe := c.PicTo.Elements["A-090"]; !pe.In || pe.Lifecycle != model.LifecycleActive {
		t.Errorf("A-090 in the target state: %+v", pe)
	}
	for _, g := range append(append(c.Gaps.Closed, c.Gaps.New...), c.Gaps.Changed...) {
		if g.Gap.Key == "A-090" || g.Gap.Key == "V-002" || g.Gap.Key == "V-003" {
			t.Errorf("gap that is the same on both dates: %+v", g)
		}
	}
}

// The gap analysis in the target state counts only the elements and
// relations in the picture; in the current state it is the old analysis.
func TestGapsInTargetState(t *testing.T) {
	r := testkit.FullImport(t)
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		cur, err := analysis.BuildPicture(tx, prio, "de", model.ModeCurrent, compareToday, compareToday)
		if err != nil {
			return err
		}
		viaPic, err := analysis.GapsIn(tx, prio, "de", cur, 12)
		if err != nil {
			return err
		}
		direct, err := analysis.Gaps(tx, "de", compareToday, 12)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(viaPic, direct) {
			t.Error("GapsIn on the current state differs from Gaps")
		}
		later, err := analysis.BuildPicture(tx, prio, "de", model.ModeTarget, "2028-06-30", compareToday)
		if err != nil {
			return err
		}
		rep, err := analysis.GapsIn(tx, prio, "de", later, 12)
		if err != nil {
			return err
		}
		if rep.Date != "2028-06-30" || len(rep.Kinds) != 20 {
			t.Errorf("report at %s with %d kinds", rep.Date, len(rep.Kinds))
		}
		// kinds 10 to 20 only in the current state: on 30.06.2028 V-001 to
		// V-003 would be overdue, but not in a target state
		for _, k := range rep.Kinds[9:] {
			if len(k.Items) != 0 {
				t.Errorf("planning kind %s in the target state: %+v", k.ID, k.Items)
			}
		}
		for _, k := range rep.Kinds {
			for _, g := range k.Items {
				if !later.In(g.Key) {
					t.Errorf("gap at an element not in the picture: %s %s", k.ID, g.Key)
				}
			}
		}
		return nil
	})
}
