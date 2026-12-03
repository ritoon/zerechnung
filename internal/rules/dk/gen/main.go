// Command gen generates the rule tables and the catalog of package dk from
// the OIOUBL schematron that the Danish Business Authority
// (Erhvervsstyrelsen) publishes for OIOUBL 2.1 on its repository of
// NemHandel.
//
// It reads the archive OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip,
// either from a local file (-zip) or downloaded from the repository at a
// pinned commit, checks its SHA-256 and reads the schematrons of the
// invoice and of the credit note in Stylesheets/SCH, with the two files
// they include: OIOUBL_Codelist_Schematron.xml, a pattern of variables
// that hold the code lists, and OIOUBL_Common_Schematron.xml, the abstract
// rules that the rules of both documents extend. It writes:
//
//   - the prefixes that each schematron declares;
//   - the global variables: those of the code lists, then those of each
//     schematron, which the stylesheet compiled by the skeleton of ISO
//     Schematron declares at its top level;
//   - the abstract rules, by identifier, each with its variables, its
//     assertions and the abstract rules it extends, in order;
//   - the patterns of each schematron, in schematron order (the patterns
//     of the files included where they are included), with their rules;
//   - schematronCatalog: one rules.RuleInfo per identifier, in schematron
//     order, the invoice first.
//
// The messages of the schematron are in English and start with the
// identifier of the rule in brackets ("[F-INV007] Invalid
// DocumentCurrencyCode…"): the identifier becomes that of the assertion,
// and its first letter its severity, W a warning and any other an error.
// The stylesheet runs every pattern, whatever its phase; a rule outside
// any pattern, which it compiles into a mode it never applies, is left out.
//
// Four rules hold XSLT instructions besides the elements of Schematron,
// which the stylesheet copies as they are: two variables built by
// xsl:choose (AlteredPayableSum of F-INV133 and F-CRN079, baseQuantity of
// the invoice lines), an xsl:if that writes the finding F-INV171 and an
// xsl:for-each-group that writes W-LIB223 for each group of descriptions
// with the same languageID. The generator replaces each of them by the
// variable or the report that tests the same (see fragments), and refuses
// an instruction it does not know, or one that has changed.
//
// Usage (from internal/rules/dk, through go generate):
//
//	go run ./gen [-zip OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip] [-o rules_gen.go]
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
	version = "1.17.2"
	date    = "01.05.2026"
	archive = "OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip"
	commit  = "43bc563ef00845511db3176161398750b10eda6d"
	page    = "https://git.erst.dk/openebusiness/common/-/tree/master/released/oioubl"
	url     = "https://git.erst.dk/openebusiness/common/-/raw/" + commit + "/released/oioubl/" + archive
	sum     = "d8b84ac521abacebde7d15f799f2fcb6dfce01f98ca706fe3c09b7c13c5d4bff"

	dir = "Stylesheets/SCH/"

	nsSchematron = "http://purl.oclc.org/dsdl/schematron"
	nsXSL        = "http://www.w3.org/1999/XSL/Transform"
)

// documents are the schematrons read, by the name of their tables.
var documents = []struct{ name, file string }{
	{"invoice", "OIOUBL_Invoice_Schematron.xml"},
	{"creditNote", "OIOUBL_CreditNote_Schematron.xml"},
}

// fragment is the replacement of an XSLT instruction of a rule.
type fragment struct {
	// sum is the SHA-256 of the instruction, its markup with white space
	// collapsed (see fingerprint).
	sum   string
	parts []part
}

