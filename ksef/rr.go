package ksef

import (
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// NamespaceRR is the namespace of the VAT RR invoice FA_RR(1): the
// namespace of the root element Faktura and of every element. The domain
// types are those of FA(3) (NamespaceTypes).
const NamespaceRR = "http://crd.gov.pl/wzor/2026/03/06/14189/"

// SchemaVersionRR is the version of the logical structure of the VAT RR
// invoice that Parse reads and Marshal writes.
const SchemaVersionRR = "FA_RR(1)"

// The constants of the header (Naglowek) of an invoice FA_RR(1): the form
// code and its attributes, and the variant of the form.
const (
	formCodeRR      = "FA_RR"
	systemCodeRR    = "FA_RR (1)"
	schemaVariantRR = "1-1E"
	formVariantRR   = "1"
)

// Kinds of VAT RR invoice (TRodzajFaktury of FA_RR(1)).
const (
	KindRR           = "VAT_RR"     // a VAT RR invoice
	KindRRCorrection = "KOR_VAT_RR" // the correction of a VAT RR invoice
)

// IsRR reports whether kind, a kind of invoice (invoice.Poland.Kind), is
// one of a VAT RR invoice, which Marshal writes as an invoice FA_RR(1).
func IsRR(kind string) bool { return kind == KindRR || kind == KindRRCorrection }

// rrPath is the element of the data of a VAT RR invoice, the path of its
// extensions.
const rrPath = "FakturaRR"

// The totals of a VAT RR invoice that the reader keeps by name: the value
// of the products (P_11_1), the flat-rate refund (P_11_2) and its amount in
// zlotys (P_11_2W), and the amount due with the refund (P_12_1).
const (
	rrNet       = "P_11_1"
	rrRefund    = "P_11_2"
	rrRefundPLN = "P_11_2W"
	rrTotal     = "P_12_1"
)

// readRR reads a VAT RR invoice FA_RR(1), whose root is root.
func (r *reader) readRR(root *xmltree.Node) {
	inv := r.inv
	r.children(root, names("Podmiot3"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "Naglowek":
			r.header(c)
		case "Podmiot1":
			r.partyRR(c, &inv.Seller, roleSeller)
		case "Podmiot2":
			r.partyRR(c, &inv.Buyer, roleBuyer)
		case rrPath:
			r.fakturaRR(c)
		case "Stopka":
			r.footer(c)
		default:
			// Podmiot3.
			return false
		}
		return true
	})
	r.finishRR()
}

// partyRR reads a party of a VAT RR invoice: the farmer, who supplies the
// products and is the seller (Podmiot1, dostawca), or the buyer who issues
// the invoice (Podmiot2, nabywca). The number of the farmer in the records
// of the buyer (NrKontrahenta) is an identifier of the seller without
// scheme (BT-29), the status of the buyer (StatusInfoPodatnika) its
// national status.
func (r *reader) partyRR(n *xmltree.Node, p *invoice.Party, role string) {
	pp := new(invoice.PolandParty)
	h := r.hold(n, &p.Extensions)
	contact := false
	r.children(n, names("DaneKontaktowe"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "DaneIdentyfikacyjne":
			r.identification(c, p, pp)
		case "Adres":
			r.address(c, p)
		case "DaneKontaktowe":
			if contact {
				return false
			}
			contact = true
			r.contact(c, p)
		case "NrKontrahenta":
			if role != roleSeller {
				return false
			}
			p.IDs = append(p.IDs, invoice.Identifier{ID: r.text(c)})
		case "StatusInfoPodatnika":
			if role != roleBuyer {
				return false
			}
			pp.Status = r.text(c)
		default:
			// AdresKoresp.
			return false
		}
		return true
	})
	r.release(h)
	if *pp != (invoice.PolandParty{}) {
		p.Poland = pp
	}
}

