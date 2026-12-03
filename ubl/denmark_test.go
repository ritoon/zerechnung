package ubl

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// The OIOUBL 2.1 documents of package internal/rules/dk, fictitious, which
// the OIOUBL schematron accepts: an invoice and a credit note in Danish
// kroner, the same in euros with the VAT in kroner, and an invoice and a
// credit note with every reference, party and means of payment.
const (
	dkInvoice        = "../internal/rules/dk/testdata/oioubl-invoice.xml"
	dkInvoiceEUR     = "../internal/rules/dk/testdata/oioubl-invoice-eur.xml"
	dkInvoiceFull    = "../internal/rules/dk/testdata/oioubl-invoice-full.xml"
	dkCreditNote     = "../internal/rules/dk/testdata/oioubl-creditnote.xml"
	dkCreditNoteEUR  = "../internal/rules/dk/testdata/oioubl-creditnote-eur.xml"
	dkCreditNoteFull = "../internal/rules/dk/testdata/oioubl-creditnote-full.xml"
)

var dkDocuments = []string{dkInvoice, dkInvoiceEUR, dkInvoiceFull, dkCreditNote, dkCreditNoteEUR, dkCreditNoteFull}

// oioublKept lists the OIOUBL data that the reading of the test documents
// keeps as extensions (Invoice.Unmodeled), the indexes removed and the
// parties written Party: the elements and attributes that have no
// EN 16931 term. Any other entry is an unexpected loss.
var oioublKept = map[string]bool{
	// Identifiers, dates and currencies of the document that EN 16931 does
	// not give: the UUID of the document and of its references, the issue
	// dates of the references other than the preceding invoice, the
	// currencies of pricing and payment and their exchange rates (EN 16931
	// gives the VAT amount in the accounting currency, BT-111, not the
	// rate), the response to a discrepancy of a credit note, the UBL
	// extensions.
	"UUID": true, "PrecedingInvoices[]: UUID": true, "cac:OrderReference/UUID": true, "UBLExtensions": true,
	"cac:OrderReference/IssueDate": true, "cac:DespatchDocumentReference/IssueDate": true,
	"cac:ReceiptDocumentReference/IssueDate": true, "cac:ContractDocumentReference/IssueDate": true,
	"cac:OriginatorDocumentReference/IssueDate": true, "AdditionalDocuments[]: IssueDate": true,
	"PricingCurrencyCode": true, "PaymentCurrencyCode": true, "PaymentAlternativeCurrencyCode": true,
	"TaxExchangeRate": true, "PricingExchangeRate": true, "PaymentExchangeRate": true, "PaymentAlternativeExchangeRate": true,
	"DiscrepancyResponse": true, "cbc:Note/@languageID": true,
	// Parties and delivery beyond EN 16931: the customer and supplier
	// parties, the delivery terms and the description of the place, the
	// address format and the building number, the identifier of a
	// contact, the prepaid payment of which EN 16931 has the amount
	// (BT-113).
	"BuyerCustomerParty": true, "SellerSupplierParty": true, "DeliveryTerms": true, "PrepaidPayment": true,
	"cac:Delivery/cac:DeliveryLocation/Description":                   true,
	"cac:Delivery/cac:DeliveryLocation/cac:Address/AddressFormatCode": true,
	"cac:Delivery/cac:DeliveryLocation/cac:Address/BuildingNumber":    true,
	"Party: cac:PostalAddress/AddressFormatCode":                      true, "Party: cac:PostalAddress/BuildingNumber": true,
	"Party: cac:Contact/ID": true,
	// Identifier schemes and code lists that EN 16931 does not carry: the
	// agency of a scheme, the scheme of the VAT identifier (DK:SE) and of
	// the seller's item identifier (GTIN), the code list of a document
	// type or a classification.
	"Party: cbc:EndpointID/@schemeAgencyID": true, "Party: cac:PartyIdentification/cbc:ID/@schemeAgencyID": true,
	"Party: cac:PartyTaxScheme/cbc:CompanyID/@schemeID":                        true,
	"Lines[]: cac:Item/cac:SellersItemIdentification/cbc:ID/@schemeAgencyID":   true,
	"Lines[]: cac:Item/cac:SellersItemIdentification/cbc:ID/@schemeID":         true,
	"Lines[]: cac:Item/cac:StandardItemIdentification/cbc:ID/@schemeAgencyID":  true,
	"Lines[].Item.Classifications[]: cbc:ItemClassificationCode/@listAgencyID": true,
	"AdditionalDocuments[]: cbc:DocumentTypeCode/@listAgencyID":                true,
	"AdditionalDocuments[]: cbc:DocumentTypeCode/@listID":                      true,
	// Lines: references, delivery, item details and price details that
	// EN 16931 has no term for.
	"Lines[]: DespatchLineReference": true, "Lines[]: ReceiptLineReference": true, "Lines[]: BillingReference": true,
	"Lines[]: Delivery": true, "Lines[]: cac:Item/Keyword": true, "Lines[]: cac:Item/BrandName": true,
	"Lines[]: cac:Item/ModelName": true, "Lines[]: cac:Item/cac:SellersItemIdentification/PhysicalAttribute": true,
	"Lines[]: cac:Item/cac:SellersItemIdentification/MeasurementDimension": true,
	"Lines[]: cac:Item/ManufacturersItemIdentification":                    true, "Lines[]: cac:Item/AdditionalItemIdentification": true,
	"Lines[]: cac:Item/ItemSpecificationDocumentReference": true, "Lines[]: cac:Item/ItemInstance": true,
	"Lines[]: cac:Item/Certificate": true, "Lines[].Item.Attributes[]: ItemPropertyGroup": true,
	"Lines[]: cac:Price/PriceChangeReason": true, "Lines[]: cac:Price/PriceTypeCode": true,
	"Lines[]: cac:Price/OrderableUnitFactorRate": true,
	// Payment and allowances: the note of an account, the sequence and
	// identifiers of allowances, charges and terms, and the card type of
	// a second payment reference (EN 16931 has one, BT-83).
	"PaymentMeans[]: cac:PayeeFinancialAccount/PaymentNote": true, "PaymentMeans[]: PaymentID": true,
	"AllowancesCharges[]: ID": true, "AllowancesCharges[]: SequenceNumeric": true, "PaymentTerms[]: ID": true,
}

