package ubl

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// The public solution of electronic invoicing of the Spanish tax agency
// (Agencia Estatal de Administración Tributaria, AEAT).
//
// An invoice whose specification identifier (BT-24) declares the extension
// of the public solution (see invoice.SPFEExtension) carries the Spanish
// business terms BT-ES and groups BG-ES of annex I of Orden HAC/1028/2026
// (BOE-A-2026-20587, 5 October 2026), which the annex binds to elements of
// UBL outside the syntax binding of EN 16931, and gives values of its own to
// some EN 16931 terms. Parse reads them into the national blocks of the
// model, Marshal writes them back:
//
//   - the copy indicator (BT-ES-1, cbc:CopyIndicator) is
//     Invoice.CopyIndicator, always written;
//   - the payment date (BT-ES-2, cac:PrepaidPayment/cbc:PaidDate) is
//     Spain.PaymentDate;
//   - the third party that issues the invoice (BG-ES-1, the
//     cac:ServiceProviderParty of the seller of service type
//     FacturaciónPorTercero, BT-ES-5) is Spain.ThirdParty: its name
//     (BT-ES-3, cbc:RegistrationName) and its NIF (BT-ES-4, a
//     cac:PartyTaxScheme);
//   - the tax other than VAT of a document level charge (BG-ES-2, the
//     cac:TaxTotal of the charge, BT-ES-6 to BT-ES-9) is
//     AllowanceCharge.Spain, as is the type of tax of a line charge
//     (BT-ES-22, the cac:TaxCategory of the charge);
//   - the withholdings (BT-ES-17, BG-ES-4, cac:WithholdingTaxTotal) are
//     Spain.Withholdings, the concept (BT-ES-21) being SpainTax.Concept;
//   - the QR code (BT-ES-25), the invoicing authorizations (BT-ES-26) and
//     the type, mode and amounts of a corrective invoice (BT-ES-27 to
//     BT-ES-29) are the cac:AdditionalDocumentReference elements whose
//     cbc:ID is urn:aeat:names:specification:schema: followed by QR, AUT,
//     RECT:TIPO, RECT:MODALIDAD or RECT:IMPORTES: Spain.QR and QRType,
//     Spain.Authorizations and Spain.Rectification;
//   - the keys of the regime of a line (BT-ES-24) and its cadastral
//     reference (BT-ES-23) are the cac:AdditionalItemProperty elements
//     named urn:aeat:names:specification:schema:lin:REGI and RCAT:
//     SpainLine.Regimes and SpainLine.Property.
//
// The NIF of the seller (BT-32), of the buyer and of the third party is
// written in the local tax scheme of the annex: a cac:PartyTaxScheme whose
// cbc:CompanyID has the schemeID FC and whose tax scheme is LOC.
//
// The annex takes UBL 2.5 as its reference, which Validaciones de la Factura
// Electrónica (version 0.1.1, 24 November 2026) admits next to UBL 2.1.
// Marshal writes UBL 2.1: the identifiers and the taxes of the charges
// collected on behalf of a third party (suplidos, BG-34: BT-ES-10, BT-ES-11,
// BT-ES-15, BT-ES-16 and BG-ES-3, cac:CollectionInvoiceLine) have no place
// in it, and Parse keeps them as extensions, like the elements of
// UBL 2.5 that EN 16931 binds in its edition 2026 (cac:Annotation…). The
// business rules of the AEAT (Reglas de negocio, version 0.1 of 19 November
// 2026, a draft) and the check of the NIF are not applied.

// Identifiers of the annex: the qualifier of the codes of list L10 (the
// identifiers of the BG-24 of the AEAT) and that of list L8 (the names of
// the BG-32 of the AEAT).
const (
	aeatSchema = "urn:aeat:names:specification:schema:"
	aeatLine   = aeatSchema + "lin:"
)

// Codes of list L10, after aeatSchema.
const (
	aeatQR          = "QR"
	aeatAUT         = "AUT"
	aeatRectType    = "RECT:TIPO"
	aeatRectMode    = "RECT:MODALIDAD"
	aeatRectAmounts = "RECT:IMPORTES"
)

// Codes of list L8, after aeatLine.
const (
	aeatRegime   = "REGI"
	aeatProperty = "RCAT"
)

// Other codes of the annex: the service type of the third party that issues
// the invoice (BT-5), the tax scheme of a NIF and the tax scheme of the
// withholdings.
const (
	thirdPartyService = "FacturaciónPorTercero"
	schemeLOC         = "LOC"
	schemeWTH         = "WTH"
)

