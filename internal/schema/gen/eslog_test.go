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

// eslogTemplate is a small schema in the style of e-SLOG 2.0: a target
// namespace, a group repeated beyond 254 times, a decimal type that is a
// union of restrictions of xs:token, and the XML signature, imported from a
// schema that is never read. %s holds extra particles of M_INVOIC, %s extra
// simple types.
const eslogTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns="urn:eslog:2.00" xmlns:xsd="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:eslog:2.00"
    elementFormDefault="qualified" xmlns:ds="http://www.w3.org/2000/09/xmldsig#">
  <xsd:import namespace="http://www.w3.org/2000/09/xmldsig#" schemaLocation="xmldsig-core-schema.xsd"/>
  <xsd:element name="Invoice">
    <xsd:complexType>
      <xsd:sequence>
        <xsd:element ref="M_INVOIC"/>
        <xsd:element ref="ds:Signature" minOccurs="0"/>
      </xsd:sequence>
    </xsd:complexType>
  </xsd:element>
  <xsd:element name="M_INVOIC">
    <xsd:complexType>
      <xsd:sequence>
        <xsd:element ref="G_SG26" minOccurs="0" maxOccurs="9999999"/>
        %s
      </xsd:sequence>
      <xsd:attribute name="Id" type="xsd:string" use="optional" fixed="data"/>
    </xsd:complexType>
  </xsd:element>
  <xsd:element name="G_SG26">
    <xsd:complexType>
      <xsd:sequence>
        <xsd:element ref="D_5402"/>
      </xsd:sequence>
    </xsd:complexType>
  </xsd:element>
  <xsd:element name="D_5402" type="decimal1..12"/>
  <xsd:simpleType name="decimal1..12">
    <xsd:union>
      <xsd:simpleType>
        <xsd:restriction base="xsd:token">
          <xsd:pattern value="\d{1,12}"/>
          <xsd:maxLength value="12"/>
        </xsd:restriction>
      </xsd:simpleType>
      <xsd:simpleType>
        <xsd:restriction base="xsd:token">
          <xsd:pattern value="\d+[.,]\d+"/>
          <xsd:maxLength value="13"/>
        </xsd:restriction>
      </xsd:simpleType>
    </xsd:union>
  </xsd:simpleType>
  %s
</xsd:schema>
`

// eslogFS returns the schema of eslogFiles written from eslogTemplate.
func eslogFS(particles, types string) fstest.MapFS {
	return fstest.MapFS{eslogFiles[0].name: &fstest.MapFile{Data: fmt.Appendf(nil, eslogTemplate, particles, types)}}
}

func TestGenerateESLOG(t *testing.T) {
	src, err := compileESLOG(eslogFS("", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "eslog_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const eslogSchemaVersion = "2.0"`,
		`var eslogRoots = [...]particle{`,
		// The members of the union come before it, which lists them.
		`{patterns: []string{"\\d{1,12}"}, minLen: -1, maxLen: 12, `,
		`{patterns: []string{"\\d+[.,]\\d+"}, minLen: -1, maxLen: 13, `,
		`union: []uint16{`,
		// G_SG26 may repeat 9999999 times.
		`{"G_SG26", 2, 2, 0, 9999999}`,
		// The signature is an element of the xmldsig namespace whose
		// content is not checked.
		`{"Signature", 1, 0, 0, 1}`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	again, err := compileESLOG(eslogFS("", ""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedESLOG(t *testing.T) {
	union := `<xsd:element name="X" type="U"/><xsd:simpleType name="U"><xsd:union %s>%s</xsd:union></xsd:simpleType>`
	token := `<xsd:simpleType><xsd:restriction base="xsd:token"><xsd:pattern value="\d+"/></xsd:restriction></xsd:simpleType>`
	for _, tc := range []struct{ name, particles, types, err string }{
		{"union of named types", `<xsd:element ref="X"/>`, fmt.Sprintf(union, `memberTypes="xsd:token"`, ""), "memberTypes is not supported"},
		{"union without member", `<xsd:element ref="X"/>`, fmt.Sprintf(union, "", ""), "without member type"},
		{"union of a decimal", `<xsd:element ref="X"/>`,
			fmt.Sprintf(union, "", `<xsd:simpleType><xsd:restriction base="xsd:decimal"/></xsd:simpleType>`), "only restrictions of a string type"},
		{"union of a list", `<xsd:element ref="X"/>`, fmt.Sprintf(union, "", `<xsd:list itemType="xsd:token"/>`), "unsupported xs:list in xs:union"},
		{"restriction of a union", `<xsd:element ref="X"/><xsd:element ref="Y"/>`,
			fmt.Sprintf(union, "", token) + `<xsd:element name="Y"><xsd:simpleType><xsd:restriction base="U"><xsd:maxLength value="3"/></xsd:restriction></xsd:simpleType></xsd:element>`,
			"restriction of the union eslog:U is not supported"},
		{"maxOccurs 255", `<xsd:element ref="D_5402" maxOccurs="255"/>`, "", `unsupported maxOccurs "255"`},
		{"maxOccurs beyond 32 bits", `<xsd:element ref="D_5402" maxOccurs="99999999999"/>`, "", `unsupported maxOccurs "99999999999"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileESLOG(eslogFS(tc.particles, tc.types))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestESLOGChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range eslogFS("", "") {
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateESLOG(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
}

// TestUpToDateESLOG checks that eslog_tables_gen.go matches the schema of
// the archive named by FX_ESLOG.
func TestUpToDateESLOG(t *testing.T) {
	zip := os.Getenv("FX_ESLOG")
	if zip == "" {
		t.Skip("FX_ESLOG not set")
	}
	src, err := generateESLOG(zip)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "eslog_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("eslog_tables_gen.go is out of date: run go generate -run -eslog in internal/schema")
	}
}
