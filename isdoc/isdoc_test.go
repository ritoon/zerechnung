package isdoc_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/isdoc"
	"github.com/ritoon/zerechnung/ubl"
)

// The official examples (see testdata/NOTICE): test001 and test002, of
// version 6.0.2, come with the tool isdoc.pdf, example1 and example2, of
// version 6.0.1, with the converter isdoc2ubl. The other invoices of the tests are built
// below; their parties and identifiers are fictitious.
var examples = []string{
	"testdata/test001.isdoc",
	"testdata/test002.isdoc",
	"testdata/example1.isdoc",
	"testdata/example2.isdoc",
}

const (
	germanInvoice  = "../testdata/EN16931_Einfach.cii.xml"
	italianInvoice = "../fatturapa/testdata/fpr12.xml"
)

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, data []byte) *invoice.Invoice {
	t.Helper()
	inv, err := isdoc.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *isdoc.MarshalOptions) []byte {
	t.Helper()
	out, err := isdoc.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := isdoc.Marshal(inv, &isdoc.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *isdoc.LossError
	if !errors.As(err, &le) {
		t.Fatalf("strict Marshal: %v", err)
	}
	return le.Terms
}

// findings returns the findings of the schema of ISDOC 6.0.2 on data.
func findings(t *testing.T, data []byte) []string {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	schema.CheckISDOC(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule+" "+f.Path+": "+f.Message)
	}
	return out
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

// edit replaces in data each pair of strings once, and fails if one is not
// found.
func edit(t *testing.T, data []byte, pairs ...string) []byte {
	t.Helper()
	s := string(data)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			t.Fatalf("%q not found", pairs[i])
		}
		s = strings.Replace(s, pairs[i], pairs[i+1], 1)
	}
	return []byte(s)
}

// roundTrip writes inv, reads it back and writes it again: the two files are
// the same and valid against the schema, and the invoice read back from the
// second is the one read from the first. It returns the invoice read back.
func roundTrip(t *testing.T, name string, inv *invoice.Invoice) *invoice.Invoice {
	t.Helper()
	out := marshal(t, inv, &isdoc.MarshalOptions{Indent: true})
	if f := findings(t, out); len(f) > 0 {
		t.Errorf("%s: the file written is not valid:\n%s\n%s", name, strings.Join(f, "\n"), out)
	}
	back := parse(t, out)
	again := marshal(t, back, &isdoc.MarshalOptions{Indent: true})
	if !bytes.Equal(again, out) {
		t.Errorf("%s: the file written again differs:\n%s", name, again)
	}
	if b2 := parse(t, again); !reflect.DeepEqual(b2, back) {
		t.Errorf("%s: the invoice read back differs", name)
	}
	compact := marshal(t, back, nil)
	if b3 := parse(t, compact); !reflect.DeepEqual(b3, back) {
		t.Errorf("%s: the invoice read back from the file without indentation differs", name)
	}
	return back
}

// TestExamples reads the official examples: they read without issue, strict
// Marshal loses only the values that the examples give differently from
// their derivation, and the files written are valid and stable.
func TestExamples(t *testing.T) {
	// The differences after the deposits of the third VAT rate of example1
	// and example2, whose tax and amount with tax are swapped, kept as
	// extensions.
	differences := []string{
		"EXT VATBreakdown[2]: DifferenceTaxAmountCurr",
		"EXT VATBreakdown[2]: DifferenceTaxAmount",
		"EXT VATBreakdown[2]: DifferenceTaxInclusiveAmountCurr",
		"EXT VATBreakdown[2]: DifferenceTaxInclusiveAmount",
	}
	want := map[string][]string{
		"testdata/example1.isdoc": differences,
		"testdata/example2.isdoc": differences,
	}
	for _, name := range examples {
		data := read(t, name)
		inv := parse(t, data)
		if got := losses(t, inv); !slices.Equal(got, want[name]) {
			t.Errorf("%s: losses %q, want %q", name, got, want[name])
		}
		roundTrip(t, name, inv)
		if strings.Contains(string(data), `version="6.0.2"`) {
			if f := findings(t, data); len(f) > 0 {
				t.Errorf("%s: the example is not valid:\n%s", name, strings.Join(f, "\n"))
			}
		}
	}
}

