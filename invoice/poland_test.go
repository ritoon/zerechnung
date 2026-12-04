package invoice

import (
	"reflect"
	"testing"
)

// TestNationalDataPoland checks that NationalData lists the Polish blocks
// and that the values that hold one are not zero.
func TestNationalDataPoland(t *testing.T) {
	var inv Invoice
	inv.Poland = &Poland{Kind: "KOR", PaidDate: NewDate(2026, 2, 15)}
	inv.Buyer.Poland = &PolandParty{LocalGovernment: true}
	inv.Payee = &Party{Poland: &PolandParty{EORI: "PL123456789000000"}}
	inv.PrecedingInvoices = []DocumentReference{{ID: "FV/1", Poland: &PolandReference{KSeFNumber: "9999999999-20230908-8BEF280C8D35-4D"}}}
	inv.Lines = []Line{{}, {Poland: &PolandLine{GTU: "GTU_07", Before: true}}}
	inv.VATBreakdown = []VATBreakdown{{Poland: &PolandVAT{TaxAmountPLN: MustDecimal("23")}}}
	want := []string{"EXT Poland.Kind", "EXT Poland.PaidDate", "EXT Buyer.Poland.LocalGovernment", "EXT Payee.Poland.EORI",
		"EXT PrecedingInvoices[0].Poland.KSeFNumber", "EXT Lines[1].Poland.GTU", "EXT Lines[1].Poland.Before",
		"EXT VATBreakdown[0].Poland.TaxAmountPLN"}
	if got := inv.NationalData(); !reflect.DeepEqual(got, want) {
		t.Errorf("NationalData = %q, want %q", got, want)
	}
	if (&Party{Poland: &PolandParty{}}).IsZero() {
		t.Error("a party with a Polish block is zero")
	}
	if (&DocumentReference{Poland: &PolandReference{}}).IsZero() {
		t.Error("a reference with a Polish block is zero")
	}
}
