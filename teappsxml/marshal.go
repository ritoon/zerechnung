package teappsxml

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/invoice"
)

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that TEAPPSXML cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that TEAPPSXML cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-17",
	// "BG-24"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it, and the Finvoice data of the Finnish block
	// that TEAPPSXML does not share as "EXT Finland.<Field>".
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "teappsxml: TEAPPSXML cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="ISO-8859-1"?>` + "\n"

// Marshal writes inv as a TEAPPSXML 3.0 document that holds a single
// invoice, encoded in ISO-8859-1, the only character set of TEAPPSXML: the
// characters that ISO-8859-1 lacks are written as character references
// (&#…;). MarshalAll writes several invoices in a document.
//
// The elements are written in the order of the TEAPPSXML 3.0 schema, from
// the EN 16931 fields as the correlation table of Tieto gives them (see the
// documentation of the package) and from the national block (see
// invoice.Finland and invoice.FinlandTEAPPSXML), which gives the values
// that the EN 16931 fields do not: the TEAPPSXML type of the document is
// otherwise 01 for a credit note and 00 for the other type codes, the
// identifier of the batch the invoice number, its sender the electronic
// address of the seller (BT-34), its time the issue date at midnight.
//
// Mandatory elements are always written, empty when the invoice has no value
// for them, so that a validator reports the missing value; the account of
// the seller (BANKS), which the schema requires, is written empty when the
// invoice has none. Amounts are written with a decimal point, two to six
// decimals and their sign in the attribute SIGN, as the guide of Tieto
// asks; the amounts of the model are without VAT (attribute VAT EXCLUDED),
// but the amount due (BT-115) and the total with VAT (BT-112), and the VAT
// amounts have no attribute VAT. Amounts keep their sign: a credit note read
// from UBL or CII, whose amounts are positive, is written with positive
// amounts.
//
// The data that TEAPPSXML cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the supporting
// documents (BG-24) but the first tender (BT-17) and invoiced object
// (BT-18), a second card (BG-18) or debited account (BT-91), the means of
// payment of another code than the first one (BT-81), the data of the
// EXTENDED profile, the national blocks of other countries, the Finvoice
// data of the Finnish block that TEAPPSXML does not share (the Finvoice
// type code, the payment instruction but its identifier…), and every
// extension, whatever the syntax it was read from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("teappsxml: nil invoice")
	}
	return MarshalAll([]*invoice.Invoice{inv}, opts)
}

