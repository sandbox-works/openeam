package server

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

func gapReport(t *testing.T, r store.Repository, date string, lead int) analysis.GapReport {
	t.Helper()
	var rep analysis.GapReport
	testkit.View(t, r, func(tx store.Tx) (err error) {
		rep, err = analysis.Gaps(tx, lang.Default, date, lead)
		return err
	})
	return rep
}

func gapKind(t *testing.T, rep analysis.GapReport, id string) analysis.GapKind {
	t.Helper()
	for _, k := range rep.Kinds {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("kind %q missing", id)
	return analysis.GapKind{}
}

// gapKeys returns "key:severity" per entry of a kind.
func gapKeys(t *testing.T, rep analysis.GapReport, id string) []string {
	t.Helper()
	out := []string{}
	for _, g := range gapKind(t, rep, id).Items {
		out = append(out, g.Key+":"+g.Severity)
	}
	return out
}

func expectGaps(t *testing.T, rep analysis.GapReport, want map[string][]string) {
	t.Helper()
	for id, w := range want {
		if got := gapKeys(t, rep, id); !reflect.DeepEqual(got, w) {
			t.Errorf("%s: expected %v, found %v", id, w, got)
		}
	}
}

// Sample data with monitoring source, reference date 07.11.2026, lead time 12 months.
func TestGapsSampleData(t *testing.T) {
	s := testkit.FullImport(t)
	testkit.ImportSheet(t, s, testkit.LoadSheets(t, "quelle-monitoring.csv")[0], "update", "monitoring", 80)
	rep := gapReport(t, s, "2026-11-07", 12)

	if len(rep.Kinds) != 20 {
		t.Fatalf("expected 20 kinds, found %d", len(rep.Kinds))
	}
	for i, k := range rep.Kinds {
		if k.No != i+1 {
			t.Errorf("kind %s has number %d", k.ID, k.No)
		}
	}
	expectGaps(t, rep, map[string][]string{
		// ProFab ERP (31.12.2026) and APP01 (12.01.2027) run out;
		// ArchivPro has expired but has a successor in DocuFlow.
		model.GapSupport:        {"I-002:medium", "A-001:medium"},
		model.GapCapability:     {"F-008:medium"},
		model.GapApplication:    {"A-007:low"},
		model.GapNoRelation:     {"A-007:low"},
		model.GapConflict:       {"I-002:low", "A-001:low"},
		model.GapNoOwner:        {},
		model.GapValidity:       {},
		model.GapNoBusinessUnit: {}, // without business units no report
		model.GapRing:           {},
		// planning: only V-003 serves no goal; V-004 (on hold) and V-005
		// (completed) are not assessed
		model.GapInitiativeOverdue:       {},
		model.GapInitiativeWithoutGoal:   {"V-003:low"},
		model.GapInitiativeWithoutEffect: {},
		model.GapDependencyConflict:      {},
		// portfolio: each kind once, all applications are rated
		model.GapEliminateWithoutInitiative: {"A-007:medium"},
		model.GapMigrateWithoutSuccessor:    {"A-003:medium"},
		model.GapDecisionAgainstGrid:        {"A-008:low"},
		model.GapAssessmentAgainstFacts:     {"A-009:low"},
		model.GapApplicationUnassessed:      {},
	})
	if rep.Total != 12 || rep.BySeverity[model.SevHigh] != 0 || rep.BySeverity[model.SevMedium] != 5 || rep.BySeverity[model.SevLow] != 7 {
		t.Errorf("count: total %d, per severity %v", rep.Total, rep.BySeverity)
	}
	if bs := gapKind(t, rep, model.GapSupport).BySeverity; bs[model.SevMedium] != 2 || bs[model.SevHigh] != 0 {
		t.Errorf("count support: %v", bs)
	}
	erp := gapKind(t, rep, model.GapSupport).Items[1]
	if erp.Name != "ProFab ERP" || !strings.Contains(erp.Text, "Herstellersupport endet am 31.12.2026") {
		t.Errorf("text ERP: %+v", erp)
	}
	for _, g := range gapKind(t, rep, model.GapConflict).Items {
		if g.Key == "A-001" && (g.Attr != "version" || g.Winner.V != "8.3" || len(g.Others) != 1 || g.Others[0].V != "8.2") {
			t.Errorf("conflict ERP: %+v", g)
		}
	}
}

// If support has expired, it becomes high for business-critical systems.
func TestGapsSupportExpired(t *testing.T) {
	s := testkit.FullImport(t)
	rep := gapReport(t, s, "2027-02-01", 12)
	// Both supports have now expired. ProFab ERP is itself
	// business-critical: high. APP01 has no own value but carries
	// business-critical applications (derived criticality): also high.
	expectGaps(t, rep, map[string][]string{model.GapSupport: {"I-002:high", "A-001:high"}})
	texts := map[string]string{}
	for _, g := range gapKind(t, rep, model.GapSupport).Items {
		texts[g.Key] = g.Text
	}
	if txt := texts["A-001"]; txt != "Herstellersupport seit 31.12.2026 abgelaufen, kein Nachfolger" {
		t.Errorf("text A-001: %s", txt)
	}
	if txt := texts["I-002"]; txt != "Herstellersupport seit 12.01.2027 abgelaufen, kein Nachfolger; "+
		"geschäftskritisch (abgeleitet): trägt geschäftskritische Anwendungen FertigPlus MES, FinBook Buchhaltung und ProFab ERP" {
		t.Errorf("text I-002: %s", txt)
	}
	// short lead time: on 07.11.2026 with one month nothing is due yet
	expectGaps(t, gapReport(t, s, "2026-11-07", 1), map[string][]string{model.GapSupport: {}})
}

// Kinds that do not occur in the sample data, and elements that are retired.
func TestGapsAdditionalCases(t *testing.T) {
	s := testkit.FullImport(t)
	rows := [][]string{
		{"Kennung", "name", "lifecycle_status", "valid_until", "vendor_support_until", "responsible"},
		{"A-100", "Zeiterfassung", "active", "2026-01-31", "", ""},
		{"A-101", "Altes Lager", "retired", "2020-01-01", "2020-01-01", ""},
		{"A-102", "Planung", "phasing_out", "2026-06-30", "", "IT-Leitung"},
		{"A-103", "Neu", "active", "2026-11-07", "", "IT-Leitung"}, // still valid on the reference date
	}
	testkit.Update(t, s, func(tx store.Tx) error {
		sg, err := importer.Suggest(tx, "application", rows[0])
		if err != nil {
			return err
		}
		res, err := importer.Apply(tx, importer.Request{Target: "application", KeyColumn: sg.KeyColumn, Mapping: sg.Mapping,
			Source: "test", Priority: 50}, rows, time.Now())
		if res.Errors > 0 {
			t.Fatalf("test data faulty: %+v", res.Details)
		}
		return err
	})
	rep := gapReport(t, s, "2026-11-07", 12)
	expectGaps(t, rep, map[string][]string{
		model.GapNoOwner:     {"A-100:low"},
		model.GapValidity:    {"A-102:low", "A-100:low"},
		model.GapApplication: {"A-103:low", "A-102:low", "A-007:low", "A-100:low"},
		model.GapSupport:     {"I-002:medium", "A-001:medium"}, // A-101 is retired
	})
	if txt := gapKind(t, rep, model.GapValidity).Items[1].Text; txt != "Gültig bis 31.01.2026, wird aber als „Aktiv“ geführt" {
		t.Errorf("text: %s", txt)
	}
	for _, k := range rep.Kinds {
		for _, g := range k.Items {
			if g.Key == "A-101" {
				t.Errorf("retired element must not be assessed: %s %+v", k.ID, g)
			}
		}
	}
	// invalid reference date
	err := s.View(func(tx store.Tx) error { _, err := analysis.Gaps(tx, lang.Default, "morgen", 12); return err })
	if err == nil {
		t.Error("expected error for invalid reference date")
	}
}

// TestGapsSuccessorAtSupportEnd: a successor ('replaces') only counts
// if it already applies at the end of support (Valid from or the end of the initiative
// that brings it as 'new', on or before the end of support). Decision of the
// user of 07.11.2026.
func TestGapsSuccessorAtSupportEnd(t *testing.T) {
	const day = "2026-11-07"
	supportText := func(rep analysis.GapReport, key string) (string, string) {
		for _, g := range gapKind(t, rep, model.GapSupport).Items {
			if g.Key == key {
				return g.Text, g.Severity
			}
		}
		return "", ""
	}
	set := func(r store.Repository, key, attr, v string) {
		t.Helper()
		testkit.Update(t, r, func(tx store.Tx) error { return maintenance.SetAttr(tx, key, attr, v, testkit.Act(time.Now())) })
	}
	drop := func(r store.Repository, key, attr string) { // remove the value of all sources
		t.Helper()
		testkit.Update(t, r, func(tx store.Tx) error {
			e, err := tx.Element(key)
			if err != nil {
				return err
			}
			delete(e.Attrs, attr)
			return tx.PutElement(e)
		})
	}

	t.Run("later successors", func(t *testing.T) {
		r := laterLandscape(t)
		// ShopWerk: support until 30.06.2028, successor A-020 only from 31.12.2031
		if txt, _ := supportText(gapReport(t, r, day, 12), "A-003"); txt != "" {
			t.Errorf("lead time 12: A-003 not yet within the lead time, but %q", txt)
		}
		for _, lead := range []int{24, 36} {
			txt, sev := supportText(gapReport(t, r, day, lead), "A-003")
			want := fmt.Sprintf("Herstellersupport endet am 30.06.2028 (innerhalb von %d Monaten), Nachfolger „Neue Handelsplattform“ erst ab 31.12.2031", lead)
			if txt != want || sev != model.SevMedium {
				t.Errorf("lead time %d: A-003 %q (%s), expected %q (medium)", lead, txt, sev, want)
			}
		}
		// ProFab ERP: no successor
		if txt, sev := supportText(gapReport(t, r, day, 12), "A-001"); txt != "Herstellersupport endet am 31.12.2026 (innerhalb von 12 Monaten), kein Nachfolger" || sev != model.SevMedium {
			t.Errorf("A-001: %q (%s)", txt, sev)
		}
		// SalesPilot has no support date in the data: no gap
		if txt, _ := supportText(gapReport(t, r, day, 60), "A-002"); txt != "" {
			t.Errorf("A-002 without support date: %q", txt)
		}
		// with expired support: successor A-020 too late, business-critical → high
		set(r, "A-002", model.AttrCriticality, model.CritBusinessCritical)
		set(r, "A-002", "vendor_support_until", "2026-06-30")
		txt, sev := supportText(gapReport(t, r, day, 12), "A-002")
		if txt != "Herstellersupport seit 30.06.2026 abgelaufen, Nachfolger „Neue Handelsplattform“ erst ab 31.12.2031" || sev != model.SevHigh {
			t.Errorf("A-002 expired: %q (%s)", txt, sev)
		}
		// successor applies exactly at the end of support ('on or before'): no action needed
		set(r, "A-020", "valid_from", "2028-06-30")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-003"); txt != "" {
			t.Errorf("successor from end of support: %q", txt)
		}
		if txt, _ := supportText(gapReport(t, r, day, 12), "A-002"); !strings.Contains(txt, "Nachfolger „Neue Handelsplattform“ erst ab 30.06.2028") {
			t.Errorf("A-002, successor from 30.06.2028: %q", txt)
		}
		// without its own Valid from, the end of V-006 counts ('new', 31.12.2031)
		drop(r, "A-020", "valid_from")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-003"); !strings.Contains(txt, "Nachfolger „Neue Handelsplattform“ erst ab 31.12.2031") {
			t.Errorf("date from the initiative: %q", txt)
		}
		// Reiseportal (A-022) comes with V-007 on 30.06.2028
		drop(r, "A-022", "valid_from")
		set(r, "A-007", "vendor_support_until", "2028-06-30")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-007"); txt != "" {
			t.Errorf("successor from initiative in time: %q", txt)
		}
		set(r, "A-007", "vendor_support_until", "2028-01-31")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-007"); !strings.Contains(txt, "Nachfolger „Reiseportal“ erst ab 30.06.2028") {
			t.Errorf("successor from initiative too late: %q", txt)
		}
		// Successor without a date: counts only if it is in place (state
		// 'Current', not 'Planned')
		testkit.Update(t, r, func(tx store.Tx) error { // V-006 without end: no date any more
			e, err := tx.Element("V-006")
			if err != nil {
				return err
			}
			delete(e.Attrs, "end_date")
			return tx.PutElement(e)
		})
		planned := "Herstellersupport endet am 30.06.2028 (innerhalb von 24 Monaten), Nachfolger „Neue Handelsplattform“ ist geplant, aber ohne Termin"
		// (a) planned without a date: A-020 is set to 'Target' and 'Planned'
		if txt, sev := supportText(gapReport(t, r, day, 24), "A-003"); txt != planned || sev != model.SevMedium {
			t.Errorf("planned without date (target): %q (%s)", txt, sev)
		}
		// state 'Current' alone is not enough while the lifecycle is 'Planned'
		set(r, "A-020", "state", "current")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-003"); txt != planned {
			t.Errorf("planned without date (Planned): %q", txt)
		}
		// (b) in place: state 'Current' and 'Active', without a date → no action needed
		set(r, "A-020", "lifecycle_status", "active")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-003"); txt != "" {
			t.Errorf("successor in place without date: %q", txt)
		}
		// (c) planned with a date, too late: 'Target', Valid from after the end of support
		set(r, "A-020", "state", "target")
		set(r, "A-020", "lifecycle_status", "planned")
		set(r, "A-020", "valid_from", "2028-09-30")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-003"); txt != "Herstellersupport endet am 30.06.2028 (innerhalb von 24 Monaten), Nachfolger „Neue Handelsplattform“ erst ab 30.09.2028" {
			t.Errorf("planned with date too late: %q", txt)
		}
		// planned, but with a date in time: counts (the date decides)
		set(r, "A-020", "valid_from", "2027-10-01")
		if txt, _ := supportText(gapReport(t, r, day, 24), "A-003"); txt != "" {
			t.Errorf("planned with date in time: %q", txt)
		}
	})

	t.Run("Nordwind", func(t *testing.T) {
		r := testkit.FullImport(t)
		rep := gapReport(t, r, day, 12)
		// ProFab ERP: V-001 replaces it, but no element 'replaces' it
		if txt, _ := supportText(rep, "A-001"); txt != "Herstellersupport endet am 31.12.2026 (innerhalb von 12 Monaten), kein Nachfolger" {
			t.Errorf("A-001: %q", txt)
		}
		// ArchivPro: successor DocuFlow DMS already applies (no date)
		if txt, _ := supportText(rep, "A-009"); txt != "" {
			t.Errorf("A-009: %q", txt)
		}
	})
}
