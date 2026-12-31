package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Paths in the repository for tests, independent of the test's folder (tests
// are in the packages under internal/, test data and UI in the root folder).

// Root returns the root folder of the repository (the folder with go.mod), searched
// upwards from the test's working folder.
func Root(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatal("go.mod not found")
		}
		dir = up
	}
}

// Path returns the path to a file in the repository, for example Path(t, "testdata", "x.csv").
func Path(t *testing.T, parts ...string) string {
	t.Helper()
	return filepath.Join(append([]string{Root(t)}, parts...)...)
}

// ProgramFiles returns all Go program files without tests, in the root folder and in
// the package folders (lang/, web/, internal/…), as paths from the
// root folder (for example internal/model/model.go), for the static
// checks. The folders testdata, dist, data, daten* and hidden ones do not count;
// read them with Path(t, f).
func ProgramFiles(t *testing.T) []string {
	t.Helper()
	root := Root(t)
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "dist" || d.Name() == "data") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(out, "lang/lang.go") || !slices.Contains(out, "internal/model/model.go") {
		t.Fatalf("program files incomplete: %v", out)
	}
	return out
}

// RepoFiles returns every file of the repository from the root folder,
// sorted: in a working copy what Git tracks or would add, so that local files
// and folders beside it (builds, own data, other repositories) do not count;
// in an unpacked source archive, which has no Git folder, every file except
// hidden folders, builds and own data.
func RepoFiles(t *testing.T) []string {
	t.Helper()
	root := Root(t)
	var out []string
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		cmd := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("git ls-files: %v", err)
		}
		for _, p := range strings.Split(string(b), "\x00") {
			// a tracked file may be deleted in the working copy; a folder
			// ("name/") is a repository of its own
			if fi, err := os.Stat(filepath.Join(root, p)); p != "" && err == nil && fi.Mode().IsRegular() {
				out = append(out, p)
			}
		}
	} else {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || p == root {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || rel == "dist" || rel == "data" {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() {
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) < 300 || !slices.Contains(out, "main.go") {
		t.Fatalf("only %d files of the repository found; is the search still right?", len(out))
	}
	return out
}
