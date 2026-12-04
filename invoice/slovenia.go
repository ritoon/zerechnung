package invoice

import (
	"reflect"
	"strconv"
)

// Slovenia holds the data of a Slovenian e-SLOG 2.0 invoice that the EN
// 16931 fields of the model do not carry: the national extensions of e-SLOG
// 2.0 (part 1 of its documentation of August 2020, chapter 7: the national
// business terms NBT and groups NBG) and the reference of the message. It is
// the national block of the invoice; Line.Slovenia holds the national
// extension of a line (NBG-03). Package eslog reads and writes these blocks;
// the other packages do not carry them (see NationalData).
//
// The e-SLOG data that EN 16931 carries goes to the other fields of the
// model, as annex A of part 2 of the documentation of e-SLOG 2.0 maps it,
// and the data that neither carries is kept as extensions (see Extension).
type Slovenia struct {
	// MessageReference is the reference of the message (S_UNH/D_0062) when
	// it is not the invoice number (BT-1), cut to its first 14 characters,
	// which eslog.Marshal writes.
	MessageReference string

	// ReceivingIBAN, ReceivingAccountName and ReceivingBIC are the
	// receiving bank account of the buyer (NBG-01: NBT-010, NBT-011 and
	// NBT-012, S_FII BB of the buyer), with which the invoice is addressed
	// and routed in Slovenia.
	ReceivingIBAN        string
	ReceivingAccountName string
	ReceivingBIC         string
	// BuyerTaxNumber is the tax registration number of the buyer (NBT-013,
	// reference AHP of the buyer), its Slovenian tax number (davčna
	// številka), which the national extension makes mandatory.
	BuyerTaxNumber string

	// IssueDateTime, Operator, EOR, ZOI and FiscalCode are the data of the
	// fiscal verification of the invoice (NBG-02, S_FTX TXD), which the
	// Slovenian law on the fiscal verification of invoices (ZDavPR)
	// requires on an invoice issued with an electronic device: the date and
	// time of issue (NBT-020, as written: 2013-04-10T15:03:50), the mark of
	// the operator (NBT-021), the unique identification mark of the invoice
	// (EOR, NBT-022) returned by the tax administration, the protective
	// mark of the issuer (ZOI, NBT-023) and the 60 digits of the QR,
	// PDF417 or code 128 code (NBT-024).
	IssueDateTime string
	Operator      string
	EOR           string
	ZOI           string
	FiscalCode    string

	// PaymentMethod is the payment method of the invoice (NBT-041, S_FTX
	// PAI): 0 the invoice must be paid, 1 it is paid by direct debit, 2 it
	// is already paid, 3 other, no payment possible, 4 direct payment.
	PaymentMethod string
	// PaymentPurpose is the purpose code of the payment (NBT-042, S_FTX
	// ALQ), of the ISO 20022 list: OTHR, COST, GDSV…
	PaymentPurpose string

	// ReverseCharges are the taxable amounts and the VAT due by the buyer
	// under the reverse charge of article 76a of the Slovenian VAT law
	// (ZDDV-1), by rate (NBG-05, the G_SG52 whose tax is OTH), which are
	// not part of the VAT of the invoice.
	ReverseCharges []SloveniaReverseCharge
}

// SloveniaReverseCharge is the data of the reverse charge of article 76a of
// ZDDV-1 for one rate (NBG-05).
type SloveniaReverseCharge struct {
	Rate          Decimal // NBT-053 VAT category rate (C_C243/D_5278)
	TaxableAmount Decimal // NBT-051 VAT category taxable amount (MOA 125)
	TaxAmount     Decimal // NBT-052 VAT category tax amount (MOA 124)
}

// SloveniaLine is the national extension of an invoice line of e-SLOG 2.0
// (NBG-03), which shows the line with its VAT, a common practice in some
// trades. Package eslog reads and writes it as the document gives it: it
// derives none of its amounts.
type SloveniaLine struct {
	AmountWithVAT    Decimal // NBT-031 Invoice line net amount including VAT (G_SG27 MOA 38)
	VATTaxableAmount Decimal // NBT-032 Invoice line VAT category taxable amount (G_SG34 MOA 125)
	VATAmount        Decimal // NBT-033 Invoice line VAT category tax amount (G_SG34 MOA 124)
}

// nationalSlovenia appends to out the data of the Slovenian blocks, as
// NationalData lists it.
func (inv *Invoice) nationalSlovenia(out []string) []string {
	if inv.Slovenia != nil {
		out = appendSet(out, "EXT Slovenia.", reflect.ValueOf(inv.Slovenia).Elem())
	}
	for i := range inv.Lines {
		if sl := inv.Lines[i].Slovenia; sl != nil {
			out = appendSet(out, "EXT Lines["+strconv.Itoa(i)+"].Slovenia.", reflect.ValueOf(sl).Elem())
		}
	}
	return out
}
