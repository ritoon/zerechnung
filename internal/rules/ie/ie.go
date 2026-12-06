package ie

import (
	"strings"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// Rule identifiers, as in the CIUS of the Irish local government. Its two
// CIUS, for purchase order based invoices (Check, Catalog) and for invoices
// without purchase order (CheckNonPO, NonPOCatalog), share their
// identifiers; BR-IE-2, BR-IE-3 and BR-IE-8 do not say the same in both.
const (
	RuleOrderNumber          = "BR-IE-2"  // purchase order number; or MPRN, without purchase order
	RuleSellerAddress        = "BR-IE-3"  // address line 1, post code and city of the seller
	RuleBuyerAddress         = "BR-IE-4"  // address line 1, post code and city of an Irish buyer
	RuleTaxRepAddress        = "BR-IE-5"  // address line 1, post code and city of an Irish tax representative, without purchase order
	RuleTypeCode             = "BR-IE-7"  // invoice type codes 380, 384, 389 and 381, without purchase order
	RuleCreditNoteType       = "BR-IE-8"  // credit note of type 381; UBL syntax of the type code, without purchase order
	RulePrecedingInvoice     = "BR-IE-9"  // preceding invoice reference of a corrected invoice, without purchase order
	RulePaymentMeans         = "BR-IE-12" // payment means type codes, without purchase order
	RuleTaxCurrency          = "BR-IE-19" // VAT accounting currency code discouraged
	RuleTaxPointDate         = "BR-IE-20" // VAT point date discouraged
	RuleTaxPointDateCode     = "BR-IE-21" // VAT point date code discouraged
	RuleNoteSubject          = "BR-IE-22" // invoice note subject code discouraged, without purchase order
	RulePrecedingInvoiceDate = "BR-IE-24" // preceding invoice issue date discouraged
	RuleTaxRegistration      = "BR-IE-25" // seller tax registration identifier discouraged
	RuleSubdivision          = "BR-IE-28" // country subdivision discouraged
	RuleAllowanceReasonCode  = "BR-IE-32" // allowance reason code discouraged
	RuleAccountingCurrency   = "BR-IE-33" // VAT total in accounting currency discouraged
	RuleChargeReasonCode     = "BR-IE-34" // charge reason code discouraged
	RuleExemptionReasonCode  = "BR-IE-35" // VAT exemption reason code discouraged
)

// The texts of the rules that both CIUS give in the same words.
const (
	textBuyerAddress         = "If the seller is located in Ireland (BT-40 = IE), for Irish buyers (BT-55 = IE) the buyer postal address (BG-8) must contain the address line 1 (BT-50), the post code (BT-53) and the city (BT-52)."
	textTaxCurrency          = "The use of the VAT accounting currency code (BT-6) is not recommended."
	textTaxPointDate         = "The use of the value added tax point date (BT-7) is discouraged and, if it is used, it is ignored."
	textTaxPointDateCode     = "The use of the value added tax point date code (BT-8) is discouraged and, if it is used, it is ignored."
	textPrecedingInvoiceDate = "The use of the preceding invoice issue date (BT-26) is not recommended."
	textTaxRegistration      = "The use of the seller tax registration identifier (BT-32) is not recommended because it does not apply to Irish suppliers."
	textSubdivision          = "In Ireland, the country subdivision (BT-39, BT-54, BT-68, BT-79) is not used. The use is not recommended, but is allowed."
	textExemptionReasonCode  = "The use of the VAT exemption reason code (BT-121) is not recommended."
	textAllowanceReasonCode  = "The use of an allowance reason code (BT-98, BT-140) is not recommended."
	textAccountingCurrency   = "The use of the invoice total VAT amount in accounting currency (BT-111) is not recommended."
	textChargeReasonCode     = "The use of a charge reason code (BT-105, BT-145) is not recommended."
)

// Catalog lists the rules of Check: the business rules of the CIUS for
// purchase order based invoices (errors) and its recommendations
// (warnings).
var Catalog = []rules.RuleInfo{
	{ID: RuleOrderNumber, Severity: rules.Error, Description: "The invoice must contain the purchase order number (BT-13)."},
	{ID: RuleSellerAddress, Severity: rules.Error, Description: "The seller postal address (BG-5) must contain, at a minimum, the address line 1 (BT-35), the post code (BT-38) and the city (BT-37)."},
	{ID: RuleBuyerAddress, Severity: rules.Error, Description: textBuyerAddress},
	{ID: RuleCreditNoteType, Severity: rules.Error, Description: "A credit note shall only have an invoice type code (BT-3) of 381."},
	{ID: RuleTaxCurrency, Severity: rules.Warning, Description: textTaxCurrency},
	{ID: RuleTaxPointDate, Severity: rules.Warning, Description: textTaxPointDate},
	{ID: RuleTaxPointDateCode, Severity: rules.Warning, Description: textTaxPointDateCode},
	{ID: RulePrecedingInvoiceDate, Severity: rules.Warning, Description: textPrecedingInvoiceDate},
	{ID: RuleTaxRegistration, Severity: rules.Warning, Description: textTaxRegistration},
	{ID: RuleSubdivision, Severity: rules.Warning, Description: textSubdivision},
	{ID: RuleAllowanceReasonCode, Severity: rules.Warning, Description: textAllowanceReasonCode},
	{ID: RuleAccountingCurrency, Severity: rules.Warning, Description: textAccountingCurrency},
	{ID: RuleChargeReasonCode, Severity: rules.Warning, Description: textChargeReasonCode},
	{ID: RuleExemptionReasonCode, Severity: rules.Warning, Description: textExemptionReasonCode},
}

// creditNoteTypes are the type codes (BT-3) of the credit notes of EN 16931,
// those that the CEN artefacts admit in a UBL CreditNote.
const creditNoteTypes = " 81 83 261 262 296 308 381 396 420 458 502 503 532 "

// Check runs the rules of the CIUS of the Irish local government for
// purchase order based invoices on c.Doc and records the findings in
// c.Report.
func Check(c *rules.Checker) {
	if c == nil || c.Doc == nil || c.Doc.Root == nil {
		return
	}
	d := c.Doc
	agr := d.Agreement
	seller, buyer := agr.Elem("SellerTradeParty"), agr.Elem("BuyerTradeParty")

	// BR-IE-2: purchase order number.
	if agr.Value("BuyerOrderReferencedDocument/IssuerAssignedID") == "" {
		c.Fail(RuleOrderNumber, rules.Error, or(agr.Elem("BuyerOrderReferencedDocument"), or(agr, d.Root)), "[%s] The invoice must contain the purchase order number (BT-13).", RuleOrderNumber)
	}

	// BR-IE-3 and BR-IE-4: postal addresses.
	checkAddress(c, RuleSellerAddress, seller, or(agr, d.Root), "seller", "BT-35", "BT-38", "BT-37")
	if country(seller) == "IE" && country(buyer) == "IE" {
		checkAddress(c, RuleBuyerAddress, buyer, or(agr, d.Root), "buyer", "BT-50", "BT-53", "BT-52")
	}

	// BR-IE-8: credit notes.
	tc := d.Header.Elem("TypeCode")
	if code := tc.Trim(); code != "" && code != "381" && creditNote(d, code) {
		c.Fail(RuleCreditNoteType, rules.Error, tc, "[%s] A credit note shall only have an invoice type code (BT-3) of 381; value: %q.", RuleCreditNoteType, code)
	}

	// Recommendations: the elements that the CIUS discourages.
	recommendations(c, false)
}

// recommendations reports, as warnings, the elements that the CIUS
// discourages, in the order of their identifiers: those of the CIUS for
// purchase order based invoices (BR-IE-19 to BR-IE-35), or with nonPO those
// of the CIUS for invoices without purchase order, which adds BR-IE-22 and
// does not have BR-IE-32 to BR-IE-34.
func recommendations(c *rules.Checker, nonPO bool) {
	d := c.Doc
	agr, st := d.Agreement, d.Settlement
	seller := agr.Elem("SellerTradeParty")
	r := &reporter{c: c, seen: map[*xmltree.Node]bool{}}
	r.discouraged(RuleTaxCurrency, st.Elems("TaxCurrencyCode"), textTaxCurrency)
	var points, codes []*xmltree.Node
	points = st.FindAll("ApplicableTradeTax/TaxPointDate")
	codes = st.FindAll("ApplicableTradeTax/DueDateTypeCode")
	// BT-7 and BT-8 of a UBL invoice without VAT breakdown are not in the
	// CII view.
	if u := d.UBL; u != nil {
		points = append(points, u.Elems("TaxPointDate")...)
		codes = append(codes, u.FindAll("InvoicePeriod/DescriptionCode")...)
	}
	r.discouraged(RuleTaxPointDate, points, textTaxPointDate)
	r.discouraged(RuleTaxPointDateCode, codes, textTaxPointDateCode)
	if nonPO {
		r.discouraged(RuleNoteSubject, d.Header.FindAll("IncludedNote/SubjectCode"), textNoteSubject)
	}
	r.discouraged(RulePrecedingInvoiceDate, st.FindAll("InvoiceReferencedDocument/FormattedIssueDateTime"), textPrecedingInvoiceDate)
	var fc []*xmltree.Node
	for _, n := range seller.FindAll("SpecifiedTaxRegistration/ID") {
		if strings.TrimSpace(n.Attr("schemeID")) == "FC" {
			fc = append(fc, n)
		}
	}
	r.discouraged(RuleTaxRegistration, fc, textTaxRegistration)
	var subdivisions []*xmltree.Node
	for _, p := range []string{"SellerTradeParty", "BuyerTradeParty", "SellerTaxRepresentativeTradeParty"} {
		subdivisions = append(subdivisions, agr.FindAll(p+"/PostalTradeAddress/CountrySubDivisionName")...)
	}
	subdivisions = append(subdivisions, d.Delivery.FindAll("ShipToTradeParty/PostalTradeAddress/CountrySubDivisionName")...)
	r.discouraged(RuleSubdivision, subdivisions, textSubdivision)
	if !nonPO {
		acs := st.Elems("SpecifiedTradeAllowanceCharge")
		for _, l := range d.Lines {
			acs = append(acs, l.FindAll("SpecifiedLineTradeSettlement/SpecifiedTradeAllowanceCharge")...)
		}
		var allowanceCodes, chargeCodes []*xmltree.Node
		for _, ac := range acs {
			if ac.Value("ChargeIndicator/Indicator") == "true" {
				chargeCodes = append(chargeCodes, ac.Elems("ReasonCode")...)
			} else {
				allowanceCodes = append(allowanceCodes, ac.Elems("ReasonCode")...)
			}
		}
		r.discouraged(RuleAllowanceReasonCode, allowanceCodes, textAllowanceReasonCode)
		var accounting []*xmltree.Node
		if cur := st.Value("InvoiceCurrencyCode"); cur != "" {
			for _, n := range d.Summation.Elems("TaxTotalAmount") {
				if v, ok := n.LookupAttr("currencyID"); ok && strings.TrimSpace(v) != cur {
					accounting = append(accounting, n)
				}
			}
		}
		r.discouraged(RuleAccountingCurrency, accounting, textAccountingCurrency)
		r.discouraged(RuleChargeReasonCode, chargeCodes, textChargeReasonCode)
	}
	r.discouraged(RuleExemptionReasonCode, st.FindAll("ApplicableTradeTax/ExemptionReasonCode"), textExemptionReasonCode)
}

// creditNote reports whether the document is a credit note: a UBL
// CreditNote, or a CII invoice whose type code is one of creditNoteTypes.
func creditNote(d *rules.Doc, code string) bool {
	if d.UBL != nil {
		return d.UBL.Name == "CreditNote"
	}
	return strings.Contains(creditNoteTypes, " "+code+" ")
}

// country returns the country code of the postal address of a party.
func country(p *xmltree.Node) string {
	return strings.TrimSpace(p.Value("PostalTradeAddress/CountryID"))
}

// or returns n, or alt when n is nil.
func or(n, alt *xmltree.Node) *xmltree.Node {
	if n != nil {
		return n
	}
	return alt
}

// checkAddress reports with rule the address line 1, post code and city
// that the postal address of party lacks, in the order of the CIUS; name
// and the business terms name the party and these data in the message.
func checkAddress(c *rules.Checker, rule string, party, at *xmltree.Node, name, line, post, city string) {
	addr := party.Elem("PostalTradeAddress")
	var missing []string
	for _, f := range []struct{ elem, bt, what string }{
		{"LineOne", line, "address line 1"},
		{"PostcodeCode", post, "post code"},
		{"CityName", city, "city"},
	} {
		if addr.Value(f.elem) == "" {
			missing = append(missing, f.what+" ("+f.bt+")")
		}
	}
	if len(missing) > 0 {
		c.Fail(rule, rules.Error, or(addr, or(party, at)), "[%s] The %s postal address must contain, at a minimum, the address line 1 (%s), the post code (%s) and the city (%s); missing: %s.", rule, name, line, post, city, strings.Join(missing, ", "))
	}
}

// reporter reports the discouraged elements, once per element of the
// original document: the CII view of a UBL invoice repeats BT-7 and BT-8
// in each VAT breakdown.
type reporter struct {
	c    *rules.Checker
	seen map[*xmltree.Node]bool
}

// discouraged reports each of nodes with rule, as a warning.
func (r *reporter) discouraged(rule string, nodes []*xmltree.Node, msg string) {
	for _, n := range nodes {
		o := r.c.Doc.Origin(n)
		if r.seen[o] {
			continue
		}
		r.seen[o] = true
		r.c.Fail(rule, rules.Warning, n, "[%s] %s", rule, msg)
	}
}
