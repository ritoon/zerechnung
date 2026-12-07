package isdoc

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/invoice"
)

// SchemaVersion is the version of ISDOC whose schema the package compiles,
// and that Marshal writes.
const SchemaVersion = "6.0.2"

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that ISDOC 6.0.2 cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that ISDOC 6.0.2 cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-29", "BG-20"…,
	// "EXT <Field>" for the data of the model outside EN 16931 and
	// "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "isdoc: ISDOC 6.0.2 cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// The digest methods of the attachments (Supplement/DigestMethod).
const (
	digestSHA1   = "http://www.w3.org/2000/09/xmldsig#sha1"
	digestSHA256 = "http://www.w3.org/2001/04/xmlenc#sha256"
	digestSHA512 = "http://www.w3.org/2001/04/xmlenc#sha512"
)

// Marshal writes inv as an ISDOC 6.0.2 invoice (a file .isdoc;
// MarshalArchive writes a package .isdocx with the attached files).
//
// The elements are written in the order of the schema. The values that EN
// 16931 carries are written where the documentation of the package puts
// them, the other data of ISDOC from the national blocks (see
// invoice.Czechia). The values that ISDOC requires and that the blocks leave
// empty are derived from the EN 16931 fields: the type of document from the
// type code (BT-3), the UUID from the seller, the number and the issue
// date, the amounts with VAT from the amounts without VAT and the rates,
// the amounts in the local currency of an invoice in a foreign currency
// from the exchange rate (the national block, CurrencyExchange, or the VAT
// totals BT-111 and BT-110), the differences after the deposits. Amounts,
// quantities and rates are written as the invoice gives them. A required
// element whose value is missing is written empty when its type admits it.
//
// The data that ISDOC 6.0.2 cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the document level
// allowances and charges (BG-20, BG-21) and those of the lines (BG-27,
// BG-28), the electronic addresses (BT-34, BT-49), the buyer reference
// (BT-10), the project (BT-11), the invoicing period (BG-14) and that of
// the lines (BG-26), the delivery date (BT-72), the payee (BG-10), the
// seller tax representative (BG-11), the notes after the first one (BG-1),
// the payment terms (BT-20), the VAT categories that ISDOC does not
// distinguish (K, G, Z, L, M, B: written at their rate, they read back as E
// or S), the exemption reason codes (BT-121), the descriptions and the
// locations of the supporting documents (BT-123, BT-124), the attached
// files themselves (BT-125, which only MarshalArchive writes), the data of
// the EXTENDED profile, the national blocks of other countries, and every
// extension, whatever the syntax it was read from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	return marshal(inv, opts, false)
}

func marshal(inv *invoice.Invoice, opts *MarshalOptions, archive bool) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("isdoc: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	w := writer{indent: o.Indent, inv: inv, cz: inv.Czechia, archive: archive}
	if w.cz == nil {
		w.cz = &invoice.Czechia{}
	}
	w.b = make([]byte, 0, 8000+2500*len(inv.Lines))
	w.b = append(w.b, xmlDeclaration...)
	w.rates()
	w.start("Invoice", "xmlns", Namespace, "version", SchemaVersion)
	w.header()
	w.parties()
	w.references()
	if !inv.ShipTo.IsZero() {
		w.start("Delivery")
		w.party(inv.ShipTo, roleDelivery, "ShipTo")
		w.end("Delivery")
	}
	w.lines()
	w.deposits()
	w.taxes()
	w.totals()
	w.payments()
	w.supplements()
	w.end("Invoice")
	if o.Indent {
		w.b = append(w.b, '\n')
	}
	w.unwritten()
	if o.Strict && len(w.losses) > 0 {
		return nil, &LossError{Terms: w.losses}
	}
	return w.b, nil
}

