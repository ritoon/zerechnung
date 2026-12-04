package teappsxml

import (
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

// Version is the TEAPPSXML version that the package reads and writes.
const Version = "3.0"

// ErrNotTEAPPSXML is returned (wrapped) by Parse when the document is
// well-formed XML but not a TEAPPSXML 3.0 document, for example a Finvoice
// invoice or a TEAPPSXML document of another version.
var ErrNotTEAPPSXML = errors.New("teappsxml: not a TEAPPSXML 3.0 document (root element INVOICE_CENTER in no namespace)")

// Issue is a value that could not be read: a malformed amount or date. The
// corresponding field of the invoice is left empty.
type Issue struct {
	Path    string // location of the element, as given by xmltree.Node.Path
	Line    int    // line of the element in the document, 1-based
	Message string
}

// String formats the issue as "line <Line>: <Path>: <Message>", or as its
// message alone when it concerns the whole document.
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
			return "teappsxml: " + e.Issues[0].Message
		}
		return "teappsxml: unreadable value at " + e.Issues[0].String()
	}
	return "teappsxml: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsTEAPPSXML reports whether root is the root element of a TEAPPSXML 3.0
// document: INVOICE_CENTER in no namespace, whose batches
// (CONTENT_FRAME/BLOCK_RULES/FORMAT_VERSION) give the version 3.0 or no
// version.
func IsTEAPPSXML(root *xmltree.Node) bool {
	return isRoot(root) && (formatVersion(root) == "" || formatVersion(root) == Version)
}

// isRoot reports whether root is the element INVOICE_CENTER in no namespace.
func isRoot(root *xmltree.Node) bool {
	return root != nil && root.Name == "INVOICE_CENTER" && root.Space == ""
}

// formatVersion returns the first version that a batch of the document
// gives (CONTENT_FRAME/BLOCK_RULES/FORMAT_VERSION), "" when none does.
func formatVersion(root *xmltree.Node) string {
	for _, f := range root.Children {
		if f.Name != "CONTENT_FRAME" || f.Space != "" {
			continue
		}
		for _, b := range f.Children {
			if b.Name != "BLOCK_RULES" || b.Space != "" {
				continue
			}
			for _, v := range b.Children {
				if v.Name == "FORMAT_VERSION" && v.Space == "" {
					return strings.TrimSpace(v.Text)
				}
			}
		}
	}
	return ""
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotTEAPPSXML
	case IsTEAPPSXML(root):
		return nil
	case isRoot(root):
		return fmt.Errorf("%w: TEAPPSXML version %q", ErrNotTEAPPSXML, formatVersion(root))
	}
	return fmt.Errorf("%w: root element is <%s>", ErrNotTEAPPSXML, root.Name)
}

// Parse reads a TEAPPSXML document that holds a single invoice. For a
// document with several invoices, it returns the first invoice and an
// *IssuesError that says how many there are: ParseAll reads them all.
//
// It fails, with a nil invoice, only when data is not well-formed XML, its
// root is not INVOICE_CENTER with the version 3.0 or no version (the error
// then wraps ErrNotTEAPPSXML), or it holds no invoice. When some values
// cannot be read, Parse returns the invoice with the corresponding fields
// empty and an *IssuesError listing them.
func Parse(data []byte) (*invoice.Invoice, error) {
	invs, err := ParseAll(data)
	if len(invs) == 0 {
		return nil, err
	}
	if len(invs) > 1 {
		is := Issue{Message: "the document holds " + strconv.Itoa(len(invs)) + " invoices; only the first is read, ParseAll reads them all"}
		var ie *IssuesError
		if errors.As(err, &ie) {
			ie.Issues = append(ie.Issues, is)
		} else {
			err = &IssuesError{Issues: []Issue{is}}
		}
	}
	return invs[0], err
}

// ParseAll reads a TEAPPSXML 3.0 document, in any of the encodings that
// package xmltree reads, ISO-8859-1 (the encoding of TEAPPSXML) among them:
// one invoice per INVOICE element, in the order of the document, whatever
// the batch (CONTENT_FRAME) that holds it.
//
// It fails, with no invoice, only when data is not well-formed XML or its
// root is not INVOICE_CENTER with the version 3.0 or no version (the error
// then wraps ErrNotTEAPPSXML). When some values cannot be read, ParseAll
// returns the invoices with the corresponding fields empty and an
// *IssuesError listing them; a document without invoice gives an issue that
// says so.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// correlation table of Tieto gives it and as the documentation of the
// package describes it, and the type of the document, the operators of the
// seller and of the buyer and the data of the batch to the national block
// (see invoice.Finland and invoice.FinlandTEAPPSXML). The invoices have the
// EN 16931 profile (invoice.ProfileEN16931). The amounts are read with the
// sign that their attribute SIGN gives: a credit note, whose amounts have
// the sign "-", gives negative amounts. The totals that the document does
// not give (only the total, INVOICE_TOTAL, is mandatory) are derived from
// the lines, the allowances and charges and the VAT breakdown.
//
// Nothing is dropped, except the values that Marshal derives when they are
// the values it would write (the constants of the batch, the attribute VAT
// of the VAT amounts, the attribute SIGN "+"): the elements and attributes
// that the model does not carry, among them the amounts with VAT of the
// lines and of the prices, and the rows that are not invoice lines (header
// rows of a group, subtotals and informative rows), are kept as extensions
// (see invoice.Extension), in the Extensions field of the value that
// encloses them (the invoice, a party, a line…), with paths made of the
// names of the elements ("HEADER/SECURITY_DETAILS"). Those of the batch and
// of the root are kept by the first invoice of the batch, or of the
// document, with paths that start with INVOICE_CENTER
// ("INVOICE_CENTER/TRANSPORT_FRAME"). Invoice.Unmodeled lists them.
func ParseAll(data []byte) ([]*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("teappsxml: %w", err)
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

// ParseTree reads a TEAPPSXML document from an already parsed tree (see
// ParseAll). If root is not a TEAPPSXML 3.0 document, it returns no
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
	var rootExt []invoice.Extension
	r := &reader{file: f, ext: &rootExt, path: []string{"INVOICE_CENTER"}}
	r.keepAttrs(root, "INVOICE_CENTER", nil)
	var invs []*invoice.Invoice
	r.children(root, names("CONTENT_FRAME"), func(c *xmltree.Node) bool {
		if c.Name != "CONTENT_FRAME" || !hasInvoice(c) {
			return false
		}
		invs = append(invs, r.frame(c)...)
		return true
	})
	if len(invs) == 0 {
		f.issues = append(f.issues, Issue{Path: root.Path(), Line: root.Line, Message: "the document holds no invoice"})
		return nil, f.issues
	}
	invs[0].Extensions = append(rootExt, invs[0].Extensions...)
	return invs, f.issues
}

