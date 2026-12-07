package ebinterface_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/ebinterface"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test invoices are written by hand: an ebInterface 6.1 invoice of a
// carpenter to a municipality, in the layout of Marshal with Indent
// (related advance payment invoice, delivery address, discount on a line,
// two VAT rates, surcharge, prepaid amount, credit transfer, discount for
// early payment), and an ebInterface 4.3 credit memo with the qualified
// attributes of that version (cancelled original document, delivery period,
// exempt line, SEPA direct debit). Parties and identifiers are fictitious;
// their check characters are valid. The official examples of AUSTRIAPRO are
// not copied into the repository, as the repository that publishes them
// states no licence: TestOfficialSamples reads them from FX_EBINTERFACE.
const (
	invoice61      = "testdata/invoice.xml"
	creditMemo43   = "testdata/invoice-4p3.xml"
	germanInvoice  = "../testdata/EN16931_Einfach.cii.xml"
	creditNote     = "../testdata/ubl-tc434-creditnote1.xml"
	italianInvoice = "../fatturapa/testdata/fpr12.xml"
	spanishInvoice = "../facturae/testdata/b2g.xml"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, name string) *invoice.Invoice {
	t.Helper()
	inv, err := ebinterface.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *ebinterface.MarshalOptions) []byte {
	t.Helper()
	out, err := ebinterface.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := ebinterface.Marshal(inv, &ebinterface.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *ebinterface.LossError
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

// onlyScope reports whether the report of an ebInterface document holds
// only the warning on the scope of the checks (EB-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "EB-02"
}

// TestRoundTrip reads the 6.1 invoice and writes it back: Marshal gives the
// same document, without loss, and reading it gives the same invoice.
func TestRoundTrip(t *testing.T) {
	data := read(t, invoice61)
	inv := parse(t, invoice61)
	out := marshal(t, inv, &ebinterface.MarshalOptions{Indent: true, Strict: true})
	if !bytes.Equal(out, data) {
		t.Errorf("Marshal differs from the source:\n%s", out)
	}
	for _, opts := range []*ebinterface.MarshalOptions{nil, {Indent: true}} {
		back, err := ebinterface.Parse(marshal(t, inv, opts))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(back, inv) {
			t.Error("the invoice read back differs")
		}
	}
}

// TestSchema checks the test invoices against the schema of their version.
func TestSchema(t *testing.T) {
	for _, tc := range []struct{ name, version string }{{invoice61, "6.1"}, {creditMemo43, "4.3"}} {
		r := validate.XML(read(t, tc.name), nil)
		if !onlyScope(r) || !strings.Contains(r.Findings[0].Message, "ebInterface "+tc.version+" ") {
			t.Errorf("%s:\n%s", tc.name, r)
		}
	}
}

func TestParse61(t *testing.T) {
	inv := parse(t, invoice61)
	at := inv.Austria
	if at == nil || inv.Seller.Austria == nil || inv.Buyer.Austria == nil || inv.ShipTo == nil || inv.Seller.Contact == nil ||
		len(inv.PrecedingInvoices) != 1 || len(inv.Lines) != 3 || len(inv.VATBreakdown) != 2 || len(inv.AllowancesCharges) != 1 ||
		len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 || len(inv.Lines[0].AllowancesCharges) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1, l2 := &inv.Lines[0], &inv.Lines[1], &inv.Lines[2]
	pi, ac, pm, tot := &inv.PrecedingInvoices[0], &inv.AllowancesCharges[0], &inv.PaymentMeans[0], &inv.Totals
	check(t, invoice61, map[string]any{
		"number":             inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String(),
		"currency":           inv.Currency + "/" + inv.TaxCurrency + "/" + inv.Language,
		"notes":              inv.Notes,
		"austria":            fmt.Sprintf("%s|%s|%s|%s|%v", at.GeneratingSystem, at.DocumentTitle, at.HeaderDescription, at.FooterDescription, at.Discounts),
		"preceding":          fmt.Sprintf("%s %s %s %+v", pi.ID, pi.IssueDate, pi.TypeCode, *pi.Austria),
		"despatch (BT-16)":   inv.DespatchAdviceReference,
		"delivery":           inv.DeliveryDate,
		"ship to":            fmt.Sprintf("%s %v %+v", inv.ShipTo.Name, inv.ShipTo.Address, *inv.ShipTo.Austria),
		"buyer ref (BT-10)":  inv.BuyerReference,
		"seller":             fmt.Sprintf("%s %s %v %v", inv.Seller.Name, inv.Seller.VATID, inv.Seller.IDs, inv.Seller.LegalRegistration),
		"seller address":     inv.Seller.Address,
		"seller email":       inv.Seller.ElectronicAddress,
		"seller contact":     *inv.Seller.Contact,
		"seller austria":     fmt.Sprintf("%+v", *inv.Seller.Austria),
		"buyer":              fmt.Sprintf("%s %s %v %v", inv.Buyer.Name, inv.Buyer.VATID, inv.Buyer.IDs, inv.Buyer.ElectronicAddress),
		"buyer austria":      fmt.Sprintf("%+v", *inv.Buyer.Austria),
		"line 0":             fmt.Sprintf("%s %s %s %s %s %s %s%s %s", l0.ID, l0.Quantity, l0.UnitCode, l0.NetPrice, l0.PriceBaseQuantity, l0.NetAmount, l0.VATCategoryCode, l0.VATRate, l0.Item.SellerID),
		"line 0 item":        fmt.Sprintf("%s|%s|%v|%v", l0.Item.Name, l0.Item.Description, l0.Item.GlobalID, l0.Item.Attributes),
		"line 0 discount":    fmt.Sprintf("%t %s %s %s %q", l0.AllowancesCharges[0].Charge, l0.AllowancesCharges[0].Amount, l0.AllowancesCharges[0].BaseAmount, l0.AllowancesCharges[0].Percentage, l0.AllowancesCharges[0].Reason),
		"line 1":             fmt.Sprintf("%s %s %s %s %s %v", l1.Quantity, l1.UnitCode, l1.NetAmount, l1.Period.Start, l1.Period.End, l1.Item.Classifications),
		"line 2":             fmt.Sprintf("%s%s %s %q %q", l2.VATCategoryCode, l2.VATRate, l2.NetAmount, l2.OrderReference, l2.OrderLineReference),
		"surcharge":          fmt.Sprintf("%t %s %s %q %s%s", ac.Charge, ac.Amount, ac.BaseAmount, ac.Reason, ac.VATCategoryCode, ac.VATRate),
		"vat":                fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":             fmt.Sprintf("%s %s %s %s %s %s %s %s", tot.LineTotal, tot.AllowanceTotal, tot.ChargeTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.PaidAmount, tot.DuePayable),
		"means":              fmt.Sprintf("%s %s %s %s %q", pm.TypeCode, pm.PayeeIBAN, pm.PayeeBIC, pm.PayeeAccountName, pm.Information),
		"remittance (BT-83)": inv.RemittanceInformation,
		"terms":              fmt.Sprintf("%s %q", inv.PaymentTerms[0].DueDate, inv.PaymentTerms[0].Description),
		"unmodeled":          inv.Unmodeled(),
	}, map[string]string{
		"number":             "2026-0118 380 2026-11-05",
		"currency":           "EUR//de",
		"notes":              "[{ Vielen Dank für Ihren Auftrag.  []}]",
		"austria":            "Handgeschrieben|Rechnung|Wir erlauben uns, wie folgt zu verrechnen:|Es gelten unsere Allgemeinen Geschäftsbedingungen.|[{2026-11-19  2.00  }]",
		"preceding":          "2026-0100 2026-10-15 386 {Cancelled:false DocumentType: Comment:Anzahlung}",
		"despatch (BT-16)":   "LS-2026-118",
		"delivery":           "2026-11-03",
		"ship to":            "Gemeinde Musterdorf, Bauhof {Lagerweg 4   Musterdorf 3500  AT} {Salutation: POBox: CountryName:Österreich Phone: OrderDate: OrderDescription: FurtherIDs:[] AddressIDs:[] AccountingArea: SubOrganizationID:}",
		"buyer ref (BT-10)":  "Z01/4711",
		"seller":             "Musterbau Tischlerei GmbH ATU12345675 [{9110000000014 0088} {4711 }] {123456a }",
		"seller address":     "{Hauptstraße 1 2. Stock  Wien 1010  AT}",
		"seller email":       "{rechnung@musterbau.example EM}",
		"seller contact":     "{Max Mustermann  +43 1 2345679 max.mustermann@musterbau.example}",
		"seller austria":     "{Salutation:Herr POBox:12 CountryName:Österreich Phone:+43 1 2345678 OrderDate: OrderDescription: FurtherIDs:[{Type:FBG ID:Handelsgericht Wien}] AddressIDs:[] AccountingArea: SubOrganizationID:}",
		"buyer":              "Gemeinde Musterdorf ATU87654321 [{K-2001 }] {einkauf@musterdorf.example EM}",
		"buyer austria":      "{Salutation: POBox: CountryName:Österreich Phone: OrderDate:2026-10-20 OrderDescription:Möbel für den Sitzungssaal FurtherIDs:[] AddressIDs:[] AccountingArea:Hochbau SubOrganizationID:}",
		"line 0":             "1 2.00 H87 450.00 1 810.00 S20.00 T-100",
		"line 0 item":        "Eichentisch|Massivholz, geölt|{9123456789013 0160}|[{Farbe natur  []}]",
		"line 0 discount":    `false 90.00 900.00 10.00 "Treuerabatt"`,
		"line 1":             "3 HUR 180.00 2026-11-02 2026-11-03 [{45421000 STI   []}]",
		"line 2":             `S10.00 30.00 "" "3"`,
		"surcharge":          `true 40.00 1020.00 "Transport" S20.00`,
		"vat":                "[{S 20.00 1030.00 206.00   <nil> <nil> <nil> <nil> <nil> <nil> []} {S 10.00 30.00 3.00   <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":             "1020.00  40.00 1060.00 209.00 1269.00 100.00 1169.00",
		"means":              `58 AT611904300234573201 ABCDATWWXXX Musterbau Tischlerei GmbH "Bitte überweisen Sie den Betrag auf unser Konto."`,
		"remittance (BT-83)": "RF18539007547034",
		"terms":              `2026-12-05 "Zahlbar innerhalb von 30 Tagen netto."`,
		"unmodeled":          "[]",
	})
}

// TestParse43 reads the 4.3 credit memo: the qualified attributes, the VAT
// of the lines and of the document, the exemption and the direct debit of
// that version are read, and Marshal writes it in version 6.1, valid
// against the schema, with the tax code of the line as its only loss.
func TestParse43(t *testing.T) {
	inv := parse(t, creditMemo43)
	if inv.Austria == nil || inv.Buyer.Austria == nil || len(inv.PrecedingInvoices) != 1 || len(inv.Lines) != 2 ||
		len(inv.VATBreakdown) != 2 || len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	at, pi, pm, l1 := inv.Austria, &inv.PrecedingInvoices[0], &inv.PaymentMeans[0], &inv.Lines[1]
	check(t, creditMemo43, map[string]any{
		"number":         inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String(),
		"language":       inv.Language + "|" + at.Language,
		"preceding":      fmt.Sprintf("%s %s %s %+v", pi.ID, pi.IssueDate, pi.TypeCode, *pi.Austria),
		"period":         fmt.Sprintf("%s %s %s", inv.InvoicingPeriod.Start, inv.InvoicingPeriod.End, inv.DeliveryDate),
		"seller":         fmt.Sprintf("%s %v %v", inv.Seller.Name, inv.Seller.Address, inv.Seller.Contact),
		"buyer":          fmt.Sprintf("%s %q %q %s", inv.Buyer.Name, inv.Buyer.VATID, inv.BuyerReference, inv.Buyer.Austria.Salutation),
		"line 0":         fmt.Sprintf("%s %s %s%s", inv.Lines[0].Quantity, inv.Lines[0].NetAmount, inv.Lines[0].VATCategoryCode, inv.Lines[0].VATRate),
		"line 1":         fmt.Sprintf("%s %s%s %v", l1.NetAmount, l1.VATCategoryCode, l1.VATRate, l1.Item.Attributes),
		"vat":            fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":         fmt.Sprintf("%s %s %s %s %s", inv.Totals.LineTotal, inv.Totals.TaxBasisTotal, inv.Totals.TaxTotal, inv.Totals.GrandTotal, inv.Totals.DuePayable),
		"means":          fmt.Sprintf("%s %s %s", pm.TypeCode, pm.PayerIBAN, pm.PayerAccountName),
		"mandate":        inv.PaymentTerms[0].DirectDebitMandateID + " " + inv.CreditorReferenceID,
		"direct debit":   at.DirectDebitType + " " + at.DebitCollectionDate.String(),
		"unmodeled":      inv.Unmodeled(),
		"strict Marshal": losses(t, inv),
	}, map[string]string{
		"number":         "GS-2026-07 381 2026-11-10",
		"language":       "de|",
		"preceding":      "2026-0090 2026-10-01 380 {Cancelled:true DocumentType: Comment:}",
		"period":         "2026-09-01 2026-09-30 ",
		"seller":         "Musterbau Tischlerei GmbH {Hauptstraße 1 Hintereingang  Wien 1010  AT} &{Max Mustermann   }",
		"buyer":          `Erika Musterfrau "" "Z01/4700" Frau`,
		"line 0":         "1 100.00 S20",
		"line 1":         "20.00 E0.00 [{SerialNumber SN-42  []}]",
		"vat":            "[{S 20 100.00 20.00   <nil> <nil> <nil> <nil> <nil> <nil> []} {E 0.00 20.00 0.00 Steuerbefreit gemäß § 6 Abs. 1 Z 9 lit. c UStG  <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":         "120.00 120.00 20.00 140.00 140.00",
		"means":          "59 AT611904300234573201 Erika Musterfrau",
		"mandate":        "M-2026-1 AT12ZZZ00000000001",
		"direct debit":   "B2B 2026-11-20",
		"unmodeled":      "[Lines[0]: VATRate/@TaxCode]",
		"strict Marshal": "[EXT Lines[0]: VATRate/@TaxCode]",
	})
	out := marshal(t, inv, nil)
	if !bytes.Contains(out, []byte(`xmlns="`+ebinterface.Namespace61+`"`)) {
		t.Errorf("written in another version:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	back, err := ebinterface.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if again := marshal(t, back, nil); !bytes.Equal(again, out) {
		t.Errorf("second Marshal differs:\n%s\n%s", out, again)
	}
}

// TestVersion60 reads the 6.1 invoice in the namespace of version 6.0,
// which has the same elements but BelowTheLineItem.
func TestVersion60(t *testing.T) {
	data := bytes.Replace(read(t, invoice61), []byte(ebinterface.Namespace61), []byte(ebinterface.Namespace60), 1)
	if r := validate.XML(data, nil); !onlyScope(r) || !strings.Contains(r.Findings[0].Message, "ebInterface 6.0 ") {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := ebinterface.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inv, parse(t, invoice61)) {
		t.Error("the 6.0 invoice differs from the 6.1 one")
	}
}

// TestBelowTheLine reads the charges collected on behalf of a third party
// (BG-34, BelowTheLineItem of version 6.1), which are not part of the total
// with VAT.
func TestBelowTheLine(t *testing.T) {
	data := strings.Replace(string(read(t, invoice61)), "  </Details>\n",
		"    <BelowTheLineItem>\n      <Description>Gebühr Gemeindeamt</Description>\n      <LineItemAmount>15.00</LineItemAmount>\n    </BelowTheLineItem>\n  </Details>\n", 1)
	data = strings.Replace(data, "<PayableAmount>1169.00<", "<PayableAmount>1184.00<", 1)
	if r := validate.XML([]byte(data), nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := ebinterface.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.ThirdPartyCharges) != 1 || inv.ThirdPartyCharges[0].Reason != "Gebühr Gemeindeamt" || inv.ThirdPartyCharges[0].Amount.String() != "15.00" ||
		inv.Totals.GrandTotal.String() != "1269.00" || inv.Totals.DuePayable.String() != "1184.00" {
		t.Errorf("third party charges %+v, totals %+v", inv.ThirdPartyCharges, inv.Totals)
	}
	if out := marshal(t, inv, &ebinterface.MarshalOptions{Indent: true, Strict: true}); string(out) != data {
		t.Errorf("Marshal differs from the source:\n%s", out)
	}
	// Version 6.0 has no BelowTheLineItem.
	old := strings.Replace(data, ebinterface.Namespace61, ebinterface.Namespace60, 1)
	if r := validate.XML([]byte(old), nil); r.Valid() {
		t.Errorf("BelowTheLineItem accepted in version 6.0:\n%s", r)
	}
}

// TestCurrencyExchange reads an invoice in dollars whose VAT is accounted in
// euros: the exchange rate and the VAT total in euros (BT-111) are read and
// written back.
func TestCurrencyExchange(t *testing.T) {
	data := string(read(t, invoice61))
	data = strings.Replace(data, `InvoiceCurrency="EUR"`, `InvoiceCurrency="USD"`, 1)
	data = strings.Replace(data, "  <Delivery>\n",
		"  <CurrencyExchangeInformation>\n    <Currency>EUR</Currency>\n    <ExchangeRate>0.92</ExchangeRate>\n    <ExchangeRateDate>2026-11-04</ExchangeRateDate>\n  </CurrencyExchangeInformation>\n  <Delivery>\n", 1)
	i := strings.Index(data, "  <Tax>\n")
	j := strings.Index(data, "  </Tax>\n")
	data = data[:i] + "  <Tax>\n    <TaxItem>\n      <TaxableAmount>1060.00</TaxableAmount>\n      <TaxPercent TaxCategoryCode=\"S\">20.00</TaxPercent>\n" +
		"      <TaxAmount>212.00</TaxAmount>\n      <AccountingCurrencyAmount Currency=\"EUR\">195.04</AccountingCurrencyAmount>\n    </TaxItem>\n" + data[j:]
	data = strings.Replace(data, `<TaxPercent TaxCategoryCode="S">10.00</TaxPercent>`, `<TaxPercent TaxCategoryCode="S">20.00</TaxPercent>`, 1)
	data = strings.Replace(data, "<TotalGrossAmount>1269.00<", "<TotalGrossAmount>1272.00<", 1)
	data = strings.Replace(data, "<PayableAmount>1169.00<", "<PayableAmount>1172.00<", 1)
	if r := validate.XML([]byte(data), nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := ebinterface.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	ce := inv.CurrencyExchange
	if inv.Currency != "USD" || inv.TaxCurrency != "EUR" || inv.Totals.TaxTotalInTaxCurrency.String() != "195.04" || ce == nil ||
		ce.SourceCurrency != "USD" || ce.TargetCurrency != "EUR" || ce.Rate.String() != "0.92" || ce.Date.String() != "2026-11-04" {
		t.Errorf("currencies %s %s %s %+v", inv.Currency, inv.TaxCurrency, inv.Totals.TaxTotalInTaxCurrency, ce)
	}
	if out := marshal(t, inv, &ebinterface.MarshalOptions{Indent: true, Strict: true}); string(out) != data {
		t.Errorf("Marshal differs from the source:\n%s", out)
	}
	// Without exchange rate, ebInterface cannot carry the VAT accounting
	// currency.
	inv.CurrencyExchange = nil
	if got := losses(t, inv); !slices.Contains(got, "BT-6") {
		t.Errorf("strict Marshal without the exchange rate: %q", got)
	}
}

// TestDocumentTypes writes the document types: those of ebInterface read
// back with the same type code and national data, the corrected invoice
// (384) is lost.
func TestDocumentTypes(t *testing.T) {
	src := string(read(t, invoice61))
	for _, tc := range []struct{ docType, code, austria string }{
		{"Invoice", "380", ""},
		{"FinalSettlement", "380", "FinalSettlement"},
		{"CreditMemo", "381", ""},
		{"SubsequentCredit", "381", "SubsequentCredit"},
		{"SubsequentDebit", "383", ""},
		{"InvoiceForAdvancePayment", "386", ""},
		{"InvoiceForPartialDelivery", "326", ""},
		{"SelfBilling", "389", ""},
	} {
		data := strings.Replace(src, `DocumentType="Invoice"`, `DocumentType="`+tc.docType+`"`, 1)
		inv, err := ebinterface.Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if inv.TypeCode != tc.code || inv.Austria.DocumentType != tc.austria {
			t.Errorf("%s: type code %s, national type %q", tc.docType, inv.TypeCode, inv.Austria.DocumentType)
		}
		if out := marshal(t, inv, &ebinterface.MarshalOptions{Indent: true, Strict: true}); string(out) != data {
			t.Errorf("%s: Marshal differs from the source", tc.docType)
		}
	}
	inv := parse(t, invoice61)
	inv.TypeCode = "384"
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-3"}) {
		t.Errorf("strict Marshal of a corrected invoice: %q", got)
	}
	if out := marshal(t, inv, nil); !bytes.Contains(out, []byte(`DocumentType="Invoice"`)) {
		t.Errorf("corrected invoice written as:\n%s", out)
	}
}

// TestPayment writes the payment methods other than the credit transfer.
func TestPayment(t *testing.T) {
	for _, tc := range []struct {
		name  string
		set   func(*invoice.Invoice)
		want  string
		check func(*invoice.Invoice) bool
	}{
		{"card", func(inv *invoice.Invoice) {
			inv.PaymentMeans[0] = invoice.PaymentMeans{TypeCode: invoice.PaymentCard, CardID: "1234", CardholderName: "Gemeinde Musterdorf"}
			inv.RemittanceInformation = ""
		}, "<PaymentCard>\n      <PrimaryAccountNumber>1234</PrimaryAccountNumber>\n      <CardHolderName>Gemeinde Musterdorf</CardHolderName>\n    </PaymentCard>",
			func(inv *invoice.Invoice) bool {
				return inv.PaymentMeans[0].TypeCode == invoice.PaymentCard && inv.PaymentMeans[0].CardID == "1234"
			}},
		{"other", func(inv *invoice.Invoice) {
			inv.PaymentMeans[0] = invoice.PaymentMeans{TypeCode: "ZZZ", Information: "Barzahlung"}
			inv.RemittanceInformation = ""
		}, "<Comment>Barzahlung</Comment>\n    <OtherPayment></OtherPayment>",
			func(inv *invoice.Invoice) bool {
				return inv.PaymentMeans[0].TypeCode == "ZZZ" && inv.PaymentMeans[0].Information == "Barzahlung"
			}},
		{"no payment", func(inv *invoice.Invoice) {
			inv.PaymentMeans = nil
			inv.RemittanceInformation = ""
			inv.Austria.NoPayment = true
		}, "<PaymentMethod>\n    <NoPayment></NoPayment>\n  </PaymentMethod>",
			func(inv *invoice.Invoice) bool { return len(inv.PaymentMeans) == 0 && inv.Austria.NoPayment }},
		{"transfer without account", func(inv *invoice.Invoice) {
			inv.PaymentMeans[0] = invoice.PaymentMeans{TypeCode: invoice.PaymentCreditTransfer}
		}, "<UniversalBankTransaction>\n      <PaymentReference>RF18539007547034</PaymentReference>\n    </UniversalBankTransaction>",
			func(inv *invoice.Invoice) bool {
				return len(inv.PaymentMeans) == 1 && inv.PaymentMeans[0].TypeCode == invoice.PaymentCreditTransfer
			}},
	} {
		inv := parse(t, invoice61)
		tc.set(inv)
		out := marshal(t, inv, &ebinterface.MarshalOptions{Indent: true, Strict: true})
		if !bytes.Contains(out, []byte(tc.want)) {
			t.Errorf("%s: %q not written:\n%s", tc.name, tc.want, out)
		}
		if r := validate.XML(out, nil); !onlyScope(r) {
			t.Errorf("%s: schema:\n%s", tc.name, r)
		}
		back, err := ebinterface.Parse(out)
		if err != nil || !tc.check(back) {
			t.Errorf("%s: read back %+v (%v)", tc.name, back.PaymentMeans, err)
		}
	}
	// Without payment means, the comment of the payment method is kept as
	// an extension.
	data := strings.Replace(string(read(t, invoice61)), "<UniversalBankTransaction>", "<NoPayment/><UniversalBankTransaction>", 1)
	i, j := strings.Index(data, "<UniversalBankTransaction>"), strings.Index(data, "</UniversalBankTransaction>")
	data = data[:i] + data[j+len("</UniversalBankTransaction>"):]
	inv, err := ebinterface.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := inv.Unmodeled(); len(inv.PaymentMeans) != 0 || !inv.Austria.NoPayment || len(got) != 1 || !strings.Contains(got[0], "PaymentMethod/Comment") {
		t.Errorf("payment means %+v, Unmodeled = %q", inv.PaymentMeans, got)
	}
	if got := losses(t, inv); len(got) != 1 || got[0] != "EXT "+inv.Unmodeled()[0] {
		t.Errorf("strict Marshal: %q", got)
	}
	// The payment reference needs a credit transfer, a second payment
	// means needs the first one to be a credit transfer, and the payment
	// method has one comment.
	inv = parse(t, invoice61)
	inv.PaymentMeans = []invoice.PaymentMeans{{TypeCode: invoice.PaymentCard, CardID: "1234"}, inv.PaymentMeans[0]}
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-83", "BT-82", "BG-16"}) {
		t.Errorf("strict Marshal: %q", got)
	}
}

// TestNotEbInterface checks the errors of Parse on other documents.
func TestNotEbInterface(t *testing.T) {
	for _, data := range []string{
		string(read(t, germanInvoice)),
		strings.Replace(string(read(t, invoice61)), ebinterface.Namespace61, "urn:example", 1),
	} {
		inv, err := ebinterface.Parse([]byte(data))
		if inv != nil || !errors.Is(err, ebinterface.ErrNotEbInterface) {
			t.Errorf("Parse = %v, %v", inv, err)
		}
	}
	// ebInterface 7.0 is named.
	data := strings.Replace(string(read(t, invoice61)), ebinterface.Namespace61, "http://www.ebinterface.at/schema/7p0/", 1)
	if inv, err := ebinterface.Parse([]byte(data)); inv != nil || !errors.Is(err, ebinterface.ErrNotEbInterface) || !strings.Contains(err.Error(), "7p0") {
		t.Errorf("Parse of ebInterface 7.0 = %v, %v", inv, err)
	}
	if _, err := ebinterface.Parse([]byte("<Invoice")); err == nil || errors.Is(err, ebinterface.ErrNotEbInterface) {
		t.Errorf("Parse of malformed XML: %v", err)
	}
}

// TestTolerant reads a document with another prefix, an element that the
// format does not define and a malformed date.
func TestTolerant(t *testing.T) {
	data := string(read(t, invoice61))
	data = strings.Replace(data, `<Invoice xmlns="`, `<eb:Invoice xmlns:eb="`, 1)
	data = strings.Replace(data, "</Invoice>", "</eb:Invoice>", 1)
	data = strings.ReplaceAll(data, "<", "<eb:")
	data = strings.ReplaceAll(data, "<eb:/", "</eb:")
	data = strings.ReplaceAll(data, "<eb:?xml", "<?xml")
	data = strings.ReplaceAll(data, "<eb:eb:", "<eb:")
	data = strings.ReplaceAll(data, "</eb:eb:", "</eb:")
	data = strings.Replace(data, "<eb:InvoiceRecipientsBillerID>", `<x:Extra xmlns:x="urn:example" a="1">x</x:Extra><eb:InvoiceRecipientsBillerID>`, 1)
	data = strings.Replace(data, "<eb:DueDate>2026-12-05<", "<eb:DueDate>05.12.2026<", 1)
	inv, err := ebinterface.Parse([]byte(data))
	var ie *ebinterface.IssuesError
	if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 {
		t.Fatalf("Parse: %v", err)
	}
	if is := ie.Issues[0]; is.Path != "/eb:Invoice/eb:PaymentConditions/eb:DueDate" || is.Line != 164 ||
		err.Error() != "ebinterface: unreadable value at line 164: "+is.Path+": "+is.Message {
		t.Errorf("issue %v: %v", is, err)
	}
	if got := inv.Unmodeled(); len(got) != 1 || !strings.Contains(got[0], "Extra") {
		t.Errorf("Unmodeled = %q", got)
	}
	if !inv.PaymentTerms[0].DueDate.IsZero() || inv.Number != "2026-0118" {
		t.Errorf("due date %s, number %s", inv.PaymentTerms[0].DueDate, inv.Number)
	}
	if got := losses(t, inv); len(got) != 1 || !strings.HasPrefix(got[0], "EXT ") || !strings.Contains(got[0], "Extra") {
		t.Errorf("strict Marshal: %q", got)
	}
}

// TestFromCII writes a German CII invoice: the ebInterface values are
// derived from the EN 16931 fields, strict mode lists the terms that
// ebInterface cannot carry, and the invoice reads back with the same totals.
func TestFromCII(t *testing.T) {
	src, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &ebinterface.MarshalOptions{Indent: true})
	for _, s := range []string{
		`DocumentType="Invoice" InvoiceCurrency="EUR"`,
		"<VATIdentificationNumber>DE123456789</VATIdentificationNumber>",
		"<VATIdentificationNumber>00000000</VATIdentificationNumber>",
		"<Country CountryCode=\"DE\">DE</Country>",
		"<TaxPercent TaxCategoryCode=\"S\">7.00</TaxPercent>",
		"<ArticleNumber ArticleNumberType=\"BillersArticleNumber\">TB100A4</ArticleNumber>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got, want := losses(t, src), []string{"BT-32", "BT-148", "BT-21"}; !reflect.DeepEqual(got, want) {
		t.Errorf("strict Marshal = %q, want %q", got, want)
	}
	inv, err := ebinterface.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != src.Number || inv.Seller.VATID != src.Seller.VATID || len(inv.Lines) != len(src.Lines) ||
		!inv.Totals.TaxBasisTotal.Equal(src.Totals.TaxBasisTotal) || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) ||
		!inv.Totals.DuePayable.Equal(src.Totals.DuePayable) {
		t.Errorf("invoice read back: %+v", inv)
	}
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL written back:\n%s", r)
	}
}

