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

// finvoiceTemplate is a small schema in the style of the Finvoice ones: no
// target namespace, a choice between a named model group and a repeated
// element (InvoiceRow), a wildcard of any namespace, a simple content
// restriction with a length facet and a pattern with the name escape \c.
// %[1]s holds extra particles of the group, %[2]s extra content of the
// root.
const finvoiceTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" elementFormDefault="qualified">
  <xs:element name="Finvoice">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="Code" type="CodeType"/>
        <xs:element name="InvoiceRow" type="InvoiceRowType" maxOccurs="unbounded"/>
        <xs:element name="ExternalSpecificationDetails" type="ExternalType" minOccurs="0"/>
        %[2]s
      </xs:sequence>
      <xs:attribute name="Version" type="xs:string" use="required"/>
    </xs:complexType>
  </xs:element>
  <xs:group name="InvoiceRowGroup">
    <xs:sequence>
      <xs:element name="ArticleName" type="xs:string" minOccurs="0"/>
      <xs:element name="InvoicedQuantity" type="QuantityType" minOccurs="0"/>
      %[1]s
    </xs:sequence>
  </xs:group>
  <xs:complexType name="InvoiceRowType">
    <xs:choice>
      <xs:group ref="InvoiceRowGroup"/>
      <xs:sequence>
        <xs:element name="SubInvoiceRow" type="xs:string" maxOccurs="unbounded"/>
      </xs:sequence>
    </xs:choice>
  </xs:complexType>
  <xs:complexType name="ExternalType">
    <xs:sequence>
      <xs:any namespace="##any" processContents="lax"/>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="BaseQuantityType">
    <xs:simpleContent>
      <xs:extension base="xs:string">
        <xs:attribute name="QuantityUnitCode" type="xs:string"/>
      </xs:extension>
    </xs:simpleContent>
  </xs:complexType>
  <xs:complexType name="QuantityType">
    <xs:simpleContent>
      <xs:restriction base="BaseQuantityType">
        <xs:minLength value="1"/>
        <xs:maxLength value="14"/>
      </xs:restriction>
    </xs:simpleContent>
  </xs:complexType>
  <xs:simpleType name="CodeType">
    <xs:restriction base="xs:token">
      <xs:pattern value="\i\c*"/>
    </xs:restriction>
  </xs:simpleType>
</xs:schema>
`

// finvoiceFS returns a schema of version 3.0 written from finvoiceTemplate.
func finvoiceFS(group, root string) fstest.MapFS {
	return fstest.MapFS{finvoiceFiles["3.0"].file: &fstest.MapFile{Data: fmt.Appendf(nil, finvoiceTemplate, group, root)}}
}

func TestGenerateFinvoice(t *testing.T) {
	src, err := compileFinvoice("3.0", finvoiceFS("", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "finvoice_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const finvoiceSchemaVersion = "3.0"`,
		`var finvoiceRoots = [...]particle{`,
		// The choice of InvoiceRow is a sequence of the elements of both
		// alternatives, all optional, with the alternatives recorded: the
		// two elements of the group, then SubInvoiceRow.
		`{"ArticleName", 0, 1, 0, 1},`,
		`{"InvoicedQuantity", 0, 5, 0, 1},`,
		`{"SubInvoiceRow", 0, 1, 0, unbounded},`,
		`var finvoiceAlternatives = [...]alternative{`,
		`{1, 0, 2, 0x00},`,
		`{1, 2, 1, 0x01},`,
		// The wildcard of any namespace is content that is not checked.
		`{name: "{}ExternalType", content: contentSkip}`,
		// The restriction keeps the attribute of its base and adds the
		// length facets.
		`{"QuantityUnitCode", kString, 0, false},`,
		`minLen: 1, maxLen: 14`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	// The name escapes are rewritten as character classes that package
	// regexp compiles.
	if !bytes.Contains(src, []byte(`{patterns: []string{"[:A-Z_a-z`)) || bytes.Contains(src, []byte(`\\i`)) {
		t.Errorf("pattern \\i\\c* not rewritten\n%s", src)
	}
	again, err := compileFinvoice("3.0", finvoiceFS("", ""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedFinvoice(t *testing.T) {
	for _, tc := range []struct{ name, group, root, err string }{
		{"required element after the eighth of an alternative",
			`<xs:element name="A1" type="xs:string" minOccurs="0"/><xs:element name="A2" type="xs:string" minOccurs="0"/>` +
				`<xs:element name="A3" type="xs:string" minOccurs="0"/><xs:element name="A4" type="xs:string" minOccurs="0"/>` +
				`<xs:element name="A5" type="xs:string" minOccurs="0"/><xs:element name="A6" type="xs:string" minOccurs="0"/>` +
				`<xs:element name="A7" type="xs:string"/>`, "", "required"},
		{"group holding a choice", `<xs:choice><xs:element name="A" type="xs:string"/><xs:element name="B" type="xs:string"/></xs:choice>`, "", "in a sequence of a nested xs:choice"},
		{"wildcard beside elements", "", `<xs:any namespace="##any"/>`, "only supported alone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileFinvoice("3.0", finvoiceFS(tc.group, tc.root))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestFinvoiceChecksum(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Finvoice3.0.xsd")
	if err := os.WriteFile(p, finvoiceFS("", "")["Finvoice3.0.xsd"].Data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := generateFinvoice("3.0", p); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
	if _, err := generateFinvoice("1.3", p); err == nil || !strings.Contains(err.Error(), "unknown version") {
		t.Errorf("error = %v", err)
	}
}

// TestUpToDateFinvoice checks that finvoice_tables_gen.go and
// finvoice201_tables_gen.go match the Finvoice schemas of the directory
// named by FX_FINVOICE.
func TestUpToDateFinvoice(t *testing.T) {
	dir := os.Getenv("FX_FINVOICE")
	if dir == "" {
		t.Skip("FX_FINVOICE not set")
	}
	for _, v := range []string{"3.0", "2.01"} {
		f := finvoiceFiles[v]
		src, err := generateFinvoice(v, filepath.Join(dir, f.file))
		if err != nil {
			t.Fatal(err)
		}
		cur, err := os.ReadFile(filepath.Join("..", f.prefix+"_tables_gen.go"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(src, cur) {
			t.Errorf("%s_tables_gen.go is out of date: run go generate -run -finvoice in internal/schema", f.prefix)
		}
	}
}
