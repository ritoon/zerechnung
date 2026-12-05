package validate

import (
	"crypto/x509"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/internal/sigtest"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubltr"
)

const (
	ubltrCommercial  = "../ubltr/testdata/ticari.xml"   // TICARIFATURA, SATIS
	ubltrWithholding = "../ubltr/testdata/tevkifat.xml" // TICARIFATURA, TEVKIFAT
	ubltrExport      = "../ubltr/testdata/ihracat.xml"  // IHRACAT, ISTISNA
)

// readSignedUBLTR reads a UBL-TR test invoice, written by ubltr.Marshal
// with an empty UBL extension, and puts an element in place of its XML
// signature, which the schema requires there.
func readSignedUBLTR(t *testing.T, name string) string {
	t.Helper()
	doc := readXML(t, name)
	const empty = "<ext:ExtensionContent></ext:ExtensionContent>"
	if !strings.Contains(doc, empty) {
		t.Fatalf("%s: no empty UBL extension", name)
	}
	return strings.Replace(doc, empty, `<ext:ExtensionContent><x:Signature xmlns:x="urn:example"/></ext:ExtensionContent>`, 1)
}

// TestUBLTR checks valid UBL-TR invoices: whatever the rule sets, only the
// warning UBLTR-02 is reported, and the rules of UBL and EN 16931 do not
// apply.
func TestUBLTR(t *testing.T) {
	for _, tc := range []struct{ name, profile string }{
		{ubltrCommercial, "TICARIFATURA"}, {ubltrWithholding, "TICARIFATURA"}, {ubltrExport, "IHRACAT"},
	} {
		doc := []byte(readSignedUBLTR(t, tc.name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleUBLTRScope}) {
				t.Errorf("%s %+v: findings = %v", tc.name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/Invoice" || f.Line != 2 ||
				!strings.Contains(f.Message, "UBL-TR TR1.2 ("+tc.profile+") is not a CIUS of EN 16931") {
				t.Errorf("%s %+v: UBLTR-02 = %+v", tc.name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", tc.name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestUBLTRUnsigned checks an invoice written by ubltr.Marshal: the schema
// reports the UBL extension left empty for the signature, and only it.
func TestUBLTRUnsigned(t *testing.T) {
	r := XML([]byte(readXML(t, ubltrCommercial)), nil)
	if got := ruleIDs(r); !slices.Equal(got, []string{"XSD-MISSING", ruleUBLTRScope}) ||
		r.Findings[0].Path != "/Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent" {
		t.Errorf("findings = %v", r.Findings)
	}
}

// TestUBLTRFindings checks the schema, UBLTR-01 and the schematron of the
// GİB on altered copies of a valid UBL-TR invoice. Without the Schema rule
// set, only the rules of the schematron and UBLTR-02 are left.
func TestUBLTRFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		tr             []string // rules of the schematron
		path           string
	}{
		// UBL-TR requires the UUID that UBL 2.1 leaves optional…
		{"missing element", "<cbc:UUID>105C5F3D-3D11-5E16-A4B3-DA6E622A4577</cbc:UUID>\n", "",
			[]string{"XSD-MISSING"}, nil, "/Invoice"},
		// … and drops elements of UBL 2.1, such as the buyer reference.
		{"element of UBL 2.1", "<cbc:LineCountNumeric>", "<cbc:BuyerReference>B-1</cbc:BuyerReference><cbc:LineCountNumeric>",
			[]string{"XSD-UNEXPECTED"}, nil, "/Invoice/cbc:BuyerReference"},
		{"unreadable date", "<cbc:IssueDate>2026-11-20</cbc:IssueDate>", "<cbc:IssueDate>20.11.2026</cbc:IssueDate>",
			[]string{"XSD-TYPE", ruleUBLTRValue}, []string{"TimeCheck", "TimeCheck"}, "/Invoice/cbc:IssueDate"},
		{"unreadable amount", `<cbc:PayableAmount currencyID="TRY">24300.00<`, `<cbc:PayableAmount currencyID="TRY">24.300,00<`,
			[]string{"XSD-TYPE", ruleUBLTRValue}, []string{"decimalCheck"}, "/Invoice/cac:LegalMonetaryTotal/cbc:PayableAmount"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readSignedUBLTR(t, ubltrCommercial)
			if !strings.Contains(doc, c.old) {
				t.Fatalf("%q not found", c.old)
			}
			doc = strings.Replace(doc, c.old, c.new, 1)
			r := XML([]byte(doc), nil)
			if got := ruleIDs(r); !slices.Equal(got, slices.Concat(c.rules, c.tr, []string{ruleUBLTRScope})) {
				t.Fatalf("findings = %v", r.Findings)
			}
			if f := r.Findings[0]; f.Path != c.path || f.Severity != Error || f.Line == 0 {
				t.Errorf("first finding = %+v, want the path %s", f, c.path)
			}
			if r.Valid() {
				t.Error("valid")
			}
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), append(slices.Clone(c.tr), ruleUBLTRScope)) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestUBLTRSchematron checks that the rules of the UBL-TR schematron of the
// GİB apply whatever the rule sets, with their source and their Turkish
// messages, and those of an e-Arşiv invoice to the scenario EARSIVFATURA.
func TestUBLTRSchematron(t *testing.T) {
	doc := strings.Replace(readSignedUBLTR(t, ubltrCommercial), "<cbc:InvoiceTypeCode>SATIS<", "<cbc:InvoiceTypeCode>KOMISYONCU2<", 1)
	for _, opts := range []*Options{nil, {Rules: Schema}, {Rules: EN16931}, {Rules: Turkey}} {
		r := XML([]byte(doc), opts)
		if got := ruleIDs(r); !slices.Equal(got, []string{"InvoiceTypeCodeCheck", ruleUBLTRScope}) {
			t.Errorf("%+v: findings = %v", opts, r.Findings)
			continue
		}
		if f := r.Findings[0]; f.Source != SourceTR || f.Severity != Error || f.Path != "/Invoice" ||
			!strings.HasPrefix(f.Message, "Geçersiz cbc:InvoiceTypeCode elemanı değeri : 'KOMISYONCU2'") {
			t.Errorf("%+v: %+v", opts, f)
		}
	}
	earsiv := strings.Replace(readSignedUBLTR(t, ubltrCommercial), "<cbc:ProfileID>TICARIFATURA<", "<cbc:ProfileID>EARSIVFATURA<", 1)
	if r := XML([]byte(earsiv), nil); !slices.Equal(ruleIDs(r), []string{ruleUBLTRScope}) {
		t.Errorf("e-Arşiv: findings = %v", r.Findings)
	}
}

// TestCatalogTurkey checks that the Turkey rule set lists the rules of the
// UBL-TR schematron and those of ubltr.VerifySignature that XML reports
// once each, and that no other rule set lists them.
func TestCatalogTurkey(t *testing.T) {
	ids := map[string]int{}
	for _, r := range Catalog(Turkey) {
		ids[r.ID]++
	}
	for id, n := range ids {
		if n != 1 {
			t.Errorf("Catalog(Turkey) lists %s %d times", id, n)
		}
	}
	for _, id := range []string{"ProfileIDCheck", "InvoiceTypeCodeCheck", "TimeCheck", "XadesSignatureCheckForInvoice", ubltr.RuleSignatureInvalid, ubltr.RuleCertRevoked} {
		if ids[id] != 1 {
			t.Errorf("Catalog(Turkey) lacks %s", id)
		}
	}
	if len(ids) != 75+7 {
		t.Errorf("Catalog(Turkey): %d rules, want 75 of the schematron and 7 of the signature", len(ids))
	}
	for _, r := range Catalog(^RuleSet(0) &^ Turkey) {
		if ids[r.ID] > 0 {
			t.Errorf("%s is listed by another rule set", r.ID)
		}
	}
}

// TestUBLTRNotUBL checks that a UBL invoice whose customization identifier
// is not that of UBL-TR is still validated as UBL.
func TestUBLTRNotUBL(t *testing.T) {
	doc := strings.Replace(readSignedUBLTR(t, ubltrCommercial), "<cbc:CustomizationID>TR1.2<", "<cbc:CustomizationID>urn:cen.eu:en16931:2017<", 1)
	r := XML([]byte(doc), nil)
	if slices.Contains(ruleIDs(r), ruleUBLTRScope) || r.Valid() {
		t.Errorf("findings = %v", r.Findings)
	}
}

// TestParseUBLTR reads UBL-TR invoices with Parse, as ubltr.Parse, and not
// as ubl.Parse.
func TestParseUBLTR(t *testing.T) {
	doc := readSignedUBLTR(t, ubltrCommercial)
	inv, r, err := Parse([]byte(doc), nil)
	if err != nil || inv == nil || inv.Number != "ABC2026000000042" || inv.Turkey == nil || !slices.Equal(ruleIDs(r), []string{ruleUBLTRScope}) {
		t.Fatalf("Parse = %v, %v, %v", inv, r, err)
	}
	doc = strings.Replace(doc, "<cbc:IssueDate>2026-11-20</cbc:IssueDate>", "<cbc:IssueDate>20.11.2026</cbc:IssueDate>", 1)
	var ie *ubltr.IssuesError
	if inv, _, err := Parse([]byte(doc), nil); inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 {
		t.Errorf("Parse of an unreadable date = %v, %v", inv, err)
	}
}

func TestCatalogUBLTR(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "UBLTR-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleUBLTRValue, ruleUBLTRScope}) {
		t.Errorf("Catalog(Schema) UBLTR rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}

// TestUBLTRSeal checks the XML signature of signed UBL-TR invoices: XML
// verifies it whatever the rule sets, at Options.ReceivedAt and against
// Options.Trust, without reporting what it was given no data to check;
// Tree does not.
func TestUBLTRSeal(t *testing.T) {
	doc := []byte(readXML(t, ubltrCommercial))
	p := sigtest.New(t)
	cert, key := p.Leaf(t, sigtest.LeafOptions{SerialNumber: "1234567803"})
	signed, err := ubltr.Sign(doc, &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, p.Intermediate}, SigningTime: sigtest.Epoch})
	if err != nil {
		t.Fatal(err)
	}
	tampered := []byte(strings.Replace(string(signed), "Ödeme 30 gün", "Ödeme 60 gün", 1))
	received := sigtest.Epoch.Add(time.Hour)
	for _, c := range []struct {
		name string
		doc  []byte
		opts *Options
		want []string
	}{
		{"unsigned", doc, &Options{ReceivedAt: received}, []string{"XSD-MISSING", ruleUBLTRScope}},
		{"signed", signed, &Options{ReceivedAt: received}, []string{ruleUBLTRScope}},
		{"signed, rule set EN 16931", signed, &Options{Rules: EN16931, ReceivedAt: received}, []string{ruleUBLTRScope}},
		{"tampered", tampered, &Options{ReceivedAt: received}, []string{ruleUBLTRScope, ubltr.RuleSignatureInvalid}},
		{"received after the certificate expired", signed, &Options{ReceivedAt: cert.NotAfter.Add(time.Hour)}, []string{ruleUBLTRScope, ubltr.RuleCertInvalid}},
		{"signed after the reception", signed, &Options{Trust: TrustOptions{At: sigtest.Epoch.Add(-time.Hour)}}, []string{ruleUBLTRScope, ubltr.RuleSignedProperties}},
		{"trusted root", signed, &Options{ReceivedAt: received, Trust: TrustOptions{Roots: pool(p.Root)}}, []string{ruleUBLTRScope}},
		{"other root", signed, &Options{Trust: TrustOptions{Roots: pool(sigtest.New(t).Root), At: received}}, []string{ruleUBLTRScope, ubltr.RuleUntrustedCA}},
		{"revoked", signed, &Options{ReceivedAt: received, Trust: TrustOptions{CRLs: []*x509.RevocationList{p.CRL(t, received, sigtest.Epoch, false, cert)}}}, []string{ruleUBLTRScope, ubltr.RuleCertRevoked}},
	} {
		r := XML(c.doc, c.opts)
		if got := ruleIDs(r); !slices.Equal(got, c.want) {
			t.Errorf("%s: findings = %v, want %v", c.name, r.Findings, c.want)
		}
		for _, f := range r.Findings {
			if strings.HasPrefix(f.Rule, "TR-SIG-") && f.Source != SourceTRSeal {
				t.Errorf("%s: %s from %s", c.name, f.Rule, f.Source)
			}
		}
	}
	if got := ruleIDs(Tree(mustTree(t, tampered), nil)); !slices.Equal(got, []string{ruleUBLTRScope}) {
		t.Errorf("Tree of a tampered invoice: findings = %v", got)
	}
	// The Turkey rule set lists the rules of ubltr.VerifySignature that XML
	// reports.
	ids := map[string]bool{}
	for _, r := range Catalog(Turkey) {
		ids[r.ID] = true
	}
	for _, r := range ubltr.SignatureRules {
		if want := !slices.Contains(sealNotValidated, r.ID); ids[r.ID] != want {
			t.Errorf("Catalog(Turkey) lists %s: %v", r.ID, ids[r.ID])
		}
	}
	if len(sealNotValidated) != 4 {
		t.Errorf("sealNotValidated = %v", sealNotValidated)
	}
}
