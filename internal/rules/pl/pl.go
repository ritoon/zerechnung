package pl

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Rules of the brochure FA(3).
const (
	RuleJST             = "KSF-03" // JST 1 needs a Podmiot3 of role 8
	RuleGV              = "KSF-04" // GV 1 needs a Podmiot3 of role 10
	RuleShare           = "KSF-05" // Udzial only for an additional buyer, at most 100 % in all
	RuleEmployee        = "KSF-06" // an employee (role 11) has BrakID 1 and a name
	RuleSelfBilling     = "KSF-07" // no buyer as issuer (role 5) of a self-billed invoice
	RuleBuyerNIP        = "KSF-08" // the Polish NIP of the buyer goes in NIP, not with KodUE PL
	RuleSellerPrefix    = "KSF-09" // PrefiksPodatnika PL for an intra-Community supply or service
	RuleLines           = "KSF-10" // the lines of a VAT, ROZ or UPR invoice
	RuleRateTotal       = "KSF-11" // each rate of the lines has its total P_13_x
	RuleExemption       = "KSF-12" // an exempt sale needs P_19 1
	RuleReverseCharge   = "KSF-13" // a domestic reverse charge needs P_18 1
	RuleMargin          = "KSF-14" // a margin sale needs P_PMarzy 1
	RuleCorrected       = "KSF-15" // a correction gives the corrected invoice
	RuleCorrectedNIP    = "KSF-16" // Podmiot1K and Podmiot2K keep the NIP of the invoice
	RuleSettlementSum   = "KSF-17" // SumaObciazen and SumaOdliczen are the sums of their amounts
	RuleSettlementDue   = "KSF-18" // DoZaplaty and DoRozliczenia follow from P_15
	RulePartialPayments = "KSF-19" // a payment in full in parts has two parts or more
	RuleOrderValue      = "KSF-20" // WartoscZamowienia is the total of the order lines
)

// source is the reference of the brochure that the descriptions cite.
const source = "Brochure FA(3) of the Ministry of Finance, September 2025, "

