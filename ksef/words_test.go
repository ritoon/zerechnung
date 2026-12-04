package ksef

import (
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// TestInWords checks the amounts in words of P_12_2: the forms of the
// zloty and of the powers of one thousand, the teens, a negative amount and
// another currency.
func TestInWords(t *testing.T) {
	for _, c := range []struct{ amount, currency, want string }{
		{"0.00", "PLN", "zero złotych 00/100"},
		{"1", "PLN", "jeden złoty 00/100"},
		{"2.5", "PLN", "dwa złote 50/100"},
		{"5.05", "PLN", "pięć złotych 05/100"},
		{"12.00", "PLN", "dwanaście złotych 00/100"},
		{"21.00", "PLN", "dwadzieścia jeden złotych 00/100"},
		{"22.00", "PLN", "dwadzieścia dwa złote 00/100"},
		{"114.99", "PLN", "sto czternaście złotych 99/100"},
		{"1000.00", "PLN", "tysiąc złotych 00/100"},
		{"2004.10", "PLN", "dwa tysiące cztery złote 10/100"},
		{"3049.50", "PLN", "trzy tysiące czterdzieści dziewięć złotych 50/100"},
		{"12345.67", "PLN", "dwanaście tysięcy trzysta czterdzieści pięć złotych 67/100"},
		{"1000001.00", "PLN", "milion jeden złotych 00/100"},
		{"5000000.00", "PLN", "pięć milionów złotych 00/100"},
		{"2001000000.00", "PLN", "dwa miliardy milion złotych 00/100"},
		{"9999999999999999.99", "PLN", "dziewięć biliardów dziewięćset dziewięćdziesiąt dziewięć bilionów dziewięćset dziewięćdziesiąt dziewięć miliardów dziewięćset dziewięćdziesiąt dziewięć milionów dziewięćset dziewięćdziesiąt dziewięć tysięcy dziewięćset dziewięćdziesiąt dziewięć złotych 99/100"},
		{"-80.25", "PLN", "minus osiemdziesiąt złotych 25/100"},
		{"4579.50", "EUR", "cztery tysiące pięćset siedemdziesiąt dziewięć EUR 50/100"},
		{"17.125", "PLN", "siedemnaście złotych 13/100"},
		{"300.00", "", "trzysta 00/100"},
		{"-0.004", "PLN", "zero złotych 00/100"},
		{"10000000000000000", "PLN", ""},
	} {
		if got := inWords(invoice.MustDecimal(c.amount), c.currency); got != c.want {
			t.Errorf("inWords(%s, %s) = %q, want %q", c.amount, c.currency, got, c.want)
		}
	}
	if got := inWords(invoice.Decimal{}, "PLN"); got != "" {
		t.Errorf("inWords of no amount = %q", got)
	}
}

// FuzzInWords checks that inWords does not panic, that the words of an
// amount end with its hundredths, start with minus when it is negative once
// rounded, and that the amount of the opposite sign gives the same words,
// with minus before those of the negative amount.
func FuzzInWords(f *testing.F) {
	for _, s := range []string{"0", "1", "3049.50", "-80.25", "1000001", "12.345", "9999999999999999.99"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := invoice.ParseDecimal(s)
		if err != nil {
			return
		}
		got := inWords(d, currencyPLN)
		if got == "" {
			return
		}
		if neg := strings.HasPrefix(got, "minus "); neg != (d.Round(2).Sign() < 0) {
			t.Fatalf("inWords(%s) = %q", s, got)
		}
		if d.Round(2).IsZero() {
			return
		}
		r := d.Round(2).String()
		_, frac, _ := strings.Cut(r, ".")
		if frac = (frac + "00")[:2]; !strings.HasSuffix(got, " "+frac+"/100") {
			t.Fatalf("inWords(%s) = %q, without %s/100", s, got, frac)
		}
		pos, neg := inWords(d.Abs(), currencyPLN), inWords(d.Abs().Neg(), currencyPLN)
		if !strings.HasPrefix(neg, "minus ") || neg[len("minus "):] != pos {
			t.Fatalf("inWords(%s) = %q, inWords(-%s) = %q", d.Abs(), pos, d.Abs(), neg)
		}
	})
}
