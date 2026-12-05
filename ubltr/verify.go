package ubltr

import (
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ritoon/zerechnung/internal/esig"
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// Report is the result of VerifySignature: the same type as
// validate.Report.
type Report = rules.Report

// VerifyOptions configure VerifySignature. The zero value checks the
// signature itself and the validity of the certificate now, but neither its
// chain nor its revocation.
type VerifyOptions struct {
	// Roots are the trusted certification authorities: for the e-Fatura,
	// the root of Kamu SM, the certification authority of TÜBİTAK that
	// issues the certificates of financial seal, and those of the
	// providers of qualified electronic certificates. Nothing is
	// downloaded: without Roots, the chain is not checked (TR-SIG-09).
	Roots *x509.CertPool
	// Intermediates are certificates that may complete the chain, besides
	// those the signature carries.
	Intermediates []*x509.Certificate
	// At is the time the invoice was received: the certificate must be
	// valid then, and the signing time must not be later. time.Now() when
	// zero.
	At time.Time
	// CRLs and OCSP are revocation data obtained by the caller (CRLs
	// parsed by x509.ParseRevocationList, OCSP responses in DER). The
	// revocation is only checked against them.
	CRLs []*x509.RevocationList
	OCSP [][]byte
}

// Rules of VerifySignature: the requirements of the GİB on the XML
// signature of a UBL-TR invoice, as its schematron, its signed examples
// and its guides give them, and the checks of the certificate that its
// validation needs.
const (
	RuleNotSigned          = "TR-SIG-01" // the invoice is not signed
	RuleSignatureInvalid   = "TR-SIG-02" // the signature does not verify
	RuleSignedProperties   = "TR-SIG-03" // no signed signing time or signing certificate, or signing time later than the reception
	RuleSignatureReference = "TR-SIG-04" // cac:Signature does not refer to the ds:Signature
	RuleSignerID           = "TR-SIG-05" // VKN or TCKN of cac:Signature other than that of the certificate
	RuleCertInvalid        = "TR-SIG-06" // signing certificate expired, not valid yet, or not for signing
	RuleUntrustedCA        = "TR-SIG-07" // chain not valid or not to a trusted authority
	RuleCertRevoked        = "TR-SIG-08" // signing certificate revoked or suspended
	RuleTrustNotChecked    = "TR-SIG-09" // no trusted roots given
	RuleRevocationUnknown  = "TR-SIG-10" // no revocation data covers the certificate
	RuleNotUBLTR           = "TR-SIG-11" // the signed document is not a UBL-TR invoice
)

// SignatureRules lists the rules of VerifySignature.
var SignatureRules = []rules.RuleInfo{
	{ID: RuleNotSigned, Severity: rules.Error, Description: "The UBL-TR invoice has no XML signature in its UBL extension: an e-Fatura or an e-Arşiv invoice is sealed with the financial electronic seal (mali mühür) of the taxpayer or of its private integrator, or signed with a qualified electronic signature. The validate package leaves it to the schema, which requires an element in ext:ExtensionContent."},
	{ID: RuleSignatureInvalid, Severity: rules.Error, Description: "The XML signature is not valid: the document does not match what was signed, the signature is not a ds:Signature in the content of a UBL extension that covers the whole document, or it cannot be read or uses an algorithm that is not admitted (SHA-1)."},
	{ID: RuleSignedProperties, Severity: rules.Error, Description: "The signature is not the XAdES-BES signature that the GİB requires: it has no signed xades:SigningTime, or no signed xades:SigningCertificate (or SigningCertificateV2) that names the signing certificate, both of which the UBL-TR schematron requires too; or its signing time is later than the reception of the invoice."},
	{ID: RuleSignatureReference, Severity: rules.Warning, Description: "The reference of cac:Signature to the XML signature (cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI) is not #Id, the Id of the ds:Signature element, as in the signed examples of the GİB."},
	{ID: RuleSignerID, Severity: rules.Warning, Description: "No cac:Signature of the invoice gives in cbc:ID the serial number of the subject of the signing certificate: the tax number (VKN) of a certificate of financial seal, or the identity number (TCKN) of a qualified electronic certificate."},
	{ID: RuleCertInvalid, Severity: rules.Error, Description: "The signing certificate is not valid at the reception of the invoice: expired, not valid yet, or with a key usage that does not allow signing."},
	{ID: RuleUntrustedCA, Severity: rules.Error, Description: "The chain of the signing certificate is not valid, or does not lead to one of the trusted certification authorities."},
	{ID: RuleCertRevoked, Severity: rules.Error, Description: "The signing certificate is revoked or suspended, according to the CRLs and OCSP responses given."},
	{ID: RuleTrustNotChecked, Severity: rules.Warning, Description: "No trusted certification authority was given: the chain of the signing certificate is not checked (TR-SIG-07)."},
	{ID: RuleRevocationUnknown, Severity: rules.Info, Description: "No CRL or OCSP response given covers the signing certificate: its revocation is not checked (TR-SIG-08)."},
	{ID: RuleNotUBLTR, Severity: rules.Error, Description: "The signed document is not a UBL-TR invoice: a UBL 2.1 Invoice whose customization identifier is TR1.2."},
}

// VerifySignature checks the XML signature of a UBL-TR invoice and reports
// each problem under a TR-SIG rule (see SignatureRules): its integrity
// (TR-SIG-02, see ReadSignature), the signed properties of XAdES-BES
// (TR-SIG-03), the reference of cac:Signature to the signature (TR-SIG-04),
// the signer that cac:Signature names (TR-SIG-05), and the signing
// certificate at the reception of the invoice (validity TR-SIG-06, chain
// TR-SIG-07, revocation TR-SIG-08). What needs data this package does not
// fetch is reported as not checked: trust without VerifyOptions.Roots
// (TR-SIG-09), revocation without CRL or OCSP response (TR-SIG-10). An
// unsigned invoice is an error (TR-SIG-01).
func VerifySignature(doc []byte, opts *VerifyOptions) *Report {
	if opts == nil {
		opts = &VerifyOptions{}
	}
	at := opts.At
	if at.IsZero() {
		at = time.Now()
	}
	r := &Report{}
	add := func(n *xmltree.Node, rule string, sev rules.Severity, format string, args ...any) {
		f := rules.Finding{Rule: rule, Severity: sev, Source: rules.SourceTRSeal, Message: fmt.Sprintf(format, args...)}
		if n != nil {
			f.Path, f.Line = n.Path(), n.Line
		}
		r.Add(f)
	}

	sig, err := ReadSignature(doc)
	switch {
	case errors.Is(err, ErrNotSigned):
		add(nil, RuleNotSigned, rules.Error, "the invoice is not signed")
		return r
	case err != nil:
		add(nil, RuleSignatureInvalid, rules.Error, "%s", strings.TrimPrefix(err.Error(), "ubltr: "))
		return r
	}
	root, perr := xmltree.Parse(doc)
	if perr != nil || !IsUBLTR(root) {
		add(nil, RuleNotUBLTR, rules.Error, "the signed document is not a UBL-TR invoice (UBL 2.1 Invoice whose cbc:CustomizationID is TR1.2)")
		root = nil
	}

	// The requirements of the GİB.
	if sig.SigningCertificate == "" {
		add(nil, RuleSignedProperties, rules.Error, "the signature has no signed xades:SigningCertificate that names the signing certificate: it is not XAdES-BES")
	}
	if sig.SigningTime.IsZero() {
		add(nil, RuleSignedProperties, rules.Error, "the signature has no signed xades:SigningTime: it is not XAdES-BES")
	} else if sig.SigningTime.After(at) {
		add(nil, RuleSignedProperties, rules.Error, "the signing time %s is later than the reception of the invoice, %s", sig.SigningTime.UTC().Format(time.RFC3339), at.UTC().Format(time.RFC3339))
	}
	if root != nil {
		checkSignatory(root, sig, add)
	}

	// The signing certificate.
	cert := sig.Certificate
	subject := cert.Subject.String()
	res := esig.Check(cert, sig.Certificates, &esig.Options{
		Roots:         opts.Roots,
		Intermediates: opts.Intermediates,
		At:            at,
		CRLs:          opts.CRLs,
		OCSP:          opts.OCSP,
	})
	switch {
	case res.Expired:
		add(nil, RuleCertInvalid, rules.Error, "the signing certificate (%s) expired on %s", subject, cert.NotAfter.UTC().Format(time.RFC3339))
	case res.NotYetValid:
		add(nil, RuleCertInvalid, rules.Error, "the signing certificate (%s) is not valid before %s", subject, cert.NotBefore.UTC().Format(time.RFC3339))
	}
	if res.KeyUsage != nil {
		add(nil, RuleCertInvalid, rules.Error, "%v", res.KeyUsage)
	}
	switch {
	case opts.Roots == nil:
		add(nil, RuleTrustNotChecked, rules.Warning, "no trusted certification authority given: the chain of the signing certificate is not checked")
	case res.Untrusted:
		add(nil, RuleUntrustedCA, rules.Error, "the signing certificate (%s, issued by %s) does not lead to a trusted certification authority", subject, cert.Issuer.String())
	case res.ChainErr != nil:
		add(nil, RuleUntrustedCA, rules.Error, "the chain of the signing certificate is not valid: %v", res.ChainErr)
	}
	switch res.Revocation.Status {
	case esig.StatusRevoked:
		add(nil, RuleCertRevoked, rules.Error, "the signing certificate (%s) was revoked on %s (%s)", subject, res.Revocation.Time.UTC().Format(time.RFC3339), res.Revocation.Source)
	case esig.StatusSuspended:
		add(nil, RuleCertRevoked, rules.Error, "the signing certificate (%s) is suspended since %s (%s)", subject, res.Revocation.Time.UTC().Format(time.RFC3339), res.Revocation.Source)
	case esig.StatusUnknown:
		msg := "no CRL or OCSP response given covers the signing certificate: its revocation is not checked"
		for _, e := range res.Revocation.Errors {
			msg += "; " + e.Error()
		}
		add(nil, RuleRevocationUnknown, rules.Info, "%s", msg)
	}
	return r
}

// checkSignatory checks the cac:Signature elements of root, a signed
// UBL-TR invoice, against its XML signature sig: one of them refers to the
// ds:Signature (TR-SIG-04) and names the subject of the signing
// certificate (TR-SIG-05). An invoice without cac:Signature is left to the
// schema and the schematron.
func checkSignatory(root *xmltree.Node, sig *Signature, add func(*xmltree.Node, string, rules.Severity, string, ...any)) {
	sigs := signatures(root)
	if len(sigs) == 0 {
		return
	}
	var uris, ids []string
	var uriNode *xmltree.Node
	for _, s := range sigs {
		if u := s.Find("cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI"); u != nil {
			uris = append(uris, strings.TrimSpace(u.Text))
			if uriNode == nil {
				uriNode = u
			}
		}
		if id := s.Elem("cbc:ID"); id != nil {
			ids = append(ids, strings.TrimSpace(id.Text))
		}
	}
	switch {
	case len(uris) == 0:
	case sig.ID == "":
		add(uriNode, RuleSignatureReference, rules.Warning, "cac:Signature refers to the XML signature by %q, but the ds:Signature element has no Id", uris[0])
	case !slices.Contains(uris, "#"+sig.ID):
		add(uriNode, RuleSignatureReference, rules.Warning, "cac:Signature refers to the XML signature by %q, not by #%s, the Id of the ds:Signature element", uris[0], sig.ID)
	}
	switch {
	case len(ids) == 0:
	case sig.SerialNumber == "":
		add(sigs[0], RuleSignerID, rules.Warning, "the subject of the signing certificate (%s) has no serial number, which carries the VKN of a certificate of financial seal or the TCKN of a qualified electronic certificate: the signer %s of cac:Signature cannot be matched", sig.Certificate.Subject.String(), ids[0])
	case !slices.Contains(ids, sig.SerialNumber):
		add(sigs[0], RuleSignerID, rules.Warning, "cac:Signature names the signer %s, but the serial number of the subject of the signing certificate is %s", ids[0], sig.SerialNumber)
	}
}
