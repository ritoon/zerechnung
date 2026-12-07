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
	file, want := readAssertions(t, "FACTUR-X_EXTENDED.sch", func(id string) bool { return strings.HasPrefix(id, "BR-FXEXT-") })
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

// Reasons of lightUnimplemented.
const (
	schemaOne    = "the schema of the profile requires exactly one such child"
	schemaMax    = "the schema of the profile allows at most one such child"
	schemaFormat = "the schema of the profile requires the format attribute"
	schemaTax    = "the schema of the profile requires a ram:ApplicableTradeTax"
	alwaysTrue   = "cannot fail: its test is true()"
	withScheme   = "cannot fail: its context only selects identifiers that have a schemeID"
)

// lightUnimplemented lists the assertions of the MINIMUM and BASIC WL
// schematrons of Factur-X 1.09.2 that the package does not implement, with
// the reason: they cannot fail on an invoice that matches the XML schema of
// its profile, or the package checks the same thing under another
// identifier.
var lightUnimplemented = map[string]string{
	"BR-AF-09":        alwaysTrue,
	"BR-AG-09":        alwaysTrue,
	"BR-CO-05":        alwaysTrue,
	"BR-CO-06":        alwaysTrue,
	"BR-CO-18":        schemaTax,
	"CII-SR-464":      "cannot fail: its test is a condition or its negation",
	"CII-SR-468":      "the schema of the profile has no ram:Information in ram:SpecifiedTradeSettlementPaymentMeans",
	"CII-SR-469":      schemaMax,
	"CII-SR-471":      schemaMax,
	"CII-SR-472":      "the schema of the profile has no ram:RateApplicablePercent in ram:SpecifiedTradeAllowanceCharge",
	"CII-SR-473":      schemaMax,
	"FX-SCH-A-000019": schemaOne,
	"FX-SCH-A-000020": schemaOne,
	"FX-SCH-A-000021": schemaFormat,
	"FX-SCH-A-000024": schemaMax,
	"FX-SCH-A-000025": schemaOne,
	"FX-SCH-A-000027": schemaOne,
	"FX-SCH-A-000028": schemaOne,
	"FX-SCH-A-000029": schemaOne,
	"FX-SCH-A-000035": schemaOne,
	"FX-SCH-A-000037": withScheme,
	"FX-SCH-A-000038": schemaOne,
	"FX-SCH-A-000039": schemaOne,
	"FX-SCH-A-000041": schemaOne,
	"FX-SCH-A-000043": schemaOne,
	"FX-SCH-A-000044": schemaOne,
	"FX-SCH-A-000160": schemaOne,
	"FX-SCH-A-000161": schemaMax,
	"FX-SCH-A-000165": schemaMax,
	"FX-SCH-A-000167": schemaMax,
	"FX-SCH-A-000168": schemaOne,
	"FX-SCH-A-000171": schemaOne,
	"FX-SCH-A-000172": schemaMax,
	"FX-SCH-A-000173": schemaTax,
	"FX-SCH-A-000174": schemaMax,
	"FX-SCH-A-000175": schemaMax,
	"FX-SCH-A-000178": schemaOne,
	"FX-SCH-A-000183": schemaOne,
	"FX-SCH-A-000184": schemaOne,
	"FX-SCH-A-000185": schemaOne,
	"FX-SCH-A-000187": schemaMax,
	"FX-SCH-A-000188": schemaMax,
	"FX-SCH-A-000189": schemaOne,
	"FX-SCH-A-000190": schemaMax,
	"FX-SCH-A-000191": schemaMax,
	"FX-SCH-A-000193": schemaMax,
	"FX-SCH-A-000194": schemaMax,
	"FX-SCH-A-000195": schemaOne,
	"FX-SCH-A-000406": schemaOne,
	"FX-SCH-A-000407": schemaOne,
	"FX-SCH-A-000411": schemaOne,
	"FX-SCH-A-000412": schemaOne,
	"FX-SCH-A-000413": withScheme,
	"FX-SCH-A-000415": schemaOne,
	"FX-SCH-A-000418": "BT-24, which FX-PROFILE-02, FX-PROFILE-03 and FX-SCH-A-000026 check",
	"FX-SCH-A-000422": schemaOne,
	"FX-SCH-A-000425": schemaOne,
	"FX-SCH-A-000430": schemaOne,
	"FX-SCH-A-000433": schemaOne,
	"FX-SCH-A-000434": schemaMax,
	"FX-SCH-A-000436": schemaOne,
	"FX-SCH-A-000439": schemaMax,
	"FX-SCH-A-000442": schemaMax,
	"FX-SCH-A-000445": schemaOne,
	"FX-SCH-A-000448": schemaFormat,
	"FX-SCH-A-000450": schemaOne,
	"FX-SCH-A-000455": schemaOne,
	"FX-SCH-A-000456": schemaMax,
	"FX-SCH-A-000458": schemaOne,
	"FX-SCH-A-000460": schemaFormat,
	"FX-SCH-A-000462": schemaFormat,
	"FX-SCH-A-000465": schemaFormat,
	"FX-SCH-A-000473": schemaOne,
	"FX-SCH-A-000474": schemaOne,
	"FX-SCH-A-000477": schemaOne,
	"FX-SCH-A-000478": schemaOne,
	"FX-SCH-A-000479": schemaOne,
	"FX-SCH-A-000480": schemaOne,
	"FX-SCH-A-000481": schemaOne,
	"FX-SCH-A-000484": schemaFormat,
	"FX-SCH-A-000488": schemaOne,
}

