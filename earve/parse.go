package earve

import (
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// ErrNotEArve is returned (wrapped) by Parse when the document is
// well-formed XML but not an Estonian e-invoice: its root element is not
// E_Invoice in no namespace.
var ErrNotEArve = errors.New("earve: not an Estonian e-invoice (root element E_Invoice in no namespace)")

// Issue is a value that could not be read: a malformed amount, date or
// attached file. The corresponding field of the invoice is left empty.
type Issue struct {
	Path    string // location of the element, as given by xmltree.Node.Path
	Line    int    // line of the element in the document, 1-based
	Message string
}

// String formats the issue as "line <Line>: <Path>: <Message>", or as its
// message alone for an issue of the whole file.
func (i Issue) String() string {
	if i.Path == "" {
		return i.Message
	}
	return "line " + strconv.Itoa(i.Line) + ": " + i.Path + ": " + i.Message
}

// IssuesError is the error returned by Parse and ParseAll, together with
// the invoices, when some values could not be read. Everything else was
// read: a caller that tolerates incomplete data can use the invoices and
// inspect Issues with errors.As.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		if e.Issues[0].Path == "" {
			return "earve: " + e.Issues[0].Message
		}
		return "earve: unreadable value at " + e.Issues[0].String()
	}
	return "earve: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsEArve reports whether root is the root element of an Estonian
// e-invoice: E_Invoice in no namespace.
func IsEArve(root *xmltree.Node) bool {
	return root != nil && root.Name == "E_Invoice" && root.Space == ""
}

// Version returns the version of the description that the Estonian
// e-invoice whose root element is root follows, as its header gives it
// (Header/Version: 1.2.EN, 1.2, 1.11…), or "" when root is not an Estonian
// e-invoice or has no version.
func Version(root *xmltree.Node) string {
	if !IsEArve(root) {
		return ""
	}
	for _, c := range root.Children {
		if c.Name == "Header" && c.Space == "" {
			for _, k := range c.Children {
				if k.Name == "Version" && k.Space == "" {
					return strings.TrimSpace(k.Text)
				}
			}
		}
	}
	return ""
}

// Parse reads an Estonian e-invoice file that holds a single invoice. For a
// file with several invoices, it returns the first invoice and an
// *IssuesError that says how many there are: ParseAll reads them all.
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not E_Invoice in no namespace (the error then wraps ErrNotEArve).
// When some values cannot be read, Parse returns the invoice with the
// corresponding fields empty and an *IssuesError listing them.
func Parse(data []byte) (*invoice.Invoice, error) {
	invs, err := ParseAll(data)
	if len(invs) == 0 {
		return nil, err
	}
	if len(invs) > 1 {
		is := Issue{Message: "the file holds " + strconv.Itoa(len(invs)) + " invoices; only the first is read, ParseAll reads them all"}
		var ie *IssuesError
		if errors.As(err, &ie) {
			ie.Issues = append(ie.Issues, is)
		} else {
			err = &IssuesError{Issues: []Issue{is}}
		}
	}
	return invs[0], err
}

// ParseAll reads an Estonian e-invoice file: one invoice per Invoice
// element, each with the data of the header of the file in its national
// block (see invoice.Estonia).
//
// It fails, with no invoice, only when data is not well-formed XML or its
// root is not E_Invoice in no namespace (the error then wraps ErrNotEArve).
// When some values cannot be read, ParseAll returns the invoices with the
// corresponding fields empty and an *IssuesError listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// documentation of the package describes it, and the rest to the national
// blocks of the model (see invoice.Estonia). The invoices have the EN 16931
// profile (invoice.ProfileEN16931). The totals of EN 16931 that the
// document does not give, as an invoice without the EN extension does not
// give the sums of the allowances and charges (BT-107, BT-108) and the total
// without VAT (BT-109), are derived from the lines, the allowances and
// charges and the VAT breakdown.
//
// Nothing is dropped, except the values that Marshal derives when they are
// the values it would write (the description of the EN extension records,
// the VAT amounts of the lines and of the allowances and charges, the
// amounts with VAT, the repeated currency, due date and amount due of the
// payment information, the number of invoices and their total in the
// footer): the elements and attributes that the model does not carry, and
// the derived values that differ from the ones Marshal writes, are kept as
// extensions (see invoice.Extension), in the Extensions field of the value
// that encloses them (the invoice, a party, a line…), with paths made of
// the names of the elements ("InvoiceSumGroup/Balance"). Those of the file
// header and footer are kept by the first invoice, with paths that start
// with E_Invoice ("E_Invoice/Footer"). Invoice.Unmodeled lists them.
func ParseAll(data []byte) ([]*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("earve: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	invs, issues := ParseTree(root)
	if len(issues) > 0 {
		return invs, &IssuesError{Issues: issues}
	}
	return invs, nil
}

// ParseTree reads an Estonian e-invoice file from an already parsed tree
// (see ParseAll). If root is not an Estonian e-invoice, it returns no
// invoice and a single issue that says why.
func ParseTree(root *xmltree.Node) ([]*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	f := &file{}
	var invNodes []*xmltree.Node
	for _, c := range root.Children {
		if c.Space == "" && c.Name == "Invoice" {
			invNodes = append(invNodes, c)
		}
	}
	// The header first: its data goes to every invoice.
	var hdr invoice.Estonia
	var test bool
	var fileExt []invoice.Extension
	r := &reader{file: f, ext: &fileExt, path: []string{"E_Invoice"}}
	r.keepAttrs(root, "E_Invoice", nil)
	var footer *xmltree.Node
	r.children(root, names("Invoice"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "Header":
			r.header(c, &hdr, &test)
		case "Invoice":
		case "Footer":
			footer = c
		default:
			return false
		}
		return true
	})
	var invs []*invoice.Invoice
	for _, n := range invNodes {
		et := hdr
		inv := &invoice.Invoice{Profile: invoice.ProfileEN16931, TestIndicator: test, Estonia: &et}
		ir := &reader{file: f, inv: inv, et: &et}
		ir.invoice(n)
		// The date and the identifier of the file that Marshal derives.
		if et.FileDate.Compare(inv.IssueDate) == 0 {
			et.FileDate = invoice.Date{}
		}
		if et.FileID == cut(inv.Number, 20) {
			et.FileID = ""
		}
		invs = append(invs, inv)
	}
	if footer != nil {
		r.footer(footer, invs)
	}
	if len(fileExt) > 0 {
		if len(invs) > 0 {
			invs[0].Extensions = append(invs[0].Extensions, fileExt...)
		}
	}
	for _, inv := range invs {
		if isZero(inv.Estonia) {
			inv.Estonia = nil
		}
	}
	return invs, f.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotEArve
	case IsEArve(root):
		return nil
	case root.Name == "E_Invoice":
		return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotEArve, root.Name, root.Space)
	}
	return fmt.Errorf("%w: root element is <%s>", ErrNotEArve, root.Name)
}

// file holds what the readers of the invoices of a file share.
type file struct {
	issues []Issue
	buf    []byte
}

// reader maps an Estonian e-invoice to the model.
//
// Every element and attribute of the document is either read into a field of
// the model or kept as an extension: each container function handles the
// children it knows and passes the others to unread. Extensions go to the
// value being read whose Extensions field is ext, with a path relative to the
// element of that value (path holds the names of the elements). The values
// that repeat another one, or that Marshal derives, are checked once the
// invoice is read (see later).
type reader struct {
	*file

	ext  *[]invoice.Extension
	path []string

	inv *invoice.Invoice
	et  *invoice.Estonia

	// The values read before they are placed, and the ones that repeat
	// another value, checked by finish.
	lines     []*lineState
	charges   []*invoice.AllowanceCharge
	breakdown []*invoice.VATBreakdown
	means     *invoice.PaymentMeans
	terms     *invoice.PaymentTerms
	typeAttr  string // attribute type of InvoiceInformation/Type: DEB or CRE
	typeCode  string // InvoiceInformationEN/InvoiceTypeCode
	docName   string
	invoiceID string
	regNumber string
	sellerReg string
	refNumber string // InvoiceInformation/PaymentReferenceNumber
	refID     string // PaymentInfo/PaymentRefId
	payDesc   string // PaymentInfo/PaymentDescription
	payable   string
	paymentID string
	payerName string
	payToName string
	totals    map[string]bool  // the totals the document gives
	addEN     int              // AdditionEN of the document read so far
	seen      map[string]*bool // the EN extension records of the invoice read so far

	pending []func()
}