// MarshalAll writes invs as a TEAPPSXML 3.0 document (see Marshal): one
// batch (CONTENT_FRAME), whose data comes from the first invoice, that
// holds the invoices in their order. In strict mode, the batch data that
// the national block of another invoice gives (see
// invoice.FinlandTEAPPSXML), when it differs from that of the batch, is
// reported as lost; read back, the other invoices get the data of the
// batch in their national block.
func MarshalAll(invs []*invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if len(invs) == 0 {
		return nil, errors.New("teappsxml: no invoice")
	}
	for _, inv := range invs {
		if inv == nil {
			return nil, errors.New("teappsxml: nil invoice")
		}
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	w := writer{indent: o.Indent}
	w.b = make([]byte, 0, 6000*len(invs))
	w.b = append(w.b, xmlDeclaration+"<INVOICE_CENTER>"...)
	w.depth++
	f := frameOf(invs[0])
	w.frame(&f)
	w.start("INVOICES")
	for i, inv := range invs {
		w.set(inv)
		if i > 0 {
			// The batch data that another invoice gives, not the one it
			// would derive: its number, the address of its seller…
			tx := w.tx
			w.loseIf(tx.SenderID != "" && tx.SenderID != f.sender, "EXT Finland.TEAPPSXML.SenderID")
			w.loseIf(tx.BlockID != "" && tx.BlockID != f.blockID, "EXT Finland.TEAPPSXML.BlockID")
			w.loseIf(tx.TimeStamp != "" && tx.TimeStamp != f.stamp, "EXT Finland.TEAPPSXML.TimeStamp")
		}
		w.invoice()
	}
	w.end("INVOICES")
	w.end("CONTENT_FRAME")
	w.end("INVOICE_CENTER")
	if o.Indent {
		w.b = append(w.b, '\n')
	}
	if o.Strict && len(w.losses) > 0 {
		return nil, &LossError{Terms: w.losses}
	}
	return w.b, nil
}

// batch is the data of a batch (CONTENT_FRAME).
type batch struct {
	sender, intermediator, blockID, stamp string
}

// frameOf returns the data of the batch that holds inv.
func frameOf(inv *invoice.Invoice) batch {
	f := batch{sender: inv.Seller.ElectronicAddress.ID, blockID: inv.Number, stamp: timeStamp(inv.IssueDate)}
	if fi := inv.Finland; fi != nil {
		if fi.Message != nil {
			f.intermediator = fi.Message.FromIntermediator
		}
		if tx := fi.TEAPPSXML; tx != nil {
			f.sender = or(tx.SenderID, f.sender)
			f.blockID = or(tx.BlockID, f.blockID)
			f.stamp = or(tx.TimeStamp, f.stamp)
		}
	}
	return f
}

// writer appends XML, encoded in ISO-8859-1, to a byte slice.
type writer struct {
	b      []byte
	depth  int
	indent bool

	inv *invoice.Invoice
	fi  *invoice.Finland          // national block, never nil
	tx  *invoice.FinlandTEAPPSXML // TEAPPSXML data of the block, never nil

	losses []string
}

// set makes inv the invoice that the writer writes.
func (w *writer) set(inv *invoice.Invoice) {
	w.inv = inv
	w.fi = inv.Finland
	if w.fi == nil {
		w.fi = new(invoice.Finland)
	}
	w.tx = w.fi.TEAPPSXML
	if w.tx == nil {
		w.tx = new(invoice.FinlandTEAPPSXML)
	}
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

// start writes the start tag of an aggregate, with the attributes given as
// name and value pairs that have a value.
func (w *writer) start(name string, attrs ...string) {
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

// attrs writes the attributes given as name and value pairs that have a
// value, in an open start tag.
func (w *writer) attrs(attrs []string) {
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] == "" {
			continue
		}
		w.b = append(w.b, ' ')
		w.b = append(w.b, attrs[i]...)
		w.b = append(w.b, '=', '"')
		w.b = appendText(w.b, attrs[i+1], true)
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

// freeTexts writes a FREE_TEXT for each line of s, cut into pieces of 1024
// characters, the length that the schema admits.
func (w *writer) freeTexts(s string) {
	if s == "" {
		return
	}
	for line := range strings.SplitSeq(s, "\n") {
		for _, p := range split(line, 1024) {
			w.leafReq("FREE_TEXT", p)
		}
	}
}

// split cuts s into pieces of at most n characters.
func split(s string, n int) []string {
	var out []string
	for utf8.RuneCountInString(s) > n {
		i := 0
		for range n {
			_, size := utf8.DecodeRuneInString(s[i:])
			i += size
		}
		out = append(out, s[:i])
		s = s[i:]
	}
	return append(out, s)
}

// date writes the element name holding the DATE d when d is set.
func (w *writer) date(name string, d invoice.Date) {
	if !d.IsZero() {
		w.dateReq(name, d)
	}
}

// dateReq writes the element name holding the DATE d, whose parts are
// empty when d is not set.
func (w *writer) dateReq(name string, d invoice.Date) {
	w.start(name)
	w.dateElem(d)
	w.end(name)
}

// dateElem writes a DATE: DAY, MONTH, CENTURY and DECADE_AND_YEAR, of two
// digits each.
func (w *writer) dateElem(d invoice.Date) {
	s := d.Format102()
	if s == "" {
		s = "        "
	}
	w.start("DATE")
	w.leafReq("DAY", strings.TrimSpace(s[6:8]))
	w.leafReq("MONTH", strings.TrimSpace(s[4:6]))
	w.leafReq("CENTURY", strings.TrimSpace(s[0:2]))
	w.leafReq("DECADE_AND_YEAR", strings.TrimSpace(s[2:4]))
	w.end("DATE")
}

// amountText returns the absolute value of d with two to six decimals and
// its sign, + or -, or "" when d is not set; lost reports that the rounding
// to six decimals changed the value.
func amountText(d invoice.Decimal) (s, sign string, lost bool) {
	if !d.IsSet() {
		return "", "", false
	}
	r := d.Round(min(max(d.Scale(), 2), 6))
	sign = "+"
	if r.Sign() < 0 {
		sign = "-"
	}
	return r.Abs().String(), sign, !r.Equal(d)
}

// amount writes an AMOUNT, with its attributes SIGN and VAT (when vat is
// not empty); term is its business term, lost when the rounding changes it.
func (w *writer) amount(d invoice.Decimal, vat, term string) {
	s, sign, lost := amountText(d)
	w.loseIf(lost, term)
	w.leafReq("AMOUNT", s, "SIGN", sign, "VAT", vat)
}

// money writes the element of amounts name with a single AMOUNT when d is
// set (see amount).
func (w *writer) money(name string, d invoice.Decimal, vat, term string) {
	if !d.IsSet() {
		return
	}
	w.start(name)
	w.amount(d, vat, term)
	w.end(name)
}

// The values of the attribute VAT.
const (
	vatExcluded = "EXCLUDED"
	vatIncluded = "INCLUDED"
)

// percent returns a percentage or a rate with at most six decimals, or ""
// when d is not set; lost reports a rounding.
func percent(d invoice.Decimal) (s string, lost bool) {
	if !d.IsSet() {
		return "", false
	}
	r := d.Round(min(d.Scale(), 6))
	return r.String(), !r.Equal(d)
}

// percentage writes a percentage or a rate when d is set.
func (w *writer) percentage(name string, d invoice.Decimal, term string) {
	s, lost := percent(d)
	w.loseIf(lost, term)
	w.leaf(name, s)
}

// lose records a business term that TEAPPSXML cannot carry.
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

// or returns the first of values that is not empty.
func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// appendText appends s escaped as XML text (or an attribute value when
// attr is set) and encoded in ISO-8859-1: the characters that ISO-8859-1
// lacks are written as character references.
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
		case r == '\r', attr && (r == '\t' || r == '\n'):
			b = append(b, "&#"...)
			b = strconv.AppendInt(b, int64(r), 10)
			b = append(b, ';')
		case r < 0x20 && r != '\t' && r != '\n', r == utf8.RuneError && size == 1, r == 0xFFFE, r == 0xFFFF:
			b = append(b, "&#65533;"...)
		case r < 0x100:
			b = append(b, byte(r))
		default:
			b = append(b, "&#"...)
			b = strconv.AppendInt(b, int64(r), 10)
			b = append(b, ';')
		}
	}
	return b
}

