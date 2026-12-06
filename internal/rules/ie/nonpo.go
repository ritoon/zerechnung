package ie

import (
	"strings"

	"github.com/ritoon/zerechnung/internal/rules"
)

// The texts of the rules of the CIUS for invoices without purchase order
// that the CIUS for purchase order based invoices does not have, or gives
// in other words.
const (
	textNonPOOrder       = "For Irish suppliers (BT-40 = IE), the invoice must contain either the purchase order number (BT-13) or, for a utility company, the MPRN (invoiced object identifier, BT-18)."
	textNonPOSeller      = "For Irish suppliers (BT-40 = IE), the seller postal address (BG-5) must contain the address line 1 (BT-35), the post code (BT-38) and the city (BT-37)."
	textTaxRepAddress    = "If the seller is located in Ireland (BT-40 = IE), for Irish tax representatives (BT-69 = IE) the tax representative postal address (BG-12), if it is specified, must contain the address line 1 (BT-64), the post code (BT-67) and the city (BT-66)."
	textTypeCode         = "The invoice type code (BT-3) may have a value of 380, 384, 389 or 381."
	textNonPOSyntax      = "If the invoice type code (BT-3) is 381, the UBL credit note syntax (CreditNote) must be used; for all other values, the UBL invoice syntax (Invoice)."
	textPrecedingInvoice = "If the seller is located in Ireland (BT-40 = IE) and the invoice type code (BT-3) is 384 (corrected invoice), the preceding invoice reference (BT-25) must be filled."
	textPaymentMeans     = "For Irish suppliers (BT-40 = IE), the payment means type code (BT-81) may have the values 58, 59, 57, 49, 30 or 48."
	textNoteSubject      = "The use of the invoice note subject code (BT-21) is not recommended. If it is used, the code shall be agreed with the buyer."
)

// NonPOCatalog lists the rules of CheckNonPO: the business rules of the
// CIUS for invoices without purchase order (errors) and its
// recommendations (warnings).
var NonPOCatalog = []rules.RuleInfo{
	{ID: RuleOrderNumber, Severity: rules.Error, Description: textNonPOOrder},
	{ID: RuleSellerAddress, Severity: rules.Error, Description: textNonPOSeller},
	{ID: RuleBuyerAddress, Severity: rules.Error, Description: textBuyerAddress},
	{ID: RuleTaxRepAddress, Severity: rules.Error, Description: textTaxRepAddress},
	{ID: RuleTypeCode, Severity: rules.Error, Description: textTypeCode},
	{ID: RuleCreditNoteType, Severity: rules.Error, Description: textNonPOSyntax},
	{ID: RulePrecedingInvoice, Severity: rules.Error, Description: textPrecedingInvoice},
	{ID: RulePaymentMeans, Severity: rules.Error, Description: textPaymentMeans},
	{ID: RuleTaxCurrency, Severity: rules.Warning, Description: textTaxCurrency},
	{ID: RuleTaxPointDate, Severity: rules.Warning, Description: textTaxPointDate},
	{ID: RuleTaxPointDateCode, Severity: rules.Warning, Description: textTaxPointDateCode},
	{ID: RuleNoteSubject, Severity: rules.Warning, Description: textNoteSubject},
	{ID: RulePrecedingInvoiceDate, Severity: rules.Warning, Description: textPrecedingInvoiceDate},
	{ID: RuleTaxRegistration, Severity: rules.Warning, Description: textTaxRegistration},
	{ID: RuleSubdivision, Severity: rules.Warning, Description: textSubdivision},
	{ID: RuleExemptionReasonCode, Severity: rules.Warning, Description: textExemptionReasonCode},
}

// nonPOTypes and paymentMeans are the invoice type codes (BT-3) that
// BR-IE-7 admits and the payment means type codes (BT-81) that BR-IE-12
// admits.
const (
	nonPOTypes   = " 380 384 389 381 "
	paymentMeans = " 58 59 57 49 30 48 "
)

