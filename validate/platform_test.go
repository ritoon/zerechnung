package validate

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// TestPlatformFrance checks that Options.Platform applies the French rules
// whatever Rules and Auto: to an invoice whose seller is not in France, and
// with rule sets that leave France out.
func TestPlatformFrance(t *testing.T) {
	german := []byte(readXML(t, germanInvoice))
	for _, opts := range []Options{{}, {Auto: true}, {Rules: Default}, {Rules: Schema}} {
		if r := XML(german, &opts); findings(r, "BR-FR") != nil {
			t.Fatalf("%+v: French rules without Platform:\n%s", opts, r)
		}
		opts.Platform = true
		r := XML(german, &opts)
		if !r.Has("BR-FR-10_BT-30") || !r.Has("BR-FR-12_BT-49") || r.Valid() {
			t.Errorf("%+v: French rules not applied:\n%s", opts, r)
		}
		for _, f := range findings(r, "BR-FR") {
			if f.Source != SourceFR || f.Severity != Error {
				t.Errorf("%+v: %v is not a fatal French rule", opts, f)
			}
		}
	}
	if r := XML([]byte(readXML(t, frenchInvoice)), &Options{Platform: true}); len(r.Findings) != 0 {
		t.Errorf("French invoice:\n%s", r)
	}
}

// TestPlatformProfiles checks the profiles an approved platform admits: those
// of the FNFE-MPE package, BASIC WL according to RejectBasicWL.
func TestPlatformProfiles(t *testing.T) {
	doc := readXML(t, frenchInvoice)
	for _, c := range []struct {
		profile invoice.Profile
		opts    Options
		rule    string
		sev     Severity
	}{
		{invoice.ProfileMinimum, Options{Platform: true}, "FR-PROFILE-01", Error},
		{invoice.ProfileBasic, Options{Platform: true}, "FR-PROFILE-02", Error},
		{invoice.ProfileBasic, Options{Rules: Default | France}, "FR-PROFILE-02", Warning},
		{invoice.ProfileBasicWL, Options{Platform: true}, "", 0},
		{invoice.ProfileBasicWL, Options{Platform: true, RejectBasicWL: true}, "FR-PROFILE-03", Error},
		{invoice.ProfileEN16931, Options{Platform: true, RejectBasicWL: true}, "", 0},
		{invoice.ProfileExtended, Options{Platform: true, RejectBasicWL: true}, "", 0},
		{invoice.ProfileExtendedCTCFR, Options{Platform: true, RejectBasicWL: true}, "", 0},
	} {
		got := findings(XML(withProfile(t, doc, c.profile), &c.opts), "FR-PROFILE")
		if c.rule == "" {
			if len(got) != 0 {
				t.Errorf("%s %+v: unexpected %v", c.profile, c.opts, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Rule != c.rule || got[0].Severity != c.sev || got[0].Source != SourceFR {
			t.Errorf("%s %+v: got %v, want %s (%s)", c.profile, c.opts, got, c.rule, c.sev)
		}
	}
}

// platformStep returns the step of the explanatory note of the FNFE-MPE
// (v1.4.0, chapter 1) that reports findings of source: the schema (1), the
// rules of EN 16931 and of the profile (2), the French rules (3), the rules
// of Chorus Pro (4).
func platformStep(t *testing.T, source string) int {
	t.Helper()
	switch source {
	case SourceSyntax:
		return 1
	case SourceEN16931, SourceFacturX:
		return 2
	case SourceFR:
		return 3
	case SourceChorusPro:
		return 4
	}
	t.Fatalf("source %q outside the steps", source)
	return 0
}

// TestPlatformOrder checks that the report of an invoice that fails every
// step lists the findings in the order of the steps of the FNFE-MPE, in CII
// and in UBL.
func TestPlatformOrder(t *testing.T) {
	cii := readXML(t, frenchInvoice)
	for _, edit := range [][2]string{
		{"<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>380</ram:TypeCode><ram:Unknown>x</ram:Unknown>"}, // schema
		{"<ram:DuePayableAmount>292.75<", "<ram:DuePayableAmount>300.00<"},                                   // BR-CO-16
		{"<ram:ID>FA-2026-00042</ram:ID>", "<ram:ID>FA 2026 00042</ram:ID>"},                                 // BR-FR-02_BT-1
		{"<ram:BuyerReference>SERVICE-ACHATS</ram:BuyerReference>", ""},                                      // Chorus Pro service code
	} {
		if !strings.Contains(cii, edit[0]) {
			t.Fatalf("%q not found", edit[0])
		}
		cii = strings.Replace(cii, edit[0], edit[1], 1)
	}
	opts := &Options{Platform: true, Rules: Default | ChorusPro, PublicBuyer: PublicBuyer{ServiceCodeRequired: true}}
	r := XML([]byte(cii), opts)
	checkOrder(t, "CII", r, []string{"XSD-", "BR-CO-16", "BR-FR-02_BT-1", "CPRO-"})

	ubl, err := os.ReadFile("../internal/rules/fr/testdata/en16931.ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(string(ubl), "<cbc:PayableAmount currencyID=\"EUR\">292.75<", "<cbc:PayableAmount currencyID=\"EUR\">300.00<", 1)
	doc = strings.Replace(doc, "<cbc:ID>FA-2026-00042</cbc:ID>", "<cbc:ID>FA 2026 00042</cbc:ID>", 1)
	doc = strings.Replace(doc, "<cbc:InvoiceTypeCode>", "<cbc:Unknown>x</cbc:Unknown><cbc:InvoiceTypeCode>", 1)
	checkOrder(t, "UBL", XML([]byte(doc), &Options{Platform: true}), []string{"XSD-", "BR-CO-16", "BR-FR-02_BT-1"})
}

// checkOrder checks that the findings of r follow the steps of the FNFE-MPE,
// and that a finding of each rule of want (or of a rule that starts with it)
// is reported.
func checkOrder(t *testing.T, name string, r *Report, want []string) {
	t.Helper()
	step := 0
	for _, f := range r.Findings {
		s := platformStep(t, f.Source)
		if s < step {
			t.Errorf("%s: %s (step %d) after a finding of step %d:\n%s", name, f.Rule, s, step, r)
		}
		step = max(step, s)
	}
	for _, w := range want {
		if !slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Severity == Error && strings.HasPrefix(f.Rule, w) }) {
			t.Errorf("%s: no error %s:\n%s", name, w, r)
		}
	}
}

// TestPlatformCDAR checks that Platform changes nothing for a CDAR status
// and an e-reporting report, whose rules apply whatever the options.
func TestPlatformCDAR(t *testing.T) {
	for _, c := range []struct{ name, old, new string }{
		{"../cdar/testdata/UC2_F202500004_02-CDV-213_Rejetee.xml", ">DOUBLON<", ">XXX<"},
		{"../ereporting/testdata/transactions.xml", "<TypeCode>IN</TypeCode>", "<TypeCode>XX</TypeCode>"},
	} {
		data := readXML(t, c.name)
		if !strings.Contains(data, c.old) {
			t.Fatalf("%s: %q not found", c.name, c.old)
		}
		for _, d := range []string{data, strings.Replace(data, c.old, c.new, 1)} {
			want, got := XML([]byte(d), nil), XML([]byte(d), &Options{Platform: true})
			if want.String() != got.String() {
				t.Errorf("%s: Platform changes the report:\n%s\nwant:\n%s", c.name, got, want)
			}
		}
		if XML([]byte(strings.Replace(data, c.old, c.new, 1)), &Options{Platform: true}).Valid() {
			t.Errorf("%s: the broken document is valid", c.name)
		}
	}
}
