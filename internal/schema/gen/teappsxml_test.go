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

// teappsxmlTemplate is a small schema in the style of TEAPPSXML 3.0: encoded
// in ISO-8859-1 (the enumeration ÄÖ is written in that encoding), no
// target namespace, an element without type, which admits anything
// (PAYMENT_CONTROL), a nested choice of a single optional element
// (INVOICES, as TEAPPSXML declares it), a
// mixed type whose content is only attributes, whose text is a string
// (AMOUNT), and a mixed type of simple content, where mixed has no effect
// (TITLE). %s holds extra particles of CONTENT_FRAME, %s the encoding.
const teappsxmlTemplate = `<?xml version="1.0" encoding="%[2]s"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" elementFormDefault="qualified">
	<xsd:element name="INVOICE_CENTER">
		<xsd:complexType>
			<xsd:sequence>
				<xsd:element ref="CONTENT_FRAME" maxOccurs="unbounded"/>
			</xsd:sequence>
		</xsd:complexType>
	</xsd:element>
	<xsd:element name="CONTENT_FRAME">
		<xsd:complexType>
			<xsd:sequence>
				<xsd:element ref="PAYMENT_CONTROL" minOccurs="0"/>
				<xsd:choice minOccurs="1" maxOccurs="1">
					<xsd:element ref="INVOICES" minOccurs="0" maxOccurs="1"/>
				</xsd:choice>
				%[1]s
			</xsd:sequence>
		</xsd:complexType>
	</xsd:element>
	<xsd:element name="PAYMENT_CONTROL"></xsd:element>
	<xsd:element name="INVOICES">
		<xsd:complexType>
			<xsd:sequence>
				<xsd:element name="AMOUNT" type="amountType"/>
				<xsd:element name="TITLE" type="TitleType"/>
				<xsd:element name="CODE" type="codeType"/>
			</xsd:sequence>
		</xsd:complexType>
	</xsd:element>
	<xsd:complexType name="amountType" mixed="true">
		<xsd:attribute name="SIGN" type="signType" use="optional"/>
	</xsd:complexType>
	<xsd:complexType name="TitleType" mixed="true">
		<xsd:simpleContent>
			<xsd:extension base="titleType">
				<xsd:attribute name="INFO_TYPE" type="xsd:string"/>
			</xsd:extension>
		</xsd:simpleContent>
	</xsd:complexType>
	<xsd:simpleType name="titleType">
		<xsd:restriction base="xsd:string">
			<xsd:maxLength value="100"/>
		</xsd:restriction>
	</xsd:simpleType>
	<xsd:simpleType name="signType">
		<xsd:restriction base="xsd:string">
			<xsd:enumeration value="+"/>
			<xsd:enumeration value="-"/>
		</xsd:restriction>
	</xsd:simpleType>
	<xsd:simpleType name="codeType">
		<xsd:restriction base="xsd:string">
			<xsd:enumeration value="` + "\xc4\xd6" + `"/>
		</xsd:restriction>
	</xsd:simpleType>
</xsd:schema>
`

// teappsxmlFS returns the schema of teappsxmlFiles written from
// teappsxmlTemplate.
func teappsxmlFS(extra, encoding string) fstest.MapFS {
	return fstest.MapFS{teappsxmlFiles[0].name: &fstest.MapFile{Data: fmt.Appendf(nil, teappsxmlTemplate, extra, encoding)}}
}

func TestGenerateTEAPPSXML(t *testing.T) {
	src, err := compileTEAPPSXML(teappsxmlFS("", "ISO-8859-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "teappsxml_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const teappsxmlSchemaVersion = "3.0"`,
		"var teappsxmlRoots = [...]particle{\n\t{\"INVOICE_CENTER\", 0, 2, 1, 1},\n}",
		// The element without type is not checked.
		`{name: "xs:anyType (not checked)", content: contentSkip},`,
		`{"PAYMENT_CONTROL", 0, 3, 0, 1},`,
		// The choice of a single element is that element, optional as
		// the choice.
		`{"INVOICES", 0, 1, 0, 1},`,
		// The text of a mixed type without child element is a string.
		`{name: "{}amountType", content: contentSimple, simple: kString, afirst: 1, an: 1},`,
		`{name: "{}TitleType", content: contentSimple, simple: kString, facets: 1, afirst: 0, an: 1},`,
		// The enumeration is read in ISO-8859-1.
		`{enum: []string{"ÄÖ"}, `,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	again, err := compileTEAPPSXML(teappsxmlFS("", "ISO-8859-1"))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedTEAPPSXML(t *testing.T) {
	for _, tc := range []struct{ name, extra, encoding, err string }{
		{"mixed content with elements", `<xsd:element name="X"><xsd:complexType mixed="true"><xsd:sequence><xsd:element name="Y" type="xsd:string"/></xsd:sequence></xsd:complexType></xsd:element>`,
			"ISO-8859-1", "mixed content with xs:sequence is not supported"},
		{"choice of two elements", `<xsd:choice><xsd:element name="A" type="xsd:string"/><xsd:element name="A" type="xsd:int"/></xsd:choice>`, "ISO-8859-1", "A"},
		{"choice of a required element", `<xsd:choice><xsd:element name="A" type="xsd:string"/></xsd:choice>`, "ISO-8859-1", "two alternatives"},
		{"choice of a repeated element", `<xsd:choice minOccurs="0"><xsd:element name="A" type="xsd:string" maxOccurs="2"/></xsd:choice>`, "ISO-8859-1", "two alternatives"},
		{"other encoding", "", "windows-1252", `unsupported encoding "windows-1252"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileTEAPPSXML(teappsxmlFS(tc.extra, tc.encoding))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestTEAPPSXMLChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range teappsxmlFS("", "ISO-8859-1") {
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateTEAPPSXML(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
}

// TestUpToDateTEAPPSXML checks that teappsxml_tables_gen.go matches the
// schema of the directory named by FX_TEAPPSXML.
func TestUpToDateTEAPPSXML(t *testing.T) {
	dir := os.Getenv("FX_TEAPPSXML")
	if dir == "" {
		t.Skip("FX_TEAPPSXML not set")
	}
	src, err := generateTEAPPSXML(dir)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "teappsxml_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("teappsxml_tables_gen.go is out of date: run go generate -run -teappsxml in internal/schema")
	}
}
