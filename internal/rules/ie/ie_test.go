package ie

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/ubl"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

const (
	ublInvoice = "testdata/ie.ubl.xml"
	ciiInvoice = "testdata/ie.cii.xml"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// check runs Check on an invoice, UBL or CII.
func check(t *testing.T, data string) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	var doc *rules.Doc
	if ubl.IsUBL(root) {
		doc = ubl.View(root, invoice.ProfileUnknown)
	} else {
		doc = rules.NewDoc(root, invoice.ProfileUnknown)
	}
	r := &rules.Report{}
	Check(&rules.Checker{Doc: doc, Report: r, Source: rules.SourceIE})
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

// ublCreditNote turns the UBL invoice of testdata into a UBL credit note of
// type code.
func ublCreditNote(t *testing.T, code string) string {
	t.Helper()
	return creditNoteOf(t, read(t, ublInvoice), code)
}

// creditNoteOf turns a UBL invoice of type 380 into a UBL credit note of
// type code, without the payment due date that a credit note does not have.
func creditNoteOf(t *testing.T, doc, code string) string {
	t.Helper()
	doc = edit(t, doc,
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"`, `<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"`,
		"</Invoice>", "</CreditNote>",
		"<cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode>", "<cbc:CreditNoteTypeCode>"+code+"</cbc:CreditNoteTypeCode>")
	doc = regexp.MustCompile(`  <cbc:DueDate>[^<]*</cbc:DueDate>\n`).ReplaceAllString(doc, "")
	for _, p := range [][2]string{{"InvoiceLine>", "CreditNoteLine>"}, {"InvoicedQuantity", "CreditedQuantity"}} {
		doc = strings.ReplaceAll(doc, p[0], p[1])
	}
	return doc
}

// TestValidInvoices checks that the invoices of testdata, and a credit
// note of type 381, pass the rules.
func TestValidInvoices(t *testing.T) {
	for name, doc := range map[string]string{
		ublInvoice:    read(t, ublInvoice),
		ciiInvoice:    read(t, ciiInvoice),
		"credit note": ublCreditNote(t, "381"),
	} {
		if r := check(t, doc); len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", name, r)
		}
	}
}

type finding struct {
	rule     string
	severity rules.Severity
}

// TestFindings breaks one rule at a time, in UBL and in CII, and checks the
// findings.
func TestFindings(t *testing.T) {
	const (
		orderRef    = "<cac:OrderReference>\n    <cbc:ID>PO-2026-004417</cbc:ID>\n  </cac:OrderReference>\n"
		ciiOrderRef = "<ram:BuyerOrderReferencedDocument>\n        <ram:IssuerAssignedID>PO-2026-004417</ram:IssuerAssignedID>\n      </ram:BuyerOrderReferencedDocument>\n"
		sellerVAT   = "<cbc:CompanyID>IE1234567T</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>VAT</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"
		catS        = "<cbc:ID>S</cbc:ID>\n        <cbc:Percent>23</cbc:Percent>\n"
		ciiCharge   = "<ram:SpecifiedTradeAllowanceCharge>\n        <ram:ChargeIndicator>\n          <udt:Indicator>true</udt:Indicator>\n        </ram:ChargeIndicator>\n        <ram:ActualAmount>10.00</ram:ActualAmount>\n        <ram:ReasonCode>FC</ram:ReasonCode>\n        <ram:Reason>Freight</ram:Reason>\n        <ram:CategoryTradeTax>\n          <ram:TypeCode>VAT</ram:TypeCode>\n          <ram:CategoryCode>S</ram:CategoryCode>\n          <ram:RateApplicablePercent>23</ram:RateApplicablePercent>\n        </ram:CategoryTradeTax>\n      </ram:SpecifiedTradeAllowanceCharge>\n      <ram:SpecifiedTradePaymentTerms>"
		allowance   = "<cac:AllowanceCharge>\n    <cbc:ChargeIndicator>false</cbc:ChargeIndicator>\n    <cbc:AllowanceChargeReasonCode>95</cbc:AllowanceChargeReasonCode>\n    <cbc:AllowanceChargeReason>Discount</cbc:AllowanceChargeReason>\n    <cbc:Amount currencyID=\"EUR\">10.00</cbc:Amount>\n    <cac:TaxCategory>\n      <cbc:ID>S</cbc:ID>\n      <cbc:Percent>23</cbc:Percent>\n      <cac:TaxScheme>\n        <cbc:ID>VAT</cbc:ID>\n      </cac:TaxScheme>\n    </cac:TaxCategory>\n  </cac:AllowanceCharge>\n  <cac:TaxTotal>"
		lineCharge  = "<cac:AllowanceCharge>\n      <cbc:ChargeIndicator>true</cbc:ChargeIndicator>\n      <cbc:AllowanceChargeReasonCode>ABL</cbc:AllowanceChargeReasonCode>\n      <cbc:Amount currencyID=\"EUR\">5.00</cbc:Amount>\n    </cac:AllowanceCharge>\n    <cac:Item>\n      <cbc:Name>Laser printer</cbc:Name>"
	)
	err := func(rule string) finding { return finding{rule, rules.Error} }
	warn := func(rule string) finding { return finding{rule, rules.Warning} }
	for _, c := range []struct {
		name  string
		doc   string
		pairs []string
		want  []finding
	}{
		// BR-IE-2: purchase order number.
		{"order number", ublInvoice, []string{orderRef, ""}, []finding{err(RuleOrderNumber)}},
		{"order number in CII", ciiInvoice, []string{ciiOrderRef, ""}, []finding{err(RuleOrderNumber)}},
		{"buyer reference instead of the order number", ublInvoice, []string{orderRef, "<cbc:BuyerReference>4417</cbc:BuyerReference>\n"}, []finding{err(RuleOrderNumber)}},
		{"empty order number", ciiInvoice, []string{"<ram:IssuerAssignedID>PO-2026-004417</ram:IssuerAssignedID>", "<ram:IssuerAssignedID> </ram:IssuerAssignedID>"}, []finding{err(RuleOrderNumber)}},

		// BR-IE-3 and BR-IE-4: postal addresses.
		{"seller post code", ublInvoice, []string{"<cbc:PostalZone>D12 E8X4</cbc:PostalZone>\n", ""}, []finding{err(RuleSellerAddress)}},
		{"seller street and city", ciiInvoice, []string{"<ram:LineOne>Unit 4, Example Business Park</ram:LineOne>", "", "<ram:CityName>Dublin 12</ram:CityName>", ""}, []finding{err(RuleSellerAddress)}},
		{"seller abroad without post code", ublInvoice, []string{"<cbc:PostalZone>D12 E8X4</cbc:PostalZone>\n", "", "<cbc:IdentificationCode>IE</cbc:IdentificationCode>", "<cbc:IdentificationCode>MT</cbc:IdentificationCode>"}, []finding{err(RuleSellerAddress)}},
		{"buyer city", ublInvoice, []string{"<cbc:CityName>Example Town</cbc:CityName>\n", ""}, []finding{err(RuleBuyerAddress)}},
		{"buyer post code", ciiInvoice, []string{"<ram:PostcodeCode>A91 K2W3</ram:PostcodeCode>", ""}, []finding{err(RuleBuyerAddress)}},
		{"seller abroad, buyer without post code", ublInvoice, []string{"<cbc:IdentificationCode>IE</cbc:IdentificationCode>", "<cbc:IdentificationCode>MT</cbc:IdentificationCode>", "<cbc:PostalZone>A91 K2W3</cbc:PostalZone>\n", ""}, nil},

		// BR-IE-8: credit notes.
		{"credit note of type 396", "", []string{"<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>", "<cbc:CreditNoteTypeCode>396</cbc:CreditNoteTypeCode>"}, []finding{err(RuleCreditNoteType)}},
		{"credit note of type 396 in CII", ciiInvoice, []string{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>396</ram:TypeCode>"}, []finding{err(RuleCreditNoteType)}},
		{"credit note of type 381 in CII", ciiInvoice, []string{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>381</ram:TypeCode>"}, nil},
		{"corrected invoice in CII", ciiInvoice, []string{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>384</ram:TypeCode>"}, nil},

		// Recommendations.
		{"VAT accounting currency", ublInvoice, []string{"<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>\n", "<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>\n  <cbc:TaxCurrencyCode>GBP</cbc:TaxCurrencyCode>\n", "<cac:LegalMonetaryTotal>", "<cac:TaxTotal>\n    <cbc:TaxAmount currencyID=\"GBP\">176.00</cbc:TaxAmount>\n  </cac:TaxTotal>\n  <cac:LegalMonetaryTotal>"}, []finding{warn(RuleTaxCurrency), warn(RuleAccountingCurrency)}},
		{"VAT accounting currency in CII", ciiInvoice, []string{"<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "<ram:TaxCurrencyCode>GBP</ram:TaxCurrencyCode>\n      <ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>"}, []finding{warn(RuleTaxCurrency)}},
		{"VAT point date", ublInvoice, []string{"<cbc:DocumentCurrencyCode>", "<cbc:TaxPointDate>2026-11-18</cbc:TaxPointDate>\n  <cbc:DocumentCurrencyCode>"}, []finding{warn(RuleTaxPointDate)}},
		{"VAT point date code", ublInvoice, []string{orderRef, "<cac:InvoicePeriod>\n    <cbc:DescriptionCode>35</cbc:DescriptionCode>\n  </cac:InvoicePeriod>\n  " + orderRef}, []finding{warn(RuleTaxPointDateCode)}},
		{"VAT point date and code in CII", ciiInvoice, []string{"<ram:BasisAmount>900.00</ram:BasisAmount>", "<ram:BasisAmount>900.00</ram:BasisAmount>\n        <ram:TaxPointDate>\n          <udt:DateString format=\"102\">20261118</udt:DateString>\n        </ram:TaxPointDate>\n        <ram:DueDateTypeCode>29</ram:DueDateTypeCode>"}, []finding{warn(RuleTaxPointDate), warn(RuleTaxPointDateCode)}},
		{"preceding invoice issue date", ublInvoice, []string{"<cac:AccountingSupplierParty>", "<cac:BillingReference>\n    <cac:InvoiceDocumentReference>\n      <cbc:ID>INV-2026-0300</cbc:ID>\n      <cbc:IssueDate>2026-10-01</cbc:IssueDate>\n    </cac:InvoiceDocumentReference>\n  </cac:BillingReference>\n  <cac:AccountingSupplierParty>"}, []finding{warn(RulePrecedingInvoiceDate)}},
		{"preceding invoice without issue date", ublInvoice, []string{"<cac:AccountingSupplierParty>", "<cac:BillingReference>\n    <cac:InvoiceDocumentReference>\n      <cbc:ID>INV-2026-0300</cbc:ID>\n    </cac:InvoiceDocumentReference>\n  </cac:BillingReference>\n  <cac:AccountingSupplierParty>"}, nil},
		{"seller tax registration", ublInvoice, []string{sellerVAT, sellerVAT + "      <cac:PartyTaxScheme>\n        <cbc:CompanyID>1234567T</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>TAX</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"}, []finding{warn(RuleTaxRegistration)}},
		{"seller tax registration in CII", ciiInvoice, []string{`<ram:ID schemeID="VA">IE1234567T</ram:ID>`, `<ram:ID schemeID="VA">IE1234567T</ram:ID>
        </ram:SpecifiedTaxRegistration>
        <ram:SpecifiedTaxRegistration>
          <ram:ID schemeID="FC">1234567T</ram:ID>`}, []finding{warn(RuleTaxRegistration)}},
		{"seller country subdivision", ublInvoice, []string{"<cbc:PostalZone>D12 E8X4</cbc:PostalZone>\n", "<cbc:PostalZone>D12 E8X4</cbc:PostalZone>\n        <cbc:CountrySubentity>Co. Dublin</cbc:CountrySubentity>\n"}, []finding{warn(RuleSubdivision)}},
		{"buyer and delivery country subdivisions in CII", ciiInvoice, []string{"<ram:CityName>Example Town</ram:CityName>", "<ram:CityName>Example Town</ram:CityName>\n          <ram:CountrySubDivisionName>Co. Example</ram:CountrySubDivisionName>", "<ram:ApplicableHeaderTradeDelivery>", "<ram:ApplicableHeaderTradeDelivery>\n      <ram:ShipToTradeParty>\n        <ram:PostalTradeAddress>\n          <ram:CountryID>IE</ram:CountryID>\n          <ram:CountrySubDivisionName>Co. Example</ram:CountrySubDivisionName>\n        </ram:PostalTradeAddress>\n      </ram:ShipToTradeParty>"}, []finding{warn(RuleSubdivision), warn(RuleSubdivision)}},
		{"document level allowance reason code", ublInvoice, []string{"<cac:TaxTotal>", allowance}, []finding{warn(RuleAllowanceReasonCode)}},
		{"document level charge reason code in CII", ciiInvoice, []string{"<ram:SpecifiedTradePaymentTerms>", ciiCharge}, []finding{warn(RuleChargeReasonCode)}},
		{"line charge reason code", ublInvoice, []string{"<cac:Item>\n      <cbc:Name>Laser printer</cbc:Name>", lineCharge}, []finding{warn(RuleChargeReasonCode)}},
		{"VAT exemption reason code", ublInvoice, []string{catS, catS + "        <cbc:TaxExemptionReasonCode>VATEX-EU-79-C</cbc:TaxExemptionReasonCode>\n"}, []finding{warn(RuleExemptionReasonCode)}},
	} {
		var doc string
		if c.doc == "" {
			doc = edit(t, ublCreditNote(t, "381"), c.pairs...)
		} else {
			doc = edit(t, read(t, c.doc), c.pairs...)
		}
		r := check(t, doc)
		var got []finding
		for _, f := range r.Findings {
			got = append(got, finding{f.Rule, f.Severity})
			if f.Source != rules.SourceIE || !strings.HasPrefix(f.Message, "["+f.Rule+"] ") {
				t.Errorf("%s: source %q, message %q", c.name, f.Source, f.Message)
			}
			if c.doc != ciiInvoice && (f.Line == 0 || strings.Contains(f.Path, "rsm:") || strings.Contains(f.Path, "ram:")) {
				t.Errorf("%s: %s is not located in the UBL document: %s, line %d", c.name, f.Rule, f.Path, f.Line)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v\n%s", c.name, got, c.want, r)
		}
	}
}

// TestAddressMessage checks that the message of BR-IE-3 names the data
// that the address lacks.
func TestAddressMessage(t *testing.T) {
	r := check(t, edit(t, read(t, ciiInvoice), "<ram:LineOne>Unit 4, Example Business Park</ram:LineOne>", "", "<ram:CityName>Dublin 12</ram:CityName>", ""))
	if len(r.Findings) != 1 || !strings.HasSuffix(r.Findings[0].Message, "; missing: address line 1 (BT-35), city (BT-37).") {
		t.Errorf("findings:\n%s", r)
	}
}

// TestCatalogComplete checks that the catalog lists every rule of the
// package once, in order, the business rules as errors and the
// recommendations as warnings.
func TestCatalogComplete(t *testing.T) {
	want := []string{RuleOrderNumber, RuleSellerAddress, RuleBuyerAddress, RuleCreditNoteType,
		RuleTaxCurrency, RuleTaxPointDate, RuleTaxPointDateCode, RulePrecedingInvoiceDate, RuleTaxRegistration,
		RuleSubdivision, RuleAllowanceReasonCode, RuleAccountingCurrency, RuleChargeReasonCode, RuleExemptionReasonCode}
	var got []string
	for i, r := range Catalog {
		got = append(got, r.ID)
		sev := rules.Warning
		if i < 4 {
			sev = rules.Error
		}
		if r.Description == "" || r.Severity != sev {
			t.Errorf("%s: severity %s, description %q", r.ID, r.Severity, r.Description)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("catalog %v, want %v", got, want)
	}
}
