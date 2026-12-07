// Package schema checks the structure of an invoice against its XML schema:
// a CII invoice against the schema of its profile, a UBL invoice against the
// OASIS UBL 2.1 schema of its document (Invoice or CreditNote), a FatturaPA
// document against the FatturaPA 1.2 schema, a Facturae document against
// the Facturae schema of its version, an ebInterface document against the
// ebInterface schema of its version, a Finvoice document against the
// Finvoice schema of its version, a TEAPPSXML document against the
// TEAPPSXML 3.0 invoice schema of Tieto, an Estonian e-invoice (e-arve)
// against the schema 1.2.EN of ITL, a status of the life cycle of a
// French invoice (CDAR message) against the CDAR D22B schema, a report
// of the French e-reporting (flux 10) against its schema, the invoice data
// of the Hungarian Online Számla system against its schema 3.0, a
// Slovenian e-SLOG invoice against the schema 2.0 of GZS, a Czech ISDOC
// invoice against the schema 6.0.2, a Polish structured invoice against the
// schema of the logical structure FA(3), and a Turkish UBL-TR invoice
// against the UBL-TR 1.2.1 schema of the GİB. It checks the allowed
// elements, their order, cardinalities, attributes, namespaces and simple
// types, and the identity constraints of the ISDOC schema.
//
// The schemas are compiled ahead of time by the generator in ./gen, so
// validation needs no schema engine and does not allocate while the document
// is valid:
//
//   - tables_gen.go holds the schemas of the five Factur-X profiles
//     (MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED). Types that are
//     identical in several profiles are shared. The EN 16931 schema applies
//     to an EN 16931 invoice that is the XML of a Factur-X PDF
//     (rules.Doc.Hybrid). PEPPOL invoices are checked against the EN 16931
//     schema and EXTENDED-CTC-FR invoices against the EXTENDED schema. An
//     invoice whose profile is unknown is checked against the EXTENDED
//     schema, the most permissive, with a warning.
//   - cii_d16b_tables_gen.go holds the complete UN/CEFACT CII D16B schema
//     of the KoSIT validator configuration for XRechnung 3.0.2, against
//     which XRECHNUNG invoices are checked, as KoSIT does, and so are the
//     EN 16931 invoices that are not the XML of a Factur-X PDF: D16B is the
//     schema of the CEN syntax binding (EN 16931-3-3), and their
//     specification identifier, urn:cen.eu:en16931:2017, says nothing more
//     than "EN 16931 without a CIUS" (see rules.Doc.FacturX). It accepts the
//     elements of D16B outside the EN 16931 data set, which the EN 16931
//     syntax rules (CII-SR) report with the severities of the CEN or KoSIT
//     artefacts, and it allows a single ram:InvoiceReferencedDocument,
//     where the Factur-X schema allows several.
//   - ubl_tables_gen.go holds the UBL 2.1 schemas of Invoice and CreditNote
//     (the runtime schemas of the OASIS package), and the schema of the
//     Croatian extension HRFISK20Data (CIUS-HR and EXT-HR 2025) of the
//     package "UBL2.1 eRačun" of the Croatian tax administration. The UBL
//     extensions (ext:ExtensionContent, a lax wildcard) are validated as
//     lax: an element in the namespace of the Croatian extension against
//     its schema, where an element that the schema does not declare is not
//     allowed, as in the package of the tax administration, whose
//     ExtensionContent holds only HRFISK20Data or the UBL signature; the
//     content of the elements of the other namespaces is not checked, only
//     their namespace and number are.
//   - fatturapa_tables_gen.go holds the FatturaPA 1.2.4 schema of the
//     Agenzia delle Entrate, which accepts the FPA12 and FPR12 documents. It
//     differs from the schema 1.2.3, in force until 10/01/2027, only by the
//     tax regime RF21. The content of the XML signature (ds:Signature) is
//     not checked.
//   - facturae_tables_gen.go holds the schemas of the Spanish Facturae
//     format, versions 3.2, 3.2.1 and 3.2.2, against which CheckFacturae
//     checks a Facturae document. The XML signature (ds:Signature) and the
//     content of the Extensions elements are not checked.
//   - ebinterface_tables_gen.go holds the schemas of the Austrian
//     ebInterface format, versions 4.3, 5.0, 6.0 and 6.1, against which
//     CheckEbInterface checks an ebInterface document. The attributes of 4.3
//     are qualified, with the namespace of the document. Its XML signature
//     (ds:Signature) and its extension elements (namespace ext) are not
//     checked, nor is the content of the Custom elements of 5.0 and later.
//   - finvoice_tables_gen.go and finvoice201_tables_gen.go hold the
//     Finvoice 3.0 and 2.01 schemas of Finanssiala, the Finnish format,
//     against which CheckFinvoice checks a Finvoice document (root Finvoice,
//     in no namespace) of the version its attribute Version gives. The
//     content of ExternalSpecificationDetails is not checked.
//   - teappsxml_tables_gen.go holds the TEAPPSXML 3.0 invoice schema of
//     Tieto (teappsxmlv30_schema_invoices.xsd, encoded in ISO-8859-1),
//     against which CheckTEAPPSXML checks a document (root INVOICE_CENTER,
//     in no namespace). The text of its amounts, declared as mixed content
//     without child element, is checked as a string, and the content of
//     PAYMENT_CONTROL, which the schema leaves untyped, is not checked.
//   - earve_tables_gen.go holds the schema of the Estonian e-invoice
//     (e-arve), version 1.2.EN of ITL, against which CheckEArve checks a
//     file (root E_Invoice, in no namespace). The content of the extension
//     records (CustomContent, a wildcard of any namespace, skip), where the
//     blocks of the EN extension go, is not checked.
//   - cdar_tables_gen.go holds the UN/CEFACT Cross Domain Acknowledgement
//     and Response D22B schema of the FNFE-MPE France_RFE package 1.4.0.04
//     (CDAR/1xsd-CDAR_D22B_uncoupled), against which CheckCDAR checks a
//     status of the life cycle of a French invoice (CDV), the first of the
//     two steps of its control (the schematron BR-FR-CDV follows). The
//     schema is uncoupled: the code lists are checked by the schematron.
//   - ereporting_tables_gen.go holds the schemas of the French e-reporting
//     (flux 10) of the FNFE-MPE France_RFE package 1.4.0.04, against which
//     CheckEReporting checks a report (root Report, in no namespace).
//   - onlineszamla_tables_gen.go holds the schemas of the invoice data of
//     the Hungarian Online Számla 3.0 system of the NAV (invoiceData.xsd
//     with invoiceBase.xsd and common.xsd), against which CheckOnlineSzamla
//     checks an InvoiceData document.
//   - eslog_tables_gen.go holds the schema of the Slovenian e-SLOG 2.0
//     invoice of the Chamber of Commerce and Industry of Slovenia
//     (eSLOG20_INVOIC_v200.xsd, documentation of August 2020), against which
//     CheckESLOG checks an invoice (root Invoice, namespace urn:eslog:2.00).
//     Its decimal types are unions, and the maxOccurs of its segment groups
//     go up to 9999999. The XML signature (ds:Signature) is not checked.
//   - isdoc_tables_gen.go holds the schema of the Czech ISDOC 6.0.2
//     invoice (isdoc-invoice-dsig-6.0.2.xsd, which redefines the group
//     Signature of isdoc-invoice-6.0.2.xsd as a ds:Signature element),
//     against which CheckISDOC checks an invoice (root Invoice, namespace
//     http://isdoc.cz/namespace/2013), and its identity constraints
//     (xs:unique, xs:key, xs:keyref), compiled into a table that the
//     validator evaluates on the root. The XML signatures (ds:Signature)
//     are not checked.
//   - ksef_tables_gen.go holds the schemas of the logical structures FA(3)
//     of the Polish structured invoice (KSeF) and FA_RR(1) of the VAT RR
//     invoice, of the Ministry of Finance, with their domain types, against
//     which CheckKSeF checks a Faktura document of either namespace.
//     Its content models nest groups (choices of sequences that hold
//     choices, optional sequences with required elements): their elements
//     are flattened into the sequence of the type, and a tree of groups
//     (models) checks which of them appear together.
//   - ubltr_tables_gen.go holds the UBL-TR 1.2.1 schema of the Invoice
//     document of the Turkish Revenue Administration (GİB), for the
//     e-Fatura and e-Arşiv invoices, against which CheckUBLTR checks an
//     invoice. UBL-TR restricts UBL 2.1 under its names and namespaces
//     (fewer elements, more of them required, such as the UBL extension
//     that holds the XML signature): its types are those of a schema set of
//     their own. The content of the UBL extensions is not checked.
//
// EXTENDED-CTC-FR invoices keep the Factur-X EXTENDED schema although the
// FNFE-MPE package validates them against the complete CII D22B schema: the
// EXTENDED schema is included in D22B (TestSchemaInclusion checks it on the
// D22B tables, compiled for the tests only), so every invoice it accepts
// passes the FNFE schema, and the FNFE EXTENDED-CTC-FR schematron restricts
// D22B back to the EXTENDED data set, partly with fatal rules (CII-SR-009,
// CII-SR-477 to 494...) that the D22B schema alone would let through.
package schema

