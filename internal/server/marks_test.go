package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// markLines returns the map marks from /api/state as text, sorted:
// „K-001 Handlungsbedarf: …“, „K-001 Lücke: …“; plus the end-of-support
// status per key (colour ‘End of support’).
func markLines(t *testing.T, sv *Server, lead int, date string) ([]string, map[string]string) {
	t.Helper()
	h := loggedIn(t, sv, model.RoleReader)
	rec := call(h, "GET", fmt.Sprintf("/api/state?lead=%d&date=%s", lead, date), "", nil)
	if rec.Code != 200 {
		t.Fatalf("/api/state: %d %s", rec.Code, rec.Body.String())
	}
	var st StateView
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	var out []string
	support := map[string]string{}
	for k, m := range st.Marks {
		if m.Support != nil {
			support[k] = m.Support.Status
		}
		if m.Action != "" {
			out = append(out, k+" Handlungsbedarf: "+m.Action)
		}
		for _, g := range m.Gaps {
			out = append(out, k+" Lücke: "+g)
		}
	}
	sort.Strings(out)
	return out, support
}

// gapLines returns the same data from the UI's gap analysis
// (/api/gaps): kind "support" as action needed, the map's kinds
// (mapGapKinds) as gap.
func gapLines(t *testing.T, sv *Server, lead int, date string) []string {
	t.Helper()
	h := loggedIn(t, sv, model.RoleReader)
	rec := call(h, "GET", fmt.Sprintf("/api/gaps?lead=%d&date=%s", lead, date), "", nil)
	if rec.Code != 200 {
		t.Fatalf("/api/gaps: %d %s", rec.Code, rec.Body.String())
	}
	var rep analysis.GapReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, k := range rep.Kinds {
		for _, g := range k.Items {
			switch {
			case k.ID == "support":
				out = append(out, g.Key+" Handlungsbedarf: "+g.Text)
			case analysis.MapGapKinds[k.ID]:
				out = append(out, g.Key+" Lücke: "+g.Text)
			}
		}
	}
	sort.Strings(out)
	return out
}

// apiActionLines returns action needed from /api/v1/elements (derived, reasons).
func apiActionLines(t *testing.T, sv *Server, lead int) []string {
	t.Helper()
	h := loggedIn(t, sv, model.RoleReader)
	rec := call(h, "GET", fmt.Sprintf("/api/v1/elements?limit=1000&lead=%d", lead), "", nil)
	if rec.Code != 200 {
		t.Fatalf("/api/v1/elements: %d %s", rec.Code, rec.Body.String())
	}
	var page Page[APIElement]
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Next != "" {
		t.Fatal("more than one page")
	}
	var out []string
	for _, e := range page.Items {
		if need, _ := e.Derived[model.DerivedActionNeeded].(bool); need {
			out = append(out, e.Key+" Handlungsbedarf: "+e.Reasons[model.DerivedActionNeeded])
		}
	}
	sort.Strings(out)
	return out
}

func onlyAction(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.Contains(l, " Handlungsbedarf: ") {
			out = append(out, l)
		}
	}
	return out
}

