package al

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/ubl"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

const (
	ublInvoice = "testdata/al.ubl.xml"
	ciiInvoice = "testdata/al.cii.xml"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// parse reads an invoice, UBL or CII, as the rules see it.
func parse(t *testing.T, data string) *rules.Doc {
	t.Helper()
	root, err := xmltree.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if ubl.IsUBL(root) {
		return ubl.View(root, invoice.ProfileUnknown)
	}
	return rules.NewDoc(root, invoice.ProfileUnknown)
}

// check runs Check on an invoice, UBL or CII.
func check(t *testing.T, data string) *rules.Report {
	t.Helper()
	r := &rules.Report{}
	Check(&rules.Checker{Doc: parse(t, data), Report: r, Source: rules.SourceAL})
	return r
}

// edit applies the replacements of pairs (old, new, old, new…) to doc,
// each old string being required.
func edit(t *testing.T, doc string, pairs ...string) string {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(doc, pairs[i]) {
			t.Fatalf("%q not found", pairs[i])
		}
		doc = strings.Replace(doc, pairs[i], pairs[i+1], 1)
	}
	return doc
}

// TestValidInvoices checks that the Albanian invoices of testdata pass the
// rules.
func TestValidInvoices(t *testing.T) {
	for _, f := range []string{ublInvoice, ciiInvoice} {
		if r := check(t, read(t, f)); len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", f, r)
		}
	}
}

type finding struct {
	rule     string
	severity rules.Severity
}

