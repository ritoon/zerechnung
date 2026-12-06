package ie

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/ubl"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

const (
	nonPOUBL = "testdata/ie.nonpo.ubl.xml"
	nonPOCII = "testdata/ie.nonpo.cii.xml"
)

// checkNonPO runs CheckNonPO on an invoice, UBL or CII.
func checkNonPO(t *testing.T, data string) *rules.Report {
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
	CheckNonPO(&rules.Checker{Doc: doc, Report: r, Source: rules.SourceIENonPO})
	return r
}

// The parts of the electricity bill of testdata that the tests change.
const (
	mprnRef    = "<cac:AdditionalDocumentReference>\n    <cbc:ID>10012345678</cbc:ID>\n    <cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>\n  </cac:AdditionalDocumentReference>\n"
	ciiMPRNRef = "<ram:AdditionalReferencedDocument>\n        <ram:IssuerAssignedID>10012345678</ram:IssuerAssignedID>\n        <ram:TypeCode>130</ram:TypeCode>\n      </ram:AdditionalReferencedDocument>\n      "
	nonPOType  = "<cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode>"
	sellerZone = "<cbc:PostalZone>T12 X8Y4</cbc:PostalZone>\n"
	sellerIE   = "<cbc:IdentificationCode>IE</cbc:IdentificationCode>"
	periodEnd  = "<cbc:EndDate>2026-11-21</cbc:EndDate>\n  </cac:InvoicePeriod>\n"
	billingRef = "<cac:BillingReference>\n    <cac:InvoiceDocumentReference>\n      <cbc:ID>ELEC-2026-107733</cbc:ID>\n    </cac:InvoiceDocumentReference>\n  </cac:BillingReference>\n  "
	nonPOVAT   = "<cbc:CompanyID>IE7654321K</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>VAT</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"
	nonPOCatS  = "<cbc:ID>S</cbc:ID>\n        <cbc:Percent>9</cbc:Percent>\n"
	meansTag   = "<cac:PaymentMeans>"
)

// taxRep returns a UBL tax representative in country, with or without its
// post code.
func taxRep(country string, zone bool) string {
	z := ""
	if zone {
		z = "        <cbc:PostalZone>D02 X285</cbc:PostalZone>\n"
	}
	return "<cac:TaxRepresentativeParty>\n    <cac:PartyName>\n      <cbc:Name>Example Tax Agents Limited</cbc:Name>\n    </cac:PartyName>\n    <cac:PostalAddress>\n      <cbc:StreetName>1 Example Quay</cbc:StreetName>\n      <cbc:CityName>Dublin 2</cbc:CityName>\n" + z +
		"      <cac:Country>\n        <cbc:IdentificationCode>" + country + "</cbc:IdentificationCode>\n      </cac:Country>\n    </cac:PostalAddress>\n    <cac:PartyTaxScheme>\n      <cbc:CompanyID>IE1111111A</cbc:CompanyID>\n      <cac:TaxScheme>\n        <cbc:ID>VAT</cbc:ID>\n      </cac:TaxScheme>\n    </cac:PartyTaxScheme>\n  </cac:TaxRepresentativeParty>\n  <cac:PaymentMeans>"
}

// TestNonPOValidInvoices checks that the electricity bills of testdata, a
// credit note of type 381 and a corrected invoice that gives the invoice
// it corrects pass the rules of the CIUS without purchase order.
func TestNonPOValidInvoices(t *testing.T) {
	ublBill := read(t, nonPOUBL)
	for name, doc := range map[string]string{
		nonPOUBL:            ublBill,
		nonPOCII:            read(t, nonPOCII),
		"credit note":       creditNoteOf(t, ublBill, "381"),
		"corrected invoice": edit(t, ublBill, nonPOType, "<cbc:InvoiceTypeCode>384</cbc:InvoiceTypeCode>", "<cac:AccountingSupplierParty>", billingRef+"<cac:AccountingSupplierParty>"),
	} {
		if r := checkNonPO(t, doc); len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", name, r)
		}
	}
}

