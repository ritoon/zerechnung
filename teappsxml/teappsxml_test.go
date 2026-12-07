package teappsxml_test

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
	"github.com/ritoon/zerechnung/earve"
	"github.com/ritoon/zerechnung/finvoice"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/teappsxml"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test documents are written by hand, in ISO-8859-1 as the schema
// requires, in the layout of Marshal with Indent: the invoice of a software
// company of the Finvoice tests of package finvoice (seller account,
// discount on a line, ISO creditor reference), and the credit note of one
// of its lines (type 01, negative amounts, original invoices, period,
// deliver-to party, payee, charge, rounding, batch time). Parties,
// identifiers and accounts are fictitious; their check characters are
// valid. The schema of Tieto states no licence: neither it nor the examples
// of its guide are copied into the repository.
const (
	invoiceFile    = "testdata/invoice.xml"
	creditNoteFile = "testdata/credit-note.xml"
	finvoiceFile   = "../finvoice/testdata/invoice.xml"
	germanInvoice  = "../testdata/EN16931_Einfach.cii.xml"
	ublCreditNote  = "../testdata/ubl-tc434-creditnote1.xml"
	eArveFile      = "../earve/testdata/invoice.xml"
)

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
	inv, err := teappsxml.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *teappsxml.MarshalOptions) []byte {
	t.Helper()
	out, err := teappsxml.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict MarshalAll reports as lost.
func losses(t *testing.T, invs ...*invoice.Invoice) []string {
	t.Helper()
	_, err := teappsxml.MarshalAll(invs, &teappsxml.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *teappsxml.LossError
	if !errors.As(err, &le) {
		t.Fatalf("strict Marshal: %v", err)
	}
	if !strings.HasPrefix(le.Error(), fmt.Sprintf("teappsxml: TEAPPSXML cannot carry %d business terms: ", len(le.Terms))) {
		t.Errorf("error = %v", le)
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

// onlyScope reports whether the report of a TEAPPSXML document holds only
// the warning on the scope of the checks (TX-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "TX-02"
}

// TestRoundTrip reads the invoice and the credit note and writes them back:
// Marshal gives the same document, without loss, and reading it gives the
// same invoice.
func TestRoundTrip(t *testing.T) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		data := read(t, name)
		inv := parse(t, name)
		out := marshal(t, inv, &teappsxml.MarshalOptions{Indent: true, Strict: true})
		if !bytes.Equal(out, data) {
			t.Errorf("%s: Marshal differs from the source:\n%s", name, out)
		}
		for _, opts := range []*teappsxml.MarshalOptions{nil, {Indent: true}} {
			back, err := teappsxml.Parse(marshal(t, inv, opts))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, inv) {
				t.Errorf("%s: the invoice read back differs", name)
			}
		}
	}
}

// TestSchema checks the test documents against the schema.
func TestSchema(t *testing.T) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		r := validate.XML(read(t, name), nil)
		if !onlyScope(r) || !strings.Contains(r.Findings[0].Message, "TEAPPSXML 3.0 ") {
			t.Errorf("%s:\n%s", name, r)
		}
	}
}

