package validate

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/onlineszamla"
)

// The invoice data of Online Számla 3.0 (InvoiceData, the data that a
// Hungarian seller reports to the NAV) are checked against the XML schema of
// the NAV, compiled into the package (the XSD-* rules of the Schema rule
// set), and for values that can be read (OSZ-01). Nothing is sent to the NAV:
// its business validations, which its system runs on reception, are not
// checked. The invoice data are not a syntax of EN 16931: the EN 16931 rules
// and the national rules do not apply, which the warning OSZ-02 says
// whatever the rule sets. Package onlineszamla maps the data to EN 16931:
// the UBL or CII that ubl.Marshal or cii.Marshal write from it gets these
// rules.

// Rules of the Online Számla check.
const (
	ruleOSZValue = "OSZ-01"
	ruleOSZScope = "OSZ-02"
)

// onlineSzamlaCatalog lists the rules of the Online Számla check, part of
// the Schema rule set, except OSZ-02, reported whatever the rule sets.
var onlineSzamlaCatalog = []RuleInfo{
	{ID: ruleOSZValue, Severity: Error, Description: "Every amount, rate, quantity, index, indicator and date of the invoice data of Online Számla 3.0 can be read."},
	{ID: ruleOSZScope, Severity: Warning, Description: "The invoice data of Online Számla 3.0 are not a syntax of EN 16931: they only get the check of the XML schema of the NAV and OSZ-01, not the EN 16931 or national rules, nor the business validations of the NAV."},
}

// checkOnlineSzamla checks root, the root element of the invoice data of
// Online Számla 3.0 (see onlineszamla.IsInvoiceData). The profile of the
// report is opts.Profile.
func checkOnlineSzamla(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckOnlineSzamla(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := onlineszamla.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleOSZValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleOSZScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "the invoice data of Online Számla " + onlineszamla.SchemaVersion + " are not a syntax of EN 16931: only the XML schema of the NAV and the readability of the values are checked (OSZ-01), " +
			"not the EN 16931 or national rules, nor the business validations of the NAV. Convert them to UBL or CII (package onlineszamla) to check the EN 16931 rules on their data."})
}