// frame writes the start of the batch (CONTENT_FRAME) f, up to its
// invoices.
func (w *writer) frame(f *batch) {
	w.start("CONTENT_FRAME")
	w.leafReq("CF_CODE", "CF01")
	w.leafReq("NET_SERVICE_ID", f.sender)
	w.leaf("INTERMEDIATOR", f.intermediator)
	w.leafReq("BLOCK_ID", f.blockID)
	w.leafReq("TIMESTAMP", f.stamp)
	w.start("BLOCK_RULES")
	for _, name := range []string{"TRANSACTION_TYPE", "BLOCK_ACTION", "BLOCK_FORMAT", "FORMAT_VERSION", "CHARACTER_SET"} {
		w.leafReq(name, blockRules[name])
	}
	w.end("BLOCK_RULES")
}

// invoice writes the INVOICE of the current invoice and records the data
// that TEAPPSXML cannot carry.
func (w *writer) invoice() {
	inv := w.inv
	w.start("INVOICE")
	w.header()
	w.payee()
	w.receiver()
	w.deliveryParty()
	w.otherPartner(inv.Payee, "Payee", payeeType, payeeText)
	w.otherPartner(inv.SellerTaxRepresentative, "SellerTaxRepresentative", taxRepType, taxRepText)
	if len(inv.Lines) > 0 {
		w.start("ROWS")
		for i := range inv.Lines {
			w.row(&inv.Lines[i])
		}
		w.end("ROWS")
	}
	w.summary()
	w.end("INVOICE")
	w.payment()
	w.unwritten()
	for _, e := range inv.Unmodeled() {
		w.lose("EXT " + e)
	}
}

// dueDate returns the first payment due date (BT-9) of inv.
func dueDate(inv *invoice.Invoice) invoice.Date {
	for i := range inv.PaymentTerms {
		if d := inv.PaymentTerms[i].DueDate; !d.IsZero() {
			return d
		}
	}
	return invoice.Date{}
}

