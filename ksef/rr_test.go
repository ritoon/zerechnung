package ksef_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ksef"
	"github.com/ritoon/zerechnung/validate"
)

// TestVersion checks the version of the KSeF invoices, given by the
// namespace of their root element.
func TestVersion(t *testing.T) {
	for doc, want := range map[string]string{
		`<Faktura xmlns="` + ksef.Namespace + `"/>`:   ksef.SchemaVersion,
		`<Faktura xmlns="` + ksef.NamespaceRR + `"/>`: ksef.SchemaVersionRR,
		`<Faktura/>`: "",
		`<FakturaRR xmlns="` + ksef.NamespaceRR + `"/>`: "",
	} {
		root, err := xmltree.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if got := ksef.Version(root); got != want || ksef.IsFaktura(root) != (want != "") {
			t.Errorf("Version(%s) = %q, IsFaktura %v, want %q", doc, got, ksef.IsFaktura(root), want)
		}
	}
	if ksef.Version(nil) != "" {
		t.Error("Version(nil) is set")
	}
}

// TestParseRR reads a VAT RR invoice in zlotys: the farmer is the seller,
// identified by its NIP and by its number at the buyer, the invoice is
// self-billed, the flat-rate refund is VAT of category S at its rate, and
// the transfer to the account of the farmer is a credit transfer.
func TestParseRR(t *testing.T) {
	inv := parse(t, rr)
	pl, l0, pm := inv.Poland, inv.Lines[0], inv.PaymentMeans[0]
	check(t, rr, map[string]any{
		"TypeCode": inv.TypeCode, "Number": inv.Number, "IssueDate": inv.IssueDate, "DeliveryDate": inv.DeliveryDate,
		"Kind": pl.Kind, "IssuePlace": pl.IssuePlace, "Created": pl.Created,
		"Seller": inv.Seller.TaxRegistrationID + " " + inv.Seller.VATID + " " + inv.Seller.IDs[0].ID, "Seller.Phone": inv.Seller.Contact.Phone,
		"Buyer": inv.Buyer.TaxRegistrationID, "Buyer.Email": inv.Buyer.Contact.Email,
		"Lines": len(inv.Lines), "Line0": l0.Item.Name + " / " + l0.Item.Description, "Line0.CN": l0.Poland.CN,
		"Line0.Quantity": l0.Quantity.String() + " " + l0.UnitCode, "Line0.Price": l0.NetPrice, "Line0.Net": l0.NetAmount,
		"Line0.VAT": l0.VATCategoryCode + " " + l0.VATRate.String() + " " + l0.Poland.VATAmount.String() + " " + l0.Poland.GrossAmount.String(),
		"VAT":       len(inv.VATBreakdown), "VAT0": vat(inv.VATBreakdown[0]),
		"Totals":      fmt.Sprint(inv.Totals.LineTotal, inv.Totals.TaxBasisTotal, inv.Totals.TaxTotal, inv.Totals.GrandTotal, inv.Totals.DuePayable),
		"TaxCurrency": inv.TaxCurrency, "PaymentMeans": pm.TypeCode + " " + pm.PayeeProprietaryID, "Notes": len(inv.Notes),
	}, map[string]string{
		"TypeCode": "389", "Number": "RR/2026/03/014", "IssueDate": "2026-03-16", "DeliveryDate": "2026-03-13",
		"Kind": "VAT_RR", "IssuePlace": "Piaseczno", "Created": "2026-03-16T08:15:00Z",
		"Seller": "8291003006  D-0457", "Seller.Phone": "600100200",
		"Buyer": "9510001204", "Buyer.Email": "skup@example.pl",
		"Lines": "2", "Line0": "Jabłka deserowe Ligol / klasa I", "Line0.CN": "0808 10 80",
		"Line0.Quantity": "1200 KGM", "Line0.Price": "1.50", "Line0.Net": "1800.00",
		"Line0.VAT": "S 7 126.00 1926.00",
		"VAT":       "1", "VAT0": "S 7 2850.00 199.50",
		"Totals":      "2850.00 2850.00 199.50 3049.50 3049.50",
		"TaxCurrency": "", "PaymentMeans": "30 61109010140000071219812874", "Notes": "1",
	})
	if got := inv.Unmodeled(); !slices.Equal(got, []string{"FakturaRR/P_12_2", "FakturaRR/DokumentZaplaty", "PaymentMeans[0]: NazwaBanku"}) {
		t.Errorf("Unmodeled = %q", got)
	}
}

