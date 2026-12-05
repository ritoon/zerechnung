package al

import (
	"regexp"
	"slices"
	"strings"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// SpecificationID is the specification identifier (BT-24) of an invoice
// that follows the base specification of the Albanian e-invoice. The base
// specification also admits urn:cen.eu:en16931:2017.
const SpecificationID = "urn:cen.eu:en16931:2017#compliant#" + specification

// specification is the identifier of the Albanian specification, which
// Applies looks for in BT-24.
const specification = "urn:akshi.al:2019:1.0"

// Applies reports whether the invoice declares the Albanian specification
// in BT-24.
func Applies(d *rules.Doc) bool {
	return d != nil && strings.Contains(d.SpecificationID(), specification)
}

// Rule identifiers.
const (
	RuleProcess        = "AL-01" // business process type (BT-23)
	RuleProcessCode    = "AL-02" // business process P1 to P12
	RuleInvoiceNumber  = "AL-03" // invoice number of the fiscalisation
	RuleSellerID       = "AL-04" // seller identifier (BT-29)
	RuleSellerEndpoint = "AL-05" // seller electronic address (BT-34)
	RuleBuyerID        = "AL-06" // buyer identifier (BT-46)
	RuleBuyerEndpoint  = "AL-07" // buyer electronic address (BT-49)
	RulePayment        = "AL-08" // payment instructions (BG-16)
	RuleNotes          = "AL-09" // invoice notes carrying the fiscalisation data (BG-1)
	RuleSelfBilling    = "AL-10" // text "Vetëfaturim" of a self-billed invoice
	RuleVATID          = "AL-11" // Albanian VAT identifier: AL followed by the NUIS
)

// Catalog lists the rules of Check. AL-06 is an error when the invoice
// tells that the buyer is a taxpayer or a legal person, a warning
// otherwise.
var Catalog = []rules.RuleInfo{
	{ID: RuleProcess, Severity: rules.Error, Description: "The invoice shall contain the business process type (BT-23) (article 4(1)(q) of instruction no. 20 of 1.6.2020)."},
	{ID: RuleProcessCode, Severity: rules.Warning, Description: "The business process type (BT-23) should be one of the business processes P1 to P12 of the base specification of the Albanian e-invoice (chapter 3.2)."},
	{ID: RuleInvoiceNumber, Severity: rules.Error, Description: "The invoice number (BT-1) shall be the number of the fiscalisation of the invoice: its ordinal number, a slash and the year of issue (BT-2), as 27/2026 (annex 6 of the technical specification of the e-invoice service, InvNum of the fiscalisation service)."},
	{ID: RuleSellerID, Severity: rules.Error, Description: "The invoice shall contain the seller identifier (BT-29), the unique identification number of the seller (article 4(1)(d) of instruction no. 20)."},
	{ID: RuleSellerEndpoint, Severity: rules.Error, Description: "The invoice shall contain the seller electronic address (BT-34) (article 4(1)(s) of instruction no. 20)."},
	{ID: RuleBuyerID, Severity: rules.Error, Description: "The invoice shall contain the buyer identifier (BT-46), the unique identification number of the buyer, when the buyer is a taxpayer or a legal person (article 4(1)(g) of instruction no. 20): an error when the invoice gives the buyer VAT identifier (BT-48) or legal registration identifier (BT-47), a warning otherwise."},
	{ID: RuleBuyerEndpoint, Severity: rules.Error, Description: "The invoice shall contain the buyer electronic address (BT-49) (article 4(1)(t) of instruction no. 20)."},
	{ID: RulePayment, Severity: rules.Error, Description: "The invoice shall contain the payment instructions (BG-16) (article 4(1)(n) of instruction no. 20)."},
	{ID: RuleNotes, Severity: rules.Error, Description: "The invoice shall contain invoice notes (BG-1) giving the time of issue, the operator code, the business unit code, the NIVF and the NSLF (article 4(1)(b), (h), (i), (o) and (p) of instruction no. 20); their content is not checked."},
	{ID: RuleSelfBilling, Severity: rules.Error, Description: "A self-billed invoice (BT-3 = 389, 261 or 527) shall contain the text \"Vetëfaturim\" in an invoice note (BT-22) (article 4(3)(h) of instruction no. 20)."},
	{ID: RuleVATID, Severity: rules.Error, Description: "An Albanian VAT identifier (BT-31, BT-48, BT-63) shall be AL followed by the NUIS: one letter, eight digits, one letter (annex 6 of the technical specification of the e-invoice service, NUISSType of the fiscalisation service)."},
}

// processes are the business processes of the base specification
// (chapter 3.2).
var processes = []string{"P1", "P2", "P3", "P4", "P5", "P6", "P7", "P8", "P9", "P10", "P11", "P12"}

// selfBilled are the type codes of UNTDID 1001 that EN 16931 admits for a
// document issued by the buyer: self-billed invoice (389), self-billed
// credit note (261) and self-billed debit note (527).
var selfBilled = []string{"389", "261", "527"}

// selfBillingText is the text of a self-billed invoice (article 4(3)(h)).
const selfBillingText = "Vetëfaturim"

var (
	// invoiceNumber is the pattern of InvNumSType of the fiscalisation
	// service: the ordinal number, the year and, for a cash invoice, the
	// code of the TCR, which an electronic invoice (non-cash) does not have.
	invoiceNumber = regexp.MustCompile(`^[1-9][0-9]{0,14}/([0-9]{4})(/[a-z]{2}[0-9]{3}[a-z]{2}[0-9]{3})?$`)
	// nuis is the pattern of NUISSType of the fiscalisation service.
	nuis = regexp.MustCompile(`^[a-zA-Z][0-9]{8}[a-zA-Z]$`)
)

// ValidNUIS reports whether s is a NUIS: one letter, eight digits, one
// letter.
func ValidNUIS(s string) bool { return nuis.MatchString(s) }

// ValidVATID reports whether s is an Albanian VAT identifier: AL followed
// by a NUIS.
func ValidVATID(s string) bool {
	rest, ok := strings.CutPrefix(s, "AL")
	return ok && ValidNUIS(rest)
}

// Paths from ram:ApplicableHeaderTradeAgreement.
const (
	pSeller   = "SellerTradeParty"
	pBuyer    = "BuyerTradeParty"
	pTaxRep   = "SellerTaxRepresentativeTradeParty"
	pEndpoint = "URIUniversalCommunication/URIID"
	pTaxReg   = "SpecifiedTaxRegistration/ID"
	pLegalID  = "SpecifiedLegalOrganization/ID"
)

// Check runs the Albanian rules on c.Doc and records the findings in
// c.Report.
func Check(c *rules.Checker) {
	if c == nil || c.Doc == nil || c.Doc.Root == nil {
		return
	}
	d := c.Doc
	agr := d.Agreement
	seller, buyer := agr.Elem(pSeller), agr.Elem(pBuyer)

	// AL-01, AL-02: business process type.
	if n := d.Context.Find("BusinessProcessSpecifiedDocumentContextParameter/ID"); n.Trim() == "" {
		c.Fail(RuleProcess, rules.Error, or(n, or(d.Context, d.Root)), "[%s] The invoice shall contain the business process type (BT-23) (article 4(1)(q) of instruction no. 20 of 1.6.2020).", RuleProcess)
	} else if v := n.Trim(); !slices.Contains(processes, v) {
		c.Fail(RuleProcessCode, rules.Warning, n, "[%s] The business process type (BT-23) should be one of the business processes P1 to P12 of the base specification of the Albanian e-invoice; value: %q.", RuleProcessCode, v)
	}

	// AL-03: invoice number of the fiscalisation.
	checkInvoiceNumber(c)

	// AL-04 to AL-07: identifiers and electronic addresses of the parties.
	if len(partyIDs(seller)) == 0 {
		c.Fail(RuleSellerID, rules.Error, or(seller, agr), "[%s] The invoice shall contain the seller identifier (BT-29), the unique identification number (NUIS) of the seller (article 4(1)(d) of instruction no. 20).", RuleSellerID)
	}
	if seller.Find(pEndpoint).Trim() == "" {
		c.Fail(RuleSellerEndpoint, rules.Error, or(seller, agr), "[%s] The invoice shall contain the seller electronic address (BT-34) (article 4(1)(s) of instruction no. 20).", RuleSellerEndpoint)
	}
	checkBuyerID(c, buyer, agr)
	if buyer.Find(pEndpoint).Trim() == "" {
		c.Fail(RuleBuyerEndpoint, rules.Error, or(buyer, agr), "[%s] The invoice shall contain the buyer electronic address (BT-49) (article 4(1)(t) of instruction no. 20).", RuleBuyerEndpoint)
	}

	// AL-08: payment instructions.
	if d.Settlement.Elem("SpecifiedTradeSettlementPaymentMeans") == nil {
		c.Fail(RulePayment, rules.Error, or(d.Settlement, d.Root), "[%s] The invoice shall contain the payment instructions (BG-16), with the payment means (article 4(1)(n) of instruction no. 20).", RulePayment)
	}

	// AL-09, AL-10: invoice notes.
	notes := d.Header.FindAll("IncludedNote/Content")
	if !slices.ContainsFunc(notes, func(n *xmltree.Node) bool { return n.Trim() != "" }) {
		c.Fail(RuleNotes, rules.Error, or(d.Header, d.Root), "[%s] The invoice has no invoice note (BG-1): the notes shall give the time of issue, the operator code, the business unit code, the NIVF and the NSLF of the fiscalisation (article 4(1)(b), (h), (i), (o) and (p) of instruction no. 20).", RuleNotes)
	}
	if tc := d.Header.Elem("TypeCode"); slices.Contains(selfBilled, tc.Trim()) {
		lower := strings.ToLower(selfBillingText)
		if !slices.ContainsFunc(notes, func(n *xmltree.Node) bool { return strings.Contains(strings.ToLower(n.Text), lower) }) {
			c.Fail(RuleSelfBilling, rules.Error, tc, "[%s] A self-billed invoice (BT-3 = %s) shall contain the text %q in an invoice note (BT-22) (article 4(3)(h) of instruction no. 20).", RuleSelfBilling, tc.Trim(), selfBillingText)
		}
	}

	// AL-11: Albanian VAT identifiers.
	for _, p := range []struct{ party, bt string }{{pSeller, "BT-31"}, {pBuyer, "BT-48"}, {pTaxRep, "BT-63"}} {
		for _, n := range vatIDs(agr.Elem(p.party)) {
			if v := n.Normalized(); strings.HasPrefix(v, "AL") && !ValidVATID(v) {
				c.Fail(RuleVATID, rules.Error, n, "[%s] The Albanian VAT identifier %s shall be AL followed by the NUIS, one letter, eight digits and one letter; value: %q.", RuleVATID, p.bt, v)
			}
		}
	}
}

// or returns n, or alt when n is nil.
func or(n, alt *xmltree.Node) *xmltree.Node {
	if n != nil {
		return n
	}
	return alt
}

// partyIDs returns the identifiers of a party (BT-29, BT-46): ram:ID and
// ram:GlobalID.
func partyIDs(p *xmltree.Node) []*xmltree.Node {
	var out []*xmltree.Node
	for _, name := range []string{"ID", "GlobalID"} {
		for _, n := range p.Elems(name) {
			if n.Trim() != "" {
				out = append(out, n)
			}
		}
	}
	return out
}

// vatIDs returns the VAT identifiers of a party (scheme VA).
func vatIDs(p *xmltree.Node) []*xmltree.Node {
	var out []*xmltree.Node
	for _, n := range p.FindAll(pTaxReg) {
		if strings.TrimSpace(n.Attr("schemeID")) == "VA" && n.Trim() != "" {
			out = append(out, n)
		}
	}
	return out
}

// checkInvoiceNumber checks that the invoice number (BT-1) is the number of
// the fiscalisation, whose year is the year of issue (BT-2).
func checkInvoiceNumber(c *rules.Checker) {
	d := c.Doc
	n := d.Header.Elem("ID")
	v := n.Trim()
	if v == "" {
		return // BR-02
	}
	m := invoiceNumber.FindStringSubmatch(v)
	if m == nil {
		c.Fail(RuleInvoiceNumber, rules.Error, n, "[%s] The invoice number (BT-1) shall be the number of the fiscalisation of the invoice: its ordinal number, a slash and the year of issue, as 27/2026; value: %q.", RuleInvoiceNumber, v)
		return
	}
	// The issue date has the format 102 (YYYYMMDD), in the CII view of a UBL
	// invoice too.
	issue := d.Header.Find("IssueDateTime/DateTimeString")
	if date := issue.Trim(); len(date) >= 4 && m[1] != date[:4] {
		c.Fail(RuleInvoiceNumber, rules.Error, n, "[%s] The year of the invoice number (BT-1, %s) shall be the year of issue of the invoice (BT-2, %s), as the fiscalisation numbers the invoices of each year.", RuleInvoiceNumber, v, d.Origin(issue).Trim())
	}
}

// checkBuyerID checks the buyer identifier (BT-46).
func checkBuyerID(c *rules.Checker, buyer, agr *xmltree.Node) {
	if len(partyIDs(buyer)) > 0 {
		return
	}
	at := or(buyer, agr)
	if len(vatIDs(buyer)) > 0 || buyer.Find(pLegalID).Trim() != "" {
		c.Fail(RuleBuyerID, rules.Error, at, "[%s] The buyer, which the invoice identifies by its VAT identifier (BT-48) or legal registration identifier (BT-47), is a taxpayer or a legal person: the invoice shall contain the buyer identifier (BT-46), its unique identification number (NUIS) (article 4(1)(g) of instruction no. 20).", RuleBuyerID)
		return
	}
	c.Fail(RuleBuyerID, rules.Warning, at, "[%s] The invoice should contain the buyer identifier (BT-46), the unique identification number (NUIS) of the buyer, which article 4(1)(g) of instruction no. 20 requires when the buyer is a taxpayer or a legal person.", RuleBuyerID)
}