var (
	indexRE = regexp.MustCompile(`\[\d+\]`)
	partyRE = regexp.MustCompile(`^(Seller|Buyer|Payee|SellerTaxRepresentative|ShipTo): `)
)

// unexpectedLoss returns the entries of Unmodeled that oioublKept does not
// list.
func unexpectedLoss(inv *invoice.Invoice) []string {
	var out []string
	for _, u := range inv.Unmodeled() {
		if !oioublKept[partyRE.ReplaceAllString(indexRE.ReplaceAllString(u, "[]"), "Party: ")] {
			out = append(out, u)
		}
	}
	return out
}

// TestReadOIOUBL reads an OIOUBL invoice with its Danish meaning: the
// total of the taxes (cbc:TaxExclusiveAmount) is the VAT amount, not the
// amount without VAT; the VAT categories are those of UNTDID 5305; the VAT
// of a line gives its category and rate.
func TestReadOIOUBL(t *testing.T) {
	inv := mustParse(t, readFile(t, dkInvoice))
	d := invoice.MustDecimal
	if inv.SpecificationID != "OIOUBL-2.1" || inv.BusinessProcess != "Procurement-BilSim-1.0" || inv.TypeCode != "380" {
		t.Errorf("BT-24 %q, BT-23 %q, BT-3 %q", inv.SpecificationID, inv.BusinessProcess, inv.TypeCode)
	}
	want := invoice.Totals{
		LineTotal: d("1350.00"), ChargeTotal: d("50.00"), TaxBasisTotal: d("1400.00"),
		TaxTotal: d("200.00"), GrandTotal: d("1600.00"), DuePayable: d("1600.00"),
	}
	if a, b := jsonOf(t, inv.Totals), jsonOf(t, want); a != b {
		t.Errorf("Totals:\n%s\nwant\n%s", a, b)
	}
	vat := []invoice.VATBreakdown{
		{CategoryCode: "S", Rate: d("25"), TaxableAmount: d("800.00"), TaxAmount: d("200.00")},
		{CategoryCode: "Z", Rate: d("0"), TaxableAmount: d("600.00"), TaxAmount: d("0.00")},
	}
	if a, b := jsonOf(t, inv.VATBreakdown), jsonOf(t, vat); a != b {
		t.Errorf("VATBreakdown:\n%s\nwant\n%s", a, b)
	}
	if c := inv.AllowancesCharges[0]; c.VATCategoryCode != "S" || !c.VATRate.Equal(d("25")) {
		t.Errorf("AllowancesCharges[0]: %s %s", c.VATCategoryCode, c.VATRate)
	}
	for i, w := range []string{"S", "S", "Z"} {
		if l := inv.Lines[i]; l.VATCategoryCode != w {
			t.Errorf("Lines[%d]: VAT category %q, want %q", i, l.VATCategoryCode, w)
		}
	}
	line := &invoice.DenmarkLine{TaxAmount: d("112.50"), Taxes: []invoice.DenmarkTax{{
		TaxableAmount: d("450.00"), TaxAmount: d("112.50"), CategoryCode: "StandardRated", Rate: d("25"),
		SchemeID: "63", SchemeName: "Moms",
	}}}
	if a, b := jsonOf(t, inv.Lines[0].Denmark), jsonOf(t, line); a != b {
		t.Errorf("Lines[0].Denmark:\n%s\nwant\n%s", a, b)
	}
	if !inv.Lines[0].VATRate.Equal(d("25")) {
		t.Errorf("Lines[0]: VAT rate %s", inv.Lines[0].VATRate)
	}
	if s := inv.Seller; s.VATID != "DK12345678" || s.Name != "Papirhuset ApS" {
		t.Errorf("Seller: VAT %q, name %q", s.VATID, s.Name)
	}
	if inv.Buyer.Name == "" {
		t.Error("no buyer name (BT-44)")
	}
	pm := inv.PaymentMeans[0]
	if pm.TypeCode != "42" || pm.PayeeProprietaryID != "0001234567" || pm.PayeeBIC != "7100" || pm.Denmark == nil || pm.Denmark.Channel != "DK:BANK" {
		t.Errorf("PaymentMeans[0]: %+v %+v", pm, pm.Denmark)
	}
	if inv.Denmark != nil {
		t.Errorf("Denmark: %+v, want nil without other tax", inv.Denmark)
	}
	if inv.Profile != invoice.ProfileUnknown {
		t.Errorf("profile %v", inv.Profile)
	}
	for _, name := range dkDocuments {
		inv := mustParse(t, readFile(t, name))
		if u := unexpectedLoss(inv); len(u) > 0 {
			t.Errorf("%s: unexpected loss %q", name, u)
		}
		if !inv.Totals.TaxBasisTotal.Equal(inv.Totals.LineTotal.Sub(inv.Totals.AllowanceTotal).Add(inv.Totals.ChargeTotal)) {
			t.Errorf("%s: BT-109 %s", name, inv.Totals.TaxBasisTotal)
		}
		if !inv.Totals.GrandTotal.Equal(inv.Totals.TaxBasisTotal.Add(inv.Totals.TaxTotal)) {
			t.Errorf("%s: BT-112 %s, BT-109 %s, BT-110 %s", name, inv.Totals.GrandTotal, inv.Totals.TaxBasisTotal, inv.Totals.TaxTotal)
		}
	}
}