// hasInvoice reports whether the batch n holds an invoice
// (INVOICES/INVOICE).
func hasInvoice(n *xmltree.Node) bool {
	for _, c := range n.Children {
		if c.Name == "INVOICES" && c.Space == "" {
			for _, k := range c.Children {
				if k.Name == "INVOICE" && k.Space == "" {
					return true
				}
			}
		}
	}
	return false
}

// file holds the state shared by the readers of a document.
type file struct {
	issues []Issue
	buf    []byte
}

// reader maps a TEAPPSXML tree to the model.
//
// Every element and attribute of the document is either read into a field of
// the model or kept as an extension: each container function handles the
// children it knows and passes the others to unread. Extensions go to the
// value being read whose Extensions field is ext, with a path relative to the
// element of that value (path holds the names of the elements).
type reader struct {
	*file

	ext  *[]invoice.Extension
	path []string

	inv      *invoice.Invoice
	fi       *invoice.Finland
	tx       *invoice.FinlandTEAPPSXML
	currency string // invoice currency code (BT-5)

	typeCode             string                 // HEADER/INVOICE_TYPE
	means                []invoice.PaymentMeans // one per PAYEE/BANKS
	meansCode, meansText string                 // PAYEE/PAYMENT_MEANS (BT-81, BT-82)
	card                 *invoice.PaymentMeans  // PAYMENT_CARD_INFORMATION (BG-18)
	debited              string                 // DIRECT_DEBIT_INFO/DEBITED_ACCOUNT (BT-91)
	mandate              string                 // DIRECT_DEBIT_INFO/MANDATE_REFERENCE (BT-89)
	due                  invoice.Date           // HEADER/DUE_DATE (BT-9)
	terms                string                 // HEADER/TERMS_OF_PAYMENT (BT-20)
	fromInt, toInt       string                 // PAYEE/INTERMEDIATOR, RECEIVER/INTERMEDIATOR
	payable              invoice.Decimal        // INVOICE_TOTAL/AMOUNT[@VAT="INCLUDED"] (BT-115)
	gross                invoice.Decimal        // INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT/AMOUNT[@VAT="INCLUDED"] (BT-112)
	net                  invoice.Decimal        // INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT/AMOUNT[@VAT="EXCLUDED"]
	netNode              *xmltree.Node          // the element of net
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// attr returns the trimmed value of the unqualified attribute name of n.
func (r *reader) attr(n *xmltree.Node, name string) string {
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

// qname returns the name of n, with its prefix when it is an element of a
// namespace (TEAPPSXML has none).
func qname(n *xmltree.Node) string {
	if n.Prefix != "" {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML: the elements of TEAPPSXML, in
// no namespace, are written with their name alone, the other elements keep
// their prefix and get a namespace declaration. The qualified attributes
// (xsi:…) are not kept, but xml:lang and the like.
func appendElement(b []byte, n *xmltree.Node) []byte {
	name, decl := qname(n), ""
	if n.Space != "" && (n.Parent == nil || n.Parent.Space != n.Space || n.Parent.Prefix != n.Prefix) {
		if n.Prefix != "" {
			decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		} else {
			decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		}
	} else if n.Space == "" && n.Parent != nil && n.Parent.Space != "" && n.Parent.Prefix == "" {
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

// The elements that may repeat in a container, which children reads each
// time they appear.
var (
	invoiceMulti  = names("OTHER_PARTNER")
	headerMulti   = names("ORDER_INFORMATION", "PROJECT_INFORMATION", "TRANSPORT_INFORMATION", "HEADER_INFO", "FREE_TEXT")
	customerMulti = names("CUSTOMER_NAME", "PARTY_IDENTIFICATION_ID")
	payeeMulti    = names("BANKS")
	rowsMulti     = names("ROW")
	rowMulti      = names("ORDER_INFORMATION", "DISCOUNT", "ROW_CHARGE", "FREE_TEXT")
	articleMulti  = names("PRODUCT_GROUP", "FREE_TEXT")
	descsMulti    = names("ARTICLE_DESCRIPTION")
	summaryMulti  = names("VAT_SUMMARY", "DISCOUNT", "CHARGES", "PRECEDING_INVOICE_INFORMATION")
	amountMulti   = names("AMOUNT")
)

// children reads the children of n, whose element is the current
// container or the element of the value held: f handles each element of
// TEAPPSXML (in no namespace) the first time it appears, or each time when
// multi holds its name, and returns false for an element it does not take.
// The other elements are kept as extensions.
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

// plain reports whether n is a leaf whose text is value, without attribute
// nor child element: a constant that Marshal writes.
func plain(n *xmltree.Node, value string) bool {
	return len(n.Attrs) == 0 && len(n.Children) == 0 && strings.TrimSpace(n.Text) == value
}

// identifier reads an identifier with its attribute SCHEME_ID.
func (r *reader) identifier(n *xmltree.Node) invoice.Identifier {
	return invoice.Identifier{Scheme: r.attr(n, "SCHEME_ID"), ID: r.text(n, "SCHEME_ID")}
}

// decimal reads a percentage, a rate or a quantity.
func (r *reader) decimal(n *xmltree.Node, known ...string) invoice.Decimal {
	return r.parseDecimal(n, r.text(n, known...))
}

// parseDecimal reads a number with a decimal point, as TEAPPSXML writes
// them ("1234.50"), or a decimal comma.
func (r *reader) parseDecimal(n *xmltree.Node, s string) invoice.Decimal {
	if s == "" {
		return invoice.Decimal{}
	}
	d, err := invoice.ParseDecimal(strings.Replace(s, ",", ".", 1))
	if err != nil || strings.Contains(s, ",") && strings.Contains(s, ".") {
		r.issue(n, fmt.Sprintf("invalid number %q", s))
		return invoice.Decimal{}
	}
	return d
}

// signed reads a value with the attribute SIGN (an amount, a quantity):
// negative when SIGN is "-". The attribute is part of the value when it is
// "+" or "-", and kept as an extension otherwise.
func (r *reader) signed(n *xmltree.Node, known ...string) invoice.Decimal {
	sign := r.attr(n, "SIGN")
	if sign == "+" || sign == "-" {
		known = append(slices.Clip(known), "SIGN")
	}
	d := r.decimal(n, known...)
	if sign == "-" && d.IsSet() {
		d = d.Neg()
	}
	return d
}

// money reads the AMOUNT children of n, an element of amounts (ROW_TOTAL…):
// to returns where the amount whose attribute VAT is vat goes, or nil for
// an amount that the model does not carry, kept as an extension, as is an
// amount of the same VAT met again. The attributes of n but the known ones
// are kept as extensions.
func (r *reader) money(n *xmltree.Node, to func(vat string) *invoice.Decimal, known ...string) {
	r.fields(n, amountMulti, func(c *xmltree.Node) bool {
		if c.Name != "AMOUNT" {
			return false
		}
		p := to(r.attr(c, "VAT"))
		if p == nil || p.IsSet() {
			return false
		}
		*p = r.signed(c, "VAT")
		return true
	}, known...)
}

// excluded returns the target of money for an amount without VAT (VAT
// EXCLUDED, or no attribute VAT).
func excluded(d *invoice.Decimal) func(string) *invoice.Decimal {
	return func(vat string) *invoice.Decimal {
		if vat == "EXCLUDED" || vat == "" {
			return d
		}
		return nil
	}
}

// included returns the target of money for an amount with VAT.
func included(d *invoice.Decimal) func(string) *invoice.Decimal {
	return func(vat string) *invoice.Decimal {
		if vat == "INCLUDED" || vat == "" {
			return d
		}
		return nil
	}
}

// anyVAT returns the target of money for a VAT amount, whose attribute
// VAT says nothing.
func anyVAT(d *invoice.Decimal) func(string) *invoice.Decimal {
	return func(string) *invoice.Decimal { return d }
}

// date reads a DATE: DAY, MONTH, CENTURY and DECADE_AND_YEAR, of one or two
// digits each.
func (r *reader) date(n *xmltree.Node) invoice.Date {
	var day, month, century, year string
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DAY":
			day = r.text(c)
		case "MONTH":
			month = r.text(c)
		case "CENTURY":
			century = r.text(c)
		case "DECADE_AND_YEAR":
			year = r.text(c)
		default:
			return false
		}
		return true
	})
	if day == "" && month == "" && century == "" && year == "" {
		return invoice.Date{}
	}
	s := pad2(century) + pad2(year) + pad2(month) + pad2(day)
	d, err := invoice.ParseDate(s, "102")
	if err != nil || len(s) != 8 {
		r.issue(n, fmt.Sprintf("invalid date: day %q, month %q, century %q, year %q", day, month, century, year))
		return invoice.Date{}
	}
	return d
}

// pad2 returns s, one or two digits, on two digits; another value is
// returned as it is, which makes the date invalid.
func pad2(s string) string {
	if len(s) == 1 && '0' <= s[0] && s[0] <= '9' {
		return "0" + s
	}
	if len(s) == 2 && '0' <= s[0] && s[0] <= '9' && '0' <= s[1] && s[1] <= '9' {
		return s
	}
	return s + "?"
}

// dated reads an element that holds a DATE (INVOICE_DATE, START_PERIOD…):
// its other children are kept as extensions.
func (r *reader) dated(n *xmltree.Node) (d invoice.Date) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		if c.Name != "DATE" {
			return false
		}
		d = r.date(c)
		return true
	})
	return d
}