// TestParseExample checks the values read from the example test001.
func TestParseExample(t *testing.T) {
	inv := parse(t, read(t, examples[0]))
	if len(inv.Lines) != 13 {
		t.Fatalf("%d lines, want 13", len(inv.Lines))
	}
	l := inv.Lines[1]
	pm := inv.PaymentMeans[0]
	check(t, "test001", map[string]any{
		"number":         inv.Number,
		"type":           inv.TypeCode,
		"issue date":     inv.IssueDate,
		"tax point":      inv.TaxPointDate,
		"currency":       inv.Currency + " " + inv.TaxCurrency,
		"despatch":       inv.DespatchAdviceReference,
		"seller":         fmt.Sprintf("%s %s %s %+v", inv.Seller.Name, inv.Seller.LegalRegistration.ID, inv.Seller.VATID, inv.Seller.Address),
		"seller contact": fmt.Sprintf("%+v", *inv.Seller.Contact),
		"buyer":          fmt.Sprintf("%s %s %s %s", inv.Buyer.Name, inv.Buyer.LegalRegistration.ID, inv.Buyer.VATID, inv.Buyer.Address.Line1),
		"buyer user":     inv.Buyer.Czechia.UserID,
		"line":           fmt.Sprintf("%s %s %s %s %s %s %s %s", l.ID, l.Item.Name, l.Item.SellerID, l.Quantity, l.UnitCode, l.NetPrice, l.NetAmount, l.VATCategoryCode+" "+l.VATRate.String()),
		"line national":  fmt.Sprintf("%s %+v", l.Czechia.SecondarySellerID, *l.Czechia.DeliveryNote),
		"breakdown":      fmt.Sprintf("%d %s %s %s %s", len(inv.VATBreakdown), inv.VATBreakdown[0].CategoryCode, inv.VATBreakdown[0].Rate, inv.VATBreakdown[0].TaxableAmount, inv.VATBreakdown[0].TaxAmount),
		"totals":         fmt.Sprintf("%s %s %s %s %s %s", inv.Totals.LineTotal, inv.Totals.TaxBasisTotal, inv.Totals.TaxTotal, inv.Totals.GrandTotal, inv.Totals.PaidAmount, inv.Totals.DuePayable),
		"payment":        fmt.Sprintf("%s %s %s", pm.TypeCode, pm.PayeeProprietaryID, inv.RemittanceInformation),
		"payment czech":  fmt.Sprintf("%s %s", pm.Czechia.BankCode, pm.Czechia.BankName),
		"due date":       inv.PaymentTerms[0].DueDate,
		"national":       fmt.Sprintf("%s %s %s", inv.Czechia.UUID, inv.Czechia.IssuingSystem, inv.Czechia.DeliveryNotes[0].IssueDate),
	}, map[string]string{
		"number":         "FV-1/2021",
		"type":           "380",
		"issue date":     "2021-04-01",
		"tax point":      "2021-04-01",
		"currency":       "CZK ",
		"despatch":       "DL-1/2021",
		"seller":         "Demoverze 12345678 CZ12345678 {Line1:Dodavatelská 1 Line2: Line3: City:Dodavatelov PostCode:12345 CountrySubdivision: CountryCode:CZ}",
		"seller contact": "{PersonName: DepartmentName: Phone:123123123 Email:dodavatel@posta.cz}",
		"buyer":          "Odběratel 1 11122233 CZ11122233 Udběratelská 123",
		"buyer user":     "000001",
		"line":           "5000000101 Zboží 1 000001 1 ks 100 100 S 21",
		"line national":  "001-001 {Ref:DL-1/2021 LineID:1010000101}",
		"breakdown":      "1 S 21 5500 1155",
		"totals":         "5500 5500 1155 6655  6655",
		"payment":        "42 1234567890 10111",
		"payment czech":  "1234 BANKA",
		"due date":       "2021-04-15",
		"national":       "AEC4791C-4BA1-451E-A1DC-2BF634B1C29D ABRA Gen® 21.1.4 2021-04-01",
	})
}

