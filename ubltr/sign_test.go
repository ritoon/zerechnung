package ubltr_test

import (
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/sigtest"
	"github.com/ritoon/zerechnung/internal/xmldsig"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/ubltr"
	"github.com/ritoon/zerechnung/validate"
)

var signingTime = sigtest.Epoch.Add(-time.Hour)

// sellers maps the test invoices to the VKN of their seller, which
// cac:Signature names.
var sellers = map[string]string{commercial: "1234567803", withholding: "3880612445", export: "5120497736"}

// extContent is the path of the element that receives the signature.
var extContent = []xmldsig.Name{
	{Space: "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2", Local: "UBLExtensions"},
	{Space: "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2", Local: "UBLExtension"},
	{Space: "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2", Local: "ExtensionContent"},
}

func sign(t *testing.T, doc []byte, o *ubltr.SignOptions) []byte {
	t.Helper()
	out, err := ubltr.Sign(doc, o)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	return out
}

// TestSignAndRead seals the test invoices with keys of each type: the
// signature goes into the UBL extension with the Id that cac:Signature
// refers to, ReadSignature verifies it, and the invoice becomes valid
// against the schema and the schematron of the GİB, which admit one
// transform per reference.
func TestSignAndRead(t *testing.T) {
	p := sigtest.New(t)
	for _, name := range []string{commercial, withholding, export} {
		doc := read(t, name)
		for _, keyType := range []string{"RSA", "RSA-PSS", "ECDSA"} {
			o := sigtest.LeafOptions{CommonName: "Örnek A.Ş.", SerialNumber: sellers[name], KeyUsage: x509.KeyUsageDigitalSignature}
			if keyType == "ECDSA" {
				o.Key = sigtest.ECKey(t)
			}
			cert, key := p.Leaf(t, o)
			signed := sign(t, doc, &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, p.Intermediate}, SigningTime: signingTime, PSS: keyType == "RSA-PSS"})
			s := string(signed)
			if !strings.Contains(s, `<ext:ExtensionContent><ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#" Id="Signature">`) ||
				strings.Count(s, "<ds:Signature ") != 1 || strings.Count(s, "<ds:Transform ") != 1 {
				t.Fatalf("%s %s: signature not in place, or with other transforms:\n%s", name, keyType, s)
			}
			sig, err := ubltr.ReadSignature(signed)
			if err != nil {
				t.Fatalf("%s %s: ReadSignature: %v", name, keyType, err)
			}
			if sig.ID != "Signature" || !sig.Certificate.Equal(cert) || len(sig.Certificates) != 1 || !sig.Certificates[0].Equal(p.Intermediate) ||
				!sig.SigningTime.Equal(signingTime) || sig.SigningCertificate != "SigningCertificate" || sig.SerialNumber != sellers[name] {
				t.Errorf("%s %s: signature = %+v", name, keyType, sig)
			}
			if !ubltr.Signed(mustTree(t, signed)) || ubltr.Signed(mustTree(t, doc)) {
				t.Errorf("%s %s: Signed is wrong", name, keyType)
			}
			r := validate.XML(signed, &validate.Options{ReceivedAt: sigtest.Epoch})
			if got := ruleList(r); got != "UBLTR-02" {
				t.Errorf("%s %s: findings %s\n%v", name, keyType, got, r.Findings)
			}
			at := sigtest.Epoch
			vo := &ubltr.VerifyOptions{Roots: p.Roots, At: at, OCSP: [][]byte{p.OCSP(t, cert, sigtest.OCSPGood, time.Time{}, at, false)}}
			if r := ubltr.VerifySignature(signed, vo); len(r.Findings) != 0 {
				t.Errorf("%s %s: VerifySignature: %v", name, keyType, r.Findings)
			}
			inv, err := ubltr.Parse(signed)
			if err != nil || inv.Number == "" {
				t.Errorf("%s %s: Parse of the signed invoice: %v", name, keyType, err)
			}
		}
	}
}

