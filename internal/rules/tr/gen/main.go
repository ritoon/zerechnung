// Command gen generates the rule tables and the catalog of package tr from
// the UBL-TR schematron that the Turkish Revenue Administration (Gelir
// İdaresi Başkanlığı, GİB) publishes in its e-Fatura package.
//
// It reads the archive e-FaturaPaketi (29).zip, either from a local file
// (-zip) or downloaded from ebelge.gib.gov.tr, checks its SHA-256 and reads
// the schematron e-FaturaPaketi/schematron/UBL-TR_Main_Schematron.xml, with
// the two patterns it includes: the pattern codes of UBL-TR_Codelist.xml,
// variables that hold the code lists, and the pattern abstracts of
// UBL-TR_Common_Schematron.xml, the abstract rules that the rules of the
// schematron extend. It writes:
//
//   - the prefixes that the schematron declares;
//   - the global variables: those of the code lists, then those of the
//     schematron, which the stylesheet compiled by the skeleton of ISO
//     Schematron declares at its top level;
//   - the abstract rules that the rules kept extend, by identifier, each
//     with its assertions and the abstract rules it extends, in order;
//   - the rules that the schematron declares outside any pattern, as the
//     pattern codes, then the pattern invoice, with their rules;
//   - schematronCatalog: one rules.RuleInfo per identifier, in schematron
//     order.
//
// The schematron checks the documents of the e-Fatura system: the envelope
// (StandardBusinessDocument), the invoice, the application response, the
// despatch and receipt advices and the messages of the user accounts, each
// in its pattern. Only the pattern invoice applies to an invoice, whose
// rules match no element of the other documents: the other patterns, and
// the abstract rules that only they extend, are left out.
//
// The assertions of the schematron have no identifier: each takes that of
// the abstract rule that holds it (ProfileIDCheck, InvoiceTypeCodeCheck…),
// so that the assertions of an abstract rule share its identifier. They
// have no flag nor role: each is an error. Their messages are in Turkish.
// The stylesheet runs every pattern, whatever its phase.
//
// The schematron declares nine rules outside any pattern: the dates of
// issue, the country, currency, unit, channel and MIME codes of the whole
// document. ISO Schematron gives no meaning to such a rule; the skeleton of
// ISO Schematron, which compiles the schematron into the stylesheet that
// the e-Fatura applications run, puts them in the mode of the first pattern
// of the schema (codes, which holds the code lists and no rule), and
// applies them with it. They are kept as that pattern, codes, applied
// before the pattern invoice.
//
// Usage (from internal/rules/tr, through go generate):
//
//	go run ./gen [-zip "e-FaturaPaketi (29).zip"] [-o rules_gen.go]
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	// version is the last entry of History.txt; the files of the
	// schematron are dated 21.08.2026.
	version = "20260701"
	date    = "21.08.2026"
	archive = "e-FaturaPaketi (29).zip"
	page    = "https://ebelge.gib.gov.tr/efaturamevzuat.html"
	url     = "https://ebelge.gib.gov.tr/dosyalar/kilavuzlar/e-FaturaPaketi%20(29).zip"
	sum     = "12901476cd424fd65c779a4fb44cee798f9921ce55b003f8a076c936ddf8b583"

	dir      = "e-FaturaPaketi/schematron/"
	mainFile = "UBL-TR_Main_Schematron.xml"
	// kept is the pattern of the invoice; general the pattern of the code
	// lists, the first of the schema, that holds the rules outside any
	// pattern.
	kept    = "invoice"
	general = "codes"

	nsSchematron = "http://purl.oclc.org/dsdl/schematron"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("tr/gen: ")
	zipPath := flag.String("zip", "", "path of "+archive+" (downloaded from ebelge.gib.gov.tr when empty)")
	out := flag.String("o", "rules_gen.go", "output file")
	flag.Parse()

	data, err := load(*zipPath)
	if err != nil {
		log.Fatal(err)
	}
	h := sha256.Sum256(data)
	if got := hex.EncodeToString(h[:]); got != sum {
		log.Fatalf("%s: SHA-256 %s, want %s", archive, got, sum)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		log.Fatal(err)
	}
	s, err := read(zr)
	if err != nil {
		log.Fatal(err)
	}
	src, err := s.generate()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, src, 0o644); err != nil {
		log.Fatal(err)
	}
}

