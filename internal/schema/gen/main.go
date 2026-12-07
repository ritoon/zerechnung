// Command gen compiles XML schemas into the compact Go tables used by package
// schema: the schemas of the Factur-X profiles (CII), the complete UN/CEFACT
// CII schemas used by the reference validators of XRechnung (D16B) and of
// the French EXTENDED-CTC-FR profile (D22B), the OASIS UBL 2.1 schemas of
// the Invoice and CreditNote documents, the FatturaPA 1.2 schema of the
// Agenzia delle Entrate, the Facturae 3.2, 3.2.1 and 3.2.2 schemas of
// facturae.gob.es, the UN/CEFACT CDAR D22B schema of the statuses of the
// life cycle of the French invoices, the schemas of the French
// e-reporting reports (flux 10 of France_RFE), the Finvoice 3.0 and 2.01
// schemas of Finanssiala, the TEAPPSXML 3.0 schema of Tieto, the schema of
// the Estonian e-invoice (e-arve), the schemas of the invoice data of the
// Hungarian Online Számla 3.0 system of the NAV, the schema of the
// Slovenian e-SLOG 2.0 invoice, the schema of the Czech ISDOC 6.0.2
// invoice, the schemas of the Polish structured invoice FA(3) of the KSeF
// and the UBL-TR 1.2.1 schemas of the Turkish e-Fatura and e-Arşiv
// invoices.
//
// Usage:
//
//	go run ./gen [-o tables_gen.go] <dir>
//	go run ./gen -cii D16B|D22B [-src path] [-o cii_d16b_tables_gen.go]
//	go run ./gen -ubl [-zip UBL-2.1.zip] [-hr "UBL2.1 eRačun.zip"] [-o ubl_tables_gen.go]
//	go run ./gen -fatturapa [-src Schema_VFPA12_v1.2.4.xsd] [-o fatturapa_tables_gen.go]
//	go run ./gen -facturae [-src dir] [-o facturae_tables_gen.go]
//	go run ./gen -ebinterface [-src dir] [-o ebinterface_tables_gen.go]
//	go run ./gen -cdar [-src dir] [-o cdar_tables_gen.go]
//	go run ./gen -ereporting [-src dir] [-o ereporting_tables_gen.go]
//	go run ./gen -finvoice 3.0|2.01 [-src file] [-o finvoice_tables_gen.go]
//	go run ./gen -teappsxml [-src dir] [-o teappsxml_tables_gen.go]
//	go run ./gen -earve [-src dir] [-o earve_tables_gen.go]
//	go run ./gen -onlineszamla [-src dir] [-o onlineszamla_tables_gen.go]
//	go run ./gen -eslog [-src dir|zip] [-o eslog_tables_gen.go]
//	go run ./gen -isdoc [-src dir|zip] [-o isdoc_tables_gen.go]
//	go run ./gen -ksef [-src dir] [-o ksef_tables_gen.go]
//	go run ./gen -ubltr [-zip UBL-TR1.2.1_Paketi.zip] [-o ubltr_tables_gen.go]
//
// In the first form, dir is searched recursively for the main schema of each
// Factur-X profile: a file whose name ends in _MINIMUM.xsd, _BASICWL.xsd (or
// _BASIC-WL.xsd), _BASIC.xsd, _EN16931.xsd or _EXTENDED.xsd, such as
// "Factur-X_1.09.2_EN16931.xsd" in the official Factur-X package. The schemas
// it imports are read from the paths given by their schemaLocation. Complex
// types that are structurally identical in several profiles are emitted once
// and shared.
//
// With -cii, gen compiles one complete UN/CEFACT Cross Industry Invoice
// schema (uncoupled: without the code list schemas), as a single schema set
// like the UBL one below:
//
//   - D16B: the schema of the KoSIT validator configuration for XRechnung
//     3.0.2 (resources/cii/16b/xsd), against which KoSIT validates XRechnung
//     CII invoices;
//   - D22B: the schema of the FNFE-MPE France_RFE package 1.4.0.04
//     (FNFE_RFE_INVOICE/CII/1xsd-CII_D22B_uncoupled), against which the
//     package validates CII invoices of the EN 16931 and EXTENDED-CTC-FR
//     profiles.
//
// The schema files are downloaded from their publisher (the KoSIT release
// archive, or the files of the France_RFE repository at the commit of the
// release tag) or read from -src: the KoSIT archive or a directory holding
// the files. Every file read must have the SHA-256 recorded in ciiSets.
//
// With -ubl, gen reads the OASIS UBL 2.1 package UBL-2.1.zip, from a local
// file (-zip) or downloaded from docs.oasis-open.org, checks its SHA-256 and
// compiles the runtime schemas (xsdrt, the schemas without annotations) of
// the two documents an EN 16931 invoice may use: xsdrt/maindoc/UBL-Invoice-2.1.xsd
// and xsdrt/maindoc/UBL-CreditNote-2.1.xsd, with the common schemas they
// import. The two documents share one schema set:
//
//   - named complex types are compiled once, which allows the recursive types
//     of UBL (a cac:InvoiceLine holds cac:SubInvoiceLine elements of the same
//     type);
//   - a simple content extension that adds nothing to the complex type it
//     extends is that type: the cbc types are the udt types they extend;
//   - an imported schema is read only when one of its components is
//     referenced;
//   - the wildcard of ext:ExtensionContent (xsd:any namespace="##other"
//     processContents="lax") is compiled as processContents="skip": its
//     element must be in a namespace other than the extension one, but its
//     content is not checked. The signature schemas that
//     UBL-ExtensionContentDataType-2.1.xsd imports for lax validation
//     (xmldsig, XAdES) are therefore never read.
//
// The schemas of the UBL extensions that package schema validates where the
// wildcard admits them (lax validation) are compiled into the same set, as
// extension roots: the schema of the Croatian extension HRFISK20Data
// (CIUS-HR and EXT-HR 2025), HRExtensionAggregateComponents-1.xsd of the
// package "UBL2.1 eRačun" of the Croatian tax administration, read from a
// local file (-hr) or downloaded from porezna.gov.hr, with its SHA-256 and
// that of the schema checked. It refers to the cbc elements and udt types of
// UBL, which are the OASIS ones: the other files of the package are the
// OASIS UBL 2.1 schemas, with their annotations, but for
// ExtensionContentType, a choice of HRFISK20Data and the UBL signature
// instead of the wildcard.
//
// With -fatturapa, gen reads the FatturaPA schema 1.2.4, from a local file
// (-src) or downloaded from www.fatturapa.gov.it, checks its SHA-256 and
// compiles it. The schema accepts both FPA12 and FPR12 documents (the files
// published for each are identical). Three of its constructs need more than
// the UN/CEFACT and UBL schemas:
//
//   - the choice between Denominazione, and Nome and Cognome, is a choice of
//     sequences inside a sequence: its elements are flattened into the
//     sequence, optional, and the alternatives are recorded so that package
//     schema checks that exactly one of them is present, complete;
//   - its patterns use the XML Schema block escapes \p{IsBasicLatin} and
//     \p{IsLatin-1Supplement}, which package regexp does not know: they are
//     rewritten as the character ranges of the blocks;
//   - the reference to ds:Signature, of the XML signature schema the
//     FatturaPA schema imports from www.w3.org, is compiled as an element
//     whose attributes and content are not checked: the signature schema is
//     never read.
//
// With -facturae, gen reads the Facturae schemas 3.2, 3.2.1 and 3.2.2, from
// a local directory (-src) or downloaded from facturae.gob.es, checks their
// SHA-256 and compiles them into one set, with one root per version. Beyond
// the constructs of FatturaPA (nested choices, here of single elements and
// possibly optional, and ds:Signature), the schemas use xs:double, complex
// content extensions that add nothing (compiled as their base type), and
// xs:any processContents="strict" in the Extensions elements, compiled as
// skip: the schemas that would define their content are those of the
// sender.
//
// With -ebinterface, gen reads the schemas of the Austrian ebInterface
// format, versions 4.3, 5.0, 6.0 and 6.1, from a local directory (-src) or
// downloaded from the repository of AUSTRIAPRO (austriapro/
// ebinterface-standards) at a pinned commit, checks their SHA-256 and
// compiles them into one set, with one root per version. The schema 4.3
// qualifies its attributes (attributeFormDefault="qualified", global
// attributes that the types reference): they are compiled with their
// namespace, which package schema checks. Its reference to ds:Signature
// compiles as an element that is not checked, as for FatturaPA, and so do
// the references to the extension elements of its namespace ext
// (ebInterfaceExtension.xsd and the schema of the social insurance it
// imports), whose content the schemas of the industry define: the
// extension schemas are not read. The Custom elements of 5.0 and later
// hold a lax wildcard.
//
// With -cdar, gen compiles the UN/CEFACT Cross Domain Acknowledgement and
// Response D22B schema of the FNFE-MPE France_RFE package 1.4.0.04
// (FNFE_RFE_INVOICE/CDAR/1xsd-CDAR_D22B_uncoupled), the syntax of the
// statuses of the life cycle of the French invoices (CDV), like a complete
// CII schema: uncoupled, it imports none of the code list schemas of its
// directory. The files are downloaded from the France_RFE repository at the
// commit of the release tag, or read from the directory -src, and checked
// against their SHA-256 (cdarSet).
//
// With -ereporting, gen reads the schemas of the flux 10 of the FNFE-MPE
// France_RFE package 1.4.0.04 (FNFE_RFE_INVOICE/Flux10/xsd), from a local
// directory (-src) or downloaded from the France_RFE repository at the
// commit of the release tag, checks their SHA-256 and compiles them with the
// root Report. The main schema has no target namespace and the four schemas
// it imports define their types in their own target namespace, without
// qualifying their local elements: every element of a report is in no
// namespace.
//
// With -finvoice, gen reads the Finvoice schema of Finanssiala of the given
// version, Finvoice3.0.xsd or Finvoice2.01.xsd, from a local file (-src) or
// downloaded from file.finanssiala.fi, checks its SHA-256 (finvoiceFiles)
// and compiles it with the root Finvoice, in no namespace. Beyond the
// constructs above, the schemas use:
//
//   - named model groups (xs:group): in the schema 3.0, the content of
//     InvoiceRow is a choice between the group InvoiceRowGroup, a sequence
//     of 80 optional elements, and a sequence of SubInvoiceRow elements. It
//     is compiled like the nested choices of FatturaPA: the elements of both
//     alternatives are flattened into one sequence and the alternatives are
//     recorded, so that package schema checks that the elements present
//     belong to one of them;
//   - simple content restrictions with facets, such as the length of the
//     quantities: the facets restrict the value of the base type;
//   - the XML Schema name escapes \i and \c in patterns, rewritten as the
//     character classes of XML 1.0;
//   - xs:any namespace="##any" in ExternalSpecificationDetails, compiled as
//     content that is not checked: its schemas are those of the sender.
//
// With -teappsxml, gen reads the TEAPPSXML 3.0 schema of Tieto Finland
// (teappsxmlv30_schema_invoices.xsd, the Finnish format of the e-invoices
// exchanged through the operators of Tieto), from a local directory (-src)
// or downloaded from www.tieto.com, checks its SHA-256 and compiles it with
// the root INVOICE_CENTER, in no namespace. The schema declares nearly all
// its elements as global elements, which the content models reference.
//
// With -earve, gen reads the schema of the Estonian e-invoice, version
// 1.2.EN (e-invoice_ver1.2.EN.xsd, published by ITL, the Estonian
// Association of Information Technology and Telecommunications, which
// maintains the format), from a local directory (-src) or downloaded,
// checks its SHA-256 and compiles it with the root E_Invoice, in no
// namespace. The version 1.2.EN is the schema 1.2 to which the blocks of
// the EN extension are added as global elements; the extension elements
// hold them in a wildcard (CustomContent, processContents="skip") that the
// schema does not check, and neither do the tables.
//
// With -onlineszamla, gen reads the schemas of the invoice data of the
// Hungarian Online Számla 3.0 system (invoiceData.xsd, the base types of
// invoiceBase.xsd and the common types of common.xsd), from a local
// directory (-src) or downloaded from the repositories of the NAV
// (nav-gov-hu/Online-Invoice and nav-gov-hu/Common) at pinned commits,
// checks their SHA-256 and compiles them into one set whose root is
// InvoiceData. The schemas import each other by namespace, without
// schemaLocation, as the XML catalog of Online-Invoice resolves them:
// onlineSzamlaFiles maps each namespace to its file.
//
// With -eslog, gen reads the schema of the Slovenian e-SLOG 2.0 invoice
// (eSLOG20_INVOIC_v200.xsd) from the archive of its English documentation
// of August 2020, published by ePOS (Center za e-poslovanje Slovenije) for
// the Chamber of Commerce and Industry of Slovenia, downloaded or read from
// -src (the archive, or a directory holding the schema), checks the SHA-256
// of the archive and of the schema and compiles it with the root Invoice,
// in the namespace urn:eslog:2.00. The types of its numbers other than the
// amounts, quantities and rates (D_5402, D_6348…) are unions of
// restrictions of xs:token (an integer, or a number with a point or a
// comma, with or without a minus sign, each with its length): a value is
// valid when one member type admits it. The XML signature (ds:Signature)
// is an element whose content is not checked, the xmldsig schema of the
// archive being never read.
//
// With -isdoc, gen reads the schema of the Czech ISDOC 6.0.2 invoice from
// the archive of the schemas published on isdoc.cz by the Ministry of the
// Interior of the Czech Republic (MVČR), downloaded or read from -src (the
// archive, or a directory holding the files of its directory xsd), checks
// the SHA-256 of the archive and of the two files it compiles, and compiles
// them with the root Invoice, in the namespace
// http://isdoc.cz/namespace/2013. The main schema is
// isdoc-invoice-dsig-6.0.2.xsd, the one the archive gives for the
// validation of the signature: it redefines (xs:redefine) the group
// Signature of isdoc-invoice-6.0.2.xsd, a lax wildcard of the xmldsig
// namespace that the root may repeat at its end, as a single ds:Signature
// element. The redefined group is compiled in place of the original one,
// without checking that it restricts it, and ds:Signature is an element
// whose content is not checked, the xmldsig schema being never read. The
// ISDOC schema also uses:
//
//   - named model groups (xs:group) referenced in a sequence: once, as the
//     BankAccount of the payment details, whose elements are those of the
//     group; optional and repeated, as Signature, whose group holds a
//     single element that takes the occurrences of the reference; and as
//     the whole content of a complex type (AlternateBankAccountType);
//   - an optional sequence nested in the sequence of the root
//     (SubDocumentType and SubDocumentTypeOrigin, present together or
//     absent), flattened as a choice between the sequence and nothing;
//   - choices of sequences, in a sequence (the AccountingCustomerParty, or
//     AnonymousCustomerParty with an optional AccountingCustomerParty, of
//     the root), as the content of a type (RegisterIdentificationType) and
//     as the sole content of a sequence (DetailsType, whose second
//     alternative references the group BankAccount): they are flattened
//     like the nested choices of FatturaPA;
//   - attribute groups (xs:attributeGroup), whose attributes are those of
//     the types that reference them;
//   - the identity constraints of the root (xs:unique, xs:key and
//     xs:keyref), whose selector is a path of child elements and whose
//     field is a child element or an attribute of the element selected:
//     they are compiled into a table of their own, which package schema
//     evaluates.
//
// With -ubltr, gen reads the UBL-TR 1.2.1 package of the Turkish Revenue
// Administration (Gelir İdaresi Başkanlığı, GİB), UBL-TR1.2.1_Paketi.zip,
// from a local file (-zip) or downloaded from ebelge.gib.gov.tr, checks its
// SHA-256 and compiles the runtime schema of the Invoice document
// (UBLTR_1.2.1_Paketi/xsdrt/maindoc/UBL-Invoice-2.1.xsd) with the common
// schemas it imports, as for -ubl. UBL-TR restricts UBL 2.1 in place: its
// schemas have the namespaces and file names of OASIS UBL 2.1, with fewer
// elements and more of them required (the UBL extensions, which hold the
// signature, the UUID, the time of issue…), so they are compiled into a
// schema set of their own. The CreditNote document, which the e-Fatura and
// e-Arşiv invoices do not use, is not compiled.
//
// Only the subset of XML Schema used by these schemas is supported: named
// and anonymous complex types holding one sequence or one choice of element
// particles (local elements or references to global elements), simple
// content extensions and restrictions with attributes, simple types
// restricting a built-in type with enumeration, pattern, length and
// inclusive bound facets, unions of anonymous restrictions of a string type,
// attributes of a string type with a fixed value, and a sequence made of a
// single xsd:any of namespace ##other (or ##any with processContents
// skip), with the constructs each paragraph above names: nested choices,
// named model groups and attribute groups, the redefinition of a model
// group, identity constraints on paths of child elements. Anything else
// stops the generator with an error, so that a new version of the schemas
// never compiles silently into wrong tables.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"
	"time"
)

const nsXS = "http://www.w3.org/2001/XMLSchema"

// profiles, in the order of the generated tables (and of the profile bit
// masks). The token is the file name suffix that identifies the main schema.
var profiles = []struct {
	name   string // display name
	tokens []string
}{
	{"MINIMUM", []string{"MINIMUM"}},
	{"BASIC WL", []string{"BASICWL", "BASIC-WL", "BASIC_WL"}},
	{"BASIC", []string{"BASIC"}},
	{"EN 16931", []string{"EN16931"}},
	{"EXTENDED", []string{"EXTENDED"}},
}

// The OASIS UBL 2.1 package.
const (
	ublArchive = "UBL-2.1.zip"
	ublURL     = "https://docs.oasis-open.org/ubl/os-UBL-2.1/" + ublArchive
	ublSum     = "60b80d76394a8a2add90723ecb8e0e2e9d826775de9749df37a72d60703f86ed"
	ublVersion = "2.1"
)

// The schema of the Croatian extension of UBL in the package "UBL2.1
// eRačun" of the Porezna uprava (15/04/2026), compiled with the UBL schemas
// at the path of ublExtensionDocs.
const (
	hrArchive    = "UBL2.1 eRačun.zip"
	hrURL        = "https://porezna.gov.hr/fiskalizacija/api/dokumenti/198"
	hrArchiveSum = "549ced211d2b463db0e5821ed9e604580140aa1870ee8636d207206d872c8388"
	hrFile       = "UBL2.1 eRačun/XsdUbl/common/HRExtensionAggregateComponents-1.xsd"
	hrFileSum    = "c5aae7d62509029a987156ddc563972bdc4326658b43c6c424002efecfff275f"
	nsHR         = "urn:mfin.gov.hr:schema:xsd:HRExtensionAggregateComponents-1"
)

// The UBL-TR 1.2.1 package of the GİB, whose runtime schemas (ubltrDir)
// restrict those of OASIS UBL 2.1 under the same names and namespaces.
const (
	ubltrArchive = "UBL-TR1.2.1_Paketi.zip"
	ubltrURL     = "https://ebelge.gib.gov.tr/dosyalar/kilavuzlar/" + ubltrArchive
	ubltrSum     = "cb583941b8a8a239c59902c6bc455c0f75d48f2bb81d7d3fbe1ae827f981f7db"
	ubltrDir     = "UBLTR_1.2.1_Paketi"
	ubltrVersion = "1.2.1"
)

// The FatturaPA 1.2.4 schema. Schema_VFPR12_v1.2.4.xsd, published for the
// invoices between private parties, is the same file.
const (
	fpaURL     = "https://www.fatturapa.gov.it/export/documenti/fatturapa/v1.5/" + fpaFile
	fpaFile    = "Schema_VFPA12_v1.2.4.xsd"
	fpaSum     = "0b238434b0ad24c4cfc543afd6d1adcabc5978cdeab0b4235b0bc72f748e7b31"
	fpaVersion = "1.2.4"
	nsFPA      = "http://ivaservizi.agenziaentrate.gov.it/docs/xsd/fatture/v1.2"
	nsDS       = "http://www.w3.org/2000/09/xmldsig#"
)

// The Facturae schemas compiled with -facturae, from the oldest version, and
// the URL they are published at.
var facturaeFiles = []struct{ version, ns, name, sum string }{
	{"3.2", "http://www.facturae.es/Facturae/2009/v3.2/Facturae", "Facturaev3_2.xml", "05f390ac7e2fd36da6567185cd0e420764e304b6ba491af51a8a100b07283396"},
	{"3.2.1", "http://www.facturae.es/Facturae/2014/v3.2.1/Facturae", "Facturaev3_2_1.xml", "f0f24f27729db91fdd90b715a5dc16f2d779612b4e9e9f193c2903f0e67dc6a6"},
	{"3.2.2", "http://www.facturae.gob.es/formato/Versiones/Facturaev3_2_2.xml", "Facturaev3_2_2.xml", "b4bbcd587f5fb0a8a906336cca09b0a40d06ffaa78c6a62f6e438c4e6ea86e07"},
}

const (
	facturaeURL  = "https://www.facturae.gob.es/content/dam/facturae/formato/versiones/"
	facturaeRoot = "Facturae"
)

// The ebInterface schemas compiled with -ebinterface, from the oldest
// version: the files of the repository of AUSTRIAPRO at a pinned commit
// (www.ebinterface.at publishes the same schemas up to 6.0, with CRLF line
// ends, and no longer the 6.1 one).
const (
	ebInterfaceOrigin = "AUSTRIAPRO, repository austriapro/ebinterface-standards (commit f7e4e4ec8778b7da2bc3468ed976a396fa8b6b29)"
	ebInterfaceDir    = "https://raw.githubusercontent.com/austriapro/ebinterface-standards/f7e4e4ec8778b7da2bc3468ed976a396fa8b6b29/schemas/"
	ebInterfaceRoot   = "Invoice"
	// nsEbInterface43Ext is the namespace of the extension elements of
	// ebInterface 4.3, compiled as elements that are not checked.
	nsEbInterface43Ext = "http://www.ebinterface.at/schema/4p3/extensions/ext"
)

var ebInterfaceFiles = []struct{ version, ns, name, sum string }{
	{"4.3", "http://www.ebinterface.at/schema/4p3/", "ebInterface4p3/Invoice.xsd", "1ebfdaced88b015f87226e18c7408985c2c9c9641404eec181c5523ed6844030"},
	{"5.0", "http://www.ebinterface.at/schema/5p0/", "ebInterface5p0/Invoice.xsd", "91ed6bf954e5c47c10fb4518f7b6b65a810e410b64fb44df5acede92e70a0a12"},
	{"6.0", "http://www.ebinterface.at/schema/6p0/", "ebInterface6p0/Invoice.xsd", "cb66860e9ffba3bfa9e6a5001c3a87010504fe1d3ea9387d7cbfac806486cc49"},
	{"6.1", "http://www.ebinterface.at/schema/6p1/", "ebInterface6p1/Invoice.xsd", "8c736ca0953c5b0128210bc75dfa1b8b96e9743e856b5d339eaf825c137fab7c"},
}

