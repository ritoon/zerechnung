package validate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// The CIUS-RS invoices of internal/rules/rs, written for its tests: an
// invoice to a user of public funds in RSD, a credit note to an individual,
// and a final invoice in EUR with the VAT breakdown in RSD and the Serbian
// extension.
var ciusRSInvoices = []string{
	"../internal/rules/rs/testdata/rs.ubl.xml",
	"../internal/rules/rs/testdata/rs-cn.ubl.xml",
	"../internal/rules/rs/testdata/rs-eur.ubl.xml",
}

// TestCIUSRS checks the CIUS-RS invoices of internal/rules/rs with the rule
// sets that apply to them: the Serbian rules apply to a CIUS-RS invoice
// whatever the rule sets, along with the rules of EN 16931. The invoice and
// the credit note in RSD pass both. The invoice in EUR passes the Serbian
// rules; the rules of EN 16931 count its VAT breakdown in RSD (BG-E7 of the
// Serbian specification) with the one in EUR (BR-S-08), and warn of its UBL
// extension (UBL-CR-001), as the schematron of CEN does.
func TestCIUSRS(t *testing.T) {
	for i, file := range ciusRSInvoices {
		doc := readXML(t, file)
		for _, opts := range []*Options{nil, {Auto: true}, {Rules: Schema | EN16931}, {Rules: Schema}} {
			r := XML([]byte(doc), opts)
			if r.Profile != invoice.ProfileCIUSRS {
				t.Errorf("%s (%+v): profile %s", file, opts, r.Profile)
			}
			var got []string
			for _, f := range r.Findings {
				got = append(got, f.Rule)
				if f.Source == SourceRS {
					t.Errorf("%s (%+v): %s", file, opts, f)
				}
			}
			var want []string
			if i == 2 && (opts == nil || opts.Auto || opts.Rules&EN16931 != 0) {
				want = []string{"BR-S-08", "UBL-CR-001"}
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s (%+v): %v, want %v\n%s", file, opts, got, want, r)
			}
		}
	}
}

// TestCIUSRSFindings checks the source and severity of the findings of the
// Serbian rules through package validate: errors for the requirements of
// the specification and of the SEF, warnings for what the SEF does not
// reject.
func TestCIUSRSFindings(t *testing.T) {
	for _, c := range []struct {
		file     int
		old, new string
		opts     *Options
		rule     string
		severity Severity
	}{
		// RS-05: an invoice with standard-rated lines states the VAT
		// point date code (BT-8).
		{0, "<cbc:DescriptionCode>35</cbc:DescriptionCode>", "", nil, "RS-05", Error},
		{0, "<cbc:DescriptionCode>35</cbc:DescriptionCode>", "", &Options{Rules: Schema}, "RS-05", Error},
		// RS-14: a JBKJS has five digits.
		{0, "<cbc:ID>JBKJS:12345</cbc:ID>", "<cbc:ID>JBKJS:1234</cbc:ID>", nil, "RS-14", Error},
		// RS-20: the VAT status of the seller is missing.
		{1, "<cbc:ID>RS-VAT-STATUS</cbc:ID>", "<cbc:ID>FRE</cbc:ID>", nil, "RS-20", Warning},
		// RS-34: an invoice in another currency states its VAT total and
		// breakdown in RSD.
		{2, `<cbc:TaxAmount currencyID="RSD">23440.00</cbc:TaxAmount>`, `<cbc:TaxAmount currencyID="EUR">23440.00</cbc:TaxAmount>`, nil, "RS-34", Error},
	} {
		doc := readXML(t, ciusRSInvoices[c.file])
		if !strings.Contains(doc, c.old) {
			t.Fatalf("%q not found", c.old)
		}
		r := XML([]byte(strings.Replace(doc, c.old, c.new, 1)), c.opts)
		f := slices.DeleteFunc(slices.Clone(r.Findings), func(x Finding) bool { return x.Source != SourceRS })
		if len(f) != 1 || f[0].Rule != c.rule || f[0].Severity != c.severity {
			t.Errorf("%q → %q (%+v): want %s\n%s", c.old, c.new, c.opts, c.rule, r)
		}
	}
}