func load(file string) ([]byte, error) {
	if file != "" {
		return os.ReadFile(file)
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

// node is an element of a schematron file, with its attributes, children
// and content.
type node struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []node     `xml:",any"`
	Inner    []byte     `xml:",innerxml"`
}

func (n *node) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (n *node) is(space, local string) bool {
	return n.XMLName.Space == space && n.XMLName.Local == local
}

type let struct{ name, value string }

type assertion struct {
	id, test string
	msg      string   // the message, a format when values is set
	values   []string // expressions of its value-of and name elements
	report   bool
}

// part is an element of the body of a rule: an assertion or the abstract
// rule it extends.
type part struct {
	assert  *assertion
	extends string
}

type rule struct {
	context string
	body    []part
}

type pattern struct {
	id    string
	rules []rule
}

type schematron struct {
	ns        [][2]string
	codelists []let
	lets      []let // the variables of the schema
	abstracts map[string][]part
	order     []string // identifiers of the abstract rules, in order
	// codes holds the rules outside any pattern, invoice the pattern of
	// the invoice.
	codes, invoice pattern
	// left are the identifiers of the patterns left out.
	left []string
	// count is the number of assert and report elements of the abstract
	// rules that the rules kept extend.
	count int
}

func read(zr *zip.Reader) (*schematron, error) {
	files := map[string][]byte{}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, dir) || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		files[strings.TrimPrefix(f.Name, dir)] = b
	}
	parse := func(name string) (*node, error) {
		b, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("%s%s: not in %s", dir, name, archive)
		}
		var n node
		if err := xml.Unmarshal(b, &n); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return &n, nil
	}
	s := &schematron{abstracts: map[string][]part{}, codes: pattern{id: general}}
	root, err := parse(mainFile)
	if err != nil {
		return nil, err
	}
	if !root.is(nsSchematron, "schema") {
		return nil, fmt.Errorf("%s: not a schema", mainFile)
	}
	found := false
	for i := range root.Children {
		c := &root.Children[i]
		if c.XMLName.Space != nsSchematron {
			return nil, fmt.Errorf("%s: unexpected element %s", mainFile, c.XMLName.Local)
		}
		switch c.XMLName.Local {
		case "ns":
			s.ns = append(s.ns, [2]string{c.attr("prefix"), c.attr("uri")})
		case "let":
			s.lets = append(s.lets, let{c.attr("name"), c.attr("value")})
		case "include":
			if err := s.include(c.attr("href"), parse); err != nil {
				return nil, err
			}
		case "pattern":
			if c.attr("id") != kept {
				s.left = append(s.left, c.attr("id"))
				continue
			}
			p, err := s.readPattern(c)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", mainFile, err)
			}
			s.invoice, found = p, true
		case "rule":
			if c.attr("abstract") == "true" || c.attr("context") == "" {
				return nil, fmt.Errorf("%s: rule %q without context", mainFile, c.attr("id"))
			}
			body, err := s.readBody(c, "")
			if err != nil {
				return nil, fmt.Errorf("%s: rule %s: %w", mainFile, c.attr("context"), err)
			}
			s.codes.rules = append(s.codes.rules, rule{context: c.attr("context"), body: body})
		case "phase", "p", "title":
		default:
			return nil, fmt.Errorf("%s: unexpected element %s", mainFile, c.XMLName.Local)
		}
	}
	if !found {
		return nil, fmt.Errorf("%s: no pattern %s", mainFile, kept)
	}
	if s.codelists == nil {
		return nil, fmt.Errorf("%s: no code lists", mainFile)
	}
	for _, p := range s.patterns() {
		for _, r := range p.rules {
			if err := s.check(r.body, nil); err != nil {
				return nil, fmt.Errorf("%s: pattern %s, rule %s: %w", mainFile, p.id, r.context, err)
			}
		}
	}
	// Keep the abstract rules that the rules kept extend.
	reached := map[string]bool{}
	var walk func(body []part)
	walk = func(body []part) {
		for _, p := range body {
			if p.extends != "" && !reached[p.extends] {
				reached[p.extends] = true
				walk(s.abstracts[p.extends])
			}
		}
	}
	for _, p := range s.patterns() {
		for _, r := range p.rules {
			walk(r.body)
		}
	}
	var order []string
	for _, id := range s.order {
		if !reached[id] {
			delete(s.abstracts, id)
			continue
		}
		order = append(order, id)
		for _, p := range s.abstracts[id] {
			if p.assert != nil {
				s.count++
			}
		}
	}
	s.order = order
	return s, nil
}

