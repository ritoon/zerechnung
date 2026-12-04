package ksef_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ksef"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test documents of testdata are fictitious invoices written for the
// tests, whose NIP have valid check digits: a domestic sale with a factor,
// an intra-Community supply in euros, a correction, a sale under the margin
// scheme and a distance sale under the one-stop shop procedure; three VAT RR
// invoices FA_RR(1) of purchases from flat-rate farmers: in zlotys, its
// correction and in euros with the amounts in zlotys; and the example
// invoice of the PDF generator of the Ministry of Finance (see
// testdata/NOTICE). TestOfficialSamples reads the examples of the ministry
// from FX_KSEF.
const (
	sale          = "testdata/sprzedaz.xml"
	intraEU       = "testdata/wdt-eur.xml"
	correction    = "testdata/korekta.xml"
	margin        = "testdata/marza.xml"
	oneStopShop   = "testdata/oss.xml"
	generator     = "testdata/pdf-generator-invoice.xml"
	rr            = "testdata/rr.xml"
	rrCorrection  = "testdata/rr-korekta.xml"
	rrEUR         = "testdata/rr-eur.xml"
	germanInvoice = "../testdata/EN16931_Einfach.cii.xml"
	creditNote    = "../testdata/ubl-tc434-creditnote1.xml"
)

var samples = []string{sale, intraEU, correction, margin, oneStopShop, generator, rr, rrCorrection, rrEUR}

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, name string) *invoice.Invoice {
	t.Helper()
	inv, err := ksef.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *ksef.MarshalOptions) []byte {
	t.Helper()
	out, err := ksef.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := ksef.Marshal(inv, &ksef.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *ksef.LossError
	if !errors.As(err, &le) {
		t.Fatalf("strict Marshal: %v", err)
	}
	return le.Terms
}

// check compares the values of an invoice, formatted with %v, to those
// expected.
func check(t *testing.T, name string, got map[string]any, want map[string]string) {
	t.Helper()
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if g := fmt.Sprint(got[k]); g != want[k] {
			t.Errorf("%s: %s = %q, want %q", name, k, g, want[k])
		}
	}
}

// vat formats a VAT breakdown as its category, rate, taxable amount, tax
// amount, exemption reason code and group of the totals.
func vat(vb invoice.VATBreakdown) string {
	s := vb.CategoryCode + " " + vb.Rate.String() + " " + vb.TaxableAmount.String() + " " + vb.TaxAmount.String()
	if vb.ExemptionReasonCode != "" {
		s += " " + vb.ExemptionReasonCode
	}
	if vb.Poland != nil && vb.Poland.Group != "" {
		s += " group " + vb.Poland.Group
	}
	return s
}

// onlyScope reports whether the report of an invoice FA(3) holds only the
// warning on the scope of the checks (KSF-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "KSF-02"
}

// roundTrip checks that the invoice of data is valid, is written without
// loss into a valid invoice that reads back to the same invoice, and that
// writing it again gives the same document.
func roundTrip(t *testing.T, name string, data []byte) {
	t.Helper()
	if r := validate.XML(data, nil); !onlyScope(r) {
		t.Errorf("%s:\n%s", name, r)
	}
	inv, err := ksef.Parse(data)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if l := losses(t, inv); l != nil {
		t.Errorf("%s: lost %q", name, l)
	}
	out := marshal(t, inv, &ksef.MarshalOptions{Indent: true})
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("%s: written:\n%s\n%s", name, r, out)
	}
	back, err := ksef.Parse(out)
	if err != nil {
		t.Errorf("%s: read back: %v", name, err)
		return
	}
	if !reflect.DeepEqual(back, inv) {
		t.Errorf("%s: the invoice read back differs", name)
	}
	if again := marshal(t, back, &ksef.MarshalOptions{Indent: true}); !bytes.Equal(again, out) {
		t.Errorf("%s: second Marshal differs", name)
	}
	if compact := marshal(t, inv, nil); !bytes.Equal(bytes.Join(bytes.Fields(compact), nil), bytes.Join(bytes.Fields(out), nil)) {
		t.Errorf("%s: Marshal without Indent differs beyond white space", name)
	}
}

// TestRoundTrip reads the invoices of testdata and writes them back.
func TestRoundTrip(t *testing.T) {
	for _, name := range samples {
		roundTrip(t, name, read(t, name))
	}
}