// fakturaRR reads the data of a VAT RR invoice (FakturaRR).
func (r *reader) fakturaRR(n *xmltree.Node) {
	inv, pl := r.inv, r.pl
	r.fields(n, names("DaneFaKorygowanej", "FakturaRRWiersz"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "KodWaluty":
			inv.Currency = r.text(c)
		case "P_1M":
			pl.IssuePlace = r.text(c)
		case "P_4A":
			inv.DeliveryDate = r.date(c)
		case "P_4B":
			inv.IssueDate = r.date(c)
		case "P_4C":
			inv.Number = r.text(c)
		case rrNet, rrRefund, rrTotal:
			r.totals[c.Name] = r.decimal(c)
		case rrRefundPLN:
			if inv.Currency == currencyPLN {
				// The refund in zlotys of an invoice in zlotys: the
				// model has no place for a second amount.
				return false
			}
			r.totals[c.Name] = r.decimal(c)
		case "RodzajFaktury":
			pl.Kind = r.text(c)
		case "PrzyczynaKorekty":
			pl.CorrectionReason = r.text(c)
		case "TypKorekty":
			pl.CorrectionType = r.text(c)
		case "DaneFaKorygowanej":
			r.corrected(c)
		case "NrFaKorygowany":
			pl.CorrectedNumber = r.text(c)
		case "FakturaRRWiersz":
			r.lineRR(c)
		case "Platnosc":
			r.paymentRR(c)
		default:
			// P_11_1W, P_12_1W, P_12_2, Podmiot1K, Podmiot2K,
			// DokumentZaplaty, DodatkowyOpis and Rozliczenie.
			return false
		}
		return true
	})
}

// lineRR reads a line of a VAT RR invoice (FakturaRRWiersz): the product or
// service bought, its class or quality (P_6C) as the item description
// (BT-154), its value without the refund (P_8) as the net amount, and the
// rate of the flat-rate refund (P_9) as a VAT rate of the standard
// category; the refund (P_10) and the value with the refund (P_11) go to
// the national block of the line.
func (r *reader) lineRR(n *xmltree.Node) {
	var l invoice.Line
	pl := new(invoice.PolandLine)
	h := r.hold(n, &l.Extensions)
	var unit string
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NrWierszaFa":
			l.ID = r.text(c)
		case "UU_ID":
			pl.UUID = r.text(c)
		case "P_4AA":
			l.DeliveryDate = r.date(c)
		case "P_5":
			l.Item.Name = r.text(c)
		case "GTIN":
			l.Item.GlobalID = invoice.Identifier{ID: r.text(c), Scheme: schemeGTIN}
		case "PKWiU":
			pl.PKWiU = r.text(c)
		case "CN":
			pl.CN = r.text(c)
		case "P_6A":
			unit = r.text(c)
		case "P_6B":
			l.Quantity = r.decimal(c)
		case "P_6C":
			l.Item.Description = r.text(c)
		case "P_7":
			l.NetPrice = r.decimal(c)
		case "P_8":
			l.NetAmount = r.decimal(c)
		case "P_9":
			l.VATCategoryCode, l.VATRate = invoice.VATStandard, r.decimal(c)
		case "P_10":
			pl.VATAmount = r.decimal(c)
		case "P_11":
			pl.GrossAmount = r.decimal(c)
		case "StanPrzed":
			pl.Before = r.flag(c)
		case "KursWaluty":
			pl.ExchangeRate = r.decimal(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if unit != "" {
		l.UnitCode = unitCodes[strings.ToLower(unit)]
		if unitTexts[l.UnitCode] != unit {
			pl.Unit = unit
		}
	}
	if pl.Before {
		negateLine(&l)
	}
	if *pl != (invoice.PolandLine{}) {
		l.Poland = pl
	}
	r.inv.Lines = append(r.inv.Lines, l)
}

// paymentRR reads the payment data of a VAT RR invoice (Platnosc): the
// form of payment and the accounts of the farmer (RachunekBankowy1), the
// payee; the accounts of the buyer (RachunekBankowy2), the payment
// identifier and link of the KSeF are kept as extensions.
func (r *reader) paymentRR(n *xmltree.Node) {
	r.fields(n, names("RachunekBankowy1"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "FormaPlatnosci":
			r.form = r.text(c)
		case "PlatnoscInna":
			r.other = r.flag(c)
		case "OpisPlatnosci":
			r.otherText = r.text(c)
		case "RachunekBankowy1":
			r.account(c)
		default:
			// RachunekBankowy2, IPKSeF and LinkDoPlatnosci.
			return false
		}
		return true
	})
}