// lineState is a line being read, with its allowances and charges.
type lineState struct {
	l       invoice.Line
	charges []*invoice.AllowanceCharge
	addEN   int // AdditionEN of the line read so far
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// attr returns the trimmed value of the unqualified attribute name of n.
func attr(n *xmltree.Node, name string) string {
	for _, a := range n.Attrs {
		if a.Name == name && a.Prefix == "" {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// holder is the state saved by hold.
type holder struct {
	ext  *[]invoice.Extension
	path []string
}

// hold makes the value whose Extensions field is ext the receiver of the
// extensions found until release, with paths relative to n, its element.
// The attributes of n itself, but the known ones, are kept with an empty
// path.
func (r *reader) hold(n *xmltree.Node, ext *[]invoice.Extension, known ...string) holder {
	h := holder{r.ext, r.path}
	r.ext, r.path = ext, r.path[len(r.path):]
	r.keepAttrs(n, "", known)
	return h
}

func (r *reader) release(h holder) { r.ext, r.path = h.ext, h.path }

// enter starts reading the children of the container n: its attributes,
// but the known ones, are kept as extensions and its name extends the path.
func (r *reader) enter(n *xmltree.Node, known []string) {
	r.keepAttrs(n, r.attrPath(n), known)
	r.path = append(r.path, qname(n))
}

func (r *reader) leave() { r.path = r.path[:len(r.path)-1] }

// unread keeps n, a child of the current container, as an extension.
func (r *reader) unread(n *xmltree.Node) {
	r.buf = appendElement(r.buf[:0], n)
	*r.ext = append(*r.ext, invoice.Extension{Path: strings.Join(r.path, "/"), XML: string(r.buf)})
}

// keepAttr keeps the attribute name of n, a child of the current container,
// as an extension.
func (r *reader) keepAttr(n *xmltree.Node, name string) {
	for _, a := range n.Attrs {
		if a.Name == name && a.Prefix == "" {
			*r.ext = append(*r.ext, invoice.Extension{Path: r.attrPath(n), Attr: a.Name, Value: a.Value})
		}
	}
}

// keepAttrs keeps the attributes of n but the known ones, whose location is
// path (see attrPath). Qualified attributes (xsi:noNamespaceSchemaLocation…)
// are not part of the data.
func (r *reader) keepAttrs(n *xmltree.Node, path string, known []string) {
	for _, a := range n.Attrs {
		if a.Prefix != "" || slices.Contains(known, a.Name) {
			continue
		}
		*r.ext = append(*r.ext, invoice.Extension{Path: path, Attr: a.Name, Value: a.Value})
	}
}

// attrPath returns the location of n, a child of the current container:
// the current path followed by the name of n, with its occurrence number
// when it is not the first child of that name.
func (r *reader) attrPath(n *xmltree.Node) string {
	name := qname(n)
	if p := n.Parent; p != nil {
		k := 0
		for _, s := range p.Children {
			if s == n {
				break
			}
			if s.Name == n.Name && s.Space == n.Space {
				k++
			}
		}
		if k > 0 {
			name += "[" + strconv.Itoa(k+1) + "]"
		}
	}
	if len(r.path) == 0 {
		return name
	}
	return strings.Join(r.path, "/") + "/" + name
}

// later runs f once the invoice is read, with the location and the
// receiver of the extensions of now: to check a value that repeats another
// one, or that Marshal derives, against the values read after it.
func (r *reader) later(f func()) {
	path, ext := slices.Clone(r.path), r.ext
	r.pending = append(r.pending, func() {
		p, e := r.path, r.ext
		r.path, r.ext = path, ext
		f()
		r.path, r.ext = p, e
	})
}

// qname returns the name of n, with its prefix when it is in a namespace.
func qname(n *xmltree.Node) string {
	if n.Prefix != "" {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML: the elements in no namespace
// are written with their name alone, the other elements keep their prefix
// and get a namespace declaration. The qualified attributes (xsi:…) are not
// kept, except xml:lang and the like.
func appendElement(b []byte, n *xmltree.Node) []byte {
	name, decl := qname(n), ""
	if n.Space != "" {
		if n.Prefix != "" {
			decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		} else {
			decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		}
	} else if n.Parent != nil && n.Parent.Space != "" && n.Parent.Prefix == "" {
		decl = `xmlns=""`
	}
	b = append(b, '<')
	b = append(b, name...)
	if decl != "" {
		b = append(b, ' ')
		b = append(b, decl...)
	}
	for _, a := range n.Attrs {
		if a.Prefix != "" && a.Prefix != "xml" {
			continue
		}
		b = append(b, ' ')
		if a.Prefix != "" {
			b = append(b, a.Prefix...)
			b = append(b, ':')
		}
		b = append(b, a.Name...)
		b = append(b, '=', '"')
		b = xmlenc.AppendEscaped(b, a.Value, true)
		b = append(b, '"')
	}
	b = append(b, '>')
	if len(n.Children) == 0 {
		b = xmlenc.AppendEscaped(b, n.Text, false)
	} else {
		for _, c := range n.Children {
			b = appendElement(b, c)
		}
	}
	b = append(b, '<', '/')
	b = append(b, name...)
	return append(b, '>')
}

// names returns the set of names.
func names(s ...string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, n := range s {
		m[n] = true
	}
	return m
}

// children reads the children of n, whose element is the current
// container or the element of the value held: f handles each element in no
// namespace the first time it appears, or each time when multi holds its
// name, and returns false for an element it does not take. The other
// elements are kept as extensions.
func (r *reader) children(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	seen := map[string]bool{}
	for _, c := range n.Children {
		if c.Space != "" || seen[c.Name] && !multi[c.Name] || !f(c) {
			r.unread(c)
			continue
		}
		seen[c.Name] = true
	}
}

// fields reads the children of the container n with f (see children). The
// attributes of n but the known ones are kept as extensions.
func (r *reader) fields(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool, known ...string) {
	r.enter(n, known)
	r.children(n, multi, f)
	r.leave()
}

// text returns the trimmed text of the leaf n and keeps its attributes but
// the known ones, and its child elements.
func (r *reader) text(n *xmltree.Node, known ...string) string {
	r.keepAttrs(n, r.attrPath(n), known)
	if len(n.Children) > 0 {
		r.path = append(r.path, qname(n))
		for _, k := range n.Children {
			r.unread(k)
		}
		r.leave()
	}
	return strings.TrimSpace(n.Text)
}

// leaf reports whether n is a leaf without attributes, whose text alone
// is its value.
func leaf(n *xmltree.Node) bool {
	for _, a := range n.Attrs {
		if a.Prefix == "" {
			return false
		}
	}
	return len(n.Children) == 0
}

// decimal reads an amount, a rate or a quantity (xs:decimal).
func (r *reader) decimal(n *xmltree.Node, known ...string) invoice.Decimal {
	return r.parseDecimal(n, r.text(n, known...))
}

func (r *reader) parseDecimal(n *xmltree.Node, s string) invoice.Decimal {
	if s == "" {
		return invoice.Decimal{}
	}
	d, err := invoice.ParseDecimal(s)
	if err != nil {
		r.issue(n, err.Error())
		return invoice.Decimal{}
	}
	return d
}

// date reads a date (xs:date, 2006-01-02).
func (r *reader) date(n *xmltree.Node) invoice.Date {
	s := r.text(n)
	if s == "" {
		return invoice.Date{}
	}
	d, err := invoice.ParseISODate(s)
	if err != nil {
		r.issue(n, err.Error())
		return invoice.Date{}
	}
	return d
}

// yes reads a YesNoType: YES or NO.
func yes(s string) bool { return s == "YES" }

// sameText checks the leaf n, which repeats the value want: it is kept as
// an extension when it gives another value.
func (r *reader) sameText(n *xmltree.Node, want string) {
	if !leaf(n) || strings.TrimSpace(n.Text) != want {
		r.unread(n)
	}
}

// sameDecimal checks the leaf n, which holds the value want that Marshal
// derives: it is kept as an extension when it gives another value.
func (r *reader) sameDecimal(n *xmltree.Node, want invoice.Decimal) {
	if !leaf(n) {
		r.unread(n)
		return
	}
	s := strings.TrimSpace(n.Text)
	d, err := invoice.ParseDecimal(s)
	if err != nil || !want.IsSet() || !d.Equal(want) {
		r.unread(n)
	}
}

// dupText reads the leaf n, which repeats the value *v: it gives *v when *v
// is empty, and is kept as an extension when it gives another value.
func (r *reader) dupText(n *xmltree.Node, v *string) bool {
	s := strings.TrimSpace(n.Text)
	switch {
	case !leaf(n):
		return false
	case *v == "":
		*v = s
	}
	return s == *v
}

// dupDecimal is dupText for a decimal.
func (r *reader) dupDecimal(n *xmltree.Node, v *invoice.Decimal) bool {
	if !leaf(n) {
		return false
	}
	d := r.parseDecimal(n, strings.TrimSpace(n.Text))
	switch {
	case !d.IsSet():
		return strings.TrimSpace(n.Text) == "" && !v.IsSet()
	case !v.IsSet():
		*v = d
		return true
	}
	return d.Equal(*v)
}

// header reads the header of the file (Header).
func (r *reader) header(n *xmltree.Node, et *invoice.Estonia, test *bool) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Test":
			*test = yes(r.text(c))
		case "Date":
			et.FileDate = r.date(c)
		case "FileId":
			et.FileID = r.text(c)
		case "AppId":
			et.AppID = r.text(c)
		case "Version":
			r.text(c) // the version is that of what Marshal writes
		case "SenderId":
			et.SenderID = r.text(c)
		case "ReceiverId":
			et.ReceiverID = r.text(c)
		case "ContractId":
			et.ContractID = r.text(c)
		case "PayeeAccountNumber":
			et.PayeeAccountNumber = r.text(c)
		default:
			return false
		}
		return true
	})
}

// footer checks the footer of the file (Footer): the number of invoices
// and the sum of their amounts due, which Marshal derives.
func (r *reader) footer(n *xmltree.Node, invs []*invoice.Invoice) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TotalNumberInvoices":
			r.sameText(c, strconv.Itoa(len(invs)))
		case "TotalAmount":
			r.sameDecimal(c, fileTotal(invs))
		default:
			return false
		}
		return true
	})
}

