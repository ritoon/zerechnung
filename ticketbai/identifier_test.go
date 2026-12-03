package ticketbai_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ticketbai"
)

// TestCRC8 checks the CRC-8 of the specifications against the check value
// of CRC-8/SMBUS, whose parameters they give (polynomial 0x07, initial
// value 0, not reflected, no final XOR), and against the example of the
// identifier of section 1 of annex V: TBAI-00000006Y-251019-btFpwP8dcLGAF-237.
func TestCRC8(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"123456789", "244"},
		{"", "000"},
		{"TBAI-00000006Y-251019-btFpwP8dcLGAF-", "237"},
		// The identifiers of the examples of URLs of Álava and Gipuzkoa.
		{"TBAI-99999920Z-181021-sTRsvIUK9tIEC-", "161"},
		{"TBAI-44619360G-261020-EzyQEMtxw37Gm-", "161"},
	} {
		if got := ticketbai.CRC8(c.in); got != c.want {
			t.Errorf("CRC8(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

// TestIdentifierExample reads and writes the example of section 1 of annex
// V, printed on one line and on two (section 3).
func TestIdentifierExample(t *testing.T) {
	const s = "TBAI-00000006Y-251019-btFpwP8dcLGAF-237"
	want := ticketbai.Identifier{NIF: "00000006Y", Date: invoice.NewDate(2019, 10, 25), Signature: "btFpwP8dcLGAF"}
	for _, in := range []string{s, "TBAI-00000006Y-251019-\nbtFpwP8dcLGAF-237", "TBAI-00000006Y-251019-\r\nbtFpwP8dcLGAF-237"} {
		id, err := ticketbai.ParseIdentifier(in)
		if err != nil {
			t.Fatalf("ParseIdentifier(%q): %v", in, err)
		}
		if id != want {
			t.Errorf("ParseIdentifier(%q) = %+v", in, id)
		}
	}
	if got := want.String(); got != s || len(got) != ticketbai.IdentifierLength {
		t.Errorf("String() = %s", got)
	}
	if err := want.Check(); err != nil {
		t.Error(err)
	}
}

func TestInvoiceIdentifier(t *testing.T) {
	inv := sample()
	if _, err := inv.Identifier(); err == nil {
		t.Error("an invoice without signature value has an identifier")
	}
	inv.SignatureValue = "btFpwP8dcLGAF0123456789"
	inv.Issuer.NIF = "00000006Y"
	inv.Date = invoice.NewDate(2019, 10, 25)
	id, err := inv.Identifier()
	if err != nil {
		t.Fatal(err)
	}
	if got := id.String(); got != "TBAI-00000006Y-251019-btFpwP8dcLGAF-237" {
		t.Errorf("identifier %s", got)
	}
}

func TestParseIdentifierErrors(t *testing.T) {
	for _, c := range []struct {
		in, field string
	}{
		{"TBAI-00000006Y-251019-btFpwP8dcLGAF-238", "CRC"},
		{"TBAI-00000006Y-251019-btFpwP8dcLGAF-23", ""},
		{"TBAX-00000006Y-251019-btFpwP8dcLGAF-237", ""},
		{"TBAI-00000006Y_251019-btFpwP8dcLGAF-237", ""},
		{fix("TBAI-00000006Y-321019-btFpwP8dcLGAF-"), "Date"},
		{fix("TBAI-0000000YY-251019-btFpwP8dcLGAF-"), "NIF"},
		{fix("TBAI-00000006Y-251019-btFpwP8dc!GAF-"), "Signature"},
	} {
		_, err := ticketbai.ParseIdentifier(c.in)
		var fe *ticketbai.FieldError
		if !errors.As(err, &fe) || fe.Field != c.field {
			t.Errorf("ParseIdentifier(%q): %v, want an error on %q", c.in, err, c.field)
		}
	}
}

// fix appends the CRC to the 36 first characters of an identifier.
func fix(s string) string { return s + ticketbai.CRC8(s) }

func TestIdentifierCheck(t *testing.T) {
	err := ticketbai.Identifier{NIF: "1234", Date: invoice.NewDate(1999, 1, 1), Signature: "abc"}.Check()
	for _, field := range []string{"NIF", "Date", "Signature"} {
		if !strings.Contains(err.Error(), "ticketbai: "+field+":") {
			t.Errorf("no error on %s: %v", field, err)
		}
	}
}