func mustTree(t *testing.T, doc []byte) *xmltree.Node {
	t.Helper()
	root, err := xmltree.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// ruleList returns the rules of a report, sorted and joined by spaces.
func ruleList(r *validate.Report) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// TestSignReference checks that the Id of the signature follows the
// reference of cac:Signature, as in the signed examples of the GİB
// (#Signature_<number of the invoice>).
func TestSignReference(t *testing.T) {
	p := sigtest.New(t)
	cert, key := p.Leaf(t, sigtest.LeafOptions{SerialNumber: sellers[commercial]})
	doc := strings.Replace(string(read(t, commercial)), "<cbc:URI>#Signature</cbc:URI>", "<cbc:URI>#Signature_ABC2026000000042</cbc:URI>", 1)
	signed := sign(t, []byte(doc), &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{cert}, SigningTime: signingTime})
	sig, err := ubltr.ReadSignature(signed)
	if err != nil || sig.ID != "Signature_ABC2026000000042" {
		t.Fatalf("ReadSignature = %+v, %v", sig, err)
	}
	if !strings.Contains(string(signed), `Id="Signature_ABC2026000000042-signedprops"`) {
		t.Errorf("signed properties without the Id of the signature:\n%s", signed)
	}
	// Without cac:Signature, the Id is Signature.
	start, end := strings.Index(doc, "<cac:Signature>"), strings.Index(doc, "</cac:Signature>")+len("</cac:Signature>")
	signed = sign(t, []byte(doc[:start]+doc[end:]), &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{cert}})
	if sig, err := ubltr.ReadSignature(signed); err != nil || sig.ID != "Signature" || sig.SigningTime.IsZero() {
		t.Errorf("without cac:Signature: ReadSignature = %+v, %v", sig, err)
	}
}

func TestSignErrors(t *testing.T) {
	p := sigtest.New(t)
	cert, key := p.Leaf(t, sigtest.LeafOptions{})
	other, _ := p.Leaf(t, sigtest.LeafOptions{Key: sigtest.ECKey(t)})
	opts := &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{cert}, SigningTime: signingTime}
	doc := string(read(t, commercial))
	const empty = "<ext:ExtensionContent></ext:ExtensionContent>"
	extensions := doc[strings.Index(doc, "<ext:UBLExtensions>") : strings.Index(doc, "</ext:UBLExtensions>")+len("</ext:UBLExtensions>")]
	signed := string(sign(t, []byte(doc), opts))
	for _, c := range []struct {
		name string
		doc  string
		opts *ubltr.SignOptions
		want string
	}{
		{"no options", doc, nil, "no signing options"},
		{"not XML", "fatura", opts, "ubltr: "},
		{"not UBL-TR", string(read(t, spanishInvoice)), opts, "not a UBL-TR invoice"},
		{"already signed", signed, opts, "already holds <Signature>"},
		{"no UBL extension", strings.Replace(doc, extensions, "", 1), opts, "no UBL extension"},
		{"empty-element tag", strings.Replace(doc, empty, "<ext:ExtensionContent/>", 1), opts, "ExtensionContent has no end tag"},
		{"reference by URL", strings.Replace(doc, "<cbc:URI>#Signature</cbc:URI>", "<cbc:URI>https://example.com/imza</cbc:URI>", 1), opts, `refers to the signature by "https://example.com/imza"`},
		{"invalid Id", strings.Replace(doc, "<cbc:URI>#Signature</cbc:URI>", "<cbc:URI>#1</cbc:URI>", 1), opts, `"1" is not an identifier`},
		{"Id taken", strings.Replace(doc, "<cbc:ID>ABC2026000000042</cbc:ID>", `<cbc:ID Id="Signature">ABC2026000000042</cbc:ID>`, 1), opts, `already bears the Id "Signature"`},
		{"other certificate", doc, &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{other}}, "does not match the key"},
		{"no signer", doc, &ubltr.SignOptions{Chain: []*x509.Certificate{cert}}, "no signer"},
	} {
		_, err := ubltr.Sign([]byte(c.doc), c.opts)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Sign error = %v, want %q", c.name, err, c.want)
		}
	}
	if _, err := ubltr.Sign(read(t, spanishInvoice), opts); !errors.Is(err, ubltr.ErrNotUBLTR) {
		t.Errorf("Sign of a Facturae document: %v, want ErrNotUBLTR", err)
	}
	if _, err := ubltr.ReadSignature([]byte(doc)); !errors.Is(err, ubltr.ErrNotSigned) {
		t.Errorf("ReadSignature of an unsigned invoice: %v, want ErrNotSigned", err)
	}
	big := make([]byte, ubltr.MaxFileSize+1)
	if _, err := ubltr.Sign(big, opts); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("Sign of a large document: %v", err)
	}
	if _, err := ubltr.ReadSignature(big); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("ReadSignature of a large document: %v", err)
	}
}

