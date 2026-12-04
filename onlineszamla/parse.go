package onlineszamla

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Namespaces of the invoice data of Online Számla 3.0: the namespace of the
// root element InvoiceData and of most elements, the namespace of the base
// types (tax numbers and addresses), and the namespace of the common types
// of the NAV, which holds no element of the invoice data.
const (
	Namespace       = "http://schemas.nav.gov.hu/OSA/3.0/data"
	NamespaceBase   = "http://schemas.nav.gov.hu/OSA/3.0/base"
	NamespaceCommon = "http://schemas.nav.gov.hu/NTCA/1.0/common"
)

// SchemaVersion is the version of the schema of the invoice data that Parse
// reads and Marshal writes.
const SchemaVersion = "3.0"

// ErrNotInvoiceData is returned (wrapped) by Parse when the document is
// well-formed XML but not the invoice data of Online Számla 3.0, for
// example a request of the API of the NAV (ManageInvoiceRequest) or invoice
// data of version 2.0.
var ErrNotInvoiceData = errors.New("onlineszamla: not the invoice data of Online Számla 3.0 (InvoiceData)")

// Issue is a value that could not be read: a malformed amount, date, number
// or boolean. The corresponding field of the invoice is left empty.
type Issue struct {
	Path    string // location of the element, as given by xmltree.Node.Path
	Line    int    // line of the element in the document, 1-based
	Message string
}

// String formats the issue as "line <Line>: <Path>: <Message>".
func (i Issue) String() string {
	return "line " + strconv.Itoa(i.Line) + ": " + i.Path + ": " + i.Message
}

// IssuesError is the error returned by Parse, together with the invoice,
// when some values could not be read. Everything else was read: a caller
// that tolerates incomplete data can use the invoice and inspect Issues with
// errors.As.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		return "onlineszamla: unreadable value at " + e.Issues[0].String()
	}
	return "onlineszamla: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsInvoiceData reports whether root is the root element of the invoice
// data of Online Számla 3.0: InvoiceData in the namespace Namespace.
func IsInvoiceData(root *xmltree.Node) bool {
	return root != nil && root.Name == "InvoiceData" && root.Space == Namespace
}

// Parse reads the invoice data of a document that holds a single invoice
// (invoiceMain/invoice). For a document that modifies several invoices
// (invoiceMain/batchInvoice), it returns the first one and an *IssuesError
// that says how many there are: ParseAll reads them all.
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not InvoiceData in the namespace of version 3.0 (the error then
// wraps ErrNotInvoiceData). When some values cannot be read, Parse returns
// the invoice with the corresponding fields empty and an *IssuesError
// listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// documentation of the package describes it, and the rest to the national
// blocks of the model (see invoice.Hungary). The invoice has the EN 16931
// profile (invoice.ProfileEN16931). The totals without VAT (BT-109), of
// VAT (BT-110) and with VAT (BT-112) are read as Online Számla gives them;
// the sum of the line net amounts (BT-106) and the amount due (BT-115),
// which it does not give, are derived, and so are the net amounts of a
// simplified invoice, which gives amounts with VAT and their VAT content.
//
// Nothing is dropped: the elements that the model does not carry (the
// product fee data, the new means of transport, the purchase of diesel
// oil…) and the elements of other namespaces are kept as extensions (see
// invoice.Extension), in the Extensions field of the value that encloses
// them (the invoice, a party, a line), with paths made of the local names
// of the elements ("invoiceMain/invoice/productFeeSummary"). Marshal writes
// back those that the schema places; Invoice.Unmodeled lists them.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("onlineszamla: %w", err)
	}
	return ParseTreeFirst(root)
}

// ParseTreeFirst reads an already parsed tree as Parse reads a document: its
// first invoice, with an *IssuesError when some values cannot be read or the
// document modifies several invoices. If root is not the invoice data of
// Online Számla 3.0, it returns no invoice and an error that wraps
// ErrNotInvoiceData.
func ParseTreeFirst(root *xmltree.Node) (*invoice.Invoice, error) {
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	invs, issues := ParseTree(root)
	if len(invs) > 1 {
		issues = append(issues, Issue{Path: root.Path(), Line: root.Line, Message: "the document modifies " + strconv.Itoa(len(invs)) +
			" invoices (batchInvoice); only the first is read, ParseAll reads them all"})
	}
	if len(issues) > 0 {
		return invs[0], &IssuesError{Issues: issues}
	}
	return invs[0], nil
}

// ParseAll reads every invoice of a document: the single invoice of
// invoiceMain/invoice, or one invoice per batchInvoice of a document that
// modifies several invoices, which share the number, the issue date and the
// completeness indicator of the document (see Parse).
func ParseAll(data []byte) ([]*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("onlineszamla: %w", err)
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

// ParseTree reads the invoices of an already parsed tree (see ParseAll). If
// root is not the invoice data of Online Számla 3.0, it returns no invoice
// and a single issue that says why.
func ParseTree(root *xmltree.Node) ([]*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	r := &reader{}
	// The header of the document, shared by its invoices.
	var head invoice.Invoice
	headHU := new(invoice.Hungary)
	var mains []*xmltree.Node
	r.ext, r.path = &head.Extensions, nil
	r.keepAttrs(root, "")
	r.children(root, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "invoiceNumber":
			head.Number = r.text(c)
		case "invoiceIssueDate":
			head.IssueDate = r.date(c)
		case "completenessIndicator":
			headHU.CompletenessIndicator = r.boolean(c)
		case "invoiceMain":
			mains = append(mains, c)
		default:
			return false
		}
		return true
	})
	var invs []*invoice.Invoice
	newInvoice := func() *invoice.Invoice {
		inv := &invoice.Invoice{Profile: invoice.ProfileEN16931, Number: head.Number, IssueDate: head.IssueDate}
		hu := *headHU
		inv.Hungary = &hu
		inv.Extensions = slices.Clone(head.Extensions)
		return inv
	}
	for _, m := range mains {
		r.path = nil
		r.keepAttrs(m, m.Name)
		r.path = []string{m.Name}
		r.children(m, names("batchInvoice"), func(c *xmltree.Node) bool {
			switch c.Name {
			case "invoice":
				if len(invs) > 0 {
					return false
				}
				inv := newInvoice()
				r.invoice(inv, c)
				invs = append(invs, inv)
			case "batchInvoice":
				inv := newInvoice()
				r.inv, r.hu = inv, inv.Hungary
				r.ext = &inv.Extensions
				r.fields(c, nil, func(b *xmltree.Node) bool {
					switch b.Name {
					case "batchIndex":
						inv.Hungary.BatchIndex = r.integer(b)
					case "invoice":
						r.invoice(inv, b)
					default:
						return false
					}
					return true
				})
				invs = append(invs, inv)
			default:
				return false
			}
			return true
		})
	}
	if len(invs) == 0 {
		inv := newInvoice()
		r.inv, r.hu = inv, inv.Hungary
		r.finish()
		invs = append(invs, inv)
	}
	return invs, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotInvoiceData
	case IsInvoiceData(root):
		return nil
	}
	return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotInvoiceData, root.Name, root.Space)
}

