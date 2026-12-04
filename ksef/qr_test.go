package ksef_test

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ksef"
	"github.com/ritoon/zerechnung/qrcode"
)

// The examples of the documentation of the QR codes of the KSeF
// (kody-qr.md of github.com/CIRFMF/ksef-docs, commit dc1b4a2): a code I and
// a code II of the test environment.
const (
	exampleInvoiceQR     = "https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE"
	exampleCertificateQR = "https://qr-test.ksef.mf.gov.pl/certificate/Nip/1111111111/1111111111/01F20A5D352AE590/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE/mSkm_XmM9fq7PgAJwiL32L9ujhyguOEV48cDB0ncemD2r9TMGa3lr0iRoFk588agCi8QPsOuscUY1rZ7ff76STbGquO-gZtQys5_fHdf2HUfDqPqVTnUS6HknBu0zLkyf9ygoW7WbH06Ty_8BgQTlOmJFzNWSt9WZa7tAGuAE9JOooNps-KG2PYkkIP4q4jPMp3FKypAygHVnXtS0RDGgOxhhM7LWtFP7D-dWINbh5yXD8Lr-JVbeOpyQjHa6WmMYavCDQJ3X_Z-iS01LZu2s1B3xuOykl1h0sLObCdADrbxOONsXrvQa61Xt_rxyprVraj2Uf9pANQgR4-12HEcMw"
	exampleHash          = "UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE"
)

func TestInvoiceQRExample(t *testing.T) {
	q, err := ksef.ParseInvoiceQR(exampleInvoiceQR)
	if err != nil {
		t.Fatal(err)
	}
	if q.Env != ksef.Test || q.NIP != "1111111111" || q.Date != invoice.NewDate(2026, time.February, 1) ||
		base64.RawURLEncoding.EncodeToString(q.Hash[:]) != exampleHash {
		t.Errorf("read %+v", q)
	}
	if got := q.String(); got != exampleInvoiceQR {
		t.Errorf("String() = %s", got)
	}
	// The same code built from its values, in the three environments.
	h, _ := base64.RawURLEncoding.DecodeString(exampleHash)
	built := &ksef.InvoiceQR{Env: ksef.Test, NIP: "1111111111", Date: invoice.NewDate(2026, time.February, 1), Hash: [32]byte(h)}
	if got := built.String(); got != exampleInvoiceQR {
		t.Errorf("String() = %s", got)
	}
	for env, host := range map[ksef.Environment]string{ksef.Production: "qr.ksef.mf.gov.pl", ksef.Demo: "qr-demo.ksef.mf.gov.pl"} {
		built.Env = env
		want := strings.Replace(exampleInvoiceQR, "qr-test.ksef.mf.gov.pl", host, 1)
		if got := built.String(); got != want {
			t.Errorf("String() = %s, want %s", got, want)
		}
		if back, err := ksef.ParseInvoiceQR(want); err != nil || back.Env != env {
			t.Errorf("%s: environment %d, %v", want, back.Env, err)
		}
	}
	sym, err := q.Symbol()
	if err != nil || sym.Level() != qrcode.Medium {
		t.Errorf("Symbol: %v", err)
	}
}