// TestFindings breaks one requirement at a time, in UBL and in CII, and
// checks the findings.
func TestFindings(t *testing.T) {
	const (
		notes       = "  <cbc:Note>IssueDateTime: 10:15:42</cbc:Note>\n  <cbc:Note>OperatorCode: ab123cd456</cbc:Note>\n  <cbc:Note>BusinUnitCode: bu123ab456</cbc:Note>\n  <cbc:Note>FIC: 6b2f4c1e-8d3a-4e5b-9c7d-0a1b2c3d4e5f</cbc:Note>\n  <cbc:Note>IIC: 3f9a1c2b4d5e6f708192a3b4c5d6e7f8</cbc:Note>\n"
		sellerID    = "<cac:PartyIdentification>\n        <cbc:ID>K12345678A</cbc:ID>\n      </cac:PartyIdentification>\n"
		buyerID     = "<cac:PartyIdentification>\n        <cbc:ID>J87654321B</cbc:ID>\n      </cac:PartyIdentification>\n"
		buyerVAT    = "<cac:PartyTaxScheme>\n        <cbc:CompanyID>ALJ87654321B</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>VAT</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"
		sellerEP    = "<cbc:EndpointID schemeID=\"9923\">K12345678A</cbc:EndpointID>\n"
		buyerEP     = "<cbc:EndpointID schemeID=\"9923\">J87654321B</cbc:EndpointID>\n"
		payment     = "<cac:PaymentMeans>\n    <cbc:PaymentMeansCode>30</cbc:PaymentMeansCode>\n    <cbc:PaymentID>27/2026</cbc:PaymentID>\n    <cac:PayeeFinancialAccount>\n      <cbc:ID>AL35202111090000000001234567</cbc:ID>\n    </cac:PayeeFinancialAccount>\n  </cac:PaymentMeans>\n"
		ciiProcess  = "<ram:BusinessProcessSpecifiedDocumentContextParameter>\n      <ram:ID>P1</ram:ID>\n    </ram:BusinessProcessSpecifiedDocumentContextParameter>\n"
		ciiNumber   = "<ram:ID>27/2026</ram:ID>"
		ciiType     = "<ram:TypeCode>380</ram:TypeCode>"
		ciiSellerEP = "<ram:URIUniversalCommunication>\n          <ram:URIID schemeID=\"9923\">K12345678A</ram:URIID>\n        </ram:URIUniversalCommunication>\n"
		ciiBuyerEP  = "<ram:URIUniversalCommunication>\n          <ram:URIID schemeID=\"9923\">J87654321B</ram:URIID>\n        </ram:URIUniversalCommunication>\n"
		ciiPayment  = "<ram:SpecifiedTradeSettlementPaymentMeans>\n        <ram:TypeCode>30</ram:TypeCode>\n        <ram:PayeePartyCreditorFinancialAccount>\n          <ram:IBANID>AL35202111090000000001234567</ram:IBANID>\n        </ram:PayeePartyCreditorFinancialAccount>\n      </ram:SpecifiedTradeSettlementPaymentMeans>\n"
		ciiBuyerVAT = `<ram:ID schemeID="VA">ALJ87654321B</ram:ID>`
		taxRep      = "<cac:TaxRepresentativeParty>\n    <cac:PartyName><cbc:Name>Përfaqësuesi</cbc:Name></cac:PartyName>\n    <cac:PostalAddress><cbc:StreetName>Rruga e Kavajës 3</cbc:StreetName><cbc:CityName>Tiranë</cbc:CityName><cbc:PostalZone>1001</cbc:PostalZone><cac:Country><cbc:IdentificationCode>AL</cbc:IdentificationCode></cac:Country></cac:PostalAddress>\n    <cac:PartyTaxScheme><cbc:CompanyID>%s</cbc:CompanyID><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>\n  </cac:TaxRepresentativeParty>\n  <cac:Delivery>"
	)
	err := func(rule string) finding { return finding{rule, rules.Error} }
	warn := func(rule string) finding { return finding{rule, rules.Warning} }
	for _, c := range []struct {
		name  string
		file  string
		pairs []string
		want  []finding
	}{
		// AL-01, AL-02: business process type.
		{"no business process", ublInvoice, []string{"<cbc:ProfileID>P1</cbc:ProfileID>\n", ""}, []finding{err(RuleProcess)}},
		{"no business process in CII", ciiInvoice, []string{ciiProcess, ""}, []finding{err(RuleProcess)}},
		{"Peppol business process", ublInvoice, []string{"<cbc:ProfileID>P1</cbc:ProfileID>", "<cbc:ProfileID>urn:fdc:peppol.eu:2017:poacc:billing:01:1.0</cbc:ProfileID>"}, []finding{warn(RuleProcessCode)}},
		{"business process P13", ciiInvoice, []string{"<ram:ID>P1</ram:ID>", "<ram:ID>P13</ram:ID>"}, []finding{warn(RuleProcessCode)}},
		{"business process P12", ublInvoice, []string{"<cbc:ProfileID>P1</cbc:ProfileID>", "<cbc:ProfileID>P12</cbc:ProfileID>"}, nil},

		// AL-03: invoice number of the fiscalisation.
		{"no invoice number", ublInvoice, []string{"<cbc:ID>27/2026</cbc:ID>\n", ""}, nil},
		{"invoice number of the seller", ublInvoice, []string{"<cbc:ID>27/2026</cbc:ID>", "<cbc:ID>FA-2026-27</cbc:ID>"}, []finding{err(RuleInvoiceNumber)}},
		{"invoice number 0", ciiInvoice, []string{ciiNumber, "<ram:ID>0/2026</ram:ID>"}, []finding{err(RuleInvoiceNumber)}},
		{"invoice number with a two-digit year", ublInvoice, []string{"<cbc:ID>27/2026</cbc:ID>", "<cbc:ID>27/26</cbc:ID>"}, []finding{err(RuleInvoiceNumber)}},
		{"invoice number of another year", ublInvoice, []string{"<cbc:ID>27/2026</cbc:ID>", "<cbc:ID>27/2025</cbc:ID>"}, []finding{err(RuleInvoiceNumber)}},
		{"invoice number of another year in CII", ciiInvoice, []string{ciiNumber, "<ram:ID>27/2027</ram:ID>"}, []finding{err(RuleInvoiceNumber)}},
		{"invoice number with the code of a TCR", ublInvoice, []string{"<cbc:ID>27/2026</cbc:ID>", "<cbc:ID>27/2026/ab123cd456</cbc:ID>"}, nil},
		{"invoice number with an upper-case TCR code", ciiInvoice, []string{ciiNumber, "<ram:ID>27/2026/AB123CD456</ram:ID>"}, []finding{err(RuleInvoiceNumber)}},

		// AL-04 to AL-07: identifiers and electronic addresses.
		{"no seller identifier", ublInvoice, []string{sellerID, ""}, []finding{err(RuleSellerID)}},
		{"no seller identifier in CII", ciiInvoice, []string{"<ram:ID>K12345678A</ram:ID>\n        ", ""}, []finding{err(RuleSellerID)}},
		{"seller global identifier", ciiInvoice, []string{"<ram:ID>K12345678A</ram:ID>", `<ram:GlobalID schemeID="0088">5790000435968</ram:GlobalID>`}, nil},
		{"no seller electronic address", ublInvoice, []string{sellerEP, ""}, []finding{err(RuleSellerEndpoint)}},
		{"no seller electronic address in CII", ciiInvoice, []string{ciiSellerEP, ""}, []finding{err(RuleSellerEndpoint)}},
		{"no buyer identifier, VAT identifier", ublInvoice, []string{buyerID, ""}, []finding{err(RuleBuyerID)}},
		{"no buyer identifier, VAT identifier in CII", ciiInvoice, []string{"<ram:ID>J87654321B</ram:ID>\n        ", ""}, []finding{err(RuleBuyerID)}},
		{"no buyer identifier, legal registration", ublInvoice, []string{buyerID, "", buyerVAT, "", "<cbc:RegistrationName>Blerësi Durrës sh.a.</cbc:RegistrationName>", "<cbc:RegistrationName>Blerësi Durrës sh.a.</cbc:RegistrationName>\n        <cbc:CompanyID>J87654321B</cbc:CompanyID>"}, []finding{err(RuleBuyerID)}},
		{"no buyer identifier, private person", ublInvoice, []string{buyerID, "", buyerVAT, ""}, []finding{warn(RuleBuyerID)}},
		{"no buyer electronic address", ublInvoice, []string{buyerEP, ""}, []finding{err(RuleBuyerEndpoint)}},
		{"no buyer electronic address in CII", ciiInvoice, []string{ciiBuyerEP, ""}, []finding{err(RuleBuyerEndpoint)}},

		// AL-08: payment instructions.
		{"no payment instructions", ublInvoice, []string{payment, ""}, []finding{err(RulePayment)}},
		{"no payment instructions in CII", ciiInvoice, []string{ciiPayment, ""}, []finding{err(RulePayment)}},

		// AL-09, AL-10: invoice notes.
		{"no note", ublInvoice, []string{notes, ""}, []finding{err(RuleNotes)}},
		{"blank note", ublInvoice, []string{notes, "  <cbc:Note> </cbc:Note>\n"}, []finding{err(RuleNotes)}},
		{"no note in CII", ciiInvoice, []string{"<ram:IncludedNote>\n      <ram:Content>IssueDateTime: 10:15:42</ram:Content>\n    </ram:IncludedNote>\n    <ram:IncludedNote>\n      <ram:Content>OperatorCode: ab123cd456</ram:Content>\n    </ram:IncludedNote>\n    <ram:IncludedNote>\n      <ram:Content>BusinUnitCode: bu123ab456</ram:Content>\n    </ram:IncludedNote>\n    <ram:IncludedNote>\n      <ram:Content>FIC: 6b2f4c1e-8d3a-4e5b-9c7d-0a1b2c3d4e5f</ram:Content>\n    </ram:IncludedNote>\n    <ram:IncludedNote>\n      <ram:Content>IIC: 3f9a1c2b4d5e6f708192a3b4c5d6e7f8</ram:Content>\n    </ram:IncludedNote>\n", ""}, []finding{err(RuleNotes)}},
		{"self-billed invoice", ublInvoice, []string{"<cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode>", "<cbc:InvoiceTypeCode>389</cbc:InvoiceTypeCode>"}, []finding{err(RuleSelfBilling)}},
		{"self-billed invoice with its text", ublInvoice, []string{"<cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode>", "<cbc:InvoiceTypeCode>389</cbc:InvoiceTypeCode>", "<cbc:Note>IssueDateTime", "<cbc:Note>Vetëfaturim</cbc:Note>\n  <cbc:Note>IssueDateTime"}, nil},
		{"self-billed credit note in CII", ciiInvoice, []string{ciiType, "<ram:TypeCode>261</ram:TypeCode>"}, []finding{err(RuleSelfBilling)}},
		{"self-billed debit note with its text in capitals", ciiInvoice, []string{ciiType, "<ram:TypeCode>527</ram:TypeCode>", "<ram:Content>OperatorCode", "<ram:Content>VETËFATURIM. OperatorCode"}, nil},

		// AL-11: Albanian VAT identifiers.
		{"seller VAT identifier of nine characters", ublInvoice, []string{"<cbc:CompanyID>ALK12345678A</cbc:CompanyID>", "<cbc:CompanyID>ALK1234567A</cbc:CompanyID>"}, []finding{err(RuleVATID)}},
		{"buyer VAT identifier with a space", ciiInvoice, []string{ciiBuyerVAT, `<ram:ID schemeID="VA">AL J87654321B</ram:ID>`}, []finding{err(RuleVATID)}},
		{"buyer VAT identifier without AL", ublInvoice, []string{"<cbc:CompanyID>ALJ87654321B</cbc:CompanyID>", "<cbc:CompanyID>J87654321B</cbc:CompanyID>"}, nil},
		{"foreign buyer VAT identifier", ciiInvoice, []string{ciiBuyerVAT, `<ram:ID schemeID="VA">IT12345678901</ram:ID>`}, nil},
		{"tax representative", ublInvoice, []string{"<cac:Delivery>", strings.Replace(taxRep, "%s", "ALL98765432C", 1)}, nil},
		{"tax representative VAT identifier", ublInvoice, []string{"<cac:Delivery>", strings.Replace(taxRep, "%s", "AL9876543210", 1)}, []finding{err(RuleVATID)}},
	} {
		r := check(t, edit(t, read(t, c.file), c.pairs...))
		var got []finding
		for _, f := range r.Findings {
			got = append(got, finding{f.Rule, f.Severity})
			if f.Source != rules.SourceAL || !strings.HasPrefix(f.Message, "["+f.Rule+"] ") {
				t.Errorf("%s: source %q, message %q", c.name, f.Source, f.Message)
			}
			if c.file == ublInvoice && (f.Line == 0 || strings.Contains(f.Path, "rsm:") || strings.Contains(f.Path, "ram:")) {
				t.Errorf("%s: %s is not located in the UBL document: %s, line %d", c.name, f.Rule, f.Path, f.Line)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v\n%s", c.name, got, c.want, r)
		}
	}
}

// TestInvoiceNumberMessage checks that the message of AL-03 gives the issue
// date as the UBL document writes it.
func TestInvoiceNumberMessage(t *testing.T) {
	r := check(t, edit(t, read(t, ublInvoice), "<cbc:ID>27/2026</cbc:ID>", "<cbc:ID>27/2025</cbc:ID>"))
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "(BT-1, 27/2025) shall be the year of issue of the invoice (BT-2, 2026-11-20)") {
		t.Errorf("findings:\n%s", r)
	}
}

