package validate

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/teappsxml"
)

// TEAPPSXML 3.0 documents, the Finnish format of Tieto, are checked against
// the TEAPPSXML 3.0 invoice schema, compiled into the package (the XSD-*
// rules of the Schema rule set; the content of PAYMENT_CONTROL, which the
// schema leaves untyped, is not checked by it), and for values that can be
// read (TX-01). TEAPPSXML is not a syntax
// of EN 16931: the EN 16931 rules and the national rules, written for CII
// and UBL documents, do not apply, which the warning TX-02 says whatever
// the rule sets. Package teappsxml maps its data to EN 16931: the UBL or
// CII that ubl.Marshal or cii.Marshal write from it gets these rules.

// Rules of the TEAPPSXML check.
const (
	ruleTXValue = "TX-01"
	ruleTXScope = "TX-02"
)

// teappsxmlCatalog lists the rules of the TEAPPSXML check, part of the
// Schema rule set, except TX-02, reported whatever the rule sets.
var teappsxmlCatalog = []RuleInfo{
	{ID: ruleTXValue, Severity: Error, Description: "Every amount, percentage, quantity and date of a TEAPPSXML 3.0 invoice can be read, and the document holds an invoice."},
	{ID: ruleTXScope, Severity: Warning, Description: "TEAPPSXML is not a syntax of EN 16931: its invoices only get the check of the TEAPPSXML 3.0 schema and TX-01, not the EN 16931 or national rules."},
}

// checkTEAPPSXML checks root, the root element of a TEAPPSXML 3.0 document
// (see teappsxml.IsTEAPPSXML). The profile of the report is opts.Profile.
func checkTEAPPSXML(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	if set := opts.Rules; set == 0 || set&Schema != 0 {
		schema.CheckTEAPPSXML(&rules.Checker{Report: r, Source: SourceSyntax}, root)
		_, issues := teappsxml.ParseTree(root)
		for _, is := range issues {
			r.Add(Finding{Rule: ruleTXValue, Severity: Error, Source: SourceSyntax, Path: is.Path, Line: is.Line, Message: is.Message})
		}
	}
	r.Add(Finding{Rule: ruleTXScope, Severity: Warning, Source: SourceSyntax, Path: root.Path(), Line: root.Line,
		Message: "TEAPPSXML " + teappsxml.Version + " is not a syntax of EN 16931: only the TEAPPSXML 3.0 schema and the readability of its values are checked (TX-01), " +
			"not the EN 16931 or national rules. Convert it to UBL or CII (package teappsxml) to check the EN 16931 rules on its data."})
}
