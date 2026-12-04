package finvoice

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/invoice"
)

// SchemaVersion is the version of the Finvoice documents that Marshal
// writes.
const SchemaVersion = Version30

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that Finvoice cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that Finvoice cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-34",
	// "BG-24"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it, and the TEAPPSXML data of the Finnish block
	// as "EXT Finland.TEAPPSXML".
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "finvoice: Finvoice cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="ISO-8859-15"?>` + "\n"

// Marshal writes inv as a Finvoice 3.0 invoice, encoded in ISO-8859-15 as
// the Finvoice implementation guidelines require (9.3): the characters
// that ISO-8859-15 lacks are written as character references (&#…;).
//
// The elements are written in the order of the Finvoice 3.0 schema, from
// the EN 16931 fields as the column EN16931 of the data list gives them
// (see the documentation of the package) and from the national block (see
// invoice.Finland), which gives the values the EN 16931 fields do not: the
// Finvoice type code is otherwise INV02 for a credit note and INV01 for the
// other type codes, the type text the one the guidelines give for that code
// (INVOICE, CREDIT NOTE…), the payment instruction (EpiDetails) is made of
// the issue date, the invoice number as its technical reference, the first
// means of payment, the name and legal registration identifier of the
// seller, the amount due (BT-115) and the due date (BT-9), with the bank
// charges shared (SHA).
//
// Mandatory elements are always written, empty when the invoice has no value
// for them, so that a validator reports the missing value. Amounts are
// written with a decimal comma and two to five decimals, the amount of the
// payment instruction with two, percentages with at most three, as the
// schema requires. Amounts keep their sign: a credit note read from UBL or
// CII, whose amounts are positive, is written with positive amounts.
//
// The data that Finvoice cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the electronic
// addresses of the seller and of the buyer (BT-34, BT-49), the business
// process (BT-23) and the specification identifier (BT-24) when the
// national block has no transmission details (Finland.Message), whose
// intermediators EN 16931 does not carry; a remittance information (BT-83)
// that is not a Finnish or an international (RF) reference; the payee
// identifier (BT-60); the supporting documents (BG-24) but their location
// (BT-124); the data of the EXTENDED profile, the national blocks of other
// countries, and every extension, whatever the syntax it was read from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("finvoice: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	fi := inv.Finland
	if fi == nil {
		fi = new(invoice.Finland)
	}
	w := writer{
		b:      make([]byte, 0, 4000+1200*len(inv.Lines)),
		indent: o.Indent,
		inv:    inv,
		fi:     fi,
	}
	w.b = append(w.b, xmlDeclaration...)
	w.b = append(w.b, "<Finvoice"...)
	w.attr("Version", SchemaVersion)
	w.b = append(w.b, '>')
	w.depth++
	w.message()
	w.sellerParty()
	w.buyerParty()
	w.delivery()
	w.anyParty(inv.Payee, "Payee", payeeCode, payeeText)
	w.anyParty(inv.SellerTaxRepresentative, "SellerTaxRepresentative", taxRepCode, taxRepText)
	w.details()
	w.payment()
	if len(inv.Lines) == 0 {
		w.start("InvoiceRow")
		w.end("InvoiceRow")
	}
	for i := range inv.Lines {
		w.line(&inv.Lines[i])
	}
	w.epi()
	w.links()
	w.end("Finvoice")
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

// writer appends XML, encoded in ISO-8859-15, to a byte slice.
type writer struct {
	b      []byte
	depth  int
	indent bool

	inv *invoice.Invoice
	fi  *invoice.Finland // national block, never nil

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
	w.b = appendText(w.b, value, true)
	w.b = append(w.b, '"')
}

// leafReq writes a leaf element, even when value is empty, with the
// attributes given as name and value pairs that have a value.
func (w *writer) leafReq(name, value string, attrs ...string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] != "" {
			w.attr(attrs[i], attrs[i+1])
		}
	}
	w.b = append(w.b, '>')
	w.b = appendText(w.b, value, false)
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

// lines writes a leaf element for each line of s, cut into pieces of at
// most size characters, the length the schema admits: at most max of them,
// the text after the last one being lost, and term recorded as lost.
func (w *writer) lines(name, s string, max, size int, term string) {
	if s == "" {
		return
	}
	var parts []string
	for _, line := range strings.Split(s, "\n") {
		parts = append(parts, split(line, size)...)
	}
	if len(parts) > max {
		w.lose(term)
		parts = parts[:max]
	}
	for _, p := range parts {
		w.leafReq(name, p)
	}
}

// split cuts s into pieces of at most n characters.
func split(s string, n int) []string {
	var out []string
	for utf8.RuneCountInString(s) > n {
		i := 0
		for k := 0; k < n; k++ {
			_, size := utf8.DecodeRuneInString(s[i:])
			i += size
		}
		out = append(out, s[:i])
		s = s[i:]
	}
	return append(out, s)
}

// cut writes a leaf element with the first max characters of value, the
// length the schema admits, and records term as lost when value is longer.
func (w *writer) cut(name, value string, max int, term string) {
	if parts := split(value, max); len(parts) > 1 {
		w.lose(term)
		value = parts[0]
	}
	w.leaf(name, value)
}

// epiReference returns the technical reference of the payment instruction
// (EpiReference, an NMTOKEN of at most 35 characters, "not in use in
// Finland") that Marshal writes for the invoice number: its characters that
// an NMTOKEN admits, or "-" when none is left.
func epiReference(number string) string {
	var b strings.Builder
	n := 0
	for _, r := range number {
		if n < 35 && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".-_:", r)) {
			b.WriteRune(r)
			n++
		}
	}
	if b.Len() == 0 {
		return "-"
	}
	return b.String()
}

