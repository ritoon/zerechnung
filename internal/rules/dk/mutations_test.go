package dk

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The mutation cases of cases_gen_test.go check, for each rule of the
// OIOUBL schematron that a change of one of the two base documents of
// testdata can make fail, that the package reports exactly the rules that
// the reference reports for that variant: the stylesheets of the
// schematron that Erhvervsstyrelsen publishes in the same archive
// (Stylesheets/OIOUBL_Invoice_Schematron.xsl and
// OIOUBL_CreditNote_Schematron.xsl, 1.17.2), run by Saxon-HE. They are
// rebuilt in two steps:
//
//	go test ./internal/rules/dk -run '^TestVariants$' -variants DIR
//	(run the stylesheet of the invoice on DIR/invoice/in/*.xml and that of
//	the credit note on DIR/creditnote/in/*.xml, writing the output of each
//	variant to DIR/<base>/out/<name>.xml)
//	go test ./internal/rules/dk -run '^TestUpdateCases$' -variants DIR
//
// TestVariants writes every candidate mutation of the base documents, and
// their list (DIR/manifest.tsv); TestUpdateCases picks, for each rule that
// the outputs raise, the variant that raises the fewest other rules, and
// writes cases_gen_test.go; TestParity, with -variants, compares every
// variant with its output.
var variantsDir = flag.String("variants", "", "directory of the variants of the mutation cases (TestVariants, TestUpdateCases, TestParity)")

const (
	baseInvoice     = "testdata/oioubl-invoice.xml"
	baseInvoiceFull = "testdata/oioubl-invoice-full.xml"
	baseInvoiceEUR  = "testdata/oioubl-invoice-eur.xml"
	baseCreditEUR   = "testdata/oioubl-creditnote-eur.xml"
	baseCreditNote  = "testdata/oioubl-creditnote.xml"
	baseCreditFull  = "testdata/oioubl-creditnote-full.xml"
)

// bases are the base documents, with the names of their constants and of
// the directories of their variants, by stylesheet: an invoice with a
// charge, the standard rate and the zero rate, the same invoice with the
// optional parts of the document (references, payee, buyer and seller,
// delivery, payment means 31, 50 and 93, prepaid payment, item
// identifications and properties of emissions), the first in euros with
// exchange rates, a tax representative and a detailed line (references,
// delivery, item attributes, instance and certificate, price), a credit
// note of part of the first, a credit note with the optional parts of the
// second, and the credit note of the third.
var bases = []struct {
	file, name, dir string
	schema          *document
}{
	{baseInvoice, "baseInvoice", "invoice", &invoiceSchema},
	{baseInvoiceFull, "baseInvoiceFull", "invoice", &invoiceSchema},
	{baseInvoiceEUR, "baseInvoiceEUR", "invoice", &invoiceSchema},
	{baseCreditNote, "baseCreditNote", "creditnote", &creditNoteSchema},
	{baseCreditFull, "baseCreditFull", "creditnote", &creditNoteSchema},
	{baseCreditEUR, "baseCreditEUR", "creditnote", &creditNoteSchema},
}

// edit replaces occurrence nth (1-based) of old by new.
type edit struct {
	nth      int
	old, new string
}

func apply(t testing.TB, doc string, e edit) string {
	t.Helper()
	at, off := -1, 0
	for range e.nth {
		i := strings.Index(doc[off:], e.old)
		if i < 0 {
			t.Fatalf("edit: occurrence %d of %q not found", e.nth, e.old)
		}
		at, off = off+i, off+i+len(e.old)
	}
	return doc[:at] + e.new + doc[at+len(e.old):]
}

