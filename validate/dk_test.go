package validate

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules/dk"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The OIOUBL documents of internal/rules/dk, written for its tests: an
// invoice, one with the optional parts of the document, one in euros with
// exchange rates and a detailed line, and the credit notes of each.
var oioublDocuments = []string{
	"../internal/rules/dk/testdata/oioubl-invoice.xml",
	"../internal/rules/dk/testdata/oioubl-invoice-full.xml",
	"../internal/rules/dk/testdata/oioubl-invoice-eur.xml",
	"../internal/rules/dk/testdata/oioubl-creditnote.xml",
	"../internal/rules/dk/testdata/oioubl-creditnote-full.xml",
	"../internal/rules/dk/testdata/oioubl-creditnote-eur.xml",
}

// TestOIOUBL checks the OIOUBL documents of internal/rules/dk, valid
// against the UBL 2.1 schema and the OIOUBL schematron, with any rule sets
// or options: no finding, the rules of EN 16931 and the national rules do
// not apply, nor the French rules of the platform mode.
func TestOIOUBL(t *testing.T) {
	for _, file := range oioublDocuments {
		doc := []byte(readXML(t, file))
		for _, opts := range []*Options{nil, {Auto: true}, {Platform: true}, {Rules: ^RuleSet(0)}, {Rules: Schema}, {Rules: EN16931}} {
			if r := XML(doc, opts); len(r.Findings) > 0 {
				t.Errorf("%s (%+v):\n%s", file, opts, r)
			}
		}
	}
}

// TestParseOIOUBL reads the OIOUBL documents as ubl.Parse does, with
// their Danish meaning: the total of the taxes (cbc:TaxExclusiveAmount) is
// the VAT amount (BT-110), not the amount without VAT (BT-109), which is
// the sum of the line net amounts minus the allowances plus the charges.
func TestParseOIOUBL(t *testing.T) {
	for _, file := range oioublDocuments {
		inv, r, err := Parse([]byte(readXML(t, file)), nil)
		if err != nil || len(r.Findings) > 0 {
			t.Fatalf("%s: %v\n%s", file, err, r)
		}
		tot := inv.Totals
		if !tot.TaxBasisTotal.Equal(tot.LineTotal.Sub(tot.AllowanceTotal).Add(tot.ChargeTotal)) ||
			!tot.GrandTotal.Equal(tot.TaxBasisTotal.Add(tot.TaxTotal)) {
			t.Errorf("%s: BT-109 %s, BT-110 %s, BT-112 %s", file, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal)
		}
	}
	inv, _, _ := Parse([]byte(readXML(t, oioublDocuments[0])), nil)
	if tot := inv.Totals; tot.TaxBasisTotal.String() != "1400.00" || tot.TaxTotal.String() != "200.00" || inv.VATBreakdown[1].CategoryCode != "Z" {
		t.Errorf("BT-109 %s, BT-110 %s, BT-118 %q", tot.TaxBasisTotal, tot.TaxTotal, inv.VATBreakdown[1].CategoryCode)
	}
}

// TestOIOUBLFindings checks the source of the findings on an OIOUBL
// document: the UBL 2.1 schema in the Schema rule set, the OIOUBL
// schematron whatever the rule sets.
func TestOIOUBLFindings(t *testing.T) {
	for _, c := range []struct {
		file     int
		old, new string
		opts     *Options
		rule     string
		severity Severity
		source   string
	}{
		// F-LIB001: the UBL version is 2.0 or 2.1, whatever the rule sets.
		{0, "<cbc:UBLVersionID>2.1</cbc:UBLVersionID>", "<cbc:UBLVersionID>2.2</cbc:UBLVersionID>", nil, "F-LIB001", Error, SourceDK},
		{0, "<cbc:UBLVersionID>2.1</cbc:UBLVersionID>", "<cbc:UBLVersionID>2.2</cbc:UBLVersionID>", &Options{Rules: EN16931}, "F-LIB001", Error, SourceDK},
		{3, "<cbc:UBLVersionID>2.1</cbc:UBLVersionID>", "<cbc:UBLVersionID>2.2</cbc:UBLVersionID>", nil, "F-LIB001", Error, SourceDK},
		// W-LIB223: two descriptions of the item in the same language warn.
		{1, "<cbc:Description>Kuglepenne, blå, æske med 10</cbc:Description>", "<cbc:Description languageID=\"da\">Kuglepenne, blå</cbc:Description><cbc:Description languageID=\"da\">Æske med 10</cbc:Description>", nil, "W-LIB223", Warning, SourceDK},
		// An element that the UBL 2.1 schema does not admit there, in the
		// Schema rule set only.
		{0, "<cbc:CopyIndicator>false</cbc:CopyIndicator>", "<cbc:CopyIndicator>false</cbc:CopyIndicator><cbc:Unknown>1</cbc:Unknown>", &Options{Rules: Schema}, "XSD-UNEXPECTED", Error, SourceSyntax},
	} {
		doc := readXML(t, oioublDocuments[c.file])
		if !strings.Contains(doc, c.old) {
			t.Fatalf("%q not found", c.old)
		}
		r := XML([]byte(strings.Replace(doc, c.old, c.new, 1)), c.opts)
		if len(r.Findings) != 1 || r.Findings[0].Rule != c.rule || r.Findings[0].Severity != c.severity || r.Findings[0].Source != c.source {
			t.Errorf("%q → %q (%+v): want %s\n%s", c.old, c.new, c.opts, c.rule, r)
		}
	}
}

// TestCatalogDenmark checks that the Denmark rule set lists the rules of
// the OIOUBL schematron once each.
func TestCatalogDenmark(t *testing.T) {
	ids := map[string]int{}
	for _, r := range Catalog(Denmark) {
		ids[r.ID]++
	}
	for id, n := range ids {
		if n != 1 {
			t.Errorf("Catalog(Denmark) lists %s %d times", id, n)
		}
	}
	for _, id := range []string{"F-INV001", "F-CRN001", "F-LIB001", "W-LIB223", "OIOUBL-Common-GP009"} {
		if ids[id] != 1 {
			t.Errorf("Catalog(Denmark) lacks %s", id)
		}
	}
	if len(ids) != 603 {
		t.Errorf("Catalog(Denmark): %d rules, want 603", len(ids))
	}
	// No other rule set lists a rule of OIOUBL.
	for _, r := range Catalog(^RuleSet(0) &^ Denmark) {
		if ids[r.ID] > 0 {
			t.Errorf("%s is listed by another rule set", r.ID)
		}
	}
}

// TestOIOUBLExamples checks the examples of invoices and credit notes of
// the archive of the OIOUBL schematron (FX_DK, conformance/fetch.sh; not
// copied into the repository, as their terms of use are not stated),
// which the stylesheets of the schematron run by Saxon-HE accept: no
// finding of the schematron, nor of the UBL 2.1 schema.
func TestOIOUBLExamples(t *testing.T) {
	name := os.Getenv("FX_DK")
	if name == "" {
		t.Skip("FX_DK not set (conformance/fetch.sh)")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if path.Dir(f.Name) != "Eksempelfiler" || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		root, err := xmltree.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if !dk.IsOIOUBL(root) {
			continue // the reminder, the statement, the application response…
		}
		r := XML(data, nil)
		if len(r.Findings) == 0 {
			n++
			continue
		}
		t.Errorf("%s:\n%s", f.Name, r)
	}
	if n != 5 {
		t.Errorf("%d OIOUBL examples without finding, want 5", n)
	}
}