// invoiceAttrs are the attributes of Invoice that the model carries.
var invoiceAttrs = []string{"invoiceId", "serviceId", "regNumber", "channelId", "channelAddress", "factoring", "templateId",
	"languageId", "presentment", "invoiceGlobUniqId", "sellerContractId", "sellerRegnumber"}

// invoice reads an invoice (Invoice) and its attributes.
func (r *reader) invoice(n *xmltree.Node) {
	inv, et := r.inv, r.et
	r.totals = map[string]bool{}
	r.seen = map[string]*bool{}
	r.hold(n, &inv.Extensions, invoiceAttrs...)
	r.invoiceID = attr(n, "invoiceId")
	r.regNumber = attr(n, "regNumber")
	r.sellerReg = attr(n, "sellerRegnumber")
	et.ServiceID = attr(n, "serviceId")
	et.ChannelID = attr(n, "channelId")
	et.ChannelAddress = attr(n, "channelAddress")
	et.Factoring = yes(attr(n, "factoring"))
	et.TemplateID = attr(n, "templateId")
	inv.Language = attr(n, "languageId")
	et.Presentment = yes(attr(n, "presentment"))
	et.GlobalID = attr(n, "invoiceGlobUniqId")
	et.SellerContractID = attr(n, "sellerContractId")
	sumGroups := 0
	r.children(n, names("InvoiceSumGroup", "AdditionalInformation"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "InvoiceParties":
			r.parties(c)
		case "InvoiceInformation":
			r.information(c)
		case "InvoiceSumGroup":
			// The second group, in another currency, has no EN 16931 term.
			if sumGroups++; sumGroups > 1 {
				return false
			}
			r.sumGroup(c)
		case "InvoiceItem":
			r.items(c)
		case "AdditionalInformation":
			return r.extension(c, "SellerTaxRepPartyEN", r.once("SellerTaxRepPartyEN"), false, func(k *xmltree.Node) {
				p := new(invoice.Party)
				inv.SellerTaxRepresentative = p
				h := r.hold(k, &p.Extensions)
				r.party(k, p)
				r.release(h)
			}) || r.extension(c, "PaymentInfoEN", r.once("PaymentInfoEN"), false, r.paymentEN)
		case "AttachmentFile":
			r.attachment(c)
		case "PaymentInfo":
			r.payment(c)
		default:
			return false
		}
		return true
	})
	r.finish()
}

// The descriptions of the extension records of the EN extension
// (InformationContent, mandatory), which Marshal writes, after the examples
// of the syntax binding of ITL.
var descriptions = map[string]string{
	"InvoiceInformationEN": "Additional EN invoice information.",
	"PaymentInfoEN":        "Additional payment information for EN invoice.",
	"PartyEN":              "Additional party information for EN invoice.",
	"MailAddressEN":        "Additional address information for EN invoice.",
	"VATEN":                "Additional VAT information for EN invoice.",
	"AdditionEN":           "Allowance and charge information for EN invoice.",
	"InvoiceSumGroupEN":    "Additional document level information for EN invoice.",
	"ItemEntryEN":          "Additional item entry information for EN invoice.",
	"SellerTaxRepPartyEN":  "Seller tax representative information for EN invoice.",
}

// extension reads the extension record n (ExtensionRecord) whose
// extensionId is id: read reads the element id of its CustomContent, each
// one when multi is set, the first otherwise. It returns false, so that n is
// kept as an extension, when n is not such a record, or when once is set
// and a record of this kind was already read (once is then set).
func (r *reader) extension(n *xmltree.Node, id string, once *bool, multi bool, read func(k *xmltree.Node)) bool {
	if attr(n, "extensionId") != id || once != nil && *once {
		return false
	}
	if once != nil {
		*once = true
	}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "InformationContent":
			r.sameText(c, descriptions[id])
		case "CustomContent":
			r.enter(c, nil)
			done := false
			for _, k := range c.Children {
				if k.Space == "" && k.Name == id && (multi || !done) {
					read(k)
					done = true
				} else {
					r.unread(k)
				}
			}
			r.leave()
		default:
			return false
		}
		return true
	}, "extensionId")
	return true
}

// once returns the flag of the extension record id of the invoice, which
// it has once (see extension).
func (r *reader) once(id string) *bool {
	if r.seen[id] == nil {
		r.seen[id] = new(bool)
	}
	return r.seen[id]
}

// parties reads the parties of the invoice (InvoiceParties).
func (r *reader) parties(n *xmltree.Node) {
	inv := r.inv
	r.fields(n, nil, func(c *xmltree.Node) bool {
		var p *invoice.Party
		switch c.Name {
		case "SellerParty":
			p = &inv.Seller
		case "BuyerParty":
			p = &inv.Buyer
		case "RecipientParty":
			inv.Invoicee = new(invoice.Party)
			p = inv.Invoicee
		case "DeliveryParty":
			inv.ShipTo = new(invoice.Party)
			p = inv.ShipTo
		case "PayerParty":
			inv.Payer = new(invoice.Party)
			p = inv.Payer
		case "FactorParty":
			inv.Payee = new(invoice.Party)
			p = inv.Payee
		default:
			return false
		}
		h := r.hold(c, &p.Extensions)
		r.party(c, p)
		r.release(h)
		return true
	})
}

