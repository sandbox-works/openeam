package main

import (
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// thirdPartyFile lists the modules and other parts of other authors that the
// program files contain, with their licence texts.
const thirdPartyFile = "THIRD-PARTY-NOTICES.md"

// releaseTargetRE finds the systems of a release in releaseTool, the only
// place that lists them.
var releaseTargetRE = regexp.MustCompile(`\{goos: "([a-z]+)", goarch: "([a-z0-9]+)"`)

// releaseTool builds the archives of a version.
const releaseTool = "tools/release/main.go"

// releaseSystems are the names of the systems in thirdPartyFile, in the
// order of its table.
var releaseSystems = []struct{ goos, name string }{{"linux", "Linux"}, {"windows", "Windows"}, {"darwin", "macOS"}}

// TestThirdPartyNotices: every module that goes into one of the release
// builds has a row in the table of thirdPartyFile with its version and the
// builds it goes into, and a section with its licence text; the table has
// no row for a module that no build contains. It fails when a dependency is
// added, removed or updated and the file is not changed with it.
func TestThirdPartyNotices(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("go tool not found: %v", err)
	}
	src, err := os.ReadFile(releaseTool)
	if err != nil {
		t.Fatal(err)
	}
	targets := releaseTargetRE.FindAllStringSubmatch(string(src), -1)
	if len(targets) != 5 {
		t.Fatalf("%s: %d systems found, want 5; is the search still right?", releaseTool, len(targets))
	}
	want := map[string][]string{} // "path version" -> systems
	for _, sys := range releaseSystems {
		seen := map[string]bool{}
		for _, tg := range targets {
			if tg[1] != sys.goos {
				continue
			}
			cmd := exec.Command(goTool, "list", "-deps", "-f",
				"{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}", ".")
			cmd.Env = append(os.Environ(), "GOOS="+tg[1], "GOARCH="+tg[2], "CGO_ENABLED=0")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list for %s/%s: %v", tg[1], tg[2], err)
			}
			for _, line := range strings.Split(string(out), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || seen[line] {
					continue
				}
				seen[line] = true
				want[line] = append(want[line], sys.name)
			}
		}
	}
	if len(want) == 0 {
		t.Fatal("no modules found; is the search still right?")
	}

	b, err := os.ReadFile(thirdPartyFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	have := map[string]string{} // "path version" -> builds column
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) != 4 {
			continue
		}
		path := strings.Trim(strings.TrimSpace(cells[0]), "`")
		have[path+" "+strings.TrimSpace(cells[1])] = strings.TrimSpace(cells[3])
	}

	var keys []string
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		builds := strings.Join(want[k], ", ")
		got, ok := have[k]
		switch {
		case !ok:
			t.Errorf("%s: module %s goes into the build (%s) but has no row with this version", thirdPartyFile, k, builds)
		case got != builds:
			t.Errorf("%s: module %s is in the builds for %s, the table says %q", thirdPartyFile, k, builds, got)
		}
		path, version, _ := strings.Cut(k, " ")
		if !strings.Contains(text, "\n### `"+path+"` "+version+"\n") {
			t.Errorf("%s: no section with the licence text of %s %s", thirdPartyFile, path, version)
		}
	}
	for k := range have {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: row for %s, but no build contains this module (remove or update the row)", thirdPartyFile, k)
		}
	}
}