// reader maps the tree of the invoice data to the model.
//
// Every element of the document is either read into a field of the model or
// kept as an extension: each container function handles the children it
// knows and passes the others to unread. Extensions go to the value being
// read whose Extensions field is ext, with a path relative to the element of
// that value (path holds the names of the elements).
type reader struct {
	issues []Issue

	ext  *[]invoice.Extension
	path []string

	inv *invoice.Invoice
	hu  *invoice.Hungary

	// The data of the invoice that finish turns into EN 16931 fields.
	method, account string
	reference       bool // invoiceReference
	selfBilling     bool
	vatHUF          invoice.Decimal // invoiceVatAmountHUF
	simplified      bool            // summarySimplified

	buf []byte
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// format reports whether c is an element of the format: in the namespace of
// the data or of the base types.
func format(c *xmltree.Node) bool { return c.Space == Namespace || c.Space == NamespaceBase }

// holder is the state saved by hold.
type holder struct {
	ext  *[]invoice.Extension
	path []string
}

// hold makes the value whose Extensions field is ext the receiver of the
// extensions found until release, with paths relative to n, its element.
func (r *reader) hold(n *xmltree.Node, ext *[]invoice.Extension) holder {
	h := holder{r.ext, r.path}
	r.ext, r.path = ext, nil
	r.keepAttrs(n, "")
	return h
}

func (r *reader) release(h holder) { r.ext, r.path = h.ext, h.path }

// enter starts reading the children of the container n: its attributes are
// kept as extensions and its name extends the path.
func (r *reader) enter(n *xmltree.Node) {
	r.keepAttrs(n, r.attrPath(n))
	r.path = append(r.path, qname(n))
}

func (r *reader) leave() { r.path = r.path[:len(r.path)-1] }

// unread keeps n, a child of the current container, as an extension.
func (r *reader) unread(n *xmltree.Node) {
	r.buf = appendElement(r.buf[:0], n)
	*r.ext = append(*r.ext, invoice.Extension{Path: strings.Join(r.path, "/"), XML: string(r.buf)})
}

// keepAttrs keeps the unqualified attributes of n, whose location is path
// (see attrPath): the schema declares none. Attributes in another namespace
// (xsi:schemaLocation…) are not part of the data.
func (r *reader) keepAttrs(n *xmltree.Node, path string) {
	for _, a := range n.Attrs {
		if a.Prefix != "" {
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

// qname returns the name of n, with its prefix when it is an element of
// another namespace than the ones of the format.
func qname(n *xmltree.Node) string {
	if n.Prefix != "" && !format(n) {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML with the conventional prefixes
// of Marshal: the elements of the namespace of the data are written with
// their name alone, those of the base types with the prefix base, the other
// elements keep their prefix and get a namespace declaration. The attributes
// of other namespaces (xsi:…) are not kept.
func appendElement(b []byte, n *xmltree.Node) []byte {
	name, decl := n.Name, ""
	switch {
	case n.Space == Namespace:
	case n.Space == NamespaceBase:
		name = "base:" + n.Name
	case n.Space != "":
		if n.Prefix != "" {
			name = n.Prefix + ":" + n.Name
			decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		} else {
			decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		}
	default:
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

// children reads the children of n, whose element is the current container
// or the element of the value held: f handles each element of the format
// the first time it appears, or each time when multi holds its name, and
// returns false for an element it does not take. The other elements are
// kept as extensions.
func (r *reader) children(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	var seen map[string]bool
	for _, c := range n.Children {
		if !format(c) || seen[c.Name] && !multi[c.Name] || !f(c) {
			r.unread(c)
			continue
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		seen[c.Name] = true
	}
}

// fields reads the children of the container n with f (see children).
func (r *reader) fields(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	r.enter(n)
	r.children(n, multi, f)
	r.leave()
}

// text returns the trimmed text of the leaf n, and keeps its attributes and
// its child elements.
func (r *reader) text(n *xmltree.Node) string {
	r.keepAttrs(n, r.attrPath(n))
	if len(n.Children) > 0 {
		r.path = append(r.path, qname(n))
		for _, k := range n.Children {
			r.unread(k)
		}
		r.leave()
	}
	return strings.TrimSpace(n.Text)
}

// decimal reads an amount, a rate or a quantity (xs:decimal).
func (r *reader) decimal(n *xmltree.Node) invoice.Decimal {
	s := r.text(n)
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

// boolean reads an xs:boolean.
func (r *reader) boolean(n *xmltree.Node) bool {
	switch s := r.text(n); s {
	case "true", "1":
		return true
	case "false", "0", "":
		return false
	default:
		r.issue(n, strconv.Quote(s)+" is not a boolean")
		return false
	}
}

// integer reads a positive integer (an index).
func (r *reader) integer(n *xmltree.Node) int {
	s := r.text(n)
	if s == "" {
		return 0
	}
	i, err := strconv.Atoi(strings.TrimPrefix(s, "+"))
	if err != nil || i < 0 {
		r.issue(n, strconv.Quote(s)+" is not a positive integer")
		return 0
	}
	return i
}

// list reads a list of values: the children named item of n.
func (r *reader) list(n *xmltree.Node, item string) []string {
	var out []string
	r.fields(n, names(item), func(c *xmltree.Node) bool {
		if c.Name != item {
			return false
		}
		out = append(out, r.text(c))
		return true
	})
	return out
}

// invoice reads an invoice element (InvoiceType) into inv.
func (r *reader) invoice(inv *invoice.Invoice, n *xmltree.Node) {
	r.inv, r.hu = inv, inv.Hungary
	r.method, r.account, r.reference, r.selfBilling, r.vatHUF, r.simplified = "", "", false, false, invoice.Decimal{}, false
	saved := r.path
	r.ext = &inv.Extensions
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "invoiceReference":
			r.invoiceReference(c)
		case "invoiceHead":
			r.head(c)
		case "invoiceLines":
			r.lines(c)
		case "invoiceSummary":
			r.summary(c)
		default:
			// productFeeSummary and the unknown elements.
			return false
		}
		return true
	})
	r.path = saved
	r.finish()
}

// invoiceReference reads the reference to the modified invoice.
func (r *reader) invoiceReference(n *xmltree.Node) {
	r.reference = true
	var ref invoice.DocumentReference
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "originalInvoiceNumber":
			ref.ID = r.text(c)
		case "modifyWithoutMaster":
			r.hu.ModifyWithoutMaster = r.boolean(c)
		case "modificationIndex":
			r.hu.ModificationIndex = r.integer(c)
		default:
			return false
		}
		return true
	})
	r.inv.PrecedingInvoices = append(r.inv.PrecedingInvoices, ref)
}

// head reads the head of the invoice: the parties and the details.
func (r *reader) head(n *xmltree.Node) {
	inv := r.inv
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "supplierInfo":
			r.party(c, &inv.Seller, roleSupplier)
		case "customerInfo":
			r.party(c, &inv.Buyer, roleCustomer)
		case "fiscalRepresentativeInfo":
			inv.SellerTaxRepresentative = new(invoice.Party)
			r.party(c, inv.SellerTaxRepresentative, roleRepresentative)
		case "invoiceDetail":
			r.detail(c)
		default:
			return false
		}
		return true
	})
}

// Roles of the parties, which name their elements.
const (
	roleSupplier       = "supplier"
	roleCustomer       = "customer"
	roleRepresentative = "fiscalRepresentative"
)

// taxNumber reads a tax number (TaxNumberType) and, for a buyer, the tax
// number of the member of its group, written as
// invoice.FormatHungarianTaxNumber writes them.
func (r *reader) taxNumber(n *xmltree.Node, group *string) string {
	var id, vat, county string
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch {
		case c.Space == NamespaceBase && c.Name == "taxpayerId":
			id = r.text(c)
		case c.Space == NamespaceBase && c.Name == "vatCode":
			vat = r.text(c)
		case c.Space == NamespaceBase && c.Name == "countyCode":
			county = r.text(c)
		case c.Space == Namespace && c.Name == "groupMemberTaxNumber" && group != nil:
			*group = r.taxNumber(c, nil)
		default:
			return false
		}
		return true
	})
	return invoice.FormatHungarianTaxNumber(id, vat, county)
}

