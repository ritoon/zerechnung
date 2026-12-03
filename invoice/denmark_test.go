package invoice

import (
	"reflect"
	"testing"
)

// TestVATCategoryFromOIOUBL checks the UNTDID 5305 codes of the VAT
// categories of OIOUBL (code list urn:oioubl:id:taxcategoryid, version 1.4).
func TestVATCategoryFromOIOUBL(t *testing.T) {
	for code, want := range map[string]string{
		"StandardRated": VATStandard, "ZeroRated": VATZeroRated, "ReverseCharge": VATReverseCharge,
		"B": "B", "M": "M", "L": "L", "K": "K", "O": "O", "G": "G",
		"Excise": "", "3010": "", "S": "", "standardrated": "", "": "",
	} {
		got, ok := VATCategoryFromOIOUBL(code)
		if got != want || ok != (want != "") {
			t.Errorf("VATCategoryFromOIOUBL(%q) = %q, %v; want %q", code, got, ok, want)
		}
	}
	for id, want := range map[string]bool{
		"OIOUBL-2.1": true, " OIOUBL-2.02\n": true, "OIOUBL-2.01": true,
		"urn:cen.eu:en16931:2017": false, "oioubl-2.1": false, "": false,
	} {
		if IsOIOUBL(id) != want {
			t.Errorf("IsOIOUBL(%q) = %v", id, !want)
		}
	}
}

// TestNationalDataDenmark checks that NationalData lists the Danish blocks.
func TestNationalDataDenmark(t *testing.T) {
	var inv Invoice
	inv.Denmark = &Denmark{OtherTaxes: []DenmarkTax{{SchemeID: "9"}}}
	inv.Lines = []Line{{}, {Denmark: &DenmarkLine{TaxAmount: MustDecimal("12.50")}}}
	inv.PaymentMeans = []PaymentMeans{{Denmark: &DenmarkPayment{Channel: "DK:FIK"}}}
	want := []string{"EXT Denmark.OtherTaxes", "EXT Lines[1].Denmark.TaxAmount", "EXT PaymentMeans[0].Denmark.Channel"}
	if got := inv.NationalData(); !reflect.DeepEqual(got, want) {
		t.Errorf("NationalData = %q, want %q", got, want)
	}
}