// party reads a party (SellerPartyRecord or BillPartyRecord), whose element
// is the one of the value held.
func (r *reader) party(n *xmltree.Node, p *invoice.Party) {
	ep := new(invoice.EstoniaParty)
	var partyEN bool
	r.children(n, names("AccountInfo", "Extension"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "GLN":
			if v := r.text(c); v != "" {
				p.IDs = append(p.IDs, invoice.Identifier{ID: v, Scheme: invoice.SchemeGLN})
			}
		case "TransactionPartnerCode":
			ep.TransactionPartnerCode = r.text(c)
		case "UniqueCode":
			ep.UniqueCode = r.text(c)
		case "Name":
			p.Name = r.text(c)
		case "DepId":
			ep.DepID = r.text(c)
		case "RegNumber":
			p.LegalRegistration.ID = r.text(c)
		case "VATRegNumber":
			p.VATID = r.text(c)
		case "ContactData":
			r.contactData(c, p, ep)
		case "AccountInfo":
			ep.Accounts = append(ep.Accounts, r.account(c))
		case "Extension":
			return r.extension(c, "PartyEN", &partyEN, false, func(k *xmltree.Node) { r.partyEN(k, p) })
		default:
			return false
		}
		return true
	})
	if !isZero(ep) {
		p.Estonia = ep
	}
}

// partyEN reads the EN extension of a party (PartyEN).
func (r *reader) partyEN(n *xmltree.Node, p *invoice.Party) {
	r.fields(n, names("PartyId"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "TradingName":
			p.TradingName = r.text(c)
		case "AdditionalLegalInfo":
			p.Description = r.text(c)
		case "PartyId":
			p.IDs = append(p.IDs, invoice.Identifier{Scheme: attr(c, "schemeId"), ID: r.text(c, "schemeId")})
		case "PartyElectronicAddress":
			p.ElectronicAddress = invoice.Identifier{Scheme: attr(c, "schemeId"), ID: r.text(c, "schemeId")}
		case "TaxRegId":
			p.TaxRegistrationID = r.text(c)
		default:
			return false
		}
		return true
	})
}

// contactData reads the contact data of a party (ContactDataRecord).
func (r *reader) contactData(n *xmltree.Node, p *invoice.Party, ep *invoice.EstoniaParty) {
	var ct invoice.Contact
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "ContactName":
			ct.PersonName = r.text(c)
		case "ContactPersonCode":
			ep.ContactPersonCode = r.text(c)
		case "PhoneNumber":
			ct.Phone = r.text(c)
		case "FaxNumber":
			ep.Fax = r.text(c)
		case "URL":
			ep.URL = r.text(c)
		case "E-mailAddress":
			ct.Email = r.text(c)
		case "LegalAddress":
			a := new(invoice.EstoniaAddress)
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "PostalAddress1":
					a.Line1 = r.text(d)
				case "PostalAddress2":
					a.Line2 = r.text(d)
				case "City":
					a.City = r.text(d)
				case "PostalCode":
					a.PostCode = r.text(d)
				case "Country":
					a.Country = r.text(d)
				default:
					return false
				}
				return true
			})
			ep.LegalAddress = a
		case "MailAddress":
			r.mailAddress(c, p, ep)
		default:
			return false
		}
		return true
	})
	if ct != (invoice.Contact{}) {
		p.Contact = &ct
	}
}

// mailAddress reads the postal address of a party (MailAddress), with its
// EN extension (MailAddressEN).
func (r *reader) mailAddress(n *xmltree.Node, p *invoice.Party, ep *invoice.EstoniaParty) {
	a := &p.Address
	var addressEN bool
	r.fields(n, names("Extension"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "PostalAddress1":
			a.Line1 = r.text(c)
		case "PostalAddress2":
			a.Line2 = r.text(c)
		case "City":
			a.City = r.text(c)
		case "PostalCode":
			a.PostCode = r.text(c)
		case "Country":
			ep.CountryName = r.text(c)
		case "Extension":
			return r.extension(c, "MailAddressEN", &addressEN, false, func(k *xmltree.Node) {
				r.fields(k, nil, func(d *xmltree.Node) bool {
					switch d.Name {
					case "PostalAddress3":
						a.Line3 = r.text(d)
					case "CountrySubDivision":
						a.CountrySubdivision = r.text(d)
					case "CountryCode":
						a.CountryCode = r.text(d)
					default:
						return false
					}
					return true
				})
			})
		default:
			return false
		}
		return true
	})
}

// account reads a bank account (AccountDataRecord).
func (r *reader) account(n *xmltree.Node) invoice.EstoniaAccount {
	var a invoice.EstoniaAccount
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "AccountNumber":
			a.Number = r.text(c)
		case "IBAN":
			a.IBAN = r.text(c)
		case "BIC":
			a.BIC = r.text(c)
		case "BankName":
			a.BankName = r.text(c)
		default:
			return false
		}
		return true
	})
	return a
}

// meansOf returns the payment means of the invoice, created on first use.
func (r *reader) meansOf() *invoice.PaymentMeans {
	if r.means == nil {
		r.means = new(invoice.PaymentMeans)
	}
	return r.means
}

// termsOf returns the payment terms of the invoice, created on first use.
func (r *reader) termsOf() *invoice.PaymentTerms {
	if r.terms == nil {
		r.terms = new(invoice.PaymentTerms)
	}
	return r.terms
}

// information reads the invoice information (InvoiceInformation).
func (r *reader) information(n *xmltree.Node) {
	inv, et := r.inv, r.et
	r.fields(n, names("Extension"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "Type":
			r.typeAttr = attr(c, "type")
			r.fields(c, nil, func(d *xmltree.Node) bool {
				if d.Name != "SourceInvoice" || !leaf(d) {
					return false
				}
				src := strings.TrimSpace(d.Text)
				r.later(func() {
					switch {
					case src == "":
					case len(inv.PrecedingInvoices) == 0:
						inv.PrecedingInvoices = append(inv.PrecedingInvoices, invoice.DocumentReference{ID: src})
					case inv.PrecedingInvoices[0].ID != src || !creditNote(inv.TypeCode):
						r.unread(d)
					}
				})
				return true
			}, "type")
		case "FactorContractNumber":
			et.FactorContractNumber = r.text(c)
		case "ContractNumber":
			inv.ContractReference = r.text(c)
		case "DocumentName":
			r.docName = r.text(c)
		case "InvoiceNumber":
			inv.Number = r.text(c)
		case "InvoiceContentCode":
			inv.BuyerReference = r.text(c)
		case "InvoiceContentText":
			et.ContentText = r.text(c)
		case "PaymentReferenceNumber":
			r.refNumber = r.text(c)
		case "PaymentMethod":
			r.meansOf().Information = r.text(c)
		case "InvoiceDate":
			inv.IssueDate = r.date(c)
		case "DueDate":
			r.termsOf().DueDate = r.date(c)
		case "PaymentTerm":
			r.termsOf().Description = r.text(c)
		case "FineRatePerDay":
			et.FineRatePerDay = r.decimal(c)
		case "Period":
			p := &inv.InvoicingPeriod
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "PeriodName":
					p.Description = r.text(d)
				case "StartDate":
					p.Start = r.date(d)
				case "EndDate":
					p.End = r.date(d)
				default:
					return false
				}
				return true
			})
		case "Extension":
			return r.extension(c, "InvoiceInformationEN", r.once("InvoiceInformationEN"), false, r.informationEN) ||
				r.extension(c, "PaymentInfoEN", r.once("PaymentInfoEN"), false, r.paymentEN)
		default:
			return false
		}
		return true
	})
}

