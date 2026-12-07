package facturx

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/schema"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// codeListUnraised lists the code list assertions of the BASIC, EN 16931 and
// EXTENDED schematrons of Factur-X 1.09.2 that TestEachCodeList cannot
// raise on an invoice that matches the XML schema of its profile, with the
// reason. The six rules on the type code of an additional document (BT-17,
// BT-18 and BG-24) take as context the type code that their predicate
// requires to be 130, 50 or 916: the type code they check is always this
// code, which is in their list.
var codeListUnraised = map[string]string{
	"FX-SCH-A-000559": "cannot fail: its context requires the value 130, a code of the list (the schema allows one ram:TypeCode)",
	"FX-SCH-A-000562": "cannot fail: its context requires the value 50, a code of the list (the schema allows one ram:TypeCode)",
	"FX-SCH-A-000565": "cannot fail: its context requires the value 916, a code of the list (the schema allows one ram:TypeCode)",
	"FX-SCH-A-000640": "cannot fail: its context requires the value 130, a code of the list (the schema allows one ram:TypeCode)",
	"FX-SCH-A-000643": "cannot fail: its context requires the value 50, a code of the list (the schema allows one ram:TypeCode)",
	"FX-SCH-A-000647": "cannot fail: its context requires the value 916, a code of the list (the schema allows one ram:TypeCode)",
}

