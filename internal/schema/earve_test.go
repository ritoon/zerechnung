package schema

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The e-arve test files of package earve: an invoice and a credit note of
// version 1.2.EN.
const (
	eArveInvoice    = "../../earve/testdata/invoice.xml"
	eArveCreditNote = "../../earve/testdata/credit-note.xml"
)

// checkEArve parses data and runs CheckEArve.
func checkEArve(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckEArve(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

func TestEArveTestdata(t *testing.T) {
	for _, name := range []string{eArveInvoice, eArveCreditNote} {
		if r := checkEArve(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if EArveVersion() != "1.2.EN" {
		t.Errorf("EArveVersion() = %q", EArveVersion())
	}
}

// eArveMutations are edits of the test invoice that check each kind of
// finding, and the constructs of the e-arve schema: the alternatives of a
// choice that share their first element (PaymentInfo), the patterns of a
// restriction, which are alternatives (YesNoType, the type of an invoice,
// addCode), and the wildcard of the extension records (CustomContent),
// whose content is not checked.
var eArveMutations = []struct {
	name, old, new string
	rule, msg      string // rule "" = valid
}{
	{name: "payment reference alone", old: "<PaymentDescription>Arve 2026-0042</PaymentDescription>"},
	{name: "payment description alone", old: "<PaymentRefId>20260042</PaymentRefId>"},
	{name: "no payment reference nor description", old: "<PaymentRefId>20260042</PaymentRefId>\n      <PaymentDescription>Arve 2026-0042</PaymentDescription>",
		rule: RuleMissing, msg: "PaymentDescription is missing"},
	{name: "description before reference", old: "<PaymentRefId>20260042</PaymentRefId>\n      <PaymentDescription>Arve 2026-0042</PaymentDescription>",
		new: "<PaymentDescription>Arve 2026-0042</PaymentDescription><PaymentRefId>20260042</PaymentRefId>", rule: RuleOrder, msg: "PaymentRefId is not allowed at this position"},
	{name: "second pattern", old: "<Payable>YES</Payable>", new: "<Payable>NO</Payable>"},
	{name: "no pattern", old: "<Payable>YES</Payable>", new: "<Payable>MAYBE</Payable>", rule: RuleType, msg: `value "MAYBE" does not match the pattern`},
	{name: "credit note", old: `<Type type="DEB">`, new: `<Type type="CRE">`},
	{name: "unknown type", old: `<Type type="DEB">`, new: `<Type type="INV">`, rule: RuleType, msg: `attribute type of Type: value "INV" does not match the pattern`},
	{name: "allowance", old: `<Addition addCode="CHR">`, new: `<Addition addCode="DSC">`},
	{name: "any content", old: "<VATEN>\n              <CategoryCode>S</CategoryCode>\n            </VATEN>", new: `<x:Other xmlns:x="urn:example" a="1"><Anything/></x:Other>`},
	{name: "two contents", old: "</VATEN>", new: "</VATEN><VATEN/>", rule: RuleCount, msg: "CustomContent holds only one element"},
	{name: "no information content", old: "<InformationContent>Additional VAT information for EN invoice.</InformationContent>", rule: RuleMissing, msg: "InformationContent is missing"},
	{name: "five decimals in a price", old: "<ItemPrice>120.00</ItemPrice>", new: "<ItemPrice>120.00001</ItemPrice>", rule: RuleType, msg: "Decimal4FractionDigitsType"},
	{name: "missing number", old: "<InvoiceNumber>2026-0042</InvoiceNumber>", rule: RuleMissing, msg: "InvoiceNumber is missing"},
	{name: "unknown element", old: "<InvoiceNumber>", new: "<Extra/><InvoiceNumber>", rule: RuleUnexpected, msg: "Extra is not allowed in InvoiceInformation"},
}

func TestEArveMutations(t *testing.T) {
	for _, c := range eArveMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkEArve(t, replace(t, readFile(t, eArveInvoice), c.old, c.new))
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

func TestEArveRoot(t *testing.T) {
	for _, data := range []string{
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		`<E_Invoice xmlns="urn:example"/>`,
	} {
		r := checkEArve(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
}

// TestEArveOfficialSamples checks the examples of ITL (EE_einvoice_1.2.zip,
// in the directory named by FX_EARVE), of version 1.2, against the schema
// 1.2.EN, which accepts them.
func TestEArveOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_EARVE")
	if dir == "" {
		t.Skip("FX_EARVE not set")
	}
	zr, err := zip.OpenReader(filepath.Join(dir, "EE_einvoice_1.2.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		n++
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r := checkEArve(t, data); len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", f.Name, r)
		}
	}
	if n < 2 {
		t.Errorf("%d examples", n)
	}
}