// patterns returns the patterns kept, in order: the rules outside any
// pattern, then the pattern of the invoice.
func (s *schematron) patterns() []*pattern { return []*pattern{&s.codes, &s.invoice} }

// include reads the pattern that href names, file#identifier: the code
// lists, variables only, or the abstract rules.
func (s *schematron) include(href string, parse func(string) (*node, error)) error {
	file, id, ok := strings.Cut(href, "#")
	if !ok {
		return fmt.Errorf("include %s: no pattern identifier", href)
	}
	n, err := parse(file)
	if err != nil {
		return err
	}
	if n.is(nsSchematron, "schema") {
		var p *node
		for i := range n.Children {
			if c := &n.Children[i]; c.is(nsSchematron, "pattern") && c.attr("id") == id {
				p = c
			}
		}
		if p == nil {
			return fmt.Errorf("include %s: no pattern %s", href, id)
		}
		n = p
	}
	if !n.is(nsSchematron, "pattern") || n.attr("id") != id {
		return fmt.Errorf("include %s: not the pattern %s", href, id)
	}
	for i := range n.Children {
		c := &n.Children[i]
		if c.XMLName.Space != nsSchematron {
			return fmt.Errorf("%s: unexpected element %s", href, c.XMLName.Local)
		}
		switch c.XMLName.Local {
		case "let":
			s.codelists = append(s.codelists, let{c.attr("name"), c.attr("value")})
		case "rule":
			id := c.attr("id")
			if c.attr("abstract") != "true" || id == "" || c.attr("context") != "" {
				return fmt.Errorf("%s: rule %q%s is not abstract", href, id, c.attr("context"))
			}
			if _, dup := s.abstracts[id]; dup {
				return fmt.Errorf("%s: abstract rule %s twice", href, id)
			}
			body, err := s.readBody(c, id)
			if err != nil {
				return fmt.Errorf("%s: abstract rule %s: %w", href, id, err)
			}
			s.abstracts[id] = body
			s.order = append(s.order, id)
		case "p", "title":
		default:
			return fmt.Errorf("%s: unexpected element %s", href, c.XMLName.Local)
		}
	}
	return nil
}

// check checks that the abstract rules that body extends exist, without a
// cycle.
func (s *schematron) check(body []part, path []string) error {
	for _, p := range body {
		if p.extends == "" {
			continue
		}
		for _, x := range path {
			if x == p.extends {
				return fmt.Errorf("abstract rule %s extends itself", x)
			}
		}
		ab, ok := s.abstracts[p.extends]
		if !ok {
			return fmt.Errorf("abstract rule %s not found", p.extends)
		}
		if err := s.check(ab, append(path, p.extends)); err != nil {
			return err
		}
	}
	return nil
}

// readPattern reads the pattern of the invoice: concrete rules that extend
// abstract rules.
func (s *schematron) readPattern(n *node) (pattern, error) {
	p := pattern{id: n.attr("id")}
	for i := range n.Children {
		c := &n.Children[i]
		if c.XMLName.Space != nsSchematron {
			return p, fmt.Errorf("pattern %s: unexpected element %s", p.id, c.XMLName.Local)
		}
		switch c.XMLName.Local {
		case "rule":
			if c.attr("abstract") == "true" || c.attr("context") == "" {
				return p, fmt.Errorf("pattern %s: rule %q without context", p.id, c.attr("id"))
			}
			body, err := s.readBody(c, "")
			if err != nil {
				return p, fmt.Errorf("pattern %s, rule %s: %w", p.id, c.attr("context"), err)
			}
			p.rules = append(p.rules, rule{context: c.attr("context"), body: body})
		case "p", "title":
		default:
			return p, fmt.Errorf("pattern %s: unexpected element %s", p.id, c.XMLName.Local)
		}
	}
	return p, nil
}

// readBody reads the body of a rule; id is that of an abstract rule, which
// its assertions take, empty for a concrete rule.
func (s *schematron) readBody(r *node, id string) ([]part, error) {
	var body []part
	for i := range r.Children {
		c := &r.Children[i]
		switch {
		case c.is(nsSchematron, "extends"):
			body = append(body, part{extends: c.attr("rule")})
		case c.is(nsSchematron, "assert"), c.is(nsSchematron, "report"):
			if id == "" {
				return nil, errors.New("assertion in a concrete rule")
			}
			a, err := readAssertion(c, id)
			if err != nil {
				return nil, err
			}
			body = append(body, part{assert: a})
		default:
			return nil, fmt.Errorf("unexpected element %s", c.XMLName.Local)
		}
	}
	return body, nil
}

