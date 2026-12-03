package earve

import (
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/invoice"
)

// SchemaVersion is the version of the description of the Estonian
// e-invoice whose schema the package compiles, and that Marshal writes.
const SchemaVersion = "1.2.EN"

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that e-arve cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that e-arve cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-30-1",
	// "BG-16"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "earve: e-arve cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Marshal writes inv as an Estonian e-invoice of version 1.2.EN: a file
// (E_Invoice) that holds a single invoice. MarshalAll writes several
// invoices in a file.
//
// The elements are written in the order of the schema. The values that EN
// 16931 carries are written where the syntax binding of ITL puts them, in
// the elements of e-arve or in the records of its EN extension
// (InvoiceInformationEN, PartyEN, VATEN…), as the documentation of the
// package describes it, and the others from the national blocks of the
// invoice (see invoice.Estonia). The values that e-arve repeats are written
// from the national blocks when they hold them, and otherwise derived: the
// identifier of the invoice and of the payment from the invoice number
// (BT-1), the registration codes of the attributes from the legal
// registration identifiers (BT-30, BT-47), the payer from the buyer name
// (BT-44), the payment reference of the invoice information from the
// remittance information (BT-83), the type (DEB or CRE) and the name of the
// document from the invoice type code (BT-3), the vatId of a VAT record from
// its category (BT-118, BT-151…).
//
// Mandatory elements are always written, empty when the invoice has no value
// for them, so that a validator reports the missing value; without
// remittance information (BT-83), the description of the payment, which
// PaymentInfo requires when there is no payment reference, is the invoice
// number, as the binding of ITL maps it. A remittance information of digits
// only, of at most 20, is the payment reference (PaymentRefId), another one
// the description of the payment (PaymentDescription). Amounts are written
// with two decimals, quantities, prices and the amounts of the lines with
// at most four, as the schema requires.
//
// The data that e-arve cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the schemes of the
// legal registration identifiers (BT-30-1, BT-47-1, BT-61-1), the payment
// means after the first one that are not credit transfers (BG-16), the
// charges collected on behalf of a third party (BG-34), the data of the
// EXTENDED profile, the national blocks of other countries, and every
// extension, whatever the syntax it was read from. The payment accounts of
// the credit transfers after the first one go to the bank accounts of the
// seller (AccountInfo), the debited account (BT-91) to those of the buyer.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("earve: nil invoice")
	}
	return MarshalAll([]*invoice.Invoice{inv}, opts)
}

