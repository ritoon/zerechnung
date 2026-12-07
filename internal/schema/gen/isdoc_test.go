package main

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// isdocBase is a small schema in the style of isdoc-invoice-6.0.2.xsd: the
// group Signature, a wildcard of the xmldsig namespace; the group
// BankAccount, in the second sequence of a choice (DetailsType) and as
// the whole content of a type (AlternateBankAccountType); attribute groups;
// a choice of a sequence and an element as the content of a type
// (RegisterType); and a root that holds an optional sequence, a choice
// whose alternatives share an element, the group Signature, repeated, and
// identity constraints. %s holds extra top-level components, %s extra
// particles of the root, %s extra identity constraints of the root.
const isdocBase = `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns="http://isdoc.cz/namespace/2013" xmlns:isdoc="http://isdoc.cz/namespace/2013"
    targetNamespace="http://isdoc.cz/namespace/2013" elementFormDefault="qualified" version="6.0.2">
  <xs:group name="Signature">
    <xs:sequence>
      <xs:any namespace="http://www.w3.org/2000/09/xmldsig#" processContents="lax"/>
    </xs:sequence>
  </xs:group>
  <xs:group name="BankAccount">
    <xs:sequence>
      <xs:element name="ID" type="xs:string"/>
      <xs:element name="IBAN" type="xs:string"/>
    </xs:sequence>
  </xs:group>
  <xs:attributeGroup name="IdAttribute">
    <xs:attribute name="id" type="xs:string"/>
  </xs:attributeGroup>
  <xs:attributeGroup name="RefAttribute">
    <xs:attribute name="ref" type="xs:string" use="required"/>
  </xs:attributeGroup>
  <xs:complexType name="ReferencesType">
    <xs:sequence>
      <xs:element name="Reference" type="ReferenceType" maxOccurs="unbounded"/>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="ReferenceType">
    <xs:sequence>
      <xs:element name="Number" type="xs:string"/>
    </xs:sequence>
    <xs:attributeGroup ref="IdAttribute"/>
  </xs:complexType>
  <xs:complexType name="LinesType">
    <xs:sequence>
      <xs:element name="Line" type="LineType" maxOccurs="unbounded"/>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="LineType">
    <xs:sequence>
      <xs:element name="ID" type="xs:string"/>
      <xs:element name="Reference" type="LineReferenceType" minOccurs="0"/>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="LineReferenceType">
    <xs:attributeGroup ref="RefAttribute"/>
  </xs:complexType>
  <xs:complexType name="DetailsType">
    <xs:sequence>
      <xs:choice>
        <xs:sequence>
          <xs:element name="DocumentID" type="xs:string"/>
        </xs:sequence>
        <xs:sequence>
          <xs:element name="DueDate" type="xs:date"/>
          <xs:group ref="BankAccount"/>
          <xs:element name="Symbol" type="xs:string" minOccurs="0"/>
        </xs:sequence>
      </xs:choice>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="RegisterType">
    <xs:choice>
      <xs:sequence>
        <xs:element name="KeptAt" type="xs:string"/>
        <xs:element name="FileRef" type="xs:string"/>
      </xs:sequence>
      <xs:element name="Preformatted" type="xs:string"/>
    </xs:choice>
  </xs:complexType>
  <xs:complexType name="AlternateBankAccountType">
    <xs:group ref="BankAccount"/>
  </xs:complexType>
  %s
  <xs:element name="Invoice">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="DocumentType" type="xs:integer"/>
        <xs:sequence minOccurs="0">
          <xs:element name="SubDocumentType" type="xs:string"/>
          <xs:element name="SubDocumentTypeOrigin" type="xs:string"/>
        </xs:sequence>
        <xs:choice>
          <xs:element name="AccountingCustomerParty" type="xs:string"/>
          <xs:sequence>
            <xs:element name="AnonymousCustomerParty" type="xs:string"/>
            <xs:element name="AccountingCustomerParty" type="xs:string" minOccurs="0"/>
          </xs:sequence>
        </xs:choice>
        <xs:element name="References" type="ReferencesType" minOccurs="0"/>
        <xs:element name="Lines" type="LinesType"/>
        <xs:element name="Details" type="DetailsType"/>
        <xs:element name="Register" type="RegisterType"/>
        <xs:element name="AlternateBankAccount" type="AlternateBankAccountType" minOccurs="0"/>
        %s
        <xs:group ref="Signature" minOccurs="0" maxOccurs="unbounded"/>
      </xs:sequence>
      <xs:attribute name="version" use="required" type="xs:string"/>
    </xs:complexType>
    <xs:unique name="References">
      <xs:selector xpath="isdoc:References/isdoc:Reference"/>
      <xs:field xpath="@id"/>
    </xs:unique>
    <xs:keyref name="ReferencesRef" refer="References">
      <xs:selector xpath="isdoc:Lines/isdoc:Line/isdoc:Reference"/>
      <xs:field xpath="@ref"/>
    </xs:keyref>
    <xs:key name="Lines">
      <xs:selector xpath=" isdoc:Lines / isdoc:Line "/>
      <xs:field xpath="isdoc:ID"/>
    </xs:key>
    %s
  </xs:element>
</xs:schema>
`

