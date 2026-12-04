package schema

//go:generate go run ./gen -eslog -o eslog_tables_gen.go

import (
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// eslogTables are the tables of the schema of the e-SLOG 2.0 invoice.
var eslogTables = sync.OnceValue(func() *tables {
	return newTables(eslogNamespaces[:], eslogTypes[:], eslogParticles[:], eslogAttributes[:], eslogFacetTable[:], false)
})

// ESLOGVersion returns the version of the schema of the Slovenian e-SLOG
// invoice the tables were generated from ("2.0").
func ESLOGVersion() string { return eslogSchemaVersion }

// CheckESLOG validates the structure of root, a Slovenian e-SLOG 2.0
// invoice (root Invoice in the namespace urn:eslog:2.00), against the schema
// eSLOG20_INVOIC_v200.xsd of the Chamber of Commerce and Industry of
// Slovenia, and records the findings in c.Report. The XML signature
// (ds:Signature) is not checked. As in the schema, the amounts, quantities
// and rates (D_5004, D_6060, D_5278…) are xs:decimal values with at most six
// decimals, while the other numbers (D_5402, D_6348…) admit a comma as well
// as a point; the code lists are not checked.
func CheckESLOG(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: eslogTables()}
	r := &eslogRoots[0]
	if root.Name != r.name || root.Space != eslogNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Invoice in namespace %q (e-SLOG 2.0 invoice)",
			display(root), root.Space, eslogNamespaces[r.ns])
		return
	}
	v.element(root, &eslogTypes[r.typ])
}
