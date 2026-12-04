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

// onlineSzamlaTemplates are small schemas in the style of those of Online
// Számla, in the order of onlineSzamlaFiles: three namespaces whose imports
// have no schemaLocation, a decimal type with an exclusive lower bound, an
// integer type with totalDigits and a boolean element with a fixed value.
// %[1]s, %[2]s and %[3]s are the namespaces of the data, base and common
// schemas, %[4]s extra particles of the root type (data schema) or extra
// declarations (base schema).
var onlineSzamlaTemplates = [...]string{`<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns="%[1]s" xmlns:base="%[2]s" xmlns:common="%[3]s"
    targetNamespace="%[1]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xs:import namespace="%[3]s"/>
  <xs:import namespace="%[2]s"/>
  <xs:element name="InvoiceData" type="InvoiceDataType"/>
  <xs:complexType name="InvoiceDataType">
    <xs:sequence>
      <xs:element name="invoiceNumber" type="common:SimpleText50NotBlankType"/>
      <xs:element name="supplierTaxNumber" type="base:TaxNumberType"/>
      <xs:element name="exchangeRate" type="ExchangeRateType"/>
      <xs:element name="lineNumber" type="base:LineNumberType"/>
      <xs:element name="vatDomesticReverseCharge" type="xs:boolean" fixed="true" minOccurs="0"/>
      %[4]s
    </xs:sequence>
  </xs:complexType>
  <xs:simpleType name="ExchangeRateType">
    <xs:restriction base="xs:decimal">
      <xs:totalDigits value="14"/>
      <xs:fractionDigits value="6"/>
      <xs:minExclusive value="0"/>
    </xs:restriction>
  </xs:simpleType>
</xs:schema>
`, `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns="%[2]s" xmlns:common="%[3]s"
    targetNamespace="%[2]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xs:import namespace="%[3]s"/>
  <xs:complexType name="TaxNumberType">
    <xs:sequence>
      <xs:element name="taxpayerId" type="common:TaxpayerIdType"/>
      <xs:element name="vatCode" type="common:VatCodeType" minOccurs="0"/>
    </xs:sequence>
  </xs:complexType>
  <xs:simpleType name="LineNumberType">
    <xs:restriction base="xs:nonNegativeInteger">
      <xs:minInclusive value="1"/>
      <xs:totalDigits value="20"/>
    </xs:restriction>
  </xs:simpleType>
  %[4]s
</xs:schema>
`, `<?xml version="1.0" encoding="UTF-8"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns="%[3]s"
    targetNamespace="%[3]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xs:simpleType name="SimpleText50NotBlankType">
    <xs:restriction base="xs:string">
      <xs:maxLength value="50"/>
      <xs:pattern value=".*[^\s].*"/>
    </xs:restriction>
  </xs:simpleType>
  <xs:simpleType name="TaxpayerIdType">
    <xs:restriction base="xs:string">
      <xs:pattern value="[0-9]{8}"/>
    </xs:restriction>
  </xs:simpleType>
  <xs:simpleType name="VatCodeType">
    <xs:restriction base="xs:string">
      <xs:pattern value="[1-5]{1}"/>
    </xs:restriction>
  </xs:simpleType>
</xs:schema>
`}

// onlineSzamlaFS returns the schemas of onlineSzamlaFiles written from
// onlineSzamlaTemplates, with the extra particles data of the root type and
// the extra declarations base of the base schema.
func onlineSzamlaFS(data, base string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for i, f := range onlineSzamlaFiles {
		extra := ""
		switch i {
		case 0:
			extra = data
		case 1:
			extra = base
		}
		fsys[f.name] = &fstest.MapFile{Data: fmt.Appendf(nil, onlineSzamlaTemplates[i],
			onlineSzamlaFiles[0].ns, onlineSzamlaFiles[1].ns, onlineSzamlaFiles[2].ns, extra)}
	}
	return fsys
}

func TestGenerateOnlineSzamla(t *testing.T) {
	src, err := compileOnlineSzamla(onlineSzamlaFS("", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "onlineszamla_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const onlineSzamlaSchemaVersion = "3.0"`,
		`var onlineSzamlaRoots = [...]particle{`,
		// The imports without schemaLocation are resolved by namespace:
		// the types of the base and common schemas are compiled.
		`{name: "base:TaxNumberType", content: contentElements, first: `,
		`{"taxpayerId", 1, `,
		`{name: "common:TaxpayerIdType", content: contentSimple, simple: kString, facets: `,
		// The exclusive lower bound of the exchange rate, and the
		// totalDigits of an integer type.
		`minExcl: "0", fraction: 7, total: 14}`,
		`minIncl: "1", total: 20}`,
		// The fixed boolean: its canonical form, and its value when the
		// element is empty.
		`{enum: []string{"true"}, `,
		`simple: kBoolean, facets: `,
		`def: "true"}`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	again, err := compileOnlineSzamla(onlineSzamlaFS("", ""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedOnlineSzamla(t *testing.T) {
	for _, tc := range []struct{ name, data, base, err string }{
		{"fixed value not a boolean", `<xs:element name="A" type="xs:boolean" fixed="yes"/>`, "", "not a boolean"},
		{"fixed value with a default", `<xs:element name="A" type="xs:boolean" fixed="true" default="true"/>`, "", "without default"},
		{"fixed value of a complex type", `<xs:element name="A" type="base:TaxNumberType" fixed="x"/>`, "", "only supported for a simple type"},
		{"fixed value of an anonymous type", `<xs:element name="A" fixed="x"><xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType></xs:element>`, "", "only supported with a named type"},
		{"fractionDigits on an integer", `<xs:element name="A"><xs:simpleType><xs:restriction base="xs:integer"><xs:fractionDigits value="2"/></xs:restriction></xs:simpleType></xs:element>`, "", "not xs:decimal"},
		{"bad exclusive bound", `<xs:element name="A"><xs:simpleType><xs:restriction base="xs:decimal"><xs:minExclusive value="zero"/></xs:restriction></xs:simpleType></xs:element>`, "", "minExclusive"},
		{"import of an unknown namespace", "", `<xs:import namespace="urn:unknown"/>`, "without schemaLocation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileOnlineSzamla(onlineSzamlaFS(tc.data, tc.base))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestOnlineSzamlaChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range onlineSzamlaFS("", "") {
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateOnlineSzamla(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
	if _, err := generateOnlineSzamla(t.TempDir()); err == nil || !strings.Contains(err.Error(), onlineSzamlaFiles[0].name) {
		t.Errorf("error without the files = %v", err)
	}
}

// TestUpToDateOnlineSzamla checks that onlineszamla_tables_gen.go matches the
// Online Számla schemas of the directory named by FX_ONLINESZAMLA_XSD.
func TestUpToDateOnlineSzamla(t *testing.T) {
	dir := os.Getenv("FX_ONLINESZAMLA_XSD")
	if dir == "" {
		t.Skip("FX_ONLINESZAMLA_XSD not set")
	}
	src, err := generateOnlineSzamla(dir)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "onlineszamla_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("onlineszamla_tables_gen.go is out of date: run go generate -run -onlineszamla in internal/schema")
	}
}
