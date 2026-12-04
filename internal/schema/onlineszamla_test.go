package schema

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// oszInvoice is an example of invoice data of the NAV copied into package
// onlineszamla: a domestic invoice in euros, with the detailed addresses of
// the base namespace.
const oszInvoice = "../../onlineszamla/testdata/belfoldi-devizas-szamla.xml"

// checkOnlineSzamla parses data and runs CheckOnlineSzamla.
func checkOnlineSzamla(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckOnlineSzamla(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

// oszSamples returns the examples of the NAV copied into package
// onlineszamla.
func oszSamples(t testing.TB) []string {
	t.Helper()
	names, err := filepath.Glob("../../onlineszamla/testdata/*.xml")
	if err != nil || len(names) == 0 {
		t.Fatalf("no examples of invoice data: %v", err)
	}
	return names
}

func TestOnlineSzamlaTestdata(t *testing.T) {
	for _, name := range oszSamples(t) {
		if r := checkOnlineSzamla(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if OnlineSzamlaVersion() != "3.0" {
		t.Errorf("OnlineSzamlaVersion() = %q", OnlineSzamlaVersion())
	}
	checkOnlineSzamla(t, []byte(`<InvoiceData xmlns="http://schemas.nav.gov.hu/OSA/3.0/data"/>`))
	CheckOnlineSzamla(&rules.Checker{Report: &rules.Report{}}, nil)
}

// oszSupplierAddress is the detailed address of the supplier of oszInvoice,
// with its indentation.
const oszSupplierAddress = "\t\t\t\t\t\t<base:detailedAddress>\n" +
	"\t\t\t\t\t\t\t<base:countryCode>HU</base:countryCode>\n" +
	"\t\t\t\t\t\t\t<base:postalCode>1234</base:postalCode>\n" +
	"\t\t\t\t\t\t\t<base:city>Budapest</base:city>\n" +
	"\t\t\t\t\t\t\t<base:streetName>Hármas</base:streetName>\n" +
	"\t\t\t\t\t\t\t<base:publicPlaceCategory>utca</base:publicPlaceCategory>\n" +
	"\t\t\t\t\t\t\t<base:number>1</base:number>\n" +
	"\t\t\t\t\t\t</base:detailedAddress>"

// oszMutations are edits of oszInvoice that check each kind of finding and
// the constructs of the Online Számla schemas: the exclusive lower bound of
// the exchange rate, the totalDigits of an integer type, the boolean
// element with a fixed value, the elements of the base namespace and the
// choice of the address.
var oszMutations = []struct {
	name, old, new string
	rule, msg      string // rule "" = valid
}{
	{name: "zero exchange rate", old: "<exchangeRate>310.00</exchangeRate>", new: "<exchangeRate>0</exchangeRate>", rule: RuleType, msg: "is not greater than 0, the exclusive minimum of data:ExchangeRateType"},
	{name: "negative exchange rate", old: "<exchangeRate>310.00</exchangeRate>", new: "<exchangeRate>-310</exchangeRate>", rule: RuleType, msg: "exclusive minimum"},
	{name: "six decimals in the exchange rate", old: "<exchangeRate>310.00</exchangeRate>", new: "<exchangeRate>310.123456</exchangeRate>"},
	{name: "seven decimals in the exchange rate", old: "<exchangeRate>310.00</exchangeRate>", new: "<exchangeRate>310.1234567</exchangeRate>", rule: RuleType, msg: "has more than 6 fraction digits, the maximum of data:ExchangeRateType"},
	{name: "three decimals in an amount", old: "<lineNetAmount>3000.00</lineNetAmount>", new: "<lineNetAmount>3000.001</lineNetAmount>", rule: RuleType, msg: "has more than 2 fraction digits"},
	{name: "zero line number", old: "<lineNumber>1</lineNumber>", new: "<lineNumber>0</lineNumber>", rule: RuleType, msg: "is less than 1, the minimum of base:LineNumberType"},
	{name: "line number of 21 digits", old: "<lineNumber>1</lineNumber>", new: "<lineNumber>123456789012345678901</lineNumber>", rule: RuleType, msg: "has more than 20 digits, the maximum of base:LineNumberType"},
	{name: "decimal line number", old: "<lineNumber>1</lineNumber>", new: "<lineNumber>1.5</lineNumber>", rule: RuleType},
	{name: "reverse charge", old: "<vatPercentage>0.05</vatPercentage>\n\t\t\t\t\t\t</lineVatRate>", new: "<vatDomesticReverseCharge>true</vatDomesticReverseCharge></lineVatRate>"},
	{name: "reverse charge as 1", old: "<vatPercentage>0.05</vatPercentage>\n\t\t\t\t\t\t</lineVatRate>", new: "<vatDomesticReverseCharge>1</vatDomesticReverseCharge></lineVatRate>", rule: RuleType, msg: `value "1" is not an allowed value (true)`},
	{name: "empty reverse charge", old: "<vatPercentage>0.05</vatPercentage>\n\t\t\t\t\t\t</lineVatRate>", new: "<vatDomesticReverseCharge/></lineVatRate>"},
	{name: "reverse charge false", old: "<vatPercentage>0.05</vatPercentage>\n\t\t\t\t\t\t</lineVatRate>", new: "<vatDomesticReverseCharge>false</vatDomesticReverseCharge></lineVatRate>", rule: RuleType, msg: `value "false" is not an allowed value (true)`},
	{name: "rate above 1", old: "<vatPercentage>0.05</vatPercentage>", new: "<vatPercentage>5</vatPercentage>", rule: RuleType, msg: "the maximum of"},
	{name: "issue date before 2010", old: "<invoiceIssueDate>2021-05-15</invoiceIssueDate>", new: "<invoiceIssueDate>2009-12-31</invoiceIssueDate>", rule: RuleType, msg: "is less than 2010-01-01"},
	{name: "unknown category", old: "<invoiceCategory>NORMAL</invoiceCategory>", new: "<invoiceCategory>STANDARD</invoiceCategory>", rule: RuleType, msg: "is not an allowed value"},
	{name: "bad taxpayer identifier", old: "<base:taxpayerId>99999999</base:taxpayerId>", new: "<base:taxpayerId>9999999A</base:taxpayerId>", rule: RuleType, msg: "does not match the pattern"},
	{name: "missing issue date", old: "<invoiceIssueDate>2021-05-15</invoiceIssueDate>", rule: RuleMissing, msg: "invoiceIssueDate is missing in InvoiceData"},
	{name: "unknown element", old: "<supplierName>", new: "<extra/><supplierName>", rule: RuleUnexpected, msg: "extra is not allowed in supplierInfo"},
	{name: "city without the base namespace", old: "<base:city>Budapest</base:city>", new: "<city>Budapest</city>", rule: RuleNamespace, msg: `city is in namespace "http://schemas.nav.gov.hu/OSA/3.0/data", expected "http://schemas.nav.gov.hu/OSA/3.0/base"`},
	{name: "simple address", old: "<supplierAddress>\n" + oszSupplierAddress, new: "<supplierAddress><base:simpleAddress><base:countryCode>HU</base:countryCode><base:postalCode>1234</base:postalCode><base:city>Budapest</base:city><base:additionalAddressDetail>Hármas utca 1</base:additionalAddressDetail></base:simpleAddress>"},
	{name: "two addresses", old: "<supplierAddress>", new: "<supplierAddress><base:simpleAddress><base:countryCode>HU</base:countryCode><base:postalCode>1234</base:postalCode><base:city>Budapest</base:city><base:additionalAddressDetail>Hármas utca 1</base:additionalAddressDetail></base:simpleAddress>", rule: RuleCount, msg: "only 1 of simpleAddress or detailedAddress allowed in supplierAddress"},
	{name: "postal code of two characters", old: "<base:postalCode>1234</base:postalCode>", new: "<base:postalCode>12</base:postalCode>", rule: RuleType, msg: "has a length out of the bounds"},
	{name: "postal code ending with a hyphen", old: "<base:postalCode>1234</base:postalCode>", new: "<base:postalCode>123-</base:postalCode>", rule: RuleType, msg: "does not match the pattern"},
}

func TestOnlineSzamlaMutations(t *testing.T) {
	src := readFile(t, oszInvoice)
	for _, c := range oszMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkOnlineSzamla(t, replace(t, src, c.old, c.new))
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

func TestOnlineSzamlaRoot(t *testing.T) {
	for _, data := range []string{
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		`<InvoiceData xmlns="http://schemas.nav.gov.hu/OSA/2.0/data"/>`,
		`<InvoiceAnnulment xmlns="http://schemas.nav.gov.hu/OSA/3.0/annul"/>`,
	} {
		r := checkOnlineSzamla(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
}

// oszWrapper imports the three schemas of Online Számla with their
// locations: invoiceData.xsd and invoiceBase.xsd import the others by
// namespace only, as the XML catalog of the NAV resolves them, which
// libxml2 does once the namespaces are imported.
const oszWrapper = `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:zerechnung:wrapper">
  <xs:import namespace="http://schemas.nav.gov.hu/NTCA/1.0/common" schemaLocation="common.xsd"/>
  <xs:import namespace="http://schemas.nav.gov.hu/OSA/3.0/base" schemaLocation="invoiceBase.xsd"/>
  <xs:import namespace="http://schemas.nav.gov.hu/OSA/3.0/data" schemaLocation="invoiceData.xsd"/>
</xs:schema>
`

// TestOnlineSzamlaXmllint compares CheckOnlineSzamla with xmllint on the
// examples and their mutations, against the schemas of the directory named
// by FX_ONLINESZAMLA_XSD.
func TestOnlineSzamlaXmllint(t *testing.T) {
	dir := os.Getenv("FX_ONLINESZAMLA_XSD")
	if dir == "" {
		t.Skip("FX_ONLINESZAMLA_XSD is not set")
	}
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		t.Fatal("FX_ONLINESZAMLA_XSD is set but xmllint is missing")
	}
	tmp := t.TempDir()
	for _, name := range []string{"invoiceData.xsd", "invoiceBase.xsd", "common.xsd"} {
		if err := os.WriteFile(filepath.Join(tmp, name), readFile(t, filepath.Join(dir, name)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	xsd := filepath.Join(tmp, "wrapper.xsd")
	if err := os.WriteFile(xsd, []byte(oszWrapper), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := map[string][]byte{}
	for _, name := range oszSamples(t) {
		docs[filepath.Base(name)] = readFile(t, name)
	}
	src := readFile(t, oszInvoice)
	for _, c := range oszMutations {
		docs[c.name] = replace(t, src, c.old, c.new)
	}
	var invalid int
	for name, data := range docs {
		path := filepath.Join(tmp, "invoice.xml")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", xsd, path).CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		// xmllint exits with 3 when the document is not valid, and with
		// another code on any other error.
		if err != nil && exit.ExitCode() != 3 {
			t.Fatalf("%s: xmllint: %v\n%s", name, err, out)
		}
		libxml := err == nil
		r := checkOnlineSzamla(t, data)
		if ours := len(r.Findings) == 0; ours != libxml {
			t.Errorf("%s: valid for xmllint %t, for CheckOnlineSzamla %t\nxmllint: %s\nCheckOnlineSzamla:\n%s", name, libxml, ours, out, r)
		}
		if !libxml {
			invalid++
		}
	}
	if invalid == 0 || invalid == len(docs) {
		t.Errorf("%d documents of %d invalid", invalid, len(docs))
	}
}
