// Package dk implements the rules of OIOUBL 2.1, the Danish format of the
// invoices and credit notes exchanged on NemHandel, the infrastructure of
// the Danish Business Authority (Erhvervsstyrelsen), as its OIOUBL
// schematron publishes them: release 1.17.2 of 1 May 2026
// (OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip, on the repository
// openebusiness/common of git.erst.dk).
//
// OIOUBL 2.1 is a customization of UBL 2.1 that predates EN 16931: its
// documents are UBL 2.1 Invoice and CreditNote documents, valid against
// the OASIS schema, whose customization identifier (cbc:CustomizationID)
// is OIOUBL-2.1 (the schematron also accepts OIOUBL-2.01 and OIOUBL-2.02)
// and whose profile (cbc:ProfileID) is one of the NemHandel profiles
// (Procurement-BilSim-1.0…). It is not a CIUS of EN 16931: some elements
// have another meaning (cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount holds
// the VAT amount), others are required (the addresses, the endpoint
// identifiers of the parties), and the VAT categories are Danish
// (StandardRated, ZeroRated, ReverseCharge…). The rules of EN 16931 do not
// apply to it.
//
// # Rules
//
// The package applies the schematron of the invoice to an OIOUBL invoice,
// that of the credit note to an OIOUBL credit note (see IsOIOUBL), in
// full, with the code lists and the abstract rules they share:
//
//   - F-INV and W-INV: the rules of the invoice;
//   - F-CRN and W-CRN: those of the credit note;
//   - F-LIB and W-LIB: the rules of the parts that the documents of OIOUBL
//     share (OIOUBL_Common_Schematron.xml): parties, addresses, payment
//     means, allowances and charges, taxes, items, code lists;
//   - OIOUBL-Common-GP: the item properties of the emissions of greenhouse
//     gases (EmissionFactor, NetEmissionQuantity…).
//
// A rule whose identifier starts with W- is a warning, any other an error,
// as the validator of NemHandel reports them. The messages are those of the
// schematron, in English.
//
// The schematron is reproduced as published, with its slips: the abstract
// rule CardAccountCheck, which the rule of the payment means extends, is
// not defined, and the stylesheet expands it to nothing; the rule that the
// schematron of the invoice declares outside any pattern is never applied
// by the stylesheet, nor by the package.
//
// # Evaluation
//
// The rules are not rewritten one by one: rules_gen.go reproduces the
// schematron as Erhvervsstyrelsen publishes it (see gen), and package
// internal/schematron evaluates its contexts, variables and tests with an
// interpreter of the subset of XPath 2.0 they use, with the semantics of an
// XSLT 2.0 processor. The schematron holds four XSLT instructions besides
// the elements of Schematron, which the stylesheet copies as they are: the
// generator replaces each of them by the variable or the report that tests
// the same. The W-LIB223 that the stylesheet writes for each group of
// descriptions with the same languageID is one finding, whose message
// gives the languageID of all the groups.
//
// # Outside the package
//
// Nemhandel Faktura (4), the Danish CIUS of EN 16931 announced for the
// invoices sent through NemHandel, has no published specification yet.
// Package ubl reads an OIOUBL invoice or credit note into the invoice model
// (see invoice.Denmark), and does not write OIOUBL. The other documents of
// OIOUBL (order, catalogue, reminder, statement…) and the transport on
// NemHandel (NemHandel eDelivery, the registry NemHandel Registry) are
// outside the package.
package dk

//go:generate go run ./gen -o rules_gen.go

import (
	"slices"
	"strings"
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schematron"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

type (
	let       = schematron.Let
	assertion = schematron.Assertion
)

// part is an element of the body of a rule: a variable, an assertion, or
// an abstract rule that the rule extends, whose parts it takes in its
// place.
type part struct {
	Let     *let
	Assert  *assertion
	Extends string
}

type rule struct {
	Context string
	Body    []part
}

type pattern struct {
	ID    string
	Rules []rule
}

// document is the schematron of a document: its prefixes, its variables
// and its patterns, in order.
type document struct {
	namespaces map[string]string
	lets       []let
	patterns   []pattern
}

// Namespaces of the UBL 2.1 documents.
const (
	nsInvoice    = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	nsCreditNote = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
	nsCBC        = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
)

// IsOIOUBL reports whether root is the root element of an OIOUBL invoice or
// credit note: a UBL 2.1 Invoice or CreditNote whose customization
// identifier (cbc:CustomizationID), white space trimmed, starts with
// OIOUBL-.
func IsOIOUBL(root *xmltree.Node) bool {
	if root == nil || !(root.Name == "Invoice" && root.Space == nsInvoice || root.Name == "CreditNote" && root.Space == nsCreditNote) {
		return false
	}
	for _, c := range root.Children {
		if c.Name == "CustomizationID" && c.Space == nsCBC {
			return strings.HasPrefix(strings.TrimSpace(c.Text), "OIOUBL-")
		}
	}
	return false
}

// compile expands the abstract rules of d and compiles it, with the code
// lists and the variables of d as global variables.
func compile(d *document) (*schematron.Schema, error) {
	pats := make([]schematron.Pattern, len(d.patterns))
	for i, p := range d.patterns {
		pats[i] = schematron.Pattern{ID: p.ID, Rules: make([]schematron.Rule, len(p.Rules))}
		for j, r := range p.Rules {
			pats[i].Rules[j] = expand(r)
		}
	}
	return schematron.CompileWithGlobals(d.namespaces, slices.Concat(codelists, d.lets), pats)
}

// expand returns the rule r of the interpreter: its variables and its
// assertions, those of the abstract rules it extends in their place. The
// variables are bound before the assertions are tested, as the stylesheet
// evaluates them when an assertion reads them.
func expand(r rule) schematron.Rule {
	out := schematron.Rule{Context: r.Context}
	var walk func(body []part)
	walk = func(body []part) {
		for _, p := range body {
			switch {
			case p.Let != nil:
				out.Lets = append(out.Lets, *p.Let)
			case p.Assert != nil:
				out.Asserts = append(out.Asserts, *p.Assert)
			default:
				walk(abstractRules[p.Extends])
			}
		}
	}
	walk(r.Body)
	return out
}

var (
	invoice    = sync.OnceValues(func() (*schematron.Schema, error) { return compile(&invoiceSchema) })
	creditNote = sync.OnceValues(func() (*schematron.Schema, error) { return compile(&creditNoteSchema) })
)

func all(string) bool { return true }

// Check applies the OIOUBL schematron of its document to root, the root
// element of an OIOUBL invoice or credit note (see IsOIOUBL): that of the
// invoice to an Invoice, that of the credit note to a CreditNote. c.Doc
// may be nil.
func Check(c *rules.Checker, root *xmltree.Node) {
	schema := invoice
	if root.Name == "CreditNote" {
		schema = creditNote
	}
	s, err := schema()
	if err != nil {
		panic("dk: " + err.Error())
	}
	s.Run(c, root, all)
}

// Catalog lists the rules of the OIOUBL schematron, in schematron order,
// the invoice first, with their English messages. The list is built on
// first use; the caller must not modify it.
func Catalog() []rules.RuleInfo { return catalog() }

var catalog = sync.OnceValue(func() []rules.RuleInfo { return slices.Clip(schematronCatalog) })