// writer appends XML to a byte slice.
type writer struct {
	b       []byte
	depth   int
	indent  bool
	open    int  // length of b after the last start tag
	archive bool // the attached files go to a package .isdocx

	inv  *invoice.Invoice
	cz   *invoice.Czechia // national block of the invoice, never nil
	conv rates

	orderID    string          // identifier of the first order, which the lines without one reference
	noContract map[string]bool // the identifiers (RefID) of the contracts not written
	reasons    map[int]bool    // the VAT breakdowns whose exemption reason a line carries
	written    map[string]bool // the entries of Invoice.Unmodeled written back
	dueDone    bool            // BT-9 is written
	remitted   bool            // BT-83 is written
	losses     []string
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

// start writes the start tag of an aggregate with the attributes given as
// name and value pairs; an attribute whose value is empty is not written.
func (w *writer) start(name string, attrs ...string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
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

// leafReq writes a leaf element, even when value is empty.
func (w *writer) leafReq(name, value string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
	w.b = xmlenc.AppendEscaped(w.b, value, false)
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// leaf writes a leaf element when value is not empty.
func (w *writer) leaf(name, value string) {
	if value != "" {
		w.leafReq(name, value)
	}
}

// leafAttr writes a leaf element with an attribute, when value is not
// empty.
func (w *writer) leafAttr(name, value, attr, attrValue string) {
	if value == "" {
		return
	}
	w.start(name, attr, attrValue)
	w.b = xmlenc.AppendEscaped(w.b, value, false)
	w.depth--
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// num returns d as written, "" when it is not set.
func num(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.String()
}

// date returns d as an xs:date, "" when it is not set.
func date(d invoice.Date) string {
	if d.IsZero() {
		return ""
	}
	return d.String()
}

// amount writes the required amount name: 0 when it is not set.
func (w *writer) amount(name string, d invoice.Decimal) {
	w.leafReq(name, zero(d).String())
}

// local returns the amount in the local currency of an invoice in a foreign
// currency: local when the national block gives it, amount converted at the
// exchange rate otherwise.
func (w *writer) local(local, amount invoice.Decimal) invoice.Decimal {
	if local.IsSet() {
		return local
	}
	return w.conv.local(amount)
}

// pair writes the required amount name in the currency of the invoice and,
// for an invoice in a foreign currency, in the local currency: name+Curr
// with amount and name with local, the element in the foreign currency
// first when currFirst is set, as the schema orders them; name alone with
// amount otherwise.
func (w *writer) pair(name string, amount, local invoice.Decimal, currFirst bool) {
	if !w.conv.foreign {
		w.amount(name, amount)
		return
	}
	if currFirst {
		w.amount(name+"Curr", amount)
		w.amount(name, local)
		return
	}
	w.amount(name, local)
	w.amount(name+"Curr", amount)
}

// lose records a business term that ISDOC cannot carry.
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

// rates sets the currencies and the exchange rate of the invoice: an
// invoice whose VAT accounting currency (BT-6) differs from its currency
// (BT-5) is in a foreign currency, BT-6 being the local one.
func (w *writer) rates() {
	inv, cz := w.inv, w.cz
	w.conv = rates{curr: one, ref: one}
	w.conv.foreign = inv.TaxCurrency != "" && inv.TaxCurrency != inv.Currency
	w.loseIf(inv.TaxCurrency != "" && !w.conv.foreign, "BT-6")
	ce := inv.CurrencyExchange
	switch {
	case cz.CurrRate.IsSet() && !cz.CurrRate.IsZero():
		w.conv.curr = cz.CurrRate
		if cz.RefCurrRate.IsSet() && !cz.RefCurrRate.IsZero() {
			w.conv.ref = cz.RefCurrRate
		}
	case w.conv.foreign && ce != nil && ce.Rate.IsSet() && !ce.Rate.IsZero():
		w.conv.curr = ce.Rate
	case w.conv.foreign && !inv.Totals.TaxTotal.IsZero() && inv.Totals.TaxTotalInTaxCurrency.IsSet():
		w.conv.curr = trim(inv.Totals.TaxTotalInTaxCurrency.Div(inv.Totals.TaxTotal, 6))
	}
	if ce != nil {
		rate := w.conv.curr
		if !w.conv.ref.Equal(one) {
			rate = trim(w.conv.curr.Div(w.conv.ref, 10))
		}
		w.loseIf(!w.conv.foreign || ce.SourceCurrency != "" && ce.SourceCurrency != inv.Currency ||
			ce.TargetCurrency != "" && ce.TargetCurrency != inv.TaxCurrency ||
			!ce.Rate.Equal(rate) || !ce.Date.IsZero(), "EXT CurrencyExchange")
	}
}

// header writes the data of the invoice before the parties.
func (w *writer) header() {
	inv, cz := w.inv, w.cz
	dt := cz.DocumentType
	if dt == "" {
		dt = documentType(inv.TypeCode)
		w.loseIf(inv.TypeCode != "" && documentTypeCodes[dt] != inv.TypeCode, "BT-3")
	} else {
		w.loseIf(inv.TypeCode != documentTypeCodes[dt], "BT-3")
	}
	w.leafReq("DocumentType", dt)
	if cz.SubDocumentType != "" || cz.SubDocumentTypeOrigin != "" {
		w.leafReq("SubDocumentType", cz.SubDocumentType)
		w.leafReq("SubDocumentTypeOrigin", cz.SubDocumentTypeOrigin)
	}
	w.leaf("TargetConsolidator", cz.TargetConsolidator)
	w.leaf("ClientOnTargetConsolidator", cz.ClientOnTargetConsolidator)
	w.leaf("ClientBankAccount", cz.ClientBankAccount)
	w.leafReq("ID", inv.Number)
	w.leafReq("UUID", or(cz.UUID, uuidOf(inv)))
	if cz.EgovFlag {
		w.leafReq("EgovFlag", "true")
	}
	w.leaf("ISDS_ID", cz.ISDSID)
	w.leaf("FileReference", cz.FileReference)
	w.leaf("ReferenceNumber", cz.ReferenceNumber)
	if len(cz.EgovClassifiers) > 0 {
		w.start("EgovClassifiers")
		for _, c := range cz.EgovClassifiers {
			w.leafReq("EgovClassifier", c)
		}
		w.end("EgovClassifiers")
	}
	w.leaf("IssuingSystem", cz.IssuingSystem)
	w.leafReq("IssueDate", date(inv.IssueDate))
	w.leaf("TaxPointDate", date(inv.TaxPointDate))
	w.leafReq("VATApplicable", strconv.FormatBool(w.applicable()))
	w.leafReq("ElectronicPossibilityAgreementReference", cz.AgreementReference)
	for i, n := range inv.Notes {
		if i == 0 {
			w.leaf("Note", n.Content)
		} else {
			w.lose("BG-1")
		}
		w.loseIf(n.SubjectCode != "", "BT-21")
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	if w.conv.foreign {
		w.leafReq("LocalCurrencyCode", inv.TaxCurrency)
		w.leafReq("ForeignCurrencyCode", inv.Currency)
	} else {
		w.leafReq("LocalCurrencyCode", inv.Currency)
	}
	w.leafReq("CurrRate", w.conv.curr.String())
	w.leafReq("RefCurrRate", w.conv.ref.String())
	w.userExtensions(inv.Extensions, "")
}

// userExtensions writes back the extensions of the user (the element
// Extensions) that Parse kept in exts, the extensions of the invoice or of
// the line whose entries in Invoice.Unmodeled start with prefix.
func (w *writer) userExtensions(exts []invoice.Extension, prefix string) {
	for _, e := range exts {
		if e.Path == "" && (strings.HasPrefix(e.XML, "<Extensions>") || strings.HasPrefix(e.XML, "<Extensions ")) {
			w.newline()
			w.b = append(w.b, e.XML...)
			if w.written == nil {
				w.written = map[string]bool{}
			}
			w.written[prefix+e.String()] = true
		}
	}
}

// applicable reports whether the invoice is subject to VAT: whether it has
// a VAT breakdown or a line whose category is not O, or none at all.
func (w *writer) applicable() bool {
	inv := w.inv
	seen := false
	for i := range inv.VATBreakdown {
		seen = true
		if inv.VATBreakdown[i].CategoryCode != "O" {
			return true
		}
	}
	for i := range inv.Lines {
		if c := inv.Lines[i].VATCategoryCode; c != "" {
			seen = true
			if c != "O" {
				return true
			}
		}
	}
	return !seen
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

// orDec returns d when it is set, e otherwise.
func orDec(d, e invoice.Decimal) invoice.Decimal {
	if d.IsSet() {
		return d
	}
	return e
}

// uuidNamespace is the namespace of the name-based UUIDs that Marshal
// derives (the URL namespace of RFC 9562).
var uuidNamespace = [16]byte{0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}

// uuidOf returns the UUID that Marshal derives for an invoice without one: a
// name-based UUID (version 5) of the VAT identifier of the seller (BT-31),
// or its legal registration identifier (BT-30), the number (BT-1) and the
// issue date (BT-2) of the invoice.
func uuidOf(inv *invoice.Invoice) string {
	h := sha1.New()
	h.Write(uuidNamespace[:])
	h.Write([]byte("urn:zerechnung:isdoc:" + or(inv.Seller.VATID, inv.Seller.LegalRegistration.ID) + ":" + inv.Number + ":" + inv.IssueDate.String()))
	s := h.Sum(nil)[:16]
	s[6] = s[6]&0x0f | 0x50
	s[8] = s[8]&0x3f | 0x80
	x := strings.ToUpper(hex.EncodeToString(s))
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}

// parties writes the seller, the buyer and the other parties of ISDOC.
func (w *writer) parties() {
	inv, cz := w.inv, w.cz
	w.start("AccountingSupplierParty")
	w.party(&inv.Seller, roleSeller, "Seller")
	w.end("AccountingSupplierParty")
	if p := cz.SellerSupplier; p != nil {
		w.start("SellerSupplierParty")
		w.party(p, roleOther, "Czechia.SellerSupplier")
		w.end("SellerSupplierParty")
	}
	if a := cz.AnonymousCustomer; a != nil {
		w.start("AnonymousCustomerParty")
		w.leafReq("ID", a.ID)
		w.leafReq("IDScheme", a.IDScheme)
		w.end("AnonymousCustomerParty")
	}
	if cz.AnonymousCustomer == nil || !inv.Buyer.IsZero() {
		w.start("AccountingCustomerParty")
		w.party(&inv.Buyer, roleBuyer, "Buyer")
		w.end("AccountingCustomerParty")
	}
	if p := cz.BuyerCustomer; p != nil {
		w.start("BuyerCustomerParty")
		w.party(p, roleOther, "Czechia.BuyerCustomer")
		w.end("BuyerCustomerParty")
	}
}

// The business terms of the data of the parties that ISDOC does not carry,
// by role: the identifiers (or those after the first one for the place of
// delivery), the scheme of the legal registration identifier, the trading
// name, the electronic address, the second and third address lines, the
// country subdivision, the department of the contact.
var partyTerms = map[int][8]string{
	roleSeller:   {"BT-29", "BT-30-1", "BT-28", "BT-34", "BT-36", "BT-162", "BT-39", "BT-41"},
	roleBuyer:    {"BT-46", "BT-47-1", "BT-45", "BT-49", "BT-51", "BT-163", "BT-54", "BT-56"},
	roleDelivery: {"BT-71", "", "", "", "BT-76", "BT-165", "BT-79", ""},
}

// party writes the element Party of p, whose role gives the fields its data
// comes from; field is the name of p in the invoice, for the losses.
func (w *writer) party(p *invoice.Party, role int, field string) {
	c := p.Czechia
	if c == nil {
		c = &invoice.CzechiaParty{}
	}
	terms, ok := partyTerms[role]
	term := func(k int, name string) string {
		if ok && terms[k] != "" {
			return terms[k]
		}
		return "EXT " + field + "." + name
	}
	w.start("Party")
	w.start("PartyIdentification")
	w.leaf("UserID", c.UserID)
	w.leaf("CatalogFirmIdentification", c.CatalogFirmID)
	id := p.LegalRegistration.ID
	if role == roleDelivery {
		id = ""
		if len(p.IDs) > 0 {
			id = p.IDs[0].ID
			w.loseIf(p.IDs[0].Scheme != "", "BT-71-1")
			w.loseIf(len(p.IDs) > 1, term(0, "IDs"))
		}
		w.loseIf(!p.LegalRegistration.IsZero(), "EXT "+field+".LegalRegistration")
	} else {
		w.loseIf(len(p.IDs) > 0, term(0, "IDs"))
		w.loseIf(p.LegalRegistration.Scheme != "", term(1, "LegalRegistration.Scheme"))
	}
	w.leafReq("ID", id)
	w.end("PartyIdentification")
	w.start("PartyName")
	w.leafReq("Name", p.Name)
	w.end("PartyName")
	w.loseIf(p.TradingName != "", term(2, "TradingName"))
	w.loseIf(!p.ElectronicAddress.IsZero(), term(3, "ElectronicAddress"))
	w.loseIf(p.Description != "" && role != roleSeller, "EXT "+field+".Description")

	a := &p.Address
	street, number := a.Line1, c.BuildingNumber
	if number != "" {
		if s, ok := strings.CutSuffix(street, " "+number); ok {
			street = s
		} else if street == number {
			street = ""
		}
	}
	w.start("PostalAddress")
	w.leafReq("StreetName", street)
	w.leafReq("BuildingNumber", number)
	w.leafReq("CityName", a.City)
	w.leafReq("PostalZone", a.PostCode)
	w.start("Country")
	w.leafReq("IdentificationCode", a.CountryCode)
	w.leafReq("Name", c.CountryName)
	w.end("Country")
	w.end("PostalAddress")
	w.loseIf(a.Line2 != "", term(4, "Address.Line2"))
	w.loseIf(a.Line3 != "", term(5, "Address.Line3"))
	w.loseIf(a.CountrySubdivision != "", term(6, "Address.CountrySubdivision"))

	if role == roleDelivery {
		w.loseIf(p.VATID != "", "EXT "+field+".VATID")
		w.loseIf(p.TaxRegistrationID != "", "EXT "+field+".TaxRegistrationID")
	}
	if p.VATID != "" && role != roleDelivery {
		w.taxScheme(p.VATID, "VAT")
	}
	if p.TaxRegistrationID != "" {
		if role == roleSeller {
			w.taxScheme(p.TaxRegistrationID, "TIN")
		} else if role != roleDelivery {
			w.lose("EXT " + field + ".TaxRegistrationID")
		}
	}
	for _, t := range c.TaxSchemes {
		w.taxScheme(t.CompanyID, t.TaxScheme)
	}

	pre := ""
	if c.Register != nil {
		pre = c.Register.Preformatted
	}
	if role == roleSeller {
		w.loseIf(pre != "", "EXT Seller.Czechia.Register.Preformatted")
		pre = p.Description
	}
	// The entry in the register is written either preformatted or in its
	// parts, the date among them required.
	rg := c.Register
	if rg != nil && rg.Date.IsZero() && (rg.KeptAt != "" || rg.FileRef != "") {
		w.lose("EXT " + field + ".Czechia.Register")
		rg = nil
	}
	if rg != nil && !rg.Date.IsZero() {
		w.start("RegisterIdentification")
		w.leafReq("RegisterKeptAt", rg.KeptAt)
		w.leafReq("RegisterFileRef", rg.FileRef)
		w.leafReq("RegisterDate", date(rg.Date))
		w.end("RegisterIdentification")
		if pre != "" {
			w.lose(map[bool]string{true: "BT-33", false: "EXT " + field + ".Czechia.Register.Preformatted"}[role == roleSeller])
		}
	} else if pre != "" {
		w.start("RegisterIdentification")
		w.leafReq("Preformatted", pre)
		w.end("RegisterIdentification")
	}

	if ct := p.Contact; ct != nil && *ct != (invoice.Contact{}) {
		w.start("Contact")
		w.leaf("Name", or(ct.PersonName, ct.DepartmentName))
		w.leaf("Telephone", ct.Phone)
		w.leaf("ElectronicMail", ct.Email)
		w.end("Contact")
		w.loseIf(ct.PersonName != "" && ct.DepartmentName != "" || ct.PersonName == "" && ct.DepartmentName != "", term(7, "Contact.DepartmentName"))
	}
	w.end("Party")
}

// taxScheme writes a tax identifier of a party (PartyTaxScheme).
func (w *writer) taxScheme(id, scheme string) {
	w.start("PartyTaxScheme")
	w.leafReq("CompanyID", id)
	w.leafReq("TaxScheme", scheme)
	w.end("PartyTaxScheme")
}

// references writes the orders, the delivery notes, the corrected documents
// and the contracts of the invoice.
func (w *writer) references() {
	inv, cz := w.inv, w.cz
	n := len(cz.Orders)
	if n == 0 && (inv.SalesOrderReference != "" || inv.PurchaseOrderReference != "") {
		n = 1
	}
	if n > 0 {
		w.orderID = w.firstOrderID()
		w.start("OrderReferences")
		for i := range n {
			var o invoice.CzechiaOrder
			if i < len(cz.Orders) {
				o = cz.Orders[i]
			}
			if i == 0 {
				w.loseIf(o.SalesOrderID != "" && o.SalesOrderID != inv.SalesOrderReference, "EXT Czechia.Orders.SalesOrderID")
				w.loseIf(o.ExternalOrderID != "" && o.ExternalOrderID != inv.PurchaseOrderReference, "EXT Czechia.Orders.ExternalOrderID")
				o.SalesOrderID, o.ExternalOrderID = inv.SalesOrderReference, inv.PurchaseOrderReference
				o.RefID = or(o.RefID, w.orderID)
			}
			w.start("OrderReference", "id", o.RefID)
			w.leafReq("SalesOrderID", o.SalesOrderID)
			w.leaf("ExternalOrderID", o.ExternalOrderID)
			w.leaf("IssueDate", date(o.IssueDate))
			w.leaf("ExternalOrderIssueDate", date(o.ExternalOrderIssueDate))
			w.leaf("UUID", o.UUID)
			w.leaf("ISDS_ID", o.ISDSID)
			w.leaf("FileReference", o.FileReference)
			w.leaf("ReferenceNumber", o.ReferenceNumber)
			w.end("OrderReference")
		}
		w.end("OrderReferences")
	}

	n = len(cz.DeliveryNotes)
	if n == 0 && inv.DespatchAdviceReference != "" {
		n = 1
	}
	if n > 0 {
		w.start("DeliveryNoteReferences")
		for i := range n {
			var d invoice.CzechiaDocument
			if i < len(cz.DeliveryNotes) {
				d = cz.DeliveryNotes[i]
			}
			if i == 0 {
				w.loseIf(d.ID != "" && d.ID != inv.DespatchAdviceReference, "EXT Czechia.DeliveryNotes.ID")
				d.ID = inv.DespatchAdviceReference
			}
			w.document("DeliveryNoteReference", d)
		}
		w.end("DeliveryNoteReferences")
	}

	n = max(len(inv.PrecedingInvoices), len(cz.OriginalDocuments))
	if n > 0 {
		w.start("OriginalDocumentReferences")
		for i := range n {
			var d invoice.CzechiaDocument
			if i < len(cz.OriginalDocuments) {
				d = cz.OriginalDocuments[i]
			}
			if i < len(inv.PrecedingInvoices) {
				pi := &inv.PrecedingInvoices[i]
				w.loseIf(d.ID != "" && d.ID != pi.ID || !d.IssueDate.IsZero() && d.IssueDate != pi.IssueDate, "EXT Czechia.OriginalDocuments")
				d.ID, d.IssueDate = pi.ID, pi.IssueDate
				w.loseIf(pi.TypeCode != "" || pi.LineID != "", "EXT PrecedingInvoices")
				w.loseIf(len(pi.Extensions) > 0 || pi.Croatia != nil || pi.Austria != nil || pi.Poland != nil, "EXT PrecedingInvoices")
			}
			w.document("OriginalDocumentReference", d)
		}
		w.end("OriginalDocumentReferences")
	}

	// A contract without its date, which ISDOC requires, is not written.
	n = len(cz.Contracts)
	if n == 0 && inv.ContractReference != "" {
		n = 1
	}
	contracts := make([]invoice.CzechiaContract, 0, n)
	for i := range n {
		var c invoice.CzechiaContract
		if i < len(cz.Contracts) {
			c = cz.Contracts[i]
		}
		if i == 0 {
			w.loseIf(c.ID != "" && c.ID != inv.ContractReference, "EXT Czechia.Contracts.ID")
			c.ID = inv.ContractReference
		}
		if c.IssueDate.IsZero() {
			if i == 0 {
				w.loseIf(c.ID != "", "BT-12")
				w.loseIf(i < len(cz.Contracts), "EXT Czechia.Contracts")
			} else {
				w.lose("EXT Czechia.Contracts")
			}
			if c.RefID != "" {
				if w.noContract == nil {
					w.noContract = map[string]bool{}
				}
				w.noContract[c.RefID] = true
			}
			continue
		}
		contracts = append(contracts, c)
	}
	if len(contracts) > 0 {
		w.start("ContractReferences")
		for _, c := range contracts {
			w.start("ContractReference", "id", c.RefID)
			w.leafReq("ID", c.ID)
			w.leaf("UUID", c.UUID)
			w.leafReq("IssueDate", date(c.IssueDate))
			switch {
			case !c.LastValidDate.IsZero():
				w.leafReq("LastValidDate", date(c.LastValidDate))
				w.loseIf(c.Unbounded, "EXT Czechia.Contracts.Unbounded")
			case c.Unbounded:
				w.leafReq("LastValidDateUnbounded", "")
			}
			w.leaf("ISDS_ID", c.ISDSID)
			w.leaf("FileReference", c.FileReference)
			w.leaf("ReferenceNumber", c.ReferenceNumber)
			w.end("ContractReference")
		}
		w.end("ContractReferences")
	}
}

// firstOrderID returns the identifier of the first order that the lines
// that reference an order line (BT-132) without naming the order use: that
// of the national block, or 1 when a line needs one.
func (w *writer) firstOrderID() string {
	if len(w.cz.Orders) > 0 && w.cz.Orders[0].RefID != "" {
		return w.cz.Orders[0].RefID
	}
	for i := range w.inv.Lines {
		l := &w.inv.Lines[i]
		if l.OrderLineReference != "" && (l.Czechia == nil || l.Czechia.OrderRef == "") {
			return "1"
		}
	}
	return ""
}

// document writes a reference to a document (DeliveryNoteReference,
// OriginalDocumentReference).
func (w *writer) document(name string, d invoice.CzechiaDocument) {
	w.start(name, "id", d.RefID)
	w.leafReq("ID", d.ID)
	w.leaf("IssueDate", date(d.IssueDate))
	w.leaf("UUID", d.UUID)
	w.end(name)
}

// lines writes the invoice lines.
func (w *writer) lines() {
	w.reasons = map[int]bool{}
	w.start("InvoiceLines")
	for i := range w.inv.Lines {
		w.line(i, &w.inv.Lines[i])
	}
	w.end("InvoiceLines")
}

// line writes the invoice line l, the i-th.
func (w *writer) line(i int, l *invoice.Line) {
	c := l.Czechia
	if c == nil {
		c = &invoice.CzechiaLine{}
	}
	pfx := "Lines[" + strconv.Itoa(i) + "]."
	w.start("InvoiceLine")
	w.leafReq("ID", l.ID)
	if ref := or(c.OrderRef, w.orderID); l.OrderLineReference != "" || c.OrderRef != "" {
		if ref == "" {
			w.lose("BT-132")
		} else {
			w.start("OrderReference", "ref", ref)
			w.leaf("LineID", l.OrderLineReference)
			w.end("OrderReference")
		}
	}
	w.lineReference("DeliveryNoteReference", "LineID", c.DeliveryNote)
	w.lineReference("OriginalDocumentReference", "LineID", c.OriginalDocument)
	if c.Contract != nil && w.noContract[c.Contract.Ref] {
		w.lose("EXT Lines[" + strconv.Itoa(i) + "].Czechia.Contract")
	} else {
		w.lineReference("ContractReference", "ParagraphID", c.Contract)
	}
	w.leaf("EgovClassifier", c.EgovClassifier)
	if l.Quantity.IsSet() {
		w.leafAttr("InvoicedQuantity", l.Quantity.String(), "unitCode", l.UnitCode)
	} else {
		w.loseIf(l.UnitCode != "", "BT-130")
	}

	rate := l.VATRate
	if l.VATCategoryCode == "O" {
		rate = invoice.Decimal{}
	}
	net := l.NetAmount
	localNet := net
	if w.conv.foreign {
		localNet = w.local(c.LocalNetAmount, net)
		w.amount("LineExtensionAmountCurr", net)
	}
	w.amount("LineExtensionAmount", localNet)
	w.leaf("LineExtensionAmountBeforeDiscount", num(c.AmountBeforeDiscount))
	incl := orDec(c.TaxInclusiveAmount, withVAT(net, rate))
	localIncl := incl
	if w.conv.foreign {
		localIncl = w.local(c.LocalTaxInclusiveAmount, incl)
		w.amount("LineExtensionAmountTaxInclusiveCurr", incl)
	}
	w.amount("LineExtensionAmountTaxInclusive", localIncl)
	w.leaf("LineExtensionAmountTaxInclusiveBeforeDiscount", num(c.TaxInclusiveAmountBeforeDiscount))
	w.amount("LineExtensionTaxAmount", orDec(c.TaxAmount, sub(localIncl, localNet)))
	price := l.NetPrice
	if w.conv.foreign {
		w.loseIf(!l.NetPrice.Equal(unitPrice(net, l.Quantity)) || l.NetPrice.IsSet() != net.IsSet(), "BT-146")
		price = orDec(c.LocalUnitPrice, w.conv.localPrice(l.NetPrice))
	}
	w.amount("UnitPrice", price)
	w.amount("UnitPriceTaxInclusive", orDec(c.UnitPriceTaxInclusive, priceWithVAT(price, rate)))

	w.start("ClassifiedTaxCategory")
	w.amount("Percent", rate)
	w.leafReq("VATCalculationMethod", or(c.CalculationMethod, "0"))
	if l.VATCategoryCode == "O" {
		w.leafReq("VATApplicable", "false")
	}
	w.reverseCharge(c.ReverseCharge)
	w.end("ClassifiedTaxCategory")
	if l.VATCategoryCode != "" {
		w.loseIf(category(l.VATCategoryCode != "O", c.ReverseCharge != nil, rate) != l.VATCategoryCode, "BT-151")
	}

	w.leaf("Note", l.Note)
	note := c.VATNote
	if l.VATCategoryCode != "S" {
		if k := w.breakdownIndex(l); k >= 0 {
			if reason := w.inv.VATBreakdown[k].ExemptionReason; reason != "" {
				if note == "" {
					note = reason
				}
				w.reasons[k] = w.reasons[k] || note == reason
			}
		}
	}
	w.leaf("VATNote", note)

	it := &l.Item
	if it.Name != "" || it.GlobalID.ID != "" || it.SellerID != "" || it.BuyerID != "" ||
		c.SecondarySellerID != "" || c.TertiarySellerID != "" || len(c.StoreBatches) > 0 {
		w.start("Item")
		w.leaf("Description", it.Name)
		if it.GlobalID.ID != "" {
			w.start("CatalogueItemIdentification")
			w.leafReq("ID", it.GlobalID.ID)
			w.end("CatalogueItemIdentification")
			w.loseIf(it.GlobalID.Scheme != "0160", "BT-157-1")
		}
		w.itemID("SellersItemIdentification", it.SellerID)
		w.itemID("SecondarySellersItemIdentification", c.SecondarySellerID)
		w.itemID("TertiarySellersItemIdentification", c.TertiarySellerID)
		w.itemID("BuyersItemIdentification", it.BuyerID)
		if len(c.StoreBatches) > 0 {
			w.start("StoreBatches")
			for _, b := range c.StoreBatches {
				w.start("StoreBatch")
				w.leafReq("Name", b.Name)
				w.leaf("Note", b.Note)
				w.leaf("ExpirationDate", date(b.ExpirationDate))
				w.leaf("Specification", b.Specification)
				w.start("Quantity", "unitCode", b.UnitCode)
				w.b = append(w.b, zero(b.Quantity).String()...)
				w.depth--
				w.b = append(w.b, "</Quantity>"...)
				w.leafReq("BatchOrSerialNumber", b.BatchOrSerialNumber)
				w.leaf("SealSeriesID", b.SealSeriesID)
				w.end("StoreBatch")
			}
			w.end("StoreBatches")
		}
		w.end("Item")
	}
	w.userExtensions(l.Extensions, pfx[:len(pfx)-1]+": ")
	w.end("InvoiceLine")

	w.loseIf(it.Description != "", "BT-154")
	w.loseIf(len(it.Attributes) > 0, "BG-32")
	w.loseIf(len(it.Classifications) > 0, "BT-158")
	w.loseIf(it.OriginCountry != "", "BT-159")
	w.loseIf(len(it.ReferencedProducts) > 0, "EXT "+pfx+"Item.ReferencedProducts")
	w.loseIf(l.GrossPrice.IsSet(), "BT-148")
	w.loseIf(l.PriceDiscount.IsSet(), "BT-147")
	w.loseIf(l.PriceBaseQuantity.IsSet(), "BT-149")
	w.loseIf(l.PriceBaseQuantityUnit != "", "BT-150")
	w.loseIf(len(l.PriceAllowancesCharges) > 0, "EXT "+pfx+"PriceAllowancesCharges")
	for _, ac := range l.AllowancesCharges {
		w.lose(map[bool]string{true: "BG-28", false: "BG-27"}[ac.Charge])
	}
	w.loseIf(!l.Period.IsZero(), "BG-26")
	w.loseIf(!l.ObjectIdentifier.IsZero(), "BT-128")
	w.loseIf(l.AccountingReference != "", "BT-133")
	w.loseIf(l.ParentID != "", "EXT "+pfx+"ParentID")
	w.loseIf(l.StatusCode != "" || l.StatusReasonCode != "", "EXT "+pfx+"StatusCode")
	w.loseIf(l.DeliveryTerms != nil, "EXT "+pfx+"DeliveryTerms")
	w.loseIf(l.OrderReference != "", "EXT "+pfx+"OrderReference")
	w.loseIf(len(l.UltimateCustomerOrders) > 0, "EXT "+pfx+"UltimateCustomerOrders")
	w.loseIf(!l.ShipTo.IsZero(), "EXT "+pfx+"ShipTo")
	w.loseIf(!l.UltimateShipTo.IsZero(), "EXT "+pfx+"UltimateShipTo")
	w.loseIf(!l.DeliveryDate.IsZero(), "EXT "+pfx+"DeliveryDate")
	w.loseIf(l.DeliveryNote != nil, "EXT "+pfx+"DeliveryNote")
	w.loseIf(l.InvoiceReference != nil, "EXT "+pfx+"InvoiceReference")
}

// breakdownIndex returns the index of the VAT breakdown of the category and
// the rate of the line l, or -1.
func (w *writer) breakdownIndex(l *invoice.Line) int {
	for k := range w.inv.VATBreakdown {
		b := &w.inv.VATBreakdown[k]
		if b.CategoryCode == l.VATCategoryCode && b.Rate.Equal(l.VATRate) && b.Rate.IsSet() == l.VATRate.IsSet() {
			return k
		}
	}
	return -1
}

// lineReference writes the reference of a line to a document of the
// invoice.
func (w *writer) lineReference(name, line string, ref *invoice.CzechiaLineReference) {
	if ref == nil {
		return
	}
	w.start(name, "ref", ref.Ref)
	w.leaf(line, ref.LineID)
	w.end(name)
}

// itemID writes an identifier of the item.
func (w *writer) itemID(name, id string) {
	if id != "" {
		w.start(name)
		w.leafReq("ID", id)
		w.end(name)
	}
}

// reverseCharge writes the domestic reverse charge of an amount.
func (w *writer) reverseCharge(rc *invoice.CzechiaReverseCharge) {
	if rc == nil {
		return
	}
	w.start("LocalReverseCharge")
	w.leafReq("LocalReverseChargeCode", rc.Code)
	if rc.Quantity.IsSet() {
		w.leafAttr("LocalReverseChargeQuantity", rc.Quantity.String(), "unitCode", rc.UnitCode)
	}
	w.end("LocalReverseCharge")
}

// deposits writes the advances that the invoice deducts.
func (w *writer) deposits() {
	cz := w.cz
	if len(cz.NonTaxedDeposits) > 0 {
		w.start("NonTaxedDeposits")
		for _, d := range cz.NonTaxedDeposits {
			w.start("NonTaxedDeposit")
			w.leafReq("ID", d.ID)
			w.leafReq("VariableSymbol", d.VariableSymbol)
			w.pair("DepositAmount", d.Amount, w.local(d.LocalAmount, d.Amount), true)
			w.end("NonTaxedDeposit")
		}
		w.end("NonTaxedDeposits")
	}
	if len(cz.TaxedDeposits) > 0 {
		w.start("TaxedDeposits")
		for _, d := range cz.TaxedDeposits {
			w.start("TaxedDeposit")
			w.leafReq("ID", d.ID)
			w.leafReq("VariableSymbol", d.VariableSymbol)
			w.pair("TaxableDepositAmount", d.TaxableAmount, w.local(d.LocalTaxableAmount, d.TaxableAmount), true)
			w.pair("TaxInclusiveDepositAmount", d.TaxInclusiveAmount, w.local(d.LocalTaxInclusiveAmount, d.TaxInclusiveAmount), true)
			tc := &d.Category
			w.start("ClassifiedTaxCategory")
			w.amount("Percent", tc.Rate)
			w.leafReq("VATCalculationMethod", or(tc.CalculationMethod, "0"))
			if tc.NotApplicable {
				w.leafReq("VATApplicable", "false")
			}
			w.reverseCharge(tc.ReverseCharge)
			w.end("ClassifiedTaxCategory")
			w.end("TaxedDeposit")
		}
		w.end("TaxedDeposits")
	}
}

// taxes writes the VAT breakdown (TaxTotal).
func (w *writer) taxes() {
	inv := w.inv
	var total, totalLocal, due, dueLocal invoice.Decimal
	w.start("TaxTotal")
	for k := range inv.VATBreakdown {
		b := &inv.VATBreakdown[k]
		c := b.Czechia
		if c == nil {
			c = &invoice.CzechiaVAT{}
		}
		taxable, tax := b.TaxableAmount, b.TaxAmount
		incl := orDec(c.TaxInclusiveAmount, sum(zero(taxable), zero(tax)))
		claimed := [3]invoice.Decimal{zero(c.AlreadyClaimedTaxableAmount), zero(c.AlreadyClaimedTaxAmount), zero(c.AlreadyClaimedTaxInclusiveAmount)}
		lTaxable, lTax, lIncl := taxable, tax, incl
		lClaimed := claimed
		if w.conv.foreign {
			lTaxable = w.local(c.LocalTaxableAmount, taxable)
			lTax = w.local(c.LocalTaxAmount, tax)
			lIncl = w.local(c.LocalTaxInclusiveAmount, incl)
			lClaimed = [3]invoice.Decimal{
				w.local(c.LocalAlreadyClaimedTaxableAmount, claimed[0]),
				w.local(c.LocalAlreadyClaimedTaxAmount, claimed[1]),
				w.local(c.LocalAlreadyClaimedTaxInclusiveAmount, claimed[2]),
			}
		}
		w.start("TaxSubTotal")
		w.pair("TaxableAmount", taxable, lTaxable, true)
		w.pair("TaxAmount", tax, lTax, true)
		w.pair("TaxInclusiveAmount", incl, lIncl, true)
		w.pair("AlreadyClaimedTaxableAmount", claimed[0], lClaimed[0], true)
		w.pair("AlreadyClaimedTaxAmount", claimed[1], lClaimed[1], true)
		w.pair("AlreadyClaimedTaxInclusiveAmount", claimed[2], lClaimed[2], true)
		w.pair("DifferenceTaxableAmount", sub(zero(taxable), claimed[0]), sub(zero(lTaxable), lClaimed[0]), true)
		w.pair("DifferenceTaxAmount", sub(zero(tax), claimed[1]), sub(zero(lTax), lClaimed[1]), true)
		w.pair("DifferenceTaxInclusiveAmount", sub(incl, claimed[2]), sub(zero(lIncl), lClaimed[2]), true)
		rate := b.Rate
		if b.CategoryCode == "O" {
			rate = invoice.Decimal{}
		}
		w.start("TaxCategory")
		w.amount("Percent", rate)
		w.leaf("TaxScheme", c.TaxScheme)
		if b.CategoryCode == "O" {
			w.leafReq("VATApplicable", "false")
		}
		if b.CategoryCode == "AE" {
			w.leafReq("LocalReverseChargeFlag", "true")
		}
		w.end("TaxCategory")
		w.end("TaxSubTotal")
		w.loseIf(category(b.CategoryCode != "O", b.CategoryCode == "AE", rate) != b.CategoryCode, "BT-118")
		w.loseIf(b.ExemptionReason != "" && !w.reasons[k], "BT-120")
		w.loseIf(b.ExemptionReasonCode != "", "BT-121")
		total = sum(total, tax)
		totalLocal = sum(totalLocal, lTax)
		due = sum(due, sub(zero(tax), claimed[1]))
		dueLocal = sum(dueLocal, sub(zero(lTax), lClaimed[1]))
	}
	if w.conv.foreign {
		w.amount("TaxAmountCurr", due)
	}
	w.amount("TaxAmount", dueLocal)
	w.end("TaxTotal")
	t := &inv.Totals
	w.loseIf(t.TaxTotal.IsSet() && !t.TaxTotal.Equal(total), "BT-110")
	w.loseIf(t.TaxTotalInTaxCurrency.IsSet() && (!w.conv.foreign || !t.TaxTotalInTaxCurrency.Equal(totalLocal)), "BT-111")
}

// totals writes the totals of the invoice (LegalMonetaryTotal).
func (w *writer) totals() {
	inv, cz := w.inv, w.cz
	t := &inv.Totals
	var lines invoice.Decimal
	for i := range inv.Lines {
		lines = sum(lines, inv.Lines[i].NetAmount)
	}
	w.loseIf(t.LineTotal.IsSet() && !t.LineTotal.Equal(lines), "BT-106")
	w.loseIf(t.AllowanceTotal.IsSet() && !t.AllowanceTotal.IsZero(), "BT-107")
	w.loseIf(t.ChargeTotal.IsSet() && !t.ChargeTotal.IsZero(), "BT-108")

	claimedExcl, claimedIncl := zero(cz.AlreadyClaimedTaxExclusiveAmount), zero(cz.AlreadyClaimedTaxInclusiveAmount)
	paid := sub(claimedIncl, t.PaidAmount)
	excl, incl := zero(t.TaxBasisTotal), zero(t.GrandTotal)
	lExcl, lIncl, lClaimedExcl, lClaimedIncl := excl, incl, claimedExcl, claimedIncl
	lRounding, lPaid, lDue := t.RoundingAmount, paid, t.DuePayable
	if w.conv.foreign {
		lExcl = w.local(cz.LocalTaxExclusiveAmount, excl)
		lIncl = w.local(cz.LocalTaxInclusiveAmount, incl)
		lClaimedExcl = w.local(cz.LocalAlreadyClaimedTaxExclusiveAmount, claimedExcl)
		lClaimedIncl = w.local(cz.LocalAlreadyClaimedTaxInclusiveAmount, claimedIncl)
		lRounding = w.local(cz.LocalPayableRoundingAmount, t.RoundingAmount)
		lPaid = w.local(cz.LocalPaidDepositsAmount, paid)
		lDue = w.local(cz.LocalPayableAmount, t.DuePayable)
	}
	w.start("LegalMonetaryTotal")
	w.pair("TaxExclusiveAmount", excl, lExcl, false)
	w.pair("TaxInclusiveAmount", incl, lIncl, false)
	w.pair("AlreadyClaimedTaxExclusiveAmount", claimedExcl, lClaimedExcl, false)
	w.pair("AlreadyClaimedTaxInclusiveAmount", claimedIncl, lClaimedIncl, false)
	w.pair("DifferenceTaxExclusiveAmount", sub(excl, claimedExcl), sub(lExcl, lClaimedExcl), false)
	w.pair("DifferenceTaxInclusiveAmount", sub(incl, claimedIncl), sub(lIncl, lClaimedIncl), false)
	if t.RoundingAmount.IsSet() {
		w.pair("PayableRoundingAmount", t.RoundingAmount, lRounding, false)
	}
	w.pair("PaidDepositsAmount", paid, lPaid, false)
	w.pair("PayableAmount", t.DuePayable, lDue, false)
	w.end("LegalMonetaryTotal")
}

// The payment means codes of ISDOC (PaymentMeansCode, a subset of UNTDID
// 4461), and those that Marshal writes for the other codes of EN 16931.
var (
	paymentCodes = []string{"10", "20", "31", "42", "48", "49", "50", "97"}
	paymentAlias = map[string]string{
		"1": "97", "30": "42", "54": "48", "55": "48", "57": "49", "58": "42", "59": "49",
	}
)

// payments writes the payments of the invoice (PaymentMeans).
func (w *writer) payments() {
	inv, cz := w.inv, w.cz
	if len(inv.PaymentMeans) == 0 && len(cz.AlternateBankAccounts) == 0 {
		w.loseIf(inv.RemittanceInformation != "", "BT-83")
		w.loseIf(len(inv.PaymentTerms) > 0 && !inv.PaymentTerms[0].DueDate.IsZero(), "BT-9")
		w.paymentTermsLosses()
		return
	}
	var due invoice.Date
	if len(inv.PaymentTerms) > 0 {
		due = inv.PaymentTerms[0].DueDate
	}
	dueLocal := inv.Totals.DuePayable
	if w.conv.foreign {
		dueLocal = w.local(cz.LocalPayableAmount, inv.Totals.DuePayable)
	}
	w.start("PaymentMeans")
	if len(inv.PaymentMeans) == 0 {
		// ISDOC requires a payment: the amount due, by transfer to an account.
		w.start("Payment")
		w.amount("PaidAmount", dueLocal)
		w.leafReq("PaymentMeansCode", "42")
		w.end("Payment")
	}
	for i := range inv.PaymentMeans {
		pm := &inv.PaymentMeans[i]
		pfx := "PaymentMeans[" + strconv.Itoa(i) + "]."
		c := pm.Czechia
		if c == nil {
			c = &invoice.CzechiaPayment{}
		}
		amount := c.Amount
		if !amount.IsSet() && len(inv.PaymentMeans) == 1 {
			amount = dueLocal
		}
		code := pm.TypeCode
		if !slices.Contains(paymentCodes, code) {
			code = or(paymentAlias[code], "42")
			w.loseIf(pm.TypeCode != "", "BT-81")
		}
		w.start("Payment", "partialPayment", c.PartialPayment)
		w.amount("PaidAmount", amount)
		w.leafReq("PaymentMeansCode", code)
		bank := pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" || pm.PayeeBIC != "" || c.BankCode != "" ||
			c.BankName != "" || c.VariableSymbol != "" || c.ConstantSymbol != "" || c.SpecificSymbol != "" ||
			!c.DueDate.IsZero() || (code == "42" || code == "31") && (!due.IsZero() || inv.RemittanceInformation != "")
		switch {
		case c.DocumentID != "" || !c.IssueDate.IsZero():
			w.start("Details")
			w.leafReq("DocumentID", c.DocumentID)
			w.leafReq("IssueDate", date(c.IssueDate))
			w.end("Details")
			w.loseIf(bank && (pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" || pm.PayeeBIC != ""), "BT-84")
			w.loseIf(c.BankCode != "" || c.BankName != "" || c.VariableSymbol != "" || c.ConstantSymbol != "" ||
				c.SpecificSymbol != "" || !c.DueDate.IsZero(), "EXT "+pfx+"Czechia")
		case bank && c.DueDate.IsZero() && due.IsZero():
			// The details of an account require the due date.
			w.loseIf(pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "", "BT-84")
			w.loseIf(pm.PayeeBIC != "", "BT-86")
			w.loseIf(c.BankCode != "" || c.BankName != "" || c.VariableSymbol != "" || c.ConstantSymbol != "" ||
				c.SpecificSymbol != "", "EXT "+pfx+"Czechia")
		case bank:
			d := c.DueDate
			if !w.dueDone && !due.IsZero() {
				w.loseIf(!d.IsZero() && d != due, "EXT "+pfx+"Czechia.DueDate")
				d, w.dueDone = due, true
			} else if d.IsZero() {
				d = due
			}
			vs := or(c.VariableSymbol, inv.RemittanceInformation)
			if !w.remitted && inv.RemittanceInformation != "" {
				w.loseIf(c.VariableSymbol != "" && c.VariableSymbol != inv.RemittanceInformation, "EXT "+pfx+"Czechia.VariableSymbol")
				vs, w.remitted = inv.RemittanceInformation, true
			}
			w.start("Details")
			w.leafReq("PaymentDueDate", date(d))
			w.leafReq("ID", pm.PayeeProprietaryID)
			w.leafReq("BankCode", c.BankCode)
			w.leafReq("Name", c.BankName)
			w.leafReq("IBAN", pm.PayeeIBAN)
			w.leafReq("BIC", pm.PayeeBIC)
			w.leaf("VariableSymbol", vs)
			w.leaf("ConstantSymbol", c.ConstantSymbol)
			w.leaf("SpecificSymbol", c.SpecificSymbol)
			w.end("Details")
		}
		w.end("Payment")
		w.loseIf(pm.ID != "", "EXT "+pfx+"ID")
		w.loseIf(pm.Information != "", "BT-82")
		w.loseIf(pm.PayeeAccountName != "", "BT-85")
		w.loseIf(pm.CardID != "", "BT-87")
		w.loseIf(pm.CardholderName != "", "BT-88")
		w.loseIf(pm.PayerIBAN != "", "BT-91")
		w.loseIf(pm.PayerAccountName != "" || pm.PayerBIC != "", "EXT "+pfx+"PayerAccount")
	}
	if len(cz.AlternateBankAccounts) > 0 {
		w.start("AlternateBankAccounts")
		for _, a := range cz.AlternateBankAccounts {
			w.start("AlternateBankAccount")
			w.leafReq("ID", a.ID)
			w.leafReq("BankCode", a.BankCode)
			w.leafReq("Name", a.Name)
			w.leafReq("IBAN", a.IBAN)
			w.leafReq("BIC", a.BIC)
			w.end("AlternateBankAccount")
		}
		w.end("AlternateBankAccounts")
	}
	w.end("PaymentMeans")
	w.loseIf(inv.RemittanceInformation != "" && !w.remitted, "BT-83")
	w.loseIf(!due.IsZero() && !w.dueDone, "BT-9")
	w.paymentTermsLosses()
}

// paymentTermsLosses records the data of the payment terms that ISDOC does
// not carry: all but the due date of the first one.
func (w *writer) paymentTermsLosses() {
	for i, pt := range w.inv.PaymentTerms {
		w.loseIf(i > 0, "EXT PaymentTerms")
		w.loseIf(pt.Description != "", "BT-20")
		w.loseIf(pt.DirectDebitMandateID != "", "BT-89")
		w.loseIf(pt.PartialAmount.IsSet() || pt.PaymentMeansID != "", "EXT PaymentTerms")
	}
	w.loseIf(w.inv.CreditorReferenceID != "", "BT-90")
}

// supplements writes the attachments of the invoice (SupplementsList): the
// supporting documents (BG-24) whose file the invoice holds (BT-125) or
// whose digest the national block gives.
func (w *writer) supplements() {
	inv := w.inv
	started := false
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		pfx := "AdditionalDocuments[" + strconv.Itoa(i) + "]."
		c := d.Czechia
		if c == nil {
			c = &invoice.CzechiaAttachment{}
		}
		switch d.TypeCode {
		case "50":
			w.lose("BT-17")
			continue
		case "130":
			w.lose("BT-18")
			continue
		}
		method, value := c.DigestMethod, c.DigestValue
		if len(d.Attachment) > 0 {
			var err error
			method = or(method, digestSHA256)
			if value, err = digest(method, d.Attachment); err != nil {
				method = digestSHA256
				value, _ = digest(method, d.Attachment)
				w.lose("EXT " + pfx + "Czechia.DigestMethod")
			}
			w.loseIf(c.DigestValue != "" && c.DigestValue != value, "EXT "+pfx+"Czechia.DigestValue")
			w.loseIf(!w.archive, "BT-125")
		}
		if value == "" {
			w.lose("BG-24")
			continue
		}
		if !started {
			w.start("SupplementsList")
			started = true
		}
		preview := ""
		if c.Preview {
			preview = "true"
		}
		w.start("Supplement", "preview", preview)
		w.leafReq("Filename", or(d.AttachmentFilename, d.ID))
		w.start("DigestMethod", "Algorithm", method)
		w.end("DigestMethod")
		w.leafReq("DigestValue", value)
		w.end("Supplement")
		w.loseIf(d.AttachmentFilename != "" && d.ID != "" && d.ID != d.AttachmentFilename, "BT-122")
		w.loseIf(d.AttachmentMimeCode != "" && d.AttachmentMimeCode != mimeOf(or(d.AttachmentFilename, d.ID)), "BT-125-1")
		w.loseIf(d.Description != "", "BT-123")
		w.loseIf(d.URI != "", "BT-124")
		w.loseIf(d.TypeCode != "" && d.TypeCode != "916", "EXT "+pfx+"TypeCode")
		w.loseIf(d.ReferenceTypeCode != "", "BT-18-1")
		w.loseIf(!d.IssueDate.IsZero(), "EXT "+pfx+"IssueDate")
	}
	if started {
		w.end("SupplementsList")
	}
}

// digest returns the digest of data by the method (an URI of XML
// Signature), in base64.
func digest(method string, data []byte) (string, error) {
	var h hash.Hash
	switch method {
	case digestSHA1:
		h = sha1.New()
	case digestSHA256:
		h = sha256.New()
	case digestSHA512:
		h = sha512.New()
	default:
		return "", errors.New("isdoc: unknown digest method " + strconv.Quote(method))
	}
	h.Write(data)
	return base64.StdEncoding.EncodeToString(h.Sum(nil)), nil
}

// unwritten records the data of the invoice that ISDOC 6.0.2 cannot carry,
// outside the values written above.
func (w *writer) unwritten() {
	inv := w.inv
	w.loseIf(inv.SpecificationID != "" && inv.SpecificationID != inv.Profile.URN(), "BT-24")
	w.loseIf(inv.BusinessProcess != "", "BT-23")
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	w.loseIf(inv.Language != "", "EXT Language")
	w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	w.loseIf(inv.BuyerReference != "", "BT-10")
	w.loseIf(inv.ProjectReference != "", "BT-11")
	w.loseIf(inv.ProjectName != "", "EXT ProjectName")
	w.loseIf(inv.ReceivingAdviceReference != "", "BT-15")
	w.loseIf(inv.BuyerAccountingReference != "", "BT-19")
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
	w.loseIf(len(inv.UltimateCustomerOrders) > 0, "EXT UltimateCustomerOrders")
	w.loseIf(!inv.DeliveryDate.IsZero(), "BT-72")
	w.loseIf(inv.DeliveryNote != nil, "EXT DeliveryNote")
	w.loseIf(!inv.InvoicingPeriod.IsZero(), "BG-14")
	for _, ac := range inv.AllowancesCharges {
		w.lose(map[bool]string{true: "BG-21", false: "BG-20"}[ac.Charge])
	}
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	for _, e := range inv.Unmodeled() {
		w.loseIf(!w.written[e], "EXT "+e)
	}
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.HasPrefix(e, "EXT Czechia.") && !strings.Contains(e, ".Czechia.") {
			w.lose(e)
		}
	}
}
