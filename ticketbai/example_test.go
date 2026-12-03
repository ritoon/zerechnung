package ticketbai_test

import (
	"crypto"
	"crypto/x509"
	"fmt"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ticketbai"
)

// The file of an invoice of Gipuzkoa, chained to the previous invoice of
// the issuer, signed, then its identifier and its QR code.
func Example() {
	var (
		key   crypto.Signer         // the key of the certificate of the issuer or of the device
		chain []*x509.Certificate   // its certificate, then those of its authority
		prev  *ticketbai.Invoice    // the previous invoice, read with Parse from its signed file; nil for the first one
		d     = invoice.MustDecimal // amounts keep their decimals
	)
	inv := &ticketbai.Invoice{
		Issuer:      ticketbai.Issuer{NIF: "B00000034", Name: "Emisor Ficticio SL"},
		Series:      "TB-2026",
		Number:      "000127",
		Date:        invoice.NewDate(2026, 12, 3),
		Time:        "10:20:30",
		Description: "Venta de material de oficina",
		Total:       d("121.00"),
		Regimes:     []string{"01"},
		Breakdown: &ticketbai.Breakdown{NotExempt: []ticketbai.NotExempt{{Type: "S1",
			VAT: []ticketbai.VAT{{Base: d("100.00"), Rate: d("21.00"), Tax: d("21.00")}}}}},
		Software: ticketbai.Software{License: "TBAIGI00000000000000", DeveloperNIF: "B00000034", Name: "Facturador", Version: "1.0"},
	}
	if err := inv.Chain(prev); err != nil {
		panic(err)
	}
	if err := inv.Check(); err != nil {
		panic(err)
	}
	doc, err := ticketbai.Marshal(inv, nil)
	if err != nil {
		panic(err)
	}
	signed, err := ticketbai.Sign(doc, &ticketbai.SignOptions{Territory: ticketbai.Gipuzkoa, Signer: key, Chain: chain})
	if err != nil {
		panic(err)
	}
	f, err := ticketbai.Parse(signed) // keep signed: the next invoice is chained to it
	if err != nil {
		panic(err)
	}
	inv = f.(*ticketbai.Invoice)
	id, err := inv.Identifier()
	if err != nil {
		panic(err)
	}
	qr, err := inv.QR(ticketbai.Gipuzkoa)
	if err != nil {
		panic(err)
	}
	sym, err := qr.Symbol() // drawn 30 to 40 mm wide, under the identifier
	if err != nil {
		panic(err)
	}
	fmt.Println(id)
	_ = sym
}

// The identifier of the example of annex V, printed on two lines.
func ExampleParseIdentifier() {
	id, err := ticketbai.ParseIdentifier("TBAI-00000006Y-251019-\nbtFpwP8dcLGAF-237")
	if err != nil {
		panic(err)
	}
	fmt.Println(id.NIF, id.Date, id.Signature)
	fmt.Println(id)
	// Output:
	// 00000006Y 2019-10-25 btFpwP8dcLGAF
	// TBAI-00000006Y-251019-btFpwP8dcLGAF-237
}

// The QR code of the example of annex V of Bizkaia.
func ExampleParseQR() {
	q, err := ticketbai.ParseQR("https://batuz.eus/QRTBAI/?id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&s=T&nf=27174&i=4.70&cr=007")
	if err != nil {
		panic(err)
	}
	fmt.Println(q.Territory, q.Series, q.Number, q.Amount)
	// Output:
	// Bizkaia T 27174 4.70
}
