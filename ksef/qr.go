package ksef

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/qrcode"
)

// Environment is an environment of the KSeF. The QR codes of an invoice
// hold the address of the service of verification of the environment in
// which it is issued (section « Środowiska » of the documentation of the
// QR codes).
type Environment int

// The environments of the KSeF.
const (
	Production Environment = iota // https://qr.ksef.mf.gov.pl
	Demo                          // https://qr-demo.ksef.mf.gov.pl, the pre-production environment
	Test                          // https://qr-test.ksef.mf.gov.pl, the test environment (release candidate)
)

var qrHosts = [...]string{
	Production: "qr.ksef.mf.gov.pl",
	Demo:       "qr-demo.ksef.mf.gov.pl",
	Test:       "qr-test.ksef.mf.gov.pl",
}

func (e Environment) host() string {
	if e < 0 || int(e) >= len(qrHosts) {
		return ""
	}
	return qrHosts[e]
}

// The labels printed under the QR codes on the visualization of an
// invoice: under the code I, the KSeF number of the invoice once the KSeF
// has assigned it, LabelOffline until then; under the code II,
// LabelCertificate.
const (
	LabelOffline     = "OFFLINE"
	LabelCertificate = "CERTYFIKAT"
)

// The types of the identifier of the context in which an invoice is issued
// (ContextIdentifier of the authentication to the KSeF), which the code II
// names. Their values follow the patterns of the authentication schema of
// the KSeF (schemat_auth_v2-1.xsd: TNIP, TIID, TNipVatUE and TPeppolId).
const (
	ContextNIP        = "Nip"        // a NIP: 10 digits
	ContextInternalID = "InternalId" // an internal identifier: a NIP, a hyphen and 5 digits (5265877635-12345)
	ContextNIPVATUE   = "NipVatUe"   // a composite identifier: a NIP, a hyphen and the VAT number of another member state, prefix included (5265877635-ATU12345678)
	ContextPeppolID   = "PeppolId"   // the identifier of a Peppol service provider: P, two capital letters and 6 digits
)

// nipPattern is the pattern of a NIP: TNrNIP of the schema FA(3) and TNIP
// of the authentication schema.
const nipPattern = `[1-9]((\d[1-9])|([1-9]\d))\d{7}`