// frameData holds the data of a batch (CONTENT_FRAME) until its invoices
// are read.
type frameData struct {
	sender, blockID, stamp string
	intermediator          *xmltree.Node
	ext                    []invoice.Extension
}

// blockRules gives the values of BLOCK_RULES that Marshal writes.
var blockRules = map[string]string{
	"TRANSACTION_TYPE": "00",
	"BLOCK_ACTION":     "00",
	"BLOCK_FORMAT":     "TEAPPSXML",
	"FORMAT_VERSION":   Version,
	"CHARACTER_SET":    "ISO-8859-1",
}

// frame reads a batch (CONTENT_FRAME) and its invoices.
func (r *reader) frame(n *xmltree.Node) []*invoice.Invoice {
	var fd frameData
	fr := &reader{file: r.file, ext: &fd.ext, path: []string{"INVOICE_CENTER", "CONTENT_FRAME"}}
	fr.keepAttrs(n, "INVOICE_CENTER/CONTENT_FRAME", nil)
	var invs []*invoice.Invoice
	fr.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "CF_CODE":
			return plain(c, "CF01")
		case "NET_SERVICE_ID":
			fd.sender = fr.text(c)
		case "INTERMEDIATOR":
			fd.intermediator = c
		case "BLOCK_ID":
			fd.blockID = fr.text(c)
		case "TIMESTAMP":
			fd.stamp = fr.text(c)
		case "BLOCK_RULES":
			fr.fields(c, nil, func(k *xmltree.Node) bool {
				v, ok := blockRules[k.Name]
				return ok && plain(k, v)
			})
		case "INVOICES":
			fr.fields(c, names("INVOICE"), func(k *xmltree.Node) bool {
				if k.Name != "INVOICE" {
					return false
				}
				invs = append(invs, r.invoice(k))
				return true
			})
		default:
			return false
		}
		return true
	})
	for i, inv := range invs {
		fi := inv.Finland
		tx := fi.TEAPPSXML
		if fd.sender != inv.Seller.ElectronicAddress.ID {
			tx.SenderID = fd.sender
		}
		if fd.blockID != inv.Number {
			tx.BlockID = fd.blockID
		}
		if fd.stamp != timeStamp(inv.IssueDate) {
			tx.TimeStamp = fd.stamp
		}
		if i == 0 {
			// The operator of the batch is the one of the seller, which
			// Marshal writes.
			if c := fd.intermediator; c != nil {
				from := ""
				if fi.Message != nil {
					from = fi.Message.FromIntermediator
				}
				if !plain(c, from) || from == "" {
					r.buf = appendElement(r.buf[:0], c)
					fd.ext = append(fd.ext, invoice.Extension{Path: "INVOICE_CENTER/CONTENT_FRAME", XML: string(r.buf)})
				}
			}
			inv.Extensions = append(fd.ext, inv.Extensions...)
		}
		if isZero(tx) {
			fi.TEAPPSXML = nil
		}
		if isZero(fi) {
			inv.Finland = nil
		}
	}
	return invs
}

// timeStamp returns the time of the batch that Marshal derives from the
// issue date: the date at midnight (yyyymmdd000000), "" without date.
func timeStamp(d invoice.Date) string {
	if d.IsZero() {
		return ""
	}
	return d.Format102() + "000000"
}

// documentCurrency returns the invoice currency code (BT-5) of the invoice
// n: HEADER/CURRENCY/CODE.
func documentCurrency(n *xmltree.Node) string {
	for _, h := range n.Children {
		if h.Name != "HEADER" || h.Space != "" {
			continue
		}
		for _, c := range h.Children {
			if c.Name != "CURRENCY" || c.Space != "" {
				continue
			}
			for _, k := range c.Children {
				if k.Name == "CODE" && k.Space == "" {
					return strings.TrimSpace(k.Text)
				}
			}
		}
	}
	return ""
}

// invoice reads an INVOICE.
func (r *reader) invoice(n *xmltree.Node) *invoice.Invoice {
	tx := new(invoice.FinlandTEAPPSXML)
	inv := &invoice.Invoice{Profile: invoice.ProfileEN16931, Finland: &invoice.Finland{TEAPPSXML: tx}}
	ir := &reader{file: r.file, inv: inv, fi: inv.Finland, tx: tx, currency: documentCurrency(n)}
	inv.Currency = ir.currency
	h := ir.hold(n, &inv.Extensions)
	ir.children(n, invoiceMulti, ir.element)
	ir.release(h)
	ir.finish()
	return inv
}

