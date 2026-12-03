package validate

import (
	"github.com/ritoon/zerechnung/ebinterface"
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// ebInterface documents, the Austrian format (versions 4.3, 5.0, 6.0 and
// 6.1), are checked against the XML schema of their version, compiled into
// the package (the XSD-* rules of the Schema rule set; the XML signature of
// version 4.3, its extensions and the content of the Custom elements are not
// checked by it), and for values that can be read (EB-01). ebInterface is
// not a syntax of EN 16931: the EN 16931 rules and the national rules,
// written for CII and UBL documents, do not apply, which the warning EB-02
// says whatever the rule sets. Package ebinterface maps its data to EN 16931:
// the UBL or CII that ubl.Marshal or cii.Marshal write from it gets these
// rules.

// Rules of the ebInterface check.
const (
	ruleEBValue = "EB-01"
	ruleEBScope = "EB-02"
)

// ebInterfaceCatalog lists the rules of the ebInterface check, part of the
// Schema rule set, except EB-02, reported whatever the rule sets.
var ebInterfaceCatalog = []RuleInfo{
	{ID: ruleEBValue, Severity: Error, Description: "Every amount, rate, quantity and date of an ebInterface invoice can be read, and its amounts in accounting currency are in a single currency."},
	{ID: ruleEBScope, Severity: Warning, Description: "ebInterface is not a syntax of EN 16931: its invoices only get the check of the XML schema of their version (4.3, 5.0, 6.0 or 6.1) and EB-01, not the EN 16931 or national rules."},
}

// checkEbInterface checks root, the root element of an ebInterface invoice
// (see ebinterface.IsEbInterface). The profile of the report is
// opts.Profile.
func checkEbInterface(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckEbInterface(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := ebinterface.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleEBValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleEBScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "ebInterface " + ebinterface.Version(root) + " is not a syntax of EN 16931: only the XML schema of its version and the readability of its values are checked (EB-01), " +
			"not the EN 16931 or national rules. Convert it to UBL or CII (package ebinterface) to check the EN 16931 rules on its data."})
}
