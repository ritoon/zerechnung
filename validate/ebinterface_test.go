package validate

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

const (
	ebInterfaceInvoice = "../ebinterface/testdata/invoice.xml"     // ebInterface 6.1, invoice to a municipality
	ebInterface43      = "../ebinterface/testdata/invoice-4p3.xml" // ebInterface 4.3, credit memo
)

// TestEbInterface checks valid ebInterface invoices: whatever the rule
// sets, only the warning EB-02 is reported.
func TestEbInterface(t *testing.T) {
	for _, c := range []struct{ name, path, version string }{
		{ebInterfaceInvoice, "/Invoice", "6.1"},
		{ebInterface43, "/eb:Invoice", "4.3"},
	} {
		doc := []byte(readXML(t, c.name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleEBScope}) {
				t.Errorf("%s %+v: findings = %v", c.name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != c.path || f.Line != 2 ||
				!strings.Contains(f.Message, "ebInterface "+c.version+" is not a syntax of EN 16931") {
				t.Errorf("%s %+v: EB-02 = %+v", c.name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", c.name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestEbInterfaceFindings checks the schema and EB-01 on altered copies of a
// valid ebInterface invoice. Without the Schema rule set, only EB-02 is
// left.
func TestEbInterfaceFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value outside its list", `DocumentType="Invoice"`, `DocumentType="Rechnung"`,
			[]string{"XSD-TYPE", ruleEBScope}, "/Invoice"},
		{"missing element", "<InvoiceNumber>2026-0118</InvoiceNumber>", "",
			[]string{"XSD-MISSING", ruleEBScope}, "/Invoice"},
		{"unreadable date", "<DueDate>2026-12-05</DueDate>", "<DueDate>05.12.2026</DueDate>",
			[]string{"XSD-TYPE", ruleEBValue, ruleEBScope}, "/Invoice/PaymentConditions/DueDate"},
		{"unreadable amount", "<TotalGrossAmount>1269.00</TotalGrossAmount>", "<TotalGrossAmount>1.269,00</TotalGrossAmount>",
			[]string{"XSD-TYPE", ruleEBValue, ruleEBScope}, "/Invoice/TotalGrossAmount"},
		{"three decimals", "<Amount>40.00</Amount>", "<Amount>40.001</Amount>",
			[]string{"XSD-TYPE", ruleEBScope}, "/Invoice/ReductionAndSurchargeDetails/Surcharge/Amount"},
		{"unknown element", "<InvoiceRecipientsBillerID>", "<Extra/><InvoiceRecipientsBillerID>",
			[]string{"XSD-UNEXPECTED", ruleEBScope}, "/Invoice/Biller/Extra"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, ebInterfaceInvoice)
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
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleEBScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

func TestCatalogEbInterface(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "EB-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleEBValue, ruleEBScope}) {
		t.Errorf("Catalog(Schema) EB rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