// TestParseInvoice reads the invoice, whose EN 16931 data are those of the
// Finvoice invoice of package finvoice.
func TestParseInvoice(t *testing.T) {
	inv := parse(t, invoiceFile)
	fi := inv.Finland
	if fi == nil || fi.Message == nil || inv.Seller.Contact == nil || inv.Buyer.Contact == nil || len(inv.Lines) != 2 ||
		len(inv.VATBreakdown) != 1 || len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 || len(inv.Lines[1].AllowancesCharges) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1, pm, tot := &inv.Lines[0], &inv.Lines[1], &inv.PaymentMeans[0], &inv.Totals
	d := &l1.AllowancesCharges[0]
	check(t, invoiceFile, map[string]any{
		"number":             inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.Currency + " " + inv.Profile.String(),
		"process":            inv.BusinessProcess + " " + inv.SpecificationID,
		"finland":            fmt.Sprintf("%q %q %+v %v", fi.InvoiceTypeCode, fi.InvoiceTypeText, *fi.Message, fi.TEAPPSXML),
		"seller":             fmt.Sprintf("%s %s %v %v", inv.Seller.Name, inv.Seller.VATID, inv.Seller.LegalRegistration, inv.Seller.ElectronicAddress),
		"seller address":     inv.Seller.Address,
		"seller contact":     *inv.Seller.Contact,
		"buyer":              fmt.Sprintf("%s %s %v %v %v", inv.Buyer.Name, inv.Buyer.VATID, inv.Buyer.LegalRegistration, inv.Buyer.ElectronicAddress, inv.Buyer.Address),
		"buyer contact":      inv.Buyer.Contact.PersonName,
		"references":         inv.PurchaseOrderReference + " " + inv.ContractReference + " " + inv.BuyerReference,
		"delivery (BT-72)":   inv.DeliveryDate,
		"notes":              inv.Notes,
		"line 0":             fmt.Sprintf("%s %s %s %s %s %s %s%s %s %s", l0.ID, l0.Quantity, l0.UnitCode, l0.GrossPrice, l0.NetPrice, l0.NetAmount, l0.VATCategoryCode, l0.VATRate, l0.Item.SellerID, l0.Item.Name),
		"line 1":             fmt.Sprintf("%s %s %s %s %s %q", l1.Quantity, l1.UnitCode, l1.NetPrice, l1.NetAmount, l1.Item.Name, l1.PriceBaseQuantityUnit),
		"line 1 discount":    fmt.Sprintf("%t %s %s %s %q", d.Charge, d.Amount, d.BaseAmount, d.Percentage, d.Reason),
		"vat":                fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":             fmt.Sprintf("%s %s %s %s %s", tot.LineTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.DuePayable),
		"means":              fmt.Sprintf("%s %s %s %q", pm.TypeCode, pm.PayeeIBAN, pm.PayeeBIC, pm.Information),
		"remittance (BT-83)": inv.RemittanceInformation,
		"terms":              fmt.Sprintf("%s %q", inv.PaymentTerms[0].DueDate, inv.PaymentTerms[0].Description),
		"national":           inv.NationalData(),
		"unmodeled":          inv.Unmodeled(),
	}, map[string]string{
		"number":             "2026-0412 380 2026-12-03 EUR EN 16931",
		"process":            "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0 urn:cen.eu:en16931:2017",
		"finland":            `"" "LASKU" {FromIntermediator:OPERAATTORI1 ToIntermediator:OPERAATTORI2 ID: TimeStamp: RefToMessageID:} <nil>`,
		"seller":             "Esimerkki Ohjelmistot Oy FI12345671 {1234567-1 0212} {003712345671 0037}",
		"seller address":     "{Mallikatu 4 B   TAMPERE 33100  FI}",
		"seller contact":     "{Liisa Esimerkki  +358 40 000 0000 laskutus@esimerkki.example}",
		"buyer":              "Asiakas Kuljetus Ab FI76543212 {7654321-2 0212} {003776543212 0037} {Satamatie 12   VAASA 65100  FI}",
		"buyer contact":      "Mikko Mallinen",
		"references":         "PO-88412 SOP-2025-07 Hankinnat/IT",
		"delivery (BT-72)":   "2026-12-01",
		"notes":              "[{ Laskun summa 1 445,76 € maksetaan viitteellä.  []}]",
		"line 0":             "1 2 C62 450.00 450.00 900.00 S25.5 LIS-100 Ohjelmistolisenssi, vuosi",
		"line 1":             `3.5 HUR 80.00 252.00 Asennustyö ""`,
		"line 1 discount":    `false 28.00 280.00 10 "Kanta-asiakasalennus"`,
		"vat":                "[{S 25.5 1152.00 293.76   <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":             "1152.00 1152.00 293.76 1445.76 1445.76",
		"means":              `58 FI2112345600000785 NDEAFIHH "SEPA-tilisiirto"`,
		"remittance (BT-83)": "RF18539007547034",
		"terms":              `2026-12-17 "14 päivää netto"`,
		"national":           "[EXT Finland.InvoiceTypeText EXT Finland.Message]",
		"unmodeled":          "[]",
	})
}

