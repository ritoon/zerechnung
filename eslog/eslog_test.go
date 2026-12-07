package eslog_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/earve"
	"github.com/ritoon/zerechnung/ebinterface"
	"github.com/ritoon/zerechnung/eslog"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test files are written by Marshal with Indent: an invoice of an
// office supplies seller (notes, references, payment terms and accounts,
// document allowance and charge, a line with a gross price, a price
// discount, an allowance and the national amounts, the fiscal data of the
// invoice, the account of the buyer) and a credit note (message reference,
// preceding invoice, payee, deliver-to party, line charge, reverse charge
// line with its exemption reason and the reverse charge VAT). Parties and
// identifiers are fictitious; the check characters of the IBANs, the VAT
// identifiers and the GTIN are valid. The examples of the documentation of
// e-SLOG 2.0 are not copied into the repository: the Chamber of Commerce
// and Industry of Slovenia does not allow their modification, and
// TestOfficialSamples reads them from FX_ESLOG.
const (
	invoiceFile    = "testdata/invoice.xml"
	creditNoteFile = "testdata/credit-note.xml"
	germanInvoice  = "../testdata/EN16931_Einfach.cii.xml"
	ublCreditNote  = "../testdata/ubl-tc434-creditnote1.xml"
	italianInvoice = "../fatturapa/testdata/fpr12.xml"
	spanishInvoice = "../facturae/testdata/b2g.xml"
	austrianFile   = "../ebinterface/testdata/invoice.xml"
	estonianFile   = "../earve/testdata/invoice.xml"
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
	inv, err := eslog.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *eslog.MarshalOptions) []byte {
	t.Helper()
	out, err := eslog.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := eslog.Marshal(inv, &eslog.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *eslog.LossError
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

// onlyScope reports whether the report of an e-SLOG file holds only the
// warning on the scope of the checks (ESLOG-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "ESLOG-02"
}

func mustUBL(t *testing.T, inv *invoice.Invoice) []byte {
	t.Helper()
	out, err := ubl.Marshal(inv, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRoundTrip reads the test files and writes them back: Marshal gives the
// same document, without loss, and reading it gives the same invoice.
func TestRoundTrip(t *testing.T) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		data := read(t, name)
		inv := parse(t, name)
		out := marshal(t, inv, &eslog.MarshalOptions{Indent: true, Strict: true})
		if !bytes.Equal(out, data) {
			t.Errorf("%s: Marshal differs from the source:\n%s", name, out)
		}
		for _, opts := range []*eslog.MarshalOptions{nil, {Indent: true}} {
			back, err := eslog.Parse(marshal(t, inv, opts))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, inv) {
				t.Errorf("%s: the invoice read back differs", name)
			}
		}
	}
}

// TestSchema checks the test files against the schema.
func TestSchema(t *testing.T) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		if r := validate.XML(read(t, name), nil); !onlyScope(r) {
			t.Errorf("%s:\n%s", name, r)
		}
	}
}