// paymentFormsRR gives the payment means type code (UNTDID 4461) of the
// only form of payment of FA_RR(1) (TFormaPlatnosci): 1, credit transfer.
var paymentFormsRR = map[string]string{"1": "30"}

// finishRR derives the EN 16931 data of a VAT RR invoice from what was
// read: the type code, the VAT breakdown, the totals and the payment means.
func (r *reader) finishRR() {
	inv := r.inv
	switch r.pl.Kind {
	case KindRR:
		inv.TypeCode = invoice.TypeSelfBilledInvoice
	case KindRRCorrection:
		inv.TypeCode = invoice.TypeCorrectedInvoice
	}
	add := func(sum *invoice.Decimal, d invoice.Decimal) {
		if d.IsSet() {
			*sum = sum.Add(d)
		}
	}
	net, refund := r.totals[rrNet], r.totals[rrRefund]
	// The rates of the lines, in their order.
	var rates []invoice.Decimal
	for i := range inv.Lines {
		l := &inv.Lines[i]
		if l.VATCategoryCode != invoice.VATStandard || !l.VATRate.IsSet() {
			continue
		}
		known := false
		for _, rate := range rates {
			known = known || rate.Cmp(l.VATRate) == 0
		}
		if !known {
			rates = append(rates, l.VATRate)
		}
	}
	switch {
	case len(rates) > 1:
		// One breakdown per rate, from its lines: the invoice gives the
		// totals of all the rates.
		for _, rate := range rates {
			vb := invoice.VATBreakdown{CategoryCode: invoice.VATStandard, Rate: rate}
			for i := range inv.Lines {
				l := &inv.Lines[i]
				if l.VATCategoryCode != invoice.VATStandard || !l.VATRate.IsSet() || l.VATRate.Cmp(rate) != 0 {
					continue
				}
				add(&vb.TaxableAmount, l.NetAmount)
				if l.Poland != nil {
					add(&vb.TaxAmount, neg(l.Poland.VATAmount, l.Poland.Before))
				}
			}
			inv.VATBreakdown = append(inv.VATBreakdown, vb)
		}
	case net.IsSet() || refund.IsSet():
		vb := invoice.VATBreakdown{CategoryCode: invoice.VATStandard, TaxableAmount: net, TaxAmount: refund}
		if len(rates) == 1 {
			vb.Rate = rates[0]
		}
		inv.VATBreakdown = append(inv.VATBreakdown, vb)
	}
	t := &inv.Totals
	if len(inv.Lines) > 0 {
		for i := range inv.Lines {
			add(&t.LineTotal, inv.Lines[i].NetAmount)
		}
	} else {
		t.LineTotal = net
	}
	t.TaxBasisTotal, t.TaxTotal, t.GrandTotal = net, refund, r.totals[rrTotal]
	if v := r.totals[rrRefundPLN]; v.IsSet() {
		inv.TaxCurrency, t.TaxTotalInTaxCurrency = currencyPLN, v
	}
	t.DuePayable = t.GrandTotal
	r.paymentMeans(paymentFormsRR)
}

// writeRR writes a VAT RR invoice FA_RR(1), whose root element is open.
func (w *writer) writeRR() {
	inv := w.inv
	w.header()
	w.partyRR("Podmiot1", &inv.Seller, roleSeller, "Seller: ")
	w.partyRR("Podmiot2", &inv.Buyer, roleBuyer, "Buyer: ")
	w.loseIf(!inv.Payee.IsZero(), "BG-10")
	w.extensions(inv.Extensions, "", "", "Podmiot3")
	w.fakturaRR()
	w.footer()
}