// isdocDsig is the main schema, in the style of
// isdoc-invoice-dsig-6.0.2.xsd: it imports the xmldsig schema, which is
// never read, and redefines groups of isdocBase. %s holds the content of
// the xs:redefine.
const isdocDsig = `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="http://isdoc.cz/namespace/2013" xmlns="http://isdoc.cz/namespace/2013"
    xmlns:ds="http://www.w3.org/2000/09/xmldsig#" elementFormDefault="qualified">
  <xs:import namespace="http://www.w3.org/2000/09/xmldsig#" schemaLocation="xmldsig-core-schema.xsd"/>
  <xs:redefine schemaLocation="isdoc-invoice-6.0.2.xsd">
    %s
  </xs:redefine>
</xs:schema>
`

// isdocSignature is the redefinition of the group Signature of the ISDOC
// schema for the validation of the signature.
const isdocSignature = `<xs:group name="Signature"><xs:sequence><xs:element ref="ds:Signature"/></xs:sequence></xs:group>`

// isdocFS returns the schemas of isdocFiles written from isdocDsig, with
// the redefinitions redefine, and from isdocBase.
func isdocFS(redefine, components, particles, identities string) fstest.MapFS {
	return fstest.MapFS{
		isdocFiles[0].name: &fstest.MapFile{Data: fmt.Appendf(nil, isdocDsig, redefine)},
		isdocFiles[1].name: &fstest.MapFile{Data: fmt.Appendf(nil, isdocBase, components, particles, identities)},
	}
}

