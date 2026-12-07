package validate

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/isdoc"
)

// Czech ISDOC 6 invoices are checked against the XML schema isdoc-invoice
// 6.0.2 of the Ministry of the Interior of the Czech Republic, compiled into
// the package with its identity constraints (the XSD-* rules of the Schema
// rule set; the signature, ds:Signature, and the extensions of the user,
// Extensions, are not checked by it), and for values that can be read
// (ISDOC-01). ISDOC is not a syntax of EN 16931: the EN 16931 rules and the
// national rules, written for CII and UBL documents, do not apply, nor does
// the schematron of ISDOC (isdoc-6.0.2.sch), which the warning ISDOC-02
// says whatever the rule sets. Package isdoc maps its data to EN 16931: the
// UBL or CII that ubl.Marshal or cii.Marshal write from it gets these rules.

// Rules of the ISDOC check.
const (
	ruleISDOCValue = "ISDOC-01"
	ruleISDOCScope = "ISDOC-02"
)

// isdocCatalog lists the rules of the ISDOC check, part of the Schema rule
// set, except ISDOC-02, reported whatever the rule sets.
var isdocCatalog = []RuleInfo{
	{ID: ruleISDOCValue, Severity: Error, Description: "Every amount, rate, quantity, date and flag of a Czech ISDOC invoice can be read."},
	{ID: ruleISDOCScope, Severity: Warning, Description: "ISDOC is not a syntax of EN 16931: its invoices only get the check of the XML schema isdoc-invoice 6.0.2 and ISDOC-01, not the schematron of ISDOC, the EN 16931 or national rules."},
}

// checkISDOC checks root, the root element of an ISDOC 6 invoice (see
// isdoc.IsISDOC). The profile of the report is opts.Profile.
func checkISDOC(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckISDOC(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := isdoc.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleISDOCValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleISDOCScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "ISDOC is not a syntax of EN 16931: only the XML schema isdoc-invoice " + isdoc.SchemaVersion + " and the readability of its values are checked (ISDOC-01), " +
			"not the schematron of ISDOC, the EN 16931 or national rules. Convert it to UBL or CII (package isdoc) to check the EN 16931 rules on its data."})
}