// domestic is a fictitious invoice in Czech crowns: references, a delivery
// party, lines at the standard and reduced rates and an exempt line with its
// reason, a payment by transfer with the Czech symbols, and national data.
func domestic() *invoice.Invoice {
	d := invoice.MustDecimal
	return &invoice.Invoice{
		Profile:                 invoice.ProfileEN16931,
		Number:                  "FV-2026/0042",
		TypeCode:                "380",
		IssueDate:               invoice.MustDate("2026-12-01"),
		TaxPointDate:            invoice.MustDate("2026-11-30"),
		Notes:                   []invoice.Note{{Content: "Děkujeme za objednávku."}},
		Currency:                "CZK",
		ContractReference:       "SML-2026-07",
		PurchaseOrderReference:  "OBJ-118",
		SalesOrderReference:     "ZAK-2026-55",
		DespatchAdviceReference: "DL-2026-311",
		PrecedingInvoices:       []invoice.DocumentReference{{ID: "FV-2026/0031", IssueDate: invoice.MustDate("2026-10-15")}},
		Seller: invoice.Party{
			Name:              "Kancelářské potřeby Brno s.r.o.",
			Description:       "C 12345 vedená u Krajského soudu v Brně",
			LegalRegistration: invoice.Identifier{ID: "27074358"},
			VATID:             "CZ27074358",
			TaxRegistrationID: "CZ699001234",
			Address:           invoice.Address{Line1: "Masarykova 12", City: "Brno", PostCode: "60200", CountryCode: "CZ"},
			Contact:           &invoice.Contact{PersonName: "Jana Nováková", Phone: "+420 543 210 987", Email: "fakturace@example.cz"},
			Czechia:           &invoice.CzechiaParty{UserID: "DOD-1"},
		},
		Buyer: invoice.Party{
			Name:              "Stavební družstvo Olomouc",
			LegalRegistration: invoice.Identifier{ID: "25596641"},
			VATID:             "CZ25596641",
			Address:           invoice.Address{Line1: "Třída Svobody 8", City: "Olomouc", PostCode: "77900", CountryCode: "CZ"},
			Czechia: &invoice.CzechiaParty{Register: &invoice.CzechiaRegister{
				KeptAt: "Krajský soud v Ostravě", FileRef: "Dr 1234", Date: invoice.MustDate("1993-05-12"),
			}},
		},
		ShipTo: &invoice.Party{
			Name:    "Stavba Holice",
			IDs:     []invoice.Identifier{{ID: "STAVBA-7"}},
			Address: invoice.Address{Line1: "Holická 40", City: "Olomouc", PostCode: "77900", CountryCode: "CZ"},
		},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Kancelářský papír A4", SellerID: "PAP-A4", BuyerID: "M-0001", GlobalID: invoice.Identifier{ID: "8594001234561", Scheme: "0160"}},
				Quantity: d("10"), UnitCode: "PK", NetPrice: d("115.5"), NetAmount: d("1155"), VATCategoryCode: "S", VATRate: d("21"),
				Czechia: &invoice.CzechiaLine{StoreBatches: []invoice.CzechiaStoreBatch{{Name: "2026-11", Quantity: d("10"), BatchOrSerialNumber: "B"}}}},
			{ID: "2", Item: invoice.Item{Name: "Odborná publikace"}, Quantity: d("2"), UnitCode: "C62", NetPrice: d("450"), NetAmount: d("900"),
				VATCategoryCode: "S", VATRate: d("12")},
			{ID: "3", Item: invoice.Item{Name: "Školení obsluhy"}, Quantity: d("1"), UnitCode: "C62", NetPrice: d("2000"), NetAmount: d("2000"),
				VATCategoryCode: "E", VATRate: d("0")},
		},
		VATBreakdown: []invoice.VATBreakdown{
			{CategoryCode: "S", Rate: d("21"), TaxableAmount: d("1155"), TaxAmount: d("242.55")},
			{CategoryCode: "S", Rate: d("12"), TaxableAmount: d("900"), TaxAmount: d("108")},
			{CategoryCode: "E", Rate: d("0"), TaxableAmount: d("2000"), TaxAmount: d("0"), ExemptionReason: "Osvobozeno od daně podle § 57 zákona o DPH"},
		},
		Totals: invoice.Totals{
			LineTotal: d("4055"), TaxBasisTotal: d("4055"), TaxTotal: d("350.55"), GrandTotal: d("4405.55"),
			RoundingAmount: d("0.45"), DuePayable: d("4406"),
		},
		RemittanceInformation: "20260042",
		PaymentMeans: []invoice.PaymentMeans{{
			TypeCode: "42", PayeeIBAN: "CZ6508000000192000145399", PayeeBIC: "GIBACZPX",
			Czechia: &invoice.CzechiaPayment{ConstantSymbol: "0308"},
		}},
		PaymentTerms: []invoice.PaymentTerms{{DueDate: invoice.MustDate("2026-12-15")}},
		Czechia: &invoice.Czechia{
			IssuingSystem: "ZeRechnung",
			Contracts:     []invoice.CzechiaContract{{IssueDate: invoice.MustDate("2026-07-01")}},
			UUID:          "8E5F3C2A-1B4D-4E6F-9A0B-1C2D3E4F5A6B",
		},
	}
}

