package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// The documents for users and operators must not go stale: no fixed program
// version, no 'as of' date and no schema version in the text (the program says
// them itself: -version, docs/versionen.md), and every start option and
// environment variable they name must exist in the program.

// docPages returns the Markdown files of the documentation: the READMEs and
// everything under docs/, from the root folder, sorted.
func docPages(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pattern := range []string{"README*.md", "docs/*.md", "docs/*/*.md", "docs/*/*/*.md"} {
		m, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range m {
			out = append(out, filepath.ToSlash(p))
		}
	}
	sort.Strings(out)
	if len(out) < 8 {
		t.Fatalf("only %d documents found: %v", len(out), out)
	}
	return out
}

// docLines calls fn for every line of a document with its number (from 1).
func docLines(t *testing.T, p string, fn func(n int, line string)) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(b), "\n") {
		fn(i+1, line)
	}
}

// docStaleRules are the forms of fixed versions and dates that go stale.
// docs/versionen.md is the list of versions and is not checked.
var docStaleRules = []struct {
	name string
	re   *regexp.Regexp
	code bool // only inside inline code (an example output)
}{
	{"as-of date", regexp.MustCompile(`(?m)^\**(Stand|As of)\**:`), false},
	{"current version", regexp.MustCompile(`(?i)(derzeit|currently|aktuelle|current) version:?\**\s*\**\d`), false},
	{"version in an example output", regexp.MustCompile(`^OpenEAM \d|\b[Vv]ersion \d+\.\d+\.\d+`), true},
	{"schema version", regexp.MustCompile(`(Schemastand|schema version)( der Datenbank:| of the database:)? \d`), false},
	{"version number in a command", regexp.MustCompile(`main\.version=\d|VERSION=\d`), false},
	{"last version", regexp.MustCompile(`\b(zuletzt|latest|last) \d+\.\d+\.\d+ (am|on) `), false},
	{"result as of today", regexp.MustCompile(`\b(heute|today) \(\d|\((Stand|as of) [A-Z]`), false},
	{"schema number in a file name", regexp.MustCompile(`vor-schema-\d`), false},
}

// docCodeRE: inline code.
var docCodeRE = regexp.MustCompile("`([^`]+)`")

// docStaleExample are lines that may match a rule: quoted error messages
// of the program, which name two schema versions on purpose.
var docStaleExample = regexp.MustCompile(`kennt nur \d|only knows \d`)

// TestDocsNoFixedVersions finds fixed versions, schema versions and 'as of'
// dates in the documents. Instead the text refers to -version and
// docs/versionen.md, and example outputs show '…'.
func TestDocsNoFixedVersions(t *testing.T) {
	for _, p := range docPages(t) {
		if p == "docs/versionen.md" {
			continue
		}
		docLines(t, p, func(n int, line string) {
			if docStaleExample.MatchString(line) {
				return
			}
			for _, r := range docStaleRules {
				found := r.re.FindString(line)
				if r.code {
					found = ""
					for _, span := range docCodeRE.FindAllStringSubmatch(line, -1) {
						if f := r.re.FindString(span[1]); f != "" {
							found = f
						}
					}
				}
				if found == "" {
					continue
				}
				at := p + ":" + strconv.Itoa(n)
				t.Errorf("%s: %s %q; refer to -version or docs/versionen.md, or write '…'", at, r.name, found)
			}
		})
	}
}

var (
	// docProgramRE: a call of the program in a command.
	docProgramRE = regexp.MustCompile(`(?:\bopeneam-(?:linux|windows|darwin)-(?:amd64|arm64)(?:\.exe)?|\bgo run \.)`)
	// docFlagRE: an option in a command.
	docFlagRE = regexp.MustCompile(`(?:^|\s)-([a-z][a-z-]*)`)
	// docCodeFlagRE: inline code that starts with an option.
	docCodeFlagRE = regexp.MustCompile("`-([a-z][a-z-]*)")
	// docEnvRE: an environment variable of the program.
	docEnvRE = regexp.MustCompile(`\bEA_[A-Z_]+\b`)
	// docTableRowRE: the first cell of a table row with options.
	docTableRowRE = regexp.MustCompile("^\\|\\s*(`-[^|]*)\\|")
)