// The Finvoice schemas of Finanssiala (Finance Finland) compiled with
// -finvoice, by version, from the page of the standard
// (https://www.finanssiala.fi/en/topics/finvoice-standard/: "All materials
// on this page are freely usable"). The page links the 3.0 file twice, dated
// 1.12.2020 and 27.9.2023 (css/270923/Finvoice3.0.xsd, beside the style
// sheets of that date): the same file, which says "Modified 17.12.2020 (back
// to version 11/2019". The 2.01 file says "Modified 1.4.2013". The schemas
// have no target namespace.
var finvoiceFiles = map[string]struct{ file, sum, prefix string }{
	"3.0":  {"Finvoice3.0.xsd", "03ba971b4eeb002e06e7d503a89ed58b67cf0516284b206bf25f664799d3b4c8", "finvoice"},
	"2.01": {"Finvoice2.01.xsd", "7165e571e12dba404b77edd8b7660f9960560883e8d82a6257a140f478e9adc6", "finvoice201"},
}

const (
	finvoiceDir  = "https://file.finanssiala.fi/finvoice/"
	finvoiceRoot = "Finvoice"
)

// The XML schemas of the French e-reporting (flux 10) compiled with
// -ereporting, from the FNFE-MPE France_RFE package 1.4.0.04: the files of
// the repository at the commit of the release tag, the main schema first.
// The root element, Report, is in no namespace, and so are the elements of
// the other schemas, whose types alone are in their target namespace.
const (
	ereportingOrigin  = "FNFE-MPE France_RFE 1.4.0.04 (tag v1.4.0.04, commit 97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d)"
	ereportingDir     = "https://raw.githubusercontent.com/fnfempe/France_RFE/97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d/FNFE_RFE_INVOICE/Flux10/xsd/"
	ereportingVersion = "1.4.0.04"
	ereportingRoot    = "Report"
)

var ereportingFiles = []pinnedFile{
	{"ereporting.xsd", "b6e355094f08e9d90dd6bfaed42319ef490f4dc1a11b1b6b7473b9c35b27d546"},
	{"report.xsd", "059cea2615bca67b07df167d3e5b65d8658477f8a12a8723d3fc227f35cb8403"},
	{"transaction.xsd", "ab5139608ec5754227c37b471cdec3b7434dcb21340d9b8c8d98bfc60e6ec841"},
	{"payment.xsd", "bf41d73aad46efdf8a26699f6dc7777f54051d8795f85faf1272cd2095b9a048"},
	{"parametre.xsd", "5971f3f2080e7057a4034121703ebdf403dda0d8f0e41e33987dc432c8671bad"},
}

// The schemas of the invoice data of Online Számla 3.0 compiled with
// -onlineszamla, the main one first: invoiceData.xsd and invoiceBase.xsd of
// the repository of the NAV nav-gov-hu/Online-Invoice at its latest commit,
// and common.xsd of the repository nav-gov-hu/Common at the tag
// Common-1.0.RC3, the version that the XML catalog of Online-Invoice
// (src/schemas/nav/gov/hu/OSA/catalog.xml) names. The release common-1.0.0
// of that repository only adds types that invoiceData.xsd does not use.
// Both repositories are under the MIT licence of the NAV.
const (
	onlineSzamlaOrigin  = "NAV, repositories nav-gov-hu/Online-Invoice (commit cc7a775d6dce361311e409abb9934eb755f2749c) and nav-gov-hu/Common (tag Common-1.0.RC3, commit 1f37f991fd9fb606b29aac9d8e367d52616e3d69), MIT licence"
	onlineSzamlaVersion = "3.0"
	onlineSzamlaRoot    = "InvoiceData"
	nsOnlineSzamlaData  = "http://schemas.nav.gov.hu/OSA/3.0/data"
	nsOnlineSzamlaBase  = "http://schemas.nav.gov.hu/OSA/3.0/base"
	nsNTCACommon        = "http://schemas.nav.gov.hu/NTCA/1.0/common"
)

var onlineSzamlaFiles = []struct{ ns, name, url, sum string }{
	{nsOnlineSzamlaData, "invoiceData.xsd", "https://raw.githubusercontent.com/nav-gov-hu/Online-Invoice/cc7a775d6dce361311e409abb9934eb755f2749c/src/schemas/nav/gov/hu/OSA/invoiceData.xsd", "e9053b21904c406adb8fce87cb83361f888247e6cd6409eac4aa651de7a86c1d"},
	{nsOnlineSzamlaBase, "invoiceBase.xsd", "https://raw.githubusercontent.com/nav-gov-hu/Online-Invoice/cc7a775d6dce361311e409abb9934eb755f2749c/src/schemas/nav/gov/hu/OSA/invoiceBase.xsd", "49362a6ede64afcfeba1c5c3726f6216e3a8cd1dbad0c071b85811759ad4acc9"},
	{nsNTCACommon, "common.xsd", "https://raw.githubusercontent.com/nav-gov-hu/Common/1f37f991fd9fb606b29aac9d8e367d52616e3d69/src/schemas/nav/gov/hu/NTCA/common.xsd", "9b323063773718c0bbd9ce3cb22e30e6fac409fb3b6327e39d59e7aab9759541"},
}

// The schemas of the Polish structured invoices compiled with -ksef, the
// main ones first: schemat_FA(3)_v1-0E.xsd, the schema of the logical
// structure FA(3) published by the Polish Ministry of Finance in the
// Central Repository of Electronic Document Templates (crd.gov.pl/wzor/
// 2025/06/25/13775), schemat_FA_RR(1)_v1-1E.xsd, that of the logical
// structure FA_RR(1) of the VAT RR invoice, which the buyer of agricultural
// products issues to a flat-rate farmer (crd.gov.pl/wzor/2026/03/06/14189),
// and the three schemas of the domain types that both import
// (StrukturyDanych_v10-0E.xsd, which includes ElementarneTypyDanych_v10-0E.xsd,
// which includes KodyKrajow_v10-0E.xsd). The files are those of the
// repository of the Ministry CIRFMF/ksef-docs (faktury/schemy/FA and
// faktury/schemy/RR), under the MIT licence, at a pinned commit: the main
// schemas are the files of crd.gov.pl, byte for byte; the domain schemas
// are those of crd.gov.pl with relative includes. The main schemas import
// the domain types by their absolute location on crd.gov.pl, which
// ksefFiles maps to its file, as an XML catalog does. The two structures
// are compiled into one schema set with two roots, Faktura in the
// namespace of each, which share the domain types.
const (
	ksefOrigin  = "Ministerstwo Finansów, logical structures FA(3) of 25.06.2025 (crd.gov.pl/wzor/2025/06/25/13775) and FA_RR(1) of 06.03.2026 (crd.gov.pl/wzor/2026/03/06/14189), repository CIRFMF/ksef-docs (commit dc1b4a21c698fef964d3ce6484012552874cb0e6), MIT licence"
	ksefVersion = "FA(3)"
	ksefRoot    = "Faktura"
	nsKSeFFA3   = "http://crd.gov.pl/wzor/2025/06/25/13775/"
	nsKSeFRR    = "http://crd.gov.pl/wzor/2026/03/06/14189/"
	nsKSeFTypes = "http://crd.gov.pl/xml/schematy/dziedzinowe/mf/2022/01/05/eD/DefinicjeTypy/"
	ksefRaw     = "https://raw.githubusercontent.com/CIRFMF/ksef-docs/dc1b4a21c698fef964d3ce6484012552874cb0e6/faktury/schemy/"
)

// ksefFiles lists the schemas of FA(3) and FA_RR(1): their file, the
// absolute location by which another schema imports them ("" for none),
// their URL in the repository and their SHA-256. The main schemas are
// ksefFiles[ksefMainFA3] and ksefFiles[ksefMainRR].
var ksefFiles = []struct{ name, loc, url, sum string }{
	{"schemat_FA(3)_v1-0E.xsd", "", ksefRaw + "FA/schemat_FA%283%29_v1-0E.xsd", "b646b6b525f51adf1bb2545f111fc8ca6e7aa6dd2f98948f1667d3695c06d958"},
	{"StrukturyDanych_v10-0E.xsd", nsKSeFTypes + "StrukturyDanych_v10-0E.xsd", ksefRaw + "FA/bazowe/StrukturyDanych_v10-0E.xsd", "cb08348374598e1e716e086c40d740390fb9e1bfa3aba1f4ec4cba0e1ef6d60f"},
	{"ElementarneTypyDanych_v10-0E.xsd", "", ksefRaw + "FA/bazowe/ElementarneTypyDanych_v10-0E.xsd", "8daf4d3771de200b26b697294cc906a2add3de9acfbbd97f4b1bd4fc0e5ecb2f"},
	{"KodyKrajow_v10-0E.xsd", "", ksefRaw + "FA/bazowe/KodyKrajow_v10-0E.xsd", "48be2a9f181d7ff80f185c62491ba12604c5cacbbe21af8e2aaaf2c585bbd214"},
	{"schemat_FA_RR(1)_v1-1E.xsd", "", ksefRaw + "RR/schemat_FA_RR%281%29_v1-1E.xsd", "3edf1c313bbb38d933ca73c0d054f72aa3b7ecba3bf2b9b57847269b4f290c45"},
}

// The indexes of the main schemas in ksefFiles.
const (
	ksefMainFA3 = 0
	ksefMainRR  = 4
)

// The schema of TEAPPSXML 3.0 compiled with -teappsxml: the invoice schema
// of Tieto Finland Oy (Value Networks), version 3.0 of 26.3.2018 updated on
// 30.9.2019, linked from https://www.tieto.com/en/campaign/2026/teappsxml/
// and copyrighted by Tieto without a licence: it is downloaded, not copied
// into the repository. The root element, INVOICE_CENTER, is in no
// namespace.
const (
	teappsxmlOrigin  = "Tieto Finland Oy, Value Networks, TEAPPSXML v.3.0 invoice schema of 26.3.2018, updated 30.9.2019"
	teappsxmlDir     = "https://www.tieto.com/siteassets/04-indtech/teappsxml/"
	teappsxmlVersion = "3.0"
	teappsxmlRoot    = "INVOICE_CENTER"
)

var teappsxmlFiles = []pinnedFile{
	{"teappsxmlv30_schema_invoices.xsd", "0175e0977828ab9d008ba65c5d04ac0b9577a60fe26cac69eb03feb5518d20cd"},
}

// The schema of the Estonian e-invoice compiled with -earve: version 1.2.EN
// of 28.08.2018, published by ITL with the descriptions of the format. The
// root element, E_Invoice, is in no namespace.
const (
	earveOrigin  = "ITL (Eesti Infotehnoloogia ja Telekommunikatsiooni Liit), Estonian e-invoice description 1.2.EN, schema of 28.08.2018"
	earveDir     = "https://wp.itl.ee/files/IoB/uued/"
	earveVersion = "1.2.EN"
	earveRoot    = "E_Invoice"
)

var earveFiles = []pinnedFile{
	{"e-invoice_ver1.2.EN.xsd", "f62932cd7ad2ebe28f7403d1ecaab13e95dcceb5c8f36993cbaeb5ccafec73c7"},
}

// The schema of the Slovenian e-SLOG 2.0 invoice compiled with -eslog,
// from the archive of the English documentation of August 2020 that ePOS
// publishes (https://www.epos.si/eslog). The SL archive holds the same
// schema. The root element, Invoice, is in the namespace urn:eslog:2.00.
const (
	eslogOrigin     = "ePOS (Center za e-poslovanje Slovenije) for the Chamber of Commerce and Industry of Slovenia (GZS), e-SLOG 2.0 electronic invoice, documentation of August 2020"
	eslogArchive    = "https://epos.si/assets/docs/e-SLOG-2.0-08-2020-EN.zip"
	eslogArchiveSum = "02094e3b114ccd0a130574f433357e82925c64d042d5ccade135d10fff6e1e47"
	eslogVersion    = "2.0"
	eslogRoot       = "Invoice"
	nsESLOG         = "urn:eslog:2.00"
)

var eslogFiles = []pinnedFile{
	{"eSLOG20_INVOIC_v200.xsd", "cc6cd50a390e0f5db72f42a532e2fc6947d7346c52f71c54be86db0c0f9c9fce"},
}

// The schema of the Czech ISDOC 6.0.2 invoice compiled with -isdoc, from
// the archive of the schemas of version 6.0.2 of 2022-03-23 published on
// isdoc.cz, under its directory xsd. The main schema,
// isdoc-invoice-dsig-6.0.2.xsd, redefines the group Signature of
// isdoc-invoice-6.0.2.xsd, which defines the root element Invoice in the
// namespace http://isdoc.cz/namespace/2013.
const (
	isdocOrigin = "MVČR (Ministerstvo vnitra České republiky), ISDOC, Czech national standard for e-invoicing, version 6.0.2 of 2022-03-23"
	// isdocNotice is the notice of the schema, which its licence requires in
	// all its copies: the tables, derived from it, carry it.
	isdocNotice = `The tables below are derived from the schema of ISDOC, distributed under this notice:

	(c) 2022 MVČR, https://www.mvcr.cz/
	(c) 2010-2014 ICT UNIE o.s., http://www.ictu.cz/
	(c) 2009 Sdružení pro informační společnost, http://www.spis.cz/

	Permission to use, copy, modify and distribute this schema and its
	documentation for any purpose and without fee is hereby granted in
	perpetuity, provided that the above copyright notice and this paragraph
	appear in all copies. The copyright holders make no representation about the
	suitability of the schema for any purpose. It is provided "as is" without
	expressed or implied warranty.

	Neither the name of the SPIS, ICT UNIE, nor the name ISDOC may be used to
	endorse or promote products derived from this software without specific
	prior written permission.

`
	isdocArchive    = "https://isdoc.cz/dist/isdoc-schema-6.0.2-20220323.zip"
	isdocArchiveSum = "028e248a39f23e18d2ecdfa41b6d36ef62488221ee48a4b729e47cc09898cfda"
	isdocDir        = "xsd/"
	isdocVersion    = "6.0.2"
	isdocRoot       = "Invoice"
	nsISDOC         = "http://isdoc.cz/namespace/2013"
)

var isdocFiles = []pinnedFile{
	{"isdoc-invoice-dsig-6.0.2.xsd", "b09f376dc8d5e1d87e29337b7b2fd0ff557fea52a4c7e41699479094f781860e"},
	{"isdoc-invoice-6.0.2.xsd", "fb5de36fe7b5517acb8aa0c7950d91f8e28910e63b8cdcaaf7db0b0f4f0420bb"},
}

// rootDoc is a document of a single schema set: its main schema and its
// root element.
type rootDoc struct{ file, ns, root string }

// ublDocs lists the UBL documents compiled, in the order of the generated
// roots: their main schema in the package and their root element.
var ublDocs = []rootDoc{
	{"xsdrt/maindoc/UBL-Invoice-2.1.xsd", "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2", "Invoice"},
	{"xsdrt/maindoc/UBL-CreditNote-2.1.xsd", "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2", "CreditNote"},
}

// ublExtensionDocs lists the schemas of the UBL extensions compiled, with
// the global element that ext:ExtensionContent may hold. The Croatian schema
// is placed beside the common UBL schemas, whose files it imports by name.
var ublExtensionDocs = []rootDoc{
	{"xsdrt/common/HRExtensionAggregateComponents-1.xsd", nsHR, "HRFISK20Data"},
}

// ciiSet describes a complete UN/CEFACT schema compiled with -cii (a Cross
// Industry Invoice) or -cdar (a Cross Domain Acknowledgement and Response).
type ciiSet struct {
	prefix string // prefix of the generated identifiers
	origin string // publisher and release, for the generated comments
	// ns and root are the namespace and the local name of the root element;
	// title names the schema in the generated comments.
	ns, root, title string
	// The files are in the zip archive at archive (SHA-256 archiveSum),
	// under dir; or, when archive is empty, at the URL dir + name.
	archive, archiveSum string
	dir                 string
	files               []pinnedFile // every schema file, the main one first
}

// pinnedFile is a schema file and its SHA-256.
type pinnedFile struct{ name, sum string }

// ciiSets lists the schemas -cii compiles, by version.
var ciiSets = map[string]ciiSet{
	"D16B": {
		prefix:     "d16b",
		ns:         nsRSM,
		root:       ciiRoot,
		title:      "UN/CEFACT CII D16B",
		origin:     "KoSIT validator configuration for XRechnung 3.0.2, release 2026-08-31",
		archive:    "https://github.com/itplr-kosit/validator-configuration-xrechnung/releases/download/v2026-08-31/xrechnung-3.0.2-validator-configuration-2026-08-31.zip",
		archiveSum: "2530cd107c414511c5d0462ec10f886910395abfca820db82e83d70bf01221a8",
		dir:        "resources/cii/16b/xsd/",
		files: []pinnedFile{
			{"CrossIndustryInvoice_100pD16B.xsd", "3baf143b90f289d62c5dfb086aa51fa183490a2d0b38a40c6b31dcae0760f2ba"},
			{"CrossIndustryInvoice_QualifiedDataType_100pD16B.xsd", "6649215914728652e883662bec1d3eab008c215e86a59f3bb417db9723ee8c5c"},
			{"CrossIndustryInvoice_ReusableAggregateBusinessInformationEntity_100pD16B.xsd", "1c42244298a863bcc0b5196983ff0a5d084fcabe58aea77ef82b242e7cd0ddfd"},
			{"CrossIndustryInvoice_UnqualifiedDataType_100pD16B.xsd", "04fce6f6f28521886731294be18a4e6bb5cb3003456457d99ad5c4d3e652f497"},
		},
	},
	"D22B": {
		prefix: "d22b",
		ns:     nsRSM,
		root:   ciiRoot,
		title:  "UN/CEFACT CII D22B",
		origin: "FNFE-MPE France_RFE 1.4.0.04 (tag v1.4.0.04, commit 97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d)",
		dir:    "https://raw.githubusercontent.com/fnfempe/France_RFE/97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d/FNFE_RFE_INVOICE/CII/1xsd-CII_D22B_uncoupled/",
		files: []pinnedFile{
			{"CrossIndustryInvoice_100pD22B.xsd", "7be4b747f29e12634d269e5b456e1d58d7aece2817e23a2ea656bbf78afed80f"},
			{"CrossIndustryInvoice_100pD22B_urn_un_unece_uncefact_data_standard_QualifiedDataType_100.xsd", "bc85893ae92561a9a9a760d1d624f340694858ea9b760c9167598da8cc2abe39"},
			{"CrossIndustryInvoice_100pD22B_urn_un_unece_uncefact_data_standard_ReusableAggregateBusinessInformationEntity_100.xsd", "da59380415e1efe1032e0f787986961efd69c6689906747ed56fd4d17c4dfe61"},
			{"CrossIndustryInvoice_100pD22B_urn_un_unece_uncefact_data_standard_UnqualifiedDataType_100.xsd", "58acb786f7cab1d70bb179ec6ff3add2e57fdb55f1c3995d3e05887bd2d717a9"},
		},
	},
}

// cdarSet is the schema compiled with -cdar: the UN/CEFACT Cross Domain
// Acknowledgement and Response D22B of the FNFE-MPE France_RFE package
// 1.4.0.04 (FNFE_RFE_INVOICE/CDAR/1xsd-CDAR_D22B_uncoupled), the syntax of
// the statuses of the life cycle of the French invoices (CDV). Uncoupled,
// it imports none of the code list schemas of its directory.
var cdarSet = ciiSet{
	prefix: "cdar",
	ns:     nsCDAR,
	root:   cdarRoot,
	title:  "UN/CEFACT CDAR D22B",
	origin: "FNFE-MPE France_RFE 1.4.0.04 (tag v1.4.0.04, commit 97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d)",
	dir:    "https://raw.githubusercontent.com/fnfempe/France_RFE/97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d/FNFE_RFE_INVOICE/CDAR/1xsd-CDAR_D22B_uncoupled/",
	files: []pinnedFile{
		{"CrossDomainAcknowledgementAndResponse_100pD22B.xsd", "cacdfe3cfe0e105f9f53d8392ccc36d0a322dd2eed270a569b725f23b16b85a1"},
		{"CrossDomainAcknowledgementAndResponse_100pD22B_urn_un_unece_uncefact_data_standard_QualifiedDataType_100.xsd", "35fb52e4ce999bebe065291a000456bd1e916994639e8ddddfda20790e3ba3c1"},
		{"CrossDomainAcknowledgementAndResponse_100pD22B_urn_un_unece_uncefact_data_standard_ReusableAggregateBusinessInformationEntity_100.xsd", "055355fac00e61a9475a154c8f1361bee517049aaff6adecdcc966d0baaf33f4"},
		{"CrossDomainAcknowledgementAndResponse_100pD22B_urn_un_unece_uncefact_data_standard_UnqualifiedDataType_100.xsd", "1953681991569751c95fbc34a39c8aea5a5a0e9c82234185ad30df902958b4c9"},
	},
}

// Namespace and root element of a CII invoice and of a CDAR message.
const (
	nsRSM    = "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
	ciiRoot  = "CrossIndustryInvoice"
	nsCDAR   = "urn:un:unece:uncefact:data:standard:CrossDomainAcknowledgementAndResponse:100"
	cdarRoot = "CrossDomainAcknowledgementAndResponse"
)

// Conventional prefixes of the namespaces, used in display names.
var prefixes = map[string]string{
	"urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100":                       "rsm",
	"urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100": "ram",
	"urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100":                        "udt",
	"urn:un:unece:uncefact:data:standard:QualifiedDataType:100":                          "qdt",

	"urn:oasis:names:specification:ubl:schema:xsd:Invoice-2":                   "ubl",
	"urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2":                "cn",
	"urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2": "cac",
	"urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2":     "cbc",
	"urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2": "ext",
	"urn:oasis:names:specification:ubl:schema:xsd:UnqualifiedDataTypes-2":      "udt",
	"urn:oasis:names:specification:ubl:schema:xsd:QualifiedDataTypes-2":        "qdt",
	"urn:un:unece:uncefact:data:specification:CoreComponentTypeSchemaModule:2": "ccts-cct",

	nsCDAR: "rsm",
	nsHR:   "hrextac",

	nsFPA: "p",
	nsDS:  "ds",

	"http://www.facturae.es/Facturae/2009/v3.2/Facturae":              "fe32",
	"http://www.facturae.es/Facturae/2014/v3.2.1/Facturae":            "fe321",
	"http://www.facturae.gob.es/formato/Versiones/Facturaev3_2_2.xml": "fe322",

	"http://www.ebinterface.at/schema/4p3/": "eb43",
	"http://www.ebinterface.at/schema/5p0/": "eb50",
	"http://www.ebinterface.at/schema/6p0/": "eb60",
	"http://www.ebinterface.at/schema/6p1/": "eb61",
	nsEbInterface43Ext:                      "eb43ext",

	nsESLOG: "eslog",

	nsISDOC: "isdoc",

	nsOnlineSzamlaData: "data",
	nsOnlineSzamlaBase: "base",
	nsNTCACommon:       "common",

	nsKSeFFA3:   "fa3",
	nsKSeFRR:    "farr",
	nsKSeFTypes: "etd",

	"report":      "rep",
	"transaction": "trs",
	"payment":     "pay",
	"parametre":   "param",
}

