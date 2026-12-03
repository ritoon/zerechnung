package ubl

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/verifactu"
)

// The UBL invoices of the public solution of the AEAT: a fictitious
// corrective invoice that holds every BT-ES and BG-ES of annex I of Orden
// HAC/1028/2026 that UBL 2.1 carries, and the example invoice of the AEAT
// (see testdata/NOTICE).
const (
	spfeInvoice = "testdata/spfe.ubl.xml"
	spfeAEAT    = "testdata/spfe-aeat.ubl.xml"
)

// lossTerms returns the sorted terms of the *LossError err.
func lossTerms(t *testing.T, err error) []string {
	t.Helper()
	var ue *LossError
	var ce *cii.LossError
	var fe *facturae.LossError
	switch {
	case errors.As(err, &ue):
		return slices.Sorted(slices.Values(ue.Terms))
	case errors.As(err, &ce):
		return slices.Sorted(slices.Values(ce.Terms))
	case errors.As(err, &fe):
		return slices.Sorted(slices.Values(fe.Terms))
	}
	t.Fatalf("got %v, want a *LossError", err)
	return nil
}

// TestReadSPFE reads the Spanish elements of annex I into the national
// blocks.
func TestReadSPFE(t *testing.T) {
	inv := mustParse(t, readFile(t, spfeInvoice))
	if u := inv.Unmodeled(); len(u) > 0 {
		t.Errorf("unmodeled %q", u)
	}
	if inv.Profile != invoice.ProfileEN16931 || invoice.EditionOf(inv.SpecificationID) != invoice.Edition2026 {
		t.Errorf("profile %v, edition %v", inv.Profile, invoice.EditionOf(inv.SpecificationID))
	}
	if !inv.CopyIndicator || inv.BusinessProcess != invoice.ProcessSPFE {
		t.Errorf("BT-ES-1 %v, BT-23 %q", inv.CopyIndicator, inv.BusinessProcess)
	}
	d := invoice.MustDecimal
	want := &invoice.Spain{
		ThirdParty:   &invoice.Party{Name: "Gestoría Ejemplo SL", TaxRegistrationID: "B00000067"},
		Withholdings: []invoice.SpainTax{{TaxableBase: d("1000.00"), Rate: d("15"), Amount: d("150.00"), Concept: "01"}},
		PaymentDate:  invoice.NewDate(2026, 11, 2),
		QR:           "https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?nif=B00000034&numserie=SPFE-2026-001&fecha=02-11-2026&importe=1271.87",
		QRType:       "VERIFACTU",
		Authorizations: []invoice.InvoicingAuthorization{
			{Reference: "AUT-2026-0042", Description: "Autorización de facturación"},
		},
		Rectification: &invoice.Rectification{
			Type: "R1", TypeDescription: "Error fundado en derecho",
			Mode: "S", ModeDescription: "Por sustitución",
			Amounts: []invoice.RectifiedAmount{{Code: "Base", Amount: d("1000.00")}, {Code: "Cuota", Amount: d("210.00")}},
		},
	}
	if a, b := jsonOf(t, inv.Spain), jsonOf(t, want); a != b {
		t.Errorf("Spain:\n%s\nwant\n%s", a, b)
	}
	if inv.Seller.TaxRegistrationID != "B00000034" || inv.Seller.VATID != "" || inv.Buyer.TaxRegistrationID != "A00000018" {
		t.Errorf("NIF: seller %q %q, buyer %q", inv.Seller.TaxRegistrationID, inv.Seller.VATID, inv.Buyer.TaxRegistrationID)
	}
	if len(inv.AdditionalDocuments) != 1 || inv.AdditionalDocuments[0].ID != "PED-2026-17" {
		t.Errorf("AdditionalDocuments: %+v", inv.AdditionalDocuments)
	}
	charge := &invoice.SpainChargeTax{Type: "IEE", TaxableBase: d("1000.00"), Rate: d("5.11269632"), Amount: d("51.13")}
	if ac := &inv.AllowancesCharges[0]; jsonOf(t, ac.Spain) != jsonOf(t, charge) || ac.VATCategoryCode != "S" {
		t.Errorf("AllowancesCharges[0]: %+v", ac)
	}
	if s := inv.Lines[0].AllowancesCharges[0].Spain; s == nil || jsonOf(t, s) != jsonOf(t, &invoice.SpainChargeTax{Type: "IMPTAS"}) {
		t.Errorf("Lines[0].AllowancesCharges[0].Spain: %+v", s)
	}
	lines := []*invoice.SpainLine{
		{
			Regimes:  []invoice.SpainRegime{{Tax: "IVA", Code: "01"}},
			Property: &invoice.SpainProperty{Reference: "0000000AA0000A0001AA", Situation: "01"},
		},
		{Regimes: []invoice.SpainRegime{{Tax: "IVA", Code: "01"}, {Tax: "IGIC", Code: "01"}}},
	}
	for i, want := range lines {
		if a, b := jsonOf(t, inv.Lines[i].Spain), jsonOf(t, want); a != b {
			t.Errorf("Lines[%d].Spain:\n%s\nwant\n%s", i, a, b)
		}
	}
	// The additional information of a line (INFO) is an item attribute.
	if a := inv.Lines[1].Item.Attributes; len(a) != 1 || a[0].Name != aeatLine+"INFO" || a[0].Value != "Servicio mensual" {
		t.Errorf("Lines[1].Item.Attributes: %+v", a)
	}
}

