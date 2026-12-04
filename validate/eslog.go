package validate

import (
	"github.com/ritoon/zerechnung/eslog"
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// Slovenian e-SLOG 2.0 invoices are checked against the XML schema
// eSLOG20_INVOIC_v200.xsd of the Chamber of Commerce and Industry of
// Slovenia, compiled into the package (the XSD-* rules of the Schema rule
// set; the signature, ds:Signature, is not checked by it), and for values
// that can be read (ESLOG-01). e-SLOG 2.0 is not a syntax of EN 16931 in
// the sense of the CEN artefacts: the EN 16931 rules and the national
// rules, written for CII and UBL documents, do not apply, which the warning
// ESLOG-02 says whatever the rule sets. Package eslog maps its data to EN
// 16931 as annex A of part 2 of its documentation does: the UBL or CII that
// ubl.Marshal or cii.Marshal write from it gets these rules.

// Rules of the e-SLOG check.
const (
	ruleESLOGValue = "ESLOG-01"
	ruleESLOGScope = "ESLOG-02"
)

// eslogCatalog lists the rules of the e-SLOG check, part of the Schema rule
// set, except ESLOG-02, reported whatever the rule sets.
var eslogCatalog = []RuleInfo{
	{ID: ruleESLOGValue, Severity: Error, Description: "Every amount, rate, quantity and date of a Slovenian e-SLOG 2.0 invoice can be read."},
	{ID: ruleESLOGScope, Severity: Warning, Description: "e-SLOG 2.0 is not a syntax of the EN 16931 artefacts: its invoices only get the check of the XML schema eSLOG20_INVOIC_v200.xsd and ESLOG-01, not the EN 16931 or national rules."},
}

// checkESLOG checks root, the root element of an e-SLOG 2.0 invoice (see
// eslog.IsESLOG). The profile of the report is opts.Profile.
func checkESLOG(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckESLOG(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := eslog.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleESLOGValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleESLOGScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "e-SLOG " + eslog.SchemaVersion + " is not a syntax of the EN 16931 artefacts: only the XML schema eSLOG20_INVOIC_v200.xsd and the readability of its values are checked (ESLOG-01), " +
			"not the EN 16931 or national rules. Convert it to UBL or CII (package eslog) to check the EN 16931 rules on its data."})
}