func TestParseInvoice(t *testing.T) {
	inv := parse(t, invoiceFile)
	sl := inv.Slovenia
	if sl == nil || inv.Seller.Contact == nil || inv.Buyer.Contact == nil || len(inv.Lines) != 3 || len(inv.VATBreakdown) != 2 ||
		len(inv.AllowancesCharges) != 2 || len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 ||
		len(inv.Lines[0].AllowancesCharges) != 1 || inv.Lines[0].Slovenia == nil {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1, l2 := &inv.Lines[0], &inv.Lines[1], &inv.Lines[2]
	pm, tot := &inv.PaymentMeans[0], &inv.Totals
	check(t, invoiceFile, map[string]any{
		"number":         inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.Currency + " " + inv.DeliveryDate.String(),
		"process":        inv.BusinessProcess + "|" + inv.SpecificationID + "|" + inv.Profile.String(),
		"notes":          inv.Notes,
		"slovenia":       fmt.Sprintf("%+v", *sl),
		"references":     inv.BuyerReference + " " + inv.ProjectReference + " " + inv.ContractReference + " " + inv.PurchaseOrderReference,
		"seller":         fmt.Sprintf("%s|%s|%v|%v|%v|%s|%s", inv.Seller.Name, inv.Seller.TradingName, inv.Seller.IDs, inv.Seller.LegalRegistration, inv.Seller.ElectronicAddress, inv.Seller.VATID, inv.Seller.TaxRegistrationID),
		"seller text":    inv.Seller.Description,
		"seller address": inv.Seller.Address,
		"seller contact": *inv.Seller.Contact,
		"buyer":          fmt.Sprintf("%s|%v|%v|%s", inv.Buyer.Name, inv.Buyer.LegalRegistration, inv.Buyer.ElectronicAddress, inv.Buyer.VATID),
		"buyer address":  inv.Buyer.Address,
		"buyer contact":  *inv.Buyer.Contact,
		"line 0":         fmt.Sprintf("%s %s %s %s %s %s %s %s%s %s %v %s", l0.ID, l0.Quantity, l0.UnitCode, l0.GrossPrice, l0.PriceDiscount, l0.NetPrice, l0.NetAmount, l0.VATCategoryCode, l0.VATRate, l0.Item.SellerID, l0.Item.GlobalID, l0.OrderLineReference),
		"line 0 item":    fmt.Sprintf("%s|%q|%v|%v|%s", l0.Item.Name, l0.Note, l0.Item.Classifications, l0.Item.Attributes, l0.Item.OriginCountry),
		"line 0 ac":      fmt.Sprintf("%t %s %s %s %q %s", l0.AllowancesCharges[0].Charge, l0.AllowancesCharges[0].Amount, l0.AllowancesCharges[0].BaseAmount, l0.AllowancesCharges[0].Percentage, l0.AllowancesCharges[0].Reason, l0.AllowancesCharges[0].ReasonCode),
		"line 0 si":      fmt.Sprintf("%+v", *l0.Slovenia),
		"line 1":         fmt.Sprintf("%s %s %s %s %s", l1.Item.SellerID, l1.Item.BuyerID, l1.NetPrice, l1.NetAmount, l1.AccountingReference),
		"line 2":         fmt.Sprintf("%s|%s|%s%s", l2.Item.Name, l2.Item.Description, l2.VATCategoryCode, l2.VATRate),
		"charges":        fmt.Sprintf("%v", inv.AllowancesCharges),
		"vat":            fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":         fmt.Sprintf("%s %s %s %s %s %s %s %s", tot.LineTotal, tot.AllowanceTotal, tot.ChargeTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.PaidAmount, tot.DuePayable),
		"means":          fmt.Sprintf("%s %s %s %s %q", pm.TypeCode, pm.PayeeIBAN, pm.PayeeBIC, pm.PayeeAccountName, pm.Information),
		"remittance":     inv.RemittanceInformation,
		"terms":          fmt.Sprintf("%s %q", inv.PaymentTerms[0].DueDate, inv.PaymentTerms[0].Description),
		"unmodeled":      inv.Unmodeled(),
		"national":       inv.NationalData(),
	}, map[string]string{
		"number":         "2026-0142 380 2026-11-20 EUR 2026-11-18",
		"process":        "|urn:cen.eu:en16931:2017|EN 16931",
		"notes":          "[{ Hvala za nakup.  []} {AAI Blago ostane last prodajalca do plačila.  []}]",
		"slovenia":       "{MessageReference: ReceivingIBAN:SI34029220012345678 ReceivingAccountName:Trgovina Novak d.o.o. ReceivingBIC: BuyerTaxNumber:76543218 IssueDateTime:2026-11-20T10:15:00 Operator:BLAGAJNA2 EOR:a1b2c3d4-0000-4000-8000-000000000142 ZOI:0123456789abcdef0123456789abcdef FiscalCode:123456789012345678901234567890123456789012345678901234567890 PaymentMethod:0 PaymentPurpose:GDSV ReverseCharges:[]}",
		"references":     "OE-17 PRJ-ADRIA POG-12/2026 NAR-2026-889",
		"seller":         "Pisarniška oprema Kranjc d.o.o.|Kranjc Oprema|[{3830006543211 0088}]|{1234567000 }|{SI12345679 9949}|SI12345679|12345679",
		"seller text":    "Družba je vpisana v sodni register Okrožnega sodišča v Ljubljani.",
		"seller address": "{Dunajska cesta 101   Ljubljana 1000  SI}",
		"seller contact": "{Maja Kranjc  +386 1 234 56 78 maja.kranjc@kranjc-oprema.example}",
		"buyer":          "Trgovina Novak d.o.o.|{7654321000 }|{SI76543218 9949}|SI76543218",
		"buyer address":  "{Partizanska cesta 5 2. nadstropje  Maribor 2000  SI}",
		"buyer contact":  "{Peter Novak   peter.novak@trgovina-novak.example}",
		"line 0":         "1 4 C62 210.00 21.00 189.00 680.40 S22 STOL-ERGO {3830001234565 0160} 3",
		"line 0 item":    `Pisarniški stol ERGO|"Barva: antracit"|[{56112102 TST   []}]|[{Barva antracit  []}]|SI`,
		"line 0 ac":      `false 75.60 756.00 10 "Količinski popust" 95`,
		"line 0 si":      "{AmountWithVAT:830.09 VATTaxableAmount:680.40 VATAmount:149.69}",
		"line 1":         "TON-26A NOV-4471 64.50 645.00 4060",
		"line 2":         "Strokovna knjiga Pisarniška organizacija|Mehka vezava, 240 strani|S5",
		"charges":        "[{false 20.00   Popust za zvestobo 95 S 22 <nil> <nil> <nil> []} {true 25.00   Dostava FC S 22 <nil> <nil> <nil> []}]",
		"vat":            "[{S 22 1330.40 292.69   <nil> <nil> <nil> <nil> <nil> <nil> []} {S 5 57.00 2.85   <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":         "1382.40 20.00 25.00 1387.40 295.54 1682.94  1682.94",
		"means":          `58 SI56051008010486080 ZRCHSI2X Pisarniška oprema Kranjc d.o.o. "Plačilo na transakcijski račun"`,
		"remittance":     "SI12 2026-0142",
		"terms":          `2026-12-20 "Plačilo v 30 dneh od izdaje računa."`,
		"unmodeled":      "[]",
		"national":       "[EXT Slovenia.ReceivingIBAN EXT Slovenia.ReceivingAccountName EXT Slovenia.BuyerTaxNumber EXT Slovenia.IssueDateTime EXT Slovenia.Operator EXT Slovenia.EOR EXT Slovenia.ZOI EXT Slovenia.FiscalCode EXT Slovenia.PaymentMethod EXT Slovenia.PaymentPurpose EXT Lines[0].Slovenia.AmountWithVAT EXT Lines[0].Slovenia.VATTaxableAmount EXT Lines[0].Slovenia.VATAmount]",
	})
	for _, out := range [][]byte{mustUBL(t, inv)} {
		if r := validate.XML(out, nil); !r.Valid() {
			t.Errorf("UBL:\n%s", r)
		}
	}
}

// TestCreditNote reads the credit note: the reference of the message, the
// preceding invoice, the payee, the deliver-to party, the reverse charge
// line, whose exemption reason goes to the VAT breakdown of category AE,
// and the reverse charge VAT.
func TestCreditNote(t *testing.T) {
	inv := parse(t, creditNoteFile)
	sl := inv.Slovenia
	if sl == nil || inv.Payee == nil || inv.ShipTo == nil || len(inv.Lines) != 2 || len(inv.VATBreakdown) != 2 ||
		len(inv.PrecedingInvoices) != 1 || len(inv.PaymentTerms) != 1 || len(inv.Lines[0].AllowancesCharges) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1 := &inv.Lines[0], &inv.Lines[1]
	check(t, creditNoteFile, map[string]any{
		"number":     inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.BusinessProcess,
		"slovenia":   fmt.Sprintf("%s|%s|%s|%v", sl.MessageReference, sl.BuyerTaxNumber, sl.PaymentMethod, sl.ReverseCharges),
		"preceding":  inv.PrecedingInvoices,
		"payee":      fmt.Sprintf("%s %v", inv.Payee.Name, inv.Payee.IDs),
		"ship to":    fmt.Sprintf("%s %v", inv.ShipTo.Name, inv.ShipTo.Address),
		"buyer":      fmt.Sprintf("%s %v %v", inv.Buyer.Name, inv.Buyer.Contact, inv.Buyer.LegalRegistration),
		"line 0":     fmt.Sprintf("%s %s %s %v", l0.Quantity, l0.NetPrice, l0.NetAmount, l0.AllowancesCharges),
		"line 1":     fmt.Sprintf("%s %s %s%s %s %q %v", l1.Quantity, l1.UnitCode, l1.VATCategoryCode, l1.VATRate, l1.NetAmount, l1.Note, l1.Period),
		"vat":        fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":     fmt.Sprintf("%s %s %s", inv.Totals.TaxBasisTotal, inv.Totals.TaxTotal, inv.Totals.DuePayable),
		"means":      fmt.Sprintf("%v", inv.PaymentMeans),
		"terms":      inv.PaymentTerms[0].Description,
		"remittance": inv.RemittanceInformation,
		"unmodeled":  inv.Unmodeled(),
	}, map[string]string{
		"number":     "2026-D007 381 2026-11-28 P9",
		"slovenia":   "DOBROPIS7|36925810|3|[{22 560.00 123.20}]",
		"preceding":  "[{2026-0098 2026-10-15   <nil> <nil> <nil> []}]",
		"payee":      "Faktoring Slovenija d.o.o. [{3830006543211 0088}]",
		"ship to":    "Gradbišče Kranj - Planina {Ulica Gorenjskega odreda 2   Kranj 4000  SI}",
		"buyer":      "Nepremičnine Horvat d.o.o. <nil> { }",
		"line 0":     "120 2.35 294.00 [{true 12.00   Embalaža ABL   <nil> <nil> <nil> []}]",
		"line 1":     `16 HUR AE0 560.00 "Gradbene storitve po 76.a členu ZDDV-1" {2026-10-01 2026-10-15 }`,
		"vat":        "[{S 22 294.00 64.68   <nil> <nil> <nil> <nil> <nil> <nil> []} {AE 0 560.00 0.00 Obrnjena davčna obveznost po 76.a členu ZDDV-1 VATEX-EU-AE <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":     "854.00 64.68 918.68",
		"means":      "[{ 30  SI82061000000123456         <nil> <nil> <nil> <nil> <nil> []}]",
		"terms":      "Znesek bomo vrnili v 8 dneh.",
		"remittance": "SI00 2026-D007",
		"unmodeled":  "[]",
	})
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL:\n%s", r)
	}
}