// informationEN reads the EN extension of the invoice information
// (InvoiceInformationEN).
func (r *reader) informationEN(n *xmltree.Node) {
	inv := r.inv
	r.fields(n, names("PrecedingInvoice", "AdditionalDocument", "InvoiceNote"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "InvoiceTypeCode":
			r.typeCode = r.text(c)
		case "VATPointDate":
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "VATPointDate":
					inv.TaxPointDate = r.date(d)
				case "VATPointDateCode":
					inv.TaxPointDateCode = taxPointFrom2005(r.text(d))
				default:
					return false
				}
				return true
			})
		case "ProjectRef":
			inv.ProjectReference = r.text(c)
		case "ObjectId":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{
				TypeCode: "130", ReferenceTypeCode: attr(c, "schemeId"), ID: r.text(c, "schemeId")})
		case "PurchaseOrderRef":
			inv.PurchaseOrderReference = r.text(c)
		case "SalesOrderRef":
			inv.SalesOrderReference = r.text(c)
		case "ReceivingAdviceRef":
			inv.ReceivingAdviceReference = r.text(c)
		case "DespatchAdviceRef":
			inv.DespatchAdviceReference = r.text(c)
		case "TenderRef":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{TypeCode: "50", ID: r.text(c)})
		case "ActualDeliveryDate":
			inv.DeliveryDate = r.date(c)
		case "PrecedingInvoice":
			var d invoice.DocumentReference
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "Type":
					d.TypeCode = r.text(k)
				case "Number":
					d.ID = r.text(k)
				case "Date":
					d.IssueDate = r.date(k)
				default:
					return false
				}
				return true
			})
			inv.PrecedingInvoices = append(inv.PrecedingInvoices, d)
		case "AdditionalDocument":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, r.additionalDocument(c))
		case "ProcessControl":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "BusinessProcessType":
					inv.BusinessProcess = r.text(k)
				case "SpecificationId":
					inv.SpecificationID = r.text(k)
				default:
					return false
				}
				return true
			})
		case "InvoiceNote":
			var note invoice.Note
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "SubjectCode":
					note.SubjectCode = r.text(k)
				case "Note":
					note.Content = r.text(k)
				default:
					return false
				}
				return true
			})
			inv.Notes = append(inv.Notes, note)
		default:
			return false
		}
		return true
	})
}

// additionalDocument reads an additional supporting document (BG-24,
// AdditionalDocumentRecordEN).
func (r *reader) additionalDocument(n *xmltree.Node) invoice.AdditionalDocument {
	var d invoice.AdditionalDocument
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Type":
			d.TypeCode = r.text(c)
		case "Number":
			d.ID = r.text(c)
		case "Date":
			d.IssueDate = r.date(c)
		case "Name":
			d.Description = r.text(c)
		case "URL":
			d.URI = r.text(c)
		case "File":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "Filename":
					d.AttachmentFilename = r.text(k)
				case "FileMimeCode":
					d.AttachmentMimeCode = r.text(k)
				case "BinaryObject":
					d.Attachment = r.binary(k)
				default:
					return false
				}
				return true
			})
		default:
			return false
		}
		return true
	})
	return d
}

// binary reads a file encoded in base64 (xs:base64Binary).
func (r *reader) binary(n *xmltree.Node) []byte {
	s := strings.Map(func(c rune) rune {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			return -1
		}
		return c
	}, r.text(n))
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		r.issue(n, "invalid base64: "+err.Error())
		return nil
	}
	return b
}

// paymentEN reads the EN extension of the payment information
// (PaymentInfoEN).
func (r *reader) paymentEN(n *xmltree.Node) {
	m := r.meansOf()
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "PaymentMethodCode":
			m.TypeCode = r.text(c)
		case "PaymentCardInfo":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "PrimaryAccountNumber":
					m.CardID = r.text(k)
				case "PaymentCardHolderName":
					m.CardholderName = r.text(k)
				default:
					return false
				}
				return true
			})
		case "PaymentAccountName":
			m.PayeeAccountName = r.text(c)
		default:
			return false
		}
		return true
	})
}

// sumGroup reads the totals of the invoice (InvoiceSumGroup).
func (r *reader) sumGroup(n *xmltree.Node) {
	inv := r.inv
	t := &inv.Totals
	set := func(name string, d *invoice.Decimal, c *xmltree.Node) {
		*d = r.decimal(c)
		r.totals[name] = true
	}
	r.fields(n, names("Addition", "VAT", "Extension"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "InvoiceSum":
			set("BT-106", &t.LineTotal, c)
		case "Addition":
			ac := new(invoice.AllowanceCharge)
			h := r.hold(c, &ac.Extensions, "addCode")
			r.addition(c, ac)
			r.release(h)
			r.charges = append(r.charges, ac)
		case "Rounding":
			t.RoundingAmount = r.decimal(c)
		case "VAT":
			v := new(invoice.VATBreakdown)
			h := r.hold(c, &v.Extensions, "vatId")
			r.vat(c, vatValues{breakdown: v})
			r.release(h)
			r.breakdown = append(r.breakdown, v)
		case "TotalVATSum":
			set("BT-110", &t.TaxTotal, c)
		case "TotalSum":
			t.GrandTotal = r.decimal(c)
		case "TotalToPay":
			set("BT-115", &t.DuePayable, c)
		case "Currency":
			inv.Currency = r.text(c)
		case "Accounting":
			inv.BuyerAccountingReference = r.accounting(c)
		case "Extension":
			return r.extension(c, "AdditionEN", nil, true, func(k *xmltree.Node) {
				i := r.addEN
				r.addEN++
				r.later(func() { r.additionEN(k, &r.charges, i) })
			}) || r.extension(c, "InvoiceSumGroupEN", r.once("InvoiceSumGroupEN"), false, func(k *xmltree.Node) {
				r.fields(k, nil, func(d *xmltree.Node) bool {
					switch d.Name {
					case "PrepaidAmount":
						t.PaidAmount = r.decimal(d)
					case "AllowanceSum":
						set("BT-107", &t.AllowanceTotal, d)
					case "ChargeSum":
						set("BT-108", &t.ChargeTotal, d)
					case "InvoiceTotalVATSumInAccountingCurrency":
						inv.TaxCurrency = attr(d, "currency")
						t.TaxTotalInTaxCurrency = r.decimal(d, "currency")
					case "InvoiceTotalSumWithoutVAT":
						set("BT-109", &t.TaxBasisTotal, d)
					default:
						return false
					}
					return true
				})
			})
		default:
			return false
		}
		return true
	})
}

// accounting reads the accounting record of the invoice or of a line
// (AccountingRecord): its general ledger account, the buyer accounting
// reference (BT-19, BT-133).
func (r *reader) accounting(n *xmltree.Node) string {
	var ref string
	r.fields(n, nil, func(c *xmltree.Node) bool {
		if c.Name != "JournalEntry" {
			return false
		}
		r.fields(c, nil, func(d *xmltree.Node) bool {
			if d.Name != "GeneralLedger" {
				return false
			}
			ref = r.text(d)
			return true
		})
		return true
	})
	return ref
}

// addition reads an allowance or a charge (AdditionRecord): of the
// document (BG-20, BG-21) or of a line (BG-27, BG-28).
func (r *reader) addition(n *xmltree.Node, ac *invoice.AllowanceCharge) {
	switch code := attr(n, "addCode"); code {
	case "CHR":
		ac.Charge = true
	case "DSC":
	default:
		r.issue(n, fmt.Sprintf("addCode %q is neither DSC (allowance) nor CHR (charge)", code))
	}
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "AddContent":
			ac.Reason = r.text(c)
		case "AddRate":
			ac.Percentage = r.decimal(c)
		case "AddSum":
			ac.Amount = r.decimal(c)
		default:
			return false
		}
		return true
	})
}

