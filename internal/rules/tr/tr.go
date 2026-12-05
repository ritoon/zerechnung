// Package tr implements the rules of UBL-TR 1.2.1, the Turkish profile of
// UBL 2.1 of the e-Fatura and e-Arşiv invoices, as the UBL-TR schematron
// of the Turkish Revenue Administration (Gelir İdaresi Başkanlığı, GİB)
// publishes them: the schematron of 21 August 2026, whose history ends on
// 1 July 2026, in the e-Fatura package of the GİB (e-FaturaPaketi
// (29).zip, listed on ebelge.gib.gov.tr/efaturamevzuat.html).
//
// The schematron checks every document of the e-Fatura system, each in its
// pattern: the envelope (StandardBusinessDocument and its package), the
// invoice, the application response, the despatch and receipt advices and
// the messages that open and close the user accounts. The package applies
// to a UBL-TR invoice (an Invoice whose customization identifier is TR1.2
// or TR1.2.1, see package ubltr) the pattern of the invoice, with the code
// lists and the abstract rules it extends, and the nine rules that the
// schematron declares outside any pattern, which check the dates of issue
// and the country, currency, unit, channel and MIME codes of the whole
// document. The rules of the envelope, which the GİB applies to the
// invoices it carries, are outside the package: the variables of the
// schematron that read the envelope (the sender and the receiver) are
// empty, and the rules that compare the parties of the invoice with them
// pass, as they do when no envelope gives them.
//
// # Rules
//
// The assertions of the schematron have no identifier: each takes that of
// the abstract rule of UBL-TR_Common_Schematron.xml that holds it
// (ProfileIDCheck, InvoiceTypeCodeCheck, TaxExemptionReasonCodeCheck…),
// so that the assertions of an abstract rule are reported under its
// identifier, each with its message. Every rule is an error, as the
// schematron gives them no flag. The messages are those of the schematron,
// in Turkish.
//
// The schematron takes a parameter, type, which the e-Arşiv applications
// set to earchive (Açıklamalar.txt of the schematron): the scenario of the
// invoice (cbc:ProfileID) must then be EARSIVFATURA, which the e-Fatura
// system refuses otherwise. The package sets it to earchive for an invoice
// whose scenario is EARSIVFATURA, and leaves it unset, as the e-Fatura
// system does, for any other.
//
// The schematron is reproduced as published, with its slips, as the
// stylesheet that the skeleton of ISO Schematron compiles from it applies
// it. ISO Schematron gives no meaning to a rule outside any pattern: the
// skeleton puts the nine rules in the mode of the first pattern of the
// schema (codes, the code lists), and applies them with it, before the
// pattern of the invoice; the package does the same. The rule of the dates
// of issue (TimeCheck) compares them with the current date, in UTC. In the
// pattern of the invoice, the second rule whose context is
// inv:Invoice/cac:TaxTotal/cbc:TaxAmount is never applied, as the first
// matches the same elements.
//
// # Evaluation
//
// The rules are not rewritten one by one: rules_gen.go reproduces the
// schematron as the GİB publishes it (see gen), and package
// internal/schematron evaluates its contexts, variables and tests with an
// interpreter of the subset of XPath 2.0 they use, with the semantics of an
// XSLT 2.0 processor.
package tr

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

// part is an element of the body of a rule: an assertion, or an abstract
// rule that the rule extends, whose parts it takes in its place.
type part struct {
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

// abstract is an abstract rule of the schematron, whose parts the rules
// that extend it take.
type abstract struct {
	ID   string
	Body []part
}

// document is the schematron: its prefixes and their namespaces, its
// variables and its patterns, in order.
type document struct {
	namespaces [][2]string
	lets       []let
	patterns   []pattern
}

// nsCBC is the namespace of the basic components of UBL 2.1.
const nsCBC = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"

// compile expands the abstract rules of d and compiles it, with the code
// lists and the variables of d as global variables, the variable type set
// to typ when it is not empty.
func compile(d *document, typ string) (*schematron.Schema, error) {
	pats := make([]schematron.Pattern, len(d.patterns))
	for i, p := range d.patterns {
		pats[i] = schematron.Pattern{ID: p.ID, Rules: make([]schematron.Rule, len(p.Rules))}
		for j, r := range p.Rules {
			pats[i].Rules[j] = expand(r)
		}
	}
	lets := slices.Clone(d.lets)
	if typ != "" {
		for i := range lets {
			if lets[i].Name == "type" {
				lets[i].Value = "'" + typ + "'"
			}
		}
	}
	ns := make(map[string]string, len(d.namespaces))
	for _, n := range d.namespaces {
		ns[n[0]] = n[1]
	}
	s, err := schematron.CompileWithGlobals(ns, slices.Concat(codelists, lets), pats)
	if err != nil {
		return nil, err
	}
	// The schematron declares no query binding: the stylesheet that the
	// skeleton of ISO Schematron compiles from it is of version 1.0, which
	// an XSLT 2.0 processor runs in XPath 1.0 compatibility mode.
	s.Compat = true
	return s, nil
}

// expand returns the rule r of the interpreter: its assertions, those of
// the abstract rules it extends in their place.
func expand(r rule) schematron.Rule {
	out := schematron.Rule{Context: r.Context}
	var walk func(body []part)
	walk = func(body []part) {
		for _, p := range body {
			if p.Assert != nil {
				out.Asserts = append(out.Asserts, *p.Assert)
				continue
			}
			walk(abstractBody(p.Extends))
		}
	}
	walk(r.Body)
	return out
}

// abstractBody returns the parts of the abstract rule id, nil when the
// schematron has none of that identifier.
func abstractBody(id string) []part {
	for _, a := range abstractRules {
		if a.ID == id {
			return a.Body
		}
	}
	return nil
}

var (
	efatura  = sync.OnceValues(func() (*schematron.Schema, error) { return compile(&invoiceSchema, "") })
	earchive = sync.OnceValues(func() (*schematron.Schema, error) { return compile(&invoiceSchema, "earchive") })
)

func all(string) bool { return true }

// isEarchive reports whether the scenario of the invoice root (its
// cbc:ProfileID, white space trimmed) is EARSIVFATURA.
func isEarchive(root *xmltree.Node) bool {
	for _, ch := range root.Children {
		if ch.Name == "ProfileID" && ch.Space == nsCBC && strings.TrimSpace(ch.Text) == "EARSIVFATURA" {
			return true
		}
	}
	return false
}

// Check applies the rules of the UBL-TR schematron that check an invoice
// (see the package documentation) to root, the root element of a UBL-TR invoice, with the parameter type set
// to earchive when its scenario (cbc:ProfileID, white space trimmed) is
// EARSIVFATURA. c.Doc may be nil.
func Check(c *rules.Checker, root *xmltree.Node) {
	schema := efatura
	if isEarchive(root) {
		schema = earchive
	}
	s, err := schema()
	if err != nil {
		panic("tr: " + err.Error())
	}
	s.Run(c, root, all)
}

// Catalog lists the rules of the UBL-TR schematron that check an invoice,
// in schematron order, one per abstract rule, with the
// Turkish messages of its assertions. The list is built on first use; the
// caller must not modify it.
func Catalog() []rules.RuleInfo { return catalog() }

var catalog = sync.OnceValue(func() []rules.RuleInfo { return slices.Clip(schematronCatalog) })