func TestGenerateISDOC(t *testing.T) {
	src, err := compileISDOC(isdocFS(isdocSignature, "", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "isdoc_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const isdocSchemaVersion = "6.0.2"`,
		`var isdocRoots = [...]particle{`,
		// Both schemas are listed, the main one first.
		"isdoc-invoice-dsig-6.0.2.xsd\n//\t",
		// The redefined group Signature is a ds:Signature element, whose
		// content is not checked, repeated at the end of the root.
		`{name: "ds:Signature (not checked)", content: contentSkip},`,
		`{"Signature", 2, 0, 0, unbounded}`,
		// The optional sequence of the root is a group of its own: the two
		// elements, or nothing.
		"{1, 1, 2, 0x03}, // type of isdoc:Invoice\n",
		"{1, 3, 0, 0x00}, // type of isdoc:Invoice\n",
		// The customer is AccountingCustomerParty, or AnonymousCustomerParty
		// with an optional AccountingCustomerParty, whose particle the
		// first alternative shares.
		`{"AnonymousCustomerParty", 1, `,
		"{2, 4, 1, 0x01}, // type of isdoc:Invoice\n",
		"{2, 3, 2, 0x01}, // type of isdoc:Invoice\n",
		// The second alternative of DetailsType holds the elements of the
		// group BankAccount, required.
		"{1, 0, 1, 0x01}, // isdoc:DetailsType\n",
		"{1, 1, 4, 0x07}, // isdoc:DetailsType\n",
		// The choice of RegisterType is flattened.
		"{1, 0, 2, 0x03}, // isdoc:RegisterType\n",
		"{1, 2, 1, 0x01}, // isdoc:RegisterType\n",
		// The content of AlternateBankAccountType is the group BankAccount.
		`{name: "isdoc:AlternateBankAccountType", content: contentElements, first: `,
		// The attribute groups give their attributes to the types.
		`{"id", kString, 0, false},`,
		`{"ref", kString, 0, true},`,
		// The identity constraints of the root.
		`var isdocIdentities = [...]identity{`,
		`{identityUnique, "References", 0, 1, []string{"References", "Reference"}, "id", true},`,
		`{identityKeyref, "ReferencesRef", 0, 1, []string{"Lines", "Line", "Reference"}, "ref", true},`,
		`{identityKey, "Lines", 0, 1, []string{"Lines", "Line"}, "ID", false},`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	again, err := compileISDOC(isdocFS(isdocSignature, "", "", ""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedISDOC(t *testing.T) {
	group := `<xs:group name="G"><xs:sequence>%s</xs:sequence></xs:group>`
	identity := `<xs:%s name="X"%s><xs:selector xpath="%s"/><xs:field xpath="%s"/></xs:%[1]s>`
	for _, tc := range []struct{ name, redefine, components, particles, identities, err string }{
		{"redefinition of a type", isdocSignature + `<xs:complexType name="RegisterType"/>`, "", "", "", "xs:redefine of xs:complexType is not supported"},
		{"redefinition of an unknown group", `<xs:group name="Other"><xs:sequence><xs:element ref="ds:Signature"/></xs:sequence></xs:group>`, "", "", "",
			"group isdoc:Other, which isdoc-invoice-6.0.2.xsd does not define"},
		{"redefinition that extends the group", `<xs:group name="Signature"><xs:sequence><xs:group ref="Signature"/></xs:sequence></xs:group>`, "", "", "",
			"redefined group isdoc:Signature refers to itself"},
		{"group of a wildcard repeated", "", "", "", "", "group Signature: an optional or repeated group must hold a single element"},
		{"group of two elements repeated", isdocSignature, fmt.Sprintf(group, `<xs:element name="P" type="xs:string"/><xs:element name="Q" type="xs:string"/>`),
			`<xs:group ref="G" minOccurs="0"/>`, "", "group G: an optional or repeated group must hold a single element"},
		{"group of an optional element repeated", isdocSignature, fmt.Sprintf(group, `<xs:element name="P" type="xs:string" minOccurs="0"/>`),
			`<xs:group ref="G" maxOccurs="2"/>`, "", "group G: the element of an optional or repeated group must occur once"},
		{"group holding a choice", isdocSignature, fmt.Sprintf(group, `<xs:choice><xs:element name="P" type="xs:string"/><xs:element name="Q" type="xs:string"/></xs:choice>`),
			`<xs:group ref="G"/>`, "", "group G: xs:choice is not supported"},
		{"unknown group", isdocSignature, "", `<xs:group ref="Unknown"/>`, "", "unknown group isdoc:Unknown"},
		{"required nested sequence", isdocSignature, "", `<xs:sequence><xs:element name="P" type="xs:string"/></xs:sequence>`, "",
			"nested xs:sequence that is required or repeated is not supported"},
		{"repeated nested sequence", isdocSignature, "", `<xs:sequence minOccurs="0" maxOccurs="2"><xs:element name="P" type="xs:string"/></xs:sequence>`, "",
			"nested xs:sequence that is required or repeated is not supported"},
		{"choice in a nested sequence", isdocSignature, "",
			`<xs:sequence minOccurs="0"><xs:choice><xs:element name="P" type="xs:string"/><xs:element name="Q" type="xs:string"/></xs:choice></xs:sequence>`, "",
			"xs:choice in a nested xs:sequence is not supported"},
		{"attribute group with a wildcard", isdocSignature, `<xs:attributeGroup name="AG"><xs:anyAttribute/></xs:attributeGroup>`,
			`<xs:element name="P"><xs:complexType><xs:attributeGroup ref="AG"/></xs:complexType></xs:element>`, "",
			"attribute group isdoc:AG: xs:anyAttribute is not supported"},
		{"unknown attribute group", isdocSignature, "", `<xs:element name="P"><xs:complexType><xs:attributeGroup ref="AG"/></xs:complexType></xs:element>`, "",
			"unknown attribute group isdoc:AG"},
		{"identity constraint of another element", isdocSignature,
			`<xs:element name="P"><xs:complexType/><xs:unique name="U"><xs:selector xpath="isdoc:A"/><xs:field xpath="@id"/></xs:unique></xs:element>`,
			`<xs:element ref="P"/>`, "", "unsupported xs:unique"},
		{"descendant selector", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", ".//isdoc:Lines", "@id"), `XPath step ".`},
		{"wildcard selector", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", "isdoc:Lines/isdoc:*", "@id"), `XPath step "isdoc:*"`},
		{"steps in two namespaces", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", "isdoc:Lines/Line", "@id"), "steps in several namespaces"},
		{"field of a child attribute", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", "isdoc:Lines", "isdoc:Line/@id"), `XPath step "isdoc:Line/@id"`},
		{"qualified attribute field", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", "isdoc:Lines", "@isdoc:id"), `field "@isdoc:id"`},
		{"undeclared prefix", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", "p:Lines", "@id"), `undeclared prefix in "p:Lines"`},
		{"two fields", isdocSignature, "", "",
			`<xs:unique name="X"><xs:selector xpath="isdoc:Lines"/><xs:field xpath="@a"/><xs:field xpath="@b"/></xs:unique>`, "one selector and one field"},
		{"name used twice", isdocSignature, "", "", fmt.Sprintf(identity, "unique", "", "isdoc:Lines", "@id") + fmt.Sprintf(identity, "key", "", "isdoc:Lines", "@id"),
			`identity constraint "X": the name is empty or already used`},
		{"keyref to a keyref", isdocSignature, "", "", fmt.Sprintf(identity, "keyref", ` refer="ReferencesRef"`, "isdoc:Lines", "@id"),
			`refer "ReferencesRef" is not a key or unique constraint declared before it`},
		{"keyref to an unknown constraint", isdocSignature, "", "", fmt.Sprintf(identity, "keyref", ` refer="Unknown"`, "isdoc:Lines", "@id"),
			`refer "Unknown" is not a key or unique constraint`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileISDOC(isdocFS(tc.redefine, tc.components, tc.particles, tc.identities))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

// TestIdentityElsewhere checks that the identity constraints stop the
// generator in the schemas compiled without them, such as e-SLOG.
func TestIdentityElsewhere(t *testing.T) {
	root := `<xsd:element name="X"><xsd:complexType/><xsd:key name="K"><xsd:selector xpath="a"/><xsd:field xpath="@b"/></xsd:key></xsd:element>`
	_, err := compileESLOG(eslogFS(`<xsd:element ref="X" minOccurs="0"/>`, root))
	if err == nil || !strings.Contains(err.Error(), "unsupported xs:key") {
		t.Errorf("error = %v", err)
	}
}

func TestISDOCChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range isdocFS(isdocSignature, "", "", "") {
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateISDOC(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
	if _, err := generateISDOC(filepath.Join(dir, "missing.zip")); err == nil {
		t.Error("no error for a missing archive")
	}
}

// TestUpToDateISDOC checks that isdoc_tables_gen.go matches the schemas of
// the archive named by FX_ISDOC.
func TestUpToDateISDOC(t *testing.T) {
	zip := os.Getenv("FX_ISDOC")
	if zip == "" {
		t.Skip("FX_ISDOC not set")
	}
	src, err := generateISDOC(zip)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "isdoc_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("isdoc_tables_gen.go is out of date: run go generate -run -isdoc in internal/schema")
	}
}