// TestSerbiaOption checks that the Serbia rule set applies to an invoice
// that does not declare the CIUS-RS when it is selected, and not otherwise:
// the French invoice is a CII invoice, which the CIUS-RS does not define.
func TestSerbiaOption(t *testing.T) {
	doc := []byte(readXML(t, frenchInvoice))
	for _, c := range []struct {
		opts *Options
		want bool
	}{
		{nil, false},
		{&Options{Auto: true}, false},
		{&Options{Rules: Default | Croatia}, false},
		{&Options{Rules: Default | Serbia}, true},
	} {
		r := XML(doc, c.opts)
		if got := slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Rule == "RS-01" }); got != c.want {
			t.Errorf("%+v: RS-01 reported %v, want %v\n%s", c.opts, got, c.want, r)
		}
	}
}

// TestCatalogSerbia checks that the Serbia rule set lists the 38 rules of
// the CIUS-RS once each.
func TestCatalogSerbia(t *testing.T) {
	ids := map[string]int{}
	for _, r := range Catalog(Serbia) {
		ids[r.ID]++
	}
	for id, n := range ids {
		if n != 1 {
			t.Errorf("Catalog(Serbia) lists %s %d times", id, n)
		}
	}
	for _, id := range []string{"RS-01", "RS-05", "RS-20", "RS-34", "RS-38"} {
		if ids[id] != 1 {
			t.Errorf("Catalog(Serbia) lacks %s", id)
		}
	}
	if len(ids) != 38 {
		t.Errorf("Catalog(Serbia): %d rules, want 38", len(ids))
	}
}

// TestCIUSRSExamples checks the examples of the SEF (FX_RS, the directory
// of conformance/fetch.sh; not copied into the repository, as their licence
// forbids derivatives) with the Serbian rules: none states the VAT status
// of the seller (RS-20, a warning), most give no postcode to the buyer
// (RS-27, a warning). The invoice with an exemption has the placeholder
// exemption code of the specification (RS-31), and the invoice with a
// discount, written before version 3.14 of the SEF, has a delivery date
// after its issue date (RS-10).
func TestCIUSRSExamples(t *testing.T) {
	dir := os.Getenv("FX_RS")
	if dir == "" {
		t.Skip("FX_RS not set (conformance/fetch.sh)")
	}
	postcode := []string{
		"Faktura.xml",
		"Faktura_sa_anuliranjem.xml",
		"Faktura_sa_popustom.xml",
		"Faktura_sa_prilogom.xml",
		"Faktura_sa_valutom.xml",
		"Faktura_za_javnu_nabavku.xml",
		"Fiskalizacija_promet_prodaja.xml",
		"Konacna_faktura.xml",
		"Konacna_faktura_sa_valutom.xml",
	}
	errs := map[string][]string{
		"Faktura_sa_oslobodjenjem_od_PDV-a.xml": {"RS-31"},
		"Faktura_sa_popustom.xml":               {"RS-10"},
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 17 {
		t.Errorf("%d examples, want 17", len(files))
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(file)
		r := XML(data, nil)
		if r.Profile != invoice.ProfileCIUSRS {
			t.Errorf("%s: profile %s", name, r.Profile)
		}
		var errors, warnings []string
		for _, x := range r.Findings {
			switch {
			case x.Source != SourceRS:
			case x.Severity == Error:
				errors = append(errors, x.Rule)
			default:
				warnings = append(warnings, x.Rule)
			}
		}
		slices.Sort(warnings)
		want := []string{"RS-20"}
		if slices.Contains(postcode, name) {
			want = append(want, "RS-27")
		}
		if !slices.Equal(warnings, want) {
			t.Errorf("%s: Serbian warnings %v, want %v", name, warnings, want)
		}
		if !slices.Equal(errors, errs[name]) {
			t.Errorf("%s: Serbian errors %v, want %v", name, errors, errs[name])
		}
	}
}