// foreign is a fictitious invoice in euros of a Czech seller, at the rate of
// 25.1 crowns, after a paid advance (a deposit without VAT) and a tax
// document on an advance payment (a deposit with VAT).
func foreign() *invoice.Invoice {
	d := invoice.MustDecimal
	return &invoice.Invoice{
		Profile:     invoice.ProfileEN16931,
		Number:      "FV-2026/0043",
		TypeCode:    "380",
		IssueDate:   invoice.MustDate("2026-12-02"),
		Currency:    "EUR",
		TaxCurrency: "CZK",
		Seller: invoice.Party{
			Name: "Strojírny Plzeň a.s.", LegalRegistration: invoice.Identifier{ID: "45357269"}, VATID: "CZ45357269",
			Address: invoice.Address{Line1: "Tylova 57", City: "Plzeň", PostCode: "30100", CountryCode: "CZ"},
		},
		Buyer: invoice.Party{
			Name: "Maschinenbau Regensburg GmbH", VATID: "DE811234567",
			Address: invoice.Address{Line1: "Donaustraße 3", City: "Regensburg", PostCode: "93047", CountryCode: "DE"},
		},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Ozubené kolo Z40"}, Quantity: d("4"), UnitCode: "C62", NetPrice: d("250"), NetAmount: d("1000"),
				VATCategoryCode: "S", VATRate: d("21")},
		},
		VATBreakdown: []invoice.VATBreakdown{{
			CategoryCode: "S", Rate: d("21"), TaxableAmount: d("1000"), TaxAmount: d("210"),
			Czechia: &invoice.CzechiaVAT{AlreadyClaimedTaxableAmount: d("100"), AlreadyClaimedTaxAmount: d("21")},
		}},
		Totals: invoice.Totals{
			LineTotal: d("1000"), TaxBasisTotal: d("1000"), TaxTotal: d("210"), TaxTotalInTaxCurrency: d("5271"),
			GrandTotal: d("1210"), PaidAmount: d("321"), DuePayable: d("889"),
		},
		PaymentMeans: []invoice.PaymentMeans{{TypeCode: "42", PayeeIBAN: "CZ5855000000001265098001", PayeeBIC: "RZBCCZPP"}},
		PaymentTerms: []invoice.PaymentTerms{{DueDate: invoice.MustDate("2026-12-16")}},
		Czechia: &invoice.Czechia{
			CurrRate:         d("25.1"),
			NonTaxedDeposits: []invoice.CzechiaDeposit{{ID: "ZF-2026-12", VariableSymbol: "2026012", Amount: d("200")}},
			TaxedDeposits: []invoice.CzechiaTaxedDeposit{{
				ID: "DZ-2026-12", VariableSymbol: "2026012", TaxableAmount: d("100"), TaxInclusiveAmount: d("121"),
				Category: invoice.CzechiaTaxCategory{Rate: d("21")},
			}},
		},
	}
}

// reverseCharge is a fictitious credit note under the domestic reverse
// charge (scrap metal, code 5 of the annex 5 of the Czech VAT act), for an
// invoice outside the scope of VAT.
func reverseCharge() *invoice.Invoice {
	d := invoice.MustDecimal
	return &invoice.Invoice{
		Profile:           invoice.ProfileEN16931,
		Number:            "DOB-2026/0007",
		TypeCode:          "381",
		IssueDate:         invoice.MustDate("2026-12-03"),
		TaxPointDate:      invoice.MustDate("2026-12-03"),
		Currency:          "CZK",
		PrecedingInvoices: []invoice.DocumentReference{{ID: "FV-2026/0040", IssueDate: invoice.MustDate("2026-11-20")}},
		Seller: invoice.Party{
			Name: "Sběrné suroviny Ostrava s.r.o.", LegalRegistration: invoice.Identifier{ID: "26809231"}, VATID: "CZ26809231",
			Address: invoice.Address{Line1: "Nádražní 5", City: "Ostrava", PostCode: "70200", CountryCode: "CZ"},
		},
		Buyer: invoice.Party{
			Name: "Hutě Třinec a.s.", LegalRegistration: invoice.Identifier{ID: "18050646"}, VATID: "CZ18050646",
			Address: invoice.Address{Line1: "Průmyslová 1000", City: "Třinec", PostCode: "73961", CountryCode: "CZ"},
		},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Ocelový šrot"}, Quantity: d("2.5"), UnitCode: "TNE", NetPrice: d("4000"), NetAmount: d("10000"),
				VATCategoryCode: "AE", VATRate: d("21"),
				Czechia: &invoice.CzechiaLine{ReverseCharge: &invoice.CzechiaReverseCharge{Code: "5", Quantity: d("2.5"), UnitCode: "TNE"}}},
		},
		VATBreakdown: []invoice.VATBreakdown{{CategoryCode: "AE", Rate: d("21"), TaxableAmount: d("10000"), TaxAmount: d("0"), ExemptionReason: "Přenesení daňové povinnosti"}},
		Totals:       invoice.Totals{LineTotal: d("10000"), TaxBasisTotal: d("10000"), TaxTotal: d("0"), GrandTotal: d("10000"), DuePayable: d("10000")},
	}
}

