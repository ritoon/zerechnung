package schema

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The UBL-TR test invoices of package ubltr, written by ubltr.Marshal with
// the UBL extension that receives the signature left empty.
var ubltrInvoices = []string{
	"../../ubltr/testdata/ticari.xml",
	"../../ubltr/testdata/tevkifat.xml",
	"../../ubltr/testdata/ihracat.xml",
}

const ubltrEmptyExtension = "<ext:ExtensionContent></ext:ExtensionContent>"

// checkUBLTR parses data and runs CheckUBLTR.
func checkUBLTR(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckUBLTR(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

// signedUBLTR reads a test invoice and puts an element in the UBL
// extension, in place of the XML signature that the schema requires there.
func signedUBLTR(t testing.TB, name string) []byte {
	t.Helper()
	return replace(t, readFile(t, name), ubltrEmptyExtension, `<ext:ExtensionContent><ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"/></ext:ExtensionContent>`)
}

func TestUBLTRTestdata(t *testing.T) {
	for _, name := range ubltrInvoices {
		if r := checkUBLTR(t, signedUBLTR(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
		// Unsigned, the empty extension is reported, and only it.
		r := checkUBLTR(t, readFile(t, name))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleMissing || !strings.Contains(r.Findings[0].Path, "ext:ExtensionContent") {
			t.Errorf("%s: unsigned:\n%s", name, r)
		}
	}
	if UBLTRVersion() != "1.2.1" {
		t.Errorf("UBLTRVersion() = %q", UBLTRVersion())
	}
}

// ubltrMutations are edits of the commercial test invoice that check the
// restrictions of UBL-TR on UBL 2.1: elements required (the UUID, the
// scenario, the copy indicator, the time of issue being optional), elements
// of UBL 2.1 that UBL-TR drops (the buyer reference, the payee), the
// cardinalities it reduces, and the types it keeps.
var ubltrMutations = []struct {
	name, old, new string
	rule, msg      string // rule "" = valid
}{
	{name: "no time of issue", old: "<cbc:IssueTime>10:15:00</cbc:IssueTime>\n"},
	{name: "missing UUID", old: "<cbc:UUID>105C5F3D-3D11-5E16-A4B3-DA6E622A4577</cbc:UUID>", rule: RuleMissing, msg: "UUID"},
	{name: "missing scenario", old: "<cbc:ProfileID>TICARIFATURA</cbc:ProfileID>", rule: RuleMissing, msg: "ProfileID"},
	{name: "missing copy indicator", old: "<cbc:CopyIndicator>false</cbc:CopyIndicator>", rule: RuleMissing, msg: "CopyIndicator"},
	{name: "buyer reference", old: "<cbc:LineCountNumeric>", new: "<cbc:BuyerReference>B-1</cbc:BuyerReference><cbc:LineCountNumeric>", rule: RuleUnexpected, msg: "BuyerReference"},
	{name: "payee", old: "<cac:PaymentMeans>", new: "<cac:PayeeParty><cac:PartyName><cbc:Name>X</cbc:Name></cac:PartyName></cac:PayeeParty><cac:PaymentMeans>", rule: RuleUnexpected, msg: "PayeeParty"},
	{name: "copy indicator", old: "<cbc:CopyIndicator>false</cbc:CopyIndicator>", new: "<cbc:CopyIndicator>no</cbc:CopyIndicator>", rule: RuleType},
	{name: "amount", old: `<cbc:PayableAmount currencyID="TRY">24300.00<`, new: `<cbc:PayableAmount currencyID="TRY">24.300,00<`, rule: RuleType},
	{name: "missing currency", old: `<cbc:PayableAmount currencyID="TRY">`, new: `<cbc:PayableAmount>`, rule: RuleAttributeMissing},
	{name: "misplaced note", old: "<cbc:Note>", new: "<cbc:DocumentCurrencyCode>TRY</cbc:DocumentCurrencyCode><cbc:Note>", rule: RuleOrder},
	{name: "unknown element", old: "<cbc:LineCountNumeric>", new: "<cbc:Extra/><cbc:LineCountNumeric>", rule: RuleUnexpected, msg: "Extra"},
}

func TestUBLTRMutations(t *testing.T) {
	for _, c := range ubltrMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkUBLTR(t, replace(t, signedUBLTR(t, ubltrInvoices[0]), c.old, c.new))
			if c.rule == "" {
				if len(r.Findings) > 0 {
					t.Errorf("unexpected findings:\n%s", r)
				}
				return
			}
			for _, f := range r.Findings {
				if f.Rule == c.rule && strings.Contains(f.Message, c.msg) {
					return
				}
			}
			t.Errorf("no %s finding with %q:\n%s", c.rule, c.msg, r)
		})
	}
}

func TestUBLTRRoot(t *testing.T) {
	for _, data := range []string{
		`<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"/>`,
		`<Invoice xmlns="urn:eslog:2.00"/>`,
	} {
		r := checkUBLTR(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
	CheckUBLTR(&rules.Checker{Report: &rules.Report{}}, nil)
}

// TestUBLTRCatalog checks that the description of XSD-ROOT, which
// zerechnung rules prints, names UBL-TR.
func TestUBLTRCatalog(t *testing.T) {
	for _, ri := range Catalog {
		if ri.ID == RuleRoot && !strings.Contains(ri.Description, "UBL-TR") {
			t.Errorf("%s: %q does not name UBL-TR", ri.ID, ri.Description)
		}
	}
}

// TestUBLTROfficialSamples checks the examples of invoices of the UBL-TR
// package of the GİB (the archive named by FX_UBLTR) against the schema:
// all are valid but the two examples of the HKS, whose UBL extension is
// empty.
func TestUBLTROfficialSamples(t *testing.T) {
	name := os.Getenv("FX_UBLTR")
	if name == "" {
		t.Skip("FX_UBLTR not set")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if path.Dir(f.Name) != "UBLTR_1.2.1_Paketi/xml" || path.Ext(f.Name) != ".xml" {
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
		if root.Name != "Invoice" {
			continue // despatch advices, application responses
		}
		n++
		r := &rules.Report{}
		CheckUBLTR(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
		if strings.HasPrefix(path.Base(f.Name), "HKS-") {
			if len(r.Findings) != 1 || r.Findings[0].Rule != RuleMissing || !strings.Contains(r.Findings[0].Path, "ext:ExtensionContent") {
				t.Errorf("%s:\n%s", f.Name, r)
			}
		} else if len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", f.Name, r)
		}
	}
	if n != 28 {
		t.Errorf("%d invoices", n)
	}
}
