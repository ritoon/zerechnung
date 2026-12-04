package validate

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

const (
	teappsxmlInvoice    = "../teappsxml/testdata/invoice.xml"     // TEAPPSXML 3.0, invoice of a software company
	teappsxmlCreditNote = "../teappsxml/testdata/credit-note.xml" // TEAPPSXML 3.0, credit note of one of its lines
)

// TestTEAPPSXML checks valid TEAPPSXML documents: whatever the rule sets,
// only the warning TX-02 is reported.
func TestTEAPPSXML(t *testing.T) {
	for _, name := range []string{teappsxmlInvoice, teappsxmlCreditNote} {
		doc := []byte(readXML(t, name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleTXScope}) {
				t.Errorf("%s %+v: findings = %v", name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/INVOICE_CENTER" || f.Line != 2 ||
				!strings.Contains(f.Message, "TEAPPSXML 3.0 is not a syntax of EN 16931") {
				t.Errorf("%s %+v: TX-02 = %+v", name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestTEAPPSXMLFindings checks the schema and TX-01 on altered copies of a
// valid TEAPPSXML document. Without the Schema rule set, only TX-02 is
// left.
func TestTEAPPSXMLFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value outside its pattern", `UNTDID_CODE="380">00<`, `UNTDID_CODE="380">10<`,
			[]string{"XSD-TYPE", ruleTXScope}, "/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/HEADER/INVOICE_TYPE"},
		{"missing element", "<INVOICE_ID>2026-0412</INVOICE_ID>", "",
			[]string{"XSD-MISSING", ruleTXScope}, "/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/HEADER"},
		{"unreadable date", "<DAY>03</DAY>", "<DAY>33</DAY>",
			[]string{ruleTXValue, ruleTXScope}, "/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/HEADER/INVOICE_DATE/DATE"},
		{"unreadable amount", ">1445.76<", ">1 445,76<",
			[]string{ruleTXValue, ruleTXScope}, "/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/SUMMARY/INVOICE_TOTAL/AMOUNT[2]"},
		{"unknown element", "<INVOICE_ID>", "<EXTRA/><INVOICE_ID>",
			[]string{"XSD-UNEXPECTED", ruleTXScope}, "/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/HEADER/EXTRA"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, teappsxmlInvoice)
			if !strings.Contains(doc, c.old) {
				t.Fatalf("%q not found", c.old)
			}
			doc = strings.Replace(doc, c.old, c.new, 1)
			r := XML([]byte(doc), nil)
			if got := ruleIDs(r); !slices.Equal(got, c.rules) {
				t.Fatalf("findings = %v", r.Findings)
			}
			if f := r.Findings[0]; f.Path != c.path || f.Severity != Error || f.Line == 0 {
				t.Errorf("first finding = %+v, want the path %s", f, c.path)
			}
			if r.Valid() {
				t.Error("valid")
			}
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleTXScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestTEAPPSXMLParse reads a TEAPPSXML document with Parse, which gives the
// invoice of teappsxml.Parse and the report of XML.
func TestTEAPPSXMLParse(t *testing.T) {
	inv, r, err := Parse([]byte(readXML(t, teappsxmlInvoice)), nil)
	if err != nil || inv.Number != "2026-0412" || inv.Finland == nil || inv.Finland.InvoiceTypeText != "LASKU" ||
		!slices.Equal(ruleIDs(r), []string{ruleTXScope}) {
		t.Errorf("Parse: %v, %+v, %v", err, inv, r.Findings)
	}
	doc := strings.Replace(readXML(t, teappsxmlInvoice), ">1445.76<", ">1 445,76<", 1)
	if inv, r, err := Parse([]byte(doc), nil); err == nil || inv == nil || !strings.Contains(err.Error(), "teappsxml: unreadable value") || r.Valid() {
		t.Errorf("Parse of an unreadable amount: %v", err)
	}
	if inv, _, err := Parse([]byte("<INVOICE_CENTER/>"), nil); inv != nil || err == nil || !strings.Contains(err.Error(), "the document holds no invoice") {
		t.Errorf("Parse of a document without invoice: %v, %v", inv, err)
	}
}

func TestCatalogTEAPPSXML(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "TX-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleTXValue, ruleTXScope}) {
		t.Errorf("Catalog(Schema) TX rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