func main() {
	out := flag.String("o", "", "output file (default tables_gen.go, cii_d16b_tables_gen.go with -cii D16B, ubl_tables_gen.go with -ubl)")
	ubl := flag.Bool("ubl", false, "compile the OASIS UBL 2.1 schemas of Invoice and CreditNote")
	zipPath := flag.String("zip", "", "with -ubl: path of "+ublArchive+" (downloaded from "+ublURL+" when empty); with -ubltr: path of "+ubltrArchive+" (downloaded from "+ubltrURL+" when empty)")
	hrPath := flag.String("hr", "", "with -ubl: path of the Croatian package "+hrArchive+" (downloaded from "+hrURL+" when empty)")
	cii := flag.String("cii", "", "compile the complete UN/CEFACT CII schema of this version (D16B or D22B)")
	srcPath := flag.String("src", "", "with -cii: the KoSIT archive (D16B) or a directory holding the schema files; with -fatturapa: the schema file; with -facturae and -ereporting: a directory holding the schema files (downloaded when empty)")
	fpa := flag.Bool("fatturapa", false, "compile the FatturaPA "+fpaVersion+" schema")
	facturae := flag.Bool("facturae", false, "compile the Facturae 3.2, 3.2.1 and 3.2.2 schemas")
	ebInterface := flag.Bool("ebinterface", false, "compile the ebInterface 4.3, 5.0, 6.0 and 6.1 schemas")
	finvoice := flag.String("finvoice", "", "compile the Finvoice schema of this version (3.0 or 2.01)")
	cdar := flag.Bool("cdar", false, "compile the UN/CEFACT CDAR D22B schema of the French life cycle statuses")
	ereporting := flag.Bool("ereporting", false, "compile the schemas of the French e-reporting (flux 10)")
	onlineSzamla := flag.Bool("onlineszamla", false, "compile the schemas of the invoice data of Online Számla "+onlineSzamlaVersion)
	earve := flag.Bool("earve", false, "compile the schema of the Estonian e-invoice (e-arve) "+earveVersion)
	ksef := flag.Bool("ksef", false, "compile the schema of the Polish structured invoice "+ksefVersion)
	teappsxml := flag.Bool("teappsxml", false, "compile the TEAPPSXML "+teappsxmlVersion+" schema of Tieto")
	eslog := flag.Bool("eslog", false, "compile the schema of the Slovenian e-SLOG "+eslogVersion+" invoice")
	isdoc := flag.Bool("isdoc", false, "compile the schema of the Czech ISDOC "+isdocVersion+" invoice")
	ubltr := flag.Bool("ubltr", false, "compile the UBL-TR "+ubltrVersion+" schema of the Invoice document")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gen [-o tables_gen.go] <directory of the Factur-X XSD files>")
		fmt.Fprintln(os.Stderr, "       gen -cii D16B|D22B [-src path] [-o cii_d16b_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -ubl [-zip "+ublArchive+"] [-hr \""+hrArchive+"\"] [-o ubl_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -fatturapa [-src "+fpaFile+"] [-o fatturapa_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -facturae [-src dir] [-o facturae_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -ebinterface [-src dir] [-o ebinterface_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -finvoice 3.0|2.01 [-src file] [-o finvoice_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -cdar [-src dir] [-o cdar_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -ereporting [-src dir] [-o ereporting_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -onlineszamla [-src dir] [-o onlineszamla_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -earve [-src dir] [-o earve_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -ksef [-src dir] [-o ksef_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -teappsxml [-src dir] [-o teappsxml_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -eslog [-src dir|zip] [-o eslog_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -isdoc [-src dir|zip] [-o isdoc_tables_gen.go]")
		fmt.Fprintln(os.Stderr, "       gen -ubltr [-zip "+ubltrArchive+"] [-o ubltr_tables_gen.go]")
		flag.PrintDefaults()
	}
	flag.Parse()
	var (
		src []byte
		err error
	)
	if *ubltr {
		// Compiled on its own: -zip and -o are the only other flags.
		n := flag.NFlag()
		if *zipPath != "" {
			n--
		}
		if *out != "" {
			n--
		}
		if n != 1 || flag.NArg() != 0 {
			flag.Usage()
			os.Exit(2)
		}
		if *out == "" {
			*out = "ubltr_tables_gen.go"
		}
		writeTables(*out)(generateUBLTR(*zipPath))
		return
	}
	if *onlineSzamla || *teappsxml || *eslog || *isdoc || *ksef {
		// Compiled on its own: -src and -o are the only other flags.
		n := flag.NFlag()
		if *srcPath != "" {
			n--
		}
		if *out != "" {
			n--
		}
		if n != 1 || flag.NArg() != 0 {
			flag.Usage()
			os.Exit(2)
		}
		if *ksef {
			if *out == "" {
				*out = "ksef_tables_gen.go"
			}
			writeTables(*out)(generateKSeF(*srcPath))
			return
		}
		if *teappsxml {
			if *out == "" {
				*out = "teappsxml_tables_gen.go"
			}
			writeTables(*out)(generateTEAPPSXML(*srcPath))
			return
		}
		if *eslog {
			if *out == "" {
				*out = "eslog_tables_gen.go"
			}
			writeTables(*out)(generateESLOG(*srcPath))
			return
		}
		if *isdoc {
			if *out == "" {
				*out = "isdoc_tables_gen.go"
			}
			writeTables(*out)(generateISDOC(*srcPath))
			return
		}
		if *out == "" {
			*out = "onlineszamla_tables_gen.go"
		}
		writeTables(*out)(generateOnlineSzamla(*srcPath))
		return
	}
	others := *ereporting || *cdar || *ebInterface || *finvoice != "" || *earve // a schema set compiled on its own
	switch {
	case *earve && *finvoice == "" && !*ebInterface && !*cdar && !*ereporting && !*facturae && !*fpa && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "earve_tables_gen.go"
		}
		src, err = generateEArve(*srcPath)
	case *finvoice != "" && !*earve && !*ebInterface && !*cdar && !*ereporting && !*facturae && !*fpa && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = finvoiceFiles[*finvoice].prefix + "_tables_gen.go"
		}
		src, err = generateFinvoice(*finvoice, *srcPath)
	case *ebInterface && *finvoice == "" && !*earve && !*cdar && !*ereporting && !*facturae && !*fpa && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "ebinterface_tables_gen.go"
		}
		src, err = generateEbInterface(*srcPath)
	case *cdar && *finvoice == "" && !*earve && !*ebInterface && !*ereporting && !*facturae && !*fpa && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "cdar_tables_gen.go"
		}
		src, err = generateCDAR(*srcPath)
	case *ereporting && *finvoice == "" && !*earve && !*ebInterface && !*cdar && !*facturae && !*fpa && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "ereporting_tables_gen.go"
		}
		src, err = generateEReporting(*srcPath)
	case !others && *facturae && !*fpa && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "facturae_tables_gen.go"
		}
		src, err = generateFacturae(*srcPath)
	case !others && *fpa && !*facturae && *cii == "" && !*ubl && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "fatturapa_tables_gen.go"
		}
		src, err = generateFatturaPA(*srcPath)
	case !others && *cii != "" && !*ubl && !*fpa && !*facturae && *zipPath == "" && *hrPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "cii_" + strings.ToLower(*cii) + "_tables_gen.go"
		}
		src, err = generateCII(*cii, *srcPath)
	case !others && *ubl && *cii == "" && !*fpa && !*facturae && *srcPath == "" && flag.NArg() == 0:
		if *out == "" {
			*out = "ubl_tables_gen.go"
		}
		src, err = generateUBLArchive(*zipPath, *hrPath)
	case !others && !*ubl && !*fpa && !*facturae && *cii == "" && *srcPath == "" && flag.NArg() == 1 && flag.Arg(0) != "" && *zipPath == "" && *hrPath == "":
		if *out == "" {
			*out = "tables_gen.go"
		}
		src, err = generate(flag.Arg(0))
	default:
		flag.Usage()
		os.Exit(2)
	}
	writeTables(*out)(src, err)
}

// writeTables returns a function that writes the generated source src to
// the file out, or exits with the error of its generation.
func writeTables(out string) func(src []byte, err error) {
	return func(src []byte, err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "gen:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(out, src, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "gen:", err)
			os.Exit(1)
		}
	}
}

// generate compiles the Factur-X schemas found in dir and returns the Go
// source.
func generate(dir string) ([]byte, error) {
	fsys := os.DirFS(dir)
	mains, version, err := findMains(fsys, dir)
	if err != nil {
		return nil, err
	}
	c := newCompiler(false)
	for i, name := range mains {
		if err := c.compileProfile(fsys, i, name); err != nil {
			return nil, fmt.Errorf("%s: %w", profiles[i].name, err)
		}
	}
	return c.emit(version, nil)
}

// generateUBLArchive reads the UBL 2.1 package from path and the Croatian
// package from hrPath, or downloads them when the path is empty, checks
// their SHA-256 and compiles the UBL schemas with the schema of the
// Croatian extension.
func generateUBLArchive(path, hrPath string) ([]byte, error) {
	zr, err := openArchive(path, ublURL, ublSum)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ublArchive, err)
	}
	hr, err := openArchive(hrPath, hrURL, hrArchiveSum)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", hrArchive, err)
	}
	data, err := fs.ReadFile(hr, hrFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", hrArchive, err)
	}
	h := sha256.Sum256(data)
	if got := hex.EncodeToString(h[:]); got != hrFileSum {
		return nil, fmt.Errorf("%s: %s: SHA-256 %s, want %s", hrArchive, hrFile, got, hrFileSum)
	}
	return generateUBL(overlay{zr, fstest.MapFS{ublExtensionDocs[0].file: &fstest.MapFile{Data: data}}})
}

// overlay is a file system that adds the files of add to FS.
type overlay struct {
	fs.FS
	add fstest.MapFS
}

func (o overlay) Open(name string) (fs.File, error) {
	if _, ok := o.add[name]; ok {
		return o.add.Open(name)
	}
	return o.FS.Open(name)
}

// openArchive reads the zip archive at path, or downloads it from url when
// path is empty, and checks its SHA-256.
func openArchive(path, url, sum string) (*zip.Reader, error) {
	var (
		data []byte
		err  error
	)
	if path != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = download(url)
	}
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(data)
	if got := hex.EncodeToString(h[:]); got != sum {
		return nil, fmt.Errorf("SHA-256 %s, want %s", got, sum)
	}
	return zip.NewReader(bytes.NewReader(data), int64(len(data)))
}

func download(url string) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}

// generateCII compiles the complete CII schema of version v, read from src
// (see ciiFiles), and returns the Go source.
func generateCII(v, src string) ([]byte, error) {
	set, ok := ciiSets[v]
	if !ok {
		return nil, fmt.Errorf("unknown CII schema version %q (known: D16B, D22B)", v)
	}
	fsys, err := ciiFiles(set, src)
	if err != nil {
		return nil, fmt.Errorf("CII %s: %w", v, err)
	}
	return compileCII(v, set, fsys)
}

// generateCDAR compiles the CDAR D22B schema, read from src (see
// ciiFiles), and returns the Go source.
func generateCDAR(src string) ([]byte, error) {
	fsys, err := ciiFiles(cdarSet, src)
	if err != nil {
		return nil, fmt.Errorf("CDAR: %w", err)
	}
	return compileCII("D22B", cdarSet, fsys)
}

// compileCII compiles the schema set whose files are in fsys: a complete
// CII schema, or the CDAR schema.
func compileCII(v string, set ciiSet, fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	if err := c.compileSingle(fsys, []rootDoc{{set.files[0].name, set.ns, set.root}}, nil); err != nil {
		return nil, fmt.Errorf("%s: %w", set.title, err)
	}
	source := "Source: " + set.origin + ","
	if set.archive != "" {
		source += "\n// " + set.archive + " (SHA-256 " + set.archiveSum + "),\n// directory " + set.dir
	} else {
		source += "\n// " + set.dir
	}
	info := &setInfo{
		prefix:  set.prefix,
		title:   set.title,
		source:  source + " (SHA-256 of each file):",
		schemas: "CII schema",
		roots:   "the root element of the CII invoice",
	}
	if set.root == cdarRoot {
		info.schemas = "CDAR schema"
		info.roots = "the root element of the CDAR message"
	}
	return c.emit(v, info)
}

// ciiFiles returns the schema files of set, each checked against its
// SHA-256. src is the zip archive of set (when set.archive is not empty) or
// a directory holding the files; when it is empty, the files are
// downloaded.
func ciiFiles(set ciiSet, src string) (fs.FS, error) {
	var read func(name string) ([]byte, error)
	switch {
	case set.archive != "" && (src == "" || strings.EqualFold(path.Ext(src), ".zip")):
		zr, err := openArchive(src, set.archive, set.archiveSum)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path.Base(set.archive), err)
		}
		read = func(name string) ([]byte, error) { return fs.ReadFile(zr, set.dir+name) }
	case src != "":
		read = func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(src, name)) }
	default:
		read = func(name string) ([]byte, error) { return download(set.dir + name) }
	}
	fsys := fstest.MapFS{}
	for _, f := range set.files {
		data, err := read(f.name)
		if err != nil {
			return nil, err
		}
		h := sha256.Sum256(data)
		if got := hex.EncodeToString(h[:]); got != f.sum {
			return nil, fmt.Errorf("%s: SHA-256 %s, want %s", f.name, got, f.sum)
		}
		fsys[f.name] = &fstest.MapFile{Data: data}
	}
	return fsys, nil
}

// generateUBL compiles the UBL schemas of fsys, laid out as in the UBL 2.1
// package, with the schemas of the extensions of ublExtensionDocs, and
// returns the Go source.
func generateUBL(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	if err := c.compileSingle(fsys, ublDocs, ublExtensionDocs); err != nil {
		return nil, fmt.Errorf("UBL: %w", err)
	}
	return c.emit(ublVersion, &setInfo{
		prefix: "ubl",
		title:  "OASIS UBL " + ublVersion,
		source: fmt.Sprintf("Source: %s (SHA-256 %s),\n// the runtime schemas of Invoice and CreditNote, and the schema of the Croatian\n// extension of the package %q of the Porezna uprava,\n// %s (SHA-256 %s),\n// placed as %s (SHA-256 of each file):",
			ublURL, ublSum, "UBL2.1 eRačun", hrURL, hrArchiveSum, ublExtensionDocs[0].file),
		schemas:    "UBL schemas",
		roots:      "the root element of each UBL document",
		extensions: "the global element of each extension schema, which ext:ExtensionContent may hold",
	})
}

// generateUBLTR reads the UBL-TR package from path, or downloads it when
// path is empty, checks its SHA-256 and compiles the schema of the Invoice
// document.
func generateUBLTR(path string) ([]byte, error) {
	zr, err := openArchive(path, ubltrURL, ubltrSum)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ubltrArchive, err)
	}
	fsys, err := fs.Sub(zr, ubltrDir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ubltrArchive, err)
	}
	return compileUBLTR(fsys)
}

// compileUBLTR compiles the UBL-TR schema of the Invoice document of fsys,
// laid out as the UBL 2.1 package (xsdrt/maindoc, xsdrt/common).
func compileUBLTR(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	if err := c.compileSingle(fsys, ublDocs[:1], nil); err != nil {
		return nil, fmt.Errorf("UBL-TR: %w", err)
	}
	return c.emit(ubltrVersion, &setInfo{
		prefix:  "ubltr",
		title:   "UBL-TR " + ubltrVersion,
		source:  fmt.Sprintf("Source: Gelir İdaresi Başkanlığı (GİB), %s (SHA-256 %s),\n// the runtime schemas of Invoice in %s/xsdrt (SHA-256 of each file):", ubltrURL, ubltrSum, ubltrDir),
		schemas: "UBL-TR schemas",
		roots:   "the root element of a UBL-TR invoice",
	})
}

// generateFatturaPA reads the FatturaPA schema from path, or downloads it
// when path is empty, checks its SHA-256 and compiles it.
func generateFatturaPA(path string) ([]byte, error) {
	var (
		data []byte
		err  error
	)
	if path != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = download(fpaURL)
	}
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(data)
	if got := hex.EncodeToString(h[:]); got != fpaSum {
		return nil, fmt.Errorf("%s: SHA-256 %s, want %s", fpaFile, got, fpaSum)
	}
	return compileFatturaPA(fstest.MapFS{fpaFile: &fstest.MapFile{Data: data}}, fpaFile, fpaVersion)
}

// compileFatturaPA compiles the FatturaPA schema file name of fsys, of the
// given version.
func compileFatturaPA(fsys fs.FS, name, version string) ([]byte, error) {
	c := newCompiler(true)
	c.skip = map[string]bool{nsDS: true}
	if err := c.compileSingle(fsys, []rootDoc{{name, nsFPA, "FatturaElettronica"}}, nil); err != nil {
		return nil, fmt.Errorf("FatturaPA: %w", err)
	}
	return c.emit(version, &setInfo{
		prefix:  "fpa",
		title:   "FatturaPA " + version,
		source:  fmt.Sprintf("Source: %s (SHA-256 %s),\n// the FatturaPA schema of the Agenzia delle Entrate, also published as\n// Schema_VFPR12_v1.2.4.xsd (SHA-256 of the file):", fpaURL, fpaSum),
		schemas: "FatturaPA schema",
		roots:   "the root element of a FatturaPA document",
	})
}

// generateFacturae compiles the Facturae schemas, read from the directory
// src or downloaded from facturae.gob.es when src is empty; every file must
// have the SHA-256 recorded in facturaeFiles.
func generateFacturae(src string) ([]byte, error) {
	files := fstest.MapFS{}
	for _, f := range facturaeFiles {
		var (
			data []byte
			err  error
		)
		if src != "" {
			data, err = os.ReadFile(filepath.Join(src, f.name))
		} else {
			data, err = download(facturaeURL + f.name)
		}
		if err != nil {
			return nil, fmt.Errorf("facturae %s: %w", f.version, err)
		}
		h := sha256.Sum256(data)
		if got := hex.EncodeToString(h[:]); got != f.sum {
			return nil, fmt.Errorf("facturae %s: %s: SHA-256 %s, want %s", f.version, f.name, got, f.sum)
		}
		files[f.name] = &fstest.MapFile{Data: data}
	}
	return compileFacturae(files)
}

// compileFacturae compiles the Facturae schemas of facturaeFiles, read from
// fsys, into one schema set with one root per version. The children of the
// root element are not qualified (the schemas have no elementFormDefault).
// The XML signature (ds:Signature) is an element whose content is not
// checked, the xmldsig schema being never read, and the content of the
// Extensions elements (xs:any namespace="##other" processContents="strict")
// is not checked either: the schemas that would define it are those of the
// sender.
func compileFacturae(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	c.skip = map[string]bool{nsDS: true}
	c.strictAsSkip = true
	docs := make([]rootDoc, len(facturaeFiles))
	versions := make([]string, len(facturaeFiles))
	for i, f := range facturaeFiles {
		docs[i] = rootDoc{f.name, f.ns, facturaeRoot}
		versions[i] = f.version
	}
	if err := c.compileSingle(fsys, docs, nil); err != nil {
		return nil, fmt.Errorf("facturae: %w", err)
	}
	return c.emit(facturaeFiles[len(facturaeFiles)-1].version, &setInfo{
		prefix: "facturae",
		title:  "Facturae " + strings.Join(versions, ", "),
		source: "Source: facturae.gob.es,\n// " + facturaeURL + "<file> (SHA-256 of the first 8 bytes below).\n" +
			"// Origen de los datos: Ministerio de Hacienda y Administraciones Públicas - Ministerio de Industria, Energía y Turismo.\n" +
			"// Reused under Ley 37/2007 and Real Decreto 1495/2011; the schemas give no date of update.",
		schemas: "latest Facturae schema",
		roots:   "the root element of each version: " + strings.Join(versions, ", "),
	})
}

// generateEbInterface compiles the ebInterface schemas, read from the
// directory src (one subdirectory per version, as in the repository of
// AUSTRIAPRO) or downloaded when src is empty; every file must have the
// SHA-256 recorded in ebInterfaceFiles.
func generateEbInterface(src string) ([]byte, error) {
	set := ciiSet{dir: ebInterfaceDir}
	for _, f := range ebInterfaceFiles {
		set.files = append(set.files, pinnedFile{f.name, f.sum})
	}
	fsys, err := ciiFiles(set, src)
	if err != nil {
		return nil, fmt.Errorf("ebInterface: %w", err)
	}
	return compileEbInterface(fsys)
}

// compileEbInterface compiles the ebInterface schemas of ebInterfaceFiles,
// read from fsys, into one schema set with one root per version. The
// XML signature of 4.3 (ds:Signature) and its extension elements (namespace
// ext) are elements whose content is not checked, their schemas being never
// read.
func compileEbInterface(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	c.skip = map[string]bool{nsDS: true, nsEbInterface43Ext: true}
	docs := make([]rootDoc, len(ebInterfaceFiles))
	versions := make([]string, len(ebInterfaceFiles))
	for i, f := range ebInterfaceFiles {
		docs[i] = rootDoc{f.name, f.ns, ebInterfaceRoot}
		versions[i] = f.version
	}
	if err := c.compileSingle(fsys, docs, nil); err != nil {
		return nil, fmt.Errorf("ebInterface: %w", err)
	}
	return c.emit(ebInterfaceFiles[len(ebInterfaceFiles)-1].version, &setInfo{
		prefix:  "ebInterface",
		title:   "ebInterface " + strings.Join(versions, ", "),
		source:  "Source: " + ebInterfaceOrigin + ",\n// " + ebInterfaceDir + "<file> (SHA-256 of the first 8 bytes below):",
		schemas: "latest ebInterface schema",
		roots:   "the root element of each version: " + strings.Join(versions, ", "),
	})
}

// generateFinvoice compiles the Finvoice schema of version v, read from the
// file path or downloaded from Finanssiala when path is empty, after
// checking its SHA-256.
func generateFinvoice(v, path string) ([]byte, error) {
	f, ok := finvoiceFiles[v]
	if !ok {
		return nil, fmt.Errorf("finvoice: unknown version %q (3.0 or 2.01)", v)
	}
	var (
		data []byte
		err  error
	)
	if path != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = download(finvoiceDir + f.file)
	}
	if err != nil {
		return nil, fmt.Errorf("finvoice %s: %w", v, err)
	}
	h := sha256.Sum256(data)
	if got := hex.EncodeToString(h[:]); got != f.sum {
		return nil, fmt.Errorf("finvoice %s: %s: SHA-256 %s, want %s", v, f.file, got, f.sum)
	}
	return compileFinvoice(v, fstest.MapFS{f.file: &fstest.MapFile{Data: data}})
}

