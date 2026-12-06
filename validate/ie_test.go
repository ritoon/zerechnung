package validate

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// The invoices of internal/rules/ie: a purchase order based Peppol BIS
// Billing 3.0 invoice in UBL to an Irish local authority, which follows the
// CIUS of the Irish local government, and the CII invoice that cii.Marshal
// writes from it.
var irishInvoices = []string{
	"../internal/rules/ie/testdata/ie.ubl.xml",
	"../internal/rules/ie/testdata/ie.cii.xml",
}

// The electricity bills of internal/rules/ie: a Peppol BIS Billing 3.0
// invoice in UBL to an Irish local authority, without purchase order, which
// follows the CIUS of the Irish local government for invoices without
// purchase order, and the CII invoice that cii.Marshal writes from it.
var irishBills = []string{
	"../internal/rules/ie/testdata/ie.nonpo.ubl.xml",
	"../internal/rules/ie/testdata/ie.nonpo.cii.xml",
}

// TestIrishInvoices checks the invoices to an Irish local authority with
// every rule set that applies to them: they are Peppol invoices, and pass
// the rules of the CIUS of the local government that they follow too.
func TestIrishInvoices(t *testing.T) {
	for _, file := range irishInvoices {
		doc := []byte(readXML(t, file))
		for _, opts := range []*Options{nil, {Auto: true}, {Rules: Default | LGMA}, {Rules: Default | LGMA | Peppol}} {
			r := XML(doc, opts)
			if r.Profile != invoice.ProfilePeppol || len(r.Findings) > 0 {
				t.Errorf("%s (%+v): profile %s\n%s", file, opts, r.Profile, r)
			}
		}
	}
	for _, file := range irishBills {
		doc := []byte(readXML(t, file))
		for _, opts := range []*Options{nil, {Auto: true}, {Rules: Default | LGMANonPO}, {Rules: Default | LGMANonPO | Peppol}} {
			r := XML(doc, opts)
			if r.Profile != invoice.ProfilePeppol || len(r.Findings) > 0 {
				t.Errorf("%s (%+v): profile %s\n%s", file, opts, r.Profile, r)
			}
		}
	}
}

