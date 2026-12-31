package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestDocPaths finds references to documents that do not exist: every path
// docs/… ending in .md or .json, in any text file of the repository, and every
// relative Markdown link in a .md file, must point to an existing file. Paths
// are written from the root folder (docs/anleitung.md), relative links from
// the folder of the file. Names without a folder (‘datenmodell.md 7.3’)
// are not checked.
//
// Not checked: the migrations (applied migrations never change, so they are
// not read) and the folders testdata, dist, data, daten* and hidden folders.
//
// A repository of its own may lie in a folder of the root (ownRepos); its
// documents are checked with the others, and then more references must be
// found.

var (
	// docLinkRE: the target of a Markdown link to a .md or .json file.
	docLinkRE = regexp.MustCompile(`\]\(([^)#\s:]+\.(?:md|json))(?:#[^)]*)?\)`)
	// docTextExt are the files searched.
	docTextExt = map[string]bool{".md": true, ".go": true, ".js": true, ".html": true, ".css": true,
		".json": true, ".py": true, ".yaml": true, ".yml": true, ".txt": true}
	docTextNames = map[string]bool{"Dockerfile": true, "Caddyfile": true, ".gitignore": true, ".dockerignore": true}
)

// Lower bounds for the number of references found: a much smaller number
// means the search is broken.
const (
	docPathsMin         = 80  // this repository alone
	docPathsMinOwnRepos = 300 // with a repository beside it
)

// ownRepos returns the folders of the root that are repositories of their
// own (they hold a .git).
func ownRepos(t *testing.T) []string {
	t.Helper()
	m, err := filepath.Glob("*/.git")
	if err != nil {
		t.Fatal(err)
	}
	for i := range m {
		m[i] = filepath.Dir(m[i])
	}
	return m
}

func TestDocPaths(t *testing.T) {
	var dead []string
	checked := 0
	folders := []string{"docs"}
	for _, d := range ownRepos(t) {
		folders = append(folders, regexp.QuoteMeta(d))
	}
	// a path from the root folder, not part of a longer path
	docPathRE := regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])((?:` + strings.Join(folders, "|") + `)/[A-Za-z0-9_./-]*[A-Za-z0-9_-]\.(?:md|json))`)
	err := filepath.WalkDir(".", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		p = filepath.ToSlash(p)
		if d.IsDir() {
			n := d.Name()
			if p != "." && (strings.HasPrefix(n, ".") || n == "testdata" || n == "dist" || n == "data" || p == "internal/store/migrations") {
				return filepath.SkipDir
			}
			return nil
		}
		if p == "doc_paths_test.go" || !(docTextExt[path.Ext(p)] || docTextNames[d.Name()]) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			var targets []string
			for _, m := range docPathRE.FindAllStringSubmatch(line, -1) {
				targets = append(targets, m[1])
			}
			if strings.HasSuffix(p, ".md") {
				for _, m := range docLinkRE.FindAllStringSubmatch(line, -1) {
					if strings.HasPrefix(m[1], "/") {
						continue
					}
					targets = append(targets, path.Clean(path.Join(path.Dir(p), m[1])))
				}
			}
			for _, target := range targets {
				checked++
				if _, err := os.Stat(target); err != nil {
					dead = append(dead, p+":"+strconv.Itoa(i+1)+": "+target)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	min := docPathsMin
	if len(folders) > 1 {
		min = docPathsMinOwnRepos
	}
	if checked < min {
		t.Fatalf("only %d references found; is the search still right?", checked)
	}
	sort.Strings(dead)
	for _, x := range dead {
		t.Errorf("reference to a document that does not exist: %s", x)
	}
}