// ---- Reading ----

// spain returns the national block of the invoice, created when needed.
func (r *reader) spain() *invoice.Spain {
	if r.inv.Spain == nil {
		r.inv.Spain = new(invoice.Spain)
	}
	return r.inv.Spain
}

// lineSpain returns the national block of l, created when needed.
func lineSpain(l *invoice.Line) *invoice.SpainLine {
	if l.Spain == nil {
		l.Spain = new(invoice.SpainLine)
	}
	return l.Spain
}

// aeatCode returns the code of the annex that the element n holds, with or
// without its qualifier, and "" when n is missing or has attributes.
func aeatCode(n *xmltree.Node, qualifier string) string {
	if n == nil || len(n.Attrs) > 0 {
		return ""
	}
	return strings.TrimPrefix(textOf(n), qualifier)
}

// spainDocument reads n, a cac:AdditionalDocumentReference, into the
// national block when its identifier is one of list L10, and reports
// whether it did. The QR code, the type and the mode of the correction are
// read once.
func (r *reader) spainDocument(n *xmltree.Node) bool {
	id := child(n, "ID")
	code := aeatCode(id, aeatSchema)
	sp := r.inv.Spain
	rect := sp != nil && sp.Rectification != nil
	var value *xmltree.Node
	switch code {
	case aeatQR:
		if sp != nil && (sp.QR != "" || sp.QRType != "") {
			return false
		}
		value = child(n, "UUID")
	case aeatAUT:
		value = child(n, "UUID")
	case aeatRectType:
		if rect && (sp.Rectification.Type != "" || sp.Rectification.TypeDescription != "") {
			return false
		}
		value = child(n, "DocumentTypeCode")
	case aeatRectMode:
		if rect && (sp.Rectification.Mode != "" || sp.Rectification.ModeDescription != "") {
			return false
		}
		value = child(n, "DocumentTypeCode")
	case aeatRectAmounts:
		value = child(n, "DocumentTypeCode")
	}
	if value == nil {
		return false
	}
	desc := child(n, "DocumentDescription")
	var v, d string
	var amount invoice.Decimal
	r.enter(n)
	for _, c := range n.Children {
		switch {
		case c == id:
			r.text(c)
		case c == value:
			v = r.text(c)
		case c == desc && code == aeatRectAmounts:
			amount = r.decimal(c)
		case c == desc:
			d = r.text(c)
		default:
			r.unread(c)
		}
	}
	r.leave()
	sp = r.spain()
	switch code {
	case aeatQR:
		sp.QR, sp.QRType = v, d
	case aeatAUT:
		sp.Authorizations = append(sp.Authorizations, invoice.InvoicingAuthorization{Reference: v, Description: d})
	case aeatRectType:
		rectification(sp).Type, sp.Rectification.TypeDescription = v, d
	case aeatRectMode:
		rectification(sp).Mode, sp.Rectification.ModeDescription = v, d
	case aeatRectAmounts:
		rc := rectification(sp)
		rc.Amounts = append(rc.Amounts, invoice.RectifiedAmount{Code: v, Amount: amount})
	}
	return true
}

// rectification returns the corrective data of sp, created when needed.
func rectification(sp *invoice.Spain) *invoice.Rectification {
	if sp.Rectification == nil {
		sp.Rectification = new(invoice.Rectification)
	}
	return sp.Rectification
}

// prepaidPayment reads n, a cac:PrepaidPayment, when it has the payment date
// (BT-ES-2) and the date is not read yet, and reports whether it did.
func (r *reader) prepaidPayment(n *xmltree.Node) bool {
	paid := child(n, "PaidDate")
	if paid == nil || r.inv.Spain != nil && !r.inv.Spain.PaymentDate.IsZero() {
		return false
	}
	date := invoice.Date{}
	r.enter(n)
	for _, c := range n.Children {
		if c == paid {
			date = r.date(c)
			continue
		}
		r.unread(c)
	}
	r.leave()
	if !date.IsZero() {
		r.spain().PaymentDate = date
	}
	return true
}

