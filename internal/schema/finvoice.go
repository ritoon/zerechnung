package schema

import (
	"strings"
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The tables of the Finvoice 3.0 and 2.01 schemas.
var (
	finvoiceTables = sync.OnceValue(func() *tables {
		t := newTables(finvoiceNamespaces[:], finvoiceTypes[:], finvoiceParticles[:], finvoiceAttributes[:], finvoiceFacetTable[:], false)
		t.alts = finvoiceAlternatives[:]
		return t
	})
	finvoice201Tables = sync.OnceValue(func() *tables {
		return newTables(finvoice201Namespaces[:], finvoice201Types[:], finvoice201Particles[:], finvoice201Attributes[:], finvoice201FacetTable[:], false)
	})
)

// FinvoiceVersions lists the versions of the Finvoice schemas the tables
// were generated from: "3.0" and "2.01".
func FinvoiceVersions() []string { return []string{finvoiceSchemaVersion, finvoice201SchemaVersion} }

// CheckFinvoice validates the structure of root, a Finvoice document (root
// Finvoice in no namespace), against the Finvoice schema of Finanssiala of
// the version its attribute Version gives, 3.0 or 2.01, and records the
// findings in c.Report. A document of another version (the schema 3.0
// admits 1.3, 2.0 and 2.01 too) or without version is checked against the
// schema 3.0, which reports its version when it does not admit it. The
// content of ExternalSpecificationDetails, which the schemas leave to other
// schemas, is not checked.
func CheckFinvoice(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	if root.Name != finvoiceRoots[0].name || root.Space != "" {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Finvoice in no namespace",
			display(root), root.Space)
		return
	}
	v := validator{c: c, t: finvoiceTables()}
	typ := &finvoiceTypes[finvoiceRoots[0].typ]
	if ver, _ := root.LookupAttr("Version"); strings.TrimSpace(ver) == finvoice201SchemaVersion {
		v.t = finvoice201Tables()
		typ = &finvoice201Types[finvoice201Roots[0].typ]
	}
	v.element(root, typ)
}