func TestNotESLOG(t *testing.T) {
	for _, data := range []string{
		string(read(t, germanInvoice)),
		strings.Replace(string(read(t, invoiceFile)), `xmlns="urn:eslog:2.00"`, `xmlns="urn:example"`, 1),
	} {
		inv, err := eslog.Parse([]byte(data))
		if inv != nil || !errors.Is(err, eslog.ErrNotESLOG) {
			t.Errorf("Parse = %v, %v", inv, err)
		}
	}
	if _, err := eslog.Parse([]byte("<Invoice")); err == nil || errors.Is(err, eslog.ErrNotESLOG) {
		t.Errorf("Parse of malformed XML: %v", err)
	}
	if inv, issues := eslog.ParseTree(nil); inv != nil || len(issues) != 1 || issues[0].String() != eslog.ErrNotESLOG.Error() {
		t.Errorf("ParseTree(nil) = %v, %v", inv, issues)
	}
	if eslog.IsESLOG(nil) {
		t.Error("IsESLOG(nil)")
	}
	// An invoice without message is empty.
	inv, err := eslog.Parse([]byte(`<Invoice xmlns="urn:eslog:2.00"/>`))
	if err != nil || inv.Number != "" || len(inv.Unmodeled()) != 0 {
		t.Errorf("Parse of an empty invoice = %+v, %v", inv, err)
	}
	if _, err := eslog.Marshal(nil, nil); err == nil {
		t.Error("Marshal of nil")
	}
}