// thirdParty reads n, the cac:ServiceProviderParty of the seller, when its
// service type is the issue of the invoice by a third party (BT-ES-5) and
// the third party is not read yet, and reports whether it did. Its party is
// read as a party of no particular role (roleShipTo has none of the elements
// that are specific to a role).
func (r *reader) thirdParty(n *xmltree.Node) bool {
	party, code := child(n, "Party"), child(n, "ServiceTypeCode")
	if party == nil || textOf(code) != thirdPartyService || r.inv.Spain != nil && r.inv.Spain.ThirdParty != nil {
		return false
	}
	p := new(invoice.Party)
	r.enter(n)
	for _, c := range n.Children {
		switch c {
		case code:
			r.text(c)
		case party:
			r.party(c, p, roleShipTo)
		default:
			r.unread(c)
		}
	}
	r.leave()
	r.spain().ThirdParty = p
	return true
}

// chargeTaxTotal reads n, the cac:TaxTotal of a document level charge, into
// the tax other than VAT of the charge (BG-ES-2). The amount of the
// cac:TaxTotal, which the annex writes twice (BT-ES-8), is implied when it is
// that of the cac:TaxSubtotal; another one is kept.
func (r *reader) chargeTaxTotal(n *xmltree.Node, ac *invoice.AllowanceCharge) bool {
	sub := child(n, "TaxSubtotal")
	if sub == nil {
		return false
	}
	t := new(invoice.SpainChargeTax)
	var total *xmltree.Node
	r.enter(n)
	for _, c := range n.Children {
		switch {
		case c == sub:
			r.chargeTaxSubtotal(c, t)
		case c.Name == "TaxAmount" && total == nil:
			total = c
		default:
			r.unread(c)
		}
	}
	if total != nil {
		if d, ok := r.plainDecimal(total, "TaxAmount"); ok && d.IsSet() && d.Equal(t.Amount) {
			r.decimal(total)
		} else {
			r.unread(total)
		}
	}
	r.leave()
	ac.Spain = t
	return true
}

// chargeTaxSubtotal reads the cac:TaxSubtotal of the cac:TaxTotal of a
// document level charge: the base (BT-ES-6), the amount (BT-ES-8), the rate
// (BT-ES-7) and the type of tax (BT-ES-9).
func (r *reader) chargeTaxSubtotal(n *xmltree.Node, t *invoice.SpainChargeTax) {
	r.enter(n)
	var baseDone, amtDone, catDone bool
	for _, c := range n.Children {
		switch {
		case c.Name == "TaxableAmount" && !baseDone:
			baseDone = true
			t.TaxableBase = r.decimal(c)
		case c.Name == "TaxAmount" && !amtDone:
			amtDone = true
			t.Amount = r.decimal(c)
		case c.Name == "TaxCategory" && !catDone:
			catDone = true
			r.chargeTaxCategory(c, t, true)
		default:
			r.unread(c)
		}
	}
	r.leave()
}

// lineChargeTax reads n, the cac:TaxCategory of a line charge, into the type
// of tax of the charge (BT-ES-22) when it has one.
func (r *reader) lineChargeTax(n *xmltree.Node, ac *invoice.AllowanceCharge) bool {
	if child(child(n, "TaxScheme"), "TaxTypeCode") == nil {
		return false
	}
	t := new(invoice.SpainChargeTax)
	r.chargeTaxCategory(n, t, false)
	ac.Spain = t
	return true
}

// chargeTaxCategory reads the cac:TaxCategory of the tax other than VAT of a
// charge: its rate when rate is set (BT-ES-7) and the code of its tax
// scheme (BT-ES-9, BT-ES-22). The annex gives the category and the tax
// scheme no identifier: one is kept.
func (r *reader) chargeTaxCategory(n *xmltree.Node, t *invoice.SpainChargeTax, rate bool) {
	r.enter(n)
	var rateDone, schemeDone bool
	for _, c := range n.Children {
		switch {
		case c.Name == "Percent" && rate && !rateDone:
			rateDone = true
			t.Rate = r.decimal(c)
		case c.Name == "TaxScheme" && !schemeDone:
			schemeDone = true
			r.enter(c)
			for _, k := range c.Children {
				if k.Name == "TaxTypeCode" && t.Type == "" {
					t.Type = r.text(k)
					continue
				}
				r.unread(k)
			}
			r.leave()
		default:
			r.unread(c)
		}
	}
	r.leave()
}

