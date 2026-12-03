package validate

import (
	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/rules/dk"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// checkOIOUBL checks root, the root element of an OIOUBL invoice or credit
// note (see dk.IsOIOUBL): against the UBL 2.1 schema of its root element in
// the Schema rule set, and against the OIOUBL schematron whatever the rule
// sets, as the document declares OIOUBL in its customization identifier.
// The rules of EN 16931 and the national rule sets, written for EN 16931
// invoices, do not apply. The profile of the report is opts.Profile.
func checkOIOUBL(root *xmltree.Node, opts *Options, r *Report) {
	r.Profile = opts.Profile
	set := opts.Rules
	if set == 0 {
		set = Default
	}
	if set&Schema != 0 {
		schema.Check(&rules.Checker{Doc: &rules.Doc{UBL: root}, Report: r, Source: SourceSyntax})
	}
	dk.Check(&rules.Checker{Report: r, Source: SourceDK}, root)
}
