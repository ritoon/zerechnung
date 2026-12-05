package xmldsig

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ritoon/zerechnung/internal/sigalg"
	"github.com/ritoon/zerechnung/internal/xmlenc"
)

// SignOptions configure SignEnveloped.
type SignOptions struct {
	// Signer holds the private key; only a digest is signed, so the key may
	// stay in a smart card, an HSM or a remote signing service.
	Signer crypto.Signer
	// Chain is the signing certificate followed by the certificates that
	// lead to a trusted root, all written in ds:KeyInfo.
	Chain []*x509.Certificate
	// Hash is the digest algorithm; SHA-256 when zero.
	Hash crypto.Hash
	// PSS signs with RSA-PSS instead of RSA PKCS#1 v1.5 (RSA keys only).
	PSS bool
	// SigningTime is written in xades:SigningTime, in UTC to the second.
	SigningTime time.Time
	// MimeType is the media type of the signed document, written in
	// xades:DataObjectFormat; "text/xml" when empty.
	MimeType string
	// Policy, when set, is written in xades:SignaturePolicyIdentifier
	// (XAdES-EPES).
	Policy *Policy
	// SigningCertificateV1 writes xades:SigningCertificate (XAdES 1.3.2,
	// with the issuer and the serial number of the certificate) instead of
	// xades:SigningCertificateV2, as the signature policy of Facturae names
	// it. The signature is then no longer XAdES Baseline B.
	SigningCertificateV1 bool
	// SignKeyInfo adds a reference to ds:KeyInfo, so that the certificates
	// it holds are signed too, as the signature policy of Facturae requires.
	SignKeyInfo bool
	// ClaimedRoles, when set, are written in xades:SignerRole.
	ClaimedRoles []string
	// Description, when set, describes the signed document in
	// xades:DataObjectFormat.
	Description string
	// ID is the Id of the ds:Signature element, from which the Id of its
	// signed properties and other elements derive (ID-signedprops…); a
	// random identifier when empty. No element of the document may bear it
	// already.
	ID string
	// Parent designates the element that receives the signature as its
	// last child, by the names of the elements that lead to it from the
	// root element, the first element of each name being followed; the
	// root element when empty. The element must have an end tag, and no
	// signature.
	Parent []Name
	// ImplicitC14N writes no canonicalization transform: the reference to
	// the document has the enveloped-signature transform only, and the
	// other references none. They are digested in Canonical XML 1.0, the
	// canonicalization that XML Signature applies by default to a node set
	// (§4.4.3.2), as when the transform is written: the UBL-TR schematron
	// admits one transform per reference.
	ImplicitC14N bool
}