// compileFinvoice compiles the Finvoice schema of version v, read from
// fsys, with the root Finvoice in no namespace. The InvoiceRow of 3.0 is a
// choice between the elements of the group InvoiceRowGroup and
// SubInvoiceRow, flattened as the nested choices of FatturaPA are; the
// content of ExternalSpecificationDetails, a wildcard of any namespace that
// the schema does not define, is not checked.
func compileFinvoice(v string, fsys fs.FS) ([]byte, error) {
	f := finvoiceFiles[v]
	c := newCompiler(true)
	c.anyAsSkip = true
	if err := c.compileSingle(fsys, []rootDoc{{f.file, "", finvoiceRoot}}, nil); err != nil {
		return nil, fmt.Errorf("finvoice %s: %w", v, err)
	}
	return c.emit(v, &setInfo{
		prefix:  f.prefix,
		title:   "Finvoice " + v,
		source:  fmt.Sprintf("Source: Finanssiala (Finance Finland), %s (SHA-256 %s),\n// published on https://www.finanssiala.fi/en/topics/finvoice-standard/ (\"All materials on this page are freely usable\"):", finvoiceDir+f.file, f.sum),
		schemas: "Finvoice schema",
		roots:   "the root element of a Finvoice " + v + " document",
	})
}

// generateEReporting compiles the e-reporting schemas, read from the
// directory src or downloaded from the France_RFE repository when src is
// empty; every file must have the SHA-256 recorded in ereportingFiles.
func generateEReporting(src string) ([]byte, error) {
	fsys, err := ciiFiles(ciiSet{dir: ereportingDir, files: ereportingFiles}, src)
	if err != nil {
		return nil, fmt.Errorf("e-reporting: %w", err)
	}
	return compileEReporting(fsys)
}

// compileEReporting compiles the e-reporting schemas of ereportingFiles,
// read from fsys, into one schema set whose root is Report. The elements
// are not qualified: the main schema has no target namespace, and the
// others no elementFormDefault.
func compileEReporting(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	if err := c.compileSingle(fsys, []rootDoc{{ereportingFiles[0].name, "", ereportingRoot}}, nil); err != nil {
		return nil, fmt.Errorf("e-reporting: %w", err)
	}
	return c.emit(ereportingVersion, &setInfo{
		prefix:  "ereporting",
		title:   "French e-reporting (flux 10)",
		source:  "Source: " + ereportingOrigin + ",\n// " + ereportingDir + " (SHA-256 of each file):",
		schemas: "France_RFE package whose e-reporting schemas are",
		roots:   "the root element of an e-reporting report",
	})
}

// generateOnlineSzamla compiles the schemas of the invoice data of Online
// Számla, read from the directory src (the three files side by side) or
// downloaded from the repositories of the NAV when src is empty; every file
// must have the SHA-256 recorded in onlineSzamlaFiles.
func generateOnlineSzamla(src string) ([]byte, error) {
	files := fstest.MapFS{}
	for _, f := range onlineSzamlaFiles {
		var (
			data []byte
			err  error
		)
		if src != "" {
			data, err = os.ReadFile(filepath.Join(src, f.name))
		} else {
			data, err = download(f.url)
		}
		if err != nil {
			return nil, fmt.Errorf("onlineszamla: %w", err)
		}
		h := sha256.Sum256(data)
		if got := hex.EncodeToString(h[:]); got != f.sum {
			return nil, fmt.Errorf("onlineszamla: %s: SHA-256 %s, want %s", f.name, got, f.sum)
		}
		files[f.name] = &fstest.MapFile{Data: data}
	}
	return compileOnlineSzamla(files)
}

// compileOnlineSzamla compiles the schemas of onlineSzamlaFiles, read from
// fsys, into one schema set whose root is InvoiceData. Their imports, which
// have no schemaLocation, are resolved by namespace.
func compileOnlineSzamla(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	c.catalog = map[string]string{}
	for _, f := range onlineSzamlaFiles {
		c.catalog[f.ns] = f.name
	}
	main := onlineSzamlaFiles[0]
	if err := c.compileSingle(fsys, []rootDoc{{main.name, main.ns, onlineSzamlaRoot}}, nil); err != nil {
		return nil, fmt.Errorf("onlineszamla: %w", err)
	}
	return c.emit(onlineSzamlaVersion, &setInfo{
		prefix:  "onlineSzamla",
		title:   "Online Számla " + onlineSzamlaVersion + " (invoice data)",
		source:  "Source: " + onlineSzamlaOrigin + ",\n// files invoiceData.xsd, invoiceBase.xsd and common.xsd (SHA-256 of the first 8 bytes below):",
		schemas: "Online Számla schemas",
		roots:   "the root element of the invoice data, InvoiceData",
	})
}

// generateKSeF compiles the schemas of FA(3), read from the directory src
// (the four files side by side) or downloaded from the repository of the
// Ministry of Finance when src is empty; every file must have the SHA-256
// recorded in ksefFiles.
func generateKSeF(src string) ([]byte, error) {
	files := fstest.MapFS{}
	for _, f := range ksefFiles {
		var (
			data []byte
			err  error
		)
		if src != "" {
			data, err = os.ReadFile(filepath.Join(src, f.name))
		} else {
			data, err = download(f.url)
		}
		if err != nil {
			return nil, fmt.Errorf("ksef: %w", err)
		}
		h := sha256.Sum256(data)
		if got := hex.EncodeToString(h[:]); got != f.sum {
			return nil, fmt.Errorf("ksef: %s: SHA-256 %s, want %s", f.name, got, f.sum)
		}
		files[f.name] = &fstest.MapFile{Data: data}
	}
	return compileKSeF(files)
}

// compileKSeF compiles the schemas of ksefFiles, read from fsys, into one
// schema set whose root is Faktura. The import of the domain types by
// their absolute location is resolved by ksefFiles.
func compileKSeF(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	c.nested = true
	c.catalog = map[string]string{}
	for _, f := range ksefFiles {
		if f.loc != "" {
			c.catalog[f.loc] = f.name
		}
	}
	docs := []rootDoc{
		{ksefFiles[ksefMainFA3].name, nsKSeFFA3, ksefRoot},
		{ksefFiles[ksefMainRR].name, nsKSeFRR, ksefRoot},
	}
	if err := c.compileSingle(fsys, docs, nil); err != nil {
		return nil, fmt.Errorf("ksef: %w", err)
	}
	return c.emit(ksefVersion, &setInfo{
		prefix:  "ksef",
		title:   "Polish structured invoices " + ksefVersion + " and FA_RR(1) (KSeF)",
		source:  "Source: " + ksefOrigin + ",\n// files schemat_FA(3)_v1-0E.xsd, StrukturyDanych_v10-0E.xsd, ElementarneTypyDanych_v10-0E.xsd, KodyKrajow_v10-0E.xsd and schemat_FA_RR(1)_v1-1E.xsd (SHA-256 of the first 8 bytes below):",
		schemas: "schema of the logical structure",
		roots:   "the root elements of a structured invoice FA(3) and of a VAT RR invoice FA_RR(1), Faktura in the namespace of each",
	})
}

// generateEArve compiles the schema of the Estonian e-invoice, read from
// the directory src or downloaded from the site of ITL when src is empty;
// the file must have the SHA-256 recorded in earveFiles.
func generateEArve(src string) ([]byte, error) {
	fsys, err := ciiFiles(ciiSet{dir: earveDir, files: earveFiles}, src)
	if err != nil {
		return nil, fmt.Errorf("e-arve: %w", err)
	}
	return compileEArve(fsys)
}

// compileEArve compiles the schema of earveFiles, read from fsys, into one
// schema set whose root is E_Invoice, in no namespace.
func compileEArve(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	if err := c.compileSingle(fsys, []rootDoc{{earveFiles[0].name, "", earveRoot}}, nil); err != nil {
		return nil, fmt.Errorf("e-arve: %w", err)
	}
	return c.emit(earveVersion, &setInfo{
		prefix:  "earve",
		title:   "Estonian e-invoice (e-arve) " + earveVersion,
		source:  "Source: " + earveOrigin + ",\n// " + earveDir + " (SHA-256 of each file):",
		schemas: "schema of the Estonian e-invoice",
		roots:   "the root element of an Estonian e-invoice",
	})
}

// generateTEAPPSXML compiles the TEAPPSXML 3.0 schema, read from the
// directory src or downloaded from Tieto when src is empty, after checking
// its SHA-256.
func generateTEAPPSXML(src string) ([]byte, error) {
	fsys, err := ciiFiles(ciiSet{dir: teappsxmlDir, files: teappsxmlFiles}, src)
	if err != nil {
		return nil, fmt.Errorf("TEAPPSXML: %w", err)
	}
	return compileTEAPPSXML(fsys)
}

// compileTEAPPSXML compiles the schema of teappsxmlFiles, read from fsys,
// into one schema set whose root is INVOICE_CENTER, in no namespace.
func compileTEAPPSXML(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	if err := c.compileSingle(fsys, []rootDoc{{teappsxmlFiles[0].name, "", teappsxmlRoot}}, nil); err != nil {
		return nil, fmt.Errorf("TEAPPSXML: %w", err)
	}
	return c.emit(teappsxmlVersion, &setInfo{
		prefix:  "teappsxml",
		title:   "TEAPPSXML " + teappsxmlVersion,
		source:  "Source: " + teappsxmlOrigin + ",\n// " + teappsxmlDir + " (SHA-256 of each file):",
		schemas: "TEAPPSXML schema",
		roots:   "the root element of a TEAPPSXML document",
	})
}

// generateESLOG compiles the schema of the Slovenian e-SLOG 2.0 invoice,
// read from the archive of ePOS (downloaded when src is empty, or the file
// src when it ends in .zip) or from the directory src; the archive and the
// schema must have the SHA-256 recorded in eslogArchiveSum and eslogFiles.
func generateESLOG(src string) ([]byte, error) {
	fsys, err := ciiFiles(ciiSet{archive: eslogArchive, archiveSum: eslogArchiveSum, files: eslogFiles}, src)
	if err != nil {
		return nil, fmt.Errorf("e-SLOG: %w", err)
	}
	return compileESLOG(fsys)
}

// compileESLOG compiles the schema of eslogFiles, read from fsys, into one
// schema set whose root is Invoice, in the namespace urn:eslog:2.00. The XML
// signature (ds:Signature) is an element whose content is not checked, the
// xmldsig schema being never read.
func compileESLOG(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	c.skip = map[string]bool{nsDS: true}
	if err := c.compileSingle(fsys, []rootDoc{{eslogFiles[0].name, nsESLOG, eslogRoot}}, nil); err != nil {
		return nil, fmt.Errorf("e-SLOG: %w", err)
	}
	return c.emit(eslogVersion, &setInfo{
		prefix:  "eslog",
		title:   "Slovenian e-SLOG " + eslogVersion + " invoice",
		source:  "Source: " + eslogOrigin + ",\n// " + eslogArchive + " (SHA-256 " + eslogArchiveSum + "),\n// file (SHA-256 of the first 8 bytes below):",
		schemas: "schema of the e-SLOG 2.0 invoice",
		roots:   "the root element of an e-SLOG 2.0 invoice",
	})
}

// generateISDOC compiles the schema of the Czech ISDOC 6.0.2 invoice, read
// from the archive of isdoc.cz (downloaded when src is empty, or the file
// src when it ends in .zip) or from the directory src, which holds the
// files of the directory xsd of the archive; the archive and the files
// must have the SHA-256 recorded in isdocArchiveSum and isdocFiles.
func generateISDOC(src string) ([]byte, error) {
	fsys, err := ciiFiles(ciiSet{archive: isdocArchive, archiveSum: isdocArchiveSum, dir: isdocDir, files: isdocFiles}, src)
	if err != nil {
		return nil, fmt.Errorf("ISDOC: %w", err)
	}
	return compileISDOC(fsys)
}

// compileISDOC compiles the schemas of isdocFiles, read from fsys, into one
// schema set whose root is Invoice, in the namespace of ISDOC, from the
// main schema isdoc-invoice-dsig-6.0.2.xsd: the group Signature that it
// redefines is a ds:Signature element whose content is not checked, the
// xmldsig schema being never read. The identity constraints of Invoice
// are compiled into the table isdocIdentities.
func compileISDOC(fsys fs.FS) ([]byte, error) {
	c := newCompiler(true)
	c.skip = map[string]bool{nsDS: true}
	c.identity = true
	if err := c.compileSingle(fsys, []rootDoc{{isdocFiles[0].name, nsISDOC, isdocRoot}}, nil); err != nil {
		return nil, fmt.Errorf("ISDOC: %w", err)
	}
	return c.emit(isdocVersion, &setInfo{
		prefix:     "isdoc",
		title:      "Czech ISDOC " + isdocVersion + " invoice",
		source:     strings.ReplaceAll(strings.ReplaceAll(isdocNotice, "\n", "\n// "), "// \t", "//\t") + "Source: " + isdocOrigin + ",\n// " + isdocArchive + " (SHA-256 " + isdocArchiveSum + "),\n// files of " + isdocDir + " (SHA-256 of the first 8 bytes below):",
		schemas:    "schema of the ISDOC 6.0.2 invoice",
		roots:      "the root element of an ISDOC 6.0.2 invoice",
		identities: "the identity constraints of the root element",
	})
}

