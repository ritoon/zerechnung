package ubl

import (
	"strings"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Reading of OIOUBL 2.1, the Danish customization of UBL 2.1 (see
// invoice.Denmark): a UBL Invoice or CreditNote whose customization
// identifier starts with OIOUBL- has the meaning that the guidelines of
// Erhvervsstyrelsen give its elements, which is not always that of the
// EN 16931 binding.

// Prefixes of the identifiers of the OIOUBL code lists, which the
// attributes schemeID or listID of a code give with the agency 320
// (Erhvervsstyrelsen).
const (
	oioublAgency      = "320"
	oioublTaxCategory = "urn:oioubl:id:taxcategoryid-"
	oioublTaxScheme   = "urn:oioubl:id:taxschemeid-"
	oioublTaxType     = "urn:oioubl:codelist:taxtypecode-"
	oioublProfile     = "urn:oioubl:id:profileid-"
	oioublInvoiceType = "urn:oioubl:codelist:invoicetypecode-"
	oioublPayChannel  = "urn:oioubl:codelist:paymentchannelcode-"
)

// dk returns the national block of the invoice, created when needed.
func (r *reader) dk() *invoice.Denmark {
	if r.inv.Denmark == nil {
		r.inv.Denmark = new(invoice.Denmark)
	}
	return r.inv.Denmark
}

// lineDenmark returns the national block of l, created when needed.
func lineDenmark(l *invoice.Line) *invoice.DenmarkLine {
	if l.Denmark == nil {
		l.Denmark = new(invoice.DenmarkLine)
	}
	return l.Denmark
}

// isVAT reports whether a cac:TaxScheme element identifies the VAT: VAT,
// or in OIOUBL 63, the code of the Danish VAT (Moms), which the OIOUBL
// schematron accepts with VAT (rule F-LIB306).
func (r *reader) isVAT(scheme *xmltree.Node) bool {
	return isVAT(scheme) || r.oioubl && textOf(child(scheme, "ID")) == "63"
}

// vatSchemeID reports whether id, the identifier of the tax scheme of an
// OIOUBL tax subtotal, is the VAT.
func vatSchemeID(id string) bool { return id == "63" || strings.EqualFold(id, "VAT") }

// oioublCode reads the code n, whose attributes idAttr and agencyAttr name
// the OIOUBL code list it belongs to: they are implied when idAttr starts
// with prefix and agencyAttr, if present, is 320; they are kept otherwise.
func (r *reader) oioublCode(n *xmltree.Node, idAttr, agencyAttr, prefix string) string {
	if strings.HasPrefix(attr(n, idAttr), prefix) {
		if a := attr(n, agencyAttr); a == "" || a == oioublAgency {
			return r.textAttrs(n, idAttr, agencyAttr, "")
		}
	}
	return r.text(n)
}

// oioublCategory reads the identifier n of a VAT category of OIOUBL
// (cac:TaxCategory/cbc:ID) as its UNTDID 5305 code (see
// invoice.VATCategoryFromOIOUBL). A code that has none is read as it is,
// with the attributes of its code list.
func (r *reader) oioublCategory(n *xmltree.Node) string {
	if code, ok := invoice.VATCategoryFromOIOUBL(textOf(n)); ok {
		r.oioublCode(n, "schemeID", "schemeAgencyID", oioublTaxCategory)
		return code
	}
	return r.text(n)
}

// oioublVATScheme reports whether n, a cac:TaxScheme, is the Danish VAT as
// OIOUBL writes it, which a VAT category implies: the identifier 63 of the
// OIOUBL list, without other attribute, and the name Moms, which the
// schematron requires with it (F-LIB198).
func oioublVATScheme(n *xmltree.Node) bool {
	if len(n.Attrs) > 0 {
		return false
	}
	var id, name bool
	for _, c := range n.Children {
		switch {
		case c.Name == "ID" && !id && textOf(c) == "63" && len(c.Children) == 0 && oioublAttrs(c, "schemeID", "schemeAgencyID", oioublTaxScheme):
			id = true
		case c.Name == "Name" && !name && textOf(c) == "Moms" && len(c.Children) == 0 && len(c.Attrs) == 0:
			name = true
		default:
			return false
		}
	}
	return id
}

// oioublAttrs reports whether the attributes of n are at most idAttr,
// starting with prefix, and agencyAttr, equal to 320.
func oioublAttrs(n *xmltree.Node, idAttr, agencyAttr, prefix string) bool {
	for _, a := range n.Attrs {
		switch {
		case a.Prefix != "":
		case a.Name == idAttr && strings.HasPrefix(strings.TrimSpace(a.Value), prefix):
		case a.Name == agencyAttr && strings.TrimSpace(a.Value) == oioublAgency:
		default:
			return false
		}
	}
	return true
}

// vatTaxTotal reports whether n, a cac:TaxTotal of an OIOUBL document, is
// that of the VAT: the OIOUBL schematron requires a tax total for each tax
// scheme (F-LIB314, F-LIB316), and one for the VAT (F-LIB306). A tax total
// without subtotal is read as that of the VAT.
func (r *reader) vatTaxTotal(n *xmltree.Node) bool {
	sub := child(n, "TaxSubtotal")
	return sub == nil || r.isVAT(child(child(sub, "TaxCategory"), "TaxScheme"))
}

// otherTaxTotal reads n, a cac:TaxTotal of an OIOUBL document whose tax
// scheme is not the VAT: its subtotals go to Denmark.OtherTaxes. Its
// amount, which the schematron requires to be the sum of the subtotals
// (F-LIB385), is implied when it is.
func (r *reader) otherTaxTotal(n *xmltree.Node) {
	d := r.dk()
	r.enter(n)
	var amount *xmltree.Node
	sum := invoice.Sum()
	for _, c := range n.Children {
		switch {
		case c.Name == "TaxAmount" && amount == nil:
			amount = c
		case c.Name == "TaxSubtotal":
			t := r.tax(c)
			sum = sum.Add(t.TaxAmount)
			d.OtherTaxes = append(d.OtherTaxes, t)
		default:
			r.unread(c)
		}
	}
	if amount != nil && !r.impliedAmount(amount, sum) {
		r.unread(amount)
	}
	r.leave()
}

// impliedAmount reports whether the amount n equals want, in the invoice
// currency, without other attribute nor child.
func (r *reader) impliedAmount(n *xmltree.Node, want invoice.Decimal) bool {
	if len(n.Children) > 0 || attr(n, "currencyID") != r.cur {
		return false
	}
	for _, a := range n.Attrs {
		if a.Prefix == "" && a.Name != "currencyID" {
			return false
		}
	}
	v, err := invoice.ParseDecimal(textOf(n))
	return err == nil && v.Equal(want)
}

// tax reads n, a cac:TaxSubtotal of an OIOUBL document, as OIOUBL writes
// it.
func (r *reader) tax(n *xmltree.Node) invoice.DenmarkTax {
	var t invoice.DenmarkTax
	r.enter(n)
	var baseDone, amtDone, catDone bool
	for _, c := range n.Children {
		switch {
		case c.Name == "TaxableAmount" && !baseDone:
			baseDone = true
			t.TaxableAmount = r.decimal(c)
		case c.Name == "TaxAmount" && !amtDone:
			amtDone = true
			t.TaxAmount = r.decimal(c)
		case c.Name == "TaxCategory" && !catDone:
			catDone = true
			r.taxCategoryDK(c, &t)
		default:
			r.unread(c)
		}
	}
	r.leave()
	return t
}

// taxCategoryDK reads n, the cac:TaxCategory of an OIOUBL tax subtotal,
// into t.
func (r *reader) taxCategoryDK(n *xmltree.Node, t *invoice.DenmarkTax) {
	r.enter(n)
	var idDone, rateDone, unitDone, baseDone, schemeDone bool
	for _, c := range n.Children {
		switch {
		case c.Name == "ID" && !idDone:
			idDone = true
			t.CategoryCode = r.oioublCode(c, "schemeID", "schemeAgencyID", oioublTaxCategory)
		case c.Name == "Percent" && !rateDone:
			rateDone = true
			t.Rate = r.decimal(c)
		case c.Name == "PerUnitAmount" && !unitDone:
			unitDone = true
			t.PerUnitAmount = r.decimal(c)
		case c.Name == "BaseUnitMeasure" && !baseDone:
			baseDone = true
			t.BaseUnitMeasure, t.BaseUnitCode = r.quantity(c)
		case c.Name == "TaxScheme" && !schemeDone:
			schemeDone = true
			r.enter(c)
			var sidDone, nameDone, typeDone bool
			for _, k := range c.Children {
				switch {
				case k.Name == "ID" && !sidDone:
					sidDone = true
					t.SchemeID = r.oioublCode(k, "schemeID", "schemeAgencyID", oioublTaxScheme)
				case k.Name == "Name" && !nameDone:
					nameDone = true
					t.SchemeName = r.text(k)
				case k.Name == "TaxTypeCode" && !typeDone:
					typeDone = true
					t.TaxTypeCode = r.oioublCode(k, "listID", "listAgencyID", oioublTaxType)
				default:
					r.unread(k)
				}
			}
			r.leave()
		default:
			r.unread(c)
		}
	}
	r.leave()
}

// lineTaxTotal reads n, a cac:TaxTotal of a line of an OIOUBL document,
// into Line.Denmark: its amount and its subtotals. The category and the
// rate of its VAT subtotal are the VAT category and rate of the line
// (BT-151, BT-152), which OIOUBL does not give otherwise, unless they are
// already known.
func (r *reader) lineTaxTotal(n *xmltree.Node, l *invoice.Line) {
	d := lineDenmark(l)
	r.enter(n)
	for _, c := range n.Children {
		switch {
		case c.Name == "TaxAmount" && !d.TaxAmount.IsSet():
			d.TaxAmount = r.decimal(c)
		case c.Name == "TaxSubtotal":
			t := r.tax(c)
			d.Taxes = append(d.Taxes, t)
			if vatSchemeID(t.SchemeID) && l.VATCategoryCode == "" {
				l.VATCategoryCode, l.VATRate = t.CategoryCode, t.Rate
				if code, ok := invoice.VATCategoryFromOIOUBL(t.CategoryCode); ok {
					l.VATCategoryCode = code
				}
			}
		default:
			r.unread(c)
		}
	}
	r.leave()
}

// payment is the OIOUBL reading of the payment reference of an inpayment
// form (FI-kort, payment means 93) or of a giro payment (50): the card type
// (cbc:PaymentID: 71, 73 or 75; 01, 04 or 15) and the payment
// identification (cbc:InstructionID) are the remittance information
// (BT-83) written "71#000000002026418" or "01#", as the Danish rules of
// Peppol BIS Billing 3.0 require it (DK-R-008 to DK-R-011).
type payment struct {
	id, instruction *xmltree.Node
	// take is set when the reference is the remittance information of the
	// invoice, whose elements are then read.
	take bool
}

// oioublPayment returns the payment reference of n, a cac:PaymentMeans of
// an OIOUBL document, when its payment means code is 50 or 93 and it has a
// card type, and sets the remittance information of the invoice to it
// when it has none.
func (r *reader) oioublPayment(n *xmltree.Node) payment {
	var p payment
	switch textOf(child(n, "PaymentMeansCode")) {
	case "50", "93": // giro payment, inpayment form (UNTDID 4461)
	default:
		return p
	}
	p.id = child(n, "PaymentID")
	if p.id == nil {
		return p
	}
	p.instruction = child(n, "InstructionID")
	ref := textOf(p.id) + "#" + textOf(p.instruction)
	switch r.inv.RemittanceInformation {
	case "":
		r.inv.RemittanceInformation = ref
		p.take = true
	case ref:
		p.take = true
	}
	return p
}

// finishDenmark completes the reading of an OIOUBL document: n is its
// cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount, or nil.
//
// In OIOUBL, cbc:TaxExclusiveAmount is the total of the taxes of the
// document, VAT and other taxes (guideline G28 of Erhvervsstyrelsen, OIOUBL
// Totaler, section 3.9: the sum of the cbc:TaxAmount of the cac:TaxTotal
// at document level, which rule F-INV127 of the schematron checks), not
// the amount without VAT of the EN 16931 binding (BT-109). It is implied
// when it is the invoice total VAT amount (BT-110) plus the other taxes;
// it is the VAT amount when the document has no tax total, and is kept as
// an extension otherwise. BT-109, which OIOUBL does not give, is the sum of
// the line net amounts minus the allowances plus the charges (BR-CO-13),
// as cbc:TaxInclusiveAmount is that amount plus the taxes (G28, section
// 3.10).
//
// An OIOUBL credit note has no type code: it is a credit note, of type
// 381.
func (r *reader) finishDenmark(n *xmltree.Node) {
	inv := r.inv
	if r.credit && inv.TypeCode == "" {
		inv.TypeCode = "381"
	}
	t := &inv.Totals
	if n != nil {
		others := invoice.Sum()
		if inv.Denmark != nil {
			for i := range inv.Denmark.OtherTaxes {
				others = others.Add(inv.Denmark.OtherTaxes[i].TaxAmount)
			}
		}
		switch {
		case !t.TaxTotal.IsSet() && (inv.Denmark == nil || len(inv.Denmark.OtherTaxes) == 0) && attr(n, "currencyID") == r.cur:
			r.ext, r.path = &inv.Extensions, []string{"cac:LegalMonetaryTotal"}
			t.TaxTotal = r.decimal(n)
			r.ext, r.path = nil, nil
		case r.impliedAmount(n, t.TaxTotal.Add(others)):
		default:
			r.ext, r.path = &inv.Extensions, []string{"cac:LegalMonetaryTotal"}
			r.unread(n)
			r.ext, r.path = nil, nil
		}
	}
	if !t.TaxBasisTotal.IsSet() && t.LineTotal.IsSet() {
		t.TaxBasisTotal = t.LineTotal.Sub(t.AllowanceTotal).Add(t.ChargeTotal)
	}
}