// partyRR writes a party of a VAT RR invoice: the farmer, the seller
// (Podmiot1), or the buyer (Podmiot2); prefix is the name of the party in
// Invoice.Unmodeled. Both are identified by their NIP.
func (w *writer) partyRR(name string, p *invoice.Party, role, prefix string) {
	pp := p.Poland
	if pp == nil {
		pp = new(invoice.PolandParty)
	}
	exts := p.Extensions
	nip := nipOf(p)
	// The identifiers of the party: the first without scheme is the number
	// of the farmer (NrKontrahenta), the first GLN that of its address.
	var number, gln string
	for _, id := range p.IDs {
		switch {
		case id.Scheme == "" && number == "" && role == roleSeller:
			number = id.ID
		case id.Scheme == schemeGLN && gln == "":
			gln = id.ID
		default:
			w.partyLoss(role, "IDs")
		}
	}
	w.start(name)
	w.start("DaneIdentyfikacyjne")
	w.leafReq("NIP", nip)
	w.leafReq("Nazwa", p.Name)
	w.end("DaneIdentyfikacyjne")
	w.loseIf(p.VATID != "" && p.VATID != "PL"+nip, partyTermOf(role, "VATID"))
	w.address("Adres", &p.Address, gln)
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
		w.leaf("NrKontrahenta", number)
	case roleBuyer:
		w.leaf("StatusInfoPodatnika", pp.Status)
	}
	w.end(name)
	w.partyLosses(p, role)
	w.loseIf(pp.EORI != "" || pp.IDCountry != "" || pp.NoID || pp.CustomerNumber != "" || pp.BuyerID != "" ||
		pp.LocalGovernment || pp.VATGroup, "EXT "+role+".Poland")
	w.loseIf(role != roleBuyer && pp.Status != "", "EXT "+role+".Poland.Status")
}

// rrRates are the rates of the flat-rate refund (TStawkaPodatku of
// FA_RR(1)).
var rrRates = []string{"6.5", "7"}