// TestParseSale reads a domestic sale: the NIP with the prefix of the seller
// is its VAT identifier, the factor is the payee, the totals by group give
// the VAT breakdown and the exemption its reason.
func TestParseSale(t *testing.T) {
	inv := parse(t, sale)
	l0, l2, l3, l4 := inv.Lines[0], inv.Lines[2], inv.Lines[3], inv.Lines[4]
	pm, pl := inv.PaymentMeans[0], inv.Poland
	check(t, sale, map[string]any{
		"Number": inv.Number, "IssueDate": inv.IssueDate, "TypeCode": inv.TypeCode, "Profile": inv.Profile, "Currency": inv.Currency,
		"DeliveryDate": inv.DeliveryDate, "DespatchAdvice": inv.DespatchAdviceReference, "Contract": inv.ContractReference,
		"Order": inv.PurchaseOrderReference, "Notes": len(inv.Notes),
		"Seller":         inv.Seller.Name + " | " + inv.Seller.VATID + " | " + inv.Seller.TaxRegistrationID,
		"Seller.Address": inv.Seller.Address, "Seller.Contact": *inv.Seller.Contact,
		"Buyer": inv.Buyer.Name + " | " + inv.Buyer.VATID + " | " + inv.Buyer.TaxRegistrationID, "Buyer.Poland": *inv.Buyer.Poland,
		"Payee":  inv.Payee.Name + " | " + inv.Payee.TaxRegistrationID,
		"Poland": pl.Created + " | " + pl.SystemInfo + " | " + pl.Kind + " | " + pl.IssuePlace, "SplitPayment": pl.SplitPayment,
		"Exemption": *pl.Exemption, "Lines": len(inv.Lines),
		"Line0": l0.ID + " | " + l0.Item.Name + " | " + l0.Item.SellerID + " | " + l0.Quantity.String() + " " + l0.UnitCode + " | " +
			l0.NetPrice.String() + " | " + l0.NetAmount.String() + " | " + l0.VATCategoryCode + " " + l0.VATRate.String(),
		"Line0.GlobalID": l0.Item.GlobalID, "Line0.Allowance": l0.AllowancesCharges[0].Amount.String() + " " + l0.AllowancesCharges[0].ReasonCode,
		"Line0.PKWiU": l0.Poland.PKWiU, "Line2": l2.UnitCode + " " + l2.Poland.CN + " " + fmt.Sprint(l2.Poland.Annex15),
		"Line3": l3.UnitCode + " " + l3.VATCategoryCode + " " + l3.VATRate.String(),
		"Line4": l4.UnitCode + " " + l4.VATCategoryCode + " " + l4.VATRate.String(), "Line4.Poland": l4.Poland,
		"VAT0": vat(inv.VATBreakdown[0]), "VAT1": vat(inv.VATBreakdown[1]), "VAT2": vat(inv.VATBreakdown[2]),
		"VAT2.Reason":  inv.VATBreakdown[2].ExemptionReason,
		"PaymentMeans": pm.TypeCode + " " + pm.PayeeIBAN + " " + pm.PayeeBIC, "DueDate": inv.PaymentTerms[0].DueDate,
		"Totals": inv.Totals.LineTotal.String() + " " + inv.Totals.TaxBasisTotal.String() + " " + inv.Totals.TaxTotal.String() + " " +
			inv.Totals.GrandTotal.String() + " " + inv.Totals.DuePayable.String(),
		"Unmodeled": inv.Unmodeled(),
	}, map[string]string{
		"Number": "FV/2026/02/0017", "IssueDate": "2026-02-16", "TypeCode": "380", "Profile": "EN 16931", "Currency": "PLN",
		"DeliveryDate": "2026-02-13", "DespatchAdvice": "WZ/2026/02/0009", "Contract": "UM/2026/003", "Order": "ZAM/2026/0117", "Notes": "1",
		"Seller":         "Warsztat Stolarski Fikcja sp. z o.o. | PL5250000015 | 5250000015",
		"Seller.Address": "{ul. Przykładowa 12 00-950 Warszawa     PL}", "Seller.Contact": "{  22 000 00 00 biuro@example.pl}",
		"Buyer": "Hurtownia Testowa S.A. |  | 7771002006", "Buyer.Poland": "{   false K-0042  false false}",
		"Payee":  "Faktoring Wzorcowy S.A. | 9543210002",
		"Poland": "2026-02-16T09:30:00Z | Fikcyjny system fakturowy 1.0 | VAT | Warszawa", "SplitPayment": "true",
		"Exemption": "{A art. 43 ust. 1 pkt 29 lit. c ustawy o VAT}", "Lines": "5",
		"Line0":          "1 | Stół dębowy 160x90 | ST-160 | 2 H87 | 1500.00 | 2900.00 | S 23",
		"Line0.GlobalID": "{5901234123457 0160}", "Line0.Allowance": "100.00 95",
		"Line0.PKWiU": "31.09.12.0", "Line2": "KGM 7210 true", "Line3": "E48 S 8", "Line4": "HUR E 0", "Line4.Poland": "<nil>",
		"VAT0": "S 23 14500.00 3335.00", "VAT1": "S 8 500.00 40.00", "VAT2": "E 0 800.00 0",
		"VAT2.Reason":  "art. 43 ust. 1 pkt 29 lit. c ustawy o VAT",
		"PaymentMeans": "30 PL61109010140000071219812874 WBKPPLPP", "DueDate": "2026-03-02",
		"Totals": "15800.00 15800.00 3375.00 19175.00 19175.00",
		"Unmodeled": "[Fa/DodatkowyOpis Fa/Platnosc/Skonto Fa/WarunkiTransakcji/Umowy/DataUmowy Fa/WarunkiTransakcji/Zamowienia/DataZamowienia " +
			"Stopka/Rejestry PaymentMeans[0]: NazwaBanku]",
	})
}