// CheckNonPO runs the rules of the CIUS of the Irish local government for
// invoices without purchase order on c.Doc and records the findings in
// c.Report.
func CheckNonPO(c *rules.Checker) {
	if c == nil || c.Doc == nil || c.Doc.Root == nil {
		return
	}
	d := c.Doc
	agr, st := d.Agreement, d.Settlement
	seller, buyer := agr.Elem("SellerTradeParty"), agr.Elem("BuyerTradeParty")
	irish := country(seller) == "IE"

	// BR-IE-2: purchase order number, or the MPRN in the invoiced object
	// identifier.
	if irish && agr.Value("BuyerOrderReferencedDocument/IssuerAssignedID") == "" && !invoicedObject(d) {
		c.Fail(RuleOrderNumber, rules.Error, or(agr.Elem("BuyerOrderReferencedDocument"), or(agr, d.Root)), "[%s] %s", RuleOrderNumber, textNonPOOrder)
	}

	// BR-IE-3, BR-IE-4 and BR-IE-5: postal addresses.
	if irish {
		checkAddress(c, RuleSellerAddress, seller, or(agr, d.Root), "seller", "BT-35", "BT-38", "BT-37")
		if country(buyer) == "IE" {
			checkAddress(c, RuleBuyerAddress, buyer, or(agr, d.Root), "buyer", "BT-50", "BT-53", "BT-52")
		}
		if rep := agr.Elem("SellerTaxRepresentativeTradeParty"); rep != nil && country(rep) == "IE" {
			checkAddress(c, RuleTaxRepAddress, rep, or(agr, d.Root), "tax representative", "BT-64", "BT-67", "BT-66")
		}
	}

	// BR-IE-7 and BR-IE-8: invoice type code, and its UBL syntax.
	tc := d.Header.Elem("TypeCode")
	code := tc.Trim()
	if code != "" && !strings.Contains(nonPOTypes, " "+code+" ") {
		c.Fail(RuleTypeCode, rules.Error, tc, "[%s] The invoice type code (BT-3) may have a value of 380, 384, 389 or 381; value: %q.", RuleTypeCode, code)
	}
	if u := d.UBL; u != nil && code != "" {
		switch {
		case u.Name == "Invoice" && code == "381":
			c.Fail(RuleCreditNoteType, rules.Error, tc, "[%s] If the invoice type code (BT-3) is 381, the UBL credit note syntax (CreditNote) must be used.", RuleCreditNoteType)
		case u.Name == "CreditNote" && code != "381":
			c.Fail(RuleCreditNoteType, rules.Error, tc, "[%s] For an invoice type code (BT-3) other than 381, the UBL invoice syntax (Invoice) must be used; value: %q.", RuleCreditNoteType, code)
		}
	}

	// BR-IE-9: reference of the invoice that a corrected invoice corrects.
	if irish && code == "384" && !precedingInvoice(d) {
		c.Fail(RulePrecedingInvoice, rules.Error, tc, "[%s] %s", RulePrecedingInvoice, textPrecedingInvoice)
	}

	// BR-IE-12: payment means.
	if irish {
		for _, pm := range st.Elems("SpecifiedTradeSettlementPaymentMeans") {
			n := pm.Elem("TypeCode")
			if v := n.Trim(); v != "" && !strings.Contains(paymentMeans, " "+v+" ") {
				c.Fail(RulePaymentMeans, rules.Error, n, "[%s] For Irish suppliers (BT-40 = IE), the payment means type code (BT-81) may have the values 58, 59, 57, 49, 30 or 48; value: %q.", RulePaymentMeans, v)
			}
		}
	}

	// Recommendations: the elements that the CIUS discourages.
	recommendations(c, true)
}

// invoicedObject reports whether the invoice has an invoiced object
// identifier (BT-18), where the CIUS puts the MPRN of an electricity bill.
func invoicedObject(d *rules.Doc) bool {
	for _, r := range d.Agreement.Elems("AdditionalReferencedDocument") {
		if r.Value("TypeCode") == "130" && r.Value("IssuerAssignedID") != "" {
			return true
		}
	}
	return false
}

// precedingInvoice reports whether the invoice has a preceding invoice
// reference (BT-25).
func precedingInvoice(d *rules.Doc) bool {
	for _, r := range d.Settlement.Elems("InvoiceReferencedDocument") {
		if r.Value("IssuerAssignedID") != "" {
			return true
		}
	}
	return false
}