// outOfScope is a fictitious invoice of a seller who is not registered for
// VAT: ISDOC marks it VATApplicable false, and Parse gives its lines the
// category O.
func outOfScope() *invoice.Invoice {
	d := invoice.MustDecimal
	return &invoice.Invoice{
		Profile:   invoice.ProfileEN16931,
		Number:    "2026-015",
		TypeCode:  "380",
		IssueDate: invoice.MustDate("2026-12-04"),
		Currency:  "CZK",
		Seller: invoice.Party{
			Name: "Petr Svoboda", LegalRegistration: invoice.Identifier{ID: "88123456"},
			Address: invoice.Address{Line1: "Lipová 3", City: "Jihlava", PostCode: "58601", CountryCode: "CZ"},
		},
		Buyer: invoice.Party{
			Name: "Kavárna U Mostu", LegalRegistration: invoice.Identifier{ID: "07654321"},
			Address: invoice.Address{Line1: "Mostecká 2", City: "Praha", PostCode: "11800", CountryCode: "CZ"},
		},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Grafický návrh menu"}, Quantity: d("1"), UnitCode: "C62", NetPrice: d("3500"), NetAmount: d("3500"),
				VATCategoryCode: "O"},
		},
		VATBreakdown: []invoice.VATBreakdown{{CategoryCode: "O", TaxableAmount: d("3500"), TaxAmount: d("0"), ExemptionReason: "Neplátce DPH"}},
		Totals:       invoice.Totals{LineTotal: d("3500"), TaxBasisTotal: d("3500"), TaxTotal: d("0"), GrandTotal: d("3500"), DuePayable: d("3500")},
		PaymentMeans: []invoice.PaymentMeans{{TypeCode: "10"}},
	}
}