// TestTolerant reads a file with an element that the format does not
// define, a malformed date, a malformed amount, a malformed quantity and a
// date whose qualifier the package does not know.
func TestTolerant(t *testing.T) {
	data := edit(t, read(t, invoiceFile),
		"<S_BGM>", `<x:Extra xmlns:x="urn:example" a="1">x</x:Extra><S_BGM>`,
		"<D_2380>2026-12-20</D_2380>", "<D_2380>20.12.2026</D_2380>",
		"<D_5118>64.50</D_5118>", "<D_5118>64,50</D_5118>",
		"<D_6060>10</D_6060>", "<D_6060>ten</D_6060>",
		"<D_2005>35</D_2005>", "<D_2005>999</D_2005>",
	)
	inv, err := eslog.Parse(data)
	var ie *eslog.IssuesError
	if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 3 {
		t.Fatalf("Parse: %v", err)
	}
	for i, want := range []string{
		"/Invoice/M_INVOIC/G_SG8/S_DTM/C_C507/D_2380",
		"/Invoice/M_INVOIC/G_SG26[2]/S_QTY/C_C186/D_6060",
		"/Invoice/M_INVOIC/G_SG26[2]/G_SG29/S_PRI/C_C509/D_5118",
	} {
		if is := ie.Issues[i]; is.Path != want || is.Line == 0 {
			t.Errorf("issue %d = %v, want the path %s", i, is, want)
		}
	}
	if is := ie.Issues[0]; err.Error() != fmt.Sprintf("eslog: %d unreadable values, first at line %d: %s: %s", len(ie.Issues), is.Line, is.Path, is.Message) {
		t.Errorf("error = %v", err)
	}
	if got := inv.Unmodeled(); len(got) != 2 || !strings.Contains(got[0], "Extra") || got[1] != "M_INVOIC/S_DTM" {
		t.Errorf("Unmodeled = %q", got)
	}
	if !inv.PaymentTerms[0].DueDate.IsZero() || inv.Lines[1].NetPrice.IsSet() || inv.Lines[1].Quantity.IsSet() || !inv.DeliveryDate.IsZero() ||
		inv.Number != "2026-0142" {
		t.Errorf("due date %s, price %s, delivery %s", inv.PaymentTerms[0].DueDate, inv.Lines[1].NetPrice, inv.DeliveryDate)
	}
	got := losses(t, inv)
	if len(got) != 2 || !strings.Contains(got[0], "Extra") || got[1] != "EXT M_INVOIC/S_DTM" {
		t.Errorf("strict Marshal: %q", got)
	}
	// One unreadable value.
	_, err = eslog.Parse(edit(t, read(t, invoiceFile), "<D_2380>2026-12-20</D_2380>", "<D_2380>x</D_2380>"))
	if !errors.As(err, &ie) || len(ie.Issues) != 1 || err.Error() != "eslog: unreadable value at "+ie.Issues[0].String() {
		t.Errorf("Parse with one issue: %v", err)
	}
}

