package validate

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/earve"
	"github.com/ritoon/zerechnung/invoice"
)

const (
	eArveInvoice    = "../earve/testdata/invoice.xml"     // e-arve 1.2.EN, invoice
	eArveCreditNote = "../earve/testdata/credit-note.xml" // e-arve 1.2.EN, credit note
)

// TestEArve checks valid e-arve files: whatever the rule sets, only the
// warning EA-02 is reported.
func TestEArve(t *testing.T) {
	for _, name := range []string{eArveInvoice, eArveCreditNote} {
		doc := []byte(readXML(t, name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleEAScope}) {
				t.Errorf("%s %+v: findings = %v", name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/E_Invoice" || f.Line != 2 ||
				!strings.Contains(f.Message, "e-arve 1.2.EN is not a syntax of EN 16931") {
				t.Errorf("%s %+v: EA-02 = %+v", name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestEArveFindings checks the schema and EA-01 on altered copies of a valid
// e-arve file. Without the Schema rule set, only EA-02 is left.
func TestEArveFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value outside its pattern", `<Addition addCode="CHR">`, `<Addition addCode="XXX">`,
			[]string{"XSD-TYPE", ruleEAValue, ruleEAScope}, "/E_Invoice/Invoice/InvoiceSumGroup/Addition"},
		{"missing element", "<InvoiceNumber>2026-0042</InvoiceNumber>", "",
			[]string{"XSD-MISSING", ruleEAScope}, "/E_Invoice/Invoice/InvoiceInformation"},
		{"unreadable date", "<DueDate>2026-12-14</DueDate>", "<DueDate>14.12.2026</DueDate>",
			[]string{"XSD-TYPE", ruleEAValue, ruleEAScope}, "/E_Invoice/Invoice/InvoiceInformation/DueDate"},
		{"unreadable amount", "<ItemPrice>120.00</ItemPrice>", "<ItemPrice>1.200,00</ItemPrice>",
			[]string{"XSD-TYPE", ruleEAValue, ruleEAScope}, "/E_Invoice/Invoice/InvoiceItem/InvoiceItemGroup/ItemEntry[1]/ItemDetailInfo/ItemPrice"},
		{"unknown element", "<InvoiceNumber>", "<Extra/><InvoiceNumber>",
			[]string{"XSD-UNEXPECTED", ruleEAScope}, "/E_Invoice/Invoice/InvoiceInformation/Extra"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, eArveInvoice)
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
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleEAScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestParseEArve reads e-arve files with Parse: the first invoice of a file,
// with an issue when it holds several, as earve.Parse.
func TestParseEArve(t *testing.T) {
	doc := readXML(t, eArveInvoice)
	inv, r, err := Parse([]byte(doc), nil)
	if err != nil || inv == nil || inv.Number != "2026-0042" || !slices.Equal(ruleIDs(r), []string{ruleEAScope}) {
		t.Fatalf("Parse = %v, %v, %v", inv, r, err)
	}
	credit, err := earve.Parse([]byte(readXML(t, eArveCreditNote)))
	if err != nil {
		t.Fatal(err)
	}
	two, err := earve.MarshalAll([]*invoice.Invoice{inv, credit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	inv, r, err = Parse(two, nil)
	var ie *earve.IssuesError
	if inv == nil || inv.Number != "2026-0042" || !errors.As(err, &ie) || len(ie.Issues) != 1 ||
		!strings.Contains(ie.Issues[0].Message, "holds 2 invoices") || !slices.Equal(ruleIDs(r), []string{ruleEAScope}) {
		t.Errorf("Parse of two invoices = %v, %v, %v", inv, r, err)
	}
	doc = strings.Replace(doc, "<DueDate>2026-12-14</DueDate>", "<DueDate>14.12.2026</DueDate>", 1)
	if inv, _, err := Parse([]byte(doc), nil); inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 {
		t.Errorf("Parse of an unreadable date = %v, %v", inv, err)
	}
}

func TestCatalogEArve(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "EA-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleEAValue, ruleEAScope}) {
		t.Errorf("Catalog(Schema) EA rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