// findings returns the rules of a report with their severity, sorted, as
// "TR-SIG-02:error".
func findings(r *ubltr.Report) string {
	var out []string
	for _, f := range r.Findings {
		if f.Source != rules.SourceTRSeal {
			out = append(out, f.Rule+":wrong source "+f.Source)
		}
		out = append(out, f.Rule+":"+f.Severity.String())
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func TestVerifySignatureRules(t *testing.T) {
	doc := read(t, commercial)
	p := sigtest.New(t)
	at := sigtest.Epoch
	leafOf := func(o sigtest.LeafOptions) ([]*x509.Certificate, crypto.Signer) {
		if o.SerialNumber == "" {
			o.SerialNumber = sellers[commercial]
		}
		cert, key := p.Leaf(t, o)
		return []*x509.Certificate{cert, p.Intermediate}, key
	}
	chain, key := leafOf(sigtest.LeafOptions{})
	leaf := chain[0]
	good := func(c *x509.Certificate, when time.Time) [][]byte {
		return [][]byte{p.OCSP(t, c, sigtest.OCSPGood, time.Time{}, when, false)}
	}
	opts := func(edit func(*ubltr.VerifyOptions)) *ubltr.VerifyOptions {
		o := &ubltr.VerifyOptions{Roots: p.Roots, At: at, OCSP: good(leaf, at)}
		if edit != nil {
			edit(o)
		}
		return o
	}
	signed := sign(t, doc, &ubltr.SignOptions{Signer: key, Chain: chain, SigningTime: signingTime})
	// xml writes the signature of Sign with one change.
	xml := func(d []byte, edit func(*xmldsig.SignOptions)) []byte {
		o := &xmldsig.SignOptions{Signer: key, Chain: chain, SigningTime: signingTime, SigningCertificateV1: true, ID: "Signature", Parent: extContent, ImplicitC14N: true}
		edit(o)
		out, err := xmldsig.SignEnveloped(d, o)
		if err != nil {
			t.Fatalf("SignEnveloped: %v", err)
		}
		return out
	}
	sealedBy := func(o sigtest.LeafOptions) ([]byte, *x509.Certificate) {
		c, k := leafOf(o)
		return sign(t, doc, &ubltr.SignOptions{Signer: k, Chain: c, SigningTime: signingTime}), c[0]
	}
	notTR := []byte(strings.Replace(string(doc), "<cbc:CustomizationID>TR1.2<", "<cbc:CustomizationID>urn:cen.eu:en16931:2017<", 1))

	type tc struct {
		name string
		doc  []byte
		opts *ubltr.VerifyOptions
		want string
	}
	cases := []tc{
		{"valid", signed, opts(nil), ""},
		{"nil options", signed, nil, "TR-SIG-09:warning TR-SIG-10:info"},
		{"TR-SIG-01 not signed", doc, opts(nil), "TR-SIG-01:error"},
		{"TR-SIG-02 tampered", []byte(strings.Replace(string(signed), "Ödeme 30 gün", "Ödeme 60 gün", 1)), opts(nil), "TR-SIG-02:error"},
		{"TR-SIG-02 signed properties changed", []byte(strings.Replace(string(signed), "<xades:MimeType>text/xml<", "<xades:MimeType>application/xml<", 1)), opts(nil), "TR-SIG-02:error"},
		{"TR-SIG-02 not XML", []byte("fatura"), opts(nil), "TR-SIG-02:error"},
		{"TR-SIG-02 signature in the root element", xml(doc, func(o *xmldsig.SignOptions) { o.Parent = nil }), opts(nil), "TR-SIG-02:error"},
		{"SigningCertificateV2", xml(doc, func(o *xmldsig.SignOptions) { o.SigningCertificateV1 = false }), opts(nil), ""},
		{"canonicalization transforms", xml(doc, func(o *xmldsig.SignOptions) { o.ImplicitC14N = false }), opts(nil), ""},
		{"TR-SIG-03 signing time after the reception", xml(doc, func(o *xmldsig.SignOptions) { o.SigningTime = at.Add(time.Hour) }), opts(nil), "TR-SIG-03:error"},
		{"TR-SIG-04 other Id", xml(doc, func(o *xmldsig.SignOptions) { o.ID = "Imza" }), opts(nil), "TR-SIG-04:warning"},
		{"TR-SIG-11 not UBL-TR", xml(notTR, func(*xmldsig.SignOptions) {}), opts(nil), "TR-SIG-11:error"},
		{"TR-SIG-06 expired", signed, opts(func(o *ubltr.VerifyOptions) {
			o.At = leaf.NotAfter.Add(time.Hour)
			o.OCSP = good(leaf, o.At)
		}), "TR-SIG-06:error TR-SIG-10:info"},
		{"TR-SIG-06 not valid yet", signed, opts(func(o *ubltr.VerifyOptions) {
			o.At = leaf.NotBefore.Add(-time.Hour)
			o.OCSP = good(leaf, o.At)
		}), "TR-SIG-03:error TR-SIG-06:error"},
		{"TR-SIG-07 untrusted", signed, opts(func(o *ubltr.VerifyOptions) { o.Roots = sigtest.New(t).Roots }), "TR-SIG-07:error"},
		{"TR-SIG-08 revoked", signed, opts(func(o *ubltr.VerifyOptions) {
			o.OCSP = nil
			o.CRLs = []*x509.RevocationList{p.CRL(t, at, at.Add(-time.Minute), false, leaf)}
		}), "TR-SIG-08:error"},
		{"TR-SIG-08 revoked, OCSP", signed, opts(func(o *ubltr.VerifyOptions) {
			o.OCSP = [][]byte{p.OCSP(t, leaf, sigtest.OCSPRevoked, at.Add(-time.Minute), at, false)}
		}), "TR-SIG-08:error"},
		{"TR-SIG-09 no roots", signed, opts(func(o *ubltr.VerifyOptions) { o.Roots = nil }), "TR-SIG-09:warning"},
		{"TR-SIG-10 no revocation data", signed, opts(func(o *ubltr.VerifyOptions) { o.OCSP = nil }), "TR-SIG-10:info"},
	}
	other, otherCert := sealedBy(sigtest.LeafOptions{SerialNumber: "1111111111"})
	cases = append(cases, tc{"TR-SIG-05 other VKN", other, opts(func(o *ubltr.VerifyOptions) { o.OCSP = good(otherCert, at) }), "TR-SIG-05:warning"})
	none, noneCert := sealedBy(sigtest.LeafOptions{SerialNumber: "-"})
	cases = append(cases, tc{"TR-SIG-05 no serial number", none, opts(func(o *ubltr.VerifyOptions) { o.OCSP = good(noneCert, at) }), "TR-SIG-05:warning"})
	enc, encCert := sealedBy(sigtest.LeafOptions{KeyUsage: x509.KeyUsageKeyEncipherment})
	cases = append(cases, tc{"TR-SIG-06 key usage", enc, opts(func(o *ubltr.VerifyOptions) { o.OCSP = good(encCert, at) }), "TR-SIG-06:error"})
	// The TCKN of a qualified electronic certificate names the signer as
	// well as a VKN.
	tckn := []byte(strings.Replace(string(doc), `<cbc:ID schemeID="VKN_TCKN">1234567803</cbc:ID>`, `<cbc:ID schemeID="VKN_TCKN">10000000146</cbc:ID>`, 1))
	c, k := leafOf(sigtest.LeafOptions{SerialNumber: "10000000146"})
	cases = append(cases, tc{"TCKN", sign(t, tckn, &ubltr.SignOptions{Signer: k, Chain: c, SigningTime: signingTime}), opts(func(o *ubltr.VerifyOptions) { o.OCSP = good(c[0], at) }), ""})

	for _, c := range cases {
		r := ubltr.VerifySignature(c.doc, c.opts)
		if got := findings(r); got != c.want {
			t.Errorf("%s: %q, want %q\n%s", c.name, got, c.want, r)
		}
	}
	// The findings on cac:Signature give its path.
	r := ubltr.VerifySignature(other, opts(func(o *ubltr.VerifyOptions) { o.OCSP = good(otherCert, at) }))
	if len(r.Findings) != 1 || r.Findings[0].Path != "/Invoice/cac:Signature" || r.Findings[0].Line == 0 ||
		!strings.Contains(r.Findings[0].Message, "names the signer 1234567803, but the serial number of the subject of the signing certificate is 1111111111") {
		t.Errorf("TR-SIG-05 = %+v", r.Findings)
	}
}

func TestSignatureRulesCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range ubltr.SignatureRules {
		if seen[r.ID] || r.Description == "" || !strings.HasPrefix(r.ID, "TR-SIG-") {
			t.Errorf("rule %+v", r)
		}
		seen[r.ID] = true
	}
	for i := 1; i <= 11; i++ {
		if id := fmt.Sprintf("TR-SIG-%02d", i); !seen[id] {
			t.Errorf("rule %s not in SignatureRules", id)
		}
	}
	if len(seen) != 11 {
		t.Errorf("%d rules in SignatureRules, want 11", len(seen))
	}
}