// date writes a date (CCYYMMDD, attribute Format) when d is set.
func (w *writer) date(name string, d invoice.Date) {
	if !d.IsZero() {
		w.leafReq(name, d.Format102(), "Format", "CCYYMMDD")
	}
}

// dateReq writes a date, empty when d is not set.
func (w *writer) dateReq(name string, d invoice.Date) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.attr("Format", "CCYYMMDD")
	w.b = append(w.b, '>')
	w.b = append(w.b, d.Format102()...)
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// comma returns d with a decimal comma.
func comma(d invoice.Decimal) string {
	return strings.Replace(d.String(), ".", ",", 1)
}

// amountText returns d with a decimal comma and two to five decimals (type
// amount), or "" when d is not set; lost reports that the rounding to five
// decimals changed the value.
func amountText(d invoice.Decimal) (s string, lost bool) {
	if !d.IsSet() {
		return "", false
	}
	r := d.Round(min(max(d.Scale(), 2), 5))
	return comma(r), !r.Equal(d)
}

// amount writes an amount in the invoice currency when d is set; term is
// its business term, lost when the rounding changes it.
func (w *writer) amount(name string, d invoice.Decimal, term string) {
	s, lost := amountText(d)
	w.loseIf(lost, term)
	w.leaf(name, s, "AmountCurrencyIdentifier", w.inv.Currency)
}

// amountReq writes an amount in the invoice currency, empty when d is not
// set.
func (w *writer) amountReq(name string, d invoice.Decimal, term string) {
	s, lost := amountText(d)
	w.loseIf(lost, term)
	w.leafReq(name, s, "AmountCurrencyIdentifier", w.inv.Currency)
}

// percent returns a percentage with a decimal comma and at most three
// decimals, or "" when d is not set; lost reports a rounding.
func percent(d invoice.Decimal) (s string, lost bool) {
	if !d.IsSet() {
		return "", false
	}
	r := d.Round(min(d.Scale(), 3))
	return comma(r), !r.Equal(d)
}

// percentage writes a percentage when d is set.
func (w *writer) percentage(name string, d invoice.Decimal, term string) {
	s, lost := percent(d)
	w.loseIf(lost, term)
	w.leaf(name, s)
}

// lose records a business term that Finvoice cannot carry.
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

// orDate returns the first of dates that is set.
func orDate(dates ...invoice.Date) invoice.Date {
	for _, d := range dates {
		if !d.IsZero() {
			return d
		}
	}
	return invoice.Date{}
}

// appendText appends s escaped as XML text (or an attribute value when
// attr is set) and encoded in ISO-8859-15: the five characters that the
// Finvoice guidelines ask to write as entities are, and the characters that
// ISO-8859-15 lacks are written as character references.
func appendText(b []byte, s string, attr bool) []byte {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch {
		case r == '&':
			b = append(b, "&amp;"...)
		case r == '<':
			b = append(b, "&lt;"...)
		case r == '>':
			b = append(b, "&gt;"...)
		case r == '"':
			b = append(b, "&quot;"...)
		case r == '\'':
			b = append(b, "&apos;"...)
		case r == '\r', attr && (r == '\t' || r == '\n'):
			b = append(b, "&#"...)
			b = strconv.AppendInt(b, int64(r), 10)
			b = append(b, ';')
		case r < 0x20 && r != '\t' && r != '\n', r == utf8.RuneError && size == 1, r == 0xFFFE, r == 0xFFFF:
			b = append(b, "&#65533;"...)
		case r < utf8.RuneSelf:
			b = append(b, byte(r))
		default:
			if c, ok := latin9(r); ok {
				b = append(b, c)
			} else {
				b = append(b, "&#"...)
				b = strconv.AppendInt(b, int64(r), 10)
				b = append(b, ';')
			}
		}
	}
	return b
}

// latin9 returns the ISO-8859-15 byte of r, if it has one: Latin-1 but for
// eight positions, which hold the euro sign and seven letters.
func latin9(r rune) (byte, bool) {
	switch r {
	case '€':
		return 0xA4, true
	case 'Š':
		return 0xA6, true
	case 'š':
		return 0xA8, true
	case 'Ž':
		return 0xB4, true
	case 'ž':
		return 0xB8, true
	case 'Œ':
		return 0xBC, true
	case 'œ':
		return 0xBD, true
	case 'Ÿ':
		return 0xBE, true
	case 0xA4, 0xA6, 0xA8, 0xB4, 0xB8, 0xBC, 0xBD, 0xBE:
		return 0, false
	}
	if r < 0x100 {
		return byte(r), true
	}
	return 0, false
}