// MarshalAll writes invs as a file of Estonian e-invoices of version 1.2.EN
// (see Marshal): the header of the file comes from the national block of the
// first invoice, the footer gives the number of invoices and the sum of
// their amounts due. In strict mode, the header data of another invoice
// that differs from that of the first one is reported as lost, as is a test
// indicator that differs.
func MarshalAll(invs []*invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if len(invs) == 0 {
		return nil, errors.New("earve: no invoice")
	}
	for _, inv := range invs {
		if inv == nil {
			return nil, errors.New("earve: nil invoice")
		}
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	w := writer{indent: o.Indent}
	w.b = make([]byte, 0, 6000*len(invs))
	w.b = append(w.b, xmlDeclaration...)
	w.start("E_Invoice")
	first := header(invs[0])
	w.header(&first)
	for i, inv := range invs {
		if i > 0 {
			w.headerLosses(inv, &first)
		}
		w.invoice(inv)
	}
	w.start("Footer")
	w.leafReq("TotalNumberInvoices", strconv.Itoa(len(invs)))
	w.leafReq("TotalAmount", fixed2(fileTotal(invs)))
	w.end("Footer")
	w.end("E_Invoice")
	if o.Indent {
		w.b = append(w.b, '\n')
	}
	if o.Strict && len(w.losses) > 0 {
		return nil, &LossError{Terms: w.losses}
	}
	return w.b, nil
}

// fileHeader is the data of the header of a file.
type fileHeader struct {
	test                                              bool
	date                                              invoice.Date
	id, app, sender, receiver, contract, payeeAccount string
}

// header returns the header of the file that holds inv.
func header(inv *invoice.Invoice) fileHeader {
	h := fileHeader{test: inv.TestIndicator, date: inv.IssueDate, id: cut(inv.Number, 20)}
	if et := inv.Estonia; et != nil {
		if !et.FileDate.IsZero() {
			h.date = et.FileDate
		}
		h.id = or(et.FileID, h.id)
		h.app, h.sender, h.receiver, h.contract, h.payeeAccount = et.AppID, et.SenderID, et.ReceiverID, et.ContractID, et.PayeeAccountNumber
	}
	return h
}

// headerLosses records the header data of inv, an invoice after the first
// one of a file, that differs from h, the header of the file.
func (w *writer) headerLosses(inv *invoice.Invoice, h *fileHeader) {
	w.loseIf(inv.TestIndicator != h.test, "EXT TestIndicator")
	et := inv.Estonia
	if et == nil {
		return
	}
	w.loseIf(!et.FileDate.IsZero() && et.FileDate.Compare(h.date) != 0, "EXT Estonia.FileDate")
	for _, f := range []struct{ v, h, term string }{
		{et.FileID, h.id, "EXT Estonia.FileID"}, {et.AppID, h.app, "EXT Estonia.AppID"},
		{et.SenderID, h.sender, "EXT Estonia.SenderID"}, {et.ReceiverID, h.receiver, "EXT Estonia.ReceiverID"},
		{et.ContractID, h.contract, "EXT Estonia.ContractID"}, {et.PayeeAccountNumber, h.payeeAccount, "EXT Estonia.PayeeAccountNumber"},
	} {
		w.loseIf(f.v != "" && f.v != f.h, f.term)
	}
}

// cut returns the first n bytes of s, at a rune boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// writer appends XML to a byte slice.
type writer struct {
	b      []byte
	depth  int
	indent bool
	open   int // length of b after the last start tag

	inv *invoice.Invoice
	et  *invoice.Estonia // national block of the invoice, never nil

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

// start writes the start tag of an aggregate with the attributes given as
// name and value pairs; the attributes without value are not written.
func (w *writer) start(name string, attrs ...string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.attrs(attrs)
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

// fixed2 returns d with two decimals (Decimal2FractionDigitsType), or ""
// when d is not set.
func fixed2(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.StringFixed(2)
}

// amount writes an amount with two decimals when d is set.
func (w *writer) amount(name string, d invoice.Decimal) { w.leaf(name, fixed2(d)) }

// amountReq writes an amount with two decimals, empty when d is not set.
func (w *writer) amountReq(name string, d invoice.Decimal) { w.leafReq(name, fixed2(d)) }

// amount4 writes an amount, a quantity or a price with at most four decimals
// (Decimal4FractionDigitsType) when d is set; term is lost when the
// rounding changes it.
func (w *writer) amount4(name string, d invoice.Decimal, term string) {
	if !d.IsSet() {
		return
	}
	r := d.Round(min(d.Scale(), 4))
	w.loseIf(!r.Equal(d), term)
	w.leafReq(name, r.String())
}

// amount4Req writes an amount with at most four decimals, empty when d is
// not set.
func (w *writer) amount4Req(name string, d invoice.Decimal, term string) {
	if !d.IsSet() {
		w.leafReq(name, "")
		return
	}
	w.amount4(name, d, term)
}

// rate returns a VAT rate with two decimals, 0.00 when it is not set (the
// category O has none).
func rate(d invoice.Decimal) string {
	if !d.IsSet() {
		return "0.00"
	}
	return d.StringFixed(2)
}

// lose records a business term that e-arve cannot carry.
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

// yesNo returns YES when b holds, "" otherwise.
func yesNo(b bool) string {
	if b {
		return "YES"
	}
	return ""
}

// header writes the header of the file.
func (w *writer) header(h *fileHeader) {
	w.start("Header")
	if h.test {
		w.leafReq("Test", "YES")
	}
	w.dateReq("Date", h.date)
	w.leafReq("FileId", h.id)
	w.leaf("AppId", h.app)
	w.leafReq("Version", SchemaVersion)
	w.leaf("SenderId", h.sender)
	w.leaf("ReceiverId", h.receiver)
	w.leaf("ContractId", h.contract)
	w.leaf("PayeeAccountNumber", h.payeeAccount)
	w.end("Header")
}

// invoice writes an invoice (Invoice).
func (w *writer) invoice(inv *invoice.Invoice) {
	w.inv = inv
	w.et = inv.Estonia
	if w.et == nil {
		w.et = new(invoice.Estonia)
	}
	et := w.et
	lang := ""
	if l := inv.Language; len(l) == 2 && 'a' <= l[0] && l[0] <= 'z' && 'a' <= l[1] && l[1] <= 'z' {
		lang = l
	}
	w.loseIf(inv.Language != "" && lang == "", "EXT Language")
	w.newline()
	w.b = append(w.b, "<Invoice"...)
	w.attr("invoiceId", or(et.InvoiceID, inv.Number))
	w.attrs([]string{"serviceId", et.ServiceID})
	w.attr("regNumber", or(et.BuyerRegNumber, inv.Buyer.LegalRegistration.ID))
	w.attrs([]string{"channelId", et.ChannelID, "channelAddress", et.ChannelAddress, "factoring", yesNo(et.Factoring),
		"templateId", et.TemplateID, "languageId", lang, "presentment", yesNo(et.Presentment),
		"invoiceGlobUniqId", et.GlobalID, "sellerContractId", et.SellerContractID})
	w.attr("sellerRegnumber", or(et.SellerRegNumber, inv.Seller.LegalRegistration.ID))
	w.b = append(w.b, '>')
	w.depth++
	w.parties()
	w.information()
	w.sumGroup()
	w.items()
	if p := inv.SellerTaxRepresentative; !p.IsZero() {
		w.startExtension("AdditionalInformation", "SellerTaxRepPartyEN")
		w.party("SellerTaxRepPartyEN", p, "SellerTaxRepresentative", false)
		w.endExtension("AdditionalInformation")
	}
	if et.AttachmentName != "" || len(et.Attachment) > 0 {
		w.start("AttachmentFile")
		w.leaf("FileName", et.AttachmentName)
		w.leafReq("FileBase64", base64.StdEncoding.EncodeToString(et.Attachment))
		w.leafReq("FileSize", strconv.Itoa(len(et.Attachment)))
		w.end("AttachmentFile")
	}
	w.payment()
	w.end("Invoice")
	w.unwritten()
	for _, e := range inv.Unmodeled() {
		w.lose("EXT " + e)
	}
}

// startExtension writes the start of the extension record name
// (ExtensionRecord) whose extensionId is id, with its description, up to
// the start of its CustomContent.
func (w *writer) startExtension(name, id string) {
	w.start(name, "extensionId", id)
	w.leafReq("InformationContent", descriptions[id])
	w.start("CustomContent")
}

// endExtension ends the extension record name.
func (w *writer) endExtension(name string) {
	w.end("CustomContent")
	w.end(name)
}

// parties writes the parties (InvoiceParties).
func (w *writer) parties() {
	inv := w.inv
	w.start("InvoiceParties")
	w.party("SellerParty", &inv.Seller, "Seller", true)
	w.party("BuyerParty", &inv.Buyer, "Buyer", false)
	for _, p := range []struct {
		name, role string
		party      *invoice.Party
	}{
		{"RecipientParty", "Invoicee", inv.Invoicee}, {"DeliveryParty", "ShipTo", inv.ShipTo},
		{"PayerParty", "Payer", inv.Payer}, {"FactorParty", "Payee", inv.Payee},
	} {
		if !p.party.IsZero() {
			w.party(p.name, p.party, p.role, false)
		}
	}
	w.end("InvoiceParties")
}

// registrationTerms give the scheme of the legal registration identifier
// of each role, which e-arve cannot carry.
var registrationTerms = map[string]string{"Seller": "BT-30-1", "Buyer": "BT-47-1", "Payee": "BT-61-1"}

// gln reports whether id is a GLN that the element GLN takes (GLNType: 13
// digits).
func gln(id invoice.Identifier) bool {
	return id.Scheme == invoice.SchemeGLN && len(id.ID) == 13 && numeric(id.ID)
}

// party writes a party (SellerPartyRecord when seller is set,
// BillPartyRecord otherwise) as the element name. role is its role in the
// model.
func (w *writer) party(name string, p *invoice.Party, role string, seller bool) {
	ep := p.Estonia
	if ep == nil {
		ep = new(invoice.EstoniaParty)
	}
	w.start(name)
	var ids []invoice.Identifier
	glnDone := false
	for _, id := range p.IDs {
		if !glnDone && gln(id) {
			w.leafReq("GLN", id.ID)
			glnDone = true
			continue
		}
		ids = append(ids, id)
	}
	if seller {
		w.leaf("TransactionPartnerCode", ep.TransactionPartnerCode)
	} else {
		w.loseIf(ep.TransactionPartnerCode != "", "EXT "+role+".Estonia.TransactionPartnerCode")
	}
	w.leaf("UniqueCode", ep.UniqueCode)
	w.leafReq("Name", p.Name)
	w.leaf("DepId", ep.DepID)
	if seller {
		w.leafReq("RegNumber", p.LegalRegistration.ID)
	} else {
		w.leaf("RegNumber", p.LegalRegistration.ID)
	}
	if p.LegalRegistration.Scheme != "" {
		if t, ok := registrationTerms[role]; ok {
			w.lose(t)
		} else {
			w.lose("EXT " + role + ".LegalRegistration")
		}
	}
	w.leaf("VATRegNumber", p.VATID)
	w.contactData(p, ep, role)
	accounts := ep.Accounts
	switch {
	case len(accounts) > 0:
	case seller:
		accounts = w.otherAccounts()
	case role == "Buyer" && w.means().PayerIBAN != "":
		// The debited account (BT-91), as the binding of ITL maps it.
		a := w.means().PayerIBAN
		accounts = []invoice.EstoniaAccount{{Number: a}}
		if iban(a) {
			accounts[0].IBAN = a
		}
	}
	for _, a := range accounts {
		w.start("AccountInfo")
		w.leafReq("AccountNumber", a.Number)
		w.leaf("IBAN", a.IBAN)
		w.leaf("BIC", a.BIC)
		w.leaf("BankName", a.BankName)
		w.end("AccountInfo")
	}
	if p.TradingName != "" || p.Description != "" || len(ids) > 0 || !p.ElectronicAddress.IsZero() || p.TaxRegistrationID != "" {
		w.startExtension("Extension", "PartyEN")
		w.start("PartyEN")
		w.leaf("TradingName", p.TradingName)
		w.leaf("AdditionalLegalInfo", p.Description)
		for _, id := range ids {
			w.leafReq("PartyId", id.ID, "schemeId", id.Scheme)
		}
		if !p.ElectronicAddress.IsZero() {
			w.leafAttr("PartyElectronicAddress", p.ElectronicAddress.ID, "schemeId", p.ElectronicAddress.Scheme)
		}
		w.leaf("TaxRegId", p.TaxRegistrationID)
		w.end("PartyEN")
		w.endExtension("Extension")
	}
	w.end(name)
}

// otherAccounts returns the payment accounts of the credit transfers of the
// invoice after the first payment means, which go to the bank accounts of
// the seller.
func (w *writer) otherAccounts() []invoice.EstoniaAccount {
	var out []invoice.EstoniaAccount
	pms := w.inv.PaymentMeans
	for i := 1; i < len(pms); i++ {
		pm := &pms[i]
		if pm.PayeeIBAN == "" && pm.PayeeProprietaryID == "" {
			w.lose("BG-16")
			continue
		}
		out = append(out, invoice.EstoniaAccount{Number: or(pm.PayeeIBAN, pm.PayeeProprietaryID), IBAN: pm.PayeeIBAN, BIC: pm.PayeeBIC})
		w.loseIf(pm.PayeeAccountName != "", "BT-85")
		w.loseIf(pm.Information != "" || pm.TypeCode != pms[0].TypeCode, "BG-16")
	}
	return out
}

// contactData writes the contact data of a party (ContactData).
func (w *writer) contactData(p *invoice.Party, ep *invoice.EstoniaParty, role string) {
	ct := p.Contact
	if ct == nil {
		ct = new(invoice.Contact)
	}
	if *ct == (invoice.Contact{}) && p.Address.IsZero() && ep.ContactPersonCode == "" && ep.Fax == "" && ep.URL == "" &&
		ep.CountryName == "" && ep.LegalAddress == nil {
		return
	}
	w.loseIf(ct.PersonName != "" && ct.DepartmentName != "", "EXT "+role+".Contact.DepartmentName")
	w.start("ContactData")
	w.leaf("ContactName", or(ct.PersonName, ct.DepartmentName))
	w.leaf("ContactPersonCode", ep.ContactPersonCode)
	w.leaf("PhoneNumber", ct.Phone)
	w.leaf("FaxNumber", ep.Fax)
	w.leaf("URL", ep.URL)
	w.leaf("E-mailAddress", ct.Email)
	if a := ep.LegalAddress; a != nil {
		w.start("LegalAddress")
		w.leafReq("PostalAddress1", a.Line1)
		w.leaf("PostalAddress2", a.Line2)
		w.leafReq("City", a.City)
		w.leaf("PostalCode", a.PostCode)
		w.leaf("Country", a.Country)
		w.end("LegalAddress")
	}
	if a := &p.Address; !a.IsZero() || ep.CountryName != "" {
		w.start("MailAddress")
		w.leafReq("PostalAddress1", a.Line1)
		w.leaf("PostalAddress2", a.Line2)
		w.leafReq("City", a.City)
		w.leaf("PostalCode", a.PostCode)
		w.leaf("Country", ep.CountryName)
		if a.Line3 != "" || a.CountrySubdivision != "" || a.CountryCode != "" {
			w.startExtension("Extension", "MailAddressEN")
			w.start("MailAddressEN")
			w.leaf("PostalAddress3", a.Line3)
			w.leaf("CountrySubDivision", a.CountrySubdivision)
			w.leafReq("CountryCode", a.CountryCode)
			w.end("MailAddressEN")
			w.endExtension("Extension")
		}
		w.end("MailAddress")
	}
	w.end("ContactData")
}

// means returns the first payment means of the invoice, empty when it has
// none.
func (w *writer) means() *invoice.PaymentMeans {
	if len(w.inv.PaymentMeans) > 0 {
		return &w.inv.PaymentMeans[0]
	}
	return new(invoice.PaymentMeans)
}

// terms returns the first payment terms of the invoice, empty when it has
// none.
func (w *writer) terms() *invoice.PaymentTerms {
	if len(w.inv.PaymentTerms) > 0 {
		return &w.inv.PaymentTerms[0]
	}
	return new(invoice.PaymentTerms)
}

// information writes the invoice information (InvoiceInformation).
func (w *writer) information() {
	inv, et := w.inv, w.et
	w.start("InvoiceInformation")
	typ := typeOf(inv.TypeCode)
	if p := inv.PrecedingInvoices; typ == "CRE" && len(p) > 0 && p[0].ID != "" && len(p[0].ID) <= 20 {
		w.start("Type", "type", typ)
		w.leafReq("SourceInvoice", p[0].ID)
		w.end("Type")
	} else {
		w.leafReq("Type", "", "type", typ)
	}
	w.leaf("FactorContractNumber", et.FactorContractNumber)
	w.leaf("ContractNumber", inv.ContractReference)
	w.leafReq("DocumentName", or(et.DocumentName, documentName(inv.TypeCode)))
	w.leafReq("InvoiceNumber", inv.Number)
	w.leaf("InvoiceContentCode", inv.BuyerReference)
	w.leaf("InvoiceContentText", et.ContentText)
	ref := ""
	if numeric(inv.RemittanceInformation) {
		ref = inv.RemittanceInformation
	}
	w.leaf("PaymentReferenceNumber", or(et.PaymentReferenceNumber, ref))
	w.leaf("PaymentMethod", w.means().Information)
	w.dateReq("InvoiceDate", inv.IssueDate)
	t := w.terms()
	w.date("DueDate", t.DueDate)
	w.leaf("PaymentTerm", t.Description)
	if et.FineRatePerDay.IsSet() {
		w.amount("FineRatePerDay", et.FineRatePerDay)
	}
	if p := &inv.InvoicingPeriod; !p.IsZero() {
		w.start("Period")
		w.leaf("PeriodName", p.Description)
		w.date("StartDate", p.Start)
		w.date("EndDate", p.End)
		w.end("Period")
	}
	w.informationEN()
	if m := w.means(); m.TypeCode != "" || m.CardID != "" || m.CardholderName != "" || m.PayeeAccountName != "" {
		w.startExtension("Extension", "PaymentInfoEN")
		w.start("PaymentInfoEN")
		w.leafReq("PaymentMethodCode", m.TypeCode)
		if m.CardID != "" || m.CardholderName != "" {
			w.start("PaymentCardInfo")
			w.leafReq("PrimaryAccountNumber", m.CardID)
			w.leafReq("PaymentCardHolderName", m.CardholderName)
			w.end("PaymentCardInfo")
		}
		w.leaf("PaymentAccountName", m.PayeeAccountName)
		w.end("PaymentInfoEN")
		w.endExtension("Extension")
	}
	w.end("InvoiceInformation")
}

// informationEN writes the EN extension of the invoice information
// (InvoiceInformationEN), which carries the invoice type code (BT-3) and
// the specification identifier (BT-24) of every invoice.
func (w *writer) informationEN() {
	inv := w.inv
	w.startExtension("Extension", "InvoiceInformationEN")
	w.start("InvoiceInformationEN")
	w.leafReq("InvoiceTypeCode", inv.TypeCode)
	if !inv.TaxPointDate.IsZero() || inv.TaxPointDateCode != "" {
		w.start("VATPointDate")
		w.date("VATPointDate", inv.TaxPointDate)
		w.leaf("VATPointDateCode", taxPointTo2005(inv.TaxPointDateCode))
		w.end("VATPointDate")
	}
	w.leaf("ProjectRef", inv.ProjectReference)
	w.loseIf(inv.ProjectName != "" && inv.ProjectName != inv.ProjectReference, "EXT ProjectName")
	var tender, object bool
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		if d.TypeCode != "130" {
			continue
		}
		if object {
			w.lose("BT-18")
			continue
		}
		object = true
		w.leafReq("ObjectId", d.ID, "schemeId", d.ReferenceTypeCode)
	}
	w.leaf("PurchaseOrderRef", inv.PurchaseOrderReference)
	w.leaf("SalesOrderRef", inv.SalesOrderReference)
	w.leaf("ReceivingAdviceRef", inv.ReceivingAdviceReference)
	w.leaf("DespatchAdviceRef", inv.DespatchAdviceReference)
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		if d.TypeCode != "50" {
			continue
		}
		if tender {
			w.lose("BT-17")
			continue
		}
		tender = true
		w.leafReq("TenderRef", d.ID)
	}
	w.date("ActualDeliveryDate", inv.DeliveryDate)
	for i := range inv.PrecedingInvoices {
		d := &inv.PrecedingInvoices[i]
		w.start("PrecedingInvoice")
		w.leaf("Type", d.TypeCode)
		w.leafReq("Number", d.ID)
		w.date("Date", d.IssueDate)
		w.end("PrecedingInvoice")
		w.loseIf(d.LineID != "", "EXT PrecedingInvoices.LineID")
	}
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		if d.TypeCode == "50" || d.TypeCode == "130" {
			continue
		}
		w.start("AdditionalDocument")
		w.leaf("Type", d.TypeCode)
		w.leafReq("Number", d.ID)
		w.date("Date", d.IssueDate)
		w.leaf("Name", d.Description)
		w.leaf("URL", d.URI)
		if d.AttachmentFilename != "" || d.AttachmentMimeCode != "" || len(d.Attachment) > 0 {
			w.start("File")
			w.leafReq("Filename", d.AttachmentFilename)
			w.leafReq("FileMimeCode", d.AttachmentMimeCode)
			if len(d.Attachment) > 0 {
				w.leafReq("BinaryObject", base64.StdEncoding.EncodeToString(d.Attachment))
			}
			w.end("File")
		}
		w.end("AdditionalDocument")
		w.loseIf(d.ReferenceTypeCode != "", "EXT AdditionalDocuments.ReferenceTypeCode")
	}
	w.start("ProcessControl")
	w.leafReq("BusinessProcessType", inv.BusinessProcess)
	w.leafReq("SpecificationId", or(inv.SpecificationID, inv.Profile.URN()))
	w.end("ProcessControl")
	for i := range inv.Notes {
		n := &inv.Notes[i]
		w.start("InvoiceNote")
		w.leaf("SubjectCode", n.SubjectCode)
		w.leafReq("Note", n.Content)
		w.end("InvoiceNote")
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	w.end("InvoiceInformationEN")
	w.endExtension("Extension")
}

// needsEN reports whether the allowance or charge ac has data that its
// EN extension (AdditionEN) carries alone.
func needsEN(ac *invoice.AllowanceCharge) bool {
	return ac.ReasonCode != "" || ac.BaseAmount.IsSet() || ac.VATCategoryCode != "" || ac.VATRate.IsSet()
}

// addCode returns the attribute addCode of an allowance (DSC) or a charge
// (CHR).
func addCode(ac *invoice.AllowanceCharge) string {
	if ac.Charge {
		return "CHR"
	}
	return "DSC"
}

// addition writes an allowance or a charge (AdditionRecord).
func (w *writer) addition(ac *invoice.AllowanceCharge, term string) {
	w.start("Addition", "addCode", addCode(ac))
	w.leafReq("AddContent", ac.Reason)
	if ac.Percentage.IsSet() {
		w.leafReq("AddRate", ac.Percentage.StringFixed(2))
	}
	w.amount4("AddSum", ac.Amount, term)
	w.end("Addition")
}

// additionsEN writes the EN extensions of the allowances and charges acs
// (AdditionEN) in the records name, one each, when one of them needs it: a
// reader matches them by their order.
func (w *writer) additionsEN(acs []invoice.AllowanceCharge, name string) {
	need := false
	for i := range acs {
		need = need || needsEN(&acs[i])
	}
	if !need {
		return
	}
	for i := range acs {
		ac := &acs[i]
		w.startExtension(name, "AdditionEN")
		w.start("AdditionEN", "addCode", addCode(ac))
		w.leaf("AddContent", ac.Reason)
		w.leaf("AddContentCode", ac.ReasonCode)
		w.amount("AddBaseSum", ac.BaseAmount)
		if ac.Percentage.IsSet() {
			w.leafReq("AddRate", ac.Percentage.StringFixed(2))
		}
		w.amountReq("AddSum", ac.Amount)
		if ac.VATCategoryCode != "" || ac.VATRate.IsSet() {
			w.vat(ac.VATCategoryCode, ac.VATRate, invoice.Decimal{}, taxOf(ac.Amount, ac.VATRate), "", "")
		}
		w.end("AdditionEN")
		w.endExtension(name)
	}
}

// vat writes a VAT record (VATRecord) with its EN extension (VATEN): the
// taxable amount when it is set, the rate, the tax amount and the
// category, with the exemption reason of the VAT breakdown.
func (w *writer) vat(category string, r, taxable, tax invoice.Decimal, reasonCode, reason string) {
	w.start("VAT", "vatId", vatID(category))
	w.amount4("SumBeforeVAT", taxable, "BT-116")
	w.leafReq("VATRate", rate(r))
	w.amount4Req("VATSum", tax, "BT-117")
	if category != "" || reasonCode != "" || reason != "" {
		w.start("Reference", "extensionId", "VATEN")
		w.leafReq("InformationContent", descriptions["VATEN"])
		w.start("CustomContent")
		w.start("VATEN")
		w.leafReq("CategoryCode", category)
		w.leaf("ExemptionReasonCode", reasonCode)
		w.leaf("ExemptionReasonText", reason)
		w.end("VATEN")
		w.end("CustomContent")
		w.end("Reference")
	}
	w.end("VAT")
}

// sumGroup writes the totals of the invoice (InvoiceSumGroup).
func (w *writer) sumGroup() {
	inv := w.inv
	t := &inv.Totals
	w.start("InvoiceSumGroup")
	w.amount4("InvoiceSum", t.LineTotal, "BT-106")
	for i := range inv.AllowancesCharges {
		ac := &inv.AllowancesCharges[i]
		term := "BT-92"
		if ac.Charge {
			term = "BT-99"
		}
		w.addition(ac, term)
	}
	w.amount4("Rounding", t.RoundingAmount, "BT-114")
	for i := range inv.VATBreakdown {
		v := &inv.VATBreakdown[i]
		w.vat(v.CategoryCode, v.Rate, v.TaxableAmount, v.TaxAmount, v.ExemptionReasonCode, v.ExemptionReason)
	}
	w.amount("TotalVATSum", t.TaxTotal)
	w.amountReq("TotalSum", t.GrandTotal)
	w.amount("TotalToPay", t.DuePayable)
	w.leaf("Currency", inv.Currency)
	w.accounting(inv.BuyerAccountingReference)
	w.additionsEN(inv.AllowancesCharges, "Extension")
	if t.PaidAmount.IsSet() || t.AllowanceTotal.IsSet() || t.ChargeTotal.IsSet() || t.TaxBasisTotal.IsSet() || t.TaxTotalInTaxCurrency.IsSet() {
		w.startExtension("Extension", "InvoiceSumGroupEN")
		w.start("InvoiceSumGroupEN")
		w.amount("PrepaidAmount", t.PaidAmount)
		w.amount("AllowanceSum", t.AllowanceTotal)
		w.amount("ChargeSum", t.ChargeTotal)
		if t.TaxTotalInTaxCurrency.IsSet() || inv.TaxCurrency != "" {
			w.leafReq("InvoiceTotalVATSumInAccountingCurrency", fixed2(t.TaxTotalInTaxCurrency), "currency", inv.TaxCurrency)
		}
		w.amountReq("InvoiceTotalSumWithoutVAT", t.TaxBasisTotal)
		w.end("InvoiceSumGroupEN")
		w.endExtension("Extension")
	}
	w.end("InvoiceSumGroup")
}

// accounting writes the accounting record of the invoice or of a line
// whose general ledger account is the buyer accounting reference ref
// (BT-19, BT-133).
func (w *writer) accounting(ref string) {
	if ref == "" {
		return
	}
	w.start("Accounting")
	w.start("JournalEntry")
	w.leafReq("GeneralLedger", ref)
	w.end("JournalEntry")
	w.end("Accounting")
}

// items writes the lines (InvoiceItem), in a single item group.
func (w *writer) items() {
	w.start("InvoiceItem")
	w.start("InvoiceItemGroup")
	for i := range w.inv.Lines {
		w.item(&w.inv.Lines[i])
	}
	w.end("InvoiceItemGroup")
	w.end("InvoiceItem")
}

// item writes a line (ItemEntry).
func (w *writer) item(l *invoice.Line) {
	it := &l.Item
	w.start("ItemEntry")
	w.leaf("RowNo", l.ID)
	w.leaf("SellerProductId", it.SellerID)
	w.leaf("BuyerProductId", it.BuyerID)
	classes := it.Classifications
	if len(classes) > 0 && classes[0].ListID == "HS" && classes[0].ListVersionID == "" && len(classes[0].Code) <= 10 {
		w.leafReq("TaricCode", classes[0].Code)
		w.loseIf(classes[0].Name != "", "EXT Lines.Item.Classifications.Name")
		classes = classes[1:]
	}
	w.accounting(l.AccountingReference)
	w.leafReq("Description", it.Name)
	ean := it.GlobalID.Scheme == schemeGTIN && len(it.GlobalID.ID) <= 100
	if ean {
		w.leafReq("EAN", it.GlobalID.ID)
	}
	if l.Note != "" || it.Description != "" || !ean && !it.GlobalID.IsZero() || !l.ObjectIdentifier.IsZero() || len(classes) > 0 ||
		it.OriginCountry != "" || !l.Period.Start.IsZero() || !l.Period.End.IsZero() || l.PriceDiscount.IsSet() ||
		l.PriceBaseQuantity.IsSet() || l.PriceBaseQuantityUnit != "" || l.GrossPrice.IsSet() || l.OrderLineReference != "" {
		w.startExtension("ItemReserve", "ItemEntryEN")
		w.start("ItemEntryEN")
		w.leaf("InfoText", l.Note)
		w.leaf("ItemDetailedDescription", it.Description)
		if !ean && !it.GlobalID.IsZero() {
			w.leafReq("ItemAdditionalId", it.GlobalID.ID, "schemeId", it.GlobalID.Scheme)
		}
		if !l.ObjectIdentifier.IsZero() {
			w.leafReq("ObjectId", l.ObjectIdentifier.ID, "schemeId", l.ObjectIdentifier.Scheme)
		}
		for i := range classes {
			c := &classes[i]
			w.leafReq("ItemClassification", c.Code, "schemeId", c.ListID, "schemeVersionId", c.ListVersionID)
			w.loseIf(c.Name != "", "EXT Lines.Item.Classifications.Name")
		}
		w.leaf("ItemCountryOfOrigin", it.OriginCountry)
		if !l.Period.Start.IsZero() || !l.Period.End.IsZero() {
			w.start("Period")
			w.date("StartDate", l.Period.Start)
			w.date("EndDate", l.Period.End)
			w.end("Period")
		}
		w.start("ItemPriceInfo")
		w.amount4("ItemDiscountSum", l.PriceDiscount, "BT-147")
		if q := l.PriceBaseQuantity; q.IsSet() {
			r := q.Round(min(q.Scale(), 2))
			w.loseIf(!r.Equal(q), "BT-149")
			w.leafReq("ItemPriceBaseQuantity", r.String())
		}
		w.leaf("ItemPriceBaseQuantityUnit", l.PriceBaseQuantityUnit)
		w.amount4("ItemGrossPrice", l.GrossPrice, "BT-148")
		w.end("ItemPriceInfo")
		w.leaf("PurchaseOrderLineRef", l.OrderLineReference)
		w.end("ItemEntryEN")
		w.endExtension("ItemReserve")
	}
	w.additionsEN(l.AllowancesCharges, "ItemReserve")
	for i := range it.Attributes {
		a := &it.Attributes[i]
		w.start("ItemReserve", "extensionId", "AttributeEN")
		w.leaf("InformationName", a.Name)
		w.leafReq("InformationContent", a.Value)
		w.end("ItemReserve")
		w.loseIf(a.TypeCode != "", "EXT Lines.Item.Attributes.TypeCode")
	}
	if l.UnitCode != "" || l.Quantity.IsSet() || l.NetPrice.IsSet() {
		w.start("ItemDetailInfo")
		w.leaf("ItemUnit", l.UnitCode)
		w.amount4("ItemAmount", l.Quantity, "BT-129")
		w.amount4("ItemPrice", l.NetPrice, "BT-146")
		w.end("ItemDetailInfo")
	}
	charges := make([]*invoice.AllowanceCharge, len(l.AllowancesCharges))
	for i := range l.AllowancesCharges {
		charges[i] = &l.AllowancesCharges[i]
	}
	w.amount4("ItemSum", itemSum(l, charges), "BT-131")
	for _, ac := range charges {
		term := "BT-136"
		if ac.Charge {
			term = "BT-141"
		}
		w.addition(ac, term)
	}
	if l.VATCategoryCode != "" || l.VATRate.IsSet() || l.NetAmount.IsSet() {
		tax := taxOf(l.NetAmount, l.VATRate)
		if !tax.IsSet() {
			tax = invoice.NewDecimal(0, 2)
		}
		w.vat(l.VATCategoryCode, l.VATRate, l.NetAmount, tax, "", "")
		if l.NetAmount.IsSet() {
			w.amount4("ItemTotal", invoice.Sum(l.NetAmount, tax), "BT-131")
		}
	}
	w.end("ItemEntry")
	w.lineLosses(l)
}

// lineLosses records the data of the line l that e-arve cannot carry.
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

// payment writes the payment information (PaymentInfo).
func (w *writer) payment() {
	inv, et := w.inv, w.et
	m := w.means()
	w.start("PaymentInfo")
	w.leafReq("Currency", inv.Currency)
	switch ri := inv.RemittanceInformation; {
	case numeric(ri):
		w.leafReq("PaymentRefId", ri)
		w.leaf("PaymentDescription", et.PaymentDescription)
	case ri != "":
		w.leafReq("PaymentDescription", ri)
		w.loseIf(et.PaymentDescription != "", "EXT Estonia.PaymentDescription")
	default:
		w.leafReq("PaymentDescription", or(et.PaymentDescription, inv.Number))
	}
	w.leafReq("Payable", or(et.Payable, payable(inv)))
	w.date("PayDueDate", w.terms().DueDate)
	w.amountReq("PaymentTotalSum", inv.Totals.DuePayable)
	w.leafReq("PayerName", or(et.PayerName, inv.Buyer.Name))
	w.leafReq("PaymentId", or(et.PaymentID, inv.Number))
	w.leafReq("PayToAccount", or(m.PayeeIBAN, m.PayeeProprietaryID))
	w.leafReq("PayToName", or(et.PayToName, payToName(inv)))
	w.leaf("PayToBIC", m.PayeeBIC)
	w.leaf("DirectDebitPayeeContractNumber", inv.CreditorReferenceID)
	w.leaf("DirectDebitPayerNumber", w.terms().DirectDebitMandateID)
	w.end("PaymentInfo")
	w.loseIf(m.PayeeIBAN != "" && m.PayeeProprietaryID != "", "BT-84")
	w.loseIf(m.PayerIBAN != "" && inv.Buyer.Estonia != nil && len(inv.Buyer.Estonia.Accounts) > 0, "BT-91")
	w.loseIf(m.PayerAccountName != "" || m.PayerBIC != "", "EXT PaymentMeans.PayerAccountName")
	w.loseIf(m.ID != "", "EXT PaymentMeans[0].ID")
	for i := range inv.PaymentTerms {
		t := &inv.PaymentTerms[i]
		w.loseIf(i > 0 && !t.IsZero(), "EXT PaymentTerms")
		w.loseIf(t.PartialAmount.IsSet() || t.PaymentMeansID != "", "EXT PaymentTerms.PartialAmount")
	}
}

// unwritten records the EN 16931 data of the invoice that e-arve cannot
// carry.
func (w *writer) unwritten() {
	inv := w.inv
	for _, p := range []struct {
		role  string
		party *invoice.Party
	}{
		{"SalesAgent", inv.SalesAgent}, {"BuyerAgent", inv.BuyerAgent}, {"Invoicer", inv.Invoicer},
		{"ProductEndUser", inv.ProductEndUser}, {"UltimateShipTo", inv.UltimateShipTo}, {"ShipFrom", inv.ShipFrom},
	} {
		w.loseIf(!p.party.IsZero(), "EXT "+p.role)
	}
	w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	w.loseIf(inv.DeliveryTerms != nil, "EXT DeliveryTerms")
	w.loseIf(inv.DeliveryNote != nil, "EXT DeliveryNote")
	w.loseIf(len(inv.UltimateCustomerOrders) > 0, "EXT UltimateCustomerOrders")
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	w.loseIf(inv.CurrencyExchange != nil, "EXT CurrencyExchange")
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.Contains(e, "Estonia.") {
			w.lose(e)
		}
	}
}