// TestReadOIOUBLDocuments reads the credit notes, the documents in euros
// and the means of payment of OIOUBL: an inpayment form gives the
// remittance information (BT-83) as the Danish rules of Peppol BIS
// Billing 3.0 write it, and its creditor number (BT-84).
func TestReadOIOUBLDocuments(t *testing.T) {
	d := invoice.MustDecimal
	cn := mustParse(t, readFile(t, dkCreditNote))
	if cn.TypeCode != "381" || !cn.Totals.TaxTotal.Equal(d("112.50")) {
		t.Errorf("credit note: BT-3 %q, BT-110 %s", cn.TypeCode, cn.Totals.TaxTotal)
	}

	eur := mustParse(t, readFile(t, dkInvoiceEUR))
	if eur.Currency != "EUR" || eur.TaxCurrency != "DKK" || !eur.Totals.TaxTotal.Equal(d("200.00")) || !eur.Totals.TaxTotalInTaxCurrency.Equal(d("1492.00")) {
		t.Errorf("EUR: %s %s, BT-110 %s, BT-111 %s", eur.Currency, eur.TaxCurrency, eur.Totals.TaxTotal, eur.Totals.TaxTotalInTaxCurrency)
	}

	full := mustParse(t, readFile(t, dkInvoiceFull))
	if full.RemittanceInformation != "71#000000002026418" {
		t.Errorf("BT-83 %q", full.RemittanceInformation)
	}
	pm := full.PaymentMeans
	if len(pm) != 4 {
		t.Fatalf("%d payment means", len(pm))
	}
	if pm[1].TypeCode != "93" || pm[1].PayeeProprietaryID != "87654321" || pm[1].Denmark.Channel != "DK:FIK" {
		t.Errorf("FIK: %+v", pm[1])
	}
	if pm[2].PayeeIBAN != "DK0000000001234567" || pm[2].PayeeBIC != "XXXXDKKK" || pm[2].Denmark.Channel != "IBAN" {
		t.Errorf("IBAN: %+v", pm[2])
	}
	if pm[3].TypeCode != "50" || pm[3].Denmark.Channel != "DK:GIRO" || len(pm[3].Extensions) != 1 {
		t.Errorf("GIRO: %+v", pm[3])
	}
	if !full.Totals.PaidAmount.Equal(d("100.00")) || !full.Totals.DuePayable.Equal(d("1500.00")) {
		t.Errorf("BT-113 %s, BT-115 %s", full.Totals.PaidAmount, full.Totals.DuePayable)
	}
	if pt := full.PaymentTerms; len(pt) != 1 || pt[0].PaymentMeansID != "1" || !pt[0].PartialAmount.Equal(d("1500.00")) {
		t.Errorf("PaymentTerms: %+v", pt)
	}
}