// Catalog lists the rules of Check, in the order of their identifiers.
var Catalog = []rules.RuleInfo{
	{ID: RuleJST, Severity: rules.Warning, Description: "When Podmiot2/JST is 1 (the invoice concerns a subordinate unit of a local government), a Podmiot3 of role 8 (JST – recipient) identified by its NIP or IDWew gives that unit, so that it receives the invoice in the KSeF. " + source + "Podmiot2, table 9 (JST), p. 17, and p. 18."},
	{ID: RuleGV, Severity: rules.Warning, Description: "When Podmiot2/GV is 1 (the invoice concerns a member of a VAT group), a Podmiot3 of role 10 (GV member – recipient) identified by its NIP or IDWew gives that member, so that it receives the invoice in the KSeF. " + source + "Podmiot2, table 9 (GV), p. 17, and p. 18."},
	{ID: RuleShare, Severity: rules.Error, Description: "Podmiot3/Udzial is given only for an additional buyer (Rola 4), and the shares of the additional buyers add up to 100 % at most, the rest being the share of the buyer of Podmiot2. " + source + "Podmiot3, table 14 (Udzial), p. 29."},
	{ID: RuleEmployee, Severity: rules.Error, Description: "A Podmiot3 of role 11 (employee) has BrakID 1 and the name of the employee in Nazwa. " + source + "Podmiot3, p. 26."},
	{ID: RuleSelfBilling, Severity: rules.Error, Description: "A self-billed invoice (P_17 1) gives the buyer in Podmiot2, not as the issuer of the invoice (Podmiot3 of role 5 with the NIP of the buyer). " + source + "Podmiot3, table 14 (Rola), p. 28, and Adnotacje, table 29 (P_17), p. 55."},
	{ID: RuleBuyerNIP, Severity: rules.Error, Description: "The Polish NIP of the buyer goes in Podmiot2/DaneIdentyfikacyjne/NIP, not in NrVatUE: KodUE is not PL. " + source + "Formats of the fields, point 10, p. 6, and Podmiot2, table 10 (NrVatUE), p. 19."},
	{ID: RuleSellerPrefix, Severity: rules.Error, Description: "An invoice of an intra-Community supply of goods (a line at 0 WDT or P_13_6_2) or of a service of article 100(1)(4) of the VAT act (a line at np II or P_13_9) gives the prefix PL of the seller in Podmiot1/PrefiksPodatnika; a correction is not checked. " + source + "Podmiot1, table 4 (PrefiksPodatnika), p. 11."},
	{ID: RuleLines, Severity: rules.Warning, Description: "A basic (VAT), settlement (ROZ) or simplified (UPR) invoice has lines (FaWiersz): they are optional only for an advance invoice, its correction and the correction of all the supplies of a period. " + source + "Fa, element FaWiersz, p. 86."},
	{ID: RuleRateTotal, Severity: rules.Error, Description: "In a basic invoice (VAT) outside the margin procedure, each rate of the lines (P_12) has its total: P_13_1 for 23 and 22, P_13_2 for 8 and 7, P_13_3 for 5, P_13_6_1 for 0 KR, P_13_6_2 for 0 WDT, P_13_6_3 for 0 EX, P_13_7 for zw, P_13_8 for np I, P_13_9 for np II, P_13_10 for oo; a simplified invoice (UPR) may leave them out. " + source + "Fa, tables 26 and 27, p. 46 to 52, and FaWiersz, table 47 (P_12), p. 92."},
	{ID: RuleExemption, Severity: rules.Error, Description: "An invoice with an exempt sale (a line at zw or a P_13_7 other than zero) has Adnotacje/Zwolnienie/P_19 1, not P_19N; a correction is not checked. " + source + "Fa, table 27 (P_13_7), p. 51, Zwolnienie, table 30, p. 57 and 58, and FaWiersz, table 47 (P_12), p. 92."},
	{ID: RuleReverseCharge, Severity: rules.Error, Description: "An invoice with a domestic reverse charge (a line at oo or a P_13_10 other than zero) has Adnotacje/P_18 1; a correction is not checked. " + source + "Fa, table 27 (P_13_10), p. 52, Adnotacje, table 29 (P_18), p. 55, and FaWiersz, table 47 (P_12), p. 92."},
	{ID: RuleMargin, Severity: rules.Error, Description: "An invoice with sales under the margin procedure (a P_13_11 other than zero) has Adnotacje/PMarzy/P_PMarzy 1, not P_PMarzyN; a correction is not checked. " + source + "Fa, table 27 (P_13_11), p. 52, and PMarzy, table 33, p. 62 to 64."},
	{ID: RuleCorrected, Severity: rules.Error, Description: "A correction (RodzajFaktury KOR, KOR_ZAL or KOR_ROZ) gives the data of each corrected invoice in DaneFaKorygowanej. " + source + "Fa, table 28 (RodzajFaktury), p. 53, and table 34 (DaneFaKorygowanej), p. 67."},
	{ID: RuleCorrectedNIP, Severity: rules.Error, Description: "Podmiot1K and Podmiot2K do not correct a NIP: the NIP of Podmiot1K is that of Podmiot1, and that of Podmiot2K that of Podmiot2 or of a Podmiot3; a wrong NIP is corrected by a correction to zero. " + source + "Fa, table 34 (Podmiot1K, Podmiot2K), p. 68."},
	{ID: RuleSettlementSum, Severity: rules.Error, Description: "Rozliczenie/SumaObciazen is the sum of the amounts (Kwota) of Obciazenia, and SumaOdliczen that of Odliczenia. " + source + "Rozliczenie, table 49, p. 105."},
	{ID: RuleSettlementDue, Severity: rules.Error, Description: "Rozliczenie/DoZaplaty is P_15 plus the charges (Obciazenia) minus the deductions (Odliczenia), and DoRozliczenia, the amount overpaid, is that result in absolute value. " + source + "Rozliczenie, table 49, p. 105 and 106, and example 24, p. 107."},
	{ID: RulePartialPayments, Severity: rules.Error, Description: "When Platnosc/ZnacznikZaplatyCzesciowej is 2 (paid in full in two parts or more), Platnosc has two ZaplataCzesciowa or more. " + source + "Platnosc, table 52, p. 110, and p. 112."},
	{ID: RuleOrderValue, Severity: rules.Error, Description: "In an advance invoice (ZAL), Zamowienie/WartoscZamowienia is the total of P_11NettoZ and P_11VatZ of all the order lines; a correction is not checked. " + source + "Zamowienie, table 69, p. 134."},
}

