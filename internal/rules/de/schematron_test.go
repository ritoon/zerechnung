package de

import (
	"archive/zip"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// xslDir is the folder of the XRechnung validation XSLT in the KoSIT
// validator configuration archive (FX_KOSIT_CONF).
const xslDir = "resources/xrechnung/3.0.2/xsl/"

// severities maps the flags of the schematron to the severities of the
// catalogs.
var severities = map[string]rules.Severity{"fatal": rules.Error, "warning": rules.Warning, "information": rules.Info}

// xslAsserts returns the identifiers and severities of the assertions of an
// XSLT compiled from a schematron by SchXslt, in document order: its
// svrl:failed-assert and svrl:successful-report elements.
func xslAsserts(t *testing.T, z *zip.ReadCloser, name string) []rules.RuleInfo {
	t.Helper()
	f, err := z.Open(name)
	if err != nil {
		t.Fatalf("%v: is FX_KOSIT_CONF still the configuration of XRechnung 3.0.2?", err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out []rules.RuleInfo
	root.Walk(func(n *xmltree.Node) bool {
		if n.Space != "http://purl.oclc.org/dsdl/svrl" || n.Name != "failed-assert" && n.Name != "successful-report" {
			return true
		}
		sev, ok := severities[n.Attr("flag")]
		if !ok {
			t.Errorf("%s, line %d: %s has the flag %q", name, n.Line, n.Attr("id"), n.Attr("flag"))
		}
		out = append(out, rules.RuleInfo{ID: n.Attr("id"), Severity: sev})
		return false
	})
	return out
}

// TestSchematron compares Catalog and UBLCatalog with the assertions of the
// XRechnung 3.0.2 schematrons, as compiled in the validation XSLT of the
// KoSIT validator configuration (FX_KOSIT_CONF, see conformance/fetch.sh):
// the same identifiers, in the same order, with the severity of their flag.
// The catalogs are written by hand: a new release of XRechnung that adds,
// removes, renames or reorders an assertion, or changes its flag, makes
// this test fail until the package follows.
func TestSchematron(t *testing.T) {
	conf := os.Getenv("FX_KOSIT_CONF")
	if conf == "" {
		t.Skip("FX_KOSIT_CONF is not set")
	}
	z, err := zip.OpenReader(conf)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, c := range []struct {
		name    string
		file    string
		catalog []rules.RuleInfo
	}{
		{"CII", xslDir + "XRechnung-CII-validation.xsl", Catalog},
		{"UBL", xslDir + "XRechnung-UBL-validation.xsl", UBLCatalog},
	} {
		want := xslAsserts(t, z, c.file)
		got := make([]rules.RuleInfo, len(c.catalog))
		for i, r := range c.catalog {
			got[i] = rules.RuleInfo{ID: r.ID, Severity: r.Severity}
		}
		if !slices.Equal(got, want) {
			diffAsserts(t, c.name, got, want)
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
