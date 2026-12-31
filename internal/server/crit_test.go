package server

import (
	"reflect"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// crits returns the derived criticality in the current state on the fixed day 2026-11-07.
func crits(t *testing.T, r store.Repository) map[string]*analysis.CritView {
	t.Helper()
	out := map[string]*analysis.CritView{}
	for k, pe := range picture(t, r, model.ModeCurrent, "2026-11-07").Elements {
		if pe.Crit != nil {
			out[k] = pe.Crit
		}
	}
	return out
}

func picture(t *testing.T, r store.Repository, mode, date string) *analysis.Picture {
	t.Helper()
	var pic *analysis.Picture
	testkit.View(t, r, func(tx store.Tx) error {
		prio, err := tx.Sources()
		if err != nil {
			return err
		}
		pic, err = analysis.BuildPicture(tx, prio, lang.Default, mode, date, date)
		return err
	})
	return pic
}

func expectCrit(t *testing.T, got map[string]*analysis.CritView, key, value, text string) {
	t.Helper()
	c := got[key]
	if value == "" {
		if c != nil {
			t.Errorf("%s: no derived value expected, found %+v", key, c)
		}
		return
	}
	if c == nil {
		t.Errorf("%s: no derived value", key)
		return
	}
	if c.Value != value || c.Text != text {
		t.Errorf("%s:\n want %s / %q\n found %s / %q", key, value, text, c.Value, c.Text)
	}
}

func TestCriticalitySampleData(t *testing.T) {
	s := testkit.FullImport(t)
	c := crits(t, s)
	expectCrit(t, c, "I-002", "business_critical", "trägt geschäftskritische Anwendungen FertigPlus MES, FinBook Buchhaltung und ProFab ERP")
	expectCrit(t, c, "I-001", "business_critical", "trägt geschäftskritische Anwendungen FinBook Buchhaltung und ProFab ERP")
	// FS01 carries DocuFlow (important) and ArchivPro (non-critical); the data
	// exchange of DocuFlow with ProFab does not count.
	expectCrit(t, c, "I-004", "important", "trägt wichtige Anwendung DocuFlow DMS")
	// over several levels: Server Werk 1 -> Virtualisierungscluster -> APP01 -> applications
	expectCrit(t, c, "I-003", "business_critical", "trägt geschäftskritische Anwendungen FertigPlus MES, FinBook Buchhaltung und ProFab ERP über APP01 Anwendungsserver")
	expectCrit(t, c, "H-001", "business_critical", "trägt geschäftskritische Anwendungen FertigPlus MES, FinBook Buchhaltung und ProFab ERP über Virtualisierungscluster")
	expectCrit(t, c, "H-003", "business_critical", "trägt geschäftskritische Anwendungen FinBook Buchhaltung und ProFab ERP über DB01 Datenbankserver")
	if !reflect.DeepEqual(c["H-001"].Via, []string{"I-003"}) || !reflect.DeepEqual(c["H-001"].Sources, []string{"A-004", "A-005", "A-001"}) {
		t.Errorf("H-001: %+v", c["H-001"])
	}
	// nothing on it: no value. Applications inherit nothing.
	for _, k := range []string{"H-004", "I-005", "A-001", "A-002", "A-007", "L-001"} {
		expectCrit(t, c, k, "", "")
	}
}

// Server <- virtualisation cluster <- application, own value, cycle;
// retired, data exchange and "depends on" do not count.
func TestCriticalityMultipleLevels(t *testing.T) {
	s := testkit.NewRepo(t)
	now := time.Now()
	mk := func(tx store.Tx, typ, key, name string, attrs map[string]string) {
		t.Helper()
		if err := maintenance.CreateElement(tx, typ, key, name, testkit.Act(now)); err != nil {
			t.Fatal(err)
		}
		for a, val := range attrs {
			if err := maintenance.SetAttr(tx, key, a, val, testkit.Act(now)); err != nil {
				t.Fatal(err)
			}
		}
	}
	rel := func(tx store.Tx, typ, from, to string) {
		t.Helper()
		if _, err := maintenance.AddRelation(tx, typ, from, to, nil, testkit.Act(now)); err != nil {
			t.Fatal(err)
		}
	}
	testkit.Update(t, s, func(tx store.Tx) error {
		mk(tx, "hardware", "H-1", "Server", nil)
		mk(tx, "it_system", "I-1", "Cluster", map[string]string{"vendor_support_until": "2026-01-31"})
		mk(tx, "it_system", "I-2", "VM", nil)
		mk(tx, "application", "A-1", "Lager", map[string]string{"criticality": "business_critical"})
		mk(tx, "application", "A-2", "Altlager", map[string]string{"criticality": "business_critical", "lifecycle_status": "retired"})
		mk(tx, "application", "A-3", "Partner", map[string]string{"criticality": "business_critical"})
		mk(tx, "application", "A-4", "Kleinkram", map[string]string{"criticality": "low"})
		mk(tx, "it_system", "I-3", "Server ohne Kritisches", nil)
		mk(tx, "it_system", "I-4", "Zyklus 1", nil)
		mk(tx, "it_system", "I-5", "Zyklus 2", nil)
		rel(tx, "runs_on", "A-1", "I-2")
		rel(tx, "runs_on", "I-2", "I-1")
		rel(tx, "runs_on", "I-1", "H-1")
		rel(tx, "runs_on", "A-2", "I-3") // retired: passes nothing on
		rel(tx, "runs_on", "A-4", "I-3")
		rel(tx, "exchanges_data_with", "A-3", "A-4") // does not count
		rel(tx, "depends_on", "A-3", "I-3")          // does not count
		rel(tx, "runs_on", "I-4", "I-5")             // cycle
		rel(tx, "runs_on", "I-5", "I-4")
		rel(tx, "runs_on", "A-1", "I-4")
		return nil
	})
	c := crits(t, s)
	expectCrit(t, c, "I-2", "business_critical", "trägt geschäftskritische Anwendung Lager")
	expectCrit(t, c, "I-1", "business_critical", "trägt geschäftskritische Anwendung Lager über VM")
	expectCrit(t, c, "H-1", "business_critical", "trägt geschäftskritische Anwendung Lager über Cluster")
	expectCrit(t, c, "I-3", "low", "trägt unkritische Anwendung Kleinkram")
	expectCrit(t, c, "I-4", "business_critical", "trägt geschäftskritische Anwendung Lager")
	expectCrit(t, c, "I-5", "business_critical", "trägt geschäftskritische Anwendung Lager über Zyklus 1")
	expectCrit(t, c, "A-3", "", "")

	// gap analysis: expired support of the cluster becomes high
	rep := gapReport(t, s, "2026-11-07", 12)
	expectGaps(t, rep, map[string][]string{model.GapSupport: {"I-1:high"}})

	// own value on the cluster takes precedence; the server below keeps the maximum
	testkit.Update(t, s, func(tx store.Tx) error {
		return maintenance.SetAttr(tx, "I-1", "criticality", "important", testkit.Act(now))
	})
	expectGaps(t, gapReport(t, s, "2026-11-07", 12), map[string][]string{model.GapSupport: {"I-1:medium"}})
	c = crits(t, s)
	expectCrit(t, c, "H-1", "business_critical", "trägt geschäftskritische Anwendung Lager über Cluster")
	// an own value on an IT system is passed on itself
	testkit.Update(t, s, func(tx store.Tx) error {
		if err := maintenance.SetAttr(tx, "I-3", "criticality", "business_critical", testkit.Act(now)); err != nil {
			return err
		}
		mk(tx, "hardware", "H-2", "Blech", nil)
		rel(tx, "runs_on", "I-3", "H-2")
		return nil
	})
	expectCrit(t, crits(t, s), "H-2", "business_critical", "trägt geschäftskritisches IT-System Server ohne Kritisches")
	if v, d := analysis.EffectiveCrit("important", c["I-1"]); v != "important" || d {
		t.Errorf("own value: %s %v", v, d)
	}
}
