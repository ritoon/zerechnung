package ksef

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
	// that FA(3), or FA_RR(1), cannot carry. Without Strict such data is
	// omitted.
	Strict bool
}

// LossError is returned by Marshal in strict mode when the invoice holds data
// that FA(3), or FA_RR(1) for a VAT RR invoice, cannot carry.
type LossError struct {
	// Terms lists the business terms that would be lost: "BT-10",
	// "BG-1"…, "EXT <Field>" for the data of the model outside EN 16931
	// and "EXT <Role>.<Field>" for party data. An extension (see
	// invoice.Extension) is reported as "EXT " followed by its entry in
	// Invoice.Unmodeled, the data of the national blocks of another country
	// as NationalData lists it.
	Terms []string

	version string // the logical structure written, SchemaVersion when empty
}

// Error lists the business terms that would be lost.
func (e *LossError) Error() string {
	v := e.version
	if v == "" {
		v = SchemaVersion
	}
	return "ksef: " + v + " cannot carry " + strconv.Itoa(len(e.Terms)) + " business terms: " + strings.Join(e.Terms, ", ")
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Marshal writes inv as a structured invoice FA(3) (Faktura), the invoice
// that a Polish seller issues in the KSeF. It writes the invoice only: its
// sending to the KSeF (the sessions and tokens of its API), its KSeF number
// and its QR codes are not written.
//
// The elements are written in the order of the schema. Each value comes from
// the national blocks of the invoice (see invoice.Poland) when they hold it,
// and is otherwise derived from the EN 16931 fields, as the documentation of
// the package describes it: the kind of invoice from the type code (BT-3),
// the totals by group of rates (P_13_x, P_14_x) from the VAT breakdown, the
// rate codes of the lines (P_12) from their VAT category and rate, the
// annotations from the type code and the VAT categories, the form of
// payment from the payment means type code (BT-81). A credit note (381 and
// the other codes that invoice.IsCreditNoteType recognizes) is written as a
// correction (KOR) whose quantities and amounts are negative, as FA(3)
// writes a reduction; its type code is lost.
//
// Mandatory elements are always written, empty when the invoice has no value
// for them, so that a validator reports the missing value; the date and time
// of generation (DataWytworzeniaFa) is the issue date at midnight UTC when
// the national block gives none.
//
// The data that FA(3) cannot carry is omitted, or reported by a *LossError
// with MarshalOptions.Strict: among others the buyer reference (BT-10), the
// project reference (BT-11), the additional documents (BG-24), the contact
// persons (BT-41, BT-56), the electronic addresses (BT-34, BT-49), the
// seller tax representative (BG-11), the delivery information (BG-13), the
// document level allowances and charges (BG-20, BG-21), the line notes
// (BT-127), the item descriptions and attributes, the data of the EXTENDED
// profile, the national blocks of other countries and the extensions that
// the schema does not place, whatever the syntax they were read from.
//
// An invoice whose kind (invoice.Poland.Kind) is VAT_RR or KOR_VAT_RR (see
// IsRR) is written as a VAT RR invoice FA_RR(1), as the documentation of
// the package describes it.
func Marshal(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	if inv == nil {
		return nil, errors.New("ksef: nil invoice")
	}
	var o MarshalOptions
	if opts != nil {
		o = *opts
	}
	pl := inv.Poland
	if pl == nil {
		pl = new(invoice.Poland)
	}
	w := writer{
		b:       make([]byte, 0, 4000+800*len(inv.Lines)),
		indent:  o.Indent,
		inv:     inv,
		pl:      pl,
		written: map[string]int{},
		rr:      IsRR(pl.Kind),
	}
	w.negate = invoice.IsCreditNoteType(inv.TypeCode)
	w.b = append(w.b, xmlDeclaration...)
	w.b = append(w.b, "<Faktura"...)
	if w.rr {
		w.attr("xmlns", NamespaceRR)
		w.b = append(w.b, '>')
		w.depth++
		w.writeRR()
	} else {
		w.attr("xmlns", Namespace)
		w.b = append(w.b, '>')
		w.depth++
		w.header()
		w.party("Podmiot1", &inv.Seller, roleSeller, "Seller: ")
		w.party("Podmiot2", &inv.Buyer, roleBuyer, "Buyer: ")
		if !inv.Payee.IsZero() {
			w.party("Podmiot3", inv.Payee, rolePayee, "Payee: ")
		}
		w.extensions(inv.Extensions, "", "", "Podmiot3", "PodmiotUpowazniony")
		w.fa()
		w.footer()
		w.extensions(inv.Extensions, "", "", "Zalacznik")
	}
	w.end("Faktura")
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
		e := &LossError{Terms: w.losses}
		if w.rr {
			e.version = SchemaVersionRR
		}
		return nil, e
	}
	return w.b, nil
}