// element reads a child of an INVOICE.
func (r *reader) element(c *xmltree.Node) bool {
	inv := r.inv
	switch c.Name {
	case "HEADER":
		r.header(c)
	case "PAYEE":
		r.payee(c)
	case "RECEIVER":
		r.receiver(c)
	case "DELIVERY_PARTY":
		p := shipTo(inv)
		h := r.hold(c, &p.Extensions)
		r.children(c, nil, func(k *xmltree.Node) bool {
			if k.Name != "CUSTOMER_INFORMATION" {
				return false
			}
			r.customer(k, p, deliveryFields)
			return true
		})
		r.release(h)
	case "OTHER_PARTNER":
		return r.otherPartner(c)
	case "ROWS":
		r.rows(c)
	case "SUMMARY":
		r.summary(c)
	default:
		return false
	}
	return true
}

// header reads HEADER.
func (r *reader) header(n *xmltree.Node) {
	inv, fi := r.inv, r.fi
	var precedingNumber string
	var precedingDate invoice.Date
	orders, vendors, projects, transports := 0, 0, 0, 0
	r.fields(n, headerMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "INVOICE_ID":
			inv.Number = r.text(c)
		case "INVOICE_TYPE":
			inv.TypeCode = r.attr(c, "UNTDID_CODE")
			r.typeCode = r.text(c, "UNTDID_CODE")
		case "BUSINESS_PROCESS_TYPE":
			inv.BusinessProcess = r.text(c)
		case "SPECIFICATION_ID":
			inv.SpecificationID = r.text(c)
		case "SUBJECT":
			fi.InvoiceTypeText = r.text(c)
		case "CREDIT_INVOICE_NUMBER":
			precedingNumber = r.text(c)
		case "CREDIT_INVOICE_DATE":
			precedingDate = r.dated(c)
		case "INVOICE_DATE":
			inv.IssueDate = r.dated(c)
		case "DUE_DATE":
			r.due = r.dated(c)
		case "TAX_POINT_DATE":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "DATE":
					inv.TaxPointDate = r.date(k)
				case "DATE_CODE":
					inv.TaxPointDateCode = taxPointFromCode(r.text(k))
				default:
					return false
				}
				return true
			})
		case "START_PERIOD":
			inv.InvoicingPeriod.Start = r.dated(c)
		case "DELIVERY_DATE":
			inv.DeliveryDate = r.dated(c)
		case "END_PERIOD":
			inv.InvoicingPeriod.End = r.dated(c)
		case "NOTE_NUMBER":
			inv.DespatchAdviceReference = r.text(c)
		case "TERMS_OF_PAYMENT":
			r.terms = r.text(c)
		case "CURRENCY":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "CODE" {
					return false
				}
				r.text(k)
				return true
			})
		case "PAYMENT_INSTRUCTION_IDENTIFIER":
			fi.Epi.InstructionID = r.text(c)
		case "ORDER_INFORMATION":
			// The first order of the buyer (CO) gives the order (BT-13) and
			// the buyer reference (BT-10), the first of the seller (VN) the
			// sales order (BT-14).
			switch r.attr(c, "ORDER_TYPE") {
			case "CO":
				if orders++; orders > 1 {
					return false
				}
				r.fields(c, nil, func(k *xmltree.Node) bool {
					switch k.Name {
					case "ORDER_NUMBER":
						inv.PurchaseOrderReference = r.text(k)
					case "ORDER_REFERENCE":
						inv.BuyerReference = r.text(k)
					default:
						return false
					}
					return true
				}, "ORDER_TYPE")
			case "VN":
				if vendors++; vendors > 1 {
					return false
				}
				r.fields(c, nil, func(k *xmltree.Node) bool {
					if k.Name != "ORDER_NUMBER" {
						return false
					}
					inv.SalesOrderReference = r.text(k)
					return true
				}, "ORDER_TYPE")
			default:
				return false
			}
		case "CONTRACT_INFORMATION":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "CONTRACT_NUMBER" {
					return false
				}
				inv.ContractReference = r.text(k)
				return true
			})
		case "PROJECT_INFORMATION":
			if projects++; projects > 1 {
				return false
			}
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "PROJECT_NUMBER":
					inv.ProjectReference = r.text(k)
				case "PROJECT_TITLE":
					inv.ProjectName = r.text(k)
				default:
					return false
				}
				return true
			})
		case "TRANSPORT_INFORMATION":
			if transports++; transports > 1 {
				return false
			}
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "FINAL_DESTINATION":
					p := shipTo(inv)
					p.IDs = append(p.IDs, r.identifier(k))
				case "TRANSPORT_NOTE":
					inv.ReceivingAdviceReference = r.text(k)
				default:
					return false
				}
				return true
			})
		case "PAYER_POSTING_GROUP_DEFAULTS":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "POSTING_DEFAULT" {
					return false
				}
				r.fields(k, nil, func(a *xmltree.Node) bool {
					if a.Name != "ACCOUNT_REFERENCE" {
						return false
					}
					inv.BuyerAccountingReference = r.text(a)
					return true
				})
				return true
			})
		case "OFFER_REFERENCE":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{TypeCode: "50", ID: r.text(c)})
		case "INVOICED_OBJECT":
			id := r.identifier(c)
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{TypeCode: "130", ReferenceTypeCode: id.Scheme, ID: id.ID})
		case "HEADER_INFO":
			r.headerInfo(c)
		case "PAYMENT_CARD_INFORMATION":
			pm := &invoice.PaymentMeans{}
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "PRIMARY_ACCOUNT_NUMBER":
					pm.CardID = r.text(k)
				case "PAYMENT_CARD_HOLDER":
					pm.CardholderName = r.text(k)
				default:
					return false
				}
				return true
			})
			r.card = pm
		case "DIRECT_DEBIT_INFO":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "MANDATE_REFERENCE":
					r.mandate = r.text(k)
				case "CREDITOR_ID":
					inv.CreditorReferenceID = r.text(k)
				case "DEBITED_ACCOUNT":
					r.fields(k, nil, func(a *xmltree.Node) bool {
						if a.Name != "IBAN_ACCOUNT_NUMBER" {
							return false
						}
						r.debited = r.text(a)
						return true
					})
				default:
					return false
				}
				return true
			})
		case "FREE_TEXT":
			inv.Notes = append(inv.Notes, invoice.Note{Content: r.text(c)})
		default:
			return false
		}
		return true
	})
	if precedingNumber != "" || !precedingDate.IsZero() {
		inv.PrecedingInvoices = slices.Insert(inv.PrecedingInvoices, 0, invoice.DocumentReference{ID: precedingNumber, IssueDate: precedingDate})
	}
}

