package ubltr

import (
	"encoding/base64"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/invoice"
)

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that UBL-TR cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that UBL-TR cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-10",
	// "BG-26"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "ubltr: UBL-TR cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Marshal writes inv as a UBL-TR 1.2.1 invoice (customization TR1.2), the
// UBL 2.1 Invoice of the e-Fatura and e-Arşiv of the GİB.
//
// The elements are written in the order of the schema of UBL-TR. The values
// that EN 16931 carries are written in the elements of UBL 2.1 that the
// syntax binding of EN 16931 gives them, where UBL-TR keeps these elements,
// as the documentation of the package describes it, and the others from the
// national blocks of the invoice (see invoice.Turkey). The values that
// UBL-TR requires are written from the national blocks when they hold
// them, and otherwise derived: the scenario TEMELFATURA, the type of
// invoice SATIS, or IADE for a credit note (BT-3 381), a name-based UUID
// from the seller, the number and the date of the invoice, the signature
// of the seller (see invoice.TurkeySignature), the VAT subtotal of each
// line from its net amount and rate, the totals of the taxes and of the
// lines.
//
// The UBL extension that receives the XML signature of the invoice is
// written empty: the schema of UBL-TR reports it until the invoice is
// signed. Mandatory elements are always written, empty when the invoice has
// no value for them, so that a validator reports the missing value.
//
// The data that UBL-TR cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the buyer reference
// (BT-10), the project reference (BT-11), the payee (BG-10), the remittance
// information (BT-83), the BIC of the account (BT-86), the payment cards
// (BG-18), the VAT category of the allowances and charges of the document
// (BT-95, BT-102), the VATEX code of the exemption reasons (BT-121), the
// period of a line (BG-26), the gross price (BT-148) and the attributes of
// an item (BG-32), the national blocks of other countries, and every
// extension, whatever the syntax it was read from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("ubltr: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	w := writer{indent: o.Indent, inv: inv, tr: inv.Turkey}
	if w.tr == nil {
		w.tr = new(invoice.Turkey)
	}
	w.b = make([]byte, 0, 8000+2000*len(inv.Lines))
	w.b = append(w.b, xmlDeclaration...)
	w.invoice()
	if o.Indent {
		w.b = append(w.b, '\n')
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
	open   int // length of b after the last start tag

	inv *invoice.Invoice
	tr  *invoice.Turkey // national block of the invoice, never nil

	losses []string
}

// indentation is sliced to write a newline followed by the indentation of
// the current depth.
const indentation = "\n                                                                                "

