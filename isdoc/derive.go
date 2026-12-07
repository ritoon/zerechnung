package isdoc

import "github.com/ritoon/zerechnung/invoice"

// The values that Parse and Marshal both derive, so that an invoice written
// by Marshal reads back to the same invoice: Parse keeps in the national
// blocks only the values that differ from them.

var (
	one     = invoice.DecimalFromInt(1)
	hundred = invoice.DecimalFromInt(100)
)

// rates converts the amounts in the currency of the invoice to the local
// currency, for an invoice in a foreign currency.
type rates struct {
	foreign   bool
	curr, ref invoice.Decimal // CurrRate and RefCurrRate, 1 when not given
}

// local converts d to the local currency, rounded to the cent: d is the
// amount of an invoice in a foreign currency, at the rate CurrRate for
// RefCurrRate units.
func (x rates) local(d invoice.Decimal) invoice.Decimal {
	if !d.IsSet() {
		return d
	}
	v := d.Mul(x.curr)
	if !x.ref.Equal(one) {
		return trim(v.Div(x.ref, 2))
	}
	return trim(v.Round(min(v.Scale(), 2)))
}

// localPrice converts the unit price d to the local currency, with at most
// six decimals.
func (x rates) localPrice(d invoice.Decimal) invoice.Decimal {
	if !d.IsSet() {
		return d
	}
	v := d.Mul(x.curr)
	if !x.ref.Equal(one) {
		v = v.Div(x.ref, 6)
	}
	return trim(v.Round(min(v.Scale(), 6)))
}

// trim removes the trailing zeros of the decimals of d: 121.00 becomes 121.
func trim(d invoice.Decimal) invoice.Decimal {
	if !d.IsSet() {
		return d
	}
	c, s := d.Coef(), d.Scale()
	if !invoice.NewDecimal(c, s).Equal(d) {
		return d // beyond 64 bits
	}
	for s > 0 && c%10 == 0 {
		c /= 10
		s--
	}
	return invoice.NewDecimal(c, s)
}

// sum adds b to a, absent values counting as zero, and returns an absent
// value when both are absent.
func sum(a, b invoice.Decimal) invoice.Decimal {
	if !a.IsSet() {
		return b
	}
	if !b.IsSet() {
		return a
	}
	return a.Add(b)
}

// zero returns d, or 0 when it is absent.
func zero(d invoice.Decimal) invoice.Decimal {
	if d.IsSet() {
		return d
	}
	return invoice.DecimalFromInt(0)
}

// vat returns the VAT of the amount net at the rate (a percentage), rounded
// to the cent.
func vat(net, rate invoice.Decimal) invoice.Decimal {
	if !rate.IsSet() || !net.IsSet() {
		return invoice.DecimalFromInt(0)
	}
	v := net.Mul(rate).Div(hundred, 2)
	return v
}

// withVAT returns the amount net with its VAT at the rate, as Marshal writes
// the amount with VAT of a line when the national block leaves it empty.
func withVAT(net, rate invoice.Decimal) invoice.Decimal {
	if !net.IsSet() {
		return net
	}
	return trim(net.Add(vat(net, rate)))
}

// priceWithVAT returns the unit price p with its VAT at the rate, exactly.
func priceWithVAT(p, rate invoice.Decimal) invoice.Decimal {
	if !p.IsSet() {
		return p
	}
	if !rate.IsSet() {
		return p
	}
	return trim(p.Mul(hundred.Add(rate)).Div(hundred, p.Scale()+rate.Scale()+2))
}

// unitPrice returns the net price of a line of an invoice in a foreign
// currency, which ISDOC gives only in the local currency: its net amount
// divided by its quantity, with at most six decimals.
func unitPrice(net, qty invoice.Decimal) invoice.Decimal {
	if !net.IsSet() {
		return net
	}
	if qty.IsZero() {
		return net
	}
	return trim(net.Div(qty, 6))
}

// The types of document (DocumentType) and the type codes (BT-3, UNTDID
// 1001) that Parse gives them.
var documentTypeCodes = map[string]string{
	"1": "380", // invoice
	"2": "381", // credit note
	"3": "383", // debit note
	"4": "386", // proforma invoice without VAT, an advance payment
	"5": "386", // tax document on a received advance payment
	"6": "381", // credit note of a tax document on an advance payment
	"7": "380", // simplified tax document
}

// documentType returns the type of document that Marshal writes for the
// type code tc when the national block gives none.
func documentType(tc string) string {
	switch tc {
	case "381", "81", "83", "261", "262", "296", "308", "396", "420", "458", "532":
		return "2"
	case "383":
		return "3"
	case "386":
		return "4"
	}
	return "1"
}

// category returns the VAT category that Parse derives for an amount at the
// rate: O outside the scope of VAT, AE under the domestic reverse charge, S
// at a positive rate, E at a zero rate.
func category(applicable, reverse bool, rate invoice.Decimal) string {
	switch {
	case !applicable:
		return "O"
	case reverse:
		return "AE"
	case rate.Sign() > 0:
		return "S"
	}
	return "E"
}