// TestWriteSPFE writes the invoice back as it was read. Another
// specification identifier loses the Spanish data, as CII does; Facturae
// carries the third party and the withholdings, not the rest.
func TestWriteSPFE(t *testing.T) {
	data := readFile(t, spfeInvoice)
	inv := mustParse(t, data)
	out := mustMarshal(t, inv, &MarshalOptions{Indent: true, Strict: true})
	if got, want := strings.Split(string(out), "\n"), strings.Split(string(data), "\n"); !slices.Equal(got, want) {
		for i := range min(len(got), len(want)) {
			if got[i] != want[i] {
				t.Errorf("line %d is %q, want %q", i+1, got[i], want[i])
				break
			}
		}
		t.Errorf("%d lines written, %d read", len(got), len(want))
	}
	roundTrip(t, spfeInvoice, inv)

	national := inv.NationalData()
	_, err := Marshal(inv, &MarshalOptions{Strict: true, CustomizationID: invoice.URNEN16931})
	want := slices.Sorted(slices.Values(append([]string{"EXT CopyIndicator", "EXT Buyer.TaxRegistrationID"}, national...)))
	if got := lossTerms(t, err); !slices.Equal(got, want) {
		t.Errorf("EN 16931: lost %q, want %q", got, want)
	}

	_, err = cii.Marshal(inv, &cii.MarshalOptions{Strict: true})
	got := lossTerms(t, err)
	for _, term := range national {
		if !slices.Contains(got, term) {
			t.Errorf("CII: %s not lost", term)
		}
	}

	out, err = facturae.Marshal(inv, &facturae.MarshalOptions{Strict: true})
	got = lossTerms(t, err)
	for _, term := range []string{
		"EXT Spain.PaymentDate", "EXT Spain.QR", "EXT Spain.QRType", "EXT Spain.Authorizations", "EXT Spain.Rectification",
		"EXT Spain.Withholdings.Concept", "EXT AllowancesCharges[0].Spain", "EXT Lines[0].AllowancesCharges[0].Spain",
		"EXT Lines[0].Spain.Regimes", "EXT Lines[0].Spain.Property", "EXT Lines[1].Spain.Regimes",
	} {
		if !slices.Contains(got, term) {
			t.Errorf("Facturae: %s not lost", term)
		}
	}
	for _, term := range []string{"EXT Spain.ThirdParty", "EXT Spain.Withholdings"} {
		if slices.Contains(got, term) {
			t.Errorf("Facturae: %s lost", term)
		}
	}
	if out != nil {
		t.Error("Facturae: output with Strict")
	}
}

