package schema

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The ISDOC examples of package isdoc: test001 and test002, ISDOC 6.0.2
// invoices of the repository isdoc/isdoc.pdf, and example1 and example2,
// ISDOC 6.0.1 invoices of the repository isdoc/isdoc2ubl, in the namespace
// of 6.0.2 (Apache License 2.0, see isdoc/testdata).
var isdocExamples = []string{
	"../../isdoc/testdata/test001.isdoc",
	"../../isdoc/testdata/test002.isdoc",
	"../../isdoc/testdata/example1.isdoc",
	"../../isdoc/testdata/example2.isdoc",
}

// checkISDOC parses data and runs CheckISDOC.
func checkISDOC(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckISDOC(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

func TestISDOCExamples(t *testing.T) {
	for _, name := range isdocExamples {
		if r := checkISDOC(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if ISDOCVersion() != "6.0.2" {
		t.Errorf("ISDOCVersion() = %q", ISDOCVersion())
	}
}

// isdocOrders returns n order references, with the ids R0 to R(n-1), to
// check the identity constraints beyond smallIdentity values.
func isdocOrders(n int, dup bool) string {
	var b strings.Builder
	for i := range n {
		id := i
		if dup && i == n-1 {
			id = 0
		}
		fmt.Fprintf(&b, `<OrderReference id="R%d"><SalesOrderID>%d</SalesOrderID></OrderReference>`, id, i)
	}
	return b.String()
}

// isdocMutations are edits of the examples (example1 unless file says
// otherwise) that check each kind of finding and the constructs of the
// ISDOC schema: the group Signature, redefined as repeated ds:Signature
// elements whose content is not checked; the groups BankAccount (in the
// second alternative of Details, and the whole content of
// AlternateBankAccount); the optional sequence of SubDocumentType and
// SubDocumentTypeOrigin; the choices of sequences (the customer of the
// invoice, RegisterIdentification, Details, the validity of a contract);
// the attribute groups; and the identity constraints. When to is set, the
// text from old to the end of to is replaced.
var isdocMutations = []struct {
	name, file, old, to, new string
	rule, msg                string // rule "" = valid
}{
	{name: "signatures", old: "</SupplementsList>",
		new: `</SupplementsList><ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#" Id="s1"><ds:SignedInfo><ds:Anything/></ds:SignedInfo></ds:Signature><ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"/>`},
	{name: "misplaced signature", old: "<SupplementsList>",
		new: `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"/><SupplementsList>`, rule: RuleOrder, msg: "SupplementsList is not allowed at this position"},
	{name: "signature of the ISDOC namespace", old: "</SupplementsList>", new: "</SupplementsList><Signature/>", rule: RuleNamespace, msg: `expected "http://www.w3.org/2000/09/xmldsig#"`},
	{name: "sub document type", old: "<DocumentType>1</DocumentType>",
		new: "<DocumentType>1</DocumentType><SubDocumentType>A</SubDocumentType><SubDocumentTypeOrigin>B</SubDocumentTypeOrigin>"},
	{name: "sub document type alone", old: "<DocumentType>1</DocumentType>",
		new: "<DocumentType>1</DocumentType><SubDocumentType>A</SubDocumentType>", rule: RuleMissing, msg: "SubDocumentTypeOrigin is missing in Invoice (with SubDocumentType)"},
	{name: "anonymous customer", old: "<AccountingCustomerParty>",
		new: "<AnonymousCustomerParty><ID>1</ID><IDScheme>urn:x</IDScheme></AnonymousCustomerParty><AccountingCustomerParty>"},
	{name: "anonymous customer alone", old: "<AccountingCustomerParty>", to: "</AccountingCustomerParty>",
		new: "<AnonymousCustomerParty><ID>1</ID><IDScheme>urn:x</IDScheme></AnonymousCustomerParty>"},
	{name: "no customer", old: "<AccountingCustomerParty>", to: "</AccountingCustomerParty>",
		rule: RuleMissing, msg: "AccountingCustomerParty or AnonymousCustomerParty and AccountingCustomerParty is missing in Invoice"},
	{name: "preformatted register", old: "<RegisterKeptAt>", to: "</RegisterDate>", new: "<Preformatted>Praha, B 4475</Preformatted>"},
	{name: "incomplete register", old: "<RegisterDate>1996-12-31</RegisterDate>", rule: RuleMissing, msg: "RegisterDate is missing in RegisterIdentification"},
	{name: "register in both forms", old: "</RegisterDate>", new: "</RegisterDate><Preformatted>Praha</Preformatted>",
		rule: RuleUnexpected, msg: "Preformatted is not allowed in RegisterIdentification with RegisterKeptAt and RegisterFileRef and RegisterDate: they are alternatives"},
	{name: "payment details of a bank account without BIC", old: "<BIC>GIBACZPX</BIC>", rule: RuleMissing, msg: "BIC is missing in Details (with PaymentDueDate)"},
	{name: "payment details mixing the alternatives", old: "<IssueDate>2013-05-27</IssueDate>",
		new: "<IssueDate>2013-05-27</IssueDate><VariableSymbol>1</VariableSymbol>", rule: RuleUnexpected, msg: "they are alternatives"},
	{name: "alternate bank account without BIC", old: "<BIC>KOBACZPX</BIC>", rule: RuleMissing, msg: "BIC is missing in AlternateBankAccount"},
	{name: "alternate bank account in disorder", old: "<BankCode>0100</BankCode>\n        <Name>Komerční banka, a.s.</Name>",
		new: "<Name>Komerční banka, a.s.</Name>\n        <BankCode>0100</BankCode>", rule: RuleOrder, msg: "BankCode is not allowed at this position in AlternateBankAccount"},
	{name: "contract of unbounded validity", file: "example2", old: "<LastValidDate>2014-06-18</LastValidDate>", new: "<LastValidDateUnbounded/>"},
	{name: "contract of two validities", file: "example2", old: "<LastValidDate>2014-06-18</LastValidDate>",
		new: "<LastValidDate>2014-06-18</LastValidDate><LastValidDateUnbounded/>", rule: RuleUnexpected, msg: "they are alternatives"},
	{name: "repeated note", old: "<Note>Nepovinná poznámka k dokladu</Note>",
		new: "<Note>Nepovinná poznámka k dokladu</Note><Note>2</Note>", rule: RuleCount, msg: "Note may occur only once in Invoice"},
	{name: "boolean 1", old: "<VATApplicable>true</VATApplicable>", new: "<VATApplicable>1</VATApplicable>", rule: RuleType, msg: "VATApplicable"},
	{name: "unknown document type", old: "<DocumentType>1</DocumentType>", new: "<DocumentType>8</DocumentType>", rule: RuleType, msg: "DocumentType"},
	{name: "line reference without ref", old: `<OrderReference ref="Obj1">`, new: "<OrderReference>", rule: RuleAttributeMissing, msg: "attribute ref is required on OrderReference"},
	{name: "unknown attribute", old: `<OrderReference id="Obj1">`, new: `<OrderReference id="Obj1" ref="Obj1">`, rule: RuleAttribute, msg: "attribute ref is not allowed on OrderReference"},
	{name: "extension of the ISDOC namespace", old: `<extenzeH:UserfieldName xmlns:extenzeH="http://anydomain.cz/branch/developer/head">my user data</extenzeH:UserfieldName>`,
		new: "<ID>1</ID>", rule: RuleUnexpected, msg: "ID is not allowed in Extensions"},
	{name: "unknown element", old: "<DocumentType>1</DocumentType>", new: "<DocumentType>1</DocumentType><Extra/>", rule: RuleUnexpected, msg: "Extra is not allowed in Invoice"},
	{name: "missing UUID", old: "<UUID>7B4C5BE0-288C-11D2-8E62-004095452B84</UUID>", rule: RuleMissing, msg: "UUID is missing in Invoice"},
	{name: "text in a sequence", old: "<OrderReferences>", new: "<OrderReferences>text", rule: RuleText, msg: "OrderReferences holds elements only"},

	// Identity constraints.
	{name: "references without id", old: "</OrderReferences>",
		new: "<OrderReference><SalesOrderID>3</SalesOrderID></OrderReference><OrderReference><SalesOrderID>4</SalesOrderID></OrderReference></OrderReferences>"},
	{name: "duplicate order reference", old: `<OrderReference id="Obj2">`, new: `<OrderReference id="Obj1">`,
		rule: RuleIdentity, msg: `the @id "Obj1" of OrderReference is not unique: another OrderReference has it (xs:unique OrderReferences)`},
	{name: "unknown order reference", old: `<OrderReference ref="Obj2">`, new: `<OrderReference ref="Obj3">`,
		rule: RuleIdentity, msg: `the @ref "Obj3" of InvoiceLines/InvoiceLine/OrderReference matches the @id of no OrderReferences/OrderReference (xs:keyref OrderReferencesRef, referring to the xs:unique OrderReferences)`},
	{name: "reference compared as a string", old: `<OrderReference ref="Obj2">`, new: `<OrderReference ref="Obj2 ">`, rule: RuleIdentity, msg: `"Obj2 "`},
	{name: "unknown delivery note", old: `<DeliveryNoteReference ref="DL1">`, new: `<DeliveryNoteReference ref="DL2">`, rule: RuleIdentity, msg: "xs:keyref DeliveryNoteReferencesRef"},
	{name: "delivery note without id", old: `<DeliveryNoteReference id="DL1">`, new: `<DeliveryNoteReference>`, rule: RuleIdentity, msg: `the @ref "DL1"`},
	{name: "unknown original document", old: `<OriginalDocumentReference ref="OrigDoc">`, new: `<OriginalDocumentReference ref="Other">`, rule: RuleIdentity, msg: "xs:keyref OriginalDocumentReferencesRef"},
	{name: "unknown contract", file: "example2", old: `<ContractReference ref="Contract-1">`, new: `<ContractReference ref="Contract-2">`, rule: RuleIdentity, msg: "xs:keyref ContractReferencesRef"},
	{name: "duplicate contract", file: "example2", old: "</ContractReferences>",
		new: `<ContractReference id="Contract-1"><ID>2</ID><IssueDate>2012-06-18</IssueDate></ContractReference></ContractReferences>`, rule: RuleIdentity, msg: "xs:unique ContractReferences"},
	{name: "duplicate line", old: "<ID>2</ID>", new: "<ID>1</ID>", rule: RuleIdentity, msg: `the ID "1" of InvoiceLine is not unique: another InvoiceLine has it (xs:key InvoiceLines)`},
	{name: "line without ID", old: "<ID>3</ID>", rule: RuleIdentity, msg: "InvoiceLine has no ID, which the xs:key InvoiceLines requires"},
	{name: "line with two IDs", old: "<ID>3</ID>", new: "<ID>3</ID><ID>4</ID>", rule: RuleIdentity, msg: "InvoiceLine holds several ID: the field of the xs:key InvoiceLines matches a single element"},
	{name: "many order references", old: "</OrderReferences>", new: isdocOrders(40, false) + "</OrderReferences>"},
	{name: "many order references, one duplicate", old: "</OrderReferences>", new: isdocOrders(40, true) + "</OrderReferences>",
		rule: RuleIdentity, msg: `the @id "R0" of OrderReference is not unique`},
	{name: "unknown references among many", old: `<OrderReference id="Obj1">`, to: "</OrderReferences>",
		new: isdocOrders(40, false) + "</OrderReferences>", rule: RuleIdentity, msg: `the @ref "Obj1" of InvoiceLines/InvoiceLine/OrderReference matches the @id of no`},
}

func TestISDOCMutations(t *testing.T) {
	for _, c := range isdocMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkISDOC(t, isdocMutate(t, c.file, c.old, c.to, c.new))
			if c.rule == "" {
				if len(r.Findings) > 0 {
					t.Errorf("unexpected findings:\n%s", r)
				}
				return
			}
			for _, f := range r.Findings {
				if f.Rule == c.rule && strings.Contains(f.Message, c.msg) {
					return
				}
			}
			t.Errorf("no %s finding with %q:\n%s", c.rule, c.msg, r)
		})
	}
}

// isdocMutate returns the example file (example1 when empty) with old, or
// the text from old to the end of to, replaced by new.
func isdocMutate(t testing.TB, file, old, to, new string) []byte {
	t.Helper()
	if file == "" {
		file = "example1"
	}
	src := readFile(t, "../../isdoc/testdata/"+file+".isdoc")
	if to == "" {
		return replace(t, src, old, new)
	}
	s := string(src)
	i := strings.Index(s, old)
	j := strings.Index(s, to)
	if i < 0 || j < i {
		t.Fatalf("mutation: %q to %q not found", old, to)
	}
	return []byte(s[:i] + new + s[j+len(to):])
}

func TestISDOCRoot(t *testing.T) {
	for _, data := range []string{
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		`<Invoice xmlns="http://isdoc.cz/namespace/invoice" version="5.2"/>`,
		`<CommonDocument xmlns="http://isdoc.cz/namespace/2013" version="6.0.2"/>`,
	} {
		r := checkISDOC(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
	CheckISDOC(&rules.Checker{Report: &rules.Report{}}, nil)
}

// TestISDOCCatalog checks that the descriptions of XSD-ROOT and
// XSD-NAMESPACE, which zerechnung rules prints, name ISDOC, and that
// XSD-IDENTITY is an error.
func TestISDOCCatalog(t *testing.T) {
	identity := false
	for _, ri := range Catalog {
		if (ri.ID == RuleRoot || ri.ID == RuleNamespace) && !strings.Contains(ri.Description, "ISDOC") {
			t.Errorf("%s: %q does not name ISDOC", ri.ID, ri.Description)
		}
		if ri.ID == RuleIdentity {
			identity = ri.Severity == rules.Error && strings.Contains(ri.Description, "ISDOC")
		}
	}
	if !identity {
		t.Errorf("%s is not in the catalog as an error naming ISDOC", RuleIdentity)
	}
}
