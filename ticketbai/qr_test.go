package ticketbai_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/qrcode"
	"github.com/ritoon/zerechnung/ticketbai"
)

// qrExamples are the URLs of QR codes that the territories publish: that
// of annex V of Orden Foral 1482/2020 of Bizkaia, made of the example of
// the identifier of section 1; that of the guide of the test environment
// of Álava; that of annex V of Orden Foral 521/2020 of Gipuzkoa.
var qrExamples = []struct {
	url  string
	want ticketbai.QR
}{
	{"https://batuz.eus/QRTBAI/?id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&s=T&nf=27174&i=4.70&cr=007",
		ticketbai.QR{Territory: ticketbai.Bizkaia, ID: "TBAI-00000006Y-251019-btFpwP8dcLGAF-237", Series: "T", Number: "27174", Amount: "4.70"}},
	{"https://pruebas-ticketbai.araba.eus/tbai/qrtbai/?id=TBAI-99999920Z-181021-sTRsvIUK9tIEC-161&s=2021&nf=1&i=2537.70&cr=036",
		ticketbai.QR{Territory: ticketbai.Araba, Test: true, ID: "TBAI-99999920Z-181021-sTRsvIUK9tIEC-161", Series: "2021", Number: "1", Amount: "2537.70"}},
	{"https://tbai.egoitza.gipuzkoa.eus/qr/?id=TBAI-44619360G-261020-EzyQEMtxw37Gm-161&s=TB-2020-F&nf=419&i=1542.75&cr=182",
		ticketbai.QR{Territory: ticketbai.Gipuzkoa, ID: "TBAI-44619360G-261020-EzyQEMtxw37Gm-161", Series: "TB-2020-F", Number: "419", Amount: "1542.75"}},
}

func TestQRExamples(t *testing.T) {
	for _, ex := range qrExamples {
		q, err := ticketbai.ParseQR(ex.url)
		if err != nil {
			t.Fatalf("%s: %v", ex.url, err)
		}
		if *q != ex.want {
			t.Errorf("%s: read %+v", ex.url, q)
		}
		if got := q.String(); got != ex.url {
			t.Errorf("written %s, want %s", got, ex.url)
		}
		sym, err := q.Symbol()
		if err != nil {
			t.Fatal(err)
		}
		if sym.Level() != qrcode.Medium {
			t.Errorf("%s: level %v, want M (section 2 of annex V)", ex.url, sym.Level())
		}
	}
}

func TestTerritoryURL(t *testing.T) {
	for _, c := range []struct {
		t          ticketbai.Territory
		prod, test string
	}{
		{ticketbai.Araba, "https://ticketbai.araba.eus/tbai/qrtbai/", "https://pruebas-ticketbai.araba.eus/tbai/qrtbai/"},
		{ticketbai.Bizkaia, "https://batuz.eus/QRTBAI/", ""},
		{ticketbai.Gipuzkoa, "https://tbai.egoitza.gipuzkoa.eus/qr/", "https://tbai.prep.gipuzkoa.eus/qr/"},
		{0, "", ""},
	} {
		if got := c.t.URL(false); got != c.prod {
			t.Errorf("%v: %q", c.t, got)
		}
		if got := c.t.URL(true); got != c.test {
			t.Errorf("%v, test: %q", c.t, got)
		}
	}
	if s := ticketbai.Territory(7).String(); s != "Territory(7)" {
		t.Error(s)
	}
}

// TestQREncoding writes the values that a URL does not hold as they are:
// the slash and the plus sign of base64 in the identifier, a space and an
// ampersand in the series. The CRC covers the encoded URL.
func TestQREncoding(t *testing.T) {
	q := &ticketbai.QR{Territory: ticketbai.Gipuzkoa, Test: true, ID: fix("TBAI-00000006Y-251019-bt+pwP8dc/GAF-"), Series: "A & B", Number: "1/2026", Amount: "-12.5"}
	got := q.String()
	const prefix = "https://tbai.prep.gipuzkoa.eus/qr/?id=TBAI-00000006Y-251019-bt%2BpwP8dc%2FGAF-"
	if !strings.HasPrefix(got, prefix) || !strings.Contains(got, "&s=A+%26+B&nf=1%2F2026&i=-12.5&cr=") {
		t.Errorf("got %s", got)
	}
	if crc := got[len(got)-3:]; crc != ticketbai.CRC8(got[:len(got)-7]) {
		t.Errorf("cr %s", crc)
	}
	r, err := ticketbai.ParseQR(got)
	if err != nil || *r != *q {
		t.Errorf("read %+v, %v", r, err)
	}
	// Another encoding is read, its CRC computed on the URL as written.
	other := "https://tbai.egoitza.gipuzkoa.eus/qr/?id=TBAI-44619360G-261020-EzyQEMtxw37Gm-161&s=TB%2D2020%2DF&nf=419&i=1542.75"
	other += "&cr=" + ticketbai.CRC8(other)
	if r, err := ticketbai.ParseQR(other); err != nil || r.Series != "TB-2020-F" {
		t.Errorf("other encoding: %+v, %v", r, err)
	}
	// No series: s is written empty, and may be missing.
	q.Series = ""
	if !strings.Contains(q.String(), "&s=&nf=") {
		t.Errorf("no series: %s", q)
	}
	noS := "https://batuz.eus/QRTBAI/?id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&nf=27174&i=4.70"
	if _, err := ticketbai.ParseQR(noS + "&cr=" + ticketbai.CRC8(noS)); err != nil {
		t.Errorf("no s: %v", err)
	}
}

