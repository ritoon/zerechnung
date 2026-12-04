package validate

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// ksefInvoice is a fictitious invoice FA(3) of package ksef: a domestic sale
// with a factor.
const ksefInvoice = "../ksef/testdata/sprzedaz.xml"

// TestKSeF checks the invoices FA(3) of package ksef: whatever the rule
// sets, only the warning KSF-02 is reported.
func TestKSeF(t *testing.T) {
	names, err := filepath.Glob("../ksef/testdata/*.xml")
	if err != nil || len(names) < 6 {
		t.Fatalf("invoices %v: %v", names, err)
	}
	for _, name := range names {
		doc := []byte(readXML(t, name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
			{Profile: invoice.ProfileEN16931},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleKSFScope}) {
				t.Errorf("%s %+v: findings = %v", name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/Faktura" || f.Line != 2 ||
				!strings.Contains(f.Message, "the structured invoice FA(3) of the KSeF is not a syntax of EN 16931") {
				t.Errorf("%s %+v: KSF-02 = %+v", name, opts, f)
			}
			want := invoice.ProfileUnknown
			if opts != nil {
				want = opts.Profile
			}
			if !r.Valid() || r.Profile != want {
				t.Errorf("%s %+v: valid = %v, profile = %v", name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestKSeFFindings checks the schema and KSF-01 on altered copies of an
// invoice FA(3). Without the Schema rule set, only KSF-02 is left.
func TestKSeFFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value outside its list", "<RodzajFaktury>VAT</RodzajFaktury>", "<RodzajFaktury>FV</RodzajFaktury>",
			[]string{"XSD-TYPE", ruleKSFScope}, "/Faktura/Fa/RodzajFaktury"},
		{"missing element", "<P_2>FV/2026/02/0017</P_2>", "",
			[]string{"XSD-MISSING", ruleKSFScope}, "/Faktura/Fa"},
		{"unreadable date", "<P_6>2026-02-13</P_6>", "<P_6>13.02.2026</P_6>",
			[]string{"XSD-TYPE", ruleKSFValue, ruleKSFScope}, "/Faktura/Fa/P_6"},
		{"unreadable amount", "<P_15>19175.00</P_15>", "<P_15>19 175,00</P_15>",
			[]string{"XSD-TYPE", ruleKSFValue, ruleKSFScope}, "/Faktura/Fa/P_15"},
		{"unreadable indicator", "<P_18A>1</P_18A>", "<P_18A>tak</P_18A>",
			[]string{"XSD-TYPE", ruleKSFValue, ruleKSFScope}, "/Faktura/Fa/Adnotacje/P_18A"},
		{"NIP without its pattern", "<NIP>7771002006</NIP>", "<NIP>0771002006</NIP>",
			[]string{"XSD-TYPE", ruleKSFScope}, "/Faktura/Podmiot2/DaneIdentyfikacyjne/NIP"},
		{"net amount without its VAT amount", "<P_14_2>40.00</P_14_2>", "",
			[]string{"XSD-MISSING", ruleKSFScope}, "/Faktura/Fa"},
		{"two identifiers of the buyer", "<NIP>7771002006</NIP>", "<NIP>7771002006</NIP><BrakID>1</BrakID>",
			[]string{"XSD-UNEXPECTED", ruleKSFScope}, "/Faktura/Podmiot2/DaneIdentyfikacyjne/BrakID"},
		{"unknown element", "<P_1M>", "<extra/><P_1M>",
			[]string{"XSD-UNEXPECTED", ruleKSFScope}, "/Faktura/Fa/extra"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, ksefInvoice)
			if !strings.Contains(doc, c.old) {
				t.Fatalf("%q not found", c.old)
			}
			doc = strings.Replace(doc, c.old, c.new, 1)
			r := XML([]byte(doc), nil)
			if got := ruleIDs(r); !slices.Equal(got, c.rules) {
				t.Fatalf("findings = %v", r.Findings)
			}
			if f := r.Findings[0]; f.Path != c.path || f.Severity != Error || f.Line == 0 {
				t.Errorf("first finding = %+v, want the path %s", f, c.path)
			}
			if r.Valid() {
				t.Error("valid")
			}
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleKSFScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestKSeFContent checks that the content rules of the brochure FA(3) are
// reported whatever the rule sets, with the source KSeF, the warnings
// leaving the invoice valid.
func TestKSeFContent(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rule           string
		valid          bool
	}{
		{"subordinate unit without Podmiot3", "<JST>2</JST>", "<JST>1</JST>", "KSF-03", true},
		{"exempt sale without P_19", "<P_19>1</P_19>\n\t\t\t\t<P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A>", "<P_19N>1</P_19N>", "KSF-12", false},
	} {
		doc := readXML(t, ksefInvoice)
		if !strings.Contains(doc, c.old) {
			t.Fatalf("%s: %q not found", c.name, c.old)
		}
		doc = strings.Replace(doc, c.old, c.new, 1)
		for _, opts := range []*Options{nil, {Rules: Schema}, {Rules: EN16931 | France}} {
			r := XML([]byte(doc), opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{c.rule, ruleKSFScope}) {
				t.Errorf("%s %+v: findings = %v", c.name, opts, r.Findings)
				continue
			}
			if f := r.Findings[0]; f.Source != SourceKSeF || f.Line == 0 || r.Valid() != c.valid {
				t.Errorf("%s %+v: %+v, valid = %v", c.name, opts, f, r.Valid())
			}
		}
	}
}

func TestCatalogKSeF(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "KSF-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	want := []string{ruleKSFValue, ruleKSFScope}
	for i := 3; i <= 20; i++ {
		want = append(want, fmt.Sprintf("KSF-%02d", i))
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, want) {
		t.Errorf("Catalog(Schema) KSF rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