// excise is a tax total of an excise duty, after the VAT tax total of
// dkInvoice.
const excise = `
  <cac:TaxTotal>
    <cbc:TaxAmount currencyID="DKK">%s</cbc:TaxAmount>
    <cac:TaxSubtotal>
      <cbc:TaxableAmount currencyID="DKK">300.00</cbc:TaxableAmount>
      <cbc:TaxAmount currencyID="DKK">30.00</cbc:TaxAmount>
      <cac:TaxCategory>
        <cbc:ID schemeAgencyID="320" schemeID="urn:oioubl:id:taxcategoryid-1.4">Excise</cbc:ID>
        <cbc:Percent>0</cbc:Percent>
        <cbc:PerUnitAmount currencyID="DKK">3.00</cbc:PerUnitAmount>
        <cbc:BaseUnitMeasure unitCode="LTR">1</cbc:BaseUnitMeasure>
        <cac:TaxScheme>
          <cbc:ID schemeAgencyID="320" schemeID="urn:oioubl:id:taxschemeid-1.5">9</cbc:ID>
          <cbc:Name>Afgift</cbc:Name>
          <cbc:TaxTypeCode listAgencyID="320" listID="urn:oioubl:codelist:taxtypecode-1.1">StandardRated</cbc:TaxTypeCode>
        </cac:TaxScheme>
      </cac:TaxCategory>
    </cac:TaxSubtotal>
  </cac:TaxTotal>
  <cac:LegalMonetaryTotal>`

// withExcise returns dkInvoice with the excise duty of 30.00 whose tax
// total is amount, and the total of the taxes tea.
func withExcise(t *testing.T, amount, tea string) []byte {
	s := string(readFile(t, dkInvoice))
	s = strings.Replace(s, "\n  <cac:LegalMonetaryTotal>", strings.Replace(excise, "%s", amount, 1), 1)
	s = strings.Replace(s, `<cbc:TaxExclusiveAmount currencyID="DKK">200.00</cbc:TaxExclusiveAmount>`,
		`<cbc:TaxExclusiveAmount currencyID="DKK">`+tea+`</cbc:TaxExclusiveAmount>`, 1)
	return []byte(strings.ReplaceAll(s, ">1600.00<", ">1630.00<"))
}