func TestParseQRErrors(t *testing.T) {
	const ok = "https://batuz.eus/QRTBAI/?id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&s=T&nf=27174&i=4.70"
	withCRC := func(s string) string { return s + "&cr=" + ticketbai.CRC8(s) }
	for _, c := range []struct {
		url, field, msg string
	}{
		{ok + "&cr=008", "cr", "is not the CRC-8"},
		{ok, "cr", "missing"},
		{"https://batuz.eus/QRTBAI/?cr=082&id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&s=T&nf=27174&i=4.70", "cr", "not the last parameter"},
		{withCRC("https://batuz.eus/QRTBAI?id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&s=T&nf=27174&i=4.70"), "", "is not the URL of the service"},
		{withCRC(ok + "&x=1"), "x", "is not a parameter"},
		{withCRC(ok + "&nf=2"), "nf", "appears twice"},
		{withCRC(ok + "&y"), "", "is not a parameter, an equals sign"},
		{withCRC(strings.Replace(ok, "nf=27174", "nf=%zz", 1)), "nf", "not percent-encoded"},
		{withCRC(strings.Replace(ok, "&nf=27174", "", 1)), "nf", "missing"},
		{withCRC(strings.Replace(ok, "i=4.70", "i=4,70", 1)), "i", "is not an amount"},
		{withCRC(strings.Replace(ok, "i=4.70", "i=4.701", 1)), "i", "is not an amount"},
		{withCRC(strings.Replace(ok, "-237", "-238", 1)), "id", "is not the CRC-8 of the 36 first characters"},
		{withCRC(strings.Replace(ok, "s=T", "s="+strings.Repeat("S", 21), 1)), "s", "20 at most"},
		{"https://batuz.eus/QRTBAI/", "", "has no parameters"},
	} {
		_, err := ticketbai.ParseQR(c.url)
		if !hasFieldError(err, c.field, c.msg) {
			t.Errorf("%s: %v, want %q on %q", c.url, err, c.msg, c.field)
		}
	}
	q := &ticketbai.QR{Territory: ticketbai.Bizkaia, Test: true, ID: "TBAI-00000006Y-251019-btFpwP8dcLGAF-237", Number: "1", Amount: "1"}
	if err := q.Check(); !hasFieldError(err, "", "publishes no URL for tests") {
		t.Errorf("test of Bizkaia: %v", err)
	}
	if _, err := q.Symbol(); err == nil {
		t.Error("Symbol did not check")
	}
	if err := (&ticketbai.QR{}).Check(); !hasFieldError(err, "", "is not a territory") || !hasFieldError(err, "id", "missing") {
		t.Errorf("empty QR: %v", err)
	}
}

// hasFieldError reports whether err joins a *FieldError on field whose
// message holds msg.
func hasFieldError(err error, field, msg string) bool {
	var errs []error
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		errs = j.Unwrap()
	} else if err != nil {
		errs = []error{err}
	}
	for _, e := range errs {
		var fe *ticketbai.FieldError
		if errors.As(e, &fe) && fe.Field == field && strings.Contains(fe.Msg, msg) {
			return true
		}
	}
	return false
}

func TestInvoiceQR(t *testing.T) {
	inv := sample()
	if _, err := inv.QR(ticketbai.Araba); err == nil {
		t.Error("QR of an invoice without signature value")
	}
	inv.SignatureValue = "btFpwP8dcLGAFxxxx"
	inv.Issuer.NIF = "00000006Y"
	q, err := inv.QR(ticketbai.Bizkaia)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := inv.Identifier()
	want := ticketbai.QR{Territory: ticketbai.Bizkaia, ID: id.String(), Series: "TB-2026", Number: "000127", Amount: "131.00"}
	if *q != want {
		t.Errorf("QR %+v", q)
	}
	if err := q.Check(); err != nil {
		t.Error(err)
	}
}