// rateTotal gives, for each rate of a line (P_12), the total of the
// invoice that holds its sales (tables 26 and 27 of the brochure). The
// rates 4 and 3 are left out: the brochure does not tie them to P_13_4.
var rateTotal = map[string]string{
	"23": "P_13_1", "22": "P_13_1",
	"8": "P_13_2", "7": "P_13_2",
	"5":     "P_13_3",
	"0 KR":  "P_13_6_1",
	"0 WDT": "P_13_6_2",
	"0 EX":  "P_13_6_3",
	"zw":    "P_13_7",
	"np I":  "P_13_8",
	"np II": "P_13_9",
	"oo":    "P_13_10",
}

// fa3 holds the invoice that Check checks.
type fa3 struct {
	c     *rules.Checker
	root  *xmltree.Node
	fa    *xmltree.Node
	kind  string          // RodzajFaktury
	rates map[string]bool // the rates P_12 of the lines
}

// Check applies the rules of Catalog to root, the root element of a
// structured invoice FA(3) (Faktura).
func Check(c *rules.Checker, root *xmltree.Node) {
	k := &fa3{c: c, root: root, fa: root.Elem("Fa"), rates: map[string]bool{}}
	k.kind = k.fa.Value("RodzajFaktury")
	for _, l := range k.fa.Elems("FaWiersz") {
		if r := l.Value("P_12"); r != "" {
			k.rates[r] = true
		}
	}
	k.parties()
	k.corrected()
	k.taxes()
	k.settlement()
	k.payment()
	k.order()
}

func (k *fa3) fail(rule string, sev rules.Severity, n *xmltree.Node, format string, args ...any) {
	k.c.Fail(rule, sev, n, format, args...)
}

// correction reports whether the invoice is a correction.
func (k *fa3) correction() bool {
	return k.kind == "KOR" || k.kind == "KOR_ZAL" || k.kind == "KOR_ROZ"
}

// nonZero reports whether the total name of Fa is a number other than zero.
func (k *fa3) nonZero(name string) bool {
	d, ok := rules.Dec(k.fa.Elem(name))
	return ok && !d.IsZero()
}

// nipOf returns the NIP of the DaneIdentyfikacyjne of a party.
func nipOf(party *xmltree.Node) string { return party.Value("DaneIdentyfikacyjne/NIP") }

// parties checks the roles of the third parties and the identifiers of the
// buyer and of the seller (KSF-03 to KSF-09).
func (k *fa3) parties() {
	p2 := k.root.Elem("Podmiot2")
	third := k.root.Elems("Podmiot3")
	recipient := func(role string) bool {
		for _, p := range third {
			if p.Value("Rola") == role && (p.Value("DaneIdentyfikacyjne/NIP") != "" || p.Value("DaneIdentyfikacyjne/IDWew") != "") {
				return true
			}
		}
		return false
	}
	if n := p2.Elem("JST"); n.Trim() == "1" && !recipient("8") {
		k.fail(RuleJST, rules.Warning, n, "JST is 1 (the invoice concerns a subordinate unit of a local government), but no Podmiot3 of role 8 (JST – recipient) with a NIP or an IDWew gives that unit, which then does not receive the invoice in the KSeF")
	}
	if n := p2.Elem("GV"); n.Trim() == "1" && !recipient("10") {
		k.fail(RuleGV, rules.Warning, n, "GV is 1 (the invoice concerns a member of a VAT group), but no Podmiot3 of role 10 (GV member – recipient) with a NIP or an IDWew gives that member, which then does not receive the invoice in the KSeF")
	}
	total := invoice.NewDecimal(0, 0)
	exceeded := false
	selfBilled := k.fa.Value("Adnotacje/P_17") == "1"
	buyer := nipOf(p2)
	for _, p := range third {
		role := p.Value("Rola")
		if u := p.Elem("Udzial"); u != nil {
			if role != "4" {
				k.fail(RuleShare, rules.Error, u, "Udzial is given for a Podmiot3 of role %q: a share is only given for an additional buyer (Rola 4)", role)
			} else if d, ok := rules.Dec(u); ok {
				total = total.Add(d)
				if !exceeded && total.Cmp(invoice.NewDecimal(100, 0)) > 0 {
					exceeded = true
					k.fail(RuleShare, rules.Error, u, "the shares of the additional buyers add up to %s %%, more than 100 %%", total)
				}
			}
		}
		switch role {
		case "11":
			if p.Value("DaneIdentyfikacyjne/BrakID") != "1" || p.Value("DaneIdentyfikacyjne/Nazwa") == "" {
				k.fail(RuleEmployee, rules.Error, p.Elem("Rola"), "a Podmiot3 of role 11 (employee) has BrakID 1 and the name of the employee in Nazwa, not a tax identifier")
			}
		case "5":
			if selfBilled && buyer != "" && nipOf(p) == buyer {
				k.fail(RuleSelfBilling, rules.Error, p.Elem("Rola"), "the invoice is self-billed (P_17 1), but the buyer %s is given as the issuer of the invoice (Podmiot3 of role 5): its data go in Podmiot2 only", buyer)
			}
		}
	}
	if n := p2.Find("DaneIdentyfikacyjne/KodUE"); n.Trim() == "PL" {
		k.fail(RuleBuyerNIP, rules.Error, n, "KodUE is PL: the Polish NIP of the buyer goes in NIP, not in NrVatUE, or the buyer does not receive the invoice in the KSeF")
	}
	if !k.correction() && k.root.Find("Podmiot1/PrefiksPodatnika") == nil {
		switch {
		case k.rates["0 WDT"] || k.nonZero("P_13_6_2"):
			k.fail(RuleSellerPrefix, rules.Error, k.root.Elem("Podmiot1"), "the invoice documents an intra-Community supply of goods (0 WDT), but Podmiot1 has no PrefiksPodatnika PL")
		case k.rates["np II"] || k.nonZero("P_13_9"):
			k.fail(RuleSellerPrefix, rules.Error, k.root.Elem("Podmiot1"), "the invoice documents a service of article 100(1)(4) of the VAT act (np II), but Podmiot1 has no PrefiksPodatnika PL")
		}
	}
}