// party reads the data of a party (SupplierInfoType, CustomerInfoType,
// FiscalRepresentativeType), whose elements are named after role.
func (r *reader) party(n *xmltree.Node, p *invoice.Party, role string) {
	hp := new(invoice.HungaryParty)
	h := r.hold(n, &p.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case role + "TaxNumber":
			p.TaxRegistrationID = r.taxNumber(c, &hp.GroupMemberTaxNumber)
		case "groupMemberTaxNumber":
			if role != roleSupplier {
				return false
			}
			hp.GroupMemberTaxNumber = r.taxNumber(c, nil)
		case "communityVatNumber":
			if role != roleSupplier {
				return false
			}
			p.VATID = r.text(c)
		case role + "Name":
			p.Name = r.text(c)
		case role + "Address":
			r.address(c, p, hp)
		case role + "BankAccountNumber":
			if role == roleSupplier {
				r.account = r.text(c)
			} else {
				hp.BankAccount = r.text(c)
			}
		case "individualExemption":
			if role != roleSupplier {
				return false
			}
			hp.IndividualExemption = r.boolean(c)
		case "exciseLicenceNum":
			if role != roleSupplier {
				return false
			}
			hp.ExciseLicence = r.text(c)
		case "customerVatStatus":
			if role != roleCustomer {
				return false
			}
			hp.VATStatus = r.text(c)
		case "customerVatData":
			if role != roleCustomer {
				return false
			}
			r.fields(c, nil, func(v *xmltree.Node) bool {
				switch v.Name {
				case "customerTaxNumber":
					p.TaxRegistrationID = r.taxNumber(v, &hp.GroupMemberTaxNumber)
				case "communityVatNumber":
					p.VATID = r.text(v)
				case "thirdStateTaxId":
					hp.ThirdStateTaxID = r.text(v)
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
	r.release(h)
	if role == roleRepresentative {
		// The VAT identifier of the tax representative (BT-63) is that of
		// its tax number.
		if id, _, _, ok := invoice.SplitHungarianTaxNumber(p.TaxRegistrationID); ok {
			p.VATID = "HU" + id
		}
	}
	if !isZero(hp) {
		p.Hungary = hp
	}
}

// address reads an address (AddressType): a simple or a detailed address,
// whose parts that the EN 16931 address does not have go to the national
// block of the party.
func (r *reader) address(n *xmltree.Node, p *invoice.Party, hp *invoice.HungaryParty) {
	a := &p.Address
	r.fields(n, nil, func(c *xmltree.Node) bool {
		if c.Space != NamespaceBase || c.Name != "simpleAddress" && c.Name != "detailedAddress" {
			return false
		}
		var d invoice.HungaryAddress
		var detail string
		r.fields(c, nil, func(e *xmltree.Node) bool {
			if e.Space != NamespaceBase {
				return false
			}
			switch e.Name {
			case "countryCode":
				a.CountryCode = r.text(e)
			case "region":
				a.CountrySubdivision = r.text(e)
			case "postalCode":
				// 0000 is the postal code of an address that has none
				// (section 2.1.3 of the interface specification).
				if pc := r.text(e); pc != noPostCode {
					a.PostCode = pc
				}
			case "city":
				a.City = r.text(e)
			case "additionalAddressDetail":
				if c.Name != "simpleAddress" {
					return false
				}
				detail = r.text(e)
			default:
				if c.Name != "detailedAddress" {
					return false
				}
				f := addressField(&d, e.Name)
				if f == nil {
					return false
				}
				*f = r.text(e)
			}
			return true
		})
		if c.Name == "simpleAddress" {
			a.Line1 = detail
			return true
		}
		a.Line1, a.Line2, a.Line3 = addressLines(&d)
		hp.Address = &d
		return true
	})
}

// addressField returns the field of d of the element name of a detailed
// address, or nil.
func addressField(d *invoice.HungaryAddress, name string) *string {
	switch name {
	case "streetName":
		return &d.StreetName
	case "publicPlaceCategory":
		return &d.PublicPlaceCategory
	case "number":
		return &d.Number
	case "building":
		return &d.Building
	case "staircase":
		return &d.Staircase
	case "floor":
		return &d.Floor
	case "door":
		return &d.Door
	case "lotNumber":
		return &d.LotNumber
	}
	return nil
}

// addressLines returns the address lines (BT-35, BT-36, BT-162) of a
// detailed address: the street, its type and the number; the building, the
// staircase, the floor and the door; the lot number.
func addressLines(d *invoice.HungaryAddress) (line1, line2, line3 string) {
	join := func(sep string, parts ...string) string {
		var out []string
		for _, s := range parts {
			if s != "" {
				out = append(out, s)
			}
		}
		return strings.Join(out, sep)
	}
	return join(" ", d.StreetName, d.PublicPlaceCategory, d.Number),
		join(" ", d.Building, d.Staircase, d.Floor, d.Door), d.LotNumber
}

// detail reads the details of the invoice (InvoiceDetailType).
func (r *reader) detail(n *xmltree.Node) {
	inv, hu := r.inv, r.hu
	var rate invoice.Decimal
	r.fields(n, names("additionalInvoiceData"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "invoiceCategory":
			hu.Category = r.text(c)
		case "invoiceDeliveryDate":
			inv.DeliveryDate = r.date(c)
		case "invoiceDeliveryPeriodStart":
			inv.InvoicingPeriod.Start = r.date(c)
		case "invoiceDeliveryPeriodEnd":
			inv.InvoicingPeriod.End = r.date(c)
		case "invoiceAccountingDeliveryDate":
			hu.AccountingDeliveryDate = r.date(c)
		case "periodicalSettlement":
			hu.PeriodicalSettlement = r.boolean(c)
		case "smallBusinessIndicator":
			hu.SmallBusiness = r.boolean(c)
		case "currencyCode":
			inv.Currency = r.text(c)
		case "exchangeRate":
			rate = r.decimal(c)
		case "utilitySettlementIndicator":
			hu.UtilitySettlement = r.boolean(c)
		case "selfBillingIndicator":
			r.selfBilling = r.boolean(c)
		case "paymentMethod":
			r.method = r.text(c)
		case "paymentDate":
			inv.PaymentTerms = []invoice.PaymentTerms{{DueDate: r.date(c)}}
		case "cashAccountingIndicator":
			hu.CashAccounting = r.boolean(c)
		case "invoiceAppearance":
			hu.Appearance = r.text(c)
		case "conventionalInvoiceInfo":
			hu.ConventionalInfo = r.conventional(c)
		case "additionalInvoiceData":
			hu.AdditionalData = append(hu.AdditionalData, r.data(c))
		default:
			return false
		}
		return true
	})
	if rate.IsSet() {
		inv.CurrencyExchange = &invoice.CurrencyExchange{SourceCurrency: inv.Currency, TargetCurrency: currencyHUF, Rate: rate}
	}
}

// currencyHUF is the code of the forint, the currency of the amounts in
// forints (…HUF elements).
const currencyHUF = "HUF"

// conventionalLists gives the elements of a ConventionalInvoiceInfoType,
// in the order of the schema, with the element of their items and the field
// of the national block.
var conventionalLists = []struct {
	list, item string
	field      func(*invoice.HungaryConventionalInfo) *[]string
}{
	{"orderNumbers", "orderNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.OrderNumbers }},
	{"deliveryNotes", "deliveryNote", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.DeliveryNotes }},
	{"shippingDates", "shippingDate", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.ShippingDates }},
	{"contractNumbers", "contractNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.ContractNumbers }},
	{"supplierCompanyCodes", "supplierCompanyCode", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.SupplierCompanyCodes }},
	{"customerCompanyCodes", "customerCompanyCode", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.CustomerCompanyCodes }},
	{"dealerCodes", "dealerCode", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.DealerCodes }},
	{"costCenters", "costCenter", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.CostCenters }},
	{"projectNumbers", "projectNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.ProjectNumbers }},
	{"generalLedgerAccountNumbers", "generalLedgerAccountNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.GeneralLedgerAccountNumbers }},
	{"glnNumbersSupplier", "glnNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.SupplierGLNs }},
	{"glnNumbersCustomer", "glnNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.CustomerGLNs }},
	{"materialNumbers", "materialNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.MaterialNumbers }},
	{"itemNumbers", "itemNumber", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.ItemNumbers }},
	{"ekaerIds", "ekaerId", func(c *invoice.HungaryConventionalInfo) *[]string { return &c.EkaerIDs }},
}

// conventional reads the references of an invoice or of a line
// (ConventionalInvoiceInfoType).
func (r *reader) conventional(n *xmltree.Node) *invoice.HungaryConventionalInfo {
	ci := new(invoice.HungaryConventionalInfo)
	r.fields(n, nil, func(c *xmltree.Node) bool {
		for _, l := range conventionalLists {
			if c.Name == l.list {
				f := l.field(ci)
				*f = append(*f, r.list(c, l.item)...)
				return true
			}
		}
		return false
	})
	return ci
}

// data reads an additional data (AdditionalDataType).
func (r *reader) data(n *xmltree.Node) invoice.HungaryData {
	var d invoice.HungaryData
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "dataName":
			d.Name = r.text(c)
		case "dataDescription":
			d.Description = r.text(c)
		case "dataValue":
			d.Value = r.text(c)
		default:
			return false
		}
		return true
	})
	return d
}

