package ticketbai

import (
	"errors"
	"strconv"
)

// linkLength is the number of characters of the signature value of the
// previous invoice that the link holds: "the SignatureValue field in the
// TBAI file of the previous invoice will be truncated to the first hundred
// characters" (Functional and technical specifications of the TicketBAI
// system, version 1.1, section 2.1).
const linkLength = 100

// Chain links inv to prev, the invoice that the same issuer issued with
// the TicketBAI software just before it: Previous takes the series, the
// number and the issue date of prev, and the first 100 characters of the
// value of its signature. A nil prev makes inv the first invoice of its
// chain, without link. Chain fails when prev has no signature value: sign
// the file of prev and read it with Parse, or set its SignatureValue.
func (inv *Invoice) Chain(prev *Invoice) error {
	if prev == nil {
		inv.Previous = nil
		return nil
	}
	if prev.SignatureValue == "" {
		return errors.New("ticketbai: the previous invoice has no signature value, of which the link is made")
	}
	sig := prev.SignatureValue
	if len(sig) > linkLength {
		sig = sig[:linkLength]
	}
	inv.Previous = &Link{Series: prev.Series, Number: prev.Number, Date: prev.Date, Signature: sig}
	return nil
}

// ChainError reports a break of the chain of invoices that VerifyChain
// checks.
type ChainError struct {
	Index int // index of the invoice in the slice given to VerifyChain
	Msg   string
}

// Error returns the position of the invoice, from 1, and the break.
func (e *ChainError) Error() string {
	return "ticketbai: invoice " + strconv.Itoa(e.Index+1) + ": " + e.Msg
}

// VerifyChain checks that the invoices, in the order of their issue, form
// a chain: from the second one on, each has the NIF of the issuer of the
// first and a link (EncadenamientoFacturaAnterior) to the one before it,
// whose series, number and issue date it holds, with the first 100
// characters of the value of its signature. The first invoice may hold a
// link, to an invoice that is not given. VerifyChain returns a
// *ChainError for each break, joined. It does not verify the signatures:
// ReadSignature does.
func VerifyChain(invoices ...*Invoice) error {
	var errs []error
	fail := func(i int, msg string) { errs = append(errs, &ChainError{Index: i, Msg: msg}) }
	for i, inv := range invoices {
		if inv == nil {
			fail(i, "nil invoice")
			continue
		}
		if i == 0 {
			continue
		}
		prev := invoices[i-1]
		if prev == nil {
			continue
		}
		if invoices[0] != nil && inv.Issuer.NIF != invoices[0].Issuer.NIF {
			fail(i, "the NIF of the issuer is "+strconv.Quote(inv.Issuer.NIF)+", not "+strconv.Quote(invoices[0].Issuer.NIF)+": a chain is that of one issuer")
		}
		l := inv.Previous
		if l == nil {
			fail(i, "no link to the previous invoice (EncadenamientoFacturaAnterior)")
			continue
		}
		if l.Series != prev.Series || l.Number != prev.Number || l.Date != prev.Date {
			fail(i, "the link designates the invoice "+describe(l.Series, l.Number, formatDate(l.Date))+
				", not the previous one, "+describe(prev.Series, prev.Number, formatDate(prev.Date)))
		}
		switch sig := prev.SignatureValue; {
		case sig == "":
			fail(i, "the previous invoice has no signature value: the link cannot be checked")
		case len(sig) > linkLength && l.Signature != sig[:linkLength] || len(sig) <= linkLength && l.Signature != sig:
			fail(i, "the link does not hold the first 100 characters of the signature value of the previous invoice")
		}
	}
	return errors.Join(errs...)
}

// describe formats the series, number and date of an invoice.
func describe(series, number, date string) string {
	s := strconv.Quote(number) + " of " + date
	if series != "" {
		s = "of series " + strconv.Quote(series) + " number " + s
	}
	return s
}
