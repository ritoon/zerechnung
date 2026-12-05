package schema

//go:generate go run ./gen -ubltr -o ubltr_tables_gen.go

import (
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// ubltrTables are the tables of the UBL-TR schema of the Invoice document.
var ubltrTables = sync.OnceValue(func() *tables {
	return newTables(ubltrNamespaces[:], ubltrTypes[:], ubltrParticles[:], ubltrAttributes[:], ubltrFacetTable[:], false)
})

// UBLTRVersion returns the version of the UBL-TR package of the GİB whose
// schemas the tables were generated from ("1.2.1").
func UBLTRVersion() string { return ubltrSchemaVersion }

// CheckUBLTR validates the structure of root, a Turkish UBL-TR invoice
// (e-Fatura, e-Arşiv: a UBL 2.1 Invoice whose customization identifier is
// TR1.2), against the UBL-TR 1.2.1 schema of the GİB, which restricts UBL
// 2.1 in its namespaces, and records the findings in c.Report. The content
// of the UBL extensions, where the XML signature of the invoice goes, is
// not checked.
func CheckUBLTR(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: ubltrTables()}
	r := &ubltrRoots[0]
	if root.Name != r.name || root.Space != ubltrNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Invoice in namespace %q (UBL-TR)",
			display(root), root.Space, ubltrNamespaces[r.ns])
		return
	}
	v.element(root, &ubltrTypes[r.typ])
}