// lines reads the lines of the invoice (LinesType).
func (r *reader) lines(n *xmltree.Node) {
	r.fields(n, names("line"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "mergedItemIndicator":
			r.hu.MergedItems = r.boolean(c)
		case "line":
			r.line(c)
		default:
			return false
		}
		return true
	})
}

// lineExtensions are the elements of a line that the model does not carry,
// kept as extensions of the line and written back by Marshal at their
// place: the data of the new means of transport, of the product fee and of
// the purchase of diesel oil.
var lineExtensions = []string{"newTransportMean", "depositIndicator", "obligatedForProductFee", "GPCExcise",
	"dieselOilPurchase", "netaDeclaration", "productFeeClause", "lineProductFeeContent"}

// units gives the code of UN/ECE Recommendation 20 (BT-130) of each unit of
// measure of the schema (UnitOfMeasureType).
var units = map[string]string{
	"PIECE": "H87", "KILOGRAM": "KGM", "TON": "TNE", "KWH": "KWH", "DAY": "DAY", "HOUR": "HUR", "MINUTE": "MIN",
	"MONTH": "MON", "LITER": "LTR", "KILOMETER": "KMT", "CUBIC_METER": "MTQ", "METER": "MTR", "LINEAR_METER": "LM",
	"CARTON": "CT", "PACK": "PK",
}

