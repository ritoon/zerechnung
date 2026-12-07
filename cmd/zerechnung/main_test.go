package main

import (
	"archive/zip"
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/internal/sigtest"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/isdoc"
	"github.com/ritoon/zerechnung/ubltr"
)

// mutated writes to a temporary file the invoice name with old replaced by
// new, and returns its path.
func mutated(t *testing.T, name, old, new string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(old)) {
		t.Fatalf("%s: %q not found", name, old)
	}
	path := filepath.Join(t.TempDir(), filepath.Base(name))
	if err := os.WriteFile(path, bytes.ReplaceAll(b, []byte(old), []byte(new)), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runValidate runs zerechnung validate -json with args and returns the exit
// code and the rules of the findings.
func runValidate(t *testing.T, args ...string) (int, map[string]bool) {
	t.Helper()
	var out bytes.Buffer
	code, err := validateCmd(append([]string{"-json"}, args...), &out)
	if err != nil {
		t.Fatalf("validate %s: %v", strings.Join(args, " "), err)
	}
	var report struct {
		Findings []struct{ Rule string }
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("validate %s: %v\n%s", strings.Join(args, " "), err, out.Bytes())
	}
	rules := map[string]bool{}
	for _, f := range report.Findings {
		rules[f.Rule] = true
	}
	return code, rules
}

// TestValidateDeclaredRules checks that the rule options of validate do not
// drop the rules an invoice declares in BT-24: BR-DE for XRECHNUNG, Peppol
// for a Peppol invoice, BR-NL for an NLCIUS invoice, BR-IT for a CIUS-IT
// invoice, BR-CIUS-PT for a CIUS-PT invoice, BR-RO for a CIUS-RO invoice,
// HR-BR for a CIUS-HR invoice, RS for a CIUS-RS invoice.
func TestValidateDeclaredRules(t *testing.T) {
	xrechnung := mutated(t, "../../testdata/XRECHNUNG_Einfach.cii.xml",
		"<ram:BuyerReference>04011000-12345-34</ram:BuyerReference>", "")
	peppol := mutated(t, "../../internal/rules/peppol/testdata/peppol.xml",
		"URIUniversalCommunication>", "X>")
	nlcius := mutated(t, "../../internal/rules/nl/testdata/nlcius.ubl.xml",
		"<cbc:BuyerReference>PO-4512</cbc:BuyerReference>", "")
	ciusit := mutated(t, "../../internal/rules/it/testdata/ciusit.xml",
		`<ram:URIID schemeID="0201">UFABCD</ram:URIID>`, `<ram:URIID schemeID="0201">ufabcd</ram:URIID>`)
	ciuspt := mutated(t, "../../internal/rules/pt/testdata/cius-pt.ubl.xml",
		"<cbc:StreetName>Rua das Flores 12</cbc:StreetName>", "")
	ciusro := mutated(t, "../../internal/rules/ro/testdata/cius-ro.ubl.xml",
		"<cbc:CityName>SECTOR3</cbc:CityName>", "<cbc:CityName>Bucuresti</cbc:CityName>")
	ciushr := mutated(t, "../../internal/rules/hr/testdata/cius-hr.ubl.xml",
		"<cbc:Name>Operater 3</cbc:Name>", "")
	ciusrs := mutated(t, "../../internal/rules/rs/testdata/rs.ubl.xml",
		"<cbc:DescriptionCode>35</cbc:DescriptionCode>", "")
	for _, flags := range [][]string{
		nil,
		{"-fr"},
		{"-de"},
		{"-choruspro"},
		{"-peppol"},
		{"-nl"},
		{"-it"},
		{"-pt"},
		{"-ro"},
		{"-hr"},
		{"-rs"},
		{"-fr", "-auto"},
	} {
		code, got := runValidate(t, append(flags, xrechnung)...)
		if code != 1 || !got["BR-DE-15"] {
			t.Errorf("validate %v on XRECHNUNG without BT-10: code %d, BR-DE-15 reported %v", flags, code, got["BR-DE-15"])
		}
		code, got = runValidate(t, append(flags, peppol)...)
		if code != 1 || !got["PEPPOL-EN16931-R010"] {
			t.Errorf("validate %v on Peppol invoice without electronic address: code %d, PEPPOL-EN16931-R010 reported %v", flags, code, got["PEPPOL-EN16931-R010"])
		}
		code, got = runValidate(t, append(flags, nlcius)...)
		if code != 1 || !got["BR-NL-2"] {
			t.Errorf("validate %v on NLCIUS invoice without BT-10: code %d, BR-NL-2 reported %v", flags, code, got["BR-NL-2"])
		}
		code, got = runValidate(t, append(flags, ciusit)...)
		if code != 1 || !got["BR-IT-200"] {
			t.Errorf("validate %v on CIUS-IT invoice with an IPA code in lower case: code %d, BR-IT-200 reported %v", flags, code, got["BR-IT-200"])
		}
		code, got = runValidate(t, append(flags, ciuspt)...)
		if code != 1 || !got["BR-CIUS-PT-05"] {
			t.Errorf("validate %v on CIUS-PT invoice without seller street: code %d, BR-CIUS-PT-05 reported %v", flags, code, got["BR-CIUS-PT-05"])
		}
		code, got = runValidate(t, append(flags, ciusro)...)
		if code != 1 || !got["BR-RO-100"] {
			t.Errorf("validate %v on CIUS-RO invoice of a seller in Bucharest without sector: code %d, BR-RO-100 reported %v", flags, code, got["BR-RO-100"])
		}
		code, got = runValidate(t, append(flags, ciushr)...)
		if code != 1 || !got["HR-BR-37"] {
			t.Errorf("validate %v on CIUS-HR invoice without operator label: code %d, HR-BR-37 reported %v", flags, code, got["HR-BR-37"])
		}
		code, got = runValidate(t, append(flags, ciusrs)...)
		if code != 1 || !got["RS-05"] {
			t.Errorf("validate %v on CIUS-RS invoice without VAT point date code: code %d, RS-05 reported %v", flags, code, got["RS-05"])
		}
	}
}

// TestValidatePDFAOption checks that -pdfa basic skips the PDF/A rules that
// read the file structure and the pages (here PDF-41, on a header of PDF
// 1.8), that -pdfa full is the default, and that another level is refused.
func TestValidatePDFAOption(t *testing.T) {
	pdf := mutated(t, "../../testdata/EN16931_Einfach.pdf", "%PDF-1.4", "%PDF-1.8")
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, true},
		{[]string{"-pdfa", "full"}, true},
		{[]string{"-pdfa", "basic"}, false},
	} {
		_, got := runValidate(t, append(c.flags, pdf)...)
		if got["PDF-41"] != c.want {
			t.Errorf("validate %v on a PDF 1.8 header: PDF-41 reported %v, want %v", c.flags, got["PDF-41"], c.want)
		}
	}
	if _, err := validateCmd([]string{"-pdfa", "none", pdf}, &bytes.Buffer{}); err == nil {
		t.Error("validate -pdfa none: no error")
	}
}