// SignEnveloped returns doc with an enveloped XAdES Baseline B signature
// appended as the last child of its root element, or of the element that
// o.Parent designates. doc must be UTF-8 and must not already hold a
// signature there.
func SignEnveloped(doc []byte, o *SignOptions) ([]byte, error) {
	if o == nil || o.Signer == nil {
		return nil, errors.New("xmldsig: no signer")
	}
	if len(o.Chain) == 0 {
		return nil, errors.New("xmldsig: no signing certificate")
	}
	if o.SigningTime.IsZero() {
		return nil, errors.New("xmldsig: no signing time")
	}
	cert := o.Chain[0]
	if pub, ok := cert.PublicKey.(interface{ Equal(crypto.PublicKey) bool }); !ok || !pub.Equal(o.Signer.Public()) {
		return nil, errors.New("xmldsig: the signing certificate does not match the key of the signer")
	}
	alg, err := sigalg.For(cert.PublicKey, o.Hash, o.PSS)
	if err != nil {
		return nil, fmt.Errorf("xmldsig: %w", err)
	}
	d, err := parse(doc)
	if err != nil {
		return nil, err
	}
	if len(d.root.elems(NSDS, "Signature")) > 0 {
		return nil, errors.New("xmldsig: the document is already signed")
	}
	parent, where := d.root, "the root element"
	if len(o.Parent) > 0 {
		where = o.Parent[len(o.Parent)-1].Local
		for _, name := range o.Parent {
			es := parent.elems(name.Space, name.Local)
			if len(es) == 0 {
				return nil, fmt.Errorf("xmldsig: the document has no element %s", where)
			}
			parent = es[0]
		}
		if len(parent.elems(NSDS, "Signature")) > 0 {
			return nil, errors.New("xmldsig: the document is already signed")
		}
	}
	end := parent.end
	if parent == d.root {
		end = d.rootEnd
	}
	if end < 0 || end+2 > len(doc) || doc[end] != '<' || doc[end+1] != '/' {
		return nil, fmt.Errorf("xmldsig: %s has no end tag", where)
	}
	whole, err := canonicalize(d, nil, nil, c14nMethod{}, false)
	if err != nil {
		return nil, err
	}

	id := o.ID
	if id != "" && !validID(id) {
		return nil, fmt.Errorf("xmldsig: %q is not an identifier of letters, digits, '.', '-' and '_' that starts with a letter or '_'", id)
	}
	if id == "" {
		var rnd [8]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return nil, err
		}
		id = "xmldsig-" + hex.EncodeToString(rnd[:])
	}
	for _, suffix := range []string{"", "-ref0", "-signedprops", "-keyinfo", "-sigvalue"} {
		if len(findByID(d.root, id+suffix)) > 0 {
			return nil, fmt.Errorf("xmldsig: an element of the document already bears the Id %q", id+suffix)
		}
	}
	t := &template{
		id:       id,
		implicit: o.ImplicitC14N,
		alg:      alg,
		docHash:  sigalg.Digest(alg.Hash, whole),
		chain:    o.Chain,
		time:     o.SigningTime.UTC().Truncate(time.Second),
		mimeType: o.MimeType,
		policy:   o.Policy,
		v1:       o.SigningCertificateV1,
		keyInfo:  o.SignKeyInfo,
		roles:    o.ClaimedRoles,
		descr:    o.Description,
	}
	if t.mimeType == "" {
		t.mimeType = "text/xml"
	}
	insert := func(sig []byte) []byte {
		out := make([]byte, 0, len(doc)+len(sig))
		out = append(out, doc[:end]...)
		out = append(out, sig...)
		return append(out, doc[end:]...)
	}

	// The digests of the signed properties and of the key information,
	// canonicalized in their context.
	spDoc, err := parse(insert(t.signature()))
	if err != nil {
		return nil, err
	}
	digestOf := func(id string) ([]byte, error) {
		e := findByID(spDoc.root, id)
		if len(e) != 1 {
			return nil, fmt.Errorf("xmldsig: element %s not found", id)
		}
		c, err := canonicalize(spDoc, e[0], nil, c14nMethod{}, false)
		if err != nil {
			return nil, err
		}
		return sigalg.Digest(alg.Hash, c), nil
	}
	if t.propsHash, err = digestOf(t.id + "-signedprops"); err != nil {
		return nil, err
	}
	if t.keyInfo {
		if t.keyInfoHash, err = digestOf(t.id + "-keyinfo"); err != nil {
			return nil, err
		}
	}

	// The signature of the canonicalized SignedInfo.
	siDoc, err := parse(insert(t.signature()))
	if err != nil {
		return nil, err
	}
	si := findByID(siDoc.root, t.id)[0].elem(NSDS, "SignedInfo")
	siC14N, err := canonicalize(siDoc, si, nil, c14nMethod{}, true)
	if err != nil {
		return nil, err
	}
	sig, err := sigalg.Sign(o.Signer, alg, sigalg.Digest(alg.Hash, siC14N))
	if err != nil {
		return nil, fmt.Errorf("xmldsig: signing: %w", err)
	}
	if alg.Scheme == sigalg.ECDSA {
		if sig, err = sigalg.ECDSARaw(sig, sigalg.ECDSASize(cert.PublicKey.(*ecdsa.PublicKey))); err != nil {
			return nil, err
		}
	}
	t.value = sig
	return insert(t.signature()), nil
}