// line reads a line (LineType).
func (r *reader) line(n *xmltree.Node) {
	r.inv.Lines = append(r.inv.Lines, invoice.Line{})
	l := &r.inv.Lines[len(r.inv.Lines)-1]
	hl := new(invoice.HungaryLine)
	h := r.hold(n, &l.Extensions)
	var discount *invoice.AllowanceCharge
	expression, simplified := true, false
	r.children(n, names("lineProductFeeContent", "additionalLineData"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "lineNumber":
			l.ID = r.text(c)
		case "lineModificationReference":
			r.fields(c, nil, func(m *xmltree.Node) bool {
				switch m.Name {
				case "lineNumberReference":
					hl.ModifiedLine = r.text(m)
				case "lineOperation":
					hl.LineOperation = r.text(m)
				default:
					return false
				}
				return true
			})
		case "referencesToOtherLines":
			hl.OtherLines = r.list(c, "referenceToOtherLine")
		case "advanceData":
			r.fields(c, nil, func(a *xmltree.Node) bool {
				switch a.Name {
				case "advanceIndicator":
					hl.Advance = r.boolean(a)
				case "advancePaymentData":
					r.fields(a, nil, func(p *xmltree.Node) bool {
						switch p.Name {
						case "advanceOriginalInvoice":
							hl.AdvanceInvoice = r.text(p)
						case "advancePaymentDate":
							hl.AdvancePaymentDate = r.date(p)
						case "advanceExchangeRate":
							hl.AdvanceExchangeRate = r.decimal(p)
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
		case "productCodes":
			r.fields(c, names("productCode"), func(p *xmltree.Node) bool {
				if p.Name != "productCode" {
					return false
				}
				hl.ProductCodes = append(hl.ProductCodes, r.productCode(p))
				return true
			})
		case "lineExpressionIndicator":
			expression = r.boolean(c)
		case "lineNatureIndicator":
			hl.Nature = r.text(c)
		case "lineDescription":
			l.Item.Name = r.text(c)
		case "quantity":
			l.Quantity = r.decimal(c)
		case "unitOfMeasure":
			u := r.text(c)
			if code, ok := units[u]; ok {
				l.UnitCode = code
			} else if u != "OWN" {
				r.issue(c, strconv.Quote(u)+" is not a unit of measure of the schema")
			}
		case "unitOfMeasureOwn":
			hl.UnitOfMeasureOwn = r.text(c)
		case "unitPrice":
			hl.UnitPrice = r.decimal(c)
		case "unitPriceHUF":
			hl.UnitPriceHUF = r.decimal(c)
		case "lineDiscountData":
			discount = &invoice.AllowanceCharge{}
			r.fields(c, nil, func(d *xmltree.Node) bool {
				switch d.Name {
				case "discountDescription":
					discount.Reason = r.text(d)
				case "discountValue":
					discount.Amount = r.decimal(d)
				case "discountRate":
					discount.Percentage = percent(r.decimal(d))
				default:
					return false
				}
				return true
			})
		case "lineAmountsNormal":
			r.lineAmounts(c, l, hl, false)
		case "lineAmountsSimplified":
			simplified = true
			r.lineAmounts(c, l, hl, true)
		case "intermediatedService":
			hl.Intermediated = r.boolean(c)
		case "aggregateInvoiceLineData":
			r.fields(c, nil, func(a *xmltree.Node) bool {
				switch a.Name {
				case "lineExchangeRate":
					hl.ExchangeRate = r.decimal(a)
				case "lineDeliveryDate":
					l.DeliveryDate = r.date(a)
				default:
					return false
				}
				return true
			})
		case "conventionalLineInfo":
			hl.ConventionalInfo = r.conventional(c)
		case "additionalLineData":
			hl.AdditionalData = append(hl.AdditionalData, r.data(c))
		default:
			// The elements of lineExtensions and the unknown elements.
			return false
		}
		return true
	})
	r.release(h)
	hl.NoExpression = !expression
	if discount != nil {
		l.AllowancesCharges = append(l.AllowancesCharges, *discount)
	}
	for _, pc := range hl.ProductCodes {
		if pc.Category == "OWN" {
			l.Item.SellerID = or(pc.OwnValue, pc.Value)
			break
		}
	}
	switch {
	case !simplified:
		// The unit price of a line of a normal invoice is its net price.
		l.NetPrice, hl.UnitPrice = hl.UnitPrice, invoice.Decimal{}
	case l.Quantity.IsSet() && !l.Quantity.IsZero() && l.NetAmount.IsSet():
		// A simplified line gives its unit price with VAT.
		l.NetPrice = l.NetAmount.Div(l.Quantity, max(2, hl.UnitPrice.Scale()))
	}
	l.Hungary = hl
}

// productCode reads a product code (ProductCodeType).
func (r *reader) productCode(n *xmltree.Node) invoice.HungaryProductCode {
	var pc invoice.HungaryProductCode
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "productCodeCategory":
			pc.Category = r.text(c)
		case "productCodeValue":
			pc.Value = r.text(c)
		case "productCodeOwnValue":
			pc.OwnValue = r.text(c)
		default:
			return false
		}
		return true
	})
	return pc
}

// lineAmounts reads the amounts of a line of a normal invoice
// (LineAmountsNormalType) or of a simplified one
// (LineAmountsSimplifiedType).
func (r *reader) lineAmounts(n *xmltree.Node, l *invoice.Line, hl *invoice.HungaryLine, simplified bool) {
	pair := func(c *xmltree.Node, amount, huf string, a, b *invoice.Decimal) {
		r.fields(c, nil, func(e *xmltree.Node) bool {
			switch e.Name {
			case amount:
				*a = r.decimal(e)
			case huf:
				*b = r.decimal(e)
			default:
				return false
			}
			return true
		})
	}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "lineNetAmountData":
			if simplified {
				return false
			}
			pair(c, "lineNetAmount", "lineNetAmountHUF", &l.NetAmount, &hl.NetAmountHUF)
		case "lineVatRate":
			l.VATCategoryCode, l.VATRate, hl.VAT = r.vatRate(c)
		case "lineVatData":
			if simplified {
				return false
			}
			pair(c, "lineVatAmount", "lineVatAmountHUF", &hl.VATAmount, &hl.VATAmountHUF)
		case "lineGrossAmountData":
			if simplified {
				return false
			}
			pair(c, "lineGrossAmountNormal", "lineGrossAmountNormalHUF", &hl.GrossAmount, &hl.GrossAmountHUF)
		case "lineGrossAmountSimplified":
			if !simplified {
				return false
			}
			hl.GrossAmount = r.decimal(c)
		case "lineGrossAmountSimplifiedHUF":
			if !simplified {
				return false
			}
			hl.GrossAmountHUF = r.decimal(c)
		default:
			return false
		}
		return true
	})
	if simplified {
		vat := contentTax(hl.GrossAmount, hl.VAT.Content)
		if hl.GrossAmount.IsSet() {
			l.NetAmount = hl.GrossAmount.Sub(vat)
		}
	}
}