// fakturaRR writes the data of a VAT RR invoice (FakturaRR): the totals
// from the totals of the invoice, the amount in words (P_12_2) from the
// extension read or, without one, from the amount due with the refund.
func (w *writer) fakturaRR() {
	inv, pl := w.inv, w.pl
	exts := inv.Extensions
	t := &inv.Totals
	w.start(rrPath)
	w.leafReq("KodWaluty", inv.Currency)
	w.leaf("P_1M", pl.IssuePlace)
	w.date("P_4A", inv.DeliveryDate)
	w.loseIf(!inv.InvoicingPeriod.Start.IsZero() || !inv.InvoicingPeriod.End.IsZero(), "BG-14")
	w.dateReq("P_4B", inv.IssueDate)
	w.leafReq("P_4C", inv.Number)
	for i := range inv.VATBreakdown {
		vb := &inv.VATBreakdown[i]
		w.loseIf(vb.CategoryCode != invoice.VATStandard, "BT-118")
		known := false
		for _, s := range rrRates {
			known = known || vb.Rate.IsSet() && trimZeros(vb.Rate).String() == s
		}
		w.loseIf(vb.CategoryCode == invoice.VATStandard && !known, "BT-119")
		w.loseIf(vb.ExemptionReason != "", "BT-120")
		w.loseIf(vb.ExemptionReasonCode != "", "BT-121")
		w.loseIf(vb.Poland != nil && vb.Poland.Group != "", "EXT VATBreakdown.Poland.Group")
		w.loseIf(vb.Poland != nil && vb.Poland.TaxAmountPLN.IsSet(), "EXT VATBreakdown.Poland.TaxAmountPLN")
	}
	w.leafReq(rrNet, amount(neg(t.TaxBasisTotal, w.negate)))
	w.extensions(exts, rrPath, "", "P_11_1W")
	w.leafReq(rrRefund, amount(neg(t.TaxTotal, w.negate)))
	if inv.TaxCurrency == currencyPLN && inv.Currency != currencyPLN {
		w.leaf(rrRefundPLN, amount(neg(t.TaxTotalInTaxCurrency, w.negate)))
	}
	w.extensions(exts, rrPath, "", rrRefundPLN)
	total := neg(t.GrandTotal, w.negate)
	w.leafReq(rrTotal, amount(total))
	w.extensions(exts, rrPath, "", "P_12_1W")
	if hasExtension(exts, rrPath, "P_12_2") {
		w.extensions(exts, rrPath, "", "P_12_2")
	} else {
		w.leafReq("P_12_2", inWords(total, inv.Currency))
	}
	kind := pl.Kind
	if !IsRR(kind) {
		kind = KindRR
	}
	w.leafReq("RodzajFaktury", kind)
	if kind == KindRRCorrection || pl.CorrectionReason != "" || pl.CorrectionType != "" || len(inv.PrecedingInvoices) > 0 || pl.CorrectedNumber != "" {
		w.leaf("PrzyczynaKorekty", pl.CorrectionReason)
		w.leaf("TypKorekty", pl.CorrectionType)
		w.correctedInvoices()
		w.leaf("NrFaKorygowany", pl.CorrectedNumber)
	}
	w.extensions(exts, rrPath, "", "Podmiot1K", "Podmiot2K", "DokumentZaplaty", "DodatkowyOpis")
	for i := range inv.Lines {
		w.lineRR(i, &inv.Lines[i])
	}
	w.extensions(exts, rrPath, "", "Rozliczenie")
	w.paymentRR()
	w.end(rrPath)
	// The data of the national block that FA_RR(1) does not carry.
	w.loseIf(pl.CashAccounting || pl.SelfBilling || pl.ReverseCharge || pl.SplitPayment || pl.Triangulation, "EXT Poland")
	w.loseIf(pl.Exemption != nil, "EXT Poland.Exemption")
	w.loseIf(pl.Margin != "", "EXT Poland.Margin")
	w.loseIf(pl.CorrectedPeriod != "", "EXT Poland.CorrectedPeriod")
	w.loseIf(pl.AdvanceExchangeRate.IsSet(), "EXT Poland.AdvanceExchangeRate")
	w.loseIf(pl.ReceiptInvoice || pl.RelatedParties, "EXT Poland")
	w.loseIf(inv.DespatchAdviceReference != "", "BT-16")
	w.loseIf(inv.ContractReference != "", "BT-12")
	w.loseIf(inv.PurchaseOrderReference != "", "BT-13")
}

// lineRR writes a line of a VAT RR invoice (FakturaRRWiersz). The refund
// (P_10) and the value with the refund (P_11) come from the national block
// of the line, or are computed from the net amount and the rate.
func (w *writer) lineRR(i int, l *invoice.Line) {
	pl := l.Poland
	if pl == nil {
		pl = new(invoice.PolandLine)
	}
	sign := pl.Before != w.negate
	w.start("FakturaRRWiersz")
	num, ok := lineNumber(l.ID)
	if !ok {
		num = strconv.Itoa(i + 1)
		w.loseIf(l.ID != "", "BT-126")
	}
	w.leafReq("NrWierszaFa", num)
	w.leaf("UU_ID", pl.UUID)
	w.date("P_4AA", l.DeliveryDate)
	w.leafReq("P_5", l.Item.Name)
	if id := l.Item.GlobalID; id.Scheme == schemeGTIN {
		w.leaf("GTIN", id.ID)
	} else {
		w.loseIf(!id.IsZero(), "BT-157")
	}
	w.leaf("PKWiU", pl.PKWiU)
	w.leaf("CN", pl.CN)
	unit := pl.Unit
	if unit == "" {
		unit = unitTexts[l.UnitCode]
		if unit == "" {
			unit = l.UnitCode
		}
	}
	w.leafReq("P_6A", unit)
	w.leafReq("P_6B", quantity(neg(l.Quantity, sign)))
	w.leafReq("P_6C", l.Item.Description)
	w.leafReq("P_7", price(l.NetPrice))
	net := neg(l.NetAmount, sign)
	w.leafReq("P_8", amount(net))
	rate := ""
	if l.VATRate.IsSet() {
		rate = trimZeros(l.VATRate).String()
	}
	w.loseIf(l.VATCategoryCode != "" && l.VATCategoryCode != invoice.VATStandard, "BT-151")
	w.leafReq("P_9", rate)
	refund, gross := pl.VATAmount, pl.GrossAmount
	if !refund.IsSet() && net.IsSet() && l.VATRate.IsSet() {
		refund = net.Mul(l.VATRate).Div(invoice.DecimalFromInt(100), 4).Round(2)
	}
	if !gross.IsSet() && net.IsSet() && refund.IsSet() {
		gross = net.Add(refund)
	}
	w.leafReq("P_10", amount(refund))
	w.leafReq("P_11", amount(gross))
	w.flag("StanPrzed", pl.Before)
	w.leaf("KursWaluty", quantity(pl.ExchangeRate))
	w.end("FakturaRRWiersz")
	w.lineLosses(l)
	w.loseIf(l.Item.SellerID != "", "BT-155")
	for j := range l.AllowancesCharges {
		if l.AllowancesCharges[j].Charge {
			w.lose("BG-28")
		} else {
			w.lose("BG-27")
		}
	}
	w.loseIf(pl.PKOB != "" || pl.GrossPrice.IsSet() || pl.RateCode != "" || pl.OSS || pl.Margin || pl.Annex15 ||
		pl.Excise.IsSet() || pl.GTU != "" || pl.Procedure != "", "EXT Lines.Poland")
}