// additionEN reads the EN extension of the allowance or charge i of
// charges (AdditionEN), whose values repeat those of AdditionRecord, or a
// new allowance or charge when there are not so many or when the kind
// differs.
func (r *reader) additionEN(n *xmltree.Node, charges *[]*invoice.AllowanceCharge, i int) {
	charge := attr(n, "addCode") == "CHR"
	var ac *invoice.AllowanceCharge
	if i < len(*charges) && (*charges)[i].Charge == charge {
		ac = (*charges)[i]
	} else {
		ac = &invoice.AllowanceCharge{Charge: charge}
		*charges = append(*charges, ac)
	}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "AddContent":
			return r.dupText(c, &ac.Reason)
		case "AddContentCode":
			ac.ReasonCode = r.text(c)
		case "AddBaseSum":
			ac.BaseAmount = r.decimal(c)
		case "AddRate":
			return r.dupDecimal(c, &ac.Percentage)
		case "AddSum":
			return r.dupDecimal(c, &ac.Amount)
		case "VAT":
			r.vat(c, vatValues{charge: ac})
		default:
			return false
		}
		return true
	}, "addCode")
}

// vatValues says what a VAT record (VATRecord) gives: the VAT breakdown
// (BG-23), the VAT of a line (BG-30) or that of an allowance or charge.
type vatValues struct {
	breakdown *invoice.VATBreakdown
	line      *invoice.Line
	charge    *invoice.AllowanceCharge
}

// vatIDs give the attribute vatId of the VAT records (TAX: taxable supply,
// TAXEX: exemption, NOTTAX: not taxable) of the VAT category codes that
// Marshal writes.
func vatID(category string) string {
	switch category {
	case invoice.VATExempt:
		return "TAXEX"
	case invoice.VATOutOfScope:
		return "NOTTAX"
	}
	return "TAX"
}

// categoryOf returns the VAT category code of a VAT record that gives none
// in its EN extension: S, or Z when the rate is zero, for a taxable supply
// (vatId TAX, or none), E for an exemption (TAXEX), O for a supply not
// subject to VAT (NOTTAX).
func categoryOf(id string, rate invoice.Decimal) string {
	switch id {
	case "TAXEX":
		return invoice.VATExempt
	case "NOTTAX":
		return invoice.VATOutOfScope
	}
	if rate.IsSet() && rate.IsZero() {
		return invoice.VATZeroRated
	}
	return invoice.VATStandard
}

// vat reads a VAT record (VATRecord) into the value of v. The amounts that
// Marshal derives are checked once the invoice is read: the tax amount of a
// line or of an allowance or charge, the taxable amount of an allowance or
// charge (its amount), the amount with VAT and the currency. The
// attribute vatId is kept as an extension when it is not the one of the VAT
// category code (see vatID). For the VAT breakdown, n is the element of the
// value held.
func (r *reader) vat(n *xmltree.Node, v vatValues) {
	id := attr(n, "vatId")
	var rate, taxable, tax invoice.Decimal
	var category, reason, reasonCode string
	var derived []*xmltree.Node
	var vatEN bool
	path := ""
	if v.breakdown == nil {
		path = r.attrPath(n)
		r.enter(n, []string{"vatId"})
	}
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "SumBeforeVAT":
			if v.charge != nil {
				derived = append(derived, c)
				return true
			}
			taxable = r.decimal(c)
		case "VATRate":
			rate = r.decimal(c)
		case "VATSum":
			if v.breakdown == nil {
				derived = append(derived, c)
				return true
			}
			tax = r.decimal(c)
		case "Currency", "SumAfterVAT":
			derived = append(derived, c)
		case "Reference":
			return r.extension(c, "VATEN", &vatEN, false, func(k *xmltree.Node) {
				r.fields(k, nil, func(d *xmltree.Node) bool {
					switch d.Name {
					case "CategoryCode":
						category = r.text(d)
					// EN 16931 has an exemption reason in the VAT
					// breakdown only.
					case "ExemptionReasonCode":
						if v.breakdown == nil {
							return false
						}
						reasonCode = r.text(d)
					case "ExemptionReasonText":
						if v.breakdown == nil {
							return false
						}
						reason = r.text(d)
					default:
						return false
					}
					return true
				})
			})
		default:
			return false
		}
		return true
	})
	if category == "" {
		category = categoryOf(id, rate)
	}
	// A category O has no rate (BR-O-05, BR-O-09…): the zero rate of the
	// record is not one.
	if category == invoice.VATOutOfScope && rate.IsSet() && rate.IsZero() {
		rate = invoice.Decimal{}
	}
	switch {
	case v.breakdown != nil:
		b := v.breakdown
		b.CategoryCode, b.Rate, b.TaxableAmount, b.TaxAmount = category, rate, taxable, tax
		b.ExemptionReason, b.ExemptionReasonCode = reason, reasonCode
	case v.line != nil:
		v.line.VATCategoryCode, v.line.VATRate, v.line.NetAmount = category, rate, taxable
	case v.charge != nil:
		v.charge.VATCategoryCode, v.charge.VATRate = category, rate
	}
	for _, c := range derived {
		r.later(func() {
			base, tax := vatAmounts(v)
			if !tax.IsSet() && v.breakdown == nil {
				tax = invoice.NewDecimal(0, 2)
			}
			switch c.Name {
			case "SumBeforeVAT":
				r.sameDecimal(c, base)
			case "VATSum":
				r.sameDecimal(c, tax)
			case "SumAfterVAT":
				r.sameDecimal(c, invoice.Sum(base, tax))
			case "Currency":
				r.sameText(c, r.inv.Currency)
			}
		})
	}
	if v.breakdown == nil {
		r.leave()
	}
	if id != "" && id != vatID(category) {
		*r.ext = append(*r.ext, invoice.Extension{Path: path, Attr: "vatId", Value: id})
	}
}

// vatAmounts returns the taxable amount and the tax amount of the VAT
// record of v, as Marshal writes them.
func vatAmounts(v vatValues) (base, tax invoice.Decimal) {
	switch {
	case v.breakdown != nil:
		return v.breakdown.TaxableAmount, v.breakdown.TaxAmount
	case v.line != nil:
		return v.line.NetAmount, taxOf(v.line.NetAmount, v.line.VATRate)
	default:
		return v.charge.Amount, taxOf(v.charge.Amount, v.charge.VATRate)
	}
}

// taxOf returns the VAT of the amount base at the rate, rounded to two
// decimals, or zero when there is no rate.
func taxOf(base, rate invoice.Decimal) invoice.Decimal {
	if !base.IsSet() {
		return invoice.Decimal{}
	}
	if !rate.IsSet() {
		return invoice.NewDecimal(0, 2)
	}
	return base.Mul(rate).Div(invoice.DecimalFromInt(100), 2)
}

// items reads the lines of the invoice (InvoiceItem): the entries of the
// item groups (InvoiceItemGroup/ItemEntry). The groups of totals
// (InvoiceTotalGroup, InvoiceItemTotalGroup) and the group entries
// (GroupEntry), which have no EN 16931 term, are kept as extensions.
func (r *reader) items(n *xmltree.Node) {
	r.fields(n, names("InvoiceItemGroup"), func(c *xmltree.Node) bool {
		if c.Name != "InvoiceItemGroup" {
			return false
		}
		r.fields(c, names("ItemEntry"), func(d *xmltree.Node) bool {
			if d.Name != "ItemEntry" {
				return false
			}
			r.item(d)
			return true
		})
		return true
	})
}

