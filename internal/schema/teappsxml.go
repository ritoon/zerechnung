package schema

//go:generate go run ./gen -teappsxml -o teappsxml_tables_gen.go

import (
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// teappsxmlTables are the tables of the TEAPPSXML 3.0 schema.
var teappsxmlTables = sync.OnceValue(func() *tables {
	return newTables(teappsxmlNamespaces[:], teappsxmlTypes[:], teappsxmlParticles[:], teappsxmlAttributes[:], teappsxmlFacetTable[:], false)
})

// TEAPPSXMLVersion returns the version of the TEAPPSXML schema the tables
// were generated from ("3.0").
func TEAPPSXMLVersion() string { return teappsxmlSchemaVersion }

// CheckTEAPPSXML validates the structure of root, a TEAPPSXML document
// (root INVOICE_CENTER in no namespace), against the TEAPPSXML 3.0 schema of
// Tieto, and records the findings in c.Report. As in the schema, the
// content of the elements without type (PAYLOAD_LOGGING and the other
// control elements of an invoice) is not checked.
func CheckTEAPPSXML(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: teappsxmlTables()}
	r := &teappsxmlRoots[0]
	if root.Name != r.name || root.Space != teappsxmlNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected INVOICE_CENTER in no namespace (TEAPPSXML)",
			display(root), root.Space)
		return
	}
	v.element(root, &teappsxmlTypes[r.typ])
}
