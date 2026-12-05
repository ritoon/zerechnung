package validate

import (
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
)

// The invoices of internal/rules/al: an Albanian electronic invoice in UBL
// between two taxpayers, and the CII invoice that cii.Marshal writes from
// it.
const (
	albanianUBL = "../internal/rules/al/testdata/al.ubl.xml"
	albanianCII = "../internal/rules/al/testdata/al.cii.xml"
)

// TestAlbanianInvoices checks the Albanian invoices with every rule set
// that applies to them: they are EN 16931 invoices, and pass the Albanian
// rules too. The CII invoice gets FX-PROFILE-02 from the Factur-X rules,
// whose profiles do not include the Albanian specification: it passes
// without them.
func TestAlbanianInvoices(t *testing.T) {
	ubl := []byte(readXML(t, albanianUBL))
	for _, opts := range []*Options{nil, {Auto: true}, {Rules: Default | Albania}, {Rules: Schema | Albania}} {
		r := XML(ubl, opts)
		if r.Profile != invoice.ProfileEN16931 || len(r.Findings) > 0 {
			t.Errorf("UBL (%+v): profile %s\n%s", opts, r.Profile, r)
		}
	}
	cii := []byte(readXML(t, albanianCII))
	for _, opts := range []*Options{{Rules: Schema | EN16931}, {Rules: Schema | EN16931, Auto: true}, {Rules: Schema | EN16931 | Albania}} {
		r := XML(cii, opts)
		if r.Profile != invoice.ProfileEN16931 || len(r.Findings) > 0 {
			t.Errorf("CII (%+v): profile %s\n%s", opts, r.Profile, r)
		}
	}
	var got []string
	for _, f := range XML(cii, nil).Findings {
		got = append(got, f.Rule)
	}
	if want := []string{"FX-PROFILE-02"}; !slices.Equal(got, want) {
		t.Errorf("CII with the default rule sets: findings %v, want %v", got, want)
	}
}

// TestAlbaniaRuleSet checks when the Albanian rules apply: whatever the
// rule sets when BT-24 gives the Albanian specification, with Auto for a
// seller in Albania, or when the Albania rule set is selected; not to an
// invoice that declares EN 16931 only otherwise.
func TestAlbaniaRuleSet(t *testing.T) {
	const note = "  <cbc:Note>IssueDateTime: 10:15:42</cbc:Note>\n  <cbc:Note>OperatorCode: ab123cd456</cbc:Note>\n  <cbc:Note>BusinUnitCode: bu123ab456</cbc:Note>\n  <cbc:Note>FIC: 6b2f4c1e-8d3a-4e5b-9c7d-0a1b2c3d4e5f</cbc:Note>\n  <cbc:Note>IIC: 3f9a1c2b4d5e6f708192a3b4c5d6e7f8</cbc:Note>\n"
	const urn = "urn:cen.eu:en16931:2017#compliant#urn:akshi.al:2019:1.0"
	doc := readXML(t, albanianUBL)
	if !strings.Contains(doc, note) || !strings.Contains(doc, urn) {
		t.Fatal("no notes or no Albanian specification")
	}
	noNote := strings.Replace(doc, note, "", 1)
	en := strings.Replace(noNote, urn, "urn:cen.eu:en16931:2017", 1)
	for _, c := range []struct {
		name string
		doc  string
		opts *Options
		want []string
	}{
		{"Albanian specification", noNote, nil, []string{"AL-09"}},
		{"Albanian specification, schema only", noNote, &Options{Rules: Schema}, []string{"AL-09"}},
		{"EN 16931", en, nil, nil},
		{"EN 16931, Auto", en, &Options{Auto: true}, []string{"AL-09"}},
		{"EN 16931, Albania", en, &Options{Rules: Default | Albania}, []string{"AL-09"}},
	} {
		var got []string
		for _, f := range XML([]byte(c.doc), c.opts).Findings {
			got = append(got, f.Rule)
			if f.Source != SourceAL && strings.HasPrefix(f.Rule, "AL-") {
				t.Errorf("%s: %s from %s", c.name, f.Rule, f.Source)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v", c.name, got, c.want)
		}
	}
}

// TestCatalogAlbania checks that the Albania rule set lists the 11 Albanian
// rules, and that no other rule set lists them.
func TestCatalogAlbania(t *testing.T) {
	want := []string{"AL-01", "AL-02", "AL-03", "AL-04", "AL-05", "AL-06", "AL-07", "AL-08", "AL-09", "AL-10", "AL-11"}
	var ids []string
	for _, r := range Catalog(Albania) {
		ids = append(ids, r.ID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("Catalog(Albania) = %v", ids)
	}
	for _, r := range Catalog(^RuleSet(0) &^ Albania) {
		if strings.HasPrefix(r.ID, "AL-") {
			t.Errorf("%s is listed outside the Albania rule set", r.ID)
		}
	}
}
