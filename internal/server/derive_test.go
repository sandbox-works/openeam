package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// derivedLines returns operating mode and protection need per element as text,
// from the UI view (/api/state) and from the API (/api/v1/elements).
func derivedLines(t *testing.T, r store.Repository) (ui, api []string) {
	t.Helper()
	sv := &Server{repo: r}
	h := sv.Routes()
	adm := testkit.TestUser(t, r, "max", model.RoleAdmin, testPassword)
	acc := v1Account(t, r, adm, "dashboard")
	_, key := v1Key(t, r, adm, accounts.NewTokenRequest{UserID: acc.ID, Label: "test", Role: model.TokenRead})
	sess := asUser(t, h, r, "max", model.RoleAdmin)

	var st StateView
	rec := call(sess, "GET", "/api/state", "", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
		t.Fatalf("/api/state: %d %v", rec.Code, err)
	}
	for _, e := range st.Elements {
		d := st.Derived[e.Key]
		if d == nil {
			continue
		}
		// this is how the UI shows it (renderPanel in web/app.js)
		if d.OpMode != nil {
			ui = append(ui, fmt.Sprintf("%s %s=%s (%s)", e.Key, model.AttrOperatingMode, d.OpMode.Value, d.OpMode.Text))
		}
		if d.Protection != nil {
			ui = append(ui, fmt.Sprintf("%s %s=%s (%s)", e.Key, model.AttrProtectionNeed, d.Protection.Value, d.Protection.Text))
		}
	}
	var page Page[APIElement]
	rec = call(h, "GET", "/api/v1/elements?limit=1000", "", bearer(key))
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 || page.Next != "" {
		t.Fatalf("/api/v1/elements: %d %v", rec.Code, err)
	}
	for _, e := range page.Items {
		for _, n := range []string{"operating_mode", "protection_need"} {
			if v, ok := e.Derived[n]; ok {
				api = append(api, fmt.Sprintf("%s %s=%v (%s)", e.Key, n, v, e.Reasons[n]))
			}
		}
	}
	sort.Strings(ui)
	sort.Strings(api)
	return ui, api
}

// TestDerivedUIMatchesAPI checks that operating mode and protection need are
// the same in the UI (/api/state) and in the API (/api/v1/elements),
// including the reason, on Nordwind, without and with the later successors.
func TestDerivedUIMatchesAPI(t *testing.T) {
	for _, c := range []struct {
		name  string
		load  func(t *testing.T) store.Repository
		count int
		want  []string // samples
	}{
		{"Nordwind", testkit.FullImport, 22, []string{
			"A-001 operating_mode=On-Premises (eigenes Haus) (abgeleitet aus Standort Serverraum Werk Bielefeld)",
			"A-001 protection_need=very_high (abgeleitet (Höchstwert), bestimmt durch Finanzbuchungen)",
			"A-002 operating_mode=Cloud (SaaS) (eigener Wert)",
			"I-001 operating_mode=Rechenzentrum eines Dienstleisters (abgeleitet aus Standort Colocation Frankfurt)",
			"I-005 operating_mode=Cloud (abgeleitet aus Standort Cloud-Region Deutschland)",
		}},
		{"Nordwind later", laterLandscape, 23, []string{
			"A-002 protection_need=high (abgeleitet (Höchstwert), bestimmt durch Kundenstammdaten)",
			"A-022 protection_need=normal (abgeleitet (Höchstwert), bestimmt durch Fertigungs- und Maschinendaten)",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ui, api := derivedLines(t, c.load(t))
			if strings.Join(ui, "\n") != strings.Join(api, "\n") {
				t.Errorf("UI and API differ:\nUI:\n%s\nAPI:\n%s", strings.Join(ui, "\n"), strings.Join(api, "\n"))
			}
			if len(ui) != c.count {
				t.Errorf("%d derived values, want %d:\n%s", len(ui), c.count, strings.Join(ui, "\n"))
			}
			for _, w := range c.want {
				if !slices.Contains(ui, w) {
					t.Errorf("missing: %s", w)
				}
			}
		})
	}
}