// TestValidatePlatformOption checks that -platform applies the French rules
// whatever the other flags, and refuses the profile BASIC, which -fr only
// reports as a warning.
func TestValidatePlatformOption(t *testing.T) {
	const (
		german = "../../testdata/EN16931_Einfach.cii.xml"
		french = "../../internal/rules/fr/testdata/en16931.xml"
	)
	for _, c := range []struct {
		flags []string
		code  int
		want  bool
	}{
		{nil, 0, false},
		{[]string{"-auto"}, 0, false},
		{[]string{"-platform"}, 1, true},
		{[]string{"-platform", "-de"}, 1, true},
	} {
		code, got := runValidate(t, append(c.flags, german)...)
		if code != c.code || got["BR-FR-12_BT-49"] != c.want {
			t.Errorf("validate %v on a German invoice: exit %d, BR-FR-12_BT-49 %v; want %d, %v", c.flags, code, got["BR-FR-12_BT-49"], c.code, c.want)
		}
	}
	if code, got := runValidate(t, "-platform", french); code != 0 || len(got) != 0 {
		t.Errorf("validate -platform on the French invoice: exit %d, %v", code, got)
	}
	basic := mutated(t, french, "<ram:ID>urn:cen.eu:en16931:2017</ram:ID>", "<ram:ID>"+invoice.URNBasic+"</ram:ID>")
	for flag, want := range map[string]string{"-fr": "warning", "-platform": "error"} {
		var out bytes.Buffer
		if _, err := validateCmd([]string{flag, basic}, &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want+" [BR-FR] FR-PROFILE-02:") {
			t.Errorf("validate %s on a BASIC invoice: FR-PROFILE-02 is not an %s\n%s", flag, want, out.String())
		}
	}
}

// TestValidateNLOption checks that -nl applies the Dutch rules to an invoice
// that does not declare NLCIUS (on a UBL invoice, the SI-UBL 2.0 version
// check reports it), and that they are not applied otherwise.
func TestValidateNLOption(t *testing.T) {
	const peppol = "../../internal/rules/peppol/testdata/peppol.ubl.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-auto"}, false},
		{[]string{"-peppol"}, false},
		{[]string{"-nl"}, true},
	} {
		_, got := runValidate(t, append(c.flags, peppol)...)
		if got["SI-V20-INV-R000"] != c.want {
			t.Errorf("validate %v on a Peppol invoice: SI-V20-INV-R000 reported %v, want %v", c.flags, got["SI-V20-INV-R000"], c.want)
		}
	}
}

// TestValidateITOption checks that -it applies the Italian rules to an
// invoice that does not declare the CIUS-IT, and that they are not applied
// otherwise.
func TestValidateITOption(t *testing.T) {
	const french = "../../internal/rules/fr/testdata/en16931.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-auto"}, false},
		{[]string{"-peppol"}, false},
		{[]string{"-it"}, true},
	} {
		_, got := runValidate(t, append(c.flags, french)...)
		if got["BR-IT-190"] != c.want {
			t.Errorf("validate %v on a Factur-X invoice: BR-IT-190 reported %v, want %v", c.flags, got["BR-IT-190"], c.want)
		}
	}
}

// TestValidatePTOption checks that -pt applies the Portuguese rules to an
// invoice that does not declare the CIUS-PT (a CII invoice gets
// PT-SYNTAX-01), and that they are not applied otherwise.
func TestValidatePTOption(t *testing.T) {
	const french = "../../internal/rules/fr/testdata/en16931.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-auto"}, false},
		{[]string{"-it"}, false},
		{[]string{"-pt"}, true},
	} {
		_, got := runValidate(t, append(c.flags, french)...)
		if got["PT-SYNTAX-01"] != c.want {
			t.Errorf("validate %v on a Factur-X invoice: PT-SYNTAX-01 reported %v, want %v", c.flags, got["PT-SYNTAX-01"], c.want)
		}
	}
}

// TestValidateROOption checks that -ro applies the Romanian rules to an
// invoice that does not declare the CIUS-RO (BR-RO-001), and that they are
// not applied otherwise.
func TestValidateROOption(t *testing.T) {
	const french = "../../internal/rules/fr/testdata/en16931.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-auto"}, false},
		{[]string{"-pt"}, false},
		{[]string{"-ro"}, true},
	} {
		_, got := runValidate(t, append(c.flags, french)...)
		if got["BR-RO-001"] != c.want {
			t.Errorf("validate %v on a Factur-X invoice: BR-RO-001 reported %v, want %v", c.flags, got["BR-RO-001"], c.want)
		}
	}
}