func load(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// findings returns the sorted identifiers of the rules that the package
// reports for the document doc.
func findings(t testing.TB, doc string) []string {
	t.Helper()
	return ruleIDs(check(t, []byte(doc)))
}

func ruleIDs(r *rules.Report) []string {
	var ids []string
	for _, f := range r.Findings {
		ids = append(ids, f.Rule)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// mutation is a candidate change of a base document.
type mutation struct {
	base string
	e    edit
}

var (
	reLeaf   = regexp.MustCompile(`<(cbc:[A-Za-z]+)((?: [A-Za-z]+="[^"]*")*)>([^<]*)</cbc:[A-Za-z]+>`)
	reAttr   = regexp.MustCompile(` ([A-Za-z]+)="([^"]*)"`)
	reNumber = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	reDate   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reOpen   = regexp.MustCompile(`(?m)^( *)<(cac:[A-Za-z]+)>\n`)
	reTag    = regexp.MustCompile(`<(/?)([A-Za-z]+:[A-Za-z0-9]+)[^>]*?(/?)>`)
)

var (
	taxCategories = []string{"StandardRated", "ZeroRated", "ReverseCharge", "Excise", "3010", "B", "O", "S", "X"}
	taxSchemes    = []string{"63", "VAT", "9", "0", "Moms", "X"}
	schemes       = []string{"DK:CVR", "DK:SE", "DK:P", "GLN", "DUNS", "EU:VAT", "IBAN", "ZZZ", "GTIN", "X"}
)

// tryCodes are values tried in the elements and attributes of these names;
// a key name@parent applies to the elements of that name in an aggregate of
// that local name only.
var tryCodes = map[string][]string{
	"cbc:UBLVersionID":            {"2.0", "2.2", "2"},
	"cbc:CustomizationID":         {"OIOUBL-2.01", "OIOUBL-2.02", "OIOUBL-2.03", "OIOUBL-2"},
	"cbc:ProfileID":               {"Procurement-OrdSimR-BilSim-1.0", "Procurement-OrdAdv-BilSim-1.0", "urn:www.nesubl.eu:profiles:profile5:ver2.0", "urn:www.nesubl.eu:profiles:profile7:ver2.0", "Procurement-BilSimR-1.0", "NONE", "Procurement-PayBas-1.0"},
	"cbc:InvoiceTypeCode":         {"380", "393", "325", "381", "384", "386", "X"},
	"cbc:DocumentCurrencyCode":    {"DKK", "EUR", "USD", "XXX", "dkk"},
	"cbc:IdentificationCode":      {"DK", "SE", "GL", "FO", "1A", "dk"},
	"cbc:ID@TaxCategory":          taxCategories,
	"cbc:ID@TaxScheme":            taxSchemes,
	"cbc:Name@TaxScheme":          {"Moms", "VAT"},
	"cbc:Percent":                 {"25", "0", "12.5", "25.00", "-25"},
	"cbc:PaymentMeansCode":        {"1", "10", "20", "31", "42", "48", "49", "50", "58", "93", "97", "ZZZ"},
	"cbc:PaymentChannelCode":      {"DK:BANK", "DK:FIK", "DK:GIRO", "DK:NEMKONTO", "IBAN", "BBAN", "SWIFTUS", "ZZZ"},
	"cbc:AddressFormatCode":       {"StructuredDK", "StructuredLax", "StructuredID", "StructuredRegion", "Unstructured", "1"},
	"cbc:ChargeIndicator":         {"true", "false", "1", "0"},
	"cbc:CopyIndicator":           {"true", "false", "1"},
	"cbc:EndpointID":              {"DK87654321", "5790000987658", "579000012345", "DK1234567", "12345678"},
	"cbc:ID@PartyIdentification":  {"DK87654321", "5790000987658", "579000012345", "DK1234567", "12345678"},
	"cbc:CompanyID":               {"DK87654321", "DK1234567", "12345678", "SE556677889901"},
	"cbc:MultiplierFactorNumeric": {"0.5", "2", "0"},
	"cbc:SequenceNumeric":         {"2", "0"},
	"currencyID":                  {"DKK", "EUR", "dkk"},
	"unitCode":                    {"EA", "C62", "HUR", "KGM", "ea", "XX"},
	"schemeID":                    schemes,
	"schemeAgencyID":              {"320", "9", "6", "1"},
	"listID":                      {"urn:oioubl:codelist:invoicetypecode-1.2", "urn:oioubl:codelist:addressformatcode-1.2", "urn:oioubl:codelist:paymentchannelcode-1.2", "UN/ECE 1001"},
	"listAgencyID":                {"320", "6"},
	"languageID":                  {"da", "en"},
}

// dates are values tried in the dates.
var dates = []string{"2026-11-30", "2025-01-01", "2026-11-16Z", "2026-11-16+01:00", "20261116", "2026-02-30", "2026-11-1X"}

// inserts are edits of each base document beyond the candidates of each
// element: the parts of the documents that the bases leave out.
var inserts = map[string][]edit{}

// occurrence returns the rank, among the occurrences of s in doc, of the one
// at offset at.
func occurrence(doc, s string, at int) int {
	return strings.Count(doc[:at], s) + 1
}

// parent returns the local name of the element that contains offset at.
func parent(doc string, at int) string {
	var stack []string
	for _, m := range reTag.FindAllStringSubmatch(doc[:at], -1) {
		switch {
		case m[3] == "/":
		case m[1] == "/":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		default:
			stack = append(stack, m[2])
		}
	}
	if len(stack) == 0 {
		return ""
	}
	_, local, _ := strings.Cut(stack[len(stack)-1], ":")
	return local
}

// candidates returns the candidate mutations of a base document: for each
// basic element, its removal, its repetition, an empty, textual or long
// value, other numbers, decimals, dates and codes, the removal or change of
// its attributes, a languageID; for each aggregate, its removal and its
// repetition; the edits of inserts; and the insertions that the rules of
// schema suggest (see insertions).
func candidates(base, doc string, schema *document) []mutation {
	var out []mutation
	add := func(at int, old, new string) {
		out = append(out, mutation{base, edit{occurrence(doc, old, at), old, new}})
	}
	long := []string{strings.Repeat("x", 1025), " " + strings.Repeat("x", 19) + " ", ".50", "1,00"}
	for _, m := range reLeaf.FindAllStringSubmatchIndex(doc, -1) {
		whole := doc[m[0]:m[1]]
		name, attrs, value := doc[m[2]:m[3]], doc[m[4]:m[5]], doc[m[6]:m[7]]
		elem := func(attrs, value string) string { return "<" + name + attrs + ">" + value + "</" + name + ">" }
		add(m[0], whole, "")
		add(m[0], whole, whole+whole)
		add(m[0], whole, elem(attrs, ""))
		add(m[0], whole, elem(attrs, " "))
		add(m[0], whole, elem(attrs, "X y"))
		for _, v := range long {
			add(m[0], whole, elem(attrs, v))
		}
		if reNumber.MatchString(value) {
			for _, d := range []string{"0.01", "1.00", "-1.01", "0.001", "0.006", "2.00"} {
				add(m[0], whole, elem(attrs, addDecimal(value, d)))
			}
			add(m[0], whole, elem(attrs, "0"))
			add(m[0], whole, elem(attrs, "0.00"))
			add(m[0], whole, elem(attrs, "-"+value))
			add(m[0], whole, elem(attrs, value+"0"))
			add(m[0], whole, elem(attrs, value+".5"))
		}
		if reDate.MatchString(value) {
			for _, d := range dates {
				add(m[0], whole, elem(attrs, d))
			}
		}
		codes := tryCodes[name+"@"+parent(doc, m[0])]
		if codes == nil {
			codes = tryCodes[name]
		}
		for _, c := range codes {
			if c != value {
				add(m[0], whole, elem(attrs, c))
			}
		}
		for _, a := range reAttr.FindAllStringSubmatch(attrs, -1) {
			add(m[0], whole, elem(strings.Replace(attrs, a[0], "", 1), value))
			add(m[0], whole, elem(strings.Replace(attrs, a[0], ` `+a[1]+`="X Y"`, 1), value))
			for _, c := range tryCodes[a[1]] {
				if c != a[2] {
					add(m[0], whole, elem(strings.Replace(attrs, a[0], ` `+a[1]+`="`+c+`"`, 1), value))
				}
			}
		}
		if attrs == "" {
			add(m[0], whole, elem(` languageID="da"`, value))
		}
	}
	for _, m := range reOpen.FindAllStringSubmatchIndex(doc, -1) {
		indent, name := doc[m[2]:m[3]], doc[m[4]:m[5]]
		end := strings.Index(doc[m[0]:], "\n"+indent+"</"+name+">\n")
		if end < 0 {
			continue
		}
		block := doc[m[0] : m[0]+end+len("\n"+indent+"</"+name+">\n")]
		add(m[0], block, "")
		add(m[0], block, block+block)
	}
	for _, e := range inserts[base] {
		out = append(out, mutation{base, e})
	}
	for _, e := range insertions(doc, schema) {
		out = append(out, mutation{base, e})
	}
	return out
}

var (
	// reStep is the last step of the context of a rule, without its
	// predicates.
	reStep = regexp.MustCompile(`((?:cac|doc):[A-Za-z]+)(?:\[[^\]]*\])*$`)
	// reChild is a path of elements that a test reads from the element
	// checked: names that no / or @ precedes, separated by /.
	reChild = regexp.MustCompile(`(?:^|[^/@A-Za-z:.])((?:cac|cbc):[A-Za-z]+(?:/(?:cac|cbc):[A-Za-z]+)*)`)
)

// insertions returns, for each rule of schema whose context ends with an
// aggregate that doc holds, the insertion in that aggregate (in its first
// occurrence) of each path of elements that the tests of the rule read
// from it, nested, ending with an empty aggregate or a basic element
// valued 1, and of the first element of the path alone; twice when a test
// counts more than one of it. They reach the rules that exclude an element
// of the document, or limit its number, which the bases leave out.
func insertions(doc string, schema *document) []edit {
	var out []edit
	seen := map[edit]bool{}
	for _, p := range schema.patterns {
		for _, r := range p.Rules {
			m := reStep.FindStringSubmatch(r.Context)
			if m == nil {
				continue
			}
			open := "<" + m[1] + ">\n"
			if strings.HasPrefix(m[1], "doc:") {
				open = "  <cbc:UBLVersionID>"
			}
			at := strings.Index(doc, open)
			if at < 0 {
				continue
			}
			indent := doc[strings.LastIndexByte(doc[:at], '\n')+1 : at]
			for _, a := range expand(r).Asserts {
				for _, c := range reChild.FindAllStringSubmatch(a.Test, -1) {
					steps := strings.Split(c[1], "/")
					paths := [][]string{steps}
					if len(steps) > 1 {
						paths = append(paths, steps[:1])
					}
					for _, path := range paths {
						elem := ""
						for i := len(path) - 1; i >= 0; i-- {
							switch name := path[i]; {
							case elem != "":
								elem = "<" + name + ">" + elem + "</" + name + ">"
							case strings.HasPrefix(name, "cbc:"):
								elem = "<" + name + ">1</" + name + ">"
							default:
								elem = "<" + name + "/>"
							}
						}
						block := indent + "  " + elem + "\n"
						if strings.Contains(a.Test, "count("+strings.Join(path, "/")+") > 1") {
							block += block
						}
						e := edit{1, open, open + block}
						if strings.HasPrefix(m[1], "doc:") {
							e = edit{1, open, strings.TrimPrefix(block, "  ") + open}
						}
						if !seen[e] {
							seen[e] = true
							out = append(out, e)
						}
					}
				}
			}
		}
	}
	return out
}

// addDecimal returns v + d with at least the decimals of both.
func addDecimal(v, d string) string {
	scale := max(decimalsOf(v), decimalsOf(d), 2)
	x, _ := strconv.ParseFloat(v, 64)
	y, _ := strconv.ParseFloat(d, 64)
	return strconv.FormatFloat(x+y, 'f', scale, 64)
}

func decimalsOf(s string) int {
	if _, f, ok := strings.Cut(s, "."); ok {
		return len(f)
	}
	return 0
}

// TestVariants writes the candidate mutations of the base documents to
// -variants, with their list.
func TestVariants(t *testing.T) {
	var lines []string
	n := 0
	for _, b := range bases {
		doc := load(t, b.file)
		if *variantsDir != "" {
			for _, sub := range []string{"in", "out"} {
				if err := os.MkdirAll(filepath.Join(*variantsDir, b.dir, sub), 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, m := range candidates(b.file, doc, b.schema) {
			n++
			name := fmt.Sprintf("v%05d.xml", n)
			v := apply(t, doc, m.e)
			if _, err := xmltree.Parse([]byte(v)); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if *variantsDir == "" {
				continue
			}
			if err := os.WriteFile(filepath.Join(*variantsDir, b.dir, "in", name), []byte(v), 0o644); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, strings.Join([]string{b.dir + "/" + name, b.file, strconv.Itoa(m.e.nth), strconv.Quote(m.e.old), strconv.Quote(m.e.new)}, "\t"))
		}
	}
	if *variantsDir == "" {
		t.Logf("%d variants (-variants DIR writes them)", n)
		return
	}
	if err := os.WriteFile(filepath.Join(*variantsDir, "manifest.tsv"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// reDescription is the identifier that starts the description of a finding
// in the output of the stylesheets: <Description>[F-INV007] ….
var reDescription = regexp.MustCompile(`<Description>\s*\[([A-Za-z0-9-]+)\]`)

// outputIDs returns the sorted identifiers of the findings of an output of
// the stylesheets, those of its Error elements, or ok false when the output
// is not complete (Saxon stopped).
func outputIDs(data []byte) (ids []string, ok bool) {
	if !bytes.HasSuffix(bytes.TrimSpace(data), []byte("</Schematron>")) {
		return nil, false
	}
	for _, e := range bytes.Split(data, []byte("<Error"))[1:] {
		e, _, _ = bytes.Cut(e, []byte("</Error>"))
		if m := reDescription.FindSubmatch(e); m != nil {
			ids = append(ids, string(m[1]))
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), true
}

// variant is a variant of the manifest, with the rules of its output.
type variant struct {
	name string
	base string
	e    edit
	want []string
}

// readVariants reads the manifest of -variants and the outputs of its
// variants, and returns them with the number of variants that stopped
// Saxon.
func readVariants(t *testing.T) ([]variant, int) {
	f, err := os.Open(filepath.Join(*variantsDir, "manifest.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []variant
	stopped := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<22)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		nth, _ := strconv.Atoi(p[2])
		old, _ := strconv.Unquote(p[3])
		new, _ := strconv.Unquote(p[4])
		dir, name, _ := strings.Cut(p[0], "/")
		data, err := os.ReadFile(filepath.Join(*variantsDir, dir, "out", name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		want, ok := outputIDs(data)
		if !ok {
			stopped++
			continue
		}
		out = append(out, variant{p[0], p[1], edit{nth, old, new}, want})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out, stopped
}

// TestUpdateCases writes cases_gen_test.go from the variants of -variants
// and their outputs.
func TestUpdateCases(t *testing.T) {
	if *variantsDir == "" {
		// Nothing to write. Not a skip: the job of the official artefacts
		// fails on any skipped test.
		t.Log("-variants DIR not set: cases_gen_test.go left as is")
		return
	}
	vs, stopped := readVariants(t)
	best := map[string]variant{}
	for _, v := range vs {
		for _, id := range v.want {
			// The fewest other rules, then the shortest edit.
			if b, seen := best[id]; !seen || len(v.want) < len(b.want) ||
				len(v.want) == len(b.want) && len(v.e.old)+len(v.e.new) < len(b.e.old)+len(b.e.new) {
				best[id] = v
			}
		}
	}
	var ids []string
	for id := range best {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	seen := map[string]bool{}
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by TestUpdateCases (mutations_test.go); DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package dk\n\n")
	fmt.Fprintf(&b, "// cases are variants of the base documents, each with the rules that the\n// stylesheets of the OIOUBL schematron run by Saxon-HE report for it: for\n// each of the %d rules raised by the %d candidate mutations (%d of which\n// stop Saxon), the variant that raises the fewest other rules.\n", len(ids), len(vs)+stopped, stopped)
	fmt.Fprintf(&b, "var cases = []struct {\n\tbase string\n\te    edit\n\twant []string\n}{\n")
	for _, id := range ids {
		v := best[id]
		key := v.base + "\x00" + strconv.Itoa(v.e.nth) + v.e.old + "\x00" + v.e.new
		if seen[key] {
			continue
		}
		seen[key] = true
		var base string
		for _, x := range bases {
			if x.file == v.base {
				base = x.name
			}
		}
		fmt.Fprintf(&b, "\t{%s, edit{%d, %q, %q}, []string{%s}},\n", base, v.e.nth, v.e.old, v.e.new, quoteAll(v.want))
	}
	b.WriteString("}\n")
	var never []string
	for _, r := range Catalog() {
		if _, ok := best[r.ID]; !ok {
			never = append(never, r.ID)
		}
	}
	fmt.Fprintf(&b, "\n// untested lists the %d rules of the catalog that no candidate mutation\n// raises.\nvar untested = []string{%s}\n", len(never), quoteAll(never))
	src := b.Bytes()
	if err := os.WriteFile("cases_gen_test.go", src, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d rules raised, %d never; %d variants, %d stop Saxon", len(ids), len(never), len(vs)+stopped, stopped)
}

func quoteAll(s []string) string {
	q := make([]string, len(s))
	for i, x := range s {
		q[i] = strconv.Quote(x)
	}
	return strings.Join(q, ", ")
}

// TestParity compares, with -variants, the rules that the package reports
// for every variant with those of its output.
func TestParity(t *testing.T) {
	if *variantsDir == "" {
		t.Log("-variants DIR not set: nothing to compare")
		return
	}
	docs := map[string]string{}
	for _, b := range bases {
		docs[b.file] = load(t, b.file)
	}
	vs, stopped := readVariants(t)
	diff := 0
	// extra and missing count, by rule, the variants for which the
	// package reports a rule that the reference does not, and the reverse.
	extra, missing := map[string]int{}, map[string]int{}
	for _, v := range vs {
		got := findings(t, apply(t, docs[v.base], v.e))
		if slices.Equal(got, v.want) {
			continue
		}
		diff++
		for _, id := range got {
			if !slices.Contains(v.want, id) {
				extra[id]++
			}
		}
		for _, id := range v.want {
			if !slices.Contains(got, id) {
				missing[id]++
			}
		}
		if diff <= 50 {
			t.Errorf("%s (%s, occurrence %d of %q → %q):\n got  %v\n want %v", v.name, v.base, v.e.nth, v.e.old, v.e.new, got, v.want)
		}
	}
	if diff > 0 {
		t.Errorf("extra: %v\nmissing: %v", extra, missing)
	}
	t.Logf("%d variants, %d stop Saxon, %d differ", len(vs)+stopped, stopped, diff)
}

// TestCases checks the mutation cases against the rules the reference
// reports for them.
func TestCases(t *testing.T) {
	docs := map[string]string{}
	for _, b := range bases {
		docs[b.file] = load(t, b.file)
	}
	covered := map[string]bool{}
	for _, c := range cases {
		got := findings(t, apply(t, docs[c.base], c.e))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s, occurrence %d of %q → %q:\n got  %v\n want %v", c.base, c.e.nth, c.e.old, c.e.new, got, c.want)
		}
		for _, id := range c.want {
			covered[id] = true
		}
	}
	for _, id := range untested {
		if covered[id] {
			t.Errorf("%s is both tested and listed as untested", id)
		}
	}
	t.Logf("%d cases, %d rules tested, %d untested", len(cases), len(covered), len(untested))
}
