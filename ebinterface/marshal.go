package ebinterface

import (
	"errors"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/invoice"
)

// SchemaVersion is the version of the ebInterface documents that Marshal
// writes.
const SchemaVersion = "6.1"

// GeneratingSystem is the value of the attribute GeneratingSystem that
// Marshal writes when the national block does not give one.
const GeneratingSystem = "ZeRechnung"

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that ebInterface cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that ebInterface cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-11",
	// "BG-10"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "ebinterface: ebInterface cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Marshal writes inv as an ebInterface 6.1 invoice.
//
// The elements are written in the order of the ebInterface schema. Each
// value comes from the national blocks of the invoice (see invoice.Austria)
// when they hold it, and is otherwise derived from the EN 16931 fields, as
// the documentation of the package describes it: the document type from the
// invoice type code (BT-3), the payment method from the payment means type
// code (BT-81), the order reference of the invoice recipient from the buyer
// reference (BT-10) or, without one, from the purchase order reference
// (BT-13).
//
// Mandatory elements are always written, empty when the invoice has no value
// for them, so that a validator reports the missing value; a party without
// VAT identifier gets the value 00000000 that ebInterface foresees. Amounts
// and percentages are written with two decimals, quantities and prices with
// at most four, as the schema requires.
//
// The data that ebInterface cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the VAT point date
// (BT-7, BT-8), the project and contract references (BT-11, BT-12), the
// additional supporting documents (BG-24), the payee (BG-10) and the tax
// representative (BG-11), the note subject codes (BT-21), the line notes
// (BT-127), the payment means after the first one when they are not all
// credit transfers, the data of the EXTENDED profile, the national blocks of
// other countries, and every extension, whatever the syntax it was read
// from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("ebinterface: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	at := inv.Austria
	if at == nil {
		at = new(invoice.Austria)
	}
	w := writer{
		b:      make([]byte, 0, 4000+1200*len(inv.Lines)),
		indent: o.Indent,
		inv:    inv,
		at:     at,
	}
	w.b = append(w.b, xmlDeclaration...)
	w.b = append(w.b, "<Invoice"...)
	w.attr("xmlns", Namespace61)
	w.attr("GeneratingSystem", or(at.GeneratingSystem, GeneratingSystem))
	w.attr("DocumentType", w.documentType())
	w.attr("InvoiceCurrency", inv.Currency)
	if at.ManualProcessing {
		w.attr("ManualProcessing", "true")
	}
	if at.DocumentTitle != "" {
		w.attr("DocumentTitle", at.DocumentTitle)
	}
	if len(inv.Language) == 2 {
		w.attr("Language", inv.Language)
	}
	w.loseIf(inv.Language != "" && len(inv.Language) != 2, "EXT Language")
	w.loseIf(at.Language != "", "EXT Austria.Language")
	if inv.CopyIndicator {
		w.attr("IsDuplicate", "true")
	}
	w.b = append(w.b, '>')
	w.depth++
	w.leafReq("InvoiceNumber", inv.Number)
	w.dateReq("InvoiceDate", inv.IssueDate)
	w.references()
	w.exchange()
	w.delivery()
	w.party("Biller", &inv.Seller, "Seller")
	w.party("InvoiceRecipient", &inv.Buyer, "Buyer")
	w.details()
	if len(inv.AllowancesCharges) > 0 {
		w.start("ReductionAndSurchargeDetails")
		for i := range inv.AllowancesCharges {
			w.charge(&inv.AllowancesCharges[i], inv.Totals.LineTotal, true)
		}
		w.end("ReductionAndSurchargeDetails")
	}
	w.tax()
	t := &inv.Totals
	w.amountReq("TotalGrossAmount", t.GrandTotal)
	w.amount("PrepaidAmount", t.PaidAmount)
	w.amount("RoundingAmount", t.RoundingAmount)
	w.amountReq("PayableAmount", t.DuePayable)
	w.payment()
	w.conditions()
	w.comment()
	w.end("Invoice")
	if o.Indent {
		w.b = append(w.b, '\n')
	}
	w.unwritten()
	for _, e := range inv.Unmodeled() {
		w.lose("EXT " + e)
	}
	if o.Strict && len(w.losses) > 0 {
		return nil, &LossError{Terms: w.losses}
	}
	return w.b, nil
}

// writer appends XML to a byte slice.
type writer struct {
	b      []byte
	depth  int
	indent bool

	inv *invoice.Invoice
	at  *invoice.Austria // national block, never nil

	losses []string
}

// indentation is sliced to write a newline followed by the indentation of
// the current depth.
const indentation = "\n                                                                                "

func (w *writer) newline() {
	if !w.indent {
		return
	}
	w.b = append(w.b, indentation[:min(1+2*w.depth, len(indentation))]...)
}

// start writes the start tag of an aggregate.
func (w *writer) start(name string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
	w.depth++
}

// startAttrs writes the start tag of an aggregate with the attributes
// given as name and value pairs; the attributes without value are not
// written.
func (w *writer) startAttrs(name string, attrs ...string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.attrs(attrs)
	w.b = append(w.b, '>')
	w.depth++
}