// TestFictitious writes the fictitious invoices: strict Marshal loses
// nothing, the files are valid and stable, and the invoices read back hold
// the values written.
func TestFictitious(t *testing.T) {
	for _, tc := range []struct {
		name   string
		inv    *invoice.Invoice
		losses []string
		got    func(*invoice.Invoice) map[string]any
		want   map[string]string
	}{
		{"domestic", domestic(), nil, func(inv *invoice.Invoice) map[string]any {
			return map[string]any{
				"references": fmt.Sprintf("%s %s %s %s %s %s %s", inv.ContractReference, inv.PurchaseOrderReference, inv.SalesOrderReference, inv.DespatchAdviceReference, inv.PrecedingInvoices[0].ID, inv.PrecedingInvoices[0].IssueDate, inv.Czechia.Contracts[0].IssueDate),
				"ship to":    fmt.Sprintf("%s %+v %s", inv.ShipTo.Name, inv.ShipTo.IDs, inv.ShipTo.Address.Line1),
				"seller":     fmt.Sprintf("%s %s %s", inv.Seller.TaxRegistrationID, inv.Seller.Czechia.UserID, inv.Seller.Description),
				"buyer":      fmt.Sprintf("%+v", *inv.Buyer.Czechia.Register),
				"item":       fmt.Sprintf("%+v %s %s", inv.Lines[0].Item.GlobalID, inv.Lines[0].Item.SellerID, inv.Lines[0].Item.BuyerID),
				"batches":    fmt.Sprintf("%+v", inv.Lines[0].Czechia.StoreBatches),
				"breakdown":  fmt.Sprintf("%s %s %s %q", inv.VATBreakdown[2].CategoryCode, inv.VATBreakdown[2].Rate, inv.VATBreakdown[2].TaxableAmount, inv.VATBreakdown[2].ExemptionReason),
				"totals":     fmt.Sprintf("%s %s %s", inv.Totals.GrandTotal, inv.Totals.RoundingAmount, inv.Totals.DuePayable),
				"payment":    fmt.Sprintf("%s %s %s %s %+v", inv.PaymentMeans[0].TypeCode, inv.PaymentMeans[0].PayeeIBAN, inv.PaymentMeans[0].PayeeBIC, inv.RemittanceInformation, *inv.PaymentMeans[0].Czechia),
				"due date":   inv.PaymentTerms[0].DueDate,
				"national":   fmt.Sprintf("%s %s", inv.Czechia.IssuingSystem, inv.Czechia.UUID),
			}
		}, map[string]string{
			"references": "SML-2026-07 OBJ-118 ZAK-2026-55 DL-2026-311 FV-2026/0031 2026-10-15 2026-07-01",
			"ship to":    "Stavba Holice [{ID:STAVBA-7 Scheme:}] Holická 40",
			"seller":     "CZ699001234 DOD-1 C 12345 vedená u Krajského soudu v Brně",
			"buyer":      "{KeptAt:Krajský soud v Ostravě FileRef:Dr 1234 Date:1993-05-12 Preformatted:}",
			"item":       "{ID:8594001234561 Scheme:0160} PAP-A4 M-0001",
			"batches":    "[{Name:2026-11 Note: ExpirationDate: Specification: Quantity:10 UnitCode: BatchOrSerialNumber:B SealSeriesID:}]",
			"breakdown":  `E 0 2000 "Osvobozeno od daně podle § 57 zákona o DPH"`,
			"totals":     "4405.55 0.45 4406",
			"payment":    "42 CZ6508000000192000145399 GIBACZPX 20260042 {Amount: PartialPayment: DocumentID: IssueDate: DueDate: BankCode: BankName: VariableSymbol: ConstantSymbol:0308 SpecificSymbol:}",
			"due date":   "2026-12-15",
			"national":   "ZeRechnung 8E5F3C2A-1B4D-4E6F-9A0B-1C2D3E4F5A6B",
		}},
		{"foreign", foreign(), nil, func(inv *invoice.Invoice) map[string]any {
			return map[string]any{
				"currency":  fmt.Sprintf("%s %s %+v", inv.Currency, inv.TaxCurrency, *inv.CurrencyExchange),
				"totals":    fmt.Sprintf("%s %s %s %s", inv.Totals.TaxTotal, inv.Totals.TaxTotalInTaxCurrency, inv.Totals.PaidAmount, inv.Totals.DuePayable),
				"deposits":  fmt.Sprintf("%+v %+v", inv.Czechia.NonTaxedDeposits, inv.Czechia.TaxedDeposits[0].ID),
				"claimed":   fmt.Sprintf("%s %s", inv.VATBreakdown[0].Czechia.AlreadyClaimedTaxableAmount, inv.VATBreakdown[0].Czechia.AlreadyClaimedTaxAmount),
				"net price": inv.Lines[0].NetPrice,
			}
		}, map[string]string{
			"currency":  "EUR CZK {SourceCurrency:EUR TargetCurrency:CZK Rate:25.1 Date:}",
			"totals":    "210 5271 321 889",
			"deposits":  "[{ID:ZF-2026-12 VariableSymbol:2026012 Amount:200 LocalAmount:}] DZ-2026-12",
			"claimed":   "100 21",
			"net price": "250",
		}},
		{"reverse charge", reverseCharge(), nil, func(inv *invoice.Invoice) map[string]any {
			return map[string]any{
				"type":      inv.TypeCode,
				"line":      fmt.Sprintf("%s %s %+v", inv.Lines[0].VATCategoryCode, inv.Lines[0].VATRate, *inv.Lines[0].Czechia.ReverseCharge),
				"breakdown": fmt.Sprintf("%s %s %q", inv.VATBreakdown[0].CategoryCode, inv.VATBreakdown[0].TaxAmount, inv.VATBreakdown[0].ExemptionReason),
				"preceding": fmt.Sprintf("%s %s", inv.PrecedingInvoices[0].ID, inv.PrecedingInvoices[0].IssueDate),
			}
		}, map[string]string{
			"type":      "381",
			"line":      "AE 21 {Code:5 Quantity:2.5 UnitCode:TNE}",
			"breakdown": `AE 0 "Přenesení daňové povinnosti"`,
			"preceding": "FV-2026/0040 2026-11-20",
		}},
		{"out of scope", outOfScope(), nil, func(inv *invoice.Invoice) map[string]any {
			return map[string]any{
				"line":      fmt.Sprintf("%s %v", inv.Lines[0].VATCategoryCode, inv.Lines[0].VATRate.IsSet()),
				"breakdown": fmt.Sprintf("%s %q", inv.VATBreakdown[0].CategoryCode, inv.VATBreakdown[0].ExemptionReason),
				"payment":   inv.PaymentMeans[0].TypeCode,
			}
		}, map[string]string{
			"line":      "O false",
			"breakdown": `O "Neplátce DPH"`,
			"payment":   "10",
		}},
	} {
		if got := losses(t, tc.inv); !slices.Equal(got, tc.losses) {
			t.Errorf("%s: losses %q, want %q", tc.name, got, tc.losses)
		}
		back := roundTrip(t, tc.name, tc.inv)
		check(t, tc.name, tc.got(back), tc.want)
	}
}

