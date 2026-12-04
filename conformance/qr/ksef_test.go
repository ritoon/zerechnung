package qr

import (
	"testing"

	"github.com/ritoon/zerechnung/ksef"
	"github.com/ritoon/zerechnung/qrcode"
)

// TestKSeF has the symbols of package ksef read by both decoders, for the
// code I and the code II of the examples of the documentation of the QR
// codes of the KSeF (kody-qr.md of github.com/CIRFMF/ksef-docs, commit
// dc1b4a2), and for the code I of the same invoice in production: the URL,
// level M, a single segment in byte mode.
func TestKSeF(t *testing.T) {
	const (
		invoiceURL     = "https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE"
		certificateURL = "https://qr-test.ksef.mf.gov.pl/certificate/Nip/1111111111/1111111111/01F20A5D352AE590/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE/mSkm_XmM9fq7PgAJwiL32L9ujhyguOEV48cDB0ncemD2r9TMGa3lr0iRoFk588agCi8QPsOuscUY1rZ7ff76STbGquO-gZtQys5_fHdf2HUfDqPqVTnUS6HknBu0zLkyf9ygoW7WbH06Ty_8BgQTlOmJFzNWSt9WZa7tAGuAE9JOooNps-KG2PYkkIP4q4jPMp3FKypAygHVnXtS0RDGgOxhhM7LWtFP7D-dWINbh5yXD8Lr-JVbeOpyQjHa6WmMYavCDQJ3X_Z-iS01LZu2s1B3xuOykl1h0sLObCdADrbxOONsXrvQa61Xt_rxyprVraj2Uf9pANQgR4-12HEcMw"
	)
	code, err := ksef.ParseInvoiceQR(invoiceURL)
	if err != nil {
		t.Fatal(err)
	}
	production := *code
	production.Env = ksef.Production
	cert, err := ksef.ParseCertificateQR(certificateURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		url    string
		symbol func() (*qrcode.Symbol, error)
	}{
		{invoiceURL, code.Symbol},
		{production.String(), production.Symbol},
		{certificateURL, cert.Symbol},
	} {
		sym, err := c.symbol()
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		img := decodePNG(t, sym, &qrcode.Render{Scale: 2})
		for _, utf8 := range []bool{true, false} {
			text, level, err := zxing(img, utf8)
			if err != nil || text != c.url || level != "M" {
				t.Errorf("%s: gozxing (UTF-8 hint %v) reads %q, level %s, %v", c.url, utf8, text, level, err)
			}
		}
		r, payload, err := detailed(img)
		if err != nil {
			t.Fatalf("%s: piglig: %v", c.url, err)
		}
		const byteMode = 4
		if string(payload) != c.url || int(r.Ecc) != int(qrcode.Medium) || len(r.Segments) != 1 || r.Segments[0].Mode != byteMode {
			t.Errorf("%s: piglig reads level %d, %d segments, %q", c.url, r.Ecc, len(r.Segments), payload)
		}
	}
}
