package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// TestSourcesSorted checks that the sources of findings are declared in the
// order of their names: a change that adds a source inserts it at its place,
// where another change is unlikely to insert one, instead of at the end of
// the list.
func TestSourcesSorted(t *testing.T) {
	names := constNames(t, "rules.go", "Source")
	if len(names) < 2 || !slices.IsSorted(names) {
		t.Errorf("rules.go: the Source* constants are not sorted by name: %s", strings.Join(names, " "))
	}
}

// constNames returns the names of the constants of file that start with
// prefix, in the order of the file.
func constNames(t *testing.T, file, prefix string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
			for _, s := range g.Specs {
				for _, n := range s.(*ast.ValueSpec).Names {
					if strings.HasPrefix(n.Name, prefix) {
						names = append(names, n.Name)
					}
				}
			}
		}
	}
	return names
}