// corrected checks the data of the corrected invoice (KSF-15, KSF-16).
func (k *fa3) corrected() {
	if k.correction() && k.fa.Elem("DaneFaKorygowanej") == nil {
		k.fail(RuleCorrected, rules.Error, k.fa.Elem("RodzajFaktury"), "the invoice is a correction (%s) without DaneFaKorygowanej, the data of the corrected invoice", k.kind)
	}
	if p1k := k.fa.Elem("Podmiot1K"); p1k != nil {
		if nip, seller := nipOf(p1k), nipOf(k.root.Elem("Podmiot1")); nip != "" && nip != seller {
			k.fail(RuleCorrectedNIP, rules.Error, p1k.Find("DaneIdentyfikacyjne/NIP"), "the NIP %s of Podmiot1K is not the NIP %s of the seller: a wrong NIP is corrected by a correction to zero, not in Podmiot1K", nip, seller)
		}
	}
	known := map[string]bool{nipOf(k.root.Elem("Podmiot2")): true}
	for _, p := range k.root.Elems("Podmiot3") {
		known[nipOf(p)] = true
	}
	for _, p2k := range k.fa.Elems("Podmiot2K") {
		if nip := nipOf(p2k); nip != "" && !known[nip] {
			k.fail(RuleCorrectedNIP, rules.Error, p2k.Find("DaneIdentyfikacyjne/NIP"), "the NIP %s of Podmiot2K is neither that of Podmiot2 nor that of a Podmiot3: a wrong NIP is corrected by a correction to zero, not in Podmiot2K", nip)
		}
	}
}

