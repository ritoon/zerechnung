package schema

import (
	"archive/zip"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The e-SLOG test files of package eslog: an invoice and a credit note.
const (
	eslogInvoice    = "../../eslog/testdata/invoice.xml"
	eslogCreditNote = "../../eslog/testdata/credit-note.xml"
)

// checkESLOG parses data and runs CheckESLOG.
func checkESLOG(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckESLOG(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

func TestESLOGTestdata(t *testing.T) {
	for _, name := range []string{eslogInvoice, eslogCreditNote} {
		if r := checkESLOG(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if ESLOGVersion() != "2.0" {
		t.Errorf("ESLOGVersion() = %q", ESLOGVersion())
	}
}

// eslogMutations are edits of the test invoice that check each kind of
// finding, and the constructs of the e-SLOG schema: the unions of
// restrictions of xs:token of its numbers other than the amounts (D_5402,
// the exchange rate), which admit a comma, the amounts, which are
// xs:decimal with at most six decimals, the limits of the repetitions of
// the segments, the signature, whose content is not checked, and the
// attribute Id of M_INVOIC, fixed to data.
var eslogMutations = []struct {
	name, old, new string
	rule, msg      string // rule "" = valid
}{
	{name: "rate with a point", old: "</C_C504>\n", new: "</C_C504><D_5402>1.25</D_5402>"},
	{name: "rate with a comma", old: "</C_C504>\n", new: "</C_C504><D_5402>1,25</D_5402>"},
	{name: "integer rate", old: "</C_C504>\n", new: "</C_C504><D_5402>2</D_5402>"},
	{name: "negative rate", old: "</C_C504>\n", new: "</C_C504><D_5402>-2</D_5402>"},
	{name: "rate of no member", old: "</C_C504>\n", new: "</C_C504><D_5402>1.2.5</D_5402>", rule: RuleType, msg: "does not match any member type of"},
	{name: "rate too long", old: "</C_C504>\n", new: "</C_C504><D_5402>1234567890123</D_5402>", rule: RuleType, msg: "does not match any member type of"},
	{name: "amount with a comma", old: "<D_5118>64.50</D_5118>", new: "<D_5118>64,50</D_5118>", rule: RuleType},
	{name: "amount with six decimals", old: "<D_5118>64.50</D_5118>", new: "<D_5118>64.500001</D_5118>"},
	{name: "amount with seven decimals", old: "<D_5118>64.50</D_5118>", new: "<D_5118>64.5000001</D_5118>", rule: RuleType},
	{name: "code too long", old: "<D_1001>380</D_1001>", new: "<D_1001>3800</D_1001>", rule: RuleType},
	{name: "36 dates", old: "</S_DTM>", new: "</S_DTM>" + strings.Repeat("<S_DTM><C_C507><D_2005>35</D_2005></C_C507></S_DTM>", 34), rule: RuleCount, msg: "S_DTM"},
	{name: "35 dates", old: "</S_DTM>", new: "</S_DTM>" + strings.Repeat("<S_DTM><C_C507><D_2005>35</D_2005></C_C507></S_DTM>", 32)},
	{name: "signature", old: "</M_INVOIC>", new: `</M_INVOIC><ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"><ds:SignedInfo/></ds:Signature>`},
	{name: "attribute Id", old: `<M_INVOIC Id="data">`, new: `<M_INVOIC Id="other">`, rule: RuleType},
	{name: "no attribute Id", old: `<M_INVOIC Id="data">`, new: `<M_INVOIC>`},
	{name: "missing reference", old: "<D_0062>2026-0142</D_0062>", rule: RuleMissing, msg: "D_0062 is missing"},
	{name: "misplaced segment", old: "<S_BGM>", new: "<S_UNS><D_0081>D</D_0081></S_UNS><S_BGM>", rule: RuleOrder},
	{name: "unknown element", old: "<S_BGM>", new: "<Extra/><S_BGM>", rule: RuleUnexpected, msg: "Extra is not allowed in M_INVOIC"},
}

func TestESLOGMutations(t *testing.T) {
	for _, c := range eslogMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkESLOG(t, replace(t, readFile(t, eslogInvoice), c.old, c.new))
			if c.rule == "" {
				if len(r.Findings) > 0 {
					t.Errorf("unexpected findings:\n%s", r)
				}
				return
			}
			for _, f := range r.Findings {
				if f.Rule == c.rule && strings.Contains(f.Message, c.msg) {
					return
				}
			}
			t.Errorf("no %s finding with %q:\n%s", c.rule, c.msg, r)
		})
	}
}

func TestESLOGRoot(t *testing.T) {
	for _, data := range []string{
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		`<M_INVOIC xmlns="urn:eslog:2.00"/>`,
	} {
		r := checkESLOG(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
}

// TestESLOGCatalog checks that the descriptions of XSD-ROOT and
// XSD-NAMESPACE, which zerechnung rules prints, name e-SLOG.
func TestESLOGCatalog(t *testing.T) {
	for _, ri := range Catalog {
		if (ri.ID == RuleRoot || ri.ID == RuleNamespace) && !strings.Contains(ri.Description, "e-SLOG") {
			t.Errorf("%s: %q does not name e-SLOG", ri.ID, ri.Description)
		}
	}
}

// TestESLOGOfficialSamples checks the examples of the documentation of
// e-SLOG 2.0 (the archive named by FX_ESLOG) against the schema.
func TestESLOGOfficialSamples(t *testing.T) {
	name := os.Getenv("FX_ESLOG")
	if name == "" {
		t.Skip("FX_ESLOG not set")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		n++
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r := checkESLOG(t, data); len(r.Findings) > 0 {
			t.Errorf("%s:\n%s", f.Name, r)
		}
	}
	if n != 2 {
		t.Errorf("%d examples", n)
	}
}