// TestFromCII writes an invoice read from CII: strict Marshal reports the
// data that ISDOC cannot carry, the file is valid and reads back with the
// values of EN 16931 that ISDOC carries.
func TestFromCII(t *testing.T) {
	inv, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	// The notes after the first one and the subject code of the first one,
	// the seller identifier, the buyer identifier, the gross price, the
	// payment terms and the delivery date.
	want := []string{"BG-1", "BT-21", "BT-29", "BT-46", "BT-148", "BT-20", "BT-72"}
	if got := losses(t, inv); !slices.Equal(got, want) {
		t.Errorf("losses %q, want %q", got, want)
	}
	back := roundTrip(t, "CII", inv)
	check(t, "CII", map[string]any{
		"number":  back.Number,
		"seller":  back.Seller.Name + " " + back.Seller.VATID,
		"lines":   len(back.Lines),
		"totals":  fmt.Sprintf("%s %s %s %s", back.Totals.TaxBasisTotal, back.Totals.TaxTotal, back.Totals.GrandTotal, back.Totals.DuePayable),
		"line":    fmt.Sprintf("%s %s %s %s", back.Lines[0].Item.Name, back.Lines[0].Quantity, back.Lines[0].NetAmount, back.Lines[0].VATCategoryCode),
		"buyer":   back.Buyer.Name,
		"country": back.Buyer.Address.CountryCode,
	}, map[string]string{
		"number":  inv.Number,
		"seller":  inv.Seller.Name + " " + inv.Seller.VATID,
		"lines":   fmt.Sprint(len(inv.Lines)),
		"totals":  fmt.Sprintf("%s %s %s %s", inv.Totals.TaxBasisTotal, inv.Totals.TaxTotal, inv.Totals.GrandTotal, inv.Totals.DuePayable),
		"line":    fmt.Sprintf("%s %s %s %s", inv.Lines[0].Item.Name, inv.Lines[0].Quantity, inv.Lines[0].NetAmount, inv.Lines[0].VATCategoryCode),
		"buyer":   inv.Buyer.Name,
		"country": inv.Buyer.Address.CountryCode,
	})
}

// TestLosses checks the terms that strict Marshal reports for data that
// ISDOC cannot carry.
func TestLosses(t *testing.T) {
	d := invoice.MustDecimal
	for _, tc := range []struct {
		name   string
		change func(*invoice.Invoice)
		want   []string
	}{
		{"buyer reference", func(inv *invoice.Invoice) { inv.BuyerReference = "04011000-12345-34" }, []string{"BT-10"}},
		{"electronic address", func(inv *invoice.Invoice) {
			inv.Seller.ElectronicAddress = invoice.Identifier{ID: "fakturace@example.cz", Scheme: "EM"}
		}, []string{"BT-34"}},
		{"invoicing period", func(inv *invoice.Invoice) {
			inv.InvoicingPeriod = invoice.Period{Start: invoice.MustDate("2026-11-01"), End: invoice.MustDate("2026-11-30")}
		}, []string{"BG-14"}},
		{"allowance", func(inv *invoice.Invoice) {
			inv.AllowancesCharges = []invoice.AllowanceCharge{{Amount: d("10"), VATCategoryCode: "S", VATRate: d("21")}}
		}, []string{"BG-20"}},
		{"payee", func(inv *invoice.Invoice) { inv.Payee = &invoice.Party{Name: "Factoring a.s."} }, []string{"BG-10"}},
		{"second note", func(inv *invoice.Invoice) {
			inv.Notes = append(inv.Notes, invoice.Note{Content: "Druhá poznámka"})
		}, []string{"BG-1"}},
		{"extension", func(inv *invoice.Invoice) {
			inv.Extensions = []invoice.Extension{{Path: "ExchangedDocument", XML: "<ram:Name>N</ram:Name>"}}
		}, []string{"EXT ExchangedDocument/Name"}},
		{"attachment", func(inv *invoice.Invoice) {
			inv.AdditionalDocuments = []invoice.AdditionalDocument{{ID: "dodaci-list.pdf", Attachment: []byte("%PDF-1.7"), AttachmentFilename: "dodaci-list.pdf", AttachmentMimeCode: "application/pdf"}}
		}, []string{"BT-125"}},
	} {
		inv := domestic()
		tc.change(inv)
		got := losses(t, inv)
		for _, term := range tc.want {
			if !slices.Contains(got, term) {
				t.Errorf("%s: %s not reported as lost: %q", tc.name, term, got)
			}
		}
	}
}

// TestForeignData writes a FatturaPA invoice: strict Marshal reports its
// national data as lost, and the file is valid.
func TestForeignData(t *testing.T) {
	inv, err := fatturapa.Parse(read(t, italianInvoice))
	if err != nil {
		t.Fatal(err)
	}
	national := inv.NationalData()
	if len(national) == 0 {
		t.Fatal("no national data")
	}
	got := losses(t, inv)
	for _, term := range national {
		if !slices.Contains(got, term) {
			t.Errorf("%s not reported as lost: %q", term, got)
		}
	}
	if f := findings(t, marshal(t, inv, nil)); len(f) > 0 {
		t.Errorf("the file written is not valid:\n%s", strings.Join(f, "\n"))
	}
}