// TestValidateSKOption checks that -sk applies the Slovak rules, and -auto
// to a seller in Slovakia only: the Slovak invoice without the legal
// information of its seller (BT-33) breaks SK-13 under them.
func TestValidateSKOption(t *testing.T) {
	const legalForm = "<cbc:CompanyLegalForm>Spoločnosť s ručením obmedzeným zapísaná v Obchodnom registri Mestského súdu Bratislava III, oddiel Sro, vložka č. 12345/B</cbc:CompanyLegalForm>\n"
	data, err := os.ReadFile("../../internal/rules/sk/testdata/sk.ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(legalForm)) {
		t.Fatal("no BT-33")
	}
	file := filepath.Join(t.TempDir(), "sk.xml")
	if err := os.WriteFile(file, bytes.Replace(data, []byte(legalForm), nil, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-peppol"}, false},
		{[]string{"-auto"}, true},
		{[]string{"-sk"}, true},
	} {
		_, got := runValidate(t, append(c.flags, file)...)
		if got["SK-13"] != c.want {
			t.Errorf("validate %v on a Slovak invoice without BT-33: SK-13 reported %v, want %v", c.flags, got["SK-13"], c.want)
		}
	}
}

// TestValidateLGMAOption checks that -lgma applies the rules of the CIUS
// of the Irish local government, and -auto not: the invoice to an Irish
// local authority that gives a buyer reference instead of the purchase
// order number breaks BR-IE-2 under them only.
func TestValidateLGMAOption(t *testing.T) {
	const orderRef = "<cac:OrderReference>\n    <cbc:ID>PO-2026-004417</cbc:ID>\n  </cac:OrderReference>\n"
	data, err := os.ReadFile("../../internal/rules/ie/testdata/ie.ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(orderRef)) {
		t.Fatal("no BT-13")
	}
	file := filepath.Join(t.TempDir(), "ie.xml")
	if err := os.WriteFile(file, bytes.Replace(data, []byte(orderRef), []byte("<cbc:BuyerReference>4417</cbc:BuyerReference>\n"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-peppol"}, false},
		{[]string{"-auto"}, false},
		{[]string{"-lgma"}, true},
	} {
		_, got := runValidate(t, append(c.flags, file)...)
		if got["BR-IE-2"] != c.want {
			t.Errorf("validate %v on an Irish invoice without BT-13: BR-IE-2 reported %v, want %v", c.flags, got["BR-IE-2"], c.want)
		}
	}
}

// TestValidateLGMANonPOOption checks that -lgma-nonpo applies the rules of
// the CIUS of the Irish local government for invoices without purchase
// order, and neither -lgma nor -auto: the electricity bill to an Irish
// local authority paid by debit transfer breaks BR-IE-12 under it only.
func TestValidateLGMANonPOOption(t *testing.T) {
	const means = "<cbc:PaymentMeansCode>58</cbc:PaymentMeansCode>"
	data, err := os.ReadFile("../../internal/rules/ie/testdata/ie.nonpo.ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(means)) {
		t.Fatal("no BT-81")
	}
	file := filepath.Join(t.TempDir(), "ie.xml")
	if err := os.WriteFile(file, bytes.Replace(data, []byte(means), []byte("<cbc:PaymentMeansCode>31</cbc:PaymentMeansCode>"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-peppol"}, false},
		{[]string{"-auto"}, false},
		{[]string{"-lgma"}, false},
		{[]string{"-lgma-nonpo"}, true},
	} {
		_, got := runValidate(t, append(c.flags, file)...)
		if got["BR-IE-12"] != c.want {
			t.Errorf("validate %v on an Irish electricity bill paid by debit transfer: BR-IE-12 reported %v, want %v", c.flags, got["BR-IE-12"], c.want)
		}
	}
}

// TestValidateALOption checks that -al applies the Albanian rules, and
// -auto to a seller in Albania: the Albanian invoice that declares EN 16931
// only in BT-24 and has no invoice note breaks AL-09 under them only.
func TestValidateALOption(t *testing.T) {
	const (
		urn  = "urn:cen.eu:en16931:2017#compliant#urn:akshi.al:2019:1.0"
		note = "  <cbc:Note>IssueDateTime: 10:15:42</cbc:Note>\n  <cbc:Note>OperatorCode: ab123cd456</cbc:Note>\n  <cbc:Note>BusinUnitCode: bu123ab456</cbc:Note>\n  <cbc:Note>FIC: 6b2f4c1e-8d3a-4e5b-9c7d-0a1b2c3d4e5f</cbc:Note>\n  <cbc:Note>IIC: 3f9a1c2b4d5e6f708192a3b4c5d6e7f8</cbc:Note>\n"
	)
	data, err := os.ReadFile("../../internal/rules/al/testdata/al.ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(urn)) || !bytes.Contains(data, []byte(note)) {
		t.Fatal("no Albanian specification or no notes")
	}
	data = bytes.Replace(data, []byte(urn), []byte("urn:cen.eu:en16931:2017"), 1)
	file := filepath.Join(t.TempDir(), "al.xml")
	if err := os.WriteFile(file, bytes.Replace(data, []byte(note), nil, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-sk"}, false},
		{[]string{"-auto"}, true},
		{[]string{"-al"}, true},
	} {
		_, got := runValidate(t, append(c.flags, file)...)
		if got["AL-09"] != c.want {
			t.Errorf("validate %v on an Albanian invoice without notes: AL-09 reported %v, want %v", c.flags, got["AL-09"], c.want)
		}
	}
}

// TestValidateHROption checks that -hr applies the Croatian rules to an
// invoice that does not declare the CIUS-HR (HR-SYNTAX-01 for a CII
// invoice), and that they are not applied otherwise.
func TestValidateHROption(t *testing.T) {
	const french = "../../internal/rules/fr/testdata/en16931.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-auto"}, false},
		{[]string{"-ro"}, false},
		{[]string{"-hr"}, true},
	} {
		_, got := runValidate(t, append(c.flags, french)...)
		if got["HR-SYNTAX-01"] != c.want {
			t.Errorf("validate %v on a Factur-X invoice: HR-SYNTAX-01 reported %v, want %v", c.flags, got["HR-SYNTAX-01"], c.want)
		}
	}
}

// TestValidateRSOption checks that -rs applies the Serbian rules to an
// invoice that does not declare the CIUS-RS (RS-01 for a CII invoice), and
// that they are not applied otherwise.
func TestValidateRSOption(t *testing.T) {
	const french = "../../internal/rules/fr/testdata/en16931.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-auto"}, false},
		{[]string{"-hr"}, false},
		{[]string{"-rs"}, true},
	} {
		_, got := runValidate(t, append(c.flags, french)...)
		if got["RS-01"] != c.want {
			t.Errorf("validate %v on a Factur-X invoice: RS-01 reported %v, want %v", c.flags, got["RS-01"], c.want)
		}
	}
}

// TestValidatePeppolOption checks that -peppol applies the Peppol rules to an
// invoice that does not declare itself Peppol, and that they are not applied
// otherwise.
func TestValidatePeppolOption(t *testing.T) {
	const french = "../../internal/rules/fr/testdata/en16931.xml"
	for _, c := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-fr"}, false},
		{[]string{"-auto"}, false},
		{[]string{"-peppol"}, true},
		{[]string{"-fr", "-peppol"}, true},
	} {
		_, got := runValidate(t, append(c.flags, french)...)
		if got["PEPPOL-EN16931-R004"] != c.want {
			t.Errorf("validate %v on a Factur-X invoice: PEPPOL-EN16931-R004 reported %v, want %v", c.flags, got["PEPPOL-EN16931-R004"], c.want)
		}
	}
}

