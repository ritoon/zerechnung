package ksef

import (
	"strings"

	"github.com/ritoon/zerechnung/invoice"
)

// The Polish words of the numbers below one thousand.
var (
	plUnits    = [...]string{"zero", "jeden", "dwa", "trzy", "cztery", "pięć", "sześć", "siedem", "osiem", "dziewięć"}
	plTeens    = [...]string{"dziesięć", "jedenaście", "dwanaście", "trzynaście", "czternaście", "piętnaście", "szesnaście", "siedemnaście", "osiemnaście", "dziewiętnaście"}
	plTens     = [...]string{"", "", "dwadzieścia", "trzydzieści", "czterdzieści", "pięćdziesiąt", "sześćdziesiąt", "siedemdziesiąt", "osiemdziesiąt", "dziewięćdziesiąt"}
	plHundreds = [...]string{"", "sto", "dwieście", "trzysta", "czterysta", "pięćset", "sześćset", "siedemset", "osiemset", "dziewięćset"}
)

// plScales are the words of the powers of one thousand, from 10^3 to 10^15,
// in their three grammatical forms (see plForm).
var plScales = [...][3]string{
	{"tysiąc", "tysiące", "tysięcy"},
	{"milion", "miliony", "milionów"},
	{"miliard", "miliardy", "miliardów"},
	{"bilion", "biliony", "bilionów"},
	{"biliard", "biliardy", "biliardów"},
}

// plZloty is the word of the zloty in its three grammatical forms.
var plZloty = [3]string{"złoty", "złote", "złotych"}

// plForm returns the grammatical form of a noun counted by n: 0 for one
// (tysiąc), 1 for a number ending in 2 to 4 but 12 to 14 (tysiące), 2 for
// the others (tysięcy).
func plForm(n uint64) int {
	switch {
	case n == 1:
		return 0
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return 1
	}
	return 2
}

// plBelowThousand appends the words of n, between 1 and 999, to words.
func plBelowThousand(words []string, n uint64) []string {
	if h := n / 100; h > 0 {
		words = append(words, plHundreds[h])
	}
	switch rest := n % 100; {
	case rest >= 20:
		words = append(words, plTens[rest/10])
		if rest%10 > 0 {
			words = append(words, plUnits[rest%10])
		}
	case rest >= 10:
		words = append(words, plTeens[rest-10])
	case rest > 0:
		words = append(words, plUnits[rest])
	}
	return words
}

// plNumber returns the Polish words of n, a whole number below 10^18.
func plNumber(n uint64) string {
	if n == 0 {
		return plUnits[0]
	}
	// The groups of three digits, the lowest first.
	var groups []uint64
	for v := n; v > 0; v /= 1000 {
		groups = append(groups, v%1000)
	}
	var words []string
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		if g == 0 {
			continue
		}
		if i == 0 {
			words = plBelowThousand(words, g)
			continue
		}
		if g != 1 {
			// One thousand is "tysiąc", not "jeden tysiąc".
			words = plBelowThousand(words, g)
		}
		words = append(words, plScales[i-1][plForm(g)])
	}
	return strings.Join(words, " ")
}

// inWords returns the amount d in words, as P_12_2 of a VAT RR invoice
// gives it: the zlotys in Polish words with the declined word złoty, or the
// units in Polish words followed by the currency code, and the hundredths
// in digits over 100, for example "trzy tysiące czterdzieści dziewięć
// złotych 50/100"; a negative amount, the difference of a correction,
// starts with "minus" unless it rounds to zero. It returns "" when d is not set or has more than 16
// digits before the decimal point, which the amount (TKwotowy) cannot.
func inWords(d invoice.Decimal, currency string) string {
	if !d.IsSet() {
		return ""
	}
	sign, d := "", d.Round(2)
	if d.Sign() < 0 {
		sign, d = "minus ", d.Neg()
	}
	s := d.String()
	whole, frac, _ := strings.Cut(s, ".")
	frac = (frac + "00")[:2]
	if len(whole) > 16 {
		return ""
	}
	var n uint64
	for _, c := range whole {
		n = n*10 + uint64(c-'0')
	}
	words := []string{plNumber(n)}
	switch {
	case currency == currencyPLN:
		words = append(words, plZloty[plForm(n)])
	case currency != "":
		words = append(words, currency)
	}
	return sign + strings.Join(append(words, frac+"/100"), " ")
}
