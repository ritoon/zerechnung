package schema

//go:generate go run ./gen -earve -o earve_tables_gen.go

import (
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// earveTables are the tables of the schema of the Estonian e-invoice.
var earveTables = sync.OnceValue(func() *tables {
	t := newTables(earveNamespaces[:], earveTypes[:], earveParticles[:], earveAttributes[:], earveFacetTable[:], false)
	t.alts = earveAlternatives[:]
	return t
})

// EArveVersion returns the version of the schema of the Estonian e-invoice
// the tables were generated from ("1.2.EN", the schema 1.2 with the blocks
// of the EN extension).
func EArveVersion() string { return earveSchemaVersion }

// CheckEArve validates the structure of root, an Estonian e-invoice
// (e-arve, root E_Invoice in no namespace), against the schema 1.2.EN of
// ITL, and records the findings in c.Report. As in the schema, the content
// of the CustomContent elements, where the blocks of the EN extension go,
// is not checked.
func CheckEArve(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: earveTables()}
	r := &earveRoots[0]
	if root.Name != r.name || root.Space != earveNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected E_Invoice in no namespace (Estonian e-invoice)",
			display(root), root.Space)
		return
	}
	v.element(root, &earveTypes[r.typ])
}
