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

// ebInterfaceTemplate is a small schema in the style of the ebInterface
// ones: qualified elements, attributes qualified by attributeFormDefault
// (%[3]s) and declared globally, a complex content extension that adds
// particles, decimal types with fractionDigits and totalDigits, a sequence
// that holds a repeated choice followed (%[4]s) by an extension element of
// a namespace whose schema is not read, and ds:Signature. %[1]s is the
// target namespace, %[2]s extra particles of the party type.
const ebInterfaceTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns="%[1]s" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:dsig="http://www.w3.org/2000/09/xmldsig#"
    xmlns:ext="http://www.ebinterface.at/schema/4p3/extensions/ext" targetNamespace="%[1]s" elementFormDefault="qualified" attributeFormDefault="%[3]s">
  <xs:import namespace="http://www.w3.org/2000/09/xmldsig#" schemaLocation="http://www.w3.org/TR/2002/REC-xmldsig-core-20020212/xmldsig-core-schema.xsd"/>
  <xs:import namespace="http://www.ebinterface.at/schema/4p3/extensions/ext" schemaLocation="ebInterfaceExtension.xsd"/>
  <xs:element name="Invoice" type="InvoiceType"/>
  <xs:element name="Biller" type="BillerType"/>
  <xs:element name="Amount" type="Decimal2Type"/>
  <xs:element name="Rate" type="RateType"/>
  <xs:element name="Reduction" type="Decimal2Type"/>
  <xs:element name="Surcharge" type="Decimal2Type"/>
  <xs:element name="Details" type="DetailsType"/>
  <xs:attribute name="GeneratingSystem" type="xs:string"/>
  <xs:attribute name="Unit" type="xs:string"/>
  <xs:complexType name="InvoiceType">
    <xs:sequence>
      <xs:element ref="dsig:Signature" minOccurs="0"/>
      <xs:element ref="Biller"/>
      <xs:element ref="Details"/>
      <xs:element ref="Amount"/>
      <xs:element ref="Rate" minOccurs="0"/>
    </xs:sequence>
    <xs:attribute ref="GeneratingSystem" use="required"/>
  </xs:complexType>
  <xs:complexType name="AbstractPartyType">
    <xs:sequence>
      <xs:element name="VATIdentificationNumber" type="xs:string"/>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="BillerType">
    <xs:complexContent>
      <xs:extension base="AbstractPartyType">
        <xs:sequence>
          <xs:element name="InvoiceRecipientsBillerID" type="xs:string" minOccurs="0"/>
          %[2]s
        </xs:sequence>
        <xs:attribute name="Unit" type="xs:string"/>
      </xs:extension>
    </xs:complexContent>
  </xs:complexType>
  <xs:complexType name="DetailsType">
    <xs:sequence>
      <xs:choice maxOccurs="unbounded">
        <xs:element ref="Reduction" minOccurs="0"/>
        <xs:element ref="Surcharge" minOccurs="0"/>
      </xs:choice>
      %[4]s
    </xs:sequence>
  </xs:complexType>
  <xs:simpleType name="Decimal2Type">
    <xs:restriction base="xs:decimal">
      <xs:fractionDigits value="2"/>
    </xs:restriction>
  </xs:simpleType>
  <xs:simpleType name="RateType">
    <xs:restriction base="xs:decimal">
      <xs:fractionDigits value="8"/>
      <xs:totalDigits value="17"/>
    </xs:restriction>
  </xs:simpleType>
