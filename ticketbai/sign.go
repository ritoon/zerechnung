package ticketbai

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ritoon/zerechnung/internal/sigalg"
	"github.com/ritoon/zerechnung/internal/xmldsig"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// SignOptions configure Sign.
type SignOptions struct {
	// Territory is the territory of the issuer, whose signature policy the
	// signature identifies.
	Territory Territory
	// Signer is the signing or sealing key: that of the certificate of the
	// device, of the issuer, of its representative, or the seal of the
	// entity. It may stay in the device that holds it (smart card, HSM,
	// remote signing service): only a digest is signed.
	Signer crypto.Signer
	// Chain is the signing certificate first, followed by the certificates
	// that lead to the root of its certification authority. They are all
	// written in ds:KeyInfo, which the signature covers.
	Chain []*x509.Certificate
	// SigningTime is written in xades:SigningTime; time.Now() when zero.
	SigningTime time.Time
	// Hash is the digest algorithm of the references and of the signature:
	// SHA-256 when zero, SHA-384 or SHA-512 otherwise.
	Hash crypto.Hash
	// PSS signs with RSA-PSS instead of RSA PKCS#1 v1.5 (RSA keys only).
	PSS bool
	// Role, when set, is written in xades:SignerRole/ClaimedRoles: the
	// policies name the issuer (emisor, Supplier), the recipient (receptor,
	// Customer) and a third party (tercero, Thirdparty).
	Role string
}

// Sign signs a TicketBAI file, as Marshal writes it, in XAdES-EPES,
// enveloped, as the signature policies of the three territories require:
// the ds:Signature becomes the last child of the root element, where the
// schemas place it, and its references cover the whole document (URI=""
// with the enveloped-signature transform), the xades:SignedProperties and
// the ds:KeyInfo that holds the certificate chain. The signed properties
// are xades:SigningTime, xades:SigningCertificate (digest, issuer and
// serial number of the signing certificate, as in the examples of Álava
// and Gipuzkoa), xades:SignaturePolicyIdentifier (the Policy of the
// territory with its SHA-256 digest), xades:DataObjectFormat and, when a
// role is given, xades:SignerRole. The XAdES namespace is that of version
// 1.3.2, the canonicalization Canonical XML 1.0.
//
// For Araba, whose policy admits RSA keys of more than 1024 bits only,
// another key is refused; Bizkaia and Gipuzkoa admit the algorithms of
// ETSI TS 119 312, RSA and ECDSA. The document must be UTF-8 and not signed
// yet. Any later change to the signed document, including writing it again
// with Marshal or indenting it, breaks the signature. Parse then reads the
// value of the signature, of which the identifier of the invoice and the
// link of the next invoice are made.
func Sign(doc []byte, opts *SignOptions) ([]byte, error) {
	if opts == nil {
		return nil, errors.New("ticketbai: no signing options")
	}
	t := opts.Territory
	if !t.valid() {
		return nil, fmt.Errorf("ticketbai: %v is not a territory: Araba, Bizkaia or Gipuzkoa", t)
	}
	root, err := xmltree.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("ticketbai: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	switch opts.Hash {
	case 0, crypto.SHA256, crypto.SHA384, crypto.SHA512:
	default:
		return nil, fmt.Errorf("ticketbai: digest algorithm %v: SHA-256, SHA-384 or SHA-512", opts.Hash)
	}
	if opts.Signer != nil {
		if err := checkKey(t, opts.Signer.Public()); err != nil {
			return nil, err
		}
	}
	when := opts.SigningTime
	if when.IsZero() {
		when = time.Now()
	}
	p := t.Policy()
	digest, _ := base64.StdEncoding.DecodeString(p.Digest)
	var roles []string
	if opts.Role != "" {
		roles = []string{opts.Role}
	}
	out, err := xmldsig.SignEnveloped(doc, &xmldsig.SignOptions{
		Signer:               opts.Signer,
		Chain:                opts.Chain,
		Hash:                 opts.Hash,
		PSS:                  opts.PSS,
		SigningTime:          when,
		Policy:               &xmldsig.Policy{Identifier: p.Identifier, Hash: crypto.SHA256, Digest: digest},
		SigningCertificateV1: true,
		SignKeyInfo:          true,
		ClaimedRoles:         roles,
	})
	if err != nil {
		return nil, fmt.Errorf("ticketbai: %w", err)
	}
	return out, nil
}

// checkRoot checks that root is that of a TicketBAI file.
func checkRoot(root *xmltree.Node) error {
	if root.Space == NamespaceInvoice && root.Name == "TicketBai" || root.Space == NamespaceCancellation && root.Name == "AnulaTicketBai" {
		return nil
	}
	return fmt.Errorf("%w: the root element is %s in namespace %q", ErrNotTicketBAI, root.Name, root.Space)
}

// checkKey checks that the policy of t admits the public key pub.
func checkKey(t Territory, pub crypto.PublicKey) error {
	ter := &territories[t]
	if !ter.rsaOnly {
		return nil
	}
	k, ok := pub.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("ticketbai: the signature policy of %v admits RSA keys only", t)
	}
	if bits := k.N.BitLen(); bits < ter.minBits {
		return fmt.Errorf("ticketbai: an RSA key of %d bits: the signature policy of %v requires more than %d", bits, t, ter.minBits-1)
	}
	return nil
}

