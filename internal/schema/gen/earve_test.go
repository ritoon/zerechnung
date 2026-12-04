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

// eArveTemplate is a small schema in the style of the Estonian e-invoice:
// no target namespace, a choice between sequences that share an element
// (PaymentInfo), simple types whose restriction has several patterns, one
// of them derived from another with its own pattern, and an extension
// record whose CustomContent holds any element, not checked. %s holds
// extra particles of PaymentInfo.
const eArveTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" elementFormDefault="qualified">
  <xs:element name="E_Invoice">
    <xs:complexType>
      <xs:sequence>
        <xs:element ref="PaymentInfo"/>
        <xs:element name="Extension" type="ExtensionRecord" minOccurs="0" maxOccurs="unbounded"/>
      </xs:sequence>
    </xs:complexType>
  </xs:element>
  <xs:element name="PaymentInfo">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="Currency" type="xs:string"/>
        <xs:choice>
          <xs:sequence>
            <xs:element name="PaymentDescription" type="xs:string"/>
          </xs:sequence>
          <xs:sequence>
            <xs:element name="PaymentRefId" type="ReferenceType"/>
            <xs:element name="PaymentDescription" type="xs:string" minOccurs="0"/>
          </xs:sequence>
        </xs:choice>
        <xs:element name="Payable" type="YesNoType"/>
        %s
      </xs:sequence>
    </xs:complexType>
  </xs:element>
  <xs:complexType name="ExtensionRecord">
    <xs:sequence>
      <xs:element name="InformationContent" type="xs:string"/>
      <xs:element name="CustomContent" minOccurs="0">
        <xs:complexType>
          <xs:sequence>
            <xs:any processContents="skip"/>
          </xs:sequence>
        </xs:complexType>
      </xs:element>
    </xs:sequence>
    <xs:attribute name="extensionId" type="xs:string" use="required"/>
  </xs:complexType>
  <xs:simpleType name="YesNoType">
    <xs:restriction base="xs:NMTOKEN">
      <xs:pattern value="YES"/>
      <xs:pattern value="NO"/>
    </xs:restriction>
  </xs:simpleType>
  <xs:simpleType name="DigitsType">
    <xs:restriction base="xs:string">
      <xs:pattern value="([0-9])*"/>
    </xs:restriction>
  </xs:simpleType>
  <xs:simpleType name="ReferenceType">
    <xs:restriction base="DigitsType">
      <xs:pattern value="1.*"/>
      <xs:pattern value="2.*"/>
      <xs:maxLength value="20"/>
    </xs:restriction>
  </xs:simpleType>
</xs:schema>
`

// eArveFS returns the schema of earveFiles written from eArveTemplate.
func eArveFS(extra string) fstest.MapFS {
	return fstest.MapFS{earveFiles[0].name: &fstest.MapFile{Data: fmt.Appendf(nil, eArveTemplate, extra)}}
}

func TestGenerateEArve(t *testing.T) {
	src, err := compileEArve(eArveFS(""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "earve_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const earveSchemaVersion = "1.2.EN"`,
		`var earveRoots = [...]particle{`,
		// The patterns of a restriction are alternatives; those of the
		// restriction it derives from apply as well.
		`{patterns: []string{"(?:YES)|(?:NO)"}, `,
		`{patterns: []string{"([0-9])*", "(?:1.*)|(?:2.*)"}, minLen: -1, maxLen: 20, `,
		// CustomContent admits one element of any namespace.
		`content: contentAny, min: 1, max: 1, other: 0, anyNS: true}`,
		// PaymentDescription alone, or PaymentRefId and the same particle
		// of PaymentDescription.
		"var earveAlternatives = [...]alternative{\n\t{1, 2, 1, 0x01}, // type of {}PaymentInfo\n\t{1, 1, 2, 0x01}, // type of {}PaymentInfo\n}",
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	again, err := compileEArve(eArveFS(""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedEArve(t *testing.T) {
	anyElement := `<xs:element name="X"><xs:complexType><xs:sequence><xs:any namespace="%s" processContents="%s"/></xs:sequence></xs:complexType></xs:element>`
	for _, tc := range []struct{ name, extra, err string }{
		{"wildcard of any namespace checked", fmt.Sprintf(anyElement, "##any", "lax"), `supported only with processContents="skip"`},
		{"wildcard of the local namespace", fmt.Sprintf(anyElement, "##local", "skip"), `xs:any namespace="##local" is not supported`},
		{"wildcard of another namespace without target", fmt.Sprintf(anyElement, "##other", "skip"), "without target namespace"},
		{"element of two alternatives", `<xs:choice><xs:element name="Currency" type="xs:string"/><xs:element name="B" type="xs:string"/></xs:choice>`, "Currency"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileEArve(eArveFS(tc.extra))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestEArveChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range eArveFS("") {
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateEArve(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
}

// TestUpToDateEArve checks that earve_tables_gen.go matches the schema of
// the directory named by FX_EARVE.
func TestUpToDateEArve(t *testing.T) {
	dir := os.Getenv("FX_EARVE")
	if dir == "" {
		t.Skip("FX_EARVE not set")
	}
	src, err := generateEArve(dir)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "earve_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("earve_tables_gen.go is out of date: run go generate -run -earve in internal/schema")
	}
}