func (w *writer) newline() {
	if !w.indent || len(w.b) == len(xmlDeclaration) {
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
	w.open = len(w.b)
}

// end writes the end tag of an aggregate, on the line of its start tag
// when it is empty.
func (w *writer) end(name string) {
	w.depth--
	if len(w.b) != w.open {
		w.newline()
	}
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// attrs writes the attributes given as name and value pairs that have a
// value.
func (w *writer) attrs(attrs []string) {
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] == "" {
			continue
		}
		w.b = append(w.b, ' ')
		w.b = append(w.b, attrs[i]...)
		w.b = append(w.b, '=', '"')
		w.b = xmlenc.AppendEscaped(w.b, attrs[i+1], true)
		w.b = append(w.b, '"')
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

// str returns d as written, or "" when it is not set.
func str(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.String()
}

// dec writes a decimal when d is set.
func (w *writer) dec(name string, d invoice.Decimal) { w.leaf(name, str(d)) }

// amount writes an amount in the invoice currency when d is set.
func (w *writer) amount(name string, d invoice.Decimal) {
	if d.IsSet() {
		w.amountReq(name, d)
	}
}

// amountReq writes an amount in the invoice currency, empty when d is not
// set.
func (w *writer) amountReq(name string, d invoice.Decimal) {
	w.leafReq(name, str(d), "currencyID", w.inv.Currency)
}

// lose records a business term that UBL-TR cannot carry.
func (w *writer) lose(term string) {
	if !slices.Contains(w.losses, term) {
		w.losses = append(w.losses, term)
	}
}

// loseIf records term as lost when cond holds.
func (w *writer) loseIf(cond bool, term string) {
	if cond {
		w.lose(term)
	}
}

// or returns the first non-empty value.
func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// orDecimal returns d when it is set, e otherwise.
func orDecimal(d, e invoice.Decimal) invoice.Decimal {
	if d.IsSet() {
		return d
	}
	return e
}

// invoice writes the invoice.
func (w *writer) invoice() {
	inv, tr := w.inv, w.tr
	w.b = append(w.b, `<Invoice xmlns="`+nsInvoice+`" xmlns:cac="`+nsCAC+`" xmlns:cbc="`+nsCBC+`" xmlns:ext="`+nsEXT+`">`...)
	w.depth++
	w.start("ext:UBLExtensions")
	w.start("ext:UBLExtension")
	w.start("ext:ExtensionContent")
	w.end("ext:ExtensionContent")
	w.end("ext:UBLExtension")
	w.end("ext:UBLExtensions")
	w.leafReq("cbc:UBLVersionID", ublVersion)
	w.leafReq("cbc:CustomizationID", or(tr.CustomizationID, CustomizationID))
	w.leafReq("cbc:ProfileID", or(tr.ProfileID, profileBasic))
	w.leafReq("cbc:ID", inv.Number)
	w.leafReq("cbc:CopyIndicator", strconv.FormatBool(inv.CopyIndicator))
	w.leafReq("cbc:UUID", or(tr.UUID, uuidOf(inv)))
	w.dateReq("cbc:IssueDate", inv.IssueDate)
	w.leaf("cbc:IssueTime", tr.IssueTime)
	code := or(tr.TypeCode, typeOf(inv.TypeCode))
	w.leafReq("cbc:InvoiceTypeCode", code)
	w.loseIf(inv.TypeCode != "" && inv.TypeCode != typeCodeOf(code), "BT-3")
	for i := range inv.Notes {
		n := &inv.Notes[i]
		w.leaf("cbc:Note", n.Content)
		w.loseIf(n.SubjectCode != "", "BT-21")
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	w.leafReq("cbc:DocumentCurrencyCode", inv.Currency)
	w.leaf("cbc:TaxCurrencyCode", inv.TaxCurrency)
	w.leaf("cbc:PricingCurrencyCode", tr.PricingCurrency)
	w.leaf("cbc:PaymentCurrencyCode", tr.PaymentCurrency)
	w.leaf("cbc:PaymentAlternativeCurrencyCode", tr.PaymentAlternativeCurrency)
	w.leaf("cbc:AccountingCost", inv.BuyerAccountingReference)
	w.leafReq("cbc:LineCountNumeric", strconv.Itoa(len(inv.Lines)))
	if p := inv.InvoicingPeriod; !p.IsZero() || tr.PeriodStartTime != "" || tr.PeriodEndTime != "" {
		w.start("cac:InvoicePeriod")
		w.date("cbc:StartDate", p.Start)
		w.leaf("cbc:StartTime", tr.PeriodStartTime)
		w.date("cbc:EndDate", p.End)
		w.leaf("cbc:EndTime", tr.PeriodEndTime)
		w.leaf("cbc:Description", p.Description)
		w.end("cac:InvoicePeriod")
	}
	if inv.PurchaseOrderReference != "" || inv.SalesOrderReference != "" || !tr.OrderDate.IsZero() {
		w.start("cac:OrderReference")
		w.leafReq("cbc:ID", inv.PurchaseOrderReference)
		w.leaf("cbc:SalesOrderID", inv.SalesOrderReference)
		w.dateReq("cbc:IssueDate", w.dateOf(tr.OrderDate))
		w.end("cac:OrderReference")
	}
	for i := range inv.PrecedingInvoices {
		ref := &inv.PrecedingInvoices[i]
		w.start("cac:BillingReference")
		w.start("cac:InvoiceDocumentReference")
		w.leafReq("cbc:ID", ref.ID)
		w.dateReq("cbc:IssueDate", ref.IssueDate)
		w.leaf("cbc:DocumentTypeCode", ref.TypeCode)
		w.end("cac:InvoiceDocumentReference")
		w.end("cac:BillingReference")
		w.loseIf(ref.LineID != "", "EXT PrecedingInvoices.LineID")
	}
	w.reference("cac:DespatchDocumentReference", inv.DespatchAdviceReference, "", tr.DespatchDate)
	w.reference("cac:ReceiptDocumentReference", inv.ReceivingAdviceReference, "", tr.ReceiptDate)
	w.reference("cac:ContractDocumentReference", inv.ContractReference, tr.ContractScheme, tr.ContractDate)
	for i := range inv.AdditionalDocuments {
		w.additionalDocument(&inv.AdditionalDocuments[i])
	}
	w.signatures()
	w.start("cac:AccountingSupplierParty")
	w.party("cac:Party", &inv.Seller, "Seller", [3]string{"BT-28", "BT-36", "BT-162"})
	w.end("cac:AccountingSupplierParty")
	w.start("cac:AccountingCustomerParty")
	w.party("cac:Party", &inv.Buyer, "Buyer", [3]string{"BT-45", "BT-51", "BT-163"})
	w.end("cac:AccountingCustomerParty")
	if p := tr.BuyerCustomer; p != nil {
		w.start("cac:BuyerCustomerParty")
		w.party("cac:Party", p, "Turkey.BuyerCustomer", [3]string{})
		w.end("cac:BuyerCustomerParty")
	}
	if p := tr.SellerSupplier; p != nil {
		w.start("cac:SellerSupplierParty")
		w.party("cac:Party", p, "Turkey.SellerSupplier", [3]string{})
		w.end("cac:SellerSupplierParty")
	}
	if p := inv.SellerTaxRepresentative; !p.IsZero() {
		w.party("cac:TaxRepresentativeParty", p, "SellerTaxRepresentative", [3]string{"", "BT-65", "BT-164"})
	}
	w.delivery()
	w.paymentMeans()
	for i := range inv.PaymentTerms {
		t := &inv.PaymentTerms[i]
		if i == 0 && (t.Description != "" || !t.DueDate.IsZero()) {
			w.start("cac:PaymentTerms")
			w.leaf("cbc:Note", t.Description)
			w.date("cbc:PaymentDueDate", t.DueDate)
			w.end("cac:PaymentTerms")
		}
		w.loseIf(i > 0 && (t.Description != "" || !t.DueDate.IsZero()), "EXT PaymentTerms")
		w.loseIf(t.DirectDebitMandateID != "", "BT-89")
		w.loseIf(t.PartialAmount.IsSet() || t.PaymentMeansID != "", "EXT PaymentTerms.PartialAmount")
	}
	for i := range inv.AllowancesCharges {
		ac := &inv.AllowancesCharges[i]
		w.allowanceCharge(ac)
		if ac.Charge {
			w.loseIf(ac.VATCategoryCode != "", "BT-102")
			w.loseIf(ac.VATRate.IsSet(), "BT-103")
			w.loseIf(ac.ReasonCode != "", "BT-105")
		} else {
			w.loseIf(ac.VATCategoryCode != "", "BT-95")
			w.loseIf(ac.VATRate.IsSet(), "BT-96")
			w.loseIf(ac.ReasonCode != "", "BT-98")
		}
	}
	w.exchangeRate("cac:TaxExchangeRate", tr.TaxExchange)
	w.exchangeRate("cac:PricingExchangeRate", inv.CurrencyExchange)
	w.exchangeRate("cac:PaymentExchangeRate", tr.PaymentExchange)
	w.exchangeRate("cac:PaymentAlternativeExchangeRate", tr.PaymentAlternativeExchange)
	w.taxTotal()
	if len(tr.Withholding) > 0 || tr.WithholdingAmount.IsSet() {
		w.withholding(tr.Withholding, tr.WithholdingAmount)
	}
	w.monetaryTotal()
	for i := range inv.Lines {
		w.line(&inv.Lines[i])
	}
	w.depth--
	w.newline()
	w.b = append(w.b, "</Invoice>"...)
	w.unwritten()
	for _, e := range inv.Unmodeled() {
		w.lose("EXT " + e)
	}
}

// reference writes a document reference with its identifier, the scheme
// of the identifier and its date, which the schema requires.
func (w *writer) reference(name, id, scheme string, date invoice.Date) {
	if id == "" && scheme == "" && date.IsZero() {
		return
	}
	w.start(name)
	w.leafReq("cbc:ID", id, "schemeID", scheme)
	w.dateReq("cbc:IssueDate", w.dateOf(date))
	w.end(name)
}

// dateOf returns date, the date of a document that the invoice refers to,
// or the issue date of the invoice when it has none: the schema requires
// the date of these documents, which EN 16931 does not give.
func (w *writer) dateOf(date invoice.Date) invoice.Date {
	if date.IsZero() {
		return w.inv.IssueDate
	}
	return date
}

// additionalDocument writes an additional document reference (BG-24,
// BT-17, BT-18): its date, which the schema requires, is the issue date
// of the invoice when it has none.
func (w *writer) additionalDocument(d *invoice.AdditionalDocument) {
	w.start("cac:AdditionalDocumentReference")
	w.leafReq("cbc:ID", d.ID, "schemeID", d.ReferenceTypeCode)
	w.dateReq("cbc:IssueDate", w.dateOf(d.IssueDate))
	w.leaf("cbc:DocumentTypeCode", d.TypeCode)
	if d.Turkey != nil {
		w.leaf("cbc:DocumentType", d.Turkey.DocumentType)
	}
	w.leaf("cbc:DocumentDescription", d.Description)
	ta := d.Turkey
	if ta == nil {
		ta = new(invoice.TurkeyAttachment)
	}
	embedded := d.Attachment != nil || d.AttachmentMimeCode != "" || d.AttachmentFilename != "" ||
		ta.CharacterSetCode != "" || ta.EncodingCode != ""
	if embedded || d.URI != "" {
		w.start("cac:Attachment")
		if embedded {
			w.leafReq("cbc:EmbeddedDocumentBinaryObject", base64.StdEncoding.EncodeToString(d.Attachment),
				"mimeCode", d.AttachmentMimeCode, "encodingCode", ta.EncodingCode, "characterSetCode", ta.CharacterSetCode,
				"filename", d.AttachmentFilename)
		}
		if d.URI != "" {
			w.start("cac:ExternalReference")
			w.leafReq("cbc:URI", d.URI)
			w.end("cac:ExternalReference")
		}
		w.end("cac:Attachment")
	}
	w.end("cac:AdditionalDocumentReference")
}

// signatures writes the signatures of the invoice, the one of the seller
// when the national block holds none.
func (w *writer) signatures() {
	sigs := w.tr.Signatures
	if len(sigs) == 0 {
		sigs = []invoice.TurkeySignature{signatureOf(&w.inv.Seller)}
	}
	for i := range sigs {
		s := &sigs[i]
		w.start("cac:Signature")
		w.leafReq("cbc:ID", s.ID, "schemeID", s.IDScheme)
		p := s.Party
		if p == nil {
			p = new(invoice.Party)
		}
		w.party("cac:SignatoryParty", p, "Turkey.Signatures.Party", [3]string{})
		w.start("cac:DigitalSignatureAttachment")
		w.start("cac:ExternalReference")
		w.leafReq("cbc:URI", s.URI)
		w.end("cac:ExternalReference")
		w.end("cac:DigitalSignatureAttachment")
		w.end("cac:Signature")
	}
}

// party writes a party (PartyType) as the element name. The role names
// the party in the terms of the losses; terms gives the business terms of
// its trading name and of its second and third address lines, which UBL-TR
// cannot carry ("" for "EXT <role>.<Field>").
func (w *writer) party(name string, p *invoice.Party, role string, terms [3]string) {
	tp := p.Turkey
	if tp == nil {
		tp = new(invoice.TurkeyParty)
	}
	w.start(name)
	w.leaf("cbc:WebsiteURI", tp.WebsiteURI)
	if e := p.ElectronicAddress; !e.IsZero() {
		w.leafReq("cbc:EndpointID", e.ID, "schemeID", e.Scheme)
	}
	w.leaf("cbc:IndustryClassificationCode", tp.IndustryClassificationCode)
	ids := 0
	if id := p.TaxRegistrationID; id != "" {
		w.partyID(id, or(tp.TaxIDScheme, taxScheme(id)))
		ids++
	}
	for _, id := range p.IDs {
		w.partyID(id.ID, id.Scheme)
		ids++
	}
	if ids == 0 {
		w.partyID("", "")
	}
	if p.Name != "" && (tp.Person == nil || p.Name != tp.Person.Name()) {
		w.start("cac:PartyName")
		w.leafReq("cbc:Name", p.Name)
		w.end("cac:PartyName")
	}
	w.address("cac:PostalAddress", p.Address, tp.Address)
	if p.VATID != "" || tp.TaxOffice != "" {
		w.start("cac:PartyTaxScheme")
		w.leaf("cbc:CompanyID", p.VATID)
		w.start("cac:TaxScheme")
		w.leaf("cbc:Name", tp.TaxOffice)
		w.end("cac:TaxScheme")
		w.end("cac:PartyTaxScheme")
	}
	if tp.RegistrationName != "" || !p.LegalRegistration.IsZero() {
		w.start("cac:PartyLegalEntity")
		w.leaf("cbc:RegistrationName", tp.RegistrationName)
		if l := p.LegalRegistration; !l.IsZero() {
			w.leafReq("cbc:CompanyID", l.ID, "schemeID", l.Scheme)
		}
		w.end("cac:PartyLegalEntity")
	}
	if c := p.Contact; c != nil || tp.Fax != "" {
		if c == nil {
			c = new(invoice.Contact)
		}
		w.start("cac:Contact")
		w.leaf("cbc:Name", c.PersonName)
		w.leaf("cbc:Telephone", c.Phone)
		w.leaf("cbc:Telefax", tp.Fax)
		w.leaf("cbc:ElectronicMail", c.Email)
		w.end("cac:Contact")
		w.loseIf(c.DepartmentName != "", "EXT "+role+".Contact.DepartmentName")
	}
	if ps := tp.Person; ps != nil {
		w.start("cac:Person")
		w.leafReq("cbc:FirstName", ps.FirstName)
		w.leafReq("cbc:FamilyName", ps.FamilyName)
		w.leaf("cbc:Title", ps.Title)
		w.leaf("cbc:MiddleName", ps.MiddleName)
		w.leaf("cbc:NameSuffix", ps.NameSuffix)
		w.leaf("cbc:NationalityID", ps.NationalityID)
		if a := ps.Account; a != nil {
			w.account("cac:FinancialAccount", a)
		}
		if d := ps.IdentityDocument; d != nil {
			w.start("cac:IdentityDocumentReference")
			w.leafReq("cbc:ID", d.ID)
			w.dateReq("cbc:IssueDate", d.IssueDate)
			w.leaf("cbc:DocumentTypeCode", d.TypeCode)
			w.leaf("cbc:DocumentType", d.Type)
			w.end("cac:IdentityDocumentReference")
		}
		w.end("cac:Person")
	}
	w.end(name)
	term := func(i int, field string) string {
		if terms[i] != "" {
			return terms[i]
		}
		return "EXT " + role + "." + field
	}
	w.loseIf(p.TradingName != "", term(0, "TradingName"))
	w.loseIf(p.Address.Line2 != "", term(1, "Address.Line2"))
	w.loseIf(p.Address.Line3 != "", term(2, "Address.Line3"))
	w.loseIf(p.Description != "", "EXT "+role+".Description")
}

// partyID writes a party identifier, which the schema requires.
func (w *writer) partyID(id, scheme string) {
	w.start("cac:PartyIdentification")
	w.leafReq("cbc:ID", id, "schemeID", scheme)
	w.end("cac:PartyIdentification")
}

// address writes a postal address (AddressType) as the element name,
// with the district (CitySubdivisionName), the city and the name of the
// country, which the schema requires.
func (w *writer) address(name string, a invoice.Address, ta invoice.TurkeyAddress) {
	w.start(name)
	w.leaf("cbc:ID", ta.ID)
	w.leaf("cbc:Postbox", ta.Postbox)
	w.leaf("cbc:Room", ta.Room)
	w.leaf("cbc:StreetName", a.Line1)
	w.leaf("cbc:BlockName", ta.BlockName)
	w.leaf("cbc:BuildingName", ta.BuildingName)
	w.leaf("cbc:BuildingNumber", ta.BuildingNumber)
	w.leafReq("cbc:CitySubdivisionName", ta.CitySubdivision)
	w.leafReq("cbc:CityName", a.City)
	w.leaf("cbc:PostalZone", a.PostCode)
	w.leaf("cbc:Region", a.CountrySubdivision)
	w.leaf("cbc:District", ta.District)
	w.start("cac:Country")
	w.leaf("cbc:IdentificationCode", a.CountryCode)
	w.leafReq("cbc:Name", or(ta.CountryName, countryName(a.CountryCode)))
	w.end("cac:Country")
	w.end(name)
}

// delivery writes the delivery of the invoice (BT-72, BG-13, the delivery
// terms): the address of the deliver-to party is the delivery address, its
// other data the delivery party, written when there is some.
func (w *writer) delivery() {
	inv := w.inv
	p := inv.ShipTo
	terms := inv.DeliveryTerms != nil && inv.DeliveryTerms.Code != ""
	if inv.DeliveryDate.IsZero() && p.IsZero() && !terms {
		return
	}
	w.start("cac:Delivery")
	w.date("cbc:ActualDeliveryDate", inv.DeliveryDate)
	if !p.IsZero() {
		var ta invoice.TurkeyAddress
		if p.Turkey != nil {
			ta = p.Turkey.Address
		}
		if !p.Address.IsZero() || !ta.IsZero() {
			w.address("cac:DeliveryAddress", p.Address, ta)
		}
		if hasPartyData(p) {
			w.party("cac:DeliveryParty", p, "ShipTo", [3]string{"", "BT-76", "BT-165"})
		} else {
			w.loseIf(p.Address.Line2 != "", "BT-76")
			w.loseIf(p.Address.Line3 != "", "BT-165")
		}
	}
	if terms {
		w.start("cac:DeliveryTerms")
		w.leafReq("cbc:ID", inv.DeliveryTerms.Code, "schemeID", schemeIncoterms)
		w.end("cac:DeliveryTerms")
	}
	w.end("cac:Delivery")
	if t := inv.DeliveryTerms; t != nil {
		w.loseIf(t.LocationCountryCode != "" || t.LocationName != "", "EXT DeliveryTerms.Location")
	}
}

// hasPartyData reports whether the deliver-to party p holds data other
// than its address.
func hasPartyData(p *invoice.Party) bool {
	q := *p
	q.Address, q.Extensions = invoice.Address{}, nil
	if q.Turkey != nil {
		t := *q.Turkey
		t.Address = invoice.TurkeyAddress{}
		q.Turkey = nil
		if !reflect.ValueOf(t).IsZero() {
			q.Turkey = &t
		}
	}
	return !q.IsZero()
}

// paymentMeans writes the means of payment (BG-16).
func (w *writer) paymentMeans() {
	for i := range w.inv.PaymentMeans {
		m := &w.inv.PaymentMeans[i]
		tp := m.Turkey
		if tp == nil {
			tp = new(invoice.TurkeyPayment)
		}
		w.start("cac:PaymentMeans")
		w.leafReq("cbc:PaymentMeansCode", m.TypeCode)
		w.date("cbc:PaymentDueDate", tp.DueDate)
		w.leaf("cbc:PaymentChannelCode", tp.ChannelCode)
		w.leaf("cbc:InstructionNote", m.Information)
		if m.PayerIBAN != "" {
			w.start("cac:PayerFinancialAccount")
			w.leafReq("cbc:ID", m.PayerIBAN)
			w.end("cac:PayerFinancialAccount")
		}
		a := invoice.TurkeyAccount{
			ID: or(m.PayeeIBAN, m.PayeeProprietaryID), Currency: tp.AccountCurrency, Note: tp.AccountNote,
			BranchName: tp.BranchName, BankName: tp.BankName,
		}
		if a != (invoice.TurkeyAccount{}) {
			w.account("cac:PayeeFinancialAccount", &a)
		}
		w.end("cac:PaymentMeans")
		w.loseIf(m.PayeeIBAN != "" && m.PayeeProprietaryID != "", "BT-84")
		w.loseIf(m.PayeeAccountName != "", "BT-85")
		w.loseIf(m.PayeeBIC != "", "BT-86")
		w.loseIf(m.CardID != "" || m.CardholderName != "", "BG-18")
		w.loseIf(m.PayerAccountName != "" || m.PayerBIC != "", "EXT PaymentMeans.PayerAccountName")
		w.loseIf(m.ID != "", "EXT PaymentMeans.ID")
	}
}

// account writes a bank account (FinancialAccountType) as the element name,
// with its identifier, which the schema requires.
func (w *writer) account(name string, a *invoice.TurkeyAccount) {
	w.start(name)
	w.leafReq("cbc:ID", a.ID)
	w.leaf("cbc:CurrencyCode", a.Currency)
	w.leaf("cbc:PaymentNote", a.Note)
	if a.BranchName != "" || a.BankName != "" {
		w.start("cac:FinancialInstitutionBranch")
		w.leaf("cbc:Name", a.BranchName)
		if a.BankName != "" {
			w.start("cac:FinancialInstitution")
			w.leafReq("cbc:Name", a.BankName)
			w.end("cac:FinancialInstitution")
		}
		w.end("cac:FinancialInstitutionBranch")
	}
	w.end(name)
}

// allowanceCharge writes an allowance or a charge: its percentage as a
// multiplier factor, a fraction in UBL-TR.
func (w *writer) allowanceCharge(ac *invoice.AllowanceCharge) {
	w.start("cac:AllowanceCharge")
	w.leafReq("cbc:ChargeIndicator", strconv.FormatBool(ac.Charge))
	w.leaf("cbc:AllowanceChargeReason", ac.Reason)
	if ac.Percentage.IsSet() {
		w.leafReq("cbc:MultiplierFactorNumeric", factorOf(ac.Percentage).String())
	}
	w.amountReq("cbc:Amount", ac.Amount)
	w.amount("cbc:BaseAmount", ac.BaseAmount)
	w.end("cac:AllowanceCharge")
}

// exchangeRate writes an exchange rate when x is not nil.
func (w *writer) exchangeRate(name string, x *invoice.CurrencyExchange) {
	if x == nil {
		return
	}
	w.start(name)
	w.leafReq("cbc:SourceCurrencyCode", x.SourceCurrency)
	w.leafReq("cbc:TargetCurrencyCode", x.TargetCurrency)
	w.leafReq("cbc:CalculationRate", str(x.Rate))
	w.date("cbc:Date", x.Date)
	w.end(name)
}

// subtotal writes a tax subtotal.
func (w *writer) subtotal(t *invoice.TurkeyTax) {
	w.start("cac:TaxSubtotal")
	w.amount("cbc:TaxableAmount", t.TaxableAmount)
	w.amountReq("cbc:TaxAmount", t.TaxAmount)
	w.dec("cbc:CalculationSequenceNumeric", t.CalculationSequence)
	w.dec("cbc:Percent", t.Percent)
	if t.BaseUnitMeasure.IsSet() {
		w.leafReq("cbc:BaseUnitMeasure", t.BaseUnitMeasure.String(), "unitCode", t.BaseUnitCode)
	}
	w.amount("cbc:PerUnitAmount", t.PerUnitAmount)
	w.start("cac:TaxCategory")
	w.leaf("cbc:Name", t.CategoryName)
	w.leaf("cbc:TaxExemptionReasonCode", t.ExemptionReasonCode)
	w.leaf("cbc:TaxExemptionReason", t.ExemptionReason)
	w.start("cac:TaxScheme")
	w.leaf("cbc:Name", t.Name)
	w.leaf("cbc:TaxTypeCode", t.TypeCode)
	w.end("cac:TaxScheme")
	w.end("cac:TaxCategory")
	w.end("cac:TaxSubtotal")
}

// taxTotal writes the taxes of the invoice: the other taxes, then the VAT
// breakdown (BG-23).
func (w *writer) taxTotal() {
	inv, tr := w.inv, w.tr
	w.start("cac:TaxTotal")
	w.amountReq("cbc:TaxAmount", orDecimal(tr.TaxAmount, taxAmountOf(inv, tr)))
	for i := range tr.Taxes {
		w.subtotal(&tr.Taxes[i])
	}
	for i := range inv.VATBreakdown {
		vb := &inv.VATBreakdown[i]
		tv := vb.Turkey
		if tv == nil {
			tv = new(invoice.TurkeyVAT)
		}
		code, name := taxVAT, or(tv.Name, nameVAT)
		if tv.NoTypeCode {
			code, name = "", tv.Name
		}
		w.subtotal(&invoice.TurkeyTax{
			TaxableAmount: vb.TaxableAmount, TaxAmount: vb.TaxAmount, CalculationSequence: tv.CalculationSequence,
			Percent: vb.Rate, CategoryName: tv.CategoryName, ExemptionReasonCode: tv.ExemptionReasonCode,
			ExemptionReason: vb.ExemptionReason, TypeCode: code, Name: name,
		})
		w.loseIf(vb.ExemptionReasonCode != "", "BT-121")
		w.loseIf(vb.CategoryCode != "" && vb.CategoryCode != categoryOf(vb.Rate, vb.TaxAmount), "BT-118")
	}
	w.end("cac:TaxTotal")
}

// withholding writes withheld taxes, with their total when it is set.
func (w *writer) withholding(ts []invoice.TurkeyTax, total invoice.Decimal) {
	w.start("cac:WithholdingTaxTotal")
	w.amountReq("cbc:TaxAmount", orDecimal(total, sumTaxes(ts)))
	for i := range ts {
		w.subtotal(&ts[i])
	}
	w.end("cac:WithholdingTaxTotal")
}

// monetaryTotal writes the totals of the invoice.
func (w *writer) monetaryTotal() {
	inv, tr := w.inv, w.tr
	t := &inv.Totals
	var docAllowances, docCharges, lineAllowances, lineCharges, nets, vat invoice.Decimal
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; ac.Charge {
			docCharges = sum(docCharges, ac.Amount)
		} else {
			docAllowances = sum(docAllowances, ac.Amount)
		}
	}
	for i := range inv.Lines {
		l := &inv.Lines[i]
		nets = sum(nets, l.NetAmount)
		for j := range l.AllowancesCharges {
			if ac := &l.AllowancesCharges[j]; ac.Charge {
				lineCharges = sum(lineCharges, ac.Amount)
			} else {
				lineAllowances = sum(lineAllowances, ac.Amount)
			}
		}
	}
	for i := range inv.VATBreakdown {
		vat = sum(vat, inv.VATBreakdown[i].TaxAmount)
	}
	w.start("cac:LegalMonetaryTotal")
	w.amountReq("cbc:LineExtensionAmount", orDecimal(tr.LineExtensionAmount, lineExtensionOf(inv)))
	w.amountReq("cbc:TaxExclusiveAmount", t.TaxBasisTotal)
	w.amountReq("cbc:TaxInclusiveAmount", t.GrandTotal)
	if a := orDecimal(tr.AllowanceTotal, sum(docAllowances, lineAllowances)); a.IsSet() && (tr.AllowanceTotal.IsSet() || !a.IsZero()) {
		w.amountReq("cbc:AllowanceTotalAmount", a)
	}
	if c := orDecimal(tr.ChargeTotal, sum(docCharges, lineCharges)); c.IsSet() && (tr.ChargeTotal.IsSet() || !c.IsZero()) {
		w.amountReq("cbc:ChargeTotalAmount", c)
	}
	w.amount("cbc:PayableRoundingAmount", t.RoundingAmount)
	w.amountReq("cbc:PayableAmount", t.DuePayable)
	w.end("cac:LegalMonetaryTotal")
	// The totals of EN 16931 that UBL-TR does not give, which Parse derives.
	w.loseIf(t.LineTotal.IsSet() && !zeroEqual(t.LineTotal, nets), "BT-106")
	w.loseIf(t.AllowanceTotal.IsSet() && !zeroEqual(t.AllowanceTotal, docAllowances), "BT-107")
	w.loseIf(t.ChargeTotal.IsSet() && !zeroEqual(t.ChargeTotal, docCharges), "BT-108")
	w.loseIf(t.TaxTotal.IsSet() && !zeroEqual(t.TaxTotal, vat), "BT-110")
	w.loseIf(t.TaxTotalInTaxCurrency.IsSet(), "BT-111")
	w.loseIf(t.PaidAmount.IsSet() && !t.PaidAmount.IsZero(), "BT-113")
}

// line writes an invoice line (BG-25).
func (w *writer) line(l *invoice.Line) {
	tl := l.Turkey
	if tl == nil {
		tl = new(invoice.TurkeyLine)
	}
	w.start("cac:InvoiceLine")
	w.leafReq("cbc:ID", l.ID)
	if l.Note != "" || len(tl.Notes) > 0 {
		w.leafReq("cbc:Note", l.Note)
		for _, n := range tl.Notes {
			w.leafReq("cbc:Note", n)
		}
	}
	w.leafReq("cbc:InvoicedQuantity", str(l.Quantity), "unitCode", l.UnitCode)
	w.amountReq("cbc:LineExtensionAmount", l.NetAmount)
	if l.OrderLineReference != "" {
		w.start("cac:OrderLineReference")
		w.leafReq("cbc:LineID", l.OrderLineReference)
		w.end("cac:OrderLineReference")
	}
	if d := tl.Delivery; d != nil {
		w.lineDelivery(d)
	}
	for i := range l.AllowancesCharges {
		ac := &l.AllowancesCharges[i]
		w.allowanceCharge(ac)
		if ac.Charge {
			w.loseIf(ac.ReasonCode != "", "BT-145")
		} else {
			w.loseIf(ac.ReasonCode != "", "BT-140")
		}
	}
	vat := tl.VAT
	if vat == nil && l.VATRate.IsSet() {
		d := lineVAT(l)
		vat = &d
	}
	if vat != nil || len(tl.Taxes) > 0 {
		w.start("cac:TaxTotal")
		w.amountReq("cbc:TaxAmount", orDecimal(tl.TaxAmount, lineTaxAmount(l, tl)))
		if vat != nil {
			w.subtotal(vat)
		}
		for i := range tl.Taxes {
			w.subtotal(&tl.Taxes[i])
		}
		w.end("cac:TaxTotal")
	}
	if len(tl.Withholding) > 0 || tl.WithholdingAmount.IsSet() {
		w.withholding(tl.Withholding, tl.WithholdingAmount)
	}
	w.item(l, tl)
	w.start("cac:Price")
	w.amountReq("cbc:PriceAmount", l.NetPrice)
	w.end("cac:Price")
	w.end("cac:InvoiceLine")
	w.lineLosses(l)
}

// lineDelivery writes the delivery of the goods of a line.
func (w *writer) lineDelivery(d *invoice.TurkeyDelivery) {
	w.start("cac:Delivery")
	if !d.Address.IsZero() || !d.AddressTR.IsZero() {
		w.address("cac:DeliveryAddress", d.Address, d.AddressTR)
	}
	if d.Terms != "" {
		w.start("cac:DeliveryTerms")
		w.leafReq("cbc:ID", d.Terms, "schemeID", schemeIncoterms)
		w.end("cac:DeliveryTerms")
	}
	if d.CustomsID != "" || d.TransportModeCode != "" || len(d.Packages) > 0 {
		w.start("cac:Shipment")
		w.leafReq("cbc:ID", "")
		if d.CustomsID != "" {
			w.start("cac:GoodsItem")
			w.leafReq("cbc:RequiredCustomsID", d.CustomsID)
			w.end("cac:GoodsItem")
		}
		if d.TransportModeCode != "" {
			w.start("cac:ShipmentStage")
			w.leafReq("cbc:TransportModeCode", d.TransportModeCode)
			w.end("cac:ShipmentStage")
		}
		if len(d.Packages) > 0 {
			w.start("cac:TransportHandlingUnit")
			for _, p := range d.Packages {
				w.start("cac:ActualPackage")
				w.leaf("cbc:ID", p.ID)
				w.dec("cbc:Quantity", p.Quantity)
				w.leaf("cbc:PackagingTypeCode", p.TypeCode)
				w.end("cac:ActualPackage")
			}
			w.end("cac:TransportHandlingUnit")
		}
		w.end("cac:Shipment")
	}
	w.end("cac:Delivery")
}

// item writes the item of a line (BG-31).
func (w *writer) item(l *invoice.Line, tl *invoice.TurkeyLine) {
	it := &l.Item
	ident := func(name, id string) {
		if id != "" {
			w.start(name)
			w.leafReq("cbc:ID", id)
			w.end(name)
		}
	}
	w.start("cac:Item")
	w.leaf("cbc:Description", it.Description)
	w.leafReq("cbc:Name", it.Name)
	w.leaf("cbc:Keyword", tl.Keyword)
	w.leaf("cbc:BrandName", tl.BrandName)
	w.leaf("cbc:ModelName", tl.ModelName)
	ident("cac:BuyersItemIdentification", it.BuyerID)
	ident("cac:SellersItemIdentification", it.SellerID)
	ident("cac:ManufacturersItemIdentification", tl.ManufacturerID)
	if g := it.GlobalID; !g.IsZero() {
		w.start("cac:AdditionalItemIdentification")
		w.leafReq("cbc:ID", g.ID, "schemeID", g.Scheme)
		w.end("cac:AdditionalItemIdentification")
	}
	if it.OriginCountry != "" || tl.OriginCountryName != "" {
		w.start("cac:OriginCountry")
		w.leaf("cbc:IdentificationCode", it.OriginCountry)
		w.leafReq("cbc:Name", or(tl.OriginCountryName, countryName(it.OriginCountry)))
		w.end("cac:OriginCountry")
	}
	for i := range it.Classifications {
		c := &it.Classifications[i]
		w.start("cac:CommodityClassification")
		w.leafReq("cbc:ItemClassificationCode", c.Code, "listID", c.ListID, "listVersionID", c.ListVersionID)
		w.end("cac:CommodityClassification")
		w.loseIf(c.Name != "", "EXT Lines.Item.Classifications.Name")
	}
	for i := range tl.Instances {
		in := &tl.Instances[i]
		w.start("cac:ItemInstance")
		w.leaf("cbc:ProductTraceID", in.ProductTraceID)
		w.date("cbc:ManufactureDate", in.ManufactureDate)
		w.leaf("cbc:ManufactureTime", in.ManufactureTime)
		w.date("cbc:BestBeforeDate", in.BestBeforeDate)
		w.leaf("cbc:RegistrationID", in.RegistrationID)
		w.leaf("cbc:SerialID", in.SerialID)
		if in.LotNumberID != "" || !in.LotExpiryDate.IsZero() {
			w.start("cac:LotIdentification")
			w.leaf("cbc:LotNumberID", in.LotNumberID)
			w.date("cbc:ExpiryDate", in.LotExpiryDate)
			w.end("cac:LotIdentification")
		}
		w.end("cac:ItemInstance")
	}
	w.end("cac:Item")
}

// lineLosses records the data of the line l that UBL-TR cannot carry.
func (w *writer) lineLosses(l *invoice.Line) {
	it := &l.Item
	w.loseIf(len(it.Attributes) > 0, "BG-32")
	w.loseIf(len(it.ReferencedProducts) > 0, "EXT Lines.Item.ReferencedProducts")
	w.loseIf(!l.Period.Start.IsZero() || !l.Period.End.IsZero(), "BG-26")
	w.loseIf(l.Period.Description != "", "EXT Lines.Period.Description")
	w.loseIf(!l.ObjectIdentifier.IsZero(), "BT-128")
	w.loseIf(l.AccountingReference != "", "BT-133")
	w.loseIf(l.PriceDiscount.IsSet(), "BT-147")
	w.loseIf(l.GrossPrice.IsSet(), "BT-148")
	w.loseIf(l.PriceBaseQuantity.IsSet(), "BT-149")
	w.loseIf(l.PriceBaseQuantityUnit != "", "BT-150")
	w.loseIf(l.VATCategoryCode != "" && l.VATCategoryCode != lineCategory(l), "BT-151")
	w.loseIf(len(l.PriceAllowancesCharges) > 0, "EXT Lines.PriceAllowancesCharges")
	w.loseIf(l.ParentID != "" || l.StatusCode != "" || l.StatusReasonCode != "", "EXT Lines.ParentID")
	w.loseIf(l.DeliveryTerms != nil, "EXT Lines.DeliveryTerms")
	w.loseIf(l.OrderReference != "", "EXT Lines.OrderReference")
	w.loseIf(len(l.UltimateCustomerOrders) > 0, "EXT Lines.UltimateCustomerOrders")
	w.loseIf(!l.ShipTo.IsZero() || !l.UltimateShipTo.IsZero(), "EXT Lines.ShipTo")
	w.loseIf(!l.DeliveryDate.IsZero(), "EXT Lines.DeliveryDate")
	w.loseIf(l.DeliveryNote != nil, "EXT Lines.DeliveryNote")
	w.loseIf(l.InvoiceReference != nil, "EXT Lines.InvoiceReference")
}

// lineCategory returns the VAT category of the line l that Parse reads
// back: that of its VAT subtotal.
func lineCategory(l *invoice.Line) string {
	if t := l.Turkey; t != nil && t.VAT != nil {
		return categoryOf(t.VAT.Percent, t.VAT.TaxAmount)
	}
	return categoryOf(l.VATRate, lineVAT(l).TaxAmount)
}

// unwritten records the data of the invoice that UBL-TR cannot carry.
func (w *writer) unwritten() {
	inv := w.inv
	w.loseIf(!inv.TaxPointDate.IsZero(), "BT-7")
	w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	w.loseIf(inv.BuyerReference != "", "BT-10")
	w.loseIf(inv.ProjectReference != "", "BT-11")
	w.loseIf(inv.ProjectName != "", "EXT ProjectName")
	w.loseIf(inv.BusinessProcess != "", "BT-23")
	w.loseIf(!inv.Payee.IsZero(), "BG-10")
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
	w.loseIf(inv.RemittanceInformation != "", "BT-83")
	w.loseIf(inv.CreditorReferenceID != "", "BT-90")
	w.loseIf(inv.DeliveryNote != nil, "EXT DeliveryNote")
	w.loseIf(len(inv.UltimateCustomerOrders) > 0, "EXT UltimateCustomerOrders")
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	w.loseIf(inv.Language != "", "EXT Language")
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.HasPrefix(e, "EXT Turkey.") && !strings.Contains(e, ".Turkey.") {
			w.lose(e)
		}
	}
}