// TestCreditNote writes a UBL credit note as a credit memo.
func TestCreditNote(t *testing.T) {
	src, err := ubl.Parse(read(t, creditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &ebinterface.MarshalOptions{Indent: true})
	if !bytes.Contains(out, []byte(`DocumentType="CreditMemo"`)) {
		t.Errorf("not a credit memo:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := ebinterface.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TypeCode != "381" || inv.Number != src.Number || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) {
		t.Errorf("invoice read back: %s %s %s", inv.TypeCode, inv.Number, inv.Totals.GrandTotal)
	}
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL written back:\n%s", r)
	}
}

func mustUBL(t *testing.T, inv *invoice.Invoice) []byte {
	t.Helper()
	out, err := ubl.Marshal(inv, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestNationalData writes the test invoices in UBL, CII, FatturaPA and
// Facturae: the UBL and CII documents are valid, and strict mode reports the
// national data as lost.
func TestNationalData(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{invoice61, []string{
			"EXT Austria.GeneratingSystem", "EXT Austria.DocumentTitle", "EXT Austria.HeaderDescription", "EXT Austria.FooterDescription",
			"EXT Austria.Discounts", "EXT Seller.Austria.Salutation", "EXT Seller.Austria.POBox", "EXT Seller.Austria.CountryName",
			"EXT Seller.Austria.Phone", "EXT Seller.Austria.FurtherIDs", "EXT Buyer.Austria.CountryName", "EXT Buyer.Austria.OrderDate",
			"EXT Buyer.Austria.OrderDescription", "EXT Buyer.Austria.AccountingArea", "EXT ShipTo.Austria.CountryName",
			"EXT PrecedingInvoices[0].Austria.Comment",
		}},
		{creditMemo43, []string{
			"EXT Austria.GeneratingSystem", "EXT Austria.DirectDebitType", "EXT Austria.DebitCollectionDate", "EXT Seller.Austria.CountryName",
			"EXT Buyer.Austria.Salutation", "EXT Buyer.Austria.CountryName", "EXT PrecedingInvoices[0].Austria.Cancelled",
		}},
	} {
		inv := parse(t, tc.name)
		if got := inv.NationalData(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: NationalData = %q, want %q", tc.name, got, tc.want)
		}
		if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
			t.Errorf("%s: UBL:\n%s", tc.name, r)
		}
		out, err := cii.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r := validate.XML(out, nil); !r.Valid() {
			t.Errorf("%s: CII:\n%s", tc.name, r)
		}
		var terms [4][]string
		_, err = ubl.Marshal(inv, &ubl.MarshalOptions{Strict: true})
		var ue *ubl.LossError
		if errors.As(err, &ue) {
			terms[0] = ue.Terms
		}
		_, err = cii.Marshal(inv, &cii.MarshalOptions{Strict: true})
		var ce *cii.LossError
		if errors.As(err, &ce) {
			terms[1] = ce.Terms
		}
		_, err = fatturapa.Marshal(inv, &fatturapa.MarshalOptions{Strict: true})
		var fe *fatturapa.LossError
		if errors.As(err, &fe) {
			terms[2] = fe.Terms
		}
		_, err = facturae.Marshal(inv, &facturae.MarshalOptions{Strict: true})
		var se *facturae.LossError
		if errors.As(err, &se) {
			terms[3] = se.Terms
		}
		for i, format := range []string{"UBL", "CII", "FatturaPA", "Facturae"} {
			for _, term := range tc.want {
				if !slices.Contains(terms[i], term) {
					t.Errorf("%s: %s does not report %s as lost: %q", tc.name, format, term, terms[i])
				}
			}
		}
	}
}

// TestForeignData writes FatturaPA and Facturae invoices: strict mode
// reports the Italian and Spanish national data as lost.
func TestForeignData(t *testing.T) {
	it, err := fatturapa.Parse(read(t, italianInvoice))
	if err != nil {
		t.Fatal(err)
	}
	es, err := facturae.Parse(read(t, spanishInvoice))
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range []*invoice.Invoice{it, es} {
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
		if r := validate.XML(marshal(t, inv, nil), nil); r.Valid() && !onlyScope(r) {
			t.Errorf("%s:\n%s", inv.Number, r)
		}
	}
}

// TestOfficialSamples reads the examples of AUSTRIAPRO from the directory
// named by FX_EBINTERFACE (conformance/fetch.sh): every example reads
// without issue, the examples marked invalid break the schema and only
// them, and Marshal writes a valid 6.1 document that reads back to the same
// document, losing only the data that the model does not carry.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_EBINTERFACE")
	if dir == "" {
		t.Skip("FX_EBINTERFACE not set")
	}
	files, err := filepath.Glob(filepath.Join(dir, "ebInterface*", "samples", "*.xml"))
	if err != nil || len(files) < 12 {
		t.Fatalf("%d examples in %s (%v)", len(files), dir, err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		data := read(t, f)
		r := validate.XML(data, nil)
		if invalid := strings.Contains(name, "_invalid"); invalid == onlyScope(r) {
			t.Errorf("%s:\n%s", name, r)
		}
		inv, err := ebinterface.Parse(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		unmodeled := inv.Unmodeled()
		for _, term := range losses(t, inv) {
			if !slices.Contains(unmodeled, strings.TrimPrefix(term, "EXT ")) {
				t.Errorf("%s: %s lost (unmodeled %q)", name, term, unmodeled)
			}
		}
		out := marshal(t, inv, &ebinterface.MarshalOptions{Indent: true})
		if r := validate.XML(out, nil); !onlyScope(r) && !strings.Contains(name, "_invalid") {
			t.Errorf("%s: written:\n%s", name, r)
		}
		back, err := ebinterface.Parse(out)
		if err != nil {
			t.Errorf("%s: read back: %v", name, err)
			continue
		}
		if again := marshal(t, back, &ebinterface.MarshalOptions{Indent: true}); !bytes.Equal(again, out) {
			t.Errorf("%s: second Marshal differs", name)
		}
	}
}

// FuzzParse checks that Parse does not panic, and that Marshal writes the
// invoices it reads into a document that reads back.
func FuzzParse(f *testing.F) {
	for _, name := range []string{invoice61, creditMemo43} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := ebinterface.Parse(data)
		if inv == nil {
			return
		}
		var ie *ebinterface.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := ebinterface.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ebinterface.Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written document does not read back: %v\n%s", err, out)
		}
	})
}