// TestMarksMatch: the map marks (⚠ action needed, dashed
// gaps) come from the same calculation as the gap analysis
// and derived.Handlungsbedarf in /api/v1, also with a different lead time.
func TestMarksMatch(t *testing.T) {
	const date = "2026-11-07"
	old := apiToday
	apiToday = func() string { return date }
	t.Cleanup(func() { apiToday = old })

	for _, c := range []struct {
		name      string
		load      func(t *testing.T) store.Repository
		lead      int
		actions   int
		gaps      int
		want, not []string // samples
	}{
		{"Nordwind/12", testkit.FullImport, 12, 2, 2, []string{
			"A-001 Handlungsbedarf: Herstellersupport endet am 31.12.2026 (innerhalb von 12 Monaten), kein Nachfolger",
			"F-008 Lücke: Wird von keiner Anwendung unterstützt",
			"A-007 Lücke: Keine einzige Beziehung",
		}, nil},
		{"Nordwind/18", testkit.FullImport, 18, 2, 2, []string{
			"A-001 Handlungsbedarf: Herstellersupport endet am 31.12.2026 (innerhalb von 18 Monaten), kein Nachfolger",
		}, nil},
		// ShopWerk (A-003, support until 30.06.2028) is not within the lead time yet
		{"later/12", laterLandscape, 12, 3, 1, []string{
			"I-006 Handlungsbedarf: Herstellersupport seit 10.10.2023 abgelaufen, kein Nachfolger; geschäftskritisch (abgeleitet): trägt geschäftskritische Anwendung ProFab ERP",
		}, []string{"A-003"}},
		// now it is; the successor A-020 only applies from 31.12.2031, so the ⚠ stays
		{"later/24", laterLandscape, 24, 5, 1, []string{
			"A-003 Handlungsbedarf: Herstellersupport endet am 30.06.2028 (innerhalb von 24 Monaten), Nachfolger „Neue Handelsplattform“ erst ab 31.12.2031",
		}, []string{"A-005"}},
		// FinBook (A-005, support until 31.03.2029, no successor) only with 36 months
		{"later/36", laterLandscape, 36, 6, 1, []string{
			"A-005 Handlungsbedarf: Herstellersupport endet am 31.03.2029 (innerhalb von 36 Monaten), kein Nachfolger",
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			sv := &Server{repo: c.load(t)}
			marks, support := markLines(t, sv, c.lead, date)
			gaps := gapLines(t, sv, c.lead, date)
			api := apiActionLines(t, sv, c.lead)
			if !slices.Equal(marks, gaps) {
				t.Errorf("map and gap analysis differ:\nmap:\n%s\ngap analysis:\n%s", strings.Join(marks, "\n"), strings.Join(gaps, "\n"))
			}
			if a := onlyAction(marks); !slices.Equal(a, api) {
				t.Errorf("map and API differ:\nmap:\n%s\nAPI:\n%s", strings.Join(a, "\n"), strings.Join(api, "\n"))
			}
			if n := len(onlyAction(marks)); n != c.actions || len(marks)-n != c.gaps {
				t.Errorf("%d with action needed and %d gaps, want %d and %d:\n%s", n, len(marks)-n, c.actions, c.gaps, strings.Join(marks, "\n"))
			}
			for _, w := range c.want {
				if !slices.Contains(marks, w) {
					t.Errorf("missing: %s", w)
				}
			}
			for _, k := range c.not {
				for _, l := range marks {
					if strings.HasPrefix(l, k+" Handlungsbedarf") {
						t.Errorf("unexpected: %s", l)
					}
				}
			}
			// action needed only with expired or soon ending support
			for _, l := range onlyAction(marks) {
				if k := strings.Fields(l)[0]; support[k] != analysis.SupExpired && support[k] != analysis.SupSoon {
					t.Errorf("%s: support status %q does not match the action needed", k, support[k])
				}
			}
			if strings.HasPrefix(c.name, "later/") && support["I-006"] != analysis.SupExpired {
				t.Errorf("I-006 support status %q", support["I-006"])
			}
			if want, ok := map[string]string{"later/12": analysis.SupLater, "later/24": analysis.SupSoon, "later/36": analysis.SupSoon}[c.name]; ok && support["A-003"] != want {
				t.Errorf("ShopWerk (A-003) support status %q, want %q", support["A-003"], want)
			}
		})
	}
}

// TestMarksInPictureToday: ⚠ and gaps always apply to
// today. In web/app.js both hints only arise in actionText and
// gapText, and both put ‘Today:’ in front in the target state; no other place
// assembles ‘Gap: ’ or a ⚠ hint itself.
func TestMarksInPictureToday(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	body := func(name string) string {
		i := strings.Index(src, "function "+name+"(")
		if i < 0 {
			t.Fatalf("%s missing in web/app.js", name)
		}
		j := strings.Index(src[i:], "\n}\n")
		return src[i : i+j]
	}
	for _, name := range []string{"actionText", "gapText"} {
		if f := body(name); !strings.Contains(f, "P.mode") || !strings.Contains(f, "K.mode.target") || !strings.Contains(f, "'ui.text.today'") {
			t.Errorf("%s does not put ‘Today:’ in the target state:\n%s", name, f)
		}
	}
	rest := strings.Replace(strings.Replace(src, body("gapText"), "", 1), body("actionText"), "", 1)
	if n := strings.Count(rest, "'ui.text.gap'"); n != 0 {
		t.Errorf("‘Gap: ’ is assembled %d times outside gapText", n)
	}
	if m := regexp.MustCompile(`'⚠ ' *\+ *(need|actionOf)`).FindAllString(rest, -1); len(m) != 0 {
		t.Errorf("⚠ hint outside actionText: %v", m)
	}
	if strings.Contains(rest, "text: 'Lücke") || strings.Contains(rest, "gapOf(e), changes") {
		t.Errorf("gap without gapText in the side panel or tooltip")
	}
}
