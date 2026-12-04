package onlineszamla

import (
	"errors"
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
	// that the invoice data of Online Számla cannot carry. Without Strict
	// such data is omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that the invoice data of Online Számla cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-10",
	// "BG-1"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	return "onlineszamla: Online Számla cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Values that Marshal writes when the invoice does not give them.
const (
	// categoryNormal is the invoice category of an invoice whose national
	// block gives none.
	categoryNormal = "NORMAL"
	// appearanceElectronic is the form of an invoice whose national block
	// gives none.
	appearanceElectronic = "ELECTRONIC"
	// noPostCode is the postal code of an address that has none (section
	// 2.1.3 of the interface specification).
	noPostCode = "0000"
)

// Invoice categories (InvoiceCategoryType) that change what Marshal writes.
const (
	categorySimplified = "SIMPLIFIED"
	categoryAggregate  = "AGGREGATE"
)

// VAT statuses of the buyer (CustomerVatStatusType).
const (
	statusDomestic = "DOMESTIC"
	statusOther    = "OTHER"
	statusPrivate  = "PRIVATE_PERSON"
)

// Marshal writes inv as the invoice data of Online Számla 3.0 (InvoiceData),
// the data of an invoice that a Hungarian seller reports to the NAV. It writes
// the data only: the request of the API of the NAV that carries it
// (ManageInvoiceRequest), its encoding and its signature are not written.
//
// The elements are written in the order of the schema. Each value comes from
// the national blocks of the invoice (see invoice.Hungary) when they hold it,
// and is otherwise derived from the EN 16931 fields, as the documentation of
// the package describes it: the reference to the modified invoice from the
// type code (BT-3) and the first preceding invoice reference (BT-25), the
// payment method from the payment means type code (BT-81), the VAT rates
// from the VAT category codes and rates, the amounts in forints from the
// amounts and the exchange rate. A credit note (381 and the other codes that
// invoice.IsCreditNoteType recognizes) is written as a modification whose
// quantities and amounts are negative, as Online Számla writes a reduction;
// its type code is lost. The document level allowances and charges (BG-20,
// BG-21), which Online Számla does not have, are written as lines without
// quantity after the invoice lines, with a negative net amount for an
// allowance.
//
// Mandatory elements are always written, empty when the invoice has no value
// for them, so that a validator reports the missing value; a missing postal
// code is written 0000, as the interface specification of the NAV requires.
// The name and the address of a buyer that is a private person are not
// written, as the specification requires, and reported as lost.
//
// The data that Online Számla cannot carry is omitted, or reported by a
// *LossError with MarshalOptions.Strict: among others the notes (BG-1), the
// buyer reference (BT-10), the contacts (BG-6, BG-9), the electronic
// addresses (BT-34, BT-49), the payee (BG-10), the delivery information
// (BG-13), the payment terms (BT-20), the line notes (BT-127), the item
// identifiers and attributes other than the seller's item identifier, the
// data of the EXTENDED profile, the national blocks of other countries and
// the extensions that the schema does not place, whatever the syntax they
// were read from.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("onlineszamla: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	hu := inv.Hungary
	if hu == nil {
		hu = new(invoice.Hungary)
	}
	w := writer{
		b:       make([]byte, 0, 4000+1500*len(inv.Lines)),
		indent:  o.Indent,
		inv:     inv,
		hu:      hu,
		written: map[string]int{},
	}
	w.category = or(hu.Category, categoryNormal)
	w.simplified = w.category == categorySimplified
	w.negate = invoice.IsCreditNoteType(inv.TypeCode)
	w.forint = inv.Currency == currencyHUF
	w.exchange()
	w.payment()
	w.b = append(w.b, xmlDeclaration...)
	w.b = append(w.b, "<InvoiceData"...)
	w.attr("xmlns", Namespace)
	w.attr("xmlns:base", NamespaceBase)
	w.b = append(w.b, '>')
	w.depth++
	w.leafReq("invoiceNumber", inv.Number)
	w.dateReq("invoiceIssueDate", inv.IssueDate)
	w.leafReq("completenessIndicator", boolText(hu.CompletenessIndicator))
	w.start("invoiceMain")
	if hu.BatchIndex > 0 {
		w.start("batchInvoice")
		w.leafReq("batchIndex", strconv.Itoa(hu.BatchIndex))
		w.invoice()
		w.end("batchInvoice")
	} else {
		w.invoice()
	}
	w.end("invoiceMain")
	w.end("InvoiceData")
	if o.Indent {
		w.b = append(w.b, '\n')
	}
	w.unwritten()
	for _, e := range inv.Unmodeled() {
		if w.written[e] > 0 {
			w.written[e]--
			continue
		}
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
	hu  *invoice.Hungary // national block, never nil

	category   string          // invoiceCategory
	simplified bool            // the category is SIMPLIFIED
	negate     bool            // a credit note, written with negative amounts
	forint     bool            // the invoice is in forints
	rate       invoice.Decimal // exchange rate of the currency to the forint
	method     string          // paymentMethod
	account    string          // supplierBankAccountNumber

	// written counts the extensions written, by their entry in
	// Invoice.Unmodeled.
	written map[string]int
	losses  []string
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
	w.b = xmlenc.AppendEscaped(w.b, value, true)
	w.b = append(w.b, '"')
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

// flag writes an optional indicator (xs:boolean) when it holds.
func (w *writer) flag(name string, v bool) {
	if v {
		w.leafReq(name, "true")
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

// boolText returns the lexical form of an xs:boolean.
func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// index returns a positive index (InvoiceUnboundedIndexType), "" when it is
// not set.
func index(i int) string {
	if i <= 0 {
		return ""
	}
	return strconv.Itoa(i)
}

// money returns an amount (MonetaryType, at most two decimals), "" when d
// is not set.
func money(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.Round(min(d.Scale(), 2)).String()
}

// quantity returns a quantity or a price (QuantityType, at most ten
// decimals), "" when d is not set.
func quantity(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.Round(min(d.Scale(), 10)).String()
}

// rateText returns a rate of the schema (RateType, at most four decimals)
// or an exchange rate (ExchangeRateType, at most six), "" when d is not set.
func rateText(d invoice.Decimal, decimals int) string {
	if !d.IsSet() {
		return ""
	}
	return d.Round(min(d.Scale(), decimals)).String()
}

// sign returns d negated for a credit note.
func (w *writer) sign(d invoice.Decimal) invoice.Decimal {
	if w.negate && d.IsSet() {
		return d.Neg()
	}
	return d
}

// lose records a business term that Online Számla cannot carry.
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

// exchange sets the exchange rate of the currency of the invoice to the
// forint: 1 for an invoice in forints, otherwise the rate of the currency
// exchange whose target currency is the forint.
func (w *writer) exchange() {
	inv := w.inv
	ce := inv.CurrencyExchange
	used := ce != nil && ce.Rate.IsSet() && ce.TargetCurrency == currencyHUF &&
		(ce.SourceCurrency == "" || ce.SourceCurrency == inv.Currency)
	switch {
	case used:
		w.rate = ce.Rate
	case w.forint:
		w.rate = invoice.DecimalFromInt(1)
	}
	w.loseIf(ce != nil && !used, "EXT CurrencyExchange")
	w.loseIf(used && !ce.Date.IsZero(), "EXT CurrencyExchange.Date")
}

// inHUF returns an amount in forints: the national value when it is set,
// otherwise the amount of an invoice in forints, or the amount converted
// with rate, rounded to two decimals.
func (w *writer) inHUF(national, amount, rate invoice.Decimal) string {
	switch {
	case national.IsSet():
		return money(national)
	case !amount.IsSet():
		return ""
	case w.forint:
		return money(amount)
	case rate.IsSet():
		return amount.Mul(rate).Round(2).String()
	}
	return ""
}

// paymentMethods gives the payment method (PaymentMethodType) of the payment
// means type codes (UNTDID 4461) that have one other than OTHER: in cash,
// the credit transfers and the payments by card.
var paymentMethods = map[string]string{
	"10": "CASH", "30": "TRANSFER", "31": "TRANSFER", "42": "TRANSFER", "58": "TRANSFER",
	"48": "CARD", "54": "CARD", "55": "CARD",
}

// paymentMethod returns the payment method of a payment means type code:
// none for an instrument not defined (1), OTHER for the codes that
// paymentMethods does not give.
func paymentMethod(code string) string {
	switch code {
	case "", codeNotDefined:
		return ""
	}
	if m, ok := paymentMethods[code]; ok {
		return m
	}
	return "OTHER"
}

// payment sets the payment method and the bank account of the seller from
// the first payment means, and records the payment data that Online Számla
// cannot carry.
func (w *writer) payment() {
	inv, hu := w.inv, w.hu
	w.method = hu.PaymentMethod
	for i := range inv.PaymentMeans {
		pm := &inv.PaymentMeans[i]
		if i == 0 {
			if w.method == "" {
				w.method = paymentMethod(pm.TypeCode)
			}
			w.account = or(pm.PayeeIBAN, pm.PayeeProprietaryID)
			w.loseIf(pm.PayeeIBAN != "" && pm.PayeeProprietaryID != "", "BT-84")
			if w.method != "" {
				w.loseIf(pm.TypeCode != "" && pm.TypeCode != paymentMeansCodes[w.method], "BT-81")
			}
		} else {
			w.lose("BG-16")
		}
		w.loseIf(pm.Information != "", "BT-82")
		w.loseIf(pm.PayeeAccountName != "", "BT-85")
		w.loseIf(pm.PayeeBIC != "", "BT-86")
		w.loseIf(pm.CardID != "" || pm.CardholderName != "", "BG-18")
		w.loseIf(pm.PayerIBAN != "" || pm.PayerAccountName != "" || pm.PayerBIC != "", "BT-91")
		w.loseIf(pm.ID != "", "EXT PaymentMeans["+strconv.Itoa(i)+"].ID")
	}
	w.loseIf(inv.RemittanceInformation != "", "BT-83")
	w.loseIf(inv.CreditorReferenceID != "", "BT-90")
	for i := range inv.PaymentTerms {
		t := &inv.PaymentTerms[i]
		w.loseIf(i > 0 && !t.DueDate.IsZero(), "BT-9")
		w.loseIf(t.Description != "", "BT-20")
		w.loseIf(t.DirectDebitMandateID != "", "BT-89")
		w.loseIf(t.PartialAmount.IsSet() || t.PaymentMeansID != "", "EXT PaymentTerms")
	}
}

// invoice writes the invoice (InvoiceType).
func (w *writer) invoice() {
	w.start("invoice")
	w.reference()
	w.start("invoiceHead")
	w.supplier()
	w.customer()
	w.representative()
	w.detail()
	w.end("invoiceHead")
	w.lines()
	ext := w.inv.Extensions
	w.extensions(ext, "invoiceMain/invoice", "", "productFeeSummary")
	w.extensions(ext, "invoiceMain/batchInvoice/invoice", "", "productFeeSummary")
	w.summary()
	w.end("invoice")
}

// extensions writes the extensions of exts at path whose element is one of
// names, an element of the namespace of the data that Parse kept, in the
// order of names; prefix is the name of the value that holds them in
// Invoice.Unmodeled.
func (w *writer) extensions(exts []invoice.Extension, path, prefix string, names ...string) {
	for _, name := range names {
		for i := range exts {
			e := &exts[i]
			if e.IsAttr() || e.Path != path || !ownElement(e.XML, name) {
				continue
			}
			w.newline()
			w.b = append(w.b, e.XML...)
			w.written[prefix+e.String()]++
		}
	}
}

// ownElement reports whether xml is an element named name of the namespace
// of the data, as Parse keeps it: without prefix nor namespace declaration.
func ownElement(xml, name string) bool {
	rest, ok := strings.CutPrefix(xml, "<"+name)
	if !ok || rest == "" || rest[0] != '>' && rest[0] != ' ' {
		return false
	}
	tag, _, _ := strings.Cut(rest, ">")
	return !strings.Contains(tag, "xmlns")
}

// modification reports whether the invoice is written as a modification
// of another invoice (invoiceReference).
func (w *writer) modification() bool {
	return w.negate || w.inv.TypeCode == "384" || w.hu.ModificationIndex > 0 || w.hu.ModifyWithoutMaster
}

// reference writes the reference to the modified invoice of a
// modification: the first preceding invoice reference (BT-25).
func (w *writer) reference() {
	inv, hu := w.inv, w.hu
	if !w.modification() {
		w.loseIf(len(inv.PrecedingInvoices) > 0, "BG-3")
		return
	}
	var ref invoice.DocumentReference
	if len(inv.PrecedingInvoices) > 0 {
		ref = inv.PrecedingInvoices[0]
	}
	w.loseIf(len(inv.PrecedingInvoices) > 1, "BG-3")
	w.loseIf(!ref.IssueDate.IsZero(), "BT-26")
	w.loseIf(ref.TypeCode != "", "EXT PrecedingInvoices.TypeCode")
	w.loseIf(ref.LineID != "", "EXT PrecedingInvoices.LineID")
	w.start("invoiceReference")
	w.leafReq("originalInvoiceNumber", ref.ID)
	w.leafReq("modifyWithoutMaster", boolText(hu.ModifyWithoutMaster))
	w.leafReq("modificationIndex", index(hu.ModificationIndex))
	w.end("invoiceReference")
}

// partyHU returns the national block of p, never nil.
func partyHU(p *invoice.Party) *invoice.HungaryParty {
	if p.Hungary != nil {
		return p.Hungary
	}
	return new(invoice.HungaryParty)
}

// splitTaxNumber returns the parts of the Hungarian tax number of a party:
// its tax registration identifier or, without one, its Hungarian VAT
// identifier, which gives the taxpayer identifier. ok is false when neither
// is a Hungarian tax number; the parts are then the tax registration
// identifier as it is.
func splitTaxNumber(number, vatID string) (id, vat, county string, ok bool) {
	if id, vat, county, ok = invoice.SplitHungarianTaxNumber(number); ok {
		return id, vat, county, true
	}
	if number == "" && strings.HasPrefix(vatID, "HU") {
		if id, vat, county, ok = invoice.SplitHungarianTaxNumber(vatID); ok {
			return id, vat, county, true
		}
	}
	return number, "", "", false
}

// taxNumber writes a tax number (TaxNumberType) from its parts and, when
// group is set, the tax number of the member of the group of a buyer
// (CustomerTaxNumberType).
func (w *writer) taxNumber(name, id, vat, county, group string) {
	w.start(name)
	w.leafReq("base:taxpayerId", id)
	w.leaf("base:vatCode", vat)
	w.leaf("base:countyCode", county)
	if group != "" {
		gid, gvat, gcounty, _ := splitTaxNumber(group, "")
		w.taxNumber("groupMemberTaxNumber", gid, gvat, gcounty, "")
	}
	w.end(name)
}

// supplier writes the data of the seller (SupplierInfoType).
func (w *writer) supplier() {
	p := &w.inv.Seller
	hp := partyHU(p)
	w.start("supplierInfo")
	id, vat, county, _ := splitTaxNumber(p.TaxRegistrationID, p.VATID)
	w.taxNumber("supplierTaxNumber", id, vat, county, "")
	if hp.GroupMemberTaxNumber != "" {
		gid, gvat, gcounty, _ := splitTaxNumber(hp.GroupMemberTaxNumber, "")
		w.taxNumber("groupMemberTaxNumber", gid, gvat, gcounty, "")
	}
	w.leaf("communityVatNumber", p.VATID)
	w.leafReq("supplierName", p.Name)
	w.address("supplierAddress", p, hp)
	w.leaf("supplierBankAccountNumber", w.account)
	w.flag("individualExemption", hp.IndividualExemption)
	w.leaf("exciseLicenceNum", hp.ExciseLicence)
	w.end("supplierInfo")
	w.partyLosses(p, "Seller")
	w.loseIf(hp.VATStatus != "" || hp.ThirdStateTaxID != "" || hp.BankAccount != "", "EXT Seller.Hungary")
}

// customerStatus returns the VAT status of a buyer whose national block
// gives none: DOMESTIC for a buyer with a Hungarian tax number or VAT
// identifier, OTHER for a buyer with another VAT identifier, tax number,
// identifier or legal registration, PRIVATE_PERSON otherwise.
func customerStatus(p *invoice.Party, hp *invoice.HungaryParty) string {
	if _, _, _, ok := splitTaxNumber(p.TaxRegistrationID, p.VATID); ok {
		return statusDomestic
	}
	if p.VATID != "" || p.TaxRegistrationID != "" || hp.ThirdStateTaxID != "" || len(p.IDs) > 0 || p.LegalRegistration.ID != "" {
		return statusOther
	}
	return statusPrivate
}

// customer writes the data of the buyer (CustomerInfoType) when the invoice
// has one.
func (w *writer) customer() {
	p := &w.inv.Buyer
	if p.IsZero() {
		return
	}
	hp := partyHU(p)
	status := hp.VATStatus
	if status == "" {
		status = customerStatus(p, hp)
	}
	w.start("customerInfo")
	w.leafReq("customerVatStatus", status)
	id, vat, county, ok := splitTaxNumber(p.TaxRegistrationID, p.VATID)
	switch status {
	case statusPrivate:
		// Section 2.1.4.1 of the interface specification: no other data of a
		// private person is reported.
		w.loseIf(p.Name != "", "BT-44")
		w.loseIf(!p.Address.IsZero() || hp.Address != nil, "BG-8")
		w.loseIf(p.VATID != "", "BT-48")
		w.loseIf(p.TaxRegistrationID != "", "EXT Buyer.TaxRegistrationID")
		w.loseIf(hp.GroupMemberTaxNumber != "" || hp.ThirdStateTaxID != "", "EXT Buyer.Hungary")
	case statusDomestic:
		w.start("customerVatData")
		w.taxNumber("customerTaxNumber", id, vat, county, hp.GroupMemberTaxNumber)
		w.end("customerVatData")
		w.loseIf(p.VATID != "" && p.VATID != "HU"+id, "BT-48")
		w.loseIf(hp.ThirdStateTaxID != "", "EXT Buyer.Hungary.ThirdStateTaxID")
	default:
		switch {
		case p.VATID != "":
			w.start("customerVatData")
			w.leafReq("communityVatNumber", p.VATID)
			w.end("customerVatData")
			w.loseIf(hp.ThirdStateTaxID != "", "EXT Buyer.Hungary.ThirdStateTaxID")
		case hp.ThirdStateTaxID != "":
			w.start("customerVatData")
			w.leafReq("thirdStateTaxId", hp.ThirdStateTaxID)
			w.end("customerVatData")
		}
		w.loseIf(p.TaxRegistrationID != "" && !ok, "EXT Buyer.TaxRegistrationID")
		w.loseIf(hp.GroupMemberTaxNumber != "", "EXT Buyer.Hungary.GroupMemberTaxNumber")
	}
	if status != statusPrivate {
		w.leafReq("customerName", p.Name)
		w.address("customerAddress", p, hp)
	}
	w.leaf("customerBankAccountNumber", hp.BankAccount)
	w.end("customerInfo")
	w.partyLosses(p, "Buyer")
	w.loseIf(hp.IndividualExemption || hp.ExciseLicence != "", "EXT Buyer.Hungary")
}

// representative writes the data of the seller's tax representative
// (FiscalRepresentativeType) when the invoice has one. Its VAT identifier
// (BT-63) is that of its tax number, HU followed by the taxpayer identifier.
func (w *writer) representative() {
	p := w.inv.SellerTaxRepresentative
	if p.IsZero() {
		return
	}
	hp := partyHU(p)
	w.start("fiscalRepresentativeInfo")
	id, vat, county, _ := splitTaxNumber(p.TaxRegistrationID, p.VATID)
	w.taxNumber("fiscalRepresentativeTaxNumber", id, vat, county, "")
	w.leafReq("fiscalRepresentativeName", p.Name)
	w.address("fiscalRepresentativeAddress", p, hp)
	w.leaf("fiscalRepresentativeBankAccountNumber", hp.BankAccount)
	w.end("fiscalRepresentativeInfo")
	w.loseIf(p.VATID != "" && p.VATID != "HU"+id, "BT-63")
	w.partyLosses(p, "SellerTaxRepresentative")
	w.loseIf(hp.GroupMemberTaxNumber != "" || hp.VATStatus != "" || hp.ThirdStateTaxID != "" ||
		hp.IndividualExemption || hp.ExciseLicence != "", "EXT SellerTaxRepresentative.Hungary")
}

// partyTerms gives the business terms of the party data that Online
// Számla cannot carry, by role and field.
var partyTerms = map[string]map[string]string{
	"Seller": {"TradingName": "BT-28", "IDs": "BT-29", "LegalRegistration": "BT-30", "Description": "BT-33", "ElectronicAddress": "BT-34", "Contact": "BG-6"},
	"Buyer":  {"TradingName": "BT-45", "IDs": "BT-46", "LegalRegistration": "BT-47", "ElectronicAddress": "BT-49", "Contact": "BG-9"},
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
// Online Számla cannot carry.
func (w *writer) partyLosses(p *invoice.Party, role string) {
	w.loseIf(p.TradingName != "", partyTerm(role, "TradingName"))
	w.loseIf(len(p.IDs) > 0, partyTerm(role, "IDs"))
	w.loseIf(!p.LegalRegistration.IsZero(), partyTerm(role, "LegalRegistration"))
	w.loseIf(p.Description != "", partyTerm(role, "Description"))
	w.loseIf(!p.ElectronicAddress.IsZero(), partyTerm(role, "ElectronicAddress"))
	w.loseIf(p.Contact != nil, partyTerm(role, "Contact"))
}

// joinLines returns the address lines of a, joined by commas.
func joinLines(a *invoice.Address) string {
	var parts []string
	for _, s := range []string{a.Line1, a.Line2, a.Line3} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// address writes the address of p (AddressType): the detailed address of
// its national block when it has one, otherwise a simple address whose
// detail joins the address lines (BT-35, BT-36, BT-162).
func (w *writer) address(name string, p *invoice.Party, hp *invoice.HungaryParty) {
	a := &p.Address
	w.start(name)
	if d := hp.Address; d != nil {
		w.start("base:detailedAddress")
		w.leafReq("base:countryCode", a.CountryCode)
		w.leaf("base:region", a.CountrySubdivision)
		w.leafReq("base:postalCode", or(a.PostCode, noPostCode))
		w.leafReq("base:city", a.City)
		w.leafReq("base:streetName", d.StreetName)
		w.leafReq("base:publicPlaceCategory", d.PublicPlaceCategory)
		w.leaf("base:number", d.Number)
		w.leaf("base:building", d.Building)
		w.leaf("base:staircase", d.Staircase)
		w.leaf("base:floor", d.Floor)
		w.leaf("base:door", d.Door)
		w.leaf("base:lotNumber", d.LotNumber)
		w.end("base:detailedAddress")
	} else {
		w.start("base:simpleAddress")
		w.leafReq("base:countryCode", a.CountryCode)
		w.leaf("base:region", a.CountrySubdivision)
		w.leafReq("base:postalCode", or(a.PostCode, noPostCode))
		w.leafReq("base:city", a.City)
		w.leafReq("base:additionalAddressDetail", joinLines(a))
		w.end("base:simpleAddress")
	}
	w.end(name)
}

// detail writes the details of the invoice (InvoiceDetailType). The date
// of supply is the actual delivery date (BT-72) or, without one, the end of
// the invoicing period (BT-74).
func (w *writer) detail() {
	inv, hu := w.inv, w.hu
	w.start("invoiceDetail")
	w.leafReq("invoiceCategory", w.category)
	delivery := inv.DeliveryDate
	if delivery.IsZero() {
		delivery = inv.InvoicingPeriod.End
	}
	w.dateReq("invoiceDeliveryDate", delivery)
	w.date("invoiceDeliveryPeriodStart", inv.InvoicingPeriod.Start)
	w.date("invoiceDeliveryPeriodEnd", inv.InvoicingPeriod.End)
	w.date("invoiceAccountingDeliveryDate", hu.AccountingDeliveryDate)
	w.flag("periodicalSettlement", hu.PeriodicalSettlement)
	w.flag("smallBusinessIndicator", hu.SmallBusiness)
	w.leafReq("currencyCode", inv.Currency)
	w.leafReq("exchangeRate", rateText(w.rate, 6))
	w.flag("utilitySettlementIndicator", hu.UtilitySettlement)
	w.flag("selfBillingIndicator", inv.TypeCode == "389" || hu.SelfBilling)
	w.leaf("paymentMethod", w.method)
	if len(inv.PaymentTerms) > 0 {
		w.date("paymentDate", inv.PaymentTerms[0].DueDate)
	}
	w.flag("cashAccountingIndicator", hu.CashAccounting)
	w.leafReq("invoiceAppearance", or(hu.Appearance, appearanceElectronic))
	w.conventional("conventionalInvoiceInfo", w.invoiceReferences())
	for _, d := range hu.AdditionalData {
		w.data("additionalInvoiceData", d)
	}
	w.end("invoiceDetail")
}

// invoiceReferences returns the references of the invoice: those of the
// national block, completed by the purchase order (BT-13), despatch advice
// (BT-16), contract (BT-12) and project (BT-11) references when their list
// is empty.
func (w *writer) invoiceReferences() *invoice.HungaryConventionalInfo {
	inv := w.inv
	var ci invoice.HungaryConventionalInfo
	if w.hu.ConventionalInfo != nil {
		ci = *w.hu.ConventionalInfo
	}
	add := func(l *[]string, v string) {
		if len(*l) == 0 && v != "" {
			*l = []string{v}
		}
	}
	add(&ci.OrderNumbers, inv.PurchaseOrderReference)
	add(&ci.DeliveryNotes, inv.DespatchAdviceReference)
	add(&ci.ContractNumbers, inv.ContractReference)
	add(&ci.ProjectNumbers, inv.ProjectReference)
	return &ci
}

// conventional writes the references of an invoice or of a line
// (ConventionalInvoiceInfoType) when it has some.
func (w *writer) conventional(name string, ci *invoice.HungaryConventionalInfo) {
	if ci == nil || isZero(ci) {
		return
	}
	w.start(name)
	for _, l := range conventionalLists {
		items := *l.field(ci)
		if len(items) == 0 {
			continue
		}
		w.start(l.list)
		for _, v := range items {
			w.leafReq(l.item, v)
		}
		w.end(l.list)
	}
	w.end(name)
}

// data writes an additional data (AdditionalDataType).
func (w *writer) data(name string, d invoice.HungaryData) {
	w.start(name)
	w.leafReq("dataName", d.Name)
	w.leafReq("dataDescription", d.Description)
	w.leafReq("dataValue", d.Value)
	w.end(name)
}

// lineNumber returns the number of a line identifier (BT-126) that is a
// positive integer (LineNumberType).
func lineNumber(id string) (int, bool) {
	n, err := strconv.Atoi(id)
	if err != nil || n < 1 || strconv.Itoa(n) != id {
		return 0, false
	}
	return n, true
}

// lines writes the lines of the invoice (LinesType), followed by the
// document level allowances and charges.
func (w *writer) lines() {
	inv := w.inv
	if len(inv.Lines) == 0 && len(inv.AllowancesCharges) == 0 {
		return
	}
	w.start("invoiceLines")
	w.leafReq("mergedItemIndicator", boolText(w.hu.MergedItems))
	last := 0
	for i := range inv.Lines {
		last = max(last, w.line(i, &inv.Lines[i]))
	}
	for i := range inv.AllowancesCharges {
		last++
		w.chargeLine(last, &inv.AllowancesCharges[i])
	}
	w.end("invoiceLines")
}

// unitsOf gives the unit of measure of the schema of the codes of UN/ECE
// Recommendation 20 that have one: those of units, and C62 (one) for
// PIECE.
var unitsOf = func() map[string]string {
	m := map[string]string{"C62": "PIECE"}
	for u, code := range units {
		m[code] = u
	}
	return m
}()

// unitOfMeasure returns the unit of measure of a line and its own unit:
// the own unit of the national block, the unit of the schema of the unit
// code (BT-130) or, for a code that has none, OWN and the code itself.
func unitOfMeasure(code, own string) (unit, ownUnit string) {
	switch {
	case own != "":
		return "OWN", own
	case code == "":
		return "", ""
	}
	if u, ok := unitsOf[code]; ok {
		return u, ""
	}
	return "OWN", code
}

// lineAmounts holds the amounts of a line to write.
type lineAmounts struct {
	category string
	rate     invoice.Decimal
	vat      invoice.HungaryVATRate
	reason   string

	net, vatAmount, gross          invoice.Decimal
	netHUF, vatAmountHUF, grossHUF invoice.Decimal
	exchange                       invoice.Decimal
}

// line writes the line l, the i-th of the invoice (LineType), and returns
// its number.
func (w *writer) line(i int, l *invoice.Line) int {
	hl := l.Hungary
	if hl == nil {
		hl = new(invoice.HungaryLine)
	}
	it := &l.Item
	num, ok := lineNumber(l.ID)
	if !ok {
		num = i + 1
		w.loseIf(l.ID != "", "BT-126")
	}
	exchange := w.rate
	if hl.ExchangeRate.IsSet() {
		exchange = hl.ExchangeRate
	}
	w.start("line")
	w.leafReq("lineNumber", strconv.Itoa(num))
	if hl.ModifiedLine != "" || hl.LineOperation != "" {
		w.start("lineModificationReference")
		w.leafReq("lineNumberReference", hl.ModifiedLine)
		w.leafReq("lineOperation", hl.LineOperation)
		w.end("lineModificationReference")
	}
	if len(hl.OtherLines) > 0 {
		w.start("referencesToOtherLines")
		for _, r := range hl.OtherLines {
			w.leafReq("referenceToOtherLine", r)
		}
		w.end("referencesToOtherLines")
	}
	if hl.Advance || w.inv.TypeCode == "386" {
		w.start("advanceData")
		w.leafReq("advanceIndicator", "true")
		if hl.AdvanceInvoice != "" || !hl.AdvancePaymentDate.IsZero() || hl.AdvanceExchangeRate.IsSet() {
			w.start("advancePaymentData")
			w.leafReq("advanceOriginalInvoice", hl.AdvanceInvoice)
			w.dateReq("advancePaymentDate", hl.AdvancePaymentDate)
			w.leafReq("advanceExchangeRate", rateText(hl.AdvanceExchangeRate, 6))
			w.end("advancePaymentData")
		}
		w.end("advanceData")
	}
	codes := hl.ProductCodes
	if len(codes) == 0 && it.SellerID != "" {
		codes = []invoice.HungaryProductCode{{Category: "OWN", OwnValue: it.SellerID}}
	}
	if len(codes) > 0 {
		w.start("productCodes")
		for _, pc := range codes {
			w.start("productCode")
			w.leafReq("productCodeCategory", pc.Category)
			w.leaf("productCodeValue", pc.Value)
			w.leaf("productCodeOwnValue", pc.OwnValue)
			w.end("productCode")
		}
		w.end("productCodes")
	}
	w.leafReq("lineExpressionIndicator", boolText(!hl.NoExpression))
	w.leaf("lineNatureIndicator", hl.Nature)
	w.leaf("lineDescription", it.Name)
	if hl.NoExpression {
		w.loseIf(l.Quantity.IsSet(), "BT-129")
		w.loseIf(l.UnitCode != "", "BT-130")
		w.loseIf(l.NetPrice.IsSet(), "BT-146")
	} else {
		w.leaf("quantity", quantity(w.sign(l.Quantity)))
		unit, own := unitOfMeasure(l.UnitCode, hl.UnitOfMeasureOwn)
		w.leaf("unitOfMeasure", unit)
		w.leaf("unitOfMeasureOwn", own)
		price := l.NetPrice
		if w.simplified {
			price = hl.UnitPrice
			if !price.IsSet() && l.NetPrice.IsSet() {
				price = withVAT(l.NetPrice, l.VATRate, max(2, l.NetPrice.Scale()))
			}
		}
		w.leaf("unitPrice", quantity(price))
		switch {
		case hl.UnitPriceHUF.IsSet():
			w.leaf("unitPriceHUF", quantity(hl.UnitPriceHUF))
		case price.IsSet() && w.forint:
			w.leaf("unitPriceHUF", quantity(price))
		case price.IsSet() && exchange.IsSet():
			w.leaf("unitPriceHUF", quantity(price.Mul(exchange).Round(min(10, max(2, price.Scale())))))
		}
	}
	w.discount(l)
	w.amounts(lineAmounts{
		category: l.VATCategoryCode, rate: l.VATRate, vat: hl.VAT,
		reason:    or(hl.VAT.Reason, w.breakdownReason(l.VATCategoryCode, l.VATRate)),
		net:       w.sign(l.NetAmount),
		vatAmount: hl.VATAmount, gross: hl.GrossAmount,
		netHUF: hl.NetAmountHUF, vatAmountHUF: hl.VATAmountHUF, grossHUF: hl.GrossAmountHUF,
		exchange: exchange,
	}, "BT-151")
	w.flag("intermediatedService", hl.Intermediated)
	if w.category == categoryAggregate {
		w.start("aggregateInvoiceLineData")
		w.leaf("lineExchangeRate", rateText(hl.ExchangeRate, 6))
		w.dateReq("lineDeliveryDate", l.DeliveryDate)
		w.end("aggregateInvoiceLineData")
	} else {
		w.loseIf(!l.DeliveryDate.IsZero(), "EXT Lines.DeliveryDate")
	}
	w.extensions(l.Extensions, "", "Lines["+strconv.Itoa(i)+"]: ", lineExtensions...)
	w.conventional("conventionalLineInfo", hl.ConventionalInfo)
	for _, d := range hl.AdditionalData {
		w.data("additionalLineData", d)
	}
	w.end("line")
	w.lineLosses(l)
	return num
}

// withVAT returns an amount increased by the VAT of rate, a percentage,
// rounded to scale decimals; the amount itself without rate.
func withVAT(amount, rate invoice.Decimal, scale int) invoice.Decimal {
	if !amount.IsSet() || !rate.IsSet() {
		return amount
	}
	vat := amount.Mul(rate).Div(invoice.DecimalFromInt(100), scale)
	return amount.Add(vat).Round(scale)
}

// discount writes the discount of a line (LineDiscountDataType): its first
// allowance (BG-27), whose percentage is written as a rate.
func (w *writer) discount(l *invoice.Line) {
	var first *invoice.AllowanceCharge
	for j := range l.AllowancesCharges {
		ac := &l.AllowancesCharges[j]
		switch {
		case ac.Charge:
			w.lose("BG-28")
		case first == nil:
			first = ac
		default:
			w.lose("BG-27")
		}
	}
	if first == nil {
		return
	}
	w.start("lineDiscountData")
	w.leaf("discountDescription", or(first.Reason, first.ReasonCode))
	w.leaf("discountValue", money(first.Amount))
	w.leaf("discountRate", rateText(fraction(first.Percentage), 4))
	w.end("lineDiscountData")
	w.loseIf(first.Reason != "" && first.ReasonCode != "", "BT-140")
	w.loseIf(first.BaseAmount.IsSet(), "BT-137")
}

// breakdownReason returns the exemption reason (BT-120), or its code
// (BT-121), of the VAT breakdown of a category and rate.
func (w *writer) breakdownReason(category string, rate invoice.Decimal) string {
	for i := range w.inv.VATBreakdown {
		vb := &w.inv.VATBreakdown[i]
		if vb.CategoryCode == category && (vb.Rate.IsSet() == rate.IsSet() && (!rate.IsSet() || vb.Rate.Equal(rate))) {
			return or(vb.ExemptionReason, vb.ExemptionReasonCode)
		}
	}
	return ""
}

// amounts writes the amounts of a line: those of a normal invoice
// (LineAmountsNormalType) or of a simplified one
// (LineAmountsSimplifiedType), whose amount with VAT is the national one
// or the net amount increased by its VAT. A line without amount nor VAT
// rate, which only modifies the data of another line, has none. term is
// the business term of the VAT category code.
func (w *writer) amounts(a lineAmounts, term string) {
	if !a.net.IsSet() && a.category == "" && !a.rate.IsSet() && isZero(&a.vat) &&
		!a.vatAmount.IsSet() && !a.gross.IsSet() && !a.netHUF.IsSet() && !a.vatAmountHUF.IsSet() && !a.grossHUF.IsSet() {
		return
	}
	if w.simplified {
		gross := a.gross
		if !gross.IsSet() {
			gross = withVAT(a.net, a.rate, 2)
		}
		w.start("lineAmountsSimplified")
		w.vatRate("lineVatRate", a.category, a.rate, a.vat, a.reason, term)
		w.leafReq("lineGrossAmountSimplified", money(gross))
		w.leafReq("lineGrossAmountSimplifiedHUF", w.inHUF(a.grossHUF, gross, a.exchange))
		w.end("lineAmountsSimplified")
		return
	}
	w.start("lineAmountsNormal")
	w.start("lineNetAmountData")
	w.leafReq("lineNetAmount", money(a.net))
	w.leafReq("lineNetAmountHUF", w.inHUF(a.netHUF, a.net, a.exchange))
	w.end("lineNetAmountData")
	w.vatRate("lineVatRate", a.category, a.rate, a.vat, a.reason, term)
	if a.vatAmount.IsSet() || a.vatAmountHUF.IsSet() {
		w.start("lineVatData")
		w.leafReq("lineVatAmount", money(a.vatAmount))
		w.leafReq("lineVatAmountHUF", w.inHUF(a.vatAmountHUF, a.vatAmount, a.exchange))
		w.end("lineVatData")
	}
	if a.gross.IsSet() || a.grossHUF.IsSet() {
		w.start("lineGrossAmountData")
		w.leafReq("lineGrossAmountNormal", money(a.gross))
		w.leafReq("lineGrossAmountNormalHUF", w.inHUF(a.grossHUF, a.gross, a.exchange))
		w.end("lineGrossAmountData")
	}
	w.end("lineAmountsNormal")
}

// exemptionCases gives the case of an exemption of the VAT categories of
// the exemptions whose national block gives none: an exemption in the
// public interest or by its nature (TAM), an intra-Community supply
// (KBAET), an export (EAM).
var exemptionCases = map[string]string{categoryExempt: "TAM", categoryIntraEU: "KBAET", categoryExport: "EAM"}

// caseOutOfScope is the case of a transaction out of scope whose national
// block gives none: outside the scope of VAT.
const caseOutOfScope = "ATK"

// vatRate writes a VAT rate (VatRateType) from a VAT category code, a rate
// and the national data of the rate: the mismatch, the absence of VAT
// charge or the margin scheme it gives, otherwise the rate or the VAT
// content of a simplified invoice, the domestic reverse charge, the
// exemption or the transaction out of scope of the category, with reason.
// term is the business term of the category, lost when Online Számla has
// no rate for it.
func (w *writer) vatRate(name, category string, rate invoice.Decimal, hv invoice.HungaryVATRate, reason, term string) {
	w.start(name)
	switch {
	case hv.AmountMismatch:
		w.start("vatAmountMismatch")
		w.leafReq("vatRate", rateText(fraction(rate), 4))
		w.leafReq("case", hv.Case)
		w.end("vatAmountMismatch")
	case hv.NoVATCharge:
		w.leafReq("noVatCharge", "true")
	case hv.MarginScheme != "":
		w.leafReq("marginSchemeIndicator", hv.MarginScheme)
	case category == categoryReverseCharge:
		w.leafReq("vatDomesticReverseCharge", "true")
	case exemptionCases[category] != "":
		w.start("vatExemption")
		w.leafReq("case", or(hv.Case, exemptionCases[category]))
		w.leafReq("reason", reason)
		w.end("vatExemption")
	case category == categoryOutOfScope:
		w.start("vatOutOfScope")
		w.leafReq("case", or(hv.Case, caseOutOfScope))
		w.leafReq("reason", reason)
		w.end("vatOutOfScope")
	case w.simplified:
		content := hv.Content
		if !content.IsSet() && rate.IsSet() {
			content = vatContent(rate)
		}
		w.leafReq("vatContent", rateText(content, 4))
		w.loseIf(category != "" && category != categoryStandard && category != categoryZero, term)
	default:
		w.leafReq("vatPercentage", rateText(fraction(rate), 4))
		w.loseIf(category != "" && category != categoryStandard && category != categoryZero, term)
	}
	w.end(name)
}

// chargeLine writes a document level allowance or charge (BG-20, BG-21) as
// the line num, without quantity, whose net amount is the amount of the
// charge, negative for an allowance.
func (w *writer) chargeLine(num int, ac *invoice.AllowanceCharge) {
	net := ac.Amount
	if !ac.Charge && net.IsSet() {
		net = net.Neg()
	}
	w.start("line")
	w.leafReq("lineNumber", strconv.Itoa(num))
	w.leafReq("lineExpressionIndicator", "false")
	w.leaf("lineDescription", or(ac.Reason, ac.ReasonCode))
	term, base, percentage, code := "BT-95", "BT-93", "BT-94", "BT-98"
	if ac.Charge {
		term, base, percentage, code = "BT-102", "BT-100", "BT-101", "BT-105"
	}
	w.amounts(lineAmounts{
		category: ac.VATCategoryCode, rate: ac.VATRate,
		reason: w.breakdownReason(ac.VATCategoryCode, ac.VATRate),
		net:    w.sign(net), exchange: w.rate,
	}, term)
	w.end("line")
	w.loseIf(ac.BaseAmount.IsSet(), base)
	w.loseIf(ac.Percentage.IsSet(), percentage)
	w.loseIf(ac.Reason != "" && ac.ReasonCode != "", code)
}

// lineLosses records the data of the line l that Online Számla cannot
// carry.
func (w *writer) lineLosses(l *invoice.Line) {
	it := &l.Item
	w.loseIf(l.Note != "", "BT-127")
	w.loseIf(!l.ObjectIdentifier.IsZero(), "BT-128")
	w.loseIf(l.OrderLineReference != "" || l.OrderReference != "", "BT-132")
	w.loseIf(l.AccountingReference != "", "BT-133")
	w.loseIf(!l.Period.Start.IsZero() || !l.Period.End.IsZero(), "BG-26")
	w.loseIf(l.PriceDiscount.IsSet() && !l.PriceDiscount.IsZero(), "BT-147")
	w.loseIf(l.GrossPrice.IsSet(), "BT-148")
	w.loseIf(l.PriceBaseQuantity.IsSet() && !l.PriceBaseQuantity.Equal(invoice.DecimalFromInt(1)), "BT-149")
	w.loseIf(l.PriceBaseQuantityUnit != "" && l.PriceBaseQuantityUnit != l.UnitCode, "BT-150")
	w.loseIf(it.Description != "", "BT-154")
	w.loseIf(it.BuyerID != "", "BT-156")
	w.loseIf(!it.GlobalID.IsZero(), "BT-157")
	w.loseIf(len(it.Classifications) > 0, "BT-158")
	w.loseIf(it.OriginCountry != "", "BT-159")
	w.loseIf(len(it.Attributes) > 0, "BG-32")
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

// summary writes the summary of the invoice (SummaryType): the summary by
// VAT rate of a normal or aggregate invoice, or of a simplified one, and
// the total with VAT.
func (w *writer) summary() {
	inv, hu := w.inv, w.hu
	t := &inv.Totals
	w.start("invoiceSummary")
	if w.simplified {
		for i := range inv.VATBreakdown {
			vb := &inv.VATBreakdown[i]
			hv := vbHU(vb)
			gross := hv.GrossAmount
			if !gross.IsSet() && vb.TaxableAmount.IsSet() {
				gross = w.sign(vb.TaxableAmount.Add(orZero(vb.TaxAmount)))
			}
			w.start("summarySimplified")
			w.vatRate("vatRate", vb.CategoryCode, vb.Rate, hv.VAT, or(vb.ExemptionReason, vb.ExemptionReasonCode), "BT-118")
			w.leafReq("vatContentGrossAmount", money(gross))
			w.leafReq("vatContentGrossAmountHUF", w.inHUF(hv.GrossAmountHUF, gross, w.rate))
			w.end("summarySimplified")
			w.loseIf(vb.ExemptionReason != "" && vb.ExemptionReasonCode != "", "BT-121")
		}
	} else {
		w.start("summaryNormal")
		for i := range inv.VATBreakdown {
			vb := &inv.VATBreakdown[i]
			hv := vbHU(vb)
			net, tax := w.sign(vb.TaxableAmount), w.sign(vb.TaxAmount)
			w.start("summaryByVatRate")
			w.vatRate("vatRate", vb.CategoryCode, vb.Rate, hv.VAT, or(vb.ExemptionReason, vb.ExemptionReasonCode), "BT-118")
			w.start("vatRateNetData")
			w.leafReq("vatRateNetAmount", money(net))
			w.leafReq("vatRateNetAmountHUF", w.inHUF(hv.NetAmountHUF, net, w.rate))
			w.end("vatRateNetData")
			w.start("vatRateVatData")
			w.leafReq("vatRateVatAmount", money(tax))
			w.leafReq("vatRateVatAmountHUF", w.inHUF(hv.VATAmountHUF, tax, w.rate))
			w.end("vatRateVatData")
			if hv.GrossAmount.IsSet() || hv.GrossAmountHUF.IsSet() {
				w.start("vatRateGrossData")
				w.leafReq("vatRateGrossAmount", money(hv.GrossAmount))
				w.leafReq("vatRateGrossAmountHUF", w.inHUF(hv.GrossAmountHUF, hv.GrossAmount, w.rate))
				w.end("vatRateGrossData")
			}
			w.end("summaryByVatRate")
			w.loseIf(vb.ExemptionReason != "" && vb.ExemptionReasonCode != "", "BT-121")
		}
		net, tax := w.sign(t.TaxBasisTotal), w.sign(t.TaxTotal)
		w.leafReq("invoiceNetAmount", money(net))
		w.leafReq("invoiceNetAmountHUF", w.inHUF(hu.NetAmountHUF, net, w.rate))
		w.leafReq("invoiceVatAmount", money(tax))
		var taxHUF invoice.Decimal
		if inv.TaxCurrency == currencyHUF {
			taxHUF = w.sign(t.TaxTotalInTaxCurrency)
		}
		w.leafReq("invoiceVatAmountHUF", w.inHUF(taxHUF, tax, w.rate))
		w.end("summaryNormal")
	}
	if t.GrandTotal.IsSet() || hu.GrossAmountHUF.IsSet() {
		gross := w.sign(t.GrandTotal)
		w.start("summaryGrossData")
		w.leafReq("invoiceGrossAmount", money(gross))
		w.leafReq("invoiceGrossAmountHUF", w.inHUF(hu.GrossAmountHUF, gross, w.rate))
		w.end("summaryGrossData")
	}
	w.end("invoiceSummary")
}

// vbHU returns the national block of a VAT breakdown, never nil.
func vbHU(vb *invoice.VATBreakdown) *invoice.HungaryVAT {
	if vb.Hungary != nil {
		return vb.Hungary
	}
	return new(invoice.HungaryVAT)
}

// orZero returns d, or 0 when it is not set.
func orZero(d invoice.Decimal) invoice.Decimal {
	if d.IsSet() {
		return d
	}
	return invoice.DecimalFromInt(0)
}

// unwritten records the EN 16931 data of the invoice that Online Számla
// cannot carry.
func (w *writer) unwritten() {
	inv := w.inv
	switch inv.TypeCode {
	case "", "380", "384", "386", "389":
	default:
		w.lose("BT-3")
	}
	w.loseIf(len(inv.Notes) > 0, "BG-1")
	w.loseIf(!inv.TaxPointDate.IsZero(), "BT-7")
	w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	w.loseIf(inv.BuyerReference != "", "BT-10")
	w.loseIf(inv.ProjectName != "", "EXT ProjectName")
	w.loseIf(inv.SalesOrderReference != "", "BT-14")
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
	w.loseIf(inv.TaxCurrency != "" && inv.TaxCurrency != currencyHUF, "BT-6")
	w.loseIf(inv.TaxCurrency != currencyHUF && inv.Totals.TaxTotalInTaxCurrency.IsSet(), "BT-111")
	w.loseIf(inv.InvoicingPeriod.Description != "", "EXT InvoicingPeriod.Description")
	w.loseIf(!inv.Payee.IsZero(), "BG-10")
	w.loseIf(!inv.ShipTo.IsZero(), "BG-13")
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
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	w.loseIf(inv.Totals.PaidAmount.IsSet() && !inv.Totals.PaidAmount.IsZero(), "BT-113")
	w.loseIf(inv.Totals.RoundingAmount.IsSet() && !inv.Totals.RoundingAmount.IsZero(), "BT-114")
	w.loseIf(inv.Language != "", "EXT Language")
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.HasPrefix(e, "EXT Hungary.") && !strings.Contains(e, ".Hungary.") {
			w.lose(e)
		}
	}
}
