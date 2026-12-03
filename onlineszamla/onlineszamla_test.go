package onlineszamla_test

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
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/onlineszamla"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test documents of testdata are examples of the NAV (see
// testdata/NOTICE): a domestic invoice in euros, a simplified invoice, an
// aggregate invoice, an intra-Community supply, an invoice with product fee
// data, a modification of the data of a line and a document that modifies
// three invoices. TestOfficialSamples reads all the examples of the NAV
// from FX_ONLINESZAMLA. The other invoices are written by hand in the
// tests; their parties and identifiers are fictitious, with valid check
// digits.
const (
	foreignCurrency  = "testdata/belfoldi-devizas-szamla.xml"
	simplified       = "testdata/belfoldi-egyszerusitett-szamla.xml"
	aggregate        = "testdata/gyujtoszamla-1.xml"
	intraCommunity   = "testdata/tagorszagi-devizas-szamla.xml"
	productFee       = "testdata/termekdijas-szamla.xml"
	lineModification = "testdata/teteladatok-modositasa.xml"
	batch            = "testdata/tobb-szamla-modositasa-egy-okirattal.xml"
	germanInvoice    = "../testdata/EN16931_Einfach.cii.xml"
	creditNote       = "../testdata/ubl-tc434-creditnote1.xml"
)