</xs:schema>
`

// ebInterfaceFS returns the four schemas of ebInterfaceFiles written from
// ebInterfaceTemplate: qualified attributes and the extension element in
// 4.3, the extra particles of the party in 6.1.
func ebInterfaceFS(extra string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for i, f := range ebInterfaceFiles {
		form, ext, parts := "unqualified", "", ""
		if i == 0 {
			form, ext = "qualified", `<xs:element ref="ext:DetailsExtension" minOccurs="0"/>`
		}
		if i == len(ebInterfaceFiles)-1 {
			parts = extra
		}
		fsys[f.name] = &fstest.MapFile{Data: fmt.Appendf(nil, ebInterfaceTemplate, f.ns, parts, form, ext)}
	}
	return fsys
}

func TestGenerateEbInterface(t *testing.T) {
	src, err := compileEbInterface(ebInterfaceFS(""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "ebinterface_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const ebInterfaceSchemaVersion = "6.1"`,
		`var ebInterfaceRoots = [...]particle{`,
		`{name: "ds:Signature (not checked)", content: contentSkip}`,
		// The global attribute of 4.3 is qualified, the attributes of the
		// later versions are not.
		`{name: "eb43:InvoiceType", content: contentElements, first: `,
		`an: 1, attrNS: 1}`,
		`{"GeneratingSystem", kString, 0, true},`,
		// The particles of AbstractPartyType, then those of the extension.
		`{"VATIdentificationNumber", 5, `,
		`{"InvoiceRecipientsBillerID", 5, `,
		// The sequence of a repeated choice is that choice, and the
		// extension element of 4.3 one of its alternatives.
		`{name: "eb43:DetailsType", content: contentElements, choice: true, min: 1, max: unbounded, first: `,
		`{"DetailsExtension", 2, `,
		`{name: "eb61:DetailsType", content: contentElements, choice: true, min: 1, max: unbounded, first: `,
		`fraction: 3}`,
		`fraction: 9, total: 17}`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	// The type of the party of 6.1 has its two elements and its attribute,
	// unqualified.
	if line := typeLine(src, "eb61:BillerType"); !strings.Contains(line, "n: 2, afirst: ") || strings.Contains(line, "attrNS") {
		t.Errorf("eb61:BillerType = %s", line)
	}
	again, err := compileEbInterface(ebInterfaceFS(""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

// typeLine returns the line of src that declares the type name.
func typeLine(src []byte, name string) string {
	for line := range strings.SplitSeq(string(src), "\n") {
		if strings.Contains(line, fmt.Sprintf(`{name: %q, `, name)) {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

func TestUnsupportedEbInterface(t *testing.T) {
	for _, tc := range []struct{ name, extra, err string }{
		{"name used twice", `<xs:element name="VATIdentificationNumber" type="xs:string"/>`, "twice"},
		{"nested choice", `<xs:choice><xs:element name="A" type="xs:string"/><xs:element name="B" type="xs:string"/></xs:choice>`, "nested choices"},
		{"fractionDigits on a string", `<xs:element name="A"><xs:simpleType><xs:restriction base="xs:string"><xs:fractionDigits value="2"/></xs:restriction></xs:simpleType></xs:element>`, "not xs:decimal"},
		{"bad totalDigits", `<xs:element name="A"><xs:simpleType><xs:restriction base="xs:decimal"><xs:totalDigits value="0"/></xs:restriction></xs:simpleType></xs:element>`, "bad totalDigits"},
		{"unknown attribute", `<xs:element name="A"><xs:complexType><xs:attribute ref="Missing"/></xs:complexType></xs:element>`, "not declared"},
		{"mixed attribute forms", `<xs:element name="A"><xs:complexType><xs:attribute ref="Unit"/><xs:attribute name="B" type="xs:string"/></xs:complexType></xs:element>`, "qualified and unqualified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileEbInterface(ebInterfaceFS(tc.extra))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestEbInterfaceChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range ebInterfaceFS("") {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateEbInterface(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
}

// TestUpToDateEbInterface checks that ebinterface_tables_gen.go matches the
// ebInterface schemas of the directory named by FX_EBINTERFACE.
func TestUpToDateEbInterface(t *testing.T) {
	dir := os.Getenv("FX_EBINTERFACE")
	if dir == "" {
		t.Skip("FX_EBINTERFACE not set")
	}
	src, err := generateEbInterface(dir)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "ebinterface_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("ebinterface_tables_gen.go is out of date: run go generate -run -ebinterface in internal/schema")
	}
}
