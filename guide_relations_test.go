package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/lang"
)

// writeGuide: go test -run TestGuideRelationTable . -args -write-guide
var writeGuide = flag.Bool("write-guide", false, "rewrite the relationship overview in docs/anleitung/grundbegriffe.md and docs/en/user-guide/concepts.md")

// Marks of the generated block in both guides.
const (
	guideRelBegin = "<!-- generated: relationship overview (go test -run TestGuideRelationTable . -args -write-guide) -->"
	guideRelEnd   = "<!-- end of the generated relationship overview -->"
)

var guidePages = map[string]string{"de": "docs/anleitung/grundbegriffe.md", "en": "docs/en/user-guide/concepts.md"}

// TestGuideRelationTable keeps the overview 'relationships per kind of
// element' in both guides in line with the model (model.RelTypes via
// RelTypeOK) and the language files (labels and rel.<kind>.explain as in the
// relationship dialog). Per kind of element: first the outgoing, then the
// incoming kinds with the partner types and the sentence, 'exchanges data
// with' only once, 'serves' before 'affects', 'depends on' last as 'General
// dependency'; long lists of partner types shortened to 'all kinds of element
// (except …)'. The fixed texts are the labels guide_rel_* in
// docs/datenmodell-texte.json.
func TestGuideRelationTable(t *testing.T) {
	texts := loadDataModelTexts(t)
	for _, lng := range []string{"de", "en"} {
		path := guidePages[lng]
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		i, j := strings.Index(s, guideRelBegin), strings.Index(s, guideRelEnd)
		if i < 0 || j < i {
			t.Fatalf("%s: marks of the relationship overview missing", path)
		}
		want := guideRelationBlock(lng, texts.Labels[lng])
		got := s[i+len(guideRelBegin) : j]
		if got == want {
			continue
		}
		if *writeGuide {
			if err := os.WriteFile(path, []byte(s[:i+len(guideRelBegin)]+want+s[j:]), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		t.Errorf("%s: relationship overview does not match the model; rewrite with: go test -run TestGuideRelationTable . -args -write-guide", path)
	}
}

// guideRelKind is one row: the kind as seen from A, the partner types and
// the sentence.
type guideRelKind struct {
	label, meaning string
	partners       []string
}

// guidePartners shortens a long list of partner types: all types as 'all
// kinds of element', all but one or two as 'all kinds of element except …'
// (two joined with guide_rel_and).
func guidePartners(partners, missing []string, l map[string]string) []string {
	switch {
	case len(missing) == 0:
		return []string{l["guide_rel_all"]}
	case len(missing) <= 2 && len(partners) > len(missing):
		return []string{strings.Replace(l["guide_rel_all_except"], "{list}", strings.Join(missing, l["guide_rel_and"]), 1)}
	}
	return partners
}

// guideRelationBlock writes the overview in one language.
func guideRelationBlock(lng string, l map[string]string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "\n\n%s\n", l["guide_rel_intro"])
	ab := []any{"a", "A", "b", "B"}
	for _, td := range model.Types {
		var own, general []guideRelKind
		for _, rt := range model.RelTypes {
			for _, out := range []bool{true, false} {
				if !out && rt.Name == model.RelExchangesDataWith {
					continue // symmetric: only once
				}
				k := guideRelKind{}
				var missing []string
				for _, other := range model.Types {
					from, to := td.ID, other.ID
					if !out {
						from, to = other.ID, td.ID
					}
					if _, ok := model.RelTypeOK(rt.Name, from, to); ok {
						k.partners = append(k.partners, model.TypeLabel(lng, other.ID))
					} else {
						missing = append(missing, model.TypeLabel(lng, other.ID))
					}
				}
				if len(k.partners) == 0 {
					continue
				}
				key := "rel." + rt.Name
				if !out {
					key += ".inverse"
				}
				k.label = "A " + lang.T(lng, key) + " B"
				k.meaning = lang.Tr(lng, key+".explain", ab...)
				k.partners = guidePartners(k.partners, missing, l)
				switch {
				case rt.Name == model.RelDependsOn:
					k.label = lang.T(lng, "rel.depends_on.dialog") + ": " + k.label
					general = append(general, k)
				case rt.Name == model.RelServes && out:
					own = append([]guideRelKind{k}, own...) // 'serves' before 'affects', as in the dialog
				default:
					own = append(own, k)
				}
			}
		}
		fmt.Fprintf(&sb, "\n**%s**\n\n", model.TypeLabel(lng, td.ID))
		rows := append(own, general...)
		if len(rows) == 0 {
			fmt.Fprintf(&sb, "%s\n", l["guide_rel_none"])
			continue
		}
		fmt.Fprintf(&sb, "| %s | %s | %s |\n|---|---|---|\n", l["guide_rel_col_kind"], l["guide_rel_col_partner"], l["guide_rel_col_meaning"])
		for _, k := range rows {
			fmt.Fprintf(&sb, "| %s | %s | %s |\n", k.label, strings.Join(k.partners, ", "), strings.ReplaceAll(k.meaning, "|", "\\|"))
		}
	}
	sb.WriteString("\n")
	return sb.String()
}
