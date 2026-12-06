package validate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// TestSourcesSorted checks that the sources of findings are declared in the
// order of their names, as in package internal/rules.
func TestSourcesSorted(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "validate.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
			for _, s := range g.Specs {
				for _, n := range s.(*ast.ValueSpec).Names {
					if strings.HasPrefix(n.Name, "Source") {
						names = append(names, n.Name)
					}
				}
			}
		}
	}
	if len(names) < 2 || !slices.IsSorted(names) {
		t.Errorf("validate.go: the Source* constants are not sorted by name: %s", strings.Join(names, " "))
	}
}
