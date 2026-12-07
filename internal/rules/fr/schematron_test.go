package fr

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// schAsserts returns the identifiers and severities of the assertions of a
// schematron file, in document order.
func schAsserts(t *testing.T, file string) []rules.RuleInfo {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var out []rules.RuleInfo
	root.Walk(func(n *xmltree.Node) bool {
		if n.Space != "http://purl.oclc.org/dsdl/schematron" || n.Name != "assert" && n.Name != "report" {
			return true
		}
		if n.Attr("flag") != "fatal" {
			t.Errorf("%s, line %d: %s has the flag %q, every BR-FR assertion is fatal", file, n.Line, n.Attr("id"), n.Attr("flag"))
		}
		out = append(out, rules.RuleInfo{ID: n.Attr("id"), Severity: rules.Error})
		return false
	})
	return out
}

// TestSchematron compares Catalog and UBLCatalog with the assertions of the
// BR-FR schematrons of France_RFE (FX_FNFE, a checkout of
// github.com/fnfempe/France_RFE, see conformance/fetch.sh): the same
// identifiers, in the same order, all fatal, but the assertions that the
// reference never reports (see the package documentation). The package
// holds a copy of each schematron per profile; every copy is compared, so
// that one that moves apart from the others is noticed too. The catalogs
// are written by hand: a new version of the schematron that adds, removes,
// renames or reorders an assertion, or changes its flag, makes this test
// fail until the package follows.
func TestSchematron(t *testing.T) {
	dir := os.Getenv("FX_FNFE")
	if dir == "" {
		t.Skip("FX_FNFE is not set")
	}
	for _, c := range []struct {
		name        string
		pattern     string // the copies of the schematron, relative to FX_FNFE
		catalog     []rules.RuleInfo
		unreachable []string
	}{
		{"CII", "FNFE_RFE_INVOICE/*/*/schematron/BR-FR-Flux2-Schematron-CII.sch", Catalog, []string{"BR-FR-DEC-01_BT-111"}},
		{"UBL", "FNFE_RFE_INVOICE/*/*/schematron/BR-FR-Flux2-Schematron-UBL.sch", UBLCatalog, []string{"BR-FR-16_BT-103", "BR-FR-DEC-01_BT-111"}},
	} {
		files, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(c.pattern)))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Errorf("%s: no file %s in FX_FNFE", c.name, c.pattern)
		}
		got := make([]rules.RuleInfo, len(c.catalog))
		for i, r := range c.catalog {
			got[i] = rules.RuleInfo{ID: r.ID, Severity: r.Severity}
		}
		for _, file := range files {
			name, _ := filepath.Rel(dir, file)
			all := schAsserts(t, file)
			want := slices.DeleteFunc(slices.Clone(all), func(r rules.RuleInfo) bool {
				return slices.Contains(c.unreachable, r.ID)
			})
			if len(all)-len(want) != len(c.unreachable) {
				t.Errorf("%s: %d of %q, which the catalog leaves out as unreachable", name, len(all)-len(want), c.unreachable)
			}
			if !slices.Equal(got, want) {
				diffAsserts(t, name, got, want)
			}
		}
	}
}

// diffAsserts reports how the catalog got differs from the assertions want
// of the schematron: the assertions missing from the catalog, those the
// schematron no longer has, the severities that differ and, when the
// identifiers are the same, the first assertion out of order.
func diffAsserts(t *testing.T, name string, got, want []rules.RuleInfo) {
	t.Helper()
	sev := map[string]rules.Severity{}
	for _, r := range got {
		sev[r.ID] = r.Severity
	}
	inSchematron := map[string]bool{}
	for _, r := range want {
		inSchematron[r.ID] = true
		switch s, ok := sev[r.ID]; {
		case !ok:
			t.Errorf("%s: %s (%s) is in the schematron, not in the catalog", name, r.ID, r.Severity)
		case s != r.Severity:
			t.Errorf("%s: %s has the severity %s in the catalog, %s in the schematron", name, r.ID, s, r.Severity)
		}
	}
	for _, r := range got {
		if !inSchematron[r.ID] {
			t.Errorf("%s: %s is in the catalog, no longer in the schematron", name, r.ID)
		}
	}
	if len(got) != len(want) {
		return
	}
	for i := range got {
		if got[i].ID != want[i].ID {
			t.Errorf("%s: assertion %d is %s in the catalog, %s in the schematron", name, i+1, got[i].ID, want[i].ID)
			return
		}
	}
}