// taxes checks the lines, the totals of the rates and the annotations that
// follow from them (KSF-10 to KSF-14).
func (k *fa3) taxes() {
	lines := k.fa.Elems("FaWiersz")
	if len(lines) == 0 && (k.kind == "VAT" || k.kind == "ROZ" || k.kind == "UPR") {
		k.fail(RuleLines, rules.Warning, k.fa.Elem("RodzajFaktury"), "the invoice of type %s has no line (FaWiersz)", k.kind)
	}
	margin := k.fa.Value("Adnotacje/PMarzy/P_PMarzy") == "1"
	if k.kind == "VAT" && !margin {
		missing := map[string]bool{}
		for _, l := range lines {
			p12 := l.Elem("P_12")
			total, ok := rateTotal[p12.Trim()]
			if !ok || missing[total] || k.fa.Elem(total) != nil {
				continue
			}
			missing[total] = true
			k.fail(RuleRateTotal, rules.Error, p12, "a line is at the rate %s, but the invoice has no total %s for that rate", p12.Trim(), total)
		}
	}
	if k.correction() {
		return
	}
	adn := k.fa.Elem("Adnotacje")
	if (k.rates["zw"] || k.nonZero("P_13_7")) && adn.Value("Zwolnienie/P_19") != "1" {
		k.fail(RuleExemption, rules.Error, adn.Elem("Zwolnienie"), "the invoice documents an exempt sale (zw), but Zwolnienie has no P_19 1 with the legal basis of the exemption")
	}
	if (k.rates["oo"] || k.nonZero("P_13_10")) && adn.Value("P_18") != "1" {
		k.fail(RuleReverseCharge, rules.Error, adn.Elem("P_18"), "the invoice documents a domestic reverse charge (oo), but P_18 is not 1 (annotation \"odwrotne obciążenie\")")
	}
	if k.nonZero("P_13_11") && !margin {
		k.fail(RuleMargin, rules.Error, k.fa.Elem("P_13_11"), "P_13_11 gives sales under the margin procedure, but PMarzy has no P_PMarzy 1")
	}
}

// settlement checks the sums of Rozliczenie (KSF-17, KSF-18).
func (k *fa3) settlement() {
	roz := k.fa.Elem("Rozliczenie")
	if roz == nil {
		return
	}
	charges := rules.SumDec(roz.FindAll("Obciazenia/Kwota"))
	deductions := rules.SumDec(roz.FindAll("Odliczenia/Kwota"))
	for _, s := range []struct {
		name, of string
		want     invoice.Decimal
	}{{"SumaObciazen", "Obciazenia", charges}, {"SumaOdliczen", "Odliczenia", deductions}} {
		n := roz.Elem(s.name)
		if d, ok := rules.Dec(n); ok && !d.Equal(s.want) {
			k.fail(RuleSettlementSum, rules.Error, n, "%s is %s, but the amounts of %s add up to %s", s.name, d, s.of, s.want)
		}
	}
	p15, ok := rules.Dec(k.fa.Elem("P_15"))
	if !ok {
		return
	}
	result := p15.Add(charges).Sub(deductions)
	if n := roz.Elem("DoZaplaty"); n != nil {
		if d, ok := rules.Dec(n); ok && !d.Equal(result) {
			k.fail(RuleSettlementDue, rules.Error, n, "DoZaplaty is %s, but P_15 %s plus the charges %s minus the deductions %s is %s", d, p15, charges, deductions, result)
		}
	}
	if n := roz.Elem("DoRozliczenia"); n != nil {
		if d, ok := rules.Dec(n); ok && !d.Abs().Equal(result.Abs()) {
			k.fail(RuleSettlementDue, rules.Error, n, "DoRozliczenia is %s, but P_15 %s plus the charges %s minus the deductions %s is %s", d, p15, charges, deductions, result)
		}
	}
}

// payment checks the partial payments (KSF-19).
func (k *fa3) payment() {
	pl := k.fa.Elem("Platnosc")
	if n := pl.Elem("ZnacznikZaplatyCzesciowej"); n.Trim() == "2" && len(pl.Elems("ZaplataCzesciowa")) < 2 {
		k.fail(RulePartialPayments, rules.Error, n, "ZnacznikZaplatyCzesciowej is 2 (paid in full in two parts or more), but Platnosc has %d ZaplataCzesciowa", len(pl.Elems("ZaplataCzesciowa")))
	}
}

// order checks the value of the order of an advance invoice (KSF-20).
func (k *fa3) order() {
	if k.kind != "ZAL" {
		return
	}
	z := k.fa.Elem("Zamowienie")
	n := z.Elem("WartoscZamowienia")
	d, ok := rules.Dec(n)
	if !ok {
		return
	}
	var amounts []*xmltree.Node
	for _, l := range z.Elems("ZamowienieWiersz") {
		amounts = append(amounts, l.Elems("P_11NettoZ")...)
		amounts = append(amounts, l.Elems("P_11VatZ")...)
	}
	if want := rules.SumDec(amounts); !d.Equal(want) {
		k.fail(RuleOrderValue, rules.Error, n, "WartoscZamowienia is %s, but P_11NettoZ and P_11VatZ of the order lines add up to %s", d, want)
	}
}