// message writes MessageTransmissionDetails when the national block has
// them, and records their EN 16931 data as lost otherwise.
func (w *writer) message() {
	inv, m := w.inv, w.fi.Message
	if m == nil {
		w.loseIf(!inv.Seller.ElectronicAddress.IsZero(), "BT-34")
		w.loseIf(!inv.Buyer.ElectronicAddress.IsZero(), "BT-49")
		w.loseIf(inv.BusinessProcess != "", "BT-23")
		w.loseIf(inv.SpecificationID != "", "BT-24")
		return
	}
	w.start("MessageTransmissionDetails")
	w.start("MessageSenderDetails")
	w.leafReq("FromIdentifier", inv.Seller.ElectronicAddress.ID, "SchemeID", inv.Seller.ElectronicAddress.Scheme)
	w.leafReq("FromIntermediator", m.FromIntermediator)
	w.end("MessageSenderDetails")
	w.start("MessageReceiverDetails")
	w.leafReq("ToIdentifier", inv.Buyer.ElectronicAddress.ID, "SchemeID", inv.Buyer.ElectronicAddress.Scheme)
	w.leafReq("ToIntermediator", m.ToIntermediator)
	w.end("MessageReceiverDetails")
	w.start("MessageDetails")
	w.leafReq("MessageIdentifier", or(m.ID, inv.Number))
	stamp, ok := timeStamp(m.TimeStamp)
	w.loseIf(!ok && m.TimeStamp != "", "EXT Finland.Message.TimeStamp")
	if !ok && !inv.IssueDate.IsZero() {
		stamp = inv.IssueDate.String() + "T00:00:00"
	}
	w.leafReq("MessageTimeStamp", stamp)
	w.leaf("RefToMessageIdentifier", m.RefToMessageID)
	w.limited("ImplementationCode", inv.BusinessProcess, 4, "BT-23")
	w.limited("SpecificationIdentifier", inv.SpecificationID, 35, "BT-24")
	w.end("MessageDetails")
	w.end("MessageTransmissionDetails")
}

// timeStamp returns s as an xs:dateTime, the type of MessageTimeStamp in
// version 3.0: a time zone of hours only, which the free text of version
// 2.01 admits (+02), gets its minutes. ok is false when s is not a date and
// time.
func timeStamp(s string) (stamp string, ok bool) {
	if n := len(s); n > 3 && (s[n-3] == '+' || s[n-3] == '-') && digits(s[n-2:]) {
		s += ":00"
	}
	for _, layout := range []string{"2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05"} {
		if _, err := time.Parse(layout, s); err == nil {
			return s, true
		}
	}
	return "", false
}

// limited writes a leaf element whose value the schema limits to max
// characters, and records term as lost when value is longer.
func (w *writer) limited(name, value string, max int, term string) {
	if utf8.RuneCountInString(value) > max {
		w.lose(term)
		return
	}
	w.leaf(name, value)
}

// partyTerms gives the business terms of the party data that Finvoice
// cannot carry, by role and field.
var partyTerms = map[string]map[string]string{
	"Seller":                  {"ElectronicAddress": "BT-34"},
	"Buyer":                   {"IDs": "BT-46", "ElectronicAddress": "BT-49"},
	"Payee":                   {"IDs": "BT-60"},
	"SellerTaxRepresentative": {},
	"ShipTo":                  {"IDs": "BT-71", "Name": "BT-70"},
}

// partyTerm returns the business term of a field of the party data of a
// role.
func partyTerm(role, field string) string {
	if t, ok := partyTerms[role][field]; ok {
		return t
	}
	return "EXT " + role + "." + field
}

// partyLosses records the fields of p, whose role in the model is role,
// that are set and that the party details of Finvoice do not carry: those
// that written does not name.
func (w *writer) partyLosses(p *invoice.Party, role string, written ...string) {
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"IDs", len(p.IDs) > 0},
		{"Name", p.Name != ""},
		{"Description", p.Description != ""},
		{"LegalRegistration", !p.LegalRegistration.IsZero()},
		{"TradingName", p.TradingName != ""},
		{"Contact", p.Contact != nil && *p.Contact != invoice.Contact{}},
		{"Address", !p.Address.IsZero()},
		{"VATID", p.VATID != ""},
		{"TaxRegistrationID", p.TaxRegistrationID != ""},
	} {
		if f.set && !contains(written, f.name) {
			w.lose(partyTerm(role, f.name))
		}
	}
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// address writes the postal address details of a role, whose elements start
// with prefix, when a is set.
func (w *writer) address(name, prefix string, a *invoice.Address) {
	if a.IsZero() {
		return
	}
	w.start(name)
	w.leafReq(prefix+"StreetName", a.Line1)
	w.leaf(prefix+"StreetName", a.Line2)
	w.leaf(prefix+"StreetName", a.Line3)
	w.leafReq(prefix+"TownName", a.City)
	w.leafReq(prefix+"PostCodeIdentifier", a.PostCode)
	w.leaf(prefix+"CountrySubdivision", a.CountrySubdivision)
	w.leaf("CountryCode", a.CountryCode)
	w.end(name)
}

// sellerParty writes the seller (BG-4): SellerPartyDetails, its contact
// and SellerInformationDetails with its accounts (BG-17).
func (w *writer) sellerParty() {
	inv := w.inv
	p := &inv.Seller
	w.start("SellerPartyDetails")
	w.leaf("SellerPartyIdentifier", p.LegalRegistration.ID, "SchemeID", p.LegalRegistration.Scheme)
	w.leafReq("SellerOrganisationName", p.Name)
	w.leaf("SellerOrganisationTradingName", p.TradingName)
	w.leaf("SellerOrganisationTaxCode", p.VATID)
	for _, id := range p.IDs {
		w.leafReq("SellerCode", id.ID, "SchemeID", id.Scheme)
	}
	w.address("SellerPostalAddressDetails", "Seller", &p.Address)
	w.end("SellerPartyDetails")
	w.contact(p, "Seller")
	var accounts []*invoice.PaymentMeans
	for i := range inv.PaymentMeans {
		if pm := &inv.PaymentMeans[i]; pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" {
			accounts = append(accounts, pm)
		}
	}
	if p.TaxRegistrationID != "" || p.Description != "" || len(accounts) > 0 {
		w.start("SellerInformationDetails")
		w.leaf("SellerTaxRegistrationText", p.TaxRegistrationID)
		w.leaf("SellerAdditionalLegalInfo", p.Description)
		for _, pm := range accounts {
			w.start("SellerAccountDetails")
			if pm.PayeeIBAN != "" {
				w.leafReq("SellerAccountID", pm.PayeeIBAN, "IdentificationSchemeName", "IBAN")
				w.loseIf(pm.PayeeProprietaryID != "", "BT-84")
			} else {
				w.leafReq("SellerAccountID", pm.PayeeProprietaryID, "IdentificationSchemeName", "BBAN")
			}
			w.leafReq("SellerBic", pm.PayeeBIC, "IdentificationSchemeName", "BIC")
			w.leaf("SellerAccountName", pm.PayeeAccountName)
			w.end("SellerAccountDetails")
		}
		w.end("SellerInformationDetails")
	}
	w.partyLosses(p, "Seller", "IDs", "Name", "Description", "LegalRegistration", "TradingName", "Contact", "Address", "VATID", "TaxRegistrationID")
}

