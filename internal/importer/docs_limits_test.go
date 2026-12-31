package importer

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// groupDigits writes n with sep between groups of three digits
// (2 000 000 in German, 2,000,000 in English).
func groupDigits(n int, sep string) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + sep + s[i:]
	}
	return s
}

// TestGuideReadLimitsMatchCode checks the read limits that the user guide
// names: cells of a file, rows and columns of a sheet, in both languages. The
// guide is read from the root folder (this package does not use testkit).
func TestGuideReadLimitsMatchCode(t *testing.T) {
	pages := map[string][]string{
		"de": {"docs/anleitung.md", "docs/anleitung/*.md"},
		"en": {"docs/en/user-guide.md", "docs/en/user-guide/*.md"},
	}
	words := map[string][3]string{"de": {" ", "Zellen", "Zeilen"}, "en": {",", "cells", "rows"}}
	for lng, patterns := range pages {
		var sb strings.Builder
		for _, p := range patterns {
			files, _ := filepath.Glob(filepath.Join("..", "..", p))
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				sb.Write(b)
			}
		}
		text, w := sb.String(), words[lng]
		if len(text) < 100_000 {
			t.Fatalf("guide %s too short (%d bytes)", lng, len(text))
		}
		for _, want := range []string{
			groupDigits(limits.cells, w[0]) + " " + w[1],
			groupDigits(limits.rows, w[0]) + " " + w[2],
			groupDigits(limits.cols, w[0]),
		} {
			if !strings.Contains(text, want) {
				t.Errorf("guide %s: %q missing; does it still match the code?", lng, want)
			}
		}
	}
}
