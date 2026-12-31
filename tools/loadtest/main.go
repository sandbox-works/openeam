// Package main is the command loadtest, the SQLite limit test.
// It is a tool for developers only; the program never imports
// it. It writes only into throw-away databases that the caller names, never
// into the data folder of the program.
//
//	go run ./tools/loadtest gen -n 10000 -out /tmp/x/openeam.db
//	go run ./tools/loadtest measure -db /tmp/x/openeam.db
//
// Output is plain text and a JSON line per measurement; the conclusions are
// in docs/entwicklerdokumentation.md (limits of SQLite).
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Login data of the generated databases; only for throw-away databases.
const (
	adminName     = "loadtest"
	adminPassword = "loadtest-only-not-secret"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "gen":
		err = runGen(os.Args[2:])
	case "measure":
		err = runMeasure(os.Args[2:])
	case "concurrent":
		err = runConcurrent(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: loadtest gen|measure|concurrent [options] (see -h of each)")
	os.Exit(2)
}

// guardPath refuses database paths inside a data folder of the program
// (data/) or inside the repository, so that the tool never writes
// into real data.
func guardPath(p string) error {
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	for _, part := range strings.Split(filepath.ToSlash(abs), "/") {
		if part == "data" {
			return fmt.Errorf("refusing %s: path contains a data folder of the program", abs)
		}
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil && strings.HasPrefix(string(b), "module github.com/sandbox-works/openeam\n") {
			return errors.New("refusing a path inside the repository; use a scratch folder")
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return nil
}