// header writes HEADER.
func (w *writer) header() {
	inv, fi := w.inv, w.fi
	w.start("HEADER")
	w.leafReq("INVOICE_ID", inv.Number)
	w.leafReq("INVOICE_TYPE", or(w.tx.InvoiceType, invoiceTypeOf(inv.TypeCode)), "UNTDID_CODE", inv.TypeCode)
	w.leaf("BUSINESS_PROCESS_TYPE", inv.BusinessProcess)
	w.leaf("SPECIFICATION_ID", inv.SpecificationID)
	w.leaf("SUBJECT", fi.InvoiceTypeText)
	if len(inv.PrecedingInvoices) > 0 {
		ref := &inv.PrecedingInvoices[0]
		w.leaf("CREDIT_INVOICE_NUMBER", ref.ID)
		w.date("CREDIT_INVOICE_DATE", ref.IssueDate)
	}
	w.dateReq("INVOICE_DATE", inv.IssueDate)
	due := dueDate(inv)
	w.date("DUE_DATE", due)
	switch {
	case !inv.TaxPointDate.IsZero():
		w.date("TAX_POINT_DATE", inv.TaxPointDate)
		w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	case inv.TaxPointDateCode != "":
		w.start("TAX_POINT_DATE")
		w.leafReq("DATE_CODE", taxPointCode(inv.TaxPointDateCode))
		w.end("TAX_POINT_DATE")
	}
	w.date("START_PERIOD", inv.InvoicingPeriod.Start)
	w.date("DELIVERY_DATE", inv.DeliveryDate)
	w.date("END_PERIOD", inv.InvoicingPeriod.End)
	w.loseIf(inv.InvoicingPeriod.Description != "", "EXT InvoicingPeriod.Description")
	w.leaf("NOTE_NUMBER", inv.DespatchAdviceReference)
	terms := ""
	for i := range inv.PaymentTerms {
		pt := &inv.PaymentTerms[i]
		if pt.Description != "" {
			if terms == "" {
				terms = pt.Description
			} else {
				w.lose("BT-20")
			}
		}
		w.loseIf(!pt.DueDate.IsZero() && pt.DueDate.Compare(due) != 0, "BT-9")
		w.loseIf(pt.PartialAmount.IsSet(), "EXT PaymentTerms.PartialAmount")
		w.loseIf(pt.PaymentMeansID != "", "EXT PaymentTerms.PaymentMeansID")
		w.loseIf(i > 0 && pt.DirectDebitMandateID != "", "BT-89")
	}
	w.leaf("TERMS_OF_PAYMENT", terms)
	if inv.Currency != "" {
		w.start("CURRENCY")
		w.leafReq("CODE", inv.Currency)
		w.end("CURRENCY")
	}
	w.leaf("PAYMENT_INSTRUCTION_IDENTIFIER", fi.Epi.InstructionID)
	if inv.PurchaseOrderReference != "" || inv.BuyerReference != "" {
		w.start("ORDER_INFORMATION", "ORDER_TYPE", "CO")
		w.leaf("ORDER_NUMBER", inv.PurchaseOrderReference)
		w.leaf("ORDER_REFERENCE", inv.BuyerReference)
		w.end("ORDER_INFORMATION")
	}
	if inv.SalesOrderReference != "" {
		w.start("ORDER_INFORMATION", "ORDER_TYPE", "VN")
		w.leaf("ORDER_NUMBER", inv.SalesOrderReference)
		w.end("ORDER_INFORMATION")
	}
	if inv.ContractReference != "" {
		w.start("CONTRACT_INFORMATION")
		w.leaf("CONTRACT_NUMBER", inv.ContractReference)
		w.end("CONTRACT_INFORMATION")
	}
	if inv.ProjectReference != "" || inv.ProjectName != "" {
		w.start("PROJECT_INFORMATION")
		w.leaf("PROJECT_NUMBER", inv.ProjectReference)
		w.leaf("PROJECT_TITLE", inv.ProjectName)
		w.end("PROJECT_INFORMATION")
	}
	var dest []invoice.Identifier
	if inv.ShipTo != nil {
		dest = inv.ShipTo.IDs
	}
	if len(dest) > 0 || inv.ReceivingAdviceReference != "" {
		w.start("TRANSPORT_INFORMATION")
		if len(dest) > 0 {
			w.leafReq("FINAL_DESTINATION", dest[0].ID, "SCHEME_ID", dest[0].Scheme)
			w.loseIf(len(dest) > 1, "BT-71")
		}
		w.leaf("TRANSPORT_NOTE", inv.ReceivingAdviceReference)
		w.end("TRANSPORT_INFORMATION")
	}
	if inv.BuyerAccountingReference != "" {
		w.start("PAYER_POSTING_GROUP_DEFAULTS")
		w.start("POSTING_DEFAULT")
		w.leafReq("ACCOUNT_REFERENCE", inv.BuyerAccountingReference)
		w.end("POSTING_DEFAULT")
		w.end("PAYER_POSTING_GROUP_DEFAULTS")
	}
	w.document("50", "OFFER_REFERENCE", "BT-17")
	w.document("130", "INVOICED_OBJECT", "BT-18")
	for i := range inv.Notes {
		if n := &inv.Notes[i]; headerInfo(n) {
			w.start("HEADER_INFO")
			w.leafReq("TITLE", "", "INFO_TYPE", n.SubjectCode)
			w.leaf("CONTENT", n.Content)
			w.end("HEADER_INFO")
		}
	}
	w.card()
	w.directDebit()
	for i := range inv.Notes {
		n := &inv.Notes[i]
		if !headerInfo(n) {
			w.freeTexts(n.Content)
			w.loseIf(n.SubjectCode != "", "BT-21")
		}
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	w.end("HEADER")
	for i := range inv.PrecedingInvoices {
		ref := &inv.PrecedingInvoices[i]
		w.loseIf(ref.TypeCode != "" || ref.LineID != "", "EXT PrecedingInvoices.TypeCode")
	}
}

// headerInfo reports whether the note n is written as a HEADER_INFO: a
// note with a subject code (BT-21) whose content fits in CONTENT, of 100
// characters. The others are written as FREE_TEXT, without subject code.
func headerInfo(n *invoice.Note) bool {
	return n.SubjectCode != "" && utf8.RuneCountInString(n.Content) <= 100
}

// document writes the first additional document of type code as the leaf
// name (OFFER_REFERENCE for a tender, INVOICED_OBJECT for an invoiced
// object), and records term as lost when there are several.
func (w *writer) document(code, name, term string) {
	n := 0
	for _, d := range w.inv.AdditionalDocuments {
		if d.TypeCode != code {
			continue
		}
		if n == 0 {
			scheme := ""
			if code == "130" {
				scheme = d.ReferenceTypeCode
			}
			w.leafReq(name, d.ID, "SCHEME_ID", scheme)
		}
		n++
	}
	w.loseIf(n > 1, term)
}

// card writes PAYMENT_CARD_INFORMATION (BG-18), from the first means of
// payment that has a card.
func (w *writer) card() {
	for i := range w.inv.PaymentMeans {
		if pm := &w.inv.PaymentMeans[i]; pm.CardID != "" || pm.CardholderName != "" {
			w.start("PAYMENT_CARD_INFORMATION")
			w.leafReq("PRIMARY_ACCOUNT_NUMBER", pm.CardID)
			w.leaf("PAYMENT_CARD_HOLDER", pm.CardholderName)
			w.end("PAYMENT_CARD_INFORMATION")
			return
		}
	}
}

// directDebit writes DIRECT_DEBIT_INFO (BG-19): the mandate of the first
// payment terms, the creditor identifier and the debited account of the
// first means of payment that has one.
func (w *writer) directDebit() {
	inv := w.inv
	mandate, debited := "", ""
	if len(inv.PaymentTerms) > 0 {
		mandate = inv.PaymentTerms[0].DirectDebitMandateID
	}
	for i := range inv.PaymentMeans {
		if pm := &inv.PaymentMeans[i]; pm.PayerIBAN != "" {
			debited = pm.PayerIBAN
			break
		}
	}
	if mandate == "" && inv.CreditorReferenceID == "" && debited == "" {
		return
	}
	w.start("DIRECT_DEBIT_INFO")
	w.leaf("MANDATE_REFERENCE", mandate)
	w.leaf("CREDITOR_ID", inv.CreditorReferenceID)
	if debited != "" {
		w.start("DEBITED_ACCOUNT")
		w.leafReq("IBAN_ACCOUNT_NUMBER", debited)
		w.end("DEBITED_ACCOUNT")
	}
	w.end("DIRECT_DEBIT_INFO")
}

// partyLosses records the fields of p, whose role in the model is role,
// that are set and that the elements of TEAPPSXML written for the role do
// not carry: those that written does not name.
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
		{"ElectronicAddress", !p.ElectronicAddress.IsZero()},
		{"VATID", p.VATID != ""},
		{"TaxRegistrationID", p.TaxRegistrationID != ""},
	} {
		if f.set && !slices.Contains(written, f.name) {
			// Every field of EN 16931 that the role has is written.
			w.lose("EXT " + role + "." + f.name)
		}
	}
}