// TestParseIntraEU reads an intra-Community supply in euros: the EU VAT
// number of the buyer is its VAT identifier, the VAT in zlotys is BT-111,
// the services taxed in the member state of the buyer are under the reverse
// charge.
func TestParseIntraEU(t *testing.T) {
	inv := parse(t, intraEU)
	l0, l1 := inv.Lines[0], inv.Lines[1]
	check(t, intraEU, map[string]any{
		"Currency": inv.Currency, "TaxCurrency": inv.TaxCurrency, "TaxTotalInTaxCurrency": inv.Totals.TaxTotalInTaxCurrency,
		"Seller.EORI": inv.Seller.Poland.EORI, "Buyer.VATID": inv.Buyer.VATID, "Buyer.Address": inv.Buyer.Address,
		"Line0": l0.VATCategoryCode + " " + l0.VATRate.String() + " " + l0.Poland.ExchangeRate.String(),
		"Line1": l1.VATCategoryCode + " " + l1.VATRate.String() + " " + l1.Poland.RateCode,
		"VAT0":  vat(inv.VATBreakdown[0]), "VAT0.PLN": inv.VATBreakdown[0].Poland.TaxAmountPLN,
		"VAT1": vat(inv.VATBreakdown[1]), "VAT2": vat(inv.VATBreakdown[2]), "Order": inv.PurchaseOrderReference,
		"ReverseCharge": inv.Poland.ReverseCharge, "Unmodeled": inv.Unmodeled(),
	}, map[string]string{
		"Currency": "EUR", "TaxCurrency": "PLN", "TaxTotalInTaxCurrency": "195.50",
		"Seller.EORI": "PL113000045300000", "Buyer.VATID": "DE123456789", "Buyer.Address": "{Musterstraße 1 10115 Berlin     DE}",
		"Line0": "K 0 4.25", "Line1": "AE 0 np II",
		"VAT0": "S 23 200.00 46.00", "VAT0.PLN": "195.50",
		"VAT1": "K 0 3600.00 0 VATEX-EU-IC", "VAT2": "AE 0 500.00 0 VATEX-EU-AE group 9", "Order": "PO-4711",
		"ReverseCharge": "false", "Unmodeled": "[Fa/WarunkiTransakcji/WarunkiDostawy]",
	})
	if out := string(marshal(t, inv, nil)); !strings.Contains(out, "<P_18>2</P_18>") {
		t.Errorf("the services taxed in another member state are written as a domestic reverse charge:\n%s", out)
	}
}

