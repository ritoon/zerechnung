package ubltr

import (
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ritoon/zerechnung/internal/xmldsig"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// SignOptions configure Sign.
type SignOptions struct {
	// Signer is the key of the financial electronic seal (mali mühür) of
	// the taxpayer, or of the qualified electronic signature (nitelikli
	// elektronik imza) of a natural person. It may stay in the device that
	// holds it (smart card, HSM, remote signing service): only a digest is
	// signed.
	Signer crypto.Signer
	// Chain is the signing certificate first, followed by the certificates
	// that lead to the root of its certification authority, all written in
	// ds:KeyInfo/ds:X509Data.
	Chain []*x509.Certificate
	// SigningTime is written in xades:SigningTime; time.Now() when zero.
	SigningTime time.Time
	// PSS signs with RSA-PSS instead of RSA PKCS#1 v1.5 (RSA keys only).
	PSS bool
}

// MaxFileSize bounds the length of the documents that Sign, ReadSignature
// and VerifySignature read.
const MaxFileSize = 64 << 20

// extensionContent is the path, from the root element, of the element that
// receives the XML signature of a UBL-TR invoice.
var extensionContent = []xmldsig.Name{
	{Space: nsEXT, Local: "UBLExtensions"},
	{Space: nsEXT, Local: "UBLExtension"},
	{Space: nsEXT, Local: "ExtensionContent"},
}

// Sign seals (or signs) a UBL-TR invoice in XAdES-BES, enveloped, as the
// GİB expects the e-Fatura and the e-Arşiv invoices and as its signed
// examples of the e-Fatura package are: the ds:Signature goes into the
// first UBL extension (ext:UBLExtensions/ext:UBLExtension/
// ext:ExtensionContent), which must be empty, and bears as Id the
// reference that cac:Signature gives in
// cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI (#Signature
// in the invoices that Marshal writes, the Id being then Signature). Its
// first reference covers the whole document (URI="") with the
// enveloped-signature transform as its only transform, the UBL-TR
// schematron admitting one transform per reference, the document being
// canonicalized in Canonical XML 1.0 as XML Signature does by default; the
// second covers the xades:SignedProperties: xades:SigningTime,
// xades:SigningCertificate (digest, issuer and serial number of the
// signing certificate, XAdES 1.3.2) and xades:DataObjectFormat. ds:KeyInfo
// holds the certificate chain. The digest algorithm is SHA-256, the
// signature algorithm RSA (PKCS#1 v1.5 or PSS) or ECDSA, never RSA-SHA1,
// which the schematron refuses.
//
// The document must be UTF-8 and not signed yet; an empty-element tag
// <ext:ExtensionContent/> is refused, as the signature has to go into its
// content. Any later change to the signed document, including writing it
// again with Marshal, breaks the signature.
func Sign(doc []byte, opts *SignOptions) ([]byte, error) {
	if opts == nil {
		return nil, errors.New("ubltr: no signing options")
	}
	if len(doc) > MaxFileSize {
		return nil, fmt.Errorf("ubltr: document larger than %d bytes", MaxFileSize)
	}
	root, err := xmltree.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("ubltr: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	content := root.Find("ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent")
	if content == nil || content.Space != nsEXT {
		return nil, errors.New("ubltr: the invoice has no UBL extension to receive the signature (ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent)")
	}
	if len(content.Children) > 0 {
		return nil, fmt.Errorf("ubltr: the first UBL extension already holds <%s>: the signature goes into an empty ext:ExtensionContent", content.Children[0].Name)
	}
	id := "Signature"
	if uri, ok := signatureReference(root); ok {
		if !strings.HasPrefix(uri, "#") {
			return nil, fmt.Errorf("ubltr: cac:Signature refers to the signature by %q, not by the Id of an element (#Id)", uri)
		}
		id = uri[1:]
	}
	t := opts.SigningTime
	if t.IsZero() {
		t = time.Now()
	}
	out, err := xmldsig.SignEnveloped(doc, &xmldsig.SignOptions{
		Signer:               opts.Signer,
		Chain:                opts.Chain,
		PSS:                  opts.PSS,
		SigningTime:          t,
		SigningCertificateV1: true,
		ID:                   id,
		Parent:               extensionContent,
		ImplicitC14N:         true,
	})
	if err != nil {
		return nil, fmt.Errorf("ubltr: %w", err)
	}
	return out, nil
}

// Signed reports whether the UBL-TR invoice whose root element is root
// holds an XML signature (ds:Signature) in the content of a UBL extension,
// where Sign puts it and ReadSignature looks for it.
func Signed(root *xmltree.Node) bool {
	if root == nil {
		return false
	}
	for _, exts := range root.Children {
		if exts.Name != "UBLExtensions" || exts.Space != nsEXT {
			continue
		}
		for _, ext := range exts.Children {
			for _, c := range ext.Children {
				if c.Name != "ExtensionContent" || c.Space != nsEXT {
					continue
				}
				for _, s := range c.Children {
					if s.Name == "Signature" && s.Space == xmldsig.NSDS {
						return true
					}
				}
			}
		}
	}
	return false
}

// signatureReference returns the reference to the XML signature that the
// first cac:Signature of the invoice gives
// (cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI), and
// whether it gives one.
func signatureReference(root *xmltree.Node) (string, bool) {
	for _, s := range signatures(root) {
		if u := s.Find("cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI"); u != nil {
			return strings.TrimSpace(u.Text), true
		}
	}
	return "", false
}

// signatures returns the cac:Signature elements of the invoice.
func signatures(root *xmltree.Node) []*xmltree.Node {
	var out []*xmltree.Node
	for _, c := range root.Children {
		if c.Name == "Signature" && c.Space == nsCAC {
			out = append(out, c)
		}
	}
	return out
}

// Signature describes the XML signature of a UBL-TR invoice: the financial
// electronic seal of a taxpayer, or the qualified electronic signature of
// a natural person.
type Signature struct {
	// ID is the Id of the ds:Signature element, to which cac:Signature
	// refers.
	ID string
	// Certificate is the signing certificate.
	Certificate *x509.Certificate
	// Certificates are the other certificates that ds:KeyInfo holds, to
	// build the chain.
	Certificates []*x509.Certificate
	// SigningTime is the signed xades:SigningTime, zero when the signature
	// has none.
	SigningTime time.Time
	// SigningCertificate is the signed property that names the signing
	// certificate: "SigningCertificate" (XAdES 1.3.2, which the GİB
	// requires), "SigningCertificateV2" (EN 319 132-1), or "" when there
	// is none.
	SigningCertificate string
	// SerialNumber is the serial number (serialNumber attribute) of the
	// subject of the signing certificate: the tax number (VKN, ten digits)
	// of the taxpayer in a certificate of financial seal, the identity
	// number (TCKN, eleven digits) of the signer in a qualified electronic
	// certificate.
	SerialNumber string
}

// ErrNotSigned is the error of ReadSignature for an invoice without XML
// signature.
var ErrNotSigned = errors.New("ubltr: the invoice is not signed")

// ReadSignature checks the XML signature of a signed UBL-TR invoice and
// describes it: the signature must be a ds:Signature in the content of a
// UBL extension (ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent)
// and the only one of the document, cover the whole document, and its
// digests, its signature value and its signed reference to the signing
// certificate must verify. SHA-1 is refused, but for the digest of the
// certificate. It does not check the signing time, the signer nor trust in
// the certificate: VerifySignature does. A document without signature
// gives ErrNotSigned.
//
// The signature may come from another tool: the canonicalizations of XML
// Signature, the enveloped-signature transform or its XPath forms, XAdES
// 1.3.2 or 1.2.2 are accepted.
func ReadSignature(doc []byte) (*Signature, error) {
	if len(doc) > MaxFileSize {
		return nil, fmt.Errorf("ubltr: document larger than %d bytes", MaxFileSize)
	}
	res, err := xmldsig.VerifyAt(doc, extensionContent...)
	if errors.Is(err, xmldsig.ErrNotSigned) {
		return nil, ErrNotSigned
	}
	if err != nil {
		return nil, fmt.Errorf("ubltr: %w", err)
	}
	s := &Signature{
		ID:                 res.ID,
		Certificate:        res.Certificate,
		SigningTime:        res.SigningTime,
		SigningCertificate: res.SigningCertificate,
		SerialNumber:       strings.TrimSpace(res.Certificate.Subject.SerialNumber),
	}
	for _, c := range res.Certificates {
		if c != res.Certificate {
			s.Certificates = append(s.Certificates, c)
		}
	}
	return s, nil
}