// TestNationalData writes the official examples in UBL: strict mode reports
// their Czech data as lost.
func TestNationalData(t *testing.T) {
	for _, name := range examples {
		inv := parse(t, read(t, name))
		want := inv.NationalData()
		if len(want) == 0 {
			t.Fatalf("%s: no national data", name)
		}
		_, err := ubl.Marshal(inv, &ubl.MarshalOptions{Strict: true})
		var le *ubl.LossError
		if !errors.As(err, &le) {
			t.Fatalf("%s: UBL: %v", name, err)
		}
		for _, term := range want {
			if !slices.Contains(le.Terms, term) {
				t.Errorf("%s: UBL does not report %s as lost", name, term)
			}
		}
	}
}

// TestNotISDOC checks the errors of Parse on other documents.
func TestNotISDOC(t *testing.T) {
	if _, err := isdoc.Parse([]byte("not XML")); err == nil {
		t.Error("no error on a document that is not XML")
	}
	inv, err := isdoc.Parse(read(t, germanInvoice))
	if inv != nil || !errors.Is(err, isdoc.ErrNotISDOC) {
		t.Errorf("CII: %v, %v", inv, err)
	}
	inv, err = isdoc.Parse([]byte(`<Invoice xmlns="http://isdoc.cz/namespace/2010"/>`))
	if inv != nil || !errors.Is(err, isdoc.ErrNotISDOC) {
		t.Errorf("ISDOC 5: %v, %v", inv, err)
	}
	root, err := xmltree.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	if isdoc.IsISDOC(root) {
		t.Error("IsISDOC on CII")
	}
	inv, issues := isdoc.ParseTree(root)
	if inv != nil || len(issues) != 1 {
		t.Errorf("ParseTree on CII: %v, %v", inv, issues)
	}
}

// TestTolerant reads values that cannot be parsed: Parse returns the
// invoice, with the fields empty and the issues listed.
func TestTolerant(t *testing.T) {
	data := edit(t, read(t, examples[0]),
		"<IssueDate>2021-04-01</IssueDate>", "<IssueDate>1. 4. 2021</IssueDate>",
		"<LineExtensionAmount>100</LineExtensionAmount>", "<LineExtensionAmount>sto</LineExtensionAmount>",
	)
	inv, err := isdoc.Parse(data)
	var ie *isdoc.IssuesError
	if inv == nil || !errors.As(err, &ie) {
		t.Fatalf("Parse: %v, %v", inv, err)
	}
	if len(ie.Issues) != 2 {
		t.Errorf("issues %v, want 2", ie.Issues)
	}
	if !inv.IssueDate.IsZero() || inv.Lines[1].NetAmount.IsSet() {
		t.Errorf("unreadable values kept: %v %v", inv.IssueDate, inv.Lines[1].NetAmount)
	}
	if !strings.Contains(err.Error(), "2 unreadable values") {
		t.Errorf("error %q", err)
	}
}

// TestKept reads elements and attributes that the model does not carry: they
// are kept as extensions, the extensions of the user (Extensions) written
// back by Marshal, the others reported as lost.
func TestKept(t *testing.T) {
	data := edit(t, read(t, examples[0]),
		"<RefCurrRate>1</RefCurrRate>", `<RefCurrRate>1</RefCurrRate><Extensions><abra:Doc xmlns:abra="urn:example:abra">FV</abra:Doc></Extensions>`,
		"<Note></Note>", `<Note languageID="cs">Poznámka</Note>`,
	)
	inv := parse(t, data)
	want := []string{"Note/@languageID", "Extensions"}
	if got := inv.Unmodeled(); !slices.Equal(got, want) {
		t.Errorf("Unmodeled = %q, want %q", got, want)
	}
	if got := losses(t, inv); !slices.Equal(got, []string{"EXT Note/@languageID"}) {
		t.Errorf("losses %q", got)
	}
	out := marshal(t, inv, nil)
	if !bytes.Contains(out, []byte(`<abra:Doc xmlns:abra="urn:example:abra">FV</abra:Doc>`)) {
		t.Errorf("Extensions not written back:\n%s", out)
	}
}

func FuzzParse(f *testing.F) {
	// Small seeds: the fuzzer minimizes each input that finds new code, and
	// the larger examples would take it most of its time.
	f.Add(read(f, examples[0]))
	for _, inv := range []*invoice.Invoice{domestic(), foreign(), reverseCharge(), outOfScope()} {
		out, err := isdoc.Marshal(inv, nil)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(out)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := isdoc.Parse(data)
		if inv == nil {
			return
		}
		var ie *isdoc.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := isdoc.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := isdoc.Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written file does not read back: %v\n%s", err, out)
		}
	})
}