// docOtherFlags are options of other programs written as inline code in the
// documents for users (go build, docker); docOtherEnv are variables that are
// not settings of the program: EA_STORE only for the tests, EA_ADRR as the
// example of a typo.
var (
	docOtherFlags = map[string]bool{"ldflags": true, "v": true, "dirty": true}
	docOtherEnv   = map[string]bool{"EA_STORE": true, "EA_ADRR": true}
)

// docOptionPages are the documents with the table of all start options.
var docOptionPages = []string{"README.md", "README.en.md", "docs/anleitung/betrieb.md", "docs/en/user-guide/operation.md"}

// programOptions returns all start options of the program (with
// -h and -help) and its environment variables.
func programOptions() (opts, env map[string]bool, all []string) {
	opts = map[string]bool{"h": true, "help": true, "help-all": true}
	all = append(all, "help-all")
	env = map[string]bool{}
	for _, s := range settings {
		opts[s.name], env[s.env] = true, true
		all = append(all, s.name, s.env)
	}
	for _, list := range [][]task{emergencies, jobs} {
		for _, j := range list {
			opts[j.name] = true
			all = append(all, j.name)
		}
	}
	return opts, env, all
}

// TestDocsOptionsExist checks the start options and environment variables
// in the documents against the program (config.go): every option in a call
// of the program or as inline code, every EA_ variable, and that the option
// tables name every option and variable. An EA_ name that is not a setting
// would stop the program (cli.env.unknown), so examples must not use one
// for their own shell variables.
func TestDocsOptionsExist(t *testing.T) {
	opts, env, all := programOptions()
	for _, p := range docPages(t) {
		user := p != "docs/entwicklerdokumentation.md"
		docLines(t, p, func(n int, line string) {
			at := p + ":" + strconv.Itoa(n)
			var names []string
			if loc := docProgramRE.FindStringIndex(line); loc != nil {
				for _, m := range docFlagRE.FindAllStringSubmatch(line[loc[1]:], -1) {
					names = append(names, m[1])
				}
			}
			if user {
				for _, m := range docCodeFlagRE.FindAllStringSubmatch(line, -1) {
					if !docOtherFlags[m[1]] {
						names = append(names, m[1])
					}
				}
			}
			for _, name := range names {
				if !opts[name] {
					t.Errorf("%s: option -%s does not exist in the program", at, name)
				}
			}
			for _, name := range docEnvRE.FindAllString(line, -1) {
				if env[name] || docOtherEnv[name] {
					continue
				}
				t.Errorf("%s: environment variable %s is not a setting of the program", at, name)
			}
		})
	}
	for _, p := range docOptionPages {
		cells := ""
		docLines(t, p, func(n int, line string) {
			if m := docTableRowRE.FindStringSubmatch(line); m != nil {
				cells += line + "\n"
			}
		})
		if cells == "" {
			t.Errorf("%s: no table of start options found", p)
			continue
		}
		for _, name := range all {
			want := regexp.QuoteMeta("`" + name + "`")
			if !strings.HasPrefix(name, "EA_") {
				want = "`-" + regexp.QuoteMeta(name) + "[`\\s<]"
			}
			has := regexp.MustCompile(want).MatchString(cells)
			if !has {
				t.Errorf("%s: the table of start options does not name %s", p, name)
			}
		}
		for _, s := range settings {
			if s.def == "" || s.isBool {
				continue
			}
			for _, row := range strings.Split(cells, "\n") {
				cols := strings.Split(row, "|") // "", option, variable, default, purpose, ""
				if len(cols) > 3 && strings.Contains(cols[1], "`-"+s.name+"`") && !strings.Contains(cols[3], "`"+s.def+"`") {
					t.Errorf("%s: the row of -%s does not name the default `%s` in the third column", p, s.name, s.def)
				}
			}
		}
	}
}

