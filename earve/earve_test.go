package earve_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/earve"
	"github.com/ritoon/zerechnung/ebinterface"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test files are written by hand, in the layout of Marshal with Indent:
// an invoice of an office furniture seller (header of the file, line with a
// discount, charge, payment reference, EN extensions of the parties, the
// VAT and the lines) and a credit note (source invoice, factor, deliver-to
// party, exempt line, allowance, attached document, direct debit). Parties
// and identifiers are fictitious; the check characters of the IBAN and
// GTIN are valid. The examples of ITL are not copied into the repository,
// as ITL states no licence for them: TestOfficialSamples reads them from
// FX_EARVE.
const (
	invoiceFile    = "testdata/invoice.xml"
	creditNoteFile = "testdata/credit-note.xml"
	germanInvoice  = "../testdata/EN16931_Einfach.cii.xml"
	ublCreditNote  = "../testdata/ubl-tc434-creditnote1.xml"
	italianInvoice = "../fatturapa/testdata/fpr12.xml"
	spanishInvoice = "../facturae/testdata/b2g.xml"
	austrianFile   = "../ebinterface/testdata/invoice.xml"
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
	inv, err := earve.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *earve.MarshalOptions) []byte {
	t.Helper()
	out, err := earve.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, invs ...*invoice.Invoice) []string {
	t.Helper()
	_, err := earve.MarshalAll(invs, &earve.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *earve.LossError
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

// onlyScope reports whether the report of an e-arve file holds only the
// warning on the scope of the checks (EA-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "EA-02"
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
		out := marshal(t, inv, &earve.MarshalOptions{Indent: true, Strict: true})
		if !bytes.Equal(out, data) {
			t.Errorf("%s: Marshal differs from the source:\n%s", name, out)
		}
		for _, opts := range []*earve.MarshalOptions{nil, {Indent: true}} {
			back, err := earve.Parse(marshal(t, inv, opts))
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
	et := inv.Estonia
	if et == nil || inv.Seller.Estonia == nil || inv.Buyer.Estonia == nil || inv.Seller.Contact == nil || len(inv.Lines) != 2 ||
		len(inv.VATBreakdown) != 1 || len(inv.AllowancesCharges) != 1 || len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 ||
		len(inv.Lines[0].AllowancesCharges) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1 := &inv.Lines[0], &inv.Lines[1]
	ac, pm, tot := &inv.AllowancesCharges[0], &inv.PaymentMeans[0], &inv.Totals
	check(t, invoiceFile, map[string]any{
		"number":             inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.Currency + " " + inv.Language,
		"process":            inv.BusinessProcess + " " + inv.SpecificationID + " " + inv.Profile.String(),
		"notes":              inv.Notes,
		"estonia":            fmt.Sprintf("%+v", *et),
		"buyer ref (BT-10)":  inv.BuyerReference,
		"order (BT-13)":      inv.PurchaseOrderReference,
		"period":             inv.InvoicingPeriod,
		"seller":             fmt.Sprintf("%s %s %v %v %v", inv.Seller.Name, inv.Seller.VATID, inv.Seller.IDs, inv.Seller.LegalRegistration, inv.Seller.ElectronicAddress),
		"seller address":     inv.Seller.Address,
		"seller contact":     *inv.Seller.Contact,
		"seller estonia":     fmt.Sprintf("%+v", *inv.Seller.Estonia),
		"buyer":              fmt.Sprintf("%s %s %v %v", inv.Buyer.Name, inv.Buyer.VATID, inv.Buyer.LegalRegistration, inv.Buyer.ElectronicAddress),
		"buyer contact":      fmt.Sprint(inv.Buyer.Contact),
		"line 0":             fmt.Sprintf("%s %s %s %s %s %s%s %s %v", l0.ID, l0.Quantity, l0.UnitCode, l0.NetPrice, l0.NetAmount, l0.VATCategoryCode, l0.VATRate, l0.Item.SellerID, l0.Item.GlobalID),
		"line 0 item":        l0.Item.Name,
		"line 0 discount":    fmt.Sprintf("%t %s %s %s %q", l0.AllowancesCharges[0].Charge, l0.AllowancesCharges[0].Amount, l0.AllowancesCharges[0].BaseAmount, l0.AllowancesCharges[0].Percentage, l0.AllowancesCharges[0].Reason),
		"line 1":             fmt.Sprintf("%s %s %s %s %q", l1.Quantity, l1.UnitCode, l1.NetPrice, l1.NetAmount, l1.Note),
		"charge":             fmt.Sprintf("%t %s %q %s %s%s", ac.Charge, ac.Amount, ac.Reason, ac.ReasonCode, ac.VATCategoryCode, ac.VATRate),
		"vat":                fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":             fmt.Sprintf("%s %s %s %s %s %s %s %s", tot.LineTotal, tot.AllowanceTotal, tot.ChargeTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.PaidAmount, tot.DuePayable),
		"means":              fmt.Sprintf("%s %s %s %s %q", pm.TypeCode, pm.PayeeIBAN, pm.PayeeBIC, pm.PayeeAccountName, pm.Information),
		"remittance (BT-83)": inv.RemittanceInformation,
		"terms":              fmt.Sprintf("%s %q", inv.PaymentTerms[0].DueDate, inv.PaymentTerms[0].Description),
		"unmodeled":          inv.Unmodeled(),
		"national":           inv.NationalData(),
	}, map[string]string{
		"number":             "2026-0042 380 2026-11-30 EUR et",
		"process":            "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0 urn:cen.eu:en16931:2017 EN 16931",
		"notes":              "[{ Täname tellimuse eest.  []}]",
		"estonia":            "{FileDate: FileID:ARVE-2026-0042 AppID:EARVE SenderID: ReceiverID: ContractID: PayeeAccountNumber: InvoiceID: BuyerRegNumber: SellerRegNumber: ServiceID: ChannelID: ChannelAddress: Factoring:false TemplateID: Presentment:false GlobalID: SellerContractID: DocumentName: FactorContractNumber: ContentText: PaymentReferenceNumber: FineRatePerDay: Payable: PaymentDescription:Arve 2026-0042 PaymentID: PayerName: PayToName: AttachmentName: Attachment:[]}",
		"buyer ref (BT-10)":  "OST-17",
		"order (BT-13)":      "TELL-881",
		"period":             "{2026-11-01 2026-11-30 }",
		"seller":             "Näidis Kaubandus OÜ EE100000001 [] {10000001 } {10000001 0191}",
		"seller address":     "{Pikk tn 1   Tallinn 10123  EE}",
		"seller contact":     "{Mari Maasikas  +372 5555 0001 arved@naidis.example}",
		"seller estonia":     "{UniqueCode: TransactionPartnerCode: DepID: ContactPersonCode: Fax: URL: CountryName:Eesti LegalAddress:<nil> Accounts:[]}",
		"buyer":              "Katse Ostja AS EE100000002 {10000002 } {10000002 0191}",
		"buyer contact":      "&{Jaan Tamm   }",
		"line 0":             "1 2 H87 120.00 216.00 S24.00 K-100 {4740000000018 0160}",
		"line 0 item":        "Kontoritool",
		"line 0 discount":    `false 24.00  10.00 "Püsikliendi allahindlus"`,
		"line 1":             `3 HUR 40.00 120.00 "Paigaldus kohapeal"`,
		"charge":             `true 10.00 "Transport" FC S24.00`,
		"vat":                "[{S 24.00 346.00 83.04   <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":             "336.00  10.00 346.00 83.04 429.04  429.04",
		"means":              `58 EE289900000000001234 NAIDEE2X Näidis Kaubandus OÜ "Pangaülekanne"`,
		"remittance (BT-83)": "20260042",
		"terms":              `2026-12-14 "Maksetähtaeg 14 päeva"`,
		"unmodeled":          "[]",
		"national":           "[EXT Estonia.FileID EXT Estonia.AppID EXT Estonia.PaymentDescription EXT Seller.Estonia.CountryName EXT Buyer.Estonia.CountryName]",
	})
}

// TestCreditNote reads the credit note: the type and the source invoice, the
// factor as payee, the exempt line and the attached document.
func TestCreditNote(t *testing.T) {
	inv := parse(t, creditNoteFile)
	et := inv.Estonia
	if et == nil || inv.Payee == nil || inv.ShipTo == nil || len(inv.Lines) != 2 || len(inv.VATBreakdown) != 2 ||
		len(inv.PrecedingInvoices) != 1 || len(inv.AdditionalDocuments) != 3 || len(inv.PaymentTerms) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1, ac := &inv.Lines[0], &inv.Lines[1], &inv.AllowancesCharges[0]
	check(t, creditNoteFile, map[string]any{
		"number":     inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + fmt.Sprint(inv.TestIndicator),
		"estonia":    fmt.Sprintf("%s|%s|%t|%s|%s", et.ServiceID, et.ChannelID, et.Presentment, et.ContentText, et.Payable),
		"tax point":  inv.TaxPointDateCode,
		"refs":       inv.ProjectReference + " " + inv.BuyerAccountingReference + " " + inv.BuyerReference,
		"preceding":  inv.PrecedingInvoices,
		"documents":  fmt.Sprintf("%s/%s/%s %s/%s %s/%s/%s/%q", inv.AdditionalDocuments[0].TypeCode, inv.AdditionalDocuments[0].ID, inv.AdditionalDocuments[0].ReferenceTypeCode, inv.AdditionalDocuments[1].TypeCode, inv.AdditionalDocuments[1].ID, inv.AdditionalDocuments[2].ID, inv.AdditionalDocuments[2].Description, inv.AdditionalDocuments[2].AttachmentFilename, inv.AdditionalDocuments[2].Attachment),
		"payee":      fmt.Sprintf("%s %v %v", inv.Payee.Name, inv.Payee.IDs, inv.Payee.LegalRegistration),
		"ship to":    fmt.Sprintf("%s %v", inv.ShipTo.Name, inv.ShipTo.Address),
		"line 0":     fmt.Sprintf("%s %s %s %s %v %s %v %v %s", l0.NetPrice, l0.GrossPrice, l0.PriceDiscount, l0.AccountingReference, l0.ObjectIdentifier, l0.OrderLineReference, l0.Item.Classifications, l0.Item.Attributes, l0.Item.OriginCountry),
		"line 1":     fmt.Sprintf("%s%s %s %q %v", l1.VATCategoryCode, l1.VATRate, l1.NetAmount, l1.Item.Description, l1.Period),
		"allowance":  fmt.Sprintf("%t %s %s %s %q %s", ac.Charge, ac.Amount, ac.BaseAmount, ac.Percentage, ac.Reason, ac.ReasonCode),
		"vat":        fmt.Sprintf("%v", inv.VATBreakdown),
		"debit":      inv.PaymentTerms[0].DirectDebitMandateID + " " + inv.CreditorReferenceID,
		"remittance": inv.RemittanceInformation,
		"unmodeled":  inv.Unmodeled(),
	}, map[string]string{
		"number":     "2026-0051 381 2026-12-02 true",
		"estonia":    "KL-4471|OPERATOR|true|Tagastatud kaup ja koolitus|",
		"tax point":  "5",
		"refs":       "PRJ-12 4106 OST-17",
		"preceding":  "[{2026-0042 2026-11-30   <nil> <nil> <nil> []}]",
		"documents":  `130/LEP-2026-7/AWQ 50/HANGE-3 AKT-51/Tagastusakt/akt.csv/"rida;kogus\nKontoritool;1\n"`,
		"payee":      "Faktooring AS [{4740000000025 0088}] {10000003 }",
		"ship to":    "Katse Ostja AS ladu {Ladu tee 5   Tartu 50106  EE}",
		"line 0":     "120.00 125.00 5.00 4106-1 {SN-88812 AUJ} 3 [{94013000 HS   []} {56101501 STI 20.0601  []}] [{Värv must  []}] EE",
		"line 1":     `E0.00 200.00 "Tööohutuse koolitus, 1 päev" {2026-11-20 2026-11-20 }`,
		"allowance":  `false 6.00 120.00 5.00 "Hüvitis" 95`,
		"vat":        "[{S 24.00 114.00 27.36   <nil> <nil> <nil> <nil> <nil> <nil> []} {E 0.00 200.00 0.00 Maksuvaba koolitusteenus VATEX-EU-132-1I <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"debit":      "88001 EE00ZZZ10000001",
		"remittance": "Kreeditarve 2026-0051",
		"unmodeled":  "[]",
	})
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL:\n%s", r)
	}
}

// TestMultiple writes the two test invoices in one file: the header comes
// from the first, the footer counts them and sums their amounts due, and
// the file reads back to the same invoices. Parse reads the first one and
// says that there are others.
func TestMultiple(t *testing.T) {
	a, b := parse(t, invoiceFile), parse(t, creditNoteFile)
	if got := losses(t, a, b); !reflect.DeepEqual(got, []string{"EXT TestIndicator"}) {
		t.Errorf("strict MarshalAll = %q", got)
	}
	b.TestIndicator = false
	out, err := earve.MarshalAll([]*invoice.Invoice{a, b}, &earve.MarshalOptions{Indent: true, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("<TotalNumberInvoices>2</TotalNumberInvoices>\n    <TotalAmount>770.40</TotalAmount>")) ||
		!bytes.Contains(out, []byte("<FileId>ARVE-2026-0042</FileId>")) {
		t.Errorf("header or footer:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	invs, err := earve.ParseAll(out)
	if err != nil || len(invs) != 2 {
		t.Fatalf("ParseAll = %d invoices, %v", len(invs), err)
	}
	if !reflect.DeepEqual(invs[0], a) {
		t.Error("the first invoice read back differs")
	}
	// The second invoice gets the header of the file.
	b.Estonia.FileID, b.Estonia.AppID, b.Estonia.FileDate = "ARVE-2026-0042", "EARVE", a.IssueDate
	if !reflect.DeepEqual(invs[1], b) {
		t.Errorf("the second invoice read back differs: %+v", invs[1].Estonia)
	}
	if again, err := earve.MarshalAll(invs, &earve.MarshalOptions{Indent: true, Strict: true}); err != nil || !bytes.Equal(again, out) {
		t.Errorf("second MarshalAll differs: %v", err)
	}
	inv, err := earve.Parse(out)
	var ie *earve.IssuesError
	if inv == nil || inv.Number != a.Number || !errors.As(err, &ie) || len(ie.Issues) != 1 ||
		err.Error() != "earve: the file holds 2 invoices; only the first is read, ParseAll reads them all" {
		t.Errorf("Parse = %v, %v", inv, err)
	}
	b.Estonia.AppID = "OTHER"
	if got := losses(t, a, b); !reflect.DeepEqual(got, []string{"EXT Estonia.AppID"}) {
		t.Errorf("strict MarshalAll with another header = %q", got)
	}
	if _, err := earve.MarshalAll(nil, nil); err == nil {
		t.Error("MarshalAll of no invoice")
	}
	if _, err := earve.Marshal(nil, nil); err == nil {
		t.Error("Marshal of nil")
	}
}

// TestRepeatedValues reads values that e-arve repeats and that give
// another value than the one Marshal derives: they go to the national block
// or stay as extensions, and are written back.
func TestRepeatedValues(t *testing.T) {
	data := string(read(t, invoiceFile))
	for _, r := range [][2]string{
		{`invoiceId="2026-0042"`, `invoiceId="A-42"`},
		{`regNumber="10000002"`, `regNumber="20000002"`},
		{"<PayerName>Katse Ostja AS</PayerName>", "<PayerName>Katse Ostja AS, raamatupidamine</PayerName>"},
		{"<PayToName>Näidis Kaubandus OÜ</PayToName>", "<PayToName>Näidis Kaubandus</PayToName>"},
		{"<DocumentName>Arve</DocumentName>", "<DocumentName>Arve-saateleht</DocumentName>"},
		{"<Payable>YES</Payable>", "<Payable>NO</Payable>"},
		{"<ItemSum>240.00</ItemSum>", "<ItemSum>241.00</ItemSum>"},
		{"<TotalAmount>429.04</TotalAmount>", "<TotalAmount>429.00</TotalAmount>"},
	} {
		if !strings.Contains(data, r[0]) {
			t.Fatalf("%q not found", r[0])
		}
		data = strings.Replace(data, r[0], r[1], 1)
	}
	inv, err := earve.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	et := inv.Estonia
	check(t, "repeated", map[string]any{
		"estonia":   fmt.Sprintf("%s|%s|%s|%s|%s|%s", et.InvoiceID, et.BuyerRegNumber, et.PayerName, et.PayToName, et.DocumentName, et.Payable),
		"ids":       inv.Number + " " + inv.Buyer.LegalRegistration.ID + " " + inv.Buyer.Name,
		"unmodeled": inv.Unmodeled(),
	}, map[string]string{
		"estonia":   "A-42|20000002|Katse Ostja AS, raamatupidamine|Näidis Kaubandus|Arve-saateleht|NO",
		"ids":       "2026-0042 10000002 Katse Ostja AS",
		"unmodeled": "[E_Invoice/Footer/TotalAmount Lines[0]: ItemSum]",
	})
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"EXT E_Invoice/Footer/TotalAmount", "EXT Lines[0]: ItemSum"}) {
		t.Errorf("strict Marshal = %q", got)
	}
	back, err := earve.Parse(marshal(t, inv, nil))
	if err != nil || !reflect.DeepEqual(back.Estonia, inv.Estonia) {
		t.Errorf("read back: %+v, %v", back.Estonia, err)
	}
}

func TestNotEArve(t *testing.T) {
	for _, data := range []string{
		string(read(t, germanInvoice)),
		strings.Replace(string(read(t, invoiceFile)), "<E_Invoice>", `<E_Invoice xmlns="urn:example">`, 1),
	} {
		inv, err := earve.Parse([]byte(data))
		if inv != nil || !errors.Is(err, earve.ErrNotEArve) {
			t.Errorf("Parse = %v, %v", inv, err)
		}
	}
	if _, err := earve.Parse([]byte("<E_Invoice")); err == nil || errors.Is(err, earve.ErrNotEArve) {
		t.Errorf("Parse of malformed XML: %v", err)
	}
	if invs, err := earve.ParseAll([]byte("<E_Invoice><Header/><Footer/></E_Invoice>")); len(invs) != 0 || err != nil {
		t.Errorf("ParseAll of a file without invoice = %v, %v", invs, err)
	}
	if inv, err := earve.Parse([]byte("<E_Invoice><Header/><Footer/></E_Invoice>")); inv != nil || err != nil {
		t.Errorf("Parse of a file without invoice = %v, %v", inv, err)
	}
}

// TestTolerant reads a file with an element that the format does not
// define, a malformed date, a malformed amount, an attachment that is not
// base64 and an unknown addCode.
func TestTolerant(t *testing.T) {
	data := string(read(t, invoiceFile))
	for _, r := range [][2]string{
		{"<InvoiceNumber>", `<x:Extra xmlns:x="urn:example" a="1">x</x:Extra><InvoiceNumber>`},
		{"<DueDate>2026-12-14<", "<DueDate>14.12.2026<"},
		{"<ItemPrice>40.00<", "<ItemPrice>40,00<"},
		{`<Addition addCode="CHR">`, `<Addition addCode="FEE">`},
		{"</InvoiceItem>", "</InvoiceItem><AttachmentFile><FileName>a.pdf</FileName><FileBase64>not base64!</FileBase64></AttachmentFile>"},
	} {
		if !strings.Contains(data, r[0]) {
			t.Fatalf("%q not found", r[0])
		}
		data = strings.Replace(data, r[0], r[1], 1)
	}
	inv, err := earve.Parse([]byte(data))
	var ie *earve.IssuesError
	if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 4 {
		t.Fatalf("Parse: %v", err)
	}
	for i, want := range []string{
		"/E_Invoice/Invoice/InvoiceInformation/DueDate",
		"/E_Invoice/Invoice/InvoiceSumGroup/Addition",
		"/E_Invoice/Invoice/InvoiceItem/InvoiceItemGroup/ItemEntry[2]/ItemDetailInfo/ItemPrice",
		"/E_Invoice/Invoice/AttachmentFile/FileBase64",
	} {
		if is := ie.Issues[i]; is.Path != want || is.Line == 0 {
			t.Errorf("issue %d = %v, want the path %s", i, is, want)
		}
	}
	if is := ie.Issues[0]; err.Error() != fmt.Sprintf("earve: %d unreadable values, first at line %d: %s: %s", len(ie.Issues), is.Line, is.Path, is.Message) {
		t.Errorf("error = %v", err)
	}
	if got := inv.Unmodeled(); len(got) != 1 || !strings.Contains(got[0], "Extra") {
		t.Errorf("Unmodeled = %q", got)
	}
	// The due date of the payment information (PayDueDate) repeats the
	// unreadable one.
	if inv.PaymentTerms[0].DueDate.String() != "2026-12-14" || inv.Lines[1].NetPrice.IsSet() || inv.Number != "2026-0042" {
		t.Errorf("due date %s, price %s, number %s", inv.PaymentTerms[0].DueDate, inv.Lines[1].NetPrice, inv.Number)
	}
	if got := losses(t, inv); len(got) != 1 || !strings.HasPrefix(got[0], "EXT ") || !strings.Contains(got[0], "Extra") {
		t.Errorf("strict Marshal: %q", got)
	}
}

// TestFromCII writes a German CII invoice: the e-arve values are derived
// from the EN 16931 fields, strict mode lists the terms that e-arve cannot
// carry, and the invoice reads back with the same totals.
func TestFromCII(t *testing.T) {
	src, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &earve.MarshalOptions{Indent: true})
	for _, s := range []string{
		`<Type type="DEB"></Type>`,
		"<DocumentName>Arve</DocumentName>",
		"<VATRegNumber>DE123456789</VATRegNumber>",
		"<CountryCode>DE</CountryCode>",
		"<VATRate>7.00</VATRate>",
		"<SellerProductId>TB100A4</SellerProductId>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got := losses(t, src); len(got) != 0 {
		t.Errorf("strict Marshal = %q", got)
	}
	inv, err := earve.Parse(out)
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

// TestFromUBLCreditNote writes a UBL credit note as a credit note (CRE).
func TestFromUBLCreditNote(t *testing.T) {
	src, err := ubl.Parse(read(t, ublCreditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &earve.MarshalOptions{Indent: true})
	if !bytes.Contains(out, []byte(`<Type type="CRE">`)) || !bytes.Contains(out, []byte("<DocumentName>Kreeditarve</DocumentName>")) {
		t.Errorf("not a credit note:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := earve.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TypeCode != "381" || inv.Number != src.Number || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) || inv.Estonia != nil {
		t.Errorf("invoice read back: %s %s %s %+v", inv.TypeCode, inv.Number, inv.Totals.GrandTotal, inv.Estonia)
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
		var terms [5][]string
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
		for i, format := range []string{"UBL", "CII", "FatturaPA", "Facturae", "ebInterface"} {
			for _, term := range want {
				if !slices.Contains(terms[i], term) {
					t.Errorf("%s: %s does not report %s as lost: %q", name, format, term, terms[i])
				}
			}
		}
	}
}

// TestForeignData writes FatturaPA, Facturae and ebInterface invoices:
// strict mode reports their national data as lost, and the files are valid.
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
	for _, inv := range []*invoice.Invoice{it, es, at} {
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

// TestOfficialSamples reads the examples of ITL (EE_einvoice_1.2.zip, in the
// directory named by FX_EARVE, see conformance/fetch.sh): every example is
// valid against the schema of version 1.2.EN, which accepts version 1.2,
// reads without issue, and Marshal writes a valid 1.2.EN file that reads
// back to the same file, losing only the data that the model does not
// carry.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_EARVE")
	if dir == "" {
		t.Skip("FX_EARVE not set")
	}
	zr, err := zip.OpenReader(filepath.Join(dir, "EE_einvoice_1.2.zip"))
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
		name := f.Name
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
			t.Errorf("%s:\n%s", name, r)
		}
		invs, err := earve.ParseAll(data)
		if err != nil || len(invs) == 0 {
			t.Errorf("%s: %d invoices, %v", name, len(invs), err)
			continue
		}
		for _, inv := range invs {
			unmodeled := inv.Unmodeled()
			for _, term := range losses(t, inv) {
				if !slices.Contains(unmodeled, strings.TrimPrefix(term, "EXT ")) {
					t.Errorf("%s: %s lost (unmodeled %q)", name, term, unmodeled)
				}
			}
		}
		out, err := earve.MarshalAll(invs, &earve.MarshalOptions{Indent: true})
		if err != nil {
			t.Fatal(err)
		}
		r := validate.XML(out, nil)
		for _, f := range r.Findings {
			// The examples give " @ " for the e-mail addresses they leave
			// blank; read as "@", it no longer matches the pattern .+@+.+
			// of the schema.
			if f.Rule == "EA-02" || f.Rule == "XSD-TYPE" && strings.HasSuffix(f.Path, "/E-mailAddress") {
				continue
			}
			t.Errorf("%s: written: %s", name, f)
		}
		back, err := earve.ParseAll(out)
		if err != nil {
			t.Errorf("%s: read back: %v", name, err)
			continue
		}
		if again, err := earve.MarshalAll(back, &earve.MarshalOptions{Indent: true}); err != nil || !bytes.Equal(again, out) {
			t.Errorf("%s: second Marshal differs (%v)", name, err)
		}
	}
	if n < 2 {
		t.Errorf("%d examples in EE_einvoice_1.2.zip", n)
	}
}

// FuzzParse checks that ParseAll does not panic, and that MarshalAll writes
// the invoices it reads into a file that reads back.
func FuzzParse(f *testing.F) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		invs, err := earve.ParseAll(data)
		if len(invs) == 0 {
			return
		}
		var ie *earve.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoices with error %v", err)
		}
		out, err := earve.MarshalAll(invs, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := earve.ParseAll(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written file does not read back: %v\n%s", err, out)
		}
	})
}
