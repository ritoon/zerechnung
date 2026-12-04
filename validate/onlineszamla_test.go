package validate

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// oszInvoice is an example of invoice data of the NAV copied into package
// onlineszamla: a domestic invoice in euros.
const oszInvoice = "../onlineszamla/testdata/belfoldi-devizas-szamla.xml"

// TestOnlineSzamla checks the examples of invoice data of the NAV: whatever
// the rule sets, only the warning OSZ-02 is reported.
func TestOnlineSzamla(t *testing.T) {
	names, err := filepath.Glob("../onlineszamla/testdata/*.xml")
	if err != nil || len(names) < 7 {
		t.Fatalf("examples %v: %v", names, err)
	}
	for _, name := range names {
		doc := []byte(readXML(t, name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
			{Profile: invoice.ProfileEN16931},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleOSZScope}) {
				t.Errorf("%s %+v: findings = %v", name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/InvoiceData" || f.Line != 2 ||
				!strings.Contains(f.Message, "the invoice data of Online Számla 3.0 are not a syntax of EN 16931") {
				t.Errorf("%s %+v: OSZ-02 = %+v", name, opts, f)
			}
			want := invoice.ProfileUnknown
			if opts != nil {
				want = opts.Profile
			}
			if !r.Valid() || r.Profile != want {
				t.Errorf("%s %+v: valid = %v, profile = %v", name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestOnlineSzamlaFindings checks the schema and OSZ-01 on altered copies of
// an example of the NAV. Without the Schema rule set, only OSZ-02 is left.
func TestOnlineSzamlaFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value outside its list", "<invoiceCategory>NORMAL</invoiceCategory>", "<invoiceCategory>STANDARD</invoiceCategory>",
			[]string{"XSD-TYPE", ruleOSZScope}, "/InvoiceData/invoiceMain/invoice/invoiceHead/invoiceDetail/invoiceCategory"},
		{"missing element", "<invoiceIssueDate>2021-05-15</invoiceIssueDate>", "",
			[]string{"XSD-MISSING", ruleOSZScope}, "/InvoiceData"},
		{"unreadable date", "<paymentDate>2021-05-30</paymentDate>", "<paymentDate>30.05.2021</paymentDate>",
			[]string{"XSD-TYPE", ruleOSZValue, ruleOSZScope}, "/InvoiceData/invoiceMain/invoice/invoiceHead/invoiceDetail/paymentDate"},
		{"unreadable amount", "<invoiceNetAmount>19120.00</invoiceNetAmount>", "<invoiceNetAmount>19.120,00</invoiceNetAmount>",
			[]string{"XSD-TYPE", ruleOSZValue, ruleOSZScope}, "/InvoiceData/invoiceMain/invoice/invoiceSummary/summaryNormal/invoiceNetAmount"},
		{"unreadable indicator", "<completenessIndicator>false</completenessIndicator>", "<completenessIndicator>nem</completenessIndicator>",
			[]string{"XSD-TYPE", ruleOSZValue, ruleOSZScope}, "/InvoiceData/completenessIndicator"},
		{"zero exchange rate", "<exchangeRate>310.00</exchangeRate>", "<exchangeRate>0</exchangeRate>",
			[]string{"XSD-TYPE", ruleOSZScope}, "/InvoiceData/invoiceMain/invoice/invoiceHead/invoiceDetail/exchangeRate"},
		{"unknown element", "<supplierName>", "<extra/><supplierName>",
			[]string{"XSD-UNEXPECTED", ruleOSZScope}, "/InvoiceData/invoiceMain/invoice/invoiceHead/supplierInfo/extra"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, oszInvoice)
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
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleOSZScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

func TestCatalogOnlineSzamla(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "OSZ-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleOSZValue, ruleOSZScope}) {
		t.Errorf("Catalog(Schema) OSZ rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