// TestKept reads values that the model carries but that e-SLOG gives
// another way, or twice: they are kept as extensions and reported lost.
func TestKept(t *testing.T) {
	data := edit(t, read(t, invoiceFile),
		// A second contract reference.
		"<G_SG1>", "<G_SG1><S_RFF><C_C506><D_1153>CT</D_1153><D_1154>POG-13</D_1154></C_C506></S_RFF></G_SG1><G_SG1>",
		// A remittance information in the free texts that differs from the
		// payment reference.
		"<D_4451>AAT</D_4451>", "<D_4451>PMD</D_4451><C_C108><D_4440>Sklic 99</D_4440></C_C108></S_FTX><S_FTX><D_4451>AAT</D_4451>",
		// An unused element of a segment that is read.
		"<D_1004>2026-0142</D_1004>", "<D_1004>2026-0142</D_1004><D_1373>9</D_1373>",
		// A message reference other than the invoice number.
		"<D_0062>2026-0142</D_0062>", "<D_0062>MSG1</D_0062>",
	)
	inv, err := eslog.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"M_INVOIC/S_BGM/C_C106/D_1373", "M_INVOIC/S_FTX", "M_INVOIC/G_SG1"}
	if got := inv.Unmodeled(); !reflect.DeepEqual(got, want) || inv.ContractReference != "POG-13" || inv.RemittanceInformation != "SI12 2026-0142" ||
		inv.Slovenia.MessageReference != "MSG1" {
		t.Errorf("Unmodeled = %q, contract %s, remittance %s, message %s", got, inv.ContractReference, inv.RemittanceInformation, inv.Slovenia.MessageReference)
	}
	if got := losses(t, inv); len(got) != 3 {
		t.Errorf("strict Marshal = %q", got)
	}
	back, err := eslog.Parse(marshal(t, inv, nil))
	if err != nil || back.Slovenia.MessageReference != "MSG1" || len(back.Unmodeled()) != 0 {
		t.Errorf("read back: %v, %v", back.Unmodeled(), err)
	}
}

