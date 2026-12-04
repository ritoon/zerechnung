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

// ksefTemplates are small schemas in the style of those of FA(3) and
// FA_RR(1), in the order of ksefFiles: the main schema of FA(3) imports the
// domain types by their absolute location, which include the elementary
// types, which include the country codes; the main schema of FA_RR(1)
// imports them too, and declares a type of the same name as one of FA(3). The root type has groups that nest (an optional sequence
// with required elements, a choice of a sequence and of elements in a named
// type, a repeated sequence of optional elements), a dateTime with bounds,
// an element repeated up to 1000 times, a union of patterns and xs:byte
// enumerations. %[1]s and %[2]s are the namespaces of the invoice FA(3) and
// of the domain types, %[3]s the absolute location of the domain types,
// %[4]s extra particles of the root type (main schema of FA(3)) or extra
// declarations (elementary types), %[5]s the namespace of the invoice
// FA_RR(1).
var ksefTemplates = [...]string{`<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:etd="%[2]s" xmlns:tns="%[1]s"
    targetNamespace="%[1]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xsd:import namespace="%[2]s" schemaLocation="%[3]s"/>
  <xsd:element name="Faktura">
    <xsd:complexType>
      <xsd:sequence>
        <xsd:element name="DataWytworzeniaFa">
          <xsd:simpleType>
            <xsd:restriction base="xsd:dateTime">
              <xsd:minInclusive value="2025-09-01T00:00:00Z"/>
              <xsd:maxInclusive value="2050-01-01T23:59:59Z"/>
              <xsd:whiteSpace value="collapse"/>
            </xsd:restriction>
          </xsd:simpleType>
        </xsd:element>
        <xsd:element name="Podmiot2" type="tns:TPodmiot2"/>
        <xsd:element name="DaneKontaktowe" minOccurs="0" maxOccurs="3">
          <xsd:complexType>
            <xsd:sequence>
              <xsd:element name="Email" type="etd:TAdresEmail" minOccurs="0"/>
              <xsd:element name="Telefon" type="xsd:string" minOccurs="0"/>
            </xsd:sequence>
          </xsd:complexType>
        </xsd:element>
        <xsd:element name="WZ" type="xsd:string" minOccurs="0" maxOccurs="1000"/>
        <xsd:sequence minOccurs="0">
          <xsd:element name="P_13_1" type="xsd:decimal"/>
          <xsd:element name="P_14_1" type="xsd:decimal"/>
          <xsd:element name="P_14_1W" type="xsd:decimal" minOccurs="0"/>
        </xsd:sequence>
        <xsd:element name="REGON" type="etd:TNrREGON" minOccurs="0"/>
        <xsd:element name="P_16" type="etd:TWybor1_2"/>
        %[4]s
      </xsd:sequence>
    </xsd:complexType>
  </xsd:element>
  <xsd:complexType name="TPodmiot2">
    <xsd:sequence>
      <xsd:choice>
        <xsd:element name="NIP" type="etd:TNrNIP"/>
        <xsd:sequence>
          <xsd:element name="KodUE" type="etd:TKodKraju"/>
          <xsd:element name="NrVatUE" type="xsd:string"/>
        </xsd:sequence>
        <xsd:element name="BrakID" type="etd:TWybor1"/>
      </xsd:choice>
      <xsd:element name="Nazwa" type="xsd:string" minOccurs="0"/>
    </xsd:sequence>
  </xsd:complexType>
</xsd:schema>
`, `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:etd="%[2]s"
    targetNamespace="%[2]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xsd:include schemaLocation="ElementarneTypyDanych_v10-0E.xsd"/>
  <xsd:simpleType name="TNrNIP">
    <xsd:restriction base="xsd:token">
      <xsd:pattern value="[1-9]((\d[1-9])|([1-9]\d))\d{7}"/>
    </xsd:restriction>
  </xsd:simpleType>
</xsd:schema>
`, `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:etd="%[2]s"
    targetNamespace="%[2]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xsd:include schemaLocation="KodyKrajow_v10-0E.xsd"/>
  <xsd:simpleType name="TNrREGON">
    <xsd:union>
      <xsd:simpleType><xsd:restriction base="xsd:token"><xsd:pattern value="\d{9}"/></xsd:restriction></xsd:simpleType>
      <xsd:simpleType><xsd:restriction base="xsd:token"><xsd:pattern value="\d{14}"/></xsd:restriction></xsd:simpleType>
    </xsd:union>
  </xsd:simpleType>
  <xsd:simpleType name="TWybor1">
    <xsd:restriction base="xsd:byte"><xsd:enumeration value="1"/></xsd:restriction>
  </xsd:simpleType>
  <xsd:simpleType name="TWybor1_2">
    <xsd:restriction base="xsd:byte"><xsd:enumeration value="1"/><xsd:enumeration value="2"/></xsd:restriction>
  </xsd:simpleType>
  <xsd:simpleType name="TAdresEmail">
    <xsd:restriction base="xsd:string"><xsd:pattern value="(.)+@(.)+"/></xsd:restriction>
  </xsd:simpleType>
  %[4]s
</xsd:schema>
`, `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:etd="%[2]s"
    targetNamespace="%[2]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xsd:simpleType name="TKodKraju">
    <xsd:restriction base="xsd:normalizedString"><xsd:enumeration value="PL"/><xsd:enumeration value="DE"/></xsd:restriction>
  </xsd:simpleType>
</xsd:schema>
`, `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:etd="%[2]s" xmlns:tns="%[5]s"
    targetNamespace="%[5]s" elementFormDefault="qualified" attributeFormDefault="unqualified">
  <xsd:import namespace="%[2]s" schemaLocation="%[3]s"/>
  <xsd:element name="Faktura">
    <xsd:complexType>
      <xsd:sequence>
        <xsd:element name="Podmiot2" type="tns:TPodmiot2"/>
        <xsd:element name="P_9" type="tns:TStawkaPodatku" maxOccurs="unbounded"/>
      </xsd:sequence>
    </xsd:complexType>
  </xsd:element>
  <xsd:complexType name="TPodmiot2">
    <xsd:sequence>
      <xsd:element name="NIP" type="etd:TNrNIP"/>
      <xsd:element name="StatusInfoPodatnika" type="etd:TWybor1_2" minOccurs="0"/>
    </xsd:sequence>
  </xsd:complexType>
  <xsd:simpleType name="TStawkaPodatku">
    <xsd:restriction base="xsd:decimal"><xsd:enumeration value="6.5"/><xsd:enumeration value="7"/></xsd:restriction>
  </xsd:simpleType>
</xsd:schema>
`}