// fragments replace the XSLT instructions of the rules, by their element
// and their name, test or select attribute.
var fragments = map[string]fragment{
	// <xsl:variable name="AlteredPayableSum"><xsl:choose><xsl:when
	// test="xs:decimal($TotalSum) = -0.00">0.00</xsl:when>
	// <xsl:otherwise><xsl:value-of select="$TotalSum"/></xsl:otherwise>
	// </xsl:choose></xsl:variable>, in F-INV133 and F-CRN079: the string
	// value of the temporary tree, compared with a string.
	"variable AlteredPayableSum": {
		sum:   "717eea43fd7170166919dd2dc4e1a2e3a54f3c494a628e15e0c2f9c11fc5cde8",
		parts: []part{{let: &let{name: "AlteredPayableSum", value: "if (xs:decimal($TotalSum) = -0.00) then '0.00' else string($TotalSum)"}}},
	},
	// <xsl:variable name="baseQuantity"><xsl:choose><xsl:when
	// test="cac:Price/cbc:BaseQuantity"><xsl:value-of
	// select="cac:Price/cbc:BaseQuantity"/></xsl:when>
	// <xsl:otherwise>1</xsl:otherwise></xsl:choose></xsl:variable>, of the
	// invoice lines: the rules read it through xs:double().
	"variable baseQuantity": {
		sum:   "666fc16080d36e3c2943bc4ecb933bfed2ba6ea5f53a0aed4c978b8930cfb499",
		parts: []part{{let: &let{name: "baseQuantity", value: "if (cac:Price/cbc:BaseQuantity) then string(cac:Price/cbc:BaseQuantity) else '1'"}}},
	},
	// <xsl:if test="cbc:Description[normalize-space(.) = '']"> writing the
	// finding F-INV171 on the element the rule checks: a report.
	"if cbc:Description[normalize-space(.) = '']": {
		sum:   "039b8a26e6a5b8fcf70f55d55537227ed8c2af28e8b1eebd9a60b1a5bb6e05dd",
		parts: []part{{assert: &assertion{id: "F-INV171", test: "cbc:Description[normalize-space(.) = '']", report: true, msg: "Invalid Description. Must contain a value"}}},
	},
	// <xsl:for-each-group select="cbc:Description" group-by="@languageID">
	// writing W-LIB223 for each group of more than one description, on its
	// first description: a report on the element the rule checks, whose
	// message gives the languageID of the groups.
	"for-each-group cbc:Description": {
		sum: "d6c9d7a8ae1f0afed2807480b86919e517d7d6d383fe7e0ba4c314f21eb72159",
		parts: []part{{assert: &assertion{
			id: "W-LIB223", test: "cbc:Description[@languageID = following-sibling::cbc:Description/@languageID]", report: true,
			msg:    "Multilanguage error. Replicated Description elements with same languageID attribute value '%s'",
			values: []string{"distinct-values(cbc:Description[@languageID = following-sibling::cbc:Description/@languageID]/@languageID)"},
		}}},
	},
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("dk/gen: ")
	zipPath := flag.String("zip", "", "path of "+archive+" (downloaded from git.erst.dk when empty)")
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
	msg      string   // the message, without its identifier, a format when values is set
	values   []string // expressions of its value-of and name elements
	report   bool
}

// part is an element of the body of a rule: a variable, an assertion or
// the abstract rule it extends.
type part struct {
	let     *let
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

type document struct {
	name, file string
	ns         [][2]string
	lets       []let // the variables of the schema
	patterns   []pattern
	skipped    int // rules outside any pattern
}

type schematron struct {
	codelists []let
	abstracts map[string][]part
	order     []string // identifiers of the abstract rules, in order
	docs      []*document
	// count is the number of assert and report elements of the files, and
	// of the replacements of the XSLT instructions.
	count int
}

func read(zr *zip.Reader) (*schematron, error) {
	files := map[string][]byte{}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, dir) {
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
	s := &schematron{abstracts: map[string][]part{}}
	// included reads an included file, once: its variables are the code
	// lists, its abstract rules are shared, its concrete rules make a
	// pattern of each schematron that includes it.
	type inclusion struct {
		p    pattern
		lets []let
	}
	included := map[string]*inclusion{}
	include := func(name string) (*inclusion, error) {
		if inc, ok := included[name]; ok {
			return inc, nil
		}
		n, err := parse(name)
		if err != nil {
			return nil, err
		}
		if !n.is(nsSchematron, "pattern") || n.attr("id") == "" {
			return nil, fmt.Errorf("%s: not a pattern with an identifier", name)
		}
		inc := &inclusion{}
		if inc.p, inc.lets, err = s.readPattern(n); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		included[name] = inc
		return inc, nil
	}
	for _, d := range documents {
		root, err := parse(d.file)
		if err != nil {
			return nil, err
		}
		if !root.is(nsSchematron, "schema") {
			return nil, fmt.Errorf("%s: not a schema", d.file)
		}
		doc := &document{name: d.name, file: d.file}
		for i := range root.Children {
			c := &root.Children[i]
			if c.XMLName.Space != nsSchematron {
				return nil, fmt.Errorf("%s: unexpected element %s", d.file, c.XMLName.Local)
			}
			switch c.XMLName.Local {
			case "ns":
				doc.ns = append(doc.ns, [2]string{c.attr("prefix"), c.attr("uri")})
			case "let":
				doc.lets = append(doc.lets, let{c.attr("name"), c.attr("value")})
			case "include":
				inc, err := include(c.attr("href"))
				if err != nil {
					return nil, err
				}
				switch {
				case len(inc.lets) > 0 && s.codelists == nil:
					s.codelists = inc.lets
				case len(inc.lets) > 0 && !equalLets(inc.lets, s.codelists):
					return nil, fmt.Errorf("%s: a second file of variables", c.attr("href"))
				}
				doc.patterns = append(doc.patterns, inc.p)
			case "pattern":
				p, lets, err := s.readPattern(c)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", d.file, err)
				}
				if len(lets) > 0 {
					return nil, fmt.Errorf("%s: pattern %s: variables", d.file, p.id)
				}
				doc.patterns = append(doc.patterns, p)
			case "rule":
				doc.skipped++
			case "phase", "p", "title":
			default:
				return nil, fmt.Errorf("%s: unexpected element %s", d.file, c.XMLName.Local)
			}
		}
		s.docs = append(s.docs, doc)
	}
	for _, d := range s.docs {
		for _, p := range d.patterns {
			for _, r := range p.rules {
				if err := s.check(r.body, nil); err != nil {
					return nil, fmt.Errorf("%s: pattern %s, rule %s: %w", d.file, p.id, r.context, err)
				}
			}
		}
	}
	for id := range fragments {
		if !used[id] {
			return nil, fmt.Errorf("XSLT instruction %q not found", id)
		}
	}
	for id := range missing {
		if !found[id] {
			return nil, fmt.Errorf("missing abstract rule %s no longer extended", id)
		}
		if _, ok := s.abstracts[id]; ok {
			return nil, fmt.Errorf("missing abstract rule %s now defined", id)
		}
	}
	return s, nil
}