// TestLGMARuleSet checks when the rules of the CIUS of the Irish local
// government apply: when the LGMA rule set is selected, but neither
// because the invoice is a Peppol one nor with Auto for a seller in
// Ireland, as nothing in the invoice tells that the buyer is a local
// authority. A Peppol invoice that gives a buyer reference instead of the
// purchase order number passes the Peppol rules, not BR-IE-2.
func TestLGMARuleSet(t *testing.T) {
	const orderRef = "<cac:OrderReference>\n    <cbc:ID>PO-2026-004417</cbc:ID>\n  </cac:OrderReference>\n"
	doc := readXML(t, irishInvoices[0])
	if !strings.Contains(doc, orderRef) {
		t.Fatal("no BT-13")
	}
	noOrder := []byte(strings.Replace(doc, orderRef, "<cbc:BuyerReference>4417</cbc:BuyerReference>\n", 1))
	for _, c := range []struct {
		name string
		opts *Options
		want []string
	}{
		{"Peppol", nil, nil},
		{"Auto", &Options{Auto: true}, nil},
		{"LGMA", &Options{Rules: Default | LGMA}, []string{"BR-IE-2"}},
		{"schema and LGMA", &Options{Rules: Schema | LGMA}, []string{"BR-IE-2"}},
	} {
		var got []string
		for _, f := range XML(noOrder, c.opts).Findings {
			got = append(got, f.Rule)
			if f.Source != SourceIE && strings.HasPrefix(f.Rule, "BR-IE-") {
				t.Errorf("%s: %s from %s", c.name, f.Rule, f.Source)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v", c.name, got, c.want)
		}
	}
}

// TestCatalogLGMA checks that the LGMA rule set lists the 14 rules of the
// CIUS of the Irish local government, and that no other rule set lists
// them.
func TestCatalogLGMA(t *testing.T) {
	want := []string{"BR-IE-2", "BR-IE-3", "BR-IE-4", "BR-IE-8", "BR-IE-19", "BR-IE-20", "BR-IE-21", "BR-IE-24", "BR-IE-25", "BR-IE-28", "BR-IE-32", "BR-IE-33", "BR-IE-34", "BR-IE-35"}
	var ids []string
	for _, r := range Catalog(LGMA) {
		ids = append(ids, r.ID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("Catalog(LGMA) = %v", ids)
	}
	for _, r := range Catalog(^RuleSet(0) &^ LGMA &^ LGMANonPO) {
		if strings.HasPrefix(r.ID, "BR-IE-") {
			t.Errorf("%s is listed outside the LGMA rule sets", r.ID)
		}
	}
}

// TestLGMANonPORuleSet checks when the rules of the CIUS of the Irish
// local government for invoices without purchase order apply: when the
// LGMANonPO rule set is selected, and neither because the invoice is a
// Peppol one nor with Auto. An electricity bill without MPRN fails its
// BR-IE-2, from SourceIENonPO; the LGMA rule set reports its own BR-IE-2,
// from SourceIE, on a bill that follows the CIUS without purchase order.
func TestLGMANonPORuleSet(t *testing.T) {
	const mprn = "<cac:AdditionalDocumentReference>\n    <cbc:ID>10012345678</cbc:ID>\n    <cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>\n  </cac:AdditionalDocumentReference>\n"
	bill := readXML(t, irishBills[0])
	if !strings.Contains(bill, mprn) {
		t.Fatal("no BT-18")
	}
	noMPRN := []byte(strings.Replace(bill, mprn, "", 1))
	for _, c := range []struct {
		name   string
		doc    []byte
		opts   *Options
		want   []string
		source string
	}{
		{"Peppol", noMPRN, nil, nil, ""},
		{"Auto", noMPRN, &Options{Auto: true}, nil, ""},
		{"LGMANonPO", noMPRN, &Options{Rules: Default | LGMANonPO}, []string{"BR-IE-2"}, SourceIENonPO},
		{"schema and LGMANonPO", noMPRN, &Options{Rules: Schema | LGMANonPO}, []string{"BR-IE-2"}, SourceIENonPO},
		{"LGMA", []byte(bill), &Options{Rules: Default | LGMA}, []string{"BR-IE-2"}, SourceIE},
		{"LGMANonPO with the MPRN", []byte(bill), &Options{Rules: Default | LGMANonPO}, nil, ""},
	} {
		var got []string
		for _, f := range XML(c.doc, c.opts).Findings {
			got = append(got, f.Rule)
			if f.Source != c.source {
				t.Errorf("%s: %s from %s, want %s", c.name, f.Rule, f.Source, c.source)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v", c.name, got, c.want)
		}
	}
}

// TestCatalogLGMANonPO checks that the LGMANonPO rule set lists the 16
// rules of the CIUS of the Irish local government for invoices without
// purchase order, with their own texts where they differ from those of the
// LGMA rule set.
func TestCatalogLGMANonPO(t *testing.T) {
	want := []string{"BR-IE-2", "BR-IE-3", "BR-IE-4", "BR-IE-5", "BR-IE-7", "BR-IE-8", "BR-IE-9", "BR-IE-12", "BR-IE-19", "BR-IE-20", "BR-IE-21", "BR-IE-22", "BR-IE-24", "BR-IE-25", "BR-IE-28", "BR-IE-35"}
	texts := map[string]string{}
	var ids []string
	for _, r := range Catalog(LGMANonPO) {
		ids = append(ids, r.ID)
		texts[r.ID] = r.Description
	}
	if !slices.Equal(ids, want) {
		t.Errorf("Catalog(LGMANonPO) = %v", ids)
	}
	for _, r := range Catalog(LGMA) {
		if t2, ok := texts[r.ID]; ok && (t2 == r.Description) == (r.ID == "BR-IE-2" || r.ID == "BR-IE-3" || r.ID == "BR-IE-8") {
			t.Errorf("%s: %q in LGMA, %q in LGMANonPO", r.ID, r.Description, t2)
		}
	}
}