// lightAdditions are the rules of the catalog for MINIMUM and BASIC WL that
// no assertion of their schematrons matches.
var lightAdditions = map[string]bool{"FX-DATE": true, "FX-MIN-CO-15": true, "FX-NOT-USED": true}

// TestLightSchematrons compares the rules of the catalog that apply to
// MINIMUM and to BASIC WL with the assertions of the Factur-X 1.09.2
// schematrons of these profiles (FX_FACTURX_SCH, see conformance/fetch.sh):
// each assertion is in the catalog for the profile, with the severity of
// its flag, or in lightUnimplemented, and each rule of the catalog for the
// profile is an assertion of its schematron, except the additions of the
// package and the rules on BT-24 of every profile (FX-PROFILE-*,
// FX-SCH-A-000026). The reports without identifier are the "not used"
// ones (FX-NOT-USED). A new version of a schematron that adds, removes or
// renames an assertion, or changes its flag, makes this test fail until the
// package follows.
func TestLightSchematrons(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range []struct {
		name, file string
		mask       uint8
	}{{"MINIMUM", "FACTUR-X_MINIMUM.sch", mMin}, {"BASIC WL", "FACTUR-X_BASIC-WL.sch", mBWL}} {
		file, want := readAssertions(t, p.file, func(string) bool { return true })
		if len(want) == 0 {
			t.Errorf("no assertion in %s", file)
		}
		got := map[string]rules.Severity{}
		for _, ri := range Catalog() {
			if byID(ri.ID).mask&p.mask != 0 {
				got[ri.ID] = ri.Severity
			}
		}
		for _, id := range slices.Sorted(maps.Keys(want)) {
			seen[id] = true
			s, ok := got[id]
			why, skipped := lightUnimplemented[id]
			switch {
			case ok && skipped:
				t.Errorf("%s is in the catalog for %s, but listed as not implemented (%s)", id, p.name, why)
			case !ok && !skipped:
				t.Errorf("%s (%s) is in the %s schematron, not in the catalog for %s", id, want[id], p.name, p.name)
			case ok && s != want[id]:
				t.Errorf("%s has the severity %s in the catalog, %s in the %s schematron", id, s, want[id], p.name)
			}
		}
		for _, id := range slices.Sorted(maps.Keys(got)) {
			if _, ok := want[id]; !ok && !lightAdditions[id] && byID(id).mask != mAny {
				t.Errorf("%s applies to %s in the catalog, but is not in the %s schematron", id, p.name, p.name)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(lightUnimplemented)) {
		if !seen[id] {
			t.Errorf("%s is listed as not implemented, but is in neither schematron", id)
		}
	}
}

// readAssertions reads the schematron name of FX_FACTURX_SCH and returns its
// path and the identifiers that keep accepts of its assertions and reports,
// with the severity of their flag. An assertion without identifier is an
// error; a report without one is a "not used" report, left out.
func readAssertions(t *testing.T, name string, keep func(id string) bool) (string, map[string]rules.Severity) {
	t.Helper()
	dir := os.Getenv("FX_FACTURX_SCH")
	if dir == "" {
		t.Skip("FX_FACTURX_SCH is not set")
	}
	file := filepath.Join(dir, name)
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
		if id == "" && n.Name == "assert" {
			t.Errorf("%s, line %d: assertion without identifier", file, n.Line)
		}
		if id == "" || !keep(id) {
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
	return file, want
}