// template writes the ds:Signature element.
type template struct {
	id          string
	alg         sigalg.Algorithm
	docHash     []byte
	propsHash   []byte
	keyInfoHash []byte
	value       []byte
	chain       []*x509.Certificate
	time        time.Time
	mimeType    string
	policy      *Policy
	v1          bool     // xades:SigningCertificate instead of SigningCertificateV2
	keyInfo     bool     // sign ds:KeyInfo
	roles       []string // xades:ClaimedRole
	descr       string   // xades:Description of DataObjectFormat
	implicit    bool     // no canonicalization transform
}

func (t *template) signature() []byte {
	b64 := base64.StdEncoding.EncodeToString
	dm := `<ds:DigestMethod Algorithm="` + digestURI(t.alg.Hash) + `"/>`
	var b []byte
	b = append(b, `<ds:Signature xmlns:ds="`+NSDS+`" Id="`+t.id+`">`...)
	b = append(b, `<ds:SignedInfo>`...)
	b = append(b, `<ds:CanonicalizationMethod Algorithm="`+C14N10+`"/>`...)
	b = append(b, `<ds:SignatureMethod Algorithm="`+signatureURI(t.alg)+`"/>`...)
	c14n := `<ds:Transforms><ds:Transform Algorithm="` + C14N10 + `"/></ds:Transforms>`
	docTransforms := `<ds:Transforms><ds:Transform Algorithm="` + TransformEnveloped + `"/><ds:Transform Algorithm="` + C14N10 + `"/></ds:Transforms>`
	if t.implicit {
		c14n = ""
		docTransforms = `<ds:Transforms><ds:Transform Algorithm="` + TransformEnveloped + `"/></ds:Transforms>`
	}
	b = append(b, `<ds:Reference Id="`+t.id+`-ref0" URI="">`...)
	b = append(b, docTransforms...)
	b = append(b, dm+`<ds:DigestValue>`+b64(t.docHash)+`</ds:DigestValue></ds:Reference>`...)
	b = append(b, `<ds:Reference Type="`+TypeSignedProperties+`" URI="#`+t.id+`-signedprops">`...)
	b = append(b, c14n...)
	b = append(b, dm+`<ds:DigestValue>`+b64(t.propsHash)+`</ds:DigestValue></ds:Reference>`...)
	keyInfo := `<ds:KeyInfo>`
	if t.keyInfo {
		keyInfo = `<ds:KeyInfo Id="` + t.id + `-keyinfo">`
		b = append(b, `<ds:Reference URI="#`+t.id+`-keyinfo">`...)
		b = append(b, c14n...)
		b = append(b, dm+`<ds:DigestValue>`+b64(t.keyInfoHash)+`</ds:DigestValue></ds:Reference>`...)
	}
	b = append(b, `</ds:SignedInfo>`...)
	b = append(b, `<ds:SignatureValue Id="`+t.id+`-sigvalue">`+b64(t.value)+`</ds:SignatureValue>`...)
	b = append(b, keyInfo+`<ds:X509Data>`...)
	for _, c := range t.chain {
		b = append(b, `<ds:X509Certificate>`+b64(c.Raw)+`</ds:X509Certificate>`...)
	}
	b = append(b, `</ds:X509Data></ds:KeyInfo>`...)
	b = append(b, `<ds:Object><xades:QualifyingProperties xmlns:xades="`+NSXAdES+`" Target="#`+t.id+`">`...)
	b = append(b, `<xades:SignedProperties Id="`+t.id+`-signedprops"><xades:SignedSignatureProperties>`...)
	b = append(b, `<xades:SigningTime>`+t.time.Format("2006-01-02T15:04:05Z")+`</xades:SigningTime>`...)
	sc := "SigningCertificateV2"
	if t.v1 {
		sc = "SigningCertificate"
	}
	b = append(b, `<xades:`+sc+`><xades:Cert><xades:CertDigest>`...)
	b = append(b, dm+`<ds:DigestValue>`+b64(sigalg.Digest(t.alg.Hash, t.chain[0].Raw))+`</ds:DigestValue></xades:CertDigest>`...)
	if t.v1 {
		b = append(b, `<xades:IssuerSerial><ds:X509IssuerName>`...)
		b = xmlenc.AppendEscaped(b, t.chain[0].Issuer.String(), false)
		b = append(b, `</ds:X509IssuerName><ds:X509SerialNumber>`+t.chain[0].SerialNumber.String()+`</ds:X509SerialNumber></xades:IssuerSerial>`...)
	}
	b = append(b, `</xades:Cert></xades:`+sc+`>`...)
	if p := t.policy; p != nil {
		b = append(b, `<xades:SignaturePolicyIdentifier><xades:SignaturePolicyId><xades:SigPolicyId><xades:Identifier>`...)
		b = xmlenc.AppendEscaped(b, p.Identifier, false)
		b = append(b, `</xades:Identifier>`...)
		if p.Description != "" {
			b = append(b, `<xades:Description>`...)
			b = xmlenc.AppendEscaped(b, p.Description, false)
			b = append(b, `</xades:Description>`...)
		}
		b = append(b, `</xades:SigPolicyId><xades:SigPolicyHash><ds:DigestMethod Algorithm="`+digestURI(p.Hash)+`"/>`...)
		b = append(b, `<ds:DigestValue>`+b64(p.Digest)+`</ds:DigestValue></xades:SigPolicyHash>`...)
		b = append(b, `</xades:SignaturePolicyId></xades:SignaturePolicyIdentifier>`...)
	}
	if len(t.roles) > 0 {
		b = append(b, `<xades:SignerRole><xades:ClaimedRoles>`...)
		for _, r := range t.roles {
			b = append(b, `<xades:ClaimedRole>`...)
			b = xmlenc.AppendEscaped(b, r, false)
			b = append(b, `</xades:ClaimedRole>`...)
		}
		b = append(b, `</xades:ClaimedRoles></xades:SignerRole>`...)
	}
	b = append(b, `</xades:SignedSignatureProperties><xades:SignedDataObjectProperties>`...)
	b = append(b, `<xades:DataObjectFormat ObjectReference="#`+t.id+`-ref0">`...)
	if t.descr != "" {
		b = append(b, `<xades:Description>`...)
		b = xmlenc.AppendEscaped(b, t.descr, false)
		b = append(b, `</xades:Description>`...)
	}
	b = append(b, `<xades:MimeType>`...)
	b = xmlenc.AppendEscaped(b, t.mimeType, false)
	b = append(b, `</xades:MimeType></xades:DataObjectFormat>`...)
	b = append(b, `</xades:SignedDataObjectProperties></xades:SignedProperties>`...)
	b = append(b, `</xades:QualifyingProperties></ds:Object></ds:Signature>`...)
	return b
}

// validID reports whether id is an XML name without colon (an NCName) of
// ASCII letters, digits, '.', '-' and '_', which can be written in an Id
// attribute as it is.
func validID(id string) bool {
	for i, c := range []byte(id) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case i > 0 && (c >= '0' && c <= '9' || c == '.' || c == '-'):
		default:
			return false
		}
	}
	return id != ""
}

// findByID returns the elements of the subtree of n that bear an Id, ID or
// id attribute equal to id.
func findByID(n *node, id string) []*node {
	var out []*node
	n.walk(func(e *node) {
		for _, name := range [...]string{"Id", "ID", "id"} {
			if v, ok := e.attrValue(name); ok && v == id {
				out = append(out, e)
				return
			}
		}
	})
	return out
}