//go:generate go run ./gen -o tables_gen.go ${FX_XSD_DIR}
//go:generate go run ./gen -cii D16B -o cii_d16b_tables_gen.go
//go:generate go run ./gen -cii D22B -o cii_d22b_tables_gen_test.go
//go:generate go run ./gen -ubl -o ubl_tables_gen.go
//go:generate go run ./gen -fatturapa -o fatturapa_tables_gen.go
//go:generate go run ./gen -facturae -o facturae_tables_gen.go
//go:generate go run ./gen -ebinterface -o ebinterface_tables_gen.go
//go:generate go run ./gen -finvoice 3.0 -o finvoice_tables_gen.go
//go:generate go run ./gen -finvoice 2.01 -o finvoice201_tables_gen.go
//go:generate go run ./gen -cdar -o cdar_tables_gen.go
//go:generate go run ./gen -ereporting -o ereporting_tables_gen.go
//go:generate go run ./gen -onlineszamla -o onlineszamla_tables_gen.go
//go:generate go run ./gen -ksef -o ksef_tables_gen.go

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Rule identifiers.
const (
	RuleProfile          = "XSD-PROFILE"           // unknown profile: checked against EXTENDED (warning)
	RuleRoot             = "XSD-ROOT"              // the root element is not the one of the schema
	RuleNamespace        = "XSD-NAMESPACE"         // element in the wrong namespace
	RuleUnexpected       = "XSD-UNEXPECTED"        // element not allowed in its parent
	RuleOrder            = "XSD-ORDER"             // element allowed in its parent, but misplaced
	RuleMissing          = "XSD-MISSING"           // required element missing
	RuleCount            = "XSD-COUNT"             // element repeated more than allowed
	RuleAttribute        = "XSD-ATTRIBUTE"         // attribute not declared
	RuleAttributeMissing = "XSD-ATTRIBUTE-MISSING" // required attribute missing
	RuleType             = "XSD-TYPE"              // value not valid for its simple type
	RuleText             = "XSD-TEXT"              // text in an element that only holds elements
	RuleIdentity         = "XSD-IDENTITY"          // identity constraint (xs:unique, xs:key, xs:keyref) violated
)

// Catalog lists the rules implemented by this package.
var Catalog = []rules.RuleInfo{
	{ID: RuleProfile, Severity: rules.Warning, Description: "The profile (BT-24) is unknown: the structure is checked against the EXTENDED schema, the most permissive."},
	{ID: RuleRoot, Severity: rules.Error, Description: "The root element shall be rsm:CrossIndustryInvoice (CII), Invoice or CreditNote (UBL 2.1), p:FatturaElettronica (FatturaPA), Facturae in the namespace of Facturae 3.2, 3.2.1 or 3.2.2, Invoice in the namespace of ebInterface 4.3, 5.0, 6.0 or 6.1, Finvoice in no namespace, INVOICE_CENTER in no namespace (TEAPPSXML 3.0), E_Invoice in no namespace (Estonian e-invoice), rsm:CrossDomainAcknowledgementAndResponse (CDAR), Report in no namespace (French e-reporting), InvoiceData in the namespace of Online Számla 3.0, Invoice in the namespace urn:eslog:2.00 (e-SLOG 2.0), Invoice in the namespace http://isdoc.cz/namespace/2013 (ISDOC 6.0.2), Faktura in the namespace of KSeF FA(3) or FA_RR(1), or Invoice in the namespace of UBL 2.1 (UBL-TR)."},
	{ID: RuleNamespace, Severity: rules.Error, Description: "Each element shall be in the namespace defined by the schema (rsm, ram, udt or qdt in CII and CDAR; cac, cbc or ext in UBL, hrextac in the Croatian extension; none below the root in FatturaPA and Facturae, the namespace of the version in ebInterface, none at all in Finvoice, in TEAPPSXML, in an e-arve file and in an e-reporting report, data or base in Online Számla, urn:eslog:2.00 in e-SLOG and http://isdoc.cz/namespace/2013 in ISDOC, ds for their signatures, the namespace of FA(3) or FA_RR(1) in a KSeF invoice)."},
	{ID: RuleUnexpected, Severity: rules.Error, Description: "Each element shall be allowed in its parent by the schema (for CII, the schema of the profile; the CII D16B schema for XRECHNUNG, and for EN 16931 outside a Factur-X PDF)."},
	{ID: RuleOrder, Severity: rules.Error, Description: "Child elements shall appear in the order defined by the schema."},
	{ID: RuleMissing, Severity: rules.Error, Description: "Elements required by the schema (minOccurs > 0) shall be present."},
	{ID: RuleCount, Severity: rules.Error, Description: "An element shall not occur more often than allowed by the schema (maxOccurs)."},
	{ID: RuleAttribute, Severity: rules.Error, Description: "Only the attributes declared by the schema are allowed, qualified when the schema qualifies them (ebInterface 4.3)."},
	{ID: RuleAttributeMissing, Severity: rules.Error, Description: "Attributes required by the schema shall be present."},
	{ID: RuleType, Severity: rules.Error, Description: "Element and attribute values shall match their simple type (xs:decimal, xs:double, xs:boolean, xs:base64Binary, xs:date, xs:time, xs:dateTime, xs:language, enumerations, fixed values, lengths, patterns, bounds)."},
	{ID: RuleText, Severity: rules.Error, Description: "Elements whose content is made of elements shall not contain text."},
	{ID: RuleIdentity, Severity: rules.Error, Description: "The identity constraints of the schema shall hold (ISDOC 6.0.2: the id attributes of the order, delivery note, original document and contract references are unique, the ref attribute of a reference of an invoice line is the id of a reference of the invoice, and each invoice line has an ID, unique in the invoice)."},
}

// simpleKind is the lexical space checked for a simple type.
type simpleKind uint8

const (
	kString   simpleKind = iota // xs:string, xs:token and other unconstrained string types
	kDecimal                    // xs:decimal
	kInteger                    // xs:integer and its derived types
	kBoolean                    // xs:boolean
	kBase64                     // xs:base64Binary
	kDate                       // xs:date
	kTime                       // xs:time
	kDateTime                   // xs:dateTime
	kDouble                     // xs:double and xs:float
)

// contentKind is the content model of a complex type.
type contentKind uint8

const (
	contentEmpty    contentKind = iota // no element, no text
	contentElements                    // a sequence or a choice of elements
	contentSimple                      // text of a simple type, with attributes
	contentAny                         // elements matching a wildcard (xs:any), content not checked
	contentSkip                        // element of a schema that is not compiled (ds:Signature): attributes and content not checked
)

// unbounded is the maxOccurs value meaning "unbounded". The maxOccurs of a
// choice or a wildcard is at most 254; that of an element may be larger, but
// not 255.
const unbounded = 255

// Profiles of the tables, from the smallest to the largest.
const (
	pMinimum = iota
	pBasicWL
	pBasic
	pEN16931
	pExtended
	numProfiles
)

var profileNames = [numProfiles]string{"MINIMUM", "BASIC WL", "BASIC", "EN 16931", "EXTENDED"}

// ctype is a compiled element type.
type ctype struct {
	name       string // type name, with the conventional prefix ("ram:TradePartyType")
	content    contentKind
	choice     bool   // the elements form a choice rather than a sequence
	min, max   uint16 // occurrences of the choice, or of the wildcard
	simple     simpleKind
	other      uint8  // wildcard: index in namespaces of the namespace excluded by ##other
	anyNS      bool   // wildcard: every namespace is admitted (##any), other is unused
	facets     uint16 // index in facetTable, 0 = none
	simpleName string // name of the simple type, for messages
	first, n   uint16 // particles[first : first+n]
	afirst, an uint16 // attributes[afirst : afirst+an]
	// attrNS is the index in namespaces of the namespace of the attributes,
	// when they are qualified (ebInterface 4.3); 0 = unqualified.
	attrNS   uint8
	profiles uint8 // bit mask of the profiles using this type
	// alternatives[altFirst : altFirst+altN] are the choices of sequences
	// that the generator flattened into the sequence of the type.
	altFirst, altN uint16
	// model is the index plus one of the root of the groups that nest in
	// the content model of the type, in models (FA(3)); 0 = none.
	model uint16
	def   string // default value of the element, checked when it is empty
}

// alternative is one sequence of a choice nested in the sequence of a type
// (xs:choice of xs:sequence, as in the Anagrafica of FatturaPA:
// Denominazione, or Nome and Cognome). Its particles, first to first+n-1
// in the particles of the type, are flattened into the sequence with
// minOccurs 0; need has the bit i set when particle first+i is required in
// the alternative. Exactly one alternative of each group must be present.
type alternative struct {
	group, first, n, need uint8
}

// model is a group of a content model whose groups nest (FA(3)): a
// sequence or a choice of items, modelItems[first : first+n]. The particles
// of the groups are flattened into the sequence of the type, which checks
// their order and their number; the groups check which of them may and
// must appear together.
type model struct {
	choice, optional bool
	first, n         uint16
}

// modelItem is an item of a model: a particle of the type (index relative
// to its first particle), which its group requires or not, or a group
// (index in models).
type modelItem struct {
	group    bool
	index    uint16
	required bool
}

// identityKind is the kind of an identity constraint.
type identityKind uint8

const (
	identityUnique identityKind = iota // xs:unique: the values of the fields present are distinct
	identityKey                        // xs:key: every field is present, and the values are distinct
	identityKeyref                     // xs:keyref: the value of every field present is one of the referred constraint
)

// identity is an identity constraint of a root element (ISDOC): its
// selector is a path of child elements, from the root, whose local names
// are selector, in the namespace ns; its field is a child element of the
// element selected, in the same namespace, or its unqualified attribute
// when attr is set. A keyref refers to the key or unique constraint refer
// of the same table.
type identity struct {
	kind     identityKind
	name     string
	refer    uint8
	ns       uint8 // index in namespaces
	selector []string
	field    string
	attr     bool
}