var reSpace = regexp.MustCompile(`\s+`)

func readAssertion(n *node, id string) (*assertion, error) {
	a := &assertion{id: id, test: n.attr("test"), report: n.XMLName.Local == "report"}
	if a.test == "" {
		return nil, errors.New("assertion without test")
	}
	if n.attr("id") != "" || n.attr("flag") != "" || n.attr("role") != "" {
		return nil, fmt.Errorf("assertion %s: identifier, flag or role", a.test)
	}
	var err error
	if a.msg, a.values, err = message(n.Inner); err != nil {
		return nil, err
	}
	return a, nil
}

// message returns the text of a message, its value-of and name elements
// written %s (a literal % written %% when there are some), and the
// expressions of these elements.
func message(inner []byte) (string, []string, error) {
	d := xml.NewDecoder(bytes.NewReader(append(append([]byte(`<m xmlns="`+nsSchematron+`" xmlns:sch="`+nsSchematron+`">`), inner...), "</m>"...)))
	var b strings.Builder
	var values []string
	depth := 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				continue
			}
			attr := func(name string) string {
				for _, a := range t.Attr {
					if a.Name.Local == name {
						return a.Value
					}
				}
				return ""
			}
			switch {
			case t.Name.Local == "value-of" && t.Name.Space == nsSchematron:
				if attr("select") == "" {
					return "", nil, errors.New("value-of without select")
				}
				values = append(values, collapse(attr("select")))
			case t.Name.Local == "name" && t.Name.Space == nsSchematron:
				if p := attr("path"); p != "" {
					values = append(values, "name("+collapse(p)+")")
				} else {
					values = append(values, "name()")
				}
			default:
				return "", nil, fmt.Errorf("unexpected element %s in a message", t.Name.Local)
			}
			b.WriteString("\x00")
		case xml.EndElement:
			depth--
		case xml.CharData:
			b.Write(t)
		}
	}
	text := strings.TrimSpace(reSpace.ReplaceAllString(b.String(), " "))
	if len(values) > 0 {
		text = strings.ReplaceAll(text, "%", "%%")
	}
	return strings.ReplaceAll(text, "\x00", "%s"), values, nil
}