// TestParseRRCorrection reads the correction of a VAT RR invoice: the line
// before the correction is negated, and the totals are the difference.
func TestParseRRCorrection(t *testing.T) {
	inv := parse(t, rrCorrection)
	pl, before, after := inv.Poland, inv.Lines[0], inv.Lines[1]
	check(t, rrCorrection, map[string]any{
		"TypeCode": inv.TypeCode, "Kind": pl.Kind, "Reason": pl.CorrectionReason, "Type": pl.CorrectionType,
		"Preceding":  len(inv.PrecedingInvoices),
		"Preceding0": inv.PrecedingInvoices[0].ID + " " + inv.PrecedingInvoices[0].IssueDate.String() + " " + inv.PrecedingInvoices[0].Poland.KSeFNumber,
		"Before":     fmt.Sprint(before.Poland.Before, " ", before.Quantity, " ", before.NetAmount, " ", before.DeliveryDate),
		"After":      fmt.Sprint(after.Poland.Before, " ", after.Quantity, " ", after.NetAmount),
		"VAT0":       vat(inv.VATBreakdown[0]), "LineTotal": inv.Totals.LineTotal, "GrandTotal": inv.Totals.GrandTotal,
	}, map[string]string{
		"TypeCode": "384", "Kind": "KOR_VAT_RR", "Reason": "Zmniejszenie ilości po ponownym ważeniu", "Type": "2",
		"Preceding": "1", "Preceding0": "RR/2026/03/014 2026-03-16 9510001204-20260316-1A2B3C-4D5E6F-B8",
		"Before": "true -1200 -1800.00 2026-03-13",
		"After":  "false 1150 1725.00",
		"VAT0":   "S 7 -75.00 -5.25", "LineTotal": "-75.00", "GrandTotal": "-80.25",
	})
}

// TestParseRREUR reads a VAT RR invoice in euros: the refund in zlotys is
// the VAT total in the tax currency, the exchange rates of the lines and
// the status of the buyer are read, and the data that EN 16931 does not
// carry are kept as extensions.
func TestParseRREUR(t *testing.T) {
	inv := parse(t, rrEUR)
	l0, l1, pm := inv.Lines[0], inv.Lines[1], inv.PaymentMeans[0]
	check(t, rrEUR, map[string]any{
		"Currency": inv.Currency + " " + inv.TaxCurrency, "TaxTotalInTaxCurrency": inv.Totals.TaxTotalInTaxCurrency,
		"VAT0":   vat(inv.VATBreakdown[0]),
		"Line0":  l0.Quantity.String() + " " + l0.UnitCode + " " + l0.Poland.ExchangeRate.String() + " " + l0.Poland.PKWiU + " " + l0.Poland.UUID,
		"Line1":  l1.Item.GlobalID.Scheme + " " + l1.Item.GlobalID.ID + " " + l1.DeliveryDate.String(),
		"Status": inv.Buyer.Poland.Status, "PaymentMeans": pm.TypeCode + " " + pm.PayeeIBAN + " " + pm.PayeeBIC,
	}, map[string]string{
		"Currency": "EUR PLN", "TaxTotalInTaxCurrency": "1189.05",
		"VAT0":   "S 6.5 4300.00 279.50",
		"Line0":  "12.5 TNE 4.25 01.11.12.0 3f2a9c1e-5b7d-4e8a-9f10-2c4d6e8a0b12",
		"Line1":  "0160 5901234123457 2026-03-05",
		"Status": "2", "PaymentMeans": "30 PL61109010140000071219812874 TESTPLPW",
	})
	want := []string{"Podmiot3", "FakturaRR/P_11_1W", "FakturaRR/P_12_1W", "FakturaRR/P_12_2", "FakturaRR/DodatkowyOpis",
		"FakturaRR/Rozliczenie", "FakturaRR/Platnosc/RachunekBankowy2", "Stopka/Rejestry", "Seller: AdresKoresp"}
	if got := inv.Unmodeled(); !slices.Equal(got, want) {
		t.Errorf("Unmodeled = %q, want %q", got, want)
	}
}

