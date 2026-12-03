package verifactu_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/qrcode"
	"github.com/ritoon/zerechnung/verifactu"
)

// TestQRExamples reproduces the four URLs of section 8 of the specification
// of the QR code, version 0.5.0: test and production environments, systems
// VERI*FACTU or not.
func TestQRExamples(t *testing.T) {
	examples := []struct {
		url               string
		test, noVeriFactu bool
	}{
		{"https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4", true, false},
		{"https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQRNoVerifactu?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4", true, true},
		{"https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4", false, false},
		{"https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQRNoVerifactu?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4", false, true},
	}
	for i, ex := range examples {
		q, err := verifactu.ParseQR(ex.url)
		if err != nil {
			t.Fatalf("example 8.%d: %v", i+1, err)
		}
		want := verifactu.QR{NIF: "89890001K", Number: "12345678-G33", Date: invoice.NewDate(2024, 9, 1),
			Amount: invoice.MustDecimal("241.4"), Test: ex.test, NoVeriFactu: ex.noVeriFactu}
		if *q != want {
			t.Errorf("example 8.%d: read %+v", i+1, q)
		}
		if got := q.String(); got != ex.url {
			t.Errorf("example 8.%d: written %s", i+1, got)
		}
		sym, err := q.Symbol()
		if err != nil {
			t.Fatalf("example 8.%d: %v", i+1, err)
		}
		if sym.Level() != qrcode.Medium {
			t.Errorf("example 8.%d: level %v, want M (Orden HAC/1177/2024, article 21, 1)", i+1, sym.Level())
		}
	}
}

// TestQREncoding reproduces the example of section 4: the number
// 12345678&G33 is percent-encoded, and the URL without the encoding is
// wrong.
func TestQREncoding(t *testing.T) {
	q := &verifactu.QR{NIF: "89890001K", Number: "12345678&G33", Date: invoice.NewDate(2024, 1, 1), Amount: invoice.MustDecimal("241.4"), Test: true}
	const want = "https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678%26G33&fecha=01-01-2024&importe=241.4"
	if got := q.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if r, err := verifactu.ParseQR(want); err != nil || *r != *q {
		t.Errorf("read %+v, %v", r, err)
	}
	_, err := verifactu.ParseQR("https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678&G33&fecha=01-01-2024&importe=241.4")
	if err == nil || !strings.Contains(err.Error(), `the part "G33" of the query is not a parameter`) {
		t.Errorf("unencoded ampersand: %v", err)
	}
	// Java's URLEncoder keeps .-*_ and writes a space as a plus sign.
	q.Number = "A 1/2*_.-ñ"
	if got := q.String(); !strings.Contains(got, "&numserie=A+1%2F2*_.-%C3%B1&") {
		t.Errorf("got %s", got)
	}
}

func TestQRErrors(t *testing.T) {
	const prod = "https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?"
	tests := []struct {
		url   string
		field string
		code  string
	}{
		// The examples of section 9.3 of the specification.
		{prod + "nif=89890001K&numserie=12345678-G33&fecha=01-01-2024&importe=7,2", "importe", "2005"},
		{prod + "nif=891K&numserie=12345678-G33&fecha=01-01-2024&importe=241.4", "nif", "2001"},
		{prod + "nif=89890001K&numserie=12345678-G33", "fecha", "1003"},
		{prod + "nif=89890001K&numserie=12345678-G33", "importe", "1004"},
		// The other codes of section 10.
		{prod + "numserie=1&fecha=01-01-2024&importe=1", "nif", "1001"},
		{prod + "nif=89890001K&numserie=&fecha=01-01-2024&importe=1", "numserie", "1002"},
		{prod + "nif=89890001K&numserie=" + strings.Repeat("9", 61) + "&fecha=01-01-2024&importe=1", "numserie", "2002"},
		{prod + "nif=89890001K&numserie=F%C3%B1&fecha=01-01-2024&importe=1", "numserie", "2003"},
		{prod + "nif=89890001K&numserie=1&fecha=2024-01-01&importe=1", "fecha", "2004"},
		{prod + "nif=89890001K&numserie=1&fecha=31-02-2024&importe=1", "fecha", "2004"},
		{prod + "nif=89890001K&numserie=1&fecha=01-01-2024&importe=1.234", "importe", "2005"},
		{prod + "nif=89890001K&numserie=1&fecha=01-01-2024&importe=1234567890123", "importe", "2006"},
		// Faults the service lists no code for.
		{prod + "nif=89890001K&numserie=1&fecha=01-01-2024&importe=1&formato=json", "formato", ""},
		{prod + "nif=89890001K&numserie=1&fecha=01-01-2024&importe=1&idioma=es", "idioma", ""},
		{prod + "nif=89890001K&nif=89890001K&numserie=1&fecha=01-01-2024&importe=1", "nif", ""},
		{"https://example.com/ValidarQR?nif=89890001K&numserie=1&fecha=01-01-2024&importe=1", "", ""},
	}
	for _, tt := range tests {
		_, err := verifactu.ParseQR(tt.url)
		if !hasFieldError(err, tt.field, tt.code) {
			t.Errorf("%s: got %v, want field %q code %q", tt.url, err, tt.field, tt.code)
		}
	}
	// A negative total, that of a corrective invoice, is admitted.
	q, err := verifactu.ParseQR(prod + "nif=89890001K&numserie=R-1&fecha=01-01-2024&importe=-10.00")
	if err != nil || q.Amount.String() != "-10.00" {
		t.Errorf("negative amount: %+v, %v", q, err)
	}
	if _, err := (&verifactu.QR{}).Symbol(); err == nil {
		t.Error("Symbol of an empty QR code")
	}
}

func hasFieldError(err error, field, code string) bool {
	var errs []error
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		errs = j.Unwrap()
	} else if err != nil {
		errs = []error{err}
	}
	for _, e := range errs {
		var fe *verifactu.FieldError
		if errors.As(e, &fe) && fe.Field == field && fe.Code == code {
			return true
		}
	}
	return false
}

func TestAltaQR(t *testing.T) {
	recs := chain(t)
	q := recs[0].(*verifactu.Alta).QR()
	const want = "https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678%2FG33&fecha=01-01-2024&importe=123.45"
	if got := q.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func FuzzParseQR(f *testing.F) {
	f.Add("https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678%26G33&fecha=01-01-2024&importe=241.4")
	f.Add("https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQRNoVerifactu?nif=89890001K&numserie=A+B&fecha=29-02-2024&importe=-0.5")
	f.Fuzz(func(t *testing.T, s string) {
		q, err := verifactu.ParseQR(s)
		if err != nil {
			return
		}
		// A URL accepted is written back as one that reads the same.
		again, err := verifactu.ParseQR(q.String())
		if err != nil || *again != *q {
			t.Fatalf("%q read %+v, written %q, read again %+v, %v", s, q, q.String(), again, err)
		}
	})
}