// item reads a line (ItemEntry).
func (r *reader) item(n *xmltree.Node) {
	ls := new(lineState)
	l := &ls.l
	r.lines = append(r.lines, ls)
	var itemEN bool
	h := r.hold(n, &l.Extensions)
	r.children(n, names("ItemReserve", "Addition"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "RowNo":
			l.ID = r.text(c)
		case "SellerProductId":
			l.Item.SellerID = r.text(c)
		case "BuyerProductId":
			l.Item.BuyerID = r.text(c)
		case "TaricCode":
			// The binding of ITL gives the TARIC code as the item standard
			// identifier (BT-157) with the scheme HS, a code of UNTDID 7143,
			// the list of the classifications (BT-158-1).
			l.Item.Classifications = append(l.Item.Classifications, invoice.Classification{Code: r.text(c), ListID: "HS"})
		case "Accounting":
			l.AccountingReference = r.accounting(c)
		case "Description":
			l.Item.Name = r.text(c)
		case "EAN":
			l.Item.GlobalID = invoice.Identifier{ID: r.text(c), Scheme: schemeGTIN}
		case "ItemReserve":
			return r.extension(c, "ItemEntryEN", &itemEN, false, func(k *xmltree.Node) { r.itemEN(k, ls) }) ||
				r.extension(c, "AdditionEN", nil, true, func(k *xmltree.Node) {
					i := ls.addEN
					ls.addEN++
					r.later(func() { r.additionEN(k, &ls.charges, i) })
				}) || r.attribute(c, l)
		case "ItemDetailInfo":
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "ItemUnit":
					l.UnitCode = r.text(d)
				case "ItemAmount":
					l.Quantity = r.decimal(d)
				case "ItemPrice":
					l.NetPrice = r.decimal(d)
				default:
					return false
				}
				return true
			})
		case "ItemSum":
			r.later(func() { r.sameDecimal(c, itemSum(&ls.l, ls.charges)) })
		case "Addition":
			ac := new(invoice.AllowanceCharge)
			h := r.hold(c, &ac.Extensions, "addCode")
			r.addition(c, ac)
			r.release(h)
			ls.charges = append(ls.charges, ac)
		case "VAT":
			r.vat(c, vatValues{line: l})
		case "ItemTotal":
			r.later(func() {
				var total invoice.Decimal
				if l.NetAmount.IsSet() {
					total = invoice.Sum(l.NetAmount, taxOf(l.NetAmount, l.VATRate))
				}
				r.sameDecimal(c, total)
			})
		default:
			return false
		}
		return true
	})
	r.release(h)
}

// schemeGTIN is the ISO 6523 scheme of a GTIN (EAN code). The binding of ITL
// gives the scheme EN, the code of UNTDID 7143; EN 16931 identifies the
// scheme of an item standard identifier with ISO 6523 (BR-CL-21).
const schemeGTIN = "0160"

// itemSum returns the amount of a line without VAT and before its
// allowances and charges (ItemSum), as Marshal writes it.
func itemSum(l *invoice.Line, charges []*invoice.AllowanceCharge) invoice.Decimal {
	s := l.NetAmount
	if !s.IsSet() {
		return s
	}
	for _, ac := range charges {
		if !ac.Amount.IsSet() {
			continue
		}
		if ac.Charge {
			s = s.Sub(ac.Amount)
		} else {
			s = s.Add(ac.Amount)
		}
	}
	return s
}

// attribute reads an item attribute (BG-32, extension record AttributeEN).
func (r *reader) attribute(n *xmltree.Node, l *invoice.Line) bool {
	if attr(n, "extensionId") != "AttributeEN" {
		return false
	}
	var a invoice.ItemAttribute
	h := r.hold(n, &a.Extensions, "extensionId")
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "InformationName":
			a.Name = r.text(c)
		case "InformationContent":
			a.Value = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	l.Item.Attributes = append(l.Item.Attributes, a)
	return true
}

// itemEN reads the EN extension of a line (ItemEntryEN).
func (r *reader) itemEN(n *xmltree.Node, ls *lineState) {
	l := &ls.l
	r.fields(n, names("ItemClassification", "Addition"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "InfoText":
			l.Note = r.text(c)
		case "ItemDetailedDescription":
			l.Item.Description = r.text(c)
		case "ItemAdditionalId":
			if !l.Item.GlobalID.IsZero() {
				return false
			}
			l.Item.GlobalID = invoice.Identifier{Scheme: attr(c, "schemeId"), ID: r.text(c, "schemeId")}
		case "ObjectId":
			l.ObjectIdentifier = invoice.Identifier{Scheme: attr(c, "schemeId"), ID: r.text(c, "schemeId")}
		case "ItemClassification":
			l.Item.Classifications = append(l.Item.Classifications, invoice.Classification{
				ListID: attr(c, "schemeId"), ListVersionID: attr(c, "schemeVersionId"), Code: r.text(c, "schemeId", "schemeVersionId")})
		case "ItemCountryOfOrigin":
			l.Item.OriginCountry = r.text(c)
		case "Period":
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "StartDate":
					l.Period.Start = r.date(d)
				case "EndDate":
					l.Period.End = r.date(d)
				default:
					return false
				}
				return true
			})
		case "Addition":
			i := ls.addEN
			ls.addEN++
			r.later(func() { r.additionEN(c, &ls.charges, i) })
		case "ItemPriceInfo":
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "ItemDiscountSum":
					l.PriceDiscount = r.decimal(d)
				case "ItemPriceBaseQuantity":
					l.PriceBaseQuantity = r.decimal(d)
				case "ItemPriceBaseQuantityUnit":
					l.PriceBaseQuantityUnit = r.text(d)
				case "ItemGrossPrice":
					l.GrossPrice = r.decimal(d)
				default:
					return false
				}
				return true
			})
		case "PurchaseOrderLineRef":
			l.OrderLineReference = r.text(c)
		default:
			return false
		}
		return true
	})
}

// attachment reads the file attached to the invoice (AttachmentFile).
func (r *reader) attachment(n *xmltree.Node) {
	et := r.et
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "FileName":
			et.AttachmentName = r.text(c)
		case "FileBase64":
			et.Attachment = r.binary(c)
		case "FileSize":
			r.later(func() { r.sameText(c, strconv.Itoa(len(et.Attachment))) })
		default:
			return false
		}
		return true
	})
}

// payment reads the payment information (PaymentInfo).
func (r *reader) payment(n *xmltree.Node) {
	inv := r.inv
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Currency":
			return r.dupText(c, &inv.Currency)
		case "PaymentDescription":
			r.payDesc = r.text(c)
		case "PaymentRefId":
			r.refID = r.text(c)
		case "Payable":
			r.payable = r.text(c)
		case "PayDueDate":
			d := r.date(c)
			switch t := r.termsOf(); {
			case t.DueDate.IsZero():
				t.DueDate = d
			case d.Compare(t.DueDate) != 0:
				r.unread(c)
			}
		case "PaymentTotalSum":
			if r.totals["BT-115"] {
				r.later(func() { r.sameDecimal(c, inv.Totals.DuePayable) })
				return true
			}
			inv.Totals.DuePayable = r.decimal(c)
			r.totals["BT-115"] = true
		case "PayerName":
			r.payerName = r.text(c)
		case "PaymentId":
			r.paymentID = r.text(c)
		case "PayToAccount":
			m := r.meansOf()
			if a := r.text(c); iban(a) {
				m.PayeeIBAN = a
			} else {
				m.PayeeProprietaryID = a
			}
		case "PayToName":
			r.payToName = r.text(c)
		case "PayToBIC":
			r.meansOf().PayeeBIC = r.text(c)
		case "DirectDebitPayeeContractNumber":
			inv.CreditorReferenceID = r.text(c)
		case "DirectDebitPayerNumber":
			r.termsOf().DirectDebitMandateID = r.text(c)
		default:
			return false
		}
		return true
	})
}