func TestNewInvoiceQR(t *testing.T) {
	data := read(t, sale)
	q, err := ksef.NewInvoiceQR(data)
	if err != nil {
		t.Fatal(err)
	}
	if q.Env != ksef.Production || q.NIP != "5250000015" || q.Date != invoice.NewDate(2026, time.February, 16) || q.Hash != sha256.Sum256(data) {
		t.Errorf("code I %+v", q)
	}
	if !strings.HasPrefix(q.String(), "https://qr.ksef.mf.gov.pl/invoice/5250000015/16-02-2026/") {
		t.Errorf("String() = %s", q)
	}
	if err := q.Verify(data); err != nil {
		t.Error(err)
	}
	// Any change of the file changes its SHA-256; another invoice also
	// changes the NIP and the date.
	changed := bytes.Replace(data, []byte("</Faktura>"), []byte("</Faktura>\n"), 1)
	if err := q.Verify(changed); !hasField(err, "hash") || hasField(err, "nip") {
		t.Errorf("changed file: %v", err)
	}
	if err := q.Verify(read(t, intraEU)); !hasField(err, "hash") || !hasField(err, "nip") || !hasField(err, "date") {
		t.Errorf("other invoice: %v", err)
	}
	if _, err := ksef.NewInvoiceQR(read(t, germanInvoice)); !errors.Is(err, ksef.ErrNotFaktura) {
		t.Errorf("CII invoice: %v", err)
	}
	if _, err := ksef.NewInvoiceQR([]byte("<Faktura")); err == nil {
		t.Error("malformed XML read")
	}
	// The documentation of the KSeF describes the code I with the issue
	// date P_1 of FA(3) only: a VAT RR invoice FA_RR(1) gets no code I.
	if _, err := ksef.NewInvoiceQR(read(t, rr)); !hasField(err, "invoice") || errors.Is(err, ksef.ErrNotFaktura) {
		t.Errorf("VAT RR invoice: %v", err)
	}
	for name, c := range map[string]struct{ old, new, field string }{
		"no NIP":    {"<NIP>5250000015</NIP>", "", "nip"},
		"bad NIP":   {"<NIP>5250000015</NIP>", "<NIP>0250000015</NIP>", "nip"},
		"no date":   {"<P_1>2026-02-16</P_1>", "", "date"},
		"bad date":  {"<P_1>2026-02-16</P_1>", "<P_1>16.02.2026</P_1>", "date"},
		"not a day": {"<P_1>2026-02-16</P_1>", "<P_1>2026-02-30</P_1>", "date"},
	} {
		if _, err := ksef.NewInvoiceQR(bytes.Replace(data, []byte(c.old), []byte(c.new), 1)); !hasField(err, c.field) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCertificateQRExample(t *testing.T) {
	q, err := ksef.ParseCertificateQR(exampleCertificateQR)
	if err != nil {
		t.Fatal(err)
	}
	if q.Env != ksef.Test || q.ContextType != ksef.ContextNIP || q.ContextID != "1111111111" || q.NIP != "1111111111" ||
		q.Serial != "01F20A5D352AE590" || base64.RawURLEncoding.EncodeToString(q.Hash[:]) != exampleHash || len(q.Signature) != 256 {
		t.Errorf("read %+v", q)
	}
	if got := q.String(); got != exampleCertificateQR {
		t.Errorf("String() = %s", got)
	}
	if sym, err := q.Symbol(); err != nil || sym.Level() != qrcode.Medium {
		t.Errorf("Symbol: %v", err)
	}
	// The documentation does not publish the certificate: the signature
	// does not verify with another key of the same serial number.
	cert, _ := newCert(t, rsaKey(t), 0x01F20A5D352AE590)
	if err := q.Verify(cert); !hasField(err, "signature") {
		t.Errorf("Verify: %v", err)
	}
}

var (
	rsaOnce sync.Once
	rsaPriv *rsa.PrivateKey
)

// rsaKey returns an RSA key of 2048 bits, generated once.
func rsaKey(t *testing.T) *rsa.PrivateKey {
	rsaOnce.Do(func() {
		var err error
		if rsaPriv, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			t.Fatal(err)
		}
	})
	return rsaPriv
}

// newCert returns a self-signed certificate of key with the given serial
// number.
func newCert(t *testing.T, key crypto.Signer, serial int64) (*x509.Certificate, crypto.Signer) {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: "Fikcyjny wystawca"},
		NotBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func TestCertificateQRSign(t *testing.T) {
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	invoiceQR, err := ksef.NewInvoiceQR(read(t, sale))
	if err != nil {
		t.Fatal(err)
	}
	invoiceQR.Env = ksef.Test
	for name, c := range map[string]struct {
		key    crypto.Signer
		serial int64
		hex    string
		size   int
	}{
		"RSA":   {rsaKey(t), 0x01F20A5D352AE590, "01F20A5D352AE590", 256},
		"ECDSA": {ecKey, -1, "", 64},
	} {
		serial, want := c.serial, c.hex
		if serial < 0 {
			// A serial number whose first bit is set takes a zero byte in
			// DER.
			serial, want = 0x7FFFFFFFFFFFFFFE, "7FFFFFFFFFFFFFFE"
			cert, _ := newCert(t, c.key, 0x80)
			if got := ksef.SerialNumber(cert); got != "0080" {
				t.Errorf("SerialNumber(0x80) = %s", got)
			}
		}
		cert, key := newCert(t, c.key, serial)
		q := invoiceQR.CertificateQR(ksef.ContextNIP, "5250000015", cert)
		if q.Serial != want || q.NIP != "5250000015" || q.Hash != invoiceQR.Hash || q.Env != ksef.Test {
			t.Errorf("%s: code II %+v", name, q)
		}
		if err := q.Check(); !hasField(err, "signature") {
			t.Errorf("%s: unsigned code: %v", name, err)
		}
		if err := q.Sign(key); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(q.Signature) != c.size {
			t.Errorf("%s: signature of %d bytes", name, len(q.Signature))
		}
		if err := q.Verify(cert); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		back, err := ksef.ParseCertificateQR(q.String())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := back.Verify(cert); err != nil {
			t.Errorf("%s: read back: %v", name, err)
		}
		if !strings.HasPrefix(q.String(), "https://qr-test.ksef.mf.gov.pl/certificate/Nip/5250000015/5250000015/"+want+"/") {
			t.Errorf("%s: String() = %s", name, q)
		}
		// The signature covers every part of the address.
		other := *back
		other.NIP = "7771002006"
		if err := other.Verify(cert); !hasField(err, "signature") {
			t.Errorf("%s: other NIP: %v", name, err)
		}
		other = *back
		other.Env = ksef.Production
		if err := other.Verify(cert); !hasField(err, "signature") {
			t.Errorf("%s: other environment: %v", name, err)
		}
		otherCert, _ := newCert(t, c.key, serial+1)
		if err := back.Verify(otherCert); !hasField(err, "serial") {
			t.Errorf("%s: other certificate: %v", name, err)
		}
	}

	// An ECDSA signature in ASN.1 DER verifies too.
	cert, _ := newCert(t, ecKey, 7)
	q := invoiceQR.CertificateQR(ksef.ContextInternalID, "5250000015-00001", cert)
	if err := q.Sign(ecKey); err != nil {
		t.Fatal(err)
	}
	der, err := asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(q.Signature[:32]), new(big.Int).SetBytes(q.Signature[32:])})
	if err != nil {
		t.Fatal(err)
	}
	q.Signature = der
	if err := q.Verify(cert); err != nil {
		t.Errorf("DER signature: %v", err)
	}

	// Keys that the KSeF does not admit.
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]crypto.Signer{"RSA 1024": small, "P-384": p384, "Ed25519": ed} {
		cert, _ := newCert(t, key, 9)
		q := invoiceQR.CertificateQR(ksef.ContextNIP, "5250000015", cert)
		if err := q.Sign(key); !hasField(err, "signature") {
			t.Errorf("%s: Sign: %v", name, err)
		}
		q.Signature = []byte{1}
		if err := q.Verify(cert); !hasField(err, "signature") {
			t.Errorf("%s: Verify: %v", name, err)
		}
	}

	// Sign checks the code first.
	bad := invoiceQR.CertificateQR("Pesel", "12345678901", cert)
	if err := bad.Sign(ecKey); !hasField(err, "context") {
		t.Errorf("Sign of a code with a bad context: %v", err)
	}
}

