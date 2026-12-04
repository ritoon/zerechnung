package eslog

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/invoice"
)

// SchemaVersion is the version of e-SLOG whose schema the package compiles,
// and that Marshal writes.
const SchemaVersion = "2.0"

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
	// Strict makes Marshal fail with a *LossError when the invoice holds data
	// that e-SLOG 2.0 cannot carry. Without Strict such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that e-SLOG 2.0 cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-29", "BG-24"…,
	// "EXT <Field>" for the data of the model outside EN 16931 and
	// "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "eslog: e-SLOG 2.0 cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Marshal writes inv as an e-SLOG 2.0 invoice: a message M_INVOIC of type
// INVOIC D 01B UN, whose reference is the invoice number cut to 14
// characters unless the national block gives another one, with the
// attribute Id="data" on which a detached signature can be made.
//
// The elements are written in the order of the schema. The values that EN
// 16931 carries are written where annex A of part 2 of the documentation of
// e-SLOG 2.0 puts them, as the documentation of the package describes it,
// and the national extensions from the national block of the invoice (see
// invoice.Slovenia). The free texts are written in lines of at most 512
// characters, at most 5 per segment (C_C108): a text is cut at its newlines
// and its lines longer than 512 characters into several, its empty lines
// are not written; the name and the description of an item in two parts of
// at most 256 characters (C_C273). The remittance information (BT-83) goes
// to the reference PQ when it has at most 70 characters, to the free text
// PMD otherwise. A note without subject code is written with the subject
// GEN. The exemption reasons of the VAT breakdowns (BT-120, BT-121) are
// written, in their order, as free texts AGM, which Parse gives back to the
// breakdowns whose category is not S, in their order. Amounts, quantities
// and rates are written as the invoice gives them, with at most six
// decimals.
//
// The data that e-SLOG 2.0 cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the party
// identifiers after the first one (BT-29, BT-46, BT-60, BT-71), the
// additional supporting documents (BG-24), the subject codes of the notes
// that e-SLOG gives another meaning (AAB, REG, DOC, AAT, AGM, PMD, TXD, PAI,
// ALQ: the note is written with the subject GEN), the payment means after
// the first one when they are not further payment accounts of the seller
// (BG-16), the scheme version of the item classifications (BT-158-2), the
// charges collected on behalf of a third party (BG-34), the data of the
// EXTENDED profile, the national blocks of other countries, and every
// extension, whatever the syntax it was read from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("eslog: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	w := writer{indent: o.Indent, inv: inv, sl: inv.Slovenia}
	if w.sl == nil {
		w.sl = &invoice.Slovenia{}
	}
	w.b = make([]byte, 0, 8000+2000*len(inv.Lines))
	w.b = append(w.b, xmlDeclaration...)
	w.start("Invoice", "xmlns", Namespace)
	w.start("M_INVOIC", "Id", "data")
	w.header()
	w.dates()
	w.texts()
	w.references()
	w.parties()
	w.currencies()
	w.paymentTerms()
	for i := range inv.AllowancesCharges {
		w.charge(&inv.AllowancesCharges[i], "G_SG16", "G_SG19", "G_SG20", true)
	}
	for i := range inv.Lines {
		w.line(&inv.Lines[i])
	}
	w.start("S_UNS")
	w.leafReq("D_0081", "D")
	w.end("S_UNS")
	w.totals()
	w.taxes()
	w.end("M_INVOIC")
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
	b      []byte
	depth  int
	indent bool
	open   int // length of b after the last start tag

	inv *invoice.Invoice
	sl  *invoice.Slovenia // national block of the invoice, never nil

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
// name and value pairs.
func (w *writer) start(name string, attrs ...string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	for i := 0; i+1 < len(attrs); i += 2 {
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

// comp writes the composite name with the leaves given as name and value
// pairs that have a value, or nothing when none has one.
func (w *writer) comp(name string, leaves ...string) {
	empty := true
	for i := 1; i < len(leaves); i += 2 {
		empty = empty && leaves[i] == ""
	}
	if empty {
		return
	}
	w.start(name)
	for i := 0; i+1 < len(leaves); i += 2 {
		w.leaf(leaves[i], leaves[i+1])
	}
	w.end(name)
}

// num returns d with at most six decimals (the decimal types of e-SLOG),
// "" when it is not set; term is lost when the rounding changes it.
func (w *writer) num(d invoice.Decimal, term string) string {
	if !d.IsSet() {
		return ""
	}
	r := d.Round(min(d.Scale(), 6))
	w.loseIf(!r.Equal(d), term)
	return r.String()
}

// date returns d as an xs:date, "" when it is not set.
func date(d invoice.Date) string {
	if d.IsZero() {
		return ""
	}
	return d.String()
}

// dtm writes a date (S_DTM) whose qualifier is q, when d is set.
func (w *writer) dtm(q string, d invoice.Date) {
	if !d.IsZero() {
		w.start("S_DTM")
		w.comp("C_C507", "D_2005", q, "D_2380", d.String())
		w.end("S_DTM")
	}
}

// moa writes an amount (S_MOA) whose qualifier is q, when d is set.
func (w *writer) moa(q string, d invoice.Decimal, term string) {
	if d.IsSet() {
		w.start("S_MOA")
		w.comp("C_C516", "D_5025", q, "D_5004", w.num(d, term))
		w.end("S_MOA")
	}
}

// moaGroup writes an amount in its own group (G_SG20, G_SG27…).
func (w *writer) moaGroup(group, q string, d invoice.Decimal, term string) {
	if d.IsSet() {
		w.start(group)
		w.moa(q, d, term)
		w.end(group)
	}
}

// rff writes a reference (S_RFF) in its own group (G_SG1, G_SG3, G_SG30),
// when id is not empty.
func (w *writer) rff(group, q, id string) {
	if id != "" {
		w.start(group)
		w.start("S_RFF")
		w.comp("C_C506", "D_1153", q, "D_1154", id)
		w.end("S_RFF")
		w.end(group)
	}
}

// lose records a business term that e-SLOG cannot carry.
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

// cut returns the first n characters of s.
func cut(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// textSize is the size of a line of a free text (D_4440).
const textSize = 512

// textLines splits text into the lines of a free text: lines of at most
// textSize characters, cut at the newlines of text and, for the longer ones,
// every textSize characters, without the empty ones. It returns at most n
// lines, and reports whether text does not read back the same (see
// joinLines): it has more lines, or a line of a multiple of textSize
// characters before a newline, which reads back without it.
func textLines(text string, n int) ([]string, bool) {
	var out []string
	lost := false
	for l := range strings.SplitSeq(text, "\n") {
		if len(out) > 0 && utf8.RuneCountInString(out[len(out)-1]) == textSize {
			lost = true
		}
		for l != "" {
			p := cut(l, textSize)
			out = append(out, p)
			l = l[len(p):]
		}
	}
	if len(out) > n {
		return out[:n], true
	}
	return out, lost
}

// ftxNames are the elements of the lines of a free text (C_C108).
var ftxNames = [...]string{"D_4440", "D_4440_2", "D_4440_3", "D_4440_4", "D_4440_5"}

// codeTerms are the business terms of the codes of the text references
// (C_C107) of the free texts, by subject.
var codeTerms = map[string]string{"DOC": "BT-23", "AGM": "BT-121"}

// ftx writes a free text (S_FTX) whose subject is q, with the code of its
// text reference (C_C107) and its text; term is lost when the text does not
// fit. A code of more than 17 characters (D_4441), such as the business
// process of Peppol BIS (urn:fdc:peppol.eu:2017:poacc:billing:01:1.0), is
// not written.
func (w *writer) ftx(q, code, text, term string) {
	lines, more := textLines(text, len(ftxNames))
	w.loseIf(more, term)
	if utf8.RuneCountInString(code) > 17 {
		w.lose(codeTerms[q])
		code = ""
	}
	w.start("S_FTX")
	w.leafReq("D_4451", q)
	w.comp("C_C107", "D_4441", code)
	if len(lines) > 0 {
		w.start("C_C108")
		for i, l := range lines {
			w.leafReq(ftxNames[i], l)
		}
		w.end("C_C108")
	}
	w.end("S_FTX")
}

// header writes the message header (S_UNH) and the beginning of the message
// (S_BGM).
func (w *writer) header() {
	inv := w.inv
	ref := cut(inv.Number, 14)
	if r := w.sl.MessageReference; r != "" {
		ref = cut(r, 14)
		w.loseIf(ref != r, "EXT Slovenia.MessageReference")
	}
	w.start("S_UNH")
	w.leafReq("D_0062", ref)
	w.start("C_S009")
	w.leafReq("D_0065", "INVOIC")
	w.leafReq("D_0052", "D")
	w.leafReq("D_0054", "01B")
	w.leafReq("D_0051", "UN")
	w.end("C_S009")
	w.end("S_UNH")
	w.start("S_BGM")
	w.comp("C_C002", "D_1001", inv.TypeCode)
	w.comp("C_C106", "D_1004", inv.Number)
	w.end("S_BGM")
}

// taxPointQualifiers maps the VAT point date codes of the model (BT-8) to
// the qualifiers of the S_DTM that give them.
var taxPointQualifiers = map[string]string{
	invoice.TaxPointInvoiceDate:  "3",
	invoice.TaxPointDeliveryDate: "35",
	invoice.TaxPointPaymentDate:  "432",
}

// dates writes the dates of the invoice (S_DTM): the issue date (137,
// BT-2), always, the VAT point date (131, BT-7) or its code (BT-8), the
// actual delivery date (35, BT-72) and the invoicing period (167 and 168,
// BG-14).
func (w *writer) dates() {
	inv := w.inv
	w.start("S_DTM")
	w.comp("C_C507", "D_2005", "137", "D_2380", date(inv.IssueDate))
	w.end("S_DTM")
	w.dtm("131", inv.TaxPointDate)
	if c := inv.TaxPointDateCode; c != "" {
		if q := taxPointQualifiers[c]; q != "" {
			w.start("S_DTM")
			w.comp("C_C507", "D_2005", q)
			w.end("S_DTM")
		} else {
			w.lose("BT-8")
		}
	}
	w.dtm("35", inv.DeliveryDate)
	w.dtm("167", inv.InvoicingPeriod.Start)
	w.dtm("168", inv.InvoicingPeriod.End)
	w.loseIf(inv.InvoicingPeriod.Description != "", "EXT InvoicingPeriod.Description")
}

// reservedSubjects are the subjects of the free texts that e-SLOG gives a
// meaning of its own, which the notes cannot use.
var reservedSubjects = map[string]bool{
	"AAB": true, "REG": true, "DOC": true, "AAT": true, "AGM": true,
	"PMD": true, "TXD": true, "PAI": true, "ALQ": true,
}

// texts writes the free texts of the invoice (S_FTX).
func (w *writer) texts() {
	inv, sl := w.inv, w.sl
	if len(inv.PaymentTerms) > 0 && inv.PaymentTerms[0].Description != "" {
		w.ftx("AAB", "", inv.PaymentTerms[0].Description, "BT-20")
	}
	if inv.Seller.Description != "" {
		w.ftx("REG", "", inv.Seller.Description, "BT-33")
	}
	for i := range inv.Notes {
		n := &inv.Notes[i]
		subject := n.SubjectCode
		switch {
		case subject == "":
			subject = "GEN"
		case reservedSubjects[subject]:
			w.lose("BT-21")
			subject = "GEN"
		}
		w.ftx(subject, "", n.Content, "BT-22")
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	w.ftx("DOC", inv.BusinessProcess, or(inv.SpecificationID, inv.Profile.URN()), "BT-24")
	if len(inv.PaymentMeans) > 0 && inv.PaymentMeans[0].Information != "" {
		w.ftx("AAT", "", inv.PaymentMeans[0].Information, "BT-82")
	}
	// The exemption reasons, which Parse gives back in their order to the
	// VAT breakdowns whose category is not S.
	other, written := 0, 0
	for i := range inv.VATBreakdown {
		b := &inv.VATBreakdown[i]
		reason := b.ExemptionReason != "" || b.ExemptionReasonCode != ""
		switch {
		case b.CategoryCode == invoice.VATStandard:
			w.loseIf(reason, "BT-120")
			continue
		case reason && written == other:
			w.ftx("AGM", b.ExemptionReasonCode, b.ExemptionReason, "BT-120")
			written++
		case reason:
			w.lose("BT-120")
		}
		other++
	}
	if ri := inv.RemittanceInformation; utf8.RuneCountInString(ri) > 70 {
		w.ftx("PMD", "", ri, "BT-83")
	}
	if sl.IssueDateTime != "" || sl.Operator != "" || sl.EOR != "" || sl.ZOI != "" || sl.FiscalCode != "" {
		w.start("S_FTX")
		w.leafReq("D_4451", "TXD")
		w.start("C_C108")
		w.leafReq("D_4440", sl.IssueDateTime)
		w.leaf("D_4440_2", sl.Operator)
		w.leaf("D_4440_3", sl.EOR)
		w.leaf("D_4440_4", sl.ZOI)
		w.leaf("D_4440_5", sl.FiscalCode)
		w.end("C_C108")
		w.end("S_FTX")
	}
	if sl.PaymentMethod != "" {
		w.ftx("PAI", "", sl.PaymentMethod, "EXT Slovenia.PaymentMethod")
	}
	if sl.PaymentPurpose != "" {
		w.ftx("ALQ", "", sl.PaymentPurpose, "EXT Slovenia.PaymentPurpose")
	}
}

// references writes the references of the invoice (G_SG1).
func (w *writer) references() {
	inv := w.inv
	w.rff("G_SG1", "AEP", inv.ProjectReference)
	w.loseIf(inv.ProjectName != "" && inv.ProjectName != inv.ProjectReference, "EXT ProjectName")
	w.rff("G_SG1", "CT", inv.ContractReference)
	w.rff("G_SG1", "ON", inv.PurchaseOrderReference)
	w.rff("G_SG1", "VN", inv.SalesOrderReference)
	w.rff("G_SG1", "ALO", inv.ReceivingAdviceReference)
	w.rff("G_SG1", "AAK", inv.DespatchAdviceReference)
	var tender, object bool
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		switch {
		case d.TypeCode == "50" && !tender:
			tender = true
			w.rff("G_SG1", "GC", d.ID)
		case d.TypeCode == "50":
			w.lose("BT-17")
		case d.TypeCode == "130" && !object:
			object = true
			q := d.ReferenceTypeCode
			if q == "" || reservedReferences[q] || len(q) > 4 {
				w.loseIf(q != "", "BT-18-1")
				q = objectScheme
			}
			w.rff("G_SG1", q, d.ID)
		case d.TypeCode == "130":
			w.lose("BT-18")
		default:
			w.lose("BG-24")
		}
	}
	for i := range inv.PrecedingInvoices {
		d := &inv.PrecedingInvoices[i]
		w.start("G_SG1")
		w.start("S_RFF")
		w.comp("C_C506", "D_1153", "OI", "D_1154", d.ID)
		w.end("S_RFF")
		w.dtm("384", d.IssueDate)
		w.end("G_SG1")
		w.loseIf(d.TypeCode != "", "EXT PrecedingInvoices.TypeCode")
		w.loseIf(d.LineID != "", "EXT PrecedingInvoices.LineID")
	}
	if ri := inv.RemittanceInformation; utf8.RuneCountInString(ri) <= 70 {
		w.rff("G_SG1", "PQ", ri)
	}
}

// reservedReferences are the qualifiers of the references of the invoice
// (G_SG1) that e-SLOG gives a meaning of their own, which cannot be the
// scheme of the invoiced object identifier (BT-18-1).
var reservedReferences = map[string]bool{
	"AEP": true, "CT": true, "ON": true, "VN": true, "ALO": true, "AAK": true, "GC": true, "OI": true, "PQ": true,
}

// roles names the parties by the function of their NAD segment, for the
// business terms reported as lost.
var roles = map[string]string{"SE": "Seller", "BY": "Buyer", "PE": "Payee", "DP": "ShipTo", "LC": "SellerTaxRepresentative"}

// idTerms are the business terms of the party identifiers.
var idTerms = map[string]string{"SE": "BT-29", "BY": "BT-46", "PE": "BT-60", "DP": "BT-71", "LC": "EXT SellerTaxRepresentative.IDs"}

// legalTerms are the business terms of the schemes of the legal
// registration identifiers of the parties.
var legalTerms = map[string]string{"SE": "BT-30-1", "BY": "BT-47-1", "PE": "BT-61-1", "DP": "EXT ShipTo.LegalRegistration", "LC": "EXT SellerTaxRepresentative.LegalRegistration"}

// parties writes the parties of the invoice (G_SG2).
func (w *writer) parties() {
	inv := w.inv
	w.party("BY", &inv.Buyer)
	w.party("SE", &inv.Seller)
	if !inv.Payee.IsZero() {
		w.party("PE", inv.Payee)
	}
	if !inv.ShipTo.IsZero() {
		w.party("DP", inv.ShipTo)
	}
	if !inv.SellerTaxRepresentative.IsZero() {
		w.party("LC", inv.SellerTaxRepresentative)
	}
}

// party writes the party p whose function is role (G_SG2).
func (w *writer) party(role string, p *invoice.Party) {
	inv, sl := w.inv, w.sl
	w.start("G_SG2")
	w.start("S_NAD")
	w.leafReq("D_3035", role)
	if len(p.IDs) > 0 {
		w.comp("C_C082", "D_3039", p.IDs[0].ID, "D_1131", p.IDs[0].Scheme)
		w.loseIf(len(p.IDs) > 1, idTerms[role])
	}
	w.comp("C_C080", "D_3036", p.Name, "D_3036_2", p.TradingName)
	a := &p.Address
	w.comp("C_C059", "D_3042", a.Line1, "D_3042_2", a.Line2, "D_3042_3", a.Line3)
	w.leaf("D_3164", a.City)
	w.comp("C_C819", "D_3228", a.CountrySubdivision)
	w.leaf("D_3251", a.PostCode)
	w.leaf("D_3207", a.CountryCode)
	w.end("S_NAD")
	switch role {
	case "SE":
		w.payeeAccounts()
	case "BY":
		if len(inv.PaymentMeans) > 0 {
			m := &inv.PaymentMeans[0]
			w.fii("PB", m.CardID, m.CardholderName, "")
			w.fii("BI", m.PayerIBAN, "", "")
		}
		w.fii("BB", sl.ReceivingIBAN, sl.ReceivingAccountName, sl.ReceivingBIC)
	}
	if role == "BY" {
		w.rff("G_SG3", "CR", inv.BuyerReference)
		w.rff("G_SG3", "AOU", inv.BuyerAccountingReference)
	}
	if lr := p.LegalRegistration; !lr.IsZero() {
		q := lr.Scheme
		if !icd(q) {
			w.loseIf(q != "", legalTerms[role])
			q = legalScheme
		}
		w.rff("G_SG3", q, lr.ID)
	}
	w.rff("G_SG3", "VA", p.VATID)
	if role == "BY" {
		w.rff("G_SG3", "AHP", sl.BuyerTaxNumber)
		w.loseIf(p.TaxRegistrationID != "", "EXT Buyer.TaxRegistrationID")
		if len(inv.PaymentTerms) > 0 {
			w.rff("G_SG3", "AVS", inv.PaymentTerms[0].DirectDebitMandateID)
		}
		w.rff("G_SG3", "AII", inv.CreditorReferenceID)
	} else {
		w.rff("G_SG3", "AHP", p.TaxRegistrationID)
	}
	if e := p.ElectronicAddress; !e.IsZero() {
		w.start("G_SG5")
		w.start("S_CTA")
		w.leafReq("D_3139", "IC")
		w.end("S_CTA")
		w.start("S_COM")
		w.start("C_C076")
		w.leafReq("D_3148", e.ID)
		w.leafReq("D_3155", e.Scheme)
		w.end("C_C076")
		w.end("S_COM")
		w.end("G_SG5")
	}
	if c := p.Contact; c != nil {
		switch role {
		case "SE":
			w.contact("SU", c, "BT-41")
		case "BY":
			w.contact("PD", c, "BT-56")
		default:
			w.lose("EXT " + roles[role] + ".Contact")
		}
	}
	w.end("G_SG2")
	w.loseIf(role != "SE" && p.Description != "", "EXT "+roles[role]+".Description")
}

// payeeAccounts writes the payment accounts of the seller (S_FII RB,
// BG-17), one per payment means that has one, at most five.
func (w *writer) payeeAccounts() {
	n := 0
	for i := range w.inv.PaymentMeans {
		m := &w.inv.PaymentMeans[i]
		id := or(m.PayeeIBAN, m.PayeeProprietaryID)
		if id == "" && m.PayeeAccountName == "" && m.PayeeBIC == "" {
			continue
		}
		w.loseIf(m.PayeeIBAN != "" && m.PayeeProprietaryID != "", "BT-84")
		if n == 5 {
			w.lose("BG-17")
			continue
		}
		n++
		w.fii("RB", id, m.PayeeAccountName, m.PayeeBIC)
	}
}

// fii writes a financial institution account (S_FII) whose function is q,
// when it has a value.
func (w *writer) fii(q, account, name, bic string) {
	if account == "" && name == "" && bic == "" {
		return
	}
	w.start("S_FII")
	w.leafReq("D_3035", q)
	w.comp("C_C078", "D_3194", account, "D_3192", name)
	w.comp("C_C088", "D_3433", bic)
	w.end("S_FII")
}

// contact writes the contact point c of a party (G_SG5) whose function is
// q; term is the contact point, lost when c gives both a person and a
// department.
func (w *writer) contact(q string, c *invoice.Contact, term string) {
	w.loseIf(c.PersonName != "" && c.DepartmentName != "", term)
	w.start("G_SG5")
	w.start("S_CTA")
	w.leafReq("D_3139", q)
	w.comp("C_C056", "D_3412", or(c.PersonName, c.DepartmentName))
	w.end("S_CTA")
	for _, com := range [...][2]string{{c.Phone, "TE"}, {c.Email, "EM"}} {
		if com[0] != "" {
			w.start("S_COM")
			w.comp("C_C076", "D_3148", com[0], "D_3155", com[1])
			w.end("S_COM")
		}
	}
	w.end("G_SG5")
}

// currencies writes the currencies of the invoice (G_SG7): the invoice
// currency (2, BT-5) and the VAT accounting currency (6, BT-6).
func (w *writer) currencies() {
	for _, c := range [...][2]string{{"2", w.inv.Currency}, {"6", w.inv.TaxCurrency}} {
		if c[1] != "" {
			w.start("G_SG7")
			w.start("S_CUX")
			w.comp("C_C504", "D_6347", c[0], "D_6345", c[1])
			w.end("S_CUX")
			w.end("G_SG7")
		}
	}
	w.loseIf(w.inv.CurrencyExchange != nil, "EXT CurrencyExchange")
}

// paymentTerms writes the payment terms (G_SG8): the due date (BT-9) and
// the payment means code (BT-81).
func (w *writer) paymentTerms() {
	inv := w.inv
	var due invoice.Date
	var code string
	for i := range inv.PaymentTerms {
		t := &inv.PaymentTerms[i]
		if i == 0 {
			due = t.DueDate
		} else {
			w.loseIf(!t.IsZero(), "EXT PaymentTerms")
		}
		w.loseIf(t.PartialAmount.IsSet() || t.PaymentMeansID != "", "EXT PaymentTerms.PartialAmount")
	}
	for i := range inv.PaymentMeans {
		m := &inv.PaymentMeans[i]
		if i == 0 {
			code = m.TypeCode
		} else {
			w.loseIf(m.TypeCode != code && m.TypeCode != "" || m.Information != "" && m.Information != inv.PaymentMeans[0].Information ||
				m.CardID != "" || m.CardholderName != "" || m.PayerIBAN != "", "BG-16")
		}
		w.loseIf(m.ID != "", "EXT PaymentMeans.ID")
		w.loseIf(m.PayerAccountName != "" || m.PayerBIC != "", "EXT PaymentMeans.PayerAccountName")
	}
	if due.IsZero() && code == "" {
		return
	}
	w.start("G_SG8")
	w.start("S_PAT")
	w.leafReq("D_4279", "1")
	w.end("S_PAT")
	w.dtm("13", due)
	if code != "" {
		w.start("S_PAI")
		w.comp("C_C534", "D_4461", code)
		w.end("S_PAI")
	}
	w.end("G_SG8")
}

// charge writes the allowance or charge ac in group (G_SG16 of the invoice,
// G_SG39 of a line), with its groups of percentage (pcd) and amounts (moa),
// and of VAT when vat holds.
func (w *writer) charge(ac *invoice.AllowanceCharge, group, pcd, moa string, vat bool) {
	kind, percent, amount := "A", "1", "204"
	if ac.Charge {
		kind, percent, amount = "C", "2", "23"
	}
	w.start(group)
	w.start("S_ALC")
	w.leafReq("D_5463", kind)
	if ac.Charge {
		w.comp("C_C552", "D_1230", ac.Reason)
		w.comp("C_C214", "D_7161", ac.ReasonCode)
	} else {
		w.comp("C_C552", "D_1230", ac.Reason, "D_5189", ac.ReasonCode)
	}
	w.end("S_ALC")
	if ac.Percentage.IsSet() {
		w.start(pcd)
		w.start("S_PCD")
		w.comp("C_C501", "D_5245", percent, "D_5482", w.num(ac.Percentage, "BT-94"))
		w.end("S_PCD")
		w.end(pcd)
	}
	w.moaGroup(moa, amount, ac.Amount, "BT-92")
	w.moaGroup(moa, "25", ac.BaseAmount, "BT-93")
	switch {
	case !vat:
		w.loseIf(ac.VATCategoryCode != "" || ac.VATRate.IsSet(), "EXT Lines.AllowancesCharges.VATCategoryCode")
	case ac.VATCategoryCode != "" || ac.VATRate.IsSet():
		w.start("G_SG22")
		w.tax("VAT", ac.VATRate, ac.VATCategoryCode)
		w.end("G_SG22")
	}
	w.end(group)
}

// tax writes a duty or tax (S_TAX) whose type is typ (VAT, OTH).
func (w *writer) tax(typ string, rate invoice.Decimal, category string) {
	w.start("S_TAX")
	w.leafReq("D_5283", "7")
	w.comp("C_C241", "D_5153", typ)
	w.comp("C_C243", "D_5278", w.num(rate, "BT-119"))
	w.leaf("D_5305", category)
	w.end("S_TAX")
}

// line writes an invoice line (G_SG26).
func (w *writer) line(l *invoice.Line) {
	it := &l.Item
	w.start("G_SG26")
	w.start("S_LIN")
	w.leaf("D_1082", l.ID)
	w.comp("C_C212", "D_7140", it.GlobalID.ID, "D_7143", it.GlobalID.Scheme)
	w.end("S_LIN")
	for _, id := range [...][2]string{{it.SellerID, "SA"}, {it.BuyerID, "IN"}} {
		if id[0] != "" {
			w.start("S_PIA")
			w.leafReq("D_4347", "5")
			w.comp("C_C212", "D_7140", id[0], "D_7143", id[1])
			w.end("S_PIA")
		}
	}
	for i := range it.Classifications {
		c := &it.Classifications[i]
		w.start("S_PIA")
		w.leafReq("D_4347", "1")
		w.start("C_C212")
		w.leafReq("D_7140", c.Code)
		w.leaf("D_7143", c.ListID)
		w.end("C_C212")
		w.end("S_PIA")
		w.loseIf(c.ListVersionID != "", "BT-158-2")
		w.loseIf(c.Name != "", "EXT Lines.Item.Classifications.Name")
	}
	w.imd("F", it.Name, "BT-153")
	w.imd("A", it.Description, "BT-154")
	if l.Quantity.IsSet() || l.UnitCode != "" {
		w.start("S_QTY")
		w.start("C_C186")
		w.leafReq("D_6063", "47")
		w.leafReq("D_6060", w.num(l.Quantity, "BT-129"))
		w.leaf("D_6411", l.UnitCode)
		w.end("C_C186")
		w.end("S_QTY")
	}
	if it.OriginCountry != "" {
		w.start("S_ALI")
		w.leafReq("D_3239", it.OriginCountry)
		w.end("S_ALI")
	}
	w.dtm("167", l.Period.Start)
	w.dtm("168", l.Period.End)
	w.loseIf(l.Period.Description != "", "EXT Lines.Period.Description")
	if l.Note != "" {
		w.ftx("ACB", "", l.Note, "BT-127")
	}
	for i := range it.Attributes {
		a := &it.Attributes[i]
		w.start("S_FTX")
		w.leafReq("D_4451", "ACF")
		w.start("C_C108")
		w.leafReq("D_4440", a.Name)
		w.leaf("D_4440_2", a.Value)
		w.end("C_C108")
		w.end("S_FTX")
		w.loseIf(a.TypeCode != "", "EXT Lines.Item.Attributes.TypeCode")
	}
	sl := l.Slovenia
	if sl == nil {
		sl = &invoice.SloveniaLine{}
	}
	w.moaGroup("G_SG27", "203", l.NetAmount, "BT-131")
	w.moaGroup("G_SG27", "38", sl.AmountWithVAT, "EXT Lines.Slovenia.AmountWithVAT")
	w.price("AAA", l.NetPrice, l, "BT-146")
	w.price("AAB", l.GrossPrice, l, "BT-148")
	w.loseIf(!l.NetPrice.IsSet() && !l.GrossPrice.IsSet() && (l.PriceBaseQuantity.IsSet() || l.PriceBaseQuantityUnit != ""), "BT-149")
	if id := l.ObjectIdentifier; !id.IsZero() {
		q := id.Scheme
		if q == "" || q == "ON" || q == "AWQ" || len(q) > 4 {
			w.loseIf(q != "", "BT-128-1")
			q = lineObjectScheme
		}
		w.rff("G_SG30", q, id.ID)
	}
	if l.OrderReference != "" || l.OrderLineReference != "" {
		w.start("G_SG30")
		w.start("S_RFF")
		w.start("C_C506")
		w.leafReq("D_1153", "ON")
		w.leaf("D_1154", l.OrderReference)
		w.leaf("D_1156", l.OrderLineReference)
		w.end("C_C506")
		w.end("S_RFF")
		w.end("G_SG30")
	}
	w.rff("G_SG30", "AWQ", l.AccountingReference)
	if l.VATCategoryCode != "" || l.VATRate.IsSet() || sl.VATTaxableAmount.IsSet() || sl.VATAmount.IsSet() {
		w.start("G_SG34")
		w.tax("VAT", l.VATRate, l.VATCategoryCode)
		w.moa("125", sl.VATTaxableAmount, "EXT Lines.Slovenia.VATTaxableAmount")
		w.moa("124", sl.VATAmount, "EXT Lines.Slovenia.VATAmount")
		w.end("G_SG34")
	}
	if l.PriceDiscount.IsSet() {
		w.start("G_SG39")
		w.start("S_ALC")
		w.leafReq("D_5463", "A")
		w.end("S_ALC")
		w.moaGroup("G_SG42", "509", l.PriceDiscount, "BT-147")
		w.end("G_SG39")
	}
	for i := range l.AllowancesCharges {
		w.charge(&l.AllowancesCharges[i], "G_SG39", "G_SG41", "G_SG42", false)
	}
	w.end("G_SG26")
	w.lineLosses(l)
}

// imd writes a description of the item of a line (S_IMD) whose format is
// q: its name (F) or its description (A), in two parts of at most 256
// characters; term is lost when it does not fit.
func (w *writer) imd(q, text, term string) {
	if text == "" {
		return
	}
	first := cut(text, 256)
	second := cut(text[len(first):], 256)
	w.loseIf(len(first)+len(second) < len(text), term)
	w.start("S_IMD")
	w.leafReq("D_7077", q)
	w.comp("C_C273", "D_7008", first, "D_7008_2", second)
	w.end("S_IMD")
}

// price writes a price of a line (G_SG29) whose qualifier is q, with the base
// quantity and its unit, when p is set.
func (w *writer) price(q string, p invoice.Decimal, l *invoice.Line, term string) {
	if !p.IsSet() {
		return
	}
	w.start("G_SG29")
	w.start("S_PRI")
	w.start("C_C509")
	w.leafReq("D_5125", q)
	w.leafReq("D_5118", w.num(p, term))
	w.leaf("D_5284", w.num(l.PriceBaseQuantity, "BT-149"))
	w.leaf("D_6411", l.PriceBaseQuantityUnit)
	w.end("C_C509")
	w.end("S_PRI")
	w.end("G_SG29")
}

// lineLosses records the data of the line l that e-SLOG cannot carry.
func (w *writer) lineLosses(l *invoice.Line) {
	w.loseIf(len(l.Item.ReferencedProducts) > 0, "EXT Lines.Item.ReferencedProducts")
	w.loseIf(l.ParentID != "" || l.StatusCode != "" || l.StatusReasonCode != "", "EXT Lines.ParentID")
	w.loseIf(len(l.PriceAllowancesCharges) > 0, "EXT Lines.PriceAllowancesCharges")
	w.loseIf(l.DeliveryTerms != nil, "EXT Lines.DeliveryTerms")
	w.loseIf(len(l.UltimateCustomerOrders) > 0, "EXT Lines.UltimateCustomerOrders")
	w.loseIf(!l.ShipTo.IsZero(), "EXT Lines.ShipTo")
	w.loseIf(!l.UltimateShipTo.IsZero(), "EXT Lines.UltimateShipTo")
	w.loseIf(!l.DeliveryDate.IsZero(), "EXT Lines.DeliveryDate")
	w.loseIf(!l.DeliveryNote.IsZero(), "EXT Lines.DeliveryNote")
	w.loseIf(!l.InvoiceReference.IsZero(), "EXT Lines.InvoiceReference")
}

// totals writes the totals of the invoice (G_SG50): always the sum of the
// line net amounts (79), which the schema requires.
func (w *writer) totals() {
	t := &w.inv.Totals
	w.start("G_SG50")
	w.start("S_MOA")
	w.comp("C_C516", "D_5025", "79", "D_5004", w.num(t.LineTotal, "BT-106"))
	w.end("S_MOA")
	w.end("G_SG50")
	for _, a := range [...]struct {
		q    string
		d    invoice.Decimal
		term string
	}{
		{"260", t.AllowanceTotal, "BT-107"}, {"259", t.ChargeTotal, "BT-108"}, {"389", t.TaxBasisTotal, "BT-109"},
		{"176", t.TaxTotal, "BT-110"}, {"2", t.TaxTotalInTaxCurrency, "BT-111"}, {"388", t.GrandTotal, "BT-112"},
		{"113", t.PaidAmount, "BT-113"}, {"366", t.RoundingAmount, "BT-114"}, {"9", t.DuePayable, "BT-115"},
	} {
		w.moaGroup("G_SG50", a.q, a.d, a.term)
	}
}

// taxes writes the VAT breakdown (G_SG52 VAT, BG-23) and the reverse
// charges of article 76a of ZDDV-1 (G_SG52 OTH, NBG-05).
func (w *writer) taxes() {
	for i := range w.inv.VATBreakdown {
		b := &w.inv.VATBreakdown[i]
		w.start("G_SG52")
		w.tax("VAT", b.Rate, b.CategoryCode)
		w.moa("125", b.TaxableAmount, "BT-116")
		w.moa("124", b.TaxAmount, "BT-117")
		w.end("G_SG52")
	}
	for i := range w.sl.ReverseCharges {
		rc := &w.sl.ReverseCharges[i]
		w.start("G_SG52")
		w.tax("OTH", rc.Rate, "")
		w.moa("125", rc.TaxableAmount, "EXT Slovenia.ReverseCharges")
		w.moa("124", rc.TaxAmount, "EXT Slovenia.ReverseCharges")
		w.end("G_SG52")
	}
}

// unwritten records the data of the invoice outside the lines that e-SLOG
// 2.0 cannot carry.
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
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	w.loseIf(inv.Language != "", "EXT Language")
	w.loseIf(inv.DeliveryTerms != nil, "EXT DeliveryTerms")
	w.loseIf(!inv.DeliveryNote.IsZero(), "EXT DeliveryNote")
	w.loseIf(len(inv.UltimateCustomerOrders) > 0, "EXT UltimateCustomerOrders")
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	for _, e := range inv.Unmodeled() {
		w.lose("EXT " + e)
	}
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.Contains(e, "Slovenia.") {
			w.lose(e)
		}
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