// TestReadOIOUBLTaxes reads the taxes other than VAT into
// Denmark.OtherTaxes, and the total of the taxes of an OIOUBL document: it
// is implied when it is the VAT plus the other taxes, the VAT amount when
// the document has no tax total, and kept otherwise.
func TestReadOIOUBLTaxes(t *testing.T) {
	d := invoice.MustDecimal
	inv := mustParse(t, withExcise(t, "30.00", "230.00"))
	want := &invoice.Denmark{OtherTaxes: []invoice.DenmarkTax{{
		TaxableAmount: d("300.00"), TaxAmount: d("30.00"), CategoryCode: "Excise", Rate: d("0"),
		PerUnitAmount: d("3.00"), BaseUnitMeasure: d("1"), BaseUnitCode: "LTR",
		SchemeID: "9", SchemeName: "Afgift", TaxTypeCode: "StandardRated",
	}}}
	if a, b := jsonOf(t, inv.Denmark), jsonOf(t, want); a != b {
		t.Errorf("Denmark:\n%s\nwant\n%s", a, b)
	}
	if !inv.Totals.TaxTotal.Equal(d("200.00")) || !inv.Totals.TaxBasisTotal.Equal(d("1400.00")) || !inv.Totals.GrandTotal.Equal(d("1630.00")) {
		t.Errorf("BT-110 %s, BT-109 %s, BT-112 %s", inv.Totals.TaxTotal, inv.Totals.TaxBasisTotal, inv.Totals.GrandTotal)
	}
	if len(inv.VATBreakdown) != 2 {
		t.Errorf("%d VAT breakdowns", len(inv.VATBreakdown))
	}
	if u := unexpectedLoss(inv); len(u) > 0 {
		t.Errorf("unexpected loss %q", u)
	}
	if got := inv.NationalData(); !slices.Contains(got, "EXT Denmark.OtherTaxes") {
		t.Errorf("NationalData %q", got)
	}

	for _, c := range []struct {
		amount, tea, kept string
	}{
		{"30.00", "200.00", "cac:LegalMonetaryTotal/TaxExclusiveAmount"},
		{"31.00", "230.00", "cac:TaxTotal/TaxAmount"},
	} {
		inv := mustParse(t, withExcise(t, c.amount, c.tea))
		if u := unexpectedLoss(inv); !slices.Equal(u, []string{c.kept}) {
			t.Errorf("tax %s, total %s: unexpected loss %q, want %q", c.amount, c.tea, u, c.kept)
		}
	}

	s := string(readFile(t, dkInvoice))
	i, j := strings.Index(s, "<cac:TaxTotal>"), strings.Index(s, "<cac:LegalMonetaryTotal>")
	inv = mustParse(t, []byte(s[:i]+s[j:]))
	if !inv.Totals.TaxTotal.Equal(d("200.00")) || len(inv.VATBreakdown) != 0 || len(unexpectedLoss(inv)) > 0 {
		t.Errorf("without tax total: BT-110 %s, %d VAT breakdowns, unexpected loss %q", inv.Totals.TaxTotal, len(inv.VATBreakdown), unexpectedLoss(inv))
	}

	// A VAT category without UNTDID 5305 code is read as it is, with the
	// attributes of its code list.
	s = strings.Replace(s, ">ZeroRated</cbc:ID>", ">Exempt</cbc:ID>", 1)
	inv = mustParse(t, []byte(s))
	if inv.VATBreakdown[1].CategoryCode != "Exempt" {
		t.Errorf("VATBreakdown[1]: %q", inv.VATBreakdown[1].CategoryCode)
	}
	if u := unexpectedLoss(inv); len(u) != 2 {
		t.Errorf("unexpected loss %q, want the attributes of the code", u)
	}
}