// particle is a child element of a type.
type particle struct {
	name string
	ns   uint8  // index in namespaces
	typ  uint16 // index in types
	min  uint8
	max  uint32 // unbounded for maxOccurs="unbounded"
}

// attribute is an attribute declaration.
type attribute struct {
	name     string
	kind     simpleKind
	facets   uint16
	required bool
}

// facets restrict a simple type.
type facets struct {
	enum           []string
	patterns       []string
	minLen, maxLen int // -1 = none
	collapse       bool
	// minIncl and maxIncl are the inclusive bounds of a decimal, integer or
	// date type ("" = none).
	minIncl, maxIncl string
	// minExcl and maxExcl are the exclusive bounds of a decimal, integer
	// or date type ("" = none).
	minExcl, maxExcl string
	// fraction is fractionDigits + 1 and total is totalDigits, of a decimal
	// type, or totalDigits of an integer type (0 = none).
	fraction, total int
	// union lists the facets of the member types of a union (e-SLOG): a
	// value is valid when one of them admits it. The members are of the
	// kind of the union.
	union []uint16
}

// tables is a compiled schema set: the Factur-X profiles or UBL 2.1.
type tables struct {
	namespaces []string
	types      []ctype
	particles  []particle
	attributes []attribute
	facetTable []facets
	regexps    []atomic.Pointer[[]*regexp.Regexp] // patterns of facetTable, compiled on first use
	profiles   bool                               // types carry the profiles using them (Factur-X)
	// alternatives of the choices nested in sequences (FatturaPA).
	alts []alternative
	// models and modelItems are the groups that nest in content models
	// (FA(3)).
	models     []model
	modelItems []modelItem
	// extensions are the global elements of the extension schemas, which a
	// wildcard admits with their content checked (UBL: the Croatian
	// extension).
	extensions []particle
}

func newTables(ns []string, ts []ctype, ps []particle, as []attribute, fs []facets, profiles bool) *tables {
	return &tables{namespaces: ns, types: ts, particles: ps, attributes: as, facetTable: fs, profiles: profiles,
		regexps: make([]atomic.Pointer[[]*regexp.Regexp], len(fs))}
}

// patterns returns the compiled patterns of the facets fi, compiled on
// first use. Two goroutines may compile them at once: either result is
// kept.
func (t *tables) patterns(fi uint16) []*regexp.Regexp {
	if res := t.regexps[fi].Load(); res != nil {
		return *res
	}
	var res []*regexp.Regexp
	for _, p := range t.facetTable[fi].patterns {
		res = append(res, regexp.MustCompile("^(?:"+p+")$"))
	}
	t.regexps[fi].Store(&res)
	return res
}

// The tables of each schema set are built on first use: a program that
// reads only CII invoices does not pay for those of UBL, FatturaPA and
// Facturae, and nothing is built at initialization.
var (
	ciiTables = sync.OnceValue(func() *tables {
		return newTables(namespaces[:], types[:], particles[:], attributes[:], facetTable[:], true)
	})
	d16bTables = sync.OnceValue(func() *tables {
		return newTables(d16bNamespaces[:], d16bTypes[:], d16bParticles[:], d16bAttributes[:], d16bFacetTable[:], false)
	})
	ublTables = sync.OnceValue(func() *tables {
		t := newTables(ublNamespaces[:], ublTypes[:], ublParticles[:], ublAttributes[:], ublFacetTable[:], false)
		t.extensions = ublExtensions[:]
		return t
	})
	fpaTables = sync.OnceValue(func() *tables {
		t := newTables(fpaNamespaces[:], fpaTypes[:], fpaParticles[:], fpaAttributes[:], fpaFacetTable[:], false)
		t.alts = fpaAlternatives[:]
		return t
	})
	facturaeTables = sync.OnceValue(func() *tables {
		t := newTables(facturaeNamespaces[:], facturaeTypes[:], facturaeParticles[:], facturaeAttributes[:], facturaeFacetTable[:], false)
		t.alts = facturaeAlternatives[:]
		return t
	})
	ebInterfaceTables = sync.OnceValue(func() *tables {
		t := newTables(ebInterfaceNamespaces[:], ebInterfaceTypes[:], ebInterfaceParticles[:], ebInterfaceAttributes[:], ebInterfaceFacetTable[:], false)
		t.alts = ebInterfaceAlternatives[:]
		return t
	})
	cdarTables = sync.OnceValue(func() *tables {
		return newTables(cdarNamespaces[:], cdarTypes[:], cdarParticles[:], cdarAttributes[:], cdarFacetTable[:], false)
	})
	ereportingTables = sync.OnceValue(func() *tables {
		return newTables(ereportingNamespaces[:], ereportingTypes[:], ereportingParticles[:], ereportingAttributes[:], ereportingFacetTable[:], false)
	})
	ksefTables = sync.OnceValue(func() *tables {
		t := newTables(ksefNamespaces[:], ksefTypes[:], ksefParticles[:], ksefAttributes[:], ksefFacetTable[:], false)
		t.models, t.modelItems = ksefModels[:], ksefModelItems[:]
		return t
	})
	onlineSzamlaTables = sync.OnceValue(func() *tables {
		t := newTables(onlineSzamlaNamespaces[:], onlineSzamlaTypes[:], onlineSzamlaParticles[:], onlineSzamlaAttributes[:], onlineSzamlaFacetTable[:], false)
		t.alts = onlineSzamlaAlternatives[:]
		return t
	})
)

// profileIndex returns the Factur-X schema used for an invoice profile. The
// writer places the elements of an XRECHNUNG invoice by the EN 16931 schema
// (see Root), whose content models are those of D16B, in the same order.
func profileIndex(p invoice.Profile) int {
	switch p {
	case invoice.ProfileMinimum:
		return pMinimum
	case invoice.ProfileBasicWL:
		return pBasicWL
	case invoice.ProfileBasic:
		return pBasic
	case invoice.ProfileEN16931, invoice.ProfileXRechnung, invoice.ProfilePeppol, invoice.ProfilePeppolSelfBilling, invoice.ProfileNLCIUS, invoice.ProfileCIUSIT, invoice.ProfileCIUSPT, invoice.ProfileCIUSRO, invoice.ProfileCIUSHR, invoice.ProfileCIUSRS:
		return pEN16931
	}
	return pExtended
}

// ciiSchema returns the schema the CII invoice d is checked against: the
// tables, the root element and, for the Factur-X tables, the index of the
// profile. An XRECHNUNG invoice and an EN 16931 invoice that is not the XML
// of a Factur-X PDF (d.FacturX) are checked against the complete CII D16B
// schema, the schema of the CEN syntax binding, as the KoSIT validator does.
func ciiSchema(d *rules.Doc) (*tables, *particle, int) {
	if d.Profile == invoice.ProfileXRechnung || d.Profile == invoice.ProfileEN16931 && !d.FacturX() {
		return d16bTables(), &d16bRoots[0], 0
	}
	i := profileIndex(d.Profile)
	return ciiTables(), &roots[i], i
}

// Version returns the version of the Factur-X schemas the tables were
// generated from.
func Version() string { return schemaVersion }

// D16BVersion returns the version of the complete UN/CEFACT CII schema
// XRECHNUNG invoices, and EN 16931 invoices outside a Factur-X PDF, are
// checked against ("D16B").
func D16BVersion() string { return d16bSchemaVersion }

// UBLVersion returns the version of the UBL schemas the tables were
// generated from.
func UBLVersion() string { return ublSchemaVersion }

// FatturaPAVersion returns the version of the FatturaPA schema the tables
// were generated from.
func FatturaPAVersion() string { return fpaSchemaVersion }

// FatturaPAEnumeration returns the values of the simple type name of the
// FatturaPA schema ("TipoDocumentoType"), or nil when the schema has no
// such type or the type is not an enumeration. The caller owns the slice.
func FatturaPAEnumeration(name string) []string {
	for i := range fpaTypes {
		t := &fpaTypes[i]
		if t.name == "p:"+name && t.content == contentSimple && t.facets != 0 {
			return append([]string(nil), fpaFacetTable[t.facets].enum...)
		}
	}
	return nil
}

// CheckFatturaPA validates the structure of root, a FatturaPA document,
// against the FatturaPA 1.2 schema and records the findings in c.Report.
// c.Doc may be nil.
func CheckFatturaPA(c *rules.Checker, root *xmltree.Node) {
	v := validator{c: c, t: fpaTables()}
	r := &fpaRoots[0]
	if root.Name != r.name || root.Space != fpaNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected FatturaElettronica in namespace %q",
			display(root), root.Space, fpaNamespaces[r.ns])
		return
	}
	v.element(root, &fpaTypes[r.typ])
}

// FacturaeVersion returns the latest version of the Facturae schemas the
// tables were generated from ("3.2.2"); the tables also hold the earlier
// versions 3.2 and 3.2.1.
func FacturaeVersion() string { return facturaeSchemaVersion }

// FacturaeVersions lists the namespaces of the Facturae versions the tables
// hold, with their version: 3.2, 3.2.1 and 3.2.2.
func FacturaeVersions() map[string]string {
	return map[string]string{
		facturaeNamespaces[facturaeRoots[0].ns]: "3.2",
		facturaeNamespaces[facturaeRoots[1].ns]: "3.2.1",
		facturaeNamespaces[facturaeRoots[2].ns]: "3.2.2",
	}
}