// collapse collapses the white space of an expression outside its string
// literals.
func collapse(src string) string {
	var b strings.Builder
	var quote rune
	space := false
	for _, r := range src {
		switch {
		case quote != 0:
			b.WriteRune(r)
			if r == quote {
				quote = 0
			}
			continue
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		if r == '\'' || r == '"' {
			quote = r
		}
		b.WriteRune(r)
	}
	return b.String()
}

func quoteList(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(q, ", ")
}

func writeBody(b *bytes.Buffer, body []part, indent string) {
	for _, p := range body {
		if p.extends != "" {
			fmt.Fprintf(b, "%s{Extends: %q},\n", indent, p.extends)
			continue
		}
		a := p.assert
		fmt.Fprintf(b, "%s{Assert: &assertion{ID: %q, Flag: rules.Error,", indent, a.id)
		if a.report {
			b.WriteString(" Report: true,")
		}
		fmt.Fprintf(b, " Test: %q, Msg: %q", collapse(a.test), a.msg)
		if len(a.values) > 0 {
			fmt.Fprintf(b, ", Values: []string{%s}", quoteList(a.values))
		}
		b.WriteString("}},\n")
	}
}

// description returns a message for the catalog: its values written "…".
func description(msg string, values int) string {
	if values == 0 {
		return msg
	}
	return strings.ReplaceAll(strings.ReplaceAll(msg, "%s", "…"), "%%", "%")
}

func (s *schematron) generate() ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, `// Code generated by internal/rules/tr/gen; DO NOT EDIT.

// Source: UBL-TR schematron %s (files of %s) of the Turkish Revenue
// Administration (Gelir İdaresi Başkanlığı, GİB), in the e-Fatura package
// listed on %s
// (archive %s, SHA-256
// %s):
// %s, its rules outside any pattern, the
// pattern %s, and the patterns it includes from UBL-TR_Codelist.xml and
// UBL-TR_Common_Schematron.xml. The
// tests, variables and messages are reproduced from them; each assertion
// takes the identifier of the abstract rule that holds it.

package tr

import "github.com/ritoon/zerechnung/internal/rules"

// Version is the version of the UBL-TR schematron whose rules the package
// implements: the last entry of its history.
const Version = %q

// codelists are the variables of the pattern codes of UBL-TR_Codelist.xml,
// global in the schematron: the code lists, written ',code,code,'.
var codelists = []let{
`, version, date, page, archive, sum, mainFile, kept, version)
	for _, l := range s.codelists {
		fmt.Fprintf(&b, "\t{Name: %q, Value: %q},\n", l.name, collapse(l.value))
	}
	// Slices, not maps: a slice of literals is laid out by the linker, a
	// map is built at the initialization of the package, which every
	// program that imports package validate pays (internal/initcost).
	b.WriteString("}\n\n// abstractRules are the abstract rules of UBL-TR_Common_Schematron.xml that\n// the rules kept extend, in schematron order.\nvar abstractRules = []abstract{\n")
	for _, id := range s.order {
		fmt.Fprintf(&b, "\t{ID: %q, Body: []part{\n", id)
		writeBody(&b, s.abstracts[id], "\t\t")
		b.WriteString("\t}},\n")
	}
	b.WriteString("}\n")
	fmt.Fprintf(&b, "\n// invoiceSchema is the part of %s that applies to an invoice,\n// with its prefixes and variables: the rules outside any pattern, which the\n// stylesheet applies with the pattern %s, then the pattern %s.\nvar invoiceSchema = document{\n\tnamespaces: [][2]string{\n", mainFile, general, kept)
	for _, n := range s.ns {
		fmt.Fprintf(&b, "\t\t{%q, %q},\n", n[0], n[1])
	}
	b.WriteString("\t},\n\tlets: []let{\n")
	for _, l := range s.lets {
		fmt.Fprintf(&b, "\t\t{Name: %q, Value: %q},\n", l.name, collapse(l.value))
	}
	b.WriteString("\t},\n\tpatterns: []pattern{\n")
	for _, p := range s.patterns() {
		fmt.Fprintf(&b, "\t\t{ID: %q, Rules: []rule{\n", p.id)
		for _, r := range p.rules {
			fmt.Fprintf(&b, "\t\t\t{Context: %q, Body: []part{\n", collapse(r.context))
			writeBody(&b, r.body, "\t\t\t\t")
			b.WriteString("\t\t\t}},\n")
		}
		b.WriteString("\t\t}},\n")
	}
	b.WriteString("\t},\n}\n")
	// The catalog, in schematron order: one entry per abstract rule, whose
	// description gives the messages of its assertions.
	type entry struct {
		id   string
		msgs []string
	}
	var cat []*entry
	byID := map[string]*entry{}
	var walk func(body []part)
	walk = func(body []part) {
		for _, p := range body {
			switch {
			case p.extends != "":
				walk(s.abstracts[p.extends])
			case p.assert != nil:
				e := byID[p.assert.id]
				if e == nil {
					e = &entry{id: p.assert.id}
					byID[e.id] = e
					cat = append(cat, e)
				}
				d := description(p.assert.msg, len(p.assert.values))
				dup := false
				for _, m := range e.msgs {
					dup = dup || m == d
				}
				if !dup {
					e.msgs = append(e.msgs, d)
				}
			}
		}
	}
	for _, p := range s.patterns() {
		for _, r := range p.rules {
			walk(r.body)
		}
	}
	b.WriteString("\n// schematronCatalog lists the rules that apply to an invoice, in\n// schematron order: one per abstract rule, whose description gives the\n// messages of its assertions, separated by \" | \".\nvar schematronCatalog = []rules.RuleInfo{\n")
	for _, e := range cat {
		fmt.Fprintf(&b, "\t{ID: %q, Severity: rules.Error, Description: %q},\n", e.id, strings.Join(e.msgs, " | "))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// assertionCount is the number of assert and report elements of the\n// abstract rules that the rules kept extend.\nconst assertionCount = %d\n", s.count)
	fmt.Fprintf(&b, "\n// leftPatterns are the patterns of the schematron left out, which check\n// the other documents of the e-Fatura system.\nvar leftPatterns = []string{%s}\n", quoteList(s.left))
	return format.Source(b.Bytes())
}