// TestReadSPFEAEAT reads the example invoice of the AEAT. It is UBL 2.5:
// the elements that the edition 2026 of EN 16931 binds outside UBL 2.1 or
// outside the binding of the edition 2017, and the code list identifiers,
// are kept as extensions, and only them are lost when it is written back.
func TestReadSPFEAEAT(t *testing.T) {
	inv := mustParse(t, readFile(t, spfeAEAT))
	sp := inv.Spain
	if sp == nil || !strings.HasPrefix(sp.QR, "https://www2.agenciatributaria.gob.aeat/wlpl/TIKE-CONT/ValidarQR?fecha=05-10-2026&") || sp.QRType != "VERIFACTU" {
		t.Fatalf("Spain: %+v", sp)
	}
	if l := inv.Lines[0].Spain; l == nil || jsonOf(t, l.Regimes) != jsonOf(t, []invoice.SpainRegime{{Tax: "IVA", Code: "01"}}) {
		t.Errorf("Lines[0].Spain: %+v", l)
	}
	if inv.Seller.TaxRegistrationID != "xxxx" || inv.Buyer.TaxRegistrationID != "yyyy" || inv.CopyIndicator || len(inv.AdditionalDocuments) > 0 {
		t.Errorf("NIF %q %q, copy %v, documents %+v", inv.Seller.TaxRegistrationID, inv.Buyer.TaxRegistrationID, inv.CopyIndicator, inv.AdditionalDocuments)
	}
	want := []string{
		"cbc:DocumentCurrencyCode/@listID", "Annotation", "Seller: WebsiteURI",
		"PaymentMeans[0]: cbc:PaymentMeansCode/@listID", "PaymentMeans[0]: cac:PayeeFinancialAccount/cbc:ID/@schemeID",
		"PaymentTerms[0]: Amount", "PaymentTerms[0]: PaymentDueDate",
	}
	if got := inv.Unmodeled(); !slices.Equal(got, want) {
		t.Errorf("unmodeled %q, want %q", got, want)
	}
	_, err := Marshal(inv, &MarshalOptions{Strict: true})
	lost := make([]string, len(want))
	for i, u := range want {
		lost[i] = "EXT " + u
	}
	slices.Sort(lost)
	if got := lossTerms(t, err); !slices.Equal(got, lost) {
		t.Errorf("lost %q, want %q", got, lost)
	}
}

// TestSPFEVeriFactu writes the QR code of a VERI*FACTU invoice, built by
// package verifactu, and reads it back.
func TestSPFEVeriFactu(t *testing.T) {
	inv := mustParse(t, readFile(t, spfeInvoice))
	q, err := verifactu.ParseQR(inv.Spain.QR)
	if err != nil {
		t.Fatal(err)
	}
	if q.NIF != inv.Seller.TaxRegistrationID || q.Number != inv.Number || q.Date != inv.IssueDate || !q.Amount.Equal(inv.Totals.GrandTotal) {
		t.Errorf("QR %+v", q)
	}
	next := verifactu.QR{NIF: "B00000034", Number: "SPFE-2026-002", Date: invoice.NewDate(2026, 11, 3), Amount: invoice.MustDecimal("12.10"), Test: true}
	inv.Spain.QR = next.String()
	back := mustParse(t, mustMarshal(t, inv, nil))
	got, err := verifactu.ParseQR(back.Spain.QR)
	if err != nil || *got != next {
		t.Errorf("QR read back: %+v, %v", got, err)
	}
}