// customer writes the CUSTOMER_INFORMATION of the party p with the fields
// that f selects, and returns the names of the fields of the model that it
// wrote.
func (w *writer) customer(p *invoice.Party, f partyFields) []string {
	written := []string{"Name"}
	w.start("CUSTOMER_INFORMATION")
	w.leafReq("CUSTOMER_NAME", p.Name)
	if f.address {
		written = append(written, "Address")
		if a := &p.Address; !a.IsZero() {
			w.start("ADDRESS")
			w.leaf("STREET_ADDRESS1", a.Line1)
			w.leaf("STREET_ADDRESS2", a.Line2)
			w.leaf("STREET_ADDRESS3", a.Line3)
			w.leaf("SUBDIVISION", a.CountrySubdivision)
			w.leaf("POSTAL_CODE", a.PostCode)
			w.leaf("POST_OFFICE", a.City)
			w.leaf("COUNTRY_CODE", a.CountryCode)
			w.end("ADDRESS")
		}
	}
	if f.trading {
		w.leaf("TRADING_NAME", p.TradingName)
		written = append(written, "TradingName")
	}
	if f.vat {
		w.leaf("VAT_NUMBER", p.VATID)
		written = append(written, "VATID")
	}
	if f.legal {
		w.leaf("ORGANIZATION_NUMBER", p.LegalRegistration.ID, "SCHEME_ID", p.LegalRegistration.Scheme)
		written = append(written, "LegalRegistration")
	}
	if f.ids {
		for _, id := range p.IDs {
			w.leafReq("PARTY_IDENTIFICATION_ID", id.ID, "SCHEME_ID", id.Scheme)
		}
		written = append(written, "IDs")
	}
	if f.contact {
		written = append(written, "Contact")
		if c := p.Contact; c != nil && *c != (invoice.Contact{}) {
			w.start("CONTACT_INFORMATION")
			w.leaf("CONTACT_PERSON", c.PersonName)
			w.leaf("DEPARTMENT", c.DepartmentName)
			w.leaf("TELEPHONE_NUMBER", c.Phone)
			w.leaf("E-MAIL_ADDRESS", c.Email)
			w.end("CONTACT_INFORMATION")
		}
	}
	w.end("CUSTOMER_INFORMATION")
	return written
}

// eAddress writes the e-invoice address of a party (BT-34, BT-49), with
// the operator of the party, and returns the names of the fields of the
// model that it wrote.
func (w *writer) eAddress(p *invoice.Party, intermediator string) {
	w.leaf("NET_SERVICE_ID", p.ElectronicAddress.ID)
	w.leaf("INTERMEDIATOR", intermediator)
	if p.ElectronicAddress.Scheme != "" {
		w.leafReq("EADDRESS_SCHEME_ID", schemeEAS)
		w.leafReq("EADDRESS_SCHEME_ID_CODE", p.ElectronicAddress.Scheme)
	}
}

// payee writes PAYEE: the seller (BG-4), its accounts (BG-17), its
// e-invoice address (BT-34) and the payment instructions (BG-16).
func (w *writer) payee() {
	inv := w.inv
	p := &inv.Seller
	w.start("PAYEE")
	written := w.customer(p, sellerFields)
	banks := 0
	for i := range inv.PaymentMeans {
		pm := &inv.PaymentMeans[i]
		if pm.PayeeIBAN == "" && pm.PayeeProprietaryID == "" && pm.PayeeBIC == "" && pm.PayeeAccountName == "" {
			continue
		}
		w.start("BANKS")
		w.leaf("BANK_NAME", pm.PayeeAccountName)
		w.leaf("BANK_ACCOUNT_NUMBER", pm.PayeeProprietaryID)
		w.leaf("SWIFT_CODE", pm.PayeeBIC)
		w.leaf("IBAN_ACCOUNT_NUMBER", pm.PayeeIBAN)
		w.end("BANKS")
		banks++
	}
	if banks == 0 {
		w.leafReq("BANKS", "")
	}
	from := ""
	if m := w.fi.Message; m != nil {
		from = m.FromIntermediator
	}
	w.eAddress(p, from)
	w.leaf("PRELIMINARY_TAX_REGISTERED", p.TaxRegistrationID)
	w.leaf("ADDITIONAL_LEGAL_INFO", p.Description)
	var first invoice.PaymentMeans
	if len(inv.PaymentMeans) > 0 {
		first = inv.PaymentMeans[0]
	}
	if first.TypeCode != "" || first.Information != "" {
		w.leafReq("PAYMENT_MEANS", first.Information, "PAYMENT_MEANS_CODE", first.TypeCode)
	}
	if ref := inv.RemittanceInformation; ref != "" {
		w.start("DETAILS_OF_PAYMENT")
		if strings.HasPrefix(ref, "RF") {
			w.leafReq("IPI_REFERENCE", ref)
		} else {
			w.leafReq("FI_PAYMENT_REFERENCE", ref)
		}
		w.end("DETAILS_OF_PAYMENT")
	}
	w.end("PAYEE")
	w.partyLosses(p, "Seller", append(written, "ElectronicAddress", "TaxRegistrationID", "Description")...)
}