func TestApplies(t *testing.T) {
	for _, c := range []struct {
		name  string
		pairs []string
		want  bool
	}{
		{"Albanian specification", nil, true},
		{"EN 16931", []string{SpecificationID, "urn:cen.eu:en16931:2017"}, false},
		{"Peppol BIS", []string{SpecificationID, "urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0"}, false},
	} {
		if got := Applies(parse(t, edit(t, read(t, ublInvoice), c.pairs...))); got != c.want {
			t.Errorf("%s: Applies = %v, want %v", c.name, got, c.want)
		}
	}
	if Applies(nil) {
		t.Error("Applies(nil) = true")
	}
}

func TestValidIdentifiers(t *testing.T) {
	for _, c := range []struct {
		name  string
		valid func(string) bool
		ok    []string
		ko    []string
	}{
		{"ValidNUIS", ValidNUIS, []string{"K12345678A", "J87654321B", "l01234567x"}, []string{"", "K1234567A", "K123456789A", "12345678AB", "K12345678", "K 12345678A", "ALK12345678A"}},
		{"ValidVATID", ValidVATID, []string{"ALK12345678A", "ALl01234567x"}, []string{"", "K12345678A", "AL K12345678A", "alK12345678A", "ALK1234567A", "AL123456789"}},
	} {
		for _, s := range c.ok {
			if !c.valid(s) {
				t.Errorf("%s(%q) = false", c.name, s)
			}
		}
		for _, s := range c.ko {
			if c.valid(s) {
				t.Errorf("%s(%q) = true", c.name, s)
			}
		}
	}
}

// TestCheckEmpty checks that Check accepts a checker without a document.
func TestCheckEmpty(t *testing.T) {
	Check(nil)
	Check(&rules.Checker{Report: &rules.Report{}})
}

// TestCatalogComplete checks that the catalog lists every rule of the
// package once, in order.
func TestCatalogComplete(t *testing.T) {
	want := []string{RuleProcess, RuleProcessCode, RuleInvoiceNumber, RuleSellerID, RuleSellerEndpoint,
		RuleBuyerID, RuleBuyerEndpoint, RulePayment, RuleNotes, RuleSelfBilling, RuleVATID}
	var got []string
	for _, r := range Catalog {
		got = append(got, r.ID)
		sev := rules.Error
		if r.ID == RuleProcessCode {
			sev = rules.Warning
		}
		if r.Description == "" || r.Severity != sev {
			t.Errorf("%s: severity %s, description %q", r.ID, r.Severity, r.Description)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("catalog %v, want %v", got, want)
	}
}