// TestSPFECreditNote writes a credit note, which has no place for the
// payment date and the withholdings.
func TestSPFECreditNote(t *testing.T) {
	inv := mustParse(t, readFile(t, spfeInvoice))
	inv.TypeCode = "381"
	_, err := Marshal(inv, &MarshalOptions{Strict: true})
	if got, want := lossTerms(t, err), []string{"EXT Spain.PaymentDate", "EXT Spain.Withholdings"}; !slices.Equal(got, want) {
		t.Errorf("lost %q, want %q", got, want)
	}
	out := string(mustMarshal(t, inv, nil))
	if !strings.Contains(out, "<CreditNote ") || strings.Contains(out, "PrepaidPayment") || strings.Contains(out, "WithholdingTaxTotal") {
		t.Error("credit note with a payment date or withholdings")
	}
	back := mustParse(t, []byte(out))
	want := *inv.Spain
	want.PaymentDate, want.Withholdings = invoice.Date{}, nil
	if a, b := jsonOf(t, back.Spain), jsonOf(t, &want); a != b {
		t.Errorf("Spain:\n%s\nwant\n%s", a, b)
	}
}

// TestSPFELosses reports the data that the UBL of the AEAT does not carry:
// the fields of the third party other than its name and identifiers, the
// Facturae data of the withholdings and the fields of the tax of a line
// charge other than its type.
func TestSPFELosses(t *testing.T) {
	inv := mustParse(t, readFile(t, spfeInvoice))
	tp := inv.Spain.ThirdParty
	tp.Address = invoice.Address{City: "Sevilla", CountryCode: "ES"}
	tp.VATID = "ESB00000067"
	inv.Spain.Withholdings[0].Type = "04"
	inv.Lines[0].AllowancesCharges[0].Spain.Rate = invoice.MustDecimal("1.5")
	_, err := Marshal(inv, &MarshalOptions{Strict: true})
	want := []string{"EXT Lines[0].AllowancesCharges[0].Spain.Rate", "EXT Spain.ThirdParty.Address", "EXT Spain.Withholdings.Type"}
	if got := lossTerms(t, err); !slices.Equal(got, want) {
		t.Errorf("lost %q, want %q", got, want)
	}
	back := mustParse(t, mustMarshal(t, inv, nil))
	if p := back.Spain.ThirdParty; p.VATID != tp.VATID || p.TaxRegistrationID != tp.TaxRegistrationID || p.Name != tp.Name {
		t.Errorf("ThirdParty read back: %+v", p)
	}
}

