package validate

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/pl"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/ksef"
)

// A structured invoice FA(3) of the Polish KSeF (Faktura) is checked
// against the XML schema of the logical structure of the Ministry of
// Finance, compiled into the package (the XSD-* rules of the Schema rule
// set), and for values that can be read (KSF-01). The content rules of the
// brochure FA(3) of the ministry (KSF-03 to KSF-20, see package
// internal/rules/pl) apply whatever the rule sets, as the controls of the
// SdI to a FatturaPA document: FA(3) is Polish, and no other rule set
// applies to it. Nothing is sent to the KSeF: its checks on reception (the
// KSeF number, the authorization of the sender, the business validations
// of the ministry) are not run. FA(3) is not a syntax of EN 16931: the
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
	{ID: ruleKSFValue, Severity: Error, Description: "Every amount, rate, quantity, indicator and date of a structured invoice FA(3) of the KSeF can be read."},
	{ID: ruleKSFScope, Severity: Warning, Description: "The structured invoice FA(3) of the KSeF is not a syntax of EN 16931: it only gets the check of the XML schema of the Ministry of Finance, KSF-01 and the content rules of the brochure FA(3) (KSF-03 to KSF-20), not the EN 16931 or national rules, nor the checks of the KSeF on reception."},
}

// checkKSeF checks root, the root element of a structured invoice FA(3)
// (see ksef.IsFaktura). The profile of the report is opts.Profile.
func checkKSeF(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckKSeF(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := ksef.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleKSFValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	pl.Check(&rules.Checker{Report: r, Source: SourceKSeF}, root)
	r.Add(Finding{Rule: ruleKSFScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "the structured invoice " + ksef.SchemaVersion + " of the KSeF is not a syntax of EN 16931: only the XML schema of the Ministry of Finance, the readability of the values (KSF-01) and the content rules of the brochure FA(3) (KSF-03 to KSF-20) are checked, " +
			"not the EN 16931 or national rules, nor the checks of the KSeF on reception. Convert it to UBL or CII (package ksef) to check the EN 16931 rules on its data."})
}