// contact writes the contact of the seller or of the buyer: the person
// (BT-41, BT-56), the department and the communication details (BT-42,
// BT-43, BT-57, BT-58).
func (w *writer) contact(p *invoice.Party, prefix string) {
	c := p.Contact
	if c == nil {
		return
	}
	w.leaf(prefix+"ContactPersonName", c.PersonName)
	w.leaf(prefix+"ContactPersonDepartment", c.DepartmentName)
	if c.Phone != "" || c.Email != "" {
		w.start(prefix + "CommunicationDetails")
		w.leaf(prefix+"PhoneNumberIdentifier", c.Phone)
		w.leaf(prefix+"EmailaddressIdentifier", c.Email)
		w.end(prefix + "CommunicationDetails")
	}
}

// buyerParty writes the buyer (BG-7): BuyerPartyDetails, with its first
// identifier (BT-46), and its contact. The second identifier is written in
// InvoiceDetails (SellersBuyerIdentifier).
func (w *writer) buyerParty() {
	p := &w.inv.Buyer
	w.start("BuyerPartyDetails")
	w.leaf("BuyerPartyIdentifier", p.LegalRegistration.ID, "SchemeID", p.LegalRegistration.Scheme)
	w.leafReq("BuyerOrganisationName", p.Name)
	w.leaf("BuyerOrganisationTradingName", p.TradingName)
	w.leaf("BuyerOrganisationTaxCode", p.VATID)
	if len(p.IDs) > 0 {
		w.leafReq("BuyerCode", p.IDs[0].ID, "SchemeID", p.IDs[0].Scheme)
	}
	w.loseIf(len(p.IDs) > 2, "BT-46")
	w.address("BuyerPostalAddressDetails", "Buyer", &p.Address)
	w.end("BuyerPartyDetails")
	w.contact(p, "Buyer")
	w.partyLosses(p, "Buyer", "IDs", "Name", "LegalRegistration", "TradingName", "Contact", "Address", "VATID")
}

// delivery writes the deliver-to party (BG-13): DeliveryPartyDetails,
// whose postal address is mandatory, and DeliveryDetails with the delivery
// date (BT-72), the receiving and despatch advice references (BT-15,
// BT-16) and the location identifier (BT-71).
func (w *writer) delivery() {
	inv := w.inv
	p := inv.ShipTo
	if p == nil {
		p = new(invoice.Party)
	}
	written := []string{"Address"}
	if !p.Address.IsZero() {
		w.start("DeliveryPartyDetails")
		w.leafReq("DeliveryOrganisationName", p.Name)
		w.address("DeliveryPostalAddressDetails", "Delivery", &p.Address)
		w.end("DeliveryPartyDetails")
		written = append(written, "Name")
	}
	if !inv.DeliveryDate.IsZero() || inv.ReceivingAdviceReference != "" || inv.DespatchAdviceReference != "" || len(p.IDs) > 0 {
		w.start("DeliveryDetails")
		w.date("DeliveryDate", inv.DeliveryDate)
		w.leaf("WaybillIdentifier", inv.ReceivingAdviceReference)
		w.leaf("DeliveryNoteIdentifier", inv.DespatchAdviceReference)
		if len(p.IDs) > 0 {
			w.leafReq("FinalDestinationName", p.IDs[0].ID, "SchemeID", p.IDs[0].Scheme)
			w.loseIf(len(p.IDs) > 1, "BT-71")
			written = append(written, "IDs")
		}
		w.end("DeliveryDetails")
	}
	w.partyLosses(p, "ShipTo", written...)
}

// anyParty writes the payee (BG-10) or the seller tax representative
// (BG-11) as an AnyPartyDetails with the code the data list gives it.
func (w *writer) anyParty(p *invoice.Party, role, code, text string) {
	if p.IsZero() {
		return
	}
	w.start("AnyPartyDetails")
	w.leafReq("AnyPartyText", text, anyPartyAttr, code)
	var written []string
	if role == "Payee" {
		w.leaf("AnyPartyIdentifier", p.LegalRegistration.ID, "SchemeID", p.LegalRegistration.Scheme)
		written = append(written, "LegalRegistration")
	}
	w.leafReq("AnyPartyOrganisationName", p.Name)
	written = append(written, "Name")
	if role != "Payee" {
		w.leaf("AnyPartyOrganisationTaxCode", p.VATID)
		w.address("AnyPartyPostalAddressDetails", "AnyParty", &p.Address)
		written = append(written, "VATID", "Address")
	}
	w.end("AnyPartyDetails")
	w.partyLosses(p, role, written...)
}

