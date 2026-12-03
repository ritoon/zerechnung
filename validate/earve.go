package validate

import (
	"github.com/ritoon/zerechnung/earve"
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// Estonian e-invoices (e-arve, description 1.2.EN of ITL, the format of
// EVS 923) are checked against the XML schema e-invoice_ver1.2.EN.xsd,
// compiled into the package (the XSD-* rules of the Schema rule set; the
// content of the extension records, which the schema does not define, is
// not checked by it), and for values that can be read (EA-01). e-arve is
// not a syntax of EN 16931: the EN 16931 rules and the national rules,
// written for CII and UBL documents, do not apply, which the warning EA-02
// says whatever the rule sets. Package earve maps its data to EN 16931: the
// UBL or CII that ubl.Marshal or cii.Marshal write from it gets these rules.

// Rules of the e-arve check.
const (
	ruleEAValue = "EA-01"
	ruleEAScope = "EA-02"
)

// eArveCatalog lists the rules of the e-arve check, part of the Schema rule
// set, except EA-02, reported whatever the rule sets.
var eArveCatalog = []RuleInfo{
	{ID: ruleEAValue, Severity: Error, Description: "Every amount, rate, quantity, date and attached file (base64) of an Estonian e-invoice (e-arve) can be read, and each allowance or charge says which it is (addCode DSC or CHR)."},
	{ID: ruleEAScope, Severity: Warning, Description: "e-arve is not a syntax of EN 16931: its invoices only get the check of the XML schema e-invoice_ver1.2.EN.xsd and EA-01, not the EN 16931 or national rules."},
}

// checkEArve checks root, the root element of an Estonian e-invoice file
// (see earve.IsEArve). The profile of the report is opts.Profile.
func checkEArve(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckEArve(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := earve.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleEAValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleEAScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "e-arve " + earve.Version(root) + " is not a syntax of EN 16931: only the XML schema e-invoice_ver1.2.EN.xsd and the readability of its values are checked (EA-01), " +
			"not the EN 16931 or national rules. Convert it to UBL or CII (package earve) to check the EN 16931 rules on its data."})
}