func TestQRContexts(t *testing.T) {
	base := ksef.CertificateQR{NIP: "1111111111", Serial: "01", Signature: []byte{1}}
	for _, c := range []struct {
		typ, id string
		ok      bool
	}{
		{ksef.ContextNIP, "5265877635", true},
		{ksef.ContextNIP, "0265877635", false},
		{ksef.ContextNIP, "5265877635-12345", false},
		{ksef.ContextInternalID, "5265877635-12345", true},
		{ksef.ContextInternalID, "5265877635-1234", false},
		{ksef.ContextNIPVATUE, "5265877635-ATU12345678", true},
		{ksef.ContextNIPVATUE, "5265877635-NL12345678901B", true},
		{ksef.ContextNIPVATUE, "5265877635-ES12345678Z", true},
		{ksef.ContextNIPVATUE, "5265877635-PL1234567890", false},
		{ksef.ContextNIPVATUE, "5265877635-ATU12345678$", false},
		{ksef.ContextPeppolID, "PPL123456", true},
		{ksef.ContextPeppolID, "PPL12345", false},
		{"nip", "5265877635", false},
	} {
		q := base
		q.ContextType, q.ContextID = c.typ, c.id
		if err := q.Check(); (err == nil) != c.ok {
			t.Errorf("%s %s: %v", c.typ, c.id, err)
		}
	}
}