// TestCreditNote reads the credit note: the type 01 with the code 381, the
// original invoice (BG-3), the VAT point date code 432 of UNTDID 2005, that
// of the model, the amounts with their sign, the rounding and
// the total before it, the deliver-to party, the payee, the line data and
// the time of the batch, which is not the issue date at midnight.
func TestCreditNote(t *testing.T) {
	inv := parse(t, creditNoteFile)
	if inv.Finland == nil || inv.Finland.TEAPPSXML == nil || len(inv.PrecedingInvoices) != 1 || len(inv.Lines) != 1 ||
		inv.ShipTo == nil || inv.Payee == nil || len(inv.AllowancesCharges) != 1 || len(inv.Notes) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l, ac, tot := &inv.Lines[0], &inv.AllowancesCharges[0], &inv.Totals
	check(t, creditNoteFile, map[string]any{
		"number":     inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.TaxPointDateCode,
		"preceding":  fmt.Sprint(inv.PrecedingInvoices),
		"period":     inv.InvoicingPeriod.Start.String() + " " + inv.InvoicingPeriod.End.String(),
		"project":    inv.ProjectReference + " " + inv.ProjectName,
		"note":       fmt.Sprintf("%s %q", inv.Notes[0].SubjectCode, inv.Notes[0].Content),
		"ship to":    fmt.Sprintf("%s %v %v", inv.ShipTo.Name, inv.ShipTo.IDs, inv.ShipTo.Address),
		"payee":      fmt.Sprintf("%s %v", inv.Payee.Name, inv.Payee.LegalRegistration),
		"remittance": inv.RemittanceInformation,
		"line":       fmt.Sprintf("%s %s %s %s %s %s %s %s", l.Quantity, l.NetPrice, l.NetAmount, l.Period.Start, l.Period.End, l.OrderLineReference, l.AccountingReference, l.Note),
		"item":       fmt.Sprintf("%v %v %q %v", l.Item.GlobalID, l.Item.Classifications, l.Item.Description, l.Item.Attributes),
		"charge":     fmt.Sprintf("%t %s %q %s%s", ac.Charge, ac.Amount, ac.Reason, ac.VATCategoryCode, ac.VATRate),
		"totals":     fmt.Sprintf("%s %s %s %s %s %s %s", tot.LineTotal, tot.ChargeTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.RoundingAmount, tot.DuePayable),
		"block":      fmt.Sprintf("%+v", *inv.Finland.TEAPPSXML),
		"national":   inv.NationalData(),
	}, map[string]string{
		"number":     "2026-0431 381 2026-12-10 72",
		"preceding":  "[{2026-0412 2026-12-03   <nil> <nil> <nil> []}]",
		"period":     "2026-12-01 2026-12-31",
		"project":    "PRJ-7 ",
		"note":       `AAI "Hyvitys palautetusta lisenssistä."`,
		"ship to":    "Asiakas Kuljetus Ab, varasto [{6401234567897 0088}] {Varastotie 3   VAASA 65200  FI}",
		"payee":      "Rahoitus Esimerkki Oy {2345678-6 0212}",
		"remittance": "20260435",
		"line":       "-1 450.00 -450.00 2026-12-01 2026-12-31 1 3000 Palautettu käyttämättömänä",
		"item":       `{6401234567897 0160} [{43232300 TST   []}] "Vuosilisenssi, palautettu" [{Versio 2026.1  []}]`,
		"charge":     `true -10.00 "Toimituskulut" S25.5`,
		"totals":     "-450.00 -10.00 -460.00 -117.30 -577.30 0.30 -577.00",
		"block":      "{InvoiceType: SenderID: BlockID: TimeStamp:20261210093000000}",
		"national":   "[EXT Finland.InvoiceTypeText EXT Finland.Message EXT Finland.TEAPPSXML]",
	})
}

// TestEN16931 writes the test documents in UBL and CII: both are valid
// against the EN 16931 rules, the Finnish block being their only loss.
func TestEN16931(t *testing.T) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		inv := parse(t, name)
		u, err := ubl.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r := validate.XML(u, nil); !r.Valid() || len(r.Findings) > 0 {
			t.Errorf("%s: UBL:\n%s", name, r)
		}
		c, err := cii.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r := validate.XML(c, nil); !r.Valid() || len(r.Findings) > 0 {
			t.Errorf("%s: CII:\n%s", name, r)
		}
		_, err = ubl.Marshal(inv, &ubl.MarshalOptions{Strict: true})
		var le *ubl.LossError
		if !errors.As(err, &le) || !reflect.DeepEqual(le.Terms, inv.NationalData()) {
			t.Errorf("%s: strict UBL: %v, national data %q", name, err, inv.NationalData())
		}
		// Read back from UBL, the invoice has the same EN 16931 data.
		back, err := ubl.Parse(u)
		if err != nil {
			t.Fatal(err)
		}
		if back.Number != inv.Number || back.TypeCode != inv.TypeCode || !back.Totals.DuePayable.Equal(inv.Totals.DuePayable) ||
			back.PaymentMeans[0].PayeeIBAN != inv.PaymentMeans[0].PayeeIBAN || back.RemittanceInformation != inv.RemittanceInformation {
			t.Errorf("%s: read back from UBL: %+v", name, back)
		}
	}
}

