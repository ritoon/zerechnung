package validate

import (
	"slices"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/tr"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/ubltr"
)

// A Turkish UBL-TR invoice (e-Fatura, e-Arşiv: a UBL 2.1 Invoice whose
// customization identifier is TR1.2, see ubltr.IsUBLTR) is checked against
// the UBL-TR 1.2.1 schema of the GİB, compiled into the package (the XSD-*
// rules of the Schema rule set; the content of the UBL extensions, where
// the XML signature of the invoice goes, is not checked by it), and for
// values that can be read (UBLTR-01), and against the UBL-TR schematron of
// the GİB whatever the rule sets (the Turkey rule set, see package
// internal/rules/tr). UBL-TR restricts UBL 2.1 in its namespaces but is not
// a CIUS of EN 16931: its amounts and its taxes follow the rules of the
// GİB, not those of EN 16931, whose rules and the national rules, written
// for CII and UBL documents, do not apply, which the warning UBLTR-02 says
// whatever the rule sets. Package ubltr maps its data to EN 16931: the UBL
// or CII that ubl.Marshal or cii.Marshal write from it gets these rules.
//
// The XML signature of a signed UBL-TR invoice, the financial electronic
// seal (mali mühür) or the qualified electronic signature in the UBL
// extension, is checked by XML as ubltr.VerifySignature does, whatever the
// rule sets, at Options.ReceivedAt, else at Options.Trust.At: its
// integrity, the signed reference to the signing certificate, the signing
// time, the reference and the signer of cac:Signature, and the validity of
// the certificate, its chain and its revocation against the roots and the
// revocation data of Options.Trust (rules TR-SIG-*, source SourceTRSeal, in
// the Turkey rule set). Without them, trust and revocation are not checked,
// and neither TR-SIG-09 nor TR-SIG-10 is reported. An unsigned invoice is
// left to the schema, which requires an element in the UBL extension
// (XSD-MISSING), and Tree, which does not keep what the signature covers,
// does not check the signature.

// Rules of the UBL-TR check.
const (
	ruleUBLTRValue = "UBLTR-01"
	ruleUBLTRScope = "UBLTR-02"
)

// ubltrCatalog lists the rules of the UBL-TR check, part of the Schema rule
// set, except UBLTR-02, reported whatever the rule sets.
var ubltrCatalog = []RuleInfo{
	{ID: ruleUBLTRValue, Severity: Error, Description: "Every amount, rate, quantity, indicator and date of a UBL-TR invoice can be read."},
	{ID: ruleUBLTRScope, Severity: Warning, Description: "UBL-TR is not a CIUS of EN 16931: its invoices get the UBL-TR 1.2.1 schema and the UBL-TR schematron of the GİB and UBLTR-01, not the EN 16931 or other national rules."},
}

// sealNotValidated are the rules of ubltr.VerifySignature that validate
// does not report: it checks the signature of signed UBL-TR invoices only,
// and reports trust and revocation only when given the roots and the
// revocation data.
var sealNotValidated = []string{ubltr.RuleNotSigned, ubltr.RuleTrustNotChecked, ubltr.RuleRevocationUnknown, ubltr.RuleNotUBLTR}

// sealCatalog lists the rules of ubltr.VerifySignature that the Turkey rule
// set reports.
func sealCatalog() []RuleInfo {
	var out []RuleInfo
	for _, r := range ubltr.SignatureRules {
		if !slices.Contains(sealNotValidated, r.ID) {
			out = append(out, r)
		}
	}
	return out
}

// checkUBLTRSignature checks the XML signature of data, a signed UBL-TR
// invoice: at opts.ReceivedAt, else at opts.Trust.At, against the roots
// and the revocation data of opts.Trust.
func checkUBLTRSignature(data []byte, opts *Options, r *Report) {
	at := opts.ReceivedAt
	if at.IsZero() {
		at = opts.Trust.At
	}
	vo := &ubltr.VerifyOptions{Roots: opts.Trust.Roots, Intermediates: opts.Trust.Intermediates, CRLs: opts.Trust.CRLs, OCSP: opts.Trust.OCSP, At: at}
	for _, f := range ubltr.VerifySignature(data, vo).Findings {
		if !slices.Contains(sealNotValidated, f.Rule) {
			r.Add(f)
		}
	}
}

// checkUBLTR checks root, the root element of a UBL-TR invoice (see
// ubltr.IsUBLTR): against the schema in the Schema rule set, against the
// schematron of the GİB whatever the rule sets, as the invoice declares
// UBL-TR in its customization identifier. The profile of the report is
// opts.Profile.
func checkUBLTR(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckUBLTR(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := ubltr.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleUBLTRValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	tr.Check(&rules.Checker{Report: r, Source: SourceTR}, root)
	r.Add(Finding{Rule: ruleUBLTRScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "UBL-TR " + ubltr.Version(root) + " (" + profileOfUBLTR(root) + ") is not a CIUS of EN 16931: the UBL-TR " + ubltr.SchemaVersion +
			" schema and the UBL-TR schematron of the GİB and the readability of the values (UBLTR-01) are checked, not the EN 16931 or other national rules. " +
			"Convert it to UBL or CII (package ubltr) to check the EN 16931 rules on its data."})
}

// profileOfUBLTR names the scenario of a UBL-TR invoice for the warning
// UBLTR-02.
func profileOfUBLTR(root *xmltree.Node) string {
	if p := ubltr.Profile(root); p != "" {
		return p
	}
	return "no scenario"
}
