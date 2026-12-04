package validate

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/pl"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/ksef"
)

// A structured invoice FA(3) or a VAT RR invoice FA_RR(1) of the Polish
// KSeF (Faktura) is checked against the XML schema of its logical structure
// of the Ministry of Finance, compiled into the package (the XSD-* rules of
// the Schema rule set), and for values that can be read (KSF-01). The
// content rules of the brochure FA(3) of the ministry (KSF-03 to KSF-20, see
// package internal/rules/pl) apply to an invoice FA(3) whatever the rule
// sets, as the controls of the SdI to a FatturaPA document: FA(3) is
// Polish, and no other rule set applies to it. The content rules of the
// brochure of the ministry on FA_RR(1) are not checked: a VAT RR invoice
// gets the schema only. Nothing is sent to the KSeF: its checks on reception (the KSeF number, the
// authorization of the sender, the business validations of the ministry)
// are not run. FA(3) and FA_RR(1) are not syntaxes of EN 16931: the
// EN 16931 rules and the national rules do not apply, which the warning
// KSF-02 says whatever the rule sets. Package ksef maps the invoice to
// EN 16931: the UBL or CII that ubl.Marshal or cii.Marshal write from it
// gets these rules.

// Rules of the KSeF check.
const (
	ruleKSFValue = "KSF-01"
	ruleKSFScope = "KSF-02"
)

// ksefCatalog lists the rules of the KSeF check, part of the Schema rule
// set, except KSF-02, reported whatever the rule sets. The content rules of
// the brochure (pl.Catalog) follow them in the Schema rule set.
var ksefCatalog = []RuleInfo{
	{ID: ruleKSFValue, Severity: Error, Description: "Every amount, rate, quantity, indicator and date of a structured invoice FA(3) or of a VAT RR invoice FA_RR(1) of the KSeF can be read."},
	{ID: ruleKSFScope, Severity: Warning, Description: "The structured invoice FA(3) and the VAT RR invoice FA_RR(1) of the KSeF are not syntaxes of EN 16931: they only get the check of the XML schema of the Ministry of Finance and KSF-01, and an invoice FA(3) the content rules of the brochure FA(3) (KSF-03 to KSF-20), not the EN 16931 or national rules, nor the checks of the KSeF on reception."},
}

// checkKSeF checks root, the root element of a structured invoice FA(3) or
// of a VAT RR invoice FA_RR(1) (see ksef.IsFaktura). The profile of the
// report is opts.Profile.
func checkKSeF(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckKSeF(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := ksef.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleKSFValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	checked := "the XML schema of the Ministry of Finance and the readability of the values (KSF-01) are checked"
	if root.Space == ksef.Namespace {
		pl.Check(&rules.Checker{Report: r, Source: SourceKSeF}, root)
		checked = "the XML schema of the Ministry of Finance, the readability of the values (KSF-01) and the content rules of the brochure FA(3) (KSF-03 to KSF-20) are checked"
	}
	r.Add(Finding{Rule: ruleKSFScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "the " + kindOfKSeF(root) + " " + ksef.Version(root) + " of the KSeF is not a syntax of EN 16931: only " + checked + ", " +
			"not the EN 16931 or national rules, nor the checks of the KSeF on reception. Convert it to UBL or CII (package ksef) to check the EN 16931 rules on its data."})
}

// kindOfKSeF names the kind of the KSeF invoice of root: a structured
// invoice FA(3) or a VAT RR invoice FA_RR(1).
func kindOfKSeF(root *xmltree.Node) string {
	if root.Space == ksef.NamespaceRR {
		return "VAT RR invoice"
	}
	return "structured invoice"
}