// receiver writes RECEIVER: the buyer (BG-7) and its e-invoice address
// (BT-49).
func (w *writer) receiver() {
	p := &w.inv.Buyer
	w.start("RECEIVER")
	written := w.customer(p, buyerFields)
	to := ""
	if m := w.fi.Message; m != nil {
		to = m.ToIntermediator
	}
	w.eAddress(p, to)
	w.end("RECEIVER")
	w.partyLosses(p, "Buyer", append(written, "ElectronicAddress")...)
}

// deliveryParty writes DELIVERY_PARTY (BG-13): the name (BT-70) and the
// address (BG-15) of the deliver-to party. Its location identifier (BT-71)
// is written in TRANSPORT_INFORMATION.
func (w *writer) deliveryParty() {
	p := w.inv.ShipTo
	if p == nil {
		return
	}
	written := []string{"IDs"}
	if p.Name != "" || !p.Address.IsZero() {
		w.start("DELIVERY_PARTY")
		written = append(written, w.customer(p, deliveryFields)...)
		w.end("DELIVERY_PARTY")
	}
	w.partyLosses(p, "ShipTo", written...)
}

// otherPartner writes the payee (BG-10) or the seller tax representative
// (BG-11) as an OTHER_PARTNER of the type that the correlation table gives
// it.
func (w *writer) otherPartner(p *invoice.Party, role, typ, text string) {
	if p.IsZero() {
		return
	}
	f := taxRepFields
	if role == "Payee" {
		f = payeeFields
	}
	w.start("OTHER_PARTNER", "PARTNER_TYPE", typ, "PARTNER_TEXT", text)
	written := w.customer(p, f)
	w.end("OTHER_PARTNER")
	w.partyLosses(p, role, written...)
}

// row writes a ROW (BG-25).
func (w *writer) row(l *invoice.Line) {
	it := &l.Item
	w.start("ROW")
	w.leaf("ROW_NUMBER", l.ID)
	if it.SellerID != "" || it.Name != "" || !it.GlobalID.IsZero() || len(it.Classifications) > 0 || it.Description != "" || len(it.Attributes) > 0 {
		w.start("ARTICLE")
		w.leaf("ARTICLE_ID", it.SellerID)
		w.leaf("ARTICLE_NAME", it.Name)
		if !it.GlobalID.IsZero() {
			w.leafReq("EAN_CODE", it.GlobalID.ID, "SCHEME_ID", it.GlobalID.Scheme)
		}
		for i := range it.Classifications {
			c := &it.Classifications[i]
			w.leafReq("PRODUCT_GROUP", c.Code, "SCHEME_ID", c.ListID, "SCHEME_VERSION", c.ListVersionID)
			w.loseIf(c.Name != "", "EXT Lines.Item.Classifications.Name")
		}
		w.freeTexts(it.Description)
		if len(it.Attributes) > 0 {
			w.start("ARTICLE_DESCRIPTIONS")
			for i := range it.Attributes {
				a := &it.Attributes[i]
				w.start("ARTICLE_DESCRIPTION")
				if a.Name != "" || a.TypeCode != "" {
					w.leafReq("DESCRIPTION_TYPE", a.Name, "DESCRIPTION_ID", a.TypeCode)
				}
				w.leaf("DESCRIPTION_VALUE", a.Value)
				w.end("ARTICLE_DESCRIPTION")
			}
			w.end("ARTICLE_DESCRIPTIONS")
		}
		w.end("ARTICLE")
	}
	w.date("START_PERIOD", l.Period.Start)
	w.date("END_PERIOD", l.Period.End)
	if l.Quantity.IsSet() {
		r := l.Quantity.Round(min(l.Quantity.Scale(), 5))
		w.loseIf(!r.Equal(l.Quantity), "BT-129")
		sign := "+"
		if r.Sign() < 0 {
			sign = "-"
		}
		w.start("QUANTITY")
		w.leafReq("CHARGED", r.Abs().String(), "SIGN", sign, "Q_UNIT_UNECE_CODE", l.UnitCode)
		w.end("QUANTITY")
	} else {
		w.loseIf(l.UnitCode != "", "BT-130")
	}
	if !l.ObjectIdentifier.IsZero() {
		w.leafReq("INVOICED_OBJECT", l.ObjectIdentifier.ID, "SCHEME_ID", l.ObjectIdentifier.Scheme)
	}
	if l.OrderLineReference != "" {
		w.start("ORDER_INFORMATION", "ORDER_TYPE", "CO")
		w.leafReq("ORDER_POSITION", l.OrderLineReference)
		w.end("ORDER_INFORMATION")
	}
	// The base quantity (BT-149) and its unit (BT-150) are attributes of
	// PRICE_PER_UNIT, the gross price (BT-148): a line without gross price
	// gives its net price there when it has them.
	price := l.GrossPrice
	unit := l.PriceBaseQuantityUnit
	if unit == "" && !l.PriceBaseQuantity.IsSet() {
		unit = l.UnitCode // the price is per the unit of the quantity
	}
	if !price.IsSet() && (l.PriceBaseQuantity.IsSet() || l.PriceBaseQuantityUnit != "") {
		price = l.NetPrice
	}
	if price.IsSet() {
		qty := ""
		if l.PriceBaseQuantity.IsSet() {
			qty = l.PriceBaseQuantity.String()
		}
		w.start("PRICE_PER_UNIT", "PR_UNIT_UNECE_CODE", unit, "PR_QTY", qty)
		w.amount(price, vatExcluded, "BT-148")
		w.end("PRICE_PER_UNIT")
	} else {
		w.loseIf(l.PriceBaseQuantity.IsSet(), "BT-149")
		w.loseIf(l.PriceBaseQuantityUnit != "", "BT-150")
	}
	w.money("DISCOUNT_FROM_PRICE_PER_UNIT", l.PriceDiscount, vatExcluded, "BT-147")
	w.money("PRICE_PER_UNIT_NET", l.NetPrice, vatExcluded, "BT-146")
	for i := range l.AllowancesCharges {
		if ac := &l.AllowancesCharges[i]; !ac.Charge {
			w.charge(ac, "DISCOUNT", false)
		}
	}
	for i := range l.AllowancesCharges {
		if ac := &l.AllowancesCharges[i]; ac.Charge {
			w.charge(ac, "ROW_CHARGE", false)
		}
	}
	w.money("ROW_TOTAL", l.NetAmount, vatExcluded, "BT-131")
	w.vat(l.VATCategoryCode, l.VATRate, "BT-152")
	if it.OriginCountry != "" {
		w.start("CN")
		w.leafReq("COUNTRY_OF_ORIGIN_CODE", it.OriginCountry)
		w.end("CN")
	}
	w.leaf("RECEIVER_PRODUCT_CODE", it.BuyerID)
	if l.AccountingReference != "" {
		w.start("DEFAULT_ROW_POSTING")
		w.leafReq("ACCOUNT_REFERENCE", l.AccountingReference)
		w.end("DEFAULT_ROW_POSTING")
	}
	w.freeTexts(l.Note)
	w.end("ROW")
	w.lineLosses(l)
}

