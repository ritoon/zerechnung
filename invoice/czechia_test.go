package invoice

import (
	"reflect"
	"slices"
	"testing"
)

// TestNationalDataCzechia checks that NationalData lists the Czech blocks
// and that the values that hold one are not zero.
func TestNationalDataCzechia(t *testing.T) {
	var inv Invoice
	inv.Czechia = &Czechia{DocumentType: "5", CurrRate: MustDecimal("25.1"), SellerSupplier: &Party{Name: "Výrobce"}}
	inv.Seller.Czechia = &CzechiaParty{UserID: "000001", BuildingNumber: "12"}
	inv.Buyer.Czechia = &CzechiaParty{Register: &CzechiaRegister{Preformatted: "C 1234 vedená u Městského soudu v Praze"}}
	inv.ShipTo = &Party{Czechia: &CzechiaParty{TaxSchemes: []CzechiaTaxScheme{{CompanyID: "CZ12345678", TaxScheme: "VAT"}}}}
	inv.PaymentMeans = []PaymentMeans{{Czechia: &CzechiaPayment{ConstantSymbol: "0308"}}}
	inv.AdditionalDocuments = []AdditionalDocument{{Czechia: &CzechiaAttachment{Preview: true}}}
	inv.Lines = []Line{{}, {Czechia: &CzechiaLine{VATNote: "Osvobozeno", StoreBatches: []CzechiaStoreBatch{{Name: "Šarže 1"}}}}}
	inv.VATBreakdown = []VATBreakdown{{Czechia: &CzechiaVAT{AlreadyClaimedTaxAmount: MustDecimal("21")}}}
	want := []string{"EXT Czechia.DocumentType", "EXT Czechia.CurrRate", "EXT Czechia.SellerSupplier",
		"EXT Seller.Czechia.UserID", "EXT Seller.Czechia.BuildingNumber", "EXT Buyer.Czechia.Register",
		"EXT ShipTo.Czechia.TaxSchemes", "EXT PaymentMeans[0].Czechia.ConstantSymbol",
		"EXT AdditionalDocuments[0].Czechia.Preview", "EXT Lines[1].Czechia.VATNote", "EXT Lines[1].Czechia.StoreBatches",
		"EXT VATBreakdown[0].Czechia.AlreadyClaimedTaxAmount"}
	if got := inv.NationalData(); !reflect.DeepEqual(got, want) {
		t.Errorf("NationalData = %q, want %q", got, want)
	}
	if (&Party{Czechia: &CzechiaParty{}}).IsZero() {
		t.Error("a party with a Czech block is zero")
	}
}

// TestUnmodeledCzechia checks that Unmodeled lists the extensions of the
// parties of the Czech block of the invoice.
func TestUnmodeledCzechia(t *testing.T) {
	inv := &Invoice{Czechia: &Czechia{
		SellerSupplier: &Party{Extensions: []Extension{{Path: "Party", XML: "<Signature/>"}}},
		BuyerCustomer:  &Party{Extensions: []Extension{{Attr: "languageID", Value: "cs"}}},
	}}
	want := []string{"Czechia.SellerSupplier: Party/Signature", "Czechia.BuyerCustomer: @languageID"}
	if got := inv.Unmodeled(); !slices.Equal(got, want) {
		t.Errorf("Unmodeled = %q, want %q", got, want)
	}
}
