package ubltr_test

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/internal/sigtest"
	"github.com/ritoon/zerechnung/ubltr"
	"github.com/ritoon/zerechnung/validate"
)

// The interoperability of the financial electronic seal is checked by
// conformance/signature.sh, in the Conformité workflow, as for packages
// fatturapa and facturae:
//
//  1. TestWriteInteropFiles, with FX_SIG_OUT, writes a test PKI and the
//     invoices that Sign seals;
//  2. xmlsec1 (xmlsec1 --verify) and EU DSS verify them, DSS as XAdES-BES
//     or XAdES Baseline B, and both seal the same invoice with the same
//     keys, in its first UBL extension;
//  3. TestForeignSignatures, with FX_SIG_FOREIGN, verifies the invoices
//     those tools sealed, and reports what the UBL-TR schematron of the
//     GİB says of their signatures.
//
// Without the variables, both tests check their own setup and return.

// interopSigners are the keys of the interoperability files.
var interopSigners = []struct {
	name string
	pss  bool
	ec   bool
}{
	{name: "rsa"},
	{name: "pss", pss: true},
	{name: "ec", ec: true},
}

// TestWriteInteropFiles writes in the directory named by FX_SIG_OUT the
// root and intermediate certificates (root.pem, intermediate.pem), the
// certificates of financial seal and their PKCS#8 keys (signer-rsa.pem,
// signer-rsa.key, signer-ec.pem, signer-ec.key), the invoice sealed
// (ticari.xml), and the invoice sealed by Sign with each key
// (ubltr-<key>.xml). The subject of the certificates bears the VKN of the
// seller as serial number, as a certificate of financial seal does.
func TestWriteInteropFiles(t *testing.T) {
	out := os.Getenv("FX_SIG_OUT")
	doc := read(t, commercial)
	p := sigtest.New(t)
	files := map[string][]byte{
		"ticari.xml":       doc,
		"root.pem":         pemCert(p.Root),
		"intermediate.pem": pemCert(p.Intermediate),
	}
	for _, s := range interopSigners {
		// The tools check the certificates against the current time.
		now := time.Now()
		o := sigtest.LeafOptions{CommonName: "Örnek Yazılım A.Ş.", SerialNumber: sellers[commercial], KeyUsage: x509.KeyUsageDigitalSignature,
			NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0)}
		if s.ec {
			o.Key = sigtest.ECKey(t)
		}
		cert, key := p.Leaf(t, o)
		if !s.pss {
			keyDER, err := x509.MarshalPKCS8PrivateKey(key)
			if err != nil {
				t.Fatal(err)
			}
			files["signer-"+s.name+".pem"] = pemCert(cert)
			files["signer-"+s.name+".key"] = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
		}
		chain := []*x509.Certificate{cert, p.Intermediate}
		signed := sign(t, doc, &ubltr.SignOptions{Signer: key, Chain: chain, PSS: s.pss})
		if r := ubltr.VerifySignature(signed, &ubltr.VerifyOptions{Roots: p.Roots}); ruleList(r) != ubltr.RuleRevocationUnknown {
			t.Errorf("%s: VerifySignature: %v", s.name, r.Findings)
		}
		files["ubltr-"+s.name+".xml"] = signed
	}
	if out == "" {
		return
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("wrote %d files in %s", len(files), out)
}

func pemCert(c *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
}

// foreignExpect lists, by prefix of the file name, the rules that an
// invoice sealed by another tool is expected to raise: those of
// VerifySignature, besides TR-SIG-10 (no revocation data), and those of
// the UBL-TR schematron of the GİB that validate.XML applies. Every file
// of FX_SIG_FOREIGN must match a prefix.
//
// The schematron admits one transform per reference of the signature
// (TransformCountCheck), while the tools often follow the
// enveloped-signature transform, or its XPath forms, with a
// canonicalization transform, which changes nothing to what is signed:
// VerifySignature accepts both, as XML Signature does, and leaves the
// count to the schematron. The schematron
// also requires xades:SigningCertificate (XAdES 1.3.2) where EN 319 132-1
// writes xades:SigningCertificateV2 (XadesSignatureCheckForInvoice).
var foreignExpect = []struct {
	prefix     string
	rules      []string
	schematron []string
}{
	// xmlsec1 --sign on a template with the XAdES-BES properties that the
	// GİB requires and the enveloped-signature transform alone, as Sign
	// writes them.
	{"xmlsec1-bes-", nil, nil},
	// The same, the enveloped-signature transform followed by the
	// exclusive canonicalization.
	{"xmlsec1-c14n-", nil, []string{"TransformCountCheck"}},
	// xmlsec1 --sign: a plain XML signature, without XAdES properties.
	{"xmlsec1-plain-", []string{ubltr.RuleSignedProperties, ubltr.RuleSignedProperties}, []string{"XadesSignatureCheckForInvoice"}},
	// EU DSS, XAdES Baseline B in XAdES 1.3.2 (xades:SigningCertificate),
	// with the enveloped-signature transform alone. DSS cannot give the
	// ds:Signature element the Id that cac:Signature refers to.
	{"dss-ubltr-", []string{ubltr.RuleSignatureReference}, nil},
	// EU DSS, XAdES Baseline B as it signs by default (EN 319 132-1:
	// xades:SigningCertificateV2; an XPath Filter 2.0 transform that
	// subtracts the signature, followed by the exclusive
	// canonicalization).
	{"dss-en319132-", []string{ubltr.RuleSignatureReference}, []string{"TransformCountCheck", "XadesSignatureCheckForInvoice"}},
}

