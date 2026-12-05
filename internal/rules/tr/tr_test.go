package tr

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// check returns the findings of the UBL-TR schematron on the document doc,
// a UBL-TR invoice or a variant of one.
func check(t testing.TB, doc []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	Check(&rules.Checker{Report: r}, root)
	return r
}

func TestCompile(t *testing.T) {
	for name, compiled := range map[string]func() (any, error){
		"efatura":  func() (any, error) { return efatura() },
		"earchive": func() (any, error) { return earchive() },
	} {
		if _, err := compiled(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestBases checks that the base documents of the mutation cases, which
// the stylesheet of the schematron run by Saxon-HE accepts, get no
// finding.
func TestBases(t *testing.T) {
	for _, b := range bases {
		if r := check(t, []byte(baseDoc(t, b.name))); len(r.Findings) > 0 {
			t.Errorf("%s: %v", b.name, r.Findings)
		}
	}
}

// examples are the findings, rule and path, of the stylesheet of the
// schematron run by Saxon-HE (see mutations_test.go) on the examples of
// invoices of the UBL-TR package of the GİB, by name: the package reports
// the same, in the same order. The names of the archive are encoded in
// code page 857 (ı is 0x8D, ş 0x9F).
var examples = map[string][]string{
	"HASTANE.xml": {
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[1]/cbc:InvoicedQuantity",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[2]/cbc:InvoicedQuantity",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[3]/cbc:InvoicedQuantity",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[4]/cbc:InvoicedQuantity",
	},
	"IHRACAT.xml": {
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
	},
	"ISTISNA-1.xml": {
		"CurrencyCodeCheck /Invoice",
		"PartyIdentificationTCKNVKNCheck /Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification",
		"PartyIdentificationPartyNamePersonCheck /Invoice/cac:AccountingCustomerParty/cac:Party",
		"PartyIdentificationSchemeIDCheck /Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[1]/cbc:InvoicedQuantity",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[2]/cbc:InvoicedQuantity",
	},
	"ISTISNA-2.xml": {
		"CurrencyCodeCheck /Invoice",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[1]/cbc:InvoicedQuantity",
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine[2]/cbc:InvoicedQuantity",
	},
	"IadeFaturasiOrnegi.xml": {
		"InvoiceTypeCodeCheck /Invoice",
		"IADEInvioceCheck /Invoice",
	},
	"OTV.xml": {
		"PartyIdentificationTCKNVKNCheck /Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification",
	},
	"OZELMATRAH.xml": {
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine/cbc:InvoicedQuantity",
	},
	"TEVKIFAT.xml": {
		"InvoicedQuantityCheck /Invoice/cac:InvoiceLine/cbc:InvoicedQuantity",
	},
	"TemelFaturaOrnegi.xml": {
		"InvoiceIDCheck /Invoice",
		"PartyIdentificationTCKNVKNCheck /Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification[1]",
	},
	"TicariFaturaOrnegi.xml": nil,
	"YOLCUBERABER.xml": {
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
		"XadesSignatureCheckForInvoice /Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature",
	},
	"HKS-Ornek1.xml":                    nil,
	"HKS-Ornek2.xml":                    nil,
	"SARJ.xml":                          nil,
	"SARJANLIK.xml":                     nil,
	"YTB_Iade_EArs\x8dv.xml":            nil,
	"YTB_Iade_Efatura.xml":              nil,
	"YTB_Iade_Ist\x8dsna_EArs\x8dv.xml": nil,
	"YTB_Iade_Ist\x8dsna_Efatura.xml":   nil,
	"YTB_Istisna_EArs\x8dv.xml":         nil,
	"YTB_Istisna_Efatura.xml":           nil,
	"YTB_Sat\x8ds_EAr\x9fiv.xml":        nil,
	"YTB_Sat\x8ds_Efatura.xml":          nil,
	"YTB_Tevk\x8dfat_EAr\x9fiv.xml":     nil,
	"YTB_Tevk\x8dfat_Efatura.xml":       nil,
	"YTB_Tevk\x8dfatIade_EAr\x9fiv.xml": nil,
	"YTB_Tevk\x8dfatIade_Efatura.xml":   nil,
	"IDIS_Fatura.xml":                   nil,
}

// TestExamples checks the findings on the 28 examples of invoices of the
// UBL-TR package of the GİB (FX_UBLTR, conformance/fetch.sh), six of which
// are e-Arşiv invoices, against those of the reference.
func TestExamples(t *testing.T) {
	name := os.Getenv("FX_UBLTR")
	if name == "" {
		t.Skip("FX_UBLTR not set (conformance/fetch.sh)")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	seen := map[string]bool{}
	for _, f := range zr.File {
		if path.Dir(f.Name) != "UBLTR_1.2.1_Paketi/xml" || path.Ext(f.Name) != ".xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		root, err := xmltree.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if root.Name != "Invoice" {
			continue
		}
		base := path.Base(f.Name)
		want, ok := examples[base]
		if !ok {
			t.Errorf("%q: not in examples", base)
			continue
		}
		seen[base] = true
		var got []string
		for _, x := range check(t, data).Findings {
			got = append(got, x.Rule+" "+x.Path)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q:\n got  %q\n want %q", base, got, want)
		}
	}
	for name := range examples {
		if !seen[name] {
			t.Errorf("%q: not in the archive", name)
		}
	}
}

// exampleEdits are edits of YTB_Istisna_Efatura.xml, an example of the GİB
// of an exempt invoice of the investment incentive (scenario YATIRIMTESVIK,
// type ISTISNA) whose line is a machine (expenditure type 01) exempt under
// code 308, each with the findings of the stylesheet of the schematron run
// by Saxon-HE (see mutations_test.go) on the edited example. They raise
// rules that no mutation of the base documents reaches, none of them being
// an invoice of the investment incentive.
var exampleEdits = []struct {
	old, new string
	want     []string
}{
	// The machine has no serial numbers.
	{"<cac:ItemInstance>\n\t\t\t\t<cbc:ProductTraceID>74563</cbc:ProductTraceID> <!-- Makine Teçhizat sıra no yazılacak alan -->\n\t\t\t\t<cbc:SerialID>412578</cbc:SerialID> <!-- Makine ID yazılacak alan -->\n\t\t\t</cac:ItemInstance>", "",
		[]string{"YatirimTesvikItemInstanceCheck /Invoice/cac:InvoiceLine"}},
	// The machine is exempt under code 339, that of the expenditure type 02.
	{"<cbc:TaxExemptionReasonCode>308</cbc:TaxExemptionReasonCode>\n\t\t\t\t<cbc:TaxExemptionReason>13/d", "<cbc:TaxExemptionReasonCode>339</cbc:TaxExemptionReasonCode>\n\t\t\t\t<cbc:TaxExemptionReason>13/d",
		[]string{"YatirimTesvikTaxExemptionReasonCode308Check /Invoice/cac:InvoiceLine"}},
	// The line exempt under code 308 is of expenditure type 02.
	{"<cbc:ItemClassificationCode>01</cbc:ItemClassificationCode>", "<cbc:ItemClassificationCode>02</cbc:ItemClassificationCode>",
		[]string{"YatirimTesvikTaxExemptionReasonCode339Check /Invoice/cac:InvoiceLine"}},
}

// TestExampleEdits checks the findings on the edits of an example of the
// GİB (FX_UBLTR) against those of the reference.
func TestExampleEdits(t *testing.T) {
	name := os.Getenv("FX_UBLTR")
	if name == "" {
		t.Skip("FX_UBLTR not set (conformance/fetch.sh)")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	f, err := zr.Open("UBLTR_1.2.1_Paketi/xml/YTB_Istisna_Efatura.xml")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, e := range exampleEdits {
		if strings.Count(doc, e.old) != 1 {
			t.Errorf("%q: not found once", e.old)
			continue
		}
		var got []string
		for _, x := range check(t, []byte(strings.Replace(doc, e.old, e.new, 1))).Findings {
			got = append(got, x.Rule+" "+x.Path)
		}
		if !slices.Equal(got, e.want) {
			t.Errorf("%q → %q:\n got  %q\n want %q", e.old, e.new, got, e.want)
		}
	}
}

// TestEarchive checks that the parameter type of the schematron is set to
// earchive for an invoice whose scenario, white space trimmed, is
// EARSIVFATURA, which the e-Fatura system refuses: the scenario must then
// be EARSIVFATURA exactly, and the types of the charging invoices (SARJ,
// SARJANLIK) are not reserved to the scenario ENERJI (InvoiceTypeCodeCheck),
// though the rules of the charging invoices apply. Any other scenario
// is checked as the e-Fatura system checks it. The variants of the
// commercial invoice are among those of the mutation cases, whose
// findings are those of the reference (TestParity).
func TestEarchive(t *testing.T) {
	ticari := baseDoc(t, "ticari")
	for _, c := range []struct {
		profile, typ string
		want         []string
	}{
		{"EARSIVFATURA", "SATIS", nil},
		{" EARSIVFATURA ", "SATIS", []string{"ProfileIDCheck"}},
		{"EARSIV", "SATIS", []string{"ProfileIDCheck"}},
		{"TICARIFATURA", "SARJ", []string{"EnerjiESURaporIDCheck", "EnerjiInvoicePeriodCheck", "EnerjiPartyIdentificationPlakaCheck", "InvoiceTypeCodeCheck"}},
		{"EARSIVFATURA", "SARJ", []string{"EnerjiESURaporIDCheck", "EnerjiInvoicePeriodCheck", "EnerjiPartyIdentificationPlakaCheck"}},
	} {
		doc := strings.Replace(ticari, "<cbc:ProfileID>TICARIFATURA<", "<cbc:ProfileID>"+c.profile+"<", 1)
		doc = strings.Replace(doc, "<cbc:InvoiceTypeCode>SATIS<", "<cbc:InvoiceTypeCode>"+c.typ+"<", 1)
		if got := findings(t, doc); !slices.Equal(got, c.want) {
			t.Errorf("%q, %s: %v, want %v", c.profile, c.typ, got, c.want)
		}
	}
}

// TestCatalog checks the catalog: one entry per identifier, every one an
// error with a description, and every assertion that the rules kept reach.
func TestCatalog(t *testing.T) {
	cat := Catalog()
	seen := map[string]bool{}
	for _, r := range cat {
		if seen[r.ID] {
			t.Errorf("%s listed twice", r.ID)
		}
		seen[r.ID] = true
		if r.Severity != rules.Error || r.Description == "" {
			t.Errorf("%s: severity %v, description %q", r.ID, r.Severity, r.Description)
		}
	}
	reached := map[string]bool{}
	for _, p := range invoiceSchema.patterns {
		for _, r := range p.Rules {
			for _, a := range expand(r).Asserts {
				reached[a.ID] = true
			}
		}
	}
	for id := range reached {
		if !seen[id] {
			t.Errorf("%s reached but not listed", id)
		}
	}
	for id := range seen {
		if !reached[id] {
			t.Errorf("%s listed but not reached", id)
		}
	}
	all := 0
	for _, body := range abstractRules {
		for _, p := range body {
			if p.Assert != nil {
				all++
			}
		}
	}
	if all != assertionCount {
		t.Errorf("%d assertions in the tables, the files have %d", all, assertionCount)
	}
	if len(cat) != 75 {
		t.Errorf("%d rules, want 75", len(cat))
	}
}
