package invoice

import (
	"reflect"
	"testing"
)

// TestNationalDataTurkey checks that NationalData lists the Turkish blocks
// and that the values that hold one are not zero.
func TestNationalDataTurkey(t *testing.T) {
	var inv Invoice
	inv.Turkey = &Turkey{ProfileID: "TICARIFATURA", PeriodEndTime: "07:30:00", Withholding: []TurkeyTax{{TypeCode: "602"}}}
	inv.Seller.Turkey = &TurkeyParty{TaxOffice: "Kadıköy"}
	inv.Buyer.Turkey = &TurkeyParty{Person: &TurkeyPerson{IdentityDocument: &TurkeyIdentityDocument{ID: "P1234567"}}}
	inv.ShipTo = &Party{Turkey: &TurkeyParty{Address: TurkeyAddress{CitySubdivision: "Çankaya"}}}
	inv.AdditionalDocuments = []AdditionalDocument{{Turkey: &TurkeyAttachment{DocumentType: "XSLT"}}}
	inv.Lines = []Line{{}, {Turkey: &TurkeyLine{BrandName: "Marka", Instances: []TurkeyItemInstance{{SerialID: "45225"}}}}}
	inv.VATBreakdown = []VATBreakdown{{Turkey: &TurkeyVAT{ExemptionReasonCode: "301", NoTypeCode: true}}}
	want := []string{"EXT Turkey.ProfileID", "EXT Turkey.PeriodEndTime", "EXT Turkey.Withholding", "EXT Seller.Turkey.TaxOffice",
		"EXT Buyer.Turkey.Person", "EXT ShipTo.Turkey.Address", "EXT AdditionalDocuments[0].Turkey.DocumentType",
		"EXT Lines[1].Turkey.BrandName", "EXT Lines[1].Turkey.Instances", "EXT VATBreakdown[0].Turkey.ExemptionReasonCode",
		"EXT VATBreakdown[0].Turkey.NoTypeCode"}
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