// TestEmbedRequirePDFA checks that embed -require-pdfa refuses an input PDF
// that does not declare PDF/A and writes nothing.
func TestEmbedRequirePDFA(t *testing.T) {
	const host, xml = "../../testdata/host.pdf", "../../testdata/EN16931_Einfach.cii.xml"
	out := filepath.Join(t.TempDir(), "out.pdf")
	err := embed([]string{"-xml", xml, "-require-pdfa", "-o", out, host})
	if !errors.Is(err, zerechnung.ErrNotPDFA) {
		t.Fatalf("embed -require-pdfa on a PDF without PDF/A declaration: %v, want ErrNotPDFA", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output written: %v", err)
	}
	if err := embed([]string{"-xml", xml, "-o", out, host}); err != nil {
		t.Fatalf("embed without -require-pdfa: %v", err)
	}
	if err := embed([]string{"-xml", xml, "-require-pdfa", "-o", out, out}); err != nil {
		t.Errorf("embed -require-pdfa on a PDF declared PDF/A-3: %v", err)
	}
}

// vectorPDF is a PDF of one page that draws an RGB rectangle, without
// PDF/A declaration nor output intent.
const vectorPDF = "%PDF-1.7\n" +
	"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
	"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
	"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R >>\nendobj\n" +
	"4 0 obj\n<< /Length 33 >>\nstream\n0.2 0.4 0.6 rg 10 10 100 100 re f\nendstream\nendobj\n" +
	"trailer\n<< /Root 1 0 R >>\n%%EOF\n"

func TestPDFA(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, []byte(vectorPDF), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.pdf")
	if err := pdfaCmd([]string{"-o", out, in}); err != nil {
		t.Fatal(err)
	}
	invoice := filepath.Join(dir, "invoice.pdf")
	if err := embed([]string{"-xml", "../../testdata/EN16931_Einfach.cii.xml", "-require-pdfa", "-o", invoice, out}); err != nil {
		t.Fatalf("embed in the converted PDF: %v", err)
	}
	if code, rules := runValidate(t, invoice); code != 0 || len(rules) > 0 {
		t.Errorf("validate: exit %d, %v", code, rules)
	}

	// A refusal lists its reasons, one per line.
	err := pdfaCmd([]string{"-o", filepath.Join(dir, "host.pdf"), "../../testdata/host.pdf"})
	var ce *zerechnung.ConversionError
	if !errors.Is(err, zerechnung.ErrNotConvertible) || !errors.As(err, &ce) ||
		!strings.HasPrefix(err.Error(), "the PDF cannot be converted to PDF/A-3:\n  page 1 /Contents: the font \"Helvetica\"") {
		t.Errorf("pdfa on a PDF with a font not embedded: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "host.pdf")); !os.IsNotExist(err) {
		t.Errorf("output written: %v", err)
	}
}

func TestEmbedConvertPDFA(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, []byte(vectorPDF), 0o644); err != nil {
		t.Fatal(err)
	}
	const xml = "../../testdata/EN16931_Einfach.cii.xml"
	out := filepath.Join(dir, "out.pdf")
	if err := embed([]string{"-xml", xml, "-convert-pdfa", "-require-pdfa", "-o", out, in}); err != nil {
		t.Fatal(err)
	}
	if code, rules := runValidate(t, out); code != 0 || len(rules) > 0 {
		t.Errorf("validate: exit %d, %v", code, rules)
	}
	err := embed([]string{"-xml", xml, "-convert-pdfa", "-o", out, "../../testdata/host.pdf"})
	if !errors.Is(err, zerechnung.ErrNotConvertible) || !strings.Contains(err.Error(), "\n  page 1 /Contents: the font") {
		t.Errorf("embed -convert-pdfa on a PDF with a font not embedded: %v", err)
	}
}

// TestJSONFatturaPA checks that json reads a FatturaPA document: one
// invoice as an object, a lotto of several invoices as an array.
func TestJSONFatturaPA(t *testing.T) {
	const name = "../../fatturapa/testdata/fpr12.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number  string
		Profile string
		Italy   struct{ DocumentType string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "FT-2026/0042" || inv.Profile != "CIUS-IT" ||
		inv.Italy.DocumentType != "TD24" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	data := string(b)
	i, j := strings.Index(data, "  <FatturaElettronicaBody>"), strings.Index(data, "</p:FatturaElettronica>")
	lotto := filepath.Join(t.TempDir(), "lotto.xml")
	if err := os.WriteFile(lotto, []byte(data[:j]+data[i:j]+data[j:]), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := jsonCmd([]string{lotto}, &out); err != nil {
		t.Fatal(err)
	}
	var invs []struct{ Number string }
	if err := json.Unmarshal(out.Bytes(), &invs); err != nil || len(invs) != 2 || invs[1].Number != "FT-2026/0042" {
		t.Errorf("json of a lotto: %+v, %v", invs, err)
	}
}

// TestJSONOIOUBL checks that json reads an OIOUBL invoice with its Danish
// meaning: the total of the taxes is the VAT amount (BT-110), and the taxes
// of a line go to its Danish block.
func TestJSONOIOUBL(t *testing.T) {
	const name = "../../internal/rules/dk/testdata/oioubl-invoice.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Totals struct{ TaxBasisTotal, TaxTotal string }
		Lines  []struct {
			VATCategoryCode string
			Denmark         struct{ TaxAmount string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Totals.TaxBasisTotal != "1400.00" || inv.Totals.TaxTotal != "200.00" ||
		len(inv.Lines) != 3 || inv.Lines[0].VATCategoryCode != "S" || inv.Lines[0].Denmark.TaxAmount != "112.50" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}
}

// TestJSONSignedFatturaPA checks that json opens a FatturaPA file signed in
// CAdES, and refuses one whose signature does not verify.
func TestJSONSignedFatturaPA(t *testing.T) {
	doc, err := os.ReadFile("../../fatturapa/testdata/fpr12.xml")
	if err != nil {
		t.Fatal(err)
	}
	p := sigtest.New(t)
	cert, key := p.Leaf(t, sigtest.LeafOptions{QC: sigtest.QcSignature})
	p7m, err := fatturapa.SignCAdES(doc, &fatturapa.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, p.Intermediate}})
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "IT01234567890_FPR01.xml.p7m")
	if err := os.WriteFile(name, p7m, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct{ Number string }
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "FT-2026/0042" {
		t.Errorf("json of a .xml.p7m: %+v, %v", inv, err)
	}
	tampered := bytes.Replace(p7m, []byte("FT-2026/0042"), []byte("FT-2026/0043"), 1)
	if err := os.WriteFile(name, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := jsonCmd([]string{name}, &out); err == nil {
		t.Error("json read a file whose signature does not verify")
	}
}

// TestValidateFatturaPA checks that validate names the format of a FatturaPA
// document and reports the findings of its schema.
func TestValidateFatturaPA(t *testing.T) {
	const name = "../../fatturapa/testdata/fpr12.xml"
	var out bytes.Buffer
	code, err := validateCmd([]string{name}, &out)
	if err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: FatturaPA FPR12\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	out.Reset()
	if code, err = validateCmd([]string{"-json", "-it", name}, &out); err != nil || code != 0 {
		t.Fatalf("validate -json -it %s: code %d, %v", name, code, err)
	}
	var report struct {
		Format string
		Valid  bool
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Format != "FatturaPA FPR12" || !report.Valid {
		t.Errorf("validate -json %s: %+v, %v\n%s", name, report, err, out.Bytes())
	}

	bad := mutated(t, name, "<RegimeFiscale>RF01</RegimeFiscale>", "<RegimeFiscale>RF99</RegimeFiscale>")
	code, got := runValidate(t, bad)
	if code != 1 || !got["XSD-TYPE"] || len(got) != 1 {
		t.Errorf("validate of a FatturaPA document with an unknown tax regime: code %d, rules %v", code, got)
	}
}

// TestValidateOIOUBL checks that validate names the format of an OIOUBL
// document and reports the rules of the OIOUBL schematron, whatever the
// rule sets, and not those of EN 16931.
func TestValidateOIOUBL(t *testing.T) {
	const name = "../../internal/rules/dk/testdata/oioubl-creditnote.xml"
	var out bytes.Buffer
	code, err := validateCmd([]string{name}, &out)
	if err != nil || code != 0 || out.String() != "Format: OIOUBL-2.1 CreditNote\n0 error(s), 0 warning(s)\n" {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<cbc:UBLVersionID>2.1</cbc:UBLVersionID>", "<cbc:UBLVersionID>2.2</cbc:UBLVersionID>")
	for _, flags := range [][]string{nil, {"-fr"}, {"-peppol"}} {
		if code, got := runValidate(t, append(flags, bad)...); code != 1 || len(got) != 1 || !got["F-LIB001"] {
			t.Errorf("validate %v of an OIOUBL credit note of UBL 2.2: code %d, findings %v", flags, code, got)
		}
	}
}

// TestFacturae reads a Facturae invoice with json, and checks it with
// validate: the schema of its version passes, FE-02 says that the EN 16931
// rules are not checked, and an invalid value is reported.
func TestFacturae(t *testing.T) {
	const name = "../../facturae/testdata/b2g.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number string
		Spain  struct{ SeriesCode string }
		Buyer  struct {
			Spain struct{ Centres []struct{ Code string } }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "A0042" || inv.Spain.SeriesCode != "A" ||
		len(inv.Buyer.Spain.Centres) != 3 {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["FE-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: Facturae 3.2.2\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<InvoiceClass>OO</InvoiceClass>", "<InvoiceClass>XX</InvoiceClass>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["FE-02"] {
		t.Errorf("validate of an invalid class: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<IssueDate>2026-11-02</IssueDate>", "<IssueDate>02/11/2026</IssueDate>")
	if code, got := runValidate(t, bad); code != 1 || !got["FE-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestEbInterface reads an ebInterface invoice with json, and checks it with
// validate: the schema of its version passes, EB-02 says that the EN 16931
// rules are not checked, and an unreadable value is reported.
func TestEbInterface(t *testing.T) {
	const name = "../../ebinterface/testdata/invoice.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number  string
		Austria struct{ GeneratingSystem string }
		Buyer   struct {
			Austria struct{ AccountingArea string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "2026-0118" || inv.Austria.GeneratingSystem != "Handgeschrieben" ||
		inv.Buyer.Austria.AccountingArea != "Hochbau" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["EB-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: ebInterface 6.1\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, `DocumentType="Invoice"`, `DocumentType="Rechnung"`)
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["EB-02"] {
		t.Errorf("validate of an invalid document type: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<DueDate>2026-12-05</DueDate>", "<DueDate>05.12.2026</DueDate>")
	if code, got := runValidate(t, bad); code != 1 || !got["EB-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestOnlineSzamla reads examples of invoice data of the NAV with json, a
// single invoice and a batch modification of two invoices, and checks one
// with validate: only the warning OSZ-02 is left, and the schema and OSZ-01
// report an altered copy.
func TestOnlineSzamla(t *testing.T) {
	const name = "../../onlineszamla/testdata/belfoldi-devizas-szamla.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number, Currency string
		Hungary          struct{ Category, Appearance string }
		Seller           struct{ TaxRegistrationID string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "2021/00345" || inv.Currency != "EUR" ||
		inv.Hungary.Category != "NORMAL" || inv.Hungary.Appearance != "PAPER" || inv.Seller.TaxRegistrationID != "99999999-2-41" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}
	out.Reset()
	const batch = "../../onlineszamla/testdata/tobb-szamla-modositasa-egy-okirattal.xml"
	if err := jsonCmd([]string{batch}, &out); err != nil {
		t.Fatal(err)
	}
	var invs []struct {
		Hungary struct{ BatchIndex int }
	}
	if err := json.Unmarshal(out.Bytes(), &invs); err != nil || len(invs) < 2 || invs[0].Hungary.BatchIndex != 1 || invs[1].Hungary.BatchIndex != 2 {
		t.Errorf("json %s: %+v, %v", batch, invs, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["OSZ-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: Online Számla 3.0\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<invoiceCategory>NORMAL</invoiceCategory>", "<invoiceCategory>STANDARD</invoiceCategory>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["OSZ-02"] {
		t.Errorf("validate of an invalid category: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<paymentDate>2021-05-30</paymentDate>", "<paymentDate>30.05.2021</paymentDate>")
	if code, got := runValidate(t, bad); code != 1 || !got["OSZ-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestKSeF reads a Polish invoice FA(3) with json, and checks it with
// validate: only the warning KSF-02 is left, and the schema and KSF-01
// report an altered copy.
func TestKSeF(t *testing.T) {
	const name = "../../ksef/testdata/sprzedaz.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number string
		Poland struct{ Kind, IssuePlace string }
		Seller struct{ VATID, TaxRegistrationID string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "FV/2026/02/0017" || inv.Poland.Kind != "VAT" ||
		inv.Poland.IssuePlace != "Warszawa" || inv.Seller.VATID != "PL5250000015" || inv.Seller.TaxRegistrationID != "5250000015" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["KSF-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: KSeF FA(3)\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<RodzajFaktury>VAT</RodzajFaktury>", "<RodzajFaktury>FV</RodzajFaktury>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["KSF-02"] {
		t.Errorf("validate of an invalid kind: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<P_6>2026-02-13</P_6>", "<P_6>13.02.2026</P_6>")
	if code, got := runValidate(t, bad); code != 1 || !got["KSF-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestKSeFRR reads a Polish VAT RR invoice FA_RR(1) with json, and checks
// it with validate: the format names FA_RR(1), only the warning KSF-02 is
// left, and the schema of FA_RR(1) reports an altered copy.
func TestKSeFRR(t *testing.T) {
	const name = "../../ksef/testdata/rr.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number, TypeCode string
		Poland           struct{ Kind string }
		Seller           struct{ TaxRegistrationID string }
		Totals           struct{ TaxTotal, GrandTotal string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "RR/2026/03/014" || inv.TypeCode != "389" ||
		inv.Poland.Kind != "VAT_RR" || inv.Seller.TaxRegistrationID != "8291003006" || inv.Totals.TaxTotal != "199.50" ||
		inv.Totals.GrandTotal != "3049.50" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["KSF-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: KSeF FA_RR(1)\n") ||
		!strings.Contains(out.String(), "the VAT RR invoice FA_RR(1) of the KSeF") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<P_9>7</P_9>", "<P_9>23</P_9>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["KSF-02"] {
		t.Errorf("validate of a rate of FA(3): code %d, findings %v", code, got)
	}
}

// TestEArve reads an Estonian e-invoice with json, and checks it with
// validate: the schema passes, EA-02 says that the EN 16931 rules are not
// checked, and an unreadable value is reported.
func TestEArve(t *testing.T) {
	const name = "../../earve/testdata/invoice.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number  string
		Estonia struct{ FileID string }
		Seller  struct {
			Estonia struct{ CountryName string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "2026-0042" || inv.Estonia.FileID != "ARVE-2026-0042" ||
		inv.Seller.Estonia.CountryName != "Eesti" {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["EA-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: e-arve 1.2.EN\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<Payable>YES</Payable>", "<Payable>JAH</Payable>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["EA-02"] {
		t.Errorf("validate of an invalid indicator: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<DueDate>2026-12-14</DueDate>", "<DueDate>14.12.2026</DueDate>")
	if code, got := runValidate(t, bad); code != 1 || !got["EA-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestESLOG reads a Slovenian e-SLOG invoice with json, and checks it with
// validate: the schema passes, ESLOG-02 says that the EN 16931 rules are not
// checked, and an invalid or unreadable value is reported.
func TestESLOG(t *testing.T) {
	const name = "../../eslog/testdata/invoice.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number   string
		Slovenia struct{ BuyerTaxNumber, EOR string }
		Lines    []struct {
			Slovenia *struct{ AmountWithVAT string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "2026-0142" || inv.Slovenia.BuyerTaxNumber != "76543218" ||
		inv.Slovenia.EOR == "" || len(inv.Lines) != 3 || inv.Lines[0].Slovenia == nil || inv.Lines[0].Slovenia.AmountWithVAT != "830.09" {
		t.Errorf("json %s: %+v, %v\n%s", name, inv, err, out.String())
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["ESLOG-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: e-SLOG 2.0\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<D_1001>380</D_1001>", "<D_1001>3800</D_1001>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["ESLOG-02"] {
		t.Errorf("validate of an invalid type code: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<D_2380>2026-12-20</D_2380>", "<D_2380>20.12.2026</D_2380>")
	if code, got := runValidate(t, bad); code != 1 || !got["ESLOG-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestISDOC reads a Czech ISDOC invoice with json, and checks it with
// validate: the schema passes, ISDOC-02 says that the EN 16931 rules are not
// checked, and an invalid or unreadable value is reported.
func TestISDOC(t *testing.T) {
	const name = "../../isdoc/testdata/test001.isdoc"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number  string
		Czechia struct{ UUID string }
		Lines   []struct{ NetAmount string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "FV-1/2021" || inv.Czechia.UUID != "AEC4791C-4BA1-451E-A1DC-2BF634B1C29D" ||
		len(inv.Lines) != 13 || inv.Lines[1].NetAmount != "100" {
		t.Errorf("json %s: %+v, %v\n%s", name, inv, err, out.String())
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["ISDOC-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: ISDOC 6.0.2\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<DocumentType>1</DocumentType>", "<DocumentType>8</DocumentType>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["ISDOC-02"] {
		t.Errorf("validate of an invalid type of document: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<IssueDate>2021-04-01</IssueDate>", "<IssueDate>1. 4. 2021</IssueDate>")
	if code, got := runValidate(t, bad); code != 1 || !got["ISDOC-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestISDOCArchive reads a package .isdocx with json, with its attached
// file, and checks it with validate, which warns about a file of the
// package that the invoice does not list.
func TestISDOCArchive(t *testing.T) {
	doc, err := os.ReadFile("../../isdoc/testdata/test001.isdoc")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := isdoc.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	inv.AdditionalDocuments = []invoice.AdditionalDocument{{ID: "faktura.pdf", AttachmentFilename: "faktura.pdf", Attachment: []byte("%PDF-1.7")}}
	data, err := isdoc.MarshalArchive(inv, nil)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "faktura.isdocx")
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Number              string
		AdditionalDocuments []struct {
			AttachmentFilename, AttachmentMimeCode string
			Attachment                             []byte
		}
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Number != "FV-1/2021" || len(got.AdditionalDocuments) != 1 ||
		got.AdditionalDocuments[0].AttachmentMimeCode != "application/pdf" || string(got.AdditionalDocuments[0].Attachment) != "%PDF-1.7" {
		t.Errorf("json %s: %+v, %v\n%s", name, got, err, out.String())
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: ISDOC 6.0.2, package .isdocx\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}

	// A file of the package that the invoice does not list.
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range zr.File {
		if err := zw.Copy(f); err != nil {
			t.Fatal(err)
		}
	}
	w, _ := zw.Create("podpis.p7s")
	w.Write([]byte("sig"))
	zw.Close()
	if err := os.WriteFile(name, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	defer func(w io.Writer) { stderr = w }(stderr)
	stderr = &warnings
	if code, got := runValidate(t, name); code != 0 || !got["ISDOC-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	if !strings.Contains(warnings.String(), `zerechnung: warning: the file "podpis.p7s" of the package is not listed in SupplementsList`) {
		t.Errorf("warnings %q", warnings.String())
	}
}

// TestUBLTR reads a Turkish UBL-TR invoice with json, as UBL-TR and not as
// UBL, and checks it with validate: the schema of the GİB reports the
// extension left empty for the signature, UBLTR-02 says that the EN 16931
// rules are not checked, and an unreadable value is reported, by the
// schematron of the GİB too.
func TestUBLTR(t *testing.T) {
	const name = "../../ubltr/testdata/tevkifat.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number string
		Turkey struct {
			ProfileID, TypeCode string
			Withholding         []struct{ TypeCode, TaxAmount string }
		}
		Totals struct{ DuePayable string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "DEF2026000000007" || inv.Turkey.ProfileID != "TICARIFATURA" ||
		inv.Turkey.TypeCode != "TEVKIFAT" || len(inv.Turkey.Withholding) != 1 || inv.Turkey.Withholding[0].TaxAmount != "1800.00" ||
		inv.Totals.DuePayable != "10200.00" {
		t.Errorf("json %s: %+v, %v\n%s", name, inv, err, out.String())
	}

	signed := mutated(t, name, "<ext:ExtensionContent></ext:ExtensionContent>",
		`<ext:ExtensionContent><x:Signature xmlns:x="urn:example"/></ext:ExtensionContent>`)
	code, got := runValidate(t, signed)
	if code != 0 || len(got) != 1 || !got["UBLTR-02"] {
		t.Errorf("validate %s: code %d, findings %v", signed, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{signed}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: UBL-TR TR1.2 (TICARIFATURA)\n") {
		t.Errorf("validate %s: code %d, %v\n%s", signed, code, err, out.String())
	}
	if code, got := runValidate(t, name); code != 1 || len(got) != 2 || !got["XSD-MISSING"] || !got["UBLTR-02"] {
		t.Errorf("validate of an unsigned invoice: code %d, findings %v", code, got)
	}
	bad := mutated(t, name, "<cbc:IssueDate>2026-11-30</cbc:IssueDate>\n  <cbc:IssueTime>", "<cbc:IssueDate>30.11.2026</cbc:IssueDate>\n  <cbc:IssueTime>")
	if code, got := runValidate(t, bad); code != 1 || !got["UBLTR-01"] || !got["XSD-TYPE"] || !got["TimeCheck"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestUBLTRSigned validates a sealed UBL-TR invoice: validate describes its
// signature and checks it, against the roots of -roots.
func TestUBLTRSigned(t *testing.T) {
	doc, err := os.ReadFile("../../ubltr/testdata/tevkifat.xml")
	if err != nil {
		t.Fatal(err)
	}
	p := sigtest.New(t)
	now := time.Now()
	cert, key := p.Leaf(t, sigtest.LeafOptions{CommonName: "Temizlik Hizmetleri A.Ş.", SerialNumber: "3880612445", NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0)})
	data, err := ubltr.Sign(doc, &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, p.Intermediate}, SigningTime: now.Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	signed := filepath.Join(dir, "signed.xml")
	tampered := filepath.Join(dir, "tampered.xml")
	if err := os.WriteFile(signed, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tampered, bytes.Replace(data, []byte("DEF2026000000007"), []byte("DEF2026000000008"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	roots := filepath.Join(dir, "roots.pem")
	otherRoots := filepath.Join(dir, "other.pem")
	if err := os.WriteFile(roots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.Root.Raw}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherRoots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: sigtest.New(t).Root.Raw}), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if code, err := validateCmd([]string{signed}, &out); err != nil || code != 0 ||
		!strings.Contains(out.String(), "\nSignature: XAdES by SERIALNUMBER=3880612445,CN=Temizlik Hizmetleri A.Ş.,C=IT, signed ") ||
		!strings.Contains(out.String(), ", VKN or TCKN 3880612445 (checked by the TR-SIG rules; -roots checks the chain of the certificate)\n") {
		t.Errorf("validate %s: code %d, %v\n%s", signed, code, err, out.String())
	}
	out.Reset()
	if _, err := validateCmd([]string{"-json", signed}, &out); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Signature map[string]any
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Signature["serialNumber"] != "3880612445" || report.Signature["qualified"] != nil {
		t.Errorf("validate -json %s: %+v, %v\n%s", signed, report, err, out.String())
	}
	for _, c := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{signed}, 0, []string{"UBLTR-02"}},
		{[]string{tampered}, 1, []string{"TR-SIG-02", "UBLTR-02"}},
		{[]string{"-roots", roots, signed}, 0, []string{"UBLTR-02"}},
		{[]string{"-roots", otherRoots, signed}, 1, []string{"TR-SIG-07", "UBLTR-02"}},
	} {
		code, got := runValidate(t, c.args...)
		ok := code == c.code && len(got) == len(c.want)
		for _, r := range c.want {
			ok = ok && got[r]
		}
		if !ok {
			t.Errorf("validate %v: code %d, findings %v", c.args, code, got)
		}
	}
	out.Reset()
	if _, err := validateCmd([]string{tampered}, &out); err != nil || !strings.Contains(out.String(), "\nSignature: not valid: xmldsig: the signature is not valid: the document does not match the signed digest\n") {
		t.Errorf("validate %s: %v\n%s", tampered, err, out.String())
	}
}

// TestFinvoice reads a Finvoice invoice with json, and checks it with
// validate: the schema of its version passes, FV-02 says that the EN 16931
// rules are not checked, and an unreadable value is reported.
func TestFinvoice(t *testing.T) {
	const name = "../../finvoice/testdata/invoice.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number  string
		Finland struct{ InvoiceTypeText string }
		Notes   []struct{ Content string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "2026-0412" || inv.Finland.InvoiceTypeText != "LASKU" ||
		len(inv.Notes) != 1 || !strings.Contains(inv.Notes[0].Content, "€") {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["FV-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: Finvoice 3.0\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<OriginCode>Original</OriginCode>", "<OriginCode>Draft</OriginCode>")
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["FV-02"] {
		t.Errorf("validate of an invalid origin code: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, `<InvoiceDate Format="CCYYMMDD">20261203<`, `<InvoiceDate Format="CCYYMMDD">20261303<`)
	if code, got := runValidate(t, bad); code != 1 || !got["FV-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestTEAPPSXML reads a TEAPPSXML document with json, an array for a
// batch of several invoices, and checks it with validate: the schema
// passes, TX-02 says that the EN 16931 rules are not checked, and an
// unreadable value is reported.
func TestTEAPPSXML(t *testing.T) {
	const name = "../../teappsxml/testdata/invoice.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Number  string
		Finland struct{ InvoiceTypeText string }
		Notes   []struct{ Content string }
	}
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || inv.Number != "2026-0412" || inv.Finland.InvoiceTypeText != "LASKU" ||
		len(inv.Notes) != 1 || !strings.Contains(inv.Notes[0].Content, "€") {
		t.Errorf("json %s: %+v, %v", name, inv, err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	block := string(data[bytes.Index(data, []byte("      <INVOICE>")):bytes.Index(data, []byte("    </INVOICES>"))])
	batch := mutated(t, name, "    </INVOICES>", block+"    </INVOICES>")
	out.Reset()
	if err := jsonCmd([]string{batch}, &out); err != nil {
		t.Fatal(err)
	}
	var invs []struct{ Number string }
	if err := json.Unmarshal(out.Bytes(), &invs); err != nil || len(invs) != 2 || invs[1].Number != "2026-0412" {
		t.Errorf("json %s: %+v, %v", batch, invs, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 1 || !got["TX-02"] {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: TEAPPSXML 3.0\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, `<INVOICE_TYPE UNTDID_CODE="380">00<`, `<INVOICE_TYPE UNTDID_CODE="380">10<`)
	if code, got := runValidate(t, bad); code != 1 || !got["XSD-TYPE"] || !got["TX-02"] {
		t.Errorf("validate of an invalid type: code %d, findings %v", code, got)
	}
	bad = mutated(t, name, "<DAY>03</DAY>", "<DAY>33</DAY>")
	if code, got := runValidate(t, bad); code != 1 || !got["TX-01"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
}

// TestEReporting reads an e-reporting report with json, and checks it with
// validate: the schema of the flux 10 and the rules of the PPF pass, and an
// unreadable date is reported, with the rule of the PPF on its format.
func TestEReporting(t *testing.T) {
	const name = "../../ereporting/testdata/transactions.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Document     struct{ ID, IssueDateTime string }
		Transactions struct {
			Invoices []struct{ ID, IssueDate, TaxExclusiveAmount string }
		}
		Payments *struct{}
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.Document.ID != "TR-2026-09-0001" ||
		rep.Document.IssueDateTime != "2026-10-11T09:30:00Z" || len(rep.Transactions.Invoices) != 2 ||
		rep.Transactions.Invoices[0].IssueDate != "2026-09-15" || rep.Transactions.Invoices[0].TaxExclusiveAmount != "950.00" ||
		rep.Payments != nil {
		t.Errorf("json %s: %+v, %v", name, rep, err)
	}

	code, got := runValidate(t, name)
	if code != 0 || len(got) != 0 {
		t.Errorf("validate %s: code %d, findings %v", name, code, got)
	}
	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), "Format: e-reporting (flux 10)\n") {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<DueDate>20261015</DueDate>", "<DueDate>2026-10-15</DueDate>")
	if code, got := runValidate(t, bad); code != 1 || len(got) != 2 || !got["ER-01"] || !got["F10-FACTURE-G1.09b"] {
		t.Errorf("validate of an unreadable date: code %d, findings %v", code, got)
	}
	// json reads the rest of a report whose values cannot all be read, and
	// warns about them.
	var warnings bytes.Buffer
	defer func(w io.Writer) { stderr = w }(stderr)
	stderr = &warnings
	out.Reset()
	if err := jsonCmd([]string{bad}, &out); err != nil || !strings.Contains(out.String(), `"TR-2026-09-0001"`) ||
		!strings.Contains(warnings.String(), `invalid date "2026-10-15"`) {
		t.Errorf("json of a report with an unreadable date: %v\n%s\n%s", err, out.String(), warnings.String())
	}
}

// TestCDAR reads a CDAR status with json, and checks it with validate: the
// Format line gives its syntax and its status, a reason outside the lists
// of the schematron BR-FR-CDV fails, with or without -fr.
func TestCDAR(t *testing.T) {
	const name = "../../cdar/testdata/UC3_F202500005_04-CDV-210_Refusee.xml"
	var out bytes.Buffer
	if err := jsonCmd([]string{name}, &out); err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID               string
		Acknowledgements []struct {
			Invoices []struct {
				InvoiceID, Code, Label string
				Details                []struct{ ReasonCode string }
			}
		}
	}
	if err := json.Unmarshal(out.Bytes(), &m); err != nil || len(m.Acknowledgements) != 1 || len(m.Acknowledgements[0].Invoices) != 1 {
		t.Fatalf("json %s: %+v, %v\n%s", name, m, err, out.String())
	}
	if st := m.Acknowledgements[0].Invoices[0]; st.InvoiceID != "F202500005" || st.Code != "210" || st.Label != "Refusée" ||
		len(st.Details) != 1 || st.Details[0].ReasonCode != "TX_TVA_ERR" {
		t.Errorf("json %s: %+v", name, st)
	}

	out.Reset()
	if code, err := validateCmd([]string{name}, &out); err != nil || code != 0 ||
		out.String() != "Format: CDAR D22B, status 210 Refusée\n0 error(s), 0 warning(s)\n" {
		t.Errorf("validate %s: code %d, %v\n%s", name, code, err, out.String())
	}
	out.Reset()
	var report struct{ Format string }
	if code, err := validateCmd([]string{"-json", name}, &out); err != nil || code != 0 ||
		json.Unmarshal(out.Bytes(), &report) != nil || report.Format != "CDAR D22B, status 210 Refusée" {
		t.Errorf("validate -json %s: code %d, %v\n%s", name, code, err, out.String())
	}
	bad := mutated(t, name, "<ram:ReasonCode>TX_TVA_ERR</ram:ReasonCode>", "<ram:ReasonCode>XXX</ram:ReasonCode>")
	for _, args := range [][]string{{bad}, {"-fr", bad}} {
		if code, got := runValidate(t, args...); code != 1 || len(got) != 2 || !got["BR-FR-CDV-CL-09_MDT-113"] || !got["BR-FR-CDV-CL-09_MDT-113_210"] {
			t.Errorf("validate %v: code %d, findings %v", args, code, got)
		}
	}
}

// TestSignCmd signs a hybrid invoice with keys and certificates in PEM
// files and checks the signature with validate -roots: trusted, it adds no
// error; against other roots, SIG-07 or SIG-09 makes validate fail.
func TestSignCmd(t *testing.T) {
	dir := t.TempDir()
	invoice := filepath.Join(dir, "invoice.pdf")
	if err := embed([]string{"-xml", "../../testdata/EN16931_Einfach.cii.xml", "-o", invoice, "../../testdata/host.pdf"}); err != nil {
		t.Fatal(err)
	}
	p := sigtest.New(t)
	cert, key := p.Leaf(t, sigtest.LeafOptions{QC: sigtest.QcSeal})
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, blocks ...*pem.Block) string {
		var b bytes.Buffer
		for _, bl := range blocks {
			if err := pem.Encode(&b, bl); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	keyPEM := write("key.pem", &pem.Block{Type: "PRIVATE KEY", Bytes: der})
	certPEM := write("cert.pem", &pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}, &pem.Block{Type: "CERTIFICATE", Bytes: p.Intermediate.Raw})
	roots := write("roots.pem", &pem.Block{Type: "CERTIFICATE", Bytes: p.Root.Raw})
	other := sigtest.New(t)
	otherRoots := write("other.pem", &pem.Block{Type: "CERTIFICATE", Bytes: other.Root.Raw})

	signed := filepath.Join(dir, "signed.pdf")
	if err := signCmd([]string{"-key", keyPEM, "-cert", certPEM, "-reason", "Facture", "-location", "Paris", "-o", signed, invoice}); err != nil {
		t.Fatal(err)
	}
	code, rules := runValidate(t, "-roots", roots, signed)
	if code != 0 || !rules["SIG-14"] {
		t.Errorf("validate -roots of a trusted signature: exit %d, rules %v", code, rules)
	}
	code, rules = runValidate(t, "-roots", otherRoots, signed)
	if code != 1 || !(rules["SIG-07"] || rules["SIG-09"]) {
		t.Errorf("validate -roots of an untrusted signature: exit %d, rules %v", code, rules)
	}

	certified := filepath.Join(dir, "certified.pdf")
	if err := signCmd([]string{"-key", keyPEM, "-cert", certPEM, "-certify", "1", "-hash", "sha384", "-o", certified, invoice}); err != nil {
		t.Fatal(err)
	}
	err = embed([]string{"-xml", "../../testdata/EN16931_Einfach.cii.xml", "-o", filepath.Join(dir, "x.pdf"), certified})
	if !errors.Is(err, zerechnung.ErrCertified) {
		t.Errorf("embed into a certified PDF: %v, want ErrCertified", err)
	}

	for _, args := range [][]string{
		{"-cert", certPEM, invoice},
		{"-key", keyPEM, invoice},
		{"-key", certPEM, "-cert", certPEM, invoice},
		{"-key", keyPEM, "-cert", keyPEM, invoice},
		{"-key", keyPEM, "-cert", certPEM, "-hash", "md5", invoice},
		{"-key", keyPEM, "-cert", certPEM, "-o", filepath.Join(dir, "y.pdf"), signed + ".missing"},
	} {
		if err := signCmd(args); err == nil {
			t.Errorf("sign %v: no error", args)
		}
	}
}

// TestFacturaeSigned reads and validates a signed Facturae invoice: json
// reads it, validate describes its signature, and -face requires it and
// checks it.
func TestFacturaeSigned(t *testing.T) {
	const name = "../../facturae/testdata/b2g.xml"
	doc, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	p := sigtest.New(t)
	now := time.Now()
	cert, key := p.Leaf(t, sigtest.LeafOptions{QC: sigtest.QcSignature, NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0)})
	data, err := facturae.Sign(doc, &facturae.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, p.Intermediate}, SigningTime: now.Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	signed := filepath.Join(dir, "signed.xml")
	tampered := filepath.Join(dir, "tampered.xml")
	if err := os.WriteFile(signed, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tampered, bytes.Replace(data, []byte("A0042"), []byte("A0043"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	roots := filepath.Join(dir, "roots.pem")
	otherRoots := filepath.Join(dir, "other.pem")
	if err := os.WriteFile(roots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.Root.Raw}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherRoots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: sigtest.New(t).Root.Raw}), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := jsonCmd([]string{signed}, &out); err != nil || !strings.Contains(out.String(), `"Number": "A0042"`) {
		t.Errorf("json of a signed Facturae: %v\n%s", err, out.String())
	}
	out.Reset()
	if code, err := validateCmd([]string{signed}, &out); err != nil || code != 0 ||
		!strings.Contains(out.String(), "\nSignature: XAdES by SERIALNUMBER=TINIT-RSSMRA80A01H501U,CN=Mario Rossi,C=IT, signed ") ||
		!strings.Contains(out.String(), ", role emisor, policy of Facturae v3.1, qualified certificate (integrity checked") {
		t.Errorf("validate %s: code %d, %v\n%s", signed, code, err, out.String())
	}
	out.Reset()
	if _, err := validateCmd([]string{"-json", signed}, &out); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Signature struct{ Role, Policy string }
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Signature.Role != "emisor" || report.Signature.Policy != facturae.PolicyIdentifier {
		t.Errorf("validate -json %s: %+v, %v\n%s", signed, report, err, out.String())
	}

	for _, c := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{name}, 0, []string{"FE-02"}},
		{[]string{"-face", name}, 1, []string{"ES-SIG-01", "FE-02"}},
		{[]string{"-face", signed}, 0, []string{"FE-02"}},
		{[]string{"-face", tampered}, 1, []string{"ES-SIG-02", "FE-02"}},
		{[]string{"-face", "-roots", roots, signed}, 0, []string{"FE-02"}},
		{[]string{"-face", "-roots", otherRoots, signed}, 1, []string{"ES-SIG-09", "FE-02"}},
	} {
		code, got := runValidate(t, c.args...)
		ok := code == c.code && len(got) == len(c.want)
		for _, r := range c.want {
			ok = ok && got[r]
		}
		if !ok {
			t.Errorf("validate %v: code %d, findings %v", c.args, code, got)
		}
	}
	out.Reset()
	if _, err := validateCmd([]string{tampered}, &out); err != nil || !strings.Contains(out.String(), "\nSignature: not valid: xmldsig: the signature is not valid: the document does not match the signed digest\n") {
		t.Errorf("validate %s: %v\n%s", tampered, err, out.String())
	}
}
