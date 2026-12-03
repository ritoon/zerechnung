package schema

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The Finvoice test documents of package finvoice: an invoice and a credit
// note of version 3.0, and the invoice in version 2.01.
const (
	fvInvoice30  = "../../finvoice/testdata/invoice.xml"
	fvCredit30   = "../../finvoice/testdata/credit-note.xml"
	fvInvoice201 = "../../finvoice/testdata/invoice-201.xml"
)

// checkFinvoice parses data and runs CheckFinvoice.
func checkFinvoice(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckFinvoice(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

func TestFinvoiceTestdata(t *testing.T) {
	for _, name := range []string{fvInvoice30, fvCredit30, fvInvoice201} {
		if r := checkFinvoice(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if got := FinvoiceVersions(); !slices.Equal(got, []string{"3.0", "2.01"}) {
		t.Errorf("FinvoiceVersions() = %v", got)
	}
}

// fvRow is the first row of the 3.0 invoice.
const fvRow = `  <InvoiceRow>
    <ArticleIdentifier>LIS-100</ArticleIdentifier>
    <ArticleName>Ohjelmistolisenssi, vuosi</ArticleName>
    <InvoicedQuantity QuantityUnitCodeUN="C62">2</InvoicedQuantity>
`

// fvMutations are edits of the test documents that check each kind of
// finding, and the constructs that the Finvoice schemas bring: the choice
// of InvoiceRow between the elements of a row and sub-rows, the content of
// ExternalSpecificationDetails, not checked, the length facets of the
// restricted quantities, the patterns of the amounts and the schema of each
// version.
var fvMutations = []struct {
	name, file, old, new string
	rule, msg            string // rule "" = valid
}{
	{name: "decimal point", file: fvInvoice30, old: ">1445,76<", new: ">1445.76<", rule: RuleType, msg: "does not match the pattern"},
	{name: "six decimals", file: fvInvoice30, old: ">1445,76<", new: ">1445,761234<", rule: RuleType, msg: "does not match the pattern"},
	{name: "five decimals", file: fvInvoice30, old: ">1445,76<", new: ">1445,76000<"},
	{name: "quantity too long", file: fvInvoice30, old: `QuantityUnitCodeUN="C62">2<`, new: `QuantityUnitCodeUN="C62">123456789012345<`, rule: RuleType, msg: "length"},
	{name: "quantity of fourteen characters", file: fvInvoice30, old: `QuantityUnitCodeUN="C62">2<`, new: `QuantityUnitCodeUN="C62">12345678901234<`},
	{name: "unknown origin", file: fvInvoice30, old: "<OriginCode>Original<", new: "<OriginCode>Draft<", rule: RuleType, msg: "OriginCode"},
	{name: "missing number", file: fvInvoice30, old: "<InvoiceNumber>2026-0412</InvoiceNumber>", rule: RuleMissing, msg: "InvoiceNumber is missing"},
	{name: "missing date of payment", file: fvCredit30, old: "      <EpiDateOptionDate Format=\"CCYYMMDD\">20261210</EpiDateOptionDate>\n", rule: RuleMissing, msg: "EpiDateOptionDate is missing"},
	{name: "unknown element", file: fvInvoice30, old: "<InvoiceTypeCode>", new: "<Extra/><InvoiceTypeCode>", rule: RuleUnexpected, msg: "Extra is not allowed in InvoiceDetails"},
	{name: "sub-rows only", file: fvInvoice30, old: fvRow, new: "  <InvoiceRow>\n    <SubInvoiceRow><SubArticleName>Tuki</SubArticleName></SubInvoiceRow>\n" +
		"    <SubInvoiceRow><SubArticleName>Päivitykset</SubArticleName></SubInvoiceRow>\n  </InvoiceRow>\n" + fvRow},
	{name: "empty row", file: fvInvoice30, old: fvRow, new: "  <InvoiceRow/>\n" + fvRow},
	{name: "sub-row after the elements of a row", file: fvInvoice30, old: ">900,00</RowVatExcludedAmount>\n",
		new: ">900,00</RowVatExcludedAmount>\n    <SubInvoiceRow><SubArticleName>Tuki</SubArticleName></SubInvoiceRow>\n", rule: RuleUnexpected, msg: "SubInvoiceRow"},
	{name: "external specification", file: fvInvoice30, old: "  <EpiDetails>",
		new: `<SpecificationDetails><ExternalSpecificationDetails><x:Any xmlns:x="urn:example"><x:Free a="1"/></x:Any></ExternalSpecificationDetails></SpecificationDetails><EpiDetails>`},
	{name: "time stamp of version 2.01", file: fvInvoice30, old: "09:30:00+02:00<", new: "09:30:00+02<", rule: RuleType, msg: "xs:dateTime"},
	{name: "free time stamp in 2.01", file: fvInvoice201, old: "09:30:00+02<", new: "klo 9.30<"},
	{name: "element of version 3.0 in 2.01", file: fvInvoice201, old: "<OriginCode>", new: "<InvoiceTypeCodeUN>380</InvoiceTypeCodeUN><OriginCode>", rule: RuleUnexpected, msg: "InvoiceTypeCodeUN"},
	{name: "unknown version", file: fvInvoice30, old: `Version="3.0"`, new: `Version="4.0"`, rule: RuleType, msg: "Version"},
}

func TestFinvoiceMutations(t *testing.T) {
	for _, c := range fvMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkFinvoice(t, replace(t, readFile(t, c.file), c.old, c.new))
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

func TestFinvoiceRoot(t *testing.T) {
	for _, data := range []string{
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		`<Finvoice xmlns="urn:example" Version="3.0"/>`,
	} {
		r := checkFinvoice(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
}
