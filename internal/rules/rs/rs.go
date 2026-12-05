package rs

import (
	"slices"
	"strings"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Rule identifiers.
const (
	RuleSyntax            = "RS-01" // UBL syntax only
	RuleSpecification     = "RS-02" // specification identifier
	RuleTypeCode          = "RS-03" // type codes 380, 381, 383, 386
	RuleTaxPointDate      = "RS-04" // VAT point date not used
	RuleTaxPointCode      = "RS-05" // VAT point date code of an invoice at the standard rate
	RuleTaxPointNotNeeded = "RS-06" // VAT point date code without a line at the standard rate
	RuleAdvanceDueDate    = "RS-07" // payment date of an advance invoice
	RuleDeliveryDate      = "RS-08" // delivery date required by the VAT point date code
	RuleInvoiceDelivery   = "RS-09" // delivery date of an invoice 380
	RuleFutureDate        = "RS-10" // VAT obligation date not after the issue date
	RuleProcurement       = "RS-11" // buyer reference JN-JBKJS:
	RulePrecedingDate     = "RS-12" // issue date of a preceding invoice
	RuleCorrection        = "RS-13" // invoices a credit or debit note corrects
	RuleJBKJS             = "RS-14" // format of a JBKJS
	RuleJBKJSOnce         = "RS-15" // one JBKJS per party
	RuleLegalID           = "RS-16" // legal registration identifiers
	RuleLegalIDFormat     = "RS-17" // matični broj or JMBG
	RuleVATID             = "RS-18" // VAT identifiers of the seller and of the buyer
	RuleVATIDFormat       = "RS-19" // RS and a PIB
	RuleVATStatus         = "RS-20" // VAT status of the seller
	RuleVATStatusValue    = "RS-21" // VAT or NO-VAT
	RuleEndpoint          = "RS-22" // electronic addresses of scheme 9948
	RuleEndpointFormat    = "RS-23" // PIB of an electronic address
	RuleEndpointVATID     = "RS-24" // electronic address and VAT identifier of a party
	RuleSellerAddress     = "RS-25" // city and post code of the seller
	RuleBuyerCity         = "RS-26" // city of the buyer
	RuleBuyerPostCode     = "RS-27" // post code of the buyer
	RuleTaxRepresentative = "RS-28" // VAT identifier, city and post code of the tax representative
	RuleCategory          = "RS-29" // Serbian VAT categories
	RuleRate              = "RS-30" // rate of the categories S and AE
	RuleExemptionCode     = "RS-31" // exemption reason code of the category
	RuleExemptionRequired = "RS-32" // exemption reason code required
	RuleTaxCurrency       = "RS-33" // VAT accounting currency RSD
	RuleRSDBreakdown      = "RS-34" // VAT breakdown in RSD
	RuleBuilding          = "RS-35" // classification PDV-RS-OBJ of scheme GN
	RuleRemittance        = "RS-36" // model of the remittance information
	RulePrepayment        = "RS-37" // advance invoices of the extension
	RuleReducedTotal      = "RS-38" // reduced total with VAT of the extension
)

// SchemePIB is the scheme of the electronic addresses of the SEF (BT-34,
// BT-49): the PIB, the Serbian tax identification number.
const SchemePIB = "9948"

// spec is the specification of the Serbian CIUS and of its extension that
// the descriptions cite.
const spec = "specification of the Serbian CIUS of 22 August 2024"

// Catalog lists the rules of Check.
var Catalog = []rules.RuleInfo{
	{ID: RuleSyntax, Severity: rules.Error, Description: "A CIUS-RS invoice shall use the UBL 2.1 syntax: the Serbian CIUS has no CII binding (" + spec + ")."},
	{ID: RuleSpecification, Severity: rules.Error, Description: "The specification identifier (BT-24) shall be urn:cen.eu:en16931:2017#compliant#urn:mfin.gov.rs:srbdt:2022, followed by #conformant#urn:mfin.gov.rs:srbdtext:2022 for an invoice that declares the extension (" + spec + ", BT-24)."},
	{ID: RuleTypeCode, Severity: rules.Error, Description: "The invoice type code (BT-3) shall be 380 (commercial invoice), 381 (credit note), 383 (debit note) or 386 (advance invoice) (" + spec + ", BT-3)."},
	{ID: RuleTaxPointDate, Severity: rules.Error, Description: "The VAT point date (BT-7) shall not be used: the VAT point date code (BT-8) gives it (" + spec + ", BT-7, cardinality 0..0)."},
	{ID: RuleTaxPointCode, Severity: rules.Error, Description: "An invoice (UBL Invoice) with a line of VAT category S (S10, S20) shall have the VAT point date code (BT-8) 3, 35 or 432 (SEF 3.14, error InvoicePeriodDescriptionCodeNotDefined)."},
	{ID: RuleTaxPointNotNeeded, Severity: rules.Error, Description: "A document without a line of VAT category S (S10, S20) shall not have a VAT point date code (BT-8) (SEF 3.14, error InvoicePeriodDescriptionCodeNotNeeded; " + spec + ", BT-8)."},
	{ID: RuleAdvanceDueDate, Severity: rules.Error, Description: "An advance invoice (BT-3 = 386) shall have the payment due date (BT-9), its payment date (" + spec + ", BT-9)."},
	{ID: RuleDeliveryDate, Severity: rules.Error, Description: "A credit note, debit note or advance invoice shall have the actual delivery date (BT-72) when the VAT point date code (BT-8) is 35, or 432 outside an advance invoice (" + spec + ", BT-72)."},
	{ID: RuleInvoiceDelivery, Severity: rules.Error, Description: "A commercial invoice (BT-3 = 380) shall have the actual delivery date (BT-72) (SEF 3.14, error InvoiceDeliveryDateMissing)."},
	{ID: RuleFutureDate, Severity: rules.Error, Description: "The actual delivery date (BT-72) of a commercial invoice and the payment date (BT-9) of an advance invoice shall not be after the invoice issue date (BT-2) (SEF 3.14)."},
	{ID: RuleProcurement, Severity: rules.Error, Description: "A buyer reference (BT-10) that starts with JN-JBKJS: shall continue with the five digits of the JBKJS of the public buyer that ran the procurement, optionally followed by a hyphen and other characters (" + spec + ", BT-10)."},
	{ID: RulePrecedingDate, Severity: rules.Error, Description: "A preceding invoice reference (BG-3) shall contain the preceding invoice issue date (BT-26) (" + spec + ", BT-26, cardinality 1..1)."},
	{ID: RuleCorrection, Severity: rules.Error, Description: "A credit note (381) or a debit note (383) shall refer to the invoices it corrects (BG-3) or give the period of the invoices it corrects (BT-73 and BT-74), not both (" + spec + ", BG-3; SEF errors CreditInvoiceMustHaveSource, DebitInvoiceMustHaveSource, DocumentPeriodAndSourceInvoicesCannotBeSetAtSameTime)."},
	{ID: RuleJBKJS, Severity: rules.Error, Description: "The identifier of a user of public funds in the seller, buyer or payee identifiers (BT-29, BT-46, BT-60) shall be JBKJS: followed by the five digits of its JBKJS, without scheme identifier (" + spec + ", BT-29, BT-46, BT-60)."},
	{ID: RuleJBKJSOnce, Severity: rules.Error, Description: "A party shall have at most one JBKJS identifier (" + spec + ", BT-29, BT-46, BT-60; SEF error UBLJBKJSIdentificationIdMustBeDefinedOnlyOnce)."},
	{ID: RuleLegalID, Severity: rules.Error, Description: "The invoice shall contain the legal registration identifier of a seller in Serbia (BT-30), of the buyer (BT-47) and of the payee (BT-61) (" + spec + ", BT-30, BT-47, BT-61)."},
	{ID: RuleLegalIDFormat, Severity: rules.Error, Description: "The legal registration identifier of a seller or buyer in Serbia (BT-30, BT-47), and that of the payee without scheme identifier (BT-61), shall be given without scheme identifier, as a matični broj of eight digits or a JMBG of thirteen digits (" + spec + ", BT-30, BT-47, BT-61)."},
	{ID: RuleVATID, Severity: rules.Error, Description: "The invoice shall contain the seller VAT identifier (BT-31) and the buyer VAT identifier (BT-48) (" + spec + ", BT-31, BT-48, cardinality 1..1)."},
	{ID: RuleVATIDFormat, Severity: rules.Error, Description: "A VAT identifier (BT-31, BT-48, BT-63) shall be RS followed by the PIB, nine digits, or by the JMBG used as PIB, thirteen digits (" + spec + ", BT-31, BT-48, BT-63)."},
	{ID: RuleVATStatus, Severity: rules.Warning, Description: "The invoice should contain the seller tax registration identifier (BT-32) under the tax scheme RS-VAT-STATUS (" + spec + ", BT-32, cardinality 1..1; the official examples of the SEF do not give it)."},
	{ID: RuleVATStatusValue, Severity: rules.Error, Description: "The seller tax registration identifier under the tax scheme RS-VAT-STATUS (BT-32) shall be VAT, for a seller registered for VAT, or NO-VAT (" + spec + ", BT-32)."},
	{ID: RuleEndpoint, Severity: rules.Error, Description: "The invoice shall contain the electronic addresses of the seller (BT-34) and of the buyer (BT-49), of scheme 9948 (" + spec + ", BT-34, BT-49, cardinality 1..1)."},
	{ID: RuleEndpointFormat, Severity: rules.Error, Description: "An electronic address of scheme 9948 (BT-34, BT-49) shall be a PIB, nine digits, or a JMBG used as PIB, thirteen digits (" + spec + ", BT-34, BT-49)."},
	{ID: RuleEndpointVATID, Severity: rules.Error, Description: "The electronic address of scheme 9948 of the seller (BT-34) and of the buyer (BT-49) shall be its PIB: its VAT identifier (BT-31, BT-48) without the prefix RS (" + spec + ", BT-34, BT-49)."},
	{ID: RuleSellerAddress, Severity: rules.Error, Description: "The seller postal address (BG-5) shall contain the seller city (BT-37), and for a seller in Serbia the seller post code (BT-38) (" + spec + ", BT-37, BT-38)."},
	{ID: RuleBuyerCity, Severity: rules.Error, Description: "The buyer postal address (BG-8) shall contain the buyer city (BT-52) (" + spec + ", BT-52, cardinality 1..1)."},
	{ID: RuleBuyerPostCode, Severity: rules.Warning, Description: "The buyer postal address (BG-8) should contain the buyer post code (BT-53) (" + spec + ", BT-53, cardinality 1..1; several official examples of the SEF do not give it)."},
	{ID: RuleTaxRepresentative, Severity: rules.Error, Description: "A seller tax representative (BG-11) shall have its VAT identifier (BT-63), its city (BT-66) and its post code (BT-67) (" + spec + ", BT-63, BT-66, BT-67, cardinality 1..1)."},
	{ID: RuleCategory, Severity: rules.Error, Description: "A VAT category code (BT-95, BT-102, BT-118, BT-151) shall be one of the Serbian VAT categories S, AE, Z, E, R, O, OE, SS and N (" + spec + ", BT-118; VAT categories of the electronic invoices of 30 December 2022)."},
	{ID: RuleRate, Severity: rules.Error, Description: "The VAT rate of the VAT categories S and AE (BT-96, BT-103, BT-119, BT-152) shall be 10 or 20: the categories S10, S20, AE10 and AE20 (" + spec + ", BT-118; VAT categories of the electronic invoices of 30 December 2022)."},
	{ID: RuleExemptionCode, Severity: rules.Error, Description: "A VAT exemption reason code (BT-121) shall be one of the codes of the Ministry of Finance for the VAT category and rate of its breakdown (VAT categories and codes from 1 September 2024)."},
	{ID: RuleExemptionRequired, Severity: rules.Error, Description: "A VAT breakdown (BG-23) of a VAT category other than S shall contain the VAT exemption reason code (BT-121) of its category (VAT categories and codes from 1 September 2024)."},
	{ID: RuleTaxCurrency, Severity: rules.Error, Description: "The VAT accounting currency (BT-6) shall be RSD, and shall be given when the invoice currency (BT-5) is not RSD (" + spec + ", extension)."},
	{ID: RuleRSDBreakdown, Severity: rules.Error, Description: "An invoice whose currency (BT-5) is not RSD shall contain the VAT breakdown in RSD (BG-E7) in the cac:TaxTotal in RSD, with the VAT categories and rates of the VAT breakdown (BG-23) (" + spec + ", BG-E7)."},
	{ID: RuleBuilding, Severity: rules.Error, Description: "The item classification identifier PDV-RS-OBJ (BT-158), the first transfer of a new building, shall have the scheme identifier GN (" + spec + ", BT-158)."},
	{ID: RuleRemittance, Severity: rules.Error, Description: "A remittance information (BT-83) that gives a model shall be written (modM) reference: the model M right after mod, then one space (" + spec + ", BT-83)."},
	{ID: RulePrepayment, Severity: rules.Error, Description: "The advance invoice reference of a deducted advance payment (BT-E1, extension) shall be the reference of a preceding invoice (BT-25) (" + spec + ", BT-E1)."},
	{ID: RuleReducedTotal, Severity: rules.Error, Description: "The reduced total amount with VAT (BT-E13, extension) shall equal the invoice total amount with VAT (BT-112) less the paid amount (BT-113) (" + spec + ", BT-E13)."},
}

// currencyRSD is the currency of the VAT in Serbia.
const currencyRSD = "RSD"

// Serbian VAT categories, of the VAT categories of the electronic invoices
// (version of 30 December 2022).
var categories = []string{"S", "AE", "Z", "E", "R", "O", "OE", "SS", "N"}

// aeCodes are the exemption reason codes of the category AE10, those of AE20
// add PDV-RS-36b-6.
var aeCodes = []string{
	"PDV-RS-10-2-1", "PDV-RS-10-2-2", "PDV-RS-10-2-3", "PDV-RS-10-2-4",
	"PDV-RS-10-2-5-1", "PDV-RS-10-2-5-2", "PDV-RS-10-2-5-3", "PDV-RS-10-2-5-3-OBJ",
}

// exemptionCodes are the exemption reason codes of the Ministry of Finance by
// category (VAT categories and codes from 1 September 2024): the key is the
// category, followed by its rate for AE.
var exemptionCodes = map[string][]string{
	"AE10": aeCodes,
	"AE20": append(slices.Clip(aeCodes), "PDV-RS-36b-6"),
	"Z": {
		"PDV-RS-24-1-1", "PDV-RS-24-1-2", "PDV-RS-24-1-3", "PDV-RS-24-1-5", "PDV-RS-24-1-5a",
		"PDV-RS-24-1-6", "PDV-RS-24-1-6a", "PDV-RS-24-1-7", "PDV-RS-24-1-7a", "PDV-RS-24-1-8",
		"PDV-RS-24-1-9", "PDV-RS-24-1-10", "PDV-RS-24-1-11", "PDV-RS-24-1-12", "PDV-RS-24-1-13",
		"PDV-RS-24-1-14", "PDV-RS-24-1-15", "PDV-RS-24-1-16-1", "PDV-RS-24-1-16-2",
		"PDV-RS-24-1-16-3", "PDV-RS-24-1-16-4", "PDV-RS-24-1-16a", "PDV-RS-24-1-16b",
		"PDV-RS-24-1-16v", "PDV-RS-24-1-16g", "PDV-RS-24-1-17",
	},
	"E": {
		"PDV-RS-25-1-1", "PDV-RS-25-1-1a", "PDV-RS-25-1-2", "PDV-RS-25-1-3", "PDV-RS-25-1-4",
		"PDV-RS-25-1-5", "PDV-RS-25-1-6", "PDV-RS-25-1-7", "PDV-RS-25-1-8",
		"PDV-RS-25-2-1", "PDV-RS-25-2-2", "PDV-RS-25-2-3", "PDV-RS-25-2-3a", "PDV-RS-25-2-3b",
		"PDV-RS-25-2-5", "PDV-RS-25-2-6", "PDV-RS-25-2-7", "PDV-RS-25-2-8", "PDV-RS-25-2-9",
		"PDV-RS-25-2-10", "PDV-RS-25-2-11", "PDV-RS-25-2-12", "PDV-RS-25-2-13", "PDV-RS-25-2-14",
		"PDV-RS-25-2-15", "PDV-RS-25-2-16", "PDV-RS-25-2-17", "PDV-RS-25-2-18", "PDV-RS-25-2-19",
	},
	"R": {"PDV-RS-6-1-1", "PDV-RS-6a", "PDV-RS-6-ostalo"},
	"O": {
		"PDV-RS-11-1-1", "PDV-RS-11-1-2", "PDV-RS-11-1-3", "PDV-RS-11-1-4", "PDV-RS-11-1-5",
		"PDV-RS-11-3", "PDV-RS-12-4", "PDV-RS-12-6-1", "PDV-RS-12-6-2", "PDV-RS-12-6-3",
		"PDV-RS-12-6-4-1", "PDV-RS-12-6-4-2", "PDV-RS-12-6-4-3", "PDV-RS-12-6-4-4", "PDV-RS-12-6-4-5",
		"PDV-RS-12-6-5", "PDV-RS-12-6-6", "PDV-RS-12-6-7-1", "PDV-RS-12-6-7-2", "PDV-RS-12-6-7-3",
		"PDV-RS-12-6-7-4", "PDV-RS-12-6-7-5", "PDV-RS-12-6-7-6", "PDV-RS-12-6-7-7", "PDV-RS-12-6-7-8",
		"PDV-RS-12-6-7-9", "PDV-RS-12-6-7-10", "PDV-RS-12-6-7-11", "PDV-RS-12-6-7-12",
		"PDV-RS-12-6-8", "PDV-RS-12-9", "PDV-RS-61",
	},
	"OE": {"PDV-RS-7a-4", "PDV-RS-9", "PDV-RS-17-4-2", "PDV-RS-17-4-3", "PDV-RS-4-4-2NP", "PDV-RS-5-4-2NP", "PDV-RS-3NP-ostalo"},
	"SS": {"PDV-RS-33", "PDV-RS-35-7", "PDV-RS-36-5", "PDV-RS-36b-4"},
	"N":  {"PDV-RS-4", "PDV-RS-5", "PDV-RS-6-1-1", "PDV-RS-3-DZ"},
}

// checker holds the document a Check call works on.
type checker struct {
	c        *rules.Checker
	root     *xmltree.Node // Invoice or CreditNote
	credit   bool          // root is a CreditNote
	typeCode string        // BT-3
	seller   *xmltree.Node // cac:AccountingSupplierParty/cac:Party
	buyer    *xmltree.Node // cac:AccountingCustomerParty/cac:Party
	lines    []*xmltree.Node
}

// Check runs the Serbian rules on c.Doc and records the findings in
// c.Report. A CII invoice gets RS-01.
func Check(c *rules.Checker) {
	if c == nil || c.Doc == nil {
		return
	}
	root := c.Doc.UBL
	if root == nil {
		if c.Doc.Root != nil {
			c.Fail(RuleSyntax, rules.Error, c.Doc.Root,
				"the Serbian CIUS is defined for the UBL 2.1 syntax only: a CIUS-RS invoice cannot be a CII invoice")
		}
		return
	}
	k := &checker{c: c, root: root, credit: root.Name == "CreditNote"}
	line := "InvoiceLine"
	k.typeCode = root.Value("InvoiceTypeCode")
	if k.credit {
		line = "CreditNoteLine"
		k.typeCode = root.Value("CreditNoteTypeCode")
	}
	k.seller = root.Find("AccountingSupplierParty/Party")
	k.buyer = root.Find("AccountingCustomerParty/Party")
	k.lines = root.Elems(line)

	k.document()
	k.dates()
	k.references()
	k.parties()
	k.vat()
	k.currency()
	k.extension()
}

// fail records a finding located at n, or at the root when n is nil.
func (k *checker) fail(rule string, sev rules.Severity, n *xmltree.Node, format string, args ...any) {
	if n == nil {
		n = k.root
	}
	k.c.Fail(rule, sev, n, format, args...)
}

// document checks the specification identifier, the type code, the VAT
// point date and its code, the buyer reference and the remittance
// information.
func (k *checker) document() {
	root := k.root
	id := root.Elem("CustomizationID")
	if v := id.Trim(); v != invoice.URNCIUSRS && v != invoice.URNCIUSRS+invoice.SerbianExtension {
		k.fail(RuleSpecification, rules.Error, id, "the specification identifier (BT-24) %q is neither %s nor %s", v, invoice.URNCIUSRS, invoice.URNCIUSRS+invoice.SerbianExtension)
	}
	switch k.typeCode {
	case "", "380", "381", "383", "386":
	default:
		k.fail(RuleTypeCode, rules.Error, root.Elem(typeElem(k.credit)), "the invoice type code (BT-3) %s is not one of the Serbian CIUS: 380, 381, 383 or 386", k.typeCode)
	}
	if n := root.Elem("TaxPointDate"); n != nil {
		k.fail(RuleTaxPointDate, rules.Error, n, "the VAT point date (BT-7) is not used in the Serbian CIUS: give the VAT point date code (BT-8)")
	}

	code := root.Find("InvoicePeriod/DescriptionCode")
	standard := k.standardLine()
	switch {
	case standard != nil && !k.credit && !slices.Contains([]string{"3", "35", "432"}, code.Trim()):
		k.fail(RuleTaxPointCode, rules.Error, orNode(code, standard), "an invoice with a line of VAT category S shall have the VAT point date code (BT-8) 3, 35 or 432, not %q", code.Trim())
	case standard == nil && code != nil:
		k.fail(RuleTaxPointNotNeeded, rules.Error, code, "the VAT point date code (BT-8) is given but no line has the VAT category S: no VAT is charged by the seller")
	}

	if n := root.Elem("BuyerReference"); strings.HasPrefix(n.Trim(), "JN-JBKJS:") && !procurement(n.Trim()) {
		k.fail(RuleProcurement, rules.Error, n, "the buyer reference (BT-10) %q shall be JN-JBKJS: followed by five digits, then optionally a hyphen and other characters", n.Trim())
	}
	for _, n := range root.FindAll("PaymentMeans/PaymentID") {
		if v := n.Trim(); strings.HasPrefix(v, "(mod") && !remittance(v) {
			k.fail(RuleRemittance, rules.Error, n, "the remittance information (BT-83) %q shall be written (modM) reference, with no space before the model and one space after the parenthesis", v)
		}
	}
}

// typeElem returns the name of the type code element.
func typeElem(credit bool) string {
	if credit {
		return "CreditNoteTypeCode"
	}
	return "InvoiceTypeCode"
}

// orNode returns n, or else m.
func orNode(n, m *xmltree.Node) *xmltree.Node {
	if n != nil {
		return n
	}
	return m
}

// standardLine returns the VAT category of the first line of category S, or
// nil.
func (k *checker) standardLine() *xmltree.Node {
	for _, l := range k.lines {
		if cat := l.Find("Item/ClassifiedTaxCategory"); cat.Value("ID") == "S" {
			return cat
		}
	}
	return nil
}

// procurement reports whether v is JN-JBKJS: followed by five digits and
// optionally by a hyphen and other characters.
func procurement(v string) bool {
	rest := strings.TrimPrefix(v, "JN-JBKJS:")
	return len(rest) >= 5 && digits(rest[:5]) && (len(rest) == 5 || rest[5] == '-')
}

// remittance reports whether v is (modM) followed by one space and a
// reference.
func remittance(v string) bool {
	model, ref, ok := strings.Cut(strings.TrimPrefix(v, "(mod"), ") ")
	return ok && digits(model) && ref != "" && ref[0] != ' '
}

// digits reports whether s is a non-empty string of ASCII digits.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// dates checks the payment date of an advance invoice, the delivery date and
// the dates of the VAT obligation.
func (k *checker) dates() {
	root := k.root
	due := root.Elem("DueDate")
	if k.credit {
		due = root.Find("PaymentMeans/PaymentDueDate")
	}
	delivery := root.Find("Delivery/ActualDeliveryDate")
	code := root.Value("InvoicePeriod/DescriptionCode")
	issue := root.Elem("IssueDate")
	switch k.typeCode {
	case "386":
		if due == nil {
			k.fail(RuleAdvanceDueDate, rules.Error, nil, "an advance invoice shall have its payment date in the payment due date (BT-9)")
		}
		if after(due, issue) {
			k.fail(RuleFutureDate, rules.Error, due, "the payment date (BT-9) %s of the advance invoice is after its issue date (BT-2) %s", due.Trim(), issue.Trim())
		}
	case "380":
		if delivery == nil {
			k.fail(RuleInvoiceDelivery, rules.Error, nil, "a commercial invoice shall have the actual delivery date (BT-72)")
		}
		if after(delivery, issue) {
			k.fail(RuleFutureDate, rules.Error, delivery, "the actual delivery date (BT-72) %s is after the invoice issue date (BT-2) %s", delivery.Trim(), issue.Trim())
		}
	}
	if k.typeCode != "380" && delivery == nil && (code == "35" || code == "432" && k.typeCode != "386") {
		k.fail(RuleDeliveryDate, rules.Error, nil, "the VAT point date code (BT-8) %s requires the actual delivery date (BT-72)", code)
	}
}

// after reports whether the date of n is after the date of m, both being
// ISO 8601 dates (YYYY-MM-DD).
func after(n, m *xmltree.Node) bool {
	a, b := n.Trim(), m.Trim()
	return len(a) == 10 && len(b) == 10 && a > b
}

// references checks the preceding invoices of BG-3 and the invoices a credit
// or debit note corrects.
func (k *checker) references() {
	refs := k.root.FindAll("BillingReference/InvoiceDocumentReference")
	for _, r := range refs {
		if r.Value("IssueDate") == "" {
			k.fail(RulePrecedingDate, rules.Error, r, "the preceding invoice reference %q has no issue date (BT-26)", r.Value("ID"))
		}
	}
	if k.typeCode != "381" && k.typeCode != "383" {
		return
	}
	period := k.root.Elem("InvoicePeriod")
	hasPeriod := period.Value("StartDate") != "" && period.Value("EndDate") != ""
	switch {
	case len(refs) == 0 && !hasPeriod:
		k.fail(RuleCorrection, rules.Error, nil, "the %s refers neither to the invoices it corrects (BG-3) nor to their period (BT-73, BT-74)", noteName(k.typeCode))
	case len(refs) > 0 && hasPeriod:
		k.fail(RuleCorrection, rules.Error, period, "the %s refers both to the invoices it corrects (BG-3) and to a period (BT-73, BT-74)", noteName(k.typeCode))
	}
}

// noteName names a credit or debit note.
func noteName(typeCode string) string {
	if typeCode == "383" {
		return "debit note"
	}
	return "credit note"
}

// parties checks the identifiers, electronic addresses and addresses of the
// parties.
func (k *checker) parties() {
	root := k.root
	payee := root.Elem("PayeeParty")
	sellerRS := country(k.seller) == "RS"
	buyerRS := country(k.buyer) == "RS"

	for _, p := range []*xmltree.Node{k.seller, k.buyer, payee} {
		k.jbkjs(p)
	}

	// Legal registration identifiers.
	for _, p := range []struct {
		party    *xmltree.Node
		term     string
		required bool // the identifier is required
		serbian  bool // the party is in Serbia: no scheme, a matični broj or a JMBG
	}{
		{k.seller, "seller legal registration identifier (BT-30)", sellerRS, sellerRS},
		{k.buyer, "buyer legal registration identifier (BT-47)", k.buyer != nil, buyerRS},
		{payee, "payee legal registration identifier (BT-61)", payee != nil, false},
	} {
		id := p.party.Find("PartyLegalEntity/CompanyID")
		if id.Trim() == "" {
			if p.required {
				k.fail(RuleLegalID, rules.Error, p.party, "the %s is missing", p.term)
			}
			continue
		}
		scheme, hasScheme := id.LookupAttr("schemeID")
		if (p.serbian || p.party == payee && !hasScheme) && (hasScheme || !legalID(id.Trim())) {
			k.fail(RuleLegalIDFormat, rules.Error, id, "the %s %q (scheme %q) shall be given without scheme, as a matični broj of eight digits or a JMBG of thirteen digits", p.term, id.Trim(), scheme)
		}
	}

	// VAT identifiers and electronic addresses.
	for _, p := range []struct {
		party           *xmltree.Node
		name, vat, addr string
	}{
		{k.seller, "seller", "seller VAT identifier (BT-31)", "seller electronic address (BT-34)"},
		{k.buyer, "buyer", "buyer VAT identifier (BT-48)", "buyer electronic address (BT-49)"},
	} {
		if p.party == nil {
			continue
		}
		vat := vatID(p.party)
		if vat == nil {
			k.fail(RuleVATID, rules.Error, p.party, "the %s is missing", p.vat)
		} else if !vatFormat(vat.Trim()) {
			k.fail(RuleVATIDFormat, rules.Error, vat, "the %s %q shall be RS followed by nine digits (PIB) or thirteen digits (JMBG)", p.vat, vat.Trim())
		}
		end := p.party.Elem("EndpointID")
		if end == nil || strings.TrimSpace(end.Attr("schemeID")) != SchemePIB {
			k.fail(RuleEndpoint, rules.Error, orNode(end, p.party), "the %s shall be given with the scheme 9948, the PIB", p.addr)
			continue
		}
		if !pib(end.Trim()) {
			k.fail(RuleEndpointFormat, rules.Error, end, "the %s %q of scheme 9948 shall be a PIB of nine digits or a JMBG of thirteen digits", p.addr, end.Trim())
		} else if v, ok := strings.CutPrefix(vat.Trim(), "RS"); ok && pib(v) && v != end.Trim() {
			k.fail(RuleEndpointVATID, rules.Error, end, "the %s %s is not the PIB of the %s %s", p.addr, end.Trim(), p.vat, vat.Trim())
		}
	}

	// VAT status of the seller.
	if k.seller != nil {
		status := taxScheme(k.seller, "RS-VAT-STATUS")
		switch v := status.Value("CompanyID"); {
		case status == nil:
			k.fail(RuleVATStatus, rules.Warning, k.seller, "the seller tax registration identifier (BT-32) of tax scheme RS-VAT-STATUS, VAT or NO-VAT, is missing")
		case v != "VAT" && v != "NO-VAT":
			k.fail(RuleVATStatusValue, rules.Error, orNode(status.Elem("CompanyID"), status), "the seller tax registration identifier (BT-32) of tax scheme RS-VAT-STATUS is %q, not VAT or NO-VAT", v)
		}
	}

	// Postal addresses.
	if k.seller != nil {
		addr := k.seller.Elem("PostalAddress")
		if addr.Value("CityName") == "" {
			k.fail(RuleSellerAddress, rules.Error, orNode(addr, k.seller), "the seller city (BT-37) is missing")
		}
		if sellerRS && addr.Value("PostalZone") == "" {
			k.fail(RuleSellerAddress, rules.Error, orNode(addr, k.seller), "the post code (BT-38) of the seller in Serbia is missing")
		}
	}
	if k.buyer != nil {
		addr := k.buyer.Elem("PostalAddress")
		if addr.Value("CityName") == "" {
			k.fail(RuleBuyerCity, rules.Error, orNode(addr, k.buyer), "the buyer city (BT-52) is missing")
		}
		if addr.Value("PostalZone") == "" {
			k.fail(RuleBuyerPostCode, rules.Warning, orNode(addr, k.buyer), "the buyer post code (BT-53) is missing")
		}
	}
	if rep := root.Elem("TaxRepresentativeParty"); rep != nil {
		addr := rep.Elem("PostalAddress")
		var missing []string
		if vatID(rep) == nil {
			missing = append(missing, "VAT identifier (BT-63)")
		}
		if addr.Value("CityName") == "" {
			missing = append(missing, "city (BT-66)")
		}
		if addr.Value("PostalZone") == "" {
			missing = append(missing, "post code (BT-67)")
		}
		if len(missing) > 0 {
			k.fail(RuleTaxRepresentative, rules.Error, rep, "the seller tax representative has no %s", strings.Join(missing, ", "))
		}
		if v := vatID(rep); v != nil && !vatFormat(v.Trim()) {
			k.fail(RuleVATIDFormat, rules.Error, v, "the seller tax representative VAT identifier (BT-63) %q shall be RS followed by nine digits (PIB) or thirteen digits (JMBG)", v.Trim())
		}
	}
}

// jbkjs checks the JBKJS identifiers of a party.
func (k *checker) jbkjs(party *xmltree.Node) {
	n := 0
	for _, id := range party.FindAll("PartyIdentification/ID") {
		v := id.Trim()
		if !strings.HasPrefix(strings.ToUpper(v), "JBKJS") {
			continue
		}
		if n++; n == 2 {
			k.fail(RuleJBKJSOnce, rules.Error, id, "the party has more than one JBKJS identifier")
		}
		_, scheme := id.LookupAttr("schemeID")
		if rest, ok := strings.CutPrefix(v, "JBKJS:"); !ok || len(rest) != 5 || !digits(rest) || scheme {
			k.fail(RuleJBKJS, rules.Error, id, "the identifier %q of a user of public funds shall be JBKJS: followed by five digits, without scheme identifier", v)
		}
	}
}

// country returns the country code of the postal address of a party.
func country(party *xmltree.Node) string {
	return party.Value("PostalAddress/Country/IdentificationCode")
}

// taxScheme returns the cac:PartyTaxScheme of a party for a tax scheme, or
// nil.
func taxScheme(party *xmltree.Node, scheme string) *xmltree.Node {
	for _, s := range party.Elems("PartyTaxScheme") {
		if s.Value("TaxScheme/ID") == scheme {
			return s
		}
	}
	return nil
}

// vatID returns the VAT identifier of a party, the cbc:CompanyID of its
// cac:PartyTaxScheme of tax scheme VAT, or nil.
func vatID(party *xmltree.Node) *xmltree.Node {
	id := taxScheme(party, "VAT").Elem("CompanyID")
	if id.Trim() == "" {
		return nil
	}
	return id
}

// legalID reports whether s is a matični broj (eight digits) or a JMBG
// (thirteen digits).
func legalID(s string) bool { return digits(s) && (len(s) == 8 || len(s) == 13) }

// pib reports whether s is a PIB (nine digits) or a JMBG used as PIB
// (thirteen digits).
func pib(s string) bool { return digits(s) && (len(s) == 9 || len(s) == 13) }

// vatFormat reports whether s is RS followed by a PIB.
func vatFormat(s string) bool {
	v, ok := strings.CutPrefix(s, "RS")
	return ok && pib(v)
}

// vat checks the VAT categories, rates and exemption reason codes, and the
// classification of the new buildings.
func (k *checker) vat() {
	root := k.root
	var cats []*xmltree.Node
	for _, t := range root.Elems("TaxTotal") {
		cats = append(cats, t.FindAll("TaxSubtotal/TaxCategory")...)
	}
	cats = append(cats, root.FindAll("AllowanceCharge/TaxCategory")...)
	for _, l := range k.lines {
		cats = append(cats, l.FindAll("Item/ClassifiedTaxCategory")...)
	}
	for _, cat := range cats {
		id := cat.Elem("ID")
		switch v := id.Trim(); {
		case v == "":
		case !slices.Contains(categories, v):
			k.fail(RuleCategory, rules.Error, id, "the VAT category code %q is not a Serbian VAT category: S, AE, Z, E, R, O, OE, SS or N", v)
		case v == "S" || v == "AE":
			if r := rate(cat); r != "10" && r != "20" {
				k.fail(RuleRate, rules.Error, orNode(cat.Elem("Percent"), cat), "the VAT rate of the VAT category %s is %q, not 10 or 20", v, cat.Value("Percent"))
			}
		}
		code := cat.Elem("TaxExemptionReasonCode")
		if v := code.Trim(); v != "" && cat.Name == "TaxCategory" && cat.Parent.Name == "TaxSubtotal" {
			key := id.Trim()
			if key == "AE" {
				key += "20"
				if rate(cat) == "10" {
					key = "AE10"
				}
			}
			if list, ok := exemptionCodes[key]; ok && !slices.Contains(list, v) {
				k.fail(RuleExemptionCode, rules.Error, code, "the VAT exemption reason code %q is not a code of the VAT category %s", v, key)
			}
		}
	}
	for _, cat := range k.breakdown().FindAll("TaxSubtotal/TaxCategory") {
		if v := cat.Value("ID"); v != "" && v != "S" && slices.Contains(categories, v) && cat.Value("TaxExemptionReasonCode") == "" {
			k.fail(RuleExemptionRequired, rules.Error, cat, "the VAT breakdown of the VAT category %s has no VAT exemption reason code (BT-121)", v)
		}
	}
	for _, l := range k.lines {
		for _, n := range l.FindAll("Item/CommodityClassification/ItemClassificationCode") {
			if n.Trim() == "PDV-RS-OBJ" && strings.TrimSpace(n.Attr("listID")) != "GN" {
				k.fail(RuleBuilding, rules.Error, n, "the item classification identifier PDV-RS-OBJ has the scheme %q, not GN", n.Attr("listID"))
			}
		}
	}
}

// rate returns the VAT rate of a category, without trailing zeros: "20" for
// 20.00.
func rate(cat *xmltree.Node) string {
	d, ok := rules.Dec(cat.Elem("Percent"))
	if !ok {
		return cat.Value("Percent")
	}
	switch {
	case d.Equal(invoice.NewDecimal(10, 0)):
		return "10"
	case d.Equal(invoice.NewDecimal(20, 0)):
		return "20"
	}
	return d.String()
}

// breakdown returns the cac:TaxTotal of the VAT breakdown (BG-23): the one
// whose tax amount is in the invoice currency, or else the first one with a
// breakdown.
func (k *checker) breakdown() *xmltree.Node {
	cur := k.root.Value("DocumentCurrencyCode")
	var first *xmltree.Node
	for _, t := range k.root.Elems("TaxTotal") {
		if !t.Exists("TaxSubtotal") {
			continue
		}
		if strings.TrimSpace(t.Elem("TaxAmount").Attr("currencyID")) == cur {
			return t
		}
		if first == nil {
			first = t
		}
	}
	return first
}

// currency checks the VAT accounting currency and the VAT breakdown in RSD.
func (k *checker) currency() {
	root := k.root
	cur := root.Value("DocumentCurrencyCode")
	taxCur := root.Elem("TaxCurrencyCode")
	switch {
	case taxCur != nil && taxCur.Trim() != currencyRSD:
		k.fail(RuleTaxCurrency, rules.Error, taxCur, "the VAT accounting currency (BT-6) is %s, not RSD", taxCur.Trim())
	case taxCur == nil && cur != "" && cur != currencyRSD:
		k.fail(RuleTaxCurrency, rules.Error, root.Elem("DocumentCurrencyCode"), "the invoice currency (BT-5) is %s: the VAT accounting currency (BT-6) RSD is missing", cur)
	}
	if cur == "" || cur == currencyRSD {
		return
	}
	var rsd *xmltree.Node
	for _, t := range root.Elems("TaxTotal") {
		if strings.TrimSpace(t.Elem("TaxAmount").Attr("currencyID")) == currencyRSD {
			rsd = t
		}
	}
	if rsd == nil || !rsd.Exists("TaxSubtotal") {
		k.fail(RuleRSDBreakdown, rules.Error, rsd, "the invoice in %s has no VAT breakdown in RSD (BG-E7)", cur)
		return
	}
	have := map[string]bool{}
	for _, cat := range rsd.FindAll("TaxSubtotal/TaxCategory") {
		have[cat.Value("ID")+" "+rate(cat)] = true
	}
	var missing []string
	if b := k.breakdown(); b != rsd {
		for _, cat := range b.FindAll("TaxSubtotal/TaxCategory") {
			if key := cat.Value("ID") + " " + rate(cat); !have[key] && !slices.Contains(missing, key) {
				missing = append(missing, key)
			}
		}
	}
	if len(missing) > 0 {
		k.fail(RuleRSDBreakdown, rules.Error, rsd, "the VAT breakdown in RSD (BG-E7) has no subtotal for the VAT category and rate %s", strings.Join(missing, ", "))
	}
}

// extension checks the deducted advance payments and the reduced totals of
// the extension sbt:SrbDtExt.
func (k *checker) extension() {
	root := k.root
	var refs []string
	for _, r := range root.FindAll("BillingReference/InvoiceDocumentReference/ID") {
		refs = append(refs, r.Trim())
	}
	for _, ext := range root.FindAll("UBLExtensions/UBLExtension/ExtensionContent/SrbDtExt") {
		// The specification spells the element InvoicedPrepaymentAmmount, its
		// examples InvoicedPrepaymentAmount.
		for _, name := range []string{"InvoicedPrepaymentAmount", "InvoicedPrepaymentAmmount"} {
			for _, p := range ext.Elems(name) {
				if id := p.Elem("ID"); !slices.Contains(refs, id.Trim()) {
					k.fail(RulePrepayment, rules.Error, orNode(id, p), "the advance invoice %q of the deducted advance payment (BT-E1) is not a preceding invoice reference (BT-25)", id.Trim())
				}
			}
		}
		reduced, ok := rules.Dec(ext.Find("ReducedTotals/LegalMonetaryTotal/TaxInclusiveAmount"))
		if !ok {
			continue
		}
		total, ok := rules.Dec(root.Find("LegalMonetaryTotal/TaxInclusiveAmount"))
		if !ok {
			continue
		}
		paid, ok := rules.Dec(root.Find("LegalMonetaryTotal/PrepaidAmount"))
		if !ok {
			paid = invoice.NewDecimal(0, 0)
		}
		if want := total.Sub(paid); !reduced.Equal(want) {
			k.fail(RuleReducedTotal, rules.Error, ext.Find("ReducedTotals/LegalMonetaryTotal/TaxInclusiveAmount"),
				"the reduced total amount with VAT (BT-E13) %s is not the total amount with VAT (BT-112) %s less the paid amount (BT-113) %s", reduced, total, paid)
		}
	}
}