// end writes the end tag of an aggregate.
func (w *writer) end(name string) {
	w.depth--
	w.newline()
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// attr writes an attribute in an open start tag.
func (w *writer) attr(name, value string) {
	w.b = append(w.b, ' ')
	w.b = append(w.b, name...)
	w.b = append(w.b, '=', '"')
	w.b = xmlenc.AppendEscaped(w.b, value, true)
	w.b = append(w.b, '"')
}

// attrs writes the attributes given as name and value pairs that have a
// value.
func (w *writer) attrs(attrs []string) {
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] != "" {
			w.attr(attrs[i], attrs[i+1])
		}
	}
}

// leafReq writes a leaf element, even when value is empty, with the
// attributes given as name and value pairs that have a value.
func (w *writer) leafReq(name, value string, attrs ...string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.attrs(attrs)
	w.b = append(w.b, '>')
	w.b = xmlenc.AppendEscaped(w.b, value, false)
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// leafAttr writes a leaf element with a mandatory attribute, both written
// even when empty.
func (w *writer) leafAttr(name, value, attr, attrValue string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.attr(attr, attrValue)
	w.b = append(w.b, '>')
	w.b = xmlenc.AppendEscaped(w.b, value, false)
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// leaf writes a leaf element when value is not empty.
func (w *writer) leaf(name, value string, attrs ...string) {
	if value != "" {
		w.leafReq(name, value, attrs...)
	}
}

// date writes a date (xs:date) when d is set.
func (w *writer) date(name string, d invoice.Date) {
	if !d.IsZero() {
		w.leafReq(name, d.String())
	}
}

// dateReq writes a date, empty when d is not set.
func (w *writer) dateReq(name string, d invoice.Date) {
	if d.IsZero() {
		w.leafReq(name, "")
		return
	}
	w.leafReq(name, d.String())
}

// fixed2 returns d with two decimals (Decimal2Type), or "" when d is not
// set.
func fixed2(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.StringFixed(2)
}

// amount writes an amount or a percentage with two decimals when d is set.
func (w *writer) amount(name string, d invoice.Decimal) { w.leaf(name, fixed2(d)) }

// amountReq writes an amount with two decimals, empty when d is not set.
func (w *writer) amountReq(name string, d invoice.Decimal) { w.leafReq(name, fixed2(d)) }

// fixed4 returns d with at most four decimals (Decimal4Type), or "" when
// d is not set. lost reports that the rounding changed the value.
func fixed4(d invoice.Decimal) (s string, lost bool) {
	if !d.IsSet() {
		return "", false
	}
	r := d.Round(min(d.Scale(), 4))
	return r.String(), !r.Equal(d)
}

// rate returns a VAT rate with two decimals, 0.00 when it is not set (the
// category O has none).
func rate(d invoice.Decimal) string {
	if !d.IsSet() {
		return "0.00"
	}
	return d.StringFixed(2)
}

// lose records a business term that ebInterface cannot carry.
func (w *writer) lose(term string) {
	for _, t := range w.losses {
		if t == term {
			return
		}
	}
	w.losses = append(w.losses, term)
}

// loseIf records term as lost when cond holds.
func (w *writer) loseIf(cond bool, term string) {
	if cond {
		w.lose(term)
	}
}

// or returns the first of values that is not empty.
func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// documentType returns the document type of the invoice: the one of the
// national block when it agrees with the invoice type code (BT-3), the one
// of the type code otherwise.
func (w *writer) documentType() string {
	code := w.inv.TypeCode
	dt := documentType(code)
	if a := w.at.DocumentType; a != "" {
		if typeCodes[a] != "" && (code == "" || typeCodes[a] == code) {
			dt = a
		} else {
			w.lose("EXT Austria.DocumentType")
		}
	}
	w.loseIf(code != "" && typeCodes[dt] != code, "BT-3")
	return dt
}

// references writes the preceding invoice references (BG-3): the cancelled
// original document, then the related documents.
func (w *writer) references() {
	refs := w.inv.PrecedingInvoices
	cancelled := -1
	for i := range refs {
		if a := refs[i].Austria; a != nil && a.Cancelled {
			cancelled = i
			break
		}
	}
	if cancelled >= 0 {
		w.reference("CancelledOriginalDocument", &refs[cancelled], cancelled)
	}
	for i := range refs {
		if i != cancelled {
			w.reference("RelatedDocument", &refs[i], i)
		}
	}
}

// reference writes the preceding invoice reference ref, the i-th.
func (w *writer) reference(name string, ref *invoice.DocumentReference, i int) {
	a := ref.Austria
	if a == nil {
		a = new(invoice.AustriaReference)
	}
	prefix := "EXT PrecedingInvoices[" + strconv.Itoa(i) + "]."
	w.loseIf(a.Cancelled && name != "CancelledOriginalDocument", prefix+"Austria.Cancelled")
	dt := ""
	if ref.TypeCode != "" {
		dt = documentType(ref.TypeCode)
		w.loseIf(typeCodes[dt] != ref.TypeCode, "EXT PrecedingInvoices.TypeCode")
	}
	if a.DocumentType != "" {
		if typeCodes[a.DocumentType] != "" && (ref.TypeCode == "" || typeCodes[a.DocumentType] == ref.TypeCode) {
			dt = a.DocumentType
		} else {
			w.lose(prefix + "Austria.DocumentType")
		}
	}
	w.start(name)
	w.leafReq("InvoiceNumber", ref.ID)
	if name == "CancelledOriginalDocument" {
		w.dateReq("InvoiceDate", ref.IssueDate)
	} else {
		w.date("InvoiceDate", ref.IssueDate)
	}
	w.leaf("DocumentType", dt)
	w.leaf("Comment", a.Comment)
	w.end(name)
	w.loseIf(ref.LineID != "", "EXT PrecedingInvoices.LineID")
}

// exchange writes the CurrencyExchangeInformation: the VAT accounting
// currency (BT-6) and its exchange rate.
func (w *writer) exchange() {
	inv := w.inv
	ce := inv.CurrencyExchange
	code := inv.TaxCurrency
	if ce != nil {
		code = or(code, ce.TargetCurrency)
	}
	if ce == nil || !ce.Rate.IsSet() {
		w.loseIf(code != "" && code != inv.Currency, "BT-6")
		w.loseIf(ce != nil, "EXT CurrencyExchange")
		return
	}
	w.start("CurrencyExchangeInformation")
	w.leafReq("Currency", code)
	w.leafReq("ExchangeRate", ce.Rate.Round(min(ce.Rate.Scale(), 8)).String())
	w.date("ExchangeRateDate", ce.Date)
	w.end("CurrencyExchangeInformation")
}

// delivery writes the Delivery: the despatch advice reference (BT-16), the
// delivery date (BT-72) or, without one, the invoicing period (BG-14), and
// the deliver-to party (BG-13).
func (w *writer) delivery() {
	inv := w.inv
	if inv.DespatchAdviceReference == "" && inv.DeliveryDate.IsZero() && inv.InvoicingPeriod.IsZero() && inv.ShipTo.IsZero() {
		return
	}
	w.start("Delivery")
	w.leaf("DeliveryID", inv.DespatchAdviceReference)
	switch p := inv.InvoicingPeriod; {
	case !inv.DeliveryDate.IsZero():
		w.dateReq("Date", inv.DeliveryDate)
		w.loseIf(!p.Start.IsZero() || !p.End.IsZero(), "BG-14")
	case !p.Start.IsZero() || !p.End.IsZero():
		w.period(p)
	default:
		w.dateReq("Date", invoice.Date{})
	}
	w.loseIf(inv.InvoicingPeriod.Description != "", "EXT InvoicingPeriod.Description")
	if p := inv.ShipTo; !p.IsZero() {
		w.address(p, "ShipTo")
		w.contact(p, "ShipTo")
		w.partyLosses(p, "ShipTo")
		w.loseIf(p.VATID != "", "EXT ShipTo.VATID")
		w.loseIf(!p.LegalRegistration.IsZero(), "EXT ShipTo.LegalRegistration")
		if ap := p.Austria; ap != nil {
			w.loseIf(ap.OrderDate != (invoice.Date{}) || ap.OrderDescription != "", "EXT ShipTo.Austria.OrderDate")
			w.loseIf(len(ap.FurtherIDs) > 0, "EXT ShipTo.Austria.FurtherIDs")
			w.loseIf(ap.AccountingArea != "" || ap.SubOrganizationID != "", "EXT ShipTo.Austria.AccountingArea")
		}
	}
	w.end("Delivery")
}

// period writes a PeriodType.
func (w *writer) period(p invoice.Period) {
	w.start("Period")
	w.dateReq("FromDate", p.Start)
	w.dateReq("ToDate", p.End)
	w.end("Period")
}

// party writes the Biller or the InvoiceRecipient p, whose role in the model
// is role.
func (w *writer) party(name string, p *invoice.Party, role string) {
	inv := w.inv
	ap := p.Austria
	if ap == nil {
		ap = new(invoice.AustriaParty)
	}
	biller := role == "Seller"
	w.start(name)
	w.leafReq("VATIdentificationNumber", or(p.VATID, noVATID))
	w.leaf("FurtherIdentification", p.LegalRegistration.ID, "IdentificationType", "FN")
	w.loseIf(p.LegalRegistration.Scheme != "", partyTerm(role, "LegalRegistration"))
	for _, id := range ap.FurtherIDs {
		w.leafAttr("FurtherIdentification", id.ID, "IdentificationType", id.Type)
	}
	order := inv.SalesOrderReference
	if !biller {
		order = or(inv.BuyerReference, inv.PurchaseOrderReference)
		w.loseIf(inv.BuyerReference != "" && inv.PurchaseOrderReference != "" && inv.BuyerReference != inv.PurchaseOrderReference, "BT-13")
	}
	if order != "" || !ap.OrderDate.IsZero() || ap.OrderDescription != "" {
		w.start("OrderReference")
		w.leafReq("OrderID", order)
		w.date("ReferenceDate", ap.OrderDate)
		w.leaf("Description", ap.OrderDescription)
		w.end("OrderReference")
	}
	w.address(p, role)
	w.contact(p, role)
	id := ""
	for _, pid := range p.IDs {
		switch {
		case pid.Scheme == "" && id == "":
			id = pid.ID
		case addressTypes[pid.Scheme] == "":
			w.lose(partyTerm(role, "IDs"))
		}
	}
	if biller {
		w.leaf("InvoiceRecipientsBillerID", id)
		w.loseIf(ap.AccountingArea != "" || ap.SubOrganizationID != "", "EXT Seller.Austria.AccountingArea")
	} else {
		w.leaf("BillersInvoiceRecipientID", id)
		w.leaf("AccountingArea", ap.AccountingArea)
		w.leaf("SubOrganizationID", ap.SubOrganizationID)
	}
	w.end(name)
	w.partyLosses(p, role)
}

// addressTypes gives the type of address identifier of the party
// identifier schemes that have one.
var addressTypes = map[string]string{invoice.SchemeGLN: "GLN", "0060": "DUNS"}

// address writes the Address of p, whose role in the model is role, when p
// has one.
func (w *writer) address(p *invoice.Party, role string) {
	ap := p.Austria
	if ap == nil {
		ap = new(invoice.AustriaParty)
	}
	a := p.Address
	email := ""
	if p.ElectronicAddress.Scheme == invoice.SchemeEmail {
		email = p.ElectronicAddress.ID
	} else {
		w.loseIf(!p.ElectronicAddress.IsZero(), partyTerm(role, "ElectronicAddress"))
	}
	hasID := len(ap.AddressIDs) > 0
	for _, id := range p.IDs {
		hasID = hasID || addressTypes[id.Scheme] != ""
	}
	if p.Name == "" && p.TradingName == "" && a.IsZero() && email == "" && !hasID &&
		ap.POBox == "" && ap.CountryName == "" && ap.Phone == "" {
		return
	}
	w.start("Address")
	for _, id := range p.IDs {
		if t := addressTypes[id.Scheme]; t != "" {
			w.leafReq("AddressIdentifier", id.ID, "AddressIdentifierType", t)
		}
	}
	for _, id := range ap.AddressIDs {
		w.leafReq("AddressIdentifier", id.ID, "AddressIdentifierType", id.Type)
	}
	w.leafReq("Name", p.Name)
	w.leaf("TradingName", p.TradingName)
	w.leaf("Street", a.Line1)
	w.leaf("POBox", ap.POBox)
	w.leafReq("Town", a.City)
	w.leafReq("ZIP", a.PostCode)
	w.leafReq("Country", or(ap.CountryName, a.CountryCode), "CountryCode", a.CountryCode)
	w.leaf("Phone", ap.Phone)
	w.leaf("Email", email)
	w.leaf("AdditionalInformation", a.Line2)
	w.leaf("AdditionalInformation", a.Line3)
	w.end("Address")
	w.loseIf(a.CountrySubdivision != "", partyTerm(role, "CountrySubdivision"))
}

// contact writes the Contact of p, whose role in the model is role, when p
// has one.
func (w *writer) contact(p *invoice.Party, role string) {
	c := p.Contact
	salutation := ""
	if p.Austria != nil {
		salutation = p.Austria.Salutation
	}
	if c == nil && salutation == "" {
		return
	}
	if c == nil {
		c = new(invoice.Contact)
	}
	w.start("Contact")
	w.leaf("Salutation", salutation)
	w.leafReq("Name", c.PersonName)
	w.leaf("Phone", c.Phone)
	w.leaf("Email", c.Email)
	w.end("Contact")
	w.loseIf(c.DepartmentName != "", partyTerm(role, "Department"))
}

// partyTerms gives the business terms of the party data that ebInterface
// cannot carry, by role and field.
var partyTerms = map[string]map[string]string{
	"Seller": {"IDs": "BT-29", "LegalRegistration": "BT-30", "TaxRegistrationID": "BT-32", "Description": "BT-33", "ElectronicAddress": "BT-34", "CountrySubdivision": "BT-39", "Department": "BT-41"},
	"Buyer":  {"IDs": "BT-46", "LegalRegistration": "BT-47", "ElectronicAddress": "BT-49", "CountrySubdivision": "BT-54", "Department": "BT-56"},
	"ShipTo": {"IDs": "BT-71", "CountrySubdivision": "BT-79"},
}

// partyTerm returns the business term of a field of the party data of a
// role.
func partyTerm(role, field string) string {
	if t, ok := partyTerms[role][field]; ok {
		return t
	}
	return "EXT " + role + "." + field
}

// partyLosses records the data of p, whose role in the model is role, that
// ebInterface cannot carry.
func (w *writer) partyLosses(p *invoice.Party, role string) {
	w.loseIf(p.TaxRegistrationID != "", partyTerm(role, "TaxRegistrationID"))
	w.loseIf(p.Description != "", partyTerm(role, "Description"))
	if role == "ShipTo" {
		for _, id := range p.IDs {
			w.loseIf(addressTypes[id.Scheme] == "", partyTerm(role, "IDs"))
		}
	}
}

// details writes the Details: the lines and the charges collected on behalf
// of a third party (BG-34).
func (w *writer) details() {
	inv := w.inv
	w.start("Details")
	w.leaf("HeaderDescription", w.at.HeaderDescription)
	w.start("ItemList")
	for i := range inv.Lines {
		w.line(&inv.Lines[i])
	}
	w.end("ItemList")
	w.leaf("FooterDescription", w.at.FooterDescription)
	for i := range inv.ThirdPartyCharges {
		tc := &inv.ThirdPartyCharges[i]
		w.start("BelowTheLineItem")
		w.leafReq("Description", tc.Reason)
		w.amountReq("LineItemAmount", tc.Amount)
		w.end("BelowTheLineItem")
	}
	w.end("Details")
}

// positiveInteger reports whether s is an xs:positiveInteger.
func positiveInteger(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return err == nil && n > 0
}

// line writes a ListLineItem.
func (w *writer) line(l *invoice.Line) {
	inv, it := w.inv, &l.Item
	w.start("ListLineItem")
	if positiveInteger(l.ID) {
		w.leafReq("PositionNumber", l.ID)
	} else {
		w.loseIf(l.ID != "", "BT-126")
	}
	w.leafReq("Description", it.Name)
	w.leaf("Description", it.Description)
	w.leaf("ArticleNumber", it.SellerID, "ArticleNumberType", "BillersArticleNumber")
	w.leaf("ArticleNumber", it.BuyerID, "ArticleNumberType", "InvoiceRecipientsArticleNumber")
	if it.GlobalID.Scheme == schemeGTIN {
		w.leafReq("ArticleNumber", it.GlobalID.ID, "ArticleNumberType", "GTIN")
	} else {
		w.loseIf(!it.GlobalID.IsZero(), "BT-157")
	}
	q, lost := fixed4(l.Quantity)
	w.loseIf(lost, "BT-129")
	w.leafAttr("Quantity", q, "Unit", l.UnitCode)
	price, lost := fixed4(l.NetPrice)
	w.loseIf(lost, "BT-146")
	base, lost := fixed4(l.PriceBaseQuantity)
	w.loseIf(lost, "BT-149")
	w.leafReq("UnitPrice", price, "BaseQuantity", base)
	if len(l.AllowancesCharges) > 0 {
		gross := l.NetAmount
		for i := range l.AllowancesCharges {
			if ac := &l.AllowancesCharges[i]; ac.Charge {
				gross = gross.Sub(ac.Amount)
			} else {
				gross = gross.Add(ac.Amount)
			}
		}
		w.start("ReductionAndSurchargeListLineItemDetails")
		for i := range l.AllowancesCharges {
			w.charge(&l.AllowancesCharges[i], gross, false)
		}
		w.end("ReductionAndSurchargeListLineItemDetails")
	}
	switch p := l.Period; {
	case !p.Start.IsZero() || !p.End.IsZero():
		w.start("Delivery")
		w.period(p)
		w.end("Delivery")
		w.loseIf(!l.DeliveryDate.IsZero(), "EXT Lines.DeliveryDate")
	case !l.DeliveryDate.IsZero():
		w.start("Delivery")
		w.dateReq("Date", l.DeliveryDate)
		w.end("Delivery")
	}
	if l.OrderReference != "" || l.OrderLineReference != "" {
		w.start("InvoiceRecipientsOrderReference")
		w.leafReq("OrderID", or(l.OrderReference, inv.BuyerReference, inv.PurchaseOrderReference))
		w.leaf("OrderPositionNumber", l.OrderLineReference)
		w.end("InvoiceRecipientsOrderReference")
	}
	for i := range it.Classifications {
		c := &it.Classifications[i]
		w.leafReq("Classification", c.Code, "ClassificationSchema", c.ListID)
		w.loseIf(c.ListVersionID != "" || c.Name != "", "BT-158")
	}
	for i := range it.Attributes {
		a := &it.Attributes[i]
		w.leafReq("AdditionalInformation", a.Value, "Key", a.Name)
		w.loseIf(a.TypeCode != "", "EXT Lines.Item.Attributes.TypeCode")
	}
	w.start("TaxItem")
	w.amountReq("TaxableAmount", l.NetAmount)
	w.leafAttr("TaxPercent", rate(l.VATRate), "TaxCategoryCode", l.VATCategoryCode)
	w.end("TaxItem")
	w.amountReq("LineItemAmount", l.NetAmount)
	w.end("ListLineItem")
	w.lineLosses(l)
}

// lineLosses records the data of the line l that ebInterface cannot carry.
func (w *writer) lineLosses(l *invoice.Line) {
	it := &l.Item
	w.loseIf(l.Note != "", "BT-127")
	w.loseIf(!l.ObjectIdentifier.IsZero(), "BT-128")
	w.loseIf(l.AccountingReference != "", "BT-133")
	w.loseIf(l.PriceDiscount.IsSet() && !l.PriceDiscount.IsZero(), "BT-147")
	w.loseIf(l.GrossPrice.IsSet(), "BT-148")
	w.loseIf(l.PriceBaseQuantityUnit != "" && l.PriceBaseQuantityUnit != l.UnitCode, "BT-150")
	w.loseIf(it.OriginCountry != "", "BT-159")
	w.loseIf(len(it.ReferencedProducts) > 0, "EXT Lines.Item.ReferencedProducts")
	w.loseIf(l.ParentID != "" || l.StatusCode != "" || l.StatusReasonCode != "", "EXT Lines.ParentID")
	w.loseIf(len(l.PriceAllowancesCharges) > 0, "EXT Lines.PriceAllowancesCharges")
	w.loseIf(l.DeliveryTerms != nil, "EXT Lines.DeliveryTerms")
	w.loseIf(len(l.UltimateCustomerOrders) > 0, "EXT Lines.UltimateCustomerOrders")
	w.loseIf(!l.ShipTo.IsZero() || !l.UltimateShipTo.IsZero(), "EXT Lines.ShipTo")
	w.loseIf(l.DeliveryNote != nil, "EXT Lines.DeliveryNote")
	w.loseIf(l.InvoiceReference != nil, "EXT Lines.InvoiceReference")
	w.loseIf(l.Period.Description != "", "EXT Lines.Period.Description")
}

// charge writes an allowance or a charge of the document (doc) or of a
// line: base is the amount its percentage applies to when it does not give
// one (the sum of the line net amounts for the document, the amount of the
// line before its allowances and charges for a line).
func (w *writer) charge(ac *invoice.AllowanceCharge, base invoice.Decimal, doc bool) {
	name := "Reduction"
	if ac.Charge {
		name = "Surcharge"
	}
	if !doc {
		name += "ListLineItem"
	}
	if ac.BaseAmount.IsSet() {
		base = ac.BaseAmount
	}
	w.start(name)
	w.amountReq("BaseAmount", base)
	w.amount("Percentage", ac.Percentage)
	w.amount("Amount", ac.Amount)
	w.leaf("Comment", ac.Reason)
	w.leaf("Classification", ac.ReasonCode)
	if doc {
		w.start("TaxItem")
		w.amountReq("TaxableAmount", ac.Amount)
		w.leafAttr("TaxPercent", rate(ac.VATRate), "TaxCategoryCode", ac.VATCategoryCode)
		w.end("TaxItem")
	}
	w.end(name)
}

// tax writes the Tax: the VAT breakdown (BG-23) and the other taxes.
func (w *writer) tax() {
	inv := w.inv
	w.start("Tax")
	acc := inv.Totals.TaxTotalInTaxCurrency
	code := inv.TaxCurrency
	if ce := inv.CurrencyExchange; ce != nil {
		code = or(code, ce.TargetCurrency)
	}
	single := len(inv.VATBreakdown) == 1 && acc.IsSet() && code != "" && code != inv.Currency
	for i := range inv.VATBreakdown {
		v := &inv.VATBreakdown[i]
		w.start("TaxItem")
		w.amountReq("TaxableAmount", v.TaxableAmount)
		w.leafAttr("TaxPercent", rate(v.Rate), "TaxCategoryCode", v.CategoryCode)
		w.amount("TaxAmount", v.TaxAmount)
		if single {
			w.leafAttr("AccountingCurrencyAmount", fixed2(acc), "Currency", code)
		}
		w.leaf("Comment", v.ExemptionReason)
		w.end("TaxItem")
		w.loseIf(v.ExemptionReasonCode != "", "BT-121")
	}
	w.loseIf(acc.IsSet() && code != inv.Currency && !single, "BT-111")
	for i := range w.at.OtherTaxes {
		t := &w.at.OtherTaxes[i]
		w.start("OtherTax")
		w.amount("TaxableAmount", t.TaxableAmount)
		if t.Rate.IsSet() {
			w.leafAttr("TaxPercent", t.Rate.StringFixed(2), "TaxCategoryCode", t.CategoryCode)
		}
		w.amountReq("TaxAmount", t.Amount)
		w.leafReq("Comment", t.Comment)
		w.end("OtherTax")
	}
	w.end("Tax")
}

// Kinds of payment means, for the choice of the payment method.
const (
	kindTransfer = iota
	kindDirectDebit
	kindCard
	kindOther
)

// kindOf returns the kind of payment means of a payment means type code
// (BT-81, UNTDID 4461).
func kindOf(code string) int {
	switch code {
	case invoice.PaymentCreditTransfer, invoice.PaymentSEPACreditTransfer, "31", "42":
		return kindTransfer
	case invoice.PaymentDirectDebit, invoice.PaymentSEPADirectDebit:
		return kindDirectDebit
	case invoice.PaymentCard, "54", "55":
		return kindCard
	}
	return kindOther
}

// payment writes the PaymentMethod: the kind of the first payment means
// (BG-16), with the accounts of all the credit transfers.
func (w *writer) payment() {
	inv, at := w.inv, w.at
	means := inv.PaymentMeans
	mandate := ""
	if len(inv.PaymentTerms) > 0 {
		mandate = inv.PaymentTerms[0].DirectDebitMandateID
	}
	kind := kindOther
	if len(means) > 0 {
		kind = kindOf(means[0].TypeCode)
	}
	if at.NoPayment {
		kind = -1
	}
	w.loseIf(inv.RemittanceInformation != "" && (len(means) == 0 || kind != kindTransfer), "BT-83")
	w.loseIf(at.PaymentReferenceCheckSum != "" && (len(means) == 0 || kind != kindTransfer), "EXT Austria.PaymentReferenceCheckSum")
	w.loseIf(at.ConsolidatorPayable && (len(means) == 0 || kind != kindTransfer), "EXT Austria.ConsolidatorPayable")
	w.loseIf(inv.CreditorReferenceID != "" && kind != kindDirectDebit, "BT-90")
	w.loseIf(mandate != "" && kind != kindDirectDebit, "BT-89")
	w.loseIf((at.DirectDebitType != "" || !at.DebitCollectionDate.IsZero()) && kind != kindDirectDebit, "EXT Austria.DirectDebitType")
	if len(means) == 0 && !at.NoPayment {
		return
	}
	w.start("PaymentMethod")
	if len(means) > 0 {
		w.leaf("Comment", means[0].Information)
	}
	for i := 1; i < len(means); i++ {
		w.loseIf(means[i].Information != "" && means[i].Information != means[0].Information, "BT-82")
	}
	switch kind {
	case -1:
		w.leafReq("NoPayment", "")
		w.loseIf(len(means) > 0, "BG-16")
	case kindTransfer:
		consolidator := ""
		if at.ConsolidatorPayable {
			consolidator = "true"
		}
		w.startAttrs("UniversalBankTransaction", "ConsolidatorPayable", consolidator)
		for i := range means {
			pm := &means[i]
			if kindOf(pm.TypeCode) != kindTransfer {
				w.lose("BG-16")
				continue
			}
			w.loseIf(pm.TypeCode != transferCode(pm), "BT-81")
			if pm.PayeeIBAN == "" && pm.PayeeProprietaryID == "" && pm.PayeeBIC == "" && pm.PayeeAccountName == "" {
				continue
			}
			w.start("BeneficiaryAccount")
			w.leaf("BIC", pm.PayeeBIC)
			w.leaf("BankAccountNr", pm.PayeeProprietaryID)
			w.leaf("IBAN", pm.PayeeIBAN)
			w.leaf("BankAccountOwner", pm.PayeeAccountName)
			w.end("BeneficiaryAccount")
			w.meansLosses(pm, i)
		}
		w.leaf("PaymentReference", inv.RemittanceInformation, "CheckSum", at.PaymentReferenceCheckSum)
		w.end("UniversalBankTransaction")
	case kindDirectDebit:
		pm := &means[0]
		w.loseIf(pm.TypeCode != invoice.PaymentSEPADirectDebit, "BT-81")
		w.start("SEPADirectDebit")
		w.leaf("Type", at.DirectDebitType)
		w.leaf("BIC", pm.PayerBIC)
		w.leaf("IBAN", pm.PayerIBAN)
		w.leaf("BankAccountOwner", pm.PayerAccountName)
		w.leaf("CreditorID", inv.CreditorReferenceID)
		w.leaf("MandateReference", mandate)
		w.date("DebitCollectionDate", at.DebitCollectionDate)
		w.end("SEPADirectDebit")
		w.meansLosses(pm, 0)
		w.loseIf(len(means) > 1, "BG-16")
	case kindCard:
		pm := &means[0]
		w.loseIf(pm.TypeCode != invoice.PaymentCard, "BT-81")
		w.start("PaymentCard")
		w.leafReq("PrimaryAccountNumber", pm.CardID)
		w.leaf("CardHolderName", pm.CardholderName)
		w.end("PaymentCard")
		w.meansLosses(pm, 0)
		w.loseIf(len(means) > 1, "BG-16")
	default:
		w.loseIf(means[0].TypeCode != paymentOther, "BT-81")
		w.leafReq("OtherPayment", "")
		w.meansLosses(&means[0], 0)
		w.loseIf(len(means) > 1, "BG-16")
	}
	w.end("PaymentMethod")
}

// transferCode returns the payment means type code that a credit transfer
// is read back with: SEPA credit transfer (58) for an IBAN, credit transfer
// (30) otherwise.
func transferCode(pm *invoice.PaymentMeans) string {
	if pm.PayeeIBAN != "" {
		return invoice.PaymentSEPACreditTransfer
	}
	return invoice.PaymentCreditTransfer
}

// meansLosses records the data of the payment means pm, the i-th, that its
// payment method does not carry.
func (w *writer) meansLosses(pm *invoice.PaymentMeans, i int) {
	switch kindOf(pm.TypeCode) {
	case kindTransfer:
		w.loseIf(pm.CardID != "" || pm.CardholderName != "", "BG-18")
		w.loseIf(pm.PayerIBAN != "", "BT-91")
	case kindDirectDebit:
		w.loseIf(pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" || pm.PayeeAccountName != "" || pm.PayeeBIC != "", "BG-17")
		w.loseIf(pm.CardID != "" || pm.CardholderName != "", "BG-18")
	case kindCard:
		w.loseIf(pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" || pm.PayeeAccountName != "" || pm.PayeeBIC != "", "BG-17")
		w.loseIf(pm.PayerIBAN != "", "BT-91")
	default:
		w.loseIf(pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" || pm.PayeeAccountName != "" || pm.PayeeBIC != "", "BG-17")
		w.loseIf(pm.CardID != "" || pm.CardholderName != "", "BG-18")
		w.loseIf(pm.PayerIBAN != "", "BT-91")
	}
	w.loseIf(pm.ID != "", "EXT PaymentMeans["+strconv.Itoa(i)+"].ID")
}

// conditions writes the PaymentConditions: the due date (BT-9), the
// discounts and the payment terms (BT-20).
func (w *writer) conditions() {
	inv, at := w.inv, w.at
	var t invoice.PaymentTerms
	if len(inv.PaymentTerms) > 0 {
		t = inv.PaymentTerms[0]
	}
	for i := 1; i < len(inv.PaymentTerms); i++ {
		u := &inv.PaymentTerms[i]
		w.loseIf(u.Description != "", "BT-20")
		w.loseIf(!u.DueDate.IsZero(), "BT-9")
		w.loseIf(u.DirectDebitMandateID != "", "BT-89")
	}
	for i := range inv.PaymentTerms {
		u := &inv.PaymentTerms[i]
		w.loseIf(u.PartialAmount.IsSet(), "EXT PaymentTerms.PartialAmount")
		w.loseIf(u.PaymentMeansID != "", "EXT PaymentTerms.PaymentMeansID")
	}
	if t.DueDate.IsZero() && t.Description == "" && len(at.Discounts) == 0 && !at.MinimumPayment.IsSet() {
		return
	}
	w.start("PaymentConditions")
	w.date("DueDate", t.DueDate)
	for i := range at.Discounts {
		d := &at.Discounts[i]
		w.start("Discount")
		w.dateReq("PaymentDate", d.PaymentDate)
		w.amount("BaseAmount", d.BaseAmount)
		w.amount("Percentage", d.Percentage)
		w.amount("Amount", d.Amount)
		w.leaf("Comment", d.Comment)
		w.end("Discount")
	}
	w.amount("MinimumPayment", at.MinimumPayment)
	w.leaf("Comment", t.Description)
	w.end("PaymentConditions")
}

// comment writes the Comment: the invoice notes (BG-1), one per line.
func (w *writer) comment() {
	var texts []string
	for i := range w.inv.Notes {
		n := &w.inv.Notes[i]
		w.loseIf(n.SubjectCode != "", "BT-21")
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
		if n.Content != "" {
			texts = append(texts, n.Content)
		}
	}
	w.leaf("Comment", strings.Join(texts, "\n"))
}

// unwritten records the EN 16931 data of the invoice that ebInterface
// cannot carry.
func (w *writer) unwritten() {
	inv := w.inv
	w.loseIf(!inv.TaxPointDate.IsZero(), "BT-7")
	w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	w.loseIf(inv.ProjectReference != "" || inv.ProjectName != "", "BT-11")
	w.loseIf(inv.ContractReference != "", "BT-12")
	w.loseIf(inv.ReceivingAdviceReference != "", "BT-15")
	for i := range inv.AdditionalDocuments {
		switch inv.AdditionalDocuments[i].TypeCode {
		case "50":
			w.lose("BT-17")
		case "130":
			w.lose("BT-18")
		default:
			w.lose("BG-24")
		}
	}
	w.loseIf(inv.BuyerAccountingReference != "", "BT-19")
	w.loseIf(inv.BusinessProcess != "", "BT-23")
	w.loseIf(!inv.Payee.IsZero(), "BG-10")
	w.loseIf(!inv.SellerTaxRepresentative.IsZero(), "BG-11")
	for _, p := range []struct {
		role  string
		party *invoice.Party
	}{
		{"SalesAgent", inv.SalesAgent}, {"BuyerAgent", inv.BuyerAgent}, {"Invoicer", inv.Invoicer},
		{"Invoicee", inv.Invoicee}, {"Payer", inv.Payer}, {"ProductEndUser", inv.ProductEndUser},
		{"UltimateShipTo", inv.UltimateShipTo}, {"ShipFrom", inv.ShipFrom},
	} {
		w.loseIf(!p.party.IsZero(), "EXT "+p.role)
	}
	w.loseIf(inv.DeliveryTerms != nil, "EXT DeliveryTerms")
	w.loseIf(inv.DeliveryNote != nil, "EXT DeliveryNote")
	w.loseIf(len(inv.UltimateCustomerOrders) > 0, "EXT UltimateCustomerOrders")
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.Contains(e, "Austria.") {
			w.lose(e)
		}
	}
}
