package schema

//go:generate go run ./gen -isdoc -o isdoc_tables_gen.go

import (
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// isdocTables are the tables of the schema of the ISDOC 6.0.2 invoice.
var isdocTables = sync.OnceValue(func() *tables {
	t := newTables(isdocNamespaces[:], isdocTypes[:], isdocParticles[:], isdocAttributes[:], isdocFacetTable[:], false)
	t.alts = isdocAlternatives[:]
	return t
})

// ISDOCVersion returns the version of the schema of the Czech ISDOC invoice
// the tables were generated from ("6.0.2").
func ISDOCVersion() string { return isdocSchemaVersion }

// CheckISDOC validates the structure of root, a Czech ISDOC 6.0.2 invoice
// (root Invoice in the namespace http://isdoc.cz/namespace/2013), against
// the schema of the Ministry of the Interior of the Czech Republic, in the
// form that validates the signature (isdoc-invoice-dsig-6.0.2.xsd), and
// records the findings in c.Report. The XML signatures (ds:Signature, which
// the invoice may repeat at its end) are elements whose content is not
// checked. The identity constraints of the schema are checked (XSD-IDENTITY):
// the id attributes of the order, delivery note, original document and
// contract references are unique, the ref attribute of a reference of an
// invoice line is the id of a reference of the invoice, and each invoice
// line has an ID, unique in the invoice. The schematron of the archive
// (isdoc-6.0.2.sch) and the code lists are not checked.
func CheckISDOC(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: isdocTables()}
	r := &isdocRoots[0]
	if root.Name != r.name || root.Space != isdocNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Invoice in namespace %q (ISDOC 6.0.2 invoice)",
			display(root), root.Space, isdocNamespaces[r.ns])
		return
	}
	v.element(root, &isdocTypes[r.typ])
	v.identities(root, isdocIdentities[:])
}