// vat writes a VAT, with the category in its attribute VAT_TYPE and the
// rate, when one of them is set.
func (w *writer) vat(category string, rate invoice.Decimal, term string) {
	if category == "" && !rate.IsSet() {
		return
	}
	w.start("VAT", "VAT_TYPE", category)
	w.percentage("RATE", rate, term)
	w.end("VAT")
}

// charge writes an allowance (DISCOUNT) or a charge (CHARGES, ROW_CHARGE)
// of the document or of a line, whose VAT category and rate are written
// when doc is set (those of a line have none).
func (w *writer) charge(ac *invoice.AllowanceCharge, name string, doc bool) {
	prefix := "DISCOUNT"
	if ac.Charge {
		prefix = "CHARGE"
	}
	terms := [...]string{"BT-92", "BT-93", "BT-94", "BT-96"}
	switch {
	case doc && ac.Charge:
		terms = [...]string{"BT-99", "BT-100", "BT-101", "BT-103"}
	case !doc && ac.Charge:
		terms = [...]string{"BT-141", "BT-142", "BT-143", ""}
	case !doc:
		terms = [...]string{"BT-136", "BT-137", "BT-138", ""}
	}
	w.start(name, "TYPE", ac.ReasonCode)
	w.leaf(prefix+"_NAME", ac.Reason)
	w.percentage("PER_CENT", ac.Percentage, terms[2])
	w.money(prefix+"_FROM_AMOUNT", ac.BaseAmount, vatExcluded, terms[1])
	if ac.Charge && !doc {
		// CHARGE_AMOUNT is mandatory in ROW_CHARGE.
		w.start("CHARGE_AMOUNT")
		w.amount(ac.Amount, vatExcluded, terms[0])
		w.end("CHARGE_AMOUNT")
	} else {
		w.money(prefix+"_AMOUNT", ac.Amount, vatExcluded, terms[0])
	}
	if doc {
		w.vat(ac.VATCategoryCode, ac.VATRate, terms[3])
	} else {
		w.loseIf(ac.VATCategoryCode != "" || ac.VATRate.IsSet(), "EXT Lines.AllowancesCharges.VATCategoryCode")
	}
	w.end(name)
}

// lineLosses records the data of the line l that TEAPPSXML cannot carry.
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

