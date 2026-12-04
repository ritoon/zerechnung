package invoice

import (
	"reflect"
	"strconv"
)

// Poland holds the data of the Polish structured invoice FA(3) of the KSeF
// (Krajowy System e-Faktur, schema of the logical structure FA(3) of the
// Ministry of Finance), and of its VAT RR invoice FA_RR(1), that the
// EN 16931 fields of the model do not carry.
// It is the national block of the invoice; Party.Poland, Line.Poland,
// VATBreakdown.Poland and DocumentReference.Poland hold the FA(3) data of
// these values. Package ksef reads and writes these blocks; the other
// packages do not carry them (see NationalData).
//
// When a value of a national block is set, ksef.Marshal writes it rather
// than what it would derive from the EN 16931 fields: the kind of invoice
// (RodzajFaktury) rather than the one of the type code (BT-3), the
// annotations rather than those of the VAT categories.
type Poland struct {
	// Created is the date and time the invoice was generated
	// (Naglowek/DataWytworzeniaFa), as written (xs:dateTime). ksef.Marshal
	// writes the issue date at midnight UTC when it is empty.
	Created string
	// SystemInfo names the system that generated the invoice
	// (Naglowek/SystemInfo).
	SystemInfo string
	// Kind is the kind of invoice (RodzajFaktury): VAT, KOR (correction),
	// ZAL (advance), ROZ (settlement of advances), UPR (simplified), KOR_ZAL
	// and KOR_ROZ (corrections of an advance or settlement invoice) in
	// FA(3); VAT_RR and KOR_VAT_RR (a VAT RR invoice of the purchase from a
	// flat-rate farmer and its correction) in FA_RR(1), which ksef.Marshal
	// writes for these two kinds. ksef.Marshal derives it from the type
	// code (BT-3) when it is empty.
	Kind string
	// IssuePlace is the place of issue (P_1M).
	IssuePlace string
	// CashAccounting, SelfBilling, ReverseCharge, SplitPayment and
	// Triangulation are the annotations P_16 (cash accounting method), P_17
	// (self-billing), P_18 (reverse charge), P_18A (split payment mechanism)
	// and P_23 (simplified triangular procedure), true for 1. ksef.Marshal
	// also writes P_17 for a self-billed invoice (389) and P_18 for an
	// invoice with a VAT category AE whose rate code is oo.
	CashAccounting bool
	SelfBilling    bool
	ReverseCharge  bool
	SplitPayment   bool
	Triangulation  bool
	// Exemption is the exemption from VAT (Adnotacje/Zwolnienie, P_19 and
	// P_19A, P_19B or P_19C).
	Exemption *PolandExemption
	// Margin is the margin scheme (Adnotacje/PMarzy) when P_PMarzy is 1:
	// "2" for tourism services (P_PMarzy_2), "3_1" for second-hand goods,
	// "3_2" for works of art and "3_3" for collectors' items and antiques
	// (P_PMarzy_3_1 to P_PMarzy_3_3).
	Margin string
	// CorrectionReason, CorrectionType, CorrectedPeriod and CorrectedNumber
	// come with a correction: its reason (PrzyczynaKorekty), its type
	// (TypKorekty: 1 effective at the date of the corrected invoice, 2 at
	// the date of the correction, 3 at another date), the period of the
	// invoices corrected by a discount (OkresFaKorygowanej) and the correct
	// number of an invoice issued with a wrong one (NrFaKorygowany). The
	// corrected invoices are the preceding invoice references (BG-3).
	CorrectionReason string
	CorrectionType   string
	CorrectedPeriod  string
	CorrectedNumber  string
	// AdvanceExchangeRate is the exchange rate of the advance received
	// (KursWalutyZ).
	AdvanceExchangeRate Decimal
	// ReceiptInvoice says that the invoice was issued for a receipt (FP),
	// RelatedParties that buyer and seller are related (TP).
	ReceiptInvoice bool
	RelatedParties bool
	// PaymentForm is the form of payment (Platnosc/FormaPlatnosci) when the
	// type code of the first payment means (BT-81) does not give it: 3
	// (voucher) and 5 (credit), whose code is ZZZ.
	PaymentForm string
	// PaidDate is the date of payment (Platnosc/DataZaplaty) of an invoice
	// paid in full (Zaplacono), whose paid amount (BT-113) is the total.
	PaidDate Date
}

// PolandExemption is the exemption from VAT of an invoice
// (Adnotacje/Zwolnienie): its legal basis (Text) in the Polish law (Basis
// "A", P_19A), in the VAT directive ("B", P_19B) or elsewhere ("C",
// P_19C). The text is also the exemption reason (BT-120) of the exempt VAT
// breakdowns.
type PolandExemption struct {
	Basis string
	Text  string
}