func TestQRErrors(t *testing.T) {
	inv := strings.TrimPrefix(exampleInvoiceQR, "https://qr-test.ksef.mf.gov.pl")
	for _, c := range []struct{ url, field string }{
		{"http://qr-test.ksef.mf.gov.pl" + inv, "url"},
		{"https://qr.ksef.gov.pl" + inv, "url"},
		{"https://qr-test.ksef.mf.gov.pl/faktura/1111111111/01-02-2026/" + exampleHash, "url"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026", "url"},
		{exampleInvoiceQR + "/", "url"},
		{exampleInvoiceQR + "?x=1", "url"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111//" + exampleHash, "url"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzI%45", "url"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/111111111/01-02-2026/" + exampleHash, "nip"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/2026-02-01/" + exampleHash, "date"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/30-02-2026/" + exampleHash, "date"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/" + exampleHash + "=", "hash"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/UtQp9Gpc51y+u3xApZjIjgkpZ01js+J8KflSPW8WzIE", "hash"},
		{"https://qr-test.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/UtQp9Gpc51y", "hash"},
	} {
		if _, err := ksef.ParseInvoiceQR(c.url); !hasField(err, c.field) {
			t.Errorf("%s: %v, want a fault of %s", c.url, err, c.field)
		}
	}
	cert := strings.Split(exampleCertificateQR, "/")
	with := func(i int, v string) string {
		parts := append([]string(nil), cert...)
		parts[i] = v
		return strings.Join(parts, "/")
	}
	for _, c := range []struct{ url, field string }{
		{exampleInvoiceQR, "url"},
		{with(3, "invoice"), "url"},
		{with(4, "Pesel"), "context"},
		{with(5, "11111111"), "contextid"},
		{with(6, "1111111111x"), "nip"},
		{with(7, "01F20A5D352AE59G"), "serial"},
		{with(7, strings.Repeat("A", 41)), "serial"},
		{with(8, exampleHash[:40]), "hash"},
		{with(9, "mSkm=="), "signature"},
		{strings.Join(cert[:9], "/"), "url"},
	} {
		if _, err := ksef.ParseCertificateQR(c.url); !hasField(err, c.field) {
			t.Errorf("%s: %v, want a fault of %s", c.url, err, c.field)
		}
	}
	var none ksef.InvoiceQR
	none.Env = ksef.Environment(3)
	if err := none.Check(); !hasField(err, "url") || !hasField(err, "nip") || !hasField(err, "date") {
		t.Errorf("empty code I: %v", err)
	}
	if _, err := none.Symbol(); err == nil {
		t.Error("Symbol of an empty code I")
	}
	var noneII ksef.CertificateQR
	if err := noneII.Check(); !hasField(err, "context") || !hasField(err, "nip") || !hasField(err, "serial") || !hasField(err, "signature") {
		t.Errorf("empty code II: %v", err)
	}
	if _, err := noneII.Symbol(); err == nil {
		t.Error("Symbol of an empty code II")
	}
	var e *ksef.QRError
	if err := noneII.Check(); !errors.As(err, &e) || !strings.HasPrefix(e.Error(), "ksef: QR code: ") {
		t.Errorf("error %v", err)
	}
}

// hasField reports whether err holds a *ksef.QRError of the given field.
func hasField(err error, field string) bool {
	var found bool
	var walk func(error)
	walk = func(err error) {
		var e *ksef.QRError
		if errors.As(err, &e) && e.Field == field {
			found = true
		}
		if j, ok := err.(interface{ Unwrap() []error }); ok {
			for _, err := range j.Unwrap() {
				walk(err)
			}
		}
	}
	walk(err)
	return found
}

// FuzzParseQR reads any text as a code I and a code II: a code read without
// error is written back as it was read.
func FuzzParseQR(f *testing.F) {
	f.Add(exampleInvoiceQR)
	f.Add(exampleCertificateQR)
	f.Add("https://qr.ksef.mf.gov.pl/invoice/1111111111/29-02-2028/" + exampleHash)
	f.Fuzz(func(t *testing.T, s string) {
		if q, err := ksef.ParseInvoiceQR(s); err == nil {
			if got := q.String(); got != s {
				t.Errorf("%q read and written as %q", s, got)
			}
			if err := q.Check(); err != nil {
				t.Errorf("%q read but %v", s, err)
			}
		}
		if q, err := ksef.ParseCertificateQR(s); err == nil {
			if got := q.String(); got != s {
				t.Errorf("%q read and written as %q", s, got)
			}
			if err := q.Check(); err != nil {
				t.Errorf("%q read but %v", s, err)
			}
		}
	})
}
