package rs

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

// The fictitious invoices of testdata: a commercial invoice in RSD to a user
// of public funds, a credit note, a final invoice in EUR with the extension.
const (
	rsInvoice  = "testdata/rs.ubl.xml"
	rsCredit   = "testdata/rs-cn.ubl.xml"
	rsExtended = "testdata/rs-eur.ubl.xml"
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
	Check(&rules.Checker{Doc: doc, Report: r, Source: rules.SourceRS})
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

// TestValidInvoices checks that the Serbian invoices of testdata pass the
// rules.
func TestValidInvoices(t *testing.T) {
	for _, f := range []string{rsInvoice, rsCredit, rsExtended} {
		if r := check(t, read(t, f)); len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", f, r)
		}
	}
}

type finding struct {
	rule     string
	severity rules.Severity
}

// TestFindings breaks one requirement at a time and checks the findings.
func TestFindings(t *testing.T) {
	const (
		period      = "<cac:InvoicePeriod>\n    <cbc:DescriptionCode>35</cbc:DescriptionCode>\n  </cac:InvoicePeriod>\n"
		cnCurrency  = "<cbc:DocumentCurrencyCode>RSD</cbc:DocumentCurrencyCode>\n"
		cnLineCat   = "<cac:ClassifiedTaxCategory>\n        <cbc:ID>S</cbc:ID>\n        <cbc:Percent>20</cbc:Percent>"
		cnReference = "<cac:BillingReference>\n    <cac:InvoiceDocumentReference>\n      <cbc:ID>RS-2026-0031</cbc:ID>\n      <cbc:IssueDate>2026-11-02</cbc:IssueDate>\n    </cac:InvoiceDocumentReference>\n  </cac:BillingReference>\n"
		cnPeriod    = "<cac:InvoicePeriod>\n    <cbc:StartDate>2026-11-01</cbc:StartDate>\n    <cbc:EndDate>2026-11-30</cbc:EndDate>\n  </cac:InvoicePeriod>\n"
		delivery    = "<cac:Delivery>\n    <cbc:ActualDeliveryDate>2026-11-14</cbc:ActualDeliveryDate>\n  </cac:Delivery>\n"
		dueDate     = "<cbc:DueDate>2026-12-16</cbc:DueDate>\n"
		jbkjs       = "<cbc:ID>JBKJS:12345</cbc:ID>"
		sellerVAT   = "<cac:PartyTaxScheme>\n        <cbc:CompanyID>RS105678901</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>VAT</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"
		buyerVAT    = "<cac:PartyTaxScheme>\n        <cbc:CompanyID>RS102345678</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>VAT</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"
		status      = "<cac:PartyTaxScheme>\n        <cbc:CompanyID>VAT</cbc:CompanyID>\n        <cac:TaxScheme>\n          <cbc:ID>RS-VAT-STATUS</cbc:ID>\n        </cac:TaxScheme>\n      </cac:PartyTaxScheme>\n"
		taxRep      = "<cac:TaxRepresentativeParty>\n    <cac:PartyName><cbc:Name>Primer zastupnik</cbc:Name></cac:PartyName>\n    <cac:PostalAddress><cbc:CityName>Beograd</cbc:CityName><cbc:PostalZone>11070</cbc:PostalZone><cac:Country><cbc:IdentificationCode>RS</cbc:IdentificationCode></cac:Country></cac:PostalAddress>\n    <cac:PartyTaxScheme><cbc:CompanyID>RS109876543</cbc:CompanyID><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>\n  </cac:TaxRepresentativeParty>\n  <cac:Delivery>"
		line2       = "<cbc:Name>Stručna literatura</cbc:Name>\n      <cac:ClassifiedTaxCategory>\n        <cbc:ID>S</cbc:ID>\n        <cbc:Percent>10</cbc:Percent>"
		subtotal2   = "<cbc:TaxAmount currencyID=\"RSD\">500.00</cbc:TaxAmount>\n      <cac:TaxCategory>\n        <cbc:ID>S</cbc:ID>\n        <cbc:Percent>10</cbc:Percent>"
		remittance  = "<cbc:PaymentID>(mod97) 42-2026-0042</cbc:PaymentID>"
		rsdSubtotal = "<cac:TaxSubtotal>\n      <cbc:TaxableAmount currencyID=\"RSD\">117200.00</cbc:TaxableAmount>\n      <cbc:TaxAmount currencyID=\"RSD\">23440.00</cbc:TaxAmount>\n      <cac:TaxCategory>\n        <cbc:ID>S</cbc:ID>\n        <cbc:Percent>20</cbc:Percent>"
		rsdEnd      = "\n        <cac:TaxScheme>\n          <cbc:ID>VAT</cbc:ID>\n        </cac:TaxScheme>\n      </cac:TaxCategory>\n    </cac:TaxSubtotal>\n"
	)
	// exempt returns the second VAT breakdown of rsInvoice with category
	// cat, rate pct and, when code is not empty, the exemption reason code.
	exempt := func(cat, pct, code string) string {
		s := "<cbc:TaxAmount currencyID=\"RSD\">500.00</cbc:TaxAmount>\n      <cac:TaxCategory>\n        <cbc:ID>" + cat + "</cbc:ID>\n        <cbc:Percent>" + pct + "</cbc:Percent>"
		if code != "" {
			s += "\n        <cbc:TaxExemptionReasonCode>" + code + "</cbc:TaxExemptionReasonCode>"
		}
		return s
	}
	err := func(rule string) finding { return finding{rule, rules.Error} }
	warn := func(rule string) finding { return finding{rule, rules.Warning} }
	for _, c := range []struct {
		name  string
		file  string
		pairs []string
		want  []finding
	}{
		// RS-02 to RS-04: specification identifier, type code, VAT point date.
		{"other version", rsInvoice, []string{"srbdt:2022<", "srbdt:2021<"}, []finding{err(RuleSpecification)}},
		{"misspelled identifier of the specification", rsInvoice, []string{"2017#compliant#urn:mfin", "2017#compliantt#urn:mfin"}, []finding{err(RuleSpecification)}},
		{"unknown extension", rsCredit, []string{"srbdtext:2022", "srbdtext:2023"}, []finding{err(RuleSpecification)}},
		{"corrective invoice", rsInvoice, []string{"<cbc:InvoiceTypeCode>380", "<cbc:InvoiceTypeCode>384"}, []finding{err(RuleTypeCode)}},
		{"credit note 261", rsCredit, []string{"<cbc:CreditNoteTypeCode>381", "<cbc:CreditNoteTypeCode>261"}, []finding{err(RuleTypeCode)}},
		{"VAT point date", rsInvoice, []string{cnCurrency, "<cbc:TaxPointDate>2026-11-14</cbc:TaxPointDate>\n  " + cnCurrency}, []finding{err(RuleTaxPointDate)}},

		// RS-05, RS-06: VAT point date code.
		{"no VAT point date code", rsInvoice, []string{period, ""}, []finding{err(RuleTaxPointCode)}},
		{"VAT point date code 1", rsInvoice, []string{">35</cbc:DescriptionCode>", ">1</cbc:DescriptionCode>"}, []finding{err(RuleTaxPointCode)}},
		{"VAT point date code without standard rate", rsCredit, []string{cnLineCat, "<cac:ClassifiedTaxCategory>\n        <cbc:ID>E</cbc:ID>\n        <cbc:Percent>0</cbc:Percent>", cnCurrency, cnCurrency + "  <cac:InvoicePeriod>\n    <cbc:DescriptionCode>3</cbc:DescriptionCode>\n  </cac:InvoicePeriod>\n"}, []finding{err(RuleTaxPointNotNeeded)}},
		{"credit note at the standard rate with a VAT point date code", rsCredit, []string{cnCurrency, cnCurrency + "  <cac:InvoicePeriod>\n    <cbc:DescriptionCode>3</cbc:DescriptionCode>\n  </cac:InvoicePeriod>\n"}, nil},

		// RS-07 to RS-10: dates.
		{"advance invoice without payment date", rsInvoice, []string{"<cbc:InvoiceTypeCode>380", "<cbc:InvoiceTypeCode>386", ">35</cbc:DescriptionCode>", ">432</cbc:DescriptionCode>", dueDate, ""}, []finding{err(RuleAdvanceDueDate)}},
		{"advance invoice paid after its issue", rsInvoice, []string{"<cbc:InvoiceTypeCode>380", "<cbc:InvoiceTypeCode>386", ">35</cbc:DescriptionCode>", ">432</cbc:DescriptionCode>"}, []finding{err(RuleFutureDate)}},
		{"advance invoice paid before its issue", rsInvoice, []string{"<cbc:InvoiceTypeCode>380", "<cbc:InvoiceTypeCode>386", ">35</cbc:DescriptionCode>", ">432</cbc:DescriptionCode>", dueDate, "<cbc:DueDate>2026-11-10</cbc:DueDate>\n"}, nil},
		{"credit note by the date of the supply", rsCredit, []string{cnCurrency, cnCurrency + "  <cac:InvoicePeriod>\n    <cbc:DescriptionCode>35</cbc:DescriptionCode>\n  </cac:InvoicePeriod>\n"}, []finding{err(RuleDeliveryDate)}},
		{"debit note by cash accounting", rsInvoice, []string{"<cbc:InvoiceTypeCode>380", "<cbc:InvoiceTypeCode>383", ">35</cbc:DescriptionCode>", ">432</cbc:DescriptionCode>", delivery, "", "<cac:ContractDocumentReference>", "<cac:BillingReference><cac:InvoiceDocumentReference><cbc:ID>RS-2026-0031</cbc:ID><cbc:IssueDate>2026-11-02</cbc:IssueDate></cac:InvoiceDocumentReference></cac:BillingReference>\n  <cac:ContractDocumentReference>"}, []finding{err(RuleDeliveryDate)}},
		{"invoice without delivery date", rsInvoice, []string{delivery, ""}, []finding{err(RuleInvoiceDelivery)}},
		{"delivery after the issue", rsInvoice, []string{"2026-11-14</cbc:ActualDeliveryDate>", "2026-11-20</cbc:ActualDeliveryDate>"}, []finding{err(RuleFutureDate)}},

		// RS-11 to RS-13: references.
		{"JBKJS of the procurement of four digits", rsInvoice, []string{"JN-JBKJS:10521-7/2026", "JN-JBKJS:1052"}, []finding{err(RuleProcurement)}},
		{"JBKJS of the procurement without hyphen", rsInvoice, []string{"JN-JBKJS:10521-7/2026", "JN-JBKJS:105217/2026"}, []finding{err(RuleProcurement)}},
		{"JBKJS of the procurement alone", rsInvoice, []string{"JN-JBKJS:10521-7/2026", "JN-JBKJS:10521"}, nil},
		{"preceding invoice without issue date", rsCredit, []string{"      <cbc:IssueDate>2026-11-02</cbc:IssueDate>\n", ""}, []finding{err(RulePrecedingDate)}},
		{"credit note without preceding invoice", rsCredit, []string{cnReference, ""}, []finding{err(RuleCorrection)}},
		{"credit note of a period", rsCredit, []string{cnReference, cnPeriod}, nil},
		{"credit note of invoices and of a period", rsCredit, []string{cnReference, cnPeriod + cnReference}, []finding{err(RuleCorrection)}},
		{"debit note without preceding invoice", rsInvoice, []string{"<cbc:InvoiceTypeCode>380", "<cbc:InvoiceTypeCode>383"}, []finding{err(RuleCorrection)}},

		// RS-14, RS-15: JBKJS.
		{"JBKJS of four digits", rsInvoice, []string{jbkjs, "<cbc:ID>JBKJS:1234</cbc:ID>"}, []finding{err(RuleJBKJS)}},
		{"JBKJS with a scheme", rsInvoice, []string{jbkjs, `<cbc:ID schemeID="0088">JBKJS:12345</cbc:ID>`}, []finding{err(RuleJBKJS)}},
		{"two JBKJS", rsInvoice, []string{jbkjs, jbkjs + "\n      </cac:PartyIdentification>\n      <cac:PartyIdentification>\n        <cbc:ID>JBKJS:54321</cbc:ID>"}, []finding{err(RuleJBKJSOnce)}},
		{"other identifier of the buyer", rsInvoice, []string{jbkjs, `<cbc:ID schemeID="0088">5790000435968</cbc:ID>`}, nil},

		// RS-16, RS-17: legal registration identifiers.
		{"seller legal registration identifier", rsInvoice, []string{"<cbc:CompanyID>21034567</cbc:CompanyID>\n", ""}, []finding{err(RuleLegalID)}},
		{"buyer legal registration identifier", rsCredit, []string{"<cbc:CompanyID>1505980710012</cbc:CompanyID>\n", ""}, []finding{err(RuleLegalID)}},
		{"payee legal registration identifier", rsInvoice, []string{"<cbc:CompanyID>20876543</cbc:CompanyID>", ""}, []finding{err(RuleLegalID)}},
		{"seller abroad", rsInvoice, []string{"<cbc:CompanyID>21034567</cbc:CompanyID>\n", "", "<cbc:IdentificationCode>RS</cbc:IdentificationCode>", "<cbc:IdentificationCode>DE</cbc:IdentificationCode>"}, nil},
		{"matični broj of seven digits", rsInvoice, []string{"<cbc:CompanyID>21034567</cbc:CompanyID>", "<cbc:CompanyID>2103456</cbc:CompanyID>"}, []finding{err(RuleLegalIDFormat)}},
		{"legal registration identifier with a scheme", rsInvoice, []string{"<cbc:CompanyID>07654321</cbc:CompanyID>", `<cbc:CompanyID schemeID="0088">07654321</cbc:CompanyID>`}, []finding{err(RuleLegalIDFormat)}},
		{"payee legal registration identifier of letters", rsInvoice, []string{"<cbc:CompanyID>20876543</cbc:CompanyID>", "<cbc:CompanyID>20-876543</cbc:CompanyID>"}, []finding{err(RuleLegalIDFormat)}},
		{"payee abroad", rsInvoice, []string{"<cbc:CompanyID>20876543</cbc:CompanyID>", `<cbc:CompanyID schemeID="0060">123456789</cbc:CompanyID>`}, nil},

		// RS-18, RS-19: VAT identifiers.
		{"seller VAT identifier", rsInvoice, []string{sellerVAT, ""}, []finding{err(RuleVATID)}},
		{"buyer VAT identifier", rsInvoice, []string{buyerVAT, ""}, []finding{err(RuleVATID)}},
		{"VAT identifier of eight digits", rsInvoice, []string{"<cbc:CompanyID>RS105678901</cbc:CompanyID>", "<cbc:CompanyID>RS10567890</cbc:CompanyID>"}, []finding{err(RuleVATIDFormat)}},
		{"VAT identifier without RS", rsInvoice, []string{"<cbc:CompanyID>RS102345678</cbc:CompanyID>", "<cbc:CompanyID>102345678</cbc:CompanyID>"}, []finding{err(RuleVATIDFormat)}},
		{"tax representative", rsInvoice, []string{"<cac:Delivery>", taxRep}, nil},
		{"VAT identifier of the tax representative", rsInvoice, []string{"<cac:Delivery>", strings.Replace(taxRep, "RS109876543", "RS1098", 1)}, []finding{err(RuleVATIDFormat)}},

		// RS-20, RS-21: VAT status.
		{"VAT status", rsInvoice, []string{status, ""}, []finding{warn(RuleVATStatus)}},
		{"VAT status PDV", rsInvoice, []string{"<cbc:CompanyID>VAT</cbc:CompanyID>", "<cbc:CompanyID>PDV</cbc:CompanyID>"}, []finding{err(RuleVATStatusValue)}},
		{"seller outside VAT", rsInvoice, []string{"<cbc:CompanyID>VAT</cbc:CompanyID>", "<cbc:CompanyID>NO-VAT</cbc:CompanyID>"}, nil},

		// RS-22 to RS-24: electronic addresses.
		{"seller electronic address of scheme 0088", rsInvoice, []string{`<cbc:EndpointID schemeID="9948">105678901`, `<cbc:EndpointID schemeID="0088">105678901`}, []finding{err(RuleEndpoint)}},
		{"buyer electronic address", rsInvoice, []string{"<cbc:EndpointID schemeID=\"9948\">102345678</cbc:EndpointID>\n", ""}, []finding{err(RuleEndpoint)}},
		{"PIB of eight digits", rsInvoice, []string{">105678901</cbc:EndpointID>", ">10567890</cbc:EndpointID>"}, []finding{err(RuleEndpointFormat)}},
		{"electronic address of another PIB", rsInvoice, []string{">102345678</cbc:EndpointID>", ">102345679</cbc:EndpointID>"}, []finding{err(RuleEndpointVATID)}},

		// RS-25 to RS-28: postal addresses and tax representative.
		{"seller city", rsInvoice, []string{"<cbc:CityName>Beograd</cbc:CityName>\n", ""}, []finding{err(RuleSellerAddress)}},
		{"seller post code", rsInvoice, []string{"<cbc:PostalZone>11000</cbc:PostalZone>\n", ""}, []finding{err(RuleSellerAddress)}},
		{"buyer city", rsInvoice, []string{"<cbc:CityName>Novi Sad</cbc:CityName>\n", ""}, []finding{err(RuleBuyerCity)}},
		{"buyer post code", rsInvoice, []string{"<cbc:PostalZone>21000</cbc:PostalZone>\n", ""}, []finding{warn(RuleBuyerPostCode)}},
		{"tax representative without city and post code", rsInvoice, []string{"<cac:Delivery>", strings.Replace(taxRep, "<cbc:CityName>Beograd</cbc:CityName><cbc:PostalZone>11070</cbc:PostalZone>", "", 1)}, []finding{err(RuleTaxRepresentative)}},

		// RS-29 to RS-32: VAT categories and exemption reason codes.
		{"category K", rsInvoice, []string{line2, strings.Replace(line2, "<cbc:ID>S</cbc:ID>", "<cbc:ID>K</cbc:ID>", 1)}, []finding{err(RuleCategory)}},
		{"rate 8", rsInvoice, []string{line2, strings.Replace(line2, ">10<", ">8<", 1)}, []finding{err(RuleRate)}},
		{"rate 10.00", rsInvoice, []string{line2, strings.Replace(line2, ">10<", ">10.00<", 1)}, nil},
		{"reverse charge at 0 %", rsInvoice, []string{line2, strings.Replace(strings.Replace(line2, ">S<", ">AE<", 1), ">10<", ">0<", 1)}, []finding{err(RuleRate)}},
		{"code of category E for category Z", rsInvoice, []string{subtotal2, exempt("Z", "0", "PDV-RS-25-1-1")}, []finding{err(RuleExemptionCode)}},
		{"code of category Z", rsInvoice, []string{subtotal2, exempt("Z", "0", "PDV-RS-24-1-1")}, nil},
		{"code of AE20 for AE10", rsInvoice, []string{subtotal2, exempt("AE", "10", "PDV-RS-36b-6")}, []finding{err(RuleExemptionCode)}},
		{"code of AE20", rsInvoice, []string{subtotal2, exempt("AE", "20", "PDV-RS-36b-6")}, nil},
		{"code of VATEX", rsInvoice, []string{subtotal2, exempt("E", "0", "VATEX-EU-132")}, []finding{err(RuleExemptionCode)}},
		{"category Z without code", rsInvoice, []string{subtotal2, exempt("Z", "0", "")}, []finding{err(RuleExemptionRequired)}},

		// RS-33, RS-34: currencies.
		{"VAT in EUR", rsInvoice, []string{cnCurrency, cnCurrency + "  <cbc:TaxCurrencyCode>EUR</cbc:TaxCurrencyCode>\n"}, []finding{err(RuleTaxCurrency)}},
		{"invoice in EUR without VAT currency", rsExtended, []string{"<cbc:TaxCurrencyCode>RSD</cbc:TaxCurrencyCode>\n", ""}, []finding{err(RuleTaxCurrency)}},
		{"no VAT breakdown in RSD", rsExtended, []string{rsdSubtotal + rsdEnd, ""}, []finding{err(RuleRSDBreakdown)}},
		{"VAT breakdown in RSD of another rate", rsExtended, []string{rsdSubtotal, strings.Replace(rsdSubtotal, ">20<", ">10<", 1)}, []finding{err(RuleRSDBreakdown)}},

		// RS-35, RS-36: classification and remittance information.
		{"new building of scheme STI", rsInvoice, []string{`listID="GN"`, `listID="STI"`}, []finding{err(RuleBuilding)}},
		{"space before the model", rsInvoice, []string{remittance, "<cbc:PaymentID>(mod 97) 42-2026-0042</cbc:PaymentID>"}, []finding{err(RuleRemittance)}},
		{"no space after the model", rsInvoice, []string{remittance, "<cbc:PaymentID>(mod97)42-2026-0042</cbc:PaymentID>"}, []finding{err(RuleRemittance)}},
		{"reference without model", rsInvoice, []string{remittance, "<cbc:PaymentID>97 42-2026-0042</cbc:PaymentID>"}, nil},

		// RS-37, RS-38: extension.
		{"deducted advance invoice not referenced", rsExtended, []string{"<cbc:ID>AV-2026-0007</cbc:ID>", "<cbc:ID>AV-2026-0008</cbc:ID>"}, []finding{err(RulePrepayment)}},
		{"deducted advance invoice of the misspelled element", rsExtended, []string{"<cbc:ID>AV-2026-0007</cbc:ID>", "<cbc:ID>AV-2026-0008</cbc:ID>", "sbt:InvoicedPrepaymentAmount>", "sbt:InvoicedPrepaymentAmmount>", "sbt:InvoicedPrepaymentAmount>", "sbt:InvoicedPrepaymentAmmount>"}, []finding{err(RulePrepayment)}},
		{"reduced total", rsExtended, []string{`<cbc:TaxInclusiveAmount currencyID="EUR">600.00</cbc:TaxInclusiveAmount>`, `<cbc:TaxInclusiveAmount currencyID="EUR">500.00</cbc:TaxInclusiveAmount>`}, []finding{err(RuleReducedTotal)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := check(t, edit(t, read(t, c.file), c.pairs...))
			var got []finding
			for _, f := range r.Findings {
				got = append(got, finding{f.Rule, f.Severity})
				if f.Source != rules.SourceRS || f.Path == "" || f.Line == 0 || f.Message == "" {
					t.Errorf("finding without source, location or message: %+v", f)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v\n%s", got, c.want, r)
			}
		})
	}
}

// TestCII checks that a CII invoice declaring the Serbian CIUS gets RS-01
// and nothing else.
func TestCII(t *testing.T) {
	const cii = `<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100">
  <rsm:ExchangedDocumentContext>
    <ram:GuidelineSpecifiedDocumentContextParameter>
      <ram:ID>urn:cen.eu:en16931:2017#compliant#urn:mfin.gov.rs:srbdt:2022</ram:ID>
    </ram:GuidelineSpecifiedDocumentContextParameter>
  </rsm:ExchangedDocumentContext>
</rsm:CrossIndustryInvoice>`
	r := check(t, cii)
	if len(r.Findings) != 1 || r.Findings[0].Rule != RuleSyntax || r.Findings[0].Severity != rules.Error {
		t.Errorf("got:\n%s", r)
	}
	Check(nil)
	Check(&rules.Checker{Report: &rules.Report{}})
}

// TestCatalog checks that the catalog lists each rule once, with a
// description, and every rule constant.
func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, ri := range Catalog {
		if seen[ri.ID] || ri.Description == "" || !strings.HasPrefix(ri.ID, "RS-") {
			t.Errorf("rule %+v", ri)
		}
		seen[ri.ID] = true
	}
	if len(Catalog) != 38 {
		t.Errorf("%d rules, want 38", len(Catalog))
	}
	for k, list := range exemptionCodes {
		for _, code := range list {
			if !strings.HasPrefix(code, "PDV-RS-") {
				t.Errorf("%s: code %q", k, code)
			}
		}
	}
}
