package finvoice_test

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
	"github.com/ritoon/zerechnung/finvoice"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/validate"
)

// The test invoices are written by hand, in ISO-8859-15 as the Finvoice
// guidelines require: a Finvoice 3.0 invoice of a software company, in the
// layout of Marshal with Indent (transmission details, seller account,
// discount on a line, payment instruction with an ISO creditor reference),
// the credit note of one of its lines (INV02, negative amounts, original
// invoice) and the invoice in version 2.01, whose units are free texts.
// Parties, identifiers and accounts are fictitious; their check characters
// are valid. The official examples, of Finanssiala (2.01) and of
// Energiateollisuus (3.0), are not copied into the repository:
// TestOfficialSamples reads them from FX_FINVOICE.
const (
	invoice30     = "testdata/invoice.xml"
	creditNote30  = "testdata/credit-note.xml"
	invoice201    = "testdata/invoice-201.xml"
	germanInvoice = "../testdata/EN16931_Einfach.cii.xml"
	ublCreditNote = "../testdata/ubl-tc434-creditnote1.xml"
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
	inv, err := finvoice.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *finvoice.MarshalOptions) []byte {
	t.Helper()
	out, err := finvoice.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := finvoice.Marshal(inv, &finvoice.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *finvoice.LossError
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

// onlyScope reports whether the report of a Finvoice document holds only
// the warning on the scope of the checks (FV-02).
func onlyScope(r *validate.Report) bool {
	return len(r.Findings) == 1 && r.Findings[0].Rule == "FV-02"
}

// TestRoundTrip reads the 3.0 invoice and credit note and writes them back:
// Marshal gives the same document, without loss, and reading it gives the
// same invoice.
func TestRoundTrip(t *testing.T) {
	for _, name := range []string{invoice30, creditNote30} {
		data := read(t, name)
		inv := parse(t, name)
		out := marshal(t, inv, &finvoice.MarshalOptions{Indent: true, Strict: true})
		if !bytes.Equal(out, data) {
			t.Errorf("%s: Marshal differs from the source:\n%s", name, out)
		}
		for _, opts := range []*finvoice.MarshalOptions{nil, {Indent: true}} {
			back, err := finvoice.Parse(marshal(t, inv, opts))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, inv) {
				t.Errorf("%s: the invoice read back differs", name)
			}
		}
	}
}

// TestSchema checks the test invoices against the schema of their version.
func TestSchema(t *testing.T) {
	for _, tc := range []struct{ name, version string }{{invoice30, "3.0"}, {creditNote30, "3.0"}, {invoice201, "2.01"}} {
		r := validate.XML(read(t, tc.name), nil)
		if !onlyScope(r) || !strings.Contains(r.Findings[0].Message, "Finvoice "+tc.version+" ") {
			t.Errorf("%s:\n%s", tc.name, r)
		}
	}
}

func TestParse30(t *testing.T) {
	inv := parse(t, invoice30)
	fi := inv.Finland
	if fi == nil || fi.Message == nil || inv.Seller.Contact == nil || inv.Buyer.Contact == nil || len(inv.Lines) != 2 ||
		len(inv.VATBreakdown) != 1 || len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 || len(inv.Lines[1].AllowancesCharges) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1, pm, tot := &inv.Lines[0], &inv.Lines[1], &inv.PaymentMeans[0], &inv.Totals
	d := &l1.AllowancesCharges[0]
	check(t, invoice30, map[string]any{
		"number":             inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.Currency,
		"specification":      inv.SpecificationID,
		"finland":            fmt.Sprintf("%q %q %t %+v %+v", fi.InvoiceTypeCode, fi.InvoiceTypeText, fi.Cancel, *fi.Message, fi.Epi),
		"seller":             fmt.Sprintf("%s %s %v %v", inv.Seller.Name, inv.Seller.VATID, inv.Seller.LegalRegistration, inv.Seller.ElectronicAddress),
		"seller address":     inv.Seller.Address,
		"seller contact":     *inv.Seller.Contact,
		"buyer":              fmt.Sprintf("%s %s %v %v %v", inv.Buyer.Name, inv.Buyer.VATID, inv.Buyer.LegalRegistration, inv.Buyer.ElectronicAddress, inv.Buyer.Address),
		"buyer contact":      inv.Buyer.Contact.PersonName,
		"references":         inv.PurchaseOrderReference + " " + inv.ContractReference + " " + inv.BuyerReference,
		"delivery (BT-72)":   inv.DeliveryDate,
		"notes":              inv.Notes,
		"line 0":             fmt.Sprintf("%s %s %s %s %s %s %s%s %s %s", l0.ID, l0.Quantity, l0.UnitCode, l0.GrossPrice, l0.NetPrice, l0.NetAmount, l0.VATCategoryCode, l0.VATRate, l0.Item.SellerID, l0.Item.Name),
		"line 1":             fmt.Sprintf("%s %s %s %s %s %q", l1.Quantity, l1.UnitCode, l1.NetPrice, l1.NetAmount, l1.Item.Name, l1.Note),
		"line 1 discount":    fmt.Sprintf("%t %s %s %s %q", d.Charge, d.Amount, d.BaseAmount, d.Percentage, d.Reason),
		"vat":                fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":             fmt.Sprintf("%s %s %s %s %s", tot.LineTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.DuePayable),
		"means":              fmt.Sprintf("%s %s %s %q", pm.TypeCode, pm.PayeeIBAN, pm.PayeeBIC, pm.Information),
		"remittance (BT-83)": inv.RemittanceInformation,
		"terms":              fmt.Sprintf("%s %q", inv.PaymentTerms[0].DueDate, inv.PaymentTerms[0].Description),
		"national":           inv.NationalData(),
		"unmodeled":          inv.Unmodeled(),
	}, map[string]string{
		"number":             "2026-0412 380 2026-12-03 EUR",
		"specification":      "EN16931",
		"finland":            `"" "LASKU" false {FromIntermediator:OPERAATTORI1 ToIntermediator:OPERAATTORI2 ID:MSG-2026-0412 TimeStamp:2026-12-03T09:30:00+02:00 RefToMessageID:} {Date: Reference: BIC: BankName: Beneficiary: BEI: AccountID: AccountScheme: ChargeOption: DueDate: InstructionID:}`,
		"seller":             "Esimerkki Ohjelmistot Oy FI12345671 {1234567-1 } {003712345671 0037}",
		"seller address":     "{Mallikatu 4 B   TAMPERE 33100  FI}",
		"seller contact":     "{Liisa Esimerkki  +358 40 000 0000 laskutus@esimerkki.example}",
		"buyer":              "Asiakas Kuljetus Ab FI76543212 {7654321-2 } {003776543212 0037} {Satamatie 12   VAASA 65100  FI}",
		"buyer contact":      "Mikko Mallinen",
		"references":         "PO-88412 SOP-2025-07 Hankinnat/IT",
		"delivery (BT-72)":   "2026-12-01",
		"notes":              "[{ Laskun summa 1 445,76 € maksetaan viitteellä.  []}]",
		"line 0":             "1 2 C62 450.00 450.00 900.00 S25.5 LIS-100 Ohjelmistolisenssi, vuosi",
		"line 1":             `3.5 HUR 80.00 252.00 Asennustyö "Asennus asiakkaan tiloissa 1.12.2026"`,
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

// TestCreditNote reads the credit note: INV02 gives the type code 381, the
// original invoice is the preceding invoice (BG-3), the amounts are read with
// their sign and the date of the payment instruction is the issue date of a
// credit note without due date.
func TestCreditNote(t *testing.T) {
	inv := parse(t, creditNote30)
	if inv.Finland == nil || inv.Finland.Message == nil || len(inv.PrecedingInvoices) != 1 || len(inv.Lines) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l := &inv.Lines[0]
	check(t, creditNote30, map[string]any{
		"number":    inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String(),
		"preceding": fmt.Sprintf("%s %s", inv.PrecedingInvoices[0].ID, inv.PrecedingInvoices[0].IssueDate),
		"type text": inv.Finland.InvoiceTypeText,
		"message":   inv.Finland.Message.RefToMessageID,
		"line":      fmt.Sprintf("%s %s %s %q", l.Quantity, l.NetPrice, l.NetAmount, l.Note),
		"totals":    fmt.Sprintf("%s %s %s %s", inv.Totals.LineTotal, inv.Totals.TaxTotal, inv.Totals.GrandTotal, inv.Totals.DuePayable),
		"terms":     fmt.Sprintf("%d %q %t", len(inv.PaymentTerms), inv.PaymentTerms[0].Description, inv.PaymentTerms[0].DueDate.IsZero()),
		"epi":       fmt.Sprintf("%+v", inv.Finland.Epi),
	}, map[string]string{
		"number":    "2026-0431 381 2026-12-10",
		"preceding": "2026-0412 2026-12-03",
		"type text": "HYVITYSLASKU",
		"message":   "MSG-2026-0412",
		"line":      `-1 450.00 -450.00 "Palautettu käyttämättömänä"`,
		"totals":    "-450.00 -114.75 -564.75 -564.75",
		"terms":     `1 "Hyvitetään seuraavasta laskusta" true`,
		"epi":       "{Date: Reference: BIC: BankName: Beneficiary: BEI: AccountID: AccountScheme: ChargeOption: DueDate: InstructionID:}",
	})
}

// TestParse201 reads the 2.01 invoice: its free units are kept as
// extensions, its time stamp as written, and Marshal writes it in version
// 3.0, valid against the schema, with the time zone of the time stamp
// completed and the units as its only losses.
func TestParse201(t *testing.T) {
	data := read(t, invoice201)
	inv := parse(t, invoice201)
	check(t, invoice201, map[string]any{
		"number":    inv.Number + " " + inv.TypeCode + " " + inv.Totals.LineTotal.String() + " " + inv.Totals.GrandTotal.String(),
		"line 0":    fmt.Sprintf("%s %q %s", inv.Lines[0].Quantity, inv.Lines[0].UnitCode, inv.Lines[0].NetAmount),
		"stamp":     inv.Finland.Message.TimeStamp,
		"unmodeled": inv.Unmodeled(),
		"strict":    losses(t, inv),
	}, map[string]string{
		"number": "2026-0412 380 1152.00 1445.76",
		"line 0": `2 "" 900.00`,
		"stamp":  "2026-12-03T09:30:00+02",
		"unmodeled": "[Lines[0]: InvoicedQuantity/@QuantityUnitCode Lines[0]: UnitPriceAmount/@UnitPriceUnitCode " +
			"Lines[1]: InvoicedQuantity/@QuantityUnitCode Lines[1]: UnitPriceAmount/@UnitPriceUnitCode]",
		"strict": "[EXT Lines[0]: InvoicedQuantity/@QuantityUnitCode EXT Lines[0]: UnitPriceAmount/@UnitPriceUnitCode " +
			"EXT Lines[1]: InvoicedQuantity/@QuantityUnitCode EXT Lines[1]: UnitPriceAmount/@UnitPriceUnitCode]",
	})
	out := marshal(t, inv, &finvoice.MarshalOptions{Indent: true})
	if !bytes.Contains(out, []byte(`<Finvoice Version="3.0">`)) || !bytes.Contains(out, []byte("<MessageTimeStamp>2026-12-03T09:30:00+02:00<")) {
		t.Errorf("written:\n%s", out)
	}
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	// Version 2.01 has no RowsTotalVatExcludedAmount: the schema of 3.0
	// accepts what the schema of 2.01 rejects.
	bad := bytes.Replace(data, []byte("<InvoiceTotalVatExcludedAmount"), []byte("<RowsTotalVatExcludedAmount AmountCurrencyIdentifier=\"EUR\">1152,00</RowsTotalVatExcludedAmount>\n    <InvoiceTotalVatExcludedAmount"), 1)
	if r := validate.XML(bad, nil); r.Valid() {
		t.Errorf("RowsTotalVatExcludedAmount accepted in version 2.01:\n%s", r)
	}
	bad = bytes.Replace(bad, []byte(`Version="2.01"`), []byte(`Version="3.0"`), 1)
	if r := validate.XML(bytes.Replace(bad, []byte("+02<"), []byte("+02:00<"), 1), nil); !onlyScope(r) {
		t.Errorf("RowsTotalVatExcludedAmount rejected in version 3.0:\n%s", r)
	}
}

// TestEN16931 writes the 3.0 invoice and credit note in UBL and CII: both
// are valid against the EN 16931 rules, the Finnish block being their only
// loss.
func TestEN16931(t *testing.T) {
	for _, name := range []string{invoice30, creditNote30} {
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

// TestFromUBL writes the UBL credit note of the CEN test suite as a
// Finvoice credit note, valid against the schema: the electronic addresses,
// the business process and the specification, which belong to the
// transmission details, are lost without them.
func TestFromUBL(t *testing.T) {
	inv, err := ubl.Parse(read(t, ublCreditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, inv, &finvoice.MarshalOptions{Indent: true})
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-34", "BT-49", "BT-23", "BT-24"}) {
		t.Errorf("losses %q", got)
	}
	for _, want := range []string{"<InvoiceTypeCode>INV02</InvoiceTypeCode>", "<InvoiceTypeCodeUN>381</InvoiceTypeCodeUN>",
		"<EpiReference>01830428865</EpiReference>"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("written without %s:\n%s", want, out)
		}
	}
	back, err := finvoice.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if back.Number != inv.Number || back.TypeCode != "381" || back.Finland != nil && back.Finland.Epi.Reference != "" {
		t.Errorf("read back: %s %s %+v", back.Number, back.TypeCode, back.Finland)
	}
}

// TestTEAPPSXMLData writes an invoice whose Finnish block holds the data of
// a TEAPPSXML document (see package teappsxml): Finvoice does not carry it.
func TestTEAPPSXMLData(t *testing.T) {
	inv := parse(t, invoice30)
	inv.Finland.TEAPPSXML = &invoice.FinlandTEAPPSXML{BlockID: "ERA-77"}
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"EXT Finland.TEAPPSXML"}) {
		t.Errorf("losses %q", got)
	}
	inv.Finland.TEAPPSXML = nil
	if got := losses(t, inv); got != nil {
		t.Errorf("losses without the TEAPPSXML data %q", got)
	}
}

// TestLengths writes values longer than the schema admits: long notes and
// line notes go to several elements, a note with a subject code too long for
// DefinitionValue becomes a free text, and the terms whose text is cut are
// reported.
func TestLengths(t *testing.T) {
	inv := parse(t, invoice30)
	long := strings.Repeat("ä", 600)
	inv.Notes = []invoice.Note{{Content: long}, {SubjectCode: "AAI", Content: "lyhyt"}, {SubjectCode: "REG", Content: strings.Repeat("x", 71)}}
	inv.PaymentTerms[0].Description = strings.Repeat("p", 150)
	inv.Lines[0].Item.Name = strings.Repeat("n", 101)
	inv.Lines[0].Note = long
	out := marshal(t, inv, &finvoice.MarshalOptions{Indent: true})
	if r := validate.XML(out, nil); !onlyScope(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got := losses(t, inv); !reflect.DeepEqual(got, []string{"BT-21", "BT-20", "BT-153"}) {
		t.Errorf("losses %q", got)
	}
	back, err := finvoice.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Notes) != 4 || back.Notes[0].SubjectCode != "AAI" || back.Notes[1].Content+back.Notes[2].Content != long ||
		back.Lines[0].Note != strings.Repeat("ä", 512)+"\n"+strings.Repeat("ä", 88) {
		t.Errorf("read back: notes %q, line note %q", back.Notes, back.Lines[0].Note)
	}
}

// TestLatin9 writes the characters of ISO-8859-15 as such, the euro sign
// included, and the others as character references.
func TestLatin9(t *testing.T) {
	inv := parse(t, invoice30)
	inv.Notes = []invoice.Note{{Content: "Šakki 5 € – Łódź & <ok>"}}
	out := marshal(t, inv, nil)
	if !bytes.Contains(out, []byte("<InvoiceFreeText>\xa6akki 5 \xa4 &#8211; &#321;\xf3d&#378; &amp; &lt;ok&gt;</InvoiceFreeText>")) {
		t.Errorf("written:\n%s", out)
	}
	back, err := finvoice.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if back.Notes[0].Content != inv.Notes[0].Content {
		t.Errorf("read back %q", back.Notes[0].Content)
	}
}

// TestNotFinvoice checks the errors of Parse on other documents.
func TestNotFinvoice(t *testing.T) {
	for _, data := range [][]byte{
		read(t, germanInvoice),
		[]byte(`<Finvoice Version="1.3"/>`),
		[]byte(`<Finvoice xmlns="urn:example" Version="3.0"/>`),
	} {
		if _, err := finvoice.Parse(data); !errors.Is(err, finvoice.ErrNotFinvoice) {
			t.Errorf("Parse(%.40q): %v", data, err)
		}
	}
	if _, err := finvoice.Parse([]byte("<Finvoice")); err == nil || errors.Is(err, finvoice.ErrNotFinvoice) {
		t.Errorf("Parse of malformed XML: %v", err)
	}
}

// TestIssues reads values that cannot be read: an amount with a letter and
// a date that does not exist are reported, the other values read.
func TestIssues(t *testing.T) {
	data := bytes.Replace(read(t, invoice30), []byte(">900,00<"), []byte(">9OO,00<"), 1)
	data = bytes.Replace(data, []byte(`<InvoiceDate Format="CCYYMMDD">20261203<`), []byte(`<InvoiceDate Format="CCYYMMDD">20261303<`), 1)
	inv, err := finvoice.Parse(data)
	var ie *finvoice.IssuesError
	if !errors.As(err, &ie) || len(ie.Issues) != 2 || inv == nil || inv.Number != "2026-0412" {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.Contains(ie.Issues[0].Path, "InvoiceDate") || !strings.Contains(ie.Issues[1].Path, "RowVatExcludedAmount") {
		t.Errorf("issues %v", ie.Issues)
	}
	r := validate.XML(data, nil)
	n := 0
	for _, f := range r.Findings {
		if f.Rule == "FV-01" {
			n++
		}
	}
	if n != 2 || r.Valid() {
		t.Errorf("validate:\n%s", r)
	}
}

// officialSamples returns the examples of the archives of dir: the 2.01
// invoices of Finanssiala and the 3.0 invoices of Energiateollisuus.
func officialSamples(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range []string{"Mallilaskut.zip", "energia-esimerkit.zip"} {
		z, err := zip.OpenReader(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range z.File {
			if !strings.HasSuffix(f.Name, ".xml") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			files[name+"/"+f.Name] = b
		}
		z.Close()
	}
	return files
}

// TestOfficialSamples reads the official examples: they are valid against
// the schema of their version, read without issue, what Marshal loses is
// their data that the model does not carry, and what it writes is valid and
// written again the same way.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_FINVOICE")
	if dir == "" {
		t.Skip("FX_FINVOICE not set")
	}
	files := officialSamples(t, dir)
	if len(files) != 14 {
		t.Fatalf("%d examples in %s", len(files), dir)
	}
	for name, data := range files {
		if r := validate.XML(data, nil); !onlyScope(r) {
			t.Errorf("%s:\n%s", name, r)
		}
		inv, err := finvoice.Parse(data)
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
		out := marshal(t, inv, &finvoice.MarshalOptions{Indent: true})
		if r := validate.XML(out, nil); !onlyScope(r) {
			t.Errorf("%s: written:\n%s", name, r)
		}
		back, err := finvoice.Parse(out)
		if err != nil {
			t.Errorf("%s: read back: %v", name, err)
			continue
		}
		if again := marshal(t, back, &finvoice.MarshalOptions{Indent: true}); !bytes.Equal(again, out) {
			t.Errorf("%s: second Marshal differs", name)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, name := range []string{invoice30, creditNote30, invoice201} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := finvoice.Parse(data)
		if inv == nil {
			return
		}
		var ie *finvoice.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := finvoice.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := finvoice.Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written document does not read back: %v\n%s", err, out)
		}
	})
}
