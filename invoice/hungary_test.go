package invoice

import (
	"reflect"
	"testing"
)

// TestHungarianTaxNumber checks the formatting and splitting of the
// Hungarian tax numbers: taxpayer identifier, VAT code and county code.
func TestHungarianTaxNumber(t *testing.T) {
	for _, c := range []struct{ id, vat, county, want string }{
		{"12345678", "2", "41", "12345678-2-41"},
		{"12345678", "2", "", "12345678-2"},
		{"12345678", "", "", "12345678"},
		{"12345678", "", "41", "12345678--41"},
	} {
		if got := FormatHungarianTaxNumber(c.id, c.vat, c.county); got != c.want {
			t.Errorf("FormatHungarianTaxNumber(%q, %q, %q) = %q, want %q", c.id, c.vat, c.county, got, c.want)
		}
		id, vat, county, ok := SplitHungarianTaxNumber(c.want)
		if !ok || id != c.id || vat != c.vat || county != c.county {
			t.Errorf("SplitHungarianTaxNumber(%q) = %q, %q, %q, %v", c.want, id, vat, county, ok)
		}
	}
	for s, want := range map[string][3]string{
		"12345678241": {"12345678", "2", "41"},
		"HU12345678":  {"12345678", "", ""},
		" 12345678 ":  {"12345678", "", ""},
	} {
		id, vat, county, ok := SplitHungarianTaxNumber(s)
		if !ok || [3]string{id, vat, county} != want {
			t.Errorf("SplitHungarianTaxNumber(%q) = %q, %q, %q, %v; want %q", s, id, vat, county, ok, want)
		}
	}
	for _, s := range []string{"", "1234567", "123456789", "12345678-23-41", "12345678-2-4", "12345678-2-41-1", "1234567a-2-41", "DE123456789", "201/113/40209"} {
		if _, _, _, ok := SplitHungarianTaxNumber(s); ok {
			t.Errorf("SplitHungarianTaxNumber(%q) ok", s)
		}
	}
}

// TestNationalDataHungary checks that NationalData lists the Hungarian
// blocks.
func TestNationalDataHungary(t *testing.T) {
	var inv Invoice
	inv.Hungary = &Hungary{Category: "SIMPLIFIED"}
	inv.Buyer.Hungary = &HungaryParty{VATStatus: "DOMESTIC"}
	inv.SellerTaxRepresentative = &Party{Hungary: &HungaryParty{BankAccount: "12345678-12345678"}}
	inv.Lines = []Line{{}, {Hungary: &HungaryLine{VAT: HungaryVATRate{Content: MustDecimal("0.2126")}}}}
	inv.VATBreakdown = []VATBreakdown{{Hungary: &HungaryVAT{GrossAmount: MustDecimal("127")}}}
	want := []string{"EXT Hungary.Category", "EXT Buyer.Hungary.VATStatus", "EXT SellerTaxRepresentative.Hungary.BankAccount",
		"EXT Lines[1].Hungary.VAT", "EXT VATBreakdown[0].Hungary.GrossAmount"}
	if got := inv.NationalData(); !reflect.DeepEqual(got, want) {
		t.Errorf("NationalData = %q, want %q", got, want)
	}
	if (&Party{Hungary: &HungaryParty{}}).IsZero() {
		t.Error("a party with a Hungarian block is zero")
	}
}
