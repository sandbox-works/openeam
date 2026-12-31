package main

// Test of the allowed directions: every
// program file belongs to a layer; a file may only use names
// (function, type, variable, constant, method, field) from its own
// or a lower layer. For files in package main only this test
// checks that; for separate packages (pkgLayer)
// the compiler checks it as well, and a file may only import packages of its own or a
// lower layer.

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// layers lists the layers from bottom to top (package names). Accounts, import
// and maintenance could stand on one level; as packages they must not import
// each other, so the order that the code has today applies here: import uses
// accounts (Actor, log), maintenance uses accounts and import (NormValue).
var layers = []string{"lang", "model", "store", "analysis", "accounts", "importer", "maintenance", "server", "main"}

// fileLayer gives the layer of each program file. A new file needs an
// entry here, otherwise the test fails.
var fileLayer = map[string]string{
	"main.go":       "main", // program start (assembly); alone in package main
	"config.go":     "main", // start options and environment variables
	"tenantjobs.go": "main", // jobs of the multi-tenant mode
	"cli_help.go":   "main", // help of the command line
}

// pkgLayer gives the layer of each own package. A package and a file in
// package main import only packages of their own or a lower layer; cycles are
// also forbidden by the compiler.
var pkgLayer = map[string]string{
	"github.com/sandbox-works/openeam/lang":                 "lang",
	"github.com/sandbox-works/openeam/internal/oplog":       "lang", // operations log: only lang below it, used from store upwards
	"github.com/sandbox-works/openeam/internal/model":       "model",
	"github.com/sandbox-works/openeam/internal/store":       "store",
	"github.com/sandbox-works/openeam/internal/analysis":    "analysis",
	"github.com/sandbox-works/openeam/internal/accounts":    "accounts",
	"github.com/sandbox-works/openeam/internal/importer":    "importer",
	"github.com/sandbox-works/openeam/internal/maintenance": "maintenance",
	"github.com/sandbox-works/openeam/internal/server":      "server",
	// testkit: helpers for tests only; no program imports it (testkitPath)
	"github.com/sandbox-works/openeam/internal/testkit": "importer", // with account helpers (TestUser, Act) and import (FullImport, LoadSheets)
	"github.com/sandbox-works/openeam/web":              "server",   // UI, only the server serves it
	// tools/loadtest: SQLite limit test, a command of its own for developers;
	// as package main nobody can import it
	"github.com/sandbox-works/openeam/tools/loadtest": "main",
	// tools/release: builds the archives of a version, also a command of its own
	"github.com/sandbox-works/openeam/tools/release": "main",
}

// testkitPath is the package with helpers for tests only; only test files import it.
const testkitPath = "github.com/sandbox-works/openeam/internal/testkit"

// emptyImporter returns an empty package for third-party packages (only
// modernc.org/sqlite, imported with _); the standard library and the own
// packages (modulePath) are read from the source.
type emptyImporter struct{ std types.Importer }

// modulePath is the path of this module in go.mod.
const modulePath = "github.com/sandbox-works/openeam"

func (im emptyImporter) Import(path string) (*types.Package, error) {
	if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") && !strings.HasPrefix(path, modulePath+"/") {
		return types.NewPackage(path, filepath.Base(path)), nil
	}
	return im.std.Import(path)
}

