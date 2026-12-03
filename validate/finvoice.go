package validate

import (
	"github.com/ritoon/zerechnung/finvoice"
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// Finvoice documents, the Finnish format (versions 3.0 and 2.01), are
// checked against the Finvoice schema of their version, compiled into the
// package (the XSD-* rules of the Schema rule set; the content of
// ExternalSpecificationDetails is not checked by it), and for values that
// can be read (FV-01). Finvoice is not a syntax of EN 16931: the EN 16931
// rules and the national rules, written for CII and UBL documents, do not
// apply, which the warning FV-02 says whatever the rule sets. Package
// finvoice maps its data to EN 16931: the UBL or CII that ubl.Marshal or
// cii.Marshal write from it gets these rules.

// Rules of the Finvoice check.
const (
	ruleFVValue = "FV-01"
	ruleFVScope = "FV-02"
)

// finvoiceCatalog lists the rules of the Finvoice check, part of the Schema
// rule set, except FV-02, reported whatever the rule sets.
var finvoiceCatalog = []RuleInfo{
	{ID: ruleFVValue, Severity: Error, Description: "Every amount, percentage, quantity and date of a Finvoice invoice can be read."},
	{ID: ruleFVScope, Severity: Warning, Description: "Finvoice is not a syntax of EN 16931: its invoices only get the check of the Finvoice schema of their version (3.0 or 2.01) and FV-01, not the EN 16931 or national rules."},
}

// checkFinvoice checks root, the root element of a Finvoice invoice (see
// finvoice.IsFinvoice). The profile of the report is opts.Profile.
func checkFinvoice(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckFinvoice(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := finvoice.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleFVValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleFVScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "Finvoice " + finvoice.Version(root) + " is not a syntax of EN 16931: only the Finvoice schema of its version and the readability of its values are checked (FV-01), " +
			"not the EN 16931 or national rules. Convert it to UBL or CII (package finvoice) to check the EN 16931 rules on its data."})
}