// findMains returns the main schema of each profile.
func findMains(fsys fs.FS, dir string) ([]string, string, error) {
	mains := make([]string, len(profiles))
	var version string
	verRE := regexp.MustCompile(`(\d+\.\d+(?:\.\d+)*)`)
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.EqualFold(path.Ext(name), ".xsd") {
			return nil
		}
		base := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
		upper := strings.ToUpper(base)
		for i, p := range profiles {
			for _, tok := range p.tokens {
				if !strings.HasSuffix(upper, "_"+tok) {
					continue
				}
				if mains[i] != "" && mains[i] != name {
					return fmt.Errorf("two main schemas for %s: %s and %s", p.name, mains[i], name)
				}
				mains[i] = name
				if v := verRE.FindString(base); v != "" && newerVersion(v, version) {
					version = v
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", dir, err)
	}
	for i, m := range mains {
		if m == "" {
			return nil, "", fmt.Errorf("no main schema for profile %s in %s", profiles[i].name, dir)
		}
	}
	return mains, version, nil
}

// newerVersion reports whether the dotted version v is greater than cur
// ("" being lower than any version). The tables take the highest version
// of the main schemas: a corrigendum such as Factur-X 1.09.2 only changes
// some profiles, and the schemas of the others may keep the file names of
// the release they come from.
func newerVersion(v, cur string) bool {
	if cur == "" {
		return true
	}
	a, b := strings.Split(v, "."), strings.Split(cur, ".")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// xnode is a generic XML element of a schema document.
type xnode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []*xnode   `xml:",any"`
}

func (n *xnode) attr(name string) string {
	v, _ := n.lookupAttr(name)
	return v
}

// lookupAttr returns the value of the unqualified attribute name and whether
// it is present.
func (n *xnode) lookupAttr(name string) (string, bool) {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// is reports whether n is the XML Schema element local.
func (n *xnode) is(local string) bool {
	return n.XMLName.Space == nsXS && n.XMLName.Local == local
}

// checkAttrs reports an error when n has an unqualified attribute that is
// not in allowed: an attribute such as fixed, default or nillable would
// change the meaning of the declaration.
func (n *xnode) checkAttrs(allowed ...string) error {
	for _, a := range n.Attrs {
		if a.Name.Space != "" {
			continue
		}
		ok := false
		for _, s := range allowed {
			if a.Name.Local == s {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("unsupported attribute %s on xs:%s", a.Name.Local, n.XMLName.Local)
		}
	}
	return nil
}

// schemaDoc is one parsed schema file.
type schemaDoc struct {
	path              string // in the file system of the schemas
	data              []byte
	tns               string
	ns                map[string]string // prefixes declared on xs:schema
	imports           map[string]string // namespace: path of the imported schema (lazy imports)
	qualifiedElements bool
	qualifiedAttrs    bool // attributeFormDefault="qualified"
}

type qname struct{ space, local string }

func (q qname) String() string {
	if p, ok := prefixes[q.space]; ok {
		return p + ":" + q.local
	}
	if q.space == nsXS {
		return "xs:" + q.local
	}
	return "{" + q.space + "}" + q.local
}

// decl is a named schema component with the document that defines it.
type decl struct {
	doc  *schemaDoc
	node *xnode
}

// profileSchemas holds the components of one schema set (a Factur-X
// profile, or the UBL documents).
type profileSchemas struct {
	fsys     fs.FS
	lazy     bool // imports are read when one of their components is referenced
	docs     map[string]*schemaDoc
	complex  map[qname]decl
	simple   map[qname]decl
	elements map[qname]decl
	attrs    map[qname]decl // global attribute declarations
	groups   map[qname]decl // named model groups (xs:group, Finvoice)
	// attrGroups are the named attribute groups (xs:attributeGroup, ISDOC).
	attrGroups map[qname]decl
	files      []*schemaDoc      // in reading order
	catalog    map[string]string // file of the schema of a namespace, for the imports without schemaLocation, or of an absolute location
}

func newSchemas(fsys fs.FS, lazy bool) *profileSchemas {
	return &profileSchemas{fsys: fsys, lazy: lazy, docs: map[string]*schemaDoc{},
		complex: map[qname]decl{}, simple: map[qname]decl{}, elements: map[qname]decl{}, attrs: map[qname]decl{},
		groups: map[qname]decl{}, attrGroups: map[qname]decl{}}
}

// latin1Reader decodes the schemas declared in ISO-8859-1, as the TEAPPSXML
// schema is: every byte is the code point of its character.
func latin1Reader(charset string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
	default:
		return nil, fmt.Errorf("unsupported encoding %q", charset)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	out := make([]rune, len(data))
	for i, b := range data {
		out[i] = rune(b)
	}
	return strings.NewReader(string(out)), nil
}

func (ps *profileSchemas) load(name string) (*schemaDoc, error) {
	name = path.Clean(name)
	if doc, ok := ps.docs[name]; ok {
		return doc, nil
	}
	data, err := fs.ReadFile(ps.fsys, name)
	if err != nil {
		return nil, err
	}
	var root xnode
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	d.CharsetReader = latin1Reader
	if err := d.Decode(&root); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if !root.is("schema") {
		return nil, fmt.Errorf("%s: root element is not xs:schema", name)
	}
	doc := &schemaDoc{path: name, data: data, tns: root.attr("targetNamespace"), ns: map[string]string{}, imports: map[string]string{}}
	doc.qualifiedElements = root.attr("elementFormDefault") == "qualified"
	doc.qualifiedAttrs = root.attr("attributeFormDefault") == "qualified"
	for _, a := range root.Attrs {
		switch {
		case a.Name.Space == "xmlns":
			doc.ns[a.Name.Local] = a.Value
		case a.Name.Space == "" && a.Name.Local == "xmlns":
			doc.ns[""] = a.Value
		}
	}
	ps.docs[name] = doc
	ps.files = append(ps.files, doc)
	for _, c := range root.Children {
		qn := qname{doc.tns, c.attr("name")}
		switch {
		case c.is("import"), c.is("include"):
			loc := c.attr("schemaLocation")
			target := path.Join(path.Dir(name), loc)
			if f, ok := ps.catalog[loc]; ok && strings.Contains(loc, "://") {
				// An absolute location that the catalog maps to a file
				// (FA(3)).
				target = f
			}
			if loc == "" {
				f, ok := ps.catalog[c.attr("namespace")]
				if !ok || !c.is("import") {
					return nil, fmt.Errorf("%s: %s of %s without schemaLocation", name, c.XMLName.Local, c.attr("namespace"))
				}
				target = f
			}
			if c.is("import") && ps.lazy {
				ns := c.attr("namespace")
				if ns == doc.tns {
					return nil, fmt.Errorf("%s: import of the target namespace %s", name, ns)
				}
				doc.imports[ns] = target
				continue
			}
			sub, err := ps.load(target)
			if err != nil {
				return nil, err
			}
			if c.is("include") && sub.tns != doc.tns {
				return nil, fmt.Errorf("%s: included schema %s has target namespace %q, not %q", name, sub.path, sub.tns, doc.tns)
			}
		case c.is("complexType"):
			if err := define(ps.complex, qn, decl{doc, c}); err != nil {
				return nil, err
			}
		case c.is("simpleType"):
			if err := define(ps.simple, qn, decl{doc, c}); err != nil {
				return nil, err
			}
		case c.is("element"):
			if err := define(ps.elements, qn, decl{doc, c}); err != nil {
				return nil, err
			}
		case c.is("attribute"):
			if err := define(ps.attrs, qn, decl{doc, c}); err != nil {
				return nil, err
			}
		case c.is("group"):
			if err := define(ps.groups, qn, decl{doc, c}); err != nil {
				return nil, err
			}
		case c.is("attributeGroup"):
			if err := define(ps.attrGroups, qn, decl{doc, c}); err != nil {
				return nil, err
			}
		case c.is("redefine"):
			if err := ps.redefine(doc, c); err != nil {
				return nil, err
			}
		case c.is("annotation"):
		default:
			return nil, fmt.Errorf("%s: unsupported top-level xs:%s", name, c.XMLName.Local)
		}
	}
	return doc, nil
}

// redefine reads the schema that the xs:redefine r of doc names, which
// must have the target namespace of doc, and replaces the named model
// groups that r redefines (the Signature of the ISDOC schema for the
// validation of the signature): every reference to such a group, in either
// schema, is to the redefinition. The generator does not check that the
// redefinition restricts the original group; a redefinition that refers to
// the original (an extension) is not supported, nor is the redefinition of
// another component.
func (ps *profileSchemas) redefine(doc *schemaDoc, r *xnode) error {
	if err := r.checkAttrs("schemaLocation"); err != nil {
		return fmt.Errorf("%s: xs:redefine: %w", doc.path, err)
	}
	sub, err := ps.load(path.Join(path.Dir(doc.path), r.attr("schemaLocation")))
	if err != nil {
		return err
	}
	if sub.tns != doc.tns {
		return fmt.Errorf("%s: redefined schema %s has target namespace %q, not %q", doc.path, sub.path, sub.tns, doc.tns)
	}
	for _, g := range r.Children {
		switch {
		case g.is("annotation"):
		case g.is("group"):
			q := qname{doc.tns, g.attr("name")}
			if _, ok := ps.groups[q]; !ok {
				return fmt.Errorf("%s: xs:redefine of group %s, which %s does not define", doc.path, q, sub.path)
			}
			if refersTo(doc, g, q) {
				return fmt.Errorf("%s: redefined group %s refers to itself (not supported)", doc.path, q)
			}
			ps.groups[q] = decl{doc, g}
		default:
			return fmt.Errorf("%s: xs:redefine of xs:%s is not supported", doc.path, g.XMLName.Local)
		}
	}
	return nil
}

// refersTo reports whether n, written in doc, holds a reference to the
// group q.
func refersTo(doc *schemaDoc, n *xnode, q qname) bool {
	for _, c := range n.Children {
		if c.is("group") {
			if r, err := doc.resolve(c.attr("ref")); err == nil && r == q {
				return true
			}
		}
		if refersTo(doc, c, q) {
			return true
		}
	}
	return false
}

// define registers a top-level component, which must be new.
func define(m map[qname]decl, q qname, d decl) error {
	if prev, ok := m[q]; ok {
		return fmt.Errorf("%s: %s already defined in %s", d.doc.path, q, prev.doc.path)
	}
	m[q] = d
	return nil
}

// need reads, for lazy imports, the schema that doc imports for namespace
// ns.
func (ps *profileSchemas) need(doc *schemaDoc, ns string) error {
	if !ps.lazy || ns == nsXS || ns == doc.tns {
		return nil
	}
	loc, ok := doc.imports[ns]
	if !ok {
		return fmt.Errorf("%s: namespace %s is used but not imported", doc.path, ns)
	}
	_, err := ps.load(loc)
	return err
}

// resolve turns a QName written in doc into a namespace and local name.
func (doc *schemaDoc) resolve(s string) (qname, error) {
	prefix, local, ok := strings.Cut(s, ":")
	if !ok {
		prefix, local = "", s
	}
	uri, found := doc.ns[prefix]
	if !found {
		if prefix == "" {
			return qname{"", local}, nil
		}
		return qname{}, fmt.Errorf("%s: undeclared prefix in %q", doc.path, s)
	}
	return qname{uri, local}, nil
}

// Simple type kinds, as named in package schema.
const (
	kString   = "kString"
	kDecimal  = "kDecimal"
	kInteger  = "kInteger"
	kBoolean  = "kBoolean"
	kBase64   = "kBase64"
	kDate     = "kDate"
	kTime     = "kTime"
	kDateTime = "kDateTime"
	kDouble   = "kDouble"
)

// builtins maps the supported built-in types to their kind. The string-like
// types accept any value (their white space facet does not restrict the
// lexical space), except those of builtinPatterns.
var builtins = map[string]string{
	"string": kString, "normalizedString": kString, "token": kString, "anyURI": kString,
	"NMTOKEN": kString, "Name": kString, "NCName": kString, "language": kString, "ID": kString,
	"decimal": kDecimal,
	"integer": kInteger, "long": kInteger, "int": kInteger, "short": kInteger,
	"nonNegativeInteger": kInteger, "positiveInteger": kInteger, "byte": kInteger,
	"boolean":      kBoolean,
	"base64Binary": kBase64,
	"date":         kDate,
	"time":         kTime,
	"dateTime":     kDateTime,
	"double":       kDouble, "float": kDouble,
}

// builtinPatterns gives the pattern facet of the built-in string types whose
// pattern can be checked with package regexp.
var builtinPatterns = map[string]string{
	"language": `[a-zA-Z]{1,8}(-[a-zA-Z0-9]{1,8})*`,
}

// builtinBounds gives the inclusive bounds of the built-in integer types
// whose value space is checked: xs:byte (FA(3)).
var builtinBounds = map[string][2]string{
	"byte": {"-128", "127"},
}

// collapsing reports whether white space is collapsed for the built-in type
// (it matters for enumeration and length facets).
var collapsing = map[string]bool{"token": true, "NMTOKEN": true, "Name": true, "NCName": true, "language": true, "ID": true, "anyURI": true,
	"double": true, "float": true}

// facets of a simple type.
type gFacets struct {
	enum             []string
	pattern          []string
	min, max         int // lengths; -1 = none
	collapse         bool
	minIncl, maxIncl string // inclusive bounds; "" = none
	minExcl, maxExcl string // exclusive bounds; "" = none
	// fraction is fractionDigits + 1 and total is totalDigits, for a
	// decimal type, or totalDigits for an integer type; 0 = none.
	fraction, total int
	// members are the facets of the member types of a union, which has no
	// facet of its own; memberIdx their indices in the emitted table.
	members   []*gFacets
	memberIdx []int
}

func (f *gFacets) empty() bool {
	return f == nil || (len(f.enum) == 0 && len(f.pattern) == 0 && f.min < 0 && f.max < 0 && f.minIncl == "" && f.maxIncl == "" &&
		f.minExcl == "" && f.maxExcl == "" && f.fraction == 0 && f.total == 0 && len(f.members) == 0)
}

func (f *gFacets) key() string {
	if f.empty() {
		return ""
	}
	if len(f.members) > 0 {
		k := make([]string, len(f.members))
		for i, m := range f.members {
			k[i] = m.key()
		}
		return fmt.Sprintf("union%q", k)
	}
	k := fmt.Sprintf("%q/%q/%d/%d/%t", f.enum, f.pattern, f.min, f.max, f.collapse)
	if f.minIncl != "" || f.maxIncl != "" {
		k += fmt.Sprintf("/%q/%q", f.minIncl, f.maxIncl)
	}
	if f.minExcl != "" || f.maxExcl != "" {
		k += fmt.Sprintf("/excl:%q/%q", f.minExcl, f.maxExcl)
	}
	if f.fraction != 0 || f.total != 0 {
		k += fmt.Sprintf("/digits:%d:%d", f.fraction, f.total)
	}
	return k
}

// gSimple is a resolved simple type.
type gSimple struct {
	name   string // display name of the type, for messages
	kind   string
	facets *gFacets
}

// Content kinds, as named in package schema.
const (
	contentEmpty    = "contentEmpty"
	contentElements = "contentElements"
	contentSimple   = "contentSimple"
	contentAny      = "contentAny"
	contentSkip     = "contentSkip"
)

// gAlt is one sequence of a choice flattened into the sequence of a type
// (see alternative in package schema).
type gAlt struct {
	group, first, n int
	need            uint8
}

// gModel is a group of a content model whose groups nest (FA(3), see
// modelContent): a sequence or a choice of particles and groups. Its
// particles are flattened into the sequence of the type.
type gModel struct {
	choice, optional bool
	items            []gItem
}

// gItem is an item of a gModel: a particle of the type (group -1), with
// whether its group requires it, or a group (an index in the models of the
// type).
type gItem struct {
	group, part int
	required    bool
}

type gPart struct {
	name     string
	ns       string
	typ      *gType
	min, max int // max -1 = unbounded
}

type gAttr struct {
	name     string
	ns       string // namespace of a qualified attribute, "" for none
	simple   gSimple
	required bool
}

type gType struct {
	name     string // display name
	content  string
	choice   bool
	min, max int // occurrences of the choice, or of the wildcard
	other    string
	anyNS    bool // the wildcard admits every namespace (##any), other is unused
	simple   gSimple
	parts    []gPart
	attrs    []gAttr
	alts     []gAlt
	models   []gModel // nested groups of the content model, the root first (see modelContent)
	def      string   // default value of the element (simple content)
	profiles uint8
	id       int
	key      string
}

type compiler struct {
	// single is set for one schema set shared by several roots (UBL): named
	// complex types are compiled once and may be recursive, imports are lazy,
	// and a simple content extension that adds nothing is the type it
	// extends.
	single     bool
	byKey      map[string]*gType
	types      []*gType
	roots      []gPart
	extensions []gPart        // global elements of the extension schemas (UBL)
	files      [][]*schemaDoc // per profile
	namespaces []string
	inProgress map[string]bool
	// skip lists the namespaces whose schemas are not read: a reference to
	// one of their elements compiles to an element that is not checked.
	skip map[string]bool
	// strictAsSkip compiles a wildcard of processContents strict as skip:
	// the elements of the other namespaces are accepted unchecked, the
	// schemas that would define them not being part of the set (the
	// Extensions of Facturae).
	strictAsSkip bool
	// anyAsSkip compiles a type whose content is a wildcard of namespace
	// ##any as a type that is not checked, attributes and content (the
	// ExternalSpecificationDetails of Finvoice).
	anyAsSkip bool
	// catalog gives the file of the schema of a namespace that an import
	// without schemaLocation names (Online Számla), or of an absolute
	// location (FA(3)), as an XML catalog does.
	catalog map[string]string
	// nested compiles the content models whose groups nest into a
	// flattened sequence and a tree of groups (FA(3), see modelContent).
	nested bool
	// identity compiles the identity constraints of the root elements of a
	// single schema set into identities (ISDOC, see
	// profileCompiler.identities); without it, they stop the generator.
	identity   bool
	identities []gIdentity
}

// gIdentity is an identity constraint of a root element (see identity in
// package schema).
type gIdentity struct {
	kind     string // identityUnique, identityKey or identityKeyref
	name     string
	refer    int      // keyref: index in the identities of the key or unique constraint it refers to
	ns       string   // namespace of the steps of the selector and of the field element
	selector []string // local names of the steps of the selector, from the root
	field    string   // local name of the field
	attr     bool     // the field is an unqualified attribute, not a child element
}

func newCompiler(single bool) *compiler {
	return &compiler{single: single, byKey: map[string]*gType{}, inProgress: map[string]bool{}}
}

func (c *compiler) compileProfile(fsys fs.FS, p int, name string) error {
	ps := newSchemas(fsys, false)
	if _, err := ps.load(name); err != nil {
		return err
	}
	c.files = append(c.files, ps.files)
	pc := &profileCompiler{c: c, ps: ps, p: p, memo: map[qname]*gType{}}
	root, ok := ps.elements[qname{nsRSM, ciiRoot}]
	if !ok {
		return errors.New("no global element rsm:CrossIndustryInvoice")
	}
	part, err := pc.element(root.doc, root.node, true)
	if err != nil {
		return err
	}
	c.roots = append(c.roots, part)
	return nil
}

// compileSingle compiles the documents docs into one schema set (the UBL
// documents, or a complete CII schema), with the global elements exts of
// the extension schemas.
func (c *compiler) compileSingle(fsys fs.FS, docs, exts []rootDoc) error {
	ps := newSchemas(fsys, true)
	ps.catalog = c.catalog
	pc := &profileCompiler{c: c, ps: ps, memo: map[qname]*gType{}}
	compile := func(d rootDoc, isRoot bool) (gPart, error) {
		if _, err := ps.load(d.file); err != nil {
			return gPart{}, err
		}
		root, ok := ps.elements[qname{d.ns, d.root}]
		if !ok {
			return gPart{}, fmt.Errorf("%s: no global element %s", d.file, qname{d.ns, d.root})
		}
		if !isRoot || !c.identity {
			return pc.element(root.doc, root.node, true)
		}
		pc.identityRoot = root.node
		part, err := pc.element(root.doc, root.node, true)
		pc.identityRoot = nil
		if err != nil {
			return gPart{}, err
		}
		return part, pc.identities(root.doc, root.node)
	}
	for _, d := range docs {
		part, err := compile(d, true)
		if err != nil {
			return err
		}
		c.roots = append(c.roots, part)
	}
	for _, d := range exts {
		part, err := compile(d, false)
		if err != nil {
			return err
		}
		c.extensions = append(c.extensions, part)
	}
	c.files = append(c.files, ps.files)
	return nil
}

type profileCompiler struct {
	c    *compiler
	ps   *profileSchemas
	p    int
	memo map[qname]*gType
	// identityRoot is the declaration of the root element being compiled,
	// whose identity constraints identities compiles (ISDOC).
	identityRoot *xnode
}

// ref resolves a QName written in doc, reading the schema of its namespace
// when imports are lazy.
func (pc *profileCompiler) ref(doc *schemaDoc, s string) (qname, error) {
	q, err := doc.resolve(s)
	if err != nil {
		return q, err
	}
	return q, pc.ps.need(doc, q.space)
}

// intern returns the shared copy of t, registering it when it is new.
func (pc *profileCompiler) intern(t *gType) *gType {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%t|%d|%d|%s|%s|%s", t.name, t.content, t.choice, t.min, t.max, t.simple.kind, t.simple.name, t.simple.facets.key())
	if t.def != "" {
		fmt.Fprintf(&b, "|default:%q", t.def)
	}
	if t.content == contentAny {
		fmt.Fprintf(&b, "|any:%s:%t", t.other, t.anyNS)
	}
	for _, a := range t.attrs {
		fmt.Fprintf(&b, "|@%s{%s}:%s:%s:%s:%t", a.name, a.ns, a.simple.kind, a.simple.name, a.simple.facets.key(), a.required)
	}
	for _, p := range t.parts {
		fmt.Fprintf(&b, "|%s{%s}#%d:%d:%d", p.name, p.ns, p.typ.id, p.min, p.max)
	}
	for _, a := range t.alts {
		fmt.Fprintf(&b, "|alt%d:%d:%d:%d", a.group, a.first, a.n, a.need)
	}
	for _, m := range t.models {
		fmt.Fprintf(&b, "|model%t:%t", m.choice, m.optional)
		for _, it := range m.items {
			fmt.Fprintf(&b, ":%d.%d.%t", it.group, it.part, it.required)
		}
	}
	t.key = b.String()
	if s, ok := pc.c.byKey[t.key]; ok {
		s.profiles |= 1 << pc.p
		return s
	}
	pc.register(t)
	pc.c.byKey[t.key] = t
	return t
}

// register adds t to the types, without sharing.
func (pc *profileCompiler) register(t *gType) {
	t.profiles = 1 << pc.p
	t.id = len(pc.c.types)
	pc.c.types = append(pc.c.types, t)
}

func (pc *profileCompiler) addNamespace(ns string) {
	for _, n := range pc.c.namespaces {
		if n == ns {
			return
		}
	}
	pc.c.namespaces = append(pc.c.namespaces, ns)
}

// occurs reads minOccurs and maxOccurs of a choice or a wildcard: at most
// 254, the value 255 meaning unbounded in the tables.
func occurs(n *xnode) (min, max int, err error) {
	return occursUpTo(n, 254)
}

// occursElement reads minOccurs and maxOccurs of an element. Its maxOccurs
// may go beyond 254, as the repetitions of the EDIFACT segment groups of
// e-SLOG (9999999 lines), but not be 255, which means unbounded in the
// tables.
func occursElement(n *xnode) (min, max int, err error) {
	min, max, err = occursUpTo(n, math.MaxUint32-1)
	if err == nil && max == 255 {
		return 0, 0, fmt.Errorf("unsupported maxOccurs %q (255 means unbounded in the tables)", n.attr("maxOccurs"))
	}
	return min, max, err
}

func occursUpTo(n *xnode, limit int) (min, max int, err error) {
	min, max = 1, 1
	if s := n.attr("minOccurs"); s != "" {
		if min, err = strconv.Atoi(s); err != nil || min < 0 || min > 254 {
			return 0, 0, fmt.Errorf("unsupported minOccurs %q", s)
		}
	}
	if s := n.attr("maxOccurs"); s != "" {
		if s == "unbounded" {
			max = -1
		} else if max, err = strconv.Atoi(s); err != nil || max < 1 || max > limit {
			return 0, 0, fmt.Errorf("unsupported maxOccurs %q", s)
		}
	}
	if max >= 0 && max < min {
		return 0, 0, fmt.Errorf("maxOccurs %d < minOccurs %d", max, min)
	}
	return min, max, nil
}

// element compiles an element declaration (global or local) into a particle.
func (pc *profileCompiler) element(doc *schemaDoc, n *xnode, global bool) (gPart, error) {
	if ref := n.attr("ref"); ref != "" {
		if err := n.checkAttrs("ref", "minOccurs", "maxOccurs"); err != nil {
			return gPart{}, fmt.Errorf("%s: element %s: %w", doc.path, ref, err)
		}
		if q, err := doc.resolve(ref); err == nil && pc.c.skip[q.space] {
			pc.addNamespace(q.space)
			part := gPart{name: q.local, ns: q.space}
			part.typ = pc.intern(&gType{name: q.String() + " (not checked)", content: contentSkip})
			part.min, part.max, err = occursElement(n)
			return part, err
		}
		q, err := pc.ref(doc, ref)
		if err != nil {
			return gPart{}, err
		}
		d, ok := pc.ps.elements[q]
		if !ok {
			return gPart{}, fmt.Errorf("unknown element %s", q)
		}
		part, err := pc.element(d.doc, d.node, true)
		if err != nil {
			return gPart{}, err
		}
		part.min, part.max, err = occursElement(n)
		return part, err
	}
	name := n.attr("name")
	if name == "" {
		return gPart{}, fmt.Errorf("%s: element without name", doc.path)
	}
	allowed := []string{"name", "type", "minOccurs", "maxOccurs", "form", "default", "fixed"}
	if global {
		allowed = allowed[:2]
	}
	if err := n.checkAttrs(allowed...); err != nil {
		return gPart{}, fmt.Errorf("%s: element %s: %w", doc.path, name, err)
	}
	ns := ""
	if global || doc.qualifiedElements || n.attr("form") == "qualified" {
		ns = doc.tns
	}
	if n.attr("form") == "unqualified" {
		ns = ""
	}
	if ns != "" {
		pc.addNamespace(ns)
	}
	part := gPart{name: name, ns: ns}
	var err error
	part.min, part.max, err = occursElement(n)
	if err != nil {
		return gPart{}, fmt.Errorf("element %s: %w", name, err)
	}
	display := qname{ns, name}.String()
	if typ := n.attr("type"); typ != "" {
		q, err := pc.ref(doc, typ)
		if err != nil {
			return gPart{}, err
		}
		part.typ, err = pc.typeByName(q)
		if err != nil {
			return gPart{}, fmt.Errorf("element %s: %w", display, err)
		}
		if def, ok := n.lookupAttr("default"); ok {
			// The default value is the value of the element when it is
			// empty.
			if part.typ.content != contentSimple || len(part.typ.attrs) > 0 {
				return gPart{}, fmt.Errorf("element %s: a default value is only supported for a simple type", display)
			}
			d := *part.typ
			d.def = def
			part.typ = pc.intern(&d)
		}
		if fixed, ok := n.lookupAttr("fixed"); ok {
			// The fixed value is the only value of the element, and its
			// value when it is empty (vatDomesticReverseCharge of Online
			// Számla, a boolean fixed to true).
			if _, ok := n.lookupAttr("default"); ok || part.typ.content != contentSimple || len(part.typ.attrs) > 0 {
				return gPart{}, fmt.Errorf("element %s: a fixed value is only supported for a simple type, without default", display)
			}
			d := *part.typ
			if err := fixElement(&d.simple, fixed); err != nil {
				return gPart{}, fmt.Errorf("element %s: %w", display, err)
			}
			d.def = fixed
			part.typ = pc.intern(&d)
		}
		return part, nil
	}
	if _, ok := n.lookupAttr("default"); ok {
		return gPart{}, fmt.Errorf("element %s: a default value is only supported with a named type", display)
	}
	if _, ok := n.lookupAttr("fixed"); ok {
		return gPart{}, fmt.Errorf("element %s: a fixed value is only supported with a named type", display)
	}
	for _, c := range n.Children {
		switch {
		case c.is("complexType"):
			part.typ, err = pc.complexType(doc, c, "type of "+display)
		case c.is("simpleType"):
			var s gSimple
			s, err = pc.simpleType(doc, c, "type of "+display)
			if err == nil {
				part.typ = pc.intern(&gType{name: "type of " + display, content: contentSimple, simple: s})
			}
		case c.is("annotation"):
			continue
		case (c.is("unique") || c.is("key") || c.is("keyref")) && n == pc.identityRoot:
			// An identity constraint of the root, compiled by identities.
			continue
		default:
			err = fmt.Errorf("unsupported xs:%s", c.XMLName.Local)
		}
		if err != nil {
			return gPart{}, fmt.Errorf("element %s: %w", display, err)
		}
	}
	if part.typ == nil {
		// An element without type has the type xs:anyType, which admits
		// any attribute and any content (PAYMENT_CONTROL in the TEAPPSXML
		// schema): it is not checked.
		part.typ = pc.intern(&gType{name: "xs:anyType (not checked)", content: contentSkip})
	}
	return part, nil
}

// typeByName compiles the named type q (complex, simple or built-in).
func (pc *profileCompiler) typeByName(q qname) (*gType, error) {
	if t, ok := pc.memo[q]; ok {
		return t, nil
	}
	key := fmt.Sprint(pc.p, q)
	if pc.c.inProgress[key] {
		return nil, fmt.Errorf("recursive type %s is not supported", q)
	}
	pc.c.inProgress[key] = true
	defer delete(pc.c.inProgress, key)
	var (
		t   *gType
		err error
	)
	if d, ok := pc.ps.complex[q]; ok {
		if pc.c.single {
			t, err = pc.namedComplex(q, d)
		} else {
			t, err = pc.complexType(d.doc, d.node, q.String())
		}
	} else {
		var s gSimple
		s, err = pc.simpleByName(q)
		if err == nil {
			t = pc.intern(&gType{name: q.String(), content: contentSimple, simple: s})
		}
	}
	if err != nil {
		return nil, err
	}
	pc.memo[q] = t
	return t, nil
}

// namedComplex compiles the named complex type q of a single schema set.
// The type is registered before its content, so that it may be recursive.
func (pc *profileCompiler) namedComplex(q qname, d decl) (*gType, error) {
	base, err := pc.plainExtension(d)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", q, err)
	}
	if base == (qname{}) {
		if base, err = pc.plainComplexExtension(d.doc, d.node); err != nil {
			return nil, fmt.Errorf("%s: %w", q, err)
		}
	}
	if base != (qname{}) {
		return pc.typeByName(base)
	}
	t := &gType{name: q.String(), content: contentEmpty, min: 1, max: 1}
	pc.register(t)
	pc.memo[q] = t
	if err := pc.complexBody(d.doc, d.node, t); err != nil {
		return nil, err
	}
	return t, nil
}

// plainExtension returns the base of the complex type d when d is a simple
// content extension of a complex type that adds nothing (no attribute), the
// zero qname otherwise.
func (pc *profileCompiler) plainExtension(d decl) (qname, error) {
	var ext *xnode
	for _, c := range d.node.Children {
		switch {
		case c.is("annotation"):
		case c.is("simpleContent") && ext == nil:
			for _, e := range c.Children {
				switch {
				case e.is("annotation"):
				case e.is("extension") && ext == nil:
					ext = e
				default:
					return qname{}, nil
				}
			}
		default:
			return qname{}, nil
		}
	}
	if ext == nil || d.node.attr("mixed") == "true" {
		return qname{}, nil
	}
	for _, a := range ext.Children {
		if !a.is("annotation") {
			return qname{}, nil
		}
	}
	base, err := pc.ref(d.doc, ext.attr("base"))
	if err != nil {
		return qname{}, err
	}
	if _, ok := pc.ps.complex[base]; !ok {
		return qname{}, nil
	}
	return base, nil
}

// plainComplexExtension returns the base of the complex type n when n is a
// complex content extension of a named complex type that adds nothing (no
// particle, no attribute), the zero qname otherwise: such a type is its
// base, as the anonymous type of the Tax of a Facturae invoice line is
// TaxOutputType.
func (pc *profileCompiler) plainComplexExtension(doc *schemaDoc, n *xnode) (qname, error) {
	var ext *xnode
	for _, c := range n.Children {
		switch {
		case c.is("annotation"):
		case c.is("complexContent") && ext == nil:
			if c.attr("mixed") == "true" {
				return qname{}, nil
			}
			for _, e := range c.Children {
				switch {
				case e.is("annotation"):
				case e.is("extension") && ext == nil:
					ext = e
				default:
					return qname{}, nil
				}
			}
		default:
			return qname{}, nil
		}
	}
	if ext == nil || n.attr("mixed") == "true" {
		return qname{}, nil
	}
	for _, a := range ext.Children {
		if !a.is("annotation") {
			return qname{}, nil // an extension that adds content (see complexExtension)
		}
	}
	base, err := pc.ref(doc, ext.attr("base"))
	if err != nil {
		return qname{}, err
	}
	if _, ok := pc.ps.complex[base]; !ok {
		return qname{}, fmt.Errorf("complex content extension of %s, which is not a complex type", base)
	}
	return base, nil
}

// complexType compiles a complex type definition, shared with the
// structurally identical ones.
func (pc *profileCompiler) complexType(doc *schemaDoc, n *xnode, name string) (*gType, error) {
	base, err := pc.plainComplexExtension(doc, n)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if base != (qname{}) {
		return pc.typeByName(base)
	}
	t := &gType{name: name, content: contentEmpty, min: 1, max: 1}
	if err := pc.complexBody(doc, n, t); err != nil {
		return nil, err
	}
	return pc.intern(t), nil
}

// complexBody compiles the content of a complex type definition into t.
func (pc *profileCompiler) complexBody(doc *schemaDoc, n *xnode, t *gType) error {
	name := t.name
	if err := n.checkAttrs("name", "mixed"); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if n.attr("mixed") == "true" {
		if err := pc.mixedText(n, t); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	for _, c := range n.Children {
		switch {
		case c.is("annotation"):
		case c.is("sequence"), c.is("choice"):
			if t.content != contentEmpty || len(t.parts) > 0 {
				return fmt.Errorf("%s: several model groups", name)
			}
			if err := pc.group(doc, c, t); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case c.is("group") && pc.c.single:
			// A reference to a named group as the whole content of the
			// type (the AlternateBankAccountType of ISDOC): the content is
			// the sequence of the group.
			if t.content != contentEmpty || len(t.parts) > 0 {
				return fmt.Errorf("%s: several model groups", name)
			}
			gdoc, seq, err := pc.namedGroup(doc, c, "ref")
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := pc.group(gdoc, seq, t); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case c.is("attributeGroup"):
			if err := pc.attributeGroup(doc, c, t); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case c.is("complexContent"):
			if t.content != contentEmpty || len(t.parts) > 0 || len(t.attrs) > 0 {
				return fmt.Errorf("%s: complex content after other content", name)
			}
			if err := pc.complexExtension(doc, c, t); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case c.is("simpleContent"):
			if t.content != contentEmpty || len(t.attrs) > 0 {
				return fmt.Errorf("%s: simple content after other content", name)
			}
			if err := pc.simpleContent(doc, c, t); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case c.is("attribute"):
			a, err := pc.attribute(doc, c)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if a != nil {
				if err := addAttr(t, *a); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
		default:
			return fmt.Errorf("%s: unsupported xs:%s", name, c.XMLName.Local)
		}
	}
	return nil
}

// mixedText compiles the mixed content of the complex type n, which admits
// character data between its child elements. Only the two forms of the
// TEAPPSXML schema are supported: a mixed type without particles, whose
// content is any text without child elements (an xs:string, as the amounts
// of TEAPPSXML, which declare only attributes), and a mixed type with simple
// content, where mixed has no effect.
func (pc *profileCompiler) mixedText(n *xnode, t *gType) error {
	for _, c := range n.Children {
		switch {
		case c.is("annotation"), c.is("attribute"):
		case c.is("simpleContent"):
			return nil
		default:
			return fmt.Errorf("mixed content with xs:%s is not supported", c.XMLName.Local)
		}
	}
	s, err := pc.simpleByName(qname{nsXS, "string"})
	if err != nil {
		return err
	}
	t.content = contentSimple
	t.simple = s
	return nil
}

// complexExtension compiles the complex content extension n into t: the
// particles and the attributes of its base, a named complex type whose
// content is a sequence, followed by the particles of the sequence and the
// attributes that the extension adds (the party types of ebInterface,
// which extend AbstractPartyType).
func (pc *profileCompiler) complexExtension(doc *schemaDoc, n *xnode, t *gType) error {
	if err := n.checkAttrs("mixed"); err != nil {
		return err
	}
	if n.attr("mixed") == "true" {
		return errors.New("mixed content is not supported")
	}
	var ext *xnode
	for _, e := range n.Children {
		switch {
		case e.is("annotation"):
		case e.is("extension") && ext == nil:
			ext = e
		default:
			return fmt.Errorf("unsupported complex content xs:%s", e.XMLName.Local)
		}
	}
	if ext == nil {
		return errors.New("complex content without extension")
	}
	if err := ext.checkAttrs("base"); err != nil {
		return err
	}
	base, err := pc.ref(doc, ext.attr("base"))
	if err != nil {
		return err
	}
	if _, ok := pc.ps.complex[base]; !ok {
		return fmt.Errorf("complex content extension of %s, which is not a complex type", base)
	}
	bt, err := pc.typeByName(base)
	if err != nil {
		return err
	}
	if (bt.content != contentElements && bt.content != contentEmpty) || bt.choice || len(bt.alts) > 0 || len(bt.models) > 0 {
		return fmt.Errorf("complex content extension of %s, whose content is not a sequence of elements, is not supported", base)
	}
	t.content = bt.content
	t.parts = append([]gPart(nil), bt.parts...)
	t.attrs = append([]gAttr(nil), bt.attrs...)
	seq := false
	for _, c := range ext.Children {
		switch {
		case c.is("annotation"):
		case c.is("sequence") && !seq:
			seq = true
			et := &gType{name: t.name, content: contentEmpty, min: 1, max: 1}
			if err := pc.group(doc, c, et); err != nil {
				return err
			}
			if len(et.alts) > 0 || len(et.models) > 0 || et.content == contentAny {
				return fmt.Errorf("extension of %s: nested choices and wildcards are not supported", base)
			}
			for _, p := range et.parts {
				for _, q := range t.parts {
					if q.name == p.name && q.ns == p.ns {
						return fmt.Errorf("element %s declared twice", p.name)
					}
				}
				t.parts = append(t.parts, p)
			}
			if len(t.parts) > 0 {
				t.content = contentElements
			}
		case c.is("attribute"):
			a, err := pc.attribute(doc, c)
			if err != nil {
				return err
			}
			if a != nil {
				if err := addAttr(t, *a); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unsupported xs:%s in a complex content extension", c.XMLName.Local)
		}
	}
	return nil
}

// addAttr appends a to the attributes of t; its name must be new.
func addAttr(t *gType, a gAttr) error {
	for _, b := range t.attrs {
		if b.name == a.name {
			return fmt.Errorf("attribute %s declared twice", a.name)
		}
	}
	t.attrs = append(t.attrs, a)
	return nil
}

// group compiles the top-level sequence or choice of a complex type.
func (pc *profileCompiler) group(doc *schemaDoc, g *xnode, t *gType) error {
	if pc.c.nested && needsModel(g) {
		return pc.modelContent(doc, g, t)
	}
	min, max, err := occurs(g)
	if err != nil {
		return err
	}
	t.choice = g.is("choice")
	if !t.choice && (min != 1 || max != 1) {
		return errors.New("repeated or optional sequences are not supported")
	}
	if !t.choice && pc.c.single {
		if ch, err := pc.soleChoice(doc, g); err != nil || ch != nil {
			if err != nil {
				return err
			}
			return pc.group(doc, ch, t)
		}
	}
	t.min, t.max = min, max
	seen := map[string]bool{}
	add := func(part gPart) error {
		if seen[part.name] {
			// Children are matched by local name at run time.
			return fmt.Errorf("element name %s used twice in one content model", part.name)
		}
		seen[part.name] = true
		t.parts = append(t.parts, part)
		return nil
	}
	nParticles := 0
	flatten := false // a choice that holds a group or a sequence
	for _, c := range g.Children {
		if !c.is("annotation") {
			nParticles++
		}
		flatten = flatten || c.is("group") || c.is("sequence")
	}
	if t.choice && flatten && pc.c.single && min == 1 && max == 1 {
		// A choice between a named group and elements (the InvoiceRow of
		// Finvoice: the elements of InvoiceRowGroup, or SubInvoiceRow), or
		// between sequences and elements (the RegisterIdentificationType of
		// ISDOC: RegisterKeptAt, RegisterFileRef and RegisterDate, or
		// Preformatted): the type is a sequence that holds this choice,
		// flattened.
		t.choice = false
		if err := pc.nestedChoice(doc, g, t, 1, add); err != nil {
			return err
		}
		t.content = contentElements
		return nil
	}
	groups := 0
	for _, c := range g.Children {
		switch {
		case c.is("annotation"):
		case c.is("element"):
			part, err := pc.element(doc, c, false)
			if err != nil {
				return err
			}
			if err := add(part); err != nil {
				return err
			}
		case c.is("choice") && !t.choice && pc.c.single:
			groups++
			if err := pc.nestedChoice(doc, c, t, groups, add); err != nil {
				return err
			}
		case c.is("sequence") && !t.choice && pc.c.single:
			groups++
			if err := pc.optionalSequence(doc, c, t, groups, add); err != nil {
				return err
			}
		case c.is("group") && !t.choice && pc.c.single:
			if err := pc.groupRef(doc, c, add); err != nil {
				return err
			}
		case c.is("any"):
			if t.choice || nParticles != 1 {
				return errors.New("xs:any is only supported alone in a sequence")
			}
			return pc.wildcard(doc, c, t)
		default:
			return fmt.Errorf("nested xs:%s is not supported", c.XMLName.Local)
		}
	}
	if len(t.parts) > 0 {
		t.content = contentElements
	}
	return nil
}

// needsModel reports whether the top-level group g of a complex type has
// groups that nest: a sequence that is optional or holds a sequence or a
// choice, or a choice that holds a sequence or a choice.
func needsModel(g *xnode) bool {
	if g.is("sequence") && (g.attr("minOccurs") != "" && g.attr("minOccurs") != "1" || g.attr("maxOccurs") != "" && g.attr("maxOccurs") != "1") {
		return true
	}
	for _, c := range g.Children {
		if c.is("sequence") || c.is("choice") {
			return true
		}
	}
	return false
}

// modelContent compiles the top-level group g of a complex type whose
// groups nest (FA(3): choices of sequences that hold choices, optional
// sequences with required elements…). The elements of every group are
// flattened, in the order of the schema, into the sequence of t, which
// checks their order and their number; an element inside an optional group
// or a choice is optional there. The groups are recorded in t.models, the
// root first, so that package schema checks which elements may and must
// appear together: an optional group may be absent, a present group has
// the elements it requires, a choice has exactly one alternative. Since the
// local names of a content model are unique and no group repeats, this is
// exactly the content model of the schema. When g is a sequence that
// occurs once, its own elements are checked by the sequence alone and the
// root model only lists its groups.
func (pc *profileCompiler) modelContent(doc *schemaDoc, g *xnode, t *gType) error {
	seen := map[string]bool{}
	add := func(part gPart) (int, error) {
		if seen[part.name] {
			// Children are matched by local name at run time.
			return 0, fmt.Errorf("element name %s used twice in one content model", part.name)
		}
		seen[part.name] = true
		t.parts = append(t.parts, part)
		return len(t.parts) - 1, nil
	}
	min, max, err := occurs(g)
	if err != nil {
		return err
	}
	top := g.is("sequence") && min == 1 && max == 1
	if _, err := pc.modelGroup(doc, g, t, !top, add); err != nil {
		return err
	}
	if len(t.parts) > 0 {
		t.content = contentElements
	}
	return nil
}

// modelGroup compiles the group g into t.models and returns its index.
// inner says whether its elements are made optional in the flattened
// sequence: those of a choice, of an optional group, or of a group inside
// one of them.
func (pc *profileCompiler) modelGroup(doc *schemaDoc, g *xnode, t *gType, inner bool, add func(gPart) (int, error)) (int, error) {
	if err := g.checkAttrs("minOccurs", "maxOccurs"); err != nil {
		return 0, fmt.Errorf("xs:%s: %w", g.XMLName.Local, err)
	}
	min, max, err := occurs(g)
	if err != nil {
		return 0, err
	}
	if max != 1 {
		return 0, fmt.Errorf("repeated xs:%s in a content model whose groups nest is not supported", g.XMLName.Local)
	}
	idx := len(t.models)
	t.models = append(t.models, gModel{choice: g.is("choice"), optional: min == 0})
	inner = inner || g.is("choice") || min == 0
	var items []gItem
	for _, c := range g.Children {
		switch {
		case c.is("annotation"):
		case c.is("element"):
			part, err := pc.element(doc, c, false)
			if err != nil {
				return 0, err
			}
			required := part.min > 0
			if inner {
				if part.min > 1 {
					return 0, fmt.Errorf("element %s with minOccurs %d inside an optional group or a choice is not supported", part.name, part.min)
				}
				part.min = 0
			}
			pi, err := add(part)
			if err != nil {
				return 0, err
			}
			if inner {
				items = append(items, gItem{group: -1, part: pi, required: required})
			}
		case c.is("sequence"), c.is("choice"):
			gi, err := pc.modelGroup(doc, c, t, inner, add)
			if err != nil {
				return 0, err
			}
			items = append(items, gItem{group: gi})
		default:
			return 0, fmt.Errorf("xs:%s in a content model whose groups nest is not supported", c.XMLName.Local)
		}
	}
	if len(items) == 0 && inner {
		return 0, fmt.Errorf("empty xs:%s", g.XMLName.Local)
	}
	t.models[idx].items = items
	return idx, nil
}

// soleChoice returns the choice that the sequence g amounts to, or nil: a
// sequence that holds a single choice is that choice (the
// ReductionAndSurchargeDetails of ebInterface 5.0 and later). In ebInterface
// 4.3 the sequence holds, after the repeated choice, an optional element of
// a namespace whose schema is not read (ext:ReductionAndSurchargeDetailsExtension):
// it becomes an alternative of the choice, which then accepts it among the
// reductions and surcharges, and more than once, where the schema only
// accepts it once at the end.
func (pc *profileCompiler) soleChoice(doc *schemaDoc, g *xnode) (*xnode, error) {
	var ch *xnode
	var rest []*xnode
	for _, c := range g.Children {
		switch {
		case c.is("annotation"):
		case c.is("choice") && ch == nil && len(rest) == 0:
			ch = c
		default:
			rest = append(rest, c)
		}
	}
	if ch == nil {
		return nil, nil
	}
	if len(rest) == 0 {
		return ch, nil
	}
	if _, max, err := occurs(ch); err != nil || max == 1 {
		return nil, err
	}
	for _, c := range rest {
		if !c.is("element") || c.attr("ref") == "" || c.attr("minOccurs") != "0" || c.attr("maxOccurs") != "" {
			return nil, nil
		}
		q, err := doc.resolve(c.attr("ref"))
		if err != nil || !pc.c.skip[q.space] {
			return nil, err
		}
	}
	merged := *ch
	merged.Children = append(append([]*xnode(nil), ch.Children...), rest...)
	return &merged, nil
}

// namedGroup resolves ref, a reference written in doc to a named model
// group made of a sequence, and returns the document that defines the
// group (the one that redefines it, for a redefined group) and its
// sequence. attrs lists the attributes allowed on the reference.
func (pc *profileCompiler) namedGroup(doc *schemaDoc, ref *xnode, attrs ...string) (*schemaDoc, *xnode, error) {
	if err := ref.checkAttrs(attrs...); err != nil {
		return nil, nil, err
	}
	q, err := pc.ref(doc, ref.attr("ref"))
	if err != nil {
		return nil, nil, err
	}
	d, ok := pc.ps.groups[q]
	if !ok {
		return nil, nil, fmt.Errorf("unknown group %s", q)
	}
	var seq *xnode
	for _, k := range d.node.Children {
		switch {
		case k.is("annotation"):
		case k.is("sequence") && seq == nil:
			seq = k
		default:
			return nil, nil, fmt.Errorf("group %s: only a sequence of elements is supported", q)
		}
	}
	if seq == nil {
		return nil, nil, fmt.Errorf("group %s has no sequence", q)
	}
	return d.doc, seq, nil
}

// groupRef flattens into the sequence of a type the reference ref, written
// in doc in that sequence, to a named group made of a sequence of
// elements. A reference that occurs once adds the elements of the group;
// an optional or repeated one must reference a group that holds a single
// element occurring once, which takes the occurrences of the reference
// (the Signature of ISDOC, redefined as one ds:Signature, which the root
// may repeat at its end).
func (pc *profileCompiler) groupRef(doc *schemaDoc, ref *xnode, add func(gPart) error) error {
	name := ref.attr("ref")
	gdoc, seq, err := pc.namedGroup(doc, ref, "ref", "minOccurs", "maxOccurs")
	if err != nil {
		return fmt.Errorf("group %s: %w", name, err)
	}
	if err := seq.checkAttrs(); err != nil {
		return fmt.Errorf("group %s: %w", name, err)
	}
	min, max, err := occursElement(ref)
	if err != nil {
		return fmt.Errorf("group %s: %w", name, err)
	}
	if min == 1 && max == 1 {
		for _, e := range seq.Children {
			switch {
			case e.is("annotation"):
			case e.is("element"):
				part, err := pc.element(gdoc, e, false)
				if err != nil {
					return err
				}
				if err := add(part); err != nil {
					return err
				}
			default:
				return fmt.Errorf("group %s: xs:%s is not supported", name, e.XMLName.Local)
			}
		}
		return nil
	}
	e := soleElement(seq)
	if e == nil {
		return fmt.Errorf("group %s: an optional or repeated group must hold a single element", name)
	}
	part, err := pc.element(gdoc, e, false)
	if err != nil {
		return err
	}
	if part.min != 1 || part.max != 1 {
		return fmt.Errorf("group %s: the element of an optional or repeated group must occur once", name)
	}
	part.min, part.max = min, max
	return add(part)
}

// optionalSequence flattens into the sequence of t a sequence of elements
// that it holds, which occurs at most once and may be absent (the
// SubDocumentType and SubDocumentTypeOrigin of the root of ISDOC): the
// elements are added optional, and the sequence is recorded in t.alts as
// the alternative of a group of its own, with the elements it requires,
// beside the empty alternative of its absence. Any other nested sequence
// stops the generator.
func (pc *profileCompiler) optionalSequence(doc *schemaDoc, seq *xnode, t *gType, group int, add func(gPart) error) error {
	if err := seq.checkAttrs("minOccurs", "maxOccurs"); err != nil {
		return fmt.Errorf("nested xs:sequence: %w", err)
	}
	min, max, err := occurs(seq)
	if err != nil {
		return fmt.Errorf("nested xs:sequence: %w", err)
	}
	if min != 0 || max != 1 {
		return errors.New("nested xs:sequence that is required or repeated is not supported (only minOccurs 0, maxOccurs 1)")
	}
	a := gAlt{group: group, first: len(t.parts)}
	for _, e := range seq.Children {
		switch {
		case e.is("annotation"):
			continue
		case e.is("element"):
		default:
			return fmt.Errorf("xs:%s in a nested xs:sequence is not supported", e.XMLName.Local)
		}
		part, err := pc.element(doc, e, false)
		if err != nil {
			return err
		}
		if part.min > 1 {
			return fmt.Errorf("element %s of a nested xs:sequence with minOccurs %d is not supported", part.name, part.min)
		}
		if part.min > 0 {
			if a.n >= 8 {
				return fmt.Errorf("element %s of a nested xs:sequence is required after its 8th element (not supported)", part.name)
			}
			a.need |= 1 << a.n
		}
		part.min = 0
		if err := add(part); err != nil {
			return err
		}
		a.n++
	}
	if a.n == 0 || a.n > 255 {
		return fmt.Errorf("a nested xs:sequence has %d elements (1 to 255 supported)", a.n)
	}
	t.alts = append(t.alts, a, gAlt{group: group, first: len(t.parts)})
	return nil
}

// attributeGroup adds to t the attributes of the named attribute group
// that n, written in doc, references (the IdAttribute and RefAttribute of
// ISDOC). The group may only hold attribute declarations.
func (pc *profileCompiler) attributeGroup(doc *schemaDoc, n *xnode, t *gType) error {
	if err := n.checkAttrs("ref"); err != nil {
		return err
	}
	q, err := pc.ref(doc, n.attr("ref"))
	if err != nil {
		return err
	}
	d, ok := pc.ps.attrGroups[q]
	if !ok {
		return fmt.Errorf("unknown attribute group %s", q)
	}
	if err := d.node.checkAttrs("name"); err != nil {
		return fmt.Errorf("attribute group %s: %w", q, err)
	}
	for _, c := range d.node.Children {
		switch {
		case c.is("annotation"):
		case c.is("attribute"):
			a, err := pc.attribute(d.doc, c)
			if err != nil {
				return fmt.Errorf("attribute group %s: %w", q, err)
			}
			if a != nil {
				if err := addAttr(t, *a); err != nil {
					return fmt.Errorf("attribute group %s: %w", q, err)
				}
			}
		default:
			return fmt.Errorf("attribute group %s: xs:%s is not supported", q, c.XMLName.Local)
		}
	}
	return nil
}

// xpathName matches a step of the XPath of a selector or a field: a QName,
// without wildcard, axis or predicate.
var xpathName = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_.-]*:)?[A-Za-z_][A-Za-z0-9_.-]*$`)

// identities compiles the identity constraints of n, the declaration of a
// root element written in doc (the Invoice of ISDOC), into
// pc.c.identities: xs:unique, xs:key and xs:keyref with one field, whose
// selector is a path of child elements (a:b/a:c, from the root) and whose
// field is a child element (a:d) or an unqualified attribute (@e) of the
// element selected. The steps of a constraint and its field element must
// be in one namespace; an unprefixed step is in no namespace, as in XPath.
// A keyref refers to a key or a unique constraint of the same element,
// declared before it. Any other XPath stops the generator, and so do the
// identity constraints of a second root.
func (pc *profileCompiler) identities(doc *schemaDoc, n *xnode) error {
	byName := map[string]int{}
	prior := len(pc.c.identities) // constraints of a previous root
	for _, c := range n.Children {
		id := gIdentity{name: c.attr("name")}
		allowed := []string{"name"}
		switch {
		case c.is("unique"):
			id.kind = "identityUnique"
		case c.is("key"):
			id.kind = "identityKey"
		case c.is("keyref"):
			id.kind = "identityKeyref"
			allowed = append(allowed, "refer")
		default:
			continue
		}
		if prior > 0 {
			return errors.New("identity constraints on several root elements are not supported")
		}
		if err := c.checkAttrs(allowed...); err != nil {
			return fmt.Errorf("identity constraint %s: %w", id.name, err)
		}
		if _, dup := byName[id.name]; dup || id.name == "" {
			return fmt.Errorf("identity constraint %q: the name is empty or already used", id.name)
		}
		var selector, field *xnode
		for _, k := range c.Children {
			switch {
			case k.is("annotation"):
			case k.is("selector") && selector == nil:
				selector = k
			case k.is("field") && field == nil:
				field = k
			default:
				return fmt.Errorf("identity constraint %s: xs:%s is not supported (one selector and one field)", id.name, k.XMLName.Local)
			}
		}
		if selector == nil || field == nil {
			return fmt.Errorf("identity constraint %s without selector or field", id.name)
		}
		if err := selector.checkAttrs("xpath"); err != nil {
			return fmt.Errorf("identity constraint %s: %w", id.name, err)
		}
		if err := field.checkAttrs("xpath"); err != nil {
			return fmt.Errorf("identity constraint %s: %w", id.name, err)
		}
		first := true
		step := func(s string) (string, error) {
			if !xpathName.MatchString(s) {
				return "", fmt.Errorf("identity constraint %s: XPath step %q is not supported (a QName)", id.name, s)
			}
			q := qname{"", s}
			if prefix, local, ok := strings.Cut(s, ":"); ok {
				ns, found := doc.ns[prefix]
				if !found {
					return "", fmt.Errorf("identity constraint %s: undeclared prefix in %q", id.name, s)
				}
				q = qname{ns, local}
			}
			if first {
				id.ns, first = q.space, false
			} else if q.space != id.ns {
				return "", fmt.Errorf("identity constraint %s: steps in several namespaces are not supported", id.name)
			}
			return q.local, nil
		}
		for _, s := range strings.Split(strings.TrimSpace(selector.attr("xpath")), "/") {
			local, err := step(strings.TrimSpace(s))
			if err != nil {
				return err
			}
			id.selector = append(id.selector, local)
		}
		f := strings.TrimSpace(field.attr("xpath"))
		if a, ok := strings.CutPrefix(f, "@"); ok {
			if !xpathName.MatchString(a) || strings.Contains(a, ":") {
				return fmt.Errorf("identity constraint %s: field %q is not supported (an unqualified attribute or a child element)", id.name, f)
			}
			id.field, id.attr = a, true
		} else {
			local, err := step(f)
			if err != nil {
				return err
			}
			id.field = local
		}
		if id.kind == "identityKeyref" {
			r, err := doc.resolve(c.attr("refer"))
			if err != nil {
				return fmt.Errorf("identity constraint %s: %w", id.name, err)
			}
			i, ok := byName[r.local]
			if !ok || r.space != doc.tns || pc.c.identities[i].kind == "identityKeyref" {
				return fmt.Errorf("identity constraint %s: refer %q is not a key or unique constraint declared before it", id.name, c.attr("refer"))
			}
			id.refer = i
		}
		if id.ns != "" {
			pc.addNamespace(id.ns)
		}
		byName[id.name] = len(pc.c.identities)
		pc.c.identities = append(pc.c.identities, id)
	}
	return nil
}

// soleElement returns the only particle of the group g when it is an
// element, nil otherwise.
func soleElement(g *xnode) *xnode {
	var e *xnode
	for _, c := range g.Children {
		switch {
		case c.is("annotation"):
		case c.is("element") && e == nil:
			e = c
		default:
			return nil
		}
	}
	return e
}

// nestedChoice flattens into the sequence of t a choice it holds, whose
// alternatives are sequences of elements or single elements (the choice
// between Denominazione, and Nome and Cognome, of FatturaPA): the elements
// are added optional, and each alternative is recorded in t.alts with the
// elements it requires. A choice that may be absent (minOccurs 0, as the
// branch address of a Facturae account) gets an empty alternative; a
// repeated choice is not supported. An alternative whose elements are a
// run of consecutive elements of another alternative, with the same types
// and maxOccurs, shares their particles (the PaymentInfo of the Estonian
// e-invoice: PaymentDescription, or PaymentRefId and an optional
// PaymentDescription); any other element named in two alternatives stops
// the generator.
func (pc *profileCompiler) nestedChoice(doc *schemaDoc, ch *xnode, t *gType, group int, add func(gPart) error) error {
	if err := ch.checkAttrs("minOccurs", "maxOccurs"); err != nil {
		return fmt.Errorf("nested xs:choice: %w", err)
	}
	minOcc, maxOcc, err := occurs(ch)
	if err != nil {
		return fmt.Errorf("nested xs:choice: %w", err)
	}
	if maxOcc != 1 {
		return errors.New("repeated nested xs:choice is not supported")
	}
	if e := soleElement(ch); e != nil {
		// A choice of a single element that occurs at most once, and that
		// the choice or the element makes optional, is that optional
		// element (the INVOICES of the CONTENT_FRAME of TEAPPSXML). Any
		// other choice of a single alternative stops the generator below.
		eMin, eMax, err := occurs(e)
		if err != nil {
			return fmt.Errorf("nested xs:choice: %w", err)
		}
		if eMax == 1 && (minOcc == 0 || eMin == 0) {
			part, err := pc.element(doc, e, false)
			if err != nil {
				return err
			}
			part.min = 0
			return add(part)
		}
	}
	type alt struct {
		parts []gPart
		need  uint8
	}
	var alts []alt
	for _, c := range ch.Children {
		var elems []decl // the elements of the alternative, with the documents that declare them
		switch {
		case c.is("annotation"):
			continue
		case c.is("element"):
			elems = []decl{{doc, c}}
		case c.is("sequence"), c.is("group"):
			seq, sdoc := c, doc
			if c.is("group") {
				// A reference to a named group made of a sequence of
				// elements (InvoiceRowGroup of Finvoice).
				var err error
				if sdoc, seq, err = pc.namedGroup(doc, c, "ref"); err != nil {
					return fmt.Errorf("group in a nested xs:choice: %w", err)
				}
			}
			if err := seq.checkAttrs(); err != nil {
				return fmt.Errorf("sequence in a nested xs:choice: %w", err)
			}
			for _, e := range seq.Children {
				switch {
				case e.is("annotation"):
				case e.is("element"):
					elems = append(elems, decl{sdoc, e})
				case e.is("group") && c.is("sequence"):
					// A reference to a named group of elements, which
					// occurs once, in the sequence (the BankAccount of
					// the payment details of ISDOC): its elements.
					gdoc, gseq, err := pc.namedGroup(sdoc, e, "ref")
					if err != nil {
						return fmt.Errorf("group in a sequence of a nested xs:choice: %w", err)
					}
					for _, k := range gseq.Children {
						switch {
						case k.is("annotation"):
						case k.is("element"):
							elems = append(elems, decl{gdoc, k})
						default:
							return fmt.Errorf("xs:%s in group %s of a nested xs:choice is not supported", k.XMLName.Local, e.attr("ref"))
						}
					}
				default:
					return fmt.Errorf("xs:%s in a sequence of a nested xs:choice is not supported", e.XMLName.Local)
				}
			}
		default:
			return fmt.Errorf("xs:%s in a nested xs:choice is not supported", c.XMLName.Local)
		}
		if len(elems) == 0 || len(elems) > 255 {
			return fmt.Errorf("an alternative of a nested xs:choice has %d elements (1 to 255 supported)", len(elems))
		}
		var a alt
		for i, e := range elems {
			part, err := pc.element(e.doc, e.node, false)
			if err != nil {
				return err
			}
			if part.min > 1 {
				return fmt.Errorf("element %s of a nested xs:choice with minOccurs %d is not supported", part.name, part.min)
			}
			if part.min > 0 {
				if i >= 8 {
					return fmt.Errorf("element %s of a nested xs:choice is required after the 8th element of its alternative (not supported)", part.name)
				}
				a.need |= 1 << i
			}
			part.min = 0
			a.parts = append(a.parts, part)
		}
		alts = append(alts, a)
	}
	// within returns the offset of the run of a in b, or -1.
	within := func(a, b []gPart) int {
		for off := 0; off+len(a) <= len(b) && len(a) < len(b); off++ {
			ok := true
			for i, p := range a {
				q := b[off+i]
				if p.name != q.name || p.ns != q.ns || p.typ != q.typ || p.max != q.max {
					ok = false
					break
				}
			}
			if ok {
				return off
			}
		}
		return -1
	}
	// Each alternative is placed in the sequence, or shares the particles
	// of the alternative holding its run (which is placed).
	host, offset := make([]int, len(alts)), make([]int, len(alts))
	for i := range alts {
		host[i] = -1
		for j := range alts {
			if j != i {
				if off := within(alts[i].parts, alts[j].parts); off >= 0 {
					host[i], offset[i] = j, off
					break
				}
			}
		}
	}
	first := make([]int, len(alts))
	for i, a := range alts {
		if host[i] >= 0 {
			if host[host[i]] >= 0 {
				return errors.New("an alternative of a nested xs:choice is a run of an alternative that is itself a run of another")
			}
			continue
		}
		first[i] = len(t.parts)
		for _, part := range a.parts {
			if err := add(part); err != nil {
				return err
			}
		}
	}
	if len(alts) < 2 {
		return errors.New("a nested xs:choice needs two alternatives")
	}
	for i, a := range alts {
		f := first[i]
		if host[i] >= 0 {
			f = first[host[i]] + offset[i]
		}
		t.alts = append(t.alts, gAlt{group: group, first: f, n: len(a.parts), need: a.need})
	}
	if minOcc == 0 {
		t.alts = append(t.alts, gAlt{group: group, first: len(t.parts)})
	}
	return nil
}

// wildcard compiles a sequence made of a single xs:any. Only the namespace
// constraints ##other and ##any are supported, and the content of the
// element is not checked: processContents lax is compiled as skip, and so
// is strict when the compiler has strictAsSkip. A wildcard ##any (the
// CustomContent of the Estonian e-invoice) must be skip, unless the
// compiler has anyAsSkip: the whole type is then not checked.
func (pc *profileCompiler) wildcard(doc *schemaDoc, n *xnode, t *gType) error {
	if err := n.checkAttrs("namespace", "processContents", "minOccurs", "maxOccurs"); err != nil {
		return err
	}
	anyNS := false
	switch ns := n.attr("namespace"); {
	case ns == "##any" && pc.c.anyAsSkip:
		// Elements of any namespace, defined outside the schema (the
		// ExternalSpecificationDetails of Finvoice): the type is not
		// checked.
		t.content = contentSkip
		return nil
	case ns == "##other":
		if doc.tns == "" {
			return errors.New("xs:any namespace=\"##other\" in a schema without target namespace is not supported")
		}
	case ns == "" || ns == "##any":
		if n.attr("processContents") != "skip" {
			return errors.New("xs:any namespace=\"##any\" is supported only with processContents=\"skip\"")
		}
		anyNS = true
	default:
		return fmt.Errorf("xs:any namespace=%q is not supported (only ##other and ##any)", ns)
	}
	switch p := n.attr("processContents"); {
	case p == "lax", p == "skip":
	case pc.c.strictAsSkip && (p == "" || p == "strict"):
	default:
		return fmt.Errorf("xs:any processContents=%q is not supported (only lax and skip)", p)
	}
	for _, c := range n.Children {
		if !c.is("annotation") {
			return fmt.Errorf("unsupported xs:%s in xs:any", c.XMLName.Local)
		}
	}
	min, max, err := occurs(n)
	if err != nil {
		return err
	}
	t.content = contentAny
	t.min, t.max = min, max
	if anyNS {
		t.anyNS = true
		return nil
	}
	t.other = doc.tns
	pc.addNamespace(doc.tns)
	return nil
}

// simpleContent compiles an xs:simpleContent extension or restriction.
func (pc *profileCompiler) simpleContent(doc *schemaDoc, n *xnode, t *gType) error {
	t.content = contentSimple
	for _, c := range n.Children {
		switch {
		case c.is("annotation"):
		case c.is("extension"):
			base, err := pc.ref(doc, c.attr("base"))
			if err != nil {
				return err
			}
			if _, ok := pc.ps.complex[base]; ok {
				bt, err := pc.typeByName(base)
				if err != nil {
					return err
				}
				if bt.content != contentSimple {
					return fmt.Errorf("simple content extension of %s, which has no simple content", base)
				}
				t.simple = bt.simple
				t.attrs = append(t.attrs, bt.attrs...)
			} else {
				s, err := pc.simpleByName(base)
				if err != nil {
					return err
				}
				t.simple = s
			}
			for _, a := range c.Children {
				switch {
				case a.is("annotation"):
				case a.is("attribute"):
					ga, err := pc.attribute(doc, a)
					if err != nil {
						return err
					}
					if ga != nil {
						if err := addAttr(t, *ga); err != nil {
							return err
						}
					}
				default:
					return fmt.Errorf("unsupported xs:%s in extension", a.XMLName.Local)
				}
			}
		case c.is("restriction"):
			if err := pc.simpleRestriction(doc, c, t); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported simple content xs:%s", c.XMLName.Local)
		}
	}
	return nil
}

// simpleRestriction compiles an xs:simpleContent restriction of a complex
// type with simple content. Its facets restrict the value of the base type
// (the length of a quantity of Finvoice), and its attributes the attributes
// of the base type: an attribute of the base type is redeclared (with
// another type or use) or prohibited; the others are inherited.
func (pc *profileCompiler) simpleRestriction(doc *schemaDoc, n *xnode, t *gType) error {
	base, err := pc.ref(doc, n.attr("base"))
	if err != nil {
		return err
	}
	if _, ok := pc.ps.complex[base]; !ok {
		return fmt.Errorf("simple content restriction of %s, which is not a complex type", base)
	}
	bt, err := pc.typeByName(base)
	if err != nil {
		return err
	}
	if bt.content != contentSimple {
		return fmt.Errorf("simple content restriction of %s, which has no simple content", base)
	}
	t.simple = bt.simple
	t.attrs = append([]gAttr(nil), bt.attrs...)
	if s, err := restrict(t.name, bt.simple, n.Children, true); err != nil {
		return err
	} else if s.facets.key() != bt.simple.facets.key() {
		t.simple = s
	}
	for _, a := range n.Children {
		switch {
		case a.is("annotation"), a.is("enumeration"), a.is("pattern"), a.is("minInclusive"), a.is("maxInclusive"),
			a.is("minExclusive"), a.is("maxExclusive"), a.is("length"), a.is("minLength"), a.is("maxLength"), a.is("whiteSpace"), a.is("fractionDigits"), a.is("totalDigits"):
		case a.is("attribute"):
			name := a.attr("name")
			i := -1
			for j := range t.attrs {
				if t.attrs[j].name == name {
					i = j
					break
				}
			}
			if i < 0 {
				return fmt.Errorf("restriction of %s declares attribute %q, which %s does not have", base, name, base)
			}
			ga, err := pc.attribute(doc, a)
			if err != nil {
				return err
			}
			if ga == nil {
				t.attrs = append(t.attrs[:i], t.attrs[i+1:]...)
			} else {
				t.attrs[i] = *ga
			}
		default:
			return fmt.Errorf("unsupported xs:%s in simple content restriction", a.XMLName.Local)
		}
	}
	return nil
}

// attribute compiles an attribute declaration; prohibited attributes give nil.
func (pc *profileCompiler) attribute(doc *schemaDoc, n *xnode) (*gAttr, error) {
	if ref := n.attr("ref"); ref != "" {
		return pc.attributeRef(doc, n, ref)
	}
	a, err := pc.attributeDecl(doc, n, "use", "form")
	if err != nil || a == nil {
		return a, err
	}
	switch n.attr("form") {
	case "qualified":
		a.ns = doc.tns
	case "":
		if doc.qualifiedAttrs {
			a.ns = doc.tns
		}
	case "unqualified":
	default:
		return nil, fmt.Errorf("attribute %s: unsupported form %q", a.name, n.attr("form"))
	}
	if a.ns != "" {
		pc.addNamespace(a.ns)
	}
	return a, nil
}

// attributeRef compiles n, a reference to the global attribute ref: the
// declaration gives its name, its type and a fixed value, the reference
// its use. A global attribute is qualified, with the target namespace of
// its schema (ebInterface 4.3).
func (pc *profileCompiler) attributeRef(doc *schemaDoc, n *xnode, ref string) (*gAttr, error) {
	if err := n.checkAttrs("ref", "use"); err != nil {
		return nil, fmt.Errorf("attribute %s: %w", ref, err)
	}
	q, err := pc.ref(doc, ref)
	if err != nil {
		return nil, err
	}
	d, ok := pc.ps.attrs[q]
	if !ok {
		return nil, fmt.Errorf("attribute reference to %s, which is not declared", q)
	}
	if d.node.attr("use") != "" {
		return nil, fmt.Errorf("global attribute %s with a use", q)
	}
	a, err := pc.attributeDecl(d.doc, d.node)
	if err != nil {
		return nil, err
	}
	if a.required, err = attributeUse(n, a.name); err != nil || n.attr("use") == "prohibited" {
		return nil, err
	}
	if a.ns = q.space; a.ns != "" {
		pc.addNamespace(a.ns)
	}
	return a, nil
}

// attributeUse reports whether the attribute declaration or reference n
// requires the attribute name; a prohibited attribute is not required.
func attributeUse(n *xnode, name string) (bool, error) {
	switch n.attr("use") {
	case "required":
		return true, nil
	case "", "optional", "prohibited":
		return false, nil
	}
	return false, fmt.Errorf("attribute %s: unsupported use %q", name, n.attr("use"))
}

// attributeDecl compiles the attribute declaration n, local or global,
// whose attributes may also be those of extra. It returns nil for a
// prohibited attribute.
func (pc *profileCompiler) attributeDecl(doc *schemaDoc, n *xnode, extra ...string) (*gAttr, error) {
	name := n.attr("name")
	if name == "" {
		return nil, errors.New("attribute without name")
	}
	// default does not change validation; fixed restricts the value.
	if err := n.checkAttrs(append([]string{"name", "type", "default", "fixed"}, extra...)...); err != nil {
		return nil, fmt.Errorf("attribute %s: %w", name, err)
	}
	a := &gAttr{name: name, simple: gSimple{name: "xs:anySimpleType", kind: kString}}
	var err error
	if a.required, err = attributeUse(n, name); err != nil {
		return nil, err
	}
	if n.attr("use") == "prohibited" {
		return nil, nil
	}
	if typ := n.attr("type"); typ != "" {
		q, err := pc.ref(doc, typ)
		if err != nil {
			return nil, err
		}
		if a.simple, err = pc.simpleByName(q); err != nil {
			return nil, fmt.Errorf("attribute %s: %w", name, err)
		}
	}
	for _, c := range n.Children {
		switch {
		case c.is("annotation"):
		case c.is("simpleType"):
			s, err := pc.simpleType(doc, c, "type of @"+name)
			if err != nil {
				return nil, fmt.Errorf("attribute %s: %w", name, err)
			}
			a.simple = s
		default:
			return nil, fmt.Errorf("attribute %s: unsupported xs:%s", name, c.XMLName.Local)
		}
	}
	if fixed, ok := n.lookupAttr("fixed"); ok {
		if err := fix(&a.simple, fixed); err != nil {
			return nil, fmt.Errorf("attribute %s: %w", name, err)
		}
	}
	return a, nil
}

// fix restricts s to the value fixed by a fixed attribute declaration: an
// enumeration of that single value. Only string types are supported: they
// compare values by their lexical form, after white space collapsing for
// the collapsing types, which is what an enumeration checks.
func fix(s *gSimple, fixed string) error {
	if s.kind != kString {
		return fmt.Errorf("fixed value %q on %s, which is not a string type, is not supported", fixed, s.name)
	}
	f := &gFacets{min: -1, max: -1}
	if s.facets != nil {
		g := *s.facets
		g.pattern = append([]string(nil), g.pattern...)
		f = &g
	}
	if f.collapse {
		fixed = strings.Join(strings.Fields(fixed), " ")
	}
	if len(f.enum) > 0 && !slices.Contains(f.enum, fixed) {
		return fmt.Errorf("fixed value %q is not in the enumeration of %s", fixed, s.name)
	}
	f.enum = []string{fixed}
	s.facets = f
	return nil
}

// fixElement restricts s to the fixed value of an element: a string, as
// fix does, or a boolean, whose value shall then be written in its
// canonical lexical form (true or false, not 1 or 0), as XML Schema 1.0
// requires of the value of an element with a fixed value (part 1, 3.3.4,
// Element Locally Valid (Element), clause 5.2.2.2.2) and as libxml2
// checks it.
func fixElement(s *gSimple, fixed string) error {
	if s.kind != kBoolean {
		return fix(s, fixed)
	}
	var enum []string
	switch strings.TrimSpace(fixed) {
	case "true", "1":
		enum = []string{"true"}
	case "false", "0":
		enum = []string{"false"}
	default:
		return fmt.Errorf("fixed value %q is not a boolean", fixed)
	}
	f := &gFacets{min: -1, max: -1}
	if s.facets != nil {
		g := *s.facets
		f = &g
	}
	f.enum = enum
	s.facets = f
	return nil
}

// simpleByName resolves a named simple type or a built-in type.
func (pc *profileCompiler) simpleByName(q qname) (gSimple, error) {
	if q.space == nsXS {
		kind, ok := builtins[q.local]
		if !ok {
			return gSimple{}, fmt.Errorf("unsupported built-in type xs:%s", q.local)
		}
		f := &gFacets{min: -1, max: -1, collapse: collapsing[q.local]}
		if p, ok := builtinPatterns[q.local]; ok {
			f.pattern = []string{p}
		}
		if b, ok := builtinBounds[q.local]; ok {
			f.minIncl, f.maxIncl = b[0], b[1]
		}
		return gSimple{name: "xs:" + q.local, kind: kind, facets: f}, nil
	}
	d, ok := pc.ps.simple[q]
	if !ok {
		if _, isComplex := pc.ps.complex[q]; isComplex {
			return gSimple{}, fmt.Errorf("%s is a complex type, a simple type is expected", q)
		}
		return gSimple{}, fmt.Errorf("unknown type %s", q)
	}
	return pc.simpleType(d.doc, d.node, q.String())
}

// simpleType compiles a simple type definition (a restriction of a built-in
// or named simple type).
func (pc *profileCompiler) simpleType(doc *schemaDoc, n *xnode, name string) (gSimple, error) {
	for _, c := range n.Children {
		switch {
		case c.is("annotation"):
		case c.is("restriction"):
			base, err := pc.ref(doc, c.attr("base"))
			if err != nil {
				return gSimple{}, err
			}
			bs, err := pc.simpleByName(base)
			if err != nil {
				return gSimple{}, err
			}
			return restrict(name, bs, c.Children, false)
		case c.is("union"):
			return pc.union(doc, c, name)
		default:
			return gSimple{}, fmt.Errorf("%s: unsupported xs:%s (only restrictions and unions are supported)", name, c.XMLName.Local)
		}
	}
	return gSimple{}, fmt.Errorf("%s: simple type without restriction", name)
}

// union compiles an xs:union whose member types are anonymous simple types
// of a string kind, as the decimal types of e-SLOG 2.0 (restrictions of
// xs:token with a pattern and a length): a value is valid when one member
// admits it. Named member types (memberTypes) are not supported.
func (pc *profileCompiler) union(doc *schemaDoc, n *xnode, name string) (gSimple, error) {
	if n.attr("memberTypes") != "" {
		return gSimple{}, fmt.Errorf("%s: xs:union memberTypes is not supported", name)
	}
	f := &gFacets{min: -1, max: -1}
	for _, c := range n.Children {
		switch {
		case c.is("annotation"):
		case c.is("simpleType"):
			m, err := pc.simpleType(doc, c, name)
			if err != nil {
				return gSimple{}, err
			}
			if m.kind != kString || len(m.facets.members) > 0 {
				return gSimple{}, fmt.Errorf("%s: union member of kind %s is not supported (only restrictions of a string type)", name, m.kind)
			}
			f.members = append(f.members, m.facets)
		default:
			return gSimple{}, fmt.Errorf("%s: unsupported xs:%s in xs:union", name, c.XMLName.Local)
		}
	}
	if len(f.members) == 0 {
		return gSimple{}, fmt.Errorf("%s: xs:union without member type", name)
	}
	return gSimple{name: name, kind: kString, facets: f}, nil
}

// restrict returns the simple type bs restricted by the facets: the
// children of an xs:restriction, which may also declare attributes when it
// is a simple content restriction (attrs).
func restrict(name string, bs gSimple, facets []*xnode, attrs bool) (gSimple, error) {
	f := &gFacets{min: -1, max: -1}
	if bs.facets != nil && len(bs.facets.members) > 0 {
		return gSimple{}, fmt.Errorf("%s: restriction of the union %s is not supported", name, bs.name)
	}
	if bs.facets != nil {
		g := *bs.facets
		g.enum = append([]string(nil), g.enum...)
		g.pattern = append([]string(nil), g.pattern...)
		f = &g
	}
	var enum, pattern []string
	for _, fc := range facets {
		v := fc.attr("value")
		switch {
		case fc.is("annotation"):
		case fc.is("enumeration"):
			enum = append(enum, v)
		case fc.is("pattern"):
			if strings.Contains(v, `\I`) || strings.Contains(v, `\C`) {
				return gSimple{}, fmt.Errorf("%s: pattern %q uses negated XML Schema name escapes", name, v)
			}
			re, err := goPattern(v)
			if err != nil {
				return gSimple{}, fmt.Errorf("%s: pattern %q: %w", name, v, err)
			}
			if _, err := regexp.Compile("^(?:" + re + ")$"); err != nil {
				return gSimple{}, fmt.Errorf("%s: pattern %q: %w", name, v, err)
			}
			pattern = append(pattern, re)
		case fc.is("minInclusive"), fc.is("maxInclusive"), fc.is("minExclusive"), fc.is("maxExclusive"):
			if err := checkBound(bs.kind, v); err != nil {
				return gSimple{}, fmt.Errorf("%s: %s %q: %w", name, fc.XMLName.Local, v, err)
			}
			switch fc.XMLName.Local {
			case "minInclusive":
				f.minIncl = v
			case "maxInclusive":
				f.maxIncl = v
			case "minExclusive":
				f.minExcl = v
			default:
				f.maxExcl = v
			}
		case fc.is("length"), fc.is("minLength"), fc.is("maxLength"):
			l, err := strconv.Atoi(v)
			if err != nil || l < 0 {
				return gSimple{}, fmt.Errorf("%s: bad %s %q", name, fc.XMLName.Local, v)
			}
			if !fc.is("maxLength") {
				f.min = l
			}
			if !fc.is("minLength") {
				f.max = l
			}
		case fc.is("whiteSpace"):
			f.collapse = v == "collapse"
		case fc.is("fractionDigits"), fc.is("totalDigits"):
			if bs.kind != kDecimal && (bs.kind != kInteger || fc.is("fractionDigits")) {
				return gSimple{}, fmt.Errorf("%s: %s on %s, which is not xs:decimal, is not supported", name, fc.XMLName.Local, bs.name)
			}
			d, err := strconv.Atoi(v)
			if err != nil || d < 0 || fc.is("totalDigits") && d == 0 {
				return gSimple{}, fmt.Errorf("%s: bad %s %q", name, fc.XMLName.Local, v)
			}
			if fc.is("fractionDigits") {
				f.fraction = d + 1
			} else {
				f.total = d
			}
		case attrs && fc.is("attribute"):
			// An attribute of a simple content restriction.
		default:
			return gSimple{}, fmt.Errorf("%s: unsupported facet xs:%s", name, fc.XMLName.Local)
		}
	}
	if len(enum) > 0 {
		f.enum = enum
	}
	// The patterns of one restriction are alternatives (XML Schema part 2,
	// 4.3.4.3): a value matches one of them. Those of the successive
	// restrictions all apply.
	switch len(pattern) {
	case 0:
	case 1:
		f.pattern = append(f.pattern, pattern[0])
	default:
		f.pattern = append(f.pattern, "(?:"+strings.Join(pattern, ")|(?:")+")")
	}
	return gSimple{name: name, kind: bs.kind, facets: f}, nil
}

// blocks gives the character ranges of the Unicode blocks that the
// patterns name with \p{IsBlock}.
var blocks = map[string]string{
	"BasicLatin":        `\x{0}-\x{7F}`,
	"Latin-1Supplement": `\x{80}-\x{FF}`,
}

// The characters of the XML Schema name escapes, as XML 1.0 (fifth edition)
// defines them: \i the characters that may start a name (NameStartChar), \c
// those that may appear in a name (NameChar). The patterns of the NMTOKEN
// types of Finvoice are \c*.
const (
	nameStartChars = `:A-Z_a-z\x{C0}-\x{D6}\x{D8}-\x{F6}\x{F8}-\x{2FF}\x{370}-\x{37D}\x{37F}-\x{1FFF}\x{200C}-\x{200D}` +
		`\x{2070}-\x{218F}\x{2C00}-\x{2FEF}\x{3001}-\x{D7FF}\x{F900}-\x{FDCF}\x{FDF0}-\x{FFFD}\x{10000}-\x{EFFFF}`
	nameChars = nameStartChars + `\-.0-9\x{B7}\x{300}-\x{36F}\x{203F}-\x{2040}`
)

// goPattern rewrites an XML Schema pattern for package regexp: the block
// escapes \p{IsBlock} of the blocks listed in blocks, and the name escapes
// \i and \c, become their ranges, inside a character class or as a class
// of their own.
func goPattern(p string) (string, error) {
	var b strings.Builder
	class := false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\' && i+1 < len(p) && (p[i+1] == 'i' || p[i+1] == 'c'):
			r := nameChars
			if p[i+1] == 'i' {
				r = nameStartChars
			}
			if class {
				b.WriteString(r)
			} else {
				b.WriteString("[" + r + "]")
			}
			i++
		case c == '\\' && strings.HasPrefix(p[i:], `\p{Is`):
			end := strings.IndexByte(p[i:], '}')
			if end < 0 {
				return "", errors.New("unterminated \\p{")
			}
			r, ok := blocks[p[i+len(`\p{Is`):i+end]]
			if !ok {
				return "", fmt.Errorf("unsupported block escape %s", p[i:i+end+1])
			}
			if class {
				b.WriteString(r)
			} else {
				b.WriteString("[" + r + "]")
			}
			i += end
		case c == '\\' && i+1 < len(p):
			b.WriteString(p[i : i+2])
			i++
		case c == '[' && !class:
			class = true
			b.WriteByte(c)
		case c == ']' && class:
			class = false
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

// checkBound checks that an inclusive bound is a value of the kind of its
// type: decimal, integer, date or date and time.
func checkBound(kind, v string) error {
	var re string
	switch kind {
	case kDecimal:
		re = `[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)`
	case kInteger:
		re = `[+-]?[0-9]+`
	case kDate:
		re = `[0-9]{4}-[0-9]{2}-[0-9]{2}`
	case kDateTime:
		re = `[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})?`
	default:
		return fmt.Errorf("bounds of a %s type are not supported", kind)
	}
	if !regexp.MustCompile("^" + re + "$").MatchString(v) {
		return fmt.Errorf("not a %s value", kind)
	}
	return nil
}

// setInfo describes a single schema set for emit.
type setInfo struct {
	prefix  string // prefix of the generated identifiers ("ubl": ublTypes)
	title   string // name of the schemas, in the first line
	source  string // comment lines on the source of the files, without the first "// "
	schemas string // what the version is the version of ("UBL schemas")
	roots   string // what the roots are
	// extensions says what the extension roots are, emitted when there are
	// some.
	extensions string
	// identities says what the identity constraints are, emitted when
	// there are some.
	identities string
}

// emit writes the Go source of the tables: the Factur-X tables when info is
// nil, the tables of the single schema set info otherwise.
func (c *compiler) emit(version string, info *setInfo) ([]byte, error) {
	// Stable order: by name, then by the lowest profile using the type.
	order := append([]*gType(nil), c.types...)
	if info != nil {
		order = c.reachable()
	}
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].name != order[j].name {
			return order[i].name < order[j].name
		}
		return lowBit(order[i].profiles) < lowBit(order[j].profiles)
	})
	newID := make(map[*gType]int, len(order))
	for i, t := range order {
		newID[t] = i
	}
	sort.Strings(c.namespaces)
	nsIndex := map[string]int{"": 0}
	for i, ns := range c.namespaces {
		nsIndex[ns] = i + 1
	}

	// Facets, deduplicated; index 0 means none.
	var facetList []*gFacets
	facetIndex := map[string]int{"": 0}
	var facetOf func(f *gFacets) int
	facetOf = func(f *gFacets) int {
		k := f.key()
		if i, ok := facetIndex[k]; ok {
			return i
		}
		// The members of a union come before it.
		f.memberIdx = f.memberIdx[:0]
		for _, m := range f.members {
			f.memberIdx = append(f.memberIdx, facetOf(m))
		}
		facetList = append(facetList, f)
		facetIndex[k] = len(facetList)
		return len(facetList)
	}

	// Names of the generated declarations.
	v := func(s string) string { return s }
	if info != nil {
		v = func(s string) string { return info.prefix + strings.ToUpper(s[:1]) + s[1:] }
	}

	var (
		b         bytes.Buffer
		parts     bytes.Buffer
		attrs     bytes.Buffer
		alts      bytes.Buffer
		models    bytes.Buffer
		items     bytes.Buffer
		nParts    int
		nAttrs    int
		nAlts     int
		nModels   int
		nItems    int
		maxOccurs = func(m int) string {
			if m < 0 {
				return "unbounded"
			}
			return strconv.Itoa(m)
		}
	)
	if info != nil {
		fmt.Fprintf(&b, "// Code generated by internal/schema/gen from the %s XML schemas; DO NOT EDIT.\n\n", info.title)
		b.WriteString("package schema\n\n")
		fmt.Fprintf(&b, "// %s\n//\n", info.source)
	} else {
		fmt.Fprintf(&b, "// Code generated by internal/schema/gen from the Factur-X %s XML schemas; DO NOT EDIT.\n\n", version)
		b.WriteString("package schema\n\n")
		b.WriteString("// Source schemas (SHA-256):\n//\n")
	}
	for p, files := range c.files {
		if info == nil {
			fmt.Fprintf(&b, "//\t%s:\n", profiles[p].name)
		}
		for _, f := range files {
			sum := sha256.Sum256(f.data)
			if info != nil {
				fmt.Fprintf(&b, "//\t%s %s\n", hex.EncodeToString(sum[:8]), f.path)
			} else {
				fmt.Fprintf(&b, "//\t\t%s %s\n", hex.EncodeToString(sum[:8]), path.Base(f.path))
			}
		}
	}
	if info != nil {
		fmt.Fprintf(&b, "\n// %s is the version of the %s compiled into the tables.\nconst %[1]s = %[3]q\n\n", v("schemaVersion"), info.schemas, version)
		fmt.Fprintf(&b, "// %s lists the element namespaces; particle.ns indexes it (0 = no namespace).\n", v("namespaces"))
	} else {
		fmt.Fprintf(&b, "\n// schemaVersion is the version of the Factur-X schemas compiled into the tables.\nconst schemaVersion = %q\n\n", version)
		b.WriteString("// namespaces lists the element namespaces; particle.ns indexes it (0 = no namespace).\n")
	}
	fmt.Fprintf(&b, "var %s = [...]string{\"\",\n", v("namespaces"))
	for _, ns := range c.namespaces {
		fmt.Fprintf(&b, "%q,\n", ns)
	}
	b.WriteString("}\n\n")

	if info != nil {
		fmt.Fprintf(&b, "// %s holds the content model of every element type.\n", v("types"))
	} else {
		b.WriteString("// types holds the content model of every element type, shared between\n// profiles when identical; profiles is a bit mask of the profiles using it.\n")
	}
	fmt.Fprintf(&b, "var %s = [...]ctype{\n", v("types"))
	for i, t := range order {
		firstPart, firstAttr := nParts, nAttrs
		for _, p := range t.parts {
			fmt.Fprintf(&parts, "{%q, %d, %d, %d, %s}, // %d\n", p.name, nsIndex[p.ns], newID[p.typ], p.min, maxOccurs(p.max), nParts)
			nParts++
		}
		for _, a := range t.attrs {
			fmt.Fprintf(&attrs, "{%q, %s, %d, %t},\n", a.name, a.simple.kind, facetOf(a.simple.facets), a.required)
			nAttrs++
		}
		fmt.Fprintf(&b, "{name: %q, content: %s", t.name, t.content)
		if t.choice {
			fmt.Fprintf(&b, ", choice: true, min: %d, max: %s", t.min, maxOccurs(t.max))
		}
		if t.content == contentAny {
			fmt.Fprintf(&b, ", min: %d, max: %s, other: %d", t.min, maxOccurs(t.max), nsIndex[t.other])
			if t.anyNS {
				b.WriteString(", anyNS: true")
			}
		}
		if t.content == contentSimple {
			fmt.Fprintf(&b, ", simple: %s", t.simple.kind)
			if fi := facetOf(t.simple.facets); fi != 0 {
				fmt.Fprintf(&b, ", facets: %d", fi)
			}
			if t.simple.kind != kString {
				fmt.Fprintf(&b, ", simpleName: %q", t.simple.name)
			}
			if t.def != "" {
				fmt.Fprintf(&b, ", def: %q", t.def)
			}
		}
		if len(t.parts) > 0 {
			fmt.Fprintf(&b, ", first: %d, n: %d", firstPart, len(t.parts))
		}
		if len(t.attrs) > 0 {
			fmt.Fprintf(&b, ", afirst: %d, an: %d", firstAttr, len(t.attrs))
			for _, a := range t.attrs[1:] {
				if a.ns != t.attrs[0].ns {
					return nil, fmt.Errorf("%s: qualified and unqualified attributes, or attributes of several namespaces, are not supported", t.name)
				}
			}
			if ns := t.attrs[0].ns; ns != "" {
				fmt.Fprintf(&b, ", attrNS: %d", nsIndex[ns])
			}
		}
		if len(t.models) > 0 {
			fmt.Fprintf(&b, ", model: %d", nModels+1)
			base := nModels
			for _, m := range t.models {
				fmt.Fprintf(&models, "{choice: %t, optional: %t, first: %d, n: %d}, // %d %s\n", m.choice, m.optional, nItems, len(m.items), nModels, t.name)
				nModels++
				for _, it := range m.items {
					if it.group >= 0 {
						fmt.Fprintf(&items, "{group: true, index: %d},\n", base+it.group)
					} else {
						fmt.Fprintf(&items, "{index: %d, required: %t}, // %s\n", it.part, it.required, t.parts[it.part].name)
					}
					nItems++
				}
			}
		}
		if len(t.alts) > 0 {
			fmt.Fprintf(&b, ", altFirst: %d, altN: %d", nAlts, len(t.alts))
			for _, a := range t.alts {
				fmt.Fprintf(&alts, "{%d, %d, %d, %#02x}, // %s\n", a.group, a.first, a.n, a.need, t.name)
				nAlts++
			}
		}
		if info != nil {
			fmt.Fprintf(&b, "}, // %d\n", i)
		} else {
			fmt.Fprintf(&b, ", profiles: %#02x}, // %d\n", t.profiles, i)
		}
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s lists the child elements of the types: name, namespace, type, minOccurs, maxOccurs.\n", v("particles"))
	fmt.Fprintf(&b, "var %s = [...]particle{\n", v("particles"))
	b.Write(parts.Bytes())
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s lists the attributes of the types: name, kind, facets, required.\n", v("attributes"))
	fmt.Fprintf(&b, "var %s = [...]attribute{\n", v("attributes"))
	b.Write(attrs.Bytes())
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s lists the facets of the restricted simple types; index 0 is none.\n", v("facetTable"))
	fmt.Fprintf(&b, "var %s = [...]facets{{},\n", v("facetTable"))
	for _, f := range facetList {
		b.WriteString("{")
		if len(f.enum) > 0 {
			fmt.Fprintf(&b, "enum: %#v, ", f.enum)
		}
		if len(f.pattern) > 0 {
			fmt.Fprintf(&b, "patterns: %#v, ", f.pattern)
		}
		fmt.Fprintf(&b, "minLen: %d, maxLen: %d, collapse: %t", f.min, f.max, f.collapse)
		if f.minIncl != "" {
			fmt.Fprintf(&b, ", minIncl: %q", f.minIncl)
		}
		if f.maxIncl != "" {
			fmt.Fprintf(&b, ", maxIncl: %q", f.maxIncl)
		}
		if f.minExcl != "" {
			fmt.Fprintf(&b, ", minExcl: %q", f.minExcl)
		}
		if f.maxExcl != "" {
			fmt.Fprintf(&b, ", maxExcl: %q", f.maxExcl)
		}
		if f.fraction != 0 {
			fmt.Fprintf(&b, ", fraction: %d", f.fraction)
		}
		if f.total != 0 {
			fmt.Fprintf(&b, ", total: %d", f.total)
		}
		if len(f.memberIdx) > 0 {
			idx := make([]string, len(f.memberIdx))
			for i, m := range f.memberIdx {
				idx[i] = strconv.Itoa(m)
			}
			fmt.Fprintf(&b, ", union: []uint16{%s}", strings.Join(idx, ", "))
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n\n")
	if nModels > 0 {
		fmt.Fprintf(&b, "// %s lists the groups of the content models whose groups nest, flattened into sequences: choice, optional, first item, number of items.\n", v("models"))
		fmt.Fprintf(&b, "var %s = [...]model{\n", v("models"))
		b.Write(models.Bytes())
		b.WriteString("}\n\n")
		fmt.Fprintf(&b, "// %s lists the items of the groups: a particle of the type, required by its group, or a group.\n", v("modelItems"))
		fmt.Fprintf(&b, "var %s = [...]modelItem{\n", v("modelItems"))
		b.Write(items.Bytes())
		b.WriteString("}\n\n")
	}
	if nAlts > 0 {
		fmt.Fprintf(&b, "// %s lists the alternatives of the choices flattened into sequences: group, first particle, number of particles, required particles.\n", v("alternatives"))
		fmt.Fprintf(&b, "var %s = [...]alternative{\n", v("alternatives"))
		b.Write(alts.Bytes())
		b.WriteString("}\n\n")
	}
	if info != nil {
		fmt.Fprintf(&b, "// %s holds %s.\n", v("roots"), info.roots)
		fmt.Fprintf(&b, "var %s = [...]particle{\n", v("roots"))
		for _, r := range c.roots {
			fmt.Fprintf(&b, "{%q, %d, %d, 1, 1},\n", r.name, nsIndex[r.ns], newID[r.typ])
		}
	} else {
		b.WriteString("// roots holds the root element of each profile, in profile order.\n")
		b.WriteString("var roots = [numProfiles]particle{\n")
		for p, r := range c.roots {
			fmt.Fprintf(&b, "{%q, %d, %d, 1, 1}, // %s\n", r.name, nsIndex[r.ns], newID[r.typ], profiles[p].name)
		}
	}
	b.WriteString("}\n")
	if info != nil && len(c.extensions) > 0 {
		fmt.Fprintf(&b, "\n// %s holds %s.\n", v("extensions"), info.extensions)
		fmt.Fprintf(&b, "var %s = [...]particle{\n", v("extensions"))
		for _, r := range c.extensions {
			fmt.Fprintf(&b, "{%q, %d, %d, 1, 1},\n", r.name, nsIndex[r.ns], newID[r.typ])
		}
		b.WriteString("}\n")
	}
	if len(c.identities) > 0 {
		if info == nil {
			return nil, errors.New("identity constraints are only supported in a single schema set")
		}
		fmt.Fprintf(&b, "\n// %s lists %s: kind, name, referred constraint (keyref), namespace of the steps, steps of the selector from the root, field, whether the field is an attribute.\n", v("identities"), info.identities)
		fmt.Fprintf(&b, "var %s = [...]identity{\n", v("identities"))
		for _, id := range c.identities {
			steps := make([]string, len(id.selector))
			for i, s := range id.selector {
				steps[i] = strconv.Quote(s)
			}
			fmt.Fprintf(&b, "{%s, %q, %d, %d, []string{%s}, %q, %t},\n", id.kind, id.name, id.refer, nsIndex[id.ns], strings.Join(steps, ", "), id.field, id.attr)
		}
		b.WriteString("}\n")
	}
	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("formatting generated code: %w\n%s", err, b.Bytes())
	}
	return src, nil
}

// reachable returns the types reachable from the roots: the base types of
// simple content derivations are compiled but not emitted.
func (c *compiler) reachable() []*gType {
	seen := map[*gType]bool{}
	var walk func(t *gType)
	walk = func(t *gType) {
		if seen[t] {
			return
		}
		seen[t] = true
		for _, p := range t.parts {
			walk(p.typ)
		}
	}
	for _, r := range c.roots {
		walk(r.typ)
	}
	for _, r := range c.extensions {
		walk(r.typ)
	}
	var out []*gType
	for _, t := range c.types {
		if seen[t] {
			out = append(out, t)
		}
	}
	return out
}

func lowBit(m uint8) int {
	for i := 0; i < 8; i++ {
		if m&(1<<i) != 0 {
			return i
		}
	}
	return 8
}