// PolandParty holds the FA(3) data of a party (Podmiot1, Podmiot2, or the
// factor of a Podmiot3, the payee) that the EN 16931 fields do not carry.
// The Polish tax identifier of a party (NIP) is its tax registration
// identifier (Party.TaxRegistrationID, BT-32 for the seller); with the
// prefix of the seller (PrefiksPodatnika) or the EU code of the buyer
// (KodUE), it is its VAT identifier.
type PolandParty struct {
	// EORI is the EORI number of the party (NrEORI).
	EORI string
	// Status is the status of the seller of an invoice FA(3), or of the
	// buyer, which issues it, of a VAT RR invoice FA_RR(1)
	// (StatusInfoPodatnika): 1 in liquidation, 2 in restructuring, 3 in
	// bankruptcy, 4 an inheritance.
	Status string
	// IDCountry is the country of the tax identifier of the buyer outside
	// the Union (KodKraju of NrID, the identifier being the first party
	// identifier, BT-46); NoID says that the buyer has no identifier
	// (BrakID).
	IDCountry string
	NoID      bool
	// CustomerNumber is the customer number of the party (NrKlienta),
	// BuyerID the identifier of the buyer that links a correction of its
	// data to the invoice (IDNabywcy).
	CustomerNumber string
	BuyerID        string
	// LocalGovernment and VATGroup say that the buyer is a unit of a local
	// government (JST) or a member of a VAT group (GV), true for 1.
	LocalGovernment bool
	VATGroup        bool
}

// PolandLine holds the FA(3) data of an invoice line (FaWiersz) that the
// EN 16931 fields do not carry.
type PolandLine struct {
	// UUID is the universal identifier of the line (UU_ID).
	UUID string
	// PKWiU, CN and PKOB are the codes of the item in the Polish
	// classification of goods and services, the Combined Nomenclature and
	// the Polish classification of buildings.
	PKWiU string
	CN    string
	PKOB  string
	// Unit is the unit of measure as written (P_8A) when it is not the
	// text that ksef.Marshal writes for the unit code (BT-130).
	Unit string
	// GrossPrice and GrossAmount are the unit price and the amount with VAT
	// (P_9B and P_11A); VATAmount is the VAT of the line (P_11Vat). When
	// the line gives no net price or amount (P_9A, P_11), the net price
	// (BT-146) and the net amount (BT-131) are derived from them and
	// PriceFromGross or AmountFromGross is set: ksef.Marshal then writes
	// the amounts with VAT alone. In a VAT RR invoice FA_RR(1), VATAmount
	// is the flat-rate refund of the line (P_10) and GrossAmount its amount
	// with the refund (P_11).
	GrossPrice      Decimal
	GrossAmount     Decimal
	VATAmount       Decimal
	PriceFromGross  bool
	AmountFromGross bool
	// RateCode is the rate code of the line (P_12) when its VAT category
	// and rate do not give it: "np II" (services taxed in another member
	// state, where the buyer accounts for the VAT, category AE). OSS says
	// that the rate (BT-152) is the one of another member state under the
	// one-stop shop procedure (P_12_XII). Margin says that the line falls
	// under the margin scheme, without rate code (category E).
	RateCode string
	OSS      bool
	Margin   bool
	// Annex15 marks goods and services of annex 15 of the VAT law
	// (P_12_Zal_15), subject to the split payment mechanism.
	Annex15 bool
	// Excise is the amount of excise duty (KwotaAkcyzy).
	Excise Decimal
	// GTU is the group of goods and services (GTU_01 to GTU_13), Procedure
	// the procedure marker (Procedura: WSTO_EE, IED, TT_D…).
	GTU       string
	Procedure string
	// ExchangeRate is the exchange rate of the line (KursWaluty).
	ExchangeRate Decimal
	// Before says that the line gives the state before the correction
	// (StanPrzed): its quantity and amounts are read negated, so that the
	// lines of a correction add up to its totals, and written back as they
	// were.
	Before bool
}

// PolandVAT holds the FA(3) data of a VAT breakdown: the group of the
// totals it was read from (Group, the suffix of P_13_x: "5" for the
// one-stop shop, "9" for services taxed in another member state, "11" for
// the margin schemes) when its VAT category and rate do not give it, and
// the VAT amount in zlotys (TaxAmountPLN, P_14_xW) of an invoice in another
// currency.
type PolandVAT struct {
	Group        string
	TaxAmountPLN Decimal
}

// PolandReference holds the FA(3) data of a corrected invoice
// (DaneFaKorygowanej): its KSeF number (NrKSeFFaKorygowanej), empty for an
// invoice issued outside the KSeF (NrKSeFN).
type PolandReference struct {
	KSeFNumber string
}

// nationalPoland appends to out the data of the Polish blocks, as
// NationalData lists it.
func (inv *Invoice) nationalPoland(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Poland != nil {
		add("Poland", inv.Poland)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"Payee", inv.Payee},
	} {
		if p.party != nil && p.party.Poland != nil {
			add(p.role+".Poland", p.party.Poland)
		}
	}
	for i := range inv.PrecedingInvoices {
		if p := inv.PrecedingInvoices[i].Poland; p != nil {
			add("PrecedingInvoices["+strconv.Itoa(i)+"].Poland", p)
		}
	}
	for i := range inv.Lines {
		if p := inv.Lines[i].Poland; p != nil {
			add("Lines["+strconv.Itoa(i)+"].Poland", p)
		}
	}
	for i := range inv.VATBreakdown {
		if p := inv.VATBreakdown[i].Poland; p != nil {
			add("VATBreakdown["+strconv.Itoa(i)+"].Poland", p)
		}
	}
	return out
}