// TestNonPOFindings breaks one rule at a time, in UBL and in CII, and
// checks the findings, and that the rules of the CIUS without purchase
// order that the CIUS for purchase order based invoices words otherwise
// keep their own meaning.
func TestNonPOFindings(t *testing.T) {
	const (
		orderRef  = "<cac:OrderReference>\n    <cbc:ID>PO-2026-004417</cbc:ID>\n  </cac:OrderReference>\n"
		allowance = "<cac:AllowanceCharge>\n    <cbc:ChargeIndicator>false</cbc:ChargeIndicator>\n    <cbc:AllowanceChargeReasonCode>95</cbc:AllowanceChargeReasonCode>\n    <cbc:AllowanceChargeReason>Discount</cbc:AllowanceChargeReason>\n    <cbc:Amount currencyID=\"EUR\">10.00</cbc:Amount>\n    <cac:TaxCategory>\n      <cbc:ID>S</cbc:ID>\n      <cbc:Percent>9</cbc:Percent>\n      <cac:TaxScheme>\n        <cbc:ID>VAT</cbc:ID>\n      </cac:TaxScheme>\n    </cac:TaxCategory>\n  </cac:AllowanceCharge>\n  <cac:TaxTotal>"
		ciiTaxRep = "</ram:BuyerTradeParty>\n      <ram:SellerTaxRepresentativeTradeParty>\n        <ram:Name>Example Tax Agents Limited</ram:Name>\n        <ram:PostalTradeAddress>\n          <ram:LineOne>1 Example Quay</ram:LineOne>\n          <ram:CountryID>IE</ram:CountryID>\n        </ram:PostalTradeAddress>\n      </ram:SellerTaxRepresentativeTradeParty>"
	)
	err := func(rule string) finding { return finding{rule, rules.Error} }
	warn := func(rule string) finding { return finding{rule, rules.Warning} }
	for _, c := range []struct {
		name  string
		doc   string
		pairs []string
		want  []finding
	}{
		// BR-IE-2: purchase order number, or the MPRN.
		{"MPRN", nonPOUBL, []string{mprnRef, ""}, []finding{err(RuleOrderNumber)}},
		{"MPRN in CII", nonPOCII, []string{ciiMPRNRef, ""}, []finding{err(RuleOrderNumber)}},
		{"empty MPRN", nonPOUBL, []string{"<cbc:ID>10012345678</cbc:ID>", "<cbc:ID> </cbc:ID>"}, []finding{err(RuleOrderNumber)}},
		{"purchase order number instead of the MPRN", nonPOUBL, []string{mprnRef, orderRef}, nil},
		{"seller abroad without MPRN", nonPOUBL, []string{mprnRef, "", sellerIE, "<cbc:IdentificationCode>MT</cbc:IdentificationCode>"}, nil},

		// BR-IE-3, BR-IE-4 and BR-IE-5: postal addresses.
		{"seller post code", nonPOUBL, []string{sellerZone, ""}, []finding{err(RuleSellerAddress)}},
		{"seller street and city in CII", nonPOCII, []string{"<ram:LineOne>Example House, Harbour Road</ram:LineOne>", "", "<ram:CityName>Cork</ram:CityName>", ""}, []finding{err(RuleSellerAddress)}},
		{"seller abroad without post code", nonPOUBL, []string{sellerZone, "", sellerIE, "<cbc:IdentificationCode>MT</cbc:IdentificationCode>"}, nil},
		{"buyer city", nonPOUBL, []string{"<cbc:CityName>Example Town</cbc:CityName>\n", ""}, []finding{err(RuleBuyerAddress)}},
		{"buyer post code in CII", nonPOCII, []string{"<ram:PostcodeCode>A91 K2W3</ram:PostcodeCode>", ""}, []finding{err(RuleBuyerAddress)}},
		{"tax representative post code", nonPOUBL, []string{meansTag, taxRep("IE", false)}, []finding{err(RuleTaxRepAddress)}},
		{"tax representative post code and city in CII", nonPOCII, []string{"</ram:BuyerTradeParty>", ciiTaxRep}, []finding{err(RuleTaxRepAddress)}},
		{"tax representative abroad without post code", nonPOUBL, []string{meansTag, taxRep("GB", false)}, nil},
		{"complete tax representative", nonPOUBL, []string{meansTag, taxRep("IE", true)}, nil},

		// BR-IE-7 and BR-IE-8: invoice type code and its UBL syntax.
		{"partial invoice", nonPOUBL, []string{nonPOType, "<cbc:InvoiceTypeCode>326</cbc:InvoiceTypeCode>"}, []finding{err(RuleTypeCode)}},
		{"commercial invoice in CII", nonPOCII, []string{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>393</ram:TypeCode>"}, []finding{err(RuleTypeCode)}},
		{"self-billed invoice", nonPOUBL, []string{nonPOType, "<cbc:InvoiceTypeCode>389</cbc:InvoiceTypeCode>"}, nil},
		{"credit note in the invoice syntax", nonPOUBL, []string{nonPOType, "<cbc:InvoiceTypeCode>381</cbc:InvoiceTypeCode>"}, []finding{err(RuleCreditNoteType)}},
		{"credit note of type 396", "", []string{"<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>", "<cbc:CreditNoteTypeCode>396</cbc:CreditNoteTypeCode>"}, []finding{err(RuleTypeCode), err(RuleCreditNoteType)}},
		{"invoice in the credit note syntax", "", []string{"<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>", "<cbc:CreditNoteTypeCode>380</cbc:CreditNoteTypeCode>"}, []finding{err(RuleCreditNoteType)}},
		{"credit note in CII", nonPOCII, []string{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>381</ram:TypeCode>"}, nil},

		// BR-IE-9: corrected invoice.
		{"corrected invoice", nonPOUBL, []string{nonPOType, "<cbc:InvoiceTypeCode>384</cbc:InvoiceTypeCode>"}, []finding{err(RulePrecedingInvoice)}},
		{"corrected invoice in CII", nonPOCII, []string{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>384</ram:TypeCode>"}, []finding{err(RulePrecedingInvoice)}},
		{"corrected invoice from abroad", nonPOUBL, []string{nonPOType, "<cbc:InvoiceTypeCode>384</cbc:InvoiceTypeCode>", sellerIE, "<cbc:IdentificationCode>MT</cbc:IdentificationCode>"}, nil},

		// BR-IE-12: payment means.
		{"debit transfer", nonPOUBL, []string{"<cbc:PaymentMeansCode>58</cbc:PaymentMeansCode>", "<cbc:PaymentMeansCode>31</cbc:PaymentMeansCode>"}, []finding{err(RulePaymentMeans)}},
		{"instrument not defined in CII", nonPOCII, []string{"<ram:TypeCode>58</ram:TypeCode>", "<ram:TypeCode>1</ram:TypeCode>"}, []finding{err(RulePaymentMeans)}},
		{"SEPA direct debit", nonPOUBL, []string{"<cbc:PaymentMeansCode>58</cbc:PaymentMeansCode>", "<cbc:PaymentMeansCode>59</cbc:PaymentMeansCode>"}, nil},
		{"debit transfer from abroad", nonPOUBL, []string{"<cbc:PaymentMeansCode>58</cbc:PaymentMeansCode>", "<cbc:PaymentMeansCode>31</cbc:PaymentMeansCode>", sellerIE, "<cbc:IdentificationCode>MT</cbc:IdentificationCode>"}, nil},

		// Recommendations.
		{"VAT accounting currency", nonPOUBL, []string{"<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>\n", "<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>\n  <cbc:TaxCurrencyCode>GBP</cbc:TaxCurrencyCode>\n", "<cac:LegalMonetaryTotal>", "<cac:TaxTotal>\n    <cbc:TaxAmount currencyID=\"GBP\">32.50</cbc:TaxAmount>\n  </cac:TaxTotal>\n  <cac:LegalMonetaryTotal>"}, []finding{warn(RuleTaxCurrency)}},
		{"VAT point date", nonPOUBL, []string{"<cbc:DocumentCurrencyCode>", "<cbc:TaxPointDate>2026-11-21</cbc:TaxPointDate>\n  <cbc:DocumentCurrencyCode>"}, []finding{warn(RuleTaxPointDate)}},
		{"VAT point date code", nonPOUBL, []string{periodEnd, "<cbc:EndDate>2026-11-21</cbc:EndDate>\n    <cbc:DescriptionCode>35</cbc:DescriptionCode>\n  </cac:InvoicePeriod>\n"}, []finding{warn(RuleTaxPointDateCode)}},
		{"invoice note subject code", nonPOUBL, []string{"<cbc:Note>MPRN address", "<cbc:Note>#AAI#MPRN address"}, []finding{warn(RuleNoteSubject)}},
		{"invoice note subject code in CII", nonPOCII, []string{"</ram:Content>", "</ram:Content>\n      <ram:SubjectCode>AAI</ram:SubjectCode>"}, []finding{warn(RuleNoteSubject)}},
		{"preceding invoice issue date", nonPOUBL, []string{"<cac:AccountingSupplierParty>", strings.Replace(billingRef, "</cbc:ID>\n", "</cbc:ID>\n      <cbc:IssueDate>2026-09-24</cbc:IssueDate>\n", 1) + "<cac:AccountingSupplierParty>"}, []finding{warn(RulePrecedingInvoiceDate)}},
		{"seller tax registration", nonPOUBL, []string{nonPOVAT, nonPOVAT + "      <cac:PartyTaxScheme>\n        <cbc:CompanyID>7654321K</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>TAX</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"}, []finding{warn(RuleTaxRegistration)}},
		{"seller country subdivision", nonPOUBL, []string{sellerZone, sellerZone + "        <cbc:CountrySubentity>Co. Cork</cbc:CountrySubentity>\n"}, []finding{warn(RuleSubdivision)}},
		{"VAT exemption reason code", nonPOUBL, []string{nonPOCatS, nonPOCatS + "        <cbc:TaxExemptionReasonCode>VATEX-EU-79-C</cbc:TaxExemptionReasonCode>\n"}, []finding{warn(RuleExemptionReasonCode)}},
		{"allowance reason code, not discouraged", nonPOUBL, []string{"<cac:TaxTotal>", allowance}, nil},
	} {
		var doc string
		if c.doc == "" {
			doc = edit(t, creditNoteOf(t, read(t, nonPOUBL), "381"), c.pairs...)
		} else {
			doc = edit(t, read(t, c.doc), c.pairs...)
		}
		r := checkNonPO(t, doc)
		var got []finding
		for _, f := range r.Findings {
			got = append(got, finding{f.Rule, f.Severity})
			if f.Source != rules.SourceIENonPO || !strings.HasPrefix(f.Message, "["+f.Rule+"] ") {
				t.Errorf("%s: source %q, message %q", c.name, f.Source, f.Message)
			}
			if c.doc != nonPOCII && (f.Line == 0 || strings.Contains(f.Path, "rsm:") || strings.Contains(f.Path, "ram:")) {
				t.Errorf("%s: %s is not located in the UBL document: %s, line %d", c.name, f.Rule, f.Path, f.Line)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v\n%s", c.name, got, c.want, r)
		}
	}
}

// TestPurchaseOrderRules checks that the electricity bill, which follows
// the CIUS without purchase order, does not follow the CIUS for purchase
// order based invoices: its BR-IE-2 asks for the purchase order number.
func TestPurchaseOrderRules(t *testing.T) {
	r := check(t, read(t, nonPOUBL))
	if len(r.Findings) != 1 || r.Findings[0].Rule != RuleOrderNumber {
		t.Errorf("findings:\n%s", r)
	}
}

// TestNonPOCatalogComplete checks that the catalog lists every rule of the
// CIUS without purchase order once, in order, the business rules as
// errors and the recommendations as warnings, that the rules it shares
// with the CIUS for purchase order based invoices have the same severity,
// and the same text where the two CIUS give the same.
func TestNonPOCatalogComplete(t *testing.T) {
	want := []string{RuleOrderNumber, RuleSellerAddress, RuleBuyerAddress, RuleTaxRepAddress, RuleTypeCode,
		RuleCreditNoteType, RulePrecedingInvoice, RulePaymentMeans,
		RuleTaxCurrency, RuleTaxPointDate, RuleTaxPointDateCode, RuleNoteSubject, RulePrecedingInvoiceDate,
		RuleTaxRegistration, RuleSubdivision, RuleExemptionReasonCode}
	po := map[string]rules.RuleInfo{}
	for _, r := range Catalog {
		po[r.ID] = r
	}
	var got []string
	for i, r := range NonPOCatalog {
		got = append(got, r.ID)
		sev := rules.Warning
		if i < 8 {
			sev = rules.Error
		}
		if r.Description == "" || r.Severity != sev {
			t.Errorf("%s: severity %s, description %q", r.ID, r.Severity, r.Description)
		}
		p, ok := po[r.ID]
		switch {
		case !ok:
		case p.Severity != r.Severity:
			t.Errorf("%s: severity %s, %s in the CIUS for purchase order based invoices", r.ID, r.Severity, p.Severity)
		case (p.Description == r.Description) != (sev == rules.Warning || r.ID == RuleBuyerAddress):
			t.Errorf("%s: %q, %q in the CIUS for purchase order based invoices", r.ID, r.Description, p.Description)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("catalog %v, want %v", got, want)
	}
}
