package schema

import (
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The ebInterface test documents of package ebinterface: an invoice of
// version 6.1 and a credit memo of version 4.3, whose attributes are
// qualified.
const (
	ebInvoice61 = "../../ebinterface/testdata/invoice.xml"
	ebInvoice43 = "../../ebinterface/testdata/invoice-4p3.xml"
)

// checkEbInterface parses data and runs CheckEbInterface.
func checkEbInterface(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckEbInterface(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

func TestEbInterfaceTestdata(t *testing.T) {
	for _, name := range []string{ebInvoice61, ebInvoice43} {
		if r := checkEbInterface(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if EbInterfaceVersion() != "6.1" {
		t.Errorf("EbInterfaceVersion() = %q", EbInterfaceVersion())
	}
	want := map[string]string{
		"http://www.ebinterface.at/schema/4p3/": "4.3",
		"http://www.ebinterface.at/schema/5p0/": "5.0",
		"http://www.ebinterface.at/schema/6p0/": "6.0",
		"http://www.ebinterface.at/schema/6p1/": "6.1",
	}
	got := EbInterfaceVersions()
	if len(got) != len(want) {
		t.Errorf("EbInterfaceVersions() = %v", got)
	}
	for ns, v := range want {
		if got[ns] != v {
			t.Errorf("EbInterfaceVersions()[%s] = %q, want %q", ns, got[ns], v)
		}
	}
}

// ebMutations are edits of the test documents that check each kind of
// finding, and the constructs that the ebInterface schemas add: the
// fractionDigits and totalDigits facets, the qualified attributes of
// version 4.3, the signature and the extensions of that version, not
// checked.
var ebMutations = []struct {
	name, file, old, new string
	rule, msg            string // rule "" = valid
}{
	{name: "three decimals", file: ebInvoice61, old: "<Amount>40.00</Amount>", new: "<Amount>40.001</Amount>", rule: RuleType, msg: "has more than 2 fraction digits, the maximum of eb61:Decimal2Type"},
	{name: "trailing zeros", file: ebInvoice61, old: "<Amount>40.00</Amount>", new: "<Amount>40.0000</Amount>"},
	{name: "five decimals in a price", file: ebInvoice61, old: "<UnitPrice>60.00</UnitPrice>", new: "<UnitPrice>60.00001</UnitPrice>", rule: RuleType, msg: "has more than 4 fraction digits"},
	{name: "exchange rate", file: ebInvoice61, old: "  <Delivery>\n", new: "  <CurrencyExchangeInformation><Currency>USD</Currency><ExchangeRate>123456789.12345678</ExchangeRate></CurrencyExchangeInformation>\n  <Delivery>\n"},
	{name: "exchange rate too long", file: ebInvoice61, old: "  <Delivery>\n", new: "  <CurrencyExchangeInformation><Currency>USD</Currency><ExchangeRate>1234567890.12345678</ExchangeRate></CurrencyExchangeInformation>\n  <Delivery>\n", rule: RuleType, msg: "has more than 17 digits, the maximum of eb61:ExchangeRateType"},
	{name: "unknown document type", file: ebInvoice61, old: `DocumentType="Invoice"`, new: `DocumentType="Rechnung"`, rule: RuleType, msg: `attribute DocumentType of Invoice: value "Rechnung" is not an allowed value`},
	{name: "no generating system", file: ebInvoice61, old: ` GeneratingSystem="Handgeschrieben"`, rule: RuleAttributeMissing, msg: "attribute GeneratingSystem is required"},
	{name: "missing number", file: ebInvoice61, old: "<InvoiceNumber>2026-0118</InvoiceNumber>", rule: RuleMissing, msg: "InvoiceNumber is missing"},
	{name: "unknown element", file: ebInvoice61, old: "<InvoiceRecipientsBillerID>", new: "<Extra/><InvoiceRecipientsBillerID>", rule: RuleUnexpected, msg: "Extra is not allowed in Biller"},
	{name: "below the line item", file: ebInvoice61, old: "  </Details>\n", new: "<BelowTheLineItem><Description>Gebühr</Description><LineItemAmount>15.00</LineItemAmount></BelowTheLineItem></Details>\n"},
	{name: "below the line item in 6.0", file: ebInvoice61, old: "  </Details>\n", new: "<BelowTheLineItem><Description>Gebühr</Description><LineItemAmount>15.00</LineItemAmount></BelowTheLineItem></Details>\n" + "<!--6.0-->", rule: RuleUnexpected, msg: "BelowTheLineItem is not allowed"},
	{name: "unqualified attribute in 4.3", file: ebInvoice43, old: `eb:GeneratingSystem=`, new: `GeneratingSystem=`, rule: RuleAttribute, msg: `attribute GeneratingSystem of eb:Invoice shall be qualified with namespace "http://www.ebinterface.at/schema/4p3/"`},
	{name: "signature in 4.3", file: ebInvoice43, old: "  <eb:InvoiceNumber>GS-2026-07",
		new: `<dsig:Signature xmlns:dsig="http://www.w3.org/2000/09/xmldsig#"><dsig:Unknown/></dsig:Signature><eb:InvoiceNumber>GS-2026-07`},
	{name: "extension in 4.3", file: ebInvoice43, old: "</eb:PaymentMethod>",
		new: `<ext:PaymentMethodExtension xmlns:ext="http://www.ebinterface.at/schema/4p3/extensions/ext"><x/></ext:PaymentMethodExtension></eb:PaymentMethod>`},
	{name: "rate with three decimals in 4.3", file: ebInvoice43, old: "<eb:VATRate>20</eb:VATRate>", new: "<eb:VATRate>20.125</eb:VATRate>", rule: RuleType, msg: "fraction digits"},
}

func TestEbInterfaceMutations(t *testing.T) {
	for _, c := range ebMutations {
		t.Run(c.name, func(t *testing.T) {
			data := replace(t, readFile(t, c.file), c.old, c.new)
			if strings.Contains(c.new, "<!--6.0-->") {
				data = replace(t, data, "http://www.ebinterface.at/schema/6p1/", "http://www.ebinterface.at/schema/6p0/")
			}
			r := checkEbInterface(t, data)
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

func TestEbInterfaceRoot(t *testing.T) {
	for _, data := range []string{
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		`<Invoice xmlns="http://www.ebinterface.at/schema/7p0/"/>`,
	} {
		r := checkEbInterface(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
}
