package validate

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

const (
	finvoiceInvoice = "../finvoice/testdata/invoice.xml"     // Finvoice 3.0, invoice of a software company
	finvoice201     = "../finvoice/testdata/invoice-201.xml" // Finvoice 2.01, the same invoice
)

// TestFinvoice checks valid Finvoice invoices: whatever the rule sets, only
// the warning FV-02 is reported.
func TestFinvoice(t *testing.T) {
	for _, c := range []struct{ name, version string }{
		{finvoiceInvoice, "3.0"},
		{finvoice201, "2.01"},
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
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleFVScope}) {
				t.Errorf("%s %+v: findings = %v", c.name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/Finvoice" || f.Line != 2 ||
				!strings.Contains(f.Message, "Finvoice "+c.version+" is not a syntax of EN 16931") {
				t.Errorf("%s %+v: FV-02 = %+v", c.name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", c.name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestFinvoiceFindings checks the schema and FV-01 on altered copies of a
// valid Finvoice invoice. Without the Schema rule set, only FV-02 is left.
func TestFinvoiceFindings(t *testing.T) {
	for _, c := range []struct {
		name, file, old, new string
		rules                []string
		path                 string
	}{
		{"value outside its list", finvoiceInvoice, "<OriginCode>Original</OriginCode>", "<OriginCode>Draft</OriginCode>",
			[]string{"XSD-TYPE", ruleFVScope}, "/Finvoice/InvoiceDetails/OriginCode"},
		{"missing element", finvoiceInvoice, "<InvoiceNumber>2026-0412</InvoiceNumber>", "",
			[]string{"XSD-MISSING", ruleFVScope}, "/Finvoice/InvoiceDetails"},
		{"unreadable date", finvoiceInvoice, `<InvoiceDate Format="CCYYMMDD">20261203</InvoiceDate>`, `<InvoiceDate Format="CCYYMMDD">20261303</InvoiceDate>`,
			[]string{ruleFVValue, ruleFVScope}, "/Finvoice/InvoiceDetails/InvoiceDate"},
		{"unreadable amount", finvoiceInvoice, ">1445,76</InvoiceTotalVatIncludedAmount>", ">1 445,76</InvoiceTotalVatIncludedAmount>",
			[]string{"XSD-TYPE", ruleFVValue, ruleFVScope}, "/Finvoice/InvoiceDetails/InvoiceTotalVatIncludedAmount"},
		{"decimal point", finvoiceInvoice, ">1445,76</InvoiceTotalVatIncludedAmount>", ">1445.76</InvoiceTotalVatIncludedAmount>",
			[]string{"XSD-TYPE", ruleFVScope}, "/Finvoice/InvoiceDetails/InvoiceTotalVatIncludedAmount"},
		{"unknown element", finvoiceInvoice, "<InvoiceTypeCode>", "<Extra/><InvoiceTypeCode>",
			[]string{"XSD-UNEXPECTED", ruleFVScope}, "/Finvoice/InvoiceDetails/Extra"},
		{"row and sub-row", finvoiceInvoice, ">900,00</RowVatExcludedAmount>\n",
			">900,00</RowVatExcludedAmount>\n    <SubInvoiceRow><SubArticleName>Tuki</SubArticleName></SubInvoiceRow>\n",
			[]string{"XSD-UNEXPECTED", ruleFVScope}, "/Finvoice/InvoiceRow[1]/SubInvoiceRow"},
		{"time stamp of version 2.01 in 3.0", finvoiceInvoice, "2026-12-03T09:30:00+02:00", "2026-12-03T09:30:00+02",
			[]string{"XSD-TYPE", ruleFVScope}, "/Finvoice/MessageTransmissionDetails/MessageDetails/MessageTimeStamp"},
		{"element of version 3.0 in 2.01", finvoice201, "<InvoiceTypeCode>INV01</InvoiceTypeCode>",
			"<InvoiceTypeCode>INV01</InvoiceTypeCode>\n    <InvoiceTypeCodeUN>380</InvoiceTypeCodeUN>",
			[]string{"XSD-UNEXPECTED", ruleFVScope}, "/Finvoice/InvoiceDetails/InvoiceTypeCodeUN"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, c.file)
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
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleFVScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestFinvoiceParse reads a Finvoice invoice with Parse, which gives the
// invoice of finvoice.Parse and the report of XML.
func TestFinvoiceParse(t *testing.T) {
	inv, r, err := Parse([]byte(readXML(t, finvoiceInvoice)), nil)
	if err != nil || inv.Number != "2026-0412" || inv.Finland == nil || inv.Finland.InvoiceTypeText != "LASKU" ||
		!slices.Equal(ruleIDs(r), []string{ruleFVScope}) {
		t.Errorf("Parse: %v, %+v, %v", err, inv, r.Findings)
	}
	doc := strings.Replace(readXML(t, finvoiceInvoice), ">1445,76</InvoiceTotalVatIncludedAmount>", ">1 445,76</InvoiceTotalVatIncludedAmount>", 1)
	if inv, r, err := Parse([]byte(doc), nil); err == nil || inv == nil || !strings.Contains(err.Error(), "finvoice: unreadable value") || r.Valid() {
		t.Errorf("Parse of an unreadable amount: %v", err)
	}
}

func TestCatalogFinvoice(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "FV-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleFVValue, ruleFVScope}) {
		t.Errorf("Catalog(Schema) FV rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
