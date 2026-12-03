package qr

import (
	"testing"

	"github.com/ritoon/zerechnung/qrcode"
	"github.com/ritoon/zerechnung/verifactu"
)

// TestVeriFactu has the symbols of package verifactu read by both decoders,
// for the four URLs of section 8 of the specification of the QR code of the
// AEAT (version 0.5.0) and the URL of section 4, whose series and number is
// percent-encoded: the URL, level M (Orden HAC/1177/2024, article 21, 1)
// and a single segment in byte mode.
func TestVeriFactu(t *testing.T) {
	urls := []string{
		"https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4",
		"https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQRNoVerifactu?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4",
		"https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4",
		"https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQRNoVerifactu?nif=89890001K&numserie=12345678-G33&fecha=01-09-2024&importe=241.4",
		"https://prewww2.aeat.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678%26G33&fecha=01-01-2024&importe=241.4",
	}
	for _, u := range urls {
		q, err := verifactu.ParseQR(u)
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