// TestChoices writes the values that e-SLOG carries another way than
// EN 16931, and reads them back.
func TestChoices(t *testing.T) {
	inv := parse(t, invoiceFile)
	long := strings.Repeat("Dolgo besedilo. ", 40) + "Konec." // 646 characters, cut after a space
	inv.Notes = []invoice.Note{
		{SubjectCode: "AAB", Content: "Rezerviran predmet"},
		{Content: "Prva vrstica\nDruga vrstica"},
		{SubjectCode: "ABC", Content: long},
	}
	inv.RemittanceInformation = strings.Repeat("R", 71)
	inv.AdditionalDocuments = []invoice.AdditionalDocument{{ID: "OBJ-1", TypeCode: "130"}, {ID: "RAZ-7", TypeCode: "50"}}
	inv.Seller.LegalRegistration.Scheme = "0199"
	inv.Buyer.LegalRegistration.Scheme = "XX"
	inv.Lines[1].ObjectIdentifier = invoice.Identifier{ID: "SN-1"}
	inv.Lines[2].ObjectIdentifier = invoice.Identifier{ID: "SN-2", Scheme: "AWQ"}
	inv.PaymentMeans = append(inv.PaymentMeans, invoice.PaymentMeans{PayeeIBAN: "SI56191000000123438"})
	out := marshal(t, inv, &eslog.MarshalOptions{Indent: true})
	for _, s := range []string{
		"<D_4451>GEN</D_4451>\n      <C_C108>\n        <D_4440>Rezerviran predmet</D_4440>",
		"<D_4440>Prva vrstica</D_4440>\n        <D_4440_2>Druga vrstica</D_4440_2>",
		"<D_4451>ABC</D_4451>",
		"<D_4451>PMD</D_4451>",
		"<D_1153>ATS</D_1153>\n          <D_1154>OBJ-1</D_1154>",
		"<D_1153>GC</D_1153>\n          <D_1154>RAZ-7</D_1154>",
		"<D_1153>0199</D_1153>\n            <D_1154>1234567000</D_1154>",
		"<D_1153>GN</D_1153>\n            <D_1154>7654321000</D_1154>",
		"<D_1153>AVE</D_1153>\n            <D_1154>SN-1</D_1154>",
		"<D_3194>SI56191000000123438</D_3194>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written", s)
		}
	}
	if bytes.Contains(out, []byte("<D_1153>PQ</D_1153>")) {
		t.Error("PQ written for a remittance information of 71 characters")
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-21", "BT-47-1", "BT-128-1"}) {
		t.Errorf("strict Marshal = %q", got)
	}
	back, err := eslog.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "choices", map[string]any{
		"notes":      fmt.Sprintf("%q", back.Notes[:2]),
		"long note":  back.Notes[2].SubjectCode + " " + fmt.Sprint(back.Notes[2].Content == long),
		"remittance": back.RemittanceInformation == inv.RemittanceInformation,
		"documents":  back.AdditionalDocuments,
		"legal":      fmt.Sprint(back.Seller.LegalRegistration, back.Buyer.LegalRegistration),
		"objects":    fmt.Sprint(back.Lines[1].ObjectIdentifier, back.Lines[2].ObjectIdentifier),
		"means":      fmt.Sprintf("%s %s %s", back.PaymentMeans[1].TypeCode, back.PaymentMeans[1].PayeeIBAN, back.PaymentMeans[1].Information),
		"unmodeled":  back.Unmodeled(),
	}, map[string]string{
		"notes":      `[{"" "Rezerviran predmet" "" []} {"" "Prva vrstica\nDruga vrstica" "" []}]`,
		"long note":  "ABC true",
		"remittance": "true",
		"documents":  "[{OBJ-1 130   []     <nil> <nil> <nil> []} {RAZ-7 50   []     <nil> <nil> <nil> []}]",
		"legal":      "{1234567000 0199} {7654321000 }",
		"objects":    "{SN-1 } {SN-2 }",
		"means":      "58 SI56191000000123438 ",
		"unmodeled":  "[]",
	})
}