// headerInfo reads a HEADER_INFO as an invoice note: the attribute
// INFO_TYPE of its TITLE is the subject code (BT-21), its CONTENT the note
// (BT-22). The text of TITLE, which EN 16931 does not carry, is kept as an
// extension of the note.
func (r *reader) headerInfo(n *xmltree.Node) {
	note := invoice.Note{}
	h := r.hold(n, &note.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TITLE":
			note.SubjectCode = r.attr(c, "INFO_TYPE")
			if strings.TrimSpace(c.Text) != "" || len(c.Children) > 0 || len(c.Attrs) > 1 || note.SubjectCode == "" {
				return false
			}
		case "CONTENT":
			note.Content = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.inv.Notes = append(r.inv.Notes, note)
}

// partyFields says which elements of the CUSTOMER_INFORMATION of a role
// carry EN 16931 data: the others are kept as extensions.
type partyFields struct {
	ids, legal, trading, vat, address, contact bool
}

var (
	sellerFields   = partyFields{ids: true, legal: true, trading: true, vat: true, address: true, contact: true}
	buyerFields    = sellerFields
	deliveryFields = partyFields{address: true}
	payeeFields    = partyFields{ids: true, legal: true}
	taxRepFields   = partyFields{vat: true, address: true}
)

// customer reads a CUSTOMER_INFORMATION, the data of a party.
func (r *reader) customer(n *xmltree.Node, p *invoice.Party, f partyFields) {
	named := false
	r.fields(n, customerMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "CUSTOMER_NAME":
			if named {
				return false
			}
			p.Name, named = r.text(c), true
		case "TRADING_NAME":
			if !f.trading {
				return false
			}
			p.TradingName = r.text(c)
		case "VAT_NUMBER":
			if !f.vat {
				return false
			}
			p.VATID = r.text(c)
		case "ORGANIZATION_NUMBER":
			if !f.legal {
				return false
			}
			p.LegalRegistration = r.identifier(c)
		case "PARTY_IDENTIFICATION_ID":
			if !f.ids {
				return false
			}
			p.IDs = append(p.IDs, r.identifier(c))
		case "ADDRESS":
			if !f.address {
				return false
			}
			r.address(c, &p.Address)
		case "CONTACT_INFORMATION":
			if !f.contact {
				return false
			}
			r.contact(c, p)
		default:
			return false
		}
		return true
	})
}

// address reads an ADDRESS.
func (r *reader) address(n *xmltree.Node, a *invoice.Address) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "STREET_ADDRESS1":
			a.Line1 = r.text(c)
		case "STREET_ADDRESS2":
			a.Line2 = r.text(c)
		case "STREET_ADDRESS3":
			a.Line3 = r.text(c)
		case "SUBDIVISION":
			a.CountrySubdivision = r.text(c)
		case "POSTAL_CODE":
			a.PostCode = r.text(c)
		case "POST_OFFICE":
			a.City = r.text(c)
		case "COUNTRY_CODE":
			a.CountryCode = r.text(c)
		default:
			return false
		}
		return true
	})
}

// contact reads a CONTACT_INFORMATION: the person (BT-41, BT-56), the
// department, the first phone number (BT-42, BT-57) and e-mail address
// (BT-43, BT-58).
func (r *reader) contact(n *xmltree.Node, p *invoice.Party) {
	c := &invoice.Contact{}
	r.fields(n, nil, func(k *xmltree.Node) bool {
		switch k.Name {
		case "CONTACT_PERSON":
			c.PersonName = r.text(k)
		case "DEPARTMENT":
			c.DepartmentName = r.text(k)
		case "TELEPHONE_NUMBER":
			c.Phone = r.text(k)
		case "E-MAIL_ADDRESS":
			c.Email = r.text(k)
		default:
			return false
		}
		return true
	})
	if *c != (invoice.Contact{}) {
		p.Contact = c
	}
}

// eAddress reads the e-invoice address of a party (NET_SERVICE_ID) and its
// scheme (EADDRESS_SCHEME_ID_CODE), and the code set of the scheme
// (EADDRESS_SCHEME_ID), dropped when it is EAS, the one Marshal writes. It
// returns false for the other elements.
func (r *reader) eAddress(c *xmltree.Node, p *invoice.Party) bool {
	switch c.Name {
	case "NET_SERVICE_ID":
		p.ElectronicAddress.ID = r.text(c)
	case "EADDRESS_SCHEME_ID_CODE":
		p.ElectronicAddress.Scheme = r.text(c)
	case "EADDRESS_SCHEME_ID":
		return plain(c, schemeEAS)
	default:
		return false
	}
	return true
}

// schemeEAS is the code set of the schemes of the e-invoice addresses that
// Marshal writes (EADDRESS_SCHEME_ID): the Electronic Address Scheme code
// list of the CEF, the one of EN 16931 (BT-34-1, BT-49-1).
const schemeEAS = "EAS"

// payee reads PAYEE: the seller (BG-4), its accounts (BG-17), its e-invoice
// address (BT-34) and the payment instructions (BG-16).
func (r *reader) payee(n *xmltree.Node) {
	inv := r.inv
	s := &inv.Seller
	h := r.hold(n, &s.Extensions)
	r.children(n, payeeMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "CUSTOMER_INFORMATION":
			r.customer(c, s, sellerFields)
		case "BANKS":
			r.bank(c)
		case "INTERMEDIATOR":
			r.fromInt = r.text(c)
		case "PRELIMINARY_TAX_REGISTERED":
			s.TaxRegistrationID = r.text(c)
		case "ADDITIONAL_LEGAL_INFO":
			s.Description = r.text(c)
		case "PAYMENT_MEANS":
			r.meansCode = r.attr(c, "PAYMENT_MEANS_CODE")
			r.meansText = r.text(c, "PAYMENT_MEANS_CODE")
		case "DETAILS_OF_PAYMENT":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "FI_PAYMENT_REFERENCE", "IPI_REFERENCE":
					if inv.RemittanceInformation != "" {
						return false
					}
					inv.RemittanceInformation = r.text(k)
				default:
					return false
				}
				return true
			})
		default:
			return r.eAddress(c, s)
		}
		return true
	})
	r.release(h)
}

// bank reads a BANKS as a means of payment (BG-16, BG-17): the account
// (BT-84), IBAN or national, its name (BT-85, BANK_NAME as the correlation
// table of Tieto gives it) and the BIC (BT-86).
func (r *reader) bank(n *xmltree.Node) {
	pm := invoice.PaymentMeans{}
	h := r.hold(n, &pm.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "BANK_NAME":
			pm.PayeeAccountName = r.text(c)
		case "BANK_ACCOUNT_NUMBER":
			pm.PayeeProprietaryID = r.text(c)
		case "SWIFT_CODE":
			pm.PayeeBIC = r.text(c)
		case "IBAN_ACCOUNT_NUMBER":
			pm.PayeeIBAN = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	// An empty BANKS, which Marshal writes for an invoice without account
	// as the schema requires one, is no means of payment.
	if pm.PayeeAccountName == "" && pm.PayeeProprietaryID == "" && pm.PayeeBIC == "" && pm.PayeeIBAN == "" && len(pm.Extensions) == 0 {
		return
	}
	r.means = append(r.means, pm)
}

// receiver reads RECEIVER: the buyer (BG-7) and its e-invoice address
// (BT-49).
func (r *reader) receiver(n *xmltree.Node) {
	b := &r.inv.Buyer
	h := r.hold(n, &b.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "CUSTOMER_INFORMATION":
			r.customer(c, b, buyerFields)
		case "INTERMEDIATOR":
			r.toInt = r.text(c)
		default:
			return r.eAddress(c, b)
		}
		return true
	})
	r.release(h)
}