// farmerPurchase returns an invoice of the purchase of products from a
// flat-rate farmer, with the EN 16931 fields only and the kind VAT_RR: the
// refund at 7 and 6.5 % is VAT of category S.
func farmerPurchase() *invoice.Invoice {
	d, date := invoice.MustDecimal, invoice.MustDate
	return &invoice.Invoice{
		Profile: invoice.ProfileEN16931, Number: "RR/2026/11/0003", TypeCode: "389", IssueDate: date("2026-11-30"),
		Currency: "PLN", DeliveryDate: date("2026-11-27"),
		Seller: invoice.Party{Name: "Gospodarstwo Rolne Piotr Testowy", TaxRegistrationID: "8291003006",
			IDs:     []invoice.Identifier{{ID: "D-0012"}},
			Address: invoice.Address{Line1: "Zalesie 3", City: "Grójec", PostCode: "05-600", CountryCode: "PL"}},
		Buyer: invoice.Party{Name: "Przetwórnia Testowa S.A.", VATID: "PL9510001204",
			Address: invoice.Address{Line1: "ul. Polna 8", City: "Piaseczno", PostCode: "05-500", CountryCode: "PL"}},
		PaymentMeans: []invoice.PaymentMeans{{TypeCode: "30", PayeeProprietaryID: "61109010140000071219812874"}},
		Poland:       &invoice.Poland{Kind: ksef.KindRR},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Wiśnie", Description: "do przetwórstwa"}, Quantity: d("800"), UnitCode: "KGM",
				NetPrice: d("3.20"), NetAmount: d("2560.00"), VATCategoryCode: "S", VATRate: d("7")},
			{ID: "2", Item: invoice.Item{Name: "Mleko surowe", Description: "klasa ekstra"}, Quantity: d("1000"), UnitCode: "LTR",
				NetPrice: d("2.00"), NetAmount: d("2000.00"), VATCategoryCode: "S", VATRate: d("6.5")},
		},
		VATBreakdown: []invoice.VATBreakdown{
			{CategoryCode: "S", Rate: d("7"), TaxableAmount: d("2560.00"), TaxAmount: d("179.20")},
			{CategoryCode: "S", Rate: d("6.5"), TaxableAmount: d("2000.00"), TaxAmount: d("130.00")},
		},
		Totals: invoice.Totals{LineTotal: d("4560.00"), TaxBasisTotal: d("4560.00"), TaxTotal: d("309.20"),
			GrandTotal: d("4869.20"), DuePayable: d("4869.20")},
	}
}

// TestMarshalRR writes an invoice of kind VAT_RR in FA_RR(1): Marshal
// derives the refund and the gross amount of the lines and the amount in
// words, loses nothing and writes a valid invoice that reads back to the
// same values.
func TestMarshalRR(t *testing.T) {
	inv := farmerPurchase()
	if l := losses(t, inv); l != nil {
		t.Errorf("lost %q", l)
	}
	out := marshal(t, inv, nil)
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Fatalf("written:\n%s\n%s", r, out)
	}
	for _, s := range []string{
		`<Faktura xmlns="` + ksef.NamespaceRR + `">`,
		`<KodFormularza kodSystemowy="FA_RR (1)" wersjaSchemy="1-1E">FA_RR</KodFormularza><WariantFormularza>1</WariantFormularza>`,
		"<Podmiot1><DaneIdentyfikacyjne><NIP>8291003006</NIP><Nazwa>Gospodarstwo Rolne Piotr Testowy</Nazwa></DaneIdentyfikacyjne>",
		"<AdresL1>Zalesie 3</AdresL1><AdresL2>05-600 Grójec</AdresL2></Adres><NrKontrahenta>D-0012</NrKontrahenta></Podmiot1>",
		"<Podmiot2><DaneIdentyfikacyjne><NIP>9510001204</NIP>",
		"<P_4A>2026-11-27</P_4A><P_4B>2026-11-30</P_4B><P_4C>RR/2026/11/0003</P_4C>",
		"<P_11_1>4560.00</P_11_1><P_11_2>309.20</P_11_2><P_12_1>4869.20</P_12_1>",
		"<P_12_2>cztery tysiące osiemset sześćdziesiąt dziewięć złotych 20/100</P_12_2><RodzajFaktury>VAT_RR</RodzajFaktury>",
		"<P_5>Wiśnie</P_5><P_6A>kg</P_6A><P_6B>800</P_6B><P_6C>do przetwórstwa</P_6C><P_7>3.20</P_7><P_8>2560.00</P_8><P_9>7</P_9><P_10>179.20</P_10><P_11>2739.20</P_11>",
		"<P_9>6.5</P_9><P_10>130.00</P_10><P_11>2130.00</P_11>",
		"<Platnosc><FormaPlatnosci>1</FormaPlatnosci><RachunekBankowy1><NrRB>61109010140000071219812874</NrRB></RachunekBankowy1></Platnosc>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	back, err := ksef.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "read back", map[string]any{
		"TypeCode": back.TypeCode, "Seller": back.Seller.TaxRegistrationID + " " + back.Seller.IDs[0].ID,
		"Buyer": back.Buyer.TaxRegistrationID, "Line1": back.Lines[1].UnitCode + " " + back.Lines[1].Item.Description,
		"VAT": len(back.VATBreakdown), "VAT0": vat(back.VATBreakdown[0]), "VAT1": vat(back.VATBreakdown[1]),
		"GrandTotal": back.Totals.GrandTotal, "PaymentMeans": back.PaymentMeans[0].TypeCode,
	}, map[string]string{
		"TypeCode": "389", "Seller": "8291003006 D-0012",
		"Buyer": "9510001204", "Line1": "LTR klasa ekstra",
		"VAT": "2", "VAT0": "S 7 2560.00 179.20", "VAT1": "S 6.5 2000.00 130.00",
		"GrandTotal": "4869.20", "PaymentMeans": "30",
	})
	roundTrip(t, "farmer purchase", out)
}