// Signature describes the signature of a TicketBAI file.
type Signature struct {
	// Value is the value of the signature (ds:SignatureValue), its white
	// space removed, as Parse reads it.
	Value string
	// Certificate is the signing certificate.
	Certificate *x509.Certificate
	// Certificates are the other certificates that ds:KeyInfo holds, to
	// build the chain.
	Certificates []*x509.Certificate
	// Algorithm is the signature algorithm, such as "RSA PKCS#1 v1.5 with
	// SHA-256".
	Algorithm string
	// SigningTime is the signed xades:SigningTime, zero when the signature
	// has none.
	SigningTime time.Time
	// SigningCertificate is the signed property that names the signing
	// certificate: "SigningCertificate", "SigningCertificateV2", or "" when
	// there is none.
	SigningCertificate string
	// Policy is the signed signature policy, with the digest of its
	// document in base64; PolicyHash is the algorithm of that digest. They
	// are zero when the signature identifies no policy.
	Policy     Policy
	PolicyHash crypto.Hash
	// Territory is the territory whose policy identifier the signature
	// holds, zero when it holds none of them.
	Territory Territory
	// Roles are the signed roles of the signer (xades:SignerRole).
	Roles []string

	alg sigalg.Algorithm
	key crypto.PublicKey
}

// ErrNotSigned is the error of ReadSignature for a file without signature.
var ErrNotSigned = errors.New("ticketbai: the file is not signed")

// ReadSignature checks the signature of a signed TicketBAI file and
// describes it: the root element must be TicketBai or AnulaTicketBai, the
// signature a ds:Signature child of it and the only one of the document,
// covering the whole document, and its digests, its signature value and
// its signed reference to the signing certificate must verify. SHA-1 is
// refused, but for the digest of the certificate. It does not check the
// policy nor the signing time (Signature.Check does), nor trust in the
// certificate and its revocation, which are the caller's: the certificates
// of the territories' lists of trusted authorities. A file without
// signature gives ErrNotSigned.
//
// The signature may come from another tool: the canonicalizations of XML
// Signature, the enveloped-signature transform or its XPath forms, such
// as the examples of Gipuzkoa use them, XAdES 1.3.2 or 1.2.2 are accepted.
func ReadSignature(doc []byte) (*Signature, error) {
	root, err := xmltree.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("ticketbai: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	res, err := xmldsig.Verify(doc)
	if errors.Is(err, xmldsig.ErrNotSigned) {
		return nil, ErrNotSigned
	}
	if err != nil {
		return nil, fmt.Errorf("ticketbai: %w", err)
	}
	s := &Signature{
		Certificate:        res.Certificate,
		Algorithm:          res.Algorithm.String(),
		SigningTime:        res.SigningTime,
		SigningCertificate: res.SigningCertificate,
		Roles:              res.ClaimedRoles,
		alg:                res.Algorithm,
		key:                res.Certificate.PublicKey,
	}
	for _, c := range res.Certificates {
		if c != res.Certificate {
			s.Certificates = append(s.Certificates, c)
		}
	}
	for _, c := range root.Children {
		if c.Space == namespaceSignature && c.Name == "Signature" {
			var r reader
			s.Value = r.signature(c)
			break
		}
	}
	if p := res.Policy; p != nil {
		s.Policy = Policy{Identifier: p.Identifier, Digest: base64.StdEncoding.EncodeToString(p.Digest)}
		s.PolicyHash = p.Hash
		for t := Araba; t <= Gipuzkoa; t++ {
			if territories[t].policy.Identifier == p.Identifier {
				s.Territory = t
			}
		}
	}
	return s, nil
}

// Check reports what the signature policy of territory t does not admit
// in s, as a *FieldError each, joined: a missing xades:SigningTime or
// xades:SigningCertificate, a missing policy or one with another
// identifier, a digest of the policy that is not one of the SHA-256
// digests of its document, and, for Araba, a key that is not RSA of more
// than 1024 bits.
func (s *Signature) Check(t Territory) error {
	var c checker
	if !t.valid() {
		c.fail("", "%v is not a territory: Araba, Bizkaia or Gipuzkoa", t)
		return errors.Join(c.errs...)
	}
	if s.SigningTime.IsZero() {
		c.fail("xades:SigningTime", "missing: the policies require the signing time")
	}
	if s.SigningCertificate == "" {
		c.fail("xades:SigningCertificate", "missing: the policies require a signed reference to the signing certificate")
	}
	ter := &territories[t]
	switch {
	case s.Policy.Identifier == "":
		c.fail("xades:SignaturePolicyIdentifier", "missing: the signature identifies the policy of %v, %s", t, ter.policy.Identifier)
	case s.Policy.Identifier != ter.policy.Identifier:
		c.fail("xades:SignaturePolicyIdentifier", "%q is not the identifier of the policy of %v, %s", s.Policy.Identifier, t, ter.policy.Identifier)
	case s.PolicyHash != crypto.SHA256:
		c.fail("xades:SignaturePolicyIdentifier", "the digest of the policy is computed with %v, not SHA-256", s.PolicyHash)
	case s.Policy.Digest != ter.policy.Digest && !slices.Contains(ter.otherDigests, s.Policy.Digest):
		c.fail("xades:SignaturePolicyIdentifier", "%s is not the SHA-256 digest of the policy of %v, %s", s.Policy.Digest, t, ter.policy.Digest)
	}
	if ter.rsaOnly && s.key != nil {
		if err := checkKey(t, s.key); err != nil {
			c.fail("ds:SignatureMethod", "%s", err.Error()[len("ticketbai: "):])
		} else if s.alg.Scheme != sigalg.PKCS1v15 && s.alg.Scheme != sigalg.PSS {
			c.fail("ds:SignatureMethod", "%s: the signature policy of %v admits RSA only", s.Algorithm, t)
		}
	}
	return errors.Join(c.errs...)
}