func equalLets(a, b []let) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// check checks that the abstract rules that body extends exist, without a
// cycle, and that no variable is declared twice in the rule they expand to.
func (s *schematron) check(body []part, path []string) error {
	seen := map[string]bool{}
	var walk func(body []part, path []string) error
	walk = func(body []part, path []string) error {
		for _, p := range body {
			switch {
			case p.let != nil:
				if seen[p.let.name] {
					return fmt.Errorf("variable $%s declared twice", p.let.name)
				}
				seen[p.let.name] = true
			case p.extends != "":
				for _, x := range path {
					if x == p.extends {
						return fmt.Errorf("abstract rule %s extends itself", x)
					}
				}
				ab, ok := s.abstracts[p.extends]
				if !ok {
					return fmt.Errorf("abstract rule %s not found", p.extends)
				}
				if err := walk(ab, append(path, p.extends)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(body, path)
}

// used records the XSLT instructions replaced.
var used = map[string]bool{}

// missing are the abstract rules that a rule extends but that no file
// defines: the skeleton of ISO Schematron expands them to nothing.
var missing = map[string]bool{
	// Extended by PaymentMeansCheck, since the exclusion of CardAccount
	// (F-LIB242) was removed in the release of 15 September 2018.
	"CardAccountCheck": true,
}

// found records the missing abstract rules met.
var found = map[string]bool{}

// readPattern reads a pattern: its concrete rules, its variables, and its
// abstract rules, which it adds to those of s.
func (s *schematron) readPattern(n *node) (pattern, []let, error) {
	p := pattern{id: n.attr("id")}
	var lets []let
	for i := range n.Children {
		c := &n.Children[i]
		if c.XMLName.Space != nsSchematron {
			return p, nil, fmt.Errorf("pattern %s: unexpected element %s", p.id, c.XMLName.Local)
		}
		switch c.XMLName.Local {
		case "let":
			lets = append(lets, let{c.attr("name"), c.attr("value")})
		case "rule":
			body, err := s.readBody(c)
			if err != nil {
				return p, nil, fmt.Errorf("pattern %s, rule %s%s: %w", p.id, c.attr("id"), c.attr("context"), err)
			}
			if c.attr("abstract") == "true" {
				id := c.attr("id")
				if _, dup := s.abstracts[id]; dup || id == "" || c.attr("context") != "" {
					return p, nil, fmt.Errorf("pattern %s: abstract rule %q", p.id, id)
				}
				s.abstracts[id] = body
				s.order = append(s.order, id)
				continue
			}
			if c.attr("context") == "" {
				return p, nil, fmt.Errorf("pattern %s: rule without context", p.id)
			}
			p.rules = append(p.rules, rule{context: c.attr("context"), body: body})
		case "p", "title":
		default:
			return p, nil, fmt.Errorf("pattern %s: unexpected element %s", p.id, c.XMLName.Local)
		}
	}
	return p, lets, nil
}

// readBody reads the body of a rule.
func (s *schematron) readBody(r *node) ([]part, error) {
	var body []part
	for i := range r.Children {
		c := &r.Children[i]
		switch {
		case c.is(nsSchematron, "let"):
			body = append(body, part{let: &let{c.attr("name"), c.attr("value")}})
		case c.is(nsSchematron, "extends") && missing[c.attr("rule")]:
			found[c.attr("rule")] = true
		case c.is(nsSchematron, "extends"):
			body = append(body, part{extends: c.attr("rule")})
		case c.is(nsSchematron, "assert"), c.is(nsSchematron, "report"):
			a, err := readAssertion(c)
			if err != nil {
				return nil, err
			}
			s.count++
			body = append(body, part{assert: a})
		case c.XMLName.Space == nsXSL:
			key := c.XMLName.Local + " " + c.attr("name") + c.attr("test") + c.attr("select")
			f, ok := fragments[key]
			if !ok {
				return nil, fmt.Errorf("unknown XSLT instruction %q", key)
			}
			got, err := fingerprint(c)
			if err != nil {
				return nil, err
			}
			if got != f.sum {
				return nil, fmt.Errorf("XSLT instruction %q changed (SHA-256 %s): review its replacement", key, got)
			}
			if !used[key] {
				for _, p := range f.parts {
					if p.assert != nil {
						s.count++
					}
				}
			}
			used[key] = true
			body = append(body, f.parts...)
		default:
			return nil, fmt.Errorf("unexpected element %s", c.XMLName.Local)
		}
	}
	return body, nil
}

// fingerprint returns the SHA-256 of an element in a canonical form: its
// elements with their attributes, and its text without the white space
// between elements or at the ends of a text, comments left out.
func fingerprint(n *node) (string, error) {
	var b strings.Builder
	b.WriteString("<" + n.XMLName.Local)
	writeAttrs(&b, n.Attrs)
	b.WriteString(">")
	d := xml.NewDecoder(bytes.NewReader(append(append([]byte(`<m xmlns:sch="`+nsSchematron+`" xmlns:xsl="`+nsXSL+`">`), n.Inner...), "</m>"...)))
	for depth := 0; ; {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth++; depth > 1 {
				b.WriteString("<" + t.Name.Local)
				writeAttrs(&b, t.Attr)
				b.WriteString(">")
			}
		case xml.EndElement:
			if depth--; depth > 0 {
				b.WriteString("</" + t.Name.Local + ">")
			}
		case xml.CharData:
			b.WriteString(strings.TrimSpace(reSpace.ReplaceAllString(string(t), " ")))
		}
	}
	h := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(h[:]), nil
}

func writeAttrs(b *strings.Builder, attrs []xml.Attr) {
	for _, a := range attrs {
		if a.Name.Space != "xmlns" && a.Name.Local != "xmlns" {
			fmt.Fprintf(b, " %s=%q", a.Name.Local, a.Value)
		}
	}
}

var (
	reSpace = regexp.MustCompile(`\s+`)
	// reID is the identifier that starts a message: "[F-INV007] ".
	reID = regexp.MustCompile(`^\[([A-Za-z0-9-]+)\]\s*`)
)

func readAssertion(n *node) (*assertion, error) {
	a := &assertion{test: n.attr("test"), report: n.XMLName.Local == "report"}
	if a.test == "" {
		return nil, errors.New("assertion without test")
	}
	text, values, err := message(n.Inner)
	if err != nil {
		return nil, err
	}
	m := reID.FindStringSubmatch(text)
	if m == nil {
		return nil, fmt.Errorf("message %q without identifier", text)
	}
	a.id, a.msg, a.values = m[1], text[len(m[0]):], values
	return a, nil
}

// message returns the text of a message, its value-of and name elements
// written %s (a literal % written %% when there are some), and the
// expressions of these elements.
func message(inner []byte) (string, []string, error) {
	d := xml.NewDecoder(bytes.NewReader(append(append([]byte(`<m xmlns:sch="`+nsSchematron+`" xmlns:xsl="`+nsXSL+`">`), inner...), "</m>"...)))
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
			case t.Name.Local == "value-of" && (t.Name.Space == nsSchematron || t.Name.Space == nsXSL):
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

func severity(id string) string {
	if strings.HasPrefix(id, "W-") {
		return "rules.Warning"
	}
	return "rules.Error"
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
		switch {
		case p.let != nil:
			fmt.Fprintf(b, "%s{Let: &let{Name: %q, Value: %q}},\n", indent, p.let.name, collapse(p.let.value))
		case p.extends != "":
			fmt.Fprintf(b, "%s{Extends: %q},\n", indent, p.extends)
		default:
			a := p.assert
			fmt.Fprintf(b, "%s{Assert: &assertion{ID: %q, Flag: %s,", indent, a.id, severity(a.id))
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
	fmt.Fprintf(&b, `// Code generated by internal/rules/dk/gen; DO NOT EDIT.

// Source: OIOUBL schematron %s of %s of the Danish Business Authority
// (Erhvervsstyrelsen), published on
// %s
// (archive %s, SHA-256
// %s):
// the schematrons of the invoice and of the credit note in Stylesheets/SCH,
// and the files they include. The rule identifiers, tests, variables and
// messages are reproduced from them.

package dk

import "github.com/ritoon/zerechnung/internal/rules"

// Version is the version of the OIOUBL schematron whose rules the package
// implements.
const Version = %q

// codelists are the variables of OIOUBL_Codelist_Schematron.xml, global
// in both schematrons: the code lists, written ',code,code,'.
var codelists = []let{
`, version, date, page, archive, sum, version)
	for _, l := range s.codelists {
		fmt.Fprintf(&b, "\t{Name: %q, Value: %q},\n", l.name, collapse(l.value))
	}
	b.WriteString("}\n\n// abstractRules are the abstract rules of OIOUBL_Common_Schematron.xml, by\n// identifier.\nvar abstractRules = map[string][]part{\n")
	for _, id := range s.order {
		fmt.Fprintf(&b, "\t%q: {\n", id)
		writeBody(&b, s.abstracts[id], "\t\t")
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n")
	for _, d := range s.docs {
		fmt.Fprintf(&b, "\n// %sSchema is %s.\nvar %sSchema = document{\n\tnamespaces: map[string]string{\n", d.name, d.file, d.name)
		for _, n := range d.ns {
			fmt.Fprintf(&b, "\t\t%q: %q,\n", n[0], n[1])
		}
		b.WriteString("\t},\n\tlets: []let{\n")
		for _, l := range d.lets {
			fmt.Fprintf(&b, "\t\t{Name: %q, Value: %q},\n", l.name, collapse(l.value))
		}
		b.WriteString("\t},\n\tpatterns: []pattern{\n")
		for _, p := range d.patterns {
			fmt.Fprintf(&b, "\t\t{ID: %q, Rules: []rule{\n", p.id)
			for _, r := range p.rules {
				fmt.Fprintf(&b, "\t\t\t{Context: %q, Body: []part{\n", collapse(r.context))
				writeBody(&b, r.body, "\t\t\t\t")
				b.WriteString("\t\t\t}},\n")
			}
			b.WriteString("\t\t}},\n")
		}
		b.WriteString("\t},\n}\n")
	}
	// The catalog, in schematron order.
	type entry struct{ id, desc string }
	var cat []entry
	seen := map[string]bool{}
	var walk func(body []part)
	walk = func(body []part) {
		for _, p := range body {
			switch {
			case p.extends != "":
				walk(s.abstracts[p.extends])
			case p.assert != nil && !seen[p.assert.id]:
				seen[p.assert.id] = true
				cat = append(cat, entry{p.assert.id, description(p.assert.msg, len(p.assert.values))})
			}
		}
	}
	for _, d := range s.docs {
		for _, p := range d.patterns {
			for _, r := range p.rules {
				walk(r.body)
			}
		}
	}
	// The assertions of abstract rules that no rule extends are not
	// checked: they are not in the catalog.
	b.WriteString("\n// schematronCatalog lists the rules of the schematrons, in schematron\n// order, the invoice first: the assertions of the abstract rules that no\n// rule extends are left out.\nvar schematronCatalog = []rules.RuleInfo{\n")
	for _, e := range cat {
		fmt.Fprintf(&b, "\t{ID: %q, Severity: %s, Description: %q},\n", e.id, severity(e.id), e.desc)
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// assertionCount is the number of assert and report elements of the\n// schematrons and of the files they include, with the reports that replace\n// their XSLT instructions.\nconst assertionCount = %d\n", s.count)
	skipped := 0
	for _, d := range s.docs {
		skipped += d.skipped
	}
	fmt.Fprintf(&b, "\n// skippedRules is the number of rules outside any pattern, left out.\nconst skippedRules = %d\n", skipped)
	return format.Source(b.Bytes())
}