// definition reports whether Marshal writes note n as DefinitionDetails:
// a note with a subject code (BT-21) whose content fits in DefinitionValue
// (70 characters); the other notes are written as InvoiceFreeText.
func definition(n *invoice.Note) bool {
	return n.SubjectCode != "" && utf8.RuneCountInString(n.Content) <= 70
}

// details writes InvoiceDetails.
func (w *writer) details() {
	inv, fi, t := w.inv, w.fi, &w.inv.Totals
	w.start("InvoiceDetails")
	code := or(fi.InvoiceTypeCode, typeCodeOf(inv.TypeCode))
	w.leafReq("InvoiceTypeCode", code)
	w.leaf("InvoiceTypeCodeUN", inv.TypeCode)
	w.leafReq("InvoiceTypeText", or(fi.InvoiceTypeText, typeTexts[code]))
	switch {
	case fi.Cancel:
		w.leafReq("OriginCode", "Cancel")
		w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	case inv.CopyIndicator:
		w.leafReq("OriginCode", "Copy")
	default:
		w.leafReq("OriginCode", "Original")
	}
	objects := 0
	for _, d := range inv.AdditionalDocuments {
		if d.TypeCode == "130" {
			if objects == 0 {
				w.leafReq("InvoicedObjectID", d.ID, "SchemeID", d.ReferenceTypeCode)
			}
			objects++
		}
	}
	w.loseIf(objects > 1, "BT-18")
	w.leafReq("InvoiceNumber", inv.Number)
	w.dateReq("InvoiceDate", inv.IssueDate)
	for i := range inv.PrecedingInvoices {
		ref := &inv.PrecedingInvoices[i]
		if i == 0 {
			w.leaf("OriginalInvoiceNumber", ref.ID)
			w.date("OriginalInvoiceDate", ref.IssueDate)
			continue
		}
		w.start("OriginalInvoiceReference")
		w.leaf("InvoiceNumber", ref.ID)
		w.date("InvoiceDate", ref.IssueDate)
		w.end("OriginalInvoiceReference")
	}
	for i := range inv.PrecedingInvoices {
		ref := &inv.PrecedingInvoices[i]
		w.loseIf(ref.TypeCode != "" || ref.LineID != "", "EXT PrecedingInvoices.TypeCode")
	}
	w.date("InvoicingPeriodStartDate", inv.InvoicingPeriod.Start)
	w.date("InvoicingPeriodEndDate", inv.InvoicingPeriod.End)
	w.loseIf(inv.InvoicingPeriod.Description != "", "EXT InvoicingPeriod.Description")
	w.leaf("SellerReferenceIdentifier", inv.SalesOrderReference)
	if ids := inv.Buyer.IDs; len(ids) > 1 {
		w.leafReq("SellersBuyerIdentifier", ids[1].ID, "SchemeID", ids[1].Scheme)
	}
	w.leaf("OrderIdentifier", inv.PurchaseOrderReference)
	w.leaf("AgreementIdentifier", inv.ContractReference)
	w.leaf("BuyerReferenceIdentifier", inv.BuyerReference)
	w.leaf("ProjectReferenceIdentifier", inv.ProjectReference)
	w.loseIf(inv.ProjectName != "", "EXT ProjectName")
	for i := range inv.Notes {
		if n := &inv.Notes[i]; definition(n) {
			w.start("DefinitionDetails")
			w.leafReq("DefinitionHeaderText", "", "DefinitionCode", n.SubjectCode)
			w.leaf("DefinitionValue", n.Content)
			w.end("DefinitionDetails")
		}
	}
	w.amount("RowsTotalVatExcludedAmount", t.LineTotal, "BT-106")
	w.amount("DiscountsTotalVatExcludedAmount", t.AllowanceTotal, "BT-107")
	w.amount("ChargesTotalVatExcludedAmount", t.ChargeTotal, "BT-108")
	w.amount("InvoiceTotalVatExcludedAmount", t.TaxBasisTotal, "BT-109")
	w.amount("InvoiceTotalVatAmount", t.TaxTotal, "BT-110")
	if s, lost := amountText(t.TaxTotalInTaxCurrency); s != "" {
		w.loseIf(lost, "BT-111")
		w.leafReq("InvoiceTotalVatAccountingAmount", s, "AmountCurrencyIdentifier", inv.TaxCurrency)
	} else {
		w.loseIf(inv.TaxCurrency != "", "BT-6")
	}
	w.amountReq("InvoiceTotalVatIncludedAmount", t.GrandTotal, "BT-112")
	w.amount("InvoiceTotalRoundoffAmount", t.RoundingAmount, "BT-114")
	w.amount("InvoicePaidAmount", t.PaidAmount, "BT-113")
	w.leaf("AccountDimensionText", inv.BuyerAccountingReference)
	switch {
	case !inv.TaxPointDate.IsZero():
		w.start("VatPoint")
		w.date("VatPointDate", inv.TaxPointDate)
		w.end("VatPoint")
		w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	case inv.TaxPointDateCode != "":
		w.start("VatPoint")
		w.leafReq("VatPointDateCode", inv.TaxPointDateCode)
		w.end("VatPoint")
	}
	for i := range inv.VATBreakdown {
		v := &inv.VATBreakdown[i]
		w.start("VatSpecificationDetails")
		w.amount("VatBaseAmount", v.TaxableAmount, "BT-116")
		w.percentage("VatRatePercent", v.Rate, "BT-119")
		w.leaf("VatCode", v.CategoryCode)
		w.amount("VatRateAmount", v.TaxAmount, "BT-117")
		w.lines("VatFreeText", v.ExemptionReason, 3, 70, "BT-120")
		w.leaf("VatExemptionReasonCode", v.ExemptionReasonCode)
		w.end("VatSpecificationDetails")
	}
	for i := range inv.Notes {
		n := &inv.Notes[i]
		if !definition(n) {
			// A note longer than InvoiceFreeText admits goes to several.
			for _, p := range split(n.Content, 512) {
				w.leafReq("InvoiceFreeText", p)
			}
			w.loseIf(n.SubjectCode != "", "BT-21")
		}
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	for i := range inv.PaymentTerms {
		pt := &inv.PaymentTerms[i]
		if pt.Description == "" && pt.DueDate.IsZero() {
			continue
		}
		w.start("PaymentTermsDetails")
		w.lines("PaymentTermsFreeText", pt.Description, 2, 70, "BT-20")
		w.date("InvoiceDueDate", pt.DueDate)
		w.end("PaymentTermsDetails")
		w.loseIf(pt.PartialAmount.IsSet(), "EXT PaymentTerms.PartialAmount")
		w.loseIf(pt.PaymentMeansID != "", "EXT PaymentTerms.PaymentMeansID")
		w.loseIf(i > 0 && pt.DirectDebitMandateID != "", "BT-89")
	}
	for i := range inv.AllowancesCharges {
		ac := &inv.AllowancesCharges[i]
		name, reason := "DiscountDetails", "FreeText"
		if ac.Charge {
			name, reason = "ChargeDetails", "ReasonText"
		}
		w.start(name)
		w.leaf(reason, ac.Reason)
		w.leaf("ReasonCode", ac.ReasonCode)
		w.percentage("Percent", ac.Percentage, "BT-94")
		w.amount("Amount", ac.Amount, "BT-92")
		w.amount("BaseAmount", ac.BaseAmount, "BT-93")
		w.leaf("VatCategoryCode", ac.VATCategoryCode)
		w.percentage("VatRatePercent", ac.VATRate, "BT-96")
		w.end(name)
	}
	tenders := 0
	for _, d := range inv.AdditionalDocuments {
		if d.TypeCode == "50" {
			if tenders == 0 {
				w.leafReq("TenderReference", d.ID)
			}
			tenders++
		}
	}
	w.loseIf(tenders > 1, "BT-17")
	w.end("InvoiceDetails")
}

// payment writes PaymentCardInfo (BG-18) and DirectDebitInfo (BG-19), from
// the first means of payment that has them.
func (w *writer) payment() {
	inv := w.inv
	card, debited := -1, -1
	for i := range inv.PaymentMeans {
		pm := &inv.PaymentMeans[i]
		if pm.CardID != "" || pm.CardholderName != "" {
			if card < 0 {
				card = i
			} else {
				w.lose("BG-18")
			}
		}
		if pm.PayerIBAN != "" {
			if debited < 0 {
				debited = i
			} else {
				w.lose("BT-91")
			}
		}
		w.loseIf(pm.PayerAccountName != "" || pm.PayerBIC != "", "EXT PaymentMeans.PayerAccountName")
		w.loseIf(pm.ID != "", "EXT PaymentMeans.ID")
		w.loseIf(i > 0 && pm.TypeCode != inv.PaymentMeans[0].TypeCode, "BT-81")
		w.loseIf(i > 0 && pm.Information != "" && pm.Information != inv.PaymentMeans[0].Information, "BT-82")
		w.loseIf((pm.PayeeIBAN == "" && pm.PayeeProprietaryID == "") && (pm.PayeeBIC != "" || pm.PayeeAccountName != ""), "BT-86")
	}
	if card >= 0 {
		pm := &inv.PaymentMeans[card]
		w.start("PaymentCardInfo")
		w.leafReq("PrimaryAccountNumber", pm.CardID)
		w.leaf("CardHolderName", pm.CardholderName)
		w.end("PaymentCardInfo")
	}
	mandate := ""
	if len(inv.PaymentTerms) > 0 {
		mandate = inv.PaymentTerms[0].DirectDebitMandateID
	}
	if mandate != "" || inv.CreditorReferenceID != "" || debited >= 0 {
		w.start("DirectDebitInfo")
		w.leaf("MandateReference", mandate)
		w.leaf("CreditorIdentifier", inv.CreditorReferenceID)
		if debited >= 0 {
			w.leafReq("DebitedAccountID", inv.PaymentMeans[debited].PayerIBAN, "IdentificationSchemeName", "IBAN")
		}
		w.end("DirectDebitInfo")
	}
}

// line writes an InvoiceRow (BG-25).
func (w *writer) line(l *invoice.Line) {
	it := &l.Item
	w.start("InvoiceRow")
	if !l.ObjectIdentifier.IsZero() {
		w.leafReq("InvoicedObjectID", l.ObjectIdentifier.ID, "SchemeID", l.ObjectIdentifier.Scheme)
	}
	w.leaf("ArticleIdentifier", it.SellerID)
	for i := range it.Classifications {
		c := &it.Classifications[i]
		w.leafReq("ArticleGroupIdentifier", c.Code, "SchemeID", c.ListID, "SchemeVersion", c.ListVersionID)
		w.loseIf(c.Name != "", "EXT Lines.Item.Classifications.Name")
	}
	w.cut("ArticleName", it.Name, 100, "BT-153")
	w.cut("ArticleDescription", it.Description, 512, "BT-154")
	w.leaf("BuyerArticleIdentifier", it.BuyerID)
	if !it.GlobalID.IsZero() {
		w.leafReq("EanCode", it.GlobalID.ID, "SchemeID", it.GlobalID.Scheme)
	}
	for i := range it.Attributes {
		a := &it.Attributes[i]
		w.start("RowDefinitionDetails")
		w.leafReq("RowDefinitionHeaderText", a.Name, "DefinitionCode", a.TypeCode)
		w.leaf("RowDefinitionValue", a.Value)
		w.end("RowDefinitionDetails")
	}
	if l.Quantity.IsSet() {
		w.leafReq("InvoicedQuantity", comma(l.Quantity), "QuantityUnitCodeUN", l.UnitCode)
	} else {
		w.loseIf(l.UnitCode != "", "BT-130")
	}
	w.date("StartDate", l.Period.Start)
	w.date("EndDate", l.Period.End)
	unit := l.PriceBaseQuantityUnit
	if unit == "" && !l.PriceBaseQuantity.IsSet() {
		unit = l.UnitCode // the price is per the unit of the quantity
	}
	if l.GrossPrice.IsSet() {
		s, lost := amountText(l.GrossPrice)
		w.loseIf(lost, "BT-148")
		w.leafReq("UnitPriceAmount", s, "AmountCurrencyIdentifier", w.inv.Currency, "QuantityUnitCodeUN", unit)
		unit = ""
	}
	w.amount("UnitPriceDiscountAmount", l.PriceDiscount, "BT-147")
	if l.NetPrice.IsSet() {
		s, lost := amountText(l.NetPrice)
		w.loseIf(lost, "BT-146")
		w.leafReq("UnitPriceNetAmount", s, "AmountCurrencyIdentifier", w.inv.Currency, "QuantityUnitCodeUN", unit)
	} else {
		w.loseIf(l.PriceBaseQuantityUnit != "", "BT-150")
	}
	if l.PriceBaseQuantity.IsSet() {
		w.leafReq("UnitPriceBaseQuantity", comma(l.PriceBaseQuantity))
	}
	w.leaf("RowOrderPositionIdentifier", l.OrderLineReference)
	w.leaf("RowPositionIdentifier", l.ID)
	if it.OriginCountry != "" {
		w.start("RowDeliveryDetails")
		w.start("RowCustomsInfo")
		w.leafReq("CNOriginCountryCode", it.OriginCountry)
		w.end("RowCustomsInfo")
		w.end("RowDeliveryDetails")
	}
	w.leaf("RowAccountDimensionText", l.AccountingReference)
	w.lines("RowFreeText", l.Note, 1<<30, 512, "BT-127")
	first := true
	var progressive, charges []*invoice.AllowanceCharge
	for i := range l.AllowancesCharges {
		ac := &l.AllowancesCharges[i]
		switch {
		case ac.Charge:
			charges = append(charges, ac)
		case first:
			first = false
			w.percentage("RowDiscountPercent", ac.Percentage, "BT-138")
			w.amount("RowDiscountAmount", ac.Amount, "BT-136")
			w.amount("RowDiscountBaseAmount", ac.BaseAmount, "BT-137")
			w.leaf("RowDiscountTypeCode", ac.ReasonCode)
			w.leaf("RowDiscountTypeText", ac.Reason)
		default:
			progressive = append(progressive, ac)
		}
		w.loseIf(ac.VATCategoryCode != "" || ac.VATRate.IsSet(), "EXT Lines.AllowancesCharges.VATCategoryCode")
	}
	for _, ac := range progressive {
		w.start("RowProgressiveDiscountDetails")
		w.percentage("RowDiscountPercent", ac.Percentage, "BT-138")
		w.amount("RowDiscountAmount", ac.Amount, "BT-136")
		w.amount("RowDiscountBaseAmount", ac.BaseAmount, "BT-137")
		w.leaf("RowDiscountTypeCode", ac.ReasonCode)
		w.leaf("RowDiscountTypeText", ac.Reason)
		w.end("RowProgressiveDiscountDetails")
	}
	for _, ac := range charges {
		w.start("RowChargeDetails")
		w.leaf("ReasonText", ac.Reason)
		w.leaf("ReasonCode", ac.ReasonCode)
		w.percentage("Percent", ac.Percentage, "BT-143")
		w.amount("Amount", ac.Amount, "BT-141")
		w.amount("BaseAmount", ac.BaseAmount, "BT-142")
		w.end("RowChargeDetails")
	}
	w.percentage("RowVatRatePercent", l.VATRate, "BT-152")
	w.leaf("RowVatCode", l.VATCategoryCode)
	w.amount("RowVatExcludedAmount", l.NetAmount, "BT-131")
	w.end("InvoiceRow")
	w.lineLosses(l)
}

// lineLosses records the data of the line l that Finvoice cannot carry.
func (w *writer) lineLosses(l *invoice.Line) {
	it := &l.Item
	w.loseIf(len(it.ReferencedProducts) > 0, "EXT Lines.Item.ReferencedProducts")
	w.loseIf(l.ParentID != "" || l.StatusCode != "" || l.StatusReasonCode != "", "EXT Lines.ParentID")
	w.loseIf(len(l.PriceAllowancesCharges) > 0, "EXT Lines.PriceAllowancesCharges")
	w.loseIf(l.DeliveryTerms != nil, "EXT Lines.DeliveryTerms")
	w.loseIf(l.OrderReference != "", "EXT Lines.OrderReference")
	w.loseIf(len(l.UltimateCustomerOrders) > 0, "EXT Lines.UltimateCustomerOrders")
	w.loseIf(!l.ShipTo.IsZero() || !l.UltimateShipTo.IsZero(), "EXT Lines.ShipTo")
	w.loseIf(!l.DeliveryDate.IsZero(), "EXT Lines.DeliveryDate")
	w.loseIf(l.DeliveryNote != nil, "EXT Lines.DeliveryNote")
	w.loseIf(l.InvoiceReference != nil, "EXT Lines.InvoiceReference")
	w.loseIf(l.Period.Description != "", "EXT Lines.Period.Description")
}

// epi writes EpiDetails, the payment instruction.
func (w *writer) epi() {
	inv, e := w.inv, &w.fi.Epi
	var first invoice.PaymentMeans
	if len(inv.PaymentMeans) > 0 {
		first = inv.PaymentMeans[0]
	}
	w.start("EpiDetails")
	w.start("EpiIdentificationDetails")
	w.dateReq("EpiDate", orDate(e.Date, inv.IssueDate))
	w.leafReq("EpiReference", or(e.Reference, epiReference(inv.Number)))
	w.end("EpiIdentificationDetails")
	w.start("EpiPartyDetails")
	w.start("EpiBfiPartyDetails")
	w.leaf("EpiBfiIdentifier", or(e.BIC, first.PayeeBIC), "IdentificationSchemeName", "BIC")
	w.leaf("EpiBfiName", e.BankName)
	w.end("EpiBfiPartyDetails")
	w.start("EpiBeneficiaryPartyDetails")
	w.leaf("EpiNameAddressDetails", or(e.Beneficiary, inv.Seller.Name))
	w.leaf("EpiBei", or(e.BEI, inv.Seller.LegalRegistration.ID))
	account, scheme := e.AccountID, e.AccountScheme
	if account == "" && scheme == "" {
		account, scheme = first.PayeeIBAN, "IBAN"
		if account == "" && first.PayeeProprietaryID != "" {
			account, scheme = first.PayeeProprietaryID, "BBAN"
		}
	}
	w.leafReq("EpiAccountID", account, "IdentificationSchemeName", scheme)
	w.end("EpiBeneficiaryPartyDetails")
	w.end("EpiPartyDetails")
	w.start("EpiPaymentInstructionDetails")
	w.leaf("EpiPaymentInstructionId", e.InstructionID)
	if ref := inv.RemittanceInformation; reference(ref) {
		w.leafReq("EpiRemittanceInfoIdentifier", ref, "IdentificationSchemeName", remittanceScheme(ref))
	} else {
		w.loseIf(ref != "", "BT-83")
	}
	due := inv.Totals.DuePayable
	s := ""
	if due.IsSet() {
		r := due.Round(2)
		w.loseIf(!r.Equal(due), "BT-115")
		s = comma(r)
	}
	w.leafReq("EpiInstructedAmount", s, "AmountCurrencyIdentifier", inv.Currency)
	w.leafReq("EpiCharge", "", "ChargeOption", or(e.ChargeOption, "SHA"))
	w.dateReq("EpiDateOptionDate", orDate(e.DueDate, epiDueDate(inv)))
	w.limited("EpiPaymentMeansCode", first.TypeCode, 3, "BT-81")
	w.leaf("EpiPaymentMeansText", first.Information)
	w.end("EpiPaymentInstructionDetails")
	w.end("EpiDetails")
}

// reference reports whether s is a reference that EpiRemittanceInfoIdentifier
// admits: 2 to 20 digits (the Finnish reference) or an international
// reference (RF, two check digits, 1 to 21 letters and digits).
func reference(s string) bool {
	if strings.HasPrefix(s, "RF") {
		if len(s) < 5 || len(s) > 25 || !digits(s[2:4]) {
			return false
		}
		for _, c := range s[4:] {
			if !('0' <= c && c <= '9' || 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z') {
				return false
			}
		}
		return true
	}
	return len(s) >= 2 && len(s) <= 20 && digits(s)
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// links writes the locations of the supporting documents (BT-124) as
// InvoiceUrlText, with their descriptions as InvoiceUrlNameText.
func (w *writer) links() {
	var docs []*invoice.AdditionalDocument
	named := false
	for i := range w.inv.AdditionalDocuments {
		d := &w.inv.AdditionalDocuments[i]
		if d.TypeCode != "" && d.TypeCode != "916" {
			continue
		}
		if d.URI != "" {
			docs = append(docs, d)
			named = named || d.Description != ""
		}
		w.loseIf(d.ID != "" || len(d.Attachment) > 0 || d.AttachmentMimeCode != "" || d.AttachmentFilename != "" ||
			d.URI == "" && d.Description != "" || d.TypeCode != "" || !d.IssueDate.IsZero() || d.Spain != nil, "BG-24")
	}
	if named {
		for _, d := range docs {
			w.leafReq("InvoiceUrlNameText", d.Description)
		}
	}
	for _, d := range docs {
		w.leafReq("InvoiceUrlText", d.URI)
	}
}

// unwritten records the data of the invoice that Finvoice cannot carry.
func (w *writer) unwritten() {
	inv := w.inv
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
	w.loseIf(inv.Language != "", "EXT Language")
	w.loseIf(inv.DeliveryTerms != nil, "EXT DeliveryTerms")
	w.loseIf(inv.DeliveryNote != nil, "EXT DeliveryNote")
	w.loseIf(len(inv.UltimateCustomerOrders) > 0, "EXT UltimateCustomerOrders")
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(inv.CurrencyExchange != nil, "EXT CurrencyExchange")
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	// The national blocks of other countries, and the TEAPPSXML data of
	// the Finnish block.
	for _, e := range inv.NationalData() {
		if !strings.HasPrefix(e, "EXT Finland.") || e == "EXT Finland.TEAPPSXML" {
			w.lose(e)
		}
	}
}