// TestTextLimits writes texts longer than e-SLOG carries: a note of more
// than five lines of 512 characters, a name of more than 512 characters and
// a line note that is cut.
func TestTextLimits(t *testing.T) {
	inv := parse(t, invoiceFile)
	inv.Notes = []invoice.Note{{Content: strings.Repeat("x", 6*512)}}
	inv.Lines[2].Item.Name = strings.Repeat("ž", 600)
	got := losses(t, inv)
	if !reflect.DeepEqual(got, []string{"BT-22", "BT-153"}) {
		t.Errorf("strict Marshal = %q", got)
	}
	out := marshal(t, inv, nil)
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	back, err := eslog.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(back.Notes[0].Content); n != 5*512 {
		t.Errorf("note of %d characters", n)
	}
	if n := len([]rune(back.Lines[2].Item.Name)); n != 512 {
		t.Errorf("name of %d characters", n)
	}
	// A line of 512 characters reads back joined to the next one.
	inv = parse(t, invoiceFile)
	inv.Notes = []invoice.Note{{Content: strings.Repeat("y", 512) + "\nnaslednja vrstica"}}
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-22"}) {
		t.Errorf("strict Marshal of a line of 512 characters = %q", got)
	}
	back, err = eslog.Parse(marshal(t, inv, nil))
	if err != nil || back.Notes[0].Content != strings.Repeat("y", 512)+"naslednja vrstica" {
		t.Errorf("read back: %q, %v", back.Notes[0].Content, err)
	}
}

// TestFromCII writes a German CII invoice: strict mode lists the terms that
// e-SLOG cannot carry (the subject REG of a note, which e-SLOG keeps for the
// additional legal information of the seller, the sixth line of that note
// and the second identifier of the seller), and the invoice reads back with
// the same totals.
func TestFromCII(t *testing.T) {
	src, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &eslog.MarshalOptions{Indent: true})
	for _, s := range []string{
		"<D_1001>380</D_1001>",
		"<D_1154>DE123456789</D_1154>",
		"<D_3207>DE</D_3207>",
		"<D_5278>7.00</D_5278>",
		"<D_7140>TB100A4</D_7140>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got := losses(t, src); !reflect.DeepEqual(got, []string{"BT-21", "BT-22", "BT-29"}) {
		t.Errorf("strict Marshal = %q", got)
	}
	inv, err := eslog.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != src.Number || inv.Seller.VATID != src.Seller.VATID || len(inv.Lines) != len(src.Lines) ||
		!inv.Totals.TaxBasisTotal.Equal(src.Totals.TaxBasisTotal) || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) ||
		!inv.Totals.DuePayable.Equal(src.Totals.DuePayable) || len(inv.Unmodeled()) != 0 {
		t.Errorf("invoice read back: %+v", inv)
	}
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL written back:\n%s", r)
	}
}

// TestFromUBLCreditNote writes a UBL credit note of Peppol BIS: its
// business process (BT-23) is longer than the 17 characters of D_4441.
func TestFromUBLCreditNote(t *testing.T) {
	src, err := ubl.Parse(read(t, ublCreditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &eslog.MarshalOptions{Indent: true})
	if !bytes.Contains(out, []byte("<D_1001>381</D_1001>")) {
		t.Errorf("not a credit note:\n%s", out)
	}
	if got := losses(t, src); !slices.Contains(got, "BT-23") {
		t.Errorf("strict Marshal = %q", got)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := eslog.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TypeCode != "381" || inv.Number != src.Number || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) || inv.Slovenia != nil {
		t.Errorf("invoice read back: %s %s %s %+v", inv.TypeCode, inv.Number, inv.Totals.GrandTotal, inv.Slovenia)
	}
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL written back:\n%s", r)
	}
}

// TestNationalData writes the test files in UBL, CII and the other national
// formats: the UBL and CII documents are valid against EN 16931, and strict
// mode reports the national data as lost.
func TestNationalData(t *testing.T) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		inv := parse(t, name)
		want := inv.NationalData()
		if len(want) == 0 {
			t.Fatalf("%s: no national data", name)
		}
		if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
			t.Errorf("%s: UBL:\n%s", name, r)
		}
		out, err := cii.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r := validate.XML(out, nil); !r.Valid() {
			t.Errorf("%s: CII:\n%s", name, r)
		}
		var terms [6][]string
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
		_, err = ebinterface.Marshal(inv, &ebinterface.MarshalOptions{Strict: true})
		var ee *ebinterface.LossError
		if errors.As(err, &ee) {
			terms[4] = ee.Terms
		}
		_, err = earve.Marshal(inv, &earve.MarshalOptions{Strict: true})
		var ae *earve.LossError
		if errors.As(err, &ae) {
			terms[5] = ae.Terms
		}
		for i, format := range []string{"UBL", "CII", "FatturaPA", "Facturae", "ebInterface", "e-arve"} {
			for _, term := range want {
				if !slices.Contains(terms[i], term) {
					t.Errorf("%s: %s does not report %s as lost: %q", name, format, term, terms[i])
				}
			}
		}
	}
}