// CheckFacturae validates the structure of a Facturae document against the
// schema of its version, given by the namespace of its root element
// (Facturae 3.2, 3.2.1 or 3.2.2), and records the findings in c.Report. The
// XML signature (ds:Signature) and the content of the Extensions elements
// are not checked.
func CheckFacturae(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: facturaeTables()}
	for i := range facturaeRoots {
		r := &facturaeRoots[i]
		if root.Name == r.name && root.Space == facturaeNamespaces[r.ns] {
			v.element(root, &facturaeTypes[r.typ])
			return
		}
	}
	c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Facturae in the namespace of Facturae 3.2, 3.2.1 or 3.2.2 (%q)",
		display(root), root.Space, facturaeNamespaces[facturaeRoots[len(facturaeRoots)-1].ns])
}

// EbInterfaceVersion returns the latest version of the ebInterface schemas
// the tables were generated from ("6.1"); the tables also hold the earlier
// versions 4.3, 5.0 and 6.0.
func EbInterfaceVersion() string { return ebInterfaceSchemaVersion }

// ebInterfaceVersions are the versions of the roots of the ebInterface
// tables, in their order.
var ebInterfaceVersions = [len(ebInterfaceRoots)]string{"4.3", "5.0", "6.0", "6.1"}

// EbInterfaceVersions lists the namespaces of the ebInterface versions the
// tables hold, with their version: 4.3, 5.0, 6.0 and 6.1.
func EbInterfaceVersions() map[string]string {
	m := make(map[string]string, len(ebInterfaceRoots))
	for i, r := range ebInterfaceRoots {
		m[ebInterfaceNamespaces[r.ns]] = ebInterfaceVersions[i]
	}
	return m
}

// CheckEbInterface validates the structure of an ebInterface document
// against the schema of its version, given by the namespace of its root
// element (ebInterface 4.3, 5.0, 6.0 or 6.1), and records the findings in
// c.Report. The XML signature (ds:Signature) and the extension elements of
// 4.3, and the content of the Custom elements of the later versions, are
// not checked.
func CheckEbInterface(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: ebInterfaceTables()}
	for i := range ebInterfaceRoots {
		r := &ebInterfaceRoots[i]
		if root.Name == r.name && root.Space == ebInterfaceNamespaces[r.ns] {
			v.element(root, &ebInterfaceTypes[r.typ])
			return
		}
	}
	c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Invoice in the namespace of ebInterface 4.3, 5.0, 6.0 or 6.1 (%q)",
		display(root), root.Space, ebInterfaceNamespaces[ebInterfaceRoots[len(ebInterfaceRoots)-1].ns])
}

// CDARVersion returns the version of the CDAR schema the tables were
// generated from ("D22B").
func CDARVersion() string { return cdarSchemaVersion }

// CheckCDAR validates the structure of root, a CDAR message (a status of
// the life cycle of a French invoice), against the CDAR D22B schema of the
// FNFE-MPE and records the findings in c.Report. c.Doc may be nil.
func CheckCDAR(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	t := cdarTables()
	r := &cdarRoots[0]
	if root.Name != r.name {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s, expected rsm:%s", display(root), r.name)
		return
	}
	if root.Space != t.namespaces[r.ns] {
		c.Fail(RuleNamespace, rules.Error, root, "%s is in namespace %q, expected %q", display(root), root.Space, t.namespaces[r.ns])
	}
	v := validator{c: c, t: t}
	v.element(root, &t.types[r.typ])
}

// EReportingVersion returns the version of the France_RFE package whose
// e-reporting schemas the tables were generated from ("1.4.0.04").
func EReportingVersion() string { return ereportingSchemaVersion }

// CheckEReporting validates the structure of root, a report of the French
// e-reporting (flux 10), against the schemas of France_RFE, and records the
// findings in c.Report. c.Doc may be nil.
func CheckEReporting(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: ereportingTables()}
	r := &ereportingRoots[0]
	if root.Name != r.name || root.Space != ereportingNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Report in no namespace",
			display(root), root.Space)
		return
	}
	v.element(root, &ereportingTypes[r.typ])
}

// KSeFVersion returns the version of the schema of the Polish structured
// invoice the tables were generated from ("FA(3)"); the tables also hold
// the schema of the VAT RR invoice FA_RR(1).
func KSeFVersion() string { return ksefSchemaVersion }

// CheckKSeF validates the structure of root, a Polish structured invoice of
// the logical structure FA(3) or a VAT RR invoice of the logical structure
// FA_RR(1) (Faktura, in the namespace of each), against the schema of its
// namespace and records the findings in c.Report. c.Doc may be nil.
func CheckKSeF(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: ksefTables()}
	for i := range ksefRoots {
		if r := &ksefRoots[i]; root.Name == r.name && root.Space == ksefNamespaces[r.ns] {
			v.element(root, &ksefTypes[r.typ])
			return
		}
	}
	c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Faktura in namespace %q (FA(3)) or %q (FA_RR(1))",
		display(root), root.Space, ksefNamespaces[ksefRoots[0].ns], ksefNamespaces[ksefRoots[1].ns])
}

// OnlineSzamlaVersion returns the version of the schemas of the invoice data
// of Online Számla the tables were generated from ("3.0").
func OnlineSzamlaVersion() string { return onlineSzamlaSchemaVersion }

// CheckOnlineSzamla validates the structure of root, the invoice data of
// the Hungarian Online Számla system (InvoiceData), against the schemas of
// version 3.0 and records the findings in c.Report. c.Doc may be nil.
func CheckOnlineSzamla(c *rules.Checker, root *xmltree.Node) {
	if root == nil {
		return
	}
	v := validator{c: c, t: onlineSzamlaTables()}
	r := &onlineSzamlaRoots[0]
	if root.Name != r.name || root.Space != onlineSzamlaNamespaces[r.ns] {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected InvoiceData in namespace %q",
			display(root), root.Space, onlineSzamlaNamespaces[r.ns])
		return
	}
	v.element(root, &onlineSzamlaTypes[r.typ])
}

// Check validates the structure of c.Doc and records the findings in
// c.Report: a CII invoice against the schema of c.Doc.Profile, a UBL invoice
// (c.Doc.UBL) against the UBL 2.1 schema of its root element.
func Check(c *rules.Checker) {
	if c.Doc == nil {
		return
	}
	if c.Doc.UBL != nil {
		checkUBL(c, c.Doc.UBL)
		return
	}
	if c.Doc.Root == nil {
		return
	}
	if c.Doc.Profile == invoice.ProfileUnknown {
		at := c.Doc.Context.Find("GuidelineSpecifiedDocumentContextParameter/ID")
		if at == nil {
			at = c.Doc.Root
		}
		c.Fail(RuleProfile, rules.Warning, at,
			"unknown profile (BT-24 %q): the structure is checked against the EXTENDED schema, the most permissive", c.Doc.SpecificationID())
	}
	t, r, p := ciiSchema(c.Doc)
	v := validator{c: c, t: t, p: p}
	root := c.Doc.Root
	if root.Name != r.name {
		c.Fail(RuleRoot, rules.Error, root, "the root element is %s, expected rsm:%s", display(root), r.name)
		return
	}
	if root.Space != t.namespaces[r.ns] {
		c.Fail(RuleNamespace, rules.Error, root, "%s is in namespace %q, expected %q", display(root), root.Space, t.namespaces[r.ns])
	}
	v.element(root, &t.types[r.typ])
}

// checkUBL validates the UBL document root.
func checkUBL(c *rules.Checker, root *xmltree.Node) {
	v := validator{c: c, t: ublTables()}
	for i := range ublRoots {
		r := &ublRoots[i]
		if root.Name == r.name && root.Space == ublNamespaces[r.ns] {
			v.element(root, &ublTypes[r.typ])
			return
		}
	}
	c.Fail(RuleRoot, rules.Error, root, "the root element is %s in namespace %q, expected Invoice in namespace %q or CreditNote in namespace %q",
		display(root), root.Space, ublNamespaces[ublRoots[0].ns], ublNamespaces[ublRoots[1].ns])
}

type validator struct {
	c *rules.Checker
	t *tables
	p int // profile index (Factur-X)
}

func (v *validator) fail(rule string, n *xmltree.Node, format string, args ...any) {
	v.c.Fail(rule, rules.Error, n, format, args...)
}

// element validates n, an element of type t.
func (v *validator) element(n *xmltree.Node, t *ctype) {
	if t.content == contentSkip {
		return
	}
	if len(n.Attrs) > 0 || t.an > 0 {
		v.attributes(n, t)
	}
	if t.content == contentSimple {
		if len(n.Children) > 0 {
			v.fail(RuleUnexpected, n.Children[0], "%s is not allowed: %s holds a value, not elements", display(n.Children[0]), display(n))
		}
		text := n.Text
		if text == "" && len(n.Children) == 0 && t.def != "" {
			text = t.def // the value of an empty element with a default
		}
		if t.simple != kString || t.facets != 0 {
			if msg := v.t.checkValue(text, t.simple, t.facets); msg != "" {
				v.fail(RuleType, n, "%s: value %q %s %s", display(n), short(text), msg, typeLabel(t.simpleName, t.simple))
			}
		}
		return
	}
	if !blank(n.Text) {
		v.fail(RuleText, n, "%s holds elements only, text %q is not allowed", display(n), short(n.Text))
	}
	switch {
	case t.content == contentAny:
		v.wildcard(n, t)
	case t.choice:
		v.choice(n, t)
	default:
		v.sequence(n, t)
	}
}