// shipTo returns the deliver-to party of inv, which it creates when needed.
func shipTo(inv *invoice.Invoice) *invoice.Party {
	if inv.ShipTo == nil {
		inv.ShipTo = new(invoice.Party)
	}
	return inv.ShipTo
}

// The types of OTHER_PARTNER that the correlation table of Tieto gives for
// the payee (BG-10) and the seller tax representative (BG-11), and the
// texts of PARTNER_TEXT that Marshal writes for them, the names that
// Finvoice gives these parties.
const (
	payeeType  = "PaymentReceiver"
	taxRepType = "SellerTaxRepr"
	payeeText  = "MUU MAKSUNSAAJA"
	taxRepText = "VEROEDUSTAJA"
)

// otherPartner reads an OTHER_PARTNER of the payee or of the seller tax
// representative; it returns false for the other parties, kept as
// extensions.
func (r *reader) otherPartner(n *xmltree.Node) bool {
	var (
		p    **invoice.Party
		f    partyFields
		text string
	)
	switch r.attr(n, "PARTNER_TYPE") {
	case payeeType:
		p, f, text = &r.inv.Payee, payeeFields, payeeText
	case taxRepType:
		p, f, text = &r.inv.SellerTaxRepresentative, taxRepFields, taxRepText
	default:
		return false
	}
	if *p != nil {
		return false
	}
	*p = new(invoice.Party)
	known := []string{"PARTNER_TYPE"}
	if r.attr(n, "PARTNER_TEXT") == text {
		known = append(known, "PARTNER_TEXT")
	}
	h := r.hold(n, &(*p).Extensions, known...)
	r.children(n, nil, func(c *xmltree.Node) bool {
		if c.Name != "CUSTOMER_INFORMATION" {
			return false
		}
		r.customer(c, *p, f)
		return true
	})
	r.release(h)
	return true
}

// rows reads ROWS: one invoice line per ROW, but the rows that are not
// lines (see lineRow), kept as extensions.
func (r *reader) rows(n *xmltree.Node) {
	groups := map[string]bool{} // ROW_ID of the groups that have specification rows
	for _, c := range n.Children {
		if c.Name == "ROW" && c.Space == "" && r.attr(c, "ROW_TYPE") == "SPECIFICATION" {
			groups[r.attr(c, "ROW_ID")] = true
		}
	}
	r.fields(n, rowsMulti, func(c *xmltree.Node) bool {
		if c.Name != "ROW" {
			return false
		}
		switch r.attr(c, "ROW_TYPE") {
		case "", "SPECIFICATION":
		case "MAIN":
			// A main row is the header of the specification rows of its
			// group, which are the lines, when there are some.
			if groups[r.attr(c, "ROW_ID")] {
				return false
			}
		default: // SUBTOTAL, INFO: not summed in the totals
			return false
		}
		r.row(c)
		return true
	})
}

// schemeGTIN is the ISO 6523 scheme of a GTIN, the identifier an EAN_CODE
// without SCHEME_ID holds.
const schemeGTIN = "0160"

// row reads a ROW as an invoice line (BG-25).
func (r *reader) row(n *xmltree.Node) {
	l := invoice.Line{}
	h := r.hold(n, &l.Extensions)
	var texts []string
	orders := 0
	r.children(n, rowMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "ROW_NUMBER":
			l.ID = r.text(c)
		case "ARTICLE":
			r.article(c, &l.Item)
		case "START_PERIOD":
			l.Period.Start = r.dated(c)
		case "END_PERIOD":
			l.Period.End = r.dated(c)
		case "QUANTITY":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "CHARGED" {
					return false
				}
				l.UnitCode = r.attr(k, "Q_UNIT_UNECE_CODE")
				l.Quantity = r.signed(k, "Q_UNIT_UNECE_CODE")
				return true
			})
		case "INVOICED_OBJECT":
			l.ObjectIdentifier = r.identifier(c)
		case "ORDER_INFORMATION":
			if r.attr(c, "ORDER_TYPE") != "CO" {
				return false
			}
			if orders++; orders > 1 {
				return false
			}
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "ORDER_POSITION" {
					return false
				}
				l.OrderLineReference = r.text(k)
				return true
			}, "ORDER_TYPE")
		case "PRICE_PER_UNIT":
			l.PriceBaseQuantity = r.parseDecimal(c, r.attr(c, "PR_QTY"))
			l.PriceBaseQuantityUnit = r.attr(c, "PR_UNIT_UNECE_CODE")
			r.money(c, excluded(&l.GrossPrice), "PR_QTY", "PR_UNIT_UNECE_CODE")
		case "DISCOUNT_FROM_PRICE_PER_UNIT":
			r.money(c, excluded(&l.PriceDiscount))
		case "PRICE_PER_UNIT_NET":
			r.money(c, excluded(&l.NetPrice))
		case "DISCOUNT":
			l.AllowancesCharges = append(l.AllowancesCharges, r.charge(c, false))
		case "ROW_CHARGE":
			l.AllowancesCharges = append(l.AllowancesCharges, r.charge(c, true))
		case "ROW_TOTAL":
			r.money(c, excluded(&l.NetAmount))
		case "VAT":
			l.VATCategoryCode, l.VATRate = r.vat(c)
		case "CN":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "COUNTRY_OF_ORIGIN_CODE" {
					return false
				}
				l.Item.OriginCountry = r.text(k)
				return true
			})
		case "RECEIVER_PRODUCT_CODE":
			l.Item.BuyerID = r.text(c)
		case "DEFAULT_ROW_POSTING":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "ACCOUNT_REFERENCE" {
					return false
				}
				l.AccountingReference = r.text(k)
				return true
			})
		case "FREE_TEXT":
			texts = append(texts, r.text(c))
		default:
			return false
		}
		return true
	})
	r.release(h)
	l.Note = strings.Join(texts, "\n")
	// The net price (BT-146) that the row does not give is the price less
	// the discount on the price.
	if !l.NetPrice.IsSet() && l.GrossPrice.IsSet() {
		l.NetPrice = l.GrossPrice
		if l.PriceDiscount.IsSet() {
			l.NetPrice = l.GrossPrice.Sub(l.PriceDiscount)
		}
	}
	// A price per the unit of the invoiced quantity, without base quantity,
	// is what EN 16931 means when BT-149 and BT-150 are absent: BT-150 is
	// left empty, as UBL cannot carry it without BT-149, and Marshal writes
	// the unit back on the price.
	if !l.PriceBaseQuantity.IsSet() && l.PriceBaseQuantityUnit == l.UnitCode {
		l.PriceBaseQuantityUnit = ""
	}
	r.inv.Lines = append(r.inv.Lines, l)
}