// paymentRR writes the payment data of a VAT RR invoice (Platnosc): the
// form of payment of the first payment means, a credit transfer or another
// form, and the bank accounts of the payment means as accounts of the
// farmer (RachunekBankowy1). FA_RR(1) has no due date nor payment.
func (w *writer) paymentRR() {
	inv := w.inv
	exts := inv.Extensions
	t := &inv.Totals
	w.loseIf(t.PaidAmount.IsSet() && !t.PaidAmount.IsZero(), "BT-113")
	w.loseIf(!w.pl.PaidDate.IsZero(), "EXT Poland.PaidDate")
	w.loseIf(w.pl.PaymentForm != "", "EXT Poland.PaymentForm")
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
	for i := range inv.PaymentTerms {
		pt := &inv.PaymentTerms[i]
		w.loseIf(!pt.DueDate.IsZero(), "BT-9")
		w.loseIf(pt.Description != "", "BT-20")
		w.loseIf(pt.DirectDebitMandateID != "", "BT-89")
		w.loseIf(pt.PartialAmount.IsSet() || pt.PaymentMeansID != "" || len(pt.Extensions) > 0, "EXT PaymentTerms")
	}
	var other string
	transfer, hasOther := false, false
	if len(inv.PaymentMeans) > 0 {
		pm := &inv.PaymentMeans[0]
		switch {
		case paymentFormOf(pm.TypeCode) == "6":
			transfer = true
			w.loseIf(pm.Information != "", "BT-82")
		case pm.TypeCode != "" || pm.Information != "":
			hasOther, other = true, pm.Information
			if other == "" && pm.TypeCode != "ZZZ" {
				other = pm.TypeCode
			}
			w.loseIf(pm.TypeCode != "ZZZ" && pm.TypeCode != "", "BT-81")
		}
	}
	accounts := w.accounts()
	const path = rrPath + "/Platnosc"
	has := false
	for i := range exts {
		has = has || strings.HasPrefix(exts[i].Path, path)
	}
	if !transfer && !hasOther && len(accounts) == 0 && !has {
		return
	}
	w.start("Platnosc")
	switch {
	case transfer:
		w.leafReq("FormaPlatnosci", "1")
	case hasOther:
		w.leafReq("PlatnoscInna", "1")
		w.leafReq("OpisPlatnosci", other)
	}
	w.writeAccounts("RachunekBankowy1", accounts, "NazwaBanku", "OpisRachunku")
	w.extensions(exts, path, "", "RachunekBankowy2", "IPKSeF", "LinkDoPlatnosci")
	w.end("Platnosc")
}