// layerUses returns all uses against the direction as "file → name (file,
// layer)"; plus all uses between files (counter-check that the
// measurement works).
func layerUses(t *testing.T) (wrong []string, files int, cross map[string]bool) {
	t.Helper()
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	rank := map[string]int{}
	for i, l := range layers {
		rank[l] = i
	}
	cross = map[string]bool{}
	var parsed []*ast.File
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		if _, ok := fileLayer[n]; !ok {
			t.Errorf("%s has no layer: add it to fileLayer (layers_test.go)", n)
		}
		f, err := parser.ParseFile(fset, n, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range f.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			if !strings.HasPrefix(p, "github.com/sandbox-works/openeam/") {
				continue
			}
			l, ok := pkgLayer[p]
			if !ok {
				t.Errorf("package %s has no layer: add it to pkgLayer (layers_test.go)", p)
			}
			cross[n+" → "+p] = true
			if p == testkitPath {
				wrong = append(wrong, fmt.Sprintf("%s bindet %s ein: nur Testdateien dürfen das", n, p))
			}
			if rank[l] > rank[fileLayer[n]] {
				wrong = append(wrong, fmt.Sprintf("%s (%s) → Paket %s (%s)", n, fileLayer[n], p, l))
			}
		}
		parsed = append(parsed, f)
	}
	for n := range fileLayer {
		if _, err := os.Stat(n); err != nil {
			t.Errorf("%s is in fileLayer but no longer exists", n)
		}
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: emptyImporter{importer.ForCompiler(fset, "source", nil)}}
	pkg, err := conf.Check("main", fset, parsed, info)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for id, obj := range info.Uses {
		if obj == nil || obj.Pkg() != pkg {
			continue
		}
		switch o := obj.(type) {
		case *types.Var:
			if !o.IsField() && o.Parent() != pkg.Scope() {
				continue
			}
		case *types.Func:
		case *types.TypeName, *types.Const:
			if o.Parent() != pkg.Scope() {
				continue
			}
		default:
			continue
		}
		user := filepath.Base(fset.Position(id.Pos()).Filename)
		def := filepath.Base(fset.Position(obj.Pos()).Filename)
		if user == def || strings.HasSuffix(def, "_test.go") {
			continue
		}
		cross[user+" → "+obj.Name()+" ("+def+")"] = true
		if rank[fileLayer[def]] > rank[fileLayer[user]] {
			k := fmt.Sprintf("%s (%s) → %s (%s, %s)", user, fileLayer[user], obj.Name(), def, fileLayer[def])
			if !seen[k] {
				seen[k] = true
				wrong = append(wrong, k)
			}
		}
	}
	// Packages among each other: every file of an own package imports only
	// packages of its own or a lower layer.
	for _, f := range testkit.ProgramFiles(t) {
		dir := filepath.Dir(f)
		if dir == "." {
			continue
		}
		own := "github.com/sandbox-works/openeam/" + filepath.ToSlash(dir)
		l, ok := pkgLayer[own]
		if !ok {
			t.Errorf("package %s has no layer: add it to pkgLayer (layers_test.go)", own)
		}
		af, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range af.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			if !strings.HasPrefix(p, "github.com/sandbox-works/openeam/") {
				continue
			}
			cross[filepath.ToSlash(f)+" → "+p] = true
			if p == testkitPath {
				wrong = append(wrong, fmt.Sprintf("%s bindet %s ein: nur Testdateien dürfen das", f, p))
			}
			if rank[pkgLayer[p]] > rank[l] {
				wrong = append(wrong, fmt.Sprintf("%s (%s) → Paket %s (%s)", f, l, p, pkgLayer[p]))
			}
		}
	}
	sort.Strings(wrong)
	return wrong, len(parsed), cross
}

func TestLayers(t *testing.T) {
	t.Run("store_cut", checkStoreCut) // multi-tenant mode (store_cut_test.go)
	wrong, files, cross := layerUses(t)
	if files < 1 { // only the program start is in package main
		t.Fatalf("only %d program files read", files)
	}
	// Counter-check: the measurement sees the imports of the packages
	// (everything except the program start is in packages; names across
	// package boundaries are checked by the compiler).
	if len(cross) < 100 { // drops with every package moved out
		t.Errorf("only %d uses between files found", len(cross))
	}
	for _, k := range []string{"main.go → github.com/sandbox-works/openeam/internal/server", "main.go → github.com/sandbox-works/openeam/internal/store",
		"internal/server/server.go → github.com/sandbox-works/openeam/web", "internal/server/domainhttp.go → github.com/sandbox-works/openeam/internal/maintenance",
		"internal/server/domainhttp.go → github.com/sandbox-works/openeam/internal/analysis", "internal/maintenance/manual.go → github.com/sandbox-works/openeam/internal/importer",
		"internal/analysis/gaps.go → github.com/sandbox-works/openeam/internal/model", "internal/analysis/gaps.go → github.com/sandbox-works/openeam/internal/store",
		"internal/importer/batch.go → github.com/sandbox-works/openeam/internal/accounts",
		"internal/accounts/auth.go → github.com/sandbox-works/openeam/internal/store",
		"internal/store/store.go → github.com/sandbox-works/openeam/internal/model", "internal/store/store.go → github.com/sandbox-works/openeam/lang",
		"internal/model/model.go → github.com/sandbox-works/openeam/lang"} {
		if !cross[k] {
			t.Errorf("counter-check: %s not found", k)
		}
	}
	if len(wrong) > 0 {
		t.Errorf("%d uses against the layering (put the name in the right layer):\n%s",
			len(wrong), strings.Join(wrong, "\n"))
	}
}