// iban reports whether the account a looks like an IBAN: two letters, two
// digits, then letters and digits.
func iban(a string) bool {
	if len(a) < 15 || len(a) > 34 {
		return false
	}
	for i := range len(a) {
		c := a[i]
		switch {
		case i < 2 && 'A' <= c && c <= 'Z':
		case i >= 2 && i < 4 && '0' <= c && c <= '9':
		case i >= 4 && ('0' <= c && c <= '9' || 'A' <= c && c <= 'Z'):
		default:
			return false
		}
	}
	return true
}

// creditNote reports whether the invoice type code is that of a credit
// note (UNTDID 1001), which e-arve writes with the type CRE.
func creditNote(code string) bool {
	switch code {
	case "81", "83", "261", "262", "296", "308", "381", "396", "420", "458", "532":
		return true
	}
	return false
}

// typeOf returns the type of an invoice (attribute type of
// InvoiceInformation/Type): CRE for a credit note, DEB otherwise.
func typeOf(code string) string {
	if creditNote(code) {
		return "CRE"
	}
	return "DEB"
}

// documentName returns the name of the document that Marshal writes: Arve
// for an invoice, Kreeditarve for a credit note.
func documentName(code string) string {
	if creditNote(code) {
		return "Kreeditarve"
	}
	return "Arve"
}

// payable returns YES when the amount due for payment (BT-115) of an
// invoice is positive, NO otherwise and for a credit note, as Marshal
// writes PaymentInfo/Payable.
func payable(inv *invoice.Invoice) string {
	if d := inv.Totals.DuePayable; d.IsSet() && d.Sign() > 0 && !creditNote(inv.TypeCode) {
		return "YES"
	}
	return "NO"
}

// numeric reports whether s is a payment reference of e-arve
// (ReferenceType): digits, at most 20.
func numeric(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// VAT point date codes (BT-8): e-arve, as UBL, uses UNTDID 2005, the model
// UNTDID 2475.
func taxPointFrom2005(code string) string {
	switch code {
	case "3":
		return invoice.TaxPointInvoiceDate
	case "35":
		return invoice.TaxPointDeliveryDate
	case "432":
		return invoice.TaxPointPaymentDate
	}
	return code
}

func taxPointTo2005(code string) string {
	switch code {
	case invoice.TaxPointInvoiceDate:
		return "3"
	case invoice.TaxPointDeliveryDate:
		return "35"
	case invoice.TaxPointPaymentDate:
		return "432"
	}
	return code
}

// finish places the values read and checks those that repeat another one.
func (r *reader) finish() {
	inv, et := r.inv, r.et
	switch {
	case r.typeCode != "":
		inv.TypeCode = r.typeCode
		if r.typeAttr != typeOf(r.typeCode) {
			r.keepTypeAttr()
		}
	case r.typeAttr == "CRE":
		inv.TypeCode = invoice.TypeCreditNote
	case r.typeAttr == "DEB":
		inv.TypeCode = invoice.TypeCommercialInvoice
	default:
		r.keepTypeAttr()
	}
	for i := 0; i < len(r.pending); i++ {
		r.pending[i]()
	}
	r.pending = nil
	if r.docName != documentName(inv.TypeCode) {
		et.DocumentName = r.docName
	}
	if r.invoiceID != inv.Number {
		et.InvoiceID = r.invoiceID
	}
	if r.regNumber != inv.Buyer.LegalRegistration.ID {
		et.BuyerRegNumber = r.regNumber
	}
	if r.sellerReg != inv.Seller.LegalRegistration.ID {
		et.SellerRegNumber = r.sellerReg
	}
	// The remittance information (BT-83): the payment reference, or the
	// description of the payment without one.
	if r.refID != "" {
		inv.RemittanceInformation = r.refID
		et.PaymentDescription = r.payDesc
	} else {
		inv.RemittanceInformation = r.payDesc
	}
	if r.refNumber != "" && r.refNumber != r.refID {
		et.PaymentReferenceNumber = r.refNumber
	}
	if r.paymentID != inv.Number {
		et.PaymentID = r.paymentID
	}
	if r.payerName != inv.Buyer.Name {
		et.PayerName = r.payerName
	}
	if r.payToName != payToName(inv) {
		et.PayToName = r.payToName
	}
	for _, ls := range r.lines {
		for _, ac := range ls.charges {
			ls.l.AllowancesCharges = append(ls.l.AllowancesCharges, *ac)
		}
		inv.Lines = append(inv.Lines, ls.l)
	}
	for _, ac := range r.charges {
		inv.AllowancesCharges = append(inv.AllowancesCharges, *ac)
	}
	for _, v := range r.breakdown {
		inv.VATBreakdown = append(inv.VATBreakdown, *v)
	}
	// An empty account, which the schema requires, gives no payment means.
	if r.means != nil && !isZero(r.means) {
		inv.PaymentMeans = []invoice.PaymentMeans{*r.means}
	}
	if r.terms != nil {
		inv.PaymentTerms = []invoice.PaymentTerms{*r.terms}
	}
	r.derive()
	if r.payable != payable(inv) {
		et.Payable = r.payable
	}
}

// keepTypeAttr keeps the attribute type of InvoiceInformation/Type, which
// does not agree with the invoice type code, as an extension.
func (r *reader) keepTypeAttr() {
	if r.typeAttr != "" {
		r.inv.Extensions = append(r.inv.Extensions, invoice.Extension{Path: "InvoiceInformation/Type", Attr: "type", Value: r.typeAttr})
	}
}

// derive derives the totals of EN 16931 that the document does not give.
func (r *reader) derive() {
	inv := r.inv
	t := &inv.Totals
	zero := invoice.NewDecimal(0, 2)
	if !r.totals["BT-106"] {
		t.LineTotal = zero
		for i := range inv.Lines {
			t.LineTotal = invoice.Sum(t.LineTotal, inv.Lines[i].NetAmount)
		}
	}
	var allowances, charges []invoice.Decimal
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; ac.Charge {
			charges = append(charges, ac.Amount)
		} else {
			allowances = append(allowances, ac.Amount)
		}
	}
	if !r.totals["BT-107"] && len(allowances) > 0 {
		t.AllowanceTotal = invoice.Sum(append(allowances, zero)...)
	}
	if !r.totals["BT-108"] && len(charges) > 0 {
		t.ChargeTotal = invoice.Sum(append(charges, zero)...)
	}
	if !r.totals["BT-109"] && t.LineTotal.IsSet() {
		t.TaxBasisTotal = t.LineTotal
		if t.AllowanceTotal.IsSet() {
			t.TaxBasisTotal = t.TaxBasisTotal.Sub(t.AllowanceTotal)
		}
		if t.ChargeTotal.IsSet() {
			t.TaxBasisTotal = t.TaxBasisTotal.Add(t.ChargeTotal)
		}
	}
	if !r.totals["BT-110"] && len(inv.VATBreakdown) > 0 {
		t.TaxTotal = zero
		for i := range inv.VATBreakdown {
			t.TaxTotal = invoice.Sum(t.TaxTotal, inv.VATBreakdown[i].TaxAmount)
		}
	}
	if !r.totals["BT-115"] {
		t.DuePayable = t.GrandTotal
	}
}

// payToName returns the name of the beneficiary of the payment that
// Marshal writes (PaymentInfo/PayToName): the name of the payee (BT-59) or,
// without one, of the seller (BT-27).
func payToName(inv *invoice.Invoice) string {
	if inv.Payee != nil && inv.Payee.Name != "" {
		return inv.Payee.Name
	}
	return inv.Seller.Name
}

// fileTotal returns the total of the footer of a file (Footer/TotalAmount)
// that Marshal writes: the sum of the amounts due for payment of the
// invoices (PaymentInfo/PaymentTotalSum).
func fileTotal(invs []*invoice.Invoice) invoice.Decimal {
	total := invoice.NewDecimal(0, 2)
	for _, inv := range invs {
		if d := inv.Totals.DuePayable; d.IsSet() {
			total = total.Add(d)
		}
	}
	return total
}

// or returns the first of values that is not empty.
func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// isZero reports whether the value v points to is the zero value.
func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