// TestParseCorrection reads a correction: the corrected invoice is the
// preceding invoice reference, the line of the state before the correction
// is read negated, so that the lines add up to the totals.
func TestParseCorrection(t *testing.T) {
	inv := parse(t, correction)
	l0, l1, pr := inv.Lines[0], inv.Lines[1], inv.PrecedingInvoices[0]
	check(t, correction, map[string]any{
		"TypeCode": inv.TypeCode, "Kind": inv.Poland.Kind, "Reason": inv.Poland.CorrectionReason, "Type": inv.Poland.CorrectionType,
		"Preceding": pr.ID + " " + pr.IssueDate.String() + " " + pr.Poland.KSeFNumber,
		"Line0":     l0.Quantity.String() + " " + l0.NetPrice.String() + " " + l0.NetAmount.String() + " " + fmt.Sprint(l0.Poland.Before),
		"Line1":     l1.Quantity.String() + " " + l1.NetAmount.String() + " " + fmt.Sprint(l1.Poland),
		"VAT0":      vat(inv.VATBreakdown[0]), "LineTotal": inv.Totals.LineTotal, "GrandTotal": inv.Totals.GrandTotal,
		"PaymentMeans": inv.PaymentMeans[0].TypeCode + " " + inv.PaymentMeans[0].PayeeIBAN,
	}, map[string]string{
		"TypeCode": "384", "Kind": "KOR", "Reason": "Zwrot jednego monitora", "Type": "2",
		"Preceding": "FV/2026/01/0101 2026-01-20 6010007774-20260120-0A1B2C-3D4E5F-A7",
		"Line0":     "-4 900.00 -3600.00 true", "Line1": "3 2700.00 <nil>",
		"VAT0": "S 23 -900.00 -207.00", "LineTotal": "-900.00", "GrandTotal": "-1107.00",
		"PaymentMeans": "30 PL61109010140000071219812874",
	})
}

// TestParseMargin reads a sale of second-hand goods under the margin scheme:
// the lines give their amounts with VAT only, the net amounts are derived
// from them, the category is E with the exemption reason code of the
// scheme; the invoice is paid.
func TestParseMargin(t *testing.T) {
	inv := parse(t, margin)
	l0 := inv.Lines[0]
	check(t, margin, map[string]any{
		"Margin": inv.Poland.Margin, "Buyer": inv.Buyer.Name + " " + fmt.Sprint(inv.Buyer.Poland.NoID),
		"Line0": l0.VATCategoryCode + " " + l0.VATRate.String() + " " + l0.NetPrice.String() + " " + l0.NetAmount.String(),
		"Line0.Poland": l0.Poland.GrossPrice.String() + " " + l0.Poland.GrossAmount.String() + " " +
			fmt.Sprint(l0.Poland.PriceFromGross, l0.Poland.AmountFromGross, l0.Poland.Margin),
		"VAT0": vat(inv.VATBreakdown[0]), "Paid": inv.Totals.PaidAmount.String() + " " + inv.Totals.DuePayable.String(),
		"PaidDate": inv.Poland.PaidDate, "PaymentMeans": inv.PaymentMeans[0].TypeCode,
	}, map[string]string{
		"Margin": "3_1", "Buyer": "Anna Testowa true",
		"Line0": "E 0 1800.00 1800.00", "Line0.Poland": "1800.00 1800.00 true true true",
		"VAT0": "E 0 2460.00 0 VATEX-EU-F", "Paid": "2460.00 0.00", "PaidDate": "2026-02-20", "PaymentMeans": "10",
	})
}

// TestParseOneStopShop reads a distance sale under the one-stop shop
// procedure: the rate of the member state of the buyer is the VAT rate of
// the lines and of the breakdown, which keeps its group.
func TestParseOneStopShop(t *testing.T) {
	inv := parse(t, oneStopShop)
	l0 := inv.Lines[0]
	check(t, oneStopShop, map[string]any{
		"Line0": l0.VATCategoryCode + " " + l0.VATRate.String() + " " + fmt.Sprint(l0.Poland.OSS) + " " + l0.Poland.Procedure,
		"VAT0":  vat(inv.VATBreakdown[0]), "PaymentMeans": inv.PaymentMeans[0].TypeCode, "Buyer.Address": inv.Buyer.Address.CountryCode,
	}, map[string]string{
		"Line0": "S 19 true WSTO_EE", "VAT0": "S 19 120.00 22.80 group 5", "PaymentMeans": "48", "Buyer.Address": "DE",
	})
}

