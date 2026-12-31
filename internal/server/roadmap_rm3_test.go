package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/web"
)

// TestInitiativeForGap: 'Create initiative for this gap' creates the
// initiative and the 'affects' to the element of the gap in one transaction,
// without an effect. A rejected relationship leaves nothing behind; readers
// and maintainers get 403.
func TestInitiativeForGap(t *testing.T) {
	s := testkit.FullImport(t)
	h := loggedIn(t, &Server{repo: s}, model.RoleArchitect)
	rec := call(h, "POST", "/api/manual/element", `{"type":"initiative","key":"V-020","name":"ERP-Nachfolge","attrs":{"status":"planned"},"affects":"A-001"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, s, func(tx store.Tx) error {
		r, err := tx.Relation(model.RelAffects + "|V-020|A-001")
		if err != nil || r == nil {
			t.Fatalf("relation missing: %v", err)
		}
		if v, ok := r.Attrs[model.RelAttrEffect]; ok && len(v) > 0 {
			t.Errorf("effect suggested: %+v", v)
		}
		return nil
	})
	if e := datesAudit(t, s, "relation_created"); len(e) != 1 {
		t.Errorf("audit of the relation: %+v", e)
	}
	// unknown element of the gap: nothing stored, error at the field 'to'
	rec = call(h, "POST", "/api/manual/element", `{"type":"initiative","key":"V-021","name":"x","affects":"A-999"}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"to"`) {
		t.Errorf("unknown element: %d %s", rec.Code, rec.Body.String())
	}
	// wrong type: an application never 'affects'
	rec = call(h, "POST", "/api/manual/element", `{"type":"application","key":"A-021","name":"x","affects":"A-001"}`, nil)
	if rec.Code != 400 {
		t.Errorf("application with affects: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, s, func(tx store.Tx) error {
		for _, k := range []string{"V-021", "A-021"} {
			if e, _ := tx.Element(k); e != nil {
				t.Errorf("%s stored although the relationship was rejected", k)
			}
		}
		return nil
	})
	for _, role := range []string{model.RoleReader, model.RoleMaintainer} {
		hr := loggedIn(t, &Server{repo: s}, role)
		if rec := call(hr, "POST", "/api/manual/element", `{"type":"initiative","key":"V-022","name":"x","affects":"A-001"}`, nil); rec.Code != 403 {
			t.Errorf("%s: %d", role, rec.Code)
		}
	}
}

// TestRoadmapRowButtons: '+ affects' and '+ serves' only with the right to
// edit every element (architect, administrator), never by the maintainer's own
// elements; the gap button only with the right to create, and only where an
// initiative may affect the element. Both sit in the left part of their row. A
// static check of web/app.js; the behaviour was checked in Firefox and
// Chromium.
func TestRoadmapRowButtons(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !regexp.MustCompile(`const relBtns = can\(R\.edit\) \?`).MatchString(src) {
		t.Error("'+ affects'/'+ serves' must depend on can(R.edit), not on canEdit")
	}
	if !strings.Contains(funcBody(t, src, "function openRelation("), "ED.rel = newRelDraft(rel, onlyType);") ||
		!strings.Contains(src, "const newRelDraft = (fixed = '', only = '') => ({ fixed, only, to: '', choice: fixed ? 'out:' + fixed : ''") {
		t.Error("openRelation must open the dialog with the kind fixed and outgoing")
	}
	gaps := funcBody(t, src, "async function renderGaps(")
	if !strings.Contains(gaps, "can(R.create) && S.gapInitiativeTypes.includes(g.type) && !S.gapKindsWithoutInitiative.includes(k.id) ? h('div', null, h('button', { type: 'button', class: 'small g-new'") {
		t.Error("gap button must depend on can(R.create)")
	}
	if strings.Index(gaps, "g-new") > strings.Index(gaps, "ui.button.show_impact") {
		t.Error("gap button must stand left of 'Show impact', outside the side panel")
	}
	create := funcBody(t, src, "function renderCreate(")
	if !strings.Contains(create, "if (isInit && NEW.affects) body.affects = NEW.affects;") || strings.Contains(create, "K.relattr.effect]:") {
		t.Error("renderCreate must send only the element of the gap, no effect")
	}
}