// TestSPFEKept keeps as extensions what does not have the form of annex I,
// and reads the codes of lists L8 and L10 without their qualifier.
func TestSPFEKept(t *testing.T) {
	data := string(readFile(t, spfeInvoice))
	edit := func(old, new string) *invoice.Invoice {
		t.Helper()
		if !strings.Contains(data, old) {
			t.Fatalf("%q not found", old)
		}
		return mustParse(t, []byte(strings.Replace(data, old, new, 1)))
	}

	inv := edit("<cbc:ID>urn:aeat:names:specification:schema:QR</cbc:ID>", "<cbc:ID>QR</cbc:ID>")
	if inv.Spain.QRType != "VERIFACTU" || len(inv.AdditionalDocuments) != 1 {
		t.Errorf("unqualified QR: %+v", inv.AdditionalDocuments)
	}
	inv = edit("<cbc:Name>urn:aeat:names:specification:schema:lin:RCAT</cbc:Name>", "<cbc:Name>RCAT</cbc:Name>")
	if inv.Lines[0].Spain.Property == nil {
		t.Error("unqualified RCAT not read")
	}

	// A second QR code is an additional document.
	qr := data[strings.Index(data, "  <cac:AdditionalDocumentReference>\n    <cbc:ID>urn:aeat:names:specification:schema:QR"):]
	qr = qr[:strings.Index(qr, "</cac:AdditionalDocumentReference>\n")+len("</cac:AdditionalDocumentReference>\n")]
	inv = edit(qr, qr+qr)
	if len(inv.AdditionalDocuments) != 2 || inv.AdditionalDocuments[1].ID != aeatSchema+aeatQR {
		t.Errorf("second QR: %+v", inv.AdditionalDocuments)
	}

	// Another service type is no third party.
	inv = edit("<cbc:ServiceTypeCode>FacturaciónPorTercero</cbc:ServiceTypeCode>", "<cbc:ServiceTypeCode>Otro</cbc:ServiceTypeCode>")
	if inv.Spain.ThirdParty != nil || len(inv.Seller.Extensions) != 1 {
		t.Errorf("other service type: %+v, %+v", inv.Spain.ThirdParty, inv.Seller.Extensions)
	}

	// An amount of the cac:TaxTotal of a charge that is not the one of its
	// subtotal is kept, as is a total of the withholdings that is not their
	// sum.
	inv = edit(`<cbc:TaxAmount currencyID="EUR">51.13</cbc:TaxAmount>`, `<cbc:TaxAmount currencyID="EUR">51.14</cbc:TaxAmount>`)
	if ac := inv.AllowancesCharges[0]; len(ac.Extensions) != 1 || !ac.Spain.Amount.Equal(invoice.MustDecimal("51.13")) {
		t.Errorf("charge tax total: %+v %+v", ac.Spain, ac.Extensions)
	}
	inv = edit(`<cbc:TaxAmount currencyID="EUR">150.00</cbc:TaxAmount>`, `<cbc:TaxAmount currencyID="EUR">150.01</cbc:TaxAmount>`)
	if len(inv.Spain.Withholdings) != 1 || len(inv.Unmodeled()) != 1 {
		t.Errorf("withholding total: %q", inv.Unmodeled())
	}

	// Without the identifier of the public solution, the Spanish data is
	// kept as extensions.
	inv = edit(invoice.URNSPFE, invoice.URNEN16931)
	if inv.Spain != nil || inv.Lines[0].Spain != nil || inv.AllowancesCharges[0].Spain != nil || inv.CopyIndicator || len(inv.Unmodeled()) == 0 {
		t.Errorf("EN 16931: Spain %+v, unmodeled %q", inv.Spain, inv.Unmodeled())
	}
}

func ExampleMarshal_spfe() {
	inv := &invoice.Invoice{
		SpecificationID: invoice.URNSPFE,
		Number:          "SPFE-1",
		IssueDate:       invoice.NewDate(2026, 11, 2),
		TypeCode:        "380",
		Currency:        "EUR",
		Seller:          invoice.Party{Name: "Vendedor SL", TaxRegistrationID: "B00000034"},
		Lines: []invoice.Line{{
			ID: "1", Item: invoice.Item{Name: "Servicio"},
			Spain: &invoice.SpainLine{Regimes: []invoice.SpainRegime{{Tax: "IVA", Code: "01"}}},
		}},
		Spain: &invoice.Spain{QR: "https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?nif=B00000034&numserie=SPFE-1&fecha=02-11-2026&importe=121.00", QRType: "VERIFACTU"},
	}
	out, err := Marshal(inv, &MarshalOptions{Indent: true, Strict: true})
	if err != nil {
		panic(err)
	}
	s := string(out)
	fmt.Println(strings.TrimSpace(s[strings.Index(s, "<cbc:CustomizationID>"):strings.Index(s, "<cbc:IssueDate>")]))
	fmt.Println(strings.Contains(s, "<cbc:ID>urn:aeat:names:specification:schema:QR</cbc:ID>"), strings.Contains(s, "<cbc:ValueQualifier>IVA</cbc:ValueQualifier>"))
	// Output:
	// <cbc:CustomizationID>urn:cen.eu:en16931:2026#conformant#urn:aeat.es:spfe:1.0.0:extended</cbc:CustomizationID>
	//   <cbc:ProfileID>urn:aeat:names:specification:schema:profile:B2B</cbc:ProfileID>
	//   <cbc:ID>SPFE-1</cbc:ID>
	//   <cbc:CopyIndicator>false</cbc:CopyIndicator>
	// true true
}