// TestEN16931 writes the invoices of testdata in UBL and checks them against
// the EN 16931 rules: only the data that FA(3) and FA_RR(1) do not require
// is missing, an identifier of a seller whose NIP has no prefix (BR-CO-26:
// the VAT identifier in FA(3), the number of the farmer at the buyer,
// NrKontrahenta, in FA_RR(1)) and the country of delivery of an
// intra-Community supply (BR-IC-12).
func TestEN16931(t *testing.T) {
	want := map[string][]string{generator: {"BR-CO-26"}, intraEU: {"BR-IC-12"}, rrEUR: {"BR-CO-26"}}
	for _, name := range samples {
		out, err := ubl.Marshal(parse(t, name), nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		r := validate.XML(out, nil)
		var errs []string
		for _, f := range r.Findings {
			if f.Severity == validate.Error {
				errs = append(errs, f.Rule)
			}
		}
		if !slices.Equal(errs, want[name]) {
			t.Errorf("%s: errors %q, want %q\n%s", name, errs, want[name], r)
		}
	}
}

// TestExtensions checks that the data that the model does not carry is kept
// as extensions that Marshal writes back in place, and that an element of
// another namespace is kept and reported lost.
func TestExtensions(t *testing.T) {
	inv := parse(t, sale)
	out := string(marshal(t, inv, nil))
	for _, s := range []string{
		"<RodzajFaktury>VAT</RodzajFaktury><DodatkowyOpis><NrWiersza>1</NrWiersza>",
		"<NazwaBanku>Bank Przykładowy S.A.</NazwaBanku></RachunekBankowy><Skonto>",
		"<Umowy><DataUmowy>2026-01-10</DataUmowy><NrUmowy>UM/2026/003</NrUmowy></Umowy>",
		"</Informacje><Rejestry><PelnaNazwa>",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("%q not written back:\n%s", s, out)
		}
	}

	doc := strings.Replace(string(read(t, sale)), "<Nazwa>Warsztat", `<x:uwaga xmlns:x="urn:example">pilne</x:uwaga><Nazwa>Warsztat`, 1)
	inv, err := ksef.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got := inv.Unmodeled(); !slices.Contains(got, "Seller: DaneIdentyfikacyjne/uwaga") {
		t.Errorf("Unmodeled = %q", got)
	}
	if l := losses(t, inv); !slices.Equal(l, []string{"EXT Seller: DaneIdentyfikacyjne/uwaga"}) {
		t.Errorf("losses = %q", l)
	}
	if strings.Contains(string(marshal(t, inv, nil)), "uwaga") {
		t.Error("Marshal writes the foreign element")
	}
}

// polishInvoice returns an invoice in zlotys of a Polish seller to a Polish
// buyer, with the EN 16931 fields only: two VAT rates and an exempt line.
func polishInvoice() *invoice.Invoice {
	d, date := invoice.MustDecimal, invoice.MustDate
	return &invoice.Invoice{
		Profile: invoice.ProfileEN16931, Number: "ZR/2026/0042", TypeCode: "380", IssueDate: date("2026-11-30"),
		Currency: "PLN", DeliveryDate: date("2026-11-28"), PurchaseOrderReference: "PO-77", ContractReference: "UM/2026/3",
		Notes: []invoice.Note{{Content: "Dziękujemy."}},
		Seller: invoice.Party{Name: "Przykładowa Stolarnia sp. z o.o.", VATID: "PL5250000015",
			Address: invoice.Address{Line1: "ul. Leśna 1", City: "Warszawa", PostCode: "00-001", CountryCode: "PL"},
			Contact: &invoice.Contact{Email: "biuro@example.pl"}},
		Buyer: invoice.Party{Name: "Sklep Meblowy Wzór S.A.", TaxRegistrationID: "7771002006",
			Address: invoice.Address{Line1: "ul. Rynek 2", City: "Poznań", PostCode: "60-001", CountryCode: "PL"}},
		PaymentMeans: []invoice.PaymentMeans{{TypeCode: "30", PayeeIBAN: "PL61109010140000071219812874"}},
		PaymentTerms: []invoice.PaymentTerms{{DueDate: date("2026-12-14")}},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Półka dębowa", SellerID: "POL-01"}, Quantity: d("2"), UnitCode: "H87",
				NetPrice: d("250.00"), NetAmount: d("500.00"), VATCategoryCode: "S", VATRate: d("23")},
			{ID: "2", Item: invoice.Item{Name: "Montaż"}, Quantity: d("1"), UnitCode: "E48",
				NetPrice: d("100.00"), NetAmount: d("100.00"), VATCategoryCode: "S", VATRate: d("8")},
			{ID: "3", Item: invoice.Item{Name: "Szkolenie"}, Quantity: d("2"), UnitCode: "HUR",
				NetPrice: d("50.00"), NetAmount: d("100.00"), VATCategoryCode: "E", VATRate: d("0")},
		},
		VATBreakdown: []invoice.VATBreakdown{
			{CategoryCode: "S", Rate: d("23"), TaxableAmount: d("500.00"), TaxAmount: d("115.00")},
			{CategoryCode: "S", Rate: d("8"), TaxableAmount: d("100.00"), TaxAmount: d("8.00")},
			{CategoryCode: "E", Rate: d("0"), TaxableAmount: d("100.00"), TaxAmount: d("0.00"), ExemptionReason: "art. 43 ust. 1 pkt 29 lit. c ustawy o VAT"},
		},
		Totals: invoice.Totals{LineTotal: d("700.00"), TaxBasisTotal: d("700.00"), TaxTotal: d("123.00"),
			GrandTotal: d("823.00"), DuePayable: d("823.00")},
	}
}