// article reads an ARTICLE: the item (BG-31).
func (r *reader) article(n *xmltree.Node, it *invoice.Item) {
	var texts []string
	r.fields(n, articleMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "ARTICLE_ID":
			it.SellerID = r.text(c)
		case "ARTICLE_NAME":
			it.Name = r.text(c)
		case "EAN_CODE":
			it.GlobalID = r.identifier(c)
			if it.GlobalID.Scheme == "" {
				it.GlobalID.Scheme = schemeGTIN
			}
		case "PRODUCT_GROUP":
			cl := invoice.Classification{ListID: r.attr(c, "SCHEME_ID"), ListVersionID: r.attr(c, "SCHEME_VERSION")}
			cl.Code = r.text(c, "SCHEME_ID", "SCHEME_VERSION")
			it.Classifications = append(it.Classifications, cl)
		case "FREE_TEXT":
			texts = append(texts, r.text(c))
		case "ARTICLE_DESCRIPTIONS":
			r.fields(c, descsMulti, func(k *xmltree.Node) bool {
				if k.Name != "ARTICLE_DESCRIPTION" {
					return false
				}
				r.attribute(k, it)
				return true
			})
		default:
			return false
		}
		return true
	})
	it.Description = strings.Join(texts, "\n")
}

// attribute reads an ARTICLE_DESCRIPTION as an item attribute (BG-32):
// DESCRIPTION_TYPE is its name (BT-160), with its code in the attribute
// DESCRIPTION_ID, DESCRIPTION_VALUE its value (BT-161).
func (r *reader) attribute(n *xmltree.Node, it *invoice.Item) {
	a := invoice.ItemAttribute{}
	h := r.hold(n, &a.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DESCRIPTION_TYPE":
			a.TypeCode = r.attr(c, "DESCRIPTION_ID")
			a.Name = r.text(c, "DESCRIPTION_ID")
		case "DESCRIPTION_VALUE":
			a.Value = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	it.Attributes = append(it.Attributes, a)
}

// vat reads a VAT: the category (attribute VAT_TYPE) and the rate. The VAT
// amount of a line, which EN 16931 does not carry, is kept as an extension.
func (r *reader) vat(n *xmltree.Node) (category string, rate invoice.Decimal) {
	category = r.attr(n, "VAT_TYPE")
	r.fields(n, nil, func(c *xmltree.Node) bool {
		if c.Name != "RATE" {
			return false
		}
		rate = r.decimal(c)
		return true
	}, "VAT_TYPE")
	return category, rate
}

// charge reads an allowance (DISCOUNT) or a charge (CHARGES, ROW_CHARGE) of
// the document (BG-20, BG-21) or of a line (BG-27, BG-28).
func (r *reader) charge(n *xmltree.Node, charge bool) invoice.AllowanceCharge {
	ac := invoice.AllowanceCharge{Charge: charge, ReasonCode: r.attr(n, "TYPE")}
	prefix := "DISCOUNT"
	if charge {
		prefix = "CHARGE"
	}
	h := r.hold(n, &ac.Extensions, "TYPE")
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case prefix + "_NAME":
			ac.Reason = r.text(c)
		case "PER_CENT":
			ac.Percentage = r.decimal(c)
		case prefix + "_FROM_AMOUNT":
			r.money(c, excluded(&ac.BaseAmount))
		case prefix + "_AMOUNT":
			r.money(c, excluded(&ac.Amount))
		case "VAT":
			ac.VATCategoryCode, ac.VATRate = r.vat(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	return ac
}

// summary reads SUMMARY: the totals (BG-22), the VAT breakdown (BG-23), the
// allowances and charges of the document (BG-20, BG-21) and the preceding
// invoices (BG-3).
func (r *reader) summary(n *xmltree.Node) {
	inv, t := r.inv, &r.inv.Totals
	r.fields(n, summaryMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "ROWS_TOTAL":
			r.money(c, excluded(&t.LineTotal))
		case "INVOICE_TOTAL":
			r.money(c, func(vat string) *invoice.Decimal {
				switch vat {
				case "EXCLUDED":
					return &t.TaxBasisTotal
				case "INCLUDED", "":
					return &r.payable
				}
				return nil
			})
		case "VAT_SUMMARY":
			return r.vatSummary(c)
		case "VAT_TOTAL":
			r.money(c, anyVAT(&t.TaxTotal))
		case "ROUNDINGS":
			t.RoundingAmount = r.decimal(c)
		case "DISCOUNT":
			inv.AllowancesCharges = append(inv.AllowancesCharges, r.charge(c, false))
		case "DISCOUNTS_TOTAL":
			r.money(c, excluded(&t.AllowanceTotal))
		case "CHARGES":
			inv.AllowancesCharges = append(inv.AllowancesCharges, r.charge(c, true))
		case "CHARGES_TOTAL":
			r.money(c, excluded(&t.ChargeTotal))
		case "PRECEDING_INVOICE_INFORMATION":
			ref := invoice.DocumentReference{}
			h := r.hold(c, &ref.Extensions)
			r.children(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "PRECEDING_INVOICE_ID":
					ref.ID = r.text(k)
				case "PRECEDING_INVOICE_DATE":
					ref.IssueDate = r.dated(k)
				default:
					return false
				}
				return true
			})
			r.release(h)
			inv.PrecedingInvoices = append(inv.PrecedingInvoices, ref)
		case "INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT":
			r.netNode = c
			r.money(c, func(vat string) *invoice.Decimal {
				switch vat {
				case "EXCLUDED":
					return &r.net
				case "INCLUDED", "":
					return &r.gross
				}
				return nil
			})
		case "ADVANCE_PAYMENT":
			r.money(c, included(&t.PaidAmount))
		case "VAT_TOTAL_IN_OTHER_CURRENCY":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "AMOUNT":
					t.TaxTotalInTaxCurrency = r.signed(k, "VAT")
				case "CURRENCY":
					r.fields(k, nil, func(a *xmltree.Node) bool {
						if a.Name != "CODE" {
							return false
						}
						inv.TaxCurrency = r.text(a)
						return true
					})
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
}

// vatSummary reads a VAT_SUMMARY as a VAT breakdown (BG-23). It returns
// false, keeping it as an extension, when its currency (CURRENCY_CODE) is
// not the invoice currency: the breakdown of EN 16931 is in the invoice
// currency.
func (r *reader) vatSummary(n *xmltree.Node) bool {
	for _, c := range n.Children {
		if c.Name == "CURRENCY_CODE" && c.Space == "" && strings.TrimSpace(c.Text) != r.currency {
			return false
		}
	}
	v := invoice.VATBreakdown{CategoryCode: r.attr(n, "VAT_TYPE")}
	h := r.hold(n, &v.Extensions, "VAT_TYPE")
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "RATE":
			v.Rate = r.decimal(c)
		case "ACCORDING":
			r.money(c, excluded(&v.TaxableAmount))
		case "VAT_RATE_TOTAL":
			r.money(c, anyVAT(&v.TaxAmount))
		case "VAT_DESCRIPTION":
			v.ExemptionReason = r.text(c)
		case "EXEMPTION_REASON_CODE":
			v.ExemptionReasonCode = r.text(c)
		case "CURRENCY_CODE":
			r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.inv.VATBreakdown = append(r.inv.VATBreakdown, v)
	return true
}

// The VAT point date codes (BT-8) of UNTDID 2005 that EN 16931 gives, which
// TEAPPSXML follows, and the codes of UNTDID 2475 of the model (see
// invoice.Invoice.TaxPointDateCode), as packages ubl and cii write them.
var taxPointCodes = [][2]string{
	{"3", invoice.TaxPointInvoiceDate},
	{"35", invoice.TaxPointDeliveryDate},
	{"432", invoice.TaxPointPaymentDate},
}

// taxPointFromCode returns the code of the model of a VAT point date code
// of TEAPPSXML; another code is kept as it is.
func taxPointFromCode(code string) string {
	for _, c := range taxPointCodes {
		if c[0] == code {
			return c[1]
		}
	}
	return code
}

// taxPointCode returns the code of TEAPPSXML of a VAT point date code of
// the model; another code is kept as it is.
func taxPointCode(code string) string {
	for _, c := range taxPointCodes {
		if c[1] == code {
			return c[0]
		}
	}
	return code
}

// creditTypes gives the TEAPPSXML types (INVOICE_TYPE) of the credit notes:
// the credit note, the credit invoice, the credit of a transit invoice and
// the credit of an interest invoice.
var creditTypes = map[string]bool{"01": true, "04": true, "05": true, "07": true}

// invoiceTypeOf returns the TEAPPSXML type that Marshal derives from the
// invoice type code (BT-3): 01 for a credit note, 00 otherwise.
func invoiceTypeOf(code string) string {
	if invoice.IsCreditNoteType(code) {
		return "01"
	}
	return "00"
}

// finish completes the invoice once the document is read.
func (r *reader) finish() {
	inv, fi, tx := r.inv, r.fi, r.tx
	// The invoice type code (BT-3) that the document does not give is the
	// one of its TEAPPSXML type: a credit note for the credits, an invoice
	// otherwise.
	if inv.TypeCode == "" {
		inv.TypeCode = invoice.TypeCommercialInvoice
		if creditTypes[r.typeCode] {
			inv.TypeCode = invoice.TypeCreditNote
		}
	}
	if r.typeCode != invoiceTypeOf(inv.TypeCode) {
		tx.InvoiceType = r.typeCode
	}
	if r.fromInt != "" || r.toInt != "" {
		fi.Message = &invoice.FinlandMessage{FromIntermediator: r.fromInt, ToIntermediator: r.toInt}
	}
	// The means of payment: the accounts of the seller, with the means of
	// payment, the card and the debited account.
	means := r.means
	if len(means) == 0 && (r.meansCode != "" || r.meansText != "" || r.card != nil || r.debited != "") {
		means = []invoice.PaymentMeans{{}}
	}
	// The code of the means of payment (BT-81) goes to every account; its
	// text (BT-82), which UBL admits once (UBL-SR-46), to the first one.
	for i := range means {
		means[i].TypeCode = r.meansCode
	}
	if len(means) > 0 {
		means[0].Information = r.meansText
		if r.card != nil {
			means[0].CardID, means[0].CardholderName = r.card.CardID, r.card.CardholderName
		}
		means[0].PayerIBAN = r.debited
	}
	inv.PaymentMeans = means
	if r.terms != "" || !r.due.IsZero() || r.mandate != "" {
		inv.PaymentTerms = []invoice.PaymentTerms{{Description: r.terms, DueDate: r.due, DirectDebitMandateID: r.mandate}}
	}
	// The identifiers of the lines that the rows do not give.
	for i := range inv.Lines {
		if l := &inv.Lines[i]; l.ID == "" {
			l.ID = strconv.Itoa(i + 1)
		}
	}
	r.totals()
}

// totals sets the amount due (BT-115) and the total with VAT (BT-112), and
// derives the totals that the document does not give: the sum of the line
// net amounts (BT-106), of the allowances and charges (BT-107, BT-108), the
// total without VAT (BT-109) and the total VAT (BT-110).
func (r *reader) totals() {
	inv, t := r.inv, &r.inv.Totals
	// INVOICE_TOTAL with VAT is the amount due; the total before the
	// advance payments and the rounding, when the document does not give
	// it (INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT), is derived as EN 16931
	// relates them (BR-CO-16).
	t.DuePayable = r.payable
	t.GrandTotal = r.gross
	if !t.GrandTotal.IsSet() && r.payable.IsSet() {
		t.GrandTotal = r.payable
		if t.PaidAmount.IsSet() {
			t.GrandTotal = t.GrandTotal.Add(t.PaidAmount)
		}
		if t.RoundingAmount.IsSet() {
			t.GrandTotal = t.GrandTotal.Sub(t.RoundingAmount)
		}
	}
	// The total without VAT before the advance payments is the total without
	// VAT, which it gives when INVOICE_TOTAL does not; another value is kept
	// as an extension.
	if r.net.IsSet() {
		switch {
		case !t.TaxBasisTotal.IsSet():
			t.TaxBasisTotal = r.net
		case !r.net.Equal(t.TaxBasisTotal):
			for _, c := range r.netNode.Children {
				if c.Name == "AMOUNT" && c.Space == "" && r.attr(c, "VAT") == "EXCLUDED" {
					r.buf = appendElement(r.buf[:0], c)
					inv.Extensions = append(inv.Extensions, invoice.Extension{Path: "SUMMARY/INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT", XML: string(r.buf)})
					break
				}
			}
		}
	}
	zero := invoice.NewDecimal(0, 2)
	if !t.LineTotal.IsSet() {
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
	if !t.AllowanceTotal.IsSet() && len(allowances) > 0 {
		t.AllowanceTotal = invoice.Sum(append(allowances, zero)...)
	}
	if !t.ChargeTotal.IsSet() && len(charges) > 0 {
		t.ChargeTotal = invoice.Sum(append(charges, zero)...)
	}
	if !t.TaxBasisTotal.IsSet() {
		t.TaxBasisTotal = t.LineTotal
		if t.AllowanceTotal.IsSet() {
			t.TaxBasisTotal = t.TaxBasisTotal.Sub(t.AllowanceTotal)
		}
		if t.ChargeTotal.IsSet() {
			t.TaxBasisTotal = t.TaxBasisTotal.Add(t.ChargeTotal)
		}
	}
	if !t.TaxTotal.IsSet() {
		t.TaxTotal = zero
		for i := range inv.VATBreakdown {
			t.TaxTotal = invoice.Sum(t.TaxTotal, inv.VATBreakdown[i].TaxAmount)
		}
	}
}

// isZero reports whether the value v points to is the zero value.
func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