// TestForeignSignatures verifies the invoices that other tools sealed, in
// the directory named by FX_SIG_FOREIGN (see conformance/signature.sh):
// each one must hold the invoice of ticari.xml of the same directory, and
// VerifySignature, with root.pem as the trusted root, and the UBL-TR
// schematron must raise the expected rules.
func TestForeignSignatures(t *testing.T) {
	dir := os.Getenv("FX_SIG_FOREIGN")
	if dir == "" {
		return
	}
	doc, err := os.ReadFile(filepath.Join(dir, "ticari.xml"))
	if err != nil {
		t.Fatal(err)
	}
	rootPEM, err := os.ReadFile(filepath.Join(dir, "root.pem"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(rootPEM) {
		t.Fatal("root.pem holds no certificate")
	}
	// Some tools write the signing certificate only: the intermediate
	// authority is given apart, as a verifier would get it.
	var intermediates []*x509.Certificate
	if interPEM, err := os.ReadFile(filepath.Join(dir, "intermediate.pem")); err == nil {
		if b, _ := pem.Decode(interPEM); b != nil {
			c, err := x509.ParseCertificate(b.Bytes)
			if err != nil {
				t.Fatal(err)
			}
			intermediates = append(intermediates, c)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if name == "ticari.xml" || strings.HasSuffix(name, ".pem") {
			continue
		}
		n++
		t.Run(name, func(t *testing.T) {
			found := false
			var want, wantSchematron []string
			for _, f := range foreignExpect {
				if strings.HasPrefix(name, f.prefix) {
					want, wantSchematron, found = f.rules, f.schematron, true
					break
				}
			}
			if !found {
				t.Fatalf("no expectation for %s", name)
			}
			file, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			sig, err := ubltr.ReadSignature(file)
			if err != nil {
				t.Fatalf("ReadSignature: %v", err)
			}
			// The tools write the document again: compare the invoices.
			if !sameInvoice(t, file, doc) {
				t.Errorf("the signed file does not hold the invoice of ticari.xml")
			}
			r := ubltr.VerifySignature(file, &ubltr.VerifyOptions{Roots: roots, Intermediates: intermediates})
			var rules []string
			for _, f := range r.Findings {
				if f.Rule != ubltr.RuleRevocationUnknown {
					rules = append(rules, f.Rule)
				}
			}
			sort.Strings(rules)
			if strings.Join(rules, " ") != strings.Join(want, " ") {
				t.Errorf("VerifySignature: rules %v, want %v:\n%s", rules, want, r)
			}
			// The schematron, without the checks of the signature that
			// validate.XML makes as VerifySignature does; a rule is raised
			// once per failed assertion.
			var schematron []string
			vr := validate.XML(file, &validate.Options{Trust: validate.TrustOptions{Roots: roots, Intermediates: intermediates}})
			for _, f := range vr.Findings {
				if f.Source != validate.SourceTRSeal && f.Rule != "UBLTR-02" {
					schematron = append(schematron, f.Rule)
				}
			}
			sort.Strings(schematron)
			schematron = slices.Compact(schematron)
			if strings.Join(schematron, " ") != strings.Join(wantSchematron, " ") {
				t.Errorf("validate.XML: rules %v, want %v:\n%v", schematron, wantSchematron, vr.Findings)
			}
			t.Logf("%s, Id %q, %s, schematron %v", sig.Certificate.Subject, sig.ID, sig.SigningCertificate, schematron)
		})
	}
	if n == 0 {
		t.Fatal("no signed file in FX_SIG_FOREIGN")
	}
	t.Logf("verified %d files signed by other tools", n)
}

// sameInvoice reports whether two UBL-TR documents hold the same invoice,
// leaving out the UBL extensions, which hold the signature.
func sameInvoice(t *testing.T, a, b []byte) bool {
	t.Helper()
	ia, err := ubltr.Parse(a)
	if err != nil {
		t.Errorf("signed file: %v", err)
		return false
	}
	ib, err := ubltr.Parse(b)
	if err != nil {
		t.Errorf("ticari.xml: %v", err)
		return false
	}
	ia.Extensions, ib.Extensions = nil, nil
	ja, _ := json.Marshal(ia)
	jb, _ := json.Marshal(ib)
	return bytes.Equal(ja, jb)
}
