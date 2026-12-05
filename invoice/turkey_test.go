package invoice

import (
	"reflect"
	"testing"
)

// TestNationalDataTurkey checks that NationalData lists the Turkish blocks
// and that the values that hold one are not zero.
func TestNationalDataTurkey(t *testing.T) {
	var inv Invoice
	inv.Turkey = &Turkey{ProfileID: "TICARIFATURA", Withholding: []TurkeyTax{{TypeCode: "602"}}}
	inv.Seller.Turkey = &TurkeyParty{TaxOffice: "Kadıköy"}
	inv.ShipTo = &Party{Turkey: &TurkeyParty{Address: TurkeyAddress{CitySubdivision: "Çankaya"}}}
	inv.AdditionalDocuments = []AdditionalDocument{{Turkey: &TurkeyAttachment{DocumentType: "XSLT"}}}
	inv.Lines = []Line{{}, {Turkey: &TurkeyLine{BrandName: "Marka"}}}
	inv.VATBreakdown = []VATBreakdown{{Turkey: &TurkeyVAT{ExemptionReasonCode: "301"}}}
	want := []string{"EXT Turkey.ProfileID", "EXT Turkey.Withholding", "EXT Seller.Turkey.TaxOffice", "EXT ShipTo.Turkey.Address",
		"EXT AdditionalDocuments[0].Turkey.DocumentType", "EXT Lines[1].Turkey.BrandName",
		"EXT VATBreakdown[0].Turkey.ExemptionReasonCode"}
	if got := inv.NationalData(); !reflect.DeepEqual(got, want) {
		t.Errorf("NationalData = %q, want %q", got, want)
	}
	if (&Party{Turkey: &TurkeyParty{}}).IsZero() {
		t.Error("a party with a Turkish block is zero")
	}
}

// TestTurkeyPersonName checks the name of a person, its parts separated by
// spaces.
func TestTurkeyPersonName(t *testing.T) {
	for _, tc := range []struct {
		p    TurkeyPerson
		want string
	}{
		{TurkeyPerson{FirstName: "Ayşe", FamilyName: "Yılmaz"}, "Ayşe Yılmaz"},
		{TurkeyPerson{FirstName: "Ali", MiddleName: "Rıza", FamilyName: "Kaya"}, "Ali Rıza Kaya"},
		{TurkeyPerson{FamilyName: "Kaya"}, "Kaya"},
		{TurkeyPerson{}, ""},
	} {
		if got := tc.p.Name(); got != tc.want {
			t.Errorf("%+v.Name() = %q, want %q", tc.p, got, tc.want)
		}
	}
}