// contentTax returns the VAT that a gross amount holds, given its VAT
// content: the gross amount times the content, rounded to two decimals; 0
// without content (an exempt amount).
func contentTax(gross, content invoice.Decimal) invoice.Decimal {
	if !gross.IsSet() || !content.IsSet() {
		return invoice.NewDecimal(0, 2)
	}
	return gross.Mul(content).Round(2)
}

// zero is the VAT rate of the exempt, reverse charge and margin scheme
// categories, which EN 16931 requires (BR-E-05, BR-AE-05, BR-IC-05,
// BR-G-05); a transaction out of scope has no rate (BR-O-05).
var zero = invoice.DecimalFromInt(0)

// vatRate reads a VAT rate (VatRateType) as an EN 16931 VAT category code
// and rate, and the national data that they do not give.
func (r *reader) vatRate(n *xmltree.Node) (category string, rate invoice.Decimal, hv invoice.HungaryVATRate) {
	caseReason := func(c *xmltree.Node) {
		r.fields(c, nil, func(e *xmltree.Node) bool {
			switch e.Name {
			case "case":
				hv.Case = r.text(e)
			case "reason":
				hv.Reason = r.text(e)
			default:
				return false
			}
			return true
		})
	}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "vatPercentage":
			rate = percent(r.decimal(c))
			category = rateCategory(rate)
		case "vatContent":
			hv.Content = r.decimal(c)
			rate = contentRate(hv.Content)
			category = rateCategory(rate)
		case "vatExemption":
			caseReason(c)
			category, rate = exemptionCategory(hv.Case), zero
		case "vatOutOfScope":
			caseReason(c)
			category = categoryOutOfScope
		case "vatDomesticReverseCharge":
			r.boolean(c)
			category, rate = categoryReverseCharge, zero
		case "marginSchemeIndicator":
			hv.MarginScheme = r.text(c)
			category, rate = categoryExempt, zero
		case "vatAmountMismatch":
			hv.AmountMismatch = true
			r.fields(c, nil, func(e *xmltree.Node) bool {
				switch e.Name {
				case "vatRate":
					rate = percent(r.decimal(e))
				case "case":
					hv.Case = r.text(e)
				default:
					return false
				}
				return true
			})
			category = rateCategory(rate)
		case "noVatCharge":
			r.boolean(c)
			hv.NoVATCharge = true
			category = categoryOutOfScope
		default:
			return false
		}
		return true
	})
	return category, rate, hv
}

// VAT category codes of EN 16931 (UNTDID 5305).
const (
	categoryStandard      = "S"
	categoryZero          = "Z"
	categoryExempt        = "E"
	categoryReverseCharge = "AE"
	categoryIntraEU       = "K"
	categoryExport        = "G"
	categoryOutOfScope    = "O"
)

// rateCategory returns the VAT category of a rate: zero rated for 0,
// standard rated otherwise.
func rateCategory(rate invoice.Decimal) string {
	if rate.IsSet() && rate.IsZero() {
		return categoryZero
	}
	return categoryStandard
}

// exemptionCategory returns the VAT category of the case of an exemption:
// the intra-Community supplies (KBAET, KBAUK) are K, the exports (EAM) G,
// the other exemptions E.
func exemptionCategory(c string) string {
	switch c {
	case "KBAET", "KBAUK":
		return categoryIntraEU
	case "EAM":
		return categoryExport
	}
	return categoryExempt
}

// percent returns a rate of the schema (RateType, 0.27) as a percentage
// (27), without trailing zeros.
func percent(d invoice.Decimal) invoice.Decimal {
	if !d.IsSet() {
		return d
	}
	return trimZeros(shift(d, 2))
}