// TestForeignData writes FatturaPA, Facturae, ebInterface and e-arve
// invoices: strict mode reports their national data as lost, and the files
// are valid.
func TestForeignData(t *testing.T) {
	it, err := fatturapa.Parse(read(t, italianInvoice))
	if err != nil {
		t.Fatal(err)
	}
	es, err := facturae.Parse(read(t, spanishInvoice))
	if err != nil {
		t.Fatal(err)
	}
	at, err := ebinterface.Parse(read(t, austrianFile))
	if err != nil {
		t.Fatal(err)
	}
	ee, err := earve.Parse(read(t, estonianFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range []*invoice.Invoice{it, es, at, ee} {
		national := inv.NationalData()
		if len(national) == 0 {
			t.Fatal("no national data")
		}
		got := losses(t, inv)
		for _, term := range national {
			if !slices.Contains(got, term) {
				t.Errorf("%s: %s not reported as lost: %q", inv.Number, term, got)
			}
		}
		if r := validate.XML(marshal(t, inv, nil), nil); !onlyScope(r) {
			t.Errorf("%s:\n%s", inv.Number, r)
		}
	}
}

// TestOfficialSamples reads the examples of the documentation of e-SLOG 2.0
// (e-SLOG-2.0-08-2020-EN.zip, named by FX_ESLOG, see conformance/fetch.sh):
// every example is valid against the schema, reads without issue, keeping
// as extensions only what the model does not carry, and Marshal writes a
// valid file that reads back to the same invoice.
func TestOfficialSamples(t *testing.T) {
	name := os.Getenv("FX_ESLOG")
	if name == "" {
		t.Skip("FX_ESLOG not set")
	}
	zr, err := zip.OpenReader(name)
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
		if r := validate.XML(data, nil); !onlyScope(r) {
			t.Errorf("%s:\n%s", f.Name, r)
		}
		inv, err := eslog.Parse(data)
		if err != nil {
			t.Errorf("%s: %v", f.Name, err)
			continue
		}
		unmodeled := inv.Unmodeled()
		if len(unmodeled) > 2 {
			t.Errorf("%s: unmodeled %q", f.Name, unmodeled)
		}
		for _, term := range losses(t, inv) {
			if !slices.Contains(unmodeled, strings.TrimPrefix(term, "EXT ")) {
				t.Errorf("%s: %s lost (unmodeled %q)", f.Name, term, unmodeled)
			}
		}
		out := marshal(t, inv, &eslog.MarshalOptions{Indent: true})
		if r := validate.XML(out, nil); !onlyScope(r) {
			t.Errorf("%s: written:\n%s", f.Name, r)
		}
		back, err := eslog.Parse(out)
		if err != nil {
			t.Errorf("%s: read back: %v", f.Name, err)
			continue
		}
		if again := marshal(t, back, &eslog.MarshalOptions{Indent: true}); !bytes.Equal(again, out) {
			t.Errorf("%s: second Marshal differs", f.Name)
		}
		// The examples give both the value added tax point date (DTM 131)
		// and its code (DTM 35 without date), and a full card number:
		// written in UBL, they break BR-CO-03 and BR-51.
		for _, f2 := range validate.XML(mustUBL(t, inv), nil).Findings {
			if f2.Rule != "BR-CO-03" && f2.Rule != "BR-51" {
				t.Errorf("%s: UBL: %s", f.Name, f2)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d examples in %s", n, name)
	}
}

// FuzzParse checks that Parse does not panic, and that Marshal writes the
// invoice it reads into a file that reads back.
func FuzzParse(f *testing.F) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := eslog.Parse(data)
		if inv == nil {
			return
		}
		var ie *eslog.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := eslog.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := eslog.Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written file does not read back: %v\n%s", err, out)
		}
	})
}