// TestEachCodeList raises each code list assertion of the BASIC, EN 16931
// and EXTENDED schematrons, as TestLightCodeLists does for MINIMUM and BASIC
// WL, on an invoice that matches the XML schema of the profile. In a copy of
// EN16931_Einfach.cii.xml given the BT-24 of the profile, it builds the
// context of the rule, its predicates included, adds each missing element
// where the schema places it with the attributes and the elements that the
// schema requires, and gives the coded value a code out of every list. The
// assertion must be the only code list assertion raised, except those on
// the values that a predicate makes equal to the code. The assertions that
// cannot be raised are in codeListUnraised, with the reason.
func TestEachCodeList(t *testing.T) {
	const bad = "QQQ"
	en := readTestdata(t, "EN16931_Einfach.cii.xml")
	seen := map[string]bool{}
	for _, set := range []struct {
		p     invoice.Profile
		urn   string
		rules []codeRule
	}{
		{invoice.ProfileBasic, invoice.URNBasic, codeRulesBasic},
		{invoice.ProfileEN16931, invoice.URNEN16931, codeRulesEN16931},
		{invoice.ProfileExtended, invoice.URNExtended, codeRulesExtended},
	} {
		name := codeProfileName(set.p)
		base := strings.Replace(en, codeBT24, "<ram:ID>"+set.urn+"</ram:ID>", 1)
		t.Run(name, func(t *testing.T) {
			d := newCodeDoc(t, set.p, base)
			if r := d.validate(); len(r.Findings) > 0 {
				t.Fatalf("the invoice does not match the schema of the profile:\n%s", r)
			}
			if r := d.check(); codeFindings(r) != "" {
				t.Fatalf("code list assertions raised on the invoice:\n%s", r)
			}
		})
		for i := range set.rules {
			r := &set.rules[i]
			if r.id == "" {
				continue
			}
			seen[r.id] = true
			t.Run(name+"/"+r.id, func(t *testing.T) {
				if _, found := slices.BinarySearch(codeLists[r.list], bad); found {
					t.Fatalf("%q is in list %d", bad, r.cl)
				}
				why, unraised := codeListUnraised[r.id]
				d := newCodeDoc(t, set.p, base)
				n, reason := d.build(r, bad)
				if reason == "" {
					if v := d.validate(); len(v.Findings) > 0 {
						reason = "the schema of the profile rejects the invoice:\n" + v.String()
					}
				}
				switch {
				case reason != "" && !unraised:
					t.Fatalf("%s (%s) cannot be raised: %s", r.id, r.ctx, reason)
				case reason != "" && reason != why:
					t.Fatalf("%s (%s) cannot be raised: %s; codeListUnraised says: %s", r.id, r.ctx, reason, why)
				case reason != "":
					return
				case unraised:
					t.Fatalf("%s (%s) is in codeListUnraised, but can be raised", r.id, r.ctx)
				}
				rep := d.check()
				raised := false
				for _, f := range rep.Findings {
					switch {
					case f.Rule == r.id && f.Path == n.Path():
						raised = true
						if f.Severity != rules.Error || f.Line == 0 || !strings.Contains(f.Message, "code list") {
							t.Errorf("incomplete finding %+v", f)
						}
					case codeIDs[f.Rule] && !d.forced[f.Path]:
						t.Errorf("%s raised too, on %s", f.Rule, f.Path)
					}
				}
				if !raised {
					t.Errorf("%s (%s) not raised on %s:\n%s", r.id, r.ctx, n.Path(), rep)
				}
			})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(codeListUnraised)) {
		if !seen[id] {
			t.Errorf("%s is in codeListUnraised, but is not a code list assertion of BASIC, EN 16931 or EXTENDED", id)
		}
	}
}

// codePrefixes are the conventional prefixes of the namespaces of CII.
var codePrefixes = map[string]string{rules.NSRsm: "rsm", rules.NSRam: "ram", rules.NSUdt: "udt", rules.NSQdt: "qdt"}

// codeDoc is an invoice that TestEachCodeList edits.
type codeDoc struct {
	t      *testing.T
	p      invoice.Profile
	root   *xmltree.Node
	added  []*xmltree.Node        // elements added, in the order of their addition
	set    map[*xmltree.Node]bool // elements whose value is set on purpose
	forced map[string]bool        // paths of the elements that a predicate makes equal to the code
}

func newCodeDoc(t *testing.T, p invoice.Profile, data string) *codeDoc {
	t.Helper()
	root, err := xmltree.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	d := &codeDoc{t: t, p: p, root: root, set: map[*xmltree.Node]bool{}, forced: map[string]bool{}}
	d.prune(root, schema.Root(p))
	return d
}

// prune removes from n, of type t, the descendants that the schema of the
// profile does not admit: those of EN 16931 in a BASIC invoice.
func (d *codeDoc) prune(n *xmltree.Node, t schema.Type) {
	n.Children = slices.DeleteFunc(n.Children, func(c *xmltree.Node) bool { return !t.Child(c.Name).Valid() })
	for _, c := range n.Children {
		d.prune(c, t.Child(c.Name))
	}
}

// doc returns the invoice to check: the XML of a Factur-X PDF for EN 16931,
// whose Factur-X schematron and schema only apply there.
func (d *codeDoc) doc() *rules.Doc {
	doc := rules.NewDoc(d.root, invoice.ProfileUnknown)
	if doc.Profile != d.p {
		d.t.Fatalf("profile %s, want %s", doc.Profile, d.p)
	}
	doc.Hybrid = d.p == invoice.ProfileEN16931
	return doc
}

// validate returns the findings of the XML schema of the profile.
func (d *codeDoc) validate() *rules.Report {
	r := &rules.Report{}
	schema.Check(&rules.Checker{Doc: d.doc(), Report: r, Source: rules.SourceSyntax})
	return r
}

// check returns the findings of the Factur-X rules.
func (d *codeDoc) check() *rules.Report {
	r := &rules.Report{}
	Check(&rules.Checker{Doc: d.doc(), Report: r, Source: rules.SourceFacturX})
	return r
}

// typeOf returns the type of n in the schema of the profile.
func (d *codeDoc) typeOf(n *xmltree.Node) schema.Type {
	if n.Parent == nil {
		return schema.Root(d.p)
	}
	return d.typeOf(n.Parent).Child(n.Name)
}

// child returns the first child of n named name. When there is none, it
// adds one where the schema of the profile places it, or last when the
// schema has no such child.
func (d *codeDoc) child(n *xmltree.Node, name string) *xmltree.Node {
	if c := n.Elem(name); c != nil {
		return c
	}
	pt := d.typeOf(n)
	ct := pt.Child(name)
	space, at := rules.NSRam, len(n.Children)
	if ct.Valid() {
		space, at = ct.Space(), 0
		for i, s := range n.Children {
			if st := pt.Child(s.Name); st.Valid() && st.Pos() <= ct.Pos() {
				at = i + 1
			}
		}
	}
	c := &xmltree.Node{Name: name, Space: space, Prefix: codePrefixes[space], Parent: n, Line: n.Line}
	n.Children = slices.Insert(n.Children, at, c)
	d.added = append(d.added, c)
	return c
}

// walk returns the first element that path selects from n (see codeCond),
// adding the missing ones.
func (d *codeDoc) walk(n *xmltree.Node, path string) *xmltree.Node {
	if rest, ok := strings.CutPrefix(path, "/"); ok {
		for n.Parent != nil {
			n = n.Parent
		}
		first, tail, _ := strings.Cut(rest, "/")
		if n.Name != first {
			d.t.Fatalf("path %s does not start at the root element %s", path, n.Name)
		}
		path = tail
	}
	for step := range strings.SplitSeq(path, "/") {
		switch step {
		case "..":
			n = n.Parent
		case ".", "":
		default:
			n = d.child(n, step)
		}
	}
	return n
}

// build builds the context of r with the code bad and returns the element
// checked. When r cannot be raised, it returns the reason.
func (d *codeDoc) build(r *codeRule, bad string) (*xmltree.Node, string) {
	steps := strings.Split(r.path, "/")
	if d.root.Name != steps[0] {
		d.t.Fatalf("path %s does not start at the root element %s", r.path, d.root.Name)
	}
	stack := []*xmltree.Node{d.root}
	for _, step := range steps[1:] {
		stack = append(stack, d.child(stack[len(stack)-1], step))
	}
	n := stack[len(stack)-1]
	for _, w := range r.when {
		d.satisfy(stack[w.step], &w.cond, bad)
	}
	switch {
	case r.attr != "":
		setAttr(n, r.attr, bad)
	case d.set[n]:
		// A predicate of the context gives the element its value.
		if d.typeOf(n).Max() != 1 {
			d.t.Fatalf("a predicate sets %s, which the schema lets repeat", n.Path())
		}
		if _, found := slices.BinarySearch(codeLists[r.list], n.Text); found {
			return n, fmt.Sprintf("cannot fail: its context requires the value %s, a code of the list (the schema allows one %s:%s)", n.Text, n.Prefix, n.Name)
		}
	default:
		n.Text, n.Children = bad, nil
		d.set[n] = true
	}
	for _, a := range slices.Clone(d.added) {
		d.fill(a)
	}
	for _, a := range d.added {
		if d.set[a] || a == n {
			continue
		}
		if c := d.rule(a); c != nil && c.id != "" {
			if c.attr == "" {
				a.Text = codeLists[c.list][0]
			} else if _, ok := a.LookupAttr(c.attr); ok {
				setAttr(a, c.attr, codeLists[c.list][0])
			}
		}
	}
	if !r.matches(stack) {
		d.t.Fatalf("the context of %s does not match %s", r.id, n.Path())
	}
	if c := d.rule(n); c != r {
		return n, "cannot be reached: the rule of " + c.id + " takes its context first"
	}
	return n, ""
}

// rule returns the first rule of the pattern whose context matches n, or
// nil.
func (d *codeDoc) rule(n *xmltree.Node) *codeRule {
	var stack []*xmltree.Node
	for m := n; m != nil; m = m.Parent {
		stack = append(stack, m)
	}
	slices.Reverse(stack)
	t := codeTries()[d.p]
	for _, m := range stack {
		if t = t.next[m.Name]; t == nil {
			return nil
		}
	}
	for _, r := range t.rules {
		if r.matches(stack) {
			return r
		}
	}
	return nil
}

// satisfy edits n so that the predicate c holds on it; bad is the value
// given to the coded attribute that a codeAttrText predicate compares.
func (d *codeDoc) satisfy(n *xmltree.Node, c *codeCond, bad string) {
	d.t.Helper()
	switch c.op {
	case codeText:
		m := d.walk(n, c.path)
		m.Text, m.Children = c.val, nil
		d.set[m] = true
	case codeAttrValue:
		setAttr(n, c.attr, c.val)
	case codeAttrText:
		m := d.walk(n, c.path)
		m.Text, m.Children = bad, nil
		d.set[m] = true
		d.forced[m.Path()] = true
		setAttr(n, c.attr, bad)
	case codeAnd:
		d.satisfy(n, &c.sub[0], bad)
		d.satisfy(n, &c.sub[1], bad)
	case codeNot:
		if c.sub[0].op != codeAttr {
			d.t.Fatalf("predicate not(%+v) not supported", c.sub[0])
		}
		n.Attrs = slices.DeleteFunc(n.Attrs, func(a xmltree.Attr) bool { return a.Name == c.sub[0].attr })
	default:
		d.t.Fatalf("predicate %+v not supported", *c)
	}
	if !c.eval(n) {
		d.t.Fatalf("predicate %+v still false", *c)
	}
}

// fill gives n, an added element, the attributes and the child elements
// that the schema of the profile requires, with a value.
func (d *codeDoc) fill(n *xmltree.Node) {
	t := d.typeOf(n)
	names, required := t.Attrs()
	for i, a := range names {
		if _, ok := n.LookupAttr(a); required[i] && !ok {
			v := "X"
			if a == "format" {
				v = "102"
			}
			setAttr(n, a, v)
		}
	}
	if t.Simple() {
		if n.Text == "" && !d.set[n] {
			n.Text = codeValue(n.Name, t.ValueKind())
		}
		return
	}
	for _, c := range t.Children() {
		if c.Min() > 0 && n.Elem(c.Name()) == nil {
			d.fill(d.child(n, c.Name()))
		}
	}
}

// codeValue returns a value of the simple element name, of the lexical
// space kind (see schema.Type.ValueKind).
func codeValue(name, kind string) string {
	switch kind {
	case "decimal", "integer":
		return "1"
	case "boolean":
		return "true"
	case "date":
		return "2024-01-01"
	case "base64":
		return "AA=="
	}
	if strings.HasSuffix(name, "DateTimeString") || strings.HasSuffix(name, "DateString") {
		return "20240101"
	}
	return "X"
}