// fraction returns a percentage (27) as a rate of the schema (0.27).
func fraction(d invoice.Decimal) invoice.Decimal {
	if !d.IsSet() {
		return d
	}
	return trimZeros(shift(d, -2))
}

// shift moves the decimal point of d by n places to the right (to the left
// when n is negative).
func shift(d invoice.Decimal, n int) invoice.Decimal {
	coef, scale := d.Coef(), d.Scale()-n
	for scale < 0 {
		coef *= 10
		scale++
	}
	return invoice.NewDecimal(coef, scale)
}

// trimZeros removes the trailing zeros of the decimals of d.
func trimZeros(d invoice.Decimal) invoice.Decimal {
	coef, scale := d.Coef(), d.Scale()
	for scale > 0 && coef%10 == 0 {
		coef /= 10
		scale--
	}
	return invoice.NewDecimal(coef, scale)
}

// contentRate returns the VAT rate of a VAT content: the whole rate whose
// content, rate / (100 + rate) rounded to four decimals as the NAV rounds
// it, is the content (27 for 0.2126, 18 for 0.1525, 5 for 0.0476), else the
// rate computed from the content, rounded to two decimals.
func contentRate(content invoice.Decimal) invoice.Decimal {
	if !content.IsSet() {
		return content
	}
	for p := int64(0); p < 100; p++ {
		if vatContent(invoice.DecimalFromInt(p)).Equal(content) {
			return invoice.DecimalFromInt(p)
		}
	}
	one := invoice.DecimalFromInt(1)
	return trimZeros(content.Mul(invoice.DecimalFromInt(100)).Div(one.Sub(content), 2))
}

// vatContent returns the VAT content of a rate: rate / (100 + rate),
// rounded to four decimals.
func vatContent(rate invoice.Decimal) invoice.Decimal {
	return rate.Div(rate.Add(invoice.DecimalFromInt(100)), 4)
}