// wildcard validates the children of n against the wildcard of t
// (xs:any namespace="##other"): elements in a namespace, other than the one
// t excludes, whose content is checked only when the tables hold the
// schema of their namespace (see extension). A wildcard ##any admits the
// elements of every namespace, and of none.
func (v *validator) wildcard(n *xmltree.Node, t *ctype) {
	other := v.t.namespaces[t.other]
	matched := 0
	for _, ch := range n.Children {
		if !t.anyNS && (ch.Space == other || ch.Space == "") {
			v.fail(RuleUnexpected, ch, "%s is not allowed in %s; expected here: an element in a namespace other than %q", display(ch), display(n), other)
			continue
		}
		matched++
		if t.max != unbounded && matched > int(t.max) {
			if t.max == 1 {
				v.fail(RuleCount, ch, "%s: %s holds only one element", display(ch), display(n))
			} else {
				v.fail(RuleCount, ch, "%s: %s holds at most %d elements", display(ch), display(n), t.max)
			}
		}
		v.extension(n, ch)
	}
	if matched < int(t.min) && matched == len(n.Children) {
		if t.anyNS {
			v.fail(RuleMissing, n, "an element is missing in %s", display(n))
			return
		}
		v.fail(RuleMissing, n, "an element in a namespace other than %q is missing in %s", other, display(n))
	}
}

// extension validates ch, an element that the wildcard of n admits,
// against the declaration of the extension schema of its namespace, when
// the tables hold one (lax validation). An element of that namespace that
// the schema does not declare is not allowed. The content of an element of
// another namespace is not checked.
func (v *validator) extension(n, ch *xmltree.Node) {
	var names []string
	for i := range v.t.extensions {
		p := &v.t.extensions[i]
		if v.t.namespaces[p.ns] != ch.Space {
			continue
		}
		if p.name == ch.Name {
			v.element(ch, &v.t.types[p.typ])
			return
		}
		names = append(names, v.t.display(p))
	}
	if names != nil {
		v.fail(RuleUnexpected, ch, "%s is not allowed in %s; expected here: %s", display(ch), display(n), strings.Join(names, ", "))
	}
}

// sequence validates the children of n against the sequence of t.
//
// The schemas satisfy the unique particle attribution constraint and the
// generator guarantees that local names are unique in a content model, so
// children are matched greedily by local name. When a child does not fit,
// the error is classified (missing, misplaced, unexpected) and matching
// resumes so that a single mistake gives a single finding.
func (v *validator) sequence(n *xmltree.Node, t *ctype) {
	ps := v.t.particles[t.first : t.first+t.n]
	pi, cnt := 0, 0 // current particle and its occurrences so far
	kids := n.Children
	for k, ch := range kids {
		if pi < len(ps) && ps[pi].name == ch.Name {
			cnt++
			v.matched(n, ch, &ps[pi], cnt)
			continue
		}
		j := pi + 1
		for j < len(ps) && ps[j].name != ch.Name {
			j++
		}
		if j < len(ps) {
			// Moving forward: the particles skipped must be optional, unless
			// they appear later (they are then reported as misplaced).
			for s := pi; s < j; s++ {
				have := 0
				if s == pi {
					have = cnt
				}
				if have < int(ps[s].min) && !hasChild(kids[k+1:], ps[s].name) {
					v.fail(RuleMissing, n, "%s is missing in %s (expected before %s)", v.t.display(&ps[s]), display(n), v.t.display(&ps[j]))
				}
			}
			pi, cnt = j, 1
			v.matched(n, ch, &ps[pi], 1)
			continue
		}
		if e := find(ps[:min(pi, len(ps))], ch.Name); e >= 0 {
			// Name the first preceding sibling that must follow ch.
			before := v.t.display(&ps[pi])
			for _, prev := range kids[:k] {
				if find(ps, prev.Name) > e {
					before = display(prev)
					break
				}
			}
			v.fail(RuleOrder, ch, "%s is not allowed at this position in %s: it must come before %s; expected here: %s",
				display(ch), display(n), before, v.t.expected(ps, pi, cnt))
			v.namespace(ch, &ps[e])
			v.element(ch, &v.t.types[ps[e].typ])
			continue
		}
		v.unexpected(n, t, ch, v.t.expected(ps, pi, cnt))
	}
	for s := pi; s < len(ps); s++ {
		have := 0
		if s == pi {
			have = cnt
		}
		if have < int(ps[s].min) {
			v.fail(RuleMissing, n, "%s is missing in %s", v.t.display(&ps[s]), display(n))
		}
	}
	if t.altN > 0 {
		v.alternatives(n, ps, v.t.alts[t.altFirst:t.altFirst+t.altN])
	}
	if t.model > 0 {
		v.group(n, ps, &v.t.models[t.model-1])
	}
}

// group checks the group m of the content model of n, whose particles ps
// were flattened into its sequence: an optional group may be absent; a
// sequence that is present, or required, has every element it requires and
// its groups; a choice has exactly one alternative, or none when one of
// its alternatives may be empty. A group is present when n has an element
// of one of its particles.
func (v *validator) group(n *xmltree.Node, ps []particle, m *model) {
	present := v.groupPresent(n, ps, m)
	if !present && m.optional {
		return
	}
	items := v.t.modelItems[m.first : m.first+m.n]
	if !m.choice {
		with := ""
		if m.optional {
			if first := v.firstOf(n, ps, m); first != nil {
				with = " (with " + display(first) + ")"
			}
		}
		for i := range items {
			it := &items[i]
			switch {
			case it.group:
				v.group(n, ps, &v.t.models[it.index])
			case it.required && !hasChild(n.Children, ps[it.index].name):
				v.fail(RuleMissing, n, "%s is missing in %s%s", v.t.display(&ps[it.index]), display(n), with)
			}
		}
		return
	}
	chosen := -1
	for i := range items {
		it := &items[i]
		if !v.itemPresent(n, ps, it) {
			continue
		}
		if chosen >= 0 {
			first := v.itemFirst(n, ps, it)
			v.fail(RuleUnexpected, first, "%s is not allowed in %s with %s: they are alternatives", display(first), display(n), v.itemName(ps, &items[chosen]))
			continue
		}
		chosen = i
	}
	if chosen < 0 {
		var names []string
		for i := range items {
			if v.itemEmpty(ps, &items[i]) {
				return
			}
			names = append(names, v.itemName(ps, &items[i]))
		}
		v.fail(RuleMissing, n, "%s is missing in %s", orList(names), display(n))
		return
	}
	if it := &items[chosen]; it.group {
		v.group(n, ps, &v.t.models[it.index])
	}
}

// groupPresent reports whether n has an element of a particle of m.
func (v *validator) groupPresent(n *xmltree.Node, ps []particle, m *model) bool {
	return v.firstOf(n, ps, m) != nil
}

// firstOf returns the first child of n that is an element of a particle of
// m, or nil.
func (v *validator) firstOf(n *xmltree.Node, ps []particle, m *model) *xmltree.Node {
	for _, k := range n.Children {
		if v.inModel(ps, m, k.Name) {
			return k
		}
	}
	return nil
}

// inModel reports whether name is the name of a particle of m.
func (v *validator) inModel(ps []particle, m *model, name string) bool {
	for _, it := range v.t.modelItems[m.first : m.first+m.n] {
		if it.group {
			if v.inModel(ps, &v.t.models[it.index], name) {
				return true
			}
		} else if ps[it.index].name == name {
			return true
		}
	}
	return false
}

// itemPresent reports whether n has an element of the item it.
func (v *validator) itemPresent(n *xmltree.Node, ps []particle, it *modelItem) bool {
	return v.itemFirst(n, ps, it) != nil
}

// itemFirst returns the first child of n that is an element of the item
// it, or nil.
func (v *validator) itemFirst(n *xmltree.Node, ps []particle, it *modelItem) *xmltree.Node {
	if it.group {
		return v.firstOf(n, ps, &v.t.models[it.index])
	}
	for _, k := range n.Children {
		if k.Name == ps[it.index].name {
			return k
		}
	}
	return nil
}

// itemEmpty reports whether the item it may be absent: an optional
// particle, an optional group, a sequence whose items may all be absent,
// or a choice of which one alternative may be absent.
func (v *validator) itemEmpty(ps []particle, it *modelItem) bool {
	if !it.group {
		return !it.required
	}
	m := &v.t.models[it.index]
	if m.optional {
		return true
	}
	items := v.t.modelItems[m.first : m.first+m.n]
	for i := range items {
		e := v.itemEmpty(ps, &items[i])
		if m.choice && e {
			return true
		}
		if !m.choice && !e {
			return false
		}
	}
	return !m.choice
}

// itemName names the item it in a message: a particle, or the particles of
// a group joined by "and" (sequence) or "or" (choice).
func (v *validator) itemName(ps []particle, it *modelItem) string {
	if !it.group {
		return v.t.display(&ps[it.index])
	}
	m := &v.t.models[it.index]
	var names []string
	for _, k := range v.t.modelItems[m.first : m.first+m.n] {
		names = append(names, v.itemName(ps, &k))
	}
	if m.choice {
		return "(" + strings.Join(names, " or ") + ")"
	}
	return strings.Join(names, " and ")
}