// summary writes SUMMARY.
func (w *writer) summary() {
	inv, t := w.inv, &w.inv.Totals
	w.start("SUMMARY")
	w.money("ROWS_TOTAL", t.LineTotal, vatExcluded, "BT-106")
	payable := t.DuePayable
	if !payable.IsSet() {
		payable = t.GrandTotal
	}
	w.start("INVOICE_TOTAL")
	if t.TaxBasisTotal.IsSet() {
		w.amount(t.TaxBasisTotal, vatExcluded, "BT-109")
	}
	if payable.IsSet() || !t.TaxBasisTotal.IsSet() {
		w.amount(payable, vatIncluded, "BT-115")
	}
	w.end("INVOICE_TOTAL")
	for i := range inv.VATBreakdown {
		v := &inv.VATBreakdown[i]
		w.start("VAT_SUMMARY", "VAT_TYPE", v.CategoryCode)
		w.percentage("RATE", v.Rate, "BT-119")
		w.money("ACCORDING", v.TaxableAmount, vatExcluded, "BT-116")
		w.money("VAT_RATE_TOTAL", v.TaxAmount, "", "BT-117")
		w.leaf("VAT_DESCRIPTION", v.ExemptionReason)
		w.leaf("EXEMPTION_REASON_CODE", v.ExemptionReasonCode)
		w.end("VAT_SUMMARY")
	}
	w.money("VAT_TOTAL", t.TaxTotal, "", "BT-110")
	if t.RoundingAmount.IsSet() {
		r := t.RoundingAmount.Round(2)
		w.loseIf(!r.Equal(t.RoundingAmount), "BT-114")
		w.leafReq("ROUNDINGS", r.StringFixed(2))
	}
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; !ac.Charge {
			w.charge(ac, "DISCOUNT", true)
		}
	}
	w.money("DISCOUNTS_TOTAL", t.AllowanceTotal, vatExcluded, "BT-107")
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; ac.Charge {
			w.charge(ac, "CHARGES", true)
		}
	}
	w.money("CHARGES_TOTAL", t.ChargeTotal, vatExcluded, "BT-108")
	for i := 1; i < len(inv.PrecedingInvoices); i++ {
		ref := &inv.PrecedingInvoices[i]
		w.start("PRECEDING_INVOICE_INFORMATION")
		w.leafReq("PRECEDING_INVOICE_ID", ref.ID)
		w.date("PRECEDING_INVOICE_DATE", ref.IssueDate)
		w.end("PRECEDING_INVOICE_INFORMATION")
	}
	// The total before the advance payments and the rounding (BT-112),
	// when it is not the amount due.
	if t.GrandTotal.IsSet() && (t.PaidAmount.IsSet() || t.RoundingAmount.IsSet() || !t.GrandTotal.Equal(payable)) {
		w.start("INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT")
		if t.TaxBasisTotal.IsSet() {
			w.amount(t.TaxBasisTotal, vatExcluded, "BT-109")
		}
		w.amount(t.GrandTotal, vatIncluded, "BT-112")
		w.end("INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT")
	}
	w.money("ADVANCE_PAYMENT", t.PaidAmount, vatIncluded, "BT-113")
	if t.TaxTotalInTaxCurrency.IsSet() {
		w.start("VAT_TOTAL_IN_OTHER_CURRENCY")
		w.amount(t.TaxTotalInTaxCurrency, "", "BT-111")
		w.start("CURRENCY")
		w.leafReq("CODE", inv.TaxCurrency)
		w.end("CURRENCY")
		w.end("VAT_TOTAL_IN_OTHER_CURRENCY")
	} else {
		w.loseIf(inv.TaxCurrency != "", "BT-6")
	}
	w.end("SUMMARY")
}

// payment records the data of the means of payment that TEAPPSXML cannot
// carry.
func (w *writer) payment() {
	inv := w.inv
	card, debited := false, false
	for i := range inv.PaymentMeans {
		pm := &inv.PaymentMeans[i]
		if pm.CardID != "" || pm.CardholderName != "" {
			w.loseIf(card, "BG-18")
			card = true
		}
		if pm.PayerIBAN != "" {
			w.loseIf(debited, "BT-91")
			debited = true
		}
		w.loseIf(pm.PayerAccountName != "" || pm.PayerBIC != "", "EXT PaymentMeans.PayerAccountName")
		w.loseIf(pm.ID != "", "EXT PaymentMeans.ID")
		w.loseIf(i > 0 && pm.TypeCode != inv.PaymentMeans[0].TypeCode, "BT-81")
		w.loseIf(i > 0 && pm.Information != "" && pm.Information != inv.PaymentMeans[0].Information, "BT-82")
	}
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		w.loseIf(d.TypeCode != "50" && d.TypeCode != "130", "BG-24")
		w.loseIf((d.TypeCode == "50" || d.TypeCode == "130") && (d.Description != "" || d.URI != "" || len(d.Attachment) > 0 ||
			!d.IssueDate.IsZero() || d.TypeCode == "50" && d.ReferenceTypeCode != ""), "BG-24")
	}
}

// finlandTerms gives the Finvoice data of the Finnish block that TEAPPSXML
// does not share.
func finlandLosses(fi *invoice.Finland) []string {
	var out []string
	if fi.InvoiceTypeCode != "" {
		out = append(out, "EXT Finland.InvoiceTypeCode")
	}
	if fi.Cancel {
		out = append(out, "EXT Finland.Cancel")
	}
	if m := fi.Message; m != nil {
		for _, f := range []struct{ v, term string }{
			{m.ID, "EXT Finland.Message.ID"}, {m.TimeStamp, "EXT Finland.Message.TimeStamp"},
			{m.RefToMessageID, "EXT Finland.Message.RefToMessageID"},
		} {
			if f.v != "" {
				out = append(out, f.term)
			}
		}
	}
	epi := fi.Epi
	epi.InstructionID = ""
	v := reflect.ValueOf(epi)
	for i := range v.NumField() {
		if !v.Field(i).IsZero() {
			out = append(out, "EXT Finland.Epi."+v.Type().Field(i).Name)
		}
	}
	return out
}

// unwritten records the data of the invoice that TEAPPSXML cannot carry.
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
	w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	// The national blocks of other countries, and the Finvoice data of the
	// Finnish block.
	for _, e := range inv.NationalData() {
		if !strings.HasPrefix(e, "EXT Finland.") {
			w.lose(e)
		}
	}
	if inv.Finland != nil {
		for _, e := range finlandLosses(inv.Finland) {
			w.lose(e)
		}
	}
}
