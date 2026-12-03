package qr

import (
	"testing"

	"github.com/ritoon/zerechnung/qrcode"
	"github.com/ritoon/zerechnung/ticketbai"
)

// TestTicketBAI has the symbols of package ticketbai read by both decoders,
// for the URLs of the examples of the three territories (annex V of the
// orders of Bizkaia and Gipuzkoa, guide of the test environment of Álava)
// and a URL whose identifier and series are percent-encoded: the URL,
// level M and UTF-8 (section 2 of annex V), a single segment in byte mode.
func TestTicketBAI(t *testing.T) {
	encoded := &ticketbai.QR{Territory: ticketbai.Gipuzkoa, Test: true, ID: "TBAI-00000006Y-251019-bt+pwP8dc/GAF-", Series: "Señal & Cía", Number: "1/2026", Amount: "-12.5"}
	encoded.ID += ticketbai.CRC8(encoded.ID)
	urls := []string{
		"https://batuz.eus/QRTBAI/?id=TBAI-00000006Y-251019-btFpwP8dcLGAF-237&s=T&nf=27174&i=4.70&cr=007",
		"https://pruebas-ticketbai.araba.eus/tbai/qrtbai/?id=TBAI-99999920Z-181021-sTRsvIUK9tIEC-161&s=2021&nf=1&i=2537.70&cr=036",
		"https://tbai.egoitza.gipuzkoa.eus/qr/?id=TBAI-44619360G-261020-EzyQEMtxw37Gm-161&s=TB-2020-F&nf=419&i=1542.75&cr=182",
		encoded.String(),
	}
	for _, u := range urls {
		q, err := ticketbai.ParseQR(u)
		if err != nil {
			t.Fatalf("%s: %v", u, err)
		}
		sym, err := q.Symbol()
		if err != nil {
			t.Fatalf("%s: %v", u, err)
		}
		img := decodePNG(t, sym, &qrcode.Render{Scale: 2})
		for _, utf8 := range []bool{true, false} {
			text, level, err := zxing(img, utf8)
			if err != nil || text != u || level != "M" {
				t.Errorf("%s: gozxing (UTF-8 hint %v) reads %q, level %s, %v", u, utf8, text, level, err)
			}
		}
		r, payload, err := detailed(img)
		if err != nil {
			t.Fatalf("%s: piglig: %v", u, err)
		}
		const byteMode = 4
		if string(payload) != u || int(r.Ecc) != int(qrcode.Medium) || len(r.Segments) != 1 || r.Segments[0].Mode != byteMode {
			t.Errorf("%s: piglig reads level %d, %d segments, %q", u, r.Ecc, len(r.Segments), payload)
		}
	}
}
