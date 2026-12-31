package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The user guide exists in German (docs/anleitung.md) and in English
// (docs/en/user-guide.md). Both are an overview page with the pages of the
// guide in a folder of their own (docs/anleitung/, docs/en/user-guide/),
// listed in guideFiles. Each pair has the same structure: the same number of
// headings, the same levels, the same section numbers, in the same order.
// Whoever adds a section or a page in one language adds it in the other.

// guideFiles are the pages of the user guide, German and English, and the
// two READMEs, which have the same structure as well.
var guideFiles = [][2]string{
	{"README.md", "README.en.md"},
	{"docs/anleitung.md", "docs/en/user-guide.md"},
	{"docs/anleitung/erste-schritte.md", "docs/en/user-guide/getting-started.md"},
	{"docs/anleitung/grundbegriffe.md", "docs/en/user-guide/concepts.md"},
	{"docs/anleitung/betrieb.md", "docs/en/user-guide/operation.md"},
	{"docs/anleitung/schnittstelle.md", "docs/en/user-guide/api.md"},
	{"docs/anleitung/mandantenbetrieb.md", "docs/en/user-guide/multi-tenant-mode.md"},
	{"docs/anleitung/daten-pflegen-und-importieren.md", "docs/en/user-guide/maintaining-and-importing-data.md"},
	{"docs/anleitung/landkarte-und-roadmap.md", "docs/en/user-guide/map-and-roadmap.md"},
	{"docs/anleitung/fehlersuche.md", "docs/en/user-guide/troubleshooting.md"},
}

// guidePagesOf returns the pages of the guide in one language (0 German,
// 1 English).
func guidePagesOf(lng int) []string {
	var out []string
	for _, f := range guideFiles {
		out = append(out, f[lng])
	}
	return out
}

type guideHeading struct {
	level int
	num   string // "4." for "## 4. Die Landkarte", otherwise empty
	text  string
}

var headingNum = regexp.MustCompile(`^(\d+\.)\s`)

func guideHeadings(t *testing.T, path string) []guideHeading {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []guideHeading
	code := false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "```") {
			code = !code
			continue
		}
		if code || !strings.HasPrefix(line, "#") {
			continue
		}
		level := len(line) - len(strings.TrimLeft(line, "#"))
		text := strings.TrimSpace(line[level:])
		h := guideHeading{level: level, text: text}
		if m := headingNum.FindStringSubmatch(text); m != nil {
			h.num = m[1]
		}
		out = append(out, h)
	}
	if code {
		t.Errorf("%s: code block not closed", path)
	}
	return out
}

func TestGuideSameStructure(t *testing.T) {
	for lng, dir := range []string{"docs/anleitung/*.md", "docs/en/user-guide/*.md"} {
		found, err := filepath.Glob(dir)
		if err != nil {
			t.Fatal(err)
		}
		listed := map[string]bool{}
		for _, p := range guidePagesOf(lng) {
			listed[p] = true
		}
		for _, p := range found {
			if !listed[filepath.ToSlash(p)] {
				t.Errorf("%s is not in guideFiles", p)
			}
		}
	}
	total := 0
	for _, pair := range guideFiles {
		de := guideHeadings(t, pair[0])
		en := guideHeadings(t, pair[1])
		total += len(de)
		for i := 0; i < max(len(de), len(en)); i++ {
			switch {
			case i >= len(en):
				t.Errorf("missing in %s: %q", pair[1], de[i].text)
			case i >= len(de):
				t.Errorf("missing in %s: %q", pair[0], en[i].text)
			case de[i].level != en[i].level || de[i].num != en[i].num:
				t.Fatalf("%s and %s: heading %d does not match: %q (level %d) and %q (level %d)", pair[0], pair[1], i+1, de[i].text, de[i].level, en[i].text, en[i].level)
			}
		}
	}
	if total < 50 {
		t.Fatalf("only %d headings in the German guide", total)
	}
}

// TestGuideEnglishFiles checks that the English guide names the English
// sample files and templates, and that every file it names under testdata
// exists (it names the German files only in the paragraph 'German version').
func TestGuideEnglishFiles(t *testing.T) {
	s := ""
	for _, p := range guidePagesOf(1) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s += string(b)
	}
	for _, f := range []string{"nordwind-beispieldaten.en.xlsx", "nordwind-fachbereiche.en.xlsx", "nordwind-stakeholder.en.xlsx", "quelle-monitoring.en.csv", "import-template-simple.xlsx", "import-template-inventory.xlsx"} {
		if !strings.Contains(s, f) {
			t.Errorf("English guide does not name %s", f)
		}
	}
	for _, m := range regexp.MustCompile("`testdata/([^`]+)`").FindAllStringSubmatch(s, -1) {
		if _, err := os.Stat("testdata/" + m[1]); err != nil {
			t.Errorf("named file missing: testdata/%s", m[1])
		}
	}
}