// reNIP and contextPatterns are compiled on first use, not when the package
// is loaded: the pattern of TNipVatUE alone takes some 200 KB.
var (
	reNIP = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^` + nipPattern + `$`) })
	// contextPatterns are the patterns of the identifiers of a context, from
	// schemat_auth_v2-1.xsd; the anchors ^ and $ of TNipVatUE and
	// TPeppolId, which XML Schema reads as characters, are anchors here.
	contextPatterns = sync.OnceValue(func() map[string]*regexp.Regexp {
		return map[string]*regexp.Regexp{
			ContextNIP:        reNIP(),
			ContextInternalID: regexp.MustCompile(`^` + nipPattern + `-\d{5}$`),
			ContextNIPVATUE:   regexp.MustCompile(`^(` + nipPattern + `-((AT)(U\d{8})|(BE)([01]{1}\d{9})|(BG)(\d{9,10})|(CY)(\d{8}[A-Z])|(CZ)(\d{8,10})|(DE)(\d{9})|(DK)(\d{8})|(EE)(\d{9})|(EL)(\d{9})|(ES)([A-Z]\d{8}|\d{8}[A-Z]|[A-Z]\d{7}[A-Z])|(FI)(\d{8})|(FR)[A-Z0-9]{2}\d{9}|(HR)(\d{11})|(HU)(\d{8})|(IE)(\d{7}[A-Z]{2}|\d[A-Z0-9+*]\d{5}[A-Z])|(IT)(\d{11})|(LT)(\d{9}|\d{12})|(LU)(\d{8})|(LV)(\d{11})|(MT)(\d{8})|(NL)([A-Z0-9+*]{12})|(PT)(\d{9})|(RO)(\d{2,10})|(SE)(\d{12})|(SI)(\d{8})|(SK)(\d{10})|(XI)((\d{9}|(\d{12}))|(GD|HA)(\d{3}))))$`),
			ContextPeppolID:   regexp.MustCompile(`^P[A-Z]{2}[0-9]{6}$`),
		}
	})
)

// QRError is a fault of a QR code of the KSeF: a part of its address that
// is missing or malformed, a value that differs from the invoice or the
// certificate, or a signature that does not verify.
type QRError struct {
	// Field is the part of the code: "url" for the address as a whole,
	// "nip", "date", "hash", "context", "contextid", "serial" or
	// "signature".
	Field string
	Msg   string
}

// Error returns the part of the code and what is wrong.
func (e *QRError) Error() string { return "ksef: QR code: " + e.Field + ": " + e.Msg }

type qrErrors []error

func (es *qrErrors) fail(field, format string, args ...any) {
	*es = append(*es, &QRError{Field: field, Msg: fmt.Sprintf(format, args...)})
}

// InvoiceQR is the content of the code I of an invoice (KOD I), which every
// visualization of an invoice of the KSeF carries, a PDF or a print: the
// address at which anyone checks that the invoice is in the KSeF and
// unchanged, and downloads it. It is the address of the service of
// verification of the environment, then the NIP of the seller, the issue
// date of the invoice and the SHA-256 of its file in base64url without
// padding:
//
//	https://qr.ksef.mf.gov.pl/invoice/1111111111/01-02-2026/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE
//
// An invoice issued online carries the code I alone, with its KSeF number
// printed under it. An invoice issued offline carries the code I, with
// LabelOffline under it until the KSeF assigns its number, and the code II
// (CertificateQR).
type InvoiceQR struct {
	Env  Environment
	NIP  string            // NIP of the seller (Podmiot1), 10 digits
	Date invoice.Date      // issue date of the invoice (P_1), written DD-MM-YYYY
	Hash [sha256.Size]byte // SHA-256 of the file of the invoice, as sent to the KSeF
}

// NewInvoiceQR returns the code I of the invoice whose file is data, in
// production: the NIP of the seller (Podmiot1/DaneIdentyfikacyjne/NIP), the
// issue date (Fa/P_1) and the SHA-256 of data, byte for byte as sent to the
// KSeF. Set Env on the result for the demo or test environment. It fails
// when data is not an invoice of the KSeF (the error then wraps
// ErrNotFaktura), when it is a VAT RR invoice FA_RR(1), whose code I the
// documentation of the KSeF does not describe (it gives the issue date P_1
// of FA(3) only), or when its NIP or its date is missing or malformed.
func NewInvoiceQR(data []byte) (*InvoiceQR, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("ksef: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	if Version(root) != SchemaVersion {
		return nil, &QRError{Field: "invoice", Msg: "a VAT RR invoice " + SchemaVersionRR + " has no code I: the documentation of the KSeF describes it with the issue date P_1 of " + SchemaVersion + " only"}
	}
	q := &InvoiceQR{NIP: root.Value("Podmiot1/DaneIdentyfikacyjne/NIP"), Hash: sha256.Sum256(data)}
	if s := root.Value("Fa/P_1"); s != "" {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return nil, &QRError{Field: "date", Msg: fmt.Sprintf("P_1 %q is not a date YYYY-MM-DD", s)}
		}
		q.Date = invoice.DateOf(d)
	}
	if err := q.Check(); err != nil {
		return nil, err
	}
	return q, nil
}

// String returns the address that the code I holds. It does not check the
// values: Check does.
func (q *InvoiceQR) String() string {
	return "https://" + q.Env.host() + "/invoice/" + q.NIP + "/" + formatQRDate(q.Date) + "/" + base64.RawURLEncoding.EncodeToString(q.Hash[:])
}

// Check reports what keeps the KSeF from verifying q, each fault as a
// *QRError: an environment that is not one of the three, a NIP that does
// not match the pattern of the NIP of the schema FA(3) (TNrNIP), an issue
// date missing or that is not a real day. Like the schema, Check does not
// check the control digit of the NIP. Whether the invoice is in the KSeF is
// for the KSeF to say.
func (q *InvoiceQR) Check() error {
	var es qrErrors
	checkEnv(&es, q.Env)
	checkNIP(&es, q.NIP)
	switch {
	case q.Date.IsZero():
		es.fail("date", "missing: the issue date of the invoice (P_1) is mandatory")
	case !q.Date.Valid():
		es.fail("date", "%s is not a date", formatQRDate(q.Date))
	}
	return errors.Join(es...)
}

// Verify reports whether q is the code I of the invoice whose file is data:
// the same SHA-256, NIP of the seller and issue date. The environment is
// not compared.
func (q *InvoiceQR) Verify(data []byte) error {
	want, err := NewInvoiceQR(data)
	if err != nil {
		return err
	}
	var es qrErrors
	if q.Hash != want.Hash {
		es.fail("hash", "the SHA-256 of the file is %s, not %s", base64.RawURLEncoding.EncodeToString(want.Hash[:]), base64.RawURLEncoding.EncodeToString(q.Hash[:]))
	}
	if q.NIP != want.NIP {
		es.fail("nip", "the NIP of the seller is %s, not %s", want.NIP, q.NIP)
	}
	if q.Date != want.Date {
		es.fail("date", "the issue date is %s, not %s", formatQRDate(want.Date), formatQRDate(q.Date))
	}
	return errors.Join(es...)
}

// Symbol checks q and encodes its address in a QR Code symbol (ISO/IEC
// 18004) at error correction level M, the level of the client of the
// Ministry of Finance. Draw it with the PNG or SVG method of the symbol on
// the visualization of the invoice, with the KSeF number of the invoice or
// LabelOffline under it.
func (q *InvoiceQR) Symbol() (*qrcode.Symbol, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	return encodeQR(q.String())
}

// CertificateQR returns the code II of the invoice of q, issued in the
// context of type ctxType (ContextNIP…) and identifier ctxID with the KSeF
// certificate cert of the issuer. The code is not signed: sign it with the
// private key of cert (Sign).
func (q *InvoiceQR) CertificateQR(ctxType, ctxID string, cert *x509.Certificate) *CertificateQR {
	return &CertificateQR{Env: q.Env, ContextType: ctxType, ContextID: ctxID, NIP: q.NIP, Serial: SerialNumber(cert), Hash: q.Hash}
}

// ParseInvoiceQR reads the address of a code I and checks it as Check
// does. It returns the values it could read with the error, which joins a
// *QRError for each fault: an address that is not https on the host of an
// environment, a path that is not /invoice/{NIP}/{DD-MM-YYYY}/{SHA-256}, a
// query or a fragment, a date that is not DD-MM-YYYY, a SHA-256 that is not
// 32 bytes in base64url without padding, then the faults of Check.
func ParseInvoiceQR(s string) (*InvoiceQR, error) {
	q := new(InvoiceQR)
	var es qrErrors
	parts, ok := splitQR(&es, s, &q.Env, "invoice", 3)
	if !ok {
		return q, errors.Join(es...)
	}
	q.NIP = parts[0]
	q.Date = parseQRDate(&es, parts[1])
	q.Hash = parseHash(&es, parts[2])
	if len(es) == 0 {
		return q, q.Check()
	}
	checkNIP(&es, q.NIP)
	return q, errors.Join(es...)
}

// CertificateQR is the content of the code II of an invoice issued offline
// (KOD II): the address at which anyone checks that the issuer holds a
// valid KSeF certificate and the right to issue the invoice in the context
// that the code names. It is the address of the service of verification of
// the environment, then the type and the identifier of the context, the
// NIP of the seller, the serial number of the certificate, the SHA-256 of
// the file of the invoice and the signature of that address, without
// https://, by the private key of the certificate, in base64url without
// padding:
//
//	https://qr.ksef.mf.gov.pl/certificate/Nip/1111111111/1111111111/01F20A5D352AE590/UtQp9Gpc51y-u3xApZjIjgkpZ01js-J8KflSPW8WzIE/mSkm_XmM…
//
// LabelCertificate is printed under it.
type CertificateQR struct {
	Env         Environment
	ContextType string            // type of the identifier of the context: ContextNIP, ContextInternalID, ContextNIPVATUE or ContextPeppolID
	ContextID   string            // identifier of the context
	NIP         string            // NIP of the seller (Podmiot1), 10 digits
	Serial      string            // serial number of the KSeF certificate of the issuer, in hexadecimal (see SerialNumber)
	Hash        [sha256.Size]byte // SHA-256 of the file of the invoice, as sent to the KSeF
	Signature   []byte            // signature of the address by the private key of the certificate (see Sign)
}

// SerialNumber returns the serial number of a certificate as the code II
// writes it: the bytes of its DER encoding in capital hexadecimal
// (01F20A5D352AE590), as the client of the Ministry of Finance takes it
// from X509Certificate2.SerialNumber.
func SerialNumber(cert *x509.Certificate) string {
	b := cert.SerialNumber.Bytes()
	if len(b) == 0 || b[0]&0x80 != 0 {
		// The DER encoding of a positive integer whose first bit is set
		// starts with a zero byte.
		b = append([]byte{0}, b...)
	}
	return strings.ToUpper(hex.EncodeToString(b))
}

// signed returns the text that the signature covers: the address of the
// code without https:// and without its signature.
func (q *CertificateQR) signed() string {
	return q.Env.host() + "/certificate/" + q.ContextType + "/" + q.ContextID + "/" + q.NIP + "/" + q.Serial + "/" + base64.RawURLEncoding.EncodeToString(q.Hash[:])
}

// String returns the address that the code II holds. It does not check the
// values: Check does.
func (q *CertificateQR) String() string {
	return "https://" + q.signed() + "/" + base64.RawURLEncoding.EncodeToString(q.Signature)
}

// Sign checks q, apart from its signature, and signs it with key, the
// private key of the KSeF certificate of the issuer. The signature covers
// the SHA-256 of the address without https:// and without the signature.
// An RSA key, of 2048 bits at least, signs in RSASSA-PSS with SHA-256,
// MGF1 with SHA-256 and a salt of 32 bytes; an ECDSA key, on the curve
// P-256, signs with SHA-256, the signature written as the concatenation of
// r and s on 32 bytes each (IEEE P1363), the form that the documentation of
// the QR codes recommends.
func (q *CertificateQR) Sign(key crypto.Signer) error {
	var es qrErrors
	q.check(&es, false)
	if len(es) > 0 {
		return errors.Join(es...)
	}
	digest := sha256.Sum256([]byte(q.signed()))
	switch pub := key.Public().(type) {
	case *rsa.PublicKey:
		if err := checkRSA(pub); err != nil {
			return err
		}
		sig, err := key.Sign(rand.Reader, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256})
		if err != nil {
			return fmt.Errorf("ksef: QR code: %w", err)
		}
		q.Signature = sig
	case *ecdsa.PublicKey:
		if err := checkECDSA(pub); err != nil {
			return err
		}
		der, err := key.Sign(rand.Reader, digest[:], crypto.SHA256)
		if err != nil {
			return fmt.Errorf("ksef: QR code: %w", err)
		}
		var rs struct{ R, S *big.Int }
		if rest, err := asn1.Unmarshal(der, &rs); err != nil || len(rest) > 0 || rs.R.Sign() <= 0 || rs.S.Sign() <= 0 || rs.R.BitLen() > 256 || rs.S.BitLen() > 256 {
			return &QRError{Field: "signature", Msg: "the key returned a malformed ECDSA signature"}
		}
		sig := make([]byte, 64)
		rs.R.FillBytes(sig[:32])
		rs.S.FillBytes(sig[32:])
		q.Signature = sig
	default:
		return &QRError{Field: "signature", Msg: fmt.Sprintf("key of type %T: the KSeF certificates have RSA or ECDSA P-256 keys", pub)}
	}
	return nil
}

// Verify reports whether q was signed by the private key of cert, the KSeF
// certificate of the issuer: the serial number of cert must be that of the
// code, and the signature must verify with its public key, an RSA key in
// RSASSA-PSS or an ECDSA P-256 key, its signature in IEEE P1363 or in ASN.1
// DER (RFC 3279), the two forms that the documentation of the QR codes
// admits. Verify does not check the certificate itself: that it is a KSeF
// certificate, valid and not revoked, and that its holder may issue the
// invoice in the context of the code, is for the KSeF to say.
func (q *CertificateQR) Verify(cert *x509.Certificate) error {
	if s := SerialNumber(cert); !strings.EqualFold(q.Serial, s) {
		return &QRError{Field: "serial", Msg: fmt.Sprintf("the serial number of the certificate is %s, not %s", s, q.Serial)}
	}
	digest := sha256.Sum256([]byte(q.signed()))
	switch pub := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		if err := checkRSA(pub); err != nil {
			return err
		}
		if rsa.VerifyPSS(pub, crypto.SHA256, digest[:], q.Signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) != nil {
			return &QRError{Field: "signature", Msg: "the RSASSA-PSS signature does not verify with the key of the certificate"}
		}
	case *ecdsa.PublicKey:
		if err := checkECDSA(pub); err != nil {
			return err
		}
		var ok bool
		if len(q.Signature) == 64 {
			r := new(big.Int).SetBytes(q.Signature[:32])
			s := new(big.Int).SetBytes(q.Signature[32:])
			ok = ecdsa.Verify(pub, digest[:], r, s)
		} else {
			ok = ecdsa.VerifyASN1(pub, digest[:], q.Signature)
		}
		if !ok {
			return &QRError{Field: "signature", Msg: "the ECDSA signature does not verify with the key of the certificate"}
		}
	default:
		return &QRError{Field: "signature", Msg: fmt.Sprintf("key of type %T: the KSeF certificates have RSA or ECDSA P-256 keys", pub)}
	}
	return nil
}

func checkRSA(pub *rsa.PublicKey) error {
	if n := pub.N.BitLen(); n < 2048 {
		return &QRError{Field: "signature", Msg: fmt.Sprintf("RSA key of %d bits: 2048 at least", n)}
	}
	return nil
}

func checkECDSA(pub *ecdsa.PublicKey) error {
	if pub.Curve != elliptic.P256() {
		return &QRError{Field: "signature", Msg: fmt.Sprintf("ECDSA key on the curve %s: P-256 only", pub.Curve.Params().Name)}
	}
	return nil
}

// Check reports what keeps the KSeF from verifying q, each fault as a
// *QRError: an environment that is not one of the three, a type of context
// that is not one of the four, an identifier of the context that does not
// match the pattern of its type, a NIP of the seller that does not match the
// pattern of the NIP, a serial number that is not 1 to 40 hexadecimal digits
// (20 bytes at most, RFC 5280), a signature missing. Check does not verify
// the signature: Verify does, against the certificate.
func (q *CertificateQR) Check() error {
	var es qrErrors
	q.check(&es, true)
	return errors.Join(es...)
}

func (q *CertificateQR) check(es *qrErrors, signature bool) {
	checkEnv(es, q.Env)
	if re, ok := contextPatterns()[q.ContextType]; !ok {
		es.fail("context", "%q is not a type of context: Nip, InternalId, NipVatUe or PeppolId", q.ContextType)
	} else if !re.MatchString(q.ContextID) {
		es.fail("contextid", "%q is not an identifier of type %s", q.ContextID, q.ContextType)
	}
	checkNIP(es, q.NIP)
	if n := len(q.Serial); n == 0 || n > 40 || !isHex(q.Serial) {
		es.fail("serial", "%q is not a serial number: 1 to 40 hexadecimal digits", q.Serial)
	}
	if signature && len(q.Signature) == 0 {
		es.fail("signature", "missing: the code II is signed by the key of the certificate")
	}
}

// Symbol checks q and encodes its address in a QR Code symbol (ISO/IEC
// 18004) at error correction level M, as InvoiceQR.Symbol does. Draw it
// with LabelCertificate under it.
func (q *CertificateQR) Symbol() (*qrcode.Symbol, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	return encodeQR(q.String())
}

// ParseCertificateQR reads the address of a code II and checks it as Check
// does. It returns the values it could read with the error, which joins a
// *QRError for each fault: an address that is not https on the host of an
// environment, a path that is not /certificate/{type}/{identifier}/{NIP}/
// {serial}/{SHA-256}/{signature}, a query or a fragment, a SHA-256 that is
// not 32 bytes or a signature that is not in base64url without padding,
// then the faults of Check. The signature is verified by Verify.
func ParseCertificateQR(s string) (*CertificateQR, error) {
	q := new(CertificateQR)
	var es qrErrors
	parts, ok := splitQR(&es, s, &q.Env, "certificate", 6)
	if !ok {
		return q, errors.Join(es...)
	}
	q.ContextType, q.ContextID, q.NIP, q.Serial = parts[0], parts[1], parts[2], parts[3]
	q.Hash = parseHash(&es, parts[4])
	sig, ok := decodeBase64URL(parts[5])
	if !ok {
		es.fail("signature", "%q is not in base64url without padding", parts[5])
	}
	q.Signature = sig
	// A signature that could not be read is not reported missing too.
	q.check(&es, ok)
	return q, errors.Join(es...)
}

// splitQR checks the address s of a code of the service kind (invoice or
// certificate), sets the environment of its host and returns the n
// segments of its path after the service.
func splitQR(es *qrErrors, s string, env *Environment, kind string, n int) ([]string, bool) {
	rest, ok := strings.CutPrefix(s, "https://")
	if !ok {
		es.fail("url", "%q does not start with https://", s)
		return nil, false
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		es.fail("url", "%q has a query or a fragment", s)
		return nil, false
	}
	host, path, _ := strings.Cut(rest, "/")
	found := false
	for e, h := range qrHosts {
		if host == h {
			*env, found = Environment(e), true
		}
	}
	if !found {
		es.fail("url", "%q is not the host of an environment of the KSeF: qr.ksef.mf.gov.pl, qr-demo.ksef.mf.gov.pl or qr-test.ksef.mf.gov.pl", host)
		return nil, false
	}
	parts := strings.Split(path, "/")
	if len(parts) != n+1 || parts[0] != kind {
		es.fail("url", "the path %q is not /%s followed by %d segments", "/"+path, kind, n)
		return nil, false
	}
	parts = parts[1:]
	for _, p := range parts {
		if p == "" || strings.ContainsRune(p, '%') {
			es.fail("url", "the path %q has an empty or percent-encoded segment", "/"+path)
			return nil, false
		}
	}
	return parts, true
}

func checkEnv(es *qrErrors, e Environment) {
	if e.host() == "" {
		es.fail("url", "%d is not an environment of the KSeF", int(e))
	}
}

func checkNIP(es *qrErrors, nip string) {
	switch {
	case nip == "":
		es.fail("nip", "missing: the NIP of the seller is mandatory")
	case !reNIP().MatchString(nip):
		es.fail("nip", "%q is not a NIP: 10 digits", nip)
	}
}

func parseHash(es *qrErrors, s string) (h [sha256.Size]byte) {
	b, ok := decodeBase64URL(s)
	if !ok || len(b) != sha256.Size {
		es.fail("hash", "%q is not a SHA-256 in base64url without padding: 43 characters", s)
		return h
	}
	copy(h[:], b)
	return h
}

// decodeBase64URL decodes s, in base64url without padding. Only the
// characters of the alphabet are admitted: the decoder of package
// encoding/base64 skips line breaks.
func decodeBase64URL(s string) ([]byte, bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !('A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_') {
			return nil, false
		}
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(s)
	return b, err == nil
}

// formatQRDate writes d as DD-MM-YYYY.
func formatQRDate(d invoice.Date) string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%02d-%02d-%04d", d.Day(), int(d.Month()), d.Year())
}

// parseQRDate reads a date DD-MM-YYYY.
func parseQRDate(es *qrErrors, s string) invoice.Date {
	if len(s) == 10 && s[2] == '-' && s[5] == '-' && isDigitsQR(s[:2]) && isDigitsQR(s[3:5]) && isDigitsQR(s[6:]) {
		day, _ := strconv.Atoi(s[:2])
		month, _ := strconv.Atoi(s[3:5])
		year, _ := strconv.Atoi(s[6:])
		if d := invoice.NewDate(year, time.Month(month), day); d.Valid() {
			return d
		}
	}
	es.fail("date", "%q is not a date DD-MM-YYYY", s)
	return invoice.Date{}
}

func isDigitsQR(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !('0' <= c && c <= '9' || 'A' <= c && c <= 'F' || 'a' <= c && c <= 'f') {
			return false
		}
	}
	return true
}

func encodeQR(s string) (*qrcode.Symbol, error) {
	return qrcode.Encode([]byte(s), qrcode.Options{Level: qrcode.Medium})
}