// spainWithholdings reads n, the cac:WithholdingTaxTotal of the invoice, into
// the withholdings of the national block (BG-ES-4) when they are not read
// yet, and reports whether it did. The total (BT-ES-17) is implied when it
// is the sum of the withholdings; another one is kept.
func (r *reader) spainWithholdings(n *xmltree.Node) bool {
	if r.inv.Spain != nil && len(r.inv.Spain.Withholdings) > 0 {
		return false
	}
	var ws []invoice.SpainTax
	var total *xmltree.Node
	r.enter(n)
	for _, c := range n.Children {
		switch {
		case c.Name == "TaxAmount" && total == nil:
			total = c
		case c.Name == "TaxSubtotal":
			ws = append(ws, r.spainWithholding(c))
		default:
			r.unread(c)
		}
	}
	if total != nil {
		if d, ok := r.plainDecimal(total, "TaxAmount"); ok && d.IsSet() && len(ws) > 0 && d.Equal(withheld(ws)) {
			r.decimal(total)
		} else {
			r.unread(total)
		}
	}
	r.leave()
	if len(ws) > 0 {
		r.spain().Withholdings = ws
	}
	return true
}

// withheld returns the sum of the amounts of ws.
func withheld(ws []invoice.SpainTax) invoice.Decimal {
	sum := invoice.NewDecimal(0, 2)
	for i := range ws {
		sum = sum.Add(ws[i].Amount)
	}
	return sum
}

