package main

import (
	"archive/zip"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// privateRefFile is this file; it holds the patterns and their examples and
// is the only one that is not read.
const privateRefFile = "private_refs_test.go"

// privateRefRules are the patterns of internal identifiers and of paths to
// files outside the repository. They leave out what looks alike in ordinary
// text: keys of the sample data have three digits after the hyphen (FB-001 is
// an organization unit), internal identifiers two or none.
var privateRefRules = []struct {
	name string
	re   *regexp.Regexp
}{
	{"path outside the repository", regexp.MustCompile(`planung/|CLAUDE\.md|konzept-[a-z-]+\.md|wiedereinstieg`)},
	// with a hyphen; three groups also with three digits
	{"internal identifier", regexp.MustCompile(`\b(?:(?:EN|ID|OP)-\d{2,3}|(?:MM|BT|SN|SB|FB|FA|IM|MP|KR|AU|LK|PT|AG|NFA|TE|DB|SP|ZK|TV|IL|IT|MA|MR|MS|SH|ST|OE|PL|RM)-\d{2}|P-0\d|T-\d{2}|AT-[SFAIHLD]\d{2})[a-z]?\b`)},
	// without a hyphen
	{"internal identifier without hyphen", regexp.MustCompile(`\b(?:PL[1-9]|RM[1-9]|ST[1-9]|OE[1-9]|PG\d{1,2}|RD\d{1,2}|BE\d{1,2}|SF\d{1,2}|BZ\d{1,2}|SH\d{1,2}|ES\d{1,2}|MA\d{1,2}|MR\d|MS\d{1,2}|U[0-7]|L[1-6]|M[1-7][ab]?|PF[1-9]|KC[1-9]|B[1-8][abc]?|K[1-9]|S\d{1,2}|C\d{1,2}|W\d{1,2}|F[1-5]|E\d{1,2}|D\d{1,2}|P[1-9])\b`)},
	// steps by number and review notes
	{"step or review note", regexp.MustCompile(`(?i)\b(?:(?:step|schritt) (?:[1-9]\.\d|[a-z]{1,2}\d)|review round \d|hand ?test of)`)},
}

// TestPrivateRefRules: the patterns find an internal identifier of every
// form and leave ordinary text alone; without this check a wrong
// pattern would go unnoticed, because TestNoPrivateRefs just finds nothing.
func TestPrivateRefRules(t *testing.T) {
	found := func(s string) bool {
		for _, r := range privateRefRules {
			if r.re.MatchString(s) {
				return true
			}
		}
		return false
	}
	for _, s := range []string{"MM-01", "FB-07", "SN-05", "SB-04", "KR-01", "EN-171", "ID-94", "ID-103", "OP-18", "P-01", "T-25",
		"AT-S01", "AT-F02", "AT-A06", "AT-I05", "AT-H07", "AT-L01", "AT-D03", "PL3", "RM4", "M4b", "M7", "PF1", "KC5", "S19", "BE11",
		"planung/anforderungen.md", "CLAUDE.md"} {
		if !found("Satz (" + s + ") weiter") {
			t.Errorf("%s not found", s)
		}
	}
	for _, s := range []string{"FB-001", "A-004", "AT-1", "Version 0.16.1", "HTTP 409", "UTF-8", "SHA-256", "2026-12-25", "DB01", "docs/anleitung.md"} {
		if found("Satz (" + s + ") weiter") {
			t.Errorf("%s taken for an internal identifier", s)
		}
	}
}

// TestNoPrivateRefs: no file of the repository, Go files and migrations
// included, names an internal identifier or a path to a file outside the
// repository; readers could look up neither. There are no exceptions: text
// that only looks like an identifier is written differently.
func TestNoPrivateRefs(t *testing.T) {
	for _, rel := range testkit.RepoFiles(t) {
		if rel == privateRefFile {
			continue
		}
		for name, text := range privateRefTexts(t, testkit.Path(t, rel)) {
			for n, line := range strings.Split(text, "\n") {
				for _, r := range privateRefRules {
					for _, found := range r.re.FindAllString(line, -1) {
						t.Errorf("%s%s:%d: %s %q", rel, name, n+1, r.name, found)
					}
				}
			}
		}
	}
}

// privateRefTexts returns the texts of a file by part: a text file whole
// (part ""), an Excel file per XML part inside it (part " (xl/…)"); other
// binary files have none.
func privateRefTexts(t *testing.T, path string) map[string]string {
	t.Helper()
	if strings.HasSuffix(path, ".xlsx") {
		z, err := zip.OpenReader(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		defer z.Close()
		out := map[string]string{}
		for _, f := range z.File {
			if !strings.HasSuffix(f.Name, ".xml") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			var texts []string // only the texts, not the cell references
			for _, m := range xlsxTextRE.FindAllStringSubmatch(string(b), -1) {
				texts = append(texts, m[1])
			}
			out[" ("+f.Name+")"] = strings.Join(texts, "\n")
		}
		return out
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(b[:min(len(b), 8000)], 0) { // binary
		return nil
	}
	return map[string]string{"": string(b)}
}

// xlsxTextRE finds the texts in an XML part of an Excel file.
var xlsxTextRE = regexp.MustCompile(`<t(?:\s[^>]*)?>([^<]*)</t>`)