// TestMarshalRRCorrection writes a credit note of kind KOR_VAT_RR: the
// correction block names the invoice corrected, and the amount in words
// starts with minus.
func TestMarshalRRCorrection(t *testing.T) {
	d := invoice.MustDecimal
	inv := farmerPurchase()
	inv.TypeCode, inv.Poland.Kind, inv.Poland.CorrectionReason = "384", ksef.KindRRCorrection, "Zwrot części towaru"
	inv.PrecedingInvoices = []invoice.DocumentReference{{ID: "RR/2026/11/0003", IssueDate: invoice.MustDate("2026-11-30")}}
	inv.Lines = inv.Lines[:1]
	inv.Lines[0].Quantity, inv.Lines[0].NetAmount = d("-100"), d("-320.00")
	inv.VATBreakdown = []invoice.VATBreakdown{{CategoryCode: "S", Rate: d("7"), TaxableAmount: d("-320.00"), TaxAmount: d("-22.40")}}
	inv.Totals = invoice.Totals{LineTotal: d("-320.00"), TaxBasisTotal: d("-320.00"), TaxTotal: d("-22.40"),
		GrandTotal: d("-342.40"), DuePayable: d("-342.40")}
	out := marshal(t, inv, nil)
	for _, s := range []string{
		"<P_12_2>minus trzysta czterdzieści dwa złote 40/100</P_12_2><RodzajFaktury>KOR_VAT_RR</RodzajFaktury><PrzyczynaKorekty>Zwrot części towaru</PrzyczynaKorekty>",
		"<DaneFaKorygowanej><DataWystFaKorygowanej>2026-11-30</DataWystFaKorygowanej><NrFaKorygowanej>RR/2026/11/0003</NrFaKorygowanej><NrKSeFN>1</NrKSeFN></DaneFaKorygowanej>",
		"<P_6B>-100</P_6B>", "<P_10>-22.40</P_10><P_11>-342.40</P_11>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	roundTrip(t, "farmer correction", out)
}

// TestMarshalRRLosses writes in FA_RR(1) the data that it cannot carry:
// strict Marshal reports them with the version of the structure.
func TestMarshalRRLosses(t *testing.T) {
	inv := farmerPurchase()
	inv.TypeCode = "380"
	inv.Payee = &invoice.Party{Name: "Faktor Test S.A."}
	inv.Lines[1].VATCategoryCode, inv.Lines[1].VATRate = "E", invoice.MustDecimal("0")
	inv.VATBreakdown[1] = invoice.VATBreakdown{CategoryCode: "E", Rate: invoice.MustDecimal("0"),
		TaxableAmount: invoice.MustDecimal("2000.00"), TaxAmount: invoice.MustDecimal("0.00"), ExemptionReason: "art. 43"}
	inv.VATBreakdown[0].Rate = invoice.MustDecimal("8")
	inv.PaymentMeans[0].TypeCode = "48"
	inv.PaymentTerms = []invoice.PaymentTerms{{Description: "14 dni"}}
	inv.Poland.SplitPayment = true
	_, err := ksef.Marshal(inv, &ksef.MarshalOptions{Strict: true})
	var le *ksef.LossError
	if !errors.As(err, &le) {
		t.Fatalf("strict Marshal: %v", err)
	}
	for _, term := range []string{"BT-3", "BG-10", "BT-118", "BT-119", "BT-120", "BT-151", "BT-20", "EXT Poland"} {
		if !slices.Contains(le.Terms, term) {
			t.Errorf("losses %q without %s", le.Terms, term)
		}
	}
	if !strings.Contains(err.Error(), ksef.SchemaVersionRR) {
		t.Errorf("error %q does not name %s", err, ksef.SchemaVersionRR)
	}
	out := string(marshal(t, inv, nil))
	if !strings.Contains(out, "<PlatnoscInna>1</PlatnoscInna><OpisPlatnosci>48</OpisPlatnosci>") {
		t.Errorf("payment by card not written as another form:\n%s", out)
	}
}