// TestMarshalEN writes an invoice that has only EN 16931 fields: Marshal
// derives the data of FA(3), loses nothing and writes a valid invoice that
// reads back to the same values.
func TestMarshalEN(t *testing.T) {
	inv := polishInvoice()
	if l := losses(t, inv); l != nil {
		t.Errorf("lost %q", l)
	}
	out := marshal(t, inv, nil)
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Fatalf("written:\n%s\n%s", r, out)
	}
	for _, s := range []string{
		`<KodFormularza kodSystemowy="FA (3)" wersjaSchemy="1-0E">FA</KodFormularza><WariantFormularza>3</WariantFormularza><DataWytworzeniaFa>2026-11-30T00:00:00Z</DataWytworzeniaFa>`,
		"<Podmiot1><PrefiksPodatnika>PL</PrefiksPodatnika><DaneIdentyfikacyjne><NIP>5250000015</NIP>",
		"<AdresL1>ul. Leśna 1</AdresL1><AdresL2>00-001 Warszawa</AdresL2>",
		"<DaneKontaktowe><Email>biuro@example.pl</Email></DaneKontaktowe>",
		"<Podmiot2><DaneIdentyfikacyjne><NIP>7771002006</NIP>", "<JST>2</JST><GV>2</GV>",
		"<P_6>2026-11-28</P_6><P_13_1>500.00</P_13_1><P_14_1>115.00</P_14_1><P_13_2>100.00</P_13_2><P_14_2>8.00</P_14_2><P_13_7>100.00</P_13_7><P_15>823.00</P_15>",
		"<Zwolnienie><P_19>1</P_19><P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A></Zwolnienie>",
		"<RodzajFaktury>VAT</RodzajFaktury>",
		"<Indeks>POL-01</Indeks><P_8A>szt.</P_8A><P_8B>2</P_8B><P_9A>250.00</P_9A><P_11>500.00</P_11><P_12>23</P_12>",
		"<P_8A>usł.</P_8A>", "<P_12>8</P_12>", "<P_12>zw</P_12>",
		"<TerminPlatnosci><Termin>2026-12-14</Termin></TerminPlatnosci><FormaPlatnosci>6</FormaPlatnosci><RachunekBankowy><NrRB>PL61109010140000071219812874</NrRB></RachunekBankowy>",
		"<Umowy><NrUmowy>UM/2026/3</NrUmowy></Umowy><Zamowienia><NrZamowienia>PO-77</NrZamowienia></Zamowienia>",
		"<Stopka><Informacje><StopkaFaktury>Dziękujemy.</StopkaFaktury></Informacje></Stopka>",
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
		"Number": back.Number, "IssueDate": back.IssueDate, "DeliveryDate": back.DeliveryDate,
		"Seller": back.Seller.VATID + " " + back.Seller.TaxRegistrationID, "Seller.Address": back.Seller.Address,
		"Buyer": back.Buyer.TaxRegistrationID, "PaymentMeans": back.PaymentMeans[0].TypeCode + " " + back.PaymentMeans[0].PayeeIBAN,
		"Lines": len(back.Lines), "Line1.UnitCode": back.Lines[1].UnitCode, "VAT2": vat(back.VATBreakdown[2]),
		"VAT2.Reason": back.VATBreakdown[2].ExemptionReason, "GrandTotal": back.Totals.GrandTotal,
	}, map[string]string{
		"Number": "ZR/2026/0042", "IssueDate": "2026-11-30", "DeliveryDate": "2026-11-28",
		"Seller": "PL5250000015 5250000015", "Seller.Address": "{ul. Leśna 1 00-001 Warszawa     PL}",
		"Buyer": "7771002006", "PaymentMeans": "30 PL61109010140000071219812874",
		"Lines": "3", "Line1.UnitCode": "E48", "VAT2": "E 0 100.00 0",
		"VAT2.Reason": "art. 43 ust. 1 pkt 29 lit. c ustawy o VAT", "GrandTotal": "823.00",
	})
}