// alternatives checks the choices of sequences flattened into the sequence
// ps of n: exactly one alternative of each group is present, complete.
// Alternatives may share particles (one is a run of another, as in the
// PaymentInfo of the Estonian e-invoice): a group is valid when one of its
// alternatives holds every element of the group that n has and all the
// elements it requires.
func (v *validator) alternatives(n *xmltree.Node, ps []particle, alts []alternative) {
	for i := 0; i < len(alts); {
		j := i
		for j < len(alts) && alts[j].group == alts[i].group {
			j++
		}
		group := alts[i:j]
		if complete(n.Children, ps, group) {
			i = j
			continue
		}
		var names []string
		chosen := -1
		optional := false
		for k := range group {
			a := &group[k]
			if a.need == 0 {
				// An alternative whose particles are all optional (or the
				// empty alternative of a choice that may be absent): the
				// group may be absent.
				optional = true
			}
			var seq []string
			for p := int(a.first); p < int(a.first+a.n); p++ {
				seq = append(seq, v.t.display(&ps[p]))
			}
			names = append(names, strings.Join(seq, " and "))
			first := firstChild(n.Children, ps[a.first:a.first+a.n])
			if first == nil {
				continue
			}
			if chosen >= 0 {
				v.fail(RuleUnexpected, first, "%s is not allowed in %s with %s: they are alternatives", display(first), display(n), names[chosen])
				continue
			}
			chosen = k
			for p := 0; p < int(a.n); p++ {
				if a.need&(1<<p) != 0 && !hasChild(n.Children, ps[int(a.first)+p].name) {
					v.fail(RuleMissing, n, "%s is missing in %s (with %s)", v.t.display(&ps[int(a.first)+p]), display(n), display(first))
				}
			}
		}
		if chosen < 0 && !optional {
			v.fail(RuleMissing, n, "%s is missing in %s", orList(names), display(n))
		}
		i = j
	}
}