// docSlug returns the anchor of a heading as GitHub makes it: lower case,
// everything but letters, digits, '_', '-' and spaces left out, spaces as
// '-'.
func docSlug(heading string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(heading)) {
		switch {
		case r == ' ':
			sb.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// docHeadings returns the headings of a Markdown file (outside code blocks)
// with their anchors; a repeated anchor gets -1, -2 and so on. Anchors set
// with <a id="…"></a> count as well.
func docHeadings(t *testing.T, p string) (texts []string, anchors map[string]bool) {
	t.Helper()
	anchors = map[string]bool{}
	seen := map[string]int{}
	code := false
	docLines(t, p, func(n int, line string) {
		if strings.HasPrefix(line, "```") {
			code = !code
		}
		if code {
			return
		}
		for _, m := range docIDRE.FindAllStringSubmatch(line, -1) {
			anchors[m[1]] = true
		}
		if !strings.HasPrefix(line, "#") {
			return
		}
		text := strings.TrimSpace(strings.TrimLeft(line, "#"))
		texts = append(texts, text)
		a := docSlug(text)
		if k, ok := seen[a]; ok {
			seen[a] = k + 1
			a += "-" + strconv.Itoa(k+1)
		} else {
			seen[a] = 0
		}
		anchors[a] = true
	})
	return texts, anchors
}

// docIDRE: an anchor set in HTML, as in the reference of the data model.
var docIDRE = regexp.MustCompile(`<a id="([^"]+)"></a>`)

// docAnyLinkRE: the target of any Markdown link.
var docAnyLinkRE = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// TestDocsLinksAndAnchors checks every relative link in the documents: the
// file or folder exists, and an anchor (#…) names a heading of the target
// file.
func TestDocsLinksAndAnchors(t *testing.T) {
	anchorsOf := map[string]map[string]bool{}
	anchors := func(p string) map[string]bool {
		if _, ok := anchorsOf[p]; !ok {
			_, anchorsOf[p] = docHeadings(t, p)
		}
		return anchorsOf[p]
	}
	links := 0
	for _, p := range docPages(t) {
		code := false
		docLines(t, p, func(n int, line string) {
			if strings.HasPrefix(line, "```") {
				code = !code
			}
			if code {
				return
			}
			for _, m := range docAnyLinkRE.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				file, anchor, _ := strings.Cut(target, "#")
				path := p
				if file != "" {
					path = filepath.ToSlash(filepath.Join(filepath.Dir(p), file))
				}
				links++
				at := p + ":" + strconv.Itoa(n)
				if _, err := os.Stat(path); err != nil {
					t.Errorf("%s: link to %s, which does not exist", at, file)
					continue
				}
				if anchor != "" && strings.HasSuffix(path, ".md") && !anchors(path)[anchor] {
					t.Errorf("%s: link to %s#%s, which is not a heading there", at, path, anchor)
				}
			}
		})
	}
	if links < 100 {
		t.Fatalf("only %d links found; is the search still right?", links)
	}
}

var (
	// docSectionRefRE: a heading of the guide named in the text, German
	// (Anleitung „…“, Abschnitt „…“) and English (user guide ‘…’,
	// section ‘…’).
	docSectionRefRE = map[string]*regexp.Regexp{
		"de": regexp.MustCompile(`(?:Anleitung|Abschnitt)[,:]?\s+(?:Abschnitt\s+)?„([^“\[\]]+)“`),
		"en": regexp.MustCompile(`(?:user guide,?\s+(?:section\s+)?|(?:^|[,(]\s*|\bsee\s+)section\s+)‘([^’\[\]]+)’`),
	}
	// docSectionNumberRE: a numbered section of the guide; the pages have no
	// numbers.
	docSectionNumberRE = regexp.MustCompile(`\b(Abschnitt|Abschnitte|[Ss]ection|[Ss]ections) \d+\b`)
)

// TestDocsSectionNames checks references to sections of the guide by name, in
// the documents, the language files (help text of the program) and the Compose
// file: each name is a heading of the guide. The pages of the guide and the
// READMEs no longer refer to section numbers.
func TestDocsSectionNames(t *testing.T) {
	headings := map[string]bool{}
	for _, pair := range guideFiles {
		for _, p := range pair {
			texts, _ := docHeadings(t, p)
			for _, h := range texts {
				headings[h] = true
			}
		}
	}
	files := append(docPages(t), "lang/de.json", "lang/en.json", "deploy/compose.yaml")
	guide := map[string]bool{}
	for _, pair := range guideFiles {
		if pair[0] != "README.md" { // the READMEs name sections of the licence
			guide[pair[0]], guide[pair[1]] = true, true
		}
	}
	found := 0
	for _, p := range files {
		docLines(t, p, func(n int, line string) {
			at := p + ":" + strconv.Itoa(n)
			for _, re := range docSectionRefRE {
				for _, m := range re.FindAllStringSubmatch(line, -1) {
					found++
					if !headings[m[1]] {
						t.Errorf("%s: section %q is not a heading of the guide", at, m[1])
					}
				}
			}
			if guide[p] {
				if m := docSectionNumberRE.FindString(line); m != "" {
					t.Errorf("%s: %q; the guide has no section numbers, link to the heading instead", at, m)
				}
			}
		})
	}
	if found < 5 {
		t.Fatalf("only %d references by name found; is the search still right?", found)
	}
}

// docGroupRowRE: a row of an option table that names a group.
var docGroupRowRE = regexp.MustCompile(`^\|\s*\*\*(.+?)\*\*\s*(\|\s*)+$`)

// TestDocsOptionTablesLikeHelp: the tables of start options have the groups
// of the help (helpGroups) in the same order, in each group the same options
// in the same order, one row each, and every purpose starts with the short
// text of -h. The text after it may say more.
func TestDocsOptionTablesLikeHelp(t *testing.T) {
	for _, p := range docOptionPages {
		lng := "de"
		if p == "README.en.md" || strings.HasPrefix(p, "docs/en/") {
			lng = "en"
		}
		var want, got []string
		short := map[string]string{}
		for _, g := range helpGroups {
			want = append(want, "group "+strings.TrimSuffix(helpText(lng, g.head), ":"))
			for _, n := range g.names {
				want = append(want, "-"+n)
				short[n] = helpText(lng, "cli.short."+optionDoc(n).id)
			}
		}
		docLines(t, p, func(n int, line string) {
			if m := docGroupRowRE.FindStringSubmatch(line); m != nil {
				got = append(got, "group "+m[1])
				return
			}
			m := docTableRowRE.FindStringSubmatch(line)
			if m == nil {
				return
			}
			at := p + ":" + strconv.Itoa(n)
			names := docCodeFlagRE.FindAllStringSubmatch(m[1], -1)
			if len(names) != 1 {
				t.Errorf("%s: %d options in one row, want one as in the help", at, len(names))
				return
			}
			name := names[0][1]
			got = append(got, "-"+name)
			cols := strings.Split(line, "|") // "", option, variable, default, purpose, ""
			if len(cols) != 6 {
				t.Errorf("%s: %d columns, want 4", at, len(cols)-2)
				return
			}
			if purpose := strings.TrimSpace(strings.ReplaceAll(cols[4], "`", "")); !strings.HasPrefix(purpose, short[name]) {
				t.Errorf("%s: the purpose of -%s is %q, in the help %q", at, name, purpose, short[name])
			}
		})
		if !slices.Equal(got, want) {
			t.Errorf("%s: groups and options\n got %v\nwant %v as in the help", p, got, want)
		}
	}
}

// docImageRE: an image in a README, an <img> inside the link that opens it in
// full size; docAnyImageRE: every image, whatever its form.
var (
	docImageRE    = regexp.MustCompile(`<a href="([^"]+)"><img src="([^"]+)" alt="([^"]+)" width="\d+%"></a>`)
	docAnyImageRE = regexp.MustCompile(`<img\b|!\[`)
)

// TestReadmeImages: every image in the two READMEs exists in the repository,
// has an alternative text and opens the same file in full size. TestDocPaths
// checks only links to documents, not images.
func TestReadmeImages(t *testing.T) {
	for _, p := range []string{"README.md", "README.en.md"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		images := docImageRE.FindAllStringSubmatch(string(b), -1)
		if all := len(docAnyImageRE.FindAllString(string(b), -1)); len(images) == 0 || len(images) != all {
			t.Errorf("%s: %d of %d images have the expected form", p, len(images), all)
		}
		for _, m := range images {
			if m[1] != m[2] {
				t.Errorf("%s: the image %s links to %s", p, m[2], m[1])
			}
			if st, err := os.Stat(filepath.FromSlash(m[2])); err != nil || !st.Mode().IsRegular() {
				t.Errorf("%s: image %s does not exist", p, m[2])
			}
		}
	}
}