var samples = []string{foreignCurrency, simplified, aggregate, intraCommunity, productFee, lineModification, batch}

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
	inv, err := onlineszamla.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *onlineszamla.MarshalOptions) []byte {
	t.Helper()
	out, err := onlineszamla.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := onlineszamla.Marshal(inv, &onlineszamla.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *onlineszamla.LossError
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

// onlyScope reports whether the report of invoice data holds only the
// warning on the scope of the checks (OSZ-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "OSZ-02"
}

// roundTrip checks that every invoice of data is written without loss into
// valid invoice data that reads back to the same invoice, and that writing
// it again gives the same document.
func roundTrip(t *testing.T, name string, data []byte) {
	t.Helper()
	if r := validate.XML(data, nil); !onlyScope(r) {
		t.Errorf("%s:\n%s", name, r)
	}
	invs, err := onlineszamla.ParseAll(data)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	for i, inv := range invs {
		if l := losses(t, inv); l != nil {
			t.Errorf("%s[%d]: lost %q", name, i, l)
		}
		out := marshal(t, inv, &onlineszamla.MarshalOptions{Indent: true})
		if r := validate.XML(out, nil); !onlyScope(r) {
			t.Errorf("%s[%d]: written:\n%s\n%s", name, i, r, out)
		}
		back, err := onlineszamla.Parse(out)
		if err != nil {
			t.Errorf("%s[%d]: read back: %v", name, i, err)
			continue
		}
		if !reflect.DeepEqual(back, inv) {
			t.Errorf("%s[%d]: the invoice read back differs", name, i)
		}
		if again := marshal(t, back, &onlineszamla.MarshalOptions{Indent: true}); !bytes.Equal(again, out) {
			t.Errorf("%s[%d]: second Marshal differs", name, i)
		}
		if compact := marshal(t, inv, nil); !bytes.Equal(bytes.Join(bytes.Fields(compact), nil), bytes.Join(bytes.Fields(out), nil)) {
			t.Errorf("%s[%d]: Marshal without Indent differs beyond white space", name, i)
		}
	}
}

// TestRoundTrip reads the examples of testdata and writes them back.
func TestRoundTrip(t *testing.T) {
	for _, name := range samples {
		roundTrip(t, name, read(t, name))
	}
}

// TestParseForeignCurrency reads a domestic invoice in euros: the amounts
// in forints go to the national blocks, the VAT total in forints is BT-111.
func TestParseForeignCurrency(t *testing.T) {
	inv := parse(t, foreignCurrency)
	l0, l2, vb := inv.Lines[0], inv.Lines[2], inv.VATBreakdown[1]
	check(t, foreignCurrency, map[string]any{
		"Number": inv.Number, "IssueDate": inv.IssueDate, "TypeCode": inv.TypeCode, "Profile": inv.Profile,
		"Currency": inv.Currency, "Exchange": *inv.CurrencyExchange, "TaxCurrency": inv.TaxCurrency,
		"TaxTotalInTaxCurrency": inv.Totals.TaxTotalInTaxCurrency, "DeliveryDate": inv.DeliveryDate,
		"Seller.Name": inv.Seller.Name, "Seller.TaxRegistrationID": inv.Seller.TaxRegistrationID,
		"Seller.Address": inv.Seller.Address, "Seller.Hungary.Address": *inv.Seller.Hungary.Address,
		"Buyer.TaxRegistrationID": inv.Buyer.TaxRegistrationID, "Buyer.Hungary.VATStatus": inv.Buyer.Hungary.VATStatus,
		"PaymentMeans": inv.PaymentMeans[0].TypeCode + " " + inv.PaymentMeans[0].PayeeProprietaryID, "DueDate": inv.PaymentTerms[0].DueDate,
		"Hungary.Category": inv.Hungary.Category, "Hungary.Appearance": inv.Hungary.Appearance,
		"Hungary.NetAmountHUF": inv.Hungary.NetAmountHUF,
		"Lines":                len(inv.Lines), "Line0.Quantity": l0.Quantity, "Line0.UnitCode": l0.UnitCode, "Line0.NetPrice": l0.NetPrice,
		"Line0.NetAmount": l0.NetAmount, "Line0.VAT": l0.VATCategoryCode + " " + l0.VATRate.String(), "Line0.Name": l0.Item.Name,
		"Line0.NetAmountHUF": l0.Hungary.NetAmountHUF, "Line0.UnitPriceHUF": l0.Hungary.UnitPriceHUF, "Line0.ProductCodes": l0.Hungary.ProductCodes,
		"Line0.Nature": l0.Hungary.Nature, "Line2.UnitCode": l2.UnitCode, "Line2.UnitOfMeasureOwn": l2.Hungary.UnitOfMeasureOwn,
		"VAT1":                      vb.CategoryCode + " " + vb.Rate.String() + " " + vb.TaxableAmount.String() + " " + vb.TaxAmount.String(),
		"VAT1.Hungary.VATAmountHUF": vb.Hungary.VATAmountHUF,
		"LineTotal":                 inv.Totals.LineTotal, "TaxBasisTotal": inv.Totals.TaxBasisTotal, "TaxTotal": inv.Totals.TaxTotal,
		"GrandTotal": inv.Totals.GrandTotal, "DuePayable": inv.Totals.DuePayable,
	}, map[string]string{
		"Number": "2021/00345", "IssueDate": "2021-05-15", "TypeCode": "380", "Profile": "EN 16931",
		"Currency": "EUR", "Exchange": "{EUR HUF 310.00 }", "TaxCurrency": "HUF",
		"TaxTotalInTaxCurrency": "1395744.00", "DeliveryDate": "2021-05-10",
		"Seller.Name": "Értékesítő Kft", "Seller.TaxRegistrationID": "99999999-2-41",
		"Seller.Address":          "{Hármas utca 1   Budapest 1234  HU}",
		"Seller.Hungary.Address":  "{Hármas utca 1     }",
		"Buyer.TaxRegistrationID": "99887764-2-02", "Buyer.Hungary.VATStatus": "DOMESTIC",
		"PaymentMeans": "30 12345678-12345678-12345678", "DueDate": "2021-05-30",
		"Hungary.Category": "NORMAL", "Hungary.Appearance": "PAPER", "Hungary.NetAmountHUF": "5927200.00",
		"Lines": "3", "Line0.Quantity": "1500.00", "Line0.UnitCode": "KGM", "Line0.NetPrice": "2.00",
		"Line0.NetAmount": "3000.00", "Line0.VAT": "S 5", "Line0.Name": "Hűtött házi sertés (fél)",
		"Line0.NetAmountHUF": "930000.00", "Line0.UnitPriceHUF": "620.00", "Line0.ProductCodes": "[{VTSZ 020312340 }]",
		"Line0.Nature": "PRODUCT", "Line2.UnitCode": "", "Line2.UnitOfMeasureOwn": "dkg",
		"VAT1": "S 27 16120.00 4352.40", "VAT1.Hungary.VATAmountHUF": "1349244.00",
		"LineTotal": "19120.00", "TaxBasisTotal": "19120.00", "TaxTotal": "4502.40",
		"GrandTotal": "23622.40", "DuePayable": "23622.40",
	})
}

// TestParseSimplified reads a simplified invoice: the VAT rates come from
// the VAT contents, the net amounts are derived from the amounts with VAT.
func TestParseSimplified(t *testing.T) {
	inv := parse(t, simplified)
	l0, vb0, vb2 := inv.Lines[0], inv.VATBreakdown[0], inv.VATBreakdown[2]
	check(t, simplified, map[string]any{
		"Category": inv.Hungary.Category, "Line0.VAT": l0.VATCategoryCode + " " + l0.VATRate.String(),
		"Line0.Content": l0.Hungary.VAT.Content, "Line0.GrossAmount": l0.Hungary.GrossAmount, "Line0.UnitPrice": l0.Hungary.UnitPrice,
		"Line0.NetAmount": l0.NetAmount, "Line0.NetPrice": l0.NetPrice, "Line0.SellerID": l0.Item.SellerID,
		"VAT0":             vb0.CategoryCode + " " + vb0.Rate.String() + " " + vb0.TaxableAmount.String() + " " + vb0.TaxAmount.String(),
		"VAT0.GrossAmount": vb0.Hungary.GrossAmount,
		"VAT2":             vb2.CategoryCode + " " + vb2.Rate.String() + " " + vb2.TaxableAmount.String() + " " + vb2.TaxAmount.String(),
		"VAT2.Case":        vb2.Hungary.VAT.Case, "VAT2.ExemptionReason": vb2.ExemptionReason,
		"TaxBasisTotal": inv.Totals.TaxBasisTotal, "TaxTotal": inv.Totals.TaxTotal, "GrandTotal": inv.Totals.GrandTotal,
	}, map[string]string{
		"Category": "SIMPLIFIED", "Line0.VAT": "S 27",
		"Line0.Content": "0.2126", "Line0.GrossAmount": "10000", "Line0.UnitPrice": "1000",
		"Line0.NetAmount": "7874.00", "Line0.NetPrice": "787.40", "Line0.SellerID": "99999999",
		"VAT0": "S 27 18897.60 5102.40", "VAT0.GrossAmount": "24000",
		"VAT2": "E 0 5000.00 0.00", "VAT2.Case": "TAM", "VAT2.ExemptionReason": "Adómentes ÁFA tv. 86.§ (1)",
		"TaxBasisTotal": "27707.20", "TaxTotal": "5292.80", "GrandTotal": "33000",
	})
}

// TestParseIntraCommunity reads an intra-Community supply: the exemption
// KBAET is the VAT category K, the buyer has a VAT identifier.
func TestParseIntraCommunity(t *testing.T) {
	inv := parse(t, intraCommunity)
	l0 := inv.Lines[0]
	check(t, intraCommunity, map[string]any{
		"Seller.VATID": inv.Seller.VATID, "Buyer.VATID": inv.Buyer.VATID, "Buyer.TaxRegistrationID": inv.Buyer.TaxRegistrationID,
		"Buyer.Hungary.VATStatus": inv.Buyer.Hungary.VATStatus,
		"Line0.VAT":               l0.VATCategoryCode + " " + l0.VATRate.String(), "Line0.Case": l0.Hungary.VAT.Case,
		"VAT0": inv.VATBreakdown[0].CategoryCode, "VAT0.ExemptionReason": inv.VATBreakdown[0].ExemptionReason != "",
	}, map[string]string{
		"Seller.VATID": "HU99999999", "Buyer.VATID": "DE888888888", "Buyer.TaxRegistrationID": "",
		"Buyer.Hungary.VATStatus": "OTHER", "Line0.VAT": "K 0", "Line0.Case": "KBAET",
		"VAT0": "K", "VAT0.ExemptionReason": "true",
	})
}

// TestParseAggregate reads an aggregate invoice, whose lines have their
// date of supply and exchange rate.
func TestParseAggregate(t *testing.T) {
	inv := parse(t, aggregate)
	if inv.Hungary.Category != "AGGREGATE" {
		t.Fatalf("category %q", inv.Hungary.Category)
	}
	for i, l := range inv.Lines {
		if l.DeliveryDate.IsZero() {
			t.Errorf("line %d: no date of supply", i)
		}
	}
	if !strings.Contains(string(marshal(t, inv, nil)), "<aggregateInvoiceLineData><lineExchangeRate>") {
		t.Error("Marshal does not write the data of the aggregate lines")
	}
}

// TestParseBatch reads a document that modifies three invoices: Parse
// returns the first with an issue, ParseAll returns the three, which share
// the number and the issue date of the document.
func TestParseBatch(t *testing.T) {
	data := read(t, batch)
	inv, err := onlineszamla.Parse(data)
	var ie *onlineszamla.IssuesError
	if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 || !strings.Contains(ie.Issues[0].Message, "modifies 3 invoices") ||
		ie.Issues[0].Path != "/InvoiceData" || ie.Issues[0].Line != 2 {
		t.Fatalf("Parse: %v, %v", inv, err)
	}
	invs, err := onlineszamla.ParseAll(data)
	if err != nil || len(invs) != 3 {
		t.Fatalf("ParseAll: %d invoices, %v", len(invs), err)
	}
	for i, inv := range invs {
		hu := inv.Hungary
		if inv.Number != invs[0].Number || inv.IssueDate != invs[0].IssueDate || hu.BatchIndex != i+1 || inv.TypeCode != "384" ||
			len(inv.PrecedingInvoices) != 1 || inv.PrecedingInvoices[0].ID == "" || hu.ModificationIndex == 0 {
			t.Errorf("invoice %d: %s %s batch %d type %s preceding %v modification %d", i, inv.Number, inv.IssueDate, hu.BatchIndex,
				inv.TypeCode, inv.PrecedingInvoices, hu.ModificationIndex)
		}
	}
	if !reflect.DeepEqual(inv, invs[0]) {
		t.Error("Parse and ParseAll differ on the first invoice")
	}
	if out := string(marshal(t, invs[1], nil)); !strings.Contains(out, "<batchInvoice><batchIndex>2</batchIndex><invoice>") {
		t.Errorf("Marshal of the second invoice:\n%s", out)
	}
}

// TestExtensions checks that the data that the model does not carry, the
// product fee of a line and of the invoice, are kept as extensions that
// Marshal writes back, and that an element of another namespace is kept and
// reported lost.
func TestExtensions(t *testing.T) {
	inv := parse(t, productFee)
	want := []string{"invoiceMain/invoice/productFeeSummary", "Lines[0]: obligatedForProductFee", "Lines[0]: productFeeClause",
		"Lines[0]: lineProductFeeContent", "Lines[1]: obligatedForProductFee", "Lines[1]: lineProductFeeContent", "Lines[1]: lineProductFeeContent"}
	if got := inv.Unmodeled(); !slices.Equal(got, want) {
		t.Errorf("Unmodeled = %q, want %q", got, want)
	}
	out := string(marshal(t, inv, nil))
	if strings.Count(out, "<lineProductFeeContent>") != 3 || !strings.Contains(out, "</lineAmountsNormal><obligatedForProductFee>") {
		t.Errorf("extensions not written back in place:\n%s", out)
	}

	doc := strings.Replace(string(read(t, foreignCurrency)), "<supplierName>", `<x:note xmlns:x="urn:example">kézbesítés</x:note><supplierName>`, 1)
	inv, err := onlineszamla.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got := inv.Unmodeled(); !slices.Equal(got, []string{"Seller: note"}) {
		t.Errorf("Unmodeled = %q", got)
	}
	if l := losses(t, inv); !slices.Equal(l, []string{"EXT Seller: note"}) {
		t.Errorf("losses = %q", l)
	}
	if strings.Contains(string(marshal(t, inv, nil)), "note") {
		t.Error("Marshal writes the foreign element")
	}
}

// hungarianInvoice returns an invoice in forints of a Hungarian seller to a
// Hungarian buyer, with the EN 16931 fields only: two VAT rates and an
// allowance at document level.
func hungarianInvoice() *invoice.Invoice {
	d, date := invoice.MustDecimal, invoice.MustDate
	return &invoice.Invoice{
		Profile: invoice.ProfileEN16931, Number: "ZR-2026-0042", TypeCode: "380", IssueDate: date("2026-11-30"),
		Currency: "HUF", DeliveryDate: date("2026-11-28"), PurchaseOrderReference: "PO-77", ContractReference: "SZ-2026/3",
		Seller: invoice.Party{Name: "Példa Asztalos Kft.", VATID: "HU12345676", TaxRegistrationID: "12345676-2-41",
			Address: invoice.Address{Line1: "Fő utca 1.", City: "Budapest", PostCode: "1011", CountryCode: "HU"}},
		Buyer: invoice.Party{Name: "Minta Bolt Bt.", TaxRegistrationID: "87654323-2-13",
			Address: invoice.Address{Line1: "Kossuth tér 2.", City: "Szentendre", PostCode: "2000", CountryCode: "HU"}},
		PaymentMeans: []invoice.PaymentMeans{{TypeCode: "30", PayeeIBAN: "HU42117730161111101800000000"}},
		PaymentTerms: []invoice.PaymentTerms{{DueDate: date("2026-12-15")}},
		AllowancesCharges: []invoice.AllowanceCharge{{Amount: d("1000"), Reason: "Törzsvásárlói kedvezmény",
			VATCategoryCode: "S", VATRate: d("27")}},
		Lines: []invoice.Line{
			{ID: "1", Item: invoice.Item{Name: "Tölgyfa polc", SellerID: "POLC-01"}, Quantity: d("2"), UnitCode: "H87",
				NetPrice: d("25000"), NetAmount: d("50000"), VATCategoryCode: "S", VATRate: d("27")},
			{ID: "2", Item: invoice.Item{Name: "Szakkönyv"}, Quantity: d("1"), UnitCode: "C62",
				NetPrice: d("8000"), NetAmount: d("8000"), VATCategoryCode: "S", VATRate: d("5")},
		},
		VATBreakdown: []invoice.VATBreakdown{
			{CategoryCode: "S", Rate: d("27"), TaxableAmount: d("49000"), TaxAmount: d("13230")},
			{CategoryCode: "S", Rate: d("5"), TaxableAmount: d("8000"), TaxAmount: d("400")},
		},
		Totals: invoice.Totals{LineTotal: d("58000"), AllowanceTotal: d("1000"), TaxBasisTotal: d("57000"),
			TaxTotal: d("13630"), GrandTotal: d("70630"), DuePayable: d("70630")},
	}
}

// TestMarshalEN writes an invoice that has only EN 16931 fields: Marshal
// derives the data of Online Számla, writes the allowance as a line, loses
// nothing and writes valid invoice data that reads back to the same values.
func TestMarshalEN(t *testing.T) {
	inv := hungarianInvoice()
	if l := losses(t, inv); l != nil {
		t.Errorf("lost %q", l)
	}
	out := marshal(t, inv, nil)
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Fatalf("written:\n%s\n%s", r, out)
	}
	for _, s := range []string{
		"<supplierTaxNumber><base:taxpayerId>12345676</base:taxpayerId><base:vatCode>2</base:vatCode><base:countyCode>41</base:countyCode></supplierTaxNumber>",
		"<customerVatStatus>DOMESTIC</customerVatStatus>", "<base:additionalAddressDetail>Kossuth tér 2.</base:additionalAddressDetail>",
		"<exchangeRate>1</exchangeRate>", "<paymentMethod>TRANSFER</paymentMethod>", "<invoiceAppearance>ELECTRONIC</invoiceAppearance>",
		"<supplierBankAccountNumber>HU42117730161111101800000000</supplierBankAccountNumber>",
		"<orderNumber>PO-77</orderNumber>", "<contractNumber>SZ-2026/3</contractNumber>",
		"<productCodeCategory>OWN</productCodeCategory><productCodeOwnValue>POLC-01</productCodeOwnValue>",
		"<unitOfMeasure>PIECE</unitOfMeasure>", "<vatPercentage>0.27</vatPercentage>", "<lineNumber>3</lineNumber>",
		"<lineExpressionIndicator>false</lineExpressionIndicator><lineDescription>Törzsvásárlói kedvezmény</lineDescription>",
		"<lineNetAmount>-1000</lineNetAmount><lineNetAmountHUF>-1000</lineNetAmountHUF>",
		"<invoiceVatAmountHUF>13630</invoiceVatAmountHUF>", "<invoiceGrossAmount>70630</invoiceGrossAmount>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	back, err := onlineszamla.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	pm := back.PaymentMeans[0]
	check(t, "read back", map[string]any{
		"Number": back.Number, "IssueDate": back.IssueDate, "DeliveryDate": back.DeliveryDate, "Currency": back.Currency,
		"CurrencyExchange": back.CurrencyExchange, "Seller": back.Seller.Name + " " + back.Seller.VATID + " " + back.Seller.TaxRegistrationID,
		"Seller.Address": back.Seller.Address, "Buyer": back.Buyer.Name + " " + back.Buyer.TaxRegistrationID,
		"PaymentMeans": pm.TypeCode + " " + pm.PayeeIBAN, "DueDate": back.PaymentTerms[0].DueDate,
		"PurchaseOrderReference": back.PurchaseOrderReference, "ContractReference": back.ContractReference,
		"Lines": len(back.Lines), "Line0.SellerID": back.Lines[0].Item.SellerID, "Line1.UnitCode": back.Lines[1].UnitCode,
		"Line2": back.Lines[2].Item.Name + " " + back.Lines[2].NetAmount.String() + " " + back.Lines[2].VATCategoryCode,
		"VAT":   len(back.VATBreakdown), "LineTotal": back.Totals.LineTotal, "TaxBasisTotal": back.Totals.TaxBasisTotal,
		"TaxTotal": back.Totals.TaxTotal, "GrandTotal": back.Totals.GrandTotal, "TaxCurrency": back.TaxCurrency,
	}, map[string]string{
		"Number": "ZR-2026-0042", "IssueDate": "2026-11-30", "DeliveryDate": "2026-11-28", "Currency": "HUF",
		"CurrencyExchange": "<nil>", "Seller": "Példa Asztalos Kft. HU12345676 12345676-2-41",
		"Seller.Address": "{Fő utca 1.   Budapest 1011  HU}", "Buyer": "Minta Bolt Bt. 87654323-2-13",
		"PaymentMeans": "30 HU42117730161111101800000000", "DueDate": "2026-12-15",
		"PurchaseOrderReference": "PO-77", "ContractReference": "SZ-2026/3",
		"Lines": "3", "Line0.SellerID": "POLC-01", "Line1.UnitCode": "H87", "Line2": "Törzsvásárlói kedvezmény -1000 S",
		"VAT": "2", "LineTotal": "57000.00", "TaxBasisTotal": "57000", "TaxTotal": "13630", "GrandTotal": "70630", "TaxCurrency": "",
	})
}

// TestMarshalSimplified writes the invoice as a simplified invoice: the
// rates are written as VAT contents, the prices and amounts with VAT, from
// which reading derives the net amounts again.
func TestMarshalSimplified(t *testing.T) {
	inv := hungarianInvoice()
	inv.Hungary = &invoice.Hungary{Category: "SIMPLIFIED"}
	out := string(marshal(t, inv, nil))
	if r := validate.XML([]byte(out), nil); !onlyScope(r) {
		t.Fatalf("written:\n%s\n%s", r, out)
	}
	for _, s := range []string{
		"<unitPrice>31750.00</unitPrice>", "<lineVatRate><vatContent>0.2126</vatContent></lineVatRate><lineGrossAmountSimplified>63500.00</lineGrossAmountSimplified>",
		"<vatContent>0.0476</vatContent></lineVatRate><lineGrossAmountSimplified>8400.00</lineGrossAmountSimplified>",
		"<lineGrossAmountSimplified>-1270.00</lineGrossAmountSimplified>",
		"<summarySimplified><vatRate><vatContent>0.2126</vatContent></vatRate><vatContentGrossAmount>62230</vatContentGrossAmount>",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	back, err := onlineszamla.Parse([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	// The net amount read back is the amount with VAT less its VAT content
	// (0.2126 for 27 %, rounded as the NAV rounds it): 63500.00 − 13500.10.
	if l := back.Lines[0]; l.VATCategoryCode != "S" || l.VATRate.String() != "27" || l.NetAmount.String() != "49999.90" || l.NetPrice.String() != "24999.95" {
		t.Errorf("line read back: %s %s %s %s", l.VATCategoryCode, l.VATRate, l.NetAmount, l.NetPrice)
	}
}

// TestMarshalCreditNote writes a credit note: a modification of the
// invoice it references, with negative quantities and amounts, whose type
// code is lost.
func TestMarshalCreditNote(t *testing.T) {
	inv, err := ubl.Parse(read(t, creditNote))
	if err != nil {
		t.Fatal(err)
	}
	inv.PrecedingInvoices = []invoice.DocumentReference{{ID: "INV-2017-01"}}
	inv.Hungary = &invoice.Hungary{ModificationIndex: 1}
	out := string(marshal(t, inv, nil))
	for _, s := range []string{
		"<invoiceReference><originalInvoiceNumber>INV-2017-01</originalInvoiceNumber><modifyWithoutMaster>false</modifyWithoutMaster><modificationIndex>1</modificationIndex></invoiceReference>",
		"<quantity>-", "<lineNetAmount>-", "<invoiceNetAmount>-", "<invoiceGrossAmount>-",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if l := losses(t, inv); !slices.Contains(l, "BT-3") {
		t.Errorf("losses %q without BT-3", l)
	}
}

// TestMarshalLosses writes a German invoice in euros: the data that Online
// Számla does not carry is reported, and the missing exchange rate and
// amounts in forints are left empty for the schema to report.
func TestMarshalLosses(t *testing.T) {
	inv, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	l := losses(t, inv)
	for _, term := range []string{"BG-1", "BT-20", "BT-29", "BT-46"} {
		if !slices.Contains(l, term) {
			t.Errorf("losses %q without %s", l, term)
		}
	}
	out := marshal(t, inv, nil)
	r := validate.XML(out, nil)
	paths := map[string]bool{}
	for _, f := range r.Findings {
		paths[f.Path[strings.LastIndexByte(f.Path, '/')+1:]] = true
	}
	for _, p := range []string{"base:taxpayerId", "exchangeRate", "lineNetAmountHUF", "invoiceNetAmountHUF"} {
		if !paths[p] {
			t.Errorf("no finding on %s:\n%s", p, r)
		}
	}
	if !strings.Contains(string(out), "<exchangeRate></exchangeRate>") {
		t.Error("the missing exchange rate is not written empty")
	}
}

// TestMarshalPrivatePerson writes an invoice to a private person: its name
// and address are not reported, as the interface specification requires.
func TestMarshalPrivatePerson(t *testing.T) {
	inv := hungarianInvoice()
	inv.Buyer = invoice.Party{Name: "Kiss Anna", Address: invoice.Address{Line1: "Petőfi utca 3.", City: "Eger", PostCode: "3300", CountryCode: "HU"}}
	out := string(marshal(t, inv, nil))
	if !strings.Contains(out, "<customerInfo><customerVatStatus>PRIVATE_PERSON</customerVatStatus></customerInfo>") || strings.Contains(out, "Kiss Anna") {
		t.Errorf("private person written:\n%s", out)
	}
	if l := losses(t, inv); !slices.Equal(l, []string{"BT-44", "BG-8"}) {
		t.Errorf("losses = %q", l)
	}
	if r := validate.XML([]byte(out), nil); !onlyScope(r) {
		t.Errorf("written:\n%s", r)
	}
}

// TestMarshalVATCategories writes the VAT categories without national data
// as the VAT rates of Online Számla, with the exemption reason of their
// breakdown.
func TestMarshalVATCategories(t *testing.T) {
	for _, c := range []struct{ category, rate, want string }{
		{"S", "27", "<vatPercentage>0.27</vatPercentage>"},
		{"Z", "0", "<vatPercentage>0</vatPercentage>"},
		{"AE", "0", "<vatDomesticReverseCharge>true</vatDomesticReverseCharge>"},
		{"E", "0", "<vatExemption><case>TAM</case><reason>Áfa tv. 85. §</reason></vatExemption>"},
		{"K", "0", "<vatExemption><case>KBAET</case><reason>Áfa tv. 85. §</reason></vatExemption>"},
		{"G", "0", "<vatExemption><case>EAM</case><reason>Áfa tv. 85. §</reason></vatExemption>"},
		{"O", "", "<vatOutOfScope><case>ATK</case><reason>Áfa tv. 85. §</reason></vatOutOfScope>"},
	} {
		inv := hungarianInvoice()
		inv.AllowancesCharges = nil
		inv.Lines = inv.Lines[:1]
		rate := invoice.Decimal{}
		if c.rate != "" {
			rate = invoice.MustDecimal(c.rate)
		}
		inv.Lines[0].VATCategoryCode, inv.Lines[0].VATRate = c.category, rate
		inv.VATBreakdown = []invoice.VATBreakdown{{CategoryCode: c.category, Rate: rate, TaxableAmount: invoice.MustDecimal("50000"),
			TaxAmount: invoice.MustDecimal("0"), ExemptionReason: "Áfa tv. 85. §"}}
		out := string(marshal(t, inv, nil))
		if strings.Count(out, c.want) != 2 {
			t.Errorf("%s: %q not written twice:\n%s", c.category, c.want, out)
		}
		back, err := onlineszamla.Parse([]byte(out))
		if err != nil {
			t.Fatal(err)
		}
		if l := back.Lines[0]; l.VATCategoryCode != c.category || l.VATRate.String() != rate.String() {
			t.Errorf("%s: read back as %s %s", c.category, l.VATCategoryCode, l.VATRate)
		}
	}
}

// TestNotInvoiceData checks that the documents that are not invoice data of
// version 3.0 are refused.
func TestNotInvoiceData(t *testing.T) {
	for _, doc := range []string{
		`<ManageInvoiceRequest xmlns="http://schemas.nav.gov.hu/OSA/3.0/api"/>`,
		`<InvoiceData xmlns="http://schemas.nav.gov.hu/OSA/2.0/data"/>`,
		`<InvoiceData/>`,
	} {
		if inv, err := onlineszamla.Parse([]byte(doc)); inv != nil || !errors.Is(err, onlineszamla.ErrNotInvoiceData) {
			t.Errorf("Parse(%s) = %v, %v", doc, inv, err)
		}
		if invs, err := onlineszamla.ParseAll([]byte(doc)); invs != nil || !errors.Is(err, onlineszamla.ErrNotInvoiceData) {
			t.Errorf("ParseAll(%s) = %v, %v", doc, invs, err)
		}
	}
	if inv, err := onlineszamla.Parse([]byte("<InvoiceData")); inv != nil || err == nil || errors.Is(err, onlineszamla.ErrNotInvoiceData) {
		t.Errorf("Parse of malformed XML = %v, %v", inv, err)
	}
	if invs, issues := onlineszamla.ParseTree(nil); invs != nil || len(issues) != 1 {
		t.Errorf("ParseTree(nil) = %v, %v", invs, issues)
	}
	if _, err := onlineszamla.Marshal(nil, nil); err == nil {
		t.Error("Marshal(nil) succeeds")
	}
}

// TestTolerant checks that the values that cannot be read are reported
// with their location, and that the rest of the invoice is read.
func TestTolerant(t *testing.T) {
	doc := string(read(t, foreignCurrency))
	for _, r := range [][2]string{
		{"<invoiceIssueDate>2021-05-15</invoiceIssueDate>", "<invoiceIssueDate>15.05.2021</invoiceIssueDate>"},
		{"<quantity>1500.00</quantity>", "<quantity>1500,00</quantity>"},
		{"<completenessIndicator>false</completenessIndicator>", "<completenessIndicator>nem</completenessIndicator>"},
		{"<lineNumber>2</lineNumber>", "<lineNumber>-2</lineNumber>"},
	} {
		if !strings.Contains(doc, r[0]) {
			t.Fatalf("%q not found", r[0])
		}
		doc = strings.Replace(doc, r[0], r[1], 1)
	}
	doc = strings.Replace(doc, "<unitOfMeasure>KILOGRAM</unitOfMeasure>", "<unitOfMeasure>BARREL</unitOfMeasure>", 1)
	inv, err := onlineszamla.Parse([]byte(doc))
	var ie *onlineszamla.IssuesError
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
	if want := []string{"invoiceIssueDate", "completenessIndicator", "quantity", "unitOfMeasure"}; !slices.Equal(paths, want) {
		t.Errorf("issues on %q, want %q: %v", paths, want, ie)
	}
	if inv.Number != "2021/00345" || !inv.IssueDate.IsZero() || inv.Lines[0].Quantity.IsSet() || inv.Lines[1].ID != "-2" || inv.Currency != "EUR" {
		t.Errorf("invoice read: %s %s %v %q %s", inv.Number, inv.IssueDate, inv.Lines[0].Quantity, inv.Lines[1].ID, inv.Currency)
	}
	if !strings.Contains(err.Error(), "4 unreadable values, first at line") {
		t.Errorf("error %q", err)
	}
}

// TestOfficialSamples reads the examples of the NAV from the directory
// named by FX_ONLINESZAMLA (conformance/fetch.sh): every example is valid,
// reads without issue and is written back without loss into valid invoice
// data that reads back to the same invoices.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_ONLINESZAMLA")
	if dir == "" {
		t.Skip("FX_ONLINESZAMLA not set")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil || len(files) < 30 {
		t.Fatalf("%d examples in %s (%v)", len(files), dir, err)
	}
	for _, f := range files {
		roundTrip(t, filepath.Base(f), read(t, f))
	}
}

// FuzzParse checks that Parse does not panic, and that Marshal writes the
// invoices it reads into a document that reads back.
func FuzzParse(f *testing.F) {
	for _, name := range samples {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		invs, err := onlineszamla.ParseAll(data)
		var ie *onlineszamla.IssuesError
		if len(invs) == 0 {
			return
		}
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoices with error %v", err)
		}
		for _, inv := range invs {
			out, err := onlineszamla.Marshal(inv, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := onlineszamla.ParseAll(out); err != nil && !errors.As(err, &ie) {
				t.Fatalf("written document does not read back: %v\n%s", err, out)
			}
		}
	})
}