// ksefFS returns the schemas of ksefFiles written from ksefTemplates, with
// the extra particles root of the root type and the extra declarations
// types of the elementary types.
func ksefFS(root, types string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for i, f := range ksefFiles {
		extra := ""
		switch i {
		case 0:
			extra = root
		case 2:
			extra = types
		}
		fsys[f.name] = &fstest.MapFile{Data: fmt.Appendf(nil, ksefTemplates[i], nsKSeFFA3, nsKSeFTypes, ksefFiles[1].loc, extra, nsKSeFRR)}
	}
	return fsys
}

func TestGenerateKSeF(t *testing.T) {
	src, err := compileKSeF(ksefFS("", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "ksef_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const ksefSchemaVersion = "FA(3)"`,
		`var ksefRoots = [...]particle{`,
		`{"Faktura", 1, `,
		// The root of FA_RR(1) in its namespace, with its own types, one of
		// the same name as a type of FA(3), and the domain types they share.
		`{"Faktura", 2, `,
		`{name: "farr:TPodmiot2", content: contentElements, `,
		`{name: "farr:TStawkaPodatku", content: contentSimple, simple: kDecimal, facets: `,
		`{enum: []string{"6.5", "7"}, `,
		`{"StatusInfoPodatnika", 2, `,
		`{"P_9", 2, 8, 1, unbounded},`,
		// The import by absolute location is resolved by the catalog: the
		// types of the included schemas are compiled.
		`{name: "etd:TNrNIP", content: contentSimple, simple: kString, facets: `,
		`{name: "etd:TKodKraju", content: contentSimple, simple: kString, facets: `,
		// The bounds of a dateTime, of xs:byte, the union of two patterns
		// and an element repeated up to 1000 times.
		`minIncl: "2025-09-01T00:00:00Z", maxIncl: "2050-01-01T23:59:59Z"}`,
		`{enum: []string{"1", "2"}, minLen: -1, maxLen: -1, collapse: false, minIncl: "-128", maxIncl: "127"}`,
		`{patterns: []string{"(?:\\d{9})|(?:\\d{14})"}`,
		`{"WZ", 1, `,
		`, 0, 1000}, `,
		// The groups of the root type: the root model lists its groups only
		// (the optional sequence), whose elements are optional in the
		// flattened sequence but required in the group.
		`{name: "type of fa3:Faktura", content: contentElements, first: 9, n: 9, model: 4}`,
		`{choice: false, optional: false, first: 6, n: 1}, // 3 type of fa3:Faktura`,
		`{choice: false, optional: true, first: 7, n: 3},  // 4 type of fa3:Faktura`,
		`{group: true, index: 4},`,
		`{index: 4, required: true},  // P_13_1`,
		`{index: 6, required: false}, // P_14_1W`,
		`{"P_13_1", 1, `,
		// TPodmiot2: a choice of an element, a sequence and an element.
		`{name: "fa3:TPodmiot2", content: contentElements, first: 0, n: 5, model: 1}`,
		`{choice: true, optional: false, first: 1, n: 3},  // 1 fa3:TPodmiot2`,
		`{choice: false, optional: false, first: 4, n: 2}, // 2 fa3:TPodmiot2`,
		`{index: 1, required: true}, // KodUE`,
		`var ksefModels = [...]model{`,
		`var ksefModelItems = [...]modelItem{`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	again, err := compileKSeF(ksefFS("", ""))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUnsupportedKSeF(t *testing.T) {
	const (
		elemA = `<xsd:element name="A" type="xsd:string"/>`
		elemB = `<xsd:element name="B" type="xsd:string"/>`
	)
	member := func(base, facets string) string {
		return `<xsd:simpleType><xsd:restriction base="xsd:` + base + `">` + facets + `</xsd:restriction></xsd:simpleType>`
	}
	union := func(attrs, members string) string {
		return `<xsd:simpleType name="TBad"><xsd:union` + attrs + `>` + members + `</xsd:union></xsd:simpleType>`
	}
	const useBad = `<xsd:element name="Bad" type="etd:TBad" minOccurs="0"/>`
	for _, tc := range []struct{ name, root, types, err string }{
		{"repeated nested sequence", `<xsd:sequence minOccurs="0" maxOccurs="2">` + elemA + `</xsd:sequence>`, "", "repeated xs:sequence"},
		{"repeated nested choice", `<xsd:choice maxOccurs="unbounded">` + elemA + elemB + `</xsd:choice>`, "", "repeated xs:choice"},
		{"minOccurs above 1 in an optional group", `<xsd:sequence minOccurs="0"><xsd:element name="A" type="xsd:string" minOccurs="2" maxOccurs="3"/></xsd:sequence>`, "", "minOccurs 2 inside"},
		{"name used twice", `<xsd:choice minOccurs="0"><xsd:element name="P_16" type="xsd:string"/>` + elemB + `</xsd:choice>`, "", "P_16 used twice"},
		{"empty nested group", `<xsd:sequence minOccurs="0"/>`, "", "empty xs:sequence"},
		{"wildcard in a nested group", `<xsd:sequence minOccurs="0"><xsd:any/></xsd:sequence>`, "", "xs:any in a content model whose groups nest"},
		{"union member with other facets", useBad, union("", member("token", `<xsd:pattern value="\d"/><xsd:maxLength value="3"/>`)+member("token", `<xsd:pattern value="a"/>`)), "other facets than a single pattern"},
		{"union members of different kinds", useBad, union("", member("token", `<xsd:pattern value="\d"/>`)+member("decimal", `<xsd:pattern value="1"/>`)), "different kinds"},
		{"union of named members", useBad, union(` memberTypes="xsd:string xsd:token"`, ""), "only anonymous member types"},
		{"union of one member", useBad, union("", member("token", `<xsd:pattern value="\d"/>`)), "fewer than two"},
		{"bad dateTime bound", `<xsd:element name="D"><xsd:simpleType><xsd:restriction base="xsd:dateTime"><xsd:minInclusive value="2025-09-01"/></xsd:restriction></xsd:simpleType></xsd:element>`, "", "not a kDateTime value"},
		{"extension of a type whose groups nest", `<xsd:element name="E"><xsd:complexType><xsd:complexContent><xsd:extension base="tns:TPodmiot2"><xsd:sequence>` + elemA + `</xsd:sequence></xsd:extension></xsd:complexContent></xsd:complexType></xsd:element>`, "", "whose content is not a sequence of elements"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileKSeF(ksefFS(tc.root, tc.types))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want one mentioning %q", err, tc.err)
			}
		})
	}
}

func TestKSeFChecksum(t *testing.T) {
	dir := t.TempDir()
	for name, f := range ksefFS("", "") {
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generateKSeF(dir); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
	if _, err := generateKSeF(t.TempDir()); err == nil || !strings.Contains(err.Error(), ksefFiles[0].name) {
		t.Errorf("error without the files = %v", err)
	}
}

// TestUpToDateKSeF checks that ksef_tables_gen.go matches the schemas of
// FA(3) and FA_RR(1) of the directory named by FX_KSEF_XSD.
func TestUpToDateKSeF(t *testing.T) {
	dir := os.Getenv("FX_KSEF_XSD")
	if dir == "" {
		t.Skip("FX_KSEF_XSD not set")
	}
	src, err := generateKSeF(dir)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "ksef_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("ksef_tables_gen.go is out of date: run go generate -run -ksef in internal/schema")
	}
}
