package dk

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// check returns the findings of the OIOUBL schematron on the document doc,
// an OIOUBL document or a variant of one, which may have lost its
// customization identifier.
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
		"invoice":    func() (any, error) { return invoice() },
		"creditNote": func() (any, error) { return creditNote() },
	} {
		if _, err := compiled(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestBases checks that the base documents of the mutation cases, which
// the stylesheets of the schematron run by Saxon-HE accept, get no
// finding.
func TestBases(t *testing.T) {
	for _, b := range bases {
		doc := load(t, b.file)
		if root, err := xmltree.Parse([]byte(doc)); err != nil || !IsOIOUBL(root) {
			t.Errorf("%s: not an OIOUBL document (%v)", b.file, err)
		}
		if r := check(t, []byte(doc)); len(r.Findings) > 0 {
			t.Errorf("%s: %v", b.file, r.Findings)
		}
	}
}

// TestExamples checks the examples of invoices and credit notes of the
// archive of the schematron (FX_DK, conformance/fetch.sh), which the
// stylesheets of the schematron run by Saxon-HE accept: no finding.
func TestExamples(t *testing.T) {
	name := os.Getenv("FX_DK")
	if name == "" {
		t.Skip("FX_DK not set (conformance/fetch.sh)")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if path.Dir(f.Name) != "Eksempelfiler" || !strings.HasSuffix(f.Name, ".xml") {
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
		if !IsOIOUBL(root) {
			continue
		}
		n++
		r := &rules.Report{}
		Check(&rules.Checker{Report: r}, root)
		if len(r.Findings) > 0 {
			t.Errorf("%s: %v", f.Name, r.Findings)
		}
	}
	// OIOUBL_Invoice_v2p2.xml, OIOUBL_InvoiceCerticate.xml,
	// OIOUBL_Invoice_UBLExtensions_v2p2.xml, OIOUBL_CreditNote_v2p2.xml and
	// OIOUBL_CreditNoteCertificate.xml.
	if n != 5 {
		t.Errorf("%d OIOUBL invoices and credit notes, want 5", n)
	}
}

func TestIsOIOUBL(t *testing.T) {
	const ns = ` xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"`
	for _, c := range []struct {
		doc  string
		want bool
	}{
		{`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"` + ns + `><cbc:CustomizationID>OIOUBL-2.1</cbc:CustomizationID></Invoice>`, true},
		{`<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"` + ns + `><cbc:CustomizationID> OIOUBL-2.02 </cbc:CustomizationID></CreditNote>`, true},
		{`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"` + ns + `><cbc:CustomizationID>OIOUBL-9</cbc:CustomizationID></Invoice>`, true},
		{`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"` + ns + `><cbc:CustomizationID>urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0</cbc:CustomizationID></Invoice>`, false},
		{`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"` + ns + `><cbc:ID>OIOUBL-2.1</cbc:ID></Invoice>`, false},
		{`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"><CustomizationID>OIOUBL-2.1</CustomizationID></Invoice>`, false},
		{`<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"` + ns + `><cbc:CustomizationID>OIOUBL-2.1</cbc:CustomizationID></CreditNote>`, false},
		{`<Order xmlns="urn:oasis:names:specification:ubl:schema:xsd:Order-2"` + ns + `><cbc:CustomizationID>OIOUBL-2.1</cbc:CustomizationID></Order>`, false},
	} {
		root, err := xmltree.Parse([]byte(c.doc))
		if err != nil {
			t.Fatal(err)
		}
		if got := IsOIOUBL(root); got != c.want {
			t.Errorf("%s: %v, want %v", c.doc, got, c.want)
		}
	}
	if IsOIOUBL(nil) {
		t.Error("nil: true")
	}
}

// TestCatalog checks the catalog: one entry per identifier, the severity
// of its prefix, and every assertion that a rule of the schematrons
// reaches, those of the abstract rules that no rule extends left out.
func TestCatalog(t *testing.T) {
	cat := Catalog()
	seen := map[string]bool{}
	for _, r := range cat {
		if seen[r.ID] {
			t.Errorf("%s listed twice", r.ID)
		}
		seen[r.ID] = true
		if want := strings.HasPrefix(r.ID, "W-"); (r.Severity == rules.Warning) != want || r.Severity != rules.Warning && r.Severity != rules.Error {
			t.Errorf("%s: severity %v", r.ID, r.Severity)
		}
		if r.Description == "" || strings.Contains(r.Description, "%") && !strings.Contains(r.Description, "% ") {
			t.Errorf("%s: description %q", r.ID, r.Description)
		}
	}
	reached := map[string]bool{}
	for _, d := range []*document{&invoiceSchema, &creditNoteSchema} {
		for _, p := range d.patterns {
			for _, r := range p.Rules {
				for _, a := range expand(r).Asserts {
					reached[a.ID] = true
				}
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
	// Every assertion of the files is reached or belongs to an abstract
	// rule that no rule extends.
	all := 0
	for _, body := range abstractRules {
		all += countAsserts(body)
	}
	for _, d := range []*document{&invoiceSchema, &creditNoteSchema} {
		for _, p := range d.patterns {
			for _, r := range p.Rules {
				all += countAsserts(r.Body)
			}
		}
	}
	// The XSLT instructions replaced by an assertion are counted once
	// in assertionCount: F-INV171 in the invoice, W-LIB223 in an
	// abstract rule.
	if all != assertionCount {
		t.Errorf("%d assertions in the tables, the files have %d", all, assertionCount)
	}
}

func countAsserts(body []part) int {
	n := 0
	for _, p := range body {
		if p.Assert != nil {
			n++
		}
	}
	return n
}
