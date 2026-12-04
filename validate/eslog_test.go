package validate

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/eslog"
	"github.com/ritoon/zerechnung/invoice"
)

const (
	eslogInvoice    = "../eslog/testdata/invoice.xml"     // e-SLOG 2.0, invoice
	eslogCreditNote = "../eslog/testdata/credit-note.xml" // e-SLOG 2.0, credit note
)

// TestESLOG checks valid e-SLOG files: whatever the rule sets, only the
// warning ESLOG-02 is reported.
func TestESLOG(t *testing.T) {
	for _, name := range []string{eslogInvoice, eslogCreditNote} {
		doc := []byte(readXML(t, name))
		for _, opts := range []*Options{
			nil,
			{Rules: Schema},
			{Rules: Default | France | Germany | GermanyProfile | ChorusPro | Peppol | Netherlands | Italy},
			{Rules: EN16931},
			{Auto: true},
		} {
			r := XML(doc, opts)
			if got := ruleIDs(r); !slices.Equal(got, []string{ruleESLOGScope}) {
				t.Errorf("%s %+v: findings = %v", name, opts, r.Findings)
				continue
			}
			f := r.Findings[0]
			if f.Severity != Warning || f.Source != SourceSyntax || f.Path != "/Invoice" || f.Line != 2 ||
				!strings.Contains(f.Message, "e-SLOG 2.0 is not a syntax of the EN 16931 artefacts") {
				t.Errorf("%s %+v: ESLOG-02 = %+v", name, opts, f)
			}
			if !r.Valid() || r.Profile != invoice.ProfileUnknown {
				t.Errorf("%s %+v: valid = %v, profile = %v", name, opts, r.Valid(), r.Profile)
			}
		}
	}
}

// TestESLOGFindings checks the schema and ESLOG-01 on altered copies of a
// valid e-SLOG file. Without the Schema rule set, only ESLOG-02 is left.
func TestESLOGFindings(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		rules          []string
		path           string
	}{
		{"value too long", "<D_1001>380</D_1001>", "<D_1001>3800</D_1001>",
			[]string{"XSD-TYPE", ruleESLOGScope}, "/Invoice/M_INVOIC/S_BGM/C_C002/D_1001"},
		{"missing element", "<D_0062>2026-0142</D_0062>", "",
			[]string{"XSD-MISSING", ruleESLOGScope}, "/Invoice/M_INVOIC/S_UNH"},
		{"unreadable date", "<D_2380>2026-12-20</D_2380>", "<D_2380>20.12.2026</D_2380>",
			[]string{"XSD-TYPE", ruleESLOGValue, ruleESLOGScope}, "/Invoice/M_INVOIC/G_SG8/S_DTM/C_C507/D_2380"},
		{"unreadable amount", "<D_5118>64.50</D_5118>", "<D_5118>64,50</D_5118>",
			[]string{"XSD-TYPE", ruleESLOGValue, ruleESLOGScope}, "/Invoice/M_INVOIC/G_SG26[2]/G_SG29/S_PRI/C_C509/D_5118"},
		{"unknown element", "<S_BGM>", "<Extra/><S_BGM>",
			[]string{"XSD-UNEXPECTED", ruleESLOGScope}, "/Invoice/M_INVOIC/Extra"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := readXML(t, eslogInvoice)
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
			if r := XML([]byte(doc), &Options{Rules: EN16931 | France}); !slices.Equal(ruleIDs(r), []string{ruleESLOGScope}) {
				t.Errorf("without Schema: %v", r.Findings)
			}
		})
	}
}

// TestParseESLOG reads e-SLOG files with Parse, as eslog.Parse.
func TestParseESLOG(t *testing.T) {
	doc := readXML(t, eslogInvoice)
	inv, r, err := Parse([]byte(doc), nil)
	if err != nil || inv == nil || inv.Number != "2026-0142" || inv.Slovenia == nil || !slices.Equal(ruleIDs(r), []string{ruleESLOGScope}) {
		t.Fatalf("Parse = %v, %v, %v", inv, r, err)
	}
	doc = strings.Replace(doc, "<D_2380>2026-12-20</D_2380>", "<D_2380>20.12.2026</D_2380>", 1)
	var ie *eslog.IssuesError
	if inv, _, err := Parse([]byte(doc), nil); inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 {
		t.Errorf("Parse of an unreadable date = %v, %v", inv, err)
	}
}

func TestCatalogESLOG(t *testing.T) {
	ids := func(c []RuleInfo) []string {
		var out []string
		for _, r := range c {
			if strings.HasPrefix(r.ID, "ESLOG-") {
				out = append(out, r.ID)
			}
		}
		return out
	}
	if got := ids(Catalog(Schema)); !slices.Equal(got, []string{ruleESLOGValue, ruleESLOGScope}) {
		t.Errorf("Catalog(Schema) ESLOG rules = %v", got)
	}
	if got := ids(Catalog(EN16931 | FacturX | France | Germany | Peppol | Netherlands)); got != nil {
		t.Errorf("Catalog without Schema lists %v", got)
	}
}