// TestWriteOIOUBL writes an OIOUBL invoice read by Parse in the EN 16931
// binding, which loses its Danish data in strict mode: Marshal does not
// write OIOUBL.
func TestWriteOIOUBL(t *testing.T) {
	inv := mustParse(t, readFile(t, dkInvoiceFull))
	if _, err := Marshal(inv, &MarshalOptions{CustomizationID: "OIOUBL-2.1"}); err == nil || !strings.Contains(err.Error(), "OIOUBL") {
		t.Errorf("CustomizationID OIOUBL-2.1: got %v, want an error", err)
	}
	out := string(mustMarshal(t, inv, nil))
	if !strings.Contains(out, "<cbc:CustomizationID>"+invoice.URNEN16931+"</cbc:CustomizationID>") || strings.Contains(out, "OIOUBL-") {
		t.Errorf("customization identifier of %.400s", out)
	}
	back := mustParse(t, []byte(out))
	if back.Denmark != nil || back.Lines[0].Denmark != nil || !back.Totals.TaxBasisTotal.Equal(inv.Totals.TaxBasisTotal) ||
		!back.Totals.TaxTotal.Equal(inv.Totals.TaxTotal) || back.RemittanceInformation != inv.RemittanceInformation {
		t.Errorf("read back: BT-109 %s, BT-110 %s, BT-83 %q", back.Totals.TaxBasisTotal, back.Totals.TaxTotal, back.RemittanceInformation)
	}

	_, err := Marshal(inv, &MarshalOptions{Strict: true})
	var le *LossError
	if !errors.As(err, &le) {
		t.Fatalf("strict: got %v, want the Danish data lost", err)
	}
	for _, term := range inv.NationalData() {
		if !slices.Contains(le.Terms, term) {
			t.Errorf("strict: %s not reported lost in %q", term, le.Terms)
		}
	}
}

// TestOIOUBLExamples reads the examples of invoices and credit notes of
// the archive of the OIOUBL schematron (FX_DK, conformance/fetch.sh)
// without unexpected loss, with a VAT amount (BT-110) that is the sum of
// the VAT breakdown.
func TestOIOUBLExamples(t *testing.T) {
	name := os.Getenv("FX_DK")
	if name == "" {
		t.Skip("FX_DK not set (conformance/fetch.sh)")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if path.Dir(f.Name) != "Eksempelfiler" || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		inv, err := Parse(data)
		if errors.Is(err, ErrNotUBL) {
			continue // the order, the catalogue, the reminder…
		}
		if err != nil {
			t.Errorf("%s: %v", f.Name, err)
			continue
		}
		if !invoice.IsOIOUBL(inv.SpecificationID) {
			t.Errorf("%s: specification identifier %q", f.Name, inv.SpecificationID)
		}
		n++
		if u := unexpectedLoss(inv); len(u) > 0 {
			t.Errorf("%s: unexpected loss %q", f.Name, u)
		}
		sum := invoice.Sum()
		for _, v := range inv.VATBreakdown {
			sum = sum.Add(v.TaxAmount)
		}
		if !inv.Totals.TaxTotal.Equal(sum) || !inv.Totals.GrandTotal.Equal(inv.Totals.TaxBasisTotal.Add(inv.Totals.TaxTotal)) {
			t.Errorf("%s: BT-110 %s, VAT breakdown %s, BT-109 %s, BT-112 %s", f.Name, inv.Totals.TaxTotal, sum, inv.Totals.TaxBasisTotal, inv.Totals.GrandTotal)
		}
	}
	if n != 5 {
		t.Errorf("%d OIOUBL examples, want 5", n)
	}
}

// FuzzParse checks that Parse does not panic, and that Marshal writes the
// invoices it reads into a document that reads back. The seeds are the
// OIOUBL documents, whose reading departs from the EN 16931 binding, and a
// CIUS-HR invoice.
func FuzzParse(f *testing.F) {
	for _, name := range append(slices.Clone(dkDocuments), hrInvoice) {
		f.Add(readFile(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := Parse(data)
		if inv == nil {
			return
		}
		var ie *IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		inv.Unmodeled()
		inv.NationalData()
		out, err := Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written document does not read back: %v\n%s", err, out)
		}
	})
}