// complete reports whether one alternative of group holds every child of
// kids named like a particle of the group, has at least one of them, and
// has all the particles it requires. When the alternatives do not share
// particles, this is the case exactly when alternatives finds nothing to
// report about a present group.
func complete(kids []*xmltree.Node, ps []particle, group []alternative) bool {
	for k := range group {
		a := &group[k]
		if a.n == 0 {
			continue
		}
		own := ps[a.first : a.first+a.n]
		ok, some := true, false
		for _, kid := range kids {
			if find(own, kid.Name) >= 0 {
				some = true
				continue
			}
			for l := range group {
				b := &group[l]
				if find(ps[b.first:b.first+b.n], kid.Name) >= 0 {
					ok = false
					break
				}
			}
			if !ok {
				break
			}
		}
		if !ok || !some {
			continue
		}
		for p := 0; p < int(a.n); p++ {
			if a.need&(1<<p) != 0 && !hasChild(kids, own[p].name) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// firstChild returns the first of kids named like one of ps, or nil.
func firstChild(kids []*xmltree.Node, ps []particle) *xmltree.Node {
	for _, k := range kids {
		if find(ps, k.Name) >= 0 {
			return k
		}
	}
	return nil
}

// choice validates the children of n against the choice of t. Consecutive
// children matching the same alternative, within its maxOccurs, form one
// occurrence of the choice.
func (v *validator) choice(n *xmltree.Node, t *ctype) {
	ps := v.t.particles[t.first : t.first+t.n]
	occ, alt, cnt := 0, -1, 0
	for _, ch := range n.Children {
		j := find(ps, ch.Name)
		if j < 0 {
			v.unexpected(n, t, ch, v.t.alternatives(ps))
			continue
		}
		if j == alt && (ps[j].max == unbounded || cnt < int(ps[j].max)) {
			cnt++
		} else {
			if alt >= 0 && cnt < int(ps[alt].min) {
				v.fail(RuleMissing, n, "%s is missing in %s", v.t.display(&ps[alt]), display(n))
			}
			alt, cnt = j, 1
			occ++
			if t.max != unbounded && occ > int(t.max) {
				v.fail(RuleCount, ch, "%s: only %d of %s allowed in %s", display(ch), t.max, v.t.alternatives(ps), display(n))
			}
		}
		v.namespace(ch, &ps[j])
		v.element(ch, &v.t.types[ps[j].typ])
	}
	if alt >= 0 && cnt < int(ps[alt].min) {
		v.fail(RuleMissing, n, "%s is missing in %s", v.t.display(&ps[alt]), display(n))
	}
	if occ < int(t.min) {
		v.fail(RuleMissing, n, "%s is missing in %s", v.t.alternatives(ps), display(n))
	}
}

// matched validates ch, the cnt-th occurrence of particle p in n.
func (v *validator) matched(n, ch *xmltree.Node, p *particle, cnt int) {
	if p.max != unbounded && cnt > int(p.max) {
		if p.max == 1 {
			v.fail(RuleCount, ch, "%s may occur only once in %s", display(ch), display(n))
		} else {
			v.fail(RuleCount, ch, "%s may occur at most %d times in %s", display(ch), p.max, display(n))
		}
	}
	v.namespace(ch, p)
	v.element(ch, &v.t.types[p.typ])
}

func (v *validator) namespace(ch *xmltree.Node, p *particle) {
	if ns := v.t.namespaces[p.ns]; ch.Space != ns {
		v.fail(RuleNamespace, ch, "%s is in namespace %q, expected %q (%s)", display(ch), ch.Space, ns, v.t.display(p))
	}
}

// unexpected reports ch, a child of n that type t does not declare. When a
// larger profile allows it, the message says so.
func (v *validator) unexpected(n *xmltree.Node, t *ctype, ch *xmltree.Node, want string) {
	if q := v.allowedFrom(t, ch.Name); q >= 0 {
		v.fail(RuleUnexpected, ch, "%s is not allowed in %s in profile %s (it is allowed from profile %s); expected here: %s",
			display(ch), display(n), profileNames[v.p], profileNames[q], want)
		return
	}
	v.fail(RuleUnexpected, ch, "%s is not allowed in %s; expected here: %s", display(ch), display(n), want)
}

// allowedFrom returns the smallest profile above the current one whose
// version of type t declares a child named name, or -1 (always for UBL).
func (v *validator) allowedFrom(t *ctype, name string) int {
	if !v.t.profiles {
		return -1
	}
	for q := v.p + 1; q < numProfiles; q++ {
		for i := range v.t.types {
			u := &v.t.types[i]
			if u.profiles&(1<<q) == 0 || u.name != t.name {
				continue
			}
			if find(v.t.particles[u.first:u.first+u.n], name) >= 0 {
				return q
			}
		}
	}
	return -1
}

// attributes validates the attributes of n against those of t.
func (v *validator) attributes(n *xmltree.Node, t *ctype) {
	as := v.t.attributes[t.afirst : t.afirst+t.an]
	qualified := ""
	if t.an > 0 && t.attrNS != 0 {
		qualified = v.t.namespaces[t.attrNS]
	}
	for i := range n.Attrs {
		a := &n.Attrs[i]
		switch {
		case a.Prefix != "" && qualified != "" && a.Space == qualified:
			// A qualified attribute of the type.
		case a.Prefix != "":
			// The conventional xsi prefix is trusted for the XML Schema
			// instance attributes, whatever namespace it is bound to.
			if a.Prefix == "xsi" && (a.Name == "schemaLocation" || a.Name == "noNamespaceSchemaLocation" || a.Name == "type") {
				continue
			}
			v.fail(RuleAttribute, n, "attribute %s:%s is not allowed on %s", a.Prefix, a.Name, display(n))
			continue
		case qualified != "":
			v.fail(RuleAttribute, n, "attribute %s of %s shall be qualified with namespace %q", a.Name, display(n), qualified)
			continue
		}
		d := -1
		for j := range as {
			if as[j].name == a.Name {
				d = j
				break
			}
		}
		if d < 0 {
			v.fail(RuleAttribute, n, "attribute %s is not allowed on %s%s", a.Name, display(n), attrList(as))
			continue
		}
		if as[d].kind != kString || as[d].facets != 0 {
			if msg := v.t.checkValue(a.Value, as[d].kind, as[d].facets); msg != "" {
				v.fail(RuleType, n, "attribute %s of %s: value %q %s %s", a.Name, display(n), short(a.Value), msg, typeLabel("", as[d].kind))
			}
		}
	}
	for j := range as {
		if !as[j].required {
			continue
		}
		if _, ok := n.LookupAttr(as[j].name); !ok {
			if qualified != "" {
				v.fail(RuleAttributeMissing, n, "attribute %s (namespace %q) is required on %s", as[j].name, qualified, display(n))
				continue
			}
			v.fail(RuleAttributeMissing, n, "attribute %s is required on %s", as[j].name, display(n))
		}
	}
}

// identityValue is an element that an identity constraint selects, with
// the value of its field.
type identityValue struct {
	n     *xmltree.Node
	value string
}

// smallIdentity is the number of values an identity constraint compares
// pairwise, without allocating; more values go to a map.
const smallIdentity = 32

// identities checks the identity constraints ids of root, as an XML Schema
// processor does: the elements that a xs:unique or a xs:key selects have
// distinct values, the elements that a xs:key selects have their field,
// and the value of an element that a xs:keyref selects is the value of an
// element that the constraint it refers to selects. Values are compared as
// strings, without white space normalization: the fields of ISDOC are
// restrictions of xs:string (IDType).
func (v *validator) identities(root *xmltree.Node, ids []identity) {
	var keyBuf, refBuf [smallIdentity]identityValue
	for i := range ids {
		id := &ids[i]
		if id.kind != identityKeyref {
			v.distinct(id, v.selectFields(root, id, 0, true, keyBuf[:0]))
			continue
		}
		ref := &ids[id.refer]
		keys := v.selectFields(root, ref, 0, false, keyBuf[:0])
		v.references(id, ref, keys, v.selectFields(root, id, 0, true, refBuf[:0]))
	}
}

// selectFields appends to vals the elements below n that the selector of
// id selects from its step depth, with the values of their fields. When
// report is set, it reports an element field that matches several
// elements and, for a key, an element without field.
func (v *validator) selectFields(n *xmltree.Node, id *identity, depth int, report bool, vals []identityValue) []identityValue {
	ns := v.t.namespaces[id.ns]
	if depth < len(id.selector) {
		for _, ch := range n.Children {
			if ch.Name == id.selector[depth] && ch.Space == ns {
				vals = v.selectFields(ch, id, depth+1, report, vals)
			}
		}
		return vals
	}
	if id.attr {
		for i := range n.Attrs {
			if a := &n.Attrs[i]; a.Name == id.field && a.Prefix == "" {
				return append(vals, identityValue{n, a.Value})
			}
		}
	} else {
		var f *xmltree.Node
		for _, ch := range n.Children {
			if ch.Name != id.field || ch.Space != ns {
				continue
			}
			if f != nil {
				if report {
					v.fail(RuleIdentity, ch, "%s holds several %s: the field of the %s %s matches a single element", display(n), display(ch), identityLabel(id.kind), id.name)
				}
				return vals
			}
			f = ch
		}
		if f != nil {
			return append(vals, identityValue{n, f.Text})
		}
	}
	if report && id.kind == identityKey {
		v.fail(RuleIdentity, n, "%s has no %s, which the %s %s requires", display(n), fieldLabel(id), identityLabel(id.kind), id.name)
	}
	return vals
}

// distinct reports the values of vals, selected by the unique or key
// constraint id, that an earlier element already has.
func (v *validator) distinct(id *identity, vals []identityValue) {
	dup := func(x identityValue) {
		v.fail(RuleIdentity, x.n, "the %s %q of %s is not unique: another %s has it (%s %s)", fieldLabel(id), clip(x.value), display(x.n), display(x.n), identityLabel(id.kind), id.name)
	}
	if len(vals) <= smallIdentity {
		for i := 1; i < len(vals); i++ {
			for j := range i {
				if vals[j].value == vals[i].value {
					dup(vals[i])
					break
				}
			}
		}
		return
	}
	seen := make(map[string]bool, len(vals))
	for _, x := range vals {
		if seen[x.value] {
			dup(x)
			continue
		}
		seen[x.value] = true
	}
}

// references reports the values of refs, selected by the keyref id, that
// no element of keys, selected by the constraint ref it refers to, has.
func (v *validator) references(id, ref *identity, keys, refs []identityValue) {
	var set map[string]bool
	if len(keys) > smallIdentity && len(refs) > 0 {
		set = make(map[string]bool, len(keys))
		for _, k := range keys {
			set[k.value] = true
		}
	}
	for _, r := range refs {
		found := set[r.value]
		if set == nil {
			for _, k := range keys {
				if k.value == r.value {
					found = true
					break
				}
			}
		}
		if !found {
			v.fail(RuleIdentity, r.n, "the %s %q of %s matches the %s of no %s (%s %s, referring to the %s %s)", fieldLabel(id), clip(r.value), strings.Join(id.selector, "/"),
				fieldLabel(ref), strings.Join(ref.selector, "/"), identityLabel(id.kind), id.name, identityLabel(ref.kind), ref.name)
		}
	}
}

// identityLabel names the kind of an identity constraint as in the schema.
func identityLabel(k identityKind) string {
	switch k {
	case identityKey:
		return "xs:key"
	case identityKeyref:
		return "xs:keyref"
	}
	return "xs:unique"
}

// fieldLabel names the field of an identity constraint: @name for an
// attribute.
func fieldLabel(id *identity) string {
	if id.attr {
		return "@" + id.field
	}
	return id.field
}

// display returns the name of a particle of t with its conventional prefix.
func (t *tables) display(p *particle) string {
	if pre := nsPrefix(t.namespaces[p.ns]); pre != "" {
		return pre + ":" + p.name
	}
	return p.name
}

// display returns the name of an element with the conventional prefix of its
// namespace, or the prefix used in the document.
func display(n *xmltree.Node) string {
	if pre := nsPrefix(n.Space); pre != "" {
		return pre + ":" + n.Name
	}
	if n.Prefix != "" {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

func nsPrefix(ns string) string {
	switch ns {
	case rules.NSRsm:
		return "rsm"
	case rules.NSRam:
		return "ram"
	case rules.NSUdt:
		return "udt"
	case rules.NSQdt:
		return "qdt"
	case nsCac:
		return "cac"
	case nsCbc:
		return "cbc"
	case nsExt:
		return "ext"
	case nsHR:
		return "hrextac"
	case nsFatturaPA:
		return "p"
	}
	return ""
}

// UBL namespaces of the elements that have a conventional prefix. The
// elements of the document namespaces (Invoice-2 and CreditNote-2) are
// displayed with the prefix of the document, usually none.
const (
	nsCac = "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
	nsCbc = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
	nsExt = "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2"
	nsHR  = "urn:mfin.gov.hr:schema:xsd:HRExtensionAggregateComponents-1" // Croatian extension (CIUS-HR)
)

// nsFatturaPA is the namespace of the root element of FatturaPA; the other
// elements have none.
const nsFatturaPA = "http://ivaservizi.agenziaentrate.gov.it/docs/xsd/fatture/v1.2"

// expected lists the elements that may come next in a sequence, the current
// particle being pi with cnt occurrences.
func (t *tables) expected(ps []particle, pi, cnt int) string {
	var names []string
	for s := pi; s < len(ps); s++ {
		have := 0
		if s == pi {
			have = cnt
		}
		if ps[s].max == unbounded || have < int(ps[s].max) {
			names = append(names, t.display(&ps[s]))
		}
		if have < int(ps[s].min) {
			break
		}
	}
	if len(names) == 0 {
		return "no further element"
	}
	return orList(names)
}

func (t *tables) alternatives(ps []particle) string {
	names := make([]string, len(ps))
	for i := range ps {
		names[i] = t.display(&ps[i])
	}
	return orList(names)
}

func orList(names []string) string {
	switch len(names) {
	case 1:
		return names[0]
	case 2:
		return names[0] + " or " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

func attrList(as []attribute) string {
	if len(as) == 0 {
		return " (no attribute allowed)"
	}
	names := make([]string, len(as))
	for i := range as {
		names[i] = as[i].name
	}
	return " (allowed: " + strings.Join(names, ", ") + ")"
}

func find(ps []particle, name string) int {
	for i := range ps {
		if ps[i].name == name {
			return i
		}
	}
	return -1
}

func hasChild(kids []*xmltree.Node, name string) bool {
	for _, k := range kids {
		if k.Name == name {
			return true
		}
	}
	return false
}

func typeLabel(name string, k simpleKind) string {
	if name != "" {
		return name
	}
	switch k {
	case kDecimal:
		return "xs:decimal"
	case kInteger:
		return "xs:integer"
	case kBoolean:
		return "xs:boolean"
	case kBase64:
		return "xs:base64Binary"
	case kDate:
		return "xs:date"
	case kTime:
		return "xs:time"
	case kDateTime:
		return "xs:dateTime"
	case kDouble:
		return "xs:double"
	}
	return "xs:string"
}

// short truncates a value for messages.
func short(s string) string {
	return clip(trim(s))
}

// clip shortens s for a message, without trimming it (the values of the
// identity constraints are compared with their white space).
func clip(s string) string {
	if len(s) > 40 {
		i := 37
		for i > 0 && !utf8.RuneStart(s[i]) {
			i--
		}
		return s[:i] + "..."
	}
	return s
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

func blank(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isSpace(s[i]) {
			return false
		}
	}
	return true
}

// trim removes leading and trailing XML white space.
func trim(s string) string {
	i, j := 0, len(s)
	for i < j && isSpace(s[i]) {
		i++
	}
	for j > i && isSpace(s[j-1]) {
		j--
	}
	return s[i:j]
}

// checkValue checks a value against a simple type, whose facets are
// t.facetTable[fi]. It returns "" when the value is valid, else the reason
// ("is not a valid", "is not one of"...), completed by the caller with the
// type name.
func (t *tables) checkValue(s string, k simpleKind, fi uint16) string {
	ok := true
	switch k {
	case kDecimal:
		ok = validDecimal(trim(s))
	case kInteger:
		ok = validInteger(trim(s))
	case kBoolean:
		switch trim(s) {
		case "true", "false", "1", "0":
		default:
			ok = false
		}
	case kBase64:
		ok = validBase64(s)
	case kDate:
		ok = validDate(trim(s))
	case kTime:
		ok = validTime(trim(s))
	case kDateTime:
		ok = validDateTime(trim(s))
	case kDouble:
		ok = validDouble(trim(s))
	}
	if !ok {
		return "is not a valid"
	}
	if fi == 0 {
		return ""
	}
	if k != kString && k != kBase64 {
		// White space is collapsed in the values of these types.
		s = trim(s)
	}
	f := &t.facetTable[fi]
	if len(f.union) > 0 {
		for _, m := range f.union {
			if t.checkValue(s, k, m) == "" {
				return ""
			}
		}
		return "does not match any member type of"
	}
	if msg := f.check(s, k, t.patterns(fi)); msg != "" {
		return msg
	}
	if f.minIncl != "" {
		if c := compare(s, f.minIncl, k); c < 0 || c == indeterminate {
			return "is less than " + f.minIncl + ", the minimum of"
		}
	}
	if f.maxIncl != "" && compare(s, f.maxIncl, k) > 0 {
		return "is greater than " + f.maxIncl + ", the maximum of"
	}
	if f.minExcl != "" {
		if c := compare(s, f.minExcl, k); c <= 0 || c == indeterminate {
			return "is not greater than " + f.minExcl + ", the exclusive minimum of"
		}
	}
	if f.maxExcl != "" && compare(s, f.maxExcl, k) >= 0 {
		return "is not less than " + f.maxExcl + ", the exclusive maximum of"
	}
	if (k == kDecimal || k == kInteger) && (f.fraction != 0 || f.total != 0) {
		intPart, frac := digits(s)
		if f.fraction != 0 && frac > f.fraction-1 {
			return "has more than " + strconv.Itoa(f.fraction-1) + " fraction digits, the maximum of"
		}
		if f.total != 0 && intPart+frac > f.total {
			return "has more than " + strconv.Itoa(f.total) + " digits, the maximum of"
		}
	}
	return ""
}

// digits returns the number of significant digits of the valid decimal s
// before and after its decimal point, as the facets totalDigits and
// fractionDigits count them: without the leading zeros of the integer part
// and the trailing zeros of the fraction.
func digits(s string) (intPart, frac int) {
	s = strings.TrimLeft(s, "+-")
	i, f, _ := strings.Cut(s, ".")
	i = strings.TrimLeft(i, "0")
	f = strings.TrimRight(f, "0")
	return len(i), len(f)
}

// compare compares two valid values of kind k (decimal, integer, date or
// date and time): -1, 0, +1, or indeterminate for two xs:dateTime values
// (see compareDateTime). Dates are compared by their year, month and day.
func compare(a, b string, k simpleKind) int {
	if k == kDateTime {
		return compareDateTime(a, b)
	}
	if k == kDate {
		return strings.Compare(a[:min(len(a), 10)], b[:min(len(b), 10)])
	}
	x, err1 := invoice.ParseDecimal(a)
	y, err2 := invoice.ParseDecimal(b)
	if err1 != nil || err2 != nil {
		return 0
	}
	return x.Cmp(y)
}

// indeterminate is the result of compare for two xs:dateTime values whose
// order is not defined.
const indeterminate = 2

// compareDateTime compares two xs:dateTime values (a value and a bound of
// FA(3)) as libxml2 does: a value without time zone is taken in UTC, and
// the result is indeterminate when only one of the values has a time zone
// and their instants are equal. XML Schema 1.0 (3.2.7.4) takes the value
// without time zone at -14:00 and at +14:00, which leaves more comparisons
// indeterminate; xmllint, against which the tests check the schemas, does
// not. A value that cannot be read compares as 0.
func compareDateTime(a, b string) int {
	x, xz, ok1 := dateTimeInstant(a)
	y, yz, ok2 := dateTimeInstant(b)
	if !ok1 || !ok2 {
		return 0
	}
	c := x.Compare(y)
	if c == 0 && xz != yz {
		return indeterminate
	}
	return c
}

// dateTimeInstant returns the instant of an xs:dateTime value, in UTC when
// it has no time zone, and whether it has one.
func dateTimeInstant(s string) (time.Time, bool, bool) {
	s = trim(s)
	if len(s) < 19 {
		return time.Time{}, false, false
	}
	end := false // 24:00:00, the end of the day
	head := s[:19]
	if strings.HasPrefix(s[11:], "24:00:00") {
		head, end = s[:11]+"00:00:00", true
	}
	t, err := time.Parse("2006-01-02T15:04:05", head)
	if err != nil {
		return time.Time{}, false, false
	}
	if end {
		t = t.AddDate(0, 0, 1)
	}
	rest := s[19:]
	if strings.HasPrefix(rest, ".") {
		i := 1
		for i < len(rest) && isDigit(rest[i]) {
			i++
		}
		if f, err := strconv.ParseFloat("0"+rest[:i], 64); err == nil {
			t = t.Add(time.Duration(f * float64(time.Second)))
		}
		rest = rest[i:]
	}
	switch {
	case rest == "":
		return t, false, true
	case rest == "Z":
		return t, true, true
	case len(rest) == 6:
		h, err1 := strconv.Atoi(rest[1:3])
		m, err2 := strconv.Atoi(rest[4:6])
		if err1 != nil || err2 != nil {
			return time.Time{}, false, false
		}
		off := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
		if rest[0] == '+' {
			off = -off
		}
		return t.Add(off), true, true
	}
	return time.Time{}, false, false
}

// check checks s, a value of kind k, against the facets; res are the
// compiled patterns. It returns "" when s is valid, else the reason. The
// values of an enumeration of a decimal or integer type are compared as
// numbers ("02" is the value 2 of an xs:byte), the others as strings.
func (f *facets) check(s string, k simpleKind, res []*regexp.Regexp) string {
	if f.collapse {
		s = strings.Join(strings.Fields(s), " ")
	}
	if len(f.enum) > 0 {
		found := false
		for _, e := range f.enum {
			if e == s || (k == kDecimal || k == kInteger) && compare(s, e, k) == 0 && validDecimal(e) {
				found = true
				break
			}
		}
		if !found {
			return "is not an allowed value (" + strings.Join(f.enum, ", ") + ") of"
		}
	}
	if f.minLen >= 0 || f.maxLen >= 0 {
		l := utf8.RuneCountInString(s)
		if (f.minLen >= 0 && l < f.minLen) || (f.maxLen >= 0 && l > f.maxLen) {
			return "has a length out of the bounds of"
		}
	}
	for _, re := range res {
		if !re.MatchString(s) {
			return "does not match the pattern of"
		}
	}
	return ""
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// validDecimal reports whether s is an xs:decimal lexical value: optional
// sign, digits, optional fraction; at least one digit; no exponent.
func validDecimal(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits, dot := 0, false
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case isDigit(c):
			digits++
		case c == '.' && !dot:
			dot = true
		default:
			return false
		}
	}
	return digits > 0
}

// validInteger reports whether s is an xs:integer lexical value.
func validInteger(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if i == len(s) {
		return false
	}
	for ; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

// validBase64 reports whether s is an xs:base64Binary lexical value: groups
// of four characters of the base64 alphabet, white space allowed anywhere,
// with at most two padding characters at the end.
func validBase64(s string) bool {
	n, pad := 0, 0
	for i := 0; i < len(s); {
		if pad == 0 {
			j := i
			for j < len(s) && base64Alphabet[s[j]] {
				j++
			}
			n += j - i
			if i = j; i == len(s) {
				break
			}
		}
		switch c := s[i]; {
		case isSpace(c):
		case c == '=':
			if pad++; pad > 2 {
				return false
			}
			n++
		default:
			return false // data after padding, or not in the alphabet
		}
		i++
	}
	return n%4 == 0
}

// base64Alphabet[c] reports whether c is in the base64 alphabet (padding
// excluded).
var base64Alphabet = func() (t [256]bool) {
	for _, c := range []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/") {
		t[c] = true
	}
	return t
}()

// validDate reports whether s is an xs:date lexical value
// (-?YYYY-MM-DD with an optional time zone), the day existing in the month.
func validDate(s string) bool {
	s = strings.TrimPrefix(s, "-")
	if len(s) < 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	for _, i := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if !isDigit(s[i]) {
			return false
		}
	}
	y := int(s[0]-'0')*1000 + int(s[1]-'0')*100 + int(s[2]-'0')*10 + int(s[3]-'0')
	m := int(s[5]-'0')*10 + int(s[6]-'0')
	d := int(s[8]-'0')*10 + int(s[9]-'0')
	if m < 1 || m > 12 || d < 1 || d > daysIn(m, y) {
		return false
	}
	return validTZ(s[10:])
}

// daysIn returns the number of days of month m (1 to 12) of year y.
func daysIn(m, y int) int {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// validTZ reports whether s is empty or an XML Schema time zone: Z, or
// +hh:mm or -hh:mm from -14:00 to +14:00.
func validTZ(s string) bool {
	switch {
	case s == "", s == "Z":
		return true
	case len(s) == 6 && (s[0] == '+' || s[0] == '-') && s[3] == ':' &&
		isDigit(s[1]) && isDigit(s[2]) && isDigit(s[4]) && isDigit(s[5]):
		h := int(s[1]-'0')*10 + int(s[2]-'0')
		m := int(s[4]-'0')*10 + int(s[5]-'0')
		return m <= 59 && (h < 14 || h == 14 && m == 0)
	}
	return false
}

// validDateTime reports whether s is an xs:dateTime lexical value: an
// xs:date without time zone, "T" and an xs:time.
func validDateTime(s string) bool {
	date, tm, ok := strings.Cut(s, "T")
	return ok && len(strings.TrimPrefix(date, "-")) == 10 && validDate(date) && validTime(tm)
}

// validTime reports whether s is an xs:time lexical value: hh:mm:ss with an
// optional fraction of second and an optional time zone; 24:00:00 is the
// end of the day.
func validTime(s string) bool {
	if len(s) < 8 || s[2] != ':' || s[5] != ':' {
		return false
	}
	for _, i := range []int{0, 1, 3, 4, 6, 7} {
		if !isDigit(s[i]) {
			return false
		}
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	sec := int(s[6]-'0')*10 + int(s[7]-'0')
	rest := s[8:]
	zero := true // the fraction of second is zero
	if strings.HasPrefix(rest, ".") {
		i := 1
		for i < len(rest) && isDigit(rest[i]) {
			if rest[i] != '0' {
				zero = false
			}
			i++
		}
		if i == 1 {
			return false
		}
		rest = rest[i:]
	}
	if h == 24 {
		if m != 0 || sec != 0 || !zero {
			return false
		}
	} else if h > 23 || m > 59 || sec > 59 {
		return false
	}
	return validTZ(rest)
}

// validDouble reports whether s is an xs:double (or xs:float) lexical value
// of XML Schema 1.0: a decimal mantissa with an optional exponent, INF, -INF
// or NaN.
func validDouble(s string) bool {
	switch s {
	case "INF", "-INF", "NaN":
		return true
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		return validDecimal(s[:i]) && validInteger(s[i+1:])
	}
	return validDecimal(s)
}