// writer appends XML to a byte slice.
type writer struct {
	b      []byte
	depth  int
	indent bool

	inv *invoice.Invoice
	pl  *invoice.Poland // national block, never nil

	negate bool // a credit note, written with negative amounts
	rr     bool // a VAT RR invoice, written in FA_RR(1)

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

// flag writes an indicator whose only value is 1 (TWybor1) when it holds.
func (w *writer) flag(name string, v bool) {
	if v {
		w.leafReq(name, "1")
	}
}

// choice writes an indicator 1 (yes) or 2 (no) (TWybor1_2).
func (w *writer) choice(name string, v bool) {
	if v {
		w.leafReq(name, "1")
	} else {
		w.leafReq(name, "2")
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

// amount returns an amount (TKwotowy, at most two decimals), "" when d is
// not set.
func amount(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.Round(min(d.Scale(), 2)).String()
}

// price returns a unit price (TKwotowy2, at most eight decimals), "" when d
// is not set.
func price(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.Round(min(d.Scale(), 8)).String()
}

// quantity returns a quantity or a rate (TIlosci, at most six decimals),
// "" when d is not set.
func quantity(d invoice.Decimal) string {
	if !d.IsSet() {
		return ""
	}
	return d.Round(min(d.Scale(), 6)).String()
}

// neg returns d negated when cond holds.
func neg(d invoice.Decimal, cond bool) invoice.Decimal {
	if cond && d.IsSet() {
		return d.Neg()
	}
	return d
}

// lose records a business term that FA(3) cannot carry.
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

// extensions writes the extensions of exts at path whose element is one of
// names, an element of the namespace of FA(3) that Parse kept, in the order
// of names; prefix is the name of the value that holds them in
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

// hasExtension reports whether exts holds an element named name at path,
// which extensions writes.
func hasExtension(exts []invoice.Extension, path, name string) bool {
	for i := range exts {
		if e := &exts[i]; !e.IsAttr() && e.Path == path && ownElement(e.XML, name) {
			return true
		}
	}
	return false
}

// ownElement reports whether xml is an element named name of the namespace
// of FA(3), as Parse keeps it: without prefix nor namespace declaration.
func ownElement(xml, name string) bool {
	rest, ok := strings.CutPrefix(xml, "<"+name)
	if !ok || rest == "" || rest[0] != '>' && rest[0] != ' ' {
		return false
	}
	tag, _, _ := strings.Cut(rest, ">")
	return !strings.Contains(tag, "xmlns")
}

// header writes the header (Naglowek), of FA(3) or of FA_RR(1).
func (w *writer) header() {
	code, system, schema, variant := formCode, systemCode, schemaVariant, formVariant
	if w.rr {
		code, system, schema, variant = formCodeRR, systemCodeRR, schemaVariantRR, formVariantRR
	}
	w.start("Naglowek")
	w.newline()
	w.b = append(w.b, "<KodFormularza"...)
	w.attr("kodSystemowy", system)
	w.attr("wersjaSchemy", schema)
	w.b = append(w.b, '>')
	w.b = append(w.b, code...)
	w.b = append(w.b, "</KodFormularza>"...)
	w.leafReq("WariantFormularza", variant)
	created := w.pl.Created
	if created == "" && !w.inv.IssueDate.IsZero() {
		created = w.inv.IssueDate.String() + "T00:00:00Z"
	}
	w.leafReq("DataWytworzeniaFa", created)
	w.leaf("SystemInfo", w.pl.SystemInfo)
	w.end("Naglowek")
}

// partyTerms gives the business terms of the fields of a party that FA(3)
// does not carry, by role; the fields of the other roles are reported as
// "EXT <Role>.<Field>".
var partyTerms = map[string]map[string]string{
	roleSeller: {"IDs": "BT-29", "LegalRegistration": "BT-30", "TradingName": "BT-28", "ElectronicAddress": "BT-34",
		"Description": "BT-33", "VATID": "BT-31", "Contact.PersonName": "BT-41", "Contact.DepartmentName": "BT-41"},
	roleBuyer: {"IDs": "BT-46", "LegalRegistration": "BT-47", "TradingName": "BT-45", "ElectronicAddress": "BT-49",
		"VATID": "BT-48", "Contact.PersonName": "BT-56", "Contact.DepartmentName": "BT-56"},
	rolePayee: {"IDs": "BT-60", "LegalRegistration": "BT-61"},
}

// partyLoss records a field of the party of role as lost.
func (w *writer) partyLoss(role, field string) {
	if t, ok := partyTerms[role][field]; ok {
		w.lose(t)
		return
	}
	w.lose("EXT " + role + "." + field)
}

// nipOf returns the Polish tax identifier (NIP) of a party: its tax
// registration identifier, or its Polish VAT identifier without the
// country code.
func nipOf(p *invoice.Party) string {
	if p.TaxRegistrationID != "" {
		return p.TaxRegistrationID
	}
	if s, ok := strings.CutPrefix(p.VATID, "PL"); ok {
		return s
	}
	return ""
}

// party writes a party: the seller (Podmiot1), the buyer (Podmiot2) or the
// payee, as a factor (Podmiot3 of role 1); prefix is the name of the party
// in Invoice.Unmodeled.
func (w *writer) party(name string, p *invoice.Party, role, prefix string) {
	pp := p.Poland
	if pp == nil {
		pp = new(invoice.PolandParty)
	}
	exts := p.Extensions
	nip := nipOf(p)
	// The identifiers of the party: the first without scheme is the other
	// tax identifier (NrID) of the buyer and of the factor, the first GLN
	// that of its address.
	var nrID, gln string
	for _, id := range p.IDs {
		switch {
		case id.Scheme == "" && nrID == "" && role != roleSeller:
			nrID = id.ID
		case id.Scheme == schemeGLN && gln == "":
			gln = id.ID
		default:
			w.partyLoss(role, "IDs")
		}
	}
	w.start(name)
	if role == rolePayee {
		w.leaf("IDNabywcy", pp.BuyerID)
	}
	if role == roleSeller && p.VATID != "" && len(p.VATID) > 2 && p.VATID[2:] == nip {
		w.leaf("PrefiksPodatnika", p.VATID[:2])
	} else {
		w.loseIf(role == roleSeller && p.VATID != "" && p.VATID != "PL"+nip, "BT-31")
	}
	w.leaf("NrEORI", pp.EORI)
	w.start("DaneIdentyfikacyjne")
	if role == roleSeller {
		w.leafReq("NIP", nip)
		w.leafReq("Nazwa", p.Name)
	} else {
		switch {
		case nip != "":
			w.leaf("NIP", nip)
			w.loseIf(p.VATID != "" && p.VATID != "PL"+nip, partyTermOf(role, "VATID"))
			w.loseIf(nrID != "", partyTermOf(role, "IDs"))
		case len(p.VATID) > 2:
			w.leafReq("KodUE", p.VATID[:2])
			w.leafReq("NrVatUE", p.VATID[2:])
			w.loseIf(nrID != "", partyTermOf(role, "IDs"))
		case nrID != "":
			w.leaf("KodKraju", pp.IDCountry)
			w.leafReq("NrID", nrID)
		default:
			w.leafReq("BrakID", "1")
		}
		w.leaf("Nazwa", p.Name)
	}
	w.end("DaneIdentyfikacyjne")
	if role == roleSeller || !p.Address.IsZero() || gln != "" {
		w.address("Adres", &p.Address, gln)
	}
	w.extensions(exts, "", prefix, "AdresKoresp")
	if c := p.Contact; c != nil && (c.Email != "" || c.Phone != "") {
		w.start("DaneKontaktowe")
		w.leaf("Email", c.Email)
		w.leaf("Telefon", c.Phone)
		w.end("DaneKontaktowe")
	}
	w.extensions(exts, "", prefix, "DaneKontaktowe")
	switch role {
	case roleSeller:
		w.leaf("StatusInfoPodatnika", pp.Status)
	case roleBuyer:
		w.leaf("NrKlienta", pp.CustomerNumber)
		w.leaf("IDNabywcy", pp.BuyerID)
		w.choice("JST", pp.LocalGovernment)
		w.choice("GV", pp.VATGroup)
	case rolePayee:
		w.leafReq("Rola", roleFactor)
		w.leaf("NrKlienta", pp.CustomerNumber)
	}
	w.end(name)
	w.partyLosses(p, role)
	w.loseIf(role == roleSeller && p.Poland != nil && (p.Poland.CustomerNumber != "" || p.Poland.BuyerID != ""), "EXT Seller.Poland")
	w.loseIf(role != roleBuyer && p.Poland != nil && (p.Poland.LocalGovernment || p.Poland.VATGroup), "EXT "+role+".Poland")
	w.loseIf(role != roleSeller && p.Poland != nil && p.Poland.Status != "", "EXT "+role+".Poland.Status")
}

// partyTermOf returns the business term of a field of the party of role,
// as partyLoss records it.
func partyTermOf(role, field string) string {
	if t, ok := partyTerms[role][field]; ok {
		return t
	}
	return "EXT " + role + "." + field
}

// partyLosses records the EN 16931 data of a party that neither FA(3) nor
// FA_RR(1) carries.
func (w *writer) partyLosses(p *invoice.Party, role string) {
	w.loseIf(p.Description != "", partyTermOf(role, "Description"))
	w.loseIf(!p.LegalRegistration.IsZero(), partyTermOf(role, "LegalRegistration"))
	w.loseIf(p.TradingName != "", partyTermOf(role, "TradingName"))
	w.loseIf(!p.ElectronicAddress.IsZero(), partyTermOf(role, "ElectronicAddress"))
	if c := p.Contact; c != nil {
		w.loseIf(c.PersonName != "", partyTermOf(role, "Contact.PersonName"))
		w.loseIf(c.DepartmentName != "", partyTermOf(role, "Contact.DepartmentName"))
	}
}

// address writes an address (TAdres): the country, the first line, the
// other lines, postal code, city and subdivision joined in the second line,
// and the GLN.
func (w *writer) address(name string, a *invoice.Address, gln string) {
	w.start(name)
	w.leafReq("KodKraju", a.CountryCode)
	line1, line2 := addressLines(a)
	w.leafReq("AdresL1", line1)
	w.leaf("AdresL2", line2)
	w.leaf("GLN", gln)
	w.end(name)
}

// addressLines returns the two lines of an address of FA(3): the first
// line of the model, and its other lines, its postal code and city and its
// subdivision, joined by ", ". The second line becomes the first when the
// address has none.
func addressLines(a *invoice.Address) (line1, line2 string) {
	var rest []string
	city := strings.TrimSpace(a.PostCode + " " + a.City)
	for _, s := range []string{a.Line2, a.Line3, city, a.CountrySubdivision} {
		if s != "" {
			rest = append(rest, s)
		}
	}
	line1, line2 = a.Line1, strings.Join(rest, ", ")
	if line1 == "" {
		line1, line2 = line2, ""
	}
	return line1, line2
}

// kind returns the kind of invoice (RodzajFaktury): the one of the national
// block, otherwise the one of the type code.
func (w *writer) kind() string {
	if w.pl.Kind != "" {
		return w.pl.Kind
	}
	switch code := w.inv.TypeCode; {
	case code == invoice.TypeCorrectedInvoice || w.negate:
		return kindCorrection
	case code == invoice.TypePrepaymentInvoice:
		return kindAdvance
	}
	return kindVAT
}

// fa writes the data of the invoice (Fa).
func (w *writer) fa() {
	inv, pl := w.inv, w.pl
	exts := inv.Extensions
	w.start("Fa")
	w.leafReq("KodWaluty", inv.Currency)
	w.dateReq("P_1", inv.IssueDate)
	w.leaf("P_1M", pl.IssuePlace)
	w.leafReq("P_2", inv.Number)
	w.leaf("WZ", inv.DespatchAdviceReference)
	w.extensions(exts, "Fa", "", "WZ")
	switch p := inv.InvoicingPeriod; {
	case !inv.DeliveryDate.IsZero():
		w.date("P_6", inv.DeliveryDate)
		w.loseIf(!p.Start.IsZero() || !p.End.IsZero(), "BG-14")
	case !p.Start.IsZero() || !p.End.IsZero():
		w.start("OkresFa")
		w.dateReq("P_6_Od", p.Start)
		w.dateReq("P_6_Do", p.End)
		w.end("OkresFa")
	}
	w.totals()
	w.leafReq("P_15", amount(neg(inv.Totals.GrandTotal, w.negate)))
	w.leaf("KursWalutyZ", quantity(pl.AdvanceExchangeRate))
	w.annotations()
	w.leafReq("RodzajFaktury", w.kind())
	w.correction()
	w.extensions(exts, "Fa", "", "ZaliczkaCzesciowa")
	w.flag("FP", pl.ReceiptInvoice)
	w.flag("TP", pl.RelatedParties)
	w.extensions(exts, "Fa", "", "DodatkowyOpis", "FakturaZaliczkowa", "ZwrotAkcyzy")
	for i := range inv.Lines {
		w.line(i, &inv.Lines[i])
	}
	w.extensions(exts, "Fa", "", "Rozliczenie")
	w.payment()
	w.transaction()
	w.extensions(exts, "Fa", "", "Zamowienie")
	w.end("Fa")
}

// groupTotals are the totals of a group of rates.
type groupTotals struct {
	net, vat, vatPLN invoice.Decimal
	set              bool
}

// totals writes the totals by group of rates (P_13_x, P_14_x, P_14_xW),
// sums of the VAT breakdowns of each group.
func (w *writer) totals() {
	sums := map[string]*groupTotals{}
	add := func(sum *invoice.Decimal, d invoice.Decimal) {
		if d.IsSet() {
			*sum = sum.Add(neg(d, w.negate))
		}
	}
	for i := range w.inv.VATBreakdown {
		vb := &w.inv.VATBreakdown[i]
		g := groupOf(vb)
		if g == "" {
			w.lose("BT-118")
			g = "1"
		}
		if vb.CategoryCode == invoice.VATStandard && g == "1" && rateCode(vb.CategoryCode, vb.Rate) != "23" && rateCode(vb.CategoryCode, vb.Rate) != "22" &&
			(vb.Poland == nil || vb.Poland.Group == "") {
			w.lose("BT-119")
		}
		s := sums[g]
		if s == nil {
			s = new(groupTotals)
			sums[g] = s
		}
		s.set = true
		add(&s.net, vb.TaxableAmount)
		add(&s.vat, vb.TaxAmount)
		if vb.Poland != nil {
			add(&s.vatPLN, vb.Poland.TaxAmountPLN)
		}
		w.breakdownLosses(vb, g)
	}
	for _, g := range groups {
		s := sums[g.id]
		if s == nil {
			continue
		}
		w.leafReq(g.net, amount(s.net))
		switch {
		case g.id == "5":
			if !s.vat.IsZero() {
				w.leaf(g.vat, amount(s.vat))
			}
		case g.vat != "":
			w.leafReq(g.vat, amount(s.vat))
		default:
			w.loseIf(s.vat.IsSet() && !s.vat.IsZero(), "BT-117")
		}
		if g.vatPLN != "" {
			w.leaf(g.vatPLN, amount(s.vatPLN))
		} else {
			w.loseIf(s.vatPLN.IsSet(), "EXT VATBreakdown.Poland.TaxAmountPLN")
		}
	}
}

// breakdownLosses records the data of a VAT breakdown of group g that
// FA(3) does not carry: the exemption reason and its code, but for the
// exemption of group 7 (Zwolnienie) and the codes that the group implies.
func (w *writer) breakdownLosses(vb *invoice.VATBreakdown, g string) {
	implied := ""
	for _, gr := range groups {
		if gr.id == g {
			implied = gr.reason
		}
	}
	switch g {
	case "7":
		// The exemption reason is the text of Zwolnienie.
		if w.pl.Exemption != nil {
			w.loseIf(vb.ExemptionReason != "" && vb.ExemptionReason != w.pl.Exemption.Text, "BT-120")
		}
		w.loseIf(vb.ExemptionReason != "" && vb.ExemptionReasonCode != "", "BT-121")
		return
	case "11":
		implied = vb.ExemptionReasonCode
		if m := w.margin(); m != "" {
			implied = marginReasons[m]
		}
	}
	w.loseIf(vb.ExemptionReason != "", "BT-120")
	w.loseIf(vb.ExemptionReasonCode != "" && vb.ExemptionReasonCode != implied, "BT-121")
}

// margin returns the margin scheme of the invoice: the one of the national
// block, otherwise the one of the exemption reason code of its first VAT
// breakdown of the margin schemes.
func (w *writer) margin() string {
	if w.pl.Margin != "" {
		return w.pl.Margin
	}
	for i := range w.inv.VATBreakdown {
		vb := &w.inv.VATBreakdown[i]
		for m, c := range marginReasons {
			if vb.CategoryCode == invoice.VATExempt && vb.ExemptionReasonCode == c {
				return m
			}
		}
	}
	return ""
}

// exemption returns the exemption from VAT of the invoice: the one of the
// national block, otherwise the exemption reason, or its code, of its first
// exempt VAT breakdown (group 7), under the Polish law. nil when the
// invoice has none.
func (w *writer) exemption() *invoice.PolandExemption {
	if w.pl.Exemption != nil {
		return w.pl.Exemption
	}
	for i := range w.inv.VATBreakdown {
		vb := &w.inv.VATBreakdown[i]
		if groupOf(vb) == "7" {
			text := vb.ExemptionReason
			if text == "" {
				text = vb.ExemptionReasonCode
			}
			return &invoice.PolandExemption{Basis: "A", Text: text}
		}
	}
	return nil
}

// reverseCharge reports whether the invoice has a VAT breakdown or a line
// under the domestic reverse charge (category AE, rate code oo).
func (w *writer) reverseCharge() bool {
	for i := range w.inv.VATBreakdown {
		if groupOf(&w.inv.VATBreakdown[i]) == "10" {
			return true
		}
	}
	for i := range w.inv.Lines {
		if l := &w.inv.Lines[i]; l.VATCategoryCode == invoice.VATReverseCharge && (l.Poland == nil || l.Poland.RateCode == "") {
			return true
		}
	}
	return false
}

// annotations writes the annotations (Adnotacje).
func (w *writer) annotations() {
	pl := w.pl
	w.start("Adnotacje")
	w.choice("P_16", pl.CashAccounting)
	w.choice("P_17", pl.SelfBilling || w.inv.TypeCode == invoice.TypeSelfBilledInvoice)
	w.choice("P_18", pl.ReverseCharge || w.reverseCharge())
	w.choice("P_18A", pl.SplitPayment)
	w.start("Zwolnienie")
	if e := w.exemption(); e != nil {
		w.leafReq("P_19", "1")
		basis := e.Basis
		switch basis {
		case "A", "B", "C":
		default:
			basis = "A"
		}
		w.leafReq("P_19"+basis, e.Text)
	} else {
		w.leafReq("P_19N", "1")
	}
	w.end("Zwolnienie")
	if hasExtension(w.inv.Extensions, "Fa/Adnotacje", "NoweSrodkiTransportu") {
		w.extensions(w.inv.Extensions, "Fa/Adnotacje", "", "NoweSrodkiTransportu")
	} else {
		w.start("NoweSrodkiTransportu")
		w.leafReq("P_22N", "1")
		w.end("NoweSrodkiTransportu")
	}
	w.choice("P_23", pl.Triangulation)
	w.start("PMarzy")
	if m := w.margin(); m != "" {
		w.leafReq("P_PMarzy", "1")
		w.leafReq("P_PMarzy_"+m, "1")
	} else {
		w.leafReq("P_PMarzyN", "1")
	}
	w.end("PMarzy")
	w.end("Adnotacje")
}

// correction writes the data of a correction: its reason and type, the
// corrected invoices (the preceding invoice references, BG-3), the period
// and the number that it corrects.
func (w *writer) correction() {
	inv, pl := w.inv, w.pl
	exts := inv.Extensions
	if pl.CorrectionReason == "" && pl.CorrectionType == "" && len(inv.PrecedingInvoices) == 0 && pl.CorrectedPeriod == "" && pl.CorrectedNumber == "" {
		w.extensions(exts, "Fa", "", "Podmiot1K", "Podmiot2K", "P_15ZK", "KursWalutyZK")
		return
	}
	w.leaf("PrzyczynaKorekty", pl.CorrectionReason)
	w.leaf("TypKorekty", pl.CorrectionType)
	w.correctedInvoices()
	w.leaf("OkresFaKorygowanej", pl.CorrectedPeriod)
	w.leaf("NrFaKorygowany", pl.CorrectedNumber)
	w.extensions(exts, "Fa", "", "Podmiot1K", "Podmiot2K", "P_15ZK", "KursWalutyZK")
}

// correctedInvoices writes the data of the corrected invoices
// (DaneFaKorygowanej), the preceding invoice references (BG-3), at least
// one, as the schema requires it in the data of a correction.
func (w *writer) correctedInvoices() {
	inv := w.inv
	for i := range inv.PrecedingInvoices {
		ref := &inv.PrecedingInvoices[i]
		prefix := "PrecedingInvoices[" + strconv.Itoa(i) + "]: "
		w.start("DaneFaKorygowanej")
		w.dateReq("DataWystFaKorygowanej", ref.IssueDate)
		w.leafReq("NrFaKorygowanej", ref.ID)
		if ref.Poland != nil && ref.Poland.KSeFNumber != "" {
			w.leafReq("NrKSeF", "1")
			w.leafReq("NrKSeFFaKorygowanej", ref.Poland.KSeFNumber)
		} else {
			w.leafReq("NrKSeFN", "1")
		}
		w.end("DaneFaKorygowanej")
		w.extensions(ref.Extensions, "", prefix)
		w.loseIf(ref.TypeCode != "", "EXT PrecedingInvoices.TypeCode")
		w.loseIf(ref.LineID != "", "EXT PrecedingInvoices.LineID")
		w.loseIf(ref.Croatia != nil || ref.Austria != nil, "EXT PrecedingInvoices["+strconv.Itoa(i)+"]")
	}
	if len(inv.PrecedingInvoices) == 0 {
		// DaneFaKorygowanej is required in the data of a correction.
		w.start("DaneFaKorygowanej")
		w.leafReq("DataWystFaKorygowanej", "")
		w.leafReq("NrFaKorygowanej", "")
		w.leafReq("NrKSeFN", "1")
		w.end("DaneFaKorygowanej")
	}
}

// lineNumber returns the line number (TNaturalny) of a line identifier, ok
// false when it is not a positive integer.
func lineNumber(id string) (string, bool) {
	n, err := strconv.ParseUint(id, 10, 63)
	if err != nil || n == 0 {
		return "", false
	}
	return strconv.FormatUint(n, 10), true
}

// line writes an invoice line (FaWiersz).
func (w *writer) line(i int, l *invoice.Line) {
	pl := l.Poland
	if pl == nil {
		pl = new(invoice.PolandLine)
	}
	prefix := "Lines[" + strconv.Itoa(i) + "]: "
	sign := pl.Before != w.negate
	w.start("FaWiersz")
	num, ok := lineNumber(l.ID)
	if !ok {
		num = strconv.Itoa(i + 1)
		w.loseIf(l.ID != "", "BT-126")
	}
	w.leafReq("NrWierszaFa", num)
	w.leaf("UU_ID", pl.UUID)
	w.date("P_6A", l.DeliveryDate)
	w.leaf("P_7", l.Item.Name)
	w.leaf("Indeks", l.Item.SellerID)
	if id := l.Item.GlobalID; id.Scheme == schemeGTIN {
		w.leaf("GTIN", id.ID)
	} else {
		w.loseIf(!id.IsZero(), "BT-157")
	}
	w.leaf("PKWiU", pl.PKWiU)
	w.leaf("CN", pl.CN)
	w.leaf("PKOB", pl.PKOB)
	unit := pl.Unit
	if unit == "" {
		unit = unitTexts[l.UnitCode]
		if unit == "" {
			unit = l.UnitCode
		}
	}
	w.leaf("P_8A", unit)
	w.leaf("P_8B", quantity(neg(l.Quantity, sign)))
	if !pl.PriceFromGross {
		w.leaf("P_9A", price(l.NetPrice))
	}
	w.leaf("P_9B", price(pl.GrossPrice))
	var discount invoice.Decimal
	for j := range l.AllowancesCharges {
		ac := &l.AllowancesCharges[j]
		if ac.Charge {
			w.lose("BG-28")
			continue
		}
		if ac.Amount.IsSet() {
			discount = discount.Add(ac.Amount)
		}
		w.loseIf(ac.BaseAmount.IsSet() || ac.Percentage.IsSet(), "BT-137")
		w.loseIf(ac.Reason != "", "BT-139")
		w.loseIf(ac.ReasonCode != "" && ac.ReasonCode != reasonDiscount, "BT-140")
		w.loseIf(ac.Italy != nil || ac.Croatia != nil || ac.Spain != nil, "EXT Lines.AllowancesCharges")
	}
	if discount.IsSet() {
		w.leaf("P_10", price(neg(discount, sign)))
	}
	if !pl.AmountFromGross {
		w.leaf("P_11", amount(neg(l.NetAmount, sign)))
	}
	w.leaf("P_11A", amount(pl.GrossAmount))
	w.leaf("P_11Vat", amount(pl.VATAmount))
	switch {
	case pl.RateCode != "":
		w.leafReq("P_12", pl.RateCode)
	case pl.OSS || pl.Margin:
	default:
		code := rateCode(l.VATCategoryCode, l.VATRate)
		w.loseIf(code == "" && l.VATCategoryCode != "", "BT-151")
		w.leaf("P_12", code)
	}
	if pl.OSS {
		w.leaf("P_12_XII", quantity(l.VATRate))
	}
	w.extensions(l.Extensions, "", prefix, "P_12_XII")
	w.flag("P_12_Zal_15", pl.Annex15)
	w.leaf("KwotaAkcyzy", amount(pl.Excise))
	w.leaf("GTU", pl.GTU)
	w.leaf("Procedura", pl.Procedure)
	w.leaf("KursWaluty", quantity(pl.ExchangeRate))
	w.flag("StanPrzed", pl.Before)
	w.end("FaWiersz")
	w.lineLosses(l)
}

// lineLosses records the data of a line that FA(3) does not carry; FA_RR(1)
// carries the item description (BT-154) as the class or quality of the
// product (P_6C).
func (w *writer) lineLosses(l *invoice.Line) {
	w.loseIf(l.Note != "", "BT-127")
	w.loseIf(!l.ObjectIdentifier.IsZero(), "BT-128")
	w.loseIf(l.OrderLineReference != "", "BT-132")
	w.loseIf(l.AccountingReference != "", "BT-133")
	w.loseIf(!l.Period.IsZero(), "BG-26")
	w.loseIf(l.GrossPrice.IsSet(), "BT-148")
	w.loseIf(l.PriceDiscount.IsSet(), "BT-147")
	w.loseIf(l.PriceBaseQuantity.IsSet() || l.PriceBaseQuantityUnit != "", "BT-149")
	w.loseIf(l.Item.Description != "" && !w.rr, "BT-154")
	w.loseIf(l.Item.BuyerID != "", "BT-156")
	w.loseIf(len(l.Item.Classifications) > 0, "BT-158")
	w.loseIf(l.Item.OriginCountry != "", "BT-159")
	w.loseIf(len(l.Item.Attributes) > 0, "BG-32")
	w.loseIf(len(l.Item.ReferencedProducts) > 0, "EXT Lines.Item.ReferencedProducts")
	w.loseIf(len(l.PriceAllowancesCharges) > 0, "EXT Lines.PriceAllowancesCharges")
	w.loseIf(l.DeliveryTerms != nil, "EXT Lines.DeliveryTerms")
	w.loseIf(l.OrderReference != "", "EXT Lines.OrderReference")
	w.loseIf(len(l.UltimateCustomerOrders) > 0, "EXT Lines.UltimateCustomerOrders")
	w.loseIf(!l.ShipTo.IsZero() || !l.UltimateShipTo.IsZero(), "EXT Lines.ShipTo")
	w.loseIf(l.DeliveryNote != nil, "EXT Lines.DeliveryNote")
	w.loseIf(l.InvoiceReference != nil, "EXT Lines.InvoiceReference")
	w.loseIf(l.ParentID != "" || l.StatusCode != "" || l.StatusReasonCode != "", "EXT Lines.ParentID")
}

// paymentFormOf returns the form of payment (TFormaPlatnosci) of a payment
// means type code, "" for a code that has none.
func paymentFormOf(code string) string {
	switch code {
	case "10":
		return "1"
	case "48", "54", "55":
		return "2"
	case "20":
		return "4"
	case "30", "31", "42", "58":
		return "6"
	case "68":
		return "7"
	}
	return ""
}

// payment writes the payment data (Platnosc): the payment of an invoice
// paid in full, the due dates (the payment terms), the form of payment of
// the first payment means and the bank accounts of the payment means.
func (w *writer) payment() {
	inv, pl := w.inv, w.pl
	exts := inv.Extensions
	t := &inv.Totals
	paid := t.PaidAmount.IsSet() && t.GrandTotal.IsSet() && t.PaidAmount.Cmp(t.GrandTotal) == 0 && (!t.PaidAmount.IsZero() || !pl.PaidDate.IsZero())
	w.loseIf(t.PaidAmount.IsSet() && !t.PaidAmount.IsZero() && !paid, "BT-113")
	w.loseIf(!paid && !pl.PaidDate.IsZero(), "EXT Poland.PaidDate")
	if t.DuePayable.IsSet() && t.GrandTotal.IsSet() {
		due := t.GrandTotal
		if t.PaidAmount.IsSet() {
			due = due.Sub(t.PaidAmount)
		}
		if t.RoundingAmount.IsSet() {
			due = due.Add(t.RoundingAmount)
		}
		w.loseIf(due.Cmp(t.DuePayable) != 0, "BT-115")
	}
	var form, other string
	hasOther := false
	if len(inv.PaymentMeans) > 0 {
		pm := &inv.PaymentMeans[0]
		form = paymentFormOf(pm.TypeCode)
		switch {
		case form != "":
			w.loseIf(pm.Information != "", "BT-82")
		case pm.TypeCode == "ZZZ" && pl.PaymentForm != "":
			form = pl.PaymentForm
			w.loseIf(pm.Information != "", "BT-82")
		case pm.TypeCode != "" || pm.Information != "":
			// Another form of payment, described by the payment means
			// text, or by its code.
			hasOther, other = true, pm.Information
			if other == "" && pm.TypeCode != "ZZZ" {
				other = pm.TypeCode
			}
			w.loseIf(pm.TypeCode != "ZZZ" && pm.TypeCode != "", "BT-81")
		}
	}
	accounts := w.accounts()
	for i := range inv.PaymentTerms {
		pt := &inv.PaymentTerms[i]
		w.loseIf(pt.Description != "", "BT-20")
		w.loseIf(pt.DirectDebitMandateID != "", "BT-89")
		w.loseIf(pt.PartialAmount.IsSet() || pt.PaymentMeansID != "", "EXT PaymentTerms")
	}
	path := "Fa/Platnosc"
	has := false
	for i := range exts {
		if strings.HasPrefix(exts[i].Path, path) {
			has = true
		}
	}
	if !paid && len(inv.PaymentTerms) == 0 && form == "" && !hasOther && len(accounts) == 0 && !has {
		return
	}
	w.start("Platnosc")
	if paid {
		w.leafReq("Zaplacono", "1")
		w.dateReq("DataZaplaty", pl.PaidDate)
	}
	w.extensions(exts, path, "", "ZnacznikZaplatyCzesciowej", "ZaplataCzesciowa")
	for i := range inv.PaymentTerms {
		pt := &inv.PaymentTerms[i]
		w.start("TerminPlatnosci")
		w.date("Termin", pt.DueDate)
		w.extensions(pt.Extensions, "", "PaymentTerms["+strconv.Itoa(i)+"]: ", "TerminOpis")
		w.end("TerminPlatnosci")
	}
	switch {
	case form != "":
		w.leafReq("FormaPlatnosci", form)
	case hasOther:
		w.leafReq("PlatnoscInna", "1")
		w.leafReq("OpisPlatnosci", other)
	}
	w.writeAccounts("RachunekBankowy", accounts, "RachunekWlasnyBanku", "NazwaBanku", "OpisRachunku")
	w.extensions(exts, path, "", "RachunekBankowyFaktora", "Skonto", "LinkDoPlatnosci", "IPKSeF")
	w.end("Platnosc")
}

// accounts returns the payment means that give a bank account of the
// payee, and records the data of the payment means that the bank accounts
// and the form of payment do not carry.
func (w *writer) accounts() []*invoice.PaymentMeans {
	inv := w.inv
	var accounts []*invoice.PaymentMeans
	for i := range inv.PaymentMeans {
		pm := &inv.PaymentMeans[i]
		if pm.PayeeIBAN != "" || pm.PayeeProprietaryID != "" {
			accounts = append(accounts, pm)
		} else {
			w.loseIf(i > 0, "BG-16")
		}
		if i > 0 {
			w.loseIf(pm.TypeCode != inv.PaymentMeans[0].TypeCode, "BT-81")
			w.loseIf(pm.Information != "", "BT-82")
		}
		w.loseIf(pm.PayeeIBAN != "" && pm.PayeeProprietaryID != "", "BT-84")
		w.loseIf(pm.PayeeAccountName != "", "BT-85")
		w.loseIf(pm.CardID != "" || pm.CardholderName != "", "BG-18")
		w.loseIf(pm.PayerIBAN != "" || pm.PayerAccountName != "" || pm.PayerBIC != "", "BT-91")
		w.loseIf(pm.ID != "", "EXT PaymentMeans["+strconv.Itoa(i)+"].ID")
		w.loseIf(pm.Italy != nil || pm.Spain != nil || pm.Denmark != nil, "EXT PaymentMeans["+strconv.Itoa(i)+"]")
	}
	w.loseIf(inv.RemittanceInformation != "", "BT-83")
	w.loseIf(inv.CreditorReferenceID != "", "BT-90")
	return accounts
}

// writeAccounts writes the bank accounts of the payee (TRachunekBankowy) as
// elements named name: the number, the SWIFT code and the extensions kept
// under the names extra.
func (w *writer) writeAccounts(name string, accounts []*invoice.PaymentMeans, extra ...string) {
	inv := w.inv
	for _, pm := range accounts {
		j := 0
		for k := range inv.PaymentMeans {
			if &inv.PaymentMeans[k] == pm {
				j = k
			}
		}
		w.start(name)
		if pm.PayeeIBAN != "" {
			w.leafReq("NrRB", pm.PayeeIBAN)
		} else {
			w.leafReq("NrRB", pm.PayeeProprietaryID)
		}
		w.leaf("SWIFT", pm.PayeeBIC)
		w.extensions(pm.Extensions, "", "PaymentMeans["+strconv.Itoa(j)+"]: ", extra...)
		w.end(name)
	}
}

// transaction writes the terms of the transaction (WarunkiTransakcji): the
// contract and purchase order references (BT-12, BT-13) as the numbers of
// the first contract and of the first order, and the terms kept as
// extensions.
func (w *writer) transaction() {
	inv := w.inv
	exts := inv.Extensions
	const path = "Fa/WarunkiTransakcji"
	has := inv.ContractReference != "" || inv.PurchaseOrderReference != ""
	for i := range exts {
		if strings.HasPrefix(exts[i].Path, path) {
			has = true
		}
	}
	if !has {
		return
	}
	w.start("WarunkiTransakcji")
	if inv.ContractReference != "" {
		w.start("Umowy")
		w.extensions(exts, path+"/Umowy", "", "DataUmowy")
		w.leafReq("NrUmowy", inv.ContractReference)
		w.end("Umowy")
	}
	w.extensions(exts, path, "", "Umowy")
	if inv.PurchaseOrderReference != "" {
		w.start("Zamowienia")
		w.extensions(exts, path+"/Zamowienia", "", "DataZamowienia")
		w.leafReq("NrZamowienia", inv.PurchaseOrderReference)
		w.end("Zamowienia")
	}
	w.extensions(exts, path, "", "Zamowienia", "NrPartiiTowaru", "WarunkiDostawy", "KursUmowny", "WalutaUmowna", "Transport", "PodmiotPosredniczacy")
	w.end("WarunkiTransakcji")
}

// maxFooters is the number of informations of the footer (Informacje).
const maxFooters = 3

// footer writes the footer (Stopka): the notes (BG-1), at most three, as
// its informations, and its registers kept as extensions.
func (w *writer) footer() {
	inv := w.inv
	exts := inv.Extensions
	if len(inv.Notes) == 0 && !hasExtension(exts, "Stopka", "Rejestry") {
		return
	}
	w.start("Stopka")
	for i := range inv.Notes {
		n := &inv.Notes[i]
		if i >= maxFooters {
			w.lose("BG-1")
			continue
		}
		w.start("Informacje")
		w.leaf("StopkaFaktury", n.Content)
		w.end("Informacje")
		w.extensions(n.Extensions, "", "Notes["+strconv.Itoa(i)+"]: ")
		w.loseIf(n.SubjectCode != "", "BT-21")
		w.loseIf(n.ContentCode != "", "EXT Notes.ContentCode")
	}
	w.extensions(exts, "Stopka", "", "Rejestry")
	w.end("Stopka")
}

// unwritten records the EN 16931 data of the invoice that FA(3) cannot
// carry.
func (w *writer) unwritten() {
	inv := w.inv
	switch inv.TypeCode {
	case "", invoice.TypeCorrectedInvoice, invoice.TypeSelfBilledInvoice:
	case invoice.TypeCommercialInvoice, invoice.TypePrepaymentInvoice:
		// A VAT RR invoice is issued by the buyer: it is self-billed.
		w.loseIf(w.rr, "BT-3")
	default:
		w.lose("BT-3")
	}
	w.loseIf(!inv.TaxPointDate.IsZero(), "BT-7")
	w.loseIf(inv.TaxPointDateCode != "", "BT-8")
	w.loseIf(inv.BuyerReference != "", "BT-10")
	w.loseIf(inv.ProjectReference != "", "BT-11")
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
	w.loseIf(inv.TaxCurrency != "" && inv.TaxCurrency != currencyPLN, "BT-6")
	w.loseIf(inv.Totals.TaxTotalInTaxCurrency.IsSet() && inv.TaxCurrency != currencyPLN, "BT-111")
	w.loseIf(inv.CurrencyExchange != nil, "EXT CurrencyExchange")
	w.loseIf(inv.InvoicingPeriod.Description != "", "EXT InvoicingPeriod.Description")
	w.loseIf(!inv.SellerTaxRepresentative.IsZero(), "BG-11")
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
	for i := range inv.AllowancesCharges {
		if inv.AllowancesCharges[i].Charge {
			w.lose("BG-21")
		} else {
			w.lose("BG-20")
		}
	}
	w.loseIf(len(inv.LogisticsCharges) > 0, "EXT LogisticsCharges")
	w.loseIf(len(inv.ThirdPartyCharges) > 0, "BG-34")
	w.loseIf(inv.Totals.RoundingAmount.IsSet() && !inv.Totals.RoundingAmount.IsZero(), "BT-114")
	w.loseIf(inv.Language != "", "EXT Language")
	w.loseIf(inv.TestIndicator, "EXT TestIndicator")
	w.loseIf(inv.CopyIndicator, "EXT CopyIndicator")
	// The national blocks of other countries.
	for _, e := range inv.NationalData() {
		if !strings.HasPrefix(e, "EXT Poland.") && !strings.Contains(e, ".Poland.") {
			w.lose(e)
		}
	}
}
