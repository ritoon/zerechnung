package schema

import (
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The TEAPPSXML test documents of package teappsxml, encoded in ISO-8859-1:
// an invoice and a credit note.
const (
	teappsxmlInvoice    = "../../teappsxml/testdata/invoice.xml"
	teappsxmlCreditNote = "../../teappsxml/testdata/credit-note.xml"
)

// checkTEAPPSXML parses data and runs CheckTEAPPSXML.
func checkTEAPPSXML(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckTEAPPSXML(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

func TestTEAPPSXMLTestdata(t *testing.T) {
	for _, name := range []string{teappsxmlInvoice, teappsxmlCreditNote} {
		if r := checkTEAPPSXML(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if TEAPPSXMLVersion() != "3.0" {
		t.Errorf("TEAPPSXMLVersion() = %q", TEAPPSXMLVersion())
	}
}

// teappsxmlMutations are edits of the test invoice that check each kind of
// finding, and the constructs of the TEAPPSXML schema: the amounts, of
// mixed content without child element, whose text is a string; the
// element without type (PAYMENT_CONTROL), whose content is not checked;
// the choice of a single element (INVOICES), optional; the patterns and
// enumerations of the simple types.
var teappsxmlMutations = []struct {
	name, old, new string
	rule, msg      string // rule "" = valid
}{
	{name: "amount text not checked", old: ">900.00<", new: ">9OO,00<"},
	{name: "untyped element", old: "<HEADER>", new: `<CONTROL><PAYMENT_CONTROL a="1"><ANY>x</ANY></PAYMENT_CONTROL></CONTROL><HEADER>`},
	{name: "batch without invoices", old: "<INVOICES>", new: "</CONTENT_FRAME><CONTENT_FRAME><CF_CODE>CF01</CF_CODE><NET_SERVICE_ID>1</NET_SERVICE_ID>" +
		"<BLOCK_ID>2</BLOCK_ID><TIMESTAMP>3</TIMESTAMP><BLOCK_RULES><TRANSACTION_TYPE>00</TRANSACTION_TYPE><BLOCK_ACTION>00</BLOCK_ACTION>" +
		"<BLOCK_FORMAT>TEAPPSXML</BLOCK_FORMAT></BLOCK_RULES><INVOICES>"},
	{name: "two accounts", old: "</BANKS>", new: "</BANKS><BANKS><IBAN_ACCOUNT_NUMBER>FI4950009420028730</IBAN_ACCOUNT_NUMBER></BANKS>"},
	{name: "credit type", old: `<INVOICE_TYPE UNTDID_CODE="380">00<`, new: `<INVOICE_TYPE UNTDID_CODE="381">01<`},
	{name: "unknown type", old: `<INVOICE_TYPE UNTDID_CODE="380">00<`, new: `<INVOICE_TYPE UNTDID_CODE="380">10<`, rule: RuleType, msg: `value "10" does not match the pattern`},
	{name: "unknown sign", old: `<AMOUNT SIGN="+" VAT="EXCLUDED">900.00<`, new: `<AMOUNT SIGN="±" VAT="EXCLUDED">900.00<`, rule: RuleType, msg: "attribute SIGN of AMOUNT"},
	{name: "six decimals in a quantity", old: `>3.5<`, new: `>3.123456<`, rule: RuleType, msg: "CHARGED"},
	{name: "long name", old: "<CUSTOMER_NAME>Asiakas Kuljetus Ab<", new: "<CUSTOMER_NAME>" + strings.Repeat("Ä", 81) + "<", rule: RuleType, msg: "length"},
	{name: "missing number", old: "<INVOICE_ID>2026-0412</INVOICE_ID>", rule: RuleMissing, msg: "INVOICE_ID is missing"},
	{name: "missing account", old: "<BANKS>\n            <SWIFT_CODE>NDEAFIHH</SWIFT_CODE>\n            <IBAN_ACCOUNT_NUMBER>FI2112345600000785</IBAN_ACCOUNT_NUMBER>\n          </BANKS>",
		rule: RuleMissing, msg: "BANKS is missing"},
	{name: "subject before specification", old: "<SPECIFICATION_ID>urn:cen.eu:en16931:2017</SPECIFICATION_ID>\n          <SUBJECT>LASKU</SUBJECT>",
		new: "<SUBJECT>LASKU</SUBJECT><SPECIFICATION_ID>urn:cen.eu:en16931:2017</SPECIFICATION_ID>", rule: RuleOrder, msg: "SPECIFICATION_ID is not allowed at this position"},
	{name: "unknown element", old: "<INVOICE_ID>", new: "<EXTRA/><INVOICE_ID>", rule: RuleUnexpected, msg: "EXTRA is not allowed in HEADER"},
	{name: "element in a namespace", old: "<INVOICE_ID>", new: `<INVOICE_ID xmlns="urn:example">`, rule: RuleNamespace, msg: "INVOICE_ID"},
}

func TestTEAPPSXMLMutations(t *testing.T) {
	for _, c := range teappsxmlMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkTEAPPSXML(t, replace(t, readFile(t, teappsxmlInvoice), c.old, c.new))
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

func TestTEAPPSXMLRoot(t *testing.T) {
	for _, data := range []string{
		`<Finvoice Version="3.0"/>`,
		`<INVOICE_CENTER xmlns="urn:example"/>`,
	} {
		r := checkTEAPPSXML(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
}
