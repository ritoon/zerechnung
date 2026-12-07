package validate

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/isdoc"
)

const (
	isdocInvoice = "../isdoc/testdata/test001.isdoc" // ISDOC 6.0.2, invoice
	isdocLarge   = "../isdoc/testdata/test002.isdoc" // ISDOC 6.0.2, invoice of 56 lines
)

// TestISDOC checks valid ISDOC files: whatever the rule sets, only the
// warning ISDOC-02 is reported.
func TestISDOC(t *testing.T) {
	for _, name := range []string{isdocInvoice, isdocLarge} {
		doc := []byte(readXML(t, name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleISDOCScope}) {
				t.Errorf("%s %+v: findings = %v", name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/Invoice" || f.Line != 2 ||
				!strings.Contains(f.Message, "ISDOC is not a syntax of EN 16931") {
				t.Errorf("%s %+v: ISDOC-02 = %+v", name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestISDOCFindings checks the schema and ISDOC-01 on altered copies of a
// valid ISDOC file. Without the Schema rule set, only ISDOC-02 is left.
func TestISDOCFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value not allowed", "<DocumentType>1</DocumentType>", "<DocumentType>8</DocumentType>",
			[]string{"XSD-TYPE", ruleISDOCScope}, "/Invoice/DocumentType"},
		{"missing element", "<ID>FV-1/2021</ID>\n", "",
			[]string{"XSD-MISSING", ruleISDOCScope}, "/Invoice"},
		{"unreadable date", "<IssueDate>2021-04-01</IssueDate>", "<IssueDate>1. 4. 2021</IssueDate>",
			[]string{"XSD-TYPE", ruleISDOCValue, ruleISDOCScope}, "/Invoice/IssueDate"},
		{"unreadable amount", "<LineExtensionAmount>100</LineExtensionAmount>", "<LineExtensionAmount>100,00</LineExtensionAmount>",
			[]string{"XSD-TYPE", ruleISDOCValue, ruleISDOCScope}, "/Invoice/InvoiceLines/InvoiceLine[2]/LineExtensionAmount"},
		{"duplicate line", "<ID>6000000101</ID>", "<ID>5000000101</ID>",
			[]string{"XSD-IDENTITY", ruleISDOCScope}, "/Invoice/InvoiceLines/InvoiceLine[3]"},
		{"unknown element", "<IssuingSystem>", "<Extra/><IssuingSystem>",
			[]string{"XSD-UNEXPECTED", ruleISDOCScope}, "/Invoice/Extra"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, isdocInvoice)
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
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleISDOCScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestParseISDOC reads ISDOC files with Parse, as isdoc.Parse.
func TestParseISDOC(t *testing.T) {
	doc := readXML(t, isdocInvoice)
	inv, r, err := Parse([]byte(doc), nil)
	if err != nil || inv == nil || inv.Number != "FV-1/2021" || inv.Czechia == nil || !slices.Equal(ruleIDs(r), []string{ruleISDOCScope}) {
		t.Fatalf("Parse = %v, %v, %v", inv, r, err)
	}
	doc = strings.Replace(doc, "<IssueDate>2021-04-01</IssueDate>", "<IssueDate>1. 4. 2021</IssueDate>", 1)
	var ie *isdoc.IssuesError
	if inv, _, err := Parse([]byte(doc), nil); inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 {
		t.Errorf("Parse of an unreadable date = %v, %v", inv, err)
	}
}

func TestCatalogISDOC(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "ISDOC-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleISDOCValue, ruleISDOCScope}) {
		t.Errorf("Catalog(Schema) ISDOC rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