// summary reads the summary of the invoice (SummaryType).
func (r *reader) summary(n *xmltree.Node) {
	inv, hu := r.inv, r.hu
	r.fields(n, names("summarySimplified"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "summaryNormal":
			r.fields(c, names("summaryByVatRate"), func(s *xmltree.Node) bool {
				switch s.Name {
				case "summaryByVatRate":
					r.vatSummary(s)
				case "invoiceNetAmount":
					inv.Totals.TaxBasisTotal = r.decimal(s)
				case "invoiceNetAmountHUF":
					hu.NetAmountHUF = r.decimal(s)
				case "invoiceVatAmount":
					inv.Totals.TaxTotal = r.decimal(s)
				case "invoiceVatAmountHUF":
					r.vatHUF = r.decimal(s)
				default:
					return false
				}
				return true
			})
		case "summarySimplified":
			r.simplified = true
			r.simplifiedSummary(c)
		case "summaryGrossData":
			r.fields(c, nil, func(s *xmltree.Node) bool {
				switch s.Name {
				case "invoiceGrossAmount":
					inv.Totals.GrandTotal = r.decimal(s)
				case "invoiceGrossAmountHUF":
					hu.GrossAmountHUF = r.decimal(s)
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

// vatSummary reads the summary of a VAT rate of a normal invoice
// (SummaryByVatRateType).
func (r *reader) vatSummary(n *xmltree.Node) {
	var vb invoice.VATBreakdown
	hv := new(invoice.HungaryVAT)
	pair := func(c *xmltree.Node, amount, huf string, a, b *invoice.Decimal) {
		r.fields(c, nil, func(e *xmltree.Node) bool {
			switch e.Name {
			case amount:
				*a = r.decimal(e)
			case huf:
				*b = r.decimal(e)
			default:
				return false
			}
			return true
		})
	}
	h := r.hold(n, &vb.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "vatRate":
			vb.CategoryCode, vb.Rate, hv.VAT = r.vatRate(c)
		case "vatRateNetData":
			pair(c, "vatRateNetAmount", "vatRateNetAmountHUF", &vb.TaxableAmount, &hv.NetAmountHUF)
		case "vatRateVatData":
			pair(c, "vatRateVatAmount", "vatRateVatAmountHUF", &vb.TaxAmount, &hv.VATAmountHUF)
		case "vatRateGrossData":
			pair(c, "vatRateGrossAmount", "vatRateGrossAmountHUF", &hv.GrossAmount, &hv.GrossAmountHUF)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.addBreakdown(vb, hv)
}

// simplifiedSummary reads the summary of a VAT rate of a simplified invoice
// (SummarySimplifiedType), whose taxable and VAT amounts (BT-116, BT-117)
// are derived from the gross amount and the VAT content.
func (r *reader) simplifiedSummary(n *xmltree.Node) {
	var vb invoice.VATBreakdown
	hv := new(invoice.HungaryVAT)
	h := r.hold(n, &vb.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "vatRate":
			vb.CategoryCode, vb.Rate, hv.VAT = r.vatRate(c)
		case "vatContentGrossAmount":
			hv.GrossAmount = r.decimal(c)
		case "vatContentGrossAmountHUF":
			hv.GrossAmountHUF = r.decimal(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if hv.GrossAmount.IsSet() {
		vb.TaxAmount = contentTax(hv.GrossAmount, hv.VAT.Content)
		vb.TaxableAmount = hv.GrossAmount.Sub(vb.TaxAmount)
	}
	r.addBreakdown(vb, hv)
}

// addBreakdown appends a VAT breakdown, whose exemption reason (BT-120) is
// the reason of the exemption or of the transaction out of scope.
func (r *reader) addBreakdown(vb invoice.VATBreakdown, hv *invoice.HungaryVAT) {
	vb.ExemptionReason, hv.VAT.Reason = hv.VAT.Reason, ""
	if !isZero(hv) {
		vb.Hungary = hv
	}
	r.inv.VATBreakdown = append(r.inv.VATBreakdown, vb)
}

// paymentMeansCodes gives the payment means type code (BT-81, UNTDID 4461)
// of each payment method of the schema: credit transfer, in cash, bank card;
// mutually defined for a voucher and another method.
var paymentMeansCodes = map[string]string{"TRANSFER": "30", "CASH": "10", "CARD": "48", "VOUCHER": "ZZZ", "OTHER": "ZZZ"}

// codeNotDefined is the payment means type code of a bank account without
// payment method: instrument not defined.
const codeNotDefined = "1"

// iban matches an IBAN, as the schema allows one in BankAccountNumberType.
var iban = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[0-9A-Za-z]{11,30}$`)

// finish derives the EN 16931 fields of the invoice that Online Számla
// does not give from the data read.
func (r *reader) finish() {
	inv, hu := r.inv, r.hu
	// BT-3: a modification (384), a self-billed invoice (389), an advance
	// invoice (386) or an invoice (380).
	inv.TypeCode = "380"
	switch {
	case r.reference:
		inv.TypeCode = "384"
		hu.SelfBilling = r.selfBilling
	case r.selfBilling:
		inv.TypeCode = "389"
	case len(inv.Lines) > 0 && allAdvance(inv.Lines):
		inv.TypeCode = "386"
	}
	// BG-16: the payment method and the bank account of the seller.
	if r.method != "" || r.account != "" {
		pm := invoice.PaymentMeans{TypeCode: codeNotDefined}
		if r.method != "" {
			code, ok := paymentMeansCodes[r.method]
			if !ok {
				code = "ZZZ"
			}
			pm.TypeCode = code
			if r.method == "VOUCHER" || !ok {
				hu.PaymentMethod = r.method
			}
		}
		if iban.MatchString(r.account) {
			pm.PayeeIBAN = r.account
		} else {
			pm.PayeeProprietaryID = r.account
		}
		inv.PaymentMeans = append(inv.PaymentMeans, pm)
	}
	// BT-11, BT-12, BT-13, BT-16: the first references.
	if ci := hu.ConventionalInfo; ci != nil {
		first := func(l []string) string {
			if len(l) > 0 {
				return l[0]
			}
			return ""
		}
		inv.PurchaseOrderReference = first(ci.OrderNumbers)
		inv.DespatchAdviceReference = first(ci.DeliveryNotes)
		inv.ContractReference = first(ci.ContractNumbers)
		inv.ProjectReference = first(ci.ProjectNumbers)
	}
	// BT-6, BT-111: the VAT total in forints of an invoice in another
	// currency, or which differs from the VAT total.
	if r.vatHUF.IsSet() && (inv.Currency != currencyHUF || r.vatHUF.String() != inv.Totals.TaxTotal.String()) {
		inv.TaxCurrency = currencyHUF
		inv.Totals.TaxTotalInTaxCurrency = r.vatHUF
	}
	if inv.Currency == currencyHUF {
		if ce := inv.CurrencyExchange; ce != nil && ce.Rate.Equal(invoice.DecimalFromInt(1)) {
			inv.CurrencyExchange = nil
		}
	}
	// BG-22: the totals that Online Számla does not give.
	var lineTotal, taxable, tax invoice.Decimal
	lineTotal, taxable, tax = invoice.NewDecimal(0, 2), invoice.NewDecimal(0, 2), invoice.NewDecimal(0, 2)
	for i := range inv.Lines {
		if inv.Lines[i].NetAmount.IsSet() {
			lineTotal = lineTotal.Add(inv.Lines[i].NetAmount)
		}
	}
	for i := range inv.VATBreakdown {
		vb := &inv.VATBreakdown[i]
		if vb.TaxableAmount.IsSet() {
			taxable = taxable.Add(vb.TaxableAmount)
		}
		if vb.TaxAmount.IsSet() {
			tax = tax.Add(vb.TaxAmount)
		}
	}
	t := &inv.Totals
	t.LineTotal = lineTotal
	if !t.TaxBasisTotal.IsSet() {
		t.TaxBasisTotal = taxable
	}
	if !t.TaxTotal.IsSet() {
		t.TaxTotal = tax
	}
	if !t.GrandTotal.IsSet() {
		t.GrandTotal = t.TaxBasisTotal.Add(t.TaxTotal)
	}
	t.DuePayable = t.GrandTotal
	// The amounts in forints of an invoice in HUF that are the amounts
	// themselves.
	if inv.Currency == currencyHUF {
		same := func(huf *invoice.Decimal, amount invoice.Decimal) {
			if huf.IsSet() && huf.String() == amount.String() {
				*huf = invoice.Decimal{}
			}
		}
		same(&hu.NetAmountHUF, t.TaxBasisTotal)
		same(&hu.GrossAmountHUF, t.GrandTotal)
		for i := range inv.Lines {
			l := &inv.Lines[i]
			hl := l.Hungary
			if hl == nil {
				continue
			}
			if hl.UnitPrice.IsSet() {
				// The unit price with VAT of a simplified line.
				same(&hl.UnitPriceHUF, hl.UnitPrice)
			} else {
				same(&hl.UnitPriceHUF, l.NetPrice)
			}
			same(&hl.NetAmountHUF, l.NetAmount)
			same(&hl.VATAmountHUF, hl.VATAmount)
			same(&hl.GrossAmountHUF, hl.GrossAmount)
		}
		for i := range inv.VATBreakdown {
			vb := &inv.VATBreakdown[i]
			if hv := vb.Hungary; hv != nil {
				if !r.simplified {
					same(&hv.NetAmountHUF, vb.TaxableAmount)
					same(&hv.VATAmountHUF, vb.TaxAmount)
				}
				same(&hv.GrossAmountHUF, hv.GrossAmount)
				if isZero(hv) {
					vb.Hungary = nil
				}
			}
		}
	}
	for i := range inv.Lines {
		if hl := inv.Lines[i].Hungary; hl != nil && isZero(hl) {
			inv.Lines[i].Hungary = nil
		}
	}
}

// allAdvance reports whether every line is an advance payment, rather than
// the deduction of one.
func allAdvance(lines []invoice.Line) bool {
	for i := range lines {
		hl := lines[i].Hungary
		if hl == nil || !hl.Advance || hl.AdvanceInvoice != "" {
			return false
		}
	}
	return true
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

// isZero reports whether the value v points to is its zero value.
func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