// TestMarshalCreditNote writes a credit note: a correction of the invoice it
// references, with negative quantities and amounts, whose type code is
// lost.
func TestMarshalCreditNote(t *testing.T) {
	inv, err := ubl.Parse(read(t, creditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := string(marshal(t, inv, nil))
	for _, s := range []string{"<RodzajFaktury>KOR</RodzajFaktury>", "<P_8B>-", "<P_11>-", "<P_15>-"} {
		if !strings.Contains(out, s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if l := losses(t, inv); !slices.Contains(l, "BT-3") {
		t.Errorf("losses %q without BT-3", l)
	}
	back, err := ksef.Parse([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if back.TypeCode != "384" || back.Totals.GrandTotal.Sign() >= 0 {
		t.Errorf("read back as %s of %s", back.TypeCode, back.Totals.GrandTotal)
	}
}

// TestMarshalLosses writes a German invoice: the data that FA(3) does not
// carry is reported, and the schema reports what FA(3) requires and the
// invoice does not have, the NIP of the seller.
func TestMarshalLosses(t *testing.T) {
	inv, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	l := losses(t, inv)
	for _, term := range []string{"BT-20", "BT-21", "BT-29", "BT-31"} {
		if !slices.Contains(l, term) {
			t.Errorf("losses %q without %s", l, term)
		}
	}
	r := validate.XML(marshal(t, inv, nil), nil)
	found := false
	for _, f := range r.Findings {
		found = found || strings.HasSuffix(f.Path, "/Podmiot1/DaneIdentyfikacyjne/NIP")
	}
	if !found {
		t.Errorf("no finding on the NIP of the seller:\n%s", r)
	}
}

// TestMarshalVATCategories writes the VAT categories without national data
// as the rate codes and groups of FA(3), and reads them back.
func TestMarshalVATCategories(t *testing.T) {
	for _, c := range []struct{ category, rate, reason, code, group string }{
		{"S", "23", "", "<P_12>23</P_12>", "<P_13_1>"},
		{"S", "5", "", "<P_12>5</P_12>", "<P_13_3>"},
		{"Z", "0", "", "<P_12>0 KR</P_12>", "<P_13_6_1>"},
		{"K", "0", "VATEX-EU-IC", "<P_12>0 WDT</P_12>", "<P_13_6_2>"},
		{"G", "0", "VATEX-EU-G", "<P_12>0 EX</P_12>", "<P_13_6_3>"},
		{"E", "0", "", "<P_12>zw</P_12>", "<P_13_7>"},
		{"O", "", "VATEX-EU-O", "<P_12>np I</P_12>", "<P_13_8>"},
		{"AE", "0", "VATEX-EU-AE", "<P_12>oo</P_12>", "<P_13_10>"},
	} {
		inv := polishInvoice()
		inv.Lines = inv.Lines[:1]
		rate := invoice.Decimal{}
		if c.rate != "" {
			rate = invoice.MustDecimal(c.rate)
		}
		tax := invoice.MustDecimal("0.00")
		if c.category == "S" {
			tax = invoice.MustDecimal("500.00").Mul(rate).Div(invoice.DecimalFromInt(100), 2)
		}
		inv.Lines[0].VATCategoryCode, inv.Lines[0].VATRate = c.category, rate
		inv.VATBreakdown = []invoice.VATBreakdown{{CategoryCode: c.category, Rate: rate, TaxableAmount: invoice.MustDecimal("500.00"),
			TaxAmount: tax, ExemptionReason: "podstawa", ExemptionReasonCode: c.reason}}
		inv.Totals = invoice.Totals{LineTotal: invoice.MustDecimal("500.00"), TaxBasisTotal: invoice.MustDecimal("500.00"), TaxTotal: tax,
			GrandTotal: invoice.MustDecimal("500.00").Add(tax), DuePayable: invoice.MustDecimal("500.00").Add(tax)}
		out := string(marshal(t, inv, nil))
		if !strings.Contains(out, c.code) || !strings.Contains(out, c.group) {
			t.Errorf("%s: %s or %s not written:\n%s", c.category, c.code, c.group, out)
		}
		if r := validate.XML([]byte(out), nil); !onlyScope(r) {
			t.Errorf("%s: written:\n%s", c.category, r)
		}
		back, err := ksef.Parse([]byte(out))
		if err != nil {
			t.Fatal(err)
		}
		if l, vb := back.Lines[0], back.VATBreakdown[0]; l.VATCategoryCode != c.category || l.VATRate.String() != rate.String() ||
			vb.CategoryCode != c.category || vb.ExemptionReasonCode != c.reason {
			t.Errorf("%s: read back as %s %s, breakdown %s", c.category, l.VATCategoryCode, l.VATRate, vat(vb))
		}
	}
}

// TestNotFaktura checks that the documents that are not invoices FA(3) or
// FA_RR(1) are refused.
func TestNotFaktura(t *testing.T) {
	for _, doc := range []string{
		`<Faktura xmlns="http://crd.gov.pl/wzor/2023/06/29/12648/"/>`,
		`<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775"/>`,
		`<Faktura/>`,
		`<Invoice xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/"/>`,
	} {
		if inv, err := ksef.Parse([]byte(doc)); inv != nil || !errors.Is(err, ksef.ErrNotFaktura) {
			t.Errorf("Parse(%s) = %v, %v", doc, inv, err)
		}
	}
	if inv, err := ksef.Parse([]byte("<Faktura")); inv != nil || err == nil || errors.Is(err, ksef.ErrNotFaktura) {
		t.Errorf("Parse of malformed XML = %v, %v", inv, err)
	}
	if inv, issues := ksef.ParseTree(nil); inv != nil || len(issues) != 1 {
		t.Errorf("ParseTree(nil) = %v, %v", inv, issues)
	}
	if _, err := ksef.Marshal(nil, nil); err == nil {
		t.Error("Marshal(nil) succeeds")
	}
}

// TestTolerant checks that the values that cannot be read are reported
// with their location, and that the rest of the invoice is read.
func TestTolerant(t *testing.T) {
	doc := string(read(t, sale))
	for _, r := range [][2]string{
		{"<P_1>2026-02-16</P_1>", "<P_1>16.02.2026</P_1>"},
		{"<P_13_2>500.00</P_13_2>", "<P_13_2>500 zł</P_13_2>"},
		{"<P_18A>1</P_18A>", "<P_18A>tak</P_18A>"},
		{"<P_8B>6</P_8B>", "<P_8B>6,0</P_8B>"},
	} {
		if !strings.Contains(doc, r[0]) {
			t.Fatalf("%q not found", r[0])
		}
		doc = strings.Replace(doc, r[0], r[1], 1)
	}
	inv, err := ksef.Parse([]byte(doc))
	var ie *ksef.IssuesError
	if inv == nil || !errors.As(err, &ie) {
		t.Fatalf("Parse = %v, %v", inv, err)
	}
	var paths []string
	for _, is := range ie.Issues {
		if is.Line == 0 {
			t.Errorf("issue without line: %v", is)
		}
		paths = append(paths, is.Path[strings.LastIndexByte(is.Path, '/')+1:])
	}
	if want := []string{"P_1", "P_13_2", "P_18A", "P_8B"}; !slices.Equal(paths, want) {
		t.Errorf("issues on %q, want %q: %v", paths, want, ie)
	}
	if inv.Number != "FV/2026/02/0017" || !inv.IssueDate.IsZero() || inv.Lines[1].Quantity.IsSet() || inv.Poland.SplitPayment ||
		inv.VATBreakdown[1].TaxableAmount.IsSet() || inv.VATBreakdown[1].TaxAmount.String() != "40.00" {
		t.Errorf("invoice read: %s %s %v %v %s", inv.Number, inv.IssueDate, inv.Lines[1].Quantity, inv.Poland.SplitPayment, vat(inv.VATBreakdown[1]))
	}
	if !strings.Contains(err.Error(), "4 unreadable values, first at line") {
		t.Errorf("error %q", err)
	}
}

// TestOfficialSamples reads the examples of the Ministry of Finance from the
// archive przyklady-fa3.zip of the directory named by FX_KSEF
// (conformance/fetch.sh): every example is valid, reads without issue and
// is written back without loss into a valid invoice that reads back to the
// same invoice.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_KSEF")
	if dir == "" {
		t.Skip("FX_KSEF not set")
	}
	zr, err := zip.OpenReader(filepath.Join(dir, "przyklady-fa3.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		n++
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, path.Base(f.Name), data)
	}
	if n < 26 {
		t.Errorf("%d examples in the archive, want 26", n)
	}
}

// FuzzParse checks that Parse does not panic, and that Marshal writes the
// invoice it reads into a document that reads back.
func FuzzParse(f *testing.F) {
	for _, name := range samples {
		f.Add(read(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := ksef.Parse(data)
		var ie *ksef.IssuesError
		if inv == nil {
			return
		}
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := ksef.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ksef.Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written document does not read back: %v\n%s", err, out)
		}
	})
}