// TestFinvoice writes the test documents in Finvoice: the data that the
// correlation table shares with Finvoice is written, the data of the batch
// is lost; the Finvoice invoice of package finvoice, written in TEAPPSXML,
// loses the Finvoice data of its message.
func TestFinvoice(t *testing.T) {
	inv := parse(t, creditNoteFile)
	out, err := finvoice.Marshal(inv, &finvoice.MarshalOptions{Indent: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<FromIntermediator>OPERAATTORI1</FromIntermediator>", "<InvoiceTypeText>HYVITYSLASKU</InvoiceTypeText>",
		"<InvoiceTypeCode>INV02</InvoiceTypeCode>"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("Finvoice written without %s:\n%s", want, out)
		}
	}
	if r := validate.XML(out, nil); !r.Valid() {
		t.Errorf("Finvoice:\n%s", r)
	}
	_, err = finvoice.Marshal(inv, &finvoice.MarshalOptions{Strict: true})
	var fe *finvoice.LossError
	if !errors.As(err, &fe) || !slices.Contains(fe.Terms, "EXT Finland.TEAPPSXML") {
		t.Errorf("strict Finvoice: %v", err)
	}

	fv, err := finvoice.Parse(read(t, finvoiceFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := losses(t, fv); !reflect.DeepEqual(got, []string{"EXT Finland.Message.ID", "EXT Finland.Message.TimeStamp"}) {
		t.Errorf("strict Marshal of the Finvoice invoice = %q", got)
	}
	out = marshal(t, fv, &teappsxml.MarshalOptions{Indent: true})
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("written from Finvoice:\n%s", r)
	}
	back, err := teappsxml.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if back.Number != fv.Number || back.Lines[1].Note != fv.Lines[1].Note || !back.Totals.DuePayable.Equal(fv.Totals.DuePayable) ||
		back.Finland.InvoiceTypeText != fv.Finland.InvoiceTypeText || back.Finland.Message.ToIntermediator != fv.Finland.Message.ToIntermediator {
		t.Errorf("read back: %+v", back)
	}
}

// TestMultiple writes the two test documents in one batch, and reads it
// back: the second invoice gets the data of the batch in its national
// block, and the batch data of another invoice that differs is lost.
func TestMultiple(t *testing.T) {
	a, b := parse(t, invoiceFile), parse(t, creditNoteFile)
	if got := losses(t, a, b); !reflect.DeepEqual(got, []string{"EXT Finland.TEAPPSXML.TimeStamp"}) {
		t.Errorf("strict MarshalAll = %q", got)
	}
	b.Finland.TEAPPSXML = nil
	out, err := teappsxml.MarshalAll([]*invoice.Invoice{a, b}, &teappsxml.MarshalOptions{Indent: true, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(out, []byte("<CONTENT_FRAME>")) != 1 || bytes.Count(out, []byte("<INVOICE>")) != 2 ||
		!bytes.Contains(out, []byte("<BLOCK_ID>2026-0412</BLOCK_ID>")) {
		t.Errorf("batch:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	invs, err := teappsxml.ParseAll(out)
	if err != nil || len(invs) != 2 {
		t.Fatalf("ParseAll = %d invoices, %v", len(invs), err)
	}
	if !reflect.DeepEqual(invs[0], a) {
		t.Error("the first invoice read back differs")
	}
	b.Finland.TEAPPSXML = &invoice.FinlandTEAPPSXML{BlockID: "2026-0412", TimeStamp: "20261203000000"}
	if !reflect.DeepEqual(invs[1], b) {
		t.Errorf("the second invoice read back differs: %+v", invs[1].Finland.TEAPPSXML)
	}
	if again, err := teappsxml.MarshalAll(invs, &teappsxml.MarshalOptions{Indent: true, Strict: true}); err != nil || !bytes.Equal(again, out) {
		t.Errorf("second MarshalAll differs: %v", err)
	}
	inv, err := teappsxml.Parse(out)
	var ie *teappsxml.IssuesError
	if inv == nil || inv.Number != a.Number || !errors.As(err, &ie) || len(ie.Issues) != 1 ||
		err.Error() != "teappsxml: the document holds 2 invoices; only the first is read, ParseAll reads them all" {
		t.Errorf("Parse = %v, %v", inv, err)
	}
	if inv, _, err := validate.Parse(out, nil); inv == nil || inv.Number != a.Number || !errors.As(err, &ie) {
		t.Errorf("validate.Parse = %v, %v", inv, err)
	}
	// Two batches give the invoices of both.
	two := bytes.Replace(out, []byte("    </INVOICES>\n  </CONTENT_FRAME>"), []byte("    </INVOICES>\n  </CONTENT_FRAME>\n  <CONTENT_FRAME>"+
		string(out[bytes.Index(out, []byte("<CF_CODE>")):bytes.Index(out, []byte("</INVOICE_CENTER>"))])), 1)
	if invs, err := teappsxml.ParseAll(two); err != nil || len(invs) != 4 {
		t.Errorf("ParseAll of two batches = %d invoices, %v", len(invs), err)
	}
	if _, err := teappsxml.MarshalAll(nil, nil); err == nil {
		t.Error("MarshalAll of no invoice")
	}
	if _, err := teappsxml.MarshalAll([]*invoice.Invoice{a, nil}, nil); err == nil {
		t.Error("MarshalAll of nil")
	}
	if _, err := teappsxml.Marshal(nil, nil); err == nil {
		t.Error("Marshal of nil")
	}
}

// TestBatchData reads a batch whose data is not the one Marshal derives:
// the sender, the identifier and the type go to the national block, the
// constants and the transport frame stay as extensions, and all are
// written back.
func TestBatchData(t *testing.T) {
	data := string(read(t, invoiceFile))
	for _, r := range [][2]string{
		{"<NET_SERVICE_ID>003712345671</NET_SERVICE_ID>\n    <INTERMEDIATOR>OPERAATTORI1</INTERMEDIATOR>",
			"<NET_SERVICE_ID>003799999999</NET_SERVICE_ID>\n    <INTERMEDIATOR>OPERAATTORI9</INTERMEDIATOR>"},
		{"<BLOCK_ID>2026-0412</BLOCK_ID>", "<BLOCK_ID>ERA-77</BLOCK_ID>"},
		{"<BLOCK_ACTION>00</BLOCK_ACTION>", "<BLOCK_ACTION>01</BLOCK_ACTION>"},
		{`<INVOICE_TYPE UNTDID_CODE="380">00</INVOICE_TYPE>`, `<INVOICE_TYPE UNTDID_CODE="380">06</INVOICE_TYPE>`},
		{"<INVOICE_CENTER>", "<INVOICE_CENTER>\n  <TRANSPORT_FRAME>\n    <TF_CODE>TF01</TF_CODE>\n  </TRANSPORT_FRAME>"},
	} {
		if !strings.Contains(data, r[0]) {
			t.Fatalf("%q not found", r[0])
		}
		data = strings.Replace(data, r[0], r[1], 1)
	}
	inv, err := teappsxml.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "batch", map[string]any{
		"block":     fmt.Sprintf("%+v", *inv.Finland.TEAPPSXML),
		"unmodeled": inv.Unmodeled(),
		"strict":    losses(t, inv),
	}, map[string]string{
		"block": "{InvoiceType:06 SenderID:003799999999 BlockID:ERA-77 TimeStamp:}",
		"unmodeled": "[INVOICE_CENTER/TRANSPORT_FRAME INVOICE_CENTER/CONTENT_FRAME/BLOCK_RULES/BLOCK_ACTION " +
			"INVOICE_CENTER/CONTENT_FRAME/INTERMEDIATOR]",
		"strict": "[EXT INVOICE_CENTER/TRANSPORT_FRAME EXT INVOICE_CENTER/CONTENT_FRAME/BLOCK_RULES/BLOCK_ACTION " +
			"EXT INVOICE_CENTER/CONTENT_FRAME/INTERMEDIATOR]",
	})
	out := marshal(t, inv, nil)
	for _, want := range []string{"<NET_SERVICE_ID>003799999999</NET_SERVICE_ID><INTERMEDIATOR>OPERAATTORI1</INTERMEDIATOR><BLOCK_ID>ERA-77</BLOCK_ID>",
		`<INVOICE_TYPE UNTDID_CODE="380">06</INVOICE_TYPE>`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("written without %s:\n%s", want, out)
		}
	}
	back, err := teappsxml.Parse(out)
	if err != nil || !reflect.DeepEqual(back.Finland, inv.Finland) {
		t.Errorf("read back: %+v, %v", back.Finland, err)
	}
}

func TestNotTEAPPSXML(t *testing.T) {
	for _, data := range []string{
		string(read(t, germanInvoice)),
		string(read(t, finvoiceFile)),
		strings.Replace(string(read(t, invoiceFile)), "<INVOICE_CENTER>", `<INVOICE_CENTER xmlns="urn:example">`, 1),
		strings.Replace(string(read(t, invoiceFile)), "<FORMAT_VERSION>3.0<", "<FORMAT_VERSION>2.5<", 1),
	} {
		inv, err := teappsxml.Parse([]byte(data))
		if inv != nil || !errors.Is(err, teappsxml.ErrNotTEAPPSXML) {
			t.Errorf("Parse = %v, %v", inv, err)
		}
	}
	if _, err := teappsxml.Parse([]byte("<INVOICE_CENTER")); err == nil || errors.Is(err, teappsxml.ErrNotTEAPPSXML) {
		t.Errorf("Parse of malformed XML: %v", err)
	}
	invs, err := teappsxml.ParseAll([]byte("<INVOICE_CENTER><CONTENT_FRAME><CF_CODE>CF01</CF_CODE></CONTENT_FRAME></INVOICE_CENTER>"))
	var ie *teappsxml.IssuesError
	if len(invs) != 0 || !errors.As(err, &ie) || ie.Issues[0].Message != "the document holds no invoice" {
		t.Errorf("ParseAll of a document without invoice = %v, %v", invs, err)
	}
	if inv, err := teappsxml.Parse([]byte("<INVOICE_CENTER/>")); inv != nil || !errors.As(err, &ie) {
		t.Errorf("Parse of a document without invoice = %v, %v", inv, err)
	}
	if invs, issues := teappsxml.ParseTree(nil); invs != nil || len(issues) != 1 {
		t.Errorf("ParseTree(nil) = %v, %v", invs, issues)
	}
	r := validate.XML([]byte("<INVOICE_CENTER/>"), nil)
	if r.Valid() || r.Findings[len(r.Findings)-1].Rule != "TX-02" {
		t.Errorf("validate of a document without invoice:\n%s", r)
	}
}

// TestTolerant reads a document with an element that the format does not
// define, a date that does not exist, a malformed amount and quantity, an
// element of the schema that the model does not carry, a price with VAT, a
// group of rows and the payment instruction: the values that cannot be
// read are reported, the others kept as extensions.
func TestTolerant(t *testing.T) {
	data := string(read(t, invoiceFile))
	for _, r := range [][2]string{
		{"<INVOICE_ID>", `<x:Extra xmlns:x="urn:example" a="1">x</x:Extra><INVOICE_ID>`},
		{"<DAY>17</DAY>", "<DAY>32</DAY>"},
		{">900.00<", ">9OO.00<"},
		{">3.5<", ">3,5.0<"},
		{"<CONTRACT_INFORMATION>", "<METHOD_OF_CHARGE>K</METHOD_OF_CHARGE><CONTRACT_INFORMATION>"},
		{"</PRICE_PER_UNIT>", `<AMOUNT SIGN="+" VAT="INCLUDED">564.75</AMOUNT></PRICE_PER_UNIT>`},
		{"<ROW>\n            <ROW_NUMBER>2", `<ROW ROW_TYPE="MAIN" ROW_ID="G1"><ROW_NUMBER>2</ROW_NUMBER></ROW>` +
			`<ROW ROW_TYPE="SPECIFICATION" ROW_ID="G1">` + "\n            <ROW_NUMBER>2"},
		{"</SUMMARY>", "</SUMMARY><EpiDetails><EpiIdentificationDetails/></EpiDetails>"},
	} {
		if !strings.Contains(data, r[0]) {
			t.Fatalf("%q not found", r[0])
		}
		data = strings.Replace(data, r[0], r[1], 1)
	}
	inv, err := teappsxml.Parse([]byte(data))
	var ie *teappsxml.IssuesError
	if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 3 {
		t.Fatalf("Parse: %v", err)
	}
	for i, want := range []string{
		"/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/HEADER/DUE_DATE/DATE",
		"/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/ROWS/ROW[1]/ROW_TOTAL/AMOUNT",
		"/INVOICE_CENTER/CONTENT_FRAME/INVOICES/INVOICE/ROWS/ROW[3]/QUANTITY/CHARGED",
	} {
		if is := ie.Issues[i]; is.Path != want || is.Line == 0 {
			t.Errorf("issue %d = %v, want the path %s", i, is, want)
		}
	}
	if is := ie.Issues[0]; err.Error() != fmt.Sprintf("teappsxml: %d unreadable values, first at line %d: %s: %s", len(ie.Issues), is.Line, is.Path, is.Message) {
		t.Errorf("error = %v", err)
	}
	check(t, "tolerant", map[string]any{
		"values":    fmt.Sprintf("%s %t %t %s %d", inv.Number, inv.Lines[0].NetAmount.IsSet(), inv.Lines[1].Quantity.IsSet(), inv.Lines[1].ID, len(inv.Lines)),
		"unmodeled": inv.Unmodeled(),
	}, map[string]string{
		"values": "2026-0412 false false 2 2",
		"unmodeled": "[HEADER/Extra HEADER/METHOD_OF_CHARGE ROWS/ROW EpiDetails Lines[0]: PRICE_PER_UNIT/AMOUNT " +
			"Lines[1]: @ROW_TYPE Lines[1]: @ROW_ID]",
	})
	// The unit of the unreadable quantity (BT-130) is lost with it.
	if got := losses(t, inv); len(got) != 8 || got[0] != "BT-130" || !strings.HasPrefix(got[1], "EXT ") {
		t.Errorf("strict Marshal: %q", got)
	}
	r := validate.XML([]byte(data), nil)
	n := 0
	for _, f := range r.Findings {
		if f.Rule == "TX-01" {
			n++
		}
	}
	if n != 3 || r.Valid() {
		t.Errorf("validate:\n%s", r)
	}
}

// TestFromCII writes a German CII invoice: the TEAPPSXML values are derived
// from the EN 16931 fields, an empty BANKS stands for the missing account,
// and the invoice reads back with the same totals.
func TestFromCII(t *testing.T) {
	src, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &teappsxml.MarshalOptions{Indent: true})
	for _, s := range []string{
		`<INVOICE_TYPE UNTDID_CODE="380">00</INVOICE_TYPE>`,
		"<VAT_NUMBER>DE123456789</VAT_NUMBER>",
		"<COUNTRY_CODE>DE</COUNTRY_CODE>",
		"<BLOCK_ID>471102</BLOCK_ID>",
		"<TIMESTAMP>20180305000000</TIMESTAMP>",
		"<BANKS></BANKS>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	// The note of the subject REG (BT-21), longer than HEADER_INFO admits,
	// is a free text.
	if got := losses(t, src); !reflect.DeepEqual(got, []string{"BT-21"}) {
		t.Errorf("strict Marshal = %q", got)
	}
	inv, err := teappsxml.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != src.Number || inv.Seller.VATID != src.Seller.VATID || len(inv.Lines) != len(src.Lines) || len(inv.PaymentMeans) != 0 ||
		!inv.Totals.TaxBasisTotal.Equal(src.Totals.TaxBasisTotal) || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) ||
		!inv.Totals.DuePayable.Equal(src.Totals.DuePayable) || inv.Finland != nil {
		t.Errorf("invoice read back: %+v", inv)
	}
}

// TestFromUBLCreditNote writes a UBL credit note as a credit note (type
// 01), with its positive amounts.
func TestFromUBLCreditNote(t *testing.T) {
	src, err := ubl.Parse(read(t, ublCreditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &teappsxml.MarshalOptions{Indent: true})
	if !bytes.Contains(out, []byte(`<INVOICE_TYPE UNTDID_CODE="381">01</INVOICE_TYPE>`)) {
		t.Errorf("not a credit note:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := teappsxml.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TypeCode != "381" || inv.Number != src.Number || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) || inv.Finland != nil {
		t.Errorf("invoice read back: %s %s %s %+v", inv.TypeCode, inv.Number, inv.Totals.GrandTotal, inv.Finland)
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

// TestForeignData writes an e-arve invoice: strict mode reports its national
// data as lost, and the document is valid.
func TestForeignData(t *testing.T) {
	inv, err := earve.Parse(read(t, eArveFile))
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
	if r := validate.XML(marshal(t, inv, nil), nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
}

// TestModelData writes the EN 16931 data that the test documents do not
// give: the document is valid against the schema, nothing is lost and the
// invoice reads back the same.
func TestModelData(t *testing.T) {
	inv := parse(t, invoiceFile)
	dec := invoice.MustDecimal
	fr := &invoice.Address{Line1: "Kungsgatan 1", City: "STOCKHOLM", PostCode: "11143", CountryCode: "SE"}
	inv.TaxPointDate = invoice.MustDate("2026-12-02")
	inv.SalesOrderReference, inv.ReceivingAdviceReference, inv.DespatchAdviceReference = "SO-1", "RA-5", "DA-3"
	inv.ProjectReference, inv.ProjectName = "PRJ-7", "Käyttöönotto"
	inv.BuyerAccountingReference = "4010"
	inv.AdditionalDocuments = []invoice.AdditionalDocument{{TypeCode: "50", ID: "TENDER-1"}, {TypeCode: "130", ID: "OBJ-9", ReferenceTypeCode: "AAA"}}
	inv.PrecedingInvoices = []invoice.DocumentReference{{ID: "2026-0398"}, {ID: "2026-0399", IssueDate: invoice.MustDate("2026-11-20")}}
	inv.Notes = append([]invoice.Note{{SubjectCode: "AAI", Content: "Lyhyt huomautus"}}, inv.Notes...)
	pm := &inv.PaymentMeans[0]
	pm.CardID, pm.CardholderName, pm.PayerIBAN, pm.PayeeAccountName = "1234", "Mikko Mallinen", "FI4950009420028730", "Esimerkki Ohjelmistot"
	inv.PaymentTerms[0].DirectDebitMandateID, inv.CreditorReferenceID = "MAND-1", "FI00ZZZ12345678"
	inv.TaxCurrency, inv.Totals.TaxTotalInTaxCurrency = "SEK", dec("3360.00")
	inv.Totals.PaidAmount, inv.Totals.DuePayable = dec("100.00"), dec("1345.76")
	inv.Seller.TaxRegistrationID, inv.Seller.Description, inv.Seller.TradingName = "Ennakkoperintärekisterissä", "Kotipaikka Tampere", "Esimerkki"
	inv.Seller.IDs = []invoice.Identifier{{ID: "6401234567897", Scheme: "0088"}}
	inv.Buyer.IDs = []invoice.Identifier{{ID: "ASIAKAS-42"}}
	inv.Payee = &invoice.Party{Name: "Rahoitus Esimerkki Oy", IDs: []invoice.Identifier{{ID: "RE-1"}}, LegalRegistration: invoice.Identifier{ID: "2345678-6", Scheme: "0212"}}
	inv.SellerTaxRepresentative = &invoice.Party{Name: "Ombud AB", VATID: "SE556677889901", Address: *fr}
	inv.ShipTo = &invoice.Party{IDs: []invoice.Identifier{{ID: "6401234567897", Scheme: "0088"}}}
	inv.AllowancesCharges = []invoice.AllowanceCharge{{Amount: dec("10.00"), Reason: "Alennus", ReasonCode: "95", VATCategoryCode: "S", VATRate: dec("25.5")}}
	inv.Totals.AllowanceTotal = dec("10.00")
	l := &inv.Lines[0]
	l.ObjectIdentifier = invoice.Identifier{ID: "M-77", Scheme: "AAA"}
	l.Item.BuyerID, l.Item.OriginCountry = "OST-100", "FI"
	l.PriceBaseQuantity, l.PriceBaseQuantityUnit = dec("1"), "C62"
	l.AllowancesCharges = []invoice.AllowanceCharge{{Charge: true, Amount: dec("5.00"), Reason: "Toimitus", ReasonCode: "FC"}}
	inv.Finland.Epi.InstructionID = "PI-1"
	if got := losses(t, inv); got != nil {
		t.Errorf("strict Marshal = %q", got)
	}
	out := marshal(t, inv, &teappsxml.MarshalOptions{Indent: true})
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	back, err := teappsxml.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, inv) {
		t.Errorf("read back:\n%+v\nwant\n%+v", back, inv)
	}
	// What the schema does not carry is lost: a second card, a second
	// identifier of the deliver-to location, another code of means of
	// payment, a supporting document.
	inv.PaymentMeans = append(inv.PaymentMeans, invoice.PaymentMeans{TypeCode: "48", CardID: "5678"})
	inv.ShipTo.IDs = append(inv.ShipTo.IDs, invoice.Identifier{ID: "VARASTO"})
	inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{ID: "LIITE-1", URI: "https://example.com/liite"})
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-71", "BG-18", "BT-81", "BG-24"}) {
		t.Errorf("strict Marshal = %q", got)
	}
}

// TestLengths writes a note longer than FREE_TEXT admits, in several
// elements, and the characters outside ISO-8859-1 as character references.
func TestLengths(t *testing.T) {
	inv := parse(t, invoiceFile)
	long := strings.Repeat("ä", 1500)
	inv.Notes = []invoice.Note{{Content: long}, {Content: "Šakki 5 € – Łódź & <ok>"}}
	out := marshal(t, inv, nil)
	if !bytes.Contains(out, []byte("<FREE_TEXT>\x8aakki 5 &#8364; &#8211; &#321;\xf3d&#378; &amp; &lt;ok&gt;</FREE_TEXT>")) &&
		!bytes.Contains(out, []byte("<FREE_TEXT>&#352;akki 5 &#8364; &#8211; &#321;\xf3d&#378; &amp; &lt;ok&gt;</FREE_TEXT>")) {
		t.Errorf("written:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	back, err := teappsxml.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Notes) != 3 || back.Notes[0].Content+back.Notes[1].Content != long || back.Notes[2].Content != inv.Notes[1].Content {
		t.Errorf("read back: notes %q", back.Notes)
	}
}

func FuzzParse(f *testing.F) {
	for _, name := range []string{invoiceFile, creditNoteFile} {
		f.Add(read(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		invs, err := teappsxml.ParseAll(data)
		if len(invs) == 0 {
			return
		}
		var ie *teappsxml.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoices with error %v", err)
		}
		out, err := teappsxml.MarshalAll(invs, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := teappsxml.ParseAll(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written document does not read back: %v\n%s", err, out)
		}
	})
}
