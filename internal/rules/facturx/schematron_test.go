package facturx

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// TestExtendedSchematron compares the BR-FXEXT rules of the catalog that
// apply to EXTENDED with the BR-FXEXT assertions of the Factur-X 1.09.2
// EXTENDED schematron (FX_FACTURX_SCH, see conformance/fetch.sh): the same
// identifiers, with the severity of their flag, an assertion without one
// being an error. These rules are written by hand: a new version of the
// schematron that adds, removes or renames one, or changes its flag, makes
// this test fail until the package follows. The code list assertions are
// generated from the same files by ./gen, which checks them.
func TestExtendedSchematron(t *testing.T) {
	dir := os.Getenv("FX_FACTURX_SCH")
	if dir == "" {
		t.Skip("FX_FACTURX_SCH is not set")
	}
	file := filepath.Join(dir, "FACTUR-X_EXTENDED.sch")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	want := map[string]rules.Severity{}
	root.Walk(func(n *xmltree.Node) bool {
		if n.Space != "http://purl.oclc.org/dsdl/schematron" || n.Name != "assert" && n.Name != "report" {
			return true
		}
		id := n.Attr("id")
		if !strings.HasPrefix(id, "BR-FXEXT-") {
			return false
		}
		flag := n.Attr("flag")
		if flag == "" && n.Parent != nil {
			flag = n.Parent.Attr("flag")
		}
		sev := map[string]rules.Severity{"": rules.Error, "fatal": rules.Error, "warning": rules.Warning}
		s, ok := sev[flag]
		if !ok {
			t.Errorf("%s, line %d: %s has the flag %q", file, n.Line, id, flag)
		}
		if _, dup := want[id]; dup {
			t.Errorf("%s, line %d: %s twice", file, n.Line, id)
		}
		want[id] = s
		return false
	})
	got := map[string]rules.Severity{}
	for _, ri := range Catalog() {
		if strings.HasPrefix(ri.ID, "BR-FXEXT-") && byID(ri.ID).mask&mExt != 0 {
			got[ri.ID] = ri.Severity
		}
	}
	for _, id := range slices.Sorted(maps.Keys(want)) {
		switch s, ok := got[id]; {
		case !ok:
			t.Errorf("%s (%s) is in the EXTENDED schematron, not in the catalog for EXTENDED", id, want[id])
		case s != want[id]:
			t.Errorf("%s has the severity %s in the catalog, %s in the EXTENDED schematron", id, s, want[id])
		}
	}
	for _, ri := range Catalog() {
		if _, ok := got[ri.ID]; ok {
			if _, ok := want[ri.ID]; !ok {
				t.Errorf("%s applies to EXTENDED in the catalog, but is not in the EXTENDED schematron", ri.ID)
			}
		}
	}
	if len(want) == 0 {
		t.Errorf("no BR-FXEXT assertion in %s", file)
	}
}