// spainWithholding reads a cac:TaxSubtotal of the cac:WithholdingTaxTotal:
// the base (BT-ES-18), the amount (BT-ES-19), and the rate (BT-ES-20) and
// the concept (BT-ES-21) of its category S in the scheme WTH.
func (r *reader) spainWithholding(n *xmltree.Node) invoice.SpainTax {
	var t invoice.SpainTax
	var baseDone, amtDone, catDone bool
	r.enter(n)
	for _, c := range n.Children {
		switch {
		case c.Name == "TaxableAmount" && !baseDone:
			baseDone = true
			t.TaxableBase = r.decimal(c)
		case c.Name == "TaxAmount" && !amtDone:
			amtDone = true
			t.Amount = r.decimal(c)
		case c.Name == "TaxCategory" && !catDone:
			catDone = true
			r.enter(c)
			var idDone, rateDone, schemeDone bool
			for _, k := range c.Children {
				switch {
				case k.Name == "ID" && !idDone && textOf(k) == "S":
					idDone = true
					r.text(k)
				case k.Name == "Percent" && !rateDone:
					rateDone = true
					t.Rate = r.decimal(k)
				case k.Name == "TaxScheme" && !schemeDone:
					schemeDone = true
					r.enter(k)
					var wthDone bool
					for _, s := range k.Children {
						switch {
						case s.Name == "ID" && !wthDone && textOf(s) == schemeWTH:
							wthDone = true
							r.text(s)
						case s.Name == "TaxTypeCode" && t.Concept == "":
							t.Concept = r.text(s)
						default:
							r.unread(s)
						}
					}
					r.leave()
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
	return t
}

// spainProperty reads n, a cac:AdditionalItemProperty of an invoice line,
// into the Spanish data of the line when it is a key of regime (BT-ES-24) or
// the cadastral reference of the line (BT-ES-23), and reports whether it
// did. The cadastral reference is read once.
func (r *reader) spainProperty(n *xmltree.Node, l *invoice.Line) bool {
	name, value, qualifier := child(n, "Name"), child(n, "Value"), child(n, "ValueQualifier")
	code := aeatCode(name, aeatLine)
	if value == nil || qualifier == nil || code != aeatRegime && code != aeatProperty ||
		code == aeatProperty && l.Spain != nil && l.Spain.Property != nil {
		return false
	}
	var v, q string
	r.enter(n)
	for _, c := range n.Children {
		switch c {
		case name:
			r.text(c)
		case value:
			v = r.text(c)
		case qualifier:
			q = r.text(c)
		default:
			r.unread(c)
		}
	}
	r.leave()
	ls := lineSpain(l)
	if code == aeatRegime {
		ls.Regimes = append(ls.Regimes, invoice.SpainRegime{Tax: q, Code: v})
	} else {
		ls.Property = &invoice.SpainProperty{Reference: v, Situation: q}
	}
	return true
}

// ---- Writing ----

// spainDocuments writes the cac:AdditionalDocumentReference elements of the
// national block: the QR code, the invoicing authorizations and the data of
// a corrective invoice.
func (w *writer) spainDocuments() {
	sp := w.sp
	if sp == nil {
		return
	}
	if sp.QR != "" || sp.QRType != "" {
		w.aeatDocument(aeatQR, "cbc:UUID", sp.QR, sp.QRType)
	}
	for _, a := range sp.Authorizations {
		w.aeatDocument(aeatAUT, "cbc:UUID", a.Reference, a.Description)
	}
	if rc := sp.Rectification; rc != nil {
		if rc.Type != "" || rc.TypeDescription != "" {
			w.aeatDocument(aeatRectType, "cbc:DocumentTypeCode", rc.Type, rc.TypeDescription)
		}
		if rc.Mode != "" || rc.ModeDescription != "" {
			w.aeatDocument(aeatRectMode, "cbc:DocumentTypeCode", rc.Mode, rc.ModeDescription)
		}
		for _, a := range rc.Amounts {
			w.aeatDocument(aeatRectAmounts, "cbc:DocumentTypeCode", a.Code, a.Amount.String())
		}
	}
	for _, f := range []string{"QR", "QRType", "Authorizations", "Rectification"} {
		w.carry("Spain." + f)
	}
}

// aeatDocument writes a cac:AdditionalDocumentReference of the AEAT: the
// code of list L10, the value in the element name (cbc:UUID or
// cbc:DocumentTypeCode) and the description (BT-123).
func (w *writer) aeatDocument(code, name, value, desc string) {
	w.start("cac:AdditionalDocumentReference")
	w.leafReq("cbc:ID", aeatSchema+code)
	w.leafReq(name, value)
	w.leaf("cbc:DocumentDescription", desc)
	w.end("cac:AdditionalDocumentReference")
}

// localTaxScheme writes a NIF in the local tax scheme of the annex.
func (w *writer) localTaxScheme(id string) {
	w.start("cac:PartyTaxScheme")
	w.leafAttr("cbc:CompanyID", "schemeID", "FC", id)
	w.start("cac:TaxScheme")
	w.leafReq("cbc:ID", schemeLOC)
	w.end("cac:TaxScheme")
	w.end("cac:PartyTaxScheme")
}

// thirdPartyFields are the fields of a party that BG-ES-1 carries.
var thirdPartyFields = map[string]bool{"Name": true, "VATID": true, "TaxRegistrationID": true}

// thirdParty writes the cac:ServiceProviderParty of the third party that
// issues the invoice (BG-ES-1): its NIF (BT-ES-4), in the local tax scheme
// for a tax registration identifier and in the VAT scheme for a VAT
// identifier, and its name (BT-ES-3). The other fields of the party are
// lost.
func (w *writer) thirdParty() {
	p := w.sp.ThirdParty
	w.start("cac:ServiceProviderParty")
	w.leafReq("cbc:ServiceTypeCode", thirdPartyService)
	w.start("cac:Party")
	if p.TaxRegistrationID != "" {
		w.localTaxScheme(p.TaxRegistrationID)
	}
	if p.VATID != "" {
		w.taxScheme(p.VATID, "VAT", "")
	}
	w.start("cac:PartyLegalEntity")
	w.leafReq("cbc:RegistrationName", p.Name)
	w.end("cac:PartyLegalEntity")
	w.end("cac:Party")
	w.end("cac:ServiceProviderParty")
	v := reflect.ValueOf(p).Elem()
	for i := range v.NumField() {
		if f := v.Type().Field(i).Name; !thirdPartyFields[f] && !v.Field(i).IsZero() {
			w.lose("EXT Spain.ThirdParty." + f)
		}
	}
	w.carry("Spain.ThirdParty")
}

// prepaidPayment writes the payment date (BT-ES-2), which a credit note
// cannot carry.
func (w *writer) prepaidPayment() {
	if w.sp == nil || w.sp.PaymentDate.IsZero() || w.credit {
		return
	}
	w.start("cac:PrepaidPayment")
	w.date("cbc:PaidDate", w.sp.PaymentDate)
	w.end("cac:PrepaidPayment")
	w.carry("Spain.PaymentDate")
}

// chargeTax writes the tax other than VAT of a charge: the cac:TaxTotal of
// a document level charge (BG-ES-2), whose amount is written twice, or the
// cac:TaxCategory of a line charge (BT-ES-22), which has only the type of
// tax (see carryChargeTax).
func (w *writer) chargeTax(t *invoice.SpainChargeTax, document bool) {
	if !document {
		w.start("cac:TaxCategory")
		w.start("cac:TaxScheme")
		w.leafReq("cbc:TaxTypeCode", t.Type)
		w.end("cac:TaxScheme")
		w.end("cac:TaxCategory")
		return
	}
	w.start("cac:TaxTotal")
	w.amountReq("cbc:TaxAmount", t.Amount, w.cur)
	w.start("cac:TaxSubtotal")
	w.amount("cbc:TaxableAmount", t.TaxableBase)
	w.amountReq("cbc:TaxAmount", t.Amount, w.cur)
	w.start("cac:TaxCategory")
	w.dec("cbc:Percent", t.Rate)
	w.start("cac:TaxScheme")
	w.leafReq("cbc:TaxTypeCode", t.Type)
	w.end("cac:TaxScheme")
	w.end("cac:TaxCategory")
	w.end("cac:TaxSubtotal")
	w.end("cac:TaxTotal")
}

// carryChargeTax records what chargeTax wrote of the tax other than VAT of
// a charge, whose national data term is term: all of it at document level,
// the type of tax of a line charge, whose other fields are lost.
func (w *writer) carryChargeTax(t *invoice.SpainChargeTax, document bool, term string) {
	if document {
		w.carryAll(term, t)
		return
	}
	w.carry(term + ".Type")
}

// spainWithholdings writes the cac:WithholdingTaxTotal of the withholdings
// (BG-ES-4), whose amount is their sum (BT-ES-17); a credit note cannot
// carry them. The UBL of the AEAT has no tax type: the Facturae data of the
// withholdings is lost.
func (w *writer) spainWithholdings() {
	if w.sp == nil || len(w.sp.Withholdings) == 0 || w.credit {
		return
	}
	ws := w.sp.Withholdings
	w.start("cac:WithholdingTaxTotal")
	w.amountReq("cbc:TaxAmount", withheld(ws), w.cur)
	for i := range ws {
		t := &ws[i]
		w.start("cac:TaxSubtotal")
		w.amount("cbc:TaxableAmount", t.TaxableBase)
		w.amountReq("cbc:TaxAmount", t.Amount, w.cur)
		w.start("cac:TaxCategory")
		w.leafReq("cbc:ID", "S")
		w.dec("cbc:Percent", t.Rate)
		w.start("cac:TaxScheme")
		w.leafReq("cbc:ID", schemeWTH)
		w.leaf("cbc:TaxTypeCode", t.Concept)
		w.end("cac:TaxScheme")
		w.end("cac:TaxCategory")
		w.end("cac:TaxSubtotal")
		w.loseText(t.Type, "EXT Spain.Withholdings.Type")
		w.loseIf(t.TaxableEuros.IsSet(), "EXT Spain.Withholdings.TaxableEuros")
		w.loseIf(t.AmountEuros.IsSet(), "EXT Spain.Withholdings.AmountEuros")
		w.loseIf(t.Output != nil, "EXT Spain.Withholdings.Output")
	}
	w.end("cac:WithholdingTaxTotal")
	w.carry("Spain.Withholdings")
}

// spainProperties writes the keys of the regime (BT-ES-24) and the cadastral
// reference (BT-ES-23) of a line.
func (w *writer) spainProperties(ls *invoice.SpainLine) {
	for _, g := range ls.Regimes {
		w.itemProperty(aeatRegime, g.Code, g.Tax)
	}
	if p := ls.Property; p != nil {
		w.itemProperty(aeatProperty, p.Reference, p.Situation)
	}
}

// carryLineSpain records what was written of the Spanish data of the line l
// of index i: the keys of its regime, its cadastral reference and the type of
// tax of its charges.
func (w *writer) carryLineSpain(i int, l *invoice.Line) {
	prefix := "Lines[" + strconv.Itoa(i) + "]."
	if l.Spain != nil {
		w.carry(prefix + "Spain.Regimes")
		w.carry(prefix + "Spain.Property")
	}
	for j := range l.AllowancesCharges {
		if t := l.AllowancesCharges[j].Spain; t != nil {
			w.carryChargeTax(t, false, prefix+"AllowancesCharges["+strconv.Itoa(j)+"].Spain")
		}
	}
}

// itemProperty writes a cac:AdditionalItemProperty of the AEAT: the code of
// list L8, the value and its qualifier.
func (w *writer) itemProperty(code, value, qualifier string) {
	w.start("cac:AdditionalItemProperty")
	w.leafReq("cbc:Name", aeatLine+code)
	w.leafReq("cbc:Value", value)
	w.leafReq("cbc:ValueQualifier", qualifier)
	w.end("cac:AdditionalItemProperty")
}
