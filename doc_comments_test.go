package main

// Every exported function, type and exported method of an exported type in the
// program files has a doc comment that starts with its name, and every package
// has exactly one package comment. Unexported names are not required to have
// one.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// docStartsWith reports whether the doc comment starts with name, allowing
// a leading article ("A Picture is …", "The …").
func docStartsWith(doc *ast.CommentGroup, name string) bool {
	if doc == nil {
		return false
	}
	words := strings.Fields(doc.Text())
	for i := 0; i < len(words) && i < 2; i++ {
		w := strings.TrimRight(words[i], ":,.")
		if w == name {
			return true
		}
		if w != "A" && w != "An" && w != "The" {
			return false
		}
	}
	return false
}

// docProblems lists the exported names without a fitting doc comment and the
// packages without exactly one package comment.
func docProblems(t *testing.T) (missing []string, names int) {
	t.Helper()
	pkgDocs := map[string]int{}
	fset := token.NewFileSet()
	for _, f := range testkit.ProgramFiles(t) {
		af, err := parser.ParseFile(fset, testkit.Path(t, f), nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		dir := path.Dir(f)
		if _, ok := pkgDocs[dir]; !ok {
			pkgDocs[dir] = 0
		}
		if af.Doc != nil && strings.HasPrefix(af.Doc.Text(), "Package "+af.Name.Name+" ") {
			pkgDocs[dir]++
		} else if af.Doc != nil {
			missing = append(missing, f+": package comment must start with \"Package "+af.Name.Name+"\"")
		}
		for _, d := range af.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				name := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) > 0 {
					recv := d.Recv.List[0].Type
					if s, ok := recv.(*ast.StarExpr); ok {
						recv = s.X
					}
					id, ok := recv.(*ast.Ident)
					if !ok || !id.IsExported() {
						continue
					}
					name = id.Name + "." + name
				}
				names++
				if !docStartsWith(d.Doc, d.Name.Name) {
					missing = append(missing, f+": "+name)
				}
			case *ast.GenDecl:
				if d.Tok != token.TYPE {
					continue
				}
				for _, s := range d.Specs {
					ts := s.(*ast.TypeSpec)
					if !ts.Name.IsExported() {
						continue
					}
					names++
					doc := ts.Doc
					if doc == nil && len(d.Specs) == 1 {
						doc = d.Doc
					}
					if !docStartsWith(doc, ts.Name.Name) {
						missing = append(missing, f+": type "+ts.Name.Name)
					}
				}
			}
		}
	}
	for dir, n := range pkgDocs {
		if n != 1 {
			missing = append(missing, dir+": "+map[bool]string{true: "no package comment", false: "more than one package comment"}[n == 0])
		}
	}
	sort.Strings(missing)
	return missing, names
}

func TestDocComments(t *testing.T) {
	missing, names := docProblems(t)
	if names < 300 { // about 340 exported functions, types and methods
		t.Fatalf("only %d exported names read", names)
	}
	if len(missing) > 0 {
		t.Errorf("%d doc comments missing or not starting with the name (Go convention \"Name does …\"):\n%s",
			len(missing), strings.Join(missing, "\n"))
	}
}
